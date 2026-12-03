package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// MetaWorkerLabel is the meta key of a worker sub-agent's label: a short name
// unique among the children of one parent, written once by AllocWorkerLabel.
const MetaWorkerLabel = "worker_label"

// ListChildSessions returns the sessions whose parent is parentID, oldest first.
func (s *Store) ListChildSessions(ctx context.Context, parentID string) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionCols+` FROM sessions WHERE json_extract(meta_json, '$.`+
		MetaParentSession+`') = ? ORDER BY created_at, rowid`, parentID)
	if err != nil {
		return nil, fmt.Errorf("list child sessions: %w", err)
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		item, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// AppendSessionMetaList appends value to the string list stored under key in the
// session's meta, skipping a value that is already there. The list is read and
// written in one BEGIN IMMEDIATE transaction: PatchSessionMeta replaces the
// whole value of a key, so two appends of one key would lose each other.
func (s *Store) AppendSessionMetaList(ctx context.Context, id, key, value string) error {
	if id == "" || key == "" || value == "" {
		return fmt.Errorf("append session meta list: empty session, key or value")
	}
	tx, err := s.beginWriteTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// First statement is a write so the transaction holds the write lock before
	// it reads the list (see patchSessionMeta).
	res, err := tx.ExecContext(ctx, `UPDATE sessions SET updated_at = updated_at WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if err := requireAffected(res, ErrSessionNotFound); err != nil {
		return err
	}
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT meta_json FROM sessions WHERE id = ?`, id).Scan(&raw); err != nil {
		return err
	}
	meta := map[string]any{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &meta); err != nil {
			return err
		}
	}
	list := metaList(meta[key])
	for _, item := range list {
		if item == value {
			return nil // already recorded: nothing to write
		}
	}
	meta[key] = append(list, value)
	enc, err := encodeMeta(meta)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET meta_json = ? WHERE id = ?`, enc, id); err != nil {
		return err
	}
	return tx.Commit()
}

// metaList reads a meta value as a list of strings: the decoded JSON list of a
// session read back from the database, or the list a caller set in Go.
func metaList(value any) []string {
	switch v := value.(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

// AllocWorkerLabel gives the child session a label unique among its parent's
// children and stores it in the child's meta. The label is the first six
// characters of prefix without its "sg_"; a clash with a sibling adds -2, -3...
// The siblings are read and the label written in one BEGIN IMMEDIATE
// transaction, so two children allocating the same prefix at once get different
// labels. A label once written is never changed: a second call returns it.
func (s *Store) AllocWorkerLabel(ctx context.Context, parentID, childID, prefix string) (string, error) {
	tx, err := s.beginWriteTx(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	// First statement is a write so the transaction holds the write lock before
	// it reads the siblings (see patchSessionMeta).
	res, err := tx.ExecContext(ctx, `UPDATE sessions SET updated_at = updated_at WHERE id = ?`, childID)
	if err != nil {
		return "", err
	}
	if err := requireAffected(res, ErrSessionNotFound); err != nil {
		return "", err
	}
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT meta_json FROM sessions WHERE id = ?`, childID).Scan(&raw); err != nil {
		return "", err
	}
	meta := map[string]any{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &meta); err != nil {
			return "", err
		}
	}
	if have, _ := meta[MetaWorkerLabel].(string); have != "" {
		return have, nil // write-once
	}
	rows, err := tx.QueryContext(ctx, `SELECT COALESCE(json_extract(meta_json, '$.`+MetaWorkerLabel+`'), '') FROM sessions WHERE json_extract(meta_json, '$.`+
		MetaParentSession+`') = ? AND id <> ?`, parentID, childID)
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			_ = rows.Close()
			return "", err
		}
		used[l] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return "", err
	}
	_ = rows.Close()
	base := strings.TrimPrefix(prefix, "sg_")
	if r := []rune(base); len(r) > 6 {
		base = string(r[:6])
	}
	label := base
	for n := 2; used[label]; n++ {
		label = base + "-" + strconv.Itoa(n)
	}
	meta[MetaWorkerLabel] = label
	enc, err := encodeMeta(meta)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET meta_json = ? WHERE id = ?`, enc, childID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return label, nil
}

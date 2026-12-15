package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// EntryPage is one page of a session's entries read backwards from the newest.
type EntryPage struct {
	Entries       []Entry // seq ascending, stubs left as stored (like NoHydrate)
	NextBeforeSeq int64   // cursor of the next older page; 0 = reached the start
}

// EntriesPage returns the entries before beforeSeq that cover the most recent
// turns turns (design 2026-12-11 "条目分页" 1-4):
//
//  1. among the entries with seq < beforeSeq, take the most recent `turns`
//     distinct turn_id and use the smallest seq of the earliest of them as the
//     lower bound;
//  2. return every entry in [lower, beforeSeq), including the ones without a
//     turn_id (handoff, compaction);
//  3. NextBeforeSeq is lower while an older entry remains, 0 when this page
//     reached the start of the session;
//  4. when only turn-less entries are left before beforeSeq (e.g. the opening
//     handoff), lower is 1 and the rest of the log is returned in one page.
//
// beforeSeq <= 0 starts from the end of the log; turns <= 0 means 20. The rows
// are read through the (session_id, seq) index only, and stubs are not hydrated
// (use Entry.StubBodyLen for their length and HydrateEntries for their body).
func (s *Store) EntriesPage(ctx context.Context, sessionID string, beforeSeq int64, turns int) (EntryPage, error) {
	if turns <= 0 {
		turns = 20
	}
	lower, err := s.pageTurnLowerBound(ctx, sessionID, beforeSeq, turns)
	if err != nil {
		return EntryPage{}, err
	}
	if lower <= 0 {
		// No turn-tagged entry below beforeSeq: only turn-less entries remain,
		// return all of them and mark the page as the start of the log.
		lower = 1
	}
	entries, err := s.entriesInSeqRange(ctx, sessionID, lower, beforeSeq)
	if err != nil {
		return EntryPage{}, err
	}
	page := EntryPage{Entries: entries}
	if lower > 1 {
		has, err := s.hasEntryBefore(ctx, sessionID, lower)
		if err != nil {
			return EntryPage{}, err
		}
		if has {
			page.NextBeforeSeq = lower
		}
	}
	return page, nil
}

// pageTurnLowerBound returns the minimum seq among the most recent `turns`
// distinct turns with an entry in seq < beforeSeq (beforeSeq <= 0: no upper
// bound), or 0 when that range holds no entry with a turn_id. It is the lower
// bound of the page: the earliest of the selected turns starts the page, so a
// turn is never cut in two.
func (s *Store) pageTurnLowerBound(ctx context.Context, sessionID string, beforeSeq int64, turns int) (int64, error) {
	// Group by turn_id to get each turn's first seq, keep the most recent
	// `turns` turns by their last seq, then take the earliest first seq.
	q := `SELECT COALESCE(MIN(min_seq), 0) FROM (
		SELECT MIN(seq) AS min_seq, MAX(seq) AS max_seq
		FROM entries
		WHERE session_id = ? AND turn_id <> ''`
	args := []any{sessionID}
	if beforeSeq > 0 {
		q += ` AND seq < ?`
		args = append(args, beforeSeq)
	}
	q += ` GROUP BY turn_id ORDER BY MAX(seq) DESC LIMIT ?)`
	args = append(args, turns)
	var lower int64
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&lower); err != nil {
		return 0, fmt.Errorf("read entry page lower bound: %w", err)
	}
	return lower, nil
}

// entriesInSeqRange reads the entries with lower <= seq < beforeSeq (beforeSeq
// <= 0: no upper bound) in seq order, leaving stubs as stored (no hydration).
func (s *Store) entriesInSeqRange(ctx context.Context, sessionID string, lower, beforeSeq int64) ([]Entry, error) {
	q := `SELECT ` + entryCols + ` FROM entries WHERE session_id = ? AND seq >= ?`
	args := []any{sessionID, lower}
	if beforeSeq > 0 {
		q += ` AND seq < ?`
		args = append(args, beforeSeq)
	}
	q += ` ORDER BY seq ASC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("read entry page: %w", err)
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// hasEntryBefore reports whether the session has any entry with seq < seq.
func (s *Store) hasEntryBefore(ctx context.Context, sessionID string, seq int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM entries WHERE session_id = ? AND seq < ? LIMIT 1`,
		sessionID, seq).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check earlier entries: %w", err)
	}
	return true, nil
}

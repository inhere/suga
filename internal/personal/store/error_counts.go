package store

import (
	"context"
	"fmt"
)

// SessionErrorEventCounts counts, for each session, its events whose status is
// "error". Only sessions with at least one error event appear in the result.
// An empty ids limits nothing (every session); otherwise the sessions are
// limited to ids through one ? placeholder per id, with the ids passed as
// arguments, so no id text ever reaches the SQL statement (SR1301).
func (s *Store) SessionErrorEventCounts(ctx context.Context, ids []string) (map[string]int, error) {
	if len(ids) <= errorCountChunk {
		return s.sessionErrorEventCounts(ctx, ids)
	}
	// A long id list is queried in chunks so one statement never carries
	// thousands of parameters (SQLite's variable limit, and a plan that stays
	// small). Each session id appears in exactly one chunk, so the per-chunk
	// results never overlap and can be merged by plain assignment.
	out := map[string]int{}
	for start := 0; start < len(ids); start += errorCountChunk {
		end := min(start+errorCountChunk, len(ids))
		part, err := s.sessionErrorEventCounts(ctx, ids[start:end])
		if err != nil {
			return nil, err
		}
		for id, n := range part {
			out[id] += n
		}
	}
	return out, nil
}

// errorCountChunk is the most ids one error-count statement carries.
const errorCountChunk = 500

func (s *Store) sessionErrorEventCounts(ctx context.Context, ids []string) (map[string]int, error) {
	q := `SELECT session_id, COUNT(*) FROM events WHERE status = 'error'`
	var args []any
	if len(ids) > 0 {
		q += ` AND session_id IN (` + placeholders(len(ids)) + `)`
		for _, id := range ids {
			args = append(args, id)
		}
	}
	q += ` GROUP BY session_id`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("session error event counts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var (
			sessionID string
			count     int
		)
		if err := rows.Scan(&sessionID, &count); err != nil {
			return nil, fmt.Errorf("session error event counts: %w", err)
		}
		out[sessionID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("session error event counts: %w", err)
	}
	return out, nil
}

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/gookit/goutil/cflag/capp"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/memory"
)

// judgedMemoryRow is one memory write the decision model approved, read from
// the trace (design 2026-12-07 judged-memory-visibility D3: the trace only, the
// memory backend is not asked, the entry may be gone or changed since).
type judgedMemoryRow struct {
	Time    time.Time `json:"time"`
	Session string    `json:"session"`
	Scope   string    `json:"scope"`
	ID      string    `json:"id"`
	Title   string    `json:"title"`
}

// newMemoryJudgedCommand builds `suga memory judged`: the memory writes that
// the decision model allowed without asking (memory.write_tainted: judge).
func newMemoryJudgedCommand(ctx context.Context, stdout, stderr io.Writer) *capp.Cmd {
	var since, session string
	var limit int
	var asJSON bool
	cmd := capp.NewCmd("judged", "List the memory writes the decision model approved without asking (newest first)", func(c *capp.Cmd) error {
		if len(c.RemainArgs()) > 0 {
			return fmt.Errorf("usage: suga memory judged [--session id] [--since 7d] [--limit 50] [--json]")
		}
		return runMemoryJudged(ctx, stdout, since, session, limit, asJSON)
	})
	cmd.SetOutput(stderr)
	cmd.StringVar(&since, "since", "7d", "only writes newer than this, e.g. 12h or 7d")
	cmd.StringVar(&session, "session", "", "only writes of this session ID and its sub-agent sessions;;sid")
	cmd.IntVar(&limit, "limit", 50, "at most this many rows (newest first)")
	cmd.BoolVar(&asJSON, "json", false, "write one JSON object per line")
	return cmd
}

func runMemoryJudged(ctx context.Context, out io.Writer, since, session string, limit int, asJSON bool) error {
	d, err := parseSince(since)
	if err != nil {
		return err
	}
	if limit <= 0 {
		return fmt.Errorf("invalid --limit %d: want a number >= 1", limit)
	}
	repo, err := openCoreStore()
	if err != nil {
		return err
	}
	defer repo.Close()
	// Like `inspect stats`, a session includes its sub-agent sessions. No Limit
	// is pushed down: it applies before the attribute filter and counts from the
	// oldest event, so ordinary writes would hide the judged ones.
	events, err := repo.ListEvents(ctx, store.EventFilter{Kinds: []string{memory.EventWrite},
		Since: time.Now().Add(-d), SessionID: session, WithAgents: true})
	if err != nil {
		return err
	}
	var rows []judgedMemoryRow
	for _, e := range events {
		if by, _ := e.Attrs["approved_by"].(string); by != "judge" {
			continue
		}
		scope, _ := e.Attrs["scope"].(string)
		id, _ := e.Attrs["id"].(string)
		title, _ := e.Attrs["title"].(string)
		rows = append(rows, judgedMemoryRow{Time: e.StartedAt, Session: e.SessionID, Scope: scope, ID: id, Title: title})
	}
	// ListEvents is oldest first: newest first, then the first N.
	slices.Reverse(rows)
	if len(rows) > limit {
		rows = rows[:limit]
	}
	if asJSON {
		enc := json.NewEncoder(out)
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "no judge-approved memory writes found (recorded from the version that added approved_by on)")
		return err
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TIME\tSESSION\tSCOPE\tID\tTITLE")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.Time.Local().Format("2006-01-02 15:04:05"), r.Session, r.Scope, r.ID, r.Title)
	}
	return tw.Flush()
}

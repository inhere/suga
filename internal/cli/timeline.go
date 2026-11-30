package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gookit/goutil/cflag/capp"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

// newTimelineCommand builds `suga inspect timeline`: the key moments of a
// session (the same derivation as the session_timeline tool and the handoff
// package section).
func newTimelineCommand(ctx context.Context, stdout, stderr io.Writer) *capp.Cmd {
	var limit int
	var kinds string
	var asJSON bool
	cmd := capp.NewCmd("timeline", "Show the key moments of a session (requests, replies, plan and memory changes, segments)", func(c *capp.Cmd) error {
		return runTimeline(ctx, stdout, c.Arg("session").String(), limit, kinds, asJSON)
	})
	cmd.SetOutput(stderr)
	cmd.IntVar(&limit, "limit", 0, "keep only the newest N nodes (0 = all)")
	cmd.StringVar(&kinds, "kinds", "", "comma-separated node kinds to keep: request, steer, reply, plan, memory, segment")
	cmd.BoolVar(&asJSON, "json", false, "write one JSON object per line (at, turn, kind, text, ref)")
	cmd.AddArg("session", "the session ID", true)
	return cmd
}

// timelineRow is one --json line.
type timelineRow struct {
	At   time.Time `json:"at"`
	Turn string    `json:"turn"`
	Kind string    `json:"kind"`
	Text string    `json:"text"`
	Ref  string    `json:"ref"`
}

func runTimeline(ctx context.Context, out io.Writer, sessionID string, limit int, kinds string, asJSON bool) error {
	opts := personal.TimelineOptions{Limit: limit}
	for _, k := range strings.Split(kinds, ",") {
		if k = strings.TrimSpace(k); k != "" {
			opts.Kinds = append(opts.Kinds, k)
		}
	}
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		return err
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer repo.Close()
	if _, err := repo.GetSession(ctx, sessionID); err != nil {
		return fmt.Errorf("timeline session %q: %w", sessionID, err)
	}
	nodes, err := personal.BuildTimeline(ctx, repo, sessionID, opts)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	for _, n := range nodes {
		text := redact.Clean(n.Text)
		if asJSON {
			if err := enc.Encode(timelineRow{At: n.At, Turn: n.Turn, Kind: n.Kind, Text: text, Ref: n.Ref}); err != nil {
				return err
			}
			continue
		}
		ref := n.Ref
		if ref == "" {
			ref = "-"
		}
		fmt.Fprintf(out, "%s  %s  %s  %s\n", ref, n.At.Local().Format("2006-01-02 15:04"), n.Kind, text)
	}
	return nil
}

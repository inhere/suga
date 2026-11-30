package native

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Timeline node kinds (session_timeline kinds argument).
const (
	TimelineRequest = "request"
	TimelineSteer   = "steer"
	TimelineReply   = "reply"
	TimelinePlan    = "plan"
	TimelineMemory  = "memory"
	TimelineSegment = "segment"
)

// Timeline limits of the session_timeline tool.
const (
	defaultTimelineLimit = 30
	maxTimelineLimit     = 100
)

// TimelineKinds returns every node kind in display order.
func TimelineKinds() []string {
	return []string{TimelineRequest, TimelineSteer, TimelineReply, TimelinePlan, TimelineMemory, TimelineSegment}
}

// TimelineClock formats a node time for display (local time, HH:MM). It is
// shared by the tool and the handoff package section so both print the same
// clock; callers that need a date (the CLI) use their own format.
func TimelineClock(t time.Time) string { return t.Local().Format("15:04") }

// TimelineEntry is one key moment of a session.
type TimelineEntry struct {
	At   time.Time
	Turn string
	Kind string
	Text string
	// Ref is <session_id>/<seq>, readable with recall; empty for a plan node.
	Ref string
}

// TimelineQuery is one session_timeline request.
type TimelineQuery struct {
	// Limit keeps the newest N nodes (<= 0 = all).
	Limit int
	// Kinds restricts the node kinds (empty = all).
	Kinds []string
}

// TimelineReader reads the timeline of the current session. The host
// implements it (one real implementation, so the interface is declared here at
// the consumer, like LedgerSearcher).
type TimelineReader interface {
	Timeline(ctx context.Context, q TimelineQuery) ([]TimelineEntry, error)
}

// SessionTimelineTool shows the key moments of the current session.
type SessionTimelineTool struct {
	reader TimelineReader
}

// NewSessionTimelineTool creates session_timeline backed by r.
func NewSessionTimelineTool(r TimelineReader) *SessionTimelineTool {
	return &SessionTimelineTool{reader: r}
}

func (t *SessionTimelineTool) Name() string { return "session_timeline" }
func (t *SessionTimelineTool) Description() string {
	return "Read this session's timeline: the user's requests and steering messages, your replies, plan and memory " +
		"changes and segment breaks, oldest first. Use it before starting a big step, or when unsure that what you " +
		"are doing is still what the user wants, to compare the first and the latest requests. Each line is " +
		"`<ref>  <HH:MM>  <kind>  <text>`; read the full text with recall(ref). limit defaults to 30 (the newest), at most 100; " +
		"kinds restricts the node kinds."
}

// ToolMeta: read-only view of the session's own history, not External for the
// same reason as session_search (suga-ihfl).
func (*SessionTimelineTool) ToolMeta() tools.Meta {
	return tools.Meta{Category: tools.CategorySearch, ReadOnly: true}
}

func (t *SessionTimelineTool) Schema() api.ToolSchema {
	kinds := make([]any, 0, len(TimelineKinds()))
	for _, k := range TimelineKinds() {
		kinds = append(kinds, k)
	}
	return api.ToolSchema{
		Name:        t.Name(),
		Description: t.Description(),
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"limit": map[string]any{"type": "integer", "description": "Newest nodes to show (default 30, at most 100)"},
				"kinds": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": kinds},
					"description": "Only these node kinds (default all)"},
			},
		},
	}
}

func (t *SessionTimelineTool) Execute(ctx context.Context, call api.ToolCall) (*api.ToolResult, error) {
	q, err := parseTimelineQuery(call.Arguments)
	if err != nil {
		return nil, fmt.Errorf("session_timeline: %w", err)
	}
	if t.reader == nil {
		return nil, errors.New("session_timeline: no timeline reader configured")
	}
	nodes, err := t.reader.Timeline(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("session_timeline: %w", err)
	}
	return &api.ToolResult{CallID: call.CallID, Name: t.Name(), Content: redact.Clean(renderTimeline(nodes))}, nil
}

// parseTimelineQuery validates the arguments; limit is capped here because the
// schema carries no maximum.
func parseTimelineQuery(args map[string]any) (TimelineQuery, error) {
	q := TimelineQuery{Limit: defaultTimelineLimit}
	if n, ok := numberArg(args["limit"]); ok && n >= 1 {
		q.Limit = int(n)
	}
	if q.Limit > maxTimelineLimit {
		q.Limit = maxTimelineLimit
	}
	raw, present := args["kinds"]
	if !present || raw == nil {
		return q, nil
	}
	list, ok := raw.([]any)
	if !ok {
		if strs, isStrs := raw.([]string); isStrs {
			for _, s := range strs {
				list = append(list, s)
			}
		} else {
			return q, errors.New("kinds must be an array of strings")
		}
	}
	valid := map[string]bool{}
	for _, k := range TimelineKinds() {
		valid[k] = true
	}
	for _, item := range list {
		kind, _ := item.(string)
		if !valid[kind] {
			return q, fmt.Errorf("invalid kind %q; use %s", kind, strings.Join(TimelineKinds(), ", "))
		}
		q.Kinds = append(q.Kinds, kind)
	}
	return q, nil
}

func renderTimeline(nodes []TimelineEntry) string {
	if len(nodes) == 0 {
		return "The session timeline is empty (no matching node)."
	}
	var b strings.Builder
	for i, n := range nodes {
		if i > 0 {
			b.WriteByte('\n')
		}
		ref := n.Ref
		if ref == "" {
			ref = "-"
		}
		fmt.Fprintf(&b, "%s  %s  %s  %s", ref, TimelineClock(n.At), n.Kind, n.Text)
	}
	return b.String()
}

package native

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// fakeTimeline records the last query and returns canned nodes.
type fakeTimeline struct {
	q     TimelineQuery
	nodes []TimelineEntry
	err   error
}

func (f *fakeTimeline) Timeline(_ context.Context, q TimelineQuery) ([]TimelineEntry, error) {
	f.q = q
	return f.nodes, f.err
}

func TestSessionTimelineTool(t *testing.T) {
	at := time.Date(2026, 11, 30, 9, 5, 0, 0, time.Local)
	run := func(f *fakeTimeline, args map[string]any) (*api.ToolResult, error) {
		return NewSessionTimelineTool(f).Execute(context.Background(), api.ToolCall{CallID: "c1", Arguments: args})
	}

	t.Run("limit defaults to 30 and is capped at 100", func(t *testing.T) {
		f := &fakeTimeline{}
		_, err := run(f, map[string]any{})
		assert.NoErr(t, err)
		assert.Eq(t, 30, f.q.Limit)
		_, err = run(f, map[string]any{"limit": float64(150)})
		assert.NoErr(t, err)
		assert.Eq(t, 100, f.q.Limit)
		_, err = run(f, map[string]any{"limit": float64(5), "kinds": []any{"request", "plan"}})
		assert.NoErr(t, err)
		assert.Eq(t, 5, f.q.Limit)
		assert.Eq(t, []string{"request", "plan"}, f.q.Kinds)
	})

	// The schema-level enum check (PrepareToolCalls) lives in internal/wiring:
	// importing pkg/agentcore here would break the layering table.
	t.Run("an invalid kind is rejected by Execute", func(t *testing.T) {
		_, err := run(&fakeTimeline{}, map[string]any{"kinds": []any{"bogus"}})
		assert.ErrMsg(t, err, `session_timeline: invalid kind "bogus"; use request, steer, reply, plan, memory, segment`)
	})

	t.Run("meta is read-only and not external", func(t *testing.T) {
		meta := NewSessionTimelineTool(nil).ToolMeta()
		assert.True(t, meta.ReadOnly)
		assert.False(t, meta.External)
	})

	t.Run("output lines and redaction", func(t *testing.T) {
		f := &fakeTimeline{nodes: []TimelineEntry{
			{At: at, Kind: TimelineRequest, Ref: "s1/3", Text: "use api_key=sk-fakesecret99 here"},
			{At: at, Kind: TimelinePlan, Text: "3 步（1 完成）"},
		}}
		res, err := run(f, nil)
		assert.NoErr(t, err)
		assert.NotContains(t, res.Content, "sk-fakesecret99")
		assert.StrContains(t, res.Content, "s1/3  "+TimelineClock(at)+"  request  ")
		assert.StrContains(t, res.Content, "-  "+TimelineClock(at)+"  plan  3 步（1 完成）")
	})

	t.Run("empty result says so", func(t *testing.T) {
		res, err := run(&fakeTimeline{}, nil)
		assert.NoErr(t, err)
		assert.StrContains(t, res.Content, "timeline is empty")
	})

	t.Run("reader errors are wrapped", func(t *testing.T) {
		_, err := run(&fakeTimeline{err: errors.New("db gone")}, nil)
		assert.ErrMsg(t, err, "session_timeline: db gone")
	})
}

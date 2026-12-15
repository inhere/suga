package personal

import (
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// TestTraceTimeline covers the web timeline classification (design 2026-12-11
// suga web, "时间线归类"): one subtest per row kind, unknown kinds, injected
// entry rows, error/retry marks, entry links and the header summary.
func TestTraceTimeline(t *testing.T) {
	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	ev := func(id int64, kind string, attrs map[string]any) store.Event {
		return store.Event{ID: id, SessionID: "s1", TurnID: "t1", Kind: kind, Name: kind, Status: eventOK,
			StartedAt: at(int(id)), Attrs: attrs}
	}
	rowsOf := func(events []store.Event, entries []store.Entry) []TraceTimelineRow {
		return TraceTimelineRows(events, entries)
	}
	// timelineEntry builds a stored message entry at a seq and time.
	entryAt := func(seq int64, typ string, turnID string, created time.Time, m agentcore.Message) store.Entry {
		return store.Entry{SessionID: "s1", Seq: seq, TurnID: turnID, Type: typ, JSON: rawMessage(t, m), CreatedAt: created}
	}

	t.Run("turn", func(t *testing.T) {
		e := store.Event{ID: 1, SessionID: "s1", TurnID: "t1", Kind: store.EventTurn, Name: "turn",
			Status: "completed", StartedAt: at(0), DurationMs: 5000,
			Attrs: map[string]any{"stop_reason": "final", "source": "followup"}}
		got := rowsOf([]store.Event{e}, nil)
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, TraceTimelineTurn, got[0].Kind)
		assert.Eq(t, store.EventTurn, got[0].EventKind)
		assert.Eq(t, "final", got[0].Attrs["stop_reason"])
		assert.Eq(t, "followup", got[0].Source) // the recorded source stays as it is
		assert.Eq(t, int64(5000), got[0].DurationMs)
		assert.False(t, got[0].Issue)
	})

	t.Run("turn input source", func(t *testing.T) {
		input := store.Event{ID: 2, SessionID: "s1", TurnID: "t1", Kind: traceTurnInputEvent, Name: "turn_input",
			Status: eventOK, StartedAt: at(0), Attrs: map[string]any{"source": "send", "merged": 2}}
		turn := store.Event{ID: 3, SessionID: "s1", TurnID: "t1", Kind: store.EventTurn, Name: "turn",
			Status: "completed", StartedAt: at(1), DurationMs: 1200}
		got := rowsOf([]store.Event{input, turn}, nil)
		assert.Require(t, assert.Len(t, got, 1)) // the input folds into its turn row
		assert.Eq(t, TraceTimelineTurn, got[0].Kind)
		assert.Eq(t, "send", got[0].Source)

		// A turn that only has its input event (still running) keeps a row.
		only := rowsOf([]store.Event{tableEvent(10, traceTurnInputEvent, "task", at(2), nil)}, nil)
		assert.Require(t, assert.Len(t, only, 1))
		assert.Eq(t, TraceTimelineTurn, only[0].Kind)
		assert.Eq(t, "task", only[0].Source)
	})

	t.Run("model", func(t *testing.T) {
		e := ev(1, store.EventModel, map[string]any{"model": "gpt-x", "attempt": 1, "cost_usd": 0.5})
		e.Name = "openai"
		e.DurationMs, e.TTFTMs = 1200, 300
		got := rowsOf([]store.Event{e}, nil)
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, TraceTimelineModel, got[0].Kind)
		assert.Eq(t, int64(1200), got[0].DurationMs)
		assert.Eq(t, int64(300), got[0].TTFTMs)
		assert.Eq(t, 0.5, got[0].Attrs["cost_usd"])
	})

	t.Run("tool", func(t *testing.T) {
		e := ev(1, store.EventTool, map[string]any{"approval": "user", "approval_rule": "project#1",
			"approval_scope": "shell_exec:go test", "approval_wait_ms": float64(3200), "arg": "go test"})
		e.Name = "shell_exec"
		e.DurationMs = 2100
		got := rowsOf([]store.Event{e}, nil)
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, TraceTimelineTool, got[0].Kind)
		assert.Eq(t, "shell_exec", got[0].Name)
		assert.Eq(t, int64(3200), got[0].WaitMs)
		assert.Eq(t, "user", got[0].Attrs["approval"])
		assert.Eq(t, "project#1", got[0].Attrs["approval_rule"])
		assert.Eq(t, "shell_exec:go test", got[0].Attrs["approval_scope"])
		assert.Eq(t, float64(3200), got[0].Attrs["approval_wait_ms"])

		search := ev(2, store.EventToolSearch, map[string]any{"query": "select:mcp_x"})
		search.Name = "tool_search"
		assert.Eq(t, TraceTimelineTool, rowsOf([]store.Event{search}, nil)[0].Kind)
	})

	t.Run("denial", func(t *testing.T) {
		e := ev(1, store.EventDenial, map[string]any{"call_id": "c1"})
		e.Name = "file_write"
		e.Status, e.Error = eventDenied, "denied by rule\nsecond line"
		got := rowsOf([]store.Event{e}, nil)
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, TraceTimelineDenial, got[0].Kind)
		assert.Eq(t, "denied by rule", got[0].Error) // first line only
		assert.True(t, got[0].Issue)

		interrupted := ev(2, store.EventToolInterrupted, map[string]any{"call_id": "c2"})
		interrupted.Name = "shell_exec"
		interrupted.Status = "interrupted"
		assert.Eq(t, TraceTimelineDenial, rowsOf([]store.Event{interrupted}, nil)[0].Kind)
	})

	t.Run("agent", func(t *testing.T) {
		sync := ev(1, store.EventTool, map[string]any{"call_id": "c1"})
		sync.Name = "agent"
		assert.Eq(t, TraceTimelineAgent, rowsOf([]store.Event{sync}, nil)[0].Kind)

		bg := ev(2, store.EventTask, map[string]any{"kind": "agent", "arg": "agent: reviewer"})
		bg.Name = "task_1"
		assert.Eq(t, TraceTimelineAgent, rowsOf([]store.Event{bg}, nil)[0].Kind)
	})

	t.Run("task", func(t *testing.T) {
		for _, kind := range []string{"shell", "watch", "hook", ""} {
			e := ev(1, store.EventTask, map[string]any{"kind": kind, "exit_code": 0})
			e.Name = "task_1"
			assert.Eq(t, TraceTimelineTask, rowsOf([]store.Event{e}, nil)[0].Kind)
		}
	})

	t.Run("context", func(t *testing.T) {
		for _, kind := range []string{store.EventCompaction, store.EventFold, store.EventContext,
			store.EventContextCleared, store.EventTurnContext} {
			e := ev(1, kind, nil)
			assert.Eq(t, TraceTimelineContext, rowsOf([]store.Event{e}, nil)[0].Kind)
		}
	})

	t.Run("schedule", func(t *testing.T) {
		e := ev(1, store.EventSchedule, nil)
		assert.Eq(t, TraceTimelineSchedule, rowsOf([]store.Event{e}, nil)[0].Kind)
	})

	t.Run("hook", func(t *testing.T) {
		e := ev(1, store.EventHook, map[string]any{"decision": "allow"})
		assert.Eq(t, TraceTimelineHook, rowsOf([]store.Event{e}, nil)[0].Kind)
	})

	t.Run("steer", func(t *testing.T) {
		steerEvent := ev(3, store.EventSteer, map[string]any{"source": "keyboard", "steer_id": "k1"})
		steerEvent.Name = "delivered"
		steerEvent.StartedAt = at(3)

		delivery := entryAt(1, store.EntryUser, "t1", at(1), agentcore.Message{Role: "user",
			Content: "[来自 cli] hello", Metadata: map[string]any{metaInjected: true}})
		steerEntry := entryAt(2, store.EntryUser, "t1", at(2), SteerMessage(Steer{Text: "插话", Source: SteerSourceKeyboard}))
		notice := entryAt(4, store.EntryUser, "t1", at(4), agentcore.Message{Role: "user",
			Content: "[background task notice] done", Metadata: map[string]any{metaTaskNotice: true}})
		typed := entryAt(5, store.EntryUser, "t1", at(5), agentcore.Message{Role: "user", Content: "typed"})

		got := rowsOf([]store.Event{steerEvent}, []store.Entry{delivery, steerEntry, notice, typed})
		assert.Require(t, assert.Len(t, got, 4))
		// Ordered by time: the entry at 1s comes before the event at 3s.
		assert.Eq(t, int64(1), got[0].EntrySeqs[0])
		assert.Eq(t, TraceTimelineSteer, got[0].Kind)
		assert.Eq(t, "injected", got[0].Name)
		assert.Eq(t, "[来自 cli]", got[0].Source) // prefix as recorded

		assert.Eq(t, TraceTimelineSteer, got[1].Kind)
		assert.Eq(t, "steer", got[1].Name)
		assert.Eq(t, SteerSourceKeyboard, got[1].Source)

		assert.Eq(t, TraceTimelineSteer, got[2].Kind)
		assert.Eq(t, store.EventSteer, got[2].EventKind) // the steer event row
		assert.Eq(t, "delivered", got[2].Name)
		assert.Eq(t, SteerSourceKeyboard, got[2].Source)

		assert.Eq(t, TraceTimelineSteer, got[3].Kind)
		assert.Eq(t, "task_notice", got[3].Name)
		assert.Eq(t, "[background task notice]", got[3].Source)
	})

	t.Run("local_command", func(t *testing.T) {
		for _, kind := range []string{store.EventLocalCommand, store.EventAddDir, store.EventUndo} {
			e := ev(1, kind, nil)
			assert.Eq(t, TraceTimelineLocalCommand, rowsOf([]store.Event{e}, nil)[0].Kind)
		}
	})

	t.Run("guard", func(t *testing.T) {
		for _, kind := range []string{store.EventBudget, store.EventLoopGuard, store.EventNudge,
			store.EventVerify, store.EventOutputSchema} {
			e := ev(1, kind, nil)
			assert.Eq(t, TraceTimelineGuard, rowsOf([]store.Event{e}, nil)[0].Kind)
		}
	})

	t.Run("session", func(t *testing.T) {
		for _, kind := range []string{store.EventSession, store.EventConfig} {
			e := ev(1, kind, nil)
			assert.Eq(t, TraceTimelineSession, rowsOf([]store.Event{e}, nil)[0].Kind)
		}
	})

	t.Run("approval rule", func(t *testing.T) {
		e := ev(1, approvalRulePersistEvent, map[string]any{"file": "suga.yaml", "action": "allow", "result": "ok"})
		assert.Eq(t, TraceTimelineApprovalRule, rowsOf([]store.Event{e}, nil)[0].Kind)
	})

	t.Run("memory", func(t *testing.T) {
		for _, kind := range []string{"memory_write", "memory_denied", traceMemoryJudgeEvent} {
			e := ev(1, kind, nil)
			assert.Eq(t, TraceTimelineMemory, rowsOf([]store.Event{e}, nil)[0].Kind)
		}
	})

	t.Run("unknown kind is other and keeps kind and name", func(t *testing.T) {
		e := ev(1, "custom_thing", map[string]any{"x": 1})
		e.Name = "my-tool"
		got := rowsOf([]store.Event{e}, nil)
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, TraceTimelineOther, got[0].Kind)
		assert.Eq(t, "custom_thing", got[0].EventKind)
		assert.Eq(t, "my-tool", got[0].Name)
		assert.Eq(t, 1, got[0].Attrs["x"])
	})

	t.Run("errors and retries", func(t *testing.T) {
		failedTool := ev(1, store.EventTool, nil)
		failedTool.Name, failedTool.Status, failedTool.Error = "shell_exec", eventError, "exit 1\nstderr"
		erroredOK := ev(2, store.EventTool, nil)
		erroredOK.Name, erroredOK.Error = "file_read", "partial failure\nmore"
		modelRetry := ev(3, store.EventModel, map[string]any{"retries": 2, "retry_reason": "timeout"})
		modelRetry.Status = eventError
		modelRetry.Error = "provider boom\ndetail"
		modelPlain := ev(4, store.EventModel, map[string]any{"retries": 0})

		got := rowsOf([]store.Event{failedTool, erroredOK, modelRetry, modelPlain}, nil)
		assert.Require(t, assert.Len(t, got, 4))
		assert.True(t, got[0].Issue)
		assert.Eq(t, "exit 1", got[0].Error)
		assert.False(t, got[0].Retry)
		assert.True(t, got[1].Issue) // non-empty error marks the row even with status ok
		assert.Eq(t, "partial failure", got[1].Error)
		assert.True(t, got[2].Issue)
		assert.True(t, got[2].Retry)
		assert.Eq(t, "provider boom", got[2].Error)
		assert.False(t, got[3].Issue)
		assert.False(t, got[3].Retry)
	})

	t.Run("entry seqs are linked to events", func(t *testing.T) {
		entries := []store.Entry{
			entryAt(1, store.EntryAssistant, "t1", at(1), callMsg("c1", "shell_exec", map[string]any{"command": "ls"})),
			entryAt(2, store.EntryTool, "t1", at(2), resultMsg("c1", "shell_exec")),
			entryAt(3, store.EntryAssistant, "t1", at(6), agentcore.Message{Role: "assistant", Content: "answer"}),
			entryAt(4, store.EntryTool, "t1", at(7), resultMsg("c2", "file_read")),
		}
		tool := store.Event{ID: 1, SessionID: "s1", TurnID: "t1", Kind: store.EventTool, Name: "shell_exec",
			Status: eventOK, StartedAt: at(1), Attrs: map[string]any{"call_id": "c1"}}
		model := store.Event{ID: 2, SessionID: "s1", TurnID: "t1", Kind: store.EventModel, Name: "openai",
			Status: eventOK, StartedAt: at(5), Attrs: map[string]any{"model": "m"}}
		got := rowsOf([]store.Event{tool, model}, entries)
		assert.Require(t, assert.Len(t, got, 2))
		assert.Eq(t, []int64{1, 2}, got[0].EntrySeqs) // the call and its result
		assert.Eq(t, []int64{3}, got[1].EntrySeqs)    // the model call's assistant message
	})

	t.Run("summary", func(t *testing.T) {
		turn1 := store.Event{ID: 1, SessionID: "s1", TurnID: "t1", Kind: store.EventTurn, Name: "turn",
			Status: "completed", StartedAt: at(0), DurationMs: 10000, Attrs: map[string]any{"stop_reason": "final"}}
		turn2 := store.Event{ID: 2, SessionID: "s1", TurnID: "t2", Kind: store.EventTurn, Name: "turn",
			Status: "completed", StartedAt: at(20), DurationMs: 5000, Attrs: map[string]any{"stop_reason": "final"}}
		modelA := store.Event{ID: 3, SessionID: "s1", TurnID: "t1", Kind: store.EventModel, Name: "openai",
			Status: eventOK, StartedAt: at(1), DurationMs: 1000, Attrs: map[string]any{"cost_usd": 0.5}}
		modelB := store.Event{ID: 4, SessionID: "s1", TurnID: "t1", Kind: store.EventModel, Name: "openai",
			Status: eventOK, StartedAt: at(3), DurationMs: 500, Attrs: map[string]any{"cost_usd": 0.25}}
		modelSide := store.Event{ID: 5, SessionID: "s1", TurnID: "t1", Kind: store.EventModel, Name: "openai",
			Status: eventOK, StartedAt: at(4), DurationMs: 200,
			Attrs: map[string]any{"purpose": "compact", "cost_usd": 0.125}}
		modelErr := store.Event{ID: 6, SessionID: "s1", TurnID: "t1", Kind: store.EventModel, Name: "openai",
			Status: eventError, Error: "provider boom\ndetail", StartedAt: at(5), DurationMs: 100,
			Attrs: map[string]any{"retries": 2, "retry_wait_ms": 500, "cost_usd": 0.0}}
		shell := store.Event{ID: 7, SessionID: "s1", TurnID: "t1", Kind: store.EventTool, Name: "shell_exec",
			Status: eventOK, StartedAt: at(2), DurationMs: 3000,
			Attrs: map[string]any{"approval": "user", "approval_wait_ms": 3200}}
		read := store.Event{ID: 8, SessionID: "s1", TurnID: "t1", Kind: store.EventTool, Name: "file_read",
			Status: eventError, Error: "not found", StartedAt: at(6), DurationMs: 800}
		denial := store.Event{ID: 9, SessionID: "s1", TurnID: "t1", Kind: store.EventDenial, Name: "file_write",
			Status: eventDenied, Error: "denied", StartedAt: at(7), DurationMs: 100}
		// A non-model event with cost_usd must not enter the cost total.
		task := store.Event{ID: 10, SessionID: "s1", TurnID: "t1", Kind: store.EventTask, Name: "task_1",
			Status: eventOK, StartedAt: at(8), DurationMs: 10, Attrs: map[string]any{"kind": "shell", "cost_usd": 9.99}}

		events := []store.Event{turn1, turn2, modelA, modelB, modelSide, modelErr, shell, read, denial, task}
		a := AnalyzeTrace(events)
		rows := TraceTimelineRows(events, nil)
		s := TraceTimelineSummarize(rows, &a)

		assert.Eq(t, 2, s.Turns)
		assert.Eq(t, 3, a.ModelCalls)
		assert.Eq(t, 3, s.ModelCalls) // main model calls, as AnalyzeTrace counts them
		assert.Eq(t, 3, a.ToolCalls)  // two tools plus the denial
		assert.Eq(t, 3, s.ToolCalls)
		assert.Eq(t, int64(3200), s.ApprovalWaitMs)
		assert.Eq(t, 1, s.ToolErrors)
		assert.Eq(t, 1, s.ModelErrors)
		assert.Eq(t, 2, a.Retries)
		assert.Eq(t, 2, s.Retries)
		assert.Eq(t, "shell_exec", s.SlowestTool)
		assert.Eq(t, int64(3000), s.SlowestToolMs)
		// Sum of model events' attrs.cost_usd (0.5 + 0.25 + 0.125), the
		// inspect stats definition; the task cost is not counted.
		assert.Eq(t, 0.875, s.CostUSD)
	})

	t.Run("summary without analysis", func(t *testing.T) {
		events := []store.Event{
			{ID: 1, SessionID: "s1", TurnID: "t1", Kind: store.EventModel, Status: eventOK,
				StartedAt: at(0), Attrs: map[string]any{"retries": 1, "cost_usd": 0.25}},
			{ID: 2, SessionID: "s1", TurnID: "t1", Kind: store.EventTool, Name: "file_read", Status: eventOK, StartedAt: at(1)},
			{ID: 3, SessionID: "s1", TurnID: "t1", Kind: store.EventDenial, Name: "file_write", Status: eventDenied, StartedAt: at(2)},
		}
		s := TraceTimelineSummarize(TraceTimelineRows(events, nil), nil)
		assert.Eq(t, 1, s.ModelCalls)
		assert.Eq(t, 2, s.ToolCalls)
		assert.Eq(t, 1, s.Retries)
		assert.Eq(t, 0.25, s.CostUSD)
	})
}

// tableEvent builds a bare event for small inline assertions.
func tableEvent(id int64, kind, source string, start time.Time, attrs map[string]any) store.Event {
	if attrs == nil {
		attrs = map[string]any{}
	}
	if source != "" {
		attrs["source"] = source
	}
	return store.Event{ID: id, SessionID: "s1", TurnID: "t1", Kind: kind, Name: kind, Status: eventOK,
		StartedAt: start, Attrs: attrs}
}

package personal

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/memory"
)

// traceTurnInputEvent is the kind of the host's turn_input event (see
// internal/host/frontend.go). Records that carry it are folded into the turn's
// Source; a turn that only has the input event still gets a timeline row.
const traceTurnInputEvent = "turn_input"

// traceMemoryJudgeEvent is the kind of the memory judge verdict event written
// by internal/wiring/memory_judge.go.
const traceMemoryJudgeEvent = "memory_judge"

// TraceTimelineKind names one row type of the web timeline (design 2026-12-11
// suga web, "时间线归类"): the 15 event classes plus "other".
type TraceTimelineKind string

// The timeline row kinds, in the design table order followed by other.
const (
	TraceTimelineTurn         TraceTimelineKind = "turn"
	TraceTimelineModel        TraceTimelineKind = "model"
	TraceTimelineTool         TraceTimelineKind = "tool"
	TraceTimelineDenial       TraceTimelineKind = "denial"
	TraceTimelineAgent        TraceTimelineKind = "agent"
	TraceTimelineTask         TraceTimelineKind = "task"
	TraceTimelineContext      TraceTimelineKind = "context"
	TraceTimelineSchedule     TraceTimelineKind = "schedule"
	TraceTimelineHook         TraceTimelineKind = "hook"
	TraceTimelineSteer        TraceTimelineKind = "steer"
	TraceTimelineLocalCommand TraceTimelineKind = "local_command"
	TraceTimelineGuard        TraceTimelineKind = "guard"
	TraceTimelineSession      TraceTimelineKind = "session"
	TraceTimelineApprovalRule TraceTimelineKind = "approval_rule"
	TraceTimelineMemory       TraceTimelineKind = "memory"
	TraceTimelineOther        TraceTimelineKind = "other"
)

// TraceTimelineRow is one row of the web timeline: an event, or an injected
// user entry (deliveries, hook replies, task notices) that has no event.
type TraceTimelineRow struct {
	Kind      TraceTimelineKind `json:"kind"`
	EventID   int64             `json:"event_id"`
	SessionID string            `json:"session_id,omitempty"`
	TurnID    string            `json:"turn_id,omitempty"`
	EventKind string            `json:"event_kind"`
	Name      string            `json:"name"`
	Status    string            `json:"status,omitempty"`
	Error     string            `json:"error,omitempty"`  // first line
	Source    string            `json:"source,omitempty"` // turn_input source, raw
	// StartedAt is the event's start (or the entry's creation time).
	StartedAt time.Time `json:"started_at"`
	// DurationMs, TTFTMs and WaitMs keep the event's durations; WaitMs is the
	// approval wait (attrs.approval_wait_ms).
	DurationMs int64 `json:"duration_ms"`
	TTFTMs     int64 `json:"ttft_ms,omitempty"`
	WaitMs     int64 `json:"wait_ms,omitempty"`
	// Issue is set when status is error or error is non-empty; Retry when a
	// model event reports attrs.retries > 0.
	Issue bool           `json:"issue,omitempty"`
	Retry bool           `json:"retry,omitempty"`
	Attrs map[string]any `json:"attrs,omitempty"`
	// EntrySeqs are the transcript entries (by seq) linked to the row.
	EntrySeqs []int64 `json:"entry_seqs,omitempty"`
}

// TraceTimelineSummary is the header summary of the web timeline. Fields that
// AnalyzeTrace already computes (model calls, tool calls, retries) are read
// from it; the rest is derived from the rows. Cost is the sum of
// model events' attrs.cost_usd, the same source as `suga inspect stats`.
type TraceTimelineSummary struct {
	Turns          int     `json:"turns"`
	ModelCalls     int     `json:"model_calls"`
	ToolCalls      int     `json:"tool_calls"`
	ApprovalWaitMs int64   `json:"approval_wait_ms"`
	ToolErrors     int     `json:"tool_errors"`
	ModelErrors    int     `json:"model_errors"`
	Retries        int     `json:"retries"`
	SlowestTool    string  `json:"slowest_tool,omitempty"`
	SlowestToolMs  int64   `json:"slowest_tool_ms"`
	CostUSD        float64 `json:"cost_usd"`
}

// TraceTimelineRows turns a session's events and entries into timeline rows,
// ordered by time (events first on equal times). Events of kind turn_input
// supply the turn row's Source; injected user entries produce steer rows that
// show the recorded source (or the leading "[...]" prefix) as it is.
func TraceTimelineRows(events []store.Event, entries []store.Entry) []TraceTimelineRow {
	// The real turn input source is recorded on turn_input events (v0.68.0+)
	// or on the turn event itself; older records keep whatever source they
	// stored (for example "followup").
	turnSources := map[string]string{}
	turnHasEvent := map[string]bool{}
	for _, e := range events {
		switch e.Kind {
		case store.EventTurn:
			turnHasEvent[e.TurnID] = true
			if src := timelineSourceOf(e); src != "" {
				turnSources[e.TurnID] = src
			}
		case traceTurnInputEvent:
			if e.TurnID != "" {
				if src := timelineSourceOf(e); src != "" {
					turnSources[e.TurnID] = src
				}
			}
		}
	}

	var eventRows []TraceTimelineRow
	emittedInput := map[string]bool{}
	for _, e := range events {
		if e.Kind == traceTurnInputEvent {
			// The turn row carries the source label; only a turn without its
			// end event (still running, or a record that only kept the input)
			// gets a row of its own.
			if e.TurnID == "" || turnHasEvent[e.TurnID] || emittedInput[e.TurnID] {
				continue
			}
			row := traceTimelineEventRow(e, turnSources)
			row.Kind = TraceTimelineTurn
			eventRows = append(eventRows, row)
			emittedInput[e.TurnID] = true
			continue
		}
		eventRows = append(eventRows, traceTimelineEventRow(e, turnSources))
	}

	var entryRows []TraceTimelineRow
	for _, e := range entries {
		if row, ok := injectedEntryRow(e); ok {
			entryRows = append(entryRows, row)
		}
	}
	rows := mergeTimelineRows(eventRows, entryRows)
	linkTimelineEntries(rows, entries)
	return rows
}

// timelineSourceOf reads the raw input source of an event. It is never
// normalised: old records that said "followup" keep saying "followup".
func timelineSourceOf(e store.Event) string {
	if src := attrString(e.Attrs["source"]); src != "" {
		return src
	}
	return attrString(e.Attrs["input_source"])
}

// traceTimelineEventRow turns one stored event into a row. Approval attrs
// (approval, approval_rule, approval_scope, approval_wait_ms) stay in Attrs;
// approval_wait_ms also fills WaitMs.
func traceTimelineEventRow(e store.Event, turnSources map[string]string) TraceTimelineRow {
	row := TraceTimelineRow{
		Kind:       traceTimelineKindOf(e),
		EventID:    e.ID,
		SessionID:  e.SessionID,
		TurnID:     e.TurnID,
		EventKind:  e.Kind,
		Name:       e.Name,
		Status:     e.Status,
		Error:      firstLine(e.Error),
		StartedAt:  e.StartedAt,
		DurationMs: e.DurationMs,
		TTFTMs:     e.TTFTMs,
		WaitMs:     int64(attrInt(e.Attrs["approval_wait_ms"])),
		Issue:      e.Status == eventError || strings.TrimSpace(e.Error) != "",
		Retry:      e.Kind == store.EventModel && attrInt(e.Attrs["retries"]) > 0,
		Attrs:      cloneTimelineAttrs(e.Attrs),
	}
	switch e.Kind {
	case store.EventTurn:
		row.Source = timelineSourceOf(e)
		if row.Source == "" {
			row.Source = turnSources[e.TurnID]
		}
	case traceTurnInputEvent, store.EventSteer:
		row.Source = timelineSourceOf(e)
	}
	return row
}

// traceTimelineKindOf classifies an event into the design's row table.
func traceTimelineKindOf(e store.Event) TraceTimelineKind {
	switch e.Kind {
	case store.EventTurn, traceTurnInputEvent:
		return TraceTimelineTurn
	case store.EventModel:
		return TraceTimelineModel
	case store.EventTool, store.EventToolSearch:
		// A foreground sub-agent call is the agent tool.
		if e.Kind == store.EventTool && e.Name == "agent" {
			return TraceTimelineAgent
		}
		return TraceTimelineTool
	case store.EventDenial, store.EventToolInterrupted:
		return TraceTimelineDenial
	case store.EventTask:
		// A background sub-agent is a task event whose kind is agent.
		if attrString(e.Attrs["kind"]) == "agent" {
			return TraceTimelineAgent
		}
		return TraceTimelineTask
	case store.EventCompaction, store.EventFold, store.EventContext,
		store.EventContextCleared, store.EventTurnContext:
		return TraceTimelineContext
	case store.EventSchedule:
		return TraceTimelineSchedule
	case store.EventHook:
		return TraceTimelineHook
	case store.EventSteer:
		return TraceTimelineSteer
	case store.EventLocalCommand, store.EventAddDir, store.EventUndo:
		return TraceTimelineLocalCommand
	case store.EventBudget, store.EventLoopGuard, store.EventNudge,
		store.EventVerify, store.EventOutputSchema:
		return TraceTimelineGuard
	case store.EventSession, store.EventConfig:
		return TraceTimelineSession
	case approvalRulePersistEvent:
		return TraceTimelineApprovalRule
	case memory.EventWrite, memory.EventDenied, traceMemoryJudgeEvent:
		return TraceTimelineMemory
	default:
		// Unknown kinds are kept as "other" with kind and name intact.
		return TraceTimelineOther
	}
}

// injectedEntryRow builds a steer row for a user entry injected into a turn
// (a delivery, a Stop hook reply, a task notice, an undo or interruption note,
// a steer message). Typed user messages are no timeline rows.
func injectedEntryRow(e store.Entry) (TraceTimelineRow, bool) {
	if e.Type != store.EntryUser {
		return TraceTimelineRow{}, false
	}
	var m agentcore.Message
	if json.Unmarshal(e.JSON, &m) != nil || m.Role != "user" || isContextUpdate(m) || isSegmentContext(m) {
		return TraceTimelineRow{}, false
	}
	injected, _ := m.Metadata[metaInjected].(bool)
	if !injected && !isInjectedItem(m) {
		return TraceTimelineRow{}, false
	}
	return TraceTimelineRow{
		Kind:      TraceTimelineSteer,
		SessionID: e.SessionID,
		TurnID:    e.TurnID,
		EventKind: e.Type,
		Name:      injectedEntryName(m),
		Status:    eventOK,
		Source:    injectedEntrySource(m),
		StartedAt: e.CreatedAt,
		Attrs:     cloneTimelineAttrs(m.Metadata),
		EntrySeqs: []int64{e.Seq},
	}, true
}

// injectedEntryName labels an injected user entry by what injected it.
func injectedEntryName(m agentcore.Message) string {
	switch {
	case isSteerItem(m):
		return "steer"
	case isTaskNoticeItem(m):
		return "task_notice"
	case isInterruptionNote(m):
		return "turn_interrupted"
	case m.Metadata[metaUndo] == true:
		return "undo"
	default:
		return "injected"
	}
}

// injectedEntrySource shows where an injected entry came from: the recorded
// steer source as it is, or the leading "[...]" prefix of its text (deliveries
// and notices carry their source there), unmodified.
func injectedEntrySource(m agentcore.Message) string {
	if src := steerSourceOf(m); src != "" {
		return src
	}
	return leadingBracketPrefix(m.Content)
}

// leadingBracketPrefix returns the "[...]" label at the start of the first
// line of text, or "" when the text does not start with one.
func leadingBracketPrefix(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "[") {
		return ""
	}
	end := strings.Index(text, "]")
	if end <= 1 || strings.ContainsAny(text[:end], "\r\n") {
		return ""
	}
	return text[:end+1]
}

// mergeTimelineRows interleaves event rows with entry rows by time; on equal
// times the event row comes first (as in mergeTrace).
func mergeTimelineRows(eventRows, entryRows []TraceTimelineRow) []TraceTimelineRow {
	out := make([]TraceTimelineRow, 0, len(eventRows)+len(entryRows))
	i, j := 0, 0
	for i < len(eventRows) || j < len(entryRows) {
		if j >= len(entryRows) || (i < len(eventRows) && !entryRows[j].StartedAt.Before(eventRows[i].StartedAt)) {
			out = append(out, eventRows[i])
			i++
			continue
		}
		out = append(out, entryRows[j])
		j++
	}
	return out
}

// linkTimelineEntries fills EntrySeqs from the same event-to-entry join the
// trace page uses (tool/denial by call id, model calls to the turn's assistant
// messages), reusing joinEntriesRefs over a temporary TraceView.
func linkTimelineEntries(rows []TraceTimelineRow, entries []store.Entry) {
	if len(entries) == 0 || len(rows) == 0 {
		return
	}
	refs := make([]entryRef, 0, len(entries))
	for _, e := range entries {
		te := webEntry(e)
		refs = append(refs, entryRef{seq: te.Seq, turnID: te.TurnID, typ: te.Type, callID: te.CallID, at: te.Time})
	}
	view := &TraceView{Events: make([]webEvent, len(rows))}
	for i, r := range rows {
		view.Events[i] = webEvent{
			ID: r.EventID, TurnID: r.TurnID, Kind: r.EventKind, Name: r.Name, Status: r.Status,
			Start: r.StartedAt, DurationMs: r.DurationMs, TTFTMs: r.TTFTMs, Error: r.Error, Attrs: r.Attrs,
		}
	}
	joinEntriesRefs(view, refs)
	for i := range rows {
		if len(rows[i].EntrySeqs) > 0 {
			continue // an entry row already knows its own seq
		}
		rows[i].EntrySeqs = view.Events[i].Entries
	}
}

// cloneTimelineAttrs copies the attrs map so rows never share storage with the
// caller's event map.
func cloneTimelineAttrs(attrs map[string]any) map[string]any {
	if len(attrs) == 0 {
		return nil
	}
	out := make(map[string]any, len(attrs))
	for k, v := range attrs {
		out[k] = v
	}
	return out
}

// TraceTimelineSummarize computes the timeline header summary. ModelCalls,
// ToolCalls and Retries are taken from a when it is given (AnalyzeTrace's
// definitions); the remaining fields come from the rows. Cost only adds the
// attrs.cost_usd of model rows, matching `suga inspect stats`.
func TraceTimelineSummarize(rows []TraceTimelineRow, a *TraceAnalysis) TraceTimelineSummary {
	var s TraceTimelineSummary
	haveTool := false
	for _, r := range rows {
		switch r.Kind {
		case TraceTimelineTurn:
			s.Turns++
		case TraceTimelineModel:
			if r.Issue {
				s.ModelErrors++
			}
			s.CostUSD += attrFloat(r.Attrs["cost_usd"])
			if a == nil {
				s.ModelCalls++
				s.Retries += attrInt(r.Attrs["retries"])
			}
		case TraceTimelineTool:
			if r.Issue {
				s.ToolErrors++
			}
			if !haveTool || r.DurationMs > s.SlowestToolMs {
				s.SlowestTool, s.SlowestToolMs, haveTool = r.Name, r.DurationMs, true
			}
			if a == nil {
				s.ToolCalls++
			}
		case TraceTimelineDenial:
			if a == nil {
				s.ToolCalls++ // AnalyzeTrace counts denial events as tool calls
			}
		}
		s.ApprovalWaitMs += r.WaitMs
	}
	if a != nil {
		s.ModelCalls = a.ModelCalls
		s.ToolCalls = a.ToolCalls
		s.Retries = a.Retries
	}
	return s
}

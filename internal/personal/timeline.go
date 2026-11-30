package personal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// Timeline text limits (runes, including the closing "…").
const (
	timelineRequestRunes = 400
	timelineReplyRunes   = 300
	timelineMemoryRunes  = 120
)

// TimelineOptions narrows a timeline: Limit keeps the newest N nodes (<= 0 =
// all) and Kinds keeps only those node kinds (empty = all).
type TimelineOptions struct {
	Limit int
	Kinds []string
}

// timelineNode is a timeline entry plus the seq of the ledger entry it came
// from, so the handoff section can drop the nodes the "recent requests"
// section already shows.
type timelineNode struct {
	Seq int64
	native.TimelineEntry
}

// BuildTimeline derives the key moments of a session from its visible entries
// (design D1/D2), oldest first. It is shared by the session_timeline tool, the
// handoff package and `suga inspect timeline`.
func BuildTimeline(ctx context.Context, repo *store.Store, sessionID string, opts TimelineOptions) ([]native.TimelineEntry, error) {
	nodes, err := timelineNodes(ctx, repo, sessionID, opts)
	if err != nil {
		return nil, err
	}
	out := make([]native.TimelineEntry, len(nodes))
	for i, n := range nodes {
		out[i] = n.TimelineEntry
	}
	return out, nil
}

// timelineNodes is BuildTimeline with the entry seq kept on every node.
func timelineNodes(ctx context.Context, repo *store.Store, sessionID string, opts TimelineOptions) ([]timelineNode, error) {
	var kindSet map[string]bool
	if len(opts.Kinds) > 0 {
		valid := map[string]bool{}
		for _, k := range native.TimelineKinds() {
			valid[k] = true
		}
		kindSet = map[string]bool{}
		for _, k := range opts.Kinds {
			if !valid[k] {
				return nil, fmt.Errorf("unknown timeline kind %q; use %s", k, strings.Join(native.TimelineKinds(), ", "))
			}
			kindSet[k] = true
		}
	}
	// NoHydrate: reply, request and plan read only what a stub keeps; only the
	// memory results below need their full body.
	entries, err := repo.ListEntries(ctx, sessionID, store.EntryFilter{NoHydrate: true,
		Types: []string{store.EntryUser, store.EntryAssistant, store.EntryTool, store.EntryPlan, store.EntryCompaction}})
	if err != nil {
		return nil, fmt.Errorf("list timeline entries: %w", err)
	}
	masked, err := maskedRangesOf(ctx, repo, sessionID)
	if err != nil {
		return nil, err
	}
	entries = dropMasked(entries, masked)
	turns, err := repo.ListTurns(ctx, sessionID, store.TurnCompleted)
	if err != nil {
		return nil, fmt.Errorf("list completed turns: %w", err)
	}
	done := make(map[string]bool, len(turns))
	for _, t := range turns {
		done[t.ID] = true
	}
	entries = cutAtClear(entries, done)
	if err := hydrateMemoryResults(ctx, repo, sessionID, entries); err != nil {
		return nil, err
	}

	// The reply of a turn is its last assistant entry that has text; the node
	// sits at that entry's seq.
	replySeq := map[string]int64{}
	for _, e := range entries {
		if e.Type != store.EntryAssistant {
			continue
		}
		var m agentcore.Message
		if json.Unmarshal(e.JSON, &m) == nil && strings.TrimSpace(m.Content) != "" {
			replySeq[e.TurnID] = e.Seq
		}
	}

	var nodes []timelineNode
	add := func(e store.Entry, kind, text, ref string) {
		if kindSet != nil && !kindSet[kind] {
			return
		}
		nodes = append(nodes, timelineNode{Seq: e.Seq, TimelineEntry: native.TimelineEntry{
			At: e.CreatedAt, Turn: e.TurnID, Kind: kind, Text: text, Ref: ref}})
	}
	for _, e := range entries {
		ref := messageRef(sessionID, e.Seq)
		switch e.Type {
		case store.EntryUser:
			var m agentcore.Message
			if json.Unmarshal(e.JSON, &m) != nil || m.Role != "user" {
				continue
			}
			if v, _ := m.Metadata[metaSteer].(bool); v {
				if text := strings.TrimSpace(m.Content); text != "" {
					add(e, native.TimelineSteer, timelineLine(text, timelineRequestRunes), ref)
				}
				continue
			}
			// Injected entries (Stop hook replies, deliveries) carry metaInjected
			// but still pass userRequestMessage; they are not what a person asked.
			if _, ok := userRequestMessage(e); !ok {
				continue
			}
			if v, _ := m.Metadata[metaInjected].(bool); v {
				continue
			}
			if text := strings.TrimSpace(m.Content); text != "" {
				add(e, native.TimelineRequest, timelineLine(text, timelineRequestRunes), ref)
			}
		case store.EntryAssistant:
			if replySeq[e.TurnID] != e.Seq {
				continue
			}
			var m agentcore.Message
			if json.Unmarshal(e.JSON, &m) != nil {
				continue
			}
			add(e, native.TimelineReply, timelineLine(firstParagraph(m.Content), timelineReplyRunes), ref)
		case store.EntryPlan:
			if text := planTimelineText(sessionID, string(e.JSON)); text != "" {
				add(e, native.TimelinePlan, timelineLine(text, timelineRequestRunes), "") // not recallable
			}
		case store.EntryTool:
			if text := memoryTimelineText(e); text != "" {
				add(e, native.TimelineMemory, timelineLine(text, timelineMemoryRunes), ref)
			}
		case store.EntryCompaction:
			var rec compactionRecord
			if json.Unmarshal(e.JSON, &rec) != nil || rec.Reason == segmentReasonStart {
				continue
			}
			// Same adoption rule as loadHistory: a break written by a failed or
			// cancelled turn never took effect.
			if e.TurnID != "" && !done[e.TurnID] {
				continue
			}
			text := "换段"
			if rec.Reason != "" {
				text = "换段（" + rec.Reason + "）"
			}
			add(e, native.TimelineSegment, text, ref)
		}
	}
	if opts.Limit > 0 && len(nodes) > opts.Limit {
		nodes = nodes[len(nodes)-opts.Limit:]
	}
	return nodes, nil
}

// cutAtClear keeps the entries from the last adopted clear record on (the
// record included): --clear-ctx is an explicit "start over", so nothing before
// it, the anchor request included, belongs to the timeline.
func cutAtClear(entries []store.Entry, done map[string]bool) []store.Entry {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Type != store.EntryCompaction || (e.TurnID != "" && !done[e.TurnID]) {
			continue
		}
		var rec compactionRecord
		if json.Unmarshal(e.JSON, &rec) == nil && rec.Reason == segmentReasonClear {
			return entries[i:]
		}
	}
	return entries
}

// hydrateMemoryResults reads back the full body of the successful memory tool
// results: a stub keeps only a preview of the output, and the result line the
// timeline parses must be whole. Other entries stay stubs.
func hydrateMemoryResults(ctx context.Context, repo *store.Store, sessionID string, entries []store.Entry) error {
	var at []int
	var picked []store.Entry
	for i, e := range entries {
		if e.Type != store.EntryTool {
			continue
		}
		var m agentcore.Message
		if json.Unmarshal(e.JSON, &m) != nil || m.ToolResult == nil || m.ToolResult.Name != "memory" || m.ToolResult.IsError {
			continue
		}
		at = append(at, i)
		picked = append(picked, e)
	}
	if len(picked) == 0 {
		return nil
	}
	if err := repo.HydrateEntries(ctx, sessionID, picked); err != nil {
		return fmt.Errorf("read memory results: %w", err)
	}
	for j, i := range at {
		entries[i] = picked[j]
	}
	return nil
}

// memoryTimelineText renders a successful memory write ("<action> <scope>:
// <title>", the id when there is no title); "" for any other entry (get and
// search results do not parse, failed and refused writes are errors).
func memoryTimelineText(e store.Entry) string {
	var m agentcore.Message
	if json.Unmarshal(e.JSON, &m) != nil || m.ToolResult == nil || m.ToolResult.Name != "memory" || m.ToolResult.IsError {
		return ""
	}
	content := m.ToolResult.Content
	if content == "" {
		content = m.Content
	}
	change, ok := native.ParseMemoryResult(content)
	if !ok {
		return ""
	}
	label := strings.TrimSpace(change.Title)
	if label == "" {
		label = change.ID
	}
	return change.Action + " " + change.Scope + ": " + label
}

// planTimelineText summarises a plan entry: "5 步（2 完成）▶ <in-progress step>".
func planTimelineText(sessionID, raw string) string {
	plan := latestPlanModel(sessionID, raw)
	if plan == nil || len(plan.Steps) == 0 {
		return ""
	}
	completed, current := 0, ""
	for _, s := range plan.Steps {
		switch s.Status {
		case native.PlanCompleted:
			completed++
		case native.PlanInProgress:
			if current == "" {
				current = s.Step
			}
		}
	}
	text := fmt.Sprintf("%d 步（%d 完成）", len(plan.Steps), completed)
	if current != "" {
		text += planSymbol(native.PlanInProgress) + " " + current
	}
	return text
}

// firstParagraph returns the text up to the first blank line.
func firstParagraph(text string) string {
	text = strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n")
	if i := strings.Index(text, "\n\n"); i >= 0 {
		text = text[:i]
	}
	return text
}

// timelineLine makes node text safe for a one-line list and for the handoff
// package: newlines become spaces, a leading '#' is escaped (so a node can never
// look like a section heading) and the result is cut to limit runes.
func timelineLine(text string, limit int) string {
	text = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(text)
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "#") {
		text = `\` + text
	}
	return truncateRunes(text, limit)
}

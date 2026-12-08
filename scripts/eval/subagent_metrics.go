package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
)

// SubagentMetrics are the parent/child split of one suga run, read from the
// session traces (`suga inspect trace <sid> --json`). It is embedded in Result
// as a pointer: a run without a parent trace carries none of these fields and
// results.jsonl written before they existed decodes with the pointer nil.
//
// Prompt amounts are the trace's input_tokens, which INCLUDE cache read/write
// (see traceCall), so parent, child and the stats total are on one scale.
type SubagentMetrics struct {
	// Parent session: every model event of its trace (compaction and failed
	// calls included); ParentCompactTokens is the purpose=compact part of it.
	ParentCalls          int   `json:"parent_calls"`
	ParentPromptTokens   int64 `json:"parent_prompt_tokens"`
	ParentUncachedTokens int64 `json:"parent_uncached_tokens"`
	ParentCompactTokens  int64 `json:"parent_compact_tokens"`
	// Per turn (one entry per `suga run` of the task): TurnContext is the prompt
	// of the turn's last ok parent model call (null when the turn has none),
	// TurnParentPrompt the prompt summed over the turn's parent model events,
	// TurnHasCompact whether a compaction call ran inside the turn.
	TurnContext      []*int64 `json:"turn_context"`
	TurnParentPrompt []int64  `json:"turn_parent_prompt"`
	TurnHasCompact   []bool   `json:"turn_has_compact"`
	// Sub-agents: AgentCalls counts the `agent` tool events of the parent; the
	// child session of each distinct child_session_id is read on its own.
	AgentCalls        int   `json:"agent_calls"`
	ChildPromptTokens int64 `json:"child_prompt_tokens"`
	ChildCalls        int   `json:"child_calls"`
	// UsageGap = stats prompt (input + cache read + cache write) - (parent +
	// child prompt). A check on the two sources, not a result: non-zero means a
	// call that one side does not see.
	UsageGap int64 `json:"usage_gap"`
	// Re-reads: PostAgentReads counts the read/search calls the parent made after
	// an agent call in the same turn on a path the sub-agent had already read or
	// searched; PostAgentReadsRootless is the part of it whose call named no path
	// (counted as the workspace root); ParentReadCalls is every read/search call
	// of the parent, comparable between variants.
	PostAgentReads         int `json:"post_agent_reads"`
	PostAgentReadsRootless int `json:"post_agent_reads_rootless"`
	ParentReadCalls        int `json:"parent_read_calls"`
}

// traceEvent is one line of `inspect trace --json`, with the fields the
// sub-agent metrics read.
type traceEvent struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	TurnID     string `json:"turn_id"`
	Input      int64  `json:"input_tokens"`
	CacheRead  int64  `json:"cache_read_tokens"`
	CacheWrite int64  `json:"cache_write_tokens"`
	Attrs      struct {
		Purpose        string          `json:"purpose"`
		ChildSessionID string          `json:"child_session_id"`
		TaskID         string          `json:"task_id"` // agent event of a background dispatch
		Kind           string          `json:"kind"`    // task event: "agent" for a sub-agent task
		Target         json.RawMessage `json:"target"`
	} `json:"attrs"`
}

// readTools are the read/search tools whose calls count as re-reads.
var readTools = map[string]bool{
	"file_read": true, "file_grep": true, "file_find": true,
	"file_list": true, "file_symbols": true, "file_refs": true,
}

// parseTraceEvents reads the JSONL trace in file order; lines that are not an
// event object are skipped.
func parseTraceEvents(trace []byte) []traceEvent {
	var evs []traceEvent
	sc := bufio.NewScanner(bytes.NewReader(trace))
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var ev traceEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Kind == "" {
			continue
		}
		evs = append(evs, ev)
	}
	return evs
}

// targets returns the normalized attrs.target paths of a tool event: the value
// is a string or a list of strings (the call's path/dir/paths). An empty result
// means the call named no path.
func (ev traceEvent) targets() []string {
	if len(ev.Attrs.Target) == 0 {
		return nil
	}
	var one string
	if json.Unmarshal(ev.Attrs.Target, &one) == nil {
		if p := normTarget(one); p != "" {
			return []string{p}
		}
		return nil
	}
	var many []string
	var out []string
	if json.Unmarshal(ev.Attrs.Target, &many) == nil {
		for _, s := range many {
			if p := normTarget(s); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// normTarget makes a target comparable: "/" separators, cleaned, no leading
// "./" or trailing "/". "" stays "" (no path); "." is the workspace root.
func normTarget(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

// pathsOverlap reports whether two normalized paths are the same or one is a
// directory prefix of the other. The workspace root "." overlaps everything.
func pathsOverlap(a, b string) bool {
	if a == "." || b == "." || a == b {
		return true
	}
	return strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// turnSplitter assigns the turn_ids of a session trace to the turns of a task.
// A turn is one `suga run`: after each run the trace is read again and the
// turn_ids that were not there before belong to that run. The runner calls
// after once per run (and again after a forced compaction, whose events then
// belong to the turn it follows).
type turnSplitter struct {
	seen map[string]bool
	ids  [][]string // ids[i] = the turn_ids of turn i
}

// after records the new turn_ids of trace for turn (0-based). A nil trace (the
// read failed) still opens the turn so the later turns keep their index.
func (s *turnSplitter) after(turn int, trace []byte) {
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	for len(s.ids) <= turn {
		s.ids = append(s.ids, nil)
	}
	for _, ev := range parseTraceEvents(trace) {
		if ev.TurnID != "" && !s.seen[ev.TurnID] {
			s.seen[ev.TurnID] = true
			s.ids[turn] = append(s.ids[turn], ev.TurnID)
		}
	}
}

// readTrace reads the session's parent trace after a run; nil when the read
// fails (the turn then has no turn_ids and its metrics are null).
func readTrace(bin, sid, ws string, env []string) []byte {
	out, err := runCmd(context.Background(), bin, []string{"inspect", "trace", sid, "--json"}, ws, env)
	if err != nil {
		return nil
	}
	return out
}

// childSessions gives, per event index, the child session of an `agent` tool
// event ("" for any other event or an unresolved one). A foreground dispatch
// carries child_session_id itself. A background one (attrs.task_id) does not:
// its session is on the first kind=task event after it with name == task_id and
// attrs.kind == "agent". Task names restart at t1 in every `suga run`, so they
// are paired by position, never by name alone: the scan stops at the next agent
// event with the same task_id (a later run's dispatch).
func childSessions(evs []traceEvent) []string {
	out := make([]string, len(evs))
	for i, ev := range evs {
		if ev.Kind != "tool" || ev.Name != "agent" {
			continue
		}
		if out[i] = ev.Attrs.ChildSessionID; out[i] != "" || ev.Attrs.TaskID == "" {
			continue
		}
		for _, next := range evs[i+1:] {
			if next.Kind == "tool" && next.Name == "agent" && next.Attrs.TaskID == ev.Attrs.TaskID {
				break
			}
			if next.Kind == "task" && next.Name == ev.Attrs.TaskID && next.Attrs.Kind == "agent" {
				out[i] = next.Attrs.ChildSessionID
				break
			}
		}
	}
	return out
}

// buildSubagentMetrics derives the metrics from the final parent trace.
// turnIDs is the per-turn split (turnSplitter.ids); fetchChild returns the
// trace of a child session; statsPrompt is the stats prompt total
// (input + cache read + cache write). It returns nil when the parent trace has
// no events (nothing to measure).
func buildSubagentMetrics(parent []byte, turnIDs [][]string, fetchChild func(sid string) ([]byte, error), statsPrompt int64) *SubagentMetrics {
	evs := parseTraceEvents(parent)
	if len(evs) == 0 {
		return nil
	}
	m := &SubagentMetrics{
		TurnContext:      make([]*int64, len(turnIDs)),
		TurnParentPrompt: make([]int64, len(turnIDs)),
		TurnHasCompact:   make([]bool, len(turnIDs)),
	}
	turnOf := map[string]int{}
	for i, ids := range turnIDs {
		for _, id := range ids {
			turnOf[id] = i
		}
	}
	var children []string
	sessions := childSessions(evs)
	for i, ev := range evs {
		switch {
		case ev.Kind == "model":
			c := traceCall{Input: ev.Input, CacheRead: ev.CacheRead, CacheWrite: ev.CacheWrite}
			m.ParentCalls++
			m.ParentPromptTokens += ev.Input
			m.ParentUncachedTokens += c.uncached()
			compact := ev.Attrs.Purpose == "compact"
			if compact {
				m.ParentCompactTokens += ev.Input
			}
			if i, ok := turnOf[ev.TurnID]; ok {
				m.TurnParentPrompt[i] += ev.Input
				if compact {
					m.TurnHasCompact[i] = true
				} else if ev.Status == "ok" {
					v := ev.Input
					m.TurnContext[i] = &v // the last ok call of the turn wins
				}
			}
		case ev.Kind == "tool" && ev.Name == "agent":
			m.AgentCalls++
			if sid := sessions[i]; sid != "" && !slices.Contains(children, sid) {
				children = append(children, sid) // one read per distinct child session
			}
		case ev.Kind == "tool" && readTools[ev.Name]:
			m.ParentReadCalls++
		}
	}
	childReads := map[string][]traceEvent{} // child session id -> its read/search events
	for _, sid := range children {
		raw, err := fetchChild(sid)
		if err != nil {
			continue // an unreadable child trace adds nothing; usage_gap shows the hole
		}
		for _, ev := range parseTraceEvents(raw) {
			switch {
			case ev.Kind == "model":
				m.ChildCalls++
				m.ChildPromptTokens += ev.Input
			case ev.Kind == "tool" && readTools[ev.Name]:
				childReads[sid] = append(childReads[sid], ev)
			}
		}
	}
	m.UsageGap = statsPrompt - (m.ParentPromptTokens + m.ChildPromptTokens)
	m.PostAgentReads, m.PostAgentReadsRootless = postAgentReads(evs, childReads)
	return m
}

// postAgentReads counts the parent's re-reads. Walking the parent events in
// trace order, every `agent` event opens (per turn_id) the set of children
// whose reports the parent already holds; a later read/search event of the same
// turn counts when its target overlaps (same path or one is the directory
// prefix of the other, "/" separated) a target of a read/search event of one of
// those children. A call with no target is the workspace root and overlaps any
// child read; it is counted again in the rootless total. A child that read
// nothing (or whose trace could not be read) makes no call a re-read.
//
// A background sub-agent (agent tool background=true) delivers its report only
// when its task ends, later than the dispatch; it is counted as reported from
// the dispatch position, an approximation.
func postAgentReads(parent []traceEvent, childReads map[string][]traceEvent) (total, rootless int) {
	dispatched := map[string][]string{} // turn_id -> child sessions already reported
	sessions := childSessions(parent)
	for i, ev := range parent {
		if ev.Kind != "tool" {
			continue
		}
		if ev.Name == "agent" {
			if sid := sessions[i]; sid != "" {
				dispatched[ev.TurnID] = append(dispatched[ev.TurnID], sid)
			}
			continue
		}
		if !readTools[ev.Name] {
			continue
		}
		own := ev.targets()
		overlaps := false
	children:
		for _, sid := range dispatched[ev.TurnID] {
			for _, cr := range childReads[sid] {
				ct := cr.targets()
				if len(own) == 0 || len(ct) == 0 {
					overlaps = true // a call without a path is the workspace root
					break children
				}
				for _, a := range own {
					for _, b := range ct {
						if pathsOverlap(a, b) {
							overlaps = true
							break children
						}
					}
				}
			}
		}
		if overlaps {
			total++
			if len(own) == 0 {
				rootless++
			}
		}
	}
	return total, rootless
}

// hasSubagentMetrics reports whether any row carries the sub-agent fields, the
// condition for the extra compare.md columns.
func hasSubagentMetrics(rs []Result) bool {
	for _, r := range rs {
		if r.SubagentMetrics != nil {
			return true
		}
	}
	return false
}

// subagentHead and subagentSep are the extra header cells of the variant
// overview, in the order subagentCells fills them.
const (
	subagentHead = " 后续回合父提示量 | 末回合上下文 | 总提示量 | cost_usd | agent_calls | post_agent_reads | 子会话占比% |"
	subagentSep  = "---|---|---|---|---|---|---|"
)

// subagentCells renders the extra overview cells of one variant: each is
// "median (min-max)" over its rows that carry the sub-agent fields ("-" when
// none does).
func subagentCells(rs []Result) string {
	var later, last, total, cost, agents, reads, share []float64
	for _, r := range rs {
		m := r.SubagentMetrics
		if m == nil {
			continue
		}
		var sum int64
		if len(m.TurnParentPrompt) > 1 {
			for _, v := range m.TurnParentPrompt[1:] {
				sum += v
			}
			later = append(later, float64(sum))
		}
		if n := len(m.TurnContext); n > 0 && m.TurnContext[n-1] != nil {
			last = append(last, float64(*m.TurnContext[n-1]))
		}
		total = append(total, float64(r.InputTokens+r.CacheRead+r.CacheWrite))
		cost = append(cost, r.CostUSD)
		agents = append(agents, float64(m.AgentCalls))
		reads = append(reads, float64(m.PostAgentReads))
		if all := m.ParentPromptTokens + m.ChildPromptTokens; all > 0 {
			share = append(share, float64(m.ChildPromptTokens)/float64(all)*100)
		}
	}
	cells := []string{
		medianCell(later, "%.0f"), medianCell(last, "%.0f"), medianCell(total, "%.0f"),
		medianCell(cost, "%.4f"), medianCell(agents, "%.0f"), medianCell(reads, "%.0f"),
		medianCell(share, "%.1f"),
	}
	return " " + strings.Join(cells, " | ") + " |"
}

// medianCell renders vals as "median (min-max)" with the number format f; "-"
// for no values. The median of an even count is the mean of the middle two.
func medianCell(vals []float64, f string) string {
	if len(vals) == 0 {
		return "-"
	}
	s := slices.Clone(vals)
	sort.Float64s(s)
	med := s[len(s)/2]
	if len(s)%2 == 0 {
		med = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	return fmt.Sprintf(f+" ("+f+"-"+f+")", med, s[0], s[len(s)-1])
}

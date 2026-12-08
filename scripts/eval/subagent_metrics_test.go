package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// oldStyleResults is a multi-round, multi-task result set with cache buckets
// and turns but none of the sub-agent fields: the shape of every results.jsonl
// written before the sub-agent metrics existed.
func oldStyleResults() []Result {
	b := []cacheBucket{
		{Bucket: "steady", Calls: 4, Input: 100, CacheRead: 900, Hit: 0.9, CacheReported: true, PrefixTokens: 950, Reuse: 0.95},
		{Bucket: "segment_start", Calls: 1, Input: 500, CacheWrite: 300, CacheReported: true},
	}
	return []Result{
		{Task: "t1", Variant: "a", Repeat: 1, Passed: true, Calls: 6, InputTokens: 600, CacheRead: 900, CacheWrite: 300, CacheHit: 0.5, DurationMs: 9000, TurnMs: 8000, Web: "off", CacheBuckets: b, Turns: []TurnRun{{Turn: 1}, {Turn: 2}}},
		{Task: "t1", Variant: "a", Repeat: 2, Passed: false, Error: "x", Calls: 8, InputTokens: 700, CacheRead: 800, CacheHit: 0.4, DurationMs: 12000, TurnMs: 11000, Web: "off", CacheBuckets: b},
		{Task: "t1", Variant: "b", Repeat: 1, Passed: true, Calls: 5, InputTokens: 400, CacheRead: 1000, CacheHit: 0.7, DurationMs: 7000, TurnMs: 6500, CompactionMs: 200, Web: "off", CacheBuckets: b},
		{Task: "t1", Variant: "b", Repeat: 2, Passed: true, Calls: 5, InputTokens: 420, CacheRead: 1100, CacheHit: 0.7, DurationMs: 7500, TurnMs: 7000, Web: "off"},
	}
}

// TestCompareMdUnchangedWithoutSubagentFields pins compare.md of results with
// none of the sub-agent fields against a golden generated BEFORE the
// sub-agent columns existed: the summary must stay byte for byte as it was.
func TestCompareMdUnchangedWithoutSubagentFields(t *testing.T) {
	out := t.TempDir()
	assert.NoErr(t, writeCompare(out, []*Variant{{Name: "a"}, {Name: "b"}}, oldStyleResults(), nil))
	got, err := os.ReadFile(filepath.Join(out, "compare.md"))
	assert.NoErr(t, err)
	want, err := os.ReadFile(filepath.Join("testdata", "compare-nosubagent-golden.md"))
	assert.NoErr(t, err)
	assert.Eq(t, string(want), string(got))
}

// traceLines joins JSONL trace lines.
func traceLines(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// mdl is a model event of turn tid: ok, prompt = in (cache read cr), optionally
// a compaction call.
func mdl(tid string, in, cr int64, status, purpose string) string {
	return fmt.Sprintf(`{"kind":"model","name":"p","status":%q,"turn_id":%q,"input_tokens":%d,"cache_read_tokens":%d,"attrs":{"purpose":%q}}`,
		status, tid, in, cr, purpose)
}

// tool is a tool event; target "" leaves attrs.target out, child is the
// child_session_id of an agent event.
func tool(tid, name, target, child string) string {
	attrs := []string{}
	if target != "" {
		attrs = append(attrs, fmt.Sprintf(`"target":%q`, target))
	}
	if child != "" {
		attrs = append(attrs, fmt.Sprintf(`"child_session_id":%q`, child))
	}
	return fmt.Sprintf(`{"kind":"tool","name":%q,"status":"ok","turn_id":%q,"attrs":{%s}}`, name, tid, strings.Join(attrs, ","))
}

// bgAgent is an agent event of a background dispatch (task_id, no
// child_session_id); taskEv the kind=task event that names its session.
func bgAgent(tid, taskID string) string {
	return fmt.Sprintf(`{"kind":"tool","name":"agent","status":"ok","turn_id":%q,"attrs":{"task_id":%q}}`, tid, taskID)
}

func taskEv(name, child string) string {
	return fmt.Sprintf(`{"kind":"task","name":%q,"status":"ok","turn_id":"","attrs":{"kind":"agent","child_session_id":%q}}`, name, child)
}

func TestSubagentMetrics(t *testing.T) {
	parent := traceLines(
		mdl("t1", 1000, 600, "ok", ""),
		tool("t1", "agent", "", "c1"),
		tool("t1", "agent", "", "c1"), // the same child twice: its trace is read once
		tool("t1", "agent", "", "c2"),
		tool("t1", "file_read", "a.go", ""),
		mdl("t1", 1500, 1000, "ok", ""),
		mdl("t2", 2000, 0, "ok", ""),
		mdl("t2", 300, 0, "ok", "compact"),
		mdl("t2", 100, 0, "error", ""), // a failed call still counts in the totals
	)
	children := map[string][]byte{
		"c1": traceLines(mdl("x", 700, 0, "ok", ""), mdl("x", 800, 0, "ok", ""), tool("x", "file_read", "a.go", "")),
		"c2": traceLines(mdl("y", 50, 0, "ok", "")),
	}
	fetched := map[string]int{}
	fetch := func(sid string) ([]byte, error) {
		fetched[sid]++
		return children[sid], nil
	}

	t.Run("parent and child sums", func(t *testing.T) {
		m := buildSubagentMetrics(parent, [][]string{{"t1"}, {"t2"}}, fetch, 6500)
		assert.NotNil(t, m)
		assert.Eq(t, 5, m.ParentCalls)
		assert.Eq(t, int64(4900), m.ParentPromptTokens)
		assert.Eq(t, int64(3300), m.ParentUncachedTokens)
		assert.Eq(t, int64(300), m.ParentCompactTokens)
		assert.Eq(t, 3, m.AgentCalls)
		assert.Eq(t, 3, m.ChildCalls)
		assert.Eq(t, int64(1550), m.ChildPromptTokens)
		assert.Eq(t, 1, m.ParentReadCalls)
	})
	t.Run("a child session is read once", func(t *testing.T) {
		assert.Eq(t, 1, fetched["c1"])
		assert.Eq(t, 1, fetched["c2"])
	})
	t.Run("usage_gap is stats prompt minus parent and child", func(t *testing.T) {
		assert.Eq(t, int64(50), buildSubagentMetrics(parent, nil, fetch, 6500).UsageGap)
		assert.Eq(t, int64(-6450), buildSubagentMetrics(parent, nil, fetch, 0).UsageGap)
	})
	t.Run("an unreadable child trace adds nothing", func(t *testing.T) {
		m := buildSubagentMetrics(parent, nil, func(string) ([]byte, error) { return nil, errors.New("gone") }, 4900)
		assert.Eq(t, 0, m.ChildCalls)
		assert.Eq(t, int64(0), m.ChildPromptTokens)
		assert.Eq(t, int64(0), m.UsageGap)
	})
	t.Run("background dispatch: session from the task event, paired by position", func(t *testing.T) {
		// Both runs name their task t1; run 2's t1 must not pick up run 1's session.
		bg := traceLines(
			mdl("t1", 100, 0, "ok", ""),
			bgAgent("t1", "t1"), taskEv("t1", "b1"),
			bgAgent("t1", "t2"), taskEv("t2", "b2"),
			mdl("t2", 200, 0, "ok", ""),
			bgAgent("t2", "t1"), taskEv("t1", "b3"),
			bgAgent("t2", "t9"), // no task event follows: unresolved, adds nothing
		)
		got := map[string]int{}
		kids := map[string][]byte{
			"b1": traceLines(mdl("x", 10, 0, "ok", "")),
			"b2": traceLines(mdl("x", 20, 0, "ok", "")),
			"b3": traceLines(mdl("x", 40, 0, "ok", "")),
		}
		m := buildSubagentMetrics(bg, nil, func(sid string) ([]byte, error) { got[sid]++; return kids[sid], nil }, 0)
		assert.Eq(t, 4, m.AgentCalls)
		assert.Eq(t, map[string]int{"b1": 1, "b2": 1, "b3": 1}, got)
		assert.Eq(t, int64(70), m.ChildPromptTokens)
		assert.Eq(t, 3, m.ChildCalls)
	})
	t.Run("an agent event's own child_session_id wins over a task event", func(t *testing.T) {
		own := `{"kind":"tool","name":"agent","status":"ok","turn_id":"t1","attrs":{"task_id":"t1","child_session_id":"own"}}`
		assert.Eq(t, "own", childSessions(parseTraceEvents(traceLines(own, taskEv("t1", "other"))))[0])
	})
	t.Run("no events means no metrics", func(t *testing.T) {
		assert.Nil(t, buildSubagentMetrics([]byte("[]\n"), nil, fetch, 10))
		assert.Nil(t, buildSubagentMetrics(nil, nil, fetch, 10))
	})
}

func TestTurnSplit(t *testing.T) {
	noChild := func(string) ([]byte, error) { return nil, errors.New("none") }

	t.Run("new turn_ids after each run belong to that run", func(t *testing.T) {
		var s turnSplitter
		s.after(0, traceLines(mdl("t1", 10, 0, "ok", "")))
		s.after(1, traceLines(mdl("t1", 10, 0, "ok", ""), mdl("t2", 20, 0, "ok", ""), mdl("t3", 5, 0, "ok", "")))
		assert.Eq(t, [][]string{{"t1"}, {"t2", "t3"}}, s.ids)
	})
	t.Run("a failed read keeps the later turns' index", func(t *testing.T) {
		var s turnSplitter
		s.after(0, nil)
		s.after(1, traceLines(mdl("t1", 10, 0, "ok", ""), mdl("t2", 20, 0, "ok", "")))
		assert.Eq(t, 2, len(s.ids))
		assert.Eq(t, 0, len(s.ids[0]))
	})
	t.Run("a forced compaction's events join the turn it follows", func(t *testing.T) {
		var s turnSplitter
		s.after(0, traceLines(mdl("t1", 10, 0, "ok", "")))
		s.after(0, traceLines(mdl("t1", 10, 0, "ok", ""), mdl("tc", 7, 0, "ok", "compact")))
		s.after(1, traceLines(mdl("t1", 10, 0, "ok", ""), mdl("tc", 7, 0, "ok", "compact"), mdl("t2", 30, 0, "ok", "")))
		assert.Eq(t, [][]string{{"t1", "tc"}, {"t2"}}, s.ids)
	})
	t.Run("per-turn values: last ok call, prompt sum, compaction, empty turn", func(t *testing.T) {
		trace := traceLines(
			mdl("t1", 100, 0, "ok", ""),
			mdl("t1", 150, 0, "ok", ""),
			mdl("t1", 999, 0, "error", ""), // not ok: never the turn context
			mdl("t2", 400, 0, "ok", ""),
			mdl("t2", 60, 0, "ok", "compact"), // compaction: not the context either
			mdl("t3", 800, 0, "error", ""),    // only failed calls: context is null
			mdl("t9", 5000, 0, "ok", ""),      // a turn_id no turn owns: totals only
		)
		m := buildSubagentMetrics(trace, [][]string{{"t1"}, {"t2"}, {"t3"}, nil}, noChild, 0)
		assert.Eq(t, 4, len(m.TurnContext))
		assert.Eq(t, int64(150), *m.TurnContext[0])
		assert.Eq(t, int64(400), *m.TurnContext[1])
		assert.Nil(t, m.TurnContext[2])
		assert.Nil(t, m.TurnContext[3])
		assert.Eq(t, []int64{1249, 460, 800, 0}, m.TurnParentPrompt)
		assert.Eq(t, []bool{false, true, false, false}, m.TurnHasCompact)
		assert.Eq(t, int64(5000+1249+460+800), m.ParentPromptTokens)
	})
}

func TestPostAgentReads(t *testing.T) {
	// count runs a parent trace against the children's read events.
	count := func(parent []byte, children map[string][]byte) (int, int) {
		reads := map[string][]traceEvent{}
		for sid, raw := range children {
			for _, ev := range parseTraceEvents(raw) {
				if ev.Kind == "tool" && readTools[ev.Name] { // as buildSubagentMetrics collects them
					reads[sid] = append(reads[sid], ev)
				}
			}
		}
		return postAgentReads(parseTraceEvents(parent), reads)
	}
	child := map[string][]byte{"c1": traceLines(tool("x", "file_read", "pkg/a", ""), tool("x", "file_grep", "docs/", ""))}
	dispatch := tool("t1", "agent", "", "c1")

	t.Run("same path and directory prefix either way overlap", func(t *testing.T) {
		got, rootless := count(traceLines(dispatch,
			tool("t1", "file_read", "pkg/a", ""),        // same
			tool("t1", "file_read", "pkg/a/x.go", ""),   // below the child's directory
			tool("t1", "file_list", "docs", ""),         // above... docs/ vs docs: same after cleaning
			tool("t1", "file_find", ".\\pkg\\a\\z", ""), // "./" and "\\" normalized
		), child)
		assert.Eq(t, 4, got)
		assert.Eq(t, 0, rootless)
	})
	t.Run("a parent directory above the child's path overlaps", func(t *testing.T) {
		got, _ := count(traceLines(dispatch, tool("t1", "file_list", "pkg", "")), child)
		assert.Eq(t, 1, got)
	})
	t.Run("a sibling with a shared name prefix does not", func(t *testing.T) {
		got, _ := count(traceLines(dispatch, tool("t1", "file_read", "pkg/ab/x.go", ""), tool("t1", "file_read", "other/x.go", "")), child)
		assert.Eq(t, 0, got)
	})
	t.Run("no target is the workspace root: counted and listed apart", func(t *testing.T) {
		got, rootless := count(traceLines(dispatch, tool("t1", "file_grep", "", ""), tool("t1", "file_read", "pkg/a/x.go", "")), child)
		assert.Eq(t, 2, got)
		assert.Eq(t, 1, rootless)
	})
	t.Run("a child search without a path is the root and overlaps any read", func(t *testing.T) {
		got, _ := count(traceLines(dispatch, tool("t1", "file_read", "elsewhere/q.go", "")),
			map[string][]byte{"c1": traceLines(tool("x", "file_grep", "", ""))})
		assert.Eq(t, 1, got)
	})
	t.Run("only reads after the agent call, in the same turn", func(t *testing.T) {
		got, _ := count(traceLines(
			tool("t1", "file_read", "pkg/a", ""), // before the agent call
			dispatch,
			tool("t2", "file_read", "pkg/a", ""),  // another turn
			tool("t1", "shell_exec", "pkg/a", ""), // not a read/search tool
		), child)
		assert.Eq(t, 0, got)
	})
	t.Run("only the children dispatched so far count", func(t *testing.T) {
		kids := map[string][]byte{
			"c1": traceLines(tool("x", "file_read", "pkg/a", "")),
			"c2": traceLines(tool("y", "file_read", "other", "")),
		}
		got, _ := count(traceLines(
			tool("t1", "agent", "", "c1"),
			tool("t1", "file_read", "other/f.go", ""), // c2 not dispatched yet
			tool("t1", "agent", "", "c2"),
			tool("t1", "file_read", "other/f.go", ""), // now it overlaps c2's read
		), kids)
		assert.Eq(t, 1, got)
	})
	t.Run("a child that read nothing makes no call a re-read", func(t *testing.T) {
		got, rootless := count(traceLines(dispatch, tool("t1", "file_read", "pkg/a", ""), tool("t1", "file_grep", "", "")),
			map[string][]byte{"c1": traceLines(mdl("x", 10, 0, "ok", ""))})
		assert.Eq(t, 0, got)
		assert.Eq(t, 0, rootless)
	})
	t.Run("a background child counts from the dispatch position", func(t *testing.T) {
		bgChild := map[string][]byte{"b1": traceLines(tool("x", "file_read", "pkg/a", ""))}
		parent := traceLines(
			tool("t1", "file_read", "pkg/a", ""), // before the dispatch
			bgAgent("t1", "t1"),
			taskEv("t1", "b1"),
			tool("t1", "file_read", "pkg/a/x.go", ""), // after: a re-read although the report comes later
			tool("t1", "file_read", "docs/y.md", ""),
		)
		got, _ := count(parent, bgChild)
		assert.Eq(t, 1, got)
	})
	t.Run("a target given as a list", func(t *testing.T) {
		list := `{"kind":"tool","name":"file_read","status":"ok","turn_id":"t1","attrs":{"target":["x/y","pkg/a/q.go"]}}`
		got, _ := count(traceLines(dispatch, list), child)
		assert.Eq(t, 1, got)
	})
}

func TestCompareSubagentColumns(t *testing.T) {
	ctx := func(v int64) *int64 { return &v }
	row := func(variant string, later int64, last int64, total int64, agents, reads int, child int64) Result {
		return Result{Task: "t", Variant: variant, InputTokens: total, CostUSD: 0.5, SubagentMetrics: &SubagentMetrics{
			TurnParentPrompt: []int64{999, later}, TurnContext: []*int64{ctx(1), ctx(last)},
			AgentCalls: agents, PostAgentReads: reads, ParentPromptTokens: 100 - child, ChildPromptTokens: child,
		}}
	}
	rs := []Result{
		row("on", 100, 40, 1000, 1, 2, 20),
		row("on", 300, 60, 3000, 3, 4, 40),
		row("on", 200, 50, 2000, 2, 3, 30),
		{Task: "t", Variant: "off", InputTokens: 10}, // no sub-agent fields: cells are "-"
	}
	out := t.TempDir()
	assert.NoErr(t, writeCompare(out, []*Variant{{Name: "on"}, {Name: "off"}}, rs, nil))
	raw, err := os.ReadFile(filepath.Join(out, "compare.md"))
	assert.NoErr(t, err)
	md := string(raw)
	assert.True(t, strings.Contains(md, "| 后续回合父提示量 | 末回合上下文 | 总提示量 | cost_usd | agent_calls | post_agent_reads | 子会话占比% |"), md)
	// median (min-max) over the three rounds of "on".
	assert.True(t, strings.Contains(md, "| 200 (100-300) | 50 (40-60) | 2000 (1000-3000) | 0.5000 (0.5000-0.5000) | 2 (1-3) | 3 (2-4) | 30.0 (20.0-40.0) |"), md)
	assert.True(t, strings.Contains(md, "| - | - | - | - | - | - | - |\n"), md) // "off" has no sub-agent fields
	t.Run("median of an even count is the mean of the middle two", func(t *testing.T) {
		assert.Eq(t, "2 (1-4)", medianCell([]float64{4, 1, 3, 1}, "%.0f"))
		assert.Eq(t, "-", medianCell(nil, "%.0f"))
	})
}

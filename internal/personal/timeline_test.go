package personal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// memResult appends a memory tool result entry.
func (f *forkFixture) memResult(sid, turn, content string, isErr bool) int64 {
	return f.add(sid, turn, store.EntryTool, agentcore.Message{Role: "tool",
		ToolResult: &agentcore.ToolResult{CallID: "c", Name: "memory", Content: content, IsError: isErr}})
}

// plan appends a plan entry.
func (f *forkFixture) plan(sid, turn string, steps ...[2]string) int64 {
	var list []map[string]string
	for _, s := range steps {
		list = append(list, map[string]string{"step": s[0], "status": s[1]})
	}
	return f.add(sid, turn, store.EntryPlan, map[string]any{"turn_id": turn, "plan": list})
}

func (f *forkFixture) timeline(sid string, opts TimelineOptions) []native.TimelineEntry {
	f.t.Helper()
	got, err := BuildTimeline(f.ctx, f.repo, sid, opts)
	assert.Require(f.t, assert.NoErr(f.t, err))
	return got
}

// kindText renders nodes as "kind:text" for compact assertions.
func kindText(nodes []native.TimelineEntry) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Kind + ":" + n.Text
	}
	return out
}

func kindsOf(nodes []native.TimelineEntry) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Kind
	}
	return out
}

func TestBuildTimeline(t *testing.T) {
	t.Run("mixed session", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		f.start("s")
		f.turn("s", "t1", store.TurnCompleted)
		f.msg("s", "t1", "user", "first request\n## heading line\nmore")
		f.add("s", "t1", store.EntryUser, agentcore.Message{Role: "user", Content: "hook said go on",
			Metadata: map[string]any{metaInjected: true}})
		f.add("s", "t1", store.EntryUser, agentcore.Message{Role: "user", Content: "steer text",
			Metadata: map[string]any{metaSteer: true}})
		f.add("s", "t1", store.EntryUser, agentcore.Message{Role: "user", Content: "task done notice",
			Metadata: map[string]any{metaTaskNotice: true}})
		f.plan("s", "t1", [2]string{"a", "completed"}, [2]string{"b", "completed"}, [2]string{"doing the c part", "in_progress"},
			[2]string{"d", "pending"}, [2]string{"e", "pending"})
		f.memResult("s", "t1", "Saved memory mem-one (project): Has title\nkind: fact", false)
		f.memResult("s", "t1", "Updated memory mem-two (user): \nkind: fact", false)
		f.memResult("s", "t1", "memory: write failed", true)
		f.memResult("s", "t1", "memory write denied by governance: tainted session", false)
		f.memResult("s", "t1", "# Some entry\nid: mem-one · kind: fact", false) // action=get
		f.add("s", "", store.EntryCompaction, compactionRecord{Reason: segmentReasonThreshold, FirstKeptSeq: 1})
		f.add("s", "", store.EntryCompaction, compactionRecord{FirstKeptSeq: 1}) // old record, no reason
		f.msg("s", "t1", "assistant", "first para\nsecond line\n\nsecond para")
		f.turn("s", "t2", store.TurnFailed)
		f.msg("s", "t2", "user", "# failed turn request")
		f.add("s", "t2", store.EntryCompaction, compactionRecord{Reason: segmentReasonThreshold, FirstKeptSeq: 1})

		got := f.timeline("s", TimelineOptions{})
		assert.Eq(t, []string{"request", "steer", "plan", "memory", "memory", "segment", "segment", "reply", "request"}, kindsOf(got))
		text := kindText(got)
		assert.Eq(t, "request:first request ## heading line more", text[0])
		assert.Eq(t, "steer:steer text", text[1])
		assert.Eq(t, "plan:5 步（2 完成）▶ doing the c part", text[2])
		assert.Eq(t, "", got[2].Ref)
		assert.Eq(t, "memory:add project: Has title", text[3])
		assert.Eq(t, "memory:replace user: mem-two", text[4])
		assert.Eq(t, "segment:换段（threshold）", text[5])
		assert.Eq(t, "segment:换段", text[6])
		assert.Eq(t, "reply:first para second line", text[7])
		assert.Eq(t, `request:\# failed turn request`, text[8])
		assert.Eq(t, "s/2", got[0].Ref)
		for _, n := range got {
			assert.False(t, strings.Contains(n.Text, "\n"))
			assert.NotContains(t, n.Text, "hook said")
			assert.NotContains(t, n.Text, "task done")
		}
	})

	t.Run("truncation", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		f.turn("s", "t1", store.TurnCompleted)
		f.msg("s", "t1", "user", strings.Repeat("字", 401))
		f.msg("s", "t1", "assistant", strings.Repeat("答", 350))
		f.memResult("s", "t1", "Saved memory mem-long (project): "+strings.Repeat("记", 200), false)
		got := f.timeline("s", TimelineOptions{})
		assert.Require(t, assert.Eq(t, 3, len(got)))
		assert.Eq(t, strings.Repeat("字", 399)+"…", got[0].Text)
		assert.Eq(t, 400, len([]rune(got[0].Text)))
		memory := got[1]
		if memory.Kind != native.TimelineMemory {
			memory = got[2]
		}
		assert.Eq(t, 120, len([]rune(memory.Text)))
		for _, n := range got {
			if n.Kind == native.TimelineReply {
				assert.Eq(t, strings.Repeat("答", 299)+"…", n.Text)
			}
		}
		// A request of exactly the limit is untouched.
		f.turn("s", "t2", store.TurnCompleted)
		f.msg("s", "t2", "user", strings.Repeat("x", 400))
		got = f.timeline("s", TimelineOptions{Kinds: []string{native.TimelineRequest}})
		assert.Eq(t, strings.Repeat("x", 400), got[len(got)-1].Text)
	})

	t.Run("rewind hides the masked turns", func(t *testing.T) {
		f := newForkFixture(t)
		f.threeTurns("s")
		assert.Eq(t, 3, len(f.timeline("s", TimelineOptions{Kinds: []string{"request"}})))
		f.rewind("s", 4) // keeps t1 and t2
		got := f.timeline("s", TimelineOptions{})
		assert.Eq(t, 4, len(got))
		for _, n := range got {
			assert.NotContains(t, n.Text, "3")
		}
	})

	t.Run("clear boundary", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		f.start("s")
		f.turn("s", "t1", store.TurnCompleted)
		f.msg("s", "t1", "user", "before clear")
		f.msg("s", "t1", "assistant", "answer before")
		f.add("s", "", store.EntryCompaction, compactionRecord{Reason: segmentReasonClear, FirstKeptSeq: 4})
		f.turn("s", "t2", store.TurnCompleted)
		f.msg("s", "t2", "user", "after clear")
		got := f.timeline("s", TimelineOptions{})
		assert.Eq(t, []string{"segment:换段（clear）", "request:after clear"}, kindText(got))
	})

	t.Run("fork matches the source up to the target turn", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		f.start("s")
		for i := 1; i <= 3; i++ {
			id := fmt.Sprintf("t%d", i)
			f.turn("s", id, store.TurnCompleted)
			f.msg("s", id, "user", fmt.Sprintf("request number %d", i))
			f.msg("s", id, "assistant", fmt.Sprintf("answer %d", i))
		}
		res := f.mustFork("s", "2")
		type key struct{ at, kind, text string }
		keys := func(nodes []native.TimelineEntry) []key {
			var out []key
			for _, n := range nodes {
				out = append(out, key{n.At.String(), n.Kind, n.Text})
			}
			return out
		}
		src := f.timeline("s", TimelineOptions{})
		// The source nodes of turns 1 and 2 (fork target turn 2 is excluded:
		// the fork keeps what precedes it).
		var want []native.TimelineEntry
		for _, n := range src {
			if n.Turn == "t1" {
				want = append(want, n)
			}
		}
		got := f.timeline(res.SessionID, TimelineOptions{})
		assert.Require(t, assert.Eq(t, 2, len(got)))
		assert.Eq(t, keys(want), keys(got))
	})

	t.Run("a running turn only shows its request", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		f.turn("s", "t1", store.TurnRunning)
		f.msg("s", "t1", "user", "working on it")
		assert.Eq(t, []string{"request:working on it"}, kindText(f.timeline("s", TimelineOptions{})))
	})

	t.Run("a segment inside a turn sits between request and reply", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		f.turn("s", "t1", store.TurnCompleted)
		f.msg("s", "t1", "user", "long task")
		f.add("s", "t1", store.EntryCompaction, compactionRecord{Reason: segmentReasonThreshold, FirstKeptSeq: 1})
		f.msg("s", "t1", "assistant", "finished")
		assert.Eq(t, []string{"request", "segment", "reply"}, kindsOf(f.timeline("s", TimelineOptions{})))
	})

	t.Run("limit and kinds", func(t *testing.T) {
		f := newForkFixture(t)
		f.session("s")
		for i := 1; i <= 4; i++ {
			id := fmt.Sprintf("t%d", i)
			f.turn("s", id, store.TurnCompleted)
			f.msg("s", id, "user", fmt.Sprintf("req %d", i))
			f.msg("s", id, "assistant", fmt.Sprintf("rep %d", i))
		}
		got := f.timeline("s", TimelineOptions{Limit: 3})
		assert.Eq(t, []string{"reply:rep 3", "request:req 4", "reply:rep 4"}, kindText(got))
		got = f.timeline("s", TimelineOptions{Limit: 2, Kinds: []string{"request"}})
		assert.Eq(t, []string{"request:req 3", "request:req 4"}, kindText(got))
		_, err := BuildTimeline(f.ctx, f.repo, "s", TimelineOptions{Kinds: []string{"bogus"}})
		assert.ErrMsg(t, err, `unknown timeline kind "bogus"; use request, steer, reply, plan, memory, segment`)
	})
}

func TestLedgerTimeline(t *testing.T) {
	t.Run("unbound ledger", func(t *testing.T) {
		_, err := NewLedger("").Timeline(withObserveScope(context.Background(), "s", "t"), native.TimelineQuery{})
		assert.ErrMsg(t, err, "session_timeline: no session store bound")
	})
	f := newForkFixture(t)
	l := NewLedger("")
	l.bind(f.repo)
	for _, sid := range []string{"s1", "s2"} {
		f.session(sid)
		f.turn(sid, "t-"+sid, store.TurnCompleted)
		f.msg(sid, "t-"+sid, "user", "request of "+sid)
	}
	t.Run("no current session", func(t *testing.T) {
		_, err := l.Timeline(context.Background(), native.TimelineQuery{})
		assert.ErrMsg(t, err, "session_timeline: no current session")
	})
	t.Run("only the session of ctx", func(t *testing.T) {
		got, err := l.Timeline(withObserveScope(context.Background(), "s1", "t"), native.TimelineQuery{})
		assert.NoErr(t, err)
		assert.Eq(t, []string{"request:request of s1"}, kindText(got))
	})
}

// TestTimelineOrigin runs session_timeline as a model tool call in a real turn:
// the result holds the first turn's request, and the session is not tainted.
func TestTimelineOrigin(t *testing.T) {
	repo := openObserveRepo(t)
	ledger := NewLedger(shortTempDir(t))
	reg := tools.NewRegistry()
	reg.Register(native.NewSessionTimelineTool(ledger))
	runner, err := New(Config{Repository: repo, Ledger: ledger, Tools: reg, Model: "m", ProviderName: "p", Provider: mock.NewProvider(
		mock.Final("ok one"),
		mock.ToolCall("c1", "session_timeline", map[string]any{}),
		mock.Final("done"),
	)})
	assert.Require(t, assert.NoErr(t, err))
	ctx := context.Background()
	first, err := runner.Run(ctx, RunRequest{Prompt: "please refactor the parser module"})
	assert.Require(t, assert.NoErr(t, err))
	_, err = runner.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "now check the plan"})
	assert.Require(t, assert.NoErr(t, err))

	entries, err := repo.ListEntries(ctx, first.SessionID, store.EntryFilter{Types: []string{store.EntryTool}})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Eq(t, 1, len(entries)))
	var msg agentcore.Message
	assert.NoErr(t, json.Unmarshal(entries[0].JSON, &msg))
	assert.False(t, msg.ToolResult.IsError, msg.ToolResult.Content)
	assert.StrContains(t, msg.ToolResult.Content, "please refactor the parser module")
	sess, err := repo.GetSession(ctx, first.SessionID)
	assert.NoErr(t, err)
	assert.Nil(t, sess.Meta[metaTaintedAt])
}

package chat

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// TestChatTasksApprovals: a task whose worker waits for an approval says so and
// how many requests wait; a task without one keeps its plain line.
func TestChatTasksApprovals(t *testing.T) {
	now := time.Date(2026, 12, 2, 11, 0, 0, 0, time.Local)
	line := func(approvals int) string {
		return BuildChatTasks(testTranslator, []tasks.Info{{
			ID: "t1", Kind: "agent", Summary: "agent: fix the parser", Status: tasks.Running,
			Started: now, Approvals: approvals,
		}}, now, false)
	}

	t.Run("a waiting approval is shown with its count", func(t *testing.T) {
		assert.StrContains(t, line(1), "等待审批（1）")
		assert.StrContains(t, line(3), "等待审批（3）")
	})

	t.Run("no waiting approval adds nothing", func(t *testing.T) {
		got := line(0)
		assert.StrContains(t, got, "agent: fix the parser")
		assert.NotContains(t, got, "等待审批")
	})

	t.Run("the English catalog words it its own way", func(t *testing.T) {
		en := enTranslator(t)
		got := BuildChatTasks(en, []tasks.Info{{ID: "t1", Kind: "agent", Summary: "agent: x", Status: tasks.Running,
			Started: now, Approvals: 2}}, now, false)
		assert.StrContains(t, got, "waiting for approval (2)")
	})
}

// TestDiffRecordsWorkerChanges: only a successful worker write reaches the :diff
// list, and its entry names the worker as the source (design D6, V6).
func TestDiffRecordsWorkerChanges(t *testing.T) {
	change := changeOf("file_write", "a.go", "a\n", "b\n")
	workerEvent := func(agent string, change *diffview.Change) personal.Event {
		return personal.Event{Kind: "agent_change", ToolName: "file_write", Agent: agent, Change: change}
	}

	t.Run("a successful write is remembered with its worker", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.BeginTurn()
		r.Handle(workerEvent("fix the parser", change))
		assert.Require(t, assert.Eq(t, 1, len(r.changes)))
		assert.Eq(t, "fix the parser", r.changeSources[0].worker)
		r.ShowDiff("")
		assert.StrContains(t, out.String(), "[worker: fix the parser] 的改动")
	})

	t.Run("the English catalog words it its own way", func(t *testing.T) {
		assert.StrContains(t, enTranslator(t).T("cmd.diff.worker", map[string]any{"worker": "w1"}), "[worker: w1] changed")
	})

	t.Run("an event without a change adds nothing", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.BeginTurn()
		r.Handle(personal.Event{Kind: "agent_change", ToolName: "file_write", Agent: "w"})
		assert.Empty(t, r.changes)
	})

	t.Run("a main-session change keeps its head line", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.BeginTurn()
		r.showToolResult(change, "file_write")
		out.Reset()
		r.ShowDiff("")
		assert.NotContains(t, out.String(), "[worker:")
		assert.StrContains(t, out.String(), "diff a.go")
	})

	t.Run("with chat.diff off nothing is remembered", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: false, DiffLines: 20})
		r.BeginTurn()
		r.Handle(workerEvent("w", change))
		assert.Empty(t, r.changes)
	})
}

// TestDiffTaskFiles: a background worker's writes are listed from the "files"
// label of its task when that task ends, each task once, with no diff of its own.
func TestDiffTaskFiles(t *testing.T) {
	ended := tasks.Info{
		ID: "t1", Kind: "agent", Summary: "agent: fix the parser", Status: tasks.Exited,
		Labels: map[string]string{"cwd": "/ws/sub", "files": `["/ws/sub/a.go","/ws/sub/b.go"]`},
	}

	t.Run("the ended task lists its files", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.AgentTaskSummaries([]tasks.Info{ended})
		assert.Eq(t, 1, len(r.changes))
		r.ShowDiff("")
		got := out.String()
		assert.StrContains(t, got, "[worker: /ws/sub] 写入的文件（2 个）")
		assert.StrContains(t, got, "a.go")
		assert.StrContains(t, got, "b.go")
	})

	t.Run("the same task is listed once", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.AgentTaskSummaries([]tasks.Info{ended})
		r.AgentTaskSummaries([]tasks.Info{ended})
		assert.Eq(t, 1, len(r.changes))
	})

	t.Run("a task without files adds nothing", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.AgentTaskSummaries([]tasks.Info{{ID: "t2", Kind: "agent", Summary: "agent: read only"}})
		r.AgentTaskSummaries([]tasks.Info{{ID: "t3", Kind: "agent", Summary: "agent: empty", Labels: map[string]string{"files": "[]"}}})
		r.AgentTaskSummaries([]tasks.Info{{ID: "t4", Kind: "agent", Summary: "agent: bad", Labels: map[string]string{"files": "{not json"}}})
		assert.Empty(t, r.changes)
	})

	t.Run("the files label without a cwd names the agent", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
		r.AgentTaskSummaries([]tasks.Info{{ID: "t5", Kind: "agent", Summary: "agent: tidy", Labels: map[string]string{"files": `["/ws/a.go"]`}}})
		r.ShowDiff("")
		assert.StrContains(t, out.String(), "[worker: tidy] 写入的文件（1 个）")
	})

	t.Run("with chat.diff off nothing is listed", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Diff: false})
		r.AgentTaskSummaries([]tasks.Info{ended})
		assert.Empty(t, r.changes)
	})
}

// TestDiffMixedSourcesNumbering: a worker entry and a main-session entry live in
// one numbered list, so :diff N picks the one the number names.
func TestDiffMixedSourcesNumbering(t *testing.T) {
	var out bytes.Buffer
	r := newRenderer(rendererOptions{Out: &out, Diff: true, DiffLines: 20})
	r.BeginTurn()
	r.showToolResult(changeOf("file_write", "own.go", "a\n", "b\n"), "file_write")
	r.Handle(personal.Event{Kind: "agent_change", Agent: "w1", Change: changeOf("file_write", "w.go", "a\n", "b\n")})
	out.Reset()
	r.ShowDiff("1")
	assert.StrContains(t, out.String(), "#1 diff own.go")
	assert.NotContains(t, out.String(), "[worker:")
	out.Reset()
	r.ShowDiff("2")
	assert.StrContains(t, out.String(), "#2 diff w.go")
	assert.StrContains(t, out.String(), "[worker: w1] 的改动")
}

// TestRewindWorkerNote: after a rewind chat names the worker checkpoints that are
// still newer than the point it rewound to, and the undo that takes them back. A
// conversation-only rewind says nothing (it touches no file).
func TestRewindWorkerNote(t *testing.T) {
	point := time.Now().Add(-time.Minute)
	row := func(label string, at time.Time) personal.WorkerCheckpoint {
		return personal.WorkerCheckpoint{Label: label, Checkpoint: personal.Checkpoint{StartedAt: at}}
	}

	t.Run("the checkpoints after the point are listed", func(t *testing.T) {
		rows := []personal.WorkerCheckpoint{row("w1", point.Add(time.Second)), row("w0", point.Add(-time.Second))}
		kept := workerCheckpointsSince(rows, point)
		assert.Eq(t, 1, len(kept))
		assert.Eq(t, "w1", kept[0].Label)
		got := BuildRewindWorkerNote(testTranslator, kept)
		assert.StrContains(t, got, "回退不包含 worker 的写入")
		assert.StrContains(t, got, "w:w1")
		assert.StrContains(t, got, ":undo w:w1")
	})

	t.Run("nothing after the point says nothing", func(t *testing.T) {
		assert.Eq(t, "", BuildRewindWorkerNote(testTranslator, nil))
		assert.Eq(t, "", BuildRewindWorkerNote(testTranslator, workerCheckpointsSince(
			[]personal.WorkerCheckpoint{row("w0", point.Add(-time.Second))}, point)))
	})

	t.Run("a conversation-only rewind asks for no listing", func(t *testing.T) {
		s, out := undoTestState(t)
		withWorkerCheckpoints(t, []personal.WorkerCheckpoint{row("w1", point)}, nil)
		assert.Eq(t, "", s.rewindWorkerNote(personal.RewindPlan{Scope: personal.RewindScopeConversation}))
		assert.Eq(t, "", out.String())
	})
}

// TestParseWorkerUndoArgBoundaries pins the characters a label may hold: the ones
// a session id and its clash suffix use, nothing that could reach the terminal.
func TestParseWorkerUndoArgBoundaries(t *testing.T) {
	for _, arg := range []string{"w:a1b-1", "w:ABCDEF", "w:002-3k", "w:002-3k.10"} {
		t.Run(arg, func(t *testing.T) {
			_, ok := parseWorkerUndoArg(arg)
			assert.True(t, ok)
		})
	}
	for _, arg := range []string{"w:a b", "w:a/b", "w:a;b", "w:--", "w:..", "w:a_b"} {
		t.Run(arg, func(t *testing.T) {
			_, ok := parseWorkerUndoArg(arg)
			assert.False(t, ok)
		})
	}
}

// TestWorkerCheckpointsSinceKeepsTheBoundary: a checkpoint that started in the
// same instant as the rewind point is still after it, so it stays listed.
func TestWorkerCheckpointsSinceKeepsTheBoundary(t *testing.T) {
	at := time.Now()
	rows := []personal.WorkerCheckpoint{{Label: "w1", Checkpoint: personal.Checkpoint{StartedAt: at}}}
	assert.Eq(t, 1, len(workerCheckpointsSince(rows, at)))
	assert.Eq(t, 0, len(workerCheckpointsSince(rows, at.Add(time.Nanosecond))))
}

// TestTaskFilesLabel: the label is a JSON array of paths; a malformed one lists
// nothing and blank paths are dropped.
func TestTaskFilesLabel(t *testing.T) {
	assert.Eq(t, []string{"/a.go", "b.go"}, taskFilesLabel(tasks.Info{Labels: map[string]string{"files": `["/a.go"," b.go "]`}}))
	assert.Empty(t, taskFilesLabel(tasks.Info{Labels: map[string]string{"files": `[""]`}}))
	assert.Empty(t, taskFilesLabel(tasks.Info{Labels: map[string]string{"files": "{not json"}}))
	assert.Empty(t, taskFilesLabel(tasks.Info{}))
	assert.True(t, strings.Contains(taskWorkerName(tasks.Info{Labels: map[string]string{"cwd": "/ws"}}), "/ws"))
}

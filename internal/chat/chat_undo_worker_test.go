package chat

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
)

// withRunningWorkers installs the list of this session's running workers for one
// test and restores the process registry afterwards.
func withRunningWorkers(t *testing.T, ids ...string) {
	t.Helper()
	previous := runningWorkers
	runningWorkers = func(string) []string { return ids }
	t.Cleanup(func() { runningWorkers = previous })
}

// withWorkerCheckpoints installs the worker checkpoint read for one test.
func withWorkerCheckpoints(t *testing.T, rows []personal.WorkerCheckpoint, err error) {
	t.Helper()
	previous := workerCheckpointsRead
	workerCheckpointsRead = func(*chatState) ([]personal.WorkerCheckpoint, error) { return rows, err }
	t.Cleanup(func() { workerCheckpointsRead = previous })
}

// undoTestState is a chatState whose commands write into one buffer, so a test
// can read what a command answered without a terminal.
func undoTestState(t *testing.T) (*chatState, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	source, err := newChatInputSource(context.Background(), strings.NewReader(""), &buf)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = source.Close() })
	s := &chatState{
		ctx: context.Background(), source: source, stderr: &buf, sessionID: "sid",
		render: newRenderer(rendererOptions{Out: &buf, Err: &buf}),
	}
	return s, &buf
}

// TestParseWorkerUndoLabel: the label of ":undo w:<标签>" is the short worker
// name, with the -N suffix two workers of one prefix get and the .N turn of a
// worker with several checkpoints.
func TestParseWorkerUndoLabel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		arg   string
		want  string
		valid bool
	}{
		{name: "label", arg: "w:w1", want: "w1", valid: true},
		{name: "label with a clash suffix", arg: "w:002-3k-2", want: "002-3k-2", valid: true},
		{name: "label with a turn", arg: "w:w1.2", want: "w1.2", valid: true},
		{name: "digits only", arg: "w:0023ab", want: "0023ab", valid: true},
		{name: "empty label", arg: "w:"},
		{name: "empty turn", arg: "w:w1."},
		{name: "turn zero", arg: "w:w1.0"},
		{name: "turn is not a number", arg: "w:w1.x"},
		{name: "a path is not a label", arg: "w:../etc"},
		{name: "a control byte is not a label", arg: "w:w1\x1b[2J"},
		{name: "without the prefix", arg: "w1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseWorkerUndoArg(tc.arg)
			assert.Eq(t, tc.valid, ok)
			if ok {
				assert.Eq(t, tc.want, got)
			}
		})
	}
}

// TestParseUndoCommandWorker: :undo takes the worker label in place of the turn
// count, and force next to it.
func TestParseUndoCommandWorker(t *testing.T) {
	for _, tc := range []struct {
		name  string
		line  string
		want  undoCommand
		valid bool
	}{
		{name: "worker", line: ":undo w:w1", want: undoCommand{n: 1, worker: "w1"}, valid: true},
		{name: "worker with a turn", line: ":undo w:w1.2", want: undoCommand{n: 1, worker: "w1.2"}, valid: true},
		{name: "worker and force", line: ":undo w:w1 force", want: undoCommand{n: 1, worker: "w1", force: true}, valid: true},
		{name: "force before the worker", line: ":undo force w:w1.2", want: undoCommand{n: 1, worker: "w1.2", force: true}, valid: true},
		{name: "a count and a worker", line: ":undo 2 w:w1"},
		{name: "a worker and a count", line: ":undo w:w1 2"},
		{name: "two workers", line: ":undo w:w1 w:w2"},
		{name: "empty label", line: ":undo w:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseUndoCommand(tc.line)
			assert.Eq(t, tc.valid, ok)
			if ok {
				assert.Eq(t, tc.want, got)
			}
		})
	}
}

// TestUndoMainTurnRefusedWhileWorkerRuns: a worker of this session still writes
// while it runs, so restoring the turn under it is refused and names the
// workers; without one the undo goes on to its usual preview.
func TestUndoMainTurnRefusedWhileWorkerRuns(t *testing.T) {
	t.Run("a running worker refuses the undo", func(t *testing.T) {
		s, out := undoTestState(t)
		withRunningWorkers(t, "sg_aaa111")
		s.runUndo(undoCommand{n: 1})
		assert.StrContains(t, out.String(), "有 worker 正在运行（sg_aaa111）")
		assert.NotContains(t, out.String(), testTranslator.T("cmd.undo.none"))
	})

	t.Run("several running workers are all listed", func(t *testing.T) {
		s, out := undoTestState(t)
		withRunningWorkers(t, "sg_aaa111", "sg_bbb222")
		s.runUndo(undoCommand{n: 1})
		assert.StrContains(t, out.String(), "sg_aaa111、sg_bbb222")
	})

	t.Run("no running worker falls through to the checkpoint read", func(t *testing.T) {
		s, out := undoTestState(t)
		withRunningWorkers(t)
		// The state has no runner: the read fails and that failure is what the
		// command answers, which is proof the refusal above did not fire.
		s.runUndo(undoCommand{n: 1})
		assert.NotContains(t, out.String(), "有 worker 正在运行")
	})
}

// TestSelectWorkerRowsByLabel: a label with a turn number picks that turn, a bare
// label every checkpoint of that worker, and an unknown label nothing.
func TestSelectWorkerRowsByLabel(t *testing.T) {
	rows := []personal.WorkerCheckpoint{
		{Label: "w1.2", Checkpoint: personal.Checkpoint{TurnID: "turn-2"}},
		{Label: "w1.1", Checkpoint: personal.Checkpoint{TurnID: "turn-1"}},
		{Label: "w2", Checkpoint: personal.Checkpoint{TurnID: "turn-3"}},
	}
	turnIDs := func(got []personal.WorkerCheckpoint) []string {
		out := make([]string, 0, len(got))
		for _, row := range got {
			out = append(out, row.TurnID)
		}
		return out
	}

	t.Run("one turn", func(t *testing.T) {
		assert.Eq(t, []string{"turn-1"}, turnIDs(selectWorkerRows(rows, "w1.1")))
	})
	t.Run("every turn of the worker", func(t *testing.T) {
		assert.Eq(t, []string{"turn-2", "turn-1"}, turnIDs(selectWorkerRows(rows, "w1")))
	})
	t.Run("another worker is not this prefix", func(t *testing.T) {
		assert.Eq(t, []string{"turn-3"}, turnIDs(selectWorkerRows(rows, "w2")))
	})
	t.Run("an unknown label selects nothing", func(t *testing.T) {
		assert.Empty(t, selectWorkerRows(rows, "w9"))
	})
}

// TestChatUndoWorkerMissing: a label without a checkpoint is reported with the
// label, so the person can copy the one :checkpoints showed.
func TestChatUndoWorkerMissing(t *testing.T) {
	s, out := undoTestState(t)
	withWorkerCheckpoints(t, nil, nil)
	s.runUndo(undoCommand{n: 1, worker: "w9"})
	assert.StrContains(t, out.String(), "没有 worker w:w9 的检查点")
}

// TestChatUndoWorkerReadError: a failed read of the worker checkpoints is shown
// as a command error and changes nothing.
func TestChatUndoWorkerReadError(t *testing.T) {
	s, out := undoTestState(t)
	withWorkerCheckpoints(t, nil, errors.New("snapshot tree is broken"))
	s.runUndo(undoCommand{n: 1, worker: "w1"})
	assert.StrContains(t, out.String(), "snapshot tree is broken")
}

// TestWorkerUndoErrorKey: a worker that still runs is refused with its own text,
// every other failure keeps its message.
func TestWorkerUndoErrorKey(t *testing.T) {
	assert.Eq(t, undoWorkerRunningKey, workerUndoErrorKey(errors.Join(personal.ErrWorkerRunning, errors.New("w1"))))
	assert.Eq(t, "", workerUndoErrorKey(errors.New("boom")))
}

// TestBuildCheckpointsAll: the main session's turns and those of its workers are
// one list, newest turn first, and the worker rows name the undo that takes them
// back.
func TestBuildCheckpointsAll(t *testing.T) {
	base := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	mainRow := func(turn string, at time.Time) personal.Checkpoint {
		return personal.Checkpoint{TurnID: turn, StartedAt: at, Calls: 1, Files: 1, Bytes: 100,
			Items: []personal.CheckpointItem{{Meta: personal.SnapshotMeta{Rel: "a.txt", Size: 100},
				Action: personal.CheckpointActionRestore}}}
	}
	workerRow := func(label, turn string, at time.Time) personal.WorkerCheckpoint {
		return personal.WorkerCheckpoint{Label: label, ChildID: "child-" + label, Checkpoint: personal.Checkpoint{
			TurnID: turn, StartedAt: at, Calls: 1, Files: 2, Bytes: 300,
			Items: []personal.CheckpointItem{{Meta: personal.SnapshotMeta{Rel: "b.txt", Size: 300},
				Action: personal.CheckpointActionRestore}},
		}}
	}

	t.Run("both lists are merged newest first", func(t *testing.T) {
		rows := []personal.Checkpoint{mainRow("turn-new", base.Add(2*time.Minute)), mainRow("turn-old", base)}
		workers := []personal.WorkerCheckpoint{workerRow("w1", "worker-turn", base.Add(time.Minute))}
		got := BuildCheckpointsAll(testTranslator, rows, workers)
		assert.StrContains(t, got, "w:w1")
		assert.True(t, strings.Index(got, "turn-new") < strings.Index(got, "w:w1"), got)
		assert.True(t, strings.Index(got, "w:w1") < strings.Index(got, "turn-old"), got)
		assert.StrContains(t, got, "b.txt")
		assert.StrContains(t, got, "撤销某个 worker 的写入：w:w1")
		assert.StrContains(t, got, "合计 4 个文件")
	})

	t.Run("worker only", func(t *testing.T) {
		got := BuildCheckpointsAll(testTranslator, nil, []personal.WorkerCheckpoint{workerRow("w2", "worker-turn", base)})
		assert.StrContains(t, got, "w:w2")
		assert.StrContains(t, got, "快照点")
	})

	t.Run("a running worker is marked", func(t *testing.T) {
		row := workerRow("w1", "worker-turn", base)
		row.Running = true
		got := BuildCheckpointsAll(testTranslator, nil, []personal.WorkerCheckpoint{row})
		assert.StrContains(t, got, testTranslator.T("cmd.undo.state.running"))
	})

	t.Run("nothing at all says so", func(t *testing.T) {
		assert.Eq(t, testTranslator.T(undoNoHintKey), BuildCheckpointsAll(testTranslator, nil, nil))
	})

	t.Run("worker labels are listed once", func(t *testing.T) {
		workers := []personal.WorkerCheckpoint{workerRow("w1.2", "t2", base.Add(time.Minute)), workerRow("w1.1", "t1", base)}
		assert.Eq(t, []string{"w:w1.2", "w:w1.1"}, workerLabels(workers))
	})
}

// TestBuildUndoWorkerPlan: the preview names the worker and lists its files, a
// conflict is skipped unless forced (the rule of the main-session plan).
func TestBuildUndoWorkerPlan(t *testing.T) {
	row := personal.WorkerCheckpoint{Label: "w1", ChildID: "child-w1", Checkpoint: personal.Checkpoint{
		TurnID: "worker-turn", Items: []personal.CheckpointItem{
			{Meta: personal.SnapshotMeta{Rel: "a.txt", Size: 4}, Action: personal.CheckpointActionRestore},
			{Meta: personal.SnapshotMeta{Rel: "b.txt", Size: 4}, Action: personal.CheckpointActionRestore, Conflict: true},
		},
	}}

	t.Run("default skips the conflict", func(t *testing.T) {
		got := BuildUndoWorkerPlan(testTranslator, []personal.WorkerCheckpoint{row}, undoCommand{n: 1, worker: "w1"})
		assert.StrContains(t, got, "将撤销 worker w:w1 的检查点（worker-turn）")
		assert.StrContains(t, got, "只恢复这个 worker 自己写入的文件")
		assert.StrContains(t, got, "恢复 a.txt")
		assert.StrContains(t, got, "跳过 b.txt")
	})

	t.Run("force restores it", func(t *testing.T) {
		got := BuildUndoWorkerPlan(testTranslator, []personal.WorkerCheckpoint{row}, undoCommand{n: 1, worker: "w1", force: true})
		assert.StrContains(t, got, "涵盖内容冲突")
		assert.StrContains(t, got, "恢复 b.txt")
	})
}

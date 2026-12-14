package host

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// cwdHooks records the CWD of every hook event.
type cwdHooks struct {
	callHooks
	mu   sync.Mutex
	cwds []string
}

func (h *cwdHooks) Call(ctx context.Context, ev sugahooks.Event) sugahooks.Response {
	h.mu.Lock()
	h.cwds = append(h.cwds, ev.CWD)
	h.mu.Unlock()
	return h.callHooks.Call(ctx, ev)
}

func newTaskManager(t *testing.T) *tasks.Manager {
	t.Helper()
	dir := t.TempDir()
	m := tasks.NewManager(tasks.Config{Output: func(sid, id string) (string, string, error) {
		return filepath.Join(dir, id+".txt"), "out:" + sid + ":" + id, nil
	}})
	t.Cleanup(m.Close)
	return m
}

// startFuncTask starts a task that runs until release is closed.
func startFuncTask(t *testing.T, m *tasks.Manager, ctx context.Context, release <-chan struct{}) {
	t.Helper()
	_, err := m.Start(ctx, tasks.Spec{Kind: "test", Summary: "job", Run: func(ctx context.Context, _ io.Writer, _ tasks.Reporter) (int, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return 0, nil
	}})
	assert.NoErr(t, err)
}

func processDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	assert.Require(t, assert.NoErr(t, err))
	return dir
}

// stateFrontend records every State it is sent; Ask blocks on gate (when set) so
// a test can hold a question open.
type stateFrontend struct {
	logFrontend
	mu     sync.Mutex
	states []State
	gate   chan struct{}
}

func (f *stateFrontend) State(s State) {
	f.mu.Lock()
	f.states = append(f.states, s)
	f.mu.Unlock()
}

func (f *stateFrontend) Ask(ctx context.Context, _ tools.Question) (string, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "y", nil
}

func (f *stateFrontend) last() State {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.states) == 0 {
		return State{}
	}
	return f.states[len(f.states)-1]
}

func (f *stateFrontend) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.states)
}

// phases is the Phase of each State received, adjacent repeats dropped.
func (f *stateFrontend) phases() []Phase {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Phase
	for _, s := range f.states {
		if len(out) == 0 || out[len(out)-1] != s.Phase {
			out = append(out, s.Phase)
		}
	}
	return out
}

func openState(t *testing.T, mutate func(*OpenOptions)) (*Session, *stateFrontend, *tools.BindableAsker) {
	t.Helper()
	runner, _ := hostRunner(t)
	fe := &stateFrontend{logFrontend: logFrontend{log: &callLog{}}, gate: make(chan struct{})}
	bound := tools.NewBindableAsker()
	o := chatOpen(runner, fe)
	o.Asker, o.CanAsk = bound, func() bool { return true }
	if mutate != nil {
		mutate(&o)
	}
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { sess.Close(CloseExit) })
	return sess, fe, bound
}

// askAsync puts a question and returns a channel that closes once it is answered.
func askAsync(t *testing.T, bound *tools.BindableAsker, call string) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = bound.Ask(testCtx(t), tools.Question{Tool: "t", CallID: call})
	}()
	return done
}

func TestStateSequence(t *testing.T) {
	t.Run("turn, waiting, turn, idle", func(t *testing.T) {
		sess, fe, bound := openState(t, nil)
		turn, err := sess.BeginTurn(Input{Text: "hi"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, PhaseTurn, fe.last().Phase)

		done := askAsync(t, bound, "c1")
		waitFor(t, func() bool { return fe.last().Phase == PhaseWaiting })
		assert.Eq(t, Waiting{ID: "q-1", CallID: "c1"}, fe.last().Waiting)

		fe.gate <- struct{}{}
		<-done
		waitFor(t, func() bool { return fe.last().Phase == PhaseTurn })
		assert.Eq(t, "", fe.last().Waiting.ID)

		turn.End(personal.RunResult{State: personal.RunCompleted}, nil)
		assert.Eq(t, PhaseIdle, fe.last().Phase)
		turn.Finish()
		assert.Eq(t, []Phase{PhaseTurn, PhaseWaiting, PhaseTurn, PhaseIdle}, fe.phases())
	})

	t.Run("two concurrent questions keep the phase waiting", func(t *testing.T) {
		sess, fe, bound := openState(t, nil)
		turn, err := sess.BeginTurn(Input{Text: "hi"})
		assert.Require(t, assert.NoErr(t, err))
		first := askAsync(t, bound, "c1")
		waitFor(t, func() bool { return fe.last().Waiting.ID == "q-1" })
		second := askAsync(t, bound, "c2")
		waitFor(t, func() bool { return fe.last().Waiting.ID == "q-2" })
		assert.Eq(t, PhaseWaiting, fe.last().Phase)

		// Answer one: the other is still unanswered, so the phase stays waiting and
		// Waiting names the one left.
		fe.gate <- struct{}{}
		left := "q-2"
		waitFor(t, func() bool {
			select {
			case <-first:
				return true
			case <-second:
				left = "q-1"
				return true
			default:
				return false
			}
		})
		waitFor(t, func() bool { return fe.last().Waiting.ID == left })
		assert.Eq(t, PhaseWaiting, fe.last().Phase)
		fe.gate <- struct{}{}
		<-first
		<-second
		waitFor(t, func() bool { return fe.last().Phase == PhaseTurn })
		turn.End(personal.RunResult{State: personal.RunCompleted}, nil)
		turn.Finish()
	})

	t.Run("a question outside a turn returns to idle", func(t *testing.T) {
		_, fe, bound := openState(t, nil)
		done := askAsync(t, bound, "")
		waitFor(t, func() bool { return fe.last().Phase == PhaseWaiting })
		fe.gate <- struct{}{}
		<-done
		waitFor(t, func() bool { return fe.last().Phase == PhaseIdle })
	})
}

// TestStateWaitingNamesTheOneLeft answers the older of two questions: Waiting is
// the still-open newer one; answering the newer one instead leaves the older.
func TestStateWaitingNamesTheOneLeft(t *testing.T) {
	sess, fe, _ := openState(t, nil)
	sess.addWaiting(Waiting{ID: "q-1", CallID: "a"})
	sess.addWaiting(Waiting{ID: "q-2", CallID: "b"})
	assert.Eq(t, "q-2", fe.last().Waiting.ID)
	sess.removeWaiting("q-2")
	assert.Eq(t, Waiting{ID: "q-1", CallID: "a"}, fe.last().Waiting)
	assert.Eq(t, PhaseWaiting, fe.last().Phase)
	sess.removeWaiting("q-1")
	assert.Eq(t, PhaseIdle, fe.last().Phase)
}

func TestStateQueueAndTasks(t *testing.T) {
	t.Run("steer, deliveries and held counts", func(t *testing.T) {
		sess, fe, _ := openState(t, nil)
		turn, err := sess.BeginTurn(Input{Text: "hi"})
		assert.Require(t, assert.NoErr(t, err))
		turn.steer = func(personal.Steer) (bool, error) { return true, nil }
		res := sess.Submit(Input{Text: "more", Mode: ModeSteer})
		assert.Eq(t, DispositionSteered, res.Disposition)
		assert.Eq(t, 1, fe.last().Queue.Steer)

		// A model request carrying the message takes it off the count.
		turn.deliver(personal.Event{Kind: "steer_delivered", SteerID: res.ID, Text: "more"})
		assert.Eq(t, 0, fe.last().Queue.Steer)

		_, _, err = sess.EnqueueDelivery("m1", false, "hello", "cli", "", 0, nil)
		assert.NoErr(t, err)
		assert.Eq(t, 1, fe.last().Queue.Deliveries)
		_, ok := sess.inbox.Take()
		assert.True(t, ok)
		assert.Eq(t, 0, fe.last().Queue.Deliveries)

		sess.HoldSessionMessage("held line")
		assert.Eq(t, 1, fe.last().Queue.Held)
		sess.TakeHeldSessionMessages()
		assert.Eq(t, 0, fe.last().Queue.Held)
		assert.Eq(t, 0, fe.last().Queue.FollowUp)
		turn.End(personal.RunResult{State: personal.RunCompleted}, nil)
		turn.Finish()
	})

	t.Run("Tasks.Running follows the running tasks", func(t *testing.T) {
		runner, _ := hostRunner(t)
		mgr := newTaskManager(t)
		fe := &stateFrontend{logFrontend: logFrontend{log: &callLog{}}}
		o := chatOpen(runner, fe)
		o.Tasks = mgr
		sess, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		defer sess.Close(CloseExit)
		ctx := testCtxWithSession(t, sess.ID())
		release := make(chan struct{})
		for range 2 {
			startFuncTask(t, mgr, ctx, release)
		}
		sess.emitState()
		assert.Eq(t, 2, fe.last().Tasks.Running)
		close(release)
		waitFor(t, func() bool { sess.emitState(); return fe.last().Tasks.Running == 0 })
	})
}

func TestStateSession(t *testing.T) {
	t.Run("the title follows the naming", func(t *testing.T) {
		sess, fe, _ := openState(t, nil)
		sess.Start() // Start sends the first State
		assert.Eq(t, "New chat", fe.last().Session.Title)
		sess.setTitle("fix the bug")
		assert.Eq(t, "fix the bug", fe.last().Session.Title)
		assert.Eq(t, sess.ID(), fe.last().Session.ID)
	})

	t.Run("Start and Close send a State", func(t *testing.T) {
		sess, fe, _ := openState(t, nil)
		before := fe.count()
		sess.Start()
		assert.True(t, fe.count() > before)
		before = fe.count()
		sess.Close(CloseExit)
		assert.True(t, fe.count() > before)
	})
}

// TestOpenDir: the session directory the caller names is the one every consumer
// reads; empty is the process directory.
func TestOpenDir(t *testing.T) {
	t.Run("Dir reaches the State, the registry record and the hook events", func(t *testing.T) {
		dir := t.TempDir()
		hooks := &cwdHooks{callHooks: callHooks{log: &callLog{}}}
		sess, fe, _ := openState(t, func(o *OpenOptions) {
			o.Dir = dir
			o.Hooks = hooks
		})
		sess.Start()
		hooks.mu.Lock()
		assert.Require(t, assert.NotEmpty(t, hooks.cwds))
		assert.Eq(t, dir, hooks.cwds[0])
		hooks.mu.Unlock()
		assert.Eq(t, dir, sess.cwd)
		assert.Eq(t, dir, fe.last().Session.Cwd)
		assert.Eq(t, dir, sess.BaseEvent("SessionStart").CWD)
		records, err := personalprocess.List(sess.runner.ProcessRoot())
		assert.NoErr(t, err)
		assert.Require(t, assert.Len(t, records, 1))
		assert.Eq(t, dir, records[0].CWD)
	})

	t.Run("an empty Dir is the process directory", func(t *testing.T) {
		want := processDir(t)
		sess, fe, _ := openState(t, nil)
		sess.Start()
		assert.Eq(t, want, sess.cwd)
		assert.Eq(t, want, fe.last().Session.Cwd)
		assert.Eq(t, want, sess.BaseEvent("SessionStart").CWD)
		records, err := personalprocess.List(sess.runner.ProcessRoot())
		assert.NoErr(t, err)
		assert.Require(t, assert.Len(t, records, 1))
		assert.Eq(t, want, records[0].CWD)
	})
}

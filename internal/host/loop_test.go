package host

import (
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

// closed reports that the session's exit sequence has run.
func closed(sess *Session) bool {
	select {
	case <-sess.Done():
		return true
	default:
		return false
	}
}

func TestRunTurns(t *testing.T) {
	t.Run("several turns, each with its input and its report", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1"), say("r2")}}
		fe := newTestFront(sendLine("a"), sendLine("b"))
		sess := openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))

		assert.Eq(t, 2, len(fe.intercepted))
		assert.Eq(t, "a", fe.intercepted[0].Text)
		assert.Eq(t, "b", fe.intercepted[1].Text)
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 2))
		assert.Eq(t, SourceKeyboard, inputs[0].Source)
		reports := fe.reportsCopy()
		assert.Require(t, assert.Len(t, reports, 2))
		assert.True(t, reports[0].Completed && reports[1].Completed)
		assert.Eq(t, "r1", reports[0].Result.Output)
		assert.Eq(t, 2, fe.started)
		// The first message of a new session names it, once.
		titles := fe.noticesOf(NoticeTitle)
		assert.Require(t, assert.Len(t, titles, 1))
		assert.Eq(t, "a", titles[0].Args["title"])
		assert.True(t, closed(sess))
	})

	t.Run("a queued follow-up runs before the next input and never reaches Intercept", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1"), say("r2"), say("r3")}}
		fe := newTestFront(sendLine("a"), sendLine("b"))
		queued := false
		fe.turnStarted = func(*Turn) {
			if !queued {
				queued = true
				fe.queueFollowUp("queued")
			}
		}
		sess := openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		var texts []string
		for _, in := range fe.turnInputs() {
			texts = append(texts, in.Text)
		}
		assert.Eq(t, []string{"a", "queued", "b"}, texts)
		assert.Eq(t, 2, len(fe.intercepted))
		for _, in := range fe.intercepted {
			assert.NotEq(t, "queued", in.Text)
		}
	})

	t.Run("a delivery to an idle session opens a turn and gets its receipt", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1")}}
		var settled <-chan error
		var sess *Session
		fe := newTestFront(func(*testFront) {
			var err error
			_, settled, err = sess.EnqueueDelivery("m1", true, "hello", "cli", "", 0, nil)
			assert.NoErr(t, err)
		})
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 1))
		assert.Eq(t, SourceSend, inputs[0].Source)
		assert.Eq(t, 1, inputs[0].Merged)
		assert.Contains(t, inputs[0].Text, "hello")
		assert.Require(t, assert.Len(t, fe.intercepted, 1))
		assert.Eq(t, "m1", fe.intercepted[0].Deliveries[0].ID)
		select {
		case err := <-settled:
			assert.NoErr(t, err)
		case <-time.After(time.Second):
			t.Fatal("the delivery got no receipt")
		}
		state, ok := sess.Inbox().DeliveryState("m1")
		assert.True(t, ok)
		assert.Eq(t, personalprocess.StateProcessed, state)
	})

	t.Run("a background task end opens a turn from the task", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1")}}
		mgr := newTaskManager(t)
		wake := make(chan struct{}, 1)
		var sess *Session
		fe := newTestFront(func(*testFront) {
			release := make(chan struct{})
			close(release)
			startFuncTask(t, mgr, testCtxWithSession(t, sess.ID()), release)
			waitFor(t, func() bool { return mgr.HasNotices(sess.ID()) })
			wake <- struct{}{}
		})
		sess = openLoop(t, model, fe, func(o *OpenOptions) { o.Tasks, o.TaskWake = mgr, wake })
		assert.NoErr(t, runLoop(t, sess, fe))
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 1))
		assert.Eq(t, SourceTask, inputs[0].Source)
		assert.True(t, inputs[0].Injected)
		assert.Len(t, fe.noticesOf(NoticeTaskFinished), 1)
	})
}

func TestRunStop(t *testing.T) {
	t.Run("a Stop that asks to continue starts a turn, whose Stop carries stop_hook_active", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1"), say("r2")}}
		fe := newTestFront(sendLine("a"))
		hooks := &loopHooks{log: &callLog{}, stops: []*fakeStopWait{blockStop("keep going")}}
		sess := openLoop(t, model, fe, func(o *OpenOptions) { o.Hooks = hooks })
		assert.NoErr(t, runLoop(t, sess, fe))
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 2))
		assert.Eq(t, SourceStopHook, inputs[1].Source)
		assert.True(t, inputs[1].Injected)
		assert.Eq(t, "keep going", inputs[1].Text)
		stops := hooks.eventsNamed("Stop")
		assert.Require(t, assert.Len(t, stops, 2))
		assert.False(t, stops[0].StopHookActive)
		assert.True(t, stops[1].StopHookActive)
		assert.Eq(t, "r1", stops[0].LastAssistant)
	})

	t.Run("the exit interrupts an open Stop wait and counts its reply as lost", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1")}}
		fe := newTestFront(sendLine("a"))
		interrupted := false
		hooks := &loopHooks{log: &callLog{}, stops: []*fakeStopWait{openWaitStop("late reply", &interrupted)}}
		var sess *Session
		fe.beforeRead = func(waiting bool) bool {
			if !waiting {
				return false
			}
			// The Stop wait is open: the session is left now.
			sess.Close(CloseExit)
			return true
		}
		sess = openLoop(t, model, fe, func(o *OpenOptions) { o.Hooks = hooks })
		_ = runLoop(t, sess, fe)
		assert.True(t, interrupted)
		var lost []Notice
		for _, n := range fe.noticesOf(NoticeExitWarning) {
			if n.Args["what"] == ExitLostReply {
				lost = append(lost, n)
			}
		}
		assert.Require(t, assert.Len(t, lost, 1))
		assert.Eq(t, "late reply", lost[0].Args["text"])
		assert.Eq(t, PhaseIdle, fe.lastState().Phase)
	})
}

func TestRunStart(t *testing.T) {
	t.Run("Run starts the session when nobody did", func(t *testing.T) {
		fe := newTestFront()
		hooks := &loopHooks{log: &callLog{}}
		sess := openLoop(t, &testModel{}, fe, func(o *OpenOptions) { o.Hooks = hooks })
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.Len(t, hooks.eventsNamed("SessionStart"), 1)
		assert.Len(t, hooks.eventsNamed("SessionEnd"), 1)
	})

	t.Run("a session the front end started is not started again", func(t *testing.T) {
		fe := newTestFront()
		hooks := &loopHooks{log: &callLog{}}
		sess := openLoop(t, &testModel{}, fe, func(o *OpenOptions) { o.Hooks = hooks })
		sess.Start()
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.Len(t, hooks.eventsNamed("SessionStart"), 1)
	})

	t.Run("the SessionStart context rides with the first turn only", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1"), say("r2")}}
		fe := newTestFront(sendLine("a"), sendLine("b"))
		hooks := &loopHooks{log: &callLog{}, startContext: "CTX-FROM-START"}
		sess := openLoop(t, model, fe, func(o *OpenOptions) { o.Hooks = hooks })
		// The front end started the session first and dropped the context (chat).
		_ = sess.Start()
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.Eq(t, 1, model.count(0, "CTX-FROM-START"))
		// The context is a message of the first turn only: it is not stored, and the
		// second turn does not carry it again.
		assert.Eq(t, 0, model.count(1, "CTX-FROM-START"))
	})

	t.Run("Run needs a front end and an input source", func(t *testing.T) {
		fe := newTestFront()
		sess := openLoop(t, &testModel{}, fe, nil)
		assert.Err(t, sess.Run(nil))
		sess.SetInput(nil)
		assert.Err(t, sess.Run(fe))
	})
}

func TestRunEnds(t *testing.T) {
	t.Run("Intercept asking to quit closes the session and Run returns nil", func(t *testing.T) {
		fe := newTestFront(sendLine(":quit"))
		hooks := &loopHooks{log: &callLog{}}
		sess := openLoop(t, &testModel{}, fe, func(o *OpenOptions) { o.Hooks = hooks })
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.True(t, closed(sess))
		assert.Len(t, hooks.eventsNamed("SessionEnd"), 1)
	})

	t.Run("InputError decides: continue, quit or fail", func(t *testing.T) {
		boom := errors.New("boom")
		fe := newTestFront(sendCtrlC, func(f *testFront) { f.src.errs <- boom })
		sess := openLoop(t, &testModel{}, fe, nil)
		err := runLoop(t, sess, fe)
		assert.True(t, errors.Is(err, boom))
		assert.Eq(t, 2, len(fe.inputErrs))
		assert.False(t, closed(sess))

		fe = newTestFront(sendCtrlC, sendEOF)
		sess = openLoop(t, &testModel{}, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.True(t, closed(sess))
	})

	t.Run("a takeover ends Run with the TakenOverError", func(t *testing.T) {
		var sess *Session
		fe := newTestFront(func(*testFront) { assert.NoErr(t, sess.takeover("4242")) })
		sess = openLoop(t, &testModel{}, fe, nil)
		err := runLoop(t, sess, fe)
		var taken *TakenOverError
		assert.Require(t, assert.True(t, errors.As(err, &taken)))
		assert.Eq(t, "4242", taken.By)
	})

	t.Run("the process ending returns the context error", func(t *testing.T) {
		model := &testModel{steps: []modelStep{failOnCancel}}
		fe := newTestFront(sendLine("a"))
		fe.turnStarted = func(*Turn) {}
		var sess *Session
		model.steps[0] = then(func() { sess.cancel(errors.New("sigint")) }, failOnCancel)
		sess = openLoop(t, model, fe, nil)
		err := runLoop(t, sess, fe)
		assert.Require(t, assert.Err(t, err))
		assert.False(t, errors.As(err, new(*TakenOverError)))
		reports := fe.reportsCopy()
		assert.Require(t, assert.Len(t, reports, 1))
		assert.True(t, reports[0].Interrupted)
	})
}

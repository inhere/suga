package host

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// statesSent is how many States fn makes the session send.
func statesSent(fe *testFront, fn func()) int {
	before := fe.stateCount()
	fn()
	return fe.stateCount() - before
}

func TestLoopState(t *testing.T) {
	t.Run("an open Stop wait is the phase stop_wait, and its end sends a State", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1"), say("r2")}}
		fe := newTestFront(sendLine("a"))
		var during Phase
		typed := false
		fe.beforeRead = func(waiting bool) bool {
			if waiting && !typed {
				typed = true
				during = fe.lastState().Phase
				// Typing ends the wait.
				sendLine("b")(fe)
				return false
			}
			// Leave once both turns ran.
			return len(fe.turnInputs()) == 2
		}
		hooks := &loopHooks{log: &callLog{}, stops: []*fakeStopWait{openWaitStop("", nil)}}
		sess := openLoop(t, model, fe, func(o *OpenOptions) { o.Hooks = hooks })
		_ = runLoop(t, sess, fe)
		assert.Eq(t, PhaseStopWait, during)
		phases := fe.phases()
		in, out := -1, -1
		for i, p := range phases {
			if p == PhaseStopWait && in < 0 {
				in = i
			} else if in >= 0 && out < 0 && p != PhaseStopWait {
				out = i
			}
		}
		assert.True(t, in >= 0 && out > in, "stop_wait entered and left: %v", phases)
	})

	t.Run("Queue counts the four queues; the changes each send one State", func(t *testing.T) {
		var sess *Session
		var queue Queue
		var steerSent, notifySent, deliverSent, holdSent int
		fe := newTestFront(sendLine("a"))
		model := &testModel{steps: []modelStep{then(func() {
			fe.queueFollowUp("f1")
			fe.queueFollowUp("f2")
			notifySent = statesSent(fe, sess.NotifyQueue)
			steerSent = statesSent(fe, func() { submitSteer(t, sess, "extra") })
			deliverSent = statesSent(fe, func() {
				_, _, err := sess.EnqueueDelivery("m1", false, "hi", "cli", "", 0, nil)
				assert.NoErr(t, err)
			})
			holdSent = statesSent(fe, func() { sess.HoldSessionMessage("held") })
			queue = fe.lastState().Queue
		}, say("r1"))}}
		for range 8 {
			model.steps = append(model.steps, say("ok"))
		}
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.Eq(t, Queue{Steer: 1, FollowUp: 2, Deliveries: 1, Held: 1}, queue)
		assert.Eq(t, 1, notifySent)
		assert.Eq(t, 1, steerSent)
		assert.Eq(t, 1, deliverSent)
		assert.Eq(t, 1, holdSent)
	})

	t.Run("taking a delivery, a task wake-up and Close each send one State", func(t *testing.T) {
		mgr := newTaskManager(t)
		wake := make(chan struct{}, 1)
		fe := newTestFront()
		sess := openLoop(t, &testModel{}, fe, func(o *OpenOptions) { o.Tasks, o.TaskWake = mgr, wake })
		_, _, err := sess.EnqueueDelivery("m1", false, "hi", "cli", "", 0, nil)
		assert.NoErr(t, err)
		assert.Eq(t, 1, statesSent(fe, func() {
			_, ok := sess.inbox.Take()
			assert.True(t, ok)
		}))

		release := make(chan struct{})
		close(release)
		startFuncTask(t, mgr, testCtxWithSession(t, sess.ID()), release)
		waitFor(t, func() bool { return mgr.HasNotices(sess.ID()) })
		assert.Eq(t, 1, statesSent(fe, func() {
			var res NextResult
			_, ok := sess.inbox.taskWoke(&res, nil)
			assert.True(t, ok)
		}))

		assert.Eq(t, 1, statesSent(fe, func() { sess.Close(CloseExit) }))
	})

	t.Run("without Run the phase is never stop_wait and FollowUp is 0", func(t *testing.T) {
		fe := newTestFront()
		sess := openLoop(t, &testModel{}, fe, nil)
		sess.emitState()
		assert.Eq(t, PhaseIdle, fe.lastState().Phase)
		assert.Eq(t, 0, fe.lastState().Queue.FollowUp)
	})
}

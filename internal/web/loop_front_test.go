package web

import (
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/host"
)

// TestLoopFrontWrapWindow: a send in the window between one turn's end and the
// next turn's start is refused as busy, not lost. The window is built as the
// plan says: turn N has a follow-up, and turn N+1's UserPromptSubmit hook blocks
// (the Stop hook is asynchronous and cannot hold the loop there).
func TestLoopFrontWrapWindow(t *testing.T) {
	hooks := newFakeHooks()
	var release func()
	var r *rig
	r = newRig(t, []modelStep{
		then(func() {
			// Turn 1's UserPromptSubmit has passed: only the next call blocks.
			release = hooks.blockNext("UserPromptSubmit")
			assert.Eq(t, host.DispositionQueued, r.send("queued follow-up", host.ModeFollowUp).Disposition)
		}, say("r1")),
		say("r2"), say("r3"),
	}, hooks)
	t.Cleanup(func() {
		if release != nil {
			release()
		}
	})
	r.run()
	r.send("first", host.ModeFollowUp)
	hooks.waitEntered(t, "UserPromptSubmit")

	_, err := r.lf.Submit("typed in the window", host.ModeSteer)
	assert.Eq(t, errInputBusy, err)
	_, err = r.lf.Submit("typed in the window", host.ModeFollowUp)
	assert.Eq(t, errInputBusy, err)

	release()
	r.waitTurnEnds(2)
	assert.Eq(t, []string{"first", "queued follow-up"}, r.fe.turnInputs())
	// The window is over: a send works again and runs exactly once.
	assert.Eq(t, host.DispositionStarted, r.sendWhenOpen("again").Disposition)
	r.waitTurnEnds(3)
	assert.Eq(t, []string{"first", "queued follow-up", "again"}, r.fe.turnInputs())
	time.Sleep(50 * time.Millisecond)
	assert.Eq(t, 3, len(r.fe.turnEnds()))
}

// TestLoopFrontStopWait: while the Stop hook is still waiting (it is
// asynchronous), a send is taken as a new turn and ends the wait; the reply the
// hook already had joins the next turn as a lost reply.
func TestLoopFrontStopWait(t *testing.T) {
	hooks := newFakeHooks()
	hooks.stops = []*stopWait{{done: make(chan sugahooks.Result), lost: "late hook reply"}}
	r := newRig(t, []modelStep{say("r1"), say("r2")}, hooks)
	r.run()
	r.send("first", host.ModeFollowUp)
	r.waitTurnEnds(1)
	r.eventually("the Stop hook to start", func() bool { return hooks.count("Stop") == 1 })
	// Once the loop waits for input (BeforeRead) the window is over, whatever the
	// Stop hook does: the send must be taken as a new turn, not refused.
	out := r.sendWhenOpen("second")
	assert.Eq(t, host.DispositionStarted, out.Disposition)
	r.waitTurnEnds(2)
	assert.Eq(t, []string{"first", "second"}, r.fe.turnInputs())
	lost := r.fe.noticesOf(host.NoticeLostReply)
	assert.Require(t, assert.Len(t, lost, 1))
	assert.Eq(t, "late hook reply", lost[0].Args["text"])
}

// TestLoopFrontStop: Stop cancels the running turn, the steer the turn never took
// comes back through ReturnSteers, and Stop with no turn running says so.
func TestLoopFrontStop(t *testing.T) {
	var mu sync.Mutex
	var returned [][]string
	var r *rig
	r = newRig(t, []modelStep{then(func() {
		out := r.send("steer that will not be taken", host.ModeSteer)
		assert.Eq(t, host.DispositionSteered, out.Disposition)
		assert.True(t, r.lf.Stop())
	}, untilCancelled), say("r2")}, nil)
	r.lf.onReturnSteers = func(texts []string) {
		mu.Lock()
		returned = append(returned, texts)
		mu.Unlock()
	}
	assert.False(t, r.lf.Stop())
	r.run()
	r.send("go", host.ModeFollowUp)
	r.waitTurnEnds(1)
	assert.Eq(t, "cancelled", r.fe.turnEnds()[0].Status)
	mu.Lock()
	assert.Eq(t, [][]string{{"steer that will not be taken"}}, returned)
	mu.Unlock()
	// Back to idle: Stop has nothing to cancel, a send starts a new turn.
	r.eventually("idle", func() bool { return !r.lf.Stop() })
	r.sendWhenOpen("next")
	r.waitTurnEnds(2)
	assert.Eq(t, []string{"go", "next"}, r.fe.turnInputs())
}

// TestLoopFrontSteerReturned: a steer the turn's inbox refuses (full) is
// "returned" with the queue_full flag and without a refill; the host runs it as
// the next turn.
func TestLoopFrontSteerReturned(t *testing.T) {
	var r *rig
	var outs []SubmitOutcome
	r = newRig(t, []modelStep{then(func() {
		// The inbox holds 8; the model has not asked again yet, so none is taken.
		for i := 0; i < 8; i++ {
			outs = append(outs, r.send("s", host.ModeSteer))
		}
		outs = append(outs, r.send("overflow", host.ModeSteer))
	}, say("r1")), say("r2"), say("r3")}, nil)
	r.run()
	r.send("go", host.ModeFollowUp)
	r.waitTurnEnds(2)
	for _, o := range outs[:8] {
		assert.Eq(t, host.DispositionSteered, o.Disposition)
	}
	last := outs[8]
	assert.Eq(t, host.DispositionReturned, last.Disposition)
	assert.True(t, last.QueueFull)
	assert.True(t, last.NoRefill)
	// The turn handed back all nine messages: they run together as turn 2.
	inputs := r.fe.turnInputs()
	assert.Require(t, assert.Len(t, inputs, 2))
	assert.Contains(t, inputs[1], "overflow")
}

// TestLoopFrontClosedRefuses: after the session ended (runReturned) or the web
// side began to close it (beginClose), a send is "host changed".
func TestLoopFrontClosedRefuses(t *testing.T) {
	t.Run("runReturned", func(t *testing.T) {
		r := newRig(t, nil, nil)
		r.lf.runReturned()
		_, err := r.lf.Submit("x", host.ModeFollowUp)
		assert.Eq(t, errHostChanged, err)
		assert.False(t, r.lf.BeforeRead(false))
	})
	t.Run("beginClose of an idle session", func(t *testing.T) {
		r := newRig(t, nil, nil)
		assert.True(t, r.lf.beginClose())
		assert.True(t, r.lf.beginClose())
		_, err := r.lf.Submit("x", host.ModeSteer)
		assert.Eq(t, errHostChanged, err)
	})
	t.Run("beginClose gives up when the session is not idle", func(t *testing.T) {
		r := newRig(t, nil, nil)
		// A send that came in after the idle verdict: unread line.
		r.send("sent first", host.ModeFollowUp)
		assert.False(t, r.lf.beginClose())
		// Not closed: the session still takes input.
		_, err := r.lf.Submit("still open", host.ModeFollowUp)
		assert.NoErr(t, err)
	})
	t.Run("beginClose gives up in the wrap-up window and during a turn", func(t *testing.T) {
		var r *rig
		var during bool
		r = newRig(t, []modelStep{then(func() { during = r.lf.beginClose() }, say("r1"))}, nil)
		r.run()
		r.send("go", host.ModeFollowUp)
		r.waitTurnEnds(1)
		assert.False(t, during)
		r.eventually("idle", func() bool { return r.lf.beginClose() })

		w := newRig(t, nil, nil)
		w.lf.TurnInputEnded() // the window opens
		assert.False(t, w.lf.beginClose())
		assert.True(t, w.lf.BeforeRead(false)) // and ends at the next read
		assert.True(t, w.lf.beginClose())
	})
}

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
	r.eventually("the cancelled turn to return the steer", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(returned) == 1
	})
	mu.Lock()
	assert.Eq(t, [][]string{{"steer that will not be taken"}}, returned)
	mu.Unlock()
	// Back to idle: Stop has nothing to cancel, a send starts a new turn.
	r.eventually("idle", r.idle)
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
	t.Run("beginClose gives up while a started line has not become a turn", func(t *testing.T) {
		// No session runs here: the test plays the host and takes the line, so the
		// queue is empty while no turn has started yet (the gap a release could
		// fall into after the send already answered "started").
		lf := newLoopFront(nil)
		defer lf.q.close()
		out, err := lf.Submit("hello", host.ModeFollowUp)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, host.DispositionStarted, out.Disposition)
		select {
		case <-lf.source().Lines():
		case <-time.After(5 * time.Second):
			t.Fatal("the line never reached the host side")
		}
		// The host marks the line read right after taking it.
		source := lf.source()
		source.CompleteLine()
		assert.Require(t, assert.Eq(t, 0, lf.q.count()))
		assert.False(t, lf.beginClose(), "a started line must keep the session open")
		_, err = lf.Submit("still open", host.ModeFollowUp)
		assert.NoErr(t, err)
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

// TestLoopFrontNoDeadlock covers the three paths on which the first written form
// of the input lock (held from TurnInputEnded to the next read) hung the session
// (R9S-1). Each waits at most hangLimit; a hang fails the test with a timeout.
func TestLoopFrontNoDeadlock(t *testing.T) {
	// 1: turn N wraps up with a follow-up queued and turn N+1 starts at once, with
	// no read in between (TurnStarted must not wait for a lock the loop holds).
	t.Run("follow_up then next turn", func(t *testing.T) {
		var r *rig
		var mid SubmitOutcome
		r = newRig(t, []modelStep{
			then(func() { r.send("follow-up", host.ModeFollowUp) }, say("r1")),
			then(func() { mid = r.send("typed during turn two", host.ModeSteer) }, say("r2")),
			say("r3"), // the steer, should the turn have handed it back
		}, nil)
		r.run()
		r.send("first", host.ModeFollowUp)
		r.waitTurnEnds(2)
		assert.Eq(t, host.DispositionSteered, mid.Disposition)
		assert.Eq(t, "follow-up", r.fe.turnInputs()[1])
		// Whether the steer was taken or came back as a third turn, nothing is
		// stuck: the session goes idle and takes the next send.
		r.eventually("idle", func() bool { return r.idle() && len(r.fe.turnEnds()) >= 2 })
		r.sendWhenOpen("after")
		r.eventually("the send to run", func() bool { return containsStr(r.fe.turnInputs(), "after") })
	})

	// 2: a steer the turn did not take comes back and runs as the next turn at
	// once (steerTurnOf, again without a read in between); sends before and
	// after it start do not block.
	t.Run("returned steer becomes a turn", func(t *testing.T) {
		var r *rig
		var overflow, during SubmitOutcome
		r = newRig(t, []modelStep{
			then(func() {
				for i := 0; i < 8; i++ {
					r.send("s", host.ModeSteer)
				}
				overflow = r.send("overflow", host.ModeSteer)
			}, say("r1")),
			then(func() { during = r.send("typed during the returned turn", host.ModeFollowUp) }, say("r2")),
			say("r3"), say("r4"),
		}, nil)
		r.run()
		r.send("first", host.ModeFollowUp)
		r.waitTurnEnds(3)
		assert.Eq(t, host.DispositionReturned, overflow.Disposition)
		assert.Eq(t, host.DispositionQueued, during.Disposition)
		inputs := r.fe.turnInputs()
		assert.Contains(t, inputs[1], "overflow")
		assert.Eq(t, "typed during the returned turn", inputs[2])
		r.sendWhenOpen("after")
		r.eventually("the send to run", func() bool { return containsStr(r.fe.turnInputs(), "after") })
	})

	// 3: the session leaves while a turn runs; the exit sequence runs on the loop
	// goroutine right after the turn's wrap-up (ExitStep must not wait for a lock
	// that goroutine holds).
	t.Run("exit during a turn", func(t *testing.T) {
		started := make(chan struct{})
		r := newRig(t, []modelStep{then(func() { close(started) }, untilCancelled)}, nil)
		r.run()
		r.send("go", host.ModeFollowUp)
		<-started
		// The way the table closes a session: mark it, then Close (during a turn
		// Close only begins the exit; the loop goroutine finishes it).
		r.lf.markClosing()
		r.sess.Close(host.CloseExit)
		assert.NoErr(t, r.waitDone())
		assert.Eq(t, 0, r.slots())
		_, err := r.lf.Submit("too late", host.ModeFollowUp)
		assert.Eq(t, errHostChanged, err)
		ends := r.fe.turnEnds()
		assert.Require(t, assert.Len(t, ends, 1))
		assert.Eq(t, "cancelled", ends[0].Status)
	})

	// 3b: the same without the web side marking anything first: ExitStep alone
	// closes the door.
	t.Run("exit during a turn closes by ExitStep", func(t *testing.T) {
		started := make(chan struct{})
		r := newRig(t, []modelStep{then(func() { close(started) }, untilCancelled)}, nil)
		r.run()
		r.send("go", host.ModeFollowUp)
		<-started
		r.sess.Close(host.CloseExit)
		assert.NoErr(t, r.waitDone())
		assert.Eq(t, 0, r.slots())
		_, err := r.lf.Submit("too late", host.ModeSteer)
		assert.Eq(t, errHostChanged, err)
	})
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

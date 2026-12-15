package web

import (
	"io"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
)

func TestWebInputQueue(t *testing.T) {
	t.Run("full at 20 in total", func(t *testing.T) {
		q := newInputQueue(nil)
		defer q.close()
		// Nobody reads Lines: the forwarder holds one line, the rest wait.
		for i := 0; i < 12; i++ {
			assert.NoErr(t, q.push(host.Input{Text: "line"}))
		}
		for i := 0; i < 8; i++ {
			assert.NoErr(t, q.pushFollowUp(&host.TurnRequest{Input: host.Input{Text: "fu"}}))
		}
		assert.Eq(t, 20, q.count())
		assert.Eq(t, errQueueFull, q.push(host.Input{Text: "one too many"}))
		assert.Eq(t, errQueueFull, q.pushFollowUp(&host.TurnRequest{}))
		// Taking a follow-up frees a place for either kind.
		_, ok := q.takeFollowUp()
		assert.True(t, ok)
		assert.NoErr(t, q.push(host.Input{Text: "fits now"}))
		assert.Eq(t, errQueueFull, q.push(host.Input{Text: "full again"}))
	})

	t.Run("unread lines count until the host reads them", func(t *testing.T) {
		var notified int
		q := newInputQueue(func() { notified++ })
		defer q.close()
		assert.NoErr(t, q.push(host.Input{Text: "a"}))
		assert.NoErr(t, q.push(host.Input{Text: "b"}))
		assert.NoErr(t, q.pushFollowUp(&host.TurnRequest{}))
		// "a" may already be in the forwarder's hand: still unread.
		assert.Eq(t, 3, q.count())
		got := <-q.out
		assert.Eq(t, "a", got.Text)
		deadline := time.Now().Add(hangLimit)
		for q.count() != 2 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		assert.Eq(t, 2, q.count())
		assert.Eq(t, "b", (<-q.out).Text)
	})

	t.Run("close is idempotent and ends the forwarder", func(t *testing.T) {
		q := newInputQueue(nil)
		assert.NoErr(t, q.push(host.Input{Text: "unread"}))
		q.close()
		q.close()
		select {
		case <-q.stopped:
		case <-time.After(hangLimit):
			t.Fatal("forwarder did not end after close")
		}
		assert.Eq(t, errHostChanged, q.push(host.Input{Text: "late"}))
		assert.Eq(t, errHostChanged, q.pushFollowUp(&host.TurnRequest{}))
		select {
		case err := <-q.errs:
			assert.Eq(t, io.EOF, err)
		default:
			t.Fatal("a closed source reports EOF")
		}
		select {
		case <-q.act:
			t.Fatal("a web source has no activity")
		default:
		}
	})
}

// TestWebInputSession drives a real session through the InputSource: the line
// the page sent becomes a turn, and lines sent one after the other run in order.
func TestWebInputSession(t *testing.T) {
	t.Run("idle send starts a turn", func(t *testing.T) {
		r := newRig(t, []modelStep{say("r1")}, nil)
		r.run()
		out := r.send("hello", host.ModeFollowUp)
		assert.Eq(t, host.DispositionStarted, out.Disposition)
		r.waitTurnEnds(1)
		assert.Eq(t, []string{"hello"}, r.fe.turnInputs())
		assert.Eq(t, "completed", r.fe.turnEnds()[0].Status)
	})

	t.Run("idle steer is sent as a line too", func(t *testing.T) {
		r := newRig(t, []modelStep{say("r1")}, nil)
		r.run()
		assert.Eq(t, host.DispositionStarted, r.send("typed as steer", host.ModeSteer).Disposition)
		r.waitTurnEnds(1)
		assert.Eq(t, []string{"typed as steer"}, r.fe.turnInputs())
	})

	t.Run("lines run in the order they were sent", func(t *testing.T) {
		r := newRig(t, []modelStep{say("r1"), say("r2"), say("r3")}, nil)
		r.run()
		// The first line's turn is busy while the others arrive: they wait in the
		// source (or are refused while the turn wraps up) and none is lost.
		sent := []string{"one", "two", "three"}
		for _, text := range sent {
			r.sendWhenOpen(text)
		}
		r.waitTurnEnds(3)
		assert.Eq(t, sent, r.fe.turnInputs())
	})
}

// TestWebInputExitCounts: what is queued and never ran is what the exit warning
// reports (follow-ups and unread lines together).
func TestWebInputExitCounts(t *testing.T) {
	var r *rig
	r = newRig(t, []modelStep{then(func() {
		assert.Eq(t, host.DispositionQueued, r.send("later one", host.ModeFollowUp).Disposition)
		assert.Eq(t, host.DispositionQueued, r.send("later two", host.ModeFollowUp).Disposition)
		assert.Eq(t, 2, r.lf.FollowUps())
		n, local := r.lf.ExitCounts()
		assert.Eq(t, 2, n)
		assert.False(t, local)
		// The session leaves while the turn runs: the turn is cancelled and the
		// queued messages never run.
		r.lf.markClosing()
		go r.sess.Close(host.CloseExit)
	}, untilCancelled)}, nil)
	r.run()
	r.send("go", host.ModeFollowUp)
	assert.NoErr(t, r.waitDone())
	warns := r.fe.noticesOf(host.NoticeExitWarning)
	var follow int
	for _, n := range warns {
		if n.Args["what"] == host.ExitFollowUps {
			follow = n.Args["n"].(int)
		}
	}
	assert.Eq(t, 2, follow)
	assert.Eq(t, []string{"go"}, r.fe.turnInputs())
}

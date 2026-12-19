package host

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// eventFrontend keeps the host events and notices it is sent.
type eventFrontend struct {
	logFrontend
	mu      sync.Mutex
	events  []Event
	notices []Notice
}

func (f *eventFrontend) Event(e Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
}

func (f *eventFrontend) Notice(n Notice) {
	f.mu.Lock()
	f.notices = append(f.notices, n)
	f.mu.Unlock()
	f.logFrontend.Notice(n)
}

func (f *eventFrontend) kinds(kind EventKind) []Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Event
	for _, e := range f.events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// openTurnSession opens an unregistered session on a runner with a fake front end.
func openTurnSession(t *testing.T) (*Session, *eventFrontend) {
	t.Helper()
	runner, _ := hostRunner(t)
	fe := &eventFrontend{logFrontend: logFrontend{log: &callLog{}}}
	o := chatOpen(runner, fe)
	o.Register = false
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { sess.Close(CloseExit) })
	return sess, fe
}

func TestTurnRunEmitsTurnInputAndTurnEnd(t *testing.T) {
	sess, fe := openTurnSession(t)
	turn, err := sess.BeginTurn(Input{Text: "你好", Source: SourceSend, Injected: true, Deliveries: []Delivery{{ID: "a"}, {ID: "b"}}})
	assert.Require(t, assert.NoErr(t, err))
	res, err := turn.Run(personal.RunRequest{SessionID: sess.ID(), Prompt: "你好"}, nil)
	assert.NoErr(t, err)
	turn.End(res, err)
	turn.Finish()

	in := fe.kinds(EventTurnInput)
	assert.Require(t, assert.Len(t, in, 1))
	assert.Eq(t, "你好", in[0].TurnInput.Text)
	assert.Eq(t, SourceSend, in[0].TurnInput.Source)
	assert.True(t, in[0].TurnInput.Injected)
	assert.Eq(t, 2, in[0].TurnInput.Merged)
	assert.True(t, len(fe.kinds(EventRun)) > 0)
	end := fe.kinds(EventTurnEnd)
	assert.Require(t, assert.Len(t, end, 1))
	assert.Eq(t, TurnCompleted, end[0].TurnEnd.Status)
}

func TestTurnEndOnEveryPath(t *testing.T) {
	cases := map[string]struct {
		cancel  bool
		err     error
		status  string
		errKind string
	}{
		"an error":      {err: errors.New("boom"), status: TurnFailed, errKind: ErrKindError},
		"a cancel":      {cancel: true, err: context.Canceled, status: TurnCancelled, errKind: ErrKindCancelled},
		"a refused ask": {err: tools.ErrAborted, status: TurnCancelled, errKind: ErrKindAborted},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			sess, fe := openTurnSession(t)
			turn, err := sess.BeginTurn(Input{Text: "x"})
			assert.Require(t, assert.NoErr(t, err))
			if c.cancel {
				turn.Cancel()
			}
			turn.End(personal.RunResult{}, c.err)
			// A second End (the Finish of the wrap-up) sends nothing more.
			turn.Finish()
			end := fe.kinds(EventTurnEnd)
			assert.Require(t, assert.Len(t, end, 1))
			assert.Eq(t, c.status, end[0].TurnEnd.Status)
			assert.Eq(t, c.errKind, end[0].TurnEnd.ErrKind)
			assert.Eq(t, c.err.Error(), end[0].TurnEnd.Summary)
		})
	}
}

func TestSubmit(t *testing.T) {
	sess, _ := openTurnSession(t)
	t.Run("idle input starts a turn", func(t *testing.T) {
		res := sess.Submit(Input{Text: "a", Mode: ModeFollowUp})
		assert.True(t, res.Accepted)
		assert.Eq(t, DispositionStarted, res.Disposition)
	})
	turn, err := sess.BeginTurn(Input{Text: "x"})
	assert.Require(t, assert.NoErr(t, err))
	defer turn.Finish()
	var take []bool
	turn.steer = func(personal.Steer) (bool, error) {
		ok := take[0]
		take = take[1:]
		return ok, nil
	}
	t.Run("a steer the turn takes", func(t *testing.T) {
		take = []bool{true}
		res := sess.Submit(Input{Text: "插话", Mode: ModeSteer})
		assert.True(t, res.Accepted)
		assert.Eq(t, DispositionSteered, res.Disposition)
		assert.Eq(t, "k1", res.ID)
	})
	t.Run("a steer the turn does not take comes back", func(t *testing.T) {
		take = []bool{false}
		res := sess.Submit(Input{Text: "晚了", Mode: ModeSteer})
		assert.False(t, res.Accepted)
		assert.Eq(t, DispositionReturned, res.Disposition)
		assert.Eq(t, "晚了", res.Text)
		assert.Eq(t, 1, len(turn.Outcome().Unaccepted()))
	})
	t.Run("a full inbox comes back with the error", func(t *testing.T) {
		turn.steer = func(personal.Steer) (bool, error) { return false, personal.ErrSteerQueueFull }
		res := sess.Submit(Input{Text: "满", Mode: ModeSteer})
		assert.Eq(t, DispositionReturned, res.Disposition)
		assert.True(t, errors.Is(res.Err, personal.ErrSteerQueueFull))
	})
	t.Run("a follow-up during a turn is handed back", func(t *testing.T) {
		res := sess.Submit(Input{Text: "Tab", Mode: ModeFollowUp})
		assert.False(t, res.Accepted)
		assert.Eq(t, DispositionReturned, res.Disposition)
	})
	t.Run("nothing is accepted while exiting", func(t *testing.T) {
		sess.Close(CloseExit)
		res := sess.Submit(Input{Text: "走了", Mode: ModeSteer})
		assert.False(t, res.Accepted)
		assert.Eq(t, DispositionRejected, res.Disposition)
	})
}

// A Close during a turn marks the session exiting, stops the Inbox, cancels the
// turn and returns at once; the exit sequence runs when it is called again after
// the turn's wrap-up.
func TestCloseDuringATurn(t *testing.T) {
	sess, fe := openTurnSession(t)
	sess.Start()
	turn, err := sess.BeginTurn(Input{Text: "x"})
	assert.Require(t, assert.NoErr(t, err))
	turn.SetSteerable(true)
	turn.steer = func(personal.Steer) (bool, error) { return true, nil }
	// A send steer inserted into the turn, and a delivery queued behind it.
	d, settled, err := sess.Deliver(personalprocess.DeliverRequest{Mode: personalprocess.ModeSteer, Text: "now", From: "gofer", ID: "st-1", WaitProcessed: true})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, d.Steered)
	_, _, err = sess.Deliver(personalprocess.DeliverRequest{Mode: personalprocess.ModeFollowUp, Text: "later", From: "cli", ID: "q1", WaitProcessed: true})
	assert.NoErr(t, err)

	// The consumer of the turn's input calls Close and only then lets the turn's
	// wrap-up (which waits for it) go on: Close must not wait for the wrap-up.
	consumerDone := make(chan struct{})
	closed := make(chan struct{})
	go func() {
		defer close(consumerDone)
		sess.Close(CloseExit)
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited for the turn's wrap-up")
	}
	<-consumerDone
	assert.True(t, sess.ExitPending())
	assert.Eq(t, TurnOutcome{Steers: turn.Outcome().Steers, Aborted: true, Exited: true}, turn.Outcome())
	assert.Err(t, turn.Context().Err())
	// The Inbox hands out no more input: the queued delivery stays for the exit.
	_, err = sess.Inbox().Next(func() context.Context {
		c, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		t.Cleanup(cancel)
		return c
	}(), newFakeSource(), nil)
	assert.True(t, errors.Is(err, context.DeadlineExceeded))
	select {
	case <-sess.Done():
		t.Fatal("the exit sequence ran before the turn's wrap-up")
	default:
	}

	// Wrap-up through, then the session's goroutine closes again.
	turn.End(personal.RunResult{}, context.Canceled)
	turn.Finish()
	sess.Close(CloseExit)
	select {
	case <-sess.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Done was not closed after the exit sequence")
	}
	// The inserted send steer and the queued delivery settle as discarded.
	assert.True(t, errors.Is(<-settled, personalprocess.ErrDiscarded))
	state, _ := sess.Inbox().DeliveryState("q1")
	assert.Eq(t, personalprocess.StateDiscarded, state)
	state, ok := sess.Inbox().DeliveryState("st-1")
	assert.True(t, ok)
	assert.Eq(t, personalprocess.StateDiscarded, state)
	assert.Contains(t, fe.log.all(), "notice:"+string(NoticeExitWarning)+":"+ExitDiscardedQueue)
}

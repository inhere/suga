package host

import (
	"context"
	"errors"
	"sync"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Values of TurnEnd.Status.
const (
	TurnCompleted     = "completed"
	TurnInputRequired = "input_required"
	TurnCancelled     = "cancelled"
	TurnFailed        = "failed"
	TurnTakenOver     = "taken_over"
)

// Values of TurnEnd.ErrKind.
const (
	// ErrKindAborted: the person turned an approval question down (Ctrl-C/Ctrl-D
	// at it), which ends only the turn.
	ErrKindAborted = "aborted"
	// ErrKindCancelled: the turn's context was cancelled.
	ErrKindCancelled = "cancelled"
	// ErrKindError: any other failure.
	ErrKindError = "error"
)

// turnEndSummaryLimit caps TurnEnd.Summary.
const turnEndSummaryLimit = 200

// TurnSteer is one message inserted into the running turn.
type TurnSteer struct {
	Msg personal.Steer
	// Accepted is false when the turn took nothing (it was already ending, or
	// its inbox was full): such a message is the person's next input.
	Accepted bool
	// Delivered is set when the turn reported the message as carried by one of
	// its model requests ("steer_delivered").
	Delivered bool
}

// TurnOutcome is what a turn leaves behind once nothing more can be inserted.
type TurnOutcome struct {
	Steers []TurnSteer
	// Aborted: the person ended this turn (Esc, a single Ctrl-C, or Close).
	Aborted bool
	// Exited: the person left the session during the turn (Close).
	Exited bool
}

// Unaccepted lists the messages the running turn never took: they were typed into
// a turn that was already ending, so they have to become the person's next input
// instead.
func (o TurnOutcome) Unaccepted() []personal.Steer {
	var out []personal.Steer
	for _, s := range o.Steers {
		if !s.Accepted {
			out = append(out, s.Msg)
		}
	}
	return out
}

// DeliveredCount is how many messages a model request of the turn carried: what
// the end-of-turn status line counts ("插话 N"). A message the person took back
// never reached a request, and one the turn never took runs as a later turn, so
// neither is counted.
func (o TurnOutcome) DeliveredCount() int {
	n := 0
	for _, s := range o.Steers {
		if s.Delivered {
			n++
		}
	}
	return n
}

// Turn is the turn a session runs right now: its context, the messages inserted
// into it and how it ended. The goroutine that runs the turn builds it with
// BeginTurn, runs the model through Run, and ends it with End and Finish; the
// session socket and the front end's keyboard goroutine reach it through
// Submit, Cancel and Close, so everything they touch is guarded.
type Turn struct {
	s       *Session
	in      Input
	runner  *personal.Runner
	release func() error
	ctx     context.Context
	cancel  context.CancelFunc

	// steer inserts msg into the turn's model inbox (the Runner's, replaceable by
	// a test).
	steer func(personal.Steer) (bool, error)

	mu     sync.Mutex
	steers []TurnSteer
	// steerable: the turn takes `suga send --steer` messages (the front end keeps
	// an input open for it); inputClosed: it takes none any more.
	steerable   bool
	inputClosed bool
	aborted     bool
	exited      bool
	ended       bool
}

// BeginTurn starts a turn on in: the turn's Runner is made (OpenOptions.TurnRunner),
// the registry shows the session busy and the front end gets a turn_input event.
// The turn context derives from Context(). The turn stays the session's current
// turn, so Close defers its exit sequence to it, until Finish.
func (s *Session) BeginTurn(in Input) (*Turn, error) {
	return s.BeginTurnOn(s.hostedCtx, in)
}

// BeginTurnOn is BeginTurn for a front end that runs the turn under a context of
// its own making: parent derives the turn's context and is what TurnRunner
// receives, so the values of that context travel to the turn (an ACP prompt is
// answered under its request's context: the connection orders its notifications
// by values the request context carries, and the per-prompt runtime is made from
// them). parent must carry what Context() carries and end with the session
// (Session.Bind makes such a context); BeginTurn is BeginTurnOn(Context(), ...).
func (s *Session) BeginTurnOn(parent context.Context, in Input) (*Turn, error) {
	runner, release := s.runner, func() error { return nil }
	if s.opts.TurnRunner != nil {
		r, rel, err := s.opts.TurnRunner(parent)
		if err != nil {
			return nil, err
		}
		runner = r
		if rel != nil {
			release = rel
		}
	}
	ctx, cancel := context.WithCancel(parent)
	t := &Turn{s: s, in: in, runner: runner, release: release, ctx: ctx, cancel: cancel}
	t.steer = func(msg personal.Steer) (bool, error) { return t.runner.Steer(s.id, msg) }
	s.mu.Lock()
	s.turn = t
	s.mu.Unlock()
	s.SetBusy(true)
	s.setTurnActive(true)
	merged := len(in.Deliveries)
	if merged == 0 {
		merged = 1
	}
	s.frontend.Event(Event{Kind: EventTurnInput, TurnInput: &TurnInput{Text: in.Text, Source: in.Source, Injected: in.Injected, Merged: merged}})
	return t, nil
}

// CurrentTurn is the turn between BeginTurn and Finish (nil: none).
func (s *Session) CurrentTurn() *Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turn
}

// Context is the turn's context: it ends with Cancel, Close, End or the session's
// own end.
func (t *Turn) Context() context.Context { return t.ctx }

// SetSteerable says the turn takes `suga send --steer` messages (the front end
// has an input open while the turn runs). Without it such messages queue for the
// next turn.
func (t *Turn) SetSteerable(steerable bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.steerable = steerable
}

// Run runs the model for the turn. Every runner event goes to the front end; an
// event that reports an inserted message as delivered first marks it so (and
// tells a `suga send --steer --wait` sender). after, when set, sees each event
// once the front end has (the front end's own per-event work).
func (t *Turn) Run(req personal.RunRequest, after func(ctx context.Context, event personal.Event) error) (personal.RunResult, error) {
	req.Emit = func(eventCtx context.Context, event personal.Event) error {
		if event.Kind == "steer_delivered" {
			// A model request of this turn carried an inserted message: show it as
			// delivered (the waiting line was printed when it was inserted) and tell a
			// `send --steer --wait` sender waiting for it.
			t.deliver(event)
			t.s.DeliverSendSteer(event.SteerID)
		}
		t.s.frontend.Event(Event{Kind: EventRun, Run: event})
		if after == nil {
			return nil
		}
		return after(eventCtx, event)
	}
	return t.runner.Run(t.ctx, req)
}

// Cancel ends this turn only (Esc, a single Ctrl-C): the model request or tool
// call in flight ends with the context, and the turn is stored as cancelled.
func (t *Turn) Cancel() {
	t.mu.Lock()
	t.aborted = true
	t.mu.Unlock()
	t.cancel()
}

// exit marks the turn as ended by the person leaving the session and cancels it.
func (t *Turn) exit() {
	t.mu.Lock()
	t.aborted, t.exited = true, true
	t.mu.Unlock()
	t.cancel()
}

// CloseInput stops the turn from taking `suga send --steer` messages: they queue
// for the next turn from now on.
func (t *Turn) CloseInput() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.inputClosed = true
}

// Outcome is what became of the messages inserted so far, and whether the person
// ended the turn or left. The caller reads it once the keyboard goroutine that
// inserts messages is gone.
func (t *Turn) Outcome() TurnOutcome {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TurnOutcome{Steers: append([]TurnSteer(nil), t.steers...), Aborted: t.aborted, Exited: t.exited}
}

// Cancelled reports that the turn's own context was cancelled (read before End
// releases it).
func (t *Turn) Cancelled() bool { return t.ctx.Err() != nil }

// Record notes what the turn did with one inserted message (tests and front
// ends that insert through their own path).
func (t *Turn) Record(msg personal.Steer, accepted bool) { t.record(msg, accepted) }

// record notes what the running turn did with one inserted message: the keyboard
// and the session socket both report here, so the turn's end (unaccepted
// messages, the count in the status line) sees every one of them.
func (t *Turn) record(msg personal.Steer, accepted bool) {
	t.mu.Lock()
	t.steers = append(t.steers, TurnSteer{Msg: msg, Accepted: accepted})
	t.mu.Unlock()
	t.s.emitState()
}

// pendingSteers is how many inserted messages the turn took that no model request
// has carried yet (State.Queue.Steer); nil safe.
func (t *Turn) pendingSteers() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, s := range t.steers {
		if s.Accepted && !s.Delivered {
			n++
		}
	}
	return n
}

// UnacceptedCount is how many inserted messages the running turn did not take so
// far: they run as the next input, so the stall judge must not push over them.
func (t *Turn) UnacceptedCount() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, s := range t.steers {
		if !s.Accepted {
			n++
		}
	}
	return n
}

// deliver marks the message a "steer_delivered" event names as carried by a model
// request of this turn and tells the front end to show it as delivered.
func (t *Turn) deliver(event personal.Event) {
	t.mu.Lock()
	found := false
	for i := range t.steers {
		if t.steers[i].Msg.ID == event.SteerID && !t.steers[i].Delivered {
			t.steers[i].Delivered, found = true, true
			break
		}
	}
	t.mu.Unlock()
	if found {
		t.s.notice(Notice{Kind: NoticeSteerDelivered, Args: map[string]any{"text": event.Text}})
		t.s.emitState()
	}
}

// Withdraw takes the messages typed at the keyboard that still wait in the turn's
// inbox back out of it and returns them, in the order they were typed. A `suga
// send --steer` message has a sender waiting for its own fate and stays.
func (t *Turn) Withdraw() []personal.Steer {
	return t.runner.WithdrawSteers(t.s.id, nil)
}

// steerFrom hands a message that arrived through the session socket (`suga send
// --steer`) to the running turn. Unlike a typed one it is not kept when the turn
// refuses it: there is no input of the front end it belongs to, and the caller
// queues it for the next turn instead, so the turn must not run it as well.
// ErrSteerQueueFull is the full inbox. build names the message and is only called
// when the turn takes it.
func (t *Turn) steerFrom(build func(id string) personal.Steer) (bool, error) {
	t.mu.Lock()
	open := t.steerable && !t.inputClosed
	t.mu.Unlock()
	if !open {
		return false, nil
	}
	msg := build(t.s.NextSendSteerID())
	accepted, err := t.steer(msg)
	if err != nil || !accepted {
		return false, err
	}
	t.record(msg, true)
	t.s.notice(Notice{Kind: NoticeSteerWaiting, Args: map[string]any{"text": msg.Text}})
	return true, nil
}

// submit inserts a message the person typed into the running turn: the result
// says whether the turn took it (Steered) or hands it back (Returned, with Err
// ErrSteerQueueFull when the inbox is full).
func (t *Turn) submit(in Input) SubmitResult {
	msg := personal.Steer{ID: t.s.nextSteerID(), Text: in.Text, Images: in.Images, Source: personal.SteerSourceKeyboard}
	accepted, err := t.steer(msg)
	t.record(msg, accepted)
	res := SubmitResult{ID: msg.ID, Text: in.Text}
	switch {
	case err != nil:
		// The inbox holds its capacity already (design D11): the message becomes the
		// next input rather than growing the queue further.
		res.Disposition, res.Err = DispositionReturned, err
	case accepted:
		res.Accepted, res.Disposition = true, DispositionSteered
	default:
		res.Disposition = DispositionReturned
	}
	return res
}

// End ends the turn once the model returned: the front end gets turn_end (whatever
// the way the turn ended), the turn context is released and the registry shows the
// session idle again. The wrap-up that follows (the Stop hook, the delivery
// receipts) still belongs to the turn; Finish ends it.
func (t *Turn) End(result personal.RunResult, runErr error) {
	t.mu.Lock()
	if t.ended {
		t.mu.Unlock()
		return
	}
	t.ended = true
	aborted := t.aborted
	t.mu.Unlock()
	end := TurnEnd{Status: string(result.State)}
	switch {
	case t.s.ctx.Err() != nil && errors.Is(context.Cause(t.s.ctx), ErrTakenOver):
		end.Status = TurnTakenOver
	case errors.Is(runErr, tools.ErrAborted):
		end.Status, end.ErrKind = TurnCancelled, ErrKindAborted
	case aborted || t.ctx.Err() != nil || result.State == personal.RunCanceled || errors.Is(runErr, context.Canceled):
		end.Status = TurnCancelled
		if runErr != nil {
			end.ErrKind = ErrKindCancelled
		}
	case runErr != nil:
		end.Status, end.ErrKind = TurnFailed, ErrKindError
	case result.State == personal.RunCompleted:
		end.Status = TurnCompleted
	case result.State == personal.RunInputRequired:
		end.Status = TurnInputRequired
	}
	if runErr != nil {
		end.Summary = sugahooks.TruncateOutput(runErr.Error(), turnEndSummaryLimit)
	}
	t.cancel()
	t.s.SetBusy(false)
	if err := t.release(); err != nil {
		warnRelease("turn runner", err)
	}
	t.s.frontend.Event(Event{Kind: EventTurnEnd, TurnEnd: &end})
	t.s.setTurnActive(false)
}

// Finish ends the turn for good: its wrap-up (Stop hook, receipts) is through. A
// Close that arrived during the turn only began the exit; the goroutine that
// runs the turns completes it (Session.Close, called again), after the wrap-up
// and so before SessionEnd and the lock release.
func (t *Turn) Finish() {
	t.End(personal.RunResult{}, nil)
	s := t.s
	s.mu.Lock()
	if s.turn == t {
		s.turn = nil
	}
	s.mu.Unlock()
}

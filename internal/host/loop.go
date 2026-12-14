package host

import (
	"context"
	"errors"
	"sync"

	sugahooks "github.com/inhere/suga/internal/hooks"
)

// LoopFront is what a front end implements to let Session.Run drive its session:
// the fixed points where the host calls back while it takes input, runs a turn
// and wraps it up. A front end that needs none of a callback implements it empty
// (and says so).
type LoopFront interface {
	// BeforeRead runs before the host waits for input (chat draws the prompt;
	// waitingStop is true while a Stop hook wait is open). false ends the loop.
	BeforeRead(waitingStop bool) bool
	// TakeFollowUp takes the message the front end queued for the turn that follows
	// the one that just ended (chat: a Tab-queued message). It starts a turn at
	// once: it is neither shown a prompt nor given to Intercept.
	TakeFollowUp() (*TurnRequest, bool)
	// FollowUps is the length of the front end's queue (State.Queue.FollowUp).
	FollowUps() int
	// InputError interprets an input read error (chat: a Ctrl-C at the prompt only
	// leaves when pressed twice, end of input leaves at once).
	InputError(err error) LoopAction
	// Intercept sees every input the host took before it becomes a turn (chat
	// answers its ":" and "!" commands here and calls Idle().Touch() first): the
	// input was handled, ends the session, or runs as the returned turn. The host
	// attaches the delivered batch to the turn itself.
	Intercept(in Input) Decision
	// PrepareTurn runs for every turn, those the host made as well: pictures, the
	// "!!" and ":go" system context (TurnRequest.SystemPrefix), nudge bookkeeping.
	PrepareTurn(req *TurnRequest)
	// TurnStarted runs once the host turn began (terminal mode, keyboard steering,
	// Turn.SetSteerable).
	TurnStarted(t *Turn)
	// TurnInputEnded runs before the host reads the turn's outcome: the front end
	// drains the input it kept open for the turn.
	TurnInputEnded()
	// AfterAnswer runs for a turn that ended normally, with the turn's context
	// still valid (chat: shows the answer and judges a stop half way).
	AfterAnswer(ctx context.Context, rep *TurnReport)
	// TurnEnded runs once the turn is settled and before its Stop hook starts: the
	// front end renders the errors and the status line and keeps its statistics.
	TurnEnded(rep TurnReport)
	// AfterTurn runs after the Stop hook started and the idle clock was restarted:
	// the front end may return a turn to push at once (chat: the ":go" chain, the
	// automatic push). It must not push over messages the turn handed back.
	AfterTurn(rep TurnReport) (*TurnRequest, bool)
	// ReturnSteers hands the front end the inserted messages a cancelled or failed
	// turn gives back (they are not run; chat puts them into the input line).
	ReturnSteers(texts []string)
}

// LoopAction is what a front end answers to an input error.
type LoopAction int

const (
	// LoopContinue ignores the error and asks for input again.
	LoopContinue LoopAction = iota
	// LoopQuit leaves the session normally.
	LoopQuit
	// LoopFail ends Run with the error itself.
	LoopFail
)

// Decision is the answer of Intercept: the input was Handled by the front end, it
// asks to Quit, or Turn is the turn the input becomes.
type Decision struct {
	Handled, Quit bool
	Turn          *TurnRequest
}

// loopState is what Run keeps across turns that other goroutines (Close, State)
// read as well; it has a lock of its own and is a leaf lock.
type loopState struct {
	mu    sync.Mutex
	input InputSource
	// front is set while Run executes.
	front LoopFront
	// driven is set once Run was called and stays: from then on the exit warnings
	// use the counters below instead of the front end's (see Session.exitWarnings).
	driven bool
	// waiting is the Stop hook wait of the turn that just ran (nil: none).
	waiting sugahooks.Wait
	// lostReply holds a hook reply that arrived while a Stop wait was interrupted:
	// it joins the next turn's context, or is reported on exit.
	lostReply string
	// dropped counts the inserted messages Run did not run because the session is
	// leaving; the exit warning reports them.
	dropped int
	// titled is set once the first message of a new session named it.
	titled bool
}

// stateParts is what State reads: the front end (nil outside Run) and whether a
// Stop wait is open.
func (l *loopState) stateParts() (LoopFront, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.front, l.waiting != nil
}

func (l *loopState) isDriven() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.driven
}

func (l *loopState) droppedSteers() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.dropped
}

func (l *loopState) addDropped(n int) {
	l.mu.Lock()
	l.dropped += n
	l.mu.Unlock()
}

func (l *loopState) stopWait() sugahooks.Wait {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.waiting
}

func (l *loopState) addLostReply(reply string) {
	if reply == "" {
		return
	}
	l.mu.Lock()
	l.lostReply = appendContext(l.lostReply, reply)
	l.mu.Unlock()
}

// takeLostReply returns the lost reply and forgets it.
func (l *loopState) takeLostReply() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	reply := l.lostReply
	l.lostReply = ""
	return reply
}

// appendContext joins two pieces of context with a blank line between them.
// (internal/chat has its own copy for the "!!" context; T07 removes it when the
// front end no longer joins context itself.)
func appendContext(current, next string) string {
	if next == "" {
		return current
	}
	if current == "" {
		return next
	}
	return current + "\n\n" + next
}

// SetInput gives the session the input source Run reads (the front end builds it
// over the session's Inbox, after Open). Run needs it.
func (s *Session) SetInput(src InputSource) {
	s.loop.mu.Lock()
	s.loop.input = src
	s.loop.mu.Unlock()
}

// NotifyQueue tells the session the front end's queue changed: it sends a State.
func (s *Session) NotifyQueue() { s.emitState() }

// setStopWait records the Stop wait of the turn that just ended (nil: none) and
// sends the State.
func (s *Session) setStopWait(w sugahooks.Wait) {
	s.loop.mu.Lock()
	s.loop.waiting = w
	s.loop.mu.Unlock()
	s.emitState()
}

// interruptStopWait ends the Stop wait Run holds, if any, because a turn follows
// at once (a queued message, inserted messages, a push) or the session leaves:
// the reply the wait had already received joins the next turn as context, or is
// reported on exit. With hooks.stop_background there is no wait and nothing
// happens. The original is chat_turn.go:517 and followup.go:132 (interruptStopWait).
func (s *Session) interruptStopWait() {
	s.loop.mu.Lock()
	w := s.loop.waiting
	s.loop.waiting = nil
	s.loop.mu.Unlock()
	if w == nil {
		return
	}
	s.loop.addLostReply(w.Interrupt(context.Background()))
	s.emitState()
}

// stopWaitAdapter adapts a Stop hook wait to StopWait for Inbox.Next
// (chat_loop.go:231-234, stopWaitOf).
type stopWaitAdapter struct{ sugahooks.Wait }

func (w stopWaitAdapter) Interrupt() string { return w.Wait.Interrupt(context.Background()) }

// loopRun is one Session.Run: the state that only the goroutine running the loop
// touches (what the other goroutines read is in loopState).
type loopRun struct {
	s     *Session
	front LoopFront
	src   InputSource
	// stopHookActive is set while a Stop hook asked to continue: the next turn runs
	// as its follow-up (chat_turn.go:66).
	stopHookActive bool
	// pendingContext is the extra context collected for the next prompt: the
	// SessionStart hook's context for the first turn, then the UserPromptSubmit
	// hook's and a lost reply (chat_turn.go:69). It is cleared when a turn ends.
	pendingContext string
}

// Run drives the session until it ends: it takes input (the front end's queued
// follow-up first, then the person's input, a delivery, a task wake-up or the end
// of the Stop wait), runs it as a turn (run_turn.go) and calls the front end at
// the fixed points of LoopFront. It returns nil when the session was left
// (Intercept or InputError asked to quit, or the exit began during a turn; Run has
// closed the session and waited for Done), a *TakenOverError when another process
// took the session over, the context error when the process was interrupted
// (SIGINT), or the error the front end or a turn ended it with.
//
// The front end calls Start before Run when it must come first (chat: before the
// banner) and drops the context it returns; Run calls Start itself when nobody
// did. The context the SessionStart hook supplied goes into the first turn only.
// SetInput must have been called. The original is chat_loop.go:24-181 (loop).
func (s *Session) Run(front LoopFront) error {
	if front == nil {
		return errors.New("host: Run needs a LoopFront")
	}
	s.loop.mu.Lock()
	src := s.loop.input
	attached := s.loop.front != nil
	s.loop.mu.Unlock()
	if src == nil {
		return errors.New("host: Run needs an input source (SetInput)")
	}
	if attached {
		return errors.New("host: Run is already running")
	}
	s.mu.Lock()
	started := s.started
	s.mu.Unlock()
	if !started {
		s.Start()
	}
	s.loop.mu.Lock()
	s.loop.front, s.loop.driven = front, true
	s.loop.mu.Unlock()
	defer func() {
		s.loop.mu.Lock()
		s.loop.front = nil
		s.loop.mu.Unlock()
	}()
	// The SessionStart context is used once: the first turn takes it, the second
	// does not carry it again.
	start := s.startContext
	s.startContext = ""
	r := &loopRun{s: s, front: front, src: src, pendingContext: start}
	return r.loop()
}

// endErr is why the session's context ended: a *TakenOverError when another
// process took it over, the context error otherwise (the process was
// interrupted), nil while it lives.
func (s *Session) endErr() error {
	if by, ok := TakenOverBy(s.hostedCtx); ok {
		return &TakenOverError{By: by}
	}
	return s.hostedCtx.Err()
}

// loop is the main loop (chat_loop.go:24-181).
func (r *loopRun) loop() error {
	s := r.s
	for {
		// A message the front end queued runs before anything else is waited for,
		// without a prompt or Intercept (followup.go:118-137, chat_turn.go:162-172;
		// the same take happens after every turn, runTurns).
		if req, ok := r.takeFollowUp(); ok {
			if done, err := r.turns(req); done {
				return err
			}
			continue
		}
		waiting := s.loop.stopWait()
		// chat_loop.go:240.
		if !r.front.BeforeRead(waiting != nil) {
			if err := s.endErr(); err != nil {
				return err
			}
			return r.exit()
		}
		var stop StopWait
		if waiting != nil {
			stop = stopWaitAdapter{waiting}
		}
		// chat_loop.go:247-255.
		res, err := s.inbox.Next(s.hostedCtx, r.src, stop)
		s.loop.addLostReply(res.Lost)
		for _, n := range res.Notices {
			s.notice(n)
		}
		// The Stop wait is over when typing or a delivery interrupted it, or when it
		// answered; a reply that asks to continue makes the turn it starts the Stop's
		// follow-up (chat_loop.go:27-35).
		switch {
		case res.Interrupted:
			s.setStopWait(nil)
		case waiting != nil && res.StopDone:
			s.setStopWait(nil)
			if res.Input.Injected {
				r.stopHookActive = true
			}
		}
		// A Stop that only ended: ask again (chat_loop.go:36-38).
		if res.StopDone && !res.HasInput {
			continue
		}
		if err != nil {
			// A takeover or the process ending (chat_loop.go:39-41); both end Run.
			if end := s.endErr(); end != nil {
				return end
			}
			switch r.front.InputError(err) {
			case LoopContinue:
				continue
			case LoopQuit:
				return r.exit()
			default:
				return err
			}
		}
		// chat_loop.go:60-62.
		if !res.HasInput {
			return r.exit()
		}
		// chat_loop.go:63-157: the front end answers its commands; anything else is
		// a turn.
		dec := r.front.Intercept(res.Input)
		switch {
		case dec.Quit:
			return r.exit()
		case dec.Handled || dec.Turn == nil:
			continue
		}
		req := dec.Turn
		// The deliveries the input carries belong to the host's Inbox: their
		// receipts follow when the turn ends (chat_loop.go:162, chat_delivery.go).
		if len(res.Batch) > 0 {
			req.Batch = res.Batch
		}
		if done, err := r.turns(req); done {
			return err
		}
	}
}

// turns runs req and the turns that follow it, then decides whether Run ends:
// done is true with the error Run returns (chat_loop.go:163-179).
func (r *loopRun) turns(req *TurnRequest) (done bool, err error) {
	s := r.s
	exit, err := r.runTurns(req)
	switch {
	case err != nil:
		// chat_loop.go:164-173: a takeover is reported by the front end, anything
		// else ends the session; an exit that began during the turn is run first.
		if end := s.endErr(); end != nil {
			if _, taken := end.(*TakenOverError); taken {
				return true, end
			}
		}
		return true, r.leave(err)
	case exit || s.ExitPending():
		// The exit began while the turn ran (Close from the key goroutine only
		// marked it): the turn is wrapped up now, so this goroutine runs the exit
		// sequence (chat_loop.go:175-179).
		return true, r.exit()
	}
	return false, nil
}

// exit runs the exit sequence and waits for it: the person left, or the exit began
// during a turn (chat_loop.go:187-194, leave).
func (r *loopRun) exit() error {
	r.s.Close(CloseExit)
	<-r.s.Done()
	return nil
}

// leave runs the exit sequence of an exit that began during a turn and waits for
// it, then returns err. Without a pending exit it only returns err: the caller's
// deferred Close does the rest (chat_loop.go:187-194).
func (r *loopRun) leave(err error) error {
	if r.s.ExitPending() {
		r.s.Close(CloseExit)
		<-r.s.Done()
	}
	return err
}

// sourceOrDefault is the origin the turn_input event reports for a turn whose
// request names none: the keyboard, or a follow-up for text that came from
// elsewhere (chat_turn.go:298-305).
func sourceOrDefault(in Input) Origin {
	if in.Source != "" {
		return in.Source
	}
	if in.Injected {
		return SourceFollowUp
	}
	return SourceKeyboard
}

// takeFollowUp takes the message the front end queued. It is the turn that follows
// at once, so a Stop hook wait is cut short the way typing at the prompt cuts it
// (its reply joins that turn), as chat's takeFollowUp does (followup.go:118-129).
func (r *loopRun) takeFollowUp() (*TurnRequest, bool) {
	req, ok := r.front.TakeFollowUp()
	if !ok {
		return nil, false
	}
	r.s.interruptStopWait()
	return req, true
}

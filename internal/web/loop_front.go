package web

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
)

// hostSession is the part of host.Session loopFront calls.
type hostSession interface {
	Submit(host.Input) host.SubmitResult
	NotifyQueue()
}

// SubmitOutcome is where a sent text went (the HTTP layer maps it to a response).
type SubmitOutcome struct {
	Disposition host.Disposition
	// ID is the inserted message id (steered, returned).
	ID string
	// QueueFull: the turn's steering inbox was full, so the text came back.
	QueueFull bool
	// NoRefill: a returned text runs after the turn, so the page must not put it
	// back into the input box (it would run twice).
	NoRefill bool
}

type sessionBox struct{ s hostSession }

// loopFront is the web front end's host.LoopFront and host.ExitHooks, and the
// input lock of the design (R8S-1, written per R9S-1).
//
// inMu is a short lock: it only guards turn, wrapping and closed and is never
// held across a host callback of its own (a callback takes it, changes the
// fields and lets go before it calls anything else). Lock order: inMu first,
// then the queue lock of q (a leaf). The callbacks FollowUps, TakeFollowUp and
// ExitCounts take only the queue lock; State, Event, Notice, ReturnSteers,
// TurnEnded and AfterTurn never take inMu. Holding inMu across TurnInputEnded up
// to the next TurnStarted or BeforeRead would deadlock the loop goroutine on a
// follow-up turn (TurnStarted again) and on an exit during a turn (ExitStep).
type loopFront struct {
	log *slog.Logger
	q   *inputQueue
	in  webInput
	// gate is the server's stop controller (nil in isolated unit tests): it
	// refuses new turns once stopping and counts admitted turn starts.
	gate *stopController

	sess atomic.Pointer[sessionBox]

	// onReturnSteers receives the texts a cancelled or failed turn hands back
	// (the page puts them into its input box); nil drops nothing silently: it is
	// set by the front end (T12).
	onReturnSteers func([]string)

	inMu     sync.Mutex
	turn     *host.Turn
	wrapping bool // a turn's input just ended; the next turn or read has not begun
	// starting: a send answered "started" pushed a line that has not become a
	// turn yet. Once the forwarder handed the line to the host the queue count is
	// 0 and turn is still nil until TurnStarted, so beginClose checks this flag:
	// a release decided in that gap would close the session and drop the line.
	// One flag (not a count) because the host may merge several lines into one
	// turn; lines still queued are covered by the queue count.
	starting bool
	closed   bool
}

var (
	_ host.LoopFront = (*loopFront)(nil)
	_ host.ExitHooks = (*loopFront)(nil)
)

func newLoopFront(log *slog.Logger) *loopFront {
	if log == nil {
		log = slog.Default()
	}
	l := &loopFront{log: log}
	l.q = newInputQueue(l.notifyQueue)
	l.in = webInput{q: l.q}
	return l
}

// source is the InputSource to give Session.SetInput.
func (l *loopFront) source() host.InputSource { return l.in }

// attach tells loopFront which session it drives (after host.Open, before Run).
func (l *loopFront) attach(s hostSession) { l.sess.Store(&sessionBox{s: s}) }

func (l *loopFront) session() hostSession {
	if b := l.sess.Load(); b != nil {
		return b.s
	}
	return nil
}

func (l *loopFront) notifyQueue() {
	if s := l.session(); s != nil {
		s.NotifyQueue()
	}
}

// Submit takes the text a person sent. It waits for the input lock (contention
// is not "busy"), then: a closed session answers errHostChanged, one in its
// wrap-up window errInputBusy; during a turn a steer goes to Session.Submit and
// a follow-up is queued; with no turn both modes send one line through the
// InputSource and the answer is "started".
func (l *loopFront) Submit(text string, mode host.InputMode) (SubmitOutcome, error) {
	if l.gate != nil {
		if !l.gate.beginInput() {
			return SubmitOutcome{}, errStopping
		}
		defer l.gate.endInput()
	}
	l.inMu.Lock()
	defer l.inMu.Unlock()
	switch {
	case l.closed:
		return SubmitOutcome{}, errHostChanged
	case l.wrapping:
		return SubmitOutcome{}, errInputBusy
	}
	if l.turn != nil {
		if mode == host.ModeSteer {
			if out, done, err := l.steer(text); done {
				return out, err
			}
		} else {
			req := &host.TurnRequest{Input: host.Input{Text: text, Source: host.SourceFollowUp}}
			if err := l.q.pushFollowUp(req); err != nil {
				return SubmitOutcome{}, err
			}
			return SubmitOutcome{Disposition: host.DispositionQueued}, nil
		}
	}
	if err := l.q.push(host.Input{Text: text, Mode: host.ModeFollowUp, Source: host.SourceKeyboard}); err != nil {
		return SubmitOutcome{}, err
	}
	l.starting = true
	return SubmitOutcome{Disposition: host.DispositionStarted}, nil
}

// steer inserts text into the running turn. done is false when the session says
// there is no turn after all (then the caller sends it as a new line).
func (l *loopFront) steer(text string) (out SubmitOutcome, done bool, err error) {
	s := l.session()
	if s == nil {
		return SubmitOutcome{}, true, errHostChanged
	}
	res := s.Submit(host.Input{Text: text, Mode: host.ModeSteer, Source: host.SourceKeyboard})
	switch res.Disposition {
	case host.DispositionSteered:
		return SubmitOutcome{Disposition: host.DispositionSteered, ID: res.ID}, true, nil
	case host.DispositionReturned:
		return SubmitOutcome{Disposition: host.DispositionReturned, ID: res.ID, NoRefill: true,
			QueueFull: errors.Is(res.Err, personal.ErrSteerQueueFull)}, true, nil
	case host.DispositionQueued:
		return SubmitOutcome{Disposition: host.DispositionQueued, ID: res.ID}, true, nil
	case host.DispositionRejected:
		return SubmitOutcome{}, true, errHostChanged
	}
	return SubmitOutcome{}, false, nil
}

// Stop cancels the running turn (the page's stop button); false when none runs.
// The turn is read under the lock and cancelled after it is released.
func (l *loopFront) Stop() bool {
	l.inMu.Lock()
	t := l.turn
	l.inMu.Unlock()
	if t == nil {
		return false
	}
	t.Cancel()
	return true
}

// runReturned is the first thing the goroutine that ran Session.Run does once
// Run returned: from here on every send gets errHostChanged, even while the
// SessionEnd hook of the Close that follows still runs.
func (l *loopFront) runReturned() {
	l.inMu.Lock()
	l.wrapping = false
	l.closed = true
	l.inMu.Unlock()
}

// beginClose is called before the web side itself closes an idle session (idle
// release): it marks the session closed only when it is idle, re-checked under
// the lock (no turn, not wrapping, nothing queued). false means a send got in
// first and the release must be given up.
func (l *loopFront) beginClose() bool {
	l.inMu.Lock()
	defer l.inMu.Unlock()
	if l.closed {
		return true
	}
	if l.turn != nil || l.wrapping || l.starting || l.q.count() > 0 {
		return false
	}
	l.closed = true
	return true
}

// markClosing marks the session closed whatever it is doing (the server exits:
// a running turn is cancelled by Close, not waited for), so later sends get
// errHostChanged.
func (l *loopFront) markClosing() {
	l.inMu.Lock()
	l.closed = true
	l.inMu.Unlock()
}

// BeforeRead: the page draws nothing. A wrap-up window ends here; false ends the
// loop once the session is closing.
func (l *loopFront) BeforeRead(bool) bool {
	l.inMu.Lock()
	l.wrapping = false
	closed := l.closed
	l.inMu.Unlock()
	return !closed
}

func (l *loopFront) TakeFollowUp() (*host.TurnRequest, bool) {
	if l.gate != nil && !l.gate.admitStart() {
		return nil, false
	}
	req, ok := l.q.takeFollowUp()
	if !ok {
		if l.gate != nil {
			l.gate.releaseAdmit()
		}
		return nil, false
	}
	return req, true
}
func (l *loopFront) FollowUps() int { return l.q.count() }

// InputError: the web source only fails when it was closed.
func (l *loopFront) InputError(error) host.LoopAction { return host.LoopQuit }

// Intercept runs every input as a turn (no local commands on the web; a zero
// Decision would drop the input as handled). Once stopping has begun it refuses
// to admit another turn; the host loop settles any delivery batch of a refused
// input as failed.
func (l *loopFront) Intercept(in host.Input) host.Decision {
	if l.gate != nil && !l.gate.admitStart() {
		return host.Decision{Handled: true}
	}
	return host.Decision{Turn: &host.TurnRequest{Input: in}}
}

// sealStopping closes this front end's input immediately when the stop
// controller accepts a stop. It is synchronous and does not wait for Close.
func (l *loopFront) sealStopping() {
	l.markClosing()
	l.q.close()
}

// pendingWorkCount is the queued or starting input the stop controller counts
// as unfinished work before accepting a non-forced stop.
func (l *loopFront) pendingWorkCount() int {
	l.inMu.Lock()
	starting := l.starting
	n := l.q.count()
	l.inMu.Unlock()
	if starting && n == 0 {
		n = 1
	}
	return n
}

func (l *loopFront) PrepareTurn(*host.TurnRequest)                 {}
func (l *loopFront) AfterAnswer(context.Context, *host.TurnReport) {}

// TurnStarted records the turn for Stop and Submit and ends a wrap-up window.
// SetSteerable comes first: a steer must not reach the turn before it takes them.
func (l *loopFront) TurnStarted(t *host.Turn) {
	t.SetSteerable(true)
	l.inMu.Lock()
	l.turn = t
	l.wrapping = false
	l.starting = false
	l.inMu.Unlock()
}

// TurnInputEnded opens the wrap-up window: no current turn, sends are refused as
// busy until the next TurnStarted or BeforeRead. The lock is released before
// CloseInput.
func (l *loopFront) TurnInputEnded() {
	l.inMu.Lock()
	t := l.turn
	l.turn = nil
	l.wrapping = true
	l.inMu.Unlock()
	if t != nil {
		t.CloseInput()
	}
}

// TurnEnded only logs the error: the stream's turn_end comes from
// Frontend.Event(EventTurnEnd), the one source of it.
func (l *loopFront) TurnEnded(rep host.TurnReport) {
	if l.gate != nil {
		l.gate.releaseAdmit()
	}
	if rep.Err != nil {
		l.log.Warn("web turn failed", "error", rep.Err.Error())
	}
}

func (l *loopFront) AfterTurn(host.TurnReport) (*host.TurnRequest, bool) { return nil, false }

func (l *loopFront) ReturnSteers(texts []string) {
	if l.onReturnSteers != nil {
		l.onReturnSteers(texts)
	}
}

// ExitCounts is what the exit warning reports: the follow-ups and unread lines.
func (l *loopFront) ExitCounts() (int, bool) { return l.q.count(), false }

// ExitStep closes the input at StepCloseInput (the turn is over by then) and
// refuses later sends.
func (l *loopFront) ExitStep(step string) {
	if step != host.StepCloseInput {
		return
	}
	l.markClosing()
	l.q.close()
}

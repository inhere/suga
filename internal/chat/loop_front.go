package chat

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/chatui/lineedit"
)

// loopFront is the terminal chat's host.LoopFront: the fixed points where
// host.Session.Run calls back while it takes input, runs a turn and wraps it up.
// The loop, the turn driving, the hooks, the held messages and the delivery
// receipts are the host's; what is left here is what only a terminal can do (the
// prompt, the keys, the commands, the rendering, the check for a stop half way).
// The callbacks of the turn are in chat_turn.go, the commands (Intercept) in
// chat_loop.go.
type loopFront struct {
	s *chatState
	// tf is the notice front end of the session; it needs to know when a turn runs
	// (hook notices of a running turn take the waiting line down). May be nil.
	tf *termFrontend
	// waited is set while the prompt shows a Stop hook wait that no input has ended
	// yet (see BeforeRead).
	waited bool
	// turn is the input line of the running turn (nil: none or steering is off).
	turn *turnInput
	// autoPush and allEvidence are what the check of the running turn decided
	// (AfterAnswer) for the display (TurnEnded) and the push (AfterTurn).
	autoPush, allEvidence []personal.NudgeFinding
}

var _ host.LoopFront = (*loopFront)(nil)

// newLoopFront is the front end of s's session loop.
func newLoopFront(s *chatState) *loopFront {
	f := &loopFront{s: s}
	if s.sess != nil {
		f.tf, _ = s.sess.Frontend().(*termFrontend)
	}
	return f
}

// BeforeRead draws the prompt: the host waits for input right after it. false
// ends the loop (the input source is closing, or the process was interrupted).
func (f *loopFront) BeforeRead(waitingStop bool) bool {
	s := f.s
	// A Stop wait that ended with nothing typed leaves the cursor on the prompt's
	// line: the next prompt starts on a new one.
	if f.waited && !waitingStop {
		fmt.Fprintln(s.source)
	}
	f.waited = waitingStop
	return s.source.Request(s.render.Prompt(waitingStop))
}

// TakeFollowUp is the message queued with Tab during the turn that just ended: it
// is the turn that follows at once, before whatever arrives next (followup.go).
// Ended means ended here, a cancelled turn included. The person typed it here and
// it is not being inserted into a running turn: the turn it starts is their own
// input. The host cuts a Stop hook wait short, as typing at the prompt does.
func (f *loopFront) TakeFollowUp() (*host.TurnRequest, bool) {
	s := f.s
	line, ok := s.followUps.take()
	if !ok {
		return nil, false
	}
	s.notifyQueue()
	s.render.FollowUpSent(line)
	return &host.TurnRequest{Input: host.Input{Text: line}}, true
}

// FollowUps is how many messages wait in the Tab queue.
func (f *loopFront) FollowUps() int { return len(f.s.followUps.pending()) }

// InputError is what Ctrl-C and the end of input mean at the prompt. Ctrl-C exits
// only when pressed twice in a row within exitConfirmWindow, so a stray one does
// not end the chat. Ctrl-D (EOF) still exits at once. The clock belongs to the
// input source, shared with the reads during a turn (m7).
func (f *loopFront) InputError(err error) host.LoopAction {
	s := f.s
	f.waited = false
	if errors.Is(err, lineedit.ErrInterrupt) && !s.source.takeInterrupt() {
		if s.source.terminal != nil {
			s.source.terminal.AbortLine()
		}
		s.render.Hint(s.tr().T("status.exit.confirm"))
		return host.LoopContinue
	}
	if errors.Is(err, io.EOF) {
		return host.LoopQuit
	}
	return host.LoopFail
}

// ReturnSteers writes messages a cancelled or failed turn could not deliver back
// into the input line, one line each, in front of whatever is half typed; they are
// not run: ending the turn is meant to stop the agent (design D4).
func (f *loopFront) ReturnSteers(texts []string) {
	f.s.source.putBackLine(strings.Join(texts, "\n"))
}

// notifyQueue tells the session the Tab queue changed (State.Queue.FollowUp).
func (s *chatState) notifyQueue() {
	if s.sess != nil {
		s.sess.NotifyQueue()
	}
}

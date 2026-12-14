package chat

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/chatui/lineedit"
)

// The chat tests that used to call the chat's own turn loop (runTurn) drive the
// host's Session.Run through the helpers below: Run is the only way a turn runs now.
// The helpers keep the tests' view of a turn - "run this line, return when the turns
// it started are over" - without a prompt or a keyboard of their own.

// errLoopDone is the end of input the helpers give Run once the turns they were
// asked for are over; it ends Run without closing the session, so a test can run
// another turn on the same session afterwards.
var errLoopDone = errors.New("test loop done")

// doneSource is the input source Run reads in a test: the chat's own source (its
// deliveries and keys), except for the read errors, which only the helper sends.
type doneSource struct {
	host.InputSource
	errs chan error
}

func (s doneSource) Errors() <-chan error { return s.errs }

// CompleteLine does nothing: the error the helper sends does not end a read of the
// real source (a turn's steer read goes on, as it does between two turns of chat).
func (s doneSource) CompleteLine() {}

// doneFront is the chat's loopFront that starts the turn it was given (through
// TakeFollowUp, so no prompt and no Intercept) and ends Run when it is asked for
// input more often than the test wants.
type doneFront struct {
	*loopFront
	first *host.TurnRequest
	// reads is how many times Run may wait for input before the loop is ended.
	reads int
	asked int
	errs  chan error
}

func (f *doneFront) TakeFollowUp() (*host.TurnRequest, bool) {
	if f.first != nil {
		req := f.first
		f.first = nil
		return req, true
	}
	return f.loopFront.TakeFollowUp()
}

// BeforeRead draws no prompt (the tests read the fake terminal themselves).
func (f *doneFront) BeforeRead(bool) bool {
	f.asked++
	if f.asked > f.reads {
		select {
		case f.errs <- errLoopDone:
		default:
		}
	}
	return true
}

func (f *doneFront) InputError(err error) host.LoopAction {
	if errors.Is(err, errLoopDone) {
		return host.LoopFail
	}
	return f.loopFront.InputError(err)
}

// runRequest runs req through Session.Run, and the turns that follow it (a push,
// the messages a turn handed back, a queued follow-up), then returns. The session
// is left open.
func (s *chatState) runRequest(req *host.TurnRequest) error {
	return s.runLoop(req, 0)
}

// runInput waits for one input of the session (a delivery, a task notice) and runs
// the turn it starts: what the chat loop does after a prompt, without the prompt.
func (s *chatState) runInput() error {
	return s.runLoop(nil, 1)
}

func (s *chatState) runLoop(first *host.TurnRequest, reads int) error {
	errs := make(chan error, 1)
	s.sess.SetInput(doneSource{InputSource: s.source, errs: errs})
	err := s.sess.Run(&doneFront{loopFront: newLoopFront(s), first: first, reads: reads, errs: errs})
	if errors.Is(err, errLoopDone) {
		return nil
	}
	return err
}

// runTurn runs one turn of line, as the person typed it or as an injected message.
func (s *chatState) runTurn(line string, injected bool, images []agentcore.ImagePart) error {
	return s.runRequest(&host.TurnRequest{Input: host.Input{Text: line, Injected: injected, Images: images}})
}

// setTurnBusy is what a turn start/end does to the input source: the host marks the
// inbox busy, then the chat puts the terminal in the turn's mode (TurnStarted).
func setTurnBusy(s *chatInputSource, busy bool) {
	s.inbox.SetBusy(busy)
	s.SetTurnMode(busy)
}

// exited reports that the session ran its exit sequence (a second Ctrl-C during a
// turn makes Run leave: it closes the session itself).
func exited(sess *host.Session) bool {
	select {
	case <-sess.Done():
		return true
	default:
		return false
	}
}

// TestLoopFrontBeforeRead: the prompt is drawn for every wait, and a Stop wait that
// ended with nothing typed starts the next prompt on a line of its own.
func TestLoopFrontBeforeRead(t *testing.T) {
	// A source without a terminal writes the prompt itself, so the output shows
	// exactly what BeforeRead printed.
	newFront := func(t *testing.T) (*loopFront, *syncOutput) {
		t.Helper()
		out := &syncOutput{}
		source, err := newChatInputSource(context.Background(), strings.NewReader(""), out)
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = source.Close() })
		state := &chatState{source: source, render: newRenderer(rendererOptions{Out: out, Err: out})}
		return newLoopFront(state), out
	}

	t.Run("a prompt per wait", func(t *testing.T) {
		f, out := newFront(t)
		assert.True(t, f.BeforeRead(false))
		waitUntil(t, "the prompt is drawn", func() bool { return strings.Contains(out.String(), "❯") })
		assert.Eq(t, 0, strings.Count(out.String(), "\n"))
	})

	t.Run("a Stop wait that ended without input leaves a newline", func(t *testing.T) {
		f, out := newFront(t)
		assert.True(t, f.BeforeRead(true))
		assert.True(t, f.BeforeRead(false))
		assert.Eq(t, 1, strings.Count(out.String(), "\n"))
	})

	t.Run("input that ended the wait leaves none", func(t *testing.T) {
		f, out := newFront(t)
		assert.True(t, f.BeforeRead(true))
		// Typing during the wait: the host hands the line to Intercept next.
		f.waited = false
		assert.True(t, f.BeforeRead(false))
		assert.Eq(t, 0, strings.Count(out.String(), "\n"))
	})
}

// TestLoopFrontInputError: Ctrl-C at the prompt leaves only when pressed twice,
// Ctrl-D leaves at once, any other error ends the chat with it.
func TestLoopFrontInputError(t *testing.T) {
	h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
	f := newLoopFront(h.state)
	t.Run("the first Ctrl-C asks for confirmation", func(t *testing.T) {
		assert.Eq(t, host.LoopContinue, f.InputError(lineedit.ErrInterrupt))
		assert.StrContains(t, h.out.String(), testTranslator.T("status.exit.confirm"))
	})
	t.Run("the second Ctrl-C within the window leaves", func(t *testing.T) {
		assert.Eq(t, host.LoopQuit, f.InputError(lineedit.ErrInterrupt))
	})
	t.Run("end of input leaves", func(t *testing.T) {
		assert.Eq(t, host.LoopQuit, f.InputError(io.EOF))
	})
	t.Run("another error fails", func(t *testing.T) {
		assert.Eq(t, host.LoopFail, f.InputError(errors.New("boom")))
	})
}

// TestLoopFrontTakeFollowUp: a message queued with Tab becomes the turn after the
// one that ended, as the person's own input, and is shown as sent.
func TestLoopFrontTakeFollowUp(t *testing.T) {
	h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
	f := newLoopFront(h.state)
	_, ok := f.TakeFollowUp()
	assert.False(t, ok)

	h.state.followUps.push("下一句")
	assert.Eq(t, 1, f.FollowUps())
	req, ok := f.TakeFollowUp()
	assert.Require(t, assert.True(t, ok))
	assert.Eq(t, "下一句", req.Input.Text)
	assert.False(t, req.Input.Injected)
	assert.Eq(t, 0, f.FollowUps())
	assert.StrContains(t, h.out.String(), "[排队] 下一句（已发送）")
}

// TestLoopFrontReturnSteers: what a cancelled turn gives back goes into the input
// line, one message per line.
func TestLoopFrontReturnSteers(t *testing.T) {
	h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
	f := newLoopFront(h.state)
	f.ReturnSteers([]string{"第一句", "第二句"})
	line, _ := h.source.terminal.TakeLine()
	assert.Eq(t, "第一句\n第二句", line)
}

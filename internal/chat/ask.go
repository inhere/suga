package chat

import (
	"context"
	"strings"
	"time"

	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// askPollInterval is how often Ask re-checks a pending read that is between
// states (just starting, or its finished line not yet in events).
const askPollInterval = 2 * time.Millisecond

// chatAsker binds the chat terminal to the approval layer (tools.Asker).
type chatAsker struct {
	source   *chatInputSource
	render   *Renderer
	notifier chatNotifier
}

// CanAsk implements tools.AskProbe: a question can reach a person only while
// the input source has a terminal and is not closed (Ask would return
// tools.ErrCannotAsk otherwise).
func (a chatAsker) CanAsk() bool { return a.source != nil && a.source.canAsk() }

// canAsk reads the terminal and the closed flag; closed is guarded by mu.
func (s *chatInputSource) canAsk() bool {
	if s.terminal == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed
}

func (a chatAsker) Ask(ctx context.Context, q tools.Question) (string, error) {
	// The question borrows the input line, so the turn's status line above it goes
	// away for as long as the question is up (it would read as if the tool were
	// still working away on its own) and comes back after the answer.
	a.render.suspendStatus()
	defer a.render.resumeStatus()
	a.notifier.notify(a.render.tr().T("approval.notify.waiting", map[string]any{"tool": q.Tool}))
	detail, prompt := a.presentation(q)
	return a.source.Ask(ctx, detail, prompt)
}

// presentation is what is shown above the question and the line the answer is
// typed on. A worker sub-agent's question is labelled with its source and shows
// the diff of the call it names, computed from the question's own arguments: the
// renderer's pending change belongs to the main turn's own call, not to it. The
// main chain keeps its diff: a file_edit/file_write is shown as the diff it would
// make first, so the person answers having seen what the call changes (same cut
// as any preview).
func (a chatAsker) presentation(q tools.Question) (detail, prompt string) {
	if q.Source != "" {
		q.Prompt = a.render.tr().T("host.worker.prompt", map[string]any{"source": q.Source}) + " " + q.Prompt
		return a.workerDiff(q) + a.render.ApprovalDetails(q), a.render.ApprovalPrompt(q)
	}
	return a.render.ApprovalDiff(q.Tool) + a.render.ApprovalDetails(q), a.render.ApprovalPrompt(q)
}

// workerDiff renders the change a worker's call would make, computed from the
// question's own arguments (q.Workspace, q.Args) by the same diffview call the
// main chain previews with. It is empty when there is nothing to preview.
func (a chatAsker) workerDiff(q tools.Question) string {
	change, ok := diffview.Call(q.Workspace, q.Tool, q.Args)
	if !ok || change == nil {
		return ""
	}
	var b strings.Builder
	for _, line := range buildDiffLines(a.render.tr(), change, a.render.diffLimit(), 0) {
		b.WriteString(line.Paint(a.render.opts.Color))
		b.WriteByte('\n')
	}
	return b.String()
}

// Ask shows detail and reads one answer line on prompt, in the middle of a
// turn. Nothing typed before the question can become the answer:
//
//  1. Raw mode for the question (turnActive is cleared meanwhile); afterwards
//     turnActive and cooked mode are restored, so Ctrl-C in a tool that runs
//     next raises SIGINT again.
//  2. Unread terminal input is flushed; a byte the reader already holds is
//     dropped (inputEpoch) and one already passed to the editor is waited for.
//     A byte the byte pump holds (the activity handshake, or the lone-Esc wait)
//     is dropped the same way: it was read before the flush, so its epoch no
//     longer matches by the time the pump hands it over.
//  3. A read started before the turn may still be pending: a line that already
//     finished (in events, or on the way) is kept as the next input after the
//     turn and a new read asks the question, while a read still editing has its
//     half-typed line taken out (prefilled into the next prompt read) and
//     answers the question itself.
//  4. activity events are acknowledged; the answer stays out of history;
//     deliveries keep queueing (they are never read here).
//
// The read in progress answers in modeAsk: whatever it reads while the question is
// on screen goes to "answers", Ask's own channel, so no consumer of the prompt or
// turn channel can take an answer as input of its own (N5). A line that finished just
// before the question is taken out of either channel (settlePendingRead), and endAsk
// gives the read its mode back.
//
// Ctrl-C/Ctrl-D returns tools.ErrAskCancelled. Without a terminal it returns
// tools.ErrCannotAsk.
func (s *chatInputSource) Ask(ctx context.Context, detail, prompt string) (string, error) {
	if s.terminal == nil {
		return "", tools.ErrCannotAsk
	}
	s.askMu.Lock()
	defer s.askMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", tools.ErrCannotAsk
	}
	s.turnActive = false
	// The read in progress is the answer read now: its result goes to answers, so no
	// other consumer can take it as input of its own, and Ctrl-C cancels the question
	// even with text typed (the read of a prompt or of a turn drops such a line and
	// goes on instead). Both are given back by endAsk.
	prevMode, prevClears := s.readMode, s.ctrlCClears
	s.readMode, s.ctrlCClears = modeAsk, false
	if err := s.enterRawLocked(); err != nil {
		s.readMode, s.ctrlCClears = prevMode, prevClears
		s.turnActive = true
		s.mu.Unlock()
		return "", err
	}
	if s.flushInput != nil {
		_ = s.flushInput() // best effort: the epoch below still drops held bytes
	}
	s.inputEpoch++
	// An answer left over from a question that was cancelled must not be read as the
	// answer of this one: drop it (and acknowledge its activity, which the pump may
	// be waiting for).
	select {
	case event := <-s.answers:
		if event.activity {
			s.AckActivity()
		}
	default:
	}
	for s.handing {
		s.cond.Wait()
	}
	pending := s.pending
	s.mu.Unlock()

	var held *chatInputEvent
	answerRead := false // an answer read is outstanding (its event not consumed)
	answered := false   // the answer was consumed; a borrowed steer read must be re-armed
	defer func() {
		s.endAsk(held, answerRead, prevMode, prevClears)
		// Ask may borrow the read that keeps chat.steering alive during the turn. That
		// read ends after delivering the answer (serve stops for modeAsk), so restore
		// the same generation before the model asks its next question. A failed or
		// cancelled answer must not start a new read after the turn is ending.
		if answered && prevMode == modeSteer && ctx.Err() == nil {
			_ = s.request(steerPrompt, modeSteer, prevClears)
		}
	}()

	reuse := false
	if pending {
		var err error
		if held, reuse, err = s.settlePendingRead(ctx); err != nil {
			return "", err
		}
	}

	if _, err := s.Write([]byte(detail)); err != nil {
		return "", err
	}
	answerRead = true
	if reuse {
		// The read a turn started is borrowed (design N5): the question draws its own
		// prompt on it and the answer shows as it is typed (UpdatePrompt repaints
		// even when no line is on the screen).
		if err := s.terminal.UpdatePrompt(prompt); err != nil {
			return "", err
		}
		// The borrowed read is answering the question now: endAsk gives it its mode's
		// Ctrl-C behaviour back (the read is the person's own input line again).
		s.terminal.SetCtrlCClearsLine(false)
	} else {
		// A previous question can have just restored the turn prompt while its read
		// ended. Repaint the new question before asking the reader for a fresh read;
		// readLine's SetPrompt only affects a block that is not already on screen.
		if err := s.terminal.UpdatePrompt(prompt); err != nil {
			return "", err
		}
		s.mu.Lock()
		s.pending = true
		s.mu.Unlock()
		select {
		case s.requests <- chatInputRequest{prompt: prompt}:
		case <-ctx.Done():
			s.CompleteLine() // the request was never taken
			answerRead = false
			return "", ctx.Err()
		case <-s.ctx.Done():
			return "", s.ctx.Err()
		}
	}
	for {
		var event chatInputEvent
		select {
		case event = <-s.answers:
		case in := <-s.lineCh:
			event = chatInputEvent{line: in.Text}
		case <-s.activityCh:
			event = chatInputEvent{activity: true}
		case err := <-s.errCh:
			event = chatInputEvent{err: err}
		case <-ctx.Done():
			return "", ctx.Err()
		case <-s.ctx.Done():
			return "", s.ctx.Err()
		}
		if event.activity {
			s.AckActivity()
			continue
		}
		s.CompleteLine()
		answerRead = false
		if event.err != nil {
			s.terminal.AbortLine()
			return "", tools.ErrAskCancelled
		}
		answered = true
		return event.line, nil
	}
}

// settlePendingRead finds out what the read started before the turn is doing.
// It returns the finished line to keep (held), or reuse=true when the read is
// still editing and will answer the question (its half line is saved).
func (s *chatInputSource) settlePendingRead(ctx context.Context) (held *chatInputEvent, reuse bool, err error) {
	// take handles one event: activity is acknowledged (its held byte is
	// dropped by the epoch); anything else is the finished line.
	take := func(event chatInputEvent) *chatInputEvent {
		if event.activity {
			s.AckActivity()
			return nil
		}
		return &event
	}
	for {
		// The finished line may wait on either channel: a prompt read delivers to
		// events, a read that already answered a question to answers.
		select {
		case event := <-s.answers:
			if held = take(event); held != nil {
				return held, false, nil
			}
			continue
		default:
		}
		if event, ok := s.takePromptEvent(); ok {
			if held = take(event); held != nil {
				return held, false, nil
			}
			continue
		}
		line, reading := s.terminal.TakeLine()
		s.addSavedLine(line)
		if reading {
			return nil, true, nil
		}
		// Not editing: the read is just starting, or its line is on the way.
		select {
		case event := <-s.answers:
			if held = take(event); held != nil {
				return held, false, nil
			}
		case in := <-s.lineCh:
			if held = take(chatInputEvent{line: in.Text}); held != nil {
				return held, false, nil
			}
		case <-s.activityCh:
			take(chatInputEvent{activity: true})
		case err := <-s.errCh:
			if held = take(chatInputEvent{err: err}); held != nil {
				return held, false, nil
			}
		case <-time.After(askPollInterval):
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-s.ctx.Done():
			return nil, false, s.ctx.Err()
		}
	}
}

// endAsk restores the turn state: cooked mode and turnActive, the mode and the
// Ctrl-C behaviour the question replaced, and a line that finished before the
// question goes back to events as the next input (unless an answer read is still
// outstanding, which only happens when the turn is being cancelled).
func (s *chatInputSource) endAsk(held *chatInputEvent, answerRead bool, mode inputMode, ctrlCClears bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turnActive = true
	s.readMode, s.ctrlCClears = mode, ctrlCClears
	if s.terminal != nil {
		s.terminal.SetCtrlCClearsLine(ctrlCClears)
	}
	if s.steering {
		// The turn keeps reading the keyboard after the question (chat.steering):
		// back to raw input, not cooked.
		_ = s.enterRawLocked()
	} else {
		_ = s.leaveRawLocked()
	}
	if mode == modeSteer && s.terminal != nil {
		// Back at the turn's own input line: the shared read echoes again (a question
		// that hid it gives it back) and shows the turn's prompt instead of the
		// question's, so the person can go on typing.
		s.terminal.RestoreEcho()
		_ = s.terminal.UpdatePrompt(steerPrompt)
	}
	if held != nil && !answerRead {
		s.pending = true
		s.putBackPromptEvent(*held)
	}
}

// takePromptEvent takes the prompt read's event that is waiting, if any.
func (s *chatInputSource) takePromptEvent() (chatInputEvent, bool) {
	select {
	case in := <-s.lineCh:
		return chatInputEvent{line: in.Text}, true
	case <-s.activityCh:
		return chatInputEvent{activity: true}, true
	case err := <-s.errCh:
		return chatInputEvent{err: err}, true
	default:
		return chatInputEvent{}, false
	}
}

// putBackPromptEvent gives a finished line (or its error) back to the prompt
// channels as the next input; dropped when one is already waiting there.
func (s *chatInputSource) putBackPromptEvent(event chatInputEvent) {
	if event.err != nil {
		select {
		case s.errCh <- event.err:
		default:
		}
		return
	}
	select {
	case s.lineCh <- host.Input{Text: event.line, Mode: host.ModeFollowUp, Source: host.SourceKeyboard}:
	default:
	}
}

func (s *chatInputSource) addSavedLine(line string) {
	if line == "" {
		return
	}
	s.mu.Lock()
	s.savedLine += line
	s.mu.Unlock()
}

func (s *chatInputSource) takeSavedLine() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := s.savedLine
	s.savedLine = ""
	return saved
}

func (s *chatInputSource) Epoch() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inputEpoch
}

// HandOver marks a byte as passed to the line editor, unless the input was
// flushed after it was read (then it must be dropped and false is returned).
func (s *chatInputSource) HandOver(epoch uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inputEpoch != epoch {
		return false
	}
	s.handing = true
	return true
}

// OnConsumed records that the line editor processed the last byte it got.
func (s *chatInputSource) OnConsumed() {
	s.mu.Lock()
	if s.handing {
		s.handing = false
		s.cond.Broadcast()
	}
	s.mu.Unlock()
}

package chat

import (
	"errors"
	"io"
	"strings"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
)

// Steering and ending one turn only (design "chat：输入层按模式分流" and "chat：
// 退回插话的处理"): while a turn runs the input line stays available in steer
// mode. Enter inserts a message into the running turn (the model sees it before
// its next request), Esc or a single Ctrl-C end this turn only (a second Ctrl-C
// within exitConfirmWindow leaves chat). The consumer here runs next to
// runner.Run; the messages a turn never delivered come back through
// RunResult.ReturnedSteers and are settled below: a completed turn's ones become
// a turn of their own right away, a cancelled or failed turn's ones go back to
// the input line and are not run.

// steerPrompt is the prompt of the read that stays open during a turn (design
// D2/Q1).
const steerPrompt = "↳ "

// errExitChat ends the chat REPL: a second Ctrl-C during a turn asked to leave.
// Run's loop turns it into the same clean exit as the second Ctrl-C at the
// prompt.
var errExitChat = errors.New("leave chat")

// What chat says about a message inserted into the running turn: it waits for
// the turn's next model request, a request carried it, the person took it back
// for editing, or the turn did not take it (it was already ending, or its inbox
// was full).
const (
	steerWaitingSuffix   = "（等待送达）"
	steerTakenSuffix     = "（已送达）"
	steerWithdrawnSuffix = "（已撤回）"
	steerLateSuffix      = "（本轮未接收，稍后处理）"
)

// turnInput is the input of one running turn: the steer read the source serves
// and the goroutine acting on what it reads. runTurn starts it right before
// runner.Run and ends it when the turn is over.
type turnInput struct {
	state *chatState
	gen   uint64
	stop  chan struct{}
	done  chan struct{}
	// turn is the host's turn this input feeds: it records the inserted messages,
	// and its outcome (host.TurnOutcome: the messages the turn never took, the
	// count the status line shows, whether the person ended or left) is read
	// once the consumer is gone.
	turn *host.Turn
}

// startTurnInput opens the turn's input line: the source reads in steer mode and
// the returned consumer turns what it reads into an inserted message, "end this
// turn only" or "leave chat". It returns nil when steering is off (chat.steering
// off, or an input that is not a terminal): the turn then keeps the plain
// behaviour and nothing is read during it.
func (s *chatState) startTurnInput(ht *host.Turn) *turnInput {
	if !s.steering {
		return nil
	}
	gen, ok := s.source.RequestSteer(steerPrompt)
	if !ok {
		return nil
	}
	turn := &turnInput{state: s, gen: gen, stop: make(chan struct{}), done: make(chan struct{}), turn: ht}
	ht.SetSteerable(true)
	// The turn whose read is open: the session socket inserts `suga send --steer`
	// messages into it while it runs (steer_send.go), and Up on the empty input
	// line asks it for the messages it is still waiting to deliver.
	s.setCurrentTurn(turn)
	s.source.setWithdraw(turn.withdraw)
	// Tab on a non-empty line queues it for the next turn instead of inserting it
	// into this one (followup.go, issue suga-8pug).
	s.source.setFollowUp(s.queueFollowUp)
	go turn.consume()
	return turn
}

// setWithdraw installs (or clears, with nil) what Up on an empty input line asks
// for a line while a read is in progress: the turn whose read is open.
func (s *chatInputSource) setWithdraw(withdraw func() (string, bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.withdraw = withdraw
}

// withdrawSteers serves the line editor's Up key (lineedit.WithdrawCallback): only
// the read of a running turn has something to take back, so every other read (the
// prompt between turns, an approval question) leaves Up to the editor (history).
func (s *chatInputSource) withdrawSteers() (string, bool) {
	s.mu.Lock()
	mode, withdraw := s.readMode, s.withdraw
	s.mu.Unlock()
	if mode != modeSteer || withdraw == nil {
		return "", false
	}
	return withdraw()
}

// consume acts on the events of the turn's read until the turn is over.
func (t *turnInput) consume() {
	defer close(t.done)
	for {
		select {
		case <-t.stop:
			return
		case event := <-t.state.source.TurnEvents():
			t.handle(event)
		}
	}
}

// handle turns one event of the turn's read into what it means for the running
// turn: Esc and a single Ctrl-C end this turn only, a second Ctrl-C leaves chat,
// a submitted line is a message to insert. The keys of an older steer read (an
// Esc the pump decided just as the previous turn ended) belong to a turn that is
// over and are dropped; their lines are not, a message the person typed is
// theirs whichever turn reads it.
func (t *turnInput) handle(event chatInputEvent) {
	if event.key != keyNone {
		if event.gen != t.gen {
			return
		}
		t.endTurn(event.key == keyExit)
		return
	}
	if event.err != nil {
		return
	}
	t.insert(event.line)
}

// endTurn records that the person asked to end this turn only, or to leave chat,
// and cancels the turn's context: the model request or tool call in flight ends
// with it. The turn itself stays the runner's business (it is stored as
// cancelled), so chat keeps going.
func (t *turnInput) endTurn(exit bool) {
	if exit {
		// Leaving chat: the host marks the turn as ended by the exit and cancels it,
		// and returns at once - the turn's wrap-up waits for this goroutine.
		t.state.sess.Close(host.CloseExit)
		return
	}
	t.turn.Cancel()
}

// insert hands one message a person typed at the keyboard to the running turn.
func (t *turnInput) insert(line string) {
	text := canonCommandLine(strings.TrimSpace(line))
	if text == "" {
		return
	}
	// :undo and :checkpoints are never steering either: they read and change the
	// session's files (:rewind, :fork and :bg the session's history too), so the line goes back to the input line and runs at the
	// next prompt, after the turn. External delivery bypasses insert and stays
	// ordinary model input.
	if isUndoCommand(text) || isCheckpointCommand(text) || isRewindCommand(text) || isForkCommand(text) || isBgCommand(text) {
		t.state.render.Hint(t.state.tr().T("status.undo.busy"))
		t.state.source.putBackLine(line)
		return
	}
	// :go starts a turn, which this one is not: back to the input line too, with
	// its own hint (chat_go.go).
	if isGoCommand(text) {
		t.state.render.Hint(t.state.tr().T("status.go.busy"))
		t.state.source.putBackLine(line)
		return
	}
	// :nudge only changes the check mode (an atomic): it runs right here as well,
	// and a bad argument leaves the mode as it is (chat_go.go).
	if isNudgeCommand(text) {
		t.state.runNudgeCommand(text)
		return
	}
	// :queue reads and clears this chat's own follow-up queue, which a turn is
	// what fills: it changes no session state, so it runs right here instead of
	// going back to the input line (followup.go).
	if isQueueCommand(text) {
		t.state.runQueueCommand(text)
		return
	}
	// Any other command of the table (:quit, :session, :help, :compact …) is not
	// a message either: it goes back to the input line and runs at the next
	// prompt, after the turn (suga-pdtx: :quit used to reach the model).
	if isTableCommand(text) {
		t.state.render.Hint(t.state.tr().T("status.undo.busy"))
		t.state.source.putBackLine(line)
		return
	}
	// A local command cannot run while the turn does (the prompt belongs to the
	// turn): the line is not inserted as a message either, it goes back to the
	// input line for the next prompt (the way a message the turn refused does).
	if _, isLocal := parseLocalCommand(line); isLocal {
		t.state.render.Hint(t.state.tr().T("status.local.command_busy"))
		t.state.source.putBackLine(line)
		return
	}
	state := t.state
	res := state.sess.Submit(host.Input{Text: text, Mode: host.ModeSteer, Source: host.SourceKeyboard})
	if res.Err != nil {
		// The inbox holds steerCapacity messages already (design D11): say so, the
		// message becomes the next input rather than growing the queue further.
		state.render.Hint(state.tr().T("status.steering.full"))
		return
	}
	if res.Accepted {
		state.render.SteerWaiting(text)
		return
	}
	state.render.SteerLate(text)
}

// withdraw takes the messages still waiting in the running turn's inbox back out of
// it and reports their text, so the input line can carry it for editing (Up on an
// empty line, the counter-key of the Enter that inserted them). Only the messages
// typed at this keyboard come back: a `suga send --steer` message has a sender
// waiting for its own fate (Runner.WithdrawSteers). Each one is shown where it was
// shown as waiting, as withdrawn. The second return value is false when nothing was
// waiting, in which case Up keeps its usual meaning (history).
func (t *turnInput) withdraw() (string, bool) {
	if t == nil || t.state == nil {
		return "", false
	}
	steers := t.turn.Withdraw()
	if len(steers) == 0 {
		return "", false
	}
	texts := make([]string, 0, len(steers))
	for _, s := range steers {
		texts = append(texts, s.Text)
		t.state.render.SteerWithdrawn(s.Text)
	}
	// One line per message, in the order they were typed: the joined text is put
	// back on the input line and submitted again as one message (steering.go puts
	// the messages of a finished turn back the same way).
	return strings.Join(texts, "\n"), true
}

// unacceptedCount is how many inserted messages the running turn did not take
// so far (typed into a turn that was already ending): they run as the next
// input, so the stall judge must not push over them. A nil turn (steering off)
// has none.
func (t *turnInput) unacceptedCount() int {
	if t == nil {
		return 0
	}
	return t.turn.UnacceptedCount()
}

// end stops the consumer. What the read reported while the turn was ending is
// taken here (drain): the consumer is gone, so it would sit in the channel
// otherwise. What the turn did with the inserted messages is the host turn's
// outcome (host.Turn.Outcome).
func (t *turnInput) end() {
	if t == nil {
		return
	}
	// The read is over: nothing can be inserted into this turn any more, and Up no
	// longer has a waiting message to take back.
	t.turn.CloseInput()
	t.state.dropCurrentTurn(t)
	t.state.source.setWithdraw(nil)
	t.state.source.setFollowUp(nil)
	close(t.stop)
	<-t.done
	t.drain()
}

// drain takes the events of the turn's read that were delivered after the
// consumer stopped: a key still counts (a second Ctrl-C asks to leave chat even
// though the turn is over) and a line is a message that waits for the person's
// next input. A key of another read is dropped by its generation.
func (t *turnInput) drain() {
	for {
		select {
		case event := <-t.state.source.TurnEvents():
			t.handle(event)
		default:
			return
		}
	}
}

// steerOut is where chat writes what may land while the input line is on screen
// (chat.steering): hook notices, errors and the process log. A direct write to
// stderr would sit on top of the line the person is editing - the editor repaints
// only what it wrote itself - so while the line is up those writes go through the
// input source (lineedit prints them above the line and redraws it), and
// otherwise to the stream they always used (design N4).
type steerOut struct {
	source   *chatInputSource
	fallback io.Writer
}

func (w steerOut) Write(p []byte) (int, error) {
	if w.source.lineOnScreen() {
		return w.source.Write(p)
	}
	return w.fallback.Write(p)
}

// steerReturn is one message inserted into a finished turn that no model request
// carried, as chat has to handle it.
type steerReturn struct {
	// id is the steer's own id: it names the message for a sender waiting on it
	// (steer_send.go) and is ignored for the messages a person typed here.
	id   string
	text string
	// sender is who sent it: "" for the person at this keyboard, otherwise the
	// sender of a message that came from elsewhere (SteerSender).
	sender string
}

// steerReturns lists what a finished turn leaves to chat (design D4): the
// messages the runner handed back - the ones a completed turn never delivered,
// or all of them for a cancelled or failed turn - followed by the ones this
// turn's input could not insert at all.
func steerReturns(returned, unaccepted []personal.Steer) []steerReturn {
	if len(returned)+len(unaccepted) == 0 {
		return nil
	}
	out := make([]steerReturn, 0, len(returned)+len(unaccepted))
	for _, s := range append(append([]personal.Steer(nil), returned...), unaccepted...) {
		out = append(out, steerReturn{id: s.ID, text: s.Text, sender: personal.SteerSender(s.Source)})
	}
	return out
}

// steerIDs lists the ids of the messages of a finished turn, so a waiting sender
// can be told what became of the one it sent.
func steerIDs(backs []steerReturn) []string {
	out := make([]string, 0, len(backs))
	for _, b := range backs {
		out = append(out, b.id)
	}
	return out
}

// typedHere reports whether the person at this keyboard typed any of the
// messages: a turn that runs on them is the person's own input, not an injected
// one (the transcript and the UserPromptSubmit hook record that flag).
func typedHere(backs []steerReturn) bool {
	for _, b := range backs {
		if b.sender == "" {
			return true
		}
	}
	return false
}

// steerLines renders inserted messages the way a prompt carries them: one line
// each. A message typed here is shown as it was typed; a message from elsewhere
// already carries its source label in its text (deliveryLineFor labeled it once
// when it was inserted, steer_send.go), so it is shown as it is and never
// relabeled (design review F6: the label is added exactly once).
func steerLines(backs []steerReturn) []string {
	lines := make([]string, 0, len(backs))
	for _, b := range backs {
		lines = append(lines, b.text)
	}
	return lines
}

// steerTurnOf is the turn the messages handed back by a completed turn run as.
// Only typed here: one turn of the person's own input. Only from elsewhere: an
// injected turn on all of them. Both: the person's line holds what was typed
// here, and the messages from elsewhere - labeled already - go in front of it as
// injected messages (steerTurn.pre), so none of them is stored or judged as the
// person's request (suga-c6v2).
func steerTurnOf(backs []steerReturn) *steerTurn {
	t := &steerTurn{ids: steerIDs(backs)}
	if !typedHere(backs) {
		t.line, t.injected = strings.Join(steerLines(backs), "\n"), true
		return t
	}
	var typed []steerReturn
	for _, b := range backs {
		if b.sender == "" {
			typed = append(typed, b)
			continue
		}
		t.pre = append(t.pre, personal.Steer{ID: b.id, Text: b.text, Source: "send:" + b.sender})
	}
	t.line = strings.Join(steerLines(typed), "\n")
	return t
}

// putSteersBack writes messages a cancelled or failed turn could not deliver back
// into the input line, one line each, in front of whatever is half typed; they
// are not run: ending the turn is meant to stop the agent (design D4).
func (s *chatState) putSteersBack(backs []steerReturn) {
	s.source.putBackLine(strings.Join(steerLines(backs), "\n"))
}

// steerBackNotice is what chat appends to a turn's end notice when N inserted
// messages went back to the input line ("" when there were none). The comma it
// starts with belongs to the notice it is appended to, so it is part of the
// catalog text.
func steerBackNotice(t i18n.Translator, n int) string {
	if n <= 0 {
		return ""
	}
	return trOf(t).T("status.steering.back_notice", map[string]any{"count": n})
}

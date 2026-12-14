package chat

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// termFrontend is the terminal chat's host.Frontend. It wraps what chat already
// has (the Renderer, the writers, the asker) and routes each host notice to the
// writer its line always went to. The long-turn notifier stays with chat's turn
// callbacks (loopFront).
type termFrontend struct {
	render *Renderer
	// tr formats the notices' words (nil uses the Chinese fallback, see trOf).
	tr i18n.Translator
	// w is the status/error writer (stderr, or the steer-aware error writer).
	w io.Writer
	// input is the input source writer; nil when the caller has none.
	input io.Writer
	// asker answers Ask; nil answers tools.ErrCannotAsk. Set by bind, read by
	// tool goroutines (guarded by mu).
	asker tools.Asker

	// errOut is where what may land while the input line is on screen goes (hook
	// notices of a turn, the note about a reply that reached the model late): the
	// steer-aware writer, or w when nil. Set by bindOut.
	errOut io.Writer
	// setTitle moves the terminal title to the session's new title (NoticeTitle);
	// nil leaves the title alone. Set by bindOut.
	setTitle func(title string)
	// turnActive is set while a turn runs (loopFront.TurnStarted to TurnInputEnded):
	// a hook notice of that time takes the waiting line down while it is written.
	turnActive atomic.Bool

	// exitCounts and exitStep are the parts of the exit sequence only chat can do
	// (host.ExitHooks); deliveryWarning words what a delivery with pictures should
	// tell its sender (host.DeliveryHooks). Each may be nil.
	exitCounts      func() (followUps int, localPending bool)
	exitStep        func(step string)
	deliveryWarning func(images int) string

	// mu guards state and the fields bind sets: the host sends notices from socket
	// goroutines while chat is still wiring its screen.
	mu    sync.Mutex
	state host.State
}

var (
	_ host.Frontend      = (*termFrontend)(nil)
	_ host.ExitHooks     = (*termFrontend)(nil)
	_ host.DeliveryHooks = (*termFrontend)(nil)
)

// bind gives a front end that was built before the screen existed (the host
// opens the session first) the renderer and the input source its notices need,
// and the asker that answers approval questions (nil without a terminal: nobody
// can answer then).
func (f *termFrontend) bind(render *Renderer, input io.Writer, asker tools.Asker) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.render, f.input, f.asker = render, input, asker
}

// bindOut gives the front end the writer for what may land while the input line is
// on screen and the move of the terminal title.
func (f *termFrontend) bindOut(errOut io.Writer, setTitle func(title string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errOut, f.setTitle = errOut, setTitle
}

// setTurnActive records that a turn runs (nil receiver: no front end to tell).
func (f *termFrontend) setTurnActive(active bool) {
	if f != nil {
		f.turnActive.Store(active)
	}
}

// canAsk is the host's CanAsk: a question can reach a person only while the bound
// asker says so (a terminal whose input is not closed). Before bind it is false.
func (f *termFrontend) canAsk() bool {
	f.mu.Lock()
	asker := f.asker
	f.mu.Unlock()
	if asker == nil {
		return false
	}
	probe, ok := asker.(tools.AskProbe)
	return !ok || probe.CanAsk()
}

// bindState gives the front end the state of the running chat: what a delivery
// with pictures tells its sender about this model, and what the exit warnings
// need of chat.
func (f *termFrontend) bindState(s *chatState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deliveryWarning = s.deliveryWarning
	f.exitCounts = func() (int, bool) {
		return len(s.followUps.pending()), s.localContext != ""
	}
}

// ExitCounts reports chat's part of the exit warnings: the follow-ups it queued
// and "!!" results that never went to the model.
func (f *termFrontend) ExitCounts() (int, bool) {
	if f.exitCounts == nil {
		return 0, false
	}
	return f.exitCounts()
}

// ExitStep runs one chat step of the exit sequence.
func (f *termFrontend) ExitStep(step string) {
	if f.exitStep != nil {
		f.exitStep(step)
	}
}

// DeliveryWarning is what a sender of pictures is told about this model.
func (f *termFrontend) DeliveryWarning(images int) string {
	f.mu.Lock()
	warn := f.deliveryWarning
	f.mu.Unlock()
	if warn == nil {
		return ""
	}
	return warn(images)
}

// Event renders a runner event through the Renderer; host events (turn_input,
// turn_end) need no screen output: chat echoes its own input and prints the
// turn status itself.
func (f *termFrontend) Event(e host.Event) {
	if e.Kind == host.EventRun && f.render != nil {
		f.render.Handle(e.Run)
	}
}

// Notice formats a host notice and prints it where the line always went.
func (f *termFrontend) Notice(n host.Notice) {
	f.mu.Lock()
	render, input, errOut, setTitle := f.render, f.input, f.errOut, f.setTitle
	f.mu.Unlock()
	if n.Kind == host.NoticeTitle {
		// The first message named the session: the terminal title follows the stored
		// title (same derivation, so both read the same).
		if setTitle != nil {
			setTitle(noticeStr(n, "title"))
		}
		return
	}
	out := formatNotice(f.tr, n)
	switch out.sink {
	case sinkHint:
		render.Hint(out.text)
	case sinkExternal:
		render.External(out.text)
	case sinkNotice:
		render.Notice(out.text)
	case sinkSteerWaiting:
		render.SteerWaiting(out.text)
	case sinkSteerDelivered:
		render.SteerDelivered(out.text)
	case sinkWriter:
		w := f.w
		if errOut != nil && (n.Kind == host.NoticeHookNotice || n.Kind == host.NoticeLostReply) {
			// What a turn's hooks say lands while the input line may be on screen.
			w = errOut
		}
		if w == nil {
			return
		}
		if n.Kind == host.NoticeHookNotice && f.turnActive.Load() && render != nil {
			// The notice goes to stderr while the waiting line sits on stdout: take
			// that line down (the tool result before started a new one) so the two
			// never end up on the same screen line, and put it back afterwards.
			render.stopThinking()
			fmt.Fprintln(w, out.text)
			render.startThinking()
			return
		}
		fmt.Fprintln(w, out.text)
	case sinkInput:
		if input != nil {
			fmt.Fprintln(input, out.text)
		}
	}
}

// Ask forwards to the bound asker; without one nobody can answer.
func (f *termFrontend) Ask(ctx context.Context, q tools.Question) (string, error) {
	f.mu.Lock()
	asker := f.asker
	f.mu.Unlock()
	if asker == nil {
		return "", tools.ErrCannotAsk
	}
	return asker.Ask(ctx, q)
}

// State keeps the latest snapshot; chat does not read it before T17.
func (f *termFrontend) State(s host.State) {
	f.mu.Lock()
	f.state = s
	f.mu.Unlock()
}

// frontend builds the notice front end of this chat state; the writer is the
// one the notice's line used to be printed to.
func (s *chatState) frontend(w io.Writer) *termFrontend {
	f := &termFrontend{render: s.render, tr: s.tr(), w: w}
	if s.source != nil {
		f.input = s.source
	}
	return f
}

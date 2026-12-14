package chat

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// termFrontend is the terminal chat's host.Frontend. It wraps what chat already
// has (the Renderer, the writers, the asker) and routes each host notice to the
// writer its line always went to. The terminal title and the long-turn notifier
// stay with chat's turn loop.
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

	// exitCounts, exitLost and exitStep are the parts of the exit sequence only
	// chat can do (host.ExitHooks); deliveryWarning words what a delivery with
	// pictures should tell its sender (host.DeliveryHooks). Each may be nil.
	exitCounts      func() (followUps, steersDropped int, localPending bool)
	exitLost        func() string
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
	f.exitCounts = func() (int, int, bool) {
		return len(s.followUps.pending()), s.steersDropped, s.localContext != ""
	}
	f.exitLost = func() string {
		if s.waiting != nil {
			s.lostReply = appendContext(s.lostReply, s.waiting.Interrupt(context.Background()))
		}
		return s.lostReply
	}
}

// ExitCounts reports chat's part of the exit warnings.
func (f *termFrontend) ExitCounts() (int, int, bool) {
	if f.exitCounts == nil {
		return 0, 0, false
	}
	return f.exitCounts()
}

// ExitLostReply interrupts a Stop wait still open and returns the reply it held.
func (f *termFrontend) ExitLostReply() string {
	if f.exitLost == nil {
		return ""
	}
	return f.exitLost()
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
	out := formatNotice(f.tr, n)
	f.mu.Lock()
	render, input := f.render, f.input
	f.mu.Unlock()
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
		if f.w != nil {
			fmt.Fprintln(f.w, out.text)
		}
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

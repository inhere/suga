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
// has (the Renderer, the terminal title, the notifier) and routes each host
// notice to the writer its line always went to. Until the host core drives chat
// (T17) chat still runs its own loop and only uses Notice; the other methods
// are the adapter the host will call.
type termFrontend struct {
	render *Renderer
	// tr formats the notices' words (nil uses the Chinese fallback, see trOf).
	tr i18n.Translator
	// w is the status/error writer (stderr, or the steer-aware error writer).
	w io.Writer
	// input is the input source writer; nil when the caller has none.
	input io.Writer
	// title and notifier are the terminal title and the long-turn notifier.
	title    *terminalTitle
	notifier chatNotifier
	// asker answers Ask; nil answers tools.ErrCannotAsk.
	asker tools.Asker

	mu    sync.Mutex
	state host.State
}

var _ host.Frontend = (*termFrontend)(nil)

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
	switch out.sink {
	case sinkHint:
		f.render.Hint(out.text)
	case sinkExternal:
		f.render.External(out.text)
	case sinkNotice:
		f.render.Notice(out.text)
	case sinkWriter:
		if f.w != nil {
			fmt.Fprintln(f.w, out.text)
		}
	case sinkInput:
		if f.input != nil {
			fmt.Fprintln(f.input, out.text)
		}
	}
}

// Ask forwards to the bound asker; without one nobody can answer.
func (f *termFrontend) Ask(ctx context.Context, q tools.Question) (string, error) {
	if f.asker == nil {
		return "", tools.ErrCannotAsk
	}
	return f.asker.Ask(ctx, q)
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

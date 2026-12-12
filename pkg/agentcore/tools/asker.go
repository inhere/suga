package tools

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrCannotAsk means nobody can be asked (no interactive terminal, or the
// asker is not bound yet). Approvers turn it into a refusal (fail closed).
var ErrCannotAsk = errors.New("no interactive terminal to ask for approval")

// ErrAskCancelled is returned when the person ends an approval question with
// Ctrl-C or Ctrl-D. It wraps context.Canceled so the runner records the turn as
// cancelled; the approval layer wraps it in tools.ErrAborted. A worker
// sub-agent's approval path turns it into a refusal of that call instead of
// aborting the main turn.
var ErrAskCancelled = fmt.Errorf("确认被取消: %w", context.Canceled)

// Question is one approval prompt for the person at the terminal.
type Question struct {
	// Tool is the name of the tool to approve.
	Tool string
	// Details are the full key arguments (command, path, query), already
	// redacted and never truncated; one entry per item, may span lines.
	Details []string
	// Prompt is the line the answer is typed on.
	Prompt string
	// Source labels a question that comes from a worker sub-agent (e.g.
	// "worker: fix the parser"); empty for the main chain's own questions.
	Source string
	// Workspace is the root the call's relative paths resolve against (a
	// worker's cwd); the asker renders the diff of Args with it. Empty = the
	// session workspace.
	Workspace string
	// Args are the call's arguments (paths already absolute for a worker), so
	// the asker can show the change the call would make.
	Args map[string]any
}

// Asker asks the person a question and returns the typed answer line.
// ErrCannotAsk means nobody can answer; any other error (the person pressed
// Ctrl-C, the turn was cancelled) aborts the turn.
type Asker interface {
	Ask(ctx context.Context, q Question) (string, error)
}

// BindableAsker is an Asker whose implementation is bound after the runtime is
// assembled (chat binds its terminal input once it exists). Unbound, it
// answers ErrCannotAsk, so every question is refused until a terminal is bound.
type BindableAsker struct {
	mu    sync.RWMutex
	asker Asker
}

// NewBindableAsker returns an unbound asker.
func NewBindableAsker() *BindableAsker { return &BindableAsker{} }

// Bind sets the asker that answers from now on; nil unbinds it.
func (b *BindableAsker) Bind(asker Asker) {
	b.mu.Lock()
	b.asker = asker
	b.mu.Unlock()
}

// Ask forwards to the bound asker, or returns ErrCannotAsk when none is bound.
func (b *BindableAsker) Ask(ctx context.Context, q Question) (string, error) {
	if b == nil {
		return "", ErrCannotAsk
	}
	b.mu.RLock()
	asker := b.asker
	b.mu.RUnlock()
	if asker == nil {
		return "", ErrCannotAsk
	}
	return asker.Ask(ctx, q)
}

// AskProbe is an optional interface of an Asker: CanAsk reports, without
// asking, whether a question put now could reach a person. A host layer that
// must not loosen a check when nobody can answer (a model-judged memory write)
// calls it before deciding; an Asker without it is taken as able to ask.
type AskProbe interface {
	CanAsk() bool
}

var _ AskProbe = (*BindableAsker)(nil)

// CanAsk reports false for a nil or unbound asker (every question would end in
// ErrCannotAsk); otherwise it asks the bound asker when that implements
// AskProbe, and says true when it does not.
func (b *BindableAsker) CanAsk() bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	asker := b.asker
	b.mu.RUnlock()
	if asker == nil {
		return false
	}
	if p, ok := asker.(AskProbe); ok {
		return p.CanAsk()
	}
	return true
}

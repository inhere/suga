package host

import (
	"context"
	"strconv"
	"sync/atomic"

	"github.com/inhere/suga/pkg/agentcore/tools"
)

// askBinding is the session's asker: the runtime's BindableAsker forwards every
// approval question here. It implements tools.Asker and tools.AskProbe.
//
// Whether anybody can answer is the front end's to say and it changes during
// the session (a terminal whose input was closed), so canAsk is called on every
// question and every probe, never cached at bind time.
type askBinding struct {
	s      *Session
	canAsk func() bool
	// seq numbers the questions of the session (Question.ID "q-<n>"); questions
	// come from tool goroutines, possibly several at once.
	seq atomic.Int64
}

var (
	_ tools.Asker    = (*askBinding)(nil)
	_ tools.AskProbe = (*askBinding)(nil)
)

// CanAsk reports whether a question put now could reach a person (nil: no).
func (a *askBinding) CanAsk() bool { return a.canAsk != nil && a.canAsk() }

// Ask refuses with tools.ErrCannotAsk, without calling the front end, when
// nobody can answer; otherwise it names the question and puts it to the front end.
func (a *askBinding) Ask(ctx context.Context, q tools.Question) (string, error) {
	if !a.CanAsk() {
		return "", tools.ErrCannotAsk
	}
	q.ID = "q-" + strconv.FormatInt(a.seq.Add(1), 10)
	// The question is in the waiting set (and State says waiting) for exactly as
	// long as the front end holds it; several tool goroutines may ask at once.
	a.s.addWaiting(Waiting{ID: q.ID, CallID: q.CallID})
	defer a.s.removeWaiting(q.ID)
	return a.s.frontend.Ask(ctx, q)
}

// bindAsker binds the session's asker to o.Asker (Open calls it); the exit
// sequence unbinds it (unbindAsker).
func (s *Session) bindAsker() {
	if s.opts.Asker == nil {
		return
	}
	s.opts.Asker.Bind(&askBinding{s: s, canAsk: s.opts.CanAsk})
	s.askerBound = true
}

// unbindAsker gives the runtime's asker back: later questions are refused. It
// only unbinds an asker this session bound.
func (s *Session) unbindAsker() {
	if s.askerBound {
		s.opts.Asker.Bind(nil)
	}
}

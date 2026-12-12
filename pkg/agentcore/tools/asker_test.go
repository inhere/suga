package tools

import (
	"context"
	"errors"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

type answerAsker string

func (a answerAsker) Ask(context.Context, Question) (string, error) { return string(a), nil }

func TestBindableAsker(t *testing.T) {
	t.Run("unbound cannot ask", func(t *testing.T) {
		_, err := NewBindableAsker().Ask(context.Background(), Question{Tool: "shell_exec"})
		assert.ErrIs(t, err, ErrCannotAsk)
		var nilAsker *BindableAsker
		_, err = nilAsker.Ask(context.Background(), Question{})
		assert.ErrIs(t, err, ErrCannotAsk)
	})
	t.Run("bound forwards and unbinds", func(t *testing.T) {
		asker := NewBindableAsker()
		asker.Bind(answerAsker("y"))
		answer, err := asker.Ask(context.Background(), Question{})
		assert.NoErr(t, err)
		assert.Eq(t, "y", answer)
		asker.Bind(nil)
		_, err = asker.Ask(context.Background(), Question{})
		assert.ErrIs(t, err, ErrCannotAsk)
	})
}

// probeAsker is an Asker that also reports whether it can ask.
type probeAsker struct {
	answerAsker
	can bool
}

func (p probeAsker) CanAsk() bool { return p.can }

func TestAskProbe(t *testing.T) {
	t.Run("nil and unbound cannot ask", func(t *testing.T) {
		var nilAsker *BindableAsker
		assert.False(t, nilAsker.CanAsk())
		assert.False(t, NewBindableAsker().CanAsk())
	})
	t.Run("bound without a probe can ask", func(t *testing.T) {
		asker := NewBindableAsker()
		asker.Bind(answerAsker("y"))
		assert.True(t, asker.CanAsk())
	})
	t.Run("bound probe is asked", func(t *testing.T) {
		asker := NewBindableAsker()
		asker.Bind(probeAsker{can: false})
		assert.False(t, asker.CanAsk())
		asker.Bind(probeAsker{can: true})
		assert.True(t, asker.CanAsk())
	})
	t.Run("unbind goes back to false", func(t *testing.T) {
		asker := NewBindableAsker()
		asker.Bind(answerAsker("y"))
		asker.Bind(nil)
		assert.False(t, asker.CanAsk())
	})
}

func TestErrAskCancelledCharacterization(t *testing.T) {
	assert.True(t, errors.Is(ErrAskCancelled, context.Canceled))
	assert.Eq(t, "确认被取消: context canceled", ErrAskCancelled.Error())
}

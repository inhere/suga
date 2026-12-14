package host

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// askFrontend is a Frontend that records the questions it is asked and answers "y".
type askFrontend struct {
	noticeSink
	mu    sync.Mutex
	asked []tools.Question
}

func newAskFrontend() *askFrontend { return &askFrontend{noticeSink: *newNoticeSink()} }

func (f *askFrontend) Ask(_ context.Context, q tools.Question) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, q)
	return "y", nil
}

func (f *askFrontend) questions() []tools.Question {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]tools.Question(nil), f.asked...)
}

// openAsk opens a session whose asker is bound to the returned BindableAsker.
func openAsk(t *testing.T, fe Frontend, canAsk func() bool) (*Session, *tools.BindableAsker) {
	t.Helper()
	runner, _ := hostRunner(t)
	bound := tools.NewBindableAsker()
	o := chatOpen(runner, fe)
	o.Asker, o.CanAsk = bound, canAsk
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { sess.Close(CloseExit) })
	return sess, bound
}

func TestHostAsker(t *testing.T) {
	t.Run("a bound question reaches the front end with an ID", func(t *testing.T) {
		fe := newAskFrontend()
		_, bound := openAsk(t, fe, func() bool { return true })
		answer, err := bound.Ask(testCtx(t), tools.Question{Tool: "shell_exec", Prompt: "?"})
		assert.NoErr(t, err)
		assert.Eq(t, "y", answer)
		asked := fe.questions()
		assert.Require(t, assert.Len(t, asked, 1))
		assert.Eq(t, "q-1", asked[0].ID)
		assert.Eq(t, "shell_exec", asked[0].Tool)
	})

	t.Run("concurrent questions get different IDs", func(t *testing.T) {
		fe := newAskFrontend()
		_, bound := openAsk(t, fe, func() bool { return true })
		const n = 20
		var wg sync.WaitGroup
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := bound.Ask(testCtx(t), tools.Question{Tool: "shell_exec"})
				assert.NoErr(t, err)
			}()
		}
		wg.Wait()
		ids := map[string]bool{}
		for _, q := range fe.questions() {
			assert.NotEmpty(t, q.ID)
			ids[q.ID] = true
		}
		assert.Eq(t, n, len(ids))
	})

	t.Run("CanAsk is read on every question", func(t *testing.T) {
		fe := newAskFrontend()
		var open atomic.Bool
		open.Store(true)
		_, bound := openAsk(t, fe, open.Load)
		assert.True(t, bound.CanAsk())
		_, err := bound.Ask(testCtx(t), tools.Question{Tool: "t"})
		assert.NoErr(t, err)

		open.Store(false) // the input closed
		assert.False(t, bound.CanAsk())
		_, err = bound.Ask(testCtx(t), tools.Question{Tool: "t"})
		assert.ErrIs(t, err, tools.ErrCannotAsk)
		assert.Len(t, fe.questions(), 1) // the front end was not called again
	})

	t.Run("a nil CanAsk means nobody can answer", func(t *testing.T) {
		fe := newAskFrontend()
		_, bound := openAsk(t, fe, nil)
		assert.False(t, bound.CanAsk())
		_, err := bound.Ask(testCtx(t), tools.Question{Tool: "t"})
		assert.ErrIs(t, err, tools.ErrCannotAsk)
		assert.Len(t, fe.questions(), 0)
	})

	t.Run("a nil Asker binds nothing", func(t *testing.T) {
		runner, _ := hostRunner(t)
		o := chatOpen(runner, newAskFrontend())
		o.CanAsk = func() bool { return true }
		sess, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		defer sess.Close(CloseExit)
		assert.False(t, sess.askerBound)
	})

	t.Run("Close unbinds the asker", func(t *testing.T) {
		fe := newAskFrontend()
		sess, bound := openAsk(t, fe, func() bool { return true })
		assert.True(t, bound.CanAsk())
		sess.Close(CloseExit)
		assert.False(t, bound.CanAsk())
		_, err := bound.Ask(testCtx(t), tools.Question{Tool: "t"})
		assert.ErrIs(t, err, tools.ErrCannotAsk)
		assert.Len(t, fe.questions(), 0)
	})
}

// TestOpenInstallsToolGate: Open hands the PreToolUse gate to SetCallRewriter
// when the hooks carry one, with the session directory, and not otherwise.
func TestOpenInstallsToolGate(t *testing.T) {
	t.Run("a gate is installed and runs for the session directory", func(t *testing.T) {
		runner, _ := hostRunner(t)
		o := chatOpen(runner, newAskFrontend())
		gate := &gateTestClient{tool: "file_write"}
		o.Hooks = gateHooks{callHooks: &callHooks{log: &callLog{}}, gateTestClient: gate}
		var got tools.CallRewriter
		o.SetCallRewriter = func(r tools.CallRewriter) { got = r }
		sess, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		defer sess.Close(CloseExit)
		assert.Require(t, assert.NotNil(t, got))
		_, err = got.Rewrite(testCtx(t), agentcore.ToolCall{Name: "file_write"}, nil)
		assert.NoErr(t, err)
		assert.Require(t, assert.Len(t, gate.events, 1))
		assert.Eq(t, sess.cwd, gate.events[0].CWD)
	})

	t.Run("hooks without a gate install nothing", func(t *testing.T) {
		runner, _ := hostRunner(t)
		o := chatOpen(runner, newAskFrontend())
		o.Hooks = &callHooks{log: &callLog{}}
		called := false
		o.SetCallRewriter = func(tools.CallRewriter) { called = true }
		sess, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		defer sess.Close(CloseExit)
		assert.False(t, called)
	})
}

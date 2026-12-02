package wiring

// Tests of the task send binding (T7b, design D9): the mailbox of a background
// sub-agent is bound to the child's steer inbox once the session exists, the
// state of that turn decides what task send answers, a message reaches the
// next request with the main agent's prefix, and what nobody took is reported
// and counted once.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// steerPrefix is how a delivered message starts (the fallback catalog, which
// these tests run on, is the Chinese one).
const steerPrefix = "[来自主 agent 的消息] "

// sendGuard keeps a missing answer from hanging the whole package run.
const sendGuard = 2 * time.Second

// TestWorkerSend: the state a steer comes back with, where the message ends up,
// and what the result reports.
func TestWorkerSend(t *testing.T) {
	t.Run("a steer outcome becomes one delivery state", func(t *testing.T) {
		cases := []struct {
			name      string
			preStart  bool
			steerErr  error
			state     tasks.DeliverState
			wantErr   error
			delivered int
		}{
			{"before the first request", true, nil, tasks.DeliverQueuedNotStarted, nil, 1},
			{"during the turn", false, nil, tasks.DeliverQueued, nil, 1},
			{"the inbox is full", false, personal.ErrSteerQueueFull, "", tasks.ErrQueueFull, 0},
			{"the turn is finishing", false, personal.ErrSteerClosing, "", tasks.ErrTaskClosing, 0},
			{"the turn is gone", false, personal.ErrSteerNoInbox, "", tasks.ErrTaskClosing, 0},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				mb := tasks.NewMailbox()
				msgs := &parentMessages{}
				msgs.bind(mb, func(personal.Steer) (bool, error) { return c.preStart, c.steerErr })
				state, err := mb.Deliver("ALPHA")
				if c.wantErr == nil {
					assert.NoErr(t, err)
				} else {
					assert.Eq(t, c.wantErr, err)
				}
				assert.Eq(t, c.state, state)
				assert.Eq(t, c.delivered, msgs.delivered)
			})
		}
	})

	t.Run("a message carries the prefix and the parent source", func(t *testing.T) {
		mb := tasks.NewMailbox()
		var got []personal.Steer
		msgs := &parentMessages{}
		msgs.bind(mb, func(msg personal.Steer) (bool, error) {
			got = append(got, msg)
			return false, nil
		})
		_, err := mb.Deliver("ALPHA")
		assert.NoErr(t, err)
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, steerPrefix+"ALPHA", got[0].Text)
		assert.Eq(t, "parent", got[0].Source)
	})

	t.Run("messages nobody took come back in the result of a worker", func(t *testing.T) {
		ch := newWorkerChanges(t.TempDir())
		mb := tasks.NewMailbox()
		msgs := &parentMessages{ch: ch}
		for _, text := range []string{"ALPHA", "BETA"} {
			_, err := mb.Deliver(text)
			assert.NoErr(t, err)
		}
		msgs.bind(mb, func(personal.Steer) (bool, error) { return false, personal.ErrSteerClosing })
		var rep native.AgentReport
		ch.Fill(&rep)
		rep.Returned = append(rep.Returned, msgs.takeRefused()...)
		assert.Require(t, assert.Len(t, rep.Returned, 2))
		assert.Eq(t, steerPrefix+"ALPHA", rep.Returned[0])
		assert.Eq(t, steerPrefix+"BETA", rep.Returned[1])
		assert.Eq(t, 0, rep.SteersDelivered)
		assert.Eq(t, 2, rep.SteersReturned)
		// Taking them again reports nothing a second time.
		assert.Len(t, msgs.takeRefused(), 0)
		// Bind took them out of the mailbox buffer, so the end of the task adds
		// nothing: a refused message is counted once, by the receiver.
		assert.Len(t, mb.Close(), 0)
	})

	t.Run("a read-only sub-agent counts its own messages", func(t *testing.T) {
		mb := tasks.NewMailbox()
		msgs := &parentMessages{}
		_, err := mb.Deliver("ALPHA")
		assert.NoErr(t, err)
		msgs.bind(mb, func(personal.Steer) (bool, error) { return false, personal.ErrSteerQueueFull })
		var rep native.AgentReport
		msgs.report(&rep)
		assert.Eq(t, []string{steerPrefix + "ALPHA"}, rep.Returned)
		assert.Eq(t, 0, rep.SteersDelivered)
		assert.Eq(t, 1, rep.SteersReturned)
	})

	t.Run("a background worker takes a message before and during its turn", func(t *testing.T) {
		workspace := manifestConfig(t)
		t.Setenv("SUGA_HOME", t.TempDir())
		t.Setenv("SUGA_SESSION_ID", "")
		mb := tasks.NewMailbox()
		// ALPHA is sent before the child session exists (buffered by the
		// mailbox); BETA while the worker runs its second request.
		state, err := mb.Deliver("ALPHA")
		assert.NoErr(t, err)
		assert.Eq(t, tasks.DeliverQueuedNotStarted, state)
		var (
			mu      sync.Mutex
			beta    tasks.DeliverState
			betaErr error
		)
		srv, bodies := sendServer(t, []string{
			childToolCall("c1", "file_list", map[string]any{"path": "."}),
			childToolCall("c2", "file_list", map[string]any{"path": "."}),
		}, map[int]func(){
			2: func() {
				st, err := mb.Deliver("BETA")
				mu.Lock()
				beta, betaErr = st, err
				mu.Unlock()
			},
		})
		setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
		s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 6},
			worker: &workerHost{origin: tools.NewExternalOrigin()}}
		rep, err := s.RunAgent(context.Background(), native.AgentRequest{Type: native.AgentWorker, Background: true,
			Mailbox: mb, Description: "d", Prompt: "do it"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "final", rep.Stop)

		t.Run("the message sent during the turn is queued", func(t *testing.T) {
			mu.Lock()
			defer mu.Unlock()
			assert.NoErr(t, betaErr)
			assert.Eq(t, tasks.DeliverQueued, beta)
		})
		t.Run("each message rides in a request, with the prefix", func(t *testing.T) {
			assert.Require(t, assert.True(t, len(*bodies) >= 3, "requests: %d", len(*bodies)))
			first := (*bodies)[0]
			assert.StrContains(t, first, steerPrefix+"ALPHA")
			assert.NotContains(t, first, "BETA")
			last := (*bodies)[len(*bodies)-1]
			assert.StrContains(t, last, steerPrefix+"BETA")
		})
		t.Run("counted as delivered, once", func(t *testing.T) {
			assert.Eq(t, 2, rep.SteersDelivered)
			assert.Eq(t, 0, rep.SteersReturned)
			assert.Len(t, rep.Returned, 0)
		})
		t.Run("after the run the finished task takes nothing", func(t *testing.T) {
			_, err := mb.Deliver("GAMMA")
			assert.Eq(t, tasks.ErrTaskClosing, err)
		})
	})

	t.Run("a returned message is counted once, not twice", func(t *testing.T) {
		workspace := manifestConfig(t)
		t.Setenv("SUGA_HOME", t.TempDir())
		t.Setenv("SUGA_SESSION_ID", "")
		mb := tasks.NewMailbox()
		// The message arrives while the worker's only request is on the wire: the
		// inbox takes it (so task send answers queued), but no later request
		// carries it, so the run hands it back.
		var (
			mu     sync.Mutex
			queued tasks.DeliverState
			err    error
		)
		srv, bodies := sendServer(t, nil, map[int]func(){
			1: func() {
				st, derr := mb.Deliver("ALPHA")
				mu.Lock()
				queued, err = st, derr
				mu.Unlock()
			},
		})
		setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
		s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 6},
			worker: &workerHost{origin: tools.NewExternalOrigin()}}
		rep, runErr := s.RunAgent(context.Background(), native.AgentRequest{Type: native.AgentWorker, Background: true,
			Mailbox: mb, Description: "d", Prompt: "do it"})
		assert.Require(t, assert.NoErr(t, runErr))
		assert.Eq(t, "final", rep.Stop)
		assert.Require(t, assert.Len(t, *bodies, 1))
		mu.Lock()
		assert.NoErr(t, err)
		assert.Eq(t, tasks.DeliverQueued, queued)
		mu.Unlock()
		// The run hands the message back once (personal.ChildResult.Returned); the
		// task's own Close adds nothing (its buffer is empty), so the count is 1.
		// The inbox took it but no request carried it: not delivered (D8).
		assert.Eq(t, 0, rep.SteersDelivered)
		assert.Eq(t, []string{steerPrefix + "ALPHA"}, rep.Returned)
		assert.Eq(t, 1, rep.SteersReturned)
		assert.Len(t, mb.Close(), 0)
	})
}

// TestReadOnlySend: task send reaches a read-only background sub-agent as well
// (design ③): the message reaches its request and the result counts it.
func TestReadOnlySend(t *testing.T) {
	workspace := manifestConfig(t)
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	mb := tasks.NewMailbox()
	state, err := mb.Deliver("ALPHA")
	assert.NoErr(t, err)
	assert.Eq(t, tasks.DeliverQueuedNotStarted, state)
	srv, bodies := sendServer(t, nil, nil)
	setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
	s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 4}}
	rep, err := s.RunAgent(context.Background(), native.AgentRequest{Type: native.AgentExplore, Background: true,
		Mailbox: mb, Description: "d", Prompt: "look"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "final", rep.Stop)
	assert.Require(t, assert.Len(t, *bodies, 1))
	assert.StrContains(t, (*bodies)[0], steerPrefix+"ALPHA")
	assert.Eq(t, 1, rep.SteersDelivered)
	assert.Eq(t, 0, rep.SteersReturned)
	assert.Len(t, rep.Returned, 0)
	// The run took its inbox with it: a later message is refused, not lost.
	_, err = mb.Deliver("BETA")
	assert.Eq(t, tasks.ErrTaskClosing, err)
}

// TestReadOnlySendReturned: a message the read-only sub-agent's inbox took while
// its only request was on the wire comes back, and counts as returned, not as
// delivered (D8).
func TestReadOnlySendReturned(t *testing.T) {
	workspace := manifestConfig(t)
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	mb := tasks.NewMailbox()
	var (
		mu     sync.Mutex
		queued tasks.DeliverState
		derr   error
	)
	srv, bodies := sendServer(t, nil, map[int]func(){
		1: func() {
			st, err := mb.Deliver("ALPHA")
			mu.Lock()
			queued, derr = st, err
			mu.Unlock()
		},
	})
	setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
	s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 4}}
	rep, err := s.RunAgent(context.Background(), native.AgentRequest{Type: native.AgentExplore, Background: true,
		Mailbox: mb, Description: "d", Prompt: "look"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Len(t, *bodies, 1))
	mu.Lock()
	assert.NoErr(t, derr)
	assert.Eq(t, tasks.DeliverQueued, queued)
	mu.Unlock()
	assert.Eq(t, 0, rep.SteersDelivered)
	assert.Eq(t, 1, rep.SteersReturned)
	assert.Eq(t, []string{steerPrefix + "ALPHA"}, rep.Returned)
}

// TestWorkerKillVoids: killing a task closes its mailbox (the manager does it
// in finish), so later messages are refused and a request still waiting is
// answered as ended instead of staying open for ever.
func TestWorkerKillVoids(t *testing.T) {
	t.Run("close refuses later messages and ends the open request", func(t *testing.T) {
		mb := tasks.NewMailbox()
		steered := 0
		msgs := &parentMessages{}
		msgs.bind(mb, func(personal.Steer) (bool, error) {
			steered++
			return false, nil
		})
		state, err := mb.Deliver("ALPHA")
		assert.NoErr(t, err)
		assert.Eq(t, tasks.DeliverQueued, state)
		_, answer := mb.Request(tasks.ApprovalRequest{Tool: "file_write"})
		// What a kill does: the manager closes the mailbox of the ended task.
		assert.Len(t, mb.Close(), 0)
		select {
		case a := <-answer:
			assert.Eq(t, tasks.AnswerEnded, a.Outcome)
		case <-time.After(sendGuard):
			t.Fatal("the request of a killed task was not answered")
		}
		_, err = mb.Deliver("BETA")
		assert.Eq(t, tasks.ErrTaskClosing, err)
		assert.Eq(t, 1, steered)
		taken, _, _, err := mb.Take("r1")
		assert.Err(t, err)
		assert.Eq(t, "", taken.Tool)
	})

	t.Run("close hands back what never reached a receiver", func(t *testing.T) {
		mb := tasks.NewMailbox()
		for _, text := range []string{"ALPHA", "BETA"} {
			_, err := mb.Deliver(text)
			assert.NoErr(t, err)
		}
		assert.Eq(t, []string{"ALPHA", "BETA"}, mb.Close())
		msgs := &parentMessages{}
		msgs.bind(mb, func(personal.Steer) (bool, error) {
			t.Fatal("a closed mailbox must not steer anybody")
			return false, nil
		})
		assert.Eq(t, 0, msgs.delivered)
	})
}

// sendServer answers the model requests of a sub-agent like scriptedChildServer
// and runs during[n] while request n is handled, so a test can send a message to
// the running sub-agent between two of its requests.
func sendServer(t *testing.T, calls []string, during map[int]func()) (*httptest.Server, *[]string) {
	t.Helper()
	var (
		mu     sync.Mutex
		bodies []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		n := len(bodies) + 1
		bodies = append(bodies, string(raw))
		mu.Unlock()
		if fn := during[n]; fn != nil {
			fn()
		}
		w.Header().Set("Content-Type", "application/json")
		if n <= len(calls) {
			_, _ = w.Write([]byte(calls[n-1]))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"child done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

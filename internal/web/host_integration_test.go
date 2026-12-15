package web

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// The host-integration tests drive the real session table (real host.Open, runner,
// registry and hook calls around a scripted model) and give it input through the
// HTTP handlers. The hosts themselves are not driven over HTTP.

func toolCall(callID, name string) modelStep {
	return func(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
		return &api.GenerateResult{ToolCalls: []api.ToolCall{{CallID: callID, Name: name, Arguments: map[string]any{}}},
			FinishReason: api.FinishToolCalls}, nil
	}
}

// settle waits a moment and asserts the model was asked exactly n times: nothing
// ran twice and nothing extra started.
func (c *chatRig) settle(n int) {
	c.t.Helper()
	time.Sleep(60 * time.Millisecond)
	assert.Eq(c.t, n, c.modelCalls())
}

func TestHostIntegrationSessionHooks(t *testing.T) {
	c := newChatRig(t)
	id := c.create("hello")
	h := c.waitIdle(id, 1)
	hooks := c.hooksOf(0)
	assert.Eq(t, 1, hooks.count("SessionStart"))
	assert.Eq(t, 1, hooks.count("UserPromptSubmit"))
	assert.Eq(t, 0, hooks.count("SessionEnd"))
	c.releaseNow(h)
	c.waitFinished(h)
	assert.Eq(t, 1, hooks.count("SessionEnd"))
	assert.Eq(t, 1, hooks.count("SessionStart"))
}

func TestHostIntegrationPreToolUse(t *testing.T) {
	c := newChatRig(t)
	c.probe = &probeTool{}
	c.denyTool.Store(true)
	c.script(toolCall("c1", "probe_tool"), say("done"))
	id := c.create("write it")
	c.waitIdle(id, 2)
	// The hook refused the call: the tool did not run and the model read why.
	assert.Eq(t, int32(0), c.probe.runs.Load())
	assert.Contains(t, c.request(1), "NOT-ALLOWED")

	c.denyTool.Store(false)
	c.script(toolCall("c2", "probe_tool"), say("done again"))
	assert.Eq(t, 200, c.messageWhenOpen(id, "again").status)
	c.waitIdle(id, 4)
	assert.Eq(t, int32(1), c.probe.runs.Load())
}

// A follow-up queued during a turn cuts the Stop wait of that turn short: the
// reply the Stop hook already had is neither lost nor run as a turn of its own.
func TestHostIntegrationFollowUpWithStopHook(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	c.script(held(entered, release, say("r1")), say("r2"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(entered)
	c.stops(0, c.openWait("late stop reply"))
	resp := c.message(id, "queued text", host.ModeFollowUp)
	assert.Eq(t, 200, resp.status, string(resp.body))
	assert.Eq(t, "queued", decodeJSON[sendResponse](t, resp.body).Disposition)
	close(release)
	c.waitIdle(id, 2)
	c.waitEvents(events, "two turn ends", func(evs []streamEvent) bool { return countTurns(evs, "turn_end", "") == 2 })
	assert.Eq(t, 1, countTurns(events(), "turn_input", "queued text"))
	assert.Eq(t, 1, strings.Count(c.request(1), "late stop reply"), "the Stop reply joins the follow-up turn once")
	c.settle(2)
}

// The window between two turns refuses input with input_busy (the text stays in
// the page), and the same text sent after the window runs exactly once.
func TestHostIntegrationWrapWindow(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	c.script(held(entered, release, say("r1")), say("r2"), say("r3"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(entered)
	hooks := c.hooksOf(0)
	// Turn one's UserPromptSubmit has passed: the next one blocks.
	unblock := hooks.blockNext("UserPromptSubmit")
	t.Cleanup(unblock)
	assert.Eq(t, 200, c.message(id, "queued text", host.ModeFollowUp).status)
	close(release)
	hooks.waitEntered(t, "UserPromptSubmit")

	for _, mode := range []host.InputMode{host.ModeSteer, host.ModeFollowUp} {
		resp := c.message(id, "typed in the window", mode)
		assert.Eq(t, 409, resp.status, string(resp.body))
		assert.Eq(t, "input_busy", resp.code)
	}
	unblock()
	c.waitIdle(id, 2)
	assert.Eq(t, 200, c.messageWhenOpen(id, "typed in the window").status)
	c.waitIdle(id, 3)
	evs := events()
	assert.Eq(t, 1, countTurns(evs, "turn_input", "queued text"))
	assert.Eq(t, 1, countTurns(evs, "turn_input", "typed in the window"))
	c.settle(3)
}

// While the Stop hook has not answered, a send starts the next turn and cuts the
// wait; the reply the hook had joins that turn.
func TestHostIntegrationStopWait(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	c.script(held(entered, release, say("r1")), say("r2"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(entered)
	c.stops(0, c.openWait("late hook reply"))
	close(release)
	c.waitFor("the Stop wait", func() bool {
		st, ok := c.s.hosts.lookup(id).fe.StateSnapshot()
		return ok && st.Phase == string(host.PhaseStopWait)
	})
	resp := c.messageWhenOpen(id, "second")
	assert.Eq(t, 200, resp.status, string(resp.body))
	assert.Eq(t, "started", decodeJSON[sendResponse](t, resp.body).Disposition)
	c.waitIdle(id, 2)
	assert.Contains(t, phasesOf(events()), "stop_wait")
	assert.Eq(t, 1, countTurns(events(), "turn_input", "second"))
	assert.Eq(t, 1, strings.Count(c.request(1), "late hook reply"))
	c.settle(2)
}

// With hooks.stop_background the Stop hook runs as a background task: while it
// has not answered the State stays out of stop_wait, and the next send starts at
// once. Without it the State waits for the hook (the control case).
func TestHostIntegrationStopBackground(t *testing.T) {
	phases := func(t *testing.T, background bool) []string {
		c := newChatRig(t)
		c.stopBG.Store(background)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")), say("r2"))
		id := c.create("first")
		events := collectEvents(c.hostsRig, id)
		c.await(entered)
		wait := c.openWait("")
		c.stops(0, wait)
		close(release)
		c.waitFor("the Stop hook", func() bool { return c.hooksOf(0).count("Stop") == 1 })
		c.waitEvents(events, "turn end", func(evs []streamEvent) bool { return countTurns(evs, "turn_end", "") == 1 })
		if !background {
			c.waitFor("the Stop wait", func() bool {
				st, ok := c.s.hosts.lookup(id).fe.StateSnapshot()
				return ok && st.Phase == string(host.PhaseStopWait)
			})
		} else {
			c.waitFor("idle", func() bool {
				st, ok := c.s.hosts.lookup(id).fe.StateSnapshot()
				return ok && st.Phase == string(host.PhaseIdle)
			})
		}
		// The hook is still open here. Let it end before the next turn so killing
		// it does not wait for a task that never answers.
		seen := phasesOf(events())
		wait.once.Do(func() { close(wait.done) })
		assert.Eq(t, 200, c.messageWhenOpen(id, "second").status)
		c.waitIdle(id, 2)
		return seen
	}
	t.Run("background keeps the state out of stop_wait", func(t *testing.T) {
		assert.NotContains(t, phases(t, true), "stop_wait")
	})
	t.Run("without it the state waits", func(t *testing.T) {
		assert.Contains(t, phases(t, false), "stop_wait")
	})
}

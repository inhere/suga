package web

import (
	"context"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// A steer the running turn does not take comes back as "returned": it runs once
// as the next turn and is never put back into the page (no steer_returned notice).
func TestHostIntegrationSteerReturned(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	c.script(held(entered, release, say("r1")), say("r2"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(entered)
	for i := 0; i < 8; i++ {
		got := decodeJSON[sendResponse](t, c.message(id, "s", host.ModeSteer).body)
		assert.Eq(t, "steered", got.Disposition)
	}
	got := decodeJSON[sendResponse](t, c.message(id, "overflow", host.ModeSteer).body)
	assert.Eq(t, "returned", got.Disposition)
	assert.True(t, got.NoRefill)
	close(release)
	c.waitIdle(id, 2)
	evs := events()
	n := 0
	for _, tr := range turnEventsOf(evs) {
		if tr.Kind == "turn_input" && strings.Contains(tr.Text, "overflow") {
			n++
		}
	}
	assert.Eq(t, 1, n, "the returned steer runs exactly once")
	assert.False(t, hasEvent(evs, "notice", "steer_returned"), "a returned steer is not refilled")
	c.settle(2)
}

// POST /stop cancels the turn; the steer it never took is handed back to the page.
func TestHostIntegrationStop(t *testing.T) {
	c := newChatRig(t)
	entered := make(chan struct{}, 1)
	c.script(held(entered, nil, say("never")))
	id := c.create("go")
	events := collectEvents(c.hostsRig, id)
	c.await(entered)
	got := decodeJSON[sendResponse](t, c.message(id, "not taken steer", host.ModeSteer).body)
	assert.Eq(t, "steered", got.Disposition)
	resp := c.post("/api/sessions/"+id+"/stop", nil)
	assert.Eq(t, 200, resp.status, string(resp.body))
	assert.Eq(t, map[string]bool{"stopped": true}, decodeJSON[map[string]bool](t, resp.body))
	c.waitEvents(events, "cancelled turn end", func(evs []streamEvent) bool {
		for _, tr := range turnEventsOf(evs) {
			if tr.Kind == "turn_end" && tr.Status == "cancelled" {
				return true
			}
		}
		return false
	})
	c.waitEvents(events, "returned steer", func(evs []streamEvent) bool { return hasEvent(evs, "notice", "not taken steer") })
	assert.True(t, hasEvent(events(), "notice", "steer_returned"))
	c.waitIdle(id, 1)
	resp = c.post("/api/sessions/"+id+"/stop", nil)
	assert.Eq(t, map[string]bool{"stopped": false}, decodeJSON[map[string]bool](t, resp.body))
}

// One turn puts exactly one turn_end into the stream.
func TestHostIntegrationOneTurnEnd(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	c.script(held(entered, release, say("r1")), say("r2"), say("r3"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(entered)
	close(release)
	c.waitIdle(id, 1)
	assert.Eq(t, 200, c.messageWhenOpen(id, "second").status)
	c.waitIdle(id, 2)
	assert.Eq(t, 200, c.messageWhenOpen(id, "third").status)
	c.waitIdle(id, 3)
	evs := events()
	assert.Eq(t, 3, countTurns(evs, "turn_end", ""))
	assert.Eq(t, 3, countTurns(evs, "turn_input", ""))
}

// `suga send --steer` (the session socket) inserts into the running turn.
func TestHostIntegrationSendSteer(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	c.script(held(entered, release, say("r1")), say("r2"))
	id := c.create("first")
	c.await(entered)
	scan, err := personalprocess.ScanDir(c.root)
	assert.Require(t, assert.NoErr(t, err))
	rec, err := personalprocess.ResolveScan(scan, id)
	assert.Require(t, assert.NoErr(t, err))
	resp, err := personalprocess.Send(rec, personalprocess.Request{Text: "steer from the socket", From: "cli", Mode: "steer"})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, resp.OK, resp.Error)
	assert.True(t, resp.Steered, "the running turn takes the message (SetSteerable)")
	assert.False(t, resp.Queued)
	close(release)
	c.waitIdle(id, 1)
}

// An answer whose Reply is empty is a valid option (rule_persist).
func TestHostIntegrationRulePersistEmptyReply(t *testing.T) {
	c := newChatRig(t)
	got := make(chan string, 1)
	c.script(func(ctx context.Context, _ *api.GenerateRequest) (*api.GenerateResult, error) {
		reply, err := c.asker.Ask(ctx, tools.Question{Kind: tools.QuestionRulePersist, Tool: "shell_exec", Prompt: "where?",
			Options: []tools.Option{{Reply: "", Label: "rule.project", Category: tools.OptionChoice, Default: true},
				{Reply: "u", Label: "rule.user", Category: tools.OptionChoice}}})
		if err != nil {
			return nil, err
		}
		got <- reply
		return &api.GenerateResult{Content: "done", FinishReason: api.FinishFinal}, nil
	})
	id := c.create("go")
	var q pendingDTO
	c.waitFor("the question", func() bool {
		h := c.s.hosts.lookup(id)
		if h == nil || len(h.fe.Pending()) == 0 {
			return false
		}
		q = h.fe.Pending()[0]
		return true
	})
	assert.Eq(t, "rule_persist", q.Kind)
	resp := c.post("/api/sessions/"+id+"/pending/"+q.QID, `{"reply":""}`)
	assert.Eq(t, 200, resp.status, string(resp.body))
	assert.Eq(t, "", <-got)
	c.waitIdle(id, 1)
}

// register_failed reaches the stream and the log. A resumed session is the case
// with a stream: the page subscribes first, the send then triggers the open. A
// new session has no id yet, so only the log has it.
func TestHostIntegrationRegisterFailed(t *testing.T) {
	t.Run("resume shows in the stream and the log", func(t *testing.T) {
		c := newChatRig(t)
		id := c.create("first")
		h := c.waitIdle(id, 1)
		c.releaseNow(h)
		c.waitFinished(h)
		c.badRegistry.Store(true)
		events := collectEvents(c.hostsRig, id)
		assert.Eq(t, 200, c.message(id, "again", host.ModeFollowUp).status)
		c.waitEvents(events, "register_failed", func(evs []streamEvent) bool { return hasEvent(evs, "notice", "register_failed") })
		assert.True(t, hasEvent(events(), "notice", `"failure":true`))
		assert.Contains(t, c.logs.String(), "register_failed")
		c.waitIdle(id, 2)
	})
	t.Run("new session shows in the log", func(t *testing.T) {
		c := newChatRig(t)
		c.badRegistry.Store(true)
		id := c.create("first")
		c.waitIdle(id, 1)
		assert.Contains(t, c.logs.String(), "register_failed")
	})
}

package web

import (
	"context"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// TestAPIChatCreate covers POST /api/sessions through the real handler.
func TestAPIChatCreate(t *testing.T) {
	c := newChatRig(t)
	dir := t.TempDir()
	file := dir + "/a-file"
	c.write(file)
	body := func(over map[string]any) map[string]any {
		m := map[string]any{"cwd": dir, "text": "hello"}
		for k, v := range over {
			m[k] = v
		}
		return m
	}
	bad := func(t *testing.T, resp apiResp, status int, code string) {
		t.Helper()
		assert.Eq(t, status, resp.status, string(resp.body))
		assert.Eq(t, code, resp.code)
		assert.NotEmpty(t, resp.message)
	}
	t.Run("rejects a malformed request", func(t *testing.T) {
		bad(t, c.post("/api/sessions", "{not json"), 400, "bad_request")
		bad(t, c.post("/api/sessions", ""), 400, "bad_request")
		bad(t, c.post("/api/sessions", `{"cwd":"x","text":"a","extra":1}`), 400, "bad_request")
		bad(t, c.post("/api/sessions", `{"cwd":"x","text":"a"} {}`), 400, "bad_request")
	})
	t.Run("rejects empty and oversized text", func(t *testing.T) {
		bad(t, c.post("/api/sessions", body(map[string]any{"text": ""})), 400, "bad_request")
		bad(t, c.post("/api/sessions", body(map[string]any{"text": " \n\t"})), 400, "bad_request")
		bad(t, c.post("/api/sessions", body(map[string]any{"text": strings.Repeat("a", maxMessageBytes+1)})), 400, "bad_request")
	})
	t.Run("checks the directory", func(t *testing.T) {
		bad(t, c.post("/api/sessions", body(map[string]any{"cwd": ""})), 400, "bad_request")
		bad(t, c.post("/api/sessions", body(map[string]any{"cwd": "relative/dir"})), 400, "bad_request")
		bad(t, c.post("/api/sessions", body(map[string]any{"cwd": dir + "/missing"})), 409, "cwd_missing")
		bad(t, c.post("/api/sessions", body(map[string]any{"cwd": file})), 400, "bad_request")
	})
	t.Run("checks model and approval against the info lists", func(t *testing.T) {
		bad(t, c.post("/api/sessions", body(map[string]any{"model": "nope"})), 400, "bad_request")
		bad(t, c.post("/api/sessions", body(map[string]any{"approval": "nope"})), 400, "bad_request")
	})
	t.Run("no session was opened by the refusals", func(t *testing.T) {
		assert.Eq(t, int32(0), c.calls.Load())
		assert.Eq(t, 0, c.slots())
	})
	t.Run("opens a session with the chosen model and approval", func(t *testing.T) {
		resp := c.post("/api/sessions", body(map[string]any{"model": "m2", "approval": "auto"}))
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[sendResponse](t, resp.body)
		assert.NotEmpty(t, got.ID)
		assert.Eq(t, "started", got.Disposition)
		c.hostsRig.mu.Lock()
		defer c.hostsRig.mu.Unlock()
		assert.Eq(t, []OpenRequest{{Cwd: dir, Model: "m2", Approval: "auto"}}, c.hostsRig.reqs)
	})
}

func (c *chatRig) write(path string) {
	c.t.Helper()
	assert.Require(c.t, assert.NoErr(c.t, writeFile(path)))
}

// TestAPIChatMessages covers POST /api/sessions/{id}/messages.
func TestAPIChatMessages(t *testing.T) {
	c := newChatRig(t)
	entered, release := make(chan struct{}, 4), make(chan struct{})
	c.script(held(entered, release, say("r1")))
	id := c.create("first")
	<-entered

	t.Run("validates the request", func(t *testing.T) {
		p := "/api/sessions/" + id + "/messages"
		for name, body := range map[string]any{
			"unknown mode": map[string]any{"text": "x", "mode": "later"},
			"no mode":      map[string]any{"text": "x"},
			"empty text":   map[string]any{"text": "", "mode": "steer"},
			"big text":     map[string]any{"text": strings.Repeat("a", maxMessageBytes+1), "mode": "follow_up"},
			"extra field":  `{"text":"x","mode":"steer","id":"1"}`,
		} {
			resp := c.post(p, body)
			assert.Eq(t, 400, resp.status, name+": "+string(resp.body))
			assert.Eq(t, "bad_request", resp.code, name)
		}
		resp := c.message("no-such-session", "x", host.ModeSteer)
		assert.Eq(t, 404, resp.status)
		assert.Eq(t, "not_found", resp.code)
	})

	t.Run("a follow-up during the turn is queued", func(t *testing.T) {
		resp := c.message(id, "later", host.ModeFollowUp)
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[sendResponse](t, resp.body)
		assert.Eq(t, "queued", got.Disposition)
		assert.Eq(t, "", got.ID)
	})

	t.Run("a steer is taken, and the full inbox gives it back without a refill", func(t *testing.T) {
		for i := 0; i < 8; i++ {
			got := decodeJSON[sendResponse](t, c.message(id, "s", host.ModeSteer).body)
			assert.Eq(t, "steered", got.Disposition)
			assert.NotEmpty(t, got.MessageID)
		}
		resp := c.message(id, "overflow", host.ModeSteer)
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[sendResponse](t, resp.body)
		assert.Eq(t, "returned", got.Disposition)
		assert.True(t, got.QueueFull)
		assert.True(t, got.NoRefill)
	})

	t.Run("the queue holds twenty and then answers queue_full", func(t *testing.T) {
		// One follow-up is queued already; the steers handed back count as lines.
		var last apiResp
		for i := 0; i < 25; i++ {
			last = c.message(id, "more", host.ModeFollowUp)
			if last.status != 200 {
				break
			}
		}
		assert.Eq(t, 429, last.status, string(last.body))
		assert.Eq(t, "queue_full", last.code)
	})
	close(release)
}

// TestAPIChatMessagesResumeAndDeliver: a session nobody hosts is opened by a
// message; one another process hosts is not opened here.
func TestAPIChatMessagesResumeAndDeliver(t *testing.T) {
	t.Run("a session with no host is resumed", func(t *testing.T) {
		c := newChatRig(t)
		id := c.create("first")
		h := c.waitIdle(id, 1)
		c.releaseNow(h)
		c.waitFinished(h)
		resp := c.message(id, "again", host.ModeFollowUp)
		assert.Eq(t, 200, resp.status, string(resp.body))
		assert.Eq(t, "started", decodeJSON[sendResponse](t, resp.body).Disposition)
		c.waitIdle(id, 2)
		assert.Eq(t, int32(2), c.calls.Load())
	})
	t.Run("a session a terminal chat hosts goes to the delivery path", func(t *testing.T) {
		c := newChatRig(t)
		chat, err := c.openChat("", false)
		assert.Require(t, assert.NoErr(t, err))
		resp := c.message(chat.sess.ID(), "hello", host.ModeFollowUp)
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[deliverResponse](t, resp.body)
		assert.NotEmpty(t, got.MessageID)
		// The web side only delivered over the socket; it never opened the session.
		assert.Eq(t, int32(0), c.calls.Load())
		assert.Nil(t, c.s.hosts.Hosted(chat.sess.ID()))
		c.waitFor("the chat to receive the delivered message", func() bool { return c.modelCalls() >= 1 })
	})
}

// TestAPIChatPendingStopTakeover covers the remaining endpoints' refusals.
func TestAPIChatPendingStopTakeover(t *testing.T) {
	c := newChatRig(t)
	asked := make(chan string, 1)
	c.script(func(ctx context.Context, _ *api.GenerateRequest) (*api.GenerateResult, error) {
		reply, err := c.asker.Ask(ctx, tools.Question{Kind: tools.QuestionToolApproval, Tool: "probe_tool", Prompt: "run?",
			Options: []tools.Option{{Reply: "y", Label: "yes"}, {Reply: "", Label: "no", Default: true}}})
		if err != nil {
			return nil, err
		}
		asked <- reply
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
	p := "/api/sessions/" + id + "/pending/" + q.QID

	t.Run("pending", func(t *testing.T) {
		resp := c.post(p, `{}`)
		assert.Eq(t, 400, resp.status)
		assert.Eq(t, "bad_request", resp.code)
		resp = c.post(p, `{"reply":"maybe"}`)
		assert.Eq(t, 400, resp.status)
		assert.Eq(t, "invalid_reply", resp.code)
		resp = c.post("/api/sessions/"+id+"/pending/q-none", `{"reply":"y"}`)
		assert.Eq(t, 404, resp.status)
		assert.Eq(t, "not_found", resp.code)
		resp = c.post("/api/sessions/nope/pending/"+q.QID, `{"reply":"y"}`)
		assert.Eq(t, 404, resp.status)
		assert.Eq(t, 200, c.post(p, `{"reply":"y"}`).status)
		resp = c.post(p, `{"reply":"y"}`)
		assert.Eq(t, 409, resp.status)
		assert.Eq(t, "answered", resp.code)
		assert.Eq(t, "y", <-asked)
	})

	t.Run("stop with no running turn", func(t *testing.T) {
		c.waitIdle(id, 1)
		resp := c.post("/api/sessions/"+id+"/stop", nil)
		assert.Eq(t, 200, resp.status, string(resp.body))
		assert.Eq(t, map[string]bool{"stopped": false}, decodeJSON[map[string]bool](t, resp.body))
	})

	t.Run("stop and answers refuse a session this process does not host", func(t *testing.T) {
		chat, err := c.openChat("", false)
		assert.Require(t, assert.NoErr(t, err))
		other := chat.sess.ID()
		resp := c.post("/api/sessions/"+other+"/stop", nil)
		assert.Eq(t, 409, resp.status)
		assert.Eq(t, "not_web_self", resp.code)
		resp = c.post("/api/sessions/"+other+"/pending/q-1", `{"reply":"y"}`)
		assert.Eq(t, 409, resp.status)
		assert.Eq(t, "not_web_self", resp.code)
		resp = c.post("/api/sessions/nope/stop", nil)
		assert.Eq(t, 404, resp.status)
	})

	t.Run("takeover refuses what this process hosts and what is unknown", func(t *testing.T) {
		resp := c.post("/api/sessions/"+id+"/takeover", nil)
		assert.Eq(t, 409, resp.status)
		assert.Eq(t, "not_takeover_target", resp.code)
		assert.Eq(t, 404, c.post("/api/sessions/nope/takeover", nil).status)
	})
}

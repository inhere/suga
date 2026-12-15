package web

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/testutil"
)

// fakeHost is a session socket stand-in for another host process: it writes a
// trusted process record and answers every deliver request through answer, so
// one test can cover each reply the web delivery path maps.
type fakeHost struct {
	t    *testing.T
	id   string
	reqs chan process.Request
}

func startFakeHost(t *testing.T, root, id, kind string, slot int, answer func(process.Request) process.Response) *fakeHost {
	t.Helper()
	assert.Require(t, assert.NoErr(t, os.MkdirAll(root, 0o700)))
	pid := os.Getpid()
	socket := filepath.Join(root, fmt.Sprintf("%d.%d.sock", pid, slot))
	recordPath := filepath.Join(root, fmt.Sprintf("%d.%d.json", pid, slot))
	_ = os.Remove(socket)
	ln, err := net.Listen("unix", socket)
	assert.Require(t, assert.NoErr(t, err))
	rec := process.Record{
		PID: pid, SessionID: id, Name: "fake-" + id, CWD: filepath.Dir(root), Kind: kind,
		Slot: slot, Socket: socket, StartedAt: time.Now().UTC(), Host: "test", State: "idle",
	}
	data, err := json.Marshal(rec)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.WriteFile(recordPath, data, 0o600)))
	h := &fakeHost{t: t, id: id, reqs: make(chan process.Request, 32)}
	go h.serve(ln, answer)
	t.Cleanup(func() {
		_ = ln.Close()
		_ = os.Remove(recordPath)
		_ = os.Remove(socket)
	})
	return h
}

func (h *fakeHost) serve(ln net.Listener, answer func(process.Request) process.Response) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			var req process.Request
			if err := json.NewDecoder(conn).Decode(&req); err != nil {
				_ = json.NewEncoder(conn).Encode(process.Response{Error: "invalid_request"})
				return
			}
			h.reqs <- req
			_ = json.NewEncoder(conn).Encode(answer(req))
		}()
	}
}

func (h *fakeHost) nextRequest() process.Request {
	h.t.Helper()
	select {
	case req := <-h.reqs:
		return req
	case <-time.After(hangLimit):
		h.t.Fatal("the fake host received no delivery request")
		return process.Request{}
	}
}

func (h *fakeHost) noRequest() {
	h.t.Helper()
	select {
	case req := <-h.reqs:
		h.t.Fatalf("the fake host received an unexpected request: %+v", req)
	default:
	}
}

// seedSession stores a session header so the message and takeover endpoints pass
// their session check.
func seedSession(t *testing.T, c *chatRig, id string) {
	t.Helper()
	err := c.repo.CreateSession(context.Background(), store.Session{ID: id, Title: "Seed " + id, Cwd: t.TempDir()})
	assert.Require(t, assert.NoErr(t, err))
}

// answerOK acknowledges a delivery as queued for follow-up and steered for steer.
func answerOK(req process.Request) process.Response {
	if req.Mode == process.ModeSteer {
		return process.Response{OK: true, Steered: true}
	}
	return process.Response{OK: true, Queued: true}
}

func isMessageID(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// TestDeliver covers POST /api/sessions/{id}/messages for a session hosted by
// another process: the socket request, the response and every error mapping.
func TestDeliver(t *testing.T) {
	t.Run("a follow-up is delivered with from web and a generated id", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-0001"
		seedSession(t, c, id)
		fake := startFakeHost(t, c.root, id, "chat", 3, answerOK)

		resp := c.message(id, "hello there", host.ModeFollowUp)
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[deliverResponse](t, resp.body)
		assert.True(t, got.Queued)
		assert.False(t, got.Steered)
		assert.True(t, isMessageID(got.MessageID), got.MessageID)

		req := fake.nextRequest()
		assert.Eq(t, "deliver", req.Type)
		assert.Eq(t, id, req.SessionID)
		assert.Eq(t, "hello there", req.Text)
		assert.Eq(t, "web", req.From)
		assert.Eq(t, process.ModeFollowUp, req.Mode)
		assert.Eq(t, got.MessageID, req.ID)
		assert.Eq(t, int32(0), c.calls.Load())
	})

	t.Run("a steer is delivered as steered with a fresh id", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-0002"
		seedSession(t, c, id)
		fake := startFakeHost(t, c.root, id, "web", 3, answerOK)

		first := c.message(id, "one", host.ModeSteer)
		second := c.message(id, "two", host.ModeSteer)
		assert.Eq(t, 200, first.status, string(first.body))
		assert.Eq(t, 200, second.status, string(second.body))
		g1 := decodeJSON[deliverResponse](t, first.body)
		g2 := decodeJSON[deliverResponse](t, second.body)
		assert.False(t, g1.Queued)
		assert.True(t, g1.Steered)
		assert.True(t, isMessageID(g1.MessageID), g1.MessageID)
		assert.True(t, isMessageID(g2.MessageID), g2.MessageID)
		assert.NotEq(t, g1.MessageID, g2.MessageID)

		req1, req2 := fake.nextRequest(), fake.nextRequest()
		assert.Eq(t, process.ModeSteer, req1.Mode)
		assert.Eq(t, "web", req1.From)
		assert.Eq(t, g1.MessageID, req1.ID)
		assert.Eq(t, g2.MessageID, req2.ID)
	})

	t.Run("an acp session is delivered to over its socket", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-acp"
		seedSession(t, c, id)
		fake := startFakeHost(t, c.root, id, "acp", 3, answerOK)

		resp := c.message(id, "for acp", host.ModeFollowUp)
		assert.Eq(t, 200, resp.status, string(resp.body))
		req := fake.nextRequest()
		assert.Eq(t, "web", req.From)
		assert.Eq(t, "for acp", req.Text)
	})

	t.Run("a host that left answers host_changed", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-gone"
		seedSession(t, c, id)
		startFakeHost(t, c.root, id, "chat", 3, func(process.Request) process.Response {
			return process.Response{Error: "session_closed"}
		})
		resp := c.message(id, "too late", host.ModeFollowUp)
		assert.Eq(t, 409, resp.status, string(resp.body))
		assert.Eq(t, codeHostChanged, resp.code)
		assert.True(t, strings.Contains(c.logs.String(), "host_changed"), c.logs.String())
	})

	t.Run("a full queue answers queue_full", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-full"
		seedSession(t, c, id)
		startFakeHost(t, c.root, id, "chat", 3, func(process.Request) process.Response {
			return process.Response{Error: "queue_full"}
		})
		resp := c.message(id, "full", host.ModeFollowUp)
		assert.Eq(t, 429, resp.status, string(resp.body))
		assert.Eq(t, codeQueueFull, resp.code)
		assert.True(t, strings.Contains(c.logs.String(), "queue_full"), c.logs.String())
	})

	t.Run("invalid_request from the host is a bad request", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-invalid"
		seedSession(t, c, id)
		startFakeHost(t, c.root, id, "chat", 3, func(process.Request) process.Response {
			return process.Response{Error: "invalid_request"}
		})
		resp := c.message(id, "bad", host.ModeFollowUp)
		assert.Eq(t, 400, resp.status, string(resp.body))
		assert.Eq(t, codeInvalidRequest, resp.code)
		assert.True(t, strings.Contains(c.logs.String(), "invalid_request"), c.logs.String())
	})

	t.Run("any other host error is 502 delivery_failed", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-other"
		seedSession(t, c, id)
		startFakeHost(t, c.root, id, "chat", 3, func(process.Request) process.Response {
			return process.Response{Error: "boom"}
		})
		resp := c.message(id, "boom", host.ModeFollowUp)
		assert.Eq(t, 502, resp.status, string(resp.body))
		assert.Eq(t, codeDeliveryFailed, resp.code)
		assert.True(t, strings.Contains(resp.message, "delivery failed: boom"), resp.message)
		assert.True(t, strings.Contains(c.logs.String(), codeDeliveryFailed), c.logs.String())
	})

	t.Run("900KB is delivered whole and one byte more is refused before delivery", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-big"
		seedSession(t, c, id)
		fake := startFakeHost(t, c.root, id, "chat", 3, answerOK)

		const limit = 900 * 1024
		big := strings.Repeat("a", limit)
		resp := c.message(id, big, host.ModeFollowUp)
		assert.Eq(t, 200, resp.status, string(resp.body))
		req := fake.nextRequest()
		assert.Eq(t, len(big), len(req.Text))

		over := c.message(id, big+"b", host.ModeFollowUp)
		assert.Eq(t, 400, over.status, string(over.body))
		assert.Eq(t, codeBadRequest, over.code)
		fake.noRequest()
	})
}

// postDeliverDirect calls the delivery handler with a recorder: the registry
// failure mappings cannot be reached through host detection (an unreadable
// registry reads as host none there and takes the local path).
func postDeliverDirect(t *testing.T, ts *testServer, id, text string, mode host.InputMode) apiResp {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/"+id+"/messages", nil)
	w := httptest.NewRecorder()
	ts.Server.deliverMessage(w, req, id, text, mode)
	res := w.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	assert.Require(t, assert.NoErr(t, err))
	out := apiResp{status: res.StatusCode, body: body}
	var eb errorBody
	if json.Unmarshal(body, &eb) == nil {
		out.code, out.message = eb.Error.Code, eb.Error.Message
	}
	return out
}

// TestDeliverRegistryFailures covers the two registry failure mappings: a
// process directory that cannot be scanned and an unreadable record that may be
// the target's.
func TestDeliverRegistryFailures(t *testing.T) {
	t.Run("a registry that cannot be scanned answers registry_unavailable", func(t *testing.T) {
		// A NUL byte makes the path invalid on every platform: a missing root scans
		// as an empty registry and a file path reads as missing on Windows.
		badRoot := testutil.Dir(t) + "\x00"
		ts := startAPIServer(t, Deps{ProcessRoot: badRoot})
		resp := postDeliverDirect(t, ts, "s-any", "hello", host.ModeFollowUp)
		assert.Eq(t, 503, resp.status, string(resp.body))
		assert.Eq(t, codeRegistryUnavailable, resp.code)
		assert.True(t, strings.Contains(ts.logs.String(), codeRegistryUnavailable), ts.logs.String())
	})

	t.Run("an unreadable record answers registry_unavailable", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		assert.Require(t, assert.NoErr(t, os.MkdirAll(filepath.Join(root, "1.json"), 0o700)))
		ts := startAPIServer(t, Deps{ProcessRoot: root})
		resp := postDeliverDirect(t, ts, "s-any", "hello", host.ModeFollowUp)
		assert.Eq(t, 503, resp.status, string(resp.body))
		assert.Eq(t, codeRegistryUnavailable, resp.code)
		assert.True(t, strings.Contains(ts.logs.String(), codeRegistryUnavailable), ts.logs.String())
	})

	t.Run("a session with no record answers host_changed", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		assert.Require(t, assert.NoErr(t, os.MkdirAll(root, 0o700)))
		ts := startAPIServer(t, Deps{ProcessRoot: root})
		resp := postDeliverDirect(t, ts, "s-missing", "hello", host.ModeFollowUp)
		assert.Eq(t, 409, resp.status, string(resp.body))
		assert.Eq(t, codeHostChanged, resp.code)
		assert.True(t, strings.Contains(ts.logs.String(), codeHostChanged), ts.logs.String())
	})
}

// TestTakeover covers POST /api/sessions/{id}/takeover: a chat session can be
// taken over when idle, an ACP session never, and a busy host answers
// takeover_busy.
func TestTakeover(t *testing.T) {
	t.Run("an idle terminal chat is taken over", func(t *testing.T) {
		c := newChatRig(t)
		chat, err := c.openChat("", false)
		assert.Require(t, assert.NoErr(t, err))
		id := chat.sess.ID()

		resp := c.post("/api/sessions/"+id+"/takeover", nil)
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[struct{ Host hostDTO }](t, resp.body)
		assert.Eq(t, HostWebSelf, got.Host.Kind)
		select {
		case <-chat.done:
		case <-time.After(hangLimit):
			t.Fatal("the terminal chat did not leave after the takeover")
		}
		hdr := decodeJSON[sessionHeaderDTO](t, c.call("GET", "/api/sessions/"+id, nil).body)
		assert.Eq(t, HostWebSelf, hdr.Host.Kind)
		assert.Eq(t, 200, c.message(id, "mine now", host.ModeFollowUp).status)
		c.waitIdle(id, 1)
	})

	t.Run("an acp session is not a takeover target", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-acp-takeover"
		seedSession(t, c, id)
		fake := startFakeHost(t, c.root, id, "acp", 3, func(process.Request) process.Response {
			return process.Response{OK: true}
		})
		resp := c.post("/api/sessions/"+id+"/takeover", nil)
		assert.Eq(t, 409, resp.status, string(resp.body))
		assert.Eq(t, codeNotTakeoverTarget, resp.code)
		assert.Eq(t, int32(0), c.calls.Load())
		assert.Nil(t, c.s.hosts.lookup(id))
		fake.noRequest()
	})

	t.Run("a busy host answers takeover_busy", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-chat-busy"
		seedSession(t, c, id)
		fake := startFakeHost(t, c.root, id, "chat", 3, func(process.Request) process.Response {
			return process.Response{OK: true}
		})
		// The host stand-in refuses the claim because it is mid-turn.
		c.s.deps.OpenSession = func(context.Context, OpenRequest) (*Runtime, error) {
			c.calls.Add(1)
			return nil, &host.ClaimError{Reason: host.ClaimBusy}
		}
		resp := c.post("/api/sessions/"+id+"/takeover", nil)
		assert.Eq(t, 409, resp.status, string(resp.body))
		assert.Eq(t, codeTakeoverBusy, resp.code)
		assert.Eq(t, int32(1), c.calls.Load())
		assert.Nil(t, c.s.hosts.lookup(id))
		fake.noRequest()
	})
}

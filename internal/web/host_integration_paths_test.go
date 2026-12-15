package web

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
)

// The three paths on which the first written form of the input lock hung the
// session (R9S-1), driven through HTTP. Each waits at most hangLimit (10s): the
// HTTP client times out, the waits are bounded, and a hang fails the test.

// Path 1: turn N wraps up with a follow-up queued and turn N+1 starts at once;
// a steer typed during turn N+1 is taken and the session keeps taking input.
func TestHostIntegrationNoDeadlockFollowUp(t *testing.T) {
	c := newChatRig(t)
	e1, r1 := make(chan struct{}, 1), make(chan struct{})
	e2, r2 := make(chan struct{}, 1), make(chan struct{})
	c.script(held(e1, r1, say("r1")), held(e2, r2, say("r2")), say("r3"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(e1)
	assert.Eq(t, "queued", decodeJSON[sendResponse](t, c.message(id, "follow-up", host.ModeFollowUp).body).Disposition)
	close(r1)
	c.await(e2)
	resp := c.message(id, "typed during turn two", host.ModeSteer)
	assert.Eq(t, 200, resp.status, string(resp.body))
	assert.Eq(t, "steered", decodeJSON[sendResponse](t, resp.body).Disposition)
	close(r2)
	c.waitEvents(events, "both turns end", func(evs []streamEvent) bool { return countTurns(evs, "turn_end", "") >= 2 })
	c.waitIdle(id, 2)
	assert.Eq(t, 200, c.messageWhenOpen(id, "after").status)
	c.waitEvents(events, "the send to run", func(evs []streamEvent) bool { return countTurns(evs, "turn_input", "after") == 1 })
	c.waitIdle(id, 3)
}

// Path 2: a steer the turn did not take comes back and runs as the next turn at
// once; sends during it and after it do not block.
func TestHostIntegrationNoDeadlockReturnedSteer(t *testing.T) {
	c := newChatRig(t)
	e1, r1 := make(chan struct{}, 1), make(chan struct{})
	e2, r2 := make(chan struct{}, 1), make(chan struct{})
	c.script(held(e1, r1, say("r1")), held(e2, r2, say("r2")), say("r3"), say("r4"))
	id := c.create("first")
	events := collectEvents(c.hostsRig, id)
	c.await(e1)
	for i := 0; i < 8; i++ {
		assert.Eq(t, 200, c.message(id, "s", host.ModeSteer).status)
	}
	assert.Eq(t, "returned", decodeJSON[sendResponse](t, c.message(id, "overflow", host.ModeSteer).body).Disposition)
	close(r1)
	c.await(e2)
	assert.Eq(t, "queued", decodeJSON[sendResponse](t, c.message(id, "typed during the returned turn", host.ModeFollowUp).body).Disposition)
	close(r2)
	c.waitEvents(events, "the follow-up to run", func(evs []streamEvent) bool {
		return countTurns(evs, "turn_input", "typed during the returned turn") == 1
	})
	c.waitIdle(id, 3)
	assert.Eq(t, 200, c.messageWhenOpen(id, "after").status)
	c.waitIdle(id, 4)
	assert.Eq(t, 1, countTurns(events(), "turn_input", "after"))
}

// Path 3: the session is closed while a turn runs (suga web exits): Done closes
// in time, the registry slot is released and a later send gets host_changed.
func TestHostIntegrationNoDeadlockExit(t *testing.T) {
	c := newChatRig(t)
	entered := make(chan struct{}, 1)
	c.script(held(entered, nil, say("never")))
	id := c.create("go")
	h := c.s.hosts.lookup(id)
	assert.Require(t, assert.NotNil(t, h))
	c.await(entered)
	ctx, cancel := context.WithTimeout(context.Background(), hangLimit)
	defer cancel()
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		c.s.hosts.closeAll(ctx)
	}()
	select {
	case <-closed:
	case <-time.After(hangLimit):
		t.Fatal("closing the sessions during a turn did not finish")
	}
	select {
	case <-h.finished:
	default:
		t.Fatal("the session did not finish closing")
	}
	assert.Eq(t, 0, c.slots())
	resp := c.message(id, "too late", host.ModeFollowUp)
	assert.Eq(t, 409, resp.status, string(resp.body))
	assert.Eq(t, "host_changed", resp.code)
}

// The other host of the session, a terminal chat in this process (Kind chat,
// Claim), and what the web side does about it.
func TestHostIntegrationOtherHost(t *testing.T) {
	var claim *host.ClaimError
	t.Run("a terminal takeover during a web turn is refused as busy", func(t *testing.T) {
		c := newChatRig(t)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")))
		id := c.create("go")
		c.await(entered)
		_, err := c.openChat(id, true)
		assert.Require(t, assert.True(t, errors.As(err, &claim), "got %v", err))
		assert.Eq(t, host.ClaimBusy, claim.Reason)
		close(release)
		c.waitIdle(id, 1)
		// The web session is untouched by the refused takeover.
		hd, ok := c.s.hosts.hostView(id)
		assert.True(t, ok)
		assert.Eq(t, HostWebSelf, hd.Kind)
	})

	t.Run("a second host cannot continue a live web session", func(t *testing.T) {
		c := newChatRig(t)
		id := c.create("go")
		c.waitIdle(id, 1)
		_, err := c.openChat(id, false)
		assert.Require(t, assert.True(t, errors.As(err, &claim), "got %v", err))
		assert.Eq(t, host.ClaimLive, claim.Reason)
		assert.NotNil(t, c.s.hosts.lookup(id))
	})

	t.Run("a web resume of a terminal chat session is host_changed, takeover succeeds", func(t *testing.T) {
		c := newChatRig(t)
		chat, err := c.openChat("", false)
		assert.Require(t, assert.NoErr(t, err))
		id := chat.sess.ID()

		// The table refuses the resume (the HTTP message route hands such a session
		// to the delivery path, so the table is asked directly here).
		ctx, cancel := context.WithTimeout(context.Background(), hangLimit)
		defer cancel()
		_, _, err = c.s.hosts.Send(ctx, OpenRequest{Cwd: t.TempDir(), ResumeID: id}, "x", host.ModeFollowUp)
		var of *openFailure
		assert.Require(t, assert.True(t, errors.As(err, &of), "got %v", err))
		assert.Eq(t, "host_changed", of.Code)
		assert.Eq(t, 409, of.Status)
		assert.Nil(t, c.s.hosts.lookup(id))

		resp := c.post("/api/sessions/"+id+"/takeover", nil)
		assert.Eq(t, 200, resp.status, string(resp.body))
		got := decodeJSON[struct{ Host hostDTO }](t, resp.body)
		assert.Eq(t, HostWebSelf, got.Host.Kind)
		select {
		case <-chat.done:
		case <-time.After(hangLimit):
			t.Fatal("the terminal chat did not leave")
		}
		hdr := decodeJSON[sessionHeaderDTO](t, c.call("GET", "/api/sessions/"+id, nil).body)
		assert.Eq(t, HostWebSelf, hdr.Host.Kind)
		// The session is the web's now: a message is taken.
		assert.Eq(t, 200, c.message(id, "mine now", host.ModeFollowUp).status)
		c.waitIdle(id, 1)
	})

	t.Run("takeover of a chat in the middle of a turn is refused as busy", func(t *testing.T) {
		c := newChatRig(t)
		chat, err := c.openChat("", false)
		assert.Require(t, assert.NoErr(t, err))
		id := chat.sess.ID()
		// The chat is mid-turn: its inbox is busy.
		inTurn, finish := make(chan struct{}, 1), make(chan struct{})
		c.script(held(inTurn, finish, say("x")))
		_, err = chat.lf.Submit("work", host.ModeFollowUp)
		assert.NoErr(t, err)
		c.await(inTurn)
		resp := c.post("/api/sessions/"+id+"/takeover", nil)
		assert.Eq(t, 409, resp.status, string(resp.body))
		assert.Eq(t, "takeover_busy", resp.code)
		close(finish)
	})
}

package web

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

func TestStopControlPendingInputs(t *testing.T) {
	t.Run("admitted starts and in-flight inputs count before stopping", func(t *testing.T) {
		var external int
		c := newStopController(func() int { return external })
		assert.True(t, c.beginInput())
		accepted, pending := c.evaluate(false)
		assert.False(t, accepted)
		assert.Eq(t, 1, pending)
		assert.False(t, c.isStopping())
		c.endInput()
		assert.True(t, c.admitStart())
		accepted, pending = c.evaluate(true)
		assert.True(t, accepted)
		assert.Eq(t, 1, pending)
		assert.True(t, c.isStopping())
		c.releaseAdmit()
		c2 := newStopController(func() int { return external })
		c2.mu.Lock()
		c2.admitted = 0
		c2.mu.Unlock()
		external = 1
		accepted, pending = c2.evaluate(false)
		assert.False(t, accepted)
		assert.Eq(t, 1, pending)
	})

	t.Run("the loop front counts a queued input as pending work", func(t *testing.T) {
		lf := newLoopFront(nil)
		defer lf.q.close()
		gate := newStopController(func() int { return lf.pendingWorkCount() })
		lf.gate = gate
		out, err := lf.Submit("queued", host.ModeFollowUp)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, host.DispositionStarted, out.Disposition)
		accepted, pending := gate.evaluate(false)
		assert.False(t, accepted)
		assert.True(t, pending >= 1)
		gate.releaseAdmit()
		accepted, pending = gate.evaluate(true)
		assert.True(t, accepted)
		assert.True(t, pending >= 1)
		lf.sealStopping()
		_, err = lf.Submit("after", host.ModeFollowUp)
		assert.True(t, errors.Is(err, errStopping), "err = %v", err)
		dec := lf.Intercept(host.Input{Text: "after"})
		assert.True(t, dec.Handled)
		assert.True(t, dec.Turn == nil)
	})

	t.Run("a running turn alone counts once", func(t *testing.T) {
		c := newChatRig(t)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")))
		id := c.create("first")
		c.await(entered)
		accepted, pending := c.s.stopRequest(false)
		assert.False(t, accepted)
		assert.Eq(t, 1, pending)
		assert.False(t, c.s.stopping())
		close(release)
		c.waitIdle(id, 1)
	})

	t.Run("a running turn plus a queued follow-up stays countable", func(t *testing.T) {
		c := newChatRig(t)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")))
		id := c.create("first")
		c.await(entered)
		resp := c.message(id, "queued", host.ModeFollowUp)
		assert.Require(t, assert.Eq(t, 200, resp.status), string(resp.body))
		accepted, pending := c.s.stopRequest(false)
		assert.False(t, accepted)
		assert.True(t, pending >= 2, "pending = %d", pending)
		assert.False(t, c.s.stopping())
		close(release)
		c.waitIdle(id, 1)
	})
}

func TestStopGateCoversSocketAndQueuedInput(t *testing.T) {
	c := newChatRig(t)
	id := c.create("first")
	c.waitIdle(id, 1)
	h := c.s.hosts.lookup(id)
	assert.Require(t, assert.True(t, h != nil))

	accepted, _ := c.s.stopRequest(true)
	assert.True(t, accepted)
	_, _, err := h.sess.Deliver(personalprocess.DeliverRequest{Text: "late", From: "cli"})
	assert.True(t, errors.Is(err, personalprocess.ErrSessionClosed), "err = %v", err)
	_, _, err = h.sess.EnqueueDelivery("m2", false, "late", "cli", "", 0, nil)
	assert.True(t, errors.Is(err, personalprocess.ErrSessionClosed), "err = %v", err)
	assert.Eq(t, 0, h.sess.PendingInputs())
	time.Sleep(80 * time.Millisecond)
	assert.Eq(t, 1, c.modelCalls())
}

func TestStoppingRejectsWebWrites(t *testing.T) {
	c := newChatRig(t)
	id := c.create("first")
	c.waitIdle(id, 1)
	accepted, _ := c.s.stopRequest(true)
	assert.Require(t, assert.True(t, accepted))

	resp := c.post("/api/sessions", map[string]any{"cwd": t.TempDir(), "text": "new"})
	assert.Eq(t, http.StatusConflict, resp.status, string(resp.body))
	assert.Eq(t, codeStopping, resp.code)

	resp = c.message(id, "more", host.ModeFollowUp)
	assert.Eq(t, http.StatusConflict, resp.status, string(resp.body))
	assert.Eq(t, codeStopping, resp.code)

	resp = c.post("/api/sessions/"+id+"/takeover", nil)
	assert.Eq(t, http.StatusConflict, resp.status, string(resp.body))
	assert.Eq(t, codeStopping, resp.code)
	time.Sleep(60 * time.Millisecond)
	assert.Eq(t, 1, c.modelCalls())
}

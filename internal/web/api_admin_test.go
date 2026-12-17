package web

import (
	"net/http"
	"os"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestAdminStatusStop(t *testing.T) {
	t.Run("status reports the server and an idle stop closes it", func(t *testing.T) {
		c := newChatRig(t)
		id := c.create("hello")
		c.waitIdle(id, 1)

		resp := c.call(http.MethodGet, "/api/admin/status", nil)
		assert.Require(t, assert.Eq(t, http.StatusOK, resp.status), string(resp.body))
		st := decodeJSON[adminStatusResponse](t, resp.body)
		assert.Eq(t, os.Getpid(), st.PID)
		assert.Eq(t, c.s.ln.Addr().String(), st.Addr)
		assert.Eq(t, 1, st.HostedSessions)
		assert.Eq(t, 0, st.RunningTurns)
		assert.False(t, st.StartedAt.IsZero())

		resp = c.post("/api/admin/stop", map[string]any{"force": false})
		assert.Require(t, assert.Eq(t, http.StatusOK, resp.status), string(resp.body))
		c.waitFor("hosted sessions closed", func() bool { return len(c.s.hosts.snapshot()) == 0 })
	})

	t.Run("a non-forced stop with running work is refused and force is accepted", func(t *testing.T) {
		c := newChatRig(t)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")))
		id := c.create("first")
		c.await(entered)
		resp := c.post("/api/admin/stop", map[string]any{"force": false})
		assert.Eq(t, http.StatusConflict, resp.status, string(resp.body))
		assert.Eq(t, codeTurnsRunning, resp.code)
		assert.False(t, c.s.stopping())
		close(release)
		c.waitIdle(id, 1)
		resp = c.post("/api/admin/stop", map[string]any{"force": true})
		assert.Require(t, assert.Eq(t, http.StatusOK, resp.status), string(resp.body))
		c.waitFor("hosted sessions closed", func() bool { return len(c.s.hosts.snapshot()) == 0 })
	})

	t.Run("admin endpoints keep the token/host checks", func(t *testing.T) {
		c := newChatRig(t)
		req, err := http.NewRequest(http.MethodGet, "http://"+c.s.ln.Addr().String()+"/api/admin/status", nil)
		assert.Require(t, assert.NoErr(t, err))
		resp, err := c.cli.Do(req)
		assert.Require(t, assert.NoErr(t, err))
		resp.Body.Close()
		assert.Eq(t, http.StatusUnauthorized, resp.StatusCode)
	})
}

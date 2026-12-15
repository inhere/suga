package cli

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal/store"
)

// TestInspectTraceWeb drives `inspect trace --web` through the real CLI
// dispatch: it starts the shared web server on the timeline route of the
// session, opens the printed URL once, accepts only a complete session id and
// rejects a non-loopback address.
func TestInspectTraceWeb(t *testing.T) {
	t.Run("serves timeline page and opens the browser", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		seedWebSessions(t, store.Session{ID: "trace-web-0001", Title: "Trace web"})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		done := runCLIAsync(ctx, []string{"inspect", "trace", "--web", "--addr", "127.0.0.1:0", "trace-web-0001"}, stdout, stderr)
		raw := waitWebURL(t, stdout)
		base, routePath, token := parseWebURL(t, raw)
		assert.Eq(t, "s/trace-web-0001/timeline", routePath)
		assert.Len(t, token, 64)
		assert.StrContains(t, raw, "#/s/trace-web-0001/timeline")

		// The printed URL reaches the real server: /api/info accepts its token.
		req, err := http.NewRequest("GET", base+"/api/info", nil)
		assert.Require(t, assert.NoErr(t, err))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		assert.Require(t, assert.NoErr(t, err))
		resp.Body.Close()
		assert.Eq(t, 200, resp.StatusCode)

		cancel()
		assert.NoErr(t, waitCLIDone(t, done))
		urls := stub.recorded()
		assert.Len(t, urls, 1)
		assert.Eq(t, raw, urls[0])
	})

	t.Run("only accepts a complete session id", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		seedWebSessions(t, store.Session{ID: "trace-web-0001", Title: "Trace web"})
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		err := newCLI(context.Background(), strings.NewReader(""), stdout, stderr).
			RunWithArgs([]string{"inspect", "trace", "--web", "--addr", "127.0.0.1:0", "trace-web-0001-x"})
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "session not found")
		assert.Eq(t, "", stdout.String())
		assert.Len(t, stub.recorded(), 0)
	})

	t.Run("non-loopback addr is rejected", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		seedWebSessions(t, store.Session{ID: "trace-web-0001", Title: "Trace web"})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		err := newCLI(ctx, strings.NewReader(""), stdout, stderr).
			RunWithArgs([]string{"inspect", "trace", "--web", "--addr", "0.0.0.0:0", "trace-web-0001"})
		assert.Err(t, err)
		assert.Eq(t, "", stdout.String())
		assert.Len(t, stub.recorded(), 0)
	})
}

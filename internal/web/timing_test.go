package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// TestRequestTiming: every API request leaves one log line with its route
// pattern, status and duration; a slow one is a warning; the response carries
// Server-Timing except on the live stream.
func TestRequestTiming(t *testing.T) {
	ts := startServer(t)
	ts.slowAfter = 40 * time.Millisecond
	ts.api.HandleFunc("GET /api/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(80 * time.Millisecond)
		writeJSON(w, http.StatusOK, map[string]string{"ok": "slow"})
	})
	linesWith := func(sub string) []string {
		var out []string
		for _, line := range strings.Split(ts.logs.String(), "\n") {
			if strings.Contains(line, sub) {
				out = append(out, line)
			}
		}
		return out
	}

	t.Run("a normal request is a debug line with route, status, duration and bytes", func(t *testing.T) {
		status, _, hdr := ts.do(t, "GET", "/api/ping", reqOpt{})
		assert.Eq(t, 200, status)
		lines := linesWith(`pattern="GET /api/ping"`)
		assert.Len(t, lines, 1)
		line := lines[0]
		assert.StrContains(t, line, "level=DEBUG")
		assert.StrContains(t, line, `msg="web: request"`)
		assert.StrContains(t, line, "method=GET")
		assert.StrContains(t, line, "status=200")
		assert.StrContains(t, line, "duration_ms=")
		assert.StrContains(t, line, "bytes=")
		assert.Eq(t, 0, len(linesWith("slow request")))
		assert.True(t, strings.HasPrefix(hdr.Get("Server-Timing"), "app;dur="), hdr.Get("Server-Timing"))
	})

	t.Run("a slow request is a warning", func(t *testing.T) {
		status, _, hdr := ts.do(t, "GET", "/api/slow", reqOpt{})
		assert.Eq(t, 200, status)
		lines := linesWith(`msg="web: slow request"`)
		assert.Len(t, lines, 1)
		assert.StrContains(t, lines[0], "level=WARN")
		assert.StrContains(t, lines[0], `pattern="GET /api/slow"`)
		assert.True(t, strings.HasPrefix(hdr.Get("Server-Timing"), "app;dur="))
	})

	t.Run("an error response is timed too", func(t *testing.T) {
		status, _, hdr := ts.do(t, "GET", "/api/boom", reqOpt{})
		assert.Eq(t, 500, status)
		assert.Len(t, linesWith(`pattern="GET /api/boom"`), 1)
		assert.StrContains(t, linesWith(`pattern="GET /api/boom"`)[0], "status=500")
		assert.NotEq(t, "", hdr.Get("Server-Timing"))
	})

	t.Run("the stream gets no duration and no Server-Timing header", func(t *testing.T) {
		_, _, hdr := ts.do(t, "GET", "/api/sessions/none/stream", reqOpt{})
		assert.Eq(t, "", hdr.Get("Server-Timing"))
		assert.Len(t, linesWith(`pattern="GET /api/sessions/{id}/stream"`), 1)
		for _, line := range linesWith("/stream") {
			assert.False(t, strings.Contains(line, "duration_ms="), line)
		}
	})
}

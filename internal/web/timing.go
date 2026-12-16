package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// slowRequest is the default duration from which a finished request is logged
// as a warning ("web: slow request") instead of a debug line; Server.slowAfter
// overrides it (tests).
const slowRequest = time.Second

// timedWriter records the status and the number of body bytes of a response and
// adds the Server-Timing header just before the headers go out (a header set
// after WriteHeader is lost).
type timedWriter struct {
	http.ResponseWriter
	start       time.Time
	serverTimed bool
	status      int
	bytes       int64
}

func (t *timedWriter) WriteHeader(code int) {
	if t.status == 0 {
		t.status = code
		if t.serverTimed {
			t.Header().Set("Server-Timing", fmt.Sprintf("app;dur=%d", time.Since(t.start).Milliseconds()))
		}
	}
	t.ResponseWriter.WriteHeader(code)
}

func (t *timedWriter) Write(p []byte) (int, error) {
	if t.status == 0 {
		t.WriteHeader(http.StatusOK)
	}
	n, err := t.ResponseWriter.Write(p)
	t.bytes += int64(n)
	return n, err
}

// Flush keeps the wrapper an http.Flusher for handlers that assert it directly
// (the headers, with Server-Timing, go out first when nothing was written yet).
func (t *timedWriter) Flush() {
	if t.status == 0 {
		t.WriteHeader(http.StatusOK)
	}
	if f, ok := t.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer (stream flushes).
func (t *timedWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }

// timeRequests logs every API request when it ends: method, route pattern,
// status, duration_ms and response bytes, at Debug, or Warn ("web: slow
// request") from one second on, and answers with a Server-Timing: app;dur=<ms>
// header. The live stream is a long-lived connection whose duration says
// nothing about slowness: it gets neither the header nor a duration, only a
// Debug line when it is established and one when it ends.
func (s *Server) timeRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		isStream := strings.HasSuffix(r.URL.Path, "/stream")
		tw := &timedWriter{ResponseWriter: w, start: start, serverTimed: !isStream}
		if isStream {
			s.log.Debug("web: stream open", "method", r.Method, "path", r.URL.Path)
		}
		next.ServeHTTP(tw, r)
		status := tw.status
		if status == 0 {
			status = http.StatusOK
		}
		// r.Pattern is filled in by the route mux during dispatch ("" for an
		// unregistered path, which is answered as a 404).
		if isStream {
			s.log.Debug("web: stream closed", "method", r.Method, "pattern", r.Pattern, "status", status, "bytes", tw.bytes)
			return
		}
		ms := time.Since(start).Milliseconds()
		level := slog.LevelDebug
		msg := "web: request"
		slow := s.slowAfter
		if slow <= 0 {
			slow = slowRequest
		}
		if time.Since(start) >= slow {
			level, msg = slog.LevelWarn, "web: slow request"
		}
		s.log.Log(r.Context(), level, msg, "method", r.Method, "pattern", r.Pattern,
			"status", status, "duration_ms", ms, "bytes", tw.bytes)
	})
}

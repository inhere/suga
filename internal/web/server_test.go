package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/webui"
)

// syncBuf is a log sink safe for the server goroutines.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type testServer struct {
	*Server
	logs *syncBuf
	stop context.CancelFunc
	done chan error
}

// startServer serves on a loopback port with test routes registered.
func startServer(t *testing.T) *testServer {
	t.Helper()
	logs := &syncBuf{}
	deps := Deps{
		UI:     fstest.MapFS{"index.html": {Data: []byte("<p>SPA</p>")}},
		Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	s, err := NewServer(context.Background(), deps, "127.0.0.1:0")
	assert.NoErr(t, err)
	s.api.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "yes"})
	})
	s.api.HandleFunc("POST /api/echo", func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		assert.NoErr(t, err)
		writeJSON(w, http.StatusOK, map[string]int64{"n": n})
	})
	s.api.HandleFunc("GET /api/boom", func(w http.ResponseWriter, r *http.Request) {
		s.writeError(w, http.StatusInternalServerError, codeInternal, errors.New("exploded"))
	})
	stopCtx, stop := context.WithCancel(context.Background())
	ts := &testServer{Server: s, logs: logs, stop: stop, done: make(chan error, 1)}
	go func() { ts.done <- s.Serve(stopCtx) }()
	t.Cleanup(func() {
		stop()
		select {
		case <-ts.done:
		case <-time.After(15 * time.Second):
			t.Error("Serve did not return")
		}
	})
	return ts
}

type reqOpt struct {
	host   string // Host header override; "" = default
	token  string // bearer token; "-" = none
	origin string
	body   io.Reader
}

// do sends a request to the live server and returns status, error code (if
// the body is an error envelope) and headers.
func (ts *testServer) do(t *testing.T, method, path string, o reqOpt) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, "http://"+ts.ln.Addr().String()+path, o.body)
	assert.NoErr(t, err)
	if o.host != "" {
		req.Host = o.host
	}
	switch o.token {
	case "-":
	case "":
		req.Header.Set("Authorization", "Bearer "+ts.token)
	default:
		req.Header.Set("Authorization", "Bearer "+o.token)
	}
	if o.origin != "" {
		req.Header.Set("Origin", o.origin)
	}
	resp, err := http.DefaultClient.Do(req)
	assert.NoErr(t, err)
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var eb errorBody
	_ = json.Unmarshal(data, &eb)
	return resp.StatusCode, eb.Error.Code, resp.Header
}

func TestServerRejectsNonLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.168.1.5:0", "example.com:0", "10.0.0.1:8080", "[::]:0", "noport"} {
		t.Run(addr, func(t *testing.T) {
			s, err := NewServer(context.Background(), Deps{}, addr)
			assert.Err(t, err)
			assert.Nil(t, s)
		})
	}
	t.Run("loopback accepted", func(t *testing.T) {
		for _, addr := range []string{"127.0.0.1:0", "localhost:0"} {
			s, err := NewServer(context.Background(), Deps{}, addr)
			assert.NoErr(t, err)
			_ = s.ln.Close()
		}
	})
}

func TestServerURL(t *testing.T) {
	ts := startServer(t)
	assert.Len(t, ts.token, 64)
	assert.Eq(t, "http://127.0.0.1:"+ts.port+"/#/?t="+ts.token, ts.URL("/"))
	assert.Eq(t, "http://127.0.0.1:"+ts.port+"/#/s/abc?t="+ts.token, ts.URL("/s/abc"))
	assert.Eq(t, "http://127.0.0.1:"+ts.port+"/#/s/abc/timeline?t="+ts.token, ts.URL("s/abc/timeline"))
	assert.Eq(t, "http://127.0.0.1:"+ts.port+"/#/s/abc?x=1&t="+ts.token, ts.URL("/s/abc?x=1"))
	other := startServer(t)
	assert.NotEq(t, ts.token, other.token)
}

func TestServerHost(t *testing.T) {
	ts := startServer(t)
	p := ts.port
	for _, tc := range []struct {
		name, host string
		want       int
	}{
		{"default", "", 200},
		{"ip", "127.0.0.1:" + p, 200},
		{"localhost", "localhost:" + p, 200},
		{"ipv6", "[::1]:" + p, 200},
		{"uppercase localhost", "LOCALHOST:" + p, 200},
		{"rebound name", "evil.example:" + p, 403},
		{"no port", "127.0.0.1", 403},
		{"other port", "localhost:1", 403},
		{"lan ip", "192.168.1.5:" + p, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Host is checked before routing, so static and API both reject.
			code, errCode, _ := ts.do(t, "GET", "/api/ping", reqOpt{host: tc.host})
			assert.Eq(t, tc.want, code)
			sCode, _, _ := ts.do(t, "GET", "/", reqOpt{host: tc.host, token: "-"})
			assert.Eq(t, tc.want, sCode)
			if tc.want == 403 {
				assert.Eq(t, codeForbiddenHost, errCode)
			}
		})
	}
	t.Run("bad host rejected even with a wrong token", func(t *testing.T) {
		code, errCode, _ := ts.do(t, "GET", "/api/ping", reqOpt{host: "evil.example:" + p, token: "nope"})
		assert.Eq(t, 403, code)
		assert.Eq(t, codeForbiddenHost, errCode)
	})
}

func TestServerToken(t *testing.T) {
	ts := startServer(t)
	for _, tc := range []struct {
		name, token string
		want        int
	}{
		{"valid", "", 200},
		{"missing", "-", 401},
		{"wrong", "deadbeef", 401},
		{"prefix of real", ts.token[:10], 401},
		{"real plus extra", ts.token + "x", 401},
		{"empty bearer", " ", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, errCode, _ := ts.do(t, "GET", "/api/ping", reqOpt{token: tc.token})
			assert.Eq(t, tc.want, code)
			if tc.want == 401 {
				assert.Eq(t, codeUnauthorized, errCode)
			}
		})
	}
	t.Run("non-bearer scheme", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "http://"+ts.ln.Addr().String()+"/api/ping", nil)
		req.Header.Set("Authorization", ts.token)
		resp, err := http.DefaultClient.Do(req)
		assert.NoErr(t, err)
		resp.Body.Close()
		assert.Eq(t, 401, resp.StatusCode)
	})
	t.Run("token in query is not accepted", func(t *testing.T) {
		code, _, _ := ts.do(t, "GET", "/api/ping?t="+url.QueryEscape(ts.token), reqOpt{token: "-"})
		assert.Eq(t, 401, code)
	})
	t.Run("unknown path without token is 401 not 404", func(t *testing.T) {
		code, _, _ := ts.do(t, "GET", "/api/nope", reqOpt{token: "-"})
		assert.Eq(t, 401, code)
	})
	t.Run("unknown path with token is JSON 404", func(t *testing.T) {
		code, errCode, _ := ts.do(t, "GET", "/api/nope", reqOpt{})
		assert.Eq(t, 404, code)
		assert.Eq(t, codeNotFound, errCode)
	})
}

func TestServerOrigin(t *testing.T) {
	ts := startServer(t)
	own := "http://127.0.0.1:" + ts.port
	for _, tc := range []struct {
		name, method, origin string
		want                 int
	}{
		{"post without origin", "POST", "", 200},
		{"post same origin", "POST", own, 200},
		{"post localhost origin", "POST", "http://localhost:" + ts.port, 403},
		{"post foreign origin", "POST", "http://evil.example", 403},
		{"post foreign origin same port", "POST", "http://evil.example:" + ts.port, 403},
		{"post null origin", "POST", "null", 403},
		{"post https same host", "POST", "https://127.0.0.1:" + ts.port, 403},
		{"post garbage origin", "POST", "::::", 403},
		{"get foreign origin not checked", "GET", "http://evil.example", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "/api/echo"
			var body io.Reader = strings.NewReader("{}")
			if tc.method == "GET" {
				path, body = "/api/ping", nil
			}
			code, errCode, _ := ts.do(t, tc.method, path, reqOpt{origin: tc.origin, body: body})
			assert.Eq(t, tc.want, code)
			if tc.want == 403 {
				assert.Eq(t, codeForbiddenOrigin, errCode)
			}
		})
	}
	t.Run("origin matches the Host the request used", func(t *testing.T) {
		code, _, _ := ts.do(t, "POST", "/api/echo", reqOpt{host: "localhost:" + ts.port, origin: "http://localhost:" + ts.port, body: strings.NewReader("{}")})
		assert.Eq(t, 200, code)
	})
	t.Run("token is checked before origin", func(t *testing.T) {
		code, _, _ := ts.do(t, "POST", "/api/echo", reqOpt{token: "-", origin: "http://evil.example", body: strings.NewReader("{}")})
		assert.Eq(t, 401, code)
	})
}

func TestServerBodyLimit(t *testing.T) {
	ts := startServer(t)
	for _, tc := range []struct {
		name string
		size int
		want int
	}{
		{"empty", 0, 200},
		{"small", 10, 200},
		{"exactly the limit", maxBodyBytes, 200},
		{"one over", maxBodyBytes + 1, 413},
		{"far over", 3 * maxBodyBytes, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, errCode, _ := ts.do(t, "POST", "/api/echo", reqOpt{body: bytes.NewReader(make([]byte, tc.size))})
			assert.Eq(t, tc.want, code)
			if tc.want == 413 {
				assert.Eq(t, codeBodyTooLarge, errCode)
			}
		})
	}
	t.Run("chunked body without length is limited", func(t *testing.T) {
		code, errCode, _ := ts.do(t, "POST", "/api/echo", reqOpt{body: io.MultiReader(bytes.NewReader(make([]byte, maxBodyBytes)), bytes.NewReader([]byte("x")))})
		assert.Eq(t, 413, code)
		assert.Eq(t, codeBodyTooLarge, errCode)
	})
}

func TestServerStaticAndHeaders(t *testing.T) {
	ts := startServer(t)
	csp := "default-src 'self'; img-src 'self' data:; font-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'"

	t.Run("static needs no token and carries CSP", func(t *testing.T) {
		code, _, h := ts.do(t, "GET", "/", reqOpt{token: "-"})
		assert.Eq(t, 200, code)
		assert.Eq(t, csp, h.Get("Content-Security-Policy"))
		assert.Eq(t, "nosniff", h.Get("X-Content-Type-Options"))
	})
	t.Run("static body is the injected UI", func(t *testing.T) {
		resp, err := http.Get("http://" + ts.ln.Addr().String() + "/")
		assert.NoErr(t, err)
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		assert.StrContains(t, string(data), "SPA")
	})
	t.Run("API responses and errors carry the headers", func(t *testing.T) {
		for _, o := range []reqOpt{{}, {token: "-"}, {host: "evil.example:" + ts.port}} {
			_, _, h := ts.do(t, "GET", "/api/ping", o)
			assert.Eq(t, csp, h.Get("Content-Security-Policy"))
			assert.Eq(t, "nosniff", h.Get("X-Content-Type-Options"))
		}
	})
	t.Run("static rejects writes", func(t *testing.T) {
		code, _, _ := ts.do(t, "POST", "/", reqOpt{token: "-", body: strings.NewReader("x")})
		assert.Eq(t, 405, code)
	})
	t.Run("default UI is the embedded build", func(t *testing.T) {
		s, err := NewServer(context.Background(), Deps{}, "127.0.0.1:0")
		assert.NoErr(t, err)
		defer s.ln.Close()
		rec := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/", nil)
		req.Host = "127.0.0.1:" + s.port
		s.srv.Handler.ServeHTTP(rec, req)
		assert.Eq(t, 200, rec.Code)
		// A checkout where `make web` has run embeds the real page; a clean one
		// (CI) embeds only the placeholder. Expect whichever is embedded.
		if _, real := webui.Handler(); real {
			assert.StrContains(t, rec.Body.String(), `<div id="root">`)
		} else {
			assert.StrContains(t, rec.Body.String(), "make build")
		}
	})
}

func TestServerNeverLogsToken(t *testing.T) {
	ts := startServer(t)
	ts.do(t, "GET", "/api/boom", reqOpt{})
	ts.do(t, "GET", "/api/ping", reqOpt{token: "wrong"})
	ts.do(t, "POST", "/api/echo", reqOpt{origin: "http://evil.example", body: strings.NewReader("{}")})
	ts.do(t, "GET", "/api/ping", reqOpt{host: "evil.example:" + ts.port})
	ts.do(t, "POST", "/api/echo", reqOpt{body: bytes.NewReader(make([]byte, maxBodyBytes+1))})

	logs := ts.logs.String()
	assert.StrContains(t, logs, "exploded") // 5xx is logged (GR109)
	assert.StrContains(t, logs, "listening")
	assert.NotContains(t, logs, ts.token)
	assert.NotContains(t, logs, "wrong")
}

func TestServerServeStops(t *testing.T) {
	t.Run("stop returns Serve and cancels streams then base ctx", func(t *testing.T) {
		parent, cancelParent := context.WithCancel(context.Background())
		s, err := NewServer(parent, Deps{}, "127.0.0.1:0")
		assert.NoErr(t, err)

		var order []string
		var mu sync.Mutex
		mark := func(v string) { mu.Lock(); order = append(order, v); mu.Unlock() }
		s.closeSessions = func(ctx context.Context) {
			// Streams are already closed and the base ctx is still alive.
			assert.Err(t, s.streamCtx.Err())
			assert.NoErr(t, s.baseCtx.Err())
			mark("sessions")
		}
		streamExited := make(chan struct{})
		inStream := make(chan struct{})
		s.api.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			close(inStream)
			<-r.Context().Done() // a long-lived stream ends with the server
			mark("stream")
			close(streamExited)
		})

		stop, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- s.Serve(stop) }()

		req, _ := http.NewRequest("GET", "http://"+s.ln.Addr().String()+"/api/stream", nil)
		req.Header.Set("Authorization", "Bearer "+s.token)
		resp, err := http.DefaultClient.Do(req)
		assert.NoErr(t, err)
		defer resp.Body.Close()
		<-inStream

		// Parent cancellation alone does not touch the session base context.
		cancelParent()
		assert.NoErr(t, s.BaseContext().Err())

		cancel()
		select {
		case err := <-done:
			assert.NoErr(t, err)
		case <-time.After(15 * time.Second):
			t.Fatal("Serve did not return after stop")
		}
		<-streamExited
		assert.Err(t, s.BaseContext().Err())
		mu.Lock()
		defer mu.Unlock()
		assert.Eq(t, []string{"stream", "sessions"}, order)
	})
	t.Run("base ctx keeps the caller's values", func(t *testing.T) {
		type key struct{}
		parent := context.WithValue(context.Background(), key{}, "v")
		s, err := NewServer(parent, Deps{}, "127.0.0.1:0")
		assert.NoErr(t, err)
		defer s.ln.Close()
		assert.Eq(t, "v", s.BaseContext().Value(key{}))
	})
	t.Run("RunningTurns is zero before sessions exist", func(t *testing.T) {
		ts := startServer(t)
		assert.Eq(t, 0, ts.RunningTurns())
	})
}

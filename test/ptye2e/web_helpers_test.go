//go:build ptye2e

package ptye2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Helpers of the suga web end-to-end scenarios (plan T22): starting the real
// `suga web --no-open` process, parsing the tokenized URL it prints, HTTP calls
// with the bearer token and reading the live SSE stream.

// webLockedBuffer collects a child process's output while the test reads it.
type webLockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *webLockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *webLockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// webServerURL is the address `suga web --no-open` prints (the token rides in
// the hash query, the way the browser opens it).
var webServerURL = regexp.MustCompile(`http://127\.0\.0\.1:\d+/#/\S*`)

// webClient is the HTTP side of one suga web process: the bearer token, the
// JSON requests and the live stream.
type webClient struct {
	t           *testing.T
	base, token string
	transport   *http.Transport
	// client has a timeout for ordinary requests; streamClient keeps a stream
	// open until its context ends.
	client       *http.Client
	streamClient *http.Client
}

func newWebClient(t *testing.T, base, token string) *webClient {
	t.Helper()
	tr := &http.Transport{Proxy: nil}
	c := &webClient{t: t, base: base, token: token, transport: tr,
		client: &http.Client{Transport: tr, Timeout: 30 * time.Second}, streamClient: &http.Client{Transport: tr}}
	t.Cleanup(tr.CloseIdleConnections)
	return c
}

// parseWebServerURL splits a printed URL into its origin and the token from the
// hash query.
func parseWebServerURL(t *testing.T, raw string) (base, token string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse web URL %q: %v", raw, err)
	}
	frag := strings.TrimPrefix(u.Fragment, "/")
	_, query, _ := strings.Cut(frag, "?")
	values, err := url.ParseQuery(query)
	if err != nil {
		t.Fatalf("parse web URL query %q: %v", raw, err)
	}
	token = values.Get("t")
	if token == "" {
		t.Fatalf("web URL %q carries no token", raw)
	}
	return u.Scheme + "://" + u.Host, token
}

func (c *webClient) request(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("encode request %s %s: %v", method, path, err)
		}
		rdr = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		c.t.Fatalf("build request %s %s: %v", method, path, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("read %s %s: %v", method, path, err)
	}
	return resp.StatusCode, data
}

func decodeWebJSON(t *testing.T, data []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("decode JSON %q: %v", string(data), err)
	}
}

func (c *webClient) createSession(cwd, text, approval string) (status int, id string) {
	c.t.Helper()
	body := map[string]any{"cwd": cwd, "text": text}
	if approval != "" {
		body["approval"] = approval
	}
	code, data := c.request("POST", "/api/sessions", body)
	if code == http.StatusOK {
		var out struct {
			ID string `json:"id"`
		}
		decodeWebJSON(c.t, data, &out)
		id = out.ID
	}
	return code, id
}

func (c *webClient) mustCreateSession(cwd, text, approval string) string {
	c.t.Helper()
	code, id := c.createSession(cwd, text, approval)
	if code != http.StatusOK || id == "" {
		c.t.Fatalf("create web session = (%d, %q)", code, id)
	}
	return id
}

func (c *webClient) sendMessage(id, text string) (int, []byte) {
	c.t.Helper()
	return c.request("POST", "/api/sessions/"+url.PathEscape(id)+"/messages", map[string]any{"text": text, "mode": "follow_up"})
}

func (c *webClient) answerPending(id, qid, reply string) (int, []byte) {
	c.t.Helper()
	return c.request("POST", "/api/sessions/"+url.PathEscape(id)+"/pending/"+url.PathEscape(qid), map[string]any{"reply": reply})
}

func (c *webClient) sessionJSON(id string) map[string]any {
	c.t.Helper()
	code, data := c.request("GET", "/api/sessions/"+url.PathEscape(id), nil)
	if code != http.StatusOK {
		c.t.Fatalf("GET session %s = %d: %s", id, code, data)
	}
	var out map[string]any
	decodeWebJSON(c.t, data, &out)
	return out
}

func (c *webClient) entries(id string) []map[string]any {
	c.t.Helper()
	code, data := c.request("GET", "/api/sessions/"+url.PathEscape(id)+"/entries?since_seq=0", nil)
	if code != http.StatusOK {
		c.t.Fatalf("GET entries %s = %d: %s", id, code, data)
	}
	var out struct {
		Entries []map[string]any `json:"entries"`
	}
	decodeWebJSON(c.t, data, &out)
	return out.Entries
}

// waitEntryContains polls the session's stored entries until one carries want.
func (c *webClient) waitEntryContains(id, want string, timeout time.Duration) bool {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, entry := range c.entries(id) {
			if content, _ := entry["content"].(string); strings.Contains(content, want) {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (c *webClient) turnCount(id string) int {
	c.t.Helper()
	code, data := c.request("GET", "/api/sessions/"+url.PathEscape(id)+"/events", nil)
	if code != http.StatusOK {
		c.t.Fatalf("GET events %s = %d: %s", id, code, data)
	}
	var out struct {
		Events []map[string]any `json:"events"`
	}
	decodeWebJSON(c.t, data, &out)
	n := 0
	for _, ev := range out.Events {
		if ev["kind"] == "turn" {
			n++
		}
	}
	return n
}

// webEvent is one SSE frame of the live stream.
type webEvent struct {
	Name string
	ID   string
	Data json.RawMessage
}

// webStream reads one live stream in the background and keeps every event for
// the scenario's checks.
type webStream struct {
	t      *testing.T
	cancel context.CancelFunc
	mu     sync.Mutex
	events []webEvent
	notify chan struct{}
}

func (c *webClient) openStream(id string) *webStream {
	c.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/sessions/"+url.PathEscape(id)+"/stream", nil)
	if err != nil {
		cancel()
		c.t.Fatalf("build stream request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.streamClient.Do(req)
	if err != nil {
		cancel()
		c.t.Fatalf("open stream %s: %v", id, err)
	}
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		c.t.Fatalf("open stream %s = %d: %s", id, resp.StatusCode, data)
	}
	st := &webStream{t: c.t, cancel: cancel, notify: make(chan struct{}, 1)}
	go st.read(resp.Body)
	c.t.Cleanup(st.close)
	// The handler subscribes after writing the response headers; its first
	// session event proves the subscription is in place.
	st.wait(func(e webEvent) bool { return e.Name == "session" }, 15*time.Second, "initial session event")
	return st
}

func (st *webStream) read(r io.ReadCloser) {
	defer r.Close()
	rdr := bufio.NewReader(r)
	var ev webEvent
	for {
		line, err := rdr.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if ev.Name != "" || len(ev.Data) > 0 {
					st.append(ev)
					ev = webEvent{}
				}
			case strings.HasPrefix(line, "event:"):
				ev.Name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "id:"):
				ev.ID = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
			case strings.HasPrefix(line, "data:"):
				ev.Data = append(ev.Data, strings.TrimSpace(strings.TrimPrefix(line, "data:"))...)
			}
		}
		if err != nil {
			return
		}
	}
}

func (st *webStream) append(ev webEvent) {
	st.mu.Lock()
	st.events = append(st.events, ev)
	st.mu.Unlock()
	select {
	case st.notify <- struct{}{}:
	default:
	}
}

func (st *webStream) snapshot() []webEvent {
	st.mu.Lock()
	defer st.mu.Unlock()
	return append([]webEvent(nil), st.events...)
}

func (st *webStream) wait(pred func(webEvent) bool, timeout time.Duration, what string) webEvent {
	st.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, ev := range st.snapshot() {
			if pred(ev) {
				return ev
			}
		}
		if time.Now().After(deadline) {
			st.t.Fatalf("stream did not deliver %s; events:%s", what, st.describe())
		}
		select {
		case <-st.notify:
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (st *webStream) describe() string {
	var b strings.Builder
	for _, ev := range st.snapshot() {
		fmt.Fprintf(&b, "\n  %s %s", ev.Name, ev.Data)
	}
	if b.Len() == 0 {
		return " (none)"
	}
	return b.String()
}

func (st *webStream) close() { st.cancel() }

// webServer is one running `suga web` process of a scenario.
type webServer struct {
	*webClient
	env         []string
	cmd         *exec.Cmd
	out, errOut webLockedBuffer
	waitDone    chan struct{}
	waitMu      sync.Mutex
	waitErr     error
}

// startWeb starts suga web with o's home/config (written when missing).
func startWeb(t *testing.T, binary string, o chatOpts) *webServer {
	t.Helper()
	if _, err := os.Stat(filepath.Join(o.Home, "config.yaml")); errors.Is(err, os.ErrNotExist) {
		writeChatHome(t, o)
	}
	return startWebEnv(t, binary, o.Home, o.Work, chatEnv(t, o))
}

// startWebEnv starts `suga web --no-open --addr 127.0.0.1:0` and waits for the
// tokenized address it prints.
func startWebEnv(t *testing.T, binary, home, work string, env []string) *webServer {
	t.Helper()
	ws := &webServer{env: env, waitDone: make(chan struct{})}
	cmd := exec.Command(binary, "web", "--no-open", "--addr", "127.0.0.1:0")
	cmd.Dir, cmd.Env = work, env
	cmd.Stdout, cmd.Stderr = &ws.out, &ws.errOut
	if err := cmd.Start(); err != nil {
		t.Fatalf("start suga web: %v", err)
	}
	ws.cmd = cmd
	go func() {
		err := cmd.Wait()
		ws.waitMu.Lock()
		ws.waitErr = err
		ws.waitMu.Unlock()
		close(ws.waitDone)
	}()
	t.Cleanup(ws.close)
	deadline := time.Now().Add(20 * time.Second)
	for {
		text := ws.out.String() + ws.errOut.String()
		if raw := webServerURL.FindString(text); raw != "" {
			base, token := parseWebServerURL(t, raw)
			ws.webClient = newWebClient(t, base, token)
			return ws
		}
		select {
		case <-ws.waitDone:
			t.Fatalf("suga web exited before printing its URL: %v\nstdout: %s\nstderr: %s", ws.err(), ws.out.String(), ws.errOut.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("suga web printed no URL within 20s\nstdout: %s\nstderr: %s", ws.out.String(), ws.errOut.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (ws *webServer) err() error {
	ws.waitMu.Lock()
	defer ws.waitMu.Unlock()
	return ws.waitErr
}

// close stops the web process; scenarios that need a graceful stop drive the
// process through a pty and Ctrl-C instead.
func (ws *webServer) close() {
	if ws.webClient != nil && ws.transport != nil {
		ws.transport.CloseIdleConnections()
	}
	if ws.cmd != nil && ws.cmd.Process != nil {
		select {
		case <-ws.waitDone:
		default:
			_ = ws.cmd.Process.Kill()
		}
	}
	select {
	case <-ws.waitDone:
	case <-time.After(5 * time.Second):
	}
}

// webPSRecord is the part of `suga ps --json` the web scenarios read.
type webPSRecord struct {
	PID       int    `json:"pid"`
	SessionID string `json:"session_id"`
	Kind      string `json:"kind"`
}

func sugaPS(t *testing.T, binary, work string, env []string) []webPSRecord {
	t.Helper()
	out, stderr, code := sugaRun(t, binary, work, env, "ps", "--json")
	if code != 0 {
		t.Fatalf("suga ps --json exit %d: %s", code, stderr)
	}
	var records []webPSRecord
	if err := json.Unmarshal([]byte(out), &records); err != nil {
		t.Fatalf("decode suga ps --json %q: %v", out, err)
	}
	return records
}

// waitTraceEvents polls `suga inspect trace <session> --json` until ok accepts
// the event list (a turn's events may be committed a moment after its SSE
// turn_end).
func waitTraceEvents(t *testing.T, binary, work string, env []string, session string, ok func([]map[string]any) bool, timeout time.Duration, what string) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		events := traceEvents(t, binary, work, env, session)
		if ok(events) {
			return events
		}
		if time.Now().After(deadline) {
			t.Fatalf("trace of %s did not show %s; events: %v", session, what, events)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// sameWebPath compares two directories the way the project grouping does for
// the paths of a temp dir (Windows path case is folded).
func sameWebPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

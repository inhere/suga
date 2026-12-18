package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// updateFixtures rewrites the contract fixtures in web/src/__fixtures__.
var updateFixtures = flag.Bool("update", false, "rewrite the contract fixtures under web/src/__fixtures__")

const (
	fixtureSessionID = "s-main-0001"
	fixtureEmptyID   = "s-empty-0001"
	fixtureChdir     = "../../web/src/__fixtures__"
	// fixtureDeliveryID is the fixed message id that replaces the random
	// 16-byte hex id of a delivery response.
	fixtureDeliveryID = "0123456789abcdef0123456789abcdef"
	// fixtureNewSessionID replaces the random id of a newly created session.
	fixtureNewSessionID = "sg_0123456789ab"
	// fixturePID replaces the process id of a host view.
	fixturePID = 4242
	// fixtureToolDurationMs is the fixed duration of a live tool end frame
	// (time.Since is not deterministic in a test).
	fixtureToolDurationMs = 2100
)

var fixtureBigContent string

var fixtureHex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)

var fixtureTimeRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$`)

// fixtureFixedDatePrefix is the day of the fixed fixture clock; timestamps of
// another day come from the wall clock (store append time) and are normalized
// to the fixed placeholder so the generated JSON is stable.
const (
	fixtureFixedDatePrefix = "2026-12-14T"
	fixtureWallClockTime   = "2026-12-14T10:00:30Z"
)

// TestFixture regenerates or compares the contract fixtures that the vitest
// contract tests read: read API responses, chat endpoint responses and stream
// frames, all produced through the real HTTP handlers over a fixed store.
func TestFixture(t *testing.T) {
	apiFixture, streamFixture := buildFixtureReadAndStream(t)
	chatFixture := buildFixtureChat(t)

	writeOrCompareFixture(t, "api.json", apiFixture, fixtureProjectRoot)
	writeOrCompareFixture(t, "stream.json", streamFixture, fixtureProjectRoot)
	writeOrCompareFixture(t, "chat.json", chatFixture, "")
}

// fixtureProjectRoot is the synthetic project root replaced with <TMP> in the
// checked-in JSON fixtures.
var fixtureProjectRoot string

// fixtureT is the fixed clock of the fixture store (all timestamps below come
// from it, so the generated JSON is stable).
var fixtureT = []time.Time{
	time.Date(2026, 12, 14, 10, 0, 0, 123456789, time.UTC),
	time.Date(2026, 12, 14, 10, 1, 0, 0, time.UTC),
	time.Date(2026, 12, 14, 10, 2, 0, 0, time.UTC),
	time.Date(2026, 12, 14, 10, 3, 0, 0, time.UTC),
	time.Date(2026, 12, 14, 10, 4, 0, 0, time.UTC),
	time.Date(2026, 12, 14, 10, 5, 0, 0, time.UTC),
	time.Date(2026, 12, 14, 10, 6, 0, 0, time.UTC),
}

// fixtureStoreInfo is the fixed store layout shared by the API and stream
// fixtures.
type fixtureStoreInfo struct {
	root        string
	dbPath      string
	projDir     string
	otherDir    string
	emptyDir    string
	bigSeq      int64
	lastEntry   int64
	lastEventID int64
}

func fillBigContent() string {
	if fixtureBigContent == "" {
		fixtureBigContent = "boom line\nmore\n" + strings.Repeat("x", 2000)
	}
	return fixtureBigContent
}

// seedFixtureStore builds the deterministic session store of the fixtures:
// one rich session (turns, context, models, tools, tasks, sub-agents,
// notices, steer, compaction, truncated/stub entries) and one empty session.
func seedFixtureStore(t *testing.T, root, dbPath string) fixtureStoreInfo {
	t.Helper()
	ctx := context.Background()
	f := fixtureStoreInfo{
		root: root, dbPath: dbPath,
		projDir: filepath.Join(root, "proj"), otherDir: filepath.Join(root, "other"),
		emptyDir: filepath.Join(root, "empty"),
	}
	rw, err := store.Open(f.dbPath)
	assert.Require(t, assert.NoErr(t, err))
	defer rw.Close()

	sessions := []store.Session{
		{ID: fixtureSessionID, Title: "Fix parser bug", Cwd: f.projDir, Status: store.SessionOpen,
			CreatedAt: fixtureT[0], UpdatedAt: fixtureT[5],
			Meta: map[string]any{"short_name": "suga-k7", "model": "gpt-x", "origin": store.OriginChat}},
		{ID: "s-web-0002", Title: "Web chat fixture", Cwd: f.projDir, Status: store.SessionOpen,
			CreatedAt: fixtureT[1], UpdatedAt: fixtureT[6],
			Meta: map[string]any{"model": "gpt-x", "origin": store.OriginWeb, "short_name": "suga-web"}},
		{ID: "s-run-0002", Title: "Batch run", Cwd: f.otherDir, Status: store.SessionArchived,
			CreatedAt: fixtureT[0], UpdatedAt: fixtureT[4], Meta: map[string]any{"origin": store.OriginRun}},
		{ID: fixtureEmptyID, Title: "Empty session", Cwd: f.emptyDir, Status: store.SessionOpen,
			CreatedAt: fixtureT[0], UpdatedAt: fixtureT[0], Meta: map[string]any{"origin": store.OriginChat}},
	}
	for _, sess := range sessions {
		assert.Require(t, assert.NoErr(t, rw.CreateSession(ctx, sess)))
	}
	for _, turn := range []store.Turn{
		{ID: "turn-1", SessionID: fixtureSessionID, Status: store.TurnCompleted, StartedAt: fixtureT[0], EndedAt: fixtureT[1]},
		{ID: "turn-2", SessionID: fixtureSessionID, Status: store.TurnCompleted, StartedAt: fixtureT[2], EndedAt: fixtureT[3]},
	} {
		assert.Require(t, assert.NoErr(t, rw.CreateTurn(ctx, turn)))
	}

	events := fixtureEvents()
	for _, e := range events {
		appended, err := rw.AppendEvent(ctx, e)
		assert.Require(t, assert.NoErr(t, err))
		f.lastEventID = appended.ID
	}
	entries := fixtureEntries(t)
	appended, err := rw.AppendEntries(ctx, fixtureSessionID, entries...)
	assert.Require(t, assert.NoErr(t, err))
	for _, en := range appended {
		f.lastEntry = en.Seq
		if en.Type == store.EntryTool && en.TurnID == "turn-2" {
			f.bigSeq = en.Seq
		}
	}

	// Appending entries bumps sessions.updated_at to the wall clock; restore the
	// fixed timestamps so ordering and cursors stay deterministic.
	for _, sess := range sessions {
		assert.Require(t, assert.NoErr(t, rw.UpdateSessionFields(ctx, store.Session{
			ID: sess.ID, Title: sess.Title, Cwd: sess.Cwd, Status: sess.Status, UpdatedAt: sess.UpdatedAt,
		})))
	}
	return f
}

// fixtureEvents is the fixed event list of fixtureSessionID. The attributes of
// the task/watch/hook/agent events make AnalyzeTrace report the same numbers
// the old trace page checks asserted (watch 5 runs/2 changes, agent steps 19,
// tool calls 8, stop hooks 1).
func fixtureEvents() []store.Event {
	base := fixtureT[0]
	events := []store.Event{
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: base, DurationMs: 1000, Attrs: map[string]any{"source": "keyboard"}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTurnContext, Name: "turn_context", Status: "ok", StartedAt: base,
			Attrs: map[string]any{"version": "v-fixture", "provider": "openai", "model": "gpt-5", "rules_hash": "abc1234567899999", "mode": "allow_write"}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventContext, Name: "context", Status: "ok", StartedAt: base,
			Attrs: map[string]any{"system": 1000, "tools": 2000, "environment": 300, "rules": 400, "memory_index": 100, "skills": 200,
				"input": 50, "est_tokens": 4000, "tools_count": 2, "tool_names": []string{"shell_exec", "file_read"},
				"skills_total": 1, "skills_listed": 1, "skills_named": 0, "skills_preloaded": 0}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventModel, Name: "gpt-x", Status: "error", StartedAt: base.Add(time.Second),
			DurationMs: 500, TTFTMs: 100, InputTokens: 100, OutputTokens: 20, CacheReadTokens: 10, CacheWriteTokens: 5,
			Error: "provider 500\nsecond line", Attrs: map[string]any{"model": "gpt-x", "attempt": 1, "cost_usd": 0.5}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventModel, Name: "gpt-x", Status: "ok", StartedAt: base.Add(2 * time.Second),
			DurationMs: 2600, InputTokens: 200, OutputTokens: 30, CacheReadTokens: 150,
			Attrs: map[string]any{"model": "gpt-x", "cost_usd": 0.25, "retries": 1, "retry_wait_ms": 2400, "retry_reason": "overloaded"}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTool, Name: "shell_exec", Status: "ok", StartedAt: base.Add(5 * time.Second),
			DurationMs: 3800, Attrs: map[string]any{"call_id": "call-1", "task_id": "t1", "arg": "go test ./...", "exit_code": 2, "approval": "user", "approval_wait_ms": 4100}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTool, Name: "agent", Status: "ok", StartedAt: base.Add(9 * time.Second),
			DurationMs: 41300, Attrs: map[string]any{"arg": "background=false description=find the callers prompt=trace who calls run",
				"call_id": "call-agent", "child_session_id": "sess_child1", "agent_type": "explore", "steps": 12, "tool_calls": 5,
				"input_tokens": 85000, "cache_read_tokens": 60000, "output_tokens": 3000, "cost_usd": 0.0123, "stop": "final"}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTool, Name: "agent", Status: "ok", StartedAt: base.Add(10 * time.Second),
			DurationMs: 6, Attrs: map[string]any{"arg": "background=true description=survey the deps prompt=survey them",
				"call_id": "call-agent2", "task_id": "t4", "background": true, "agent_type": "research"}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTask, Name: "t1", Status: "ok", StartedAt: base.Add(50 * time.Millisecond),
			DurationMs: 1200, Attrs: map[string]any{"arg": "go test ./... -count=1", "exit_code": 0, "bytes": 1200, "lines": 30}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTask, Name: "t2", Status: "ok", StartedAt: base.Add(100 * time.Millisecond),
			DurationMs: 30000, Attrs: map[string]any{"kind": "watch", "arg": "go vet ./... (every 30s and on changes of **/*.go)",
				"exit_code": 1, "runs": 5, "changes": 2, "progress": "run 5, last exit 1, 2 changes", "bytes": 800, "lines": 12}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTask, Name: "t3", Status: "ok", StartedAt: base.Add(2 * time.Second),
			DurationMs: 2100, Attrs: map[string]any{"kind": "hook", "arg": "Stop hook", "exit_code": 0, "bytes": 12, "lines": 2}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTask, Name: "t4", Status: "ok", StartedAt: base.Add(10 * time.Second),
			DurationMs: 20000, Attrs: map[string]any{"kind": "agent", "arg": "agent: survey the deps", "exit_code": 0,
				"steps": 7, "tool_calls": 3, "bytes": 900, "lines": 20}},
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventDenial, Name: "shell_exec", Status: "error", StartedAt: base.Add(6 * time.Second),
			Error: "denied by policy", Attrs: map[string]any{"call_id": "call-denied"}},
		{SessionID: fixtureSessionID, TurnID: "turn-2", Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: fixtureT[2], DurationMs: 1000, Attrs: map[string]any{"source": "send"}},
		{SessionID: fixtureSessionID, TurnID: "turn-2", Kind: store.EventModel, Name: "gpt-x", Status: "ok", StartedAt: fixtureT[2].Add(100 * time.Millisecond),
			DurationMs: 400, InputTokens: 50, OutputTokens: 30, Attrs: map[string]any{"model": "gpt-x", "cost_usd": 0.25}},
		{SessionID: fixtureSessionID, TurnID: "turn-2", Kind: store.EventTool, Name: "shell_exec", Status: "error", StartedAt: fixtureT[2].Add(time.Second),
			DurationMs: 200, Error: "tool reported an error result", Attrs: map[string]any{"call_id": "call-3", "arg": "go test"}},
		// Shell_exec that started the watch t2: carries task_id, like the old trace check.
		{SessionID: fixtureSessionID, TurnID: "turn-1", Kind: store.EventTool, Name: "shell_exec", Status: "ok", StartedAt: base.Add(100 * time.Millisecond),
			DurationMs: 15, Attrs: map[string]any{"call_id": "call-watch", "task_id": "t2", "arg": "command=go vet ./... every=30 watch_paths=**/*.go", "exit_code": 0}},
	}
	return events
}

// fixtureEntries builds the transcript entries of fixtureSessionID.
func fixtureEntries(t *testing.T) []store.NewEntry {
	t.Helper()
	msg := func(m agentcore.Message) json.RawMessage {
		raw, err := json.Marshal(m)
		assert.Require(t, assert.NoErr(t, err))
		return raw
	}
	big := fillBigContent()
	bigAssistant := strings.Repeat("a", 5000)
	base := fixtureT[0]
	return []store.NewEntry{
		{Type: store.EntryHandoff, JSON: json.RawMessage(`{"reason":"start"}`), CreatedAt: base},
		{TurnID: "turn-1", Type: store.EntryUser, JSON: msg(agentcore.Message{Role: "user", Content: "hello"}), CreatedAt: base},
		{TurnID: "turn-1", Type: store.EntryAssistant, JSON: msg(agentcore.Message{Role: "assistant", Content: "reply one", Reasoning: "先看代码"}), CreatedAt: base.Add(time.Second)},
		{TurnID: "turn-1", Type: store.EntryTool, JSON: msg(agentcore.Message{Role: "tool", Content: "ok",
			ToolResult: &agentcore.ToolResult{CallID: "call-1", Name: "shell_exec", Content: "ok"}}), CreatedAt: base.Add(2 * time.Second)},
		{TurnID: "turn-1", Type: store.EntryTool, JSON: msg(agentcore.Message{Role: "tool", Content: "sub result",
			ToolResult: &agentcore.ToolResult{CallID: "call-agent", Name: "agent", Content: "sub result"}}), CreatedAt: base.Add(3 * time.Second)},
		{TurnID: "turn-1", Type: store.EntryUser, CreatedAt: base.Add(1400 * time.Millisecond),
			JSON: msg(agentcore.Message{Role: "user", Content: "[background task notice] t1 ended", Metadata: map[string]any{"suga.task_notice": true}})},
		{TurnID: "turn-1", Type: store.EntryUser, CreatedAt: base.Add(1450 * time.Millisecond),
			JSON: msg(agentcore.Message{Role: "user", Content: "only change the README", Metadata: map[string]any{"suga.steer": true, "suga.source": "keyboard"}})},
		{TurnID: "turn-1", Type: store.EntryUser, CreatedAt: base.Add(1500 * time.Millisecond),
			JSON: msg(agentcore.Message{Role: "user", Content: "[background task notice] Background task updates: - t2 (watch) reports: run 5", Metadata: map[string]any{"suga.task_notice": true}})},
		{TurnID: "turn-2", Type: store.EntryUser, JSON: msg(agentcore.Message{Role: "user", Content: "second"}), CreatedAt: fixtureT[2]},
		{TurnID: "turn-2", Type: store.EntryTool, CreatedAt: fixtureT[2].Add(time.Second),
			JSON: msg(agentcore.Message{Role: "tool", Content: big,
				ToolResult: &agentcore.ToolResult{CallID: "call-3", Name: "shell_exec", Content: big, IsError: true}})},
		{TurnID: "turn-2", Type: store.EntryAssistant, JSON: msg(agentcore.Message{Role: "assistant", Content: bigAssistant}), CreatedAt: fixtureT[2].Add(2 * time.Second)},
		{TurnID: "turn-2", Type: store.EntryCompaction, CreatedAt: fixtureT[2].Add(3 * time.Second),
			JSON: json.RawMessage(`{"reason":"budget","summary":"保留摘要","context":{"system":"系统提示原文","tools":"工具定义原文"}}`)},
	}
}

// fixtureDeps is the Deps shared by the fixture HTTP servers.
func fixtureDeps(info fixtureStoreInfo, root string) Deps {
	return Deps{
		OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(info.dbPath) },
		Info: func(context.Context) (Info, error) {
			return Info{Version: "v-fixture", SugaHome: filepath.Join(root, "suga-home"), StartDir: info.projDir, Lang: "zh",
				Models: []string{"gpt-x", "gpt-y"}, DefaultModel: "gpt-x", Approvals: []string{"ask", "auto"}}, nil
		},
		Now:    func() time.Time { return fixtureT[0] },
		Logger: slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})),
	}
}

// fixtureServer is one real handler behind httptest, with helpers to call it
// with the loopback Host and Bearer token the middleware requires.
type fixtureServer struct {
	t   *testing.T
	s   *Server
	ts  *httptest.Server
	cli *http.Client
}

func startFixtureServer(t *testing.T, deps Deps) *fixtureServer {
	t.Helper()
	s, err := NewServer(context.Background(), deps, "127.0.0.1:0")
	assert.Require(t, assert.NoErr(t, err))
	ts := httptest.NewServer(s.handler())
	t.Cleanup(func() {
		ts.Close()
		_ = s.ln.Close()
		s.baseCancel()
		s.streamCancel()
	})
	return &fixtureServer{t: t, s: s, ts: ts, cli: &http.Client{Timeout: 10 * time.Second}}
}

func (f *fixtureServer) newRequest(ctx context.Context, method, path string, body any) *http.Request {
	f.t.Helper()
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		assert.Require(f.t, assert.NoErr(f.t, err))
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, f.ts.URL+path, rd)
	assert.Require(f.t, assert.NoErr(f.t, err))
	req.Host = "127.0.0.1:" + f.s.port
	req.Header.Set("Authorization", "Bearer "+f.s.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func (f *fixtureServer) do(method, path string, body any) (int, []byte) {
	f.t.Helper()
	resp, err := f.cli.Do(f.newRequest(context.Background(), method, path, body))
	assert.Require(f.t, assert.NoErr(f.t, err))
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	assert.Require(f.t, assert.NoErr(f.t, err))
	return resp.StatusCode, data
}

func (f *fixtureServer) getJSON(path string) any {
	f.t.Helper()
	status, data := f.do(http.MethodGet, path, nil)
	assert.Require(f.t, assert.Eq(f.t, http.StatusOK, status), "%s: %s", path, string(data))
	var out any
	assert.Require(f.t, assert.NoErr(f.t, json.Unmarshal(data, &out)), "%s: %s", path, string(data))
	return out
}

// buildFixtureReadAndStream builds api.json and stream.json from one store.
func buildFixtureReadAndStream(t *testing.T) (map[string]any, map[string]any) {
	t.Helper()
	dbDir := t.TempDir()
	root := testProjectRoot(dbDir)
	fixtureProjectRoot = root
	info := seedFixtureStore(t, root, filepath.Join(dbDir, "sessions.db"))
	fs := startFixtureServer(t, fixtureDeps(info, root))

	api := map[string]any{
		"info":           fs.getJSON("/api/info"),
		"projects":       fs.getJSON("/api/projects"),
		"sessions":       fs.getJSON("/api/sessions"),
		"session":        fs.getJSON("/api/sessions/" + fixtureSessionID),
		"entries":        fs.getJSON("/api/sessions/" + fixtureSessionID + "/entries"),
		"entry_detail":   fs.getJSON("/api/sessions/" + fixtureSessionID + "/entries/" + fmt.Sprint(info.bigSeq)),
		"entry_body":     fs.getJSON("/api/sessions/" + fixtureSessionID + "/entries/" + fmt.Sprint(info.bigSeq) + "/body"),
		"events":         fs.getJSON("/api/sessions/" + fixtureSessionID + "/events"),
		"event_detail":   fs.getJSON("/api/sessions/" + fixtureSessionID + "/events/6"),
		"timeline":       fs.getJSON("/api/sessions/" + fixtureSessionID + "/timeline"),
		"issues":         fs.getJSON("/api/sessions/" + fixtureSessionID + "/issues"),
		"trace":          fs.getJSON("/api/sessions/" + fixtureSessionID + "/trace"),
		"empty_session":  fs.getJSON("/api/sessions/" + fixtureEmptyID),
		"empty_entries":  fs.getJSON("/api/sessions/" + fixtureEmptyID + "/entries"),
		"empty_events":   fs.getJSON("/api/sessions/" + fixtureEmptyID + "/events"),
		"empty_timeline": fs.getJSON("/api/sessions/" + fixtureEmptyID + "/timeline"),
		"empty_issues":   fs.getJSON("/api/sessions/" + fixtureEmptyID + "/issues"),
		"empty_trace":    fs.getJSON("/api/sessions/" + fixtureEmptyID + "/trace"),
	}

	stream := buildFixtureStream(t, root, info)
	return api, stream
}

// fixtureFrame is one SSE frame of stream.json.
type fixtureFrame struct {
	Event string `json:"event"`
	ID    string `json:"id,omitempty"`
	Data  any    `json:"data"`
}

// buildFixtureStream drives a real stream handler over the fixture store and
// captures the stored backlog plus every in-memory frame kind.
func buildFixtureStream(t *testing.T, root string, info fixtureStoreInfo) map[string]any {
	t.Helper()
	fs := startFixtureServer(t, fixtureDeps(info, root))
	fe := newFrontend(slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})), fs.s.bcast)
	fe.bind(fixtureSessionID)
	// Delta frames flush on the next event so the frame order is deterministic.
	fe.every = time.Hour
	fs.s.frontOf = func(id string) *frontend {
		if id == fixtureSessionID {
			return fe
		}
		return nil
	}
	fs.s.pendingSessions = func() []string {
		if fe.HasPending() {
			return []string{fixtureSessionID}
		}
		return nil
	}
	fs.s.localHost = func(id string) (hostDTO, bool) {
		if id == fixtureSessionID {
			return hostDTO{Kind: HostWebSelf, PID: fixturePID, State: "idle", Deliverable: true}, true
		}
		return hostDTO{}, false
	}
	fs.s.streamTiming = streamTiming{Fast: time.Hour, Slow: time.Hour, Ping: time.Hour}

	// Seed the latest State snapshot before connecting so the first session
	// frame carries it; the broadcast has no subscriber yet.
	fe.State(host.State{Phase: host.PhaseIdle, Session: host.SessionInfo{
		ID: fixtureSessionID, Title: "Fix parser bug", Model: "gpt-x", Mode: "ask", Cwd: info.projDir,
	}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := fs.newRequest(ctx, http.MethodGet, "/api/sessions/"+fixtureSessionID+"/stream?since_seq=0&after_id=0", nil)
	resp, err := fs.cli.Do(req)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Eq(t, http.StatusOK, resp.StatusCode))
	defer resp.Body.Close()

	frames := make(chan fixtureFrame, 64)
	go func() {
		defer close(frames)
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 8<<20)
		var cur fixtureFrame
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if cur.Event != "" {
					frames <- cur
				}
				cur = fixtureFrame{}
			case strings.HasPrefix(line, "event: "):
				cur.Event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				cur.ID = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "data: "):
				raw := strings.TrimPrefix(line, "data: ")
				if err := json.Unmarshal([]byte(raw), &cur.Data); err != nil {
					cur.Data = raw
				}
			}
		}
	}()
	next := func(want ...string) fixtureFrame {
		t.Helper()
		select {
		case f, ok := <-frames:
			assert.Require(t, assert.True(t, ok), "stream closed")
			for _, w := range want {
				assert.Eq(t, w, f.Event)
			}
			return f
		case <-time.After(hangLimit):
			t.Fatalf("no stream frame (want %v)", want)
			return fixtureFrame{}
		}
	}

	out := []fixtureFrame{
		next("entries"),
		next("events"),
		next("session"),
	}

	// Deltas and live tool rows: reasoning text flushes when the kind changes,
	// the text flushes before the tool call.
	fe.Event(runEv("reasoning_delta", "m-fixture-1", "先看代码"))
	fe.Event(runEv("text_delta", "m-fixture-1", "正在修复解析器"))
	fe.Event(host.Event{Kind: host.EventRun, Run: personal.Event{Kind: "tool_call", CallID: "call-1", ToolName: "shell_exec", Text: `{"command":"go test ./..."}`}})
	out = append(out, next("delta"), next("delta"), next("tool"))
	fe.Event(host.Event{Kind: host.EventRun, Run: personal.Event{Kind: "tool_result", CallID: "call-1", ToolName: "shell_exec"}})
	out = append(out, normalizeToolFrame(next("tool")))

	// Turn input (normal and injected) and turn end.
	fe.Event(host.Event{Kind: host.EventTurnInput, TurnInput: &host.TurnInput{Text: "修复解析器", Source: host.SourceKeyboard, Merged: 1}})
	out = append(out, next("turn"))
	fe.Event(host.Event{Kind: host.EventTurnInput, TurnInput: &host.TurnInput{Text: "[来自 web] 继续", Source: host.Origin("send:web"), Injected: true, Merged: 2}})
	out = append(out, next("turn"))
	fe.Event(host.Event{Kind: host.EventTurnEnd, TurnEnd: &host.TurnEnd{Status: "completed", Summary: "完成"}})
	out = append(out, next("turn"))

	// State with a waiting question and every queue counter.
	fe.State(host.State{Phase: host.PhaseWaiting, Waiting: host.Waiting{ID: "q-1", CallID: "call-1"},
		Queue: host.Queue{Steer: 1, FollowUp: 2, Deliveries: 3, Held: 4}, Tasks: host.Tasks{Running: 1},
		Session: host.SessionInfo{ID: fixtureSessionID, Title: "Fix parser bug（新标题）", Model: "gpt-x", Mode: "ask", Cwd: info.projDir}})
	out = append(out, next("session"))

	// Notices: a status notice, a write failure, and returned steer texts.
	fe.Notice(host.Notice{Kind: host.NoticeTaskFinished, Args: map[string]any{"n": 1}})
	out = append(out, next("notice"))
	fe.Notice(host.Notice{Kind: host.NoticeRegisterFailed, Args: map[string]any{"error": "disk full"}})
	out = append(out, next("notice"))
	fe.returnSteers([]string{"别动 vendor", "先跑测试"})
	out = append(out, next("notice"))

	// Pending open/answered and open/cancelled frames. Ask runs in a goroutine
	// because it waits for the answer.
	type askRes struct {
		reply string
		err   error
	}
	q1 := fixtureQuestion1()
	ch1 := make(chan askRes, 1)
	go func() {
		reply, err := fe.Ask(context.Background(), q1)
		ch1 <- askRes{reply, err}
	}()
	out = append(out, next("pending"))
	assert.NoErr(t, fe.Answer("q-1", "allow_once"))
	out = append(out, next("pending"))
	select {
	case r := <-ch1:
		assert.NoErr(t, r.err)
		assert.Eq(t, "allow_once", r.reply)
	case <-time.After(hangLimit):
		t.Fatal("Ask did not return")
	}

	q2 := fixtureQuestion2()
	ctx2, cancel2 := context.WithCancel(context.Background())
	ch2 := make(chan askRes, 1)
	go func() {
		reply, err := fe.Ask(ctx2, q2)
		ch2 <- askRes{reply, err}
	}()
	out = append(out, next("pending"))
	cancel2()
	out = append(out, next("pending"))
	select {
	case r := <-ch2:
		assert.Eq(t, tools.ErrAskCancelled, r.err)
	case <-time.After(hangLimit):
		t.Fatal("Ask did not cancel")
	}

	cancel()
	return map[string]any{"frames": out}
}

func normalizeToolFrame(f fixtureFrame) fixtureFrame {
	m, ok := f.Data.(map[string]any)
	if !ok {
		return f
	}
	if m["status"] == "running" {
		delete(m, "duration_ms")
	} else {
		m["duration_ms"] = fixtureToolDurationMs
	}
	return f
}

func fixtureQuestion1() tools.Question {
	return tools.Question{ID: "q-1", CallID: "call-1", Kind: tools.QuestionToolApproval, Tool: "shell_exec",
		Details: []string{"go test ./...", "需要写权限"}, Prompt: "允许执行 go test ./...？", Source: "worker: demo",
		Options: []tools.Option{
			{Reply: "allow_once", Label: "approval.allow_once", Category: tools.OptionAllowOnce, Default: true},
			{Reply: "allow_always", Label: "approval.allow_always", Category: tools.OptionAllowAlways},
			{Reply: "reject_once", Label: "approval.reject_once", Category: tools.OptionRejectOnce},
			{Reply: "reject_always", Label: "approval.reject_always", Category: tools.OptionRejectAlways},
		}}
}

func fixtureQuestion2() tools.Question {
	return tools.Question{ID: "q-2", CallID: "call-2", Kind: tools.QuestionRulePersist, Tool: "shell_exec",
		Prompt: "这条规则写到哪里？", Source: "worker: demo",
		Options: []tools.Option{
			{Reply: "persist_project", Label: "persist.project", Category: tools.OptionChoice},
			{Reply: "persist_user", Label: "persist.user", Category: tools.OptionChoice},
			{Reply: "", Label: "persist.session", Category: tools.OptionChoice, Default: true},
		}}
}

// buildFixtureChat yields the chat endpoint response fixtures through the real
// handlers of a chat rig (scripted model, real host session table).
func buildFixtureChat(t *testing.T) map[string]any {
	t.Helper()
	out := map[string]any{}
	bodyOf := func(t *testing.T, resp apiResp, want int) map[string]any {
		t.Helper()
		assert.Require(t, assert.Eq(t, want, resp.status), string(resp.body))
		var m map[string]any
		assert.Require(t, assert.NoErr(t, json.Unmarshal(resp.body, &m)), string(resp.body))
		return m
	}

	t.Run("create session", func(t *testing.T) {
		c := newChatRig(t)
		resp := c.post("/api/sessions", map[string]any{"cwd": t.TempDir(), "text": "hello"})
		body := bodyOf(t, resp, http.StatusOK)
		assert.True(t, body["id"] != nil)
		body["id"] = fixtureNewSessionID // fix the random session id
		out["create_session"] = body
	})

	t.Run("messages started queued steered returned", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-chat-0001"
		seedChatFixtureSession(t, c, id)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")))
		out["message_started"] = bodyOf(t, c.message(id, "first", host.ModeFollowUp), http.StatusOK)
		<-entered
		out["message_queued"] = bodyOf(t, c.message(id, "later", host.ModeFollowUp), http.StatusOK)
		out["message_steered"] = bodyOf(t, c.message(id, "steer", host.ModeSteer), http.StatusOK)
		for i := 0; i < 24; i++ {
			resp := c.message(id, "more", host.ModeSteer)
			if resp.status != http.StatusOK {
				break
			}
			got := decodeJSON[sendResponse](t, resp.body)
			if got.Disposition == string(host.DispositionReturned) {
				out["message_returned"] = bodyOf(t, resp, http.StatusOK)
				break
			}
		}
		assert.True(t, out["message_returned"] != nil, "a full inbox returns the steer")
		close(release)
	})

	t.Run("answer pending", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-chat-0002"
		seedChatFixtureSession(t, c, id)
		c.script(func(ctx context.Context, _ *api.GenerateRequest) (*api.GenerateResult, error) {
			reply, err := c.asker.Ask(ctx, tools.Question{Kind: tools.QuestionToolApproval, Tool: "shell_exec", Prompt: "run?",
				Options: []tools.Option{{Reply: "y", Label: "approval.allow_once", Category: tools.OptionAllowOnce}, {Reply: "", Label: "approval.reject_once", Category: tools.OptionRejectOnce, Default: true}}})
			if err != nil {
				return nil, err
			}
			return &api.GenerateResult{Content: reply, FinishReason: api.FinishFinal}, nil
		})
		bodyOf(t, c.message(id, "go", host.ModeFollowUp), http.StatusOK)
		qid := ""
		c.waitFor("the question", func() bool {
			h := c.s.hosts.lookup(id)
			if h == nil || len(h.fe.Pending()) == 0 {
				return false
			}
			qid = h.fe.Pending()[0].QID
			return true
		})
		out["answer_pending"] = bodyOf(t, c.post("/api/sessions/"+id+"/pending/"+qid, map[string]any{"reply": "y"}), http.StatusOK)
	})

	t.Run("stop idle and active", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-chat-0003"
		seedChatFixtureSession(t, c, id)
		bodyOf(t, c.message(id, "idle", host.ModeFollowUp), http.StatusOK)
		c.waitIdle(id, 1)
		out["stop_idle"] = bodyOf(t, c.post("/api/sessions/"+id+"/stop", nil), http.StatusOK)
		entered, release := make(chan struct{}, 1), make(chan struct{})
		c.script(held(entered, release, say("r1")))
		bodyOf(t, c.message(id, "hold", host.ModeFollowUp), http.StatusOK)
		<-entered
		out["stop_stopped"] = bodyOf(t, c.post("/api/sessions/"+id+"/stop", nil), http.StatusOK)
		close(release)
	})

	t.Run("takeover", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-chat-0004"
		seedChatFixtureSession(t, c, id)
		out["takeover"] = bodyOf(t, c.post("/api/sessions/"+id+"/takeover", nil), http.StatusOK)
	})

	t.Run("delivery queued and steered", func(t *testing.T) {
		c := newChatRig(t)
		id := "s-deliver-0001"
		seedChatFixtureSession(t, c, id)
		startFakeHost(t, c.root, id, "chat", 3, answerOK)
		out["deliver_queued"] = bodyOf(t, c.message(id, "hello", host.ModeFollowUp), http.StatusOK)
		out["deliver_steered"] = bodyOf(t, c.message(id, "now", host.ModeSteer), http.StatusOK)
	})
	return out
}

func seedChatFixtureSession(t *testing.T, c *chatRig, id string) {
	t.Helper()
	err := c.repo.CreateSession(context.Background(), store.Session{
		ID: id, Title: "Chat fixture", Cwd: t.TempDir(), Status: store.SessionOpen,
		CreatedAt: fixtureT[0], UpdatedAt: fixtureT[0],
	})
	assert.Require(t, assert.NoErr(t, err))
}

// writeOrCompareFixture canonicalizes v and either writes it (-update) or
// requires the checked-in file to match byte for byte.
func writeOrCompareFixture(t *testing.T, name string, v any, root string) {
	t.Helper()
	data := canonicalFixtureJSON(t, v, root)
	path := filepath.Join(fixtureChdir, name)
	if *updateFixtures {
		assert.Require(t, assert.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o755)))
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, data, 0o600)))
		return
	}
	got, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture %s is missing: run go test ./internal/web -run TestFixture -update", name)
	}
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, string(data), string(got), "fixture %s differs from the generated output: run go test ./internal/web -run TestFixture -update", name)
}

// canonicalFixtureJSON normalizes a generated fixture: temp paths become
// <TMP>, path separators are /, version fields become <VERSION>, pids become a
// fixed value, random delivery message ids become a fixed id, and every JSON
// object is written with sorted keys.
func canonicalFixtureJSON(t *testing.T, v any, root string) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	assert.Require(t, assert.NoErr(t, err))
	var decoded any
	assert.Require(t, assert.NoErr(t, json.Unmarshal(raw, &decoded)))
	normalized := normalizeFixture(decoded, root)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	assert.Require(t, assert.NoErr(t, enc.Encode(normalized)))
	return buf.Bytes()
}

func normalizeFixture(v any, root string) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			nv := normalizeFixture(val, root)
			switch k {
			case "pid":
				if n, ok := nv.(float64); ok && n > 0 {
					nv = float64(fixturePID)
				}
			case "version":
				if s, ok := nv.(string); ok && s != "" {
					nv = "<VERSION>"
				}
			case "message_id":
				if s, ok := nv.(string); ok && fixtureHex32.MatchString(s) {
					nv = fixtureDeliveryID
				}
			}
			out[k] = nv
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeFixture(val, root)
		}
		return out
	case string:
		return normalizeFixtureString(x, root)
	default:
		return v
	}
}

func normalizeFixtureString(s, root string) string {
	if root != "" {
		rootSlash := filepath.ToSlash(root)
		for _, r := range []string{root, strings.ReplaceAll(root, `\`, `/`), rootSlash} {
			if r != "" {
				s = strings.ReplaceAll(s, r, "<TMP>")
			}
		}
	}
	if fixtureTimeRe.MatchString(s) && !strings.HasPrefix(s, fixtureFixedDatePrefix) {
		s = fixtureWallClockTime
	}
	return strings.ReplaceAll(s, `\`, `/`)
}

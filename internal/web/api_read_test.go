package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// Fixed clock of the read API fixture: every timestamp below is one of these
// so the DTO assertions do not depend on the machine clock.
var (
	apiNow = time.Date(2026, 12, 14, 10, 0, 0, 123456789, time.UTC)
	apiT   = []time.Time{
		apiNow,
		apiNow.Add(1 * time.Minute),
		apiNow.Add(2 * time.Minute),
		apiNow.Add(3 * time.Minute),
		apiNow.Add(4 * time.Minute),
		apiNow.Add(5 * time.Minute),
		apiNow.Add(6 * time.Minute),
	}
)

// startAPIServer starts a test server with the given deps (the shared test
// helper startServer uses fixed empty deps).
func startAPIServer(t *testing.T, deps Deps) *testServer {
	t.Helper()
	logs := &syncBuf{}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	s, err := NewServer(context.Background(), deps, "127.0.0.1:0")
	assert.Require(t, assert.NoErr(t, err))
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

type apiResp struct {
	status  int
	code    string
	message string
	body    []byte
}

// getAPI performs an authenticated GET against the live test server.
func getAPI(t *testing.T, ts *testServer, path string) apiResp {
	t.Helper()
	req, err := http.NewRequest("GET", "http://"+ts.ln.Addr().String()+path, nil)
	assert.Require(t, assert.NoErr(t, err))
	req.Header.Set("Authorization", "Bearer "+ts.token)
	resp, err := http.DefaultClient.Do(req)
	assert.Require(t, assert.NoErr(t, err))
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	assert.Require(t, assert.NoErr(t, err))
	out := apiResp{status: resp.StatusCode, body: body}
	var eb errorBody
	if json.Unmarshal(body, &eb) == nil {
		out.code, out.message = eb.Error.Code, eb.Error.Message
	}
	return out
}

func decodeJSON[T any](t *testing.T, body []byte) T {
	t.Helper()
	var out T
	assert.Require(t, assert.NoErr(t, json.Unmarshal(body, &out)), string(body))
	return out
}

func msgJSON(t *testing.T, m agentcore.Message) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(m)
	assert.Require(t, assert.NoErr(t, err))
	return raw
}

// apiFixture is the shared fixed store and server environment of TestAPIRead.
type apiFixture struct {
	root        string
	dbPath      string
	processRoot string
	projDir     string
	otherDir    string
	ts          *testServer
	bigContent  string
	seqs        map[string]int64 // entry seq by name in s-main-0001
	firstEvent  int64
	lastEvent   int64
}

func seedAPIStore(t *testing.T, f *apiFixture) {
	t.Helper()
	ctx := context.Background()
	rw, err := store.Open(f.dbPath)
	assert.Require(t, assert.NoErr(t, err))
	defer rw.Close()

	sessions := []store.Session{
		{ID: "s-main-0001", Title: "Fix parser bug", Cwd: f.projDir, Status: store.SessionOpen, CreatedAt: apiT[0], UpdatedAt: apiT[5],
			Meta: map[string]any{"short_name": "suga-k7", "model": "gpt-x", "origin": store.OriginChat}},
		{ID: "s-main-0002", Title: "Second session", Cwd: f.projDir + string(filepath.Separator), Status: store.SessionRunning, CreatedAt: apiT[1], UpdatedAt: apiT[6],
			Meta: map[string]any{"model": "gpt-x", "origin": store.OriginWeb}},
		{ID: "s-run-0001", Title: "Batch run", Cwd: f.otherDir, Status: store.SessionArchived, CreatedAt: apiT[0], UpdatedAt: apiT[4],
			Meta: map[string]any{"origin": store.OriginRun}},
		{ID: "s-child-0001", Title: "Sub agent", Cwd: f.projDir, Status: store.SessionOpen, CreatedAt: apiT[1], UpdatedAt: apiT[3],
			Meta: map[string]any{"kind": store.KindAgent, "parent_session_id": "s-main-0001", "origin": store.OriginAgent}},
		{ID: "s-old-0001", Title: "Old session", Cwd: f.otherDir, Status: store.SessionOpen, CreatedAt: apiT[0], UpdatedAt: apiT[2]},
		{ID: "s-idle-0001", Title: "Idle project session", Cwd: filepath.Join(f.root, "idle"), Status: store.SessionOpen, CreatedAt: apiT[0], UpdatedAt: apiT[1],
			Meta: map[string]any{"origin": store.OriginChat}},
	}
	for _, sess := range sessions {
		assert.Require(t, assert.NoErr(t, rw.CreateSession(ctx, sess)))
	}
	for _, turn := range []store.Turn{
		{ID: "turn-1", SessionID: "s-main-0001", Status: store.TurnCompleted, StartedAt: apiT[0], EndedAt: apiT[1]},
		{ID: "turn-2", SessionID: "s-main-0001", Status: store.TurnCompleted, StartedAt: apiT[2], EndedAt: apiT[3]},
	} {
		assert.Require(t, assert.NoErr(t, rw.CreateTurn(ctx, turn)))
	}

	// Events of s-main-0001: 2 error events (model, tool placeholder), 4 issues
	// (model failed, shell exit, tool failed, model retry).
	events := []store.Event{
		{SessionID: "s-main-0001", TurnID: "turn-1", Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: apiT[0], DurationMs: 1000, Attrs: map[string]any{"source": "keyboard"}},
		{SessionID: "s-main-0001", TurnID: "turn-1", Kind: store.EventModel, Name: "gpt-x", Status: "error", StartedAt: apiT[0].Add(time.Second),
			DurationMs: 500, TTFTMs: 100, InputTokens: 100, OutputTokens: 20, CacheReadTokens: 10, CacheWriteTokens: 5,
			Error: "provider 500\nsecond line", Attrs: map[string]any{"model": "gpt-x", "attempt": float64(1), "cost_usd": 0.5}},
		{SessionID: "s-main-0001", TurnID: "turn-1", Kind: store.EventTool, Name: "shell_exec", Status: "ok", StartedAt: apiT[0].Add(2 * time.Second),
			DurationMs: 300, Attrs: map[string]any{"exit_code": float64(2), "call_id": "call-1", "arg": "go test"}},
		{SessionID: "s-main-0001", TurnID: "turn-2", Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: apiT[2], Attrs: map[string]any{"source": "keyboard"}},
		{SessionID: "s-main-0001", TurnID: "turn-2", Kind: store.EventTool, Name: "shell_exec", Status: "error", StartedAt: apiT[3],
			DurationMs: 200, Error: "tool reported an error result", Attrs: map[string]any{"call_id": "call-3"}},
		{SessionID: "s-main-0001", TurnID: "turn-2", Kind: store.EventModel, Name: "gpt-x", Status: "ok", StartedAt: apiT[4],
			DurationMs: 400, InputTokens: 50, OutputTokens: 30,
			Attrs: map[string]any{"model": "gpt-x", "cost_usd": 0.25, "retries": float64(1), "retry_wait_ms": float64(100), "retry_reason": "5xx"}},
		{SessionID: "s-run-0001", Kind: store.EventTool, Name: "shell_exec", Status: "error", StartedAt: apiT[4], Error: "run boom"},
		{SessionID: "s-child-0001", TurnID: "child-turn", Kind: store.EventModel, Name: "gpt-x", Status: "ok", StartedAt: apiT[2],
			InputTokens: 10, OutputTokens: 5, Attrs: map[string]any{"model": "gpt-x", "cost_usd": 0.25}},
		{SessionID: "s-child-0001", TurnID: "child-turn", Kind: store.EventTool, Name: "shell_exec", Status: "error", StartedAt: apiT[3], Error: "child failed"},
	}
	for _, e := range events {
		appended, err := rw.AppendEvent(ctx, e)
		assert.Require(t, assert.NoErr(t, err))
		if f.firstEvent == 0 {
			f.firstEvent = appended.ID
		}
		f.lastEvent = appended.ID
	}

	// Entries of s-main-0001: handoff, two complete turns, one moved tool body
	// (call-3) and one assistant message over the 4KB preview cap.
	bigContent := "boom line\nmore\n" + strings.Repeat("x", 2000)
	f.bigContent = bigContent
	bigAssistant := strings.Repeat("a", 5000)
	appended, err := rw.AppendEntries(ctx, "s-main-0001",
		store.NewEntry{Type: store.EntryHandoff, JSON: json.RawMessage(`{"reason":"start"}`), CreatedAt: apiT[0]},
		store.NewEntry{TurnID: "turn-1", Type: store.EntryUser, JSON: msgJSON(t, agentcore.Message{Role: "user", Content: "hello"}), CreatedAt: apiT[0]},
		store.NewEntry{TurnID: "turn-1", Type: store.EntryAssistant, JSON: msgJSON(t, agentcore.Message{Role: "assistant", Content: "reply one"}), CreatedAt: apiT[0].Add(time.Second)},
		store.NewEntry{TurnID: "turn-1", Type: store.EntryTool, JSON: msgJSON(t, agentcore.Message{Role: "tool", Content: "ok",
			ToolResult: &agentcore.ToolResult{CallID: "call-1", Name: "shell_exec", Content: "ok"}}), CreatedAt: apiT[0].Add(2 * time.Second)},
		store.NewEntry{TurnID: "turn-2", Type: store.EntryUser, JSON: msgJSON(t, agentcore.Message{Role: "user", Content: "second"}), CreatedAt: apiT[2]},
		store.NewEntry{TurnID: "turn-2", Type: store.EntryTool, JSON: msgJSON(t, agentcore.Message{Role: "tool", Content: bigContent,
			ToolResult: &agentcore.ToolResult{CallID: "call-3", Name: "shell_exec", Content: bigContent, IsError: true}}), CreatedAt: apiT[3]},
		store.NewEntry{TurnID: "turn-2", Type: store.EntryAssistant, JSON: msgJSON(t, agentcore.Message{Role: "assistant", Content: bigAssistant}), CreatedAt: apiT[3].Add(time.Second)},
	)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Len(t, appended, 7))
	f.seqs = map[string]int64{
		"handoff": appended[0].Seq, "turn-1": appended[1].Seq, "call-1": appended[3].Seq,
		"turn-2": appended[4].Seq, "call-3": appended[5].Seq, "big-assistant": appended[6].Seq,
	}

	// Appending entries bumps sessions.updated_at to the clock; restore the fixed
	// timestamps so list ordering and cursors stay deterministic.
	for _, sess := range sessions {
		assert.Require(t, assert.NoErr(t, rw.UpdateSessionFields(ctx, store.Session{
			ID: sess.ID, Title: sess.Title, Cwd: sess.Cwd, Status: sess.Status, UpdatedAt: sess.UpdatedAt,
		})))
	}
}

// startHostRecords registers the process records of the fixture sessions and
// rewrites the sub-agent record to the Kind of an old version (empty).
func startHostRecords(t *testing.T, f *apiFixture) {
	t.Helper()
	for _, spec := range []struct {
		sessionID, kind string
	}{
		{"s-main-0001", process.KindChat},
		{"s-main-0002", process.KindWeb},
		{"s-run-0001", "acp"},
		{"s-child-0001", process.KindChat},
	} {
		slot := process.AllocSlot()
		srv, err := process.StartWith(f.processRoot, process.StartOptions{
			SessionID: spec.sessionID, Cwd: f.projDir, Kind: spec.kind, Slot: slot,
		})
		if err != nil {
			process.ReleaseSlot(slot)
			assert.Require(t, assert.NoErr(t, err))
		}
		t.Cleanup(func() { _ = srv.Close() })
	}
	// Make the sub-agent's record look like one from before Record.Kind existed.
	entries, err := os.ReadDir(f.processRoot)
	assert.Require(t, assert.NoErr(t, err))
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(f.processRoot, entry.Name())
		data, err := os.ReadFile(path)
		assert.Require(t, assert.NoErr(t, err))
		var rec process.Record
		assert.Require(t, assert.NoErr(t, json.Unmarshal(data, &rec)))
		if rec.SessionID != "s-child-0001" {
			continue
		}
		rec.Kind = ""
		updated, err := json.Marshal(rec)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, updated, 0o600)))
	}
}

// newAPIFixture builds the fixed store, process records and server.
func newAPIFixture(t *testing.T) *apiFixture {
	t.Helper()
	dbDir := t.TempDir()
	f := &apiFixture{
		root:        testProjectRoot(dbDir),
		dbPath:      filepath.Join(dbDir, "sessions.db"),
		processRoot: filepath.Join(t.TempDir(), "run"),
	}
	f.projDir = filepath.Join(f.root, "proj")
	f.otherDir = filepath.Join(f.root, "other")
	seedAPIStore(t, f)
	startHostRecords(t, f)
	ts := startAPIServer(t, Deps{
		OpenStore: func() (*store.Store, error) {
			if _, err := os.Stat(f.dbPath); errors.Is(err, os.ErrNotExist) {
				return nil, ErrNoStore
			}
			return store.OpenReadOnly(f.dbPath)
		},
		ProcessRoot: f.processRoot,
		Info: func(context.Context) (Info, error) {
			return Info{Version: "v-test", SugaHome: "/tmp/suga-home", StartDir: f.projDir, Lang: "zh",
				Models: []string{"gpt-x"}, DefaultModel: "gpt-x", Approvals: []string{"ask", "auto"}}, nil
		},
		Env: func(_ context.Context, cwd string) (any, error) {
			return map[string]any{"cwd": cwd, "marker": "env"}, nil
		},
		Now: func() time.Time { return apiNow },
	})
	f.ts = ts
	return f
}

// TestAPIRead covers every read endpoint of T06 through the real HTTP handler.
func TestAPIRead(t *testing.T) {
	f := newAPIFixture(t)

	t.Run("info", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/info")
		assert.Eq(t, 200, resp.status)
		info := decodeJSON[Info](t, resp.body)
		assert.Eq(t, "v-test", info.Version)
		assert.Eq(t, f.projDir, info.StartDir)
		assert.Eq(t, []string{"gpt-x"}, info.Models)
	})

	t.Run("projects aggregate by SameDir and exclude agents", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/projects")
		assert.Eq(t, 200, resp.status)
		got := decodeJSON[projectsResponse](t, resp.body)
		assert.Len(t, got.Projects, 3)
		assert.Eq(t, personal.NormalizeDir(f.projDir), got.Projects[0].Cwd)
		assert.Eq(t, 2, got.Projects[0].SessionCount) // sub-agent excluded
		assert.True(t, got.Projects[0].Running)
		assert.Eq(t, apiT[6].UnixNano(), got.Projects[0].UpdatedAt.UnixNano())
		assert.Eq(t, personal.NormalizeDir(f.otherDir), got.Projects[1].Cwd)
		assert.Eq(t, 2, got.Projects[1].SessionCount)
		assert.True(t, got.Projects[1].Running)
		assert.Eq(t, filepath.Join(f.root, "idle"), got.Projects[2].Cwd)
		assert.Eq(t, 1, got.Projects[2].SessionCount)
		assert.False(t, got.Projects[2].Running)
	})

	t.Run("sessions list, hosts, children and error counts", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions")
		assert.Eq(t, 200, resp.status)
		got := decodeJSON[sessionsResponse](t, resp.body)
		ids := itemIDs(got.Sessions)
		assert.Eq(t, []string{"s-main-0002", "s-main-0001", "s-run-0001", "s-old-0001", "s-idle-0001"}, ids)
		assert.Eq(t, "", got.NextBefore)

		byID := itemsByID(got.Sessions)
		main1 := byID["s-main-0001"]
		assert.Eq(t, "suga-k7", main1.ShortName)
		assert.Eq(t, "chat", main1.Host.Kind)
		assert.True(t, main1.Host.PID > 0)
		assert.Eq(t, "idle", main1.Host.State)
		assert.True(t, main1.Host.Deliverable)
		assert.True(t, main1.Host.Takeoverable)
		assert.Eq(t, 1, main1.Children)
		assert.Eq(t, 2, main1.ErrorCount)

		main2 := byID["s-main-0002"]
		assert.Eq(t, "web_other", main2.Host.Kind)
		assert.True(t, main2.Host.Takeoverable)
		assert.Eq(t, store.OriginWeb, main2.Origin)

		run := byID["s-run-0001"]
		assert.Eq(t, "acp", run.Host.Kind)
		assert.True(t, run.Host.Deliverable)
		assert.False(t, run.Host.Takeoverable)
		assert.Eq(t, 1, run.ErrorCount)

		idle := byID["s-idle-0001"]
		assert.Eq(t, "none", idle.Host.Kind)
		assert.False(t, idle.Host.Deliverable)
		assert.Eq(t, 0, idle.ErrorCount)

		old := byID["s-old-0001"]
		assert.Eq(t, "none", old.Host.Kind)
	})

	t.Run("empty record Kind counts as chat", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions?agents=1")
		assert.Eq(t, 200, resp.status)
		got := decodeJSON[sessionsResponse](t, resp.body)
		child := itemsByID(got.Sessions)["s-child-0001"]
		assert.Eq(t, "s-main-0001", child.Parent)
		assert.Eq(t, "chat", child.Host.Kind)
		assert.True(t, child.Host.PID > 0)
		assert.True(t, child.Host.Takeoverable)
	})

	t.Run("sessions filters", func(t *testing.T) {
		idsFor := func(query string) []string {
			resp := getAPI(t, f.ts, "/api/sessions?"+query)
			assert.Eq(t, 200, resp.status, "%s: %s", query, resp.message)
			return itemIDs(decodeJSON[sessionsResponse](t, resp.body).Sessions)
		}
		assert.Eq(t, []string{"s-main-0001"}, idsFor("q="+url.QueryEscape("parser")))
		assert.Eq(t, []string{"s-main-0001"}, idsFor("q=SUGA-K7"))
		assert.Eq(t, []string{"s-main-0002", "s-main-0001"}, idsFor("q=s-main-0"))
		assert.Eq(t, []string{"s-main-0002"}, idsFor("origin=web"))
		assert.Eq(t, []string{"s-main-0001", "s-old-0001", "s-idle-0001"}, idsFor("origin=chat"))
		assert.Eq(t, []string{"s-run-0001"}, idsFor("status=archived"))
		assert.Eq(t, []string{"s-main-0002", "s-main-0001"}, idsFor("cwd="+url.QueryEscape(f.projDir+string(filepath.Separator))))
		assert.Eq(t, []string{"s-main-0001", "s-run-0001"}, idsFor("errors=1"))
	})

	t.Run("sessions include agents with agents=1", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions?agents=1")
		assert.Eq(t, 200, resp.status)
		ids := itemIDs(decodeJSON[sessionsResponse](t, resp.body).Sessions)
		assert.Eq(t, 6, len(ids))
		assert.True(t, contains(ids, "s-child-0001"))
	})

	t.Run("sessions pagination cursor walks to the end", func(t *testing.T) {
		var got []string
		before := ""
		pages := 0
		for {
			path := "/api/sessions?limit=2"
			if before != "" {
				path += "&before=" + url.QueryEscape(before)
			}
			resp := getAPI(t, f.ts, path)
			assert.Eq(t, 200, resp.status)
			page := decodeJSON[sessionsResponse](t, resp.body)
			pages++
			got = append(got, itemIDs(page.Sessions)...)
			if page.NextBefore == "" {
				break
			}
			before = page.NextBefore
		}
		assert.Eq(t, 3, pages)
		assert.Eq(t, []string{"s-main-0002", "s-main-0001", "s-run-0001", "s-old-0001", "s-idle-0001"}, got)
	})

	t.Run("sessions bad parameters are 400", func(t *testing.T) {
		for _, path := range []string{"/api/sessions?limit=abc", "/api/sessions?limit=0", "/api/sessions?before=nope", "/api/sessions?before=notatime|x"} {
			resp := getAPI(t, f.ts, path)
			assert.Eq(t, 400, resp.status, path)
			assert.Eq(t, codeBadRequest, resp.code, path)
		}
	})

	t.Run("session header", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001")
		assert.Eq(t, 200, resp.status)
		h := decodeJSON[sessionHeaderDTO](t, resp.body)
		assert.Eq(t, "Fix parser bug", h.Title)
		assert.Eq(t, store.OriginChat, h.Origin)
		assert.Eq(t, "suga-k7", h.ShortName)
		assert.Eq(t, "gpt-x", h.Model)
		assert.Eq(t, 2, h.Turns)
		assert.Eq(t, int64(3), h.Usage.Calls) // parent + child model events
		assert.Eq(t, int64(160), h.Usage.InputTokens)
		assert.Eq(t, int64(55), h.Usage.OutputTokens)
		assert.Eq(t, int64(10), h.Usage.CacheReadTokens)
		assert.Eq(t, int64(5), h.Usage.CacheWriteTokens)
		assert.Eq(t, 0.75+0.25, h.Usage.CostUSD) // e2 0.5 + e6 0.25 + child 0.25
		assert.Eq(t, 4, h.IssueCount)            // 2 error events but 4 issues
		assert.Eq(t, "chat", h.Host.Kind)

		unknown := getAPI(t, f.ts, "/api/sessions/no-such-session")
		assert.Eq(t, 404, unknown.status)
		assert.Eq(t, codeNotFound, unknown.code)
	})

	t.Run("entries paging never cuts a turn and reaches the start", func(t *testing.T) {
		// Page size one turn: turn-2, then turn-1, then the opening handoff.
		paths := []string{
			"/api/sessions/s-main-0001/entries?turns=1",
			"/api/sessions/s-main-0001/entries?turns=1&before_seq=" + itoa(f.seqs["turn-2"]),
			"/api/sessions/s-main-0001/entries?turns=1&before_seq=" + itoa(f.seqs["turn-1"]),
		}
		wantSeqs := [][]int64{
			{f.seqs["turn-2"], f.seqs["call-3"], f.seqs["big-assistant"]},
			{f.seqs["turn-1"], f.seqs["turn-1"] + 1, f.seqs["call-1"]},
			{f.seqs["handoff"]},
		}
		wantNext := []int64{f.seqs["turn-2"], f.seqs["turn-1"], 0}
		for i, path := range paths {
			resp := getAPI(t, f.ts, path)
			assert.Eq(t, 200, resp.status, path)
			page := decodeJSON[entriesResponse](t, resp.body)
			got := make([]int64, 0, len(page.Entries))
			for _, e := range page.Entries {
				got = append(got, e.Seq)
			}
			assert.Eq(t, wantSeqs[i], got, path)
			assert.Eq(t, wantNext[i], page.NextBeforeSeq, path)
		}
	})

	t.Run("entries truncate 4KB and stubs carry full_len", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries?since_seq="+itoa(f.seqs["turn-1"]+2))
		assert.Eq(t, 200, resp.status)
		page := decodeJSON[entriesResponse](t, resp.body)
		bySeq := map[int64]entryDTO{}
		for _, e := range page.Entries {
			bySeq[e.Seq] = e
		}
		big := bySeq[f.seqs["big-assistant"]]
		assert.True(t, big.Truncated)
		assert.Eq(t, entryTextCap, len(big.Content))
		assert.Eq(t, 0, int(big.FullLen))

		stub := bySeq[f.seqs["call-3"]]
		assert.True(t, stub.Truncated, "a stub is never the whole text")
		assert.True(t, stub.FullLen > int64(len(f.bigContent)), "full_len is the moved entry JSON size, got %d", stub.FullLen)
		assert.Eq(t, "call-3", stub.CallID)
	})

	t.Run("entry detail returns one hydrated entry capped at 64KB", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries/"+itoa(f.seqs["call-3"]))
		assert.Eq(t, 200, resp.status)
		detail := decodeJSON[entryDTO](t, resp.body)
		assert.Eq(t, f.seqs["call-3"], detail.Seq)
		assert.Eq(t, "call-3", detail.CallID)
		assert.Eq(t, f.bigContent, detail.Content)
		assert.True(t, detail.IsError)
		assert.False(t, detail.Truncated)
	})

	t.Run("entry detail errors", func(t *testing.T) {
		missing := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries/999")
		assert.Eq(t, 404, missing.status)
		assert.Eq(t, codeNotFound, missing.code)
		bad := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries/abc")
		assert.Eq(t, 400, bad.status)
		assert.Eq(t, codeBadRequest, bad.code)
	})

	t.Run("entry body returns the full text and caps at 4MB", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries/"+itoa(f.seqs["call-3"])+"/body")
		assert.Eq(t, 200, resp.status)
		body := decodeJSON[entryDTO](t, resp.body)
		assert.Eq(t, f.bigContent, body.Content)
		assert.False(t, body.Truncated)
		assert.True(t, body.IsError)
		assert.Eq(t, "call-3", body.CallID)
		assert.Eq(t, 0, int(body.FullLen))
	})

	t.Run("entry body caps at 4MB and list stub carries the size", func(t *testing.T) {
		bigPath := filepath.Join(t.TempDir(), "sessions.db")
		rw, err := store.Open(bigPath)
		assert.Require(t, assert.NoErr(t, err))
		ctx := context.Background()
		assert.Require(t, assert.NoErr(t, rw.CreateSession(ctx, store.Session{ID: "s-big-0001", Title: "Big", Cwd: t.TempDir()})))
		big := strings.Repeat("b", entryBodyCap+100)
		_, err = rw.AppendEntries(ctx, "s-big-0001", store.NewEntry{TurnID: "big-turn", Type: store.EntryTool,
			JSON: msgJSON(t, agentcore.Message{Role: "tool", Content: big,
				ToolResult: &agentcore.ToolResult{CallID: "call-big", Name: "shell_exec", Content: big}})})
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.NoErr(t, rw.Close()))
		ts := startAPIServer(t, Deps{
			OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(bigPath) },
		})
		bigResp := getAPI(t, ts, "/api/sessions/s-big-0001/entries/1/body")
		assert.Eq(t, 200, bigResp.status)
		body := decodeJSON[entryDTO](t, bigResp.body)
		assert.True(t, body.Truncated)
		assert.Eq(t, entryBodyCap, len(body.Content))

		detailResp := getAPI(t, ts, "/api/sessions/s-big-0001/entries/1")
		assert.Eq(t, 200, detailResp.status)
		detail := decodeJSON[entryDTO](t, detailResp.body)
		assert.True(t, detail.Truncated)
		assert.Eq(t, entryDetailCap, len(detail.Content))

		listResp := getAPI(t, ts, "/api/sessions/s-big-0001/entries")
		assert.Eq(t, 200, listResp.status)
		list := decodeJSON[entriesResponse](t, listResp.body)
		assert.Require(t, assert.Len(t, list.Entries, 1))
		assert.True(t, list.Entries[0].FullLen > entryBodyCap)
	})

	t.Run("entry body errors", func(t *testing.T) {
		missing := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries/999/body")
		assert.Eq(t, 404, missing.status)
		assert.Eq(t, codeNotFound, missing.code)
		bad := getAPI(t, f.ts, "/api/sessions/s-main-0001/entries/abc/body")
		assert.Eq(t, 400, bad.status)
		assert.Eq(t, codeBadRequest, bad.code)
	})

	t.Run("event detail returns linked entries without the full trace", func(t *testing.T) {
		call1Event := f.firstEvent + 2
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/events/"+itoa(call1Event))
		assert.Eq(t, 200, resp.status, string(resp.body))
		detail := decodeJSON[eventDetailDTO](t, resp.body)
		assert.Eq(t, call1Event, detail.ID)
		assert.Eq(t, store.EventTool, detail.Kind)
		assert.Eq(t, []int64{f.seqs["call-1"]}, detail.Entries)

		modelEvent := f.firstEvent + 5
		modelResp := getAPI(t, f.ts, "/api/sessions/s-main-0001/events/"+itoa(modelEvent))
		assert.Eq(t, 200, modelResp.status, string(modelResp.body))
		modelDetail := decodeJSON[eventDetailDTO](t, modelResp.body)
		assert.Eq(t, []int64{f.seqs["big-assistant"]}, modelDetail.Entries)

		for _, tc := range []struct {
			path string
			want int
		}{
			{"/api/sessions/s-main-0001/events/999", 404},
			{"/api/sessions/s-run-0001/events/" + itoa(call1Event), 404},
			{"/api/sessions/s-main-0001/events/abc", 400},
		} {
			resp := getAPI(t, f.ts, tc.path)
			assert.Eq(t, tc.want, resp.status, tc.path)
		}
	})

	t.Run("event detail task links find the task and its last launcher", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "sessions.db")
		rw, err := store.Open(dbPath)
		assert.Require(t, assert.NoErr(t, err))
		ctx := context.Background()
		assert.Require(t, assert.NoErr(t, rw.CreateSession(ctx, store.Session{ID: "s-task-0001", Title: "Task", Cwd: t.TempDir()})))
		launcher, err := rw.AppendEvent(ctx, store.Event{SessionID: "s-task-0001", TurnID: "turn-1", Kind: store.EventTool,
			Name: "shell_exec", Status: "ok", StartedAt: apiT[0], Attrs: map[string]any{"call_id": "call-task", "task_id": "t1"}})
		assert.Require(t, assert.NoErr(t, err))
		taskEvent, err := rw.AppendEvent(ctx, store.Event{SessionID: "s-task-0001", TurnID: "turn-1", Kind: store.EventTask,
			Name: "t1", Status: "ok", StartedAt: apiT[1]})
		assert.Require(t, assert.NoErr(t, err))
		laterLauncher, err := rw.AppendEvent(ctx, store.Event{SessionID: "s-task-0001", TurnID: "turn-1", Kind: store.EventTool,
			Name: "shell_exec", Status: "ok", StartedAt: apiT[2], Attrs: map[string]any{"task_id": "t1"}})
		assert.Require(t, assert.NoErr(t, err))
		entries, err := rw.AppendEntries(ctx, "s-task-0001", store.NewEntry{TurnID: "turn-1", Type: store.EntryTool,
			JSON: msgJSON(t, agentcore.Message{Role: "tool", Content: "ok",
				ToolResult: &agentcore.ToolResult{CallID: "call-task", Name: "shell_exec", Content: "ok"}})})
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.NoErr(t, rw.Close()))
		ts := startAPIServer(t, Deps{
			OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(dbPath) },
		})

		resp := getAPI(t, ts, "/api/sessions/s-task-0001/events/"+itoa(launcher.ID))
		assert.Eq(t, 200, resp.status, string(resp.body))
		detail := decodeJSON[eventDetailDTO](t, resp.body)
		assert.Eq(t, taskEvent.ID, detail.TaskEventID)
		assert.Eq(t, []int64{entries[0].Seq}, detail.Entries)

		resp = getAPI(t, ts, "/api/sessions/s-task-0001/events/"+itoa(taskEvent.ID))
		assert.Eq(t, 200, resp.status, string(resp.body))
		detail = decodeJSON[eventDetailDTO](t, resp.body)
		assert.Eq(t, laterLauncher.ID, detail.LauncherID)
	})

	t.Run("events after_id and with_agents", func(t *testing.T) {
		all := decodeJSON[eventsResponse](t, getAPI(t, f.ts, "/api/sessions/s-main-0001/events").body)
		assert.Eq(t, 6, len(all.Events))
		assert.Eq(t, store.EventTurn, all.Events[0].Kind)
		assert.Eq(t, "provider 500\nsecond line", all.Events[1].Error)
		assert.Eq(t, 500, int(all.Events[1].DurationMs))

		after := decodeJSON[eventsResponse](t, getAPI(t, f.ts, "/api/sessions/s-run-0001/events?after_id="+itoa(f.firstEvent)).body)
		assert.Len(t, after.Events, 1)
		assert.Eq(t, "run boom", after.Events[0].Error)
		assert.True(t, after.Events[0].ID > f.firstEvent)

		withAgents := decodeJSON[eventsResponse](t, getAPI(t, f.ts, "/api/sessions/s-main-0001/events?with_agents=1").body)
		assert.Len(t, withAgents.Events, 8)
		foundChild := false
		for _, e := range withAgents.Events {
			if e.SessionID == "s-child-0001" {
				foundChild = true
			}
		}
		assert.True(t, foundChild)

		for _, path := range []string{"/api/sessions/s-main-0001/events?after_id=abc", "/api/sessions/no-such/events"} {
			resp := getAPI(t, f.ts, path)
			if strings.Contains(path, "no-such") {
				assert.Eq(t, 404, resp.status, path)
			} else {
				assert.Eq(t, 400, resp.status, path)
			}
		}
	})

	t.Run("timeline rows and summary", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/timeline")
		assert.Eq(t, 200, resp.status)
		tl := decodeJSON[timelineResponse](t, resp.body)
		kinds := map[personal.TraceTimelineKind]int{}
		for _, row := range tl.Rows {
			kinds[row.Kind]++
		}
		assert.Eq(t, 2, kinds[personal.TraceTimelineTurn])
		assert.True(t, kinds[personal.TraceTimelineModel] >= 1)
		assert.True(t, kinds[personal.TraceTimelineTool] >= 1)
		assert.Eq(t, 2, tl.Summary.Turns)
		assert.Eq(t, 1, tl.Summary.ModelErrors)
		assert.Eq(t, 1, tl.Summary.ToolErrors)
		assert.Eq(t, 0.75, tl.Summary.CostUSD)

		withAgents := decodeJSON[timelineResponse](t, getAPI(t, f.ts, "/api/sessions/s-main-0001/timeline?with_agents=1").body)
		assert.True(t, len(withAgents.Rows) > len(tl.Rows))
	})

	t.Run("issues list with counts and with_agents", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/issues")
		assert.Eq(t, 200, resp.status)
		report := decodeJSON[personal.IssueReport](t, resp.body)
		assert.Eq(t, 4, report.Total)
		assert.Eq(t, 1, report.Counts[personal.IssueModelFailed])
		assert.Eq(t, 1, report.Counts[personal.IssueModelRetry])
		assert.Eq(t, 1, report.Counts[personal.IssueShellExit])
		assert.Eq(t, 1, report.Counts[personal.IssueToolFailed])
		var toolIssue *personal.Issue
		for i := range report.Issues {
			if report.Issues[i].Category == personal.IssueToolFailed {
				toolIssue = &report.Issues[i]
			}
		}
		assert.Require(t, assert.True(t, toolIssue != nil))
		assert.Eq(t, "boom line", toolIssue.FirstLine)
		assert.Eq(t, "shell_exec", toolIssue.Object)

		withAgents := decodeJSON[personal.IssueReport](t, getAPI(t, f.ts, "/api/sessions/s-main-0001/issues?with_agents=1").body)
		assert.Eq(t, 5, withAgents.Total)
		assert.Eq(t, 2, withAgents.Counts[personal.IssueToolFailed])

		unknown := getAPI(t, f.ts, "/api/sessions/no-such/issues")
		assert.Eq(t, 404, unknown.status)
	})

	t.Run("trace view and incremental query", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/trace")
		assert.Eq(t, 200, resp.status)
		view := decodeJSON[personal.TraceView](t, resp.body)
		assert.Eq(t, "s-main-0001", view.Session.ID)
		assert.Eq(t, 6, len(view.Events))
		assert.Eq(t, 7, len(view.Entries))
		assert.False(t, view.Delta)

		delta := decodeJSON[personal.TraceView](t, getAPI(t, f.ts,
			"/api/sessions/s-main-0001/trace?since_seq="+itoa(f.seqs["big-assistant"])+"&since_event="+itoa(f.lastEvent)).body)
		assert.True(t, delta.Delta)
		assert.Len(t, delta.Events, 0)
		assert.Len(t, delta.Entries, 0)

		partial := decodeJSON[personal.TraceView](t, getAPI(t, f.ts, "/api/sessions/s-run-0001/trace?since_event="+itoa(f.firstEvent)).body)
		assert.True(t, partial.Delta)

		bad := getAPI(t, f.ts, "/api/sessions/s-main-0001/trace?since_seq=abc")
		assert.Eq(t, 400, bad.status)
	})

	t.Run("env uses the session cwd", func(t *testing.T) {
		resp := getAPI(t, f.ts, "/api/sessions/s-main-0001/env")
		assert.Eq(t, 200, resp.status)
		got := decodeJSON[map[string]any](t, resp.body)
		assert.Eq(t, f.projDir, got["cwd"])
		assert.Eq(t, "env", got["marker"])

		unknown := getAPI(t, f.ts, "/api/sessions/no-such/env")
		assert.Eq(t, 404, unknown.status)
	})

	t.Run("fresh install has empty lists and 404 sessions", func(t *testing.T) {
		ts := startAPIServer(t, Deps{
			OpenStore: func() (*store.Store, error) { return nil, ErrNoStore },
			Info:      func(context.Context) (Info, error) { return Info{}, nil },
		})
		projects := decodeJSON[projectsResponse](t, getAPI(t, ts, "/api/projects").body)
		assert.Len(t, projects.Projects, 0)
		sessions := decodeJSON[sessionsResponse](t, getAPI(t, ts, "/api/sessions").body)
		assert.Len(t, sessions.Sessions, 0)
		for _, path := range []string{"/api/sessions/any", "/api/sessions/any/entries", "/api/sessions/any/events", "/api/sessions/any/issues", "/api/sessions/any/timeline", "/api/sessions/any/trace", "/api/sessions/any/env"} {
			resp := getAPI(t, ts, path)
			assert.Eq(t, 404, resp.status, path)
			assert.Eq(t, codeNotFound, resp.code, path)
		}
	})

	t.Run("existing but uninitialized store is a 500 with the raw error", func(t *testing.T) {
		badPath := filepath.Join(t.TempDir(), "sessions.db")
		assert.Require(t, assert.NoErr(t, os.WriteFile(badPath, nil, 0o600)))
		ts := startAPIServer(t, Deps{
			OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(badPath) },
		})
		resp := getAPI(t, ts, "/api/sessions")
		assert.Eq(t, 500, resp.status)
		assert.Eq(t, codeInternal, resp.code)
		assert.StrContains(t, resp.message, "not initialized")
	})

	t.Run("env loader failure is a 500 with the raw error", func(t *testing.T) {
		ts := startAPIServer(t, Deps{
			OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(f.dbPath) },
			Env: func(context.Context, string) (any, error) {
				return nil, errors.New("env exploded")
			},
		})
		resp := getAPI(t, ts, "/api/sessions/s-main-0001/env")
		assert.Eq(t, 500, resp.status)
		assert.Eq(t, codeInternal, resp.code)
		assert.Eq(t, "env exploded", resp.message)
	})
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}

func itemIDs(items []sessionItemDTO) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func itemsByID(items []sessionItemDTO) map[string]sessionItemDTO {
	out := make(map[string]sessionItemDTO, len(items))
	for _, it := range items {
		out[it.ID] = it
	}
	return out
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

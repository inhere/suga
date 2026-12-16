package web

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// newListServer seeds a store with the given sessions and serves it. The
// returned server's OpenStore opens the file read-only like `suga web` does.
func newListServer(t *testing.T, sessions []store.Session, events []store.Event) *testServer {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "sessions.db")
	rw, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))
	for _, sess := range sessions {
		assert.Require(t, assert.NoErr(t, rw.CreateSession(ctx, sess)))
	}
	for _, e := range events {
		_, err := rw.AppendEvent(ctx, e)
		assert.Require(t, assert.NoErr(t, err))
	}
	assert.Require(t, assert.NoErr(t, rw.Close()))
	return startAPIServer(t, Deps{OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(dbPath) }})
}

func projectsOf(t *testing.T, ts *testServer, query string) []projectDTO {
	t.Helper()
	resp := getAPI(t, ts, "/api/projects"+query)
	assert.Require(t, assert.Eq(t, 200, resp.status), string(resp.body))
	return decodeJSON[projectsResponse](t, resp.body).Projects
}

func sessionsOf(t *testing.T, ts *testServer, query string) sessionsResponse {
	t.Helper()
	resp := getAPI(t, ts, "/api/sessions"+query)
	assert.Require(t, assert.Eq(t, 200, resp.status), string(resp.body))
	return decodeJSON[sessionsResponse](t, resp.body)
}

func sessionIDsOf(r sessionsResponse) []string {
	out := []string{}
	for _, s := range r.Sessions {
		out = append(out, s.ID)
	}
	return out
}

// testProjectRoot supplies synthetic cwd paths outside the real test database's
// temp directory. On Unix that directory is usually under /tmp, which is hidden
// from projects just like a workspace's nested tmp directories.
func testProjectRoot(tempDir string) string {
	return filepath.Join(filepath.VolumeName(tempDir)+string(filepath.Separator), "suga-test-projects")
}

func TestProjectsExcludeTransientDirs(t *testing.T) {
	root := testProjectRoot(t.TempDir())
	now := time.Now().UTC()
	paths := map[string]string{
		"project":       filepath.Join(root, "project"),
		"tmp-like":      filepath.Join(root, "project", "tmp-tools"),
		"worktree-like": filepath.Join(root, "project", ".worktrees-backup"),
		"tmp":           filepath.Join(root, "project", "tmp"),
		"tmp-nested":    filepath.Join(root, "project", "tmp", "scratch"),
		"worktree":      filepath.Join(root, "project", ".worktree", "legacy"),
		"worktrees":     filepath.Join(root, "project", ".worktrees", "feature"),
	}
	if runtime.GOOS == "windows" {
		paths["tmp-uppercase"] = filepath.Join(root, "project", "TMP", "scratch")
	}
	var sessions []store.Session
	for id, cwd := range paths {
		sessions = append(sessions, store.Session{
			ID: id, Cwd: cwd, Status: store.SessionOpen, CreatedAt: now, UpdatedAt: now,
		})
	}
	ts := newListServer(t, sessions, nil)

	t.Run("only ordinary directories are suggested", func(t *testing.T) {
		var got []string
		for _, p := range projectsOf(t, ts, "") {
			got = append(got, p.Cwd)
		}
		want := []string{personal.NormalizeDir(paths["project"]), personal.NormalizeDir(paths["tmp-like"]), personal.NormalizeDir(paths["worktree-like"])}
		sort.Strings(want)
		assert.Eq(t, want, got)
	})

	t.Run("all sessions remain in history", func(t *testing.T) {
		got := sessionIDsOf(sessionsOf(t, ts, ""))
		sort.Strings(got)
		var want []string
		for id := range paths {
			want = append(want, id)
		}
		sort.Strings(want)
		assert.Eq(t, want, got)
	})
}

// TestProjectsSyntheticStore: a store of the size the real report came from
// (2000+ sessions over 800+ directories, the same directory spelled several
// ways) is grouped correctly, and each distinct cwd text is normalized once.
func TestProjectsSyntheticStore(t *testing.T) {
	const (
		projectCount = 850
		sessionCount = 2100
		agentCount   = 40
	)
	root := testProjectRoot(t.TempDir())
	now := time.Now().UTC().Truncate(time.Second)
	dirOf := func(i int) string { return filepath.Join(root, "work", fmt.Sprintf("p%03d", i)) }
	// spell writes the same directory differently by session: plain, with a
	// trailing separator, through a "." element and (Windows only) upper-cased.
	spell := func(dir string, j int) string {
		switch j % 4 {
		case 1:
			return dir + string(filepath.Separator)
		case 2:
			return filepath.Join(dir, ".") + string(filepath.Separator) + "."
		case 3:
			if runtime.GOOS == "windows" {
				return strings.ToUpper(dir)
			}
		}
		return dir
	}

	var sessions []store.Session
	wantCount := map[string]int{}
	wantUpdated := map[string]time.Time{}
	distinct := map[string]bool{}
	for j := 0; j < sessionCount; j++ {
		dir := dirOf(j % projectCount)
		cwd := spell(dir, j)
		at := now.Add(-time.Duration(j) * time.Minute)
		sessions = append(sessions, store.Session{
			ID: fmt.Sprintf("s%04d", j), Title: "t", Cwd: cwd, Status: store.SessionOpen, CreatedAt: at, UpdatedAt: at,
			Meta: map[string]any{"origin": store.OriginChat},
		})
		key := personal.DirKey(dir)
		wantCount[key]++
		if _, seen := wantUpdated[key]; !seen {
			wantUpdated[key] = at // j grows as time goes back, so the first is the newest
		}
		distinct[cwd] = true
	}
	for k := 0; k < agentCount; k++ {
		at := now.Add(time.Hour)
		sessions = append(sessions, store.Session{
			ID: fmt.Sprintf("a%03d", k), Title: "agent", Cwd: dirOf(k), Status: store.SessionOpen, CreatedAt: at, UpdatedAt: at,
			Meta: map[string]any{"kind": store.KindAgent, "parent_session_id": "s0000", "origin": store.OriginAgent},
		})
	}
	ts := newListServer(t, sessions, nil)

	var calls atomic.Int64
	ts.dirKeyFn = func(p string) (string, string) {
		calls.Add(1)
		return personal.NormalizeDirKey(p)
	}

	t.Run("groups by directory with correct counts", func(t *testing.T) {
		calls.Store(0)
		start := time.Now()
		projects := projectsOf(t, ts, "")
		t.Logf("GET /api/projects: %d sessions, %d projects, %s", sessionCount, len(projects), time.Since(start))
		assert.Eq(t, projectCount, len(projects))
		for _, p := range projects {
			key := personal.DirKey(p.Cwd)
			assert.Eq(t, wantCount[key], p.SessionCount, p.Cwd)
			assert.True(t, p.UpdatedAt.Equal(wantUpdated[key]), p.Cwd)
		}
		assert.True(t, sort.SliceIsSorted(projects, func(i, j int) bool { return projects[i].UpdatedAt.After(projects[j].UpdatedAt) }))
	})

	t.Run("every distinct cwd text is normalized once", func(t *testing.T) {
		calls.Store(0)
		projectsOf(t, ts, "")
		// Distinct texts include "" nowhere here; the agent sessions are skipped
		// before their cwd is looked at.
		assert.Eq(t, int64(len(distinct)), calls.Load())
	})

	t.Run("the cwd filter normalizes the wanted directory once", func(t *testing.T) {
		calls.Store(0)
		dir := dirOf(7)
		got := sessionsOf(t, ts, "?limit=500&cwd="+url.QueryEscape(dir+string(filepath.Separator)+"sub"+string(filepath.Separator)+".."))
		assert.Eq(t, wantCount[personal.DirKey(dir)], len(got.Sessions))
		assert.Eq(t, int64(len(distinct)+1), calls.Load())
	})

	t.Run("old per-pair comparison cost, sampled", func(t *testing.T) {
		// What handleProjects did before: every session against every project
		// found so far, each comparison normalizing both sides. Run on a sample
		// of sessions against the full project list and extrapolated.
		const sample = 20
		norms := make([]string, projectCount)
		for i := range norms {
			norms[i] = personal.NormalizeDir(dirOf(i))
		}
		start := time.Now()
		for j := projectCount - sample; j < projectCount; j++ {
			for _, p := range norms {
				if personal.SameDir(p, sessions[j].Cwd) {
					break
				}
			}
		}
		perSession := time.Since(start) / sample
		t.Logf("legacy loop: %s per session, about %s for %d sessions (lower bound)", perSession, perSession*sessionCount/2, sessionCount)
	})
}

// TestListFilters covers active_within and hide_run on both list endpoints.
func TestListFilters(t *testing.T) {
	now := time.Now().UTC()
	ago := func(h int) time.Time { return now.Add(-time.Duration(h) * time.Hour) }
	root := testProjectRoot(t.TempDir())
	dir := func(name string) string { return filepath.Join(root, name) }
	mk := func(id, cwd, origin, status string, at time.Time) store.Session {
		return store.Session{ID: id, Title: id, Cwd: cwd, Status: status, CreatedAt: at, UpdatedAt: at,
			Meta: map[string]any{"origin": origin}}
	}
	sessions := []store.Session{
		mk("chat-new", dir("a"), store.OriginChat, store.SessionOpen, ago(1)),
		mk("chat-3d", dir("a"), store.OriginChat, store.SessionOpen, ago(80)),
		mk("run-idle", dir("b"), store.OriginRun, store.SessionArchived, ago(2)),
		mk("run-running", dir("b"), store.OriginRun, store.SessionRunning, ago(3)),
		mk("run-hosted", dir("c"), store.OriginRun, store.SessionOpen, ago(4)),
		mk("run-old", dir("d"), store.OriginRun, store.SessionArchived, ago(200)),
		mk("chat-old", dir("e"), store.OriginChat, store.SessionOpen, ago(400)),
	}
	ts := newListServer(t, sessions, nil)
	// run-hosted has a live host (a terminal chat holds it) although its stored
	// status is not running.
	ts.localHost = func(id string) (hostDTO, bool) {
		if id == "run-hosted" {
			return hostDTO{Kind: HostChat}, true
		}
		return hostDTO{}, false
	}
	byCwd := func(ps []projectDTO) map[string]int {
		out := map[string]int{}
		for _, p := range ps {
			out[filepath.Base(p.Cwd)] = p.SessionCount
		}
		return out
	}

	t.Run("no parameters keeps the old behavior", func(t *testing.T) {
		assert.Eq(t, map[string]int{"a": 2, "b": 2, "c": 1, "d": 1, "e": 1}, byCwd(projectsOf(t, ts, "")))
		assert.Len(t, sessionsOf(t, ts, "").Sessions, 7)
	})

	t.Run("active_within counts only recent sessions and drops empty projects", func(t *testing.T) {
		ps := projectsOf(t, ts, "?active_within=72h")
		assert.Eq(t, map[string]int{"a": 1, "b": 2, "c": 1}, byCwd(ps))
		// updated_at of a project follows the sessions that pass.
		for _, p := range ps {
			if filepath.Base(p.Cwd) == "a" {
				assert.True(t, p.UpdatedAt.Sub(ago(1)).Abs() < time.Second)
			}
		}
		assert.Eq(t, []string{"chat-new", "run-idle", "run-running", "run-hosted"}, sessionIDsOf(sessionsOf(t, ts, "?active_within=72h")))
		assert.Eq(t, []string{"chat-new", "run-idle", "run-running", "run-hosted", "chat-3d"}, sessionIDsOf(sessionsOf(t, ts, "?active_within=168h")))
	})

	t.Run("hide_run drops idle run sessions but keeps running and hosted ones", func(t *testing.T) {
		got := sessionIDsOf(sessionsOf(t, ts, "?hide_run=1"))
		assert.Eq(t, []string{"chat-new", "run-running", "run-hosted", "chat-3d", "chat-old"}, got)
		ps := projectsOf(t, ts, "?hide_run=1")
		assert.Eq(t, map[string]int{"a": 2, "b": 1, "c": 1, "e": 1}, byCwd(ps))
		for _, p := range ps {
			if filepath.Base(p.Cwd) == "b" {
				assert.True(t, p.Running)
			}
		}
	})

	t.Run("the two filters combine", func(t *testing.T) {
		assert.Eq(t, []string{"chat-new", "run-running", "run-hosted"}, sessionIDsOf(sessionsOf(t, ts, "?hide_run=1&active_within=72h")))
		assert.Eq(t, map[string]int{"a": 1, "b": 1, "c": 1}, byCwd(projectsOf(t, ts, "?hide_run=1&active_within=72h")))
	})

	t.Run("an invalid active_within is a 400 bad_request", func(t *testing.T) {
		for _, path := range []string{"/api/projects", "/api/sessions"} {
			for _, bad := range []string{"abc", "-1h", "0s", "3d"} {
				resp := getAPI(t, ts, path+"?active_within="+url.QueryEscape(bad))
				assert.Eq(t, 400, resp.status, path+" "+bad)
				assert.Eq(t, codeBadRequest, resp.code)
			}
		}
	})
}

// TestSessionsErrorCounts: error counts are right on a page of a long list and
// errors=1 filters over every candidate (more than one count chunk).
func TestSessionsErrorCounts(t *testing.T) {
	const total = 1200
	now := time.Now().UTC().Truncate(time.Second)
	var sessions []store.Session
	var events []store.Event
	for i := 0; i < total; i++ {
		at := now.Add(-time.Duration(i) * time.Minute)
		sessions = append(sessions, store.Session{ID: fmt.Sprintf("s%04d", i), Title: "t", Cwd: "/w", Status: store.SessionOpen, CreatedAt: at, UpdatedAt: at})
		if i%150 == 0 {
			// i = 0, 150, ..., 1050: eight sessions with two error events each.
			for k := 0; k < 2; k++ {
				events = append(events, store.Event{SessionID: fmt.Sprintf("s%04d", i), Kind: store.EventTool, Status: "error"})
			}
		}
	}
	ts := newListServer(t, sessions, events)

	t.Run("a plain page carries the counts of its sessions", func(t *testing.T) {
		got := sessionsOf(t, ts, "?limit=3")
		assert.Eq(t, []string{"s0000", "s0001", "s0002"}, sessionIDsOf(got))
		assert.Eq(t, 2, got.Sessions[0].ErrorCount)
		assert.Eq(t, 0, got.Sessions[1].ErrorCount)
		assert.NotEq(t, "", got.NextBefore)
	})

	t.Run("errors=1 looks past the first chunk of candidates", func(t *testing.T) {
		first := sessionsOf(t, ts, "?errors=1&limit=5")
		assert.Eq(t, []string{"s0000", "s0150", "s0300", "s0450", "s0600"}, sessionIDsOf(first))
		for _, s := range first.Sessions {
			assert.Eq(t, 2, s.ErrorCount)
		}
		assert.NotEq(t, "", first.NextBefore)
		second := sessionsOf(t, ts, "?errors=1&limit=5&before="+url.QueryEscape(first.NextBefore))
		assert.Eq(t, []string{"s0750", "s0900", "s1050"}, sessionIDsOf(second))
		assert.Eq(t, "", second.NextBefore)
	})
}

// TestEventsTurnIDs covers the turn_ids parameter of the events endpoint.
func TestEventsTurnIDs(t *testing.T) {
	now := time.Now().UTC()
	sessions := []store.Session{
		{ID: "main", Title: "main", Cwd: "/w", Status: store.SessionOpen, CreatedAt: now, UpdatedAt: now},
		{ID: "child", Title: "child", Cwd: "/w", Status: store.SessionOpen, CreatedAt: now, UpdatedAt: now,
			Meta: map[string]any{"kind": store.KindAgent, "parent_session_id": "main"}},
	}
	var events []store.Event
	for _, turn := range []string{"t1", "t2", "t3"} {
		events = append(events,
			store.Event{SessionID: "main", TurnID: turn, Kind: store.EventTurn, Name: "turn", Status: "ok"},
			store.Event{SessionID: "main", TurnID: turn, Kind: store.EventModel, Name: "m", Status: "ok"})
	}
	events = append(events, store.Event{SessionID: "child", TurnID: "c1", Kind: store.EventModel, Name: "cm", Status: "ok"})
	ts := newListServer(t, sessions, events)
	turnsOf := func(path string) []string {
		resp := getAPI(t, ts, path)
		assert.Require(t, assert.Eq(t, 200, resp.status), string(resp.body))
		out := []string{}
		for _, e := range decodeJSON[eventsResponse](t, resp.body).Events {
			out = append(out, e.TurnID)
		}
		return out
	}

	t.Run("absent keeps every event", func(t *testing.T) {
		assert.Len(t, turnsOf("/api/sessions/main/events"), 6)
	})

	t.Run("only the listed turns come back", func(t *testing.T) {
		assert.Eq(t, []string{"t1", "t1", "t3", "t3"}, turnsOf("/api/sessions/main/events?turn_ids=t1,t3"))
		assert.Len(t, turnsOf("/api/sessions/main/events?turn_ids=nope"), 0)
	})

	t.Run("with_agents adds sub-agent events only for listed turn ids", func(t *testing.T) {
		assert.Eq(t, []string{"t2", "t2"}, turnsOf("/api/sessions/main/events?with_agents=1&turn_ids=t2"))
		assert.Eq(t, []string{"t2", "t2", "c1"}, turnsOf("/api/sessions/main/events?with_agents=1&turn_ids=t2,c1"))
	})

	t.Run("more than 200 ids is a 400", func(t *testing.T) {
		ids := make([]string, 201)
		for i := range ids {
			ids[i] = fmt.Sprintf("t%d", i)
		}
		resp := getAPI(t, ts, "/api/sessions/main/events?turn_ids="+strings.Join(ids, ","))
		assert.Eq(t, 400, resp.status)
		assert.Eq(t, codeBadRequest, resp.code)
		resp = getAPI(t, ts, "/api/sessions/main/events?turn_ids="+strings.Join(ids[:200], ","))
		assert.Eq(t, 200, resp.status)
	})
}

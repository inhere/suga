package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

const (
	// defaultSessionsLimit is the page size of GET /api/sessions when limit is
	// not given; maxSessionsLimit caps a requested limit.
	defaultSessionsLimit = 100
	maxSessionsLimit     = 500
)

// registerReadAPI mounts the read-only API of the first phase (T06). Write
// endpoints (messages, pending, stop, takeover, stream) are registered by the
// later tasks that implement them.
func (s *Server) registerReadAPI() {
	s.api.HandleFunc("GET /api/info", s.handleInfo)
	s.api.HandleFunc("GET /api/projects", s.handleProjects)
	s.api.HandleFunc("GET /api/sessions", s.handleSessions)
	s.api.HandleFunc("GET /api/sessions/{id}", s.handleSession)
	s.api.HandleFunc("GET /api/sessions/{id}/entries", s.handleEntries)
	s.api.HandleFunc("GET /api/sessions/{id}/entries/{seq}", s.handleEntryDetail)
	s.api.HandleFunc("GET /api/sessions/{id}/entries/{seq}/body", s.handleEntryBody)
	s.api.HandleFunc("GET /api/sessions/{id}/events", s.handleEvents)
	s.api.HandleFunc("GET /api/sessions/{id}/events/{event_id}", s.handleEventDetail)
	s.api.HandleFunc("GET /api/sessions/{id}/timeline", s.handleTimeline)
	s.api.HandleFunc("GET /api/sessions/{id}/issues", s.handleIssues)
	s.api.HandleFunc("GET /api/sessions/{id}/trace", s.handleTrace)
	s.api.HandleFunc("GET /api/sessions/{id}/env", s.handleEnv)
	s.api.HandleFunc("GET /api/sessions/{id}/stream", s.handleStream)
}

// openStore opens a fresh read-only store for one request (never cached: a
// store created by a later web session becomes visible on the next request).
// A missing database (ErrNoStore) is not an error: it returns (nil, true) so
// the caller shows the empty new-install state. Any other failure is written
// as a 500 and returns ok=false.
func (s *Server) openStore(w http.ResponseWriter, r *http.Request) (repo *store.Store, ok bool) {
	if s.deps.OpenStore == nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, errors.New("session store is not configured"))
		return nil, false
	}
	repo, err := s.deps.OpenStore()
	if err == nil {
		return repo, true
	}
	if errors.Is(err, ErrNoStore) {
		return nil, true
	}
	// A store file that exists but cannot be opened (for example an
	// uninitialized file) is an abnormal state: report the raw error as a 500.
	s.writeError(w, http.StatusInternalServerError, codeInternal, err)
	return nil, false
}

// requireSession loads a session header for a session-scoped endpoint. Without
// a store (fresh install) or with an unknown id it answers 404.
func (s *Server) requireSession(w http.ResponseWriter, r *http.Request, repo *store.Store, id string) (store.Session, bool) {
	if repo == nil {
		s.writeError(w, http.StatusNotFound, codeNotFound, store.ErrSessionNotFound)
		return store.Session{}, false
	}
	sess, err := repo.GetSession(r.Context(), id)
	if err == nil {
		return sess, true
	}
	if errors.Is(err, store.ErrSessionNotFound) {
		s.writeError(w, http.StatusNotFound, codeNotFound, store.ErrSessionNotFound)
		return store.Session{}, false
	}
	s.writeError(w, http.StatusInternalServerError, codeInternal, err)
	return store.Session{}, false
}

// parseQueryInt reads an optional integer query parameter. present is false
// when the parameter is absent or empty; a non-integer value is an error.
func parseQueryInt(r *http.Request, name string) (value int64, present bool, err error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, true, fmt.Errorf("invalid %s %q", name, raw)
	}
	return n, true, nil
}

// parseQueryBool reads an optional boolean query parameter: "1", "true" or
// "yes" are true, anything else (including absent) is false.
func parseQueryBool(r *http.Request, name string) bool {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get(name))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	if s.deps.Info == nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, errors.New("server info is not configured"))
		return
	}
	info, err := s.deps.Info(r.Context())
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleProjects groups sessions by cwd (DirKey normalization) and reports
// each project's size, latest update and whether any session is running. Sub-
// agent sessions and transient working directories are left out of the projects
// view, not the session history. active_within and hide_run further narrow the
// sessions that count; a project with none left is omitted.
func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	filter, err := parseListFilter(r, time.Now())
	if err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo == nil {
		writeJSON(w, http.StatusOK, projectsResponse{Projects: []projectDTO{}})
		return
	}
	defer repo.Close()

	all, err := repo.ListSessionsSince(r.Context(), filter.since)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	hosts := s.newHostScan()
	dirs := s.newDirKeys()
	projects := make([]projectDTO, 0)
	// byKey maps a directory key to its index in projects, so grouping is one
	// map lookup per session instead of a comparison against every project.
	byKey := map[string]int{}
	for _, sess := range all {
		if store.IsAgentSession(sess) || !filter.keep(sess, hosts) {
			continue
		}
		norm, key := dirs.of(sess.Cwd)
		if isTransientProjectDir(key) {
			continue
		}
		idx, seen := byKey[key]
		if !seen {
			projects = append(projects, projectDTO{Cwd: norm, SessionCount: 1, UpdatedAt: sess.UpdatedAt})
			idx = len(projects) - 1
			byKey[key] = idx
		} else {
			projects[idx].SessionCount++
			if sess.UpdatedAt.After(projects[idx].UpdatedAt) {
				projects[idx].UpdatedAt = sess.UpdatedAt
			}
		}
		if sess.Status == store.SessionRunning || hosts.of(sess.ID).Kind != HostNone {
			projects[idx].Running = true
		}
	}
	sort.SliceStable(projects, func(i, j int) bool {
		if !projects[i].UpdatedAt.Equal(projects[j].UpdatedAt) {
			return projects[i].UpdatedAt.After(projects[j].UpdatedAt)
		}
		return projects[i].Cwd < projects[j].Cwd
	})
	writeJSON(w, http.StatusOK, projectsResponse{Projects: projects})
}

// isTransientProjectDir matches whole directory components of a normalized
// directory key, which is already case-folded on Windows.
func isTransientProjectDir(key string) bool {
	for name := range strings.SplitSeq(filepath.ToSlash(key), "/") {
		switch name {
		case ".worktree", ".worktrees", "tmp":
			return true
		}
	}
	return false
}

// sessionCursor is the (updated_at, id) pagination cursor of GET /api/sessions.
func sessionCursor(s store.Session) string {
	return s.UpdatedAt.UTC().Format(time.RFC3339Nano) + "|" + s.ID
}

// parseSessionCursor reads a cursor produced by sessionCursor: the timestamp
// up to the first '|' and the rest as the id (an id may contain one).
func parseSessionCursor(raw string) (time.Time, string, error) {
	stamp, id, ok := strings.Cut(raw, "|")
	if !ok || stamp == "" || id == "" {
		return time.Time{}, "", fmt.Errorf("invalid before cursor %q", raw)
	}
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("invalid before cursor %q", raw)
	}
	return at, id, nil
}

// handleSessions lists sessions newest first (updated_at desc, id desc) with
// the filters of the design interface: cwd, q (title, id prefix, short name),
// status, origin, agents (include sub-agent sessions), errors=1 (only sessions
// with error events) and the (updated_at, id) before cursor with limit.
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := int64(defaultSessionsLimit)
	if v, present, err := parseQueryInt(r, "limit"); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	} else if present {
		if v <= 0 {
			s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("limit must be positive"))
			return
		}
		limit = v
		if limit > maxSessionsLimit {
			limit = maxSessionsLimit
		}
	}
	var (
		beforeAt time.Time
		beforeID string
	)
	if raw := q.Get("before"); raw != "" {
		at, id, err := parseSessionCursor(raw)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
			return
		}
		beforeAt, beforeID = at, id
	}

	filter, err := parseListFilter(r, time.Now())
	if err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}

	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo == nil {
		writeJSON(w, http.StatusOK, sessionsResponse{Sessions: []sessionItemDTO{}})
		return
	}
	defer repo.Close()

	all, err := repo.ListSessionsSince(r.Context(), filter.since)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	childCount := childSessionCounts(all)
	wantCwd, wantQ, wantStatus, wantOrigin := q.Get("cwd"), strings.TrimSpace(q.Get("q")), q.Get("status"), q.Get("origin")
	withAgents, onlyErrors := parseQueryBool(r, "agents"), parseQueryBool(r, "errors")

	// The wanted directory is normalized once; each session cwd text is
	// normalized at most once (dirs caches by text).
	hosts := s.newHostScan()
	dirs := s.newDirKeys()
	wantKey := ""
	if wantCwd != "" {
		_, wantKey = dirs.of(wantCwd)
	}

	candidates := make([]store.Session, 0, len(all))
	for _, sess := range all {
		if store.IsAgentSession(sess) && !withAgents {
			continue
		}
		if !filter.keep(sess, hosts) {
			continue
		}
		if wantCwd != "" {
			if sess.Cwd == "" {
				continue
			}
			if _, key := dirs.of(sess.Cwd); key != wantKey {
				continue
			}
		}
		if wantStatus != "" && sess.Status != wantStatus {
			continue
		}
		if wantOrigin != "" && wantOrigin != "all" && sessionOriginOf(sess) != wantOrigin {
			continue
		}
		if wantQ != "" && !sessionMatchesQuery(sess, wantQ) {
			continue
		}
		if !beforeAt.IsZero() {
			if sess.UpdatedAt.After(beforeAt) {
				continue
			}
			if sess.UpdatedAt.Equal(beforeAt) && sess.ID >= beforeID {
				continue
			}
		}
		candidates = append(candidates, sess)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if !candidates[i].UpdatedAt.Equal(candidates[j].UpdatedAt) {
			return candidates[i].UpdatedAt.After(candidates[j].UpdatedAt)
		}
		return candidates[i].ID > candidates[j].ID
	})

	// Error counts are only needed for the page that is returned. errors=1 is
	// the exception: which sessions have errors decides what is on the page, so
	// every candidate is counted first (the store queries in chunks of at most
	// 500 ids) and only then filtered and cut to the page.
	counts := map[string]int{}
	if onlyErrors {
		if len(candidates) > 0 {
			counts, err = repo.SessionErrorEventCounts(r.Context(), sessionIDs(candidates))
			if err != nil {
				s.writeError(w, http.StatusInternalServerError, codeInternal, err)
				return
			}
		}
		filtered := candidates[:0]
		for _, sess := range candidates {
			if counts[sess.ID] > 0 {
				filtered = append(filtered, sess)
			}
		}
		candidates = filtered
	}

	nextBefore := ""
	if int64(len(candidates)) > limit {
		candidates = candidates[:limit]
		nextBefore = sessionCursor(candidates[len(candidates)-1])
	}
	if !onlyErrors && len(candidates) > 0 {
		counts, err = repo.SessionErrorEventCounts(r.Context(), sessionIDs(candidates))
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
	}
	items := make([]sessionItemDTO, 0, len(candidates))
	for _, sess := range candidates {
		items = append(items, sessionItemDTO{
			ID: sess.ID, Title: personal.SessionTitle(sess.Title), Cwd: sess.Cwd, Status: sess.Status,
			Origin: store.SessionOrigin(sess), ShortName: personal.SessionShortNameOf(sess),
			Parent: store.ParentSession(sess), CreatedAt: sess.CreatedAt, UpdatedAt: sess.UpdatedAt,
			Host: hosts.of(sess.ID), Children: childCount[sess.ID], ErrorCount: counts[sess.ID],
		})
	}
	writeJSON(w, http.StatusOK, sessionsResponse{Sessions: items, NextBefore: nextBefore})
}

// sessionIDs lists the ids of sessions in order.
func sessionIDs(list []store.Session) []string {
	ids := make([]string, 0, len(list))
	for _, sess := range list {
		ids = append(ids, sess.ID)
	}
	return ids
}

// sessionOriginOf returns the compared origin of a session: a session from
// before the meta key existed counts as chat (same rule as the CLI listing).
func sessionOriginOf(sess store.Session) string {
	if origin := store.SessionOrigin(sess); origin != "" {
		return origin
	}
	return store.OriginChat
}

// sessionMatchesQuery reports whether q matches the session's title (contains,
// case-insensitive), id prefix or short name (case-insensitive contains).
func sessionMatchesQuery(sess store.Session, q string) bool {
	lower := strings.ToLower(q)
	if strings.Contains(strings.ToLower(personal.SessionTitle(sess.Title)), lower) {
		return true
	}
	if strings.HasPrefix(strings.ToLower(sess.ID), lower) {
		return true
	}
	if name := personal.SessionShortNameOf(sess); name != "" && strings.Contains(strings.ToLower(name), lower) {
		return true
	}
	return false
}

// childSessionCounts counts the sub-agent sessions of each parent from one
// session listing.
func childSessionCounts(all []store.Session) map[string]int {
	out := map[string]int{}
	for _, sess := range all {
		if parent := store.ParentSession(sess); parent != "" {
			out[parent]++
		}
	}
	return out
}

// handleSession returns the session header: title, cwd, status, turns, usage
// and cost total (with sub-agent sessions), origin, parent, issue count and
// the host view.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	sess, ok := s.requireSession(w, r, repo, id)
	if !ok {
		return
	}
	hdr, err := s.sessionHeader(r.Context(), repo, sess, s.newHostScan().of(id))
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	writeJSON(w, http.StatusOK, hdr)
}

// sessionHeader builds the GET /api/sessions/{id} payload; the stream's
// session event sends the same DTO, so the page has one header shape.
func (s *Server) sessionHeader(ctx context.Context, repo *store.Store, sess store.Session, host hostDTO) (sessionHeaderDTO, error) {
	id := sess.ID
	turns, err := repo.CountTurns(ctx, id)
	if err != nil {
		return sessionHeaderDTO{}, err
	}
	usage, err := repo.SumUsageTree(ctx, id)
	if err != nil {
		return sessionHeaderDTO{}, err
	}
	issues, err := personal.LoadIssues(ctx, repo, id, false)
	if err != nil {
		return sessionHeaderDTO{}, err
	}
	model, _ := sess.Meta["model"].(string)
	return sessionHeaderDTO{
		ID: sess.ID, Title: personal.SessionTitle(sess.Title), Cwd: sess.Cwd, Status: sess.Status,
		Origin: store.SessionOrigin(sess), ShortName: personal.SessionShortNameOf(sess),
		Parent: store.ParentSession(sess), Model: model, CreatedAt: sess.CreatedAt, UpdatedAt: sess.UpdatedAt,
		Turns: turns,
		Usage: usageDTO{Calls: usage.Calls, InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
			CacheReadTokens: usage.CacheReadTokens, CacheWriteTokens: usage.CacheWriteTokens, CostUSD: usage.CostUSD},
		IssueCount: issues.Total,
		Host:       host,
	}, nil
}

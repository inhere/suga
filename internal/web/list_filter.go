package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// listFilter is the part of the GET /api/projects and GET /api/sessions query
// that narrows which sessions are looked at at all: active_within and hide_run.
// The zero value restricts nothing (the behavior before these parameters).
type listFilter struct {
	// since is the lower bound of updated_at (zero = unbounded). It is pushed
	// down to the store query.
	since time.Time
	// hideRun drops run-origin sessions that are neither running nor hosted.
	hideRun bool
}

// parseListFilter reads active_within (a Go duration such as 72h) and hide_run.
// A value that is not a positive duration is an error the caller answers as a
// 400 bad_request.
func parseListFilter(r *http.Request, now time.Time) (listFilter, error) {
	var f listFilter
	if raw := strings.TrimSpace(r.URL.Query().Get("active_within")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return listFilter{}, fmt.Errorf("invalid active_within %q", raw)
		}
		f.since = now.Add(-d)
	}
	f.hideRun = parseQueryBool(r, "hide_run")
	return f, nil
}

// keep applies hide_run in memory (it needs the host scan, which the store
// cannot see): a run session is dropped unless it is still running or a host
// currently holds it, so an unattended run in progress never disappears from
// the list.
func (f listFilter) keep(sess store.Session, hosts hostScan) bool {
	if !f.hideRun || store.SessionOrigin(sess) != store.OriginRun {
		return true
	}
	return sess.Status == store.SessionRunning || hosts.of(sess.ID).Kind != HostNone
}

// dirKeys memoizes the directory normalization of one request: every distinct
// cwd text is normalized once (NormalizeDir walks the path with EvalSymlinks
// system calls, so repeating it per session x project made GET /api/projects
// take minutes on a large history).
type dirKeys struct {
	fn    func(string) (norm, key string)
	cache map[string][2]string
}

// newDirKeys builds the per-request cache over the server's key function.
func (s *Server) newDirKeys() *dirKeys {
	fn := s.dirKeyFn
	if fn == nil {
		fn = personal.NormalizeDirKey
	}
	return &dirKeys{fn: fn, cache: map[string][2]string{}}
}

// of returns the normalized form and the grouping key of a cwd text.
func (d *dirKeys) of(cwd string) (norm, key string) {
	if got, ok := d.cache[cwd]; ok {
		return got[0], got[1]
	}
	norm, key = d.fn(cwd)
	d.cache[cwd] = [2]string{norm, key}
	return norm, key
}

// maxTurnIDs caps the turn_ids parameter of the events endpoint.
const maxTurnIDs = 200

// parseTurnIDs reads the comma-separated turn_ids parameter (empty items are
// skipped). More than maxTurnIDs ids is an error answered as a 400.
func parseTurnIDs(r *http.Request) ([]string, error) {
	raw := r.URL.Query().Get("turn_ids")
	if raw == "" {
		return nil, nil
	}
	var ids []string
	for _, part := range strings.Split(raw, ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) > maxTurnIDs {
		return nil, errors.New("too many turn_ids (max 200)")
	}
	return ids, nil
}

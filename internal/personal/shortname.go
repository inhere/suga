package personal

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/inhere/suga/internal/personal/store"
)

// metaShortName is the session meta key holding the short name a chat process
// registers under ("<workspace directory>-k7", suga-wy40). It is written the
// first time a session registers its local session socket and kept across
// resumes, so `suga send --session <short name>` keeps addressing it. Sessions
// that never registered (run, ACP) have no short name.
const metaShortName = "short_name"

// SessionShortName returns the short name stored in the session meta, or "" when
// the session has none.
func (r *Runner) SessionShortName(ctx context.Context, sessionID string) (string, error) {
	model, err := r.LoadSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	name, _ := model.Meta[metaShortName].(string)
	return strings.TrimSpace(name), nil
}

// SessionShortNameOf returns the short name stored in a session's meta (the
// same key SessionShortName reads), or "" when the session has none.
func SessionShortNameOf(s store.Session) string {
	name, _ := s.Meta[metaShortName].(string)
	return strings.TrimSpace(name)
}

// ResolveSessionSelector resolves a session selector the web command accepts:
// a complete id, a unique id prefix (ResolveSessionID), then, only when no id
// matches, a unique short name (case-insensitive). An ambiguous prefix or short
// name returns ErrSessionPrefixAmbiguous; no match returns an error wrapping
// store.ErrSessionNotFound.
func ResolveSessionSelector(ctx context.Context, repo *store.Store, selector string) (string, error) {
	if repo == nil {
		return "", errors.New("personal store is nil")
	}
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return "", fmt.Errorf("%w: empty session selector", store.ErrSessionNotFound)
	}
	id, err := ResolveSessionID(ctx, repo, selector)
	if err == nil {
		return id, nil
	}
	// Only a miss falls through to the short name: an ambiguous id prefix stays
	// ambiguous, and a real read error is reported as it is.
	if !errors.Is(err, store.ErrSessionNotFound) {
		return "", err
	}
	sessions, err := repo.ListSessions(ctx)
	if err != nil {
		return "", err
	}
	var matches []string
	for _, session := range sessions {
		if name := SessionShortNameOf(session); name != "" && strings.EqualFold(name, selector) {
			matches = append(matches, session.ID)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%w: %s", store.ErrSessionNotFound, selector)
	case 1:
		return matches[0], nil
	default:
		sort.Strings(matches)
		return "", fmt.Errorf("%w %q: %s", ErrSessionPrefixAmbiguous, selector, strings.Join(matches, ", "))
	}
}

// SaveSessionShortName stores the short name of a session that has none yet: a
// resumed session keeps the name it was first given, even when two chats open it
// at the same time. An empty name is ignored.
func (r *Runner) SaveSessionShortName(ctx context.Context, sessionID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	// Patch-if-absent: the meta write stays atomic with the "has none yet" check.
	_, err := r.cfg.Repository.PatchSessionMetaIfAbsent(ctx, sessionID, metaShortName, map[string]any{metaShortName: name})
	return err
}

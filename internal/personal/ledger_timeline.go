package personal

import (
	"context"
	"errors"

	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

var _ native.TimelineReader = (*Ledger)(nil)

// Timeline implements native.TimelineReader for session_timeline: the timeline
// of the current session of ctx (the same scope source as Search), never another
// session's. The rewind mask is read from the store by BuildTimeline itself.
func (l *Ledger) Timeline(ctx context.Context, q native.TimelineQuery) ([]native.TimelineEntry, error) {
	l.mu.Lock()
	repo := l.repo
	l.mu.Unlock()
	if repo == nil {
		return nil, errors.New("session_timeline: no session store bound")
	}
	current := observeScopeFrom(ctx).sessionID
	if current == "" {
		return nil, errors.New("session_timeline: no current session")
	}
	return BuildTimeline(ctx, repo, current, TimelineOptions{Limit: q.Limit, Kinds: q.Kinds})
}

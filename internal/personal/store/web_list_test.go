package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// TestListSessionsSince: the updated_at lower bound is applied by the SQL
// statement, inclusive, and keeps the ListSessions order.
func TestListSessionsSince(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for i, id := range []string{"old", "edge", "new", "newest"} {
		at := base.Add(time.Duration(i) * time.Hour)
		assert.Require(t, assert.NoErr(t, s.CreateSession(ctx, Session{ID: id, Title: id, CreatedAt: at, UpdatedAt: at})))
	}
	ids := func(list []Session) []string {
		out := []string{}
		for _, sess := range list {
			out = append(out, sess.ID)
		}
		return out
	}

	t.Run("zero since lists everything like ListSessions", func(t *testing.T) {
		got, err := s.ListSessionsSince(ctx, time.Time{})
		assert.Require(t, assert.NoErr(t, err))
		all, err := s.ListSessions(ctx)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, ids(all), ids(got))
		assert.Eq(t, []string{"newest", "new", "edge", "old"}, ids(got))
	})

	t.Run("the bound is inclusive and older sessions are not read", func(t *testing.T) {
		got, err := s.ListSessionsSince(ctx, base.Add(time.Hour))
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []string{"newest", "new", "edge"}, ids(got))
	})

	t.Run("a bound past every session lists nothing", func(t *testing.T) {
		got, err := s.ListSessionsSince(ctx, base.Add(24*time.Hour))
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, got, 0)
	})
}

// TestListEventsTurnIDs: TurnIDs narrows to the listed turns through bound
// parameters, and combines with the other filters.
func TestListEventsTurnIDs(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	assert.Require(t, assert.NoErr(t, s.CreateSession(ctx, Session{ID: "s1", Title: "s1"})))
	for _, turn := range []string{"t1", "t2", "t3", ""} {
		for _, kind := range []string{EventModel, EventTool} {
			_, err := s.AppendEvent(ctx, Event{SessionID: "s1", TurnID: turn, Kind: kind, Status: "ok"})
			assert.Require(t, assert.NoErr(t, err))
		}
	}
	turnsOf := func(events []Event) []string {
		out := []string{}
		for _, e := range events {
			out = append(out, e.TurnID+"/"+e.Kind)
		}
		return out
	}

	t.Run("only the listed turns", func(t *testing.T) {
		got, err := s.ListEvents(ctx, turnFilter("s1", "t1", "t3"))
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []string{"t1/model", "t1/tool", "t3/model", "t3/tool"}, turnsOf(got))
	})

	t.Run("unknown turn ids match nothing and empty means no restriction", func(t *testing.T) {
		got, err := s.ListEvents(ctx, turnFilter("s1", "nope"))
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, got, 0)
		got, err = s.ListEvents(ctx, EventFilter{SessionID: "s1"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, got, 8)
	})

	t.Run("combines with kinds and treats ids as parameters", func(t *testing.T) {
		got, err := s.ListEvents(ctx, EventFilter{SessionID: "s1", TurnIDs: []string{"t2", `x') OR 1=1 --`}, Kinds: []string{EventTool}})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []string{"t2/tool"}, turnsOf(got))
	})
}

// turnFilter builds a session-scoped filter on the given turns.
func turnFilter(session string, turns ...string) EventFilter {
	return EventFilter{SessionID: session, TurnIDs: turns}
}

// TestSessionErrorEventCountsChunked: an id list longer than one chunk is
// counted completely, including sessions on both sides of a chunk boundary.
func TestSessionErrorEventCountsChunked(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	const total = 1300
	ids := make([]string, 0, total)
	want := map[string]int{}
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("s%04d", i)
		ids = append(ids, id)
		assert.Require(t, assert.NoErr(t, s.CreateSession(ctx, Session{ID: id, Title: id})))
	}
	// One error in the first chunk, two at both sides of the 500 boundary, one
	// in the last chunk, and one session that is not in ids at all.
	for _, i := range []int{3, 499, 500, 1299} {
		id := ids[i]
		_, err := s.AppendEvent(ctx, Event{SessionID: id, Kind: EventTool, Status: "error"})
		assert.Require(t, assert.NoErr(t, err))
		want[id]++
	}
	_, err := s.AppendEvent(ctx, Event{SessionID: ids[500], Kind: EventTool, Status: "error"})
	assert.Require(t, assert.NoErr(t, err))
	want[ids[500]]++
	assert.Require(t, assert.NoErr(t, s.CreateSession(ctx, Session{ID: "outside", Title: "outside"})))
	_, err = s.AppendEvent(ctx, Event{SessionID: "outside", Kind: EventTool, Status: "error"})
	assert.Require(t, assert.NoErr(t, err))

	got, err := s.SessionErrorEventCounts(ctx, ids)
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, want, got)
}

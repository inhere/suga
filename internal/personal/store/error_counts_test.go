package store

import (
	"context"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestSessionErrorEventCounts: the aggregate counts status=error events per
// session, drops sessions without one, and treats ids as bound parameters.
func TestSessionErrorEventCounts(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	// These two ids look like SQL to make sure they only ever travel as
	// arguments, never as statement text.
	hostile := []string{`bad'id`, `bad) OR 1=1 --`}
	for _, id := range append([]string{"s1", "s2", "s3", "s4"}, hostile...) {
		assert.Require(t, assert.NoErr(t, s.CreateSession(ctx, Session{ID: id, Title: id})))
	}
	events := []Event{
		{SessionID: "s1", Kind: EventTool, Status: "error"},
		{SessionID: "s1", Kind: EventModel, Status: "error"},
		{SessionID: "s1", Kind: EventTool, Status: "ok"},
		{SessionID: "s2", Kind: EventModel, Status: "ok"},
		{SessionID: "s3", Kind: EventDenial, Status: "error"},
		{SessionID: hostile[0], Kind: EventTool, Status: "ok"},
		{SessionID: hostile[1], Kind: EventTool, Status: "ok"},
	}
	for _, e := range events {
		_, err := s.AppendEvent(ctx, e)
		assert.Require(t, assert.NoErr(t, err))
	}

	t.Run("counts error events per session and omits the rest", func(t *testing.T) {
		counts, err := s.SessionErrorEventCounts(ctx, nil)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, map[string]int{"s1": 2, "s3": 1}, counts)
	})

	t.Run("ids narrows the sessions counted", func(t *testing.T) {
		counts, err := s.SessionErrorEventCounts(ctx, []string{"s1", "s2", "s4"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, map[string]int{"s1": 2}, counts)
	})

	t.Run("hostile ids are bound parameters", func(t *testing.T) {
		counts, err := s.SessionErrorEventCounts(ctx, []string{"s3", hostile[0], hostile[1]})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, map[string]int{"s3": 1}, counts)

		onlyHostile, err := s.SessionErrorEventCounts(ctx, hostile)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, map[string]int{}, onlyHostile)
	})
}

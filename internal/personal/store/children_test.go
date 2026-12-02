package store

import (
	"context"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func mkChild(t *testing.T, s *Store, id, parent string) {
	t.Helper()
	meta := map[string]any{}
	if parent != "" {
		meta[MetaParentSession] = parent
	}
	assert.Require(t, assert.NoErr(t, s.CreateSession(context.Background(), Session{ID: id, Meta: meta})))
}

func TestListChildSessions(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	mkChild(t, s, "sg_p1", "")
	mkChild(t, s, "sg_a", "sg_p1")
	mkChild(t, s, "sg_b", "sg_p1")
	mkChild(t, s, "sg_c", "sg_other")
	got, err := s.ListChildSessions(ctx, "sg_p1")
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, 2, len(got))
	assert.Eq(t, "sg_a", got[0].ID)
	assert.Eq(t, "sg_b", got[1].ID)
	none, err := s.ListChildSessions(ctx, "nope")
	assert.NoErr(t, err)
	assert.Eq(t, 0, len(none))
}

func TestWorkerLabel(t *testing.T) {
	ctx := context.Background()

	t.Run("prefix clash adds a counter and old labels stay", func(t *testing.T) {
		s := openTemp(t)
		mkChild(t, s, "sg_abcdefgh1", "p")
		mkChild(t, s, "sg_abcdefgh2", "p")
		mkChild(t, s, "sg_abcdefgh3", "p")
		l1, err := s.AllocWorkerLabel(ctx, "p", "sg_abcdefgh1", "sg_abcdefgh1")
		assert.Require(t, assert.NoErr(t, err))
		l2, err := s.AllocWorkerLabel(ctx, "p", "sg_abcdefgh2", "sg_abcdefgh2")
		assert.Require(t, assert.NoErr(t, err))
		l3, err := s.AllocWorkerLabel(ctx, "p", "sg_abcdefgh3", "sg_abcdefgh3")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "abcdef", l1)
		assert.Eq(t, "abcdef-2", l2)
		assert.Eq(t, "abcdef-3", l3)
		// Write-once: asking again returns the stored label.
		again, err := s.AllocWorkerLabel(ctx, "p", "sg_abcdefgh2", "sg_zzzzzz")
		assert.NoErr(t, err)
		assert.Eq(t, "abcdef-2", again)
		got, err := s.GetSession(ctx, "sg_abcdefgh1")
		assert.NoErr(t, err)
		assert.Eq(t, "abcdef", got.Meta[MetaWorkerLabel])
	})

	t.Run("other parents do not clash", func(t *testing.T) {
		s := openTemp(t)
		mkChild(t, s, "sg_aaaaaa1", "p1")
		mkChild(t, s, "sg_aaaaaa2", "p2")
		l1, _ := s.AllocWorkerLabel(ctx, "p1", "sg_aaaaaa1", "sg_aaaaaa1")
		l2, _ := s.AllocWorkerLabel(ctx, "p2", "sg_aaaaaa2", "sg_aaaaaa2")
		assert.Eq(t, l1, l2)
	})

	t.Run("concurrent allocations get distinct labels", func(t *testing.T) {
		s := openTemp(t)
		const n = 6
		for i := 0; i < n; i++ {
			mkChild(t, s, "sg_c"+string(rune('a'+i)), "p")
		}
		labels := make([]string, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				l, err := s.AllocWorkerLabel(ctx, "p", "sg_c"+string(rune('a'+i)), "sg_samepx")
				assert.NoErr(t, err)
				labels[i] = l
			}()
		}
		wg.Wait()
		seen := map[string]bool{}
		for _, l := range labels {
			assert.NotEmpty(t, l)
			assert.False(t, seen[l], "duplicate label %s", l)
			seen[l] = true
		}
	})
}

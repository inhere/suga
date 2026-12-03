package personal

import (
	"fmt"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestPreOpenSteerInbox(t *testing.T) {
	t.Run("steer before the turn opens its inbox is inherited", func(t *testing.T) {
		r := &Runner{}
		r.preOpenSteerInbox("s1")
		pre, err := r.SteerChild("s1", Steer{ID: "a", Text: "hello"})
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, pre)
		in := r.openSteerInbox("s1", "t1")
		got := in.take()
		assert.Eq(t, 1, len(got))
		assert.Eq(t, "a", got[0].ID)
		// The turn's own inbox is no longer preStart.
		pre, err = r.SteerChild("s1", Steer{ID: "b", Text: "again"})
		assert.NoErr(t, err)
		assert.False(t, pre)
		// Nothing left to take back from the replaced inbox.
		assert.Empty(t, r.takePreOpened("s1"))
	})

	t.Run("takePreOpened returns pending and closes the inbox", func(t *testing.T) {
		r := &Runner{}
		r.preOpenSteerInbox("s1")
		_, err := r.SteerChild("s1", Steer{ID: "a", Text: "x"})
		assert.Require(t, assert.NoErr(t, err))
		got := r.takePreOpened("s1")
		assert.Eq(t, 1, len(got))
		_, err = r.SteerChild("s1", Steer{ID: "b", Text: "y"})
		assert.Eq(t, ErrSteerNoInbox, err)
	})

	t.Run("a started turn's takePreOpened does not touch its inbox", func(t *testing.T) {
		r := &Runner{}
		in := r.openSteerInbox("s1", "t1")
		_, err := r.SteerChild("s1", Steer{ID: "a", Text: "x"})
		assert.NoErr(t, err)
		assert.Empty(t, r.takePreOpened("s1"))
		assert.Eq(t, 1, len(in.take()))
	})
}

func TestSteerChild(t *testing.T) {
	t.Run("errors", func(t *testing.T) {
		r := &Runner{}
		_, err := r.SteerChild("none", Steer{Text: "x"})
		assert.Eq(t, ErrSteerNoInbox, err)

		in := r.openSteerInbox("s1", "t1")
		_, err = r.SteerChild("s1", Steer{Text: "  "})
		assert.Err(t, err)
		for i := 0; i < steerCapacity; i++ {
			_, err = r.SteerChild("s1", Steer{Text: "x"})
			assert.NoErr(t, err)
		}
		_, err = r.SteerChild("s1", Steer{Text: "x"})
		assert.Eq(t, ErrSteerQueueFull, err)
		in.close()
		_, err = r.SteerChild("s1", Steer{Text: "x"})
		assert.Eq(t, ErrSteerClosing, err)
	})

	t.Run("interleaved with openSteerInbox loses nothing", func(t *testing.T) {
		for round := 0; round < 100; round++ {
			r := &Runner{}
			r.preOpenSteerInbox("s1")
			var mu sync.Mutex
			accepted := map[string]bool{}
			push := func(i int) {
				id := fmt.Sprintf("m%d", i)
				if _, err := r.SteerChild("s1", Steer{ID: id, Text: id}); err == nil {
					mu.Lock()
					accepted[id] = true
					mu.Unlock()
				}
			}
			// A varying number of steers lands before the turn opens its inbox
			// (the goroutine's start is not ordered against openSteerInbox), the
			// rest races with it.
			pre := round % (steerCapacity / 2)
			for i := 0; i < pre; i++ {
				push(i)
			}
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := pre; i < steerCapacity; i++ {
					push(i)
				}
			}()
			in := r.openSteerInbox("s1", "t1")
			wg.Wait()
			// The turn's first request takes everything it was handed; every
			// accepted steer must be there (none was left in the replaced inbox).
			got := map[string]bool{}
			for _, s := range in.take() {
				got[s.ID] = true
			}
			for id := range accepted {
				assert.True(t, got[id], "round %d lost %s", round, id)
			}
			assert.Eq(t, len(accepted), len(got))
		}
	})
}

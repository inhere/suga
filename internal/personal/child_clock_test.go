package personal

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// fakeBase is a manually advanced time source.
type fakeBase struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeBase) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeBase) advance(d time.Duration) {
	f.mu.Lock()
	f.t = f.t.Add(d)
	f.mu.Unlock()
}

func TestPausableClock(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("now stands still while paused and pauses nest", func(t *testing.T) {
		b := &fakeBase{t: t0}
		c := NewPausableClock(b.now)
		b.advance(time.Second)
		assert.Eq(t, t0.Add(time.Second), c.Now())
		r1 := c.Pause()
		b.advance(time.Minute)
		r2 := c.Pause()
		b.advance(time.Minute)
		assert.Eq(t, t0.Add(time.Second), c.Now())
		r1()
		r1() // idempotent: must not release the second pause
		b.advance(time.Minute)
		assert.Eq(t, t0.Add(time.Second), c.Now())
		r2()
		assert.Eq(t, t0.Add(time.Second), c.Now())
		b.advance(time.Second)
		assert.Eq(t, t0.Add(2*time.Second), c.Now())
	})

	t.Run("deadline fires on running time", func(t *testing.T) {
		c := NewPausableClock(nil)
		ctx, cancel := c.Deadline(context.Background(), 30*time.Millisecond)
		defer cancel()
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("deadline did not fire")
		}
		assert.True(t, errors.Is(ctx.Err(), context.DeadlineExceeded))
	})

	t.Run("deadline does not fire while paused", func(t *testing.T) {
		c := NewPausableClock(nil)
		resume := c.Pause()
		ctx, cancel := c.Deadline(context.Background(), 30*time.Millisecond)
		defer cancel()
		select {
		case <-ctx.Done():
			t.Fatal("deadline fired while paused")
		case <-time.After(150 * time.Millisecond):
		}
		resume()
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("deadline did not fire after resume")
		}
		assert.True(t, errors.Is(ctx.Err(), context.DeadlineExceeded))
	})

	t.Run("cancel and parent cancel are not timeouts", func(t *testing.T) {
		c := NewPausableClock(nil)
		parent, pcancel := context.WithCancel(context.Background())
		ctx, cancel := c.Deadline(parent, time.Hour)
		defer cancel()
		pcancel()
		<-ctx.Done()
		assert.Eq(t, context.Canceled, ctx.Err())
	})
}

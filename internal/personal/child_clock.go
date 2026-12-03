package personal

import (
	"context"
	"sync"
	"time"
)

// PausableClock is a clock whose time stops while somebody holds a Pause: a
// writable sub-agent waiting for a person's approval must not spend its time
// limit on the wait (design: the deadline follows the clock, not the wall).
// Pauses nest; time moves again when the last one is resumed.
type PausableClock struct {
	base func() time.Time

	mu       sync.Mutex
	pauses   int
	pausedAt time.Time     // base() when the first pause began (valid while pauses > 0)
	offset   time.Duration // total time spent paused so far
	// changed is closed and replaced on every pause and resume, so a Deadline
	// goroutine sleeping on it wakes up and recomputes how long is left.
	changed chan struct{}
}

// NewPausableClock returns a clock reading base (time.Now when nil).
func NewPausableClock(base func() time.Time) *PausableClock {
	if base == nil {
		base = time.Now
	}
	return &PausableClock{base: base, changed: make(chan struct{})}
}

// Now returns the clock's time: base time minus everything spent paused. While
// paused it stands still at the instant the first pause began.
func (c *PausableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nowLocked()
}

func (c *PausableClock) nowLocked() time.Time {
	if c.pauses > 0 {
		return c.pausedAt.Add(-c.offset)
	}
	return c.base().Add(-c.offset)
}

// notifyLocked wakes every Deadline goroutine waiting for a state change.
func (c *PausableClock) notifyLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

// Pause stops the clock and returns the function that undoes this very pause.
// The resume is idempotent: calling it twice releases only one pause.
func (c *PausableClock) Pause() (resume func()) {
	c.mu.Lock()
	if c.pauses == 0 {
		c.pausedAt = c.base()
	}
	c.pauses++
	c.notifyLocked()
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.pauses--
			if c.pauses == 0 {
				c.offset += c.base().Sub(c.pausedAt)
			}
			c.notifyLocked()
		})
	}
}

// deadlineCtx reports context.DeadlineExceeded as its error once the clock
// deadline passed, so callers keep telling a timeout from a cancellation with
// errors.Is(err, context.DeadlineExceeded) like they do with WithTimeout.
type deadlineCtx struct {
	context.Context
	cancel context.CancelCauseFunc
}

func (d *deadlineCtx) Err() error {
	err := d.Context.Err()
	if err != nil && context.Cause(d.Context) == context.DeadlineExceeded {
		return context.DeadlineExceeded
	}
	return err
}

// Deadline returns a child of parent that ends d of clock time from now. Unlike
// context.WithTimeout it does not run down while the clock is paused: it waits
// for the resume and then for what is left.
func (c *PausableClock) Deadline(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	inner, cancel := context.WithCancelCause(parent)
	ctx := &deadlineCtx{Context: inner, cancel: cancel}
	end := c.Now().Add(d)
	go func() {
		for {
			c.mu.Lock()
			changed := c.changed
			paused := c.pauses > 0
			left := end.Sub(c.nowLocked())
			c.mu.Unlock()
			if !paused && left <= 0 {
				cancel(context.DeadlineExceeded)
				return
			}
			var timer <-chan time.Time
			var t *time.Timer
			if !paused {
				t = time.NewTimer(left)
				timer = t.C
			}
			select {
			case <-inner.Done():
				if t != nil {
					t.Stop()
				}
				return
			case <-changed: // paused or resumed: recompute
			case <-timer:
			}
			if t != nil {
				t.Stop()
			}
		}
	}()
	return ctx, func() { cancel(context.Canceled) }
}

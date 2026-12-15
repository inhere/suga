package web

import (
	"context"
	"sync"
	"time"

	"github.com/inhere/suga/internal/host"
)

// idleLoop releases idle sessions until ctx ends.
func (t *hostTable) idleLoop(ctx context.Context) {
	tick := time.NewTicker(t.idleEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			t.checkIdle()
		}
	}
}

// idleNow is whether the session could be released right now: State idle, no
// open question, no stream watching, no running background task. The task list
// is read from the task manager at the moment of the check (with
// tasks.wake_on_exit off a task end does not send a State).
func (t *hostTable) idleNow(h *webHost) bool {
	st, ok := h.fe.StateSnapshot()
	if !ok || st.Phase != string(host.PhaseIdle) {
		return false
	}
	if h.fe.HasPending() || t.s.bcast.subscribers(h.id) > 0 {
		return false
	}
	if tm := h.rt.Options.Tasks; tm != nil && len(tm.Running(h.id)) > 0 {
		return false
	}
	return true
}

// checkIdle is one pass of the idle release: sessions idle for idleAfter are
// marked "releasing" under the table lock, then closed outside it.
func (t *hostTable) checkIdle() {
	now := t.now()
	var due []*webHost
	for _, h := range t.snapshot() {
		idle := t.idleNow(h)
		t.hMu.Lock()
		switch {
		case h.releasing:
		case !idle:
			h.idleSince = time.Time{}
		case h.idleSince.IsZero():
			h.idleSince = now
		case now.Sub(h.idleSince) >= t.idleAfter:
			h.releasing = true
			due = append(due, h)
		}
		t.hMu.Unlock()
	}
	for _, h := range due {
		go t.release(h)
	}
}

// release closes one session marked releasing. beginClose re-checks under the
// input lock that nothing arrived since the check; false gives the release up.
func (t *hostTable) release(h *webHost) {
	h.ownClose.Store(true)
	if !h.fe.beginClose() {
		h.ownClose.Store(false)
		t.hMu.Lock()
		h.releasing = false
		h.idleSince = time.Time{}
		t.hMu.Unlock()
		return
	}
	// Outside hMu: Close runs the SessionEnd hook.
	h.sess.Close(host.CloseExit)
	<-h.finished
}

// closeAll is the server exit: every session is marked closing (so sends are
// refused even mid-turn) and closed concurrently (an idle session's SessionEnd
// hook runs in the caller, so closing one by one would exceed the limit), then
// waited for until ctx ends.
func (t *hostTable) closeAll(ctx context.Context) {
	t.hMu.Lock()
	t.closed = true
	all := make([]*webHost, 0, len(t.m))
	for _, h := range t.m {
		all = append(all, h)
	}
	t.hMu.Unlock()

	var wg sync.WaitGroup
	for _, h := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A session still opening is closed once it is open.
			select {
			case <-h.ready:
			case <-ctx.Done():
				return
			}
			if h.openErr != nil {
				return
			}
			h.ownClose.Store(true)
			h.fe.markClosing()
			h.sess.Close(host.CloseExit)
			select {
			case <-h.finished:
			case <-ctx.Done():
				t.s.log.Warn("web session did not finish closing in time", "session", h.id)
			}
		}()
	}
	wg.Wait()
}

package host

import (
	"context"
	"github.com/inhere/suga/pkg/agentcore/api"
	"sync"
	"testing"
	"time"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
)

// testCtx is a context that ends with the test or after 30 seconds.
func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// eventSink keeps the host events the recording hooks write.
type eventSink struct {
	mu     sync.Mutex
	events []personal.HostEvent
}

func (s *eventSink) RecordEvent(_ context.Context, _ string, ev personal.HostEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
}

func (s *eventSink) all() []personal.HostEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]personal.HostEvent(nil), s.events...)
}

// fakeStopWait is a Stop wait the test drives: done delivers its result,
// interrupt runs on Interrupt and lost is the undelivered reply it reports.
type fakeStopWait struct {
	done      chan sugahooks.Result
	interrupt func()
	lost      string
}

func (w *fakeStopWait) Done() <-chan sugahooks.Result { return w.done }
func (w *fakeStopWait) Interrupt(context.Context) string {
	w.interrupt()
	return w.lost
}

// waitFor polls cond for up to 10 seconds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition never became true")
}

// testCtxWithSession is testCtx carrying the session id the task manager keys by.
func testCtxWithSession(t *testing.T, id string) context.Context {
	return api.WithSessionID(testCtx(t), id)
}

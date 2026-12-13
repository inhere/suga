package chat

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/inhere/suga/internal/personal"
)

// testCtx is a hang guard for a test's blocking call: 30s, with the cancel
// wired into t.Cleanup. It bounds a broken test instead of measuring any
// latency, so it never tightens the timing a test asserts on.
func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// eventSink keeps the host events a recording gate or hook client writes.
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

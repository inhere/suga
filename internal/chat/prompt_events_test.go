package chat

import (
	"github.com/inhere/suga/internal/host"
	"testing"
	"time"
)

// recvPrompt waits up to d for the next event of a prompt read (the line, the
// activity of its first byte or its error); ok=false when none arrived.
func recvPrompt(s *chatInputSource, d time.Duration) (chatInputEvent, bool) {
	select {
	case in := <-s.lineCh:
		return chatInputEvent{line: in.Text}, true
	case <-s.activityCh:
		return chatInputEvent{activity: true}, true
	case err := <-s.errCh:
		return chatInputEvent{err: err}, true
	case <-time.After(d):
		return chatInputEvent{}, false
	}
}

// mustPrompt is recvPrompt that fails the test when nothing arrives.
func mustPrompt(t *testing.T, s *chatInputSource) chatInputEvent {
	t.Helper()
	event, ok := recvPrompt(s, 10*time.Second)
	if !ok {
		t.Fatal("no prompt event")
	}
	return event
}

// promptQueued is how many events of a prompt read wait unconsumed.
func promptQueued(s *chatInputSource) int { return len(s.lineCh) + len(s.activityCh) + len(s.errCh) }

// mustTake takes the oldest queued delivery, waiting briefly for it.
func mustTake(t *testing.T, inbox *host.Inbox) host.Queued {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if d, ok := inbox.Take(); ok {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatal("no queued delivery")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

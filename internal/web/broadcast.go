package web

import (
	"encoding/json"
	"sync"
)

// subQueueSize is the bounded send queue of one stream subscription.
const subQueueSize = 64

// streamEvent is one in-memory event forwarded to the stream as-is. Name is
// the SSE event name (delta, tool, turn, pending, notice, ...) and Data the
// JSON payload. These events carry no resume cursor.
type streamEvent struct {
	Name string
	Data json.RawMessage
}

type subscription struct {
	ch chan streamEvent
}

// broadcaster is the in-process subscription table: the web front end (T12)
// publishes the in-memory events of a session it hosts, every stream of that
// session receives them.
type broadcaster struct {
	mu   sync.Mutex
	subs map[string]map[*subscription]struct{}
}

func newBroadcaster() *broadcaster {
	return &broadcaster{subs: map[string]map[*subscription]struct{}{}}
}

// Subscribe registers a stream for a session. The returned channel is closed
// when the subscription is dropped because its queue overflowed (the page
// reconnects and catches up from stored entries) or when cancel is called.
// cancel is idempotent.
func (b *broadcaster) Subscribe(sessionID string) (<-chan streamEvent, func()) {
	sub := &subscription{ch: make(chan streamEvent, subQueueSize)}
	b.mu.Lock()
	if b.subs[sessionID] == nil {
		b.subs[sessionID] = map[*subscription]struct{}{}
	}
	b.subs[sessionID][sub] = struct{}{}
	b.mu.Unlock()
	return sub.ch, func() {
		b.mu.Lock()
		b.dropLocked(sessionID, sub)
		b.mu.Unlock()
	}
}

// Publish hands ev to every subscriber of the session without ever blocking:
// a subscriber whose queue is full is dropped (its channel closed).
func (b *broadcaster) Publish(sessionID string, ev streamEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for sub := range b.subs[sessionID] {
		select {
		case sub.ch <- ev:
		default:
			b.dropLocked(sessionID, sub)
		}
	}
}

// subscribers is the live subscription count of a session (tests).
func (b *broadcaster) subscribers(sessionID string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs[sessionID])
}

// dropLocked removes sub and closes its channel exactly once: the map entry
// is the single owner of the close. Caller holds b.mu.
func (b *broadcaster) dropLocked(sessionID string, sub *subscription) {
	set := b.subs[sessionID]
	if _, ok := set[sub]; !ok {
		return
	}
	delete(set, sub)
	if len(set) == 0 {
		delete(b.subs, sessionID)
	}
	close(sub.ch)
}

package chat

import (
	"github.com/inhere/suga/internal/host"
)

// The receiving side of reliable delivery (design 2026-10-22
// session-message-delivery, phase 1): one turn carries up to host's merge limit of
// queued messages (host.Inbox.Next), and the fate of each of them is reported to its
// sender when the turn ends.

// takeTurnDeliveries hands over the queue deliveries the turn about to run carries
// and clears them: their receipt is sent when that turn ends.
func (s *chatState) takeTurnDeliveries() []host.Queued {
	deliveries := s.turnDeliveries
	s.turnDeliveries = nil
	return deliveries
}

// settleTurnDeliveries reports the fate of the messages a turn carried (design D2):
// a completed turn processed every one of them (heldIDs are the messages an earlier
// failure held for this turn, which it just ran as its context); a failed or
// cancelled turn failed them instead, and holds what is still queued for the
// person's next turn - nothing is retried on its own, so a sender always sees the
// failure rather than a silent second attempt.
func (s *chatState) settleTurnDeliveries(deliveries []host.Queued, heldIDs []string, completed bool) {
	s.source.inbox.Settle(deliveries, heldIDs, completed)
	if completed {
		return
	}
	// A turn cut short because chat itself is ending (SIGTERM, the input closed) is
	// no failure barrier: the queued messages stay queued, and the exit path reports
	// them as discarded (design step 5) instead of holding them for a person who is
	// leaving.
	if s.ctx != nil && s.ctx.Err() != nil {
		return
	}
	s.holdQueuedDeliveries()
}

// holdQueuedDeliveries is the failure barrier (design D2): the messages a failed turn
// never took leave the queue for sessionHeld, so the person's next turn carries them
// instead of a retry loop with the sender. It returns how many were moved.
func (s *chatState) holdQueuedDeliveries() int {
	return s.source.inbox.HoldQueued(func(delivery host.Queued) {
		s.sess.HoldSessionMessage(delivery.Line)
		s.sess.HoldSessionMessageID(delivery.ID)
	})
}

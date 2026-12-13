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

// deliveryRefs names the queue deliveries a turn carries for the host's
// turn_input event.
func deliveryRefs(deliveries []host.Queued) []host.Delivery {
	out := make([]host.Delivery, 0, len(deliveries))
	for _, d := range deliveries {
		out = append(out, host.Delivery{ID: d.ID, From: d.From})
	}
	return out
}

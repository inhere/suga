package chat

import (
	"fmt"
	"strings"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
)

// The message state table of the chat input source lives in host.Inbox (design
// session-message-delivery D1/D4); chat only labels the message.

// enqueueDelivery is what both delivery entry points run: it labels the message,
// dedupes it by ID and queues it (host.Inbox.Enqueue).
func (s *chatInputSource) enqueueDelivery(id string, waitProcessed bool, text, from, fromName string, hops int, images []agentcore.ImagePart) (bool, <-chan error, error) {
	if strings.TrimSpace(text) == "" {
		return false, nil, fmt.Errorf("delivery text is empty")
	}
	settled := make(chan error, 1)
	line := deliveryLine(text, from)
	if strings.HasPrefix(from, process.SessionFromPrefix) {
		// A message of another session names the peer and its full ID, so the model
		// reads it as a request or report of a companion, not as the person's own
		// instruction (design session_message "来源标记").
		line = sessionDeliveryLine(text, from, fromName)
	}
	return s.inbox.Enqueue(host.Queued{Line: line, From: from, Injected: true, Settled: settled, Images: images, FromName: fromName, Hops: hops, ID: id, DeferSettle: waitProcessed})
}

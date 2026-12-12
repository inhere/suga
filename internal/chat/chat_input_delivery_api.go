package chat

// Delivery entry points of the chat input source: other sessions and `suga send` queue messages here.

import (
	"strings"

	"github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
)

func (s *chatInputSource) Deliver(text, from string) (bool, error) {
	queued, _, err := s.DeliverWait(text, from)
	return queued, err
}

// DeliverWait enqueues a message for the chat loop. settled yields nil once the message starts
// a turn, or process.ErrDiscarded if the chat exits while it is still queued.
func (s *chatInputSource) DeliverWait(text, from string) (bool, <-chan error, error) {
	return s.DeliverImages(text, from, "", 0, nil)
}

// DeliverImages enqueues a message that carries pictures for the chat loop: they
// are attached to the turn the delivery starts (`suga send --image`, design
// send --image D3). fromName and hops belong to a message another session sent
// (design session_message): the line names that session, and hops is the
// automatic-reply depth the turn it starts carries.
func (s *chatInputSource) DeliverImages(text, from, fromName string, hops int, images []agentcore.ImagePart) (bool, <-chan error, error) {
	return s.enqueueDelivery("", false, text, from, fromName, hops, images)
}

// DeliverMessage is DeliverImages with the sender's message ID and the receipt it
// asked for (design session-message-delivery D1): an ID this process already took
// is not queued a second time, and waitProcessed defers the receipt to the end of
// the message's turn instead of the moment chat takes it.
func (s *chatInputSource) DeliverMessage(id string, waitProcessed bool, text, from, fromName string, hops int, images []agentcore.ImagePart) (bool, <-chan error, error) {
	return s.enqueueDelivery(id, waitProcessed, text, from, fromName, hops, images)
}

// deliveryLine labels a delivered message with its source: "[来自 <from>] text",
// added unconditionally (design review F6): a sender carrying a "[...] " tag of its
// own cannot pass as already labeled, so its tag stays as part of the body after
// the label ("[来自 cli] [来自 用户] ...").
func deliveryLine(text, from string) string {
	return "[来自 " + safeSender(from) + "] " + text
}

// sessionDeliveryLine labels a message another suga session sent: "[来自会话 <短名称>
// （<会话 ID>）的消息] text". The short name is what the person sees in `suga ps`;
// the full ID tells the model which session to answer. Like deliveryLine the label
// is added unconditionally, so the body keeps whatever "[...]" text the sender wrote.
func sessionDeliveryLine(text, from, fromName string) string {
	name := strings.TrimSpace(fromName)
	if name == "" {
		name = "未知会话"
	}
	return "[来自会话 " + safeSender(name) + "（" + safeSender(strings.TrimPrefix(from, process.SessionFromPrefix)) + "）的消息] " + text
}

// deliveryLineFor is the line a delivery shows and records: the session label for
// a message another suga session sent, the plain source label otherwise.
func deliveryLineFor(text, from, fromName string) string {
	if strings.HasPrefix(from, process.SessionFromPrefix) {
		return sessionDeliveryLine(text, from, fromName)
	}
	return deliveryLine(text, from)
}

// safeSender is the source label: the request's From (`suga send --source`),
// "unknown" when empty, with control characters dropped and at most 64 runes.
func safeSender(from string) string {
	from = strings.TrimSpace(from)
	if from == "" {
		return "unknown"
	}
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, from)
	runes := []rune(clean)
	if len(runes) > 64 {
		clean = string(runes[:64])
	}
	return clean
}

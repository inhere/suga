package host

import (
	"strings"

	"github.com/inhere/suga/internal/personal/process"
)

// DeliveryLine labels a delivered message with its source: "[来自 <from>] text",
// added unconditionally (design review F6): a sender carrying a "[...] " tag of its
// own cannot pass as already labeled, so its tag stays as part of the body after
// the label ("[来自 cli] [来自 用户] ...").
func DeliveryLine(text, from string) string {
	return "[来自 " + SafeSender(from) + "] " + text
}

// SessionDeliveryLine labels a message another suga session sent: "[来自会话 <短名称>
// （<会话 ID>）的消息] text". The short name is what the person sees in `suga ps`;
// the full ID tells the model which session to answer. Like DeliveryLine the label
// is added unconditionally, so the body keeps whatever "[...]" text the sender wrote.
func SessionDeliveryLine(text, from, fromName string) string {
	name := strings.TrimSpace(fromName)
	if name == "" {
		name = "未知会话"
	}
	return "[来自会话 " + SafeSender(name) + "（" + SafeSender(strings.TrimPrefix(from, process.SessionFromPrefix)) + "）的消息] " + text
}

// DeliveryLineFor is the line a delivery shows and records: the session label for
// a message another suga session sent, the plain source label otherwise.
func DeliveryLineFor(text, from, fromName string) string {
	if strings.HasPrefix(from, process.SessionFromPrefix) {
		return SessionDeliveryLine(text, from, fromName)
	}
	return DeliveryLine(text, from)
}

// SafeSender is the source label: the request's From (`suga send --source`),
// "unknown" when empty, with control characters dropped and at most 64 runes.
func SafeSender(from string) string {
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

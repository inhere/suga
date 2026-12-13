package chat

import (
	"strings"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
)

// The receiving side of session_message lives in host (host.Session.Deliver and its
// held-message queue); chat only words what the person sees of it.

// sessionQueuedHint is what chat shows the person when a session message was held:
// nothing ran, the message waits for their next input.
func sessionQueuedHint(fromName string, hops int) string {
	return sessionQueuedHintWithTranslator(nil, fromName, hops)
}

func sessionQueuedHintWithTranslator(t i18n.Translator, fromName string, hops int) string {
	t = trOf(t)
	name := strings.TrimSpace(fromName)
	if name == "" {
		name = t.T("status.session.unknown")
	}
	return t.T("status.session.queued", map[string]any{"name": host.SafeSender(name), "hops": hops})
}

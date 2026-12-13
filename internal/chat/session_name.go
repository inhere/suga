package chat

import "github.com/inhere/suga/internal/i18n"

// sessionLine is what chat prints for :session: the session id and, once the
// local session socket is registered, the short name `suga send --session <name>`
// accepts.
func sessionLine(sessionID, shortName string, t i18n.Translator) string {
	line := "session id: " + sessionID
	if shortName != "" {
		line += " · " + trOf(t).T("status.banner.session", map[string]any{"name": shortName})
	}
	return line
}

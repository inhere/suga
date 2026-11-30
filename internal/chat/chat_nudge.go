package chat

import (
	"strings"

	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
)

// nudgeCheck evaluates the "stopped too early" rules for a normally finished
// turn. By default (hint mode) it only shows the rule hits as one gray line and
// remembers the evidence for `:go`; chat pushes the model back only when the
// person asks (`:go`) or switched to `:nudge auto` (design
// docs/design/2026-11-30-chat-go-nudge-design.md, first written in
// docs/design/2026-10-22-nudge-design.md). The returned findings are the ones
// this turn should push now (always nil until auto mode is wired in).
func (s *chatState) nudgeCheck(result personal.RunResult) (push []personal.NudgeFinding) {
	if s.nudge.getMode() == nudgeModeOff {
		// Off checks nothing: no evidence, no trace event, no line.
		return nil
	}
	findings := s.runner.NudgeFindings(s.ctx, s.sessionID, result)
	s.nudge.last = findings
	if len(findings) == 0 {
		return nil
	}
	s.recordNudge(nil, findings)
	s.render.Hint("⚠ " + nudgeHintText(findings) + " " + s.tr().T("status.nudge.hint_go"))
	return nil
}

// nudgeHintText is the hint line's text without the marker, for tests and hosts
// that render it themselves. Evidence can carry workspace or model text, so each
// piece is cleaned of terminal control sequences and cut to 120 runes at most.
func nudgeHintText(findings []personal.NudgeFinding) string {
	reasons := make([]string, 0, len(findings))
	for _, finding := range findings {
		reasons = append(reasons, truncateRunes(termtext.Clean(finding.Evidence), nudgeShowRunes))
	}
	return strings.Join(reasons, "；")
}

package chat

import (
	"strings"

	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
)

// nudgeCheck evaluates the "stopped too early" rules for a normally finished
// turn. In hint mode (the default) it only shows the rule hits as one gray line
// and remembers the evidence for `:go`; chat pushes the model back only when the
// person asks (`:go`) or switched to `:nudge auto` (design
// docs/design/2026-11-30-chat-go-nudge-design.md, first written in
// docs/design/2026-10-22-nudge-design.md). hasBacks reports messages the person
// inserted into the turn that run next. A non-empty push is what auto mode wants
// to push now, with all of the turn's evidence; nothing is traced or shown for
// it yet - runOneTurn does that once it knows the push really happens.
func (s *chatState) nudgeCheck(result personal.RunResult, hasBacks bool) (push, all []personal.NudgeFinding) {
	mode := s.nudge.getMode()
	if mode == nudgeModeOff {
		// Off checks nothing: no evidence, no trace event, no line.
		return nil, nil
	}
	findings := s.runner.NudgeFindings(s.ctx, s.sessionID, result)
	s.nudge.last = findings
	if len(findings) == 0 {
		return nil, nil
	}
	push = decideAutoPush(autoPushInput{
		mode: mode, keyboardChain: s.nudge.chainKeyboard, asks: personal.NudgeAsks(result.Output),
		hasBacks: hasBacks, hasFollowUp: s.hasFollowUp(), findings: findings, pushed: s.nudge.pushed,
	})
	if len(push) > 0 {
		return push, findings
	}
	// Hint mode, or auto at its limit / on a chain it must not continue.
	s.recordNudge(nil, findings)
	s.showNudgeHint(findings)
	return nil, nil
}

// showNudgeHint is the gray hint line: the evidence and how to continue.
func (s *chatState) showNudgeHint(findings []personal.NudgeFinding) {
	s.render.Hint("⚠ " + nudgeHintText(findings) + " " + s.tr().T("status.nudge.hint_go"))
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

package chat

import (
	"context"
	"slices"
	"strings"

	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
)

// nudgeDecide evaluates the "stopped too early" rules for a normally finished
// turn, before the turn's input line ends (runOneTurn). In hint mode (the
// default) nothing is pushed: nudgeShow later shows the rule hits as one gray
// line and the evidence stays for `:go`; chat pushes the model back only when
// the person asks (`:go`) or switched to `:nudge auto` (design
// docs/design/2026-11-30-chat-go-nudge-design.md, first written in
// docs/design/2026-10-22-nudge-design.md).
//
// In auto mode, when the rules leave nothing to push and the person has not
// queued or inserted anything, the stall judge (personal.StallFinding) may be
// asked whether the model stopped half way; its "continue" joins the evidence.
// The judgement is cancelled with the turn's context (Esc, single Ctrl-C while
// steering is on). It is dropped when a message was queued or inserted, or the
// mode changed, while it ran. A non-empty push is what auto mode wants to push
// now, with all of the turn's evidence; nothing is traced or shown for it yet -
// runOneTurn does that once it knows the push really happens.
func (s *chatState) nudgeDecide(ctx context.Context, result personal.RunResult, turn *turnInput) (push, all []personal.NudgeFinding) {
	if s.nudge.chain.active {
		// A go chain turn: the chain's exit decides (chat_go_chain.go); this only
		// prepares its material, before the off check since `:nudge off` still
		// lets a chain follow its plan. Nothing is pushed or hinted from here.
		s.goChainDecide(ctx, result, turn)
		return nil, nil
	}
	mode := s.nudge.getMode()
	if mode == nudgeModeOff {
		// Off checks nothing: no evidence, no trace event, no line.
		return nil, nil
	}
	findings := s.runner.NudgeFindings(s.ctx, s.sessionID, result)
	s.nudge.last = findings
	// Messages the person inserted into the turn that run next: the ones the turn
	// handed back plus the ones it has not taken so far.
	inserted := len(result.ReturnedSteers) + turn.unacceptedCount()
	asks := personal.NudgeAsks(result.Output)
	push = decideAutoPush(autoPushInput{
		mode: mode, keyboardChain: s.nudge.chainKeyboard, asks: asks,
		hasBacks: inserted > 0, hasFollowUp: s.hasFollowUp(), chainStopped: s.nudge.chain.stoppedThisChain, findings: findings, pushed: s.nudge.pushed,
	})
	if len(push) > 0 {
		return push, findings
	}
	// The judge only runs where a push could follow: the same gates as
	// decideAutoPush, and no pushable rule evidence left (a limit or --verify
	// like filter counts as none).
	if mode != nudgeModeAuto || !s.nudge.chainKeyboard || asks || inserted > 0 || s.hasFollowUp() || s.nudge.chain.stoppedThisChain {
		return nil, findings
	}
	s.render.Judging(s.tr().T("status.nudge.judging"))
	finding, ok := s.askStall(ctx, result)
	s.render.endThinking()
	if !ok {
		return nil, findings
	}
	all = append(slices.Clone(findings), *finding)
	s.nudge.last = all
	// Re-check what the person may have done while the judge ran: a queued or
	// inserted message runs first, and a mode change is the person's decision.
	if s.hasFollowUp() || s.nudge.getMode() != nudgeModeAuto || turn.unacceptedCount() > 0 {
		return nil, all
	}
	return personal.NudgePushes([]personal.NudgeFinding{*finding}, s.nudge.pushed, false), all
}

// askStall calls the stall judge for auto mode (through judgeStall, which tests
// replace): only its "continue" is a finding. The request is the latest one
// typed at the keyboard.
func (s *chatState) askStall(ctx context.Context, result personal.RunResult) (*personal.NudgeFinding, bool) {
	v := s.judgeStall(ctx, result, personal.StallInput{UserRequest: s.stallRequest(ctx), Pushed: s.nudge.pushed})
	return v.Finding, v.Decision == "continue" && v.Finding != nil
}

// nudgeShow is the display half of the check, run after the turn's input line
// ended: evidence that is not pushed (hint mode, auto at its limit, a chain it
// must not continue, a judgement dropped) is traced and shown as one hint line.
func (s *chatState) nudgeShow(push, all []personal.NudgeFinding) {
	if len(push) > 0 || len(all) == 0 {
		return
	}
	s.recordNudge(nil, all)
	s.showNudgeHint(all)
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

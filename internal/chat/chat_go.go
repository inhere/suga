package chat

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
)

// This file is chat's side of the "stopped too early" check beyond the hint line
// (design docs/design/2026-11-30-chat-go-nudge-design.md): `:go` asks the model to
// carry on, `:nudge` switches the session's check mode. Both are keyboard
// commands; a delivered or hook-supplied line is never one (chat.go).

const (
	goCmd    = ":go"
	nudgeCmd = ":nudge"
)

// goNoteLimit is how many items each part of the :go note lists, and
// nudgeShowRunes the rune limit of one piece of evidence shown or noted;
// truncateRunes appends "..." after it, so the item stays within 120 runes.
const (
	goNoteLimit    = 8
	nudgeShowRunes = 117
)

// nudgeMode is what chat does with a hit of the check.
type nudgeMode int32

const (
	// nudgeModeHint (the zero value, chat's default) only shows a hint line.
	nudgeModeHint nudgeMode = iota
	// nudgeModeAuto pushes the model back on a keyboard-started turn chain.
	nudgeModeAuto
	// nudgeModeOff does not check at all (no trace event, no line).
	nudgeModeOff
)

func (m nudgeMode) String() string {
	switch m {
	case nudgeModeAuto:
		return "auto"
	case nudgeModeOff:
		return "off"
	}
	return "hint"
}

// Where the current mode came from, for the `:nudge` display.
const (
	nudgeSourceConfig int32 = iota
	nudgeSourceSession
)

// nudgeState is the check state of one chat process. The mode is atomic: a
// `:nudge` typed during a turn is run by the input goroutine while the turn
// goroutine reads it. Every other field belongs to the main (turn) goroutine.
type nudgeState struct {
	mode       atomic.Int32
	modeSource atomic.Int32
	// last is the evidence of the last normally finished, checked turn; it is
	// cleared when a turn starts and by :compact/:rewind/:undo.
	last []personal.NudgeFinding
	// note is the `:go 文字` attachment the next turn takes (SystemContext).
	note string
	// nextPush marks the coming turn as a push turn: it does not take the held
	// session messages and does not restart the chain. It is how `:go` and the
	// auto exit hand that over to the next PrepareTurn.
	nextPush bool
	// chainKeyboard is true while the running turn chain was started at the
	// keyboard (auto only continues such chains: a turn a delivery, a Stop reply
	// or a session message started must never be continued without a person).
	chainKeyboard bool
	// pushed counts the pushes of the current chain per bucket
	// (personal.NudgePushBucket); a keyboard-started turn resets it.
	pushed map[string]int
	// request is the latest request typed at the keyboard (`:go 文字` counts, an
	// injected turn does not overwrite it): the stall judge reads it as what the
	// person asked for.
	request string
	// hadTurn says the session has a finished turn, so `:go` without evidence has
	// something to continue. hadTurnKnown caches the store lookup (made once, the
	// first time it is needed); a finished turn sets both.
	hadTurn, hadTurnKnown bool
	// chain is the go chain `:go` opens (chat_go_chain.go).
	chain goChain
}

func (n *nudgeState) getMode() nudgeMode { return nudgeMode(n.mode.Load()) }

// initNudgeMode sets the starting mode from agents.nudge_chat; an invalid value
// is reported once and the mode stays hint.
func (s *chatState) initNudgeMode() {
	mode, err := appconfig.ReadNudgeChatSetting()
	if err != nil {
		s.render.Notice(err.Error())
	}
	s.nudge.mode.Store(int32(nudgeModeHint))
	if mode == "auto" {
		s.nudge.mode.Store(int32(nudgeModeAuto))
	}
	s.nudge.modeSource.Store(nudgeSourceConfig)
}

// clearNudgeEvidence forgets the last turn's evidence: what it described is gone
// (a new turn, :compact, :rewind, :undo).
func (s *chatState) clearNudgeEvidence() { s.nudge.last = nil }

// recordNudge is the one place a push or a hint is counted and traced: every
// finding of pushed is a trace "pushed" event and counts in its bucket, every
// finding of hinted a "hinted" one.
func (s *chatState) recordNudge(pushed, hinted []personal.NudgeFinding) {
	if len(pushed) > 0 && s.nudge.pushed == nil {
		s.nudge.pushed = map[string]int{}
	}
	for _, finding := range pushed {
		s.nudge.pushed[personal.NudgePushBucket(finding.Kind)]++
		personal.RecordNudge(s.ctx, s.runner, s.sessionID, personal.NudgeActionPushed, finding)
	}
	for _, finding := range hinted {
		personal.RecordNudge(s.ctx, s.runner, s.sessionID, personal.NudgeActionHinted, finding)
	}
}

// beginNudgeTurn runs at the start of a turn. It reports whether the turn is a
// push turn (a `:go` or auto push, see nextPush) and whether it opens a go chain
// (`:go`, with or without text), keeps the chain state in step and drops the
// evidence of the turn before.
func (s *chatState) beginNudgeTurn(injected bool) (push, opening bool) {
	push = s.nudge.nextPush
	s.nudge.nextPush = false
	opening = s.nudge.chain.opening
	c := &s.nudge.chain
	c.material = nil
	switch {
	case opening:
		s.openGoChain()
	case !push && c.active:
		// Any turn that is not the chain's own (a typed line, a Tab-queued
		// message, a delivery) means the person or the world stepped in.
		s.endGoChain(goStopUser, true)
	}
	if !injected && !push && !opening {
		// A keyboard turn: auto may push again after a chain stopped.
		c.stoppedThisChain = false
	}
	switch {
	case push:
		// A push turn continues the chain it belongs to.
	case injected:
		s.nudge.chainKeyboard = false
	default:
		s.nudge.chainKeyboard = true
		s.nudge.pushed = nil
	}
	s.clearNudgeEvidence()
	return push, opening
}

// sessionHadTurn reports whether the session already has an answered turn,
// read from the store the first time (a --resume session counts, an existing
// session without a turn does not) and kept in step by finished turns.
func (s *chatState) sessionHadTurn() bool {
	if !s.nudge.hadTurnKnown {
		s.nudge.hadTurnKnown = true
		reply, _, err := s.runner.LastReply(s.ctx, s.sessionID)
		s.nudge.hadTurn = err == nil && reply != ""
	}
	return s.nudge.hadTurn
}

// takeNudgeNote hands the `:go 文字` attachment to the turn that starts now.
func (s *chatState) takeNudgeNote() string {
	note := s.nudge.note
	s.nudge.note = ""
	return note
}

// isGoCommand recognizes :go and its text.
func isGoCommand(line string) bool {
	return line == goCmd || strings.HasPrefix(line, goCmd+" ")
}

// isNudgeCommand recognizes :nudge and its argument.
func isNudgeCommand(line string) bool {
	return line == nudgeCmd || strings.HasPrefix(line, nudgeCmd+" ")
}

// goTurn builds the turn `:go [text]` starts (design D1). ok is false when no
// turn starts (nothing to continue); the caller then returns to the prompt.
func (s *chatState) goTurn(arg string) (line string, injected, ok bool) {
	arg = strings.TrimSpace(arg)
	steps := s.runner.OpenPlanSteps(s.ctx, s.sessionID)
	evidence := s.nudge.last
	if arg != "" {
		// The person's own words are the request: Prompt is exactly them, and
		// what suga knows rides along as a note in the turn's SystemContext, so
		// the timeline and the "recent requests" never see the note.
		s.nudge.note = goNote(steps, evidence)
		// The judge reads the original request plus what the person added now;
		// nudge.request itself is not replaced (PrepareTurn skips an opening turn).
		s.nudge.request = appendRequest(s.nudge.request, "（用户追加："+arg+"）")
		s.nudge.chain.opening, s.nudge.chain.withText = true, true
		return arg, false, true
	}
	switch {
	case len(evidence) > 0:
		line = personal.NudgePrompt(evidence)
		s.recordNudge(evidence, nil)
	case len(steps) > 0:
		line = goPlanPrompt(steps)
		s.recordNudge([]personal.NudgeFinding{{
			Rule: "go-plan", Kind: personal.NudgeKindPlanOpen,
			Evidence: fmt.Sprintf("计划还有 %d 项未完成", len(steps)),
		}}, nil)
	case s.sessionHadTurn():
		// Nothing the rules can name: the person still asks to go on, so send the
		// generic continue request (counted in the promise bucket like any push).
		line = goContinuePrompt
		s.recordNudge([]personal.NudgeFinding{{
			Rule: personal.NudgeRuleGoContinue, Kind: personal.NudgeKindStall, Evidence: "手动继续",
		}}, nil)
	default:
		s.render.Hint(s.tr().T("status.go.nothing"))
		return "", false, false
	}
	// A push at the keyboard is the first push of a keyboard chain: the chain is
	// marked now (the turn is injected, so it would not mark itself) and the
	// counts are kept, so auto cannot push past the limits afterwards.
	s.nudge.chainKeyboard = true
	s.nudge.nextPush = true
	s.nudge.chain.opening, s.nudge.chain.withText = true, false
	return line, true, true
}

// goContinuePrompt is the `:go` request when no rule and no plan step names
// what is left: the model decides whether anything is.
const goContinuePrompt = "[继续] 请接着上一回合没做完的工作继续；已经做完时说明结果后结束。"

// goPlanPrompt asks the model to continue the open plan steps.
func goPlanPrompt(steps []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[继续] 计划还有 %d 步未完成：\n", len(steps))
	for _, step := range steps {
		fmt.Fprintf(&b, "- %s\n", step)
	}
	b.WriteString("请继续完成，或说明为什么不需要继续。")
	return b.String()
}

// goNote is the "[suga 附]" attachment of `:go 文字`: the open plan steps and the
// last check's evidence, at most goNoteLimit of each and 120 runes per item. ""
// when there is neither.
func goNote(steps []string, evidence []personal.NudgeFinding) string {
	var parts []string
	if len(steps) > 0 {
		parts = append(parts, "计划未完成："+joinShown(steps, goNoteLimit))
	}
	if len(evidence) > 0 {
		items := make([]string, 0, len(evidence))
		for _, finding := range evidence {
			items = append(items, finding.Evidence)
		}
		parts = append(parts, "上一回合收工检查："+joinShown(items, goNoteLimit))
	}
	if len(parts) == 0 {
		return ""
	}
	return "[suga 附] " + strings.Join(parts, "；")
}

// joinShown cleans each item of terminal control sequences (evidence can carry
// workspace or model text), cuts it to nudgeShowRunes runes plus "..." and joins
// the first limit of them with "；".
func joinShown(items []string, limit int) string {
	if len(items) > limit {
		items = items[:limit]
	}
	shown := make([]string, 0, len(items))
	for _, item := range items {
		shown = append(shown, truncateRunes(termtext.Clean(item), nudgeShowRunes))
	}
	return strings.Join(shown, "；")
}

// nudgeArgError is the usage text of a `:nudge` argument that is none of
// hint/auto/off ("" when it is valid, or a help ask, which commandUsageReply
// answers). Both the prompt loop and a running turn call it before changing the
// mode, so a typo never changes it.
func nudgeArgError(tr i18n.Translator, line string) string {
	_, arg := splitCommand(line)
	switch strings.ToLower(arg) {
	case "", "hint", "auto", "off", "-h", "--help":
		return ""
	}
	return tr.T("cmd.unknown.arg.usage", map[string]any{"arg": arg, "usage": commandUsageText(tr, nudgeCmd)})
}

// runNudgeCommand answers `:nudge [hint|auto|off]`: no argument shows the mode
// and where it came from, an argument changes it for this chat process. It runs
// at the prompt and while a turn runs (steering.go), so it only touches the
// atomic mode.
func (s *chatState) runNudgeCommand(line string) {
	if reply := commandUsageReply(s.tr(), line, s.dirs != nil); reply != "" {
		fmt.Fprintln(s.source, reply)
		return
	}
	if reply := nudgeArgError(s.tr(), line); reply != "" {
		fmt.Fprintln(s.source, reply)
		return
	}
	_, arg := splitCommand(line)
	arg = strings.ToLower(arg)
	if arg == "" {
		source := "status.nudge.source_config"
		if s.nudge.modeSource.Load() == nudgeSourceSession {
			source = "status.nudge.source_session"
		}
		fmt.Fprintln(s.source, s.tr().T("status.nudge.mode", map[string]any{
			"mode": s.nudge.getMode().String(), "source": s.tr().T(source),
		}))
		return
	}
	mode := map[string]nudgeMode{"hint": nudgeModeHint, "auto": nudgeModeAuto, "off": nudgeModeOff}[arg]
	// agents.nudge off wins over everything: no check runs, so auto would never
	// fire; say so instead of pretending the mode took effect.
	if mode == nudgeModeAuto {
		if on, err := appconfig.ReadNudgeSetting(); err == nil && !on {
			fmt.Fprintln(s.source, s.tr().T("status.nudge.config_off"))
			return
		}
	}
	// A mode change during a go chain is the person stepping in: the chain's exit
	// reads stopReq (an atomic, this runs on the input goroutine while a turn
	// runs) and stops with "user". Opening a chain clears it, so a change made at
	// the prompt does not touch the next chain.
	if s.nudge.getMode() != mode {
		s.nudge.chain.stopReq.Store(true)
	}
	s.nudge.mode.Store(int32(mode))
	s.nudge.modeSource.Store(nudgeSourceSession)
	fmt.Fprintln(s.source, s.tr().T("status.nudge.set", map[string]any{"mode": mode.String()}))
}

// autoPushInput is everything the auto push decision reads.
type autoPushInput struct {
	mode nudgeMode
	// keyboardChain: the turn chain was started by something typed here.
	keyboardChain bool
	// asks: the final answer ends with a question (personal.NudgeAsks).
	asks bool
	// hasBacks: messages inserted into the turn run next.
	hasBacks bool
	// hasFollowUp: a message queued with Tab runs next.
	hasFollowUp bool
	// chainStopped: a go chain stopped and no keyboard turn has started since;
	// auto stays quiet until the person types again.
	chainStopped bool
	// findings are the evidence of a normally finished turn (empty when
	// agents.nudge is off).
	findings []personal.NudgeFinding
	pushed   map[string]int
}

// decideAutoPush returns the findings auto mode pushes back now; empty means no
// push. Auto only continues a chain the person started at the keyboard: a turn a
// delivery, a Stop hook reply or a session message started must never be
// continued without a person (two sessions on auto could otherwise feed each
// other). A question at the end means the model waits for an answer, and anything
// the person queued or inserted goes first. The limits are run's.
func decideAutoPush(in autoPushInput) []personal.NudgeFinding {
	if in.mode != nudgeModeAuto || !in.keyboardChain || in.asks || in.hasBacks || in.hasFollowUp || in.chainStopped {
		return nil
	}
	return personal.NudgePushes(in.findings, in.pushed, false)
}

// autoPushTurn is the turn that follows a checked one in auto mode: it shows the
// "auto continue" line, traces the pushed evidence (the rest of the turn's
// evidence only as a hint) and returns the push turn. The host cuts a Stop hook
// wait short so its reply joins the push turn, the way typing the next line would;
// with hooks.stop_background there is no wait to cut: the push turn's own Stop ends
// the running one.
func (s *chatState) autoPushTurn(push, all []personal.NudgeFinding) *host.TurnRequest {
	var rest []personal.NudgeFinding
	for _, finding := range all {
		if !slices.Contains(push, finding) {
			rest = append(rest, finding)
		}
	}
	s.render.Hint("⚠ " + nudgeHintText(push) + " " + s.tr().T("status.nudge.auto"))
	s.recordNudge(push, rest)
	return s.pushTurn(personal.NudgePrompt(push))
}

// pushTurn is the turn the chat makes on its own (an auto push, a go chain): an
// injected line the next PrepareTurn knows as a push turn (nextPush).
func (s *chatState) pushTurn(line string) *host.TurnRequest {
	s.nudge.nextPush = true
	return &host.TurnRequest{Input: host.Input{Text: line, Injected: true}, Push: true}
}

// autoPushGate is the exit condition of an auto push, checked once the turn is
// over: something was decided to push, nothing the person inserted runs first,
// the turn completed normally (a failed or cancelled push turn must not leave a
// push behind), and chat is not being left. A message queued with Tab runs
// first as well: it may have been queued while the judge was working.
func autoPushGate(hasPush, hasBacks, hasFollowUp, completed, cancelled, exited bool) bool {
	return hasPush && !hasBacks && !hasFollowUp && completed && !cancelled && !exited
}

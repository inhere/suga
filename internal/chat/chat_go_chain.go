package chat

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
)

// This file is the go chain (design docs/design/2026-12-01-go-chain-design.md):
// `:go` opens a chain of push turns that ends by itself - the plan is done, the
// model asks, nothing moves forward, the person steps in, or 10 pushes. The
// decision is made in one place, the push exit of runOneTurn (goChainExit);
// nudgeDecide only prepares its material (the judge runs while Esc still works).

const (
	goChainLimit      = 10 // pushes per chain (user 2026-12-01)
	goNoProgressLimit = 2  // consecutive chain turns without progress
)

// The stop codes of design D3; each has a status.go.reason.<code> text.
const (
	goStopCancelled  = "cancelled"
	goStopFailed     = "failed"
	goStopCut        = "cut"
	goStopUser       = "user"
	goStopPending    = "pending"
	goStopDenied     = "denied"
	goStopAsks       = "asks"
	goStopPlanDone   = "plan_done"
	goStopLimit      = "limit"
	goStopNoProgress = "no_progress"
	goStopJudgeDone  = "judge_done"
	goStopJudgeWait  = "judge_wait"
	goStopJudgeError = "judge_error"
	goStopDone       = "done"
)

// goChain is the state of one go chain. Everything belongs to the main (turn)
// goroutine except stopReq.
type goChain struct {
	// opening is set by goTurn and consumed by beginNudgeTurn: the turn that
	// starts now opens a chain. withText: it is a `:go 文字` turn (the person's
	// own request, not itself a push).
	opening, withText bool
	// active is true from the opening turn until the chain stops.
	active bool
	// stoppedThisChain keeps auto from pushing after the chain stopped, until
	// the next keyboard turn.
	stoppedThisChain bool
	pushes, stalls   int
	// openPushes is what pushes started at (1 for an unwritten `:go`, which is
	// itself the first push; 0 for `:go 文字`): pushes-openPushes are the pushes
	// the chain made by itself, shown in the stop line.
	openPushes int
	// open is the plan at chain start (to tell the chain's own plan from an old
	// one); base is the progress baseline, re-taken after every chain turn.
	open, base personal.PlanSnapshot
	// stopReq is set by a mode-changing `:nudge` (input goroutine) and read by
	// the exit; opening a chain clears it.
	stopReq atomic.Bool
	// material is this turn's evidence and judge verdict, made by nudgeDecide
	// and consumed by the exit; reset at every turn start.
	material *goMaterial
}

// goMaterial is what nudgeDecide prepared for the exit of a chain turn.
type goMaterial struct {
	findings []personal.NudgeFinding
	verdict  *personal.StallVerdict
}

// goFacts is everything one decision reads.
type goFacts struct {
	cancelled, exiting, failed, cut, user, pending, denied, asks bool
	cur                                                          personal.PlanSnapshot
	toolOK                                                       int
	modeOff                                                      bool
}

// planOwned tells whether the plan now is the chain's: it had open steps when
// the chain started (the model is working through it), or it was rewritten
// since (a new plan, even one the model finished at once). An old plan that was
// already complete at chain start and has not been touched is not.
func (c *goChain) planOwned(cur personal.PlanSnapshot) bool {
	return c.open.Open > 0 || cur.Raw != c.open.Raw
}

// goProgress says whether this chain turn moved forward: with the chain's plan,
// a step completed or the step list changed (an explanation-only edit is not
// progress); without one, a tool call that went through.
func goProgress(c *goChain, f goFacts) bool {
	if c.planOwned(f.cur) {
		return f.cur.Completed > c.base.Completed || !slices.Equal(f.cur.Steps, c.base.Steps)
	}
	return f.toolOK > 0
}

// goStallsAfter is the consecutive no-progress count once this turn is counted.
func goStallsAfter(c *goChain, f goFacts) int {
	if goProgress(c, f) {
		return 0
	}
	return c.stalls + 1
}

// goStopCode returns the stop code of design D3 rows 1-10 in order, "" when the
// chain may go on. It reads chain only, never changes it (nudgeDecide's
// pre-check and the exit both call it).
func goStopCode(c *goChain, f goFacts) string {
	switch {
	case f.cancelled || f.exiting:
		return goStopCancelled
	case f.failed:
		return goStopFailed
	case f.cut:
		return goStopCut
	case f.user:
		return goStopUser
	case f.pending:
		return goStopPending
	case f.denied:
		return goStopDenied
	case f.asks:
		return goStopAsks
	case f.cur.Exists && c.planOwned(f.cur) && f.cur.Open == 0:
		return goStopPlanDone
	case c.pushes >= goChainLimit:
		return goStopLimit
	case goStallsAfter(c, f) >= goNoProgressLimit:
		return goStopNoProgress
	}
	return ""
}

// goChainUpdate is what one finished chain turn changes; the exit applies it once.
type goChainUpdate struct {
	pushes, stalls int
	base           personal.PlanSnapshot
}

// decideGoStep is the exit's final decision: (line, push findings) to push, or
// a stop code. It is pure apart from the returned update, which the caller
// applies once. steps are the plan's open steps (for the plan prompt).
//
// What is pushed, first non-empty (design D2): the rule evidence (not filtered
// by auto's buckets); the chain's open plan steps; the judge's "continue". The
// judge's other answers stop the chain with their own code. With the check off
// only the plan steps count.
func decideGoStep(c *goChain, f goFacts, m *goMaterial, steps []string) (line string, push []personal.NudgeFinding, stop string, next goChainUpdate) {
	if stop = goStopCode(c, f); stop != "" {
		return "", nil, stop, goChainUpdate{}
	}
	next = goChainUpdate{pushes: c.pushes + 1, stalls: goStallsAfter(c, f), base: f.cur}
	if m == nil {
		m = &goMaterial{}
	}
	switch {
	case !f.modeOff && len(m.findings) > 0:
		return personal.NudgePrompt(m.findings), m.findings, "", next
	case c.planOwned(f.cur) && len(steps) > 0:
		finding := personal.NudgeFinding{
			Rule: "go-plan", Kind: personal.NudgeKindPlanOpen,
			Evidence: fmt.Sprintf("计划还有 %d 项未完成", len(steps)),
		}
		return goPlanPrompt(steps), []personal.NudgeFinding{finding}, "", next
	case f.modeOff || m.verdict == nil:
		return "", nil, goStopDone, goChainUpdate{}
	}
	switch m.verdict.Decision {
	case "continue":
		if m.verdict.Finding != nil {
			push = []personal.NudgeFinding{*m.verdict.Finding}
			return personal.NudgePrompt(push), push, "", next
		}
		return "", nil, goStopJudgeError, goChainUpdate{}
	case "done":
		return "", nil, goStopJudgeDone, goChainUpdate{}
	case "wait":
		return "", nil, goStopJudgeWait, goChainUpdate{}
	case "error", "canceled":
		return "", nil, goStopJudgeError, goChainUpdate{}
	}
	return "", nil, goStopDone, goChainUpdate{} // skipped: screen failed or judge off
}

// appendRequest adds the person's `:go 文字` to the request the judge reads.
func appendRequest(old, add string) string {
	if old == "" {
		return add
	}
	return old + "\n" + add
}

// openGoChain starts the chain at the turn that begins now: the plan at this
// moment is both "the plan the chain started with" and the progress baseline.
// An unwritten `:go` is itself the first push; `:go 文字` is the person's own
// request, so it counts none.
func (s *chatState) openGoChain() {
	c := &s.nudge.chain
	snap := s.runner.PlanSnapshot(s.ctx, s.sessionID)
	c.active, c.stoppedThisChain = true, false
	c.stalls, c.pushes = 0, 1
	if c.withText {
		c.pushes = 0
	}
	c.openPushes = c.pushes
	c.stopReq.Store(false)
	c.open, c.base = snap, snap
	c.opening, c.withText = false, false
}

// goFactsOf gathers what the decision reads about the turn that just ended. The
// pre-check in nudgeDecide and the exit both use it, so they read the same way.
func (s *chatState) goFactsOf(ctx context.Context, result personal.RunResult, runErr error, cancelled, exiting bool, backs int) goFacts {
	c := &s.nudge.chain
	f := goFacts{
		cancelled: cancelled, exiting: exiting,
		failed:  (runErr != nil && !cancelled) || result.State == personal.RunFailed,
		cut:     result.Truncated || result.WrapUp != "" || result.EmptyFinal || result.Status == agentcore.RunYielded,
		user:    backs > 0 || s.hasFollowUp() || c.stopReq.Load(),
		denied:  len(result.DeniedTools) > 0,
		asks:    personal.NudgeAsks(result.Output) || result.State == personal.RunInputRequired,
		modeOff: s.nudge.getMode() == nudgeModeOff,
	}
	// A message waiting in the delivery queue or a task notice the main loop
	// would turn into a turn of its own; the notice only counts when wake_on_exit
	// lets chat start a turn for it (taskPending is nil otherwise). Held session
	// messages are not pending: a push turn never takes them.
	f.pending = len(s.source.deliveries) > 0 || (s.source.taskPending != nil && s.source.taskPending())
	f.cur = s.runner.PlanSnapshot(ctx, s.sessionID)
	f.toolOK = s.runner.TurnToolOK(ctx, s.sessionID, result.TurnID)
	return f
}

// goChainDecide is nudgeDecide's branch for a chain turn: it gathers the
// material of the exit's decision and, only where a push could follow, asks the
// judge (under the turn's context, so Esc cancels it). It changes no chain
// count. Nothing is pushed or shown here.
func (s *chatState) goChainDecide(ctx context.Context, result personal.RunResult, turn *turnInput) {
	c := &s.nudge.chain
	m := &goMaterial{}
	c.material = m
	if s.nudge.getMode() != nudgeModeOff {
		m.findings = s.runner.NudgeFindings(s.ctx, s.sessionID, result)
		s.nudge.last = m.findings
	}
	inserted := len(result.ReturnedSteers) + turn.unacceptedCount()
	f := s.goFactsOf(ctx, result, nil, ctx.Err() != nil, false, inserted)
	if goStopCode(c, f) != "" || f.modeOff || len(m.findings) > 0 {
		return
	}
	if c.planOwned(f.cur) && f.cur.Open > 0 {
		return // the chain's own plan steps are the push; no judge needed
	}
	s.render.Judging(s.tr().T("status.nudge.judging"))
	v := s.judgeStall(ctx, result, personal.StallInput{
		UserRequest: s.stallRequest(ctx), Pushed: s.nudge.pushed, IgnoreQuota: true,
	})
	s.render.endThinking()
	m.verdict = &v
	if v.Finding != nil {
		s.nudge.last = append(slices.Clone(m.findings), *v.Finding)
	}
}

// goChainExit is the chain's one decision point, run by runOneTurn once it
// knows whether the turn was cancelled, whether the person inserted or queued
// something and whether chat is being left. It returns the push turn, or nil
// when the chain stopped (or is not running).
func (s *chatState) goChainExit(result personal.RunResult, runErr error, cancelled, exiting bool, backs int) *steerTurn {
	c := &s.nudge.chain
	if !c.active {
		return nil
	}
	f := s.goFactsOf(s.ctx, result, runErr, cancelled, exiting, backs)
	var steps []string
	if f.cur.Open > 0 {
		steps = s.runner.OpenPlanSteps(s.ctx, s.sessionID)
	}
	line, push, stop, next := decideGoStep(c, f, c.material, steps)
	c.material = nil
	if stop != "" {
		s.endGoChain(stop, !exiting)
		return nil
	}
	c.pushes, c.stalls, c.base = next.pushes, next.stalls, next.base
	// The marker leads the line (the evidence after it can be long) and counts
	// the chain's own pushes, as the stop line does: of the 10, an unwritten
	// `:go` used the first.
	s.render.GoPush("↻ " + s.tr().T("status.go.chain_push", map[string]any{
		"n": c.pushes - c.openPushes, "limit": goChainLimit - c.openPushes,
	}) + nudgeHintText(push))
	s.recordNudge(push, nil)
	s.interruptStopWait()
	return &steerTurn{line: line, injected: true, push: true}
}

// endGoChain ends the active chain: one go_stopped trace event per chain, the
// stop line when show, and auto stays quiet until the next keyboard turn.
func (s *chatState) endGoChain(code string, show bool) {
	c := &s.nudge.chain
	if !c.active {
		return
	}
	c.active, c.stoppedThisChain, c.material = false, true, nil
	personal.RecordNudgeStop(s.ctx, s.runner, s.sessionID, code, c.pushes)
	if !show {
		return
	}
	line := "⏹ " + s.tr().T("status.go.stopped", map[string]any{
		"reason": s.tr().T("status.go.reason." + code),
		"auto":   max(0, c.pushes-c.openPushes),
	})
	switch code {
	case goStopPlanDone, goStopJudgeDone, goStopDone:
		s.render.Hint(line)
	default:
		s.render.Notice(line)
	}
}

// stallRequest is the request the judge weighs the turn's end against: the
// latest one typed here, else (a resumed session) the latest the store knows.
func (s *chatState) stallRequest(ctx context.Context) string {
	if s.nudge.request != "" {
		return s.nudge.request
	}
	return s.runner.LatestTypedRequest(ctx, s.sessionID)
}

// judgeStall calls the stall judge: the replaceable stallJudge of tests, else
// the runner's. Auto's askStall and the chain both go through it.
func (s *chatState) judgeStall(ctx context.Context, result personal.RunResult, in personal.StallInput) personal.StallVerdict {
	if s.stallJudge != nil {
		return s.stallJudge(ctx, s.sessionID, result, in)
	}
	return s.runner.StallJudge(ctx, s.sessionID, result, in)
}

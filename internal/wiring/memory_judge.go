package wiring

// The decision-model step in front of chat's memory-write question (design
// 2026-12-05 judge-fewer-approvals, suag-5qb4). This file only assembles: the
// rules (always / action / not-askable / copy / answer mapping) live in
// originjudge.MemoryGate and friends.

import (
	"context"
	"errors"
	"math"
	"time"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/originjudge"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/memory"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Trace verdicts of memory_judge events that the gate does not name.
const (
	memoryJudgeAllow = "allow"
	memoryJudgeAsk   = "ask"
	memoryJudgeError = "error"
)

// memoryDecider is the one method of the decision model the memory judge uses
// (*decisionJudge satisfies it; tests count calls with a fake).
type memoryDecider interface {
	ask(ctx context.Context, state map[string]any, q llm.DecisionQuestion) (llm.DecisionAnswer, int, int, error)
}

// memoryJudgeChat is what chat's branch of the assembly hands to the judge
// layer: the confirmer (for "always") and the asker (can anybody answer).
type memoryJudgeChat struct {
	confirmer *chatMemoryConfirmer
	probe     tools.AskProbe
}

// memoryJudgeDeps are the collaborators of judgeMemoryConfirm.
type memoryJudgeDeps struct {
	// judge is nil when models.decision is not configured: the question is asked.
	judge memoryDecider
	host  *memoryHost
	// always reports whether the session was answered "a".
	always func(session string) bool
	probe  tools.AskProbe
}

// memoryJudgeEnabled is the mounting gate: only chat, below trust, with
// memory.write_tainted=judge and a confirmer to fall back on. ACP, the SDK and
// run keep judge == ask; trust already lifts the question.
func memoryJudgeEnabled(chatMode bool, approval string, tainted string, haveConfirmer bool) bool {
	return chatMode && approval != string(tools.ApprovalModeTrust) && tainted == memoryTaintedJudge && haveConfirmer
}

// wrapMemoryJudge returns opts.MemoryConfirm with the judge layer around it
// when the gate is open (order judge(trust(chat)); below trust that is
// judge(chat)), else the confirm function unchanged.
func wrapMemoryJudge(opts Options, settings appconfig.ModelSettings, policy memoryWritePolicy, host *memoryHost) MemoryConfirmFunc {
	if opts.memJudge == nil || !memoryJudgeEnabled(opts.ChatMode, string(opts.ApprovalMode), policy.Tainted, opts.MemoryConfirm != nil) {
		return opts.MemoryConfirm
	}
	deps := memoryJudgeDeps{host: host, always: opts.memJudge.confirmer.alwaysAllowed, probe: opts.memJudge.probe}
	// Built on its own: not the origin judge's instance, and not gated by
	// tools.origin_judge.enabled. The typed nil of an unset models.decision must
	// not reach the interface field (it would panic on use).
	if j := cachedDecisionJudge(settings); j != nil {
		deps.judge = j
	}
	return judgeMemoryConfirm(deps, opts.MemoryConfirm)
}

// judgeMemoryConfirm puts the decision model in front of ask for a memory add.
// Every failure or doubt ends in ask; the only way to skip the question is a
// valid allow answer (or the person's earlier "always").
func judgeMemoryConfirm(d memoryJudgeDeps, ask MemoryConfirmFunc) MemoryConfirmFunc {
	return func(ctx context.Context, s memory.Scope, op memory.Op) error {
		// 1. Not bound yet (no runner or origin set): nothing to record to or
		// compare with, so the plain question.
		if d.host == nil || d.host.runner == nil || d.host.origin == nil || d.probe == nil {
			return ask(ctx, s, op)
		}
		session := personal.SessionIDFromContext(ctx)
		// A pending mark left by an earlier write that never reached Record (it
		// failed) must not match this one.
		d.host.runner.ClearJudgedPending(session)
		in := originjudge.MemoryInput{
			UserRequest: api.TurnPromptFrom(ctx), InjectedText: api.InjectedTurnTextFrom(ctx),
			Scope: s.String(), Kind: string(op.Kind), Title: op.Title, Summary: op.Summary, Body: op.Body, AppliesWhen: op.AppliesWhen,
		}
		action := string(op.Action)
		record := func(verdict string, p float64, step string, took time.Duration, err error) {
			ev := personal.HostEvent{Kind: "memory_judge", Name: action, Status: verdict, Duration: took,
				Attrs: map[string]any{"p": math.Round(p*1000) / 1000, "step": step}}
			if err != nil {
				ev.Error = fallbackReason(err)
			}
			d.host.runner.RecordEvent(ctx, session, ev)
		}
		// 2. Verbatim copy of an external fragment (also one allowed earlier in
		// this session), over all four text fields and the whole body.
		_, copyHit := d.host.origin.FindIgnoringURLs(session, originjudge.MemoryCopyArgs(in))
		// 3. The fixed-order gate.
		always := d.always != nil && d.always(session)
		step, why := originjudge.MemoryGate(always, action, d.probe.CanAsk(), copyHit)
		switch step {
		case originjudge.MemoryWrite:
			record(why, 0, "gate", 0, nil)
			return nil
		case originjudge.MemoryAsk:
			record(why, 0, "gate", 0, nil)
			return ask(ctx, s, op)
		}
		// 4. The decision model.
		if d.judge == nil {
			record(memoryJudgeError, 0, "judge", 0, errDecisionUnset)
			return ask(ctx, s, op)
		}
		start := time.Now()
		ans, _, _, err := d.judge.ask(ctx, originjudge.MemoryDecisionState(in), originjudge.MemoryDecisionQuestion())
		took := time.Since(start)
		// A turn cancelled meanwhile ends here: no question, no write.
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			record(memoryJudgeError, 0, "judge", took, err)
			return ask(ctx, s, op)
		}
		allow, p, err := originjudge.FromMemoryDecision(ans)
		if err != nil {
			record(memoryJudgeError, p, "judge", took, err)
			return ask(ctx, s, op)
		}
		if !allow {
			record(memoryJudgeAsk, p, "judge", took, nil)
			return ask(ctx, s, op)
		}
		// The terminal may have closed during the call: look again before the
		// write that skips the question, so nothing is loosened for nobody.
		if !d.probe.CanAsk() {
			record(originjudge.MemorySkipNoAsk, p, "judge", took, nil)
			return ask(ctx, s, op)
		}
		// Mark this exact write (scope + fingerprint of the sanitized text) as
		// judge-approved; only here, after the last check, so every other path to
		// a write (ask, always) leaves the slot empty.
		d.host.runner.SetJudgedPending(session, s.Kind, op.Title,
			memory.Fingerprint(memorySanitize(op.Title), memorySanitize(op.Body)))
		record(memoryJudgeAllow, p, "judge", took, nil)
		return nil
	}
}

// errDecisionUnset is the trace reason when models.decision is not configured.
var errDecisionUnset = errors.New("models.decision 未配置")

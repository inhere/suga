package personal

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	axconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

const (
	// stallJudgeTimeout bounds one judge call; it is not configurable.
	stallJudgeTimeout = 20 * time.Second
	// stallEvidenceRunes and stallEventReasonRunes cap the judge's reason in the
	// pushed evidence and in the trace event.
	stallEvidenceRunes = 120
	// stallTailRunes is how much of the answer's end the judge reads.
	stallTailRunes        = 600
	stallEventReasonRunes = 200
)

// StallInput is what the host passes to StallFinding.
type StallInput struct {
	UserRequest string         // the request of this turn, passed by the host
	Pushed      map[string]int // the host's push counters (read only)
	// IgnoreQuota skips only the promise bucket condition of stallScreen (the go
	// chain is not limited by auto's buckets); every other screen stays.
	IgnoreQuota bool
}

// StallVerdict is the judge's outcome for the host: Decision is one of
// continue, done, wait, error, canceled, skipped (screen failed or judge off).
type StallVerdict struct {
	Decision string
	Finding  *NudgeFinding // non-nil only for continue
}

// StallFinding screens the finished turn, asks the injected judge and records
// one kind=nudge,name=judge event. ok is true only on "continue", with the
// stall finding; false otherwise (screen failed, judge off, done/wait, error,
// canceled). The call's usage is only in the event: it does not enter
// RunResult, the session budget or turn_usage.
func (r *Runner) StallFinding(ctx context.Context, sessionID string, result RunResult, in StallInput) (*NudgeFinding, bool) {
	v := r.StallJudge(ctx, sessionID, result, in)
	return v.Finding, v.Decision == stalljudge.DecisionContinue
}

// StallJudge is StallFinding with the outcome classified: it screens, asks the
// judge and records the event, and tells the host which way it went.
func (r *Runner) StallJudge(ctx context.Context, sessionID string, result RunResult, in StallInput) StallVerdict {
	skipped := StallVerdict{Decision: "skipped"}
	if r.cfg.StallJudge == nil || !r.stallEnabled() || !stallScreen(result, in.Pushed, in.IgnoreQuota) {
		return skipped
	}
	calls := r.turnToolCalls(ctx, sessionID, result.TurnID)
	okCalls := false
	last := make([]stalljudge.ToolCall, 0, len(calls))
	for _, c := range calls {
		okCalls = okCalls || c.OK
		last = append(last, stalljudge.ToolCall{Name: c.Name, OK: c.OK})
	}
	if !okCalls || NudgeAsks(result.Output) {
		return skipped
	}

	jctx, cancel := context.WithTimeout(ctx, stallJudgeTimeout)
	defer cancel()
	start := time.Now()
	verdict, err := r.cfg.StallJudge(jctx, stalljudge.Input{
		UserRequest: in.UserRequest,
		AnswerTail:  stallAnswerTail(result.Output),
		ToolCount:   len(calls),
		LastTools:   last,
	})
	decision := verdict.Decision
	if err != nil {
		// A cancelled caller is not a judge failure; a timeout or a bad reply is.
		decision = "error"
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			decision = "canceled"
		}
	}
	attrs := map[string]any{
		"decision":   decision,
		"reason":     truncateRunes(nudgeOneLine(redact.Secrets(verdict.Reason)), stallEventReasonRunes),
		"in_tokens":  verdict.InTokens,
		"out_tokens": verdict.OutTokens,
		"ms":         time.Since(start).Milliseconds(),
	}
	// Decision model path (suga-nsht): the API that answered, the option
	// probabilities and why a System One attempt fell back to the chat judge.
	if verdict.API != "" {
		attrs["api"] = verdict.API
	}
	for id, p := range verdict.Probs {
		attrs["p_"+id] = roundProb(p)
	}
	if verdict.Fallback != "" {
		attrs["fallback"] = truncateRunes(nudgeOneLine(redact.Secrets(verdict.Fallback)), stallEventReasonRunes)
	}
	r.RecordEvent(ctx, sessionID, HostEvent{
		Kind: store.EventNudge, Name: "judge", Status: "ok",
		Attrs: attrs,
	})
	if err != nil || decision != stalljudge.DecisionContinue {
		return StallVerdict{Decision: decision}
	}
	// The reason comes from a model that read untrusted text: scrub it, strip
	// terminal controls and keep it to one short line, so it cannot fake a
	// rule line of its own.
	reason := truncateRunes(nudgeOneLine(termtext.Clean(redact.Secrets(verdict.Reason))), stallEvidenceRunes)
	return StallVerdict{Decision: decision, Finding: &NudgeFinding{Rule: NudgeRuleStallJudge, Kind: NudgeKindStall, Evidence: "判定模型认为没做完：" + reason}}
}

// stallAnswerTail is the last stallTailRunes runes of the answer; the judge
// reads more than the promise rules' 300 because the cue may be a paragraph up.
func stallAnswerTail(output string) string {
	runes := []rune(strings.TrimSpace(output))
	if len(runes) > stallTailRunes {
		runes = runes[len(runes)-stallTailRunes:]
	}
	return string(runes)
}

// stallEnabled is agents.nudge and agents.nudge_judge both on; a bad value is
// logged and counts as off, the safe side for an extra model call.
func (r *Runner) stallEnabled() bool {
	for _, read := range []func() (bool, error){axconfig.ReadNudgeSetting, axconfig.ReadNudgeJudgeSetting} {
		on, err := read()
		if err != nil {
			slog.Warn("read nudge setting for the stall judge", "err", err)
			return false
		}
		if !on {
			return false
		}
	}
	return true
}

// stallScreen is the structural part of the screen that needs only the result
// and the host's counters: a normally completed, untruncated, non-empty plain
// answer and a promise bucket with room left.
func stallScreen(result RunResult, pushed map[string]int, ignoreQuota bool) bool {
	if result.State != RunCompleted || result.Status != agentcore.RunCompleted {
		return false
	}
	if result.WrapUp != "" || result.Truncated || result.EmptyFinal || result.Output == "" {
		return false
	}
	return ignoreQuota || pushed[NudgeKindPromise] < MaxNudgePromisePushes
}

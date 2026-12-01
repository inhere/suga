package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/inhere/suga/internal/output"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
)

// The "stopped too early" check of a run (personal.CheckNudge, design
// docs/design/2026-10-22-nudge-design.md): a turn that looks finished although
// the work is not is pushed back with an injected turn, the same way
// finishBackgroundTasks and the --verify loop give a turn one more chance.
// When no rule leaves a pushable finding, the stall judge (personal.StallFinding,
// agents.nudge_judge) is asked once per checked turn whether the model stopped
// half way; its "continue" is pushed like a promise (same 2-push bucket,
// not skipped by --verify) and reaches stream-json as kind "stall".
const (
	// maxNudgePromisePushes is the promise kinds' per-run limit: asking twice is
	// enough, a model that keeps promising is not helped by a third request.
	maxNudgePromisePushes = personal.MaxNudgePromisePushes
	// maxNudgeUnverifiedPushes is the per-run limit the unverified_write and
	// plan_open kinds share: it points at a missing check or open step once;
	// whether a change needs one is the model's call.
	maxNudgeUnverifiedPushes = personal.MaxNudgeUnverifiedPushes
)

// nudgeRunner is the slice of *personal.Runner the check needs: a push is an
// ordinary injected turn, and the findings come from the turn's own events.
type nudgeRunner interface {
	Run(ctx context.Context, req personal.RunRequest) (personal.RunResult, error)
	NudgeFindings(ctx context.Context, sessionID string, result personal.RunResult) []personal.NudgeFinding
	StallFinding(ctx context.Context, sessionID string, result personal.RunResult, in personal.StallInput) (*personal.NudgeFinding, bool)
	RecordEvent(ctx context.Context, sessionID string, ev personal.HostEvent)
}

// nudgeAfterTurn re-runs the model while the finished turn hits a rule, at most
// maxNudgePromisePushes (the promise kind) and maxNudgeUnverifiedPushes (the
// unverified_write and plan_open kinds together) pushes per run.
// skipUnverified drops those two kinds because a --verify command already
// checked the delivery. prompt is this run's original prompt: the stall judge
// reads it as the user's request. It returns the last turn's result; an error is returned
// only when a push could not run or the context ended.
func nudgeAfterTurn(ctx context.Context, nr nudgeRunner, sessionID string, result personal.RunResult,
	prompt string, skipUnverified bool, emit personal.EmitFunc, live *output.LiveText, encoder *json.Encoder, stderr io.Writer) (personal.RunResult, error) {
	if result.Status == agentcore.RunYielded || result.WrapUp != "" || result.Truncated {
		// A yielded, wrapped-up or cut-off answer did not choose to stop: its end
		// says nothing about the model giving up early.
		return result, nil
	}
	pushed := map[string]int{}
	for {
		hits := personal.NudgePushes(nr.NudgeFindings(ctx, sessionID, result), pushed, skipUnverified)
		if len(hits) == 0 {
			// No rule evidence left after the limits and --verify: ask the judge
			// (it screens the turn itself and applies the shared push limit).
			finding, ok := nr.StallFinding(ctx, sessionID, result, personal.StallInput{UserRequest: prompt, Pushed: pushed})
			if ok {
				hits = personal.NudgePushes([]personal.NudgeFinding{*finding}, pushed, skipUnverified)
			}
		}
		if len(hits) == 0 {
			return result, nil
		}
		if live != nil {
			live.Finish() // end the streamed answer line before the pushed turn starts
		}
		for _, finding := range hits {
			pushed[personal.NudgePushBucket(finding.Kind)]++
			personal.RecordNudge(ctx, nr, sessionID, personal.NudgeActionPushed, finding)
			if err := emitNudge(encoder, stderr, finding); err != nil {
				return result, err
			}
		}
		next, err := nr.Run(ctx, personal.RunRequest{
			SessionID: sessionID, Prompt: personal.NudgePrompt(hits), Injected: true, Emit: emit,
		})
		result = next
		if err != nil {
			return result, err
		}
		// Only a normally finished turn is checked again (a failed, yielded,
		// cancelled or wrapped-up one is not): the loop ends here.
		if result.State != personal.RunCompleted || result.Status == agentcore.RunYielded || result.WrapUp != "" || result.Truncated {
			return result, nil
		}
	}
}

// emitNudge reports one push: text mode writes its one stderr line (stdout stays
// the answer), stream-json its "nudge" line.
func emitNudge(encoder *json.Encoder, stderr io.Writer, finding personal.NudgeFinding) error {
	if encoder == nil {
		fmt.Fprintf(stderr, "nudge: %s %s\n", finding.Rule, finding.Evidence)
		return nil
	}
	return encoder.Encode(output.NudgeLine(finding.Rule, finding.Kind, personal.NudgeActionPushed, finding.Evidence))
}

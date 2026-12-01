package personal

import (
	"fmt"
	"strings"
)

// The push side of the "stopped too early" check, shared by run (which pushes
// automatically) and chat (:go, and auto mode): the text of the injected turn
// and the per-session limits. The text must stay byte for byte what run has
// always sent (nudge_push_test.go pins it).
const (
	// MaxNudgePromisePushes is the promise kinds' per-run limit: asking twice is
	// enough, a model that keeps promising is not helped by a third request.
	MaxNudgePromisePushes = 2
	// MaxNudgeUnverifiedPushes is the per-run limit the unverified_write and
	// plan_open kinds share: it points at a missing check or open step once;
	// whether a change needs one is the model's call.
	MaxNudgeUnverifiedPushes = 1
)

// NudgePushes keeps the findings that may still be pushed: their kind's limit
// is not reached and --verify does not cover their kind (promise and stall
// findings count in one bucket and --verify never skips them).
func NudgePushes(findings []NudgeFinding, pushed map[string]int, skipUnverified bool) []NudgeFinding {
	var hits []NudgeFinding
	for _, finding := range findings {
		if finding.Kind == NudgeKindPromise || finding.Kind == NudgeKindStall {
			// stall shares the promise bucket and --verify does not skip it: the
			// judge reads the answer, not a missing check.
			if pushed[NudgeKindPromise] >= MaxNudgePromisePushes {
				continue
			}
		} else if skipUnverified || pushed[NudgePushBucket(finding.Kind)] >= MaxNudgeUnverifiedPushes {
			continue
		}
		hits = append(hits, finding)
	}
	return hits
}

// NudgePushBucket is the counter a kind's pushes are counted in: the
// unverified_write and plan_open kinds share theirs, the promises and the
// stall judge's findings have one of their own.
func NudgePushBucket(kind string) string {
	if kind == NudgeKindPromise || kind == NudgeKindStall {
		return NudgeKindPromise
	}
	return NudgeKindUnverifiedWrite
}

// NudgePrompt is the injected turn: what the rules found, and the two ways out -
// finish the work, or say why stopping is right.
func NudgePrompt(hits []NudgeFinding) string {
	var b strings.Builder
	b.WriteString("[收工检查] 上一回合看起来提前停下了，请继续完成，或说明为什么不需要继续/为什么必须停下。\n")
	for _, finding := range hits {
		fmt.Fprintf(&b, "- %s：%s\n", finding.Rule, finding.Evidence)
	}
	b.WriteString("不要重复已经完成的工作；确实交付完毕时，直接说明原因后结束。")
	return b.String()
}

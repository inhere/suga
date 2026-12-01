package personal

import (
	"encoding/json"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal/store"
)

// wantNudgePromptF is taken from the pre-move cli nudgePrompt output (see the
// T1 commit message): run's pushed request must never drift.
const wantNudgePromptF = "[收工检查] 上一回合看起来提前停下了，请继续完成，或说明为什么不需要继续/为什么必须停下。\n" +
	"- 承诺未兑现：结尾说接下来我去写 T5 单测；还没动手\n" +
	"- 计划未完成：计划还有 2 项未完成：写 T5 单测；跑回归\n" +
	"不要重复已经完成的工作；确实交付完毕时，直接说明原因后结束。"

func TestNudgePrompt(t *testing.T) {
	t.Run("golden text", func(t *testing.T) {
		fixture := []NudgeFinding{
			{Rule: "承诺未兑现", Kind: NudgeKindPromise, Evidence: "结尾说接下来我去写 T5 单测；还没动手"},
			{Rule: "计划未完成", Kind: NudgeKindPlanOpen, Evidence: "计划还有 2 项未完成：写 T5 单测；跑回归"},
		}
		assert.Eq(t, wantNudgePromptF, NudgePrompt(fixture))
	})
}

func TestNudgePushes(t *testing.T) {
	promise := NudgeFinding{Rule: NudgeRulePromiseZh, Kind: NudgeKindPromise, Evidence: "p"}
	unverified := NudgeFinding{Rule: NudgeRuleUnverifiedWrite, Kind: NudgeKindUnverifiedWrite, Evidence: "u"}
	planOpen := NudgeFinding{Rule: NudgeRulePlanOpen, Kind: NudgeKindPlanOpen, Evidence: "o"}
	t.Run("promise third push is blocked", func(t *testing.T) {
		assert.Len(t, NudgePushes([]NudgeFinding{promise}, map[string]int{NudgeKindPromise: 1}, false), 1)
		assert.Len(t, NudgePushes([]NudgeFinding{promise}, map[string]int{NudgeKindPromise: 2}, false), 0)
	})
	t.Run("plan_open and unverified_write share one push", func(t *testing.T) {
		assert.Len(t, NudgePushes([]NudgeFinding{unverified, planOpen}, map[string]int{}, false), 2)
		pushed := map[string]int{NudgePushBucket(NudgeKindPlanOpen): 1}
		assert.Len(t, NudgePushes([]NudgeFinding{unverified, planOpen}, pushed, false), 0)
		assert.Eq(t, NudgePushBucket(NudgeKindUnverifiedWrite), NudgePushBucket(NudgeKindPlanOpen))
	})
	t.Run("skipUnverified keeps promise only", func(t *testing.T) {
		got := NudgePushes([]NudgeFinding{promise, unverified, planOpen}, map[string]int{}, true)
		assert.Eq(t, []NudgeFinding{promise}, got)
	})
	t.Run("stall shares the promise bucket and survives --verify", func(t *testing.T) {
		stall := NudgeFinding{Rule: NudgeRuleStallJudge, Kind: NudgeKindStall, Evidence: "s"}
		assert.Eq(t, []NudgeFinding{stall}, NudgePushes([]NudgeFinding{stall, unverified}, map[string]int{}, true))
		assert.Eq(t, NudgeKindPromise, NudgePushBucket(NudgeKindStall))
		// one promise push plus one stall push reaches the 2-push limit; a third is blocked.
		assert.Len(t, NudgePushes([]NudgeFinding{stall}, map[string]int{NudgeKindPromise: 1}, true), 1)
		assert.Len(t, NudgePushes([]NudgeFinding{stall}, map[string]int{NudgeKindPromise: 2}, true), 0)
		assert.Len(t, NudgePushes([]NudgeFinding{promise}, map[string]int{NudgeKindPromise: 2}, false), 0)
		// an unverified push does not use up the stall allowance
		assert.Len(t, NudgePushes([]NudgeFinding{stall}, map[string]int{NudgeKindUnverifiedWrite: 1}, false), 1)
	})
}

func TestNudgeAsks(t *testing.T) {
	t.Run("question endings", func(t *testing.T) {
		assert.True(t, NudgeAsks("要我继续吗？"))
		assert.True(t, NudgeAsks("Shall I proceed?"))
	})
	t.Run("not a question", func(t *testing.T) {
		assert.False(t, NudgeAsks("写 T5 单测。"))
		assert.False(t, NudgeAsks("你觉得哪个方案好？\n\n那我先写 T5 单测。"))
	})
}

func TestOpenPlanSteps(t *testing.T) {
	// planFixture stores one plan entry (raw JSON, "" = no plan) in a session.
	planFixture := func(t *testing.T, raw string) *maskFixture {
		f := newMaskFixture(t)
		f.session("s")
		f.turn("s", "t1", store.TurnCompleted)
		if raw != "" {
			f.add("s", "t1", store.EntryPlan, json.RawMessage(raw))
		}
		return f
	}
	t.Run("no plan", func(t *testing.T) {
		f := planFixture(t, "")
		assert.Empty(t, f.runner.OpenPlanSteps(f.ctx, "s"))
	})
	t.Run("open steps keep plan order", func(t *testing.T) {
		f := planFixture(t, `{"plan":[{"step":"s1","status":"completed"},{"step":"s2","status":"pending"},`+
			`{"step":"s3","status":"in_progress"},{"step":"s4","status":"completed"},{"step":"s5","status":"pending"}]}`)
		assert.Eq(t, []string{"s2", "s3", "s5"}, f.runner.OpenPlanSteps(f.ctx, "s"))
	})
	t.Run("undecodable plan json", func(t *testing.T) {
		f := planFixture(t, `{"plan":"not a list"}`)
		assert.Empty(t, f.runner.OpenPlanSteps(f.ctx, "s"))
	})
}

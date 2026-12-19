package personal

import (
	"context"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// TestStallEventDecisionAttrs: the decision model path's api, option
// probabilities (three decimals) and redacted, cut fallback reason reach the
// stall judge event.
func TestStallEventDecisionAttrs(t *testing.T) {
	t.Run("system one", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		f.reply = func() (stalljudge.Verdict, error) {
			return stalljudge.Verdict{Decision: "continue", Reason: "判断模型 continue（p=0.93）", API: "systemone",
				Probs: map[string]float64{"continue": 0.93456, "done": 0.04, "wait": 0.02544}}, nil
		}
		_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.True(t, ok)
		a := f.judgeEvents(t)[0].Attrs
		assert.Eq(t, "systemone", a["api"])
		assert.Eq(t, 0.935, toFloat(a["p_continue"]))
		assert.Eq(t, 0.04, toFloat(a["p_done"]))
		_, has := a["fallback"]
		assert.False(t, has)
	})
	t.Run("chat fallback", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		f.reply = func() (stalljudge.Verdict, error) {
			return stalljudge.Verdict{Decision: "done", Reason: "x", API: "chat",
				Fallback: "token=sk-live-abcdef123456 " + strings.Repeat("故障", 300)}, nil
		}
		f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		a := f.judgeEvents(t)[0].Attrs
		assert.Eq(t, "chat", a["api"])
		fb, _ := a["fallback"].(string)
		assert.StrNotContains(t, fb, "sk-live-abcdef123456")
		assert.Eq(t, 200, len([]rune(fb)))
		_, has := a["p_continue"]
		assert.False(t, has)
	})
}

// TestObserveOriginJudgeDecisionAttrs: the new report fields land on the tool
// event with the origin_judge_ prefix.
func TestObserveOriginJudgeDecisionAttrs(t *testing.T) {
	repo, err := store.Open(newStorePath(t))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	registry := tools.NewRegistry()
	registry.Register(mock.NewTool("judged", mock.WithHandler(func(context.Context, agentcore.ToolCall) (*agentcore.ToolResult, error) {
		return &agentcore.ToolResult{Content: "ok"}, nil
	})))
	approver := tools.ApproverFunc(func(ctx context.Context, _ agentcore.ToolCall, _ agentcore.Tool) error {
		tools.ReportOriginJudgeDetail(ctx, tools.OriginJudgeDetail{
			Decision: "ask", Reason: "r", Tokens: 3, API: "chat", MS: 12,
			Probs:    map[string]float64{"ask": 0.7004},
			Fallback: "token=sk-live-abcdef123456 " + strings.Repeat("故障", 300)})
		return nil
	})
	provider := &scriptedProvider{steps: []*agentcore.GenerateResult{
		{FinishReason: agentcore.FinishToolCalls, ToolCalls: []agentcore.ToolCall{{CallID: "c1", Name: "judged"}}},
		{Content: "done", FinishReason: agentcore.FinishFinal},
	}}
	runner, err := New(Config{Repository: repo, Provider: provider, Tools: tools.NewApproval(registry, approver)})
	assert.Require(t, assert.NoErr(t, err))
	res, err := runner.Run(context.Background(), RunRequest{Prompt: "go"})
	assert.Require(t, assert.NoErr(t, err))
	events, err := repo.ListEvents(context.Background(), store.EventFilter{SessionID: res.SessionID, Kinds: []string{store.EventTool}})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Len(t, events, 1))
	a := events[0].Attrs
	assert.Eq(t, "chat", a["origin_judge_api"])
	assert.Eq(t, 0.7, toFloat(a["origin_judge_p_ask"]))
	assert.EqInt(t, 12, a["origin_judge_ms"])
	fb, _ := a["origin_judge_fallback"].(string)
	assert.StrNotContains(t, fb, "sk-live-abcdef123456")
	assert.Eq(t, 200, len([]rune(fb)))
}

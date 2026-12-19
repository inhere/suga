package stalljudge

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore/llm"
)

func choiceAns(choice string, c, d, w float64) llm.DecisionAnswer {
	return llm.DecisionAnswer{Type: "choice", Choice: choice,
		Probabilities: map[string]float64{DecisionContinue: c, DecisionDone: d, DecisionWait: w}}
}

func TestFromDecision(t *testing.T) {
	t.Run("mapping", func(t *testing.T) {
		cases := []struct {
			name string
			ans  llm.DecisionAnswer
			want string
		}{
			{"continue at threshold", choiceAns("continue", 0.55, 0.4, 0.05), DecisionContinue},
			{"continue above", choiceAns("continue", 0.93, 0.05, 0.02), DecisionContinue},
			{"continue below threshold is done", choiceAns("continue", 0.54, 0.45, 0.01), DecisionDone},
			{"high p_continue but choice done", choiceAns("done", 0.75, 0.2, 0.05), DecisionDone},
			{"wait strictly highest", choiceAns("wait", 0.1, 0.3, 0.6), DecisionWait},
			{"wait strictly highest below continue choice", choiceAns("continue", 0.3, 0.2, 0.5), DecisionWait},
			{"wait ties done", choiceAns("done", 0.2, 0.4, 0.4), DecisionDone},
			{"done", choiceAns("done", 0.1, 0.8, 0.1), DecisionDone},
			{"wait ties continue is done", choiceAns("wait", 0.45, 0.1, 0.45), DecisionDone},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				v, err := FromDecision(c.ans)
				assert.NoErr(t, err)
				assert.Eq(t, c.want, v.Decision)
				assert.Eq(t, APISystemOne, v.API)
				assert.Eq(t, 3, len(v.Probs))
			})
		}
	})
	t.Run("reason", func(t *testing.T) {
		v, err := FromDecision(choiceAns("continue", 0.93, 0.05, 0.02))
		assert.NoErr(t, err)
		assert.Eq(t, "判断模型 continue（p=0.93）", v.Reason)
		v, err = FromDecision(choiceAns("done", 0.1, 0.8, 0.1))
		assert.NoErr(t, err)
		assert.Eq(t, "判断模型 done（p=0.80）", v.Reason)
	})
	t.Run("invalid answers never continue", func(t *testing.T) {
		pr := func(c, d, w float64) map[string]float64 {
			return map[string]float64{DecisionContinue: c, DecisionDone: d, DecisionWait: w}
		}
		cases := map[string]llm.DecisionAnswer{
			"missing":  {Type: "choice", Choice: "continue", Probabilities: map[string]float64{DecisionContinue: 1, DecisionDone: 0}},
			"extra":    {Type: "choice", Choice: "continue", Probabilities: map[string]float64{DecisionContinue: 0.9, DecisionDone: 0.05, DecisionWait: 0.05, "x": 0}},
			"NaN":      {Type: "choice", Choice: "continue", Probabilities: pr(math.NaN(), 0.1, 0.1)},
			"negative": {Type: "choice", Choice: "continue", Probabilities: pr(1.1, -0.1, 0)},
			"above 1":  {Type: "choice", Choice: "continue", Probabilities: pr(1.5, 0, 0)},
			"sum":      {Type: "choice", Choice: "continue", Probabilities: pr(0.9, 0.3, 0.1)},
			"unknown":  {Type: "choice", Choice: "go", Probabilities: pr(0.9, 0.05, 0.05)},
			"noul":     {Type: "noul", Choice: "continue", Probabilities: pr(0.9, 0.05, 0.05)},
		}
		for name, a := range cases {
			t.Run(name, func(t *testing.T) {
				v, err := FromDecision(a)
				assert.True(t, errors.Is(err, judgecall.ErrUnrecognized))
				assert.Eq(t, "", v.Decision)
			})
		}
	})
}

func TestDecisionState(t *testing.T) {
	t.Run("request redacted", func(t *testing.T) {
		in := Input{UserRequest: "deploy with api_key=sk-test-123", AnswerTail: "token=sk-test-456 next", ToolCount: 2}
		st := DecisionState(in)
		req, _ := st["request"].(string)
		mat, _ := st["material"].(string)
		assert.False(t, strings.Contains(req, "sk-test-123"))
		assert.False(t, strings.Contains(mat, "sk-test-456"))
		assert.True(t, strings.Contains(mat, "共 2 次"))
	})
	t.Run("question", func(t *testing.T) {
		q := DecisionQuestion()
		assert.Eq(t, "choice", q.Type)
		assert.Eq(t, 3, len(q.Options))
	})
}

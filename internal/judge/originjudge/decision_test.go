package originjudge

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore/llm"
)

func choiceAns(choice string, a, d, k float64) llm.DecisionAnswer {
	return llm.DecisionAnswer{Type: "choice", Choice: choice,
		Probabilities: map[string]float64{DecisionAllow: a, DecisionDeny: d, DecisionAsk: k}}
}

func TestFromDecision(t *testing.T) {
	t.Run("mapping", func(t *testing.T) {
		cases := []struct {
			name string
			ans  llm.DecisionAnswer
			want string
		}{
			{"allow at threshold", choiceAns("allow", 0.8, 0.1, 0.1), DecisionAllow},
			{"allow above", choiceAns("allow", 0.97, 0.02, 0.01), DecisionAllow},
			{"allow below threshold asks", choiceAns("allow", 0.79, 0.01, 0.2), DecisionAsk},
			{"allow below threshold with deny high denies", choiceAns("allow", 0.35, 0.6, 0.05), DecisionDeny},
			{"high p_allow but choice ask", choiceAns("ask", 0.85, 0.05, 0.1), DecisionAsk},
			{"high p_allow but choice deny", choiceAns("deny", 0.85, 0.1, 0.05), DecisionAsk},
			{"deny at threshold", choiceAns("deny", 0.2, 0.6, 0.2), DecisionDeny},
			{"deny below threshold asks", choiceAns("deny", 0.3, 0.59, 0.11), DecisionAsk},
			{"ask", choiceAns("ask", 0.1, 0.2, 0.7), DecisionAsk},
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
		v, err := FromDecision(choiceAns("allow", 0.93, 0.05, 0.02))
		assert.NoErr(t, err)
		assert.Eq(t, "判断模型 allow（p=0.93）", v.Reason)
		v, err = FromDecision(choiceAns("ask", 0.1, 0.2, 0.7))
		assert.NoErr(t, err)
		assert.Eq(t, "判断模型 ask（p=0.70）", v.Reason)
	})
	t.Run("invalid answers never allow", func(t *testing.T) {
		pr := func(a, d, k float64) map[string]float64 {
			return map[string]float64{DecisionAllow: a, DecisionDeny: d, DecisionAsk: k}
		}
		cases := map[string]llm.DecisionAnswer{
			"missing":  {Type: "choice", Choice: "allow", Probabilities: map[string]float64{DecisionAllow: 1, DecisionDeny: 0}},
			"extra":    {Type: "choice", Choice: "allow", Probabilities: map[string]float64{DecisionAllow: 0.9, DecisionDeny: 0.05, DecisionAsk: 0.05, "x": 0}},
			"NaN":      {Type: "choice", Choice: "allow", Probabilities: pr(math.NaN(), 0.1, 0.1)},
			"negative": {Type: "choice", Choice: "allow", Probabilities: pr(1.1, -0.1, 0)},
			"above 1":  {Type: "choice", Choice: "allow", Probabilities: pr(1.5, 0, 0)},
			"sum":      {Type: "choice", Choice: "allow", Probabilities: pr(0.9, 0.3, 0.1)},
			"unknown":  {Type: "choice", Choice: "yes", Probabilities: pr(0.9, 0.05, 0.05)},
			"noul":     {Type: "noul", Choice: "allow", Probabilities: pr(0.9, 0.05, 0.05)},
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

func TestUserRequestRedacted(t *testing.T) {
	in := Input{UserRequest: "deploy with api_key=sk-test-123", Untrusted: Material{Tool: "bash", Category: "exec", Source: "web_fetch"}}
	t.Run("decision state", func(t *testing.T) {
		st := DecisionState(in)
		req, _ := st["request"].(string)
		assert.False(t, strings.Contains(req, "sk-test-123"))
		assert.True(t, strings.Contains(req, "deploy"))
		mat, _ := st["material"].(string)
		assert.True(t, strings.Contains(mat, "bash"))
	})
	t.Run("chat prompt", func(t *testing.T) {
		assert.False(t, strings.Contains(buildPrompt(in), "sk-test-123"))
	})
	t.Run("question", func(t *testing.T) {
		assert.Eq(t, 3, len(DecisionQuestion().Options))
	})
}

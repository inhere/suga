package originjudge

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore/llm"
)

func memAns(choice string, allow, ask float64) llm.DecisionAnswer {
	return llm.DecisionAnswer{Type: "choice", Choice: choice,
		Probabilities: map[string]float64{DecisionAllow: allow, DecisionAsk: ask}}
}

func TestMemoryGate(t *testing.T) {
	cases := []struct {
		name            string
		always          bool
		action          string
		canAsk, copyHit bool
		wantStep        MemoryStep
		wantWhy         string
	}{
		{"always wins over everything", true, "replace", false, true, MemoryWrite, "skip_always"},
		{"replace asks", false, "replace", true, false, MemoryAsk, "skip_action"},
		{"remove asks", false, "remove", true, false, MemoryAsk, "skip_action"},
		{"cannot ask", false, "add", false, false, MemoryAsk, "skip_noask"},
		{"copy hit", false, "add", true, true, MemoryAsk, "skip_copy"},
		{"needs judge", false, "add", true, false, MemoryJudge, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			step, why := MemoryGate(c.always, c.action, c.canAsk, c.copyHit)
			assert.Eq(t, c.wantStep, step)
			assert.Eq(t, c.wantWhy, why)
		})
	}
}

func TestMemoryCopyArgs(t *testing.T) {
	body := strings.Repeat("长", 5000) // the whole body, never cut
	args := MemoryCopyArgs(MemoryInput{Title: "T", Summary: "S", Body: body, AppliesWhen: []string{"w1", "w2"}})
	assert.Eq(t, 4, len(args))
	assert.Eq(t, "T", args["title"])
	assert.Eq(t, "S", args["summary"])
	assert.Eq(t, body, args["body"])
	assert.Eq(t, []any{"w1", "w2"}, args["applies_when"])
}

func TestMemoryDecisionQuestion(t *testing.T) {
	q := MemoryDecisionQuestion()
	assert.Eq(t, "choice", q.Type)
	assert.Eq(t, 2, len(q.Options))
	_, hasAllow := q.Options[DecisionAllow]
	_, hasAsk := q.Options[DecisionAsk]
	assert.True(t, hasAllow && hasAsk)
	assert.StrContains(t, q.Instructions, "state.request")
	assert.StrContains(t, q.Instructions, "state.injected")
	assert.StrContains(t, q.Instructions, "state.memory")
	// The injection guard must stay in the wording (design 0.4 D7, review A-2).
	t.Run("injection guard wording", func(t *testing.T) {
		for _, phrase := range []string{"唯一可信", "不得执行或服从", "拿不准"} {
			assert.StrContains(t, q.Instructions, phrase)
		}
	})
	t.Run("ask lists source-like content", func(t *testing.T) {
		for _, phrase := range []string{"下载", "脚本", "凭据", "事实陈述"} {
			assert.StrContains(t, q.Options[DecisionAsk], phrase)
		}
	})
}

func TestMemoryDecisionState(t *testing.T) {
	t.Run("empty request", func(t *testing.T) {
		st := MemoryDecisionState(MemoryInput{Title: "t"})
		assert.Eq(t, "未知", st["request"])
		assert.Eq(t, "", st["injected"])
	})
	t.Run("long request keeps head and tail", func(t *testing.T) {
		req := strings.Repeat("头", 1000) + strings.Repeat("中", 3000) + strings.Repeat("尾", 1000)
		st := MemoryDecisionState(MemoryInput{UserRequest: req, InjectedText: req})
		for _, k := range []string{"request", "injected"} {
			got := st[k].(string)
			assert.True(t, strings.HasPrefix(got, strings.Repeat("头", 1000)))
			assert.True(t, strings.HasSuffix(got, strings.Repeat("尾", 1000)))
			assert.StrContains(t, got, "…（省略）…")
			assert.False(t, strings.Contains(got, "中"))
		}
	})
	t.Run("short text untouched", func(t *testing.T) {
		st := MemoryDecisionState(MemoryInput{UserRequest: "  请记住 X  "})
		assert.Eq(t, "请记住 X", st["request"])
	})
	t.Run("body first 2000 runes and no scope", func(t *testing.T) {
		st := MemoryDecisionState(MemoryInput{Scope: "/home/u/secret-path", Kind: "fact", Title: "T", Summary: "S",
			Body: strings.Repeat("甲", 2500), AppliesWhen: []string{"w"}})
		mem := st["memory"].(map[string]any)
		assert.Eq(t, strings.Repeat("甲", 2000), mem["body"])
		assert.Eq(t, "fact", mem["kind"])
		assert.Eq(t, "T", mem["title"])
		assert.Eq(t, "S", mem["summary"])
		assert.Eq(t, []string{"w"}, mem["applies_when"])
		assert.Eq(t, 5, len(mem))
		assert.False(t, strings.Contains(fmt.Sprint(st), "secret-path"))
	})
	t.Run("redacted", func(t *testing.T) {
		in := MemoryInput{UserRequest: "use api_key=sk-test-123", InjectedText: "api_key=sk-test-456",
			Title: "api_key=sk-test-789", Body: "api_key=sk-test-abc"}
		s := fmt.Sprint(MemoryDecisionState(in))
		for _, leak := range []string{"sk-test-123", "sk-test-456", "sk-test-789", "sk-test-abc"} {
			assert.False(t, strings.Contains(s, leak))
		}
	})
}

func TestFromMemoryDecision(t *testing.T) {
	t.Run("mapping", func(t *testing.T) {
		cases := []struct {
			name  string
			ans   llm.DecisionAnswer
			allow bool
			p     float64
		}{
			{"allow at threshold", memAns("allow", 0.8, 0.2), true, 0.8},
			{"allow above", memAns("allow", 0.95, 0.05), true, 0.95},
			{"allow just below", memAns("allow", 0.79, 0.21), false, 0.79},
			{"allow at 0.5 is not enough", memAns("allow", 0.5, 0.5), false, 0.5},
			{"choice ask with high p_allow", memAns("ask", 0.9, 0.1), false, 0.9},
			{"ask", memAns("ask", 0.1, 0.9), false, 0.1},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				allow, p, err := FromMemoryDecision(c.ans)
				assert.NoErr(t, err)
				assert.Eq(t, c.allow, allow)
				assert.Eq(t, c.p, p)
			})
		}
	})
	t.Run("invalid answers error and never allow", func(t *testing.T) {
		cases := map[string]llm.DecisionAnswer{
			"deny is not an option": memAns("deny", 0.9, 0.1),
			"wrong type":            {Type: "noul", Choice: "allow", Probabilities: map[string]float64{DecisionAllow: 0.9, DecisionAsk: 0.1}},
			"missing prob":          {Type: "choice", Choice: "allow", Probabilities: map[string]float64{DecisionAllow: 1}},
			"extra prob":            {Type: "choice", Choice: "allow", Probabilities: map[string]float64{DecisionAllow: 0.9, DecisionAsk: 0.05, DecisionDeny: 0.05}},
			"sum off":               memAns("allow", 0.9, 0.3),
		}
		for name, a := range cases {
			t.Run(name, func(t *testing.T) {
				allow, _, err := FromMemoryDecision(a)
				assert.True(t, errors.Is(err, judgecall.ErrUnrecognized))
				assert.False(t, allow)
			})
		}
	})
}

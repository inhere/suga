package judgecall

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/llm"
)

type fakeDecider struct {
	res llm.DecisionResponse
	err error
	req llm.DecisionRequest
}

func (f *fakeDecider) Decide(_ context.Context, req llm.DecisionRequest) (llm.DecisionResponse, error) {
	f.req = req
	return f.res, f.err
}

func TestDecide(t *testing.T) {
	q := llm.DecisionQuestion{Type: "choice", Instructions: "i", Options: map[string]string{"a": "x", "b": "y"}}
	good := llm.DecisionAnswer{Type: "choice", Choice: "a", Probabilities: map[string]float64{"a": 0.9, "b": 0.1}}

	t.Run("ok", func(t *testing.T) {
		f := &fakeDecider{res: llm.DecisionResponse{Answers: map[string]llm.DecisionAnswer{QuestionID: good}, InputTokens: 5, OutputTokens: 1}}
		ans, in, out, err := Decide(context.Background(), f, "m", map[string]any{"request": "r"}, q)
		assert.NoErr(t, err)
		assert.Eq(t, "a", ans.Choice)
		assert.Eq(t, 5, in)
		assert.Eq(t, 1, out)
		assert.Eq(t, "m", f.req.Model)
		assert.Eq(t, 1, len(f.req.Questions))
	})
	t.Run("client error", func(t *testing.T) {
		boom := errors.New("boom")
		_, _, _, err := Decide(context.Background(), &fakeDecider{err: boom}, "m", nil, q)
		assert.True(t, errors.Is(err, boom))
	})
	t.Run("unrecognized", func(t *testing.T) {
		cases := map[string]llm.DecisionResponse{
			"no answers":   {},
			"other id":     {Answers: map[string]llm.DecisionAnswer{"x": good}},
			"extra answer": {Answers: map[string]llm.DecisionAnswer{QuestionID: good, "x": good}},
			"wrong type":   {Answers: map[string]llm.DecisionAnswer{QuestionID: {Type: "noul"}}},
		}
		for name, res := range cases {
			t.Run(name, func(t *testing.T) {
				_, _, _, err := Decide(context.Background(), &fakeDecider{res: res}, "m", nil, q)
				assert.True(t, errors.Is(err, ErrUnrecognized))
			})
		}
	})
}

func TestValidateChoice(t *testing.T) {
	opts := map[string]string{"a": "x", "b": "y", "c": "z"}
	ans := func(choice string, probs map[string]float64) llm.DecisionAnswer {
		return llm.DecisionAnswer{Type: "choice", Choice: choice, Probabilities: probs}
	}
	t.Run("ok", func(t *testing.T) {
		p, err := ValidateChoice(ans("a", map[string]float64{"a": 0.7, "b": 0.2, "c": 0.1}), opts)
		assert.NoErr(t, err)
		assert.Eq(t, 0.7, p["a"])
	})
	t.Run("sum within tolerance", func(t *testing.T) {
		_, err := ValidateChoice(ans("a", map[string]float64{"a": 0.71, "b": 0.2, "c": 0.1}), opts)
		assert.NoErr(t, err)
	})
	bad := map[string]llm.DecisionAnswer{
		"wrong type":     {Type: "noul", Choice: "a", Probabilities: map[string]float64{"a": 1, "b": 0, "c": 0}},
		"unknown choice": ans("z", map[string]float64{"a": 0.5, "b": 0.3, "c": 0.2}),
		"empty choice":   ans("", map[string]float64{"a": 0.5, "b": 0.3, "c": 0.2}),
		"missing option": ans("a", map[string]float64{"a": 0.6, "b": 0.4}),
		"extra option":   ans("a", map[string]float64{"a": 0.5, "b": 0.3, "c": 0.1, "d": 0.1}),
		"renamed option": ans("a", map[string]float64{"a": 0.5, "b": 0.3, "d": 0.2}),
		"NaN":            ans("a", map[string]float64{"a": math.NaN(), "b": 0.3, "c": 0.2}),
		"Inf":            ans("a", map[string]float64{"a": math.Inf(1), "b": 0, "c": 0}),
		"negative":       ans("a", map[string]float64{"a": 1.1, "b": -0.1, "c": 0}),
		"above one":      ans("a", map[string]float64{"a": 1.2, "b": 0, "c": 0}),
		"sum too low":    ans("a", map[string]float64{"a": 0.5, "b": 0.2, "c": 0.1}),
		"sum too high":   ans("a", map[string]float64{"a": 0.9, "b": 0.3, "c": 0.1}),
		"nil probs":      ans("a", nil),
	}
	for name, a := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := ValidateChoice(a, opts)
			assert.True(t, errors.Is(err, ErrUnrecognized))
		})
	}
}

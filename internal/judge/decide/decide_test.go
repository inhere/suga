package decide

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore/llm"
)

func opts(pairs ...string) []Option {
	var out []Option
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Option{ID: pairs[i], Desc: pairs[i+1]})
	}
	return out
}

func okReq() Request {
	return Request{Question: "接活吗", Options: opts("accept", "接", "ignore", "不接")}
}

func choiceAns(choice string, probs map[string]float64) llm.DecisionAnswer {
	return llm.DecisionAnswer{Type: "choice", Choice: choice, Probabilities: probs}
}

func TestNormalize(t *testing.T) {
	bad := map[string]func(*Request){
		"empty question": func(r *Request) { r.Question = "  " },
		"one option":     func(r *Request) { r.Options = opts("a", "x") },
		"nine options": func(r *Request) {
			r.Options = opts("a", "1", "b", "1", "c", "1", "d", "1", "e", "1", "f", "1", "g", "1", "h", "1", "i", "1")
		},
		"upper case id":         func(r *Request) { r.Options = opts("A", "x", "b", "y") },
		"empty id":              func(r *Request) { r.Options = opts("", "x", "b", "y") },
		"33 char id":            func(r *Request) { r.Options = opts(strings.Repeat("a", 33), "x", "b", "y") },
		"duplicate id":          func(r *Request) { r.Options = opts("a", "x", "a", "y") },
		"empty desc":            func(r *Request) { r.Options = opts("a", " ", "b", "y") },
		"min-prob without else": func(r *Request) { r.MinProb = 0.8 },
		"else without min-prob": func(r *Request) { r.Else = "ignore" },
		"min-prob above 1":      func(r *Request) { r.MinProb, r.Else = 1.1, "ignore" },
		"min-prob negative":     func(r *Request) { r.MinProb, r.Else = -0.1, "ignore" },
		"min-prob NaN":          func(r *Request) { r.MinProb, r.Else = math.NaN(), "ignore" },
		"else not an option":    func(r *Request) { r.MinProb, r.Else = 0.8, "zzz" },
		"state too large":       func(r *Request) { r.State = map[string]any{"text": strings.Repeat("a", MaxStateBytes+1)} },
		"state not JSON data":   func(r *Request) { r.State = map[string]any{"f": func() {}} },
	}
	for name, mut := range bad {
		t.Run("rejects "+name, func(t *testing.T) {
			r := okReq()
			mut(&r)
			err := r.Normalize()
			assert.Err(t, err)
			assert.True(t, errors.Is(err, ErrInvalid))
		})
	}

	t.Run("accepts", func(t *testing.T) {
		r := okReq()
		r.MinProb, r.Else = 1, "ignore"
		assert.NoErr(t, r.Normalize())
		r = okReq()
		r.Options = opts("a-1", "x", "b_2", "y", "c", "z", "d", "z", "e", "z", "f", "z", "g", "z", "h", "z")
		assert.NoErr(t, r.Normalize()) // 8 options, ids with - and _
		assert.Eq(t, map[string]any{}, r.DecisionState())
	})

	t.Run("state limit counts the redacted bytes", func(t *testing.T) {
		secret := "token=" + strings.Repeat("s", MaxStateBytes)
		r := okReq()
		r.State = map[string]any{"text": secret}
		assert.NoErr(t, r.Normalize()) // the raw value is over the limit, the redacted one is not
		r = okReq()
		r.State = map[string]any{"text": strings.Repeat("a", MaxStateBytes-len(`{"text":""}`))}
		assert.NoErr(t, r.Normalize()) // exactly at the limit
		r = okReq()
		r.State = map[string]any{"text": strings.Repeat("a", MaxStateBytes-len(`{"text":""}`)+1)}
		assert.Err(t, r.Normalize())
	})
}

func TestNormalizeTwice(t *testing.T) {
	r := okReq()
	r.State = map[string]any{"token=aaaaaaaa": "1", "token=bbbbbbbb": "2"}
	assert.NoErr(t, r.Normalize())
	before, _ := json.Marshal(r.State)
	assert.NoErr(t, r.Normalize()) // no-op: the colliding keys keep their suffixes
	after, _ := json.Marshal(r.State)
	assert.Eq(t, string(before), string(after))
	// a failed Normalize does not mark the request as done
	bad := okReq()
	bad.Question = ""
	assert.Err(t, bad.Normalize())
	bad.Question = "q"
	assert.NoErr(t, bad.Normalize())
}

func TestNormalizeScore(t *testing.T) {
	t.Run("generates one option per score", func(t *testing.T) {
		r := Request{Question: "q", Score: &ScoreRange{Min: 1, Max: 5}}
		assert.NoErr(t, r.Normalize())
		assert.Eq(t, 5, len(r.Options))
		assert.Eq(t, "1", r.Options[0].ID)
		assert.Eq(t, "5", r.Options[4].ID)
		assert.Eq(t, "3分（1 最差，5 最好）", r.Options[2].Desc)
	})
	t.Run("eleven tiers are allowed", func(t *testing.T) {
		r := Request{Question: "q", Score: &ScoreRange{Min: 0, Max: 10}}
		assert.NoErr(t, r.Normalize())
		assert.Eq(t, 11, len(r.Options))
	})
	t.Run("anchors override descriptions, any number", func(t *testing.T) {
		r := Request{Question: "q", Score: &ScoreRange{Min: 0, Max: 10}}
		// 10 anchors: more than the 8-option limit of single choice
		r.Options = opts("1", "缺少关键信息", "5", "可以直接开工", "0", "a", "2", "b", "3", "c", "4", "d", "6", "e", "7", "f", "8", "g", "9", "h")
		assert.NoErr(t, r.Normalize())
		assert.Eq(t, "缺少关键信息", r.Options[1].Desc)
		assert.Eq(t, "可以直接开工", r.Options[5].Desc)
		assert.Eq(t, 11, len(r.Options))
	})
	bad := map[string]Request{
		"min equals max":       {Score: &ScoreRange{Min: 3, Max: 3}},
		"min above max":        {Score: &ScoreRange{Min: 4, Max: 2}},
		"negative min":         {Score: &ScoreRange{Min: -1, Max: 3}},
		"max above 10":         {Score: &ScoreRange{Min: 0, Max: 11}},
		"anchor outside":       {Score: &ScoreRange{Min: 1, Max: 5}, Options: opts("6", "x")},
		"anchor not a number":  {Score: &ScoreRange{Min: 1, Max: 5}, Options: opts("a", "x")},
		"anchor not canonical": {Score: &ScoreRange{Min: 1, Max: 5}, Options: opts("03", "x")},
		"anchor duplicate":     {Score: &ScoreRange{Min: 1, Max: 5}, Options: opts("2", "x", "2", "y")},
		"anchor empty desc":    {Score: &ScoreRange{Min: 1, Max: 5}, Options: opts("2", " ")},
		"with min-prob":        {Score: &ScoreRange{Min: 1, Max: 5}, MinProb: 0.5},
		"with else":            {Score: &ScoreRange{Min: 1, Max: 5}, Else: "2"},
	}
	for name, r := range bad {
		t.Run("rejects "+name, func(t *testing.T) {
			r.Question = "q"
			err := r.Normalize()
			assert.Err(t, err)
			assert.True(t, errors.Is(err, ErrInvalid))
		})
	}
	t.Run("question carries range and direction", func(t *testing.T) {
		r := Request{Question: "这份材料够开工吗", Score: &ScoreRange{Min: 1, Max: 5}}
		assert.NoErr(t, r.Normalize())
		q := r.DecisionQuestion()
		assert.True(t, strings.HasPrefix(q.Instructions, "这份材料够开工吗"))
		assert.True(t, strings.HasSuffix(q.Instructions, "按 1–5 打分，1 最差，5 最好"))
		assert.Eq(t, "choice", q.Type)
		assert.Eq(t, 5, len(q.Options))
	})
}

func TestDecisionQuestion(t *testing.T) {
	r := okReq()
	assert.NoErr(t, r.Normalize())
	q := r.DecisionQuestion()
	assert.Eq(t, "choice", q.Type)
	assert.Eq(t, "接活吗", q.Instructions) // no score suffix for single choice
	assert.Eq(t, map[string]string{"accept": "接", "ignore": "不接"}, q.Options)
}

func TestScrubState(t *testing.T) {
	norm := func(t *testing.T, state map[string]any) map[string]any {
		t.Helper()
		r := okReq()
		r.State = state
		assert.NoErr(t, r.Normalize())
		return r.DecisionState()
	}
	t.Run("values are redacted, nested too", func(t *testing.T) {
		got := norm(t, map[string]any{"text": "use token=sk-live-abcdef123456 now", "n": map[string]any{"l": []any{"password=hunter2"}}, "num": 3})
		b, _ := json.Marshal(got)
		assert.StrNotContains(t, string(b), "sk-live-abcdef123456")
		assert.StrNotContains(t, string(b), "hunter2")
		assert.StrContains(t, string(b), `"num":3`)
	})
	t.Run("keys are redacted", func(t *testing.T) {
		got := norm(t, map[string]any{"token=sk-live-abcdef123456": "v"})
		b, _ := json.Marshal(got)
		assert.StrNotContains(t, string(b), "sk-live-abcdef123456")
	})
	t.Run("the value under a secret key is masked (whole layer)", func(t *testing.T) {
		got := norm(t, map[string]any{"api_key": "sk-live-abcdef123456", "note": "ok"})
		assert.Eq(t, "[REDACTED]", got["api_key"])
		assert.Eq(t, "ok", got["note"])
	})
	t.Run("colliding keys get suffixes, none is lost", func(t *testing.T) {
		got := norm(t, map[string]any{
			"token=aaaaaaaa": "1", "token=bbbbbbbb": "2", "token=cccccccc": "3",
		})
		assert.Eq(t, 3, len(got))
		// the values sit under secret-looking keys, so they are masked too
		for _, k := range []string{"token=[REDACTED]", "token=[REDACTED]#2", "token=[REDACTED]#3"} {
			_, ok := got[k]
			assert.True(t, ok, k)
		}
	})
	t.Run("a masked value last in the object does not break the state", func(t *testing.T) {
		got := norm(t, map[string]any{"a": "token=abc", "api_key": "zzz-secret"})
		assert.Eq(t, "[REDACTED]", got["api_key"])
		assert.Eq(t, "token=[REDACTED]", got["a"])
	})
	t.Run("typed Go values are accepted", func(t *testing.T) {
		got := norm(t, map[string]any{"m": map[string]string{"k": "v"}, "s": []string{"a"}})
		b, _ := json.Marshal(got)
		assert.Eq(t, `{"m":{"k":"v"},"s":["a"]}`, string(b))
	})
	t.Run("html is not escaped in the measured size", func(t *testing.T) {
		r := okReq()
		r.State = map[string]any{"t": strings.Repeat("<", MaxStateBytes/2)} // 1 byte each, 6 if escaped
		assert.NoErr(t, r.Normalize())
	})
}

func TestFromDecision(t *testing.T) {
	probs := map[string]float64{"accept": 0.7, "ignore": 0.3}
	t.Run("plain choice", func(t *testing.T) {
		r := okReq()
		assert.NoErr(t, r.Normalize())
		res, err := FromDecision(r, choiceAns("accept", probs))
		assert.NoErr(t, err)
		assert.Eq(t, "accept", res.Choice)
		assert.Eq(t, "model", res.DecidedBy)
		assert.Eq(t, "systemone", res.API)
		assert.Nil(t, res.ThresholdChecked)
		assert.Eq(t, 0.7, res.Probs["accept"])
		assert.Nil(t, res.Score)
	})
	t.Run("threshold keeps a confident choice", func(t *testing.T) {
		r := okReq()
		r.MinProb, r.Else = 0.6, "ignore"
		assert.NoErr(t, r.Normalize())
		res, err := FromDecision(r, choiceAns("accept", probs))
		assert.NoErr(t, err)
		assert.Eq(t, "accept", res.Choice)
		assert.Eq(t, "model", res.DecidedBy)
		assert.True(t, *res.ThresholdChecked)
	})
	t.Run("threshold overrides a weak choice", func(t *testing.T) {
		r := okReq()
		r.MinProb, r.Else = 0.8, "ignore"
		assert.NoErr(t, r.Normalize())
		res, err := FromDecision(r, choiceAns("accept", probs))
		assert.NoErr(t, err)
		assert.Eq(t, "ignore", res.Choice)
		assert.Eq(t, "threshold", res.DecidedBy)
		assert.True(t, *res.ThresholdChecked)
		assert.Eq(t, 0.7, res.Probs["accept"]) // probabilities stay as answered
	})
	t.Run("probability exactly at the threshold is kept", func(t *testing.T) {
		r := okReq()
		r.MinProb, r.Else = 0.7, "ignore"
		assert.NoErr(t, r.Normalize())
		res, _ := FromDecision(r, choiceAns("accept", probs))
		assert.Eq(t, "accept", res.Choice)
	})
	t.Run("an invalid answer is unrecognized", func(t *testing.T) {
		r := okReq()
		assert.NoErr(t, r.Normalize())
		for name, ans := range map[string]llm.DecisionAnswer{
			"unknown choice": choiceAns("zzz", probs),
			"missing probs":  choiceAns("accept", map[string]float64{"accept": 1}),
			"bad sum":        choiceAns("accept", map[string]float64{"accept": 0.9, "ignore": 0.5}),
		} {
			t.Run(name, func(t *testing.T) {
				_, err := FromDecision(r, ans)
				assert.True(t, errors.Is(err, judgecall.ErrUnrecognized))
			})
		}
	})
}

func TestFromDecisionScore(t *testing.T) {
	score := func(t *testing.T, sr ScoreRange, choice string, probs map[string]float64) Result {
		t.Helper()
		r := Request{Question: "q", Score: &sr}
		assert.NoErr(t, r.Normalize())
		res, err := FromDecision(r, choiceAns(choice, probs))
		assert.NoErr(t, err)
		return res
	}
	t.Run("expected score, two decimals", func(t *testing.T) {
		res := score(t, ScoreRange{1, 5}, "4", map[string]float64{"1": 0.05, "2": 0.1, "3": 0.2, "4": 0.45, "5": 0.2})
		// 0.05+0.2+0.6+1.8+1.0 = 3.65
		assert.Eq(t, 3.65, *res.Score)
		assert.Eq(t, "4", res.Choice)
		assert.Eq(t, []int{1, 5}, res.ScoreRange)
		assert.Eq(t, "model", res.DecidedBy)
		assert.Nil(t, res.ThresholdChecked)
	})
	t.Run("rounds to two decimals", func(t *testing.T) {
		res := score(t, ScoreRange{1, 3}, "3", map[string]float64{"1": 0.3333, "2": 0.3333, "3": 0.3334})
		assert.Eq(t, 2.0, *res.Score) // 0.3333+0.6666+1.0002 = 2.0001
	})
	t.Run("probabilities summing to 0.985 are normalized", func(t *testing.T) {
		res := score(t, ScoreRange{1, 3}, "3", map[string]float64{"1": 0, "2": 0, "3": 0.985})
		assert.Eq(t, 3.0, *res.Score) // 2.955/0.985, not 2.955
	})
	t.Run("a tie of the top tier takes the lower score", func(t *testing.T) {
		res := score(t, ScoreRange{1, 4}, "4", map[string]float64{"1": 0, "2": 0.5, "3": 0.5, "4": 0})
		assert.Eq(t, "2", res.Choice) // even though the model said 4
		assert.Eq(t, 2.5, *res.Score)
	})
	t.Run("choice is the most probable tier, not the model's pick", func(t *testing.T) {
		res := score(t, ScoreRange{1, 3}, "1", map[string]float64{"1": 0.2, "2": 0.2, "3": 0.6})
		assert.Eq(t, "3", res.Choice)
	})
	t.Run("zero is a real score", func(t *testing.T) {
		res := score(t, ScoreRange{0, 2}, "0", map[string]float64{"0": 1, "1": 0, "2": 0})
		assert.NotNil(t, res.Score)
		assert.Eq(t, 0.0, *res.Score)
		assert.Eq(t, "0", res.Choice)
	})
}

func TestResultJSON(t *testing.T) {
	enc := func(res Result) map[string]json.RawMessage {
		b, err := json.Marshal(res)
		assert.NoErr(t, err)
		m := map[string]json.RawMessage{}
		assert.NoErr(t, json.Unmarshal(b, &m))
		return m
	}
	t.Run("single choice from the decision model", func(t *testing.T) {
		yes := true
		m := enc(Result{Choice: "accept", DecidedBy: "model", ThresholdChecked: &yes, Probs: map[string]float64{"accept": 0.91, "reject": 0.09},
			API: "systemone", MS: 712, InTokens: 640, OutTokens: 38})
		assert.Eq(t, `true`, string(m["threshold_checked"]))
		assert.Eq(t, `{"accept":0.91,"reject":0.09}`, string(m["probs"]))
		for _, k := range []string{"fallback", "reason", "ms", "in_tokens", "out_tokens", "api", "choice", "decided_by"} {
			_, ok := m[k]
			assert.True(t, ok, k)
		}
		_, hasScore := m["score"]
		_, hasRange := m["score_range"]
		assert.False(t, hasScore)
		assert.False(t, hasRange)
	})
	t.Run("chat judge: probs null, no threshold field when unset", func(t *testing.T) {
		m := enc(Result{Choice: "a", DecidedBy: "model", API: "chat"})
		assert.Eq(t, `null`, string(m["probs"]))
		_, has := m["threshold_checked"]
		assert.False(t, has)
	})
	t.Run("threshold_checked false is kept", func(t *testing.T) {
		no := false
		m := enc(Result{Choice: "a", ThresholdChecked: &no})
		assert.Eq(t, `false`, string(m["threshold_checked"]))
	})
	t.Run("score zero and range are present", func(t *testing.T) {
		z := 0.0
		m := enc(Result{Choice: "0", Score: &z, ScoreRange: []int{0, 5}})
		assert.Eq(t, `0`, string(m["score"]))
		assert.Eq(t, `[0,5]`, string(m["score_range"]))
	})
	t.Run("field order follows the design", func(t *testing.T) {
		yes := true
		b, _ := json.Marshal(Result{Choice: "a", DecidedBy: "model", ThresholdChecked: &yes, API: "systemone"})
		assert.Eq(t, `{"choice":"a","decided_by":"model","threshold_checked":true,"probs":null,"api":"systemone","fallback":"","reason":"","ms":0,"in_tokens":0,"out_tokens":0}`, string(b))
	})
}

package sugasdk

// Tests of the SDK's decision entry: the request conversion, the error mapping
// and the result mapping. decideFn is replaced, so the domain and the models are
// not reached.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/decide"
)

// stubDecide replaces decideFn for one test and records the request it got.
func stubDecide(t *testing.T, run func(decide.Request) (decide.Result, error)) *decide.Request {
	t.Helper()
	got := &decide.Request{}
	old := decideFn
	t.Cleanup(func() { decideFn = old })
	decideFn = func(_ context.Context, req decide.Request, _ time.Duration) (decide.Result, error) {
		*got = req
		return run(req)
	}
	return got
}

func boolPtr(v bool) *bool { return &v }

func floatPtr(v float64) *float64 { return &v }

func TestDecide(t *testing.T) {
	ctx := context.Background()
	engine := &Engine{}

	t.Run("the request is converted field by field", func(t *testing.T) {
		var gotTimeout time.Duration
		old := decideFn
		t.Cleanup(func() { decideFn = old })
		var received decide.Request
		decideFn = func(_ context.Context, req decide.Request, timeout time.Duration) (decide.Result, error) {
			received, gotTimeout = req, timeout
			return decide.Result{Choice: "accept"}, nil
		}
		_, err := engine.Decide(ctx, DecideRequest{
			Question: "接活吗",
			Options:  []DecideOption{{ID: "accept", Desc: "接"}, {ID: "ignore", Desc: "不接"}},
			State:    map[string]any{"message": "帮我修个 bug"},
			MinProb:  0.8,
			Else:     "ignore",
			Timeout:  5 * time.Second,
		})
		assert.NoErr(t, err)
		assert.Eq(t, "接活吗", received.Question)
		assert.Eq(t, []decide.Option{{ID: "accept", Desc: "接"}, {ID: "ignore", Desc: "不接"}}, received.Options)
		assert.Eq(t, "帮我修个 bug", received.State["message"])
		assert.Eq(t, 0.8, received.MinProb)
		assert.Eq(t, "ignore", received.Else)
		assert.False(t, received.NoFallback)
		assert.Nil(t, received.Score)
		assert.Eq(t, 5*time.Second, gotTimeout)
	})

	t.Run("a success fills every field", func(t *testing.T) {
		start := time.Now()
		stubDecide(t, func(decide.Request) (decide.Result, error) {
			return decide.Result{Choice: "ignore", DecidedBy: decide.DecidedByThreshold,
				ThresholdChecked: boolPtr(true), Probs: map[string]float64{"accept": 0.5, "ignore": 0.5},
				API: decide.APISystemOne, Fallback: "", Reason: "", MS: time.Since(start).Milliseconds(),
				InTokens: 640, OutTokens: 38}, nil
		})
		res, err := engine.Decide(ctx, DecideRequest{Question: "q", MinProb: 0.8, Else: "ignore",
			Options: []DecideOption{{ID: "accept", Desc: "a"}, {ID: "ignore", Desc: "i"}}})
		assert.NoErr(t, err)
		assert.Eq(t, "ignore", res.Choice)
		assert.Eq(t, decide.DecidedByThreshold, res.DecidedBy)
		assert.Require(t, assert.NotNil(t, res.ThresholdChecked))
		assert.True(t, *res.ThresholdChecked)
		assert.Eq(t, 0.5, res.Probs["accept"])
		assert.Nil(t, res.Score)
		assert.Nil(t, res.ScoreRange)
		assert.Eq(t, decide.APISystemOne, res.API)
		assert.Eq(t, "", res.Fallback)
		assert.Eq(t, "", res.Reason)
		assert.True(t, res.MS >= 0)
		assert.Eq(t, 640, res.InTokens)
		assert.Eq(t, 38, res.OutTokens)
	})

	t.Run("a chat judge answer carries no probabilities", func(t *testing.T) {
		stubDecide(t, func(decide.Request) (decide.Result, error) {
			return decide.Result{Choice: "accept", DecidedBy: decide.DecidedByModel, ThresholdChecked: boolPtr(false),
				API: decide.APIChat, Fallback: "systemone: timeout", Reason: "looks like work", InTokens: 30}, nil
		})
		res, err := engine.Decide(ctx, DecideRequest{Question: "q", MinProb: 0.8, Else: "ignore",
			Options: []DecideOption{{ID: "accept", Desc: "a"}, {ID: "ignore", Desc: "i"}}})
		assert.NoErr(t, err)
		assert.Eq(t, decide.APIChat, res.API)
		assert.Nil(t, res.Probs)
		assert.False(t, *res.ThresholdChecked)
		assert.Eq(t, "looks like work", res.Reason)
		assert.NotEq(t, "", res.Fallback)
	})

	t.Run("a scoring request becomes a score range", func(t *testing.T) {
		got := stubDecide(t, func(req decide.Request) (decide.Result, error) {
			// The domain would build the options; the stub only checks the input.
			assert.Require(t, assert.NotNil(t, req.Score))
			assert.Eq(t, decide.ScoreRange{Min: 1, Max: 5}, *req.Score)
			assert.Eq(t, "1", req.Options[0].ID)
			return decide.Result{Choice: "4", DecidedBy: decide.DecidedByModel, Score: floatPtr(3.42),
				ScoreRange: []int{1, 5}, API: decide.APISystemOne}, nil
		})
		res, err := engine.Decide(ctx, DecideRequest{Question: "材料够开工吗", ScoreMin: 1, ScoreMax: 5,
			Options: []DecideOption{{ID: "1", Desc: "缺少关键信息"}}})
		assert.NoErr(t, err)
		assert.Eq(t, 1, got.Score.Min)
		assert.Eq(t, 5, got.Score.Max)
		assert.Eq(t, "4", res.Choice)
		assert.Require(t, assert.NotNil(t, res.Score))
		assert.Eq(t, 3.42, *res.Score)
		assert.Eq(t, []int{1, 5}, res.ScoreRange)
		assert.Nil(t, res.ThresholdChecked)
	})

	t.Run("the real wiring refuses an invalid request before any model", func(t *testing.T) {
		// No stub here: wiring.Decide normalizes the request first, so the error
		// arrives without a configuration and without a model call.
		_, err := engine.Decide(ctx, DecideRequest{Question: "  ",
			Options: []DecideOption{{ID: "accept", Desc: "a"}}})
		assert.Require(t, assert.Err(t, err))
		assert.True(t, errors.Is(err, ErrDecideInvalid), "want ErrDecideInvalid, got %v", err)
		assert.True(t, errors.Is(err, decide.ErrInvalid), "want decide.ErrInvalid, got %v", err)
	})

	t.Run("ScoreMin without ScoreMax stays a single-choice request", func(t *testing.T) {
		got := stubDecide(t, func(decide.Request) (decide.Result, error) { return decide.Result{}, nil })
		_, err := engine.Decide(ctx, DecideRequest{Question: "q", ScoreMin: 3,
			Options: []DecideOption{{ID: "a", Desc: "a"}, {ID: "b", Desc: "b"}}})
		assert.NoErr(t, err)
		assert.Nil(t, got.Score, "a zero ScoreMax keeps the single-choice mode (0 is a valid lower end)")
	})

	t.Run("a parameter error wraps ErrDecideInvalid and keeps the result", func(t *testing.T) {
		// The domain's own validation error: an empty question, which wiring
		// returns before any model is called.
		invalid := (&decide.Request{}).Normalize()
		assert.Require(t, assert.Err(t, invalid))
		stubDecide(t, func(decide.Request) (decide.Result, error) {
			return decide.Result{API: decide.APISystemOne, MS: 3}, invalid
		})
		res, err := engine.Decide(ctx, DecideRequest{Question: ""})
		assert.Require(t, assert.Err(t, err))
		assert.True(t, errors.Is(err, ErrDecideInvalid), "want ErrDecideInvalid, got %v", err)
		assert.True(t, errors.Is(err, decide.ErrInvalid), "want decide.ErrInvalid, got %v", err)
		assert.Eq(t, decide.APISystemOne, res.API)
		assert.Eq(t, int64(3), res.MS)
	})

	t.Run("a failure still carries the path, the fallback and the time", func(t *testing.T) {
		boom := errors.New("chat judge reply is not a valid choice")
		stubDecide(t, func(decide.Request) (decide.Result, error) {
			return decide.Result{API: decide.APIChat, Fallback: "systemone: down", MS: 42,
				InTokens: 30, OutTokens: 0}, boom
		})
		res, err := engine.Decide(ctx, DecideRequest{Question: "q", NoFallback: true,
			Options: []DecideOption{{ID: "accept", Desc: "a"}, {ID: "ignore", Desc: "i"}}})
		assert.Require(t, assert.Err(t, err))
		assert.True(t, errors.Is(err, boom))
		assert.False(t, errors.Is(err, ErrDecideInvalid), "a failure is not a parameter error")
		assert.Eq(t, decide.APIChat, res.API)
		assert.Eq(t, "systemone: down", res.Fallback)
		assert.Eq(t, int64(42), res.MS)
		assert.Eq(t, 30, res.InTokens)
	})

	t.Run("NoFallback reaches the domain request", func(t *testing.T) {
		got := stubDecide(t, func(decide.Request) (decide.Result, error) { return decide.Result{}, nil })
		_, err := engine.Decide(ctx, DecideRequest{Question: "q", NoFallback: true})
		assert.NoErr(t, err)
		assert.True(t, got.NoFallback)
	})

	t.Run("the result type and the JSON line of decide.Result match", func(t *testing.T) {
		assertDecideResultShape(t)
	})

	t.Run("every field of decide.Result is mapped", func(t *testing.T) {
		assertDecideResultMapping(t)
	})
}

// assertDecideResultShape compares the SDK result with the domain one by
// reflection: the same number of fields, the same names and the same JSON tags,
// so a field added to the domain cannot be forgotten here (or exported with a
// different JSON line than the command's).
func assertDecideResultShape(t *testing.T) {
	t.Helper()
	domain := reflect.TypeOf(decide.Result{})
	public := reflect.TypeOf(DecideResult{})
	assert.Require(t, assert.Eq(t, domain.NumField(), public.NumField()), "field count")
	for i := 0; i < domain.NumField(); i++ {
		d, p := domain.Field(i), public.Field(i)
		assert.Eq(t, d.Name, p.Name, "field %d name", i)
		assert.Eq(t, d.Tag.Get("json"), p.Tag.Get("json"), "field %s json tag", d.Name)
		assert.Eq(t, d.Type.Kind(), p.Type.Kind(), "field %s kind", d.Name)
	}
}

// assertDecideResultMapping converts a domain result whose every field carries a
// distinct value and compares field by field: a field the mapping forgets comes
// back as its zero value, so the reflection comparison fails.
func assertDecideResultMapping(t *testing.T) {
	t.Helper()
	domain := reflect.TypeOf(decide.Result{})
	filled := reflect.New(domain).Elem()
	for i := 0; i < domain.NumField(); i++ {
		f := filled.Field(i)
		switch f.Kind() {
		case reflect.String:
			f.SetString(fmt.Sprintf("field-%d", i))
		case reflect.Pointer:
			if f.Type().Elem().Kind() == reflect.Bool {
				on := i%2 == 0
				f.Set(reflect.ValueOf(&on))
			} else {
				score := float64(i) + 0.5
				f.Set(reflect.ValueOf(&score))
			}
		case reflect.Map:
			f.Set(reflect.ValueOf(map[string]float64{"k": float64(i)}))
		case reflect.Slice:
			f.Set(reflect.ValueOf([]int{i, i + 1}))
		case reflect.Int64:
			f.SetInt(int64(i) * 1000)
		case reflect.Int:
			f.SetInt(int64(i) + 7)
		default:
			t.Fatalf("unhandled kind of field %s: %s", domain.Field(i).Name, f.Kind())
		}
	}
	got := reflect.ValueOf(convertDecideResult(filled.Interface().(decide.Result)))
	for i := 0; i < domain.NumField(); i++ {
		name := domain.Field(i).Name
		want := filled.Field(i).Interface()
		give := got.FieldByName(name).Interface()
		assert.True(t, reflect.DeepEqual(want, give), "field %s is not mapped: want %v, got %v", name, want, give)
	}
}

// TestDecideResultJSON pins the wire shape the caller of the command also sees:
// probs is null for a chat judge answer, and the unused optional fields are
// omitted.
func TestDecideResultJSON(t *testing.T) {
	t.Run("a single-choice model answer", func(t *testing.T) {
		checked := true
		line, err := json.Marshal(DecideResult{Choice: "accept", DecidedBy: decide.DecidedByModel, ThresholdChecked: &checked,
			Probs: map[string]float64{"accept": 0.91, "reject": 0.09}, API: decide.APISystemOne, MS: 712,
			InTokens: 640, OutTokens: 38})
		assert.NoErr(t, err)
		assert.Eq(t, `{"choice":"accept","decided_by":"model","threshold_checked":true,"probs":{"accept":0.91,"reject":0.09},`+
			`"api":"systemone","fallback":"","reason":"","ms":712,"in_tokens":640,"out_tokens":38}`, string(line))
	})
	t.Run("a chat judge answer has null probabilities", func(t *testing.T) {
		score := 3.5
		line, err := json.Marshal(DecideResult{Choice: "4", DecidedBy: decide.DecidedByModel, Score: &score,
			ScoreRange: []int{1, 5}, API: decide.APIChat, Reason: "ok"})
		assert.NoErr(t, err)
		assert.Eq(t, `{"choice":"4","decided_by":"model","probs":null,"score":3.5,"score_range":[1,5],`+
			`"api":"chat","fallback":"","reason":"ok","ms":0,"in_tokens":0,"out_tokens":0}`, string(line))
	})
}

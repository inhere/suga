package wiring

// Tests of Decide with a fake decision model and a fake chat provider: the six
// paths of the design (decision model, threshold, fallback, no-fallback,
// outer timeout, invalid chat reply) and scoring on both paths.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/decide"
	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/llm"
)

// fakeDecider answers a decision request with a fixed choice and probabilities;
// wait blocks until the request's context ends (the short or the outer timeout).
type fakeDecider struct {
	choice string
	probs  map[string]float64
	err    error
	wait   bool
	calls  int
}

func (f *fakeDecider) Decide(ctx context.Context, _ llm.DecisionRequest) (llm.DecisionResponse, error) {
	f.calls++
	if f.wait {
		<-ctx.Done()
		return llm.DecisionResponse{}, ctx.Err()
	}
	if f.err != nil {
		return llm.DecisionResponse{}, f.err
	}
	return llm.DecisionResponse{
		Answers:     map[string]llm.DecisionAnswer{judgecall.QuestionID: {Type: "choice", Choice: f.choice, Probabilities: f.probs}},
		InputTokens: 100, OutputTokens: 7,
	}, nil
}

// decideHarness wires the seams of Decide: dj is the decision model (nil =
// not configured), chat the fallback provider; builds counts provider builds.
type decideHarness struct {
	dec    *fakeDecider
	chat   *judgeFake
	builds int
}

func newDecideHarness(t *testing.T, dec *fakeDecider, chat *judgeFake) *decideHarness {
	t.Helper()
	resetConfig(t)
	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k"}})
	h := &decideHarness{dec: dec, chat: chat}
	oldJudge, oldBuild := newDecisionJudgeFn, buildDecideChatProvider
	t.Cleanup(func() { newDecisionJudgeFn, buildDecideChatProvider = oldJudge, oldBuild })
	newDecisionJudgeFn = func(appconfig.ModelSettings) *decisionJudge {
		if h.dec == nil {
			return nil
		}
		return &decisionJudge{model: "m", timeout: 2 * time.Second, client: func() (judgecall.Decider, error) { return h.dec, nil }}
	}
	buildDecideChatProvider = func(appconfig.ModelSettings) (agentcore.Provider, error) {
		h.builds++
		return h.chat, nil
	}
	return h
}

func decideReq(t *testing.T) decide.Request {
	t.Helper()
	return decide.Request{
		Question: "接活吗",
		Options:  []decide.Option{{ID: "accept", Desc: "接"}, {ID: "ignore", Desc: "不接"}},
		State:    map[string]any{"text": "请帮我修一个 bug"},
	}
}

var probsAccept = map[string]float64{"accept": 0.9, "ignore": 0.1}

// captureWarn redirects slog's default logger into the returned buffer.
func captureWarn(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestDecide(t *testing.T) {
	chatOK := func() *judgeFake { return &judgeFake{reply: `{"choice":"accept","reason":"chat"}`} }
	ctx := context.Background()

	t.Run("decision model answers", func(t *testing.T) {
		h := newDecideHarness(t, &fakeDecider{choice: "accept", probs: probsAccept}, chatOK())
		res, err := Decide(ctx, decideReq(t), 0)
		assert.NoErr(t, err)
		assert.Eq(t, "accept", res.Choice)
		assert.Eq(t, "model", res.DecidedBy)
		assert.Eq(t, "systemone", res.API)
		assert.Eq(t, "", res.Fallback)
		assert.Eq(t, 0.9, res.Probs["accept"])
		assert.Eq(t, 100, res.InTokens)
		assert.Eq(t, 7, res.OutTokens)
		assert.True(t, res.MS >= 0)
		assert.Eq(t, 0, h.builds)
		assert.Eq(t, int32(0), h.chat.calls.Load())
	})

	t.Run("threshold overrides a weak answer", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{choice: "accept", probs: map[string]float64{"accept": 0.6, "ignore": 0.4}}, chatOK())
		req := decideReq(t)
		req.MinProb, req.Else = 0.8, "ignore"
		res, err := Decide(ctx, req, 0)
		assert.NoErr(t, err)
		assert.Eq(t, "ignore", res.Choice)
		assert.Eq(t, "threshold", res.DecidedBy)
		assert.True(t, *res.ThresholdChecked)
	})

	t.Run("failure falls back to the chat judge and warns", func(t *testing.T) {
		warn := captureWarn(t)
		h := newDecideHarness(t, &fakeDecider{err: errors.New("boom token=sk-live-abcdef123456")}, chatOK())
		req := decideReq(t)
		req.MinProb, req.Else = 0.8, "ignore"
		res, err := Decide(ctx, req, 0)
		assert.NoErr(t, err)
		assert.Eq(t, "accept", res.Choice)
		assert.Eq(t, "chat", res.API)
		assert.Nil(t, res.Probs)
		assert.NotEq(t, "", res.Fallback)
		assert.StrNotContains(t, res.Fallback, "sk-live-abcdef123456")
		assert.False(t, *res.ThresholdChecked) // the threshold could not be checked
		assert.Eq(t, 30, res.InTokens)
		assert.Eq(t, 1, h.builds)
		assert.Eq(t, 1, strings.Count(warn.String(), "falling back"))
	})

	t.Run("an unrecognized answer falls back too", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{choice: "accept", probs: map[string]float64{"accept": 0.9, "ignore": 0.9}}, chatOK())
		res, err := Decide(ctx, decideReq(t), 0)
		assert.NoErr(t, err)
		assert.Eq(t, "chat", res.API)
		assert.StrContains(t, res.Fallback, "unrecognized")
	})

	t.Run("no decision model configured: the chat judge answers, no fallback reason", func(t *testing.T) {
		warn := captureWarn(t)
		newDecideHarness(t, nil, chatOK())
		res, err := Decide(ctx, decideReq(t), 0)
		assert.NoErr(t, err)
		assert.Eq(t, "chat", res.API)
		assert.Eq(t, "", res.Fallback)
		assert.Eq(t, "", warn.String())
	})

	t.Run("no-fallback: a failing decision model is an error", func(t *testing.T) {
		h := newDecideHarness(t, &fakeDecider{err: errors.New("boom")}, chatOK())
		req := decideReq(t)
		req.NoFallback = true
		res, err := Decide(ctx, req, 0)
		assert.Err(t, err)
		assert.Eq(t, "systemone", res.API)
		assert.StrContains(t, res.Fallback, "boom")
		assert.True(t, res.MS >= 0)
		assert.Eq(t, 0, h.builds)
		assert.Eq(t, int32(0), h.chat.calls.Load())
	})

	t.Run("no-fallback: an unrecognized answer is an error", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{choice: "zzz", probs: probsAccept}, chatOK())
		req := decideReq(t)
		req.NoFallback = true
		res, err := Decide(ctx, req, 0)
		assert.True(t, errors.Is(err, judgecall.ErrUnrecognized))
		assert.Eq(t, "systemone", res.API)
	})

	t.Run("no-fallback: no decision model is an error", func(t *testing.T) {
		h := newDecideHarness(t, nil, chatOK())
		req := decideReq(t)
		req.NoFallback = true
		res, err := Decide(ctx, req, 0)
		assert.Err(t, err)
		assert.Eq(t, "systemone", res.API)
		assert.Eq(t, "", res.Fallback)
		assert.Eq(t, 0, h.builds)
	})

	t.Run("outer timeout during the decision model: no fallback", func(t *testing.T) {
		h := newDecideHarness(t, &fakeDecider{wait: true}, chatOK())
		start := time.Now()
		res, err := Decide(ctx, decideReq(t), 100*time.Millisecond)
		assert.Eq(t, context.DeadlineExceeded, err)
		assert.Eq(t, "systemone", res.API)
		assert.Eq(t, "", res.Fallback)
		assert.True(t, time.Since(start) < time.Second) // the 2s own timeout did not run
		assert.Eq(t, 0, h.builds)
		assert.Eq(t, int32(0), h.chat.calls.Load())
	})

	t.Run("a cancelled caller does not fall back", func(t *testing.T) {
		h := newDecideHarness(t, &fakeDecider{wait: true}, chatOK())
		cctx, cancel := context.WithCancel(ctx)
		time.AfterFunc(50*time.Millisecond, cancel)
		_, err := Decide(cctx, decideReq(t), 0)
		assert.Eq(t, context.Canceled, err)
		assert.Eq(t, 0, h.builds)
	})

	t.Run("the decision model's own timeout still falls back", func(t *testing.T) {
		h := newDecideHarness(t, &fakeDecider{wait: true}, chatOK())
		old := newDecisionJudgeFn
		newDecisionJudgeFn = func(s appconfig.ModelSettings) *decisionJudge {
			dj := old(s)
			dj.timeout = 50 * time.Millisecond // shorter than the outer budget
			return dj
		}
		res, err := Decide(ctx, decideReq(t), 5*time.Second)
		assert.NoErr(t, err)
		assert.Eq(t, "chat", res.API)
		assert.NotEq(t, "", res.Fallback)
		assert.Eq(t, 1, h.builds)
	})

	t.Run("outer timeout during the chat judge", func(t *testing.T) {
		chat := &judgeFake{wait: true}
		h := newDecideHarness(t, &fakeDecider{err: errors.New("down")}, chat)
		res, err := Decide(ctx, decideReq(t), 150*time.Millisecond)
		assert.Eq(t, context.DeadlineExceeded, err)
		assert.Eq(t, "chat", res.API)
		assert.NotEq(t, "", res.Fallback)
		assert.Eq(t, 1, h.builds)
		assert.Eq(t, int32(1), chat.calls.Load()) // not retried
	})

	t.Run("chat judge reply not valid", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{err: errors.New("down")}, &judgeFake{reply: `{"choice":"nope","reason":"x"}`})
		res, err := Decide(ctx, decideReq(t), 0)
		assert.True(t, errors.Is(err, decide.ErrNoAnswer))
		assert.Eq(t, "chat", res.API)
		assert.NotEq(t, "", res.Fallback)
		assert.True(t, res.MS >= 0)
	})

	t.Run("the chat provider cannot be built", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{err: errors.New("down")}, chatOK())
		boom := errors.New("no key")
		buildDecideChatProvider = func(appconfig.ModelSettings) (agentcore.Provider, error) { return nil, boom }
		res, err := Decide(ctx, decideReq(t), 0)
		assert.True(t, errors.Is(err, boom))
		assert.Eq(t, "chat", res.API)
		assert.NotEq(t, "", res.Fallback)
	})

	t.Run("an invalid request calls no model", func(t *testing.T) {
		h := newDecideHarness(t, &fakeDecider{choice: "accept", probs: probsAccept}, chatOK())
		req := decideReq(t)
		req.Question = ""
		_, err := Decide(ctx, req, 0)
		assert.True(t, errors.Is(err, decide.ErrInvalid))
		assert.Eq(t, 0, h.dec.calls)
	})

	t.Run("unreadable model settings", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{}, chatOK())
		gkconfig.Reset() // no model configured
		_, err := Decide(ctx, decideReq(t), 0)
		assert.Err(t, err)
	})
}

func TestDecideScore(t *testing.T) {
	req := func() decide.Request {
		return decide.Request{Question: "材料够开工吗", Score: &decide.ScoreRange{Min: 1, Max: 5}, State: map[string]any{"text": "x"}}
	}
	t.Run("decision model: expected score", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{choice: "4", probs: map[string]float64{"1": 0, "2": 0, "3": 0.2, "4": 0.6, "5": 0.2}}, &judgeFake{})
		res, err := Decide(context.Background(), req(), 0)
		assert.NoErr(t, err)
		assert.Eq(t, "systemone", res.API)
		assert.Eq(t, "4", res.Choice)
		assert.Eq(t, 4.0, *res.Score)
		assert.Eq(t, []int{1, 5}, res.ScoreRange)
	})
	t.Run("fallback: the chat judge's tier", func(t *testing.T) {
		newDecideHarness(t, &fakeDecider{err: errors.New("down")}, &judgeFake{reply: `{"choice":3,"reason":"r"}`})
		res, err := Decide(context.Background(), req(), 0)
		assert.NoErr(t, err)
		assert.Eq(t, "chat", res.API)
		assert.Eq(t, "3", res.Choice)
		assert.Eq(t, 3.0, *res.Score)
		assert.NotEq(t, "", res.Fallback)
		assert.Nil(t, res.ThresholdChecked)
	})
}

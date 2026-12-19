package wiring

// Tests of the decision model (System One) path of the stall and origin
// judges with a fake System One server: success, every fallback cause, and
// the two cases that must not fall back (a cancelled caller, an ended outer
// budget). Design 2026-12-04.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/internal/judge/originjudge"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// sysOne is a fake System One server. answer returns the choice and the
// probabilities by option id; status != 0 answers with that HTTP status and
// body; wait blocks until the request is done.
type sysOne struct {
	srv    *httptest.Server
	calls  atomic.Int32
	choice string
	probs  map[string]float64
	status int
	body   string
	wait   bool
}

func newSysOne(t *testing.T, choice string, probs map[string]float64) *sysOne {
	t.Helper()
	s := &sysOne{choice: choice, probs: probs}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		// Read the body first: the server only notices a client that went away
		// (r.Context) after the request body is consumed.
		_, _ = io.Copy(io.Discard, r.Body)
		if s.wait {
			<-r.Context().Done()
			return
		}
		if s.status != 0 {
			w.WriteHeader(s.status)
			_, _ = w.Write([]byte(s.body))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{judgecall.QuestionID: map[string]any{
				"type": "choice", "choice": s.choice, "probabilities": s.probs, "confidence": 0.9}},
			"usage": map[string]any{"input_tokens": 100, "output_tokens": 0},
		})
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// decisionSettings are model settings whose decision model is the fake server.
func decisionSettings(s *sysOne) appconfig.ModelSettings {
	return appconfig.ModelSettings{Decision: &appconfig.ModelSpec{
		Provider: appconfig.ProviderConfig{ID: "sys", Type: appconfig.ProviderTypeSystemOne, BaseURL: s.srv.URL, APIKey: "k"},
		Model:    "decider",
	}}
}

var probsAllow = map[string]float64{"allow": 0.95, "deny": 0.03, "ask": 0.02}

// originDecision builds an originJudge over the fake server with chat as fallback.
func originDecision(t *testing.T, s *sysOne, chat *judgeFake) *originJudge {
	t.Helper()
	resetConfig(t)
	return &originJudge{
		timeout:  2 * time.Second,
		decision: newDecisionJudge(decisionSettings(s)),
		provider: func() (api.Provider, error) { return chat, nil },
	}
}

func originInput() originjudge.Input {
	return originjudge.Input{UserRequest: "install it", Untrusted: originjudge.Material{Tool: "host_exec", Category: "execute", Source: "web_fetch"}}
}

func TestOriginJudgeDecision(t *testing.T) {
	chatAsk := func() *judgeFake { return &judgeFake{reply: `{"decision":"ask","reason":"chat"}`} }
	t.Run("success skips the chat judge", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		chat := chatAsk()
		v, err := originDecision(t, s, chat).run(context.Background(), originInput())
		assert.NoErr(t, err)
		assert.Eq(t, originjudge.DecisionAllow, v.Decision)
		assert.Eq(t, "systemone", v.API)
		assert.Eq(t, "", v.Fallback)
		assert.Eq(t, 100, v.InTokens)
		assert.Eq(t, int32(0), chat.calls.Load())
	})
	t.Run("without a decision model the chat judge runs as before", func(t *testing.T) {
		resetConfig(t)
		chat := chatAsk()
		j := &originJudge{timeout: time.Second, provider: func() (api.Provider, error) { return chat, nil }}
		v, err := j.run(context.Background(), originInput())
		assert.NoErr(t, err)
		assert.Eq(t, "chat", v.API)
		assert.Eq(t, "", v.Fallback)
	})
	t.Run("a weak allow is only ask", func(t *testing.T) {
		s := newSysOne(t, "allow", map[string]float64{"allow": 0.7, "deny": 0.1, "ask": 0.2})
		v, err := originDecision(t, s, chatAsk()).run(context.Background(), originInput())
		assert.NoErr(t, err)
		assert.Eq(t, originjudge.DecisionAsk, v.Decision)
	})
	fallbacks := map[string]func(*sysOne, *originJudge){
		"http error": func(s *sysOne, _ *originJudge) {
			s.status, s.body = 500, `{"error":{"message":"boom token=sk-live-abcdef123456 `+strings.Repeat("x", 400)+`"}}`
		},
		"short timeout": func(s *sysOne, j *originJudge) { s.wait = true; j.decision.timeout = 50 * time.Millisecond },
		"client build fails": func(_ *sysOne, j *originJudge) {
			j.decision.client = func() (judgecall.Decider, error) { return nil, errors.New("no client") }
		},
		"unrecognized answer": func(s *sysOne, _ *originJudge) {
			s.probs = map[string]float64{"allow": 0.9, "deny": 0.9, "ask": 0.9}
		},
	}
	for name, setup := range fallbacks {
		t.Run("fallback: "+name, func(t *testing.T) {
			s := newSysOne(t, "allow", probsAllow)
			chat := chatAsk()
			j := originDecision(t, s, chat)
			setup(s, j)
			v, err := j.run(context.Background(), originInput())
			assert.NoErr(t, err)
			assert.Eq(t, originjudge.DecisionAsk, v.Decision)
			assert.Eq(t, "chat", v.API)
			assert.NotEq(t, "", v.Fallback)
			assert.Eq(t, int32(1), chat.calls.Load())
			assert.True(t, len([]rune(v.Fallback)) <= 200)
			assert.StrNotContains(t, v.Fallback, "sk-live-abcdef123456")
		})
	}
	t.Run("fallback reason is redacted before it is cut", func(t *testing.T) {
		long := errors.New(strings.Repeat("a", 190) + " token=sk-live-abcdef123456")
		r := fallbackReason(long)
		assert.StrNotContains(t, r, "sk-live")
		assert.True(t, len([]rune(r)) <= 200)
	})
	t.Run("a cancelled caller does not fall back", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		s.wait = true
		chat := chatAsk()
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)
		_, err := originDecision(t, s, chat).run(ctx, originInput())
		assert.Eq(t, context.Canceled, err)
		assert.Eq(t, int32(0), chat.calls.Load())
	})
	t.Run("an ended outer budget does not fall back", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		s.wait = true
		chat := chatAsk()
		j := originDecision(t, s, chat)
		j.timeout = 80 * time.Millisecond // the outer budget; System One's own 5s is longer
		_, err := j.run(context.Background(), originInput())
		assert.Eq(t, context.DeadlineExceeded, err)
		assert.Eq(t, int32(0), chat.calls.Load())
	})
}

// TestOriginGuardDecisionTrace: the tool path reports the decision model's
// fields in the approval report.
func TestOriginGuardDecisionTrace(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		chat := &judgeFake{reply: `{"decision":"deny","reason":"chat"}`}
		h := newJudgeHarness(t, chat, false)
		h.guard.judge = originDecision(t, s, chat)
		assert.NoErr(t, h.decide())
		r := h.report()
		assert.Eq(t, "allow", r.OriginJudge)
		assert.Eq(t, "systemone", r.OriginJudgeAPI)
		assert.Eq(t, 0.95, r.OriginJudgeProbs["allow"])
		assert.Eq(t, "", r.OriginJudgeFallback)
		assert.Eq(t, "判断模型 allow（p=0.95）", r.OriginJudgeReason)
		assert.Eq(t, int32(0), chat.calls.Load())
	})
	t.Run("fallback", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		s.status, s.body = 500, `{"error":{"message":"down"}}`
		chat := &judgeFake{reply: `{"decision":"allow","reason":"chat ok"}`}
		h := newJudgeHarness(t, chat, false)
		h.guard.judge = originDecision(t, s, chat)
		assert.NoErr(t, h.decide())
		r := h.report()
		assert.Eq(t, "allow", r.OriginJudge)
		assert.Eq(t, "chat", r.OriginJudgeAPI)
		assert.NotEq(t, "", r.OriginJudgeFallback)
		assert.Eq(t, int32(1), chat.calls.Load())
	})
	t.Run("cancelled turn aborts", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		s.wait = true
		chat := &judgeFake{reply: `{"decision":"allow","reason":"x"}`}
		h := newJudgeHarness(t, chat, false)
		h.guard.judge = originDecision(t, s, chat)
		ctx, cancel := context.WithCancel(h.ctx)
		h.ctx = ctx
		time.AfterFunc(50*time.Millisecond, cancel)
		assert.Eq(t, context.Canceled, h.decide())
		assert.Eq(t, int32(0), chat.calls.Load())
	})
}

// TestWorkerOriginDecision: the worker approval path shares originJudge.run, so
// it asks the decision model too and falls back the same way.
func TestWorkerOriginDecision(t *testing.T) {
	t.Run("a decision allow passes without the chat judge", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		chat := &judgeFake{reply: `{"decision":"deny","reason":"chat"}`}
		e := newSDKWorkerEnv(t, tools.ApproverFunc(func(context.Context, api.ToolCall, api.Tool) error { return nil }))
		e.host.judge = originDecision(t, s, chat)
		e.host.parent = parentRunner(t, "install the project")
		e.origin.Record(testParentSession, "web_fetch", fetchedPage)
		assert.NoErr(t, e.decide(shellCall(copiedCommand), e.shell()))
		assert.Eq(t, int32(1), s.calls.Load())
		assert.Eq(t, int32(0), chat.calls.Load())
	})
	t.Run("a failing decision model falls back to the chat judge", func(t *testing.T) {
		s := newSysOne(t, "allow", probsAllow)
		s.status, s.body = 503, "down"
		chat := &judgeFake{reply: `{"decision":"deny","reason":"chat"}`}
		e := newSDKWorkerEnv(t, tools.ApproverFunc(func(context.Context, api.ToolCall, api.Tool) error { return nil }))
		e.host.judge = originDecision(t, s, chat)
		e.host.parent = parentRunner(t, "install the project")
		e.origin.Record(testParentSession, "web_fetch", fetchedPage)
		err := e.decide(shellCall(copiedCommand), e.shell())
		assert.True(t, isRefusal(err), "%v", err)
		assert.Eq(t, int32(1), chat.calls.Load())
	})
}

func TestStallJudgeDecision(t *testing.T) {
	probs := map[string]float64{"continue": 0.93, "done": 0.05, "wait": 0.02}
	build := func(t *testing.T, s *sysOne, chat *judgeFake) func(context.Context, stalljudge.Input) (stalljudge.Verdict, error) {
		resetConfig(t)
		return newStallJudge(decisionSettings(s), chat, personal.EstimateOptions{Mode: personal.EstimateOff})
	}
	in := stalljudge.Input{UserRequest: "做 T5", AnswerTail: "写 T5 单测。"}
	chatDone := func() *judgeFake { return &judgeFake{reply: `{"decision":"done","reason":"chat"}`} }

	t.Run("success", func(t *testing.T) {
		s := newSysOne(t, "continue", probs)
		chat := chatDone()
		v, err := build(t, s, chat)(context.Background(), in)
		assert.NoErr(t, err)
		assert.Eq(t, stalljudge.DecisionContinue, v.Decision)
		assert.Eq(t, "systemone", v.API)
		assert.Eq(t, 0.93, v.Probs["continue"])
		assert.Eq(t, int32(0), chat.calls.Load())
	})
	t.Run("fallback on http error", func(t *testing.T) {
		s := newSysOne(t, "continue", probs)
		s.status, s.body = 500, `{"error":{"message":"down"}}`
		chat := chatDone()
		v, err := build(t, s, chat)(context.Background(), in)
		assert.NoErr(t, err)
		assert.Eq(t, stalljudge.DecisionDone, v.Decision)
		assert.Eq(t, "chat", v.API)
		assert.NotEq(t, "", v.Fallback)
		assert.Eq(t, int32(1), chat.calls.Load())
	})
	t.Run("fallback on short timeout", func(t *testing.T) {
		s := newSysOne(t, "continue", probs)
		s.wait = true
		chat := chatDone()
		resetConfig(t)
		old := decisionTimeout
		decisionTimeout = 50 * time.Millisecond
		defer func() { decisionTimeout = old }()
		v, err := newStallJudge(decisionSettings(s), chat, personal.EstimateOptions{Mode: personal.EstimateOff})(context.Background(), in)
		assert.NoErr(t, err)
		assert.Eq(t, "chat", v.API)
		assert.NotEq(t, "", v.Fallback)
		assert.Eq(t, int32(1), chat.calls.Load())
	})
	t.Run("a cancelled caller does not fall back", func(t *testing.T) {
		s := newSysOne(t, "continue", probs)
		s.wait = true
		chat := chatDone()
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)
		_, err := build(t, s, chat)(ctx, in)
		assert.Eq(t, context.Canceled, err)
		assert.Eq(t, int32(0), chat.calls.Load())
	})
	t.Run("an ended outer budget does not fall back", func(t *testing.T) {
		s := newSysOne(t, "continue", probs)
		s.wait = true
		chat := chatDone()
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
		defer cancel()
		_, err := build(t, s, chat)(ctx, in)
		assert.Eq(t, context.DeadlineExceeded, err)
		assert.Eq(t, int32(0), chat.calls.Load())
	})
}

// TestDecisionClientBuildFailure: a client that cannot be built is a System
// One failure, so the judges use the chat path.
func TestDecisionClientBuildFailure(t *testing.T) {
	resetConfig(t)
	// An empty base_url makes llm.NewDecisionClient fail.
	st := appconfig.ModelSettings{Decision: &appconfig.ModelSpec{
		Provider: appconfig.ProviderConfig{ID: "sys", Type: appconfig.ProviderTypeSystemOne}, Model: "decider"}}
	chat := &judgeFake{reply: `{"decision":"done","reason":"chat"}`}
	judge := newStallJudge(st, chat, personal.EstimateOptions{Mode: personal.EstimateOff})
	v, err := judge(context.Background(), stalljudge.Input{UserRequest: "x", AnswerTail: "y"})
	assert.NoErr(t, err)
	assert.Eq(t, "chat", v.API)
	assert.StrContains(t, v.Fallback, "base_url")
}

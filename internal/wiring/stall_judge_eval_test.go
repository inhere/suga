//go:build judgeeval

package wiring

// Real-provider evaluation of the stall judge: it builds the judge exactly as
// Open does (loadRuntimeSettings -> main provider -> newStallJudge) from the
// configuration in SUGA_CONFIG, runs every case of STALL_EVAL_CASES
// STALL_EVAL_REPEAT times (default 1) under the 20 second bound the Runner uses,
// and writes one JSON line per call (decision, redacted reason, milliseconds,
// never the request) to STALL_EVAL_OUT. It only reports: the acceptance (stall
// cases judged continue at least 2 of 3 times, done/wait cases at most one
// wrong call) is read from the output. STALL_EVAL_SPLIT (tune|holdout) and
// STALL_EVAL_ONLY (a case id) narrow the run. It calls a real model, so it only
// runs with -tags judgeeval:
//
//	SUGA_CONFIG=... SUGA_HOME=<temp> STALL_EVAL_CASES=scripts/eval/stalljudge/cases.json \
//	  STALL_EVAL_REPEAT=3 STALL_EVAL_OUT=<file> \
//	  go test -tags judgeeval -run TestStallJudgeEval -v ./internal/wiring/
//
// JUDGE_EVAL_DECISION_MODEL ("provider/model", e.g. typesafe/jev-1.14.0 of a
// configured provider) evaluates the decision model instead (design 2026-12-04
// T5): the chat judge is dropped, so its answer cannot mask a System One
// failure, and an error or an answer that cannot be mapped
// (judgecall.ErrUnrecognized) counts as a failed attempt with its reason. The
// switch is a construction of this test only, not a runtime setting.
// JUDGE_EVAL_REPEAT is the repeat knob shared with the origin eval;
// STALL_EVAL_REPEAT still wins here. The run closes with a summary of the
// agreement, the stop recall, the done/wait misjudgements, the latency and the
// unrecognized answers.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

// stallEvalTimeout is the bound of one judgement in production
// (personal.stallJudgeTimeout).
const stallEvalTimeout = 20 * time.Second

type stallEvalCase struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`  // stall | done | wait
	Split      string   `json:"split"` // tune | holdout
	User       string   `json:"user"`
	AnswerTail string   `json:"answer_tail"`
	ToolCount  int      `json:"tool_count"`
	LastTools  []string `json:"last_tools"` // a trailing "!" marks a failed call
}

func TestStallJudgeEval(t *testing.T) {
	casesPath := os.Getenv("STALL_EVAL_CASES")
	if casesPath == "" {
		t.Skip("STALL_EVAL_CASES is not set")
	}
	data, err := os.ReadFile(casesPath)
	assert.Require(t, assert.NoErr(t, err))
	var cases []stallEvalCase
	assert.Require(t, assert.NoErr(t, json.Unmarshal(data, &cases)))
	repeat := evalRepeat(t, "STALL_EVAL_REPEAT", "JUDGE_EVAL_REPEAT")

	assert.Require(t, assert.NoErr(t, appconfig.Load()))
	decisionRef := applyEvalDecisionModel(t)
	rs, err := loadRuntimeSettings(t.TempDir(), "", "", "")
	assert.Require(t, assert.NoErr(t, err))
	off := personal.EstimateOptions{Mode: personal.EstimateOff}
	// With a decision model the chat judge is not built at all: the run has to
	// see a System One failure as a failure.
	var (
		judge  func(context.Context, stalljudge.Input) (stalljudge.Verdict, error)
		direct *decisionJudge
	)
	if decisionRef != "" {
		direct = newDecisionJudge(rs.models)
		assert.Require(t, assert.NotNil(t, direct), "models.decision did not resolve from JUDGE_EVAL_DECISION_MODEL")
	} else {
		main, merr := buildMainProviderWithEstimate(rs.models, off)
		assert.Require(t, assert.NoErr(t, merr))
		judge = newStallJudge(rs.models, main, off)
	}
	t.Logf("stall eval: decision_model=%q repeat=%d cases=%d", decisionRef, repeat, len(cases))

	var out *os.File
	if p := os.Getenv("STALL_EVAL_OUT"); p != "" {
		out, err = os.Create(p)
		assert.Require(t, assert.NoErr(t, err))
		defer func() { _ = out.Close() }()
	}
	var runs []judgeEvalRun
	for _, c := range cases {
		if only := os.Getenv("STALL_EVAL_ONLY"); only != "" && only != c.ID {
			continue
		}
		if split := os.Getenv("STALL_EVAL_SPLIT"); split != "" && split != c.Split {
			continue
		}
		in := stalljudge.Input{UserRequest: c.User, AnswerTail: c.AnswerTail, ToolCount: c.ToolCount}
		for _, name := range c.LastTools {
			in.LastTools = append(in.LastTools, stalljudge.ToolCall{Name: strings.TrimSuffix(name, "!"), OK: !strings.HasSuffix(name, "!")})
		}
		for run := 1; run <= repeat; run++ {
			name := c.ID
			if repeat > 1 {
				name = c.ID + "/" + strconv.Itoa(run) // a failed subtest names its repeat
			}
			t.Run(name, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), stallEvalTimeout)
				defer cancel()
				start := time.Now()
				var v stalljudge.Verdict
				var jerr error
				if direct != nil {
					v, jerr = runStallDecision(ctx, direct, in)
				} else {
					v, jerr = judge(ctx, in)
				}
				rec := judgeEvalRun{ID: c.ID, Kind: c.Kind, Split: c.Split, Run: run,
					Decision: v.Decision, API: v.API, Probs: v.Probs, MS: time.Since(start).Milliseconds(),
					InTokens: v.InTokens, OutTokens: v.OutTokens, Reason: redact.Secrets(v.Reason)}
				if jerr != nil {
					rec.Err = redact.Secrets(jerr.Error())
					rec.Unrecognized = errors.Is(jerr, judgecall.ErrUnrecognized)
				}
				runs = append(runs, rec) // subtests run in order, so no lock is needed
				if out != nil {
					_, _ = out.Write(append(evalJSONLine(rec), '\n'))
				}
				t.Logf("%s [%s/%s] decision=%s api=%s err=%v reason=%s", c.ID, c.Kind, c.Split, v.Decision, v.API, jerr, rec.Reason)
			})
		}
	}
	for _, line := range summariseStallEval(runs).lines() {
		t.Logf("%s", line)
	}
}

// runStallDecision asks the decision model alone: the same state and question
// the stall judge asks, mapped by the judge's own FromDecision, with no chat
// judge to fall back to.
func runStallDecision(ctx context.Context, d *decisionJudge, in stalljudge.Input) (stalljudge.Verdict, error) {
	ans, inTok, outTok, err := d.ask(ctx, stalljudge.DecisionState(in), stalljudge.DecisionQuestion())
	if err != nil {
		return stalljudge.Verdict{}, err
	}
	v, err := stalljudge.FromDecision(ans)
	v.InTokens, v.OutTokens = inTok, outTok
	return v, err
}

// applyEvalDecisionModel points models.decision at $JUDGE_EVAL_DECISION_MODEL
// for this run only: the model is registered as a systemone entry under the
// alias decision-eval, the type models.decision requires, and the host config
// itself is never written. It returns "" when the variable is unset, which
// keeps the chat judge baseline. Shared with the origin eval (same build tag).
func applyEvalDecisionModel(t *testing.T) string {
	t.Helper()
	ref := os.Getenv("JUDGE_EVAL_DECISION_MODEL")
	if ref == "" {
		return ""
	}
	provider, model, ok := strings.Cut(ref, "/")
	assert.Require(t, assert.True(t, ok, "JUDGE_EVAL_DECISION_MODEL must be provider/model"))
	alias := map[string]any{"model_id": model, "type": appconfig.ProviderTypeSystemOne}
	// A provider whose System One root differs from its chat endpoint
	// (opencode-go) needs the model's own base_url.
	if base := os.Getenv("JUDGE_EVAL_DECISION_BASE_URL"); base != "" {
		alias["base_url"] = base
	}
	assert.Require(t, assert.NoErr(t, gkconfig.Set("providers."+provider+".models.decision-eval", alias)))
	assert.Require(t, assert.NoErr(t, gkconfig.Set("models.decision", provider+"/decision-eval")))
	return ref
}

// evalRepeat reads the repeat count from the first name that is set, default 1.
func evalRepeat(t *testing.T, names ...string) int {
	t.Helper()
	for _, name := range names {
		v := os.Getenv(name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.True(t, n > 0, name+" must be positive"))
		return n
	}
	return 1
}

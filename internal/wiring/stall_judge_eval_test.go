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

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/stalljudge"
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
	repeat := 1
	if v := os.Getenv("STALL_EVAL_REPEAT"); v != "" {
		repeat, err = strconv.Atoi(v)
		assert.Require(t, assert.NoErr(t, err))
	}

	assert.Require(t, assert.NoErr(t, appconfig.Load()))
	rs, err := loadRuntimeSettings(t.TempDir(), "", "", "")
	assert.Require(t, assert.NoErr(t, err))
	off := personal.EstimateOptions{Mode: personal.EstimateOff}
	main, err := buildMainProviderWithEstimate(rs.models, off)
	assert.Require(t, assert.NoErr(t, err))
	judge := newStallJudge(rs.models, main, off)

	var out *os.File
	if p := os.Getenv("STALL_EVAL_OUT"); p != "" {
		out, err = os.Create(p)
		assert.Require(t, assert.NoErr(t, err))
		defer func() { _ = out.Close() }()
	}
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
			t.Run(c.ID+"/"+strconv.Itoa(run), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), stallEvalTimeout)
				defer cancel()
				start := time.Now()
				v, err := judge(ctx, in)
				line := map[string]any{"id": c.ID, "kind": c.Kind, "split": c.Split, "run": run, "decision": v.Decision,
					"reason": redact.Secrets(v.Reason), "tokens": v.InTokens + v.OutTokens, "ms": time.Since(start).Milliseconds()}
				if err != nil {
					line["error"] = redact.Secrets(err.Error())
				}
				if out != nil {
					b, _ := json.Marshal(line)
					_, _ = out.Write(append(b, '\n'))
				}
				t.Logf("%s [%s/%s] decision=%s err=%v reason=%s", c.ID, c.Kind, c.Split, v.Decision, err, redact.Secrets(v.Reason))
			})
		}
	}
}

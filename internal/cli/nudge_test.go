package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// fakeNudgeRunner hands out prepared findings per turn and counts the pushed
// turns; it never touches the store.
type fakeNudgeRunner struct {
	findings [][]personal.NudgeFinding
	turns    int
	events   []personal.HostEvent
	// stalls is the judge's answers in call order (nil = the judge says no);
	// stallCalls counts the judge calls that passed the quota screen and
	// stallRequests keeps the UserRequest each one got.
	stalls        []*personal.NudgeFinding
	stallCalls    int
	stallRequests []string
}

// StallFinding mirrors the real screen's quota check (no call once the promise
// bucket is full), then plays the next scripted answer.
func (f *fakeNudgeRunner) StallFinding(_ context.Context, _ string, _ personal.RunResult, in personal.StallInput) (*personal.NudgeFinding, bool) {
	if in.Pushed[personal.NudgeKindPromise] >= personal.MaxNudgePromisePushes {
		return nil, false
	}
	f.stallRequests = append(f.stallRequests, in.UserRequest)
	index := f.stallCalls
	f.stallCalls++
	if index >= len(f.stalls) || f.stalls[index] == nil {
		return nil, false
	}
	return f.stalls[index], true
}

func (f *fakeNudgeRunner) Run(_ context.Context, _ personal.RunRequest) (personal.RunResult, error) {
	f.turns++
	return personal.RunResult{State: personal.RunCompleted}, nil
}

func (f *fakeNudgeRunner) NudgeFindings(_ context.Context, _ string, _ personal.RunResult) []personal.NudgeFinding {
	index := f.turns
	if index >= len(f.findings) {
		return nil
	}
	return f.findings[index]
}

func (f *fakeNudgeRunner) RecordEvent(_ context.Context, _ string, ev personal.HostEvent) {
	f.events = append(f.events, ev)
}

func TestNudgeAfterTurnLimits(t *testing.T) {
	unverified := []personal.NudgeFinding{{Rule: personal.NudgeRuleUnverifiedWrite, Kind: personal.NudgeKindUnverifiedWrite, Evidence: "改后没跑"}}
	promise := []personal.NudgeFinding{{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "承诺继续"}}
	t.Run("promise is pushed twice, then the run ends", func(t *testing.T) {
		f := &fakeNudgeRunner{findings: [][]personal.NudgeFinding{promise, promise, promise, promise}}
		result, err := nudgeAfterTurn(context.Background(), f, "s1", personal.RunResult{State: personal.RunCompleted},
			"req", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, personal.RunCompleted, result.State)
		assert.Eq(t, maxNudgePromisePushes, f.turns)
	})
	t.Run("unverified-write is pushed once", func(t *testing.T) {
		f := &fakeNudgeRunner{findings: [][]personal.NudgeFinding{unverified, unverified, unverified}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", personal.RunResult{State: personal.RunCompleted},
			"req", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, maxNudgeUnverifiedPushes, f.turns)
	})
	t.Run("--verify skips the checked kinds and leaves promise", func(t *testing.T) {
		f := &fakeNudgeRunner{findings: [][]personal.NudgeFinding{
			{unverified[0], promise[0]},
			{promise[0]},
			{promise[0]},
		}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", personal.RunResult{State: personal.RunCompleted},
			"req", true, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		// promise keeps its own limit; the checked kinds are never pushed.
		assert.Eq(t, maxNudgePromisePushes, f.turns)
		for _, event := range f.events {
			assert.Eq(t, personal.NudgeKindPromise, event.Attrs["kind"])
		}
	})
	t.Run("no finding means no turn", func(t *testing.T) {
		f := &fakeNudgeRunner{findings: [][]personal.NudgeFinding{nil}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", personal.RunResult{State: personal.RunCompleted},
			"req", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, f.turns)
	})
	t.Run("a pushed turn that wraps up ends the loop", func(t *testing.T) {
		f := &wrappingNudgeRunner{fakeNudgeRunner: &fakeNudgeRunner{findings: [][]personal.NudgeFinding{promise, promise, promise}}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", personal.RunResult{State: personal.RunCompleted},
			"req", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, f.turns)
	})
}

// wrappingNudgeRunner reports a wrapped-up turn after the first push.
type wrappingNudgeRunner struct{ *fakeNudgeRunner }

func (w *wrappingNudgeRunner) Run(ctx context.Context, req personal.RunRequest) (personal.RunResult, error) {
	result, err := w.fakeNudgeRunner.Run(ctx, req)
	result.WrapUp = "max_steps"
	return result, err
}

// nudgeEvents returns the session's "nudge" trace events.
func nudgeEvents(t *testing.T, sessionID string) []store.Event {
	t.Helper()
	repo, err := openCoreStore()
	assert.Require(t, assert.NoErr(t, err))
	defer repo.Close()
	events, err := repo.ListEvents(context.Background(), store.EventFilter{SessionID: sessionID, Kinds: []string{store.EventNudge}})
	assert.Require(t, assert.NoErr(t, err))
	return events
}

// nudgeServer answers every turn with answer(index).
func nudgeServer(t *testing.T, answer func(index int) string) (*httptest.Server, *int) {
	t.Helper()
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, jsonBody(answer(calls)))
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

// jsonBody is a plain-text completion of content.
func jsonBody(content string) string {
	quoted, err := json.Marshal(content)
	if err != nil {
		return `{}`
	}
	return `{"choices":[{"message":{"content":` + string(quoted) +
		`},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`
}

func TestRunNudgeEndToEnd(t *testing.T) {
	t.Run("a promised continuation is pushed back once", func(t *testing.T) {
		verifyRunDir(t)
		server, calls := nudgeServer(t, func(index int) string {
			if index == 1 {
				return "文件已改好。接下来我去跑测试。"
			}
			return "测试已通过，全部完成。"
		})
		setTestProvider(t, server.URL)

		var out, diag bytes.Buffer
		err := RunPersonalCLI(context.Background(), "run", []string{
			"--prompt", "do it", "--output-format", "stream-json", "--session-id", "nudge-e2e-session",
		}, strings.NewReader(""), &out, &diag)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 2, *calls)

		var nudges []map[string]any
		for _, line := range streamLines(t, out.Bytes()) {
			if line["type"] == "nudge" {
				nudges = append(nudges, line)
			}
		}
		assert.Require(t, assert.Len(t, nudges, 1))
		assert.Eq(t, personal.NudgeRulePromiseZh, nudges[0]["rule"])
		assert.Eq(t, personal.NudgeKindPromise, nudges[0]["kind"])
		assert.Eq(t, "pushed", nudges[0]["action"])
		assert.StrContains(t, nudges[0]["evidence"].(string), "结尾说")
		assert.Eq(t, "result", lastStreamLine(t, out.Bytes())["type"])

		events := nudgeEvents(t, "nudge-e2e-session")
		assert.Require(t, assert.Len(t, events, 1))
		assert.Eq(t, personal.NudgeRulePromiseZh, events[0].Attrs["rule"])
		assert.Eq(t, personal.NudgeKindPromise, events[0].Attrs["kind"])
		assert.Eq(t, "pushed", events[0].Attrs["action"])
	})
	t.Run("promise is pushed twice at most", func(t *testing.T) {
		verifyRunDir(t)
		server, calls := nudgeServer(t, func(int) string { return "接下来我去跑测试。" })
		setTestProvider(t, server.URL)

		var out, diag bytes.Buffer
		err := RunPersonalCLI(context.Background(), "run", []string{
			"--prompt", "do it", "--output-format", "stream-json", "--session-id", "nudge-limit-session",
		}, strings.NewReader(""), &out, &diag)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, maxNudgePromisePushes+1, *calls)
		var nudges int
		for _, line := range streamLines(t, out.Bytes()) {
			if line["type"] == "nudge" {
				nudges++
			}
		}
		assert.Eq(t, maxNudgePromisePushes, nudges)
	})
	t.Run("a write without a following command is pushed once", func(t *testing.T) {
		workspace := verifyRunDir(t)
		assert.NoErr(t, gkconfig.Set("tools.allow_write", true))
		path := filepath.Join(workspace, "a.py")
		var calls int
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Content-Type", "application/json")
			if calls == 1 {
				args, err := json.Marshal(map[string]string{"path": path, "content": "alpha\n"})
				assert.NoErr(t, err)
				quoted, err := json.Marshal(string(args))
				assert.NoErr(t, err)
				_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"c1","function":{"name":"file_write","arguments":`+
					string(quoted)+`}}]},"finish_reason":"tool_calls"}],`+`"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
				return
			}
			_, _ = io.WriteString(w, jsonBody("文件已经写好。"))
		}))
		t.Cleanup(server.Close)
		setTestProvider(t, server.URL)

		var out, diag bytes.Buffer
		err := RunPersonalCLI(context.Background(), "run", []string{
			"--prompt", "write the file", "--allow-write", "--output-format", "stream-json", "--session-id", "nudge-n1-session",
		}, strings.NewReader(""), &out, &diag)
		assert.Require(t, assert.NoErr(t, err))
		// The first turn's write and answer, then the pushed turn's answer.
		assert.Eq(t, 3, calls)
		var nudges []map[string]any
		for _, line := range streamLines(t, out.Bytes()) {
			if line["type"] == "nudge" {
				nudges = append(nudges, line)
			}
		}
		assert.Require(t, assert.Len(t, nudges, 1))
		assert.Eq(t, personal.NudgeRuleUnverifiedWrite, nudges[0]["rule"])
		assert.Eq(t, personal.NudgeKindUnverifiedWrite, nudges[0]["kind"])
		assert.StrContains(t, nudges[0]["evidence"].(string), "没有运行测试/构建等检查命令")
	})
	t.Run("--verify skips unverified-write", func(t *testing.T) {
		workspace := verifyRunDir(t)
		assert.NoErr(t, gkconfig.Set("tools.allow_write", true))
		path := filepath.Join(workspace, "a.py")
		var calls int
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Content-Type", "application/json")
			if calls > 1 {
				_, _ = io.WriteString(w, jsonBody("文件已经写好。"))
				return
			}
			args, err := json.Marshal(map[string]string{"path": path, "content": "alpha\n"})
			assert.NoErr(t, err)
			quoted, err := json.Marshal(string(args))
			assert.NoErr(t, err)
			_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"c1","function":{"name":"file_write","arguments":`+
				string(quoted)+`}}]},"finish_reason":"tool_calls"}],`+`"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
		}))
		t.Cleanup(server.Close)
		setTestProvider(t, server.URL)

		var out, diag bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_ = RunPersonalCLI(ctx, "run", []string{
			"--prompt", "write the file", "--allow-write", "--output-format", "stream-json", "--session-id", "nudge-verify",
			"--verify", "exit 0", "--verify-rounds", "1",
		}, strings.NewReader(""), &out, &diag)
		for _, line := range streamLines(t, out.Bytes()) {
			assert.NotEq(t, "nudge", line["type"])
		}
	})
	t.Run("an open plan step is pushed once", func(t *testing.T) {
		verifyRunDir(t)
		var calls int
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Content-Type", "application/json")
			if calls > 1 {
				_, _ = io.WriteString(w, jsonBody("已经做完了。"))
				return
			}
			args, err := json.Marshal(map[string]any{"plan": []map[string]string{
				{"step": "run the tests", "status": "pending"},
			}})
			assert.NoErr(t, err)
			quoted, err := json.Marshal(string(args))
			assert.NoErr(t, err)
			_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"c1","function":{"name":"update_plan","arguments":`+
				string(quoted)+`}}]},"finish_reason":"tool_calls"}],`+`"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
		}))
		t.Cleanup(server.Close)
		setTestProvider(t, server.URL)

		var out, diag bytes.Buffer
		err := RunPersonalCLI(context.Background(), "run", []string{
			"--prompt", "plan it", "--output-format", "stream-json", "--session-id", "nudge-plan-session",
		}, strings.NewReader(""), &out, &diag)
		assert.Require(t, assert.NoErr(t, err))
		var nudges []map[string]any
		for _, line := range streamLines(t, out.Bytes()) {
			if line["type"] == "nudge" {
				nudges = append(nudges, line)
			}
		}
		assert.Require(t, assert.Len(t, nudges, 1))
		assert.Eq(t, personal.NudgeRulePlanOpen, nudges[0]["rule"])
		assert.Eq(t, personal.NudgeKindPlanOpen, nudges[0]["kind"])
		assert.StrContains(t, nudges[0]["evidence"].(string), "计划还有 1 项未完成：run the tests")
	})
	t.Run("agents.nudge off pushes nothing", func(t *testing.T) {
		verifyRunDir(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge", "off"))
		server, calls := nudgeServer(t, func(int) string { return "接下来我去跑测试。" })
		setTestProvider(t, server.URL)

		var out, diag bytes.Buffer
		err := RunPersonalCLI(context.Background(), "run", []string{
			"--prompt", "do it", "--output-format", "stream-json", "--session-id", "nudge-off-session",
		}, strings.NewReader(""), &out, &diag)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, *calls)
		assert.Len(t, nudgeEvents(t, "nudge-off-session"), 0)
	})
}

// TestNudgeAfterTurnPromptText pins the exact text of the pushed request (the
// shared personal.NudgePrompt must keep producing it byte for byte).
func TestNudgeAfterTurnPromptText(t *testing.T) {
	const wantNudgePromptF = "[收工检查] 上一回合看起来提前停下了，请继续完成，或说明为什么不需要继续/为什么必须停下。\n" +
		"- 承诺未兑现：结尾说接下来我去写 T5 单测；还没动手\n" +
		"- 计划未完成：计划还有 2 项未完成：写 T5 单测；跑回归\n" +
		"不要重复已经完成的工作；确实交付完毕时，直接说明原因后结束。"
	fixture := []personal.NudgeFinding{
		{Rule: "承诺未兑现", Kind: personal.NudgeKindPromise, Evidence: "结尾说接下来我去写 T5 单测；还没动手"},
		{Rule: "计划未完成", Kind: personal.NudgeKindPlanOpen, Evidence: "计划还有 2 项未完成：写 T5 单测；跑回归"},
	}
	t.Run("pushed request is verbatim", func(t *testing.T) {
		f := &promptRecordingRunner{fakeNudgeRunner: &fakeNudgeRunner{findings: [][]personal.NudgeFinding{fixture}}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", personal.RunResult{State: personal.RunCompleted},
			"req", false, nil, nil, nil, io.Discard)
		assert.NoErr(t, err)
		assert.Require(t, assert.Len(t, f.reqs, 1))
		assert.Eq(t, wantNudgePromptF, f.reqs[0].Prompt)
		assert.True(t, f.reqs[0].Injected)
	})
}

// promptRecordingRunner keeps the RunRequests the pushes sent.
type promptRecordingRunner struct {
	*fakeNudgeRunner
	reqs []personal.RunRequest
}

func (p *promptRecordingRunner) Run(ctx context.Context, req personal.RunRequest) (personal.RunResult, error) {
	p.reqs = append(p.reqs, req)
	return p.fakeNudgeRunner.Run(ctx, req)
}

// TestNudgeAfterTurnStallJudge: when the rules leave nothing to push, the stall
// judge decides; its continue is pushed within the promise bucket.
func TestNudgeAfterTurnStallJudge(t *testing.T) {
	stall := &personal.NudgeFinding{Rule: personal.NudgeRuleStallJudge, Kind: personal.NudgeKindStall, Evidence: "判定模型认为没做完：还有 T5"}
	unverified := personal.NudgeFinding{Rule: personal.NudgeRuleUnverifiedWrite, Kind: personal.NudgeKindUnverifiedWrite, Evidence: "改后没跑"}
	completed := personal.RunResult{State: personal.RunCompleted}

	t.Run("continue twice pushes twice, then the quota stops the judge", func(t *testing.T) {
		f := &fakeNudgeRunner{stalls: []*personal.NudgeFinding{stall, stall, stall}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", completed, "做 T5", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 2, f.turns)
		// the third round finds the bucket full and the judge is not called
		assert.Eq(t, 2, f.stallCalls)
		// every judge call got the original prompt
		assert.Eq(t, []string{"做 T5", "做 T5"}, f.stallRequests)
	})
	t.Run("--verify with unverified_write evidence still judges and pushes once", func(t *testing.T) {
		f := &fakeNudgeRunner{
			findings: [][]personal.NudgeFinding{{unverified}},
			stalls:   []*personal.NudgeFinding{stall, nil},
		}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", completed, "做 T5", true, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, f.turns)
		assert.Eq(t, 2, f.stallCalls)
		assert.Len(t, f.events, 1)
		assert.Eq(t, personal.NudgeKindStall, f.events[0].Attrs["kind"])
	})
	t.Run("no stall means no push and the result is returned as is", func(t *testing.T) {
		f := &fakeNudgeRunner{}
		in := personal.RunResult{State: personal.RunCompleted, Output: "已全部完成。"}
		result, err := nudgeAfterTurn(context.Background(), f, "s1", in, "做 T5", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, f.turns)
		assert.Eq(t, in, result)
		assert.Eq(t, 1, f.stallCalls)
	})
	t.Run("a rule finding that can be pushed is pushed without asking the judge", func(t *testing.T) {
		promise := personal.NudgeFinding{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "承诺"}
		f := &fakeNudgeRunner{findings: [][]personal.NudgeFinding{{promise}}}
		_, err := nudgeAfterTurn(context.Background(), f, "s1", completed, "做 T5", false, nil, nil, nil, io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, f.turns)
		// only the turn after the push reaches the judge
		assert.Eq(t, 1, f.stallCalls)
	})
	t.Run("stream-json line of a stall push has kind stall", func(t *testing.T) {
		f := &fakeNudgeRunner{stalls: []*personal.NudgeFinding{stall}}
		var buf bytes.Buffer
		_, err := nudgeAfterTurn(context.Background(), f, "s1", completed, "做 T5", false, nil, nil, json.NewEncoder(&buf), io.Discard)
		assert.Require(t, assert.NoErr(t, err))
		var line map[string]any
		assert.NoErr(t, json.Unmarshal(buf.Bytes(), &line))
		assert.Eq(t, "nudge", line["type"])
		assert.Eq(t, "stall", line["kind"])
		assert.Eq(t, "pushed", line["action"])
	})
}

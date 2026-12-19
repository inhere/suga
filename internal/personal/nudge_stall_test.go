package personal

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/pkg/agentcore"
)

// stallFixture is a runner over a real store with a fake judge and one turn
// that made the given tool calls.
type stallFixture struct {
	runner *Runner
	repo   *store.Store
	sid    string
	calls  int
	last   stalljudge.Input
	reply  func() (stalljudge.Verdict, error)
}

func newStallFixture(t *testing.T, toolStatuses ...string) *stallFixture {
	t.Helper()
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	f := &stallFixture{repo: openObserveRepo(t)}
	f.reply = func() (stalljudge.Verdict, error) {
		return stalljudge.Verdict{Decision: stalljudge.DecisionContinue, Reason: "还有 T5", InTokens: 12, OutTokens: 3}, nil
	}
	f.runner = compactRunner(t, f.repo, &scriptProv{name: "main"}, nil, func(c *Config) {
		c.StallJudge = func(_ context.Context, in stalljudge.Input) (stalljudge.Verdict, error) {
			f.calls++
			f.last = in
			return f.reply()
		}
	})
	sess, err := f.runner.NewSession(context.Background(), "", "t")
	assert.Require(t, assert.NoErr(t, err))
	f.sid = sess.ID
	for i, status := range toolStatuses {
		_, err := f.repo.AppendEvent(context.Background(), store.Event{SessionID: f.sid, TurnID: "turn1", Kind: store.EventTool,
			Name: "edit_file", Status: status, StartedAt: time.Now().UTC().Add(time.Duration(i) * time.Millisecond)})
		assert.NoErr(t, err)
	}
	return f
}

func stallResult(f *stallFixture) RunResult {
	return RunResult{SessionID: f.sid, TurnID: "turn1", State: RunCompleted, Status: agentcore.RunCompleted,
		Output: "已完成 T4。写 T5 单测。"}
}

func (f *stallFixture) judgeEvents(t *testing.T) []store.Event {
	t.Helper()
	var out []store.Event
	for _, e := range eventsOf(t, f.repo, f.sid, store.EventNudge) {
		if e.Name == "judge" {
			out = append(out, e)
		}
	}
	return out
}

func TestStallFindingScreen(t *testing.T) {
	cases := map[string]struct {
		setup func(*stallFixture, *RunResult, *map[string]int)
	}{
		"nudge off":       {func(*stallFixture, *RunResult, *map[string]int) { _ = gkconfig.Set("agents.nudge", "off") }},
		"nudge_judge off": {func(*stallFixture, *RunResult, *map[string]int) { _ = gkconfig.Set("agents.nudge_judge", "off") }},
		"nudge_judge bad": {func(*stallFixture, *RunResult, *map[string]int) { _ = gkconfig.Set("agents.nudge_judge", "maybe") }},
		"judge nil": {func(f *stallFixture, _ *RunResult, _ *map[string]int) {
			f.runner.cfg.StallJudge = nil
		}},
		"truncated":    {func(_ *stallFixture, r *RunResult, _ *map[string]int) { r.Truncated = true }},
		"empty final":  {func(_ *stallFixture, r *RunResult, _ *map[string]int) { r.EmptyFinal = true }},
		"empty output": {func(_ *stallFixture, r *RunResult, _ *map[string]int) { r.Output = "" }},
		"wrap up":      {func(_ *stallFixture, r *RunResult, _ *map[string]int) { r.WrapUp = "max_steps" }},
		"not completed": {func(_ *stallFixture, r *RunResult, _ *map[string]int) {
			r.State = RunFailed
		}},
		"question end": {func(_ *stallFixture, r *RunResult, _ *map[string]int) { r.Output = "要我继续写 T5 吗？" }},
		"quota used":   {func(_ *stallFixture, _ *RunResult, p *map[string]int) { *p = map[string]int{NudgeKindPromise: 2} }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newStallFixture(t, "ok")
			res, pushed := stallResult(f), map[string]int{}
			tc.setup(f, &res, &pushed)
			finding, ok := f.runner.StallFinding(context.Background(), f.sid, res, StallInput{UserRequest: "做 T5", Pushed: pushed})
			assert.False(t, ok)
			assert.Nil(t, finding)
			assert.Eq(t, 0, f.calls)
			assert.Len(t, f.judgeEvents(t), 0)
		})
	}
	t.Run("no successful tool call", func(t *testing.T) {
		f := newStallFixture(t, "error")
		_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.False(t, ok)
		assert.Eq(t, 0, f.calls)
	})
	t.Run("no tool call at all", func(t *testing.T) {
		f := newStallFixture(t)
		_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.False(t, ok)
		assert.Eq(t, 0, f.calls)
	})
	t.Run("passes the request, tail and tool summary", func(t *testing.T) {
		f := newStallFixture(t, "ok", "error")
		_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{UserRequest: "做 T5"})
		assert.True(t, ok)
		assert.Eq(t, 1, f.calls)
		assert.Eq(t, "做 T5", f.last.UserRequest)
		assert.Eq(t, "已完成 T4。写 T5 单测。", f.last.AnswerTail)
		assert.Eq(t, 2, f.last.ToolCount)
		assert.Eq(t, []stalljudge.ToolCall{{Name: "edit_file", OK: true}, {Name: "edit_file", OK: false}}, f.last.LastTools)
	})
}

func TestStallFindingDecisions(t *testing.T) {
	t.Run("continue gives the stall finding", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		finding, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.Require(t, assert.True(t, ok))
		assert.Eq(t, NudgeRuleStallJudge, finding.Rule)
		assert.Eq(t, NudgeKindStall, finding.Kind)
		assert.Eq(t, "判定模型认为没做完：还有 T5", finding.Evidence)
		evs := f.judgeEvents(t)
		assert.Require(t, assert.Len(t, evs, 1))
		assert.Eq(t, "continue", evs[0].Attrs["decision"])
		assert.Eq(t, "还有 T5", evs[0].Attrs["reason"])
		assert.Eq(t, float64(12), toFloat(evs[0].Attrs["in_tokens"]))
		assert.Eq(t, float64(3), toFloat(evs[0].Attrs["out_tokens"]))
		_, hasMs := evs[0].Attrs["ms"]
		assert.True(t, hasMs)
	})
	for _, d := range []string{stalljudge.DecisionDone, stalljudge.DecisionWait} {
		t.Run(d, func(t *testing.T) {
			f := newStallFixture(t, "ok")
			f.reply = func() (stalljudge.Verdict, error) { return stalljudge.Verdict{Decision: d, Reason: "x"}, nil }
			_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
			assert.False(t, ok)
			evs := f.judgeEvents(t)
			assert.Require(t, assert.Len(t, evs, 1))
			assert.Eq(t, d, evs[0].Attrs["decision"])
		})
	}
	t.Run("error", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		f.reply = func() (stalljudge.Verdict, error) {
			return stalljudge.Verdict{InTokens: 5}, stalljudge.ErrParse
		}
		_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.False(t, ok)
		evs := f.judgeEvents(t)
		assert.Require(t, assert.Len(t, evs, 1))
		assert.Eq(t, "error", evs[0].Attrs["decision"])
	})
	t.Run("timeout is an error, not canceled", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		f.reply = func() (stalljudge.Verdict, error) { return stalljudge.Verdict{}, context.DeadlineExceeded }
		_, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.False(t, ok)
		assert.Eq(t, "error", f.judgeEvents(t)[0].Attrs["decision"])
	})
	t.Run("canceled", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		ctx, cancel := context.WithCancel(context.Background())
		f.reply = func() (stalljudge.Verdict, error) {
			cancel()
			return stalljudge.Verdict{}, errors.New("interrupted")
		}
		_, ok := f.runner.StallFinding(ctx, f.sid, stallResult(f), StallInput{})
		assert.False(t, ok)
		assert.Eq(t, "canceled", f.judgeEvents(t)[0].Attrs["decision"])
	})
	t.Run("usage stays out of the run result and session", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		res := stallResult(f)
		before := res
		_, ok := f.runner.StallFinding(context.Background(), f.sid, res, StallInput{})
		assert.True(t, ok)
		assert.Eq(t, before, res)
		for _, e := range eventsOf(t, f.repo, f.sid) {
			assert.NotEq(t, store.EventModel, e.Kind)
			assert.NotEq(t, store.EventTurn, e.Kind)
		}
	})
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return -1
}

func TestStallFindingEvidenceIsSanitized(t *testing.T) {
	f := newStallFixture(t, "ok")
	reason := "第一行\n\x1b[31m红色\x1b[0m api_key=sk-test-123 " + strings.Repeat("长", 300)
	f.reply = func() (stalljudge.Verdict, error) {
		return stalljudge.Verdict{Decision: stalljudge.DecisionContinue, Reason: reason}, nil
	}
	finding, ok := f.runner.StallFinding(context.Background(), f.sid, stallResult(f), StallInput{})
	assert.Require(t, assert.True(t, ok))
	assert.False(t, strings.ContainsAny(finding.Evidence, "\n\r\x1b"))
	assert.False(t, strings.Contains(finding.Evidence, "sk-test-123"))
	assert.StrContains(t, finding.Evidence, "判定模型认为没做完：第一行 红色")
	assert.True(t, utf8.RuneCountInString(strings.TrimPrefix(finding.Evidence, "判定模型认为没做完：")) <= 120)

	ev := f.judgeEvents(t)[0]
	got, _ := ev.Attrs["reason"].(string)
	assert.False(t, strings.Contains(got, "sk-test-123"))
	assert.False(t, strings.Contains(got, "\n"))
	assert.True(t, utf8.RuneCountInString(got) <= 200)
}

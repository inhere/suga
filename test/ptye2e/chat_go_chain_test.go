//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// goStopsOf are the trace's go chain ends (kind=nudge, name=go, action=go_stopped)
// as "reason" strings in order, and their "pushes" counts.
func goStopsOf(events []map[string]any) (reasons []string, pushes []int) {
	for _, e := range nudgeEvents(events) {
		if e["name"] != "go" || str(attrs(e)["action"]) != "go_stopped" {
			continue
		}
		reasons = append(reasons, str(attrs(e)["reason"]))
		n, _ := attrs(e)["pushes"].(float64)
		pushes = append(pushes, int(n))
	}
	return reasons, pushes
}

// waitStopLine waits for the chain's stop line with the given reason text.
func waitStopLine(t *testing.T, s *ptytest.Session, name, reason string, timeout time.Duration) bool {
	t.Helper()
	ok := waitScreen(s, chatCols, regexp.MustCompile(`⏹ /go 已停止：`+reason), timeout)
	if !ok {
		t.Logf("%s: no stop line %q; rows %q", name, reason, screenRows(s, chatCols))
	}
	check(t, name, ok)
	return ok
}

// startGoChain starts a chat against a goplan fake; push turns (the requests
// starting with "[收工检查]") are slowed by pushDelay when it is set.
func startGoChain(t *testing.T, binary string, fake *fakeLLM) (s *ptytest.Session, env []string, ws string) {
	t.Helper()
	fake.Mode, fake.Delay, fake.Reply = "goplan", 200*time.Millisecond, goNudgeReply
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	ws = t.TempDir()
	s, env = startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: ws, URL: server.URL})
	mark := s.Mark()
	until(t, s, "prompt", `❯ `, mark)
	return s, env, ws
}

// exitAndStops leaves chat and returns the go chain ends of its trace.
func exitAndStops(t *testing.T, binary string, s *ptytest.Session, env []string, ws string) (reasons []string, pushes []int) {
	t.Helper()
	exit := s.Mark()
	exitChat(t, s)
	session := sessionFromText(s.Since(exit))
	if !check2(t, "session id", session != "") {
		return nil, nil
	}
	return goStopsOf(traceEvents(t, binary, ws, env, session))
}

// TestChatGoChain covers the go chain of chat's :go end to end (design
// docs/design/2026-12-01-go-chain-design.md ⑬-⑱): the chain pushes by itself
// and ends with one stop line and one go_stopped trace event. Every scenario is
// its own chat process against a goplan fake.
func TestChatGoChain(t *testing.T) {
	binary := buildSuga(t)

	t.Run("plan done", func(t *testing.T) { // ⑬
		fake := &fakeLLM{GoPlanSteps: 3}
		s, env, ws := startGoChain(t, binary, fake)
		firstTurn(t, s)
		s.SendLine(":go")
		// Each push the chain makes by itself shows a line led by its marker (the
		// :go itself used push 1 of the 10).
		untilScreen(t, s, chatCols, "the chain's own push shows its line", `↻ /go 自动推回（第 2/9 次）：`)
		waitStopLine(t, s, "the plan-done stop line", `计划已完成（自动推回 2 次）`, 40*time.Second)
		reasons, pushes := exitAndStops(t, binary, s, env, ws)
		check(t, "trace: one go_stopped, plan_done", strings.Join(reasons, ",") == "plan_done")
		// the :go turn is the first push, two more complete the plan
		check(t, "trace: three pushes", len(pushes) == 1 && pushes[0] == 3)
	})

	t.Run("no progress", func(t *testing.T) { // ⑭
		fake := &fakeLLM{GoPlanSteps: 3, GoPlanStall: true}
		s, env, ws := startGoChain(t, binary, fake)
		firstTurn(t, s)
		s.SendLine(":go")
		waitStopLine(t, s, "the no-progress stop line", `连续 2 次没有进展`, 40*time.Second)
		reasons, pushes := exitAndStops(t, binary, s, env, ws)
		check(t, "trace: one go_stopped, no_progress", strings.Join(reasons, ",") == "no_progress")
		check(t, "trace: two pushes", len(pushes) == 1 && pushes[0] == 2)
	})

	t.Run("a message queued with Tab ends the chain", func(t *testing.T) { // ⑮
		fake := &fakeLLM{GoPlanSteps: 3, PushDelay: 3 * time.Second}
		s, env, ws := startGoChain(t, binary, fake)
		firstTurn(t, s)
		mark := s.Mark()
		s.SendLine(":go")
		check(t, "the push turn arrived", waitPushRequests(fake, 1, 15*time.Second))
		s.Send("次条\t")
		until(t, s, "the message is queued", `\[排队\] 次条`, mark)
		waitStopLine(t, s, "the user stop line", `你插话、排队或改了模式`, 40*time.Second)
		var queuedRan bool
		check(t, "the queued message ran as the next turn", waitCond(func() bool {
			for _, req := range fake.Requests() {
				queuedRan = queuedRan || req.User == "次条"
			}
			return queuedRan
		}, 30*time.Second))
		pushed := fake.pushRequests()
		check(t, "no push after it", noMorePushes(fake, pushed, 2500*time.Millisecond))
		reasons, _ := exitAndStops(t, binary, s, env, ws)
		check(t, "trace: one go_stopped, user", strings.Join(reasons, ",") == "user")
	})

	t.Run("the limit", func(t *testing.T) { // ⑯
		fake := &fakeLLM{GoPlanSteps: 12}
		s, env, ws := startGoChain(t, binary, fake)
		firstTurn(t, s)
		s.SendLine(":go")
		waitStopLine(t, s, "the limit stop line", `已推满 10 次`, 90*time.Second)
		reasons, pushes := exitAndStops(t, binary, s, env, ws)
		check(t, "trace: one go_stopped, limit", strings.Join(reasons, ",") == "limit")
		check(t, "trace: ten pushes", len(pushes) == 1 && pushes[0] == 10)
	})

	t.Run("an old finished plan is not the chain's", func(t *testing.T) { // ⑰
		fake := &fakeLLM{GoPlanSteps: 3, GoPlanOnce: true}
		s, env, ws := startGoChain(t, binary, fake)
		firstTurn(t, s)
		s.SendLine(":go")
		waitStopLine(t, s, "the first chain ends with the plan", `计划已完成`, 40*time.Second)
		time.Sleep(500 * time.Millisecond)
		// a new task: the fake writes no new plan and promises to continue
		mark := s.Mark()
		s.SendLine("新任务")
		waitTurnEnd(t, s, mark)
		s.SendLine(":go")
		waitStopLine(t, s, "the second chain stops for no progress, not plan_done", `连续 2 次没有进展`, 40*time.Second)
		reasons, _ := exitAndStops(t, binary, s, env, ws)
		check(t, "trace: plan_done then no_progress", strings.Join(reasons, ",") == "plan_done,no_progress")
	})

	t.Run("a denied tool ends the chain", func(t *testing.T) { // ⑱
		fake := &fakeLLM{GoPlanSteps: 3, GoPlanDenyTool: true}
		s, env, ws := startGoChain(t, binary, fake)
		firstTurn(t, s)
		mark := s.Mark()
		s.SendLine(":go")
		until(t, s, "the push turn asks for approval", approvalQuestion, mark)
		s.SendLine("n")
		waitStopLine(t, s, "the denied stop line", `有工具调用被拒绝`, 40*time.Second)
		reasons, _ := exitAndStops(t, binary, s, env, ws)
		check(t, "trace: one go_stopped, denied", strings.Join(reasons, ",") == "denied")
	})
}

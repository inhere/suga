//go:build ptye2e

package ptye2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// The second characterization pass of the chat behaviour the session host core
// (phase 2, docs/plans/2026-12-14-session-host-core-phase2-plan.md T01) must not
// change. chat_host_char_test.go and the older chat_*_test.go files already hold
// part of the 12 baselines; this file holds the ones nothing guarded. Like those it
// only drives the `suga chat` / `suga send` binaries against the fake model and
// reads `suga inspect trace --json` afterwards. Every case is named
// TestChatHostChar2<Group>. The mapping from baseline number to case is in the plan's
// progress section.

const (
	hc2HookEnv = "PTYE2E_HC2_HOOK"
	hc2LogEnv  = "PTYE2E_HC2_LOG"
	// hc2SessionCtx is the additionalContext the SessionStart hook gives.
	hc2SessionCtx = "HC2_SESSION_CONTEXT"
	// hc2Continue is the reason the Stop hook blocks the first stop with.
	hc2Continue = "HC2_CONTINUE_PLEASE"
)

// TestHostChar2HookHelper is not a test: chat runs this test binary as the hook
// command (`-test.run=^TestHostChar2HookHelper$`). It appends "<event>
// active=<stop_hook_active>" to the log of $PTYE2E_HC2_LOG for every event and
// answers: SessionStart with hc2SessionCtx as additional context, a Stop that is
// not already a continuation (stop_hook_active false) with a block decision.
func TestHostChar2HookHelper(t *testing.T) {
	if os.Getenv(hc2HookEnv) != "1" {
		return
	}
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	var event map[string]any
	_ = json.Unmarshal([]byte(line), &event)
	name, _ := event["hook_event_name"].(string)
	active, _ := event["stop_hook_active"].(bool)
	// One write per line: the processes of two events may overlap.
	if f, err := os.OpenFile(os.Getenv(hc2LogEnv), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.WriteString(fmt.Sprintf("%s active=%t\n", name, active))
		_ = f.Close()
	}
	switch name {
	case "SessionStart":
		out, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{"additionalContext": hc2SessionCtx}})
		fmt.Println(string(out))
	case "Stop":
		if !active {
			out, _ := json.Marshal(map[string]any{"decision": "block", "reason": hc2Continue})
			fmt.Println(string(out))
		}
	}
	os.Exit(0)
}

// hc2HookExtra is the config that runs this test binary as the hook command.
func hc2HookExtra(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command, _ := json.Marshal([]string{self, "-test.run=^TestHostChar2HookHelper$"})
	return fmt.Sprintf("hooks:\n  command: %s\n  stop_wait_sec: 30\n", command)
}

// hc2LogLines is the hook log, one entry per line.
func hc2LogLines(path string) []string {
	body, _ := os.ReadFile(path)
	var lines []string
	for _, line := range strings.Split(string(body), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// hc2HookEvents are the trace's hook events of the name, in order.
func hc2HookEvents(events []map[string]any, name string) []map[string]any {
	var found []map[string]any
	for _, e := range events {
		if e["kind"] == "hook" && e["name"] == name {
			found = append(found, e)
		}
	}
	return found
}

// Baselines 4 and 6: the SessionStart hook's additionalContext rides on the first
// turn's request, a blocking Stop continues the turn and the continuation's Stop
// (the second one) carries stop_hook_active=true, and SessionEnd runs once on the
// way out, after the last Stop.
//
// The assertions fail when: SessionStart context stops reaching the request (6),
// the second Stop is sent without stop_hook_active or the block does not start a
// continuation (4), SessionEnd is skipped or runs twice (6).
func TestChatHostChar2HookFlow(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "好的"}
	server := httptest.NewServer(fake)
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	logPath := filepath.Join(t.TempDir(), "hooks.log")
	s, env := startChatOpts(t, binary, chatOpts{Home: home, Work: work, URL: server.URL, Extra: hc2HookExtra(t),
		SetEnv: []string{"SUGA_HOOKS=on", hc2HookEnv + "=1", hc2LogEnv + "=" + logPath}})

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	promptReady(t, s, m)
	s.SendLine("你好")
	stops := func() int {
		n := 0
		for _, line := range hc2LogLines(logPath) {
			if strings.HasPrefix(line, "Stop ") {
				n++
			}
		}
		return n
	}
	check(t, "the block continued the turn: two Stops ran", waitCond(func() bool { return stops() == 2 }, 20*time.Second))
	check(t, "the continuation's request carries the block reason", func() bool {
		_, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return strings.Contains(r.Messages, hc2Continue) }, 10*time.Second)
		return ok
	}())
	first := fake.Requests()[0]
	check(t, "SessionStart's additionalContext is part of the first request", strings.Contains(first.Messages, hc2SessionCtx))
	check(t, "the first request has no continuation reason yet", !strings.Contains(first.Messages, hc2Continue))

	exit := s.Mark()
	exitChat(t, s)
	sid := sessionFromText(s.Since(exit))
	if !check2(t, "session id", sid != "") {
		return
	}
	var stopLines []string
	for _, line := range hc2LogLines(logPath) {
		if strings.HasPrefix(line, "Stop ") {
			stopLines = append(stopLines, line)
		}
	}
	check(t, "Stop: first without, second with stop_hook_active", strings.Join(stopLines, ",") == "Stop active=false,Stop active=true")
	lines := hc2LogLines(logPath)
	count := func(prefix string) int {
		n := 0
		for _, line := range lines {
			if strings.HasPrefix(line, prefix) {
				n++
			}
		}
		return n
	}
	check(t, "SessionStart ran once, first", count("SessionStart") == 1 && strings.HasPrefix(lines[0], "SessionStart"))
	check(t, "SessionEnd ran once, last", count("SessionEnd") == 1 && strings.HasPrefix(lines[len(lines)-1], "SessionEnd"))

	events := traceEvents(t, binary, work, env, sid)
	traceStops := hc2HookEvents(events, "Stop")
	check(t, "trace: two Stop hook events, the first one blocked",
		len(traceStops) == 2 && attrs(traceStops[0])["decision"] == "block" && attrs(traceStops[1])["decision"] != "block")
	check(t, "trace: SessionStart and SessionEnd hook events",
		len(hc2HookEvents(events, "SessionStart")) == 1 && len(hc2HookEvents(events, "SessionEnd")) == 1)
}

// Baseline 3: a message queued with Tab during a turn starts the next turn although
// the Stop hook of the finished turn is waiting: the wait is interrupted (the hook
// gets Interrupt), and the reply the hook gives while being interrupted joins that
// next turn as context.
//
// The assertions fail when: the queued message does not start a turn (the Stop wait
// holds it back), the Interrupt event is not sent, or the late reply is dropped or
// lands in the first turn's request.
func TestChatHostChar2StopWaitTab(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 3 * time.Second, Reply: "好的"}
	server := httptest.NewServer(fake)
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	s, env := startChatOpts(t, binary, chatOpts{Home: home, Work: work, URL: server.URL, Extra: hostCharHookExtra(t),
		SetEnv: []string{"SUGA_HOOKS=on", hostCharHookEnv + "=1", hostCharDirEnv + "=" + home}})
	hookLog := func() string { b, _ := os.ReadFile(filepath.Join(home, "hook.log")); return string(b) }

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	s.SendLine("你好")
	check(t, "the model is asked", fake.WaitArrived(1, 15*time.Second))
	m = s.Mark()
	s.Send("第二句")
	s.Send("\t")
	until(t, s, "the follow-up is queued", regexp.QuoteMeta("[排队] 第二句（本轮结束后发送）"), m)
	req, ok := waitRequest(fake, 1, func(r fakeRequest) bool { return strings.Contains(r.User, "第二句") }, 30*time.Second)
	check(t, "the queued message started the next turn", ok)
	check(t, "the late hook reply is part of that request", ok && strings.Contains(req.Messages, hostCharLate))
	check(t, "the first request does not carry it", !strings.Contains(fake.Requests()[0].Messages, hostCharLate))
	check(t, "the wait was interrupted: the hook got Interrupt", strings.Contains(hookLog(), "Interrupt start"))
	untilScreen(t, s, chatCols, "chat says it delivers the late reply", `Note: delivering hook reply received while interrupting: `+hostCharLate)

	exit := s.Mark()
	exitChat(t, s)
	sid := sessionFromText(s.Since(exit))
	if !check2(t, "session id", sid != "") {
		return
	}
	events := traceEvents(t, binary, work, env, sid)
	check(t, "trace: two turns", len(steerEvents(events, "turn", "")) >= 2)
	check(t, "trace: no Interrupt hook event", findEvent(events, "hook", "Interrupt") == nil)
}

// Baseline 2: what becomes of a `suga send --steer --wait` message the running turn
// did not take. A completed turn hands it on as the next turn (the sender is
// answered, exit 0, once that turn runs); a cancelled turn puts it on the input
// line and the sender reads discarded (exit 3).
//
// The assertions fail when: a completed-untaken message is dropped or its sender
// gets another exit code, or a cancelled turn's message is run instead of being
// handed back, or its sender is not told it was discarded.
func TestChatHostChar2SteerHandBack(t *testing.T) {
	binary := buildSuga(t)
	t.Run("completed turn runs it next", func(t *testing.T) {
		ws := t.TempDir()
		fake := &fakeLLM{Mode: "text", Delay: 3 * time.Second, Reply: steerReply}
		server := httptest.NewServer(fake)
		defer server.Close()
		s, env := startSteer(t, binary, steerChatOpts(t.TempDir(), ws, server.URL, ""), chatCols, chatRows)
		m := s.Mark()
		until(t, s, "prompt", `❯ `, m)
		sid := firstSessionID(t, s)
		s.SendLine("先看看")
		check(t, "the model is asked", fake.WaitArrived(1, 15*time.Second))
		done := steerSendAsync(binary, ws, env, "--session", sid, "--steer", "--wait", steerSendText)
		res := steerSendWait(t, done)
		t.Logf("sender: exit %d, output %q", res.code, res.out)
		check(t, "the sender is answered: exit 0", res.code == 0)
		req, ok := waitRequest(fake, 1, func(r fakeRequest) bool { return normalized(r.User) == steerSendPrefix+steerSendText }, 20*time.Second)
		check(t, "the untaken message is the next turn's request", ok)
		check(t, "the first request did not carry it", !strings.Contains(fake.Requests()[0].Messages, steerSendText))
		_ = req
		until(t, s, "the second turn ends", `tokens · `, m)
		events := steerExit(t, s, binary, ws, env)
		check(t, "trace: two turns", len(steerEvents(events, "turn", "")) == 2)
		returned := steerEvents(events, "steer", "returned")
		check(t, "trace: one return, completed untaken, handed to the next turn", len(returned) == 1 &&
			str(attrs(returned[0])["reason"]) == "completed_untaken" && str(attrs(returned[0])["disposition"]) == "next_turn")
	})
	t.Run("cancelled turn puts it back on the input line", func(t *testing.T) {
		ws := t.TempDir()
		fake := &fakeLLM{Mode: "tool", ToolDoneRule: true, Delay: 200 * time.Millisecond, Reply: steerReply, Command: steerToolCommand(60)}
		server := httptest.NewServer(fake)
		defer server.Close()
		s, env := startSteer(t, binary, steerChatOpts(t.TempDir(), ws, server.URL, ""), chatCols, chatRows)
		m := s.Mark()
		until(t, s, "prompt", `❯ `, m)
		sid := firstSessionID(t, s)
		s.SendLine("跑一个长命令")
		if !check2(t, "the tool started", waitMarker(filepath.Join(ws, steerStarted), 30*time.Second)) {
			return
		}
		done := steerSendAsync(binary, ws, env, "--session", sid, "--steer", "--wait", steerSendText3)
		until(t, s, "the message waits for delivery", steerNotice(steerSendPrefix+steerSendText3, steerWaiting), m)
		s.Send("\x1b")
		time.Sleep(300 * time.Millisecond)
		res := steerSendWait(t, done)
		t.Logf("sender: exit %d, output %q", res.code, res.out)
		check(t, "the sender exits 3", res.code == 3)
		check(t, "the sender reads discarded", strings.Contains(res.out, "discarded"))
		untilWithin(t, s, "the turn ends, one message back", `已中断本轮，1 条插话已放回输入行`, m, 15*time.Second)
		check(t, "the input row holds the message again", waitInputRow(t, s, chatCols, "❯ "+steerSendPrefix+steerSendText3, 15*time.Second))
		time.Sleep(500 * time.Millisecond)
		check(t, "nothing ran it on its own", len(fake.Requests()) == 1)
		// No Ctrl-U here: clearing a put-back row is a separate Windows defect
		// (suga-9lzw), not part of this baseline; exitChat leaves with the row as is.
		events := steerExit(t, s, binary, ws, env)
		returned := steerEvents(events, "steer", "returned")
		check(t, "trace: one return to the input line", len(returned) == 1 && str(attrs(returned[0])["disposition"]) == "input_line")
	})
}

// Baseline 9: with chat.steering off, `suga send --steer` does not go into the
// running turn: the sender is told it was queued and the message is the request of
// the turn after the running one. (Ctrl-C ending a turn with steering off is held by
// TestChatToolCtrlC "steering off" and TestChatSteer "off".)
//
// The assertions fail when: the message is inserted into the running turn (a
// request of that turn carries it, the trace records a delivered steer) or is lost.
func TestChatHostChar2SteeringOffSend(t *testing.T) {
	binary := buildSuga(t)
	ws := t.TempDir()
	fake := &fakeLLM{Mode: "tool", ToolDoneRule: true, Delay: 200 * time.Millisecond, Reply: steerReply, Command: steerToolCommand(4)}
	server := httptest.NewServer(fake)
	defer server.Close()
	s, env := startSteer(t, binary, steerChatOpts(t.TempDir(), ws, server.URL, "chat:\n  steering: false\n"), chatCols, chatRows)
	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	sid := firstSessionID(t, s)
	s.SendLine("跑一个命令")
	if !check2(t, "the tool started", waitMarker(filepath.Join(ws, steerStarted), 30*time.Second)) {
		return
	}
	code, out := sugaSend(binary, ws, env, 60*time.Second, "--session", sid, "--steer", steerSendText)
	t.Logf("sender: exit %d, output %q", code, out)
	check(t, "the sender is told it was queued", code == 0 && trimSpace(out) == "未插入当前回合，已排队")
	until(t, s, "the first turn ends", `tokens · `, m)
	req, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return normalized(r.User) == steerSendPrefix+steerSendText }, 30*time.Second)
	check(t, "the message became a turn of its own", ok)
	check(t, "its request came after the running turn's two requests", func() bool {
		for i, r := range fake.Requests() {
			if normalized(r.User) == steerSendPrefix+steerSendText {
				return i >= 2
			}
		}
		return false
	}())
	for i, r := range fake.Requests() {
		if i < 2 {
			check(t, fmt.Sprintf("request %d of the running turn does not carry it", i+1), !strings.Contains(r.Messages, steerSendText))
		}
	}
	_ = req
	statusRows := func() int {
		n := 0
		for _, row := range screenRows(s, chatCols) {
			if strings.Contains(row, "tokens · ctx") {
				n++
			}
		}
		return n
	}
	check(t, "the queued turn ends with its own status line", waitCond(func() bool { return statusRows() == 2 }, 30*time.Second))
	promptReady(t, s, m)
	events := steerExit(t, s, binary, ws, env)
	check(t, "trace: two turns", len(steerEvents(events, "turn", "")) == 2)
	check(t, "trace: nothing was steered into a turn", len(steerEvents(events, "steer", "delivered")) == 0)
}

// Baseline 1: a push turn (`:go`) does not take the session messages held for the
// person's next input. The held message waits through the push turn and rides on
// the next turn the person types.
//
// The assertions fail when: the push turn's request carries the held message (the
// push turn swallows it), or the next typed turn does not carry it (it was lost).
func TestChatHostChar2PushKeepsHeld(t *testing.T) {
	binary := buildSuga(t)
	const heldText = "后面这条被持有的消息"
	handler := newSwitchHandler(&fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "好的"})
	server := httptest.NewServer(handler)
	defer server.Close()
	work := t.TempDir()
	s, env := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: work, URL: server.URL, Extra: "retry:\n  max_attempts: 1\n"})

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	promptReady(t, s, m)
	m = s.Mark()
	s.SendLine(":session")
	until(t, s, "session line", `· 会话 \S+`, m)
	found := deliverySessionLine.FindStringSubmatch(s.Since(m))
	if !check2(t, "session name", found != nil && found[2] != "") {
		return
	}
	sid, name := found[1], found[2]
	promptReady(t, s, m)
	// A finished turn first: `:go` has something to continue after it.
	m = s.Mark()
	s.SendLine("先做一轮")
	waitTurnEnd(t, s, m)
	promptReady(t, s, m)

	// A failing turn, with the message queued behind it: the failure barrier holds
	// it for the person's next input (the sender reads held).
	handler.Swap(&fakeLLM{Mode: "text", Delay: 3 * time.Second, Reply: "不会返回", FailFrom: 1})
	m = s.Mark()
	s.SendLine("这一轮会失败")
	time.Sleep(time.Second)
	var wg sync.WaitGroup
	var code int
	var out string
	wg.Add(1)
	go func() {
		defer wg.Done()
		code, out = sugaSend(binary, work, env, deliverySendLimit, "--session", name, "--wait-processed", "--id", "held-1", heldText)
	}()
	wg.Wait()
	check(t, "the held sender exits 0", code == 0)
	check(t, "the held sender reads held", strings.Contains(out, deliveryHeld))
	promptReady(t, s, m)

	good := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "好的"}
	handler.Swap(good)
	m = s.Mark()
	s.SendLine(":go")
	waitTurnEnd(t, s, m)
	promptReady(t, s, m)
	reqs := good.Requests()
	check(t, "the push turn asked the model", len(reqs) == 1 && strings.HasPrefix(reqs[0].User, "[继续]"))
	check(t, "the push turn did not take the held message", len(reqs) == 1 && !strings.Contains(reqs[0].Messages, heldText))

	m = s.Mark()
	s.SendLine("下一句")
	waitTurnEnd(t, s, m)
	reqs = good.Requests()
	check(t, "the next typed turn carries the held message", len(reqs) == 2 && strings.Contains(reqs[1].Messages, heldText))
	check(t, "and the typed line is still the request", len(reqs) == 2 && reqs[1].User == "下一句")

	exitChat(t, s)
	events := traceEvents(t, binary, work, env, sid)
	t.Logf("trace kinds: %v", traceKinds(events))
}

func traceKinds(events []map[string]any) []string {
	var kinds []string
	for _, e := range events {
		kinds = append(kinds, fmt.Sprintf("%v/%v", e["kind"], e["name"]))
	}
	return kinds
}

// Baseline 11: chat on a pipe (stdin is not a terminal) has nobody to ask, so a write
// the model asks for is denied: the file is not written, the person is told why, and
// the trace records the call without a run.
//
// The assertions fail when: the write runs without an answer, chat blocks on a
// question nobody can answer, or the denial is not the answer the model gets.
func TestChatHostChar2PipedWriteDenied(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "edit", Delay: 100 * time.Millisecond}
	server := httptest.NewServer(fake)
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	o := chatOpts{Home: home, Work: work, URL: server.URL}
	writeChatHome(t, o)
	env := chatEnv(t, o)
	cmd := exec.Command(binary, "chat")
	cmd.Dir, cmd.Env = work, env
	cmd.Stdin = strings.NewReader("新建\n:quit\n")
	outBytes, err := cmd.CombinedOutput()
	output := string(outBytes)
	if err != nil {
		t.Fatalf("piped chat: %v; output:\n%s", err, output)
	}
	check(t, "the person is told why: stdin is not a terminal", strings.Contains(output, "标准输入不是终端"))
	check(t, "the file was not written", !fileExists(filepath.Join(work, "new.txt")))
	sid := sessionFromText(output)
	if sid == "" {
		if m := chatSessionID.FindStringSubmatch(output); m != nil {
			sid = m[1]
		}
	}
	if !check2(t, "session id in the output", sid != "") {
		t.Logf("output:\n%s", output)
		return
	}
	events := traceEvents(t, binary, work, env, sid)
	t.Logf("trace kinds: %v", traceKinds(events))
	denial := findEvent(events, "denial", "file_write")
	check(t, "trace: the file_write call is recorded as a denial", denial != nil)
	t.Logf("denial event: %v", denial)
	check(t, "the model got the denial as the tool result", func() bool {
		reqs := fake.Requests()
		return len(reqs) >= 2 && strings.Contains(reqs[len(reqs)-1].ToolText, "拒绝")
	}())
}

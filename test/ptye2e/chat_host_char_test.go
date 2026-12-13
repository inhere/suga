//go:build ptye2e

package ptye2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// Characterization of the chat behaviour the host core extraction (plan
// docs/plans/2026-12-12-session-host-core-plan.md, T11) must not change. The
// cases only use what the baseline already has: the `suga chat` binary, `suga
// send/ps/run/data gc` and the session meta they show. They run on the code
// before the extraction and again after each wave B step. Every group is its own
// test, named TestChatHostChar<Group>.
//
// Screen rows (vtscreen_test.go) carry the ordering and content assertions: a
// repaint of the input or status row may split a byte-stream line that the
// terminal still shows whole.

const (
	hostCharHookEnv = "PTYE2E_HOSTCHAR_HOOK"
	hostCharDirEnv  = "PTYE2E_HOSTCHAR_DIR"
	// hostCharSessionEnd is what the hook writes straight to the terminal when it
	// gets SessionEnd: its row shows where in the exit output that hook ran.
	hostCharSessionEnd = "HOSTCHAR_SESSION_END_HOOK"
	// hostCharLate is the block reply a Stop hook gives after the Interrupt event.
	hostCharLate = "HOSTCHAR_LATE_HOOK_REPLY"
)

// TestHostCharHookHelper is not a test: chat runs this test binary as the hook
// command (`-test.run=^TestHostCharHookHelper$`). It appends "<event> start" to
// $DIR/hook.log and then, per event:
//
//	Stop         waits for $DIR/interrupted (30s at most) and, once it shows up,
//	             answers with a block decision carrying hostCharLate: a reply that
//	             arrives while chat is interrupting the wait
//	Interrupt    creates $DIR/interrupted and stays 700ms (chat gives it 1s), long
//	             enough for the Stop process to see the file and answer
//	SessionEnd   writes hostCharSessionEnd to the terminal
func TestHostCharHookHelper(t *testing.T) {
	if os.Getenv(hostCharHookEnv) != "1" {
		return
	}
	dir := os.Getenv(hostCharDirEnv)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	var event map[string]any
	_ = json.Unmarshal([]byte(line), &event)
	name, _ := event["hook_event_name"].(string)
	if f, err := os.OpenFile(filepath.Join(dir, "hook.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.WriteString(name + " start\n")
		_ = f.Close()
	}
	flag := filepath.Join(dir, "interrupted")
	switch name {
	case "Stop":
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stat(flag); err == nil {
				// Block once: the Stop of the turn that carries the reply must not
				// ask again.
				if _, err := os.Stat(flag + ".blocked"); err == nil {
					break
				}
				_ = os.WriteFile(flag+".blocked", nil, 0o600)
				out, _ := json.Marshal(map[string]any{"decision": "block", "reason": hostCharLate})
				fmt.Println(string(out))
				break
			}
		}
	case "Interrupt":
		_ = os.WriteFile(flag, nil, 0o600)
		time.Sleep(700 * time.Millisecond)
	case "SessionEnd":
		steerHookWriteTTY(hostCharSessionEnd + "\n")
	}
	os.Exit(0)
}

// hostCharHookExtra is the config that runs this test binary as the hook command.
func hostCharHookExtra(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command, _ := json.Marshal([]string{self, "-test.run=^TestHostCharHookHelper$"})
	return fmt.Sprintf("hooks:\n  command: %s\n  stop_wait_sec: 30\n", command)
}

// rowIndex is the index of the first row at or after from that contains text (-1:
// none). Rows are the screen's, trailing spaces already dropped.
func rowIndex(rows []string, from int, text string) int {
	for i := from; i < len(rows); i++ {
		if strings.Contains(rows[i], text) {
			return i
		}
	}
	return -1
}

// rowsOrdered reports whether the first row of every marker exists and the rows
// ascend in the order given, logging the rows when not.
func rowsOrdered(t *testing.T, rows []string, markers ...string) bool {
	t.Helper()
	last, ok := -1, true
	var seen []int
	for _, marker := range markers {
		at := rowIndex(rows, 0, marker)
		seen = append(seen, at)
		if at < 0 || at <= last {
			ok = false
		}
		last = at
	}
	if !ok {
		t.Logf("markers %q found at rows %v; screen:\n%s", markers, seen, strings.Join(rows, "\n"))
	}
	return ok
}

// hostCharScreenRows is the screen after the process ended: the whole raw output
// through a screen tall enough to keep the exit output, which scrolls the earlier
// rows off a 40-row one.
func hostCharScreenRows(s *ptytest.Session, cols, rows int) []string {
	screen := newVTScreen(cols, rows)
	screen.feed(s.RawText())
	return screen.lines()
}

// firstSessionID is the id the banner of a chat names.
func firstSessionID(t *testing.T, s *ptytest.Session) string {
	t.Helper()
	m := chatSessionID.FindStringSubmatch(s.Text())
	if m == nil {
		t.Fatalf("no session id line; terminal tail:\n%s", tail(s.Text()))
	}
	return m[1]
}

// 1. A background task that ends while chat is idle at the prompt wakes it: the
// notice becomes a turn of its own, nobody typing anything.
func TestChatHostCharTaskWake(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "tool", Background: true, Delay: 200 * time.Millisecond, Command: "sleep 2; echo TASK_DONE"}
	server := httptest.NewServer(fake)
	defer server.Close()
	s, _ := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: t.TempDir(), URL: server.URL, ToolsExtra: "  approval: auto\n"})

	m := s.Mark()
	until(t, s, "❯ prompt", `❯ `, m)
	s.SendLine("后台跑一下")
	check(t, "the turn ends while the task still runs", s.Expect(`tokens · `, m, 15*time.Second))
	promptReady(t, s, m)
	statusRows := func() int {
		n := 0
		for _, row := range screenRows(s, chatCols) {
			if strings.Contains(row, "tokens · ctx") {
				n++
			}
		}
		return n
	}
	check(t, "one turn so far", statusRows() == 1)

	// From here on nothing is typed: the end of the task is what starts the turn.
	untilScreen(t, s, chatCols, "the idle chat shows the task notice", `\[background task notice\]`)
	untilScreen(t, s, chatCols, "the notice names the exit", `t1 exited \(exit 0\)`)
	check(t, "the notice turn ends with its own status line", waitCond(func() bool { return statusRows() == 2 }, 15*time.Second))
	req, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return strings.Contains(r.User, "[background task notice]") }, 10*time.Second)
	check(t, "the notice is the user message of a new request", ok && strings.Contains(req.User, "t1 exited (exit 0)"))
	rows := screenRows(s, chatCols)
	check(t, "the notice sits between the first and the second status line", notice2(rows))
	exitChat(t, s)
}

// notice2 is the fallback ordering check of TestChatHostCharTaskWake: the
// notice row sits between the two status rows, however the first one is found.
func notice2(rows []string) bool {
	first := rowIndex(rows, 0, "tokens · ctx")
	notice := rowIndex(rows, 0, "[background task notice]")
	second := rowIndex(rows, notice+1, "tokens · ctx")
	return first >= 0 && notice > first && second > notice
}

// 2. Resuming a session another live chat holds: the second process is refused
// with the live process named, `--takeover` makes the first one leave with a line.
// The refused process prints, in this order, the `session id:` line, the context
// notice, and only then the claim's refusal (the claim check comes after the
// session is opened and its start-up output is written).
func TestChatHostCharResumeClaim(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeLLM{Mode: "text", Reply: "收到啦", Delay: 4 * time.Second})
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	// A rules file past the 128KB cap: the context notice chat prints once per
	// session start, between the `session id:` line and what follows.
	writeFile(t, filepath.Join(work, "AGENTS.md"), strings.Repeat("规则行：保持简洁。\n", 12000))
	var env []string
	start := func(args ...string) *ptytest.Session {
		s, e := startChatOpts(t, binary, chatOpts{Home: home, Work: work, URL: server.URL, Args: args})
		env = e
		return s
	}
	const notice = "项目规则已截断"

	first := start()
	m := first.Mark()
	until(t, first, "first: prompt", `❯`, m)
	sid := firstSessionID(t, first)
	firstPID := chatPID(t, binary, work, env, sid)
	check(t, "first: the notice follows the session id line",
		rowsOrdered(t, screenRows(first, chatCols), "session id: "+sid, notice))

	// Plain resume: refused, nothing registered twice.
	second := start("--resume", sid)
	check(t, "second: refused", second.Expect(`已在另一个运行中的进程里打开`, 0, 20*time.Second))
	code, _ := second.WaitExit(10 * time.Second)
	check(t, "second: exits non-zero", code != 0)
	text := second.Text()
	check(t, "second: names the session and the live process", strings.Contains(text, "会话 "+sid+" 已在另一个运行中的进程里打开：") &&
		strings.Contains(unspaced(text), unspaced(fmt.Sprintf("pid=%d", firstPID))))
	check(t, "second: hints --takeover", strings.Contains(unspaced(text), unspaced("也可加 --takeover 请它退出后接管")))
	check(t, "second: session id line, then the context notice, then the refusal",
		rowsOrdered(t, hostCharScreenRows(second, chatCols, 200), "session id: "+sid, notice, "已在另一个运行中的进程里打开"))
	check(t, "first: still the only record", liveCount(t, binary, work, env, sid) == 1 && chatPID(t, binary, work, env, sid) == firstPID)

	// --takeover: the first chat prints that it was taken over and leaves.
	third := start("--resume", sid, "--takeover")
	taken := regexp.MustCompile(`会话已被 pid (\d+) 接管，本窗口退出。`)
	check(t, "first: told it was taken over", first.Expect(taken.String(), m, 20*time.Second))
	code, _ = first.WaitExit(10 * time.Second)
	check(t, "first: leaves", code == 0)
	until(t, third, "third: prompt", `❯`, 0)
	by := taken.FindStringSubmatch(first.Text())
	thirdPID := chatPID(t, binary, work, env, sid)
	check(t, "third: the only record, with the pid the old chat named",
		by != nil && by[1] == strconv.Itoa(thirdPID) && thirdPID != firstPID && liveCount(t, binary, work, env, sid) == 1)
	check(t, "third: session id line, then the context notice",
		rowsOrdered(t, hostCharScreenRows(third, chatCols, 200), "session id: "+sid, notice))
	third.SendLine(":exit")
	_, _ = third.WaitExit(30 * time.Second)
}

// 3. The exit sequence's output order (chat.go defers, LIFO): the exit warnings
// in their own order, then the SessionEnd hook, then the usage summary. One exit
// that produces three kinds of warning: a queued delivery that never ran, a
// follow-up queued with Tab and a message inserted into the turn.
func TestChatHostCharExitOrder(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 20 * time.Second, Reply: "不会返回"}
	server := httptest.NewServer(fake)
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	s, env := startChatOpts(t, binary, chatOpts{Home: home, Work: work, URL: server.URL, Extra: hostCharHookExtra(t),
		SetEnv: []string{"SUGA_HOOKS=on", hostCharHookEnv + "=1", hostCharDirEnv + "=" + home}})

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
	pid := chatPID(t, binary, work, env, sid)

	promptReady(t, s, m)
	m = s.Mark()
	s.SendLine("慢一点")
	check(t, "the model is asked", fake.WaitArrived(1, 15*time.Second))
	s.SendLine("插一句")
	until(t, s, "the inserted message waits", steerNotice("插一句", steerWaiting), m)
	s.Send("后续\t")
	until(t, s, "the follow-up is queued", regexp.QuoteMeta("[排队] 后续（本轮结束后发送）"), m)
	pending := make(chan [2]string, 1)
	go func() {
		c, o := sugaSend(binary, work, env, 60*time.Second, "--session", name, "--wait-processed", "--id", "exit-1", "排队投递")
		pending <- [2]string{strconv.Itoa(c), o}
	}()
	time.Sleep(time.Second)

	terminateChat(t, pid)
	result := <-pending
	check(t, "the queued delivery's sender exits 3", result[0] == "3")
	check(t, "the sender reads discarded", strings.Contains(result[1], deliveryDiscarded))
	_, _ = s.WaitExit(30 * time.Second)

	rows := hostCharScreenRows(s, chatCols, 300)
	check(t, "warnings, then SessionEnd, then the usage summary, in the defer order",
		rowsOrdered(t, rows,
			"Warning: 1 queued message(s) were discarded on exit and not run.",
			"Warning: 1 queued follow-up message(s) were not run on exit.",
			"Warning: 1 inserted message(s) were not run on exit.",
			hostCharSessionEnd,
			"续接：suga chat --resume "+sid))
	log, _ := os.ReadFile(filepath.Join(home, "hook.log"))
	check(t, "the SessionEnd hook ran once", strings.Count(string(log), "SessionEnd start") == 1)
}

// 4. A session `suga run` created counts as interactive once a chat resumed it:
// the retention report (`suga data gc --retention`, a dry run) lists it under
// the non-interactive class before and under neither class after.
func TestChatHostCharResumeMarksInteractive(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeLLM{Mode: "text", Reply: "跑完了"})
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	// Non-interactive sessions expire after a second, interactive ones far later:
	// a session of the first class is listed by the dry run as soon as it is idle
	// for two seconds, one of the second never is.
	opts := chatOpts{Home: home, Work: work, URL: server.URL, Extra: "gc:\n  retention:\n    interactive: 9999h\n    noninteractive: 1s\n"}
	writeChatHome(t, opts)
	env := chatEnv(t, opts)
	nonInteractive := func() int {
		out, errOut, code := sugaRun(t, binary, work, env, "data", "gc", "--retention")
		if code != 0 {
			t.Fatalf("data gc --retention exit %d: %s %s", code, out, errOut)
		}
		m := regexp.MustCompile(`非交互会话（保留 [^）]*）：(\d+) 个会话`).FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("no non-interactive class line in %q", out)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}

	if _, stderr, code := sugaRun(t, binary, work, env, "run", "--prompt", "跑一下"); code != 0 {
		t.Fatalf("suga run exit %d: %s", code, stderr)
	}
	listing, _, _ := sugaRun(t, binary, work, env, "session", "list", "--json", "-n", "1", "--origin", "all")
	idMatch := sessionJSONID.FindStringSubmatch(listing)
	if !check2(t, "run: session listed", idMatch != nil) {
		return
	}
	sid := idMatch[1]
	time.Sleep(2 * time.Second)
	check(t, "before the resume: the run session is a non-interactive one", nonInteractive() == 1)

	opts.Args = []string{"--resume", sid}
	s, _ := startChatIn(t, binary, work, 100, 40, []string{"chat", "--resume", sid}, env)
	m := s.Mark()
	until(t, s, "resumed chat: prompt", `❯`, m)
	exitChat(t, s)
	time.Sleep(2 * time.Second)
	check(t, "after the resume: no longer in the non-interactive class", nonInteractive() == 0)
}

// 5. A Stop hook that waits is interrupted by any key: the reply it gives while
// being interrupted (lostReply) is not dropped, it joins the next turn as context.
func TestChatHostCharStopLostReply(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "好的"}
	server := httptest.NewServer(fake)
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	s, _ := startChatOpts(t, binary, chatOpts{Home: home, Work: work, URL: server.URL, Extra: hostCharHookExtra(t),
		SetEnv: []string{"SUGA_HOOKS=on", hostCharHookEnv + "=1", hostCharDirEnv + "=" + home}})
	hookLog := func() string { b, _ := os.ReadFile(filepath.Join(home, "hook.log")); return string(b) }

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	s.SendLine("你好")
	until(t, s, "the first turn ends", `tokens · `, m)
	check(t, "the Stop hook is waiting", waitCond(func() bool { return strings.Contains(hookLog(), "Stop start") }, 15*time.Second))

	// Typing during the wait is the interruption; the hook answers while it is
	// being interrupted and chat keeps that answer for the next turn.
	m = s.Mark()
	s.SendLine("第二句")
	until(t, s, "the next turn runs", `tokens · `, m)
	check(t, "chat says it delivers the late reply", waitScreen(s, chatCols,
		regexp.MustCompile(`Note: delivering hook reply received while interrupting: `+hostCharLate), 15*time.Second))
	req, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return r.User == "第二句" || strings.Contains(r.User, "第二句") }, 10*time.Second)
	check(t, "the late reply is part of the next turn's request", ok && strings.Contains(req.Messages, hostCharLate))
	first := fake.Requests()[0]
	check(t, "the first turn's request does not carry it", !strings.Contains(first.Messages, hostCharLate))
	check(t, "the Interrupt event reached the hook", strings.Contains(hookLog(), "Interrupt start"))
	rows := screenRows(s, chatCols)
	note := rowIndex(rows, 0, "Note: delivering hook reply received while interrupting")
	check(t, "the note comes before the second turn's status line", note >= 0 && rowIndex(rows, note+1, "tokens · ctx") > note)
	exitChat(t, s)
}

// 6. A line typed into a running turn that the turn does not take stays the
// person's: it goes back to the input line instead of being lost. Two ways it
// happens: a message the turn had accepted but the person ended the turn (Esc),
// and a command typed during the turn, which is not a message at all.
func TestChatHostCharSteerPutBack(t *testing.T) {
	binary := buildSuga(t)
	t.Run("Esc takes the inserted message back", func(t *testing.T) {
		ws := t.TempDir()
		fake := &fakeLLM{Mode: "tool", ToolDoneRule: true, Delay: 200 * time.Millisecond, Reply: steerReply, Command: steerToolCommand(60)}
		server := httptest.NewServer(fake)
		defer server.Close()
		s, _ := startSteer(t, binary, steerChatOpts(t.TempDir(), ws, server.URL, ""), chatCols, chatRows)
		m := s.Mark()
		until(t, s, "prompt", `❯ `, m)
		s.SendLine("跑一个长命令")
		if !check2(t, "the tool started", waitMarker(filepath.Join(ws, steerStarted), 30*time.Second)) {
			return
		}
		s.SendLine("别改了")
		until(t, s, "the message waits for delivery", steerNotice("别改了", steerWaiting), m)
		s.Send("\x1b")
		time.Sleep(300 * time.Millisecond)
		untilWithin(t, s, "the turn ends, one message back", `已中断本轮，1 条插话已放回输入行`, m, 15*time.Second)
		check(t, "the input row holds the message again", waitInputRow(t, s, chatCols, "❯ 别改了", 15*time.Second))
		time.Sleep(500 * time.Millisecond)
		check(t, "nothing ran it on its own", len(fake.Requests()) == 1)
		s.Send("\x15") // clear the line: Ctrl-C would be the first of the two that leave
		check(t, "Ctrl-U empties the row", waitInputRow(t, s, chatCols, "❯", 15*time.Second))
		exitChat(t, s)
	})
	t.Run("a command typed during the turn comes back at the prompt", func(t *testing.T) {
		ws := t.TempDir()
		fake := &fakeLLM{Mode: "tool", ToolDoneRule: true, Delay: 200 * time.Millisecond, Reply: steerReply, Command: steerToolCommand(4)}
		server := httptest.NewServer(fake)
		defer server.Close()
		s, _ := startSteer(t, binary, steerChatOpts(t.TempDir(), ws, server.URL, ""), chatCols, chatRows)
		m := s.Mark()
		until(t, s, "prompt", `❯ `, m)
		s.SendLine("跑个命令")
		if !check2(t, "the tool started", waitMarker(filepath.Join(ws, steerStarted), 30*time.Second)) {
			return
		}
		s.SendLine(":checkpoints")
		untilScreen(t, s, chatCols, "chat says the command waits for the turn", `回合进行中，等它结束再执行`)
		until(t, s, "the turn ends", `tokens · `, m)
		check(t, "the input row holds the command again", waitInputRow(t, s, chatCols, "❯ :checkpoints", 15*time.Second))
		check(t, "the command was not sent to the model", len(fake.Requests()) == 2 && !strings.Contains(fake.Requests()[1].Messages, ":checkpoints"))
		// No Ctrl-U here: on Windows a line put back at the end of a turn is not
		// cleared by Ctrl-U (pre-existing, suga-9lzw); exitChat's first
		// Ctrl-C clears the row and the next ones leave.
		exitChat(t, s)
	})
}

// 7. A second Ctrl-C during a turn leaves chat: it prints no go chain stop line
// (the chain that the turn belonged to ends silently), a queued `suga send
// --wait-processed` delivery is settled by the cancelled turn's failure barrier
// (held, exit 0: the plan expected discarded, the baseline does not do that here)
// and counts in the exit warnings with the message inserted into the turn.
func TestChatHostCharSecondCtrlC(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{GoPlanSteps: 3, PushDelay: 30 * time.Second}
	s, env, ws := startGoChain(t, binary, fake)
	firstTurn(t, s)
	m := s.Mark()
	s.SendLine(":session")
	until(t, s, "session line", `· 会话 \S+`, m)
	found := deliverySessionLine.FindStringSubmatch(s.Since(m))
	if !check2(t, "session name", found != nil && found[2] != "") {
		return
	}
	sid, name := found[1], found[2]
	promptReady(t, s, m)

	s.SendLine(":go")
	check(t, "the chain's push turn is running", waitPushRequests(fake, 1, 15*time.Second))
	m = s.Mark()
	s.SendLine("插一句")
	until(t, s, "the inserted message waits", steerNotice("插一句", steerWaiting), m)
	var wg sync.WaitGroup
	var code int
	var out string
	wg.Add(1)
	go func() {
		defer wg.Done()
		code, out = sugaSend(binary, ws, env, 60*time.Second, "--session", name, "--wait-processed", "--id", "ctrlc-1", "排队投递")
	}()
	time.Sleep(time.Second)
	check(t, "no stop line while the chain runs", !strings.Contains(screenText(s, chatCols), unspaced("⏹ /go 已停止")))

	// Two presses back to back: the first ends the turn, the second (inside the
	// confirmation window, before the turn's own end is through) leaves chat.
	s.Send("\x03\x03")
	exit := s.Mark()
	expectWithin(t, s, `续接：suga chat --resume`, exit, 30*time.Second)
	waitExit(t, s)
	wg.Wait()

	// Ending the turn is a failure barrier: the delivery still queued behind it is
	// held for the next input, not discarded (a SIGTERM exit discards it; see
	// TestChatHostCharExitOrder), so its sender exits 0 reading held.
	check(t, "the queued sender exits 0", code == 0)
	check(t, "the sender reads held", strings.Contains(out, deliveryHeld))
	rows := hostCharScreenRows(s, chatCols, 300)
	check(t, "no go chain stop line", rowIndex(rows, 0, "已停止") < 0 && rowIndex(rows, 0, "⏹") < 0)
	check(t, "the held delivery counts in the exit warnings",
		rowIndex(rows, 0, "Warning: 1 session message(s) were still waiting for your next input on exit.") >= 0)
	check(t, "the inserted message counts in the exit warnings",
		rowIndex(rows, 0, "Warning: 1 inserted message(s) were not run on exit.") >= 0)
	check(t, "warnings come before the resume line", rowsOrdered(t, rows,
		"Warning: 1 session message(s) were still waiting for your next input on exit.",
		"Warning: 1 inserted message(s) were not run on exit.",
		"续接：suga chat --resume "+sid))
	// The chain still ends in the trace, quietly: one go_stopped, whatever its reason.
	reasons, _ := goStopsOf(traceEvents(t, binary, ws, env, sid))
	check(t, "trace: the chain ended once", len(reasons) == 1)
}

// 8. With the session lock held by the chat for its whole life, :undo and
// :compact finish at once instead of waiting out the 30s lock bound (a self-lock).
func TestChatHostCharLockedCommands(t *testing.T) {
	binary := buildSuga(t)
	// The edit turn runs on the edit-mode fake; compaction needs a model that
	// answers the summary request with text, so the fake is swapped for it after.
	handler := newSwitchHandler(&fakeLLM{Mode: "edit", Delay: 150 * time.Millisecond})
	server := httptest.NewServer(handler)
	defer server.Close()
	ws := t.TempDir()
	target := filepath.Join(ws, "target.txt")
	writeFile(t, target, "SMOKE_TARGET old\n")
	s, _ := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: ws, URL: server.URL})

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	s.SendLine("编辑")
	check(t, "the edit turn", approveTurn(t, s, m, "edit"))
	promptReady(t, s, m)
	check(t, "the edit is on disk", readFile(target) == "SMOKE_TARGET new\n")

	m = s.Mark()
	start := time.Now()
	s.SendLine(":undo")
	until(t, s, "undo asks to confirm", undoConfirm, m)
	s.SendLine("y")
	check(t, "undo restores the file", s.Expect(`已回滚 1 个文件`, m, 30*time.Second))
	check(t, ":undo finished within 30s", time.Since(start) < 30*time.Second)
	check(t, "the file is back", readFile(target) == "SMOKE_TARGET old\n")
	promptReady(t, s, m)

	handler.Swap(&fakeLLM{Mode: "text", Delay: 150 * time.Millisecond, Reply: "摘要：已改文件"})
	m = s.Mark()
	start = time.Now()
	s.SendLine(":compact")
	check(t, "compact reports", s.Expect(`Compacted context`, m, 30*time.Second))
	check(t, ":compact finished within 30s", time.Since(start) < 30*time.Second)
	promptReady(t, s, m)
	exitChat(t, s)
}

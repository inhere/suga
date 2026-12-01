//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// nudgeReply is the answer of the nudge fake: a change was made, then the answer
// promises to continue without running any command, so both "stopped too early"
// rules hit (unverified-write and promise-zh).
const nudgeReply = "文件已写入。接下来我去跑测试。"

// TestChatNudge ports scripts/ptysmoke/chat_nudge.py: the "stopped too early" hint
// of chat (personal.CheckNudge).
//
// The fake (fakellm --mode nudge) writes a file and answers with a sentence that
// promises to continue, without running a command: the turn hits unverified-write
// (a change without a following shell_exec) and promise-zh. chat only shows one
// gray hint line under the answer, starts no turn of its own (the fake sees
// exactly the two requests of that turn), and the trace carries two nudge events
// with action=hinted.
//
// The second part runs against a workspace .suga/nudge-rules.yaml that turns the
// promise-* rules off: the same answer then only hits unverified-write, so the
// hint and the trace no longer carry the promised continuation.
//
// Python check -> Go assertion:
//
//	prompt                                             until(❯ )
//	turn completes                                     until(tokens ·)
//	hint line is shown / names the unchecked change     Contains(⚠ 最后修改 a.py 之后没有运行测试/构建等检查命令)
//	hint quotes the promised continuation              Contains(结尾说接下来我去跑测试)
//	one turn only: the write and the answer            WaitArrived(2) then len(Requests()) == 2
//	no turn started on its own                         noTurnAfter(f, 2, 1.5s)
//	exit: resume command / session id                  exitChat + sessionFromText != ""
//	trace records both rules / kinds / hinted          attrs.rule set, kind in promise|unverified_write, action=hinted
//	rules file: (the second chat's checks)             until(❯ ), tokens ·, ⚠ 最后修改 b.py …, promise off, resume line
//	trace: workspace rules file applied                attrs.rule set == [unverified-write]
func TestChatNudge(t *testing.T) {
	binary := buildSuga(t)
	ws := t.TempDir()

	fake := &fakeLLM{Mode: "nudge", Delay: 200 * time.Millisecond, WritePath: "a.py", WriteBody: "alpha", Reply: nudgeReply}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	s, env := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: ws, URL: server.URL,
		ToolsExtra: "  approval: auto\n"})

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	m = s.Mark()
	s.SendLine("写个文件")
	until(t, s, "turn completes", `tokens · `, m)
	check(t, "hint line is shown", s.Contains(`⚠ `, m))
	check(t, "hint names the unchecked change", s.Contains(`最后修改 a.py 之后没有运行测试/构建等检查命令`, m))
	check(t, "hint quotes the promised continuation", s.Contains(`结尾说接下来我去跑测试`, m))
	// No push in chat: the hint is all that happens, so the fake got exactly the
	// two requests of the one turn (write, final answer) and no third one arrives.
	if check2(t, "one turn only: the write and the answer", fake.WaitArrived(2, 15*time.Second)) {
		check(t, "one turn only: exactly two requests", len(fake.Requests()) == 2)
	}
	check(t, "no turn started on its own", noTurnAfter(fake, 2, 1500*time.Millisecond))
	exit := s.Mark()
	exitChat(t, s)
	session := sessionFromText(s.Since(exit))
	if check2(t, "session id", session != "") {
		nudges := nudgeEvents(traceEvents(t, binary, ws, env, session))
		check(t, "trace records both rules", rulesOf(nudges) == "promise-zh,unverified-write")
		check(t, "trace carries the kinds", kindsWithin(nudges, "promise", "unverified_write"))
		check(t, "trace says hinted", allHinted(nudges))
	}

	// Second part: a workspace nudge-rules.yaml that switches the promise rules
	// off. The same answer then only hits unverified-write (its own SUGA_HOME, so
	// the first session's config stays as it was).
	if err := os.MkdirAll(filepath.Join(ws, ".suga"), 0o700); err != nil {
		t.Fatal(err)
	}
	rules := "rules:\n  - name: promise-zh\n    enabled: false\n  - name: promise-en\n    enabled: false\n"
	if err := os.WriteFile(filepath.Join(ws, ".suga", "nudge-rules.yaml"), []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	fake2 := &fakeLLM{Mode: "nudge", Delay: 200 * time.Millisecond, WritePath: "b.py", WriteBody: "alpha", Reply: nudgeReply}
	server2 := httptest.NewServer(fake2)
	t.Cleanup(server2.Close)
	s2, env2 := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: ws, URL: server2.URL,
		ToolsExtra: "  approval: auto\n"})

	m = s2.Mark()
	until(t, s2, "rules file: prompt", `❯ `, m)
	m = s2.Mark()
	s2.SendLine("写个文件")
	until(t, s2, "rules file: turn completes", `tokens · `, m)
	check(t, "rules file: hint line is shown", s2.Contains(`⚠ `, m))
	check(t, "rules file: hint names the unchecked change", s2.Contains(`最后修改 b.py 之后没有运行测试/构建等检查命令`, m))
	check(t, "rules file: promise check is switched off", !s2.Contains(`结尾说接下来我去跑测试`, m))
	exit = s2.Mark()
	exitChat(t, s2)
	session2 := sessionFromText(s2.Since(exit))
	if check2(t, "rules file: session id", session2 != "") {
		nudges := nudgeEvents(traceEvents(t, binary, ws, env2, session2))
		check(t, "workspace rules file applied", rulesOf(nudges) == "unverified-write")
	}
}

// nudgeEvents are the trace's nudge events.
func nudgeEvents(events []map[string]any) []map[string]any {
	var out []map[string]any
	for _, e := range events {
		if e["kind"] == "nudge" {
			out = append(out, e)
		}
	}
	return out
}

// rulesOf joins the sorted distinct rule names the nudge events name.
func rulesOf(nudges []map[string]any) string {
	seen := map[string]bool{}
	var rules []string
	for _, e := range nudges {
		rule := str(attrs(e)["rule"])
		if !seen[rule] {
			seen[rule] = true
			rules = append(rules, rule)
		}
	}
	sort.Strings(rules)
	return strings.Join(rules, ",")
}

// kindsWithin reports whether every nudge event's kind is one of kinds.
func kindsWithin(nudges []map[string]any, kinds ...string) bool {
	for _, e := range nudges {
		if !containsString(kinds, str(attrs(e)["kind"])) {
			return false
		}
	}
	return len(nudges) > 0
}

// allHinted reports whether every nudge event recorded action=hinted.
func allHinted(nudges []map[string]any) bool {
	for _, e := range nudges {
		if str(attrs(e)["action"]) != "hinted" {
			return false
		}
	}
	return len(nudges) > 0
}

// goNudgeReply is the answer of the gonudge fake: it promises to continue, and the
// fake's plan has an open step, so promise-zh and plan-open hit on every answer.
const goNudgeReply = "接下来我去写 T5 单测。"

// pushRequests is how many requests the fake got whose user message starts with
// "[收工检查]": the push turns of :go and auto mode (counted when they arrive, so
// a delayed answer is already counted).
func (f *fakeLLM) pushRequests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pushArrived
}

// waitPushRequests waits until n push requests have arrived.
func waitPushRequests(f *fakeLLM, n int, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		if f.pushRequests() >= n {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// noMorePushes waits settle and reports that no further push request arrived
// beyond n (a turn also makes other requests, e.g. the plan call, so the count of
// "[收工检查]" requests is what says whether a chain went on).
func noMorePushes(f *fakeLLM, n int, settle time.Duration) bool {
	time.Sleep(settle)
	return f.pushRequests() == n
}

// waitStatusLines waits until n turn status lines ("tokens · ") appeared after
// mark. A chain of auto pushes starts its turns by itself, so the prompt cannot
// tell when it is over (expect "❯" would match the echo of the line that started
// it); the count of status lines does.
func waitStatusLines(s *ptytest.Session, mark, n int, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		if strings.Count(s.Since(mark), "tokens · ") >= n {
			time.Sleep(300 * time.Millisecond) // let the next prompt's read start
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// pushedEvents are the trace's nudge events with action=pushed.
func pushedEvents(events []map[string]any) []map[string]any {
	var out []map[string]any
	for _, e := range nudgeEvents(events) {
		if str(attrs(e)["action"]) == "pushed" {
			out = append(out, e)
		}
	}
	return out
}

// startGoNudge starts a chat against a gonudge fake and returns it with the
// pieces a scenario needs to read the trace afterwards.
func startGoNudge(t *testing.T, binary string, fake *fakeLLM) (s *ptytest.Session, env []string, ws string) {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	ws = t.TempDir()
	s, env = startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: ws, URL: server.URL})
	mark := s.Mark()
	until(t, s, "prompt", `❯ `, mark)
	return s, env, ws
}

// firstTurn runs the ordinary first turn of a gonudge scenario ("干活"): the fake
// writes the plan and answers with the promise, so the hint line is shown.
func firstTurn(t *testing.T, s *ptytest.Session) {
	t.Helper()
	mark := s.Mark()
	s.SendLine("干活")
	waitTurnEnd(t, s, mark)
}

// TestChatGoNudge covers chat :go, :nudge and auto mode end to end (design
// docs/design/2026-11-30-chat-go-nudge-design.md ①-⑧). Every sub-scenario is its own
// chat process against a gonudge fake. The turns of an auto chain start by
// themselves, so they are followed by the fake's count of "[收工检查]" requests
// and by the status lines on the screen, never by the "❯" prompt.
func TestChatGoNudge(t *testing.T) {
	binary := buildSuga(t)

	t.Run("hint shows :go", func(t *testing.T) { // ①
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, Reply: goNudgeReply}
		s, _, _ := startGoNudge(t, binary, fake)
		firstTurn(t, s)
		untilScreen(t, s, chatCols, "hint line carries the :go tip", `⚠ .*:go 让模型继续`)
		check(t, "no push without :go", noMorePushes(fake, 0, 1200*time.Millisecond))
		exitChat(t, s)
	})

	t.Run(":go pushes the evidence", func(t *testing.T) { // ②
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, Reply: goNudgeReply}
		s, env, ws := startGoNudge(t, binary, fake)
		firstTurn(t, s)
		mark := s.Mark()
		s.SendLine(":go")
		check(t, "the fake got one [收工检查] request", waitPushRequests(fake, 1, 15*time.Second))
		check(t, "the push turn ended", waitStatusLines(s, mark, 1, 15*time.Second))
		// :go opens a go chain (2026-12-01): the first push turn is unchanged, and
		// the chain then ends by itself - the plan never moves, so it stops for
		// no progress (the stop line is on the screen).
		untilScreen(t, s, chatCols, "the chain ends with a stop line", `⏹ :go 已停止：`)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			// the first push's two evidence (the chain's own pushes follow them)
			check(t, "trace: the evidence is pushed", len(pushedEvents(traceEvents(t, binary, ws, env, session))) >= 2)
		}
	})

	t.Run(":go with words is the person's request", func(t *testing.T) { // ③
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, Reply: goNudgeReply}
		s, env, ws := startGoNudge(t, binary, fake)
		firstTurn(t, s)
		mark := s.Mark()
		s.SendLine(":go 批准实施")
		waitTurnEnd(t, s, mark)
		var note, request bool
		for _, req := range fake.Requests() {
			if req.User != "批准实施" {
				continue
			}
			request = true
			// the note is a user message of its own, before the request
			for i, m := range req.Msgs {
				if m.Role == "user" && strings.HasPrefix(m.Text, "[suga 附]") && i < len(req.Msgs)-1 {
					note = true
				}
			}
		}
		check(t, "the model got the words as the last user message", request)
		check(t, "the note rides as its own [suga 附] message", note)
		// The words are the first turn of a go chain (2026-12-01): it is not a push
		// itself, the pushes that follow it are the chain's.
		check(t, "the chain pushed after the typed turn", waitPushRequests(fake, 1, 15*time.Second))
		untilScreen(t, s, chatCols, "the chain ends with a stop line", `⏹ :go 已停止：`)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			var last string
			for _, n := range timelineNodes(t, binary, ws, env, session) {
				if str(n["kind"]) == "request" {
					last = str(n["text"])
				}
			}
			check(t, "timeline: the last request is the typed words", last == "批准实施")
		}
	})

	t.Run(":go with nothing to continue", func(t *testing.T) { // ④
		fake := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond}
		s, _, _ := startGoNudge(t, binary, fake)
		s.SendLine(":go")
		untilScreen(t, s, chatCols, "nothing to continue is said", `没有可继续的内容`)
		check(t, "no request was made", noTurnAfter(fake, 0, 1200*time.Millisecond) && fake.Arrived() == 0)
		exitChat(t, s)
	})

	t.Run(":nudge auto pushes up to the limit", func(t *testing.T) { // ⑤
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, Reply: goNudgeReply}
		s, env, ws := startGoNudge(t, binary, fake)
		mark := s.Mark()
		s.SendLine(":nudge auto")
		until(t, s, "mode is set", `已设为 auto`, mark)
		time.Sleep(300 * time.Millisecond)
		mark = s.Mark()
		s.SendLine("干活")
		// the turn itself, push 1 (promise + plan-open), push 2 (promise only)
		check(t, "the chain ended after three turns", waitStatusLines(s, mark, 3, 30*time.Second))
		check(t, "two [收工检查] requests", fake.pushRequests() == 2)
		check(t, "no third push", noMorePushes(fake, 2, 1500*time.Millisecond))
		untilScreen(t, s, chatCols, "the auto line is shown", `自动继续`)
		untilScreen(t, s, chatCols, "at the limit only a hint is left", `⚠ .*:go 让模型继续`)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			check(t, "trace: three evidence were pushed (2 + 1)", len(pushedEvents(traceEvents(t, binary, ws, env, session))) == 3)
		}
	})

	t.Run(":nudge off is silent", func(t *testing.T) { // ⑥
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, Reply: goNudgeReply}
		s, env, ws := startGoNudge(t, binary, fake)
		mark := s.Mark()
		s.SendLine(":nudge off")
		until(t, s, "mode is set", `已设为 off`, mark)
		time.Sleep(300 * time.Millisecond)
		mark = s.Mark()
		s.SendLine("干活")
		waitTurnEnd(t, s, mark)
		check(t, "no hint line", !s.Contains(`⚠ `, mark))
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			check(t, "trace: no nudge event", len(nudgeEvents(traceEvents(t, binary, ws, env, session))) == 0)
		}
	})

	t.Run("commands during a push turn", func(t *testing.T) { // ⑦
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, PushDelay: 3 * time.Second, Reply: goNudgeReply}
		s, env, ws := startGoNudge(t, binary, fake)
		mark := s.Mark()
		s.SendLine(":nudge auto")
		until(t, s, "mode is set", `已设为 auto`, mark)
		time.Sleep(300 * time.Millisecond)
		mark = s.Mark()
		s.SendLine("干活")
		// the first push turn is waiting for its (delayed) answer
		check(t, "the first push arrived", waitPushRequests(fake, 1, 15*time.Second))
		s.SendLine(":nudge hint")
		untilScreen(t, s, chatCols, "the mode changed in place", `已设为 hint`)
		check(t, "the chain ended after two turns", waitStatusLines(s, mark, 2, 30*time.Second))
		check(t, "no further push", noMorePushes(fake, 1, 1500*time.Millisecond))
		for _, req := range fake.Requests() {
			check(t, ":nudge hint never reached the model", !strings.Contains(req.Messages, ":nudge hint"))
		}
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			check(t, "trace: the first push's two evidence", len(pushedEvents(traceEvents(t, binary, ws, env, session))) == 2)
		}
	})

	t.Run(":go during a turn goes back to the input line", func(t *testing.T) { // ⑦
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, PushDelay: 3 * time.Second, Reply: goNudgeReply}
		s, _, _ := startGoNudge(t, binary, fake)
		firstTurn(t, s)
		mark := s.Mark()
		s.SendLine(":go")
		check(t, "the push turn arrived", waitPushRequests(fake, 1, 15*time.Second))
		s.SendLine(":go")
		untilScreen(t, s, chatCols, "the busy hint", `回合结束后再发`)
		check(t, "the push turn ended", waitStatusLines(s, mark, 1, 30*time.Second))
		check(t, "the line is back in the input row", waitInputRow(t, s, chatCols, approvalPrompt+" :go", 15*time.Second))
		// The typed :go is not a turn of its own; the go chain of the first :go ends
		// by itself with a stop line (2026-12-01).
		untilScreen(t, s, chatCols, "the chain ends with a stop line", `⏹ :go 已停止：`)
		var typedAsTurn bool
		for _, req := range fake.Requests() {
			typedAsTurn = typedAsTurn || req.User == ":go"
		}
		check(t, "it started no turn", !typedAsTurn)
		exitChat(t, s)
	})

	t.Run("Ctrl-C in a push turn ends the chain", func(t *testing.T) { // ⑧
		fake := &fakeLLM{Mode: "gonudge", Delay: 200 * time.Millisecond, PushDelay: 3 * time.Second, Reply: goNudgeReply}
		s, env, ws := startGoNudge(t, binary, fake)
		mark := s.Mark()
		s.SendLine(":nudge auto")
		until(t, s, "mode is set", `已设为 auto`, mark)
		time.Sleep(300 * time.Millisecond)
		s.SendLine("干活")
		check(t, "the first push arrived", waitPushRequests(fake, 1, 15*time.Second))
		mark = s.Mark()
		s.SendCtrlC()
		until(t, s, "the push turn was cancelled", `已中断本轮`, mark)
		check(t, "no further push", noMorePushes(fake, 1, 1500*time.Millisecond))
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			check(t, "trace: only the first push's two evidence", len(pushedEvents(traceEvents(t, binary, ws, env, session))) == 2)
		}
	})
}

// stallReply is the answer of the stall scenarios: a plain statement that
// neither the promise rules nor any other rule matches, so only the stall judge
// can tell the turn stopped half way.
const stallReply = "已完成 T4。写 T5 单测。"

// startStall starts a chat in auto mode against a tool-mode fake (one shell_exec,
// then stallReply) whose stall judge answers with replies, and returns the pieces
// a scenario needs. chat.steering is on by default; the scenarios rely on it.
func startStall(t *testing.T, binary string, delay time.Duration, replies ...string) (s *ptytest.Session, env []string, ws string, fake *fakeLLM) {
	t.Helper()
	fake = &fakeLLM{Mode: "tool", Command: osCommand("echo ok", "Write-Output ok"), Delay: 200 * time.Millisecond,
		Reply: stallReply, StallJudgeReplies: replies, StallJudgeDelay: delay}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	ws = t.TempDir()
	s, env = startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: ws, URL: server.URL, ToolsExtra: "  approval: auto\n"})
	mark := s.Mark()
	until(t, s, "prompt", `❯ `, mark)
	mark = s.Mark()
	s.SendLine(":nudge auto")
	until(t, s, "mode is set", `已设为 auto`, mark)
	time.Sleep(300 * time.Millisecond)
	return s, env, ws, fake
}

// judgeDecisions are the decisions of the trace's kind=nudge,name=judge events,
// in order.
func judgeDecisions(events []map[string]any) []string {
	var out []string
	for _, e := range events {
		if e["kind"] == "nudge" && e["name"] == "judge" {
			out = append(out, str(attrs(e)["decision"]))
		}
	}
	return out
}

// TestChatStallJudge covers the stall judge of chat's auto mode and the generic
// :go (design docs/design/2026-11-30-stall-judge-design.md): ⑨ a continue is
// pushed, ⑩ Esc cancels the judgement, ⑪ a message queued meanwhile wins, ⑫ :go
// without evidence continues. The fake answers the judge requests itself
// (stalljudge.Marker), apart from the turn requests it scripts as usual.
func TestChatStallJudge(t *testing.T) {
	binary := buildSuga(t)
	const cont = `{"decision":"continue","reason":"还有 T5 单测没写"}`
	const done = `{"decision":"done","reason":"已交付"}`

	t.Run("a continue is pushed", func(t *testing.T) { // ⑨
		s, env, ws, fake := startStall(t, binary, 0, cont, done)
		mark := s.Mark()
		s.SendLine("干活")
		check(t, "the fake got one [收工检查] request", waitPushRequests(fake, 1, 20*time.Second))
		check(t, "the pushed turn ended", waitStatusLines(s, mark, 2, 30*time.Second))
		// the push turn also runs the tool, so it makes two "[收工检查]" requests; the
		// trace below counts the pushes themselves.
		time.Sleep(1500 * time.Millisecond)
		untilScreen(t, s, chatCols, "the auto line is shown", `自动继续`)
		check(t, "the judge was asked after each turn", fake.stallJudgeArrived() == 2)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			events := traceEvents(t, binary, ws, env, session)
			check(t, "trace: judge continue then done", strings.Join(judgeDecisions(events), ",") == "continue,done")
			pushed := pushedEvents(events)
			if check2(t, "trace: one stall push", len(pushed) == 1) {
				check(t, "trace: the push is the judge's finding",
					str(attrs(pushed[0])["rule"]) == "stall-judge" && str(attrs(pushed[0])["kind"]) == "stall")
			}
		}
	})

	t.Run("Esc cancels the judgement", func(t *testing.T) { // ⑩
		s, env, ws, fake := startStall(t, binary, 2*time.Second, cont)
		mark := s.Mark()
		s.SendLine("干活")
		check(t, "the judge request arrived", waitCond(func() bool { return fake.stallJudgeArrived() >= 1 }, 20*time.Second))
		time.Sleep(300 * time.Millisecond)
		s.Send("\x1b") // Esc: the lone-Esc decision waits 50ms, so send nothing right after
		check(t, "the judge request was hung up on", waitCond(func() bool { return fake.stallJudgeCanceled() >= 1 }, 10*time.Second))
		check(t, "the turn ended", waitStatusLines(s, mark, 1, 15*time.Second))
		check(t, "no push", noMorePushes(fake, 0, 2500*time.Millisecond))
		// chat is still there and answers a command
		mark = s.Mark()
		s.SendLine(":nudge")
		until(t, s, "chat still answers", `收工检查：auto`, mark)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			events := traceEvents(t, binary, ws, env, session)
			check(t, "trace: judge canceled", strings.Join(judgeDecisions(events), ",") == "canceled")
			check(t, "trace: nothing pushed", len(pushedEvents(events)) == 0)
		}
	})

	t.Run("a message queued meanwhile runs first", func(t *testing.T) { // ⑪
		s, env, ws, fake := startStall(t, binary, 2*time.Second, cont, done)
		mark := s.Mark()
		s.SendLine("干活")
		check(t, "the judge request arrived", waitCond(func() bool { return fake.stallJudgeArrived() >= 1 }, 20*time.Second))
		s.Send("次条\t")
		until(t, s, "the message is queued", `\[排队\] 次条`, mark)
		check(t, "both turns ended", waitStatusLines(s, mark, 2, 40*time.Second))
		check(t, "no push", noMorePushes(fake, 0, 1500*time.Millisecond))
		var queuedRan bool
		for _, req := range fake.Requests() {
			queuedRan = queuedRan || req.User == "次条"
		}
		check(t, "the queued message ran as the next turn", queuedRan)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			events := traceEvents(t, binary, ws, env, session)
			check(t, "trace: the continue was not pushed", len(pushedEvents(events)) == 0)
			check(t, "trace: the continue was judged", strings.HasPrefix(strings.Join(judgeDecisions(events), ","), "continue"))
		}
	})

	t.Run(":go without evidence continues", func(t *testing.T) { // ⑫
		fake := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "好了。"}
		s, env, ws := startGoNudge(t, binary, fake)
		firstTurn(t, s)
		mark := s.Mark()
		s.SendLine(":go")
		waitTurnEnd(t, s, mark)
		var got bool
		for _, req := range fake.Requests() {
			got = got || strings.HasPrefix(req.User, "[继续] 请接着上一回合没做完的工作继续")
		}
		check(t, "the model got the generic continue text", got)
		check(t, "no judge request", fake.stallJudgeArrived() == 0)
		exit := s.Mark()
		exitChat(t, s)
		if session := sessionFromText(s.Since(exit)); check2(t, "session id", session != "") {
			pushed := pushedEvents(traceEvents(t, binary, ws, env, session))
			if check2(t, "trace: one push", len(pushed) == 1) {
				check(t, "trace: rule go-continue, kind stall",
					str(attrs(pushed[0])["rule"]) == "go-continue" && str(attrs(pushed[0])["kind"]) == "stall")
			}
		}
	})
}

// waitCond polls cond until it holds or timeout passes.
func waitCond(cond func() bool, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

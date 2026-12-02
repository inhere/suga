//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// TestChatWorker covers the writable sub-agent (worker) end to end in chat: the
// foreground and background paths, the approval layers it shares with the main
// chain, the write ledger, task send, checkpoints and undo, kill, the denial
// limit and the entry points that offer no worker at all.
//
// The fake model's worker mode runs MainScript for the main session and
// WorkerScript for the worker's own requests (fakellm_worker_test.go); a worker
// is recognised by workerPromptMarker in its system prompt. A worker's approval
// request reaches the main session as a task notice, and the fake answers it
// with task approve (MainDeny: task deny).
func TestChatWorker(t *testing.T) {
	binary := buildSuga(t)

	// W1: a foreground worker under tools.approval: ask writes a file; the
	// question names the worker and shows the diff of the call.
	t.Run("W1", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts:  map[string][]toolCall{workerAsk: {agentWorkerCall("smoke writer", "")}},
			WorkerScript: []toolCall{{"file_write", map[string]any{"path": "smoke.txt", "content": "SMOKE_WORKER\n"}}},
		}
		s, work, env := workerChat(t, binary, fake, chatOpts{})

		m := s.Mark()
		until(t, s, "W1: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W1: agent call shown", `◆ agent`, m)
		// The foreground worker asks in place, labelled with its source, and the
		// question carries the diff the call would make.
		until(t, s, "W1: question names the worker", `\[worker: smoke writer\] 允许执行 file_write`, m)
		until(t, s, "W1: question shows the diff", `新文件 smoke.txt`, m)
		s.SendLine("y")
		until(t, s, "W1: worker result", `\[worker change`, m)
		until(t, s, "W1: turn ends", `tokens · `, m)
		if data, err := os.ReadFile(filepath.Join(work, "smoke.txt")); err != nil || string(data) != "SMOKE_WORKER\n" {
			t.Errorf("W1: smoke.txt = %q (%v)", data, err)
		}
		exit := s.Mark()
		exitChat(t, s)
		session := sessionFromText(s.Since(exit))
		if !check2(t, "W1: session id", session != "") {
			return
		}
		events := traceEvents(t, binary, work, env, session)
		a := attrs(findEvent(events, "tool", "agent"))
		check(t, "W1: trace agent_type=worker", str(a["agent_type"]) == "worker")
		check(t, "W1: trace files_changed=1", fnum(a["files_changed"]) == 1)
	})

	// W2: a background worker's Ask wakes the idle main session; task approve
	// puts the stored request to the person, and allowing it lets the write run.
	t.Run("W2", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts:  map[string][]toolCall{workerAsk: {backgroundWorkerCall("smoke writer", "")}},
			WorkerScript: []toolCall{{"file_write", map[string]any{"path": "asked.txt", "content": "SMOKE_ASKED\n"}}},
		}
		s, work, env := workerChat(t, binary, fake, chatOpts{})

		m := s.Mark()
		until(t, s, "W2: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W2: worker started in the background", workerStarted, m)
		until(t, s, "W2: turn ends at once", `tokens · `, m)
		// The idle chat is woken by the request and the fake forwards it with
		// task approve; the question is the worker's, rendered by chat.
		until(t, s, "W2: the request wakes the main session", workerNotice, m)
		until(t, s, "W2: task approve asks the person", `\[worker: smoke writer\] 允许执行 file_write`, m)
		s.SendLine("y")
		until(t, s, "W2: the notice turn ends", `tokens · `, m)
		until(t, s, "W2: the worker wrote the file", `\[worker change`, m)
		if data, err := os.ReadFile(filepath.Join(work, "asked.txt")); err != nil || string(data) != "SMOKE_ASKED\n" {
			t.Errorf("W2: asked.txt = %q (%v)", data, err)
		}
		exit := s.Mark()
		exitChat(t, s)
		session := sessionFromText(s.Since(exit))
		if !check2(t, "W2: session id", session != "") {
			return
		}
		events := traceEvents(t, binary, work, env, session)
		check(t, "W2: one approval", fnum(attrs(findEvent(events, "task", "t1"))["approvals"]) == 1)
		child := workerChild(t, binary, work, env, events)
		if !check2(t, "W2: the worker session is recorded", child != "") {
			return
		}
		req := findEvent(traceEvents(t, binary, work, env, child), "session", "approval_request")
		check(t, "W2: the worker recorded the request", req != nil && str(attrs(req)["tool"]) == "file_write")
	})

	// W3: with tools.approval: auto the worker's dangerous command still files a
	// request, and task approve asks the person for a typed yes.
	t.Run("W3", func(t *testing.T) {
		command := osCommand(`rm -rf "$SCRATCH/"`, `Remove-Item -Recurse -Force "$env:SCRATCH/"`)
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts:  map[string][]toolCall{workerAsk: {backgroundWorkerCall("smoke danger", "")}},
			WorkerScript: []toolCall{{"shell_exec", map[string]any{"command": command}}},
		}
		scratch := filepath.Join(t.TempDir(), "fakehome")
		if err := os.MkdirAll(filepath.Join(scratch, "keep"), 0o700); err != nil {
			t.Fatal(err)
		}
		s, _, _ := workerChat(t, binary, fake, chatOpts{ToolsExtra: "  approval: auto\n",
			SetEnv: []string{"SCRATCH=" + scratch}})

		m := s.Mark()
		until(t, s, "W3: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W3: worker started in the background", workerStarted, m)
		until(t, s, "W3: turn ends at once", `tokens · `, m)
		until(t, s, "W3: the request wakes the main session", workerNotice, m)
		until(t, s, "W3: auto mode still asks for the danger", `\[worker: smoke danger\].*输入 yes 执行`, m)
		s.SendLine("yes")
		until(t, s, "W3: the notice turn ends", `tokens · `, m)
		// The worker goes on with the approved call: its end notice carries the
		// change list, and the command has run by then.
		until(t, s, "W3: the worker ends", `agent "smoke danger" finished`, m)
		time.Sleep(300 * time.Millisecond)
		if _, err := os.Stat(scratch); !os.IsNotExist(err) {
			t.Errorf("W3: the dangerous command did not run, %s: %v", scratch, err)
		}
		exitChat(t, s)
	})

	// W4: two background workers in different cwd directories write at the same
	// time; each change list names its own file.
	t.Run("W4", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts: map[string][]toolCall{workerParallel: {
				backgroundWorkerCall("alpha writer", "sub1", "write alpha"),
				backgroundWorkerCall("beta writer", "sub2", "write beta"),
			}},
			WorkerScripts: map[string][]toolCall{
				"write alpha": {{"file_write", map[string]any{"path": "alpha.txt", "content": "SMOKE_ALPHA\n"}}},
				"write beta":  {{"file_write", map[string]any{"path": "beta.txt", "content": "SMOKE_BETA\n"}}},
			},
		}
		s, work, env := workerChat(t, binary, fake, chatOpts{ToolsExtra: "  approval: auto\n"})
		for _, dir := range []string{"sub1", "sub2"} {
			if err := os.MkdirAll(filepath.Join(work, dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}

		m := s.Mark()
		until(t, s, "W4: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerParallel)
		until(t, s, "W4: both workers started", `background agent task t2 started`, m)
		until(t, s, "W4: first worker ends", `agent "alpha writer" finished`, m)
		until(t, s, "W4: second worker ends", `agent "beta writer" finished`, m)
		until(t, s, "W4: turn ends", `tokens · `, m)
		for path, want := range map[string]string{"sub1/alpha.txt": "SMOKE_ALPHA\n", "sub2/beta.txt": "SMOKE_BETA\n"} {
			if data, err := os.ReadFile(filepath.Join(work, filepath.FromSlash(path))); err != nil || string(data) != want {
				t.Errorf("W4: %s = %q (%v)", path, data, err)
			}
		}
		exit := s.Mark()
		exitChat(t, s)
		session := sessionFromText(s.Since(exit))
		if !check2(t, "W4: session id", session != "") {
			return
		}
		events := traceEvents(t, binary, work, env, session)
		// Each task's own end event names the file its worker wrote, and the file
		// lists do not mix.
		for id, want := range map[string]string{"t1": "alpha.txt", "t2": "beta.txt"} {
			a := attrs(findEvent(events, "task", id))
			files, _ := a["files"].(string)
			check(t, "W4: "+id+" lists only its own file", regexpMatch(`^\["[^"]*`+want+`"\]$`, files))
			check(t, "W4: "+id+" counted one file", fnum(a["files_changed"]) == 1)
		}
	})

	// W5: a file one worker wrote is refused to another worker that did not read it
	// first (the shared write ledger); its own change list stays empty.
	t.Run("W5", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts: map[string][]toolCall{workerShared: {
				agentWorkerCall("alpha writer", "", "write A"),
				agentWorkerCall("beta writer", "", "write B"),
			}},
			WorkerScripts: map[string][]toolCall{
				"write A": {{"file_write", map[string]any{"path": "shared.txt", "content": "ALPHA\n"}}},
				"write B": {{"file_write", map[string]any{"path": "shared.txt", "content": "BETA\n"}}},
			},
		}
		s, work, env := workerChat(t, binary, fake, chatOpts{ToolsExtra: "  approval: auto\n"})

		m := s.Mark()
		until(t, s, "W5: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerShared)
		until(t, s, "W5: both workers ran", `子 agent beta writer`, m)
		until(t, s, "W5: turn ends", `tokens · `, m)
		if data, err := os.ReadFile(filepath.Join(work, "shared.txt")); err != nil || string(data) != "ALPHA\n" {
			t.Errorf("W5: shared.txt = %q (%v)", data, err)
		}
		exit := s.Mark()
		exitChat(t, s)
		session := sessionFromText(s.Since(exit))
		if !check2(t, "W5: session id", session != "") {
			return
		}
		events := traceEvents(t, binary, work, env, session)
		var children []string
		for _, e := range events {
			if e["kind"] == "tool" && e["name"] == "agent" {
				children = append(children, str(attrs(e)["child_session_id"]))
			}
		}
		if !check2(t, "W5: two worker sessions are recorded", len(children) == 2) {
			return
		}
		check(t, "W5: the first worker changed the file", fnum(agentAttrs(events, 0)["files_changed"]) == 1)
		check(t, "W5: the second worker changed nothing", fnum(agentAttrs(events, 1)["files_changed"]) == 0)
		// The refusal's text is the worker's own tool result: the trace of the
		// second worker reads as the model saw it.
		transcript, _, _ := sugaRun(t, binary, work, env, "inspect", "trace", children[1], "--transcript")
		check(t, "W5: the ledger refused the write",
			regexpMatch(`changed by worker .*read it before you write it again`, transcript))
	})

	// W6: task send reaches a running background worker with the main agent's
	// prefix, and a send after its end is an error.
	t.Run("W6", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond, WorkerWaitSend: true,
			MainScripts: map[string][]toolCall{workerSend: {
				backgroundWorkerCall("smoke writer", ""),
				sendCall("t1", "ALPHA first line"),
				// The worker only moves once a message reached it: this send lands in
				// its running turn, the one above was buffered before it started.
				sendCall("t1", "BETA second line"),
				{"task", map[string]any{"action": "wait", "id": "t1", "timeout": 60}},
				sendCall("t1", "GAMMA too late"),
			}},
			WorkerScript: []toolCall{{"file_write", map[string]any{"path": "sent.txt", "content": "SMOKE_SENT\n"}}},
		}
		s, work, env := workerChat(t, binary, fake, chatOpts{ToolsExtra: "  approval: auto\n"})

		m := s.Mark()
		until(t, s, "W6: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerSend)
		until(t, s, "W6: the first send is queued", `message queued for task t1`, m)
		until(t, s, "W6: the second send is queued", `message queued for task t1`, m)
		until(t, s, "W6: the send after the end is an error", `task t1 has ended; nothing was sent`, m)
		until(t, s, "W6: turn ends", `tokens · `, m)
		if data, err := os.ReadFile(filepath.Join(work, "sent.txt")); err != nil || string(data) != "SMOKE_SENT\n" {
			t.Errorf("W6: sent.txt = %q (%v)", data, err)
		}
		exit := s.Mark()
		exitChat(t, s)
		session := sessionFromText(s.Since(exit))
		if !check2(t, "W6: session id", session != "") {
			return
		}
		// The messages reach the worker with the main agent's prefix, each on the
		// request after it was sent.
		for _, msg := range []string{"ALPHA first line", "BETA second line"} {
			seen := false
			for _, req := range fake.Requests() {
				seen = seen || strings.Contains(req.Messages, parentMessage+msg)
			}
			check(t, "W6: the worker read \""+msg+"\" with the prefix", seen)
		}
		task := attrs(findEvent(traceEvents(t, binary, work, env, session), "task", "t1"))
		check(t, "W6: the worker counted both", fnum(task["steers_delivered"]) == 2 && fnum(task["steers_returned"]) == 0)
	})

	// W7: the worker's checkpoints are listed under their own label and undone by
	// it, and neither undo runs while the worker writes.
	t.Run("W7", func(t *testing.T) { workerUndoScenario(t, binary) })

	// W8: what the main session read off the web is refused to a worker that copies
	// it into a command, until the person answers the origin question.
	t.Run("W8", func(t *testing.T) { workerOriginScenario(t, binary) })

	// W9: a foreground worker's dangerous command asks in the terminal for a
	// typed yes, like the main chain does.
	t.Run("W9", func(t *testing.T) {
		command := osCommand(`rm -rf "$SCRATCH/"`, `Remove-Item -Recurse -Force "$env:SCRATCH/"`)
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts:  map[string][]toolCall{workerAsk: {agentWorkerCall("smoke danger", "", "run it")}},
			WorkerScript: []toolCall{{"shell_exec", map[string]any{"command": command}}},
		}
		scratch := filepath.Join(t.TempDir(), "fakehome")
		if err := os.MkdirAll(filepath.Join(scratch, "keep"), 0o700); err != nil {
			t.Fatal(err)
		}
		s, _, _ := workerChat(t, binary, fake, chatOpts{ToolsExtra: "  approval: auto\n",
			SetEnv: []string{"SCRATCH=" + scratch}})

		m := s.Mark()
		until(t, s, "W9: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W9: the foreground worker asks for the danger", `\[worker: smoke danger\].*输入 yes 执行`, m)
		// "y" is not enough: only the typed yes runs a dangerous command. The
		// worker's own report and change list are cut on the screen, so the file
		// effect decides: the scratch directory survives the y.
		s.SendLine("y")
		until(t, s, "W9: turn ends", `tokens · `, m)
		time.Sleep(300 * time.Millisecond)
		if _, err := os.Stat(scratch); err != nil {
			t.Errorf("W9: y ran the dangerous command: %v", err)
		}
		promptReady(t, s, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W9: asked again", `输入 yes 执行`, m)
		s.SendLine("yes")
		until(t, s, "W9: turn ends", `tokens · `, m)
		time.Sleep(300 * time.Millisecond)
		if _, err := os.Stat(scratch); !os.IsNotExist(err) {
			t.Errorf("W9: yes did not run the dangerous command, %s: %v", scratch, err)
		}
		exitChat(t, s)
	})

	// W10: task deny refuses the request, and the worker's third refused call ends
	// its turn (the same denial limit the main chain has).
	t.Run("W10", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond, MainDeny: true,
			MainScripts: map[string][]toolCall{workerAsk: {backgroundWorkerCall("smoke writer", "")}},
			WorkerScript: []toolCall{
				{"file_write", map[string]any{"path": "denied.txt", "content": "ONE\n"}},
				{"file_write", map[string]any{"path": "denied.txt", "content": "TWO\n"}},
				{"file_write", map[string]any{"path": "denied.txt", "content": "THREE\n"}},
			},
		}
		// The worker's writes need an approval in ask mode, so the notices are
		// filed; the main session denies each of them (MainDeny).
		s, work, env := workerChat(t, binary, fake, chatOpts{})

		m := s.Mark()
		until(t, s, "W10: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W10: the worker started", workerStarted, m)
		until(t, s, "W10: turn ends at once", `tokens · `, m)
		// Every notice is denied by the main session (MainDeny): the worker's third
		// refused call ends its turn, since a turn may be refused three times.
		until(t, s, "W10: the first request is denied", `已拒绝请求 r1`, m)
		until(t, s, "W10: the third request is denied", `已拒绝请求 r3`, m)
		// The end notice reaches the main session either inside the turn that
		// denied r3 (injected before its next model request) or in a turn of
		// its own, depending on timing; check the model got it, not the screen.
		check(t, "W10: the worker ends at the third denial", eventually(10*time.Second, func() bool {
			return fakeGotWorkerEnd(fake, "smoke writer")
		}))
		if _, err := os.Stat(filepath.Join(work, "denied.txt")); err == nil {
			t.Errorf("W10: a denied write ran: %s", filepath.Join(work, "denied.txt"))
		}
		exit := s.Mark()
		exitChat(t, s)
		session := sessionFromText(s.Since(exit))
		if !check2(t, "W10: session id", session != "") {
			return
		}
		task := attrs(findEvent(traceEvents(t, binary, work, env, session), "task", "t1"))
		check(t, "W10: the trace counts three denials", fnum(task["denied"]) == 3 && fnum(task["files_changed"]) == 0)
	})

	// W11: a worker waiting for an approval is killed; its change list arrives
	// quietly and its request is gone.
	t.Run("W11", func(t *testing.T) { workerKillScenario(t, binary) })

	// W12: `suga run` and a --read-only chat offer no worker at all.
	t.Run("W12", func(t *testing.T) {
		fake := &fakeLLM{Mode: "worker", Delay: 200 * time.Millisecond,
			MainScripts: map[string][]toolCall{workerAsk: {agentWorkerCall("smoke writer", "")}},
		}
		server := httptest.NewServer(fake)
		t.Cleanup(server.Close)
		work := t.TempDir()
		home := t.TempDir()
		o := chatOpts{Home: home, Work: work, URL: server.URL}
		writeChatHome(t, o)
		env := chatEnv(t, o)

		// run: no worker in the type enum, so the call is refused before it runs.
		stdout, _, code := sugaRun(t, binary, work, env, "run", "--allow-write", "--prompt", workerAsk)
		check(t, "W12: run ends well", code == 0 && strings.Contains(stdout, "完成"))
		check(t, "W12: run has no worker", workerRefused(fake))

		// --read-only chat: the same refusal, in its own turn.
		s, _ := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: work, URL: server.URL,
			Args: []string{"--read-only"}})
		m := s.Mark()
		until(t, s, "W12: ❯ prompt", `❯ `, m)
		m = s.Mark()
		s.SendLine(workerAsk)
		until(t, s, "W12: turn ends", `tokens · `, m)
		check(t, "W12: the read-only chat has no worker", workerRefused(fake))
		exitChat(t, s)
	})
}

// fakeGotWorkerEnd reports whether a request of the main session carried the
// worker's end notice (agent "<description>" finished).
func fakeGotWorkerEnd(f *fakeLLM, description string) bool {
	pattern := regexp.QuoteMeta(description) + `(\\)?" finished`
	for _, req := range f.Requests() {
		if regexpMatch(pattern, req.Messages) {
			return true
		}
	}
	return false
}

// eventually polls cond every 100ms until it holds or timeout passes.
func eventually(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// workerRefused reports whether the model got the refusal of a worker call: the
// pre-validation rejects the type before the tool runs ("type" must be one of
// the entry's own list).
func workerRefused(f *fakeLLM) bool {
	for _, req := range f.Requests() {
		if regexpMatch(`got "worker"`, req.Messages) {
			return true
		}
	}
	return false
}

const (
	// workerAsk asks the main session to hand a change to a foreground worker.
	workerAsk = "让 worker 写文件"
	// workerParallel asks for two background workers in different cwds.
	workerParallel = "并行派活"
	// workerShared writes a file in the main session, then hands the same path to
	// a worker without letting it read the file.
	workerShared = "先写再派活"
	// workerSend starts a background worker and sends it two messages.
	workerSend = "派活并补话"
	// workerStarted is how a background sub-agent's start reads.
	workerStarted = `background agent task t1 started`
	// workerNotice is the task notice a background worker's request leaves.
	workerNotice = `worker 子 agent 有待批准的请求`
)

// workerChat starts one worker scenario: its own home, a workspace of its own
// and the fake model; opts adds the scenario's config lines and environment. It
// returns the session, the workspace and the child env.
func workerChat(t *testing.T, binary string, fake *fakeLLM, opts chatOpts) (*ptytest.Session, string, []string) {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	opts.Home, opts.URL = t.TempDir(), server.URL
	if opts.Work == "" {
		opts.Work = t.TempDir()
	}
	s, env := startChatOpts(t, binary, opts)
	// A failed scenario shows what the terminal held when it ended: the waits of a
	// pty smoke say little on their own.
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("terminal tail:\n%s", tail(s.Text()))
		}
	})
	return s, opts.Work, env
}

// agentWorkerCall is a foreground worker call (prompt defaults to "do it").
func agentWorkerCall(description, cwd string, prompt ...string) toolCall {
	return workerAgentCall("", description, cwd, orDefault(firstOf(prompt...), "do it"))
}

// backgroundWorkerCall is the same as a background task (prompt defaults to "do
// it").
func backgroundWorkerCall(description, cwd string, prompt ...string) toolCall {
	return workerAgentCall("background", description, cwd, orDefault(firstOf(prompt...), "do it"))
}

// workerAgentCall builds an agent call of type worker (a background one when bg
// says so).
func workerAgentCall(bg, description, cwd, prompt string) toolCall {
	args := map[string]any{"type": "worker", "prompt": prompt, "description": description}
	if bg != "" {
		args["background"] = true
	}
	if cwd != "" {
		args["cwd"] = cwd
	}
	return toolCall{"agent", args}
}

// sendCall is one task send of the main session.
func sendCall(id, message string) toolCall {
	return toolCall{"task", map[string]any{"action": "send", "id": id, "message": message}}
}

// firstOf is its first argument ("" when none was given).
func firstOf(values ...string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// workerChild is the sub-session id a background worker ran in, read off its
// task's end event ("" when the trace has none).
func workerChild(t *testing.T, binary, work string, env []string, events []map[string]any) string {
	t.Helper()
	for _, e := range events {
		if e["kind"] == "task" {
			if id := str(attrs(e)["child_session_id"]); id != "" {
				return id
			}
		}
	}
	return ""
}

// agentAttrs is the attrs of the n-th agent tool event of the trace (empty when
// there are fewer).
func agentAttrs(events []map[string]any, n int) map[string]any {
	found := 0
	for _, e := range events {
		if e["kind"] == "tool" && e["name"] == "agent" {
			if found == n {
				return attrs(e)
			}
			found++
		}
	}
	return map[string]any{}
}

// fnum is a number of a trace attribute (0 when it is not one), the way the
// other scenarios read counters.
func fnum(v any) float64 {
	n, _ := v.(float64)
	return n
}

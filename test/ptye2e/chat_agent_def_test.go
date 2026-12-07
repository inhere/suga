//go:build ptye2e

package ptye2e

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

const (
	// agentDefBody is the Markdown body of a scenario's definition: it reaches the
	// model as the segment's agent_prompt section.
	agentDefBody = "SMOKE_AGENT_BODY"
	// agentDefReviewer is the start-up line of the read-only definition: the same
	// text applyAgent writes on stderr (agent_flag.go).
	agentDefReviewer = `agent reviewer \(project \.suga/agents/reviewer\.md\) model fake/m1`
	agentDefNarrowed = `agent narrowed \(project \.suga/agents/narrowed\.md\) model fake/m1`
	// agentDefOff is the refusal of a call to a tool this session does not have:
	// the approval layer answers it as a denial whose reason says the tool is off
	// in this session (pkg/agentcore/tools/approval.go).
	agentDefOff = `工具 (?:file_write|shell_exec) 在本会话未启用`
	// agentDefWriteAsk asks the fake for a file_write of new.txt (edit mode picks
	// the write by the word 新建), agentDefShellAsk for a shell_exec (the word
	// shell does).
	agentDefWriteAsk = "新建一个文件"
	agentDefShellAsk = "跑一下 shell"
)

// TestChatAgentDef is the end-to-end proof of the agent definition files
// (design 2026-12-07, plan T5): a definition narrows the session it starts and
// never widens it. The write baseline comes from the home configuration
// (`tools.allow_write: true`, which the chat home always writes; --allow-write is
// not used because it conflicts with a read-only definition, review P2-1).
//
//	baseline write (no --agent): the fake asks for a file_write, it runs and
//	    new.txt holds the content: the same home grants writes without a
//	    definition, so the two scenarios below prove a narrowing, not a config
//	    difference.
//	read only (.suga/agents/reviewer.md, read_only: true): the start-up line names
//	    the definition and where it came from, the definition body reaches the
//	    model, the tool table offered to the model has no write or shell tool, the
//	    call is refused as a denial and new.txt is never created.
//	whitelist (.suga/agents/narrowed.md, tools: [file_read, file_grep]): the same
//	    for shell_exec, which the whitelist leaves out.
//
// Python check -> Go assertion: (no Python script; the plan's T5 list)
//
//	baseline: ❯ prompt                              until ❯
//	baseline: the write runs / new.txt written       until ⎿ ok / readFile
//	baseline: the turn ends                          waitTurnEnd
//	read only: start-up line / definition body sent  until agentDefReviewer / request text
//	read only: table without file_write,shell_exec   waitRequest then check Tools
//	read only: the call is refused                   untilScreen agentDefOff
//	read only: new.txt is never created              os.Stat
//	read only: the trace has a denial, no tool event findEvent / kind denial
//	read only: the turn ends                         waitTurnEnd
//	whitelist: start-up line / body / table          same as above for shell_exec
//	whitelist: the call is refused / trace denial     untilScreen + trace
func TestChatAgentDef(t *testing.T) {
	binary := buildSuga(t)

	t.Run("baseline write", func(t *testing.T) {
		agentDefBaseline(t, binary)
	})
	t.Run("read only", func(t *testing.T) {
		agentDefReadOnly(t, binary)
	})
	t.Run("tool whitelist", func(t *testing.T) {
		agentDefWhitelist(t, binary)
	})
}

// agentDefChat starts one chat of these scenarios: a home with tools.allow_write
// (writeChatHome writes it), approval auto so an allowed call runs without a
// question, and args appended after `chat` (--agent <name>).
func agentDefChat(t *testing.T, binary string, fake *fakeLLM, work string, extra chatOpts) (*ptytest.Session, []string, string) {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	extra.Home, extra.Work, extra.URL = t.TempDir(), work, server.URL
	extra.ToolsExtra = "  approval: auto\n"
	s, env := startChatOpts(t, binary, extra)
	return s, env, extra.Home
}

// writeAgentDef writes <work>/.suga/agents/<name>.md, the project definition of
// these scenarios (the workspace root is the discovery root).
func writeAgentDef(t *testing.T, work, name, content string) {
	t.Helper()
	dir := filepath.Join(work, ".suga", "agents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// agentDefBaseline is the control case: without --agent the same home lets the
// fake's file_write run, so the refusals below come from the definition.
func agentDefBaseline(t *testing.T, binary string) {
	work := t.TempDir()
	fake := &fakeLLM{Mode: "edit", Delay: 150 * time.Millisecond, Reply: "写好了"}
	s, _, _ := agentDefChat(t, binary, fake, work, chatOpts{})

	m := s.Mark()
	until(t, s, "baseline: ❯ prompt", `❯ `, m)
	m = s.Mark()
	s.SendLine(agentDefWriteAsk)
	until(t, s, "baseline: the write runs", `⎿ ok: wrote \d+ bytes to `, m)
	waitTurnEnd(t, s, m)
	check(t, "baseline: new.txt written", readFile(filepath.Join(work, "new.txt")) == "SMOKE_NEW")
	// The tool table is the same one the definition scenarios run against: the
	// control proves the session had the tool before a definition took it away.
	req, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return len(r.Tools) > 0 }, 15*time.Second)
	check(t, "baseline: the model is offered file_write", ok && containsString(req.Tools, "file_write"))
	exitChat(t, s)
}

// agentDefReadOnly is the read_only: true scenario: the start-up line names the
// definition and its source, the body reaches the model, the offered table has no
// write tool and the fake's file_write is refused without touching the disk.
func agentDefReadOnly(t *testing.T, binary string) {
	work := t.TempDir()
	writeAgentDef(t, work, "reviewer", "---\nname: reviewer\ndescription: read-only review preset\nread_only: true\n---\n"+agentDefBody+"\n")
	fake := &fakeLLM{Mode: "edit", Delay: 150 * time.Millisecond, Reply: "看过了"}
	s, env, _ := agentDefChat(t, binary, fake, work, chatOpts{Args: []string{"--agent", "reviewer"}})

	m := s.Mark()
	until(t, s, "read only: start-up line names the definition and its source", agentDefReviewer, m)
	until(t, s, "read only: ❯ prompt", `❯ `, m)

	turn := s.Mark()
	s.SendLine(agentDefWriteAsk)
	// The refusal is one long line the terminal wraps: it is read off the screen
	// (screenText joins the wrap) instead of the byte stream.
	untilScreen(t, s, chatCols, "read only: the write is refused", agentDefOff)
	waitTurnEnd(t, s, turn)
	// The definition's body is a section of the segment context the model gets
	// (agent_prompt) and the whitelist decides the tool table, so the first request
	// of the turn carries both.
	check(t, "read only: the definition body reaches the model", fake.RequestHas(1, agentDefBody))
	req, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return len(r.Tools) > 0 }, 15*time.Second)
	check(t, "read only: no write or shell tool is offered",
		ok && !containsString(req.Tools, "file_write") && !containsString(req.Tools, "shell_exec"))
	check(t, "read only: the read tools are still offered", ok && containsString(req.Tools, "file_read"))
	_, statErr := os.Stat(filepath.Join(work, "new.txt"))
	check(t, "read only: new.txt is never created", os.IsNotExist(statErr))
	// The definition file itself is untouched, and `suga agent ls` reports it the
	// way the session ran it: a project definition that is read-only.
	check(t, "read only: the definition is still in the workspace", readFile(filepath.Join(work, ".suga", "agents", "reviewer.md")) != "")
	check(t, "read only: agent ls lists it as read-only project definition", agentDefListed(t, binary, work, env, "reviewer", "project"))

	session := exitChatAsSession(t, s)
	events := traceEvents(t, binary, work, env, session)
	denial := findEvent(events, "denial", "file_write")
	if check2(t, "read only: the trace records the denial", denial != nil) {
		// The reason is the event's error (trace JSON writes it at the top level).
		check(t, "read only: the denial says the tool is off in this session",
			strings.Contains(str(denial["error"]), "在本会话未启用"))
	}
	check(t, "read only: the trace has no file_write tool call", findEvent(events, "tool", "file_write") == nil)
}

// agentDefListed reports whether `suga agent ls --json` lists name with that
// source kind (the session's own view of the definitions, T2's command).
func agentDefListed(t *testing.T, binary, work string, env []string, name, kind string) bool {
	t.Helper()
	out, _, _ := sugaRun(t, binary, work, env, "agent", "ls", "--json")
	var listing struct {
		Agents []struct {
			Name   string `json:"name"`
			Source struct {
				Kind string `json:"kind"`
			} `json:"source"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Logf("agent ls --json: %v: %q", err, out)
		return false
	}
	for _, row := range listing.Agents {
		if row.Name == name && row.Source.Kind == kind {
			return true
		}
	}
	return false
}

// agentDefWhitelist is the tools whitelist scenario: the definition names
// file_read and file_grep, so the fake's shell_exec is refused by the same layer
// (the call is a denial, not a run) although the session is writable.
func agentDefWhitelist(t *testing.T, binary string) {
	work := t.TempDir()
	writeAgentDef(t, work, "narrowed", "---\nname: narrowed\ndescription: no shell preset\ntools: [file_read, file_grep]\n---\n"+agentDefBody+"\n")
	fake := &fakeLLM{Mode: "edit", Delay: 150 * time.Millisecond, Reply: "看过了"}
	s, env, _ := agentDefChat(t, binary, fake, work, chatOpts{Args: []string{"--agent", "narrowed"}})

	m := s.Mark()
	until(t, s, "whitelist: start-up line names the definition and its source", agentDefNarrowed, m)
	until(t, s, "whitelist: ❯ prompt", `❯ `, m)

	turn := s.Mark()
	s.SendLine(agentDefShellAsk)
	untilScreen(t, s, chatCols, "whitelist: the shell call is refused", agentDefOff)
	waitTurnEnd(t, s, turn)
	check(t, "whitelist: the definition body reaches the model", fake.RequestHas(1, agentDefBody))
	req, ok := waitRequest(fake, 0, func(r fakeRequest) bool { return len(r.Tools) > 0 }, 15*time.Second)
	check(t, "whitelist: shell_exec is not offered", ok && !containsString(req.Tools, "shell_exec"))
	check(t, "whitelist: the listed tools are offered",
		ok && containsString(req.Tools, "file_read") && containsString(req.Tools, "file_grep"))

	session := exitChatAsSession(t, s)
	events := traceEvents(t, binary, work, env, session)
	check(t, "whitelist: the trace records the denial", findEvent(events, "denial", "shell_exec") != nil)
	check(t, "whitelist: the trace has no shell_exec tool call", findEvent(events, "tool", "shell_exec") == nil)
}

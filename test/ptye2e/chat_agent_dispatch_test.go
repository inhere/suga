//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

const (
	// agentDispatchName is the definition these scenarios dispatch: a read-only
	// preset whose whitelist leaves file_grep out, so the sub-agent's table shows
	// the narrowing (explore offers it).
	agentDispatchName = "reviewer"
	// agentDispatchBody is that definition's Markdown body: it reaches the
	// sub-agent as the segment's agent_prompt section.
	agentDispatchBody = "SMOKE_DISPATCH_BODY: report only what you read."
	// agentDispatchDef is the definition file written into the workspace.
	agentDispatchDef = "---\nname: " + agentDispatchName + "\ndescription: read-only review preset\n" +
		"read_only: true\ntools: [file_read, file_list]\n---\n" + agentDispatchBody + "\n"
	// agentDispatchDesc is the description the fake gives its agent call: the
	// status line labels a running sub-agent by it.
	agentDispatchDesc = "review the diff"
	// agentDispatchStatus is what the status line reads while the sub-agent runs:
	// the call's description and, after a middle dot, the definition's name
	// (internal/chat/render_agents.go).
	agentDispatchStatus = agentDispatchDesc + " · " + agentDispatchName
	// agentDispatchFooter is the report footer of a dispatched run: the
	// definition's name after its type, so the caller sees which preset ran.
	agentDispatchFooter = "· explore · " + agentDispatchName
	// agentDispatchAsk is the line that makes the fake call the agent tool.
	agentDispatchAsk = "派个 reviewer 看看"
	// agentDispatchChildDelay slows the sub-agent's report, so its status line is
	// on screen while it runs.
	agentDispatchChildDelay = 6 * time.Second
	// agentDispatchFailed and agentDispatchReadOnly are the refusal of worker + a
	// read-only definition: a tool error of the agent call (the turn goes on), not
	// a failed turn (model.agent.read_only_worker).
	agentDispatchFailed   = `⎿ error: sub-agent failed`
	agentDispatchReadOnly = `不能作为 worker 运行`
)

// TestChatAgentDispatch is the end-to-end proof of dispatching an agent
// definition from the agent tool (design 2026-12-08, plan T4): a definition the
// session offers by name narrows the sub-agent it runs and never widens it.
//
//	explore: the fake calls agent{type: explore, agent: reviewer} with a slow
//	    sub-agent, so the status line (colors on, steering off) names the
//	    definition while it runs; its report comes back with the definition in the
//	    footer, and the sub-agent's own request carries the definition body and a
//	    tool table without file_grep or any write tool.
//	worker: agent{type: worker, agent: reviewer} is refused before a child session
//	    exists (the definition is read-only), as a tool error of the agent call,
//	    and the main turn still ends normally.
//
// Python check -> Go assertion: (no Python script; the plan's T4 list)
//
//	explore: ❯ prompt / the call is shown         until(❯ ) / until(◆ agent)
//	explore: the status line names the definition untilScreen(agentDispatchStatus)
//	explore: the report is the result             until(⎿ ok: SUBREPORT)
//	explore: the turn ends                        waitTurnEnd
//	explore: sub-agent table / body               the sub-agent's logged request
//	explore: the footer names the definition      the parent's next logged request
//	explore: the trace names the definition       inspect trace --json, tool agent
//	worker: the refused call is a tool error      untilScreen(agentDispatchFailed)
//	worker: the refusal says it is read-only      untilScreen(agentDispatchReadOnly)
//	worker: the turn goes on and ends            until(tokens ·)
//	worker: no child session was created          session list --agents
func TestChatAgentDispatch(t *testing.T) {
	binary := buildSuga(t)

	t.Run("explore dispatches the definition", func(t *testing.T) {
		agentDispatchExplore(t, binary)
	})

	t.Run("a read-only definition is refused on worker", func(t *testing.T) {
		agentDispatchWorkerRefused(t, binary)
	})
}

// agentDispatchChat starts one scenario: a workspace holding the read-only
// reviewer definition, a home with approval auto, and colors with steering off so
// the waiting line (which counts the sub-agent) is drawn. The fake's agent call
// carries agentArgs, the arguments that dispatch the definition.
func agentDispatchChat(t *testing.T, binary string, agentArgs map[string]any) (*ptytest.Session, string, []string, *fakeLLM) {
	t.Helper()
	fake := &fakeLLM{Mode: "agent", Agent: true, AgentArgs: agentArgs, Delay: 300 * time.Millisecond,
		ChildDelay: agentDispatchChildDelay}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	work := t.TempDir()
	writeAgentDef(t, work, agentDispatchName, agentDispatchDef)
	s, env := startChatOpts(t, binary, chatOpts{
		Home: t.TempDir(), Work: work, URL: server.URL, Color: true,
		ToolsExtra: "  approval: auto\n",
		Extra:      "chat:\n  steering: false\n",
	})
	return s, work, env, fake
}

// agentDispatchExplore is the dispatching scenario: the sub-agent runs under the
// definition (its body, its narrowed tools), the status line and the footer name
// it, and the trace records it on the agent event.
func agentDispatchExplore(t *testing.T, binary string) {
	s, work, env, fake := agentDispatchChat(t, binary, map[string]any{
		"type": "explore", "agent": agentDispatchName, "description": agentDispatchDesc,
	})

	m := s.Mark()
	until(t, s, "explore: ❯ prompt", `❯ `, m)
	m = s.Mark()
	s.SendLine(agentDispatchAsk)
	until(t, s, "explore: the agent call is shown", `◆ agent`, m)
	// The report is slow (ChildDelay): the running sub-agent labels the waiting
	// line, read off the screen because a repaint can split the byte stream.
	untilScreen(t, s, chatCols, "explore: the status line names the definition", agentDispatchStatus)
	until(t, s, "explore: the report is the result", `⎿ ok: SUBREPORT`, m)
	waitTurnEnd(t, s, m)

	// The sub-agent's own model call: the definition body is its system prompt's
	// agent_prompt section, and the table is the type's cap narrowed by the
	// definition's whitelist (file_grep and the write tools are gone).
	sub, ok := waitRequest(fake, 0, func(r fakeRequest) bool {
		return strings.Contains(r.Messages, subAgentPrompt) && len(r.Tools) > 0
	}, 20*time.Second)
	if check2(t, "explore: the sub-agent's request reached the model", ok) {
		for _, name := range []string{"file_grep", "file_write", "file_edit", "shell_exec"} {
			check(t, "explore: the sub-agent is not offered "+name, !containsString(sub.Tools, name))
		}
		check(t, "explore: the read tools are still offered",
			containsString(sub.Tools, "file_read") && containsString(sub.Tools, "file_list"))
		check(t, "explore: the definition body reaches the sub-agent", strings.Contains(sub.Messages, agentDispatchBody))
	}
	// The parent's next request carries the tool result of the call: its footer
	// names the type and the definition (the trace keeps attrs only).
	_, footer := waitRequest(fake, 0, func(r fakeRequest) bool {
		return strings.Contains(r.ToolTextFull, agentDispatchFooter)
	}, 20*time.Second)
	check(t, "explore: the report footer names the definition", footer)

	exit := s.Mark()
	exitChat(t, s)
	session := sessionFromText(s.Since(exit))
	if !check2(t, "explore: session id", session != "") {
		return
	}
	events := traceEvents(t, binary, work, env, session)
	check(t, "explore: the trace names the dispatched definition",
		str(attrs(findEvent(events, "tool", "agent"))["agent"]) == agentDispatchName)
}

// agentDispatchWorkerRefused is the refusal: a read-only definition cannot run as
// a worker, so the call fails before a child session exists. The refusal is a tool
// error the model reads, so the turn itself ends normally.
func agentDispatchWorkerRefused(t *testing.T, binary string) {
	s, work, env, _ := agentDispatchChat(t, binary, map[string]any{
		"type": "worker", "agent": agentDispatchName, "description": agentDispatchDesc,
	})

	m := s.Mark()
	until(t, s, "worker: ❯ prompt", `❯ `, m)
	m = s.Mark()
	s.SendLine(agentDispatchAsk)
	until(t, s, "worker: the agent call is shown", `◆ agent`, m)
	untilScreen(t, s, chatCols, "worker: the refused call reads as a tool error", agentDispatchFailed)
	untilScreen(t, s, chatCols, "worker: the refusal says the definition is read-only", agentDispatchReadOnly)
	waitTurnEnd(t, s, m)

	// No sub-agent session exists for the refused call: the refusal is decided
	// before the child is assembled.
	for _, row := range agentSessionRows(t, binary, work, env, "--agents") {
		check(t, "worker: no sub-agent session was created ("+str(row["id"])+")", str(row["parent"]) == "")
	}
	exitChat(t, s)
}

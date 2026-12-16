//go:build ptye2e

package ptye2e

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	webHookEnv        = "PTYE2E_WEB_HOOK"
	webHookLogEnv     = "PTYE2E_WEB_HOOK_LOG"
	webHookDenyReason = "WEB pre-tool deny"
)

// TestWebHookHelper is not a test: the web hook scenario runs this test binary
// as the configured hook command (`-test.run=^TestWebHookHelper$`). It logs
// every hook event and denies every PreToolUse call, so the scenario can prove
// both that the hooks ran in the web session and that the denied tool did not
// execute.
func TestWebHookHelper(t *testing.T) {
	if os.Getenv(webHookEnv) != "1" {
		return
	}
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	var event map[string]any
	_ = json.Unmarshal([]byte(line), &event)
	name, _ := event["hook_event_name"].(string)
	appendHookLog(os.Getenv(webHookLogEnv), "web", name, "start")
	if name == "PreToolUse" {
		out, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
			"permissionDecision":       "deny",
			"permissionDecisionReason": webHookDenyReason,
		}})
		fmt.Println(string(out))
	}
	os.Exit(0)
}

// TestWebChat is the second end-to-end group ("网页对话"): a new web session
// streams deltas (with a message_id) and tool events, asks a write-approval
// question, runs the tool after the "allow once" answer and records the
// approval in the trace; configured UserPromptSubmit, PreToolUse and Stop hooks
// run in a web session and a tool the PreToolUse hook denies never executes.
func TestWebChat(t *testing.T) {
	binary := buildSuga(t)

	t.Run("approval and stream", func(t *testing.T) {
		fake := &fakeLLM{Mode: "edit", Delay: 1500 * time.Millisecond,
			WritePath: "approved.txt", WriteBody: "WEB_CHAT_WRITE", Reply: "WEB_CHAT_DONE"}
		server := httptest.NewServer(fake)
		defer server.Close()
		work := t.TempDir()
		o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}
		writeChatHome(t, o)
		ws := startWeb(t, binary, o)

		// "附加" makes the fake model call file_write, which needs approval.
		id := ws.mustCreateSession(work, "附加", "")
		stream := ws.openStream(id)

		// 1. The write tool asks a tool_approval question with the "allow once"
		// option (the page renders its label as 允许一次).
		pendingEv := stream.wait(func(e webEvent) bool {
			if e.Name != "pending" {
				return false
			}
			var p struct {
				State string `json:"state"`
			}
			return json.Unmarshal(e.Data, &p) == nil && p.State == "open"
		}, 30*time.Second, "pending open")
		var pending struct {
			QID     string `json:"qid"`
			Kind    string `json:"kind"`
			Tool    string `json:"tool"`
			Options []struct {
				Reply    string `json:"reply"`
				Label    string `json:"label"`
				Category string `json:"category"`
				Default  bool   `json:"default"`
			} `json:"options"`
		}
		decodeWebJSON(t, pendingEv.Data, &pending)
		check(t, "pending: write approval question", pending.Kind == "tool_approval" && pending.Tool == "file_write" && pending.QID != "")
		allowReply := ""
		for _, opt := range pending.Options {
			if opt.Category == "allow_once" && opt.Label == "approval.option.allow_once" && opt.Reply != "" {
				allowReply = opt.Reply
			}
		}
		if !check2(t, "pending: offers the allow-once option", allowReply != "") {
			return
		}

		// 2. Answer with that option: the question is answered and the tool runs.
		status, data := ws.answerPending(id, pending.QID, allowReply)
		check(t, "pending: answer accepted", status == http.StatusOK)
		if status != http.StatusOK {
			t.Logf("answer response: %d %s", status, data)
		}
		stream.wait(func(e webEvent) bool {
			if e.Name != "pending" {
				return false
			}
			var p struct {
				State string `json:"state"`
			}
			return json.Unmarshal(e.Data, &p) == nil && p.State == "answered"
		}, 15*time.Second, "pending answered")

		// 3. The stream carries the tool event of file_write (running, then ok)
		// and a text delta with the model call's message_id.
		stream.wait(func(e webEvent) bool {
			if e.Name != "tool" {
				return false
			}
			var d struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			}
			return json.Unmarshal(e.Data, &d) == nil && d.Name == "file_write" && d.Status == "ok"
		}, 30*time.Second, "file_write tool ok")
		toolSeen := false
		for _, e := range stream.snapshot() {
			if e.Name != "tool" {
				continue
			}
			var d struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(e.Data, &d) == nil && d.Name == "file_write" {
				toolSeen = true
			}
		}
		check(t, "stream: tool event of file_write", toolSeen)
		deltaEv := stream.wait(func(e webEvent) bool {
			if e.Name != "delta" {
				return false
			}
			var d struct {
				MessageID string `json:"message_id"`
				Text      string `json:"text"`
			}
			return json.Unmarshal(e.Data, &d) == nil && d.MessageID != "" && strings.Contains(d.Text, "WEB_CHAT_DONE")
		}, 30*time.Second, "text delta with message_id")
		var delta struct {
			MessageID string `json:"message_id"`
			Kind      string `json:"kind"`
			Text      string `json:"text"`
		}
		decodeWebJSON(t, deltaEv.Data, &delta)
		check(t, "stream: delta carries message_id and text", delta.MessageID != "" && delta.Kind == "text" && strings.Contains(delta.Text, "WEB_CHAT_DONE"))

		// 4. The turn ends and the approved tool wrote its file.
		stream.wait(func(e webEvent) bool {
			if e.Name != "turn" {
				return false
			}
			var d struct {
				Kind string `json:"kind"`
			}
			return json.Unmarshal(e.Data, &d) == nil && d.Kind == "turn_end"
		}, 30*time.Second, "turn end")
		written, readErr := os.ReadFile(filepath.Join(work, "approved.txt"))
		check(t, "tool: the approved write created the file", readErr == nil && string(written) == "WEB_CHAT_WRITE")

		// 5. The trace records the human approval on the file_write tool event.
		events := waitTraceEvents(t, binary, work, ws.env, id, func(events []map[string]any) bool {
			for _, e := range events {
				if e["kind"] == "tool" && e["name"] == "file_write" &&
					attrs(e)["approval"] == "user" && attrs(e)["approval_answered"] == true {
					return true
				}
			}
			return false
		}, 20*time.Second, "file_write approved by user in the trace")
		approved := false
		for _, e := range events {
			if e["kind"] == "tool" && e["name"] == "file_write" &&
				attrs(e)["approval"] == "user" && attrs(e)["approval_answered"] == true {
				approved = true
			}
		}
		check(t, "trace: file_write carries approval=user and approval_answered", approved)
	})

	t.Run("hooks", func(t *testing.T) {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		command, _ := json.Marshal([]string{self, "-test.run=^TestWebHookHelper$"})
		extra := fmt.Sprintf("hooks:\n  command: %s\n  pre_tool_use:\n    tools: [shell_exec]\n", command)
		logPath := filepath.Join(t.TempDir(), "hooks.log")
		fake := &fakeLLM{Mode: "tool", Command: "echo WEB_HOOK_RAN > hook_ran.txt", Delay: 500 * time.Millisecond, Reply: "HOOK_DONE"}
		server := httptest.NewServer(fake)
		defer server.Close()
		work := t.TempDir()
		o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL, Extra: extra,
			SetEnv: []string{"SUGA_HOOKS=on", webHookEnv + "=1", webHookLogEnv + "=" + logPath}}
		writeChatHome(t, o)
		ws := startWeb(t, binary, o)
		id := ws.mustCreateSession(work, "run a command", "")
		if !check2(t, "hooks: turn reply stored", ws.waitEntryContains(id, "HOOK_DONE", 30*time.Second)) {
			return
		}
		waitHookLog(t, logPath, "web UserPromptSubmit start", 1)
		waitHookLog(t, logPath, "web PreToolUse start", 1)
		waitHookLog(t, logPath, "web Stop start", 1)
		lines := readHookLog(t, logPath)
		logged := strings.Join(lines, "\n")
		check(t, "hooks: UserPromptSubmit was invoked", strings.Contains(logged, "web UserPromptSubmit start"))
		check(t, "hooks: PreToolUse was invoked", strings.Contains(logged, "web PreToolUse start"))
		check(t, "hooks: Stop was invoked", strings.Contains(logged, "web Stop start"))

		events := waitTraceEvents(t, binary, work, ws.env, id, func(events []map[string]any) bool {
			var prompt, pre, stop bool
			for _, e := range events {
				if e["kind"] != "hook" {
					continue
				}
				switch e["name"] {
				case "UserPromptSubmit":
					prompt = true
				case "PreToolUse":
					pre = true
				case "Stop":
					stop = true
				}
			}
			return prompt && pre && stop
		}, 20*time.Second, "UserPromptSubmit, PreToolUse and Stop hook events")
		check(t, "trace: UserPromptSubmit hook event", findEvent(events, "hook", "UserPromptSubmit") != nil)
		check(t, "trace: Stop hook event", findEvent(events, "hook", "Stop") != nil)
		denied := false
		for _, e := range events {
			if e["kind"] == "hook" && e["name"] == "PreToolUse" && attrs(e)["decision"] == "deny" {
				denied = true
			}
		}
		check(t, "trace: PreToolUse hook denied the call", denied)
		check(t, "trace: shell_exec is recorded as a denial", findEvent(events, "denial", "shell_exec") != nil)
		toolEvent := findEvent(events, "tool", "shell_exec")
		check(t, "trace: the denied shell_exec produced no tool result", toolEvent == nil || attrs(toolEvent)["output"] == nil)
		_, statErr := os.Stat(filepath.Join(work, "hook_ran.txt"))
		check(t, "hooks: the denied tool did not execute", errors.Is(statErr, os.ErrNotExist))
	})
}

// TestWebIssues is the sixth end-to-end group ("问题"): the fake model answers
// one request with HTTP 503 and succeeds on the retry, and one shell tool call
// fails with exit code 1; the issues endpoint lists both with the right
// categories.
func TestWebIssues(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "tool", Command: "exit 1", Delay: 200 * time.Millisecond, Reply: "ISSUES_DONE", FailFirst: 1}
	server := httptest.NewServer(fake)
	defer server.Close()
	work := t.TempDir()
	o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL,
		ToolsExtra: "  approval: auto\n",
		Extra:      "retry:\n  base_delay: 200ms\n  max_delay: 400ms\n"}
	writeChatHome(t, o)
	ws := startWeb(t, binary, o)
	id := ws.mustCreateSession(work, "run a failing shell command", "")
	if !check2(t, "issues: turn completed", ws.waitEntryContains(id, "ISSUES_DONE", 30*time.Second)) {
		return
	}

	type issueRow struct {
		Category string `json:"category"`
		Object   string `json:"object"`
		Count    int    `json:"count"`
		ExitCode *int   `json:"exit_code"`
	}
	type issueReport struct {
		Issues []issueRow     `json:"issues"`
		Counts map[string]int `json:"counts"`
		Total  int            `json:"total"`
	}
	var report issueReport
	deadline := time.Now().Add(15 * time.Second)
	for {
		status, data := ws.request("GET", "/api/sessions/"+url.PathEscape(id)+"/issues", nil)
		if status != http.StatusOK {
			t.Fatalf("GET issues = %d: %s", status, data)
		}
		report = issueReport{}
		decodeWebJSON(t, data, &report)
		if report.Total == 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	check(t, "issues: total is 2", report.Total == 2)
	check(t, "issues: two rows", len(report.Issues) == 2)
	check(t, "issues: model_retry is counted once", report.Counts["model_retry"] == 1)
	check(t, "issues: shell_exit is counted once", report.Counts["shell_exit"] == 1)
	categories := map[string]int{}
	var shellRow *issueRow
	for i := range report.Issues {
		row := report.Issues[i]
		categories[row.Category]++
		if row.Category == "shell_exit" {
			shellRow = &report.Issues[i]
		}
	}
	check(t, "issues: categories are model_retry and shell_exit", len(categories) == 2 && categories["model_retry"] == 1 && categories["shell_exit"] == 1)
	check(t, "issues: shell_exit names shell_exec with exit code 1",
		shellRow != nil && shellRow.Object == "shell_exec" && shellRow.ExitCode != nil && *shellRow.ExitCode == 1)
}

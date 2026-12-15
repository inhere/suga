package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// TestInspectTraceIssues drives `inspect trace` through the real CLI dispatch:
// the text output ends with the issue section, the JSON output ends with one
// kind:"issues" line, --turn narrows both to the selected turn, and a session
// without issues still emits the line/section.
func TestInspectTraceIssues(t *testing.T) {
	t.Setenv("SUGA_HOME", shortCLIHome(t))
	ctx := context.Background()
	dbPath, err := appconfig.ResolveCoreStorePath()
	assert.Require(t, assert.NoErr(t, err))
	repo, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))

	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "issue-s1", Status: store.SessionOpen}))
	assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "issue-empty", Status: store.SessionOpen}))
	addEvent := func(sessionID string, ev store.Event) {
		ev.SessionID = sessionID
		_, err := repo.AppendEvent(ctx, ev)
		assert.NoErr(t, err)
	}
	addEvent("issue-s1", store.Event{TurnID: "t1", Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: base})
	addEvent("issue-s1", store.Event{TurnID: "t1", Kind: store.EventTool, Name: "shell_exec", Status: "error",
		Error: "tool reported an error result", StartedAt: base.Add(time.Second), Attrs: map[string]any{"call_id": "c1"}})
	addEvent("issue-s1", store.Event{TurnID: "t1", Kind: store.EventTool, Name: "shell_exec", Status: "ok",
		StartedAt: base.Add(2 * time.Second), Attrs: map[string]any{"exit_code": 1}})
	addEvent("issue-s1", store.Event{TurnID: "t1", Kind: store.EventModel, Name: "openai", Status: "error",
		Error: "boom\nline 2", StartedAt: base.Add(3 * time.Second),
		Attrs: map[string]any{"model": "gpt-x", "attempt": 1}})
	addEvent("issue-s1", store.Event{TurnID: "t1", Kind: store.EventModel, Name: "openai", Status: "ok",
		StartedAt: base.Add(4 * time.Second), Attrs: map[string]any{"model": "gpt-x", "retries": 2,
			"retry_wait_ms": 1500, "retry_reason": "network error"}})
	addEvent("issue-s1", store.Event{TurnID: "t1", Kind: store.EventDenial, Name: "file_write", Status: "denied",
		Error: "denied by rule\ndetail", StartedAt: base.Add(5 * time.Second)})
	addEvent("issue-s1", store.Event{TurnID: "t2", Kind: store.EventTool, Name: "file_read", Status: "error",
		Error: "t2 failure", StartedAt: base.Add(6 * time.Second)})
	addEvent("issue-s1", store.Event{TurnID: "t2", Kind: store.EventHook, Name: "pre_tool_use", Status: "error",
		Error: "hook failed", StartedAt: base.Add(7 * time.Second)})
	addEvent("issue-empty", store.Event{TurnID: "t1", Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: base})

	// The tool result body behind the placeholder tool error.
	raw, err := json.Marshal(agentcore.Message{Role: "tool", ToolResult: &agentcore.ToolResult{
		CallID: "c1", Name: "shell_exec", Content: "file not found: x\nmore detail"}})
	assert.Require(t, assert.NoErr(t, err))
	_, err = repo.AppendEntries(ctx, "issue-s1", store.NewEntry{TurnID: "t1", Type: store.EntryTool, JSON: raw})
	assert.Require(t, assert.NoErr(t, err))
	assert.NoErr(t, repo.Close())

	run := func(args ...string) string {
		var stdout, stderr bytes.Buffer
		assert.NoErr(t, newCLI(ctx, strings.NewReader(""), &stdout, &stderr).RunWithArgs(args))
		return stdout.String()
	}

	t.Run("text ends with the issue section", func(t *testing.T) {
		out := run("inspect", "trace", "issue-s1")
		assert.StrContains(t, out, "issues  7 total: tool_failed=2 shell_exit=1 model_failed=1 model_retry=1 denial=1 other=1")
		assert.StrContains(t, out, "err=file not found: x")
		assert.StrContains(t, out, "exit=1")
		assert.StrContains(t, out, "err=boom")
		assert.StrContains(t, out, "retries=2")
		assert.StrContains(t, out, "wait=1500ms")
		assert.StrContains(t, out, "reason=network error")
		assert.StrContains(t, out, "err=denied by rule")
		assert.StrContains(t, out, "err=t2 failure")
		assert.StrContains(t, out, "err=hook failed")
		// The section comes after the timeline.
		eventLine := strings.Index(out, " denial file_write ")
		section := strings.Index(out, "issues  7 total")
		assert.True(t, eventLine >= 0 && section > eventLine)
	})

	t.Run("json appends one issues line", func(t *testing.T) {
		out := run("inspect", "trace", "issue-s1", "--json")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		assert.Len(t, lines, 9) // 8 event lines + the issues line
		for i, line := range lines[:8] {
			var row map[string]any
			assert.NoErr(t, json.Unmarshal([]byte(line), &row))
			assert.Eq(t, false, row["kind"] == "issues", "line %d is still an event line", i)
		}
		var row map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(lines[7]), &row))
		assert.Eq(t, "hook", row["kind"])

		var issuesLine map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(lines[8]), &issuesLine))
		assert.Eq(t, "issues", issuesLine["kind"])
		assert.Eq(t, float64(7), issuesLine["total"])
		issues, _ := issuesLine["issues"].([]any)
		assert.Require(t, assert.Len(t, issues, 7))
		counts, _ := issuesLine["counts"].(map[string]any)
		assert.Eq(t, float64(2), counts["tool_failed"])
		assert.Eq(t, float64(1), counts["shell_exit"])
		assert.Eq(t, float64(1), counts["model_failed"])
		assert.Eq(t, float64(1), counts["model_retry"])
		assert.Eq(t, float64(1), counts["denial"])
		assert.Eq(t, float64(1), counts["other"])

		byCategory := map[string]map[string]any{}
		for _, item := range issues {
			issue, _ := item.(map[string]any)
			cat := issue["category"].(string)
			if _, ok := byCategory[cat]; !ok {
				byCategory[cat] = issue
			}
		}
		assert.Require(t, assert.NotNil(t, byCategory["tool_failed"]))
		assert.Eq(t, "file not found: x", byCategory["tool_failed"]["first_line"])
		assert.Eq(t, "shell_exec", byCategory["tool_failed"]["object"])
		assert.Eq(t, float64(1), byCategory["tool_failed"]["count"])
		assert.Len(t, byCategory["tool_failed"]["event_ids"].([]any), 1)
		assert.Require(t, assert.NotNil(t, byCategory["shell_exit"]))
		assert.Eq(t, float64(1), byCategory["shell_exit"]["exit_code"])
		assert.Require(t, assert.NotNil(t, byCategory["model_failed"]))
		assert.Eq(t, "gpt-x", byCategory["model_failed"]["object"])
		assert.Eq(t, float64(1), byCategory["model_failed"]["attempt"])
		assert.Eq(t, "boom", byCategory["model_failed"]["first_line"])
		assert.Require(t, assert.NotNil(t, byCategory["model_retry"]))
		assert.Eq(t, "retries=2", byCategory["model_retry"]["first_line"])
		assert.Eq(t, float64(1500), byCategory["model_retry"]["retry_wait_ms"])
		assert.Eq(t, "network error", byCategory["model_retry"]["retry_reason"])
	})

	t.Run("turn filter narrows the issues", func(t *testing.T) {
		out := run("inspect", "trace", "issue-s1", "--turn", "t2", "--json")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		assert.Len(t, lines, 3) // 2 event lines + the issues line
		var issuesLine map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(lines[2]), &issuesLine))
		assert.Eq(t, "issues", issuesLine["kind"])
		assert.Eq(t, float64(2), issuesLine["total"])
		counts, _ := issuesLine["counts"].(map[string]any)
		assert.Eq(t, float64(1), counts["tool_failed"])
		assert.Eq(t, float64(1), counts["other"])
		assert.Nil(t, counts["denial"])
		issues, _ := issuesLine["issues"].([]any)
		assert.Require(t, assert.Len(t, issues, 2))
		for _, item := range issues {
			issue, _ := item.(map[string]any)
			assert.Eq(t, "t2", issue["turn_id"])
		}

		text := run("inspect", "trace", "issue-s1", "--turn", "t2")
		assert.StrContains(t, text, "issues  2 total: tool_failed=1 other=1")
		assert.StrContains(t, text, "err=t2 failure")
		assert.StrContains(t, text, "err=hook failed")
		assert.StrNotContains(t, text, "denied by rule")
		assert.StrNotContains(t, text, "file not found: x")
	})

	t.Run("no issues still emits the section and line", func(t *testing.T) {
		text := run("inspect", "trace", "issue-empty")
		assert.StrContains(t, text, "issues  0 total")

		out := run("inspect", "trace", "issue-empty", "--json")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		assert.Len(t, lines, 2) // 1 event line + the issues line
		assert.StrContains(t, lines[1], `"issues":[]`)
		assert.StrContains(t, lines[1], `"counts":{}`)
		assert.StrContains(t, lines[1], `"total":0`)
		var issuesLine map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(lines[1]), &issuesLine))
		assert.Eq(t, "issues", issuesLine["kind"])
	})
}

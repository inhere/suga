package personal

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// TestBuildIssues covers the issue list classification (design 2026-12-11
// suga web, "问题与错误"): every class, the placeholder tool error resolved
// from its tool entry, merged tool rows, counts before merging and ordering.
func TestBuildIssues(t *testing.T) {
	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	ev := func(id int64, turn, kind, name, status string) store.Event {
		return store.Event{ID: id, SessionID: "s1", TurnID: turn, Kind: kind, Name: name,
			Status: status, StartedAt: at(int(id))}
	}
	find := func(report IssueReport, cat IssueCategory, object string) []Issue {
		var out []Issue
		for _, iss := range report.Issues {
			if iss.Category == cat && (object == "" || iss.Object == object) {
				out = append(out, iss)
			}
		}
		return out
	}
	toolEntry := func(sessionID, callID, content string) store.Entry {
		return store.Entry{SessionID: sessionID, Type: store.EntryTool,
			JSON: rawMessage(t, agentcore.Message{Role: "tool", ToolResult: &agentcore.ToolResult{
				CallID: callID, Name: "shell_exec", Content: content}})}
	}

	t.Run("empty session", func(t *testing.T) {
		report := BuildIssues(nil, nil)
		assert.NotNil(t, report.Issues)
		assert.Len(t, report.Issues, 0)
		assert.NotNil(t, report.Counts)
		assert.Eq(t, 0, len(report.Counts))
		assert.Eq(t, 0, report.Total)
	})

	t.Run("tool failed", func(t *testing.T) {
		placeholder := ev(1, "t1", store.EventTool, "shell_exec", eventError)
		placeholder.Error = issueToolResultPlaceholder
		placeholder.Attrs = map[string]any{"call_id": "c1"}
		direct := ev(2, "t1", store.EventTool, "file_read", eventError)
		direct.Error = "permission denied\nmore detail"
		missing := ev(3, "t1", store.EventTool, "file_write", eventError)
		missing.Error = issueToolResultPlaceholder
		missing.Attrs = map[string]any{"call_id": "c-missing"}

		report := BuildIssues([]store.Event{placeholder, direct, missing},
			[]store.Entry{toolEntry("s1", "c1", "file not found: x\nsecond line")})
		assert.Eq(t, 3, report.Total)
		assert.Eq(t, 3, report.Counts[IssueToolFailed])
		assert.Len(t, report.Issues, 3)

		first := report.Issues[0]
		assert.Eq(t, IssueToolFailed, first.Category)
		assert.Eq(t, "shell_exec", first.Object)
		assert.Eq(t, "file not found: x", first.FirstLine)
		assert.Eq(t, int64(1), first.EventIDs[0])
		assert.Eq(t, 1, first.Count)
		assert.Nil(t, first.ExitCode)
		assert.True(t, first.At.Equal(at(1)))

		assert.Eq(t, "permission denied", report.Issues[1].FirstLine)
		assert.Eq(t, issueToolResultPlaceholder, report.Issues[2].FirstLine) // no entry: the placeholder stays
	})

	t.Run("tool failures merge in one turn", func(t *testing.T) {
		e1 := ev(1, "t1", store.EventTool, "shell_exec", eventError)
		e1.Error = "exit status 1\nout"
		e2 := ev(2, "t1", store.EventTool, "shell_exec", eventError)
		e2.Error = "exit status 1\nother"
		e3 := ev(3, "t1", store.EventTool, "shell_exec", eventError)
		e3.Error = "exit status 2"
		e4 := ev(4, "t2", store.EventTool, "shell_exec", eventError)
		e4.Error = "exit status 1"
		e5 := ev(5, "t1", store.EventTool, "file_read", eventError)
		e5.Error = "exit status 1"

		report := BuildIssues([]store.Event{e1, e2, e3, e4, e5}, nil)
		assert.Eq(t, 5, report.Total)
		assert.Eq(t, 5, report.Counts[IssueToolFailed])
		assert.Len(t, report.Issues, 4)
		merged := report.Issues[0]
		assert.Eq(t, 2, merged.Count)
		assert.Eq(t, 2, len(merged.EventIDs))
		assert.Eq(t, int64(1), merged.EventIDs[0])
		assert.Eq(t, int64(2), merged.EventIDs[1])
		assert.True(t, merged.At.Equal(at(1))) // first occurrence
		// Same first line but another turn, and another tool, stay apart.
		assert.Len(t, find(report, IssueToolFailed, "file_read"), 1)
		otherTurn := 0
		for _, iss := range report.Issues {
			if iss.TurnID == "t2" {
				otherTurn++
			}
		}
		assert.Eq(t, 1, otherTurn)
	})

	t.Run("shell exit", func(t *testing.T) {
		failed := ev(1, "t1", store.EventTool, issueShellTool, eventOK)
		failed.Attrs = map[string]any{"exit_code": float64(1)}
		ok := ev(2, "t1", store.EventTool, issueShellTool, eventOK)
		ok.Attrs = map[string]any{"exit_code": float64(0)}
		notShell := ev(3, "t1", store.EventTool, "file_read", eventOK)
		notShell.Attrs = map[string]any{"exit_code": float64(1)}
		errored := ev(4, "t1", store.EventTool, issueShellTool, eventError)
		errored.Error = "exit status 1"
		errored.Attrs = map[string]any{"exit_code": float64(1)}

		report := BuildIssues([]store.Event{failed, ok, notShell, errored}, nil)
		assert.Eq(t, 2, report.Total)
		assert.Eq(t, 1, report.Counts[IssueShellExit])
		assert.Eq(t, 1, report.Counts[IssueToolFailed])
		shell := find(report, IssueShellExit, issueShellTool)
		assert.Len(t, shell, 1)
		assert.Require(t, assert.NotNil(t, shell[0].ExitCode))
		assert.Eq(t, 1, *shell[0].ExitCode)
		assert.Eq(t, "exit code 1", shell[0].FirstLine)
		// An errored shell call is a tool failure, not the ok-exit subclass.
		assert.Len(t, find(report, IssueToolFailed, issueShellTool), 1)
	})

	t.Run("model failed", func(t *testing.T) {
		first := ev(1, "t1", store.EventModel, "openai", eventError)
		first.Error = "provider boom\ndetail"
		first.Attrs = map[string]any{"model": "gpt-x", "attempt": 1}
		second := ev(2, "t1", store.EventModel, "openai", eventError)
		second.Error = "provider boom\nagain"
		second.Attrs = map[string]any{"model": "gpt-x", "attempt": 2, "fallback": "next, provider_transient"}
		noModelAttr := ev(3, "t1", store.EventModel, "anthropic", eventError)
		noModelAttr.Error = "overloaded"

		report := BuildIssues([]store.Event{first, second, noModelAttr}, nil)
		assert.Eq(t, 3, report.Total)
		assert.Eq(t, 3, report.Counts[IssueModelFailed])
		assert.Len(t, report.Issues, 3) // one row per provider attempt
		assert.Eq(t, IssueModelFailed, report.Issues[0].Category)
		assert.Eq(t, "gpt-x", report.Issues[0].Object)
		assert.Eq(t, 1, report.Issues[0].Attempt)
		assert.False(t, report.Issues[0].Fallback)
		assert.Eq(t, "provider boom", report.Issues[0].FirstLine)
		assert.Eq(t, 2, report.Issues[1].Attempt)
		assert.True(t, report.Issues[1].Fallback)
		assert.Eq(t, "anthropic", report.Issues[2].Object) // provider name when attrs.model is missing
	})

	t.Run("model retry", func(t *testing.T) {
		retry := ev(1, "t1", store.EventModel, "openai", eventOK)
		retry.Attrs = map[string]any{"model": "gpt-x", "attempt": 1, "retries": float64(2),
			"retry_wait_ms": float64(1500), "retry_reason": "network error"}
		plain := ev(2, "t1", store.EventModel, "openai", eventOK)
		plain.Attrs = map[string]any{"model": "gpt-x", "retries": float64(0)}
		// A failed attempt that was retried reports both classes.
		failedRetry := ev(3, "t1", store.EventModel, "openai", eventError)
		failedRetry.Error = "rate limited"
		failedRetry.Attrs = map[string]any{"model": "gpt-x", "attempt": 2, "retries": float64(3),
			"retry_wait_ms": float64(2000), "retry_reason": "rate limit"}

		report := BuildIssues([]store.Event{retry, plain, failedRetry}, nil)
		assert.Eq(t, 1, report.Counts[IssueModelFailed])
		assert.Eq(t, 2, report.Counts[IssueModelRetry])
		assert.Eq(t, 3, report.Total)
		retries := find(report, IssueModelRetry, "gpt-x")
		assert.Len(t, retries, 2)
		r := retries[0]
		assert.Eq(t, "retries=2", r.FirstLine)
		assert.Eq(t, int64(1500), r.RetryWaitMs)
		assert.Eq(t, "network error", r.RetryReason)
		assert.Eq(t, 1, r.Count)
		assert.Len(t, r.EventIDs, 1)
		assert.Eq(t, "rate limit", retries[1].RetryReason)
	})

	t.Run("denial", func(t *testing.T) {
		d1 := ev(1, "t1", store.EventDenial, "file_write", eventDenied)
		d1.Error = "denied by rule\nsecond line"
		d2 := ev(2, "t1", store.EventDenial, "file_write", eventDenied)
		d2.Error = "denied by rule\nagain"
		d3 := ev(3, "t1", store.EventDenial, "shell_exec", eventDenied)
		d3.Error = "denied by rule\nsecond line"

		report := BuildIssues([]store.Event{d1, d2, d3}, nil)
		assert.Eq(t, 3, report.Total)
		assert.Eq(t, 3, report.Counts[IssueDenial])
		assert.Len(t, report.Issues, 2)
		assert.Eq(t, IssueDenial, report.Issues[0].Category)
		assert.Eq(t, "file_write", report.Issues[0].Object)
		assert.Eq(t, "denied by rule", report.Issues[0].FirstLine)
		assert.Eq(t, 2, report.Issues[0].Count)
		assert.Eq(t, 2, len(report.Issues[0].EventIDs))
		assert.Eq(t, "shell_exec", report.Issues[1].Object)
	})

	t.Run("interrupted", func(t *testing.T) {
		tool := ev(1, "t1", store.EventToolInterrupted, "shell_exec", "interrupted")
		tool.Attrs = map[string]any{"call_id": "c1"}
		turnCancelled := ev(2, "t2", store.EventTurn, "turn", "cancelled")
		turnCancelled.Attrs = map[string]any{"stop_reason": "cancelled"}
		turnError := ev(3, "t3", store.EventTurn, "turn", "error")
		turnError.Error = "model failed\nmore"
		turnFailed := ev(4, "t4", store.EventTurn, "turn", "failed") // stored run state of a failed turn
		turnFailed.Attrs = map[string]any{"stop_reason": "run_failed"}
		turnCanceled := ev(5, "t5", store.EventTurn, "turn", "canceled") // stored run state of a cancelled turn
		turnCanceled.Attrs = map[string]any{"stop_reason": "cancelled"}
		completed := ev(6, "t6", store.EventTurn, "turn", "completed")

		report := BuildIssues([]store.Event{tool, turnCancelled, turnError, turnFailed, turnCanceled, completed}, nil)
		assert.Eq(t, 5, report.Total)
		assert.Eq(t, 5, report.Counts[IssueInterrupted])
		assert.Len(t, report.Issues, 5)

		assert.Eq(t, IssueInterrupted, report.Issues[0].Category)
		assert.Eq(t, "shell_exec", report.Issues[0].Object)
		assert.Eq(t, "interrupted", report.Issues[0].FirstLine)
		assert.Eq(t, "turn", report.Issues[1].Object)
		assert.Eq(t, "cancelled", report.Issues[1].FirstLine)
		assert.Eq(t, "model failed", report.Issues[2].FirstLine)
		assert.Eq(t, "run_failed", report.Issues[3].FirstLine)
		assert.Eq(t, "cancelled", report.Issues[4].FirstLine)
	})

	t.Run("other event errors", func(t *testing.T) {
		compact := ev(1, "t1", store.EventCompaction, "compact", eventError)
		compact.Error = "compact failed\ndetail"
		hook := ev(2, "t1", store.EventHook, "pre_tool_use", eventError)
		hook.Error = "hook failed"
		unnamed := ev(3, "t1", "custom", "", eventError)
		unnamed.Error = "custom failed"
		okHook := ev(4, "t1", store.EventHook, "post_tool_use", eventOK)
		okHook.Error = "not an error status"

		report := BuildIssues([]store.Event{compact, hook, unnamed, okHook}, nil)
		assert.Eq(t, 3, report.Total)
		assert.Eq(t, 3, report.Counts[IssueOther])
		assert.Len(t, report.Issues, 3)
		assert.Eq(t, "compaction/compact", report.Issues[0].Object)
		assert.Eq(t, "compact failed", report.Issues[0].FirstLine)
		assert.Eq(t, "hook/pre_tool_use", report.Issues[1].Object)
		assert.Eq(t, "custom", report.Issues[2].Object)
	})

	t.Run("counts and total", func(t *testing.T) {
		toolErr := ev(1, "t1", store.EventTool, "file_read", eventError)
		toolErr.Error = "denied file"
		shell := ev(2, "t1", store.EventTool, issueShellTool, eventOK)
		shell.Attrs = map[string]any{"exit_code": 2}
		modelErr := ev(3, "t1", store.EventModel, "openai", eventError)
		modelErr.Error = "boom"
		modelErr.Attrs = map[string]any{"model": "gpt-x", "retries": 1, "retry_wait_ms": 100}
		denial := ev(4, "t1", store.EventDenial, "file_write", eventDenied)
		denial.Error = "denied"
		interrupted := ev(5, "t1", store.EventTurn, "turn", "cancelled")
		hook := ev(6, "t1", store.EventHook, "pre_tool_use", eventError)
		hook.Error = "hook error"
		modelErr2 := ev(7, "t1", store.EventModel, "openai", eventError) // same error, second attempt
		modelErr2.Error = "boom"
		modelErr2.Attrs = map[string]any{"model": "gpt-x", "attempt": 2}

		report := BuildIssues([]store.Event{toolErr, shell, modelErr, denial, interrupted, hook, modelErr2}, nil)
		want := map[IssueCategory]int{
			IssueToolFailed:  1,
			IssueShellExit:   1,
			IssueModelFailed: 2,
			IssueModelRetry:  1,
			IssueDenial:      1,
			IssueInterrupted: 1,
			IssueOther:       1,
		}
		assert.Eq(t, len(want), len(report.Counts))
		for cat, n := range want {
			assert.Eq(t, n, report.Counts[cat])
		}
		assert.Eq(t, 8, report.Total)
		// Models are never merged: one row per provider attempt.
		assert.Len(t, find(report, IssueModelFailed, "gpt-x"), 2)
	})
}

// TestLoadIssues covers loading the issue list from a real store: placeholder
// errors resolved from tool entries, moved tool bodies restored, sub-agent
// sessions included only with withAgents and keeping their own session id.
func TestLoadIssues(t *testing.T) {
	ctx := context.Background()
	dbPath := newStorePath(t)
	repo, err := store.Open(dbPath, store.WithToolBodyInlineBytes(64))
	assert.Require(t, assert.NoErr(t, err))
	defer repo.Close()

	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for id, meta := range map[string]map[string]any{
		"parent":    nil,
		"child":     {store.MetaKind: store.KindAgent, store.MetaParentSession: "parent"},
		"unrelated": nil,
	} {
		assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: id, Meta: meta}))
	}
	// A tool result body far above the 64-byte threshold moves into the
	// session file; LoadIssues must see its content, not the stub.
	parentContent := "first parent line\n" + strings.Repeat("body ", 40)
	childContent := "child tool failed\n" + strings.Repeat("detail ", 20)
	for _, item := range []struct {
		sessionID, callID, content string
		started                    time.Time
	}{
		{"parent", "c-parent", parentContent, base},
		{"child", "c-child", childContent, base.Add(time.Minute)},
	} {
		_, err := repo.AppendEntries(ctx, item.sessionID, store.NewEntry{TurnID: "t1", Type: store.EntryTool,
			JSON: mustMessageJSON(t, agentcore.Message{Role: "tool", ToolResult: &agentcore.ToolResult{
				CallID: item.callID, Name: "shell_exec", Content: item.content}})})
		assert.Require(t, assert.NoErr(t, err))
		_, err = repo.AppendEvent(ctx, store.Event{SessionID: item.sessionID, TurnID: "t1", Kind: store.EventTool,
			Name: "shell_exec", Status: eventError, Error: issueToolResultPlaceholder, StartedAt: item.started,
			Attrs: map[string]any{"call_id": item.callID}})
		assert.Require(t, assert.NoErr(t, err))
	}
	// The moved tool body is really a stub on disk, so the resolution proves
	// ListEntries restored it.
	stubs, err := repo.ListEntries(ctx, "parent", store.EntryFilter{
		Types: []string{store.EntryTool}, NoHydrate: true})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Len(t, stubs, 1))
	assert.True(t, stubs[0].Stub())

	// An unrelated session's failure must never leak in.
	_, err = repo.AppendEvent(ctx, store.Event{SessionID: "unrelated", TurnID: "t1", Kind: store.EventTool,
		Name: "file_read", Status: eventError, Error: "not ours", StartedAt: base})
	assert.Require(t, assert.NoErr(t, err))
	// A parent model error and a child turn failure round out the report.
	_, err = repo.AppendEvent(ctx, store.Event{SessionID: "parent", TurnID: "t1", Kind: store.EventModel,
		Name: "openai", Status: eventError, Error: "parent model boom", StartedAt: base.Add(2 * time.Minute),
		Attrs: map[string]any{"model": "gpt-x", "attempt": 1}})
	assert.Require(t, assert.NoErr(t, err))
	_, err = repo.AppendEvent(ctx, store.Event{SessionID: "child", TurnID: "t1", Kind: store.EventTurn,
		Name: "turn", Status: "failed", StartedAt: base.Add(3 * time.Minute),
		Attrs: map[string]any{"stop_reason": "run_failed"}})
	assert.Require(t, assert.NoErr(t, err))

	t.Run("own session only", func(t *testing.T) {
		report, err := LoadIssues(ctx, repo, "parent", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 2, report.Total)
		assert.Eq(t, 1, report.Counts[IssueToolFailed])
		assert.Eq(t, 1, report.Counts[IssueModelFailed])
		assert.Len(t, report.Issues, 2)
		assert.Eq(t, "first parent line", report.Issues[0].FirstLine)
		assert.Eq(t, "parent", report.Issues[0].SessionID)
		assert.Eq(t, "parent model boom", report.Issues[1].FirstLine)
	})

	t.Run("with agents", func(t *testing.T) {
		report, err := LoadIssues(ctx, repo, "parent", true)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 4, report.Total)
		assert.Eq(t, 2, report.Counts[IssueToolFailed])
		assert.Eq(t, 1, report.Counts[IssueModelFailed])
		assert.Eq(t, 1, report.Counts[IssueInterrupted])
		assert.Len(t, report.Issues, 4)
		var childTool, childTurn *Issue
		for i := range report.Issues {
			iss := &report.Issues[i]
			if iss.SessionID != "child" {
				continue
			}
			switch iss.Category {
			case IssueToolFailed:
				childTool = iss
			case IssueInterrupted:
				childTurn = iss
			}
		}
		assert.Require(t, assert.NotNil(t, childTool))
		assert.Eq(t, "child tool failed", childTool.FirstLine)
		assert.Require(t, assert.NotNil(t, childTurn))
		assert.Eq(t, "run_failed", childTurn.FirstLine)
	})

	t.Run("unknown session", func(t *testing.T) {
		_, err := LoadIssues(ctx, repo, "missing", false)
		assert.Require(t, assert.Err(t, err))
		assert.True(t, errors.Is(err, store.ErrSessionNotFound))
	})
}

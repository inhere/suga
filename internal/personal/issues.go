package personal

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// IssueCategory names one class of the session issue list (design 2026-12-11
// suga web, "问题与错误"): the seven classes of the issue table.
type IssueCategory string

// The issue classes, in the design table order.
const (
	IssueToolFailed  IssueCategory = "tool_failed" // tool event status=error
	IssueShellExit   IssueCategory = "shell_exit"  // shell tool event status=ok with exit_code != 0
	IssueModelFailed IssueCategory = "model_failed"
	IssueModelRetry  IssueCategory = "model_retry"
	IssueDenial      IssueCategory = "denial"
	IssueInterrupted IssueCategory = "interrupted"
	IssueOther       IssueCategory = "other"
)

// issueShellTool is the shell tool whose non-zero exit code is its own issue
// class (same tool name AnalyzeTrace counts as ShellRuns).
const issueShellTool = "shell_exec"

// issueToolResultPlaceholder is the generic error Observe writes on a tool
// event whose result was an error result: the real first line is in the tool
// entry the call produced (see issueToolFirstLine).
const issueToolResultPlaceholder = "tool reported an error result"

// Issue is one row of the session issue list. Rows of the same tool with the
// same error first line in one turn are merged: EventIDs keeps every merged
// event and Count is its length. Other rows keep one event each.
type Issue struct {
	Category    IssueCategory `json:"category"`
	SessionID   string        `json:"session_id,omitempty"`
	TurnID      string        `json:"turn_id,omitempty"`
	EventIDs    []int64       `json:"event_ids,omitempty"`
	Count       int           `json:"count"`
	Object      string        `json:"object,omitempty"` // tool name, model name, turn, or kind/name
	FirstLine   string        `json:"first_line,omitempty"`
	ExitCode    *int          `json:"exit_code,omitempty"`
	Attempt     int           `json:"attempt,omitempty"`
	Fallback    bool          `json:"fallback,omitempty"`
	RetryWaitMs int64         `json:"retry_wait_ms,omitempty"`
	RetryReason string        `json:"retry_reason,omitempty"`
	At          time.Time     `json:"at"`
}

// IssueReport is the issue list with its per-class counts before merging and
// the total issue count (the sum of Counts, used by the session header badge).
type IssueReport struct {
	Issues []Issue               `json:"issues"`
	Counts map[IssueCategory]int `json:"counts"`
	Total  int                   `json:"total"`
}

// issueKey is the merge key of tool issues: the same tool with the same error
// first line in one turn of one session is one row with Count > 1.
type issueKey struct {
	category          IssueCategory
	sessionID, turnID string
	object, firstLine string
}

// toolResultKey identifies a tool result entry: by session and call id first,
// with a session-less fallback for entries built without their session.
type toolResultKey struct {
	sessionID, callID string
}

// BuildIssues classifies a session's events into the issue list of the design
// table. entries supplies the tool entries whose result first line resolves a
// placeholder tool error; moved bodies must already be restored (ListEntries
// does so, see LoadIssues).
//
// The first line of an error is used as recorded except for the generic
// "tool reported an error result" text: there the first line of the tool
// entry's result content is shown instead. A model retry row carries its retry
// count in FirstLine as "retries=N" (the row has no other field for it).
func BuildIssues(events []store.Event, entries []store.Entry) IssueReport {
	results := indexToolResults(entries)
	report := IssueReport{Issues: make([]Issue, 0), Counts: make(map[IssueCategory]int)}
	merged := make(map[issueKey]int, len(events))
	add := func(cat IssueCategory, merge bool, issue Issue, eventID int64) {
		report.Counts[cat]++
		issue.Count = 1
		issue.EventIDs = []int64{eventID}
		if merge {
			key := issueKey{category: cat, sessionID: issue.SessionID, turnID: issue.TurnID,
				object: issue.Object, firstLine: issue.FirstLine}
			if idx, ok := merged[key]; ok {
				report.Issues[idx].EventIDs = append(report.Issues[idx].EventIDs, eventID)
				report.Issues[idx].Count = len(report.Issues[idx].EventIDs)
				return
			}
			merged[key] = len(report.Issues)
		}
		report.Issues = append(report.Issues, issue)
	}

	for _, e := range events {
		base := Issue{SessionID: e.SessionID, TurnID: e.TurnID, At: e.StartedAt}
		switch e.Kind {
		case store.EventTool:
			if e.Status == eventError {
				issue := base
				issue.Category = IssueToolFailed
				issue.Object = e.Name
				issue.FirstLine = issueToolFirstLine(e, results)
				add(IssueToolFailed, true, issue, e.ID)
				continue
			}
			// A shell tool whose command exited non-zero while the call itself
			// succeeded is the shell_exit subclass of tool failures.
			if e.Name == issueShellTool && e.Status == eventOK {
				if code, ok := issueExitCode(e.Attrs); ok && code != 0 {
					issue := base
					issue.Category = IssueShellExit
					issue.Object = e.Name
					issue.ExitCode = &code
					issue.FirstLine = firstLine(e.Error)
					if issue.FirstLine == "" {
						issue.FirstLine = fmt.Sprintf("exit code %d", code)
					}
					add(IssueShellExit, true, issue, e.ID)
				}
			}
		case store.EventModel:
			if e.Status == eventError {
				issue := base
				issue.Category = IssueModelFailed
				issue.Object = issueModelName(e)
				issue.Attempt = attrInt(e.Attrs["attempt"])
				issue.Fallback = issueFallback(e.Attrs["fallback"])
				issue.FirstLine = firstLine(e.Error)
				add(IssueModelFailed, false, issue, e.ID)
			}
			if retries := attrInt(e.Attrs["retries"]); retries > 0 {
				issue := base
				issue.Category = IssueModelRetry
				issue.Object = issueModelName(e)
				issue.FirstLine = fmt.Sprintf("retries=%d", retries)
				issue.RetryWaitMs = int64(attrInt(e.Attrs["retry_wait_ms"]))
				issue.RetryReason = attrString(e.Attrs["retry_reason"])
				add(IssueModelRetry, false, issue, e.ID)
			}
		case store.EventDenial:
			issue := base
			issue.Category = IssueDenial
			issue.Object = e.Name
			issue.FirstLine = firstLine(e.Error)
			add(IssueDenial, true, issue, e.ID)
		case store.EventToolInterrupted:
			issue := base
			issue.Category = IssueInterrupted
			issue.Object = e.Name
			issue.FirstLine = issueInterruptedReason(e)
			add(IssueInterrupted, true, issue, e.ID)
		case store.EventTurn:
			if !issueTurnInterrupted(e.Status) {
				continue
			}
			issue := base
			issue.Category = IssueInterrupted
			issue.Object = issueTurnObject(e)
			issue.FirstLine = issueInterruptedReason(e)
			add(IssueInterrupted, true, issue, e.ID)
		default:
			if e.Status != eventError {
				continue
			}
			issue := base
			issue.Category = IssueOther
			issue.Object = e.Kind
			if e.Name != "" {
				issue.Object = e.Kind + "/" + e.Name
			}
			issue.FirstLine = firstLine(e.Error)
			add(IssueOther, false, issue, e.ID)
		}
	}
	// Default order is by time; merged rows keep the time of their first event.
	sort.SliceStable(report.Issues, func(i, j int) bool {
		a, b := report.Issues[i], report.Issues[j]
		if !a.At.Equal(b.At) {
			return a.At.Before(b.At)
		}
		return a.EventIDs[0] < b.EventIDs[0]
	})
	for _, n := range report.Counts {
		report.Total += n
	}
	return report
}

// issueModelName is the model a model event ran on; older records without the
// model attr fall back to the provider name.
func issueModelName(e store.Event) string {
	if model := attrString(e.Attrs["model"]); model != "" {
		return model
	}
	return e.Name
}

// issueFallback reports whether the pool fell back to another model after this
// attempt's failure (observe records the decision as a string).
func issueFallback(v any) bool {
	switch x := v.(type) {
	case string:
		return x != ""
	case bool:
		return x
	}
	return false
}

// issueTurnObject names the turn a turn event belongs to; its name is "turn"
// and older records may carry no name.
func issueTurnObject(e store.Event) string {
	if e.Name != "" {
		return e.Name
	}
	if e.Kind != "" {
		return e.Kind
	}
	return "turn"
}

// issueTurnInterrupted reports whether a turn event records a failed or
// cancelled turn. The design names statuses cancelled and error; the runner
// stores the lower-cased run state, where a cancelled run reads "canceled" and
// a failed one "failed", so both spellings count.
func issueTurnInterrupted(status string) bool {
	switch strings.ToLower(status) {
	case "cancelled", "canceled", "failed", "error":
		return true
	}
	return false
}

// issueInterruptedReason is why an interrupted tool call or turn stopped: the
// error first line, then the recorded stop_reason (turn events keep it in
// attrs), then the status itself.
func issueInterruptedReason(e store.Event) string {
	if line := firstLine(e.Error); line != "" {
		return line
	}
	if reason := attrString(e.Attrs["stop_reason"]); reason != "" {
		return reason
	}
	return e.Status
}

// issueExitCode reads attrs.exit_code when present and numeric.
func issueExitCode(attrs map[string]any) (int, bool) {
	v, ok := attrs["exit_code"]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	}
	return 0, false
}

// issueToolFirstLine resolves the shown first line of an errored tool event.
// Tool results that came back as errors are stored with the generic placeholder
// text on the event; the real message is the first line of the tool entry whose
// ToolResult.CallID matches attrs.call_id. Every other error is shown as stored.
func issueToolFirstLine(e store.Event, results map[toolResultKey]string) string {
	if strings.TrimSpace(e.Error) == issueToolResultPlaceholder {
		if callID := attrString(e.Attrs["call_id"]); callID != "" {
			if line, ok := results[toolResultKey{sessionID: e.SessionID, callID: callID}]; ok {
				return line
			}
			if line, ok := results[toolResultKey{callID: callID}]; ok {
				return line
			}
		}
	}
	return firstLine(e.Error)
}

// indexToolResults maps the call id of every tool result entry to the first
// line of its result content. Session-qualified keys keep two sessions using
// the same call id apart; the session-less key is the fallback for entries
// built without their session (tests, callers holding only the entries).
func indexToolResults(entries []store.Entry) map[toolResultKey]string {
	out := map[toolResultKey]string{}
	for _, e := range entries {
		if e.Type != store.EntryTool {
			continue
		}
		var m agentcore.Message
		if json.Unmarshal(e.JSON, &m) != nil || m.ToolResult == nil || m.ToolResult.CallID == "" {
			continue
		}
		line := firstLine(m.ToolResult.Content)
		if line == "" {
			continue
		}
		if e.SessionID != "" {
			out[toolResultKey{sessionID: e.SessionID, callID: m.ToolResult.CallID}] = line
		}
		plain := toolResultKey{callID: m.ToolResult.CallID}
		if _, exists := out[plain]; !exists {
			out[plain] = line
		}
	}
	return out
}

// LoadIssues loads a session's issues from the store. With withAgents the
// events and tool entries of its sub-agent sessions (sessions whose meta
// parent_session_id is sessionID) are included too, and their issues keep the
// child's session id. Only tool entries are read: only they resolve a
// placeholder tool error, and ListEntries restores their moved bodies first.
func LoadIssues(ctx context.Context, repo *store.Store, sessionID string, withAgents bool) (IssueReport, error) {
	if _, err := repo.GetSession(ctx, sessionID); err != nil {
		return IssueReport{}, fmt.Errorf("issues session %q: %w", sessionID, err)
	}
	events, err := repo.ListEvents(ctx, store.EventFilter{SessionID: sessionID, WithAgents: withAgents})
	if err != nil {
		return IssueReport{}, err
	}
	toolTypes := []string{store.EntryTool}
	entries, err := repo.ListEntries(ctx, sessionID, store.EntryFilter{Types: toolTypes})
	if err != nil {
		return IssueReport{}, err
	}
	if withAgents {
		sessions, err := repo.ListSessions(ctx)
		if err != nil {
			return IssueReport{}, err
		}
		for _, sess := range sessions {
			if sess.ID == sessionID || store.ParentSession(sess) != sessionID {
				continue
			}
			childEntries, err := repo.ListEntries(ctx, sess.ID, store.EntryFilter{Types: toolTypes})
			if err != nil {
				return IssueReport{}, err
			}
			entries = append(entries, childEntries...)
		}
	}
	return BuildIssues(events, entries), nil
}

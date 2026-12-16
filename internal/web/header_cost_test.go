package web

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// TestSessionHeaderIssueCountLargeSession measures the cost of the header's
// issue_count (personal.LoadIssues over every event and tool entry) on a large
// synthetic session: 600 turns, 7200 events, 1800 tool entries. It asserts the
// count is right and logs the time; the cost is a report item, not a limit.
func TestSessionHeaderIssueCountLargeSession(t *testing.T) {
	const turns = 600
	ctx := context.Background()
	now := time.Now().UTC()
	dbPath := filepath.Join(t.TempDir(), "sessions.db")
	rw, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, rw.CreateSession(ctx, store.Session{ID: "big", Title: "big", Cwd: "/w", Status: store.SessionOpen, CreatedAt: now, UpdatedAt: now})))

	wantIssues := 0
	for i := 0; i < turns; i++ {
		turn := fmt.Sprintf("turn-%04d", i)
		assert.Require(t, assert.NoErr(t, rw.CreateTurn(ctx, store.Turn{ID: turn, SessionID: "big", Status: store.TurnCompleted, StartedAt: now, EndedAt: now})))
		at := now.Add(time.Duration(i) * time.Second)
		events := []store.Event{
			{SessionID: "big", TurnID: turn, Kind: store.EventTurn, Name: "turn", Status: "completed", StartedAt: at},
			{SessionID: "big", TurnID: turn, Kind: store.EventModel, Name: "m", Status: "ok", StartedAt: at, InputTokens: 100, OutputTokens: 10},
		}
		for k := 0; k < 3; k++ {
			call := fmt.Sprintf("call-%04d-%d", i, k)
			status := "ok"
			if k == 0 && i%20 == 0 {
				status = "error" // one tool failure in every 20th turn
				wantIssues++
			}
			events = append(events, store.Event{SessionID: "big", TurnID: turn, Kind: store.EventTool, Name: "read_file", Status: status, StartedAt: at,
				Error: map[bool]string{true: "tool reported an error result", false: ""}[status == "error"], Attrs: map[string]any{"call_id": call}})
		}
		for _, e := range events {
			_, err := rw.AppendEvent(ctx, e)
			assert.Require(t, assert.NoErr(t, err))
		}
		// Pad to 12 events per turn with cheap ok events.
		for k := 0; k < 7; k++ {
			_, err := rw.AppendEvent(ctx, store.Event{SessionID: "big", TurnID: turn, Kind: store.EventContext, Name: "ctx", Status: "ok", StartedAt: at})
			assert.Require(t, assert.NoErr(t, err))
		}
		var entries []store.NewEntry
		for k := 0; k < 3; k++ {
			call := fmt.Sprintf("call-%04d-%d", i, k)
			msg, _ := json.Marshal(agentcore.Message{Role: "tool", Content: "result",
				ToolResult: &agentcore.ToolResult{CallID: call, Name: "read_file", Content: "result"}})
			entries = append(entries, store.NewEntry{TurnID: turn, Type: store.EntryTool, JSON: msg, CreatedAt: at})
		}
		_, err := rw.AppendEntries(ctx, "big", entries...)
		assert.Require(t, assert.NoErr(t, err))
	}
	assert.Require(t, assert.NoErr(t, rw.Close()))

	ts := startAPIServer(t, Deps{OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(dbPath) }})
	start := time.Now()
	resp := getAPI(t, ts, "/api/sessions/big")
	took := time.Since(start)
	assert.Require(t, assert.Eq(t, 200, resp.status), string(resp.body))
	hdr := decodeJSON[sessionHeaderDTO](t, resp.body)
	assert.Eq(t, turns, hdr.Turns)
	assert.Eq(t, wantIssues, hdr.IssueCount)
	t.Logf("GET /api/sessions/big: %d turns, %d events, issue_count=%d, %s", turns, turns*12, hdr.IssueCount, took)
}

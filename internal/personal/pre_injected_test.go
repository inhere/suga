package personal

import (
	"encoding/json"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// userEntries returns the stored user messages of a turn, oldest first.
func userEntries(t *testing.T, repo *store.Store, sid, turnID string) []agentcore.Message {
	t.Helper()
	entries, err := repo.ListEntries(t.Context(), sid, store.EntryFilter{TurnID: turnID, Types: []string{store.EntryUser}})
	assert.Require(t, assert.NoErr(t, err))
	var out []agentcore.Message
	for _, e := range entries {
		var m agentcore.Message
		assert.Require(t, assert.NoErr(t, json.Unmarshal(e.JSON, &m)))
		out = append(out, m)
	}
	return out
}

// TestRunPreInjected: messages no person typed that ride with the person's line
// are stored as injected entries in front of it (suga-c6v2); the turn's request
// stays the typed text.
func TestRunPreInjected(t *testing.T) {
	newRunner := func(t *testing.T) (*Runner, *reqProv, *store.Store) {
		repo := openObserveRepo(t)
		prov := &reqProv{}
		runner, err := New(Config{Repository: repo, Provider: prov, Model: "m", ProviderName: "p"})
		assert.Require(t, assert.NoErr(t, err))
		return runner, prov, repo
	}
	ext := Steer{ID: "k1", Text: "[来自 gofer] 先看日志", Source: "send:gofer"}
	held := Steer{Text: "[来自会话 suga-k7（ab12）的消息] 你好", Source: SteerSourceHeld}

	t.Run("mixed turn: external part injected, typed part is the request", func(t *testing.T) {
		runner, prov, repo := newRunner(t)
		res, err := runner.Run(t.Context(), RunRequest{
			SessionID: "pre-session-1", CreateIfMissing: true, Prompt: "只改 README",
			PreInjected: []Steer{held, ext},
		})
		assert.Require(t, assert.NoErr(t, err))
		msgs := userEntries(t, repo, "pre-session-1", res.TurnID)
		assert.Require(t, assert.Len(t, msgs, 3))
		assert.Eq(t, held.Text, msgs[0].Content)
		assert.Eq(t, ext.Text, msgs[1].Content)
		for _, m := range msgs[:2] {
			assert.Eq(t, true, m.Metadata[metaInjected])
			assert.True(t, isInjectedItem(m))
		}
		assert.Eq(t, "send:gofer", msgs[1].Metadata[metaSteerSource])
		assert.Eq(t, "只改 README", msgs[2].Content)
		assert.Nil(t, msgs[2].Metadata[metaInjected])

		// The person's request is the typed text only.
		assert.Eq(t, "只改 README", runner.LatestTypedRequest(t.Context(), "pre-session-1"))

		// Rewind sees a user turn whose request is the typed text.
		classes, _, err := runner.classifyTurns(t.Context(), "pre-session-1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, classes, 1))
		assert.NoErr(t, classes[0].err)
		assert.Eq(t, "只改 README", classes[0].Summary)

		// The model reads them in front of the request, labels intact.
		var seen []string
		for _, m := range prov.reqs[0].Messages {
			if m.Role == "user" {
				seen = append(seen, m.Content)
			}
		}
		assert.Eq(t, []string{held.Text, ext.Text, "只改 README"}, seen)
	})

	t.Run("a later turn replays them in place", func(t *testing.T) {
		runner, prov, _ := newRunner(t)
		_, err := runner.Run(t.Context(), RunRequest{SessionID: "pre-session-2", CreateIfMissing: true, Prompt: "第一句", PreInjected: []Steer{ext}})
		assert.Require(t, assert.NoErr(t, err))
		_, err = runner.Run(t.Context(), RunRequest{SessionID: "pre-session-2", Prompt: "第二句"})
		assert.Require(t, assert.NoErr(t, err))
		var seen []string
		for _, m := range prov.reqs[len(prov.reqs)-1].Messages {
			if m.Role == "user" {
				seen = append(seen, m.Content)
			}
		}
		assert.Eq(t, []string{ext.Text, "第一句", "第二句"}, seen)
		assert.Eq(t, "第二句", runner.LatestTypedRequest(t.Context(), "pre-session-2"))
	})

	t.Run("only external: whole turn injected as before", func(t *testing.T) {
		runner, _, repo := newRunner(t)
		first, err := runner.Run(t.Context(), RunRequest{SessionID: "pre-session-3", CreateIfMissing: true, Prompt: "typed request"})
		assert.Require(t, assert.NoErr(t, err))
		res, err := runner.Run(t.Context(), RunRequest{SessionID: "pre-session-3", Prompt: ext.Text, Injected: true})
		assert.Require(t, assert.NoErr(t, err))
		msgs := userEntries(t, repo, "pre-session-3", res.TurnID)
		assert.Require(t, assert.Len(t, msgs, 1))
		assert.Eq(t, true, msgs[0].Metadata[metaInjected])
		assert.NotEq(t, first.TurnID, res.TurnID)
		assert.Eq(t, "typed request", runner.LatestTypedRequest(t.Context(), "pre-session-3"))
	})

	t.Run("no external part: stored as it always was", func(t *testing.T) {
		runner, _, repo := newRunner(t)
		res, err := runner.Run(t.Context(), RunRequest{SessionID: "pre-session-4", CreateIfMissing: true, Prompt: "plain"})
		assert.Require(t, assert.NoErr(t, err))
		msgs := userEntries(t, repo, "pre-session-4", res.TurnID)
		assert.Require(t, assert.Len(t, msgs, 1))
		assert.Eq(t, "plain", msgs[0].Content)
	})
}

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

const timelineFakeKey = "sk-FAKEKEY1234567890"

func TestInspectTimeline(t *testing.T) {
	t.Setenv("SUGA_HOME", shortCLIHome(t))
	dbPath, err := appconfig.ResolveCoreStorePath()
	assert.NoErr(t, err)
	repo, err := store.Open(dbPath)
	assert.NoErr(t, err)
	ctx := context.Background()
	assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "tl-s1", Status: store.SessionOpen}))
	assert.NoErr(t, repo.CreateTurn(ctx, store.Turn{ID: "t1", SessionID: "tl-s1"}))
	assert.NoErr(t, repo.UpdateTurn(ctx, store.Turn{ID: "t1", Status: store.TurnCompleted}))
	add := func(typ, role, text string) {
		raw, err := json.Marshal(agentcore.Message{Role: role, Content: text})
		assert.Require(t, assert.NoErr(t, err))
		_, err = repo.AppendEntries(ctx, "tl-s1", store.NewEntry{TurnID: "t1", Type: typ, JSON: raw})
		assert.Require(t, assert.NoErr(t, err))
	}
	add(store.EntryUser, "user", "please set api_key="+timelineFakeKey+" now")
	add(store.EntryAssistant, "assistant", "done, token="+timelineFakeKey)
	assert.NoErr(t, repo.Close())

	run := func(args ...string) (string, error) {
		var stdout, stderr bytes.Buffer
		err := newCLI(ctx, strings.NewReader(""), &stdout, &stderr).RunWithArgs(append([]string{"inspect", "timeline"}, args...))
		return stdout.String(), err
	}
	t.Run("text", func(t *testing.T) {
		out, err := run("tl-s1")
		assert.NoErr(t, err)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		assert.Require(t, assert.Eq(t, 2, len(lines)))
		assert.True(t, strings.HasPrefix(lines[0], "tl-s1/1  "))
		assert.StrContains(t, lines[0], "  request  please set")
		assert.StrContains(t, lines[1], "  reply  done")
		assert.NotContains(t, out, timelineFakeKey)
	})
	t.Run("json", func(t *testing.T) {
		out, err := run("tl-s1", "--json")
		assert.NoErr(t, err)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		assert.Require(t, assert.Eq(t, 2, len(lines)))
		var row map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(lines[0]), &row))
		for _, k := range []string{"at", "turn", "kind", "text", "ref"} {
			_, ok := row[k]
			assert.True(t, ok)
		}
		assert.Eq(t, "request", row["kind"])
		assert.Eq(t, "t1", row["turn"])
		assert.NotContains(t, out, timelineFakeKey)
	})
	t.Run("limit", func(t *testing.T) {
		out, err := run("tl-s1", "--limit", "1")
		assert.NoErr(t, err)
		assert.Eq(t, 1, len(strings.Split(strings.TrimSpace(out), "\n")))
		assert.StrContains(t, out, "  reply  ")
	})
	t.Run("kinds", func(t *testing.T) {
		out, err := run("tl-s1", "--kinds", "request")
		assert.NoErr(t, err)
		assert.Eq(t, 1, len(strings.Split(strings.TrimSpace(out), "\n")))
		assert.StrContains(t, out, "  request  ")
	})
	t.Run("unknown kind", func(t *testing.T) {
		_, err := run("tl-s1", "--kinds", "bogus")
		assert.Require(t, assert.NotNil(t, err))
		assert.StrContains(t, err.Error(), `unknown timeline kind "bogus"`)
		assert.StrContains(t, err.Error(), "request, steer, reply, plan, memory, segment")
	})
	t.Run("missing session", func(t *testing.T) {
		_, err := run("nope")
		assert.Require(t, assert.NotNil(t, err))
		assert.StrContains(t, err.Error(), `"nope"`)
	})
}

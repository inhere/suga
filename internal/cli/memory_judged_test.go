package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/memory"
)

// seedJudged stores memory_write events: many old ordinary writes first, then a
// few judge-approved ones (one in a sub-agent session), plus one outside the
// default window. All titles are placeholders.
func seedJudged(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("SUGA_HOME", shortCLIHome(t))
	t.Setenv("SUGA_HOOKS", "off")
	dbPath, err := appconfig.ResolveCoreStorePath()
	assert.NoErr(t, err)
	repo, err := store.Open(dbPath)
	assert.NoErr(t, err)
	defer repo.Close()
	ctx := context.Background()
	now := time.Now()
	assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "jm-1", Status: store.SessionOpen}))
	assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "jm-2", Status: store.SessionOpen}))
	assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "jm-1-child", Status: store.SessionOpen,
		Meta: map[string]any{store.MetaKind: store.KindAgent, store.MetaParentSession: "jm-1"}}))
	write := func(sid string, ago time.Duration, id, title string, judged bool) {
		attrs := map[string]any{"scope": "project:k", "action": "add", "id": id, "backend": "files"}
		if judged {
			attrs["approved_by"] = "judge"
			attrs["title"] = title
		}
		_, err := repo.AppendEvent(ctx, store.Event{SessionID: sid, Kind: memory.EventWrite, Name: "add", Status: "ok",
			StartedAt: now.Add(-ago), Attrs: attrs})
		assert.NoErr(t, err)
	}
	// Older ordinary writes come first and exceed any small --limit.
	for i := 0; i < 5; i++ {
		write("jm-1", 5*time.Hour+time.Duration(i)*time.Minute, fmt.Sprintf("plain-%d", i), "", false)
	}
	write("jm-1", 4*time.Hour, "old-judged", "Old judged", true)
	write("jm-1-child", 3*time.Hour, "child-judged", "Child judged", true)
	write("jm-2", 2*time.Hour, "other-judged", "Other judged", true)
	write("jm-1", 30*time.Minute, "new-plain", "", false) // newest write is ordinary
	write("jm-1", 20*24*time.Hour, "ancient-judged", "Ancient judged", true)
	return ctx
}

func judgedIDs(t *testing.T, out string) []string {
	t.Helper()
	var ids []string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		var row judgedMemoryRow
		assert.NoErr(t, json.Unmarshal(sc.Bytes(), &row), sc.Text())
		ids = append(ids, row.ID)
	}
	return ids
}

func TestMemoryJudgedCommand(t *testing.T) {
	ctx := seedJudged(t)

	t.Run("newest first, window applied, ordinary writes skipped", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged", "--json")
		assert.NoErr(t, err)
		assert.Eq(t, []string{"other-judged", "child-judged", "old-judged"}, judgedIDs(t, out))
	})
	t.Run("limit keeps the newest judged writes even behind older ordinary ones", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged", "--json", "--limit", "1")
		assert.NoErr(t, err)
		assert.Eq(t, []string{"other-judged"}, judgedIDs(t, out))
	})
	t.Run("session includes sub-agent sessions", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged", "--json", "--session", "jm-1")
		assert.NoErr(t, err)
		assert.Eq(t, []string{"child-judged", "old-judged"}, judgedIDs(t, out))
	})
	t.Run("json rows carry the fields", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged", "--json", "--limit", "1")
		assert.NoErr(t, err)
		var row map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(strings.TrimSpace(out)), &row))
		assert.Eq(t, "jm-2", row["session"])
		assert.Eq(t, "project:k", row["scope"])
		assert.Eq(t, "Other judged", row["title"])
		assert.NotEmpty(t, row["time"])
	})
	t.Run("a longer window lists the older one", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged", "--json", "--since", "30d")
		assert.NoErr(t, err)
		assert.Contains(t, judgedIDs(t, out), "ancient-judged")
	})
	t.Run("table output", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "TIME")
		assert.StrContains(t, out, "other-judged")
		assert.StrContains(t, out, "Other judged")
	})
	t.Run("nothing found prints one line", func(t *testing.T) {
		out, err := runCLI(t, ctx, "memory", "judged", "--session", "missing")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "no judge-approved memory writes")
		assert.Eq(t, 1, strings.Count(strings.TrimSpace(out), "\n")+1)
	})
	t.Run("bad arguments are errors", func(t *testing.T) {
		_, err := runCLI(t, ctx, "memory", "judged", "--since", "abc")
		assert.ErrMsgContains(t, err, "invalid --since")
		_, err = runCLI(t, ctx, "memory", "judged", "--limit", "0")
		assert.ErrMsgContains(t, err, "invalid --limit")
		_, err = runCLI(t, ctx, "memory", "judged", "extra")
		assert.ErrMsgContains(t, err, "usage")
	})
}

package chat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestInputHistorySessionScope(t *testing.T) {
	repo := t.TempDir()
	other := t.TempDir()

	// seed writes lines of two sessions plus a legacy line (no session) and
	// another project's line into one history file.
	seed := func(t *testing.T) {
		t.Helper()
		t.Setenv("SUGA_HOME", t.TempDir())
		a, err := newInputHistory(repo, "session", "sess-a", true, 100)
		assert.NoErr(t, err)
		legacy := historyEntry{Workspace: repo, Text: "legacy"}
		a.entries = append(a.entries, legacy)
		assert.NoErr(t, a.add("a1"))
		b, err := newInputHistory(repo, "session", "sess-b", true, 100)
		assert.NoErr(t, err)
		assert.NoErr(t, b.add("b1"))
		o, err := newInputHistory(other, "session", "sess-o", true, 100)
		assert.NoErr(t, err)
		assert.NoErr(t, o.add("o1"))
	}

	t.Run("add records the session id", func(t *testing.T) {
		seed(t)
		h, err := newInputHistory(repo, "session", "sess-a", true, 100)
		assert.NoErr(t, err)
		assert.Eq(t, "sess-a", h.entries[0].Session)
		data, err := os.ReadFile(h.path)
		assert.NoErr(t, err)
		assert.True(t, strings.Contains(string(data), `"session":"sess-a"`))
	})
	t.Run("up/down shows the current session only, search the project", func(t *testing.T) {
		seed(t)
		// A line without session, as old files hold, written by hand.
		h, err := newInputHistory(repo, "session", "sess-a", true, 100)
		assert.NoErr(t, err)
		h.entries = append(h.entries, historyEntry{Workspace: repo, Text: "legacy"})
		assert.Eq(t, []string{"a1"}, h.lines())
		assert.Eq(t, []string{"a1", "b1", "legacy"}, h.searchLines())
		hb, err := newInputHistory(repo, "session", "sess-b", true, 100)
		assert.NoErr(t, err)
		assert.Eq(t, []string{"b1"}, hb.lines())
	})
	t.Run("a resumed session sees its earlier lines", func(t *testing.T) {
		seed(t)
		h, err := newInputHistory(repo, "session", "sess-a", true, 100)
		assert.NoErr(t, err)
		assert.NoErr(t, h.add("a2"))
		assert.Eq(t, []string{"a1", "a2"}, h.lines())
	})
	t.Run("an empty session id matches no line", func(t *testing.T) {
		seed(t)
		h, err := newInputHistory(repo, "session", "", true, 100)
		assert.NoErr(t, err)
		h.entries = append(h.entries, historyEntry{Workspace: repo, Text: "legacy"})
		assert.Eq(t, 0, len(h.lines()))
	})
	t.Run("project and all scopes keep one list for both keys", func(t *testing.T) {
		seed(t)
		p, err := newInputHistory(repo, "project", "sess-a", true, 100)
		assert.NoErr(t, err)
		assert.Eq(t, []string{"a1", "b1"}, p.lines())
		assert.Eq(t, p.lines(), p.searchLines())
		al, err := newInputHistory(repo, "all", "sess-a", true, 100)
		assert.NoErr(t, err)
		assert.Eq(t, []string{"a1", "b1", "o1"}, al.lines())
		assert.Eq(t, al.lines(), al.searchLines())
	})
	t.Run("compaction keeps the session field", func(t *testing.T) {
		t.Setenv("SUGA_HOME", t.TempDir())
		h, err := newInputHistory(repo, "session", "sess-a", true, 5)
		assert.NoErr(t, err)
		for i := 0; i < 12; i++ {
			assert.NoErr(t, h.add(string(rune('a'+i))))
		}
		data, err := os.ReadFile(filepath.Join(filepath.Dir(h.path), "history.jsonl"))
		assert.NoErr(t, err)
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		assert.True(t, len(lines) <= historyTrimLimit(5))
		for _, l := range lines {
			assert.True(t, strings.Contains(l, `"session":"sess-a"`))
		}
		loaded, err := newInputHistory(repo, "session", "sess-a", true, 5)
		assert.NoErr(t, err)
		assert.Eq(t, 5, len(loaded.lines()))
	})
}

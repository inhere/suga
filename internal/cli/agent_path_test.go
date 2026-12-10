package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestAgentPath covers --agent given as a definition file path: start-up line,
// recorded meta, and the resume rules (design 2026-12-09 方案 2b).
func TestAgentPath(t *testing.T) {
	ws := setupAddDirsRun(t)
	setTestProvider(t, addDirsServer(t).URL)
	dir := t.TempDir()
	abs := filepath.Join(dir, "scout.md")
	write := func(body string) {
		assert.NoErr(t, os.WriteFile(abs, []byte("---\nname: scout\n---\n"+body+"\n"), 0o644))
	}
	write("PATH-V1")
	rel, err := filepath.Rel(ws, abs)
	assert.Require(t, assert.NoErr(t, err))
	writeAgentFile(t, ws, "plain", "---\nname: plain\n---\nBODY\n")
	run := func(args ...string) (string, error) {
		_, stderr, err := runAddDirs(t, args...)
		return stderr, err
	}

	t.Run("relative path starts a session and records the path", func(t *testing.T) {
		stderr, err := run("--agent", rel, "--session-id", "agentpath-rel-session")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, stderr, "agent scout (file "+abs+") model ")
		meta, _ := agentSession(t, "agentpath-rel-session")
		assert.Eq(t, "scout", meta["name"])
		assert.Eq(t, "file "+abs, meta["source"])
		assert.Eq(t, abs, meta["path"])
	})
	t.Run("absolute path", func(t *testing.T) {
		stderr, err := run("--agent", abs, "--session-id", "agentpath-abs-session")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, stderr, "agent scout (file "+abs+")")
		meta, _ := agentSession(t, "agentpath-abs-session")
		assert.Eq(t, abs, meta["path"])
	})
	t.Run("a named definition has no path key", func(t *testing.T) {
		_, err := run("--agent", "plain", "--session-id", "agentpath-name-session")
		assert.Require(t, assert.NoErr(t, err))
		meta, _ := agentSession(t, "agentpath-name-session")
		_, has := meta["path"]
		assert.False(t, has)
	})
	t.Run("resume without --agent loads the file again", func(t *testing.T) {
		write("PATH-V2")
		stderr, err := run("--resume", "agentpath-abs-session")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, stderr, "agent scout (file "+abs+")")
		_, updates := agentSession(t, "agentpath-abs-session")
		assert.StrContains(t, updates, "PATH-V2")
	})
	t.Run("the same file written differently is accepted", func(t *testing.T) {
		for _, form := range []string{rel, abs, filepath.Join(dir, ".", "scout.md")} {
			_, err := run("--resume", "agentpath-abs-session", "--agent", form)
			assert.NoErr(t, err)
		}
		_, err := run("--resume", "agentpath-rel-session", "--agent", abs)
		assert.NoErr(t, err)
	})
	t.Run("a name and a path are different agents", func(t *testing.T) {
		_, err := run("--resume", "agentpath-abs-session", "--agent", "scout")
		assert.ErrMsgContains(t, err, "belongs to agent")
		_, err = run("--resume", "agentpath-name-session", "--agent", filepath.Join(ws, ".suga", "agents", "plain.md"))
		assert.ErrMsgContains(t, err, "belongs to agent")
	})
	t.Run("another file is refused", func(t *testing.T) {
		other := filepath.Join(dir, "other.md")
		assert.NoErr(t, os.WriteFile(other, []byte("---\nname: other\n---\n"), 0o644))
		_, err := run("--resume", "agentpath-abs-session", "--agent", other)
		assert.ErrMsgContains(t, err, "belongs to agent")
	})
	t.Run("a file definition is not dispatchable", func(t *testing.T) {
		defs, err := loadDispatchable(ws)
		assert.NoErr(t, err)
		var names []string
		for _, def := range defs {
			names = append(names, def.Name)
		}
		assert.Contains(t, names, "plain")
		assert.NotContains(t, names, "scout")
	})
	t.Run("a deleted file is an error", func(t *testing.T) {
		assert.NoErr(t, os.Remove(abs))
		_, err := run("--resume", "agentpath-abs-session")
		assert.ErrMsgContains(t, err, "agent file "+abs+": ")
	})
}

package skills

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestRegistryReload: a registry loaded from roots keeps those roots, so Reload
// sees a skill installed, changed, renamed or removed since the last scan
// without restarting the process (suga-sgq7).
func TestRegistryReload(t *testing.T) {
	t.Run("added, changed and removed skills", func(t *testing.T) {
		root := t.TempDir()
		writeSkill(t, root, "first", "---\nname: first\ndescription: v1\n---\n")
		reg := LoadRoots([]Root{{Dir: root}})
		assert.Eq(t, 1, reg.Len())

		// Installed while the registry is already in use.
		writeSkill(t, root, "second", "---\nname: second\ndescription: fresh install\n---\n")
		reg.Reload()
		assert.Eq(t, 2, reg.Len())
		second, ok := reg.Get("second")
		assert.True(t, ok)
		assert.Eq(t, "fresh install", second.Description)
		assert.Len(t, reg.Search("fresh", 5), 1)

		// Changed description.
		writeSkill(t, root, "first", "---\nname: first\ndescription: v2\n---\n")
		reg.Reload()
		first, _ := reg.Get("first")
		assert.Eq(t, "v2", first.Description)

		// Removed and renamed.
		assert.NoErr(t, os.RemoveAll(filepath.Join(root, "first")))
		assert.NoErr(t, os.Rename(filepath.Join(root, "second"), filepath.Join(root, "renamed")))
		writeSkill(t, root, "renamed", "---\nname: renamed\ndescription: renamed skill\n---\n")
		reg.Reload()
		_, ok = reg.Get("first")
		assert.False(t, ok)
		_, ok = reg.Get("second")
		assert.False(t, ok)
		renamed, ok := reg.Get("renamed")
		assert.True(t, ok)
		assert.Eq(t, "renamed skill", renamed.Description)
		assert.Eq(t, 1, reg.Len())
	})

	t.Run("same-name priority after reload", func(t *testing.T) {
		workspace, user := t.TempDir(), t.TempDir()
		writeSkill(t, user, "dup", "---\nname: dup\ndescription: user\n---\n")
		reg := LoadRoots([]Root{{Dir: workspace, Workspace: true}, {Dir: user}})
		winner, ok := reg.Get("dup")
		assert.True(t, ok)
		assert.Eq(t, "user", winner.Description)
		assert.False(t, winner.Workspace)

		writeSkill(t, workspace, "dup", "---\nname: dup\ndescription: workspace\n---\n")
		reg.Reload()
		winner, _ = reg.Get("dup")
		assert.Eq(t, "workspace", winner.Description)
		assert.True(t, winner.Workspace)
		shadowed := reg.Shadowed()
		assert.Require(t, assert.Len(t, shadowed, 1))
		assert.Eq(t, "dup", shadowed[0].Name)

		// Removing the workspace skill hands the name back to the user root.
		assert.NoErr(t, os.RemoveAll(filepath.Join(workspace, "dup")))
		reg.Reload()
		winner, _ = reg.Get("dup")
		assert.Eq(t, "user", winner.Description)
		assert.Len(t, reg.Shadowed(), 0)
	})

	t.Run("invalid file added later is skipped", func(t *testing.T) {
		root := t.TempDir()
		reg := LoadRoots([]Root{{Dir: root}})
		writeSkill(t, root, "bad", "# no frontmatter\n")
		reg.Reload()
		assert.Eq(t, 0, reg.Len())
		assert.Len(t, reg.Skipped(), 1)
	})

	t.Run("a registry without roots is unchanged", func(t *testing.T) {
		reg := NewRegistry()
		assert.True(t, reg.Register(Skill{Name: "manual"}))
		reg.Reload()
		assert.Eq(t, 1, reg.Len())
		assert.True(t, reg.Register(Skill{Name: "other"}))
	})
}

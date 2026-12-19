package native

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/skills"
)

func TestSkillTool(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "references"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: demo\ndescription: d\n---\n# Demo\nDo it.\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, "references", "usage.md"), []byte("usage text"), 0o644))
	// A hidden file (suga's release marker) is not listed.
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, ".suga-builtin.json"), []byte("{}"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o644))
	tool := NewSkillTool(skills.LoadRoots([]skills.Root{{Dir: root}}), 0)

	t.Run("body and file list", func(t *testing.T) {
		out := execTool(t, tool, map[string]any{"name": "demo"})
		assert.StrContains(t, out, "# Skill: demo\nDirectory: "+dir)
		assert.StrContains(t, out, "Files (read with file=...): references/usage.md\n")
		assert.NotContains(t, out, ".suga-builtin.json")
		assert.StrContains(t, out, "# Demo\nDo it.")
	})
	t.Run("a file of the skill", func(t *testing.T) {
		assert.Eq(t, "usage text", execTool(t, tool, map[string]any{"name": "demo", "file": "references/usage.md"}))
	})
	t.Run("files outside the skill directory are refused", func(t *testing.T) {
		_, err := tool.Execute(t.Context(), callWith(map[string]any{"name": "demo", "file": "../secret.txt"}))
		assert.Err(t, err)
		if err := os.Symlink(filepath.Join(root, "secret.txt"), filepath.Join(dir, "link.txt")); err == nil {
			_, err := tool.Execute(t.Context(), callWith(map[string]any{"name": "demo", "file": "link.txt"}))
			assert.Err(t, err)
		}
	})
	t.Run("unknown skill lists the available ones", func(t *testing.T) {
		_, err := tool.Execute(t.Context(), callWith(map[string]any{"name": "nope"}))
		assert.ErrMsgContains(t, err, `no skill matches "nope"`)
	})
	t.Run("query * lists every name by source", func(t *testing.T) {
		ws := t.TempDir()
		wsDir := filepath.Join(ws, "proj")
		assert.NoErr(t, os.MkdirAll(wsDir, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(wsDir, "SKILL.md"), []byte("---\nname: proj\n---\n"), 0o644))
		both := NewSkillTool(skills.LoadRoots([]skills.Root{{Dir: ws, Workspace: true}, {Dir: root}}), 0)
		assert.Eq(t, "2 skills (load one with name; search descriptions with keywords):\nworkspace: proj\nuser: demo",
			execTool(t, both, map[string]any{"query": "*"}))
	})
	t.Run("query searches", func(t *testing.T) {
		assert.StrContains(t, execTool(t, tool, map[string]any{"query": "demo"}), "- demo — d")
		_, err := tool.Execute(t.Context(), callWith(map[string]any{}))
		assert.ErrMsgContains(t, err, "pass name to load a skill or query to search")
	})
	t.Run("a skill installed or removed while the tool is held", func(t *testing.T) {
		liveRoot := t.TempDir()
		live := NewSkillTool(skills.LoadRoots([]skills.Root{{Dir: liveRoot}}), 0)
		_, err := live.Execute(t.Context(), callWith(map[string]any{"name": "later"}))
		assert.Err(t, err)

		// Installed after the registry was loaded: name, query and "*" all see it.
		dir := filepath.Join(liveRoot, "later")
		assert.NoErr(t, os.MkdirAll(dir, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "SKILL.md"),
			[]byte("---\nname: later\ndescription: installed later\n---\n# Later\nDo it.\n"), 0o644))
		assert.StrContains(t, execTool(t, live, map[string]any{"name": "later"}), "# Skill: later\nDirectory: "+dir)
		assert.StrContains(t, execTool(t, live, map[string]any{"name": "later"}), "# Later\nDo it.")
		assert.StrContains(t, execTool(t, live, map[string]any{"query": "*"}), "user: later")
		assert.StrContains(t, execTool(t, live, map[string]any{"query": "installed"}), "- later — installed later")

		// Removed again: the old entry is gone from every lookup.
		assert.NoErr(t, os.RemoveAll(dir))
		_, err = live.Execute(t.Context(), callWith(map[string]any{"name": "later"}))
		assert.Err(t, err)
		assert.NotContains(t, execTool(t, live, map[string]any{"query": "*"}), "later")
		assert.StrContains(t, execTool(t, live, map[string]any{"query": "installed"}), "no skill matches")
	})
}

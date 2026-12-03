package native

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestIgnoreMatcher(t *testing.T) {
	ws := t.TempDir()
	write := func(rel, text string) {
		full := filepath.Join(ws, filepath.FromSlash(rel))
		assert.NoErr(t, os.MkdirAll(filepath.Dir(full), 0o755))
		assert.NoErr(t, os.WriteFile(full, []byte(text), 0o644))
	}
	write(".gitignore", "# comment\n*.log\n!keep.log\n/tmp/\nbuild/\ndocs/**/draft.md\n\\#hash.txt\nout\n")
	write("sub/.gitignore", "*.gen.go\n!special.log\n/local.txt\n")
	root, err := os.OpenRoot(ws)
	assert.Require(t, assert.NoErr(t, err))
	defer root.Close()

	for _, tc := range []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"app.log", false, true},
		{"deep/x/app.log", false, true}, // a pattern without "/" matches at any depth
		{"keep.log", false, false},      // "!" re-includes
		{"tmp", true, true},             // "/tmp/" is anchored to the root
		{"sub/tmp", true, false},
		{"tmp", false, false}, // "tmp/" matches directories only
		{"build", true, true},
		{"a/build", true, true},
		{"docs/x/y/draft.md", false, true}, // "**" spans directories
		{"draft.md", false, false},
		{"#hash.txt", false, true}, // "\#" is a literal "#"
		{"out", false, true},
		{"out", true, true},
		{"sub/a.gen.go", false, true},     // nested .gitignore
		{"a.gen.go", false, false},        // ...applies only below its directory
		{"sub/special.log", false, false}, // a deeper rule wins
		{"sub/local.txt", false, true},    // anchored to sub/
		{"sub/x/local.txt", false, false}, // ...not deeper
		{"main.go", false, false},
	} {
		m := newIgnoreMatcher(root, false)
		assert.Eq(t, tc.want, m.ignored(tc.rel, tc.isDir), tc.rel)
	}

	t.Run("no_ignore keeps only .git out", func(t *testing.T) {
		m := newIgnoreMatcher(root, true)
		assert.False(t, m.skipDir("node_modules", "node_modules"))
		assert.False(t, m.skipDir("tmp", "tmp"))
		assert.False(t, m.skipFile("app.log"))
		assert.True(t, m.skipDir(".git", ".git"))
		assert.Eq(t, "", m.note()) // .git is never worth a note
	})
	t.Run("the note names the first skipped dirs", func(t *testing.T) {
		m := newIgnoreMatcher(root, false)
		for _, d := range []string{"tmp", "build", "node_modules", "vendor", "dist", "a/build"} {
			assert.True(t, m.skipDir(d, filepath.Base(d)), d)
		}
		assert.True(t, m.skipFile("x.log"))
		assert.Eq(t, "[skipped 6 ignored dir(s): tmp/, build/, node_modules/, vendor/, dist/ and 1 more; 1 ignored file(s) "+
			"(.gitignore and node_modules/vendor/dist); pass no_ignore: true to include them]", m.note())
	})
}

// suga-nhu7: a workspace inside a git repository also follows the repository's
// ignore files above it.
func TestIgnoreMatcherOuterRules(t *testing.T) {
	repo := t.TempDir()
	write := func(rel, text string) {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		assert.NoErr(t, os.MkdirAll(filepath.Dir(full), 0o755))
		assert.NoErr(t, os.WriteFile(full, []byte(text), 0o644))
	}
	write(".git/info/exclude", "secret.txt\n")
	write(".gitignore", "tmp/\n*.log\n!keep.log\n/build/\nsvc/tmp/wt/T1/anchored.txt\n")
	write("svc/.gitignore", "*.gen.go\n")
	write("svc/tmp/wt/T1/.gitignore", "!z.log\n")
	ws := filepath.Join(repo, "svc", "tmp", "wt", "T1") // itself inside the ignored tmp/

	match := func(t *testing.T, ws string, cases map[string]bool, dirs ...string) {
		t.Helper()
		root, err := os.OpenRoot(ws)
		assert.Require(t, assert.NoErr(t, err))
		defer root.Close()
		for rel, want := range cases {
			isDir := false
			for _, d := range dirs {
				isDir = isDir || d == rel
			}
			assert.Eq(t, want, newIgnoreMatcher(root, false).ignored(rel, isDir), rel)
		}
	}
	t.Run("a workspace below the repository root", func(t *testing.T) {
		match(t, ws, map[string]bool{
			"main.go":      false, // the rule that ignores the workspace itself is dropped
			"src/a.go":     false,
			"tmp":          true, // non-anchored tmp/ from the repository root
			"x/tmp":        true,
			"a.log":        true,
			"keep.log":     false, // "!" from the same file
			"z.log":        false, // the workspace's own .gitignore comes last
			"build":        false, // /build/ is anchored to the repository root
			"x.gen.go":     true,  // from svc/.gitignore, between the two roots
			"secret.txt":   true,  // .git/info/exclude
			"anchored.txt": true,  // an anchored path that reaches into the workspace
		}, "tmp", "x/tmp", "build")
	})
	t.Run("the workspace is the repository root", func(t *testing.T) {
		match(t, repo, map[string]bool{"secret.txt": true, "a.log": true, "build": true, "main.go": false}, "build")
	})
	t.Run("no_ignore reads nothing above", func(t *testing.T) {
		root, err := os.OpenRoot(ws)
		assert.Require(t, assert.NoErr(t, err))
		defer root.Close()
		assert.False(t, newIgnoreMatcher(root, true).ignored("tmp", true))
	})
	t.Run("a linked worktree reads the common info/exclude", func(t *testing.T) {
		wt := filepath.Join(repo, "wt")
		gitDir := filepath.Join(repo, ".git", "worktrees", "wt")
		assert.NoErr(t, os.MkdirAll(gitDir, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(gitDir, "commondir"), []byte("../..\n"), 0o644))
		assert.NoErr(t, os.MkdirAll(wt, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+gitDir+"\n"), 0o644))
		assert.Eq(t, filepath.Join(repo, ".git"), commonGitDir(filepath.Join(wt, ".git")))
		match(t, filepath.Join(wt), map[string]bool{"secret.txt": true, "a.log": false}) // the main tree's .gitignore is not the worktree's
	})
	t.Run("file_remove deletes a directory the repository ignores for good", func(t *testing.T) {
		write("svc/tmp/wt/T1/tmp/data/wal.bin", "x")
		write("svc/tmp/wt/T1/src/a.go", "package a\n")
		plan, err := PlanRemove(ws, map[string]any{"path": "tmp", "recursive": true})
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, plan.Purge)
		plan, err = PlanRemove(ws, map[string]any{"path": "src", "recursive": true})
		assert.Require(t, assert.NoErr(t, err))
		assert.False(t, plan.Purge)
	})
}

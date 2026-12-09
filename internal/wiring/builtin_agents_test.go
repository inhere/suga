package wiring

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/config"
	"github.com/inhere/suga/internal/agentdef"
)

// agentsFS is the embedded layout the release tests use: two definitions whose
// content carries a tag, so an upgrade is visible.
func agentsFS(tag string) fstest.MapFS {
	return fstest.MapFS{
		"alpha.md": {Data: []byte("---\nname: alpha\n---\nalpha " + tag + "\n")},
		"beta.md":  {Data: []byte("---\nname: beta\n---\nbeta " + tag + "\n")},
		"note.txt": {Data: []byte("not a definition")},
	}
}

func agentsDir(home string) string { return filepath.Join(home, builtinAgentsRoot) }

func TestPlanAgentRelease(t *testing.T) {
	cases := []struct {
		name                     string
		embedded, current, recor map[string]string
		write                    []string
	}{
		{"missing is written", map[string]string{"a.md": "h2"}, nil, nil, []string{"a.md"}},
		{"missing is written even when recorded", map[string]string{"a.md": "h2"}, nil, map[string]string{"a.md": "h1"}, []string{"a.md"}},
		{"untouched and outdated is replaced", map[string]string{"a.md": "h2"}, map[string]string{"a.md": "h1"}, map[string]string{"a.md": "h1"}, []string{"a.md"}},
		{"edited is kept", map[string]string{"a.md": "h2"}, map[string]string{"a.md": "mine"}, map[string]string{"a.md": "h1"}, nil},
		{"no record is the user's own", map[string]string{"a.md": "h2"}, map[string]string{"a.md": "mine"}, nil, nil},
		{"current is kept", map[string]string{"a.md": "h1"}, map[string]string{"a.md": "h1"}, map[string]string{"a.md": "h1"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := planAgentRelease(tc.embedded, tc.current, tc.recor)
			assert.Eq(t, tc.write, plan.Write)
			for _, name := range tc.write {
				assert.Eq(t, tc.embedded[name], plan.Marker[name])
			}
		})
	}
	t.Run("records of files not written are kept", func(t *testing.T) {
		plan := planAgentRelease(map[string]string{"a.md": "h2"}, map[string]string{"a.md": "mine"}, map[string]string{"a.md": "h1", "old.md": "h0"})
		assert.Eq(t, map[string]string{"a.md": "h1", "old.md": "h0"}, plan.Marker)
	})
}

func TestReleaseBuiltinAgents(t *testing.T) {
	t.Run("the first release writes the files and the marker", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		assert.StrContains(t, mustReadFile(t, filepath.Join(agentsDir(home), "alpha.md")), "alpha one")
		assert.StrContains(t, mustReadFile(t, filepath.Join(agentsDir(home), "beta.md")), "beta one")
		_, err := os.Stat(filepath.Join(agentsDir(home), "note.txt"))
		assert.True(t, os.IsNotExist(err))
		marker := mustReadMarker(t, agentsDir(home))
		assert.Eq(t, "1.2.3", marker.Version)
		assert.Eq(t, 2, len(marker.Files))
		assert.Eq(t, hashBytes([]byte("---\nname: alpha\n---\nalpha one\n")), marker.Files["alpha.md"])
	})
	t.Run("an upgrade replaces an untouched file", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.3.0", agentsFS("two")))
		assert.StrContains(t, mustReadFile(t, filepath.Join(agentsDir(home), "alpha.md")), "alpha two")
		assert.Eq(t, "1.3.0", mustReadMarker(t, agentsDir(home)).Version)
	})
	t.Run("a file the user changed is left alone, the others upgrade", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		mine := filepath.Join(agentsDir(home), "alpha.md")
		assert.NoErr(t, os.WriteFile(mine, []byte("my own alpha\n"), 0o644))
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.3.0", agentsFS("two")))
		assert.Eq(t, "my own alpha\n", mustReadFile(t, mine))
		assert.StrContains(t, mustReadFile(t, filepath.Join(agentsDir(home), "beta.md")), "beta two")
	})
	t.Run("a user file of the same name without a marker is left alone", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, os.MkdirAll(agentsDir(home), 0o755))
		mine := filepath.Join(agentsDir(home), "alpha.md")
		assert.NoErr(t, os.WriteFile(mine, []byte("user alpha\n"), 0o644))
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		assert.Eq(t, "user alpha\n", mustReadFile(t, mine))
		// the other definition is still released, and alpha is not recorded
		assert.StrContains(t, mustReadFile(t, filepath.Join(agentsDir(home), "beta.md")), "beta one")
		_, recorded := mustReadMarker(t, agentsDir(home)).Files["alpha.md"]
		assert.False(t, recorded)
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.3.0", agentsFS("two")))
		assert.Eq(t, "user alpha\n", mustReadFile(t, mine))
	})
	t.Run("a corrupt marker leaves the directory alone", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		markerPath := filepath.Join(agentsDir(home), builtinMarkerFile)
		assert.NoErr(t, os.WriteFile(markerPath, []byte("{not json"), 0o644))
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.3.0", agentsFS("two")))
		assert.StrContains(t, mustReadFile(t, filepath.Join(agentsDir(home), "alpha.md")), "alpha one")
		assert.Eq(t, "{not json", mustReadFile(t, markerPath))
	})
	t.Run("an unwritable directory only returns an error", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("directory permissions are not enforced here")
		}
		home := t.TempDir()
		assert.NoErr(t, os.MkdirAll(agentsDir(home), 0o755))
		assert.NoErr(t, os.Chmod(agentsDir(home), 0o555))
		t.Cleanup(func() { _ = os.Chmod(agentsDir(home), 0o755) })
		assert.Err(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
	})
	t.Run("a leftover temporary file is not a definition", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		leftover := filepath.Join(agentsDir(home), ".alpha.md.123456.tmp")
		assert.NoErr(t, os.WriteFile(leftover, []byte("---\nname: ghost\n---\n"), 0o644))
		listing := agentdef.Load(agentdef.Roots("", home))
		assert.Eq(t, 0, len(listing.Errors))
		assert.Eq(t, 2, len(listing.Defs))
	})
	t.Run("no temporary file is left behind", func(t *testing.T) {
		home := t.TempDir()
		assert.NoErr(t, ReleaseBuiltinAgents(home, "1.2.3", agentsFS("one")))
		entries, err := os.ReadDir(agentsDir(home))
		assert.NoErr(t, err)
		for _, e := range entries {
			assert.False(t, strings.HasSuffix(e.Name(), ".tmp"), e.Name())
		}
	})
}

// TestEnsureBuiltinAgents: the real embedded definitions are released once per
// SUGA_HOME, and a new SUGA_HOME is released as well.
func TestEnsureBuiltinAgents(t *testing.T) {
	first := t.TempDir()
	t.Setenv("SUGA_HOME", first)
	EnsureBuiltinAgents()
	listing := agentdef.Load(agentdef.Roots("", first))
	assert.Eq(t, 0, len(listing.Errors))
	assert.Eq(t, 4, len(listing.Defs))

	// Removed meanwhile: the same directory is not released a second time in
	// this process.
	assert.NoErr(t, os.Remove(filepath.Join(agentsDir(first), "coder.md")))
	EnsureBuiltinAgents()
	_, err := os.Stat(filepath.Join(agentsDir(first), "coder.md"))
	assert.True(t, os.IsNotExist(err))

	second := t.TempDir()
	t.Setenv("SUGA_HOME", second)
	EnsureBuiltinAgents()
	assert.Eq(t, 4, len(agentdef.Load(agentdef.Roots("", second)).Defs))
}

// TestBuiltinAgentDescriptions keeps the shipped definitions short enough for
// the agent tool's schema.
func TestBuiltinAgentDescriptions(t *testing.T) {
	entries, err := config.Agents.ReadDir("agents")
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, 4, len(entries))
	dir := t.TempDir()
	for _, e := range entries {
		data, err := config.Agents.ReadFile("agents/" + e.Name())
		assert.Require(t, assert.NoErr(t, err))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, e.Name()), data, 0o644))
	}
	for _, def := range agentdef.Load([]agentdef.Root{{Kind: agentdef.SourceUser, Dir: dir}}).Defs {
		assert.True(t, len([]rune(def.Description)) <= 120, def.Name)
		assert.True(t, def.Description != "", def.Name)
	}
}

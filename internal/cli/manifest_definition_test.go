package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/wiring"
)

// manifestGoldenEnv, set to a path, makes TestManifestNoDefinitions write the
// golden file there instead of comparing it. It was used once on the baseline
// sources (commit 76ac0236, before the agent definitions reached tool schemas) to
// record what `inspect manifest --json` printed there:
//
//	mkdir -p <tmp>/base-t3 && git --git-dir=<suga>/.git archive 76ac0236 | tar -x -C <tmp>/base-t3
//	cd <tmp>/base-t3 && SUGA_WRITE_MANIFEST_GOLDEN=<golden> go test -count=1 \
//	    -run TestManifestNoDefinitions ./internal/cli/
const manifestGoldenEnv = "SUGA_WRITE_MANIFEST_GOLDEN"

// manifestNoDefinitionsGolden is the output of the baseline build; the file name
// says what the workspace held when it was recorded. There is one per platform:
// the tool set and the system prompt differ (session_message is not registered on
// Windows, which also adds its own append_prompt), so each was recorded from the
// baseline on its own platform.
var manifestNoDefinitionsGolden = "manifest_no_definitions." + runtime.GOOS + ".golden.json"

// manifestIsolatedWorkspace prepares one run of `inspect manifest` outside any
// repository: a fresh workspace (no project rules, no .suga/agents unless defs
// asks for them), its own SUGA_HOME and HOME, a pinned UI language and a provider
// nothing listens on, so a request would fail the command. root holds SUGA_HOME
// and the workspace, which lets the test turn their paths into placeholders.
func manifestIsolatedWorkspace(t *testing.T, defs map[string]string) (root string) {
	t.Helper()
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	root = t.TempDir()
	home := filepath.Join(root, "home")
	workspace := filepath.Join(root, "workspace")
	assert.NoErr(t, os.MkdirAll(home, 0o755))
	assert.NoErr(t, os.MkdirAll(workspace, 0o755))
	t.Setenv("SUGA_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// The manifest reports the language it resolved (setting, resolved, source):
	// pin it, so the golden does not depend on the machine's locale.
	t.Setenv("SUGA_LANGUAGE", "zh")
	// A host running suga as an agent (gofer jobs) sets the appended system
	// prompt; it would land in the manifest's context section.
	t.Setenv("SUGA_APPEND_SYSTEM_PROMPT", "")
	// A gofer job (GOFER_JOB_ID) drops session_message from the tool table, and so
	// does SUGA_SESSION_MESSAGE=off: clear both, or a baseline recorded through a
	// gofer job misses the tool that CI registers (the windows golden did once).
	t.Setenv("GOFER_JOB_ID", "")
	t.Setenv("SUGA_SESSION_MESSAGE", "")
	t.Chdir(workspace)
	assert.NoErr(t, gkconfig.Set("workspace", workspace))
	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	assert.NoErr(t, gkconfig.Set("memory.project.backend", "files"))
	assert.NoErr(t, gkconfig.Set("providers", map[string]any{"openai": map[string]any{
		"type": "openai", "api_key": "local-test-key", "base_url": "http://127.0.0.1:1/v1",
	}}))
	for name, body := range defs {
		path := filepath.Join(workspace, ".suga", "agents", name+".md")
		assert.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o755))
		assert.NoErr(t, os.WriteFile(path, []byte(body), 0o644))
	}
	return root
}

// manifestJSON runs `suga inspect manifest --json` through the real command tree.
func manifestJSON(t *testing.T) string {
	t.Helper()
	out, err := runCLI(t, context.Background(), "inspect", "manifest", "--json")
	assert.Require(t, assert.NoErr(t, err))
	return out
}

// projectScopeHash matches the hash in a project memory scope name or directory
// (<workspace dir>-<8 hex digits>).
var projectScopeHash = regexp.MustCompile(`-[0-9a-f]{8}(/|$)`)

// normalizeManifest rewrites what only this machine determines, so the output can
// be compared with a golden recorded on another machine and filesystem. Nothing
// else is touched:
//   - the root of SUGA_HOME and the workspace becomes <root>, with / as separator
//     (the golden was recorded on Windows, CI runs on Linux);
//   - a path outside it becomes <path> (only a configured root can sit outside,
//     such as an extra skills directory);
//   - the read-only roots section is emptied: which roots a machine has is its own
//     setup, not the manifest's content;
//   - the project memory scope loses its hash, which is derived from the
//     workspace's absolute path;
//   - the environment part and the context total lose their figures: those bytes
//     count the absolute paths, the shells and the interpreters of this machine.
//
// Everything the manifest promises to keep stable stays compared verbatim: the
// model table, the whole tool table (the agent tool's row included), the memory
// backends, the approval rules, the nudge and language rules and the context's
// per-part figures apart from the environment.
func normalizeManifest(t *testing.T, raw, root string) string {
	t.Helper()
	var m wiring.Manifest
	assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(raw), &m)))
	inRoot := func(path string) string {
		if path == "" {
			return path
		}
		if rel, ok := strings.CutPrefix(path, root); ok {
			return "<root>" + filepath.ToSlash(rel)
		}
		return "<path>"
	}
	// Which read-only roots a machine has (Go modules, standard library, package
	// caches, idev-std releases, this session's --add-dir) is its setup, not the
	// manifest's content: keep the section empty so the golden does not depend on
	// the machine running the suite.
	m.ReadRoots = []wiring.ManifestReadRoot{}
	for i := range m.Memory {
		m.Memory[i].Location = inRoot(m.Memory[i].Location)
		if strings.HasPrefix(m.Memory[i].Scope, "project:") {
			// The project scope and the directory holding it carry a hash of the
			// workspace's absolute path.
			m.Memory[i].Scope = "project:<scope>"
			m.Memory[i].Location = projectScopeHash.ReplaceAllString(m.Memory[i].Location, "-<hash>$1")
		}
	}
	m.Output.SessionsDir = inRoot(m.Output.SessionsDir)
	m.ApprovalRules.User.Path = inRoot(m.ApprovalRules.User.Path)
	m.ApprovalRules.Project.Path = inRoot(m.ApprovalRules.Project.Path)
	for i := range m.Skills.Roots {
		m.Skills.Roots[i] = inRoot(m.Skills.Roots[i])
	}
	for i := range m.Skills.Skipped {
		m.Skills.Skipped[i].Path = inRoot(m.Skills.Skipped[i].Path)
	}
	for i := range m.Skills.Shadowed {
		m.Skills.Shadowed[i].Winner = inRoot(m.Skills.Shadowed[i].Winner)
		m.Skills.Shadowed[i].Loser = inRoot(m.Skills.Shadowed[i].Loser)
	}
	for i := range m.Context.Rules.Files {
		m.Context.Rules.Files[i].Path = inRoot(m.Context.Rules.Files[i].Path)
	}
	m.Context.Environment = wiring.ManifestContextPart{}
	m.Context.TotalBytes, m.Context.TotalTokens = 0, 0
	data, err := json.MarshalIndent(m, "", "  ")
	assert.Require(t, assert.NoErr(t, err))
	return string(data) + "\n"
}

// TestManifestNoDefinitions replays the baseline build: without a definition in
// the workspace `suga inspect manifest --json` must print exactly what it printed
// before the agent definitions reached the agent tool's schema (design 2026-12-08
// 方案 1, "无可派发定义时 schema 与 manifest 逐字相同").
func TestManifestNoDefinitions(t *testing.T) {
	// Absolute, because each subtest moves to its own workspace.
	golden, err := filepath.Abs(filepath.Join("testdata", manifestNoDefinitionsGolden))
	assert.Require(t, assert.NoErr(t, err))
	if _, err := os.Stat(golden); err != nil && os.Getenv(manifestGoldenEnv) == "" {
		// Recorded for linux and windows only; other platforms have no baseline.
		t.Skipf("no baseline manifest for %s", runtime.GOOS)
	}
	t.Run("no definition: the baseline output", func(t *testing.T) {
		root := manifestIsolatedWorkspace(t, nil)
		got := normalizeManifest(t, manifestJSON(t), root)
		if path := os.Getenv(manifestGoldenEnv); path != "" {
			assert.NoErr(t, os.WriteFile(path, []byte(got), 0o644))
			return
		}
		assertManifestMatchesGolden(t, golden, got)
	})
	t.Run("a definition adds nothing to the manifest", func(t *testing.T) {
		// The manifest lists tool names and flags; it carries no tool schema, so
		// the agent parameter the definition adds is only visible to the model
		// (TestAgent* in pkg/agentcore/tools/native and wiring's manifestDispatch
		// cover the schema). Recorded here is that a workspace definition loads
		// without changing a single line of the manifest.
		if os.Getenv(manifestGoldenEnv) != "" {
			return
		}
		root := manifestIsolatedWorkspace(t, map[string]string{
			"reviewer": "---\nname: reviewer\ndescription: review only\ntools: [file_read, file_grep]\nread_only: true\n---\nReview only.\n",
		})
		// The definition is really there and loaded by the command tree: without
		// this the equality below would also hold for an empty workspace.
		listing, err := runCLI(t, context.Background(), "agent", "ls", "--json")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, listing, `"name": "reviewer"`)
		got := normalizeManifest(t, manifestJSON(t), root)
		assert.StrContains(t, got, `"name": "agent"`)
		assertManifestMatchesGolden(t, golden, got)
	})
}

// assertManifestMatchesGolden compares line by line, so a changed manifest shows
// the line that moved instead of the whole document.
func assertManifestMatchesGolden(t *testing.T, golden, got string) {
	t.Helper()
	raw, err := os.ReadFile(golden)
	assert.Require(t, assert.NoErr(t, err))
	want := strings.Split(string(raw), "\n")
	lines := strings.Split(got, "\n")
	assert.Require(t, assert.Eq(t, len(want), len(lines)))
	for i := range want {
		if want[i] != lines[i] {
			t.Logf("first difference at line %d of %s", i+1, golden)
			assert.Eq(t, want[i], lines[i])
			return
		}
	}
}

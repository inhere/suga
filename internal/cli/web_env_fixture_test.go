package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/wiring"
)

// updateFixtures rewrites the contract fixtures in web/src/__fixtures__.
var updateFixtures = flag.Bool("update", false, "rewrite the contract fixtures under web/src/__fixtures__")

// TestFixtureEnv writes and compares the environment-view fixture. It is built
// from a constructed wiring.LocalEnv (not LoadLocalEnv, which would read this
// machine's configuration); internal/web cannot import wiring, so this fixture
// lives with the cli tests.
func TestFixtureEnv(t *testing.T) {
	env := wiring.LocalEnv{
		Workspace: "/work/demo",
		Manifest: wiring.Manifest{
			Version: "v-fixture",
			Language: wiring.ManifestLanguage{
				Setting: "zh", Resolved: "zh", Source: "config",
			},
			Models: wiring.ManifestModels{
				Main: wiring.ManifestModel{Provider: "openai", Model: "gpt-5", ContextWindow: 200000},
			},
			Tools: []wiring.ManifestTool{
				{Name: "file_read", Category: "file", ReadOnly: true},
				{Name: "shell_exec", Category: "shell", NeedsAllowWrite: true},
			},
			Memory: []wiring.ManifestMemory{
				{Scope: "project", Backend: "file", Location: "/work/demo/.suga/memory"},
			},
			Output:      wiring.ManifestOutput{InlineBytes: 1024, SpillBytes: 4096, SessionsDir: "/work/demo/sessions"},
			WritePolicy: wiring.ManifestWritePolicy{MemoryWrite: "ask", MemoryWriteTainted: "ask"},
			Taint:       wiring.ManifestTaint{TaintTools: []string{"shell_exec"}},
		},
		Tools: []wiring.EnvTool{
			{Name: "file_read", Description: "read a file", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}}},
			{Name: "shell_exec", Description: "run a shell command", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"command": map[string]any{"type": "string"}}}},
		},
		Skills: []wiring.EnvSkill{
			{Name: "go-testing", Description: "run tests", Path: "/work/demo/.suga/skills/go-testing/SKILL.md", Workspace: true, Shown: "listed"},
		},
		SkillsStats: personal.SkillsStats{Listed: 1, Named: 0, Preloaded: 0, Total: 1},
		SkillsText:  "# Skills\ngo-testing: run tests",
		Rules: wiring.EnvRules{
			File:  "AGENTS.md",
			Files: []wiring.EnvRuleFile{{Path: "/work/demo/AGENTS.md", Exists: true, Bytes: 120}},
			Text:  "rules text",
			Hash:  "9999999999997890",
		},
		Hooks:      wiring.EnvHooks{Enabled: true, Config: "PreToolUse: []"},
		MCPServers: []wiring.EnvMCPServer{{ID: "docs", Command: "docs-mcp", Args: []string{"--stdio"}, EnvKeys: []string{"DOCS_TOKEN"}}},
	}

	data := canonicalEnvFixtureJSON(t, env)
	path := filepath.Join("..", "..", "web", "src", "__fixtures__", "env.json")
	if *updateFixtures {
		assert.Require(t, assert.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o755)))
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, data, 0o600)))
		return
	}
	got, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture env.json is missing: run go test ./internal/cli -run TestFixtureEnv -update")
	}
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, string(data), string(got), "fixture env.json differs from the generated output: run go test ./internal/cli -run TestFixtureEnv -update")
}

// canonicalEnvFixtureJSON applies the same normalization as the web fixtures:
// sorted map keys, version fields as <VERSION>, path separators as /.
func canonicalEnvFixtureJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	assert.Require(t, assert.NoErr(t, err))
	var decoded any
	assert.Require(t, assert.NoErr(t, json.Unmarshal(raw, &decoded)))
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	assert.Require(t, assert.NoErr(t, enc.Encode(normalizeEnvFixture(decoded))))
	return buf.Bytes()
}

func normalizeEnvFixture(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			nv := normalizeEnvFixture(val)
			if k == "version" {
				if s, ok := nv.(string); ok && s != "" {
					nv = "<VERSION>"
				}
			}
			out[k] = nv
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeEnvFixture(val)
		}
		return out
	case string:
		return strings.ReplaceAll(x, `\`, `/`)
	default:
		return v
	}
}

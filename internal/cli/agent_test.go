package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/wiring"
)

// writeAgentFile writes <dir>/.suga/agents/<name>.md (dir = workspace) .
func writeAgentFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, ".suga", "agents", name+".md")
	assert.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NoErr(t, os.WriteFile(path, []byte(content), 0o644))
}

// agentOpen dispatches through the real command tree and captures the
// wiring.Options the runtime would be opened with (GR110).
func agentOpen(t *testing.T, args ...string) (wiring.Options, string, error) {
	t.Helper()
	errStop := errors.New("stop before the runtime opens")
	var got wiring.Options
	old := openCLI
	openCLI = func(_ context.Context, opts wiring.Options) (*wiring.Runtime, error) {
		got = opts
		return nil, errStop
	}
	t.Cleanup(func() { openCLI = old })
	var stdout, stderr bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs(args)
	if errors.Is(err, errStop) {
		err = nil
	}
	return got, stderr.String(), err
}

func TestAgentFlag(t *testing.T) {
	ws := setupAddDirsRun(t)
	writeAgentFile(t, ws, "reviewer", "---\nname: reviewer\nmodel: openai/gpt-4o-mini\nthinking: low\ntools: [file_read, file_grep, memory]\nread_only: true\n---\nReview only.\n")
	writeAgentFile(t, ws, "plain", "---\nname: plain\n---\nJust a prompt.\n")
	writeAgentFile(t, ws, "typo", "---\nname: typo\ntools: [file_reed]\n---\n")
	writeAgentFile(t, ws, "judge", "---\nname: judge\nmodel: cc/jev\n---\n")
	writeAgentFile(t, ws, "relax", "---\nname: relax\nallow_write: true\n---\n")
	assert.NoErr(t, gkconfig.Set("providers", map[string]any{
		"openai": map[string]any{"type": "openai", "api_key": "k", "base_url": "http://127.0.0.1:1"},
		"cc": map[string]any{"type": "openai", "api_key": "k", "base_url": "http://127.0.0.1:1",
			"models": map[string]any{"chat": map[string]any{}, "jev": map[string]any{"type": "systemone"}}},
	}))

	t.Run("a read-only definition narrows like --read-only", func(t *testing.T) {
		got, stderr, err := agentOpen(t, "run", "--agent", "reviewer", "-p", "x")
		assert.NoErr(t, err)
		// The same entry --read-only uses, so memory and the MCP gate follow.
		assert.True(t, got.ReadOnly)
		assert.True(t, got.MemoryReadOnly)
		assert.False(t, got.AllowWrite)
		assert.Eq(t, "openai/gpt-4o-mini", got.Model)
		assert.Eq(t, "low", got.Thinking)
		assert.Eq(t, []string{"file_read", "file_grep", "memory"}, got.Agent.Tools)
		assert.Eq(t, "Review only.", got.Agent.Prompt)
		assert.Eq(t, "reviewer", got.Agent.Name)
		assert.StrContains(t, stderr, "agent reviewer (project .suga/agents/reviewer.md) model openai/gpt-4o-mini")
	})
	t.Run("without --agent nothing changes", func(t *testing.T) {
		got, stderr, err := agentOpen(t, "run", "-p", "x")
		assert.NoErr(t, err)
		assert.False(t, got.ReadOnly)
		assert.Eq(t, "", got.Agent.Name)
		assert.Nil(t, got.Agent.Tools)
		assert.StrNotContains(t, stderr, "agent ")
	})
	t.Run("a plain definition adds a prompt only", func(t *testing.T) {
		got, _, err := agentOpen(t, "run", "--agent", "plain", "-p", "x")
		assert.NoErr(t, err)
		assert.False(t, got.ReadOnly)
		assert.Nil(t, got.Agent.Tools)
		assert.Eq(t, "Just a prompt.", got.Agent.Prompt)
	})
	t.Run("command line model and thinking win; --read-only stays", func(t *testing.T) {
		got, _, err := agentOpen(t, "run", "--agent", "plain", "--model", "openai/gpt-4o", "--thinking", "high", "--read-only", "-p", "x")
		assert.NoErr(t, err)
		assert.Eq(t, "openai/gpt-4o", got.Model)
		assert.Eq(t, "high", got.Thinking)
		assert.True(t, got.ReadOnly)
	})
	t.Run("--allow-write conflicts with a read-only definition", func(t *testing.T) {
		_, _, err := agentOpen(t, "run", "--agent", "reviewer", "--allow-write", "-p", "x")
		assert.ErrMsgContains(t, err, "cannot be combined")
	})
	t.Run("--approve trust leaves read-only in force and says so", func(t *testing.T) {
		got, stderr, err := agentOpen(t, "run", "--agent", "reviewer", "--approve", "trust", "-p", "x")
		assert.NoErr(t, err)
		assert.True(t, got.ReadOnly)
		assert.StrContains(t, stderr, "takes priority over --approve trust")
	})
	t.Run("errors come before the runtime opens", func(t *testing.T) {
		for name, want := range map[string]string{
			"typo": "unknown tool file_reed", "judge": "判断模型", "relax": "unknown field allow_write", "nope": "not found",
		} {
			t.Run(name, func(t *testing.T) {
				got, _, err := agentOpen(t, "run", "--agent", name, "-p", "x")
				assert.ErrMsgContains(t, err, want)
				assert.Eq(t, "", got.Model+got.Agent.Name) // openCLI never ran
			})
		}
	})
	t.Run("chat takes --agent too", func(t *testing.T) {
		got, _, err := agentOpen(t, "chat", "--agent", "reviewer", "--session-id", "ag1")
		assert.NoErr(t, err)
		assert.True(t, got.ReadOnly)
		assert.True(t, got.ChatMode)
	})
}

func TestAgentList(t *testing.T) {
	ws := setupAddDirsRun(t)
	writeAgentFile(t, ws, "reviewer", "---\nname: reviewer\ndescription: only reads\ntools: [file_read, shell_exec]\nread_only: true\n---\nx")
	writeAgentFile(t, ws, "typo", "---\nname: typo\ntools: [file_reed]\n---\n")
	writeAgentFile(t, ws, "broken", "---\nname: broken\nrole: x\n---\n")
	assert.NoErr(t, gkconfig.Set("tools.disabled", []string{"shell_exec"}))
	home := os.Getenv("SUGA_HOME")
	assert.NoErr(t, os.MkdirAll(filepath.Join(home, "agents"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(home, "agents", "reviewer.md"), []byte("---\nname: reviewer\n---\nu"), 0o644))

	t.Run("json lists source, errors and shadowed", func(t *testing.T) {
		out, err := runCLI(t, context.Background(), "agent", "ls", "--json")
		assert.NoErr(t, err)
		var l agentListing
		assert.NoErr(t, json.Unmarshal([]byte(out), &l))
		assert.Eq(t, 2, len(l.Agents))
		r := l.Agents[0]
		assert.Eq(t, "reviewer", r.Name)
		assert.Eq(t, "project", r.Source.Kind)
		assert.Eq(t, ".suga/agents/reviewer.md", r.Source.Path)
		assert.True(t, r.ReadOnly)
		assert.Eq(t, []string{"shell_exec"}, r.DisabledTools)
		assert.StrContains(t, l.Agents[1].Error, "unknown tool file_reed")
		assert.Eq(t, 1, len(l.Errors))
		assert.StrContains(t, l.Errors[0].Err, "role")
		assert.Eq(t, 1, len(l.Shadowed))
		assert.Eq(t, "user", l.Shadowed[0].Source.Kind)
	})
	t.Run("text output", func(t *testing.T) {
		out, err := runCLI(t, context.Background(), "agent", "ls")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "reviewer")
		assert.StrContains(t, out, "[read-only] only reads")
		assert.StrContains(t, out, "ERROR: agent \"typo\": unknown tool file_reed")
	})
}

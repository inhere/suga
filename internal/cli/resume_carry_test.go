package cli

import (
	"context"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// newCarrySession records a session with a model (and optionally an agent) in
// the store the CLI reads, the way a finished chat leaves it.
func newCarrySession(t *testing.T, id, cwd, agent string) {
	t.Helper()
	meta := map[string]any{"provider": "openai", "model": "gpt-4o-mini"}
	if agent != "" {
		meta[personal.MetaAgent] = map[string]any{"name": agent}
	}
	repo, err := openCoreStore()
	assert.Require(t, assert.NoErr(t, err))
	defer repo.Close()
	err = repo.CreateSession(context.Background(), store.Session{ID: id, Title: "carry", Cwd: cwd, Meta: meta})
	assert.Require(t, assert.NoErr(t, err))
}

// TestChatResumeCarry pins what `suga chat --resume` carries over from the
// session being continued (model, agent, dispatch list). It only goes through
// the command tree and captures the options the runtime would open with, so it
// holds before and after the carry logic is shared with the web host (T09).
func TestChatResumeCarry(t *testing.T) {
	ws := setupAddDirsRun(t)
	writeAgentFile(t, ws, "reviewer", "---\nname: reviewer\ntools: [file_read, file_grep]\nread_only: true\n---\nReview only.\n")
	writeAgentFile(t, ws, "helper", "---\nname: helper\ndescription: project helper\n---\nHelp.\n")
	assert.NoErr(t, gkconfig.Set("providers", map[string]any{
		"openai": map[string]any{"type": "openai", "api_key": "k", "base_url": "http://127.0.0.1:1"},
	}))
	newCarrySession(t, "carry-plain", ws, "")
	newCarrySession(t, "carry-agent", ws, "reviewer")

	t.Run("model follows the session", func(t *testing.T) {
		got, _, err := agentOpen(t, "chat", "--resume", "carry-plain")
		assert.NoErr(t, err)
		assert.Eq(t, "openai/gpt-4o-mini", got.Model)
	})
	t.Run("explicit --model is kept", func(t *testing.T) {
		got, _, err := agentOpen(t, "chat", "--resume", "carry-plain", "--model", "openai/gpt-4o")
		assert.NoErr(t, err)
		assert.Eq(t, "openai/gpt-4o", got.Model)
	})
	t.Run("unknown session id leaves the model alone", func(t *testing.T) {
		got, _, err := agentOpen(t, "chat", "--resume", "carry-missing")
		assert.NoErr(t, err)
		assert.Eq(t, "", got.Model)
	})
	t.Run("agent session keeps its tools and read-only", func(t *testing.T) {
		got, _, err := agentOpen(t, "chat", "--resume", "carry-agent")
		assert.NoErr(t, err)
		assert.Eq(t, "reviewer", got.Agent.Name)
		assert.Eq(t, []string{"file_read", "file_grep"}, got.Agent.Tools)
		assert.True(t, got.ReadOnly)
	})
	t.Run("plain session has no agent", func(t *testing.T) {
		got, _, err := agentOpen(t, "chat", "--resume", "carry-plain")
		assert.NoErr(t, err)
		assert.Eq(t, "", got.Agent.Name)
		assert.False(t, got.ReadOnly)
	})
	t.Run("dispatch lists the workspace project definitions", func(t *testing.T) {
		for _, id := range []string{"carry-plain", "carry-agent"} {
			got, _, err := agentOpen(t, "chat", "--resume", id)
			assert.NoErr(t, err)
			names := map[string]bool{}
			for _, def := range got.Agent.Dispatch {
				names[def.Name] = true
			}
			assert.True(t, names["helper"], id)
		}
	})
}

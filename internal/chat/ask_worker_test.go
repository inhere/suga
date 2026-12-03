package chat

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/tools"
)

// TestAskWorkerDiff covers the worker half of the approval presentation (T5a):
// a worker sub-agent's question shows the diff of the call it names, computed
// from the question's own arguments, and carries the source prefix.
func TestAskWorkerDiff(t *testing.T) {
	dir := t.TempDir()
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old line\n"), 0o644))
	newRendererForAsk := func(out *bytes.Buffer) *Renderer {
		return newRenderer(rendererOptions{Out: out, Diff: true})
	}

	t.Run("the diff comes from the call's own arguments", func(t *testing.T) {
		var out bytes.Buffer
		asker := chatAsker{render: newRendererForAsk(&out)}
		q := tools.Question{
			Tool: "file_write", Prompt: "run?", Source: "worker: fix the parser", Workspace: dir,
			Details: []string{"  path: a.txt"},
			Args:    map[string]any{"path": "a.txt", "content": "new line\n"},
		}
		detail, prompt := asker.presentation(q)
		assert.StrContains(t, detail, "diff a.txt")
		assert.StrContains(t, detail, "old line")
		assert.StrContains(t, detail, "new line")
		assert.StrContains(t, detail, "path: a.txt")
		assert.Eq(t, "[worker: fix the parser] run?", prompt)
	})

	t.Run("the main chain's question keeps no worker prefix and no own diff", func(t *testing.T) {
		var out bytes.Buffer
		asker := chatAsker{render: newRendererForAsk(&out)}
		q := tools.Question{
			Tool: "file_write", Prompt: "run?", Workspace: dir,
			Args: map[string]any{"path": "a.txt", "content": "new line\n"},
		}
		detail, prompt := asker.presentation(q)
		assert.NotContains(t, detail, "new line")
		assert.Eq(t, "run?", prompt)
	})

	t.Run("a non file tool has nothing to preview", func(t *testing.T) {
		var out bytes.Buffer
		asker := chatAsker{render: newRendererForAsk(&out)}
		q := tools.Question{Tool: "shell_exec", Prompt: "run?", Source: "worker: x", Workspace: dir,
			Args: map[string]any{"command": "ls"}}
		detail, prompt := asker.presentation(q)
		assert.Eq(t, "", detail)
		assert.Eq(t, "[worker: x] run?", prompt)
	})
}

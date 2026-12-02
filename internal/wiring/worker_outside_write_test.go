package wiring

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// TestWorkerOutsideApprovalExecutes drives a worker's file call from the
// outside layer through the real native tools: a relative path that leaves the
// worker's cwd (the shape a model writes) must run after the person approved
// the directory, not fail with "path escape".
func TestWorkerOutsideApprovalExecutes(t *testing.T) {
	ctx := context.Background()

	// stack builds the worker's stack over the main session's workspace W with
	// the worker at W/sub, answering the outside question with answer.
	stack := func(t *testing.T, answer string) (w string, exec func(call agentcore.ToolCall) *agentcore.ToolResult, asker *scriptedAsker) {
		t.Helper()
		asker = &scriptedAsker{answers: []string{answer, answer}}
		c := newOutsideCase(t, asker, outsideCaseOptions{askOutside: boolPtr(true)})
		approver := newChatApprover(chatApproverOptions{asker: asker, workspace: c.ws, dirs: c.rt.AddDirs, askOutside: true, auto: true})
		approver.SetAddDirs(c.rt.SessionAddDirs())
		cwd := filepath.Join(c.ws, "sub")
		assert.NoErr(t, os.MkdirAll(cwd, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(c.ws, "other.txt"), []byte("other\n"), 0o644))

		registry := tools.NewRegistry()
		allow := workerToolSet()
		for _, tool := range native.BuildTools(nativeEnv(cwd, c.rt.AddDirs, native.ReadDenyList{}), true) {
			if allow[tool.Name()] {
				registry.Register(tool)
			}
		}
		wa := &workerApprover{host: &workerHost{chat: approver}, cwd: cwd, clock: personal.NewPausableClock(nil),
			ch: newWorkerChanges(cwd), run: &workerRun{}}
		stackTools := &workerDenyTools{inner: tools.NewApproval(registry, wa), allow: allow, cwd: cwd}
		return c.ws, func(call agentcore.ToolCall) *agentcore.ToolResult {
			res, err := stackTools.ExecuteTool(ctx, call)
			if err != nil { // a tool failure may surface as an error: same outcome for the model
				return &agentcore.ToolResult{IsError: true, Content: err.Error()}
			}
			return res
		}, asker
	}

	t.Run("write answer lets the relative file_write run", func(t *testing.T) {
		w, exec, asker := stack(t, "w")
		res := exec(agentcore.ToolCall{CallID: "1", Name: "file_write", Arguments: map[string]any{"path": "../NOTES.md", "content": "hi\n"}})
		assert.False(t, res.IsError, res.Content)
		data, err := os.ReadFile(filepath.Join(w, "NOTES.md"))
		assert.NoErr(t, err)
		assert.Eq(t, "hi\n", string(data))
		assert.Len(t, asker.questions, 1)
		// The approved directory covers the next call: no second question.
		res = exec(agentcore.ToolCall{CallID: "2", Name: "file_write", Arguments: map[string]any{"path": "../NOTES2.md", "content": "x\n"}})
		assert.False(t, res.IsError, res.Content)
		assert.Len(t, asker.questions, 1)
	})

	t.Run("read answer lets the read run and keeps writes refused", func(t *testing.T) {
		w, exec, _ := stack(t, "r")
		res := exec(agentcore.ToolCall{CallID: "1", Name: "file_read", Arguments: map[string]any{"path": "../other.txt"}})
		assert.False(t, res.IsError, res.Content)
		assert.StrContains(t, res.Content, "other")
		res = exec(agentcore.ToolCall{CallID: "2", Name: "file_write", Arguments: map[string]any{"path": "../NOTES.md", "content": "x\n"}})
		assert.True(t, res.IsError)
		assert.StrContains(t, res.Content, "path escape")
		_, err := os.Stat(filepath.Join(w, "NOTES.md"))
		assert.True(t, os.IsNotExist(err))
	})
}

package personal

import (
	"context"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// aliasCallTool records the call names it ran under.
type aliasCallTool struct {
	name string
	seen []string
}

func (t *aliasCallTool) Name() string        { return t.name }
func (t *aliasCallTool) Description() string { return "alias test tool" }
func (t *aliasCallTool) Schema() agentcore.ToolSchema {
	return agentcore.ToolSchema{Name: t.name, InputSchema: map[string]any{"type": "object"}}
}
func (t *aliasCallTool) Execute(_ context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	t.seen = append(t.seen, call.Name)
	return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, Content: "ok"}, nil
}

// TestResolveToolName: the runner resolves a known alias to the suga tool,
// leaves an unknown name alone, and never shadows a tool registered under the
// called name itself.
func TestResolveToolName(t *testing.T) {
	reg := tools.NewRegistry()
	reg.Register(&aliasCallTool{name: "file_read"})
	reg.Register(&aliasCallTool{name: "read"})
	r := &Runner{cfg: Config{Tools: reg}}

	assert.Eq(t, "read", r.resolveToolName("read"))      // the real tool wins
	assert.Eq(t, "file_grep", r.resolveToolName("grep")) // no tool named grep: alias to file_grep
	assert.Eq(t, "deploy", r.resolveToolName("deploy"))

	r.cfg.Tools = nil
	assert.Eq(t, "read", r.resolveToolName("read"), "no registry: no alias")
}

// TestRunnerExecutesAliasedToolName: a model call named read runs the session's
// file_read tool, and the registry still lists only the real tool name.
func TestRunnerExecutesAliasedToolName(t *testing.T) {
	repo := openObserveRepo(t)
	reg := tools.NewRegistry()
	fileRead := &aliasCallTool{name: "file_read"}
	reg.Register(fileRead)
	provider := &captureProvider{steps: []*agentcore.GenerateResult{
		{ToolCalls: []agentcore.ToolCall{{CallID: "c1", Name: "read", Arguments: map[string]any{"path": "a.go"}}},
			FinishReason: agentcore.FinishToolCalls},
		{Content: "done", FinishReason: agentcore.FinishFinal},
	}}
	runner, err := New(Config{Repository: repo, Tools: reg, Provider: provider})
	assert.Require(t, assert.NoErr(t, err))
	res, err := runner.Run(context.Background(), RunRequest{Prompt: "读一下 a.go"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, RunCompleted, res.State)
	assert.Eq(t, []string{"file_read"}, fileRead.seen)
}

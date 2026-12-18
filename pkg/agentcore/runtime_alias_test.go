package agentcore

import (
	"context"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// TestRuntime_ResolveToolName: a configured resolver rewrites a model's tool
// name before anything sees the call: the tool executes under the real name and
// the transcript stored for the next request names it too. A name the resolver
// leaves unchanged runs as before.
func TestRuntime_ResolveToolName(t *testing.T) {
	store := newRuntimeTestStorage()
	reg := tools.NewRegistry()
	tool := &runtimeTestTool{name: "file_read", result: &ToolResult{Content: "read-ok"}}
	reg.MustRegister(tool)
	provider := &runtimeTestProvider{results: []*GenerateResult{
		{ToolCalls: []ToolCall{{CallID: "call-1", Name: "read", Arguments: map[string]any{"path": "a.go"}}},
			FinishReason: FinishToolCalls},
		{Content: "done", FinishReason: FinishFinal},
	}}
	runtime := New(Config{
		Provider: provider, Storage: store, Tools: reg,
		PromptBuilder: runtimeTestPromptBuilder{}, ContextBuilder: runtimeTestContextBuilder{},
		ResolveToolName: func(name string) string {
			if name == "read" {
				return "file_read"
			}
			return name
		},
	})
	result, err := runtime.Run(context.Background(), RunInput{RunID: "run-tool-alias", Instruction: "read a.go"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, RunCompleted, result.Status)
	assert.Require(t, assert.Eq(t, 1, len(tool.calls)))
	assert.Eq(t, "file_read", tool.calls[0].Name)
	// The next request carries the assistant tool call and the result under the
	// real tool name, matching the tool the model sees in the schemas.
	assert.Require(t, assert.Eq(t, 2, len(provider.calls)))
	msgs := provider.calls[1].Messages
	assert.Require(t, assert.Eq(t, 3, len(msgs)))
	assert.Require(t, assert.NotNil(t, msgs[1].ToolCall))
	assert.Eq(t, "file_read", msgs[1].ToolCall.Name)
	assert.Require(t, assert.NotNil(t, msgs[2].ToolCall))
	assert.Eq(t, "file_read", msgs[2].ToolCall.Name)
}

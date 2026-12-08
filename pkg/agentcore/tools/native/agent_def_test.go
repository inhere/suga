package native

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// agentGoldenFile holds the Schema (which includes the Description) of the agent
// tool in four configurations, generated on baseline commit 76ac0236 (before
// SetDefinitions existed) in a scratch checkout outside the repository.
const agentGoldenFile = "testdata/agent_schema_baseline_76ac0236.json"

// agentGoldenVariants builds the configurations without ever calling
// SetDefinitions: the baseline replay.
func agentGoldenVariants(t *testing.T) map[string]api.ToolSchema {
	t.Helper()
	plain := NewAgentTool(&fakeAgents{})
	withTasks := NewAgentTool(&fakeAgents{})
	withTasks.SetTasks(newAgentTaskManager(t, tasks.Limits{}))
	full := NewAgentTool(&fakeAgents{})
	full.SetTasks(newAgentTaskManager(t, tasks.Limits{}))
	full.SetWorker(true)
	full.SetModels([]string{"a/m1", "b/m2"})
	models := NewAgentTool(&fakeAgents{})
	models.SetModels([]string{"a/m1", "b/m2"})
	return map[string]api.ToolSchema{"plain": plain.Schema(), "tasks": withTasks.Schema(),
		"full": full.Schema(), "models": models.Schema()}
}

// TestAgentSchemaBaseline: with no definitions the schema is byte-identical to
// the baseline's. SUGA_GOLDEN_WRITE=<path> writes the file instead (used once,
// on the baseline checkout).
func TestAgentSchemaBaseline(t *testing.T) {
	got, err := json.MarshalIndent(agentGoldenVariants(t), "", "  ")
	assert.NoErr(t, err)
	if out := os.Getenv("SUGA_GOLDEN_WRITE"); out != "" {
		assert.NoErr(t, os.WriteFile(out, append(got, '\n'), 0o644))
		return
	}
	want, err := os.ReadFile(filepath.FromSlash(agentGoldenFile))
	assert.NoErr(t, err)
	assert.Eq(t, strings.TrimSpace(string(want)), string(got))

	// An empty or nil list is "no definitions" too.
	tool := NewAgentTool(&fakeAgents{})
	tool.SetDefinitions([]AgentChoice{})
	one, _ := json.Marshal(tool.Schema())
	base, _ := json.Marshal(NewAgentTool(&fakeAgents{}).Schema())
	assert.Eq(t, string(base), string(one))
}

func agentProps(tool *AgentTool) map[string]any {
	return tool.Schema().InputSchema["properties"].(map[string]any)
}

func TestAgentDefinitions(t *testing.T) {
	t.Run("schema lists definitions sorted, one line each", func(t *testing.T) {
		tool := NewAgentTool(&fakeAgents{})
		tool.SetDefinitions([]AgentChoice{{Name: "zed", Description: "last\none"}, {Name: "alpha", Description: "first"}})
		prop := agentProps(tool)["agent"].(map[string]any)
		assert.Eq(t, "string", prop["type"])
		assert.Eq(t, []any{"alpha", "zed"}, prop["enum"])
		desc := prop["description"].(string)
		assert.True(t, strings.HasSuffix(desc, "\nalpha: first\nzed: last one"))
		assert.NotContains(t, desc, "suga agent ls")
	})
	t.Run("more than 20 keeps the first 20 by name and points at agent ls", func(t *testing.T) {
		var in []AgentChoice
		for i := 29; i >= 0; i-- { // unsorted input
			in = append(in, AgentChoice{Name: fmt.Sprintf("d%02d", i), Description: "x"})
		}
		tool := NewAgentTool(&fakeAgents{})
		tool.SetDefinitions(in)
		prop := agentProps(tool)["agent"].(map[string]any)
		enum := prop["enum"].([]any)
		assert.Len(t, enum, 20)
		assert.Eq(t, "d00", enum[0])
		assert.Eq(t, "d19", enum[19])
		desc := prop["description"].(string)
		assert.Contains(t, desc, "\nd19: x")
		assert.NotContains(t, desc, "d20")
		assert.Contains(t, desc, "suga agent ls")
		// Exactly 20 is not "more".
		tool.SetDefinitions(in[10:])
		assert.NotContains(t, agentProps(tool)["agent"].(map[string]any)["description"], "suga agent ls")
	})
	t.Run("description is cut to 120 characters", func(t *testing.T) {
		tool := NewAgentTool(&fakeAgents{})
		tool.SetDefinitions([]AgentChoice{{Name: "a", Description: strings.Repeat("字", 130)}})
		desc := agentProps(tool)["agent"].(map[string]any)["description"].(string)
		assert.True(t, strings.HasSuffix(desc, "\na: "+strings.Repeat("字", 120)))
	})
	t.Run("the input slice is copied", func(t *testing.T) {
		in := []AgentChoice{{Name: "b", Description: "x"}, {Name: "a", Description: "y"}}
		tool := NewAgentTool(&fakeAgents{})
		tool.SetDefinitions(in)
		assert.Eq(t, "b", in[0].Name) // not sorted in place
		in[0].Name = "changed"
		assert.Eq(t, []any{"a", "b"}, agentProps(tool)["agent"].(map[string]any)["enum"])
	})
	t.Run("nil resets a previous list", func(t *testing.T) {
		tool := NewAgentTool(&fakeAgents{})
		tool.SetDefinitions([]AgentChoice{{Name: "a"}})
		tool.SetDefinitions(nil)
		_, has := agentProps(tool)["agent"]
		assert.False(t, has)
	})
}

func TestAgentDefinitionExecute(t *testing.T) {
	run := func(tool *AgentTool, args map[string]any) (*api.ToolResult, error) {
		return tool.Execute(api.WithSessionID(context.Background(), "s1"), api.ToolCall{CallID: "c7", Name: "agent", Arguments: args})
	}
	report := AgentReport{SessionID: "sess_c", Report: "done", Stop: "final", Agent: "reviewer"}

	t.Run("fork with agent is refused before the session is touched", func(t *testing.T) {
		fa := &fakeAgents{}
		tool := NewAgentTool(fa)
		tool.SetTasks(newAgentTaskManager(t, tasks.Limits{}))
		_, err := run(tool, map[string]any{"type": "fork", "agent": "reviewer", "description": "d", "prompt": "p"})
		assert.Require(t, assert.Err(t, err))
		assert.Contains(t, err.Error(), "fork")
		assert.Empty(t, fa.requests())
	})
	t.Run("the name reaches the request, the result and the footer", func(t *testing.T) {
		fa := &fakeAgents{rep: report}
		tool := NewAgentTool(fa)
		res, err := run(tool, map[string]any{"type": "explore", "agent": " reviewer ", "description": "d", "prompt": "p"})
		assert.NoErr(t, err)
		assert.Eq(t, "reviewer", fa.requests()[0].Agent)
		assert.Eq(t, "reviewer", res.Metadata["agent"])
		assert.Contains(t, res.Content, "[sub-agent sess_c · explore · reviewer · ")
	})
	t.Run("no definition keeps the footer and metadata as they were", func(t *testing.T) {
		rep := report
		rep.Agent = ""
		tool := NewAgentTool(&fakeAgents{rep: rep})
		res, err := run(tool, map[string]any{"description": "d", "prompt": "p"})
		assert.NoErr(t, err)
		_, has := res.Metadata["agent"]
		assert.False(t, has)
		assert.Contains(t, res.Content, "[sub-agent sess_c · 0 steps")
	})
	t.Run("background: started result and task end carry the name", func(t *testing.T) {
		m := newAgentTaskManager(t, tasks.Limits{})
		tool := NewAgentTool(&fakeAgents{rep: report})
		tool.SetTasks(m)
		res, err := run(tool, map[string]any{"agent": "reviewer", "description": "d", "prompt": "p", "background": true})
		assert.NoErr(t, err)
		assert.Eq(t, "reviewer", res.Metadata["agent"])
		info, how, err := m.Wait(api.WithSessionID(context.Background(), "s1"), "s1", res.Metadata["task_id"].(string), 5*time.Second)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, tasks.WaitEnded, how)
		assert.Eq(t, "reviewer", info.Labels["agent"])
	})
}

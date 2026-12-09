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
// SetDefinitions existed) in a scratch checkout outside the repository. The
// description text was changed on purpose afterwards (suga-q864 T4: supervision
// hints), so the file was regenerated with SUGA_GOLDEN_WRITE into this new
// baseline; agentGoldenPrevFile is the 76ac0236 one, kept for comparison.
const agentGoldenFile = "testdata/agent_schema_baseline_supervisor.json"

// agentGoldenPrevFile is the baseline before the supervisor wording (suga-q864
// T4); its description text is what the length budget below is measured from.
const agentGoldenPrevFile = "testdata/agent_schema_baseline_76ac0236.json"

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

// maxDescriptionGrowth is the budget the supervisor hints (suga-q864 T4) may add
// to the agent tool description: the design allows 400 characters in total.
const maxDescriptionGrowth = 400

// stripDescriptionText removes every description text from a decoded schema
// document and collects the strings it removed. Only keys "Description" (the
// tool's own) and "description" (an argument's) that hold a string are removed:
// the argument named "description" holds an object, so it stays.
func stripDescriptionText(v any, texts map[string]bool) {
	switch node := v.(type) {
	case map[string]any:
		for key, child := range node {
			if s, ok := child.(string); ok && (key == "Description" || key == "description") {
				texts[s] = true
				delete(node, key)
				continue
			}
			stripDescriptionText(child, texts)
		}
	case []any:
		for _, child := range node {
			stripDescriptionText(child, texts)
		}
	}
}

// goldenView is what a golden file says once the description texts are gone.
type goldenView struct {
	// stripped is the document without any description text.
	stripped string
	// chars is the total length of the distinct description texts of a variant.
	chars map[string]int
}

// readGolden decodes a golden file, strips the description texts of every
// variant (re-marshaling the rest) and sums the distinct texts of each variant
// once: a variant lists its tool description and each argument description a
// single time, so nothing is counted twice inside one variant.
func readGolden(t *testing.T, file string) goldenView {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(file))
	assert.NoErr(t, err)
	var doc map[string]any
	assert.NoErr(t, json.Unmarshal(data, &doc))
	view := goldenView{chars: map[string]int{}}
	for name, variant := range doc {
		texts := map[string]bool{}
		stripDescriptionText(variant, texts)
		for s := range texts {
			view.chars[name] += len(s)
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	assert.NoErr(t, err)
	view.stripped = string(out)
	return view
}

// TestAgentSchemaDescriptionGrowth: the supervisor wording (suga-q864 T4) changes
// the description on purpose, so the new baseline differs from the old one in the
// description texts only, and by at most maxDescriptionGrowth characters.
func TestAgentSchemaDescriptionGrowth(t *testing.T) {
	prev := readGolden(t, agentGoldenPrevFile)
	cur := readGolden(t, agentGoldenFile)
	assert.Eq(t, prev.stripped, cur.stripped)

	// The same four variants exist before and after, and each one repeats the
	// sentences the others have (plain, tasks, models, full); summing every
	// variant would count the fixed sentences up to four times. "full" carries
	// all of them (tasks and worker, hence every property), so its growth is the
	// added text counted once.
	grew := cur.chars["full"] - prev.chars["full"]
	assert.True(t, grew <= maxDescriptionGrowth, fmt.Sprintf("description text grew by %d characters, limit %d", grew, maxDescriptionGrowth))
	t.Logf("description text grew by %d characters (limit %d)", grew, maxDescriptionGrowth)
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

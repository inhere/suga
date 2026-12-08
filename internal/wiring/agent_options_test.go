package wiring

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
	toolsmcp "github.com/inhere/suga/pkg/agentcore/tools/mcp"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// agentTestAllow is the whitelist the capability table uses: native tools, two
// late-registered ones (memory, agent), an MCP tool in server/tool form, a name
// that read-only mode never registers (file_write) and one nothing registers.
var agentTestAllow = []string{"file_read", "file_write", "shell_exec", "memory", "agent", "srv/srv_a", "never_registered"}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

// openAgentRuntime opens a runtime with one stub MCP server (srv: srv_a and
// srv_b) and returns the final base registry's tool names.
func openAgentRuntime(t *testing.T, opts Options) []string {
	t.Helper()
	setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k"}})
	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	restore := swapMCPProviderFactoryForTest(func(_ context.Context, settings toolsmcp.ServerSettings) (capabilityToolProvider, error) {
		return toolsmcp.NewProviderForTools(settings.ID, []api.Tool{newServerStubTool("srv", "srv_a"), newServerStubTool("srv", "srv_b")}, nil), nil
	})
	t.Cleanup(restore)
	opts.Workspace, opts.RuleCWD = t.TempDir(), t.TempDir()
	opts.Approver = tools.ApproverFunc(func(context.Context, api.ToolCall, api.Tool) error { return nil })
	opts.Servers = []toolsmcp.ServerSettings{{ID: "srv", Command: "x"}}
	rt, err := Open(context.Background(), opts)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = rt.Close() })
	return rt.Registry.List()
}

// TestAgentToolsSubset is the capability table: for every place a session or a
// child gets its tools, the set with an agent whitelist is a subset of the set
// without it (the safety invariant: --agent never adds a capability), and it is
// exactly base intersect whitelist.
func TestAgentToolsSubset(t *testing.T) {
	assertSubset := func(t *testing.T, base, with, allow []string, matches func(name string) bool) {
		t.Helper()
		for _, name := range with {
			assert.True(t, slices.Contains(base, name), "agent set has %s which the base set lacks", name)
		}
		var want []string
		for _, name := range base {
			if matches(name) {
				want = append(want, name)
			}
		}
		assert.Eq(t, sortedCopy(want), sortedCopy(with))
	}
	inAllow := func(name string) bool {
		return slices.Contains(agentTestAllow, name) || (name == "srv_a" && slices.Contains(agentTestAllow, "srv/srv_a"))
	}
	t.Run("main session, writable build, MCP and late tools", func(t *testing.T) {
		resetConfig(t)
		base := openAgentRuntime(t, Options{AllowWrite: true})
		with := openAgentRuntime(t, Options{AllowWrite: true, Agent: AgentOptions{Name: "a", Tools: agentTestAllow}})
		for _, name := range []string{"memory", "agent", "srv_a", "srv_b", "update_plan"} {
			assert.Contains(t, base, name) // the base really has what the table filters
		}
		assertSubset(t, base, with, agentTestAllow, inAllow)
		assert.Contains(t, with, "srv_a")
		assert.NotContains(t, with, "srv_b")
		assert.NotContains(t, with, "update_plan")
	})
	t.Run("main session, read-only CLI with the MCP path", func(t *testing.T) {
		resetConfig(t)
		base := openAgentRuntime(t, Options{CLIMode: true, ReadOnly: true})
		with := openAgentRuntime(t, Options{CLIMode: true, ReadOnly: true, Agent: AgentOptions{Name: "a", Tools: agentTestAllow}})
		assert.Contains(t, base, "srv_b")
		assertSubset(t, base, with, agentTestAllow, inAllow)
		// file_write is whitelisted but a read-only session never registers it:
		// a whitelist cannot add it.
		assert.NotContains(t, with, "file_write")
		assert.NotContains(t, with, "shell_exec")
	})
	t.Run("an empty-but-set whitelist differs from none", func(t *testing.T) {
		resetConfig(t)
		base := openAgentRuntime(t, Options{AllowWrite: true})
		none := openAgentRuntime(t, Options{AllowWrite: true, Agent: AgentOptions{Tools: nil}})
		assert.Eq(t, sortedCopy(base), sortedCopy(none))
	})
	t.Run("tools.disabled still wins over the whitelist", func(t *testing.T) {
		resetConfig(t)
		assert.NoErr(t, gkconfig.Set("tools.disabled", []string{"shell_exec", "memory"}))
		with := openAgentRuntime(t, Options{AllowWrite: true, Agent: AgentOptions{Name: "a", Tools: agentTestAllow}})
		assert.NotContains(t, with, "shell_exec")
		assert.NotContains(t, with, "memory")
		assert.Contains(t, with, "file_read")
	})
	t.Run("sub-agent kinds", func(t *testing.T) {
		resetConfig(t)
		ws := t.TempDir()
		for _, kind := range []string{native.AgentExplore, native.AgentResearch} {
			base, err := (&subAgents{workspace: ws}).toolRegistry(kind, nil)
			assert.Require(t, assert.NoErr(t, err))
			with, err := (&subAgents{workspace: ws, agentTools: []string{"file_read", "web_fetch", "shell_exec", "file_write"}}).toolRegistry(kind, nil)
			assert.Require(t, assert.NoErr(t, err))
			assertSubset(t, base.List(), with.List(), nil, func(name string) bool {
				return slices.Contains([]string{"file_read", "web_fetch", "shell_exec", "file_write"}, name)
			})
			assert.Contains(t, with.List(), "file_read")
			assert.NotContains(t, with.List(), "file_grep")
		}
	})
}

// workerRequestTools runs one worker with the given whitelist and returns the
// tool names its first model request offers.
func workerRequestTools(t *testing.T, agentTools []string) []string {
	t.Helper()
	workspace := manifestConfig(t)
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	srv, bodies := sendServer(t, nil, nil)
	setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
	s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 4},
		worker: &workerHost{origin: tools.NewExternalOrigin()}, agentTools: agentTools}
	_, err := s.RunAgent(context.Background(), native.AgentRequest{Type: native.AgentWorker, Description: "d", Prompt: "do it"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.True(t, len(*bodies) > 0))
	var req struct {
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	assert.NoErr(t, json.Unmarshal([]byte((*bodies)[0]), &req))
	var names []string
	for _, tool := range req.Tools {
		names = append(names, tool.Function.Name)
	}
	return names
}

func TestAgentToolsWorker(t *testing.T) {
	base := workerRequestTools(t, nil)
	with := workerRequestTools(t, []string{"file_read", "shell_exec", "memory"})
	assert.Contains(t, base, "file_write")
	for _, name := range with {
		assert.Contains(t, base, name)
	}
	assert.Eq(t, []string{"file_read", "shell_exec"}, sortedCopy(with))
}

func TestAgentKnownTool(t *testing.T) {
	assert.True(t, KnownToolName("file_read"))
	assert.True(t, KnownToolName("memory"))
	assert.True(t, KnownToolName("srv/tool"))
	assert.False(t, KnownToolName("file_reed"))
	assert.NoErr(t, CheckAgentTools([]string{"file_read", "agent"}))
	assert.ErrMsgContains(t, CheckAgentTools([]string{"file_read", "nope"}), "unknown tool nope")
}

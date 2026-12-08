package wiring

import (
	"context"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// dispatchSetup configures two providers (openai with a fallback gpt-4.1, other
// with model m1) and returns the workspace and the switchable model set.
func dispatchSetup(t *testing.T, baseA, baseOther string) (string, map[string]appconfig.ModelSpec) {
	t.Helper()
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	workspace := manifestConfig(t) // model openai/gpt-4o, fallback openai/gpt-4.1
	setProviders(t, map[string]any{
		"openai": map[string]any{"type": "openai", "api_key": "k1", "base_url": baseA},
		"other": map[string]any{"type": "openai", "api_key": "k2", "base_url": baseOther,
			"models": map[string]any{"m1": map[string]any{}}},
	})
	assert.NoErr(t, gkconfig.Set("fallback_models", []string{"gpt-4.1"}))
	_, specs, err := configuredModelOptions("")
	assert.Require(t, assert.NoErr(t, err))
	return workspace, specs
}

// TestDispatchError: the one rule that decides whether a definition can be
// dispatched: its model must be in the switchable set (after normalizing) and
// its tools must meet at least one offered type's cap.
func TestDispatchError(t *testing.T) {
	_, specs := dispatchSetup(t, "http://127.0.0.1:1/v1", "http://127.0.0.1:1/v1")
	explore := []string{native.AgentExplore, native.AgentResearch}
	cases := []struct {
		name    string
		def     agentdef.Definition
		env     dispatchEnv
		wantErr string // "" = dispatchable; else a substring of the reason
	}{
		{"no model, no tools", agentdef.Definition{Name: "a"}, dispatchEnv{types: explore, models: specs}, ""},
		{"model in the set", agentdef.Definition{Name: "a", Model: "other/m1"}, dispatchEnv{types: explore, models: specs}, ""},
		{"a bare model id normalizes first", agentdef.Definition{Name: "a", Model: "gpt-4.1"}, dispatchEnv{types: explore, models: specs}, ""},
		{"model outside the set", agentdef.Definition{Name: "a", Model: "openai/not-listed"}, dispatchEnv{types: explore, models: specs}, "switchable model set"},
		{"model that does not resolve", agentdef.Definition{Name: "a", Model: "nope/x"}, dispatchEnv{types: explore, models: specs}, "model"},
		{"tools meet the type cap", agentdef.Definition{Name: "a", Tools: []string{"file_read", "shell_exec"}}, dispatchEnv{types: explore, models: specs}, ""},
		{"tools beyond every offered type", agentdef.Definition{Name: "a", Tools: []string{"shell_exec"}}, dispatchEnv{types: explore, models: specs}, "nothing"},
		{"worker offers shell_exec", agentdef.Definition{Name: "a", Tools: []string{"shell_exec"}},
			dispatchEnv{types: append([]string{native.AgentWorker}, explore...), models: specs}, ""},
		{"web tools reach research only", agentdef.Definition{Name: "a", Tools: []string{"web_fetch"}}, dispatchEnv{types: explore, models: specs}, ""},
		{"the main session whitelist narrows too", agentdef.Definition{Name: "a", Tools: []string{"file_read"}},
			dispatchEnv{types: explore, models: specs, parentTools: []string{"web_fetch"}}, "nothing"},
		{"tools.disabled leaves nothing", agentdef.Definition{Name: "a", Tools: []string{"file_read"}},
			dispatchEnv{types: []string{native.AgentExplore}, models: specs, disabled: []string{"file_read"}}, "nothing"},
		{"read-only never counts worker", agentdef.Definition{Name: "a", ReadOnly: boolPtr(true)},
			dispatchEnv{types: []string{native.AgentWorker}, models: specs}, "nothing"},
		{"not read-only counts worker", agentdef.Definition{Name: "a", ReadOnly: boolPtr(false)},
			dispatchEnv{types: []string{native.AgentWorker}, models: specs}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := dispatchError(c.def, c.env)
			if c.wantErr == "" {
				assert.Eq(t, "", got)
				return
			}
			assert.StrContains(t, got, c.wantErr)
		})
	}
}

// TestDispatchReasons: `agent ls` calls it with the default configuration.
func TestDispatchReasons(t *testing.T) {
	dispatchSetup(t, "http://127.0.0.1:1/v1", "http://127.0.0.1:1/v1")
	got, err := DispatchReasons("", []agentdef.Definition{
		{Name: "ok"},
		{Name: "far-model", Model: "openai/not-listed"},
		{Name: "no-tools", Tools: []string{"memory"}},
	})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "", got["ok"])
	assert.StrContains(t, got["far-model"], "switchable")
	assert.StrContains(t, got["no-tools"], "nothing")
	assert.Len(t, got, 3)
}

// TestPickDefinition: the refusals of one call, all before a child session.
func TestPickDefinition(t *testing.T) {
	_, specs := dispatchSetup(t, "http://127.0.0.1:1/v1", "http://127.0.0.1:1/v1")
	env := dispatchEnv{types: []string{native.AgentExplore, native.AgentWorker}, models: specs, parentTools: []string{"file_read", "file_write"}}
	s := &subAgents{dispatchEnv: env, dispatch: []agentdef.Definition{
		{Name: "reviewer", ReadOnly: boolPtr(true), Tools: []string{"file_read"}},
		{Name: "writer", Tools: []string{"file_write"}},
	}}
	t.Run("no agent argument", func(t *testing.T) {
		d, err := s.pickDefinition(native.AgentRequest{Type: native.AgentExplore})
		assert.NoErr(t, err)
		assert.Nil(t, d)
	})
	t.Run("a known name", func(t *testing.T) {
		d, err := s.pickDefinition(native.AgentRequest{Type: native.AgentExplore, Agent: "reviewer"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "reviewer", d.name())
		assert.Eq(t, []string{"file_read"}, d.tools())
		assert.Eq(t, map[string]any{"name": "reviewer", "source": " "}, d.meta())
	})
	t.Run("unknown name", func(t *testing.T) {
		_, err := s.pickDefinition(native.AgentRequest{Type: native.AgentExplore, Agent: "ghost"})
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "ghost")
	})
	t.Run("read-only definition on a worker", func(t *testing.T) {
		_, err := s.pickDefinition(native.AgentRequest{Type: native.AgentWorker, Agent: "reviewer"})
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "reviewer")
		assert.StrContains(t, err.Error(), "worker")
	})
	t.Run("empty intersection for this type", func(t *testing.T) {
		// writer's file_write is outside explore's cap but inside worker's.
		_, err := s.pickDefinition(native.AgentRequest{Type: native.AgentExplore, Agent: "writer"})
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "explore")
		_, err = s.pickDefinition(native.AgentRequest{Type: native.AgentWorker, Agent: "writer"})
		assert.NoErr(t, err)
	})
	t.Run("fork never takes a definition", func(t *testing.T) {
		_, err := s.pickDefinition(native.AgentRequest{Type: native.AgentFork, Agent: "reviewer"})
		assert.Err(t, err)
	})
}

// TestSubAgentDispatchRun runs real child Runners against scripted models: the
// tool table, the system prompt, the model and the session Meta of a child that
// was started with a definition.
func TestSubAgentDispatchRun(t *testing.T) {
	srvA, bodiesA := scriptedChildServer(t, nil)
	srvOther, bodiesOther := scriptedChildServer(t, nil)
	workspace, specs := dispatchSetup(t, srvA.URL, srvOther.URL)
	defs := []agentdef.Definition{
		{Name: "reviewer", Description: "reads", Prompt: "REVIEWER-BODY-TEXT", Tools: []string{"file_read", "shell_exec"},
			Source: agentdef.Source{Kind: agentdef.SourceUser, Path: "/x/reviewer.md"}},
		{Name: "picky", Model: "other/m1", Prompt: "PICKY-BODY"},
	}
	newSub := func(types ...string) *subAgents {
		return &subAgents{workspace: workspace, ruleCWD: workspace, modelSpecs: specs, settings: appconfig.AgentSettings{MaxSteps: 4},
			dispatch: defs, dispatchEnv: dispatchEnv{types: types, models: specs}}
	}
	run := func(t *testing.T, s *subAgents, req native.AgentRequest) (native.AgentReport, error) {
		t.Helper()
		req.Description, req.Prompt = "d", "do it"
		return s.RunAgent(context.Background(), req)
	}
	lastBody := func(bodies *[]string) string { return (*bodies)[len(*bodies)-1] }

	t.Run("without a definition the child is as before", func(t *testing.T) {
		rep, err := run(t, newSub(native.AgentExplore), native.AgentRequest{Type: native.AgentExplore})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "", rep.Agent)
		body := lastBody(bodiesA)
		assert.StrContains(t, body, `"name":"file_grep"`)
		assert.NotContains(t, body, "REVIEWER-BODY-TEXT")
		name, err := SessionAgent(context.Background(), rep.SessionID)
		assert.NoErr(t, err)
		assert.Eq(t, "", name)
	})
	t.Run("tools narrow to the definition, prompt and Meta follow", func(t *testing.T) {
		rep, err := run(t, newSub(native.AgentExplore), native.AgentRequest{Type: native.AgentExplore, Agent: "reviewer"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "reviewer", rep.Agent)
		body := lastBody(bodiesA)
		// Explore's cap meets file_read; shell_exec is outside it and file_grep
		// outside the definition: neither is offered.
		assert.StrContains(t, body, `"name":"file_read"`)
		assert.NotContains(t, body, `"name":"file_grep"`)
		assert.NotContains(t, body, `"name":"shell_exec"`)
		assert.StrContains(t, body, "REVIEWER-BODY-TEXT")
		name, err := SessionAgent(context.Background(), rep.SessionID)
		assert.NoErr(t, err)
		assert.Eq(t, "reviewer", name)
	})
	t.Run("the main session whitelist narrows as well", func(t *testing.T) {
		s := newSub(native.AgentExplore)
		s.agentTools = []string{"file_grep", "file_list"}
		s.dispatchEnv.parentTools = s.agentTools
		s.dispatch = []agentdef.Definition{{Name: "wide", Tools: []string{"file_grep", "file_read"}}}
		_, err := run(t, s, native.AgentRequest{Type: native.AgentExplore, Agent: "wide"})
		assert.Require(t, assert.NoErr(t, err))
		body := lastBody(bodiesA)
		assert.StrContains(t, body, `"name":"file_grep"`)
		assert.NotContains(t, body, `"name":"file_read"`)
		assert.NotContains(t, body, `"name":"file_list"`)
	})
	t.Run("a worker narrows to the definition too", func(t *testing.T) {
		s := newSub(native.AgentWorker)
		s.worker = &workerHost{origin: tools.NewExternalOrigin()}
		s.dispatch = []agentdef.Definition{{Name: "scribe", Tools: []string{"file_read", "file_write"}, Prompt: "SCRIBE-BODY"}}
		rep, err := run(t, s, native.AgentRequest{Type: native.AgentWorker, Agent: "scribe"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "scribe", rep.Agent)
		body := lastBody(bodiesA)
		assert.StrContains(t, body, `"name":"file_write"`)
		assert.NotContains(t, body, `"name":"shell_exec"`)
		assert.NotContains(t, body, `"name":"file_edit"`)
		assert.StrContains(t, body, "SCRIBE-BODY")
	})
	t.Run("model: per-call > definition > agents.model > parent; --model does not rewrite", func(t *testing.T) {
		s := newSub(native.AgentExplore)
		s.mainModel = "openai/gpt-4.1" // the main session's --model
		rep, err := run(t, s, native.AgentRequest{Type: native.AgentExplore, Agent: "picky"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "other/m1", rep.Model)
		assert.True(t, rep.ModelChanged)
		assert.NotEmpty(t, *bodiesOther)

		// agents.model is below the definition's.
		s.settings.Model = "openai/gpt-4.1"
		rep, err = run(t, s, native.AgentRequest{Type: native.AgentExplore, Agent: "picky"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "other/m1", rep.Model)

		// The per-call model is above it.
		rep, err = run(t, s, native.AgentRequest{Type: native.AgentExplore, Agent: "picky", Model: "openai/gpt-4.1"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "openai/gpt-4.1", rep.Model)
		assert.False(t, rep.ModelChanged) // it equals the default sub-agent model here

		// Without a definition model agents.model applies.
		rep, err = run(t, s, native.AgentRequest{Type: native.AgentExplore, Agent: "reviewer"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "openai/gpt-4.1", rep.Model)
	})
	t.Run("refusals start no child session", func(t *testing.T) {
		before := len(*bodiesA)
		for name, req := range map[string]native.AgentRequest{
			"unknown":      {Type: native.AgentExplore, Agent: "ghost"},
			"empty":        {Type: native.AgentExplore, Agent: "scribe"},
			"readonly+wkr": {Type: native.AgentWorker, Agent: "ro"},
		} {
			s := newSub(native.AgentExplore, native.AgentWorker)
			s.worker = &workerHost{origin: tools.NewExternalOrigin()}
			s.dispatch = []agentdef.Definition{{Name: "scribe", Tools: []string{"file_write"}},
				{Name: "ro", ReadOnly: boolPtr(true)}}
			rep, err := run(t, s, req)
			assert.Err(t, err, name)
			assert.Eq(t, "failed", rep.Stop, name)
			assert.Eq(t, "", rep.SessionID, name)
		}
		assert.Eq(t, before, len(*bodiesA))
	})
}

// TestWireDispatch: the runtime hands the agent tool and the sub-agents only the
// definitions that pass dispatchError with this session's real env; worker
// counts only when wireWorker turned it on.
func TestWireDispatch(t *testing.T) {
	_, specs := dispatchSetup(t, "http://127.0.0.1:1/v1", "http://127.0.0.1:1/v1")
	defs := []agentdef.Definition{
		{Name: "writer", Description: "writes", Tools: []string{"file_write"}},
		{Name: "reader", Description: "reads"},
		{Name: "far", Description: "bad model", Model: "openai/not-listed"},
	}
	enum := func(tool *native.AgentTool) any {
		prop, ok := tool.Schema().InputSchema["properties"].(map[string]any)["agent"].(map[string]any)
		if !ok {
			return nil
		}
		return prop["enum"]
	}
	t.Run("worker off: only the definitions explore/research can serve", func(t *testing.T) {
		sa, tool := &subAgents{}, native.NewAgentTool(nil)
		wireDispatch(sa, tool, defs, nil, specs)
		assert.Eq(t, []any{"reader"}, enum(tool))
		assert.Len(t, sa.dispatch, 1)
	})
	t.Run("worker on adds the writers", func(t *testing.T) {
		sa, tool := &subAgents{worker: &workerHost{}}, native.NewAgentTool(nil)
		wireDispatch(sa, tool, defs, nil, specs)
		assert.Eq(t, []any{"reader", "writer"}, enum(tool))
	})
	t.Run("nothing to wire leaves the schema alone", func(t *testing.T) {
		tool := native.NewAgentTool(nil)
		wireDispatch(nil, tool, defs, nil, specs)         // agents.enabled: false
		wireDispatch(&subAgents{}, tool, nil, nil, specs) // no definitions
		assert.Nil(t, enum(tool))
	})
	t.Run("manifest: explore and research only", func(t *testing.T) {
		tool := native.NewAgentTool(nil)
		manifestDispatch(tool, defs, specs)
		assert.Eq(t, []any{"reader"}, enum(tool))
	})
}

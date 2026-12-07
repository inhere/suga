package acpserver

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
)

// agentTestDefs are the definitions the stub resolver knows.
func agentTestDefs() map[string]agentdef.Effective {
	return map[string]agentdef.Effective{
		"reviewer": {Name: "reviewer", Source: agentdef.Source{Kind: agentdef.SourceProject, Path: ".suga/agents/reviewer.md"},
			ReadOnly: true, Tools: []string{"file_read"}, Prompt: "review carefully"},
		"coder": {Name: "coder", Source: agentdef.Source{Kind: agentdef.SourceUser, Path: "agents/coder.md"},
			Model: "p/def-model"},
	}
}

// agentTestOpen is the runtime factory of the agent option tests: it remembers
// the definition and the read-only flag of every opening, resolves names from
// defs (a model flag beats the definition's model, like agentdef.Resolve) and
// keeps the model switch of the session.
type agentTestOpen struct {
	mu           sync.Mutex
	opens        []*agentdef.Effective
	readOnly     []bool
	defs         map[string]agentdef.Effective
	dbPath       string
	currentModel string
}

func newAgentTestOpen(t *testing.T, defs map[string]agentdef.Effective) *agentTestOpen {
	t.Helper()
	return &agentTestOpen{defs: defs, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db")}
}

func (o *agentTestOpen) factory() OpenRuntime {
	return func(_ context.Context, _ string, readOnly bool, _ []mcp.ServerSettings, gate TurnGate, agent *agentdef.Effective) (Runtime, error) {
		o.mu.Lock()
		o.opens = append(o.opens, agent)
		o.readOnly = append(o.readOnly, readOnly)
		o.mu.Unlock()
		repo, err := store.Open(o.dbPath)
		if err != nil {
			return Runtime{}, err
		}
		runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok"))})
		if err != nil {
			_ = repo.Close()
			return Runtime{}, err
		}
		return Runtime{Runner: runner, Close: repo.Close,
			Agents: []AgentOption{
				{Name: "coder", Label: "coder (user agents/coder.md)"},
				{Name: "reviewer", Label: "reviewer (project .suga/agents/reviewer.md)"},
			},
			Models: []ModelOption{{Ref: "p/def-model", Name: "def-model"}, {Ref: "p/client-model", Name: "client-model"}},
			CurrentModel: func() string {
				o.mu.Lock()
				defer o.mu.Unlock()
				if o.currentModel != "" {
					return o.currentModel
				}
				if agent != nil {
					return agent.Model
				}
				return "p/def-model"
			},
			SwitchModel: func(_ context.Context, _ string, ref string) (string, error) {
				o.mu.Lock()
				o.currentModel = ref
				o.mu.Unlock()
				return ref, nil
			},
			LoadAgent: func(_ context.Context, name string, flags agentdef.Flags) (*agentdef.Effective, error) {
				def, ok := o.defs[name]
				if !ok {
					return nil, errors.New("agent " + name + " not found")
				}
				if flags.Model != "" {
					def.Model = flags.Model
				}
				return &def, nil
			}}, nil
	}
}

// last is the definition of the latest opening.
func (o *agentTestOpen) last() *agentdef.Effective {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.opens) == 0 {
		return nil
	}
	return o.opens[len(o.opens)-1]
}

func (o *agentTestOpen) lastReadOnly() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.readOnly) == 0 {
		return false
	}
	return o.readOnly[len(o.readOnly)-1]
}

// sessionAgentName reads Meta["agent"] of the persisted session through a fresh
// runtime over the same store.
func (o *agentTestOpen) sessionAgentName(t *testing.T, id string) string {
	t.Helper()
	rt, err := o.factory()(testCtx(t), "", true, nil, nil, nil)
	assert.NoErr(t, err)
	defer rt.close()
	model, err := rt.Runner.LoadSession(testCtx(t), id)
	assert.NoErr(t, err)
	recorded, _ := model.Meta[personal.MetaAgent].(map[string]any)
	name, _ := recorded["name"].(string)
	return name
}

// agentOptionOf returns the agent select (nil when the list has none).
func agentOptionOf(options []acp.SessionConfigOption) *acp.SessionConfigOptionSelect {
	for i := range options {
		if selectOption := options[i].Select; selectOption != nil && string(selectOption.Id) == configOptionAgent {
			return selectOption
		}
	}
	return nil
}

func modeOptionOf(options []acp.SessionConfigOption) *acp.SessionConfigOptionSelect {
	for i := range options {
		if selectOption := options[i].Select; selectOption != nil && string(selectOption.Id) == configOptionMode {
			return selectOption
		}
	}
	return nil
}

func modelOptionOf(options []acp.SessionConfigOption) *acp.SessionConfigOptionSelect {
	for i := range options {
		if selectOption := options[i].Select; selectOption != nil && string(selectOption.Id) == configOptionModel {
			return selectOption
		}
	}
	return nil
}

// selectOption is one config option request of a client.
func selectOption(sessionID acp.SessionId, configID, value string) acp.SetSessionConfigOptionRequest {
	return acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: sessionID, ConfigId: acp.SessionConfigId(configID), Value: acp.SessionConfigValueId(value),
	}}
}

func TestACPAgentOptionListsDefinitionsWithSource(t *testing.T) {
	stub := newAgentTestOpen(t, agentTestDefs())
	conn := connectPersonalACP(t, stub.factory(), &testACPClient{})
	created, err := conn.NewSession(testCtx(t), acp.NewSessionRequest{Cwd: t.TempDir()})
	assert.NoErr(t, err)

	option := agentOptionOf(created.ConfigOptions)
	assert.Require(t, assert.NotNil(t, option))
	assert.Eq(t, "", string(option.CurrentValue))
	var labels []string
	for _, value := range *option.Options.Ungrouped {
		labels = append(labels, value.Name+"="+string(value.Value))
	}
	assert.Eq(t, []string{"coder (user agents/coder.md)=coder", "reviewer (project .suga/agents/reviewer.md)=reviewer"}, labels)
}

func TestACPAgentOptionFixedByTheFirstPrompt(t *testing.T) {
	stub := newAgentTestOpen(t, agentTestDefs())
	client := &testACPClient{selected: "allow"}
	conn := connectPersonalACP(t, stub.factory(), client)
	ctx := testCtx(t)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir()})
	assert.NoErr(t, err)
	t.Cleanup(func() { _, _ = conn.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId}) })

	answer, err := conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "coder"))
	assert.NoErr(t, err)
	assert.Eq(t, "coder", string(agentOptionOf(answer.ConfigOptions).CurrentValue))

	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
	stub.mu.Lock()
	firstTurn := len(stub.opens)
	stub.mu.Unlock()
	assert.Eq(t, "coder", stub.last().Name)

	// The choice is fixed: another definition is refused and the next turn keeps
	// the cached one (the resolver is never called again).
	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "reviewer"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "first prompt"), err.Error())
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("again")}})
	assert.NoErr(t, err)
	stub.mu.Lock()
	opens := append([]*agentdef.Effective(nil), stub.opens...)
	stub.mu.Unlock()
	assert.True(t, len(opens) > firstTurn, "opens after the first turn: %d", len(opens))
	for _, agent := range opens[firstTurn:] {
		assert.Require(t, assert.NotNil(t, agent))
		assert.Eq(t, "coder", agent.Name)
	}
}

func TestACPAgentWritesSessionMetaOnTheFirstTurn(t *testing.T) {
	stub := newAgentTestOpen(t, agentTestDefs())
	client := &testACPClient{selected: "allow"}
	conn := connectPersonalACP(t, stub.factory(), client)
	ctx := testCtx(t)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir()})
	assert.NoErr(t, err)
	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "coder"))
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)

	assert.Eq(t, "coder", stub.sessionAgentName(t, string(created.SessionId)))
}

func TestACPAgentReadOnlyPinsTheMode(t *testing.T) {
	stub := newAgentTestOpen(t, agentTestDefs())
	client := &testACPClient{selected: "allow"}
	conn := connectPersonalACP(t, stub.factory(), client)
	ctx := testCtx(t)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir()})
	assert.NoErr(t, err)

	answer, err := conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "reviewer"))
	assert.NoErr(t, err)
	mode := modeOptionOf(answer.ConfigOptions)
	assert.Require(t, assert.NotNil(t, mode))
	assert.Eq(t, "read_only", string(mode.CurrentValue))
	// The definition pins the mode: default is not offered any more.
	assert.Eq(t, 1, len(*mode.Options.Ungrouped))
	assert.Eq(t, "read_only", string((*mode.Options.Ungrouped)[0].Value))

	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionMode, "default"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "read_only"), err.Error())

	_, err = conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: created.SessionId, ModeId: "default"})
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "read_only"), err.Error())

	// The turn runs read-only and carries the definition.
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
	assert.True(t, stub.lastReadOnly())
	assert.Eq(t, "reviewer", stub.last().Name)
	// A read-only mode stays settable.
	_, err = conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: created.SessionId, ModeId: "read_only"})
	assert.NoErr(t, err)
}

func TestACPAgentModelSelectBeatsDefinition(t *testing.T) {
	for _, order := range []string{"model-then-agent", "agent-then-model"} {
		t.Run(order, func(t *testing.T) {
			stub := newAgentTestOpen(t, agentTestDefs())
			client := &testACPClient{selected: "allow"}
			conn := connectPersonalACP(t, stub.factory(), client)
			ctx := testCtx(t)
			created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir()})
			assert.NoErr(t, err)

			if order == "model-then-agent" {
				_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionModel, "p/client-model"))
				assert.NoErr(t, err)
			}
			answer, err := conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "coder"))
			assert.NoErr(t, err)
			if order == "agent-then-model" {
				// The definition's model is shown until the client picks another.
				assert.Eq(t, "p/def-model", string(modelOptionOf(answer.ConfigOptions).CurrentValue))
				_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionModel, "p/client-model"))
				assert.NoErr(t, err)
			}
			_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
			assert.NoErr(t, err)

			agent := stub.last()
			assert.Require(t, assert.NotNil(t, agent))
			assert.Eq(t, "p/client-model", agent.Model)
		})
	}
}

func TestACPAgentRestoredByLoadAndResume(t *testing.T) {
	cwd := t.TempDir()
	ctx := testCtx(t)
	first := newAgentTestOpen(t, agentTestDefs())
	conn := connectPersonalACP(t, first.factory(), &testACPClient{selected: "allow"})
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd})
	assert.NoErr(t, err)
	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "reviewer"))
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)

	// A new Agent process restores the definition and the pinned mode.
	for _, kind := range []string{"load", "resume"} {
		t.Run(kind, func(t *testing.T) {
			next := newAgentTestOpen(t, agentTestDefs())
			next.dbPath = first.dbPath
			conn := connectPersonalACP(t, next.factory(), &testACPClient{selected: "allow"})
			if _, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
				t.Fatal(err)
			}
			var modes *acp.SessionModeState
			var options []acp.SessionConfigOption
			if kind == "load" {
				loaded, err := conn.LoadSession(ctx, acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd})
				assert.NoErr(t, err)
				modes, options = loaded.Modes, loaded.ConfigOptions
			} else {
				resumed, err := conn.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
				assert.NoErr(t, err)
				modes, options = resumed.Modes, resumed.ConfigOptions
			}
			assert.Eq(t, "read_only", string(modes.CurrentModeId))
			assert.Eq(t, 1, len(modes.AvailableModes))
			option := agentOptionOf(options)
			assert.Require(t, assert.NotNil(t, option))
			assert.Eq(t, "reviewer", string(option.CurrentValue))
			_, err := conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: created.SessionId, ModeId: "default"})
			assert.Require(t, assert.Err(t, err))

			// The restored definition rides along with the next turn.
			_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
			assert.NoErr(t, err)
			assert.Eq(t, "reviewer", next.last().Name)
			assert.True(t, next.lastReadOnly())
		})
	}
}

func TestACPAgentRestoredSessionRefusesAnotherDefinition(t *testing.T) {
	cwd := t.TempDir()
	ctx := testCtx(t)
	first := newAgentTestOpen(t, agentTestDefs())
	conn := connectPersonalACP(t, first.factory(), &testACPClient{selected: "allow"})
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd})
	assert.NoErr(t, err)
	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "coder"))
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)

	next := newAgentTestOpen(t, agentTestDefs())
	next.dbPath = first.dbPath
	resumed := connectPersonalACP(t, next.factory(), &testACPClient{selected: "allow"})
	if _, err := resumed.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	if _, err := resumed.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd}); err != nil {
		t.Fatal(err)
	}
	_, err = resumed.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "reviewer"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "belongs to agent"), err.Error())
}

func TestACPAgentResumeFailsWhenDefinitionIsGone(t *testing.T) {
	cwd := t.TempDir()
	ctx := testCtx(t)
	first := newAgentTestOpen(t, agentTestDefs())
	conn := connectPersonalACP(t, first.factory(), &testACPClient{selected: "allow"})
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd})
	assert.NoErr(t, err)
	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "coder"))
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)

	// The file is gone: resuming must not continue silently without it.
	empty := newAgentTestOpen(t, map[string]agentdef.Effective{})
	empty.dbPath = first.dbPath
	next := connectPersonalACP(t, empty.factory(), &testACPClient{selected: "allow"})
	if _, err := next.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	_, err = next.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "coder"), err.Error())
}

func TestACPAgentUnknownNameIsRefused(t *testing.T) {
	stub := newAgentTestOpen(t, agentTestDefs())
	conn := connectPersonalACP(t, stub.factory(), &testACPClient{})
	ctx := testCtx(t)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir()})
	assert.NoErr(t, err)
	_, err = conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionAgent, "nope"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "not found"), err.Error())
}

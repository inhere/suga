package wiring

import (
	"errors"
	"fmt"
	"slices"

	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// dispatchEnv is what decides whether an agent definition can be dispatched by
// the agent tool of one session (docs/design/2026-12-08-subagent-definitions-
// design.md). The one function dispatchError owns the rule; the runtime, the
// manifest and `agent ls` only build an env.
type dispatchEnv struct {
	// types are the sub-agent types this session's agent tool really offers
	// (explore, research, and worker when it is on); fork never takes a definition.
	types []string
	// parentTools is the main session definition's whitelist; nil = none.
	parentTools []string
	// models is the switchable model set (:model), keyed by Ref().
	models map[string]appconfig.ModelSpec
	// disabled is tools.disabled: the type caps are taken without these names.
	disabled []string
}

// typeCap is the catalog tools of a sub-agent type less tools.disabled.
func (e dispatchEnv) typeCap(kind string) []string {
	base := subAgentTools[kind]
	if kind == native.AgentWorker {
		base = workerTools
	}
	var out []string
	for _, name := range base {
		if !slices.Contains(e.disabled, name) {
			out = append(out, name)
		}
	}
	return out
}

// narrow is the tools a definition leaves a sub-agent of kind: the type cap,
// intersected with the main session's whitelist and the definition's own (nil =
// no restriction), the same result the registries end with.
func (e dispatchEnv) narrow(kind string, defTools []string) []string {
	var out []string
	for _, name := range e.typeCap(kind) {
		if (e.parentTools == nil || slices.Contains(e.parentTools, name)) &&
			(defTools == nil || slices.Contains(defTools, name)) {
			out = append(out, name)
		}
	}
	return out
}

// normalizeModelRef resolves a definition's model like --model does and returns
// its <provider>/<model> ref, the key of the switchable model set.
func normalizeModelRef(model string) (string, error) {
	st, err := appconfig.ReadModelSettings(model)
	if err != nil {
		return "", err
	}
	return st.Main.Ref(), nil
}

// dispatchError is why def cannot be dispatched in env; "" = it can. A
// definition is dispatchable when its model (if any) is in the switchable set
// and its tools meet at least one offered type's cap (a read-only definition
// never counts worker: that pair is refused).
func dispatchError(def agentdef.Definition, env dispatchEnv) string {
	if def.Model != "" {
		ref, err := normalizeModelRef(def.Model)
		if err != nil {
			return fmt.Sprintf("model %q: %v", def.Model, err)
		}
		if _, ok := env.models[ref]; !ok {
			return fmt.Sprintf("model %q is not in the switchable model set", ref)
		}
	}
	for _, kind := range env.types {
		if kind == native.AgentWorker && def.IsReadOnly() {
			continue
		}
		if len(env.narrow(kind, def.Tools)) > 0 {
			return ""
		}
	}
	return "its tools leave nothing for any sub-agent type this session offers"
}

// dispatchable keeps the definitions dispatchError accepts.
func dispatchable(defs []agentdef.Definition, env dispatchEnv) []agentdef.Definition {
	var out []agentdef.Definition
	for _, def := range defs {
		if dispatchError(def, env) == "" {
			out = append(out, def)
		}
	}
	return out
}

// dispatchChoices is the agent tool's list of definitions.
func dispatchChoices(defs []agentdef.Definition) []native.AgentChoice {
	out := make([]native.AgentChoice, len(defs))
	for i, def := range defs {
		out[i] = native.AgentChoice{Name: def.Name, Description: def.Description}
	}
	return out
}

// disabledToolNames is tools.disabled; a read error leaves it empty (Open
// reports it at startup through applyDisabledTools).
func disabledToolNames() []string {
	names, _ := appconfig.DisabledToolNames()
	return names
}

// wireDispatch gives the runtime's agent tool and sub-agents the definitions
// they can dispatch. It runs after wireWorker, which decides whether worker is
// on (sa.worker). sa or tool nil (agents.enabled: false) wires nothing.
func wireDispatch(sa *subAgents, tool *native.AgentTool, defs []agentdef.Definition, parentTools []string, models map[string]appconfig.ModelSpec) {
	if sa == nil || tool == nil || len(defs) == 0 {
		return
	}
	types := []string{native.AgentExplore, native.AgentResearch}
	if sa.worker != nil {
		types = append(types, native.AgentWorker)
	}
	sa.dispatchEnv = dispatchEnv{types: types, parentTools: parentTools, models: models, disabled: disabledToolNames()}
	sa.dispatch = dispatchable(defs, sa.dispatchEnv)
	tool.SetDefinitions(dispatchChoices(sa.dispatch))
}

// manifestDispatch is wireDispatch for `suga manifest`, which has no runtime:
// the tool offers explore and research only, as its registration does.
func manifestDispatch(tool *native.AgentTool, defs []agentdef.Definition, models map[string]appconfig.ModelSpec) {
	env := dispatchEnv{types: []string{native.AgentExplore, native.AgentResearch}, models: models, disabled: disabledToolNames()}
	tool.SetDefinitions(dispatchChoices(dispatchable(defs, env)))
}

// DispatchReasons is why each of defs cannot be dispatched under the default
// configuration (no --model, no main session definition; worker counted as chat
// does): the map holds every definition by name, "" = dispatchable. `suga agent
// ls` shows it; it is the same rule the runtime applies with its real env.
func DispatchReasons(_ string, defs []agentdef.Definition) (map[string]string, error) {
	settings, err := appconfig.ReadAgentSettings()
	if err != nil {
		return nil, err
	}
	_, specs, err := configuredModelOptions("")
	if err != nil {
		return nil, err
	}
	env := dispatchEnv{types: []string{native.AgentExplore, native.AgentResearch}, models: specs, disabled: disabledToolNames()}
	if settings.Worker {
		env.types = append(env.types, native.AgentWorker)
	}
	out := make(map[string]string, len(defs))
	for _, def := range defs {
		if !settings.Enabled {
			out[def.Name] = "sub-agents are disabled (agents.enabled)"
			continue
		}
		out[def.Name] = dispatchError(def, env)
	}
	return out, nil
}

// dispatched is the definition one sub-agent run takes: resolved with empty
// flags, so the main session's --model and --read-only never rewrite it.
type dispatched struct {
	eff agentdef.Effective
	// model is eff.Model as a ref of the switchable set ("" = none).
	model string
}

// tools is the definition's whitelist; nil for no definition or no whitelist.
func (d *dispatched) tools() []string {
	if d == nil {
		return nil
	}
	return d.eff.Tools
}

// modelRef is the definition's model ref ("" = none).
func (d *dispatched) modelRef() string {
	if d == nil {
		return ""
	}
	return d.model
}

// prompt and meta feed personal.Config.AgentPrompt / AgentMeta (the segment's
// agent_prompt section and the child session's Meta["agent"]); meta is nil
// without a definition, which leaves the Config as it was.
func (d *dispatched) prompt() string {
	if d == nil {
		return ""
	}
	return d.eff.Prompt
}

// name is the definition's name for AgentReport.Agent ("" = none).
func (d *dispatched) name() string {
	if d == nil {
		return ""
	}
	return d.eff.Name
}

func (d *dispatched) meta() map[string]any {
	if d == nil {
		return nil
	}
	return AgentOptions{Name: d.eff.Name, Source: d.eff.Source.String()}.Meta()
}

// pickDefinition finds the definition req names among the session's
// dispatchable ones and checks this call against it; nil without req.Agent.
// Every refusal is a tool error before any child session exists: unknown name,
// a read-only definition on a worker, and an empty tool intersection for the
// type asked for.
func (s *subAgents) pickDefinition(req native.AgentRequest) (*dispatched, error) {
	if req.Agent == "" {
		return nil, nil
	}
	tr := s.translator
	if tr == nil {
		tr = i18n.Fallback()
	}
	args := map[string]any{"name": req.Agent, "type": req.Type}
	if req.Type == native.AgentFork {
		return nil, errors.New(tr.T("model.agent.fork", args))
	}
	i := slices.IndexFunc(s.dispatch, func(d agentdef.Definition) bool { return d.Name == req.Agent })
	if i < 0 {
		return nil, errors.New(tr.T("model.agent.unknown", args))
	}
	eff, err := agentdef.Resolve(s.dispatch[i], agentdef.Flags{})
	if err != nil {
		return nil, err
	}
	if eff.ReadOnly && req.Type == native.AgentWorker {
		return nil, errors.New(tr.T("model.agent.read_only_worker", args))
	}
	if len(s.dispatchEnv.narrow(req.Type, eff.Tools)) == 0 {
		return nil, errors.New(tr.T("model.agent.no_tools", args))
	}
	d := &dispatched{eff: eff}
	if eff.Model != "" {
		if d.model, err = normalizeModelRef(eff.Model); err != nil {
			return nil, fmt.Errorf("agent %q: model: %w", req.Agent, err)
		}
	}
	return d, nil
}

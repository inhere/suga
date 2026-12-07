package acpserver

import (
	"context"
	"errors"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/agentdef"
)

// configOptionID selects which of the config options a session/set_config_option
// request addresses (design 2026-10-20; agent design 2026-12-07 T4).
const (
	configOptionModel = "model"
	configOptionMode  = "mode"
	configOptionAgent = "agent"
)

// AgentOption is one selectable agent definition: the value a client picks is
// the definition name, the label names where the file was found (a project
// definition shadows a user one of the same name).
type AgentOption struct {
	Name  string
	Label string
}

// ModelOption is one selectable main model of the configuration: its canonical
// provider/model ref (the value ACP clients pick) and the pieces the response
// shows beside it.
type ModelOption struct {
	Ref  string // provider/model, as chat's :model accepts it
	Name string // human label: the configured model id
	// Thinking is the model's effective thinking level ("" = provider default).
	Thinking string
}

// modeValues are the mode select's entries; locked is a read-only agent
// definition (design 2026-12-07 T4), which takes the default mode away.
func modeValues(locked bool) []ModelOption {
	if locked {
		return []ModelOption{{Ref: "read_only", Name: "Read only"}}
	}
	return []ModelOption{
		{Ref: "default", Name: "Default"},
		{Ref: "read_only", Name: "Read only"},
	}
}

// modelOption renders one acp select out of the session's option values.
func modelOption(id, name, current string, values []ModelOption, category acp.SessionConfigOptionCategory) acp.SessionConfigOption {
	opts := make(acp.SessionConfigSelectOptionsUngrouped, 0, len(values))
	for _, m := range values {
		opts = append(opts, acp.SessionConfigSelectOption{Name: m.Name, Value: acp.SessionConfigValueId(m.Ref)})
	}
	return acp.SessionConfigOption{Select: &acp.SessionConfigOptionSelect{
		Id:           acp.SessionConfigId(id),
		Name:         name,
		Type:         "select",
		Category:     &category,
		CurrentValue: acp.SessionConfigValueId(current),
		Options:      acp.SessionConfigSelectOptions{Ungrouped: &opts},
	}}
}

// optionsView is the session state the option list is rendered from: the model
// in use, the mode, and the agent definition (chosen one and the selectable
// ones). Locked marks a read-only definition, which pins the mode.
type optionsView struct {
	Model  string
	Mode   acp.SessionModeId
	Agent  string
	Agents []AgentOption
	Locked bool
}

// sessionConfigOptions renders the selects every new/load/resume response
// carries and session/set_config_option answers with (design 2026-10-20): the
// models of the configuration (category model, the current value is the
// session's model), the agent definitions the runtime offers (design 2026-12-07
// T4) and the session's mode (category mode). A runtime with no configured
// models (test runtimes, empty catalog) offers no model select; a workspace with
// no definitions offers no agent select.
func sessionConfigOptions(rt *Runtime, view optionsView) []acp.SessionConfigOption {
	options := make([]acp.SessionConfigOption, 0, 3)
	if rt != nil && len(rt.Models) > 0 {
		options = append(options, modelOption(configOptionModel, "Model", view.Model, rt.Models, acp.SessionConfigOptionCategoryModel))
	}
	if len(view.Agents) > 0 {
		values := make([]ModelOption, 0, len(view.Agents))
		for _, agent := range view.Agents {
			values = append(values, ModelOption{Ref: agent.Name, Name: agent.Label})
		}
		options = append(options, modelOption(configOptionAgent, "Agent", view.Agent, values, acp.SessionConfigOptionCategoryModelConfig))
	}
	options = append(options, modelOption(configOptionMode, "Mode", string(view.Mode), modeValues(view.Locked), acp.SessionConfigOptionCategoryMode))
	return options
}

// optionsViewOf reads a session's option view for the set_config_option reply.
func (a *Agent) optionsViewOf(rt *Runtime, id acp.SessionId) optionsView {
	view := optionsView{Model: currentModelOf(rt), Mode: a.sessionMode(id)}
	if rt != nil {
		view.Agents = rt.Agents
	}
	a.mu.Lock()
	if state := a.sessions[id]; state != nil {
		view.Agent, view.Locked = agentName(state.agent), state.agentReadOnly()
	}
	a.mu.Unlock()
	return view
}

// SetSessionConfigOption applies one select's value to the session: the model
// select switches the main model for the next turn (refused while a turn
// runs), the mode select is session/set_mode under another id. Both return the
// full, up-to-date option list.
func (a *Agent) SetSessionConfigOption(ctx context.Context, req acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	// Only the ValueId variant carries the configId and session a select needs;
	// the (unstable) boolean variant has no option of ours.
	if req.ValueId == nil {
		return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"configId": "unsupported; this session offers the model and mode selects"})
	}
	sessionID := req.ValueId.SessionId
	a.mu.Lock()
	state := a.sessions[sessionID]
	a.mu.Unlock()
	if state == nil {
		return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"sessionId": sessionID})
	}
	if state.cancel != nil {
		return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"sessionId": sessionID, "reason": "prompt active"})
	}
	// One opening of the runtime answers and applies: it carries the configured
	// model catalog and the wiring switch. Its gate is nil, so it must fail
	// closed — a config change starts no turn and runs no tool. It is assembled
	// with the session's definition, so the model it reports is the model the
	// session's turns use.
	a.mu.Lock()
	agent, current := state.agent, state.model
	a.mu.Unlock()
	runtime, err := a.open(WithSessionModel(ctx, current), state.cwd, true, nil, nil, agent)
	if err != nil {
		return acp.SetSessionConfigOptionResponse{}, err
	}
	var applyErr error
	// replyModel is the model the session will use after this request when the
	// current opening cannot report it (a definition selected just now).
	replyModel := ""
	switch req.ValueId.ConfigId {
	case configOptionModel:
		if runtime.SwitchModel == nil {
			applyErr = errors.New("model switching is not wired in this runtime")
			break
		}
		if _, err := runtime.SwitchModel(ctx, string(sessionID), string(req.ValueId.Value)); err != nil {
			applyErr = err
			break
		}
		// The client's model select beats the definition's model for the rest of
		// the session, and the definition is not re-resolved later (design
		// 2026-12-07 T4).
		a.mu.Lock()
		state.model = string(req.ValueId.Value)
		if state.agent != nil {
			state.agent.Model = state.model
		}
		a.mu.Unlock()
	case configOptionAgent:
		var eff *agentdef.Effective
		if eff, applyErr = a.selectAgent(ctx, &runtime, state, string(req.ValueId.Value)); applyErr == nil && eff != nil {
			replyModel = eff.Model
		}
	case configOptionMode:
		if req.ValueId.Value != "default" && req.ValueId.Value != "read_only" {
			applyErr = acp.NewInvalidParams(map[string]any{"value": req.ValueId.Value, "reason": "unknown session mode"})
			break
		}
		if req.ValueId.Value == "default" {
			a.mu.Lock()
			refused := state.agentReadOnly()
			a.mu.Unlock()
			if refused {
				applyErr = readOnlyAgentModeError(state)
				break
			}
		}
		a.mu.Lock()
		if state.mode == "" {
			// Nothing should reach an empty mode; normalize to the default.
			state.mode = "default"
		}
		state.mode = acp.SessionModeId(req.ValueId.Value)
		a.mu.Unlock()
	default:
		applyErr = acp.NewInvalidParams(map[string]any{"configId": req.ValueId.ConfigId, "reason": "unknown config option"})
	}
	if applyErr != nil {
		return acp.SetSessionConfigOptionResponse{}, refuseWith(applyErr, runtime.close())
	}
	view := a.optionsViewOf(&runtime, sessionID)
	if replyModel != "" {
		// The definition selected by this request names the model the session will
		// use; the opening above still carries the previous one.
		view.Model = replyModel
	}
	options := sessionConfigOptions(&runtime, view)
	closeErr := runtime.close()
	return acp.SetSessionConfigOptionResponse{ConfigOptions: options}, closeErr
}

// sessionMode reads back a session's current mode (default when unknown).
func (a *Agent) sessionMode(id acp.SessionId) acp.SessionModeId {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := a.sessions[id]
	if state == nil || state.mode == "" {
		return "default"
	}
	return state.mode
}

// currentModelOf reads the ref of the model a turn of the runtime uses; a
// runtime built without the wiring hook (tests) only offers the mode select.
func currentModelOf(rt *Runtime) string {
	if rt == nil || rt.CurrentModel == nil {
		return ""
	}
	return rt.CurrentModel()
}

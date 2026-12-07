package acpserver

import (
	"context"
	"fmt"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/internal/personal"
)

// The agent definition of an ACP session (design 2026-12-07 T4): the client
// picks one in the config option before the first prompt, the session keeps it
// for every turn, its read_only pins the session mode, and the model of the
// session's own select beats the definition's.

// restoredAgent loads the definition a persisted session was created with
// (Meta["agent"]). A definition that no longer exists fails the load/resume
// instead of quietly continuing without the narrowing it promised.
func restoredAgent(ctx context.Context, rt *Runtime, meta map[string]any) (*agentdef.Effective, error) {
	if rt == nil || rt.LoadAgent == nil {
		return nil, nil
	}
	recorded, _ := meta[personal.MetaAgent].(map[string]any)
	name, _ := recorded["name"].(string)
	if name == "" {
		return nil, nil
	}
	eff, err := rt.LoadAgent(ctx, name, agentdef.Flags{})
	if err != nil {
		return nil, fmt.Errorf("restore the session's agent: %w", err)
	}
	return eff, nil
}

// restoredMode is the mode a session with this definition opens in: a read-only
// definition starts and stays read-only (locked), else the plain default.
func restoredMode(agent *agentdef.Effective) (acp.SessionModeId, bool) {
	if agent != nil && agent.ReadOnly {
		return "read_only", true
	}
	return "default", false
}

// agentName is the config option's current value for the definition, "" when the
// session has none.
func agentName(agent *agentdef.Effective) string {
	if agent == nil {
		return ""
	}
	return agent.Name
}

// agentReadOnly reports whether the session's definition pins it read-only, so
// switching the mode to default must be refused.
func (s *sessionState) agentReadOnly() bool {
	return s != nil && s.agent != nil && s.agent.ReadOnly
}

// readOnlyAgentModeError is that refusal: the definition took write tools away
// and a mode switch must not bring them back.
func readOnlyAgentModeError(state *sessionState) error {
	return acp.NewInvalidParams(map[string]any{
		"modeId": "default", "agent": agentName(state.agent),
		"reason": "the session's agent definition is read_only",
	})
}

// selectAgent applies the agent config option. The choice is only possible
// before the session's first prompt and is then fixed; the definition is loaded
// and cached here, so the later turns never re-read the file, and a read-only
// definition pins the session mode.
func (a *Agent) selectAgent(ctx context.Context, rt *Runtime, state *sessionState, name string) (*agentdef.Effective, error) {
	if state.prompted {
		return nil, acp.NewInvalidParams(map[string]any{
			"configId": configOptionAgent,
			"reason":   "the session's agent can only be set before its first prompt",
		})
	}
	if rt.LoadAgent == nil {
		return nil, acp.NewInvalidParams(map[string]any{
			"configId": configOptionAgent, "reason": "agent definitions are not wired in this runtime",
		})
	}
	// A session restored from the store belongs to the definition it ran with
	// (its tools and prompt were built for it); the client starts a new session
	// to work with another one.
	if state.agentRecorded && state.agent != nil && state.agent.Name != name {
		return nil, acp.NewInvalidParams(map[string]any{
			"configId": configOptionAgent, "value": name,
			"reason": fmt.Sprintf("session belongs to agent %q; start a new session to use another", state.agent.Name),
		})
	}
	a.mu.Lock()
	model := state.model
	a.mu.Unlock()
	// The model the client already selected wins over the definition's.
	eff, err := rt.LoadAgent(ctx, name, agentdef.Flags{Model: model})
	if err != nil {
		return nil, acp.NewInvalidParams(map[string]any{"configId": configOptionAgent, "value": name, "reason": err.Error()})
	}
	a.mu.Lock()
	state.agent = eff
	if eff.ReadOnly {
		state.mode = "read_only"
	}
	a.mu.Unlock()
	return eff, nil
}

// recordAgentMeta writes Meta["agent"] the first time the session runs a turn,
// so session/load and session/resume find the definition again. A failed write
// fails the turn (GR109): without the meta the resumed session would silently
// lose its narrowing.
func (a *Agent) recordAgentMeta(ctx context.Context, rt Runtime, id acp.SessionId, state *sessionState, agent *agentdef.Effective, recorded bool) error {
	if agent == nil || recorded {
		return nil
	}
	if err := rt.Runner.SaveSessionMeta(ctx, string(id), map[string]any{
		personal.MetaAgent: map[string]any{"name": agent.Name, "source": agent.Source.String()},
	}); err != nil {
		return fmt.Errorf("record the session agent: %w", err)
	}
	a.mu.Lock()
	state.agentRecorded = true
	a.mu.Unlock()
	return nil
}

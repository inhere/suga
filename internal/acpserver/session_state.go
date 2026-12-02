package acpserver

import (
	"context"
	"sync"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// sessionShared is the state one ACP session keeps across its prompts (design
// D5): the external-origin set, the policy and tool lookup of the runtime that
// opened last, the session's always rules and a reader of the current mode.
// Each prompt opens its own runtime and worker; both read this view, which
// survives the runtime closing.
type sessionShared struct {
	mu sync.Mutex
	// origin is the session-level external-origin set; it is created once per
	// session and never replaced (the pointer itself is immutable).
	origin *tools.ExternalOrigin
	// policy and lookup come from the runtime a prompt opened; they are only
	// replaced, never cleared, so a worker question arriving between prompts is
	// judged by the last runtime's rules (a pure decision function, no handle of
	// that runtime). They are nil until the first prompt opened a runtime.
	policy PolicyDecision
	lookup func(name string) agentcore.Tool
	// mode reads the session's current mode (sessionState.mode, guarded by the
	// agent's lock), so a worker call is judged by the mode of the moment.
	mode func() acp.SessionModeId
	// always are the session's always rules; the same set the prompt hook adds to.
	always *sessionPolicy
}

// newSessionShared returns the shared state of one ACP session. mode reads the
// current mode of the session on every judgement.
func newSessionShared(mode func() acp.SessionModeId, always *sessionPolicy) *sessionShared {
	if always == nil {
		always = newSessionPolicy()
	}
	return &sessionShared{origin: tools.NewExternalOrigin(), mode: mode, always: always}
}

// newSessionShared builds the shared state of one ACP session. The mode reader
// looks the session up on every judgement, so switching the session to read_only
// also stops a worker that is already running (design D5).
func (a *Agent) newSessionShared(id acp.SessionId, state *sessionState) *sessionShared {
	return newSessionShared(func() acp.SessionModeId {
		a.mu.Lock()
		defer a.mu.Unlock()
		if current := a.sessions[id]; current != nil {
			return current.mode
		}
		return state.mode
	}, state.always)
}

// Origin is the session-level external-origin set of this session (SessionGate).
func (s *sessionShared) Origin() *tools.ExternalOrigin { return s.origin }

// setRuntime records the policy and the tool lookup of the runtime a prompt
// just opened. Only the decision function is kept: no reader, store or hook of
// that runtime is referenced, so a closed runtime is never touched.
func (s *sessionShared) setRuntime(policy PolicyDecision, lookup func(name string) agentcore.Tool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policy, s.lookup = policy, lookup
}

// currentMode is the session's mode right now; "" when the session is gone.
func (s *sessionShared) currentMode() acp.SessionModeId {
	if s.mode == nil {
		return ""
	}
	return s.mode()
}

// DecideWorker is the ACP implementation of tools.WorkerPolicy (design D5,
// V11). Every judgement reads the mode of the moment: in read_only every worker
// call is a rule refusal. Otherwise the call is judged by the last runtime's
// policy (the same function the prompt hook uses) plus the session's always
// rules, and a rule deny always wins.
func (s *sessionShared) DecideWorker(_ context.Context, call agentcore.ToolCall, tool agentcore.Tool, _ string) (tools.WorkerVerdict, string) {
	if s.currentMode() == "read_only" {
		return tools.WorkerRuleDeny, "mode=read_only"
	}
	s.mu.Lock()
	policy, always := s.policy, s.always
	s.mu.Unlock()
	verdict, rule, _ := judgeWorkerCall(policy, always, call, tool)
	if verdict != tools.WorkerRuleDeny {
		return verdict, ""
	}
	return verdict, rule
}

// decideWorker is DecideWorker with the policy scope the judgement used: an
// allow_always answer of the client becomes a session rule on that key.
func (s *sessionShared) decideWorker(call agentcore.ToolCall, tool agentcore.Tool) (verdict tools.WorkerVerdict, rule, scope string) {
	if s.currentMode() == "read_only" {
		return tools.WorkerRuleDeny, "mode=read_only", call.Name
	}
	s.mu.Lock()
	policy, always := s.policy, s.always
	s.mu.Unlock()
	return judgeWorkerCall(policy, always, call, tool)
}

// lastPolicy is the decision function of the runtime that opened last, nil
// before the first prompt.
func (s *sessionShared) lastPolicy() PolicyDecision {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.policy
}

// judgeWorkerCall applies the policy function and the session's always rules to
// one call, the way permissionHook.decide does for the main chain: a deny can
// never be weakened by an always allow, and an always allow never covers a
// protected control-plane path.
func judgeWorkerCall(policy PolicyDecision, always *sessionPolicy, call agentcore.ToolCall, tool agentcore.Tool) (tools.WorkerVerdict, string, string) {
	action, rule, scope, _, pathProtected := "", "", call.Name, false, false
	if policy != nil {
		action, rule, scope, _, pathProtected = policy(call, tool)
	} else if tools.MetaOf(tool).ReadOnly {
		// No policy (a package-level test runtime, or a worker question before
		// the first prompt opened one): the historical read/ask split.
		action = "allow"
	} else {
		action = "ask"
	}
	if scope == "" {
		scope = call.Name
	}
	if strength(action) == 0 {
		// An action the policy cannot name is a refusal, never a question.
		action = "deny"
	}
	if sessionRule, ok := always.decide(scope); ok && !(pathProtected && sessionRule.action == "allow") &&
		(rule == "" || strength(sessionRule.action) >= strength(action)) {
		return verdictOf(sessionRule.action), sessionRule.summary, scope
	}
	return verdictOf(action), rule, scope
}

// verdictOf maps a policy action onto the worker verdict.
func verdictOf(action string) tools.WorkerVerdict {
	switch action {
	case "allow":
		return tools.WorkerAllow
	case "ask":
		return tools.WorkerAsk
	default:
		return tools.WorkerRuleDeny
	}
}

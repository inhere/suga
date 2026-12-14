package host

import (
	"context"
	"fmt"
	"strings"
	"time"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/pkg/agentcore"
	agentcoreapi "github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// toolGate is the session's PreToolUse hook as a tools.CallRewriter: the approval layer
// runs it before its own decision, so a call a hook rewrote is approved (or
// refused) on the rewritten arguments, never on the ones it replaced.
//
// The gate only narrows a call: a deny refuses it, a failure (a timeout, a
// non-zero exit, an unreadable answer, a panic) refuses it too (fail closed),
// and an allow is only "no objection" — the ordinary approval policy still
// decides afterwards. A rewrite replaces the arguments and the policy then sees
// the new ones.
type toolGate struct {
	gate     sugahooks.ToolGate
	recorder EventRecorder
	// cwd is the directory the hook command runs for (Event.CWD).
	cwd string
	// translator renders the model-facing refusal (i18n phase 1b); nil is the
	// Chinese compatibility fallback.
	translator i18n.Translator
}

// newToolGate builds the gate; cwd is the session directory the hook command runs for.
func newToolGate(gate sugahooks.ToolGate, recorder EventRecorder, cwd string, translator i18n.Translator) *toolGate {
	return &toolGate{gate: gate, recorder: recorder, cwd: cwd, translator: translator}
}

// Rewrite runs the PreToolUse hook for the call. It returns the call unchanged
// when the hook does not cover the tool or has no objection.
func (g *toolGate) Rewrite(ctx context.Context, call agentcore.ToolCall, _ agentcore.Tool) (agentcore.ToolCall, error) {
	if g == nil || g.gate == nil {
		return call, nil
	}
	name, send := g.gate.PreToolName(call.Name)
	if !send {
		return call, nil
	}
	event := sugahooks.Event{
		Name: "PreToolUse", SessionID: agentcoreapi.SessionIDFrom(ctx), CWD: g.cwd,
		ToolName: name, ToolInput: call.Arguments,
	}
	start := time.Now()
	response, err := g.gate.PreTool(ctx, event)
	extra := map[string]any{"rewritten_args": len(response.UpdatedInput) > 0}
	// HF14: name the entry and program behind the answer (a pipeline reports one
	// run per entry; a single hooks.command reports entry 0).
	if len(response.Runs) > 0 {
		extra["entry"] = response.Runs[0].Entry
		extra["program"] = response.Runs[0].Program
	}
	RecordHookRun(g.recorder, event, sugahooks.Result{Response: response, Err: err}, time.Since(start), extra)
	if err != nil {
		return call, tools.Denied(fmt.Sprintf(trOf(g.translator).T(modelHookPreToolError), call.Name, err))
	}
	if denyDecision(response.Decision) {
		reason := strings.TrimSpace(response.Reason)
		if reason == "" {
			reason = trOf(g.translator).T(modelHookDeniedDefault)
		}
		return call, tools.Denied(fmt.Sprintf(trOf(g.translator).T(modelHookPreToolDenied), reason, call.Name))
	}
	if len(response.UpdatedInput) == 0 {
		return call, nil
	}
	rewritten := call
	rewritten.Arguments = make(map[string]any, len(response.UpdatedInput))
	for key, value := range response.UpdatedInput {
		rewritten.Arguments[key] = value
	}
	return rewritten, nil
}

// denyDecision reports whether a PreToolUse answer refuses the call.
func denyDecision(decision string) bool {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case "deny", "block", "reject":
		return true
	}
	return false
}

// Catalog keys of the model-facing refusals of the PreToolUse hook
// (catalog/*/model.ini, i18n phase 1b). The denial is a tool error the model
// reads, so it follows the same language as the rest of the request.
const (
	modelHookPreToolError  = "model.hook.pretool_error"
	modelHookPreToolDenied = "model.hook.pretool_denied"
	modelHookDeniedDefault = "model.hook.pretool_denied_default"
)

// trOf returns t, or the Chinese fallback catalog when no translator was
// injected (tests and callers built before the language setting existed).
func trOf(t i18n.Translator) i18n.Translator {
	if t == nil {
		return i18n.Fallback()
	}
	return t
}

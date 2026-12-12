package wiring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/inhere/suga/internal/adddir"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
	"github.com/inhere/suga/pkg/chatui"
)

// Worker approval layers: one worker question is one layer of the main approval
// chain, asked in the chain's order (origin, danger, outside, policy).
const (
	workerLayerOrigin  = "origin"
	workerLayerDanger  = "danger"
	workerLayerOutside = "outside"
	workerLayerTrash   = "trash"
	workerLayerPolicy  = "policy"
)

// workerWriteRootsMeta is the sub-session meta key of a worker's write roots
// (personal's metaWriteRoots). The outside layer appends a directory the person
// authorized for writing, so :undo of that worker keeps it as a restore root.
const workerWriteRootsMeta = "write_roots"

// SetExternalOrigin wires the main session's external-origin set: an "allow this
// snippet for the session" answer on a worker's origin question is recorded on
// the main session, like the main chain's own snippet answer.
func (a *chatApprover) SetExternalOrigin(origin *tools.ExternalOrigin) { a.origin = origin }

// SetSessionMetaAppender wires the store call that appends one value to a
// session meta list (store.AppendSessionMetaList). The outside layer records a
// newly write-authorized directory on the worker's own sub-session; nil (no
// store yet) leaves the main session's added directory as the only record.
func (a *chatApprover) SetSessionMetaAppender(fn func(ctx context.Context, sessionID, key, value string) error) {
	a.metaAppend = fn
}

// askAndApply puts question q to the person and applies the answer, with the
// session rule effects of the main chat chain. It is the asking half of Decide:
// the caller has already applied the rules, the mode and the approval tier.
func (a *chatApprover) askAndApply(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, scope approvalScope, q tools.Question) error {
	name := call.Name
	a.mu.Lock()
	defer a.mu.Unlock()
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, q)
	if errors.Is(err, tools.ErrCannotAsk) {
		return tools.Denied(fmt.Sprintf("无法确认执行 %s（标准输入不是终端），已拒绝；如需在 chat 中自动放行，请设置 tools.approval: auto", name))
	}
	if err != nil {
		return err // not a refusal: the approval layer aborts the turn
	}
	wait := time.Since(asked)
	if !a.usePolicy {
		switch chatui.ParseApprovalReply(answer) {
		case chatui.ReplyAllow:
			tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
			return nil
		case chatui.ReplyAllowAlways:
			a.always[name] = true
			tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
			return nil
		}
		tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		return tools.Denied("用户拒绝执行 " + name)
	}

	reply := chatui.ParseApprovalReply(answer)
	switch reply {
	case chatui.ReplyAllow:
		tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
		return nil
	case chatui.ReplyAllowAlways, chatui.ReplyDenyAlways:
		if reply == chatui.ReplyAllowAlways && !scope.allowAlways {
			tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
			return tools.Denied("用户拒绝执行 " + name)
		}
		decision := approvalrules.Allow
		if reply == chatui.ReplyDenyAlways {
			decision = approvalrules.Deny
		}
		if scope.rule.Tool == "" {
			scope.rule.Tool = name
		}
		scope.rule.Source = approvalrules.SourceSession
		scope.rule.Index = a.nextSessionRuleIndex()
		scope.rule.Action = decision
		a.policy.Rules = append(a.policy.Rules, scope.rule)
		tools.ReportRule(ctx, scope.rule.Summary(), approvalScopeAttr(call.Name, scope.key))
		if decision == approvalrules.Allow {
			// 这一次调用是人在提示里批准的（选“总是允许”也算批准了这一次），
			// 模型可见结果会注明；之后由记住的会话规则放行的调用不再注明。
			tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
		} else {
			tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		}
		if a.policy.PersistAsk {
			persistAnswer, persistErr := a.asker.Ask(ctx, tools.Question{Tool: "approval_rule", Prompt: chatui.PersistPromptWithTranslator(a.translator, string(decision)),
				CallID: call.CallID, Kind: tools.QuestionRulePersist, Options: persistOptions(decision == approvalrules.Deny)})
			if persistErr != nil {
				// The session rule is already active. A failed follow-up must not
				// turn a successful approval into a failed tool call.
				slog.Warn("approval rule persistence prompt failed", "action", decision, "err", persistErr)
			} else {
				switch destination := chatui.ParsePersistReply(persistAnswer); destination {
				case chatui.PersistUser, chatui.PersistProject:
					if persistErr := a.persistRule(ctx, destination, scope.rule); persistErr != nil {
						// Writeback is best effort: this call keeps using the session rule.
						slog.Warn("persist approval rule", "action", decision, "err", persistErr)
					}
				}
			}
		}
		if decision == approvalrules.Deny {
			return tools.Denied(fmt.Sprintf("规则 %s 拒绝执行 %s", scope.rule.Summary(), name))
		}
		return nil
	default:
		tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		return tools.Denied("用户拒绝执行 " + name)
	}
}

// classifyWorker judges one worker call by the main session's policy only: its
// rules and session rules, the approval tier, and ClampAllow for the main
// workspace and for the worker's own root (cwd). The call's path values are
// already absolute (design D3.3), so a session rule written for a worker holds
// the absolute path. The reason is the rule summary or the empty string.
//
// A model-facing "ask" is returned as WorkerAsk; the caller decides whether to
// carry it to the person (a foreground worker) or to forward a request (a
// background one). A rule deny is returned as WorkerRuleDeny and is never asked.
func (a *chatApprover) classifyWorker(call agentcore.ToolCall, tool agentcore.Tool, cwd string) (tools.WorkerVerdict, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	meta := tools.MetaOf(tool)
	if !a.usePolicy {
		// Compatibility for callers without a compiled policy: the same fallback
		// the chat approver uses for the main turn, minus the MCP gate (a worker
		// runs in chat, whose policy is always compiled in production).
		if meta.ReadOnly || meta.AgentState || a.auto || a.always[call.Name] {
			return tools.WorkerAllow, ""
		}
		return tools.WorkerAsk, ""
	}
	target := a.policy.targetFor(call, tool)
	action, hit, protected := a.policy.Decide(target, meta)
	reason := ""
	if hit != nil {
		reason = hit.Summary()
	}
	// cwd is the worker's workspace root: its own .git and .suga are protected
	// exactly like the main workspace's, even when cwd is a deeper directory.
	if action == approvalrules.Allow {
		if clamped, cwdProtected := approvalrules.ClampAllow(action, target, cwd, a.policy.SugaHome, a.policy.RuleFiles...); clamped != action {
			action, protected = clamped, protected || cwdProtected
		}
	}
	if action == approvalrules.Ask && a.policy.trustReleasesAsk(action, protected) {
		return tools.WorkerAllow, reason
	}
	switch action {
	case approvalrules.Allow:
		return tools.WorkerAllow, reason
	case approvalrules.Deny:
		return tools.WorkerRuleDeny, reason
	}
	return tools.WorkerAsk, reason
}

// askWorkerInPlace is chat's tools.WorkerAsker: one call asks one layer, with
// the same question, options and effects as that layer of the main chain.
// It re-runs classifyWorker before asking and after the answer: a RuleDeny
// wins over any answer (no question, or a refusal) - rule deny is never asked.
func (a *chatApprover) askWorkerInPlace(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	// A rule deny is never asked: judge before the question, so a rule that
	// appeared after the caller's own judgement still wins.
	if verdict, _ := a.classifyWorker(q.Call, q.Tool, q.Cwd); verdict == tools.WorkerRuleDeny {
		return tools.WorkerReplyDeny, nil
	}
	reply, err := a.askWorkerLayer(ctx, q)
	if err != nil {
		return "", err
	}
	if reply != tools.WorkerReplyDeny {
		// The answer itself may have added a deny rule ("always deny"): judge
		// again so the rule wins over the answer it was given with.
		if verdict, _ := a.classifyWorker(q.Call, q.Tool, q.Cwd); verdict == tools.WorkerRuleDeny {
			return tools.WorkerReplyDeny, nil
		}
	}
	return reply, nil
}

// askWorkerLayer asks the one layer q names.
func (a *chatApprover) askWorkerLayer(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	switch q.Layer {
	case workerLayerOrigin:
		return a.askWorkerOrigin(ctx, q)
	case workerLayerDanger:
		return a.askWorkerDanger(ctx, q)
	case workerLayerOutside:
		return a.askWorkerOutside(ctx, q)
	case workerLayerTrash:
		return a.askWorkerTrash(ctx, q)
	default:
		return a.askWorkerPolicy(ctx, q)
	}
}

// askWorkerOrigin asks the external-origin layer, the way originGuard.confirm
// does: the call's details join the copied text, and only an allowing answer
// lets the call go on. "Allow this snippet for the session" records exactly the
// snippet on the main session's external-origin set and returns Always, which
// is what "the origin question already asked about this call" means for the
// policy layer.
func (a *chatApprover) askWorkerOrigin(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := approvalTr(a.translator)
	base := a.questionFor(q.Call, q.Tool, a.workerScope(q.Call, q.Tool))
	details := append([]string{}, base.Details...)
	if q.Detail != "" {
		details = append(details, t.T("host.origin.snippet", map[string]any{"snippet": q.Detail}))
	}
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, workerQuestion(q, details, t.T("host.origin.prompt", map[string]any{"tool": q.Call.Name}),
		tools.QuestionExternalOrigin, originOptions()))
	if refused, reply, askErr := workerAskFailure(err, q.Call.Name, "origin"); refused || askErr != nil {
		return reply, askErr
	}
	wait := time.Since(asked)
	switch chatui.ParseApprovalReply(answer) {
	case chatui.ReplyAllow:
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		return tools.WorkerReplyAllow, nil
	case chatui.ReplyAllowAlways:
		a.rememberWorkerSnippet(ctx, q)
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		return tools.WorkerReplyAlways, nil
	}
	tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
	return tools.WorkerReplyDeny, nil
}

// rememberWorkerSnippet records the copied text of this call on the main
// session's external-origin set, exactly as originGuard.confirm's snippet
// answer does. The hit is looked up on the main session again: the worker's own
// judge owns the search, so a failure here only loses the remembering.
func (a *chatApprover) rememberWorkerSnippet(ctx context.Context, q tools.WorkerQuestion) {
	session := api.SessionIDFrom(ctx)
	if a.origin == nil {
		slog.Warn("worker origin snippet not remembered: external-origin set is not wired", "session", session, "tool", q.Call.Name)
		return
	}
	hit, ok := a.origin.Find(session, q.Call.Arguments)
	if !ok {
		slog.Warn("worker origin snippet not remembered: no hit on the main session", "session", session, "tool", q.Call.Name)
		return
	}
	a.origin.Allow(session, hit)
	tools.ReportOriginRemembered(ctx, "added")
}

// askWorkerDanger asks the dangerous-delete layer the way dangerGuard.confirm
// does: only a typed "yes" lets the command run, there is no "always".
func (a *chatApprover) askWorkerDanger(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := approvalTr(a.translator)
	command, _ := q.Call.Arguments["command"].(string)
	details := []string{
		t.T("host.danger.command", map[string]any{"command": displaySafe(redact.Secrets(command))}),
		t.T("host.danger.detail", map[string]any{"reason": q.Detail}),
	}
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, workerQuestion(q, details, t.T("host.danger.prompt", map[string]any{"tool": q.Call.Name}),
		tools.QuestionDanger, dangerOptions()))
	if refused, reply, askErr := workerAskFailure(err, q.Call.Name, "danger"); refused || askErr != nil {
		return reply, askErr
	}
	wait := time.Since(asked)
	if strings.EqualFold(strings.TrimSpace(answer), "yes") {
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		return tools.WorkerReplyAllow, nil
	}
	tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
	return tools.WorkerReplyDeny, nil
}

// askWorkerOutside asks the outside-directory layer the way askOutsideDir does:
// the subject is the directory the call would really resolve, and the answer
// adds it to the main session ([r] read-only, [w] read-write). A write answer
// also appends it to the worker's own write roots. The directory is already
// reachable when the question is asked again for a call it covers, which is
// reported as a plain allow.
func (a *chatApprover) askWorkerOutside(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	if a.addDirs == nil {
		return tools.WorkerReplyDeny, nil
	}
	pending, ok := native.OutsideOf(q.Cwd, a.readRoots, a.liveDirs, q.Call.Name, q.Call.Arguments)
	if !ok {
		return tools.WorkerReplyAllow, nil
	}
	question := a.outsideQuestion(q.Call, pending)
	question.Source, question.Workspace, question.Args = workerSource(q), q.Cwd, q.Call.Arguments
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, question)
	if errors.Is(err, tools.ErrCannotAsk) {
		// No terminal: the tool refuses the path by itself.
		return tools.WorkerReplyDeny, nil
	}
	if refused, reply, askErr := workerAskFailure(err, q.Call.Name, "outside"); refused || askErr != nil {
		return reply, askErr
	}
	wait := time.Since(asked)
	writable, refuse := outsideAnswer(answer)
	if refuse {
		tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		return tools.WorkerReplyDeny, nil
	}
	if _, err := a.addDirs.add(ctx, adddir.Dir{Path: pending.Path, Writable: writable}, adddir.SourceAsk); err != nil {
		tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		return tools.WorkerReplyDeny, nil
	}
	if writable {
		a.appendWorkerWriteRoot(ctx, q.Source.ChildSession, pending.Path)
	}
	tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
	if writable {
		return tools.WorkerReplyWrite, nil
	}
	return tools.WorkerReplyRead, nil
}

// appendWorkerWriteRoot records a directory the person let the worker write on
// the worker's own sub-session. The directory is already reachable in this
// process, so a failed record is reported and not turned into a refusal.
func (a *chatApprover) appendWorkerWriteRoot(ctx context.Context, sessionID, path string) {
	if sessionID == "" {
		return
	}
	if a.metaAppend == nil {
		slog.Warn("worker write root not recorded: session meta writer is not wired", "session", sessionID, "path", path)
		return
	}
	if err := a.metaAppend(ctx, sessionID, workerWriteRootsMeta, path); err != nil {
		slog.Warn("worker write root not recorded", "session", sessionID, "path", path, "err", err)
	}
}

// askWorkerPolicy asks the policy layer. Without Forced it is only asked when
// the policy would ask; with Forced (a task approve) it is asked even in auto
// mode or when a rule allows, because the person has to see the call. A rule
// deny never reaches a question.
func (a *chatApprover) askWorkerPolicy(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	verdict, _ := a.classifyWorker(q.Call, q.Tool, q.Cwd)
	switch verdict {
	case tools.WorkerRuleDeny:
		return tools.WorkerReplyDeny, nil
	case tools.WorkerAllow:
		if !q.Forced {
			return tools.WorkerReplyAllow, nil
		}
	}
	a.mu.Lock()
	scope := a.workerScope(q.Call, q.Tool)
	a.mu.Unlock()
	base := a.questionFor(q.Call, q.Tool, scope)
	err := a.askAndApply(ctx, q.Call, q.Tool, scope, workerQuestion(q, base.Details, base.Prompt, base.Kind, base.Options))
	switch {
	case err == nil:
		return tools.WorkerReplyAllow, nil
	case errors.Is(err, tools.ErrDenied):
		return tools.WorkerReplyDeny, nil
	case errors.Is(err, tools.ErrAskCancelled):
		// Ctrl-C on the question refuses this call; the main turn goes on.
		return tools.WorkerReplyDeny, nil
	}
	return "", err // any other error aborts the turn, as on the main chain
}

// workerScope is the session-rule form of one worker call (design D3.3): shell
// and MCP calls keep the main scope, a file call records the absolute path,
// because a worker's paths are absolute and its cwd may be below the workspace.
func (a *chatApprover) workerScope(call agentcore.ToolCall, tool agentcore.Tool) approvalScope {
	scope := a.scopeFor(call, tool)
	if call.Name != "file_write" && call.Name != "file_edit" && call.Name != "file_remove" {
		return scope
	}
	pathValue, _ := call.Arguments["path"].(string)
	if !filepath.IsAbs(pathValue) {
		return scope // not a worker path: the main scope already fits
	}
	absolute := filepath.Clean(pathValue)
	scope.rule.Root = a.policy.Workspace
	if call.Name == "file_remove" {
		scope.key = absolute
		scope.rule.Path = []string{a.workerRulePath(absolute)}
		scope.description = approvalTr(a.translator).T("approval.scope.target")
		return scope
	}
	// A write or edit names a file: "always" covers the directory it is in.
	dir := filepath.Dir(absolute)
	scope.key = dir
	scope.rule.Path = []string{a.workerRulePath(filepath.Join(dir, "**"))}
	scope.description = approvalTr(a.translator).T("approval.scope.directory", map[string]any{"path": displaySafe(redact.Secrets(dir))})
	return scope
}

// workerRulePath is the rule pattern for an absolute worker path: relative to
// the workspace (the rule's root) when it lies inside it, else the absolute
// path. An allow rule must match both the path as written and its real
// spelling; an absolute pattern holds only one of them when the workspace has
// a short (8.3) or symlinked spelling, a relative one holds for both.
func (a *chatApprover) workerRulePath(absolute string) string {
	if rel, err := filepath.Rel(a.policy.Workspace, absolute); err == nil && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(absolute)
}

// workerSource labels a worker's question for the asker ("worker: <描述>").
func workerSource(q tools.WorkerQuestion) string {
	description := displaySafe(q.Source.Description)
	if description == "" {
		return "worker"
	}
	return "worker: " + description
}

// workerQuestion builds one layer's question: the details the layer shows, its
// prompt, the worker source and the call's own arguments, so the chat asker can
// label the question and render the diff that call would make.
func workerQuestion(q tools.WorkerQuestion, details []string, prompt string, kind tools.QuestionKind, options []tools.Option) tools.Question {
	return tools.Question{Tool: q.Call.Name, Details: details, Prompt: prompt,
		Source: workerSource(q), Workspace: q.Cwd, Args: q.Call.Arguments,
		CallID: q.Call.CallID, Kind: kind, Options: options}
}

// workerAskFailure maps an asker error to the worker's answer: Ctrl-C is a
// refusal of this call (the main turn does not abort), a missing terminal is a
// refusal too, and any other error stays an error. refused is true when reply
// already holds the answer.
func workerAskFailure(err error, tool, layer string) (refused bool, reply tools.WorkerReply, askErr error) {
	switch {
	case err == nil:
		return false, "", nil
	case errors.Is(err, tools.ErrAskCancelled):
		return true, tools.WorkerReplyDeny, nil
	case errors.Is(err, tools.ErrCannotAsk):
		return true, tools.WorkerReplyDeny, nil
	}
	slog.Warn("worker approval question failed", "tool", tool, "layer", layer, "err", err)
	return false, "", err
}

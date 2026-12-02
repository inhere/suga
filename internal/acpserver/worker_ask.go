package acpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// SessionGate is the session-level view of a turn gate that a worker of this
// ACP session needs (design D5): the external-origin set of the session, the
// main session's policy as ACP sees it, and the asker that shows one worker
// question to the client. internal/cli/acp.go asserts a TurnGate against it and
// fills wiring.WorkerOptions from it; a gate that does not implement it leaves
// the worker without an ACP policy or asker.
type SessionGate interface {
	// Origin is the session-level external-origin set: it outlives the runtime
	// of one prompt, so a worker sees what its parent read in an earlier prompt.
	Origin() *tools.ExternalOrigin
	// WorkerPolicy judges one worker call the way the main session would judge it.
	WorkerPolicy() tools.WorkerPolicy
	tools.WorkerAsker
}

// workerMetaKey is the _meta key of a worker permission request: the client
// finds the call's source there while the title stays the plain tool name, so a
// client rule keyed by tool name (gofer ask_tools) keeps matching (SR2-6).
const workerMetaKey = "suga.worker"

// workerLayerPolicy is the only layer an ACP asker is asked for: hard and
// non-hard dangerous deletes and external-origin hits are refused in the worker
// approval layer itself (design V11), and an outside directory is refused by the
// tool, so ACP never asks about them.
const workerLayerPolicy = "policy"

// workerSource is the _meta.suga.worker payload of one worker permission
// request. Only the fields the question carries are filled.
type workerSource struct {
	TaskID        string `json:"task_id,omitempty"`
	RequestID     string `json:"request_id,omitempty"`
	Description   string `json:"description,omitempty"`
	ChildSession  string `json:"child_session,omitempty"`
	ParentSession string `json:"parent_session,omitempty"`
}

// AskWorker asks the client one policy question of a worker call (design D5).
// A background worker reaches it through the main agent's task approve in the
// current prompt, a foreground worker through the prompt that runs it; either
// way the question rides on that prompt's connection, so no request crosses a
// prompt boundary.
//
// Order: judge, announce the call, ask, judge again (a deny rule added while the
// person was thinking wins), then report the call's status. A refusal is a
// deny reply, which the worker approval layer turns into its rule refusal; an
// error aborts the turn.
func (h *permissionHook) AskWorker(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	if h.conn == nil || q.Call.Name == "" {
		return tools.WorkerReplyDeny, nil
	}
	if q.Layer != workerLayerPolicy {
		// Fail closed for a layer ACP never asks: no question, no permission.
		return tools.WorkerReplyDeny, nil
	}
	shared := h.shared
	if shared == nil {
		return tools.WorkerReplyDeny, nil
	}
	if verdict, rule, _ := shared.decideWorker(q.Call, q.Tool); verdict == tools.WorkerRuleDeny {
		if rule != "" {
			tools.ReportRule(ctx, rule, "")
		}
		return tools.WorkerReplyDeny, nil
	}
	id := workerCallID(q)
	kind, _ := toolKind(q.Tool)
	// Locations, diff and content come from the worker's workspace, not the
	// session's: the call writes there, and the client shows those paths.
	locations := toolLocations(q.Cwd, q.Call.Arguments)
	content := workerContent(q, kind, locations)
	meta := workerMeta(q.Source)
	start := acp.StartToolCall(id, q.Call.Name, acp.WithStartKind(kind), acp.WithStartStatus(acp.ToolCallStatusPending),
		acp.WithStartLocations(locations), acp.WithStartContent(content), acp.WithStartRawInput(toolRawInput(q.Call.Arguments)))
	start.ToolCall.Meta = meta
	if err := h.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: h.sessionID, Update: start}); err != nil {
		return "", fmt.Errorf("send worker tool update: %w", err)
	}
	asked := time.Now()
	decision, err := h.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: h.sessionID,
		ToolCall: acp.ToolCallUpdate{
			ToolCallId: id,
			// The title stays the plain tool name (SR2-6): the source is in the
			// _meta below and in the content lines, never in the title.
			Title:     acp.PatchSet(q.Call.Name),
			Kind:      acp.PatchSet(kind),
			Locations: patchList(locations),
			Content:   patchList(content),
			RawInput:  rawInputPatch(toolRawInput(q.Call.Arguments)),
			Meta:      acp.PatchSet(meta),
			Status:    acp.PatchSet(acp.ToolCallStatusPending),
		},
		Options: []acp.PermissionOption{
			{Kind: acp.PermissionOptionKindAllowOnce, Name: "Allow once", OptionId: "allow"},
			{Kind: acp.PermissionOptionKindAllowAlways, Name: "Allow always", OptionId: "allow_always"},
			{Kind: acp.PermissionOptionKindRejectOnce, Name: "Reject", OptionId: "reject"},
			{Kind: acp.PermissionOptionKindRejectAlways, Name: "Reject always", OptionId: "reject_always"},
		},
	})
	if err != nil {
		// The turn (and with it the worker) was cancelled while the person was
		// thinking: the call never ran, so it closes as failed. The status goes
		// out on a detached context, or a cancelled one could never be written.
		h.finishWorkerCall(ctx, id, acp.ToolCallStatusFailed)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		return "", fmt.Errorf("%w: %v", ErrPermissionDenied, err)
	}
	if decision.Outcome.Cancelled != nil {
		h.finishWorkerCall(ctx, id, acp.ToolCallStatusFailed)
		return "", context.Canceled
	}
	selected := ""
	if decision.Outcome.Selected != nil {
		selected = string(decision.Outcome.Selected.OptionId)
	}
	_, _, scope := shared.decideWorker(q.Call, q.Tool)
	reply := h.workerReply(ctx, selected, scope, asked)
	// Judged again after the answer: a deny rule that appeared meanwhile (another
	// worker, another question, a rule reload) wins over an allow answer.
	if reply != tools.WorkerReplyDeny {
		if verdict, rule, _ := shared.decideWorker(q.Call, q.Tool); verdict == tools.WorkerRuleDeny {
			if rule != "" {
				tools.ReportRule(ctx, rule, "")
			}
			reply = tools.WorkerReplyDeny
		}
	}
	status := acp.ToolCallStatusInProgress
	if reply == tools.WorkerReplyDeny {
		status = acp.ToolCallStatusFailed
	}
	h.finishWorkerCall(ctx, id, status)
	if reply == tools.WorkerReplyDeny {
		return reply, nil
	}
	if selected == "allow_always" {
		// The always answer is a session rule, like the main chain's allow_always.
		h.session.add(scope, "allow")
	}
	return reply, nil
}

// workerReply maps the client's option onto a worker reply and its report; scope
// is the policy key the judgement used, so an allow_always / reject_always
// becomes a session rule on it.
func (h *permissionHook) workerReply(ctx context.Context, selected, scope string, asked time.Time) tools.WorkerReply {
	switch selected {
	case "allow":
		tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, time.Since(asked))
		return tools.WorkerReplyAllow
	case "allow_always":
		tools.ReportApprovalAnswer(ctx, tools.ApprovedAlways, time.Since(asked))
		return tools.WorkerReplyAlways
	case "reject_always":
		h.session.add(scope, "deny")
		tools.ReportApproval(ctx, tools.AskedAndDenied, time.Since(asked))
		return tools.WorkerReplyDeny
	default:
		tools.ReportApproval(ctx, tools.AskedAndDenied, time.Since(asked))
		return tools.WorkerReplyDeny
	}
}

// finishWorkerCall reports the status of a worker call. It is detached from the
// turn's cancellation, or a cancelled context could never write the failed
// status of a request that was in flight when the turn ended.
func (h *permissionHook) finishWorkerCall(ctx context.Context, id acp.ToolCallId, status acp.ToolCallStatus) {
	sendCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	_ = h.conn.SessionUpdate(sendCtx, acp.SessionNotification{SessionId: h.sessionID, Update: acp.UpdateToolCall(id, acp.WithUpdateStatus(status))})
}

// workerCallID is the call id of a worker permission request: the source's task
// and request for a background worker, the child session and the call for a
// foreground one.
func workerCallID(q tools.WorkerQuestion) acp.ToolCallId {
	if q.Source.TaskID != "" {
		return acp.ToolCallId(fmt.Sprintf("worker-%s-%s", q.Source.TaskID, q.Source.RequestID))
	}
	return acp.ToolCallId(fmt.Sprintf("worker-%s-%s", q.Source.ChildSession, q.Call.CallID))
}

// workerMeta is the _meta.suga.worker payload of the request.
func workerMeta(src tools.WorkerSource) acp.Meta {
	meta := acp.Meta{}
	_ = meta.Set(workerMetaKey, workerSource{TaskID: src.TaskID, RequestID: src.RequestID, Description: src.Description,
		ChildSession: src.ChildSession, ParentSession: src.ParentSession})
	return meta
}

// workerContent is the diff and the source lines of the request: the diff the
// main chain shows, then one text line saying which worker asks.
func workerContent(q tools.WorkerQuestion, kind acp.ToolKind, locations []acp.ToolCallLocation) []acp.ToolCallContent {
	content := toolDiff(q.Cwd, kind, locations, q.Call.Arguments)
	line := acp.TextBlock(workerSourceLine(q.Source))
	return append(content, acp.ToolCallContent{Content: &acp.ToolCallContentContent{Type: "content", Content: line}})
}

// workerSourceLine names the worker in the person's language, so the question
// never looks like a call of the main session.
func workerSourceLine(src tools.WorkerSource) string {
	var b strings.Builder
	b.WriteString("来源：")
	if src.TaskID != "" {
		b.WriteString("后台 worker 任务 " + src.TaskID)
		if src.RequestID != "" {
			b.WriteString(" 的审批请求 " + src.RequestID)
		}
	} else {
		b.WriteString("前台 worker")
	}
	if src.ChildSession != "" {
		b.WriteString("，子会话 " + src.ChildSession)
	}
	if src.Description != "" {
		b.WriteString("：" + src.Description)
	}
	return b.String()
}

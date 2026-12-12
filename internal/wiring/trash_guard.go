package wiring

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// trashOverflowChecker is implemented by file_remove (native.FileRemoveTool):
// it says whether a call moves more into the trash than tools.remove.trash_max_bytes.
type trashOverflowChecker interface {
	TrashOverflowOf(args map[string]any) (native.TrashOverflow, bool)
}

// trashOverflowOf reports whether call is a file_remove too big for the trash.
func trashOverflowOf(call agentcore.ToolCall, tool agentcore.Tool) (native.TrashOverflow, bool) {
	c, ok := tool.(trashOverflowChecker)
	if !ok {
		return native.TrashOverflow{}, false
	}
	return c.TrashOverflowOf(call.Arguments)
}

// trashQuestionText is the detail line and the prompt of the question "the
// trash cannot hold this: delete it for good?".
func trashQuestionText(t i18n.Translator, o native.TrashOverflow) (detail, prompt string) {
	detail = t.T("host.trash.detail", map[string]any{"path": displaySafe(o.Rel), "size": native.HumanBytes(o.Bytes),
		"files": strconv.FormatInt(o.Files, 10), "limit": native.HumanBytes(o.Limit)})
	return detail, t.T("host.trash.prompt", nil)
}

// permanentYes reads the answer of that question: only y / yes allow it, an
// empty line or anything else refuses.
func permanentYes(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// trashOverflow decides a file_remove that does not fit the trash. It is the
// same chain as a dangerous delete: the person is asked even with
// tools.approval: auto, trust or an earlier "always"; where nobody can be asked
// (run, ACP, an SDK host Approver) the call is refused. Only a yes puts the
// confirmation into the call's context (tools.ConfirmPermanentRemove), and the
// tool deletes for good only with it, so a path that never got here (approval
// turned off) is refused by the tool itself.
func (g *dangerGuard) trashOverflow(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, o native.TrashOverflow) error {
	if g.chat == nil {
		return tools.Denied(o.Refusal())
	}
	a := g.chat
	// An explicit deny rule still wins: the question replaces the ordinary
	// "allow file_remove?" step, not the rules that refuse the call outright.
	if action, hit, _ := a.policy.Decide(a.policy.targetFor(call, tool), tools.MetaOf(tool)); action == approvalrules.Deny && hit != nil {
		tools.ReportRule(ctx, hit.Summary(), "")
		return tools.Denied(fmt.Sprintf("规则 %s 拒绝执行 %s", hit.Summary(), call.Name))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	detail, prompt := trashQuestionText(approvalTr(a.translator), o)
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, tools.Question{Tool: call.Name, Details: []string{detail}, Prompt: prompt,
		Args: call.Arguments, CallID: call.CallID, Kind: tools.QuestionTrashOverflow, Options: trashOptions()})
	if errors.Is(err, tools.ErrCannotAsk) {
		return tools.Denied(o.Refusal())
	}
	if err != nil {
		return err
	}
	wait := time.Since(asked)
	if permanentYes(answer) && tools.ConfirmPermanentRemove(ctx, o.Abs) {
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		tools.ReportPermanentRemove(ctx, o.Bytes)
		return nil
	}
	tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
	return tools.Denied(o.Refusal() + " The user declined deleting it for good.")
}

// askWorkerTrash asks the trash layer for a worker, like trashOverflow does for
// the main chain.
func (a *chatApprover) askWorkerTrash(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	o, ok := trashOverflowOf(q.Call, q.Tool)
	if !ok {
		return tools.WorkerReplyAllow, nil // fits the trash by now: nothing to confirm
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	detail, prompt := trashQuestionText(approvalTr(a.translator), o)
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, workerQuestion(q, []string{detail}, prompt, tools.QuestionTrashOverflow, trashOptions()))
	if refused, reply, askErr := workerAskFailure(err, q.Call.Name, "trash"); refused || askErr != nil {
		return reply, askErr
	}
	wait := time.Since(asked)
	if permanentYes(answer) {
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		return tools.WorkerReplyAllow, nil
	}
	tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
	return tools.WorkerReplyDeny, nil
}

// trashLayer is the worker's trash question (after the danger checks): chat
// asks (a background worker's question goes to the person through task
// approve), everywhere else the call is refused. A yes fills the call's
// permanent-remove slot, which only this approver does.
func (a *workerApprover) trashLayer(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, o native.TrashOverflow, st *callState) error {
	if a.host.chat == nil {
		return a.refuse("trash", map[string]any{"name": call.Name, "path": o.Rel,
			"size": native.HumanBytes(o.Bytes), "limit": native.HumanBytes(o.Limit)})
	}
	reply, err := a.askLayer(ctx, call, tool, workerLayerTrash, o.Rel, st)
	if err := a.answered(ctx, call, tool, reply, err, st); err != nil {
		return err
	}
	if !tools.ConfirmPermanentRemove(ctx, o.Abs) {
		return a.refuse("trash", map[string]any{"name": call.Name, "path": o.Rel,
			"size": native.HumanBytes(o.Bytes), "limit": native.HumanBytes(o.Limit)})
	}
	tools.ReportPermanentRemove(ctx, o.Bytes)
	return nil
}

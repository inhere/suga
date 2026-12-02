package native

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// workerTaskActions is the part of the task tool description for send,
// approve and deny.
const workerTaskActions = " send: give a running background sub-agent a message (message); it reaches the " +
	"sub-agent with its next request. approve: pass a worker's approval request (request) to the person, who " +
	"answers it; deny: refuse it (request, optional reason). send, approve and deny only act on tasks of this session."

// TaskApprovals carries out approve and deny of a worker's approval request;
// the host implements it. The returned text is what the person (or the refusal)
// came to, for the model.
type TaskApprovals interface {
	Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
	Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
}

// SetApprovals enables approve and deny; without it they report no such request.
func (t *TaskTool) SetApprovals(a TaskApprovals) { t.approvals = a }

// workerAction runs send, approve or deny for the session's task id.
func (t *TaskTool) workerAction(ctx context.Context, sid, action, id string, args map[string]any) (string, error) {
	if id == "" {
		return "", fmt.Errorf("%s needs the task id", action)
	}
	if action == "send" {
		return t.send(sid, id, args)
	}
	request, _ := args["request"].(string)
	request = strings.TrimSpace(request)
	if request == "" {
		return "", fmt.Errorf("%s needs the request id", action)
	}
	if t.approvals == nil {
		return "", fmt.Errorf("no such request %q", request)
	}
	if action == "approve" {
		return t.approvals.Approve(ctx, sid, id, request)
	}
	reason, _ := args["reason"].(string)
	return t.approvals.Deny(ctx, sid, id, request, strings.TrimSpace(reason))
}

// send puts the message in the task's mailbox and tells the model how it was
// taken: held before the sub-agent starts, or queued for its next request.
func (t *TaskTool) send(sid, id string, args map[string]any) (string, error) {
	message, _ := args["message"].(string)
	if strings.TrimSpace(message) == "" {
		return "", errors.New("send needs a message")
	}
	mb, err := t.m.Mailbox(sid, id)
	if err != nil {
		return "", sendError(id, err)
	}
	state, err := mb.Deliver(message)
	if err != nil {
		return "", sendError(id, err)
	}
	if state == tasks.DeliverQueuedNotStarted {
		return fmt.Sprintf("message queued for task %s (it has not started yet; it is delivered with its first request)", id), nil
	}
	return fmt.Sprintf("message queued for task %s; it is delivered with the sub-agent's next request", id), nil
}

// sendError words why a message was not taken.
func sendError(id string, err error) error {
	switch {
	case errors.Is(err, tasks.ErrTaskEnded):
		return fmt.Errorf("task %s has ended; nothing was sent", id)
	case errors.Is(err, tasks.ErrTaskClosing):
		return fmt.Errorf("task %s is finishing and takes no more messages", id)
	case errors.Is(err, tasks.ErrQueueFull):
		return fmt.Errorf("task %s has too many undelivered messages; try again after it has taken some", id)
	case errors.Is(err, tasks.ErrNotDeliverable):
		return fmt.Errorf("task %s cannot take messages (only background sub-agents can)", id)
	}
	return err
}

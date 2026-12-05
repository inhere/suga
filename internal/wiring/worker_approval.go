package wiring

// Background approval forwarding (T7a, design D4). A background worker has no
// terminal of the main turn to ask on, so every question of one layer becomes a
// request in its task's mailbox; the main agent can only forward it to the
// person (task approve) or refuse it (task deny), never allow it by itself.
// The judgement of what has to be asked lives in worker_judge.go; this file
// only moves the question between the worker and the person.

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// workerApprovalWait is how long a request waits for an answer before it is
// withdrawn and the call is denied (V1). A request somebody has taken is not
// withdrawn: its answer is still coming.
const workerApprovalWait = 30 * time.Minute

// workerRequestSummaryRunes bounds the one-line summary of a request.
const workerRequestSummaryRunes = 200

// answeredByMainAgent marks an approval answer given by the main agent with
// task deny (ApprovalAnswer.By).
const answeredByMainAgent = "main_agent"

// workerDenyReasonRunes caps the main agent's task deny reason before it goes
// into the refusal the worker model reads.
const workerDenyReasonRunes = 200

// workerRequest is the payload stored with a filed request. task approve asks
// the person from this stored question, never from what the main agent says.
type workerRequest struct {
	Question tools.WorkerQuestion
	// Diff is reserved for a rendered change preview; the asker renders the
	// diff from Question.Call itself, so it is empty today.
	Diff string
}

// workerEvents records events in the worker's own (child) session; it is the
// child Runner's RecordEvent.
type workerEvents interface {
	Record(name string, attrs map[string]any)
}

// Event names recorded in the child session.
const (
	workerEventRequest = "approval_request"
	workerEventAnswer  = "approval_answer"
)

// forwardAsk files q as a request in mb, tells the main session about every
// request still open, and waits for the answer. The worker's clock is paused
// for the wait. A "deny" answer, the cap (wait) and a refusal all come back as
// WorkerReplyDeny, so they count toward the denial limit; the end of ctx (the
// worker ended) returns its error.
//
// On the cap or ctx end it calls Withdraw. Only a true result ends the wait
// (as timeout / ended): a false one means the request was taken, somebody is
// asking the person right now, and the wait goes on for that answer (or for ctx).
//
// The answer is returned next to the reply: the approver words the refusal for
// the worker from its outcome (timeout) and the main agent's reason (task deny).
func forwardAsk(ctx context.Context, mb *tasks.Mailbox, ev workerEvents, clock *personal.PausableClock, q tools.WorkerQuestion, wait time.Duration) (tools.WorkerReply, tasks.ApprovalAnswer, error) {
	id, answer := mb.Request(tasks.ApprovalRequest{Tool: q.Call.Name, Summary: requestSummary(q), Payload: workerRequest{Question: q}})
	if ev != nil {
		ev.Record(workerEventRequest, requestAttrs(q, id, "", ""))
	}
	mb.Notify(pendingNotice(mb, q))
	resume := clock.Pause()
	defer resume()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	timeout := timer.C
	done := ctx.Done()
	for {
		select {
		case a := <-answer:
			return answerReply(ev, q, id, a), a, nil
		case <-timeout:
			timeout = nil // the cap fires once; a taken request keeps waiting
			if mb.Withdraw(id, tasks.AnswerTimeout) {
				a := <-answer
				return answerReply(ev, q, id, a), a, nil
			}
		case <-done:
			done = nil
			if mb.Withdraw(id, tasks.AnswerEnded) {
				answerReply(ev, q, id, <-answer)
				return "", tasks.ApprovalAnswer{}, ctx.Err()
			}
			// Taken: the person's answer is coming, but nobody will read it
			// once the worker has gone. Mailbox.Close resolves the entry.
			return "", tasks.ApprovalAnswer{}, ctx.Err()
		}
	}
}

// answerReply records the answer and turns it into the worker's reply.
func answerReply(ev workerEvents, q tools.WorkerQuestion, id string, a tasks.ApprovalAnswer) tools.WorkerReply {
	if ev != nil {
		ev.Record(workerEventAnswer, requestAttrs(q, id, a.Outcome, a.By))
	}
	if a.Outcome == tasks.AnswerAllow {
		return tools.WorkerReplyAllow
	}
	return tools.WorkerReplyDeny
}

func requestAttrs(q tools.WorkerQuestion, id, outcome, by string) map[string]any {
	attrs := map[string]any{"parent_session_id": q.Source.ParentSession, "request_id": id, "tool": q.Call.Name, "layer": q.Layer}
	if outcome != "" {
		attrs["outcome"] = outcome
		attrs["by"] = by
	}
	return attrs
}

// requestSummary is the one line the main agent sees for a request: the tool,
// its main argument and the layer's detail, redacted and cut.
func requestSummary(q tools.WorkerQuestion) string {
	var parts []string
	for _, key := range []string{"command", "path", "url"} {
		if v, ok := q.Call.Arguments[key].(string); ok && v != "" {
			parts = append(parts, v)
			break
		}
	}
	if q.Detail != "" {
		parts = append(parts, "["+q.Detail+"]")
	}
	return cleanLine(strings.Join(parts, " "), workerRequestSummaryRunes)
}

// cleanLine is the model- and screen-safe form of free text: secrets redacted,
// control sequences removed, one line, cut to max runes.
func cleanLine(s string, max int) string {
	s = displaySafe(redact.Secrets(s))
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max]) + "…"
	}
	return s
}

// pendingNotice words the notice of the task: every request still waiting (a
// newer notice replaces the older one, so the last one holds the whole set),
// and the two actions that handle them.
func pendingNotice(mb *tasks.Mailbox, q tools.WorkerQuestion) string {
	tr := workerTextOf(nil)
	var b strings.Builder
	b.WriteString(tr("notice", nil))
	for _, r := range mb.Pending() {
		layer := q.Layer
		if p, ok := r.Payload.(workerRequest); ok {
			layer = p.Question.Layer
		}
		b.WriteString("\n" + tr("item", map[string]any{"id": r.ID, "layer": layer, "tool": r.Tool, "summary": r.Summary}))
	}
	b.WriteString("\n" + tr("hint", nil))
	return b.String()
}

// workerTextOf renders model-facing approval texts (nil translator: fallback).
func workerTextOf(tr i18n.Translator) func(key string, args map[string]any) string {
	return func(key string, args map[string]any) string {
		return workerText(tr, "model.worker.approval."+key, args)
	}
}

// workerAskFunc adapts a function (chat's askWorkerInPlace) to tools.WorkerAsker.
type workerAskFunc func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)

func (f workerAskFunc) AskWorker(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	return f(ctx, q)
}

// taskApprovals carries out task approve and deny (native.TaskApprovals).
type taskApprovals struct {
	tasks *tasks.Manager
	// ask is the forced Ask through the main chain: chat's askWorkerInPlace, the
	// prompt's gate in ACP. nil: there is nobody to ask, the request is refused.
	ask  tools.WorkerAsker
	wait time.Duration // the cap of a request that nobody took (production: workerApprovalWait)
	tr   i18n.Translator
}

// claim takes the request out of the task's mailbox. ended is the result text
// when the worker is gone; an error means the task or request does not exist.
func (a *taskApprovals) claim(sessionID, taskID, requestID string) (req tasks.ApprovalRequest, answer func(tasks.ApprovalAnswer) bool, done <-chan struct{}, ended string, err error) {
	text := workerTextOf(a.tr)
	mb, err := a.tasks.Mailbox(sessionID, taskID)
	if err == nil {
		req, answer, done, err = mb.Take(requestID)
	}
	switch {
	case err == nil:
		return req, answer, done, "", nil
	case errors.Is(err, tasks.ErrTaskEnded):
		return req, nil, nil, text("ended", map[string]any{"request": requestID}), nil
	case errors.Is(err, tasks.ErrRequestUnknown):
		return req, nil, nil, "", errors.New(text("unknown", map[string]any{"request": requestID}))
	}
	return req, nil, nil, "", err
}

// Approve hands the stored request to the person: a forced Ask through the main
// chain (also in auto mode), with the stored call as the content. The answer
// goes back to the worker; "allow" only when the person allowed it.
func (a *taskApprovals) Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error) {
	text := workerTextOf(a.tr)
	req, answer, done, ended, err := a.claim(sessionID, taskID, requestID)
	if ended != "" || err != nil {
		return ended, err
	}
	args := map[string]any{"request": requestID, "tool": req.Tool}
	stored, ok := req.Payload.(workerRequest)
	if !ok || a.ask == nil {
		// Nothing to ask with: refuse, so the worker does not wait for ever.
		if !answer(tasks.ApprovalAnswer{Outcome: tasks.AnswerDeny, By: "system", Reason: "no asker"}) {
			return text("ended", args), nil
		}
		return text("no_asker", args), nil
	}
	// The question is the stored one; the worker ending while it is shown
	// cancels the question (done is closed by the mailbox).
	askCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-done:
			cancel()
		case <-askCtx.Done():
		}
	}()
	q := stored.Question
	q.Forced = true
	q.Source.TaskID, q.Source.RequestID = taskID, requestID
	reply, askErr := a.ask.AskWorker(askCtx, q)
	select {
	case <-done:
		return text("ended", args), nil
	default:
	}
	if askErr != nil {
		// The main turn was cancelled or the asker failed: the worker still gets an answer.
		answer(tasks.ApprovalAnswer{Outcome: tasks.AnswerDeny, By: "system", Reason: askErr.Error()})
		return "", askErr
	}
	if reply == tools.WorkerReplyDeny {
		if !answer(tasks.ApprovalAnswer{Outcome: tasks.AnswerDeny, By: "user"}) {
			return text("ended", args), nil
		}
		return text("denied", args), nil
	}
	if !answer(tasks.ApprovalAnswer{Outcome: tasks.AnswerAllow, By: "user"}) {
		return text("ended", args), nil
	}
	return text("allowed", args), nil
}

// Deny refuses the stored request on the main agent's word (By main_agent).
func (a *taskApprovals) Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error) {
	text := workerTextOf(a.tr)
	req, answer, _, ended, err := a.claim(sessionID, taskID, requestID)
	if ended != "" || err != nil {
		return ended, err
	}
	args := map[string]any{"request": requestID, "tool": req.Tool}
	if !answer(tasks.ApprovalAnswer{Outcome: tasks.AnswerDeny, By: answeredByMainAgent, Reason: reason}) {
		return text("ended", args), nil
	}
	return text("main_denied", args), nil
}

// runnerEvents records approval events in the child session of one worker. The
// child Runner exists only after assembleWorker has built it, so it is bound late.
type runnerEvents struct {
	run *workerRun
	r   *personal.Runner
}

func (e *runnerEvents) bind(r *personal.Runner) { e.r = r }

func (e *runnerEvents) Record(name string, attrs map[string]any) {
	if e.r == nil {
		return
	}
	e.r.RecordEvent(context.Background(), e.run.sessionID(), personal.HostEvent{
		Kind: store.EventSession, Name: name, Status: "ok", Attrs: attrs})
}

// wireForward gives the approver of a background worker its way to ask: the
// forward into the task's mailbox. Without a mailbox, or without approvals on
// the host (no task tool), the approver keeps refusing with no_asker.
func (s *subAgents) wireForward(approver tools.Approver, req native.AgentRequest, clock *personal.PausableClock, ev workerEvents) {
	ap, ok := approver.(*workerApprover)
	if !ok || !req.Background || req.Mailbox == nil || s.worker == nil || s.worker.approvals == nil {
		return
	}
	mb, wait := req.Mailbox, s.worker.approvals.wait
	ap.forward = func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, tasks.ApprovalAnswer, error) {
		return forwardAsk(ctx, mb, ev, clock, q, wait)
	}
}

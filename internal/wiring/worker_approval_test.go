package wiring

// Tests of the background approval forwarding (T7a): forwardAsk files and waits,
// taskApprovals hands the stored request to the person, and the worker's
// approver asks through both, layer by layer.

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

const approvalGuard = 2 * time.Second

// recEvents records the events of a worker.
type recEvents struct {
	mu  sync.Mutex
	got []recEvent
}

type recEvent struct {
	name  string
	attrs map[string]any
}

func (r *recEvents) Record(name string, attrs map[string]any) {
	r.mu.Lock()
	r.got = append(r.got, recEvent{name, attrs})
	r.mu.Unlock()
}

func (r *recEvents) list() []recEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recEvent(nil), r.got...)
}

// noticeLog is the Reporter side of the manager: the notices a task left.
type noticeLog struct {
	mu   sync.Mutex
	last string
}

func (n *noticeLog) set(s string) { n.mu.Lock(); n.last = s; n.mu.Unlock() }
func (n *noticeLog) get() string  { n.mu.Lock(); defer n.mu.Unlock(); return n.last }

// approvalHarness is one background worker task with a mailbox: the manager,
// the task, the worker's own ctx and clock, and the events it recorded.
type approvalHarness struct {
	t       *testing.T
	m       *tasks.Manager
	sid     string
	taskID  string
	mb      *tasks.Mailbox
	ctx     context.Context // the main turn's ctx (session sid)
	wctx    context.Context // the worker's ctx
	wcancel context.CancelFunc
	stop    chan struct{}
	clock   *personal.PausableClock
	ev      *recEvents
	notices *noticeLog
}

func newApprovalHarness(t *testing.T) *approvalHarness {
	t.Helper()
	h := &approvalHarness{t: t, sid: "sg_main", stop: make(chan struct{}), clock: personal.NewPausableClock(nil),
		ev: &recEvents{}, notices: &noticeLog{}}
	dir := t.TempDir()
	h.m = tasks.NewManager(tasks.Config{Output: func(sid, id string) (string, string, error) {
		return filepath.Join(dir, id), "out", nil
	}})
	t.Cleanup(h.m.Close)
	h.ctx = api.WithSessionID(context.Background(), h.sid)
	h.wctx, h.wcancel = context.WithCancel(context.Background())
	t.Cleanup(h.wcancel)
	h.mb = tasks.NewMailbox()
	attached := make(chan struct{})
	info, err := h.m.Start(h.ctx, tasks.Spec{Kind: "agent", Summary: "worker", NoEndNotice: true, Mailbox: h.mb,
		Run: func(ctx context.Context, _ io.Writer, r tasks.Reporter) (int, error) {
			h.mb.Attach(&spyReporter{Reporter: r, log: h.notices})
			close(attached)
			select {
			case <-h.stop:
			case <-ctx.Done():
			}
			h.mb.Close()
			return 0, nil
		}})
	assert.Require(t, assert.NoErr(t, err))
	<-attached
	h.taskID = info.ID
	return h
}

// spyReporter keeps the last notice text.
type spyReporter struct {
	tasks.Reporter
	log *noticeLog
}

func (s *spyReporter) Notify(text string) { s.log.set(text); s.Reporter.Notify(text) }

// endWorker ends the worker: its ctx, and the task (which closes the mailbox).
func (h *approvalHarness) endWorker() {
	h.wcancel()
	close(h.stop)
	for i := 0; i < 200; i++ {
		if _, err := h.m.Mailbox(h.sid, h.taskID); err != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatal("the worker task did not end")
}

type askResult struct {
	reply tools.WorkerReply
	err   error
}

// ask runs forwardAsk of the worker in a goroutine.
func (h *approvalHarness) ask(q tools.WorkerQuestion, wait time.Duration) <-chan askResult {
	out := make(chan askResult, 1)
	go func() {
		reply, _, err := forwardAsk(h.wctx, h.mb, h.ev, h.clock, q, wait)
		out <- askResult{reply, err}
	}()
	return out
}

// waitPending waits until n requests are open and returns them.
func (h *approvalHarness) waitPending(n int) []tasks.ApprovalRequest {
	h.t.Helper()
	deadline := time.Now().Add(approvalGuard)
	for time.Now().Before(deadline) {
		if p := h.mb.Pending(); len(p) == n {
			return p
		}
		time.Sleep(5 * time.Millisecond)
	}
	h.t.Fatalf("expected %d pending requests, have %d", n, len(h.mb.Pending()))
	return nil
}

// waitNotice waits until the task's last notice names id.
func (h *approvalHarness) waitNotice(id string) string {
	h.t.Helper()
	deadline := time.Now().Add(approvalGuard)
	for time.Now().Before(deadline) {
		if n := h.notices.get(); strings.Contains(n, id) {
			return n
		}
		time.Sleep(5 * time.Millisecond)
	}
	h.t.Fatalf("no notice names request %s", id)
	return ""
}

func (h *approvalHarness) result(c <-chan askResult) askResult {
	h.t.Helper()
	select {
	case r := <-c:
		return r
	case <-time.After(approvalGuard):
		h.t.Fatal("the ask did not return within the guard")
	}
	return askResult{}
}

func (h *approvalHarness) approvals(ask tools.WorkerAsker) *taskApprovals {
	return &taskApprovals{tasks: h.m, ask: ask, wait: approvalGuard}
}

func (h *approvalHarness) eventNames() []string {
	var names []string
	for _, e := range h.ev.list() {
		names = append(names, e.name)
	}
	return names
}

func policyQuestion(call agentcore.ToolCall, cwd string) tools.WorkerQuestion {
	return tools.WorkerQuestion{Call: call, Tool: writeTool(), Cwd: cwd, Layer: workerLayerPolicy,
		Source: tools.WorkerSource{Description: "d", ChildSession: testChildSession, ParentSession: testParentSession}}
}

func TestForwardAsk(t *testing.T) {
	cwd := t.TempDir()
	q := policyQuestion(writeCall(filepath.Join(cwd, "a.txt")), cwd)

	t.Run("files a request, notifies and returns the person's allow", func(t *testing.T) {
		h := newApprovalHarness(t)
		res := h.ask(q, approvalGuard)
		reqs := h.waitPending(1)
		assert.Eq(t, "file_write", reqs[0].Tool)
		notice := h.waitNotice(reqs[0].ID)
		assert.StrContains(t, notice, reqs[0].ID)
		assert.StrContains(t, notice, "task approve")
		assert.StrContains(t, notice, "task deny")
		got, err := h.approvals(workerAskFunc(func(context.Context, tools.WorkerQuestion) (tools.WorkerReply, error) {
			return tools.WorkerReplyAllow, nil
		})).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.StrContains(t, got, "批准")
		r := h.result(res)
		assert.NoErr(t, r.err)
		assert.Eq(t, tools.WorkerReplyAllow, r.reply)
	})

	t.Run("two concurrent requests are both in the notice", func(t *testing.T) {
		h := newApprovalHarness(t)
		h.ask(q, approvalGuard)
		h.ask(policyQuestion(writeCall(filepath.Join(cwd, "b.txt")), cwd), approvalGuard)
		reqs := h.waitPending(2)
		// The notice follows the request; wait until the last one holds the set.
		h.waitNotice(reqs[0].ID)
		h.waitNotice(reqs[1].ID)
		assert.StrContains(t, h.notices.get(), reqs[0].ID)
		assert.StrContains(t, h.notices.get(), reqs[1].ID)
	})

	t.Run("the cap denies, withdraws the request and a late approve finds none", func(t *testing.T) {
		h := newApprovalHarness(t)
		asker := &fakeWorkerAsker{reply: tools.WorkerReplyAllow}
		res := h.ask(q, 50*time.Millisecond)
		reqs := h.waitPending(1)
		r := h.result(res)
		assert.NoErr(t, r.err)
		assert.Eq(t, tools.WorkerReplyDeny, r.reply)
		assert.Len(t, h.mb.Pending(), 0)
		got, err := h.approvals(asker).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.Empty(t, got)
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "不存在")
		assert.Len(t, asker.questions, 0)
		events := h.ev.list()
		assert.Require(t, assert.Len(t, events, 2))
		assert.Eq(t, workerEventAnswer, events[1].name)
		assert.Eq(t, tasks.AnswerTimeout, events[1].attrs["outcome"])
		assert.Eq(t, "system", events[1].attrs["by"])
	})

	t.Run("a taken request is not withdrawn at the cap: the answer is waited for", func(t *testing.T) {
		h := newApprovalHarness(t)
		res := h.ask(q, 50*time.Millisecond)
		reqs := h.waitPending(1)
		_, answer, _, err := h.mb.Take(reqs[0].ID)
		assert.Require(t, assert.NoErr(t, err))
		select {
		case r := <-res:
			t.Fatalf("returned at the cap although the request was taken: %+v", r)
		case <-time.After(250 * time.Millisecond):
		}
		assert.True(t, answer(tasks.ApprovalAnswer{Outcome: tasks.AnswerAllow, By: "user"}))
		r := h.result(res)
		assert.NoErr(t, r.err)
		assert.Eq(t, tools.WorkerReplyAllow, r.reply)
	})

	t.Run("the worker's ctx ending withdraws the request", func(t *testing.T) {
		h := newApprovalHarness(t)
		res := h.ask(q, approvalGuard)
		h.waitPending(1)
		h.wcancel()
		r := h.result(res)
		assert.True(t, errors.Is(r.err, context.Canceled), "%v", r.err)
		assert.Len(t, h.mb.Pending(), 0)
		last := h.ev.list()
		assert.Eq(t, tasks.AnswerEnded, last[len(last)-1].attrs["outcome"])
	})

	t.Run("the worker's clock stands still while it waits", func(t *testing.T) {
		h := newApprovalHarness(t)
		res := h.ask(q, approvalGuard)
		reqs := h.waitPending(1)
		first := h.clock.Now()
		time.Sleep(60 * time.Millisecond)
		assert.True(t, h.clock.Now().Equal(first), "the clock moved while the request waited")
		assert.NoErr(t, mustDeny(t, h, reqs[0].ID, ""))
		h.result(res)
		time.Sleep(20 * time.Millisecond)
		assert.True(t, h.clock.Now().After(first), "the clock does not run again after the answer")
	})

	t.Run("task wait returns as soon as a request is filed", func(t *testing.T) {
		h := newApprovalHarness(t)
		type waited struct {
			info    tasks.Info
			outcome tasks.WaitOutcome
		}
		out := make(chan waited, 1)
		go func() {
			info, outcome, _ := h.m.Wait(h.ctx, h.sid, h.taskID, 10*time.Second)
			out <- waited{info, outcome}
		}()
		time.Sleep(50 * time.Millisecond)
		h.ask(q, approvalGuard)
		select {
		case w := <-out:
			assert.Eq(t, tasks.WaitUpdated, w.outcome)
			assert.Eq(t, 1, w.info.Approvals)
		case <-time.After(approvalGuard):
			t.Fatal("Wait did not return for the request")
		}
	})

	t.Run("the event content", func(t *testing.T) {
		h := newApprovalHarness(t)
		res := h.ask(q, approvalGuard)
		reqs := h.waitPending(1)
		assert.NoErr(t, mustDeny(t, h, reqs[0].ID, "no"))
		h.result(res)
		assert.Eq(t, []string{workerEventRequest, workerEventAnswer}, h.eventNames())
		events := h.ev.list()
		assert.Eq(t, testParentSession, events[0].attrs["parent_session_id"])
		assert.Eq(t, reqs[0].ID, events[0].attrs["request_id"])
		assert.Eq(t, "file_write", events[0].attrs["tool"])
		assert.Eq(t, "deny", events[1].attrs["outcome"])
		assert.Eq(t, "main_agent", events[1].attrs["by"])
	})
}

// mustDeny refuses the request through task deny.
func mustDeny(t *testing.T, h *approvalHarness, id, reason string) error {
	t.Helper()
	_, err := h.approvals(nil).Deny(h.ctx, h.sid, h.taskID, id, reason)
	return err
}

// chatApprovals is the approvals of the real chat approver over harness h.
func chatApprovals(h *approvalHarness, c *workerCase) *taskApprovals {
	return h.approvals(workerAskFunc(c.approver.askWorkerInPlace))
}

func TestTaskApprovals(t *testing.T) {
	t.Run("auto mode still asks the person, from the stored request", func(t *testing.T) {
		h := newApprovalHarness(t)
		c := newWorkerCase(t, func(tools.Question) string { return "y" }, true)
		cwd := filepath.Join(c.ws, "sub")
		res := h.ask(policyQuestion(c.write("a.txt"), cwd), approvalGuard)
		reqs := h.waitPending(1)
		got, err := chatApprovals(h, c).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.StrContains(t, got, "批准")
		assert.Require(t, assert.Len(t, c.asker.questions, 1))
		assert.Eq(t, "file_write", c.asker.questions[0].Tool)
		assert.Eq(t, c.write("a.txt").Arguments, c.asker.questions[0].Args)
		assert.Eq(t, tools.WorkerReplyAllow, h.result(res).reply)
	})

	t.Run("the person's no is the worker's deny", func(t *testing.T) {
		h := newApprovalHarness(t)
		c := newWorkerCase(t, func(tools.Question) string { return "n" }, false)
		res := h.ask(policyQuestion(c.write("a.txt"), filepath.Join(c.ws, "sub")), approvalGuard)
		reqs := h.waitPending(1)
		got, err := chatApprovals(h, c).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.StrContains(t, got, "拒绝")
		assert.Eq(t, tools.WorkerReplyDeny, h.result(res).reply)
	})

	t.Run("a deny rule added after the request is filed: nobody is asked", func(t *testing.T) {
		h := newApprovalHarness(t)
		c := newWorkerCase(t, func(tools.Question) string { return "y" }, false)
		res := h.ask(policyQuestion(c.write("a.txt"), filepath.Join(c.ws, "sub")), approvalGuard)
		reqs := h.waitPending(1)
		c.approver.policy.Rules = append(c.approver.policy.Rules,
			approvalrules.Rule{Source: approvalrules.SourceSession, Index: 1, Tool: "file_write", Action: approvalrules.Deny})
		_, err := chatApprovals(h, c).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.Len(t, c.asker.questions, 0)
		assert.Eq(t, tools.WorkerReplyDeny, h.result(res).reply)
	})

	t.Run("an answer that adds a deny rule still loses to the rule", func(t *testing.T) {
		h := newApprovalHarness(t)
		var c *workerCase
		c = newWorkerCase(t, func(tools.Question) string {
			// The person answers yes while a deny rule appears meanwhile.
			c.approver.policy.Rules = append(c.approver.policy.Rules, approvalrules.Rule{Source: approvalrules.SourceSession, Index: 1, Tool: "file_write", Action: approvalrules.Deny})
			return "y"
		}, false)
		res := h.ask(policyQuestion(c.write("a.txt"), filepath.Join(c.ws, "sub")), approvalGuard)
		reqs := h.waitPending(1)
		_, err := chatApprovals(h, c).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyDeny, h.result(res).reply)
	})

	t.Run("deny carries the reason and is the main agent's", func(t *testing.T) {
		h := newApprovalHarness(t)
		id, answer := h.mb.Request(tasks.ApprovalRequest{Tool: "file_write", Payload: workerRequest{}})
		got, err := h.approvals(nil).Deny(h.ctx, h.sid, h.taskID, id, "too risky")
		assert.NoErr(t, err)
		assert.StrContains(t, got, id)
		a := <-answer
		assert.Eq(t, tasks.AnswerDeny, a.Outcome)
		assert.Eq(t, "main_agent", a.By)
		assert.Eq(t, "too risky", a.Reason)
	})

	t.Run("approve after the worker ended says so and asks nobody", func(t *testing.T) {
		h := newApprovalHarness(t)
		asker := &fakeWorkerAsker{reply: tools.WorkerReplyAllow}
		id, _ := h.mb.Request(tasks.ApprovalRequest{Tool: "file_write", Payload: workerRequest{}})
		h.endWorker()
		got, err := h.approvals(asker).Approve(h.ctx, h.sid, h.taskID, id)
		assert.NoErr(t, err)
		assert.StrContains(t, got, "worker 已结束")
		assert.Len(t, asker.questions, 0)
	})

	t.Run("the worker ending while the person is asked: the result says so", func(t *testing.T) {
		h := newApprovalHarness(t)
		id, _ := h.mb.Request(tasks.ApprovalRequest{Tool: "file_write", Payload: workerRequest{}})
		asking := make(chan struct{})
		ask := workerAskFunc(func(ctx context.Context, _ tools.WorkerQuestion) (tools.WorkerReply, error) {
			close(asking)
			<-ctx.Done()
			return "", ctx.Err()
		})
		out := make(chan string, 1)
		go func() {
			got, _ := h.approvals(ask).Approve(h.ctx, h.sid, h.taskID, id)
			out <- got
		}()
		<-asking
		h.endWorker()
		select {
		case got := <-out:
			assert.StrContains(t, got, "worker 已结束")
		case <-time.After(approvalGuard):
			t.Fatal("approve did not return after the worker ended")
		}
	})

	t.Run("an asker failure still answers the worker (deny) and returns the error", func(t *testing.T) {
		h := newApprovalHarness(t)
		c := newWorkerCase(t, nil, false)
		res := h.ask(policyQuestion(c.write("a.txt"), filepath.Join(c.ws, "sub")), approvalGuard)
		reqs := h.waitPending(1)
		boom := errors.New("boom")
		_, err := h.approvals(workerAskFunc(func(context.Context, tools.WorkerQuestion) (tools.WorkerReply, error) {
			return "", boom
		})).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.True(t, errors.Is(err, boom))
		assert.Eq(t, tools.WorkerReplyDeny, h.result(res).reply)
	})

	t.Run("no asker refuses the request", func(t *testing.T) {
		h := newApprovalHarness(t)
		res := h.ask(policyQuestion(writeCall("a.txt"), t.TempDir()), approvalGuard)
		reqs := h.waitPending(1)
		got, err := h.approvals(nil).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.StrContains(t, got, "拒绝")
		assert.Eq(t, tools.WorkerReplyDeny, h.result(res).reply)
	})

	t.Run("always lands on the main session", func(t *testing.T) {
		h := newApprovalHarness(t)
		c := newWorkerCase(t, func(tools.Question) string { return "a" }, false)
		res := h.ask(policyQuestion(c.write("a.txt"), filepath.Join(c.ws, "sub")), approvalGuard)
		reqs := h.waitPending(1)
		_, err := chatApprovals(h, c).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, h.result(res).reply)
		assert.Require(t, assert.Len(t, c.approver.policy.Rules, 1))
		assert.Eq(t, approvalrules.SourceSession, c.approver.policy.Rules[0].Source)
	})

	t.Run("an outside directory answer lands on the main session", func(t *testing.T) {
		h := newApprovalHarness(t)
		asker := &scriptedAsker{answers: []string{"w"}}
		oc := newOutsideCase(t, asker, outsideCaseOptions{askOutside: boolPtr(true)})
		approver := newChatApprover(chatApproverOptions{asker: asker, workspace: oc.ws, dirs: oc.rt.AddDirs, askOutside: true})
		approver.SetAddDirs(oc.rt.SessionAddDirs())
		childID := "sg_child_t7a"
		assert.NoErr(t, oc.rt.repo.CreateSession(h.ctx, store.Session{ID: childID, Title: "worker"}))
		t.Cleanup(func() { assert.NoErr(t, oc.rt.repo.DeleteSession(h.ctx, childID)) })
		approver.SetSessionMetaAppender(oc.rt.repo.AppendSessionMetaList)
		call := agentcore.ToolCall{Name: "file_write", Arguments: map[string]any{"path": filepath.Join(oc.outside, "n.txt"), "content": "x"}}
		q := tools.WorkerQuestion{Call: call, Tool: writeTool(), Cwd: oc.ws, Layer: workerLayerOutside,
			Source: tools.WorkerSource{ChildSession: childID}}
		res := h.ask(q, approvalGuard)
		reqs := h.waitPending(1)
		_, err := h.approvals(workerAskFunc(approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, h.result(res).reply)
		assert.Eq(t, []string{realDir(t, oc.outside) + ":rw"}, oc.rt.AddDirs.List())
	})
}

// forwardedEnv is a chat worker env whose background approver forwards into the
// mailbox of h, the way assembleWorker wires it.
func forwardedEnv(t *testing.T, h *approvalHarness, answer func(q tools.Question) string, auto bool) *workerEnv {
	e := newChatWorkerEnv(t, answer, auto)
	e.ap.background = true
	e.ap.clock = h.clock
	e.ap.forward = func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, tasks.ApprovalAnswer, error) {
		return forwardAsk(ctx, h.mb, h.ev, h.clock, q, approvalGuard)
	}
	return e
}

// decideAsync runs the worker's Decide in a goroutine.
func decideAsync(e *workerEnv, call agentcore.ToolCall, tool agentcore.Tool) <-chan error {
	out := make(chan error, 1)
	go func() { out <- e.decide(call, tool) }()
	return out
}

func waitErr(t *testing.T, c <-chan error) error {
	t.Helper()
	select {
	case err := <-c:
		return err
	case <-time.After(approvalGuard):
		t.Fatal("the worker's call did not return within the guard")
	}
	return nil
}

func TestWorkerApproval(t *testing.T) {
	t.Run("a rule deny files no request (background TestWorkerDenyWins)", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		e.setRules(e.denyRule("file_write"))
		err := e.decide(writeCall("a.txt"), writeTool())
		assert.True(t, isRefusal(err), "%v", err)
		assert.Len(t, h.mb.Pending(), 0)
		assert.Len(t, h.ev.list(), 0)
	})

	t.Run("auto mode: a worker write needs no request, nothing is filed", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "n" }, true)
		assert.NoErr(t, e.decide(writeCall("a.txt"), writeTool()))
		assert.Len(t, h.mb.Pending(), 0)
	})

	t.Run("a policy ask files a request; approve forwards it and the call runs", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		res := decideAsync(e, writeCall("a.txt"), writeTool())
		reqs := h.waitPending(1)
		_, err := h.approvals(workerAskFunc(e.cc.approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.NoErr(t, waitErr(t, res))
		assert.Len(t, e.cc.asker.questions, 1)
		var rep native.AgentReport
		e.ch.Fill(&rep)
		assert.Eq(t, 1, rep.Approvals)
	})

	t.Run("origin then policy: the origin answer confirms, policy is not asked again", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		e.origin.Record(testParentSession, "web_fetch", fetchedPage)
		res := decideAsync(e, shellCall(copiedCommand), e.shell())
		reqs := h.waitPending(1)
		p, ok := reqs[0].Payload.(workerRequest)
		assert.Require(t, assert.True(t, ok))
		assert.Eq(t, workerLayerOrigin, p.Question.Layer)
		_, err := h.approvals(workerAskFunc(e.cc.approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.NoErr(t, waitErr(t, res))
		assert.Len(t, h.mb.Pending(), 0)
		assert.Len(t, e.cc.asker.questions, 1, "origin confirmed: no policy question")
	})

	t.Run("a remembered snippet: only the policy layer is asked, forced", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		e.origin.Record(testParentSession, "web_fetch", fetchedPage)
		hit, ok := e.origin.Find(testParentSession, shellCall(copiedCommand).Arguments)
		assert.Require(t, assert.True(t, ok))
		e.origin.Allow(testParentSession, hit)
		res := decideAsync(e, shellCall(copiedCommand), e.shell())
		reqs := h.waitPending(1)
		p := reqs[0].Payload.(workerRequest)
		assert.Eq(t, workerLayerPolicy, p.Question.Layer)
		_, err := h.approvals(workerAskFunc(e.cc.approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.NoErr(t, waitErr(t, res))
	})

	t.Run("a deny at the origin layer stops the later layers", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "n" }, false)
		e.origin.Record(testParentSession, "web_fetch", fetchedPage)
		res := decideAsync(e, shellCall(copiedCommand), e.shell())
		reqs := h.waitPending(1)
		_, err := h.approvals(workerAskFunc(e.cc.approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		err = waitErr(t, res)
		assert.True(t, isHumanDenial(err), "%v", err)
		assert.Len(t, h.mb.Pending(), 0)
		assert.Len(t, e.cc.asker.questions, 1)
	})

	t.Run("the main agent's deny is the worker's counted refusal", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		res := decideAsync(e, writeCall("a.txt"), writeTool())
		reqs := h.waitPending(1)
		assert.NoErr(t, mustDeny(t, h, reqs[0].ID, "not now"))
		err := waitErr(t, res)
		assert.True(t, isHumanDenial(err), "%v", err)
		assert.Len(t, e.cc.asker.questions, 0)
		var rep native.AgentReport
		e.ch.Fill(&rep)
		assert.Eq(t, 1, rep.Denied)
	})

	t.Run("a deny rule that appears after the request: refused, nobody asked", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		res := decideAsync(e, writeCall("a.txt"), writeTool())
		reqs := h.waitPending(1)
		e.setRules(e.denyRule("file_write"))
		_, err := h.approvals(workerAskFunc(e.cc.approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		err = waitErr(t, res)
		assert.True(t, isRefusal(err), "%v", err)
		assert.Len(t, e.cc.asker.questions, 0)
	})

	t.Run("without a task tool nothing is wired and nothing panics", func(t *testing.T) {
		sa := &subAgents{worker: &workerHost{}}
		sa.wireForward(&workerApprover{}, native.AgentRequest{Background: true, Mailbox: tasks.NewMailbox()}, personal.NewPausableClock(nil), nil)
		wireTaskApprovals(sa.worker, nil, nil)
		assert.Nil(t, sa.worker.approvals)
		ap := &workerApprover{background: true}
		sa.wireForward(ap, native.AgentRequest{Background: true, Mailbox: tasks.NewMailbox()}, personal.NewPausableClock(nil), nil)
		assert.Nil(t, ap.forward, "no approvals on the host: the approver keeps refusing")
	})
}

func TestWorkerApprovalWiring(t *testing.T) {
	settings := appconfig.AgentSettings{Enabled: true, Worker: true}
	opts := func(m *tasks.Manager) Options { return Options{Tasks: m, Worker: WorkerOptions{Enabled: true}} }
	wire := func(m *tasks.Manager, taskTool *native.TaskTool) *subAgents {
		sa := &subAgents{fork: &forkHost{}}
		wireWorker(opts(m), sa, native.NewAgentTool(sa), taskTool, nil, tools.NewExternalOrigin(), nil, true, settings)
		return sa
	}
	t.Run("a task tool gets the approvals with the production cap", func(t *testing.T) {
		h := newApprovalHarness(t)
		taskTool := native.NewTaskTool(h.m, time.Second)
		sa := wire(h.m, taskTool)
		assert.Require(t, assert.NotNil(t, sa.worker.approvals))
		assert.Eq(t, workerApprovalWait, sa.worker.approvals.wait)
		// task approve now reaches the approvals: an unknown request is worded by them.
		_, err := taskTool.Execute(h.ctx, api.ToolCall{Name: "task", Arguments: map[string]any{"action": "approve", "id": h.taskID, "request": "r9"}})
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "不存在")
		// And a background worker's approver forwards into the mailbox.
		ap := &workerApprover{background: true}
		sa.wireForward(ap, native.AgentRequest{Background: true, Mailbox: h.mb}, h.clock, h.ev)
		assert.NotNil(t, ap.forward)
		foreground := &workerApprover{}
		sa.wireForward(foreground, native.AgentRequest{Mailbox: h.mb}, h.clock, h.ev)
		assert.Nil(t, foreground.forward, "a foreground worker asks in place")
	})
	t.Run("no task tool: nothing wired", func(t *testing.T) {
		h := newApprovalHarness(t)
		sa := wire(h.m, nil)
		assert.NotNil(t, sa.worker)
		assert.Nil(t, sa.worker.approvals)
	})
}

// TestWorkerApprovalEvents: the events land in the child session's trace with
// the attrs of the plan, through the child Runner's RecordEvent.
func TestWorkerApprovalEvents(t *testing.T) {
	rt, session, _, _ := openWorkerChat(t, nil, nil, false)
	ctx := context.Background()
	h := newApprovalHarness(t)
	run := &workerRun{}
	run.setSession(session)
	ev := &runnerEvents{run: run}
	ev.bind(rt.Runner)
	cwd := t.TempDir()
	h.ev = &recEvents{}
	go func() {
		_, _, _ = forwardAsk(h.wctx, h.mb, ev, h.clock, policyQuestion(writeCall(filepath.Join(cwd, "a.txt")), cwd), approvalGuard)
	}()
	reqs := h.waitPending(1)
	assert.NoErr(t, mustDeny(t, h, reqs[0].ID, "no"))
	var events []store.Event
	for i := 0; i < 200 && len(events) < 2; i++ {
		var err error
		events, err = rt.repo.ListEvents(ctx, store.EventFilter{SessionID: session, Kinds: []string{store.EventSession}})
		assert.NoErr(t, err)
		time.Sleep(10 * time.Millisecond)
	}
	byName := map[string]store.Event{}
	for _, e := range events {
		byName[e.Name] = e
	}
	req, ok := byName[workerEventRequest]
	assert.Require(t, assert.True(t, ok, "events: %v", events))
	assert.Eq(t, testParentSession, req.Attrs["parent_session_id"])
	assert.Eq(t, reqs[0].ID, req.Attrs["request_id"])
	assert.Eq(t, "file_write", req.Attrs["tool"])
	ans, ok := byName[workerEventAnswer]
	assert.Require(t, assert.True(t, ok))
	assert.Eq(t, "deny", ans.Attrs["outcome"])
	assert.Eq(t, "main_agent", ans.Attrs["by"])
}

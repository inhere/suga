package native

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// fakeApprovals records what the task tool forwards.
type fakeApprovals struct {
	calls []string
	err   error
}

func (f *fakeApprovals) Approve(_ context.Context, sid, task, req string) (string, error) {
	f.calls = append(f.calls, fmt.Sprintf("approve %s %s %s", sid, task, req))
	return "the person allowed it", f.err
}

func (f *fakeApprovals) Deny(_ context.Context, sid, task, req, reason string) (string, error) {
	f.calls = append(f.calls, fmt.Sprintf("deny %s %s %s %q", sid, task, req, reason))
	return "denied", f.err
}

func TestTaskWorkerSchema(t *testing.T) {
	tool := NewTaskTool(newAgentTaskManager(t, tasks.Limits{}), 0)
	props := tool.Schema().InputSchema["properties"].(map[string]any)
	assert.Eq(t, []any{"list", "output", "wait", "kill", "send", "approve", "deny"}, props["action"].(map[string]any)["enum"])
	for _, name := range []string{"message", "request", "reason"} {
		assert.NotNil(t, props[name])
	}
	assert.StrContains(t, tool.Description(), "only act on tasks of this session")
}

func TestTaskWorkerActions(t *testing.T) {
	ctx := api.WithSessionID(context.Background(), "s1")
	call := func(tool *TaskTool, args map[string]any) (string, error) {
		res, err := tool.Execute(ctx, api.ToolCall{CallID: "c1", Name: "task", Arguments: args})
		if err != nil {
			return "", err
		}
		return res.Content, nil
	}
	// mailboxTask starts a function task with a mailbox that runs until killed.
	mailboxTask := func(t *testing.T, m *tasks.Manager) *tasks.Mailbox {
		t.Helper()
		mb := tasks.NewMailbox()
		attached := make(chan struct{})
		_, err := m.Start(ctx, tasks.Spec{Kind: "agent", Summary: "agent: x", NoEndNotice: true, Mailbox: mb,
			Run: func(ctx context.Context, _ io.Writer, r tasks.Reporter) (int, error) {
				mb.Attach(r)
				close(attached)
				<-ctx.Done()
				mb.Close()
				return 1, nil
			}})
		assert.Require(t, assert.NoErr(t, err))
		<-attached
		return mb
	}

	t.Run("send: queued before the sub-agent started", func(t *testing.T) {
		m := newAgentTaskManager(t, tasks.Limits{})
		mailboxTask(t, m)
		text, err := call(NewTaskTool(m, 0), map[string]any{"action": "send", "id": "t1", "message": "use tabs"})
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, text, "has not started yet")
	})
	t.Run("send: queued for the next request once bound", func(t *testing.T) {
		m := newAgentTaskManager(t, tasks.Limits{})
		mb := mailboxTask(t, m)
		var got []string
		mb.Bind(func(text string) (tasks.DeliverState, error) {
			got = append(got, text)
			return tasks.DeliverQueued, nil
		})
		text, err := call(NewTaskTool(m, 0), map[string]any{"action": "send", "id": "t1", "message": "use tabs"})
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, text, "next request")
		assert.Eq(t, []string{"use tabs"}, got)
	})
	t.Run("send: the four refusals", func(t *testing.T) {
		m := newAgentTaskManager(t, tasks.Limits{})
		tool := NewTaskTool(m, 0)
		mb := mailboxTask(t, m)
		send := func(id string) error {
			_, err := call(tool, map[string]any{"action": "send", "id": id, "message": "hi"})
			return err
		}
		// Queue full: the buffer holds MailboxCapacity messages.
		for i := 0; i < tasks.MailboxCapacity; i++ {
			assert.NoErr(t, send("t1"))
		}
		assert.ErrMsgContains(t, send("t1"), "too many undelivered")
		// Closing: the mailbox closed while the task still runs.
		mb.Close()
		assert.ErrMsgContains(t, send("t1"), "finishing")
		// Ended.
		_, err := m.Kill("s1", "t1")
		assert.NoErr(t, err)
		assert.ErrMsgContains(t, send("t1"), "has ended")
		// A task with no mailbox, and an unknown one.
		_, err = m.Start(ctx, tasks.Spec{Kind: "watch", Run: func(ctx context.Context, _ io.Writer, _ tasks.Reporter) (int, error) {
			<-ctx.Done()
			return 0, nil
		}})
		assert.NoErr(t, err)
		assert.ErrMsgContains(t, send("t2"), "cannot take messages")
		assert.ErrMsgContains(t, send("t9"), "unknown task")
	})
	t.Run("send: needs an id and a message", func(t *testing.T) {
		tool := NewTaskTool(newAgentTaskManager(t, tasks.Limits{}), 0)
		_, err := call(tool, map[string]any{"action": "send", "message": "x"})
		assert.ErrMsgContains(t, err, "needs the task id")
		_, err = call(tool, map[string]any{"action": "send", "id": "t1", "message": "  "})
		assert.ErrMsgContains(t, err, "needs a message")
	})
	t.Run("approve and deny go to the host with the session", func(t *testing.T) {
		tool := NewTaskTool(newAgentTaskManager(t, tasks.Limits{}), 0)
		fa := &fakeApprovals{}
		tool.SetApprovals(fa)
		text, err := call(tool, map[string]any{"action": "approve", "id": "t1", "request": "r2"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "the person allowed it", text)
		text, err = call(tool, map[string]any{"action": "deny", "id": "t1", "request": "r3", "reason": " too risky "})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "denied", text)
		assert.Eq(t, []string{"approve s1 t1 r2", `deny s1 t1 r3 "too risky"`}, fa.calls)
		// The host's own error is the tool's error.
		fa.err = fmt.Errorf("worker has ended")
		_, err = call(tool, map[string]any{"action": "approve", "id": "t1", "request": "r2"})
		assert.ErrMsgContains(t, err, "worker has ended")
	})
	t.Run("approve and deny without a host report no such request", func(t *testing.T) {
		tool := NewTaskTool(newAgentTaskManager(t, tasks.Limits{}), 0)
		for _, action := range []string{"approve", "deny"} {
			_, err := call(tool, map[string]any{"action": action, "id": "t1", "request": "r1"})
			assert.ErrMsgContains(t, err, `no such request "r1"`)
		}
		_, err := call(tool, map[string]any{"action": "approve", "id": "t1"})
		assert.ErrMsgContains(t, err, "needs the request id")
	})
	t.Run("the old actions are unchanged", func(t *testing.T) {
		tool := NewTaskTool(newAgentTaskManager(t, tasks.Limits{}), 0)
		text, err := call(tool, map[string]any{"action": "list"})
		assert.NoErr(t, err)
		assert.StrContains(t, text, "no background tasks")
		_, err = call(tool, map[string]any{"action": "bogus"})
		assert.ErrMsgContains(t, err, "send, approve or deny")
	})
}

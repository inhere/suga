package personal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// lastUserTexts lists the content of the user messages of a request.
func lastUserTexts(req *agentcore.GenerateRequest) []string {
	var out []string
	for _, m := range req.Messages {
		if m.Role == "user" {
			out = append(out, m.Content)
		}
	}
	return out
}

func TestRunChildWorker(t *testing.T) {
	repo := openObserveRepo(t)
	ctx := context.Background()
	assert.Require(t, assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "parent", Status: store.SessionOpen})))
	newRunner := func(t *testing.T, reply func(n int, req *agentcore.GenerateRequest) (*agentcore.GenerateResult, error)) (*Runner, *scriptProv) {
		prov := &scriptProv{name: "sub", normal: reply}
		return compactRunner(t, repo, prov, bigToolRegistry(10, nil), nil), prov
	}
	req := ChildRequest{ParentSession: "parent", ParentTurn: "turn_p", ParentCall: "call_9", Type: "worker",
		Description: "edit things", Prompt: "do it", WriteRoots: []string{"/w"}, Heartbeat: 5 * time.Millisecond}
	metaOf := func(t *testing.T, id string) map[string]any {
		t.Helper()
		sess, err := repo.GetSession(ctx, id)
		assert.Require(t, assert.NoErr(t, err))
		return sess.Meta
	}

	t.Run("meta is written and ended on a final answer", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		runner, _ := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			return finalText("ok")
		})
		var inFlight bool
		r := req
		r.OnSession = func(id string) {
			inFlight = WorkerRunning(id)
			sess, err := repo.GetSession(ctx, id)
			assert.NoErr(t, err)
			assert.True(t, MetaWorkerRunning(sess, time.Now()))
			assert.NotEmpty(t, sess.Meta[metaWorkerLabel])
		}
		res, err := RunChild(ctx, runner, r)
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, inFlight)
		assert.False(t, WorkerRunning(res.SessionID))
		meta := metaOf(t, res.SessionID)
		assert.Eq(t, workerStateEnded, meta[metaWorkerState])
		assert.Eq(t, []any{"/w"}, meta[metaWriteRoots])
	})

	t.Run("ended is written on the error path", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		runner, _ := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			return nil, errors.New("boom")
		})
		res, err := RunChild(ctx, runner, req)
		assert.Err(t, err)
		assert.Eq(t, workerStateEnded, metaOf(t, res.SessionID)[metaWorkerState])
		assert.False(t, WorkerRunning(res.SessionID))
	})

	t.Run("ended is written on the cancel path", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		cctx, cancel := context.WithCancel(ctx)
		runner, _ := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			cancel()
			return callTool("c1")
		})
		res, err := RunChild(cctx, runner, req)
		assert.Err(t, err)
		assert.Eq(t, "cancelled", res.Stop)
		assert.Eq(t, workerStateEnded, metaOf(t, res.SessionID)[metaWorkerState])
		assert.False(t, WorkerRunning(res.SessionID))
	})

	t.Run("heartbeat keeps refreshing while the clock is paused", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		clock := NewPausableClock(nil)
		resume := clock.Pause()
		defer resume()
		runner, _ := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			if n == 1 {
				return callTool("c1")
			}
			return finalText("ok")
		})
		var first, second string
		r := req
		r.Clock, r.Timeout = clock, time.Minute
		runner.cfg.Tools = bigToolRegistry(10, func(int) {
			id := RunningWorkers("parent")[0]
			first, _ = metaOf(t, id)[metaWorkerSeenAt].(string)
			time.Sleep(80 * time.Millisecond) // the worker waits (an approval, say)
			second, _ = metaOf(t, id)[metaWorkerSeenAt].(string)
		})
		_, err := RunChild(ctx, runner, r)
		assert.Require(t, assert.NoErr(t, err))
		assert.NotEmpty(t, first)
		assert.NotEq(t, first, second)
	})

	t.Run("a steer sent from OnSession reaches the first request", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		runner, prov := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			return finalText("ok")
		})
		r := req
		r.OnSession = func(id string) {
			pre, err := runner.SteerChild(id, Steer{ID: "s1", Text: "early words", Source: "send:parent"})
			assert.NoErr(t, err)
			assert.True(t, pre)
		}
		res, err := RunChild(ctx, runner, r)
		assert.Require(t, assert.NoErr(t, err))
		assert.Empty(t, res.Returned)
		assert.Require(t, assert.True(t, len(prov.reqs) > 0))
		assert.True(t, strings.Contains(strings.Join(lastUserTexts(prov.reqs[0]), "\n"), "early words"))
	})

	t.Run("a Run that fails before opening its inbox still returns the steers", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		cctx, cancel := context.WithCancel(ctx)
		defer cancel()
		runner, prov := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			return finalText("never")
		})
		r := req
		r.OnSession = func(id string) {
			_, err := runner.SteerChild(id, Steer{ID: "s1", Text: "lost?"})
			assert.NoErr(t, err)
			cancel() // Run's first store write fails on the cancelled context
		}
		res, err := RunChild(cctx, runner, r)
		assert.Err(t, err)
		assert.Eq(t, 0, len(prov.reqs))
		assert.Require(t, assert.Eq(t, 1, len(res.Returned)))
		assert.Eq(t, "s1", res.Returned[0].ID)
	})

	t.Run("a steer taken by a later request is not returned", func(t *testing.T) {
		defer activateMeter("parent", &runUsageMeter{})()
		runner, _ := newRunner(t, func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			if n == 1 {
				return callTool("c1")
			}
			return finalText("ok")
		})
		var sid string
		runner.cfg.Tools = bigToolRegistry(10, func(int) {
			// Closing the inbox (the turn deciding its outcome) refuses later
			// steers; before that a steer waits for the next request.
			_, err := runner.SteerChild(sid, Steer{ID: "late", Text: "x"})
			assert.NoErr(t, err)
		})
		r := req
		r.OnSession = func(id string) { sid = id }
		res, err := RunChild(ctx, runner, r)
		assert.Require(t, assert.NoErr(t, err))
		// The steer was taken by the second request, so nothing comes back.
		assert.Empty(t, res.Returned)
	})
}

func TestAgentAttrs(t *testing.T) {
	repo := openObserveRepo(t)
	registry := tools.NewRegistry()
	registry.Register(fnTool{name: "agent", fn: func() (*agentcore.ToolResult, error) {
		return &agentcore.ToolResult{Content: "report", Metadata: map[string]any{"child_session_id": "sess_c",
			"files_changed": 2, "shell_runs": 3, "steers_delivered": 1, "steers_returned": 1, "denied": 4,
			"approvals": 5, "cwd": "/w", "secret_key": "dropped"}}, nil
	}})
	runner, err := New(Config{Repository: repo, Tools: registry, Provider: mock.NewProvider(
		mock.ToolCall("c1", "agent", map[string]any{"description": "d", "prompt": "p"}), mock.Final("done"))})
	assert.NoErr(t, err)
	res, err := runner.Run(context.Background(), RunRequest{Prompt: "go"})
	assert.Require(t, assert.NoErr(t, err))
	events := eventsOf(t, repo, res.SessionID, store.EventTool)
	assert.Require(t, assert.Len(t, events, 1))
	for _, k := range []string{"files_changed", "shell_runs", "steers_delivered", "steers_returned", "denied", "approvals", "cwd"} {
		assert.True(t, events[0].Attrs[k] != nil, "missing attr %s", k)
	}
	assert.Eq(t, "/w", events[0].Attrs["cwd"])
	assert.Nil(t, events[0].Attrs["secret_key"])
}

func TestChildProgressChange(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		assert.NoErr(t, os.WriteFile(p, []byte(body), 0o644))
		return p
	}
	var got []Event
	req := ChildRequest{ParentCall: "pc", Description: "w", Cwd: dir,
		Emit: func(_ context.Context, e Event) error { got = append(got, e); return nil }}
	emit := childProgress(req)
	ctx := context.Background()
	call := func(id, name string, args map[string]any) {
		assert.NoErr(t, emit(ctx, Event{Kind: "tool_call", ToolName: name, CallID: id, ToolArgs: args}))
	}
	result := func(id, name string, isErr bool) {
		assert.NoErr(t, emit(ctx, Event{Kind: "tool_result", ToolName: name, CallID: id, IsError: isErr}))
	}
	changes := func() []Event {
		var out []Event
		for _, e := range got {
			if e.Kind == "agent_change" {
				out = append(out, e)
			}
		}
		return out
	}
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}

	t.Run("file_write of a new file", func(t *testing.T) {
		got = nil
		call("w1", diffview.ToolWrite, map[string]any{"path": "new.txt", "content": "hello\n"})
		write("new.txt", "hello\n") // the tool ran
		result("w1", diffview.ToolWrite, false)
		ch := changes()
		assert.Require(t, assert.Eq(t, 1, len(ch)))
		assert.Eq(t, "pc", ch[0].CallID)
		assert.Nil(t, ch[0].Change.Old)
		assert.Eq(t, "hello\n", str(ch[0].Change.New))
	})
	t.Run("file_edit carries the content before and after", func(t *testing.T) {
		got = nil
		p := write("e.txt", "alpha\nbeta\n")
		call("e1", diffview.ToolEdit, map[string]any{"path": "e.txt", "old_string": "beta", "new_string": "gamma"})
		assert.NoErr(t, os.WriteFile(p, []byte("alpha\ngamma\n"), 0o644)) // the tool ran
		result("e1", diffview.ToolEdit, false)
		ch := changes()
		assert.Require(t, assert.Eq(t, 1, len(ch)))
		onDisk, _ := os.ReadFile(p)
		assert.Eq(t, "alpha\nbeta\n", str(ch[0].Change.Old))
		assert.Eq(t, string(onDisk), str(ch[0].Change.New))
	})
	t.Run("file_remove keeps the removed content", func(t *testing.T) {
		got = nil
		p := write("r.txt", "bye\n")
		call("r1", diffview.ToolRemove, map[string]any{"path": "r.txt"})
		assert.NoErr(t, os.Remove(p))
		result("r1", diffview.ToolRemove, false)
		ch := changes()
		assert.Require(t, assert.Eq(t, 1, len(ch)))
		assert.Eq(t, "bye\n", str(ch[0].Change.Old))
		assert.Nil(t, ch[0].Change.New)
	})
	t.Run("a failed write emits no change", func(t *testing.T) {
		got = nil
		write("f.txt", "x\n")
		call("f1", diffview.ToolEdit, map[string]any{"path": "f.txt", "old_string": "x", "new_string": "y"})
		result("f1", diffview.ToolEdit, true)
		assert.Empty(t, changes())
		// The pending change is gone: a later result for the same id emits nothing.
		result("f1", diffview.ToolEdit, false)
		assert.Empty(t, changes())
	})
	t.Run("tool_call still becomes agent_progress", func(t *testing.T) {
		got = nil
		call("p1", "big", map[string]any{})
		assert.Require(t, assert.Eq(t, 1, len(got)))
		assert.Eq(t, "agent_progress", got[0].Kind)
		assert.Eq(t, "pc", got[0].CallID)
	})
	t.Run("without Cwd nothing is computed", func(t *testing.T) {
		got = nil
		r := req
		r.Cwd = ""
		e2 := childProgress(r)
		write("n.txt", "a\n")
		assert.NoErr(t, e2(ctx, Event{Kind: "tool_call", ToolName: diffview.ToolRemove, CallID: "n1", ToolArgs: map[string]any{"path": "n.txt"}}))
		assert.NoErr(t, e2(ctx, Event{Kind: "tool_result", ToolName: diffview.ToolRemove, CallID: "n1"}))
		assert.Empty(t, changes())
	})
}

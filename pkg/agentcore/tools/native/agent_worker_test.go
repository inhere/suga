package native

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// funcAgents runs fn for every sub-agent request (a host's RunAgent).
type funcAgents struct {
	fn   func(ctx context.Context, req AgentRequest) (AgentReport, error)
	mu   sync.Mutex
	reqs []AgentRequest
}

func (f *funcAgents) Scope(context.Context) (string, string) { return "s1", "turn_1" }
func (f *funcAgents) RunAgent(ctx context.Context, req AgentRequest) (AgentReport, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	f.mu.Unlock()
	return f.fn(ctx, req)
}
func (f *funcAgents) requests() []AgentRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]AgentRequest(nil), f.reqs...)
}

// workerReport is what a host would hand back for a worker that wrote two
// files and ran one command.
func workerReport() AgentReport {
	return AgentReport{SessionID: "sess_w", Report: "done", Stop: "final", Steps: 3,
		Changes: "- a.go: 2 writes\n- b.go: 1 write\n- shell: go test ./...", Files: []string{"/w/a.go", "/w/b.go"},
		FilesChanged: 2, ShellRuns: 1, SteersDelivered: 1, SteersReturned: 0, Denied: 3, Approvals: 4}
}

func workerTool(agents SubAgents, m *tasks.Manager) *AgentTool {
	tool := NewAgentTool(agents)
	if m != nil {
		tool.SetTasks(m)
	}
	tool.SetWorker(true)
	return tool
}

func runWorker(tool *AgentTool, args map[string]any) (*api.ToolResult, error) {
	return tool.Execute(api.WithSessionID(context.Background(), "s1"), api.ToolCall{CallID: "c9", Name: "agent", Arguments: args})
}

// endedTask waits for task t1 of s1 to end and returns it with its output.
func endedTask(t *testing.T, m *tasks.Manager) (tasks.Info, string) {
	t.Helper()
	ctx := api.WithSessionID(context.Background(), "s1")
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		info, how, err := m.Wait(ctx, "s1", "t1", 200*time.Millisecond)
		assert.Require(t, assert.NoErr(t, err))
		if how == tasks.WaitEnded {
			data, _ := os.ReadFile(info.Path)
			return info, string(data)
		}
	}
	t.Fatal("task did not end")
	return tasks.Info{}, ""
}

func TestAgentWorkerSchema(t *testing.T) {
	props := func(tool *AgentTool) map[string]any { return tool.Schema().InputSchema["properties"].(map[string]any) }
	enum := func(tool *AgentTool) []any { return props(tool)["type"].(map[string]any)["enum"].([]any) }

	t.Run("off: no worker type, cwd is still offered, no worker paragraph", func(t *testing.T) {
		tool := NewAgentTool(&fakeAgents{})
		assert.NotContains(t, enum(tool), any("worker"))
		cwd, _ := props(tool)["cwd"].(map[string]any)
		assert.Require(t, assert.NotNil(t, cwd))
		assert.StrContains(t, cwd["description"].(string), "Workspace root")
		assert.StrNotContains(t, tool.Description(), "worker")
		tool.SetWorker(true)
		tool.SetWorker(false)
		assert.NotContains(t, enum(tool), any("worker"))
	})
	t.Run("on: enum, cwd and the D2 paragraph", func(t *testing.T) {
		tool := workerTool(&fakeAgents{}, nil)
		assert.Eq(t, []any{AgentExplore, AgentResearch, AgentWorker}, enum(tool))
		assert.NotNil(t, props(tool)["cwd"])
		desc := tool.Description()
		assert.Eq(t, desc, tool.Schema().Description)
		_, para, found := strings.Cut(desc, "\n\n")
		assert.Require(t, assert.True(t, found))
		for _, hint := range []string{"one change with a clear boundary", "must not edit the same files", "git worktree",
			"task send", "task approve", "task deny", "task wait",
			"name the acceptance command", "`- $ <cmd> (exit N)`", "read only the files the list names"} {
			assert.StrContains(t, para, hint)
		}
	})
	t.Run("with tasks the order is explore, research, fork, worker", func(t *testing.T) {
		tool := workerTool(&fakeAgents{}, newAgentTaskManager(t, tasks.Limits{}))
		assert.Eq(t, []any{AgentExplore, AgentResearch, AgentFork, AgentWorker}, enum(tool))
		assert.StrContains(t, props(tool)["type"].(map[string]any)["description"].(string), "fork: carries")
	})
	t.Run("the tool stays read-only for the policy", func(t *testing.T) {
		assert.True(t, tools.MetaOf(workerTool(&fakeAgents{}, nil)).ReadOnly)
	})
}

func TestAgentWorkerArgs(t *testing.T) {
	t.Run("worker off is refused before the session is touched", func(t *testing.T) {
		agents := &scopeCountAgents{}
		_, err := runWorker(NewAgentTool(agents), map[string]any{"prompt": "x", "type": "worker"})
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "type worker is not available")
		assert.Eq(t, 0, agents.scopes)
		assert.Len(t, agents.requests(), 0)
	})
	t.Run("cwd is accepted for every read-only type", func(t *testing.T) {
		cases := []struct {
			typ  any
			want string
		}{
			{nil, AgentExplore}, {"explore", AgentExplore}, {"research", AgentResearch},
		}
		for _, c := range cases {
			agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) {
				return AgentReport{Report: "found", Stop: "final"}, nil
			}}
			_, err := runWorker(NewAgentTool(agents), map[string]any{"prompt": "x", "type": c.typ, "cwd": " /w/tree "})
			assert.Require(t, assert.NoErr(t, err))
			assert.Require(t, assert.Len(t, agents.requests(), 1))
			assert.Eq(t, c.want, agents.requests()[0].Type)
			assert.Eq(t, "/w/tree", agents.requests()[0].Cwd)
		}
	})
	t.Run("a worker run carries its trimmed cwd", func(t *testing.T) {
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) { return workerReport(), nil }}
		_, err := runWorker(workerTool(agents, nil), map[string]any{"prompt": "x", "type": "worker", "cwd": " /w/tree "})
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, agents.requests(), 1))
		assert.Eq(t, AgentWorker, agents.requests()[0].Type)
		assert.Eq(t, "/w/tree", agents.requests()[0].Cwd)
		assert.False(t, agents.requests()[0].Background)
		assert.Nil(t, agents.requests()[0].Mailbox) // a foreground run has none
	})
	t.Run("an unknown type keeps the old message", func(t *testing.T) {
		_, err := runWorker(workerTool(&fakeAgents{}, nil), map[string]any{"prompt": "x", "type": "writer"})
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "type must be explore, research or fork")
	})
}

func TestAgentWorkerEndPaths(t *testing.T) {
	changeLines := []string{"a.go: 2 writes", "b.go: 1 write", "go test ./..."}
	assertChanges := func(t *testing.T, text string) {
		t.Helper()
		for _, line := range changeLines {
			assert.StrContains(t, text, line)
		}
		assert.StrContains(t, text, "files_changed=2")
		assert.StrContains(t, text, "shell_runs=1")
	}
	assertCounts := func(t *testing.T, info tasks.Info) {
		t.Helper()
		assert.Eq(t, 2, info.Counters["files_changed"])
		assert.Eq(t, 1, info.Counters["shell_runs"])
		assert.Eq(t, 1, info.Counters["steers_delivered"])
		assert.Eq(t, 0, info.Counters["steers_returned"])
		assert.Eq(t, 3, info.Counters["denied"])
		assert.Eq(t, 4, info.Counters["approvals"])
		assert.Eq(t, "worker", info.Labels["agent_type"])
		assert.Eq(t, "/w/tree", info.Labels["cwd"])
		var files []string
		assert.NoErr(t, json.Unmarshal([]byte(info.Labels["files"]), &files))
		assert.Eq(t, []string{"/w/a.go", "/w/b.go"}, files)
	}
	args := map[string]any{"prompt": "fix it", "type": "worker", "cwd": "/w/tree", "background": true, "description": "fix"}
	newTasks := func(t *testing.T, limits tasks.Limits, onNotice func(tasks.Info)) *tasks.Manager {
		dir := t.TempDir()
		m := tasks.NewManager(tasks.Config{Limits: limits, OnNotice: onNotice, Output: func(sid, id string) (string, string, error) {
			return filepath.Join(dir, id+".txt"), "out:" + sid + ":" + id, nil
		}})
		t.Cleanup(m.Close)
		return m
	}

	t.Run("foreground: the text and the metadata", func(t *testing.T) {
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) { return workerReport(), nil }}
		res, err := runWorker(workerTool(agents, nil), map[string]any{"prompt": "x", "type": "worker", "cwd": "/w/tree"})
		assert.Require(t, assert.NoErr(t, err))
		assertChanges(t, res.Content)
		assert.StrContains(t, res.Content, "done")
		assert.Eq(t, "/w/tree", res.Metadata["cwd"])
		assert.Eq(t, 2, res.Metadata["files_changed"])
		assert.Eq(t, 1, res.Metadata["shell_runs"])
		assert.Eq(t, 1, res.Metadata["steers_delivered"])
		assert.Eq(t, 3, res.Metadata["denied"])
		assert.Eq(t, 4, res.Metadata["approvals"])
	})
	t.Run("foreground failure still lists the changes", func(t *testing.T) {
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) {
			return workerReport(), fmt.Errorf("model down")
		}}
		res, err := runWorker(workerTool(agents, nil), map[string]any{"prompt": "x", "type": "worker"})
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, res.IsError)
		assert.StrContains(t, res.Content, "model down")
		assertChanges(t, res.Content)
	})
	t.Run("a read-only run gets no worker section or metadata", func(t *testing.T) {
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) {
			return AgentReport{Report: "found", Stop: "final"}, nil
		}}
		res, err := runWorker(workerTool(agents, nil), map[string]any{"prompt": "x"})
		assert.Require(t, assert.NoErr(t, err))
		assert.StrNotContains(t, res.Content, "[worker changes")
		_, has := res.Metadata["cwd"]
		assert.False(t, has)
	})
	t.Run("background finished: output, notice, counters, labels", func(t *testing.T) {
		m := newTasks(t, tasks.Limits{}, nil)
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) { return workerReport(), nil }}
		_, err := runWorker(workerTool(agents, m), args)
		assert.Require(t, assert.NoErr(t, err))
		info, out := endedTask(t, m)
		assert.Eq(t, tasks.Exited, info.Status)
		assertChanges(t, out)
		assertCounts(t, info)
		assert.StrContains(t, info.Notice, "finished")
		assertChanges(t, info.Notice)
		req := agents.requests()[0]
		assert.True(t, req.Mailbox != nil && req.Background)
	})
	t.Run("background failed: output and notice carry the list", func(t *testing.T) {
		var mu sync.Mutex
		var woke []string
		m := newTasks(t, tasks.Limits{}, func(i tasks.Info) { mu.Lock(); woke = append(woke, i.Notice); mu.Unlock() })
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) {
			return workerReport(), fmt.Errorf("provider exploded")
		}}
		_, err := runWorker(workerTool(agents, m), args)
		assert.Require(t, assert.NoErr(t, err))
		info, out := endedTask(t, m)
		assert.StrContains(t, out, "provider exploded")
		assertChanges(t, out)
		assertCounts(t, info)
		mu.Lock()
		defer mu.Unlock()
		assert.Require(t, assert.Len(t, woke, 1))
		assert.StrContains(t, woke[0], "failed")
		assertChanges(t, woke[0])
	})
	t.Run("background timeout goes the failure way", func(t *testing.T) {
		m := newTasks(t, tasks.Limits{MaxDuration: 100 * time.Millisecond}, nil)
		agents := &funcAgents{fn: func(ctx context.Context, _ AgentRequest) (AgentReport, error) {
			<-ctx.Done()
			rep := workerReport()
			rep.Stop = "timeout"
			return rep, ctx.Err()
		}}
		_, err := runWorker(workerTool(agents, m), args)
		assert.Require(t, assert.NoErr(t, err))
		info, out := endedTask(t, m)
		assert.Eq(t, tasks.TimedOut, info.Status)
		assertChanges(t, out)
		assertCounts(t, info)
		assertChanges(t, info.Notice)
	})
	t.Run("kill: the output has the list, a quiet notice, no wake-up", func(t *testing.T) {
		var mu sync.Mutex
		woke := 0
		m := newTasks(t, tasks.Limits{}, func(tasks.Info) { mu.Lock(); woke++; mu.Unlock() })
		started := make(chan struct{})
		agents := &funcAgents{fn: func(ctx context.Context, _ AgentRequest) (AgentReport, error) {
			close(started)
			<-ctx.Done()
			rep := workerReport()
			rep.Stop = "cancelled"
			return rep, ctx.Err()
		}}
		_, err := runWorker(workerTool(agents, m), args)
		assert.Require(t, assert.NoErr(t, err))
		<-started
		info, err := m.Kill("s1", "t1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, tasks.Killed, info.Status)
		data, _ := os.ReadFile(info.Path)
		assertChanges(t, string(data))
		assertCounts(t, info)
		notices := m.TakeNotices("s1")
		assert.Require(t, assert.Len(t, notices, 1))
		assert.StrContains(t, notices[0].Notice, "killed")
		assertChanges(t, notices[0].Notice)
		mu.Lock()
		assert.Eq(t, 0, woke) // QuietNotify never wakes the host
		mu.Unlock()
	})
	t.Run("the files label holds at most 50 paths", func(t *testing.T) {
		m := newTasks(t, tasks.Limits{}, nil)
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) {
			rep := workerReport()
			rep.Files = nil
			for i := 0; i < 80; i++ {
				rep.Files = append(rep.Files, fmt.Sprintf("/w/f%d.go", i))
			}
			return rep, nil
		}}
		_, err := runWorker(workerTool(agents, m), args)
		assert.Require(t, assert.NoErr(t, err))
		info, _ := endedTask(t, m)
		var files []string
		assert.NoErr(t, json.Unmarshal([]byte(info.Labels["files"]), &files))
		assert.Eq(t, 50, len(files))
		assert.Eq(t, "/w/f0.go", files[0])
	})
	t.Run("the unbound buffer comes back in Returned", func(t *testing.T) {
		m := newTasks(t, tasks.Limits{}, nil)
		agents := &funcAgents{fn: func(_ context.Context, req AgentRequest) (AgentReport, error) {
			// Messages sent while the child never got a session: nobody Binds.
			_, err := req.Mailbox.Deliver("also handle windows paths")
			assert.NoErr(t, err)
			return AgentReport{SessionID: "sess_w", Report: "done", Stop: "final"}, nil
		}}
		_, err := runWorker(workerTool(agents, m), args)
		assert.Require(t, assert.NoErr(t, err))
		info, out := endedTask(t, m)
		assert.StrContains(t, out, "[messages that did not reach the sub-agent]")
		assert.StrContains(t, out, "- also handle windows paths")
		assert.StrContains(t, info.Notice, "also handle windows paths")
		assert.Eq(t, 1, info.Counters["steers_returned"])
	})
	t.Run("a bound mailbox leaves nothing to return", func(t *testing.T) {
		m := newTasks(t, tasks.Limits{}, nil)
		var got []string
		agents := &funcAgents{fn: func(_ context.Context, req AgentRequest) (AgentReport, error) {
			req.Mailbox.Deliver("early")
			req.Mailbox.Bind(func(text string) (tasks.DeliverState, error) {
				got = append(got, text)
				return tasks.DeliverQueued, nil
			})
			return AgentReport{Report: "done", Stop: "final"}, nil
		}}
		_, err := runWorker(workerTool(agents, m), map[string]any{"prompt": "x", "background": true})
		assert.Require(t, assert.NoErr(t, err))
		_, out := endedTask(t, m)
		assert.Eq(t, []string{"early"}, got)
		assert.StrNotContains(t, out, "did not reach")
	})
	t.Run("a read-only background end event stays as it was", func(t *testing.T) {
		m := newTasks(t, tasks.Limits{}, nil)
		agents := &funcAgents{fn: func(context.Context, AgentRequest) (AgentReport, error) {
			return AgentReport{SessionID: "sess_c", Report: "found", Stop: "final", Steps: 2}, nil
		}}
		_, err := runWorker(workerTool(agents, m), map[string]any{"prompt": "x", "background": true})
		assert.Require(t, assert.NoErr(t, err))
		info, out := endedTask(t, m)
		assert.StrNotContains(t, out, "worker")
		_, has := info.Counters["files_changed"]
		assert.False(t, has)
		_, has = info.Labels["files"]
		assert.False(t, has)
	})
}

package wiring

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// TestResolveSubAgentCwd: the cwd must be an existing directory inside the
// workspace or an added directory the type may use, with symlinks resolved.
func TestResolveSubAgentCwd(t *testing.T) {
	ws := t.TempDir()
	ws, _ = filepath.EvalSymlinks(ws)
	sub := filepath.Join(ws, "sub")
	assert.NoErr(t, os.MkdirAll(sub, 0o755))
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	rw, _ := filepath.EvalSymlinks(t.TempDir())
	ro, _ := filepath.EvalSymlinks(t.TempDir())
	dirs := native.NewAddDirs()
	dirs.Set([]native.AddDir{{Path: rw, Writable: true}, {Path: ro}})

	t.Run("empty is the workspace, relative is under it", func(t *testing.T) {
		got, err := resolveSubAgentCwd(ws, dirs, "", false)
		assert.NoErr(t, err)
		assert.Eq(t, ws, got)
		got, err = resolveSubAgentCwd(ws, dirs, "sub", false)
		assert.NoErr(t, err)
		assert.Eq(t, sub, got)
	})
	t.Run("a read-write added directory is fine for both kinds", func(t *testing.T) {
		got, err := resolveSubAgentCwd(ws, dirs, rw, true)
		assert.NoErr(t, err)
		assert.Eq(t, rw, got)
		got, err = resolveSubAgentCwd(ws, dirs, rw, false)
		assert.NoErr(t, err)
		assert.Eq(t, rw, got)
	})
	t.Run("a read-only added directory is for read-only types only", func(t *testing.T) {
		got, err := resolveSubAgentCwd(ws, dirs, ro, false)
		assert.NoErr(t, err)
		assert.Eq(t, ro, got)
		_, err = resolveSubAgentCwd(ws, dirs, ro, true)
		assert.Err(t, err)
	})
	t.Run("outside and dotdot are refused for every type", func(t *testing.T) {
		for _, writable := range []bool{false, true} {
			_, err := resolveSubAgentCwd(ws, dirs, outside, writable)
			assert.Err(t, err)
			_, err = resolveSubAgentCwd(ws, dirs, filepath.Join(sub, "..", ".."), writable)
			assert.Err(t, err)
		}
	})
	t.Run("a missing directory and a file are refused", func(t *testing.T) {
		_, err := resolveSubAgentCwd(ws, dirs, "nope", false)
		assert.Err(t, err)
		file := filepath.Join(ws, "f.txt")
		assert.NoErr(t, os.WriteFile(file, []byte("x"), 0o644))
		_, err = resolveSubAgentCwd(ws, dirs, file, false)
		assert.Err(t, err)
	})
	t.Run("a symlink pointing out is resolved and refused", func(t *testing.T) {
		link := filepath.Join(ws, "link")
		if err := os.Symlink(outside, link); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
		_, err := resolveSubAgentCwd(ws, dirs, link, false)
		assert.Err(t, err)
	})
	t.Run("case-insensitive comparison on Windows", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			// filepath.Rel is itself case-insensitive on Windows, so the unfolded
			// comparison cannot show a difference there; only the folded one is checked.
			assert.True(t, insideDir(`C:\Work\Proj`, `c:\work\proj\sub`, true))
			assert.True(t, insideDir("/Work/Proj", "/work/proj/sub", true))
		} else {
			assert.True(t, insideDir("/Work/Proj", "/work/proj/sub", true))
			assert.False(t, insideDir("/Work/Proj", "/work/proj/sub", false))
		}
		assert.False(t, insideDir("/work/proj", "/work/proj2", true))
	})
}

func TestWorkerWireSwitch(t *testing.T) {
	newSA := func() *subAgents { return &subAgents{fork: &forkHost{}} }
	agentOf := func(sa *subAgents) *native.AgentTool { return native.NewAgentTool(sa) }
	hasWorker := func(a *native.AgentTool) bool {
		return strings.Contains(a.Description(), "Type worker")
	}
	settings := appconfig.AgentSettings{Enabled: true, Worker: true}
	run := func(opts Options, allow bool, st appconfig.AgentSettings) (*subAgents, *native.AgentTool) {
		sa := newSA()
		a := agentOf(sa)
		wireWorker(opts, sa, a, nil, nil, tools.NewExternalOrigin(), nil, allow, st)
		return sa, a
	}
	t.Run("the entry switch decides", func(t *testing.T) {
		sa, a := run(Options{Worker: WorkerOptions{Enabled: true}}, true, settings)
		assert.True(t, hasWorker(a))
		assert.NotNil(t, sa.worker)
		sa, a = run(Options{}, true, settings)
		assert.False(t, hasWorker(a))
		assert.Nil(t, sa.worker)
	})
	t.Run("write switch, read-only and agents.worker all must allow", func(t *testing.T) {
		_, a := run(Options{Worker: WorkerOptions{Enabled: true}}, false, settings)
		assert.False(t, hasWorker(a))
		_, a = run(Options{ReadOnly: true, Worker: WorkerOptions{Enabled: true}}, true, settings)
		assert.False(t, hasWorker(a))
		_, a = run(Options{Worker: WorkerOptions{Enabled: true}}, true, appconfig.AgentSettings{Enabled: true})
		assert.False(t, hasWorker(a))
	})
	t.Run("a nil agent tool or sub-agents is skipped, a nil task tool is fine", func(t *testing.T) {
		wireWorker(Options{Worker: WorkerOptions{Enabled: true}}, nil, nil, nil, nil, nil, nil, true, settings)
		sa := newSA()
		wireWorker(Options{Worker: WorkerOptions{Enabled: true}}, sa, nil, nil, nil, nil, nil, true, settings)
		assert.Nil(t, sa.worker)
		sa, a := run(Options{Worker: WorkerOptions{Enabled: true}}, true, settings)
		assert.NotNil(t, sa.worker)
		assert.True(t, hasWorker(a))
	})
}

func TestWorkerRunToolSet(t *testing.T) {
	workspace := manifestConfig(t)
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	t.Setenv("TEST_WORKER_DEADLINE", "2099-01-01T00:00:00Z")
	srv, bodies := scriptedChildServer(t, []string{
		childToolCall("c1", "file_write", map[string]any{"path": "a.txt", "content": "x"}),
		childToolCall("c2", "web_fetch", map[string]any{"url": "https://example.invalid"}),
	})
	setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
	s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 6},
		deadlineEnv: "TEST_WORKER_DEADLINE", worker: &workerHost{origin: tools.NewExternalOrigin()}}
	rep, err := s.RunAgent(context.Background(), native.AgentRequest{Type: native.AgentWorker, Description: "d", Prompt: "do it"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "final", rep.Stop)
	first := (*bodies)[0]
	t.Run("tools: files and shell, no web, agent or task", func(t *testing.T) {
		for _, name := range []string{"file_read", "file_write", "file_edit", "file_remove", "shell_exec"} {
			assert.StrContains(t, first, `"name":"`+name+`"`)
		}
		for _, name := range []string{"web_fetch", "web_search", "agent", "task"} {
			assert.NotContains(t, first, `"name":"`+name+`"`)
		}
	})
	t.Run("prompt marker and no job deadline hint", func(t *testing.T) {
		assert.StrContains(t, first, "suga worker sub-agent")
		assert.NotContains(t, first, "[时间]")
		assert.NotContains(t, first, "[Time]")
	})
	t.Run("a name outside the whitelist is a plain error result", func(t *testing.T) {
		last := (*bodies)[len(*bodies)-1]
		assert.StrContains(t, last, "web_fetch")
	})
}

// stubRegistry is a ToolRegistry whose results the test scripts per call id.
type stubRegistry struct {
	results map[string]*agentcore.ToolResult
	errs    map[string]error
}

func (s *stubRegistry) ListTools(context.Context) ([]agentcore.ToolSchema, error) { return nil, nil }
func (s *stubRegistry) Get(string) (agentcore.Tool, error)                        { return nil, errors.New("none") }
func (s *stubRegistry) ExecuteTool(_ context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	return s.results[call.CallID], s.errs[call.CallID]
}

// TestWorkerChangesCounts: only calls that ran and succeeded are counted.
func TestWorkerChangesCounts(t *testing.T) {
	cwd := t.TempDir()
	ch := newWorkerChanges(cwd)
	reg := &changesRegistry{ch: ch, inner: &stubRegistry{
		results: map[string]*agentcore.ToolResult{
			"ok1": {CallID: "ok1"}, "ok2": {CallID: "ok2"}, "bad": {CallID: "bad", IsError: true}, "sh": {CallID: "sh"},
		},
		errs: map[string]error{"deny": tools.Denied("no")},
	}}
	ctx := context.Background()
	write := func(id, path string) {
		_, _ = reg.ExecuteTool(ctx, agentcore.ToolCall{CallID: id, Name: "file_write", Arguments: map[string]any{"path": path}})
	}
	write("ok1", "a.txt")
	write("ok2", filepath.Join(cwd, "a.txt"))
	write("bad", "b.txt")  // the tool failed
	write("deny", "c.txt") // refused by the approver
	_, _ = reg.ExecuteTool(ctx, agentcore.ToolCall{CallID: "sh", Name: "shell_exec", Arguments: map[string]any{"command": "echo token=sk-abcdefghijklmnopqrstuvwxyz123456"}})
	ch.addApproval()
	ch.addDenied()
	ch.addReturned(2)
	ch.addDelivered()
	var rep native.AgentReport
	ch.Fill(&rep)
	assert.Eq(t, []string{"a.txt"}, rep.Files)
	assert.Eq(t, 1, rep.FilesChanged)
	assert.Eq(t, 1, rep.ShellRuns)
	assert.Eq(t, 1, rep.Approvals)
	assert.Eq(t, 1, rep.Denied)
	assert.Eq(t, 2, rep.SteersReturned)
	assert.Eq(t, 1, rep.SteersDelivered)
	assert.StrContains(t, rep.Changes, "a.txt (2 write(s))")
	assert.NotContains(t, rep.Changes, "b.txt")
	assert.NotContains(t, rep.Changes, "abcdefghijklmnopqrstuvwxyz123456")
}

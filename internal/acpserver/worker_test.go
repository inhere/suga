package acpserver

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// workerProbe is the test's stand-in for the worker side: it holds the worker
// questions the test wants asked, records what the ACP asker answered, and
// records whether a policy of an already closed runtime was evaluated.
type workerProbe struct {
	mu      sync.Mutex
	pending []tools.WorkerQuestion
	asked   []tools.WorkerQuestion
	replies []tools.WorkerReply
	// stale is set when the policy of a closed runtime is called: DecideWorker
	// must judge by the runtime that is open now, never by a closed one.
	stale atomic.Bool
	// gate is the gate of the prompt that opened last, so a test can add a
	// session rule while a worker question is in flight.
	gate TurnGate
}

func (p *workerProbe) setGate(gate TurnGate) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gate = gate
}

// denyRule adds an always deny rule through the current prompt's gate.
func (p *workerProbe) denyRule(tool string) {
	p.mu.Lock()
	gate := p.gate
	p.mu.Unlock()
	hook, ok := gate.(*permissionHook)
	if !ok {
		return
	}
	hook.session.add(tool, "deny")
}

func (p *workerProbe) push(q tools.WorkerQuestion) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pending = append(p.pending, q)
}

// next takes the oldest queued question, so "prompt 1 dispatched a worker" and
// "prompt 2 approves it" are two calls of the same queue.
func (p *workerProbe) next() (tools.WorkerQuestion, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pending) == 0 {
		return tools.WorkerQuestion{}, false
	}
	q := p.pending[0]
	p.pending = p.pending[1:]
	return q, true
}

func (p *workerProbe) record(q tools.WorkerQuestion, reply tools.WorkerReply) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, q)
	p.replies = append(p.replies, reply)
}

func (p *workerProbe) result() ([]tools.WorkerQuestion, []tools.WorkerReply) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]tools.WorkerQuestion(nil), p.asked...), append([]tools.WorkerReply(nil), p.replies...)
}

// probeTool is the main agent's task tool of the test: its execution carries
// the worker's question into the ACP asker, the way task approve forwards one in
// the real wiring. It is an agent-state tool, so the main chain lets the call
// through (also in read_only) and only the worker question is judged.
type probeTool struct {
	probe *workerProbe
	gate  TurnGate
}

func (*probeTool) Name() string        { return "task" }
func (*probeTool) Description() string { return "approve one worker request" }
func (*probeTool) Kind() tools.Kind    { return tools.KindNative }
func (*probeTool) ToolMeta() tools.Meta {
	return tools.Meta{Category: tools.CategoryOther, AgentState: true}
}
func (t *probeTool) Schema() agentcore.ToolSchema {
	return agentcore.ToolSchema{Name: t.Name(), InputSchema: map[string]any{"type": "object"}}
}

func (t *probeTool) Execute(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	q, ok := t.probe.next()
	if !ok {
		// prompt 1: the worker is dispatched, nothing asks yet.
		return &agentcore.ToolResult{Content: "worker started"}, nil
	}
	session, ok := t.gate.(SessionGate)
	if !ok {
		return nil, tools.Denied("the gate is not a SessionGate")
	}
	reply, err := session.AskWorker(ctx, q)
	t.probe.record(q, reply)
	if err != nil {
		return nil, err
	}
	if reply == tools.WorkerReplyDeny {
		return nil, tools.Denied("worker call " + q.Call.Name + " refused")
	}
	// The allowed worker call runs: it writes into its own cwd.
	if err := os.WriteFile(filepath.Join(q.Cwd, "written.txt"), []byte("ok"), 0o600); err != nil {
		return nil, err
	}
	return &agentcore.ToolResult{Content: "worker call allowed"}, nil
}

// workerRuntime is the test factory: it opens the personal runner like the app
// and hands out the runtime's policy; the probe tool it registers keeps the
// prompt's gate, so a test reaches AskWorker through a real prompt.
type workerRuntime struct {
	probe     *workerProbe
	dbPath    string
	openCount atomic.Int32
	// policies is handed out per opened runtime, in order; the last one is
	// reused. A nil entry gives a runtime without a policy.
	policies []PolicyDecision
}

func (w *workerRuntime) open(t *testing.T, provider agentcore.Provider) OpenRuntime {
	t.Helper()
	return func(_ context.Context, _ string, _ bool, _ []mcp.ServerSettings, gate TurnGate, _ *agentdef.Effective) (Runtime, error) {
		repo, err := store.Open(w.dbPath)
		if err != nil {
			return Runtime{}, err
		}
		registry := tools.NewRegistry()
		if gate != nil {
			w.probe.setGate(gate)
		}
		registry.Register(&probeTool{probe: w.probe, gate: gate})
		registry.Register(native.NewUpdatePlanTool(personal.NewPlanRecorder()))
		var hooks []agentcore.Hook
		var approver tools.Approver
		if gate != nil {
			hooks, approver = []agentcore.Hook{gate}, gate
		}
		cfg := personal.Config{Repository: repo, Provider: provider, Tools: tools.NewApproval(registry, approver), Hooks: hooks,
			Plans: personal.NewPlanRecorder(), SessionsDir: filepath.Join(filepath.Dir(w.dbPath), "sessions")}
		runner, err := personal.New(cfg)
		if err != nil {
			_ = repo.Close()
			return Runtime{}, err
		}
		lookup := func(name string) agentcore.Tool {
			found, err := registry.Get(name)
			if err != nil {
				return nil
			}
			return found
		}
		index := int(w.openCount.Add(1)) - 1
		var policy PolicyDecision
		if len(w.policies) > 0 {
			if index < len(w.policies) {
				policy = w.policies[index]
			} else {
				policy = w.policies[len(w.policies)-1]
			}
		}
		return Runtime{Runner: runner, Close: repo.Close, LookupTool: lookup, Policy: policy}, nil
	}
}

// testWorkerQuestion is a worker's write call: the worker's cwd is its own
// workspace, so its locations must be under workerCwd.
func testWorkerQuestion(workerCwd, parentSession string, src tools.WorkerSource) tools.WorkerQuestion {
	src.ParentSession = parentSession
	return tools.WorkerQuestion{
		Call:   agentcore.ToolCall{CallID: "call-1", Name: "file_write", Arguments: map[string]any{"path": "out.txt", "content": "hello"}},
		Tool:   &countingTool{},
		Cwd:    workerCwd,
		Layer:  "policy",
		Source: src,
	}
}

// promptOf runs one prompt of the session and fails the test on a protocol error.
func promptOf(t *testing.T, conn *acp.ClientSideConnection, ctx context.Context, id acp.SessionId) acp.PromptResponse {
	t.Helper()
	response, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: id, Prompt: []acp.ContentBlock{acp.TextBlock("go")}})
	assert.Require(t, assert.NoErr(t, err))
	return response
}

// allowTaskPolicy is the kind of decision the app's policy makes for the agent
// state task tool: allow it, ask for everything else.
func allowTaskPolicy(call agentcore.ToolCall, _ agentcore.Tool) (action, rule, scope string, clamped, pathProtected bool) {
	if call.Name == "task" {
		return "allow", "", "task", false, false
	}
	return "ask", "", call.Name, false, false
}

func TestWorkerAsk(t *testing.T) {
	t.Run("background: dispatched in one prompt, approved in the next", func(t *testing.T) {
		probe := &workerProbe{}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		provider := mock.NewProvider(
			mock.ToolCall("call-1", "task", map[string]any{"action": "spawn"}), mock.Final("dispatched"),
			mock.ToolCall("call-2", "task", map[string]any{"action": "approve"}), mock.Final("approved"),
		)
		client := &testACPClient{selected: "allow"}
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		sessionID := created.SessionId
		// Prompt 1 dispatches the worker and asks nothing.
		promptOf(t, conn, ctx, sessionID)
		client.mu.Lock()
		assert.Eq(t, 0, len(client.requests))
		client.mu.Unlock()
		// The worker's question waits from here until the next prompt approves it.
		probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{TaskID: "t1", RequestID: "r1", Description: "fix the bug", ChildSession: "002-3k"}))
		// Prompt 2 forwards the worker's question through task approve.
		response := promptOf(t, conn, ctx, sessionID)
		assert.Eq(t, acp.StopReasonEndTurn, response.StopReason)
		client.mu.Lock()
		requests := append([]acp.RequestPermissionRequest(nil), client.requests...)
		client.mu.Unlock()
		assert.Require(t, assert.Eq(t, 1, len(requests)))
		update := requests[0].ToolCall
		// The title stays the plain tool name: a client rule keyed by tool name matches.
		assert.Eq(t, "file_write", mustValue(update.Title))
		// The source rides in _meta, so the title can stay the tool name.
		var src workerSource
		assert.Require(t, assert.NoErr(t, mustValue(update.Meta).Get(workerMetaKey, &src)))
		assert.Eq(t, "t1", src.TaskID)
		assert.Eq(t, "r1", src.RequestID)
		assert.Eq(t, "002-3k", src.ChildSession)
		// The locations and the diff are the worker's, not the session's.
		locations := mustValue(update.Locations)
		assert.Require(t, assert.Eq(t, 1, len(locations)))
		assert.Eq(t, filepath.Join(workerCwd, "out.txt"), locations[0].Path)
		assert.StrContains(t, contentText(mustValue(update.Content)), "后台 worker 任务 t1")
		assert.Eq(t, acp.ToolCallId("worker-t1-r1"), update.ToolCallId)
		// Allowed: the worker's write happened in its own workspace.
		_, err = os.Stat(filepath.Join(workerCwd, "written.txt"))
		assert.NoErr(t, err)
		asked, replies := probe.result()
		assert.Require(t, assert.Eq(t, 1, len(asked)))
		assert.Eq(t, tools.WorkerReplyAllow, replies[0])
	})

	t.Run("foreground: the question rides on the prompt that runs the worker", func(t *testing.T) {
		probe := &workerProbe{}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{Description: "run the tests", ChildSession: "002-3k"}))
		provider := mock.NewProvider(mock.ToolCall("call-1", "task", nil), mock.Final("done"))
		client := &testACPClient{selected: "allow"}
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		promptOf(t, conn, ctx, created.SessionId)
		client.mu.Lock()
		defer client.mu.Unlock()
		assert.Require(t, assert.Eq(t, 1, len(client.requests)))
		assert.Eq(t, acp.ToolCallId("worker-002-3k-call-1"), client.requests[0].ToolCall.ToolCallId)
		assert.Eq(t, "file_write", mustValue(client.requests[0].ToolCall.Title))
	})

	t.Run("read_only is read on every judgement", func(t *testing.T) {
		probe := &workerProbe{}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{TaskID: "t1", RequestID: "r1"}))
		provider := mock.NewProvider(mock.ToolCall("call-1", "task", nil), mock.Final("done"))
		client := &testACPClient{selected: "allow"}
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		// The runtime of this prompt was opened with AllowWrite (default mode); the
		// switch to read_only happens before the prompt, and the worker call is
		// judged by the mode of the moment.
		_, err = conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: created.SessionId, ModeId: "read_only"})
		assert.Require(t, assert.NoErr(t, err))
		promptOf(t, conn, ctx, created.SessionId)
		client.mu.Lock()
		assert.Eq(t, 0, len(client.requests)) // never asked
		client.mu.Unlock()
		asked, replies := probe.result()
		assert.Require(t, assert.Eq(t, 1, len(asked)))
		assert.Eq(t, tools.WorkerReplyDeny, replies[0])
		_, err = os.Stat(filepath.Join(workerCwd, "written.txt"))
		assert.True(t, os.IsNotExist(err))
	})

	t.Run("a deny rule added while the person thinks wins", func(t *testing.T) {
		probe := &workerProbe{}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{TaskID: "t1", RequestID: "r1"}))
		provider := mock.NewProvider(mock.ToolCall("call-1", "task", nil), mock.Final("done"))
		client := newDenyDuringACPClient(t, probe)
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		// The rule appears after the request was sent, before the answer.
		promptOf(t, conn, ctx, created.SessionId)
		client.mu.Lock()
		assert.Eq(t, 1, len(client.requests))
		client.mu.Unlock()
		_, replies := probe.result()
		assert.Require(t, assert.Eq(t, 1, len(replies)))
		assert.Eq(t, tools.WorkerReplyDeny, replies[0])
	})

	t.Run("a closed runtime's policy is never consulted", func(t *testing.T) {
		probe := &workerProbe{}
		// The first runtime's policy records its own stale use; the second allows.
		stalePolicy := func(call agentcore.ToolCall, tool agentcore.Tool) (action, rule, scope string, clamped, pathProtected bool) {
			probe.stale.Store(true)
			return "deny", "closed-runtime", call.Name, false, false
		}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{stalePolicy, allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		provider := mock.NewProvider(
			mock.Final("first prompt, no worker"),
			mock.ToolCall("call-1", "task", nil), mock.Final("second"),
		)
		client := &testACPClient{selected: "allow"}
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		// Prompt 1 opens runtime 1 (its policy denies) and closes it.
		promptOf(t, conn, ctx, created.SessionId)
		// Prompt 2 asks a worker question: only runtime 2's policy may judge it.
		probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{TaskID: "t1", RequestID: "r1"}))
		promptOf(t, conn, ctx, created.SessionId)
		assert.False(t, probe.stale.Load())
		_, replies := probe.result()
		assert.Require(t, assert.Eq(t, 1, len(replies)))
		assert.Eq(t, tools.WorkerReplyAllow, replies[0])
	})

	t.Run("a non-policy layer is refused without a question", func(t *testing.T) {
		probe := &workerProbe{}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		// Hard dangerous deletes and external-origin hits are refused in the worker
		// approval layer (V11); should such a layer arrive here, ACP asks nothing.
		for _, layer := range []string{"danger", "origin", "outside"} {
			probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{TaskID: "t1", RequestID: "r1-" + layer}))
			probe.mu.Lock()
			probe.pending[len(probe.pending)-1].Layer = layer
			probe.mu.Unlock()
		}
		provider := mock.NewProvider(
			mock.ToolCall("call-1", "task", nil), mock.ToolCall("call-2", "task", nil), mock.ToolCall("call-3", "task", nil), mock.Final("done"),
		)
		client := &testACPClient{selected: "allow"}
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		promptOf(t, conn, ctx, created.SessionId)
		client.mu.Lock()
		assert.Eq(t, 0, len(client.requests))
		client.mu.Unlock()
		_, replies := probe.result()
		assert.Require(t, assert.Eq(t, 3, len(replies)))
		for _, reply := range replies {
			assert.Eq(t, tools.WorkerReplyDeny, reply)
		}
	})

	t.Run("a request in flight when the turn is cancelled closes as failed", func(t *testing.T) {
		probe := &workerProbe{}
		rt := &workerRuntime{probe: probe, dbPath: filepath.Join(t.TempDir(), "db", "sessions.db"), policies: []PolicyDecision{allowTaskPolicy}}
		parentCwd, workerCwd := t.TempDir(), t.TempDir()
		probe.push(testWorkerQuestion(workerCwd, "", tools.WorkerSource{TaskID: "t1", RequestID: "r1"}))
		provider := mock.NewProvider(mock.ToolCall("call-1", "task", nil), mock.Final("done"))
		client := newBlockingACPClient()
		conn := connectPersonalACP(t, rt.open(t, provider), client)
		ctx := testCtx(t)
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: parentCwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		done := make(chan acp.PromptResponse, 1)
		go func() {
			response, _ := conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("go")}})
			done <- response
		}()
		// The question is in flight: cancel the turn (the client kills the worker),
		// then let the blocked request return.
		waitFor(t, &client.testACPClient, 1)
		assert.NoErr(t, conn.Cancel(ctx, acp.CancelNotification{SessionId: created.SessionId}))
		close(client.release)
		response := <-done
		assert.Eq(t, acp.StopReasonCancelled, response.StopReason)
		assert.True(t, hasStatus(&client.testACPClient, acp.ToolCallId("worker-t1-r1"), acp.ToolCallStatusFailed))
	})
}

// denyDuringACPClient adds a session deny rule right before it answers, so a
// test can prove that a rule appearing while the person thinks still wins.
type denyDuringACPClient struct {
	testACPClient
	probe *workerProbe
}

func newDenyDuringACPClient(t *testing.T, probe *workerProbe) *denyDuringACPClient {
	t.Helper()
	return &denyDuringACPClient{testACPClient: testACPClient{selected: "allow"}, probe: probe}
}

func (c *denyDuringACPClient) RequestPermission(ctx context.Context, req acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	// The worker call's policy scope is its tool name.
	c.probe.denyRule("file_write")
	return c.testACPClient.RequestPermission(ctx, req)
}

// blockingACPClient holds one permission request open until the test releases
// it, so a test can cancel the turn while the worker waits.
type blockingACPClient struct {
	testACPClient
	release chan struct{}
}

func newBlockingACPClient() *blockingACPClient {
	return &blockingACPClient{release: make(chan struct{})}
}

func (c *blockingACPClient) RequestPermission(ctx context.Context, req acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	c.mu.Lock()
	c.requests = append(c.requests, req)
	c.mu.Unlock()
	select {
	case <-c.release:
	case <-ctx.Done():
	}
	return acp.RequestPermissionResponse{}, context.Canceled
}

// contentText joins the text blocks of a tool_call content list.
func contentText(content []acp.ToolCallContent) string {
	var out string
	for _, item := range content {
		if item.Content != nil && item.Content.Content.Text != nil {
			out += item.Content.Content.Text.Text + "\n"
		}
	}
	return out
}

// hasStatus reports whether a tool_call_update for id carried status.
func hasStatus(client *testACPClient, id acp.ToolCallId, status acp.ToolCallStatus) bool {
	client.mu.Lock()
	defer client.mu.Unlock()
	for _, n := range client.updates {
		if u := n.Update.ToolCallUpdate; u != nil && u.ToolCallId == id && !u.Status.IsUnset() && mustValue(u.Status) == status {
			return true
		}
	}
	return false
}

// waitFor waits until the client has seen want permission requests.
func waitFor(t *testing.T, client *testACPClient, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		client.mu.Lock()
		got := len(client.requests)
		client.mu.Unlock()
		if got >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d permission requests", want)
}

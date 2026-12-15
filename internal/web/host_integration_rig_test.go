package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// chatRig is the host-integration rig of T14: a real Server (served on a loopback
// port) whose OpenSession factory builds a real runner over a scripted model, so
// the tests drive the input through HTTP and the host through its real session
// table. The hosts are not driven over HTTP.
type chatRig struct {
	*hostsRig
	logs *syncBuf
	stop context.CancelFunc
	done chan error
	cli  *http.Client

	// Knobs the factory reads on every open (set before the open).
	stopBG      atomic.Bool
	badRegistry atomic.Bool
	probe       *probeTool
	denyTool    atomic.Bool
	asker       *tools.BindableAsker
	taskMgr     *tasks.Manager

	mu       sync.Mutex
	allHooks []*fakeHooks
	reqs     []string // the texts of the scripted model requests, in call order
	badRoot  string
	waits    []*openWait
}

func newChatRig(t *testing.T) *chatRig {
	t.Helper()
	h := newHostsRig(t)
	c := &chatRig{hostsRig: h, logs: &syncBuf{}, done: make(chan error, 1),
		cli: &http.Client{Timeout: hangLimit}, asker: tools.NewBindableAsker()}
	dir := t.TempDir()
	c.taskMgr = tasks.NewManager(tasks.Config{Output: func(sid, id string) (string, string, error) {
		return filepath.Join(dir, id+".txt"), "out:" + sid + ":" + id, nil
	}})
	t.Cleanup(c.taskMgr.Close)
	// A registry directory where the claim works but writing the process record
	// fails: the temporary record file of every slot this process could take is
	// a directory.
	c.badRoot = filepath.Join(t.TempDir(), "run")
	assert.Require(t, assert.NoErr(t, os.MkdirAll(c.badRoot, 0o700)))
	for slot := 0; slot < 16; slot++ {
		tag := ""
		if slot > 0 {
			tag = "." + strconv.Itoa(slot)
		}
		assert.Require(t, assert.NoErr(t, os.MkdirAll(filepath.Join(c.badRoot, strconv.Itoa(os.Getpid())+tag+".json.tmp"), 0o700)))
	}

	// A terminal chat registers at slot 0 and a web session takes the next free
	// slot; in one test process both would meet at slot 0 and read as "self". Hold
	// slot 0 so the web sessions are at slot 1 and above, as they are in a real
	// web process next to another process's chat.
	slot0 := personalprocess.AllocSlot()
	t.Cleanup(func() { personalprocess.ReleaseSlot(slot0) })

	s := h.s
	s.log = slog.New(slog.NewTextHandler(c.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s.deps.OpenStore = func() (*store.Store, error) { return store.OpenReadOnly(h.repo.Path()) }
	s.deps.Info = func(context.Context) (Info, error) {
		return Info{Models: []string{"m1", "m2"}, DefaultModel: "m1", Approvals: []string{"ask", "auto"}}, nil
	}
	s.deps.OpenSession = c.factory
	stopCtx, stop := context.WithCancel(context.Background())
	c.stop = stop
	go func() { c.done <- s.Serve(stopCtx) }()
	t.Cleanup(func() {
		c.releaseAll()
		stop()
		select {
		case <-c.done:
		case <-time.After(15 * time.Second):
			t.Error("Serve did not return")
		}
	})
	return c
}

// probeTool is a tool the PreToolUse tests call; runs counts real executions.
type probeTool struct{ runs atomic.Int32 }

func (*probeTool) Name() string        { return "probe_tool" }
func (*probeTool) Description() string { return "probe" }
func (*probeTool) Schema() api.ToolSchema {
	return api.ToolSchema{Name: "probe_tool"}
}
func (*probeTool) Kind() tools.Kind { return tools.KindNative }
func (p *probeTool) Execute(context.Context, api.ToolCall) (*api.ToolResult, error) {
	p.runs.Add(1)
	return &api.ToolResult{Content: "ok"}, nil
}

// gateHooks is a fake hook client that is also a PreToolUse gate.
type gateHooks struct {
	*fakeHooks
	deny *atomic.Bool
}

func (g *gateHooks) PreToolName(tool string) (string, bool) { return tool, tool == "probe_tool" }
func (g *gateHooks) PreTool(context.Context, sugahooks.Event) (sugahooks.Response, error) {
	if g.deny.Load() {
		return sugahooks.Response{Decision: "deny", Reason: "NOT-ALLOWED"}, nil
	}
	return sugahooks.Response{}, nil
}

// factory is the OpenSession of the rig: like the real wiring it fills the
// runner, hooks, asker, tasks and the call rewriter, the web side adds the rest.
func (c *chatRig) factory(_ context.Context, req OpenRequest) (*Runtime, error) {
	c.calls.Add(1)
	root := c.root
	if c.badRegistry.Load() {
		root = c.badRoot
	}
	cfg := personal.Config{Repository: c.repo, Provider: c.model, ProcessRoot: root, LockRoot: c.root}
	var approval *tools.Approval
	if c.probe != nil {
		reg := tools.NewRegistry()
		reg.Register(c.probe)
		approval = tools.NewApproval(reg, tools.ApproverFunc(func(context.Context, agentcore.ToolCall, agentcore.Tool) error { return nil }))
		cfg.Tools = approval
	}
	runner, err := personal.New(cfg)
	if err != nil {
		return nil, err
	}
	hooks := newFakeHooks()
	c.mu.Lock()
	c.allHooks = append(c.allHooks, hooks)
	c.mu.Unlock()
	c.hostsRig.mu.Lock()
	c.hostsRig.reqs = append(c.hostsRig.reqs, req)
	c.hostsRig.mu.Unlock()
	o := host.OpenOptions{Runner: runner, Dir: req.Cwd, Asker: c.asker}
	if approval != nil {
		o.Hooks = &gateHooks{fakeHooks: hooks, deny: &c.denyTool}
		o.SetCallRewriter = approval.SetRewriter
	} else {
		o.Hooks = hooks
	}
	if c.stopBG.Load() {
		o.StopBackground, o.Tasks = true, c.taskMgr
	}
	return &Runtime{Options: o, Close: func() error { c.closes.Add(1); return nil }}, nil
}

func (c *chatRig) releaseAll() {
	c.releaseHooks()
	c.mu.Lock()
	for _, w := range c.waits {
		w.once.Do(func() { close(w.done) })
	}
	c.mu.Unlock()
}

// openWait is a Stop hook wait that never answers by itself; reply is what
// Interrupt hands back (the reply the hook already had). It is closed at the end
// of the test so no goroutine waits for it.
type openWait struct {
	stopWait
	once sync.Once
}

func (c *chatRig) openWait(reply string) *openWait {
	w := &openWait{stopWait: stopWait{done: make(chan sugahooks.Result), lost: reply}}
	c.mu.Lock()
	c.waits = append(c.waits, w)
	c.mu.Unlock()
	return w
}

// stops hands the Stop waits to the fake hook client of the n-th session.
func (c *chatRig) stops(n int, waits ...*openWait) {
	hk := c.hooksOf(n)
	hk.mu.Lock()
	defer hk.mu.Unlock()
	for _, w := range waits {
		hk.stops = append(hk.stops, &w.stopWait)
	}
}

// hooksOf is the fake hook client of the n-th opened session (0 is the first).
func (c *chatRig) hooksOf(n int) *fakeHooks {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.allHooks[n]
}

// script puts scripted model steps in front of the default answers; each one
// records the request text it was asked with (see request).
func (c *chatRig) script(steps ...modelStep) {
	wrapped := make([]modelStep, len(steps))
	for i, st := range steps {
		wrapped[i] = func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
			var b strings.Builder
			for _, m := range req.Messages {
				b.WriteString(m.Content)
				b.WriteString("\n")
			}
			c.mu.Lock()
			c.reqs = append(c.reqs, b.String())
			c.mu.Unlock()
			return st(ctx, req)
		}
	}
	c.prepend(wrapped...)
}

// request is the text of the i-th scripted model request.
func (c *chatRig) request(i int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	assert.Require(c.t, assert.True(c.t, i < len(c.reqs), "no scripted request"))
	return c.reqs[i]
}

// held is a model step that reports entering and then waits for release (or the
// cancellation of its turn) before it answers with next.
func held(entered chan<- struct{}, release <-chan struct{}, next modelStep) modelStep {
	return func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return next(ctx, req)
	}
}

// call sends one authenticated request. A failure of the transport is reported
// with Errorf (the caller may be a model step) and gives status -1.
func (c *chatRig) call(method, path string, body any) apiResp {
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			c.t.Errorf("encode body: %v", err)
			return apiResp{status: -1}
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://"+c.s.ln.Addr().String()+path, rd)
	if err != nil {
		c.t.Errorf("new request: %v", err)
		return apiResp{status: -1}
	}
	req.Header.Set("Authorization", "Bearer "+c.s.token)
	resp, err := c.cli.Do(req)
	if err != nil {
		c.t.Errorf("%s %s: %v", method, path, err)
		return apiResp{status: -1}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	out := apiResp{status: resp.StatusCode, body: data}
	var eb errorBody
	if json.Unmarshal(data, &eb) == nil {
		out.code, out.message = eb.Error.Code, eb.Error.Message
	}
	return out
}

func (c *chatRig) post(path string, body any) apiResp { return c.call(http.MethodPost, path, body) }

// create opens a new web session in a fresh directory with the first text and
// returns its id.
func (c *chatRig) create(text string) string {
	c.t.Helper()
	resp := c.post("/api/sessions", map[string]any{"cwd": c.t.TempDir(), "text": text})
	assert.Require(c.t, assert.Eq(c.t, 200, resp.status, string(resp.body)))
	got := decodeJSON[sendResponse](c.t, resp.body)
	assert.Require(c.t, assert.NotEmpty(c.t, got.ID))
	assert.Eq(c.t, "started", got.Disposition)
	return got.ID
}

// message sends text to an existing session.
func (c *chatRig) message(id, text string, mode host.InputMode) apiResp {
	return c.post("/api/sessions/"+id+"/messages", map[string]any{"text": text, "mode": string(mode)})
}

// messageWhenOpen sends text as a follow-up, retrying while the wrap-up window
// refuses it with input_busy (the page keeps the text and the person retries).
func (c *chatRig) messageWhenOpen(id, text string) apiResp {
	c.t.Helper()
	deadline := time.Now().Add(hangLimit)
	for time.Now().Before(deadline) {
		resp := c.message(id, text, host.ModeFollowUp)
		if resp.code != codeInputBusy {
			return resp
		}
		time.Sleep(2 * time.Millisecond)
	}
	c.t.Fatalf("send %q stayed input_busy for %v", text, hangLimit)
	return apiResp{}
}

// waitIdle waits until the session has run `calls` model calls in total and is
// idle: no turn, no wrap-up window, nothing queued.
func (c *chatRig) waitIdle(id string, calls int) *webHost {
	c.t.Helper()
	var h *webHost
	c.waitFor("session idle", func() bool {
		h = c.s.hosts.lookup(id)
		if h == nil {
			return false
		}
		st, ok := h.fe.StateSnapshot()
		return ok && st.Phase == string(host.PhaseIdle) && !c.s.hosts.hostBusy(h) && h.fe.q.count() == 0 && c.modelCalls() >= calls
	})
	return h
}

// streamTurn is one turn event of a collected stream.
type streamTurn struct {
	Kind, Text, Status string
}

func turnEventsOf(evs []streamEvent) []streamTurn {
	var out []streamTurn
	for _, ev := range evs {
		if ev.Name != "turn" {
			continue
		}
		var d turnDTO
		if json.Unmarshal(ev.Data, &d) == nil {
			out = append(out, streamTurn{Kind: d.Kind, Text: d.Text, Status: d.Status})
		}
	}
	return out
}

// countTurns counts the turn events of a kind (and, when text is not empty, a
// text) in the collected stream.
func countTurns(evs []streamEvent, kind, text string) int {
	n := 0
	for _, tr := range turnEventsOf(evs) {
		if tr.Kind == kind && (text == "" || tr.Text == text) {
			n++
		}
	}
	return n
}

// phasesOf lists the State phases the session events carried.
func phasesOf(evs []streamEvent) []string {
	var out []string
	for _, ev := range evs {
		if ev.Name != "session" {
			continue
		}
		var d liveSession
		if json.Unmarshal(ev.Data, &d) == nil && d.State != nil {
			out = append(out, d.State.Phase)
		}
	}
	return out
}

func (c *chatRig) waitEvents(get func() []streamEvent, what string, cond func([]streamEvent) bool) {
	c.t.Helper()
	c.waitFor(what, func() bool { return cond(get()) })
}

// chatHost is a second host of the session in this process, shaped like a
// terminal chat: Kind chat, Claim, a loop that ends and closes when the session
// is taken over.
type chatHost struct {
	sess *host.Session
	lf   *loopFront
	done chan struct{}
}

// openChat opens a session as a terminal chat would and, on success, runs its
// loop. id empty starts a new session. The error is the open's.
func (c *chatRig) openChat(id string, takeover bool) (*chatHost, error) {
	runner, err := personal.New(personal.Config{Repository: c.repo, Provider: c.model, ProcessRoot: c.root, LockRoot: c.root})
	assert.Require(c.t, assert.NoErr(c.t, err))
	lf := newLoopFront(nil)
	fe := &testFE{loopFront: lf}
	o := host.OpenOptions{Runner: runner, Kind: personalprocess.KindChat, Register: true, HoldLock: true, Claim: true,
		Takeover: takeover, Frontend: fe, Dir: c.t.TempDir()}
	if id == "" {
		o.Mode, o.Origin, o.NewTitle = host.OpenNew, personal.OriginChat, "chat"
	} else {
		o.Mode, o.SessionID = host.OpenResume, id
	}
	sess, err := host.Open(context.Background(), o)
	if err != nil {
		return nil, err
	}
	sess.SetInput(lf.source())
	lf.attach(sess)
	ch := &chatHost{sess: sess, lf: lf, done: make(chan struct{})}
	go func() {
		defer close(ch.done)
		reason := host.CloseExit
		var taken *host.TakenOverError
		if err := sess.Run(lf); errors.As(err, &taken) {
			reason = host.CloseTakenOver
		} else if err != nil {
			reason = host.CloseError
		}
		lf.runReturned()
		sess.Close(reason)
		<-sess.Done()
	}()
	c.t.Cleanup(func() {
		lf.markClosing()
		sess.Close(host.CloseExit)
		select {
		case <-ch.done:
		case <-time.After(5 * time.Second):
		}
	})
	return ch, nil
}

// writeFile makes an empty file at path.
func writeFile(path string) error { return os.WriteFile(path, nil, 0o600) }

// await waits for a model step to report, failing after hangLimit instead of
// hanging the test run.
func (c *chatRig) await(ch <-chan struct{}) {
	c.t.Helper()
	select {
	case <-ch:
	case <-time.After(hangLimit):
		c.t.Fatalf("the turn did not reach the step within %v", hangLimit)
	}
}

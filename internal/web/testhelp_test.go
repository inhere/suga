package web

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/testutil"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// The host package's test doubles live in its _test.go files and cannot be
// imported, so this file rebuilds the few it needs: a scripted model, a hook
// client whose calls can block, a front end, and a rig that opens a real
// host.Session around them and runs it the way the web session table will.

// hangLimit is how long a test waits for something that must happen. A deadlock
// shows up as this timeout, not as a hung test run.
const hangLimit = 10 * time.Second

// modelStep is one scripted model answer.
type modelStep func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error)

// scriptModel is a provider answering from a script; a step may act on the
// session or block, which the mock provider cannot.
type scriptModel struct {
	mu    sync.Mutex
	steps []modelStep
	calls int
}

func (m *scriptModel) Name() string { return "test" }

func (m *scriptModel) Generate(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
	m.mu.Lock()
	m.calls++
	if len(m.steps) == 0 {
		m.mu.Unlock()
		return nil, errors.New("test model exhausted")
	}
	step := m.steps[0]
	m.steps = m.steps[1:]
	m.mu.Unlock()
	return step(ctx, req)
}

func say(text string) modelStep {
	return func(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
		return &api.GenerateResult{Content: text, FinishReason: api.FinishFinal}, nil
	}
}

// then runs act while the turn runs (the model is being asked) and answers with next.
func then(act func(), next modelStep) modelStep {
	return func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
		act()
		return next(ctx, req)
	}
}

// untilCancelled answers with the context error once the turn is cancelled.
func untilCancelled(ctx context.Context, _ *api.GenerateRequest) (*api.GenerateResult, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// fakeHooks is a hook client: Call logs every event and may block (block returns
// a channel to wait on for an event name, nil to answer at once); StartStop hands
// out waits that never answer unless the test says so.
type fakeHooks struct {
	mu     sync.Mutex
	events []sugahooks.Event
	// block names, per hook event name, the channel Call waits on (receiving or
	// closing releases it); entered gets the event name once Call is in.
	block   map[string]chan struct{}
	entered chan string
	// stops are the Stop waits to hand out in order (none: one that is over).
	stops []*stopWait
	// onCall, when set, runs at the start of every Call.
	onCall func(name string)
}

func newFakeHooks() *fakeHooks {
	return &fakeHooks{block: map[string]chan struct{}{}, entered: make(chan string, 64)}
}

func (h *fakeHooks) Call(_ context.Context, ev sugahooks.Event) sugahooks.Response {
	h.mu.Lock()
	h.events = append(h.events, ev)
	gate := h.block[ev.Name]
	onCall := h.onCall
	h.mu.Unlock()
	if onCall != nil {
		onCall(ev.Name)
	}
	if gate != nil {
		select {
		case h.entered <- ev.Name:
		default:
		}
		<-gate
	}
	return sugahooks.Response{}
}

func (h *fakeHooks) StartStop(_ context.Context, ev sugahooks.Event) sugahooks.Wait {
	h.mu.Lock()
	h.events = append(h.events, ev)
	var w *stopWait
	if len(h.stops) > 0 {
		w, h.stops = h.stops[0], h.stops[1:]
	}
	h.mu.Unlock()
	if w == nil {
		done := make(chan sugahooks.Result)
		close(done)
		w = &stopWait{done: done}
	}
	return w
}

// blockNext makes the next Call of the event name wait until the returned
// function is called (the gate stays for every later call of that name, which
// then pass at once because it is closed by then).
func (h *fakeHooks) blockNext(name string) (release func()) {
	gate := make(chan struct{})
	h.mu.Lock()
	h.block[name] = gate
	h.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(gate) }) }
}

func (h *fakeHooks) PostToolName(tool string) (string, bool) { return tool, true }

func (h *fakeHooks) count(name string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, ev := range h.events {
		if ev.Name == name {
			n++
		}
	}
	return n
}

// waitEntered waits until Call is inside a hook event with the name.
func (h *fakeHooks) waitEntered(t *testing.T, name string) {
	t.Helper()
	deadline := time.After(hangLimit)
	for {
		select {
		case got := <-h.entered:
			if got == name {
				return
			}
		case <-deadline:
			t.Fatalf("hook %s was never called", name)
		}
	}
}

// stopWait is a Stop hook wait: done delivers its answer; Interrupt reports the
// reply it already had.
type stopWait struct {
	done chan sugahooks.Result
	lost string
}

func (w *stopWait) Done() <-chan sugahooks.Result    { return w.done }
func (w *stopWait) Interrupt(context.Context) string { return w.lost }

// testFE is the Frontend of a test session: it records what the host sends and
// gets the ExitHooks from the loopFront it embeds, as the real front end will.
type testFE struct {
	*loopFront
	mu      sync.Mutex
	events  []host.Event
	notices []host.Notice
}

func (f *testFE) Event(e host.Event) {
	f.mu.Lock()
	f.events = append(f.events, e)
	f.mu.Unlock()
}

func (f *testFE) Notice(n host.Notice) {
	f.mu.Lock()
	f.notices = append(f.notices, n)
	f.mu.Unlock()
}

func (f *testFE) Ask(context.Context, tools.Question) (string, error) {
	return "", tools.ErrCannotAsk
}
func (f *testFE) State(host.State) {}

// turnEnds is how many turn_end events were sent.
func (f *testFE) turnEnds() []host.TurnEnd {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []host.TurnEnd
	for _, e := range f.events {
		if e.Kind == host.EventTurnEnd {
			out = append(out, *e.TurnEnd)
		}
	}
	return out
}

func (f *testFE) noticesOf(kind host.NoticeKind) []host.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []host.Notice
	for _, n := range f.notices {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

// turnInputs are the texts of the turn_input events, in order.
func (f *testFE) turnInputs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, e := range f.events {
		if e.Kind == host.EventTurnInput {
			out = append(out, e.TurnInput.Text)
		}
	}
	return out
}

// rig is a real host.Session (registered, lock held) driven by a loopFront and a
// scripted model, with the Run goroutine shaped like the web session table's:
// runReturned first, then Close, then Done.
type rig struct {
	t     *testing.T
	sess  *host.Session
	lf    *loopFront
	fe    *testFE
	model *scriptModel
	hooks *fakeHooks
	root  string
	// runErr receives what Run returned, after the session was closed and done.
	runErr chan error
}

// newRig opens the session over the model steps; mutate may change the options
// (hooks, for one). The loop is not running yet: call run.
func newRig(t *testing.T, steps []modelStep, hooks *fakeHooks) *rig {
	t.Helper()
	root := filepath.Join(testutil.Dir(t), "run")
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	model := &scriptModel{steps: steps}
	runner, err := personal.New(personal.Config{Repository: repo, Provider: model, ProcessRoot: root, LockRoot: root})
	assert.Require(t, assert.NoErr(t, err))

	lf := newLoopFront(nil)
	fe := &testFE{loopFront: lf}
	opts := host.OpenOptions{Runner: runner, Origin: personal.OriginWeb, NewTitle: "New chat",
		Kind: personalprocess.KindWeb, Register: true, HoldLock: true, Claim: true,
		Frontend: fe, Dir: t.TempDir()}
	if hooks != nil {
		opts.Hooks = hooks
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	sess, err := host.Open(ctx, opts)
	assert.Require(t, assert.NoErr(t, err))
	sess.SetInput(lf.source())
	lf.attach(sess)
	r := &rig{t: t, sess: sess, lf: lf, fe: fe, model: model, hooks: hooks, root: root, runErr: make(chan error, 1)}
	t.Cleanup(func() {
		// A test that failed halfway must not leave the loop behind.
		// Bounded: with a deadlocked loop front this would hang the cleanup and
		// hide the failure message behind a package timeout.
		done := make(chan struct{})
		go func() {
			defer close(done)
			lf.markClosing()
			sess.Close(host.CloseExit)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})
	return r
}

// run starts the session loop in the shape of the web session table's goroutine.
func (r *rig) run() {
	go func() {
		err := r.sess.Run(r.lf)
		r.lf.runReturned()
		r.sess.Close(host.CloseExit)
		<-r.sess.Done()
		r.runErr <- err
	}()
}

// waitTurnEnds waits for n turn_end events.
func (r *rig) waitTurnEnds(n int) {
	r.t.Helper()
	r.eventually("turn_end events", func() bool { return len(r.fe.turnEnds()) >= n })
}

// eventually waits for cond, failing the test after hangLimit.
func (r *rig) eventually(what string, cond func() bool) {
	r.t.Helper()
	deadline := time.Now().Add(hangLimit)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.t.Fatalf("timed out after %v waiting for %s", hangLimit, what)
}

// waitDone waits for the Run goroutine to finish (Run, Close and Done) and
// returns Run's error.
func (r *rig) waitDone() error {
	r.t.Helper()
	select {
	case err := <-r.runErr:
		return err
	case <-time.After(hangLimit):
		r.t.Fatalf("session did not finish within %v", hangLimit)
		return nil
	}
}

// slots is how many registry records are left.
func (r *rig) slots() int {
	recs, err := personalprocess.List(r.root)
	assert.NoErr(r.t, err)
	return len(recs)
}

// send is Submit with a fatal error.
func (r *rig) send(text string, mode host.InputMode) SubmitOutcome {
	r.t.Helper()
	out, err := r.lf.Submit(text, mode)
	assert.Require(r.t, assert.NoErr(r.t, err))
	return out
}

// sendWhenOpen sends text as a follow-up, retrying while the wrap-up window
// refuses it (a refused send is not lost, the page keeps the text).
func (r *rig) sendWhenOpen(text string) SubmitOutcome {
	r.t.Helper()
	deadline := time.Now().Add(hangLimit)
	for time.Now().Before(deadline) {
		out, err := r.lf.Submit(text, host.ModeFollowUp)
		if err == nil {
			return out
		}
		assert.Require(r.t, assert.Eq(r.t, errInputBusy, err))
		time.Sleep(2 * time.Millisecond)
	}
	r.t.Fatalf("send %q was refused as busy for %v", text, hangLimit)
	return SubmitOutcome{}
}

// idle reports that no turn is current and the wrap-up window is over.
func (r *rig) idle() bool {
	r.lf.inMu.Lock()
	defer r.lf.inMu.Unlock()
	return r.lf.turn == nil && !r.lf.wrapping
}

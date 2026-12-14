package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/testutil"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// errTestInterrupt stands for Ctrl-C at the prompt of the test front end.
var errTestInterrupt = errors.New("test interrupt")

// testSource is the scripted input of the test front end.
type testSource struct {
	lines    chan Input
	activity chan struct{}
	errs     chan error
}

func newTestSource() *testSource {
	return &testSource{lines: make(chan Input, 16), activity: make(chan struct{}, 4), errs: make(chan error, 4)}
}

func (s *testSource) Lines() <-chan Input       { return s.lines }
func (s *testSource) Activity() <-chan struct{} { return s.activity }
func (s *testSource) Errors() <-chan error      { return s.errs }
func (s *testSource) AckActivity()              {}
func (s *testSource) CompleteLine()             {}

// testFront is a front end without a screen: it is a Frontend, a LoopFront and
// ExitHooks. Its input is a script: each BeforeRead (outside a Stop wait) runs
// the next step, which sends a line, Ctrl-C or EOF, or does anything else the
// test needs at that moment; an empty script sends EOF.
type testFront struct {
	src *testSource

	mu      sync.Mutex
	script  []func(f *testFront)
	waits   []bool
	events  []Event
	notices []Notice
	states  []State
	// followUps is the front end's own queue (TakeFollowUp takes from its head).
	followUps []*TurnRequest
	// intercepted are the inputs Intercept saw; reports the TurnReports of TurnEnded.
	intercepted []Input
	prepared    []TurnRequest
	reports     []TurnReport
	returned    [][]string
	inputErrs   []error
	started     int

	// Hooks of a test; nil keeps the default.
	intercept   func(in Input) Decision
	afterTurn   func(rep TurnReport) (*TurnRequest, bool)
	turnStarted func(t *Turn)
	beforeRead  func(waiting bool) (stop bool)
}

var (
	_ Frontend  = (*testFront)(nil)
	_ LoopFront = (*testFront)(nil)
	_ ExitHooks = (*testFront)(nil)
)

func newTestFront(script ...func(f *testFront)) *testFront {
	return &testFront{src: newTestSource(), script: script}
}

// sendLine is a script step: the person types text.
func sendLine(text string) func(*testFront) {
	return func(f *testFront) {
		f.src.lines <- Input{Text: text, Mode: ModeFollowUp, Source: SourceKeyboard}
	}
}

func sendEOF(f *testFront)   { f.src.errs <- io.EOF }
func sendCtrlC(f *testFront) { f.src.errs <- errTestInterrupt }

func (f *testFront) Event(e Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
}

func (f *testFront) Notice(n Notice) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notices = append(f.notices, n)
}

func (f *testFront) Ask(context.Context, tools.Question) (string, error) {
	return "", tools.ErrCannotAsk
}

func (f *testFront) State(s State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states = append(f.states, s)
}

func (f *testFront) ExitCounts() (int, int, bool) { return f.FollowUps(), 0, false }
func (f *testFront) ExitLostReply() string        { return "" }
func (f *testFront) ExitStep(string)              {}

func (f *testFront) BeforeRead(waiting bool) bool {
	f.mu.Lock()
	f.waits = append(f.waits, waiting)
	hook := f.beforeRead
	var step func(*testFront)
	if !waiting && len(f.script) > 0 {
		step, f.script = f.script[0], f.script[1:]
	} else if !waiting && hook == nil {
		step = sendEOF
	}
	f.mu.Unlock()
	if hook != nil && hook(waiting) {
		return false
	}
	if step != nil {
		step(f)
	}
	return true
}

func (f *testFront) TakeFollowUp() (*TurnRequest, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.followUps) == 0 {
		return nil, false
	}
	req := f.followUps[0]
	f.followUps = f.followUps[1:]
	return req, true
}

func (f *testFront) FollowUps() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.followUps)
}

// queueFollowUp queues a follow-up message the way chat's Tab does.
func (f *testFront) queueFollowUp(text string) {
	f.mu.Lock()
	f.followUps = append(f.followUps, &TurnRequest{Input: Input{Text: text}})
	f.mu.Unlock()
}

func (f *testFront) InputError(err error) LoopAction {
	f.mu.Lock()
	f.inputErrs = append(f.inputErrs, err)
	f.mu.Unlock()
	switch {
	case errors.Is(err, io.EOF):
		return LoopQuit
	case errors.Is(err, errTestInterrupt):
		return LoopContinue
	}
	return LoopFail
}

func (f *testFront) Intercept(in Input) Decision {
	f.mu.Lock()
	f.intercepted = append(f.intercepted, in)
	fn := f.intercept
	f.mu.Unlock()
	if fn != nil {
		return fn(in)
	}
	if in.Text == ":quit" {
		return Decision{Quit: true}
	}
	return Decision{Turn: &TurnRequest{Input: in}}
}

func (f *testFront) PrepareTurn(req *TurnRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prepared = append(f.prepared, *req)
}

func (f *testFront) TurnStarted(t *Turn) {
	f.mu.Lock()
	f.started++
	fn := f.turnStarted
	f.mu.Unlock()
	if fn != nil {
		fn(t)
	}
}

func (f *testFront) TurnInputEnded()                          {}
func (f *testFront) AfterAnswer(context.Context, *TurnReport) {}
func (f *testFront) TurnEnded(rep TurnReport) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = append(f.reports, rep)
}

func (f *testFront) AfterTurn(rep TurnReport) (*TurnRequest, bool) {
	f.mu.Lock()
	fn := f.afterTurn
	f.mu.Unlock()
	if fn == nil {
		return nil, false
	}
	return fn(rep)
}

func (f *testFront) ReturnSteers(texts []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.returned = append(f.returned, texts)
}

// turnInputs are the turn_input events received, in order.
func (f *testFront) turnInputs() []TurnInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []TurnInput
	for _, e := range f.events {
		if e.Kind == EventTurnInput {
			out = append(out, *e.TurnInput)
		}
	}
	return out
}

func (f *testFront) noticesOf(kind NoticeKind) []Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Notice
	for _, n := range f.notices {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func (f *testFront) reportsCopy() []TurnReport {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]TurnReport(nil), f.reports...)
}

func (f *testFront) stateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.states)
}

func (f *testFront) lastState() State {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.states) == 0 {
		return State{}
	}
	return f.states[len(f.states)-1]
}

func (f *testFront) phases() []Phase {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Phase
	for _, s := range f.states {
		if len(out) == 0 || out[len(out)-1] != s.Phase {
			out = append(out, s.Phase)
		}
	}
	return out
}

// modelStep is one scripted model answer.
type modelStep func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error)

// testModel is a provider that answers by script and keeps every request, so a
// step may block, act on the session or fail, which the mock provider cannot.
type testModel struct {
	mu    sync.Mutex
	steps []modelStep
	reqs  []*api.GenerateRequest
}

func (m *testModel) Name() string { return "test" }

func (m *testModel) Generate(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
	m.mu.Lock()
	m.reqs = append(m.reqs, req)
	if len(m.steps) == 0 {
		m.mu.Unlock()
		return nil, errors.New("test model exhausted")
	}
	step := m.steps[0]
	m.steps = m.steps[1:]
	m.mu.Unlock()
	return step(ctx, req)
}

func (m *testModel) requests() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.reqs)
}

// count is how many messages of request i contain text.
func (m *testModel) count(i int, text string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, msg := range m.reqs[i].Messages {
		if strings.Contains(msg.Content, text) {
			n++
		}
	}
	return n
}

func say(text string) modelStep {
	return func(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
		return &api.GenerateResult{Content: text, FinishReason: api.FinishFinal}, nil
	}
}

func callTool(callID, name string, args map[string]any) modelStep {
	return func(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
		return &api.GenerateResult{ToolCalls: []api.ToolCall{{CallID: callID, Name: name, Arguments: args}}, FinishReason: api.FinishToolCalls}, nil
	}
}

// then runs act (a call on the session, say) when the step is asked for its answer,
// that is while the turn runs, and answers with next.
func then(act func(), next modelStep) modelStep {
	return func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
		act()
		return next(ctx, req)
	}
}

// failOnCancel answers with the context error once the turn is cancelled.
func failOnCancel(ctx context.Context, _ *api.GenerateRequest) (*api.GenerateResult, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// loopHooks is a hook client for the loop tests: it logs the events, answers
// SessionStart with startContext and hands out the scripted Stop waits.
type loopHooks struct {
	log          *callLog
	startContext string

	mu     sync.Mutex
	events []sugahooks.Event
	stops  []*fakeStopWait
}

func (h *loopHooks) Call(_ context.Context, ev sugahooks.Event) sugahooks.Response {
	h.mu.Lock()
	h.events = append(h.events, ev)
	h.mu.Unlock()
	h.log.add("hook:%s:%s", ev.Name, ev.Source)
	if ev.Name == "SessionStart" {
		return sugahooks.Response{AdditionalContext: h.startContext}
	}
	return sugahooks.Response{}
}

// StartStop hands out the next scripted wait; without one the wait is already over.
func (h *loopHooks) StartStop(_ context.Context, ev sugahooks.Event) sugahooks.Wait {
	h.mu.Lock()
	h.events = append(h.events, ev)
	var w *fakeStopWait
	if len(h.stops) > 0 {
		w, h.stops = h.stops[0], h.stops[1:]
	}
	h.mu.Unlock()
	h.log.add("hook:Stop:")
	if w == nil {
		done := make(chan sugahooks.Result)
		close(done)
		w = &fakeStopWait{done: done, interrupt: func() {}}
	}
	return w
}

func (h *loopHooks) PostToolName(tool string) (string, bool) { return tool, true }

func (h *loopHooks) eventsNamed(name string) []sugahooks.Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []sugahooks.Event
	for _, ev := range h.events {
		if ev.Name == name {
			out = append(out, ev)
		}
	}
	return out
}

// blockStop is a Stop wait that answers "block" with reason at once.
func blockStop(reason string) *fakeStopWait {
	done := make(chan sugahooks.Result, 1)
	done <- sugahooks.Result{Response: sugahooks.Response{Decision: "block", Reason: reason}}
	return &fakeStopWait{done: done, interrupt: func() {}}
}

// openWaitStop is a Stop wait that never answers; Interrupt returns lost.
func openWaitStop(lost string, interrupted *bool) *fakeStopWait {
	return &fakeStopWait{done: make(chan sugahooks.Result), lost: lost, interrupt: func() {
		if interrupted != nil {
			*interrupted = true
		}
	}}
}

// loopRunner is a Runner over the test model.
func loopRunner(t *testing.T, provider agentcore.Provider, mutate func(*personal.Config)) *personal.Runner {
	t.Helper()
	root := filepath.Join(testutil.Dir(t), "run")
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	cfg := personal.Config{Repository: repo, Provider: provider, ProcessRoot: root, LockRoot: root}
	if mutate != nil {
		mutate(&cfg)
	}
	runner, err := personal.New(cfg)
	assert.Require(t, assert.NoErr(t, err))
	return runner
}

// openLoop opens an unregistered session over the model, the front end and its
// input source, ready for Run.
func openLoop(t *testing.T, model *testModel, fe *testFront, mutate func(*OpenOptions)) *Session {
	t.Helper()
	runner := loopRunner(t, model, nil)
	o := chatOpen(runner, fe)
	o.Register = false
	if mutate != nil {
		mutate(&o)
	}
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	sess.SetInput(fe.src)
	t.Cleanup(func() { sess.Close(CloseExit) })
	return sess
}

// runLoop runs the session's loop to its end and returns the error.
func runLoop(t *testing.T, sess *Session, fe *testFront) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- sess.Run(fe) }()
	select {
	case err := <-done:
		return err
	case <-testCtx(t).Done():
		t.Fatal(fmt.Sprintf("Run did not end; front end waits %v", fe.waits))
		return nil
	}
}

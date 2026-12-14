package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// The directory acceptance of the session host (phase 2, T08): one process whose
// own directory is C hosts sessions whose directories are A and B at the same
// time. Everything a session does must follow its own directory: the tools'
// directory, the approval rules, the outside-directory boundary, the project
// rules, the agent definitions, the hook command's directory and event cwd, and
// the registry record.

const (
	sessDirHookEnv    = "SUGA_SESSDIR_HOOK"
	sessDirHookLogEnv = "SUGA_SESSDIR_HOOK_DIR"
	// sessDirKind is a registry Kind that is not chat, so the session takes an idle
	// slot and two of them can live in one process.
	sessDirKind = "sessdir-test"
)

// TestSessionDirHookHelper is not a test: the session directory tests run this
// test binary as the global hook command. It records the process cwd and the
// event's cwd in $SUGA_SESSDIR_HOOK_DIR/<session id>.json.
func TestSessionDirHookHelper(t *testing.T) {
	if os.Getenv(sessDirHookEnv) != "1" {
		return
	}
	var event struct {
		SessionID string `json:"session_id"`
		CWD       string `json:"cwd"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&event); err != nil || event.SessionID == "" {
		t.Fatalf("hook event: %v", err)
	}
	proc, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]string{"proc": proc, "event": event.CWD})
	dir := os.Getenv(sessDirHookLogEnv)
	tmp := filepath.Join(dir, event.SessionID+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, event.SessionID+".json")); err != nil {
		t.Fatal(err)
	}
	// What the hook prints is read as its reply, so the framework's own "PASS" must
	// not reach stdout; TestMain still runs its cleanup this way.
	if devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stdout = devnull
	}
}

// sessDirModel is the scripted model of the sessions, shared by all of them: it
// finds the session by the marker in its first message and answers by the number
// of tool rounds that request already carries.
type sessDirModel struct {
	mu      sync.Mutex
	steps   map[string][]sessDirCall
	records map[string]*sessDirRecord
	server  *httptest.Server
}

// sessDirCall is one scripted tool call.
type sessDirCall struct {
	tool string
	args map[string]any
}

// sessDirRecord is what a session's requests showed.
type sessDirRecord struct {
	// first is every message text of the session's first request.
	first string
	// agents are the names the agent tool offered in the latest request.
	agents []string
	// results are the tool results of the latest request.
	results []string
	// requests counts the requests.
	requests int
}

var sessDirMarker = regexp.MustCompile(`SESSDIR-TASK-([A-Z])`)

func newSessDirModel(t *testing.T) *sessDirModel {
	t.Helper()
	m := &sessDirModel{steps: map[string][]sessDirCall{}, records: map[string]*sessDirRecord{}}
	m.server = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.server.Close)
	return m
}

func (m *sessDirModel) record(marker string) sessDirRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.records[marker]; r != nil {
		return *r
	}
	return sessDirRecord{}
}

func (m *sessDirModel) serve(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []struct {
			Role      string            `json:"role"`
			Content   any               `json:"content"`
			ToolCalls []json.RawMessage `json:"tool_calls"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name       string         `json:"name"`
				Parameters map[string]any `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	marker, rounds := "", 0
	var all []string
	var results []string
	for _, msg := range body.Messages {
		text, _ := msg.Content.(string)
		if text == "" && msg.Content != nil {
			raw, _ := json.Marshal(msg.Content)
			text = string(raw)
		}
		all = append(all, text)
		if found := sessDirMarker.FindStringSubmatch(text); marker == "" && msg.Role == "user" && found != nil {
			marker = found[1]
		}
		if len(msg.ToolCalls) > 0 {
			rounds++
		}
		if msg.Role == "tool" {
			results = append(results, text)
		}
	}
	var agents []string
	for _, tool := range body.Tools {
		if tool.Function.Name != "agent" {
			continue
		}
		props, _ := tool.Function.Parameters["properties"].(map[string]any)
		agent, _ := props["agent"].(map[string]any)
		enum, _ := agent["enum"].([]any)
		for _, name := range enum {
			agents = append(agents, fmt.Sprint(name))
		}
	}
	m.mu.Lock()
	rec := m.records[marker]
	if rec == nil {
		rec = &sessDirRecord{first: strings.Join(all, "\n")}
		m.records[marker] = rec
	}
	rec.requests++
	rec.agents, rec.results = agents, results
	steps := m.steps[marker]
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	usage := `"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}`
	if rounds >= len(steps) {
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":"done-%s"},"finish_reason":"stop"}],%s}`, marker, usage)
		return
	}
	call := steps[rounds]
	args, _ := json.Marshal(call.args)
	callJSON, _ := json.Marshal(map[string]any{"id": fmt.Sprintf("call-%s-%d", marker, rounds), "type": "function",
		"function": map[string]any{"name": call.tool, "arguments": string(args)}})
	_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[%s]},"finish_reason":"tool_calls"}],%s}`, callJSON, usage)
}

// sessDirScript is what a session's model does: print the directory, write a
// file under docs (a relative path, so the tool's directory and the approval rules
// of that directory decide), and write a file by its absolute path under inside.
// A session that also gets outside writes there too.
func sessDirScript(inside, outside string) []sessDirCall {
	pwd := "pwd"
	if runtime.GOOS == "windows" {
		pwd = "(Get-Location).Path"
	}
	steps := []sessDirCall{
		{"shell_exec", map[string]any{"command": pwd}},
		{"file_write", map[string]any{"path": "docs/x.md", "content": "docs\n"}},
		{"file_write", map[string]any{"path": filepath.Join(inside, "inside.txt"), "content": "inside\n"}},
	}
	if outside != "" {
		steps = append(steps, sessDirCall{"file_write", map[string]any{"path": filepath.Join(outside, "out.txt"), "content": "outside\n"}})
	}
	return steps
}

// sessDirFront is the smallest front end of a hosted session: it types one line,
// then ends the input, and answers every approval question with y (an
// outside-directory question with w), keeping the questions.
type sessDirFront struct {
	lines  chan host.Input
	errs   chan error
	prompt string

	mu        sync.Mutex
	reads     int
	questions []tools.Question
	reports   []host.TurnReport
}

var (
	_ host.Frontend    = (*sessDirFront)(nil)
	_ host.LoopFront   = (*sessDirFront)(nil)
	_ host.InputSource = (*sessDirFront)(nil)
)

func newSessDirFront(prompt string) *sessDirFront {
	return &sessDirFront{lines: make(chan host.Input, 4), errs: make(chan error, 4), prompt: prompt}
}

func (f *sessDirFront) Lines() <-chan host.Input      { return f.lines }
func (f *sessDirFront) Activity() <-chan struct{}     { return nil }
func (f *sessDirFront) Errors() <-chan error          { return f.errs }
func (f *sessDirFront) AckActivity()                  {}
func (f *sessDirFront) CompleteLine()                 {}
func (f *sessDirFront) Event(host.Event)              {}
func (f *sessDirFront) Notice(host.Notice)            {}
func (f *sessDirFront) State(host.State)              {}
func (f *sessDirFront) TurnStarted(*host.Turn)        {}
func (f *sessDirFront) TurnInputEnded()               {}
func (f *sessDirFront) PrepareTurn(*host.TurnRequest) {}
func (f *sessDirFront) AfterAnswer(context.Context, *host.TurnReport) {
}
func (f *sessDirFront) ReturnSteers([]string)                               {}
func (f *sessDirFront) TakeFollowUp() (*host.TurnRequest, bool)             { return nil, false }
func (f *sessDirFront) FollowUps() int                                      { return 0 }
func (f *sessDirFront) AfterTurn(host.TurnReport) (*host.TurnRequest, bool) { return nil, false }

func (f *sessDirFront) Ask(_ context.Context, q tools.Question) (string, error) {
	f.mu.Lock()
	f.questions = append(f.questions, q)
	f.mu.Unlock()
	if q.Kind == tools.QuestionOutsideDir {
		return "w", nil
	}
	return "y", nil
}

// BeforeRead types the line the first time the host is about to read and ends the
// input the second time.
func (f *sessDirFront) BeforeRead(waitingStop bool) bool {
	if waitingStop {
		return true
	}
	f.mu.Lock()
	f.reads++
	first := f.reads == 1
	f.mu.Unlock()
	if first {
		f.lines <- host.Input{Text: f.prompt, Mode: host.ModeFollowUp, Source: host.SourceKeyboard}
	} else {
		f.errs <- io.EOF
	}
	return true
}

func (f *sessDirFront) InputError(err error) host.LoopAction {
	if err == io.EOF {
		return host.LoopQuit
	}
	return host.LoopFail
}

func (f *sessDirFront) Intercept(in host.Input) host.Decision {
	return host.Decision{Turn: &host.TurnRequest{Input: in}}
}

func (f *sessDirFront) TurnEnded(rep host.TurnReport) {
	f.mu.Lock()
	f.reports = append(f.reports, rep)
	f.mu.Unlock()
}

func (f *sessDirFront) asked(kind tools.QuestionKind, tool string) []tools.Question {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []tools.Question
	for _, q := range f.questions {
		if q.Kind == kind && q.Tool == tool {
			out = append(out, q)
		}
	}
	return out
}

// sessDirEnv is the shared setup: the process directory C, the configured
// workspace W (not C), the fake model and the global hook command.
type sessDirEnv struct {
	C, W, A, B string
	hookDir    string
	model      *sessDirModel
}

// markProject makes dir a project root with a rule file naming mark.
func markProject(t *testing.T, dir, mark string) {
	t.Helper()
	assert.NoErr(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, personal.DefaultRuleFile), []byte(mark+"\n"), 0o644))
}

func newSessDirEnv(t *testing.T) *sessDirEnv {
	t.Helper()
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", t.TempDir())
	e := &sessDirEnv{C: t.TempDir(), W: t.TempDir(), A: t.TempDir(), B: t.TempDir(), hookDir: t.TempDir(), model: newSessDirModel(t)}
	// The process directory is C: nothing a session does may end up there unless
	// its test says so.
	t.Chdir(e.C)
	markProject(t, e.C, "RULE-MARK-C")
	markProject(t, e.A, "RULE-MARK-A")
	markProject(t, e.B, "RULE-MARK-B")
	// A's deny rule and its project agent: neither may reach B or the process
	// directory.
	rules := filepath.Join(e.A, ".suga", "approval-rules.yaml")
	assert.NoErr(t, os.MkdirAll(filepath.Dir(rules), 0o755))
	assert.NoErr(t, os.WriteFile(rules, []byte("rules:\n  - tool: file_write\n    path: docs/**\n    action: deny\n"), 0o644))
	writeAgentDef(t, e.A, "a-only", "---\nname: a-only\ndescription: only in A\n---\nA agent.\n")

	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	setTestProvider(t, e.model.server.URL)
	assert.NoErr(t, gkconfig.Set("workspace", e.W))
	assert.NoErr(t, gkconfig.Set("tools.origin_judge.enabled", false))
	assert.NoErr(t, gkconfig.Set("tools.dependency_roots", false))
	assert.NoErr(t, gkconfig.Set("tools.standards_roots", false))
	assert.NoErr(t, gkconfig.Set("tools.skill_roots", false))
	assert.NoErr(t, gkconfig.Set("chat.ask_outside_dirs", true))

	// The global hook command is this test binary; TestMain turned hooks off.
	t.Setenv("SUGA_HOOKS", "")
	t.Setenv(sessDirHookEnv, "1")
	t.Setenv(sessDirHookLogEnv, e.hookDir)
	assert.NoErr(t, gkconfig.Set("hooks.command", []string{os.Args[0], "-test.run=^TestSessionDirHookHelper$"}))
	return e
}

// hosted is one opened session with its front end.
type hosted struct {
	sess  *wiring.Session
	host  *host.Session
	front *sessDirFront
	done  chan error
}

// openHosted assembles the session of dir (empty: the process-level resolution)
// and hosts it the way chat does, except for the kind and the front end.
func openHosted(t *testing.T, ctx context.Context, dir, prompt string) *hosted {
	t.Helper()
	// The caller's options come from the run entry, so the agent definitions of
	// the session directory are loaded from it too.
	// Write tools are on, as with --allow-write; the approvals still ask in chat.
	po := personalOptions{AllowWrite: true}
	agentDir := dir
	if agentDir == "" {
		var err error
		agentDir, err = effectiveWorkspace()
		assert.Require(t, assert.NoErr(t, err))
	}
	assert.Require(t, assert.NoErr(t, po.setDispatch(agentDir)))
	sess, err := wiring.OpenSession(ctx, wiring.SessionSpec{Dir: dir, Options: po.wiringOptions("chat")})
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = sess.Close() })

	front := newSessDirFront(prompt)
	hs, err := host.Open(ctx, host.OpenOptions{
		Runner: sess.Runtime.Runner, Origin: personal.OriginChat, Mode: host.OpenNew, NewTitle: "New chat",
		Dir:         sess.Dir,
		BeforeClaim: func(bctx context.Context, info host.OpenInfo) error { return sess.Setup(bctx, info.SessionID) },
		Kind:        sessDirKind, Register: true, HoldLock: true, Claim: true,
		Hooks: sess.Hooks, Tasks: sess.Tasks, TaskWake: sess.TaskWake,
		Frontend: front,
		Asker:    sess.Runtime.Asker, CanAsk: func() bool { return true },
		SetCallRewriter: sess.Runtime.SetCallRewriter, Translator: sess.Runtime.Translator,
	})
	assert.Require(t, assert.NoErr(t, err))
	hs.SetInput(front)
	h := &hosted{sess: sess, host: hs, front: front, done: make(chan error, 1)}
	t.Cleanup(func() { hs.Close(host.CloseExit) })
	return h
}

// runAll runs the hosted sessions at the same time and waits for all of them.
func runAll(t *testing.T, hs ...*hosted) {
	t.Helper()
	for _, h := range hs {
		go func() { h.done <- h.host.Run(h.front) }()
	}
	for i, h := range hs {
		select {
		case err := <-h.done:
			assert.NoErr(t, err, "session %d", i)
		case <-time.After(90 * time.Second):
			t.Fatalf("session %d did not finish", i)
		}
		assert.Eq(t, 1, len(h.front.reports), "session %d turns", i)
		assert.True(t, h.front.reports[0].Completed, "session %d completed: %v", i, h.front.reports[0].Err)
	}
}

func sameFile(t *testing.T, want, got string) bool {
	t.Helper()
	w, err := os.Stat(want)
	assert.Require(t, assert.NoErr(t, err))
	g, err := os.Stat(got)
	if err != nil {
		return false
	}
	return os.SameFile(w, g)
}

// printsDir reports whether a tool result names dir (also by its symlink-free
// spelling; Windows spells paths in any case).
func printsDir(result, dir string) bool {
	spellings := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		spellings = append(spellings, real)
	}
	for _, s := range spellings {
		if runtime.GOOS == "windows" {
			if strings.Contains(strings.ToLower(result), strings.ToLower(s)) {
				return true
			}
		} else if strings.Contains(result, s) {
			return true
		}
	}
	return false
}

func fileAt(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hookDirs reads what the hook command recorded for a session.
func (e *sessDirEnv) hookDirs(t *testing.T, sessionID string) (proc, event string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(e.hookDir, sessionID+".json"))
	assert.Require(t, assert.NoErr(t, err, "the hook command ran for session %s", sessionID))
	var got map[string]string
	assert.Require(t, assert.NoErr(t, json.Unmarshal(data, &got)))
	return got["proc"], got["event"]
}

// recordOf is the live registry record of a session.
func recordOf(t *testing.T, h *hosted) personalprocess.Record {
	t.Helper()
	records, err := personalprocess.List(h.sess.Runtime.Runner.ProcessRoot())
	assert.Require(t, assert.NoErr(t, err))
	for _, rec := range records {
		if rec.SessionID == h.host.ID() {
			return rec
		}
	}
	t.Fatalf("no registry record for session %s in %v", h.host.ID(), records)
	return personalprocess.Record{}
}

// TestSessionDirParallel hosts two sessions of different directories in one
// process whose directory is a third one, and checks that every directory-bound
// behaviour follows the session's own.
func TestSessionDirParallel(t *testing.T) {
	e := newSessDirEnv(t)
	e.model.steps["A"] = sessDirScript(e.A, e.C)
	e.model.steps["B"] = sessDirScript(e.B, "")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	a := openHosted(t, ctx, e.A, "SESSDIR-TASK-A go")
	b := openHosted(t, ctx, e.B, "SESSDIR-TASK-B go")
	assert.Eq(t, e.A, a.sess.Dir)
	assert.Eq(t, e.B, b.sess.Dir)

	// The registry (`suga ps`) lists both, each with its own directory.
	t.Run("registry records carry the session directories", func(t *testing.T) {
		recA, recB := recordOf(t, a), recordOf(t, b)
		assert.True(t, sameFile(t, e.A, recA.CWD), "A record cwd %s", recA.CWD)
		assert.True(t, sameFile(t, e.B, recB.CWD), "B record cwd %s", recB.CWD)
		assert.Eq(t, sessDirKind, recA.Kind)
		assert.Eq(t, sessDirKind, recB.Kind)
		assert.NotEq(t, recA.Slot, recB.Slot)
	})

	runAll(t, a, b)
	recA, recB := e.model.record("A"), e.model.record("B")

	t.Run("shell runs in the session directory", func(t *testing.T) {
		assert.Require(t, assert.True(t, len(recA.results) > 0 && len(recB.results) > 0))
		assert.True(t, printsDir(recA.results[0], e.A), "A pwd: %q", recA.results[0])
		assert.True(t, printsDir(recB.results[0], e.B), "B pwd: %q", recB.results[0])
		assert.False(t, printsDir(recA.results[0], e.C) || printsDir(recA.results[0], e.W))
		assert.False(t, printsDir(recB.results[0], e.C) || printsDir(recB.results[0], e.W))
	})

	t.Run("a deny rule of A only applies to A", func(t *testing.T) {
		assert.False(t, fileAt(filepath.Join(e.A, "docs", "x.md")), "denied write reached A")
		// A is asked about its inside.txt and the C write, never about docs/x.md: the
		// deny rule answers it before any question.
		askedA := a.front.asked(tools.QuestionToolApproval, "file_write")
		assert.Len(t, askedA, 2)
		for _, q := range askedA {
			assert.StrNotContains(t, strings.Join(q.Details, "\n"), "x.md")
		}
		assert.True(t, fileAt(filepath.Join(e.B, "docs", "x.md")), "the same write is allowed in B")
		assert.Len(t, b.front.asked(tools.QuestionToolApproval, "file_write"), 2, "B is asked about docs/x.md and inside.txt")
		assert.False(t, fileAt(filepath.Join(e.W, "docs", "x.md")) || fileAt(filepath.Join(e.C, "docs", "x.md")))
	})

	t.Run("the outside-directory boundary is the session directory", func(t *testing.T) {
		assert.True(t, fileAt(filepath.Join(e.A, "inside.txt")))
		assert.True(t, fileAt(filepath.Join(e.B, "inside.txt")))
		outside := a.front.asked(tools.QuestionOutsideDir, "file_write")
		assert.Require(t, assert.Len(t, outside, 1, "A: only the write under C is outside"))
		assert.True(t, printsDir(strings.Join(outside[0].Details, "\n")+outside[0].Prompt, e.C), "question names C: %v", outside[0])
		assert.True(t, fileAt(filepath.Join(e.C, "out.txt")), "the approved outside write happened")
		assert.Len(t, b.front.asked(tools.QuestionOutsideDir, "file_write"), 0, "B never leaves its directory")
	})

	t.Run("project rules come from the session directory", func(t *testing.T) {
		assert.StrContains(t, recA.first, "RULE-MARK-A")
		assert.StrNotContains(t, recA.first, "RULE-MARK-B")
		assert.StrNotContains(t, recA.first, "RULE-MARK-C")
		assert.StrContains(t, recB.first, "RULE-MARK-B")
		assert.StrNotContains(t, recB.first, "RULE-MARK-A")
		assert.StrNotContains(t, recB.first, "RULE-MARK-C")
	})

	t.Run("agent definitions of A are dispatchable in A only", func(t *testing.T) {
		assert.Contains(t, recA.agents, "a-only")
		assert.NotContains(t, recB.agents, "a-only")
	})

	t.Run("hook process directory and event cwd are the session directory", func(t *testing.T) {
		procA, eventA := e.hookDirs(t, a.host.ID())
		procB, eventB := e.hookDirs(t, b.host.ID())
		assert.True(t, sameFile(t, e.A, procA), "A hook process cwd %s", procA)
		assert.True(t, sameFile(t, e.A, eventA), "A hook event cwd %s", eventA)
		assert.True(t, sameFile(t, e.B, procB), "B hook process cwd %s", procB)
		assert.True(t, sameFile(t, e.B, eventB), "B hook event cwd %s", eventB)
	})
}

// TestSessionDirEmpty: without a session directory nothing changes: the tools
// work in the configured workspace, the rules and approval rules come from the
// process directory, and the record, the hook and the gate use the process
// directory. The configured workspace is not C, so the two cannot be mixed up.
func TestSessionDirEmpty(t *testing.T) {
	e := newSessDirEnv(t)
	e.model.steps["N"] = sessDirScript(e.W, "")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	n := openHosted(t, ctx, "", "SESSDIR-TASK-N go")
	assert.Eq(t, "", n.sess.Dir)
	rec := recordOf(t, n)
	assert.True(t, sameFile(t, e.C, rec.CWD), "record cwd %s", rec.CWD)

	runAll(t, n)
	got := e.model.record("N")
	assert.Require(t, assert.True(t, len(got.results) > 0))
	assert.True(t, printsDir(got.results[0], e.W), "shell runs in the configured workspace: %q", got.results[0])
	assert.True(t, fileAt(filepath.Join(e.W, "docs", "x.md")), "relative writes land in the configured workspace")
	assert.False(t, fileAt(filepath.Join(e.C, "docs", "x.md")))
	// The project rules come from the process directory, not the workspace.
	assert.StrContains(t, got.first, "RULE-MARK-C")
	assert.StrNotContains(t, got.first, "RULE-MARK-A")
	proc, event := e.hookDirs(t, n.host.ID())
	assert.True(t, sameFile(t, e.C, proc), "hook process cwd %s", proc)
	assert.True(t, sameFile(t, e.C, event), "hook event cwd %s", event)
	assert.NotContains(t, got.agents, "a-only")
}

package wiring

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// workerTools are the catalog tools of a worker: the read tools plus the three
// file writers and shell_exec. No web, no agent/task (a worker spawns nothing),
// no memory. The same list is the whitelist of workerDenyTools and of the judge.
var workerTools = []string{"file_read", "file_list", "file_grep", "file_find", "file_symbols", "file_refs",
	"file_write", "file_edit", "file_remove", "shell_exec"}

func workerToolSet() map[string]bool {
	set := make(map[string]bool, len(workerTools))
	for _, name := range workerTools {
		set[name] = true
	}
	return set
}

// workerHost is what a worker's approval needs from the main session. It is the
// one place that says which entry the runtime serves: chat (chat set), ACP
// (policy set) or sugasdk (neither: fallback is the host Approver).
type workerHost struct {
	chat     *chatApprover
	policy   tools.WorkerPolicy
	asker    tools.WorkerAsker
	fallback tools.Approver // sugasdk host Approver; nil = deny every Ask
	origin   *tools.ExternalOrigin
	judge    *originJudge // nil for an ACP background worker (V9)
	parent   *forkHost    // late-bound parent Runner: LatestTypedRequest
	tasks    *tasks.Manager
	// approval is the start-up tier: trust skips the external-origin layer and
	// hands non-hard dangerous deletes to the next layer, like the main chain.
	approval   tools.ApprovalMode
	translator i18n.Translator

	snapOnce sync.Once
	snap     native.Snapshotter
}

// snapshotter is the process snapshot policy, built once per runtime on first use.
func (h *workerHost) snapshotter() native.Snapshotter {
	h.snapOnce.Do(func() { h.snap = configuredSnapshotter() })
	return h.snap
}

// foldCase reports whether paths compare case-insensitively (Windows).
func foldCase() bool { return runtime.GOOS == "windows" }

// insideDir reports whether path is dir itself or below it.
func insideDir(dir, path string, fold bool) bool {
	if fold {
		dir, path = strings.ToLower(dir), strings.ToLower(path)
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveWorkerCwd validates the cwd the model gave: an existing directory
// (symlinks resolved, so a link cannot lead out) inside the workspace or inside
// a read-write added directory. Empty means the workspace itself.
func resolveWorkerCwd(workspace string, dirs *native.AddDirs, cwd string) (string, error) {
	return resolveWorkerCwdFold(workspace, dirs, cwd, foldCase())
}

func resolveWorkerCwdFold(workspace string, dirs *native.AddDirs, cwd string, fold bool) (string, error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		cwd = workspace
	}
	if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(workspace, cwd)
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", fmt.Errorf("worker cwd: %w", err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("worker cwd %q: %w", abs, err)
	}
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		return "", fmt.Errorf("worker cwd %q is not a directory", abs)
	}
	roots := append([]string{workspace}, dirs.WritePaths()...)
	for _, root := range roots {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if insideDir(root, real, fold) {
			return real, nil
		}
	}
	return "", fmt.Errorf("worker cwd %q is outside the workspace and the read-write directories", abs)
}

// workerWriteRoots are the roots a worker may write under: its cwd and the
// main session's read-write added directories.
func workerWriteRoots(cwd string, dirs *native.AddDirs) []string {
	roots := []string{cwd}
	for _, p := range dirs.WritePaths() {
		if p != cwd {
			roots = append(roots, p)
		}
	}
	return roots
}

// workerRun is the per-run state the approver reads: the child session id is
// known only after RunChild created it (OnSession).
type workerRun struct {
	mu      sync.Mutex
	session string
}

func (r *workerRun) setSession(id string) { r.mu.Lock(); r.session = id; r.mu.Unlock() }
func (r *workerRun) sessionID() string    { r.mu.Lock(); defer r.mu.Unlock(); return r.session }

// runWorker runs one worker: validates cwd, builds its Runner and runs it as a
// child with its write roots, a pausable clock and a change list.
func (s *subAgents) runWorker(ctx context.Context, req native.AgentRequest) (native.AgentReport, error) {
	if s.worker == nil {
		return native.AgentReport{Stop: "failed"}, errors.New("agent: type worker is not available")
	}
	cwd, err := resolveWorkerCwd(s.workspace, s.addDirs, req.Cwd)
	if err != nil {
		return native.AgentReport{Stop: "failed"}, err
	}
	clock := personal.NewPausableClock(nil)
	ch := newWorkerChanges(cwd)
	run := &workerRun{}
	child, used, closeChild, err := s.assembleWorker(req, cwd, clock, ch, run)
	if err != nil {
		return native.AgentReport{Stop: "failed"}, err
	}
	defer closeChild()
	var progress personal.EmitFunc
	if !req.Background {
		progress = personal.AgentProgress(ctx)
	}
	res, runErr := personal.RunChild(ctx, child, personal.ChildRequest{
		ParentSession: req.ParentSession, ParentTurn: req.ParentTurn, ParentCall: req.CallID,
		Type: req.Type, Description: req.Description, Prompt: req.Prompt, Background: req.Background,
		Timeout: s.settings.Timeout, Emit: progress,
		Clock: clock, Cwd: cwd, WriteRoots: workerWriteRoots(cwd, s.addDirs), OnSession: run.setSession,
	})
	rep := native.AgentReport{SessionID: res.SessionID, Report: res.Report, Stop: res.Stop, Steps: res.Steps,
		ToolCalls: res.ToolCalls, Usage: res.Usage, Duration: res.Duration, Tainted: res.Tainted,
		Model: used.Ref, ModelChanged: used.Changed}
	// Steers nobody took come back as text; the mailbox buffer that never
	// reached a session is added by the agent task itself (not counted here).
	for _, st := range res.Returned {
		rep.Returned = append(rep.Returned, st.Text)
	}
	ch.addReturned(len(res.Returned))
	ch.Fill(&rep)
	if req.Background && res.Tainted && req.ParentSession != "" {
		if err := markTainted(context.WithoutCancel(ctx), req.ParentSession, res.SessionID); err != nil {
			return rep, err
		}
	}
	return rep, runErr
}

// assembleWorker builds the Runner of one worker. Its approval layer is the
// workerApprover; around the approval stack sit the origin observer (external
// results feed the shared origin set), the change list and the worker
// whitelist / refusal conversion.
func (s *subAgents) assembleWorker(req native.AgentRequest, cwd string, clock *personal.PausableClock, ch *workerChanges, run *workerRun) (*personal.Runner, childModel, func(), error) {
	var used childModel
	rs, changed, err := s.childModels(req.Model)
	if err != nil {
		return nil, used, nil, err
	}
	used = childModel{Ref: rs.models.Main.Ref(), Changed: changed}
	provider, err := buildMainProviderWithEstimate(rs.models, estimateOptionsForBudget(s.budget.Tokens, s.budget.CostUSD, s.budget.Estimate, s.budget.EstimateFactor))
	if err != nil {
		return nil, used, nil, err
	}
	images, err := appconfig.ReadImageSettings()
	if err != nil {
		return nil, used, nil, err
	}
	host := s.worker
	sessionEnv := newSessionEnvProvider(false)
	env := nativeEnvWithSnapshot(cwd, s.addDirs, host.snapshotter(), s.readDeny)
	allow := workerToolSet()
	registry := tools.NewRegistry()
	for _, tool := range native.BuildTools(env, true) {
		if !allow[tool.Name()] {
			continue
		}
		if shell, ok := tool.(*native.ShellExecTool); ok {
			shell.SetExtraEnv(sessionEnv.Pairs)
		}
		registry.Register(tool)
	}
	if err := applyDisabledTools(registry); err != nil {
		return nil, used, nil, err
	}
	approver := s.newWorkerApprover(req, cwd, clock, ch, run)
	approval := tools.NewApproval(registry, approver)
	approval.SetDisabled(workerDisabledHints(registry, s.translator))
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		return nil, used, nil, err
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		return nil, used, nil, err
	}
	observer := &originObserver{inner: approval, origin: host.origin}
	counted := &changesRegistry{inner: observer, ch: ch}
	var childTools agentcore.ToolRegistry = &workerDenyTools{inner: counted, allow: allow, translator: s.translator}
	runner, err := personal.New(personal.Config{
		Repository: repo, Provider: provider, Tools: childTools,
		Model: rs.models.Main.Model, ProviderName: rs.models.Main.Provider.ID,
		ContextWindow: appconfig.ContextWindowFor(rs.models.Main),
		Price:         priceLookup(rs.models),
		Workspace:     cwd, Version: buildVersion, Mode: runMode(true),
		TaintTools: rs.taintTools, TaintOnSpill: rs.taintOnSpill,
		ImageHistoryTurns: images.HistoryTurns, ImageRequestCount: images.MaxRequestCount,
		ImageRequestBytes: images.MaxRequestBytes,
		InlineOutputBytes: inlineOutputBytes(), Spiller: personal.NewSessionSpiller(rs.sessionsDir).WithQuota(appconfig.SpillQuotaBytes()),
		SessionsDir:    rs.sessionsDir,
		MinimizeOutput: minimizeOutput(cwd), PrefetchTools: prefetchTools(registry),
		PromptBuilder:     staticPrompt(workerPrompt()),
		EnvironmentSource: func() string { return workerEnvironment(cwd, workerWriteRoots(cwd, s.addDirs)) },
		RuleSource: func() (string, string, error) {
			home, err := appconfig.ResolveSugaHome()
			if err != nil {
				return "", "", err
			}
			return personal.LoadRules(s.ruleCWD, home, s.noProjectRules, s.ruleFile)
		},
		MaxSteps: s.settings.MaxSteps, MaxRunTokens: s.settings.MaxTokens, RunTimeout: s.settings.Timeout,
		Budget: s.budget,
		// The run limit follows the pausable clock: a worker waiting for a
		// person's answer does not spend its time. No DeadlineEnv (V5): the same
		// clock would make the job-deadline hint wrong.
		Now:             clock.Now,
		OutputTexts:     resolveToolTexts(s.translator),
		Translator:      s.translator,
		MaxOutputTokens: appconfig.MaxOutputTokensFor(rs.models.Main),
	})
	if err != nil {
		_ = repo.Close()
		return nil, used, nil, err
	}
	sessionEnv.Bind(runner)
	return runner, used, func() { _ = repo.Close() }, nil
}

// workerDisabledHints: a catalog tool a worker lacks is refused with a hint.
func workerDisabledHints(registry *tools.Registry, tr i18n.Translator) map[string]string {
	if tr == nil {
		tr = i18n.Fallback()
	}
	hints := map[string]string{}
	for _, spec := range native.Catalog() {
		if _, err := registry.Get(spec.Name); err != nil {
			hints[spec.Name] = tr.T("model.worker.not_available", map[string]any{"name": spec.Name})
		}
	}
	return hints
}

// workerRefusalError is a refusal that is not a person's "no": a rule, the
// whitelist, a hard danger, or a non-chat entry that cannot ask. It still
// matches tools.ErrDenied (so the approval layer returns it instead of
// aborting the turn); workerDenyTools turns it into an ordinary error result,
// which the turn's denial limit does not count.
type workerRefusalError struct{ err error }

func (e *workerRefusalError) Error() string { return e.err.Error() }
func (e *workerRefusalError) Unwrap() error { return e.err }

// workerRefusal builds a refusal with the model-facing text msg.
func workerRefusal(msg string) error { return &workerRefusalError{err: tools.Denied(msg)} }

// workerDenyTools is the worker's whitelist and refusal conversion. It wraps
// the whole stack, so a name outside workerTools never reaches the approver,
// and a workerRefusal becomes a plain error result. A person's refusal
// (tools.Denied) passes through and counts toward the denial limit.
type workerDenyTools struct {
	inner interface {
		agentcore.ToolRegistry
		tools.Lookup
	}
	allow      map[string]bool
	translator i18n.Translator
}

func (w *workerDenyTools) ListTools(ctx context.Context) ([]agentcore.ToolSchema, error) {
	return w.inner.ListTools(ctx)
}

func (w *workerDenyTools) Get(name string) (agentcore.Tool, error) { return w.inner.Get(name) }

func (w *workerDenyTools) ExecuteTool(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	if !w.allow[call.Name] {
		return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, IsError: true,
			Content: workerText(w.translator, "model.worker.not_available", map[string]any{"name": call.Name})}, nil
	}
	res, err := w.inner.ExecuteTool(ctx, call)
	var refusal *workerRefusalError
	if err != nil && errors.As(err, &refusal) {
		return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, IsError: true, Content: refusal.Error()}, nil
	}
	return res, err
}

// workerText renders a model-facing worker text (nil translator: the fallback).
func workerText(tr i18n.Translator, key string, args map[string]any) string {
	if tr == nil {
		tr = i18n.Fallback()
	}
	return tr.T(key, args)
}

// workerPrompt is the system prompt of every worker (one per process). The
// marker "suga worker sub-agent" lets a fake model recognise it.
func workerPrompt() string {
	var b strings.Builder
	b.WriteString("You are a suga worker sub-agent: another agent handed you one change to make. Do it with your file and shell tools inside your workspace root, then answer with a short report for that agent; nobody else reads it.\n\n")
	b.WriteString("# Working conventions\n")
	b.WriteString("- Stay inside the task and your workspace root; other workers may be working elsewhere, never touch files outside your task.\n")
	b.WriteString("- Prefer file_edit for small changes and file_remove (recoverable) over rm. Run the narrowest check that proves the change (a focused test or build).\n")
	b.WriteString("- Some calls need a person's approval. A refused call stays refused: do not retry it or work around it; say in the report what was refused and why it was needed.\n")
	b.WriteString("- You cannot browse the web or start other agents. When the task needs that, say so in the report.\n")
	b.WriteString("- Your final answer is the report: what you changed (files), what you ran and its result, what is left. Keep it under about 3000 characters.\n")
	b.WriteString("- Answer in the language of the task.\n")
	return strings.TrimRight(b.String(), "\n")
}

// workerEnvironment is a worker's environment section.
func workerEnvironment(cwd string, roots []string) string {
	var b strings.Builder
	b.WriteString("# Environment\n")
	fmt.Fprintf(&b, "- OS: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "- Workspace root (file tools and shell start here): %s\n", cwd)
	if len(roots) > 1 {
		b.WriteString("- Other directories you may write to:\n")
		for _, r := range roots[1:] {
			fmt.Fprintf(&b, "  - %s\n", r)
		}
	}
	b.WriteString("- Sub-agent type: worker; it may write files and run commands, judged by the main session's approval rules.")
	return b.String()
}

// denyAllApprover is the placeholder approval layer of a worker in the first
// step of T5b: every call is refused, so nothing a worker does can run before
// workerApprover (worker_judge.go) judges calls. It deliberately does not reuse
// the read-only snapshot approver.
type denyAllApprover struct{}

func (denyAllApprover) Decide(_ context.Context, call agentcore.ToolCall, _ agentcore.Tool) error {
	return workerRefusal("worker approval is not available: " + call.Name)
}

// newWorkerApprover is the worker's approval layer.
func (s *subAgents) newWorkerApprover(_ native.AgentRequest, _ string, _ *personal.PausableClock, _ *workerChanges, _ *workerRun) tools.Approver {
	return denyAllApprover{}
}

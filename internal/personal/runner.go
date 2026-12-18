package personal

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

func New(cfg Config) (*Runner, error) {
	if cfg.Repository == nil || cfg.Provider == nil {
		return nil, fmt.Errorf("personal runner requires repository and provider")
	}
	// Observation wraps the provider and tools once here, so every model call
	// (including later compaction calls) and tool call emits events.
	if cfg.Plans != nil {
		cfg.Plans.bind(cfg.Repository)
	}
	if cfg.Ledger != nil {
		cfg.Ledger.bind(cfg.Repository)
		// The running conversation's rewound turns stay out of its recall and
		// search; the lookup reads the records on every call (no cache).
		cfg.Ledger.bindMasked(func(ctx context.Context, sid string) (store.SeqRanges, error) {
			return maskedRangesOf(ctx, cfg.Repository, sid)
		})
	}
	rec := &recorder{sink: cfg.Repository, price: cfg.Price, judged: newJudgedMemory(),
		taint:  newTaintMarker(cfg.Repository, cfg.TaintTools, cfg.TaintOnSpill),
		prefix: newPrefixTracker(), workspace: cfg.Workspace, vision: cfg.Vision,
		forkReuse: func() string {
			if cfg.ForkSeed != nil {
				return cfg.ForkSeed.Reuse
			}
			return ""
		}(),
		forkReuseNote: func() string {
			if cfg.ForkSeed != nil {
				return cfg.ForkSeed.ReuseNote
			}
			return ""
		}(),
		forkReuseWritten: make(map[string]bool)}
	cfg.Provider = rec.observeProvider(cfg.Provider, cfg.ProviderName, cfg.Model)
	if cfg.Tools != nil {
		// Stack: observe -> output -> (visibility -> approval -> base). The
		// output layer sits inside observe so tool events see the shortened
		// result and its OutputInfo.
		cfg.Tools = rec.observeTools(tools.NewOutput(cfg.Tools, tools.OutputConfig{
			InlineBytes: cfg.InlineOutputBytes, Spiller: cfg.Spiller, Sanitize: redact.Secrets,
			Minimize: cfg.MinimizeOutput, Texts: cfg.OutputTexts,
		}))
	}
	if cfg.CompactProvider != nil {
		cfg.CompactProvider = rec.observeProvider(cfg.CompactProvider, cfg.CompactProvider.Name(), cfg.CompactModel)
	}
	// The scenario providers emit model events too (usage and pricing), like
	// the compact one.
	if cfg.IdleProvider != nil {
		cfg.IdleProvider = rec.observeProvider(cfg.IdleProvider, cfg.IdleProvider.Name(), cfg.IdleModel)
	}
	if cfg.HandoffProvider != nil {
		cfg.HandoffProvider = rec.observeProvider(cfg.HandoffProvider, cfg.HandoffProvider.Name(), cfg.HandoffModel)
	}
	// The admit ledger reads a tool's Meta after the approval layer resolved the
	// tool (personal.AdmitApprovedCall), so it needs no lookup of its own here.
	runner := &Runner{cfg: cfg,
		steers: make(map[string]*steerInbox), rec: rec}
	runner.deadline = newDeadlineState(cfg.DeadlineEnv, runner.clock())
	runner.deadline.tr = cfg.Translator
	runner.bindVisibility()
	return runner, nil
}

// Run executes one new turn (run_id == turn_id) of the session. A turn that
// yielded for input is finished as INPUT_REQUIRED and is not resumed in place:
// the caller's next prompt is simply a new turn that sees it as history.
func (r *Runner) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if r == nil {
		return RunResult{}, fmt.Errorf("personal runner is nil")
	}
	if req.SessionID == "" && strings.TrimSpace(req.Prompt) == "" {
		return RunResult{}, fmt.Errorf("prompt is required to create a session")
	}
	model, err := r.findSession(ctx, req)
	if err != nil {
		return RunResult{}, err
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return RunResult{}, fmt.Errorf("prompt is required for a new turn")
	}
	// Session single flight (design D5): another Run or a :compact of this
	// session in this process finishes first, an idle consolidation is
	// preempted. Then re-read the session the previous holder may have changed.
	release, err := r.gate(model.ID).Acquire(ctx)
	if err != nil {
		return r.withSessionUsage(ctx, model.ID, RunResult{SessionID: model.ID}), err
	}
	defer release()
	fresh, err := r.LoadSession(ctx, model.ID)
	if err != nil {
		return r.withSessionUsage(ctx, model.ID, RunResult{SessionID: model.ID}), err
	}
	model = fresh
	if model.Status == store.SessionArchived {
		return r.withSessionUsage(ctx, model.ID, RunResult{SessionID: model.ID}), fmt.Errorf("session %q is not ready for a new turn: %s", model.ID, model.Status)
	}
	heldByChat := HeldIn(ctx, model.ID)
	// lockHeld: this process holds the session's cross-process lock, so no other
	// live process can be inside a turn of it. Either chat holds it for its whole
	// lifetime (AcquireHold, credential in ctx) or the turn takes it just below (recovery.go).
	lockHeld := r.cfg.LockRoot != "" && heldByChat
	if r.cfg.LockRoot != "" && !heldByChat {
		lock, err := process.AcquireSessionLockContext(ctx, r.cfg.LockRoot, model.ID, sessionLockWait)
		if err != nil {
			return r.withSessionUsage(ctx, model.ID, RunResult{SessionID: model.ID}), err
		}
		defer lock.Close()
		lockHeld = true
	}
	// A session left running by a process that died mid-turn is taken back to
	// open when nothing live can be running it; a running status this process
	// cannot disprove is still refused (recovery.go).
	if model.Status == store.SessionRunning {
		if model, err = r.recoverStaleSession(ctx, model, lockHeld, req.Emit); err != nil {
			return r.withSessionUsage(ctx, model.ID, RunResult{SessionID: model.ID}), err
		}
	}
	if model.Status == store.SessionRunning {
		return r.withSessionUsage(ctx, model.ID, RunResult{SessionID: model.ID}), fmt.Errorf("session %q is not ready for a new turn: %s", model.ID, model.Status)
	}
	transcript := r.openTranscript(model.ID)
	if transcript != nil {
		defer func() {
			if err := transcript.Close(); err != nil {
				slog.Warn("close personal transcript", "session_id", model.ID, "err", err)
			}
		}()
		appendTurnInput(transcript, model.ID, req)
	}

	// run_id == turn_id: the store's agentcore adapter keys run state and
	// messages by turn id, and the turn row must exist before the runtime saves.
	turnID := newTurnID()
	turnStart := time.Now()
	ctx = withObserveScope(ctx, model.ID, turnID)
	// Records written while this turn runs carry session_id and turn_id, so a
	// log line can be lined up with `suga trace` (see logscope.go).
	ctx = withTurnLogger(ctx, model.ID, turnID)
	ctx = context.WithValue(ctx, turnInputKey{}, turnInput{chars: len(req.Prompt), injected: req.Injected})
	// The automatic-reply depth of this turn (design session_message D3): the
	// session_message tool reads it and sends h+1.
	ctx = WithTurnHops(ctx, req.Hops)
	// The person's request of this turn, for layers that judge a call against it.
	ctx = r.withTurnRequest(ctx, model.ID, req)
	// Refused tool calls are counted per turn in ctx (see denial.go).
	ctx, denials := withTurnDenials(ctx)
	// The run-scoped usage is counted at the observe layer and published after
	// every model call (design D8).
	meter := r.newRunUsageMeter(ctx, model.ID, turnID, req.Emit)
	ctx = withRunUsage(ctx, meter)
	result := RunResult{SessionID: model.ID, TurnID: turnID, RunID: turnID}
	history, err := r.loadHistory(ctx, model.ID)
	if err != nil {
		return r.withSessionUsage(ctx, model.ID, result), err
	}
	// The segment in effect comes from the adopted records only (never from
	// meta, which a failed turn's mid-turn break may already have moved).
	r.resolveSegment(&history, model.Meta)
	// Rules/append prompt/environment changed inside the segment (or the
	// memory index is still missing): this turn appends a context update.
	update, err := r.contextUpdate(ctx, model.ID, history.eff)
	if err != nil {
		return r.withSessionUsage(ctx, model.ID, result), err
	}

	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		agentID = "suga"
	}
	// The turn row is inserted here (run_id == turn_id); a generated id that is
	// already taken is replaced by a fresh one, and the turn-scoped values built
	// above are derived again from the id actually stored.
	storedTurnID, err := r.createTurn(ctx, model.ID, turnID)
	if err != nil {
		return r.withSessionUsage(ctx, model.ID, result), fmt.Errorf("create turn: %w", err)
	}
	if storedTurnID != turnID {
		turnID = storedTurnID
		result.TurnID, result.RunID = turnID, turnID
		ctx = withObserveScope(ctx, model.ID, turnID)
		ctx = withTurnLogger(ctx, model.ID, turnID)
		meter = r.newRunUsageMeter(ctx, model.ID, turnID, req.Emit)
		ctx = withRunUsage(ctx, meter)
	}
	// The admit ledger target of this turn: the approval layer's approved-call
	// callback (wiring) writes through it after the decision and before the call
	// runs. Set once the turn id is final.
	if !r.withoutAdmitLedger {
		ctx = withAdmitScope(ctx, r.cfg.Repository, model.ID, turnID)
	}
	// Sub-agents of this session count their usage in this run (usage.go). The
	// meter is activated last, so it is the one the turn is stored under.
	defer activateMeter(model.ID, meter)()
	// Collect this turn's per-call usage (the session total comes from model events).
	usage := &usageCollector{cost: func(u agentcore.Usage) float64 {
		return costOf(r.cfg.Price, r.cfg.ProviderName, r.cfg.Model, u)
	}}
	// Keep session metadata aligned with the provider selected for this turn.
	metaPatch := map[string]any{"model": r.cfg.Model, "provider": r.cfg.ProviderName}
	if r.cfg.Version != "" {
		metaPatch[metaSugaVersion] = r.cfg.Version
	}
	if err := r.cfg.Repository.PatchSessionMeta(ctx, model.ID, metaPatch); err != nil {
		return r.finish(ctx, model, result, turnStart, usage, nil, err, req.Emit)
	}
	// Re-read so the prompt builder and the status write see the patched,
	// current metadata (including usage written by another process).
	model, err = r.markRunning(ctx, model.ID, turnID)
	if err != nil {
		return r.finish(ctx, model, result, turnStart, usage, nil, err, req.Emit)
	}
	// A resumed session: the previous process kept the last request fingerprint,
	// so this turn's first call can tell a continuation from a rewritten prefix
	// (prefix.go, attr prefix_resume).
	r.rec.prefix.seed(model.ID, prefixPrintFromMeta(model.Meta))
	// The update is an entry of this turn written before the turn's user
	// message, so it is adopted with the turn and replayed at the same place
	// (a ctxItem: stable position, a cut candidate, never in state.Messages).
	if update != nil {
		item, err := r.writeContextUpdate(ctx, model.ID, turnID, update)
		if err != nil {
			return r.finish(ctx, model, result, turnStart, usage, nil, err, req.Emit)
		}
		history.items = append(history.items, item)
		update.applyTo(history.eff)
	}
	// Undo notices are persisted after history loading has finished. This keeps
	// an interrupted turn's replay ahead of the fact that the user rolled back
	// its file changes, and avoids opening a turn merely to deliver the notice.
	if item, ok, err := r.injectUndoNotice(ctx, model.ID, turnID); err != nil {
		return r.finish(ctx, model, result, turnStart, usage, nil, err, req.Emit)
	} else if ok {
		history.items = append(history.items, item)
	}
	// Messages no person typed that ride with the person's prompt are entries of
	// this turn written before the prompt's own message (like the undo notice).
	if !req.Injected {
		items, err := r.injectPreMessages(ctx, model.ID, turnID, req.PreInjected)
		if err != nil {
			return r.finish(ctx, model, result, turnStart, usage, nil, err, req.Emit)
		}
		history.items = append(history.items, items...)
	}
	// What this turn starts with (D9); best-effort like every event.
	// A session whose first turn runs on changed protected settings records it
	// once, next to the turn context it belongs to.
	r.recordProtectedNotice(ctx, model.ID)
	r.recordTurnContext(ctx, model, history.segment, history.eff)
	if err := emit(ctx, req.Emit, Event{Kind: "run_started", SessionID: result.SessionID, TurnID: result.TurnID, RunID: result.RunID}); err != nil {
		return r.finish(ctx, model, result, turnStart, usage, nil, err, req.Emit)
	}

	// calls numbers this turn's model calls from 1 (modelCallHook counts each
	// request before it is sent); a call's text_delta, reasoning_delta and
	// message_stop events share MessageID <turnID>-<n>. Counting requests rather
	// than message_stop events matters: a provider sends no message_stop for a
	// call that only thought and then asked for a tool, and the next call must
	// still get a new ID. A retry stays inside one request, so it keeps the ID.
	calls := &modelCallHook{}
	stream := func(ctx context.Context, update agentcore.StreamEvent) error {
		ev := Event{
			Kind:      string(update.Kind),
			SessionID: result.SessionID,
			TurnID:    result.TurnID,
			RunID:     result.RunID,
			Text:      update.Delta,
			Retry:     retryInfoOf(update),
		}
		switch update.Kind {
		case agentcore.StreamEventTextDelta, agentcore.StreamEventReasoningDelta, agentcore.StreamEventMessageStop:
			ev.MessageID = fmt.Sprintf("%s-%d", result.TurnID, calls.current())
		}
		return emit(ctx, req.Emit, ev)
	}
	// update_plan reaches the caller through this turn's Emit callback.
	ctx = withPlanEmitter(ctx, func(ctx context.Context, plan native.Plan) error {
		return emit(ctx, req.Emit, Event{Kind: "plan", SessionID: result.SessionID, TurnID: result.TurnID, RunID: result.RunID, Plan: &plan})
	})
	// So does a sub-agent's progress (AgentProgress; subagent.go).
	if req.Emit != nil {
		ctx = context.WithValue(ctx, agentEmitKey{}, EmitFunc(func(ctx context.Context, e Event) error {
			e.SessionID, e.TurnID, e.RunID = result.SessionID, result.TurnID, result.RunID
			return emit(ctx, req.Emit, e)
		}))
	}
	var storage agentcore.Storage = r.cfg.Repository.AgentStorage().WithSessionsDir(r.cfg.SessionsDir)
	if req.Injected {
		// Persist the existing "not typed by a person" marker on the turn's
		// request, so a later handoff package can tell it apart (D4).
		storage = &injectedStorage{Storage: storage}
	}
	promptBuilder := stablePromptBuilder{base: r.cfg.PromptBuilder}
	// The hook context (req.SystemContext) is a user message of this turn; the
	// ephemeral context (req.EphemeralContext) is not stored at all.
	contextBuilder := r.newContextBuilder(model.ID, turnID, history, promptBuilder, usage, req.SystemContext)
	contextBuilder.ephemeral = req.EphemeralContext
	// Fold events already recorded in this segment (an earlier turn's builder),
	// and whether the size trigger already turned folding on for it.
	contextBuilder.foldBase = metaCount(model.Meta[metaFoldBoundary])
	contextBuilder.foldActive = metaBool(model.Meta[metaFoldActive])
	// The session's steering inbox is open from here to the end of the turn
	// (design N7): every early return above happens before this point, so a Steer
	// arriving earlier is not accepted and becomes the caller's next turn. finish
	// closes it (the defer is only the safety net for a panic). The builder takes
	// the pending steers before every non-wrap-up request and reports them.
	inbox := r.openSteerInbox(model.ID, turnID)
	defer r.dropSteerInbox(model.ID, inbox)
	contextBuilder.steers, contextBuilder.emit = inbox, req.Emit
	ctx = withSteerInbox(ctx, inbox)
	// The sink of this turn's task notices: finish puts them back into the task
	// manager when the turn ends cancelled or failed (issue suga-o26e).
	notices := &turnNotices{}
	contextBuilder.notices = notices
	ctx = withTurnNotices(ctx, notices)
	runtimeHooks := r.turnHooks(usage, meter, denials, req.Emit, result, req.Prompt)
	// The model request counter of this turn's MessageIDs (see calls above).
	runtimeHooks = append(runtimeHooks, calls)
	runtime := agentcore.New(agentcore.Config{
		Provider:        r.cfg.Provider,
		Storage:         storage,
		Tools:           r.cfg.Tools,
		PromptBuilder:   promptBuilder,
		ContextBuilder:  contextBuilder,
		Hooks:           runtimeHooks,
		MaxSteps:        r.cfg.MaxSteps,
		MaxOutputTokens: r.cfg.MaxOutputTokens,
		MaxStepsWrapUp:  maxStepsWrapUp(r.cfg.MaxSteps),
		// Refused calls become tool results; aborted approvals end the turn.
		ToolExecutionPolicy: abortingToolPolicy{},
		PrefetchTools:       r.cfg.PrefetchTools,
		ResolveToolName:     r.resolveToolName,
	})
	coreResult, runErr := runtime.Run(ctx, agentcore.RunInput{
		RunID:       result.RunID,
		AgentID:     agentID,
		Instruction: req.Prompt,
		Images:      req.Images,
		ResumeMode:  agentcore.ResumeAuto,
		Stream:      stream,
	})
	if transcript != nil {
		appendTurnOutput(context.WithoutCancel(ctx), transcript, storage, model.ID, result.RunID, coreResult)
	}
	r.observeForkTurnEnd(model.ID, result.TurnID, coreResult, runErr)
	return r.finish(ctx, model, result, turnStart, usage, coreResult, runErr, req.Emit)
}

// turnHooks assembles the runtime hooks of one turn. The collector goes first
// so a later hook short-circuiting the chain cannot hide a model call from the
// usage total. The denial limit hook ends the turn before the next model call
// once DenialLimit refusals accumulated.
func (r *Runner) turnHooks(usage *usageCollector, meter *runUsageMeter, denials *turnDenials, sink EmitFunc, result RunResult, prompt string) []agentcore.Hook {
	var hooks []agentcore.Hook
	if r.cfg.ForkSeed != nil {
		hooks = append(hooks, forkHeadHook{seed: r.cfg.ForkSeed, prompt: prompt, maxInput: r.forkThreshold(), instruction: forkTranslate(r.cfg.Translator, "model.fork.wrapup_context")})
	}
	hooks = append(hooks, usage)
	if r.cfg.Budget.enabled() {
		settings := r.cfg.Budget.normalized()
		var priceAvailable bool
		if r.cfg.Price != nil {
			_, priceAvailable = r.cfg.Price(r.cfg.ProviderName, r.cfg.Model)
		}
		budget := &budgetHook{settings: settings, meter: meter, usage: usage, priceAvailable: priceAvailable,
			sessionID: result.SessionID, turnID: result.TurnID, tr: r.cfg.Translator}
		budget.onBudget = func(ctx context.Context, snapshot BudgetSnapshot, reason string) {
			r.rec.record(ctx, budgetEvent(result.SessionID, result.TurnID, "exceeded", snapshot, reason))
			if err := emit(ctx, sink, Event{Kind: "budget", SessionID: result.SessionID, TurnID: result.TurnID, RunID: result.RunID, Budget: &snapshot}); err != nil {
				turnLogger(ctx).Warn("emit budget event", "err", err)
			}
		}
		budget.onWarning = func(ctx context.Context, message string) {
			snapshot := meter.budgetSnapshot()
			r.rec.record(ctx, budgetWarningEvent(result.SessionID, result.TurnID, snapshot, message))
			if err := emit(ctx, sink, Event{Kind: "budget", SessionID: result.SessionID, TurnID: result.TurnID, RunID: result.RunID, Text: message, Budget: &snapshot}); err != nil {
				turnLogger(ctx).Warn("emit budget warning", "err", err)
			}
		}
		hooks = append(hooks, budget)
	}
	hooks = append(hooks, denialLimitHook{denials: denials, usage: usage},
		forkStepHook{tracker: r.rec.prefix, model: func() string { _, m, _, _ := r.ModelSettings(); return m }}, prefixHook{tracker: r.rec.prefix})
	// The deadline hint goes after the prefix tracker so its transient message
	// stays out of the recorded request fingerprint; see deadline.go for the
	// message, its frozen per-turn text and its stable position.
	hooks = append(hooks, &deadlineHook{state: r.deadline, turnAt: -1})
	hooks = append(hooks, r.cfg.Hooks...)
	if r.cfg.MaxRunTokens > 0 || r.cfg.RunTimeout > 0 {
		limits := limitHook{maxTokens: r.cfg.MaxRunTokens, now: r.clock()}
		if r.cfg.RunTimeout > 0 {
			limits.deadline = limits.now().Add(r.cfg.RunTimeout)
		}
		hooks = append(hooks, limits)
	}
	if sink != nil {
		hooks = append(hooks, toolEventHook{sink: sink, sessionID: result.SessionID, turnID: result.TurnID,
			runID: result.RunID, workspace: r.cfg.Workspace, diffPreview: r.cfg.DiffPreview})
	}
	// The loop guard goes last so its remark (appended to the repeated call's
	// result event below) stays out of the tool_result line chat and the other
	// callers show; AfterTool mutations persist into the stored message.
	if r.cfg.LoopGuard {
		hooks = append(hooks, &loopGuardHook{sink: sink, sessionID: result.SessionID, turnID: result.TurnID,
			runID: result.RunID, record: r.rec.record,
			counts: map[string]int{}, hints: map[string]int{}})
	}
	// The handoff reuse of a segment break continues the last main-loop request as
	// it was sent (segment_handoff_reuse.go), so it is kept after every hook that
	// may still change the request.
	hooks = append(hooks, handoffRequestHook{tracker: r.rec.prefix})
	return hooks
}

// metaSugaVersion is the session meta key of the suga version that last ran
// a turn of it.
const metaSugaVersion = "suga_version"

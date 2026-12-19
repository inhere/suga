// Package wiring assembles the personal runner (provider, tools, store, rules)
// shared by the CLI and ACP front ends.
package wiring

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	gkconfig "github.com/gookit/config/v2"
	"github.com/inhere/suga/internal/adddir"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// Open assembles one runtime.
func Open(ctx context.Context, opts Options) (*Runtime, error) {
	translator := opts.Translator
	language := opts.language
	if translator == nil {
		var err error
		translator, language, err = assembleTranslator()
		if err != nil {
			return nil, err
		}
	}
	if err := validateExtraToolNames(opts.ExtraTools); err != nil {
		return nil, err
	}
	// tools.read_deny: validated at startup (a bad glob fails here), then handed
	// to every native tool set this runtime builds, the sub-agents' included.
	readDeny, err := appconfig.LoadReadDeny(opts.ReadDeny)
	if err != nil {
		return nil, err
	}
	workspace, ruleCWD, allowWrite, servers := opts.Workspace, opts.RuleCWD, opts.AllowWrite, opts.Servers
	// The protected settings of the config file are compared with the snapshot the
	// user last confirmed, once per process (protected.go).
	protectedState := protectedCheck(opts)
	approval := approvalPolicy{}
	if opts.approvalPolicy != nil {
		approval = *opts.approvalPolicy
	} else {
		var policyErr error
		approval, policyErr = compileACPApprovalPolicy(workspace, opts.ReadOnly || opts.MemoryReadOnly, opts.ApprovalMode)
		if policyErr != nil {
			return nil, policyErr
		}
	}
	approvalSnapshot := opts.approvalSnapshot
	if approvalSnapshot == nil {
		approvalSnapshot = func() approvalPolicy { return cloneApprovalPolicy(approval) }
	}
	// The session's additional directories (--add-dir): the tools read the set at
	// every call, so the requested ones are published here already (a new
	// session's first segment lists them) and ApplyAddDirs merges the session's
	// own ones in once it is open. A read-only run exposes the read-only view.
	dirs := opts.sessionDirs
	if dirs == nil {
		dirs = native.NewAddDirs()
	}
	dirs.Set(nativeAddDirs(adddir.Effective(opts.AddDirs, opts.ReadOnly)))
	opts.sessionDirs = dirs
	rs, err := loadRuntimeSettings(workspace, opts.Model, opts.Thinking, opts.ProjectMemoryKey)
	if err != nil {
		return nil, err
	}
	modelOptions, modelSpecs, err := configuredModelOptions(opts.Model)
	if err != nil {
		return nil, err
	}
	// Project rules are one file per level, named by rules.file; a bad name is a
	// startup error rather than a silently skipped rule file.
	ruleFile, err := appconfig.ReadRuleFileName()
	if err != nil {
		return nil, err
	}
	// Step limit of one main-agent turn: --max-steps > mode-specific env >
	// SUGA_MAX_STEPS > mode-specific config > legacy max_steps.
	maxSteps, err := appconfig.ReadMaxStepsFor(opts.MaxSteps, opts.ChatMode)
	if err != nil {
		return nil, err
	}
	// Output token limit of the main model's requests: --max-output-tokens >
	// SUGA_MAX_OUTPUT_TOKENS > models.<m>.max_output_tokens >
	// providers.<id>.max_output_tokens (0 = the provider's own default).
	maxOutputTokens, err := appconfig.ResolveMaxOutputTokens(opts.MaxOutputTokens, rs.models.Main)
	if err != nil {
		return nil, err
	}
	budget, err := appconfig.ReadBudgetSettings(opts.Budget)
	if err != nil {
		return nil, err
	}

	settings, taintTools, taintOnSpill := rs.models, rs.taintTools, rs.taintOnSpill
	// Host-registered taint tools join the configured ones for this runtime only
	// (a fresh slice: rs.taintTools is shared state of the resolved settings).
	taintTools = mergeTaintTools(taintTools, opts.TaintTools)
	memSetup, memPolicy, sessionsDir := rs.memSetup, rs.memPolicy, rs.sessionsDir
	// Picture limits of one request (images.*): a bad value is a startup error
	// rather than a silently missing cap.
	images, err := appconfig.ReadImageSettings()
	if err != nil {
		return nil, err
	}
	// One live vision gate per runtime: the main model builds the tool set with
	// it, and :model moves it (view_image is filtered per current model).
	visionGate := tools.NewVisionGate(appconfig.VisionFor(settings.Main))
	provider, err := buildMainProviderWithEstimate(settings, estimateOptionsForBudget(budget.Tokens, budget.CostUSD, budget.Estimate, budget.EstimateFactor))
	if err != nil {
		return nil, err
	}
	contextWindow := appconfig.ContextWindowFor(settings.Main)
	// A bad proxy is a startup error rather than a silently missing web_fetch.
	if err := validateNetworkProxy(); err != nil {
		return nil, err
	}
	snapshotter := configuredSnapshotter()
	// The variables every subprocess of the session gets (its session, short name
	// and turn): filled at build time, bound to the runner below.
	sessionEnv := newSessionEnvProvider(opts.NoSessionEnv)
	var capabilities defaultCapabilities
	if opts.CLIMode {
		capabilities, err = buildPersonalCLICapabilitiesWithExtras(ctx, workspace, dirs, allowWrite, servers, snapshotter, opts.ExtraTools, readDeny)
	} else {
		capabilities, err = buildPersonalCapabilitiesWithExtras(ctx, workspace, dirs, allowWrite, servers, snapshotter, opts.ExtraTools, readDeny)
	}
	if err != nil {
		return nil, err
	}
	// Bind view_image to the runtime's gate: the tool was built from the startup
	// model, the gate follows every later :model switch. file_read reads pictures
	// through the same instance, so it follows the gate too.
	if t, err := capabilities.Registry.Get("view_image"); err == nil {
		if img, ok := t.(*native.ViewImageTool); ok {
			img.SetVision(visionGate)
			bindFileReadImage(capabilities.Registry, img)
		}
	}
	// Every command the session runs sees its session and turn in the environment
	// (read at each call, so a sub-agent's session and an ACP session switch are
	// followed).
	if t, err := capabilities.Registry.Get("shell_exec"); err == nil {
		if shell, ok := t.(*native.ShellExecTool); ok {
			shell.SetExtraEnv(sessionEnv.Pairs)
		}
	}
	preferredTools, err := ResolvePreferredTools(capabilities.Registry, servers)
	if err != nil {
		_ = capabilities.Close()
		return nil, err
	}
	// The preferred snapshot is captured after MCP registration. It is passed
	// into the environment source rather than rebuilt by run/chat/ACP, so all
	// entry points describe the same runtime facts.
	opts.PreferredTools = append([]PreferredToolStatus(nil), preferredTools...)
	// preferredNames holds the names the environment section listed last;
	// preferredEnvironment is the only writer, so the rendered text and the
	// turn_context event cannot drift apart.
	preferredNames := &listedPreferredNames{}
	preferredEnvironment := newPreferredEnvironmentSource(opts, preferredNames)
	// Background tasks: shell commands in write modes (they need
	// shell_exec); sub-agents (below) in every mode, so the task tool and the
	// notices are there in read-only sessions too.
	if opts.Tasks != nil {
		if t, err := capabilities.Registry.Get("shell_exec"); err == nil && allowWrite {
			if shell, ok := t.(*native.ShellExecTool); ok {
				shell.SetTasks(opts.Tasks)
			}
		}
		capabilities.Registry.Register(native.NewTaskTool(opts.Tasks, nativeEnv(workspace, dirs, readDeny).ShellTimeoutMax))
	}
	// agent hands a task to a read-only sub-agent (every mode; agents.enabled).
	agentSettings, err := appconfig.ReadAgentSettings()
	if err != nil {
		_ = capabilities.Close()
		return nil, err
	}
	forkBind := &forkHost{}
	// forkTool is the agent tool itself (nil when agents are disabled): chat's :bg
	// starts its forks through it, so both entries refuse in the same way.
	var forkTool *native.AgentTool
	var sa *subAgents
	if agentSettings.Enabled {
		sa = &subAgents{fork: forkBind, modelSpecs: modelSpecs, workspace: workspace, ruleCWD: ruleCWD, mainModel: opts.Model, projectMemoryKey: opts.ProjectMemoryKey,
			noProjectRules: opts.NoProjectRules, ruleFile: ruleFile, settings: agentSettings, addDirs: dirs, readDeny: readDeny,
			budget: personal.BudgetSettings{Tokens: budget.Tokens, CostUSD: budget.CostUSD, Scope: budget.Scope,
				Estimate: budget.Estimate, EstimateFactor: budget.EstimateFactor, NoticeRatio: budget.NoticeRatio},
			deadlineEnv:    appconfig.ReadRunDeadlineEnv(),
			policySnapshot: approvalSnapshot, translator: translator, agentTools: opts.Agent.Tools}
		forkTool = native.NewAgentTool(sa)
		forkTool.SetModels(sortedModelRefs(modelSpecs))
		if opts.Tasks != nil {
			forkTool.SetTasks(opts.Tasks)
		}
		capabilities.Registry.Register(forkTool)
	}
	// update_plan only writes session state, so it is registered in every mode
	// (including read-only). The recorder is bound to the runner in personal.New.
	plans := personal.NewPlanRecorder()
	capabilities.Registry.Register(native.NewUpdatePlanTool(plans))
	// memory changes suga's own state too, so it is registered in every mode;
	// read-only modes keep get/search only (the tool refuses writes itself).
	// The runner and the provenance store are bound after personal.New.
	memHost := &memoryHost{}
	mem := newMemoryRuntime(memSetup, memPolicy, opts.MemoryReadOnly, wrapMemoryJudge(opts, settings, memPolicy, memHost), memHost, resolveMemoryTexts(translator))
	capabilities.Registry.Register(mem.tool)
	// session_search / recall only read the session store and the saved
	// outputs, so they are registered in every mode as well; the ledger is
	// bound to the runner's store in personal.New.
	ledger := personal.NewLedger(sessionsDir)
	capabilities.Registry.Register(native.NewSessionSearchTool(ledger))
	capabilities.Registry.Register(native.NewSessionTimelineTool(ledger))
	capabilities.Registry.Register(native.NewRecallTool(ledger, inlineOutputBytes()))
	// Skills are scanned at startup (the built-in ones are released into
	// <SUGA_HOME>/skills first); the skill tool (read-only, every mode) and the
	// prompt listing exist only when some skill was found. The registry is
	// rescanned in place while the session runs: at a new segment start (the
	// SkillsSource below), on every skill tool call and on chat's :skills, so a
	// skill installed meanwhile loads without a restart while the segment's
	// prompt listing stays frozen for the prefix cache (suga-sgq7).
	skillReg := buildDefaultSkillRegistry(workspace)
	if skillReg.Len() > 0 {
		capabilities.Registry.Register(native.NewSkillTool(skillReg, nativeEnv(workspace, dirs, readDeny).RawBytes))
	}
	// suga_manifest is read-only local data, so it is registered in every
	// mode. It reports the live registry (MCP tools included) when called.
	// resident is assigned below, once the visibility layer (deferred tools)
	// exists; the tool only reads it when it is called.
	var resident func(context.Context) ResidentReport
	capabilities.Registry.Register(NewManifestTool(func(mctx context.Context) (any, error) {
		mcpServers, err := appconfig.ReadMCPServerSettings()
		if err != nil {
			return nil, err
		}
		residentInput := ResidentReport{}
		if resident != nil {
			residentInput = resident(mctx)
		}
		return BuildManifest(ManifestInput{
			Version: buildVersion, Settings: settings, Language: language, Registry: capabilities.Registry,
			MCPServers:    append(mcpServers, servers...),
			ToolConflicts: capabilities.Conflicts(),
			Preferred:     preferredTools,
			SkillRoots:    skillRoots(workspace), Skills: skillReg,
			Context: residentInput.Context,
			Memory:  memSetup, Policy: memPolicy, Approval: refreshManifestApprovalRules(approval.RuleSource),
			ToolsApproval: manifestToolsApprovalAction(),
			InlineBytes:   rs.inlineBytes, SpillBytes: rs.spillBytes, SessionsDir: sessionsDir,
			TaintTools: taintTools, TaintOnSpill: taintOnSpill,
			NudgeRules: loadNudgeRuleFiles(workspace),
			LangRules:  loadLangRuleFiles(workspace),
		}), nil
	}))
	// Tool registry stack, outer to inner: observe (added in personal.New) ->
	// visibility -> approval -> base registry. Unloaded deferred tools are
	// answered by visibility and never reach the approver.
	// Dangerous deletes are stopped before any approver (guardDangerous).
	// The second pass of tools.disabled: the tools registered above (task, agent,
	// update_plan, memory, session_search, recall, skill, suga_manifest) must be
	// removable too.
	removeDisabledTools(capabilities.Registry, opts.Agent.Tools)
	// Text copied from a web or MCP result into a write or exec call is asked
	// about again (guardExternalOrigin); originObserver feeds it the results.
	origin := cmp.Or(opts.Worker.Origin, tools.NewExternalOrigin())
	memHost.bindOrigin(origin)
	judge, err := newOriginJudge(settings, provider, estimateOptionsForBudget(budget.Tokens, budget.CostUSD, budget.Estimate, budget.EstimateFactor))
	if err != nil {
		_ = capabilities.Close()
		return nil, err
	}
	wireWorker(opts, sa, forkTool, taskToolOf(capabilities.Registry), chatApproverOf(opts.Approver), origin, judge, allowWrite, agentSettings)
	wireDispatch(sa, forkTool, opts.Agent.Dispatch, opts.Agent.Tools, modelSpecs)
	// The write ledger (D7) sits under the approval layer; a session that never
	// started a worker has no partition, so its calls pass through untouched.
	ledgeredTools := processLedger().wrap(capabilities.Registry, "", func(context.Context) string { return workspace })
	approvalLayer := tools.NewApproval(ledgeredTools, guardExternalOrigin(guardDangerous(opts.Approver, opts.ApprovalMode), chatApproverOf(opts.Approver), origin, opts.ApprovalMode, judge))
	approvalLayer.SetDisabled(disabledToolHints(capabilities.Registry, opts))
	vis, err := newToolVisibility(capabilities.Registry, &originObserver{inner: approvalLayer, origin: origin}, contextWindow,
		preferredMCPToolNames(capabilities.Registry, preferredTools))
	if err != nil {
		_ = capabilities.Close()
		return nil, err
	}
	var toolRegistry agentcore.ToolRegistry = vis
	// resident builds the resident context report from the live sources: the
	// same environment, rules, skills and deferred-tools texts the runner puts
	// into a segment, measured by the manifest and the chat start notice. It
	// runs no memory backend command when a scope uses gofer/exec.
	resident = func(rctx context.Context) ResidentReport {
		sugaHome, _ := appconfig.ResolveSugaHome()
		rules, _, ruleStats, rerr := personal.LoadRulesDetailed(ruleCWD, sugaHome, opts.NoProjectRules, ruleFile)
		if rerr != nil {
			rules, ruleStats = "", personal.RuleStats{}
		}
		index, indexNote := residentMemoryIndex(rctx, mem)
		skillsText, _ := skillsPrompt(skillReg, readSkillPolicy())
		return NewResidentReport(ResidentContext{
			SystemPrompt:      basePrompt(),
			Environment:       environmentPrompt(opts),
			Rules:             rules,
			RuleStats:         ruleStats,
			MemoryIndex:       personal.RenderMemorySection(index),
			MemoryIndexNote:   indexNote,
			Skills:            skillsText,
			AgentPrompt:       opts.Agent.Prompt,
			AppendPrompt:      appendSystemPrompt(opts.AppendSystemPrompt),
			HostContext:       hostContextText(opts.HostContext),
			DeferredTools:     vis.PromptSection(),
			DeferredToolsNote: deferredToolsNote(rctx, vis),
		}, skillReg)
	}
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		_ = capabilities.Close()
		return nil, fmt.Errorf("resolve personal session database: %w", err)
	}
	transcriptDir := ""
	if appconfig.TranscriptsEnabled() {
		home, err := appconfig.ResolveSugaHome()
		if err != nil {
			_ = capabilities.Close()
			return nil, fmt.Errorf("resolve transcript root: %w", err)
		}
		transcriptDir = filepath.Join(home, "transcripts")
	}
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		_ = capabilities.Close()
		return nil, fmt.Errorf("resolve session process root: %w", err)
	}
	lockRoot := filepath.Join(home, "run", "locks")
	processRoot := filepath.Join(home, "run")
	// store.body_inline_bytes: a tool result body above this many bytes moves
	// to sessions/<id>/bodies.jsonl (0 keeps every body in the ledger). chat, run
	// and ACP all open the store here.
	toolBody, err := appconfig.ReadToolBodySettings()
	if err != nil {
		_ = capabilities.Close()
		return nil, err
	}
	repo, err := store.Open(dbPath, store.WithToolBodyInlineBytes(toolBody.InlineBytes))
	if err != nil {
		_ = capabilities.Close()
		return nil, err
	}
	// compact_model: summaries use that model (and its provider); unset means
	// the turn's own provider.
	var compactProvider agentcore.Provider
	compactModel := ""
	if settings.Compact != nil {
		built, err := buildProviderWithEstimate(*settings.Compact, estimateOptionsForBudget(budget.Tokens, budget.CostUSD, budget.Estimate, budget.EstimateFactor))
		if err != nil {
			_ = repo.Close()
			_ = capabilities.Close()
			return nil, fmt.Errorf("build compact model provider: %w", err)
		}
		compactProvider, compactModel = built, settings.Compact.Model
	}
	// models.idle / models.handoff: per-scenario providers of the idle
	// consolidation and the --from handoff package; unset scenarios leave nil
	// and fall back to the compact model at runtime.
	scenarioEstimate := estimateOptionsForBudget(budget.Tokens, budget.CostUSD, budget.Estimate, budget.EstimateFactor)
	idleProvider, idleModel, err := buildScenarioProvider(settings.Idle, scenarioEstimate)
	if err != nil {
		_ = repo.Close()
		_ = capabilities.Close()
		return nil, fmt.Errorf("build idle model provider: %w", err)
	}
	handoffProvider, handoffModel, err := buildScenarioProvider(settings.Handoff, scenarioEstimate)
	if err != nil {
		_ = repo.Close()
		_ = capabilities.Close()
		return nil, fmt.Errorf("build handoff model provider: %w", err)
	}
	// A nil manager must stay a nil interface (no tasks).
	var taskNotices personal.TaskNotices
	if opts.Tasks != nil {
		taskNotices = opts.Tasks
	}
	runner, err := personal.New(personal.Config{
		SessionOrigin: opts.SessionOrigin,
		Tasks:         taskNotices,
		ContextWindow: contextWindow,
		// History folding of the request view (context.fold_every/fold_keep/fold_at).
		FoldEvery:         rs.fold.Every,
		FoldKeep:          rs.fold.Keep,
		FoldAt:            rs.fold.At,
		ImageHistoryTurns: images.HistoryTurns, ImageRequestCount: images.MaxRequestCount,
		ImageRequestBytes: images.MaxRequestBytes,
		CompactProvider:   compactProvider,
		CompactModel:      compactModel,
		// The handoff package of a segment break continues the segment's own
		// prefix only when context.handoff_reuse_prefix turns it on: off by
		// default since the evaluation of design 2026-10-27 (0.5) found little
		// saving on the handoff call.
		HandoffReusePrefix: gkconfig.Bool("context.handoff_reuse_prefix", false),
		IdleProvider:       idleProvider,
		IdleModel:          idleModel,
		HandoffProvider:    handoffProvider,
		HandoffModel:       handoffModel,
		Plans:              plans,
		Ledger:             ledger,
		MemoryIndex:        mem.index,
		ProtectedNotice:    protectedNoticeCallback(protectedState),
		Workspace:          workspace,
		Version:            buildVersion,
		Mode:               runMode(allowWrite),
		ApprovalMode:       opts.ApprovalMode,
		// chat shows what a file tool changed (chat.diff): its tool_call events then
		// carry the change on disk (internal/diffview). run, ACP and stream-json keep
		// file text out of their events; ACP builds its own diff for its client.
		DiffPreview:  opts.ChatMode && appconfig.ChatDiffEnabled(),
		TaintTools:   taintTools,
		TaintOnSpill: taintOnSpill,
		Visibility:   vis,
		Price:        priceLookup(settings),
		Budget:       personal.BudgetSettings{Tokens: budget.Tokens, CostUSD: budget.CostUSD, Scope: budget.Scope, Estimate: budget.Estimate, EstimateFactor: budget.EstimateFactor, NoticeRatio: budget.NoticeRatio},
		// DeadlineEnv satisfies run.deadline_env (gofer sets GOFER_JOB_DEADLINE); empty = the transient deadline hint is off.
		DeadlineEnv: appconfig.ReadRunDeadlineEnv(),
		// Tool outputs above tools.max_output_bytes go to
		// <SUGA_HOME>/sessions/<id>/outputs/ and the session keeps a ref.
		InlineOutputBytes: inlineOutputBytes(),
		SessionsDir:       sessionsDir,
		Spiller:           personal.NewSessionSpiller(sessionsDir).WithQuota(appconfig.SpillQuotaBytes()),
		MinimizeOutput:    minimizeOutput(workspace),
		// The model-facing wording of the tool stack and of this package's
		// hooks (i18n phase 1b): zh keeps the historical text, en is the
		// English catalog entry.
		OutputTexts:   resolveToolTexts(translator),
		Translator:    translator,
		NudgeRules:    nudgeRuleSource(workspace),
		StallJudge:    newStallJudge(settings, provider, estimateOptionsForBudget(budget.Tokens, budget.CostUSD, budget.Estimate, budget.EstimateFactor)),
		PrefetchTools: prefetchTools(capabilities.Registry),
		// The loop guard is on unless tools.loop_guard says otherwise.
		LoopGuard:     gkconfig.Bool("tools.loop_guard", true),
		Repository:    repo,
		Provider:      provider,
		Model:         settings.Main.Model,
		ProviderName:  settings.Main.Provider.ID,
		Tools:         toolRegistry,
		Vision:        visionGate,
		PromptBuilder: staticPrompt(basePrompt()),
		// Environment and skills go into the segment context (design D1).
		// preferredEnvironment records the names it lists, so turn_context and
		// the prompt agree on what the turn saw.
		EnvironmentSource:        func() string { return preferredEnvironment(opts.PreferredTools) },
		SegmentEnvironmentSource: func() string { return preferredEnvironment(refreshPreferredCommands(opts.PreferredTools)) },
		PreferredToolsSource:     preferredNames.get,
		// The turn_context event records the session's added directories.
		AddDirs: func() []string { return dirs.List() },
		SkillsSource: func() string {
			return segmentSkillsPrompt(skillReg)
		},
		SkillsStats: func() personal.SkillsStats {
			_, stats := skillsPrompt(skillReg, readSkillPolicy())
			return stats
		},
		Hooks:    opts.Hooks,
		MaxSteps: maxSteps,
		// The output limit of the main model's requests: the CLI flag and the
		// environment override the configured value.
		MaxOutputTokens: maxOutputTokens,
		// The compaction knobs: context.pin_first_user, context.keep_user_words_budget, context.summary_max_tokens, context.autocompact_ratio.
		PinFirstUser: rs.compact.PinFirstUser, KeepUserWordsBudget: rs.compact.KeepUserWordsBudget, SummaryMaxTokens: rs.compact.SummaryMaxTokens,
		AutocompactRatio: rs.compact.AutocompactRatio,
		RuleSource: func() (string, string, error) {
			home, err := appconfig.ResolveSugaHome()
			if err != nil {
				return "", "", err
			}
			return personal.LoadRules(ruleCWD, home, opts.NoProjectRules, ruleFile)
		},
		AppendSystemPrompt:    appendSystemPrompt(opts.AppendSystemPrompt),
		AppendSystemPromptSet: opts.ClearAppendSystemPrompt,
		HostContextSource:     opts.HostContext,
		TranscriptDir:         transcriptDir,
		LockRoot:              lockRoot,
		ProcessRoot:           processRoot,
		OnFilesRestored:       forgetRestoredFiles(capabilities.Registry),
		AgentPrompt:           opts.Agent.Prompt, AgentMeta: opts.Agent.Meta(),
	})
	if err != nil {
		_ = repo.Close()
		_ = capabilities.Close()
		return nil, err
	}
	// The admit ledger is written by the approval layer, after a call passed the
	// decision and before the tool runs (issue suga-r72b): a call the person
	// refused, or one whose approval prompt was cancelled, never runs and gets no
	// row, so the next turn does not replay it as "state unknown". A sub-agent's
	// table holds only read-only tools, so its own approval layer records nothing.
	approvalLayer.SetOnApproved(personal.AdmitApprovedCall)
	memSetup.Bind(repo)
	memHost.bind(runner, repo)
	forkBind.bind(runner)
	sessionEnv.Bind(runner)
	// run and ACP have no chat terminal: their resident context warnings go to
	// the log once per process, so stdout and the ACP stream stay unchanged.
	if !opts.ChatMode {
		report := resident(ctx)
		for _, notice := range ContextNotices(translator, report.Context, report.Skills) {
			slog.Warn("resident context", "notice", notice)
		}
	}
	rt := &Runtime{Runner: runner, ApprovalMode: opts.ApprovalMode, Registry: capabilities.Registry, PreferredTools: preferredTools,
		Translator: translator, Language: language,
		Resident: resident,
		// :skills lists what the registry holds right now, rescanned when the
		// command runs; :context reports the same resident parts the manifest and
		// the start notice measure, plus what the visibility layer deferred (the
		// tool table leaves those out).
		Skills: func() []SkillInfo {
			skillReg.Reload()
			return SkillInfos(translator, skillReg)
		},
		ContextReport: func(rctx context.Context) ContextReport {
			deferred, loaded := 0, 0
			if vis != nil {
				deferred, loaded = vis.DeferredStats(rctx)
			}
			return BuildContextReport(resident(rctx), deferred, loaded)
		},
		approvalLayer: approvalLayer,
		StartFork:     newStartFork(runner, forkTool),
		ACPPolicy: func(call agentcore.ToolCall, tool agentcore.Tool) (action, rule, scope string, clamped, pathProtected bool) {
			target := approval.targetFor(call, tool)
			policyAction, hit, protected := approval.Decide(target, tools.MetaOf(tool))
			if hit != nil {
				rule = hit.Summary()
			}
			scope = approvalScopeKey(approval, call, tool)
			// clamped (allow downgraded for a protected path) is what trust must not
			// release; pathProtected lets ACP keep an always rule from allowing a
			// control-plane path.
			pathProtected = approvalrules.IsProtectedPath(target, approval.Workspace, approval.SugaHome, approval.RuleFiles...)
			return string(policyAction), rule, scope, protected, pathProtected
		},
		repo: repo, capabilities: capabilities, ContextWindow: contextWindow, Budget: budget,
		protectedState: protectedState,
		Thinking:       settings.Main.ThinkingLevel(), tools: toolRegistry, approval: approval,
		vision: visionGate, sessionEnv: sessionEnv,
		AddDirs: dirs, modelOptions: modelOptions, modelSpecs: modelSpecs,
		fallbacks:        append([]appconfig.ModelSpec(nil), settings.Fallbacks...),
		thinkingOverride: opts.Thinking, maxOutputOverride: opts.MaxOutputTokens}
	// The runner of chat's local commands ("!cmd"/"!!cmd"): they run like
	// shell_exec ones (same shell, workspace, environment and output rules) but
	// outside the tools and every turn - chat never asks for them (用户 2026-10-14).
	env := nativeEnv(workspace, dirs, readDeny)
	rt.local = native.NewLocalCommand(native.LocalCommandOptions{
		Workspace: workspace, Shell: env.Shell, Timeout: env.ShellTimeoutMax,
		RawBytes: env.RawBytes, InlineBytes: env.InlineBytes, Minimize: minimizeOutput(workspace),
		ExtraEnv: sessionEnv.Pairs,
	})
	// The added directories of the session being served (--add-dir): the front
	// end fills the set once the session is open (ApplyAddDirs) through this
	// handle, which chat's commands and the outside-directory question share.
	rt.sessionDirs = newSessionAddDirs(runner, dirs, opts.AddDirs, opts.ReadOnly, workspace, sessionsDir)
	// Session image refs (images/<sha256>.<ext>): view_image resolves them
	// against the session being served, which only opens later (ApplyAddDirs /
	// chat's SetupSession); the resolver hands the ref rule the live directory
	// at every call instead of the one the tool was built with. file_read shares
	// the instance, so a ref reads the same in both tools.
	if t, err := capabilities.Registry.Get("view_image"); err == nil {
		if img, ok := t.(*native.ViewImageTool); ok {
			img.SetImagesDirResolver(rt.sessionDirs.ImagesDir)
			bindFileReadImage(capabilities.Registry, img)
		}
	}
	return rt, nil
}

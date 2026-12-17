package wiring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// subAgents runs the agent tool's sub-agents (docs/design/2026-10-13-
// subagents-design.md). Each call builds a Runner of its own: its own store
// handle (a background sub-agent may outlive an ACP prompt's runtime) and
// provider (a shared llm.Pool would get its observer replaced), read-only
// tools by type, a sub-agent prompt and environment, and the agents.* limits.
type subAgents struct {
	workspace, ruleCWD string
	// readDeny is the parent's tools.read_deny list: a sub-agent's read tools
	// enforce it as well.
	readDeny native.ReadDenyList
	// projectMemoryKey is the parent session's host-pinned project memory scope
	// (Options.ProjectMemoryKey). Sub-agents get no memory tools, but their
	// runtime settings still assemble a memory setup; passing the key keeps that
	// assembly from probing the repository the workspace sits in.
	projectMemoryKey string
	// mainModel is the parent runtime's --model override ("" = the config's
	// model); sub-agents use it unless agents.model names their own or the
	// bound parent Runner reports its current model (see parentModel).
	mainModel      string
	noProjectRules bool
	ruleFile       string
	settings       appconfig.AgentSettings
	// budget is the parent's resolved budget. Child runners inspect it only
	// for foreground parent-budget enforcement; agents.max_tokens remains
	// the child's own limit.
	budget personal.BudgetSettings
	// addDirs is the parent session's additional-directory set (--add-dir): a
	// sub-agent works on the same task, so it reads the same directories.
	addDirs *native.AddDirs
	// deadlineEnv is the parent's run.deadline_env value: a sub-agent works on
	// the same job deadline (its own agents.timeout still wraps it up first
	// when it hits that sooner).
	deadlineEnv string
	// policySnapshot returns the parent's policy at child creation time. The
	// child copies it before building its approval layer, so later session-rule
	// changes cannot alter an already-created child.
	policySnapshot func() approvalPolicy
	// agentTools is the agent definition's tool whitelist (nil = none): children
	// get their usual tools intersected with it, so --agent never widens them.
	agentTools []string
	// dispatch are the agent definitions the agent tool's agent argument can
	// name (already filtered by dispatchEnv); empty = none.
	dispatch    []agentdef.Definition
	dispatchEnv dispatchEnv
	// translator is the parent's host catalog: a sub-agent request carries the
	// model-facing wording in the same language as the parent's (i18n phase
	// 1b); nil is the Chinese compatibility fallback.
	translator i18n.Translator
	// fork is the late-bound parent Runner that forks take their seed from.
	fork *forkHost
	// modelSpecs is the switchable model set (the same one as :model): the
	// agent tool's per-call model must be one of its refs.
	modelSpecs map[string]appconfig.ModelSpec
	// extraTools are registered in every child next to the whitelisted catalog
	// tools. Production leaves it empty (children only read); it is the seam
	// that lets tests give a child a write tool to prove the origin guard.
	extraTools []agentcore.Tool
	// worker is the main session's side of writable sub-agents (type worker);
	// nil when the entry or the settings do not offer them.
	worker *workerHost
}

var _ native.SubAgents = (*subAgents)(nil)

// subAgentTools are the catalog tools of each sub-agent type. recall is left
// out: it marks the session as having read external content, and a fresh
// sub-agent session has nothing of its own to recall.
var subAgentTools = map[string][]string{
	native.AgentExplore:  {"file_read", "file_list", "file_grep", "file_find", "file_symbols", "file_refs"},
	native.AgentResearch: {"file_read", "file_list", "file_grep", "file_find", "file_symbols", "file_refs", "web_fetch", "web_search"},
}

func (s *subAgents) Scope(ctx context.Context) (string, string) { return personal.CurrentTurn(ctx) }

func (s *subAgents) RunAgent(ctx context.Context, req native.AgentRequest) (native.AgentReport, error) {
	ctx = withHostedSessionOf(ctx, req.ParentSession)
	if req.Type == native.AgentWorker {
		return s.runWorker(ctx, req)
	}
	def, err := s.pickDefinition(req)
	if err != nil {
		return native.AgentReport{Stop: "failed"}, err
	}
	cwd, err := resolveSubAgentCwd(s.workspace, s.addDirs, req.Cwd, false)
	if err != nil {
		return native.AgentReport{Stop: "failed"}, err
	}
	var seed *personal.ForkSeed
	if req.Type == native.AgentFork {
		var err error
		if seed, err = forkSeedOf(req.Seed); err != nil {
			return native.AgentReport{Stop: "failed"}, err
		}
	}
	child, used, closeChild, err := s.assembleAt(req.Type, seed, req.Model, def, cwd)
	if err != nil {
		return native.AgentReport{Stop: "failed"}, err
	}
	defer closeChild()
	var progress personal.EmitFunc
	if !req.Background {
		progress = personal.AgentProgress(ctx)
	}
	// A read-only background sub-agent takes task send too (③): once its session
	// exists, the mailbox hands what it buffered to the child's inbox. It has no
	// change list, so the counts live in msgs.
	msgs := &parentMessages{tr: s.translator}
	var onSession func(string)
	if req.Background {
		onSession = func(id string) {
			msgs.bind(req.Mailbox, func(msg personal.Steer) (bool, error) { return child.SteerChild(id, msg) })
		}
	}
	res, runErr := personal.RunChild(ctx, child, personal.ChildRequest{
		ParentSession: req.ParentSession, ParentTurn: req.ParentTurn, ParentCall: req.CallID,
		Type: req.Type, Description: req.Description, Prompt: req.Prompt, Background: req.Background,
		Timeout: s.settings.Timeout, Emit: progress, Meta: forkMeta(seed), OnSession: onSession,
	})
	rep := native.AgentReport{SessionID: res.SessionID, Report: res.Report, Stop: res.Stop, Steps: res.Steps,
		ToolCalls: res.ToolCalls, Usage: res.Usage, Duration: res.Duration, Tainted: res.Tainted,
		Model: used.Ref, ModelChanged: used.Changed, Agent: def.name()}
	msgs.report(&rep)
	// Messages the sub-agent's inbox did not take before it ended come back as
	// text (D9): the read-only types had none before task send reached them.
	for _, st := range res.Returned {
		rep.Returned = append(rep.Returned, st.Text)
	}
	rep.SteersReturned += len(res.Returned)
	// Those steers went through the inbox, which msgs counted as delivered: the
	// run ended before a request carried them, so they were not delivered.
	rep.SteersDelivered = max(0, rep.SteersDelivered-len(res.Returned))
	// A background report reaches the parent through a notice or the task
	// tool, which carry no taint of their own: mark the parent here.
	if req.Background && res.Tainted && req.ParentSession != "" {
		if err := markTainted(context.WithoutCancel(ctx), req.ParentSession, res.SessionID); err != nil {
			return rep, err
		}
	}
	return rep, runErr
}

// maxParentChain bounds the climb up the ParentSession chain: a store that
// somehow holds a loop must not hang a sub-agent.
const maxParentChain = 32

// withHostedSessionOf returns ctx carrying the hosted session of a sub-agent
// run. A foreground sub-agent runs on its parent's turn ctx, which already has
// it. A background one runs on a fresh context.Background() (agentcore's task
// runner, which cannot import personal), so there is none: the hosted session
// is then the root of the ParentSession chain, the session without a parent.
// Without a parent session or a readable store, ctx is returned as it was and
// the callers fall back to recognising themselves by process.
func withHostedSessionOf(ctx context.Context, parentSession string) context.Context {
	if _, ok := personal.HostedSessionFrom(ctx); ok || parentSession == "" {
		return ctx
	}
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		slog.Warn("cannot resolve the session store for the hosted session of a sub-agent", "err", err)
		return ctx
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		slog.Warn("cannot open the session store for the hosted session of a sub-agent", "err", err)
		return ctx
	}
	defer func() { _ = repo.Close() }()
	root := parentSession
	for range maxParentChain {
		sess, err := repo.GetSession(context.WithoutCancel(ctx), root)
		if err != nil {
			if !errors.Is(err, store.ErrSessionNotFound) {
				slog.Warn("cannot read a session on the parent chain of a sub-agent", "session", root, "err", err)
			}
			break
		}
		next := store.ParentSession(sess)
		if next == "" || next == root {
			break
		}
		root = next
	}
	return personal.WithHostedSession(ctx, root)
}

// markTainted marks session as having read external content (through the
// sub-agent session by), unless it already is.
func markTainted(ctx context.Context, session, by string) error {
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		return err
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = repo.Close() }()
	_, err = repo.PatchSessionMetaIfAbsent(ctx, session, "tainted_at", map[string]any{
		"tainted_at": time.Now().UTC().Format(time.RFC3339), "tainted_by": "agent:" + by,
	})
	return err
}

// childPolicy takes a detached policy snapshot. A zero-value subAgents is kept
// useful for direct callers and older tests by falling back to the run defaults.
func (s *subAgents) childPolicy() approvalPolicy {
	policy := approvalPolicy{
		Mode:      approvalrules.ModeRun,
		Workspace: s.workspace,
		Defaults:  defaultApprovalDefaults(approvalrules.ModeRun, false, tools.ApprovalModeDefault),
	}
	if s.policySnapshot != nil {
		policy = s.policySnapshot()
	}
	if policy.Mode == "" {
		policy.Mode = approvalrules.ModeRun
	}
	if policy.Workspace == "" {
		policy.Workspace = s.workspace
	}
	if policy.Defaults.Native == "" {
		policy.Defaults = defaultApprovalDefaults(policy.Mode, false, policy.Approval)
	}
	return cloneApprovalPolicy(policy)
}

// build assembles the Runner of one sub-agent run; the func closes it.
func (s *subAgents) build(kind string) (*personal.Runner, func(), error) {
	runner, _, closeChild, err := s.assemble(kind, nil, "", nil)
	return runner, closeChild, err
}

// assemble is build with the optional fork seed; it runs in the session's
// workspace. assembleAt is the same with an explicit sub-agent workspace root
// (the validated cwd). A fork runs on the seed's model (the parent's current
// one), registers the explore whitelist, takes the seed as Config.ForkSeed and
// wraps its tools in forkDenyTools (design F3, F9).
func (s *subAgents) assemble(kind string, seed *personal.ForkSeed, perCall string, def *dispatched) (*personal.Runner, childModel, func(), error) {
	return s.assembleAt(kind, seed, perCall, def, s.workspace)
}

func (s *subAgents) assembleAt(kind string, seed *personal.ForkSeed, perCall string, def *dispatched, cwd string) (*personal.Runner, childModel, func(), error) {
	var rs runtimeSettings
	var used childModel
	var err error
	if seed != nil {
		kind = native.AgentExplore
		rs, err = loadRuntimeSettings(s.workspace, forkModel(seed), "", s.projectMemoryKey)
		if err != nil {
			return nil, used, nil, fmt.Errorf("agents.model: %w", err)
		}
		used = childModel{Ref: rs.models.Main.Ref()}
	} else if rs, used.Changed, err = s.childModels(perCall, def); err != nil {
		return nil, used, nil, err
	} else {
		used.Ref = rs.models.Main.Ref()
	}
	provider, err := buildMainProviderWithEstimate(rs.models, estimateOptionsForBudget(s.budget.Tokens, s.budget.CostUSD, s.budget.Estimate, s.budget.EstimateFactor))
	if err != nil {
		return nil, used, nil, err
	}
	images, err := appconfig.ReadImageSettings()
	if err != nil {
		return nil, used, nil, err
	}
	registry, err := s.toolRegistryAt(cwd, kind, def)
	if err != nil {
		return nil, used, nil, err
	}
	// Every tool here only reads; anything else is not there to call. The
	// parent policy still applies explicit deny/ask rules, while an ask has no
	// child terminal and therefore fails closed.
	policy := s.childPolicy()
	// A child has no terminal to ask on, so the external-origin guard runs in its
	// "nobody to ask" form: a write or exec call whose arguments copy text from a
	// web / MCP result the child itself read is refused with the source named,
	// the same rule as suga run and ACP (suga-up40). The parent's chat question
	// is not reused: a child may run in the background, and a question about its
	// call would arrive detached from what the person is looking at.
	origin := tools.NewExternalOrigin()
	approval := tools.NewApproval(registry, guardExternalOrigin(newPolicyApprover(policy), nil, origin, policy.Approval, nil))
	approval.SetDisabled(subAgentDisabledHints(registry))
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		return nil, used, nil, err
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		return nil, used, nil, err
	}
	observer := &originObserver{inner: approval, origin: origin}
	var childTools agentcore.ToolRegistry = observer
	if seed != nil {
		childTools = &forkDenyTools{inner: observer, allow: forkAllow(), translator: s.translator}
	}
	runner, err := personal.New(personal.Config{
		ForkSeed:   seed,
		Repository: repo, Provider: provider, Tools: childTools,
		Model: rs.models.Main.Model, ProviderName: rs.models.Main.Provider.ID,
		ContextWindow: appconfig.ContextWindowFor(rs.models.Main),
		Price:         priceLookup(rs.models),
		Workspace:     cwd, Version: buildVersion, Mode: runMode(false),
		TaintTools: rs.taintTools, TaintOnSpill: rs.taintOnSpill,
		ImageHistoryTurns: images.HistoryTurns, ImageRequestCount: images.MaxRequestCount,
		ImageRequestBytes: images.MaxRequestBytes,
		InlineOutputBytes: inlineOutputBytes(), Spiller: personal.NewSessionSpiller(rs.sessionsDir).WithQuota(appconfig.SpillQuotaBytes()),
		SessionsDir:    rs.sessionsDir,
		MinimizeOutput: minimizeOutput(cwd), PrefetchTools: prefetchTools(registry),
		PromptBuilder:     staticPrompt(subAgentPrompt()),
		EnvironmentSource: func() string { return subAgentEnvironment(cwd, kind) },
		RuleSource: func() (string, string, error) {
			home, err := appconfig.ResolveSugaHome()
			if err != nil {
				return "", "", err
			}
			return personal.LoadRules(s.ruleCWD, home, s.noProjectRules, s.ruleFile)
		},
		MaxSteps: s.settings.MaxSteps, MaxRunTokens: s.settings.MaxTokens, RunTimeout: s.settings.Timeout,
		Budget: s.budget,
		// The job deadline of the parent (run.deadline_env): the child tells
		// the model the remaining time per request, like the parent does.
		DeadlineEnv: s.deadlineEnv,
		// A child request carries the model-facing wording of the parent's
		// language (i18n phase 1b).
		OutputTexts: resolveToolTexts(s.translator),
		Translator:  s.translator,
		// The sub-agent model's own output limit (agents.model); 0 leaves it to
		// the provider's default.
		MaxOutputTokens: appconfig.MaxOutputTokensFor(rs.models.Main),
		// A dispatched definition: its body is the segment's agent_prompt section
		// and its name goes to this child's Meta["agent"] (nil = no definition).
		AgentPrompt: def.prompt(),
		AgentMeta:   def.meta(),
	})
	if err != nil {
		_ = repo.Close()
		return nil, used, nil, err
	}
	return runner, used, func() { _ = repo.Close() }, nil
}

// childModel is the model a sub-agent ran on: Ref is its <provider>/<model>,
// Changed is true when it differs from the default sub-agent model.
type childModel struct {
	Ref     string
	Changed bool
}

// childModels loads the runtime settings of a non-fork sub-agent. Everything
// (fallbacks, compact model) comes from the parent runtime, as with :model;
// only Main is replaced: by the per-call model, else by agents.model (a bare
// name resolves against the configured model's provider, as before), else it
// stays the parent's model. changed reports whether Main differs from the
// default sub-agent model (agents.model or the parent's). A dispatched
// definition's model sits between them: per-call > definition > agents.model >
// parent; it is looked up in the switchable set like the per-call one.
func (s *subAgents) childModels(perCall string, def *dispatched) (runtimeSettings, bool, error) {
	prefix := "agents.model"
	if perCall != "" {
		prefix = "agent model"
	}
	rs, err := loadRuntimeSettings(s.workspace, s.parentModel(), "", s.projectMemoryKey)
	if err != nil {
		return rs, false, fmt.Errorf("%s: %w", prefix, err)
	}
	def0 := rs.models.Main
	if s.settings.Model != "" {
		agentModels, err := appconfig.ReadModelSettings(s.settings.Model)
		if err != nil {
			return rs, false, fmt.Errorf("agents.model: %w", err)
		}
		def0 = agentModels.Main
	}
	chosen := def0
	if ref := def.modelRef(); ref != "" {
		spec, ok := s.modelSpecs[ref]
		if !ok {
			return rs, false, fmt.Errorf("agent definition model: %q is not configured", ref)
		}
		chosen = spec
	}
	if perCall != "" {
		// A provider alias in the per-call model resolves through switchableModelSpec,
		// the same path as :model.
		spec, ok := switchableModelSpec(s.modelSpecs, perCall)
		if !ok {
			return rs, false, fmt.Errorf("agent model: %q is not configured", perCall)
		}
		chosen = spec
	}
	rs.models.Main = chosen
	return rs, chosen.Ref() != def0.Ref(), nil
}

// parentModel is the model a sub-agent inherits when agents.model is empty:
// the parent Runner's current one, so a ":model" switch in the session moves
// the sub-agents along with it (suga-qrfe). Before the Runner is bound (or in
// tests without one) it is the runtime's --model override ("" = config).
func (s *subAgents) parentModel() string {
	if runner := s.fork.get(); runner != nil {
		if provider, model := runner.ProviderName(), runner.Model(); model != "" {
			if provider == "" {
				return model
			}
			return provider + "/" + model
		}
	}
	return s.mainModel
}

// toolRegistry builds a sub-agent's registry in the session's workspace;
// toolRegistryAt does the same in an explicit workspace (the validated cwd).
// It registers the read-only tools of its kind's whitelist, with tools.disabled
// applied so a disabled tool is missing from the child as well.
func (s *subAgents) toolRegistry(kind string, def *dispatched) (*tools.Registry, error) {
	return s.toolRegistryAt(s.workspace, kind, def)
}

func (s *subAgents) toolRegistryAt(workspace, kind string, def *dispatched) (*tools.Registry, error) {
	wanted := make(map[string]bool, len(subAgentTools[kind]))
	for _, name := range subAgentTools[kind] {
		wanted[name] = true
	}
	registry := tools.NewRegistry()
	for _, tool := range native.BuildTools(nativeEnv(workspace, s.addDirs, s.readDeny), false) {
		if wanted[tool.Name()] {
			registry.Register(tool)
		}
	}
	for _, tool := range s.extraTools {
		registry.Register(tool)
	}
	if err := applyDisabledTools(registry); err != nil {
		return nil, err
	}
	restrictToAllowed(registry, s.agentTools)
	// A dispatched definition narrows once more: only ever a smaller set.
	restrictToAllowed(registry, def.tools())
	return registry, nil
}

// cloneApprovalPolicy makes the rule and protected-path slices independent of
// the parent. This is important when chat appends a session rule after a child
// has started.
func cloneApprovalPolicy(policy approvalPolicy) approvalPolicy {
	policy.Rules = append([]approvalrules.Rule(nil), policy.Rules...)
	policy.RuleFiles = append([]string(nil), policy.RuleFiles...)
	return policy
}

// subAgentDisabledHints: a catalog tool a sub-agent lacks is refused with a
// hint to report what it would need instead of asking the user.
func subAgentDisabledHints(registry *tools.Registry) map[string]string {
	hints := map[string]string{}
	for _, spec := range native.Catalog() {
		if _, err := registry.Get(spec.Name); err != nil {
			hints[spec.Name] = "sub-agents only read: say in your report what should be run or changed, and why"
		}
	}
	return hints
}

// forkDenyTools is the fork's read-only whitelist and its refusal conversion
// (design F9). It wraps the whole tool stack (Approval included) so that:
//   - a name outside the whitelist never reaches the stack at all, whatever the
//     parent policy would have allowed: the whitelist is the one barrier;
//   - a refusal from inside the stack (tools.ErrDenied: a deny rule, an ask
//     rule that fails closed without a terminal, a disabled tool) becomes an
//     ordinary error result. The turn's denial counter only counts ErrDenied
//     errors, so a fork that keeps trying ends by its own answer or by the
//     agents.* limits instead of being cut short by the denial limit.
//
// A turn-ending abort (cancelled context) is passed through untouched.
type forkDenyTools struct {
	inner interface {
		agentcore.ToolRegistry
		tools.Lookup
	}
	allow      map[string]bool
	translator i18n.Translator
}

func (f *forkDenyTools) ListTools(ctx context.Context) ([]agentcore.ToolSchema, error) {
	return f.inner.ListTools(ctx)
}

func (f *forkDenyTools) Get(name string) (agentcore.Tool, error) { return f.inner.Get(name) }

func (f *forkDenyTools) ExecuteTool(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	if !f.allow[call.Name] {
		return f.denied(call), nil
	}
	res, err := f.inner.ExecuteTool(ctx, call)
	if err != nil && errors.Is(err, tools.ErrDenied) {
		return f.denied(call), nil
	}
	return res, err
}

// denied is the one refusal text of a fork, the same for every name (Catalog
// tools, agent, task, tool_search, the tool_call proxy, MCP, memory).
func (f *forkDenyTools) denied(call agentcore.ToolCall) *agentcore.ToolResult {
	tr := f.translator
	if tr == nil {
		tr = i18n.Fallback()
	}
	return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, IsError: true,
		Content: tr.T("model.fork.denied", map[string]any{"name": call.Name})}
}

// forkAllow is the explore whitelist as a set.
func forkAllow() map[string]bool {
	allow := map[string]bool{}
	for _, name := range subAgentTools[native.AgentExplore] {
		allow[name] = true
	}
	return allow
}

// subAgentPrompt is the system prompt of every sub-agent (one per process,
// so it is cache-stable like basePrompt).
func subAgentPrompt() string {
	var b strings.Builder
	b.WriteString("You are a suga sub-agent: another agent handed you one task. Work it out with your read-only tools and answer with a report for that agent; nobody else reads it, and you cannot ask questions.\n\n")
	b.WriteString("# Working conventions\n")
	b.WriteString("- Start with the most precise search that can answer the task (one file_grep with a specific pattern often does); read files only for what the matches leave open, never one by one through a directory. Put independent searches and reads in the same response.\n")
	b.WriteString("- Stay on the task; stop as soon as you can answer it. Few steps are the goal: the agent waiting for you pays for each one.\n")
	b.WriteString("- Your final answer is the report: the conclusion first, then the evidence (file:line, short quotes), then what you could not settle. Keep it under about 4000 characters; no greetings, no restating the task.\n")
	b.WriteString("- You cannot write files or run commands; when the task needs that, say in the report what should be done and why.\n")
	b.WriteString("- Answer in the language of the task.\n")
	return strings.TrimRight(b.String(), "\n")
}

// subAgentEnvironment is a sub-agent's environment section: always read-only,
// never telling it to have the user enable writes.
func subAgentEnvironment(workspace, kind string) string {
	var b strings.Builder
	b.WriteString("# Environment\n")
	fmt.Fprintf(&b, "- OS: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "- Workspace (file tools are confined to it): %s\n", workspace)
	if roots, _ := readRoots(workspace); len(roots) > 0 {
		b.WriteString("- Read-only roots outside the workspace (the file tools accept absolute paths under them):\n")
		for _, r := range roots {
			fmt.Fprintf(&b, "  - %s: %s\n", r.Label, r.Path)
		}
	}
	fmt.Fprintf(&b, "- Sub-agent type: %s; read-only.", kind)
	return b.String()
}

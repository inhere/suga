// Runtime options, the runtime type and the CLI/translator entry points.

package wiring

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	gkconfig "github.com/gookit/config/v2"
	"github.com/inhere/suga/internal/adddir"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// Options carries everything needed to assemble one runtime.
type Options struct {
	// Workspace is the tool workspace root; RuleCWD is where project rules are read.
	// Both are filled by OpenCLI.
	Workspace string
	RuleCWD   string
	Model     string
	// SessionOrigin is the meta.origin an embedded host records on the sessions
	// it creates; empty keeps the entry point's own origin (chat, run, ACP).
	SessionOrigin string
	// NoSessionEnv keeps SUGA_SESSION_ID, SUGA_SESSION_NAME and SUGA_TURN_ID out
	// of the session's subprocesses (an embedding host decides; see sessionenv.go).
	NoSessionEnv bool
	// TaintTools are extra tool names (an embedding host's own tools) that taint
	// the session like memory.taint_tools; merged with that key, this session only.
	TaintTools []string
	Agent      AgentOptions // agent definition narrowing (--agent)
	// ProjectMemoryKey pins the project memory scope for an embedding host. A
	// non-empty key forces the SUGA_HOME files layout and ignores repository
	// discovery and memory.project.backend, so hosts can isolate topics safely.
	ProjectMemoryKey string
	// Thinking overrides the main model's thinking level (--thinking).
	Thinking string
	// AllowWrite exposes workspace write and shell tools.
	AllowWrite bool
	// ReadOnly (OpenCLI only) narrows the MCP gate to tools.read_only_allow and
	// overrides AllowWrite.
	ReadOnly bool
	// ApprovalMode is the start-up approval tier (--approve/--yolo for chat, run
	// and ACP; the SDK option). "" keeps each entry point's own behaviour. It
	// never comes from configuration.
	ApprovalMode tools.ApprovalMode
	// Servers are extra MCP servers (from --mcp-config or the ACP session).
	Servers []mcp.ServerSettings
	// PreferredTools is the runtime discovery snapshot shown in segment context.
	PreferredTools []PreferredToolStatus
	// MCPConfigs are Claude-style config files read by OpenCLI into Servers.
	MCPConfigs []string
	// ExtraTools are the host's in-process tools (a program embedding suga): Open
	// so they are in the tool table, the manifest and tool_search, and
	// tools.disabled removes them like any other tool. A name a built-in or MCP
	// tool already has (or one the runtime registers itself, see
	// runtimeToolNames) is a startup error. Sub-agents never get them. Execute
	// reads tools.InvocationID(ctx) - the id of the call, stable across the
	// hooks and unique within the session - so a host can key its own
	// side-effect ledger on it.
	ExtraTools []api.Tool
	// ReadDeny adds patterns to tools.read_deny (an embedding host's extras;
	// "~" and $SUGA_HOME are expanded). They never remove the built-in list.
	ReadDeny []string
	// HostContext returns the host's context text (persona, topic index, verbatim
	// constraints) and a hash of it; nil = no host context. The segment start
	// freezes it in the segment context and every turn compares the hash: a
	// change inside a segment appends a context update. An empty text means none.
	HostContext func() (content, hash string)
	Hooks       []agentcore.Hook
	// Approver is the permission policy of the approval layer (run: MCP
	// allowlist; chat: chat approver set by OpenCLI; ACP: RequestPermission);
	// nil denies every tool call (fail closed).
	Approver           tools.Approver
	AppendSystemPrompt string
	// ClearAppendSystemPrompt drops the session's saved append prompt. An empty
	// AppendSystemPrompt keeps it instead: argv templates (job runners)
	// often always pass the flag and render it empty when there is no prompt.
	ClearAppendSystemPrompt bool
	NoProjectRules          bool
	// CLIMode always exposes configured MCP tools; the dispatch gate enforces permissions.
	CLIMode bool
	// ChatMode (OpenCLI only) marks the interactive chat: tools.allow_write may
	// enable write tools there, and tools are approved by the chat approver.
	ChatMode bool
	// MemoryReadOnly (--read-only, ACP read_only) limits the memory tool to
	// get/search. The zero value allows memory writes: memory is suga's own
	// state, not the workspace, so a plain run may write it.
	MemoryReadOnly bool
	// Tasks runs shell_exec with background: true and backs the task tool
	// (write modes only); nil leaves background tasks off. The host owns it
	// and closes it (killing its tasks) when the session or process ends.
	Tasks *tasks.Manager
	// MaxSteps overrides the mode-specific config for the main agent's turns
	// (--max-steps, run only); 0 uses the mode-specific environment/config.
	MaxSteps int
	// Budget carries raw run/chat flag overrides. Zero values defer to
	// SUGA_BUDGET_* and budget.* settings.
	Budget appconfig.BudgetFlags
	// MaxOutputTokens overrides the configured output token limit for this
	// invocation (--max-output-tokens); 0 uses SUGA_MAX_OUTPUT_TOKENS, then
	// providers.<id>.models.<m>.max_output_tokens /
	// providers.<id>.max_output_tokens (see appconfig.ResolveMaxOutputTokens).
	MaxOutputTokens int
	// MemoryConfirm confirms memory writes of tainted sessions (ACP: the turn
	// gate's permission request; chat: set by OpenCLI to ask at the terminal).
	// nil (run) refuses them.
	MemoryConfirm MemoryConfirmFunc
	// memJudge is chat's confirmer and asker for the memory judge layer (set by
	// OpenCLI; nil elsewhere).
	memJudge *memoryJudgeChat
	// AddDirs are the additional directories this invocation asks for
	// (--add-dir, SUGA_ADD_DIRS, already parsed by the front end). A session
	// keeps them in its metadata; ApplyAddDirs publishes the merged set.
	AddDirs []adddir.Dir
	// SkipProtectedCheck turns off the startup comparison of the protected
	// settings (see protected.go). `suga session compact` sets it: that process
	// starts no session and must not create the snapshot.
	SkipProtectedCheck bool
	// sessionDirs is the live set the tools and the environment prompt read. It
	// is created by OpenCLI so the chat approver and the tools share one set; nil
	// (a runtime assembled directly) means no additional directory.
	sessionDirs *native.AddDirs
	// Translator is an already-resolved host UI catalog; nil makes Open resolve
	// the language from config and SUGA_LANGUAGE itself.
	Translator i18n.Translator
	// language carries the resolved manifest value when OpenCLI resolves the
	// translator before constructing the chat approver.
	language ManifestLanguage
	// approvalPolicy is compiled before Open builds the registry. A child takes a
	// fresh copy through this callback so chat session rules are included without
	// sharing a mutable policy with an already-running child.
	approvalPolicy   *approvalPolicy
	approvalSnapshot func() approvalPolicy
	// Worker is the entry's seam for writable sub-agents (type worker): the
	// switch, and for ACP the session-level origin set, policy and asker.
	Worker WorkerOptions
}

// Runtime is one assembled personal runner and the resources it owns.
// ModelOption is one configured model that chat can select with :model.
type ModelOption struct {
	Provider        string
	Model           string
	Thinking        string
	ContextWindow   int
	MaxOutputTokens int
}

// Ref returns the canonical provider/model spelling used by :model.
func (m ModelOption) Ref() string { return m.Provider + "/" + m.Model }

type Runtime struct {
	Runner *personal.Runner
	// ApprovalMode is the start-up tier this runtime was opened with ("" = the
	// entry point's default); chat shows it in the banner.
	ApprovalMode tools.ApprovalMode
	// Registry is the base tool registry (lets ACP tell MCP tools apart).
	Registry *tools.Registry
	// PreferredTools is the startup discovery snapshot used by prompt and
	// manifest layers; it is frozen for this runtime.
	PreferredTools []PreferredToolStatus
	// ACPPolicy exposes the same compiled policy to the ACP permission hook
	// without coupling the internal wiring package to the ACP server package.
	ACPPolicy func(agentcore.ToolCall, agentcore.Tool) (action, rule, scope string, clamped, pathProtected bool)
	// Translator is the immutable host UI catalog. It is never passed to agentcore.
	Translator i18n.Translator
	// Language is the resolved startup UI language.
	Language ManifestLanguage
	// ContextWindow is the window of the model actually used by the provider.
	ContextWindow int
	// Budget is the resolved budget input retained for later runner/provider
	// assembly. Its zero value means that budgeting is disabled.
	Budget appconfig.BudgetSettings
	// Thinking is the main model's effective thinking level ("" = the
	// provider's default).
	Thinking string
	// Asker (chat mode only, else nil) is where the chat approver asks its
	// questions; chat binds its terminal input to it. Unbound, every tool that
	// needs a confirmation is refused.
	Asker *tools.BindableAsker
	// approvalLayer is the approval stage of the tool registry stack: chat hands
	// it the PreToolUse hook through SetCallRewriter.
	approvalLayer *tools.Approval
	// WriteTools reports whether workspace write and shell tools are exposed.
	WriteTools bool
	// AddDirs is the session's additional-directory set (--add-dir): the tools
	// read it at every call, so the front end fills it once the session is known
	// (ApplyAddDirs).
	AddDirs *native.AddDirs
	// Resident reports the resident context of this runtime (system prompt,
	// environment, rules, memory index, skills, append prompt, deferred tools)
	// for the manifest and the chat start notice; nil leaves both without it.
	Resident func(context.Context) ResidentReport
	// Skills lists the runtime's loaded skills for chat's :skills; nil leaves
	// the command without a listing.
	Skills func() []SkillInfo
	// ContextReport reports the resident context parts and the deferred native
	// tool counts for chat's :context (same measurement as Resident); nil
	// leaves the command without it.
	ContextReport func(context.Context) ContextReport
	// StartFork starts a read-only fork of this conversation for chat's :bg
	// (design D1): the same path the agent tool's fork takes. nil leaves the
	// command unavailable (agents disabled, or a runtime without the agent tool).
	StartFork func(ctx context.Context, task string) (tasks.Info, error)

	repo         *store.Store
	capabilities defaultCapabilities
	// protectedState is the startup comparison of the protected settings of this
	// process (nil: skipped, or the configuration was never loaded).
	protectedState *appconfig.ProtectedState
	// sessionDirs is the handle on the session's added directories: ApplyAddDirs
	// publishes them through it, chat's :add-dir/:rm-dir commands and the
	// outside-directory question change them through it too, so the metadata and
	// the live set stay in step.
	sessionDirs *SessionAddDirs
	// local is the runner of chat's local commands ("!cmd"/"!!cmd"): the shell,
	// workspace and output limits are the ones the shell tools use, so a command
	// a person types there behaves like one the model runs.
	local *native.LocalCommand
	// sessionEnv holds the variables suga exports to subprocesses of a session
	// (SUGA_SESSION_ID/NAME/TURN_ID): the shell tools and chat's local commands
	// read it at every run, and chat hands it to the hook client.
	sessionEnv   *sessionEnvProvider
	modelOptions []ModelOption
	modelSpecs   map[string]appconfig.ModelSpec
	fallbacks    []appconfig.ModelSpec
	// These retain invocation-level overrides when :model selects another model.
	thinkingOverride  string
	maxOutputOverride int
	// tools is the registry stack the runner calls (visibility -> approval
	// -> base); kept for tests.
	tools    agentcore.ToolRegistry
	vision   *tools.VisionGate
	approval approvalPolicy
}

// OpenCLI resolves the workspace, cwd, MCP configs and the CLI MCP gate from
// opts, then assembles the runtime via Open.
func OpenCLI(ctx context.Context, opts Options) (*Runtime, error) {
	if opts.Translator == nil {
		translator, language, err := assembleTranslator()
		if err != nil {
			return nil, err
		}
		opts.Translator, opts.language = translator, language
	}
	// A caller-supplied Workspace/RuleCWD (a session directory) wins; empty keeps
	// the process-level resolution. This one final value feeds the approval
	// rules, the chat approver and the options handed to Open.
	workspaceSrc := opts.Workspace
	if workspaceSrc == "" {
		workspaceSrc = appconfig.ResolveWorkspacePath()
	}
	workspace, err := filepath.Abs(workspaceSrc)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	cwd := opts.RuleCWD
	if cwd == "" {
		if cwd, err = os.Getwd(); err != nil {
			return nil, err
		}
	}
	servers, err := appconfig.ReadClaudeMCPConfigs(opts.MCPConfigs)
	if err != nil {
		return nil, err
	}
	opts.CLIMode = true
	// The run approver is the compiled policy; it has no terminal, so ask
	// decisions fail closed as tool denials while the turn can continue.
	gate, err := newCLIMCPGate(workspace, opts.ReadOnly, opts.ApprovalMode)
	if err != nil {
		return nil, err
	}
	opts.approvalPolicy = &gate.policy
	// One additional-directory set per runtime, shared by the tools, the
	// environment prompt and the chat approver; the tools read it per call, so
	// the session opened later can still fill it (ApplyAddDirs).
	dirs := native.NewAddDirs()
	opts.sessionDirs = dirs
	var approver tools.Approver = newPolicyApprover(gate.policy)
	var asker *tools.BindableAsker
	var chatGate *chatApprover
	if opts.ChatMode {
		// chat wraps the gate: MCP rules unchanged, other tools confirmed
		// through the asker (bound later by chat) per tools.approval.
		auto, err := toolsApprovalAuto()
		if err != nil {
			return nil, err
		}
		// An explicit tier overrides tools.approval (ask / auto / trust).
		configAuto := auto
		auto = chatAutoFor(opts.ApprovalMode, auto)
		// Keep mode-scoped file rules aligned with the interactive entry point.
		gate.policy.Mode = approvalrules.ModeChat
		gate.policy.Defaults = defaultApprovalDefaults(approvalrules.ModeChat, auto, opts.ApprovalMode)
		gate.policy.Baseline = defaultApprovalDefaults(approvalrules.ModeChat, configAuto, tools.ApprovalModeDefault)
		asker = tools.NewBindableAsker()
		// The outside-directory question needs the tool's static read roots (a
		// path under one needs no authorization) and the session's added-directory
		// set, both read once here.
		roots, _ := readRoots(workspace)
		chatGate = newChatApprover(chatApproverOptions{
			gate: gate, auto: auto, asker: asker, workspace: workspace, dirs: dirs,
			translator: opts.Translator, readRoots: native.RootPaths(roots), readOnly: opts.ReadOnly,
			askOutside: appconfig.ChatAskOutsideDirs(),
		})
		approver = chatGate
		// Memory writes of tainted sessions are confirmed at the same terminal.
		confirmer := newChatMemoryConfirmer(asker, opts.Translator)
		opts.MemoryConfirm, opts.memJudge = confirmer.confirm, &memoryJudgeChat{confirmer: confirmer, probe: asker}
		opts.approvalSnapshot = func() approvalPolicy {
			chatGate.mu.Lock()
			defer chatGate.mu.Unlock()
			return cloneApprovalPolicy(chatGate.policy)
		}
	}
	opts.Workspace, opts.RuleCWD = workspace, cwd
	// tools.allow_write applies to chat only: run (often started by a job
	// runner sharing this config) still needs an explicit --allow-write.
	// --read-only always wins.
	configWrite := false
	if opts.ChatMode {
		if configWrite, err = toolsAllowWrite(); err != nil {
			return nil, err
		}
	}
	// trust implies --allow-write in chat and run; --read-only still wins.
	opts.AllowWrite = (opts.AllowWrite || configWrite || opts.ApprovalMode == tools.ApprovalModeTrust) && !opts.ReadOnly
	// Memory-write confirmation (chat's asker, run's nil) is lifted by trust.
	opts.MemoryConfirm = trustMemoryConfirm(opts.ApprovalMode, opts.MemoryConfirm)
	opts.Servers, opts.Hooks, opts.Approver = servers, nil, approver
	rt, err := Open(ctx, opts)
	if err != nil {
		return nil, err
	}
	rt.Asker, rt.WriteTools = asker, opts.AllowWrite
	if chatGate != nil {
		// The outside-directory question authorizes a path through the same
		// handle ApplyAddDirs publishes the session's directories with.
		chatGate.SetAddDirs(rt.sessionDirs)
	}
	return rt, nil
}

// toolsAllowWrite reads tools.allow_write (default false); a non-boolean
// value is a startup error instead of being guessed.
func toolsAllowWrite() (bool, error) {
	switch value := gkconfig.Get("tools.allow_write").(type) {
	case nil:
		return false, nil
	case bool:
		return value, nil
	default:
		return false, fmt.Errorf("tools.allow_write must be a boolean (true or false), got %v", value)
	}
}

// AssembleTranslator resolves the startup UI catalog from configuration and
// SUGA_LANGUAGE, the way Open and the manifest do. The ACP server resolves it
// once at startup, before any runtime is opened, for the notices it sends the
// client itself.
func AssembleTranslator() (i18n.Translator, ManifestLanguage, error) { return assembleTranslator() }

func assembleTranslator() (i18n.Translator, ManifestLanguage, error) {
	configured := ""
	if value := gkconfig.Get("language"); value != nil {
		text, ok := value.(string)
		if !ok {
			return nil, ManifestLanguage{}, fmt.Errorf("language must be a string, got %T", value)
		}
		configured = text
	}
	if _, err := appconfig.ReadLanguage(); err != nil {
		return nil, ManifestLanguage{}, err
	}
	env := os.Getenv("SUGA_LANGUAGE")
	lang, setting, source, err := i18n.Resolve(env, configured, nil)
	if err != nil {
		return nil, ManifestLanguage{}, err
	}
	catalog, err := i18n.NewWithLogger(lang, func(message string) { slog.Warn("i18n", "message", message) })
	if err != nil {
		return nil, ManifestLanguage{}, fmt.Errorf("initialize UI language catalog: %w", err)
	}
	info := ManifestLanguage{Setting: string(setting), Resolved: string(lang), Source: source}
	if setting == i18n.SettingAuto {
		info.Locale = i18n.SystemLocale()
	}
	return catalog, info, nil
}

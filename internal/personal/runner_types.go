package personal

// Types, constants and variables of the personal runner.

import (
	"context"
	"regexp"
	"sync"
	"time"

	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

var safeSessionID = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Session is a persisted conversation (alias of the core store model).
type Session = store.Session

// ErrSessionNotFound is returned when a session id does not exist.
var ErrSessionNotFound = store.ErrSessionNotFound

// RunState is the caller-facing run status reported in events and results
// (stream-json "status"). The values are a wire contract; do not change them.
type RunState string

const (
	RunCompleted     RunState = "COMPLETED"
	RunInputRequired RunState = "INPUT_REQUIRED"
	RunFailed        RunState = "FAILED"
	RunCanceled      RunState = "CANCELED"
)

// Config holds the core store and the model/tool wiring used by a personal agent.
type Config struct {
	// Repository is the single core store: sessions, turns, entries and
	// agentcore run state (run_id == turn_id) all live in it.
	Repository   *store.Store
	Provider     agentcore.Provider
	Model        string
	ProviderName string
	Tools        agentcore.ToolRegistry
	// SessionOrigin is the meta.origin an embedded host records on the
	// sessions it creates (wiring.Options.Origin). Empty keeps the entry
	// point's own default (chat, run, ACP).
	SessionOrigin string
	// ApprovalMode is the start-up approval tier, recorded in each turn_context
	// event (attr approval_mode); "" (the entry point's default) records nothing.
	ApprovalMode tools.ApprovalMode
	// Vision is the live capability of the current model: view_image leaves the
	// tool table of a model that cannot see images, and a :model switch updates
	// this gate instead of rebuilding the tools. nil = the model can see.
	Vision *tools.VisionGate
	// PromptBuilder is the stable system prompt (identity and working
	// conventions only, design D1); the runner sends it unchanged.
	PromptBuilder agentcore.PromptBuilder
	// RuleSource reads the user/project rules (content, hash). Rules go into
	// the segment context; a change inside a segment appends a context update.
	RuleSource func() (string, string, error)
	// EnvironmentSource and SkillsSource render the environment section (OS,
	// workspace, shell, read/write mode and how to enable writing) and the
	// skills listing. Both go into the segment context: read for every new
	// segment, and the environment is also compared at each turn start (a
	// resumed session in another mode or workspace gets a context update).
	// SegmentEnvironmentSource is read only when a new segment snapshot is built.
	// It may refresh cheap external facts without changing the current segment.
	EnvironmentSource        func() string
	SegmentEnvironmentSource func() string
	// PreferredToolsSource returns the names of the preferred tools the
	// environment section lists (the available declarations, in configuration
	// order); the turn_context event records them, so a trace shows which
	// preferred tools the turn saw. nil = this session lists none.
	PreferredToolsSource func() []string
	SkillsSource         func() string
	// AddDirs returns the session's additional directories (--add-dir) as
	// "path:ro"/"path:rw" entries; the turn_context event records them so a
	// trace shows what the session could reach. nil = none.
	AddDirs func() []string
	// SkillsStats counts the skills by how the listing presents them; the
	// context event records it.
	SkillsStats func() SkillsStats
	// Tasks hands over the notices of background tasks that ended unseen;
	// they are added before the next model request (nil: no tasks).
	Tasks              TaskNotices
	AppendSystemPrompt string
	// AppendSystemPromptSet marks AppendSystemPrompt as explicitly supplied by
	// the caller, so an empty value clears the saved prompt instead of keeping it.
	AppendSystemPromptSet bool
	// AgentPrompt is the --agent definition body; AgentMeta (non-nil = an agent is
	// in use) is what new sessions record as Meta["agent"].
	AgentPrompt string
	AgentMeta   map[string]any
	// HostContextSource returns the embedding host's context text (persona, topic
	// index, verbatim constraints) and a hash of it; nil = the host has none. The
	// text is frozen in the segment snapshot at every segment start and compared
	// by hash at each turn start: a change inside a segment appends a context
	// update. Empty content is the same as no host context (no empty section).
	HostContextSource func() (content, hash string)
	Hooks             []agentcore.Hook
	TranscriptDir     string
	// SessionsDir is the per-session file root ($SUGA_HOME/sessions). Message
	// images are stored below <SessionsDir>/<session_id>/images and read back
	// from there when a request is assembled; empty disables both.
	SessionsDir string
	LockRoot    string
	ProcessRoot string
	// OnFilesRestored is told the paths :undo restored or deleted, so the write
	// guard of the file tools does not take suga's own restore for an outside
	// change; nil = nobody to tell.
	OnFilesRestored func(paths []string)
	MaxSteps        int
	// MaxOutputTokens is the output token limit of the model's requests
	// (appconfig.ResolveMaxOutputTokens); 0 leaves it to the provider, which
	// applies its own default then.
	MaxOutputTokens int
	// MaxRunTokens and RunTimeout ask a run to wrap up (answer from what it
	// has) past that many tokens (uncached input plus output) or that long;
	// 0 = no limit. Sub-agent runners set them.
	MaxRunTokens int
	// Budget is the optional turn/session token and cost budget. A zero value
	// keeps the historical unbounded behavior.
	Budget BudgetSettings
	// DeadlineEnv names the environment variable carrying this run's job
	// deadline as RFC3339 (run.deadline_env; gofer sets GOFER_JOB_DEADLINE).
	// Non-empty attaches the transient deadline hint to every model request
	// (deadline.go); empty = off, the historical no-time-awareness path.
	DeadlineEnv string
	RunTimeout  time.Duration
	// Now is the clock of the run time limit (RunTimeout): a turn's deadline is
	// Now()+RunTimeout and the limit hook checks Now() against it after every
	// model call. nil means time.Now. A test injects a clock because the check
	// needs the clock to have moved on, which the real one does not guarantee
	// within so short a limit (its resolution can exceed the limit).
	Now func() time.Time
	// ContextWindow is the effective model's context window in tokens (0 = 128000).
	ContextWindow int
	// CompactReserveTokens overrides the compaction reserve (default 16000).
	// A new segment keeps only the last complete tool exchange verbatim.
	CompactReserveTokens int
	// AutocompactRatio (context.autocompact_ratio, 0.3..0.95) sets the
	// compaction threshold to window×ratio; 0 keeps window minus the reserve.
	// An explicit CompactReserveTokens > 0 still wins over it.
	AutocompactRatio float64
	// FoldEvery/FoldKeep configure history folding of the request view
	// (context.fold_every / context.fold_keep, see foldHistory); FoldEvery 0 = off.
	FoldEvery, FoldKeep int
	// FoldAt is the size trigger of folding (context.fold_at): the segment
	// starts folding once the pre-fold request estimate passes FoldAt × the
	// compaction threshold. 0 turns the trigger off (FoldEvery then applies from
	// the first step, as before).
	FoldAt float64
	// ImageHistoryTurns, ImageRequestCount and ImageRequestBytes are the image
	// input limits of the request view (images.history_turns / max_request_count /
	// max_request_bytes); 0 uses the built-in default (appconfig.DefaultImage*).
	ImageHistoryTurns, ImageRequestCount, ImageRequestBytes int
	// CompactProvider/CompactModel summarize history when llm.compact_model is
	// set; nil means the turn's own provider is used.
	CompactProvider agentcore.Provider
	CompactModel    string
	// HandoffReusePrefix lets the handoff package of a segment break continue the
	// segment's last main-loop request (context.handoff_reuse_prefix, default off
	// at the wiring since the 2026-10-27 evaluation): the request is then the same System, tools and messages
	// plus one instruction, so the provider cache serves it. Off keeps the old
	// request byte for byte (the rollback switch, design 2026-10-27).
	HandoffReusePrefix bool
	// PinFirstUser, KeepUserWordsBudget and SummaryMaxTokens are the compaction
	// knobs (context.pin_first_user / keep_user_words_budget / summary_max_tokens,
	// see appconfig.CompactSettings); the zero values are the original behavior.
	PinFirstUser        bool
	KeepUserWordsBudget int
	SummaryMaxTokens    int
	// IdleProvider/IdleModel serve the idle consolidation (models.idle); nil
	// means the compact provider is used. HandoffProvider/HandoffModel serve
	// the --from handoff package (models.handoff) the same way.
	IdleProvider    agentcore.Provider
	IdleModel       string
	HandoffProvider agentcore.Provider
	HandoffModel    string
	// Plans is the update_plan sink handed to the tool at build time; New binds
	// it to this runner's store.
	Plans *PlanRecorder
	// Visibility is the deferred-tool layer already wrapped around Tools; New
	// binds it to this runner's store (loaded_tools meta) and event recorder,
	// and its tool list is added to the segment context.
	Visibility *tools.Visibility
	// ProtectedNotice reports what changed in the protected settings of the
	// config file since the user last confirmed them, once per session (the
	// wiring layer owns the comparison and the deduplication). ok=false leaves
	// the turn without the config event. nil (a sub-agent's runner) records
	// nothing.
	ProtectedNotice func(sessionID string) (keys []string, wholeFile, unreadable bool, ok bool)
	// Price looks up the configured price of a (provider id, model); nil or a
	// miss means cost stays 0 unless the provider reports it.
	Price func(provider, model string) (Price, bool)
	// InlineOutputBytes is the output layer's inline threshold
	// (tools.max_output_bytes; 0 = tools.DefaultInlineOutputBytes).
	InlineOutputBytes int
	// Spiller stores tool outputs above the threshold (e.g. a SessionSpiller);
	// nil means they are only truncated.
	Spiller tools.Spiller
	// MinimizeOutput tidies tool results before they enter the context
	// (tools.minimize_output, see tools.OutputConfig.Minimize); nil = off.
	MinimizeOutput func(call agentcore.ToolCall, content string) (string, bool)
	// OutputTexts is the model-facing wording of the tool stack (the approved
	// note and the ref/condensed headers) in the run's language (i18n phase
	// 1b). The zero value is the historical Chinese text.
	OutputTexts tools.ModelTexts
	// Translator is the host catalog the model-facing wording of this package
	// is read from (deadline hint, budget wrap-up instruction). nil keeps the
	// Chinese compatibility fallback, byte-identical to the historical text.
	Translator i18n.Translator
	// PrefetchTools runs a reply's local read calls ahead concurrently
	// (tools.parallel_reads, see agentcore.Config.PrefetchTools); nil = off.
	PrefetchTools func(ctx context.Context, calls []agentcore.ToolCall)
	// Ledger backs session_search / recall; New binds it to this runner's
	// store (late binding, like Plans).
	Ledger *Ledger
	// TaintTools always taint the session when they return a result
	// (memory.taint_tools); TaintOnSpill taint it only when their output was
	// externalised (memory.taint_on_spill). Tools declaring External always
	// taint.
	TaintTools   []string
	TaintOnSpill []string
	// Mode is the run mode recorded in turn_context events: "read_only" or
	// "allow_write" (empty = unknown).
	Mode string
	// ForkSeed selects the fixed request prefix and disables main-session context
	// projection for a read-only background fork.
	ForkSeed *ForkSeed
	// MemoryIndex returns the rendered memory indexes of every registered
	// scope (memory.Index.Render, concatenated). The runner freezes them in
	// the segment snapshot (re-read at every segment break) and renders them
	// after the rules; nil means no memory section. A failure is logged and
	// never affects the turn.
	MemoryIndex func(ctx context.Context) (string, error)
	// Version is the suga build version, recorded on each turn (turn_context)
	// and as the session's suga_version meta (the last version that ran it).
	Version string
	// Workspace is recorded as the cwd of the sessions this runner creates
	// (and of older sessions without one on their next turn); session_search
	// scope workspace matches sessions by it.
	Workspace string
	// NudgeRules returns the enabled nudge rules CheckNudge evaluates
	// (personal/nudge_rules.go); wiring loads the layered rule files. nil =
	// the built-in rules.
	NudgeRules func() []NudgeRule
	// StallJudge asks the judge model whether a finished turn stopped half way
	// (stalljudge.Judge on a lazily built provider); nil = no judging.
	StallJudge func(ctx context.Context, in stalljudge.Input) (stalljudge.Verdict, error)
	// DiffPreview attaches what a file tool call changes on disk
	// (internal/diffview, the same construction ACP sends its client) to its
	// "tool_call" event, read before the tool runs. Chat asks for it (chat.diff),
	// so it can show the diff before an approval question and under the tool
	// result; run, stream-json and ACP leave it off and carry no file text in
	// their events.
	DiffPreview bool
	// LoopGuard turns the loop guard on (tools.loop_guard, default on at the
	// wiring): a turn that repeats the same tool call with the same arguments
	// gets a reminder appended to one of its repeated results (loop_guard.go).
	LoopGuard bool
}

// AgentSummary is attached to an agent tool result so chat can report the
// completed child without changing stream-json or ACP event payloads.
type AgentSummary struct {
	Description string
	ToolCalls   int
	Duration    time.Duration
	Background  bool
	// TaskID is the background task a background agent runs as (empty for a
	// foreground run): chat ties the status line's entry to that task, so the
	// manager - not a delivered notice - decides when the entry is gone.
	TaskID string
	// Model is the <provider>/<model> the sub-agent ran on (empty when unknown).
	Model string
}

// Event is one transport-neutral lifecycle or model-stream update.
type Event struct {
	Kind      string
	SessionID string
	TurnID    string
	RunID     string
	// MessageID names the model call a "text_delta", "reasoning_delta" or
	// "message_stop" event belongs to: <turnID>-<n>, n counting the turn's model
	// calls from 1. Every chunk of one call carries the same value and the next
	// call a new one. It is empty on every other event and never serialized
	// (run, stream-json and the trace keep their format).
	MessageID string `json:"-"`
	Text      string
	ToolName  string
	// CallID names the tool call a "tool_call", its "tool_result" and the
	// "agent_progress" events of the sub-agent it started (the call's id from the
	// model, e.g. call_abc): chat tracks a running sub-agent by it, so two agents
	// with the same description cannot share an entry. Empty when the producer
	// does not know it.
	CallID string `json:"-"`
	// ToolArgs is set on "tool_call" and "agent_progress" events: the call's
	// whole arguments, for chat's one-line summary of the call (Text carries
	// them as JSON cut at toolArgSummaryLimit, too short to decode a long shell
	// command or a file_write). It is never serialized: run, stream-json, ACP
	// and the trace keep using Text.
	ToolArgs map[string]any `json:"-"`
	// IsError is set on "tool_result" events whose tool call failed or was refused.
	IsError bool
	// Plan is set on "plan" events (the full replaced task list).
	Plan *native.Plan
	// Change is set on the "tool_call" event of a file tool call (file_edit,
	// file_write, file_remove) when this runner previews it (Config.DiffPreview):
	// what the call changes on disk, read before the tool ran. Every other event
	// leaves it nil, and a caller that did not ask for it (run, ACP) never sees
	// one.
	Change *diffview.Change
	// Usage is set on "usage" events (after each counted model call) and on
	// "run_finished" (the final run total).
	Usage *UsageUpdate
	// Budget is set on budget events and on usage updates when a budget is
	// configured. It is nil for the historical no-budget path.
	Budget *BudgetSnapshot
	// Retry is set on "retry" events: a model request failed for a transient
	// reason and is retried after Wait; Text is the reason.
	Retry *RetryInfo
	// Agent is set on "agent_progress" events (a sub-agent's tool call,
	// ToolName and Text as on "tool_call"): the sub-agent's description.
	Agent string
	// AgentSummary is set on the completed "agent" tool result.
	AgentSummary *AgentSummary
	// SteerID and SteerSource are set on "steer_delivered" and "steer_returned"
	// events - Text is the steer's text: the id and the source ("keyboard",
	// "send:<from>") of the message the event is about.
	SteerID     string
	SteerSource string
	Status      agentcore.RunStatus
	State       RunState
}

// RetryInfo describes a model request retry (see agentcore.StreamEventRetry).
type RetryInfo struct {
	// Attempt counts the failed attempts so far (1 for the first retry).
	Attempt int
	Wait    time.Duration
	// Restart: the failed attempt had already streamed text; the message is
	// streamed again from its start.
	Restart bool
}

type EmitFunc func(context.Context, Event) error

type RunRequest struct {
	SessionID       string
	CreateIfMissing bool
	AgentID         string
	Prompt          string
	// Images are pictures that go with Prompt (chat :image, Alt+V paste, or a
	// caller that hands bytes in). They travel in memory only; the turn's user
	// message carries them and the store writes their files (no bytes in the DB).
	Images        []agentcore.ImagePart
	SystemContext string
	// EphemeralContext goes into this model request only: it is appended at the
	// very end of the projection and never stored in the session, so it does not
	// survive a resume and does not touch the system prompt or the tools (the
	// output contract travels this way, design 2026-10-22 4.2). Empty leaves the
	// projection byte for byte as it was.
	EphemeralContext string
	Injected         bool
	// PreInjected are messages of this turn that no person typed (a held session
	// message, a `suga send --steer` message handed back by the turn before) while
	// Prompt is what a person typed (Injected false). Each is stored as an entry of
	// its own in front of the prompt, marked injected, so the turn's request stays
	// the person's text only (see injectPreMessages); the model reads them in that
	// order. Ignored when Injected is set: the whole turn is then not typed.
	PreInjected []Steer
	// Hops is the automatic-reply depth of this turn (personal.TurnHops): how many
	// session messages it is away from the person. 0 for a turn a person started
	// (a typed line, `suga send`), h for a turn a hops-h session message started
	// (design session_message D3).
	Hops int
	Emit EmitFunc
}

type RunResult struct {
	SessionID string
	TurnID    string
	RunID     string
	Status    agentcore.RunStatus
	State     RunState
	Output    string
	// Usage is this invocation's usage (provider-normalized: input includes cache).
	Usage agentcore.Usage
	// SessionUsage is the session-cumulative usage persisted after this turn.
	SessionUsage agentcore.Usage
	// ModelCalls counts the successful model calls of this invocation,
	// including those of a failed or cancelled turn.
	ModelCalls int
	// RunUsage is the observe-layer run total: every model call of this run
	// (compaction and failed attempts that reported usage included) and the
	// tool calls (refused included). stream-json and ACP report it as "usage".
	RunUsage RunUsage
	// LastInputTokens is the input tokens (cache included) of the most recent
	// model call, i.e. the context size of the last request; 0 without a call.
	LastInputTokens int
	// DeniedTools lists the distinct tools refused by the approval layer in
	// this turn (first-refusal order); empty when nothing was refused.
	DeniedTools []string
	// DenialLimitReached is true when the turn was ended because DenialLimit
	// refusals accumulated (ACP maps it to stopReason refusal).
	DenialLimitReached bool
	// WrapUp is why the answer was a wrap-up ("max_steps", or the reason a
	// hook asked for one, e.g. a sub-agent's "max_tokens"); empty for a
	// normal answer.
	WrapUp string
	// EmptyFinal marks a normal completion whose final model answer was empty
	// after repeated empty replies following a successful tool call.
	EmptyFinal bool
	// Truncated is true when this turn's answer was cut off at the output token
	// limit and may be incomplete; OutputLimit names that limit (0 = the
	// provider's or server's own default).
	Truncated   bool
	OutputLimit int
	// ErrorKind says why a failed turn failed (llm.ErrorKind):
	// "provider_transient" for a cut or broken stream whose retries ran out,
	// "provider_bad_response" for a provider answer that could not be used;
	// empty for a completed turn, a cancelled one, or a failure that is not a
	// provider error. The turn event carries it as attr error_kind and the
	// stream-json error line as error_kind, so a caller such as gofer can decide
	// whether continuing the session makes sense.
	ErrorKind string
	// ReturnedSteers are the steering messages the caller has to take care of
	// after the turn (design D4), in arrival order: the ones the turn did not
	// deliver (a completed turn) or all of them (a cancelled or failed turn, the
	// delivered ones first). The caller runs them as the next turn or puts them
	// back into its input line.
	ReturnedSteers []Steer
}

// Runner owns one synchronous turn at a time for a persisted personal session.
type Runner struct {
	cfg Config
	// modelMu guards the provider/model settings while a turn or compaction is
	// using them. A chat model switch waits for the session gate first, then
	// changes the settings for the next turn.
	modelMu sync.RWMutex
	// steerMu guards steers, the open per-session steering inboxes (one while a
	// turn of that session runs in this process, see steer.go).
	steerMu sync.Mutex
	steers  map[string]*steerInbox
	// gateMu guards gates, the in-process single-flight gates by session
	// (see gate.go).
	gateMu sync.Mutex
	gates  map[string]*gateState
	rec    *recorder
	// withoutAdmitLedger keeps the turn's admit ledger target out of the context,
	// so the approval layer's approved-call callback writes no row. Only the test
	// that pins the model request to be identical with and without the ledger
	// sets it (issue suga-r72b); production paths never do.
	withoutAdmitLedger bool
	// rewindApplyHook injects a failure into runRewind after the file part ran
	// and before the rewind record is written. Tests only; nil in production.
	rewindApplyHook func(stage string) error
	// forkHook is called by Fork with "files" (attachments copied, transaction
	// not opened) and "created" (committed); an error takes the failure path. Used only by tests to inject failures (仅测试注入失败用);
	// production paths leave it nil.
	forkHook func(stage string) error
	// deadline is the run's job-deadline state (nil-equivalent when
	// DeadlineEnv is empty); the deadline hint hook shares it across turns.
	deadline *deadlineState
}

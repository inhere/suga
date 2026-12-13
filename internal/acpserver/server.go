package acpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/output"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/memory"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// Runtime is one opening of the shared personal session store and Agent core.
type Runtime struct {
	Runner *personal.Runner
	Close  func() error
	// ContextWindow is the model context size in tokens; wiring.Runtime supplies the
	// effective model's window; 0 falls back to appconfig.DefaultContextWindow.
	ContextWindow int
	// LookupTool resolves a tool name to the registered tool, nil when
	// unknown. Permission handling classifies calls by the tool's tools.Meta,
	// never by name, so an MCP tool always needs permission.
	LookupTool func(name string) agentcore.Tool
	// Policy is the shared wiring policy. ACP adds session-level always rules
	// around this immutable per-runtime decision function.
	Policy PolicyDecision
	// Vision is the live capability of the current model (nil = can see, the
	// convention of personal.Config): an ACP prompt that brought image blocks
	// tells the client once that they turn into text notes on this model.
	Vision *tools.VisionGate
	// Models are the selectable main models of this runtime's configuration
	// (session/set_config_option's model select, design 2026-10-20); empty in
	// runtimes built without a catalog (tests).
	Models []ModelOption
	// CurrentModel returns the provider/model ref a turn of this runtime uses
	// ("" unknown).
	CurrentModel func() string
	// SwitchModel activates ref as sessionID's main model for the next turn
	// (wiring.Runtime.SwitchModel); nil makes the select's application refused.
	SwitchModel func(ctx context.Context, sessionID, ref string) (string, error)
	// Translator is the startup-resolved host UI catalog of this runtime's
	// client-facing notices; nil keeps the historical Chinese text.
	Translator i18n.Translator
	// Agents are the agent definitions a client can pick for its session
	// (config option agent, design 2026-12-07 T4); empty offers no select.
	Agents []AgentOption
	// LoadAgent resolves the named definition of this runtime's workspace with
	// flags applied (the client's model select beats the definition's). nil
	// makes the agent select refuse. agentdef's type keeps this package free of
	// internal/wiring (P2-5).
	LoadAgent func(ctx context.Context, name string, flags agentdef.Flags) (*agentdef.Effective, error)
}

func (r Runtime) close() error {
	if r.Close != nil {
		return r.Close()
	}
	return nil
}

// TurnGate is the per-prompt ACP policy handed to the runtime factory. Its Hook
// side sends tool_call notifications and collects usage; its Approver side is
// installed as the approval layer of the tool stack (observe -> visibility ->
// approval -> base) and asks the client via session/request_permission.
// ConfirmMemory asks the client (also via session/request_permission) to
// approve a memory write from a tainted session: nil allows it, a refusal
// returns an error, a cancelled request returns context.Canceled.
type TurnGate interface {
	agentcore.Hook
	tools.Approver
	ConfirmMemory(ctx context.Context, s memory.Scope, op memory.Op) error
}

// OpenRuntime assembles a turn with the selected workspace, tool mode and turn
// gate. gate is nil when the runtime only creates or loads a session (no turn
// runs); the factory must then fail closed (deny every tool call). agent is the
// definition the session runs with, nil when it has none (design 2026-12-07 T4);
// the factory hands it to wiring.Options.Agent.
type OpenRuntime func(ctx context.Context, cwd string, readOnly bool, servers []mcp.ServerSettings, gate TurnGate, agent *agentdef.Effective) (Runtime, error)

type sessionState struct {
	cwd     string
	servers []mcp.ServerSettings
	mode    acp.SessionModeId
	cancel  context.CancelFunc
	// agent is the definition this session runs with (design 2026-12-07 T4):
	// resolved once, before the first prompt, and kept for every later turn, so
	// the file is never re-read inside the session. nil = no definition.
	agent *agentdef.Effective
	// agentRecorded is true once Meta["agent"] was written for this session.
	agentRecorded bool
	// prompted is true once a turn ran: the agent choice is fixed from then on.
	prompted bool
	// model is the main model the client selected (config option model); it
	// beats the model of the definition.
	model string
	// total and lastContext are guarded by Agent.mu; see recordUsage.
	total       agentcore.Usage
	lastContext int
	// always is intentionally kept in memory only. LoadSession can retain it
	// while this Agent process lives; a new process starts with no snapshot.
	always *sessionPolicy
	// shared is the session-level state worker questions read (design D5): the
	// external-origin set, the last runtime's policy and the current mode. It
	// outlives every prompt's runtime.
	shared *sessionShared
	// host is the hosted session (internal/host) this ACP session lives in: the
	// session lock, the registry slot and the credential every turn runs under. nil
	// only for a state a test builds by hand.
	host *host.Session
}

// Agent owns ACP connection state; personal.Runner owns persisted conversation state.
type Agent struct {
	mu       sync.Mutex
	conn     *acp.AgentSideConnection
	sessions map[acp.SessionId]*sessionState
	open     OpenRuntime
	// translator is the host UI catalog of the notices this agent sends itself
	// (session/list hints, session/load notes); nil keeps the Chinese text.
	translator i18n.Translator
	// approval is the process-wide approval tier (WithApprovalMode).
	approval tools.ApprovalMode
	// promptImage declares ContentBlock::Image in initialize (design 0.3, ACP
	// second phase): true when the configuration holds any vision-capable
	// model, decided before the first session exists. A prompt that ends up on a
	// text-only model degrades the pictures to text notes instead.
	promptImage bool
	// onNotice, when set (tests), sees every host notice of every session.
	onNotice func(acp.SessionId, host.Notice)
	// notices is true when the client declared session.notices in initialize: host
	// notices then go out as notice updates, else as thoughts.
	notices bool
}

var _ acp.Agent = (*Agent)(nil)
var _ acp.AgentLoader = (*Agent)(nil)

func New(open OpenRuntime, promptImage bool, opts ...ServeOption) *Agent {
	a := &Agent{open: open, sessions: make(map[acp.SessionId]*sessionState), promptImage: promptImage}
	for _, opt := range opts {
		if opt != nil {
			opt(a)
		}
	}
	return a
}

// SetConnection runs after the connection has started serving requests, so conn
// is guarded by mu like the rest of the shared state.
func (a *Agent) SetConnection(conn *acp.AgentSideConnection) {
	a.mu.Lock()
	a.conn = conn
	a.mu.Unlock()
}

// clientNotices reports that the client can present notice updates.
func (a *Agent) clientNotices() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.notices
}

func (a *Agent) connection() *acp.AgentSideConnection {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.conn
}

// Serve uses stdout exclusively for ACP JSON-RPC frames. promptImage declares
// the image content block capability of session/prompt (this configuration's
// initialization has no session yet, so the caller decides from configuration).
func Serve(ctx context.Context, input io.Reader, output io.Writer, open OpenRuntime, promptImage bool, opts ...ServeOption) error {
	if open == nil {
		return fmt.Errorf("ACP runtime factory is required")
	}
	agent := New(open, promptImage, opts...)
	// The connection ending (the client left, or ctx did) closes every hosted
	// session: their locks and registry slots go with it.
	defer agent.Close()
	conn := acp.NewAgentSideConnection(agent, output, input)
	agent.SetConnection(conn)
	select {
	case <-ctx.Done():
		return nil
	case <-conn.Done():
		return nil
	}
}

func (a *Agent) Initialize(_ context.Context, req acp.InitializeRequest) (acp.InitializeResponse, error) {
	if req.ProtocolVersion != acp.ProtocolVersionNumber {
		return acp.InitializeResponse{}, acp.NewInvalidParams(map[string]any{"protocolVersion": req.ProtocolVersion})
	}
	a.mu.Lock()
	a.notices = req.ClientCapabilities.Session != nil && req.ClientCapabilities.Session.Notices != nil
	a.mu.Unlock()
	return acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{
			LoadSession: true,
			// session/list, session/resume and session/close are the persistent
			// session services clients can walk, resume without replay and close
			// with (design 2026-10-20, ACP coverage).
			SessionCapabilities: acp.SessionCapabilities{
				List:   &acp.SessionListCapabilities{},
				Resume: &acp.SessionResumeCapabilities{},
				Close:  &acp.SessionCloseCapabilities{},
			},
			// Streamable HTTP MCP servers are accepted in session setup; stdio
			// stays the transport every client can use.
			McpCapabilities: acp.McpCapabilities{Http: true},
			// ContentBlock::Image is accepted in session/prompt when any model of
			// this configuration can see pictures; without one the client keeps
			// the attach-as-path fallback.
			PromptCapabilities: acp.PromptCapabilities{Image: a.promptImage},
		},
		AuthMethods: []acp.AuthMethod{},
	}, nil
}

func (a *Agent) NewSession(ctx context.Context, req acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	cwd, servers, err := sessionInputs(req.Cwd, req.AdditionalDirectories, req.McpServers)
	if err != nil {
		return acp.NewSessionResponse{}, err
	}
	runtime, err := a.open(ctx, cwd, true, nil, nil, nil)
	if err != nil {
		return acp.NewSessionResponse{}, err
	}
	// The session is created by host.Open, which also takes its lock and registers
	// it; the runtime that opened it is closed again right below (the turns open
	// their own).
	hosted, runErr := a.openHosted(runtime.Runner, host.OpenNew, "")
	if err := errors.Join(runErr, runtime.close()); err != nil {
		if hosted != nil {
			hosted.Close(host.CloseError)
		}
		return acp.NewSessionResponse{}, err
	}
	id := acp.SessionId(hosted.ID())
	a.mu.Lock()
	state := &sessionState{cwd: cwd, servers: servers, mode: "default", always: newSessionPolicy(), host: hosted}
	state.shared = a.newSessionShared(id, state)
	a.sessions[id] = state
	a.mu.Unlock()
	// The option list is built before the runtime closes: it carries the
	// configured model catalog (session/set_config_option, design 2026-10-20).
	configOptions := sessionConfigOptions(&runtime, optionsView{Model: currentModelOf(&runtime), Mode: "default", Agents: runtime.Agents})
	if err := runtime.close(); err != nil {
		return acp.NewSessionResponse{}, err
	}
	markReady(hosted)
	return acp.NewSessionResponse{SessionId: id, Modes: sessionModes("default", false), ConfigOptions: configOptions}, nil
}

func (a *Agent) LoadSession(ctx context.Context, req acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	cwd, servers, err := sessionInputs(req.Cwd, req.AdditionalDirectories, req.McpServers)
	if err != nil {
		return acp.LoadSessionResponse{}, err
	}
	runtime, err := a.open(ctx, cwd, true, nil, nil, nil)
	if err != nil {
		return acp.LoadSessionResponse{}, err
	}
	model, loadErr := runtime.Runner.LoadSession(ctx, string(req.SessionId))
	if loadErr != nil {
		return acp.LoadSessionResponse{}, refuseWith(acp.NewInvalidParams(map[string]any{"sessionId": req.SessionId}), runtime.close())
	}
	// The session was created in the directory the client passed to session/new,
	// and its tools are confined to that one. Loading it from another directory
	// would run its next turns against a different workspace than the history
	// they continue, so the request is refused (a client that really moved can
	// start a new session with session/new). A session created before cwd was
	// recorded has none and is accepted; the runner fills it in on the next turn.
	if recorded := strings.TrimSpace(model.Cwd); recorded != "" && !personal.SameDir(recorded, cwd) {
		return acp.LoadSessionResponse{}, refuseWith(cwdMismatchError(req.SessionId, recorded, cwd), runtime.close())
	}
	if err := a.checkNotBusy(req.SessionId); err != nil {
		return acp.LoadSessionResponse{}, refuseWith(err, runtime.close())
	}
	// The definition the session was created with is loaded afresh (design Q3=A:
	// a definition can only narrow, so the latest content never gives the
	// session more than it had) and its read_only pins the restored mode.
	agent, agentErr := restoredAgent(ctx, &runtime, model.Meta)
	if agentErr != nil {
		return acp.LoadSessionResponse{}, refuseWith(acp.NewInvalidParams(map[string]any{"sessionId": req.SessionId, "reason": agentErr.Error()}), runtime.close())
	}
	mode, locked := restoredMode(agent)
	// The session is opened (lock, registration, continue check) before anything
	// is replayed: a session another process has open is refused here and nothing
	// reaches the client. A session this connection already has open is the same
	// hosted session again.
	hosted, opened, refused := a.hostSession(runtime.Runner, req.SessionId)
	if refused != nil {
		return acp.LoadSessionResponse{}, refuseWith(refused, runtime.close())
	}
	// The current segment is replayed as notifications while the runtime (its
	// store) is still open; the boundaries are loadHistory's (personal.SegmentHistory),
	// so the client sees the view the next turn's model starts from (design
	// 2026-10-20, session/load replay).
	hist, histErr := runtime.Runner.SegmentHistory(ctx, string(req.SessionId))
	// The replay notes are client-facing text: they use the language of the
	// runtime this load opened (the process language, fixed at startup).
	a.setTranslator(runtime.Translator)
	// The option list is built before the runtime closes: it carries the
	// configured model catalog (session/set_config_option, design 2026-10-20).
	configOptions := sessionConfigOptions(&runtime, optionsView{Model: modelOrCurrent(restoredModel(model.Meta), &runtime), Mode: mode, Agent: agentName(agent), Agents: runtime.Agents, Locked: locked})
	if err := errors.Join(histErr, runtime.close()); err != nil {
		a.closeOpened(hosted, opened)
		return acp.LoadSessionResponse{}, err
	}
	if err := a.replayHistory(ctx, req.SessionId, hist); err != nil {
		a.closeOpened(hosted, opened)
		return acp.LoadSessionResponse{}, err
	}
	a.mu.Lock()
	current := a.sessions[req.SessionId]
	always := newSessionPolicy()
	if current != nil && current.always != nil {
		always = current.always
	}
	a.sessions[req.SessionId] = &sessionState{cwd: cwd, servers: servers, mode: mode, always: always, agent: agent, agentRecorded: agent != nil, model: restoredModel(model.Meta), host: hosted}
	a.sessions[req.SessionId].shared = a.newSessionShared(req.SessionId, a.sessions[req.SessionId])
	a.mu.Unlock()
	markReady(hosted)
	return acp.LoadSessionResponse{Modes: sessionModes(mode, locked), ConfigOptions: configOptions}, nil
}

func (a *Agent) SetSessionMode(_ context.Context, req acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	if req.ModeId != "default" && req.ModeId != "read_only" {
		return acp.SetSessionModeResponse{}, acp.NewInvalidParams(map[string]any{"modeId": req.ModeId})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	state := a.sessions[req.SessionId]
	if state == nil || state.cancel != nil {
		return acp.SetSessionModeResponse{}, acp.NewInvalidParams(map[string]any{"sessionId": req.SessionId})
	}
	// A read-only agent definition pins the session (design 2026-12-07 T4): the
	// default mode would grant write tools the definition took away.
	if req.ModeId == "default" && state.agentReadOnly() {
		return acp.SetSessionModeResponse{}, readOnlyAgentModeError(state)
	}
	state.mode = req.ModeId
	return acp.SetSessionModeResponse{}, nil
}

func (a *Agent) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	if a.connection() == nil {
		return acp.PromptResponse{}, fmt.Errorf("ACP connection is not ready")
	}
	a.mu.Lock()
	state := a.sessions[req.SessionId]
	// A session without a host (only a state a test builds by hand) cannot run a
	// turn: every turn goes through the hosted session.
	if state == nil || state.cancel != nil || state.host == nil {
		a.mu.Unlock()
		return acp.PromptResponse{}, acp.NewInvalidParams(map[string]any{"sessionId": req.SessionId})
	}
	// The images of the prompt are checked and scaled before the turn opens: a
	// broken or oversized picture is dropped here with its reason in the text,
	// and only an entirely empty prompt is refused.
	prompt, images, err := promptContent(req.Prompt, state.cwd)
	if err != nil {
		a.mu.Unlock()
		return acp.PromptResponse{}, err
	}
	// A hosted session's turn runs under its credentials: the hold of the session
	// lock (the per-prompt runtime is another Runner, which would otherwise wait
	// for the lock this session holds) and the hosted-session mark. The request's
	// own context stays the parent, so session/cancel and its values still reach
	// the turn.
	hosted := state.host
	if by, ok := host.TakenOverBy(hosted.Context()); ok {
		a.mu.Unlock()
		return acp.PromptResponse{}, a.takenOverError(req.SessionId, by)
	}
	turnCtx, cancel := hosted.Bind(ctx)
	// Busy from here, still under the lock: a takeover request is refused while the
	// turn runs (the registry shows it from BeginTurn on).
	hosted.Inbox().SetBusy(true)
	state.cancel = cancel
	// The first turn fixes the agent choice (session/set_config_option agent is
	// refused from now on, design 2026-12-07 T4).
	state.prompted = true
	cwd, readOnly := state.cwd, state.mode == "read_only"
	agent, agentRecorded := state.agent, state.agentRecorded
	always := state.always
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		state.cancel = nil
		a.mu.Unlock()
		hosted.Inbox().SetBusy(false)
		// A Close that began the exit during the turn is finished here, on the
		// goroutine that ran the turn (host.Session.ExitPending).
		if hosted.ExitPending() {
			hosted.Close(host.CloseExit)
		}
	}()

	// The prompt goes to the host as a follow-up input: with a turn running (or the
	// session exiting) it is not started, and the prompt is refused as before.
	if sub := hosted.Submit(host.Input{Text: prompt, Images: images, Mode: host.ModeFollowUp, Source: host.SourcePrompt}); sub.Disposition != host.DispositionStarted {
		return acp.PromptResponse{}, acp.NewInvalidParams(map[string]any{"sessionId": req.SessionId, "reason": "prompt active"})
	}
	// What `suga send` queued while the session was idle rides with this prompt's
	// turn (up to the merge limit, at the deepest hop depth of the batch); held
	// session messages stay held: only a person's own turn releases them, and an
	// ACP prompt is not one.
	queued := a.takeQueued(hosted)
	settled := false
	settleDeliveries := func(completed bool) {
		if !settled {
			settled = true
			hosted.Inbox().Settle(queued.Batch, nil, completed)
		}
	}
	defer settleDeliveries(false)

	hook := &permissionHook{conn: a.connection(), sessionID: req.SessionId, cwd: cwd, readOnly: readOnly,
		session: always, approval: a.approval, shared: state.shared}
	// Every turn opens a fresh runtime on the configured default model; the
	// session's own model (client select or restored meta) rides on the context.
	// The host makes it (TurnRunner) under the prompt's own context, with this
	// prompt's permission hook as its gate.
	prompted := &promptTurn{hook: hook}
	// The events of the turn (text, thoughts, tool calls and results) leave through
	// the session's front end, under this prompt's context.
	fe, _ := hosted.Frontend().(*acpFrontend)
	if fe != nil {
		fe.beginPrompt(turnCtx, prompted)
		defer fe.endPrompt()
	}
	hostTurn, err := hosted.BeginTurnOn(withPromptTurn(turnCtx, prompted), host.Input{
		Text: prompt, Images: images, Mode: host.ModeFollowUp, Source: host.SourcePrompt,
		Hops: queued.Input.Hops, Deliveries: queued.Input.Deliveries,
	})
	if err != nil {
		return acp.PromptResponse{}, err
	}
	// The turn ends with its wrap-up (the runtime closes, a Close that began during
	// the turn only completes after this).
	defer hostTurn.Finish()
	// `suga send --steer` messages go into this turn.
	hostTurn.SetSteerable(true)
	runtime := prompted.runtime
	// The definition the client selected is written to the session meta by the
	// first turn, so session/load and session/resume restore it.
	if err := a.recordAgentMeta(turnCtx, runtime, req.SessionId, state, agent, agentRecorded); err != nil {
		hostTurn.End(personal.RunResult{}, err)
		return acp.PromptResponse{}, errors.Join(err, prompted.closeErr)
	}
	hook.lookup = runtime.LookupTool
	hook.policy = runtime.Policy
	// The worker of this prompt is judged by this session's view (design D5): the
	// policy function of the runtime just opened and its tool lookup are recorded
	// on the shared state, and only those (no handle of the runtime itself).
	state.shared.setRuntime(runtime.Policy, runtime.LookupTool)
	// The confirmation question (memory write) is shown in the person's language.
	hook.translator = runtime.Translator
	a.setTranslator(runtime.Translator)
	window := runtime.ContextWindow
	if window <= 0 {
		window = appconfig.DefaultContextWindow
	}
	// The pictures of the prompt always ride along: the store keeps them in the
	// session's images directory even when this model cannot see, and the llm
	// layer turns their bytes into a text note (design 0.3, vision fallback).
	// The client is told once, as a thought so the notice stays out of the answer.
	if len(images) > 0 && runtime.Vision != nil && !runtime.Vision.CanSee() {
		note := trOrFallback(runtime.Translator).T("host.acp.vision_unsupported", map[string]any{"count": len(images)})
		if err := a.connection().SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: acp.UpdateAgentThoughtText(note)}); err != nil {
			hostTurn.End(personal.RunResult{}, err)
			return acp.PromptResponse{}, errors.Join(err, prompted.closeErr)
		}
	}
	// Budget metadata is carried by the final run_finished event. Keep it
	// separate from RunResult: ACP must not expand the personal run contract.
	var finalBudget *personal.BudgetSnapshot
	captureBudget := func(event personal.Event) {
		if event.Budget != nil {
			finalBudget = event.Budget
		}
		if event.Usage != nil && event.Usage.Budget != nil {
			finalBudget = event.Usage.Budget
		}
	}
	emit := func(ctx context.Context, event personal.Event) error {
		captureBudget(event)
		if event.Kind == "usage" && event.Usage != nil {
			return a.sendRunningUsage(ctx, req.SessionId, state, window, *event.Usage)
		}
		if event.Kind == "run_finished" && event.Usage != nil {
			return nil
		}
		if event.Kind == "plan" && event.Plan != nil {
			return a.connection().SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: planUpdate(event.Plan)})
		}
		if event.Kind == string(agentcore.StreamEventRetry) {
			// A thought, so the notice never becomes part of the answer text.
			return a.connection().SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: acp.UpdateAgentThoughtText(output.RetryNotice(runtime.Translator, event) + "\n")})
		}
		// Answer text, thoughts and tool calls are the front end's (acpFrontend.Event).
		return nil
	}
	result, runErr := hostTurn.Run(personal.RunRequest{SessionID: string(req.SessionId), Prompt: prompt, Images: images,
		PreInjected: deliverySteers(queued.Batch), Hops: queued.Input.Hops}, emit)
	hostTurn.CloseInput()
	// A turn that looks finished too early is only recorded in the trace here
	// (personal.CheckNudge): the client owns what happens next, so ACP neither
	// pushes the model back nor shows a hint. It is written before the runtime
	// closes the session store.
	for _, finding := range runtime.Runner.NudgeFindings(ctx, string(req.SessionId), result) {
		personal.RecordNudge(ctx, runtime.Runner, string(req.SessionId), personal.NudgeActionRecorded, finding)
	}
	// Read before End releases the turn's context. End closes the runtime and tells
	// the front end the turn is over.
	cancelled := hostTurn.Cancelled() || errors.Is(runErr, context.Canceled)
	hostTurn.End(result, runErr)
	closeErr := prompted.closeErr
	completed := runErr == nil && (result.State == personal.RunCompleted || result.State == personal.RunInputRequired)
	// The fate of what the turn carried reaches its senders now (the messages
	// inserted into it with --steer, then the queued ones).
	a.settleSteers(hosted, hostTurn, result, completed)
	settleDeliveries(completed)
	if cancelled {
		// A cancelled turn still consumed tokens; report them before returning.
		// The SDK cancels the request ctx on session/cancel, so detach from it
		// (bounded) or the notification could never be written.
		usageCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		usageErr := a.sendUsage(usageCtx, req.SessionId, state, window, result, finalBudget)
		stop()
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, errors.Join(closeErr, usageErr)
	}
	if err := a.sendUsage(ctx, req.SessionId, state, window, result, finalBudget); err != nil {
		return acp.PromptResponse{}, errors.Join(runErr, closeErr, err)
	}
	// Refused tool calls are tool errors and the turn continues (end_turn); only
	// a hook-level failure (no connection) still surfaces as a refusal error.
	if errors.Is(runErr, ErrPermissionDenied) || errors.Is(runErr, ErrReadOnly) {
		return acp.PromptResponse{StopReason: acp.StopReasonRefusal}, closeErr
	}
	if err := errors.Join(runErr, closeErr); err != nil {
		return acp.PromptResponse{}, promptError(err)
	}
	if (fe == nil || !fe.answerSent()) && result.Output != "" {
		if err := a.connection().SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: acp.UpdateAgentMessageText(result.Output)}); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	// personal.DenialLimit refusals in one turn end it: report refusal.
	if result.DenialLimitReached {
		return acp.PromptResponse{StopReason: acp.StopReasonRefusal}, nil
	}
	if result.Status == agentcore.RunYielded {
		return acp.PromptResponse{StopReason: acp.StopReasonMaxTurnRequests}, nil
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

// promptError turns a failed prompt into the JSON-RPC error the client sees.
// The SDK's own shape (Internal error, data.error with the text) is kept; when
// the turn died on a model request, the provider failure's class is added to
// the data as error_kind (llm.ErrorKind), so a client such as gofer can tell a
// cut stream from a request the provider refused - the same value the CLI
// writes on its stream-json error line. A failure without a model error (a
// storage or hook error, a cancelled turn) carries no error_kind and is
// reported as before. An exhausted quota whose provider named a reset time adds
// it as reset_at (llm.ResetAt), like the stream-json error line.
func promptError(err error) error {
	if kind := llm.ErrorKind(err); kind != "" {
		data := map[string]any{"error": err.Error(), "error_kind": kind}
		if reset := llm.ResetAt(err); reset != "" {
			data["reset_at"] = reset
		}
		return acp.NewInternalError(data)
	}
	return err
}

// sendUsage reports the final usage of a turn (completed or cancelled): the
// run total plus the session-cumulative total.
func (a *Agent) sendUsage(ctx context.Context, id acp.SessionId, state *sessionState, window int, result personal.RunResult, budget ...*personal.BudgetSnapshot) error {
	total, used := state.recordUsage(a, result)
	if err := a.connection().SessionUpdate(ctx, acp.SessionNotification{SessionId: id, Update: usageUpdate(result.RunUsage, total, used, window, budget...)}); err != nil {
		return fmt.Errorf("send usage update: %w", err)
	}
	return nil
}

// sendRunningUsage reports the usage after one model call in the middle of a
// turn, so clients (gofer budgets) see it before the turn ends.
func (a *Agent) sendRunningUsage(ctx context.Context, id acp.SessionId, state *sessionState, window int, u personal.UsageUpdate) error {
	used := u.LastInputTokens
	if used <= 0 {
		used = state.lastContextSize(a)
	}
	if err := a.connection().SessionUpdate(ctx, acp.SessionNotification{SessionId: id, Update: usageUpdate(u.Run, u.Session, used, window)}); err != nil {
		return fmt.Errorf("send usage update: %w", err)
	}
	return nil
}

// planUpdate maps an update_plan event onto an ACP plan update (full replace).
func planUpdate(plan *native.Plan) acp.SessionUpdate {
	entries := make([]acp.PlanEntry, 0, len(plan.Steps))
	for _, step := range plan.Steps {
		status := acp.PlanEntryStatusPending
		switch step.Status {
		case native.PlanInProgress:
			status = acp.PlanEntryStatusInProgress
		case native.PlanCompleted:
			status = acp.PlanEntryStatusCompleted
		}
		entries = append(entries, acp.PlanEntry{Content: step.Step, Status: status, Priority: acp.PlanEntryPriorityMedium})
	}
	return acp.UpdatePlan(entries...)
}

func (a *Agent) Cancel(_ context.Context, req acp.CancelNotification) error {
	a.mu.Lock()
	state := a.sessions[req.SessionId]
	var cancel context.CancelFunc
	if state != nil {
		cancel = state.cancel
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// sessionModes is the mode state a session response carries: a read-only agent
// definition pins it, so the default mode is not offered then (design
// 2026-12-07 T4).
func sessionModes(current acp.SessionModeId, locked bool) *acp.SessionModeState {
	values := modeValues(locked)
	modes := make([]acp.SessionMode, 0, len(values))
	for _, value := range values {
		modes = append(modes, acp.SessionMode{Id: acp.SessionModeId(value.Ref), Name: value.Name})
	}
	return &acp.SessionModeState{CurrentModeId: current, AvailableModes: modes}
}

// invalidParamsCode is the JSON-RPC error code of an invalid parameter
// (-32602), the class a session/load with a foreign cwd is refused with.
const invalidParamsCode = -32602

// cwdMismatchError is that refusal: the message names the directory the
// session belongs to and the one the client asked for, the data carries both
// for a client that maps the error itself.
func cwdMismatchError(sessionID acp.SessionId, sessionCwd, cwd string) *acp.RequestError {
	return acp.NewRequestError(invalidParamsCode,
		fmt.Sprintf("invalid params: session %s was created in %s, not in %s; "+
			"start a new session (session/new) to work in %s", sessionID, sessionCwd, cwd, cwd),
		map[string]any{"sessionId": sessionID, "sessionCwd": sessionCwd, "cwd": cwd})
}

func sessionInputs(cwd string, roots []string, mcpServers []acp.McpServer) (string, []mcp.ServerSettings, error) {
	if !filepath.IsAbs(cwd) || len(roots) != 0 {
		return "", nil, acp.NewInvalidParams(map[string]any{"cwd": cwd, "reason": "absolute cwd required; additional roots unsupported"})
	}
	servers, err := mcpSettings(mcpServers)
	if err != nil {
		return "", nil, err
	}
	return filepath.Clean(cwd), servers, nil
}

// promptContent turns the content blocks of one session/prompt into the text
// prompt and the in-memory image parts that ride with it (design 0.3, ACP
// second phase). Text, resource links and images keep their order; an image
// leaves the placeholder "[图片 N]" in the text (an unusable one names the
// reason instead, so the model knows what was meant to be there). Images go
// through the same checks and scaling as view_image; the failure of one picture
// never fails the turn — only a prompt with no text and no usable image is
// refused, so the client can tell the sender the request carried nothing.
func promptContent(blocks []acp.ContentBlock, cwd string) (string, []agentcore.ImagePart, error) {
	parts := make([]string, 0, len(blocks))
	images := make([]agentcore.ImagePart, 0, 4)
	// dropped counts unusable image blocks, but every image block takes the
	// next sequence number whether or not it loaded, so the placeholders keep
	// the order the client sent. textSent records a real text block: failure
	// notes alone are not content, so such a prompt is refused.
	dropped, seq, textSent := 0, 0, false
	for _, block := range blocks {
		switch {
		case block.Text != nil:
			textSent = true
			parts = append(parts, block.Text.Text)
		case block.Image != nil:
			seq++
			part, reason := promptImage(block.Image, cwd)
			if reason != "" {
				dropped++
				parts = append(parts, fmt.Sprintf("[图片 %d 不可用：%s]", seq, reason))
				continue
			}
			images = append(images, part)
			parts = append(parts, fmt.Sprintf("[图片 %d]", seq))
		case block.ResourceLink != nil:
			parts = append(parts, "Resource: "+block.ResourceLink.Uri)
		default:
			return "", nil, acp.NewInvalidParams(map[string]any{"prompt": "unsupported content block"})
		}
	}
	text := strings.Join(parts, "\n")
	if !textSent && len(images) == 0 {
		reason := "no usable content"
		if dropped > 0 {
			reason = "every image of the prompt failed to load"
		}
		return "", nil, acp.NewInvalidParams(map[string]any{"prompt": reason})
	}
	return text, images, nil
}

// promptImage loads one image content block the view_image way. The bytes may
// come as base64 data (possibly as a data URI), or the uri names a local file
// read with the same path rules as view_image (the session's workspace); a
// remote URL is refused: suga reads no network image. The reason names why the
// block cannot be used.
func promptImage(image *acp.ContentBlockImage, cwd string) (agentcore.ImagePart, string) {
	data, mime := image.Data, image.MimeType
	if image.Uri != nil && *image.Uri != "" {
		uri := *image.Uri
		switch {
		case strings.HasPrefix(uri, "http://"), strings.HasPrefix(uri, "https://"):
			return agentcore.ImagePart{}, "远程图片不支持（只接受本地文件路径或 data URI）"
		case strings.HasPrefix(uri, "data:"):
			// data:<mime>;base64,<payload> — the same bytes a data block carries.
			rest := strings.TrimPrefix(uri, "data:")
			semi, comma := strings.Index(rest, ";"), strings.Index(rest, ",")
			if semi <= 0 || comma < semi || !strings.Contains(rest[semi:comma+1], "base64") {
				return agentcore.ImagePart{}, "data URI 格式不支持（仅接受 data:<类型>;base64,<数据>）"
			}
			mime, data = rest[:semi], rest[comma+1:]
		default:
			fileData, name, err := native.ReadImageFile(cwd, nil, nil, uri)
			if err != nil {
				return agentcore.ImagePart{}, err.Error()
			}
			part, _, err := native.PrepareImage(fileData, name, native.DefaultImageMaxSide)
			if err != nil {
				return agentcore.ImagePart{}, err.Error()
			}
			return part, ""
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return agentcore.ImagePart{}, fmt.Sprintf("base64 解码失败：%v", err)
	}
	name := "ACP 图片"
	if mime != "" {
		name += " (" + mime + ")"
	}
	part, _, err := native.PrepareImage(decoded, name, native.DefaultImageMaxSide)
	if err != nil {
		return agentcore.ImagePart{}, err.Error()
	}
	return part, ""
}

func (*Agent) Authenticate(context.Context, acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, acp.NewMethodNotFound(acp.AgentMethodAuthenticate)
}
func (*Agent) Logout(context.Context, acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, acp.NewMethodNotFound(acp.AgentMethodLogout)
}
func (*Agent) DeleteSession(context.Context, acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionDelete)
}

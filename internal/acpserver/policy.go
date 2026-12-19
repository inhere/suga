package acpserver

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

var ErrPermissionDenied = errors.New("ACP tool permission denied")
var ErrReadOnly = errors.New("tool is unavailable in read_only mode")

// PolicyDecision is the wiring-neutral result of the shared approval policy.
// action is one of allow, ask, or deny; rule is the representative rule
// summary, and scope is the stable key used by ACP session rules. clamped
// reports an allow downgraded by ClampAllow (always false until trust mode
// reads it); pathProtected reports that the target is a protected control-plane
// path, so an always session rule must not allow it silently.
type PolicyDecision func(call agentcore.ToolCall, tool agentcore.Tool) (action, rule, scope string, clamped, pathProtected bool)

type sessionRule struct {
	action  string
	summary string
}

// sessionPolicy holds ACP's in-process always decisions. It deliberately has
// no persistence representation: a new ACP process starts with an empty set.
type sessionPolicy struct {
	mu    sync.Mutex
	next  int
	rules map[string]sessionRule
}

func newSessionPolicy() *sessionPolicy {
	return &sessionPolicy{rules: make(map[string]sessionRule)}
}

func (p *sessionPolicy) decide(scope string) (sessionRule, bool) {
	if p == nil || scope == "" {
		return sessionRule{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	rule, ok := p.rules[scope]
	return rule, ok
}

func (p *sessionPolicy) add(scope, action string) sessionRule {
	if p == nil || scope == "" {
		return sessionRule{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.rules == nil {
		p.rules = make(map[string]sessionRule)
	}
	p.next++
	rule := sessionRule{action: action, summary: fmt.Sprintf("session#%d %s action=%s", p.next, scope, action)}
	p.rules[scope] = rule
	return rule
}

// strength is shared by base policy and session rules: a deny can never be
// weakened by an allow_always decision, and an allow cannot weaken a deny.
func strength(action string) int {
	switch action {
	case "allow":
		return 1
	case "ask":
		return 2
	case "deny":
		return 3
	default:
		return 0
	}
}

// deniedError refuses a tool call: it matches tools.ErrDenied (so the approval
// layer returns it to the model as a tool error and observe records a denial)
// and keeps the ACP cause (ErrPermissionDenied / ErrReadOnly) reachable.
type deniedError struct{ cause error }

func (e *deniedError) Error() string   { return e.cause.Error() }
func (e *deniedError) Unwrap() []error { return []error{tools.ErrDenied, e.cause} }

// callState tracks one tool call between BeforeTool, Decide and finish.
type callState int

const (
	callPending    callState = iota // tool_call sent, not yet decided
	callInProgress                  // approved, in_progress sent
	callDenied                      // refused, failed sent
)

// pendingCall is what BeforeTool computed for the notification; Decide reuses
// it for the permission request so the diff is read once.
type pendingCall struct {
	state     callState
	kind      acp.ToolKind
	readTool  bool
	locations []acp.ToolCallLocation
	content   []acp.ToolCallContent
	rawInput  any
}

// permissionHook is the per-prompt ACP turn gate. As an agentcore.Hook it
// prepares the tool_call (BeforeTool); the notifications themselves (pending,
// then completed/failed with the result) go out through the front end's event
// output (announce, finish), in_progress and a refusal's failed from Decide; as a
// tools.Approver (Decide) it is the approval layer's policy: read_only
// refusals and RequestPermission for MCP/write tools.
type permissionHook struct {
	agentcore.NopHook
	conn      *acp.AgentSideConnection
	sessionID acp.SessionId
	cwd       string
	readOnly  bool
	sequence  uint64
	// lookup resolves a tool name in this runtime (set after it opens); the
	// announced kind and the read-only fast path come from the tool's
	// tools.Meta, so an MCP tool called "web_search" cannot pass for the
	// built-in read tool.
	lookup func(name string) agentcore.Tool
	// policy is supplied by wiring for real ACP sessions. A nil policy keeps
	// package-level compatibility tests on the historical read/ask behavior.
	policy  PolicyDecision
	session *sessionPolicy
	// approval is the process-wide tier; trust answers an unprotected ask
	// (clamped=false) without RequestPermission and skips memory confirmation.
	approval tools.ApprovalMode
	// translator renders the questions this hook asks the client (memory write
	// confirmation); set right after the runtime opens.
	translator i18n.Translator
	// shared is the session-level state (design D5): the external-origin set, the
	// last runtime's policy and the current mode live there, so a worker question
	// is judged by the session and not by this prompt's runtime alone.
	shared *sessionShared

	mu    sync.Mutex
	calls map[acp.ToolCallId]*pendingCall
}

var _ tools.Approver = (*permissionHook)(nil)

// Origin is the session-level external-origin set the worker's origin layer
// reads (SessionGate).
func (h *permissionHook) Origin() *tools.ExternalOrigin {
	if h.shared == nil {
		return nil
	}
	return h.shared.Origin()
}

// WorkerPolicy is the session-level worker judgement of this session
// (SessionGate); nil without a shared state.
func (h *permissionHook) WorkerPolicy() tools.WorkerPolicy {
	if h.shared == nil {
		return nil
	}
	return h.shared
}

// maxDiffBytes caps each side of a diff; larger files only report locations.
// The change itself is built by internal/diffview, which chat shows too.
const maxDiffBytes = diffview.MaxBytes

// BeforeTool prepares the call for the notification and the permission request
// (kind, locations, diff, rawInput; the call id when the model gave none). The
// tool_call notification itself is sent from the front end's event output
// (acpFrontend.Event -> announce), right after this hook, so it still comes
// before the permission request Decide makes. The permission decision happens
// later in Decide, inside the approval layer.
func (h *permissionHook) BeforeTool(_ context.Context, event *agentcore.ToolEvent, _ *agentcore.Control) error {
	if event == nil || event.Call == nil || h.conn == nil {
		return ErrPermissionDenied
	}
	call := event.Call
	if call.CallID == "" {
		h.mu.Lock()
		h.sequence++
		seq := h.sequence
		h.mu.Unlock()
		call.CallID = fmt.Sprintf("%s-%d", event.RunID, seq)
	}
	id := acp.ToolCallId(call.CallID)
	kind, readTool := toolKind(h.tool(call.Name))
	locations := toolLocations(h.cwd, call.Arguments)
	content := toolDiff(h.cwd, kind, locations, call.Arguments)
	h.mu.Lock()
	if h.calls == nil {
		h.calls = map[acp.ToolCallId]*pendingCall{}
	}
	h.calls[id] = &pendingCall{kind: kind, readTool: readTool, locations: locations, content: content, rawInput: toolRawInput(call.Arguments)}
	h.mu.Unlock()
	return nil
}

// announce sends the tool_call notification (status pending, with locations and
// diff) for a "tool_call" run event, from what BeforeTool prepared. The diff is
// sent in the initial tool_call and once more in the permission request (so the
// approver sees it); later status updates carry status only.
func (h *permissionHook) announce(ctx context.Context, ev personal.Event) error {
	if h.conn == nil {
		return nil
	}
	id := acp.ToolCallId(ev.CallID)
	h.mu.Lock()
	pending := h.calls[id]
	h.mu.Unlock()
	if pending == nil {
		return nil
	}
	if err := h.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: h.sessionID,
		Update:    acp.StartToolCall(id, callTitle(agentcore.ToolCall{Name: ev.ToolName, Arguments: ev.ToolArgs}), acp.WithStartKind(pending.kind), acp.WithStartStatus(acp.ToolCallStatusPending), acp.WithStartLocations(pending.locations), acp.WithStartContent(pending.content), acp.WithStartRawInput(pending.rawInput)),
	}); err != nil {
		return fmt.Errorf("send tool update: %w", err)
	}
	return nil
}

// Decide is the ACP approval policy. A refusal (read_only, reject, failed
// request) returns a deniedError: the model gets a tool error and the turn
// continues. A cancelled request (or cancelled turn) returns the ctx error,
// which aborts the turn.
func (h *permissionHook) Decide(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool) error {
	if h.conn == nil {
		return &deniedError{cause: ErrPermissionDenied}
	}
	id := acp.ToolCallId(call.CallID)
	h.mu.Lock()
	pending := h.calls[id]
	h.mu.Unlock()
	if pending == nil {
		// Not announced by BeforeTool (should not happen): classify here.
		kind, readTool := toolKind(h.tool(call.Name))
		pending = &pendingCall{kind: kind, readTool: readTool, locations: toolLocations(h.cwd, call.Arguments)}
		pending.content = toolDiff(h.cwd, kind, pending.locations, call.Arguments)
		pending.rawInput = toolRawInput(call.Arguments)
		h.mu.Lock()
		if h.calls == nil {
			h.calls = map[acp.ToolCallId]*pendingCall{}
		}
		h.calls[id] = pending
		h.mu.Unlock()
	}
	kind, readTool := pending.kind, pending.readTool
	if tools.IsMCP(tool) {
		// MCP: the announced kind follows the server's readOnlyHint, but never the
		// read fast path — the declaration is the server's claim, so the permission
		// request is still sent and read_only mode still refuses the call.
		kind, _ = toolKind(tool) // the kind only; the read fast path stays off
		readTool = false
	} else if tools.MetaOf(tool).AgentState {
		// Agent-state tools pass even in read_only mode: the tool decides
		// itself whether the write is allowed. Checked before the read-only
		// refusal below; MCP tools never take this path.
		readTool = true
	}
	action, rule, scope, sessionHit, clamped := h.decide(call, tool, readTool)
	if rule != "" {
		if sessionHit {
			tools.ReportRule(ctx, rule, scope)
		} else {
			tools.ReportRule(ctx, rule, "")
		}
	}
	if action == "deny" {
		return h.deny(ctx, id, pending, ErrPermissionDenied)
	}
	if h.readOnly && !readTool {
		return h.deny(ctx, id, pending, ErrReadOnly)
	}
	if action == "allow" {
		if sessionHit {
			tools.ReportApproval(ctx, tools.ApprovedAlways, 0)
		} else if h.approval == tools.ApprovalModeTrust && rule == "" && !readTool {
			// ACP's non-trust default for native and MCP calls is ask, so a rule-less
			// allow of a non-read tool under trust was opened by the tier.
			tools.ReportApproval(ctx, tools.ApprovedByTrust, 0)
		}
		return h.approve(ctx, pending, id)
	}
	if action != "ask" {
		return h.deny(ctx, id, pending, ErrPermissionDenied)
	}
	if h.approval == tools.ApprovalModeTrust && !clamped {
		// trust: the ask is not a protected-path downgrade, so no client question.
		// (deny, read_only and protected asks were handled or stay below.)
		tools.ReportApproval(ctx, tools.ApprovedByTrust, 0)
		return h.approve(ctx, pending, id)
	}

	asked := time.Now()
	decision, err := h.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: h.sessionID,
		ToolCall: acp.ToolCallUpdate{
			ToolCallId: id,
			Title:      acp.PatchSet(callTitle(call)),
			Kind:       acp.PatchSet(kind),
			Locations:  patchList(pending.locations),
			Content:    patchList(pending.content),
			RawInput:   rawInputPatch(pending.rawInput),
			Status:     acp.PatchSet(acp.ToolCallStatusPending),
		},
		Options: []acp.PermissionOption{
			{Kind: acp.PermissionOptionKindAllowOnce, Name: "Allow once", OptionId: "allow"},
			{Kind: acp.PermissionOptionKindAllowAlways, Name: "Allow always", OptionId: "allow_always"},
			{Kind: acp.PermissionOptionKindRejectOnce, Name: "Reject", OptionId: "reject"},
			{Kind: acp.PermissionOptionKindRejectAlways, Name: "Reject always", OptionId: "reject_always"},
		},
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr // the turn was cancelled while asking
		}
		return h.deny(ctx, id, pending, fmt.Errorf("%w: %v", ErrPermissionDenied, err))
	}
	if decision.Outcome.Cancelled != nil {
		return context.Canceled
	}
	selected := ""
	if decision.Outcome.Selected != nil {
		selected = string(decision.Outcome.Selected.OptionId)
	}
	switch selected {
	case "allow":
		tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, time.Since(asked))
	case "allow_always":
		sessionRule := h.session.add(scope, "allow")
		if sessionRule.summary != "" {
			tools.ReportRule(ctx, sessionRule.summary, scope)
		}
		tools.ReportApprovalAnswer(ctx, tools.ApprovedAlways, time.Since(asked))
	case "reject_always":
		sessionRule := h.session.add(scope, "deny")
		if sessionRule.summary != "" {
			tools.ReportRule(ctx, sessionRule.summary, scope)
		}
		tools.ReportApproval(ctx, tools.AskedAndDenied, time.Since(asked))
		return h.deny(ctx, id, pending, ErrPermissionDenied)
	default:
		tools.ReportApproval(ctx, tools.AskedAndDenied, time.Since(asked))
		return h.deny(ctx, id, pending, ErrPermissionDenied)
	}
	return h.approve(ctx, pending, id)
}

func (h *permissionHook) decide(call agentcore.ToolCall, tool agentcore.Tool, readTool bool) (action, rule, scope string, sessionHit, clamped bool) {
	if h.policy == nil {
		if readTool {
			return "allow", "", call.Name, false, false
		}
		return "ask", "", call.Name, false, false
	}
	var pathProtected bool
	action, rule, scope, clamped, pathProtected = h.policy(call, tool)
	if scope == "" {
		scope = call.Name
	}
	if strength(action) == 0 {
		return "deny", rule, scope, false, clamped
	}
	// An always-allow rule is keyed by scope (a root file gives "file_write:**"), so
	// it would also cover .git or .suga. A protected target never takes a session
	// allow: it keeps the policy result (ask). A session deny still applies.
	if sessionRule, ok := h.session.decide(scope); ok && !(pathProtected && sessionRule.action == "allow") &&
		(rule == "" || strength(sessionRule.action) >= strength(action)) {
		return sessionRule.action, sessionRule.summary, scope, true, clamped
	}
	return action, rule, scope, false, clamped
}

func (h *permissionHook) approve(ctx context.Context, pending *pendingCall, id acp.ToolCallId) error {
	h.mu.Lock()
	pending.state = callInProgress
	h.mu.Unlock()
	return h.toolStatus(ctx, id, acp.ToolCallStatusInProgress)
}

// deny marks the call refused, reports status failed and returns the refusal.
func (h *permissionHook) deny(ctx context.Context, id acp.ToolCallId, pending *pendingCall, cause error) error {
	h.mu.Lock()
	pending.state = callDenied
	h.mu.Unlock()
	_ = h.toolStatus(ctx, id, acp.ToolCallStatusFailed)
	return &deniedError{cause: cause}
}

// finish closes the call for a "tool_result" run event: completed when it ran,
// nothing more when it was refused (failed was already sent), failed when it
// never reached approval (unknown tool, or an unloaded deferred tool answered by
// visibility). The result text rides on the closing update as content (redacted
// and cut like rawInput strings).
func (h *permissionHook) finish(ctx context.Context, ev personal.Event) error {
	if h.conn == nil {
		return nil
	}
	id := acp.ToolCallId(ev.CallID)
	h.mu.Lock()
	pending := h.calls[id]
	delete(h.calls, id)
	h.mu.Unlock()
	switch {
	case pending == nil || pending.state == callInProgress:
		return h.toolStatus(ctx, id, acp.ToolCallStatusCompleted, resultContent(ev.Text)...)
	case pending.state == callDenied:
		return nil
	default:
		return h.toolStatus(ctx, id, acp.ToolCallStatusFailed, resultContent(ev.Text)...)
	}
}

// maxToolResultRunes bounds the result content of a tool_call_update (in runes).
const maxToolResultRunes = 8000

// resultContent is the content of a tool result for the client: the text with
// secrets masked by the same redact.Secrets the trace uses, cut at
// maxToolResultRunes; none for an empty result.
func resultContent(text string) []acp.ToolCallContent {
	if text == "" {
		return nil
	}
	text = redact.Secrets(text)
	if r := []rune(text); len(r) > maxToolResultRunes {
		text = string(r[:maxToolResultRunes]) + "…[truncated]"
	}
	return []acp.ToolCallContent{acp.ToolContent(acp.TextBlock(text))}
}

// toolStatus sends a tool_call_update with a status (and, for a closing update,
// the result content); all other fields are optional in ACP and were already
// delivered by the initial tool_call.
func (h *permissionHook) toolStatus(ctx context.Context, id acp.ToolCallId, status acp.ToolCallStatus, content ...acp.ToolCallContent) error {
	opts := []acp.ToolCallUpdateOpt{acp.WithUpdateStatus(status)}
	if len(content) > 0 {
		opts = append(opts, acp.WithUpdateContent(content))
	}
	return h.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: h.sessionID,
		Update:    acp.UpdateToolCall(id, opts...),
	})
}

// toolLocations resolves the path argument exactly like the native file tools
// (native.ResolveSandboxedPath) and keeps a line hint only when one is given.
func toolLocations(cwd string, args map[string]any) []acp.ToolCallLocation {
	if args == nil {
		return nil
	}
	path, _ := args["path"].(string)
	if path == "" {
		path, _ = args["file_path"].(string)
	}
	if path == "" {
		path, _ = args["dir"].(string)
	}
	if path == "" {
		// file_read with paths: point at every file inside the workspace.
		list, err := native.ReadPathList(map[string]any{"paths": args["paths"]})
		if err != nil {
			return nil
		}
		var locations []acp.ToolCallLocation
		for _, p := range list {
			if resolved, err := native.ResolveSandboxedPath(cwd, p); err == nil {
				locations = append(locations, acp.ToolCallLocation{Path: resolved})
			}
		}
		return locations
	}
	resolved, err := native.ResolveSandboxedPath(cwd, path)
	if err != nil {
		return nil // the tool will reject this path; nothing to point at
	}
	location := acp.ToolCallLocation{Path: resolved}
	for _, key := range []string{"line", "line_number"} {
		if line, ok := args[key].(int); ok && line > 0 {
			location.Line = acp.Ptr(int64(line))
			break
		}
		if line, ok := args[key].(float64); ok && line > 0 {
			location.Line = acp.Ptr(int64(line))
			break
		}
	}
	return []acp.ToolCallLocation{location}
}

// toolDiff records the proposed replacement for file_write (content) or
// file_edit (old file with the replacement applied) without reading outside
// the workspace. The change is built by internal/diffview, the same
// construction chat previews with, so both show the same old and new text.
// It never blocks: only regular files within maxDiffBytes are read, and binary
// or oversized content yields no diff (locations are still reported).
func toolDiff(cwd string, kind acp.ToolKind, locations []acp.ToolCallLocation, args map[string]any) []acp.ToolCallContent {
	if kind != acp.ToolKindEdit || len(locations) == 0 || args == nil {
		return nil
	}
	// A file call announced as an edit is file_write (its content argument) or
	// file_edit (old_string/new_string or edits): the same distinction the tool
	// makes by the arguments it carries.
	name := diffview.ToolWrite
	if _, isEdit := args["old_string"]; isEdit {
		name = diffview.ToolEdit
	} else if _, multi := args["edits"]; multi {
		name = diffview.ToolEdit
	}
	change, ok := diffview.At(cwd, name, locations[0].Path, args)
	if !ok || change.New == nil {
		return nil
	}
	return []acp.ToolCallContent{{Diff: &acp.ToolCallContentDiff{
		Type: "diff", Path: change.Path, OldText: change.Old, NewText: *change.New,
	}}}
}

// tool resolves name in this runtime; nil when unknown or without lookup.
func (h *permissionHook) tool(name string) agentcore.Tool {
	if h.lookup == nil {
		return nil
	}
	return h.lookup(name)
}

// acpKinds maps the neutral tool categories onto ACP tool kinds.
var acpKinds = map[tools.Category]acp.ToolKind{
	tools.CategoryRead:    acp.ToolKindRead,
	tools.CategoryEdit:    acp.ToolKindEdit,
	tools.CategoryDelete:  acp.ToolKindDelete,
	tools.CategoryExecute: acp.ToolKindExecute,
	tools.CategorySearch:  acp.ToolKindSearch,
	tools.CategoryFetch:   acp.ToolKindFetch,
	tools.CategoryThink:   acp.ToolKindThink,
}

// toolKind returns the ACP kind of tool and whether it is read-only (runs
// without a permission request, also in read_only mode). Unknown tools, MCP
// tools and tools that declare nothing are Other and require permission; an MCP
// tool is announced as Read when its server declares annotations.readOnlyHint
// (a destructive claim wins and keeps Other), but it is never a read-only tool
// for the approval layer.
// callTitle is the title of a tool call in the client: the tool name, or for
// the agent tool its task description ("agent: find callers of Foo").
func callTitle(call agentcore.ToolCall) string {
	if call.Name == "agent" {
		if desc, _ := call.Arguments["description"].(string); strings.TrimSpace(desc) != "" {
			return "agent: " + strings.TrimSpace(desc)
		}
	}
	return call.Name
}

func toolKind(tool agentcore.Tool) (acp.ToolKind, bool) {
	if tools.IsMCP(tool) {
		// A server-declared readOnlyHint is reported to the client (gofer
		// auto-allows kind=read); the second result stays false so the permission
		// request is still sent and suga's own approval layers never skip it.
		if annotations, ok := mcp.AnnotationsOf(tool); ok && annotations.SafeReadOnly() {
			return acp.ToolKindRead, false
		}
		return acp.ToolKindOther, false
	}
	meta := tools.MetaOf(tool)
	kind, ok := acpKinds[meta.Category]
	if !ok {
		kind = acp.ToolKindOther
	}
	return kind, meta.ReadOnly
}

// mcpSettings normalizes the MCP servers of one session into the settings the
// runtime starts. Both the stdio and the HTTP shape of the protocol are
// accepted; a server must declare exactly one of them with a unique name.
// Headers given by the ACP client are passed through as they are: suga expands
// ${VAR} only for its own configuration file, so a remote client cannot read
// the host environment through this path.
func mcpSettings(servers []acp.McpServer) ([]mcp.ServerSettings, error) {
	settings := make([]mcp.ServerSettings, 0, len(servers))
	seen := make(map[string]bool)
	for _, server := range servers {
		switch {
		case server.Stdio != nil && server.Http != nil:
			return nil, acp.NewInvalidParams(map[string]any{"mcpServers": "server needs exactly one of stdio or http"})
		case server.Stdio != nil:
			setting, err := stdioMCPSetting(server.Stdio, seen)
			if err != nil {
				return nil, err
			}
			settings = append(settings, setting)
		case server.Http != nil:
			setting, err := httpMCPSetting(server.Http, seen)
			if err != nil {
				return nil, err
			}
			settings = append(settings, setting)
		default:
			return nil, acp.NewInvalidParams(map[string]any{"mcpServers": "server needs a stdio or http transport"})
		}
	}
	return settings, nil
}

// stdioMCPSetting maps the protocol's stdio server onto ServerSettings.
func stdioMCPSetting(stdio *acp.McpServerStdio, seen map[string]bool) (mcp.ServerSettings, error) {
	name, command := strings.TrimSpace(stdio.Name), strings.TrimSpace(stdio.Command)
	if name == "" || command == "" || seen[name] {
		return mcp.ServerSettings{}, acp.NewInvalidParams(map[string]any{"mcpServers": "server needs unique name and command"})
	}
	seen[name] = true
	env := make(map[string]string, len(stdio.Env))
	for _, variable := range stdio.Env {
		if strings.TrimSpace(variable.Name) == "" {
			return mcp.ServerSettings{}, acp.NewInvalidParams(map[string]any{"mcpServers": "environment variable name is required"})
		}
		env[variable.Name] = variable.Value
	}
	return mcp.ServerSettings{ID: name, Command: command, Args: append([]string(nil), stdio.Args...), Env: env, Transport: mcp.TransportStdio}, nil
}

// httpMCPSetting maps the protocol's HTTP server onto ServerSettings.
func httpMCPSetting(httpServer *acp.McpServerHttpInline, seen map[string]bool) (mcp.ServerSettings, error) {
	name, serverURL := strings.TrimSpace(httpServer.Name), strings.TrimSpace(httpServer.Url)
	if name == "" || serverURL == "" || seen[name] {
		return mcp.ServerSettings{}, acp.NewInvalidParams(map[string]any{"mcpServers": "server needs unique name and url"})
	}
	parsed, err := url.Parse(serverURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return mcp.ServerSettings{}, acp.NewInvalidParams(map[string]any{"mcpServers": "http server url needs an http or https scheme"})
	}
	seen[name] = true
	headers := make(map[string]string, len(httpServer.Headers))
	for _, header := range httpServer.Headers {
		if strings.TrimSpace(header.Name) == "" {
			return mcp.ServerSettings{}, acp.NewInvalidParams(map[string]any{"mcpServers": "http header name is required"})
		}
		headers[header.Name] = header.Value
	}
	return mcp.ServerSettings{ID: name, URL: serverURL, Headers: headers, Transport: mcp.TransportStreamableHTTP}, nil
}

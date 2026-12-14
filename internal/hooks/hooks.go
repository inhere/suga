// Package hooks runs the user-configured hook command for chat events.
//
// Each event runs hooks.command once with the event as one JSON line on stdin.
// Events follow the Claude Code hook format (SessionStart, UserPromptSubmit,
// PostToolUse, Stop, SessionEnd) plus the suga-specific Interrupt, sent when the
// person types while a Stop call is still waiting. The command answers on stdout
// with optional JSON ({"decision","reason","hookSpecificOutput":{"additionalContext"}});
// a Stop answer with decision "block" and a reason starts a new turn with that
// reason as input. Anything on stderr is shown to the person as a notice.
// Failures are logged and never stop the chat.
package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	gkconfig "github.com/gookit/config/v2"

	appconfig "github.com/inhere/suga/internal/config"
	agentcoreapi "github.com/inhere/suga/pkg/agentcore/api"
)

// Event is one hook invocation payload.
type Event struct {
	Name           string `json:"hook_event_name"`
	SessionID      string `json:"session_id"`
	CWD            string `json:"cwd"`
	TranscriptPath string `json:"transcript_path,omitempty"`
	Source         string `json:"source,omitempty"`
	Prompt         string `json:"prompt,omitempty"`
	// Injected marks a UserPromptSubmit whose input did not come from terminal typing
	// (Stop-block reply/notification or a local-socket delivery). Omitted when false.
	Injected       bool           `json:"injected,omitempty"`
	LastAssistant  string         `json:"last_assistant_message,omitempty"`
	StopHookActive bool           `json:"stop_hook_active"`
	ToolName       string         `json:"tool_name,omitempty"`
	ToolInput      map[string]any `json:"tool_input,omitempty"`
	ToolOutput     string         `json:"tool_output,omitempty"`
}

// Response is the decoded hook answer.
type Response struct {
	Decision          string
	Reason            string
	AdditionalContext string
	// Notice is a one-line message the hook command wants the person at this
	// terminal to see (e.g. the session was taken over elsewhere). The command
	// prints it on its stderr, so the client captures that stream.
	Notice string
	// UpdatedInput replaces the arguments of the call (PreToolUse); nil keeps them.
	UpdatedInput map[string]any
	// Runs records the command executions behind this answer, in the order they
	// ran. A single entry reports one run per call, a failed one included.
	Runs []EntryRun
}

// EntryRun is the record of one hook command execution: which configured entry
// ran, what program it was, how long it took, what it answered and how it failed.
// Response holds the answer of that one command, never the merged answer, and is
// empty when the command failed.
type EntryRun struct {
	Entry    int
	Program  string
	Duration time.Duration
	Response Response
	Err      error
}

// Result is the outcome of a Stop wait.
type Result struct {
	Response Response
	Err      error
}

// Wait is a pending Stop hook call.
type Wait interface {
	Done() <-chan Result
	// Interrupt ends the wait. It returns a reply that had already been received
	// (Stop block) but not yet consumed, so the caller can still deliver it.
	Interrupt(context.Context) string
}

// Client calls the hook command.
type Client interface {
	Call(context.Context, Event) Response
	StartStop(context.Context, Event) Wait
	// PostToolName reports whether a PostToolUse event is sent for the tool,
	// and the tool name to put in it.
	PostToolName(tool string) (string, bool)
}

// ToolGate is the pre-run part of a Client: the PreToolUse event, whose answer
// can refuse the call or replace its arguments. PreTool reports a failure of the
// command (a timeout, a non-zero exit, an unreadable answer) as an error instead
// of swallowing it like Call does: the answer decides whether a call runs, so a
// broken hook has to fail closed.
type ToolGate interface {
	PreTool(ctx context.Context, event Event) (Response, error)
	// PreToolName reports whether a PreToolUse event is sent for the tool, and
	// the tool name to put in it.
	PreToolName(tool string) (string, bool)
}

// GateOf returns the PreToolUse part of client; nil when it has none.
func GateOf(client Client) ToolGate {
	gate, _ := client.(ToolGate)
	return gate
}

const defaultTimeoutMS = 3000

// ErrTimedOut marks a hook that ran into its own bound (hooks.timeout_ms, or
// stop_wait_sec+2 for Stop) instead of failing: a long Stop wait that reaches its
// configured end is the normal way such a wait ends, so callers record it apart
// from a hook command that failed (issue my-tools-4x8a).
var ErrTimedOut = errors.New("hook timed out")

// timeoutError is the hook's own bound running out. It unwraps to ErrTimedOut and
// to the context error (a cancel is what the parent usually reports), so a caller
// can tell a timeout from a failure and still see the cause.
type timeoutError struct {
	after time.Duration
	cause error
}

func (e *timeoutError) Error() string {
	return fmt.Sprintf("hook command timed out after %s: %v", e.after, e.cause)
}

func (e *timeoutError) Unwrap() []error { return []error{ErrTimedOut, e.cause} }

// backgroundStopTimeout is the hook's own bound on a background Stop: longer
// than any tasks.max_duration, which ends it first.
const backgroundStopTimeout = 7 * 24 * time.Hour

// StopBackground reports hooks.stop_background: chat runs the Stop hook as a
// background task that typing does not interrupt; a block reply reaches the
// model as a task notice (and wakes an idle chat).
func StopBackground() bool { return gkconfig.Bool("hooks.stop_background", false) }

// commandClient runs the configured argv once per event, the event JSON on stdin.
type commandClient struct {
	argv     []string
	stopArgs []string
	timeout  time.Duration
	// stopTimeout bounds the local wait for a Stop call.
	stopTimeout time.Duration
	postTool    PostToolFilter
	preTool     PreToolFilter
	// extraEnv adds the variables suga exports to the hook command (the session
	// and turn of the call); nil leaves the inherited environment alone.
	extraEnv func(context.Context) []string
	// dir is the working directory of the hook process; empty inherits suga's.
	dir string
	// entry is the position of the client in the configuration: 0 is the
	// compatible hooks.command, a hooks.commands entry is its index plus 1.
	entry int
	// program is the base name of argv[0], reported in every EntryRun.
	program string
}

// Option configures the client New returns.
type Option func(*commandClient)

// WithExtraEnv adds the variables suga exports to the hook command (the
// session, its short name and the turn, see wiring's sessionEnvProvider). They
// are read at every call, so a session switch is followed.
func WithExtraEnv(fn func(context.Context) []string) Option {
	return func(c *commandClient) { c.extraEnv = fn }
}

// WithDir runs the hook command in dir (a session directory) instead of the
// working directory suga itself was started in. Empty keeps the inherited one.
func WithDir(dir string) Option {
	return func(c *commandClient) { c.dir = dir }
}

// PostToolFilter selects the tools that send PostToolUse and the name they are sent as.
type PostToolFilter struct {
	// Tools are tool name globs (path.Match); empty sends no PostToolUse at all.
	Tools []string
	// Name replaces the tool name in the event; empty keeps the original.
	Name string
}

// PreToolFilter selects the tools that are announced with PreToolUse (the same
// shape as PostToolFilter).
type PreToolFilter struct {
	// Tools are tool name globs (path.Match); empty sends no PreToolUse at all.
	Tools []string
	// Name replaces the tool name in the event; empty keeps the original.
	Name string
}

// Match reports whether tool sends PreToolUse and the name to send.
func (f PreToolFilter) Match(tool string) (string, bool) {
	return PostToolFilter(f).Match(tool)
}

// Match reports whether tool sends PostToolUse and the name to send.
func (f PostToolFilter) Match(tool string) (string, bool) {
	for _, pattern := range f.Tools {
		if ok, _ := path.Match(pattern, tool); ok {
			if f.Name != "" {
				return f.Name, true
			}
			return tool, true
		}
	}
	return "", false
}

// New returns the hook client for the current configuration, or nil when hooks
// are disabled: hooks.command is unset or empty, or SUGA_HOOKS=off (tests use it
// so a local `go test` never runs a developer's configured hook command).
// Configuration keys:
//   - hooks.command: argv list, executed directly (never through a shell)
//   - hooks.timeout_ms: timeout of every non-Stop event (default 3000)
//   - hooks.stop_args: argv appended only to the Stop event
//   - hooks.stop_wait_sec: Stop waits up to stop_wait_sec+2 seconds; 0 uses timeout_ms
//     (with stop_background: no limit of its own, tasks.max_duration applies)
//   - hooks.stop_background: run Stop as a background task (see StopBackground)
//   - hooks.post_tool_use.tools / .name: PostToolUse tool globs and the name sent
//   - hooks.commands: extra hook entries ({command, timeout_ms}) run as a pipeline
//     (see pipeline.go) next to or instead of hooks.command
//
// opts add what the caller knows (WithExtraEnv: the session variables of the
// command's environment). They apply to the compatible command and to every
// hooks.commands entry.
func New(opts ...Option) (Client, error) {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SUGA_HOOKS")), "off") {
		return nil, nil
	}
	timeoutMS := gkconfig.Int("hooks.timeout_ms", defaultTimeoutMS)
	if timeoutMS <= 0 {
		timeoutMS = defaultTimeoutMS
	}
	timeout := time.Duration(timeoutMS) * time.Millisecond

	argv, err := stringList("hooks.command")
	if err != nil {
		return nil, err
	}
	var compat *commandClient
	compatWaiting := false
	if len(argv) > 0 {
		compat, err = newCompatClient(argv, timeout, opts)
		if err != nil {
			return nil, err
		}
		// compatWaiting: a Stop that is bounded by its own long wait instead of
		// answering at once, so a pipeline runs it as a second phase.
		compatWaiting = gkconfig.Int("hooks.stop_wait_sec", 0) > 0 || StopBackground()
	}

	entries, err := appconfig.ReadHookEntries()
	if err != nil {
		return nil, err
	}
	if compat == nil && len(entries) == 0 {
		return nil, nil
	}
	if len(entries) == 0 {
		return compat, nil
	}
	clients := make([]*commandClient, 0, len(entries))
	for index, entry := range entries {
		entryTimeout := time.Duration(entry.TimeoutMS) * time.Millisecond
		if entry.TimeoutMS <= 0 {
			// An entry without timeout_ms follows the hooks.timeout_ms default.
			entryTimeout = timeout
		}
		client := &commandClient{
			argv: entry.Command, timeout: entryTimeout, stopTimeout: entryTimeout,
			entry: index + 1, program: filepath.Base(entry.Command[0]),
		}
		for _, opt := range opts {
			opt(client)
		}
		clients = append(clients, client)
	}
	return newPipeline(compat, clients, compatWaiting), nil
}

// newCompatClient builds the client of the single hooks.command. Its companion
// keys are read here only: without hooks.command they stay unparsed, so a stale
// hooks.stop_args or tool filter never keeps a hooks.commands setup from starting.
func newCompatClient(argv []string, timeout time.Duration, opts []Option) (*commandClient, error) {
	if strings.TrimSpace(argv[0]) == "" {
		return nil, fmt.Errorf("hooks.command: the program name is empty")
	}
	stopArgs, err := stringList("hooks.stop_args")
	if err != nil {
		return nil, err
	}
	tools, err := stringList("hooks.post_tool_use.tools")
	if err != nil {
		return nil, err
	}
	preTools, err := stringList("hooks.pre_tool_use.tools")
	if err != nil {
		return nil, err
	}
	// The two keys are checked apart: a bad glob in one must name that key,
	// not the other one.
	if err := checkToolGlobs("hooks.post_tool_use.tools", tools); err != nil {
		return nil, err
	}
	if err := checkToolGlobs("hooks.pre_tool_use.tools", preTools); err != nil {
		return nil, err
	}
	stopTimeout := timeout
	// The extra 2s lets a command that waits stop_wait_sec answer before it is killed.
	if waitSec := gkconfig.Int("hooks.stop_wait_sec", 0); waitSec > 0 {
		stopTimeout = time.Duration(waitSec+2) * time.Second
	} else if StopBackground() {
		// A background Stop (a full test run, say) is bounded by the task
		// manager's tasks.max_duration instead.
		stopTimeout = backgroundStopTimeout
	}
	client := &commandClient{
		argv: argv, stopArgs: stopArgs, timeout: timeout, stopTimeout: stopTimeout,
		entry:    0,
		program:  filepath.Base(argv[0]),
		postTool: PostToolFilter{Tools: tools, Name: strings.TrimSpace(gkconfig.String("hooks.post_tool_use.name"))},
		preTool:  PreToolFilter{Tools: preTools, Name: strings.TrimSpace(gkconfig.String("hooks.pre_tool_use.name"))},
	}
	for _, opt := range opts {
		opt(client)
	}
	return client, nil
}

// checkToolGlobs rejects an empty or unparsable tool name glob of key, naming
// the key it came from (the key decides which events send a tool name).
func checkToolGlobs(key string, patterns []string) error {
	for _, pattern := range patterns {
		if strings.TrimSpace(pattern) == "" {
			return fmt.Errorf("%s contains an empty glob", key)
		}
		if _, err := path.Match(pattern, "sample"); err != nil {
			return fmt.Errorf("%s glob %q: %w", key, pattern, err)
		}
	}
	return nil
}

// stringList reads an optional list of strings from the config.
func stringList(key string) ([]string, error) {
	raw := gkconfig.Get(key)
	if raw == nil {
		return nil, nil
	}
	switch value := raw.(type) {
	case []string:
		return append([]string(nil), value...), nil
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s must be a list of strings", key)
			}
			out = append(out, text)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s must be a list of strings", key)
	}
}

func (h *commandClient) PostToolName(tool string) (string, bool) { return h.postTool.Match(tool) }

func (h *commandClient) PreToolName(tool string) (string, bool) { return h.preTool.Match(tool) }

// PreTool asks the command about one call before it runs. A timeout, a failed
// command or an unreadable answer is returned as an error (never as an empty
// allow), so the caller refuses the call.
func (h *commandClient) PreTool(ctx context.Context, event Event) (Response, error) {
	return h.call(ctx, event, false)
}

func (h *commandClient) Call(ctx context.Context, event Event) Response {
	response, err := h.call(ctx, event, false)
	if err != nil {
		slog.Warn("hook command failed", "event", event.Name, "err", err)
	}
	return response
}

func (h *commandClient) StartStop(ctx context.Context, event Event) Wait {
	waitCtx, cancel := context.WithCancel(ctx)
	done := make(chan Result, 1)
	wait := &stopWait{call: h.Call, event: event, cancel: cancel, done: done}
	go func() {
		response, err := h.call(waitCtx, event, true)
		switch {
		case err == nil:
		case waitCtx.Err() != nil, errors.Is(err, ErrTimedOut):
			// Cancelled on purpose (the user typed, or chat is exiting) or ended by
			// its own stop_wait_sec bound: the kill error is expected and, on
			// Windows, often "Access is denied" for a child that already exited.
			// Neither is worth a warning on the prompt.
			slog.Debug("stop hook ended without a reply", "event", event.Name, "err", err)
		default:
			slog.Warn("hook command failed", "event", event.Name, "err", err)
		}
		done <- Result{Response: response, Err: err}
		close(done)
	}()
	return wait
}

func (h *commandClient) call(parent context.Context, event Event, stop bool) (Response, error) {
	start := time.Now()
	timeout := h.timeout
	args := append([]string(nil), h.argv[1:]...)
	if stop {
		timeout = h.stopTimeout
		args = append(args, h.stopArgs...)
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	// The session of the event is the session of the command even when chat's own
	// ctx carries none (SessionStart, UserPromptSubmit, Stop): the provider reads
	// it from here, so the short name of that session is resolved too.
	if event.SessionID != "" && agentcoreapi.SessionIDFrom(ctx) == "" {
		ctx = agentcoreapi.WithSessionID(ctx, event.SessionID)
	}
	input, err := json.Marshal(event)
	if err != nil {
		return h.result(Response{}, err, start)
	}
	input = append(input, '\n')
	cmd := exec.CommandContext(ctx, h.argv[0], args...)
	cmd.Env = hookEnv(ctx, event.SessionID, h.extraEnv)
	cmd.Dir = h.dir // empty = inherit the process directory
	cmd.Stdin = bytes.NewReader(input)
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			// The command outlived its bound (hooks.timeout_ms or the caller's own):
			// a PreToolUse answer that never arrives has to be named as a timeout,
			// because the caller refuses the call on it.
			return h.result(Response{}, &timeoutError{after: timeout, cause: ctx.Err()}, start)
		}
		return h.result(Response{}, err, start)
	}
	var wire struct {
		Decision           string `json:"decision"`
		Reason             string `json:"reason"`
		HookSpecificOutput struct {
			AdditionalContext  string         `json:"additionalContext"`
			PermissionDecision string         `json:"permissionDecision"`
			PermissionReason   string         `json:"permissionDecisionReason"`
			UpdatedInput       map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if len(bytes.TrimSpace(output)) != 0 {
		if err := json.Unmarshal(output, &wire); err != nil {
			return h.result(Response{}, err, start)
		}
	}
	decision, reason := wire.Decision, wire.Reason
	// A PreToolUse answer follows the Claude Code shape: the permission decision
	// and its reason sit in hookSpecificOutput. "deny" is the only decision that
	// matters here; "allow" and "ask" only say the hook has no objection and the
	// ordinary approval still decides.
	if wire.HookSpecificOutput.PermissionDecision == "deny" {
		decision = "deny"
	}
	if wire.HookSpecificOutput.PermissionReason != "" {
		reason = wire.HookSpecificOutput.PermissionReason
	}
	return h.result(Response{Decision: decision, Reason: reason, AdditionalContext: wire.HookSpecificOutput.AdditionalContext,
		Notice: strings.TrimSpace(stderr.String()), UpdatedInput: wire.HookSpecificOutput.UpdatedInput}, nil, start)
}

// result attaches the run record of this execution to the answer: every return
// path of call fills it (success, timeout, cancel, non-zero exit, unreadable
// answer), so a caller can trace what each entry did. On failure the record's
// Response stays empty.
func (h *commandClient) result(response Response, err error, start time.Time) (Response, error) {
	// The literal is built before response.Runs is set, so the recorded answer
	// holds no nested runs of its own.
	response.Runs = []EntryRun{{Entry: h.entry, Program: h.program, Duration: time.Since(start), Response: response, Err: err}}
	return response, err
}

type stopWait struct {
	call   func(context.Context, Event) Response
	event  Event
	cancel context.CancelFunc
	done   chan Result
}

func (w *stopWait) Done() <-chan Result { return w.done }

func (w *stopWait) Interrupt(parent context.Context) string {
	interrupt := w.event
	interrupt.Name = "Interrupt"
	interrupt.LastAssistant = ""
	interrupt.StopHookActive = false
	ctx, cancel := context.WithTimeout(parent, time.Second)
	w.call(ctx, interrupt)
	cancel()
	w.cancel()
	// The reply may have landed in done before cancellation; hand it back instead of dropping it.
	result := <-w.done
	if result.Err == nil && result.Response.Decision == "block" {
		return result.Response.Reason
	}
	return ""
}

// hookEnv is the environment of the hook command: the inherited one with the
// session variables of the call on top (sessionID fills in SUGA_SESSION_ID when
// the ctx carries no session, e.g. chat's own SessionStart). The inherited entry
// of a name being set is dropped, not shadowed: Unix getenv returns the first
// match, so the parent's value would otherwise win.
func hookEnv(ctx context.Context, sessionID string, extra func(context.Context) []string) []string {
	var pairs []string
	if extra != nil {
		pairs = extra(ctx)
	}
	if sessionID != "" && !envHas(pairs, envSessionID) {
		pairs = append(pairs, envSessionID+"="+sessionID)
	}
	env := dropEnv(os.Environ(), exportedEnv)
	if len(pairs) == 0 {
		return env
	}
	out := make([]string, 0, len(env)+len(pairs))
next:
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		for _, add := range pairs {
			if addName, _, ok := strings.Cut(add, "="); ok && strings.EqualFold(name, addName) {
				continue next
			}
		}
		out = append(out, kv)
	}
	return append(out, pairs...)
}

// The session variables hookEnv adds; SUGA_SESSION_ID is also what the event's
// session_id says. GOFER_SESSION_ID is not touched: it is gofer's own name.
const (
	envSessionID   = "SUGA_SESSION_ID"
	envSessionName = "SUGA_SESSION_NAME"
	envTurnID      = "SUGA_TURN_ID"
)

// exportedEnv are the names hookEnv sets: an inherited value is dropped before
// them, so a session without a short name (or outside a turn) has no value, not
// the one of a parent process.
var exportedEnv = []string{envSessionID, envSessionName, envTurnID}

// dropEnv returns env without the entries named in names (without case).
func dropEnv(env []string, names []string) []string {
	out := make([]string, 0, len(env))
next:
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		for _, drop := range names {
			if strings.EqualFold(name, drop) {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// envHas reports whether pairs sets name (without case).
func envHas(pairs []string, name string) bool {
	for _, kv := range pairs {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// limitedBuffer keeps at most noticeLimit bytes of a hook's stderr.
type limitedBuffer struct{ bytes.Buffer }

const noticeLimit = 1024

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := noticeLimit - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return TruncateOutput(b.Buffer.String(), noticeLimit) }

// AdditionalContext is the trimmed additional context of a hook response.
func AdditionalContext(response Response) string {
	return strings.TrimSpace(response.AdditionalContext)
}

// TruncateOutput cuts value to at most maxBytes without splitting a UTF-8 rune.
func TruncateOutput(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	value = value[:maxBytes]
	for !utf8.ValidString(value) && len(value) > 0 {
		value = value[:len(value)-1]
	}
	return value
}

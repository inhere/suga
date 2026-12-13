package chat

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/pkg/agentcore"
	agentcoreapi "github.com/inhere/suga/pkg/agentcore/api"
)

// multiHookEvent is the part of the event JSON the fake hook command reads.
type multiHookEvent struct {
	Name string `json:"hook_event_name"`
}

// TestMultiHookProcess is the fake hook command of the multi-command tests,
// started as "<test binary> -test.run=^TestMultiHookProcess$ -- <label> <mode>"
// (the fake process contract of the multi-command hooks plan). It does nothing
// unless CHAT_HOOK_PROCESS is set, so the ordinary test run does not behave like
// a hook.
//
// Every event appends "<label> <event> start" to CHAT_HOOK_LOG when it begins and
// "<label> <event> end" before it exits, so the log tells which entry ran in which
// order and whether it was killed. SessionStart and UserPromptSubmit answer
// additionalContext "<label>-ctx" and the notice "notice-<label>"; the mode
// decides the answer (block, fail, wait, silent, ifail, timeout).
func TestMultiHookProcess(t *testing.T) {
	if os.Getenv("CHAT_HOOK_PROCESS") == "" {
		return
	}
	label, mode := multiHookProcessArgs()
	if label == "" {
		os.Exit(2)
	}
	logPath := os.Getenv("CHAT_HOOK_LOG")
	name := multiHookProcessEventName(os.Stdin)
	multiHookProcessLog(logPath, label+" "+name+" start")
	end := func() { multiHookProcessLog(logPath, label+" "+name+" end") }

	if mode == "timeout" {
		// Killed by the test's own timeout_ms long before this returns.
		time.Sleep(time.Second)
	}
	if mode == "fail" {
		end()
		os.Exit(1)
	}
	if name == "Interrupt" {
		// An interrupt ends the command: it can only refuse the interrupt, which
		// the ifail mode does.
		end()
		if mode == "ifail" {
			os.Exit(1)
		}
		os.Exit(0)
	}
	switch name {
	case "SessionStart", "UserPromptSubmit":
		_, _ = os.Stdout.WriteString(`{"hookSpecificOutput":{"additionalContext":"` + label + `-ctx"}}`)
		_, _ = os.Stderr.WriteString("notice-" + label)
	default:
		switch mode {
		case "block":
			_, _ = os.Stdout.WriteString(`{"decision":"block","reason":"` + label + `-reason"}`)
		case "wait", "ifail":
			// Runs until the hook's bound or the caller's cancel kills it.
			time.Sleep(30 * time.Second)
		case "stopwait":
			// Like wait, but only the Stop event waits: the other events (SessionEnd
			// above all) answer at once, so a case that ends chat is not held up by
			// the hook its own exit calls.
			if name == "Stop" {
				time.Sleep(30 * time.Second)
			}
		}
	}
	end()
	os.Exit(0)
}

// multiHookProcessArgs returns the label and mode that follow the "--" separator
// of the test binary's arguments.
func multiHookProcessArgs() (string, string) {
	args := os.Args
	for index, arg := range args {
		if arg != "--" {
			continue
		}
		rest := args[index+1:]
		if len(rest) < 2 {
			return "", ""
		}
		return rest[0], rest[1]
	}
	return "", ""
}

// multiHookProcessEventName reads the hook event name of the JSON payload on
// stdin; an unreadable payload is reported as "Unknown".
func multiHookProcessEventName(stdin io.Reader) string {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "Unknown"
	}
	var event multiHookEvent
	if err := json.Unmarshal(data, &event); err != nil || event.Name == "" {
		return "Unknown"
	}
	return event.Name
}

// multiHookProcessLog appends one line to the shared log. Every line is a
// separate append, which is what lets the parent watch for a "start" line while
// the command is still running.
func multiHookProcessLog(path, line string) {
	if path == "" {
		return
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = file.WriteString(line + "\n")
	_ = file.Close()
}

// multiHookSpec is one fake hook command of a chat multi-hook test; timeoutMS is
// the entry's own bound (0 keeps the hooks.timeout_ms default).
type multiHookSpec struct {
	label     string
	mode      string
	timeoutMS int
}

// multiHookCommand is the argv of the fake hook command for one spec.
func multiHookCommand(spec multiHookSpec) []string {
	return []string{os.Args[0], "-test.run=^TestMultiHookProcess$", "--", spec.label, spec.mode}
}

// newMultiHookClient configures the fake compatible hooks.command (nil for none)
// and the fake hooks.commands entries, builds the hook client of that config and
// returns it with the path of the shared hook log. prepare runs after the config
// reset and before New, so a case can set the keys New reads.
func newMultiHookClient(t *testing.T, prepare func(), compat *multiHookSpec, entries ...multiHookSpec) (sugahooks.Client, string) {
	t.Helper()
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOOKS", "")
	t.Setenv("CHAT_HOOK_PROCESS", "1")
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	logPath := filepath.Join(t.TempDir(), "hook.log")
	t.Setenv("CHAT_HOOK_LOG", logPath)
	if prepare != nil {
		prepare()
	}
	if compat != nil {
		argv := multiHookCommand(*compat)
		if compat.timeoutMS > 0 {
			assert.Require(t, assert.NoErr(t, gkconfig.Set("hooks.timeout_ms", compat.timeoutMS)))
		}
		assert.Require(t, assert.NoErr(t, gkconfig.Set("hooks.command", argv)))
	}
	if len(entries) > 0 {
		list := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			item := map[string]any{"command": multiHookCommand(entry)}
			if entry.timeoutMS > 0 {
				item["timeout_ms"] = entry.timeoutMS
			}
			list = append(list, item)
		}
		assert.Require(t, assert.NoErr(t, gkconfig.Set("hooks.commands", list)))
	}
	client, err := sugahooks.New()
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NotNil(t, client))
	return client, logPath
}

// multiHookLogLines returns the lines the fake hook commands wrote so far; a
// missing log means nothing has run yet.
func multiHookLogLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	assert.Require(t, assert.NoErr(t, err))
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// multiHookLogHas reports whether the log already holds the given line.
func multiHookLogHas(t *testing.T, path, line string) bool {
	t.Helper()
	for _, got := range multiHookLogLines(t, path) {
		if got == line {
			return true
		}
	}
	return false
}

// waitMultiHookLine waits (10s) until the log holds the line, the deterministic
// "the entry is running now" point every case uses instead of a fixed sleep.
func waitMultiHookLine(t *testing.T, path, line string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if multiHookLogHas(t, path, line) {
			return
		}
	}
	t.Fatalf("the hook log never got %q, it holds %v", line, multiHookLogLines(t, path))
}

// TestMultiHookGateTrace: a PreToolUse entry that fails is recorded under its
// entry number by the tool gate (HF14).
func TestMultiHookGateTrace(t *testing.T) {
	t.Run("a failing PreToolUse entry names entry 0 and stays an error", func(t *testing.T) {
		client, _ := newMultiHookClient(t, func() {
			assert.Require(t, assert.NoErr(t, gkconfig.Set("hooks.pre_tool_use.tools", []string{"shell_*"})))
		}, &multiHookSpec{label: "c0", mode: "fail"})
		sink := &eventSink{}
		gate := newToolGate(sugahooks.GateOf(client), sink, nil)

		ctx := agentcoreapi.WithSessionID(testCtx(t), "s1")
		_, err := gate.Rewrite(ctx, agentcore.ToolCall{Name: "shell_exec", Arguments: map[string]any{"command": "ls"}}, nil)
		assert.Err(t, err)

		events := sink.all()
		assert.Require(t, assert.Len(t, events, 1))
		assert.Eq(t, "PreToolUse", events[0].Name)
		assert.Eq(t, "error", events[0].Status)
		assert.Eq(t, 0, events[0].Attrs["entry"])
		assert.Eq(t, filepath.Base(os.Args[0]), events[0].Attrs["program"])
	})
}

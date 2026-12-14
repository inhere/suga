package chat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
)

// Intercept sees every input the host took before it becomes a turn: it answers
// the ":" and "!" commands itself (the input was handled, or ends the chat) and
// returns every other line as the turn to run. The host's loop (host.Session.Run)
// has taken the input from the prompt, a delivery, a task wake-up or a Stop hook
// reply already and attaches the delivered batch to the turn.
func (f *loopFront) Intercept(in host.Input) host.Decision {
	state := f.s
	// The prompt is answered (or a delivery arrived): a Stop wait is over, and a
	// Ctrl-C the person pressed before does not count towards leaving any more.
	f.waited = false
	state.source.clearInterrupt()
	if in.Source == host.SourceStopHook {
		// A Stop hook reply that continues the turn: it is shown like a delivery.
		state.render.External(in.Text)
	}
	line, injected := in.Text, in.Injected
	// The local commands ("!cmd"/"!!cmd") are read from the line as it was
	// typed: a leading space before the "!" makes it an ordinary message (the
	// trim below), and only a line typed here is ever one (see the injected
	// case below).
	local, isLocal := parseLocalCommand(line)
	line = strings.TrimSpace(line)
	if !injected {
		// "/quit" is ":quit" (suga-5hbe); delivered text is never a command.
		line = canonCommandLine(line)
	}
	// Any input (keyboard, delivery, Stop hook reply) is activity: the idle
	// clock starts over. A running consolidation is preempted by the
	// Run/Compact below through the session gate.
	state.idle.Touch()
	// The usage answer of the commands of chat_usage.go: a help ask (":queue -h")
	// or an argument a command without options cannot take (":session foo").
	// An injected line never reaches it (its case below runs first), and a "!"
	// line or a plain message names no command of the table.
	usageReply := commandUsageReply(state.tr(), line, state.dirs != nil)
	// A ":word" that names no command is a typo, not a message: chat answers
	// it here instead of spending a turn on it (suga-okbt). Ordinary text
	// that starts with a colon (":)", ": 说明", "::1") returns no hint.
	commandHint := unknownCommandHint(state.tr(), line)
	handled := host.Decision{Handled: true}
	switch {
	case line == "":
		return handled
	case injected:
		// Text from elsewhere (a `suga send` delivery, a Stop hook reply, a task
		// notice) is never a command: it is always an ordinary message, so
		// delivered text can neither change the session's permissions nor end it,
		// nor run a local command.
	case isLocal && state.local != nil:
		// A command typed at this keyboard: it runs in the local shell and
		// starts no turn (local_cmd.go).
		state.runLocalCommand(local)
		return handled
	case usageReply != "":
		fmt.Fprintln(state.source, usageReply)
		return handled
	case commandHint != "":
		fmt.Fprintln(state.source, commandHint)
		return handled
	case line == ":quit", line == ":exit":
		// Both spellings leave chat; :exit is the familiar one from other REPLs.
		return host.Decision{Quit: true}
	case isSessionCommand(line):
		state.runSessionCommand(line)
		return handled
	case isBgCommand(line):
		// :bg <任务>: a read-only fork of this conversation runs in the background
		// (chat_fork_bg.go), through the same path as the model's agent call.
		state.runForkBg(bgTaskArg(line))
		return handled
	case line == ":compact":
		// Compress the session context now; token figures are estimates.
		state.idle.Pause()
		if out, err := state.runner.Compact(state.ctx, state.sessionID); err != nil {
			fmt.Fprintln(state.stderr, formatCommandError(state.tr(), "Compact", err))
		} else {
			state.idle.Compacted()
			state.clearNudgeEvidence() // the evidence described context that is gone
			state.frontend(state.stderr).Notice(host.Notice{Kind: host.NoticeCompaction, Args: map[string]any{"before": int(out.TokensBefore), "after": int(out.TokensAfter)}})
		}
		state.idle.Resume()
		return handled
	case isGoCommand(line):
		// :go [文字]: ask the model to carry on (chat_go.go); a turn only
		// starts when there is something to say, otherwise back to the prompt.
		var ok bool
		if line, injected, ok = state.goTurn(strings.TrimSpace(strings.TrimPrefix(line, goCmd))); !ok {
			return handled
		}
		// The turn it starts is the model's own push, not what the keyboard typed.
		in.Source = ""
	case isNudgeCommand(line):
		state.runNudgeCommand(line)
		return handled
	case isDiffCommand(line):
		// Show a file change of this session again, in full (:diff [N]).
		state.render.ShowDiff(strings.TrimPrefix(line, diffCmd))
		return handled
	case isCodeCommand(line):
		// Show a code block of the last answer in full (:code [N]).
		state.render.ShowCode(strings.TrimPrefix(line, codeCmd))
		return handled
	case isImageCommand(line), isModelCommand(line), isRewindCommand(line), isForkCommand(line), isQueueCommand(line), isTasksCommand(line),
		isSkillsCommand(line), isContextCommand(line),
		line == ":help", strings.HasPrefix(line, ":help "), line == ":usage":
		// The reference, this session's usage and its background tasks
		// (chat_commands.go); like every : command, keyboard only.
		state.runChatCommand(line)
		return handled
	case state.dirs != nil && isDirCommand(line):
		// The session's added directories (:add-dir/:dirs/:rm-dir).
		state.runDirCommand(line)
		return handled
	}
	// The turn itself (host.Session.Run): the text is what the line became (the
	// "/" spelling of a command is no message, a ":go" is its own request), the
	// pictures, the origin and the hop depth are those of the input.
	in.Text, in.Injected = line, injected
	return host.Decision{Turn: &host.TurnRequest{Input: in}}
}

// showLastReply prints the last model reply of a session chat continues, under
// the banner and before the first prompt. A session without a reply (new, or
// handed off with --from) shows nothing; failing to read the reply only warns
// on stderr, since chat itself must still start.
func showLastReply(ctx context.Context, runner *personal.Runner, render *Renderer, sessionID string, stderr io.Writer, t i18n.Translator) {
	text, incomplete, err := runner.LastReply(ctx, sessionID)
	if err != nil {
		fmt.Fprintln(stderr, trOf(t).T("status.last_reply.failed"), err)
		return
	}
	if text == "" {
		return
	}
	render.LastReply(text, sessionID, incomplete)
}

// formatCommandError is the line chat prints for a failed :command. An
// interrupted one reads 已中断 instead of the runner's raw "context canceled"
// (the display only: run, ACP and stream-json keep the raw error text).
func formatCommandError(t i18n.Translator, name string, err error) string {
	if errors.Is(err, context.Canceled) {
		return displayCmd(name) + ": " + trOf(t).T("status.command.interrupted")
	}
	return displayCmd(name) + ": " + err.Error()
}

// exitConfirmWindow is how soon a second Ctrl-C at the prompt must follow the
// first to exit chat.
const exitConfirmWindow = 3 * time.Second

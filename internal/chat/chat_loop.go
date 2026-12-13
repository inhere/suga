package chat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/chatui/lineedit"
)

// loop is the chat's main loop: it waits in host.Inbox.Next (through
// nextChatInput) for what starts the next turn, answers the ":" and "!" commands
// itself and runs every other line as a turn (runTurn). It returns when the
// person leaves, the session is taken over or an error ends the chat; Run's
// deferred Close then runs the exit sequence, unless the loop did already (leave).
func (state *chatState) loop() error {
	for {
		in, err := nextChatInput(state.ctx, state.source, state.render, state.waiting, &state.lostReply)
		line, hasLine, stopDone, injected, interrupted := in.line, in.hasLine, in.stopDone, in.injected, in.interrupted
		if interrupted {
			state.waiting = nil
		} else if state.waiting != nil && stopDone {
			state.waiting = nil
			if injected {
				state.stopHookActive = true
			}
		}
		if stopDone && !injected {
			continue
		}
		if err != nil && reportTakenOver(state.ctx, state.stderr, state.translator) {
			return nil
		}
		if err != nil {
			// Ctrl-C at the prompt exits only when pressed twice in a row
			// within exitConfirmWindow, so a stray one does not end the chat.
			// Ctrl-D (EOF) still exits at once. The clock belongs to the input
			// source, shared with the reads during a turn (m7).
			if errors.Is(err, lineedit.ErrInterrupt) && !state.source.takeInterrupt() {
				if state.source.terminal != nil {
					state.source.terminal.AbortLine()
				}
				state.render.Hint(state.tr().T("status.exit.confirm"))
				continue
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		state.source.clearInterrupt()
		if !hasLine {
			return nil
		}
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
		switch {
		case line == "":
			continue
		case injected:
			// Text from elsewhere (a `suga send` delivery, a Stop hook reply, a task
			// notice) is never a command: it is always an ordinary message, so
			// delivered text can neither change the session's permissions nor end it,
			// nor run a local command.
		case isLocal && state.local != nil:
			// A command typed at this keyboard: it runs in the local shell and
			// starts no turn (local_cmd.go).
			state.runLocalCommand(local)
			continue
		case usageReply != "":
			fmt.Fprintln(state.source, usageReply)
			continue
		case commandHint != "":
			fmt.Fprintln(state.source, commandHint)
			continue
		case line == ":quit", line == ":exit":
			// Both spellings leave chat; :exit is the familiar one from other REPLs.
			return nil
		case isSessionCommand(line):
			state.runSessionCommand(line)
			continue
		case isBgCommand(line):
			// :bg <任务>: a read-only fork of this conversation runs in the background
			// (chat_fork_bg.go), through the same path as the model's agent call.
			state.runForkBg(bgTaskArg(line))
			continue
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
			continue
		case isGoCommand(line):
			// :go [文字]: ask the model to carry on (chat_go.go); a turn only
			// starts when there is something to say, otherwise back to the prompt.
			var ok bool
			if line, injected, ok = state.goTurn(strings.TrimSpace(strings.TrimPrefix(line, goCmd))); !ok {
				continue
			}
		case isNudgeCommand(line):
			state.runNudgeCommand(line)
			continue
		case isDiffCommand(line):
			// Show a file change of this session again, in full (:diff [N]).
			state.render.ShowDiff(strings.TrimPrefix(line, diffCmd))
			continue
		case isCodeCommand(line):
			// Show a code block of the last answer in full (:code [N]).
			state.render.ShowCode(strings.TrimPrefix(line, codeCmd))
			continue
		case isImageCommand(line), isModelCommand(line), isRewindCommand(line), isForkCommand(line), isQueueCommand(line), isTasksCommand(line),
			isSkillsCommand(line), isContextCommand(line),
			line == ":help", strings.HasPrefix(line, ":help "), line == ":usage":
			// The reference, this session's usage and its background tasks
			// (chat_commands.go); like every : command, keyboard only.
			state.runChatCommand(line)
			continue
		case state.dirs != nil && isDirCommand(line):
			// The session's added directories (:add-dir/:dirs/:rm-dir).
			state.runDirCommand(line)
			continue
		}
		// The turn itself, from the idle pause to its Stop hook (chat_turn.go).
		state.turnHops = in.hops
		// The queue deliveries this turn carries: their receipts follow when the
		// turn ends (chat_delivery.go).
		state.turnDeliveries = in.deliveries
		err = state.runTurn(line, injected, in.images)
		if err != nil {
			if reportTakenOver(state.ctx, state.stderr, state.translator) {
				return nil
			}
			if errors.Is(err, errExitChat) {
				// A second Ctrl-C during a turn: leave chat like the second one at
				// the prompt does, with the usual summary on the way out.
				return state.leave(nil)
			}
			return state.leave(err)
		}
		// The exit began while the turn ran (Close from the key goroutine only marked
		// it): the turn is wrapped up now, so this goroutine runs the exit sequence.
		if state.sess.ExitPending() {
			return state.leave(nil)
		}
	}
}

// leave runs the exit sequence of an exit that began during a turn and waits for
// it, then returns err. Without a pending exit it only returns err: Run's deferred
// Close does the rest. The waiting line comes down first, so it is gone before the
// exit warnings, as it is when the defers run it (idempotent).
func (state *chatState) leave(err error) error {
	if state.sess.ExitPending() {
		state.render.endThinking()
		state.sess.Close(host.CloseExit)
		<-state.sess.Done()
	}
	return err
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

// chatInput is one result of nextChatInput: a line to run (hasLine), or the
// end of a Stop hook wait (stopDone; injected when the hook supplied the next
// prompt). interrupted reports that typing or a delivery cut a Stop wait short.
type chatInput struct {
	line                                     string
	hasLine, stopDone, injected, interrupted bool
	// images are the pictures of a `suga send --image` delivery: they ride with the
	// turn this input starts.
	images []agentcore.ImagePart
	// hops is the automatic-reply depth of the delivery that produced this input
	// (design session_message): a turn started by a hops-h session message runs at
	// h, every other turn at 0.
	hops int
	// deliveries are the queue deliveries this turn carries (one, or a merged batch
	// of up to host's merge limit): each of them gets its receipt when the turn ends
	// (chat_delivery.go).
	deliveries []host.Queued
}

// stopWaitOf adapts a Stop hook wait to host.StopWait (nil for none).
type stopWaitOf struct{ sugahooks.Wait }

func (w stopWaitOf) Interrupt() string { return w.Wait.Interrupt(context.Background()) }

// nextChatInput asks for a prompt line and waits in host.Inbox.Next for what
// starts the next turn; the notices that belong to it and the terminal's own
// parts (the prompt, the line after a Stop wait) are shown here.
func nextChatInput(ctx context.Context, source *chatInputSource, render *Renderer, waiting sugahooks.Wait, lost *string) (chatInput, error) {
	if !source.Request(render.Prompt(waiting != nil)) {
		return chatInput{}, ctx.Err()
	}
	var stop host.StopWait
	if waiting != nil {
		stop = stopWaitOf{waiting}
	}
	res, err := source.inbox.Next(ctx, source, stop)
	*lost = appendContext(*lost, res.Lost)
	for _, notice := range res.Notices {
		if notice.Kind == host.NoticeHookNotice {
			(&termFrontend{input: source}).Notice(notice)
			continue
		}
		(&termFrontend{render: render}).Notice(notice)
	}
	if res.StopDone && !res.HasInput {
		fmt.Fprintln(source)
		return chatInput{stopDone: true, interrupted: res.Interrupted}, nil
	}
	if res.StopDone {
		render.External(res.Input.Text)
	}
	return chatInput{line: res.Input.Text, hasLine: res.HasInput && err == nil, stopDone: res.StopDone, injected: res.Input.Injected,
		interrupted: res.Interrupted, images: res.Input.Images, hops: res.Input.Hops, deliveries: res.Batch}, err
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

func appendContext(current, next string) string {
	if next == "" {
		return current
	}
	if current == "" {
		return next
	}
	return current + "\n\n" + next
}

// showHookNotice prints the server-provided notice (if any) for the person at the terminal.
// It always goes to stderr so it never mixes into the conversation output.
func showHookNotice(w io.Writer, response sugahooks.Response) {
	(&termFrontend{w: w}).Notice(host.Notice{Kind: host.NoticeHookNotice, Args: map[string]any{"text": response.Notice}})
}

// exitConfirmWindow is how soon a second Ctrl-C at the prompt must follow the
// first to exit chat.
const exitConfirmWindow = 3 * time.Second

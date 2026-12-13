package chat

import (
	"context"
	"errors"
	"fmt"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"io"
	"strings"
	"sync"
	"time"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// chatState is what one chat process carries besides the session setup Run
// does: the wiring a turn needs and the state that lives across turns. One turn
// runs as runTurn on it, so turn logic is extended here rather than through
// another parameter of Run.
type chatState struct {
	// Wiring made once by Run.
	ctx context.Context
	// translator renders the human-facing text; nil uses the Chinese fallback (trOf).
	translator i18n.Translator
	runner     *personal.Runner
	hooks      sugahooks.Client
	source     *chatInputSource
	render     *Renderer
	stderr     io.Writer
	// errOut is where what may land while the input line is on screen goes: a
	// steer-aware writer (steering.go), set by Run when chat.steering is on, and a
	// nil field falls back to stderr (the tests build a state directly).
	errOut      io.Writer
	baseEvent   func(name string) sugahooks.Event
	title       *terminalTitle
	idle        *idleConsolidation
	server      *personalprocess.Server
	bgStop      *backgroundStop
	stats       *chatStats
	sessionID   string
	sessionName string
	// skills lists the loaded skills (:skills) and contextParts reports the
	// resident context composition (:context); both come from the runtime and a
	// nil field means the process has no such data (the tests build a state
	// directly).
	skills       func() []SkillInfo
	contextParts func(context.Context) ContextReport

	// waiting is the Stop hook wait of the turn that just ran: runTurn starts
	// it, the next iteration of Run's loop consumes it.
	waiting sugahooks.Wait
	// lostReply holds a web reply that arrived while the user interrupted the Stop wait.
	// It is folded into the next turn's context; if the chat ends first, warn on stderr.
	lostReply string
	// stopHookActive is set while a Stop hook asked to continue: the next turn
	// runs as its follow-up.
	stopHookActive bool
	// pendingContext is the extra context collected for the next prompt (hook
	// AdditionalContext, a setup context, a lost reply).
	pendingContext string
	// createdAtStartup is true while the session has no title yet: the next
	// message names it.
	createdAtStartup bool
	// dirs is the session's added-directory handle (Options.Dirs): the :add-dir,
	// :dirs and :rm-dir commands work through it; nil leaves them out.
	dirs         SessionDirs
	modelOptions []ModelOption
	modelSwitch  ModelSwitch
	modelInfo    ModelOption
	// local is the runner of the local commands (Options.Local): a "!cmd" line
	// typed at the prompt runs through it; nil leaves them ordinary messages.
	local *native.LocalCommand
	// readImage and vision carry the :image wiring (Options.ReadImage/Vision);
	// pendingImages are the pictures waiting to ride with the next message
	// (chat :image / Alt+V, design 0.3).
	readImage func(string) (agentcore.ImagePart, string, error)
	readClip  func() (agentcore.ImagePart, string, error)
	// startFork starts the read-only fork of the :bg command (Options.StartFork);
	// nil (agents disabled) makes :bg say so instead of starting one.
	startFork     func(ctx context.Context, task string) (tasks.Info, error)
	vision        *tools.VisionGate
	pendingImages []agentcore.ImagePart
	tasks         *tasks.Manager
	notifier      chatNotifier
	// localContext holds what the "!!" commands of this chat collected for the
	// model (local_cmd.go): it is handed over with the next turn's context and
	// dropped when chat ends without a message.
	localContext string
	// steering is true while the input line stays available during a turn
	// (Options.Steering with a terminal): runTurn then reads the turn's input
	// through a turnInput consumer (steering.go).
	steering bool
	// steerSeq names the messages inserted into a turn of this chat process
	// (nextSteerID).
	steerSeq int
	// followUps holds the messages queued with Tab while a turn ran (followup.go):
	// they run as the turns after it, one message per turn.
	followUps followUpQueue
	// turnMu guards sendTurn, the turn whose input read is open right now: the
	// session socket inserts `suga send --steer` messages into it (steer_send.go).
	turnMu   sync.Mutex
	sendTurn *turnInput
	// sendMu guards sendSeq and sendSettled: the ids of the messages the session
	// socket inserted, and the senders waiting for their fate (steer_send.go).
	sendMu      sync.Mutex
	sendSeq     int
	sendSettled map[string]chan error
	// steersDropped counts the inserted messages chat did not run because it is
	// exiting; the exit summary warns about them, like queued deliveries.
	steersDropped int
	// cancelRun ends the whole chat with a cause (a takeover, session_claim.go).
	cancelRun context.CancelCauseFunc
	// sessionMu guards sessionHeld, the session messages that arrived at the
	// automatic-reply limit and wait for the next turn the person starts (design
	// session_message; session_message.go).
	sessionMu   sync.Mutex
	sessionHeld []string
	// sessionHeldIDs are the message IDs of sessionHeld, in the same order: a
	// completed turn that runs them reports them processed (chat_delivery.go).
	sessionHeldIDs []string
	// turnDeliveries are the queue deliveries the running turn carries: the receipt
	// of each is sent when that turn ends (chat_delivery.go).
	turnDeliveries []chatInputEvent
	// turnPre are the not-typed messages of the turn runTurn is about to run that
	// ride with the person's line (personal.RunRequest.PreInjected): the external
	// part of messages handed back by the turn before. runOneTurn takes it.
	turnPre []personal.Steer
	// turnHops is the automatic-reply depth of the turn runTurn is about to run
	// (personal.RunRequest.Hops): 0 for a turn the person started, h for a turn a
	// hops-h session message started.
	turnHops int
	// nudge is the state of the "stopped too early" check: its mode, the last
	// evidence and what `:go` and auto pushes hand to the next turn (chat_go.go).
	nudge nudgeState
	// stallJudge asks the stall judge (personal.Runner.StallJudge); tests
	// replace it, nil means the runner's.
	stallJudge func(ctx context.Context, sessionID string, result personal.RunResult, in personal.StallInput) personal.StallVerdict
}

// errWriter is where chat writes what must not land on the input line: the
// steer-aware writer Run wired (steering on) or stderr.
func (s *chatState) errWriter() io.Writer {
	if s.errOut != nil {
		return s.errOut
	}
	return s.stderr
}

// localSystemContext is the extra context of one turn: what the person's local
// commands ("!!") produced, then the note of a `:go 文字` (chat_go.go), then the
// hook context. All go to the model as a user message right before the turn's
// own input (personal.RunRequest.SystemContext); none replaces another.
func localSystemContext(local, note, hook string) string {
	return appendContext(appendContext(local, note), hook)
}

// runTurn executes one turn of the chat, and the turns the messages inserted
// into it leave behind (design D3): a completed turn hands the messages it never
// delivered back, and they run at once as a turn of their own, so the answer the
// person already saw stays the result of the turn that produced it.
func (s *chatState) runTurn(line string, injected bool, images []agentcore.ImagePart) error {
	for {
		next, err := s.runOneTurn(line, injected, images)
		if err != nil {
			return err
		}
		if next == nil {
			// Nothing of the finished turn is left to run: a message queued with Tab
			// during it starts the next turn now, before whatever arrives next
			// (followup.go). Ended means ended here, a cancelled turn included.
			queued, ok := s.takeFollowUp()
			if !ok {
				return nil
			}
			// The person typed it here and it is not being inserted into a running
			// turn: the turn it starts is their own input.
			next = &steerTurn{line: queued, injected: false}
		}
		// The messages the finished turn handed back now run as a turn of their
		// own: a `suga send --steer --wait` sender learns its message is running
		// (design "--wait" 完成点 "作为下一回合运行").
		s.settleSendSteers(next.ids, nil)
		line, injected = next.line, next.injected
		s.turnPre = next.pre
		// An auto push turn tells the next runOneTurn that it is one (chat_go.go):
		// it continues the chain and leaves the held session messages alone.
		s.nudge.nextPush = next.push
		// The pictures of the delivery reached the first turn; a turn made of
		// inserted messages carries only their own (a steer keeps its images).
		images = nil
	}
}

// steerTurn is the input of the turn that follows a completed one because the
// messages inserted into it were never delivered.
type steerTurn struct {
	line string
	// injected is false when the person typed any of those messages here: the
	// turn then runs as the person's own input, and the transcript and the
	// UserPromptSubmit hook record the same flag (design m1).
	injected bool
	// ids are the messages that became this turn, by id: a sender waiting for one
	// of them is told it is running now (steer_send.go).
	ids []string
	// pre are the messages of that mix the person did not type here (a `suga send
	// --steer` message): they run as injected messages in front of line, which then
	// holds only what the person typed (injected false). Empty unless the turn mixes
	// both (steerTurnOf).
	pre []personal.Steer
	// push marks the auto-mode "[收工检查]" push turn (chat_go.go): the finished
	// turn's own evidence asked for it, not any message of the person's.
	push bool
}

// runOneTurn executes one turn of the chat: from pausing the idle consolidation
// to the Stop hook of the finished turn being started. It returns the error that
// ends the chat plus the input of the turn the messages inserted into this one
// left behind (nil: none). A turn that merely failed, yielded or answered
// reports itself through the renderer and the stats.
func (s *chatState) runOneTurn(line string, injected bool, images []agentcore.ImagePart) (*steerTurn, error) {
	// The check's own bookkeeping of a turn start: a push turn (`:go`, auto)
	// continues its chain, a keyboard turn starts one, and the evidence of the
	// turn before is gone (chat_go.go). The `:go 文字` note is for this turn only.
	pushTurn, opening := s.beginNudgeTurn(injected)
	if !injected && !pushTurn && !opening {
		// What the person typed is the request the stall judge weighs the end of
		// the turn against; read before held messages are appended to line. A
		// `:go 文字` turn keeps the request and adds to it (goTurn).
		s.nudge.request = line
	}
	nudgeNote := s.takeNudgeNote()
	// Session messages that arrived at the automatic-reply limit run with this turn
	// as its context (design session_message D3): the person's own next input is
	// what continues them.
	// A push turn leaves them to the person's own next turn.
	var heldIDs []string
	pre := s.turnPre
	s.turnPre = nil
	if !pushTurn {
		if held := s.takeHeldSessionMessages(); len(held) > 0 {
			if injected {
				line = appendContext(strings.Join(held, "\n\n"), line)
			} else {
				// The turn's line is what the person typed: the held messages go in
				// front of it as injected messages of their own, never merged into
				// the person's request (suga-c6v2). They come before the messages
				// handed back, as they did in the joined text.
				heldPre := make([]personal.Steer, 0, len(held)+len(pre))
				for _, h := range held {
					heldPre = append(heldPre, personal.Steer{Text: h, Source: personal.SteerSourceHeld})
				}
				pre = append(heldPre, pre...)
			}
		}
		// The IDs of those held messages and the queue deliveries this turn carries get
		// their receipt at its end (chat_delivery.go).
		heldIDs = s.takeHeldSessionMessageIDs()
	}
	deliveries := s.takeTurnDeliveries()
	// A turn that ends before its own receipt (a setup failure, an error that ends
	// the chat) would leave its senders waiting: for them it is a failed turn, which
	// also holds what is still queued (design D2).
	receiptsSent := false
	defer func() {
		if !receiptsSent {
			s.settleTurnDeliveries(deliveries, heldIDs, false)
		}
	}()
	// A turn starts: no idle consolidation until it has ended (EndTurn).
	s.idle.Pause()
	// The depth belongs to this turn only: the next one sets its own (0 unless a
	// session message starts it).
	hops := s.turnHops
	s.turnHops = 0
	if s.createdAtStartup {
		if err := s.runner.SetSessionTitle(s.ctx, s.sessionID, line); err != nil {
			return nil, err
		}
		// The first message names the session: the terminal title follows the
		// stored title (same derivation, so both read the same).
		s.title.Set(s.sessionName, personal.SessionTitle(line))
		s.createdAtStartup = false
	}
	if s.hooks != nil {
		submit := s.baseEvent("UserPromptSubmit")
		submit.Prompt = redact.Secrets(line)
		// injected covers every non-keyboard source (Stop block reasons and socket
		// deliveries both flow through nextChatInput), same flag the transcript records.
		submit.Injected = injected
		submitResp := s.hooks.Call(s.ctx, submit)
		showHookNotice(s.errWriter(), submitResp)
		s.pendingContext = appendContext(s.pendingContext, sugahooks.AdditionalContext(submitResp))
	}
	if s.lostReply != "" {
		// A reply received during an interrupt race still reaches the model as next-turn context.
		fmt.Fprintln(s.errWriter(), "Note: delivering hook reply received while interrupting:", sugahooks.TruncateOutput(s.lostReply, 200))
		s.pendingContext = appendContext(s.pendingContext, s.lostReply)
		s.lostReply = ""
	}
	// A background Stop that asked to continue makes this turn its follow-up.
	turnStopActive := s.stopHookActive || s.bgStop.takeBlocked()
	s.stopHookActive = false
	s.source.SetBusy(true)
	if s.server != nil {
		_ = s.server.SetBusy(true)
	}
	s.render.BeginTurn()
	turnStart := time.Now()
	// The turn runs under a context of its own (design D9): Esc or a single
	// Ctrl-C during it cancels this turn only, never the chat. With chat.steering
	// on the input line stays available while the turn runs (steering.go).
	// The hosted session of the turn: what tools running for it (and its sub-agents)
	// take as "this session" instead of "this process".
	turnCtx, cancelTurn := context.WithCancel(personal.WithHostedSession(s.ctx, s.sessionID))
	turn := s.startTurnInput(cancelTurn)
	result, runErr := s.runner.Run(turnCtx, personal.RunRequest{
		SessionID: s.sessionID,
		Prompt:    line,
		// The pictures queued at the prompt (:image, Alt+V) ride with this
		// message; the store writes their files and keeps the message text clean.
		// The pictures of a `suga send --image` delivery follow them.
		Images: append(s.takePendingImages(), images...),
		// What the person's own local commands ("!!") produced comes first, so the
		// model reads it as context of this message; the hook context follows.
		SystemContext: localSystemContext(s.localContext, nudgeNote, s.pendingContext),
		Injected:      injected,
		PreInjected:   pre,
		// The automatic-reply depth of this turn: a session message sent by its
		// tools carries hops+1 (design session_message D3).
		Hops: hops,
		Emit: func(eventCtx context.Context, event personal.Event) error {
			if event.Kind == "steer_delivered" {
				// A model request of this turn carried an inserted message: show it as
				// delivered (the waiting line was printed when it was typed) and tell a
				// `send --steer --wait` sender waiting for it (steer_send.go).
				turn.deliver(event)
				s.deliverSendSteer(event)
			}
			s.render.Handle(event)
			if s.hooks == nil || event.Kind != "tool_result" {
				return nil
			}
			// hooks.post_tool_use decides which tools send PostToolUse and under which name.
			toolName, send := s.hooks.PostToolName(event.ToolName)
			if !send {
				return nil
			}
			postTool := s.baseEvent("PostToolUse")
			postTool.ToolName = toolName
			postTool.ToolOutput = sugahooks.TruncateOutput(redact.Secrets(event.Text), toolHookLimit)
			// The notice goes to stderr while the waiting line sits on stdout: take
			// that line down (the tool result above started a new one) so the two
			// never end up on the same screen line, and put it back afterwards.
			s.render.stopThinking()
			showHookNotice(s.errWriter(), s.hooks.Call(eventCtx, postTool))
			s.render.startThinking()
			return nil
		},
	})
	// A turn that ended normally shows its answer now and may be judged for a stop
	// half way (auto mode, nudgeDecide) while the turn's context and input line are
	// still up: Esc or a single Ctrl-C cancels the judgement, and a message typed
	// meanwhile is counted. What the turn's check decided to push (auto mode,
	// chat_go.go) and all of its evidence stay nil for a failed, yielded or
	// cancelled turn.
	var autoPush, allEvidence []personal.NudgeFinding
	if runErr == nil && result.Status != agentcore.RunYielded {
		// Streamed text is already on screen; otherwise print the answer now.
		if !s.render.Finish() && result.Output != "" {
			s.render.Answer(result.Output)
		}
		autoPush, allEvidence = s.nudgeDecide(turnCtx, result, turn)
	}
	// The turn's input line ends with it; what the read reported after this stays
	// for the next turn's consumer (steering.go). Whether the turn's own context was
	// cancelled is read before it is released: an aborted turn is reported as such
	// even when the runner's error hides the cancellation.
	turnEnd := turn.end()
	turnCancelled := turnCtx.Err() != nil
	cancelTurn()
	s.source.SetBusy(false)
	if s.server != nil {
		_ = s.server.SetBusy(false)
	}
	s.stats.add(result)
	// The turn is over: a sub-agent of it is not shown as running any more, even
	// when the turn ended before its tool result (a cancelled turn has none).
	s.render.EndTurnAgents()
	s.pendingContext = ""
	// The "!!" results went to the model with this turn; the next ones start a
	// new block.
	s.localContext = ""
	// What became of the messages inserted while the turn ran (design D4): a
	// completed turn hands back the ones it never delivered, a cancelled or failed
	// one all of them.
	backs := steerReturns(result.ReturnedSteers, turnEnd.unaccepted())
	completed := runErr == nil && (result.State == personal.RunCompleted || result.State == personal.RunInputRequired)
	if completed {
		s.nudge.hadTurn, s.nudge.hadTurnKnown = true, true
	}
	// The fate of every message this turn carried reaches its sender now (design
	// session-message-delivery D2): a failed turn holds what it never took instead of
	// retrying it.
	s.settleTurnDeliveries(deliveries, heldIDs, completed)
	receiptsSent = true
	// A cancelled turn: the person ended it (Esc, Ctrl-C), an approval question was
	// cancelled, or a model call was. The runner's error may hide the cancellation
	// (a wrapped error, a failed persist of the cancelled turn), so the turn's own
	// state decides too.
	cancelled := turnEnd.aborted || turnCancelled || result.State == personal.RunCanceled ||
		errors.Is(runErr, context.Canceled)
	// Every turn end (success, error or yield) must send Stop: the hook contract defines it as
	// "turn finished, back to waiting for input", otherwise a hook-side session stays "running" forever.
	stopMessage := ""
	if runErr != nil {
		s.render.Finish()
		switch {
		case s.ctx.Err() != nil:
			// Ctrl-C (SIGINT) cut this turn short: chat ends here as before
			// (cmd/suga reports 已中断 with exit 130), and the turn itself is
			// reported as interrupted rather than with the runner's raw
			// "context canceled".
			s.render.Interrupt()
			s.steersDropped += len(backs)
			s.endGoChain(goStopCancelled, false)
			return nil, s.ctx.Err()
		case errors.Is(runErr, tools.ErrAborted):
			// Ctrl-C/Ctrl-D at an approval question: only this turn ends.
			s.frontend(s.stderr).Notice(host.Notice{Kind: host.NoticeSteerReturned, Args: map[string]any{"form": "notice", "lead": s.tr().T("status.turn.cancelled"), "n": len(backs)}})
		case cancelled:
			// The turn was cancelled: Esc or Ctrl-C during it (the chat itself
			// goes on), or a cancelled model call. The raw error would read
			// "context canceled".
			s.frontend(s.stderr).Notice(host.Notice{Kind: host.NoticeSteerReturned, Args: map[string]any{"form": "notice", "lead": s.render.tr().T("approval.render.notice.interrupt_turn"), "n": len(backs)}})
		default:
			s.render.Error(runErr)
			if n := len(backs); n > 0 {
				s.frontend(s.stderr).Notice(host.Notice{Kind: host.NoticeSteerReturned, Args: map[string]any{"form": "hint", "n": n}})
			}
		}
		stopMessage = "Error: " + runErr.Error()
	} else if result.Status == agentcore.RunYielded {
		s.render.Finish()
		s.render.Notice("Waiting for more input.")
		s.render.Status(result, time.Since(turnStart), turnEnd.deliveredCount())
	} else {
		if len(result.DeniedTools) > 0 {
			s.render.Notice(s.tr().T("status.turn.denied_tools", map[string]any{"tools": strings.Join(result.DeniedTools, ", ")}))
		}
		// A turn that looks finished too early gets a gray line by default; `:go`
		// or `:nudge auto` makes chat push the model back (personal.CheckNudge).
		s.nudgeShow(autoPush, allEvidence)
		s.render.Status(result, time.Since(turnStart), turnEnd.deliveredCount())
		stopMessage = result.Output
	}
	// A long turn tells the person it is over (chat.notify / chat.notify_after):
	// they may have looked away while it ran.
	if elapsed := time.Since(turnStart); s.notifier.shouldNotify(elapsed) {
		s.notifier.notify(s.tr().T("status.turn.notify", map[string]any{"elapsed": formatElapsed(elapsed)}))
	}
	if s.hooks != nil {
		stop := s.baseEvent("Stop")
		stop.LastAssistant = sugahooks.TruncateOutput(redact.Secrets(stopMessage), stopHookLimit)
		stop.StopHookActive = turnStopActive
		if s.bgStop == nil {
			s.waiting = s.hooks.StartStop(s.ctx, stop)
		} else if err := s.bgStop.start(s.ctx, stop); err != nil {
			// No task slot (tasks.max_running): wait at the prompt as before.
			s.render.Notice(s.tr().T("status.stop_hook.background_failed", map[string]any{"error": err.Error()}))
			s.waiting = s.hooks.StartStop(s.ctx, stop)
		}
	}
	// The turn is over (Stop sent): the idle clock runs from now.
	s.idle.EndTurn(result)
	// The auto push needs a turn that ended normally with nothing else to run: a
	// second Ctrl-C, a cancel race, or messages the person inserted (their own
	// turn comes first) make the evidence a plain hint instead.
	pushNow := autoPushGate(len(autoPush) > 0, len(backs) > 0, s.hasFollowUp(), completed, cancelled, turnEnd.exited)
	if len(autoPush) > 0 && !pushNow {
		s.recordNudge(nil, allEvidence)
		s.showNudgeHint(allEvidence)
	}
	// A go chain decides here, the one exit of its push (chat_go_chain.go): on a
	// chain turn the auto path above found nothing (nudgeDecide went the chain's
	// way), so at most one of the two can push. A second Ctrl-C ends the chain
	// silently (exiting).
	chainPush := s.goChainExit(result, runErr, cancelled, turnEnd.exited, len(backs))
	if turnEnd.exited {
		// A second Ctrl-C during the turn: leave chat, the way the second Ctrl-C at
		// the prompt does. Nothing of the turn's inserted messages is run.
		s.steersDropped += len(backs)
		return nil, errExitChat
	}
	if chainPush != nil {
		return chainPush, nil
	}
	if pushNow {
		return s.autoPushTurn(autoPush, allEvidence), nil
	}
	if len(backs) == 0 {
		return nil, nil
	}
	if !completed {
		// A cancelled or failed turn takes every inserted message back to the
		// input line and does not run it (design D4): ending the turn is meant to
		// stop the agent, and the person decides what happens next. A `send --steer
		// --wait` sender learns its message is discarded (design "--wait" 完成点).
		s.settleSendSteers(steerIDs(backs), personalprocess.ErrDiscarded)
		s.putSteersBack(backs)
		return nil, nil
	}
	// A completed turn's undelivered messages run at once, as the next turn
	// (design D3), before any queued delivery or task notice. A Stop hook wait is
	// cut short like typing at the prompt does: its reply joins that turn.
	s.interruptStopWait()
	return steerTurnOf(backs), nil
}

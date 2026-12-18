package chat

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// chatState is what one chat process carries besides the session setup Run
// does: the wiring the front end's callbacks need and the state that lives across
// turns. The session loop and the turn belong to the host (host.Session.Run);
// loopFront (loop_front.go) calls back into this state at the fixed points of
// host.LoopFront, so turn logic of the terminal is extended here rather than
// through another parameter of Run.
type chatState struct {
	// Wiring made once by Run.
	ctx context.Context
	// translator renders the human-facing text; nil uses the Chinese fallback (trOf).
	translator i18n.Translator
	runner     *personal.Runner
	source     *chatInputSource
	render     *Renderer
	stderr     io.Writer
	// errOut is where what may land while the input line is on screen goes: a
	// steer-aware writer (steering.go), set by Run when chat.steering is on, and a
	// nil field falls back to stderr (the tests build a state directly).
	errOut io.Writer
	idle   *host.Idle
	// sess is the hosted session: its lock, registry slot, held session messages and
	// the senders of inserted messages are the host's (internal/host).
	sess        *host.Session
	stats       *chatStats
	sessionID   string
	sessionName string
	// skills lists the loaded skills (:skills) and contextParts reports the
	// resident context composition (:context); both come from the runtime and a
	// nil field means the process has no such data (the tests build a state
	// directly).
	skills       func() []SkillInfo
	contextParts func(context.Context) ContextReport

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
	imageMu       sync.Mutex
	pendingImages []agentcore.ImagePart
	tasks         *tasks.Manager
	notifier      chatNotifier
	// localContext holds what the "!!" commands of this chat collected for the
	// model (local_cmd.go): it is handed over with the next turn's context and
	// dropped when chat ends without a message.
	localContext string
	// steering is true while the input line stays available during a turn
	// (Options.Steering with a terminal): a turn then reads the turn's input
	// through a turnInput consumer (steering.go).
	steering bool
	// followUps holds the messages queued with Tab while a turn ran (followup.go):
	// they run as the turns after it, one message per turn.
	followUps followUpQueue
	// turnMu guards sendTurn, the turn whose input read is open right now: the
	// session socket inserts `suga send --steer` messages into it (steer_send.go).
	turnMu   sync.Mutex
	sendTurn *turnInput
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

// restoreReturnedSteerImages puts pictures that came back with a keyboard steer
// back into the queue, in front of any newer pending pictures, so the next
// message the person sends still carries them.
func (s *chatState) restoreReturnedSteerImages(steers []personal.Steer) {
	var images []agentcore.ImagePart
	for _, st := range steers {
		if st.Source == personal.SteerSourceKeyboard && len(st.Images) > 0 {
			images = append(images, st.Images...)
		}
	}
	s.restorePendingImages(images)
}

// localSystemContext is the extra context of one turn that is the front end's: what
// the person's local commands ("!!") produced, then the note of a `:go 文字`
// (chat_go.go), then the hook context. All go to the model as a user message right
// before the turn's own input (personal.RunRequest.SystemContext); none replaces
// another. The host adds the hook context itself after TurnRequest.SystemPrefix.
func localSystemContext(local, note, hook string) string {
	return host.AppendContext(host.AppendContext(local, note), hook)
}

// PrepareTurn runs for every turn the host is about to run (loop_front.go): the
// check's own bookkeeping of a turn start, the pictures queued at the prompt and
// the "!!" and `:go` context. It was the first part of runOneTurn.
func (f *loopFront) PrepareTurn(req *host.TurnRequest) {
	s := f.s
	in := &req.Input
	// The check's own bookkeeping of a turn start: a push turn (`:go`, auto)
	// continues its chain, a keyboard turn starts one, and the evidence of the
	// turn before is gone (chat_go.go). The `:go 文字` note is for this turn only.
	pushTurn, opening := s.beginNudgeTurn(in.Injected)
	if !in.Injected && !pushTurn && !opening {
		// What the person typed is the request the stall judge weighs the end of
		// the turn against; read before held messages are appended to the line (the
		// host does that after this). A `:go 文字` turn keeps the request and adds to
		// it (goTurn).
		s.nudge.request = in.Text
	}
	nudgeNote := s.takeNudgeNote()
	// A push turn tells the host that it is one: it continues the chain and leaves
	// the held session messages alone (chat_go.go).
	req.Push = pushTurn
	// The pictures queued at the prompt (:image, Alt+V) ride with this user
	// message; an automatic push or an injected turn must not take them before
	// the person sends their own message. The pictures of a `suga send --image`
	// delivery follow them.
	if !req.Push && !in.Injected {
		in.Images = append(s.takePendingImages(), in.Images...)
	}
	if len(in.Images) > 0 {
		s.notifyImagesSent(len(in.Images))
	}
	// What the person's own local commands ("!!") produced comes first, so the model
	// reads it as context of this message; the hook context follows (the host).
	req.SystemPrefix = localSystemContext(s.localContext, nudgeNote, "")
	f.autoPush, f.allEvidence = nil, nil
}

// notifyImagesSent tells the person that the pictures attached to this message
// actually go to the model, beside the pending notice shown when they were
// attached.
func (s *chatState) notifyImagesSent(count int) {
	if s.render == nil || count <= 0 {
		return
	}
	args := map[string]any{"count": count}
	text := s.tr().T("status.image.sent_no_model", args)
	if ref := s.modelInfo.Ref(); s.modelInfo.Provider != "" && s.modelInfo.Model != "" {
		args["model"] = ref
		text = s.tr().T("status.image.sent", args)
	}
	s.render.Notice(text)
}

// TurnStarted runs once the host turn began: the terminal mode, the waiting line
// and the turn's input line (it was the middle of runOneTurn). The turn runs under
// a context of its own (design D9): Esc or a single Ctrl-C during it cancels this
// turn only, never the chat. With chat.steering on the input line stays available
// while the turn runs (steering.go).
func (f *loopFront) TurnStarted(t *host.Turn) {
	s := f.s
	// The turn is running: the tty goes cooked (Ctrl-C raises SIGINT) or, with
	// steering, stays raw for the turn's own read. The host marks the inbox busy.
	s.source.SetTurnMode(true)
	s.render.BeginTurn()
	f.tf.setTurnActive(true)
	f.turn = s.startTurnInput(t)
}

// AfterAnswer shows the answer of a turn that ended normally and may judge it for
// a stop half way (auto mode, nudgeDecide) while the turn's context and input line
// are still up: Esc or a single Ctrl-C cancels the judgement, and a message typed
// meanwhile is counted. What the turn's check decided to push (auto mode,
// chat_go.go) and all of its evidence stay nil for a failed, yielded or cancelled
// turn.
func (f *loopFront) AfterAnswer(ctx context.Context, rep *host.TurnReport) {
	s := f.s
	// Streamed text is already on screen; otherwise print the answer now.
	if !s.render.Finish() && rep.Result.Output != "" {
		s.render.Answer(rep.Result.Output)
	}
	f.autoPush, f.allEvidence = s.nudgeDecide(ctx, rep.Result, f.turn)
}

// TurnInputEnded ends the turn's input line with the turn; what the read reported
// after this stays for the next turn's consumer (steering.go).
func (f *loopFront) TurnInputEnded() {
	f.turn.end()
	f.turn = nil
	f.tf.setTurnActive(false)
}

// TurnEnded renders the end of the turn: its errors, the status line, the denied
// tools, the long-turn notice and the statistics. It runs once the host settled
// the turn and before the Stop hook starts.
func (f *loopFront) TurnEnded(rep host.TurnReport) {
	s := f.s
	result, runErr := rep.Result, rep.Err
	s.stats.add(result)
	// The turn is over: a sub-agent of it is not shown as running any more, even
	// when the turn ended before its tool result (a cancelled turn has none).
	s.render.EndTurnAgents()
	// The "!!" results went to the model with this turn; the next ones start a
	// new block.
	s.localContext = ""
	s.restoreReturnedSteerImages(rep.Returned)
	backs := len(rep.Returned)
	if rep.Completed {
		s.nudge.hadTurn, s.nudge.hadTurnKnown = true, true
	}
	switch {
	case runErr != nil:
		s.render.Finish()
		switch {
		case rep.Interrupted:
			// Ctrl-C (SIGINT) cut this turn short: chat ends here as before
			// (cmd/suga reports 已中断 with exit 130), and the turn itself is
			// reported as interrupted rather than with the runner's raw
			// "context canceled".
			s.render.Interrupt()
			s.endGoChain(goStopCancelled, false)
			return
		case errors.Is(runErr, tools.ErrAborted):
			// Ctrl-C/Ctrl-D at an approval question: only this turn ends.
			s.frontend(s.stderr).Notice(host.Notice{Kind: host.NoticeSteerReturned, Args: map[string]any{"form": "notice", "lead": s.tr().T("status.turn.cancelled"), "n": backs}})
		case rep.Cancelled:
			// The turn was cancelled: Esc or Ctrl-C during it (the chat itself
			// goes on), or a cancelled model call. The raw error would read
			// "context canceled".
			s.frontend(s.stderr).Notice(host.Notice{Kind: host.NoticeSteerReturned, Args: map[string]any{"form": "notice", "lead": s.render.tr().T("approval.render.notice.interrupt_turn"), "n": backs}})
		default:
			s.render.Error(runErr)
			if backs > 0 {
				s.frontend(s.stderr).Notice(host.Notice{Kind: host.NoticeSteerReturned, Args: map[string]any{"form": "hint", "n": backs}})
			}
		}
	case result.Status == agentcore.RunYielded:
		s.render.Finish()
		s.render.Notice("Waiting for more input.")
		s.render.Status(result, rep.Elapsed, rep.Outcome.DeliveredCount())
	default:
		if len(result.DeniedTools) > 0 {
			s.render.Notice(s.tr().T("status.turn.denied_tools", map[string]any{"tools": strings.Join(result.DeniedTools, ", ")}))
		}
		// A turn that looks finished too early gets a gray line by default; `:go`
		// or `:nudge auto` makes chat push the model back (personal.CheckNudge).
		s.nudgeShow(f.autoPush, f.allEvidence)
		s.render.Status(result, rep.Elapsed, rep.Outcome.DeliveredCount())
	}
	// A long turn tells the person it is over (chat.notify / chat.notify_after):
	// they may have looked away while it ran.
	if s.notifier.shouldNotify(rep.Elapsed) {
		s.notifier.notify(s.tr().T("status.turn.notify", map[string]any{"elapsed": formatElapsed(rep.Elapsed)}))
	}
}

// AfterTurn runs once the Stop hook started and the idle clock runs again: the
// auto push and the go chain decide here whether a push turn follows at once. It
// was the tail of runOneTurn; the host runs what the person inserted (or puts it
// back) and ignores a push after an exit.
func (f *loopFront) AfterTurn(rep host.TurnReport) (*host.TurnRequest, bool) {
	s := f.s
	backs := len(rep.Returned)
	exited := rep.Outcome.Exited
	// The auto push needs a turn that ended normally with nothing else to run: a
	// second Ctrl-C, a cancel race, or messages the person inserted (their own
	// turn comes first) make the evidence a plain hint instead.
	pushNow := autoPushGate(len(f.autoPush) > 0, backs > 0, s.hasFollowUp(), rep.Completed, rep.Cancelled, exited)
	if len(f.autoPush) > 0 && !pushNow {
		s.recordNudge(nil, f.allEvidence)
		s.showNudgeHint(f.allEvidence)
	}
	// A go chain decides here, the one exit of its push (chat_go_chain.go): on a
	// chain turn the auto path above found nothing (nudgeDecide went the chain's
	// way), so at most one of the two can push. A second Ctrl-C ends the chain
	// silently (exiting).
	chainPush := s.goChainExit(rep.Result, rep.Err, rep.Cancelled, exited, backs)
	if exited || s.sess.ExitPending() {
		// A second Ctrl-C during the turn: the chat is left, the way the second
		// Ctrl-C at the prompt does (the host runs the exit and drops what the turn
		// inserted). The waiting line comes down first, so it is gone before the exit
		// warnings.
		s.render.endThinking()
		return nil, false
	}
	if chainPush != nil {
		return chainPush, true
	}
	if pushNow {
		return s.autoPushTurn(f.autoPush, f.allEvidence), true
	}
	return nil, false
}

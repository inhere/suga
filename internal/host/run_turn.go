package host

import (
	"context"
	"errors"
	"strings"
	"time"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

// Byte limits of what the hooks are sent (chat.go:25-26); exported for the tests of
// the front ends that check what a hook was sent.
const (
	ToolHookLimit = 8 * 1024
	StopHookLimit = 16 * 1024
)

// TurnRequest is one turn the loop is asked to run: the person's or another
// session's input, plus what rides with it.
type TurnRequest struct {
	// Input is the text, pictures, origin, Injected flag and hop depth of the turn.
	// An empty Source is derived: the keyboard, or a follow-up for injected text.
	Input Input
	// Batch is the queue deliveries the turn carries (only this copy: Input carries
	// no batch); each gets its receipt when the turn ends. Run fills it for the
	// turn an input became.
	Batch []Queued
	// Pre are the inserted messages of an earlier turn that were not typed here;
	// they run as injected messages after the held session messages.
	Pre []personal.Steer
	// SteerIDs are the inserted messages that became this turn: a sender waiting
	// for one learns it is running now.
	SteerIDs []string
	// Push marks a turn the front end made on its own (":go", automatic push): it
	// continues its chain and leaves the held session messages alone.
	Push bool
	// SystemPrefix is the context the front end adds ("!!" results, a ":go" note);
	// the hook context follows it.
	SystemPrefix string
}

// TurnReport is what a turn left behind, handed to the front end's callbacks.
type TurnReport struct {
	Result personal.RunResult
	Err    error
	// Outcome is what became of the inserted messages and whether the person ended
	// the turn or left.
	Outcome TurnOutcome
	// Completed: the turn ended normally (or asked for input). Cancelled: the
	// person, an approval question or a model call cancelled it. Interrupted: the
	// process context ended (SIGINT); Run ends with that error.
	Completed, Cancelled, Interrupted bool
	// Returned are the inserted messages the turn gives back: the ones a completed
	// turn never delivered, or all of a cancelled or failed one, then the ones the
	// turn's input could not insert at all.
	Returned []personal.Steer
	Elapsed  time.Duration
}

// runTurns runs req and the turns that follow it, until nothing is left to run
// right away: the original is runTurn (chat_turn.go:155-186). exit is true when
// the session is to be left (an exit began, or the turn asked for it).
func (r *loopRun) runTurns(req *TurnRequest) (exit bool, err error) {
	for {
		next, exit, err := r.runOne(req)
		if err != nil || exit {
			return exit, err
		}
		if next == nil {
			// Design step 22 (chat_turn.go:161-168): a message the front end queued
			// during the finished turn runs now, whether the turn completed, was
			// cancelled or failed, before whatever arrives next.
			queued, ok := r.takeFollowUp()
			if !ok {
				return false, nil
			}
			next = queued
		}
		req = next
	}
}

// runOne runs one turn: from pausing the idle consolidation to the Stop hook of
// the finished turn being started (chat_turn.go:214-519, runOneTurn). It returns
// the turn that follows at once (nil: none), exit when the session is to be left,
// and the error that ends Run. The comments name the design step and the original
// lines.
func (r *loopRun) runOne(req *TurnRequest) (next *TurnRequest, exit bool, err error) {
	s := r.s
	in := req.Input
	// Step 1 (chat_turn.go:176 and :218-225): the messages that became this turn
	// are running; the front end does its own bookkeeping of the turn start.
	s.SettleSendSteers(req.SteerIDs, nil)
	r.front.PrepareTurn(req)
	in = req.Input
	line := in.Text
	// Step 2 (chat_turn.go:226-252): session messages held at the reply limit run
	// with this turn; a push turn leaves them to the person's own next turn.
	var heldIDs []string
	pre := req.Pre
	if !req.Push {
		if held := s.takeHeldSessionMessages(); len(held) > 0 {
			lines := make([]string, len(held))
			for i, h := range held {
				lines[i] = h.line
				if h.id != "" {
					heldIDs = append(heldIDs, h.id)
				}
			}
			if in.Injected {
				line = AppendContext(strings.Join(lines, "\n\n"), line)
			} else {
				// They go in front of what the person typed as injected messages of
				// their own, before the messages handed back (suga-c6v2).
				heldPre := make([]personal.Steer, 0, len(lines)+len(pre))
				for _, h := range lines {
					heldPre = append(heldPre, personal.Steer{Text: h, Source: personal.SteerSourceHeld})
				}
				pre = append(heldPre, pre...)
			}
		}
	}
	deliveries := req.Batch
	// Step 3 (chat_turn.go:253-262): a turn that ends before its own receipt would
	// leave its senders waiting: for them it is a failed turn.
	receiptsSent := false
	defer func() {
		if !receiptsSent {
			s.SettleTurn(deliveries, heldIDs, false)
		}
	}()
	// Step 4 (chat_turn.go:263-268): no idle consolidation until the turn ended;
	// the depth belongs to this turn (in.Hops).
	s.idle.Pause()
	// Step 5 (chat_turn.go:269-277): the first message of a new session names it.
	if s.info.Created && !s.loop.titled {
		if err := s.runner.SetSessionTitle(s.hostedCtx, s.id, line); err != nil {
			return nil, false, err
		}
		title := personal.SessionTitle(line)
		s.setTitle(title)
		s.notice(Notice{Kind: NoticeTitle, Args: map[string]any{"title": title}})
		s.loop.titled = true
	}
	// Step 6 (chat_turn.go:278-293): UserPromptSubmit, then a lost reply.
	if s.hooks != nil {
		submit := s.BaseEvent("UserPromptSubmit")
		submit.Prompt = redact.Secrets(line)
		// Injected covers every non-keyboard source, the same flag the transcript records.
		submit.Injected = in.Injected
		resp := s.hooks.Call(s.hostedCtx, submit)
		r.hookNotice(resp.Notice)
		r.pendingContext = AppendContext(r.pendingContext, sugahooks.AdditionalContext(resp))
	}
	if lost := s.loop.takeLostReply(); lost != "" {
		// A reply received during an interrupt race still reaches the model.
		s.notice(Notice{Kind: NoticeLostReply, Args: map[string]any{"text": sugahooks.TruncateOutput(lost, 200)}})
		r.pendingContext = AppendContext(r.pendingContext, lost)
	}
	// Step 7 (chat_turn.go:294-296): a Stop that asked to continue makes this turn
	// its follow-up.
	turnStopActive := r.stopHookActive || s.bgStop.TakeBlocked()
	r.stopHookActive = false
	// Step 8 (chat_turn.go:297; the terminal mode part is the front end's).
	s.inbox.SetBusy(true)
	// Step 9 (chat_turn.go:298-325): the turn begins; the front end gets turn_input
	// with the real origin (design D10). The terminal mode switch moved here from
	// before BeginTurn.
	hostTurn, err := s.BeginTurn(Input{Text: line, Images: in.Images, Mode: ModeFollowUp, Source: sourceOrDefault(in),
		Injected: in.Injected, Hops: in.Hops, Deliveries: deliveryRefs(deliveries)})
	if err != nil {
		s.inbox.SetBusy(false)
		return nil, false, err
	}
	// The host turn ends with its wrap-up: a Close that began during the turn only
	// completes after this.
	defer hostTurn.Finish()
	turnStart := time.Now()
	r.front.TurnStarted(hostTurn)
	// Step 10 (chat_turn.go:326-361): the model runs; PostToolUse follows each tool
	// result.
	result, runErr := hostTurn.Run(personal.RunRequest{
		SessionID:     s.id,
		Prompt:        line,
		Images:        in.Images,
		SystemContext: AppendContext(req.SystemPrefix, r.pendingContext),
		Injected:      in.Injected,
		PreInjected:   pre,
		Hops:          in.Hops,
	}, r.postToolUse)
	rep := TurnReport{Result: result, Err: runErr}
	// Step 11 (chat_turn.go:362-375): a normal answer, judged while the turn's
	// context is still up.
	if runErr == nil && result.Status != agentcore.RunYielded {
		r.front.AfterAnswer(hostTurn.Context(), &rep)
	}
	// Step 12 (chat_turn.go:376-386): the turn's input ends, then its outcome is
	// read before End releases the context.
	r.front.TurnInputEnded()
	rep.Outcome = hostTurn.Outcome()
	turnCancelled := hostTurn.Cancelled()
	hostTurn.End(result, runErr)
	s.inbox.SetBusy(false)
	// Step 13 (chat_turn.go:387-413): the context is spent; what the turn hands back,
	// and the fate of every message it carried (design D2).
	r.pendingContext = ""
	rep.Returned = append(append([]personal.Steer(nil), result.ReturnedSteers...), rep.Outcome.Unaccepted()...)
	rep.Completed = runErr == nil && (result.State == personal.RunCompleted || result.State == personal.RunInputRequired)
	s.SettleTurn(deliveries, heldIDs, rep.Completed)
	receiptsSent = true
	rep.Cancelled = rep.Outcome.Aborted || turnCancelled || result.State == personal.RunCanceled ||
		errors.Is(runErr, context.Canceled)
	rep.Elapsed = time.Since(turnStart)
	// Step 14 (chat_turn.go:416-428): the process ended (SIGINT): no Stop, and the
	// session ends with the context error.
	if runErr != nil && s.hostedCtx.Err() != nil {
		rep.Interrupted = true
		s.loop.addDropped(len(rep.Returned))
		r.front.TurnEnded(rep)
		return nil, false, s.hostedCtx.Err()
	}
	// Step 15 (chat_turn.go:429-462): errors, the status line, notices, statistics.
	r.front.TurnEnded(rep)
	// Step 16 (chat_turn.go:414-416, :463-474): every turn end sends Stop, "turn
	// finished, back to waiting for input".
	stopMessage := result.Output
	switch {
	case runErr != nil:
		stopMessage = "Error: " + runErr.Error()
	case result.Status == agentcore.RunYielded:
		stopMessage = ""
	}
	if s.hooks != nil {
		stop := s.BaseEvent("Stop")
		stop.LastAssistant = sugahooks.TruncateOutput(redact.Secrets(stopMessage), StopHookLimit)
		stop.StopHookActive = turnStopActive
		if s.bgStop == nil {
			s.setStopWait(s.hooks.StartStop(s.hostedCtx, stop))
		} else if err := s.bgStop.Start(s.hostedCtx, stop); err != nil {
			// No task slot (tasks.max_running): wait at the prompt as before.
			s.notice(Notice{Kind: NoticeStopBackgroundFailed, Args: map[string]any{"error": err.Error()}})
			s.setStopWait(s.hooks.StartStop(s.hostedCtx, stop))
		}
	}
	// Step 17 (chat_turn.go:475-476): the idle clock runs from now.
	s.idle.EndTurn(result)
	// Step 18 (chat_turn.go:477-500): the front end ends or advances its chains and
	// may ask for a push turn.
	push, pushed := r.front.AfterTurn(rep)
	// Step 19 (chat_turn.go:490-495): a second Ctrl-C or an exit during the turn:
	// nothing of the inserted messages runs and any push is ignored.
	if rep.Outcome.Exited || s.ExitPending() {
		s.loop.addDropped(len(rep.Returned))
		return nil, true, nil
	}
	// Step 20 (chat_turn.go:496-501; the interrupt is new, design D1): a push turn
	// cuts a Stop wait short like typing does, its reply joins that turn.
	if pushed && push != nil {
		s.interruptStopWait()
		return push, false, nil
	}
	// Step 21 (chat_turn.go:502-518).
	if len(rep.Returned) == 0 {
		return nil, false, nil
	}
	if !rep.Completed {
		// A cancelled or failed turn takes every inserted message back and does not
		// run it (design D4): the person decides what happens next.
		ids := make([]string, 0, len(rep.Returned))
		texts := make([]string, 0, len(rep.Returned))
		for _, b := range rep.Returned {
			ids = append(ids, b.ID)
			texts = append(texts, b.Text)
		}
		s.SettleSendSteers(ids, ErrDiscarded)
		r.front.ReturnSteers(texts)
		return nil, false, nil
	}
	// A completed turn's undelivered messages run at once (design D3), before any
	// queued delivery or task notice.
	s.interruptStopWait()
	return steerTurnOf(rep.Returned), false, nil
}

// postToolUse sends PostToolUse for a tool result: hooks.post_tool_use decides
// which tools send it and under which name (chat_turn.go:340-361).
func (r *loopRun) postToolUse(eventCtx context.Context, event personal.Event) error {
	s := r.s
	if s.hooks == nil || event.Kind != "tool_result" {
		return nil
	}
	toolName, send := s.hooks.PostToolName(event.ToolName)
	if !send {
		return nil
	}
	post := s.BaseEvent("PostToolUse")
	post.ToolName = toolName
	post.ToolOutput = sugahooks.TruncateOutput(redact.Secrets(event.Text), ToolHookLimit)
	r.hookNotice(s.hooks.Call(eventCtx, post).Notice)
	return nil
}

// hookNotice shows a notice a hook server returned (nothing for an empty one).
func (r *loopRun) hookNotice(text string) {
	if text == "" {
		return
	}
	r.s.notice(Notice{Kind: NoticeHookNotice, Args: map[string]any{"text": text}})
}

// deliveryRefs names the queue deliveries a turn carries for turn_input
// (chat_delivery.go:22-28).
func deliveryRefs(deliveries []Queued) []Delivery {
	out := make([]Delivery, 0, len(deliveries))
	for _, d := range deliveries {
		out = append(out, Delivery{ID: d.ID, From: d.From})
	}
	return out
}

// steerTurnOf is the turn the messages handed back by a completed turn run as
// (steering.go:376-395). Only typed here: one turn of the person's own input. Only
// from elsewhere: an injected turn on all of them. Both: the person's line holds
// what was typed here and the messages from elsewhere go in front of it as injected
// messages (Pre), so none of them is stored or judged as the person's request.
func steerTurnOf(backs []personal.Steer) *TurnRequest {
	req := &TurnRequest{}
	var all, typed []string
	for _, b := range backs {
		req.SteerIDs = append(req.SteerIDs, b.ID)
		all = append(all, b.Text)
		sender := personal.SteerSender(b.Source)
		if sender == "" {
			typed = append(typed, b.Text)
			continue
		}
		req.Pre = append(req.Pre, personal.Steer{ID: b.ID, Text: b.Text, Source: "send:" + sender})
	}
	if len(typed) == 0 {
		req.Pre = nil
		req.Input = Input{Text: strings.Join(all, "\n"), Injected: true}
		return req
	}
	req.Input = Input{Text: strings.Join(typed, "\n")}
	return req
}

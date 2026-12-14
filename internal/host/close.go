package host

import (
	"context"

	sugahooks "github.com/inhere/suga/internal/hooks"
)

// Reasons Close is called with; they only label the log line of a failed release.
const (
	CloseExit      = "exit"
	CloseTakenOver = "taken_over"
	CloseError     = "error"
)

// ExitWarning builds the notice for one thing dropped on exit (n is the count the
// warning names; unused for the "!!" results).
func ExitWarning(what string, n int) Notice {
	return Notice{Kind: NoticeExitWarning, Args: map[string]any{"what": what, "n": n}}
}

// Close runs the exit sequence of an idle session (a turn that is running when
// the person leaves is still ended by the front end, as before). It is the
// mirror of Open and of the defers chat used to stack, run in their reverse
// order:
//
//  1. the exit warnings (discarded queue, held session messages, follow-ups,
//     inserted messages, "!!" results, a hook reply never delivered) and the
//     SessionEnd hook, only for a session that was started;
//  2. the host unbinds the asker it bound (the front end is told the step too);
//  3. the idle consolidation stops;
//  4. the front end restores the terminal title and closes its input;
//  5. the claim lock is released (idempotent) and the registry slot and the
//     session lock go, in this order: the lock goes last, a taker waits for it.
//
// A failing release is logged, never fatal (GR109). Close is idempotent.
//
// Close during a turn only begins the exit and returns at once (it may be called
// from the front end's key goroutine, which the turn's wrap-up waits for): the
// session is marked exiting, the Inbox stops handing out input, the turn is
// cancelled and marked as ended by the exit. The goroutine that runs the turns
// finishes the exit by calling Close again once the turn's wrap-up (Stop
// decision, delivery receipts) is through; Done is closed after the sequence.
func (s *Session) Close(reason string) {
	s.mu.Lock()
	turn := s.turn
	if turn != nil {
		s.exiting = true
		if !s.exitPending {
			s.exitPending, s.exitReason = true, reason
		}
		s.mu.Unlock()
		s.inbox.BeginExit()
		turn.exit()
		return
	}
	s.exiting = true
	s.mu.Unlock()
	s.closeOnce.Do(func() {
		s.closeNow(reason)
		close(s.done)
	})
}

// ExitPending reports that Close began the exit during a turn and the sequence
// still has to run (the caller closes again after the turn's wrap-up).
func (s *Session) ExitPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitPending
}

func (s *Session) closeNow(reason string) {
	s.inbox.BeginExit()
	s.mu.Lock()
	s.closing = true
	started := s.started
	s.mu.Unlock()
	exit, _ := s.frontend.(ExitHooks)
	// A Stop wait Run holds ends first: the reply it had already received counts as
	// a lost reply in the warnings below.
	s.interruptStopWait()
	if started {
		s.exitWarnings(exit)
		if s.hooks != nil && s.id != "" {
			s.hooks.Call(context.Background(), s.BaseEvent("SessionEnd"))
		}
	}
	// The host gave the runtime's asker its binding, so the host takes it back; the
	// front end still sees the step (it has nothing of its own to undo here).
	s.unbindAsker()
	exitStep(exit, StepUnbindAsker)
	s.idle.Close()
	exitStep(exit, StepRestoreTitle)
	exitStep(exit, StepCloseInput)
	s.releaseClaim()
	s.emitState()
	if s.server != nil {
		warnRelease("process slot ("+reason+")", s.server.Close())
	}
	if s.releaseLock != nil {
		warnRelease("session lock ("+reason+")", s.releaseLock())
	}
	s.cancel(nil)
}

func exitStep(exit ExitHooks, step string) {
	if exit != nil {
		exit.ExitStep(step)
	}
}

// exitWarnings says what the session drops on its way out. The front end holds
// part of that state (queued follow-ups, inserted messages it did not run, "!!"
// results, a hook reply), the rest is the host's.
func (s *Session) exitWarnings(exit ExitHooks) {
	// Messages queued by `suga send` that never became a turn: fail their senders
	// (exit 3 for `send --wait` style callers) and tell the person how many were dropped.
	if n := s.inbox.DiscardQueued(); n > 0 {
		s.notice(ExitWarning(ExitDiscardedQueue, n))
	}
	// Session messages held at the automatic-reply limit never ran either: the
	// person learns how many were still waiting when the session ends (design
	// session_message).
	if n := s.HeldSessionCount(); n > 0 {
		s.notice(ExitWarning(ExitHeldSession, n))
	}
	var followUps, steersDropped int
	var localPending bool
	if exit != nil {
		followUps, steersDropped, localPending = exit.ExitCounts()
	}
	driven := s.loop.isDriven()
	if driven {
		// Run counts the inserted messages it dropped itself. The front end's count
		// (ExitCounts) only exists for the old chat loop and is 0 there anyway once
		// Run drives; T07 removes the front end's count together with ExitLostReply.
		steersDropped = s.loop.droppedSteers()
	}
	// Messages queued during a turn that never got their turn either (the session
	// ended first): they are not persisted, so they go now.
	if followUps > 0 {
		s.notice(ExitWarning(ExitFollowUps, followUps))
	}
	// Messages `suga send --steer` inserted into the last turn: they will not run
	// either, and their senders are told here rather than by a dropped connection.
	s.DiscardPendingSendSteers()
	if steersDropped > 0 {
		// Messages inserted into the last turn that the session did not run (it was
		// leaving, or the turn was): the person sees how many are gone.
		s.notice(ExitWarning(ExitSteersDropped, steersDropped))
	}
	if localPending {
		// "!!" results collected for the next message that was never sent: they are
		// dropped with the session (the commands themselves ran).
		s.notice(ExitWarning(ExitLocalContext, 0))
	}
	lost := ""
	if driven {
		lost = s.loop.takeLostReply()
	} else if exit != nil {
		// The old chat loop keeps its own lost reply (removed with it in T07).
		lost = exit.ExitLostReply()
	}
	if lost != "" {
		s.notice(Notice{Kind: NoticeExitWarning, Args: map[string]any{"what": ExitLostReply, "text": sugahooks.TruncateOutput(lost, 200)}})
	}
}

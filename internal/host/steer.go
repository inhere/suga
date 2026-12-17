package host

// Submit offers the person's input to the session and answers at once where it
// went. During a turn a steer input is inserted into the turn (Steered when the
// turn takes it, Returned with the original text when it does not: the turn was
// already ending, or Err says its inbox is full); a follow-up is handed back, as
// the host keeps no follow-up queue of its own yet (the front end queues it).
// With no turn running the input starts one (Started: the caller runs it). While
// the session is exiting nothing is accepted.
func (s *Session) Submit(in Input) SubmitResult {
	s.mu.Lock()
	exiting := s.exiting || s.closing || s.sealed
	turn := s.turn
	s.mu.Unlock()
	switch {
	case exiting:
		return SubmitResult{Disposition: DispositionRejected, Text: in.Text}
	case turn == nil:
		return SubmitResult{Accepted: true, Disposition: DispositionStarted}
	case in.Mode == ModeSteer:
		return turn.submit(in)
	}
	return SubmitResult{Disposition: DispositionReturned, Text: in.Text}
}

// SettleTurn reports the fate of the messages a turn carried (design D2): a
// completed turn processed every one of them (heldIDs are the messages an earlier
// failure held for this turn, which it just ran as its context); a failed or
// cancelled turn failed them instead, and holds what is still queued for the
// person's next turn - nothing is retried on its own, so a sender always sees the
// failure rather than a silent second attempt.
func (s *Session) SettleTurn(deliveries []Queued, heldIDs []string, completed bool) {
	s.inbox.Settle(deliveries, heldIDs, completed)
	if completed {
		return
	}
	// A turn cut short because the session itself is ending (SIGTERM, the input
	// closed) is no failure barrier: the queued messages stay queued, and the exit
	// path reports them as discarded (design step 5) instead of holding them for a
	// person who is leaving.
	if s.ctx != nil && s.ctx.Err() != nil {
		return
	}
	s.HoldQueuedDeliveries()
}

// HoldQueuedDeliveries is the failure barrier (design D2): the messages a failed
// turn never took leave the queue for the held session messages, so the person's
// next turn carries them instead of a retry loop with the sender. It returns how
// many were moved.
func (s *Session) HoldQueuedDeliveries() int {
	return s.inbox.HoldQueued(func(delivery Queued) {
		s.HoldSessionMessage(delivery.Line)
		s.HoldSessionMessageID(delivery.ID)
	})
}

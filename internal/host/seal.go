package host

// SealInputs is the stop gate's synchronous sealing step: it refuses any new
// delivery or turn for this session and fails what is still queued in its
// Inbox. The caller (the web server's stop controller) has already decided to
// stop; the full Close sequence still runs later through closeAll.
//
// It returns the number of queued deliveries that were discarded.
func (s *Session) SealInputs() (discarded int) {
	s.mu.Lock()
	s.sealed = true
	s.mu.Unlock()
	return s.inbox.DiscardQueued()
}

// PendingInputs is the number of deliveries this session has accepted but not
// taken yet: the stop controller counts them as unfinished work before a
// non-forced stop may be accepted.
func (s *Session) PendingInputs() int {
	return s.inbox.PendingDeliveries()
}

// isSealed reports that SealInputs closed this session's input.
func (s *Session) isSealed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sealed
}

// settleRefusedBatch fails the deliveries an input carried when the front end
// refused to turn that input into a turn (for example because stopping has
// begun); a sender waiting on a receipt must not be left hanging.
func (s *Session) settleRefusedBatch(batch []Queued) {
	if len(batch) == 0 {
		return
	}
	s.inbox.Settle(batch, nil, false)
}

package host

import "github.com/inhere/suga/pkg/agentcore/tasks"

// State is the whole snapshot of the session the front end reads (Frontend.State).
// It is re-sent from every point where one of its parts changes (emitState). The
// Stop wait phase and the front end's follow-up count come from the session loop
// (Run); without one the phase is never stop_wait and FollowUp is 0.

// emitState builds the snapshot and hands it to the front end.
//
// It is called from goroutines of every kind (a tool asking, the session socket,
// the turn, the keyboard) and never under a session lock: the front end is called
// with nothing held, and a State handler may call back into the session. To keep
// the snapshots in order without a lock held over the callback, one caller at a
// time delivers: a caller that finds another one delivering only marks the state
// dirty, and the delivering caller builds one more snapshot before it returns.
func (s *Session) emitState() {
	s.emitMu.Lock()
	if s.emitting {
		s.dirty = true
		s.emitMu.Unlock()
		return
	}
	s.emitting = true
	s.emitMu.Unlock()
	for {
		s.frontend.State(s.snapshot())
		s.emitMu.Lock()
		if !s.dirty {
			s.emitting = false
			s.emitMu.Unlock()
			return
		}
		s.dirty = false
		s.emitMu.Unlock()
	}
}

// snapshot reads every part of the State. Each part is read under its own lock,
// one after the other, never nested.
func (s *Session) snapshot() State {
	s.stateMu.Lock()
	var waiting Waiting
	if n := len(s.waiting); n > 0 {
		waiting = s.waiting[n-1]
	}
	asking, turnActive, title := len(s.waiting) > 0, s.turnActive, s.title
	s.stateMu.Unlock()
	front, stopWait := s.loop.stateParts()
	phase := PhaseIdle
	switch {
	case asking:
		phase = PhaseWaiting
	case turnActive:
		phase = PhaseTurn
	case stopWait:
		phase = PhaseStopWait
	}
	st := State{
		Phase: phase, Waiting: waiting,
		Queue: Queue{Deliveries: s.inbox.Pending(), Held: s.HeldSessionCount()},
		Session: SessionInfo{ID: s.id, Title: title, Model: s.runner.Model(),
			Mode: s.opts.ApprovalMode, Cwd: s.cwd},
	}
	if front != nil {
		// Called with no lock held: the front end's queue has a lock of its own.
		st.Queue.FollowUp = front.FollowUps()
	}
	if turnActive {
		s.mu.Lock()
		turn := s.turn
		s.mu.Unlock()
		st.Queue.Steer = turn.pendingSteers()
	}
	if s.opts.Tasks != nil {
		for _, info := range s.opts.Tasks.List(s.id) {
			if info.Status == tasks.Running {
				st.Tasks.Running++
			}
		}
	}
	return st
}

// setTurnActive records that a turn runs (or ended) and sends the State.
func (s *Session) setTurnActive(active bool) {
	s.stateMu.Lock()
	s.turnActive = active
	s.stateMu.Unlock()
	s.emitState()
}

// setTitle records the session's title and sends the State.
func (s *Session) setTitle(title string) {
	s.stateMu.Lock()
	s.title = title
	s.stateMu.Unlock()
	s.emitState()
}

// addWaiting puts a question into the waiting set and sends the State.
func (s *Session) addWaiting(w Waiting) {
	s.stateMu.Lock()
	s.waiting = append(s.waiting, w)
	s.stateMu.Unlock()
	s.emitState()
}

// removeWaiting takes the answered question out of the waiting set and sends the
// State.
func (s *Session) removeWaiting(id string) {
	s.stateMu.Lock()
	for i, w := range s.waiting {
		if w.ID == id {
			s.waiting = append(s.waiting[:i:i], s.waiting[i+1:]...)
			break
		}
	}
	s.stateMu.Unlock()
	s.emitState()
}

package web

import (
	"errors"
	"sync"

	"github.com/inhere/suga/internal/host"
)

// errStopping is the write-path error once the server accepted a stop: the
// controller has sealed every hosted session and refuses new work.
var errStopping = errors.New("suga web is stopping")

// stopController owns the running/stopping state and the admission gate shared
// by HTTP writes and the web session loops. All fields are guarded by mu.
//
// Lock order: stopController.mu may call pending() while held; pending() reads
// the host table and the session input queues, so it must never call back into
// the controller or take the host table lock in the opposite order. The
// controller's own methods never take another lock while mu is held.
type stopController struct {
	mu           sync.Mutex
	stopping     bool
	admitted     int // turns admitted at Intercept/TakeFollowUp and not ended
	activeInputs int // submits/opens currently deciding whether to enter
	pending      func() int
}

func newStopController(pending func() int) *stopController {
	return &stopController{pending: pending}
}

func (c *stopController) isStopping() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stopping
}

// admitStart reserves one turn start at the web loop boundary. A false answer
// means stopping began first and the input must not become a turn.
func (c *stopController) admitStart() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return false
	}
	c.admitted++
	return true
}

func (c *stopController) releaseAdmit() {
	c.mu.Lock()
	if c.admitted > 0 {
		c.admitted--
	}
	c.mu.Unlock()
}

// beginInput reserves one HTTP submit/open decision. It closes the gap between
// the handler check and the input reaching the queue: a non-forced stop counts
// this in-flight input instead of accepting a stop in the middle of it.
func (c *stopController) beginInput() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return false
	}
	c.activeInputs++
	return true
}

func (c *stopController) endInput() {
	c.mu.Lock()
	if c.activeInputs > 0 {
		c.activeInputs--
	}
	c.mu.Unlock()
}

// evaluate atomically checks pending work and switches running -> stopping.
// force bypasses the pending check; an already-stopping controller is
// idempotent. pending is the count seen before the decision (0 when already
// stopping).
func (c *stopController) evaluate(force bool) (accepted bool, pending int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return true, 0
	}
	pending = c.admitted + c.activeInputs
	if c.pending != nil {
		pending += c.pending()
	}
	if !force && pending > 0 {
		return false, pending
	}
	c.stopping = true
	return true, pending
}

// stopping reports the Server's controller state (always initialized by
// NewServer; tests building a Server literal get false).
func (s *Server) stopping() bool {
	return s.stop != nil && s.stop.isStopping()
}

// stopRequest evaluates a stop and, when accepted, synchronously seals every
// hosted session. It does not trigger Serve's shutdown yet: the admin endpoint
// writes its response first, and callers that have no response call
// RequestStop.
func (s *Server) stopRequest(force bool) (accepted bool, pending int) {
	if s.stop == nil {
		return false, 0
	}
	accepted, pending = s.stop.evaluate(force)
	if accepted {
		s.sealHostedSessions()
	}
	return accepted, pending
}

// RequestStop is the CLI/foreground entry: decide, seal and trigger shutdown.
// It is idempotent once stopping has begun.
func (s *Server) RequestStop(force bool) (accepted bool, pending int) {
	accepted, pending = s.stopRequest(force)
	if accepted {
		s.requestShutdown()
	}
	return accepted, pending
}

func (s *Server) requestShutdown() {
	if s.shutdownCh == nil {
		return
	}
	s.shutdownOnce.Do(func() { close(s.shutdownCh) })
}

func (s *Server) sealHostedSessions() {
	if s.hosts != nil {
		s.hosts.sealForStop()
	}
}

// pendingStopWork counts the work a non-forced stop must refuse: running/
// waiting turns, queued or admitted web inputs and deliveries not yet taken.
// The controller adds its own admitted/activeInputs counters separately.
func (s *Server) pendingStopWork() int {
	if s.hosts == nil {
		return 0
	}
	n := 0
	for _, h := range s.hosts.snapshot() {
		if h.fe == nil {
			continue
		}
		if st, ok := h.fe.StateSnapshot(); ok && (st.Phase == string(host.PhaseTurn) || st.Phase == string(host.PhaseWaiting)) {
			n++
		}
		n += h.fe.pendingWorkCount()
		if h.sess != nil {
			n += h.sess.PendingInputs()
		}
	}
	return n
}

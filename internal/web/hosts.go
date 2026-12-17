package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/process"
)

// Error codes of the session table (shared with the front end).
const (
	codeCwdMissing   = "cwd_missing"
	codeHostChanged  = "host_changed"
	codeTakeoverBusy = "takeover_busy"
	codeSessionBusy  = "session_busy"
)

// errNotHosted: the session is not hosted by this process (no web session in
// the table), so there is nothing to answer, stop or send to.
var errNotHosted = errors.New("session is not hosted by this process")

// errServerClosing refuses an open once the server began to shut down.
var errServerClosing = errors.New("suga web is shutting down")

// openFailure is an open error mapped to its HTTP answer.
type openFailure struct {
	Status int
	Code   string
	Err    error
}

func (e *openFailure) Error() string { return e.Err.Error() }
func (e *openFailure) Unwrap() error { return e.Err }

// classifyOpenError maps what OpenSession or host.Open returned. The order
// matters: ErrSessionHeldInProcess wraps process.ErrSessionLocked, so it must
// be tested first or a second open in the same process would read as busy.
func classifyOpenError(err error) *openFailure {
	var claim *host.ClaimError
	switch {
	case errors.Is(err, ErrCwdMissing):
		return &openFailure{http.StatusConflict, codeCwdMissing, err}
	case errors.As(err, &claim):
		if claim.Reason == host.ClaimBusy {
			return &openFailure{http.StatusConflict, codeTakeoverBusy, err}
		}
		return &openFailure{http.StatusConflict, codeHostChanged, err}
	case errors.Is(err, personal.ErrSessionHeldInProcess):
		// This process holds the session already (its registration failed, so
		// the continue check did not stop us): hosted, not busy and not a 500.
		return &openFailure{http.StatusConflict, codeHostChanged, err}
	case errors.Is(err, process.ErrSessionLocked):
		return &openFailure{http.StatusConflict, codeSessionBusy, err}
	}
	return &openFailure{http.StatusInternalServerError, codeInternal, err}
}

// webHost is one web session of this process: the host session, its front end
// and the goroutine that runs it.
type webHost struct {
	id string
	// ready is closed when the open finished (openErr says how).
	ready   chan struct{}
	openErr error
	// opened is set under hMu when the open succeeded.
	opened bool

	fe   *frontend
	sess *host.Session
	rt   *Runtime
	// finished is closed when the run goroutine is done: Run returned, the
	// session was closed and its runtime released, and the entry removed.
	finished chan struct{}
	// ownClose: the web side itself began the close (idle release, exit), so a
	// Run that returns nil or context.Canceled is the normal end.
	ownClose atomic.Bool

	// Guarded by hostTable.hMu.
	releasing bool
	idleSince time.Time
}

// hostTable is the table of the web sessions this process hosts.
type hostTable struct {
	s *Server

	// hMu guards the table and the fields marked above. Session.Close is never
	// called with it held (a Close runs hooks and can block).
	hMu    sync.Mutex
	m      map[string]*webHost
	closed bool

	// idleAfter is how long a session must be idle before it is released;
	// idleEvery is the check interval. Tests shorten both.
	idleAfter, idleEvery time.Duration

	// run is Session.Run; tests inject an error return.
	run func(*host.Session, host.LoopFront) error
}

const (
	defaultIdleAfter = 30 * time.Minute
	defaultIdleEvery = time.Minute
)

func newHostTable(s *Server) *hostTable {
	return &hostTable{s: s, m: map[string]*webHost{}, idleAfter: defaultIdleAfter, idleEvery: defaultIdleEvery,
		run: func(sess *host.Session, f host.LoopFront) error { return sess.Run(f) }}
}

// install connects the table to the server hooks the streams and the host view
// read (called before Serve).
func (t *hostTable) install() {
	t.s.frontOf = t.frontOf
	t.s.localHost = t.hostView
	t.s.pendingSessions = t.pendingSessions
	t.s.closeSessions = t.closeAll
}

func (t *hostTable) now() time.Time {
	if t.s.deps.Now != nil {
		return t.s.deps.Now()
	}
	return time.Now()
}

// lookup is the opened, still-registered host of a session.
func (t *hostTable) lookup(id string) *webHost {
	t.hMu.Lock()
	defer t.hMu.Unlock()
	if h := t.m[id]; h != nil && h.opened {
		return h
	}
	return nil
}

func (t *hostTable) frontOf(id string) *frontend {
	if h := t.lookup(id); h != nil {
		return h.fe
	}
	return nil
}

// hostView is the web_self view of a session this process hosts.
func (t *hostTable) hostView(id string) (hostDTO, bool) {
	h := t.lookup(id)
	if h == nil {
		return hostDTO{}, false
	}
	state := "idle"
	if st, ok := h.fe.StateSnapshot(); ok && st.Phase != string(host.PhaseIdle) {
		state = "busy"
	}
	return hostDTO{Kind: HostWebSelf, PID: os.Getpid(), State: state, Deliverable: true}, true
}

func (t *hostTable) pendingSessions() []string {
	var out []string
	for _, h := range t.snapshot() {
		if h.fe.HasPending() {
			out = append(out, h.id)
		}
	}
	return out
}

// snapshot is the opened hosts, copied so callers work without hMu.
func (t *hostTable) snapshot() []*webHost {
	t.hMu.Lock()
	defer t.hMu.Unlock()
	out := make([]*webHost, 0, len(t.m))
	for _, h := range t.m {
		if h.opened {
			out = append(out, h)
		}
	}
	return out
}

// sealForStop closes the table and seals every opened host synchronously: new
// HTTP sends and socket deliveries are refused at once, without waiting for the
// SessionEnd hooks that Close runs later in closeAll.
func (t *hostTable) sealForStop() {
	t.hMu.Lock()
	t.closed = true
	all := make([]*webHost, 0, len(t.m))
	for _, h := range t.m {
		if h.opened && h.fe != nil && h.sess != nil {
			all = append(all, h)
		}
	}
	t.hMu.Unlock()
	for _, h := range all {
		h.fe.sealStopping()
		h.sess.SealInputs()
	}
}

// runningTurns counts the hosted sessions whose phase is turn or waiting.
func (t *hostTable) runningTurns() int {
	n := 0
	for _, h := range t.snapshot() {
		if st, ok := h.fe.StateSnapshot(); ok && (st.Phase == string(host.PhaseTurn) || st.Phase == string(host.PhaseWaiting)) {
			n++
		}
	}
	return n
}

// Hosted returns the web session of this process (nil when none).
func (t *hostTable) Hosted(id string) *webHost { return t.lookup(id) }

// Open returns the web session for req: the hosted one, or a newly opened one.
// req.ResumeID empty opens a new session. takeover asks a live owner to leave
// (only a resume can take over). Opens of one session are single-flight: a
// second caller waits for the first open and shares its result. ctx only bounds
// the wait; the open itself runs under the server's session context.
func (t *hostTable) Open(ctx context.Context, req OpenRequest, takeover bool) (*webHost, error) {
	for {
		h, wait, err := t.acquire(req, takeover)
		if err != nil {
			return nil, err
		}
		if wait != nil {
			// A release is in progress: wait for it, then open again.
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		select {
		case <-h.ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if h.openErr != nil {
			return nil, h.openErr
		}
		return h, nil
	}
}

// acquire finds or creates the table entry. When this caller created it, the
// open runs here before returning. wait is non-nil while the entry is being
// released.
func (t *hostTable) acquire(req OpenRequest, takeover bool) (h *webHost, wait <-chan struct{}, err error) {
	if req.ResumeID == "" {
		// A new session has no id yet, so nothing to single-flight on.
		t.hMu.Lock()
		closed := t.closed
		t.hMu.Unlock()
		if closed {
			return nil, nil, &openFailure{http.StatusConflict, codeHostChanged, errServerClosing}
		}
		h = newWebHost("")
		t.doOpen(h, req, takeover)
		return h, nil, nil
	}
	t.hMu.Lock()
	if t.closed {
		t.hMu.Unlock()
		return nil, nil, &openFailure{http.StatusConflict, codeHostChanged, errServerClosing}
	}
	if cur := t.m[req.ResumeID]; cur != nil {
		if cur.releasing {
			fin := cur.finished
			t.hMu.Unlock()
			return nil, fin, nil
		}
		t.hMu.Unlock()
		return cur, nil, nil
	}
	h = newWebHost(req.ResumeID)
	t.m[req.ResumeID] = h
	t.hMu.Unlock()
	t.doOpen(h, req, takeover)
	return h, nil, nil
}

func newWebHost(id string) *webHost {
	return &webHost{id: id, ready: make(chan struct{}), finished: make(chan struct{})}
}

// doOpen runs the open and settles h: on success the run goroutine starts, on
// failure the entry is removed. Either way ready is closed last.
func (t *hostTable) doOpen(h *webHost, req OpenRequest, takeover bool) {
	err := t.openInto(h, req, takeover)
	t.hMu.Lock()
	if err != nil {
		h.openErr = err
		if h.id != "" && t.m[h.id] == h {
			delete(t.m, h.id)
		}
		close(h.finished)
	} else {
		h.opened = true
		t.m[h.id] = h
	}
	t.hMu.Unlock()
	if err == nil && t.s.stopping() {
		// The stop was accepted while this session was still opening: seal it
		// before its loop can take a turn.
		h.fe.sealStopping()
		h.sess.SealInputs()
	}
	close(h.ready)
	if err == nil {
		go t.runHost(h)
	}
}

// openInto builds the runtime, opens the host session and wires the front end.
func (t *hostTable) openInto(h *webHost, req OpenRequest, takeover bool) error {
	if t.s.deps.OpenSession == nil {
		return &openFailure{http.StatusInternalServerError, codeInternal, errors.New("no session factory configured")}
	}
	ctx := t.s.baseCtx
	rt, err := t.s.deps.OpenSession(ctx, req)
	if err != nil {
		return classifyOpenError(err)
	}
	fe := newFrontend(t.s.log, t.s.bcast)
	fe.loopFront.gate = t.s.stop
	o := rt.Options
	o.Kind = host.KindWeb
	o.Register, o.HoldLock, o.Claim, o.Interactive = true, true, true, true
	o.Takeover = takeover
	o.Frontend = fe
	o.CanAsk = fe.CanAsk
	if req.ResumeID == "" {
		// A new session records origin web; a resumed one keeps its own.
		o.Mode, o.Origin, o.NewTitle = host.OpenNew, personal.OriginWeb, "New chat"
	} else {
		o.Mode, o.SessionID, o.Origin = host.OpenResume, req.ResumeID, ""
	}
	if req.ResumeID != "" {
		// Notices raised while the session opens (register_failed, took_over) are
		// published under the id the page already watches; a new session has no id
		// until Open returns.
		fe.bind(req.ResumeID)
	}
	sess, err := host.Open(ctx, o)
	if err != nil {
		t.closeRuntime(rt)
		return classifyOpenError(err)
	}
	h.id = sess.ID()
	fe.bind(h.id)
	fe.attach(sess)
	sess.SetInput(fe.source())
	h.fe, h.sess, h.rt = fe, sess, rt
	return nil
}

func (t *hostTable) closeRuntime(rt *Runtime) {
	if rt == nil || rt.Close == nil {
		return
	}
	if err := rt.Close(); err != nil {
		t.s.log.Warn("web: session runtime close failed", "error", err)
	}
}

// runHost is the goroutine of one hosted session: it runs the loop and, when
// the loop returns, closes everything in the order of the design.
func (t *hostTable) runHost(h *webHost) {
	err := t.run(h.sess, h.fe)
	// First step: from here on every send gets host_changed, even while the
	// SessionEnd hook of the Close below runs (WPS-1).
	h.fe.runReturned()
	reason := t.classify(h, err)
	// Always close the session, then wait for the sequence to finish.
	h.sess.Close(reason)
	<-h.sess.Done()
	t.closeRuntime(h.rt)
	t.hMu.Lock()
	if t.m[h.id] == h {
		delete(t.m, h.id)
	}
	t.hMu.Unlock()
	close(h.finished)
}

// classify turns Run's result into the Close reason and reports it: a takeover
// is announced, the web side's own close is normal, anything else is logged and
// pushed to the page.
func (t *hostTable) classify(h *webHost, err error) string {
	var taken *host.TakenOverError
	switch {
	case errors.As(err, &taken):
		t.s.log.Info("web session taken over", "session", h.id, "by", taken.By)
		h.fe.Notice(host.Notice{Kind: host.NoticeTakenOver, Args: map[string]any{"pid": taken.By}})
		return host.CloseTakenOver
	case h.ownClose.Load() && (err == nil || errors.Is(err, context.Canceled)):
		return host.CloseExit
	}
	msg := "the session loop ended without being asked to"
	if err != nil {
		msg = err.Error()
	}
	t.s.log.Warn("web session ended with an error", "session", h.id, "error", msg)
	h.fe.emit("notice", noticeDTO{Kind: "session_error", Params: map[string]any{"error": msg}, Failure: true})
	return host.CloseError
}

// Send gives text to the session of req: it opens it when this process does not
// host it yet (new when req.ResumeID is empty), then submits. It returns the
// session id and where the text went. A send that meets a session being released
// waits for the release and opens it again once.
func (t *hostTable) Send(ctx context.Context, req OpenRequest, text string, mode host.InputMode) (string, SubmitOutcome, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		h, err := t.Open(ctx, req, false)
		if err != nil {
			return "", SubmitOutcome{}, err
		}
		out, err := h.fe.Submit(text, mode)
		if err == nil {
			return h.id, out, nil
		}
		lastErr = err
		if !errors.Is(err, errHostChanged) || !t.isReleasing(h) {
			return h.id, SubmitOutcome{}, err
		}
		// The release marked the entry after the lookup: wait it out and reopen.
		select {
		case <-h.finished:
		case <-ctx.Done():
			return h.id, SubmitOutcome{}, ctx.Err()
		}
		if req.ResumeID == "" {
			req.ResumeID = h.id
		}
	}
	return "", SubmitOutcome{}, lastErr
}

func (t *hostTable) isReleasing(h *webHost) bool {
	t.hMu.Lock()
	defer t.hMu.Unlock()
	return h.releasing
}

// SendHosted submits to a session this process already hosts without opening.
func (t *hostTable) SendHosted(id, text string, mode host.InputMode) (SubmitOutcome, error) {
	h := t.lookup(id)
	if h == nil {
		return SubmitOutcome{}, errNotHosted
	}
	return h.fe.Submit(text, mode)
}

// Stop cancels the running turn of a hosted session: ok is false when this
// process does not host it, stopped when a turn was running.
func (t *hostTable) Stop(id string) (stopped, ok bool) {
	h := t.lookup(id)
	if h == nil {
		return false, false
	}
	return h.fe.Stop(), true
}

// Answer answers an open question of a hosted session.
func (t *hostTable) Answer(id, qid, reply string) error {
	h := t.lookup(id)
	if h == nil {
		return errNotHosted
	}
	return h.fe.Answer(qid, reply)
}

// Takeover opens the session this process does not host, asking a live owner
// to leave; it submits nothing. Refused while this process hosts it already.
func (t *hostTable) Takeover(ctx context.Context, req OpenRequest) (*webHost, error) {
	if req.ResumeID == "" {
		return nil, fmt.Errorf("takeover needs a session id")
	}
	if h := t.lookup(req.ResumeID); h != nil {
		return nil, &openFailure{http.StatusConflict, "not_takeover_target", errors.New("session is hosted by this process")}
	}
	return t.Open(ctx, req, true)
}

package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	appconfig "github.com/inhere/suga/internal/config"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Session is one hosted session: the session itself, its lock, its registry
// slot, its hooks, its idle consolidation and the input a person or another
// session offers it. A front end drives it; it owns no screen.
type Session struct {
	runner   *personal.Runner
	opts     OpenOptions
	id       string
	info     OpenInfo
	existed  bool
	frontend Frontend

	ctx       context.Context
	hostedCtx context.Context
	cancel    context.CancelCauseFunc
	cwd       string

	inbox  *Inbox
	hooks  sugahooks.Client
	bgStop *BackgroundStop
	idle   *Idle

	server      *personalprocess.Server
	name        string
	slot        int
	releaseLock func() error
	// holdCtx puts the hold credential into a context that does not derive from
	// the session's (the idle scheduler's); nil without a hold.
	holdCtx      func(context.Context) context.Context
	releaseClaim func()
	// askerBound is true once Open bound the session's asker to opts.Asker.
	askerBound bool

	// mu guards closing and started: a takeover arrives on a socket goroutine
	// while the session's own goroutine may be closing it.
	mu           sync.Mutex
	closing      bool
	started      bool
	startContext string
	closeOnce    sync.Once

	// turn is the turn between BeginTurn and Finish, exiting that Close began the
	// exit while a turn ran, exitPending/exitReason that the exit sequence still
	// has to run, sealed that SealInputs refuses further input (all guarded by
	// mu); done ends when it has run.
	turn        *Turn
	exiting     bool
	exitPending bool
	exitReason  string
	sealed      bool
	done        chan struct{}

	// steerMu guards steerSeq, the counter naming the messages typed into a turn.
	steerMu  sync.Mutex
	steerSeq int
	// sendMu guards sendSeq, sendSettled and sendReqIDs: the ids of the messages the
	// session socket inserted, the senders waiting for their fate and the sender's
	// message ID behind each synthetic steer ID.
	sendMu      sync.Mutex
	sendSeq     int
	sendSettled map[string]chan error
	sendReqIDs  map[string]string
	// steerDeliverMu serializes --steer deliveries so checking the message ID,
	// inserting into the turn and recording the state happen as one step.
	steerDeliverMu sync.Mutex
	// sessionMu guards sessionHeld, the session messages that arrived at the
	// automatic-reply limit and wait for the next turn the person starts. Each
	// record keeps the line with its message ID so a turn cannot take one without
	// the other.
	sessionMu   sync.Mutex
	sessionHeld []heldSessionMessage

	// loop is what Run keeps across turns (loop.go).
	loop loopState

	// stateMu guards what State reads that no other lock covers: the questions
	// waiting for an answer (oldest first), whether a turn is between BeginTurn
	// and End, and the title. It is a leaf lock: nothing is called under it.
	stateMu    sync.Mutex
	waiting    []Waiting
	turnActive bool
	title      string
	// emitMu guards emitting and dirty, the hand-off that keeps State snapshots in
	// order without calling the front end under a lock (see emitState).
	emitMu   sync.Mutex
	emitting bool
	dirty    bool
}

// discardFrontend drops every notice and cannot answer questions.
type discardFrontend struct{}

func (discardFrontend) Event(Event)   {}
func (discardFrontend) Notice(Notice) {}
func (discardFrontend) Ask(context.Context, tools.Question) (string, error) {
	return "", tools.ErrCannotAsk
}
func (discardFrontend) State(State) {}

// NewSession builds a Session for id on ctx without opening, claiming,
// registering or locking anything: the pieces Open fills in are left empty. Open
// uses it, and tests that need a session around one piece build it with it.
func NewSession(ctx context.Context, runner *personal.Runner, id string, fe Frontend) *Session {
	return NewSessionOn(ctx, runner, id, fe, NewInbox())
}

// NewSessionOn is NewSession over an Inbox the caller already shares with its
// input source.
func NewSessionOn(ctx context.Context, runner *personal.Runner, id string, fe Frontend, inbox *Inbox) *Session {
	if fe == nil {
		fe = discardFrontend{}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	cwd, _ := os.Getwd()
	s := &Session{
		runner: runner, id: id, frontend: fe, ctx: ctx, cancel: cancel, cwd: cwd,
		hostedCtx:    personal.WithHostedSession(ctx, id),
		inbox:        inbox,
		done:         make(chan struct{}),
		releaseClaim: func() {},
		info:         OpenInfo{SessionID: id, Source: SourceStartup},
	}
	// Deliveries and task wake-ups change the State without a Session method in
	// between, so the Inbox tells the session.
	inbox.SetOnChange(s.emitState)
	return s
}

// ID is the hosted session's id.
func (s *Session) ID() string { return s.id }

// Existed reports that the session existed before Open (it was continued, not
// created).
func (s *Session) Existed() bool { return s.existed }

// Info is what Open settled on: where the session came from and its stored title.
func (s *Session) Info() OpenInfo { return s.info }

// Context is the session's context: it ends with a takeover (TakenOverBy names
// the new owner), carries the hosted-session mark and the credential of the
// session lock hold, and ends for good at Close.
func (s *Session) Context() context.Context { return s.hostedCtx }

// Bind returns ctx carrying what Context() carries (the hosted-session mark and
// the credential of the session lock hold) that also ends when the session does
// (a takeover, Close). The caller keeps ctx's own values and cancellation, which
// is what a front end needs for a request it answers under its own context (an
// ACP prompt: the connection orders its notifications by values of the request
// context). The CancelFunc releases the binding and must be called.
func (s *Session) Bind(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.holdCtx != nil {
		ctx = s.holdCtx(ctx)
	}
	ctx = personal.WithHostedSession(ctx, s.id)
	ctx, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(s.ctx, func() { cancel(context.Cause(s.ctx)) })
	return ctx, func() {
		stop()
		cancel(context.Canceled)
	}
}

// Frontend is the front end the session talks to.
func (s *Session) Frontend() Frontend { return s.frontend }

// Name is the short name the session registered under ("" when it did not
// register or registration failed).
func (s *Session) Name() string { return s.name }

// Inbox is where deliveries, task wake-ups and the person's input are merged.
func (s *Session) Inbox() *Inbox { return s.inbox }

// Hooks is the session's hook client, recording every run (nil: no hooks).
func (s *Session) Hooks() sugahooks.Client { return s.hooks }

// Idle is the idle consolidation (nil when it is off; every method is nil safe).
func (s *Session) Idle() *Idle { return s.idle }

// BackgroundStop is the background Stop runner (nil unless configured; its
// TakeBlocked is nil safe). It exists after Start.
func (s *Session) BackgroundStop() *BackgroundStop { return s.bgStop }

// SetIdle replaces the idle consolidation (tests).
func (s *Session) SetIdle(idle *Idle) { s.idle = idle }

// SetHooks replaces the hook client (tests).
func (s *Session) SetHooks(hooks sugahooks.Client) { s.hooks = hooks }

// SetBackgroundStop replaces the background Stop runner (tests).
func (s *Session) SetBackgroundStop(b *BackgroundStop) { s.bgStop = b }

// SetBusy tells the process registry a turn runs (or ended): `suga ps` shows it.
func (s *Session) SetBusy(busy bool) {
	if s.server != nil {
		_ = s.server.SetBusy(busy)
	}
}

// Done is closed once the exit sequence has run (Close).
func (s *Session) Done() <-chan struct{} { return s.done }

// nextSteerID names one message typed into a turn of this session, so the display
// and the trace tell them apart (the turn reports each delivery with its id).
func (s *Session) nextSteerID() string {
	s.steerMu.Lock()
	defer s.steerMu.Unlock()
	s.steerSeq++
	return fmt.Sprintf("k%d", s.steerSeq)
}

// Closing reports that the session is ending (a takeover, or Close).
func (s *Session) Closing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closing
}

// notice sends a notice to the session's front end.
func (s *Session) notice(n Notice) { s.frontend.Notice(n) }

// takeover is the session socket's answer to a takeover request of another
// process: it ends this session through its context, unless a turn is running.
func (s *Session) takeover(by string) error {
	if s.inbox.Busy() {
		return personalprocess.ErrTakeoverBusy
	}
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	s.cancel(&TakenOverError{By: by})
	return nil
}

// Open opens the session o describes: it finds or creates it, runs the continue
// check, takes the session lock, registers the session and wires the hooks, the
// task wake-up and the idle consolidation. The caller closes the result with
// Close; on an error nothing is left held.
func Open(ctx context.Context, o OpenOptions) (*Session, error) {
	if o.Runner == nil {
		return nil, errors.New("host: Open needs a Runner")
	}
	info, existed, err := openSession(ctx, &o)
	if err != nil {
		return nil, err
	}
	if o.BeforeClaim != nil {
		if err := o.BeforeClaim(ctx, info); err != nil {
			return nil, err
		}
	}
	s := NewSession(ctx, o.Runner, info.SessionID, o.Frontend)
	s.opts, s.info, s.existed = o, info, existed
	if o.Dir != "" {
		// The session directory the caller named replaces the process directory
		// everywhere the host reads it (hook events, the registry, the tool gate).
		s.cwd = o.Dir
	}
	s.title = info.StartupTitle
	if info.Created {
		s.title = o.NewTitle
	}
	ok := false
	defer func() {
		if !ok {
			s.releaseClaim()
			if s.releaseLock != nil {
				warnRelease("session lock", s.releaseLock())
			}
			if s.server != nil {
				warnRelease("process slot", s.server.Close())
			}
			s.cancel(nil)
		}
	}()
	slot, allocated := 0, false
	if o.Register && o.Kind != "" && o.Kind != personalprocess.KindChat && o.Runner.ProcessRoot() != "" {
		slot, allocated = personalprocess.AllocSlot(), true
		defer func() {
			if !ok && s.server == nil {
				personalprocess.ReleaseSlot(slot)
			}
		}()
	}
	s.slot = slot
	// Continuing a session another live process has open is refused (or, with
	// Takeover, that process is asked to leave); the claim lock stays held until
	// this process has registered, so two simultaneous openers cannot both pass.
	if o.Claim && info.Source == SourceResume {
		release, err := claimSession(ctx, o.Runner, s.id, slot, o.Takeover, s.frontend)
		if err != nil {
			return nil, err
		}
		s.releaseClaim = release
	}
	if o.HoldLock && s.id != "" {
		token, release, err := holdSessionLockAfterTakeover(ctx, o.Runner, s.id, o.Takeover)
		if err != nil {
			return nil, err
		}
		s.releaseLock = release
		// The credential of the hold travels in the session context: every call made
		// under it (turns, :compact, undo, the idle consolidation) skips the file
		// lock this session already holds (personal.HeldIn).
		s.hostedCtx = personal.WithHold(s.hostedCtx, token)
		s.holdCtx = func(c context.Context) context.Context { return personal.WithHold(c, token) }
	}
	s.hooks = RecordHooks(o.Hooks, o.Runner)
	// The PreToolUse hook gates tool calls through the approval layer, which runs it
	// before its own decision (see hooks_gate.go). The gate comes from the client
	// itself: the recording wrapper above only forwards Client, so GateOf on it would
	// find no gate (the gate records its own trace events, with the runner).
	if gate := sugahooks.GateOf(o.Hooks); gate != nil && o.SetCallRewriter != nil {
		o.SetCallRewriter(newToolGate(gate, o.Runner, s.cwd, o.Translator))
	}
	s.wireTasks()
	s.idle = NewIdle(o.Runner, s.id, o.Idle.After, o.Idle.MinRatio, s.frontend, o.Idle.ScheduleOptions, o.Idle.Observer)
	s.idle.SetContext(s.holdCtx)
	if o.Register && o.Runner.ProcessRoot() != "" {
		// The delivery endpoint is the session's own: `suga send --steer` inserts its
		// message into the turn running right now, and the sender's message ID names
		// the message in a receipt or a status query.
		server, name, err := registerProcess(s.id, o.Kind, slot, s.cwd, o.Runner, s.Deliver, s.inbox.DeliveryState, s.frontend)
		if err != nil {
			// Registration only adds the local session socket (`suga send`, gofer delivery);
			// losing it must not end the session. The common cause is a SUGA_HOME deep enough
			// that <root>/<pid>.sock exceeds the platform's socket path limit.
			s.notice(Notice{Kind: NoticeRegisterFailed, Args: map[string]any{"error": err.Error()}})
			if allocated {
				// The slot was reserved for a registration that never happened: nothing
				// else gives it back (Close only releases the slot of a running server).
				personalprocess.ReleaseSlot(slot)
			}
		} else {
			s.server, s.name = server, name
			server.SetTakeover(s.takeover)
		}
	}
	s.releaseClaim() // registered: a later opener sees this process's record
	s.bindAsker()
	ok = true
	return s, nil
}

// markUsedInteractively records that a continued session was used interactively
// (a variable so a test can make it fail).
var markUsedInteractively = func(ctx context.Context, runner *personal.Runner, id string) error {
	return runner.MarkSessionUsedInteractively(ctx, id)
}

// openSession finds or creates the session o names, and marks a continued one as
// used interactively when asked.
func openSession(ctx context.Context, o *OpenOptions) (OpenInfo, bool, error) {
	runner := o.Runner
	info := OpenInfo{Source: SourceStartup}
	existed := false
	markInteractive := func(id string) {
		if !o.Interactive {
			return
		}
		// A failure is reported and never fatal: the session is usable either way.
		if err := markUsedInteractively(context.WithoutCancel(context.Background()), runner, id); err != nil {
			notify(o.Frontend, Notice{Kind: NoticeInteractiveMarkFailed, Args: map[string]any{"session": id, "error": err.Error()}})
		}
	}
	switch o.Mode {
	case OpenFrom:
		model, err := runner.Handoff(ctx, personal.HandoffRequest{SourceID: o.From, NewID: o.SessionID, Title: o.NewTitle, Origin: runner.SessionOrigin(o.Origin)})
		if err != nil {
			return info, false, personal.SessionNotFound(err, o.From)
		}
		info.SessionID, info.Created = model.ID, true
	case OpenResume:
		info.Source = SourceResume
		model, err := runner.LoadSession(ctx, o.SessionID)
		if err != nil {
			return info, false, personal.SessionNotFound(err, o.SessionID)
		}
		info.SessionID, info.StartupTitle = model.ID, model.Title
		existed = true
		markInteractive(model.ID)
	case OpenSessionID:
		model, err := runner.LoadSession(ctx, o.SessionID)
		if err == nil {
			// Opening an existing session by id continues it: report resume, like claude.
			info.SessionID, info.StartupTitle = model.ID, model.Title
			info.Source = SourceResume
			existed = true
			markInteractive(model.ID)
		} else if errors.Is(err, personal.ErrSessionNotFound) {
			model, err = runner.NewSessionFor(ctx, o.SessionID, o.NewTitle, runner.SessionOrigin(o.Origin))
			if err != nil {
				return info, false, err
			}
			info.SessionID, info.Created = model.ID, true
		} else {
			return info, false, err
		}
	default:
		model, err := runner.NewSessionFor(ctx, "", o.NewTitle, runner.SessionOrigin(o.Origin))
		if err != nil {
			return info, false, err
		}
		info.SessionID, info.Created = model.ID, true
	}
	return info, existed, nil
}

// TranscriptPath is where the session's transcript is written ("" when
// transcripts are off).
func TranscriptPath(id string) string {
	// With transcripts disabled no file is written, so do not advertise a path.
	if id == "" || !appconfig.TranscriptsEnabled() {
		return ""
	}
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "transcripts", id+".jsonl")
}

// BaseEvent is a hook event of this session with the fields every event carries.
func (s *Session) BaseEvent(name string) sugahooks.Event {
	return sugahooks.Event{Name: name, SessionID: s.id, CWD: s.cwd, TranscriptPath: TranscriptPath(s.id)}
}

func ensureTranscriptFile(path, sessionID string) {
	if path == "" || !appconfig.TranscriptsEnabled() {
		return
	}
	transcript, err := personal.OpenTranscript(filepath.Dir(path), sessionID)
	if err != nil {
		return
	}
	_ = transcript.Close()
}

// Start runs the SessionStart hook and sets up the background Stop runner. The
// front end calls it once the session is on screen; it returns the additional
// context the hook supplied for the first turn. Close runs the exit warnings and
// the SessionEnd hook only for a session that was started.
func (s *Session) Start() string {
	s.mu.Lock()
	s.started = true
	s.mu.Unlock()
	defer s.emitState()
	if s.hooks != nil && s.id != "" {
		ensureTranscriptFile(TranscriptPath(s.id), s.id)
		start := s.BaseEvent("SessionStart")
		start.Source = s.info.Source
		resp := s.hooks.Call(s.ctx, start)
		s.notice(Notice{Kind: NoticeHookNotice, Args: map[string]any{"text": resp.Notice}})
		s.startContext = sugahooks.AdditionalContext(resp)
	}
	if s.hooks != nil && s.opts.StopBackground && s.opts.Tasks != nil && s.id != "" {
		s.bgStop = NewBackgroundStop(s.hooks, s.opts.Tasks, s.id)
	}
	return s.startContext
}

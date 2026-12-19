package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/testutil"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// logFrontend is a Frontend (with the exit and delivery hooks) that appends what
// it is asked to do to a shared log, so a test can assert the order.
type logFrontend struct {
	log *callLog
	// followUps, localPending and warning are what the front end reports to Close
	// and Deliver.
	followUps    int
	localPending bool
	warning      string
}

type callLog struct {
	mu      sync.Mutex
	entries []string
}

func (l *callLog) add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, fmt.Sprintf(format, args...))
}

func (l *callLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.entries...)
}

func (f *logFrontend) Event(Event) {}
func (f *logFrontend) Notice(n Notice) {
	what, _ := n.Args["what"].(string)
	f.log.add("notice:%s:%s", n.Kind, what)
}
func (f *logFrontend) Ask(context.Context, tools.Question) (string, error) {
	return "", tools.ErrCannotAsk
}
func (f *logFrontend) State(State) {}
func (f *logFrontend) ExitCounts() (int, bool) {
	return f.followUps, f.localPending
}
func (f *logFrontend) ExitStep(step string)       { f.log.add("step:%s", step) }
func (f *logFrontend) DeliveryWarning(int) string { return f.warning }

var _ interface {
	Frontend
	ExitHooks
	DeliveryHooks
} = (*logFrontend)(nil)

// callHooks is a hook client that logs every event it is called with.
type callHooks struct {
	log    *callLog
	notice string
}

func (h *callHooks) Call(_ context.Context, ev sugahooks.Event) sugahooks.Response {
	h.log.add("hook:%s:%s", ev.Name, ev.Source)
	return sugahooks.Response{Notice: h.notice}
}
func (h *callHooks) StartStop(context.Context, sugahooks.Event) sugahooks.Wait { return nil }
func (h *callHooks) PostToolName(tool string) (string, bool)                   { return tool, true }

// hostRunner is a Runner with a process registry and a lock root in a short
// directory (socket paths have a length limit).
func hostRunner(t *testing.T) (*personal.Runner, string) {
	t.Helper()
	root := filepath.Join(testutil.Dir(t), "run")
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	return runnerOn(t, repo, root), root
}

// runnerOn is another Runner on the same store and registry as hostRunner's.
func runnerOn(t *testing.T, repo *store.Store, root string) *personal.Runner {
	t.Helper()
	runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok")), ProcessRoot: root, LockRoot: root})
	assert.Require(t, assert.NoErr(t, err))
	return runner
}

func chatOpen(runner *personal.Runner, fe Frontend) OpenOptions {
	return OpenOptions{Runner: runner, Origin: personal.OriginChat, NewTitle: "New chat", Kind: personalprocess.KindChat,
		Register: true, HoldLock: true, Claim: true, Frontend: fe}
}

func TestOpenNewRegistersHoldsAndCloseReleases(t *testing.T) {
	runner, root := hostRunner(t)
	log := &callLog{}
	sess, err := Open(testCtx(t), chatOpen(runner, &logFrontend{log: log}))
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, sess.ID() != "")
	assert.False(t, sess.Existed())
	assert.True(t, sess.Info().Created)
	assert.Eq(t, SourceStartup, sess.Info().Source)
	assert.True(t, sess.Name() != "")
	records, err := personalprocess.List(root)
	assert.NoErr(t, err)
	assert.Require(t, assert.Len(t, records, 1))
	assert.Eq(t, sess.ID(), records[0].SessionID)
	assert.Eq(t, sess.Name(), records[0].Name)
	// The session lock is held: the same process cannot take it a second time.
	_, _, err = personal.AcquireHold(root, sess.ID())
	assert.True(t, errors.Is(err, personal.ErrSessionHeldInProcess))
	by, ok := personal.HostedSessionFrom(sess.Context())
	assert.True(t, ok)
	assert.Eq(t, sess.ID(), by)

	sess.Close(CloseExit)
	sess.Close(CloseExit) // idempotent
	records, err = personalprocess.List(root)
	assert.NoErr(t, err)
	assert.Eq(t, 0, len(records))
	_, release, err := personal.AcquireHold(root, sess.ID())
	assert.Require(t, assert.NoErr(t, err))
	assert.NoErr(t, release())
	assert.Err(t, sess.Context().Err())
}

func TestOpenModes(t *testing.T) {
	t.Run("a session id that does not exist is created under it, then continued", func(t *testing.T) {
		runner, _ := hostRunner(t)
		o := chatOpen(runner, nil)
		o.Mode, o.SessionID, o.Register = OpenSessionID, "sess-by-id-001", false
		first, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "sess-by-id-001", first.ID())
		assert.False(t, first.Existed())
		first.Close(CloseExit)
		second, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, second.Existed())
		assert.Eq(t, SourceResume, second.Info().Source)
		second.Close(CloseExit)
	})
	t.Run("resume of a missing session is an error and holds nothing", func(t *testing.T) {
		runner, root := hostRunner(t)
		o := chatOpen(runner, nil)
		o.Mode, o.SessionID = OpenResume, "nope"
		_, err := Open(testCtx(t), o)
		assert.Err(t, err)
		assert.True(t, errors.Is(err, personal.ErrSessionNotFound))
		_, release, lockErr := personal.AcquireHold(root, "nope")
		assert.Require(t, assert.NoErr(t, lockErr))
		assert.NoErr(t, release())
	})
	t.Run("a handoff starts a new session from the source", func(t *testing.T) {
		repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = repo.Close() })
		runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok"), mock.Final("summary"))})
		assert.Require(t, assert.NoErr(t, err))
		src, err := runner.NewSession(testCtx(t), "src-sess-00001", "source")
		assert.Require(t, assert.NoErr(t, err))
		_, err = runner.Run(testCtx(t), personal.RunRequest{SessionID: src.ID, Prompt: "hello"})
		assert.Require(t, assert.NoErr(t, err))
		o := chatOpen(runner, nil)
		o.Mode, o.From, o.Register = OpenFrom, src.ID, false
		sess, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, sess.ID() != src.ID)
		assert.True(t, sess.Info().Created)
		assert.False(t, sess.Existed())
		sess.Close(CloseExit)
	})
}

func TestOpenResumeContinueCheck(t *testing.T) {
	t.Run("a live owner refuses the open and nothing stays held", func(t *testing.T) {
		runner, root := hostRunner(t)
		model, err := runner.NewSession(testCtx(t), "s-live-0000001", "t")
		assert.Require(t, assert.NoErr(t, err))
		otherLiveRecord(t, root, model.ID)
		log := &callLog{}
		o := chatOpen(runner, &logFrontend{log: log})
		o.Mode, o.SessionID = OpenResume, model.ID
		o.BeforeClaim = func(context.Context, OpenInfo) error { log.add("before_claim"); return nil }
		_, err = Open(testCtx(t), o)
		var refused *ClaimError
		assert.Require(t, assert.True(t, errors.As(err, &refused)))
		assert.True(t, errors.Is(err, ErrSessionLive))
		// The session id and the setup come before the continue check (their output
		// precedes the refusal on screen).
		assert.Eq(t, []string{"before_claim"}, log.all())
		_, release, lockErr := personal.AcquireHold(root, model.ID)
		assert.Require(t, assert.NoErr(t, lockErr))
		assert.NoErr(t, release())
		unlock, claimErr := personalprocess.ClaimSession(testCtx(t), root, model.ID, 0)
		assert.NoErr(t, claimErr)
		_ = unlock()
	})
	t.Run("a second open of a session held in this process fails", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = repo.Close() })
		first, err := Open(testCtx(t), chatOpen(runnerOn(t, repo, root), nil))
		assert.Require(t, assert.NoErr(t, err))
		defer first.Close(CloseExit)
		// Another Runner of the same process has no hold of its own: the process
		// table says the session is already hosted here.
		o := chatOpen(runnerOn(t, repo, root), nil)
		o.Mode, o.SessionID, o.Claim, o.Register = OpenResume, first.ID(), false, false
		_, err = Open(testCtx(t), o)
		assert.True(t, errors.Is(err, personal.ErrSessionHeldInProcess))
		// The first session still holds its lock.
		assert.NoErr(t, first.Context().Err())
	})
	t.Run("BeforeClaim failing ends the open", func(t *testing.T) {
		runner, root := hostRunner(t)
		o := chatOpen(runner, nil)
		boom := errors.New("setup failed")
		o.BeforeClaim = func(context.Context, OpenInfo) error { return boom }
		_, err := Open(testCtx(t), o)
		assert.True(t, errors.Is(err, boom))
		records, listErr := personalprocess.List(root)
		assert.NoErr(t, listErr)
		assert.Eq(t, 0, len(records))
	})
}

func TestOpenInteractiveMarkFailureIsANotice(t *testing.T) {
	runner, _ := hostRunner(t)
	model, err := runner.NewSession(testCtx(t), "s-mark-00000001", "t")
	assert.Require(t, assert.NoErr(t, err))
	old := markUsedInteractively
	markUsedInteractively = func(context.Context, *personal.Runner, string) error { return errors.New("db is gone") }
	t.Cleanup(func() { markUsedInteractively = old })
	log := &callLog{}
	o := chatOpen(runner, &logFrontend{log: log})
	o.Mode, o.SessionID, o.Interactive, o.Register = OpenResume, model.ID, true, false
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err)) // never fatal
	defer sess.Close(CloseExit)
	assert.Eq(t, []string{"notice:" + string(NoticeInteractiveMarkFailed) + ":"}, log.all())
}

func TestStartRunsSessionStartAndCloseKeepsTheExitOrder(t *testing.T) {
	runner, root := hostRunner(t)
	log := &callLog{}
	fe := &logFrontend{log: log, followUps: 2, localPending: true}
	o := chatOpen(runner, fe)
	o.Hooks = &callHooks{log: log, notice: "welcome"}
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "", sess.Start())
	// A queued delivery and a held session message that never ran, and an inserted
	// message whose sender still waits.
	_, settled, err := sess.inbox.Enqueue(Queued{Line: "x", From: "cli", Injected: true, Settled: make(chan error, 1)})
	assert.NoErr(t, err)
	sess.HoldSessionMessage("held")
	pending := make(chan error, 1)
	sess.RememberSendSteer("s1", pending)
	// What Run counted: an inserted message it did not run and a hook reply that
	// never reached the model.
	sess.loop.addDropped(1)
	sess.loop.addLostReply("late reply")

	log.add("-- close")
	sess.Close(CloseExit)
	assert.Eq(t, []string{
		"hook:SessionStart:startup",
		"notice:" + string(NoticeHookNotice) + ":",
		"-- close",
		"notice:exit_warning:" + ExitDiscardedQueue,
		"notice:exit_warning:" + ExitHeldSession,
		"notice:exit_warning:" + ExitFollowUps,
		"notice:exit_warning:" + ExitSteersDropped,
		"notice:exit_warning:" + ExitLocalContext,
		"notice:exit_warning:" + ExitLostReply,
		"hook:SessionEnd:",
		"step:" + StepUnbindAsker,
		"step:" + StepRestoreTitle,
		"step:" + StepCloseInput,
	}, log.all())
	// The senders learn the fate of what never ran.
	_ = settled
	select {
	case err := <-pending:
		assert.True(t, errors.Is(err, personalprocess.ErrDiscarded))
	case <-time.After(time.Second):
		t.Fatal("the sender of an inserted message was not told it was discarded")
	}
	// The registry slot and the lock are gone once Close returns.
	records, err := personalprocess.List(root)
	assert.NoErr(t, err)
	assert.Eq(t, 0, len(records))
}

func TestCloseWithoutStartSkipsWarningsAndSessionEnd(t *testing.T) {
	runner, _ := hostRunner(t)
	log := &callLog{}
	o := chatOpen(runner, &logFrontend{log: log, followUps: 3})
	o.Hooks = &callHooks{log: log}
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	sess.HoldSessionMessage("held")
	sess.Close(CloseError)
	assert.Eq(t, []string{"step:" + StepUnbindAsker, "step:" + StepRestoreTitle, "step:" + StepCloseInput}, log.all())
}

// warnRecords collects the records of the default slog logger.
type warnRecords struct {
	mu   sync.Mutex
	logs []slog.Record
}

func (w *warnRecords) Enabled(context.Context, slog.Level) bool { return true }
func (w *warnRecords) Handle(_ context.Context, r slog.Record) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.logs = append(w.logs, r)
	return nil
}
func (w *warnRecords) WithAttrs([]slog.Attr) slog.Handler { return w }
func (w *warnRecords) WithGroup(string) slog.Handler      { return w }

func TestCloseLogsAFailedRelease(t *testing.T) {
	handler := &warnRecords{}
	old := slog.Default()
	slog.SetDefault(slog.New(handler))
	t.Cleanup(func() { slog.SetDefault(old) })

	runner, _ := hostRunner(t)
	sess, err := Open(testCtx(t), chatOpen(runner, nil))
	assert.Require(t, assert.NoErr(t, err))
	realRelease := sess.releaseLock
	sess.releaseLock = func() error {
		_ = realRelease()
		return errors.New("unlock failed")
	}
	sess.Close(CloseExit)

	handler.mu.Lock()
	defer handler.mu.Unlock()
	found := false
	for _, r := range handler.logs {
		if r.Level == slog.LevelWarn && strings.Contains(r.Message, "release failed") {
			r.Attrs(func(a slog.Attr) bool {
				if strings.Contains(a.Value.String(), "unlock failed") {
					found = true
				}
				return true
			})
		}
	}
	assert.True(t, found, "a failed release is logged as a warning")
}

func TestDeliverQueuesHoldsAndWarns(t *testing.T) {
	runner, _ := hostRunner(t)
	log := &callLog{}
	fe := &logFrontend{log: log, warning: "no vision"}
	o := chatOpen(runner, fe)
	o.Register = false
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	defer sess.Close(CloseExit)

	t.Run("a plain message is queued with its label", func(t *testing.T) {
		d, settled, err := sess.Deliver(personalprocess.DeliverRequest{Mode: personalprocess.ModeFollowUp, Text: "hi", From: "cli", ID: "m1"})
		assert.NoErr(t, err)
		assert.False(t, d.Steered)
		assert.True(t, settled != nil)
		res, err := sess.Inbox().Next(testCtx(t), newFakeSource(), nil)
		assert.NoErr(t, err)
		assert.Eq(t, "[来自 cli] hi", res.Input.Text)
	})
	t.Run("a steer without a turn is queued", func(t *testing.T) {
		d, _, err := sess.Deliver(personalprocess.DeliverRequest{Mode: personalprocess.ModeSteer, Text: "now", From: "cli"})
		assert.NoErr(t, err)
		assert.True(t, d.Queued)
		assert.False(t, d.Steered)
	})
	t.Run("a steer reaches the running turn", func(t *testing.T) {
		turn, err := sess.BeginTurn(Input{Text: "go"})
		assert.Require(t, assert.NoErr(t, err))
		defer turn.Finish()
		turn.SetSteerable(true)
		turn.steer = func(msg personal.Steer) (bool, error) {
			log.add("steer:%s:%s:%s", msg.ID, msg.Source, msg.Text)
			return true, nil
		}
		d, settled, err := sess.Deliver(personalprocess.DeliverRequest{Mode: personalprocess.ModeSteer, Text: "now", From: "gofer"})
		assert.NoErr(t, err)
		assert.True(t, d.Steered)
		assert.Eq(t, 1, sess.PendingSendSteers())
		sess.DeliverSendSteer("s1")
		assert.NoErr(t, <-settled)
		assert.Eq(t, 0, sess.PendingSendSteers())
		assert.Contains(t, log.all(), "steer:s1:send:gofer:[来自 gofer] now")
	})
	t.Run("a full steering inbox is refused and the person is told", func(t *testing.T) {
		turn, err := sess.BeginTurn(Input{Text: "go"})
		assert.Require(t, assert.NoErr(t, err))
		defer turn.Finish()
		turn.SetSteerable(true)
		turn.steer = func(personal.Steer) (bool, error) { return false, personal.ErrSteerQueueFull }
		_, _, err = sess.Deliver(personalprocess.DeliverRequest{Mode: personalprocess.ModeSteer, Text: "x", From: "gofer"})
		assert.True(t, errors.Is(err, personalprocess.ErrQueueFull))
		assert.Contains(t, log.all(), "notice:"+string(NoticeSteerFull)+":")
	})
	t.Run("a session message at the reply limit is held, not queued", func(t *testing.T) {
		req := personalprocess.DeliverRequest{Mode: personalprocess.ModeFollowUp, Text: "ping", From: personalprocess.SessionFromPrefix + "ab12", FromName: "peer", Hops: 99, ID: "m9"}
		d, _, err := sess.Deliver(req)
		assert.NoErr(t, err)
		assert.True(t, d.Queued)
		assert.Eq(t, 1, sess.HeldSessionCount())
		// A retry of the held message does not add it a second time.
		d, _, err = sess.Deliver(req)
		assert.NoErr(t, err)
		assert.True(t, d.Queued)
		assert.Eq(t, 1, sess.HeldSessionCount())
		assert.Eq(t, []string{"m9"}, sess.TakeHeldSessionMessageIDs())
		state, _ := sess.Inbox().DeliveryState("m9")
		assert.Eq(t, personalprocess.StateHeld, state)
		assert.Contains(t, log.all(), "notice:"+string(NoticeSessionQueued)+":")
	})
	t.Run("the front end words the warning for pictures", func(t *testing.T) {
		assert.Eq(t, "no vision", sess.deliveryWarning(2))
		assert.Eq(t, "", sess.deliveryWarning(0))
	})
}

// TestHeldSessionMessagesKeepPairs: a held message keeps its line and sender's
// ID in one record, so taking them hands both to the same turn and the old
// line/ID views clear together.
func TestHeldSessionMessagesKeepPairs(t *testing.T) {
	sess, _ := openTurnSession(t)
	sess.HoldSessionMessageWithID("line-1", "id-1")
	sess.HoldSessionMessageWithID("line-2", "id-2")
	assert.Eq(t, []heldSessionMessage{{line: "line-1", id: "id-1"}, {line: "line-2", id: "id-2"}}, sess.takeHeldSessionMessages())
	assert.Eq(t, 0, sess.HeldSessionCount())

	sess.HoldSessionMessage("plain")
	assert.Eq(t, []string{"plain"}, sess.TakeHeldSessionMessages())
	sess.HoldSessionMessageWithID("line-3", "id-3")
	assert.Eq(t, []string{"id-3"}, sess.TakeHeldSessionMessageIDs())
	assert.Eq(t, 0, sess.HeldSessionCount())
}

// TestDeliverSteerMessageID: a `suga send --steer` message that names an ID is
// recorded as steered for status queries and is inserted only once; the ID
// follows the message to its terminal state when it reaches the model, and a
// --wait-processed retry of that ID reads the same fate without a second insert.
func TestDeliverSteerMessageID(t *testing.T) {
	sess, _ := openTurnSession(t)
	turn, err := sess.BeginTurn(Input{Text: "go"})
	assert.Require(t, assert.NoErr(t, err))
	defer turn.Finish()
	turn.SetSteerable(true)
	inserted := 0
	var steerID string
	turn.steer = func(msg personal.Steer) (bool, error) {
		inserted++
		steerID = msg.ID
		return true, nil
	}

	req := personalprocess.DeliverRequest{Mode: personalprocess.ModeSteer, Text: "now", From: "gofer", ID: "m-steer", WaitProcessed: true}
	d, settled, err := sess.Deliver(req)
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, d.Steered)
	assert.Require(t, assert.Eq(t, 1, inserted))
	state, ok := sess.Inbox().DeliveryState("m-steer")
	assert.True(t, ok)
	assert.Eq(t, personalprocess.StateSteered, state)

	// The retry does not insert again and its processed wait follows the first.
	d, dupSettled, err := sess.Deliver(req)
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, d.Steered)
	assert.Require(t, assert.NotNil(t, dupSettled))
	assert.Eq(t, 1, inserted)

	sess.DeliverSendSteer(steerID)
	assert.NoErr(t, <-settled)
	assert.NoErr(t, <-dupSettled)
	state, ok = sess.Inbox().DeliveryState("m-steer")
	assert.True(t, ok)
	assert.Eq(t, personalprocess.StateProcessed, state)

	// A duplicate after that final state gets it at once.
	_, late, err := sess.Deliver(req)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NotNil(t, late))
	select {
	case err := <-late:
		assert.NoErr(t, err)
	default:
		t.Fatal("a duplicate after the final state did not get it at once")
	}
}

func TestTaskWakeStartsAnIdleSession(t *testing.T) {
	runner, _ := hostRunner(t)
	dir := t.TempDir()
	m := tasks.NewManager(tasks.Config{Output: func(sid, id string) (string, string, error) {
		return filepath.Join(dir, id+".txt"), "out:" + sid + ":" + id, nil
	}})
	t.Cleanup(m.Close)
	wake := make(chan struct{}, 1)
	var summarized int
	o := chatOpen(runner, nil)
	o.Register = false
	o.Tasks, o.TaskWake = m, wake
	o.OnTaskNotices = func(infos []tasks.Info) { summarized = len(infos) }
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	defer sess.Close(CloseExit)

	info, err := m.Start(testCtxWithSession(t, sess.ID()), tasks.Spec{Kind: "test", Summary: "job", Run: func(context.Context, io.Writer, tasks.Reporter) (int, error) { return 0, nil }})
	assert.Require(t, assert.NoErr(t, err))
	waitFor(t, func() bool { got, err := m.Get(sess.ID(), info.ID); return err == nil && got.Status != tasks.Running })
	wake <- struct{}{}
	res, err := sess.Inbox().Next(testCtx(t), newFakeSource(), nil)
	assert.NoErr(t, err)
	assert.True(t, res.HasInput)
	assert.True(t, res.Input.Injected)
	assert.StrContains(t, res.Input.Text, info.ID)
	assert.Eq(t, 1, summarized)
}

func TestGuardRefusesHostCommandsDuringATurn(t *testing.T) {
	sess := NewSession(context.Background(), nil, "s1", nil)
	for _, cmd := range []string{"undo", "rewind", "fork", "bg", "other"} {
		assert.NoErr(t, sess.Guard(cmd))
	}
	sess.Inbox().SetBusy(true)
	for _, cmd := range []string{"undo", "rewind", "fork", "bg"} {
		assert.True(t, errors.Is(sess.Guard(cmd), ErrTurnRunning), cmd)
	}
	assert.NoErr(t, sess.Guard("other"))
	sess.Inbox().SetBusy(false)
	assert.NoErr(t, sess.Guard("undo"))
}

func TestIdleReportsThroughTheFrontend(t *testing.T) {
	runner, _ := hostRunner(t)
	model, err := runner.NewSession(testCtx(t), "s-idle-00000001", "t")
	assert.Require(t, assert.NoErr(t, err))
	log := &callLog{}
	idle := NewIdle(runner, model.ID, time.Hour, 0, &logFrontend{log: log}, nil, nil)
	assert.Require(t, assert.NotNil(t, idle))
	// A big last request puts the context over the ratio; an empty session has
	// nothing to consolidate, which is a quiet outcome after the "running" notice.
	idle.lastInput.Store(1 << 30)
	_ = idle.run(testCtx(t))
	idle.Close()
	assert.Eq(t, []string{"notice:" + string(NoticeIdleStatus) + ":"}, log.all())
	// A nil Idle (idle_after 0) does nothing.
	var off *Idle
	off.Touch()
	off.Pause()
	off.Resume()
	off.Close()
	assert.Nil(t, NewIdle(runner, model.ID, 0, 0, nil, nil, nil))
}

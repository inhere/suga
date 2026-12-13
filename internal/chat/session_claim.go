package chat

import (
	"context"
	"errors"
	"fmt"
	"github.com/inhere/suga/internal/host"
	"io"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

// Opening a session that another live chat process still has registered (a window
// left open yesterday, `suga chat --resume` today) would put two processes on one
// session: each keeps its own in-memory view and `suga send` cannot tell them
// apart (issue suga-rp7p). claimSession refuses that by default and, with
// --takeover, asks the old process to exit through its session socket.
//
// Only an interactive chat that continues an existing session goes through here.
// `suga run` and the ACP server never register a process record, so they neither
// are checked nor can be refused: gofer's ACP sessions and `suga send` delivery
// are untouched (a run still takes the session lock per turn as before).

const (
	// claimWait is how long a second opener waits for the claim lock of the first.
	claimWait = 10 * time.Second
	// takeoverWait is how long the old process gets to unregister after it agreed.
	takeoverWait = 10 * time.Second
	// takeoverLockWait covers the gap between the old process dropping its record
	// and releasing the session lock (the lock goes last on its way out).
	takeoverLockWait = 5 * time.Second
)

// takenOverError is the cancel cause of a chat whose session another process took
// over: Run ends normally, with one line naming the new owner.
type takenOverError struct{ by string }

func (e *takenOverError) Error() string { return "session taken over by pid " + e.by }

// takenOverBy reports the process that took this chat's session over, if it did.
func takenOverBy(ctx context.Context) (string, bool) {
	var taken *takenOverError
	if errors.As(context.Cause(ctx), &taken) {
		return taken.by, true
	}
	return "", false
}

// claimRefusal is a localized refusal that still matches its cause with errors.Is
// (personalprocess.ErrSessionLive, ErrTakeoverBusy, ...).
type claimRefusal struct {
	msg   string
	cause error
}

func (e *claimRefusal) Error() string { return e.msg }
func (e *claimRefusal) Unwrap() error { return e.cause }

// chatSlot is the registry slot of a chat process: it hosts one session, in
// slot 0 (the file names of a single-session process stay as they were).
const chatSlot = 0

// claimSession serialises "no other live process has this session, register"
// with a short-lived lock the caller holds until its own record is written
// (release, idempotent), and refuses or takes over a session that is live
// elsewhere. A takeover asks the old process to exit (it prints one line and
// leaves) and waits until its record is gone; nothing is ever killed. A process
// that is running a turn declines: ending it would throw the turn away, and the
// person can wait for it or press Esc there, then retry.
func claimSession(ctx context.Context, runner *personal.Runner, sessionID string, takeover bool, stderr io.Writer, translator i18n.Translator) (release func(), err error) {
	root := runner.ProcessRoot()
	if root == "" || sessionID == "" {
		return func() {}, nil
	}
	tr := trOf(translator)
	unlock, err := personalprocess.ClaimSession(ctx, root, sessionID, claimWait)
	if err != nil {
		return nil, err
	}
	var once sync.Once
	release = func() { once.Do(func() { _ = unlock() }) }
	scan, err := personalprocess.ScanDir(root)
	if err != nil {
		release()
		return nil, err
	}
	others := personalprocess.FindLive(scan.Records, sessionID, os.Getpid(), chatSlot)
	if len(others) == 0 {
		return release, nil
	}
	live := &personalprocess.LiveSessionError{SessionID: sessionID, Others: others}
	params := map[string]any{"session": sessionID, "others": personalprocess.DescribeAll(others)}
	if !takeover {
		release()
		return nil, &claimRefusal{msg: tr.T("status.session.live_elsewhere", params), cause: live}
	}
	by := strconv.Itoa(os.Getpid())
	for _, other := range others {
		switch reqErr := personalprocess.RequestTakeover(other, by); {
		case reqErr == nil:
		case errors.Is(reqErr, personalprocess.ErrTakeoverBusy):
			release()
			return nil, &claimRefusal{msg: tr.T("status.session.takeover_busy", params), cause: reqErr}
		case errors.Is(reqErr, personalprocess.ErrTakeoverUnsupported):
			release()
			return nil, &claimRefusal{msg: tr.T("status.session.takeover_unsupported", params), cause: reqErr}
		default:
			release()
			return nil, reqErr
		}
	}
	if err := personalprocess.WaitGone(ctx, root, sessionID, os.Getpid(), chatSlot, takeoverWait); err != nil {
		release()
		if errors.Is(err, personalprocess.ErrSessionLive) {
			return nil, &claimRefusal{msg: tr.T("status.session.takeover_timeout", params), cause: err}
		}
		return nil, err
	}
	fmt.Fprintln(stderr, tr.T("status.session.took_over", params))
	return release, nil
}

// holdSessionLockAfterTakeover is HoldSessionLock that, after a takeover, waits a
// moment for the old process to release the session lock it drops last.
func holdSessionLockAfterTakeover(ctx context.Context, runner *personal.Runner, sessionID string, takeover bool) (func() error, error) {
	deadline := time.Now().Add(takeoverLockWait)
	for {
		hold, err := runner.HoldSessionLock(sessionID)
		if err == nil || !takeover || !errors.Is(err, personalprocess.ErrSessionLocked) || time.Now().After(deadline) {
			return hold, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// takeover is the session socket's answer to `suga chat --takeover` of another
// process: it ends this chat through the run context, unless a turn is running.
func (s *chatState) takeover(by string) error {
	if s.source.isBusy() {
		return personalprocess.ErrTakeoverBusy
	}
	s.cancelRun(&takenOverError{by: by})
	return nil
}

// isBusy reports whether a turn is running right now.
func (s *chatInputSource) isBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inbox.Busy()
}

// reportTakenOver prints the line a chat shows when another process took its
// session over, and reports whether this was why the chat ends.
func reportTakenOver(ctx context.Context, stderr io.Writer, translator i18n.Translator) bool {
	by, ok := takenOverBy(ctx)
	if ok {
		(&termFrontend{tr: translator, w: stderr}).Notice(host.Notice{Kind: host.NoticeTakenOver, Args: map[string]any{"by": by}})
	}
	return ok
}

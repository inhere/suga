package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

// Opening a session that another live process still has registered (a window
// left open yesterday, `suga chat --resume` today) would put two processes on one
// session: each keeps its own in-memory view and `suga send` cannot tell them
// apart (issue suga-rp7p). The continue check refuses that by default and, with
// Takeover, asks the old process to exit through its session socket.
//
// Only a session that continues an existing session registers and goes through
// here. `suga run` never registers a process record, so it neither is checked
// nor can be refused: gofer's sessions and `suga send` delivery are untouched (a
// run still takes the session lock per turn as before).

const (
	// claimWait is how long a second opener waits for the claim lock of the first.
	claimWait = 10 * time.Second
	// takeoverWait is how long the old process gets to unregister after it agreed.
	takeoverWait = 10 * time.Second
	// takeoverLockWait covers the gap between the old process dropping its record
	// and releasing the session lock (the lock goes last on its way out).
	takeoverLockWait = 5 * time.Second
)

// Reasons of a ClaimError.
const (
	ClaimLive        = "live_elsewhere"
	ClaimBusy        = "takeover_busy"
	ClaimUnsupported = "takeover_unsupported"
	ClaimTimeout     = "takeover_timeout"
)

// ClaimError is a refusal of the continue check. The front end words it from
// Reason and Params (session, others); it still matches its cause with
// errors.Is (personalprocess.ErrSessionLive, ErrTakeoverBusy, ...), and a
// ClaimLive one also matches ErrSessionLive of this package.
type ClaimError struct {
	Reason string
	Params map[string]any
	Cause  error
}

func (e *ClaimError) Error() string { return "session claim refused: " + e.Reason }
func (e *ClaimError) Unwrap() error { return e.Cause }

// Is makes a live-elsewhere refusal match ErrSessionLive.
func (e *ClaimError) Is(target error) bool {
	return target == ErrSessionLive && e.Reason == ClaimLive
}

// TakenOverError is the cancel cause of a session whose owner another process
// took over: the session ends normally, the front end names the new owner.
type TakenOverError struct{ By string }

func (e *TakenOverError) Error() string { return "session taken over by pid " + e.By }

// Is makes the cause match ErrTakenOver.
func (e *TakenOverError) Is(target error) bool { return target == ErrTakenOver }

// TakenOverBy reports the process that took the session of ctx over, if it did.
func TakenOverBy(ctx context.Context) (string, bool) {
	var taken *TakenOverError
	if errors.As(context.Cause(ctx), &taken) {
		return taken.By, true
	}
	return "", false
}

// claimSession serialises "no other live process has this session, register"
// with a short-lived lock the caller holds until its own record is written
// (release, idempotent), and refuses or takes over a session that is live
// elsewhere. A takeover asks the old process to exit (it prints one line and
// leaves) and waits until its record is gone; nothing is ever killed. A process
// that is running a turn declines: ending it would throw the turn away, and the
// person can wait for it or press Esc there, then retry.
func claimSession(ctx context.Context, runner *personal.Runner, sessionID string, slot int, takeover bool, fe Frontend) (release func(), err error) {
	root := runner.ProcessRoot()
	if root == "" || sessionID == "" {
		return func() {}, nil
	}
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
	others := personalprocess.FindLive(scan.Records, sessionID, os.Getpid(), slot)
	if len(others) == 0 {
		return release, nil
	}
	live := &personalprocess.LiveSessionError{SessionID: sessionID, Others: others}
	params := map[string]any{"session": sessionID, "others": personalprocess.DescribeAll(others)}
	if !takeover {
		release()
		return nil, &ClaimError{Reason: ClaimLive, Params: params, Cause: live}
	}
	by := strconv.Itoa(os.Getpid())
	for _, other := range others {
		switch reqErr := personalprocess.RequestTakeover(other, by); {
		case reqErr == nil:
		case errors.Is(reqErr, personalprocess.ErrTakeoverBusy):
			release()
			return nil, &ClaimError{Reason: ClaimBusy, Params: params, Cause: reqErr}
		case errors.Is(reqErr, personalprocess.ErrTakeoverUnsupported):
			release()
			return nil, &ClaimError{Reason: ClaimUnsupported, Params: params, Cause: reqErr}
		default:
			release()
			return nil, reqErr
		}
	}
	if err := personalprocess.WaitGone(ctx, root, sessionID, os.Getpid(), slot, takeoverWait); err != nil {
		release()
		if errors.Is(err, personalprocess.ErrSessionLive) {
			return nil, &ClaimError{Reason: ClaimTimeout, Params: params, Cause: err}
		}
		return nil, err
	}
	notify(fe, Notice{Kind: NoticeTookOver, Args: params})
	return release, nil
}

// holdSessionLockAfterTakeover is AcquireSessionHold that, after a takeover, waits
// a moment for the old process to release the session lock it drops last.
func holdSessionLockAfterTakeover(ctx context.Context, runner *personal.Runner, sessionID string, takeover bool) (personal.HoldToken, func() error, error) {
	deadline := time.Now().Add(takeoverLockWait)
	for {
		token, hold, err := runner.AcquireSessionHold(sessionID)
		if err == nil || !takeover || !errors.Is(err, personalprocess.ErrSessionLocked) || time.Now().After(deadline) {
			return token, hold, err
		}
		select {
		case <-ctx.Done():
			return personal.HoldToken{}, nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// notify sends a notice to fe when there is one.
func notify(fe Frontend, n Notice) {
	if fe != nil {
		fe.Notice(n)
	}
}

// ResolveShortName picks the name a session registers under:
//
//   - the session's stored short name, when it has one and no other live process
//     uses it (a resume goes on under the same address);
//   - a freshly generated name otherwise.
//
// save asks the caller to store the generated name on the session (only a first
// registration does that). taken is true when the stored name is in use by another
// process right now: the session then registers under a temporary name and leaves
// the stored one alone, so the next start finds it free again.
func ResolveShortName(stored string, records []personalprocess.Record, dir string, suffix personalprocess.SuffixSource, slot int) (name string, save, taken bool) {
	isTaken := personalprocess.TakenNames(records, os.Getpid(), slot)
	if stored == "" {
		return personalprocess.NewShortName(dir, isTaken, suffix), true, false
	}
	if !isTaken(stored) {
		return stored, false, false
	}
	return personalprocess.NewShortName(dir, isTaken, suffix), false, true
}

// registerProcess registers the session in the local session socket directory
// (`suga send` and gofer delivery) under the session's short name, and returns
// the server plus the effective name for the banner, `suga ps` and the exit
// summary. The name is generated and stored on the first registration and reused
// by every resume. deliver is where the socket hands an incoming message and
// status answers a status query for a message ID of this process. The record
// declares FeatureImages, so a `suga send --image` sender knows this receiver takes
// pictures (design send --image D2), and FeatureHops, so a session message sender
// knows this session holds a message at the automatic-reply limit instead of
// starting a turn (design session_message). cwd is the session directory
// (Session.cwd): it is recorded as the process Cwd and names the short name.
func registerProcess(sessionID, kind string, slot int, cwd string, runner *personal.Runner, deliver personalprocess.DeliverMessageFunc, status personalprocess.StatusFunc, fe Frontend) (*personalprocess.Server, string, error) {
	ctx := context.Background()
	stored, err := runner.SessionShortName(ctx, sessionID)
	if err != nil {
		return nil, "", err
	}
	records, err := personalprocess.List(runner.ProcessRoot())
	if err != nil {
		return nil, "", err
	}
	name, save, taken := ResolveShortName(stored, records, nameDir(runner, sessionID, cwd), personalprocess.RandomSuffix, slot)
	server, err := personalprocess.StartWith(runner.ProcessRoot(), personalprocess.StartOptions{
		SessionID: sessionID, Name: name, Cwd: cwd, Kind: kind, Slot: slot,
		Features: []string{personalprocess.FeatureImages, personalprocess.FeatureHops},
		Messages: deliver, Status: status,
	})
	if err != nil {
		return nil, "", err
	}
	if save {
		// Losing the stored name only costs a fresh name on the next start, so a
		// failed write is a warning, not the end of the session.
		if err := runner.SaveSessionShortName(ctx, sessionID, name); err != nil {
			notify(fe, Notice{Kind: NoticeNameSaveFailed, Args: map[string]any{"name": name, "error": err.Error()}})
		}
	}
	if taken {
		notify(fe, Notice{Kind: NoticeNameTaken, Args: map[string]any{"stored": stored, "name": name}})
	}
	return server, name, nil
}

// nameDir is the directory a short name comes from: the workspace recorded on the
// session (config `workspace`, else the directory the process was started in,
// which is what fallback holds). Reading the session must never fail the
// registration, so an error keeps the fallback.
func nameDir(runner *personal.Runner, sessionID, fallback string) string {
	model, err := runner.LoadSession(context.Background(), sessionID)
	if err == nil && strings.TrimSpace(model.Cwd) != "" {
		return model.Cwd
	}
	return fallback
}

// warnRelease logs a failed release (GR109): the next scan retries what a failed
// release left behind, so it never changes the result of Close.
func warnRelease(what string, err error) {
	if err != nil {
		slog.Warn("host: release failed", "what", what, "err", err)
	}
}

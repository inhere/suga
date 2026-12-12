package process

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Describe is the one-line identity of a record the errors of this package and
// of its callers show: pid, short name, start time and directory, which is what
// a person needs to tell two windows of one session apart.
func (r Record) Describe() string {
	name := r.Name
	if name == "" {
		name = "-"
	}
	return fmt.Sprintf("pid=%d name=%s started=%s cwd=%s", r.PID, name, r.StartedAt.Local().Format(time.RFC3339), r.CWD)
}

// AmbiguousError is what Resolve returns for a selector that names several
// processes: it keeps the candidates so the message can list them. It matches
// ErrAmbiguous with errors.Is, so existing callers keep working; delivery never
// picks one of them on its own.
type AmbiguousError struct {
	Selector   string
	Candidates []Record
}

func (e *AmbiguousError) Error() string {
	return ErrAmbiguous.Error() + ": " + DescribeAll(e.Candidates)
}

// Unwrap lets errors.Is(err, ErrAmbiguous) hold.
func (e *AmbiguousError) Unwrap() error { return ErrAmbiguous }

// DescribeAll joins the Describe lines of records, one per candidate.
func DescribeAll(records []Record) string {
	lines := make([]string, 0, len(records))
	for _, record := range records {
		lines = append(lines, "["+record.Describe()+"]")
	}
	return strings.Join(lines, "; ")
}

// CandidatesOf returns the candidates of an ambiguous-selector error (nil for any
// other error), for callers that word the message themselves.
func CandidatesOf(err error) []Record {
	var ambiguous *AmbiguousError
	if errors.As(err, &ambiguous) {
		return ambiguous.Candidates
	}
	return nil
}

// ErrSessionLive reports that another live process already has the session
// registered (a chat window left open); LiveSessionError carries who.
var ErrSessionLive = errors.New("session is already open in another running Suga process")

// LiveSessionError is the refusal to attach a second interactive process to a
// session: Others are the live processes registered under the session ID.
type LiveSessionError struct {
	SessionID string
	Others    []Record
}

func (e *LiveSessionError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrSessionLive.Error(), e.SessionID, DescribeAll(e.Others))
}

// Unwrap lets errors.Is(err, ErrSessionLive) hold.
func (e *LiveSessionError) Unwrap() error { return ErrSessionLive }

// FindLive returns the records of sessionID that are not the caller's own
// registration, which is the one at (selfPID, selfSlot): a record of the same
// session in another slot of this very process is a conflict and comes back.
// records come from ScanDir, which already drops dead owners and reused PIDs
// (processAlive checks the recorded start time).
func FindLive(records []Record, sessionID string, selfPID, selfSlot int) []Record {
	var others []Record
	for _, record := range records {
		if record.SessionID == sessionID && !(record.PID == selfPID && record.Slot == selfSlot) {
			others = append(others, record)
		}
	}
	return others
}

// TypeTakeover is the Request.Type that asks a chat to hand its session over and
// exit (`suga chat --resume <id> --takeover`).
const TypeTakeover = "takeover"

// Codes of a refused takeover.
const (
	codeTakeoverBusy = "takeover_busy"
)

// ErrTakeoverBusy is what a takeover gets from a process that is running a turn:
// ending it would throw the turn away, so it refuses and the person decides.
var ErrTakeoverBusy = errors.New("the session's current process is running a turn")

// ErrTakeoverUnsupported means the other process cannot be asked to leave: it is
// an older version (it answers "invalid_request") or has not finished starting.
var ErrTakeoverUnsupported = errors.New("the session's current process cannot be asked to exit")

// TakeoverFunc is what a chat registers (Server.SetTakeover): by names the
// process that takes the session over (shown on the exiting side). It returns
// ErrTakeoverBusy when the process is mid-turn; nil means it will exit.
type TakeoverFunc func(by string) error

// SetTakeover registers the handler of TypeTakeover requests. Without one the
// server answers them with an error, which a takeover reports as unsupported.
func (s *Server) SetTakeover(handler TakeoverFunc) {
	s.mu.Lock()
	s.takeover = handler
	s.mu.Unlock()
}

// handleTakeover answers one takeover request on the session socket.
func (s *Server) handleTakeover(request Request) Response {
	s.mu.RLock()
	handler := s.takeover
	s.mu.RUnlock()
	if request.SessionID != s.Record().SessionID || handler == nil {
		return Response{Error: "invalid_request"}
	}
	if err := handler(request.From); err != nil {
		if errors.Is(err, ErrTakeoverBusy) {
			return Response{Error: codeTakeoverBusy}
		}
		return Response{Error: "takeover_failed"}
	}
	return Response{OK: true}
}

// RequestTakeover asks the process behind record to exit gracefully so by (a
// pid) can take its session over. It only sends the request; WaitGone confirms
// the exit. Nothing is killed: a process that cannot or will not leave is
// reported and the person closes it.
func RequestTakeover(record Record, by string) error {
	_, err := Send(record, Request{Type: TypeTakeover, From: by})
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), codeTakeoverBusy):
		return ErrTakeoverBusy
	case errors.Is(err, ErrNotOnline):
		return nil // it left on its own meanwhile
	case strings.Contains(err.Error(), "invalid_request"), strings.Contains(err.Error(), "takeover_failed"):
		return ErrTakeoverUnsupported
	}
	return err
}

// WaitGone waits until no live record of sessionID other than the caller's own
// (selfPID, selfSlot) is left in root, or timeout passes (the live ones then
// come back as a LiveSessionError).
func WaitGone(ctx context.Context, root, sessionID string, selfPID, selfSlot int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		scan, err := ScanDir(root)
		if err != nil {
			return err
		}
		others := FindLive(scan.Records, sessionID, selfPID, selfSlot)
		if len(others) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return &LiveSessionError{SessionID: sessionID, Others: others}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// claimLockName names the short-lived lock that serialises "check the session is
// free, then register" between two processes opening the same session at once.
func claimLockName(sessionID string) string { return "claim-" + sessionID }

// ClaimSession takes that lock (waiting up to wait) and returns its release. The
// caller holds it from the live-process check until its own record is written,
// so a second opener either sees the first one's record or waits for it.
func ClaimSession(ctx context.Context, root, sessionID string, wait time.Duration) (func() error, error) {
	lock, err := AcquireSessionLockContext(ctx, root, claimLockName(sessionID), wait)
	if err != nil {
		return nil, err
	}
	return lock.Close, nil
}

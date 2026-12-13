package personal

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/inhere/suga/internal/personal/process"
)

// Process-wide session lock hold table (host-core design D8).
//
// The session lock (process.SessionLock) is an OS file lock, so a second
// acquisition from the same process blocks like one from another process. A host
// that keeps a session open for its whole lifetime takes the lock once with
// AcquireHold, which also records it in a process-level table. The returned
// HoldToken travels in ctx (WithHold); every lock-taking site of this process
// (Run, breakSegment, ClearContext, undo) asks HeldIn(ctx, sessionID) and skips
// the file lock when the ctx carries the valid token. This lets a Runner that
// did not take the hold (for example the per-prompt runtime of an ACP session)
// work under a hold taken elsewhere in the same process without locking itself
// out. Nothing here crosses processes or touches disk beyond the file lock.

// ErrSessionHeldInProcess reports that this process already holds the session
// lock through the table. It wraps process.ErrSessionLocked, so callers that
// test for "locked" keep working; the second holder would otherwise only learn
// it after the file lock failed.
var ErrSessionHeldInProcess = errors.New("session is already held in this process")

// sessionLockWait bounds how long Run, breakSegment and ClearContext wait for
// the cross-process lock of a session they do not hold. A variable so tests can
// inject a short value.
var sessionLockWait = 30 * time.Second

// holdKey keys the table: the lock root is part of it so parallel tests with
// different temporary roots never see each other's holds.
type holdKey struct{ root, sessionID string }

type holdEntry struct {
	gen  uint64
	lock *process.SessionLock
}

var (
	holdMu   sync.Mutex
	holdGen  uint64
	holdings = map[holdKey]*holdEntry{}
)

// HoldToken is the credential of one hold. It is only valid while that hold is
// still in the table: a token of a released hold, or one from an earlier hold of
// the same session, never matches.
type HoldToken struct {
	root, sessionID string
	gen             uint64
}

// SessionID returns the session the token was issued for.
func (t HoldToken) SessionID() string { return t.sessionID }

// AcquireHold takes the OS session lock and registers it in the process table.
// A second hold of the same (root, sessionID) in this process fails with
// ErrSessionHeldInProcess; a lock held by another process fails like
// process.AcquireSessionLock with wait 0. The release func is idempotent.
func AcquireHold(root, sessionID string) (HoldToken, func() error, error) {
	key := holdKey{root, sessionID}
	holdMu.Lock()
	defer holdMu.Unlock()
	if _, exists := holdings[key]; exists {
		return HoldToken{}, nil, fmt.Errorf("%w: %w: %s", ErrSessionHeldInProcess, process.ErrSessionLocked, sessionID)
	}
	lock, err := process.AcquireSessionLock(root, sessionID, 0)
	if err != nil {
		return HoldToken{}, nil, err
	}
	holdGen++
	entry := &holdEntry{gen: holdGen, lock: lock}
	holdings[key] = entry
	token := HoldToken{root: root, sessionID: sessionID, gen: entry.gen}
	var once sync.Once
	release := func() error {
		var closeErr error
		once.Do(func() {
			holdMu.Lock()
			defer holdMu.Unlock()
			if holdings[key] == entry {
				delete(holdings, key)
			}
			closeErr = lock.Close()
		})
		return closeErr
	}
	return token, release, nil
}

// valid reports whether the token still names a live hold in the table.
func (t HoldToken) valid() bool {
	holdMu.Lock()
	defer holdMu.Unlock()
	entry := holdings[holdKey{t.root, t.sessionID}]
	return entry != nil && entry.gen == t.gen
}

type holdCtxKey struct{}

// WithHold returns a ctx that carries the hold credential.
func WithHold(ctx context.Context, token HoldToken) context.Context {
	return context.WithValue(ctx, holdCtxKey{}, token)
}

// HeldIn reports whether ctx carries a credential that is this process's valid
// hold of sessionID.
func HeldIn(ctx context.Context, sessionID string) bool {
	token, ok := ctx.Value(holdCtxKey{}).(HoldToken)
	return ok && token.sessionID == sessionID && token.valid()
}

// ownsHold reports whether this Runner took a hold of the session itself
// (HoldSessionLock) that is still valid. Transitional: the chat still holds the
// lock through its Runner instead of passing a ctx credential; it goes away
// when the host core passes the token in ctx everywhere.
func (r *Runner) ownsHold(sessionID string) bool {
	r.locksMu.Lock()
	token, ok := r.holdTokens[sessionID]
	r.locksMu.Unlock()
	return ok && token.valid()
}

// holdsSession is the check at the lock-taking sites: a ctx credential or this
// Runner's own hold means the process already holds the cross-process lock.
func (r *Runner) holdsSession(ctx context.Context, sessionID string) bool {
	return HeldIn(ctx, sessionID) || r.ownsHold(sessionID)
}

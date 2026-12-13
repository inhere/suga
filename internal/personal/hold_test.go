package personal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
)

// shortLockWait makes the bounded wait of Run, breakSegment and ClearContext
// short for the test, so "blocked by a hold" shows up as a quick error.
func shortLockWait(t *testing.T) {
	t.Helper()
	old := sessionLockWait
	sessionLockWait = 150 * time.Millisecond
	t.Cleanup(func() { sessionLockWait = old })
}

// holdFixture has a session that exists, a hold of it taken outside any Runner,
// and a second Runner that took no hold itself (it has no credential of its own), like
// the per-prompt runtime of an ACP session.
type holdFixture struct {
	repo    *store.Store
	lock    string
	id      string
	token   HoldToken
	release func() error
	other   *Runner
}

func newHoldFixture(t *testing.T) *holdFixture {
	t.Helper()
	ctx := context.Background()
	repo := openObserveRepo(t)
	lockRoot := t.TempDir()
	mk := func(prov ...mock.Step) *Runner {
		r, err := New(Config{Repository: repo, Provider: mock.NewProvider(prov...), Model: "m", ProviderName: "p", LockRoot: lockRoot})
		assert.Require(t, assert.NoErr(t, err))
		return r
	}
	first, err := mk(mock.Final("回答")).Run(ctx, RunRequest{Prompt: "记住这个计划"})
	assert.Require(t, assert.NoErr(t, err))
	token, release, err := AcquireHold(lockRoot, first.SessionID)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = release() })
	return &holdFixture{repo: repo, lock: lockRoot, id: first.SessionID, token: token, release: release,
		other: mk(mock.Final("摘要"), mock.Final("再答"), mock.Final("再答2"), mock.Final("再答3"))}
}

func TestHoldTable(t *testing.T) {
	root := t.TempDir()
	token, release, err := AcquireHold(root, "s")
	assert.Require(t, assert.NoErr(t, err))
	ctx := WithHold(context.Background(), token)
	assert.True(t, HeldIn(ctx, "s"))
	assert.False(t, HeldIn(ctx, "other-session"))
	assert.False(t, HeldIn(context.Background(), "s"))

	t.Run("duplicate hold in the process fails", func(t *testing.T) {
		_, _, err := AcquireHold(root, "s")
		assert.True(t, errors.Is(err, ErrSessionHeldInProcess))
		assert.True(t, errors.Is(err, process.ErrSessionLocked))
	})
	t.Run("same session under another root is independent", func(t *testing.T) {
		_, rel, err := AcquireHold(t.TempDir(), "s")
		assert.NoErr(t, err)
		assert.NoErr(t, rel())
	})
	assert.NoErr(t, release())
	assert.NoErr(t, release()) // idempotent
	t.Run("a released token no longer holds", func(t *testing.T) {
		assert.False(t, HeldIn(ctx, "s"))
		again, rel2, err := AcquireHold(root, "s")
		assert.Require(t, assert.NoErr(t, err))
		defer func() { _ = rel2() }()
		assert.False(t, HeldIn(ctx, "s")) // the old token is not the new hold
		assert.True(t, HeldIn(WithHold(context.Background(), again), "s"))
	})
}

func TestHoldedSessionBlocksCredentialless(t *testing.T) {
	shortLockWait(t)
	f := newHoldFixture(t)
	ctx := context.Background()

	t.Run("Run", func(t *testing.T) {
		_, err := f.other.Run(ctx, RunRequest{SessionID: f.id, Prompt: "没有凭据"})
		assert.True(t, errors.Is(err, process.ErrSessionLocked))
	})
	t.Run("Compact", func(t *testing.T) {
		_, err := f.other.Compact(ctx, f.id)
		assert.True(t, errors.Is(err, process.ErrSessionLocked))
	})
	t.Run("ClearContext", func(t *testing.T) {
		_, err := f.other.ClearContext(ctx, f.id)
		assert.True(t, errors.Is(err, process.ErrSessionLocked))
	})
	t.Run("undo", func(t *testing.T) {
		core := f.other.UndoCore(NewSessionSnapshots(t.TempDir()), t.TempDir())
		err := core.withSession(ctx, f.id, func() error { return nil })
		assert.True(t, errors.Is(err, ErrSessionBusy))
	})
}

// A Runner that took no hold itself works under a hold taken elsewhere in the
// process, purely on the credential in ctx.
func TestHoldCredentialInCtxSkipsLock(t *testing.T) {
	shortLockWait(t)
	f := newHoldFixture(t)
	ctx := WithHold(context.Background(), f.token)

	t.Run("breakSegment via Compact", func(t *testing.T) {
		_, err := f.other.Compact(ctx, f.id)
		assert.NoErr(t, err)
	})
	t.Run("ClearContext", func(t *testing.T) {
		_, err := f.other.ClearContext(ctx, f.id)
		assert.NoErr(t, err)
	})
	t.Run("Run", func(t *testing.T) {
		_, err := f.other.Run(ctx, RunRequest{SessionID: f.id, Prompt: "有凭据"})
		assert.NoErr(t, err)
	})
	t.Run("undo", func(t *testing.T) {
		core := f.other.UndoCore(NewSessionSnapshots(t.TempDir()), t.TempDir())
		called := false
		assert.NoErr(t, core.withSession(ctx, f.id, func() error { called = true; return nil }))
		assert.True(t, called)
	})
	t.Run("a credential for another session does not help", func(t *testing.T) {
		_, err := f.other.Compact(WithHold(context.Background(), HoldToken{root: f.lock, sessionID: "nope"}), f.id)
		assert.True(t, errors.Is(err, process.ErrSessionLocked))
	})
	t.Run("after release the credential is void", func(t *testing.T) {
		assert.NoErr(t, f.release())
		assert.False(t, HeldIn(ctx, f.id))
	})
}

func TestAcquireSessionHoldUsesTable(t *testing.T) {
	repo := openObserveRepo(t)
	lockRoot := t.TempDir()
	mk := func(root string) *Runner {
		r, err := New(Config{Repository: repo, Provider: mock.NewProvider(mock.Final("a")), Model: "m", ProviderName: "p", LockRoot: root})
		assert.Require(t, assert.NoErr(t, err))
		return r
	}
	a, b := mk(lockRoot), mk(lockRoot)
	token, release, err := a.AcquireSessionHold("s")
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, HeldIn(WithHold(context.Background(), token), "s"))
	// A hold is per process and session, whichever Runner asks for it.
	_, _, err = b.AcquireSessionHold("s")
	assert.True(t, errors.Is(err, ErrSessionHeldInProcess))
	assert.NoErr(t, release())
	assert.False(t, HeldIn(WithHold(context.Background(), token), "s"))
	_, rel2, err := b.AcquireSessionHold("s")
	assert.NoErr(t, err)
	assert.NoErr(t, rel2())
	// Without a LockRoot there is nothing to hold.
	zero, rel3, err := mk("").AcquireSessionHold("s")
	assert.NoErr(t, err)
	assert.NoErr(t, rel3())
	assert.False(t, HeldIn(WithHold(context.Background(), zero), "s"))
}

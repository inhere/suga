package personal

import (
	"context"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/mock"
)

// holdCharLimit is how long a held-lock call may take before the test calls it a
// self-lock. ClearContext waits up to 30s for the cross-process lock of a session
// its Runner does not hold, so a call that returns well inside this limit did not
// wait for that lock at all.
const holdCharLimit = 10 * time.Second

// TestHoldCharClearContextWhileHolding is the characterization of the host-core
// plan (T11 item 8): a Runner that holds the session lock for its whole lifetime
// (AcquireSessionHold, what an interactive chat does) calls ClearContext without
// locking itself out. The session lock is a file lock, so a second acquisition
// from the same process would block until its 30s bound; the hold credential in
// ctx is what lets the call skip it.
func TestHoldCharClearContextWhileHolding(t *testing.T) {
	ctx := context.Background()
	repo := openObserveRepo(t)
	runner, err := New(Config{Repository: repo, Provider: mock.NewProvider(mock.Final("回答"), mock.Final("摘要"), mock.Final("再答")),
		Model: "m", ProviderName: "p", LockRoot: t.TempDir()})
	assert.Require(t, assert.NoErr(t, err))
	first, err := runner.Run(ctx, RunRequest{Prompt: "记住这个计划"})
	assert.Require(t, assert.NoErr(t, err))

	token, release, err := runner.AcquireSessionHold(first.SessionID)
	assert.Require(t, assert.NoErr(t, err))
	defer func() { _ = release() }()
	ctx = WithHold(ctx, token)

	t.Run("Compact does not wait for its own lock", func(t *testing.T) {
		done := make(chan error, 1)
		go func() {
			_, err := runner.Compact(ctx, first.SessionID)
			done <- err
		}()
		select {
		case err := <-done:
			assert.NoErr(t, err)
		case <-time.After(holdCharLimit):
			t.Fatalf("Compact still waiting after %s under the held session lock", holdCharLimit)
		}
	})

	t.Run("ClearContext does not wait for its own lock", func(t *testing.T) {
		type outcome struct {
			cleared ClearedContext
			err     error
			took    time.Duration
		}
		done := make(chan outcome, 1)
		go func() {
			start := time.Now()
			cleared, err := runner.ClearContext(ctx, first.SessionID)
			done <- outcome{cleared, err, time.Since(start)}
		}()
		select {
		case got := <-done:
			assert.NoErr(t, got.err)
			assert.Eq(t, true, got.cleared.Segment > 0)
			assert.Eq(t, true, got.took < holdCharLimit)
		case <-time.After(holdCharLimit):
			t.Fatalf("ClearContext still waiting after %s: it locked itself out of a session its Runner holds", holdCharLimit)
		}
		view, err := runner.SegmentHistory(ctx, first.SessionID)
		assert.NoErr(t, err)
		assert.Eq(t, 0, len(view.Items))
	})

	t.Run("a turn after the clear still runs under the same hold", func(t *testing.T) {
		done := make(chan error, 1)
		go func() {
			_, err := runner.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "清理之后再来一轮"})
			done <- err
		}()
		select {
		case err := <-done:
			assert.NoErr(t, err)
		case <-time.After(holdCharLimit):
			t.Fatalf("Run still waiting after %s under the held session lock", holdCharLimit)
		}
	})
}

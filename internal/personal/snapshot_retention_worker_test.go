package personal

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
)

// runningCheckFromMeta is the report a host installs for the meta heartbeat of a
// worker of another process: the store row says worker_state=running and its
// worker_seen_at is younger than the seen timeout.
func runningCheckFromMeta(repo *store.Store, now time.Time) func(string) bool {
	return func(sessionID string) bool {
		sess, err := repo.GetSession(context.Background(), sessionID)
		if err != nil {
			return false
		}
		return MetaWorkerRunning(sess, now)
	}
}

func TestRetentionSkipsRunning(t *testing.T) {
	t.Run("turn eviction keeps the checkpoints of a running session", func(t *testing.T) {
		store := NewSessionSnapshotsWithLimits(t.TempDir(), SnapshotLimits{})
		createCompletedSnapshot(t, store, "worker", "turn_1", "one")
		setSnapshotCreatedAt(t, store, "worker", "turn_1", time.Now().Add(-3*time.Hour))
		createCompletedSnapshot(t, store, "worker", "turn_2", "two")
		setSnapshotCreatedAt(t, store, "worker", "turn_2", time.Now().Add(-2*time.Hour))
		// The limit is set after both turns exist: opening a turn already applies
		// the retention of the turns before it.
		store.limits.KeepTurns = 1
		store.SetRunningCheck(func(sessionID string) bool { return sessionID == "worker" })
		report, err := store.CleanupSession("worker")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, report.RemovedTurns)
		metas, err := store.LoadTurn("worker", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, metas, 1))

		// Once the session is no longer running, the same pass evicts the old turn.
		store.SetRunningCheck(nil)
		report, err = store.CleanupSession("worker")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, report.RemovedTurns)
		metas, err = store.LoadTurn("worker", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Empty(t, metas)
	})

	t.Run("global quota eviction keeps the checkpoints of a running session", func(t *testing.T) {
		store := NewSessionSnapshotsWithLimits(t.TempDir(), SnapshotLimits{MaxFileBytes: 10, MaxSessionBytes: 100, MaxGlobalBytes: 100, KeepDays: 365})
		createCompletedSnapshot(t, store, "worker", "turn_1", "abc")
		createCompletedSnapshot(t, store, "other", "turn_1", "def")
		store.limits.MaxGlobalBytes = 3
		store.SetRunningCheck(func(sessionID string) bool { return sessionID == "worker" })
		_, err := store.CleanupAll()
		assert.Require(t, assert.NoErr(t, err))
		kept, err := store.LoadTurn("worker", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, kept, 1))
		gone, err := store.LoadTurn("other", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Empty(t, gone)
	})

	t.Run("a heartbeat alone keeps a session out of both evictions", func(t *testing.T) {
		ctx := context.Background()
		repo := openObserveRepo(t)
		now := time.Now()
		assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "live", Meta: map[string]any{
			metaWorkerState: workerStateRun, metaWorkerSeenAt: now.UTC().Format(time.RFC3339Nano),
		}}))
		assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "dead", Meta: map[string]any{
			metaWorkerState: workerStateRun, metaWorkerSeenAt: now.Add(-time.Hour).UTC().Format(time.RFC3339Nano),
		}}))
		store := NewSessionSnapshotsWithLimits(t.TempDir(), SnapshotLimits{})
		createCompletedSnapshot(t, store, "live", "turn_1", "one")
		setSnapshotCreatedAt(t, store, "live", "turn_1", now.Add(-3*time.Hour))
		createCompletedSnapshot(t, store, "live", "turn_2", "two")
		setSnapshotCreatedAt(t, store, "live", "turn_2", now.Add(-2*time.Hour))
		createCompletedSnapshot(t, store, "dead", "turn_1", "one")
		setSnapshotCreatedAt(t, store, "dead", "turn_1", now.Add(-3*time.Hour))
		createCompletedSnapshot(t, store, "dead", "turn_2", "two")
		setSnapshotCreatedAt(t, store, "dead", "turn_2", now.Add(-2*time.Hour))
		store.limits.KeepTurns = 1
		// None of the two sessions is in this process's registry: only the
		// heartbeat of "live" is fresh.
		store.SetRunningCheck(runningCheckFromMeta(repo, now))
		_, err := store.CleanupSession("live")
		assert.Require(t, assert.NoErr(t, err))
		kept, err := store.LoadTurn("live", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, kept, 1))
		_, err = store.CleanupSession("dead")
		assert.Require(t, assert.NoErr(t, err))
		gone, err := store.LoadTurn("dead", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Empty(t, gone)
	})

	t.Run("a new turn still repairs its own half-written records", func(t *testing.T) {
		store := NewSessionSnapshotsWithLimits(t.TempDir(), SnapshotLimits{})
		createCompletedSnapshot(t, store, "worker", "turn_1", "one")
		setSnapshotCreatedAt(t, store, "worker", "turn_1", time.Now().Add(-3*time.Hour))
		createCompletedSnapshot(t, store, "worker", "turn_2", "two")
		store.limits.KeepTurns = 20
		store.SetRunningCheck(func(sessionID string) bool { return sessionID == "worker" })
		// A writer of this session died: its half-written record is old enough to be
		// repaired, and a running session does not stop that repair (only a pass
		// without a turn of its own is skipped by the running check).
		turnDir := filepath.Join(store.dir, "worker", "snapshots", "turn_1")
		assert.NoErr(t, writeStalePartialDir(turnDir, "001-dead"))
		report, err := store.cleanupSessionLocked("worker", "turn_2", 0)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, report.RepairedPartials)
		assert.Eq(t, 0, report.RemovedTurns)
		kept, err := store.LoadTurn("worker", "turn_1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, kept, 1))
	})
}

// writeStalePartialDir creates a hidden in-progress call record of a writer that
// died: old enough for prunePartialDirs to remove it.
func writeStalePartialDir(turnDir, name string) error {
	dir := filepath.Join(turnDir, snapshotPartialPrefix+name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	old := time.Now().Add(-2 * time.Hour)
	return os.Chtimes(dir, old, old)
}

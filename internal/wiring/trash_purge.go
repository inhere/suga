package wiring

import (
	"log/slog"
	"sync"
	"time"

	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// trashPurgeOnce makes the start-up purge run once per process: ACP opens a
// runtime per session, chat and run one each.
var trashPurgeOnce sync.Once

// StartTrashPurge deletes the trash entries older than native.TrashRetention
// in the background, once per process, for chat, run and ACP start-up (before
// that only the next file_remove purged, so a trash nobody removed into stayed
// for ever). It is best-effort: it never blocks the caller, errors are only
// logged, and when another process holds <trash>/.purge.lock it skips. The
// returned channel is closed when the purge has finished (or was not needed),
// for tests and callers that want to wait; production callers ignore it.
func StartTrashPurge() <-chan struct{} {
	done := make(chan struct{})
	started := false
	trashPurgeOnce.Do(func() {
		started = true
		go func() {
			defer close(done)
			purgeTrashAtStart(trashDir(), time.Now)
		}()
	})
	if !started {
		close(done)
	}
	return done
}

// purgeTrashAtStart is the body of the start-up purge, synchronous, so a test
// can run it against a trash directory of its own with a fake clock.
func purgeTrashAtStart(dir string, now func() time.Time) {
	if dir == "" {
		return
	}
	removed, ran := native.PurgeExpiredTrash(dir, now())
	switch {
	case !ran:
		slog.Debug("trash purge skipped: another process holds the lock", "dir", dir)
	case removed > 0:
		slog.Debug("trash purged at start-up", "dir", dir, "removed", removed)
	}
}

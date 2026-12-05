package wiring

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

func TestTrashPurgeAtStart(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	mk := func(t *testing.T, dir string, at time.Time) string {
		p := filepath.Join(dir, at.Format("20060102-150405")+"-a1b2c3")
		assert.NoErr(t, os.MkdirAll(p, 0o700))
		assert.NoErr(t, os.WriteFile(filepath.Join(p, "x"), []byte("x"), 0o600))
		return p
	}
	t.Run("expired entries are removed, fresh ones stay", func(t *testing.T) {
		dir := t.TempDir()
		old := mk(t, dir, now.Add(-native.TrashRetention-time.Minute))
		fresh := mk(t, dir, now.Add(-time.Hour))
		purgeTrashAtStart(dir, func() time.Time { return now })
		assert.False(t, exists(old))
		assert.True(t, exists(fresh))
	})
	t.Run("a held lock skips it", func(t *testing.T) {
		dir := t.TempDir()
		old := mk(t, dir, now.Add(-native.TrashRetention-time.Minute))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, ".purge.lock"), []byte("1"), 0o600))
		purgeTrashAtStart(dir, func() time.Time { return now })
		assert.True(t, exists(old))
	})
	t.Run("no trash directory and an empty path do nothing", func(t *testing.T) {
		purgeTrashAtStart(filepath.Join(t.TempDir(), "none"), time.Now)
		purgeTrashAtStart("", time.Now)
	})
	t.Run("StartTrashPurge runs in the background once and can be waited for", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("SUGA_HOME", home)
		trash := filepath.Join(home, "trash")
		assert.NoErr(t, os.MkdirAll(trash, 0o700))
		// Entry names are UTC stamps (remove.go), so the test must stamp UTC too:
		// a local stamp east of UTC looks newer than it is.
		old := mk(t, trash, time.Now().UTC().Add(-native.TrashRetention-time.Hour))
		trashPurgeOnce = sync.Once{} // this test is the first start of its "process"
		select {
		case <-StartTrashPurge():
		case <-time.After(10 * time.Second):
			t.Fatal("start-up purge did not finish")
		}
		assert.False(t, exists(old))
		// A second start is a no-op whose channel is already closed.
		select {
		case <-StartTrashPurge():
		default:
			t.Fatal("second start should return a closed channel")
		}
	})
}

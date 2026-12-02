package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// TestExecWriteRetriesBusy (suga-1phh): an autocommit write that finds the
// write lock held past busy_timeout is retried instead of failing with
// SQLITE_BUSY. The handle under test waits only 50ms per attempt, so the plain
// statement fails while the lock is held, and execWrite succeeds once it is
// released.
func TestExecWriteRetriesBusy(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sessions.db")
	base, err := Open(path)
	assert.Require(t, assert.NoErr(t, err))
	defer base.Close()
	assert.Require(t, assert.NoErr(t, base.CreateSession(ctx, Session{ID: "s1", Cwd: "/w"})))

	short, err := sql.Open("sqlite", fileURI(path)+"?_pragma=busy_timeout(50)")
	assert.Require(t, assert.NoErr(t, err))
	defer short.Close()
	s := newStore(short, path)

	holder, err := sql.Open("sqlite", fileURI(path)+"?_pragma=busy_timeout(5000)&_txlock=immediate")
	assert.Require(t, assert.NoErr(t, err))
	defer holder.Close()
	hold := func() (release func()) {
		tx, err := holder.BeginTx(ctx, nil) // BEGIN IMMEDIATE: takes the write lock
		assert.Require(t, assert.NoErr(t, err))
		return func() { assert.NoErr(t, tx.Commit()) }
	}

	t.Run("a plain statement fails while the lock is held", func(t *testing.T) {
		release := hold()
		_, err := short.ExecContext(ctx, `UPDATE sessions SET title='x' WHERE id='s1'`)
		release()
		assert.True(t, isBusy(err))
	})
	t.Run("execWrite waits the lock out", func(t *testing.T) {
		release := hold()
		go func() { time.Sleep(300 * time.Millisecond); release() }()
		_, err := s.AppendEvent(ctx, Event{SessionID: "s1", Kind: "tool", Name: "x"})
		assert.NoErr(t, err)
	})
}

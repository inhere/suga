package personal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/adddir"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// workerUndoFixture is one parent session with one :rw additional directory and
// one worker child whose cwd is a directory inside it.
type workerUndoFixture struct {
	ctx       context.Context
	repo      *store.Store
	snapshots *SessionSnapshots
	core      *UndoCore
	parent    string
	child     string
	added     string
	work      string
	path      string
}

func newWorkerUndoFixture(t *testing.T, initial string) workerUndoFixture {
	t.Helper()
	ctx := context.Background()
	repo := openObserveRepo(t)
	parentCwd := t.TempDir()
	added := t.TempDir()
	work := filepath.Join(added, "work")
	assert.Require(t, assert.NoErr(t, os.MkdirAll(work, 0o755)))
	parent, child := "worker-parent", "worker-child"
	assert.Require(t, assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: parent, Cwd: parentCwd, Meta: map[string]any{
		adddir.MetaKey: adddir.ToMeta([]adddir.Dir{{Path: added, Writable: true}}),
	}})))
	assert.Require(t, assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: child, Cwd: work, Meta: map[string]any{
		store.MetaParentSession: parent, metaWriteRoots: []any{added},
		metaWorkerLabel: "w1", metaWorkerState: workerStateEnded,
	}})))
	path := filepath.Join(work, "a.txt")
	assert.Require(t, assert.NoErr(t, os.WriteFile(path, []byte(initial), 0o640)))
	assert.Require(t, assert.NoErr(t, repo.CreateTurn(ctx, store.Turn{ID: "worker-turn-1", SessionID: child,
		Status: store.TurnCompleted, StartedAt: time.Now().UTC()})))
	snapshots := NewSessionSnapshots(t.TempDir())
	return workerUndoFixture{ctx: ctx, repo: repo, snapshots: snapshots,
		core: NewUndoCore(repo, snapshots, t.TempDir(), ""), parent: parent, child: child,
		added: added, work: work, path: path}
}

// recordWrite takes a before-image of the worker file, writes content and
// completes the snapshot, as the file tools of a worker turn do.
func (f workerUndoFixture) recordWrite(t *testing.T, callID, content string) {
	t.Helper()
	before, err := os.ReadFile(f.path)
	assert.Require(t, assert.NoErr(t, err))
	scope := withObserveScope(f.ctx, f.child, "worker-turn-1")
	_, err = f.snapshots.BeforeCall(scope, native.SnapshotRequest{
		CallID: callID, Tool: "file_write", Root: f.work, Rel: "a.txt", RealRel: "a.txt",
		Kind: native.SnapshotKindFile, Before: before,
	})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.WriteFile(f.path, []byte(content), 0o640)))
	assert.NoErr(t, f.snapshots.AfterCall(scope, native.SnapshotResult{
		CallID: callID, Tool: "file_write", Root: f.work, Rel: "a.txt", RealRel: "a.txt",
		Kind: native.SnapshotKindFile, Status: native.SnapshotStatusComplete,
		Size: int64(len(before)), AfterSHA256: nativeSHA256([]byte(content)),
	}))
}

func TestWorkerCheckpoints(t *testing.T) {
	t.Run("lists the checkpoint turns of a worker child by label", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		rows, err := f.core.WorkerCheckpoints(f.ctx, f.parent)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, rows, 1))
		assert.Eq(t, "w1", rows[0].Label)
		assert.Eq(t, f.child, rows[0].ChildID)
		assert.Eq(t, "worker-turn-1", rows[0].TurnID)
		assert.False(t, rows[0].Running)
		assert.Eq(t, 1, rows[0].Files)

		// A main session has no worker children, and an unknown parent fails.
		rows, err = f.core.WorkerCheckpoints(f.ctx, f.child)
		assert.Require(t, assert.NoErr(t, err))
		assert.Empty(t, rows)
		_, err = f.core.WorkerCheckpoints(f.ctx, "no-such-session")
		assert.True(t, errors.Is(err, store.ErrSessionNotFound))
	})

	t.Run("numbers the turns of a worker with more than one checkpoint", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		assert.Require(t, assert.NoErr(t, f.repo.CreateTurn(f.ctx, store.Turn{ID: "worker-turn-2", SessionID: f.child,
			Status: store.TurnCompleted, StartedAt: time.Now().UTC().Add(time.Minute)})))
		scope := withObserveScope(f.ctx, f.child, "worker-turn-2")
		_, err := f.snapshots.BeforeCall(scope, native.SnapshotRequest{CallID: "call-2", Tool: "file_write",
			Root: f.work, Rel: "a.txt", RealRel: "a.txt", Kind: native.SnapshotKindFile, Before: []byte("one")})
		assert.Require(t, assert.NoErr(t, err))
		assert.NoErr(t, f.snapshots.AfterCall(scope, native.SnapshotResult{CallID: "call-2",
			Status: native.SnapshotStatusComplete, AfterSHA256: nativeSHA256([]byte("two"))}))

		rows, err := f.core.WorkerCheckpoints(f.ctx, f.parent)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, rows, 2))
		// Newest first, numbered by age so the number of a turn never moves.
		assert.Eq(t, "w1.2", rows[0].Label)
		assert.Eq(t, "worker-turn-2", rows[0].TurnID)
		assert.Eq(t, "w1.1", rows[1].Label)
		assert.Eq(t, "worker-turn-1", rows[1].TurnID)
	})

	t.Run("marks a worker that still runs in this process", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		unregister := registerWorker(f.child, f.parent)
		defer unregister()
		rows, err := f.core.WorkerCheckpoints(f.ctx, f.parent)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, rows, 1))
		assert.True(t, rows[0].Running)
	})

	t.Run("ignores a child that is not a worker", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		assert.NoErr(t, f.repo.CreateSession(f.ctx, store.Session{ID: "child-explore", Cwd: f.work, Meta: map[string]any{
			store.MetaParentSession: f.parent, metaAgentType: "explore",
		}}))
		f.recordWrite(t, "call-1", "one")
		rows, err := f.core.WorkerCheckpoints(f.ctx, f.parent)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, rows, 1))
		assert.Eq(t, f.child, rows[0].ChildID)
	})
}

func TestUndoWorker(t *testing.T) {
	t.Run("restores a write in a writable additional directory", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		result, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, result.Restored)
		assert.Eq(t, 0, result.Skipped)
		// The notice is queued on the parent: the worker's own session will not run
		// another turn that could read it.
		assert.Eq(t, f.parent, result.SessionID)
		assert.Eq(t, []string{f.path}, result.Files)
		content, err := os.ReadFile(f.path)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "zero", string(content))
		state, err := f.snapshots.LoadCheckpointState(f.child, "worker-turn-1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, SnapshotStateUndone, state.State)
	})

	t.Run("refuses a worker that still runs", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		unregister := registerWorker(f.child, f.parent)
		_, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		unregister()
		assert.Require(t, assert.Err(t, err))
		assert.True(t, errors.Is(err, ErrWorkerRunning))
		content, err := os.ReadFile(f.path)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "one", string(content))
	})

	t.Run("a fresh heartbeat of another process does not refuse the undo", func(t *testing.T) {
		// G4: the undo consults this process's registry only, because a worker lives
		// in the process that started it; the heartbeat rule belongs to the
		// eviction, which keeps the checkpoints (TestRetentionSkipsRunning).
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		assert.NoErr(t, f.repo.PatchSessionMeta(f.ctx, f.child, map[string]any{
			metaWorkerState: workerStateRun, metaWorkerSeenAt: time.Now().UTC().Format(time.RFC3339Nano),
		}))
		result, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, result.Restored)
	})

	t.Run("refuses a root of an additional directory the parent removed", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		result, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, result.Restored)

		// The same write again, now that the parent no longer has the directory:
		// every root of the worker, its cwd inside it included, is untrusted.
		f2 := newWorkerUndoFixture(t, "zero")
		f2.recordWrite(t, "call-1", "one")
		assert.NoErr(t, f2.repo.PatchSessionMeta(f2.ctx, f2.parent, map[string]any{adddir.MetaKey: nil}))
		result, err = f2.core.UndoWorker(f2.ctx, f2.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, result.Restored)
		assert.Eq(t, 1, result.Skipped)
		content, err := os.ReadFile(f2.path)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "one", string(content))
		rows, err := f2.core.WorkerCheckpoints(f2.ctx, f2.parent)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, rows, 1))
		assert.Eq(t, SnapshotRootUntrusted, rows[0].Items[0].RootStatus)
	})

	t.Run("keeps the content conflict rule and honours force", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		assert.NoErr(t, os.WriteFile(f.path, []byte("manual"), 0o640))
		result, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, result.Restored)
		assert.Eq(t, 1, result.Skipped)
		result, err = f.core.UndoWorker(f.ctx, f.parent, "w1", true)
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, result.Forced)
		assert.Eq(t, 1, result.Restored)
		content, err := os.ReadFile(f.path)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "zero", string(content))
	})

	t.Run("undoes one numbered turn of a worker", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		assert.Require(t, assert.NoErr(t, f.repo.CreateTurn(f.ctx, store.Turn{ID: "worker-turn-2", SessionID: f.child,
			Status: store.TurnCompleted, StartedAt: time.Now().UTC().Add(time.Minute)})))
		scope := withObserveScope(f.ctx, f.child, "worker-turn-2")
		before, err := os.ReadFile(f.path)
		assert.Require(t, assert.NoErr(t, err))
		_, err = f.snapshots.BeforeCall(scope, native.SnapshotRequest{CallID: "call-2", Tool: "file_write",
			Root: f.work, Rel: "a.txt", RealRel: "a.txt", Kind: native.SnapshotKindFile, Before: before})
		assert.Require(t, assert.NoErr(t, err))
		assert.NoErr(t, os.WriteFile(f.path, []byte("two"), 0o640))
		assert.NoErr(t, f.snapshots.AfterCall(scope, native.SnapshotResult{CallID: "call-2",
			Status: native.SnapshotStatusComplete, AfterSHA256: nativeSHA256([]byte("two"))}))

		// The newest turn is numbered .2; undoing only it leaves the older turn
		// untouched (the older one is still listed and still undoable).
		result, err := f.core.UndoWorker(f.ctx, f.parent, "w1.2", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, result.Restored)
		content, err := os.ReadFile(f.path)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "one", string(content))
		state, err := f.snapshots.LoadCheckpointState(f.child, "worker-turn-1")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, SnapshotStateOpen, state.State)
		rows, err := f.core.WorkerCheckpoints(f.ctx, f.parent)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, rows, 2))
		assert.Eq(t, SnapshotStateUndone, rows[0].State)

		// A number no turn has is an error, and no label at all is one too.
		_, err = f.core.UndoWorker(f.ctx, f.parent, "w1.9", false)
		assert.Require(t, assert.Err(t, err))
		assert.ErrMsgContains(t, err, "has no checkpoint turn 9")
		_, err = f.core.UndoWorker(f.ctx, f.parent, "w9", false)
		assert.Require(t, assert.Err(t, err))
		assert.True(t, errors.Is(err, store.ErrSessionNotFound))
	})
}

func TestWorkerRootTrusted(t *testing.T) {
	parentCwd := t.TempDir()
	rw, ro := t.TempDir(), t.TempDir()
	work := filepath.Join(rw, "work")
	parent := store.Session{ID: "p", Cwd: parentCwd, Meta: map[string]any{
		adddir.MetaKey: adddir.ToMeta([]adddir.Dir{{Path: rw, Writable: true}, {Path: ro}}),
	}}
	child := store.Session{ID: "c", Cwd: work, Meta: map[string]any{
		store.MetaParentSession: "p", metaWriteRoots: []any{rw},
	}}
	parentWithoutAdded := store.Session{ID: "p", Cwd: parentCwd, Meta: map[string]any{adddir.MetaKey: nil}}
	cases := []struct {
		name   string
		parent store.Session
		child  store.Session
		root   string
		want   bool
	}{
		{"cwd inside a writable additional directory", parent, child, work, true},
		{"the writable additional directory itself", parent, child, rw, true},
		{"the parent workspace is trusted", parent, store.Session{ID: "c", Cwd: parentCwd,
			Meta: map[string]any{store.MetaParentSession: "p", metaWriteRoots: []any{parentCwd}}}, parentCwd, true},
		// The workspace root is trusted through the worker's own cwd when its
		// write_roots name only an additional directory.
		{"the workspace root of a worker cwd", parent, store.Session{ID: "c", Cwd: parentCwd,
			Meta: map[string]any{store.MetaParentSession: "p", metaWriteRoots: []any{rw}}}, parentCwd, true},
		{"a root the worker did not start with", parent, child, t.TempDir(), false},
		{"the workspace of the parent is not a worker root", parent, child, parentCwd, false},
		{"a read-only additional directory", parent, child, ro, false},
		{"the additional directory was removed", parentWithoutAdded, child, rw, false},
		{"the cwd inside the removed directory", parentWithoutAdded, child, work, false},
		{"an empty root", parent, child, "", false},
		{"a relative root", parent, child, "sub/dir", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Eq(t, tc.want, workerRootTrusted(tc.parent, tc.child, tc.root))
		})
	}

	t.Run("a worker meta list in its typed form is read too", func(t *testing.T) {
		typed := store.Session{ID: "c", Cwd: work, Meta: map[string]any{
			store.MetaParentSession: "p", metaWriteRoots: []string{rw},
		}}
		assert.True(t, workerRootTrusted(parent, typed, work))
	})
}

func TestRestoreObserver(t *testing.T) {
	type observed struct {
		sessionID string
		paths     []string
	}
	var mu sync.Mutex
	var seen []observed
	SetRestoreObserver(func(sessionID string, paths []string) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, observed{sessionID: sessionID, paths: append([]string(nil), paths...)})
	})
	defer SetRestoreObserver(nil)
	taken := func() []observed {
		mu.Lock()
		defer mu.Unlock()
		out := seen
		seen = nil
		return out
	}

	t.Run("a restored file is reported", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		f.recordWrite(t, "call-1", "one")
		_, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		got := taken()
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, f.child, got[0].sessionID)
		assert.Eq(t, []string{f.path}, got[0].paths)
	})

	t.Run("a deleted new file is reported", func(t *testing.T) {
		f := newWorkerUndoFixture(t, "zero")
		created := filepath.Join(f.work, "b.txt")
		scope := withObserveScope(f.ctx, f.child, "worker-turn-1")
		_, err := f.snapshots.BeforeCall(scope, native.SnapshotRequest{CallID: "call-new", Tool: "file_write",
			Root: f.work, Rel: "b.txt", RealRel: "b.txt", Kind: native.SnapshotKindAbsent})
		assert.Require(t, assert.NoErr(t, err))
		assert.NoErr(t, os.WriteFile(created, []byte("new"), 0o640))
		assert.NoErr(t, f.snapshots.AfterCall(scope, native.SnapshotResult{CallID: "call-new",
			Kind: native.SnapshotKindAbsent, Status: native.SnapshotStatusComplete,
			AfterSHA256: nativeSHA256([]byte("new"))}))
		result, err := f.core.UndoWorker(f.ctx, f.parent, "w1", false)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 1, result.Deleted)
		_, statErr := os.Stat(created)
		assert.True(t, os.IsNotExist(statErr))
		got := taken()
		assert.Require(t, assert.Len(t, got, 1))
		assert.Eq(t, f.child, got[0].sessionID)
		assert.Eq(t, []string{created}, got[0].paths)
	})
}

// A root below a directory spelled another way than its real path (a symlink
// here; a Windows short name such as RUNNER~1 on CI) is still trusted when the
// root itself no longer exists.
func TestWorkerRootTrustedAlias(t *testing.T) {
	real := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	parentCwd := t.TempDir()
	parent := store.Session{ID: "p", Cwd: parentCwd, Meta: map[string]any{
		adddir.MetaKey: adddir.ToMeta([]adddir.Dir{{Path: alias, Writable: true}}),
	}}
	work := filepath.Join(alias, "work") // never created
	child := store.Session{ID: "c", Cwd: work, Meta: map[string]any{
		store.MetaParentSession: "p", metaWriteRoots: []any{alias},
	}}
	assert.True(t, workerRootTrusted(parent, child, work))
	assert.Eq(t, filepath.Join(NormalizeDir(real), "work"), NormalizeDir(work))
}

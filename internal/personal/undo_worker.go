package personal

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/inhere/suga/internal/adddir"
	"github.com/inhere/suga/internal/personal/store"
)

// Worker checkpoints (design D6): a writable sub-agent writes into the snapshots
// of its own child session, so one child turn is one worker checkpoint. This file
// lists them and undoes one; the retention rules that keep the checkpoints of a
// running worker stay in snapshot_retention.go.

// ErrWorkerRunning refuses an undo of a worker that still runs in this process.
var ErrWorkerRunning = errors.New("worker is still running")

// WorkerCheckpoint is one checkpoint turn of a worker child session.
type WorkerCheckpoint struct {
	// Label is the worker's short name from its session meta (worker_label),
	// numbered "<label>.<turn>" when the worker has more than one checkpoint.
	Label   string `json:"label"`
	ChildID string `json:"child_id"`
	// Running is true while the worker runs: in this process (registry) or in
	// another one (a fresh meta heartbeat).
	Running bool `json:"running,omitempty"`
	Checkpoint
}

// WorkerCheckpoints lists the checkpoint turns of the worker children of parent,
// newest first. It only reads: no session lock is taken, so chat can list while
// the parent turn runs.
func (u *UndoCore) WorkerCheckpoints(ctx context.Context, parentID string) ([]WorkerCheckpoint, error) {
	if err := u.validate(); err != nil {
		return nil, err
	}
	parentID, err := ResolveSessionID(ctx, u.Repository, parentID)
	if err != nil {
		return nil, err
	}
	children, err := u.Repository.ListChildSessions(ctx, parentID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var out []WorkerCheckpoint
	for _, child := range children {
		if !isWorkerSession(child) {
			continue
		}
		rows, err := u.checkpointsLocked(ctx, child.ID, 0)
		if err != nil {
			return nil, err
		}
		label := workerLabel(child)
		running := workerStillRunning(child, now)
		// rows are newest first, so the oldest row is the worker's turn 1; the
		// number is assigned by age so it does not move when a new turn appears.
		for i, row := range rows {
			name := label
			if len(rows) > 1 {
				name = fmt.Sprintf("%s.%d", label, len(rows)-i)
			}
			out = append(out, WorkerCheckpoint{Label: name, ChildID: child.ID, Running: running, Checkpoint: row})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	return out, nil
}

// UndoWorker restores the checkpoints of one worker of parent. label is the name
// WorkerCheckpoints shows ("w1", "w2.1"); without a turn number every checkpoint
// of that worker is undone, newest first. The conflict checks and force of Undo
// apply unchanged, and a worker running in this process is refused.
func (u *UndoCore) UndoWorker(ctx context.Context, parentID, label string, force bool) (UndoResult, error) {
	var result UndoResult
	if err := u.validate(); err != nil {
		return result, err
	}
	parentID, err := ResolveSessionID(ctx, u.Repository, parentID)
	if err != nil {
		return result, err
	}
	workerID, seq, err := u.resolveWorkerLabel(ctx, parentID, label)
	if err != nil {
		return result, err
	}
	// The notice is queued on the parent: the worker's session has ended and will
	// not run a turn that could read it, and the parent is what must not redo the
	// undone writes.
	result.SessionID = parentID
	result.Forced = force
	err = u.withSession(ctx, workerID, func() error {
		session, err := u.Repository.GetSession(ctx, workerID)
		if err != nil {
			return err
		}
		// Checked again under the session lock: a worker that started between the
		// label lookup and the lock is refused instead of restored underneath. Only
		// this process's registry counts (G4): a worker lives in the process that
		// started it, and an undo of one is done in that process too.
		if WorkerRunning(workerID) {
			return fmt.Errorf("%w: %s", ErrWorkerRunning, label)
		}
		rows, err := u.checkpointsLocked(ctx, workerID, 0)
		if err != nil {
			return err
		}
		selected, err := selectWorkerRows(rows, seq)
		if err != nil {
			return fmt.Errorf("worker %s: %w", label, err)
		}
		for _, row := range selected {
			if !row.HasSnapshots() {
				continue
			}
			result.Turns++
			fullyUndone := true
			// Call records are in call order; undo visits them in reverse so two
			// writes to one path converge on the turn's initial content.
			for i := len(row.Items) - 1; i >= 0; i-- {
				outcome, restoreErr := u.restoreItem(ctx, session, workerID, row.TurnID, row.Items[i], force)
				if outcome.action == CheckpointActionRestore || outcome.action == CheckpointActionDelete {
					result.Files = append(result.Files, outcome.path)
				}
				switch outcome.action {
				case CheckpointActionRestore:
					result.Restored++
				case CheckpointActionDelete:
					result.Deleted++
				case CheckpointActionUnrecoverable:
					result.Unrecoverable++
				default:
					result.Skipped++
				}
				if restoreErr != nil {
					result.Failures = append(result.Failures, restoreErr.Error())
					fullyUndone = false
				}
				if outcome.unresolved {
					fullyUndone = false
				}
			}
			state := SnapshotStatePartial
			if fullyUndone {
				state = SnapshotStateUndone
			}
			if err := u.Snapshots.SetCheckpointState(workerID, row.TurnID, state); err != nil {
				return fmt.Errorf("set checkpoint %s state: %w", row.TurnID, err)
			}
		}
		if result.Turns > 0 {
			if err := u.enqueueUndoNotice(ctx, result); err != nil {
				return fmt.Errorf("queue undo notice: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	return result, nil
}

// resolveWorkerLabel finds the worker child of parent named label and returns its
// session id and the turn number the label asked for (0: every turn).
func (u *UndoCore) resolveWorkerLabel(ctx context.Context, parentID, label string) (string, int, error) {
	base, seq := splitWorkerLabel(label)
	if base == "" {
		return "", 0, errors.New("worker label is empty")
	}
	children, err := u.Repository.ListChildSessions(ctx, parentID)
	if err != nil {
		return "", 0, err
	}
	for _, child := range children {
		if !isWorkerSession(child) || workerLabel(child) != base {
			continue
		}
		return child.ID, seq, nil
	}
	return "", 0, fmt.Errorf("%w: worker %s", store.ErrSessionNotFound, base)
}

// splitWorkerLabel splits "w1.2" into "w1" and 2. A label without a trailing
// positive number is a whole worker (turn 0); a leading "w:" (the :checkpoints
// numbering) is accepted and dropped.
func splitWorkerLabel(label string) (string, int) {
	label = strings.TrimSpace(label)
	label = strings.TrimSpace(strings.TrimPrefix(label, "w:"))
	if i := strings.LastIndex(label, "."); i > 0 {
		if seq, err := strconv.Atoi(label[i+1:]); err == nil && seq > 0 {
			return label[:i], seq
		}
	}
	return label, 0
}

// selectWorkerRows picks the checkpoint rows an undo restores: one numbered turn,
// or every turn that still has an undoable snapshot.
func selectWorkerRows(rows []Checkpoint, seq int) ([]Checkpoint, error) {
	if seq > 0 {
		if seq > len(rows) {
			return nil, fmt.Errorf("has no checkpoint turn %d", seq)
		}
		return []Checkpoint{rows[len(rows)-seq]}, nil
	}
	selected := make([]Checkpoint, 0, len(rows))
	for _, row := range rows {
		if row.HasSnapshots() && row.State != SnapshotStateUndone {
			selected = append(selected, row)
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("has no checkpoint to undo")
	}
	return selected, nil
}

// workerLabel is the short name of a worker for display: the label T3 allocated
// (worker_label), or the session id of a worker whose allocation failed.
func workerLabel(sess store.Session) string {
	if label, _ := sess.Meta[metaWorkerLabel].(string); strings.TrimSpace(label) != "" {
		return strings.TrimSpace(label)
	}
	return sess.ID
}

// workerStillRunning reports whether a worker runs right now: in this process (the
// registry) or in another one (a meta heartbeat younger than the seen timeout).
func workerStillRunning(sess store.Session, now time.Time) bool {
	return WorkerRunning(sess.ID) || MetaWorkerRunning(sess, now)
}

// isWorkerSession reports whether sess is a worker sub-agent session: RunChild
// records the roots it may write under in meta (T3), and that record is also what
// makes the session a worker.
func isWorkerSession(sess store.Session) bool {
	if parent, _ := sess.Meta[store.MetaParentSession].(string); parent == "" {
		return false
	}
	return len(stringMetaList(sess.Meta[metaWriteRoots])) > 0
}

// stringMetaList reads a string list out of session meta: the typed form a caller
// sets and the []any form the JSON store hands back.
func stringMetaList(value any) []string {
	switch list := value.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, strings.TrimSpace(text))
			}
		}
		return out
	default:
		return nil
	}
}

// workerRootTrusted reports whether a snapshot root of worker child may still be
// undone (design D6): the root must be one the worker started with (its cwd or one
// of its write_roots) and it must still lie inside the parent's workspace or one
// of the parent's current writable additional directories. A :rw directory the
// parent has since removed therefore makes the root untrusted, including a worker
// cwd that was inside it.
func workerRootTrusted(parent, child store.Session, root string) bool {
	root = strings.TrimSpace(root)
	if root == "" || !filepath.IsAbs(root) {
		return false
	}
	if !withinAnyDir(root, append([]string{child.Cwd}, stringMetaList(child.Meta[metaWriteRoots])...)) {
		return false
	}
	if withinAnyDir(root, []string{parent.Cwd}) {
		return true
	}
	dirs, err := adddir.FromMeta(parent.Meta[adddir.MetaKey])
	if err != nil {
		return false
	}
	writable := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if dir.Writable {
			writable = append(writable, dir.Path)
		}
	}
	return withinAnyDir(root, writable)
}

// snapshotRootStatusFor applies the root rule of the session's kind: every root of
// a worker child (its Cwd included) is judged by workerRootTrusted only; a main
// session keeps the exact-root rule of snapshotRootStatus.
func (u *UndoCore) snapshotRootStatusFor(ctx context.Context, session store.Session, meta SnapshotMeta, events []store.Event) (SnapshotRootStatus, error) {
	if !isWorkerSession(session) {
		return snapshotRootStatus(session, meta, events), nil
	}
	parentID, _ := session.Meta[store.MetaParentSession].(string)
	parent, err := u.Repository.GetSession(ctx, parentID)
	if err != nil {
		return "", fmt.Errorf("load worker parent session %s: %w", parentID, err)
	}
	if workerRootTrusted(parent, session, meta.Root) {
		return SnapshotRootTrusted, nil
	}
	return SnapshotRootUntrusted, nil
}

// withinAnyDir reports whether root is one of dirs or lies under one of them.
func withinAnyDir(root string, dirs []string) bool {
	for _, dir := range dirs {
		if withinDir(root, dir) {
			return true
		}
	}
	return false
}

// withinDir reports whether root is dir or a path below it, comparing normalized
// paths (and, on Windows, ignoring case).
func withinDir(root, dir string) bool {
	root, dir = NormalizeDir(root), NormalizeDir(dir)
	if root == "" || dir == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		root, dir = strings.ToLower(root), strings.ToLower(dir)
	}
	if root == dir {
		return true
	}
	rel, err := filepath.Rel(dir, root)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// restoreObserver is the process-wide listener told about every file an undo
// restored or deleted (G12: the write ledger of the process marks those paths).
// It is a singleton because an ACP prompt has a runtime of its own per prompt,
// while the ledger and its observer live as long as the process.
var restoreObserver = struct {
	mu sync.Mutex
	fn func(sessionID string, paths []string)
}{}

// SetRestoreObserver registers fn to receive every path an undo restored or
// deleted; sessionID is the session whose checkpoints were undone (a worker's
// child session for a worker undo). A nil fn removes the observer.
func SetRestoreObserver(fn func(sessionID string, paths []string)) {
	restoreObserver.mu.Lock()
	restoreObserver.fn = fn
	restoreObserver.mu.Unlock()
}

// notifyRestored reports one path an undo changed. The callback is called without
// the observer lock, so an observer may register or replace itself.
func notifyRestored(sessionID, path string) {
	restoreObserver.mu.Lock()
	fn := restoreObserver.fn
	restoreObserver.mu.Unlock()
	if fn == nil || path == "" {
		return
	}
	fn(sessionID, []string{path})
}

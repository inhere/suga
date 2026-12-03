package personal

import (
	"sort"
	"sync"
	"time"

	"github.com/inhere/suga/internal/personal/store"
)

// Meta keys of a writable sub-agent (worker) session; they live in the child
// session's meta besides the keys of every sub-agent (see subagent.go).
const (
	metaWriteRoots    = "write_roots"
	metaWorkerState   = "worker_state"
	metaWorkerSeenAt  = "worker_seen_at"
	metaWorkerLabel   = store.MetaWorkerLabel
	workerStateRun    = "running"
	workerStateEnded  = "ended"
	workerSeenTimeout = 5 * time.Minute // a heartbeat older than this is a crash leftover
)

// workerRegistry is the process's table of running workers (session id -> who
// spawned it). A worker lives only in the process that spawned it, so revoking
// consults this table; meta heartbeat is the cross-process hint (MetaWorkerRunning).
var workerRegistry = struct {
	mu      sync.Mutex
	running map[string]string
}{running: map[string]string{}}

// registerWorker records a running worker and returns its unregistration.
func registerWorker(sessionID, parentID string) (unregister func()) {
	workerRegistry.mu.Lock()
	workerRegistry.running[sessionID] = parentID
	workerRegistry.mu.Unlock()
	return func() {
		workerRegistry.mu.Lock()
		delete(workerRegistry.running, sessionID)
		workerRegistry.mu.Unlock()
	}
}

// WorkerRunning reports whether the worker session runs in this process.
func WorkerRunning(sessionID string) bool {
	workerRegistry.mu.Lock()
	defer workerRegistry.mu.Unlock()
	_, ok := workerRegistry.running[sessionID]
	return ok
}

// RunningWorkers lists the ids of this process's running workers of the parent
// session, sorted; an empty parent lists them all.
func RunningWorkers(parentID string) []string {
	workerRegistry.mu.Lock()
	defer workerRegistry.mu.Unlock()
	var out []string
	for id, p := range workerRegistry.running {
		if parentID == "" || p == parentID {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// MetaWorkerRunning reports whether the session's meta says a worker is running
// right now: worker_state=running with a worker_seen_at heartbeat younger than
// five minutes. A crashed process leaves "running" behind; the stale heartbeat
// is what tells that leftover apart.
func MetaWorkerRunning(sess store.Session, now time.Time) bool {
	if state, _ := sess.Meta[metaWorkerState].(string); state != workerStateRun {
		return false
	}
	at, _ := sess.Meta[metaWorkerSeenAt].(string)
	seen, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return false
	}
	return now.Sub(seen) < workerSeenTimeout
}

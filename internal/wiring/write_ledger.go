package wiring

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Write ledger (design D7, ST2-1, G8): one record per absolute path of the last
// writer and of what every other session read. The main session and its workers
// share it, so a worker cannot silently overwrite a file another worker changed
// without having read that change. It only watches the file tools: a file
// written by shell or by another process is outside its reach (D7).
//
// The ledger is process-wide because an ACP prompt has a runtime of its own
// while its workers outlive it (G8); it is partitioned by main session, and a
// partition only records once that session started a worker (D7 activation).

const (
	// ledgerDeleted is the recorded state of a path whose last writer removed it.
	ledgerDeleted = "deleted"
	// ledgerUnknown is the recorded state when the content could not be read
	// back after the write; only the writer and the sequence still count.
	ledgerUnknown = "unknown"
	// ledgerUndoWriter is the recorded writer after an undo restored or deleted
	// the path: no session may write it before reading it again (D7).
	ledgerUndoWriter = "undo"
)

// ledgerKinds maps the watched tools to their kind: "read" records a read,
// "write" checks then records a write, "remove" is a write that deletes.
var ledgerKinds = map[string]string{
	"file_read":   "read",
	"file_write":  "write",
	"file_edit":   "write",
	"file_remove": "remove",
}

// ledgerRecord is the last write of one path inside one partition.
type ledgerRecord struct {
	// writer is the session id of the last writer, or ledgerUndoWriter.
	writer string
	// path is the absolute path as the writer gave it; the refusal names it.
	path string
	// state is the SHA256 of the content after the write, ledgerDeleted or
	// ledgerUnknown.
	state string
	// seq is the write sequence of this record inside its partition; a reader
	// that recorded a seq >= this one has seen this write.
	seq uint64
}

// ledgerPartition is the ledger of one main session and of its workers.
type ledgerPartition struct {
	// seq counts the writes of the partition; it only grows.
	seq uint64
	// paths maps a normalized absolute path to its last write.
	paths map[string]*ledgerRecord
	// reads maps a normalized absolute path to the sequence each session read
	// at last (a partial file_read counts as a read).
	reads map[string]map[string]uint64
}

// writeLedger is the process-wide write ledger.
type writeLedger struct {
	mu sync.Mutex
	// sessions maps a main session id to its partition; a partition stays for
	// the life of the process (V8).
	sessions map[string]*ledgerPartition
	// parentOf maps a worker child session id to the main session it belongs
	// to; the entry is made when the child first calls a file tool.
	parentOf map[string]string
}

// newWriteLedger returns an empty ledger; tests use it, the runtime uses the
// process singleton.
func newWriteLedger() *writeLedger {
	return &writeLedger{sessions: map[string]*ledgerPartition{}, parentOf: map[string]string{}}
}

var (
	processLedgerOnce sync.Once
	processLedgerInst *writeLedger
)

// processLedger returns the process-wide ledger and registers the undo observer
// once (G12): every path an undo restored or deleted is marked undone, so any
// session must read it before writing it again.
func processLedger() *writeLedger {
	processLedgerOnce.Do(func() {
		processLedgerInst = newWriteLedger()
		personal.SetRestoreObserver(processLedgerInst.MarkUndone)
	})
	return processLedgerInst
}

// Activate makes the partition of mainSession record from now on (D7: the
// ledger only takes effect for a session that started a worker). Calling it
// again keeps the records.
func (l *writeLedger) Activate(mainSession string) {
	if mainSession == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.partitionLocked(mainSession)
}

// partitionLocked returns the partition of session, creating it.
func (l *writeLedger) partitionLocked(session string) *ledgerPartition {
	p := l.sessions[session]
	if p == nil {
		p = &ledgerPartition{paths: map[string]*ledgerRecord{}, reads: map[string]map[string]uint64{}}
		l.sessions[session] = p
	}
	return p
}

// bindLocked resolves the partition of one call and binds a worker child to its
// main session on first use. A nil result means the partition never activated,
// so the call passes through the ledger untouched.
func (l *writeLedger) bindLocked(main, session string) *ledgerPartition {
	if main == "" {
		return l.sessions[session]
	}
	if session != main {
		l.parentOf[session] = main
	}
	return l.sessions[main]
}

// MarkUndone is the undo observer (G12): after an undo restored or deleted
// these paths, their writer is ledgerUndoWriter, so every session (the main one
// included) has to read a path before writing it again.
func (l *writeLedger) MarkUndone(sessionID string, paths []string) {
	if sessionID == "" || len(paths) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	main := sessionID
	if parent, ok := l.parentOf[sessionID]; ok {
		main = parent
	}
	part := l.sessions[main]
	if part == nil {
		return
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		abs := filepath.Clean(path)
		key := ledgerKey(abs)
		part.seq++
		part.paths[key] = &ledgerRecord{writer: ledgerUndoWriter, path: abs, state: ledgerState(sessionID, abs), seq: part.seq}
	}
}

// allowWriteLocked applies the D7 check: a write over the change of another
// writer is refused unless this session read the path after that change. A path
// that does not exist now is always writable, so a file removed by shell or by
// another process can be recreated.
func (l *writeLedger) allowWriteLocked(part *ledgerPartition, key, session, abs string) bool {
	rec := part.paths[key]
	if rec == nil || rec.writer == session {
		return true
	}
	if _, err := os.Stat(abs); err != nil {
		return true
	}
	return part.reads[key][session] >= rec.seq
}

// markReadLocked records that session read the path at the current write.
func (l *writeLedger) markReadLocked(part *ledgerPartition, key, session string) {
	rec := part.paths[key]
	if rec == nil {
		// Nothing recorded to see yet: the read needs no entry of its own.
		return
	}
	readers := part.reads[key]
	if readers == nil {
		readers = map[string]uint64{}
		part.reads[key] = readers
	}
	readers[session] = rec.seq
}

// recordWriteLocked records session as the last writer of the path.
func (l *writeLedger) recordWriteLocked(part *ledgerPartition, key, session, abs string, removed bool) {
	state := ledgerDeleted
	if !removed {
		state = ledgerState(session, abs)
	}
	part.seq++
	part.paths[key] = &ledgerRecord{writer: session, path: abs, state: state, seq: part.seq}
}

// ledgerState is the state recorded for a path: the SHA256 of its content, or
// ledgerDeleted when it is gone. A record whose content cannot be read back is
// still worth keeping for its writer and sequence, so the error is only logged
// (GR109).
func ledgerState(session, path string) string {
	data, err := os.ReadFile(path)
	if err == nil {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	if errors.Is(err, fs.ErrNotExist) {
		return ledgerDeleted
	}
	slog.Warn("write ledger: cannot read the file back for its digest", "session", session, "path", path, "err", err)
	return ledgerUnknown
}

// ledgerKey is the map key of one absolute path: cleaned, with the case folded
// on Windows, where two spellings name the same file.
func ledgerKey(abs string) string {
	if foldCase() {
		return strings.ToLower(abs)
	}
	return abs
}

// ledgerWriterName names the last writer in the refusal: the main session, a
// worker child session, or an undo.
func ledgerWriterName(rec *ledgerRecord, main string) string {
	switch {
	case rec.writer == ledgerUndoWriter:
		return "an undo"
	case rec.writer == main:
		return "the main session"
	default:
		return "worker " + rec.writer
	}
}

// ledgerConflict is the refusal of D7: model-facing, and an ordinary error
// result rather than a person's "no", so it does not count toward the worker's
// denial limit.
func ledgerConflict(call agentcore.ToolCall, rec *ledgerRecord, main string) *agentcore.ToolResult {
	msg := fmt.Sprintf("%s was changed by %s after you last read it; read it before you write it again",
		filepath.ToSlash(rec.path), ledgerWriterName(rec, main))
	return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, IsError: true, Content: msg}
}

// registryLookup is what the ledger layer wraps: the base registry of a runtime,
// so the ledger sits under the approval layer (D7).
type registryLookup interface {
	agentcore.ToolRegistry
	tools.Lookup
}

// ledgerRegistry is one ledger layer over a tool registry: the main session's
// and a worker's each get one (D7). It only touches the four file tools.
type ledgerRegistry struct {
	inner registryLookup
	l     *writeLedger
	// main is the partition this layer belongs to: "" for the main session
	// (the call's own session), else the fixed parent of a worker.
	main string
	// root resolves the call's workspace, so a relative "path" argument lands
	// on the same absolute key whichever session wrote it.
	root func(ctx context.Context) string
}

// wrap builds the ledger layer over inner. A worker layer activates its parent
// here, which is what turns the ledger on for that main session.
func (l *writeLedger) wrap(inner registryLookup, main string, root func(ctx context.Context) string) *ledgerRegistry {
	if main != "" {
		l.Activate(main)
	}
	return &ledgerRegistry{inner: inner, l: l, main: main, root: root}
}

func (r *ledgerRegistry) ListTools(ctx context.Context) ([]agentcore.ToolSchema, error) {
	return r.inner.ListTools(ctx)
}

func (r *ledgerRegistry) Get(name string) (agentcore.Tool, error) { return r.inner.Get(name) }

// ExecuteTool checks, runs and records a call under the ledger lock: the check
// and the write of one path cannot interleave with those of another session
// (D7 atomicity). A call of a partition that never activated, or one whose
// session or path is unknown, passes straight through.
func (r *ledgerRegistry) ExecuteTool(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	kind, watched := ledgerKinds[call.Name]
	session := api.SessionIDFrom(ctx)
	rel, _ := call.Arguments["path"].(string)
	if !watched || session == "" || rel == "" {
		return r.inner.ExecuteTool(ctx, call)
	}
	abs := r.absolutePath(ctx, rel)
	key := ledgerKey(abs)
	l := r.l
	l.mu.Lock()
	defer l.mu.Unlock()
	part := l.bindLocked(r.main, session)
	if kind == "read" {
		// The lock is held across the read too: a write that finished in
		// between would otherwise be recorded as seen without being seen.
		res, err := r.inner.ExecuteTool(ctx, call)
		if part != nil && err == nil && res != nil && !res.IsError {
			l.markReadLocked(part, key, session)
		}
		return res, err
	}
	if part == nil {
		return r.inner.ExecuteTool(ctx, call)
	}
	if !l.allowWriteLocked(part, key, session, abs) {
		return ledgerConflict(call, part.paths[key], r.main), nil
	}
	res, err := r.inner.ExecuteTool(ctx, call)
	if err == nil && res != nil && !res.IsError {
		l.recordWriteLocked(part, key, session, abs, kind == "remove")
	}
	return res, err
}

// absolutePath resolves the call's "path" argument against the layer's root.
func (r *ledgerRegistry) absolutePath(ctx context.Context, rel string) string {
	if filepath.IsAbs(rel) {
		return filepath.Clean(rel)
	}
	root := ""
	if r.root != nil {
		root = r.root(ctx)
	}
	return filepath.Clean(filepath.Join(root, rel))
}

package personal

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal/store"
)

// Continuing an existing session in another working directory is not silent:
// the directory recorded on the session (sessions.cwd) is what its recorded
// history and its file boundaries belong to, while the tools read the
// directory this process was started in. The front ends compare the two before
// anything runs: chat asks, run and chat without a terminal fail (both may
// still be told to continue here with --allow-cwd-change), and ACP's
// session/load refuses the other directory. When the person or the flag does
// continue here, AdoptSessionCwd moves the recorded directory with it, so the
// session listing and every later resume agree.
const (
	// sessionCwdChangedEvent is the name of the trace event (kind
	// store.EventSession) that records such a move: attrs "from" and "to".
	sessionCwdChangedEvent = "session_cwd_changed"
)

// NormalizeDir renders a working directory in the form two directories are
// compared in: absolute, cleaned, with symbolic links resolved. A path that
// cannot be resolved - the directory is gone, or a link does not lead anywhere
// - resolves its deepest existing ancestor and keeps the rest by name, so a
// session whose directory was deleted still compares by name instead of never
// matching, and spells its parent the way an existing sibling's is spelled
// (a symlink or a Windows short name such as RUNNER~1 resolved). "" stays "".
func NormalizeDir(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	var tail []string
	for dir := p; ; {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(append([]string{filepath.Clean(resolved)}, tail...)...)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return p
		}
		tail = append([]string{filepath.Base(dir)}, tail...)
		dir = parent
	}
}

// DirKey is the form a working directory is grouped and compared by: the
// NormalizeDir result, lower-cased on Windows (a case-insensitive file system).
// Two paths are the same directory exactly when their DirKeys are equal, so a
// caller that compares one path against many computes the key once per path
// instead of paying NormalizeDir (a chain of EvalSymlinks system calls) per
// comparison.
func DirKey(path string) string {
	_, key := NormalizeDirKey(path)
	return key
}

// NormalizeDirKey returns both the NormalizeDir form of path (what a listing
// shows) and its DirKey (what it is grouped by) from one normalization.
func NormalizeDirKey(path string) (norm, key string) {
	return normalizeDirKey(path, runtime.GOOS == "windows")
}

// normalizeDirKey is NormalizeDirKey with the case folding as a parameter, so
// the Windows rule is testable on every platform.
func normalizeDirKey(path string, fold bool) (norm, key string) {
	norm = NormalizeDir(path)
	if fold {
		return norm, strings.ToLower(norm)
	}
	return norm, norm
}

// SameDir reports whether two working directories are the same directory: both
// are normalized (NormalizeDir) and, on Windows (a case-insensitive file
// system), compared ignoring case.
func SameDir(a, b string) bool {
	return sameDir(a, b, runtime.GOOS == "windows")
}

// sameDir is SameDir with the case folding as a parameter, so the Windows rule
// is testable on every platform.
func sameDir(a, b string, fold bool) bool {
	_, x := normalizeDirKey(a, fold)
	_, y := normalizeDirKey(b, fold)
	return x == y
}

// EmptyScopeHint is the stderr/hint line of an empty default-scoped session
// list (design 2026-10-20 会话列表默认当前目录; the CLI prints it on stderr and
// ACP session/list carries it in _meta.suga/hint): the message names the
// current directory, how many sessions the other directories hold and both
// ways out. otherDirs == 0 means there is nothing anywhere yet.
func EmptyScopeHint(dir string, otherDirs int) string {
	return EmptyScopeHintWithTranslator(i18n.Fallback(), dir, otherDirs)
}

// EmptyScopeHintWithTranslator renders the default session scope hint for the
// host UI. Callers without startup wiring use the Chinese fallback for legacy
// compatibility; assembled hosts should pass their resolved translator.
func EmptyScopeHintWithTranslator(t i18n.Translator, dir string, otherDirs int) string {
	if t == nil {
		t = i18n.Fallback()
	}
	if otherDirs == 0 {
		return t.T("personal.scope.empty")
	}
	return t.T("personal.scope.other", map[string]any{"dir": dir, "count": otherDirs})
}

// SessionCwd returns the working directory recorded on a session ("" for a
// session created before cwd was recorded; the next turn fills it in then).
func (r *Runner) SessionCwd(ctx context.Context, sessionID string) (string, error) {
	model, err := r.LoadSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	return model.Cwd, nil
}

// AdoptSessionCwd records that sessionID is now worked on in dir: sessions.cwd
// is updated and the move is written to the trace as a session_cwd_changed
// event (attrs from/to), so `suga inspect trace` shows where the session moved and
// `suga session list` follows it. It returns the directory the session had before.
//
// The callers only reach it after comparing the directories themselves
// (SameDir), so a session already on dir is left untouched, as is an empty dir.
func (r *Runner) AdoptSessionCwd(ctx context.Context, sessionID, dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", nil
	}
	model, err := r.LoadSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	from := model.Cwd
	if from == dir {
		return from, nil
	}
	model.Cwd = dir
	if err := r.cfg.Repository.UpdateSessionFields(ctx, model); err != nil {
		return from, fmt.Errorf("update session cwd: %w", err)
	}
	r.RecordEvent(ctx, sessionID, HostEvent{
		Kind: store.EventSession, Name: sessionCwdChangedEvent, Status: eventOK,
		Attrs: map[string]any{"from": from, "to": dir},
	})
	return from, nil
}

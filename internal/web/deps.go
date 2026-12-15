// Package web is the HTTP front end of suga web: token/Host/Origin checks,
// the JSON API, streams and web chat sessions. It depends on internal/host
// and the personal packages only; the runtime and environment come in through
// Deps so this package never imports the wiring or terminal packages.
package web

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"time"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal/store"
)

// ErrNoStore is returned by Deps.OpenStore when the session database does not
// exist yet (a fresh install); callers show an empty state instead of failing.
var ErrNoStore = errors.New("session store not created yet")

// ErrCwdMissing is returned by Deps.OpenSession when the session directory
// does not exist; web never creates directories.
var ErrCwdMissing = errors.New("session directory does not exist")

// Deps is everything the server needs from the process around it.
type Deps struct {
	// OpenStore reopens a read-only store on every call. It returns
	// ErrNoStore when the database file does not exist.
	OpenStore func() (*store.Store, error)
	// ProcessRoot is the process registry directory ($SUGA_HOME/run).
	ProcessRoot string
	// Info reports version, home, start directory, language, models and
	// approval modes.
	Info func(ctx context.Context) (Info, error)
	// Env loads the local environment view for a session directory.
	Env func(ctx context.Context, cwd string) (any, error)
	// OpenSession assembles a runtime for a web session.
	OpenSession func(ctx context.Context, req OpenRequest) (*Runtime, error)
	// UI is the front end build; nil means the embedded one.
	UI     fs.FS
	Logger *slog.Logger
	Now    func() time.Time
}

// OpenRequest asks OpenSession for a new or resumed session.
type OpenRequest struct {
	// Model and Approval empty mean the configured default (new session) or
	// the session's own (resume).
	Cwd, Model, Approval string
	// ResumeID is empty for a new session.
	ResumeID string
}

// Runtime is a ready-to-open session: the host options the factory filled in,
// plus the function that releases everything behind them.
type Runtime struct {
	// Options has Runner, Dir, Hooks and the other runtime fields filled by
	// the factory; web adds Kind, Mode, Origin, Register, HoldLock, Claim,
	// Takeover, Interactive, Frontend and CanAsk.
	Options host.OpenOptions
	Close   func() error
}

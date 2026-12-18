package wiring

import (
	"context"
	"errors"

	appconfig "github.com/inhere/suga/internal/config"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// SessionSpec is what a front end (chat, run) hands to OpenSession.
type SessionSpec struct {
	// Dir is the session directory: non-empty sets Options.Workspace and
	// Options.RuleCWD to it and runs the hook commands in it. Empty keeps the
	// process-level resolution (the configured workspace, the process directory).
	Dir string
	// Options is the runtime assembly options; Options.ChatMode tells chat from
	// run. AddDirs is the caller's; Tasks is filled by OpenSession.
	Options Options
}

// Session is an assembled front-end session: the runtime plus what chat needs
// around it. Close releases it.
type Session struct {
	// Dir is the session directory (the only source of it): spec.Dir as given,
	// empty when the process-level resolution applies.
	Dir     string
	Runtime *Runtime
	// Hooks is the hook client (ChatMode only; nil in run, which does not read
	// the hooks configuration).
	Hooks sugahooks.Client
	Tasks *tasks.Manager
	// TaskWake wakes an idle chat on a task end (ChatMode and tasks.wake_on_exit).
	TaskWake <-chan struct{}
	// TaskNotices carries each task notice as it arrives (ChatMode only), so chat
	// can show a background agent's completion line independent of wake_on_exit.
	TaskNotices <-chan tasks.Info
	// Idle and Models are read in ChatMode only.
	Idle   appconfig.IdleSettings
	Models []ModelOption
	// Setup publishes the session's additional directories once the session is
	// known and before the first turn.
	Setup func(ctx context.Context, sessionID string) error
}

// OpenSession assembles the background task manager, the runtime and, in chat,
// the hook client, idle settings and model list. On error everything already
// built is released.
func OpenSession(ctx context.Context, spec SessionSpec) (*Session, error) {
	// Background tasks (write modes): chat wakes on a task end while it waits for
	// input; the manager is closed (its tasks killed) before the runtime, so their
	// end events still reach the store.
	opts := spec.Options
	wake := make(chan struct{}, 1)
	var taskNotices chan tasks.Info
	if opts.ChatMode {
		taskNotices = make(chan tasks.Info, 16)
	}
	taskManager, taskSettings, err := NewTaskManager(func(info tasks.Info) {
		select {
		case wake <- struct{}{}:
		default:
		}
		if taskNotices != nil {
			select {
			case taskNotices <- info:
			default:
			}
		}
	})
	if err != nil {
		return nil, err
	}
	opts.Tasks = taskManager
	if spec.Dir != "" {
		opts.Workspace, opts.RuleCWD = spec.Dir, spec.Dir
	}
	runtime, err := OpenCLI(ctx, opts)
	if err != nil {
		taskManager.Close()
		return nil, err
	}
	s := &Session{Dir: spec.Dir, Runtime: runtime, Tasks: taskManager, TaskNotices: taskNotices}
	// Expired trash entries are purged in the background (chat and run).
	StartTrashPurge()
	// The session is opened after the runtime is assembled, so its own additional
	// directories (--add-dir) are published once it is known.
	s.Setup = runtime.ApplyAddDirs
	if !opts.ChatMode {
		return s, nil
	}
	// The hook command runs with the session's variables too (SUGA_SESSION_ID,
	// SUGA_SESSION_NAME and, inside a turn, SUGA_TURN_ID).
	hookOpts := []sugahooks.Option{sugahooks.WithExtraEnv(runtime.SessionEnv)}
	if spec.Dir != "" {
		hookOpts = append(hookOpts, sugahooks.WithDir(spec.Dir))
	}
	if s.Hooks, err = sugahooks.New(hookOpts...); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	if s.Idle, err = appconfig.ReadIdleSettings(); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.Models = runtime.ModelOptions()
	if taskSettings.WakeOnExit {
		s.TaskWake = wake
	}
	return s, nil
}

// Close kills the background tasks first, then releases the runtime (the order
// the end events of the tasks need).
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.Tasks.Close()
	return s.Runtime.Close()
}

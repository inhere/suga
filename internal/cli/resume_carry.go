package cli

import (
	"context"
	"errors"
	"io"

	"github.com/inhere/suga/internal/adddir"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/wiring"
)

// carryResumeModel makes a continued session follow the model it was started
// with unless one was chosen explicitly (--model) or the session is a --from
// fork. A session that does not exist (yet) is ignored; any other read error is
// returned. It runs before the working-directory guard and before the provider
// runtime is assembled.
func carryResumeModel(ctx context.Context, opts *personalOptions) error {
	if opts.Model != "" || opts.FromID != "" {
		return nil
	}
	resumeID := opts.ResumeID
	if resumeID == "" {
		resumeID = opts.SessionID
	}
	if resumeID == "" {
		return nil
	}
	ref, err := wiring.SessionModelReference(ctx, resumeID)
	if err == nil {
		opts.Model = ref
	} else if !errors.Is(err, personal.ErrSessionNotFound) {
		return err
	}
	return nil
}

// carryAgent applies the session's agent (or --agent) and then loads the
// definitions the agent tool may dispatch, both against workspace. The caller
// resolves workspace after any working-directory guard (the guard stays on the
// chat side). setDispatch must come after applyAgent, which replaces opts.agent
// as a whole.
func carryAgent(ctx context.Context, opts *personalOptions, workspace string, log io.Writer, dirs []adddir.Dir) error {
	if err := opts.applyAgent(ctx, log, dirs, workspace); err != nil {
		return err
	}
	// The definitions the agent tool may dispatch are loaded once per process
	// (the schema is then stable for the whole chat/run session) and after
	// applyAgent, which replaces opts.agent (design 方案 4).
	return opts.setDispatch(workspace)
}

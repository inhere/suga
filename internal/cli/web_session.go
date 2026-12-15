package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	appconfig "github.com/inhere/suga/internal/config"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/web"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// webOpenSession is the web.Deps.OpenSession factory: it assembles the runtime
// of one web session exactly the way `suga chat` does (ChatMode, the same
// approval policy) but for the session's own directory, and returns the
// host.OpenOptions it can fill. The web package adds Kind, Mode, Origin,
// Register, HoldLock, Claim, Takeover, Interactive, Frontend and CanAsk.
//
// ctx only has to outlive the session (web passes its session base ctx).
func webOpenSession(ctx context.Context, req web.OpenRequest) (*web.Runtime, error) {
	info, err := os.Stat(req.Cwd)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
		return nil, web.ErrCwdMissing
	}
	if err != nil {
		return nil, err
	}
	// The approval tier is validated like --approve (a typo must not silently
	// pick a tier).
	if _, err := wiring.ResolveApprovalMode(req.Approval, false); err != nil {
		return nil, err
	}
	opts := personalOptions{Model: req.Model, Approve: req.Approval}
	if req.ResumeID != "" {
		opts.ResumeID = req.ResumeID
		// A continued session follows the model it was started with unless one
		// was chosen explicitly.
		if err := carryResumeModel(ctx, &opts); err != nil {
			return nil, err
		}
	}
	// New and continued sessions both load the agent definitions of their own
	// directory (the agent tool's dispatch list); a continued one also takes the
	// agent it was started with. The workspace is the session directory, never the
	// process directory.
	if err := carryAgent(ctx, &opts, req.Cwd, slogLineWriter{}, nil); err != nil {
		return nil, err
	}
	sess, err := openSession(ctx, wiring.SessionSpec{Dir: req.Cwd, Options: opts.wiringOptions("chat")})
	if err != nil {
		return nil, err
	}
	runtime := sess.Runtime
	return &web.Runtime{
		Options: host.OpenOptions{
			Runner: runtime.Runner,
			Dir:    sess.Dir,
			// ApprovalMode is what State.Session.Mode reports.
			ApprovalMode: string(runtime.ApprovalMode),
			// The session's added directories are published once the session is
			// known; the web session's directory is fixed, so no AdoptSessionCwd.
			BeforeClaim: func(bctx context.Context, info host.OpenInfo) error {
				return sess.Setup(bctx, info.SessionID)
			},
			Hooks: sess.Hooks, StopBackground: sugahooks.StopBackground(),
			Tasks: sess.Tasks, TaskWake: sess.TaskWake,
			Idle: host.IdleOptions{After: sess.Idle.After, MinRatio: sess.Idle.MinRatio},
			// The host gates tool calls with the PreToolUse hook and routes approval
			// questions to the front end; without SetCallRewriter the configured
			// PreToolUse gate would not be installed.
			Asker: runtime.Asker, SetCallRewriter: runtime.SetCallRewriter, Translator: runtime.Translator,
		},
		Close: sess.Close,
	}, nil
}

// slogLineWriter sends what applyAgent prints for a terminal (the agent start
// lines) to the server log.
type slogLineWriter struct{}

func (slogLineWriter) Write(p []byte) (int, error) {
	for _, line := range strings.Split(string(bytes.TrimRight(p, "\n")), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			slog.Info("web session: " + line)
		}
	}
	return len(p), nil
}

// webModels lists the switchable models as "provider/model" references and the
// configured default, with the same projection chat's model list uses
// (wiring.configuredModelOptions).
func webModels() (models []string, def string, err error) {
	providers, err := appconfig.ReadProviders()
	if err != nil {
		return nil, "", err
	}
	settings, err := appconfig.ReadModelSettings("")
	if err != nil {
		return nil, "", err
	}
	switchable, err := appconfig.SwitchableModelSpecs(providers, settings)
	if err != nil {
		return nil, "", err
	}
	models = make([]string, 0, len(switchable))
	for _, spec := range switchable {
		models = append(models, spec.Ref())
	}
	return models, settings.Main.Ref(), nil
}

// webApprovals are the approval tiers a web session may start with.
func webApprovals() []string {
	return []string{string(tools.ApprovalModeAsk), string(tools.ApprovalModeAuto), string(tools.ApprovalModeTrust)}
}

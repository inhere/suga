package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/inhere/suga/internal/adddir"
	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// agentChecks are the configuration-dependent checks of a definition: a
// whitelist name must be a tool that can exist, and the model must resolve like
// --model does (a configured provider, not a decision model).
func agentChecks() agentdef.Checks {
	return agentdef.Checks{
		KnownTool: wiring.KnownToolName,
		Model: func(ref string) error {
			_, err := appconfig.ReadModelSettings(ref)
			return err
		},
	}
}

// agentRoots are the discovery roots for a workspace: <workspace>/.suga/agents
// first, then $SUGA_HOME/agents.
func agentRoots(workspace string) ([]agentdef.Root, error) {
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		return nil, err
	}
	return agentdef.Roots(workspace, home), nil
}

// normalizeAgentRef makes a path-form --agent value absolute (against the
// process working directory) and clean; a name is returned unchanged.
func normalizeAgentRef(ref string) (string, error) {
	if !agentdef.IsPath(ref) {
		return ref, nil
	}
	abs, err := filepath.Abs(ref)
	if err != nil {
		return "", fmt.Errorf("agent file %s: %w", ref, err)
	}
	return filepath.Clean(abs), nil
}

// sameAgentRef compares two normalized --agent values; paths compare
// case-insensitively on Windows. A name never equals a path.
func sameAgentRef(a, b string) bool {
	if agentdef.IsPath(a) != agentdef.IsPath(b) {
		return false
	}
	if agentdef.IsPath(a) && runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// loadAgent finds, checks and resolves the named definition (or the definition
// file, when name is a path) for workspace. Any failure is returned before a
// session opens; there is no fallback to "no agent".
func loadAgent(name, workspace string, flags agentdef.Flags) (agentdef.Effective, error) {
	var def agentdef.Definition
	if agentdef.IsPath(name) {
		path, err := normalizeAgentRef(name)
		if err != nil {
			return agentdef.Effective{}, err
		}
		if def, err = agentdef.LoadFile(path); err != nil {
			return agentdef.Effective{}, err
		}
	} else {
		roots, err := agentRoots(workspace)
		if err != nil {
			return agentdef.Effective{}, err
		}
		if def, err = agentdef.Load(roots).Find(name); err != nil {
			return agentdef.Effective{}, err
		}
	}
	if err := agentdef.Check(def, agentChecks()); err != nil {
		return agentdef.Effective{}, err
	}
	return agentdef.Resolve(def, flags)
}

// loadDispatchable is the definitions this workspace offers the agent tool's
// agent argument (design 2026-12-08 方案 4: the CLI loads, the runtime decides).
// A definition whose Check fails is listed by `agent ls` with its error but is
// never offered to the model: the model must not be able to pick something that
// cannot start. What is left still meets the same checks `--agent` applies, so
// loading and checking happen in exactly one place; the runtime afterwards drops
// the definitions its sub-agent types or model set do not allow.
func loadDispatchable(workspace string) ([]agentdef.Definition, error) {
	roots, err := agentRoots(workspace)
	if err != nil {
		return nil, err
	}
	checks := agentChecks()
	var out []agentdef.Definition
	for _, def := range agentdef.Load(roots).Defs {
		if err := agentdef.Check(def, checks); err != nil {
			continue
		}
		out = append(out, def)
	}
	return out, nil
}

// setDispatch loads the definitions chat and run let the agent tool dispatch. It
// runs after guardResumeCwd (the project definitions are the session workspace's)
// and after applyAgent, whose last statement assigns o.agent as a whole, so it
// must come later to keep both fields. --no-project-rules also drops the
// project definitions: they are project content like the rule files it skips.
func (o *personalOptions) setDispatch() error {
	// A session without --agent releases the built-in definitions here, before
	// the dispatch list is loaded (applyAgent does it for --agent sessions).
	wiring.EnsureBuiltinAgents()
	workspace, err := effectiveWorkspace()
	if err != nil {
		return err
	}
	defs, err := loadDispatchable(workspace)
	if err != nil {
		return err
	}
	if o.NoProjectRules {
		defs = slices.DeleteFunc(defs, func(def agentdef.Definition) bool {
			return def.Source.Kind == agentdef.SourceProject
		})
	}
	o.agent.Dispatch = defs
	return nil
}

// resumeAgent ties --agent to the session being continued (--resume, or
// --session-id naming an existing session; --from starts a new session and
// inherits nothing). A session created with an agent continues with it: the
// name comes from the session's meta when --agent is absent and the definition
// is loaded afresh (the latest content, design Q3=A: a definition can only
// narrow, so a changed file never gives the session more than it had). Another
// name, or --agent on a session that has none, is refused: the session's tools
// and prompt were set up for the agent it started with.
func (o *personalOptions) resumeAgent(ctx context.Context) error {
	id := o.ResumeID
	if id == "" {
		id = o.SessionID
	}
	if id == "" || o.FromID != "" {
		return nil
	}
	// name is the recorded --agent value: a name, or an absolute file path.
	name, err := wiring.SessionAgent(ctx, id)
	if errors.Is(err, personal.ErrSessionNotFound) {
		return nil // a new --session-id; a missing --resume is reported when it opens
	}
	if err != nil {
		return err
	}
	if o.Agent != "" {
		if o.Agent, err = normalizeAgentRef(o.Agent); err != nil {
			return err
		}
	}
	switch {
	case name == "" && o.Agent != "":
		return fmt.Errorf("session %s was created without an agent; --agent %s cannot be added to it (start a new session)", id, o.Agent)
	case name != "" && o.Agent == "":
		o.Agent = name
	case name != "" && !sameAgentRef(name, o.Agent):
		return fmt.Errorf("session %s belongs to agent %q; --agent %s needs a new session", id, name, o.Agent)
	}
	return nil
}

// applyAgent loads the --agent definition and narrows opts with it. It runs
// after guardResumeCwd, so the workspace the project definitions are read from
// is the session's final one. A read-only definition sets opts.ReadOnly, the
// same entry --read-only uses: the MCP gate, memory, add-dir narrowing and the
// worker switch all follow from it. dirs are only inspected for the notice.
func (o *personalOptions) applyAgent(ctx context.Context, stderr io.Writer, dirs []adddir.Dir) error {
	// The built-in definitions live in $SUGA_HOME/agents like any user
	// definition, so they are released before anything looks for one.
	wiring.EnsureBuiltinAgents()
	if err := o.resumeAgent(ctx); err != nil {
		return err
	}
	if o.Agent == "" {
		return nil
	}
	workspace, err := effectiveWorkspace()
	if err != nil {
		return err
	}
	eff, err := loadAgent(o.Agent, workspace, agentdef.Flags{
		Model: o.Model, Thinking: o.Thinking, ReadOnly: o.ReadOnly,
		AllowWrite: o.AllowWrite, ApproveTrust: o.approval() == tools.ApprovalModeTrust,
	})
	if err != nil {
		return err
	}
	// The start-up line names the model actually used (a definition may pick the
	// most expensive configured one).
	settings, err := appconfig.ReadModelSettings(eff.Model)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "agent %s (%s) model %s\n", eff.Name, eff.Source, settings.Main.Ref())
	if eff.Notice != "" {
		fmt.Fprintln(stderr, eff.Notice)
	}
	if eff.ReadOnly && !o.ReadOnly {
		for _, dir := range dirs {
			if dir.Writable {
				fmt.Fprintf(stderr, "warning: agent %s is read_only: %s is readable only in this run (:rw ignored)\n", eff.Name, dir.Path)
				break
			}
		}
	}
	o.Model, o.Thinking, o.ReadOnly = eff.Model, eff.Thinking, eff.ReadOnly
	o.agent = wiring.AgentOptions{Name: eff.Name, Source: eff.Source.String(), Tools: eff.Tools, Prompt: eff.Prompt}
	if eff.Source.Kind == agentdef.SourceFile {
		o.agent.Path = eff.Source.Path
	}
	return nil
}

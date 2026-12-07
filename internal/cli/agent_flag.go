package cli

import (
	"fmt"
	"io"

	"github.com/inhere/suga/internal/adddir"
	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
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

// loadAgent finds, checks and resolves the named definition for workspace. Any
// failure is returned before a session opens; there is no fallback to "no agent".
func loadAgent(name, workspace string, flags agentdef.Flags) (agentdef.Effective, error) {
	roots, err := agentRoots(workspace)
	if err != nil {
		return agentdef.Effective{}, err
	}
	def, err := agentdef.Load(roots).Find(name)
	if err != nil {
		return agentdef.Effective{}, err
	}
	if err := agentdef.Check(def, agentChecks()); err != nil {
		return agentdef.Effective{}, err
	}
	return agentdef.Resolve(def, flags)
}

// applyAgent loads the --agent definition and narrows opts with it. It runs
// after guardResumeCwd, so the workspace the project definitions are read from
// is the session's final one. A read-only definition sets opts.ReadOnly, the
// same entry --read-only uses: the MCP gate, memory, add-dir narrowing and the
// worker switch all follow from it. dirs are only inspected for the notice.
func (o *personalOptions) applyAgent(stderr io.Writer, dirs []adddir.Dir) error {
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
	return nil
}

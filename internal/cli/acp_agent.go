package cli

import (
	"context"

	"github.com/inhere/suga/internal/acpserver"
	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/internal/wiring"
)

// acpAgents is the ACP agent select of a workspace (design 2026-12-07 T4): the
// definitions a client can pick, labelled with their source, and the resolver
// the config option applies. The listing is discovery only — Check runs when a
// name is actually selected, so one broken file never hides the others.
func acpAgents(workspace string) ([]acpserver.AgentOption, func(ctx context.Context, name string, flags agentdef.Flags) (*agentdef.Effective, error), error) {
	wiring.EnsureBuiltinAgents()
	roots, err := agentRoots(workspace)
	if err != nil {
		return nil, nil, err
	}
	listing := agentdef.Load(roots)
	options := make([]acpserver.AgentOption, 0, len(listing.Defs))
	for _, def := range listing.Defs {
		options = append(options, acpserver.AgentOption{Name: def.Name, Label: def.Name + " (" + def.Source.String() + ")"})
	}
	load := func(_ context.Context, name string, flags agentdef.Flags) (*agentdef.Effective, error) {
		eff, err := loadAgent(name, workspace, flags)
		if err != nil {
			return nil, err
		}
		return &eff, nil
	}
	return options, load, nil
}

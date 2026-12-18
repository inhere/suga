package personal

import "github.com/inhere/suga/pkg/agentcore/tools"

// resolveToolName maps a tool name a model carried over from another harness
// (read, grep, write...) to the suga tool with the same job, for the runtime to
// apply before hooks, approval and execution (agentcore.Config.ResolveToolName).
// The alias table is tools.ResolveToolAlias: a tool the session registers under
// the called name itself wins, an unknown name and a registry without lookup
// stay unchanged.
func (r *Runner) resolveToolName(name string) string {
	lookup, _ := r.cfg.Tools.(tools.Lookup)
	if target := tools.ResolveToolAlias(lookup, name); target != "" {
		return target
	}
	return name
}

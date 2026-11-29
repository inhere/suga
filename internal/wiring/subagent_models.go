package wiring

import (
	"slices"

	appconfig "github.com/inhere/suga/internal/config"
)

// sortedModelRefs lists the refs of the switchable model set in a fixed order:
// the agent tool's model enum is built once at startup and must not change
// between schema calls (prompt-cache stability).
func sortedModelRefs(specs map[string]appconfig.ModelSpec) []string {
	refs := make([]string, 0, len(specs))
	for ref := range specs {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	return refs
}

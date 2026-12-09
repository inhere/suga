package wiring

import (
	"fmt"
	"slices"
	"strings"

	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// AgentOptions is what an agent definition (internal/agentdef) puts into a
// session. It only narrows: the zero value is no agent at all.
type AgentOptions struct {
	// Name and Source identify the definition (Meta["agent"]); empty = no agent.
	Name   string
	Source string
	// Path is the absolute file path of a definition given as a file
	// (--agent ./x.md); empty for a named definition. Meta["path"] records it.
	Path string
	// Tools is the tool whitelist; nil = no restriction. The final tool set of
	// the session, its sub-agents and workers is (usual set - tools.disabled)
	// intersect Tools, so a definition can never add a tool.
	Tools []string
	// Prompt is the definition's body, kept as the segment's agent_prompt
	// section (apart from the --append-system-prompt text).
	Prompt string
	// Dispatch are the definitions the agent tool's agent argument may name
	// (internal/cli loaded and Checked them; the runtime keeps the ones its
	// sub-agent types and model set allow). Nil = none: the schema is then what
	// it is without definitions.
	Dispatch []agentdef.Definition
}

// Meta is the session meta value (personal.MetaAgent) of a new session; nil
// when no agent is in use.
func (a AgentOptions) Meta() map[string]any {
	if a.Name == "" {
		return nil
	}
	meta := map[string]any{"name": a.Name, "source": a.Source}
	if a.Path != "" {
		meta["path"] = a.Path
	}
	return meta
}

// KnownToolName reports whether name can be a tool of some session: a catalog
// tool, a tool the runtime registers itself, or an MCP tool (server/tool; those
// exist only after their server started, so they are not checked here).
func KnownToolName(name string) bool {
	if strings.Contains(name, "/") || slices.Contains(lateToolNames, name) {
		return true
	}
	for _, spec := range native.Catalog() {
		if spec.Name == name {
			return true
		}
	}
	return false
}

// CheckAgentTools rejects a whitelist naming a tool that cannot exist, so a
// typo is a startup error instead of a silently smaller tool set.
func CheckAgentTools(names []string) error {
	var unknown []string
	for _, name := range names {
		if !KnownToolName(name) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("agent tools: unknown tool %s", strings.Join(unknown, ", "))
	}
	return nil
}

// restrictToAllowed removes every tool of reg that is not in allow; nil allow
// keeps all. A tool matches by its name, an MCP tool also as "server/tool"
// (the form tools.disabled and the rules use; the raw name alone could clash
// between servers). Names in allow that reg lacks (read-only mode,
// tools.disabled) are simply absent: a whitelist never registers anything.
func restrictToAllowed(reg *tools.Registry, allow []string) {
	if allow == nil {
		return
	}
	for _, name := range reg.List() {
		if slices.Contains(allow, name) {
			continue
		}
		if tool, err := reg.Get(name); err == nil {
			if server := tools.MCPServerOf(tool); server != "" && slices.Contains(allow, server+"/"+name) {
				continue
			}
		}
		reg.Remove(name)
	}
}

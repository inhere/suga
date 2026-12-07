package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/gookit/goutil/cflag/capp"
	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
)

// newAgentCommand builds the `agent` group (singular: `agents.*` in the config
// is the sub-agent settings). Only `ls` exists so far.
func newAgentCommand(stdout, stderr io.Writer) *capp.Cmd {
	agent := capp.NewCmd("agent", "Agent definitions (<name>.md): ls")
	agent.SetOutput(stderr)
	agent.Add(newAgentListCommand(stdout, stderr))
	return agent
}

// agentRow is one listed definition (also the --json form).
type agentRow struct {
	Name        string          `json:"name"`
	Source      agentdef.Source `json:"source"`
	Description string          `json:"description,omitempty"`
	Model       string          `json:"model,omitempty"`
	Tools       []string        `json:"tools,omitempty"`
	ReadOnly    bool            `json:"read_only,omitempty"`
	// DisabledTools are whitelist names that tools.disabled removes anyway.
	DisabledTools []string `json:"disabled_tools,omitempty"`
	// Error is a failed check (unknown tool, unusable model); the definition
	// cannot be started until it is fixed.
	Error string `json:"error,omitempty"`
}

type agentListing struct {
	Agents   []agentRow           `json:"agents"`
	Shadowed []agentRow           `json:"shadowed,omitempty"`
	Errors   []agentdef.FileError `json:"errors,omitempty"`
}

func newAgentListCommand(stdout, stderr io.Writer) *capp.Cmd {
	var asJSON bool
	cmd := capp.NewCmd("ls", "List agent definitions, their source and errors", func(c *capp.Cmd) error {
		if len(c.RemainArgs()) != 0 {
			return fmt.Errorf("usage: suga agent ls [--json]")
		}
		workspace, err := effectiveWorkspace()
		if err != nil {
			return err
		}
		roots, err := agentRoots(workspace)
		if err != nil {
			return err
		}
		listing := buildAgentListing(agentdef.Load(roots))
		if asJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(listing)
		}
		return writeAgentListing(stdout, listing)
	})
	cmd.SetOutput(stderr)
	cmd.BoolVar(&asJSON, "json", false, "write the listing as JSON")
	return cmd
}

func buildAgentListing(l agentdef.Listing) agentListing {
	disabled, _ := appconfig.DisabledToolNames()
	checks := agentChecks()
	row := func(def agentdef.Definition) agentRow {
		r := agentRow{Name: def.Name, Source: def.Source, Description: def.Description, Model: def.Model, Tools: def.Tools, ReadOnly: def.IsReadOnly()}
		for _, name := range def.Tools {
			if slices.Contains(disabled, name) {
				r.DisabledTools = append(r.DisabledTools, name)
			}
		}
		if err := agentdef.Check(def, checks); err != nil {
			r.Error = err.Error()
		}
		return r
	}
	out := agentListing{Agents: []agentRow{}, Errors: l.Errors}
	for _, def := range l.Defs {
		out.Agents = append(out.Agents, row(def))
	}
	for _, def := range l.Shadowed {
		out.Shadowed = append(out.Shadowed, row(def))
	}
	return out
}

func writeAgentListing(out io.Writer, l agentListing) error {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	if len(l.Agents) == 0 {
		fmt.Fprintln(tw, "no agent definitions (put <name>.md in .suga/agents/ or $SUGA_HOME/agents/)")
	}
	for _, r := range l.Agents {
		note := r.Description
		if r.ReadOnly {
			note = strings.TrimSpace("[read-only] " + note)
		}
		if len(r.DisabledTools) > 0 {
			note += " (tools.disabled removes: " + strings.Join(r.DisabledTools, ", ") + ")"
		}
		if r.Error != "" {
			note += " ERROR: " + r.Error
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Name, r.Source, note)
	}
	for _, r := range l.Shadowed {
		fmt.Fprintf(tw, "%s\t%s\tshadowed by a definition of the same name in a higher-priority directory\n", r.Name, r.Source)
	}
	for _, e := range l.Errors {
		fmt.Fprintf(tw, "-\t%s\tERROR: %s\n", e.Path, e.Err)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := io.WriteString(out, b.String())
	return err
}

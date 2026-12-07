package agentdef

import (
	"fmt"
	"strings"
)

// Flags are the command-line side of Resolve.
type Flags struct {
	// Model is an explicit model choice that beats the definition's: --model,
	// or (chat resume) the session's last :model; ACP: the client's model select.
	Model string
	// Thinking is --thinking.
	Thinking string
	// ReadOnly is --read-only.
	ReadOnly bool
	// AllowWrite is --allow-write; it conflicts with a read-only definition.
	AllowWrite bool
	// ApproveTrust is --approve trust or --yolo.
	ApproveTrust bool
}

// Effective is what a session takes from a definition after Resolve.
type Effective struct {
	Name   string
	Source Source
	// Model is the model reference to use ("" = no override). Thinking likewise.
	Model    string
	Thinking string
	// ReadOnly is true when the session must be read-only: the definition or
	// --read-only asks for it. The caller sets Options.ReadOnly from it, the
	// same entry --read-only uses, so every effect of --read-only follows.
	ReadOnly bool
	// Tools is the tool whitelist (nil = no restriction).
	Tools  []string
	Prompt string
	// Notice is a line for stderr, "" when there is nothing to say.
	Notice string
}

// Resolve merges a definition with the command line. It is a pure function and
// the single home of the narrowing rules: model and thinking from the command
// line win over the definition; read-only can only be added (read_only: false
// is the same as unset); --allow-write against a read-only definition is an
// error rather than a silent loss; --approve trust leaves read-only in force
// and says so.
func Resolve(def Definition, f Flags) (Effective, error) {
	eff := Effective{
		Name: def.Name, Source: def.Source,
		Model: def.Model, Thinking: def.Thinking,
		ReadOnly: f.ReadOnly || def.IsReadOnly(),
		Tools:    def.Tools, Prompt: def.Prompt,
	}
	if f.Model != "" {
		eff.Model = f.Model
	}
	if f.Thinking != "" {
		eff.Thinking = f.Thinking
	}
	if def.IsReadOnly() {
		if f.AllowWrite {
			return Effective{}, fmt.Errorf("agent %q is read_only; --allow-write cannot be combined with it", def.Name)
		}
		if f.ApproveTrust {
			eff.Notice = fmt.Sprintf("notice: agent %s is read_only and takes priority over --approve trust: write tools stay disabled", def.Name)
		}
	}
	return eff, nil
}

// Checks are the validations that need the running configuration; they are
// injected so this package stays free of the tool catalog and provider reader.
type Checks struct {
	// KnownTool reports whether a whitelist name can exist.
	KnownTool func(name string) bool
	// Model validates a model reference (resolves to a configured, non-decision model).
	Model func(ref string) error
}

// Check validates def against the configuration before a session opens.
func Check(def Definition, c Checks) error {
	if c.KnownTool != nil {
		var unknown []string
		for _, name := range def.Tools {
			if !c.KnownTool(name) {
				unknown = append(unknown, name)
			}
		}
		if len(unknown) > 0 {
			return fmt.Errorf("agent %q: unknown tool %s", def.Name, strings.Join(unknown, ", "))
		}
	}
	if def.Model != "" && c.Model != nil {
		if err := c.Model(def.Model); err != nil {
			return fmt.Errorf("agent %q: model: %w", def.Name, err)
		}
	}
	return nil
}

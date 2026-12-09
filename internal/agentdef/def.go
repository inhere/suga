// Package agentdef loads agent definition files (<name>.md with yaml
// frontmatter) and turns one into a session narrowing.
//
// A definition can only narrow a session: fewer tools, read-only, another
// configured model, a thinking level, an extra prompt. Nothing here can raise
// the capability of a session above the same command without --agent (design
// 2026-12-07 D2); the fields that would (allow_write, approve, ...) do not
// exist and are rejected as unknown. Resolve is the one place the narrowing
// rules live.
package agentdef

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
	appconfig "github.com/inhere/suga/internal/config"
)

// Source kinds: where a definition file was found.
const (
	SourceProject = "project"
	SourceUser    = "user"
	// SourceFile is a definition given as a file path (--agent ./x.md).
	SourceFile = "file"
)

// Source says where a definition came from. Path is as shown to the user:
// relative to the workspace for a project definition, absolute for a user one.
type Source struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

// String is the "project .suga/agents/x.md" form used in the start-up line and
// the ACP option label.
func (s Source) String() string { return s.Kind + " " + s.Path }

// Definition is one parsed agent file.
type Definition struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Model is a model reference as --model takes it; only resolved (against the
	// configured providers) by the caller, see Checks.Model.
	Model string `json:"model,omitempty"`
	// Thinking is a normalized thinking level ("" = not set).
	Thinking string `json:"thinking,omitempty"`
	// Tools is the tool whitelist; nil means no restriction. An empty list is
	// refused at parse time, so nil vs empty is never ambiguous.
	Tools []string `json:"tools,omitempty"`
	// ReadOnly is nil when the file does not set it; false equals unset.
	ReadOnly *bool `json:"read_only,omitempty"`
	// Prompt is the Markdown body, appended to the system prompt.
	Prompt string `json:"-"`
	Source Source `json:"source"`
}

// IsReadOnly reports whether the definition asks for a read-only session.
func (d Definition) IsReadOnly() bool { return d.ReadOnly != nil && *d.ReadOnly }

var namePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// ValidName reports whether name is a legal agent name.
func ValidName(name string) bool { return namePattern.MatchString(name) }

// frontmatter is the strict file schema. Unknown keys are rejected before this
// is decoded (see checkKeys), so a typo or a field of another tool never
// silently does nothing.
type frontmatter struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Model       string   `yaml:"model"`
	Thinking    string   `yaml:"thinking"`
	Tools       []string `yaml:"tools"`
	ReadOnly    *bool    `yaml:"read_only"`
}

// legacyHints are fields the old config/agents/*.md examples or other tools use:
// each gets a migration hint instead of a bare "unknown field".
var legacyHints = map[string]string{
	"role":        "put the role in the Markdown body",
	"expertise":   "put it in the Markdown body",
	"constraints": "put the constraints in the Markdown body",
	"color":       "not used by suga; remove it",
	"allow_write": "a definition can only narrow a session; write access comes from --allow-write or tools.allow_write",
	"approve":     "a definition can only narrow a session; the approval tier comes from --approve",
	"skills":      "not supported yet",
	"mcp":         "not supported yet",
}

// Parse reads one definition file. path is used for the name check (the file
// name without .md must equal name) and in errors; it is stored in Source.Path
// by Load, not here.
func Parse(path string, data []byte) (Definition, error) {
	head, body, err := splitFrontmatter(data)
	if err != nil {
		return Definition{}, err
	}
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(head), &keys); err != nil {
		return Definition{}, fmt.Errorf("frontmatter: %s", firstLine(err.Error()))
	}
	if err := checkKeys(keys); err != nil {
		return Definition{}, err
	}
	var fm frontmatter
	if err := yaml.UnmarshalWithOptions([]byte(head), &fm, yaml.DisallowUnknownField()); err != nil {
		return Definition{}, fmt.Errorf("frontmatter: %s", firstLine(err.Error()))
	}
	def := Definition{
		Name:        strings.TrimSpace(fm.Name),
		Description: strings.Join(strings.Fields(fm.Description), " "),
		Model:       strings.TrimSpace(fm.Model),
		ReadOnly:    fm.ReadOnly,
		Prompt:      strings.TrimSpace(body),
	}
	if def.Name == "" {
		return Definition{}, fmt.Errorf("frontmatter has no name")
	}
	if !ValidName(def.Name) {
		return Definition{}, fmt.Errorf("name %q must match [a-z0-9_-]{1,32}", def.Name)
	}
	if file := fileStem(path); file != def.Name {
		return Definition{}, fmt.Errorf("name %q must equal the file name %q", def.Name, file)
	}
	if def.Thinking, err = appconfig.ParseThinking(fm.Thinking); err != nil {
		return Definition{}, err
	}
	if _, set := keys["tools"]; set {
		if def.Tools, err = cleanTools(fm.Tools); err != nil {
			return Definition{}, err
		}
	}
	return def, nil
}

// cleanTools trims and de-duplicates the whitelist. An empty list is an error:
// "no tools at all" is not a session worth a definition, and it keeps nil
// (unrestricted) distinct from empty everywhere downstream.
func cleanTools(in []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, name := range in {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("tools: empty tool name")
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tools: the list is empty; omit the field for no restriction")
	}
	return out, nil
}

func checkKeys(keys map[string]any) error {
	allowed := map[string]bool{"name": true, "description": true, "model": true, "thinking": true, "tools": true, "read_only": true}
	var unknown []string
	for key := range keys {
		if !allowed[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	parts := make([]string, len(unknown))
	for i, key := range unknown {
		parts[i] = key
		if hint, ok := legacyHints[key]; ok {
			parts[i] += " (" + hint + ")"
		}
	}
	return fmt.Errorf("unknown field %s; allowed: name, description, model, thinking, tools, read_only", strings.Join(parts, ", "))
}

// splitFrontmatter cuts "---\n<yaml>\n---\n<body>"; CRLF and a BOM are accepted.
func splitFrontmatter(data []byte) (head, body string, err error) {
	text := strings.ReplaceAll(string(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", "", fmt.Errorf("missing frontmatter: the file must start with ---")
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", "", fmt.Errorf("frontmatter is not closed with ---")
	}
	head, body = rest[:end], rest[end+len("\n---"):]
	// The closing line may carry trailing spaces; the body starts after it.
	if i := strings.IndexByte(body, '\n'); i >= 0 {
		body = body[i+1:]
	} else {
		body = ""
	}
	return head, body, nil
}

func fileStem(path string) string {
	base := path
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	return strings.TrimSuffix(base, ".md")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

package agentdef

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Root is one directory of definitions.
type Root struct {
	Kind string // SourceProject or SourceUser
	Dir  string
	// Rel is the display base: project definitions show as relative to it.
	Rel string
}

// Roots lists the discovery roots, project first: a project definition
// shadows a user one of the same name. workspace or home may be empty.
func Roots(workspace, home string) []Root {
	var roots []Root
	if workspace != "" {
		roots = append(roots, Root{Kind: SourceProject, Dir: filepath.Join(workspace, ".suga", "agents"), Rel: workspace})
	}
	if home != "" {
		roots = append(roots, Root{Kind: SourceUser, Dir: filepath.Join(home, "agents")})
	}
	return roots
}

// FileError is a definition file that could not be used. One bad file never
// hides the others.
type FileError struct {
	Path string `json:"path"`
	Err  string `json:"error"`
}

// Listing is the result of Load.
type Listing struct {
	// Defs are the usable definitions, sorted by name; for a name found in
	// several roots the first root's wins.
	Defs []Definition
	// Shadowed are same-name definitions a higher-priority root replaced.
	Shadowed []Definition
	Errors   []FileError
}

// Load reads every *.md of the roots (a missing directory is fine).
func Load(roots []Root) Listing {
	var l Listing
	byName := map[string]bool{}
	for _, root := range roots {
		entries, err := os.ReadDir(root.Dir)
		if err != nil {
			if !os.IsNotExist(err) {
				l.Errors = append(l.Errors, FileError{Path: root.Dir, Err: err.Error()})
			}
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			full := filepath.Join(root.Dir, entry.Name())
			shown := full
			if root.Rel != "" {
				if rel, err := filepath.Rel(root.Rel, full); err == nil {
					shown = filepath.ToSlash(rel)
				}
			}
			data, err := os.ReadFile(full)
			if err != nil {
				l.Errors = append(l.Errors, FileError{Path: shown, Err: err.Error()})
				continue
			}
			def, err := Parse(full, data)
			if err != nil {
				l.Errors = append(l.Errors, FileError{Path: shown, Err: err.Error()})
				continue
			}
			def.Source = Source{Kind: root.Kind, Path: shown}
			if byName[def.Name] {
				l.Shadowed = append(l.Shadowed, def)
				continue
			}
			byName[def.Name] = true
			l.Defs = append(l.Defs, def)
		}
	}
	sort.Slice(l.Defs, func(i, j int) bool { return l.Defs[i].Name < l.Defs[j].Name })
	sort.Slice(l.Errors, func(i, j int) bool { return l.Errors[i].Path < l.Errors[j].Path })
	return l
}

// IsPath reports whether an --agent value names a file rather than a definition
// name: it ends with .md or contains a path separator. A legal name
// ([a-z0-9_-]) never does.
func IsPath(v string) bool {
	return strings.HasSuffix(v, ".md") || strings.ContainsAny(v, `/\`)
}

// LoadFile reads one definition from an absolute file path. The header name
// must equal the file name without .md (Parse). The caller normalizes a
// relative path first; a relative one is refused here so the recorded source
// never depends on the current directory.
func LoadFile(path string) (Definition, error) {
	if !filepath.IsAbs(path) {
		return Definition{}, fmt.Errorf("agent file %s: the path must be absolute", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Definition{}, fmt.Errorf("agent file %s: %s", path, firstLine(err.Error()))
	}
	def, err := Parse(path, data)
	if err != nil {
		return Definition{}, fmt.Errorf("agent file %s: %s", path, err)
	}
	def.Source = Source{Kind: SourceFile, Path: path}
	return def, nil
}

// Find returns the named definition. A file that failed to parse and would
// have carried that name (same file stem) is reported with its own error, so
// the user sees why the agent is missing instead of "not found".
func (l Listing) Find(name string) (Definition, error) {
	for _, def := range l.Defs {
		if def.Name == name {
			return def, nil
		}
	}
	for _, fe := range l.Errors {
		if fileStem(fe.Path) == name {
			return Definition{}, fmt.Errorf("agent %q: %s: %s", name, fe.Path, fe.Err)
		}
	}
	return Definition{}, fmt.Errorf("agent %q not found (looked for %s.md; see `suga agent ls`)", name, name)
}

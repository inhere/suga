package native

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ignoredDirs are never descended into by default: they are large and rarely
// what the model is looking for. no_ignore lifts this, except for .git.
var ignoredDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true}

// maxNotedDirs is how many skipped directories the ignore note names.
const maxNotedDirs = 5

// ignoreRule is one .gitignore line, already split into path segments.
type ignoreRule struct {
	segs    []string // slash-separated pattern; non-anchored patterns start with "**"
	negate  bool     // "!pattern": re-include
	dirOnly bool     // "pattern/": directories only
}

// ignoreMatcher applies the .gitignore files of a tree the way git does for
// the common cases: every directory's .gitignore (read lazily through root)
// applies below it, and so do the rules above the root when the root lies in a
// git repository (see outerIgnoreRules), the last matching rule wins, "!" re-includes, "**" spans
// directories, a "/" at the start or in the middle anchors a pattern to its
// .gitignore's directory, and a trailing "/" matches directories only. With
// all set nothing is ignored except .git. It also records what it skipped so
// tools can say so.
type ignoreMatcher struct {
	root  *os.Root
	all   bool                    // no_ignore: only .git is skipped
	rules map[string][]ignoreRule // by directory ("." = root)
	outer []outerRules            // from the enclosing repository, outermost first

	skippedDirs  []string // first maxNotedDirs skipped directories
	dirCount     int
	skippedFiles int
}

func newIgnoreMatcher(root *os.Root, noIgnore bool) *ignoreMatcher {
	m := &ignoreMatcher{root: root, all: noIgnore, rules: map[string][]ignoreRule{}}
	if !noIgnore {
		m.outer = outerIgnoreRules(root.Name())
	}
	return m
}

// outerRules are the rules of one ignore file at or above the root: prefix is
// the path from that file's directory down to the root.
type outerRules struct {
	prefix []string
	rules  []ignoreRule
}

// maxOuterLevels bounds the walk up from the root looking for the repository.
const maxOuterLevels = 64

// outerIgnoreRules finds the git repository that contains base (the nearest
// directory at or above it with a .git entry) and returns, outermost first,
// the repository's info/exclude and the .gitignore of every directory from
// the repository root down to base's parent; base's own .gitignore is read
// through the root. Without a repository there are none.
//
// Rules that would ignore base itself are dropped: the workspace was chosen
// on purpose, and git would otherwise hide everything in a workspace that sits
// in, say, the repository's ignored tmp/. These files are only read; nothing
// here widens what the tools may touch.
func outerIgnoreRules(base string) []outerRules {
	abs, err := filepath.Abs(base)
	if err != nil {
		return nil
	}
	var dirs []string // base, its parent, ... up to the repository root
	repo := ""
	for dir, i := abs, 0; i < maxOuterLevels; i++ {
		dirs = append(dirs, dir)
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			repo = dir
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if repo == "" {
		return nil
	}
	prefixOf := func(dir string) []string {
		rel, err := filepath.Rel(dir, abs)
		if err != nil || rel == "." {
			return nil
		}
		return strings.Split(filepath.ToSlash(rel), "/")
	}
	var out []outerRules
	add := func(file string, prefix []string) {
		f, err := os.Open(file)
		if err != nil {
			return
		}
		rules := parseGitignore(f)
		f.Close()
		var kept []ignoreRule
		for _, r := range rules {
			if len(prefix) > 0 && matchSegments(r.segs, prefix) {
				continue // would ignore the root itself
			}
			kept = append(kept, r)
		}
		if len(kept) > 0 {
			out = append(out, outerRules{prefix: prefix, rules: kept})
		}
	}
	if gitDir := commonGitDir(filepath.Join(repo, ".git")); gitDir != "" {
		add(filepath.Join(gitDir, "info", "exclude"), prefixOf(repo))
	}
	for i := len(dirs) - 1; i >= 1; i-- { // repository root down to base's parent
		add(filepath.Join(dirs[i], ".gitignore"), prefixOf(dirs[i]))
	}
	return out
}

// commonGitDir resolves a .git entry to the repository's common git
// directory: .git itself, or for a linked worktree (a .git file reading
// "gitdir: <path>") the directory its commondir file names.
func commonGitDir(dotGit string) string {
	info, err := os.Stat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return dotGit
	}
	data, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
	if !ok {
		return ""
	}
	gitDir = strings.TrimSpace(gitDir)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(filepath.Dir(dotGit), gitDir)
	}
	if common, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		c := strings.TrimSpace(string(common))
		if !filepath.IsAbs(c) {
			c = filepath.Join(gitDir, c)
		}
		return c
	}
	return gitDir
}

// skipDir reports whether the directory rel (slash-separated, relative to the
// root) is not entered, and records it when it is.
func (m *ignoreMatcher) skipDir(rel, name string) bool {
	if name == ".git" {
		return true // never searched and not worth a note
	}
	if m.all || !(ignoredDirs[name] || m.ignored(rel, true)) {
		return false
	}
	m.dirCount++
	if len(m.skippedDirs) < maxNotedDirs {
		m.skippedDirs = append(m.skippedDirs, rel+"/")
	}
	return true
}

// skipFile reports whether the file rel is ignored, and counts it when it is.
func (m *ignoreMatcher) skipFile(rel string) bool {
	if m.all || !m.ignored(rel, false) {
		return false
	}
	m.skippedFiles++
	return true
}

// note says what was skipped and how to include it; empty when nothing was.
func (m *ignoreMatcher) note() string {
	if m.dirCount == 0 && m.skippedFiles == 0 {
		return ""
	}
	var parts []string
	if m.dirCount > 0 {
		dirs := strings.Join(m.skippedDirs, ", ")
		if more := m.dirCount - len(m.skippedDirs); more > 0 {
			dirs += fmt.Sprintf(" and %d more", more)
		}
		parts = append(parts, fmt.Sprintf("%d ignored dir(s): %s", m.dirCount, dirs))
	}
	if m.skippedFiles > 0 {
		parts = append(parts, fmt.Sprintf("%d ignored file(s)", m.skippedFiles))
	}
	return "[skipped " + strings.Join(parts, "; ") +
		" (.gitignore and node_modules/vendor/dist); pass no_ignore: true to include them]"
}

// ignored applies the rules from above the root, then those of every
// .gitignore from the root down to rel's parent; the last matching rule
// decides.
func (m *ignoreMatcher) ignored(rel string, isDir bool) bool {
	segs := strings.Split(rel, "/")
	ignored := false
	for _, o := range m.outer {
		full := append(append([]string{}, o.prefix...), segs...)
		for _, r := range o.rules {
			if r.dirOnly && !isDir {
				continue
			}
			if matchSegments(r.segs, full) {
				ignored = !r.negate
			}
		}
	}
	for depth := 0; depth < len(segs); depth++ {
		dir := "."
		if depth > 0 {
			dir = strings.Join(segs[:depth], "/")
		}
		for _, r := range m.rulesFor(dir) {
			if r.dirOnly && !isDir {
				continue
			}
			if matchSegments(r.segs, segs[depth:]) {
				ignored = !r.negate
			}
		}
	}
	return ignored
}

// rulesFor returns the parsed <dir>/.gitignore, reading it on first use.
func (m *ignoreMatcher) rulesFor(dir string) []ignoreRule {
	if rules, ok := m.rules[dir]; ok {
		return rules
	}
	var rules []ignoreRule
	if f, err := m.root.Open(path.Join(dir, ".gitignore")); err == nil {
		rules = parseGitignore(f)
		f.Close()
	}
	m.rules[dir] = rules
	return rules
}

// parseGitignore reads .gitignore lines (at most 256 KiB).
func parseGitignore(r io.Reader) []ignoreRule {
	var rules []ignoreRule
	sc := bufio.NewScanner(io.LimitReader(r, 256<<10))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rule := ignoreRule{}
		if strings.HasPrefix(line, "!") {
			rule.negate = true
			line = line[1:]
		} else if strings.HasPrefix(line, `\`) { // "\#", "\!": literal first character
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			rule.dirOnly = true
			line = strings.TrimRight(line, "/")
		}
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		if line == "" {
			continue
		}
		rule.segs = strings.Split(line, "/")
		if !anchored {
			rule.segs = append([]string{"**"}, rule.segs...)
		}
		rules = append(rules, rule)
	}
	return rules
}

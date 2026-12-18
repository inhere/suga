package chat

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// installCompletion wires the line editor's callback to local chat commands and
// directory arguments. Completion only acts at the command line and never on a
// delivered message or an approval answer.
func installCompletion(source *chatInputSource, dirs SessionDirs, modelRefs ...[]string) {
	if source.terminal == nil {
		return
	}
	source.terminal.AutoCompleteCallback = func(line string, pos int, key rune) (string, int, bool) {
		// Tab during a turn queues the line as the turn after it instead of
		// inserting it into the running one (followup.go): it is taken, so the
		// editor drops it from the input line, and chat has shown it as queued.
		if key == '\t' && pos == len(line) && source.tabFollowUp(line) {
			return "", 0, true
		}
		source.mu.Lock()
		asking := source.readMode == modeAsk
		source.mu.Unlock()
		if asking || key != '\t' || pos != len(line) || !strings.HasPrefix(line, ":") && !strings.HasPrefix(line, "/") {
			return "", 0, false
		}
		return completeTyped(source, dirs, modelRefs, line)
	}
}

// completeTyped completes a typed command line. "/" completes like ":" and
// answers with the prefix the person typed (suga-5hbe): the logic works on the
// ":" spelling of the table.
func completeTyped(source *chatInputSource, dirs SessionDirs, modelRefs [][]string, line string) (string, int, bool) {
	if !strings.HasPrefix(line, "/") {
		return completeCommand(source, dirs, modelRefs, line)
	}
	source.slashList = true
	defer func() { source.slashList = false }()
	out, n, ok := completeCommand(source, dirs, modelRefs, ":"+line[1:])
	if ok && strings.HasPrefix(out, ":") {
		out = "/" + out[1:]
		n = len(out)
	}
	return out, n, ok
}

// completeCommand completes the command line (":" spelling) at its end.
func completeCommand(source *chatInputSource, dirs SessionDirs, modelRefs [][]string, line string) (string, int, bool) {
	name, arg := splitCommand(line)
	if !strings.ContainsAny(line, " \t") {
		var matches []string
		for _, command := range chatCommands {
			if strings.HasPrefix(command, line) {
				matches = append(matches, command)
			}
		}
		return completeCandidates(source, line, matches)
	}
	if name == ":model" {
		var refs []string
		if len(modelRefs) > 0 {
			refs = modelRefs[0]
		}
		return completeArgs(source, line, name, refs)
	}
	if dirs != nil && (name == addDirCmd || name == rmDirCmd) {
		// A directory is what these two take; a task id is not offered (:tasks
		// lists the manager's own ids).
		return completePath(source, dirs.Workspace(), line, name, arg)
	}
	// The arguments of the table in chat_usage.go (:queue offers -d, clear and
	// -h, :help the command names).
	options := commandOptions(name)
	if name == ":help" && source.slashList {
		// A "/" line offers the bare names ("/help session"): help looks a
		// name up with or without its prefix, and a ":" here would mix the
		// two spellings on one line.
		bare := make([]string, 0, len(options))
		for _, option := range options {
			bare = append(bare, strings.TrimPrefix(option, ":"))
		}
		options = bare
	}
	return completeArgs(source, line, name, options)
}

// listCandidates is what a Tab with several matches prints: the ":" names
// show as "/" when the person typed "/".
func listCandidates(source *chatInputSource, items []string) {
	text := strings.Join(items, "  ")
	if source.slashList {
		text = strings.ReplaceAll(text, "  :", "  /")
		if strings.HasPrefix(text, ":") {
			text = "/" + text[1:]
		}
	}
	_, _ = fmt.Fprintln(source, text)
}

// completeArgs offers the candidates name + " " + value that continue line.
func completeArgs(source *chatInputSource, line, name string, values []string) (string, int, bool) {
	matches := make([]string, 0, len(values))
	for _, value := range values {
		candidate := name + " " + value
		if strings.HasPrefix(candidate, line) {
			matches = append(matches, candidate)
		}
	}
	return completeCandidates(source, line, matches)
}

func completeCandidates(source *chatInputSource, line string, matches []string) (string, int, bool) {
	if len(matches) == 0 {
		return "", 0, false
	}
	if len(matches) > 1 {
		// Complete the candidates' longest common prefix first; the next Tab
		// lists them once the prefix cannot be extended.
		if prefix := commonPrefix(matches); len(prefix) > len(line) {
			return prefix, len(prefix), true
		}
		listCandidates(source, matches)
		return line, len(line), true
	}
	return matches[0], len(matches[0]), true
}

// commonPrefix returns the longest prefix shared by all matches (in runes,
// so a multi-byte character is never cut in half).
func commonPrefix(matches []string) string {
	if len(matches) == 0 {
		return ""
	}
	prefix := []rune(matches[0])
	for _, m := range matches[1:] {
		runes := []rune(m)
		n := len(prefix)
		if len(runes) < n {
			n = len(runes)
		}
		i := 0
		for i < n && prefix[i] == runes[i] {
			i++
		}
		prefix = prefix[:i]
	}
	return string(prefix)
}

func completePath(source *chatInputSource, workspace, line, name, arg string) (string, int, bool) {
	base := arg
	prefix := ""
	if i := strings.LastIndexAny(arg, `/\\`); i >= 0 {
		prefix, base = arg[:i+1], arg[i+1:]
	}
	dir := prefix
	if dir == "" {
		dir = "."
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(workspace, dir)
	}
	items, err := os.ReadDir(dir)
	if err != nil {
		return "", 0, false
	}
	var matches []string
	for _, item := range items {
		if item.IsDir() && strings.HasPrefix(item.Name(), base) {
			matches = append(matches, item.Name())
		}
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return "", 0, false
	}
	sep := string(filepath.Separator)
	completedPrefix := prefix
	if !filepath.IsAbs(completedPrefix) {
		completedPrefix = filepath.Join(workspace, completedPrefix)
	}
	if !strings.HasSuffix(completedPrefix, sep) {
		completedPrefix += sep
	}
	if len(matches) > 1 {
		paths := make([]string, len(matches))
		for i, match := range matches {
			paths[i] = completedPrefix + match + sep
		}
		_, _ = fmt.Fprintln(source, strings.Join(paths, "  "))
		return line, len(line), true
	}
	completed := name + " " + completedPrefix + matches[0] + sep
	return completed, len(completed), true
}

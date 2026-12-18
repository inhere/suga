package tools

import "strings"

// toolNameAliases maps tool names models often invent (from other agent
// harnesses) to the suga tool that does the same job. A suggestion is only made
// when the target is among the session's tools; an alias call resolves to the
// target only when the session does not already register the name itself
// (ResolveToolAlias).
var toolNameAliases = map[string][]string{
	"read":          {"file_read"},
	"read_file":     {"file_read"},
	"read_lines":    {"file_read"},
	"view":          {"file_read"},
	"cat":           {"file_read"},
	"write":         {"file_write"},
	"write_file":    {"file_write"},
	"create_file":   {"file_write"},
	"edit":          {"file_edit"},
	"edit_file":     {"file_edit"},
	"str_replace":   {"file_edit"},
	"apply_patch":   {"file_edit"},
	"shell":         {"shell_exec"},
	"bash":          {"shell_exec"},
	"exec":          {"shell_exec"},
	"shell_command": {"shell_exec"},
	"exec_command":  {"shell_exec"},
	"run_command":   {"shell_exec"},
	"powershell":    {"shell_exec"},
	"ls":            {"file_list"},
	"list_dir":      {"file_list"},
	"list_files":    {"file_list"},
	"grep":          {"file_grep"},
	"search":        {"file_grep"},
	"glob":          {"file_find"},
	"find":          {"file_find"},
	"fetch":         {"web_fetch"},
	"webfetch":      {"web_fetch"},
}

// ResolveToolAlias maps a tool name models carry over from other harnesses
// (read, grep, write...) to the suga tool that does the same job, for a call
// the session is about to run. It returns "" when name is not a known alias or
// when the session already registers a tool of that name itself: a real tool
// is never shadowed. The alias is internal, no schema or tool list names it.
// The target itself need not be registered: a canonical target name lets the
// approval layer report its disabled hint instead of a misspelled alias.
func ResolveToolAlias(reg Lookup, name string) string {
	targets := toolNameAliases[strings.ToLower(strings.TrimSpace(name))]
	if len(targets) == 0 || reg == nil {
		return ""
	}
	if _, err := reg.Get(name); err == nil {
		return ""
	}
	return targets[0]
}

// suggestToolName returns the available tool a model most likely meant by an
// unknown name ("" when nothing is close): a known alias first, then the
// "file_" form of the name, then a name at most two edits away.
func suggestToolName(name string, available []string) string {
	have := make(map[string]bool, len(available))
	for _, n := range available {
		have[n] = true
	}
	key := strings.ToLower(strings.TrimSpace(name))
	for _, target := range toolNameAliases[key] {
		if have[target] {
			return target
		}
	}
	if have["file_"+key] {
		return "file_" + key
	}
	best, bestDist := "", 3
	for _, n := range available {
		if d := editDistance(key, n); d < bestDist {
			best, bestDist = n, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance of two short names.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

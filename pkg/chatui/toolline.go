package chatui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/chatui/termtext"
)

const (
	// ResultSummaryLimit caps the one-line tool result summary, in runes.
	ResultSummaryLimit = 100
	// CallArgsLimit caps the tool_call argument text on screen, in runes.
	CallArgsLimit = 120
)

// ToolEvent is the host-neutral description of one tool call or tool result.
// Args is the whole argument map when the host has it (nil: Text is decoded
// instead); Text is the compact JSON of the arguments for a call and the result
// text for a result.
type ToolEvent struct {
	Name    string
	Args    map[string]any
	Text    string
	IsError bool
	// Model is the caller's current model ref. The agent summary shows it in
	// parentheses when the call itself did not name a model.
	Model string
}

// toolFallback is the Chinese text of the tool summaries for a host that injects
// no Translator.
type toolFallback struct{}

func (toolFallback) T(key string, args ...map[string]any) string {
	var a map[string]any
	if len(args) > 0 {
		a = args[0]
	}
	switch key {
	case "status.tool.write_size":
		return fmt.Sprintf("%v (%v 字节, %v 行)", a["path"], a["bytes"], a["lines"])
	case "status.tool.edit_count":
		return fmt.Sprintf("%v (%v 处)", a["path"], a["count"])
	case "status.tool.url_one":
		return fmt.Sprintf("1 个 URL：%v", a["url"])
	case "status.tool.url_many":
		return fmt.Sprintf("%v 个 URL：%v, …", a["count"], a["url"])
	case "status.tool.watch_paths":
		return fmt.Sprintf("watch %v 个路径", a["count"])
	}
	return key
}

// toolText returns t, or the Chinese fallback when no translator was injected.
func toolText(t Translator) Translator {
	if t == nil {
		return toolFallback{}
	}
	return t
}

// ToolCallLine is the one-line display of a tool call: the symbol and the name of
// its family, then the arguments dim. Paths inside workdir are shown relative to
// it; with an empty workdir every path stays as the call wrote it.
func ToolCallLine(t Translator, p *Palette, ev ToolEvent, workdir string) string {
	return formatToolLine(p, ev.Name, toolCallArgsWithModel(t, ev.Name, ev.Text, ev.Args, workdir, ev.Model))
}

// ToolResultLine is the one-line display of a tool result: the ok label (or the
// error line) and the redacted, cut summary of the result text.
func ToolResultLine(t Translator, p *Palette, ev ToolEvent) string {
	summary := TruncateLine(redact.Secrets(ev.Text), ResultSummaryLimit)
	if ev.IsError {
		return p.Paint(p.errInk, strings.TrimRight("  ⎿ error: "+summary, " "))
	}
	// The ok label carries the status color and the summary the terminal's own
	// foreground: a result reads brighter than the arguments above it.
	line := p.Paint(p.ok, "  ⎿ ok:")
	if summary != "" {
		line += " " + p.Paint("", summary)
	}
	return line
}

// formatToolLine is the one-line display of a tool call: the symbol and the name of
// its family, then the arguments dim. chat.colors.style picks how much of the line
// the family color covers (the symbol only, the symbol and the name, the whole
// line).
func formatToolLine(p *Palette, name, args string) string {
	family := ToolFamilyOf(name)
	symbol, ink := FamilySymbols[family], p.FamilyInk(family)
	switch p.style {
	case ColorStyleLine:
		line := symbol + " " + name
		if args != "" {
			line += " " + args
		}
		return p.Paint(ink, line)
	case ColorStyleSymbol:
		line := p.Paint(ink, symbol) + " " + p.PaintDim(name)
		if args != "" {
			line += " " + p.PaintDim(args)
		}
		return line
	}
	line := p.Paint(ink, symbol+" "+name)
	if args != "" {
		line += " " + p.PaintDim(args)
	}
	return line
}

// toolSummaryFunc renders the arguments of one tool call as one readable line,
// without the tool name. An empty result means "show the JSON instead". The
// translator is the chat's own: the few summaries that name a count in words
// say it in the person's language.
type toolSummaryFunc func(t Translator, args map[string]any, workspace string) string

// toolSummaries maps a tool to the one-line summary its call shows. A tool that
// is not listed here (an MCP tool, update_plan whose plan has a display of its
// own), a call whose arguments do not decode and a summary that comes out empty
// all keep the compact JSON of the arguments.
var toolSummaries = map[string]toolSummaryFunc{
	"file_read":        summaryFileRead,
	"file_write":       summaryFileWrite,
	"file_edit":        summaryFileEdit,
	"file_remove":      summaryFileRemove,
	"file_list":        summaryFileList,
	"file_find":        summaryFileFind,
	"file_grep":        summaryFileGrep,
	"file_symbols":     summaryFileSymbols,
	"file_refs":        summaryFileRefs,
	"view_image":       summaryPathOnly,
	"shell_exec":       summaryShell,
	"web_fetch":        summaryURL,
	"web_search":       summaryQuery,
	"session_message":  summarySessionMessage,
	"session_search":   summaryLedger,
	"session_timeline": summaryTimeline,
	"recall":           summaryRecall,
	"skill":            summarySkill,
	"tool_search":      summaryQuery,
	"memory":           summaryMemory,
}

// ToolCallArgs returns what a tool line shows after "▸ <name>": the tool's own
// summary when there is one, the compact JSON of the call arguments otherwise.
// The workspace makes the paths inside it relative, and secrets are redacted
// like everywhere else in chat.
func ToolCallArgs(t Translator, name, text string, full map[string]any, workspace string) string {
	return toolCallArgsWithModel(t, name, text, full, workspace, "")
}

// toolCallArgsWithModel is ToolCallArgs with the caller's current model, shown
// by the agent summary when the call did not name its own model.
func toolCallArgsWithModel(t Translator, name, text string, full map[string]any, workspace, currentModel string) string {
	// The event's whole arguments when it carries them (personal.Event
	// ToolArgs); the cut JSON of Text is only decodable for short calls.
	args, ok := full, full != nil
	if !ok {
		args, ok = toolCallArgMap(text)
	}
	if ok {
		if name == "agent" {
			if line := TruncateLine(redact.Secrets(summaryAgentLine(args, currentModel)), CallArgsLimit); line != "" {
				return line
			}
		} else if summary, found := toolSummaries[name]; found {
			if line := TruncateLine(redact.Secrets(summary(t, args, workspace)), CallArgsLimit); line != "" {
				return line
			}
		}
	}
	return TruncateLine(toolArgsText(text), CallArgsLimit)
}

// toolCallArgMap decodes the compact JSON of a call's arguments. A long call is
// cut where the event carries it (personal toolArgSummaryLimit), so its text is
// no longer one JSON value and the JSON stays on the line.
func toolCallArgMap(text string) (map[string]any, bool) {
	if strings.TrimSpace(text) == "" {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber() // numbers keep their exact form, like toolArgsText
	var args map[string]any
	if err := dec.Decode(&args); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false // more than one value: not the summary this is written for
	}
	return args, true
}

// displayToolPath shows a path of the call relative to the workspace when it is
// inside it, so the tool lines read like the paths of the prompt. A path
// outside it (a read-only dependency root, an added directory) stays absolute,
// and so does a relative one: the model already wrote it the way it wants it.
func displayToolPath(workspace, p string) string {
	p = strings.TrimSpace(p)
	if workspace == "" || p == "" || !filepath.IsAbs(p) {
		return p
	}
	rel, err := filepath.Rel(workspace, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p
	}
	return filepath.ToSlash(rel)
}

// firstLine keeps the first line of an argument and marks that more followed:
// a shell command or a message is often written over several lines, and the
// tool line stays one line.
func firstLine(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	i := strings.IndexByte(s, '\n')
	if i < 0 {
		return s
	}
	first, rest := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
	if rest != "" {
		return first + " …"
	}
	return first
}

// argText reads a string argument ("path", "command", ...).
func argText(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return strings.TrimSpace(s)
}

// argList reads a list argument: an array, or the JSON text of one, which some
// callers and models send instead (file_read paths, file_grep glob).
func argList(args map[string]any, key string) []string {
	switch v := args[key].(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		return v
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		if !strings.HasPrefix(s, "[") {
			return []string{s}
		}
		var list []string
		if err := json.Unmarshal([]byte(s), &list); err != nil {
			return nil
		}
		return list
	}
	return nil
}

// argInt reads an integer argument. Decoded JSON numbers are json.Number here
// (decoder.UseNumber), so the digits survive as written; a float64 or int is
// accepted for callers that built the map themselves.
func argInt(args map[string]any, key string) (int, bool) {
	switch v := args[key].(type) {
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	case float64:
		return int(v), true
	case int:
		return v, true
	}
	return 0, false
}

// argFlag reads a boolean argument.
func argFlag(args map[string]any, key string) bool {
	v, _ := args[key].(bool)
	return v
}

// summaryFileRead: the paths, and the line window asked for a single one
// (offset/limit), the way the tool's own schema names them.
func summaryFileRead(_ Translator, args map[string]any, workspace string) string {
	if paths := argList(args, "paths"); len(paths) > 0 {
		out := make([]string, 0, len(paths))
		for _, p := range paths {
			out = append(out, displayToolPath(workspace, p))
		}
		return strings.Join(out, ", ")
	}
	p := argText(args, "path")
	if p == "" {
		return ""
	}
	line := displayToolPath(workspace, p)
	offset, hasOffset := argInt(args, "offset")
	limit, hasLimit := argInt(args, "limit")
	if !hasOffset && !hasLimit {
		return line
	}
	start := 1
	if hasOffset && offset > 0 {
		start = offset
	}
	if hasLimit && limit > 0 {
		return fmt.Sprintf("%s:%d-%d", line, start, start+limit-1)
	}
	return fmt.Sprintf("%s:%d-", line, start)
}

// summaryFileWrite: the path and how much content is written, so a long write
// says something about its size without printing it.
func summaryFileWrite(t Translator, args map[string]any, workspace string) string {
	p := displayToolPath(workspace, argText(args, "path"))
	if p == "" {
		return ""
	}
	content, _ := args["content"].(string)
	lines := 0
	if content != "" {
		lines = strings.Count(content, "\n") + 1
	}
	return toolText(t).T("status.tool.write_size", map[string]any{"path": p, "bytes": len(content), "lines": lines})
}

// summaryFileEdit: the path and how many replacements the call applies.
func summaryFileEdit(t Translator, args map[string]any, workspace string) string {
	p := displayToolPath(workspace, argText(args, "path"))
	if p == "" {
		return ""
	}
	n := 0
	if edits, ok := args["edits"].([]any); ok {
		n = len(edits)
	}
	if n == 0 && argText(args, "old_string") != "" {
		n = 1
	}
	if n == 0 {
		return ""
	}
	return toolText(t).T("status.tool.edit_count", map[string]any{"path": p, "count": n})
}

// summaryFileRemove: the path going to the trash.
func summaryFileRemove(_ Translator, args map[string]any, workspace string) string {
	return displayToolPath(workspace, argText(args, "path"))
}

// summaryFileList: the directory and the depth when more than one level is
// listed.
func summaryFileList(_ Translator, args map[string]any, workspace string) string {
	dir := displayToolPath(workspace, argText(args, "dir"))
	if dir == "" {
		dir = "."
	}
	if depth, ok := argInt(args, "depth"); ok && depth > 1 {
		dir += fmt.Sprintf(" (depth %d)", depth)
	}
	return dir
}

// summaryFileFind: the glob and where it searches.
func summaryFileFind(_ Translator, args map[string]any, workspace string) string {
	pattern := argText(args, "pattern")
	if pattern == "" {
		return ""
	}
	if p := displayToolPath(workspace, argText(args, "path")); p != "" && p != "." {
		return pattern + " in " + p
	}
	return pattern
}

// summaryFileGrep: the pattern in quotes with the path and globs it is limited
// to, the parts a person checks before the result arrives.
func summaryFileGrep(_ Translator, args map[string]any, workspace string) string {
	pattern := argText(args, "pattern")
	if pattern == "" {
		return ""
	}
	parts := []string{strconv.Quote(pattern)}
	if p := displayToolPath(workspace, argText(args, "path")); p != "" && p != "." {
		parts = append(parts, p)
	}
	if globs := argList(args, "glob"); len(globs) > 0 {
		parts = append(parts, strings.Join(globs, " "))
	}
	return strings.Join(parts, " ")
}

// summaryFileSymbols: the name filter, else the path it lists.
func summaryFileSymbols(_ Translator, args map[string]any, workspace string) string {
	name := argText(args, "name")
	p := displayToolPath(workspace, argText(args, "path"))
	if name == "" {
		return p
	}
	if p != "" && p != "." {
		return name + " in " + p
	}
	return name
}

// summaryFileRefs: the identifier and where it is searched.
func summaryFileRefs(_ Translator, args map[string]any, workspace string) string {
	name := argText(args, "name")
	if name == "" {
		return displayToolPath(workspace, argText(args, "path"))
	}
	if p := displayToolPath(workspace, argText(args, "path")); p != "" && p != "." {
		return name + " " + p
	}
	return name
}

// summaryPathOnly: the path of a single-path read (view_image).
func summaryPathOnly(_ Translator, args map[string]any, workspace string) string {
	return displayToolPath(workspace, argText(args, "path"))
}

// summaryURL: the URL of a fetch, or the URL count of a urls fetch plus the
// first one (the whole list would not fit on the line).
func summaryURL(t Translator, args map[string]any, _ string) string {
	if urls := argList(args, "urls"); len(urls) == 1 {
		return toolText(t).T("status.tool.url_one", map[string]any{"url": urls[0]})
	} else if len(urls) > 1 {
		return toolText(t).T("status.tool.url_many", map[string]any{"count": len(urls), "url": urls[0]})
	}
	return argText(args, "url")
}

// summaryQuery: the query words of a search (web_search, tool_search).
func summaryQuery(_ Translator, args map[string]any, _ string) string {
	return argText(args, "query")
}

// summaryShell: the command itself, first line only, with the timeout or the
// background/watch mode it was given as a short note.
func summaryShell(t Translator, args map[string]any, _ string) string {
	command := firstLine(argText(args, "command"))
	if command == "" {
		return ""
	}
	notes := make([]string, 0, 3)
	if timeout, ok := argInt(args, "timeout"); ok && timeout > 0 {
		notes = append(notes, fmt.Sprintf("timeout %ds", timeout))
	}
	if argFlag(args, "background") {
		notes = append(notes, "background")
	}
	if every, ok := argInt(args, "every"); ok && every > 0 {
		notes = append(notes, fmt.Sprintf("every %ds", every))
	}
	if watches := argList(args, "watch_paths"); len(watches) > 0 {
		notes = append(notes, toolText(t).T("status.tool.watch_paths", map[string]any{"count": len(watches)}))
	}
	if len(notes) == 0 {
		return command
	}
	return command + " (" + strings.Join(notes, ", ") + ")"
}

// summaryAgentLine is the sub-agent call line: type, task label (the prompt's
// first line when the call carries no label), then the notes in parentheses
// (background and the model the call uses).
func summaryAgentLine(args map[string]any, currentModel string) string {
	kind := argText(args, "type")
	if kind == "" {
		kind = "explore"
	}
	task := argText(args, "description")
	if task == "" {
		task = firstLine(argText(args, "prompt"))
	}
	line := kind
	if task != "" {
		line += " " + task
	}
	notes := make([]string, 0, 2)
	if argFlag(args, "background") {
		notes = append(notes, "background")
	}
	model := argText(args, "model")
	if model == "" {
		model = currentModel
	}
	if model != "" {
		notes = append(notes, "model="+model)
	}
	if len(notes) > 0 {
		line += " (" + strings.Join(notes, ", ") + ")"
	}
	return line
}

// summarySessionMessage: "list", or the target and the first line of the text
// sent to it.
func summarySessionMessage(_ Translator, args map[string]any, _ string) string {
	action := argText(args, "action")
	if action == "" || action == "list" {
		return "list"
	}
	to, text := argText(args, "to"), firstLine(argText(args, "text"))
	switch {
	case to != "" && text != "":
		return fmt.Sprintf("→ %s %q", to, text)
	case to != "":
		return "→ " + to
	case text != "":
		return action + " " + strconv.Quote(text)
	}
	return action
}

// summaryLedger: the ledger query, or the ref it searches inside (session_search).
func summaryLedger(_ Translator, args map[string]any, _ string) string {
	if q := argText(args, "query"); q != "" {
		return q
	}
	return argText(args, "ref")
}

// summaryTimeline: the node kinds session_timeline is restricted to; empty (the
// whole timeline) when there is no kinds argument.
func summaryTimeline(_ Translator, args map[string]any, _ string) string {
	list, _ := args["kinds"].([]any)
	kinds := make([]string, 0, len(list))
	for _, item := range list {
		if kind, ok := item.(string); ok && kind != "" {
			kinds = append(kinds, kind)
		}
	}
	return strings.Join(kinds, ",")
}

// summaryRecall: the ref whose messages or output lines it reads.
func summaryRecall(_ Translator, args map[string]any, _ string) string {
	return argText(args, "ref")
}

// summarySkill: the skill name, or the query that searches skills.
func summarySkill(_ Translator, args map[string]any, _ string) string {
	if name := argText(args, "name"); name != "" {
		if file := argText(args, "file"); file != "" {
			return name + " " + file
		}
		return name
	}
	if query := argText(args, "query"); query != "" {
		return "query " + strconv.Quote(query)
	}
	return ""
}

// summaryMemory: the action and the title, query or id it works on.
func summaryMemory(_ Translator, args map[string]any, _ string) string {
	action := argText(args, "action")
	label := argText(args, "title")
	if label == "" {
		label = argText(args, "query")
	}
	if label == "" {
		label = argText(args, "id")
	}
	switch {
	case action != "" && label != "":
		return action + " " + label
	case action != "":
		return action
	}
	return label
}

// TruncateLine collapses whitespace (one display line), removes terminal controls, and cuts to limit runes.
func TruncateLine(s string, limit int) string {
	s = strings.Join(strings.Fields(termtext.Clean(s)), " ")
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit-1]) + "…"
}

// toolArgsText makes the arguments of a tool call (event.Text, the compact JSON
// of personal.toolArgSummary) readable. encoding/json escapes <, > and & as
// \u003c, \u003e and \u0026 for HTML, which turns the command of a shell call
// such as `gofer ready 2>&1 | grep x` into unreadable escapes on the tool line:
// decode the text and encode it again with HTML escaping off. Numbers keep their
// exact form (decoder.UseNumber) and the keys keep the order the summary has
// (both encode a map by sorted key). Anything that is not JSON is shown as it is.
// Only the display changes; the events, the transcript and stream-json keep the
// escaped text.
func toolArgsText(text string) string {
	if text == "" {
		return ""
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return text
	}
	if _, err := dec.Token(); err != io.EOF {
		return text // more than one value: not the summary this is written for
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return text
	}
	// Encoder.Encode ends every value with a newline; the tool line is one line.
	return strings.TrimSuffix(buf.String(), "\n")
}

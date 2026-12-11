package chat

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gookit/color"
	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

const diffCmd = ":diff"

const (
	diffNoneHintKey     = "cmd.diff.none"
	diffDisabledHintKey = "cmd.diff.disabled"
	defaultDiffLines    = 20
)

func isDiffCommand(line string) bool { return line == diffCmd || strings.HasPrefix(line, diffCmd+" ") }

func diffIndex(arg string) (int, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return 0, true
	}
	n, err := strconv.Atoi(arg)
	return n, err == nil && n >= 1
}

// buildDiffLines prepares the bounded preview used below tool results and approvals.
func buildDiffLines(tr i18n.Translator, change *diffview.Change, limit, index int) []LayoutLine {
	if change == nil || change.Rel == "" {
		return nil
	}
	number := ""
	rel := diffPathText(change.Rel)
	if index > 0 {
		number = fmt.Sprintf("#%d ", index)
	}
	if change.Tool == diffview.ToolRemove {
		head := tr.T("cmd.diff.removed", map[string]any{"number": number, "path": rel, "lines": change.RemovedLines})
		return []LayoutLine{{Text: "  " + head, Color: color.Gray}}
	}
	body := change.Lines()
	if change.NewFile() {
		empty := ""
		body = (&diffview.Change{Old: &empty, New: change.New}).Lines()
	}
	adds, dels := diffCounts(body)
	head := "  " + tr.T("cmd.diff.head", map[string]any{"number": number, "path": rel, "adds": adds, "dels": dels})
	if change.NewFile() {
		head = "  " + tr.T("cmd.diff.new_file", map[string]any{"number": number, "path": rel, "lines": adds})
	}
	shown, omitted := body, 0
	bodyLimit := limit
	if change.NewFile() && bodyLimit > 0 {
		bodyLimit++
	}
	if bodyLimit > 0 && len(body) > bodyLimit {
		shown, omitted = body[:bodyLimit], len(body)-bodyLimit
	}
	lines := make([]LayoutLine, 0, len(shown)+2)
	lines = append(lines, LayoutLine{Text: head, Color: color.Gray})
	width := diffNumberWidth(shown)
	if change.NewFile() {
		width = 1
	}
	for _, line := range shown {
		lines = append(lines, diffPaintLine(line, width))
	}
	if omitted > 0 {
		lines = append(lines, LayoutLine{Text: "  " + tr.T("cmd.diff.omitted", map[string]any{"count": omitted, "command": displayCmd(diffCmd)}), Color: color.Gray})
	}
	return lines
}

// diffPaintLine keeps the sign separate from the aligned line-number column.
func diffPaintLine(line diffview.Line, width int) LayoutLine {
	text := termtext.Clean(line.Text)
	if line.Kind == diffview.Hunk {
		return LayoutLine{Text: "  " + text, Color: color.Gray}
	}
	if line.Kind == diffview.Context {
		return LayoutLine{Text: fmt.Sprintf("  %*s%d %s", width, "", line.Number(), text), Color: color.Gray}
	}
	sign, paint := "", color.Gray
	if line.Kind == diffview.Add {
		sign, paint = "+", color.Green
	}
	if line.Kind == diffview.Del {
		sign, paint = "-", color.Red
	}
	return LayoutLine{Text: fmt.Sprintf("  %s %*d %s", sign, width, line.Number(), text), Color: paint}
}

func diffPathText(path string) string { return strings.Join(strings.Fields(termtext.Clean(path)), " ") }

func diffNumberWidth(lines []diffview.Line) int {
	width := 2
	for _, line := range lines {
		if line.Kind != diffview.Hunk {
			if n := len(strconv.Itoa(line.Number())); n > width {
				width = n
			}
		}
	}
	return width
}

func diffCounts(lines []diffview.Line) (adds, dels int) {
	for _, line := range lines {
		if line.Kind == diffview.Add {
			adds++
		}
		if line.Kind == diffview.Del {
			dels++
		}
	}
	return
}

func (r *Renderer) diffLimit() int {
	if r.opts.DiffLines > 0 {
		return r.opts.DiffLines
	}
	return defaultDiffLines
}
func (r *Renderer) noteToolCall(change *diffview.Change) { r.pending = change }

func (r *Renderer) showToolResult(change *diffview.Change, tool string) {
	if !r.diffOn() || change == nil || change.Tool != tool {
		return
	}
	r.addChange(change, changeSource{})
	printLayout(r.opts.Out, r.opts.Color, buildDiffLines(r.tr(), change, r.diffLimit(), 0))
}

// addChange remembers one entry of this session's :diff list, with where it came
// from. ShowDiff reads the list while a background worker's goroutine may append
// to it, so both take changesMu.
func (r *Renderer) addChange(change *diffview.Change, source changeSource) {
	r.changesMu.Lock()
	defer r.changesMu.Unlock()
	r.changes = append(r.changes, change)
	r.changeSources = append(r.changeSources, source)
}

// noteWorkerChange records what a writable sub-agent changed. personal sends the
// event only after the tool_result of the call said ok, so a failed write never
// reaches the :diff list (V6); the worker's description names the source.
func (r *Renderer) noteWorkerChange(event personal.Event) {
	if !r.diffOn() || event.Change == nil || event.Change.Rel == "" {
		return
	}
	r.addChange(event.Change, changeSource{worker: cleanText(event.Agent)})
}

// noteTaskFiles adds one entry for the files a background worker wrote, read from
// the "files" label of its task when that task ended (V6): the calls of a
// background worker run on another goroutine, so chat has their paths and not
// their diffs. Each task is listed once.
func (r *Renderer) noteTaskFiles(info tasks.Info) {
	if !r.diffOn() {
		return
	}
	files := taskFilesLabel(info)
	if len(files) == 0 {
		return
	}
	r.changesMu.Lock()
	defer r.changesMu.Unlock()
	if r.taskFiles[info.ID] {
		return
	}
	if r.taskFiles == nil {
		r.taskFiles = map[string]bool{}
	}
	r.taskFiles[info.ID] = true
	r.changes = append(r.changes, nil) // a file list has no diff of its own
	r.changeSources = append(r.changeSources, changeSource{worker: taskWorkerName(info), files: files})
}

// ApprovalDiff returns the pending file change before the approval question.
func (r *Renderer) ApprovalDiff(qTool string) string {
	if !r.diffOn() || r.pending == nil || r.pending.Tool != qTool {
		return ""
	}
	var b strings.Builder
	for _, line := range buildDiffLines(r.tr(), r.pending, r.diffLimit(), 0) {
		b.WriteString(line.Paint(r.opts.Color))
		b.WriteByte('\n')
	}
	return b.String()
}

// ShowDiff prints a remembered change in full; :diff N selects the Nth change.
func (r *Renderer) ShowDiff(arg string) {
	if !r.diffOn() {
		r.Hint(r.tr().T(diffDisabledHintKey))
		return
	}
	index, ok := diffIndex(arg)
	if !ok {
		r.Hint(commandUsageText(r.tr(), diffCmd))
		return
	}
	changes, sources := r.snapshotChanges()
	if len(changes) == 0 {
		r.Hint(r.tr().T(diffNoneHintKey))
		return
	}
	if index == 0 {
		index = len(changes)
	}
	if index > len(changes) {
		r.Hint(r.tr().T("cmd.diff.count", map[string]any{"count": len(changes)}))
		return
	}
	r.stopThinking()
	source := changeSource{}
	if index-1 < len(sources) {
		source = sources[index-1]
	}
	if len(source.files) > 0 {
		// A background worker's entry: chat never saw its calls, only the paths its
		// task reported when it ended (V6).
		printLayout(r.opts.Out, r.opts.Color, buildTaskFilesLines(r.tr(), source, index))
		return
	}
	change := changes[index-1]
	if change == nil {
		r.Hint(r.tr().T(diffNoneHintKey))
		return
	}
	lines := buildDiffLines(r.tr(), change, 0, index)
	if source.worker != "" {
		// The head line names the worker that made the change (design D6).
		lines = append([]LayoutLine{buildWorkerChangeHead(r.tr(), source.worker)}, lines...)
	}
	printLayout(r.opts.Out, r.opts.Color, lines)
}

// snapshotChanges copies the :diff list and its sources under the lock, so the
// rendering below works on a stable pair.
func (r *Renderer) snapshotChanges() ([]*diffview.Change, []changeSource) {
	r.changesMu.Lock()
	defer r.changesMu.Unlock()
	return append([]*diffview.Change(nil), r.changes...), append([]changeSource(nil), r.changeSources...)
}

func (r *Renderer) diffOn() bool { return r.opts.Diff }

// buildWorkerChangeHead is the line above a change a worker made: the source
// marker of design D6, "[worker: <description>]".
func buildWorkerChangeHead(tr i18n.Translator, worker string) LayoutLine {
	return LayoutLine{Text: "  " + tr.T("cmd.diff.worker", map[string]any{"worker": worker}), Color: color.Gray}
}

// buildTaskFilesLines is the :diff entry of a background worker that ended: its
// files only, since its diffs were computed on its own goroutine (V6).
func buildTaskFilesLines(tr i18n.Translator, source changeSource, index int) []LayoutLine {
	head := tr.T("cmd.diff.worker_files", map[string]any{
		"number": fmt.Sprintf("#%d ", index), "worker": source.worker, "count": len(source.files),
	})
	lines := make([]LayoutLine, 0, len(source.files)+1)
	lines = append(lines, LayoutLine{Text: "  " + head, Color: color.Gray})
	for _, file := range source.files {
		lines = append(lines, LayoutLine{Text: "  " + diffPathText(file), Color: color.Gray})
	}
	return lines
}

// taskFilesLabel reads the files a worker's task recorded at its end: the "files"
// label holds a JSON array (native.endWorkerReport). An unreadable label lists
// nothing.
func taskFilesLabel(info tasks.Info) []string {
	raw := info.Labels["files"]
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var files []string
	if err := json.Unmarshal([]byte(raw), &files); err != nil {
		return nil
	}
	out := make([]string, 0, len(files))
	for _, file := range files {
		if file = strings.TrimSpace(file); file != "" {
			out = append(out, file)
		}
	}
	return out
}

// taskWorkerName is how a background worker's task is named in :diff: its cwd
// when the task recorded one, else the agent name of its summary.
func taskWorkerName(info tasks.Info) string {
	if cwd := cleanText(info.Labels["cwd"]); cwd != "" {
		return cwd
	}
	return cleanText(strings.TrimPrefix(info.Summary, "agent: "))
}

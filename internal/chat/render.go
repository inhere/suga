package chat

import (
	"fmt"
	"github.com/inhere/suga/internal/i18n"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gookit/cliui/show/symbols"
	"github.com/gookit/color"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/internal/output"
	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/chatui"
	"github.com/inhere/suga/pkg/chatui/lineedit"
	"golang.org/x/term"
)

const (
	// resultSummaryLimit caps the one-line tool result summary, in runes.
	resultSummaryLimit = chatui.ResultSummaryLimit
	// callArgsLimit caps the tool_call argument text on screen, in runes.
	callArgsLimit = chatui.CallArgsLimit

	promptText = "❯ "

	// replyTailLines caps how much of a continued session's last reply chat shows
	// above the first prompt: the tail is what the person goes on from, and the
	// whole text stays readable with `suga inspect trace`.
	replyTailLines = 100
)

// rendererOptions configures a Renderer. Color switches ANSI styling for Out
// and ErrColor for Err; both false yields plain text (symbols stay).
type rendererOptions struct {
	Out, Err io.Writer
	// Translator renders the human-facing text; nil uses the Chinese fallback
	// (see trOf in i18n.go).
	Translator      i18n.Translator
	Color, ErrColor bool
	// Provider and Model label the per-turn status line; either may be empty.
	Provider, Model string
	// Thinking and ContextWindow follow the model in the banner when set.
	Thinking      string
	ContextWindow int
	// SessionName is the session's short name ("<workspace directory>-k7"); the
	// banner shows it and it is the address `suga send --session <name>` accepts.
	// It is set after the local session socket is registered, so it stays empty
	// when registration failed.
	SessionName string
	// WriteTools selects the banner's tool line (write and shell on or off).
	WriteTools bool
	// ApprovalMode is the start-up tier the banner names ("" adds no line).
	ApprovalMode string
	// ProtectedChange is what the protected settings of the config file changed
	// to since the user last confirmed them (empty: nothing changed, no line) and
	// ProtectedPath the file the notice names.
	ProtectedChange appconfig.ProtectedChange
	ProtectedPath   string
	// Workspace is the root the file tools work in: the tool lines show a path
	// inside it relative to it (empty: every path as the call wrote it).
	Workspace string
	// JudgedMemory reports whether a memory add was written on the decision
	// model's approval (session, scope kind, id); the end-of-turn line then says
	// so. nil: no distinction.
	JudgedMemory func(session, scope, id string) bool
	// Markdown renders the model's text as terminal markdown (config
	// chat.markdown); it only applies to a colored terminal.
	Markdown bool
	// Diff shows what a file tool call changed (config chat.diff, on by default):
	// the unified diff under the tool result, the pending one before an approval
	// question, and the :diff command. DiffLines caps how many lines one preview
	// shows (chat.diff_lines, default 20); :diff shows the whole change. The
	// change itself arrives with the tool_call event (personal.Config.DiffPreview).
	Diff      bool
	DiffLines int
	// CodeHighlight colors a fenced code block by the language of its fence
	// (config chat.code_highlight, on by default), CodeMaxLines folds a block after
	// that many lines (chat.code_max_lines, default 40; 0 folds nothing), naming
	// :code for the rest. Both need the markdown rendering and a colored terminal.
	// Theme is the palette the markdown elements are painted with (chat.theme,
	// "dark" or "light" as resolved; empty keeps the dark default).
	CodeHighlight bool
	CodeMaxLines  int
	Theme         string
	// Palette is the resolved chat.colors styling of the tool lines, the results,
	// the plans and the dim notices (nil: the dark defaults, which is what tests and
	// a plain renderer get). chat.Run resolves it once from Theme and chat.colors,
	// so a bad key or color stops chat before its first line.
	Palette *palette
	// InputLineUp is true while chat keeps its input line on screen for the whole
	// turn running (chat.steering with a terminal). The output then works around
	// that line (r3 M1): the streamed text leaves only complete lines - the line
	// editor repaints its line after every write, so a partial one would stay next
	// to it - and the waiting line becomes a status line above that input line
	// (Status), which the line editor keeps clear of every write of its own.
	InputLineUp bool
	// Status is where that status line goes (the input source); nil while chat keeps
	// no input line on screen.
	Status chatui.StatusSetter
	// Spinner shows the "思考中…" waiting line while the model is asked for its
	// next message (config chat.spinner, on by default). Like Markdown it needs
	// a colored terminal: a pipe, a redirected output or NO_COLOR keeps it off.
	Spinner bool
	// AgentProgress controls sub-agent tool-call display: summary, full or off.
	AgentProgress string
	// AgentTasks returns the session's background tasks. The status line counts a
	// running background agent by its task there, so a task that ended, failed or
	// was killed stops being counted whether or not its notice reached the model
	// (nil: a background agent is not shown, nothing could tell that it ended).
	AgentTasks func() []tasks.Info
	// StatusMetrics adds the compact background-task line under the end-of-turn status
	// line. Context and cache percentages are already part of the primary line.
	StatusMetrics bool
	// ThinkingPreview shows the newest part of the thinking text on the waiting
	// line (config chat.thinking_preview); off keeps only the token count.
	ThinkingPreview bool
	// FoldThreshold returns the input size (tokens) at which the context is folded
	// (nil or 0: the headroom item stays out of the metrics line).
	FoldThreshold func() int
	// now supplies the local wall clock of the end-of-turn time on the status
	// line (nil: time.Now). Tests inject a fixed clock.
	now func() time.Time
	// HighlightInput paints the messages that come from elsewhere (External) on a
	// background of their own (config chat.highlight_input); the input source
	// paints the line the person submitted with the same switch. Like Markdown it
	// needs a colored terminal.
	HighlightInput bool
	// HighlightWidth returns the column count a highlighted line is filled to, so
	// its background reaches the end of the terminal row (nil, 0 or no terminal:
	// the line's own text only). A func, not a number: the window may be resized
	// while chat runs.
	HighlightWidth func() int
	// spinnerNow and spinnerTicks drive that waiting line in tests (nil: the
	// real clock and a time.Ticker).
	spinnerNow   func() time.Time
	spinnerTicks func(time.Duration) (<-chan time.Time, func())
}

// Renderer owns all terminal output of one chat: prompt, streamed model text,
// tool lines, diff previews, plans, errors and the per-turn status line.
type Renderer struct {
	opts rendererOptions
	pal  *palette
	live *chatui.LiveText
	// spin is the waiting line between a model request and its first output.
	spin *chatui.Spinner
	// memory collects this turn's successful memory writes, shown with the
	// status line ("已记住：...").
	memory []string
	// changes are the file changes this chat showed, in order, numbered from 1:
	// the :diff command shows one of them again in full (diff.go).
	changes []*diffview.Change
	// changeSources runs parallel to changes: where a change came from - a worker
	// that made it, or the files a background task reported when it ended (design
	// D6/V6). A zero entry is a change of this session's own turn.
	changeSources []changeSource
	// taskFiles records the background tasks whose written files already joined the
	// :diff list, so an ended task is not listed twice.
	taskFiles map[string]bool
	// pending is the change the running tool call announced (its tool_call event
	// arrived, its result not yet): the approval question shows it and the result
	// prints it.
	pending *diffview.Change
	// budget is the latest budget snapshot received during this turn.
	budget *personal.BudgetSnapshot
	// streamedOutputTokens is the live output estimate shown by the waiting spinner.
	streamedOutputTokens int
	// thinking is the newest part of the thinking text shown on the waiting line
	// (render_thinking.go); it never reaches the scrollback.
	thinking thinkingTail
	// budgetNoticed prevents repeated threshold reminders within one turn.
	budgetNoticed bool
	// agentProgress tracks the running agent tool calls of this chat by call ID
	// (the state carries the description for display). It deliberately lives on
	// the renderer, not in the event stream, so concurrent children cannot share
	// counts.
	agentProgress map[string]*agentProgressState
	// agentDone records the background task ids whose completion line was printed,
	// so the immediate task notice and the later notice consumption print once.
	agentDone map[string]bool
	// agentMu guards agentProgress: a background sub-agent reports on the
	// goroutine of the turn that started it while chat's own main loop (:tasks -k,
	// a task notice) reads and ends entries.
	agentMu sync.Mutex
	// changesMu guards changes, changeSources and taskFiles: a background worker's
	// change reaches the renderer while the person may already run :diff.
	changesMu sync.Mutex
}

// agentProgressState is one running agent tool call: the call ID is the key and
// the description only labels it. A foreground entry ends with its tool result
// (a failed or cancelled run leaves no summary) or, at the latest, with the
// turn; a background one lives while its task in the tasks manager runs.
type agentProgressState struct {
	description string
	// agent is the name of the agent definition the call dispatched (empty: the
	// call named none); the status line shows it after the description.
	agent      string
	calls      int
	started    time.Time
	background bool
	// taskID is the background task the call started (empty: a foreground call
	// or one whose result never arrived).
	taskID string
}

// changeSource is where one entry of the :diff list came from. worker is the
// description of the writable sub-agent that wrote the files; files is the list
// a background task reported when it ended, whose tool calls happened in another
// goroutine and are gone by then (V6: such an entry only lists the files).
type changeSource struct {
	worker string
	files  []string
}

// newRenderer returns a renderer that shows no waiting line yet: the first turn
// starts it (chat prints the banner before that).
func newRenderer(opts rendererOptions) *Renderer {
	if opts.Palette == nil {
		// The defaults: no configured key can fail, so the error is unreachable.
		opts.Palette, _ = chatui.NewPalette("", nil)
	}
	r := &Renderer{opts: opts, pal: opts.Palette.WithColor(opts.Color), agentProgress: make(map[string]*agentProgressState), agentDone: make(map[string]bool)}
	r.spin = chatui.NewSpinner(chatui.SpinnerConfig{
		Enabled:    opts.Spinner && opts.Color,
		Out:        opts.Out,
		Status:     opts.Status,
		Paint:      r.paintDim,
		Speed:      spinnerSpeed,
		Now:        opts.spinnerNow,
		Ticks:      opts.spinnerTicks,
		Translator: opts.Translator,
		TailWidth:  r.highlightWidth,
	})
	r.resetLive()
	return r
}

// localNow is the wall clock of the renderer: the injected one in tests, the
// real local time otherwise.
func (r *Renderer) localNow() time.Time {
	if r.opts.now != nil {
		return r.opts.now()
	}
	return time.Now()
}

// paintDim dims a line (the arguments and the notices around a tool call) on a
// colored terminal.
func (r *Renderer) paintDim(s string) string { return r.ink(r.pal.DimInk(), s) }

// ink paints s with one resolved chat.colors style (an SGR prefix, "" for the
// terminal's default foreground). Like the paint() above it writes no SGR when the
// color library is off for this process (NO_COLOR, a terminal without colors, a
// test that pins plain text).
func (r *Renderer) ink(sgr, s string) string {
	// Clean external text before adding our own SGR style, so plain and colored output are safe.
	s = termtext.Clean(s)
	if !r.opts.Color || sgr == "" || !color.Enable || !color.SupportColor() {
		return s
	}
	return r.pal.Paint(sgr, s)
}

// colorEnabledFor reports whether w is a terminal and NO_COLOR is not set.
func colorEnabledFor(w io.Writer) bool {
	file, ok := w.(*os.File)
	return colorEnabled(ok && term.IsTerminal(int(file.Fd())))
}

// colorEnabled applies the NO_COLOR convention (any non-empty value disables).
func colorEnabled(isTTY bool) bool {
	if v, ok := os.LookupEnv("NO_COLOR"); ok && v != "" {
		return false
	}
	return isTTY
}

func (r *Renderer) paint(c color.Color, s string) string {
	// Clean external text before adding our own SGR style, so plain and colored output are safe.
	s = termtext.Clean(s)
	if !r.opts.Color {
		return s
	}
	return c.Text(s)
}

// Prompt returns the input prompt; waiting marks a pending external reply.
func (r *Renderer) Prompt(waiting bool) string {
	if waiting {
		return r.paint(color.Cyan, r.tr().T("approval.render.prompt.waiting")+" ")
	}
	return r.paint(color.Cyan, promptText)
}

// BeginTurn resets the per-turn text streaming state and starts the waiting
// line: the model was just asked for a new message.
func (r *Renderer) BeginTurn() {
	r.stopThinking() // nothing of the previous turn may linger on the line
	r.resetLive()
	r.budget = nil
	r.budgetNoticed = false
	r.startThinking()
}

// resetLive resets the per-turn text streaming state.
func (r *Renderer) resetLive() {
	r.live = chatui.NewPrefixedLiveText(r.opts.Out, r.answerPrefix())
	// The renderer's own lines (the retry notice, the folded-code line) use the
	// language chat was started with.
	r.live.SetTranslator(r.tr())
	// Whole lines first: the markdown renderer is built knowing whether it prints the
	// message prefix itself.
	r.live.SetWholeLines(r.opts.InputLineUp)
	// Markdown needs a terminal: Color is exactly "a terminal without NO_COLOR",
	// so a pipe, a redirected output or NO_COLOR keeps the raw text.
	if r.opts.Markdown && r.opts.Color {
		r.live.SetMarkdown(true)
		// The palette the elements are painted with (chat.theme, resolved to dark
		// or light before chat starts).
		r.live.SetMarkdownTheme(r.opts.Theme)
		// Code highlighting and folding, and the terminal width a table must fit
		// in (:code, mdcode.go, mdtable.go).
		r.live.SetCode(r.opts.CodeHighlight, r.opts.CodeMaxLines, r.highlightWidth())
	}
	r.memory = nil
	r.streamedOutputTokens = 0
	r.thinking.reset()
}

// startThinking shows the waiting state: the model is working on its next
// message. A no-op while the spinner is off (chat.spinner: false or no colored
// terminal) or the line is already shown.
func (r *Renderer) startThinking() {
	// The status row and the standalone spinner share one label, so summaries
	// stay in the existing waiting indicator rather than adding another painter.
	r.spin.SetLabel(r.agentStatusLabel())
	r.spin.Start()
}

func (r *Renderer) toolRunning(name string) {
	if !r.statusLine() {
		r.spin.Stop()
		return
	}
	r.spin.SetToolLabel(chatui.ToolLabel(r.tr(), name))
}

// currentModelRef is the model this chat currently uses (<provider>/<model>),
// shown by the agent tool line when the call did not name its own model.
func (r *Renderer) currentModelRef() string {
	if r.opts.Provider != "" && r.opts.Model != "" {
		return r.opts.Provider + "/" + r.opts.Model
	}
	return r.opts.Model
}

// toolCallArgs is the package's toolCallArgs (tool_summary.go) with the path
// handling of this chat: paths inside the workspace are shown relative to it.
func (r *Renderer) toolCallArgs(name, text string, full map[string]any) string {
	return toolCallArgs(r.tr(), name, text, full, r.opts.Workspace)
}

// stopThinking clears the renderer's own waiting line before a write of this
// renderer, so a frame can never mix into a tool line, a line of the turn's
// status, an answer or a prompt. With the status line above the input line there
// is nothing to do: the line editor keeps that row clear of every write by
// itself, so it stays up for the whole turn (its end takes it down: endThinking).
func (r *Renderer) stopThinking() {
	if r.statusLine() {
		return
	}
	r.spin.Stop()
}

// endThinking ends the turn's waiting state for good: the line of its own is
// erased, and the status line above the input line goes away.
func (r *Renderer) endThinking() {
	r.thinking.reset()
	r.spin.Stop()
}

// suspendStatus takes the status line off screen while another part of chat owns
// the input line (an approval question asks on it) and resumeStatus brings it
// back with what the turn is waiting for. Both are no-ops without a status line.
func (r *Renderer) suspendStatus() { r.spin.Suspend() }
func (r *Renderer) resumeStatus()  { r.spin.Resume() }

// answerPrefix marks the start of each model message so it stands apart from
// tool lines and the user's input.
func (r *Renderer) answerPrefix() string { return r.paint(color.Green, "▣") + " " }

// Handle renders one runner event: text deltas, tool calls/results, plans and
// budget observations. Events the chat does not render (run_started, usage,
// ...) leave the waiting line alone; budget observations update the final line
// and may emit one threshold reminder per turn.
func (r *Renderer) Handle(event personal.Event) {
	if event.Usage != nil {
		if n := event.Usage.Run.Usage.OutputTokens; n > r.streamedOutputTokens {
			r.streamedOutputTokens = n
			r.spin.SetOutputTokens(n)
		}
	}
	if isReasoningDelta(event) {
		r.noteThinking(event) // only the waiting line shows it; nothing is written
		return
	}
	if stopsWaiting(event) {
		r.endThinkingText() // the model moved on: the thinking text goes away
	}
	if event.Kind == string(agentcore.StreamEventTextDelta) && event.Text != "" {
		r.streamedOutputTokens += estimateStreamTokens(event.Text)
		r.spin.SetOutputTokens(r.streamedOutputTokens)
	}
	if budget := eventBudget(event); budget != nil {
		r.noteBudget(budget)
	}
	if !r.statusLine() && stopsWaiting(event) {
		r.stopThinking()
	}
	if r.live.Handle(chatui.StreamEvent{Kind: event.Kind, Text: event.Text}) {
		return
	}
	switch event.Kind {
	case "tool_call":
		r.live.Finish() // never start a tool line in the middle of streamed text
		r.beginAgent(event)
		fmt.Fprintln(r.opts.Out, chatui.ToolCallLine(r.tr(), r.pal, chatui.ToolEvent{Name: event.ToolName, Args: event.ToolArgs, Text: event.Text, Model: r.currentModelRef()}, r.opts.Workspace))
		r.toolRunning(event.ToolName) // the tool runs now, the model does not
		// A file change was read before the tool ran (personal.Config.DiffPreview);
		// the approval question and result below show it.
		r.noteToolCall(event.Change)
	case "tool_result":
		r.live.Finish()
		change, tool := r.pending, event.ToolName
		r.pending = nil
		fmt.Fprintln(r.opts.Out, chatui.ToolResultLine(r.tr(), r.pal, chatui.ToolEvent{Name: event.ToolName, Text: event.Text, IsError: event.IsError}))
		if !event.IsError {
			r.noteMemory(event)
			r.showToolResult(change, tool)
		}
		r.finishAgent(event)
		r.startThinking() // the model reads the result and thinks on
	case "agent_progress":
		// A sub-agent's tool call, under the agent call that started it. It is
		// counted on that call's entry only: an event of a call the renderer does
		// not know must not create one, or the status line would count an agent
		// nothing ever ends.
		r.agentMu.Lock()
		if state := r.agentProgress[agentEntryKey(event.CallID, event.Agent)]; state != nil {
			state.calls++
		}
		r.agentMu.Unlock()
		if r.agentProgressMode() == "full" {
			r.live.Finish()
			line := "  · " + r.ink(r.pal.FamilyInk(toolFamilyOf(event.ToolName)), event.ToolName)
			if args := r.toolCallArgs(event.ToolName, event.Text, event.ToolArgs); args != "" {
				line += " " + r.paintDim(args)
			}
			fmt.Fprintln(r.opts.Out, line)
		}
		r.startThinking() // the model waits for the sub-agent
	case "agent_change":
		// A worker's successful file write (personal.childProgress sends it only
		// after the tool_result said ok): it joins this session's changes under the
		// description of the worker that made it (V6).
		r.live.Finish()
		r.noteWorkerChange(event)
		r.startThinking() // the model waits for the sub-agent
	case "plan":
		if event.Plan != nil {
			r.live.Finish()
			r.renderPlan(event)
			r.startThinking()
		}
	case string(agentcore.StreamEventRetry):
		fmt.Fprintln(r.opts.Out, r.paint(color.Yellow, output.RetryNotice(r.tr(), event)))
		r.startThinking() // the request is retried: still waiting for the model
	case "loop_guard":
		// The loop guard reminds the model not to repeat an identical tool call
		// (internal/personal/loop_guard.go): the person sees one gray line for it.
		r.live.Finish()
		fmt.Fprintln(r.opts.Out, r.paint(color.Gray, event.Text))
		r.startThinking()
	case personal.EventSessionRecovered:
		// The session was left running by a process that died mid-turn and has
		// been taken back to open before this turn (personal/recovery.go): say so
		// on a line of its own, then keep waiting for the model.
		r.stopThinking()
		fmt.Fprintln(r.opts.Out, r.paint(color.Yellow, personal.SessionRecoveredNoticeWithTranslator(r.tr())))
		r.startThinking()
	}
}

func estimateStreamTokens(text string) int {
	ascii, other := 0, 0
	for _, r := range text {
		if r < 0x80 {
			ascii++
		} else {
			other++
		}
	}
	if ascii > 0 {
		ascii = (ascii + 3) / 4
	}
	return ascii + other
}

// eventBudget reads both locations used by the personal event stream: budget
// events carry it at the top level, while run_finished carries it in Usage.
func eventBudget(event personal.Event) *personal.BudgetSnapshot {
	if event.Budget != nil {
		return event.Budget
	}
	if event.Usage != nil {
		return event.Usage.Budget
	}
	return nil
}

func (r *Renderer) noteBudget(snapshot *personal.BudgetSnapshot) {
	r.budget = snapshot
	share, _, ok := budgetShare(snapshot)
	if !ok || r.budgetNoticed || snapshot.NoticeRatio < 0 || float64(share)/100 < snapshot.NoticeRatio {
		return
	}
	r.budgetNoticed = true
	if text := budgetNoticeText(r.tr(), snapshot); text != "" {
		r.Notice(text)
		r.startThinking()
	}
}

// statusLine reports whether what the turn waits for shows on a row above the
// input line (chat.steering keeps that line on screen for the whole turn)
// instead of on a line of its own. The status text only changes there, since
// the line editor clears that row around every write anyway; a line of its own
// has to be taken down before each one.
func (r *Renderer) statusLine() bool { return r.spin.StatusRow() }

// stopsWaiting reports whether event ends the "the model is answering" state:
// its text, a tool call it asked for, a plan it published, or the next request
// after a failed one.
func stopsWaiting(event personal.Event) bool {
	switch event.Kind {
	case string(agentcore.StreamEventTextDelta), string(agentcore.StreamEventMessageStop),
		string(agentcore.StreamEventRetry), "tool_call", "tool_result", "agent_progress":
		return true
	case "plan":
		return event.Plan != nil // an empty plan prints nothing
	}
	return false
}

func (r *Renderer) renderPlan(event personal.Event) {
	head := familySymbols[familyMeta] + " plan"
	if event.Plan.Explanation != "" {
		head += " " + truncateLine(event.Plan.Explanation, callArgsLimit)
	}
	fmt.Fprintln(r.opts.Out, r.ink(r.pal.FamilyInk(familyMeta), head))
	for _, step := range event.Plan.Steps {
		switch step.Status {
		case "completed":
			fmt.Fprintln(r.opts.Out, r.paint(color.Green, fmt.Sprintf("  %c %s", symbols.OK, step.Step)))
		case "in_progress":
			fmt.Fprintln(r.opts.Out, r.paint(color.Yellow, "  ▶ "+step.Step))
		default:
			fmt.Fprintln(r.opts.Out, r.paint(color.Gray, "  ○ "+step.Step))
		}
	}
}

// Finish closes the turn's streamed text and reports whether any was shown.
func (r *Renderer) Finish() bool {
	r.endThinking()
	return r.live.Finish()
}

// Judging shows the waiting spinner with label while the stall judge runs (the
// answer is already on screen). The caller ends it with endThinking; without a
// spinner (not a terminal) it prints nothing.
func (r *Renderer) Judging(label string) {
	r.spin.SetLabel(label)
	r.spin.Start()
}

// Answer prints a final answer that was not streamed: the streamed text's own
// renderer does it, so the message prefix, markdown and whole-line handling stay
// exactly the ones used by the streamed case.
func (r *Renderer) Answer(text string) {
	r.endThinking()
	r.live.Answer(text)
}

// SteerWaiting prints the line of a message a person inserted into the running
// turn that no model request has picked up yet: dim, like a tool line, so it is
// not taken for the model's answer.
func (r *Renderer) SteerWaiting(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.steerDim(steerNotice(r.tr(), text, steerWaitingSuffix)))
}

// SteerLate prints that line when the turn did not take the message (it was
// already ending, or its inbox was full): it becomes the person's next input.
func (r *Renderer) SteerLate(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.steerDim(steerNotice(r.tr(), text, steerLateSuffix)))
}

// SteerDelivered prints the message again once a model request of the turn
// carried it (its "steer_delivered" event), on the background of the person's
// own input line (chat.highlight_input) - the same style the line submitted at
// the prompt gets, so a delivered message reads as the person's own.
func (r *Renderer) SteerDelivered(text string) {
	r.stopThinking()
	line := steerNotice(r.tr(), text, steerTakenSuffix)
	if r.highlightInput() {
		// The marker's own color ends with a reset: open the highlight again behind
		// it, the way the line editor does for a prompt (lineedit/highlight.go).
		marker, rest := splitSteerMarker(line)
		if marker != "" {
			line = r.paint(color.Yellow, marker) + inputHighlightPrefix + rest
		}
		line = inputHighlightPrefix + lineedit.PadLine(line, r.opts.HighlightWidth()) + highlightSuffix
	} else if marker, rest := splitSteerMarker(line); marker != "" {
		line = r.paint(color.Yellow, marker) + rest
	}
	fmt.Fprintln(r.opts.Out, line)
}

// SteerWithdrawn prints the message once the person took it back out of the
// running turn's inbox with Up on an empty input line: the waiting line becomes
// the withdrawn one, the same in-place update a delivered message gets (SteerDelivered),
// and the text is on the input line for editing again.
func (r *Renderer) SteerWithdrawn(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.steerDim(steerNotice(r.tr(), text, steerWithdrawnSuffix)))
}

// FollowUpQueued prints the line a Tab press queued during a turn (followup.go):
// it does not go into the running turn, it waits for the next one.
func (r *Renderer) FollowUpQueued(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.paintDim(followUpNotice(r.tr(), text, followUpQueuedSuffix)))
}

// FollowUpSent prints that line again when the turn it was queued for starts.
func (r *Renderer) FollowUpSent(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.paintDim(followUpNotice(r.tr(), text, followUpSentSuffix)))
}

// followUpNotice is the one-line display of a queued message, laid out like
// steerNotice.
func followUpNotice(t i18n.Translator, text, suffix string) string {
	key := "approval.render.followup.sent"
	if suffix == followUpQueuedSuffix {
		key = "approval.render.followup.queued"
	}
	return trOf(t).T("approval.render.queue", map[string]any{"text": truncateLine(text, resultSummaryLimit), "suffix": trOf(t).T(key)})
}

// splitSteerMarker cuts the "[插话]" / "[interjection]" marker off the front of a
// steerNotice line; marker is "" when the line does not start with one.
func splitSteerMarker(line string) (marker, rest string) {
	if !strings.HasPrefix(line, "[") {
		return "", line
	}
	i := strings.Index(line, "]")
	if i < 0 {
		return "", line
	}
	return line[:i+1], line[i+1:]
}

// steerDim paints a steer notice dim with its marker in yellow, the color of the
// other "needs attention / waiting" lines, so a message inserted into the turn
// stands out from the tool lines around it. Without colors (NO_COLOR, not a
// terminal) r.paint and r.paintDim write no escape codes.
func (r *Renderer) steerDim(line string) string {
	marker, rest := splitSteerMarker(line)
	if marker == "" {
		return r.paintDim(line)
	}
	return r.paint(color.Yellow, marker) + r.paintDim(rest)
}

// steerNotice is the one-line display of an inserted message: the marker, the
// message collapsed like a tool line, and its state.
func steerNotice(t i18n.Translator, text, suffix string) string {
	key := "approval.render.steer.withdrawn"
	switch suffix {
	case steerWaitingSuffix:
		key = "approval.render.steer.waiting"
	case steerTakenSuffix:
		key = "approval.render.steer.taken"
	case steerLateSuffix:
		key = "approval.render.steer.late"
	}
	return trOf(t).T("approval.render.interjection", map[string]any{"text": truncateLine(text, resultSummaryLimit), "suffix": trOf(t).T(key)})
}

// External prints input that did not come from this keyboard (a reply sent
// from elsewhere through `suga send` or a Stop hook) in its own color, so it
// stands out from the model's answer. With chat.highlight_input on and a colored
// terminal each line is painted on a background of its own instead (the magenta
// family, so it is not taken for the person's own line), reaching the end of the
// terminal row.
func (r *Renderer) External(text string) {
	r.stopThinking()
	text = termtext.Clean(text)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if r.highlightInput() {
			lines[i] = externalHighlightPrefix + lineedit.PadLine(line, r.highlightWidth()) + highlightSuffix
			continue
		}
		lines[i] = r.paint(color.Magenta, line)
	}
	fmt.Fprintln(r.opts.Out, strings.Join(lines, "\n"))
}

// highlightInput reports whether the highlighted input lines are on: config
// chat.highlight_input with a colored terminal (a pipe, a redirected output or
// NO_COLOR keeps the plain colors).
func (r *Renderer) highlightInput() bool { return r.opts.Color && r.opts.HighlightInput }

// highlightWidth is the fill width of a highlighted line (0: fill nothing).
func (r *Renderer) highlightWidth() int {
	if r.opts.HighlightWidth == nil {
		return 0
	}
	return r.opts.HighlightWidth()
}

// ApprovalDetails formats the full key arguments of an approval question, one
// indented item per detail (continuation lines indented further). Nothing is
// truncated: the person must see exactly what will run.
func (r *Renderer) ApprovalDetails(q tools.Question) string {
	r.stopThinking()
	var b strings.Builder
	for _, detail := range q.Details {
		for i, line := range strings.Split(detail, "\n") {
			indent := "  "
			if i > 0 {
				indent = "    "
			}
			b.WriteString(r.paint(color.Yellow, indent+line))
			b.WriteString("\n")
		}
	}
	return b.String()
}

// ApprovalPrompt is the line the approval answer is typed on.
func (r *Renderer) ApprovalPrompt(q tools.Question) string {
	r.stopThinking()
	return r.paint(color.Yellow, q.Prompt)
}

// Hint prints a gray one-line hint on the chat output.
func (r *Renderer) Hint(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.paint(color.Gray, text))
}

// GoPush prints the line of a push the go chain made by itself, in light blue:
// a push turn has no input line of its own, so this line is what tells it apart
// from the gray hints (and the prompt's cyan, the approval's yellow, the
// external messages' magenta).
func (r *Renderer) GoPush(text string) {
	r.stopThinking()
	fmt.Fprintln(r.opts.Out, r.paint(color.FgLightBlue, text))
}

// Interrupt reports a turn that was interrupted while it ran (Ctrl-C) on the
// chat output, in place of the runner's cancellation error: the catalog's
// notice, never the runner's raw "context canceled". cmd/suga still reports the
// process-wide 已中断 with exit 130, and run, ACP and stream-json keep the raw
// error text.
func (r *Renderer) Interrupt() { r.Notice(r.tr().T("approval.render.notice.interrupt_turn")) }

// Notice prints a plain informational line on the chat output.
func (r *Renderer) Notice(text string) {
	r.endThinking()
	fmt.Fprintln(r.opts.Out, termtext.Clean(text))
}

// Error prints a failed turn on the error stream.
func (r *Renderer) Error(err error) {
	r.endThinking()
	text := termtext.Clean("Error: " + err.Error())
	if r.opts.ErrColor {
		text = color.Red.Text(text)
	}
	fmt.Fprintln(r.opts.Err, text)
}

// Status prints the end of a turn on the chat output: the memory lines of the
// turn and the status line (model, token usage, context share, elapsed time,
// local end time, inserted messages). The text and their styles are built by
// BuildTurnStatus (layout.go); this only collects the data.
func (r *Renderer) Status(result personal.RunResult, elapsed time.Duration, steers int) {
	r.endThinking()
	printLayout(r.opts.Out, r.opts.Color, BuildTurnStatus(TurnStatus{
		Memory:   r.memory,
		Provider: r.opts.Provider, Model: r.opts.Model,
		Usage: result.Usage, Budget: r.budget,
		LastInputTokens: result.LastInputTokens, ContextWindow: r.opts.ContextWindow,
		Elapsed: elapsed, EndTime: r.localNow(), Steers: steers,
		// An answer cut off at the output limit is named in the status line.
		Truncated: result.Truncated, OutputLimit: result.OutputLimit,
		Translator: r.tr(),
	}))
	// The metrics line follows the status line; a plain terminal gets nothing new.
	if r.opts.StatusMetrics && r.opts.Color {
		printLayout(r.opts.Out, r.opts.Color, BuildTurnMetrics(r.turnMetrics(result)))
	}
	r.memory = nil
}

// turnMetrics collects the data of the metrics line from what the turn already
// measured: no provider call and no trace read.
func (r *Renderer) turnMetrics(result personal.RunResult) TurnMetrics {
	m := TurnMetrics{
		Usage: result.Usage, LastInputTokens: result.LastInputTokens,
		ContextWindow: r.opts.ContextWindow, Translator: r.tr(),
	}
	if r.opts.FoldThreshold != nil {
		m.FoldThreshold = r.opts.FoldThreshold()
	}
	for _, info := range r.agentTasks() {
		if info.Status == tasks.Running {
			m.Background++
		}
	}
	return m
}

// LastReply prints the last reply of a session chat continues, above the first
// prompt: the dim label and notes of BuildLastReplyNotices (layout.go) first,
// so it is not taken for a fresh answer, then the reply itself, rendered like
// an answer.
func (r *Renderer) LastReply(text, sessionID string, incomplete bool) {
	r.endThinking()
	body := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
	omitted := len(body) - replyTailLines
	if omitted < 0 {
		omitted = 0
	}
	if omitted > 0 {
		body = body[omitted:]
	}
	printLayout(r.opts.Out, r.opts.Color, BuildLastReplyNotices(LastReplyInfo{
		Incomplete: incomplete, Omitted: omitted, SessionID: sessionID,
		Translator: r.tr(),
	}))
	// The same marker and markdown rendering as a streamed answer.
	r.Answer(strings.Join(body, "\n"))
}

// SetModel updates the model label used by the banner and every later status line.
func (r *Renderer) SetModel(provider, model, thinking string, contextWindow int) {
	r.opts.Provider, r.opts.Model = provider, model
	r.opts.Thinking, r.opts.ContextWindow = thinking, contextWindow
}

// SetSessionName records the session's short name for the banner; chat calls it
// once the local session socket is registered (before Banner).
func (r *Renderer) SetSessionName(name string) { r.opts.SessionName = name }

// Banner prints the chat header: the model in use and the commands. The text
// and its styles are built by BuildBanner (layout.go).
func (r *Renderer) Banner() {
	r.endThinking()
	lines := BuildBanner(BannerInfo{
		Provider: r.opts.Provider, Model: r.opts.Model,
		Thinking: r.opts.Thinking, ContextWindow: r.opts.ContextWindow,
		SessionName: r.opts.SessionName, WriteTools: r.opts.WriteTools,
		ApprovalMode: r.opts.ApprovalMode, Translator: r.tr(),
	})
	// A changed protected configuration is shown with the banner, so it is seen
	// before the first turn (protected_banner.go).
	lines = append(lines, protectedBannerLines(r.tr(), r.opts.ProtectedChange, r.opts.ProtectedPath)...)
	// A dim rule across the terminal closes the header, so the session's own
	// output (a continued session's last reply, the first turn) starts below a
	// visible break. Only on a terminal: a pipe or a redirected output has no
	// width and keeps the plain header.
	if rule := bannerRule(r.highlightWidth()); rule != "" {
		lines = append(lines, LayoutLine{Text: rule, Color: color.Gray})
	}
	printLayout(r.opts.Out, r.opts.Color, lines)
}

// bannerRule is the line of "─" under the chat header: one column short of the
// terminal width, so the terminal does not wrap it at the last column (Windows
// consoles do); "" without a known width.
func bannerRule(width int) string {
	if width <= 1 {
		return ""
	}
	return strings.Repeat("─", width-1)
}

// clockTime renders the end-of-turn time as a 24 hour local HH:MM.
func clockTime(t time.Time) string { return t.Format("15:04") }

// formatTokens renders a token count compactly: 950000 -> "950k",
// 1000000 -> "1M", 1500000 -> "1.5M", 512 -> "512".
func formatTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", float64(n)/1e6), "0"), ".") + "M"
	case n >= 1000:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", float64(n)/1e3), "0"), ".") + "k"
	}
	return strconv.Itoa(n)
}

// ModelLabel is "provider/model" (or whichever part is known).
func ModelLabel(provider, model string) string { return modelLabel(provider, model) }

func modelLabel(provider, model string) string {
	switch {
	case provider != "" && model != "":
		return provider + "/" + model
	case model != "":
		return model
	}
	return provider
}

// FormatElapsed renders a duration for status lines (ms, s, then 1m2s).
func FormatElapsed(d time.Duration) string { return formatElapsed(d) }

func formatElapsed(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.1fs", d.Seconds())
	default:
		return d.Round(time.Second).String() // e.g. 12m34s, 1h2m3s
	}
}

// truncateLine collapses whitespace (one display line), removes terminal controls, and cuts to limit runes.
func truncateLine(s string, limit int) string {
	return chatui.TruncateLine(s, limit)
}

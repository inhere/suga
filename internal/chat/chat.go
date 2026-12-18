package chat

import (
	"context"
	"errors"
	"fmt"
	"github.com/inhere/suga/internal/host"
	"io"
	"os"
	"time"

	appconfig "github.com/inhere/suga/internal/config"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/schedule"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	"github.com/inhere/suga/pkg/chatui"
	"github.com/inhere/suga/pkg/chatui/lineedit"
)

// Options selects which session a chat opens: a new one, an existing one, or a
// handoff child of another session.
// ModelOption is one configured model shown by :model and offered to completion.
type ModelOption struct {
	Provider        string
	Model           string
	Thinking        string
	ContextWindow   int
	MaxOutputTokens int
}

func (m ModelOption) Ref() string { return m.Provider + "/" + m.Model }

// ModelSwitch activates a model for the next turn and returns its effective settings.
type ModelSwitch func(ctx context.Context, sessionID, ref string) (ModelOption, error)

type Options struct {
	SessionID string
	ResumeID  string
	// Takeover (--takeover) lets a chat that continues a session another live chat
	// process has open ask that process to exit and take the session over; without
	// it such a chat is refused (session_claim.go).
	Takeover bool
	// FromID starts a NEW session that inherits state from this session.
	FromID string
	// Asker is where the chat approver asks before running a tool. The host binds
	// its own asker to it, which asks at the terminal only when stdin is a terminal
	// and the input is still open; otherwise every tool that needs a confirmation
	// is refused. May be nil.
	Asker *tools.BindableAsker
	// WriteTools tells the banner whether file_write/shell_exec are available.
	WriteTools bool
	// ApprovalMode is the start-up approval tier (--approve/--yolo) the banner
	// names; "" (the configured default) adds no line.
	ApprovalMode string
	// ProtectedChange is what the protected settings of the config file changed
	// to since the user last confirmed them (empty: nothing changed) and
	// ProtectedPath the file the notice names. Both go into the banner.
	ProtectedChange appconfig.ProtectedChange
	ProtectedPath   string
	// OnBannerShown runs once the banner is on screen: the CLI advances the
	// protected settings snapshot there, so the notice is shown exactly once.
	OnBannerShown func()
	// Markdown renders the model's text as terminal markdown (config
	// chat.markdown, on by default). Only a colored terminal uses it: a pipe,
	// a redirected output or NO_COLOR keeps the raw text.
	Markdown bool
	// Spinner shows the "思考中…" waiting line while the model is asked for its
	// next message (config chat.spinner, on by default). Like Markdown it needs
	// a colored terminal: a pipe, a redirected output or NO_COLOR keeps it off.
	Spinner bool
	// AgentProgress controls sub-agent tool-call display: summary (default), full or off.
	AgentProgress string
	// HighlightInput paints the line the person submitted at the prompt, and the
	// messages delivered from elsewhere, on a background of their own (config
	// chat.highlight_input, on by default). Like Markdown it needs a colored
	// terminal: a pipe, a redirected output or NO_COLOR keeps the plain text.
	HighlightInput bool
	// Steering keeps the input line available while a turn runs (config
	// chat.steering, on by default): Enter inserts a message into the running
	// turn, Esc or a single Ctrl-C ends this turn only, a second Ctrl-C within
	// three seconds leaves chat. It needs a terminal: with a pipe or a redirected
	// input a turn keeps the plain behaviour (nothing is read while it runs).
	Steering bool
	// Win32InputMode is chat.win32_input_mode (auto|on|off): whether the input
	// read asks the terminal for win32-input-mode records (DECSET 9001), which is
	// what makes Ctrl+Enter insert a newline instead of submitting the line. auto
	// (the empty string) asks for it in Windows Terminal only.
	Win32InputMode string
	// TerminalTitle sets the terminal's window/tab title to the session, "suga ·
	// <short name> · <session title>" (config chat.terminal_title, on by
	// default). Like Markdown it needs a colored terminal: a pipe, a redirected
	// output or NO_COLOR leaves the title alone.
	TerminalTitle bool
	// StatusMetrics adds the compact background-task metrics line under the end-of-turn
	// status line (config chat.status_metrics, on by default). Context and cache
	// percentages are included in the primary status line. Like Markdown it needs a
	// terminal: a pipe, a redirected output or NO_COLOR keeps the old output.
	StatusMetrics bool
	// ThinkingPreview shows the newest part of the model's thinking text on the
	// waiting line (config chat.thinking_preview, on by default).
	ThinkingPreview bool
	// Diff shows what a file tool call changed (config chat.diff, on by default):
	// the unified diff under the tool result, the pending one before an approval
	// question, and the :diff command. DiffLines caps how many lines one preview
	// shows (chat.diff_lines, default 20); :diff shows the whole change. The change
	// itself arrives on the runner's tool_call events, which the CLI turns on for
	// chat (personal.Config.DiffPreview).
	Diff      bool
	DiffLines int
	// CodeHighlight colors a fenced code block by the language of its fence
	// (config chat.code_highlight, on by default) and CodeMaxLines folds a block
	// after that many lines (chat.code_max_lines, default 40; 0 folds nothing), the
	// rest being shown by the :code command. Like Markdown they need a colored
	// terminal.
	CodeHighlight bool
	CodeMaxLines  int
	// Theme is the palette the markdown rendering paints with (chat.theme,
	// resolved to "dark" or "light"; empty keeps the dark default). Like the code
	// options it only applies to a colored terminal.
	Theme string
	// Colors is chat.colors: the styles of chat's own lines - the tool families, the
	// ok/error labels and the dim arguments. Its theme-dependent defaults come from
	// Theme, and an unknown key, style, mode or color stops chat (see newPalette).
	Colors map[string]string
	// terminalTitleOut is where the title sequences go (nil: the chat output);
	// tests point it at a buffer to check when the title changes without a
	// terminal.
	terminalTitleOut io.Writer
	// Thinking (the effective thinking level, "" = provider default) and
	// ContextWindow (tokens, 0 = unknown) are shown in the banner.
	Thinking      string
	ContextWindow int
	// IdleAfter and IdleMinRatio configure the idle consolidation
	// (context.idle_after, context.idle_min_ratio); IdleAfter 0 turns it off.
	IdleAfter    time.Duration
	IdleMinRatio float64
	// Tasks are the background tasks of this chat (nil: none); TaskWake
	// signals a task end that should start a turn when chat is idle
	// (tasks.wake_on_exit; nil: never).
	Tasks    *tasks.Manager
	TaskWake <-chan struct{}
	// TaskNotices delivers background task notices immediately, so a finished
	// background agent prints its completion line even when wake_on_exit is off
	// (nil: none).
	TaskNotices <-chan tasks.Info
	// Notify controls terminal completion/question notifications.
	Notify      string
	NotifyAfter time.Duration
	// StopBackground runs each Stop hook as a background task of Tasks
	// (hooks.stop_background): typing does not interrupt it and a block
	// reply arrives as a task notice. Needs Tasks.
	StopBackground bool
	// scheduleOptions are extra scheduler options (tests inject a fake clock);
	// scheduleObserver sees every scheduler event synchronously (tests).
	scheduleOptions  []schedule.Option
	scheduleObserver func(schedule.Event)
	// SetupSession, when set, runs once the session is open and before the first
	// turn (the CLI publishes the session's added directories there); a failure
	// stops the chat.
	SetupSession func(ctx context.Context, sessionID string) error
	// Dirs is the session's added-directory handle (--add-dir): the :add-dir,
	// :dirs and :rm-dir commands work through it and nil leaves them out. The
	// session it belongs to is opened by SetupSession, so it is only used from
	// the loop on.
	Dirs SessionDirs
	// ReadImage loads a picture for the :image command and the Alt+V paste with
	// the view_image rules (design 0.3); the CLI builds it over the session's
	// workspace. ReadImage nil leaves both unavailable.
	ReadImage func(path string) (agentcore.ImagePart, string, error)
	// PasteImage reads one picture from the system clipboard for Alt+V (the
	// same queue as :image); the CLI builds it per-platform with the view_image
	// pipeline. PasteImage nil leaves the binding out.
	PasteImage func() (agentcore.ImagePart, string, error)
	// Vision is the live "the current model can see images" gate (nil = can
	// see), the same one the runtime moves on a :model switch.
	Vision *tools.VisionGate
	// ModelOptions and ModelSwitch back the local :model command. Keeping the
	// callback here avoids making chat depend on runtime wiring.
	ModelOptions []ModelOption
	ModelSwitch  ModelSwitch

	// Local runs a line the person typed at the prompt with a leading "!"
	// ("!cmd": run it in the local shell; "!!cmd": run it and hand its result to
	// the model with the next message). The CLI builds it with the same shell,
	// workspace and output limits shell_exec uses; nil leaves the prefix an
	// ordinary message (run, ACP, a chat without one).
	Local *native.LocalCommand
	// SetCallRewriter installs the pre-decision rewriter of the runtime's approval
	// layer. Run hands it the PreToolUse hook (hooks.pre_tool_use.tools) once the
	// hook client is recorded, so a rewritten call is approved on its new
	// arguments and a failing hook refuses the call. nil leaves tool calls alone.
	SetCallRewriter func(tools.CallRewriter)
	// ContextNotices are the resident context warnings of this chat (rules
	// truncated, a soft threshold crossed, skipped or shadowed skills). Run
	// prints each once, on stderr, when the session is open; they never change
	// what the model receives. A nil slice prints nothing.
	ContextNotices []string
	// Translator is the host UI catalog; nil callers use the Chinese compatibility fallback.
	Translator i18n.Translator
	// Skills lists the loaded skills for :skills; nil marks the command as
	// unavailable in this process (a chat without the skill registry).
	Skills func() []SkillInfo
	// ContextParts reports the resident context composition for :context; nil
	// leaves the command with the tool table, history and handoff only.
	ContextParts func(context.Context) ContextReport
	// StartFork starts a read-only fork of this conversation as a background task
	// for :bg (design D1). The runtime builds it over the same native.AgentTool
	// path the model's agent call takes; nil (agents disabled) prints
	// cmd.bg.disabled instead.
	StartFork func(ctx context.Context, task string) (tasks.Info, error)
}

// Run drives the interactive chat REPL on top of runner; hooks may be nil.
func Run(ctx context.Context, runner *personal.Runner, opts Options, stdin io.Reader, stdout, stderr io.Writer, hooks sugahooks.Client) error {
	if opts.Translator == nil {
		opts.Translator = i18n.Fallback()
	}
	// chat.colors: the styling of chat's own lines, resolved once for this terminal.
	// A bad key, style, mode or color stops chat before it prints anything, instead
	// of leaving the line it meant to paint as it was.
	pal, err := chatui.NewPalette(opts.Theme, opts.Colors)
	if err != nil {
		return err
	}
	// The terminal front end of the host session: it is built before the screen so
	// that the notices of Open reach stderr, and bound to the renderer and the input
	// once they exist.
	front := &termFrontend{tr: opts.Translator, w: stderr}
	sessionID := ""
	// Registered first so it runs last, after the terminal is restored: how to
	// continue this session and what this chat process used.
	chatStart := time.Now()
	stats := chatStats{translator: opts.Translator}
	statsOn := false
	var sess *host.Session
	defer func() {
		if statsOn {
			name := ""
			if sess != nil {
				name = sess.Name()
			}
			stats.print(stderr, sessionID, name, time.Since(chatStart))
		}
	}()
	// render is bound once the screen is built; the task notices of the session reach
	// it through here.
	var render *Renderer
	openMode, openID, fromID := host.OpenNew, "", ""
	switch {
	case opts.FromID != "":
		openMode, openID, fromID = host.OpenFrom, opts.SessionID, opts.FromID
	case opts.ResumeID != "":
		openMode, openID = host.OpenResume, opts.ResumeID
	case opts.SessionID != "":
		openMode, openID = host.OpenSessionID, opts.SessionID
	}
	sess, err = host.Open(ctx, host.OpenOptions{
		Runner: runner, Origin: personal.OriginChat, Mode: openMode, SessionID: openID, From: fromID, NewTitle: "New chat",
		BeforeClaim: func(bctx context.Context, info host.OpenInfo) error {
			sessionID = info.SessionID
			fmt.Fprintln(stderr, "session id:", sessionID)
			// Resident context warnings (rules truncated, soft thresholds crossed,
			// skipped or shadowed skills) are said once per session start. run and ACP
			// only log them, so this stays off their stdout/ACP output.
			for _, notice := range opts.ContextNotices {
				fmt.Fprintln(stderr, notice)
			}
			if opts.SetupSession != nil {
				if err := opts.SetupSession(bctx, sessionID); err != nil {
					return err
				}
			}
			chatStart, statsOn = time.Now(), true
			return nil
		},
		// ApprovalMode is what State.Session.Mode reports.
		ApprovalMode: opts.ApprovalMode,
		Kind:         host.KindChat, Register: true, HoldLock: true, Claim: true,
		Takeover: opts.Takeover, Interactive: true,
		Hooks: hooks, StopBackground: opts.StopBackground,
		Tasks: opts.Tasks, TaskWake: opts.TaskWake,
		OnTaskNotices: func(infos []tasks.Info) {
			if render != nil {
				render.AgentTaskSummaries(infos)
			}
		},
		Idle:     host.IdleOptions{After: opts.IdleAfter, MinRatio: opts.IdleMinRatio, ScheduleOptions: opts.scheduleOptions, Observer: opts.scheduleObserver},
		Frontend: front,
		// The host gates tool calls with the PreToolUse hook and routes approval
		// questions to front.Ask, as long as front.canAsk says a person can answer.
		Asker: opts.Asker, CanAsk: front.canAsk,
		SetCallRewriter: opts.SetCallRewriter, Translator: opts.Translator,
	})
	if err != nil {
		return claimRefusalOf(err, opts.Translator)
	}
	// The host closes the session on the way out (it runs before the usage summary
	// above is printed): see host.Session.Close for the order of the exit sequence.
	defer sess.Close(host.CloseExit)
	// startupTitle is the stored title of a session this chat continues ("" for a
	// new one, which gets its title from the first message); it names the terminal
	// title from the start.
	startupTitle, source := sess.Info().StartupTitle, sess.Info().Source
	// sessionName is the short name the session registered under (the host did it
	// in Open); "" when registration failed.
	sessionName := sess.Name()
	// A process that takes this session over ends the chat by cancelling the session
	// context with a host.TakenOverError cause.
	ctx = sess.Context()
	cwd, _ := os.Getwd()
	inputSource, err := newChatInputSourceWith(ctx, stdin, stdout, sess.Inbox())
	var pasteMaxLines, pasteMaxChars int
	if err == nil {
		pasteMaxLines, err = appconfig.ChatPasteMaxLines()
		if err != nil {
			return err
		}
		pasteMaxChars, err = appconfig.ChatPasteMaxChars()
		if err != nil {
			return err
		}
		size, sizeErr := appconfig.ChatHistorySize()
		if sizeErr != nil {
			return sizeErr
		}
		scope, scopeErr := appconfig.ChatHistoryScope()
		if scopeErr != nil {
			return scopeErr
		}
		inputHistory, historyErr := newInputHistory(cwd, scope, sessionID, appconfig.ChatHistoryEnabled(), size)
		if historyErr != nil {
			return historyErr
		}
		if inputSource.terminal != nil {
			inputSource.terminal.SetHistory(inputHistory.lines())
			// Ctrl-R searches a wider list than Up/Down under the session scope.
			inputSource.terminal.SetSearchHistory(inputHistory.searchLines())
			installCompletion(inputSource, opts.Dirs, modelRefs(opts.ModelOptions))
		}
		// Only lines received from the local keyboard are recorded; deliveries and
		// hook/task messages must never become personal input history.
		inputSource.history = inputHistory
	}
	if err != nil {
		return err
	}
	// The turn-time input line (chat.steering): a turn then reads it instead of
	// letting the tty go cooked, so the person can steer or end the turn.
	inputSource.SetSteering(opts.Steering)
	// Ctrl+Enter as a newline inside the input line (chat.win32_input_mode): the read
	// asks the terminal for win32-input-mode records where the config and the
	// terminal allow it (Windows Terminal in the default auto mode).
	inputSource.SetWin32InputMode(win32InputModeWanted(opts.Win32InputMode))
	// steering is true while a turn keeps reading the input line (chat.steering with
	// a terminal): the turn's output then has to keep that line out of its way.
	steering := opts.Steering && inputSource.terminal != nil
	// Output that may land while the input line is on screen (hook notices, errors)
	// goes through the input source: it is printed above the line and the line is
	// repainted, instead of sitting on top of it (design N4). The process log is not
	// among them any more: it goes to <SUGA_HOME>/logs/suga-<date>.log and never to
	// the terminal (internal/wiring/logging.go), so nothing has to be rerouted for it.
	errOut := steerOut{source: inputSource, fallback: stderr}
	// All conversation output goes through the renderer (and the input source,
	// which keeps the line editor's screen state consistent).
	color := colorEnabledFor(stdout)
	if opts.HighlightInput && color {
		// The line just submitted is repainted where it is, its background reaching
		// the end of every row it occupies: the editor fills to its own layout width,
		// which is the terminal's and follows a resized window.
		inputSource.SetInputHighlight(lineedit.InputStyle{Prefix: inputHighlightPrefix, Suffix: highlightSuffix})
	}
	// The status line above the input line exists only while that line stays up
	// for the whole turn (chat.steering); without it the waiting line keeps a row of
	// its own (a typed nil would count as a status line, so it stays unset).
	var status chatui.StatusSetter
	if steering {
		status = inputSource
	}
	// The tool lines show a path inside the workspace relative to it (only when
	// the session knows its workspace: --add-dir may be off).
	workspace := ""
	if opts.Dirs != nil {
		workspace = opts.Dirs.Workspace()
	}
	pasteWorkspace := workspace
	if pasteWorkspace == "" {
		pasteWorkspace = cwd
	}
	if inputSource.terminal != nil {
		inputSource.terminal.PasteCallback = newLargePasteCallback(pasteWorkspace, pasteMaxLines, pasteMaxChars)
	}
	// The status line counts a running background agent by its task in the manager
	// (renderer.runningAgents): a task that ended, failed or was killed stops
	// counting even when its notice never reached the model.
	var agentTasks func() []tasks.Info
	if opts.Tasks != nil {
		agentTasks = func() []tasks.Info { return opts.Tasks.List(sessionID) }
	}
	render = newRenderer(rendererOptions{
		Translator: opts.Translator,
		Out:        inputSource, Err: errOut,
		Color: color, ErrColor: colorEnabledFor(stderr),
		Provider: runner.ProviderName(), Model: runner.Model(),
		Thinking: opts.Thinking, ContextWindow: opts.ContextWindow,
		WriteTools: opts.WriteTools, ApprovalMode: opts.ApprovalMode, Markdown: opts.Markdown, Spinner: opts.Spinner,
		ProtectedChange: opts.ProtectedChange, ProtectedPath: opts.ProtectedPath,
		Workspace:     workspace,
		AgentProgress: opts.AgentProgress,
		AgentTasks:    agentTasks,
		JudgedMemory:  runner.JudgedMemory,
		Diff:          opts.Diff, DiffLines: opts.DiffLines,
		CodeHighlight: opts.CodeHighlight, CodeMaxLines: opts.CodeMaxLines,
		// The metrics line under the turn status (chat.status_metrics).
		StatusMetrics: opts.StatusMetrics, ThinkingPreview: opts.ThinkingPreview, FoldThreshold: runner.ContextThreshold,
		Theme:          opts.Theme,
		Palette:        pal,
		HighlightInput: opts.HighlightInput, HighlightWidth: inputSource.highlightWidth,
		// The input line stays on screen while a turn runs: the streamed text then
		// leaves only complete lines, and the waiting line becomes a status line above
		// that input line (r3 M1, design suga-54cl).
		InputLineUp: steering, Status: status,
	})
	// The terminal's window/tab title (chat.terminal_title): set below, once the
	// session's short name and title are known, and given back on the way out.
	title := newTerminalTitle(opts.terminalTitleWriter(inputSource), stdout, opts.terminalTitleEnabled(color))
	// The host owns the background idle consolidation; the notices it shows go
	// through the front end, which now has a screen.
	// With a terminal the approval questions are answered at it (chatAsker); the
	// host calls front.Ask for them once front.canAsk says a person can answer.
	var asker tools.Asker
	if inputSource.terminal != nil {
		asker = chatAsker{source: inputSource, render: render, notifier: newChatNotifier(opts.Notify, opts.NotifyAfter, stdout, inputSource.terminal != nil)}
	}
	front.bind(render, inputSource, asker)
	// What the hooks of a turn say goes through the steer-aware writer; the first
	// message of a new session names it and the terminal title follows.
	front.bindOut(errOut, func(newTitle string) { title.Set(sessionName, newTitle) })
	// The steps of the exit sequence only chat can do (host.Session.Close runs them
	// at their place in the order): restore the terminal title and close the input
	// source. The host gives the asker back itself.
	front.exitStep = func(step string) {
		switch step {
		case host.StepRestoreTitle:
			title.Restore()
		case host.StepCloseInput:
			inputSource.Close()
		}
	}
	// state carries the wiring the front end's callbacks need and the state that
	// outlives a turn; the loop and the turns are host.Session.Run's, which calls
	// back into the state through loopFront (loop_front.go), so Run itself keeps the
	// session setup and the exit handling only.
	provider, model, contextWindow, maxOutputTokens := runner.ModelSettings()
	state := &chatState{
		translator: opts.Translator,
		ctx:        ctx, runner: runner, source: inputSource, render: render,
		stderr: stderr, errOut: errOut, idle: sess.Idle(),
		stats: &stats, sessionID: sessionID, sess: sess, sessionName: sessionName,
		dirs:         opts.Dirs,
		modelOptions: opts.ModelOptions, modelSwitch: opts.ModelSwitch,
		skills: opts.Skills, contextParts: opts.ContextParts,
		modelInfo: ModelOption{Provider: provider, Model: model, Thinking: opts.Thinking, ContextWindow: contextWindow, MaxOutputTokens: maxOutputTokens},
		readImage: opts.ReadImage, vision: opts.Vision, readClip: opts.PasteImage, startFork: opts.StartFork,
		steering: steering, local: opts.Local, tasks: opts.Tasks, notifier: newChatNotifier(opts.Notify, opts.NotifyAfter, stdout, inputSource.terminal != nil),
	}
	state.initNudgeMode()
	if inputSource.terminal != nil && opts.PasteImage != nil {
		// Alt+V reads the clipboard's picture into the pending queue (design 0.3);
		// without a reader the key stays without meaning.
		inputSource.terminal.SetPasteImageCallback(state.attachFromClipboard)
	}
	// The host registered the session before the screen existed; its delivery
	// endpoint reaches the running host turn itself, and the exit sequence asks
	// the state for what only chat knows.
	front.bindState(state)
	// The banner names the session; the short name is only known after registration.
	render.SetSessionName(sessionName)
	// The same two names label the terminal: a resumed session starts with its
	// stored title, a new one gets the first message's title below.
	title.Set(sessionName, startupTitle)
	// The session loop reads the input source the chat built over the session's
	// Inbox; the SessionStart context goes into the first turn by itself, so the
	// value Start returns is dropped here.
	sess.SetInput(inputSource)
	sess.Start()

	render.Banner()
	// The banner is on screen: what it announced as unconfirmed is confirmed now
	// (the CLI advances the protected settings snapshot here).
	if opts.OnBannerShown != nil {
		opts.OnBannerShown()
	}
	// Continuing an existing session: show the model's last reply above the first
	// prompt, so the person can go on from it (read-only: no model call, no entry
	// written, no hook). A handoff (--from) starts a new session and shows nothing.
	if source == "resume" {
		showLastReply(ctx, runner, render, sessionID, stderr, state.tr())
	}
	// Registered after every other defer, so it runs first on the way out: the
	// waiting line is down before the exit warnings, the SessionEnd hook and the
	// usage summary print, and no frame goroutine is left behind.
	defer render.endThinking()
	watchDone := make(chan struct{})
	watchStopped := make(chan struct{})
	if opts.TaskNotices != nil {
		go func() {
			defer close(watchStopped)
			state.watchTaskNotices(opts.TaskNotices, watchDone)
		}()
	} else {
		close(watchStopped)
	}
	defer func() {
		close(watchDone)
		<-watchStopped
	}()
	err = sess.Run(newLoopFront(state))
	var takenOver *host.TakenOverError
	if errors.As(err, &takenOver) {
		// Another process took the session over: say so and leave quietly.
		reportTakenOver(ctx, stderr, opts.Translator)
		return nil
	}
	return err
}

// chatStats accumulates what one chat process used, for the exit summary.
type chatStats struct {
	turns   int
	usage   agentcore.Usage
	session agentcore.Usage // session-cumulative usage after the last turn
	// translator is this chat's UI catalog, so the exit summary it prints reads
	// the same language as the rest of the session.
	translator i18n.Translator
}

func (s *chatStats) add(result personal.RunResult) {
	s.turns++
	s.usage = s.usage.Add(result.Usage)
	if result.SessionUsage.TotalTokens > 0 || result.SessionUsage.InputTokens > 0 {
		s.session = result.SessionUsage
	}
}

// print writes the exit summary built by BuildExitSummary (layout.go): the
// resume command (behind the session's short name, the address `suga send
// --session <name>` accepts), this process's turns and tokens (plus the session
// total when known) and how long chat ran. It has no colors: the resume command
// is meant to be copied as it is.
func (s chatStats) print(w io.Writer, sessionID, shortName string, elapsed time.Duration) {
	printLayout(w, false, BuildExitSummary(ExitSummary{
		SessionID: sessionID, ShortName: shortName,
		Turns: s.turns, Usage: s.usage, SessionUsage: s.session, Elapsed: elapsed,
		Translator: s.translator,
	}))
}

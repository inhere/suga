package cli

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/inhere/suga/internal/chat"
	appconfig "github.com/inhere/suga/internal/config"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// runChat starts the interactive REPL on an assembled runner.
// The runtime's asker (chat approver questions) is bound by chat when stdin is a terminal.
func runChat(ctx context.Context, runtime *wiring.Runtime, opts personalOptions, stdin io.Reader, stdout, stderr io.Writer,
	taskManager *tasks.Manager, taskWake <-chan struct{}) error {
	// The hook command runs with the session's variables too (SUGA_SESSION_ID,
	// SUGA_SESSION_NAME and, inside a turn, SUGA_TURN_ID).
	hooks, err := sugahooks.New(sugahooks.WithExtraEnv(runtime.SessionEnv))
	if err != nil {
		return err
	}
	idle, err := appconfig.ReadIdleSettings()
	if err != nil {
		return err
	}
	diffLines, err := appconfig.ChatDiffLines()
	if err != nil {
		return err
	}
	codeMaxLines, err := appconfig.ChatCodeMaxLines()
	if err != nil {
		return err
	}
	notify, err := appconfig.ChatNotifyMode()
	if err != nil {
		return err
	}
	notifyAfter, err := appconfig.ChatNotifyAfter()
	if err != nil {
		return err
	}
	agentProgress, err := appconfig.ChatAgentProgress()
	if err != nil {
		return err
	}
	win32InputMode, err := appconfig.ChatWin32InputMode()
	if err != nil {
		return err
	}
	theme, err := appconfig.ChatTheme()
	if err != nil {
		return err
	}
	// chat.colors: the styles of chat's own lines (tool calls, results, plans). The
	// block is validated by chat, which knows the elements and the color syntax.
	colors, err := appconfig.ChatColors()
	if err != nil {
		return err
	}
	modelOptions := make([]chat.ModelOption, 0, len(runtime.ModelOptions()))
	for _, option := range runtime.ModelOptions() {
		modelOptions = append(modelOptions, chat.ModelOption{Provider: option.Provider, Model: option.Model,
			Thinking: option.Thinking, ContextWindow: option.ContextWindow, MaxOutputTokens: option.MaxOutputTokens})
	}
	modelSwitch := func(ctx context.Context, sessionID, ref string) (chat.ModelOption, error) {
		option, err := runtime.SwitchModel(ctx, sessionID, ref)
		if err != nil {
			return chat.ModelOption{}, err
		}
		return chat.ModelOption{Provider: option.Provider, Model: option.Model, Thinking: option.Thinking,
			ContextWindow: option.ContextWindow, MaxOutputTokens: option.MaxOutputTokens}, nil
	}
	// Resident context warnings (rules truncated, soft thresholds crossed,
	// skipped or shadowed skills): chat says each once at session start. run and
	// ACP log the same facts in wiring.Open instead.
	var contextNotices []string
	if runtime.Resident != nil {
		report := runtime.Resident(ctx)
		contextNotices = wiring.ContextNotices(runtime.Translator, report.Context, report.Skills)
	}
	// :skills and :context read the runtime's skill registry and its resident
	// context measurement; chat only renders them, so the numbers stay those of
	// the manifest and the start notice.
	chatSkills := chatSkillInfos(runtime.Skills)
	contextParts := chatContextParts(runtime.ContextReport)
	// The protected settings of the config file changed since the user last
	// confirmed them: the banner shows it and the snapshot advances once it was
	// shown, so the next start compares against what they have seen.
	protected := runtime.ProtectedState()
	var protectedChange appconfig.ProtectedChange
	var protectedPath string
	var onBannerShown func()
	if protected != nil {
		protectedChange, protectedPath = protected.Change, protected.Path
		onBannerShown = func() {
			if err := protected.Advance(); err != nil {
				slog.Warn("advance the protected settings snapshot", "err", err)
			}
		}
	}
	return chat.Run(ctx, runtime.Runner, chat.Options{
		SessionID: opts.SessionID, ResumeID: opts.ResumeID, Takeover: opts.Takeover, FromID: opts.FromID,
		ContextNotices: contextNotices, Skills: chatSkills, ContextParts: contextParts,
		ProtectedChange: protectedChange, ProtectedPath: protectedPath, OnBannerShown: onBannerShown,
		Translator: runtime.Translator,
		Asker:      runtime.Asker, WriteTools: runtime.WriteTools, ApprovalMode: string(runtime.ApprovalMode),
		Thinking: runtime.Thinking, ContextWindow: runtime.ContextWindow,
		Markdown:       appconfig.ChatMarkdownEnabled(),
		Spinner:        appconfig.ChatSpinnerEnabled(),
		AgentProgress:  agentProgress,
		HighlightInput: appconfig.ChatHighlightInputEnabled(),
		Steering:       appconfig.ChatSteeringEnabled(),
		// Ctrl+Enter as a newline inside the input line (chat.win32_input_mode): auto
		// asks for win32-input-mode in Windows Terminal only.
		Win32InputMode: win32InputMode,
		// The palette of the markdown rendering (chat.theme/SUGA_THEME): auto picks
		// light for a light terminal background, dark otherwise. Colors styles chat's
		// own lines (chat.colors) on that palette.
		Theme:         theme,
		Colors:        colors,
		TerminalTitle: appconfig.ChatTerminalTitleEnabled(),
		// The metrics line under the turn status (chat.status_metrics).
		StatusMetrics:   appconfig.ChatStatusMetricsEnabled(),
		ThinkingPreview: appconfig.ChatThinkingPreviewEnabled(),
		// What a file tool changed (chat.diff / chat.diff_lines): the diff under the
		// tool result, before an approval question and with :diff. The change itself
		// comes from the runner's tool_call events, which wiring turns on for chat.
		Diff:      appconfig.ChatDiffEnabled(),
		DiffLines: diffLines,
		// Code blocks (:code, chat.code_*): highlighting by the fence's language
		// and the fold limit that names the :code command.
		CodeHighlight: appconfig.ChatCodeHighlightEnabled(),
		CodeMaxLines:  codeMaxLines,
		IdleAfter:     idle.After, IdleMinRatio: idle.MinRatio,
		Tasks: taskManager, TaskWake: taskWake, StopBackground: sugahooks.StopBackground(), Notify: notify, NotifyAfter: notifyAfter,
		ModelOptions: modelOptions, ModelSwitch: modelSwitch,
		SetupSession: opts.setupSession,
		// The session's added directories (:add-dir/:dirs/:rm-dir): the handle
		// shares the metadata and the set the tools read with ApplyAddDirs.
		Dirs: runtime.SessionAddDirs(),
		// :image / Alt+V (design 0.3): the view_image pipeline and the live vision
		// gate of the runtime, so a refusal follows a :model switch.
		ReadImage: runtime.ReadImage, Vision: runtime.VisionGate(),
		// Alt+V (design 0.3): the same pipeline behind :image, over the clipboard.
		PasteImage: runtime.PasteImageCallback(),
		// The local commands of the prompt (!cmd / !!cmd): the same shell and
		// workspace the shell tools use, and no turn of their own.
		Local: runtime.LocalCommands(),
		// The PreToolUse hook (hooks.pre_tool_use.tools) gates every tool call
		// through the approval layer, which decides on the arguments it rewrote.
		SetCallRewriter: runtime.SetCallRewriter,
		// :bg starts a read-only fork of this conversation in the background; nil
		// (agents disabled) leaves the command saying so.
		StartFork: runtime.StartFork,
	}, stdin, stdout, stderr, hooks)
}

// chatSkillInfos adapts the runtime's skill listing to chat's own type (chat
// does not import wiring): nil in, nil out, so :skills stays unavailable rather
// than listing nothing.
func chatSkillInfos(list func() []wiring.SkillInfo) func() []chat.SkillInfo {
	if list == nil {
		return nil
	}
	return func() []chat.SkillInfo {
		infos := list()
		out := make([]chat.SkillInfo, 0, len(infos))
		for _, info := range infos {
			out = append(out, chat.SkillInfo{Name: info.Name, Description: info.Description,
				Source: info.Source, Path: info.Path, AlwaysLoad: info.AlwaysLoad})
		}
		return out
	}
}

// chatContextParts adapts the runtime's context composition to chat's own type
// (see chatSkillInfos); nil in, nil out.
func chatContextParts(report func(context.Context) wiring.ContextReport) func(context.Context) chat.ContextReport {
	if report == nil {
		return nil
	}
	return func(ctx context.Context) chat.ContextReport {
		rep := report(ctx)
		out := chat.ContextReport{Deferred: rep.Deferred, Loaded: rep.Loaded}
		for _, part := range rep.Parts {
			converted := chat.ContextPart{Name: part.Name, Bytes: part.Bytes, Tokens: part.Tokens, Note: part.Note}
			for _, file := range part.Files {
				converted.Files = append(converted.Files, chat.ContextFile{Path: file.Path, Bytes: file.Bytes,
					Truncated: file.Truncated, Included: file.Included})
			}
			out.Parts = append(out.Parts, converted)
		}
		return out
	}
}

// RunPersonalChat gives the terminal REPL the same persistent session engine as run mode.
func RunPersonalChat(ctx context.Context, args []string) error {
	return RunPersonalCLI(ctx, "chat", args, os.Stdin, os.Stdout, os.Stderr)
}

package chat

import (
	"fmt"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/output/termtext"
)

// noticeSink is where the terminal front end prints a formatted notice. The
// sinks are the writers the lines always went to, so the screen stays as it was.
type noticeSink int

const (
	// sinkNone prints nothing (an empty hook notice).
	sinkNone noticeSink = iota
	// sinkHint is the renderer's gray hint line.
	sinkHint
	// sinkExternal is the renderer's magenta line for input from elsewhere.
	sinkExternal
	// sinkNotice is the renderer's plain informational line.
	sinkNotice
	// sinkWriter is the front end's error/status writer (stderr or the
	// steer-aware error writer).
	sinkWriter
	// sinkSteerWaiting and sinkSteerDelivered are the renderer's lines for an
	// inserted message that waits for / was carried by a model request.
	sinkSteerWaiting
	sinkSteerDelivered
	// sinkInput is the input source, the writer that keeps the input line intact.
	sinkInput
)

// idleMark prefixes every idle consolidation line, so they stand out from the
// other chat hints (the Ctrl-C hint, the config notes). A single-width rune,
// like the ❯ prompt and the ▣ answer prefix.
const idleMark = "✦ "

// formattedNotice is the text of one notice and where it goes.
type formattedNotice struct {
	sink noticeSink
	text string
}

// formatNotice turns a host notice into the line chat always printed for it.
// The words are moved here unchanged from the places that used to print them.
func formatNotice(t i18n.Translator, n host.Notice) formattedNotice {
	tr := trOf(t)
	switch n.Kind {
	case host.NoticeDeliveryArrived, host.NoticeTaskFinished:
		return formattedNotice{sinkExternal, noticeStr(n, "text")}
	case host.NoticeSteerReturned:
		count := noticeInt(n, "n")
		if noticeStr(n, "form") == "hint" {
			return formattedNotice{sinkHint, tr.T("status.steering.back_hint", map[string]any{"count": count})}
		}
		return formattedNotice{sinkNotice, noticeStr(n, "lead") + steerBackNotice(tr, count)}
	case host.NoticeHookNotice:
		text := noticeStr(n, "text")
		if text == "" {
			return formattedNotice{}
		}
		sink := sinkWriter
		if noticeStr(n, "via") == "input" {
			sink = sinkInput
		}
		return formattedNotice{sink, termtext.Clean(text)}
	case host.NoticeIdleStatus:
		switch noticeStr(n, "state") {
		case "running":
			return formattedNotice{sinkHint, idleMark + tr.T("status.idle.running")}
		case "done":
			return formattedNotice{sinkHint, idleMark + tr.T("status.idle.done", map[string]any{"before": noticeInt(n, "before"), "after": noticeInt(n, "after")})}
		default:
			return formattedNotice{sinkHint, idleMark + tr.T("status.idle.failed", map[string]any{"error": truncateLine(noticeStr(n, "error"), resultSummaryLimit)})}
		}
	case host.NoticeCompaction:
		return formattedNotice{sinkInput, fmt.Sprintf("Compacted context: ~%d -> ~%d tokens (estimate)", noticeInt(n, "before"), noticeInt(n, "after"))}
	case host.NoticeTakenOver:
		return formattedNotice{sinkWriter, tr.T("status.session.taken_over", map[string]any{"pid": n.Args["by"]})}
	case host.NoticeRegisterFailed:
		return formattedNotice{sinkWriter, tr.T("status.session.socket_failed", map[string]any{"error": noticeStr(n, "error")})}
	case host.NoticeExitWarning:
		return formattedNotice{sinkWriter, exitWarningText(n)}
	case host.NoticeTookOver:
		return formattedNotice{sinkWriter, tr.T("status.session.took_over", n.Args)}
	case host.NoticeInteractiveMarkFailed:
		return formattedNotice{sinkWriter, fmt.Sprintf("warning: record interactive use of %s: %s", noticeStr(n, "session"), noticeStr(n, "error"))}
	case host.NoticeNameSaveFailed:
		return formattedNotice{sinkWriter, tr.T("status.session.name_save_failed", map[string]any{"name": noticeStr(n, "name"), "error": noticeStr(n, "error")})}
	case host.NoticeNameTaken:
		return formattedNotice{sinkWriter, tr.T("status.session.name_taken", map[string]any{"stored": noticeStr(n, "stored"), "name": noticeStr(n, "name")})}
	case host.NoticeSessionQueued:
		return formattedNotice{sinkHint, sessionQueuedHintWithTranslator(t, noticeStr(n, "from_name"), noticeInt(n, "hops"))}
	case host.NoticeSteerWaiting:
		return formattedNotice{sinkSteerWaiting, noticeStr(n, "text")}
	case host.NoticeSteerDelivered:
		return formattedNotice{sinkSteerDelivered, noticeStr(n, "text")}
	case host.NoticeSteerFull:
		return formattedNotice{sinkHint, tr.T("status.steering.full")}
	case host.NoticeLostReply:
		// The line chat prints when a reply that arrived while the Stop wait was
		// interrupted joins the next turn (text already cut by the host).
		return formattedNotice{sinkWriter, "Note: delivering hook reply received while interrupting: " + noticeStr(n, "text")}
	case host.NoticeStopBackgroundFailed:
		// No task slot (tasks.max_running) for the background Stop hook: the host
		// waits at the prompt as before.
		return formattedNotice{sinkNotice, tr.T("status.stop_hook.background_failed", map[string]any{"error": noticeStr(n, "error")})}
	case host.NoticeTitle:
		// Nothing is printed: the title only moves the terminal title
		// (termFrontend.Notice).
		return formattedNotice{}
	}
	return formattedNotice{}
}

// exitWarningText is the line for one of the six warnings chat prints on exit.
func exitWarningText(n host.Notice) string {
	count := noticeInt(n, "n")
	switch noticeStr(n, "what") {
	case host.ExitDiscardedQueue:
		return fmt.Sprintf("Warning: %d queued message(s) were discarded on exit and not run.", count)
	case host.ExitHeldSession:
		return fmt.Sprintf("Warning: %d session message(s) were still waiting for your next input on exit.", count)
	case host.ExitFollowUps:
		return fmt.Sprintf("Warning: %d queued follow-up message(s) were not run on exit.", count)
	case host.ExitSteersDropped:
		return fmt.Sprintf("Warning: %d inserted message(s) were not run on exit.", count)
	case host.ExitLocalContext:
		return "Warning: local command results (!!) were not sent to the model and were discarded."
	case host.ExitLostReply:
		return "Warning: hook reply was not delivered: " + termtext.Clean(noticeStr(n, "text"))
	}
	return ""
}

// noticeStr reads a string argument ("" when absent).
func noticeStr(n host.Notice, key string) string {
	s, _ := n.Args[key].(string)
	return s
}

// noticeInt reads an int argument (0 when absent).
func noticeInt(n host.Notice, key string) int {
	i, _ := n.Args[key].(int)
	return i
}

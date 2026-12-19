package output

import (
	"io"
	"time"

	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/output/termtext"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/chatui"
)

// LiveText prints a turn's text deltas as they stream in. Each model message
// ends on its own line, so commentary before a tool call and the final answer
// do not run together. What the stream does (line buffering, markdown
// rendering, the message prefix) is chatui.LiveText; this type only adapts
// personal events onto it and keeps the host translator for RetryNotice.
type LiveText struct {
	inner      *chatui.LiveText
	translator i18n.Translator
}

// NewLiveText returns a LiveText writing to w.
func NewLiveText(w io.Writer) *LiveText {
	return &LiveText{inner: chatui.NewLiveText(w)}
}

// NewPrefixedLiveText marks each model message with prefix (chat uses "▣ ").
func NewPrefixedLiveText(w io.Writer, prefix string) *LiveText {
	return &LiveText{inner: chatui.NewPrefixedLiveText(w, prefix)}
}

// SetMarkdown renders the streamed text as terminal markdown, line by line,
// instead of printing the deltas as they are (chat). color styles the rendered
// lines; without it the markers are still replaced, but nothing is colored.
func (l *LiveText) SetMarkdown(color bool) { l.inner.SetMarkdown(color) }

// SetTranslator installs the host UI catalog of the notices this text prints
// itself (the retry line through RetryNotice, the folded-code line of the
// markdown renderer); nil keeps the historical Chinese text.
func (l *LiveText) SetTranslator(tr i18n.Translator) {
	l.translator = tr
	l.inner.SetTranslator(tr)
}

// SetWholeLines makes the streamed text wait for line ends: only complete lines
// are written, the unfinished rest stays buffered until its newline or the end of
// the message (closeLine). chat turns it on while it keeps an input line on screen
// during a turn (chat.steering): the line editor repaints its line after every
// write, so a partial line would be left on screen next to the line being edited.
// With markdown on the renderer is already line based; it then prints the message
// prefix itself, since the prefix may not leave as a write of its own.
func (l *LiveText) SetWholeLines(on bool) { l.inner.SetWholeLines(on) }

// SetCode configures the code blocks of the markdown renderer: highlighting by
// the fence's language, the fold limit of a block (chat.code_*) and the terminal
// width a table is kept within. A LiveText without markdown rendering ignores it.
func (l *LiveText) SetCode(highlight bool, maxLines, width int) {
	l.inner.SetCode(highlight, maxLines, width)
}

// SetMarkdownTheme picks the palette the markdown renderer paints with
// (chat.theme: "dark" or "light"; anything else keeps the dark default). A
// LiveText without markdown rendering ignores it.
func (l *LiveText) SetMarkdownTheme(theme string) { l.inner.SetMarkdownTheme(theme) }

// CodeBlocks returns the code blocks of the most recent rendered message, for
// chat's :code command (nil without markdown rendering).
func (l *LiveText) CodeBlocks() []chatui.CodeBlock { return l.inner.CodeBlocks() }

// Handle prints a text delta or closes the line on message_stop; it reports
// whether the event was a streaming event. Retry closes the incomplete line so
// a restarted message gets its prefix again (the caller prints RetryNotice).
func (l *LiveText) Handle(event personal.Event) bool {
	switch event.Kind {
	case string(agentcore.StreamEventTextDelta):
		return l.inner.Handle(chatui.StreamEvent{Kind: chatui.StreamTextDelta, Text: event.Text})
	case string(agentcore.StreamEventMessageStop):
		return l.inner.Handle(chatui.StreamEvent{Kind: chatui.StreamMessageStop})
	case string(agentcore.StreamEventRetry):
		return l.inner.Handle(chatui.StreamEvent{Kind: chatui.StreamRetry, Text: event.Text})
	}
	return false
}

// RetryNotice is the one-line notice for a "retry" event; tr is the
// startup-resolved host catalog.
func RetryNotice(tr i18n.Translator, event personal.Event) string {
	info := event.Retry
	if info == nil {
		info = &personal.RetryInfo{}
	}
	t := trOrFallback(tr)
	line := t.T("host.retry.notice", map[string]any{
		"error":   termtext.Clean(event.Text),
		"wait":    info.Wait.Round(100 * time.Millisecond).String(),
		"attempt": info.Attempt,
	})
	if info.Restart {
		line += t.T("host.retry.restart")
	}
	return line
}

// Answer prints the final text of a turn that was not streamed: with markdown on
// it goes through the renderer of the streamed text (a multi-line answer would
// otherwise show its raw markers), otherwise the prefix and the text are one line.
// The prefix goes out with a line whoever owns it: the markdown renderer while
// whole lines are on (it may not leave as a write of its own), this text
// otherwise.
func (l *LiveText) Answer(text string) { l.inner.Answer(text) }

// Finish ends the turn's output and reports whether anything was streamed.
func (l *LiveText) Finish() bool { return l.inner.Finish() }

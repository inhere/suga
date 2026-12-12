package chat

import (
	"strings"
	"unicode"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/chatui/termtext"
)

// thinkingTailRunes is how many characters of the newest thinking text the
// renderer keeps: only the tail can ever fit on the waiting line, so memory
// does not grow with a long thought.
const thinkingTailRunes = 200

// thinkingTail keeps the newest part of the thinking text as one clean line:
// control characters and escape sequences removed (the text comes from a
// model), every run of whitespace (newlines included) a single space.
type thinkingTail struct {
	cleaner  termtext.Cleaner
	runes    []rune
	lastSpce bool
}

// add appends a thinking delta.
func (t *thinkingTail) add(delta string) {
	for _, r := range t.cleaner.Write(delta) {
		switch {
		case unicode.IsSpace(r):
			if len(t.runes) == 0 || t.lastSpce {
				continue // no leading space, no double space
			}
			r, t.lastSpce = ' ', true
		case unicode.IsControl(r):
			continue
		default:
			t.lastSpce = false
		}
		t.runes = append(t.runes, r)
	}
	if over := len(t.runes) - thinkingTailRunes; over > 0 {
		t.runes = append(t.runes[:0], t.runes[over:]...)
	}
}

// text is the kept tail without a leading or trailing space.
func (t *thinkingTail) text() string { return strings.TrimSpace(string(t.runes)) }

// reset forgets everything: the next thought starts afresh.
func (t *thinkingTail) reset() { *t = thinkingTail{} }

// noteThinking handles a reasoning_delta event: the text only ever reaches the
// waiting line (never the scrollback), and its estimated tokens count towards
// the tokens shown there. The spinner redraws on its own tick, so dense deltas
// do not cause a redraw each.
func (r *Renderer) noteThinking(event personal.Event) {
	if event.Text == "" {
		return
	}
	r.streamedOutputTokens += estimateStreamTokens(event.Text)
	tail := ""
	if r.opts.ThinkingPreview {
		r.thinking.add(event.Text)
		tail = r.thinking.text()
	}
	r.spin.SetThinking(r.streamedOutputTokens, tail)
}

// endThinkingText takes the thinking text off the waiting line when the model
// moves on (answer text, a tool call, a retry, the end of the turn).
func (r *Renderer) endThinkingText() {
	r.thinking.reset()
	r.spin.ClearThinking()
}

// isReasoningDelta reports whether event is a thinking increment.
func isReasoningDelta(event personal.Event) bool {
	return event.Kind == string(agentcore.StreamEventReasoningDelta)
}

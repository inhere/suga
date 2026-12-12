package chat

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/chatui"
)

// statusRow is a StatusSetter that remembers the frames written to it.
type statusRow struct {
	mu   sync.Mutex
	rows []string
}

func (s *statusRow) SetStatus(v string) {
	s.mu.Lock()
	s.rows = append(s.rows, v)
	s.mu.Unlock()
}

func (s *statusRow) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rows) == 0 {
		return ""
	}
	return s.rows[len(s.rows)-1]
}

// thinkingRenderer is a renderer whose waiting line is the status row of width
// columns (0: width unknown).
func thinkingRenderer(t *testing.T, width int, preview bool) (*Renderer, *statusRow, *spinnerClock, *syncOutput) {
	t.Helper()
	plainColor(t)
	row := &statusRow{}
	opts := enabledOptions()
	opts.Status, opts.InputLineUp, opts.ThinkingPreview = row, true, preview
	opts.HighlightWidth = func() int { return width }
	r, out, clock := newSpinnerRenderer(t, opts)
	r.BeginTurn()
	r.startThinking()
	return r, row, clock, out
}

// frame delivers one tick and waits until the status row shows want.
func frame(t *testing.T, row *statusRow, clock *spinnerClock, want string) {
	t.Helper()
	clock.tick(100 * time.Millisecond)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(row.last(), want) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("status row %q does not contain %q", row.last(), want)
}

func reasoning(text string) personal.Event {
	return personal.Event{Kind: "reasoning_delta", Text: text}
}

func TestRendererThinkingPreview(t *testing.T) {
	t.Run("tokens and the newest text show on the status row, nothing in the scrollback", func(t *testing.T) {
		r, row, clock, out := thinkingRenderer(t, 80, true)
		r.Handle(reasoning("let me\n  think\tabout it"))
		frame(t, row, clock, "let me think about it")
		assert.StrContains(t, row.last(), "思考中…")
		assert.StrContains(t, row.last(), " tokens · let me think about it")
		assert.NotContains(t, row.last(), "· 0 tokens")
		assert.NotContains(t, out.String(), "think")
		r.endThinking()
	})

	t.Run("control characters and escape sequences are removed", func(t *testing.T) {
		r, row, clock, _ := thinkingRenderer(t, 80, true)
		r.Handle(reasoning("a\x1b[31mred\x1b[0m\x07 b"))
		frame(t, row, clock, "ared b")
		assert.NotContains(t, row.last(), "\x1b[3")
		assert.NotContains(t, row.last(), "\x07")
		r.endThinking()
	})

	t.Run("the line is cut to the width from the left, CJK counts two columns", func(t *testing.T) {
		r, row, clock, _ := thinkingRenderer(t, 40, true)
		r.Handle(reasoning(strings.Repeat("思考", 30) + "结尾"))
		frame(t, row, clock, "结尾")
		line := row.last()
		assert.Lt(t, chatuiWidth(line), 40) // at most width-1 columns
		assert.StrContains(t, line, "· …")
		r.endThinking()
	})

	t.Run("the kept tail stays bounded", func(t *testing.T) {
		r, _, _, _ := thinkingRenderer(t, 80, true)
		for i := 0; i < 50; i++ {
			r.Handle(reasoning(strings.Repeat("x", 100)))
		}
		assert.Eq(t, thinkingTailRunes, len(r.thinking.runes))
		r.endThinking()
	})

	t.Run("tokens grow with the thinking and keep growing with the answer", func(t *testing.T) {
		r, row, clock, _ := thinkingRenderer(t, 80, true)
		r.Handle(reasoning(strings.Repeat("思", 100)))
		frame(t, row, clock, "· 100 tokens")
		r.Handle(personal.Event{Kind: "text_delta", Text: strings.Repeat("字", 20)})
		frame(t, row, clock, "· 120 tokens")
		assert.NotContains(t, row.last(), "思思")
		r.endThinking()
	})

	t.Run("answer text, a tool call and the turn end clear the text", func(t *testing.T) {
		cases := map[string]func(r *Renderer){
			"text": func(r *Renderer) { r.Handle(personal.Event{Kind: "text_delta", Text: "hi"}) },
			"tool": func(r *Renderer) { r.Handle(personal.Event{Kind: "tool_call", ToolName: "file_read"}) },
			"end":  func(r *Renderer) { r.Finish() },
		}
		for name, step := range cases {
			t.Run(name, func(t *testing.T) {
				r, row, clock, _ := thinkingRenderer(t, 80, true)
				r.Handle(reasoning("secret thoughts"))
				frame(t, row, clock, "secret thoughts")
				step(r)
				if name == "end" {
					assert.Eq(t, "", row.last())
				} else {
					clock.tick(100 * time.Millisecond)
					time.Sleep(20 * time.Millisecond)
					assert.NotContains(t, row.last(), "secret")
				}
				assert.Eq(t, "", r.thinking.text())
				r.endThinking()
			})
		}
	})

	t.Run("a new request starts a new thought", func(t *testing.T) {
		r, row, clock, _ := thinkingRenderer(t, 80, true)
		r.Handle(reasoning("first"))
		frame(t, row, clock, "first")
		r.Handle(personal.Event{Kind: "tool_call", ToolName: "file_read"})
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "file_read"})
		r.Handle(reasoning("second"))
		frame(t, row, clock, "second")
		assert.NotContains(t, row.last(), "first")
		r.endThinking()
	})

	t.Run("thinking_preview off shows only the tokens", func(t *testing.T) {
		r, row, clock, _ := thinkingRenderer(t, 80, false)
		r.Handle(reasoning(strings.Repeat("思", 50)))
		frame(t, row, clock, "· 50 tokens")
		assert.NotContains(t, row.last(), "思思")
		r.endThinking()
	})

	t.Run("an unknown width shows only the tokens", func(t *testing.T) {
		r, row, clock, _ := thinkingRenderer(t, 0, true)
		r.Handle(reasoning("abcd"))
		frame(t, row, clock, "· 1 tokens")
		assert.NotContains(t, row.last(), "abcd")
		r.endThinking()
	})
}

// chatuiWidth is the display width of s in columns.
func chatuiWidth(s string) int { return len([]rune(s)) + countWide(s) }

func countWide(s string) int {
	n := 0
	for _, r := range s {
		if r > 0x2e80 {
			n++
		}
	}
	return n
}

func TestTailFit(t *testing.T) {
	t.Run("fits as is", func(t *testing.T) { assert.Eq(t, "abc", chatui.TailFit("abc", 3)) })
	t.Run("keeps the newest, ellipsis first", func(t *testing.T) { assert.Eq(t, "…fgh", chatui.TailFit("abcdefgh", 4)) })
	t.Run("wide characters", func(t *testing.T) {
		// room 5: "…" (1) + two wide characters (4)
		assert.Eq(t, "…三四", chatui.TailFit("一二三四", 5))
		assert.Eq(t, "…四", chatui.TailFit("一二三四", 4))
	})
}

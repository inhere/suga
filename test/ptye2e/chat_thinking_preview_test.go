//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestChatThinkingPreview (suga-dt57): while the model thinks, the waiting line
// (the status row above the input line by default, a row of its own with
// chat.steering off) shows a non-zero token count and the newest part of the
// thinking text; the text never reaches the scrollback, and the line is gone
// once the answer starts. chat.thinking_preview: false keeps only the tokens.
func TestChatThinkingPreview(t *testing.T) {
	binary := buildSuga(t)
	const thought = "先分析需求再规划步骤 THOUGHT_HEAD_MARK 然后逐项核对再逐项核对继续逐项核对反复逐项核对仔细逐项核对 THOUGHT_TAIL_MARK"

	run := func(t *testing.T, extra string, wantText bool) {
		fake := &fakeLLM{Delay: time.Millisecond, Reply: "SMOKE_THINK_REPLY", Reasoning: thought,
			ReasoningChunk: 5, ReasoningGap: 30 * time.Millisecond, ReasoningHold: 6 * time.Second}
		server := httptest.NewServer(fake)
		defer server.Close()
		work := filepath.Join(t.TempDir(), "ws")
		if err := os.MkdirAll(work, 0o700); err != nil {
			t.Fatal(err)
		}
		s, _ := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: work, URL: server.URL, Color: true, Extra: extra})
		mark := s.Mark()
		expect(t, s, `Suga chat · fake/m1`, mark)
		expect(t, s, `❯ `, mark)
		s.SendLine("想一想")

		tokens := regexp.MustCompile(`思考中….*[1-9]\d*tokens`)
		check(t, "thinking tokens are non-zero", waitScreen(s, 100, tokens, 15*time.Second))
		if wantText {
			untilScreen(t, s, 100, "the newest thinking text is on the waiting line", `tokens·.*THOUGHT_TAIL_MARK`)
			// The cut keeps the newest part: the head of the long text is gone.
			check(t, "cut from the left", !strings.Contains(screenText(s, 100), "THOUGHT_HEAD_MARK"))
		} else {
			time.Sleep(500 * time.Millisecond)
			check(t, "no thinking text with chat.thinking_preview off", !strings.Contains(screenText(s, 100), "THOUGHT_"))
		}
		// The text is only ever on that line: the scrollback above has none of it.
		check(t, "thinking text is not in the scrollback", !strings.Contains(strings.Join(screenRows(s, 100)[:2], ""), "THOUGHT_"))

		check(t, "the answer arrives", waitScreen(s, 100, regexp.MustCompile(`SMOKE_THINK_REPLY`), 20*time.Second))
		time.Sleep(300 * time.Millisecond)
		screen := screenText(s, 100)
		check(t, "the thinking text is gone with the answer", !strings.Contains(screen, "THOUGHT_"))
		check(t, "the waiting line is gone", !strings.Contains(screen, "思考中"))
	}

	t.Run("status row above the input line", func(t *testing.T) { run(t, "", true) })
	t.Run("a row of its own (steering off)", func(t *testing.T) { run(t, "chat:\n  steering: false\n", true) })
	t.Run("thinking_preview off shows tokens only", func(t *testing.T) {
		run(t, "chat:\n  thinking_preview: false\n", false)
	})
}

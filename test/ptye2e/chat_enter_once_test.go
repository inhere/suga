//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestChatEnterReportsOnce: one Enter press sends the line once, whatever bytes
// the terminal spells it with. A terminal that reports the press twice - the
// win32-input-mode record of the key and the plain byte of the same press - used
// to give the line editor a second, empty submit, which it echoed as one more
// blank input row above the live prompt (xhen-kk95, suga-p15k).
//
// The check reads the screen model, not the byte stream: the reported extra blank
// line is a bare prompt row above the live one, and a repaint (ConPTY above all)
// rewrites rows with cursor moves, so the bytes no longer spell out what the
// terminal shows.
func TestChatEnterReportsOnce(t *testing.T) {
	binary := buildSuga(t)
	cases := []struct {
		name  string
		win32 bool   // chat.win32_input_mode on: the terminal reports records
		enter string // the bytes Enter arrives as
	}{
		// CR is Enter on a raw terminal (a Linux pty, ConPTY).
		{name: "cr", enter: "\r"},
		// CRLF is Enter of a console that hands a cooked line over; the pump drops
		// the LF that belongs to the CR before it.
		{name: "crlf", enter: "\r\n"},
		// A win32-input-mode record pair followed by the CR of the same press: the
		// shape the issue reports on Windows Terminal.
		{name: "win32record", win32: true, enter: win32Enter + "\r"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeLLM{Mode: "text", Delay: 100 * time.Millisecond, Reply: "完成"}
			server := httptest.NewServer(fake)
			defer server.Close()
			extra := ""
			if tc.win32 {
				extra = "chat:\n  win32_input_mode: on\n"
			}
			s, _ := startChatOpts(t, binary, chatOpts{
				Home: t.TempDir(), Work: t.TempDir(), URL: server.URL, Extra: extra,
			})
			mark := s.Mark()
			if tc.win32 {
				// The records only count as keys while the editor asked for them.
				expectRaw(t, s, `\x1b\[\?9001h`, len(s.RawText()))
			}
			expect(t, s, `❯ `, mark)

			// Type the line and send it with this case's Enter.
			turnMark := s.Mark()
			text := "enter-once-" + tc.name
			if tc.win32 {
				s.Send(win32Text(text))
			} else {
				s.Send(text)
			}
			s.Send(tc.enter)
			waitTurnEnd(t, s, turnMark)
			check(t, "the model got the line once", countUserWith(fake, text) == 1)
			promptReady(t, s, turnMark)
			// The spinner's last frame and the summary line are writes of their own;
			// the prompt is painted after them.
			time.Sleep(300 * time.Millisecond)

			rows := screenRows(s, 100)
			if len(rows) == 0 {
				t.Fatalf("the screen is empty")
			}
			// The live input row is the last row, with nothing typed on it.
			check(t, "the input row is the last row",
				strings.TrimRight(rows[len(rows)-1], " ") == promptOnly)
			// One bare input row only, the live one: a second one is the echo of the
			// empty submit of a duplicate Enter. The turn's own read draws the steer
			// prompt ("↳"), so that row counts as an input row too - a leftover of it
			// is the same extra blank line.
			bare := 0
			for _, row := range rows {
				if row == promptOnly || row == strings.TrimRight(steerPrompt, " ") {
					bare++
				}
			}
			if !check2(t, "one Enter leaves one bare input row", bare == 1) {
				t.Logf("bare input rows = %d, screen rows %q", bare, rows)
			}
			// The sent line is on screen as the echo of what was typed.
			check(t, "the sent line is on screen",
				strings.Contains(strings.Join(rows, "\n"), promptOnly+" "+text))
		})
	}
}

// promptOnly is chat's input prompt as a row reads with nothing typed on it (the
// trailing space of the prompt is trimmed off a row).
const promptOnly = "❯"

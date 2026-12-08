//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestChatEnterReportsOnce: one Enter press sends the line once, whatever the
// terminal makes of it. A console ends a typed line with CRLF, and with
// chat.win32_input_mode on the two halves arrive as records of their own: Enter
// for the CR, Ctrl+Enter for the LF. The line editor read the second one as a line
// break, which put an empty row into the input right after the submit had emptied
// it - the reported extra blank line in the input (xhen-kk95, suga-p15k).
//
// The check reads the screen model, not the byte stream: a repaint (ConPTY above
// all) rewrites rows with cursor moves, so the bytes no longer spell out what the
// terminal shows, and "the input line is one row" is what the issue is about.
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
		// The record of one press: what Windows Terminal sends while the mode is on.
		{name: "win32record", win32: true, enter: win32Enter},
		// The same CRLF with the mode on: ConPTY reports the CR as Enter and the LF
		// as Ctrl+Enter, so the press arrives as two records.
		{name: "win32crlf", win32: true, enter: "\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The turn takes a while, so its own input line is there to type into.
			fake := &fakeLLM{Mode: "text", Delay: 2 * time.Second, Reply: "完成"}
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
			// The turn reads the input line as well, under the ↳ prompt.
			expect(t, s, `↳ `, turnMark)

			// A character typed now belongs on that input row, next to the prompt: an
			// LF that came with the Enter would have put it on a row of its own.
			if tc.win32 {
				s.Send(win32Text("x"))
			} else {
				s.Send("x")
			}
			if !check2(t, "the input line is one row", waitInputRow(t, s, 100, steerPrompt+"x", 15*time.Second)) {
				t.Logf("screen rows %q", screenRows(s, 100))
			}
			// Ctrl+U drops the character again: it is no message to the running turn.
			if tc.win32 {
				s.Send(win32Press(85, 21, 8, 0, 1))
			} else {
				s.Send("\x15")
			}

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
			// One bare input row only, the live one: another one is the echo of an
			// empty submit or of the line break a second Enter half made.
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

package lineedit

// One Enter press that a console reports as more than one key (suga-p15k,
// xhen-kk95): a console ends a typed line with CRLF, and win32-input-mode reports
// those two halves as Enter and Ctrl+Enter. Read as two keys, the second one put a
// line break into the input line right after the submit - one more blank row.

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestWin32EnterReportedTwice: one Enter press that a console reports as CRLF
// submits the line once, without a line break of its own in the next input line.
func TestWin32EnterReportedTwice(t *testing.T) {
	cases := []struct {
		name, input string
		want        []string
	}{
		// The LF half as the pump drops it on a plain terminal, and as
		// win32-input-mode reports it (a Ctrl+Enter record).
		{name: "record then CR", input: win32Text("ab") + win32Enter + "\r", want: []string{"ab"}},
		{name: "record then LF", input: win32Text("ab") + win32Enter + "\n", want: []string{"ab"}},
		{
			name:  "record then the Ctrl+Enter record of the LF",
			input: win32Text("ab") + win32Enter + win32CtrlEnter + win32Text("cd") + win32Enter,
			want:  []string{"ab", "cd"},
		},
		// Ctrl+Enter on its own is the line break inside the input; the LF of the
		// same press must not add a second one.
		{
			name:  "Ctrl+Enter record then its LF",
			input: win32Text("ab") + win32CtrlEnter + "\n" + win32Enter,
			want:  []string{"ab\n"},
		},
		// A byte Enter before the record is a press of its own: the record is what a
		// console reports first (only that order is paired).
		{name: "CR then record", input: win32Text("ab") + "\r" + win32Enter, want: []string{"ab", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tm, mem := newMem("> ", 0)
			tm.SetWin32InputMode(true)
			assert.Eq(t, tc.want, readAll(t, tm, mem, tc.input))
		})
	}
}

// TestEnterTwiceSubmitsTwice: two Enter presses stay two submits - a line, then
// the empty one an Enter on an empty input sends - for a person pressing the key
// twice as well as for a terminal that reports every press as a record and a byte.
func TestEnterTwiceSubmitsTwice(t *testing.T) {
	cases := []struct{ name, input string }{
		{"two CRs", "ab\r\r"},
		{"two records", win32Text("ab") + win32Enter + win32Enter},
		{"two reported pairs", win32Text("ab") + win32Enter + "\r" + win32Enter + "\r"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tm, mem := newMem("> ", 0)
			tm.SetWin32InputMode(true)
			assert.Eq(t, []string{"ab", ""}, readAll(t, tm, mem, tc.input))
		})
	}
}

// TestEnteredByteThenOtherKey: a key between the two reports means they are two
// presses: the byte Enter that follows another key submits as before.
func TestEnteredByteThenOtherKey(t *testing.T) {
	tm, mem := newMem("> ", 0)
	tm.SetWin32InputMode(true)
	// Enter (a record), a typed "b", then a byte Enter: the two are presses of their
	// own, so the second line is "b" - not empty.
	assert.Eq(t, []string{"a", "b"}, readAll(t, tm, mem, win32Text("a")+win32Enter+win32Text("b")+"\r"))
}

// TestRepeatedEnterKeepsDeclaredNewline: a newline the pump declared as text
// (Alt+Enter, a pasted line break) right after an Enter press is a key of its own
// - the input line gets its break - and not the second report of that press.
func TestRepeatedEnterKeepsDeclaredNewline(t *testing.T) {
	feed := &feedingTerm{in: make(chan string, 1), waiting: make(chan struct{}, 1)}
	tm := NewTerminal(feed, "> ")
	tm.SetWin32InputMode(true)
	lines := make(chan string, 2)
	go func() {
		for i := 0; i < 2; i++ {
			line, _ := tm.ReadLine()
			lines <- line
		}
	}()

	waitRead(t, feed.waiting)
	feed.in <- win32Text("ab") + win32Enter
	assert.Eq(t, "ab", readLineWithin(t, lines)) // the record submits the line

	// The next read starts with the newline the pump declares as text (what
	// SetNewlineAsText does for Alt+Enter): the CR after it goes into the line, and
	// the CR at its end submits "\nx".
	waitRead(t, feed.waiting)
	tm.SetNewlineAsText()
	feed.in <- "\rx\r"
	assert.Eq(t, "\nx", readLineWithin(t, lines))
}

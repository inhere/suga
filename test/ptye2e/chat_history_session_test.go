//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"testing"
	"time"
)

// TestChatPTYSmokeHistorySession: under the default session scope Up only walks
// the current session's lines, while Ctrl-R still finds a line an earlier
// session of the same project typed (suga-fvj6). The checks read the screen
// model (inputRow), not the byte stream.
func TestChatPTYSmokeHistorySession(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeChat{mode: "text"})
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	const cols = 100

	// Session A types one line and exits.
	inA := startHistoryChat(t, binary, server.URL, home, work, "session")
	expect(t, inA, `❯ `, inA.Mark())
	inA.SendLine("alpha marker line")
	expect(t, inA, `收到：alpha marker line`, inA.Mark())
	exitChat(t, inA)

	// Session B, same directory: a fresh session with its own line.
	inB := startHistoryChat(t, binary, server.URL, home, work, "session")
	mark := inB.Mark()
	expect(t, inB, `❯ `, mark)
	inB.SendLine("beta marker line")
	replied := inB.Mark()
	expect(t, inB, `收到：beta marker line`, replied)
	promptReady(t, inB, replied)

	// Up reaches B's line; a second Up has nothing older, so A's line never shows.
	inB.Send(upArrow)
	check(t, "Up recalls this session's line", waitInputRow(t, inB, cols, "❯ beta marker line", 15*time.Second))
	inB.Send(upArrow)
	time.Sleep(500 * time.Millisecond)
	check(t, "second Up does not reach the earlier session", inputRow(inB, cols) == "❯ beta marker line")

	// Ctrl-R searches the whole project, so A's line is found.
	inB.Send("\x15") // Ctrl-U empties the recalled line
	inB.Send("\x12") // Ctrl-R
	inB.Send("alpha")
	untilScreen(t, inB, cols, "Ctrl-R finds the earlier session's line", `reverse-i-search.*alpha.*alpha marker line`)
	inB.Send("\x07") // Ctrl-G drops the search
	inB.Send("\x15")
	check(t, "B exits", ctrlCTwice(t, inB) != "")
}

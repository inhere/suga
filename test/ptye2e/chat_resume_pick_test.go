//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// TestChatResumePicker: `suga -r <word>` where the word is no session id opens
// the searchable session picker (suga-vy40). The word matches the title of one
// of two sessions; Enter resumes it, the resume preview shows its last reply
// and the next message continues that session. Rows are read from the screen
// model, not the byte stream.
func TestChatResumePicker(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeChat{mode: "text"})
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	const cols = 100
	opts := chatOpts{Home: home, Work: work, URL: server.URL}

	// Two sessions in the same directory, told apart by the first prompt (title).
	seed := func(prompt string) string {
		s, _ := startChatOpts(t, binary, opts)
		expect(t, s, `❯ `, s.Mark())
		m := s.Mark()
		s.SendLine(prompt)
		expect(t, s, "收到："+prompt, m)
		promptReady(t, s, m)
		return exitChatAsSession(t, s)
	}
	alpha := seed("zqalpha first topic")
	beta := seed("zqbeta second topic")
	check(t, "two different sessions were seeded", alpha != "" && beta != "" && alpha != beta)

	// The root command with -r: the same entry as `suga chat -r`.
	env := chatEnv(t, opts)
	s, _ := startChatIn(t, binary, work, cols, 40, []string{"-r", "zqalpha"}, env)
	if !untilScreen(t, s, cols, "the picker lists the matching session", `zqalpha first topic`) {
		return
	}
	check(t, "the other session is not offered", !strings.Contains(strings.Join(screenRows(s, cols), "\n"), "zqbeta"))
	s.Send("\r") // Enter picks the highlighted row

	// Type only once the chat prompt is on screen: the picker's input backend
	// prefetches pending bytes.
	untilScreen(t, s, cols, "the resumed session shows its last reply", `收到：zqalpha first topic`)
	promptReady(t, s, 0)
	m := s.Mark()
	s.SendLine("follow up")
	until(t, s, "the resumed session answers", `收到：follow up`, m)
	promptReady(t, s, m)
	check(t, "the chat resumed the chosen session", exitChatAsSession(t, s) == alpha)

	events := traceEvents(t, binary, work, env, alpha)
	turns := 0
	for _, e := range events {
		if e["kind"] == "turn" {
			turns++
		}
	}
	check(t, "trace: the picked session now has both turns", turns == 2)
	check(t, "trace: the other session was not touched", func() bool {
		n := 0
		for _, e := range traceEvents(t, binary, work, env, beta) {
			if e["kind"] == "turn" {
				n++
			}
		}
		return n == 1
	}())
}

// turnCount is how many turns the trace of a session records.
func turnCount(t *testing.T, binary, work string, env []string, id string) int {
	t.Helper()
	n := 0
	for _, e := range traceEvents(t, binary, work, env, id) {
		if e["kind"] == "turn" {
			n++
		}
	}
	return n
}

// TestChatResumePickerKeys: filter typing, Down and Esc in the picker (the keys
// a Windows console may deliver differently). Two sessions match the keyword;
// the newer one is the first row.
func TestChatResumePickerKeys(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeChat{mode: "text"})
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	const cols = 100
	opts := chatOpts{Home: home, Work: work, URL: server.URL}
	seed := func(prompt string) string {
		s, _ := startChatOpts(t, binary, opts)
		expect(t, s, `❯ `, s.Mark())
		m := s.Mark()
		s.SendLine(prompt)
		expect(t, s, "收到："+prompt, m)
		promptReady(t, s, m)
		return exitChatAsSession(t, s)
	}
	older := seed("zqpick one older")
	newer := seed("zqpick two newer")
	env := chatEnv(t, opts)
	start := func() *ptytest.Session {
		s, _ := startChatIn(t, binary, work, cols, 40, []string{"-r", "zqpick"}, env)
		return s
	}

	t.Run("filter, Down and Enter resume the second row", func(t *testing.T) {
		s := start()
		if !untilScreen(t, s, cols, "both sessions are listed", `zqpick two newer`) {
			return
		}
		s.Send("pick")
		untilScreen(t, s, cols, "the filter line shows what was typed", `Filter:\s*pick`)
		rows := strings.Join(screenRows(s, cols), "\n")
		check(t, "two rows remain after filtering", strings.Contains(rows, "zqpick two newer") && strings.Contains(rows, "zqpick one older"))
		s.Send("\x1b[B") // Down
		// Let the redraw land before Enter, so Enter acts on the moved cursor.
		time.Sleep(300 * time.Millisecond)
		s.Send("\r")
		untilScreen(t, s, cols, "the second row's session is resumed", `收到：zqpick one older`)
		promptReady(t, s, 0)
		m := s.Mark()
		s.SendLine("follow up")
		until(t, s, "the resumed session answers", `收到：follow up`, m)
		promptReady(t, s, m)
		check(t, "the chat resumed the second row", exitChatAsSession(t, s) == older)
		check(t, "the second row's session gained a turn", turnCount(t, binary, work, env, older) == 2)
		check(t, "the first row's session was not touched", turnCount(t, binary, work, env, newer) == 1)
	})

	t.Run("Esc cancels without starting chat", func(t *testing.T) {
		s := start()
		if !untilScreen(t, s, cols, "the picker is shown", `zqpick two newer`) {
			return
		}
		s.Send("\x1b")
		waitExit(t, s) // exit code 0
		untilScreen(t, s, cols, "the cancelled line is shown", `已取消，未恢复任何会话`)
		check(t, "no chat prompt appeared", !strings.Contains(screenText(s, cols), "Suga chat"))
		check(t, "no session gained a turn", turnCount(t, binary, work, env, older) == 2 && turnCount(t, binary, work, env, newer) == 1)
	})
}

//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"testing"
	"time"
)

// TestChatCtrlZDoesNotExit: Ctrl-Z must not end chat, neither at the prompt nor
// while a turn keeps the steering input line open. On Windows' console Ctrl-Z is
// a zero-byte EOF read while the console stays open; chat has to ignore it.
func TestChatCtrlZDoesNotExit(t *testing.T) {
	binary := buildSuga(t)

	t.Run("at the prompt", func(t *testing.T) {
		server := httptest.NewServer(&fakeChat{mode: "text"})
		defer server.Close()
		s := startChat(t, binary, server.URL, t.TempDir(), t.TempDir())
		mark := s.Mark()
		expect(t, s, `❯ `, mark)
		time.Sleep(300 * time.Millisecond)

		s.Send("\x1a\x1a")
		time.Sleep(300 * time.Millisecond)
		if code := s.Code(); code != nil {
			t.Fatalf("chat exited after Ctrl-Z at the prompt: code=%d; terminal tail:\n%s", *code, tail(s.Text()))
		}

		mark = s.Mark()
		s.SendLine("after")
		expect(t, s, `收到：after`, mark)
		waitTurnEnd(t, s, mark)
		promptReady(t, s, mark)
		s.SendLine(":quit")
		waitExit(t, s)
	})

	t.Run("during a turn", func(t *testing.T) {
		server := httptest.NewServer(&fakeChat{mode: "text", delay: 1200 * time.Millisecond})
		defer server.Close()
		s := startChat(t, binary, server.URL, t.TempDir(), t.TempDir())
		mark := s.Mark()
		expect(t, s, `❯ `, mark)

		mark = s.Mark()
		s.SendLine("first")
		expect(t, s, `↳ `, mark)
		time.Sleep(300 * time.Millisecond)

		s.Send("\x1a")
		time.Sleep(300 * time.Millisecond)
		if code := s.Code(); code != nil {
			t.Fatalf("chat exited after Ctrl-Z during a turn: code=%d; terminal tail:\n%s", *code, tail(s.Text()))
		}

		expect(t, s, `收到：first`, mark)
		waitTurnEnd(t, s, mark)
		promptReady(t, s, mark)
		mark = s.Mark()
		s.SendLine("after")
		expect(t, s, `收到：after`, mark)
		waitTurnEnd(t, s, mark)
		promptReady(t, s, mark)
		s.SendLine(":quit")
		waitExit(t, s)
	})

	t.Run("win32 input mode on", func(t *testing.T) {
		server := httptest.NewServer(&fakeChat{mode: "text"})
		defer server.Close()
		s, _ := startChatOpts(t, binary, chatOpts{
			Home: t.TempDir(), Work: t.TempDir(), URL: server.URL,
			Extra: "chat:\n  markdown: false\n  spinner: false\n  highlight_input: false\n" +
				"  terminal_title: false\n  history: false\n  win32_input_mode: on\n",
		})
		mark := s.Mark()
		expect(t, s, `❯ `, mark)
		time.Sleep(300 * time.Millisecond)

		s.Send("\x1a")
		time.Sleep(300 * time.Millisecond)
		if code := s.Code(); code != nil {
			t.Fatalf("chat exited after Ctrl-Z with win32 input mode: code=%d; terminal tail:\n%s", *code, tail(s.Text()))
		}

		mark = s.Mark()
		s.SendLine("after")
		expect(t, s, `收到：after`, mark)
		waitTurnEnd(t, s, mark)
		promptReady(t, s, mark)
		s.SendLine(":quit")
		waitExit(t, s)
	})
}

//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestChatSlashPrefix: chat commands answer to "/" as well as ":" (suga-5hbe).
// "/help" and "/session -h" run locally and never reach the model, while a line
// that starts with "/" but names no command ("/tmp/x 文件") is an ordinary
// message the model receives. The help shows "/" and ":" still works.
func TestChatSlashPrefix(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 100 * time.Millisecond}
	server := httptest.NewServer(fake)
	defer server.Close()
	s, _ := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: t.TempDir(), URL: server.URL})

	mark := s.Mark()
	expect(t, s, `❯ `, mark)

	mark = s.Mark()
	s.SendLine("/help")
	expect(t, s, `/session`, mark)
	expect(t, s, `/usage`, mark)
	expect(t, s, `仍可用`, mark)
	promptReady(t, s, mark)

	mark = s.Mark()
	s.SendLine("/session -h")
	expect(t, s, `用法：/session`, mark)
	promptReady(t, s, mark)

	// The old spelling keeps working.
	mark = s.Mark()
	s.SendLine(":session -h")
	expect(t, s, `用法：/session`, mark)
	promptReady(t, s, mark)

	// A path-like message is no command: it goes to the model as typed.
	mark = s.Mark()
	s.SendLine("/tmp/x 文件")
	expect(t, s, `tokens · `, mark)
	promptReady(t, s, mark)

	var users []string
	for _, r := range fake.Requests() {
		users = append(users, r.User)
	}
	if len(users) != 1 || !strings.Contains(users[0], "/tmp/x 文件") {
		t.Fatalf("FAIL model requests: want exactly the /tmp/x message, got %q", users)
	}

	// /quit leaves chat like :quit.
	s.SendLine("/quit")
	code, err := s.WaitExit(15 * time.Second)
	if err != nil || code != 0 {
		t.Fatalf("FAIL /quit: exit code %d, err %v", code, err)
	}
}

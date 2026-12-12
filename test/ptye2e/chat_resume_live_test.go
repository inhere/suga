//go:build ptye2e

package ptye2e

import (
	"fmt"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// TestChatResumeLive covers a session another chat process still has open
// (issue suga-rp7p): `--resume` of the same session is refused with the other
// process's details, `--takeover` makes the old chat leave and the new one take
// the session over, and a takeover is refused while the old chat runs a turn.
//
// Checks:
//
//	first chat registers; a second `--resume <id>` is refused (exit != 0) naming the first pid,
//	  its name and the --takeover hint, and the first chat keeps running as the only record
//	`--resume <id> --takeover`: the first chat prints "会话已被 pid N 接管" and exits, the new
//	  chat reaches its prompt and is the only record of the session (pid N)
//	a takeover against a chat that is running a turn is refused (turn reason), nothing exits
func TestChatResumeLive(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeLLM{Mode: "text", Reply: "收到啦", Delay: 4 * time.Second})
	defer server.Close()
	home, work := t.TempDir(), t.TempDir()
	var env []string
	start := func(args ...string) (*ptytest.Session, []string) {
		s, e := startChatOpts(t, binary, chatOpts{Home: home, Work: work, URL: server.URL, Args: args})
		env = e
		return s, e
	}

	first, _ := start()
	m := first.Mark()
	until(t, first, "first: prompt", `❯`, m)
	banner := chatSessionID.FindStringSubmatch(first.Text())
	if !check2(t, "first: session id", banner != nil) {
		return
	}
	sid := banner[1]
	firstPID := chatPID(t, binary, work, env, sid)

	// Plain resume while the first chat is open: refused, nothing registered twice.
	second, _ := start("--resume", sid)
	check(t, "second: refused with the live process named",
		second.Expect(`已在另一个运行中的进程里打开`, 0, 20*time.Second) && second.Expect(fmt.Sprintf(`pid=%d`, firstPID), 0, 5*time.Second))
	check(t, "second: hint names --takeover", second.Contains(`--takeover`, 0))
	code, _ := second.WaitExit(10 * time.Second)
	check(t, "second: exits non-zero", code != 0)
	check(t, "first: still the only record", liveCount(t, binary, work, env, sid) == 1 && chatPID(t, binary, work, env, sid) == firstPID)

	// --takeover: the first chat leaves with a line, the new one owns the session.
	third, _ := start("--resume", sid, "--takeover")
	check(t, "first: told it was taken over", first.Expect(`会话已被 pid \d+ 接管`, m, 20*time.Second))
	_, _ = first.WaitExit(10 * time.Second)
	until(t, third, "third: prompt", `❯`, 0)
	taken := regexp.MustCompile(`会话已被 pid (\d+) 接管`).FindStringSubmatch(first.Text())
	thirdPID := chatPID(t, binary, work, env, sid)
	check(t, "third: the only record, with the pid the old chat named",
		liveCount(t, binary, work, env, sid) == 1 && thirdPID != firstPID && taken != nil && taken[1] == strconv.Itoa(thirdPID))

	// A chat running a turn declines to be taken over.
	m = third.Mark()
	third.SendLine("慢一点")
	check(t, "third: the turn started", third.Expect(`慢一点`, m, 10*time.Second))
	time.Sleep(500 * time.Millisecond)
	fourth, _ := start("--resume", sid, "--takeover")
	check(t, "fourth: refused while a turn runs", fourth.Expect(`正在跑回合`, 0, 20*time.Second))
	_, _ = fourth.WaitExit(10 * time.Second)
	check(t, "third: still the owner", chatPID(t, binary, work, env, sid) == thirdPID)
	check(t, "third: did not print the takeover line", !strings.Contains(third.Text(), "已被 pid"))
	check(t, "third: the turn finished", third.Expect(`tokens · `, m, 15*time.Second))
	promptReady(t, third, m)
	third.SendLine(":exit")
	_, _ = third.WaitExit(30 * time.Second)
}

// liveCount is how many `suga ps` rows belong to the session.
func liveCount(t *testing.T, binary, work string, env []string, session string) int {
	t.Helper()
	out, _, _ := sugaRun(t, binary, work, env, "ps")
	return strings.Count(out, session)
}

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

	"github.com/gookit/gopty"
	"github.com/gookit/gopty/ptytest"
	"github.com/inhere/suga/internal/personal/process"
)

// TestWebCtrlC is the shutdown contract of `suga web` (design "运维"): with a
// web turn still running, the first Ctrl-C prints the running-turn notice and
// keeps the process alive; the second Ctrl-C stops the turn and exits within
// 10s, releasing the session lock and the registration slot (`suga ps` no
// longer lists the session).
func TestWebCtrlC(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 30 * time.Second, Reply: "NEVER"}
	server := httptest.NewServer(fake)
	defer server.Close()
	work := t.TempDir()
	o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}
	writeChatHome(t, o)
	env := chatEnv(t, o)

	spec := gopty.Spec{Command: binary, Args: []string{"web", "--no-open", "--addr", "127.0.0.1:0"},
		Dir: work, Env: env, Cols: 120, Rows: 40}
	s := ptytest.StartSpec(t, spec)
	if !s.Expect(`http://127\.0\.0\.1:\d+/\#/\?t=[0-9a-f]+`, 0, 20*time.Second) {
		t.Fatalf("suga web printed no URL; output:\n%s", tail(s.Text()))
	}
	raw := webServerURL.FindString(s.Text())
	if raw == "" {
		t.Fatalf("no web URL in output: %q", tail(s.Text()))
	}
	base, token := parseWebServerURL(t, raw)
	wc := newWebClient(t, base, token)

	id := wc.mustCreateSession(work, "挂起一个回合", "")
	if !check2(t, "ctrlc: the hanging turn reached the model", fake.WaitArrived(1, 20*time.Second)) {
		return
	}
	check(t, "ctrlc: one turn is running before the first Ctrl-C", waitCond(func() bool {
		host, _ := wc.sessionJSON(id)["host"].(map[string]any)
		return host != nil && host["state"] == "busy"
	}, 10*time.Second))

	mark := s.Mark()
	s.SendCtrlC()
	notice := "还有 1 个会话在运行，再按一次 Ctrl-C 停止并退出"
	check(t, "ctrlc: the first Ctrl-C prints the running-turn notice",
		s.Expect(regexp.QuoteMeta(notice), mark, 15*time.Second))
	time.Sleep(500 * time.Millisecond)
	check(t, "ctrlc: the process still runs after the first Ctrl-C", s.Code() == nil)

	s.SendCtrlC()
	code, err := s.WaitExit(10 * time.Second)
	check(t, "ctrlc: the second Ctrl-C exits within 10s", err == nil)
	check(t, "ctrlc: the exit code is 0", code == 0)

	stillListed := false
	for _, rec := range sugaPS(t, binary, work, env) {
		if rec.SessionID == id {
			stillListed = true
		}
	}
	check(t, "ctrlc: suga ps no longer lists the session", !stillListed)
	runDir := filepath.Join(o.Home, "run")
	entries, _ := os.ReadDir(runDir)
	var leftover []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			leftover = append(leftover, entry.Name())
		}
	}
	check(t, "ctrlc: the registry record files were released", len(leftover) == 0)
	lock, lockErr := process.AcquireSessionLock(filepath.Join(runDir, "locks"), id, 0)
	check(t, "ctrlc: the session lock is released", lockErr == nil)
	if lockErr == nil {
		_ = lock.Close()
	}
}

//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Baseline 12: a SIGINT that reaches chat in the middle of a turn ends the process
// with exit code 130 and no Stop hook runs (the turn never finished, so there is no
// Stop to give). Unix sends SIGINT to the pid; Windows sends CTRL_C through the
// console helper (chat_host_char2_interrupt_*_test.go).
//
// The assertions fail when: chat exits with another code, a Stop hook is started
// for the interrupted turn (hook log or trace), or the signal is ignored.
func TestChatHostChar2SigintMidTurn(t *testing.T) {
	binary := buildSuga(t)
	ws := t.TempDir()
	fake := &fakeLLM{Mode: "tool", ToolDoneRule: true, Delay: 200 * time.Millisecond, Reply: steerReply, Command: steerToolCommand(60)}
	server := httptest.NewServer(fake)
	defer server.Close()
	logPath := filepath.Join(t.TempDir(), "hooks.log")
	opts := steerChatOpts(t.TempDir(), ws, server.URL, hc2HookExtra(t))
	opts.SetEnv = []string{"SUGA_HOOKS=on", hc2HookEnv + "=1", hc2LogEnv + "=" + logPath}
	s, env := startSteer(t, binary, opts, chatCols, chatRows)

	m := s.Mark()
	until(t, s, "prompt", `❯ `, m)
	sid := firstSessionID(t, s)
	pid := chatPID(t, binary, ws, env, sid)
	s.SendLine("跑一个长命令")
	if !check2(t, "the tool started", waitMarker(filepath.Join(ws, steerStarted), 30*time.Second)) {
		return
	}
	interruptChat(t, pid)
	code, err := s.WaitExit(30 * time.Second)
	check(t, "chat exited", err == nil)
	check(t, "exit code 130", code == 130)
	for _, line := range hc2LogLines(logPath) {
		check(t, "no Stop hook ran: "+line, !strings.HasPrefix(line, "Stop"))
	}
	events := traceEvents(t, binary, ws, env, sid)
	check(t, "trace: no Stop hook event", len(hc2HookEvents(events, "Stop")) == 0)
	check(t, "trace: the interrupted turn is recorded", len(steerEvents(events, "turn", "")) >= 1)
}

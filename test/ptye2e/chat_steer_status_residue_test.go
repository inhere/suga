//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// steerStatusResidue: a message submitted while a tool runs prints its [插话]
// notice into the output; the turn's status row ("⠏ 执行 shell_exec… 6s") must
// not stay behind in the scrollback above it (suga-ffu5).
//
//	tool started / the status row names it        marker file / a 执行 shell_exec… frame
//	a message is submitted                        until([插话] 插话一条（等待送达）)
//	the notice is on screen                       a row holds it
//	no status row above the notice                no frame row before the notice's row
func steerStatusResidue(t *testing.T, binary string) {
	ws := t.TempDir()
	fake := &fakeLLM{
		Mode: "tool", ToolDoneRule: true, Delay: 500 * time.Millisecond, Reply: steerStatusReply,
		Command: steerHeldCommand(),
	}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	o := steerChatOpts(t.TempDir(), ws, server.URL, "")
	o.Color = true
	s, _ := startSteer(t, binary, o, 100, 40)

	m := s.Mark()
	until(t, s, "residue: ❯ prompt", `❯ `, m)
	m = s.Mark()
	s.SendLine("跑一个长命令")
	until(t, s, "residue: tool call shown", `\$ shell_exec`, m)
	if !check2(t, "residue: tool started (marker file)", waitMarker(filepath.Join(ws, steerStarted), 30*time.Second)) {
		return
	}
	until(t, s, "residue: the status line names the running tool", steerStatusFrame("执行 shell_exec…"), m)

	text := "插话一条"
	m2 := s.Mark()
	s.SendLine(text)
	until(t, s, "residue: the notice is shown", steerNotice(text, steerWaiting), m2)
	check(t, "residue: no status row is left above the notice",
		waitSteerRows(t, s, 100, func(rows []string) bool {
			idx := steerRowIndexes(rows, "[插话] "+text)
			if len(idx) == 0 {
				return false
			}
			for _, i := range steerStatusRows(rows) {
				if i < idx[0] {
					return false
				}
			}
			return true
		}))
	rows := screenRows(s, 100)
	if len(steerStatusRows(rows)) > 1 {
		t.Logf("--- screen ---\n%s", strings.Join(rows, "\n"))
	}
	releaseSteerTool(t, ws)
	until(t, s, "residue: the turn ends", regexp.QuoteMeta("tokens · "), m2)
	exitChat(t, s)
}

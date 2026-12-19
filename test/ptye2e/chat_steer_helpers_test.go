//go:build ptye2e

package ptye2e

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// steerToolCommand is the fake model's shell_exec: write the marker the scenario
// waits for, sleep, then print the result the checks look for.
func steerToolCommand(seconds int) string {
	return osCommand(
		fmt.Sprintf("touch %s; sleep %d; echo TOOL_DONE", steerStarted, seconds),
		fmt.Sprintf("New-Item -ItemType File -Path %s | Out-Null; Start-Sleep %d; echo TOOL_DONE", steerStarted, seconds))
}

// steerReleased is the file that lets steerHeldCommand end.
const steerReleased = "steer-tool-release"

// steerHeldCommand is steerToolCommand that runs until the scenario writes
// steerReleased (at most a minute) instead of for fixed seconds: under load the
// checks made while the tool runs took longer than its sleep (suga-1ahv).
func steerHeldCommand() string {
	return osCommand(
		fmt.Sprintf("touch %s; i=0; while [ ! -f %s ] && [ $i -lt 600 ]; do sleep 0.1; i=$((i+1)); done; echo TOOL_DONE", steerStarted, steerReleased),
		fmt.Sprintf("New-Item -ItemType File -Path %s | Out-Null; $i=0; while (-not (Test-Path %s) -and $i -lt 600) { Start-Sleep -Milliseconds 100; $i++ }; echo TOOL_DONE", steerStarted, steerReleased))
}

// releaseSteerTool lets the running steerHeldCommand in ws end.
func releaseSteerTool(t *testing.T, ws string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(ws, steerReleased), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// steerChatOpts is the config the steer scenarios share: the fake provider as the
// only one, the approval override (or "" for the approval scenario) and the
// scenario's own extras.
func steerChatOpts(home, ws, url, extra string) chatOpts {
	return chatOpts{Home: home, Work: ws, URL: url, ToolsExtra: steerAuto, Extra: extra}
}

// startSteer writes the home and starts chat in a pty of an explicit size: the
// input line and the status row are read off a screen model of that width.
func startSteer(t *testing.T, binary string, o chatOpts, cols, rows int) (*ptytest.Session, []string) {
	t.Helper()
	writeChatHome(t, o)
	env := chatEnv(t, o)
	return startChatIn(t, binary, o.Work, cols, rows, []string{"chat"}, env)
}

// steerNotice is the line chat shows for an inserted message (steering.go), as a
// pattern: [插话] <text><suffix>.
func steerNotice(text, suffix string) string {
	return regexp.QuoteMeta("[插话] " + text + suffix)
}

// untilWithin is until with a timeout of its own (a tool that sleeps longer than
// the usual 15s check allows for).
func untilWithin(t *testing.T, s *ptytest.Session, name, pattern string, mark int, timeout time.Duration) bool {
	t.Helper()
	ok := s.Expect(pattern, mark, timeout)
	check(t, name, ok)
	if !ok {
		t.Logf("%s: text tail %q", name, tail(s.Since(mark)))
	}
	return ok
}

// waitRequests waits until the fake model answered n requests and returns them
// (as many as arrived when the wait times out).
func waitRequests(f *fakeLLM, n int, timeout time.Duration) []fakeRequest {
	end := time.Now().Add(timeout)
	for {
		reqs := f.Requests()
		if len(reqs) >= n || time.Now().After(end) {
			return reqs
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// steerRoles is the roles of a request's messages, in order.
func steerRoles(req fakeRequest) []string {
	roles := make([]string, 0, len(req.Msgs))
	for _, m := range req.Msgs {
		roles = append(roles, m.Role)
	}
	return roles
}

// steerUserTexts is the text of every user message of a request, in order.
func steerUserTexts(req fakeRequest) []string {
	var texts []string
	for _, m := range req.Msgs {
		if m.Role == "user" {
			texts = append(texts, m.Text)
		}
	}
	return texts
}

// hasRole reports whether roles holds want.
func hasRole(roles []string, want string) bool {
	for _, role := range roles {
		if role == want {
			return true
		}
	}
	return false
}

// normalized is text with every run of whitespace collapsed to one space: what a
// message the fake model recorded reads as when its own line breaks are not the
// subject (the Python fake model collapsed them, the Go one keeps them).
func normalized(text string) string { return strings.Join(strings.Fields(text), " ") }

// normalizedList is list with every item normalized.
func normalizedList(list []string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, normalized(item))
	}
	return out
}

// steerEvents lists the trace events of the kind (and of the name, when it is
// not empty).
func steerEvents(events []map[string]any, kind, name string) []map[string]any {
	var found []map[string]any
	for _, e := range events {
		if e["kind"] == kind && (name == "" || str(e["name"]) == name) {
			found = append(found, e)
		}
	}
	return found
}

// The three messages the send scenario delivers through the CLI (steerSendText is
// the withdraw scenario's), and the text of the turn that finds chat idle.
const (
	steerSendText2 = "再改一处"
	steerSendText3 = "别改了"
	steerSendText4 = "空闲时的话"
)

// steerSendResult is what a `suga send` started in the background returned.
type steerSendResult struct {
	code int
	out  string
}

// steerSendAsync starts `suga send` in the background, the way a Gofer-style
// caller does: a scenario can check when it returns relative to the turn its
// message went into (a steered message is answered while the model still works on
// it, a queued one only once its own turn started).
func steerSendAsync(binary, work string, env []string, args ...string) <-chan steerSendResult {
	done := make(chan steerSendResult, 1)
	go func() {
		code, out := sugaSend(binary, work, env, 60*time.Second, args...)
		done <- steerSendResult{code: code, out: out}
	}()
	return done
}

// steerSendWait waits for a `suga send` started with steerSendAsync and reports
// its exit code and output (124 when it never returned).
func steerSendWait(t *testing.T, done <-chan steerSendResult) steerSendResult {
	t.Helper()
	select {
	case res := <-done:
		return res
	case <-time.After(60 * time.Second):
		t.Logf("send --wait did not return within 60s")
		return steerSendResult{code: 124, out: "timeout"}
	}
}

// steerRemoveMarker removes the tool's marker file so the next phase can wait for
// its own tool to write it again.
func steerRemoveMarker(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

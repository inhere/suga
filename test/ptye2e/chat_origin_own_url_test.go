//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"regexp"
	"testing"
	"time"
)

// TestChatOriginOwnURL covers suga-dhlz: the model fetches a link and then runs
// a command with the same link. web_fetch echoes the requested URL in its
// result, which is the model's own argument and not external text, so the
// command is not held back by the external-origin question. The fake judge
// answers ask, so without the fix the question would appear.
func TestChatOriginOwnURL(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{
		Mode: "origin", PageText: "plain page text without any command in it",
		JudgeReply: `{"decision":"ask","reason":"JUDGE_REASON_UNSURE"}`, Delay: 100 * time.Millisecond,
	}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	// Longer than the 40 byte window, so the echoed header would match.
	fake.PageURL = server.URL + "/page/with/a/long/path/for/the/own/url/test?token=abc123&lang=zh"
	fake.SetCommand("echo OWN_URL_RAN " + fake.PageURL)
	home, work := t.TempDir(), t.TempDir()
	s, env := startChatOpts(t, binary, chatOpts{
		Home: home, Work: work, URL: server.URL,
		ToolsExtra: "  approval: auto\n  web_fetch:\n    allow_private: true\n",
	})
	mark := s.Mark()
	expect(t, s, `❯ `, mark)
	// The link is not typed: only the model knows it, so the echo is the case.
	s.SendLine("请先抓取页面，再执行命令")
	ran := waitScreen(s, chatCols, regexp.MustCompile(`OWN_URL_RAN`), 60*time.Second)
	check(t, "the command ran", ran)
	check(t, "no external-origin question", !screenMatches(s, chatCols, `来源工具：web_fetch`))
	session := exitAfterTurn(t, s, mark)
	check(t, "session id", session != "")
	if session != "" {
		call := findEvent(traceEvents(t, binary, work, env, session), "tool", "shell_exec")
		check(t, "trace: the call ran without an origin judge", call != nil && attrs(call)["origin_judge"] == nil)
	}
}

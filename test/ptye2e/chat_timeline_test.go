//go:build ptye2e

package ptye2e

import (
	"encoding/json"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// timelineNodes runs `suga inspect timeline <id> --json` and parses its lines.
func timelineNodes(t *testing.T, binary, work string, env []string, session string) []map[string]any {
	t.Helper()
	cmd := exec.Command(binary, "inspect", "timeline", session, "--json")
	cmd.Dir, cmd.Env = work, env
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("inspect timeline: %v", err)
	}
	var nodes []map[string]any
	for _, line := range strings.Split(string(out), "\n") {
		var node map[string]any
		if json.Unmarshal([]byte(line), &node) == nil {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// TestChatTimeline: four turns of one session, the model calls session_timeline
// in turn 2 and gets turn 1's request back; a segment break (:compact) then
// writes a handoff package whose "## 时间线（精简）" section names turn 1's request
// (the anchor, no longer among the 3 recent requests); `inspect timeline --json`
// lists the nodes of the whole session.
func TestChatTimeline(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "timeline", Delay: 300 * time.Millisecond, Reply: "SMOKE_TL_ANSWER"}
	server := httptest.NewServer(fake)
	defer server.Close()
	work := t.TempDir()
	s, env := startChatOpts(t, binary, chatOpts{Home: t.TempDir(), Work: work, URL: server.URL})

	mark := s.Mark()
	expect(t, s, `❯ `, mark)
	turn := func(text string) {
		t.Helper()
		mark = s.Mark()
		s.SendLine(text)
		waitTurnEnd(t, s, mark)
		promptReady(t, s, mark)
	}
	const first = "第一回合：梳理订单解析器的需求清单"
	turn(first)
	turn("第二回合：查时间线 看看开头做了什么")
	turn("第三回合：把解析器的边界情况补全")
	turn("第四回合：核对解析器的错误提示文案")

	// Turn 2: session_timeline ran without a deferred load and returned turn 1's request.
	var result string
	for _, r := range fake.Requests() {
		if r.Step == 1 && strings.Contains(r.User, "查时间线") {
			result = r.ToolTextFull
		}
	}
	check(t, "turn 2: the tool result holds turn 1's request", strings.Contains(result, first))

	// A segment break, then one more turn so the request carries the package.
	mark = s.Mark()
	s.SendLine(":compact")
	promptReady(t, s, mark)
	turn("第五回合：继续收尾工作")
	id := exitAfterTurn(t, s, mark)
	check(t, "session id", id != "")
	if id == "" {
		return
	}

	// The new segment's request carries the package with its timeline section.
	var pkg string
	for _, r := range fake.Requests() {
		if strings.Contains(r.User, "第五回合") && strings.Contains(r.Messages, "时间线（精简）") {
			pkg = r.Messages
		}
	}
	check(t, "package has the timeline section", pkg != "")
	section := ""
	if i := strings.Index(pkg, "## 时间线（精简）"); i >= 0 {
		section = pkg[i:]
	}
	check(t, "timeline section names turn 1's request", strings.Contains(section, first))

	// The same package in the persisted transcript.
	cmd := exec.Command(binary, "inspect", "trace", id, "--transcript")
	cmd.Dir, cmd.Env = work, env
	transcript, err := cmd.Output()
	check(t, "inspect trace --transcript runs", err == nil)
	check(t, "transcript: the new segment's package has the timeline section with turn 1's request",
		strings.Contains(string(transcript), "## 时间线（精简）") && strings.Contains(afterHeading(string(transcript)), first))

	nodes := timelineNodes(t, binary, work, env, id)
	var kinds []string
	for _, n := range nodes {
		kinds = append(kinds, str(n["kind"]))
	}
	want := "request,reply,request,reply,request,reply,request,reply,segment,request,reply"
	check(t, "inspect timeline kinds: "+strings.Join(kinds, ","), strings.Join(kinds, ",") == want)
}

// afterHeading is the text from the last timeline heading on.
func afterHeading(text string) string {
	if i := strings.LastIndex(text, "## 时间线（精简）"); i >= 0 {
		return text[i:]
	}
	return ""
}

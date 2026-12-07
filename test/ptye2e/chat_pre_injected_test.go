//go:build ptye2e

package ptye2e

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// exportedUser is one stored user message of `suga inspect export`: its turn,
// its text and whether the store marks it "not typed by a person".
type exportedUser struct {
	turn     string
	text     string
	injected bool
}

// exportedUsers reads the user messages of a session's export, oldest first.
func exportedUsers(t *testing.T, exported string) []exportedUser {
	t.Helper()
	var out []exportedUser
	for _, line := range strings.Split(exported, "\n") {
		var e struct {
			Kind   string `json:"kind"`
			TurnID string `json:"turn_id"`
			Type   string `json:"type"`
			JSON   struct {
				Role     string
				Content  string
				Metadata map[string]any
			} `json:"json"`
		}
		if json.Unmarshal([]byte(line), &e) != nil || e.Kind != "entry" || e.Type != "user" || e.JSON.Role != "user" {
			continue
		}
		injected, _ := e.JSON.Metadata["suga.injected"].(bool)
		out = append(out, exportedUser{turn: e.TurnID, text: e.JSON.Content, injected: injected})
	}
	return out
}

// userOf finds the stored message whose text contains want ("" when none).
func userOf(users []exportedUser, want string) (exportedUser, int) {
	for i, u := range users {
		if strings.Contains(u.text, want) {
			return u, i
		}
	}
	return exportedUser{}, -1
}

// waitSessionTurns polls a session's trace until it records n turns (a turn event
// is written when the turn ends), so a scenario waits for the turn itself and not
// for how it is drawn or for a fixed time.
func waitSessionTurns(t *testing.T, binary, work string, env []string, session string, n int, name string) bool {
	t.Helper()
	end := time.Now().Add(sessionMsgTimeout)
	got := 0
	for {
		if got = sessionTurns(t, binary, work, env, session); got >= n {
			break
		}
		if time.Now().After(end) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return check2(t, fmt.Sprintf("%s (%d turns)", name, got), got >= n)
}

// sessionMessageState is what a session's process record says it is doing (idle,
// busy; "" when the session has no record any more).
func sessionMessageState(t *testing.T, binary, work string, env []string, session string) string {
	t.Helper()
	out, _, _ := sugaRun(t, binary, work, env, "ps", "--json")
	var records []struct {
		SessionID string `json:"session_id"`
		State     string `json:"state"`
	}
	if err := json.Unmarshal([]byte(out), &records); err != nil {
		// A listing that does not parse says nothing about the session: the caller
		// polls again rather than reading it as busy.
		return ""
	}
	for _, record := range records {
		if record.SessionID == session {
			return record.State
		}
	}
	return ""
}

// waitSessionIdle polls a session's process record until it says idle. That is the
// state the delivery path itself reads to decide whether a session message starts a
// turn there or waits for the next one, so it is the signal this scenario needs
// before typing (a drawn prompt) and before leaving a peer (a trace turn count):
// what is drawn and what a trace records lags behind the turn on a busy machine
// (suga-0uaw).
func waitSessionIdle(t *testing.T, binary, work string, env []string, session string, name string) bool {
	t.Helper()
	end := time.Now().Add(sessionMsgTimeout)
	state := ""
	for {
		state = sessionMessageState(t, binary, work, env, session)
		if state == "idle" || time.Now().After(end) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return check2(t, fmt.Sprintf("%s (state %q)", name, state), state == "idle")
}

// TestChatHeldSessionMessageStoredInjected: a session message held at the hop
// limit joins the next turn the person starts, but is stored as an injected
// message of its own in front of the typed line, which stays the turn's request
// (suga-c6v2). The exchange is the one of TestChatSessionMessage; the person then
// types a line in B, which holds A's third-hop message.
//
//	the 3rd hop is queued in B                    until(已排队)
//	the person types a line in B / the turn ends  until(tokens · )
//	the model sees the held message before it     request user messages: held tag ..., typed line last
//	the held message is stored injected           export: metadata suga.injected on it
//	the typed line is stored as typed             export: no suga.injected on it, same turn, right after
func TestChatHeldSessionMessageStoredInjected(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "session", Delay: 200 * time.Millisecond, Reply: sessionMsgReply}
	server := httptest.NewServer(fake)
	defer server.Close()
	work := t.TempDir()
	o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL, DropEnv: []string{"GOFER_JOB_ID"}}
	writeChatHome(t, o)
	env := chatEnv(t, o)

	b, _ := startChatIn(t, binary, work, chatCols, 40, []string{"chat"}, env)
	bID, bName := sessionInfo(t, b)
	a, _ := startChatIn(t, binary, work, chatCols, 40, []string{"chat"}, env)
	aID, aName := sessionInfo(t, a)
	if !check2(t, "held: both chats run", bID != "" && bName != "" && aID != "" && aName != "") {
		exitChat(t, a)
		exitChat(t, b)
		return
	}

	m, mb := a.Mark(), b.Mark()
	a.SendLine(fmt.Sprintf("发给 %s：%s", bName, sessionMsgAsk))
	// The tool result of the sender also says 已排队 (the receiver was busy), so the
	// line names the held message: it only appears once the 3rd hop is held.
	// Bytes or screen, as in TestChatSessionMessage: under load a repaint can split
	// the hint in the byte stream (suga-5xlk).
	checkHeldHint(t, b, "held: the 3rd hop is queued in B",
		fmt.Sprintf("来自会话 %s 的消息已排队", aName), mb, sessionMsgTimeout)
	checkWithin(t, a, "held: A read B's answer", regexp.QuoteMeta(fmt.Sprintf("[来自会话 %s（%s）的消息]", bName, bID)), m, sessionMsgTimeout)
	// B's own turn (the one A's first message started) must be over before the
	// person types: a line typed during it would be steered into it instead of
	// starting the turn that takes the held message. The signal is the trace's
	// turn count, not a prompt in the bytes (an earlier prompt, or a repaint,
	// would match too) and not a sleep (suga-npqy).
	// The waits are checked, not only recorded: when one of them runs out under
	// load, going on from here types into B's running turn and leaves chat A while
	// B still runs a turn whose session_message then names a session that is gone
	// (对方会话 ... 不存在或已退出), which hides the wait that failed (suga-0uaw).
	if !waitSessionTurns(t, binary, work, env, bID, 1, "held: B's first turn is over") ||
		!waitSessionIdle(t, binary, work, env, bID, "held: B is idle before the line is typed") ||
		!waitInputRow(t, b, chatCols, "❯", sessionMsgTimeout) {
		return
	}

	// The held message waits for the person's next input in B.
	const typed = "收到请回复一个字"
	b.SendLine(typed)
	// The typed line starts B's second turn; its trace record is the turn end.
	if !waitSessionTurns(t, binary, work, env, bID, 2, "held: the typed line's turn is over") {
		return
	}
	// B is idle again before chat A leaves: a chat that still runs a turn may send a
	// session message, and the record of the session it names is gone once that one
	// has left (suga-0uaw).
	if !waitSessionIdle(t, binary, work, env, bID, "held: B is idle again before chat A leaves") ||
		!waitInputRow(t, b, chatCols, "❯", sessionMsgTimeout) {
		return
	}
	exitChat(t, a)
	exitChat(t, b)

	// The model's request of that turn: the held message in front, the line last.
	heldTag := fmt.Sprintf("[来自会话 %s（%s）的消息]", aName, aID)
	var texts []string
	for _, r := range fake.Requests() {
		if r.User == typed {
			texts = steerUserTexts(r)
		}
	}
	check(t, fmt.Sprintf("held: the request carries the held message before the typed line %q", texts),
		len(texts) >= 2 && texts[len(texts)-1] == typed && strings.Contains(texts[len(texts)-2], heldTag))

	exported, _, _ := sugaRun(t, binary, work, env, "inspect", "export", bID)
	users := exportedUsers(t, exported)
	typedMsg, ti := userOf(users, typed)
	if !check2(t, "held: the typed line is stored", ti >= 0) {
		return
	}
	check(t, "held: the typed line is stored as typed", !typedMsg.injected && typedMsg.text == typed)
	// The held message is the one right before it, in the same turn: the 3rd hop
	// message of A (the first one started B's first turn and sits in another turn).
	prev := exportedUser{}
	if ti > 0 {
		prev = users[ti-1]
	}
	check(t, fmt.Sprintf("held: the held message is stored in front of it, in the same turn, as injected (%+v)", users),
		prev.turn == typedMsg.turn && prev.injected && strings.Contains(prev.text, heldTag))
}

// TestChatMixedSteerReturnStoredSplit: messages handed back by a completed turn
// run as the next turn. When the person typed one of them here and another came
// from `suga send --steer`, the typed line is the turn's request and the message
// from elsewhere is stored as an injected one in front of it (suga-c6v2).
//
//	❯ prompt / ↳ while the model answers          until(❯ ) / until(↳ )
//	a typed message and a send --steer arrive     both shown as waiting
//	the first answer, then the next turn          2 requests
//	the next turn's request                       the message from elsewhere (labeled), then the typed line last
//	both stored in one turn                       export: the labeled one injected, the typed one not
func TestChatMixedSteerReturnStoredSplit(t *testing.T) {
	binary := buildSuga(t)
	ws := t.TempDir()
	fake := &fakeLLM{Mode: "text", Delay: 3 * time.Second, Reply: steerReply, Command: steerToolCommand(4)}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	s, env := startSteer(t, binary, steerChatOpts(t.TempDir(), ws, server.URL, ""), 100, 40)

	m := s.Mark()
	until(t, s, "mixed: ❯ prompt", `❯ `, m)
	sid := ""
	if found := chatSessionID.FindStringSubmatch(s.Text()); found != nil {
		sid = found[1]
	}
	if !check2(t, "mixed: session id", sid != "") {
		return
	}
	m = s.Mark()
	s.SendLine("先看看")
	until(t, s, "mixed: the prompt becomes ↳ while the model answers", steerPrompt, m)
	check(t, "mixed: the model is asked", fake.WaitArrived(1, 15*time.Second))
	s.SendLine("改成 README")
	until(t, s, "mixed: the typed message is shown as waiting", steerNotice("改成 README", steerWaiting), m)
	// The model answers within its delay: the message from elsewhere is sent in the
	// same window, before the first request of the turn is answered.
	code, out := sugaSend(binary, ws, env, 60*time.Second, "--session", sid, "--steer", steerSendText)
	check(t, "mixed: send --steer is steered", code == 0 && trimSpace(out) == "steered")
	until(t, s, "mixed: the first answer", regexp.QuoteMeta(steerReply), m)
	until(t, s, "mixed: the second turn ends", `tokens · `, m)
	promptReady(t, s, m)

	reqs := waitRequests(fake, 2, 30*time.Second)
	if check2(t, "mixed: two requests", len(reqs) >= 2) {
		texts := normalizedList(steerUserTexts(reqs[1]))
		n := len(texts)
		check(t, fmt.Sprintf("mixed: the next request has the labeled message, then the typed line last %q", texts),
			n >= 2 && texts[n-1] == "改成 README" && texts[n-2] == steerSendPrefix+steerSendText)
	}
	session := sessionFromText(func() string { mk := s.Mark(); exitChat(t, s); return s.Since(mk) }())
	if !check2(t, "mixed: session id at exit", session != "") {
		return
	}
	exported, _, _ := sugaRun(t, binary, ws, env, "inspect", "export", session)
	users := exportedUsers(t, exported)
	typedMsg, ti := userOf(users, "改成 README")
	ext, ei := userOf(users, steerSendText)
	if !check2(t, "mixed: both are stored", ti >= 0 && ei >= 0) {
		return
	}
	check(t, "mixed: the typed line is stored as typed", !typedMsg.injected && typedMsg.text == "改成 README")
	check(t, "mixed: the message from elsewhere is stored injected, in front of it, in the same turn",
		ext.injected && ei == ti-1 && ext.turn == typedMsg.turn && strings.HasPrefix(ext.text, steerSendPrefix))
}

//go:build ptye2e

package ptye2e

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestWebView is the first end-to-end group of the suga web design ("查看与投递"):
// `suga web --no-open` is browsed over HTTP with the printed token in the order
// info -> projects -> sessions -> entries -> body -> messages. The session and
// the delivery target is a real `suga chat` process; the message sent through
// the messages endpoint must show up in the chat and in the session record.
func TestWebView(t *testing.T) {
	binary := buildSuga(t)
	server := httptest.NewServer(&fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "VIEW_OK"})
	defer server.Close()
	work := webViewWorkDir(t)
	o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}

	chat, _ := startChatOpts(t, binary, o)
	m := chat.Mark()
	until(t, chat, "chat: banner session id", `session id: (?:sess_|sg_|s_)`, m)
	until(t, chat, "chat: prompt", `❯ `, m)
	found := chatSessionID.FindStringSubmatch(chat.Text())
	if !check2(t, "chat: session id", found != nil) {
		return
	}
	sid := found[1]

	m = chat.Mark()
	chat.SendLine("第一句")
	until(t, chat, "chat: first turn reply", `VIEW_OK`, m)
	until(t, chat, "chat: first turn end", `tokens · `, m)
	promptReady(t, chat, m)

	ws := startWeb(t, binary, o)

	// 1. info: the server metadata with the configured model and approval tiers.
	status, data := ws.request("GET", "/api/info", nil)
	var info struct {
		Version      string   `json:"version"`
		SugaHome     string   `json:"suga_home"`
		StartDir     string   `json:"start_dir"`
		Lang         string   `json:"lang"`
		Models       []string `json:"models"`
		DefaultModel string   `json:"default_model"`
		Approvals    []string `json:"approvals"`
	}
	if status == http.StatusOK {
		decodeWebJSON(t, data, &info)
	}
	check(t, "info: 200", status == http.StatusOK)
	check(t, "info: version is set", info.Version != "")
	check(t, "info: suga_home is the scenario home", sameWebPath(info.SugaHome, o.Home))
	check(t, "info: start_dir is the scenario workspace", sameWebPath(info.StartDir, work))
	check(t, "info: language is zh", info.Lang == "zh")
	check(t, "info: offers fake/m1", containsString(info.Models, "fake/m1"))
	check(t, "info: default model is fake/m1", info.DefaultModel == "fake/m1")
	check(t, "info: approval tiers", containsString(info.Approvals, "ask") && containsString(info.Approvals, "auto") && containsString(info.Approvals, "trust"))

	// 2. projects: the workspace holds the running chat session.
	status, data = ws.request("GET", "/api/projects", nil)
	var projects struct {
		Projects []struct {
			Cwd          string `json:"cwd"`
			SessionCount int    `json:"session_count"`
			Running      bool   `json:"running"`
		} `json:"projects"`
	}
	if status == http.StatusOK {
		decodeWebJSON(t, data, &projects)
	}
	check(t, "projects: 200", status == http.StatusOK)
	projectOK := false
	for _, p := range projects.Projects {
		if sameWebPath(p.Cwd, work) && p.SessionCount >= 1 && p.Running {
			projectOK = true
		}
	}
	check(t, "projects: workspace project is listed with its running session", projectOK)

	// 3. sessions: the chat session with origin chat and host chat.
	status, data = ws.request("GET", "/api/sessions?cwd="+url.QueryEscape(work), nil)
	var sessions struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if status == http.StatusOK {
		decodeWebJSON(t, data, &sessions)
	}
	check(t, "sessions: 200", status == http.StatusOK)
	var item map[string]any
	for _, s := range sessions.Sessions {
		if s["id"] == sid {
			item = s
		}
	}
	check(t, "sessions: the chat session is listed", item != nil)
	if item != nil {
		check(t, "sessions: origin is chat", item["origin"] == "chat")
		host, _ := item["host"].(map[string]any)
		check(t, "sessions: host kind is chat", host != nil && host["kind"] == "chat")
		check(t, "sessions: chat host is deliverable and takeoverable",
			host != nil && host["deliverable"] == true && host["takeoverable"] == true)
	}

	// 4. entries: the stored user and assistant entries of the first turn.
	status, data = ws.request("GET", "/api/sessions/"+url.PathEscape(sid)+"/entries", nil)
	var entriesResp struct {
		Entries []map[string]any `json:"entries"`
	}
	if status == http.StatusOK {
		decodeWebJSON(t, data, &entriesResp)
	}
	check(t, "entries: 200", status == http.StatusOK)
	var userEntry, assistantEntry map[string]any
	for _, e := range entriesResp.Entries {
		content, _ := e["content"].(string)
		if e["role"] == "user" && strings.Contains(content, "第一句") {
			userEntry = e
		}
		if e["role"] == "assistant" && strings.Contains(content, "VIEW_OK") {
			assistantEntry = e
		}
	}
	check(t, "entries: user entry is present", userEntry != nil)
	check(t, "entries: assistant entry is present", assistantEntry != nil)

	// 5. body: the full entry of that user message.
	if userEntry != nil {
		seq := int64(0)
		if n, ok := userEntry["seq"].(float64); ok {
			seq = int64(n)
		}
		status, data = ws.request("GET", "/api/sessions/"+url.PathEscape(sid)+"/entries/"+strconv.FormatInt(seq, 10)+"/body", nil)
		var body map[string]any
		if status == http.StatusOK {
			decodeWebJSON(t, data, &body)
		}
		check(t, "body: 200", status == http.StatusOK)
		check(t, "body: returns the same entry content", body["content"] == userEntry["content"])

		status, data = ws.request("GET", "/api/sessions/"+url.PathEscape(sid)+"/entries/"+strconv.FormatInt(seq, 10), nil)
		var detail map[string]any
		if status == http.StatusOK {
			decodeWebJSON(t, data, &detail)
		}
		check(t, "entry detail: 200", status == http.StatusOK)
		check(t, "entry detail: returns the same entry content", detail["content"] == userEntry["content"])
	} else {
		check(t, "body: 200", false)
		check(t, "body: returns the same entry content", false)
		check(t, "entry detail: 200", false)
		check(t, "entry detail: returns the same entry content", false)
	}

	// 5b. event detail: one event by id without the session's full trace.
	status, data = ws.request("GET", "/api/sessions/"+url.PathEscape(sid)+"/events", nil)
	var eventsResp struct {
		Events []map[string]any `json:"events"`
	}
	if status == http.StatusOK {
		decodeWebJSON(t, data, &eventsResp)
	}
	check(t, "events: 200", status == http.StatusOK)
	check(t, "events: the first turn has events", len(eventsResp.Events) > 0)
	if len(eventsResp.Events) > 0 {
		eventID, _ := eventsResp.Events[0]["id"].(float64)
		status, data = ws.request("GET", "/api/sessions/"+url.PathEscape(sid)+"/events/"+strconv.FormatInt(int64(eventID), 10), nil)
		var eventDetail map[string]any
		if status == http.StatusOK {
			decodeWebJSON(t, data, &eventDetail)
		}
		check(t, "event detail: 200", status == http.StatusOK)
		check(t, "event detail: returns the selected event", eventDetail["id"] == eventID)
	} else {
		check(t, "event detail: 200", false)
		check(t, "event detail: returns the selected event", false)
	}

	// 6. messages: deliver to the live chat; the message reaches the chat and
	// enters the session record.
	deliverMark := chat.Mark()
	status, data = ws.sendMessage(sid, "来自网页的投递")
	var delivered struct {
		Queued    bool   `json:"queued"`
		Steered   bool   `json:"steered"`
		MessageID string `json:"message_id"`
	}
	if status == http.StatusOK {
		decodeWebJSON(t, data, &delivered)
	}
	check(t, "messages: delivery 200", status == http.StatusOK)
	check(t, "messages: the server generated a message id", len(delivered.MessageID) == 32)
	check(t, "messages: the delivery reaches the live chat", chat.Expect(`来自网页的投递`, deliverMark, 20*time.Second))
	until(t, chat, "messages: the delivered turn ends", `tokens · `, deliverMark)
	check(t, "messages: the delivered message is in the session record",
		ws.waitEntryContains(sid, "来自网页的投递", 20*time.Second))

	exitChat(t, chat)
}

// webViewWorkDir returns the scenario workspace outside the system temp dir:
// GET /api/projects hides directories with a tmp component (see
// TestProjectsExcludeTransientDirs), so a t.TempDir() workspace under Unix /tmp
// would not be listed.
func webViewWorkDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(wd, "webview-work-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove workspace %s: %v", dir, err)
		}
	})
	return dir
}

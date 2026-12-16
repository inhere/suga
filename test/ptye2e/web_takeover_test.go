//go:build ptye2e

package ptye2e

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
)

// TestWebTakeover is the third end-to-end group ("接管两个方向"): a web page
// takes over an idle terminal chat (which prints it was taken over and exits),
// the terminal `--resume --takeover` takes the page's session back, and an ACP
// session cannot be taken over by the page (409 not_takeover_target).
func TestWebTakeover(t *testing.T) {
	binary := buildSuga(t)

	t.Run("both directions", func(t *testing.T) {
		fake := &fakeLLM{Mode: "text", Delay: 300 * time.Millisecond, Reply: "TAKEN_OK"}
		server := httptest.NewServer(fake)
		defer server.Close()
		work := t.TempDir()
		o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}

		chat, env := startChatOpts(t, binary, o)
		m := chat.Mark()
		until(t, chat, "chat: prompt", `❯ `, m)
		found := chatSessionID.FindStringSubmatch(chat.Text())
		if !check2(t, "chat: session id", found != nil) {
			return
		}
		sid := found[1]

		ws := startWeb(t, binary, o)

		// 1. The page takes over the idle terminal chat: the chat says it was
		// taken over and exits, the web session hosts the session now.
		m = chat.Mark()
		status, data := ws.request("POST", "/api/sessions/"+url.PathEscape(sid)+"/takeover", nil)
		var takeBody struct {
			Host map[string]any `json:"host"`
		}
		if status == http.StatusOK {
			decodeWebJSON(t, data, &takeBody)
		}
		check(t, "web takeover: 200", status == http.StatusOK)
		check(t, "web takeover: the host is web_self", takeBody.Host != nil && takeBody.Host["kind"] == "web_self")
		check(t, "web takeover: the terminal chat was told it was taken over",
			chat.Expect(`会话已被 pid \d+ 接管`, m, 20*time.Second))
		_, _ = chat.WaitExit(20 * time.Second)
		check(t, "web takeover: the terminal chat exited", chat.Code() != nil)
		check(t, "web takeover: the session header reports web_self", waitCond(func() bool {
			host, _ := ws.sessionJSON(sid)["host"].(map[string]any)
			return host != nil && host["kind"] == "web_self"
		}, 10*time.Second))

		// 2. The terminal takes the web session back with --resume --takeover.
		second, _ := startChatIn(t, binary, work, 100, 40, []string{"chat", "--resume", sid, "--takeover"}, env)
		m2 := second.Mark()
		until(t, second, "terminal takeover: prompt", `❯ `, m2)
		check(t, "terminal takeover: the session header reports chat", waitCond(func() bool {
			host, _ := ws.sessionJSON(sid)["host"].(map[string]any)
			return host != nil && host["kind"] == "chat"
		}, 20*time.Second))
		chatNow := chatPID(t, binary, work, env, sid)
		host, _ := ws.sessionJSON(sid)["host"].(map[string]any)
		pid, _ := host["pid"].(float64)
		check(t, "terminal takeover: the host pid is the new chat", host != nil && int(pid) == chatNow)

		second.SendLine(":exit")
		_, _ = second.WaitExit(30 * time.Second)
		check(t, "terminal takeover: the second chat exited", second.Code() != nil)
	})

	t.Run("acp session is refused", func(t *testing.T) {
		fake := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "ACP_NEVER"}
		server := httptest.NewServer(fake)
		defer server.Close()
		work := t.TempDir()
		o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}
		writeChatHome(t, o)
		env := chatEnv(t, o)
		ws := startWeb(t, binary, o)

		// Start a real `suga acp` process and create one session over ACP.
		cmd := exec.Command(binary, "acp")
		cmd.Dir, cmd.Env = work, env
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		var stderr webLockedBuffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start suga acp: %v", err)
		}
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		t.Cleanup(func() {
			_ = stdin.Close()
			select {
			case <-done:
			default:
				_ = cmd.Process.Kill()
				<-done
			}
		})
		conn := acp.NewClientSideConnection(&webACPClient{}, stdin, stdout)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
			t.Fatalf("acp initialize: %v; stderr: %s", err, stderr.String())
		}
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: work, McpServers: []acp.McpServer{}})
		if err != nil {
			t.Fatalf("acp session/new: %v; stderr: %s", err, stderr.String())
		}
		sid := string(created.SessionId)

		listed := false
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			for _, rec := range sugaPS(t, binary, work, env) {
				if rec.SessionID == sid && rec.Kind == "acp" {
					listed = true
				}
			}
			if listed {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !check2(t, "acp: the session is registered as kind acp", listed) {
			return
		}

		status, data := ws.request("POST", "/api/sessions/"+url.PathEscape(sid)+"/takeover", nil)
		var errBody struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if status != http.StatusOK {
			decodeWebJSON(t, data, &errBody)
		}
		check(t, "acp takeover: webserver answers 409", status == http.StatusConflict)
		check(t, "acp takeover: code is not_takeover_target", errBody.Error.Code == "not_takeover_target")
		stillACP := false
		for _, rec := range sugaPS(t, binary, work, env) {
			if rec.SessionID == sid && rec.Kind == "acp" {
				stillACP = true
			}
		}
		check(t, "acp takeover: the acp session is still live", stillACP)
	})
}

// webACPClient is the ACP client side of the 409 scenario: the session is only
// created, no prompt or permission request follows.
type webACPClient struct{ acp.Client }

func (c *webACPClient) RequestPermission(context.Context, acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	return acp.RequestPermissionResponse{}, nil
}

func (c *webACPClient) SessionUpdate(context.Context, acp.SessionNotification) error { return nil }

// TestWebDeliver is the fourth end-to-end group ("投递到网页会话"): `suga send`
// delivers to an idle web session and starts a turn directly, `suga ps` lists
// the web sessions with kind web, and two web sessions of one `suga web`
// process stay independent (separate cwd, entries and turns).
func TestWebDeliver(t *testing.T) {
	binary := buildSuga(t)
	fake := &fakeLLM{Mode: "text", Delay: 300 * time.Millisecond, Reply: "WEB_DELIVER_OK"}
	server := httptest.NewServer(fake)
	defer server.Close()
	workA, workB := t.TempDir(), t.TempDir()
	o := chatOpts{Home: t.TempDir(), Work: workA, URL: server.URL}
	writeChatHome(t, o)
	ws := startWeb(t, binary, o)

	idA := ws.mustCreateSession(workA, "会话甲", "")
	idB := ws.mustCreateSession(workB, "会话乙", "")
	check(t, "deliver: session A first turn finished", ws.waitEntryContains(idA, "WEB_DELIVER_OK", 30*time.Second))
	check(t, "deliver: session B first turn finished", ws.waitEntryContains(idB, "WEB_DELIVER_OK", 30*time.Second))
	check(t, "deliver: session A first turn recorded", waitCond(func() bool { return ws.turnCount(idA) == 1 }, 10*time.Second))
	check(t, "deliver: session B first turn recorded", waitCond(func() bool { return ws.turnCount(idB) == 1 }, 10*time.Second))
	hA, hB := ws.sessionJSON(idA), ws.sessionJSON(idB)
	cwdA, _ := hA["cwd"].(string)
	cwdB, _ := hB["cwd"].(string)
	check(t, "deliver: session A keeps its own cwd", sameWebPath(cwdA, workA))
	check(t, "deliver: session B keeps its own cwd", sameWebPath(cwdB, workB))

	webPID := ws.cmd.Process.Pid
	listedA, listedB := false, false
	for _, rec := range sugaPS(t, binary, workA, ws.env) {
		if rec.SessionID == idA && rec.Kind == "web" && rec.PID == webPID {
			listedA = true
		}
		if rec.SessionID == idB && rec.Kind == "web" && rec.PID == webPID {
			listedB = true
		}
	}
	check(t, "ps: lists session A as kind web", listedA)
	check(t, "ps: lists session B as kind web", listedB)

	turnsA, turnsB := ws.turnCount(idA), ws.turnCount(idB)
	_, stderr, code := sugaRun(t, binary, workA, ws.env, "send", "--session", idA, "终端投递到网页")
	check(t, "send: exits 0", code == 0)
	if code != 0 {
		t.Logf("send stderr: %s", stderr)
	}
	_, reached := waitRequest(fake, 0, func(r fakeRequest) bool { return strings.Contains(r.User, "终端投递到网页") }, 20*time.Second)
	check(t, "send: the delivered message starts a turn in the idle web session", reached)
	check(t, "send: the delivered message enters session A's record", ws.waitEntryContains(idA, "终端投递到网页", 20*time.Second))
	check(t, "send: session A finishes the delivered turn", waitCond(func() bool {
		n := 0
		for _, entry := range ws.entries(idA) {
			if content, _ := entry["content"].(string); strings.Contains(content, "WEB_DELIVER_OK") {
				n++
			}
		}
		return n >= 2
	}, 20*time.Second))
	check(t, "send: session A runs one more turn", ws.turnCount(idA) == turnsA+1)
	// The two sessions of the same process do not interfere: B gained no turn
	// and has no trace of A's delivery.
	check(t, "deliver: session B gained no turn", ws.turnCount(idB) == turnsB)
	bHasDelivery := false
	for _, entry := range ws.entries(idB) {
		if content, _ := entry["content"].(string); strings.Contains(content, "终端投递到网页") {
			bHasDelivery = true
		}
	}
	check(t, "deliver: session B carries none of session A's delivery", !bHasDelivery)
}

// TestWebUniqueness is the fifth end-to-end group ("唯一性"): while a web
// session is open, `suga chat --resume` of it is refused; while a `suga run`
// turn holds the session lock, resuming the session from the page returns
// 409 session_busy.
func TestWebUniqueness(t *testing.T) {
	binary := buildSuga(t)

	t.Run("chat resume is refused while web holds the session", func(t *testing.T) {
		fake := &fakeLLM{Mode: "text", Delay: 200 * time.Millisecond, Reply: "UNIQUE_OK"}
		server := httptest.NewServer(fake)
		defer server.Close()
		work := t.TempDir()
		o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}
		writeChatHome(t, o)
		ws := startWeb(t, binary, o)
		id := ws.mustCreateSession(work, "唯一性", "")
		if !check2(t, "unique: the web turn finished", ws.waitEntryContains(id, "UNIQUE_OK", 30*time.Second)) {
			return
		}

		chat, _ := startChatIn(t, binary, work, 100, 40, []string{"chat", "--resume", id}, ws.env)
		refused := chat.Expect(`已在另一个运行中的进程里打开`, 0, 20*time.Second)
		check(t, "unique: chat --resume is refused", refused)
		webPID := ws.cmd.Process.Pid
		check(t, "unique: the refusal names the web pid", chat.Expect(fmt.Sprintf(`pid=%d`, webPID), 0, 5*time.Second))
		code, _ := chat.WaitExit(15 * time.Second)
		check(t, "unique: the refused chat exits non-zero", code != 0)
		host, _ := ws.sessionJSON(id)["host"].(map[string]any)
		check(t, "unique: the web session keeps hosting it", host != nil && host["kind"] == "web_self")
	})

	t.Run("web resume during a run turn is session_busy", func(t *testing.T) {
		seed := &fakeLLM{Mode: "text", Delay: 100 * time.Millisecond, Reply: "SEED_OK"}
		slow := &fakeLLM{Mode: "text", Delay: 20 * time.Second, Reply: "SLOW_DONE"}
		handler := newSwitchHandler(seed)
		server := httptest.NewServer(handler)
		defer server.Close()
		work := t.TempDir()
		o := chatOpts{Home: t.TempDir(), Work: work, URL: server.URL}
		writeChatHome(t, o)
		env := chatEnv(t, o)

		// A run-created session is not hosted by the web process, so the run
		// turn below is the only holder of the session lock.
		_, stderr, code := sugaRun(t, binary, work, env, "run", "--prompt", "seed")
		if code != 0 {
			t.Fatalf("seed run exit %d: %s", code, stderr)
		}
		found := chatSessionID.FindStringSubmatch(stderr)
		if !check2(t, "unique: the seed run names its session", found != nil) {
			return
		}
		id := found[1]
		ws := startWeb(t, binary, o)

		handler.Swap(slow)
		ctx, cancel := context.WithCancel(context.Background())
		cmd := exec.CommandContext(ctx, binary, "run", "--resume", id, "--prompt", "slow run turn")
		cmd.Dir, cmd.Env = work, env
		var runOut webLockedBuffer
		cmd.Stdout, cmd.Stderr = &runOut, &runOut
		if err := cmd.Start(); err != nil {
			cancel()
			t.Fatalf("start suga run: %v", err)
		}
		runDone := make(chan struct{})
		go func() { _ = cmd.Wait(); close(runDone) }()
		t.Cleanup(func() {
			cancel()
			select {
			case <-runDone:
			case <-time.After(10 * time.Second):
			}
		})
		if !check2(t, "unique: the run turn reached the model", slow.WaitArrived(1, 20*time.Second)) {
			return
		}

		status, data := ws.sendMessage(id, "网页续接")
		var errBody struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if status != http.StatusOK {
			decodeWebJSON(t, data, &errBody)
		}
		check(t, "unique: resuming from the page during a run turn is 409", status == http.StatusConflict)
		check(t, "unique: the error code is session_busy", errBody.Error.Code == "session_busy")
		cancel()
		<-runDone
	})
}

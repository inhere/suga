package acpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/testutil"
)

// hostedEnv is one store and one run root (registry and lock directory) that
// several ACP connections of a test share, like the processes of one machine.
type hostedEnv struct {
	t      *testing.T
	root   string
	dbPath string
}

func newHostedEnv(t *testing.T) *hostedEnv {
	t.Helper()
	return &hostedEnv{t: t, root: filepath.Join(testutil.Dir(t), "run"), dbPath: filepath.Join(t.TempDir(), "db", "sessions.db")}
}

// connect opens one more ACP connection (an Agent) on the shared store and root.
func (e *hostedEnv) connect(provider ...*mock.Provider) (*Agent, *acp.ClientSideConnection, *testACPClient) {
	e.t.Helper()
	p := mock.NewProvider(mock.Final("one"), mock.Final("two"), mock.Final("three"))
	if len(provider) > 0 {
		p = provider[0]
	}
	client := &testACPClient{}
	agent, conn := connectPersonalACPAgent(e.t, testACPRuntimeWith(e.t, p, nil, acpTestOptions{dbPath: e.dbPath, runRoot: e.root}), client)
	e.t.Cleanup(agent.Close)
	return agent, conn, client
}

func (e *hostedEnv) records() []personalprocess.Record {
	e.t.Helper()
	records, err := personalprocess.List(e.root)
	assert.Require(e.t, assert.NoErr(e.t, err))
	return records
}

// lockFree reports whether the session lock of id can be taken right now.
func (e *hostedEnv) lockFree(id acp.SessionId) bool {
	_, release, err := personal.AcquireHold(e.root, string(id))
	if err != nil {
		return false
	}
	_ = release()
	return true
}

func hostOf(t *testing.T, agent *Agent, id acp.SessionId) *host.Session {
	t.Helper()
	agent.mu.Lock()
	defer agent.mu.Unlock()
	state := agent.sessions[id]
	assert.Require(t, assert.True(t, state != nil && state.host != nil))
	return state.host
}

func newACP(t *testing.T, conn *acp.ClientSideConnection) acp.NewSessionResponse {
	t.Helper()
	created, err := conn.NewSession(testCtx(t), acp.NewSessionRequest{Cwd: t.TempDir(), McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	return created
}

// An ACP session holds its lock and is registered (kind acp) from the moment it
// is open until it is closed. Reverse verification: Open without HoldLock leaves
// the lock free and the first assertion fails.
func TestHostedSessionHoldsLockAndRegisters(t *testing.T) {
	env := newHostedEnv(t)
	_, conn, _ := env.connect()
	created := newACP(t, conn)

	records := env.records()
	assert.Require(t, assert.Len(t, records, 1))
	assert.Eq(t, string(created.SessionId), records[0].SessionID)
	assert.Eq(t, "acp", records[0].Kind)
	assert.False(t, env.lockFree(created.SessionId))

	_, err := conn.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, 0, len(env.records()))
	assert.True(t, env.lockFree(created.SessionId))
}

// A Runner of another opening has no hold of its own and is kept out by the lock
// the hosted session holds; with the session's context (the credential of the
// hold) it runs. Reverse verification: Open without HoldLock lets the first Run
// through.
func TestHostedSessionLockBlocksRunnerWithoutCredential(t *testing.T) {
	env := newHostedEnv(t)
	agent, conn, _ := env.connect()
	created := newACP(t, conn)
	hosted := hostOf(t, agent, created.SessionId)

	rt, err := testACPRuntimeWith(t, mock.NewProvider(mock.Final("ok")), nil, acpTestOptions{dbPath: env.dbPath, runRoot: env.root})(testCtx(t), t.TempDir(), true, nil, nil, nil)
	assert.Require(t, assert.NoErr(t, err))
	defer rt.close()

	short, cancel := context.WithTimeout(testCtx(t), 400*time.Millisecond)
	defer cancel()
	_, err = rt.Runner.Run(short, personal.RunRequest{SessionID: string(created.SessionId), Prompt: "no credential"})
	assert.Err(t, err)

	bound, stop := hosted.Bind(testCtx(t))
	defer stop()
	_, err = rt.Runner.Run(bound, personal.RunRequest{SessionID: string(created.SessionId), Prompt: "with credential"})
	assert.NoErr(t, err)
}

// A prompt's turn runs under the session's credential: it does not wait for the
// lock its own session holds. Reverse verification: a turn context without the
// credential waits for the lock until the deadline and the prompt fails.
func TestHostedPromptRunsUnderTheSessionHold(t *testing.T) {
	env := newHostedEnv(t)
	_, conn, client := env.connect()
	created := newACP(t, conn)
	ctx, cancel := context.WithTimeout(testCtx(t), 10*time.Second)
	defer cancel()
	start := time.Now()
	resp, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, acp.StopReasonEndTurn, resp.StopReason)
	assert.True(t, time.Since(start) < 8*time.Second)
	assert.True(t, len(client.updates) > 0)
	// The registry showed the session idle again after the turn.
	assert.Eq(t, "idle", env.records()[0].State)
}

// Two sessions of one connection take a slot each; closing one releases only its
// own slot, record and lock.
func TestHostedTwoSessionsOneSlotEach(t *testing.T) {
	env := newHostedEnv(t)
	_, conn, _ := env.connect()
	first, second := newACP(t, conn), newACP(t, conn)

	records := env.records()
	assert.Require(t, assert.Len(t, records, 2))
	assert.True(t, records[0].Slot != records[1].Slot)

	_, err := conn.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: first.SessionId})
	assert.Require(t, assert.NoErr(t, err))
	records = env.records()
	assert.Require(t, assert.Len(t, records, 1))
	assert.Eq(t, string(second.SessionId), records[0].SessionID)
	assert.True(t, env.lockFree(first.SessionId))
	assert.False(t, env.lockFree(second.SessionId))
}

// session/load and session/resume of a session the connection has open again
// return the same hosted session.
func TestHostedRepeatedLoadAndResumeKeepTheSameSession(t *testing.T) {
	env := newHostedEnv(t)
	agent, conn, _ := env.connect()
	cwd := t.TempDir()
	created, err := conn.NewSession(testCtx(t), acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	first := hostOf(t, agent, created.SessionId)

	_, err = conn.LoadSession(testCtx(t), acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, hostOf(t, agent, created.SessionId) == first)
	_, err = conn.ResumeSession(testCtx(t), acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, hostOf(t, agent, created.SessionId) == first)
	assert.Len(t, env.records(), 1)
}

// Another connection opening a session that is open elsewhere is refused with the
// wording chat uses; session/load replays nothing then, and works after the
// first connection closed the session. Reverse verification: replaying before
// the open makes the refused load deliver history.
func TestHostedCrossConnectionConflict(t *testing.T) {
	env := newHostedEnv(t)
	_, first, _ := env.connect()
	cwd := t.TempDir()
	created, err := first.NewSession(testCtx(t), acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	_, err = first.Prompt(testCtx(t), acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("history")}})
	assert.Require(t, assert.NoErr(t, err))

	_, second, secondClient := env.connect()
	_, err = second.LoadSession(testCtx(t), acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.Err(t, err))
	var rpcErr *acp.RequestError
	assert.Require(t, assert.True(t, errors.As(err, &rpcErr)))
	assert.Eq(t, invalidParamsCode, rpcErr.Code)
	assert.StrContains(t, err.Error(), "已在另一个运行中的进程里打开")
	secondClient.mu.Lock()
	assert.Eq(t, 0, len(secondClient.updates)) // nothing replayed
	secondClient.mu.Unlock()
	_, err = second.ResumeSession(testCtx(t), acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
	assert.Err(t, err)
	assert.Len(t, env.records(), 1) // the refused opens left nothing registered

	_, err = first.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId})
	assert.Require(t, assert.NoErr(t, err))
	_, err = second.LoadSession(testCtx(t), acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	secondClient.mu.Lock()
	assert.True(t, len(secondClient.updates) > 0) // now the history is replayed
	secondClient.mu.Unlock()
}

// A session another process has open (a record of a live pid) refuses the load.
func TestHostedLoadRefusedByAnotherProcess(t *testing.T) {
	env := newHostedEnv(t)
	_, first, _ := env.connect()
	cwd := t.TempDir()
	created, err := first.NewSession(testCtx(t), acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	_, err = first.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId})
	assert.Require(t, assert.NoErr(t, err))

	pid := os.Getppid()
	data, err := json.Marshal(personalprocess.Record{PID: pid, SessionID: string(created.SessionId), Name: "old-k1", CWD: cwd, Kind: "chat", Host: "h", State: "idle",
		Socket: filepath.Join(env.root, strconv.Itoa(pid)+".sock"), StartedAt: time.Now().UTC()})
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.MkdirAll(env.root, 0o700)))
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(env.root, strconv.Itoa(pid)+".json"), data, 0o600)))

	_, second, _ := env.connect()
	_, err = second.LoadSession(testCtx(t), acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.Err(t, err))
	assert.StrContains(t, err.Error(), "old-k1")
	assert.True(t, env.lockFree(created.SessionId))
}

// An idle session accepts a takeover: it ends, its slot and lock are released and
// a later prompt says who took it over. A running turn refuses the takeover.
func TestHostedTakeover(t *testing.T) {
	t.Run("idle", func(t *testing.T) {
		env := newHostedEnv(t)
		_, conn, _ := env.connect()
		created := newACP(t, conn)
		records := env.records()
		assert.Require(t, assert.Len(t, records, 1))
		assert.NoErr(t, personalprocess.RequestTakeover(records[0], "4242"))
		waitUntil(t, func() bool { return len(env.records()) == 0 && env.lockFree(created.SessionId) })

		_, err := conn.Prompt(testCtx(t), acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("still there?")}})
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "4242")
	})
	t.Run("running turn refuses", func(t *testing.T) {
		env := newHostedEnv(t)
		provider := &blockingTurnProvider{started: make(chan struct{})}
		agent, conn := connectPersonalACPAgent(t, testACPRuntimeWith(t, provider, nil, acpTestOptions{dbPath: env.dbPath, runRoot: env.root}), &testACPClient{})
		t.Cleanup(agent.Close)
		created := newACP(t, conn)
		turns := make(chan turnOutcome, 1)
		go func() {
			resp, err := conn.Prompt(testCtx(t), acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("block")}})
			turns <- turnOutcome{resp, err}
		}()
		<-provider.started
		records := env.records()
		assert.Require(t, assert.Len(t, records, 1))
		assert.True(t, errors.Is(personalprocess.RequestTakeover(records[0], "4242"), personalprocess.ErrTakeoverBusy))
		assert.Len(t, env.records(), 1)
		assert.False(t, env.lockFree(created.SessionId))
		_, err := conn.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId})
		assert.NoErr(t, err)
		<-turns
	})
}

// A registration that fails leaves the session open and usable, tells the host
// frontend (Notice register_failed) and logs a warning.
func TestHostedRegisterFailureNoticeAndWarn(t *testing.T) {
	notADir := filepath.Join(testutil.Dir(t), "root-is-a-file")
	assert.Require(t, assert.NoErr(t, os.WriteFile(notADir, []byte("x"), 0o600)))
	var logs lockedBuffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	env := &hostedEnv{t: t, root: filepath.Join(testutil.Dir(t), "run"), dbPath: filepath.Join(t.TempDir(), "db", "sessions.db")}
	var mu sync.Mutex
	var kinds []host.NoticeKind
	client := &testACPClient{}
	agent, conn := connectPersonalACPAgent(t, testACPRuntimeWith(t, mock.NewProvider(mock.Final("ok")), nil, acpTestOptions{dbPath: env.dbPath, runRoot: env.root, processRoot: notADir}), client)
	t.Cleanup(agent.Close)
	agent.onNotice = func(_ acp.SessionId, n host.Notice) {
		mu.Lock()
		kinds = append(kinds, n.Kind)
		mu.Unlock()
	}
	created := newACP(t, conn)
	mu.Lock()
	assert.Contains(t, kinds, host.NoticeRegisterFailed)
	mu.Unlock()
	assert.StrContains(t, logs.String(), "registration failed")
	assert.StrContains(t, logs.String(), string(created.SessionId))
	_, err := conn.Prompt(testCtx(t), acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
}

// The connection ending (Serve returns) closes every hosted session.
func TestHostedServeEndReleasesSessions(t *testing.T) {
	env := newHostedEnv(t)
	open := testACPRuntimeWith(t, mock.NewProvider(mock.Final("ok")), nil, acpTestOptions{dbPath: env.dbPath, runRoot: env.root})
	clientToAgentR, clientToAgentW := io.Pipe()
	agentToClientR, agentToClientW := io.Pipe()
	ctx, cancel := context.WithCancel(testCtx(t))
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, clientToAgentR, agentToClientW, open, false) }()
	conn := acp.NewClientSideConnection(&testACPClient{}, clientToAgentW, agentToClientR)
	created := newACP(t, conn)
	assert.Len(t, env.records(), 1)

	cancel()
	assert.NoErr(t, <-served)
	assert.Eq(t, 0, len(env.records()))
	assert.True(t, env.lockFree(created.SessionId))
	_ = clientToAgentW.Close()
	_ = agentToClientW.Close()
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition never became true")
}

// lockedBuffer is a bytes.Buffer safe for a log handler used from many goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

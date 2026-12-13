package acpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
)

// deliveryProvider records what the model is asked (every request, and the hop
// depth of the turn that asked) and, when gated, holds its first call until the
// test lets it go.
type deliveryProvider struct {
	*mock.Provider
	mu       sync.Mutex
	requests []*agentcore.GenerateRequest
	hops     []int
	// started is closed when the first call begins and release lets it go (both
	// nil: not gated).
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newDeliveryProvider(steps ...mock.Step) *deliveryProvider {
	return &deliveryProvider{Provider: mock.NewProvider(steps...)}
}

// gated makes the first model call wait for release (closing started on arrival).
func (p *deliveryProvider) gated() *deliveryProvider {
	p.started, p.release = make(chan struct{}), make(chan struct{})
	return p
}

func (p *deliveryProvider) enter(ctx context.Context, req *agentcore.GenerateRequest) error {
	p.mu.Lock()
	p.requests = append(p.requests, req)
	p.hops = append(p.hops, personal.TurnHops(ctx))
	p.mu.Unlock()
	if p.started == nil {
		return nil
	}
	p.once.Do(func() { close(p.started) })
	select {
	case <-p.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *deliveryProvider) Generate(ctx context.Context, req *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
	if err := p.enter(ctx, req); err != nil {
		return nil, err
	}
	return p.Provider.Generate(ctx, req)
}

func (p *deliveryProvider) Stream(ctx context.Context, req *agentcore.GenerateRequest, emit agentcore.StreamFunc) (*agentcore.GenerateResult, error) {
	if err := p.enter(ctx, req); err != nil {
		return nil, err
	}
	return p.Provider.Stream(ctx, req, emit)
}

// saw reports whether any request the model got carried text.
func (p *deliveryProvider) saw(text string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, req := range p.requests {
		for _, m := range req.Messages {
			if strings.Contains(m.Content, text) {
				return true
			}
		}
	}
	return false
}

// firstHops is the hop depth of the first model request.
func (p *deliveryProvider) firstHops() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.hops) == 0 {
		return -1
	}
	return p.hops[0]
}

// connectDelivery opens a connection of env on provider, with a tool the model
// may call (file_write, approved by the test client).
func (e *hostedEnv) connectDelivery(provider agentcore.Provider) (*Agent, *acp.ClientSideConnection, *noticeLog) {
	e.t.Helper()
	agent, conn := connectPersonalACPAgent(e.t, testACPRuntimeWith(e.t, provider, &countingTool{}, acpTestOptions{dbPath: e.dbPath, runRoot: e.root}), &testACPClient{selected: "allow"})
	e.t.Cleanup(agent.Close)
	notices := &noticeLog{}
	agent.onNotice = func(_ acp.SessionId, n host.Notice) { notices.add(n) }
	return agent, conn, notices
}

// noticeLog keeps the host notices of a connection.
type noticeLog struct {
	mu   sync.Mutex
	list []host.Notice
}

func (l *noticeLog) add(n host.Notice) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.list = append(l.list, n)
}

// exitWarning reports whether an exit warning of what was sent.
func (l *noticeLog) exitWarning(what string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, n := range l.list {
		if n.Kind == host.NoticeExitWarning && n.Args["what"] == what {
			return true
		}
	}
	return false
}

func (e *hostedEnv) record() personalprocess.Record {
	e.t.Helper()
	records := e.records()
	assert.Require(e.t, assert.Len(e.t, records, 1))
	return records[0]
}

func promptText(t *testing.T, conn *acp.ClientSideConnection, id acp.SessionId, text string) (acp.PromptResponse, error) {
	t.Helper()
	return conn.Prompt(testCtx(t), acp.PromptRequest{SessionId: id, Prompt: []acp.ContentBlock{acp.TextBlock(text)}})
}

// waitQueued waits until the session reports the message id as queued (the
// registry is polled no faster than every 50ms: a tighter loop is unreliable on
// Windows).
func waitQueued(t *testing.T, env *hostedEnv, id string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		records, err := personalprocess.List(env.root)
		if err != nil || len(records) != 1 {
			continue
		}
		if state, err := personalprocess.Status(records[0], id); err == nil && state == personalprocess.StateQueued {
			return
		}
	}
	t.Fatalf("message %s never became queued", id)
}

// sendResult carries one `suga send` that waits across goroutines.
type sendResult struct {
	resp personalprocess.Response
	err  error
}

func sendAsync(record personalprocess.Record, req personalprocess.Request) <-chan sendResult {
	out := make(chan sendResult, 1)
	go func() {
		resp, err := personalprocess.Send(record, req)
		out <- sendResult{resp, err}
	}()
	return out
}

// A message sent to an idle ACP session is queued (not started: nothing starts a
// turn by itself), and the next prompt's turn carries it; its state follows.
// Reverse verification: dropping the queued delivery instead of merging it
// leaves the model without the text and the state at queued.
func TestACPIdleDeliveryQueuesAndJoinsNextPrompt(t *testing.T) {
	env := newHostedEnv(t)
	provider := newDeliveryProvider(mock.Final("one"), mock.Final("two"))
	_, conn, _ := env.connectDelivery(provider)
	created := newACP(t, conn)
	record := env.record()

	resp, err := personalprocess.Send(record, personalprocess.Request{Text: "build is green", From: "ci", ID: "m1"})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, resp.Queued)
	assert.Eq(t, personalprocess.StateQueued, resp.State)
	state, err := personalprocess.Status(record, "m1")
	assert.NoErr(t, err)
	assert.Eq(t, personalprocess.StateQueued, state)
	assert.False(t, provider.saw("build is green"))

	out, err := promptText(t, conn, created.SessionId, "hello")
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, acp.StopReasonEndTurn, out.StopReason)
	assert.True(t, provider.saw("build is green"))
	state, err = personalprocess.Status(record, "m1")
	assert.NoErr(t, err)
	assert.Eq(t, personalprocess.StateProcessed, state)

	// The next prompt does not carry it again.
	_, err = promptText(t, conn, created.SessionId, "again")
	assert.Require(t, assert.NoErr(t, err))
	provider.mu.Lock()
	last := provider.requests[len(provider.requests)-1]
	provider.mu.Unlock()
	count := 0
	for _, m := range last.Messages {
		if strings.Contains(m.Content, "build is green") {
			count++
		}
	}
	assert.Eq(t, 1, count) // once, as history of the first turn
}

// --wait returns when the next prompt takes the message, --wait-processed when
// its turn ends; a failed turn is reported failed. Reverse verification: not
// settling after the turn leaves the --wait-processed sender waiting.
func TestACPDeliveryWaitReceipts(t *testing.T) {
	t.Run("wait returns when a prompt takes the message", func(t *testing.T) {
		env := newHostedEnv(t)
		provider := newDeliveryProvider(mock.Final("one")).gated()
		_, conn, _ := env.connectDelivery(provider)
		created := newACP(t, conn)
		sent := sendAsync(env.record(), personalprocess.Request{Text: "ping", From: "ci", ID: "w1", Wait: true})
		waitQueued(t, env, "w1")
		select {
		case got := <-sent:
			t.Fatalf("the sender returned before any prompt took the message: %+v", got)
		case <-time.After(200 * time.Millisecond):
		}
		turn := make(chan error, 1)
		go func() { _, err := promptText(t, conn, created.SessionId, "go"); turn <- err }()
		got := <-sent // taken when the prompt merges it, while the model call is held
		assert.NoErr(t, got.err)
		assert.True(t, got.resp.OK)
		close(provider.release)
		assert.NoErr(t, <-turn)
	})
	t.Run("wait-processed returns the state when the turn ends", func(t *testing.T) {
		env := newHostedEnv(t)
		provider := newDeliveryProvider(mock.Final("one")).gated()
		_, conn, _ := env.connectDelivery(provider)
		created := newACP(t, conn)
		sent := sendAsync(env.record(), personalprocess.Request{Text: "ping", From: "ci", ID: "p1", WaitProcessed: true})
		waitQueued(t, env, "p1")
		turn := make(chan error, 1)
		go func() { _, err := promptText(t, conn, created.SessionId, "go"); turn <- err }()
		<-provider.started
		select {
		case got := <-sent:
			t.Fatalf("the sender returned before the turn ended: %+v", got)
		case <-time.After(200 * time.Millisecond):
		}
		close(provider.release)
		assert.NoErr(t, <-turn)
		got := <-sent
		assert.NoErr(t, got.err)
		assert.Eq(t, personalprocess.StateProcessed, got.resp.State)
	})
	t.Run("a failed turn reports failed", func(t *testing.T) {
		env := newHostedEnv(t)
		provider := newDeliveryProvider(mock.Error(errors.New("model broke")))
		_, conn, _ := env.connectDelivery(provider)
		created := newACP(t, conn)
		sent := sendAsync(env.record(), personalprocess.Request{Text: "ping", From: "ci", ID: "f1", WaitProcessed: true})
		waitQueued(t, env, "f1")
		_, err := promptText(t, conn, created.SessionId, "go")
		assert.Err(t, err)
		got := <-sent
		assert.NoErr(t, got.err)
		assert.Eq(t, personalprocess.StateFailed, got.resp.State)
	})
}

// A session message at the automatic-reply limit is held: an ACP prompt does not
// release it (only a person's own turn does), so it stays held and the exit says
// so. Reverse verification: a prompt that takes the held messages makes the
// model see the text and the state processed.
func TestACPPromptDoesNotReleaseHeldSessionMessages(t *testing.T) {
	env := newHostedEnv(t)
	provider := newDeliveryProvider(mock.Final("one"))
	agent, conn, notices := env.connectDelivery(provider)
	created := newACP(t, conn)
	record := env.record()

	_, err := personalprocess.Send(record, personalprocess.Request{Text: "keep arguing", From: personalprocess.SessionFromPrefix + "peer-1", FromName: "peer",
		Hops: 3, ID: "h1"})
	assert.Require(t, assert.NoErr(t, err))
	state, err := personalprocess.Status(record, "h1")
	assert.NoErr(t, err)
	assert.Eq(t, personalprocess.StateHeld, state)

	_, err = promptText(t, conn, created.SessionId, "hello")
	assert.Require(t, assert.NoErr(t, err))
	assert.False(t, provider.saw("keep arguing"))
	state, err = personalprocess.Status(record, "h1")
	assert.NoErr(t, err)
	assert.Eq(t, personalprocess.StateHeld, state)
	assert.Eq(t, 1, hostOf(t, agent, created.SessionId).HeldSessionCount())

	_, err = conn.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, notices.exitWarning(host.ExitHeldSession))
}

// Closing the session settles what is still queued as discarded: the waiting
// sender learns it, and the exit warns. Reverse verification: closing without
// the exit settlement leaves the sender waiting for its receipt.
func TestACPCloseSettlesQueuedDeliveries(t *testing.T) {
	env := newHostedEnv(t)
	provider := newDeliveryProvider(mock.Final("one"))
	_, conn, notices := env.connectDelivery(provider)
	created := newACP(t, conn)
	record := env.record()

	sent := sendAsync(record, personalprocess.Request{Text: "never read", From: "ci", ID: "d1", WaitProcessed: true})
	waitQueued(t, env, "d1")
	_, err := conn.CloseSession(testCtx(t), acp.CloseSessionRequest{SessionId: created.SessionId})
	assert.Require(t, assert.NoErr(t, err))
	got := <-sent
	assert.NoErr(t, got.err)
	assert.Eq(t, personalprocess.StateDiscarded, got.resp.State)
	assert.True(t, notices.exitWarning(host.ExitDiscardedQueue))
	assert.False(t, provider.saw("never read"))
}

// One prompt's turn carries every message queued before it, at the deepest hop
// depth among them. Reverse verification: taking the first message's depth makes
// the first request read 1.
func TestACPMergedDeliveriesRunAtTheMaxHops(t *testing.T) {
	env := newHostedEnv(t)
	provider := newDeliveryProvider(mock.Final("one"))
	_, conn, _ := env.connectDelivery(provider)
	created := newACP(t, conn)
	record := env.record()
	for i, hops := range []int{1, 2} {
		resp, err := personalprocess.Send(record, personalprocess.Request{Text: "note " + string(rune('A'+i)), From: personalprocess.SessionFromPrefix + "peer-" + string(rune('a'+i)),
			FromName: "peer", Hops: hops, ID: "x" + string(rune('1'+i))})
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, resp.Queued)
	}
	_, err := promptText(t, conn, created.SessionId, "hello")
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, provider.saw("note A"))
	assert.True(t, provider.saw("note B"))
	assert.Eq(t, 2, provider.firstHops())
}

// `suga send --steer` during a prompt's turn goes into that turn: the model's next
// request carries it and the waiting sender is told it arrived. Reverse
// verification: a turn that is not steerable queues the message instead, so the
// model never sees it during the turn and the ack is queued, not steered.
func TestACPSendSteerEntersTheRunningTurn(t *testing.T) {
	env := newHostedEnv(t)
	provider := newDeliveryProvider(mock.ToolCall("c1", "file_write", map[string]any{"path": "x.txt"}), mock.Final("done")).gated()
	agent, conn, _ := env.connectDelivery(provider)
	created := newACP(t, conn)
	record := env.record()

	turn := make(chan error, 1)
	go func() { _, err := promptText(t, conn, created.SessionId, "work"); turn <- err }()
	<-provider.started
	sent := sendAsync(record, personalprocess.Request{Text: "also check b", From: "ci", ID: "s1", Mode: personalprocess.ModeSteer, Wait: true})
	hosted := hostOf(t, agent, created.SessionId)
	waitUntil(t, func() bool {
		current := hosted.CurrentTurn()
		return current != nil && len(current.Outcome().Steers) == 1
	})
	close(provider.release)
	assert.NoErr(t, <-turn)
	got := <-sent
	assert.NoErr(t, got.err)
	assert.True(t, got.resp.Steered)
	assert.True(t, provider.saw("also check b"))
}

// A Close that began during a prompt's turn (the connection or the session
// ending) is finished by the prompt once its turn is over: the turn is reported
// cancelled, then the exit sequence runs and the registry and lock are released.
func TestACPPromptCompletesPendingExit(t *testing.T) {
	env := newHostedEnv(t)
	provider := &blockingTurnProvider{started: make(chan struct{})}
	agent, conn := connectPersonalACPAgent(t, testACPRuntimeWith(t, provider, nil, acpTestOptions{dbPath: env.dbPath, runRoot: env.root}), &testACPClient{})
	t.Cleanup(agent.Close)
	created := newACP(t, conn)
	hosted := hostOf(t, agent, created.SessionId)

	turns := make(chan turnOutcome, 1)
	go func() {
		resp, err := promptText(t, conn, created.SessionId, "block")
		turns <- turnOutcome{resp, err}
	}()
	<-provider.started
	hosted.Close(host.CloseExit)
	assert.True(t, hosted.ExitPending())
	outcome := <-turns
	assert.NoErr(t, outcome.err)
	assert.Eq(t, acp.StopReasonCancelled, outcome.response.StopReason)
	select {
	case <-hosted.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the prompt did not finish the pending exit")
	}
	assert.Eq(t, 0, len(env.records()))
	assert.True(t, env.lockFree(created.SessionId))
}

// A receipt that cannot be written because the sender went away is logged as a
// warning, not swallowed. Reverse verification: ignoring the encode error leaves
// the log without the warning.
func TestACPReceiptFailureWarns(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows AF_UNIX accepts a write after the peer closed (it is buffered), so
		// the receipt never fails there and there is nothing to warn about.
		t.Skip("a write to a closed AF_UNIX peer does not fail on Windows")
	}
	var logs lockedBuffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	env := newHostedEnv(t)
	provider := newDeliveryProvider(mock.Final("one"))
	_, conn, _ := env.connectDelivery(provider)
	created := newACP(t, conn)
	record := env.record()

	sender, err := net.Dial("unix", record.Socket)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, json.NewEncoder(sender).Encode(personalprocess.Request{Type: "deliver", SessionID: record.SessionID,
		Text: "ping", From: "ci", ID: "r1", WaitProcessed: true})))
	var ack personalprocess.Response
	assert.Require(t, assert.NoErr(t, json.NewDecoder(sender).Decode(&ack)))
	assert.True(t, ack.OK)
	assert.Require(t, assert.NoErr(t, sender.Close()))

	_, err = promptText(t, conn, created.SessionId, "go")
	assert.Require(t, assert.NoErr(t, err))
	waitUntil(t, func() bool { return strings.Contains(logs.String(), "delivery receipt not sent") })
	assert.StrContains(t, logs.String(), "r1")
}

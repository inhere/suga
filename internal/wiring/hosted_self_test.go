package wiring

import (
	"sync"

	"context"
	"encoding/json"
	"fmt"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

// TestSelfSingleSlotCharacterization fixes how a single-slot process (chat)
// recognises itself in session_message: the list does not offer it, a send to
// it is refused, and the sender is its own record.
func TestSelfSingleSlotCharacterization(t *testing.T) {
	root := sessionMessageRoot(t)
	messenger := &sessionMessenger{root: root}
	record := writeSessionRecord(t, root, "own-session", "suga-own", []string{personalprocess.FeatureHops})
	t.Run("Peers does not list itself", func(t *testing.T) {
		peers, err := messenger.Peers(context.Background())
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, len(peers))
	})
	t.Run("send to itself is refused", func(t *testing.T) {
		_, err := messenger.Send(context.Background(), "suga-own", "hi", personalprocess.ModeFollowUp)
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "不能把消息发给自己")
	})
	t.Run("sender is the own record", func(t *testing.T) {
		got := senderOf(context.Background(), []personalprocess.Record{{PID: os.Getpid() + 1}, record})
		assert.Eq(t, "own-session", got.SessionID)
	})
}

// writeSlotRecord writes the record of one slot of this very process, the way a
// process hosting several sessions leaves them.
func writeSlotRecord(t *testing.T, root, sessionID, name string, slot int) personalprocess.Record {
	t.Helper()
	pid := os.Getpid()
	file := fmt.Sprintf("%d", pid)
	if slot > 0 {
		file = fmt.Sprintf("%d.%d", pid, slot)
	}
	record := personalprocess.Record{
		PID: pid, Slot: slot, SessionID: sessionID, Name: name, CWD: t.TempDir(), Kind: "chat",
		Socket: filepath.Join(root, file+".sock"), Host: "test", State: "idle",
		Features: []string{personalprocess.FeatureHops},
	}
	data, err := json.Marshal(record)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, file+".json"), data, 0o600)))
	return record
}

// TestSessionMessageSelfFollowsHostedSession: with a hosted session in ctx the
// caller is that session, not the process: the other slots of the process are
// peers, the sender is the hosted session's own slot, and only the hosted
// session itself is refused.
func TestSessionMessageSelfFollowsHostedSession(t *testing.T) {
	root := sessionMessageRoot(t)
	messenger := &sessionMessenger{root: root}
	slot0 := writeSlotRecord(t, root, "session-a", "suga-a", 0)
	slot1 := writeSlotRecord(t, root, "session-b", "suga-b", 1)
	ctxA := personal.WithHostedSession(context.Background(), "session-a")
	ctxB := personal.WithHostedSession(context.Background(), "session-b")
	all := []personalprocess.Record{slot0, slot1}

	t.Run("sender is the slot of the hosted session", func(t *testing.T) {
		assert.Eq(t, "session-a", senderOf(ctxA, all).SessionID)
		assert.Eq(t, "session-b", senderOf(ctxB, all).SessionID)
		assert.Eq(t, 1, senderOf(ctxB, all).Slot)
	})
	t.Run("peers leave out only the hosted session", func(t *testing.T) {
		peers, err := messenger.Peers(ctxA)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Eq(t, 1, len(peers)))
		assert.Eq(t, "session-b", peers[0].SessionID)
		peers, err = messenger.Peers(ctxB)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Eq(t, 1, len(peers)))
		assert.Eq(t, "session-a", peers[0].SessionID)
	})
	t.Run("send to the hosted session is refused, to another slot is not", func(t *testing.T) {
		_, err := messenger.Send(ctxB, "suga-b", "hi", personalprocess.ModeFollowUp)
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "不能把消息发给自己")
		_, err = messenger.Send(ctxB, "suga-a", "hi", personalprocess.ModeFollowUp)
		if err != nil {
			assert.NotContains(t, err.Error(), "不能把消息发给自己")
		}
	})
	t.Run("without a hosted session the process is self", func(t *testing.T) {
		peers, err := messenger.Peers(context.Background())
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, len(peers))
	})
}

// hostedProbe is a tool a sub-agent calls to report the hosted session its ctx
// carries.
type hostedProbe struct {
	mu   sync.Mutex
	seen []string
}

func (p *hostedProbe) Name() string        { return "hosted_probe" }
func (p *hostedProbe) Description() string { return "report the hosted session" }
func (p *hostedProbe) ToolMeta() tools.Meta {
	return tools.Meta{Category: tools.CategoryRead}
}
func (p *hostedProbe) Schema() agentcore.ToolSchema {
	return agentcore.ToolSchema{Name: "hosted_probe", Description: p.Description(),
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}}
}
func (p *hostedProbe) Execute(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	id, _ := personal.HostedSessionFrom(ctx)
	p.mu.Lock()
	p.seen = append(p.seen, id)
	p.mu.Unlock()
	return &agentcore.ToolResult{CallID: call.CallID, Name: "hosted_probe", Content: "ok"}, nil
}

// TestSubAgentKnowsItsHostedSession: a foreground sub-agent keeps the hosted
// session of its parent's turn ctx; a background one starts on a bare
// context.Background() and still finds it, as the root of its ParentSession
// chain in the session store.
func TestSubAgentKnowsItsHostedSession(t *testing.T) {
	workspace := manifestConfig(t)
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	dbPath, err := appconfig.ResolveCoreStorePath()
	assert.Require(t, assert.NoErr(t, err))
	repo, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))
	bg := context.Background()
	assert.Require(t, assert.NoErr(t, repo.CreateSession(bg, store.Session{ID: "root-session"})))
	// A sub-agent of a sub-agent: the chain has two links above the child.
	assert.Require(t, assert.NoErr(t, repo.CreateSession(bg, store.Session{ID: "mid-session",
		Meta: map[string]any{store.MetaKind: store.KindAgent, store.MetaParentSession: "root-session"}})))
	assert.Require(t, assert.NoErr(t, repo.Close()))

	run := func(t *testing.T, ctx context.Context, parent string, background bool) []string {
		t.Helper()
		srv, _ := scriptedChildServer(t, []string{childToolCall("c1", "hosted_probe", map[string]any{})})
		setProviders(t, map[string]any{"openai": map[string]any{"api_key": "k", "base_url": srv.URL}})
		probe := &hostedProbe{}
		s := &subAgents{workspace: workspace, ruleCWD: workspace, settings: appconfig.AgentSettings{MaxSteps: 6},
			extraTools: []agentcore.Tool{probe}}
		_, err := s.RunAgent(ctx, native.AgentRequest{Type: native.AgentExplore, Description: "d", Prompt: "do it",
			Background: background, CallID: "call-1", ParentSession: parent})
		assert.Require(t, assert.NoErr(t, err))
		return probe.seen
	}
	t.Run("foreground inherits the turn ctx", func(t *testing.T) {
		ctx := personal.WithHostedSession(bg, "hosted-from-ctx")
		assert.Eq(t, []string{"hosted-from-ctx"}, run(t, ctx, "root-session", false))
	})
	t.Run("background finds the root of the parent chain", func(t *testing.T) {
		assert.Eq(t, []string{"root-session"}, run(t, bg, "mid-session", true))
	})
	t.Run("background of a hosted session itself", func(t *testing.T) {
		assert.Eq(t, []string{"root-session"}, run(t, bg, "root-session", true))
	})
}

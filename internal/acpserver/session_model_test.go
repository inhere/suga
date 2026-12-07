package acpserver

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
)

// modelCtxOpen opens runtimes over one store and records the model the server
// put on the context of every opening.
type modelCtxOpen struct {
	mu     sync.Mutex
	dbPath string
	models []string
}

func (o *modelCtxOpen) factory() OpenRuntime {
	return func(ctx context.Context, _ string, _ bool, _ []mcp.ServerSettings, _ TurnGate, _ *agentdef.Effective) (Runtime, error) {
		o.mu.Lock()
		o.models = append(o.models, SessionModelFrom(ctx))
		o.mu.Unlock()
		repo, err := store.Open(o.dbPath)
		if err != nil {
			return Runtime{}, err
		}
		runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok"))})
		if err != nil {
			_ = repo.Close()
			return Runtime{}, err
		}
		return Runtime{Runner: runner, Close: repo.Close,
			Models:       []ModelOption{{Ref: "p/m1", Name: "m1"}, {Ref: "p/m2", Name: "m2"}},
			CurrentModel: func() string { return "p/m1" },
			SwitchModel:  func(_ context.Context, _, ref string) (string, error) { return ref, nil }}, nil
	}
}

func (o *modelCtxOpen) last() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.models[len(o.models)-1]
}

func TestACPSessionModelSurvivesTurnsAndRestores(t *testing.T) {
	open := &modelCtxOpen{dbPath: filepath.Join(t.TempDir(), "db", "sessions.db")}
	ctx := testCtx(t)
	cwd := t.TempDir()
	prompt := func(conn *acp.ClientSideConnection, id acp.SessionId) {
		t.Helper()
		_, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: id, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
		assert.NoErr(t, err)
	}
	conn := connectPersonalACP(t, open.factory(), &testACPClient{selected: "allow"})
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd})
	assert.Require(t, assert.NoErr(t, err))

	t.Run("a session without a pick opens on the default", func(t *testing.T) {
		prompt(conn, created.SessionId)
		assert.Eq(t, "", open.last())
	})
	t.Run("the picked model rides every later turn", func(t *testing.T) {
		_, err := conn.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionModel, "p/m2"))
		assert.NoErr(t, err)
		prompt(conn, created.SessionId)
		assert.Eq(t, "p/m2", open.last())
		prompt(conn, created.SessionId)
		assert.Eq(t, "p/m2", open.last())
	})

	// The runner persists a model switch in the session meta; stand in for it
	// (the stub runner's own turns rewrite the meta with its empty model).
	saveMeta := func() {
		t.Helper()
		rt, err := open.factory()(ctx, cwd, true, nil, nil, nil)
		assert.Require(t, assert.NoErr(t, err))
		assert.NoErr(t, rt.Runner.SaveSessionMeta(ctx, string(created.SessionId), map[string]any{"provider": "p", "model": "m2"}))
		assert.NoErr(t, rt.close())
	}

	t.Run("load restores the session's model for its first prompt", func(t *testing.T) {
		saveMeta()
		loaded := connectPersonalACP(t, open.factory(), &testACPClient{selected: "allow"})
		answer, err := loaded.LoadSession(ctx, acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "p/m2", currentModelRef(answer.ConfigOptions))
		prompt(loaded, created.SessionId)
		assert.Eq(t, "p/m2", open.last())
	})
	t.Run("resume restores it and a new pick wins", func(t *testing.T) {
		saveMeta()
		resumed := connectPersonalACP(t, open.factory(), &testACPClient{selected: "allow"})
		answer, err := resumed.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "p/m2", currentModelRef(answer.ConfigOptions))
		prompt(resumed, created.SessionId)
		assert.Eq(t, "p/m2", open.last())
		_, err = resumed.SetSessionConfigOption(ctx, selectOption(created.SessionId, configOptionModel, "p/m1"))
		assert.NoErr(t, err)
		prompt(resumed, created.SessionId)
		assert.Eq(t, "p/m1", open.last())
	})
}

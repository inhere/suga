package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/web"
	"github.com/inhere/suga/internal/wiring"
)

// openWebHosted turns the factory's Runtime into a hosted session the way the
// web session table will (kind, origin, registry, lock and front end are the
// web side's), with the scripted front end of the session directory tests.
func openWebHosted(t *testing.T, ctx context.Context, req web.OpenRequest, prompt string) (*web.Runtime, *hosted) {
	t.Helper()
	rt, err := webOpenSession(ctx, req)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = rt.Close() })
	front := newSessDirFront(prompt)
	o := rt.Options
	o.Origin, o.Mode, o.NewTitle = personal.OriginWeb, host.OpenNew, "New chat"
	o.Kind, o.Register, o.HoldLock, o.Claim, o.Interactive = sessDirKind, true, true, true, true
	o.Frontend, o.CanAsk = front, func() bool { return true }
	hs, err := host.Open(ctx, o)
	assert.Require(t, assert.NoErr(t, err))
	hs.SetInput(front)
	t.Cleanup(func() { hs.Close(host.CloseExit) })
	return rt, &hosted{host: hs, front: front, done: make(chan error, 1)}
}

func TestWebOpenSession(t *testing.T) {
	t.Run("two directories keep their own approval rules and agent definitions", func(t *testing.T) {
		e := newSessDirEnv(t)
		assert.NoErr(t, gkconfig.Set("tools.allow_write", true))
		write := []sessDirCall{{"file_write", map[string]any{"path": "docs/x.md", "content": "docs\n"}}}
		e.model.steps["A"], e.model.steps["B"] = write, write
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()

		rtA, a := openWebHosted(t, ctx, web.OpenRequest{Cwd: e.A}, "SESSDIR-TASK-A go")
		rtB, b := openWebHosted(t, ctx, web.OpenRequest{Cwd: e.B}, "SESSDIR-TASK-B go")
		assert.Eq(t, e.A, rtA.Options.Dir)
		assert.Eq(t, e.B, rtB.Options.Dir)
		runAll(t, a, b)

		// A's deny rule on docs/** applies to A only.
		assert.False(t, fileAt(filepath.Join(e.A, "docs", "x.md")), "A's rule denies the write")
		assert.True(t, fileAt(filepath.Join(e.B, "docs", "x.md")), "B has no such rule")
		// A new session (not a resume) dispatches the project definition of its
		// own directory only.
		assert.Contains(t, e.model.record("A").agents, "a-only")
		assert.NotContains(t, e.model.record("B").agents, "a-only")
	})

	t.Run("cwd that does not exist", func(t *testing.T) {
		e := newSessDirEnv(t)
		_, err := webOpenSession(context.Background(), web.OpenRequest{Cwd: filepath.Join(e.C, "missing")})
		assert.True(t, errors.Is(err, web.ErrCwdMissing), "%v", err)
		file := filepath.Join(e.C, "file.txt")
		assert.NoErr(t, os.WriteFile(file, []byte("x"), 0o644))
		_, err = webOpenSession(context.Background(), web.OpenRequest{Cwd: file})
		assert.True(t, errors.Is(err, web.ErrCwdMissing), "%v", err)
	})

	t.Run("host options carry the chat runtime pieces", func(t *testing.T) {
		e := newSessDirEnv(t)
		assert.NoErr(t, gkconfig.Set("hooks.stop_background", true))
		rt, err := webOpenSession(context.Background(), web.OpenRequest{Cwd: e.A, Approval: "auto"})
		assert.Require(t, assert.NoErr(t, err))
		defer rt.Close()
		o := rt.Options
		assert.Eq(t, "auto", o.ApprovalMode)
		assert.True(t, o.StopBackground)
		assert.NotNil(t, o.Runner)
		assert.NotNil(t, o.Tasks)
		assert.NotNil(t, o.Asker)
		assert.NotNil(t, o.Translator)
		assert.NotNil(t, o.BeforeClaim)
		// Without SetCallRewriter the PreToolUse gate is never installed.
		assert.NotNil(t, o.SetCallRewriter)
		assert.True(t, o.Idle.After > 0)

		_, err = webOpenSession(context.Background(), web.OpenRequest{Cwd: e.A, Approval: "bogus"})
		assert.Err(t, err)
	})

	t.Run("the factory creates the store and the read-only handle sees the session", func(t *testing.T) {
		e := newSessDirEnv(t)
		_, err := openWebStore()
		assert.True(t, errors.Is(err, web.ErrNoStore), "%v", err)
		e.model.steps["A"] = nil
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		_, a := openWebHosted(t, ctx, web.OpenRequest{Cwd: e.A}, "SESSDIR-TASK-A go")
		repo, err := openWebStore()
		assert.Require(t, assert.NoErr(t, err))
		defer repo.Close()
		got, err := repo.GetSession(ctx, a.host.ID())
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, personal.OriginWeb, store.SessionOrigin(got))
	})

	t.Run("resume follows the session's model and agent", func(t *testing.T) {
		ws := setupAddDirsRun(t)
		writeAgentFile(t, ws, "reviewer", "---\nname: reviewer\ntools: [file_read, file_grep]\nread_only: true\n---\nReview only.\n")
		writeAgentFile(t, ws, "helper", "---\nname: helper\ndescription: project helper\n---\nHelp.\n")
		assert.NoErr(t, gkconfig.Set("providers", map[string]any{
			"openai": map[string]any{"type": "openai", "api_key": "k", "base_url": "http://127.0.0.1:1"},
		}))
		newCarrySession(t, "web-plain", ws, "")
		newCarrySession(t, "web-agent", ws, "reviewer")

		errStop := errors.New("stop before the runtime opens")
		var spec wiring.SessionSpec
		old := openSession
		openSession = func(_ context.Context, s wiring.SessionSpec) (*wiring.Session, error) {
			spec = s
			return nil, errStop
		}
		t.Cleanup(func() { openSession = old })

		_, err := webOpenSession(context.Background(), web.OpenRequest{Cwd: ws, ResumeID: "web-agent"})
		assert.True(t, errors.Is(err, errStop), "%v", err)
		assert.Eq(t, ws, spec.Dir)
		assert.Eq(t, "openai/gpt-4o-mini", spec.Options.Model)
		assert.Eq(t, "reviewer", spec.Options.Agent.Name)
		assert.Eq(t, []string{"file_read", "file_grep"}, spec.Options.Agent.Tools)
		assert.True(t, spec.Options.ReadOnly)
		assert.True(t, spec.Options.ChatMode)

		_, err = webOpenSession(context.Background(), web.OpenRequest{Cwd: ws, ResumeID: "web-plain", Model: "openai/gpt-4o"})
		assert.True(t, errors.Is(err, errStop), "%v", err)
		assert.Eq(t, "openai/gpt-4o", spec.Options.Model) // explicit model kept
		assert.Eq(t, "", spec.Options.Agent.Name)
		names := map[string]bool{}
		for _, def := range spec.Options.Agent.Dispatch {
			names[def.Name] = true
		}
		assert.True(t, names["helper"])
	})
}

func TestWebInfo(t *testing.T) {
	setupAddDirsRun(t)
	assert.NoErr(t, gkconfig.Set("providers", map[string]any{
		"openai": map[string]any{"type": "openai", "api_key": "k", "base_url": "http://127.0.0.1:1",
			"models": map[string]any{"gpt-4o": map[string]any{}, "gpt-4o-mini": map[string]any{}}},
	}))
	info, err := webInfo(context.Background(), "dev")
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "openai/gpt-4o", info.DefaultModel)
	assert.Contains(t, info.Models, "openai/gpt-4o")
	assert.Contains(t, info.Models, "openai/gpt-4o-mini")
	assert.Eq(t, []string{"ask", "auto", "trust"}, info.Approvals)
}

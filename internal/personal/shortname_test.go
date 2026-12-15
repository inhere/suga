package personal

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// TestSessionShortNamePersistsOnce: the name is written at the first chat
// registration and reused by every later resume; a second writer never replaces
// it.
func TestSessionShortNamePersistsOnce(t *testing.T) {
	repo := openObserveRepo(t)
	prov := &scriptProv{name: "main", normal: func(int, *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
		return finalText("ok")
	}}
	runner := compactRunner(t, repo, prov, nil, nil)
	ctx := context.Background()
	model, err := runner.NewSession(ctx, "", "New chat")
	assert.Require(t, assert.NoErr(t, err))

	t.Run("a fresh session has no name", func(t *testing.T) {
		name, err := runner.SessionShortName(ctx, model.ID)
		assert.NoErr(t, err)
		assert.Eq(t, "", name)
	})
	t.Run("the name is stored and read back", func(t *testing.T) {
		assert.NoErr(t, runner.SaveSessionShortName(ctx, model.ID, "suga-k7"))
		name, err := runner.SessionShortName(ctx, model.ID)
		assert.NoErr(t, err)
		assert.Eq(t, "suga-k7", name)
	})
	t.Run("a later writer does not replace it", func(t *testing.T) {
		assert.NoErr(t, runner.SaveSessionShortName(ctx, model.ID, "other-aa"))
		name, err := runner.SessionShortName(ctx, model.ID)
		assert.NoErr(t, err)
		assert.Eq(t, "suga-k7", name)
	})
	t.Run("an empty name is ignored", func(t *testing.T) {
		fresh, err := runner.NewSession(ctx, "", "New chat")
		assert.Require(t, assert.NoErr(t, err))
		assert.NoErr(t, runner.SaveSessionShortName(ctx, fresh.ID, "  "))
		name, err := runner.SessionShortName(ctx, fresh.ID)
		assert.NoErr(t, err)
		assert.Eq(t, "", name)
	})
	t.Run("an unknown session reports not found", func(t *testing.T) {
		_, err := runner.SessionShortName(ctx, "nope")
		assert.Err(t, err)
	})
}

// TestResolveSessionSelector covers the selector order: full id, unique id
// prefix, then a unique short name, with ambiguity reported for both kinds.
func TestResolveSessionSelector(t *testing.T) {
	ctx := context.Background()
	repo, err := store.Open(filepath.Join(t.TempDir(), "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	for _, sess := range []store.Session{
		{ID: "sess-full-0001"},
		{ID: "sess-prefix-aaaa", Meta: map[string]any{"short_name": "suga-k7"}},
		{ID: "sess-prefix-bbbb", Meta: map[string]any{"short_name": " other-aa "}},
		{ID: "dup-0001", Meta: map[string]any{"short_name": "same-name"}},
		{ID: "dup-0002", Meta: map[string]any{"short_name": "same-name"}},
	} {
		assert.Require(t, assert.NoErr(t, repo.CreateSession(ctx, sess)))
	}

	t.Run("full id resolves to itself", func(t *testing.T) {
		id, err := ResolveSessionSelector(ctx, repo, "sess-full-0001")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "sess-full-0001", id)
	})
	t.Run("unique id prefix resolves", func(t *testing.T) {
		id, err := ResolveSessionSelector(ctx, repo, "sess-full")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "sess-full-0001", id)
	})
	t.Run("unique short name resolves ignoring case", func(t *testing.T) {
		id, err := ResolveSessionSelector(ctx, repo, "SUGA-K7")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "sess-prefix-aaaa", id)
		id, err = ResolveSessionSelector(ctx, repo, "other-aa")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "sess-prefix-bbbb", id)
	})
	t.Run("ambiguous id prefix reports prefix ambiguity", func(t *testing.T) {
		_, err := ResolveSessionSelector(ctx, repo, "sess-prefix")
		assert.Err(t, err)
		assert.True(t, errors.Is(err, ErrSessionPrefixAmbiguous), "got %v", err)
	})
	t.Run("ambiguous short name reports the same ambiguity", func(t *testing.T) {
		_, err := ResolveSessionSelector(ctx, repo, "same-name")
		assert.Err(t, err)
		assert.True(t, errors.Is(err, ErrSessionPrefixAmbiguous), "got %v", err)
	})
	t.Run("unknown selector wraps session not found", func(t *testing.T) {
		_, err := ResolveSessionSelector(ctx, repo, "no-such-session")
		assert.Err(t, err)
		assert.True(t, errors.Is(err, store.ErrSessionNotFound), "got %v", err)
	})
	t.Run("empty selector wraps session not found", func(t *testing.T) {
		_, err := ResolveSessionSelector(ctx, repo, "  ")
		assert.Err(t, err)
		assert.True(t, errors.Is(err, store.ErrSessionNotFound), "got %v", err)
	})
	t.Run("SessionShortNameOf reads and trims the meta key", func(t *testing.T) {
		assert.Eq(t, "suga-k7", SessionShortNameOf(store.Session{Meta: map[string]any{"short_name": "suga-k7"}}))
		assert.Eq(t, "other-aa", SessionShortNameOf(store.Session{Meta: map[string]any{"short_name": " other-aa "}}))
		assert.Eq(t, "", SessionShortNameOf(store.Session{}))
		assert.Eq(t, "", SessionShortNameOf(store.Session{Meta: map[string]any{"short_name": 42}}))
	})
}

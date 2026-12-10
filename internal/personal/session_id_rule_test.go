package personal

import (
	"context"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
)

// A session id a caller chooses for a new session must be 12-40 characters;
// generated ids and sessions that already exist are not held to the rule.
func TestNewSessionCustomIDLength(t *testing.T) {
	ctx := context.Background()
	runner := compactRunner(t, openObserveRepo(t), &scriptProv{name: "main"}, nil, nil)

	t.Run("too short and too long are rejected", func(t *testing.T) {
		for _, id := range []string{strings.Repeat("a", 11), strings.Repeat("a", 41)} {
			_, err := runner.NewSession(ctx, id, "t")
			assert.Require(t, assert.Err(t, err))
			assert.StrContains(t, err.Error(), "12-40")
			_, err = runner.LoadSession(ctx, id)
			assert.Eq(t, true, errorsIs(err, ErrSessionNotFound), "a rejected id must not create the session")
		}
	})

	t.Run("12 and 40 characters and a generated id are accepted", func(t *testing.T) {
		for _, id := range []string{strings.Repeat("b", 12), strings.Repeat("c", 40)} {
			model, err := runner.NewSession(ctx, id, "t")
			assert.NoErr(t, err)
			assert.Eq(t, id, model.ID)
		}
		model, err := runner.NewSession(ctx, "", "t")
		assert.NoErr(t, err)
		assert.NotEmpty(t, model.ID)
	})

	t.Run("an existing short session still loads", func(t *testing.T) {
		repo := openObserveRepo(t)
		legacy := compactRunner(t, repo, &scriptProv{name: "main"}, nil, nil)
		assert.NoErr(t, repo.CreateSession(ctx, store.Session{ID: "old-short", Status: store.SessionOpen}))
		model, err := legacy.LoadSession(ctx, "old-short")
		assert.NoErr(t, err)
		assert.Eq(t, "old-short", model.ID)
	})
}

// A handoff with a short new id is refused before the summary model is called.
func TestHandoffRejectsShortNewID(t *testing.T) {
	repo, runner, prov, src := handoffSource(t)
	ctx := context.Background()
	before := len(prov.sumReqs)

	_, err := runner.Handoff(ctx, HandoffRequest{SourceID: src, NewID: "too-short"})
	assert.Require(t, assert.Err(t, err))
	assert.StrContains(t, err.Error(), "12-40")
	assert.Eq(t, before, len(prov.sumReqs), "no summary call for a rejected id")
	_, err = repo.GetSession(ctx, "too-short")
	assert.Eq(t, true, errorsIs(err, ErrSessionNotFound))
}

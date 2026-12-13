package host

import (
	"context"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
)

type parentKey struct{}

// BeginTurnOn derives the turn's context (and the TurnRunner's) from the parent
// it is given: the parent's values reach both, and the turn ends with the
// parent. Reverse verification: deriving from Context() drops the value.
func TestBeginTurnOnDerivesFromTheGivenParent(t *testing.T) {
	runner, _ := hostRunner(t)
	var seen context.Context
	o := acpOpen(runner, nil)
	o.TurnRunner = func(ctx context.Context) (*personal.Runner, func() error, error) {
		seen = ctx
		return runner, nil, nil
	}
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	defer sess.Close(CloseExit)

	bound, stop := sess.Bind(context.WithValue(testCtx(t), parentKey{}, "request"))
	defer stop()
	turn, err := sess.BeginTurnOn(bound, Input{Text: "hi", Mode: ModeFollowUp, Source: SourcePrompt})
	assert.Require(t, assert.NoErr(t, err))
	defer turn.Finish()
	assert.Eq(t, "request", seen.Value(parentKey{}))
	assert.Eq(t, "request", turn.Context().Value(parentKey{}))
	// What Context() carries (the lock credential) rides along.
	assert.True(t, personal.HeldIn(turn.Context(), sess.ID()))
	stop()
	assert.Err(t, turn.Context().Err())
}

// TakeQueued merges what waits, without blocking, like Next does; nothing waiting
// is not an input, and an exit that began hands out nothing. With
// SetQueueWhenIdle a delivery to an idle inbox is acknowledged as queued.
func TestInboxTakeQueuedAndQueueWhenIdle(t *testing.T) {
	in := NewInbox()
	_, ok := in.TakeQueued()
	assert.False(t, ok)

	queued, _, err := in.Enqueue(Queued{Line: "a", Hops: 1, ID: "a"})
	assert.Require(t, assert.NoErr(t, err))
	assert.False(t, queued) // idle: the front end would start a turn with it
	in.SetQueueWhenIdle(true)
	queued, _, err = in.Enqueue(Queued{Line: "b", Hops: 2, ID: "b"})
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, queued)

	res, ok := in.TakeQueued()
	assert.Require(t, assert.True(t, ok))
	assert.Len(t, res.Batch, 2)
	assert.Eq(t, 2, res.Input.Hops)
	assert.Eq(t, "a\nb", res.Input.Text)
	_, ok = in.TakeQueued()
	assert.False(t, ok)

	_, _, err = in.Enqueue(Queued{Line: "c", ID: "c"})
	assert.Require(t, assert.NoErr(t, err))
	in.BeginExit()
	_, ok = in.TakeQueued()
	assert.False(t, ok)
	assert.Eq(t, 1, in.DiscardQueued())
}

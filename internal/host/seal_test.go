package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

func TestSessionSealInputs(t *testing.T) {
	t.Run("seals deliveries and rejects later input", func(t *testing.T) {
		sess := NewSession(context.Background(), nil, "s-seal", nil)
		_, settled, err := sess.EnqueueDelivery("m1", false, "hello", "cli", "", 0, nil)
		assert.NoErr(t, err)
		assert.Eq(t, 1, sess.PendingInputs())

		assert.Eq(t, 1, sess.SealInputs())
		assert.Eq(t, 0, sess.PendingInputs())
		select {
		case err := <-settled:
			assert.True(t, errors.Is(err, personalprocess.ErrDiscarded), "settled = %v", err)
		case <-time.After(time.Second):
			t.Fatal("queued delivery got no receipt")
		}

		_, _, err = sess.EnqueueDelivery("m2", false, "again", "cli", "", 0, nil)
		assert.True(t, errors.Is(err, personalprocess.ErrSessionClosed), "err = %v", err)
		_, _, err = sess.Deliver(personalprocess.DeliverRequest{Text: "again", From: "cli"})
		assert.True(t, errors.Is(err, personalprocess.ErrSessionClosed), "err = %v", err)
		res := sess.Submit(Input{Text: "again"})
		assert.Eq(t, DispositionRejected, res.Disposition)
	})
}

func TestLoopRefusedBatchSettles(t *testing.T) {
	t.Run("a delivery refused by Intercept gets a failure receipt", func(t *testing.T) {
		model := &testModel{}
		var sess *Session
		var settled <-chan error
		fe := newTestFront(func(*testFront) {
			var err error
			_, settled, err = sess.EnqueueDelivery("m1", true, "refused", "cli", "", 0, nil)
			assert.NoErr(t, err)
		})
		fe.intercept = func(Input) Decision { return Decision{Handled: true} }
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		select {
		case err := <-settled:
			assert.True(t, errors.Is(err, personalprocess.ErrFailed), "settled = %v", err)
		case <-time.After(time.Second):
			t.Fatal("refused delivery got no receipt")
		}
	})
}

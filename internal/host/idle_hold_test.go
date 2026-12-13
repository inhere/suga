package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// The idle consolidation runs on the scheduler's context, which does not derive
// from the session's: it must still find the session's lock hold, or it would wait
// for the file lock its own session holds (30s) and then fail.
func TestIdleConsolidationUnderTheSessionHold(t *testing.T) {
	runner, _ := hostRunner(t)
	o := chatOpen(runner, nil)
	o.Register = false
	o.Idle = IdleOptions{After: time.Hour}
	sess, err := Open(testCtx(t), o)
	assert.Require(t, assert.NoErr(t, err))
	defer sess.Close(CloseExit)
	idle := sess.Idle()
	assert.Require(t, assert.NotNil(t, idle))
	idle.lastInput.Store(1 << 30)

	// The ctx stands for the scheduler's: it carries no credential. A wait for the
	// session lock would end at its deadline; under the hold the run returns at once.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	err = idle.run(ctx)
	assert.False(t, errors.Is(err, context.DeadlineExceeded), "idle consolidation waited for its own session's lock")
	assert.True(t, time.Since(start) < 2*time.Second)
}

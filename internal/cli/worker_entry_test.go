package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/wiring"
)

// TestWorkerEntry dispatches through the real command tree and captures the
// wiring.Options each entry opens its runtime with: only chat (not read-only)
// offers workers (GR110).
func TestWorkerEntry(t *testing.T) {
	setupAddDirsRun(t)
	errStop := errors.New("stop before the runtime opens")
	run := func(t *testing.T, args ...string) wiring.Options {
		t.Helper()
		var got wiring.Options
		old := openSession
		openSession = func(_ context.Context, spec wiring.SessionSpec) (*wiring.Session, error) {
			got = spec.Options
			return nil, errStop
		}
		t.Cleanup(func() { openSession = old })
		var stdout, stderr bytes.Buffer
		err := newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs(args)
		assert.ErrIs(t, err, errStop)
		return got
	}
	t.Run("chat enables workers", func(t *testing.T) {
		assert.True(t, run(t, "chat", "--session-id", "we1").Worker.Enabled)
	})
	t.Run("run does not", func(t *testing.T) {
		assert.False(t, run(t, "run", "--prompt", "x", "--session-id", "we2").Worker.Enabled)
	})
	t.Run("chat --read-only keeps the switch on but wiring refuses it", func(t *testing.T) {
		got := run(t, "chat", "--read-only", "--session-id", "we3")
		// The entry says chat; the runtime also requires !ReadOnly (wireWorker).
		assert.True(t, got.ReadOnly)
	})
}

package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/testutil"
)

// otherLiveRecord registers the parent process as another live owner of
// sessionID (a record without a start time falls back to the PID alone).
func otherLiveRecord(t *testing.T, root, sessionID string) personalprocess.Record {
	t.Helper()
	assert.Require(t, assert.NoErr(t, os.MkdirAll(root, 0o700)))
	pid := os.Getppid()
	record := personalprocess.Record{
		PID: pid, SessionID: sessionID, Name: "old-k1", CWD: "/old/cwd", Kind: "chat", Host: "h", State: "idle",
		Socket: filepath.Join(root, strconv.Itoa(pid)+".sock"), StartedAt: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
	data, err := json.Marshal(record)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, strconv.Itoa(pid)+".json"), data, 0o600)))
	return record
}

func claimRunner(t *testing.T, processRoot string) *personal.Runner {
	t.Helper()
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok")), ProcessRoot: processRoot})
	assert.Require(t, assert.NoErr(t, err))
	return runner
}

func TestClaimSession(t *testing.T) {
	ctx := context.Background()
	t.Run("a free session is claimed and the lock is released", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		release, err := claimSession(ctx, claimRunner(t, root), "s-free", 0, false, nil)
		assert.Require(t, assert.NoErr(t, err))
		release()
		release() // idempotent
		again, err := claimSession(ctx, claimRunner(t, root), "s-free", 0, false, nil)
		assert.NoErr(t, err)
		again()
	})
	t.Run("a live owner refuses and the message names it", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		other := otherLiveRecord(t, root, "s-live")
		_, err := claimSession(ctx, claimRunner(t, root), "s-live", 0, false, nil)
		assert.True(t, errors.Is(err, personalprocess.ErrSessionLive))
		assert.True(t, errors.Is(err, ErrSessionLive))
		var refused *ClaimError
		assert.Require(t, assert.True(t, errors.As(err, &refused)))
		assert.Eq(t, ClaimLive, refused.Reason)
		assert.Eq(t, "s-live", refused.Params["session"])
		for _, want := range []string{"pid=" + strconv.Itoa(other.PID), "old-k1", "/old/cwd"} {
			assert.StrContains(t, refused.Params["others"].(string), want)
		}
		// The refusal released the claim lock: the next opener is not blocked by it.
		release, lockErr := personalprocess.ClaimSession(ctx, root, "s-live", 0)
		assert.NoErr(t, lockErr)
		_ = release()
	})
	t.Run("another session is not affected", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		otherLiveRecord(t, root, "s-live")
		release, err := claimSession(ctx, claimRunner(t, root), "s-else", 0, false, nil)
		assert.NoErr(t, err)
		release()
	})
	t.Run("takeover of an owner that cannot be reached fails instead of killing it", func(t *testing.T) {
		root := filepath.Join(testutil.Dir(t), "run")
		otherLiveRecord(t, root, "s-live")
		_, err := claimSession(ctx, claimRunner(t, root), "s-live", 0, true, nil)
		assert.Err(t, err)
	})
}

func TestTakeoverEndsSession(t *testing.T) {
	t.Run("an idle session cancels its context with the taker's pid", func(t *testing.T) {
		s := NewSession(context.Background(), nil, "s1", nil)
		assert.NoErr(t, s.takeover("4242"))
		by, ok := TakenOverBy(s.Context())
		assert.True(t, ok)
		assert.Eq(t, "4242", by)
		assert.True(t, s.Closing())
		assert.True(t, errors.Is(context.Cause(s.Context()), ErrTakenOver))
	})
	t.Run("a session running a turn declines", func(t *testing.T) {
		s := NewSession(context.Background(), nil, "s1", nil)
		s.Inbox().SetBusy(true)
		assert.True(t, errors.Is(s.takeover("1"), personalprocess.ErrTakeoverBusy))
		_, ok := TakenOverBy(s.Context())
		assert.False(t, ok)
		assert.False(t, s.Closing())
	})
	t.Run("taking one session over leaves another alone", func(t *testing.T) {
		a := NewSession(context.Background(), nil, "a", nil)
		b := NewSession(context.Background(), nil, "b", nil)
		assert.NoErr(t, a.takeover("7"))
		_, ok := TakenOverBy(b.Context())
		assert.False(t, ok)
		assert.NoErr(t, b.Context().Err())
	})
}

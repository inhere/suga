package chat

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/inhere/suga/internal/host"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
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
	repo, err := store.Open(newTestStorePath(t))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok")), ProcessRoot: processRoot})
	assert.Require(t, assert.NoErr(t, err))
	return runner
}

func TestClaimSession(t *testing.T) {
	ctx := context.Background()
	t.Run("a free session is claimed and the lock is released", func(t *testing.T) {
		root := filepath.Join(shortTestHome(t), "run")
		release, err := claimSession(ctx, claimRunner(t, root), "s-free", false, &strings.Builder{}, nil)
		assert.Require(t, assert.NoErr(t, err))
		release()
		release() // idempotent
		again, err := claimSession(ctx, claimRunner(t, root), "s-free", false, &strings.Builder{}, nil)
		assert.NoErr(t, err)
		again()
	})
	t.Run("a live owner refuses and the message names it", func(t *testing.T) {
		root := filepath.Join(shortTestHome(t), "run")
		other := otherLiveRecord(t, root, "s-live")
		_, err := claimSession(ctx, claimRunner(t, root), "s-live", false, &strings.Builder{}, nil)
		assert.True(t, errors.Is(err, personalprocess.ErrSessionLive))
		for _, want := range []string{"pid=" + strconv.Itoa(other.PID), "old-k1", "/old/cwd", "--takeover"} {
			assert.StrContains(t, err.Error(), want)
		}
		// The refusal released the claim lock: the next opener is not blocked by it.
		release, lockErr := personalprocess.ClaimSession(ctx, root, "s-live", 0)
		assert.NoErr(t, lockErr)
		_ = release()
	})
	t.Run("another session is not affected", func(t *testing.T) {
		root := filepath.Join(shortTestHome(t), "run")
		otherLiveRecord(t, root, "s-live")
		release, err := claimSession(ctx, claimRunner(t, root), "s-else", false, &strings.Builder{}, nil)
		assert.NoErr(t, err)
		release()
	})
	t.Run("takeover of an owner that cannot be reached fails instead of killing it", func(t *testing.T) {
		root := filepath.Join(shortTestHome(t), "run")
		otherLiveRecord(t, root, "s-live")
		_, err := claimSession(ctx, claimRunner(t, root), "s-live", true, &strings.Builder{}, nil)
		assert.Err(t, err)
	})
}

func TestTakeoverEndsChat(t *testing.T) {
	t.Run("an idle chat cancels its run with the taker's pid", func(t *testing.T) {
		runCtx, cancel := context.WithCancelCause(context.Background())
		state := &chatState{source: &chatInputSource{inbox: host.NewInbox()}, cancelRun: cancel}
		assert.NoErr(t, state.takeover("4242"))
		by, ok := takenOverBy(runCtx)
		assert.True(t, ok)
		assert.Eq(t, "4242", by)
	})
	t.Run("a chat running a turn declines", func(t *testing.T) {
		runCtx, cancel := context.WithCancelCause(context.Background())
		busy := &chatInputSource{inbox: host.NewInbox()}
		busy.inbox.SetBusy(true)
		state := &chatState{source: busy, cancelRun: cancel}
		assert.True(t, errors.Is(state.takeover("1"), personalprocess.ErrTakeoverBusy))
		_, ok := takenOverBy(runCtx)
		assert.False(t, ok)
	})
}

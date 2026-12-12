package process

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

func TestResolveAmbiguousListsCandidates(t *testing.T) {
	started := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	records := []Record{
		{PID: 11, SessionID: "s1", Name: "a-k7", CWD: "/w/a", StartedAt: started},
		{PID: 22, SessionID: "s1", Name: "a-m2", CWD: "/w/b", StartedAt: started.Add(time.Hour)},
	}
	t.Run("error matches ErrAmbiguous and names every candidate", func(t *testing.T) {
		_, err := Resolve(records, "s1")
		assert.True(t, errors.Is(err, ErrAmbiguous))
		assert.Len(t, CandidatesOf(err), 2)
		for _, want := range []string{"pid=11", "pid=22", "a-k7", "a-m2", "/w/a", "/w/b"} {
			assert.StrContains(t, err.Error(), want)
		}
	})
	t.Run("a unique selector has no candidates", func(t *testing.T) {
		_, err := Resolve(records, "nope")
		assert.Empty(t, CandidatesOf(err))
	})
}

func TestFindLive(t *testing.T) {
	records := []Record{{PID: 1, SessionID: "s"}, {PID: 2, SessionID: "s"}, {PID: 3, SessionID: "other"}}
	t.Run("excludes self and other sessions", func(t *testing.T) {
		got := FindLive(records, "s", 1, 0)
		assert.Len(t, got, 1)
		assert.Eq(t, 2, got[0].PID)
	})
	t.Run("none", func(t *testing.T) {
		assert.Empty(t, FindLive(records, "zzz", 1, 0))
	})
	t.Run("error matches ErrSessionLive", func(t *testing.T) {
		err := &LiveSessionError{SessionID: "s", Others: records[:1]}
		assert.True(t, errors.Is(err, ErrSessionLive))
		assert.True(t, strings.Contains(err.Error(), "pid=1"))
	})
}

func startTakeoverServer(t *testing.T, root, session string, handler TakeoverFunc) *Server {
	t.Helper()
	server, err := StartMessages(root, session, "n-k1", "/w", nil, nil, nil)
	assert.Require(t, assert.NoErr(t, err))
	if handler != nil {
		server.SetTakeover(handler)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server
}

func TestRequestTakeover(t *testing.T) {
	t.Run("handler runs with the requester and the request is accepted", func(t *testing.T) {
		root := t.TempDir()
		var got string
		server := startTakeoverServer(t, root, "s1", func(by string) error { got = by; return nil })
		assert.NoErr(t, RequestTakeover(server.Record(), "777"))
		assert.Eq(t, "777", got)
	})
	t.Run("a busy process refuses", func(t *testing.T) {
		root := t.TempDir()
		server := startTakeoverServer(t, root, "s1", func(string) error { return ErrTakeoverBusy })
		assert.True(t, errors.Is(RequestTakeover(server.Record(), "1"), ErrTakeoverBusy))
	})
	t.Run("a process without a handler is unsupported", func(t *testing.T) {
		root := t.TempDir()
		server := startTakeoverServer(t, root, "s1", nil)
		assert.True(t, errors.Is(RequestTakeover(server.Record(), "1"), ErrTakeoverUnsupported))
	})
}

func TestWaitGone(t *testing.T) {
	t.Run("returns once the record is gone", func(t *testing.T) {
		root := t.TempDir()
		server := startTakeoverServer(t, root, "s1", nil)
		// Our own pid is excluded as "self", so use a different self pid to see the record.
		go func() { time.Sleep(150 * time.Millisecond); _ = server.Close() }()
		assert.NoErr(t, WaitGone(context.Background(), root, "s1", os.Getpid()+1, 0, 3*time.Second))
	})
	t.Run("times out with the live records", func(t *testing.T) {
		root := t.TempDir()
		startTakeoverServer(t, root, "s1", nil)
		err := WaitGone(context.Background(), root, "s1", os.Getpid()+1, 0, 150*time.Millisecond)
		assert.True(t, errors.Is(err, ErrSessionLive))
	})
}

// Two openers claiming one session at once are serialised: the second waits for
// the first to release, so it sees the first one's record.
func TestClaimSessionSerialises(t *testing.T) {
	root := t.TempDir()
	release, err := ClaimSession(context.Background(), root, "s1", time.Second)
	assert.Require(t, assert.NoErr(t, err))
	t.Run("second claim waits and times out while the first holds it", func(t *testing.T) {
		_, err := ClaimSession(context.Background(), root, "s1", 200*time.Millisecond)
		assert.True(t, errors.Is(err, ErrSessionLocked))
	})
	t.Run("other sessions are independent", func(t *testing.T) {
		other, err := ClaimSession(context.Background(), root, "s2", 0)
		assert.NoErr(t, err)
		_ = other()
	})
	t.Run("second claim proceeds after release", func(t *testing.T) {
		var wg sync.WaitGroup
		wg.Add(1)
		var second func() error
		var secondErr error
		go func() {
			defer wg.Done()
			second, secondErr = ClaimSession(context.Background(), root, "s1", 3*time.Second)
		}()
		time.Sleep(100 * time.Millisecond)
		_ = release()
		wg.Wait()
		assert.NoErr(t, secondErr)
		_ = second()
	})
}

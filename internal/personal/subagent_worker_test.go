package personal

import (
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal/store"
)

func TestWorkerRegistry(t *testing.T) {
	un1 := registerWorker("w1", "p1")
	un2 := registerWorker("w2", "p1")
	un3 := registerWorker("w3", "p2")
	assert.True(t, WorkerRunning("w1"))
	assert.Eq(t, []string{"w1", "w2"}, RunningWorkers("p1"))
	un1()
	un1()
	assert.False(t, WorkerRunning("w1"))
	assert.Eq(t, []string{"w2"}, RunningWorkers("p1"))
	un2()
	un3()
	assert.Empty(t, RunningWorkers("p1"))
}

func TestMetaWorkerRunning(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	sess := func(state string, seen time.Time) store.Session {
		return store.Session{Meta: map[string]any{metaWorkerState: state, metaWorkerSeenAt: seen.Format(time.RFC3339Nano)}}
	}
	assert.True(t, MetaWorkerRunning(sess("running", now.Add(-5*time.Minute+time.Second)), now))
	assert.False(t, MetaWorkerRunning(sess("running", now.Add(-5*time.Minute)), now))
	assert.False(t, MetaWorkerRunning(sess("ended", now), now))
	assert.False(t, MetaWorkerRunning(store.Session{Meta: map[string]any{metaWorkerState: "running"}}, now))
	assert.False(t, MetaWorkerRunning(store.Session{}, now))
}

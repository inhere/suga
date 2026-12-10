package personal

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/memory"
)

// judgedWrite simulates one successful governed write: Record (Match) first,
// then the memory_write event, as Governed does.
func judgedWrite(ctx context.Context, r *Runner, session string, s memory.Scope, action memory.Action, id, fp string) {
	r.MatchJudgedWrite(session, s.Kind, id, fp)
	r.RecordMemoryEvent(ctx, memory.Event{Type: memory.EventWrite, Scope: s, Backend: "files", Action: action, ID: id,
		Kind: memory.KindUser, Source: "tool"})
}

func newJudgedRunner(t *testing.T) (*Runner, context.Context, string, func() []map[string]any) {
	t.Helper()
	ctx := context.Background()
	repo := openObserveRepo(t)
	runner := newMemoryRunner(t, repo, &rulesProvider{}, nil)
	model, err := runner.NewSession(ctx, "judged-session", "t")
	assert.Require(t, assert.NoErr(t, err))
	turn := withObserveScope(ctx, model.ID, "turn-1")
	attrs := func() []map[string]any {
		var out []map[string]any
		for _, e := range eventsOf(t, repo, model.ID, memory.EventWrite) {
			out = append(out, e.Attrs)
		}
		return out
	}
	return runner, turn, model.ID, attrs
}

func TestJudgedMemoryFlow(t *testing.T) {
	user, project := memory.UserScope(), memory.ProjectScope("k")

	t.Run("matching write is judged and its event carries the source", func(t *testing.T) {
		r, turn, sid, attrs := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "My title", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
		assert.True(t, r.JudgedMemory(sid, "user", "a"))
		ev := attrs()
		assert.Eq(t, 1, len(ev))
		assert.Eq(t, "judge", ev[0]["approved_by"])
		assert.Eq(t, "My title", ev[0]["title"])
	})
	t.Run("different fingerprint or scope does not match", func(t *testing.T) {
		r, turn, sid, attrs := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "other")
		assert.False(t, r.JudgedMemory(sid, "user", "a"))
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, project, memory.ActionAdd, "b", "fp1")
		assert.False(t, r.JudgedMemory(sid, "project", "b"))
		for _, a := range attrs() {
			_, has := a["approved_by"]
			assert.False(t, has)
		}
	})
	t.Run("slot left by a failed write is cleared before the next judge", func(t *testing.T) {
		r, turn, sid, _ := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1") // write failed: no Record
		r.ClearJudgedPending(sid)                   // the next judge starts
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
		assert.False(t, r.JudgedMemory(sid, "user", "a"))
	})
	t.Run("replace after a match is not entered", func(t *testing.T) {
		r, turn, sid, attrs := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionReplace, "a", "fp1")
		assert.False(t, r.JudgedMemory(sid, "user", "a"))
		assert.NotContains(t, fmt.Sprint(attrs()[0]), "approved_by")
	})
	t.Run("later replace or remove, and a re-add, drop the entry", func(t *testing.T) {
		for _, action := range []memory.Action{memory.ActionReplace, memory.ActionRemove} {
			r, turn, sid, _ := newJudgedRunner(t)
			r.SetJudgedPending(sid, "user", "T", "fp1")
			judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
			assert.True(t, r.JudgedMemory(sid, "user", "a"))
			judgedWrite(turn, r, sid, user, action, "a", "fp2")
			assert.False(t, r.JudgedMemory(sid, "user", "a"), string(action))
		}
		// Removed, then the same slug added again by an ordinary (asked) write.
		r, turn, sid, _ := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionRemove, "a", "")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
		assert.False(t, r.JudgedMemory(sid, "user", "a"))
	})
	t.Run("user and project with the same id are independent", func(t *testing.T) {
		r, turn, sid, _ := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "same", "fp1")
		judgedWrite(turn, r, sid, project, memory.ActionAdd, "same", "fp9") // asked write in project
		assert.True(t, r.JudgedMemory(sid, "user", "same"))
		assert.False(t, r.JudgedMemory(sid, "project", "same"))
		judgedWrite(turn, r, sid, project, memory.ActionRemove, "same", "")
		assert.True(t, r.JudgedMemory(sid, "user", "same"))
	})
	t.Run("sessions are independent", func(t *testing.T) {
		r, turn, sid, _ := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
		assert.False(t, r.JudgedMemory("other", "user", "a"))
	})
	t.Run("denied events leave the table alone", func(t *testing.T) {
		r, turn, sid, _ := newJudgedRunner(t)
		r.SetJudgedPending(sid, "user", "T", "fp1")
		judgedWrite(turn, r, sid, user, memory.ActionAdd, "a", "fp1")
		r.RecordMemoryEvent(turn, memory.Event{Type: memory.EventDenied, Scope: user, Action: memory.ActionAdd, ID: "a"})
		assert.True(t, r.JudgedMemory(sid, "user", "a"))
	})
}

func TestJudgedMemoryCapAndTitle(t *testing.T) {
	t.Run("table drops the oldest over the cap", func(t *testing.T) {
		r, turn, sid, _ := newJudgedRunner(t)
		for i := 0; i < judgedTableCap+5; i++ {
			r.SetJudgedPending(sid, "user", "T", "fp")
			judgedWrite(turn, r, sid, memory.UserScope(), memory.ActionAdd, fmt.Sprintf("id%d", i), "fp")
		}
		assert.False(t, r.JudgedMemory(sid, "user", "id0"))
		assert.False(t, r.JudgedMemory(sid, "user", "id4"))
		assert.True(t, r.JudgedMemory(sid, "user", "id5"))
		assert.True(t, r.JudgedMemory(sid, "user", fmt.Sprintf("id%d", judgedTableCap+4)))
	})
	t.Run("event title is redacted and cut to 120 runes", func(t *testing.T) {
		r, turn, sid, attrs := newJudgedRunner(t)
		long := strings.Repeat("长", 200)
		r.SetJudgedPending(sid, "user", long, "fp")
		judgedWrite(turn, r, sid, memory.UserScope(), memory.ActionAdd, "a", "fp")
		assert.Eq(t, strings.Repeat("长", judgedTitleMax), attrs()[0]["title"])
		assert.Eq(t, "ok title", judgedEventTitle("  ok title "))
		secret := "api_key=sk-abcdefghijklmnopqrstuvwxyz0123456789"
		assert.NotContains(t, judgedEventTitle("t "+secret), "abcdefghijklmnopqrstuvwxyz0123456789")
	})
	t.Run("nil runner and empty session are no-ops", func(t *testing.T) {
		var r *Runner
		r.ClearJudgedPending("s")
		r.SetJudgedPending("s", "user", "t", "fp")
		r.MatchJudgedWrite("s", "user", "a", "fp")
		assert.False(t, r.JudgedMemory("s", "user", "a"))
		r2, _, _, _ := newJudgedRunner(t)
		r2.SetJudgedPending("", "user", "t", "fp")
		assert.False(t, r2.JudgedMemory("", "user", "a"))
	})
}

func TestJudgedMemoryConcurrent(t *testing.T) {
	r, turn, sid, _ := newJudgedRunner(t)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				id := fmt.Sprintf("g%d-%d", g, i)
				r.ClearJudgedPending(sid)
				r.SetJudgedPending(sid, "user", "T", "fp")
				r.MatchJudgedWrite(sid, "user", id, "fp")
				_ = r.JudgedMemory(sid, "user", id)
				r.RecordMemoryEvent(turn, memory.Event{Type: memory.EventWrite, Scope: memory.UserScope(), Action: memory.ActionRemove, ID: id})
			}
		}(g)
	}
	wg.Wait()
}

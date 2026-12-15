package web

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

func testQuestion(id string) tools.Question {
	return tools.Question{ID: id, CallID: "call-" + id, Kind: tools.QuestionToolApproval, Tool: "shell",
		Details: []string{"ls -l"}, Prompt: "Run it? [y/N]", Source: "worker: x",
		Options: []tools.Option{
			{Reply: "y", Label: "approval.allow_once", Category: tools.OptionAllowOnce},
			{Reply: "a", Label: "approval.allow_always", Category: tools.OptionAllowAlways},
			{Reply: "", Label: "approval.reject", Category: tools.OptionRejectOnce, Default: true},
		}}
}

type askResult struct {
	reply string
	err   error
}

// ask runs Ask in a goroutine and waits for its pending event.
func (e *frontEnv) ask(ctx context.Context, q tools.Question) <-chan askResult {
	ch := make(chan askResult, 1)
	go func() {
		r, err := e.fe.Ask(ctx, q)
		ch <- askResult{r, err}
	}()
	return ch
}

func waitResult(t *testing.T, ch <-chan askResult) askResult {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(hangLimit):
		t.Fatal("Ask did not return")
		return askResult{}
	}
}

func TestPendingAsk(t *testing.T) {
	t.Run("event carries the question with the page's field names", func(t *testing.T) {
		e := newFrontEnv(t)
		ch := e.ask(context.Background(), testQuestion("q-1"))
		got := e.nextNamed("pending")
		assert.Eq(t, map[string]any{
			"qid": "q-1", "state": "open", "call_id": "call-q-1", "kind": "tool_approval", "tool": "shell",
			"details": []any{"ls -l"}, "source": "worker: x", "prompt": "Run it? [y/N]",
			"options": []any{
				map[string]any{"reply": "y", "label": "approval.allow_once", "category": "allow_once"},
				map[string]any{"reply": "a", "label": "approval.allow_always", "category": "allow_always"},
				map[string]any{"reply": "", "label": "approval.reject", "category": "reject_once", "default": true},
			},
		}, got)
		assert.NoErr(t, e.fe.Answer("q-1", "y"))
		end := e.nextNamed("pending")
		assert.Eq(t, map[string]any{"qid": "q-1", "state": "answered", "answer": "y"}, end)
		r := waitResult(t, ch)
		assert.NoErr(t, r.err)
		assert.Eq(t, "y", r.reply)
	})
	t.Run("file call question has a unified diff", func(t *testing.T) {
		e := newFrontEnv(t)
		dir := t.TempDir()
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o600))
		q := testQuestion("q-1")
		q.Tool = "file_write"
		q.Workspace = dir
		q.Args = map[string]any{"path": filepath.Join(dir, "a.txt"), "content": "one\nTWO\n"}
		e.ask(context.Background(), q)
		got := e.nextNamed("pending")
		diff, _ := got["diff"].(string)
		assert.StrContains(t, diff, "-two")
		assert.StrContains(t, diff, "+TWO")
		assert.StrContains(t, diff, "@@")
	})
}

func TestPendingAnswer(t *testing.T) {
	t.Run("reply must be an option; empty reply is a valid option", func(t *testing.T) {
		e := newFrontEnv(t)
		ch := e.ask(context.Background(), testQuestion("q-1"))
		e.nextNamed("pending")
		assert.Eq(t, errInvalidReply, e.fe.Answer("q-1", "maybe"))
		assert.Eq(t, errInvalidReply, e.fe.Answer("q-1", "Y"))
		assert.Eq(t, 1, len(e.fe.Pending())) // a bad reply leaves it waiting
		assert.NoErr(t, e.fe.Answer("q-1", ""))
		r := waitResult(t, ch)
		assert.NoErr(t, r.err)
		assert.Eq(t, "", r.reply)
	})
	t.Run("first answer wins, the second is answered", func(t *testing.T) {
		e := newFrontEnv(t)
		ch := e.ask(context.Background(), testQuestion("q-1"))
		e.nextNamed("pending")
		assert.NoErr(t, e.fe.Answer("q-1", "a"))
		assert.Eq(t, errAnswered, e.fe.Answer("q-1", "y"))
		assert.Eq(t, "a", waitResult(t, ch).reply)
		assert.Eq(t, errNoPending, e.fe.Answer("q-9", "y"))
	})
	t.Run("concurrent answers: exactly one succeeds", func(t *testing.T) {
		e := newFrontEnv(t)
		ch := e.ask(context.Background(), testQuestion("q-1"))
		e.nextNamed("pending")
		res := make(chan error, 8)
		for i := 0; i < 8; i++ {
			go func() { res <- e.fe.Answer("q-1", "y") }()
		}
		ok := 0
		for i := 0; i < 8; i++ {
			if <-res == nil {
				ok++
			}
		}
		assert.Eq(t, 1, ok)
		assert.Eq(t, "y", waitResult(t, ch).reply)
	})
}

func TestPendingCancel(t *testing.T) {
	e := newFrontEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	ch := e.ask(ctx, testQuestion("q-1"))
	e.nextNamed("pending")
	cancel()
	r := waitResult(t, ch)
	assert.Eq(t, tools.ErrAskCancelled, r.err)
	assert.Eq(t, map[string]any{"qid": "q-1", "state": "cancelled"}, e.nextNamed("pending"))
	assert.False(t, e.fe.HasPending())
	assert.Eq(t, errAnswered, e.fe.Answer("q-1", "y"))
}

func TestPendingReplay(t *testing.T) {
	t.Run("two waiting questions are both replayed to a new stream", func(t *testing.T) {
		e := newFrontEnv(t)
		e.ask(context.Background(), testQuestion("q-1"))
		e.ask(context.Background(), testQuestion("q-2"))
		e.nextNamed("pending")
		e.nextNamed("pending")
		assert.True(t, e.fe.HasPending())
		// the page went away and came back: no subscriber in between
		got := e.fe.replay()
		assert.Eq(t, 2, len(got))
		ids := map[string]bool{}
		for _, ev := range got {
			assert.Eq(t, "pending", ev.Name)
			var m map[string]any
			assert.NoErr(t, json.Unmarshal(ev.Data, &m))
			assert.Eq(t, "open", m["state"])
			ids[m["qid"].(string)] = true
		}
		assert.Eq(t, map[string]bool{"q-1": true, "q-2": true}, ids)
		// answered ones are not replayed
		assert.NoErr(t, e.fe.Answer("q-1", "y"))
		assert.Eq(t, 1, len(e.fe.replay()))
	})
	t.Run("a connected stream gets them from the server hook", func(t *testing.T) {
		env := newStreamEnv(t, streamTiming{Fast: 20 * time.Millisecond, Slow: 20 * time.Millisecond, Ping: time.Hour})
		fe := newFrontend(nil, env.ts.bcast)
		fe.bind(streamSession)
		env.ts.frontOf = func(id string) *frontend {
			if id == streamSession {
				return fe
			}
			return nil
		}
		go func() { _, _ = fe.Ask(context.Background(), testQuestion("q-1")) }()
		waitFor(t, "question", fe.HasPending)
		fe.State(host.State{Phase: host.PhaseWaiting, Waiting: host.Waiting{ID: "q-1"}})
		fr := env.open("")
		var sawPending, sawState bool
		for i := 0; i < 20 && !(sawPending && sawState); i++ {
			f := fr.next(t)
			switch f.event {
			case "pending":
				sawPending = true
			case "session":
				var m map[string]any
				assert.NoErr(t, json.Unmarshal([]byte(f.data), &m))
				if st, ok := m["state"].(map[string]any); ok && st["phase"] == "waiting" {
					sawState = true
				}
			}
		}
		assert.True(t, sawPending, "pending replayed")
		assert.True(t, sawState, "session frame carries state")
	})
}

// TestPendingCanAskWithoutPage drives the question through the real host: with
// nobody connected it is still asked and waits for the answer (rule_persist
// second question included).
func TestPendingCanAskWithoutPage(t *testing.T) {
	r := newFrontRig(t, nil)
	r.cancelSub()
	assert.Eq(t, 0, r.bc.subscribers(r.sess.ID()))
	ch := make(chan askResult, 1)
	go func() {
		first, err := r.asker.Ask(context.Background(), tools.Question{Tool: "shell", Kind: tools.QuestionToolApproval,
			Options: []tools.Option{{Reply: "y"}, {Reply: "a"}}})
		if err != nil || first != "a" {
			ch <- askResult{first, err}
			return
		}
		second, err := r.asker.Ask(context.Background(), tools.Question{Tool: "shell", Kind: tools.QuestionRulePersist,
			Options: []tools.Option{{Reply: "p"}, {Reply: ""}}})
		ch <- askResult{second, err}
	}()
	r.eventually("first question", func() bool { return len(r.fe.Pending()) == 1 })
	q1 := r.fe.Pending()[0]
	assert.Eq(t, "q-1", q1.QID)
	assert.NoErr(t, r.fe.Answer(q1.QID, "a"))
	r.eventually("second question", func() bool { return len(r.fe.Pending()) == 1 && r.fe.Pending()[0].QID == "q-2" })
	assert.Eq(t, "rule_persist", r.fe.Pending()[0].Kind)
	assert.NoErr(t, r.fe.Answer("q-2", ""))
	res := waitResult(t, ch)
	assert.NoErr(t, res.err)
	assert.Eq(t, "", res.reply)
}

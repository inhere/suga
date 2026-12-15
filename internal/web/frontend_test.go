package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/testutil"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

const frontSession = "s-front-0001"

// frontEnv is a frontend over a broadcaster with one stream subscribed.
type frontEnv struct {
	t   *testing.T
	fe  *frontend
	bc  *broadcaster
	sub <-chan streamEvent
	log *syncBuf
}

func newFrontEnv(t *testing.T) *frontEnv {
	t.Helper()
	buf := &syncBuf{}
	bc := newBroadcaster()
	fe := newFrontend(slog.New(slog.NewTextHandler(buf, nil)), bc)
	fe.bind(frontSession)
	sub, cancel := bc.Subscribe(frontSession)
	t.Cleanup(cancel)
	return &frontEnv{t: t, fe: fe, bc: bc, sub: sub, log: buf}
}

// next waits for the next stream event.
func (e *frontEnv) next() streamEvent {
	e.t.Helper()
	select {
	case ev, ok := <-e.sub:
		assert.Require(e.t, assert.True(e.t, ok, "subscription closed"))
		return ev
	case <-time.After(hangLimit):
		e.t.Fatal("no stream event")
		return streamEvent{}
	}
}

// nextNamed skips events of other names.
func (e *frontEnv) nextNamed(name string) map[string]any {
	e.t.Helper()
	for {
		ev := e.next()
		if ev.Name != name {
			continue
		}
		var m map[string]any
		assert.Require(e.t, assert.NoErr(e.t, json.Unmarshal(ev.Data, &m)))
		return m
	}
}

// drain returns every event already queued.
func (e *frontEnv) drain() []streamEvent {
	var out []streamEvent
	for {
		select {
		case ev := <-e.sub:
			out = append(out, ev)
		default:
			return out
		}
	}
}

func runEv(kind, msg, text string) host.Event {
	return host.Event{Kind: host.EventRun, Run: personal.Event{Kind: kind, MessageID: msg, Text: text}}
}

func TestFrontendDelta(t *testing.T) {
	t.Run("merged per message and kind with the page's field names", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.Event(runEv("text_delta", "m1", "he"))
		e.fe.Event(runEv("text_delta", "m1", "llo"))
		got := e.nextNamed("delta")
		assert.Eq(t, map[string]any{"message_id": "m1", "kind": "text", "text": "hello"}, got)
		assert.Empty(t, e.drain())
	})
	t.Run("a new message or kind sends the earlier text first, in order", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.Event(runEv("reasoning_delta", "m1", "think"))
		e.fe.Event(runEv("text_delta", "m1", "ans"))
		e.fe.Event(runEv("text_delta", "m2", "next"))
		a := e.nextNamed("delta")
		b := e.nextNamed("delta")
		c := e.nextNamed("delta")
		assert.Eq(t, "reasoning", a["kind"])
		assert.Eq(t, "think", a["text"])
		assert.Eq(t, "ans", b["text"])
		assert.Eq(t, "m2", c["message_id"])
	})
	t.Run("a tool event flushes the gathered text before it", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.every = time.Hour // only the following event can flush
		e.fe.Event(runEv("text_delta", "m1", "x"))
		e.fe.Event(host.Event{Kind: host.EventRun, Run: personal.Event{Kind: "tool_call", CallID: "c1", ToolName: "shell", Text: `{"cmd":"ls"}`}})
		assert.Eq(t, "delta", e.next().Name)
		assert.Eq(t, "tool", e.next().Name)
	})
}

func TestFrontendTool(t *testing.T) {
	e := newFrontEnv(t)
	e.fe.Event(host.Event{Kind: host.EventRun, Run: personal.Event{Kind: "tool_call", CallID: "c1", ToolName: "shell", Text: `{"cmd":"ls"}`}})
	start := e.nextNamed("tool")
	assert.Eq(t, map[string]any{"call_id": "c1", "name": "shell", "args_summary": `{"cmd":"ls"}`, "status": "running"}, start)
	time.Sleep(5 * time.Millisecond)
	e.fe.Event(host.Event{Kind: host.EventRun, Run: personal.Event{Kind: "tool_result", CallID: "c1", ToolName: "shell", IsError: true}})
	end := e.nextNamed("tool")
	assert.Eq(t, "error", end["status"])
	assert.True(t, end["duration_ms"].(float64) >= 1)
}

func TestFrontendTurnEvents(t *testing.T) {
	e := newFrontEnv(t)
	e.fe.Event(host.Event{Kind: host.EventTurnInput, TurnInput: &host.TurnInput{Text: "hi", Source: host.SourceKeyboard, Merged: 2}})
	in := e.nextNamed("turn")
	assert.Eq(t, map[string]any{"kind": "turn_input", "text": "hi", "source": "keyboard", "merged": float64(2)}, in)
	e.fe.Event(host.Event{Kind: host.EventTurnEnd, TurnEnd: &host.TurnEnd{Status: "failed", ErrKind: "model", Summary: "boom"}})
	end := e.nextNamed("turn")
	assert.Eq(t, map[string]any{"kind": "turn_end", "status": "failed", "error_kind": "model", "summary": "boom"}, end)
}

// TestFrontendTurnEndOnce runs a real host session: the stream gets exactly one
// turn_end per turn, from Event(EventTurnEnd) (TurnEnded only logs).
func TestFrontendTurnEndOnce(t *testing.T) {
	r := newFrontRig(t, []modelStep{say("one"), say("two")})
	r.run()
	r.send("a", host.ModeFollowUp)
	r.waitTurnEnds(1)
	r.send("b", host.ModeFollowUp)
	r.waitTurnEnds(2)
	time.Sleep(50 * time.Millisecond)
	ends := 0
	for _, ev := range r.drainAll(r.sub) {
		if ev.Name != "turn" {
			continue
		}
		var m map[string]any
		assert.NoErr(t, json.Unmarshal(ev.Data, &m))
		if m["kind"] == "turn_end" {
			ends++
			assert.Eq(t, "completed", m["status"])
		}
	}
	assert.Eq(t, 2, ends)
}

func TestFrontendNotice(t *testing.T) {
	t.Run("write failure is logged at warn and pushed", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.Notice(host.Notice{Kind: host.NoticeRegisterFailed, Args: map[string]any{"error": "disk full"}})
		got := e.nextNamed("notice")
		assert.Eq(t, "register_failed", got["kind"])
		assert.Eq(t, true, got["failure"])
		assert.Eq(t, map[string]any{"error": "disk full"}, got["params"])
		assert.StrContains(t, e.log.String(), "level=WARN")
		assert.StrContains(t, e.log.String(), "register_failed")
	})
	t.Run("status notices and unknown kinds are pushed, not logged", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.Notice(host.Notice{Kind: host.NoticeTaskFinished, Args: map[string]any{"n": 1}})
		e.fe.Notice(host.Notice{Kind: "from_the_future"})
		assert.Eq(t, "task_finished", e.nextNamed("notice")["kind"])
		got := e.nextNamed("notice")
		assert.Eq(t, "from_the_future", got["kind"])
		assert.Nil(t, got["failure"])
		assert.NotContains(t, e.log.String(), "WARN")
	})
	t.Run("title updates the header as a session event", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.Notice(host.Notice{Kind: host.NoticeTitle, Args: map[string]any{"title": "Hello"}})
		got := e.nextNamed("session")
		assert.Eq(t, "Hello", got["state"].(map[string]any)["title"])
		snap, _ := e.fe.StateSnapshot()
		assert.Eq(t, "Hello", snap.Title)
		assert.Empty(t, e.drain())
	})
	t.Run("an error argument is encoded as its text", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.Notice(host.Notice{Kind: host.NoticeNameSaveFailed, Args: map[string]any{"err": errors.New("boom")}})
		got := e.nextNamed("notice")
		assert.Eq(t, "boom", got["params"].(map[string]any)["err"])
	})
}

func TestFrontendState(t *testing.T) {
	e := newFrontEnv(t)
	e.fe.State(host.State{Phase: host.PhaseWaiting, Waiting: host.Waiting{ID: "q-1", CallID: "c1"},
		Queue: host.Queue{Steer: 1, FollowUp: 2, Held: 3}, Tasks: host.Tasks{Running: 4},
		Session: host.SessionInfo{ID: frontSession, Title: "T", Model: "m", Mode: "ask", Cwd: "/w"}})
	got := e.nextNamed("session")
	assert.Eq(t, map[string]any{
		"session_id": frontSession, "phase": "waiting",
		"waiting": map[string]any{"qid": "q-1", "call_id": "c1"},
		"queue":   map[string]any{"steer": float64(1), "follow_up": float64(2), "deliveries": float64(0), "held": float64(3)},
		"tasks":   map[string]any{"running": float64(4)},
		"title":   "T", "model": "m", "mode": "ask", "cwd": "/w",
	}, got["state"])

	t.Run("never waits for the input lock", func(t *testing.T) {
		// The host calls State from Session.Submit, which holds inMu.
		e.fe.inMu.Lock()
		defer e.fe.inMu.Unlock()
		done := make(chan struct{})
		go func() {
			e.fe.State(host.State{Phase: host.PhaseIdle})
			e.fe.Event(host.Event{Kind: host.EventTurnEnd, TurnEnd: &host.TurnEnd{Status: "completed"}})
			e.fe.Notice(host.Notice{Kind: host.NoticeIdleStatus})
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(hangLimit):
			t.Fatal("frontend callbacks blocked on the input lock")
		}
	})
}

func TestFrontendSlowSubscriber(t *testing.T) {
	e := newFrontEnv(t)
	// Nobody reads e.sub: the queue fills and the subscriber is dropped.
	done := make(chan struct{})
	go func() {
		for i := 0; i < subQueueSize*3; i++ {
			e.fe.Event(host.Event{Kind: host.EventTurnInput, TurnInput: &host.TurnInput{Text: "x"}})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(hangLimit):
		t.Fatal("Event blocked on a slow subscriber")
	}
	assert.Eq(t, 0, e.bc.subscribers(frontSession))
}

func TestFrontendReturnedText(t *testing.T) {
	t.Run("kept without a page and replayed once", func(t *testing.T) {
		bc := newBroadcaster()
		fe := newFrontend(nil, bc)
		fe.bind(frontSession)
		fe.returnSteers([]string{"first"})
		fe.returnSteers([]string{"second", "third"})
		got := fe.replay()
		assert.Eq(t, 1, len(got))
		var m map[string]any
		assert.NoErr(t, json.Unmarshal(got[0].Data, &m))
		assert.Eq(t, "steer_returned", m["kind"])
		assert.Eq(t, []any{"second", "third"}, m["params"].(map[string]any)["texts"])
		assert.Empty(t, fe.replay())
	})
	t.Run("pushed live when a page is connected, not kept", func(t *testing.T) {
		e := newFrontEnv(t)
		e.fe.returnSteers([]string{"back"})
		assert.Eq(t, "steer_returned", e.nextNamed("notice")["kind"])
		assert.Empty(t, e.fe.replay())
	})
	t.Run("a new send drops it", func(t *testing.T) {
		bc := newBroadcaster()
		fe := newFrontend(nil, bc)
		fe.bind(frontSession)
		fe.returnSteers([]string{"old"})
		_, err := fe.Submit("go", host.ModeFollowUp)
		assert.NoErr(t, err)
		assert.Empty(t, fe.replay())
	})
	t.Run("through a real cancelled turn", func(t *testing.T) {
		r := newFrontRig(t, []modelStep{untilCancelled})
		r.cancelSub() // no page connected
		r.run()
		r.send("work", host.ModeFollowUp)
		r.eventually("turn running", func() bool {
			out, err := r.fe.Submit("extra", host.ModeSteer)
			return err == nil && out.Disposition == host.DispositionSteered
		})
		assert.True(t, r.fe.Stop())
		r.eventually("returned text kept", func() bool {
			r.fe.retMu.Lock()
			defer r.fe.retMu.Unlock()
			return r.fe.returned != nil
		})
		got := r.fe.replay()
		assert.Eq(t, 1, len(got))
		assert.StrContains(t, string(got[0].Data), `"extra"`)
	})
}

// frontRig is a real host.Session around a frontend (the web session table's
// shape), with a subscribed stream.
type frontRig struct {
	t     *testing.T
	sess  *host.Session
	fe    *frontend
	bc    *broadcaster
	sub   <-chan streamEvent
	asker *tools.BindableAsker
	// cancelSub drops the rig's own subscription (no page connected).
	cancelSub func()
	// all collects the subscription so turn_end counting can look back.
	mu  sync.Mutex
	got []streamEvent
}

func newFrontRig(t *testing.T, steps []modelStep) *frontRig {
	t.Helper()
	root := filepath.Join(testutil.Dir(t), "run")
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	runner, err := personal.New(personal.Config{Repository: repo, Provider: &scriptModel{steps: steps}, ProcessRoot: root, LockRoot: root})
	assert.Require(t, assert.NoErr(t, err))

	bc := newBroadcaster()
	fe := newFrontend(nil, bc)
	asker := tools.NewBindableAsker()
	opts := host.OpenOptions{Runner: runner, Origin: personal.OriginWeb, NewTitle: "New chat",
		Kind: personalprocess.KindWeb, Register: true, HoldLock: true, Claim: true,
		Frontend: fe, Dir: t.TempDir(), Asker: asker, CanAsk: fe.CanAsk}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	sess, err := host.Open(ctx, opts)
	assert.Require(t, assert.NoErr(t, err))
	fe.bind(sess.ID())
	sess.SetInput(fe.source())
	fe.attach(sess)
	sub, cancelSub := bc.Subscribe(sess.ID())
	t.Cleanup(cancelSub)
	t.Cleanup(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			fe.markClosing()
			sess.Close(host.CloseExit)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})
	return &frontRig{t: t, sess: sess, fe: fe, bc: bc, sub: sub, asker: asker, cancelSub: cancelSub}
}

func (r *frontRig) run() {
	go func() {
		_ = r.sess.Run(r.fe.loopFront)
		r.fe.runReturned()
		r.sess.Close(host.CloseExit)
		<-r.sess.Done()
	}()
}

func (r *frontRig) send(text string, mode host.InputMode) {
	r.t.Helper()
	deadline := time.Now().Add(hangLimit)
	for time.Now().Before(deadline) {
		if _, err := r.fe.Submit(text, mode); err == nil {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	r.t.Fatalf("send %q refused for %v", text, hangLimit)
}

func (r *frontRig) eventually(what string, cond func() bool) {
	r.t.Helper()
	deadline := time.Now().Add(hangLimit)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.t.Fatalf("timed out waiting for %s", what)
}

// drainAll moves everything queued on sub into the rig and returns it all.
func (r *frontRig) drainAll(sub <-chan streamEvent) []streamEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		select {
		case ev := <-sub:
			r.got = append(r.got, ev)
		default:
			return r.got
		}
	}
}

// waitTurnEnds waits until n turn_end events came through the stream.
func (r *frontRig) waitTurnEnds(n int) {
	r.t.Helper()
	r.eventually("turn_end events", func() bool {
		count := 0
		for _, ev := range r.drainAll(r.sub) {
			if ev.Name == "turn" && bytes.Contains(ev.Data, []byte(`"turn_end"`)) {
				count++
			}
		}
		return count >= n
	})
}

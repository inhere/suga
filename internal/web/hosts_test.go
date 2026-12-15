package web

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/testutil"
)

// hostsRig is a Server whose OpenSession factory is a stand-in: every call builds
// a Runner over one shared store and registry, a fake hook client and a
// shared scripted model. The server is not served; the tests drive the session
// table through its methods and the server hooks.
type hostsRig struct {
	t     *testing.T
	s     *Server
	repo  *store.Store
	root  string
	model *scriptModel

	mu       sync.Mutex
	reqs     []OpenRequest
	hooks    []*fakeHooks
	hookInit func(*fakeHooks) // runs on each new hook client
	releases []func()
	// expect is the number of turns sent so far (one model call each).
	expect   atomic.Int32
	tasks    *tasks.Manager
	calls    atomic.Int32
	closes   atomic.Int32
	gate     chan struct{} // when set, the factory waits on it
	failWith error
	now      atomic.Int64 // fake clock, unix nanos
}

func newHostsRig(t *testing.T) *hostsRig {
	t.Helper()
	r := &hostsRig{t: t, root: filepath.Join(testutil.Dir(t), "run")}
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	r.repo = repo
	r.model = &scriptModel{}
	r.addAnswers(60)
	r.now.Store(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano())
	deps := Deps{OpenSession: r.factory, ProcessRoot: r.root, Now: func() time.Time { return time.Unix(0, r.now.Load()) }}
	s, err := NewServer(context.Background(), deps, "127.0.0.1:0")
	assert.Require(t, assert.NoErr(t, err))
	r.s = s
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r.releaseHooks()
		s.hosts.closeAll(ctx)
		_ = s.ln.Close()
		s.baseCancel()
	})
	return r
}

func (r *hostsRig) addAnswers(n int) {
	r.model.mu.Lock()
	defer r.model.mu.Unlock()
	for i := 0; i < n; i++ {
		r.model.steps = append(r.model.steps, say("ok"))
	}
}

// prepend puts steps in front of the script.
func (r *hostsRig) prepend(steps ...modelStep) {
	r.model.mu.Lock()
	defer r.model.mu.Unlock()
	r.model.steps = append(steps, r.model.steps...)
}

func (r *hostsRig) factory(_ context.Context, req OpenRequest) (*Runtime, error) {
	r.calls.Add(1)
	if r.gate != nil {
		<-r.gate
	}
	if r.failWith != nil {
		return nil, r.failWith
	}
	runner, err := personal.New(personal.Config{Repository: r.repo, Provider: r.model, ProcessRoot: r.root, LockRoot: r.root})
	if err != nil {
		return nil, err
	}
	hooks := newFakeHooks()
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.hooks = append(r.hooks, hooks)
	init := r.hookInit
	r.mu.Unlock()
	if init != nil {
		init(hooks)
	}
	o := host.OpenOptions{Runner: runner, Dir: req.Cwd, Hooks: hooks, Tasks: r.tasks}
	return &Runtime{Options: o, Close: func() error { r.closes.Add(1); return nil }}, nil
}

// blockSessionEnd makes every session's SessionEnd hook wait until releaseHooks.
func (r *hostsRig) blockSessionEnd() {
	r.hookInit = func(h *fakeHooks) {
		r.mu.Lock()
		r.releases = append(r.releases, h.blockNext("SessionEnd"))
		r.mu.Unlock()
	}
}

func (r *hostsRig) releaseHooks() {
	r.mu.Lock()
	rel := append([]func(){}, r.releases...)
	r.mu.Unlock()
	for _, f := range rel {
		f()
	}
}

func (r *hostsRig) lastHooks() *fakeHooks {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.hooks[len(r.hooks)-1]
}

// send opens (new when id is "") and sends text as a follow-up.
func (r *hostsRig) send(id, text string) (string, SubmitOutcome, error) {
	ctx, cancel := context.WithTimeout(context.Background(), hangLimit)
	defer cancel()
	return r.s.hosts.Send(ctx, OpenRequest{Cwd: r.t.TempDir(), ResumeID: id}, text, host.ModeFollowUp)
}

func (r *hostsRig) mustSend(id, text string) string {
	r.t.Helper()
	got, out, err := r.send(id, text)
	assert.Require(r.t, assert.NoErr(r.t, err))
	assert.Eq(r.t, host.DispositionStarted, out.Disposition)
	r.expect.Add(1)
	return got
}

func (r *hostsRig) waitFor(what string, cond func() bool) {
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

// idleSession waits until the session finished its turn and is idle.
func (r *hostsRig) idleSession(id string) *webHost {
	r.t.Helper()
	var h *webHost
	r.waitFor("session idle", func() bool {
		h = r.s.hosts.lookup(id)
		if h == nil {
			return false
		}
		st, ok := h.fe.StateSnapshot()
		return ok && st.Phase == string(host.PhaseIdle) && !r.s.hosts.hostBusy(h) && h.fe.q.count() == 0 && int32(r.modelCalls()) >= r.expect.Load()
	})
	return h
}

func (r *hostsRig) waitFinished(h *webHost) {
	r.t.Helper()
	select {
	case <-h.finished:
	case <-time.After(hangLimit):
		r.t.Fatal("session did not finish")
	}
}

func (r *hostsRig) slots() int {
	recs, err := personalprocess.List(r.root)
	assert.NoErr(r.t, err)
	return len(recs)
}

// modelCalls is how many times the model was asked.
func (r *hostsRig) modelCalls() int {
	r.model.mu.Lock()
	defer r.model.mu.Unlock()
	return r.model.calls
}

// releaseNow closes a hosted session the way the idle release does.
func (r *hostsRig) releaseNow(h *webHost) {
	r.t.Helper()
	r.s.hosts.hMu.Lock()
	h.releasing = true
	r.s.hosts.hMu.Unlock()
	go r.s.hosts.release(h)
}

// hostBusy: a turn is current or a wrap-up window is open (the input lock view).
func (t *hostTable) hostBusy(h *webHost) bool {
	h.fe.inMu.Lock()
	defer h.fe.inMu.Unlock()
	return h.fe.turn != nil || h.fe.wrapping
}

func TestHostsOpen(t *testing.T) {
	t.Run("two sessions each own slot and cwd", func(t *testing.T) {
		r := newHostsRig(t)
		a := r.mustSend("", "one")
		b := r.mustSend("", "two")
		assert.NotEq(t, a, b)
		r.waitFor("two slots", func() bool { return r.slots() == 2 })
		r.mu.Lock()
		assert.Eq(t, 2, len(r.reqs))
		assert.NotEq(t, r.reqs[0].Cwd, r.reqs[1].Cwd)
		r.mu.Unlock()
		for _, id := range []string{a, b} {
			hd, ok := r.s.hosts.hostView(id)
			assert.True(t, ok)
			assert.Eq(t, HostWebSelf, hd.Kind)
		}
		ha := r.idleSession(a)
		stored, err := r.repo.GetSession(context.Background(), a)
		assert.NoErr(t, err)
		assert.Eq(t, personal.OriginWeb, stored.Meta[store.MetaOrigin])
		_ = ha
	})

	t.Run("single flight", func(t *testing.T) {
		r := newHostsRig(t)
		id := r.mustSend("", "first")
		h := r.idleSession(id)
		r.releaseNow(h)
		r.waitFinished(h)
		r.calls.Store(0)
		r.gate = make(chan struct{})
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, out, err := r.send(id, "again")
				if err == nil {
					assert.Eq(t, host.DispositionStarted, out.Disposition)
				}
				results <- err
			}()
		}
		r.waitFor("factory entered", func() bool { return r.calls.Load() >= 1 })
		time.Sleep(50 * time.Millisecond) // let the second send reach the table
		close(r.gate)
		wg.Wait()
		close(results)
		for err := range results {
			assert.NoErr(t, err)
		}
		assert.Eq(t, int32(1), r.calls.Load())
	})

	t.Run("resume keeps origin", func(t *testing.T) {
		r := newHostsRig(t)
		id := r.mustSend("", "x")
		h := r.idleSession(id)
		r.releaseNow(h)
		r.waitFinished(h)
		// The session was created with origin web; resuming must not rewrite it.
		r.mustSend(id, "y")
		stored, err := r.repo.GetSession(context.Background(), id)
		assert.NoErr(t, err)
		assert.Eq(t, personal.OriginWeb, stored.Meta[store.MetaOrigin])
	})
}

func TestHostsOpenErrors(t *testing.T) {
	failures := func(err error) *openFailure {
		var f *openFailure
		assert.True(t, errors.As(err, &f))
		return f
	}
	t.Run("cwd missing", func(t *testing.T) {
		r := newHostsRig(t)
		r.failWith = ErrCwdMissing
		_, _, err := r.send("", "x")
		f := failures(err)
		assert.Eq(t, 409, f.Status)
		assert.Eq(t, "cwd_missing", f.Code)
	})
	t.Run("takeover busy", func(t *testing.T) {
		r := newHostsRig(t)
		r.failWith = &host.ClaimError{Reason: host.ClaimBusy}
		_, _, err := r.send("", "x")
		assert.Eq(t, "takeover_busy", failures(err).Code)
	})
	t.Run("live elsewhere is host_changed", func(t *testing.T) {
		r := newHostsRig(t)
		// A terminal chat in the same registry hosts the session.
		runner, err := personal.New(personal.Config{Repository: r.repo, Provider: r.model, ProcessRoot: r.root, LockRoot: r.root})
		assert.Require(t, assert.NoErr(t, err))
		chat, err := host.Open(context.Background(), host.OpenOptions{Runner: runner, Origin: personal.OriginChat, NewTitle: "x",
			Kind: personalprocess.KindChat, Register: true, HoldLock: true, Claim: true, Frontend: &testFE{loopFront: newLoopFront(nil)}})
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { chat.Close(host.CloseExit) })
		_, _, err = r.send(chat.ID(), "x")
		f := failures(err)
		assert.Eq(t, "host_changed", f.Code)
	})
	t.Run("held in this process is not session_busy", func(t *testing.T) {
		r := newHostsRig(t)
		runner, err := personal.New(personal.Config{Repository: r.repo, Provider: r.model, ProcessRoot: r.root, LockRoot: r.root})
		assert.Require(t, assert.NoErr(t, err))
		// Hold the lock without registering: the continue check cannot see it.
		held, err := host.Open(context.Background(), host.OpenOptions{Runner: runner, Origin: personal.OriginChat, NewTitle: "x",
			Kind: personalprocess.KindChat, HoldLock: true, Frontend: &testFE{loopFront: newLoopFront(nil)}})
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { held.Close(host.CloseExit) })
		_, _, err = r.send(held.ID(), "x")
		assert.True(t, errors.Is(err, personal.ErrSessionHeldInProcess))
		assert.True(t, errors.Is(err, personalprocess.ErrSessionLocked))
		f := failures(err)
		assert.Eq(t, "host_changed", f.Code)
		assert.NotEq(t, 500, f.Status)
	})
	t.Run("lock held by another process is session_busy", func(t *testing.T) {
		r := newHostsRig(t)
		r.failWith = personalprocess.ErrSessionLocked
		_, _, err := r.send("", "x")
		assert.Eq(t, "session_busy", failures(err).Code)
	})
	t.Run("other errors are 500", func(t *testing.T) {
		r := newHostsRig(t)
		r.failWith = errors.New("boom")
		_, _, err := r.send("", "x")
		f := failures(err)
		assert.Eq(t, 500, f.Status)
		assert.Eq(t, "internal", f.Code)
		assert.Eq(t, 0, r.slots())
	})
}

// subscribe collects the stream events of a session.
func collectEvents(r *hostsRig, id string) (get func() []streamEvent) {
	ch, cancel := r.s.bcast.Subscribe(id)
	var mu sync.Mutex
	var got []streamEvent
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range ch {
			mu.Lock()
			got = append(got, ev)
			mu.Unlock()
		}
	}()
	r.t.Cleanup(func() { cancel(); <-done })
	return func() []streamEvent {
		mu.Lock()
		defer mu.Unlock()
		return append([]streamEvent(nil), got...)
	}
}

func hasEvent(evs []streamEvent, name, contains string) bool {
	for _, ev := range evs {
		if ev.Name == name && (contains == "" || stringsContain(string(ev.Data), contains)) {
			return true
		}
	}
	return false
}

func stringsContain(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestHostsRunReturn(t *testing.T) {
	t.Run("taken over: sends during SessionEnd get host_changed", func(t *testing.T) {
		r := newHostsRig(t)
		r.blockSessionEnd()
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		events := collectEvents(r, id)
		hooks := r.lastHooks()
		recs, err := personalprocess.List(r.root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Eq(t, 1, len(recs)))
		assert.NoErr(t, personalprocess.RequestTakeover(recs[0], "4242"))
		hooks.waitEntered(t, "SessionEnd")
		// Run returned with a TakenOverError and the hook still runs: no send is taken.
		_, err = h.fe.Submit("late", host.ModeFollowUp)
		assert.Eq(t, errHostChanged, err)
		_, err = r.s.hosts.SendHosted(id, "late", host.ModeFollowUp)
		assert.Eq(t, errHostChanged, err)
		r.releaseHooks()
		r.waitFinished(h)
		r.waitFor("event "+"notice", func() bool { return hasEvent(events(), "notice", "taken_over") })
		assert.Eq(t, 0, r.slots())
		_, ok := r.s.hosts.hostView(id)
		assert.False(t, ok)
		assert.Eq(t, int32(1), r.closes.Load())
	})

	t.Run("server exit: sends during Close get host_changed", func(t *testing.T) {
		r := newHostsRig(t)
		r.blockSessionEnd()
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		hooks := r.lastHooks()
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			ctx, cancel := context.WithTimeout(context.Background(), hangLimit)
			defer cancel()
			r.s.hosts.closeAll(ctx)
		}()
		hooks.waitEntered(t, "SessionEnd")
		_, err := h.fe.Submit("late", host.ModeFollowUp)
		assert.Eq(t, errHostChanged, err)
		r.releaseHooks()
		select {
		case <-closed:
		case <-time.After(hangLimit):
			t.Fatal("closeAll did not return")
		}
		r.waitFinished(h)
		_, _, err = r.send("", "after exit")
		assert.Eq(t, codeHostChanged, failuresCode(err))
	})

	t.Run("error return frees lock and slot and a send reopens", func(t *testing.T) {
		r := newHostsRig(t)
		var explode atomic.Bool
		r.s.hosts.run = func(sess *host.Session, f host.LoopFront) error {
			err := sess.Run(f)
			if explode.Load() {
				return errors.New("loop exploded")
			}
			return err
		}
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		events := collectEvents(r, id)
		explode.Store(true)
		r.releaseNow(h) // Run returns an error although the close was ours
		r.waitFinished(h)
		r.waitFor("event "+"notice", func() bool { return hasEvent(events(), "notice", "session_error") })
		assert.Eq(t, 0, r.slots())
		_, ok := r.s.hosts.hostView(id)
		assert.False(t, ok)
		explode.Store(false)
		// The lock is free: the send opens the session again.
		r.mustSend(id, "again")
		assert.NotNil(t, r.s.hosts.lookup(id))
	})

	t.Run("own close is normal", func(t *testing.T) {
		r := newHostsRig(t)
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		events := collectEvents(r, id)
		r.releaseNow(h)
		r.waitFinished(h)
		assert.False(t, hasEvent(events(), "notice", "session_error"))
		assert.Eq(t, int32(1), r.closes.Load())
	})
}

func failuresCode(err error) string {
	var f *openFailure
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

// release give-up: a send that arrives after the idle decision stops the release.
func TestHostsReleaseGivesUp(t *testing.T) {
	r := newHostsRig(t)
	id := r.mustSend("", "hello")
	h := r.idleSession(id)
	gate := make(chan struct{})
	r.prepend(func(ctx context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
		<-gate
		return &api.GenerateResult{Content: "done", FinishReason: api.FinishFinal}, nil
	})
	// The release decision is made (marked releasing); then a send gets in first.
	r.s.hosts.hMu.Lock()
	h.releasing = true
	r.s.hosts.hMu.Unlock()
	out, err := h.fe.Submit("late", host.ModeFollowUp)
	assert.NoErr(t, err)
	assert.Eq(t, host.DispositionStarted, out.Disposition)
	// The turn begins (the model is held at the gate): the release now finds it busy.
	r.waitFor("turn started", func() bool { return r.s.hosts.hostBusy(h) })
	r.s.hosts.release(h)
	// The release was given up: the session is alive, the mark is gone and the turn runs.
	select {
	case <-h.finished:
		t.Fatal("session was released although a send arrived")
	default:
	}
	r.s.hosts.hMu.Lock()
	assert.False(t, h.releasing)
	r.s.hosts.hMu.Unlock()
	close(gate)
	r.idleSession(id)
	assert.Eq(t, int32(0), r.closes.Load())
	// And a second send is still taken.
	_, err = h.fe.Submit("more", host.ModeFollowUp)
	assert.NoErr(t, err)
}

func TestHostsIdleRelease(t *testing.T) {
	advance := func(r *hostsRig, d time.Duration) { r.now.Add(int64(d)) }
	t.Run("released after the idle time and reopened by a send", func(t *testing.T) {
		r := newHostsRig(t)
		r.s.hosts.idleAfter = time.Minute
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		r.s.hosts.checkIdle()
		advance(r, 30*time.Second)
		r.s.hosts.checkIdle()
		assert.NotNil(t, r.s.hosts.lookup(id))
		advance(r, 40*time.Second)
		r.s.hosts.checkIdle()
		r.waitFinished(h)
		assert.Eq(t, 0, r.slots())
		_, ok := r.s.hosts.hostView(id)
		assert.False(t, ok)
		before := r.modelCalls()
		r.mustSend(id, "back")
		r.waitFor("second turn", func() bool { return r.modelCalls() > before })
		assert.NotNil(t, r.s.hosts.lookup(id))
	})

	t.Run("a send during the release waits and runs once", func(t *testing.T) {
		r := newHostsRig(t)
		r.blockSessionEnd()
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		hooks := r.lastHooks()
		r.releaseNow(h)
		hooks.waitEntered(t, "SessionEnd")
		before := r.modelCalls()
		done := make(chan error, 1)
		go func() {
			_, out, err := r.send(id, "during")
			if err == nil && out.Disposition != host.DispositionStarted {
				err = errors.New("not started")
			}
			done <- err
		}()
		select {
		case err := <-done:
			t.Fatalf("send returned before the release finished: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
		r.releaseHooks()
		select {
		case err := <-done:
			assert.NoErr(t, err)
		case <-time.After(hangLimit):
			t.Fatal("send did not finish")
		}
		r.waitFor("one new turn", func() bool { return r.modelCalls() == before+1 })
		time.Sleep(100 * time.Millisecond)
		assert.Eq(t, before+1, r.modelCalls())
	})

	t.Run("not released while a task runs", func(t *testing.T) {
		r := newHostsRig(t)
		dir := t.TempDir()
		r.tasks = tasks.NewManager(tasks.Config{Output: func(sid, id string) (string, string, error) {
			return filepath.Join(dir, id+".txt"), "out:" + sid + ":" + id, nil
		}})
		t.Cleanup(r.tasks.Close)
		r.s.hosts.idleAfter = time.Minute
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		stop := make(chan struct{})
		_, err := r.tasks.Start(api.WithSessionID(context.Background(), id), tasks.Spec{Kind: "shell", Summary: "job",
			Run: func(ctx context.Context, _ io.Writer, _ tasks.Reporter) (int, error) {
				select {
				case <-stop:
				case <-ctx.Done():
				}
				return 0, nil
			}})
		assert.Require(t, assert.NoErr(t, err))
		r.s.hosts.checkIdle()
		advance(r, 2*time.Minute)
		r.s.hosts.checkIdle()
		r.s.hosts.checkIdle()
		select {
		case <-h.finished:
			t.Fatal("released with a running task")
		case <-time.After(150 * time.Millisecond):
		}
		close(stop)
		r.waitFor("task ended", func() bool { return len(r.tasks.Running(id)) == 0 })
		r.s.hosts.checkIdle() // restarts the idle clock
		advance(r, 2*time.Minute)
		r.s.hosts.checkIdle()
		r.waitFinished(h)
	})

	t.Run("not released while a stream watches", func(t *testing.T) {
		r := newHostsRig(t)
		r.s.hosts.idleAfter = time.Minute
		id := r.mustSend("", "hello")
		h := r.idleSession(id)
		_, cancel := r.s.bcast.Subscribe(id)
		defer cancel()
		r.s.hosts.checkIdle()
		advance(r, 2*time.Minute)
		r.s.hosts.checkIdle()
		select {
		case <-h.finished:
			t.Fatal("released with a stream open")
		case <-time.After(150 * time.Millisecond):
		}
	})
}

func TestHostsExit(t *testing.T) {
	t.Run("a running turn ends cancelled through Close", func(t *testing.T) {
		r := newHostsRig(t)
		r.prepend(untilCancelled)
		id := r.mustSend("", "long one")
		h := r.s.hosts.lookup(id)
		assert.Require(t, assert.NotNil(t, h))
		events := collectEvents(r, id)
		r.waitFor("turn running", func() bool { return r.s.RunningTurns() == 1 })
		ctx, cancel := context.WithTimeout(context.Background(), hangLimit)
		defer cancel()
		r.s.hosts.closeAll(ctx)
		r.waitFinished(h)
		r.waitFor("event "+"turn", func() bool { return hasEvent(events(), "turn", `"status":"cancelled"`) })
		assert.Eq(t, 0, r.s.RunningTurns())
		assert.Eq(t, 0, r.slots())
	})

	t.Run("idle sessions close concurrently", func(t *testing.T) {
		r := newHostsRig(t)
		r.hookInit = func(h *fakeHooks) {
			h.onCall = func(name string) {
				if name == "SessionEnd" {
					time.Sleep(400 * time.Millisecond)
				}
			}
		}
		var hs []*webHost
		for i := 0; i < 5; i++ {
			id := r.mustSend("", "hi")
			hs = append(hs, r.idleSession(id))
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		r.s.hosts.closeAll(ctx)
		for _, h := range hs {
			r.waitFinished(h)
		}
		// Serial closes would take 5 * 400ms.
		assert.True(t, time.Since(start) < 1500*time.Millisecond)
		assert.Eq(t, int32(5), r.closes.Load())
	})
}

func TestHostsReleaseDoesNotBlockTheTable(t *testing.T) {
	r := newHostsRig(t)
	r.blockSessionEnd()
	a := r.mustSend("", "a")
	b := r.mustSend("", "b")
	ha := r.idleSession(a)
	r.idleSession(b)
	hooksA := r.hooks[0]
	r.releaseNow(ha)
	hooksA.waitEntered(t, "SessionEnd")
	// A's Close is stuck in its hook: the table lock must be free and B reachable.
	assert.True(t, r.s.hosts.hMu.TryLock())
	r.s.hosts.hMu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, _, err := r.send(b, "still there")
		done <- err
	}()
	select {
	case err := <-done:
		assert.NoErr(t, err)
	case <-time.After(hangLimit):
		t.Fatal("a request for another session was blocked by a release")
	}
	r.releaseHooks()
	r.waitFinished(ha)
}

func TestHostsRunningTurns(t *testing.T) {
	r := newHostsRig(t)
	gate := make(chan struct{})
	r.prepend(func(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
		<-gate
		return &api.GenerateResult{Content: "a", FinishReason: api.FinishFinal}, nil
	})
	assert.Eq(t, 0, r.s.RunningTurns())
	id := r.mustSend("", "go")
	r.waitFor("one running", func() bool { return r.s.RunningTurns() == 1 })
	close(gate)
	r.idleSession(id)
	r.waitFor("none running", func() bool { return r.s.RunningTurns() == 0 })
}

// Serve's shutdown closes the hosted sessions and releases their slots.
func TestHostsServeShutdown(t *testing.T) {
	r := newHostsRig(t)
	stop, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- r.s.Serve(stop) }()
	id := r.mustSend("", "hi")
	h := r.idleSession(id)
	cancel()
	select {
	case err := <-served:
		assert.NoErr(t, err)
	case <-time.After(hangLimit):
		t.Fatal("Serve did not return")
	}
	r.waitFinished(h)
	assert.Eq(t, 0, r.slots())
	assert.Eq(t, int32(1), r.closes.Load())
}

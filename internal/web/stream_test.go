package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

const streamSession = "s-stream-0001"

// sseFrame is one parsed SSE frame of a test connection.
type sseFrame struct {
	event, id, data string
}

// streamEnv is a store with one session, a read-only server over it and a
// writer the test appends through while streams are open.
type streamEnv struct {
	t  *testing.T
	ts *testServer
	rw *store.Store
}

func newStreamEnv(t *testing.T, tm streamTiming) *streamEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "sessions.db")
	rw, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { rw.Close() })
	assert.Require(t, assert.NoErr(t, rw.CreateSession(context.Background(), store.Session{
		ID: streamSession, Title: "Stream", Cwd: t.TempDir(), Status: store.SessionOpen,
		CreatedAt: apiT[0], UpdatedAt: apiT[0],
	})))
	assert.Require(t, assert.NoErr(t, rw.CreateTurn(context.Background(), store.Turn{
		ID: "turn-1", SessionID: streamSession, Status: store.TurnCompleted, StartedAt: apiT[0],
	})))

	deps := Deps{
		OpenStore: func() (*store.Store, error) { return store.OpenReadOnly(dbPath) },
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	s, err := NewServer(context.Background(), deps, "127.0.0.1:0")
	assert.Require(t, assert.NoErr(t, err))
	s.streamTiming = tm // before Serve: no handler runs yet
	stopCtx, stop := context.WithCancel(context.Background())
	ts := &testServer{Server: s, stop: stop, done: make(chan error, 1)}
	go func() { ts.done <- s.Serve(stopCtx) }()
	t.Cleanup(func() {
		stop()
		select {
		case <-ts.done:
		case <-time.After(15 * time.Second):
			t.Error("Serve did not return")
		}
	})
	return &streamEnv{t: t, ts: ts, rw: rw}
}

// addEntries appends n assistant entries to the session and returns their seqs.
func (e *streamEnv) addEntries(n int, label string) []int64 {
	e.t.Helper()
	in := make([]store.NewEntry, 0, n)
	for i := 0; i < n; i++ {
		raw, err := json.Marshal(agentcore.Message{Role: "assistant", Content: fmt.Sprintf("%s-%d", label, i)})
		assert.Require(e.t, assert.NoErr(e.t, err))
		in = append(in, store.NewEntry{TurnID: "turn-1", Type: store.EntryAssistant, JSON: raw, CreatedAt: apiT[1]})
	}
	got, err := e.rw.AppendEntries(context.Background(), streamSession, in...)
	assert.Require(e.t, assert.NoErr(e.t, err))
	seqs := make([]int64, 0, n)
	for _, en := range got {
		seqs = append(seqs, en.Seq)
	}
	return seqs
}

// addEvents appends n tool events of turn-1 and returns their ids.
func (e *streamEnv) addEvents(n int) []int64 {
	e.t.Helper()
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		ev, err := e.rw.AppendEvent(context.Background(), store.Event{
			SessionID: streamSession, TurnID: "turn-1", Kind: store.EventTool, Name: "shell_exec", Status: "ok",
			StartedAt: apiT[1], Attrs: map[string]any{"call_id": fmt.Sprintf("c-%d", i)},
		})
		assert.Require(e.t, assert.NoErr(e.t, err))
		ids = append(ids, ev.ID)
	}
	return ids
}

// streamConn is an open stream connection; frames arrive on C until it ends.
type streamConn struct {
	C      chan sseFrame
	cancel context.CancelFunc
	resp   *http.Response
}

func (e *streamEnv) open(query string) *streamConn {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	url := "http://" + e.ts.ln.Addr().String() + "/api/sessions/" + streamSession + "/stream" + query
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	assert.Require(e.t, assert.NoErr(e.t, err))
	req.Header.Set("Authorization", "Bearer "+e.ts.token)
	resp, err := http.DefaultClient.Do(req)
	assert.Require(e.t, assert.NoErr(e.t, err))
	assert.Require(e.t, assert.Eq(e.t, http.StatusOK, resp.StatusCode))
	assert.Eq(e.t, "text/event-stream", resp.Header.Get("Content-Type"))
	c := &streamConn{C: make(chan sseFrame, 256), cancel: cancel, resp: resp}
	go func() {
		defer close(c.C)
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 8<<20)
		var f sseFrame
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if f.event != "" || f.data != "" {
					c.C <- f
				}
				f = sseFrame{}
			case strings.HasPrefix(line, "event: "):
				f.event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				f.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "data: "):
				f.data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	e.t.Cleanup(cancel)
	return c
}

// next returns the next frame or fails after a timeout.
func (c *streamConn) next(t *testing.T) sseFrame {
	t.Helper()
	select {
	case f, ok := <-c.C:
		assert.Require(t, assert.True(t, ok, "stream closed while waiting for a frame"))
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a stream frame")
		return sseFrame{}
	}
}

// nextOf skips frames until one with the event name arrives.
func (c *streamConn) nextOf(t *testing.T, event string) sseFrame {
	t.Helper()
	for {
		if f := c.next(t); f.event == event {
			return f
		}
	}
}

// collect reads data frames (entries/events) until it has seen wantSeqs entry
// seqs and wantEvents event ids, returning the lists in arrival order plus the
// last cursor id.
func (c *streamConn) collect(t *testing.T, wantSeqs, wantEvents int) (seqs, events []int64, last string) {
	t.Helper()
	for len(seqs) < wantSeqs || len(events) < wantEvents {
		f := c.next(t)
		switch f.event {
		case "entries":
			var p streamEntriesPayload
			assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(f.data), &p)))
			for _, en := range p.Entries {
				seqs = append(seqs, en.Seq)
			}
			last = f.id
		case "events":
			var p streamEventsPayload
			assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(f.data), &p)))
			for _, ev := range p.Events {
				events = append(events, ev.ID)
			}
			last = f.id
		}
	}
	return seqs, events, last
}

// quiet asserts no entries/events frame arrives within d (ping and session
// frames are allowed).
func (c *streamConn) quiet(t *testing.T, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case f, ok := <-c.C:
			if !ok {
				return
			}
			if f.event == "entries" || f.event == "events" {
				t.Fatalf("unexpected %s frame: %s", f.event, f.data)
			}
		case <-deadline:
			return
		}
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

var fastStream = streamTiming{Fast: 15 * time.Millisecond, Slow: 15 * time.Millisecond, Ping: time.Hour}

func seqRange(from, to int64) []int64 {
	var out []int64
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

func TestStream(t *testing.T) {
	t.Run("pushes new entries and events in order", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		first := env.addEntries(2, "old")
		firstEv := env.addEvents(1)
		conn := env.open("?since_seq=0&after_id=0")

		// Backlog first: entries then events then the session header.
		f := conn.next(t)
		assert.Eq(t, "entries", f.event)
		assert.Eq(t, fmt.Sprintf("%d.0", first[1]), f.id)
		var ep streamEntriesPayload
		assert.NoErr(t, json.Unmarshal([]byte(f.data), &ep))
		assert.Len(t, ep.Entries, 2)
		assert.Eq(t, "old-0", ep.Entries[0].Content)

		f = conn.next(t)
		assert.Eq(t, "events", f.event)
		assert.Eq(t, fmt.Sprintf("%d.%d", first[1], firstEv[0]), f.id)
		var vp streamEventsPayload
		assert.NoErr(t, json.Unmarshal([]byte(f.data), &vp))
		assert.Len(t, vp.Events, 1)
		assert.NotEmpty(t, vp.Timeline, "events carry the affected timeline rows")

		f = conn.next(t)
		assert.Eq(t, "session", f.event)
		var sp streamSessionPayload
		assert.NoErr(t, json.Unmarshal([]byte(f.data), &sp))
		assert.Eq(t, streamSession, sp.Session.ID)
		assert.Eq(t, HostNone, sp.Host.Kind)
		assert.Eq(t, "[]", mustJSON(t, sp.PendingSessions))

		// New rows arrive in write order with advancing cursors.
		more := env.addEntries(3, "new")
		moreEv := env.addEvents(2)
		seqs, events, _ := conn.collect(t, 3, 2)
		assert.Eq(t, more, seqs)
		assert.Eq(t, moreEv, events)
	})

	t.Run("resume from cursor loses and repeats nothing", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		env.addEntries(3, "a")
		env.addEvents(2)

		conn1 := env.open("?since_seq=0&after_id=0")
		seqs1, events1, last := conn1.collect(t, 3, 2)
		conn1.cancel()

		// Rows written while disconnected, then reconnect from the last id.
		env.addEntries(4, "b")
		env.addEvents(3)
		var seq, ev int64
		_, err := fmt.Sscanf(last, "%d.%d", &seq, &ev)
		assert.Require(t, assert.NoErr(t, err))
		conn2 := env.open(fmt.Sprintf("?since_seq=%d&after_id=%d", seq, ev))
		seqs2, events2, _ := conn2.collect(t, 4, 3)

		assert.Eq(t, seqRange(1, 3), seqs1)
		assert.Eq(t, seqRange(4, 7), seqs2, "reconnect resumes right after the cursor")
		all := append(append([]int64{}, events1...), events2...)
		for i := 1; i < len(all); i++ {
			assert.Eq(t, all[i-1]+1, all[i], "event ids are contiguous: none lost, none repeated")
		}
		assert.Len(t, all, 5)
		conn2.quiet(t, 100*time.Millisecond)

		// A mid-log cursor gets only what follows it.
		conn3 := env.open("?since_seq=5&after_id=" + fmt.Sprint(all[4]))
		seqs3, _, _ := conn3.collect(t, 2, 0)
		assert.Eq(t, []int64{6, 7}, seqs3)
	})

	t.Run("no cursor starts at the end", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		env.addEntries(2, "old")
		env.addEvents(1)
		conn := env.open("")
		conn.quiet(t, 150*time.Millisecond)
		env.addEntries(1, "live")
		seqs, _, _ := conn.collect(t, 1, 0)
		assert.Eq(t, []int64{3}, seqs)
	})

	t.Run("ping arrives", func(t *testing.T) {
		env := newStreamEnv(t, streamTiming{Fast: time.Hour, Slow: time.Hour, Ping: 20 * time.Millisecond})
		conn := env.open("?since_seq=0&after_id=0")
		f := conn.nextOf(t, "ping")
		assert.Eq(t, "{}", f.data)
		assert.Eq(t, "", f.id, "ping carries no resume cursor")
	})

	t.Run("client disconnect ends the loop", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		conns := []*streamConn{env.open("?since_seq=0&after_id=0"), env.open("?since_seq=0&after_id=0")}
		waitFor(t, "two streams", func() bool { return env.ts.streamActive.Load() == 2 })
		assert.Eq(t, 2, env.ts.bcast.subscribers(streamSession))
		for _, c := range conns {
			c.cancel()
		}
		waitFor(t, "stream goroutines to exit", func() bool { return env.ts.streamActive.Load() == 0 })
		waitFor(t, "subscriptions to be released", func() bool { return env.ts.bcast.subscribers(streamSession) == 0 })
	})

	t.Run("server stop closes streams", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		conn := env.open("?since_seq=0&after_id=0")
		waitFor(t, "stream", func() bool { return env.ts.streamActive.Load() == 1 })
		start := time.Now()
		env.ts.stop()
		select {
		case err := <-env.ts.done:
			assert.NoErr(t, err)
			env.ts.done <- nil // for the cleanup wait
		case <-time.After(10 * time.Second):
			t.Fatal("Serve did not return with an open stream")
		}
		assert.True(t, time.Since(start) < 5*time.Second)
		for range conn.C { // body ends: the channel closes
		}
		assert.Eq(t, int64(0), env.ts.streamActive.Load())
	})

	t.Run("in-memory events are forwarded", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		conn := env.open("?since_seq=0&after_id=0")
		waitFor(t, "subscription", func() bool { return env.ts.bcast.subscribers(streamSession) == 1 })
		env.ts.bcast.Publish(streamSession, streamEvent{Name: "delta", Data: json.RawMessage(`{"message_id":"m1","kind":"text","text":"hi"}`)})
		env.ts.bcast.Publish("other-session", streamEvent{Name: "delta", Data: json.RawMessage(`{}`)})
		f := conn.nextOf(t, "delta")
		assert.Eq(t, `{"message_id":"m1","kind":"text","text":"hi"}`, f.data)
		assert.Eq(t, "", f.id)
	})

	t.Run("session event follows header and pending changes", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		conn := env.open("?since_seq=0&after_id=0")
		first := conn.nextOf(t, "session")
		var sp streamSessionPayload
		assert.NoErr(t, json.Unmarshal([]byte(first.data), &sp))
		assert.Eq(t, store.SessionOpen, sp.Session.Status)
		conn.quiet(t, 100*time.Millisecond) // unchanged header: no repeat

		assert.NoErr(t, env.rw.UpdateSessionFields(context.Background(), store.Session{
			ID: streamSession, Title: "Stream", Status: store.SessionRunning, UpdatedAt: apiT[2],
		}))
		f := conn.nextOf(t, "session")
		assert.NoErr(t, json.Unmarshal([]byte(f.data), &sp))
		assert.Eq(t, store.SessionRunning, sp.Session.Status)

		env.ts.pendingSessions = nil // hook unset: empty list, never null
		assert.Eq(t, "[]", mustJSON(t, env.ts.newStreamPending()))
	})

	t.Run("bad requests", func(t *testing.T) {
		env := newStreamEnv(t, fastStream)
		get := func(path string) apiResp { return getAPI(t, env.ts, path) }
		assert.Eq(t, 404, get("/api/sessions/nope/stream").status)
		assert.Eq(t, 400, get("/api/sessions/"+streamSession+"/stream?since_seq=x").status)
		assert.Eq(t, 400, get("/api/sessions/"+streamSession+"/stream?after_id=-1").status)
	})
}

func TestStreamBroadcast(t *testing.T) {
	t.Run("slow subscriber is dropped and Publish never blocks", func(t *testing.T) {
		b := newBroadcaster()
		slow, cancelSlow := b.Subscribe("s")
		fast, cancelFast := b.Subscribe("s")
		defer cancelFast()
		var got int
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range fast {
				got++
			}
		}()

		finished := make(chan struct{})
		go func() {
			defer close(finished)
			for i := 0; i < subQueueSize*3; i++ {
				b.Publish("s", streamEvent{Name: "delta", Data: json.RawMessage(`{}`)})
				time.Sleep(50 * time.Microsecond) // let the fast reader keep up
			}
		}()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Fatal("Publish blocked on a slow subscriber")
		}
		assert.Eq(t, 1, b.subscribers("s"), "the slow one was dropped, the fast one stays")

		// The slow channel holds its queue then is closed.
		n := 0
		for range slow {
			n++
		}
		assert.Eq(t, subQueueSize, n)
		cancelSlow() // after drop: idempotent
		cancelFast()
		<-done
		assert.True(t, got > subQueueSize, "fast subscriber kept receiving past the queue size")
		assert.Eq(t, 0, b.subscribers("s"))
	})
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	assert.Require(t, assert.NoErr(t, err))
	return string(b)
}

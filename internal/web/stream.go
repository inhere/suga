package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

const (
	// streamBatch bounds one incremental read; a larger backlog is drained by
	// looping, so a long offline gap cannot build one huge frame.
	streamBatch = 200
)

// newStreamPending reads the front end's waiting-session hook; the list is
// never nil so the JSON is [] rather than null.
func (s *Server) newStreamPending() []string {
	out := []string{}
	if s.pendingSessions != nil {
		out = append(out, s.pendingSessions()...)
	}
	return out
}

// streamTiming are the stream's intervals; tests shorten them.
type streamTiming struct {
	// Fast is the check interval of a running or hosted session, Slow of an
	// idle one; Ping keeps the connection alive and detects a dead client.
	Fast, Slow, Ping time.Duration
}

var defaultStreamTiming = streamTiming{Fast: time.Second, Slow: 5 * time.Second, Ping: 15 * time.Second}

// cursor is the resume position: the highest entries seq and events id the
// client has been sent. It travels as the SSE id "<seq>.<event id>".
type cursor struct{ seq, event int64 }

func (c cursor) String() string { return fmt.Sprintf("%d.%d", c.seq, c.event) }

// streamEntriesPayload and streamEventsPayload are the data of the entries and
// events SSE events. Timeline holds the rows of every turn the new events
// touch, so the page can replace those rows wholesale.
type streamEntriesPayload struct {
	Entries []entryDTO `json:"entries"`
}

type streamEventsPayload struct {
	Events   []eventDTO                  `json:"events"`
	Timeline []personal.TraceTimelineRow `json:"timeline"`
}

// streamSessionPayload is the data of the session event: the session header
// (same DTO as GET /api/sessions/{id}) plus the sessions of this process that
// wait for an answer.
type streamSessionPayload struct {
	Session         sessionHeaderDTO `json:"session"`
	Host            hostDTO          `json:"host"`
	PendingSessions []string         `json:"pending_sessions"`
	// State is the web front end's latest State of a session this process hosts.
	State *stateDTO `json:"state,omitempty"`
}

// handleStream is GET /api/sessions/{id}/stream?since_seq=&after_id=: a
// text/event-stream of stored increments (entries, events, session) with a
// resume cursor in the SSE id, ping every 15s, plus the in-memory events the
// session's web front end broadcasts (no cursor).
//
// Missing since_seq/after_id start at the current end (live only); explicit
// values, including 0, resume after them: nothing after the cursor is skipped
// and nothing up to it is sent again.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	sess, ok := s.requireSession(w, r, repo, id)
	if !ok {
		return
	}
	sinceSeq, hasSeq, err := parseQueryInt(r, "since_seq")
	if err != nil || sinceSeq < 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid since_seq"))
		return
	}
	afterID, hasAfter, err := parseQueryInt(r, "after_id")
	if err != nil || afterID < 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid after_id"))
		return
	}
	cur := cursor{seq: sinceSeq, event: afterID}
	ctx := r.Context()
	if !hasSeq {
		if cur.seq, err = repo.LastEntrySeq(ctx, id); err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
	}
	if !hasAfter {
		if cur.event, err = repo.LastEventID(ctx, id); err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
	}

	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if rc.Flush() != nil {
		return
	}

	// Counted for tests: every stream goroutine must be gone after a client
	// disconnect or server stop.
	s.streamActive.Add(1)
	defer s.streamActive.Add(-1)

	st := &streamState{s: s, repo: repo, id: id, cur: cur, w: w, rc: rc, sess: sess}
	st.run(ctx)
}

// streamState is one connection's loop state.
type streamState struct {
	s    *Server
	repo *store.Store
	id   string
	cur  cursor
	w    http.ResponseWriter
	rc   *http.ResponseController
	sess store.Session

	// What the last session event was built from; a change in any of them
	// (or new rows) sends a fresh one.
	lastHost    hostDTO
	lastStatus  string
	lastPending []string
	lastHeader  []byte
	lastState   []byte // the front end State the last session event carried
	headerReady bool
}

// stateKey is the encoded front end State (nil when the session has none), to
// notice a change of it between two checks.
func (st *streamState) stateKey() []byte {
	fe := st.front()
	if fe == nil {
		return nil
	}
	snap, ok := fe.StateSnapshot()
	if !ok {
		return nil
	}
	b, _ := json.Marshal(snap)
	return b
}

// front is the web front end of the session when this process hosts it.
func (st *streamState) front() *frontend {
	if st.s.frontOf == nil {
		return nil
	}
	return st.s.frontOf(st.id)
}

// pending is this process's sessions waiting for an answer (never nil).
func (st *streamState) pending() []string { return st.s.newStreamPending() }

func (st *streamState) run(ctx context.Context) {
	tm := st.s.streamTiming
	live, cancelSub := st.s.bcast.Subscribe(st.id)
	defer cancelSub()

	// A page that connects gets every open question and the retained returned
	// text again (subscribed first, so nothing published meanwhile is missed; a
	// question may then arrive twice and the page dedupes it by qid).
	if fe := st.front(); fe != nil {
		for _, ev := range fe.replay() {
			if !st.write(ev.Name, "", ev.Data) {
				return
			}
		}
	}
	// The first check also sends the current session header.
	if !st.check(ctx, true) {
		return
	}
	ping := time.NewTicker(tm.Ping)
	defer ping.Stop()
	timer := time.NewTimer(st.interval())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-st.s.streamCtx.Done():
			return
		case ev, ok := <-live:
			if !ok {
				// Dropped as a slow consumer: end the stream, the page
				// reconnects and catches up from the stored entries.
				return
			}
			if !st.write(ev.Name, "", ev.Data) {
				return
			}
		case <-ping.C:
			if !st.write("ping", "", []byte("{}")) {
				return
			}
		case <-timer.C:
			if !st.check(ctx, false) {
				return
			}
			timer.Reset(st.interval())
		}
	}
}

func (st *streamState) interval() time.Duration {
	if st.sess.Status == store.SessionRunning || st.lastHost.Kind != HostNone {
		return st.s.streamTiming.Fast
	}
	return st.s.streamTiming.Slow
}

// check pushes whatever is new since the cursor: entries, then events, then a
// session event when the header changed. false ends the stream (write failure,
// session gone, or cancellation).
func (st *streamState) check(ctx context.Context, first bool) bool {
	sess, err := st.repo.GetSession(ctx, st.id)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, store.ErrSessionNotFound) {
			st.s.log.Warn("web: stream session read", "session", st.id, "error", err)
		}
		return false
	}
	st.sess = sess
	host := st.s.newHostScan().of(st.id)

	// Cheap probe first: only MAX(seq) and MAX(id), then incremental reads.
	lastSeq, err := st.repo.LastEntrySeq(ctx, st.id)
	if err != nil {
		return st.fail(ctx, err)
	}
	lastEvent, err := st.repo.LastEventID(ctx, st.id)
	if err != nil {
		return st.fail(ctx, err)
	}
	changed := first
	if lastSeq > st.cur.seq {
		if ok, err := st.pushEntries(ctx); err != nil {
			return st.fail(ctx, err)
		} else if !ok {
			return false
		}
		changed = true
	}
	if lastEvent > st.cur.event {
		if ok, err := st.pushEvents(ctx); err != nil {
			return st.fail(ctx, err)
		} else if !ok {
			return false
		}
		changed = true
	}
	pending := st.pending()
	if !changed && st.headerReady && host == st.lastHost && sess.Status == st.lastStatus && slices.Equal(pending, st.lastPending) &&
		bytes.Equal(st.stateKey(), st.lastState) {
		return true
	}
	return st.pushSession(ctx, host, pending)
}

func (st *streamState) fail(ctx context.Context, err error) bool {
	if ctx.Err() == nil {
		st.s.log.Warn("web: stream read", "session", st.id, "error", err)
	}
	return false
}

// pushEntries drains the entries after the cursor. The cursor advances to the
// last entry actually read (never to a probed MAX), so a row committed between
// the probe and the read is picked up by the next check.
func (st *streamState) pushEntries(ctx context.Context) (bool, error) {
	for {
		entries, err := st.repo.ListEntries(ctx, st.id, store.EntryFilter{SinceSeq: st.cur.seq, Limit: streamBatch, NoHydrate: true})
		if err != nil {
			return true, err
		}
		if len(entries) == 0 {
			return true, nil
		}
		next := cursor{seq: entries[len(entries)-1].Seq, event: st.cur.event}
		data, err := json.Marshal(streamEntriesPayload{Entries: entryDTOs(entries, entryTextCap)})
		if err != nil {
			return true, err
		}
		if !st.write("entries", next.String(), data) {
			return false, nil
		}
		st.cur = next
		if len(entries) < streamBatch {
			return true, nil
		}
	}
}

// pushEvents drains the events after the cursor, with the timeline rows of
// the turns they belong to.
func (st *streamState) pushEvents(ctx context.Context) (bool, error) {
	for {
		events, err := st.repo.ListEvents(ctx, store.EventFilter{SessionID: st.id, ByID: true, AfterID: st.cur.event, Limit: streamBatch})
		if err != nil {
			return true, err
		}
		if len(events) == 0 {
			return true, nil
		}
		rows, err := st.affectedRows(ctx, events)
		if err != nil {
			return true, err
		}
		next := cursor{seq: st.cur.seq, event: events[len(events)-1].ID}
		data, err := json.Marshal(streamEventsPayload{Events: eventDTOs(events), Timeline: rows})
		if err != nil {
			return true, err
		}
		if !st.write("events", next.String(), data) {
			return false, nil
		}
		st.cur = next
		if len(events) < streamBatch {
			return true, nil
		}
	}
}

// affectedRows classifies the timeline rows touched by new events: all rows of
// each affected turn (a turn's rows can change when a later event arrives),
// and the rows of turnless events from those events alone.
func (st *streamState) affectedRows(ctx context.Context, fresh []store.Event) ([]personal.TraceTimelineRow, error) {
	rows := []personal.TraceTimelineRow{}
	var turnless []store.Event
	var turns []string
	for _, e := range fresh {
		if e.TurnID == "" {
			turnless = append(turnless, e)
		} else if !slices.Contains(turns, e.TurnID) {
			turns = append(turns, e.TurnID)
		}
	}
	for _, turn := range turns {
		events, err := st.repo.ListEvents(ctx, store.EventFilter{SessionID: st.id, TurnID: turn})
		if err != nil {
			return nil, err
		}
		entries, err := st.repo.ListEntries(ctx, st.id, store.EntryFilter{TurnID: turn, NoHydrate: true})
		if err != nil {
			return nil, err
		}
		rows = append(rows, personal.TraceTimelineRows(events, entries)...)
	}
	if len(turnless) > 0 {
		rows = append(rows, personal.TraceTimelineRows(turnless, nil)...)
	}
	return rows, nil
}

// pushSession sends the session header when it differs from the last one sent.
func (st *streamState) pushSession(ctx context.Context, host hostDTO, pending []string) bool {
	hdr, err := st.s.sessionHeader(ctx, st.repo, st.sess, host)
	if err != nil {
		return st.fail(ctx, err)
	}
	payload := streamSessionPayload{Session: hdr, Host: host, PendingSessions: pending}
	if fe := st.front(); fe != nil {
		if snap, ok := fe.StateSnapshot(); ok {
			payload.State = &snap
		}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return st.fail(ctx, err)
	}
	st.lastHost, st.lastStatus, st.lastPending = host, st.sess.Status, pending
	st.lastState = st.stateKey()
	if st.headerReady && bytes.Equal(data, st.lastHeader) {
		return true
	}
	if !st.write("session", st.cur.String(), data) {
		return false
	}
	st.lastHeader, st.headerReady = data, true
	return true
}

// write emits one SSE frame and flushes it. data is single-line JSON. A write
// or flush error means the client is gone.
func (st *streamState) write(event, id string, data []byte) bool {
	var buf bytes.Buffer
	buf.WriteString("event: " + event + "\n")
	if id != "" {
		buf.WriteString("id: " + id + "\n")
	}
	buf.WriteString("data: ")
	buf.Write(data)
	buf.WriteString("\n\n")
	if _, err := st.w.Write(buf.Bytes()); err != nil {
		return false
	}
	return st.rc.Flush() == nil
}

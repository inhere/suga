package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// timelineResponse is the GET /api/sessions/{id}/timeline payload: the
// classified rows and the header summary (both computed by internal/personal).
type timelineResponse struct {
	Rows    []personal.TraceTimelineRow   `json:"rows"`
	Summary personal.TraceTimelineSummary `json:"summary"`
}

// handleEvents returns a session's events, optionally only those after
// after_id (ordered by id for a stable cursor), only those of the turns in
// turn_ids (comma separated, at most 200) and including its sub-agent
// sessions with with_agents=1.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	if _, ok := s.requireSession(w, r, repo, id); !ok {
		return
	}
	afterID, _, err := parseQueryInt(r, "after_id")
	if err != nil || afterID < 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid after_id"))
		return
	}
	turnIDs, err := parseTurnIDs(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	// turn_ids keeps only the events of those turns. Combined with with_agents,
	// a sub-agent event is kept only when its own turn id is listed: the store
	// has no parent-turn link for sub-agent events, so in practice the filter
	// selects this session's turns.
	events, err := repo.ListEvents(r.Context(), store.EventFilter{
		SessionID: id, WithAgents: parseQueryBool(r, "with_agents"), AfterID: afterID, TurnIDs: turnIDs,
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	items := eventDTOs(events)
	writeJSON(w, http.StatusOK, eventsResponse{Events: items})
}

// eventDTOs converts stored events; the events endpoint and the live stream
// share it.
func eventDTOs(events []store.Event) []eventDTO {
	items := make([]eventDTO, 0, len(events))
	for _, e := range events {
		items = append(items, eventDTOFrom(e))
	}
	return items
}

func eventDTOFrom(e store.Event) eventDTO {
	return eventDTO{
		ID: e.ID, SessionID: e.SessionID, TurnID: e.TurnID, Kind: e.Kind, Name: e.Name, Status: e.Status,
		StartedAt: e.StartedAt, DurationMs: e.DurationMs, TTFTMs: e.TTFTMs,
		InputTokens: e.InputTokens, OutputTokens: e.OutputTokens,
		CacheReadTokens: e.CacheReadTokens, CacheWriteTokens: e.CacheWriteTokens,
		Error: e.Error, Attrs: e.Attrs,
	}
}

// handleEventDetail returns one event for the inspector together with the
// entries and task links it needs, without loading the session's full trace.
func (s *Server) handleEventDetail(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	if _, ok := s.requireSession(w, r, repo, id); !ok {
		return
	}
	eventID, err := strconv.ParseInt(r.PathValue("event_id"), 10, 64)
	if err != nil || eventID <= 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid event id"))
		return
	}
	events, err := repo.ListEvents(r.Context(), store.EventFilter{SessionID: id, ID: eventID})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	if len(events) == 0 || events[0].ID != eventID {
		s.writeError(w, http.StatusNotFound, codeNotFound, errors.New("event not found"))
		return
	}
	// Resolve the inspector links without loading the rest of the session.
	e := events[0]
	var entries []int64
	if e.Kind == store.EventTool || e.Kind == store.EventDenial || e.Kind == store.EventModel {
		entries, err = personal.TraceEventEntries(r.Context(), repo, id, e)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
	}
	detail := eventDetailDTO{eventDTO: eventDTOFrom(e), Entries: entries}
	if e.Kind == store.EventTask && e.Name != "" {
		if detail.LauncherID, err = repo.TaskLauncherID(r.Context(), id, e.Name); err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
	}
	if taskID, _ := e.Attrs["task_id"].(string); taskID != "" {
		if detail.TaskEventID, err = repo.TaskEventID(r.Context(), id, taskID); err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, detail)
}

// handleTimeline classifies a session's events into timeline rows and sums
// them up. With with_agents=1 the events and entries of its sub-agent
// sessions are included too.
func (s *Server) handleTimeline(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	if _, ok := s.requireSession(w, r, repo, id); !ok {
		return
	}
	withAgents := parseQueryBool(r, "with_agents")
	events, err := repo.ListEvents(r.Context(), store.EventFilter{SessionID: id, WithAgents: withAgents})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	entries, err := repo.ListEntries(r.Context(), id, store.EntryFilter{NoHydrate: true})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	if withAgents {
		children, err := repo.ListChildSessions(r.Context(), id)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
		for _, child := range children {
			childEntries, err := repo.ListEntries(r.Context(), child.ID, store.EntryFilter{NoHydrate: true})
			if err != nil {
				s.writeError(w, http.StatusInternalServerError, codeInternal, err)
				return
			}
			entries = append(entries, childEntries...)
		}
	}
	rows := personal.TraceTimelineRows(events, entries)
	analysis := personal.AnalyzeTrace(events)
	writeJSON(w, http.StatusOK, timelineResponse{Rows: rows, Summary: personal.TraceTimelineSummarize(rows, &analysis)})
}

// handleTrace returns the trace view of the old page (personal.TraceView):
// context and analysis views read it, with since_seq / since_event for an
// incremental reload.
func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	if _, ok := s.requireSession(w, r, repo, id); !ok {
		return
	}
	sinceSeq, _, err := parseQueryInt(r, "since_seq")
	if err != nil || sinceSeq < 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid since_seq"))
		return
	}
	sinceEvent, _, err := parseQueryInt(r, "since_event")
	if err != nil || sinceEvent < 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid since_event"))
		return
	}
	view, err := personal.BuildTraceViewSince(r.Context(), repo, id, personal.TraceQuery{SinceSeq: sinceSeq, SinceEvent: sinceEvent})
	if err != nil {
		if errors.Is(err, store.ErrSessionNotFound) {
			s.writeError(w, http.StatusNotFound, codeNotFound, store.ErrSessionNotFound)
			return
		}
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// handleEnv returns this machine's current environment for the session's
// directory, the same payload the old page got from /api/env.
func (s *Server) handleEnv(w http.ResponseWriter, r *http.Request) {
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
	if s.deps.Env == nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, errors.New("environment loader is not configured"))
		return
	}
	data, err := s.deps.Env(r.Context(), sess.Cwd)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

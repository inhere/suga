package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

const (
	// entryTextCap is the longest text field of an entry in a list response.
	entryTextCap = 4 << 10
	// entryDetailCap is the largest text field of the single-entry inspector
	// response; it keeps the old trace view's per-entry cap without loading the
	// rest of the session.
	entryDetailCap = 64 << 10
	// entryBodyCap is the largest text an entry body response carries; longer
	// bodies are cut and marked truncated.
	entryBodyCap = 4 << 20
	// defaultEntryTurns is the page size in turns when turns is not given.
	defaultEntryTurns = 20
)

// Message metadata keys the entry DTO reads (written by internal/personal:
// tasks.go metaTaskNotice and steer.go metaSteer).
const (
	metaTaskNotice = "suga.task_notice"
	metaSteer      = "suga.steer"
)

// handleEntries serves both entry reads of one session:
//   - before_seq / turns (default 20): one page backwards through the log,
//     bounded by whole turns (store.EntriesPage);
//   - since_seq: every entry after that seq (incremental read).
//
// Stubs are not expanded here: the page gets the preview the stub keeps and
// the moved body size as full_len; the body endpoint loads the rest.
func (s *Server) handleEntries(w http.ResponseWriter, r *http.Request) {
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

	resp := entriesResponse{Entries: []entryDTO{}}
	if r.URL.Query().Has("since_seq") {
		since, _, err := parseQueryInt(r, "since_seq")
		if err != nil {
			s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
			return
		}
		entries, err := repo.ListEntries(r.Context(), id, store.EntryFilter{SinceSeq: since, NoHydrate: true})
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return
		}
		resp.Entries = entryDTOs(entries, entryTextCap)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	beforeSeq, _, err := parseQueryInt(r, "before_seq")
	if err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	turns := int64(defaultEntryTurns)
	if v, present, err := parseQueryInt(r, "turns"); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	} else if present && v > 0 {
		turns = v
	}
	page, err := repo.EntriesPage(r.Context(), id, beforeSeq, int(turns))
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	resp.Entries = entryDTOs(page.Entries, entryTextCap)
	resp.NextBeforeSeq = page.NextBeforeSeq
	writeJSON(w, http.StatusOK, resp)
}

// handleEntryDetail returns one entry's preview for the inspector, capped at
// 64KB; the session's other entries are never read and only the moved body of
// this entry is restored.
func (s *Server) handleEntryDetail(w http.ResponseWriter, r *http.Request) {
	e, ok := s.readEntry(w, r, true)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, entryDTOFrom(e, entryDetailCap))
}

// handleEntryBody returns the full body of one entry (seq from the path). The
// moved body is restored with HydrateEntries and capped at 4MB.
func (s *Server) handleEntryBody(w http.ResponseWriter, r *http.Request) {
	e, ok := s.readEntry(w, r, true)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, entryDTOFrom(e, entryBodyCap))
}

// readEntry reads the single entry named by the session id and seq path
// values, reading it as a stub first and restoring its moved body when hydrate
// is true. It writes the error response and returns ok=false on failure.
func (s *Server) readEntry(w http.ResponseWriter, r *http.Request, hydrate bool) (store.Entry, bool) {
	repo, ok := s.openStore(w, r)
	if !ok {
		return store.Entry{}, false
	}
	if repo != nil {
		defer repo.Close()
	}
	id := r.PathValue("id")
	if _, ok := s.requireSession(w, r, repo, id); !ok {
		return store.Entry{}, false
	}
	seq, err := strconv.ParseInt(r.PathValue("seq"), 10, 64)
	if err != nil || seq <= 0 {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("invalid entry sequence"))
		return store.Entry{}, false
	}
	// Read the single row by its stable seq (entries are append-only), as a
	// stub first, then restore its moved body when the caller needs it.
	entries, err := repo.ListEntries(r.Context(), id, store.EntryFilter{SinceSeq: seq - 1, Limit: 1, NoHydrate: true})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return store.Entry{}, false
	}
	if len(entries) == 0 || entries[0].Seq != seq {
		s.writeError(w, http.StatusNotFound, codeNotFound, errors.New("entry not found"))
		return store.Entry{}, false
	}
	if hydrate {
		if err := repo.HydrateEntries(r.Context(), id, entries); err != nil {
			s.writeError(w, http.StatusInternalServerError, codeInternal, err)
			return store.Entry{}, false
		}
	}
	return entries[0], true
}

// entryDTOs converts a batch of stored entries with the given text cap.
func entryDTOs(entries []store.Entry, textCap int) []entryDTO {
	out := make([]entryDTO, 0, len(entries))
	for _, e := range entries {
		out = append(out, entryDTOFrom(e, textCap))
	}
	return out
}

// entryDTOFrom is the one entry-to-JSON conversion shared by the entries list,
// the incremental view, the live stream and the body endpoint. Message entries
// are parsed into role/content/tool fields; other entry types travel as raw
// JSON. Text fields are capped at textCap bytes on a rune boundary; a stub (or
// an entry whose text had to be cut) carries truncated:true, and a stub also
// carries full_len (the moved entry JSON byte count from StubBodyLen).
func entryDTOFrom(e store.Entry, textCap int) entryDTO {
	out := entryDTO{Seq: e.Seq, TurnID: e.TurnID, Type: e.Type, CreatedAt: e.CreatedAt}
	if n, ok := e.StubBodyLen(); ok {
		out.FullLen = n
		// A stub's body is not loaded in a list response: the shown preview is
		// not the whole text even when it is shorter than the cap.
		out.Truncated = true
	}
	switch e.Type {
	case store.EntryUser, store.EntryAssistant, store.EntryTool:
		var m agentcore.Message
		if json.Unmarshal(e.JSON, &m) != nil {
			out.Raw = rawWithCap(e.JSON, textCap, &out.Truncated)
			return out
		}
		out.Role = m.Role
		var cut bool
		out.Content, cut = capText(m.Content, textCap)
		out.Truncated = out.Truncated || cut
		out.Reasoning, cut = capText(m.Reasoning, textCap)
		out.Truncated = out.Truncated || cut
		if m.ToolCall != nil {
			out.CallID, out.Tool = m.ToolCall.CallID, m.ToolCall.Name
			if m.ToolResult == nil {
				out.Args, cut = capArgs(m.ToolCall.Arguments, textCap)
				out.Truncated = out.Truncated || cut
			}
		}
		if m.ToolResult != nil {
			out.CallID, out.Tool, out.IsError = m.ToolResult.CallID, m.ToolResult.Name, m.ToolResult.IsError
			out.Content, cut = capText(m.ToolResult.Content, textCap)
			out.Truncated = out.Truncated || cut
		}
		out.Batch, _ = m.Metadata[agentcore.ToolBatchMetaKey].(string)
		// A background task notice is stored as a user message; mark it so the
		// page does not present it as the person's input. A steer is marked too.
		out.Notice, _ = m.Metadata[metaTaskNotice].(bool)
		out.Steer, _ = m.Metadata[metaSteer].(bool)
	default:
		out.Raw = rawWithCap(e.JSON, textCap, &out.Truncated)
	}
	return out
}

// rawWithCap returns raw as JSON; when it is longer than textCap (or is not
// valid JSON) it becomes a JSON string of the leading bytes and marks cut.
func rawWithCap(raw json.RawMessage, textCap int, cut *bool) json.RawMessage {
	if len(raw) <= textCap && json.Valid(raw) {
		return raw
	}
	text, c := capText(string(raw), textCap)
	if c {
		*cut = true
	}
	out, err := json.Marshal(text)
	if err != nil {
		return nil
	}
	return out
}

// capText cuts s to at most n bytes without splitting a rune; cut reports
// whether anything was removed.
func capText(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

// capArgs copies the tool call arguments, capping string values at textCap.
func capArgs(args map[string]any, textCap int) (map[string]any, bool) {
	if len(args) == 0 {
		return nil, false
	}
	out := make(map[string]any, len(args))
	cutAny := false
	for k, v := range args {
		if s, ok := v.(string); ok {
			capped, cut := capText(s, textCap)
			out[k] = capped
			cutAny = cutAny || cut
			continue
		}
		out[k] = v
	}
	return out, cutAny
}

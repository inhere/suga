package web

import (
	"errors"
	"net/http"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// handleIssues returns the session's issue list with its per-class counts and
// total (personal.LoadIssues). with_agents=1 includes sub-agent sessions.
func (s *Server) handleIssues(w http.ResponseWriter, r *http.Request) {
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
	report, err := personal.LoadIssues(r.Context(), repo, id, parseQueryBool(r, "with_agents"))
	if err != nil {
		if errors.Is(err, store.ErrSessionNotFound) {
			s.writeError(w, http.StatusNotFound, codeNotFound, store.ErrSessionNotFound)
			return
		}
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

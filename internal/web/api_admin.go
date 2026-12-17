package web

import (
	"fmt"
	"net/http"
	"time"
)

// adminStatusResponse is GET /api/admin/status: what `suga web status` shows.
type adminStatusResponse struct {
	PID            int       `json:"pid"`
	Addr           string    `json:"addr"`
	HostedSessions int       `json:"hosted_sessions"`
	RunningTurns   int       `json:"running_turns"`
	StartedAt      time.Time `json:"started_at"`
}

type adminStopRequest struct {
	Force bool `json:"force"`
}

// registerAdminAPI mounts the local management endpoints. They run through the
// same Host/token/Origin/body middleware as the rest of /api/*.
func (s *Server) registerAdminAPI() {
	s.api.HandleFunc("GET /api/admin/status", s.handleAdminStatus)
	s.api.HandleFunc("POST /api/admin/stop", s.handleAdminStop)
}

func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	hosted := 0
	if s.hosts != nil {
		hosted = len(s.hosts.snapshot())
	}
	writeJSON(w, http.StatusOK, adminStatusResponse{
		PID:            s.pid,
		Addr:           s.ln.Addr().String(),
		HostedSessions: hosted,
		RunningTurns:   s.RunningTurns(),
		StartedAt:      s.startedAt,
	})
}

// handleAdminStop answers 200 once stopping is accepted (or already stopping),
// or 409 turns_running when a non-forced stop still has work. The response is
// written before the asynchronous Serve shutdown starts.
func (s *Server) handleAdminStop(w http.ResponseWriter, r *http.Request) {
	var body adminStopRequest
	if err := decodeBody(r, &body); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	accepted, pending := s.stopRequest(body.Force)
	if !accepted {
		s.writeError(w, http.StatusConflict, codeTurnsRunning,
			fmt.Errorf("still %d running or queued web turns; stop again with force", pending))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stopping": true})
	s.requestShutdown()
}

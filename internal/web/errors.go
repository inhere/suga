package web

import (
	"encoding/json"
	"net/http"
)

// Error codes shared with the front end (its i18n dictionary keys on them).
const (
	codeBadRequest      = "bad_request"
	codeUnauthorized    = "unauthorized"
	codeForbiddenHost   = "forbidden_host"
	codeForbiddenOrigin = "forbidden_origin"
	codeNotFound        = "not_found"
	codeBodyTooLarge    = "body_too_large"
	codeInternal        = "internal"
	codeStopping        = "stopping"
	codeTurnsRunning    = "turns_running"
)

// writeJSON writes v as the response body with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes the {error:{code,message}} envelope. message is the raw
// error text (the front end localizes by code). 5xx responses are also logged
// so a failure is never only visible to the page (GR109).
func (s *Server) writeError(w http.ResponseWriter, status int, code string, err error) {
	msg := http.StatusText(status)
	if err != nil {
		msg = err.Error()
	}
	if status >= 500 {
		s.log.Error("web request failed", "status", status, "code", code, "error", msg)
	}
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: msg}})
}

package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/inhere/suga/internal/host"
)

// maxMessageBytes is the longest text one send may carry: the socket side of a
// delivery caps a request at 1MB, and this leaves room for its JSON wrapper.
const maxMessageBytes = 900 * 1024

// Error codes of the chat endpoints (see the shared list in errors.go and
// hosts.go).
const (
	codeInputBusy         = "input_busy"
	codeQueueFull         = "queue_full"
	codeInvalidReply      = "invalid_reply"
	codeAnswered          = "answered"
	codeNotWebSelf        = "not_web_self"
	codeNotTakeoverTarget = "not_takeover_target"
)

// registerChatAPI mounts the write endpoints of the web chat (T14).
func (s *Server) registerChatAPI() {
	s.api.HandleFunc("POST /api/sessions", s.handleCreateSession)
	s.api.HandleFunc("POST /api/sessions/{id}/messages", s.handleMessage)
	s.api.HandleFunc("POST /api/sessions/{id}/pending/{qid}", s.handlePending)
	s.api.HandleFunc("POST /api/sessions/{id}/stop", s.handleStop)
	s.api.HandleFunc("POST /api/sessions/{id}/takeover", s.handleTakeover)
}

// decodeBody reads the request body as one JSON object into v; unknown fields
// are a mistake of the page, not something to ignore.
func decodeBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("request body is empty")
		}
		return fmt.Errorf("invalid request body: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("invalid request body: trailing data")
	}
	return nil
}

// checkText validates the text of a send: not blank, within the size limit.
func checkText(text string) error {
	switch {
	case strings.TrimSpace(text) == "":
		return errors.New("text is empty")
	case len(text) > maxMessageBytes:
		return fmt.Errorf("text exceeds %d bytes", maxMessageBytes)
	}
	return nil
}

// parseMode accepts only the two input modes.
func parseMode(raw string) (host.InputMode, error) {
	switch m := host.InputMode(raw); m {
	case host.ModeFollowUp, host.ModeSteer:
		return m, nil
	}
	return "", fmt.Errorf("mode must be %q or %q", host.ModeFollowUp, host.ModeSteer)
}

// writeSendError maps what opening or submitting returned to its HTTP answer.
func (s *Server) writeSendError(w http.ResponseWriter, err error) {
	if s.stopping() {
		var of *openFailure
		if errors.Is(err, errHostChanged) || errors.Is(err, errStopping) {
			s.writeError(w, http.StatusConflict, codeStopping, errStopping)
			return
		}
		if errors.As(err, &of) && of.Code == codeHostChanged {
			s.writeError(w, http.StatusConflict, codeStopping, errStopping)
			return
		}
	}
	var of *openFailure
	switch {
	case errors.As(err, &of):
		s.writeError(w, of.Status, of.Code, of.Err)
	case errors.Is(err, errStopping):
		s.writeError(w, http.StatusConflict, codeStopping, errStopping)
	case errors.Is(err, errHostChanged):
		s.writeError(w, http.StatusConflict, codeHostChanged, err)
	case errors.Is(err, errInputBusy):
		s.writeError(w, http.StatusConflict, codeInputBusy, err)
	case errors.Is(err, errQueueFull):
		s.writeError(w, http.StatusTooManyRequests, codeQueueFull, err)
	case errors.Is(err, errNotHosted):
		s.writeError(w, http.StatusConflict, codeNotWebSelf, err)
	default:
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
	}
}

// sendResponse is the answer of a send: where the text went. NoRefill says a
// returned text runs after the turn, so the page must not put it back into the
// input box (it would run twice).
type sendResponse struct {
	ID          string `json:"id,omitempty"`
	Disposition string `json:"disposition"`
	MessageID   string `json:"message_id,omitempty"`
	QueueFull   bool   `json:"queue_full,omitempty"`
	NoRefill    bool   `json:"no_refill,omitempty"`
}

func outcomeResponse(id string, out SubmitOutcome) sendResponse {
	return sendResponse{ID: id, Disposition: string(out.Disposition), MessageID: out.ID,
		QueueFull: out.QueueFull, NoRefill: out.NoRefill}
}

type createSessionBody struct {
	Cwd      string `json:"cwd"`
	Model    string `json:"model"`
	Approval string `json:"approval"`
	Text     string `json:"text"`
}

// handleCreateSession is POST /api/sessions: open a new web session in cwd and
// send its first message.
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	if s.stopping() {
		s.writeError(w, http.StatusConflict, codeStopping, errStopping)
		return
	}
	var body createSessionBody
	if err := decodeBody(r, &body); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	if err := checkText(body.Text); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	if !filepath.IsAbs(body.Cwd) {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("cwd must be an absolute path"))
		return
	}
	switch fi, err := os.Stat(body.Cwd); {
	case errors.Is(err, os.ErrNotExist):
		s.writeError(w, http.StatusConflict, codeCwdMissing, ErrCwdMissing)
		return
	case err != nil:
		s.writeError(w, http.StatusInternalServerError, codeInternal, err)
		return
	case !fi.IsDir():
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("cwd is not a directory"))
		return
	}
	if err := s.checkChoices(r, body.Model, body.Approval); err != nil {
		var of *openFailure
		if errors.As(err, &of) {
			s.writeError(w, of.Status, of.Code, of.Err)
		} else {
			s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		}
		return
	}
	id, out, err := s.hosts.Send(r.Context(), OpenRequest{Cwd: body.Cwd, Model: body.Model, Approval: body.Approval},
		body.Text, host.ModeFollowUp)
	if err != nil {
		s.writeSendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcomeResponse(id, out))
}

// checkChoices validates model and approval against what /api/info lists. An
// empty value means the configured default and always passes.
func (s *Server) checkChoices(r *http.Request, model, approval string) error {
	if model == "" && approval == "" {
		return nil
	}
	if s.deps.Info == nil {
		return &openFailure{http.StatusInternalServerError, codeInternal, errors.New("server info is not configured")}
	}
	info, err := s.deps.Info(r.Context())
	if err != nil {
		return &openFailure{http.StatusInternalServerError, codeInternal, err}
	}
	if model != "" && !slices.Contains(info.Models, model) {
		return fmt.Errorf("unknown model %q", model)
	}
	if approval != "" && !slices.Contains(info.Approvals, approval) {
		return fmt.Errorf("unknown approval mode %q", approval)
	}
	return nil
}

type messageBody struct {
	Text string `json:"text"`
	Mode string `json:"mode"`
}

// handleMessage is POST /api/sessions/{id}/messages. A session nobody hosts, or
// this process does, is handled here (open and submit); one hosted elsewhere is
// the delivery path (T15).
func (s *Server) handleMessage(w http.ResponseWriter, r *http.Request) {
	if s.stopping() {
		s.writeError(w, http.StatusConflict, codeStopping, errStopping)
		return
	}
	var body messageBody
	if err := decodeBody(r, &body); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	mode, err := parseMode(body.Mode)
	if err == nil {
		err = checkText(body.Text)
	}
	if err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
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
	hd := s.newHostScan().of(id)
	switch hd.Kind {
	case HostNone, HostWebSelf:
		// Send opens the session when this process does not host it yet, and
		// reopens it once when an idle release got in between.
		_, out, err := s.hosts.Send(r.Context(), OpenRequest{Cwd: sess.Cwd, ResumeID: id}, body.Text, mode)
		if err != nil {
			s.writeSendError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, outcomeResponse("", out))
	default:
		s.deliverMessage(w, r, id, body.Text, mode)
	}
}

type pendingBody struct {
	// Reply is a pointer: an empty reply is a valid option (rule_persist), so
	// "absent" must be told from "".
	Reply *string `json:"reply"`
}

// handlePending is POST /api/sessions/{id}/pending/{qid}.
func (s *Server) handlePending(w http.ResponseWriter, r *http.Request) {
	var body pendingBody
	if err := decodeBody(r, &body); err != nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	if body.Reply == nil {
		s.writeError(w, http.StatusBadRequest, codeBadRequest, errors.New("reply is required"))
		return
	}
	id := r.PathValue("id")
	if !s.requireKnownSession(w, r, id) {
		return
	}
	switch err := s.hosts.Answer(id, r.PathValue("qid"), *body.Reply); {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case errors.Is(err, errInvalidReply):
		s.writeError(w, http.StatusBadRequest, codeInvalidReply, err)
	case errors.Is(err, errAnswered):
		s.writeError(w, http.StatusConflict, codeAnswered, err)
	case errors.Is(err, errNoPending):
		s.writeError(w, http.StatusNotFound, codeNotFound, err)
	default:
		s.writeSendError(w, err)
	}
}

// requireKnownSession answers 404 for a session the store does not know.
func (s *Server) requireKnownSession(w http.ResponseWriter, r *http.Request, id string) bool {
	repo, ok := s.openStore(w, r)
	if !ok {
		return false
	}
	if repo != nil {
		defer repo.Close()
	}
	_, ok = s.requireSession(w, r, repo, id)
	return ok
}

// handleStop is POST /api/sessions/{id}/stop.
func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireKnownSession(w, r, id) {
		return
	}
	stopped, hosted := s.hosts.Stop(id)
	if !hosted {
		s.writeError(w, http.StatusConflict, codeNotWebSelf, errNotHosted)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": stopped})
}

// handleTakeover is POST /api/sessions/{id}/takeover: open the session here and
// ask its live owner to leave. ACP sessions belong to the client that started
// them, so they cannot be taken over.
func (s *Server) handleTakeover(w http.ResponseWriter, r *http.Request) {
	if s.stopping() {
		s.writeError(w, http.StatusConflict, codeStopping, errStopping)
		return
	}
	id := r.PathValue("id")
	repo, ok := s.openStore(w, r)
	if !ok {
		return
	}
	if repo != nil {
		defer repo.Close()
	}
	sess, ok := s.requireSession(w, r, repo, id)
	if !ok {
		return
	}
	if hd := s.newHostScan().of(id); hd.Kind == HostACP {
		s.writeError(w, http.StatusConflict, codeNotTakeoverTarget, errors.New("an acp session cannot be taken over"))
		return
	}
	if _, err := s.hosts.Takeover(r.Context(), OpenRequest{Cwd: sess.Cwd, ResumeID: id}); err != nil {
		s.writeSendError(w, err)
		return
	}
	hd, _ := s.hosts.hostView(id)
	writeJSON(w, http.StatusOK, map[string]any{"host": hd})
}

package web

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal/process"
)

// Error codes of the delivery path (shared with the front end).
const (
	codeInvalidRequest      = "invalid_request"
	codeDeliveryFailed      = "delivery_failed"
	codeRegistryUnavailable = "registry_unavailable"
)

// deliverResponse is the answer of a message delivered to another process's
// session socket: whether it queued or steered, and the message id this web
// process generated for it.
type deliverResponse struct {
	Queued    bool   `json:"queued"`
	Steered   bool   `json:"steered"`
	MessageID string `json:"message_id"`
}

// newDeliveryID returns the message id of one web delivery: 16 random bytes as
// lowercase hex (32 chars), unique enough that two messages never collide.
func newDeliveryID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate message id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// deliverMessage sends text to a session another process hosts (terminal chat,
// another suga web, an ACP server), using the same session socket protocol as
// `suga send`: the record is resolved fresh from the process registry, and every
// failure is answered to the page and written to the server log (GR109).
func (s *Server) deliverMessage(w http.ResponseWriter, _ *http.Request, id, text string, mode host.InputMode) {
	msgID, err := newDeliveryID()
	if err != nil {
		s.writeDeliverError(w, id, http.StatusInternalServerError, codeInternal, err)
		return
	}
	scan, err := process.ScanDir(s.deps.ProcessRoot)
	if err != nil {
		s.writeDeliverError(w, id, http.StatusServiceUnavailable, codeRegistryUnavailable, err)
		return
	}
	record, err := process.ResolveScan(scan, id)
	if err != nil {
		switch {
		case errors.Is(err, process.ErrNotOnline):
			s.writeDeliverError(w, id, http.StatusConflict, codeHostChanged, err)
		case errors.Is(err, process.ErrRecordUnreadable):
			s.writeDeliverError(w, id, http.StatusServiceUnavailable, codeRegistryUnavailable, err)
		default:
			s.writeDeliverError(w, id, http.StatusBadGateway, codeDeliveryFailed, err)
		}
		return
	}
	resp, err := process.Send(record, process.Request{
		Type:      "deliver",
		SessionID: id,
		Text:      text,
		From:      "web",
		Mode:      string(mode),
		ID:        msgID,
	})
	if err != nil {
		switch {
		case errors.Is(err, process.ErrNotOnline):
			s.writeDeliverError(w, id, http.StatusConflict, codeHostChanged, err)
		case errors.Is(err, process.ErrQueueFull):
			s.writeDeliverError(w, id, http.StatusTooManyRequests, codeQueueFull, err)
		case err.Error() == "delivery failed: invalid_request":
			// Send does not type this receiver error; the design matches its text.
			s.writeDeliverError(w, id, http.StatusBadRequest, codeInvalidRequest, err)
		default:
			s.writeDeliverError(w, id, http.StatusBadGateway, codeDeliveryFailed, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, deliverResponse{Queued: resp.Queued, Steered: resp.Steered, MessageID: msgID})
}

// writeDeliverError answers a failed delivery and logs it with the session id.
// 5xx responses are logged by writeError itself; 4xx ones are logged here so no
// delivery failure is missing from the server log.
func (s *Server) writeDeliverError(w http.ResponseWriter, id string, status int, code string, err error) {
	if status < 500 {
		s.log.Warn("web: message delivery failed", "session", id, "status", status, "code", code, "error", err)
	}
	s.writeError(w, status, code, err)
}

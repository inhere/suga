package process

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const MaxQueue = 8

type Record struct {
	PID       int    `json:"pid"`
	SessionID string `json:"session_id"`
	// Name is the session's short name ("<workspace directory>-k7"), the address
	// `suga send --session <name>` accepts; empty in records of older versions,
	// which stored the first message as the name.
	Name      string    `json:"name"`
	CWD       string    `json:"cwd"`
	Kind      string    `json:"kind"`
	Socket    string    `json:"socket"`
	StartedAt time.Time `json:"started_at"`
	// ProcStart is the OS start time of PID; it tells a reused PID apart from this process.
	ProcStart string `json:"proc_start,omitempty"`
	Host      string `json:"host"`
	State     string `json:"state"`
	// Features lists what this process accepts beyond plain text (FeatureImages
	// for `suga send --image`). A record written by an older version has no
	// field, and an older receiver would silently drop an images request, so a
	// sender checks the feature before it sends anything (design send --image D2).
	Features []string `json:"features,omitempty"`
	// Slot is the registry slot of this record inside its process: 0 (omitted, the
	// only value older versions know) for the first session, n>=1 for the other
	// sessions one process hosts. The record file name carries the same number
	// (<pid>.json, <pid>.<n>.json) and a scan skips a record whose two disagree.
	Slot int `json:"slot,omitempty"`
}

// FeatureImages is the Record.Features entry of a process that accepts
// Request.Images (`suga send --image`).
const FeatureImages = "images"

// FeatureHops is the Record.Features entry of a process whose chat understands
// Request.Hops: it holds a message that arrived at the automatic-reply limit
// instead of starting a turn. A record without it belongs to an older version,
// which ignores the field and starts a turn every time (design session_message
// "兼容").
const FeatureHops = "hops"

// SessionFromPrefix starts Request.From of a message one suga session sends to
// another ("session:<full session ID>"): the receiver shows it as a message of a
// peer session, not as a person's instruction.
const SessionFromPrefix = "session:"

// HasFeature reports whether the record declares feature in its Features.
func (r Record) HasFeature(feature string) bool {
	for _, have := range r.Features {
		if have == feature {
			return true
		}
	}
	return false
}

// Delivery modes of a Request (Request.Mode).
const (
	// ModeFollowUp queues the message for the turn after the one running right
	// now; a client that sends no mode at all asks for this.
	ModeFollowUp = "follow_up"
	// ModeSteer asks the server to insert the message into the turn running right
	// now, and to queue it for the next turn when there is none (design
	// "send：--steer").
	ModeSteer = "steer"
)

// ImageRef names one image `suga send --image` delivers: the sender writes the
// file into the target session's images directory and the request carries the
// reference only (the request body stays far below the 1 MiB limit, design D1).
// The receiver checks the file and its sha256 before the picture enters the
// message.
type ImageRef struct {
	// Ref is the part reference below the session directory, images/<sha256>.<ext>.
	Ref       string `json:"ref"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"media_type,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
}

// States of one message in its receiving process (Response.State and the status
// query; design session-message-delivery D2/D3).
const (
	// StateQueued is a message waiting for the next turn of the receiver.
	StateQueued = "queued"
	// StateSteered is a message inserted into the turn running right now.
	StateSteered = "steered"
	// StateProcessed is a message whose turn completed: it ran exactly once.
	StateProcessed = "processed"
	// StateFailed is a message whose turn failed or was cancelled: it did not run
	// and is not retried automatically (design D2).
	StateFailed = "failed"
	// StateHeld is a message a failed turn moved to the person's next turn.
	StateHeld = "held"
	// StateDiscarded is a message the receiver dropped at exit: it never ran.
	StateDiscarded = "discarded"
)

// TypeStatus is the Request.Type that asks for the state of one message ID
// (`session_message action=status`, design session-message-delivery D3).
const TypeStatus = "status"

// Request is one message or one status query a sender hands to a receiver.
type Request struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id,omitempty"`
	Text      string `json:"text,omitempty"`
	From      string `json:"from,omitempty"`
	// FromName is the short name of the sender when From names a session
	// ("session:<id>"): the receiver shows it instead of the raw id. An older
	// server ignores the field.
	FromName string `json:"from_name,omitempty"`
	// Hops is how many automatic replies this message is away from the person who
	// started the exchange: 0 for a message typed at a keyboard or sent by `suga
	// send` on the command line, h+1 for a message a session sent during a turn
	// that a hops-h message started (design session_message D3). An older server
	// ignores it; its Record.Features then lacks FeatureHops.
	Hops int `json:"hops,omitempty"`
	// Wait asks the server to keep the connection open after a "queued"/"steered" acknowledgement and
	// send a second Response once the message is delivered or starts a turn (OK) or is discarded (Error).
	Wait bool `json:"wait,omitempty"`
	// Mode is how the message is delivered: ModeSteer inserts it into the turn running
	// right now, anything else (an absent field included, the shape every older
	// client sends) queues it for the next turn.
	Mode string `json:"mode,omitempty"`
	// Images are the pictures delivered with the text, as references only. An
	// older server ignores the unknown field, which the sender's feature check
	// prevents (Record.Features).
	Images []ImageRef `json:"images,omitempty"`
	// ID is the sender's message ID: a message whose ID the receiver already took
	// is not queued a second time, and the ID names the message in a receipt and in
	// a status query (design session-message-delivery D2). An older server ignores
	// the unknown field, so the message is delivered as before.
	ID string `json:"id,omitempty"`
	// WaitProcessed asks for the receipt of the message's terminal state (processed,
	// failed, held or discarded) instead of the one Wait reports, which is sent when
	// the message starts a turn (design D4: the semantics of Wait do not change).
	WaitProcessed bool `json:"wait_processed,omitempty"`
}

type Response struct {
	OK bool `json:"ok"`
	// Queued and Steered are the acknowledgement of an accepted message: it waits
	// for the next turn, or it went into the turn running right now (an older
	// server never sets Steered).
	Queued  bool   `json:"queued,omitempty"`
	Steered bool   `json:"steered,omitempty"`
	Error   string `json:"error,omitempty"`
	// Warning reports something the receiver did to accept the message that the
	// sender should show (the model cannot see images, so they became a note).
	Warning string `json:"warning,omitempty"`
	// MessageID echoes Request.ID, and State says what happened to that message:
	// queued or steered in the first answer, processed, failed, held or discarded in
	// the second. Both stay empty for a request that names no ID, so the answers of
	// an older client are byte-identical to the ones this version always sent.
	MessageID string `json:"message_id,omitempty"`
	State     string `json:"state,omitempty"`
	// PID and SessionID answer a ping: the identity of the answering process.
	PID       int    `json:"pid,omitempty"`
	SessionID string `json:"session_id,omitempty"`
}

// Delivery is the acknowledgement of one accepted message: exactly one of Queued
// (it waits for its own turn, the default) and Steered (it went into the turn
// running right now) is set. A sender may wait on both.
type Delivery struct {
	Queued  bool
	Steered bool
	// Warning is what the receiver did to accept the message that the sender
	// should show (an empty one says nothing).
	Warning string
}

// DeliverFunc hands one message to the process the server belongs to. mode is the
// Request.Mode of the sender (ModeFollowUp when it sent none).
type DeliverFunc func(mode, text, from string) (Delivery, error)

// DeliverImagesFunc is a DeliverWaitFunc that also receives the request's
// FromName, Hops and images (Record.Features carrying FeatureImages /
// FeatureHops). A server started without one answers images requests with
// "images_unsupported", so an old receiver never takes the text and drops the
// pictures.
type DeliverImagesFunc func(mode, text, from, fromName string, hops int, images []ImageRef) (Delivery, <-chan error, error)

// DeliverRequest is one incoming request as a receiver that knows message IDs sees
// it: the fields of Request a chat reads, including the sender's ID and which
// receipt it asked for (design session-message-delivery D1).
type DeliverRequest struct {
	Mode, Text, From, FromName string
	Hops                       int
	Images                     []ImageRef
	// ID and WaitProcessed decide which receipt the receiver sends: the ID is
	// recorded in the state table, and WaitProcessed defers the receipt to the end
	// of the message's turn.
	ID            string
	WaitProcessed bool
}

// DeliverMessageFunc is what a receiver that knows message IDs registers: it takes
// the whole DeliverRequest and reports the final fate of an accepted message on the
// settled channel (nil processed, ErrFailed, ErrHeld, ErrDiscarded).
type DeliverMessageFunc func(req DeliverRequest) (Delivery, <-chan error, error)

// StatusFunc answers Request.Type == TypeStatus: the state of one message ID in
// this process, ok=false for an ID it never saw (a restart, or a message of
// another process; design session-message-delivery D3).
type StatusFunc func(id string) (state string, ok bool)

// DeliverWaitFunc is a DeliverFunc that can also report the final fate of an accepted message:
// settled (may be nil) yields nil once the message is delivered or starts a turn (OK), or an
// error if it is discarded before it ran.
type DeliverWaitFunc func(mode, text, from string) (Delivery, <-chan error, error)

// Error codes of the final Response sent to a waiting sender whose message was not run.
const (
	codeDiscarded     = "discarded"
	codeSessionClosed = "session_closed"
)

// ErrSessionClosed is returned by a deliver func that no longer accepts messages (chat is exiting).
var ErrSessionClosed = errors.New("session is closing")

// ErrDiscarded is the error a deliver func reports on a settled channel for a message dropped at exit.
var ErrDiscarded = errors.New("message discarded before it ran")

// ErrFailed is the error a deliver func reports on a settled channel for a message
// whose turn failed or was cancelled: it did not run and is not retried (design
// session-message-delivery D2).
var ErrFailed = errors.New("the turn carrying the message failed")

// ErrHeld is the error a deliver func reports on a settled channel for a message a
// failed turn moved to the person's next turn (StateHeld): it runs there once the
// person writes, never on its own.
var ErrHeld = errors.New("message held for the person's next turn")

// codeUnknownMessage is the status answer of a receiver that never saw the ID.
const codeUnknownMessage = "unknown_message"

// ErrUnknownMessage is what Status reports for an ID the receiving process does
// not know: the message belongs to another process, or its chat restarted.
var ErrUnknownMessage = errors.New("message ID unknown to the receiving process")

type Server struct {
	root     string
	mu       sync.RWMutex
	record   Record
	listener net.Listener
	done     chan struct{}
	closing  chan struct{} // closed by Close so connections waiting on a queued message end promptly
	closeOne sync.Once
	// messages and status belong to a receiver that knows message IDs
	// (StartMessages); both are set before serve starts and never change after.
	messages DeliverMessageFunc
	status   StatusFunc
	// takeover answers TypeTakeover requests (SetTakeover, takeover.go); guarded by mu.
	takeover TakeoverFunc
}

func Start(root, sessionID, name, cwd string, deliver DeliverFunc) (*Server, error) {
	return StartWait(root, sessionID, name, cwd, func(mode, text, from string) (Delivery, <-chan error, error) {
		delivery, err := deliver(mode, text, from)
		return delivery, nil, err
	})
}

// StartFeatures is Start with the Record.Features the process declares: the
// features a sender checks before it relies on them (FeatureImages).
func StartFeatures(root, sessionID, name, cwd string, features []string, deliver DeliverFunc) (*Server, error) {
	return StartWith(root, StartOptions{SessionID: sessionID, Name: name, Cwd: cwd, Features: features, Deliver: func(mode, text, from string) (Delivery, <-chan error, error) {
		delivery, err := deliver(mode, text, from)
		return delivery, nil, err
	}})
}

// StartMessages is the receiver of a process that knows message IDs: deliver takes
// the whole DeliverRequest (so the ID and the receipt choice reach the chat) and
// status answers Request.Type == TypeStatus for this process (design
// session-message-delivery D1/D3).
func StartMessages(root, sessionID, name, cwd string, features []string, deliver DeliverMessageFunc, status StatusFunc) (*Server, error) {
	return StartWith(root, StartOptions{SessionID: sessionID, Name: name, Cwd: cwd, Features: features, Messages: deliver, Status: status})
}

// StartWaitImages is StartWait with the Record.Features the process declares and a
// deliver func that also takes the request's images (`suga send --image`).
func StartWaitImages(root, sessionID, name, cwd string, features []string, deliver DeliverImagesFunc) (*Server, error) {
	return StartWith(root, StartOptions{SessionID: sessionID, Name: name, Cwd: cwd, Features: features, DeliverImages: deliver})
}

func StartWait(root, sessionID, name, cwd string, deliver DeliverWaitFunc) (*Server, error) {
	return StartWith(root, StartOptions{SessionID: sessionID, Name: name, Cwd: cwd, Deliver: deliver})
}

// StartOptions is everything StartWith registers one session with. Every Start*
// function fills the same fields (Kind "chat", Slot 0) and calls StartWith.
type StartOptions struct {
	// SessionID is required; Name, Cwd and Features go into the Record as given.
	SessionID string
	Name      string
	Cwd       string
	// Kind is the Record.Kind of the registration ("chat", "acp", "web"); empty
	// means KindChat.
	Kind string
	// Slot is the registry slot of the registration: 0 for a chat, otherwise a
	// number AllocSlot returned. StartWith marks it held in the process slot
	// table and Server.Close returns it.
	Slot int
	// Features is the Record.Features the process declares.
	Features []string
	// The receiver of a request, exactly one of the four is normally set, and the
	// most capable one wins: Messages (knows message IDs and receipts, with Status
	// answering TypeStatus), DeliverImages (also takes pictures), Deliver (text
	// only, may report the final fate of the message). With none of them the
	// server answers every delivery with "delivery_unavailable".
	Deliver       DeliverWaitFunc
	DeliverImages DeliverImagesFunc
	Messages      DeliverMessageFunc
	Status        StatusFunc
}

// StartWith registers one session in the slot opts.Slot: the record declares
// the features, and Messages, DeliverImages or Deliver handles a request. It
// removes only the socket of its own slot, so the other slots of the process
// keep serving.
func StartWith(root string, opts StartOptions) (*Server, error) {
	sessionID, name, cwd, features := opts.SessionID, opts.Name, opts.Cwd, opts.Features
	deliver, deliverImages, messages, status := opts.Deliver, opts.DeliverImages, opts.Messages, opts.Status
	slot := opts.Slot
	if slot < 0 {
		return nil, fmt.Errorf("process registration slot must not be negative")
	}
	kind := opts.Kind
	if kind == "" {
		kind = KindChat
	}
	if strings.TrimSpace(root) == "" || strings.TrimSpace(sessionID) == "" {
		return nil, fmt.Errorf("process registration requires root and session ID")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	// Restrict the directory to the current user (0700 on Unix, a protected DACL on Windows).
	if err := secureDir(root); err != nil {
		return nil, fmt.Errorf("secure %s: %w", root, err)
	}
	pid := os.Getpid()
	socket, err := sessionSocketPath(root, pid, slot)
	if err != nil {
		return nil, err
	}
	procStart := processStartID(pid)
	recordPath := filepath.Join(root, recordFileName(pid, slot))
	if data, err := os.ReadFile(recordPath); err == nil {
		var existing Record
		// Same PID and same start time is this very process; a different start time
		// is a crashed earlier owner of a now-reused PID.
		if json.Unmarshal(data, &existing) == nil && existing.PID == pid && existing.Host != "" && (procStart == "" || existing.ProcStart == procStart) {
			return nil, fmt.Errorf("this process already owns a chat registration")
		}
		_ = os.Remove(recordPath)
	}
	// The socket of our own PID and slot can only be left behind by a dead owner
	// (or one that died between listening and registering), so it is always safe to
	// remove here; the sockets of the other slots are not touched.
	_ = os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return nil, fmt.Errorf("listen on local session socket: %w", err)
	}
	_ = os.Chmod(socket, 0o600)
	host, _ := os.Hostname()
	record := Record{PID: pid, SessionID: sessionID, Name: name, CWD: cwd, Kind: kind, Slot: slot, Socket: socket, StartedAt: time.Now().UTC(), ProcStart: procStart, Host: host, State: "idle", Features: features}
	// The slot is held from here on; a failure below gives it back only when this
	// call took it (an AllocSlot caller returns its own reservation).
	tookSlot := markSlot(slot)
	server := &Server{root: root, record: record, listener: listener, done: make(chan struct{}), closing: make(chan struct{}), messages: messages, status: status}
	if err := server.writeRecord(); err != nil {
		_ = listener.Close()
		_ = os.Remove(socket)
		if tookSlot {
			ReleaseSlot(slot)
		}
		return nil, err
	}
	go server.serve(deliver, deliverImages)
	return server, nil
}

func (s *Server) Record() Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.record
}

func (s *Server) SetBusy(busy bool) error {
	s.mu.Lock()
	if busy {
		s.record.State = "busy"
	} else {
		s.record.State = "idle"
	}
	s.mu.Unlock()
	return s.persistRecord()
}

func (s *Server) persistRecord() error {
	copy := s.Record()
	data, err := json.Marshal(copy)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.root, recordTmpName(copy.PID, copy.Slot))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.root, recordFileName(copy.PID, copy.Slot)))
}

func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	s.closeOne.Do(func() { close(s.closing) })
	err := s.listener.Close()
	<-s.done
	// Only this slot's record and socket: the other slots of the process stay.
	removeOwnFile(filepath.Join(s.root, recordFileName(s.record.PID, s.record.Slot)))
	removeOwnFile(s.record.Socket)
	ReleaseSlot(s.record.Slot)
	return err
}

func (s *Server) writeRecord() error {
	data, err := json.Marshal(s.record)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.root, recordTmpName(s.record.PID, s.record.Slot))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.root, recordFileName(s.record.PID, s.record.Slot)))
}

func (s *Server) serve(deliver DeliverWaitFunc, deliverImages DeliverImagesFunc) {
	defer close(s.done)
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn, deliver, deliverImages)
	}
}

func (s *Server) handle(conn net.Conn, deliver DeliverWaitFunc, deliverImages DeliverImagesFunc) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	var request Request
	if err := json.NewDecoder(bufio.NewReader(io.LimitReader(conn, 1<<20))).Decode(&request); err != nil {
		_ = json.NewEncoder(conn).Encode(Response{Error: "invalid_request"})
		return
	}
	if request.Type == "ping" {
		// pid and session let a prober tell this process from a reused PID.
		rec := s.Record()
		_ = json.NewEncoder(conn).Encode(Response{OK: true, PID: rec.PID, SessionID: rec.SessionID})
		return
	}
	if request.Type == TypeStatus {
		s.handleStatus(conn, request)
		return
	}
	if request.Type == TypeTakeover {
		_ = json.NewEncoder(conn).Encode(s.handleTakeover(request))
		return
	}
	if request.Type != "deliver" || request.SessionID != s.Record().SessionID || strings.TrimSpace(request.Text) == "" {
		_ = json.NewEncoder(conn).Encode(Response{Error: "invalid_request"})
		return
	}
	if deliver == nil && deliverImages == nil && s.messages == nil {
		_ = json.NewEncoder(conn).Encode(Response{Error: "delivery_unavailable"})
		return
	}
	// Images need a receiver that knows them: answering with an error instead of
	// taking the text is what keeps a picture from being dropped silently.
	if len(request.Images) > 0 && deliverImages == nil && s.messages == nil {
		_ = json.NewEncoder(conn).Encode(Response{Error: codeImagesUnsupported})
		return
	}
	// An absent mode is the follow-up behaviour every client that predates the
	// field asks for.
	mode := request.Mode
	if mode == "" {
		mode = ModeFollowUp
	}
	// A receiver that knows message IDs takes the whole request; the older
	// endpoints are adapted, so a chat that registers them behaves as before.
	deliverMessage := s.messages
	switch {
	case deliverMessage != nil:
	case deliverImages != nil:
		deliverMessage = func(req DeliverRequest) (Delivery, <-chan error, error) {
			return deliverImages(req.Mode, req.Text, req.From, req.FromName, req.Hops, req.Images)
		}
	default:
		deliverMessage = func(req DeliverRequest) (Delivery, <-chan error, error) {
			return deliver(req.Mode, req.Text, req.From)
		}
	}
	delivery, settled, err := deliverMessage(DeliverRequest{
		Mode: mode, Text: request.Text, From: request.From, FromName: request.FromName,
		Hops: request.Hops, Images: request.Images, ID: request.ID, WaitProcessed: request.WaitProcessed,
	})
	if err != nil {
		code := "delivery_failed"
		if errors.Is(err, ErrImageRejected) {
			code = codeImageRejected
		} else if errors.Is(err, ErrQueueFull) {
			code = "queue_full"
		} else if errors.Is(err, ErrSessionClosed) {
			code = codeSessionClosed
		}
		_ = json.NewEncoder(conn).Encode(Response{Error: code, MessageID: request.ID})
		return
	}
	encoder := json.NewEncoder(conn)
	ack := Response{OK: true, Queued: delivery.Queued, Steered: delivery.Steered, Warning: delivery.Warning}
	if request.ID != "" {
		// Only a request that names an ID gets the new fields: an older client reads
		// exactly the answer it always got (design D4). A message that starts a turn
		// at once (an idle chat, neither queued nor steered) has no state yet: its
		// receipt carries the terminal one.
		ack.MessageID = request.ID
		switch {
		case delivery.Steered:
			ack.State = StateSteered
		case delivery.Queued:
			ack.State = StateQueued
		}
	}
	_ = encoder.Encode(ack)
	// A --wait sender waits for a message the server took into its queue or into the
	// running turn; a --wait-processed sender waits for the terminal state of every
	// message whose fate the receiver can still report (design D4).
	if (!request.Wait && !request.WaitProcessed) || settled == nil ||
		(!delivery.Queued && !delivery.Steered && !request.WaitProcessed) {
		return
	}
	// Two-phase reply: the sender already has the "queued"/"steered" ack; keep the connection open (no
	// deadline, the wait is as long as the current turn) and report the message's fate.
	_ = conn.SetDeadline(time.Time{})
	// A receipt that cannot be written (the sender went away) is not swallowed
	// (GR109): the message's fate is final either way, the log is the trace of it.
	var receiptErr error
	select {
	case err := <-settled:
		receiptErr = encoder.Encode(receipt(request, ack, err))
	case <-s.closing:
		receiptErr = encoder.Encode(Response{Queued: delivery.Queued, Steered: delivery.Steered, Error: codeSessionClosed, MessageID: request.ID})
	}
	if receiptErr != nil {
		slog.Warn("session socket: delivery receipt not sent", "message_id", request.ID, "err", receiptErr)
	}
}

// receipt is the second answer of a waiting sender. A --wait sender gets exactly the
// answer it always got (the ack, or "discarded"/"session_closed") so its exit codes
// do not change; a --wait-processed sender gets the message's terminal state
// (design session-message-delivery D4).
func receipt(request Request, ack Response, settledErr error) Response {
	if !request.WaitProcessed {
		if settledErr == nil {
			return ack
		}
		return Response{Queued: ack.Queued, Steered: ack.Steered, Error: codeDiscarded, MessageID: request.ID}
	}
	resp := Response{Queued: ack.Queued, Steered: ack.Steered, Warning: ack.Warning, MessageID: request.ID}
	switch {
	case settledErr == nil:
		resp.OK, resp.State = true, StateProcessed
	case errors.Is(settledErr, ErrHeld):
		// The failed turn moved the message to the person's next turn: accepted, not run.
		resp.OK, resp.State = true, StateHeld
	case errors.Is(settledErr, ErrDiscarded):
		resp.State, resp.Error = StateDiscarded, codeDiscarded
	default:
		resp.State, resp.Error = StateFailed, StateFailed
	}
	return resp
}

// handleStatus answers one status query: the state of a message ID in this process.
// An ID it never saw (a restart, or another process's message) is reported as an
// error, so the caller can say "unknown" instead of guessing.
func (s *Server) handleStatus(conn net.Conn, request Request) {
	if request.SessionID != s.Record().SessionID || strings.TrimSpace(request.ID) == "" {
		_ = json.NewEncoder(conn).Encode(Response{Error: "invalid_request"})
		return
	}
	state, ok := "", false
	if s.status != nil {
		state, ok = s.status(request.ID)
	}
	if !ok {
		_ = json.NewEncoder(conn).Encode(Response{Error: codeUnknownMessage, MessageID: request.ID})
		return
	}
	_ = json.NewEncoder(conn).Encode(Response{OK: true, MessageID: request.ID, State: state})
}

// codeImagesUnsupported is the response of a server that does not know
// Request.Images at all (it ignores the unknown field of a Request otherwise):
// the sender learns that nothing was taken.
const codeImagesUnsupported = "images_unsupported"

// ErrImagesUnsupported is what Send returns when the receiving process cannot
// take the request's images (an older version): nothing was delivered.
var ErrImagesUnsupported = errors.New("receiving process does not support images")

// ErrImageRejected is what a receiver reports when it refuses the images of a
// request (a missing file, a sha256 that does not match what the sender named):
// the whole message is refused, nothing is delivered.
var ErrImageRejected = errors.New("delivered image rejected")

// codeImageRejected is the response code of a receiver that refused the images of
// a request; a sender turns it back into ErrImageRejected.
const codeImageRejected = "image_rejected"

// ErrQueueFull reports a full delivery queue (of the running turn's steers, or of
// the messages waiting for the next turn): the sender is told to try again later
// instead of queueing without bound.
var ErrQueueFull = errors.New("delivery queue is full")

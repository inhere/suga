package host

import (
	"errors"
	"fmt"
	"strings"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
)

// The receiving side of the session socket: `suga send` and the messages of other
// sessions arrive here (design session_message, session-message-delivery). A
// message that would be the automatic-reply number tools.session_message.max_hops
// starts no turn: the session keeps it and hands it to the next turn the person
// starts, so two sessions cannot answer each other without end.

// Deliver is this session's delivery endpoint
// (personalprocess.DeliverMessageFunc): a "steer" request goes into the turn
// running right now when there is one and is queued for the next turn otherwise
// (the session is idle, the turn is already closing, or steering is off); every
// other mode queues the message, which is what every client that predates
// Request.Mode asks for.
func (s *Session) Deliver(req personalprocess.DeliverRequest) (personalprocess.Delivery, <-chan error, error) {
	if s.isSealed() {
		return personalprocess.Delivery{}, nil, personalprocess.ErrSessionClosed
	}
	mode, text, from, fromName, hops, refs := req.Mode, req.Text, req.From, req.FromName, req.Hops, req.Images
	// The pictures of `suga send --image` are checked before anything is queued: a
	// reference whose file is gone or whose bytes changed refuses the whole message
	// (design send --image).
	images, err := VerifyDeliveryImages(s.runner.SessionsDir(), s.id, refs)
	if err != nil {
		return personalprocess.Delivery{}, nil, err
	}
	warning := s.deliveryWarning(len(images))
	// A session message that has used up the automatic replies is held for the
	// person's next turn instead of starting one (design session_message D3).
	if ShouldHoldSessionMessage(from, hops) {
		if req.ID != "" {
			if state, dupSettled, dup := s.inbox.DeliveryDuplicate(req.ID, req.WaitProcessed); dup {
				return personalprocess.Delivery{Queued: state == personalprocess.StateQueued || state == personalprocess.StateHeld, Warning: warning}, dupSettled, nil
			}
		}
		s.HoldSessionMessageWithID(DeliveryLineFor(text, from, fromName), req.ID)
		if req.ID != "" {
			// The message is taken and waits for the person: a status query says held
			// (design session-message-delivery D3).
			s.inbox.RecordDeliveryState(req.ID, personalprocess.StateHeld)
		}
		s.notice(Notice{Kind: NoticeSessionQueued, Args: map[string]any{"from_name": fromName, "hops": hops}})
		return personalprocess.Delivery{Queued: true, Warning: warning}, nil, nil
	}
	// A session message is never inserted into the running turn: that turn keeps
	// its own hop depth, so a steered reply would let two sessions answer each
	// other inside one long turn without the limit above ever seeing it. It waits
	// for a turn of its own instead, which carries the message's hops.
	if mode == personalprocess.ModeSteer && strings.HasPrefix(from, personalprocess.SessionFromPrefix) {
		mode = personalprocess.ModeFollowUp
	}
	if mode == personalprocess.ModeSteer {
		s.steerDeliverMu.Lock()
		if req.ID != "" {
			// A message ID this process already took is not inserted a second time:
			// the duplicate reads the first copy's state and gets a wait channel when
			// it asked for the processed receipt.
			if state, dupSettled, dup := s.inbox.DeliveryDuplicate(req.ID, req.WaitProcessed); dup {
				s.steerDeliverMu.Unlock()
				return personalprocess.Delivery{
					Steered: state == personalprocess.StateSteered,
					Queued:  state == personalprocess.StateQueued || state == personalprocess.StateHeld,
					Warning: warning,
				}, dupSettled, nil
			}
		}
		settled := make(chan error, 1)
		accepted, err := s.insertSendSteer(req.ID, DeliveryLineFor(text, from, fromName), from, images, settled)
		if errors.Is(err, personal.ErrSteerQueueFull) {
			s.steerDeliverMu.Unlock()
			// The session socket answers queue_full only for its own ErrQueueFull:
			// a full steering inbox is the same refusal to the sender.
			return personalprocess.Delivery{}, nil, fmt.Errorf("%w: %w", personalprocess.ErrQueueFull, err)
		}
		if err != nil {
			s.steerDeliverMu.Unlock()
			return personalprocess.Delivery{}, nil, err
		}
		if accepted {
			s.steerDeliverMu.Unlock()
			return personalprocess.Delivery{Steered: true, Warning: warning}, settled, nil
		}
		// No turn to insert into (or it is already ending): queue for the next
		// turn, still under the ID lock so a racing duplicate cannot take both
		// paths.
		_, queuedSettled, err := s.EnqueueDelivery(req.ID, req.WaitProcessed, text, from, fromName, hops, images)
		s.steerDeliverMu.Unlock()
		if err != nil {
			return personalprocess.Delivery{}, nil, err
		}
		return personalprocess.Delivery{Queued: true, Warning: warning}, queuedSettled, nil
	}
	queued, settled, err := s.EnqueueDelivery(req.ID, req.WaitProcessed, text, from, fromName, hops, images)
	if err != nil {
		return personalprocess.Delivery{}, nil, err
	}
	if mode == personalprocess.ModeSteer {
		// From the sender's point of view the message was not inserted into the
		// running turn, so it waits for a turn of its own - whether the session was
		// idle (the message starts that turn at once) or busy (it queues behind the
		// running one). Design "send：--steer" answers that case with "queued".
		return personalprocess.Delivery{Queued: true, Warning: warning}, settled, nil
	}
	return personalprocess.Delivery{Queued: queued, Warning: warning}, settled, nil
}

// EnqueueDelivery is what every delivery entry point runs: it labels the message,
// dedupes it by ID and queues it (Inbox.Enqueue).
func (s *Session) EnqueueDelivery(id string, waitProcessed bool, text, from, fromName string, hops int, images []agentcore.ImagePart) (bool, <-chan error, error) {
	if s.isSealed() {
		return false, nil, personalprocess.ErrSessionClosed
	}
	if strings.TrimSpace(text) == "" {
		return false, nil, fmt.Errorf("delivery text is empty")
	}
	settled := make(chan error, 1)
	// A message of another session names the peer and its full ID, so the model
	// reads it as a request or report of a companion, not as the person's own
	// instruction (design session_message "来源标记").
	line := DeliveryLineFor(text, from, fromName)
	return s.inbox.Enqueue(Queued{Line: line, From: from, Injected: true, Settled: settled, Images: images, FromName: fromName, Hops: hops, ID: id, DeferSettle: waitProcessed})
}

// deliveryWarning tells a sender what the first-phase rule of image input does to
// the pictures of a model without vision: the message still carries them, and the
// provider layer replaces each with a text note (pkg/agentcore/llm/images.go).
func (s *Session) deliveryWarning(images int) string {
	if images == 0 {
		return ""
	}
	if hooks, ok := s.frontend.(DeliveryHooks); ok {
		return hooks.DeliveryWarning(images)
	}
	return ""
}

// insertSendSteer hands one `suga send --steer` message to the turn running right
// now. accepted=false means there is no turn to insert into; the caller queues the
// message for the next turn instead, and the turn must not see it at all (it would
// run it a second time). ErrSteerQueueFull is the full inbox (design D11): the
// message is neither inserted nor queued.
func (s *Session) insertSendSteer(reqID, line, from string, images []agentcore.ImagePart, settled chan error) (bool, error) {
	if s.isSealed() {
		return false, personalprocess.ErrSessionClosed
	}
	turn := s.CurrentTurn()
	if turn == nil {
		return false, nil
	}
	// The message carries the label every delivery gets ("[来自 x] "), and the
	// model sees exactly that text (design "send：--steer"); the source names the
	// sender, so the chat shows it back with the same label. The pictures of the
	// delivery ride with it.
	var id string
	accepted, err := turn.steerFrom(func(newID string) personal.Steer {
		id = newID
		return personal.Steer{ID: newID, Text: line, Source: "send:" + SafeSender(from), Images: images}
	})
	if err != nil {
		// The inbox is full (design D11): the person sees why nothing appeared, and
		// the sender is answered queue_full instead of the message being queued.
		s.notice(Notice{Kind: NoticeSteerFull})
		return false, err
	}
	if !accepted {
		// The turn is already ending (its inbox closed): the message waits for the
		// next turn like any other delivery.
		return false, nil
	}
	s.rememberSendSteer(id, reqID, settled)
	if reqID != "" {
		// The sender's own ID names the message for status queries and retries; the
		// synthetic steer ID above stays the key of the turn's delivery receipt.
		s.inbox.RecordDeliveryState(reqID, personalprocess.StateSteered)
	}
	return true, nil
}

// NextSendSteerID names one message inserted by `suga send --steer`, so the trace
// tells it apart from the ones typed here. The session socket answers one request
// per goroutine, so two of them may ask at once.
func (s *Session) NextSendSteerID() string {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.sendSeq++
	return fmt.Sprintf("s%d", s.sendSeq)
}

// RememberSendSteer keeps the channel of a waiting sender until the message's fate
// is known; without a waiting sender nothing reads it (buffered, never blocking).
func (s *Session) RememberSendSteer(id string, settled chan error) {
	s.rememberSendSteer(id, "", settled)
}

// rememberSendSteer is RememberSendSteer with the sender's own message ID, so
// its recorded state follows the steer's fate (Delivered/Discarded).
func (s *Session) rememberSendSteer(id, reqID string, settled chan error) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.sendSettled == nil {
		s.sendSettled = make(map[string]chan error)
	}
	s.sendSettled[id] = settled
	if reqID != "" {
		if s.sendReqIDs == nil {
			s.sendReqIDs = make(map[string]string)
		}
		s.sendReqIDs[id] = reqID
	}
}

// PendingSendSteers is how many inserted messages still wait for an outcome.
func (s *Session) PendingSendSteers() int {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	return len(s.sendSettled)
}

// SettleSendSteer reports the fate of one inserted message to the sender still
// waiting for it, and forgets the message. err is nil once it reached the model or
// runs as a turn of its own; a message whose fate was already reported is dropped
// (a turn cancelled after its delivery only reaches the trace, the known limit of
// design "--wait" 完成点).
func (s *Session) SettleSendSteer(id string, err error) {
	s.sendMu.Lock()
	settled, ok := s.sendSettled[id]
	reqID := s.sendReqIDs[id]
	delete(s.sendSettled, id)
	delete(s.sendReqIDs, id)
	s.sendMu.Unlock()
	s.recordSendSteerState(reqID, err)
	if !ok {
		return
	}
	select {
	case settled <- err:
	default:
	}
}

// recordSendSteerState moves the sender's recorded message ID to the terminal
// state of the steer it named, waking duplicates waiting on the same ID.
func (s *Session) recordSendSteerState(reqID string, err error) {
	if reqID == "" {
		return
	}
	state := personalprocess.StateProcessed
	switch {
	case err == nil:
	case errors.Is(err, personalprocess.ErrDiscarded):
		state = personalprocess.StateDiscarded
	case errors.Is(err, personalprocess.ErrHeld):
		state = personalprocess.StateHeld
	default:
		state = personalprocess.StateFailed
	}
	s.inbox.RecordDeliveryState(reqID, state)
}

// SettleSendSteers reports the fate of the messages a finished turn handed back,
// by id: nil when they now run as a turn of their own (the turn completed and did
// not deliver them), ErrDiscarded when the turn was cancelled or failed and they
// go back to the input line unrun (design D4). Ids of messages the session did not
// insert (a typed one), or already reported, are ignored.
func (s *Session) SettleSendSteers(ids []string, err error) {
	for _, id := range ids {
		s.SettleSendSteer(id, err)
	}
}

// DiscardPendingSendSteers fails every message still waiting for an outcome: the
// session is leaving, so the messages inserted into the last turn will not run.
// Their senders learn it here rather than from a dropped connection (design m1).
func (s *Session) DiscardPendingSendSteers() {
	s.sendMu.Lock()
	pending := make([]string, 0, len(s.sendSettled))
	for id := range s.sendSettled {
		pending = append(pending, id)
	}
	s.sendMu.Unlock()
	s.SettleSendSteers(pending, personalprocess.ErrDiscarded)
}

// heldSessionMessage is one session message held for the person's next turn:
// the line the model reads and the sender's message ID kept together.
type heldSessionMessage struct {
	line string
	id   string
}

// HoldSessionMessage keeps one session message for the next turn the person
// starts.
func (s *Session) HoldSessionMessage(line string) { s.HoldSessionMessageWithID(line, "") }

// HoldSessionMessageWithID keeps one session message with its sender's message
// ID for the next turn the person starts. Deliveries arrive from several socket
// goroutines, so the queue is guarded.
func (s *Session) HoldSessionMessageWithID(line, id string) {
	s.sessionMu.Lock()
	s.sessionHeld = append(s.sessionHeld, heldSessionMessage{line: line, id: id})
	s.sessionMu.Unlock()
	s.emitState()
}

// takeHeldSessionMessages hands the held messages to the turn about to run and
// clears them, line and ID together.
func (s *Session) takeHeldSessionMessages() []heldSessionMessage {
	s.sessionMu.Lock()
	held := s.sessionHeld
	s.sessionHeld = nil
	s.sessionMu.Unlock()
	if len(held) > 0 {
		s.emitState()
	}
	return held
}

// TakeHeldSessionMessages hands the held lines to the turn about to run, as the
// context that runs before the person's own line.
func (s *Session) TakeHeldSessionMessages() []string {
	held := s.takeHeldSessionMessages()
	lines := make([]string, len(held))
	for i, h := range held {
		lines[i] = h.line
	}
	return lines
}

// TakeHeldSessionMessageIDs hands over the IDs of the held messages the turn
// about to run carries and clears them with the held lines.
func (s *Session) TakeHeldSessionMessageIDs() []string {
	held := s.takeHeldSessionMessages()
	ids := make([]string, 0, len(held))
	for _, h := range held {
		if h.id != "" {
			ids = append(ids, h.id)
		}
	}
	return ids
}

// HeldSessionCount is how many session messages wait for the person's next turn
// (the exit warnings mention them).
func (s *Session) HeldSessionCount() int {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	return len(s.sessionHeld)
}

// ShouldHoldSessionMessage reports whether a delivery starts no turn: only a
// message another suga session sent can be held, and only once its hop depth
// reaches tools.session_message.max_hops (design session_message D3).
func ShouldHoldSessionMessage(from string, hops int) bool {
	if !strings.HasPrefix(from, personalprocess.SessionFromPrefix) {
		return false
	}
	return hops >= appconfig.SessionMessageMaxHops()
}

// DeliverSendSteer reports that a model request of the turn carried an inserted
// message (its "steer_delivered" event, design "--wait" 完成点 "送达模型"): a
// waiting `suga send --steer` sender is told the message reached the model. How
// the message is shown is the turn's own business.
func (s *Session) DeliverSendSteer(steerID string) {
	s.sendMu.Lock()
	settled, ok := s.sendSettled[steerID]
	reqID := s.sendReqIDs[steerID]
	delete(s.sendSettled, steerID)
	delete(s.sendReqIDs, steerID)
	s.sendMu.Unlock()
	s.recordSendSteerState(reqID, nil)
	if !ok {
		return
	}
	select {
	case settled <- nil:
	default:
	}
}

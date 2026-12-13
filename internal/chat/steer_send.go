package chat

import (
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
)

// The send side of steering (design "send：--steer"): `suga send --steer` asks
// this chat to insert its message into the turn running right now, the way a line
// typed at the keyboard during a turn is inserted. The delivery endpoint of the
// session socket is host.Session.Deliver; what it inserts is a personal.Steer
// with the source "send:<from>", so the message reaches the model as a user
// message of the running turn and the trace tells it apart from a typed one.
// Chat only owns the running turn the host hands the message to (Steer below).
//
// A sender that waits (`--wait`) gets a second response when the message reaches
// a model request or starts its own turn; when the message is handed back instead
// - the turn was cancelled or failed, or chat is leaving - the response is
// "discarded" and the CLI exits 3 (host.Session.SettleSendSteers).

var _ host.TurnSteerer = (*chatState)(nil)

// Steer inserts a message into the turn running right now (host.TurnSteerer):
// build names it, and is only called when there is a turn. accepted=false means
// there is no turn to insert into, or it is already ending (its inbox closed); the
// host then queues the message for the next turn instead.
func (s *chatState) Steer(build func(id string) personal.Steer) (bool, error) {
	turn := s.currentTurn()
	if turn == nil {
		return false, nil
	}
	return turn.insertFromElsewhere(build(s.sess.NextSendSteerID()))
}

// currentTurn is the turn of this chat whose read is open right now (nil: between
// turns, or chat.steering off, when nothing is read during a turn).
func (s *chatState) currentTurn() *turnInput {
	s.turnMu.Lock()
	defer s.turnMu.Unlock()
	return s.sendTurn
}

// setCurrentTurn publishes the turn whose read is open (startTurnInput).
func (s *chatState) setCurrentTurn(turn *turnInput) {
	s.turnMu.Lock()
	defer s.turnMu.Unlock()
	s.sendTurn = turn
}

// dropCurrentTurn forgets a turn whose read ended: nothing can be inserted into it
// any more (turnInput.end).
func (s *chatState) dropCurrentTurn(turn *turnInput) {
	s.turnMu.Lock()
	defer s.turnMu.Unlock()
	if s.sendTurn == turn {
		s.sendTurn = nil
	}
}

// deliveryWarning tells a sender what the first-phase rule of image input does to
// the pictures of a model without vision: the message still carries them, and the
// provider layer replaces each with a text note (pkg/agentcore/llm/images.go).
func (s *chatState) deliveryWarning(images int) string {
	if images == 0 || s.canSeeImages() {
		return ""
	}
	return s.tr().T("status.delivery.no_vision", map[string]any{"model": s.modelInfo.Ref(), "images": images})
}

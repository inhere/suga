package host

import "errors"

// ErrTurnRunning refuses a command that must not run while a turn does.
var ErrTurnRunning = errors.New("command is not available while a turn is running")

// guarded are the host commands that rewrite or fork the conversation and so must
// wait for the turn to end.
var guarded = map[string]struct{}{"undo": {}, "rewind": {}, "fork": {}, "bg": {}}

// Guard applies the "not during a turn" rule of the host commands undo, rewind,
// fork and bg: it returns ErrTurnRunning while a turn runs and nil otherwise
// (and for every other command).
func (s *Session) Guard(cmd string) error {
	if _, ok := guarded[cmd]; !ok {
		return nil
	}
	if s.inbox.Busy() {
		return ErrTurnRunning
	}
	return nil
}

package chat

// Raw terminal mode handling of the chat input source (raw, bracketed paste, win32-input-mode).

import (
	"fmt"
	"io"
	"os"
	"sync"
)

// win32InputModeWanted turns chat.win32_input_mode (auto|on|off) into the decision
// for one chat: auto asks for win32-input-mode in Windows Terminal only (WT_SESSION
// is what it sets for itself and for a ConPTY child), on everywhere, off nowhere.
func win32InputModeWanted(mode string) bool {
	switch mode {
	case "on":
		return true
	case "off":
		return false
	}
	return os.Getenv("WT_SESSION") != ""
}

// SetWin32InputMode decides whether the line editor asks the terminal for
// win32-input-mode records (chat.win32_input_mode, win32input.go): with them a
// Ctrl+Enter puts a newline into the input line instead of submitting it. Without
// a terminal there is nothing to ask.
func (s *chatInputSource) SetWin32InputMode(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.win32Input = on && s.terminal != nil
}

// PauseWin32Input stops win32-input-mode (DECSET 9001) while a child process owns
// the keyboard: a local command reads plain key bytes and knows nothing about the
// records. It is a no-op without the mode, and the read that still holds raw mode
// keeps its bracketed paste and its byte-level parser (which reads the bytes as the
// child would).
func (s *chatInputSource) PauseWin32Input() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.win32Input || s.win32Paused {
		return
	}
	s.win32Paused = true
	s.setWin32InputLocked(false)
}

// ResumeWin32Input turns win32-input-mode back on once the child process is done.
// Only a read that still holds raw mode gets the mode back at once: a read that
// starts later turns it on itself (enterRawLocked).
func (s *chatInputSource) ResumeWin32Input() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.win32Paused {
		return
	}
	s.win32Paused = false
	if s.restoreRaw != nil {
		s.setWin32InputLocked(true)
	}
}

// win32Records reports whether the read in progress gets win32-input-mode records
// instead of key bytes: the byte pump's guesses about a lone Esc, a pasted newline
// and Alt+Enter then do not apply, since a record carries the whole key.
func (s *chatInputSource) win32Records() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.win32On
}

// enterRaw switches the tty to raw mode for line editing (no-op if already raw, or while a turn
// is running, when the terminal must stay cooked).
func (s *chatInputSource) enterRaw() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enterRawLocked()
}

func (s *chatInputSource) enterRawLocked() error {
	if s.restoreRaw != nil || s.makeRaw == nil {
		return nil
	}
	if s.turnActive && !s.steering {
		// A turn without chat.steering must stay cooked so Ctrl-C becomes SIGINT;
		// with steering the turn reads raw input on purpose (SetTurnMode).
		return nil
	}
	restore, err := s.makeRaw()
	if err != nil {
		return fmt.Errorf("enable terminal input editing: %w", err)
	}
	s.restoreRaw = restore
	// A fresh raw mode: give the terminal the output flags the read this raw mode
	// is entered for needs (the reads of a turn are entered one by one, and each
	// of them sets its own state).
	s.outputProcessingForRawLocked()
	// Ask the terminal to bracket pastes for as long as a line is being edited
	// (SetBracketedPasteMode), so a pasted multi-line text reaches the editor as
	// one chunk with its newlines and does not submit at the first of them. A
	// terminal that does not support it is unaffected: the byte pump recognises
	// such a paste by the bytes that follow (input_pump.go).
	s.setBracketedPasteLocked(true)
	// With it, ask for win32-input-mode records where chat.win32_input_mode wants
	// them (Windows Terminal): the key the byte protocol cannot express - Ctrl+Enter
	// above all - only arrives that way (win32input.go). Both go off together with
	// the raw mode, so a turn and a child process get plain keys again.
	s.setWin32InputLocked(true)
	return nil
}

// outputProcessingForRawLocked sets the terminal's output flags for the raw input
// being held; it does nothing while the terminal is cooked, whose flags are the
// ones it started with. Only the read of a running turn (chat.steering) puts
// OPOST|ONLCR back: what is written to the terminal straight while that read holds
// raw mode - a hook or a tool holding the tty, the process log - is a "\n" line
// that has to start a line, and raw input cleared the flags (design N4). A read
// between turns (a prompt, the answer of a question) keeps them as raw input set
// them, the way v0.24.0 read a prompt: the line editor writes "\r\n" itself, and
// output processing would add another CR to it. Best effort - a terminal that
// cannot be adjusted still edits fine (termios_*.go).
//
// It is called wherever the raw mode or the read holding it changes: entering raw
// (enterRawLocked), a read being handed to another mode (request) and a turn
// starting on a read that is already raw (SetTurnMode).
func (s *chatInputSource) outputProcessingForRawLocked() {
	if s.restoreRaw == nil {
		return
	}
	if s.steering && s.inbox.Busy() {
		if s.restoreOutput != nil {
			_ = s.restoreOutput()
		}
		return
	}
	if s.clearOutput != nil {
		_ = s.clearOutput()
	}
}

// leaveRaw restores the original (cooked) tty state; idempotent and safe from any goroutine.
func (s *chatInputSource) leaveRaw() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leaveRawLocked()
}

func (s *chatInputSource) leaveRawLocked() error {
	if s.restoreRaw == nil {
		return nil
	}
	// The line is done (or the terminal goes back to cooked mode for a turn): the
	// terminal must not keep bracketing pastes, whose markers would otherwise
	// reach a cooked-mode line read as bytes (SetBracketedPasteMode).
	s.setBracketedPasteLocked(false)
	// The key records go with them (SetWin32InputMode): a cooked-mode line read, a
	// turn and a child process expect plain key bytes.
	s.setWin32InputLocked(false)
	err := s.restoreRaw()
	s.restoreRaw = nil
	return err
}

// setBracketedPasteLocked asks the terminal to bracket pastes (on) or to stop
// (off); without a terminal there is nothing to ask.
func (s *chatInputSource) setBracketedPasteLocked(on bool) {
	if s.terminal != nil {
		s.terminal.SetBracketedPasteMode(on)
	}
}

// setWin32InputLocked asks the terminal for win32-input-mode records (on) or for
// plain key bytes (off). Nothing is written where the mode was never wanted, and a
// paused source (a child process owns the keyboard) stays off. t.lock of the source
// must be held.
func (s *chatInputSource) setWin32InputLocked(on bool) {
	if s.terminal == nil || !s.win32Input {
		s.win32On = false
		return
	}
	on = on && !s.win32Paused
	s.win32On = on
	s.terminal.SetWin32InputMode(on)
}

type chatTerminalIO struct {
	reader *chatActivityReader
	output io.Writer
}

func (rw *chatTerminalIO) Read(p []byte) (int, error) {
	return rw.reader.Read(p)
}

func (rw *chatTerminalIO) Write(p []byte) (int, error) {
	return rw.output.Write(p)
}

// lockedWriter serializes writes from the input goroutine (prompts) and the chat loop.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

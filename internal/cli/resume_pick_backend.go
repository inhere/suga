package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"
	"unicode/utf8"

	"github.com/gookit/cliui/interact/backend"
	"github.com/gookit/cliui/interact/backend/readline"

	"github.com/inhere/suga/pkg/chatui/lineedit/pump"
)

// syncReadBackend is cliui's readline backend with the input side replaced.
//
// readline reads through a background worker that stays blocked on stdin after
// the select returns, and through a buffer that swallows whatever was typed
// ahead. The chat that starts right after the picker would lose its first keys
// to that orphan read (found by the ptye2e resume picker scenario). This
// backend keeps readline for what is safe (raw mode, rendering, size, restoring
// the terminal) and reads the keys itself: byte by byte, in the caller's
// goroutine, nothing buffered, nothing left behind.
type syncReadBackend struct{}

// escWait is how long a lone Esc byte waits for the rest of a key sequence.
const escWait = 50 * time.Millisecond

// NewSession implements backend.Backend.
func (syncReadBackend) NewSession(in io.Reader, out io.Writer) (backend.Session, error) {
	file, ok := in.(*os.File)
	if !ok {
		return nil, fmt.Errorf("%w: the resume picker needs a terminal", backend.ErrFileRequired)
	}
	inner, err := readline.NewStrict().NewSession(file, out)
	if err != nil {
		return nil, err
	}
	return &syncReadSession{Session: inner, file: file}, nil
}

// syncReadSession delegates Render, Size and Close to the readline session; its
// own ReadEvent means the readline reader never starts.
type syncReadSession struct {
	backend.Session
	file *os.File
}

// readByte reads exactly one byte of the terminal.
func (s *syncReadSession) readByte() (byte, error) {
	var b [1]byte
	for {
		n, err := s.file.Read(b[:])
		if n == 1 {
			return b[0], nil
		}
		if err != nil {
			return 0, err
		}
	}
}

// ReadEvent implements backend.Session: it blocks until a key arrives (ctx is
// only checked before the read; the picker runs under the command's context).
func (s *syncReadSession) ReadEvent(ctx context.Context) (backend.Event, error) {
	if err := ctx.Err(); err != nil {
		return backend.Event{}, err
	}
	b, err := s.readByte()
	if err != nil {
		return backend.Event{}, err
	}
	key := func(k backend.Key) (backend.Event, error) {
		return backend.Event{Type: backend.EventKey, Key: k}, nil
	}
	switch b {
	case 9:
		return key(backend.KeyTab)
	case 1:
		return key(backend.KeyCtrlA)
	case 3:
		return backend.Event{Type: backend.EventInterrupt, Key: backend.KeyCtrlC}, nil
	case 4: // Ctrl-D: end of input
		return backend.Event{Type: backend.EventInterrupt}, nil
	case 5:
		return key(backend.KeyCtrlE)
	case 11:
		return key(backend.KeyCtrlK)
	case 10, 13:
		return key(backend.KeyEnter)
	case 21:
		return key(backend.KeyCtrlU)
	case 23:
		return key(backend.KeyCtrlW)
	case 27:
		return s.readEscape()
	case 32:
		return key(backend.KeySpace)
	case 127, 8:
		return key(backend.KeyBackspace)
	}
	if b < 32 {
		// Other control bytes are not text: an empty key event is ignored.
		return key(backend.KeyUnknown)
	}
	// A printable rune: read the continuation bytes of a multi-byte one.
	raw := []byte{b}
	for len(raw) < utf8.UTFMax && !utf8.FullRune(raw) {
		next, err := s.readByte()
		if err != nil {
			return backend.Event{}, err
		}
		raw = append(raw, next)
	}
	r, _ := utf8.DecodeRune(raw)
	return backend.Event{Type: backend.EventKey, Text: string(r)}, nil
}

// esc is what a lone Esc key reports: the select aborts on it.
var esc = backend.Event{Type: backend.EventInterrupt, Key: backend.KeyEsc}

// readEscape decodes what follows an ESC byte: nothing within escWait is the Esc
// key itself; a CSI / SS3 sequence is an arrow, Home, End, Page or Delete key.
// An unknown sequence is read to its end and ignored, never taken for Esc.
func (s *syncReadSession) readEscape() (backend.Event, error) {
	if !pump.WaitTerminalInput(int(s.file.Fd()), escWait) {
		return esc, nil
	}
	prefix, err := s.readByte()
	if err != nil {
		return backend.Event{}, err
	}
	if prefix != '[' && prefix != 'O' {
		return esc, nil // Alt+key: leave
	}
	var params []byte
	for {
		b, err := s.readByte()
		if err != nil {
			return backend.Event{}, err
		}
		if b >= 0x40 && b <= 0x7e { // the final byte of the sequence
			return decodeKeySequence(string(params), b), nil
		}
		params = append(params, b)
	}
}

// decodeKeySequence maps the parameters and final byte of a CSI / SS3 sequence.
func decodeKeySequence(params string, final byte) backend.Event {
	key := func(k backend.Key) backend.Event { return backend.Event{Type: backend.EventKey, Key: k} }
	switch final {
	case 'A':
		return key(backend.KeyUp)
	case 'B':
		return key(backend.KeyDown)
	case 'C':
		return key(backend.KeyRight)
	case 'D':
		return key(backend.KeyLeft)
	case 'H':
		return key(backend.KeyHome)
	case 'F':
		return key(backend.KeyEnd)
	case 'Z':
		return key(backend.KeyShiftTab)
	case '~':
		switch params {
		case "1", "7":
			return key(backend.KeyHome)
		case "4", "8":
			return key(backend.KeyEnd)
		case "5":
			return key(backend.KeyPageUp)
		case "6":
			return key(backend.KeyPageDown)
		case "3":
			return key(backend.KeyDelete)
		}
	}
	return key(backend.KeyUnknown)
}

//go:build windows

package pump

import (
	"errors"
	"io"
	"os"

	"golang.org/x/term"
)

// consoleCtrlZ reports whether a zero-byte read failed with io.EOF because the
// person pressed Ctrl+Z on a Windows console. The console answers that key with
// a zero-byte EOF read and keeps the input open, so the pump reads on for the
// next key instead of ending chat. Only a real console input is treated so: a
// closed pipe (and the test readers) keep answering EOF.
func consoleCtrlZ(input io.Reader, err error) bool {
	if !errors.Is(err, io.EOF) {
		return false
	}
	f, ok := input.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

//go:build !windows

package pump

import "io"

// consoleCtrlZ is only a Windows console behaviour: elsewhere Ctrl+Z is an
// ordinary control byte and EOF is the input's end.
func consoleCtrlZ(input io.Reader, err error) bool { return false }

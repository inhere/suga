//go:build ptye2e && !windows

package ptye2e

import (
	"syscall"
	"testing"
)

// interruptChat sends the chat process a SIGINT, the way a console Ctrl-C reaches
// a process that is not reading the keyboard.
func interruptChat(t *testing.T, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, syscall.SIGINT); err != nil {
		t.Fatalf("SIGINT %d: %v", pid, err)
	}
}

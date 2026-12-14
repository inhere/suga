//go:build ptye2e && windows

package ptye2e

import "testing"

// interruptChat sends the chat process a CTRL_C event through the helper of
// terminateChat (terminate_windows_test.go), which is what Go turns into the
// interrupt SIGINT stands for elsewhere.
func interruptChat(t *testing.T, pid int) {
	t.Helper()
	terminateChat(t, pid)
}

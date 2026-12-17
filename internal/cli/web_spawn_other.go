//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// applyWebSpawnAttrs detaches the background web child from the parent's
// session so closing the terminal does not take the server down.
func applyWebSpawnAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func webSpawnCreationFlags() uint32 { return 0 }
func webSpawnUsesSetsid() bool      { return true }

//go:build windows

package cli

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// applyWebSpawnAttrs starts the background web child without a console window
// and without attaching it to the parent's console.
func applyWebSpawnAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

func webSpawnCreationFlags() uint32 { return windows.CREATE_NO_WINDOW }
func webSpawnUsesSetsid() bool      { return false }

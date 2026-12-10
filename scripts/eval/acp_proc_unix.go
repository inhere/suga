//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// prepareACPProcess puts the server in its own process group, and makes the
// context's kill (cmd.Cancel) take the whole group.
func prepareACPProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd) }
}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	// A negative pid signals the group; ESRCH means everything is gone already.
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return err
	}
	return nil
}

func killACPTree(cmd *exec.Cmd) { _ = killGroup(cmd) }

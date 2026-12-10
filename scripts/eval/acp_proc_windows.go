//go:build windows

package main

import (
	"os/exec"
	"strconv"
)

// prepareACPProcess makes the context's kill (cmd.Cancel) take the whole process
// tree: Windows has no process group to signal, so taskkill /T walks the tree.
func prepareACPProcess(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		killACPTree(cmd)
		return cmd.Process.Kill()
	}
}

// killACPTree kills the process and its descendants (taskkill /T /F). A process
// that already exited makes taskkill fail, which is ignored.
func killACPTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
}

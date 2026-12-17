package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

const webDaemonChildEnv = "SUGA_WEB_DAEMON_CHILD"

// webDaemonProcess is the parent's handle to its background child. The default
// implementation wraps *exec.Cmd; tests replace webSpawnDaemon with a fake.
type webDaemonProcess interface {
	Pid() int
	Kill() error
	Done() <-chan error
}

// webSpawnDaemon starts the detached child; tests replace it.
var webSpawnDaemon = spawnWebDaemonDefault

type execDaemonProcess struct {
	cmd  *exec.Cmd
	done chan error
}

func (p *execDaemonProcess) Pid() int {
	if p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *execDaemonProcess) Kill() error {
	if p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	return p.cmd.Process.Kill()
}

func (p *execDaemonProcess) Done() <-chan error { return p.done }

// spawnWebDaemonDefault starts the same suga binary as `web --no-open` with the
// daemon-child marker; the child logs through wiring.SetupLogging and opens no
// browser (the parent prints the URL and opens it). Platform process attributes
// are in web_spawn_windows.go / web_spawn_other.go.
func spawnWebDaemonDefault() (webDaemonProcess, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "web", "--no-open")
	cmd.Env = append(os.Environ(), webDaemonChildEnv+"=1")
	applyWebSpawnAttrs(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &execDaemonProcess{cmd: cmd, done: make(chan error, 1)}
	go func() { p.done <- cmd.Wait() }()
	return p, nil
}

func isWebDaemonChild() bool { return os.Getenv(webDaemonChildEnv) == "1" }

// runWebDaemon implements `suga web -d [session] [--no-open]`: an existing live
// default instance is reused; otherwise a detached child is started and the
// parent polls web.json + /api/admin/status until the instance is reachable.
// On timeout or child exit the parent does one final probe, then kills only the
// child it spawned and reports the failure. The child itself is never opened in
// a browser or printed by the child process; the parent handles both.
func runWebDaemon(ctx context.Context, out io.Writer, opts webCommandOptions, startPath string) error {
	runDir, err := localProcessRoot()
	if err != nil {
		return fmt.Errorf("suga web -d: %w", err)
	}
	if st, _, found, _ := tryLiveWeb(ctx, runDir); found {
		return reportWebDaemonURL(out, opts, st, startPath, "already running")
	}
	proc, err := webSpawnDaemon()
	if err != nil {
		return fmt.Errorf("suga web -d: start background process: %w", err)
	}
	deadline := time.Now().Add(webDaemonWait)
	var lastErr error
	for {
		st, _, found, err := tryLiveWeb(ctx, runDir)
		if found {
			return reportWebDaemonURL(out, opts, st, startPath, "running in background")
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case werr := <-proc.Done():
			// The child may be a concurrent-start loser that exited because a
			// winning instance is already live; probe once before calling it a failure.
			if st, _, found, _ := tryLiveWeb(ctx, runDir); found {
				return reportWebDaemonURL(out, opts, st, startPath, "running in background")
			}
			return fmt.Errorf("suga web -d: background process exited before becoming ready: %v (see the suga log file)", werr)
		case <-time.After(webProbeInterval):
		case <-ctx.Done():
			_ = proc.Kill()
			return ctx.Err()
		}
	}
	if st, _, found, err := tryLiveWeb(ctx, runDir); found {
		return reportWebDaemonURL(out, opts, st, startPath, "running in background")
	} else if err != nil {
		lastErr = err
	}
	killErr := proc.Kill()
	if lastErr != nil && killErr != nil {
		return fmt.Errorf("suga web -d: timed out waiting for background instance: %v (kill: %v)", lastErr, killErr)
	}
	if lastErr != nil {
		return fmt.Errorf("suga web -d: timed out waiting for background instance: %w", lastErr)
	}
	if killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
		return fmt.Errorf("suga web -d: timed out waiting for background instance (kill: %v)", killErr)
	}
	return errors.New("suga web -d: timed out waiting for background instance")
}

func reportWebDaemonURL(out io.Writer, opts webCommandOptions, st webRunState, startPath, state string) error {
	url := buildWebURL(st, startPath)
	fmt.Fprintf(out, "suga web: %s (%s)\n", url, state)
	if !opts.noOpen {
		openBrowser(url)
	}
	return nil
}

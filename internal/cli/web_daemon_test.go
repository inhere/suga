package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/web"
)

type fakeWebDaemonProcess struct {
	mu     sync.Mutex
	pid    int
	done   chan error
	killed int
}

func (p *fakeWebDaemonProcess) Pid() int { return p.pid }
func (p *fakeWebDaemonProcess) Kill() error {
	p.mu.Lock()
	p.killed++
	p.mu.Unlock()
	return nil
}
func (p *fakeWebDaemonProcess) Done() <-chan error { return p.done }
func (p *fakeWebDaemonProcess) killCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.killed
}

func TestWebSpawnPlatformAttrs(t *testing.T) {
	cmd := &exec.Cmd{}
	applyWebSpawnAttrs(cmd)
	assert.True(t, cmd.SysProcAttr != nil)
	if runtime.GOOS == "windows" {
		assert.Eq(t, uint32(0x08000000), webSpawnCreationFlags())
		assert.False(t, webSpawnUsesSetsid())
	} else {
		assert.Eq(t, uint32(0), webSpawnCreationFlags())
		assert.True(t, webSpawnUsesSetsid())
	}
}

func startTestWebServer(t *testing.T) (*web.Server, chan error) {
	t.Helper()
	srv, err := web.NewServer(context.Background(), web.Deps{}, "127.0.0.1:0")
	assert.Require(t, assert.NoErr(t, err))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background()) }()
	t.Cleanup(func() {
		_, _ = srv.RequestStop(true)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("test web server did not stop")
		}
	})
	return srv, done
}

func TestWebDaemonSpawnsAndReportsReady(t *testing.T) {
	withWebTimings(t, 500*time.Millisecond, 15*time.Millisecond, 3*time.Second, 2*time.Second)
	stub := stubOpenBrowser(t)
	home := tempWebHome(t)
	runDir := filepath.Join(home, "run")
	srv, _ := startTestWebServer(t)
	st := webRunState{Version: webRunVersion, PID: os.Getpid(), Addr: srv.ListenAddr(), Token: srv.AccessToken(), StartedAt: time.Now().UTC()}

	proc := &fakeWebDaemonProcess{pid: 424242, done: make(chan error, 1)}
	prevSpawn := webSpawnDaemon
	webSpawnDaemon = func() (webDaemonProcess, error) {
		go func() {
			time.Sleep(30 * time.Millisecond)
			_ = writeWebRun(runDir, st)
		}()
		return proc, nil
	}
	t.Cleanup(func() { webSpawnDaemon = prevSpawn })

	var out, errOut bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "-d"})
	assert.Require(t, assert.NoErr(t, err), errOut.String())
	text := out.String()
	assert.StrContains(t, text, "running in background")
	assert.StrContains(t, text, srv.AccessToken())
	assert.Eq(t, 0, proc.killCount())
	urls := stub.recorded()
	assert.Require(t, assert.Len(t, urls, 1))
	assert.Eq(t, webURLPattern.FindString(text), urls[0])
}

func TestWebDaemonReusesLiveInstanceWithoutSpawning(t *testing.T) {
	withWebTimings(t, 500*time.Millisecond, 15*time.Millisecond, 3*time.Second, time.Second)
	stub := stubOpenBrowser(t)
	home := tempWebHome(t)
	runDir := filepath.Join(home, "run")
	srv, _ := startTestWebServer(t)
	st := webRunState{Version: webRunVersion, PID: os.Getpid(), Addr: srv.ListenAddr(), Token: srv.AccessToken(), StartedAt: time.Now().UTC()}
	assert.Require(t, assert.NoErr(t, writeWebRun(runDir, st)))

	spawned := 0
	prevSpawn := webSpawnDaemon
	webSpawnDaemon = func() (webDaemonProcess, error) {
		spawned++
		return &fakeWebDaemonProcess{done: make(chan error, 1)}, nil
	}
	t.Cleanup(func() { webSpawnDaemon = prevSpawn })

	var out, errOut bytes.Buffer
	assert.NoErr(t, newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "-d"}))
	assert.Eq(t, 0, spawned)
	assert.StrContains(t, out.String(), "already running")
	assert.Len(t, stub.recorded(), 1)
}

func TestWebDaemonTimeoutKillsOwnChild(t *testing.T) {
	withWebTimings(t, 200*time.Millisecond, 10*time.Millisecond, 300*time.Millisecond, 80*time.Millisecond)
	stubOpenBrowser(t)
	home := tempWebHome(t)
	proc := &fakeWebDaemonProcess{done: make(chan error, 1)}
	prevSpawn := webSpawnDaemon
	webSpawnDaemon = func() (webDaemonProcess, error) { return proc, nil }
	t.Cleanup(func() { webSpawnDaemon = prevSpawn })

	var out, errOut bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "-d", "--no-open"})
	assert.Err(t, err)
	assert.StrContains(t, err.Error(), "timed out waiting for background instance")
	assert.Eq(t, 1, proc.killCount())
	_, statErr := os.Stat(webRunPath(filepath.Join(home, "run")))
	assert.True(t, errors.Is(statErr, os.ErrNotExist), "timeout should not leave a record: %v", statErr)
}

func TestWebDaemonChildEarlyExitIsReported(t *testing.T) {
	withWebTimings(t, 200*time.Millisecond, 10*time.Millisecond, 300*time.Millisecond, 500*time.Millisecond)
	stub := stubOpenBrowser(t)
	tempWebHome(t)
	proc := &fakeWebDaemonProcess{done: make(chan error, 1)}
	proc.done <- errors.New("boom")
	prevSpawn := webSpawnDaemon
	webSpawnDaemon = func() (webDaemonProcess, error) { return proc, nil }
	t.Cleanup(func() { webSpawnDaemon = prevSpawn })

	var out, errOut bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "-d", "--no-open"})
	assert.Err(t, err)
	assert.StrContains(t, err.Error(), "background process exited before becoming ready")
	assert.Eq(t, 0, proc.killCount())
	assert.Len(t, stub.recorded(), 0)
}

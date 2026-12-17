package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

func tempWebHome(t *testing.T) string {
	t.Helper()
	home := shortCLIHome(t)
	t.Setenv("SUGA_HOME", home)
	return home
}

// withWebTimings shortens the polling windows and restores them after the test.
func withWebTimings(t *testing.T, startup, probe, stop, daemon time.Duration) {
	t.Helper()
	prevStartup, prevProbe, prevStop, prevDaemon := webStartupWindow, webProbeInterval, webStopWait, webDaemonWait
	webStartupWindow, webProbeInterval, webStopWait, webDaemonWait = startup, probe, stop, daemon
	t.Cleanup(func() {
		webStartupWindow, webProbeInterval, webStopWait, webDaemonWait = prevStartup, prevProbe, prevStop, prevDaemon
	})
}

func TestWebInstanceDefaultStatusStop(t *testing.T) {
	withWebTimings(t, 500*time.Millisecond, 15*time.Millisecond, 3*time.Second, time.Second)
	stub := stubOpenBrowser(t)
	home := tempWebHome(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stdout, stderr := &lockedBuf{}, &lockedBuf{}
	done := runCLIAsync(ctx, []string{"web", "--no-open"}, stdout, stderr)
	raw := waitWebURL(t, stdout)
	base, routePath, token := parseWebURL(t, raw)
	assert.Eq(t, "", routePath)
	assert.Len(t, token, 64)

	runDir := filepath.Join(home, "run")
	st, err := loadWebRun(webRunPath(runDir))
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, os.Getpid(), st.PID)
	assert.Eq(t, strings.TrimPrefix(base, "http://"), st.Addr)
	assert.Eq(t, token, st.Token)
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(webRunPath(runDir))
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, os.FileMode(0o600), fi.Mode().Perm())
	}

	var out, errOut bytes.Buffer
	assert.NoErr(t, newCLI(ctx, strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "status"}))
	text := out.String()
	assert.StrContains(t, text, fmt.Sprintf("pid=%d", os.Getpid()))
	assert.StrContains(t, text, "hosted_sessions=0")
	assert.StrContains(t, text, "running_turns=0")
	assert.StrContains(t, text, st.Addr)

	out.Reset()
	errOut.Reset()
	assert.NoErr(t, newCLI(ctx, strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "stop", "--force"}))
	assert.StrContains(t, out.String(), "stopped")
	assert.NoErr(t, waitCLIDone(t, done))
	_, err = os.Stat(webRunPath(runDir))
	assert.True(t, errors.Is(err, os.ErrNotExist), "run record still exists: %v", err)

	out.Reset()
	errOut.Reset()
	err = newCLI(ctx, strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "status"})
	assert.Err(t, err)
	assert.Eq(t, 1, ExitCode(err))
	assert.StrContains(t, err.Error(), "not running")

	out.Reset()
	assert.NoErr(t, newCLI(ctx, strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "stop"}))
	assert.StrContains(t, out.String(), "not running")
	assert.Len(t, stub.recorded(), 0)
}

func TestWebInstanceStartupWindowWithHeldLock(t *testing.T) {
	withWebTimings(t, 120*time.Millisecond, 10*time.Millisecond, 200*time.Millisecond, time.Second)
	home := tempWebHome(t)
	runDir := filepath.Join(home, "run")
	lock, err := personalprocess.AcquireSessionLock(runDir, webLockName, 0)
	assert.Require(t, assert.NoErr(t, err))
	defer func() { assert.NoErr(t, lock.Close()) }()
	stubOpenBrowser(t)

	var out, errOut bytes.Buffer
	err = newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "--no-open"})
	assert.Err(t, err)
	assert.StrContains(t, err.Error(), "another instance is starting")
	_, statErr := os.Stat(webRunPath(runDir))
	assert.True(t, errors.Is(statErr, os.ErrNotExist), "no record should be written by a loser: %v", statErr)
}

func TestWebInstanceStaleRecordOverwritten(t *testing.T) {
	withWebTimings(t, 500*time.Millisecond, 15*time.Millisecond, 3*time.Second, time.Second)
	stub := stubOpenBrowser(t)
	home := tempWebHome(t)
	runDir := filepath.Join(home, "run")
	stale := webRunState{Version: webRunVersion, PID: 999999, Addr: "127.0.0.1:1",
		Token: strings.Repeat("a", 64), StartedAt: time.Now().Add(-time.Hour).UTC()}
	assert.Require(t, assert.NoErr(t, writeWebRun(runDir, stale)))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stdout, stderr := &lockedBuf{}, &lockedBuf{}
	done := runCLIAsync(ctx, []string{"web", "--no-open"}, stdout, stderr)
	raw := waitWebURL(t, stdout)
	_, _, token := parseWebURL(t, raw)
	assert.NotEq(t, stale.Token, token)
	st, err := loadWebRun(webRunPath(runDir))
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, os.Getpid(), st.PID)
	cancel()
	assert.NoErr(t, waitCLIDone(t, done))
	_, err = os.Stat(webRunPath(runDir))
	assert.True(t, errors.Is(err, os.ErrNotExist), "record not cleaned: %v", err)
	assert.Len(t, stub.recorded(), 0)
}

func TestWebInstanceExplicitAddrLeavesNoRecord(t *testing.T) {
	stubOpenBrowser(t)
	home := tempWebHome(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stdout, stderr := &lockedBuf{}, &lockedBuf{}
	done := runCLIAsync(ctx, []string{"web", "--no-open", "--addr", "127.0.0.1:0"}, stdout, stderr)
	waitWebURL(t, stdout)
	_, err := os.Stat(webRunPath(filepath.Join(home, "run")))
	assert.True(t, errors.Is(err, os.ErrNotExist), "explicit --addr wrote a record: %v", err)
	cancel()
	assert.NoErr(t, waitCLIDone(t, done))
}

func TestWebInstanceStopRefusedThenForcedWithFakeServer(t *testing.T) {
	withWebTimings(t, 500*time.Millisecond, 15*time.Millisecond, 2*time.Second, time.Second)
	home := tempWebHome(t)
	runDir := filepath.Join(home, "run")
	token := strings.Repeat("b", 64)
	runPath := webRunPath(runDir)
	var srvAddr string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/admin/status":
			_ = json.NewEncoder(w).Encode(webAdminStatus{PID: os.Getpid(), Addr: srvAddr, HostedSessions: 1, RunningTurns: 1})
		case r.Method == http.MethodPost && r.URL.Path == "/api/admin/stop":
			var body struct {
				Force bool `json:"force"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if !body.Force {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "turns_running", "message": "still 1 running or queued web turns"}})
				return
			}
			_ = os.Remove(runPath)
			_ = json.NewEncoder(w).Encode(map[string]any{"stopping": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()
	srvAddr = strings.TrimPrefix(ts.URL, "http://")
	st := webRunState{Version: webRunVersion, PID: os.Getpid(), Addr: srvAddr, Token: token, StartedAt: time.Now().UTC()}
	assert.Require(t, assert.NoErr(t, writeWebRun(runDir, st)))

	var out, errOut bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "stop"})
	assert.Err(t, err)
	assert.StrContains(t, err.Error(), "--force")

	out.Reset()
	errOut.Reset()
	assert.NoErr(t, newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "stop", "--force"}))
	assert.StrContains(t, out.String(), "stopped")
	_, err = os.Stat(runPath)
	assert.True(t, errors.Is(err, os.ErrNotExist), "fake force stop should remove the record: %v", err)
}

func TestWebCommandLeafDispatch(t *testing.T) {
	t.Run("status and stop are reserved words, not session selectors", func(t *testing.T) {
		home := tempWebHome(t)
		var out, errOut bytes.Buffer
		err := newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "status"})
		assert.Err(t, err)
		assert.Eq(t, 1, ExitCode(err))
		assert.StrContains(t, err.Error(), "not running")
		assert.NotContains(t, err.Error(), "session")

		out.Reset()
		assert.NoErr(t, newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs([]string{"web", "stop"}))
		assert.StrContains(t, out.String(), "not running")
		_, statErr := os.Stat(filepath.Join(home, "run", webRunNameForTest()))
		assert.True(t, errors.Is(statErr, os.ErrNotExist), "stop should not write a record: %v", statErr)
	})

	t.Run("invalid flag combinations fail before serving", func(t *testing.T) {
		home := tempWebHome(t)
		stub := stubOpenBrowser(t)
		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"web", "status", "--force"}, "does not accept"},
			{[]string{"web", "stop", "-d"}, "does not accept"},
			{[]string{"web", "--force"}, "only valid with"},
			{[]string{"web", "-d", "--addr", "127.0.0.1:0"}, "cannot be used with --addr"},
		} {
			var out, errOut bytes.Buffer
			err := newCLI(context.Background(), strings.NewReader(""), &out, &errOut).RunWithArgs(tc.args)
			assert.Err(t, err, strings.Join(tc.args, " "))
			assert.Contains(t, err.Error(), tc.want)
		}
		_, statErr := os.Stat(webRunPath(filepath.Join(home, "run")))
		assert.True(t, errors.Is(statErr, os.ErrNotExist), "invalid command wrote a record: %v", statErr)
		assert.Len(t, stub.recorded(), 0)
	})
}

func webRunNameForTest() string { return webRunFileName }

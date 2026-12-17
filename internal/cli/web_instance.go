package cli

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	personalprocess "github.com/inhere/suga/internal/personal/process"
)

const (
	// webRunVersion is the schema version of <SUGA_HOME>/run/web.json.
	webRunVersion    = 1
	webRunFileName   = "web.json"
	webLockName      = "web"
	webMaxRecordSize = 1 << 12
	webMaxResponse   = 1 << 20
)

var (
	// webStartupWindow is how long a non-owner keeps re-reading web.json while
	// another process is starting the default instance.
	webStartupWindow = 10 * time.Second
	// webProbeInterval is the polling interval of the startup/stop loops.
	webProbeInterval = 100 * time.Millisecond
	// webProbeTimeout bounds one status probe (connection + response).
	webProbeTimeout = 2 * time.Second
	// webStopWait bounds how long `web stop` waits for removal of the record
	// and release of the instance lock after an accepted stop.
	webStopWait = 30 * time.Second
	// webDaemonWait is how long the background parent waits for readiness.
	webDaemonWait = 15 * time.Second
	// webHTTPClient bypasses any environment proxy for loopback probes.
	webHTTPClient = &http.Client{Transport: &http.Transport{Proxy: nil}}
)

// errInvalidWebRun reports a run record that cannot be trusted. It is never
// treated as a stale record that may overwrite a live instance.
var errInvalidWebRun = errors.New("invalid suga web run record")

// webRunState is the JSON written to <SUGA_HOME>/run/web.json by the default
// instance. Token is a local bearer credential; the run directory is protected
// by the same owner-only permissions as the process registry and session store.
type webRunState struct {
	Version   int       `json:"version"`
	PID       int       `json:"pid"`
	Addr      string    `json:"addr"`
	Token     string    `json:"token"`
	StartedAt time.Time `json:"started_at"`
}

// webAdminStatus mirrors GET /api/admin/status (kept local so the CLI does not
// depend on an unexported HTTP DTO in internal/web).
type webAdminStatus struct {
	PID            int       `json:"pid"`
	Addr           string    `json:"addr"`
	HostedSessions int       `json:"hosted_sessions"`
	RunningTurns   int       `json:"running_turns"`
	StartedAt      time.Time `json:"started_at"`
}

// webStatusError makes `suga web status` exit 1 without a second stderr line.
type webStatusError struct{ msg string }

func (e *webStatusError) Error() string { return e.msg }
func (e *webStatusError) ExitCode() int { return 1 }

func webRunPath(runDir string) string { return filepath.Join(runDir, webRunFileName) }

// loadWebRun reads and validates the run record. A missing file keeps the
// os.ErrNotExist identity; every malformed/unsupported record wraps
// errInvalidWebRun and must not be used or overwritten as stale.
func loadWebRun(path string) (webRunState, error) {
	var st webRunState
	data, err := os.ReadFile(path)
	if err != nil {
		return st, err
	}
	if len(data) == 0 || len(data) > webMaxRecordSize {
		return st, fmt.Errorf("%w: unexpected size %d", errInvalidWebRun, len(data))
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("%w: %v", errInvalidWebRun, err)
	}
	switch {
	case st.Version != webRunVersion:
		return st, fmt.Errorf("%w: unsupported version %d", errInvalidWebRun, st.Version)
	case st.PID <= 0:
		return st, fmt.Errorf("%w: invalid pid %d", errInvalidWebRun, st.PID)
	case len(st.Token) != 64:
		return st, fmt.Errorf("%w: invalid token", errInvalidWebRun)
	case st.StartedAt.IsZero():
		return st, fmt.Errorf("%w: missing started_at", errInvalidWebRun)
	}
	if _, err := hex.DecodeString(st.Token); err != nil {
		return st, fmt.Errorf("%w: invalid token", errInvalidWebRun)
	}
	host, _, err := net.SplitHostPort(st.Addr)
	if err != nil || !isLoopbackWebHost(host) {
		return st, fmt.Errorf("%w: invalid addr %q", errInvalidWebRun, st.Addr)
	}
	return st, nil
}

func isLoopbackWebHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// writeWebRun atomically replaces web.json: write a 0600 temp file in the same
// directory, close it, then rename. The directory itself was created/protected
// by AcquireSessionLock (secureDir) before this is called.
func writeWebRun(runDir string, st webRunState) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(runDir, ".web.json-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			if err := os.Remove(tmpName); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Warn("web: remove temporary run record failed", "path", tmpName, "error", err)
			}
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, webRunPath(runDir)); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// removeWebRun removes the record only when it still belongs to own. A missing
// record is fine; another instance's record is never deleted.
func removeWebRun(runDir string, own webRunState) error {
	path := webRunPath(runDir)
	cur, err := loadWebRun(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if cur.PID != own.PID || cur.Token != own.Token {
		return fmt.Errorf("run record belongs to another instance (pid %d)", cur.PID)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// acquireWebLock takes the non-blocking OS lock on <runDir>/web.lock.
// acquired=false with nil error means another default instance holds it.
func acquireWebLock(runDir string) (lock *personalprocess.SessionLock, acquired bool, err error) {
	lock, err = personalprocess.AcquireSessionLock(runDir, webLockName, 0)
	if err == nil {
		return lock, true, nil
	}
	if errors.Is(err, personalprocess.ErrSessionLocked) {
		return nil, false, nil
	}
	return nil, false, err
}

// probeWebStatus asks the recorded instance for /api/admin/status with its
// bearer token and verifies that the answer came from that same pid.
func probeWebStatus(ctx context.Context, st webRunState) (webAdminStatus, error) {
	var out webAdminStatus
	ctx, cancel := context.WithTimeout(ctx, webProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+st.Addr+"/api/admin/status", nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+st.Token)
	resp, err := webHTTPClient.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, webMaxResponse))
	if err != nil {
		return out, err
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("admin status: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, err
	}
	if out.PID != st.PID {
		return out, fmt.Errorf("admin status belongs to pid %d, record says %d", out.PID, st.PID)
	}
	return out, nil
}

// tryLiveWeb reads the run record and probes it once. found=false means no live
// instance; err is a probe/record error that the startup loop keeps retrying
// until its deadline.
func tryLiveWeb(ctx context.Context, runDir string) (st webRunState, status webAdminStatus, found bool, err error) {
	st, err = loadWebRun(webRunPath(runDir))
	if err != nil {
		return st, status, false, err
	}
	status, err = probeWebStatus(ctx, st)
	if err != nil {
		return st, status, false, err
	}
	return st, status, true, nil
}

// waitForLiveWeb polls a held startup lock's record: the new owner may not have
// written web.json yet, so missing or stale records are retried until the
// startup window ends; a live answer is returned immediately.
func waitForLiveWeb(ctx context.Context, runDir string) (webRunState, webAdminStatus, error) {
	deadline := time.Now().Add(webStartupWindow)
	var lastErr error
	sawRecord := false
	for {
		st, status, found, err := tryLiveWeb(ctx, runDir)
		if found {
			return st, status, nil
		}
		if err != nil {
			lastErr = err
			if !errors.Is(err, os.ErrNotExist) {
				sawRecord = true
			}
		}
		if ctx.Err() != nil {
			return webRunState{}, webAdminStatus{}, ctx.Err()
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		if remaining > webProbeInterval {
			remaining = webProbeInterval
		}
		select {
		case <-ctx.Done():
			return webRunState{}, webAdminStatus{}, ctx.Err()
		case <-time.After(remaining):
		}
	}
	if sawRecord {
		return webRunState{}, webAdminStatus{}, fmt.Errorf("suga web: another instance is starting or its run record is unavailable: %w", lastErr)
	}
	return webRunState{}, webAdminStatus{}, errors.New("suga web: another instance is starting but has not written its run record yet")
}

// buildWebURL mirrors web.Server.URL for a reused/background instance.
func buildWebURL(st webRunState, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return "http://" + st.Addr + "/#" + path + sep + "t=" + st.Token
}

// adminStopResponse is the small response envelope of POST /api/admin/stop.
type adminStopResponse struct {
	Stopping bool `json:"stopping"`
	Error    struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// postWebStop asks the recorded instance to stop. It returns the HTTP status
// and the error envelope (when any) without treating a 409 as a transport error.
func postWebStop(ctx context.Context, st webRunState, force bool) (int, string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, webProbeTimeout)
	defer cancel()
	payload, err := json.Marshal(map[string]bool{"force": force})
	if err != nil {
		return 0, "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+st.Addr+"/api/admin/stop", bytes.NewReader(payload))
	if err != nil {
		return 0, "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+st.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := webHTTPClient.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, webMaxResponse))
	if err != nil {
		return resp.StatusCode, "", "", err
	}
	var out adminStopResponse
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode == http.StatusOK {
		return resp.StatusCode, "", "", nil
	}
	if out.Error.Code != "" {
		return resp.StatusCode, out.Error.Code, out.Error.Message, nil
	}
	return resp.StatusCode, "", strings.TrimSpace(string(body)), fmt.Errorf("admin stop: HTTP %d", resp.StatusCode)
}

// waitWebStopped waits for the record to disappear and the OS lock to become
// free. It briefly takes the lock to observe release and releases it at once;
// this is the completion condition of `suga web stop` (an unreachable status
// endpoint alone is not: Serve closes the listener before closing sessions).
func waitWebStopped(ctx context.Context, runDir string, own webRunState) error {
	ctx, cancel := context.WithTimeout(ctx, webStopWait)
	defer cancel()
	lock, err := personalprocess.AcquireSessionLockContext(ctx, runDir, webLockName, webStopWait)
	if err != nil {
		return fmt.Errorf("wait for the instance to exit: %w", err)
	}
	closeErr := lock.Close()
	if _, err := loadWebRun(webRunPath(runDir)); err == nil {
		if closeErr != nil {
			return closeErr
		}
		return fmt.Errorf("run record still exists after the instance stopped (pid %d)", own.PID)
	} else if !errors.Is(err, os.ErrNotExist) {
		if closeErr != nil {
			return closeErr
		}
		return err
	}
	return closeErr
}

// runWebStatus implements `suga web status`.
func runWebStatus(ctx context.Context, out io.Writer) error {
	runDir, err := localProcessRoot()
	if err != nil {
		return fmt.Errorf("suga web status: %w", err)
	}
	st, err := loadWebRun(webRunPath(runDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &webStatusError{msg: "suga web: not running"}
		}
		return fmt.Errorf("suga web status: %w", err)
	}
	status, err := probeWebStatus(ctx, st)
	if err != nil {
		return &webStatusError{msg: "suga web: not running"}
	}
	fmt.Fprintf(out, "suga web: running pid=%d addr=http://%s hosted_sessions=%d running_turns=%d\n",
		st.PID, st.Addr, status.HostedSessions, status.RunningTurns)
	return nil
}

// runWebStop implements `suga web stop [--force]`.
func runWebStop(ctx context.Context, out io.Writer, force bool) error {
	runDir, err := localProcessRoot()
	if err != nil {
		return fmt.Errorf("suga web stop: %w", err)
	}
	st, err := loadWebRun(webRunPath(runDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(out, "suga web: not running")
			return nil
		}
		return fmt.Errorf("suga web stop: %w", err)
	}
	if _, err := probeWebStatus(ctx, st); err != nil {
		fmt.Fprintln(out, "suga web: not running")
		return nil
	}
	code, errCode, msg, err := postWebStop(ctx, st, force)
	if err != nil {
		return fmt.Errorf("suga web stop: %w", err)
	}
	switch {
	case code == http.StatusOK:
		if err := waitWebStopped(ctx, runDir, st); err != nil {
			return fmt.Errorf("suga web stop: %w", err)
		}
		fmt.Fprintln(out, "suga web: stopped")
		return nil
	case code == http.StatusConflict && errCode == "turns_running":
		return fmt.Errorf("还有正在运行或排队的会话，本次未停止；请再执行 `suga web stop --force` 停止并退出 (%s)", msg)
	default:
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", code)
		}
		return fmt.Errorf("suga web stop: %s", msg)
	}
}

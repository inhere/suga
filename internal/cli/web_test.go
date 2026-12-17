package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/web"
)

// lockedBuf is a buffer safe to read while the command goroutine writes to it.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// webURLPattern matches the URL printed by `suga web` and `inspect trace --web`.
var webURLPattern = regexp.MustCompile(`http://127\.0\.0\.1:\d+/#/\S*`)

func waitWebURL(t *testing.T, buf *lockedBuf) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if m := webURLPattern.FindString(buf.String()); m != "" {
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("web URL not printed; output: %q", buf.String())
	return ""
}

func waitOutput(t *testing.T, buf *lockedBuf, substr string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(buf.String(), substr) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("output did not contain %q; got: %q", substr, buf.String())
}

// parseWebURL splits a printed URL into its origin, the hash route path (no
// leading slash) and the token from the hash query.
func parseWebURL(t *testing.T, raw string) (base, routePath, token string) {
	t.Helper()
	u, err := url.Parse(raw)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.Eq(t, "http", u.Scheme))
	fragment := strings.TrimPrefix(u.Fragment, "/")
	pathPart, query, _ := strings.Cut(fragment, "?")
	values, err := url.ParseQuery(query)
	assert.Require(t, assert.NoErr(t, err))
	return u.Scheme + "://" + u.Host, pathPart, values.Get("t")
}

// browserStub records openBrowser calls instead of launching a browser.
type browserStub struct {
	mu   sync.Mutex
	urls []string
}

func (b *browserStub) open(raw string) {
	b.mu.Lock()
	b.urls = append(b.urls, raw)
	b.mu.Unlock()
}

func (b *browserStub) recorded() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.urls...)
}

// stubOpenBrowser replaces openBrowser for the duration of the test.
func stubOpenBrowser(t *testing.T) *browserStub {
	t.Helper()
	stub := &browserStub{}
	prev := openBrowser
	openBrowser = stub.open
	t.Cleanup(func() { openBrowser = prev })
	return stub
}

func runCLIAsync(ctx context.Context, args []string, stdout, stderr io.Writer) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- newCLI(ctx, strings.NewReader(""), stdout, stderr).RunWithArgs(args)
	}()
	return done
}

func waitCLIDone(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(15 * time.Second):
		t.Fatal("command did not return")
		return nil
	}
}

// seedWebSessions creates sessions in the core store of the current SUGA_HOME.
func seedWebSessions(t *testing.T, sessions ...store.Session) {
	t.Helper()
	dbPath, err := appconfig.ResolveCoreStorePath()
	assert.Require(t, assert.NoErr(t, err))
	repo, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))
	defer func() { assert.NoErr(t, repo.Close()) }()
	for _, sess := range sessions {
		if sess.Title == "" {
			sess.Title = sess.ID
		}
		if sess.Status == "" {
			sess.Status = store.SessionOpen
		}
		assert.Require(t, assert.NoErr(t, repo.CreateSession(context.Background(), sess)))
	}
}

func TestWebCommand(t *testing.T) {
	t.Run("serves info and exits on first Ctrl-C with no turns", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		done := runCLIAsync(ctx, []string{"web", "--no-open", "--addr", "127.0.0.1:0"}, stdout, stderr)
		raw := waitWebURL(t, stdout)
		base, routePath, token := parseWebURL(t, raw)
		assert.Eq(t, "", routePath)
		assert.Len(t, token, 64)

		req, err := http.NewRequest("GET", base+"/api/info", nil)
		assert.Require(t, assert.NoErr(t, err))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		assert.Require(t, assert.NoErr(t, err))
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 200, resp.StatusCode, string(body))
		var info web.Info
		assert.Require(t, assert.NoErr(t, json.Unmarshal(body, &info)))
		assert.Eq(t, "dev", info.Version)
		assert.Eq(t, filepath.Clean(home), filepath.Clean(info.SugaHome))
		assert.Eq(t, "zh", info.Lang) // TestMain pins SUGA_LANGUAGE
		wd, err := os.Getwd()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, filepath.Clean(wd), filepath.Clean(info.StartDir))

		cancel()
		assert.NoErr(t, waitCLIDone(t, done))
		assert.Len(t, stub.recorded(), 0) // --no-open
	})

	t.Run("second Ctrl-C stops when turns are running", func(t *testing.T) {
		stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		signalCh := make(chan os.Signal, 1)
		prevStop := webStopRequest
		webStopRequest = func(s *web.Server, force bool) (bool, int) {
			if !force {
				return false, 1
			}
			return s.RequestStop(true)
		}
		prevInterrupt := webInterruptChan
		webInterruptChan = func() (<-chan os.Signal, func()) { return signalCh, func() {} }
		t.Cleanup(func() {
			webStopRequest = prevStop
			webInterruptChan = prevInterrupt
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		done := runCLIAsync(ctx, []string{"web", "--no-open", "--addr", "127.0.0.1:0"}, stdout, stderr)
		waitWebURL(t, stdout)
		cancel()
		waitOutput(t, stdout, "还有 1 个会话在运行，再按一次 Ctrl-C 停止并退出")
		select {
		case err := <-done:
			t.Fatalf("command returned before the second interrupt: %v; stderr=%q", err, stderr.String())
		case <-time.After(150 * time.Millisecond):
		}
		signalCh <- os.Interrupt
		assert.NoErr(t, waitCLIDone(t, done))
	})

	t.Run("opens the browser once without --no-open", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		done := runCLIAsync(ctx, []string{"web", "--addr", "127.0.0.1:0"}, stdout, stderr)
		raw := waitWebURL(t, stdout)
		cancel()
		assert.NoErr(t, waitCLIDone(t, done))
		urls := stub.recorded()
		assert.Len(t, urls, 1)
		assert.Eq(t, raw, urls[0])
	})

	t.Run("session prefix opens the session page", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		seedWebSessions(t,
			store.Session{ID: "web-sel-alpha-0001", Meta: map[string]any{"short_name": "alpha-short"}},
			store.Session{ID: "web-sel-beta-0002", Meta: map[string]any{"short_name": "beta-short"}},
		)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		done := runCLIAsync(ctx, []string{"web", "--no-open", "--addr", "127.0.0.1:0", "web-sel-alpha"}, stdout, stderr)
		raw := waitWebURL(t, stdout)
		_, routePath, _ := parseWebURL(t, raw)
		assert.Eq(t, "s/web-sel-alpha-0001", routePath)
		assert.StrContains(t, raw, "#/s/web-sel-alpha-0001")
		cancel()
		assert.NoErr(t, waitCLIDone(t, done))
		assert.Len(t, stub.recorded(), 0)
	})

	t.Run("short name opens the session page", func(t *testing.T) {
		stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		seedWebSessions(t,
			store.Session{ID: "web-sel-alpha-0001", Meta: map[string]any{"short_name": "alpha-short"}},
			store.Session{ID: "web-sel-beta-0002", Meta: map[string]any{"short_name": "beta-short"}},
		)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		done := runCLIAsync(ctx, []string{"web", "--no-open", "--addr", "127.0.0.1:0", "alpha-short"}, stdout, stderr)
		raw := waitWebURL(t, stdout)
		_, routePath, _ := parseWebURL(t, raw)
		assert.Eq(t, "s/web-sel-alpha-0001", routePath)
		assert.StrContains(t, raw, "#/s/web-sel-alpha-0001")
		cancel()
		assert.NoErr(t, waitCLIDone(t, done))
	})

	t.Run("unknown selector fails before serving", func(t *testing.T) {
		stub := stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		seedWebSessions(t, store.Session{ID: "web-sel-alpha-0001"})
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		err := newCLI(context.Background(), strings.NewReader(""), stdout, stderr).
			RunWithArgs([]string{"web", "--no-open", "--addr", "127.0.0.1:0", "web-nope"})
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "session not found")
		assert.NotEq(t, 0, ExitCode(err))
		assert.Eq(t, "", stdout.String())
		assert.Len(t, stub.recorded(), 0)
	})

	t.Run("missing store is an error when a selector is given", func(t *testing.T) {
		stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		err := newCLI(context.Background(), strings.NewReader(""), stdout, stderr).
			RunWithArgs([]string{"web", "--no-open", "--addr", "127.0.0.1:0", "web-sel-alpha"})
		assert.Err(t, err)
		assert.True(t, errors.Is(err, web.ErrNoStore), err.Error())
		assert.NotEq(t, 0, ExitCode(err))
	})

	t.Run("non-loopback addr is rejected", func(t *testing.T) {
		stubOpenBrowser(t)
		home := shortCLIHome(t)
		t.Setenv("SUGA_HOME", home)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stdout, stderr := &lockedBuf{}, &lockedBuf{}
		err := newCLI(ctx, strings.NewReader(""), stdout, stderr).
			RunWithArgs([]string{"web", "--no-open", "--addr", "0.0.0.0:0"})
		assert.Err(t, err)
		assert.Eq(t, "", stdout.String())
	})
}

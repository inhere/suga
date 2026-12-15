package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/cflag/capp"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/web"
	"github.com/inhere/suga/internal/wiring"
)

// webCommandOptions are the flags of `suga web`, bound to the command before
// the callback reads them.
type webCommandOptions struct {
	addr   string
	noOpen bool
}

// openBrowser opens url in the default browser, best-effort. It is a package
// variable so tests can replace it with a recorder instead of launching a
// browser.
var openBrowser = openBrowserDefault

// openBrowserDefault is the real browser launcher behind openBrowser.
func openBrowserDefault(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return // no desktop: the printed URL is enough
		}
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// webRunningTurns reports how many web-session turns are running in the
// server. It is a package variable so tests can substitute a non-zero count
// before the web session table exists.
var webRunningTurns = func(s *web.Server) int { return s.RunningTurns() }

// webInterruptChan registers the listener for the second Ctrl-C (the one that
// stops turns still running after the first). It is a package variable so
// tests can inject the signal channel.
var webInterruptChan = func() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	return ch, func() { signal.Stop(ch) }
}

// newWebCommand builds `suga web [session]`: a local, loopback-only web UI
// that browses and, once the session factory is wired, chats in the browser.
func newWebCommand(ctx context.Context, stdout, stderr io.Writer, build Build) *capp.Cmd {
	opts := webCommandOptions{addr: "127.0.0.1:0"}
	cmd := capp.NewCmd("web", "Serve the local web UI for browsing sessions (Ctrl-C to stop)", func(c *capp.Cmd) error {
		selector := strings.TrimSpace(c.Arg("session").String())
		return runWeb(ctx, stdout, opts, selector, build.Version)
	})
	cmd.SetOutput(stderr)
	cmd.StringVar(&opts.addr, "addr", "127.0.0.1:0", "loopback listen address (port 0 picks a free one)")
	cmd.BoolVar(&opts.noOpen, "no-open", false, "do not open the browser; only print the address")
	cmd.AddArg("session", "session id, id prefix or short name to open", false)
	return cmd
}

// runWeb resolves the optional session selector, assembles the read-only deps
// and serves until the stop signal. A selector that cannot be resolved is an
// error before the server starts (the command exits non-zero).
func runWeb(ctx context.Context, out io.Writer, opts webCommandOptions, selector, version string) error {
	startPath := "/"
	if selector != "" {
		id, err := resolveWebSession(ctx, selector)
		if err != nil {
			return err
		}
		startPath = "/s/" + id
	}
	deps, err := webDeps(version)
	if err != nil {
		return err
	}
	return serveWeb(ctx, out, deps, opts.addr, startPath, func(url string) {
		fmt.Fprintf(out, "suga web: %s (Ctrl-C to stop)\n", url)
		if !opts.noOpen {
			openBrowser(url)
		}
	})
}

// resolveWebSession resolves a web command selector (complete id, unique id
// prefix or unique short name) against the read-only store. A missing store is
// an error here: a selector cannot name a session that does not exist yet.
func resolveWebSession(ctx context.Context, selector string) (string, error) {
	repo, err := openWebStore()
	if err != nil {
		return "", fmt.Errorf("suga web: %w", err)
	}
	defer repo.Close()
	return personal.ResolveSessionSelector(ctx, repo, selector)
}

// openWebStore opens a fresh read-only store on every call (never cached, so a
// database created later by a web session becomes visible on the next
// request). A missing database maps to web.ErrNoStore, which the web server
// shows as the empty new-install state.
func openWebStore() (*store.Store, error) {
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		return nil, err
	}
	repo, err := store.OpenReadOnly(dbPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, web.ErrNoStore
	}
	if err != nil {
		return nil, err
	}
	return repo, nil
}

// webDeps assembles the process-side dependencies of the web server shared by
// `suga web` and `inspect trace --web`. OpenSession is the web session
// factory (web_session.go).
func webDeps(version string) (web.Deps, error) {
	processRoot, err := localProcessRoot()
	if err != nil {
		return web.Deps{}, err
	}
	return web.Deps{
		OpenStore:   openWebStore,
		ProcessRoot: processRoot,
		OpenSession: webOpenSession,
		Info: func(ctx context.Context) (web.Info, error) {
			return webInfo(ctx, version)
		},
		Env: func(_ context.Context, cwd string) (any, error) {
			return wiring.LoadLocalEnv(cwd)
		},
		// Server logs (the startup address without the token, request failures)
		// go through the process logger configured by wiring.SetupLogging.
		Logger: slog.Default(),
	}, nil
}

// webInfo builds the GET /api/info payload from the local configuration: the
// binary version, SUGA_HOME, the start directory, the resolved UI language, the
// switchable models with the default one, and the approval tiers.
func webInfo(_ context.Context, version string) (web.Info, error) {
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		return web.Info{}, err
	}
	startDir, err := os.Getwd()
	if err != nil {
		return web.Info{}, err
	}
	// An incomplete model configuration must not take the browsing pages down:
	// the list stays empty (the page says so) and opening a session reports the
	// configuration error itself.
	models, def, err := webModels()
	if err != nil {
		slog.Warn("web info: model list unavailable", "err", err)
		models, def = []string{}, ""
	}
	return web.Info{Version: version, SugaHome: home, StartDir: startDir, Lang: webLanguage(),
		Models: models, DefaultModel: def, Approvals: webApprovals()}, nil
}

// webLanguage resolves the configured UI language to its concrete language
// ("zh" or "en"), following the same precedence as the CLI translator.
func webLanguage() string {
	configured := ""
	if value := gkconfig.Get("language"); value != nil {
		if text, ok := value.(string); ok {
			configured = text
		}
	}
	if _, err := appconfig.ReadLanguage(); err != nil {
		return string(i18n.LanguageZH)
	}
	lang, _, _, err := i18n.Resolve(os.Getenv("SUGA_LANGUAGE"), configured, nil)
	if err != nil {
		return string(i18n.LanguageZH)
	}
	return string(lang)
}

// serveWeb starts the web server on addr, announces its starting-page URL,
// and waits for the stop sequence:
//
//  1. the command ctx ending is the first Ctrl-C;
//  2. if turns are still running in this process, print a notice and wait for
//     a second interrupt before stopping; otherwise stop right away;
//  3. Serve then closes streams and web sessions (at most 10s) and returns.
//
// The web sessions themselves run under the server base context, never under
// the command ctx (see web.NewServer).
func serveWeb(ctx context.Context, out io.Writer, deps web.Deps, addr, startPath string, ready func(url string)) error {
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	srv, err := web.NewServer(ctx, deps, addr)
	if err != nil {
		return err
	}
	stopCtx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(stopCtx) }()
	if ready != nil {
		ready(srv.URL(startPath))
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	if n := webRunningTurns(srv); n > 0 {
		fmt.Fprintf(out, "还有 %d 个会话在运行，再按一次 Ctrl-C 停止并退出\n", n)
		ch, cleanup := webInterruptChan()
		defer cleanup()
		select {
		case <-ch:
			stop()
		case err := <-done:
			return err
		}
	} else {
		stop()
	}
	return <-done
}

// traceWebAddress keeps `inspect trace --web`'s default loopback address.
func traceWebAddress(addr string) string {
	if addr == "" {
		return "127.0.0.1:0"
	}
	return addr
}

// runTraceWeb serves the session timeline page of the web UI until the stop
// signal. It validates the session id with GetSession (complete ids only, the
// same as before) and starts on the timeline route.
func runTraceWeb(ctx context.Context, out io.Writer, sessionID, addr, version string) error {
	repo, err := openWebStore()
	if err != nil {
		return fmt.Errorf("trace --web: %w", err)
	}
	_, getErr := repo.GetSession(ctx, sessionID)
	_ = repo.Close()
	if getErr != nil {
		return fmt.Errorf("trace --web: %w", getErr)
	}
	deps, err := webDeps(version)
	if err != nil {
		return fmt.Errorf("trace --web: %w", err)
	}
	return serveWeb(ctx, out, deps, traceWebAddress(addr), "/s/"+sessionID+"/timeline", func(url string) {
		fmt.Fprintf(out, "trace of %s: %s (Ctrl-C to stop)\n", sessionID, url)
		openBrowser(url)
	})
}

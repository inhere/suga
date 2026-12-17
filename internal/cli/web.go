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
	"time"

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

	daemon bool
	force  bool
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

// webStopRequest asks the running web server to stop; a package variable so
// tests can simulate pending work on the first Ctrl-C without a real turn.
var webStopRequest = func(s *web.Server, force bool) (accepted bool, pending int) {
	return s.RequestStop(force)
}

// webInterruptChan registers the listener for the second Ctrl-C (the one that
// stops turns still running after the first). It is a package variable so
// tests can inject the signal channel.
var webInterruptChan = func() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	return ch, func() { signal.Stop(ch) }
}

// newWebCommand builds `suga web [session]`: a local, loopback-only web UI.
// `status` and `stop` are reserved words dispatched in the leaf callback so the
// existing `web [session]` positional form and capp leaf command stay unchanged.
func newWebCommand(ctx context.Context, stdout, stderr io.Writer, build Build) *capp.Cmd {
	opts := webCommandOptions{}
	cmd := capp.NewCmd("web", "Serve the local web UI (or run `suga web status` / `suga web stop`)", func(c *capp.Cmd) error {
		selector := strings.TrimSpace(c.Arg("session").String())
		switch selector {
		case "status":
			if opts.daemon || opts.force {
				return errors.New("suga web status does not accept --daemon or --force")
			}
			return runWebStatus(ctx, stdout)
		case "stop":
			if opts.daemon {
				return errors.New("suga web stop does not accept --daemon")
			}
			return runWebStop(ctx, stdout, opts.force)
		}
		if opts.force {
			return errors.New("--force is only valid with `suga web stop`")
		}
		return runWeb(ctx, stdout, opts, selector, build.Version)
	})
	cmd.SetOutput(stderr)
	cmd.StringVar(&opts.addr, "addr", "", "loopback listen address; empty uses one managed instance, an explicit address starts a separate instance")
	cmd.BoolVar(&opts.noOpen, "no-open", false, "do not open the browser; only print the address")
	cmd.BoolVar(&opts.daemon, "daemon", false, "run in the background, print the address and return;;d")
	cmd.BoolVar(&opts.force, "force", false, "with `web stop`: stop even when turns or queued input are pending")
	cmd.AddArg("session", "session id, id prefix or short name to open (status/stop are reserved)", false)
	return cmd
}

// runWeb resolves the optional session selector, assembles the deps and serves
// until the stop signal. Without --addr it uses the managed default instance;
// an explicit --addr starts an independent instance that does not touch web.json.
func runWeb(ctx context.Context, out io.Writer, opts webCommandOptions, selector, version string) error {
	startPath := "/"
	if selector != "" {
		id, err := resolveWebSession(ctx, selector)
		if err != nil {
			return err
		}
		startPath = "/s/" + id
	}
	if opts.addr == "" {
		if opts.daemon {
			return runWebDaemon(ctx, out, opts, startPath)
		}
		return runWebSingleton(ctx, out, opts, startPath, version)
	}
	if opts.daemon {
		return errors.New("suga web: -d/--daemon cannot be used with --addr")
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

// runWebSingleton is the managed default instance: acquire the OS lock or reuse
// the live record of the process holding it, write web.json after binding, and
// remove it before releasing the lock on exit.
func runWebSingleton(ctx context.Context, out io.Writer, opts webCommandOptions, startPath, version string) error {
	runDir, err := localProcessRoot()
	if err != nil {
		return fmt.Errorf("suga web: %w", err)
	}
	lock, acquired, err := acquireWebLock(runDir)
	if err != nil {
		return fmt.Errorf("suga web: acquire instance lock: %w", err)
	}
	if !acquired {
		st, _, err := waitForLiveWeb(ctx, runDir)
		if err != nil {
			return err
		}
		if isWebDaemonChild() {
			return nil
		}
		url := buildWebURL(st, startPath)
		fmt.Fprintf(out, "suga web: %s (already running)\n", url)
		if !opts.noOpen {
			openBrowser(url)
		}
		return nil
	}
	defer func() {
		if err := lock.Close(); err != nil {
			slog.Warn("web: release instance lock failed", "error", err)
		}
	}()
	deps, err := webDeps(version)
	if err != nil {
		return err
	}
	srv, err := web.NewServer(ctx, deps, "127.0.0.1:0")
	if err != nil {
		return err
	}
	state := webRunState{Version: webRunVersion, PID: os.Getpid(), Addr: srv.ListenAddr(), Token: srv.AccessToken(), StartedAt: time.Now().UTC()}
	defer func() {
		if err := removeWebRun(runDir, state); err != nil {
			slog.Warn("web: remove run record failed", "error", err)
		}
	}()
	return serveWebServer(ctx, out, srv, startPath, func() error {
		return writeWebRun(runDir, state)
	}, func(url string) {
		if isWebDaemonChild() {
			return
		}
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

// serveWeb is the shared entry of explicit `--addr` and `inspect trace --web`:
// it builds the server on addr and runs it until Ctrl-C or an admin stop.
func serveWeb(ctx context.Context, out io.Writer, deps web.Deps, addr, startPath string, ready func(url string)) error {
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	srv, err := web.NewServer(ctx, deps, addr)
	if err != nil {
		return err
	}
	return serveWebServer(ctx, out, srv, startPath, nil, ready)
}

// serveWebServer runs an already built server and waits for its stop sequence:
// the first command interrupt asks the server's stop controller (non-forced);
// when it refuses, it prints the pending count and waits for the second
// interrupt (forced); otherwise Serve closes streams and web sessions and
// returns. started, when set, runs after Serve starts and before ready (writing
// web.json); its error aborts the server cleanly.
func serveWebServer(ctx context.Context, out io.Writer, srv *web.Server, startPath string, started func() error, ready func(url string)) error {
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background()) }()
	if started != nil {
		if err := started(); err != nil {
			_, _ = srv.RequestStop(true)
			<-done
			return err
		}
	}
	if ready != nil {
		ready(srv.URL(startPath))
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	accepted, pending := webStopRequest(srv, false)
	if accepted {
		return <-done
	}
	fmt.Fprintf(out, "还有 %d 个会话在运行，再按一次 Ctrl-C 停止并退出\n", pending)
	ch, cleanup := webInterruptChan()
	defer cleanup()
	select {
	case <-ch:
		_, _ = webStopRequest(srv, true)
		return <-done
	case err := <-done:
		return err
	}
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

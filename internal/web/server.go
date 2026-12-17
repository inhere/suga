package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/inhere/suga/internal/webui"
)

const (
	// maxBodyBytes caps every request body.
	maxBodyBytes = 1 << 20
	// closeTimeout bounds how long Serve waits for web sessions at shutdown.
	closeTimeout = 10 * time.Second

	// contentSecurityPolicy: data: is for the small fonts and icons Vite
	// inlines; scripts and connections are same-origin only.
	contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; font-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'"
)

// Server is the suga web HTTP server.
type Server struct {
	deps  Deps
	log   *slog.Logger
	ln    net.Listener
	srv   *http.Server
	port  string
	token string
	// tokenSum is the digest compared in constant time; hashing both sides
	// makes the comparison length-independent.
	tokenSum [sha256.Size]byte

	api *http.ServeMux
	ui  http.Handler

	// baseCtx is the session base context: values of the caller's ctx but no
	// cancellation from it. It is cancelled only after sessions are closed.
	baseCtx    context.Context
	baseCancel context.CancelFunc
	// streamCtx is cancelled when the stop signal arrives so long-lived
	// stream handlers return and Shutdown can complete.
	streamCtx    context.Context
	streamCancel context.CancelFunc

	// closeSessions closes every web session and waits for them (set by the
	// session table, T13). It must honor ctx.
	closeSessions func(ctx context.Context)

	// localHost reports the host view of a session this process hosts
	// (web_self, including sessions whose registration failed). The session
	// table sets it in T13; nil means no local sessions.
	localHost func(sessionID string) (hostDTO, bool)

	// bcast is the in-process subscription table of the live stream; the web
	// front end (T12) publishes the in-memory events of its sessions to it.
	bcast        *broadcaster
	streamTiming streamTiming
	// streamActive counts running stream handlers (tests assert it returns to
	// zero instead of using a goroutine-leak library).
	streamActive atomic.Int64
	// pendingSessions lists the sessions of this process that wait for an
	// answer; the session event carries it. Set by the front end in T12.
	pendingSessions func() []string
	// frontOf finds the web front end of a session this process hosts (nil =
	// none); the stream replays its open questions and returned text and adds
	// its State. Set by the session table in T13.
	frontOf func(sessionID string) *frontend

	// hosts is the table of the web sessions this process hosts (T13); it
	// installs the hooks above.
	hosts *hostTable

	// stop is the condition shared by the HTTP writes and hosted session loops:
	// accepted stops seal every hosted session and refuse new turns. shutdownCh
	// lets the admin endpoint start the same Serve shutdown as Ctrl-C.
	stop         *stopController
	shutdownCh   chan struct{}
	shutdownOnce sync.Once
	pid          int
	startedAt    time.Time

	// dirKeyFn normalizes a cwd into (display form, grouping key). nil means
	// personal.NormalizeDirKey; tests replace it to count the calls.
	dirKeyFn func(string) (norm, key string)
	// slowAfter overrides the slow-request threshold (zero = one second).
	slowAfter time.Duration
}

// NewServer validates addr (loopback only), binds it and prepares the
// handler. Nothing is served until Serve is called.
func NewServer(ctx context.Context, deps Deps, addr string) (*Server, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	if !isLoopbackHost(host) {
		return nil, fmt.Errorf("listen address %q is not a loopback address", addr)
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", addr, err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())

	s := &Server{deps: deps, ln: ln, port: port, api: http.NewServeMux(), bcast: newBroadcaster(), streamTiming: defaultStreamTiming,
		shutdownCh: make(chan struct{}), pid: os.Getpid()}
	if deps.Now != nil {
		s.startedAt = deps.Now()
	} else {
		s.startedAt = time.Now().UTC()
	}
	s.stop = newStopController(s.pendingStopWork)
	s.log = deps.Logger
	if s.log == nil {
		s.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	s.hosts = newHostTable(s)
	s.hosts.install()
	s.token = hex.EncodeToString(raw[:])
	s.tokenSum = sha256.Sum256([]byte(s.token))
	s.baseCtx, s.baseCancel = context.WithCancel(context.WithoutCancel(ctx))
	s.streamCtx, s.streamCancel = context.WithCancel(context.Background())

	if deps.UI != nil {
		s.ui, _ = webui.HandlerFS(deps.UI)
	} else {
		s.ui, _ = webui.Handler()
	}
	s.registerReadAPI()
	s.registerChatAPI()
	s.registerAdminAPI()
	s.srv = &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return s.streamCtx },
	}
	return s, nil
}

// isLoopbackHost accepts "localhost" and loopback IP literals.
func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// URL is the address to open: the token rides in the hash query so it never
// reaches the server in a request line or a Referer. path is a route such as
// "/" or "/s/<id>/timeline".
func (s *Server) URL(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return "http://127.0.0.1:" + s.port + "/#" + path + sep + "t=" + s.token
}

// BaseContext is the context web sessions open and run under. It does not
// follow the signal context.
func (s *Server) BaseContext() context.Context { return s.baseCtx }

// ListenAddr is the actual loopback host:port the server bound. The CLI writes
// it, together with AccessToken, to the local run record so a second launch
// can reuse this instance.
func (s *Server) ListenAddr() string { return s.ln.Addr().String() }

// AccessToken is the per-process bearer token. Only the CLI's local run record
// (mode 0600 under SUGA_HOME/run) writes it to disk; server logs never contain
// it.
func (s *Server) AccessToken() string { return s.token }

// RunningTurns is the number of web-session turns running in this process.
func (s *Server) RunningTurns() int { return s.hosts.runningTurns() }

// Serve blocks until stop is done, then shuts down in order: streams are
// closed, web sessions are closed (up to 10s), the base context is cancelled.
func (s *Server) Serve(stop context.Context) error {
	// The address has no token so it is safe to log.
	s.log.Info("suga web listening", "addr", s.ln.Addr().String())
	errc := make(chan error, 1)
	go func() { errc <- s.srv.Serve(s.ln) }()
	idleCtx, stopIdle := context.WithCancel(context.Background())
	defer stopIdle()
	go s.hosts.idleLoop(idleCtx)

	select {
	case err := <-errc:
		s.streamCancel()
		if s.closeSessions != nil {
			sessCtx, sessCancel := context.WithTimeout(context.Background(), closeTimeout)
			s.closeSessions(sessCtx)
			sessCancel()
		}
		s.baseCancel()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-stop.Done():
	case <-s.shutdownCh:
	}

	stopIdle()
	s.streamCancel()
	shutCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	err := s.srv.Shutdown(shutCtx)
	if err != nil {
		// Stragglers (hung non-stream requests) must not block exit.
		_ = s.srv.Close()
	}
	if s.closeSessions != nil {
		sessCtx, sessCancel := context.WithTimeout(context.Background(), closeTimeout)
		s.closeSessions(sessCtx)
		sessCancel()
	}
	s.baseCancel()
	<-errc
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// handler builds the middleware chain: headers → Host → (static | API: timing →
// token → Origin → body limit).
func (s *Server) handler() http.Handler {
	api := s.timeRequests(s.requireToken(s.requireSameOrigin(s.limitBody(http.HandlerFunc(s.serveAPI)))))
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", s.staticOnly(s.ui))
	return s.securityHeaders(s.requireHost(mux))
}

// securityHeaders applies to every response, error ones included.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// requireHost rejects any Host that is not this listener's loopback name, so a
// DNS-rebound page cannot talk to the server.
func (s *Server) requireHost(next http.Handler) http.Handler {
	allowed := map[string]bool{
		"127.0.0.1:" + s.port: true,
		"localhost:" + s.port: true,
		"[::1]:" + s.port:     true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[strings.ToLower(r.Host)] {
			s.writeError(w, http.StatusForbidden, codeForbiddenHost, errors.New("host not allowed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// staticOnly serves the front end for read methods; it needs no token because
// the assets carry no session data.
func (s *Server) staticOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			s.writeError(w, http.StatusMethodNotAllowed, codeBadRequest, errors.New("method not allowed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireToken checks the Bearer token in constant time.
func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(sum[:], s.tokenSum[:]) != 1 {
			s.writeError(w, http.StatusUnauthorized, codeUnauthorized, errors.New("missing or invalid token"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireSameOrigin rejects a POST whose Origin is not this server's own
// origin. A POST without Origin (non-browser client) passes: the token is the
// credential there.
func (s *Server) requireSameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r.Host) {
				s.writeError(w, http.StatusForbidden, codeForbiddenOrigin, errors.New("cross-origin request rejected"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

// limitBody reads the whole body through MaxBytesReader before the handler
// runs, so an oversized body is a 413 no matter how the handler reads it, and
// a handler never sees a body that is over the limit.
func (s *Server) limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
			if err != nil {
				var tooBig *http.MaxBytesError
				if errors.As(err, &tooBig) {
					s.writeError(w, http.StatusRequestEntityTooLarge, codeBodyTooLarge, fmt.Errorf("request body exceeds %d bytes", maxBodyBytes))
					return
				}
				s.writeError(w, http.StatusBadRequest, codeBadRequest, err)
				return
			}
			r.Body = io.NopCloser(strings.NewReader(string(data)))
		}
		next.ServeHTTP(w, r)
	})
}

// serveAPI dispatches to the registered routes; anything unregistered is a
// JSON 404 rather than the mux's plain-text one.
func (s *Server) serveAPI(w http.ResponseWriter, r *http.Request) {
	if _, pattern := s.api.Handler(r); pattern == "" {
		s.writeError(w, http.StatusNotFound, codeNotFound, errors.New("no such endpoint"))
		return
	}
	s.api.ServeHTTP(w, r)
}

package cli

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
)

// runOpenEnv is an isolated run home with a local provider; run executes `suga
// run <args>` through the root app (real command dispatch).
type runOpenEnv struct {
	t        *testing.T
	dbPath   string
	provider *clearCtxProvider
}

func newRunOpenEnv(t *testing.T) *runOpenEnv {
	t.Helper()
	dbPath := setupClearCtxHome(t)
	provider := newClearCtxProvider()
	server := httptest.NewServer(provider.serve(t))
	t.Cleanup(server.Close)
	setTestProvider(t, server.URL)
	return &runOpenEnv{t: t, dbPath: dbPath, provider: provider}
}

func (e *runOpenEnv) run(args ...string) (stdout, stderr string, err error) {
	var out, diag bytes.Buffer
	argv := append([]string{"run", "--output-format", "stream-json", "--read-only"}, args...)
	err = newCLI(context.Background(), strings.NewReader(""), &out, &diag).RunWithArgs(argv)
	return out.String(), diag.String(), err
}

func (e *runOpenEnv) sessions() []store.Session {
	e.t.Helper()
	repo, err := store.Open(e.dbPath)
	assert.NoErr(e.t, err)
	defer repo.Close()
	list, err := repo.ListSessions(context.Background())
	assert.NoErr(e.t, err)
	return list
}

func (e *runOpenEnv) session(id string) (store.Session, bool) {
	for _, s := range e.sessions() {
		if s.ID == id {
			return s, true
		}
	}
	return store.Session{}, false
}

func (e *runOpenEnv) clearedEvents(id string) int {
	e.t.Helper()
	repo, err := store.Open(e.dbPath)
	assert.NoErr(e.t, err)
	defer repo.Close()
	events, err := repo.ListEvents(context.Background(), store.EventFilter{SessionID: id, Kinds: []string{store.EventContextCleared}})
	assert.NoErr(e.t, err)
	return len(events)
}

func TestRunDispatchOpensANewSessionTitledByThePrompt(t *testing.T) {
	e := newRunOpenEnv(t)
	long := strings.Repeat("title-of-a-long-prompt ", 20)
	out, _, err := e.run("--prompt", long)
	assert.NoErr(t, err)
	assert.Eq(t, true, strings.Contains(out, `"result":"reply-1"`))
	list := e.sessions()
	assert.Eq(t, 1, len(list))
	assert.Eq(t, store.OriginRun, store.SessionOrigin(list[0]))
	assert.Eq(t, true, list[0].Title != "")
	assert.Eq(t, true, strings.HasPrefix(strings.TrimSpace(long), strings.TrimSuffix(list[0].Title, "…")))
	assert.Eq(t, true, len(list[0].Title) < len(long))
	assert.Eq(t, true, strings.Contains(out, `"session_id":"`+list[0].ID+`"`))
}

func TestRunDispatchSessionIDCreatesThenContinues(t *testing.T) {
	e := newRunOpenEnv(t)
	_, _, err := e.run("--prompt", "first prompt", "--session-id", "open-session-id")
	assert.NoErr(t, err)
	s, ok := e.session("open-session-id")
	assert.Eq(t, true, ok)
	assert.Eq(t, "first prompt", s.Title)
	assert.Eq(t, store.OriginRun, store.SessionOrigin(s))

	// An existing id is continued: no second session, the title stays.
	_, _, err = e.run("--prompt", "second prompt", "--session-id", "open-session-id")
	assert.NoErr(t, err)
	assert.Eq(t, 1, len(e.sessions()))
	s, _ = e.session("open-session-id")
	assert.Eq(t, "first prompt", s.Title)
	assert.Eq(t, true, containsLine(e.provider.last(), "first prompt"))
	assert.Eq(t, 0, e.clearedEvents("open-session-id"))
}

func TestRunDispatchResumeContinuesAndMissingFails(t *testing.T) {
	e := newRunOpenEnv(t)
	_, _, err := e.run("--prompt", "seed", "--session-id", "resume-session-id")
	assert.NoErr(t, err)
	_, _, err = e.run("--prompt", "again", "--resume", "resume-session-id")
	assert.NoErr(t, err)
	assert.Eq(t, 1, len(e.sessions()))
	assert.Eq(t, true, containsLine(e.provider.last(), "seed"))

	_, _, err = e.run("--prompt", "again", "--resume", "no-such-session")
	assert.Eq(t, true, err != nil && strings.Contains(err.Error(), "no-such-session"))
	assert.Eq(t, 4, ExitCode(err))
	_, ok := e.session("no-such-session")
	assert.Eq(t, false, ok)
}

func TestRunDispatchFromStartsANewSession(t *testing.T) {
	e := newRunOpenEnv(t)
	_, _, err := e.run("--prompt", "source prompt", "--session-id", "from-source-session")
	assert.NoErr(t, err)

	_, _, err = e.run("--prompt", "handoff prompt", "--from", "from-source-session", "--session-id", "from-new-session-id")
	assert.NoErr(t, err)
	s, ok := e.session("from-new-session-id")
	assert.Eq(t, true, ok)
	assert.Eq(t, "handoff prompt", s.Title)
	assert.Eq(t, store.OriginRun, store.SessionOrigin(s))
	assert.Eq(t, 2, len(e.sessions()))

	// Without --session-id the new session gets a generated id.
	_, _, err = e.run("--prompt", "handoff again", "--from", "from-source-session")
	assert.NoErr(t, err)
	assert.Eq(t, 3, len(e.sessions()))

	_, _, err = e.run("--prompt", "x", "--from", "no-such-source")
	assert.Eq(t, true, err != nil && strings.Contains(err.Error(), "no-such-source"))
	assert.Eq(t, 3, len(e.sessions()))
}

func TestRunDispatchClearCtxOnlyClearsAnExistingSession(t *testing.T) {
	e := newRunOpenEnv(t)
	// A missing session is created and has nothing to clear.
	out, _, err := e.run("--prompt", "first ever", "--session-id", "dispatch-clear-session", "--clear-ctx")
	assert.NoErr(t, err)
	assert.Eq(t, false, strings.Contains(out, "context_cleared"))
	assert.Eq(t, 0, e.clearedEvents("dispatch-clear-session"))

	// The now existing session is cleared by --session-id ...
	_, _, err = e.run("--prompt", "second", "--session-id", "dispatch-clear-session", "--clear-ctx")
	assert.NoErr(t, err)
	assert.Eq(t, 1, e.clearedEvents("dispatch-clear-session"))
	assert.Eq(t, false, containsLine(e.provider.last(), "first ever"))

	// ... and by --resume.
	_, _, err = e.run("--prompt", "third", "--resume", "dispatch-clear-session", "--clear-ctx")
	assert.NoErr(t, err)
	assert.Eq(t, 2, e.clearedEvents("dispatch-clear-session"))
	assert.Eq(t, 1, len(e.sessions()))
}

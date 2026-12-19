package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gookit/cliui/interact/backend/readline"
	"github.com/gookit/cliui/interact/ui"
	"golang.org/x/term"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// resumePickLimit is how many sessions the resume picker offers (suga-vy40).
const resumePickLimit = 50

// errResumePickCancelled reports that the person left the picker (Esc, Ctrl-C):
// nothing is opened and the process exits 0, like the cwd check's cancel.
var errResumePickCancelled = errors.New("resume picker cancelled")

// resumePicker holds the two environment-dependent parts of the picker so unit
// tests can replace them: whether a picker may open at all, and the UI that
// chooses one row.
type resumePicker struct {
	// interactive reports whether both stdin and stdout are terminals.
	interactive func(stdin io.Reader, stdout io.Writer) bool
	// choose shows rows and returns the chosen session id, or
	// errResumePickCancelled.
	choose func(ctx context.Context, prompt string, rows []sessionRow, stdin io.Reader, stdout io.Writer) (string, error)
}

// defaultResumePicker is the real terminal picker; tests swap it.
var defaultResumePicker = resumePicker{
	interactive: func(stdin io.Reader, stdout io.Writer) bool {
		return isTerminalInput(stdin) && isTerminalOutput(stdout)
	},
	choose: chooseSessionRow,
}

// isTerminalOutput reports whether w is a terminal (the picker redraws in place).
func isTerminalOutput(w io.Writer) bool {
	file, ok := w.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

// applyResumePick lets --resume take a search word instead of a session id: a
// value that is a session id resumes it as before; otherwise, in an
// interactive chat, the person picks from the sessions matching it. It returns
// the options with ResumeID replaced by the chosen id. Run mode, a pipe, --from
// and --session-id never pick, so they keep failing with "session not found".
func applyResumePick(ctx context.Context, mode string, opts personalOptions, stdin io.Reader, stdout, stderr io.Writer, p resumePicker) (personalOptions, error) {
	if mode != "chat" || opts.ResumeID == "" || opts.FromID != "" || opts.SessionID != "" {
		return opts, nil
	}
	if !p.interactive(stdin, stdout) {
		return opts, nil
	}
	exists, err := sessionExists(ctx, opts.ResumeID)
	if err != nil || exists {
		// A store failure is left to the normal flow, which reports it.
		return opts, nil
	}
	notFound := personal.SessionNotFoundError{ID: opts.ResumeID}
	tr := cliTranslator()
	// First the sessions matching the word in this directory; none matching
	// falls back to this directory's recent sessions, with a notice. Passing an
	// exact session ID of another directory resumes it directly above.
	listing, err := listSessionRows(ctx, sessionsOptions{limit: resumePickLimit, query: opts.ResumeID}, time.Now())
	if err != nil {
		return opts, err
	}
	rows := listing.rows
	if len(rows) == 0 {
		listing, err = listSessionRows(ctx, sessionsOptions{limit: resumePickLimit}, time.Now())
		if err != nil {
			return opts, err
		}
		rows = listing.rows
		if len(rows) == 0 {
			return opts, notFound
		}
		fmt.Fprintln(stderr, cliText(tr, "cli.resume.no_match", map[string]any{"query": opts.ResumeID}))
	}
	id, err := p.choose(ctx, cliText(tr, "cli.resume.prompt"), rows, stdin, stdout)
	if err != nil {
		return opts, err
	}
	opts.ResumeID = id
	return opts, nil
}

// sessionExists reports whether id is a stored session.
func sessionExists(ctx context.Context, id string) (bool, error) {
	repo, err := openCoreStore()
	if err != nil {
		return false, err
	}
	defer repo.Close()
	_, err = repo.GetSession(ctx, id)
	if errors.Is(err, store.ErrSessionNotFound) {
		return false, nil
	}
	return err == nil, err
}

// chooseSessionRow is the real chooser: a filterable cliui select on the
// raw-terminal readline backend of cliui (it reads keys synchronously and leaves
// nothing pending, so chat gets every key typed after the pick). Esc and Ctrl-C cancel.
func chooseSessionRow(ctx context.Context, prompt string, rows []sessionRow, stdin io.Reader, stdout io.Writer) (string, error) {
	now := time.Now()
	items := make([]ui.Item, len(rows))
	for i, r := range rows {
		items[i] = ui.Item{Key: r.ID, Label: sessionPickLabel(r, now)}
	}
	sel := ui.NewSelect(prompt, items)
	sel.Filterable = true
	sel.PageSize = 10
	res, err := sel.RunWithIO(ctx, readline.NewStrict(), stdin, stdout)
	if errors.Is(err, ui.ErrAborted) {
		return "", errResumePickCancelled
	}
	if err != nil {
		return "", err
	}
	return res.Key, nil
}

// sessionPickLabel is the one line of a session in the picker:
// "title · age · directory", with the pin label in front when it has one.
func sessionPickLabel(r sessionRow, now time.Time) string {
	label := clip(orDash(oneLine(r.Title)), 60) + " · " + relativeAge(now, r.UpdatedAt) + " · " + orDash(shortDir(r.Cwd))
	if r.Pin != "" {
		label = "[" + clip(oneLine(r.Pin), 20) + "] " + label
	} else if r.Pinned {
		label = "[pin] " + label
	}
	return label
}

// relativeAge writes how long ago at was: 5m, 3h, 2d, then the date.
func relativeAge(now, at time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	}
	return at.Local().Format("2006-01-02")
}

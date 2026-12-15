package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/gookit/goutil/cflag/capp"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
)

// sessionsOptions are the filters of `suga session list`.
type sessionsOptions struct {
	limit        int
	since, until string
	query, cwd   string
	asJSON       bool
	// all lists sessions of every directory; the default scope is the current
	// working directory (design 2026-10-20, 会话列表默认当前目录).
	all bool
	// agents lists sub-agent sessions too (kept out by default: they belong
	// to the session that started them).
	agents bool
	// origin keeps only the sessions of one entry point (chat, run, acp, web or
	// agent); "all" lists every origin; empty means chat and web (older sessions
	// without an origin count as chat), plus sub-agent sessions with --agents.
	origin string
	// pin keeps only sessions explicitly marked as pinned.
	pin bool
}

// newSessionListCommand builds `suga session list` (alias `ls`): the session
// listing that used to sit at the top level as `suga sessions`.
func newSessionListCommand(ctx context.Context, stdout, stderr io.Writer) *capp.Cmd {
	opts := sessionsOptions{limit: 10}
	cmd := capp.NewCmd("list", "List sessions, newest first (default the last 10)", func(c *capp.Cmd) error {
		// Keyword arguments add to --query.
		if words := strings.Join(c.Arg("keywords").Strings(), " "); words != "" {
			opts.query = strings.TrimSpace(opts.query + " " + words)
		}
		if opts.all && opts.cwd != "" {
			// Prefix walking (--cwd) reaches into subdirectories; --all has no
			// directory at all, and the two answer different questions.
			return fmt.Errorf("--cwd and --all are mutually exclusive")
		}
		return runSessions(ctx, stdout, stderr, opts, time.Now())
	})
	cmd.Aliases = []string{"ls"}
	cmd.SetOutput(stderr)
	cmd.IntVar(&opts.limit, "limit", 10, "how many sessions to show, 0 shows all;;n")
	cmd.StringVar(&opts.since, "since", "", "only sessions active since: 12h, 7d, or a date like 2026-10-01")
	cmd.StringVar(&opts.until, "until", "", "only sessions last active before: 12h, 7d, or a date")
	cmd.StringVar(&opts.query, "query", "", "keywords (all must match) in the title, id, directory, model or the conversation;;q")
	cmd.StringVar(&opts.cwd, "cwd", "", "only sessions whose directory starts with this path (. = current directory)")
	cmd.BoolVar(&opts.all, "all", false, "list sessions of every directory (default: the current directory only)")
	cmd.BoolVar(&opts.asJSON, "json", false, "write a JSON array")
	cmd.BoolVar(&opts.agents, "agents", false, "list sub-agent sessions too (each names its parent session)")
	cmd.StringVar(&opts.origin, "origin", "", "only sessions this entry point created: chat, run, acp, web or agent; default chat and web (sessions without an origin count as chat); 'all' lists every origin")
	cmd.BoolVar(&opts.pin, "pin", false, "only pinned sessions")
	cmd.AddArg("keywords", "keywords, like --query", false, nil, true)
	return cmd
}

// sessionRow is one listed session (also the --json form).
type sessionRow struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Cwd         string    `json:"cwd"`
	Status      string    `json:"status"`
	Provider    string    `json:"provider,omitempty"`
	Model       string    `json:"model,omitempty"`
	SugaVersion string    `json:"suga_version,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// Match is a snippet of the conversation when the keyword matched there.
	Match string `json:"match,omitempty"`
	// Pin is the optional human-chosen label of a pinned session.
	Pin    string `json:"pin,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
	// Parent is the session that started this sub-agent session (--agents).
	Parent string `json:"parent,omitempty"`
	// Origin is the entry point that created the session (meta.origin); empty
	// for a session from before the key existed.
	Origin string `json:"origin,omitempty"`
}

// sessionListing is the filtered, newest-first result of listSessionRows plus
// what the printers need to explain it.
type sessionListing struct {
	rows []sessionRow
	// total counts the matches before opts.limit cut the list.
	total int
	// here is the normalized current directory (set in the default scope).
	here         string
	sameDirScope bool
	// otherDirs counts the sessions the default scope hides.
	otherDirs int
}

// listSessionRows builds the rows `suga session list` shows: scope, origin,
// time, keyword and exclusion filters applied, newest first, cut to opts.limit.
// The resume picker reuses it so both agree on what a keyword matches.
func listSessionRows(ctx context.Context, opts sessionsOptions, now time.Time) (sessionListing, error) {
	var from, to time.Time
	var err error
	if opts.since != "" {
		if from, err = parseWhen(opts.since, now); err != nil {
			return sessionListing{}, fmt.Errorf("--since: %w", err)
		}
	}
	if opts.until != "" {
		if to, err = parseWhen(opts.until, now); err != nil {
			return sessionListing{}, fmt.Errorf("--until: %w", err)
		}
	}
	// Default scope (no --cwd, no --all): the current directory and only it.
	// Its absolute form is resolved once; SameDir folds the case on Windows.
	var cwd, here string
	sameDirScope := opts.cwd == "" && !opts.all
	cwd = opts.cwd
	if cwd == "." {
		if cwd, err = os.Getwd(); err != nil {
			return sessionListing{}, err
		}
	}
	if sameDirScope {
		if here, err = os.Getwd(); err != nil {
			return sessionListing{}, err
		}
		here = personal.NormalizeDir(here)
	}
	repo, err := openCoreStore()
	if err != nil {
		return sessionListing{}, err
	}
	defer repo.Close()
	all, err := repo.ListSessions(ctx)
	if err != nil {
		return sessionListing{}, err
	}
	// Keywords match the session's own fields, or its conversation (the
	// ledger index; the first snippet is shown). A leading ! excludes a term.
	includeTerms, excludeTerms := sessionQueryTerms(opts.query)
	includeQuery := strings.Join(includeTerms, " ")
	snippets := map[string]string{}
	if len(includeTerms) > 0 {
		hits, err := repo.SearchEntries(ctx, store.EntrySearch{Query: includeQuery, Limit: 100, IncludeAgents: opts.agents})
		if err != nil {
			return sessionListing{}, err
		}
		for _, h := range hits {
			if _, seen := snippets[h.SessionID]; !seen {
				snippets[h.SessionID] = h.Snippet
			}
		}
	}
	excluded := map[string]bool{}
	for _, term := range excludeTerms {
		hits, err := repo.SearchEntries(ctx, store.EntrySearch{Query: term, Limit: 100, IncludeAgents: opts.agents})
		if err != nil {
			return sessionListing{}, err
		}
		for _, h := range hits {
			excluded[h.SessionID] = true
		}
	}
	terms := includeTerms
	var rows []sessionRow
	// inScope reports whether a session falls into the directory scope of this
	// call (the current directory by default, a path prefix or everything).
	inScope := func(s store.Session) bool {
		switch {
		case sameDirScope:
			// No recorded directory (older sessions) stays out of the default list
			// as well: --all is the way to see them.
			return s.Cwd != "" && personal.SameDir(s.Cwd, here)
		case cwd != "":
			return pathHasPrefix(s.Cwd, cwd)
		}
		return true
	}
	// otherDirs counts the sessions the default scope hides: an empty result
	// names their number, so a person notices the directory may be wrong.
	otherDirs := 0
	if sameDirScope {
		for _, s := range all {
			if s.Cwd == "" || store.IsAgentSession(s) || personal.SameDir(s.Cwd, here) {
				continue
			}
			otherDirs++
		}
	}
	for _, s := range all {
		if !from.IsZero() && s.UpdatedAt.Before(from) || !to.IsZero() && s.UpdatedAt.After(to) {
			continue
		}
		if store.IsAgentSession(s) && !opts.agents {
			continue
		}
		if !inScope(s) {
			continue
		}
		// Origin: --origin names one entry point, --origin all every one of them.
		// No --origin means chat and web, plus the sub-agent sessions (origin
		// agent) when --agents asks for them; run and ACP sessions stay out. A
		// session without meta.origin (created by an older suga) counts as chat so
		// an upgrade does not hide it.
		if !originWanted(store.SessionOrigin(s), opts.origin, opts.agents) {
			continue
		}
		if opts.pin && !store.PinnedSession(s) {
			continue
		}
		// Older sessions stored the whole first prompt as the title.
		pinned := store.PinnedSession(s)
		row := sessionRow{ID: s.ID, Title: personal.SessionTitle(s.Title), Cwd: s.Cwd, Status: s.Status, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, Origin: store.SessionOrigin(s), Pin: store.SessionPin(s), Pinned: pinned}
		row.Provider, _ = s.Meta["provider"].(string)
		row.Model, _ = s.Meta["model"].(string)
		row.SugaVersion, _ = s.Meta["suga_version"].(string)
		row.Parent = store.ParentSession(s)
		if len(terms) > 0 {
			own := strings.ToLower(strings.Join([]string{s.ID, s.Title, s.Cwd, row.Provider, row.Model, row.Pin}, " "))
			matched := true
			for _, t := range terms {
				matched = matched && strings.Contains(own, t)
			}
			if snippet, ok := snippets[s.ID]; !matched && ok {
				row.Match, matched = snippet, true
			}
			if !matched {
				continue
			}
		}
		if len(excludeTerms) > 0 {
			own := strings.ToLower(strings.Join([]string{s.ID, s.Title, s.Cwd, row.Provider, row.Model, row.Pin}, " "))
			excludedOwn := false
			for _, term := range excludeTerms {
				if strings.Contains(own, term) {
					excludedOwn = true
					break
				}
			}
			if excluded[s.ID] || excludedOwn {
				continue
			}
		}
		rows = append(rows, row)
	}
	total := len(rows)
	if opts.limit > 0 && len(rows) > opts.limit {
		rows = rows[:opts.limit]
	}
	return sessionListing{rows: rows, total: total, here: here, sameDirScope: sameDirScope, otherDirs: otherDirs}, nil
}

func runSessions(ctx context.Context, out, errOut io.Writer, opts sessionsOptions, now time.Time) error {
	listing, err := listSessionRows(ctx, opts, now)
	if err != nil {
		return err
	}
	rows, total, here, sameDirScope, otherDirs := listing.rows, listing.total, listing.here, listing.sameDirScope, listing.otherDirs
	if opts.asJSON {
		if rows == nil {
			rows = []sessionRow{}
		}
		writeEmptyHint(errOut, sameDirScope, here, otherDirs, rows)
		return json.NewEncoder(out).Encode(rows)
	}
	writeEmptyHint(errOut, sameDirScope, here, otherDirs, rows)
	if len(rows) == 0 {
		return nil
	}
	return writeSessionRows(out, rows, total, here, sameDirScope)
}

// newSessionPinCommand builds `suga session pin SID [PIN]`.
func newSessionPinCommand(ctx context.Context, stdout, stderr io.Writer) *capp.Cmd {
	cmd := capp.NewCmd("pin", "Pin a session so it can be listed with --pin", func(c *capp.Cmd) error {
		id := strings.TrimSpace(c.Arg("session").String())
		if id == "" {
			return errors.New("session pin: a session id is required")
		}
		patch := map[string]any{store.MetaPinned: true}
		if pin := strings.TrimSpace(c.Arg("pin").String()); pin != "" {
			patch[store.MetaPin] = pin
		}
		repo, err := openCoreStore()
		if err != nil {
			return err
		}
		defer repo.Close()
		if err := repo.PatchSessionMeta(ctx, id, patch); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "pinned session %s\n", id)
		return err
	})
	cmd.SetOutput(stderr)
	cmd.AddArg("session", "session id", true)
	cmd.AddArg("pin", "optional pin label", false)
	return cmd
}

// newSessionUnpinCommand builds `suga session unpin SID`.
func newSessionUnpinCommand(ctx context.Context, stdout, stderr io.Writer) *capp.Cmd {
	cmd := capp.NewCmd("unpin", "Remove a session pin", func(c *capp.Cmd) error {
		id := strings.TrimSpace(c.Arg("session").String())
		if id == "" {
			return errors.New("session unpin: a session id is required")
		}
		repo, err := openCoreStore()
		if err != nil {
			return err
		}
		defer repo.Close()
		if err := repo.PatchSessionMeta(ctx, id, map[string]any{store.MetaPinned: nil, store.MetaPin: nil}); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "unpinned session %s\n", id)
		return err
	})
	cmd.SetOutput(stderr)
	cmd.AddArg("session", "session id", true)
	return cmd
}

func sessionQueryTerms(query string) (include, exclude []string) {
	for _, term := range strings.Fields(strings.ToLower(query)) {
		if strings.HasPrefix(term, "!") && len(term) > 1 {
			exclude = append(exclude, strings.TrimPrefix(term, "!"))
			continue
		}
		include = append(include, term)
	}
	return include, exclude
}

// emptyScopeHint is the stderr line of an empty result (design 2026-10-20):
// it is the shared personal.EmptyScopeHint text, so the CLI and the ACP
// session/list hint agree word for word, in the configured language.
func emptyScopeHint(dir string, otherDirs int) string {
	return personal.EmptyScopeHintWithTranslator(cliTranslator(), dir, otherDirs)
}

// writeEmptyHint prints the empty-scope hint on stderr — also for --json, so
// stdout stays machine data. Only the plain default view hints: an empty
// filtered (--cwd, --since, --query) result reports the filters, not the scope.
func writeEmptyHint(errOut io.Writer, sameDirScope bool, here string, otherDirs int, rows []sessionRow) {
	if len(rows) > 0 {
		return
	}
	if sameDirScope {
		fmt.Fprintln(errOut, emptyScopeHint(here, otherDirs))
	}
}

// writeSessionRows renders the table; the header names the scope, so a list
// read from another directory never looks like the whole catalog.
func writeSessionRows(out io.Writer, rows []sessionRow, total int, here string, sameDirScope bool) error {
	tr := cliTranslator()
	if sameDirScope {
		fmt.Fprintln(out, cliText(tr, "cli.sessions.header", map[string]any{"cwd": here}))
	}
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "UPDATED\tID\tPIN\tMODEL\tSUGA\tTITLE\tDIRECTORY")
	for _, r := range rows {
		model := r.Model
		if r.Provider != "" {
			model = r.Provider + "/" + r.Model
		}
		title := clip(oneLine(r.Title), 40)
		if r.Parent != "" { // a sub-agent session (--agents) names its parent
			title = "[agent of " + r.Parent + "] " + title
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.UpdatedAt.Local().Format("01-02 15:04"), r.ID,
			orDash(r.Pin), orDash(model), orDash(r.SugaVersion), orDash(title), orDash(shortDir(r.Cwd)))
		if r.Match != "" {
			fmt.Fprintf(tw, "\t  ↳ %s\t\t\t\t\t\n", clip(oneLine(r.Match), 100))
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if total > len(rows) {
		_, err := fmt.Fprintln(out, cliText(tr, "cli.sessions.total", map[string]any{"shown": len(rows), "total": total}))
		return err
	}
	return nil
}

// parseWhen reads a point in time: a duration back from now (12h, 7d) or a
// local date / date-time (2026-10-01, 2026-10-01 15:04, RFC 3339).
func parseWhen(s string, now time.Time) (time.Time, error) {
	if d, err := parseSince(s); err == nil {
		return now.Add(-d), nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q: want 12h, 7d or a date like 2026-10-01", s)
}

// slashPath writes both separators as "/": sessions recorded on Windows are
// listed on any system.
func slashPath(p string) string { return strings.ReplaceAll(p, "\\", "/") }

// pathHasPrefix compares directories by their slash form, ignoring case
// (Windows paths).
func pathHasPrefix(dir, prefix string) bool {
	norm := func(p string) string { return strings.ToLower(strings.TrimRight(slashPath(p), "/")) }
	d, p := norm(dir), norm(prefix)
	return d == p || strings.HasPrefix(d, p+"/")
}

// shortDir keeps the last two path elements.
func shortDir(p string) string {
	parts := strings.Split(strings.TrimRight(slashPath(p), "/"), "/")
	if len(parts) <= 2 {
		return p
	}
	return "…/" + strings.Join(parts[len(parts)-2:], "/")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// originWanted reports whether a session of origin is listed for the --origin
// value want ("" = the default) and --agents. The default lists chat and web
// sessions (a session without meta.origin counts as chat).
func originWanted(origin, want string, agents bool) bool {
	if origin == "" {
		origin = store.OriginChat // an older session without meta.origin
	}
	switch want {
	case "all":
		return true
	case "":
		return origin == store.OriginChat || origin == store.OriginWeb || agents && origin == store.OriginAgent
	}
	return origin == want
}

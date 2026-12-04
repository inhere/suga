package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gookit/goutil/cflag/capp"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/wiring"
)

// newDataGCCommand builds `suga data gc`: remove sessions idle for longer than
// --older-than, or by origin class with --retention, and the file_remove trash
// entries past their retention (--trash: all of them) (only reports by default;
// --apply deletes). The ledger maintenance jobs that used to be switches of
// this command now have their own subcommands (data shrink-fts, data vacuum,
// data compress-spill). A deletion no longer VACUUMs by itself: the two
// results are reported separately (design 0.3, P3).
func newDataGCCommand(ctx context.Context, stdout, stderr io.Writer) *capp.Cmd {
	var olderThan string
	var apply, retention, trash bool
	cmd := capp.NewCmd("gc", "Remove sessions idle within --older-than or by origin class with --retention, and expired trash entries (dry run unless --apply)", func(c *capp.Cmd) error {
		if len(c.RemainArgs()) > 0 {
			return fmt.Errorf("usage: suga data gc [--older-than 30d | --retention] [--trash] [--apply]")
		}
		if retention && olderThan != "" {
			return fmt.Errorf("--retention and --older-than are two different selection rules; pass one of them")
		}
		var age time.Duration
		if olderThan != "" {
			var err error
			if age, err = parseSince(olderThan); err != nil {
				return fmt.Errorf("invalid --older-than %q: want <n>h or <n>d", olderThan)
			}
		}
		// Sessions: --retention, or --older-than (which with --trash selects trash
		// entries instead and leaves the sessions alone).
		sessionsRan := false
		switch {
		case retention:
			sessionsRan = true
			if err := runGCRetention(ctx, stdout, apply); err != nil {
				return err
			}
		case olderThan != "" && !trash:
			sessionsRan = true
			if err := runGC(ctx, stdout, time.Now().Add(-age), apply); err != nil {
				return err
			}
		}
		// The trash: the expired entries always; every entry with --trash, or
		// those older than --older-than.
		sel := trashGCSelect{all: trash}
		if trash {
			sel.olderThan = age
		}
		return runTrashGC(stdout, wiring.TrashDir(), time.Now(), sel, apply, !sessionsRan, olderThan)
	})
	cmd.SetOutput(stderr)
	cmd.StringVar(&olderThan, "older-than", "", "remove sessions not updated within this age, e.g. 30d or 12h")
	cmd.BoolVar(&apply, "apply", false, "delete for real (default: only list what would be removed)")
	cmd.BoolVar(&trash, "trash", false, "empty the whole file_remove trash, expired or not (with --older-than: only entries older than that); without it only expired trash entries are removed")
	cmd.BoolVar(&retention, "retention", false, "remove by origin class: gc.retention.interactive for chats, gc.retention.noninteractive for run/ACP/SDK sessions")
	return cmd
}

func runGC(ctx context.Context, out io.Writer, cutoff time.Time, apply bool) error {
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		return err
	}
	sessionsDir, err := appconfig.ResolveSessionsDir()
	if err != nil {
		return err
	}
	// An apply is a maintenance job: it holds the same run/maintenance.lock as
	// `data vacuum`, so two maintenance jobs never rewrite this ledger at once.
	if apply {
		lock, err := acquireMaintenanceLock(home)
		if err != nil {
			return err
		}
		defer func() { _ = lock.Close() }()
	}
	snapshotSettings, err := appconfig.ReadSnapshotSettings()
	if err != nil {
		return err
	}
	// The store is opened before the snapshot cleanup: that cleanup now reads the
	// store to find the workers that still run, whose checkpoints it keeps (design
	// D6).
	repo, err := openCoreStore()
	if err != nil {
		return err
	}
	defer repo.Close()
	// GC owns the sessions root, so it also performs the global checkpoint
	// cleanup. Existing snapshots are cleaned even when new snapshotting is off.
	snapshots := personal.NewSessionSnapshotsWithLimits(sessionsDir, personal.SnapshotLimits{
		MaxFileBytes: snapshotSettings.MaxFileBytes, MaxSessionBytes: snapshotSettings.MaxSessionBytes,
		MaxGlobalBytes: snapshotSettings.MaxGlobalBytes, KeepTurns: snapshotSettings.KeepTurns, KeepDays: snapshotSettings.KeepDays,
	})
	snapshots.SetRunningCheck(snapshotRunningCheck(repo))
	snapshotReport, err := snapshots.CleanupAll()
	if err != nil {
		if snapshotSettings.OnError == appconfig.SnapshotOnErrorDeny {
			return fmt.Errorf("clean snapshots: %w", err)
		}
		fmt.Fprintf(out, "warning: clean snapshots: %v\n", err)
	}
	reportSnapshotCleanupWithTranslator(out, snapshotReport, cliTranslator())

	// Never touch a session a live process uses: open chats are listed under
	// run/, and a running turn (chat or `run`) holds run/locks/<id>.lock.
	hold, err := newGCSessionHold(home)
	if err != nil {
		return err
	}
	defer hold.release()
	plan, err := repo.CollectGarbage(ctx, cutoff, hold.keep, false)
	if err != nil {
		return err
	}
	hold.protect(sessionIDsOf(plan.Sessions))

	report, err := repo.CollectGarbage(ctx, cutoff, hold.keep, apply)
	if err != nil {
		return err
	}
	for _, session := range report.Sessions {
		if dir, ok := sessionDir(sessionsDir, session.ID); ok {
			bytes, sizeErr := personal.SnapshotDirectoryBytes(filepath.Join(dir, "snapshots"))
			if sizeErr != nil {
				if snapshotSettings.OnError == appconfig.SnapshotOnErrorDeny {
					return fmt.Errorf("measure snapshots of %s: %w", session.ID, sizeErr)
				}
				fmt.Fprintf(out, "warning: measure snapshots of %s: %v\n", session.ID, sizeErr)
			} else {
				report.SnapshotBytes += bytes
			}
		}
	}
	if report.Applied {
		removeSessionFiles(out, home, sessionsDir, report.Sessions)
	}
	writeGCReport(out, report, cutoff)
	return nil
}

// snapshotRunningCheck is the running-session report the snapshot eviction of a
// CLI command installs: the workers of this process plus the ones whose meta
// heartbeat is still fresh. The store comes from the caller, which opens it once.
func snapshotRunningCheck(repo *store.Store) func(sessionID string) bool {
	return func(sessionID string) bool {
		if personal.WorkerRunning(sessionID) {
			return true
		}
		if repo == nil {
			return false
		}
		sess, err := repo.GetSession(context.Background(), sessionID)
		if err != nil {
			return false
		}
		return personal.MetaWorkerRunning(sess, time.Now())
	}
}

// reportSnapshotCleanup prints what the snapshot cleanup found in the tree:
// skipped call records (missing or corrupt meta.json) and stale half-written
// directories removed. Both are the repair path for a damaged snapshot tree.
func reportSnapshotCleanup(out io.Writer, report personal.SnapshotCleanupReport) {
	reportSnapshotCleanupWithTranslator(out, report, cliTranslator())
}

func reportSnapshotCleanupWithTranslator(out io.Writer, report personal.SnapshotCleanupReport, tr i18n.Translator) {
	if report.SkippedRecords == 0 && report.RepairedPartials == 0 {
		return
	}
	fmt.Fprintf(out, "%s\n", cliText(tr, "cli.data.gc.snapshots_report", map[string]any{"skipped": report.SkippedRecords, "repaired": report.RepairedPartials}))
}

// sessionDir returns sessions/<id> when id is a plain single path element; an
// id that could name another place (separators, "..", absolute) yields false,
// so a stored id can never make gc remove anything outside the sessions root.
func sessionDir(sessionsDir, id string) (string, bool) {
	if id == "" || id == "." || strings.ContainsAny(id, `/\\:`) || !filepath.IsLocal(id) {
		return "", false
	}
	return filepath.Join(sessionsDir, id), true
}

func writeGCReport(out io.Writer, report store.GCReport, cutoff time.Time) {
	tr := cliTranslator()
	for _, session := range report.Sessions {
		title := session.Title
		if title == "" {
			title = "-"
		}
		fmt.Fprintf(out, "%s\t%s\t%s\n", session.ID, session.UpdatedAt.Local().Format("2006-01-02 15:04"), title)
	}
	fmt.Fprintf(out, "%s\n", cliText(tr, "cli.data.gc.summary", map[string]any{"verb": gcRemovalVerb(tr, report.Applied), "sessions": len(report.Sessions), "before": cutoff.Local().Format("2006-01-02 15:04"), "events": report.Events, "bytes": report.SnapshotBytes}))
	if !report.Applied {
		fmt.Fprint(out, cliText(tr, "cli.data.gc.apply"))
	} else {
		// Freeing the file back to the disk is a separate job with its own
		// report: apply only says which rows are gone (design 0.3, P3).
		fmt.Fprint(out, cliText(tr, "cli.data.gc.vacuum"))
	}
	fmt.Fprintln(out)
}

// removeSessionFiles removes what lives outside the database: the readable
// per-session transcript (transcripts/<id>.jsonl) is removed with its session
// whatever the current transcripts setting, since an earlier run may have
// written it, and so is the session directory (sessions/<id>/, externalised
// tool outputs and snapshots). A failure is a warning: the rows are gone
// already.
func removeSessionFiles(out io.Writer, home, sessionsDir string, sessions []store.Session) {
	for _, session := range sessions {
		if err := os.Remove(filepath.Join(home, "transcripts", session.ID+".jsonl")); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(out, "warning: remove transcript of %s: %v\n", session.ID, err)
		}
		if dir, ok := sessionDir(sessionsDir, session.ID); ok {
			if err := os.RemoveAll(dir); err != nil {
				fmt.Fprintf(out, "warning: remove session directory of %s: %v\n", session.ID, err)
			}
		}
	}
}

// gcSessionHold keeps the sessions of a running suga process out of a removal:
// the ones registered under run/ and the ones whose session lock cannot be
// taken (a turn is using them right now). The age-based and the retention-based
// removal protect their candidates the same way.
type gcSessionHold struct {
	keep     map[string]bool
	lockRoot string
	held     []*personalprocess.SessionLock
}

// newGCSessionHold lists what is running right now.
func newGCSessionHold(home string) (*gcSessionHold, error) {
	keep := map[string]bool{}
	records, err := personalprocess.List(filepath.Join(home, "run"))
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		keep[record.SessionID] = true
	}
	return &gcSessionHold{keep: keep, lockRoot: filepath.Join(home, "run", "locks")}, nil
}

// protect takes the session lock of every id and holds it until release, so no
// turn can start on a session this run is about to delete. A lock that cannot
// be taken marks the session kept (busy).
func (h *gcSessionHold) protect(ids []string) {
	for _, id := range ids {
		lock, err := personalprocess.AcquireSessionLock(h.lockRoot, id, 0)
		if err != nil {
			h.keep[id] = true // busy: some process is using it right now
			continue
		}
		h.held = append(h.held, lock)
	}
}

func (h *gcSessionHold) release() {
	for _, lock := range h.held {
		_ = lock.Close()
	}
	h.held = nil
}

// sessionIDsOf lists the ids the store reports for removal.
func sessionIDsOf(sessions []store.Session) []string {
	out := make([]string, 0, len(sessions))
	for _, session := range sessions {
		out = append(out, session.ID)
	}
	return out
}

// runGCRetention runs `suga data gc --retention`: it applies the per-class
// retention periods (gc.retention.interactive / gc.retention.noninteractive)
// instead of one shared age. A first pass plans and takes the locks of its
// candidates, the second one applies the same selection; both are dry runs
// without --apply.
func runGCRetention(ctx context.Context, out io.Writer, apply bool) error {
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		return err
	}
	settings, err := appconfig.ReadGCRetentionSettings()
	if err != nil {
		return err
	}
	sessionsDir, err := appconfig.ResolveSessionsDir()
	if err != nil {
		return err
	}
	if apply {
		lock, err := acquireMaintenanceLock(home)
		if err != nil {
			return err
		}
		defer func() { _ = lock.Close() }()
	}
	repo, err := openCoreStore()
	if err != nil {
		return err
	}
	defer repo.Close()
	hold, err := newGCSessionHold(home)
	if err != nil {
		return err
	}
	defer hold.release()
	policy := store.GCRetentionPolicy{Interactive: settings.Interactive, NonInteractive: settings.NonInteractive}
	now := time.Now()
	plan, err := repo.CollectGarbageByRetention(ctx, now, policy, hold.keep, false)
	if err != nil {
		return err
	}
	hold.protect(sessionIDsOf(plan.Sessions()))
	report, err := repo.CollectGarbageByRetention(ctx, now, policy, hold.keep, apply)
	if err != nil {
		return err
	}
	if report.Applied {
		removeSessionFiles(out, home, sessionsDir, report.Sessions())
	}
	writeRetentionReport(out, report)
	return nil
}

// writeRetentionReport prints one line per class (sessions, entries, estimated
// bytes) and then what the run removes. The estimate is not a reclaim promise:
// only a VACUUM returns space to the disk.
func writeRetentionReport(out io.Writer, report store.GCRetentionReport) {
	tr := cliTranslator()
	for _, class := range report.Classes() {
		name := cliText(tr, "cli.data.retention.noninteractive")
		if class.Interactive {
			name = cliText(tr, "cli.data.retention.interactive")
		}
		fmt.Fprintf(out, "%s\n", cliText(tr, "cli.data.retention.class", map[string]any{"name": name, "retention": humanDuration(class.Retention), "sessions": len(class.Sessions), "entries": class.Entries, "bytes": humanBytes(class.EstimatedBytes)}))
	}
	fmt.Fprintf(out, "%s\n", cliText(tr, "cli.data.retention.summary", map[string]any{
		"verb":     gcRemovalVerb(tr, report.Applied),
		"sessions": len(report.Sessions()),
		"bytes":    humanBytes(report.Interactive.EstimatedBytes + report.NonInteractive.EstimatedBytes),
	}))
	if !report.Applied {
		fmt.Fprintln(out, cliText(tr, "cli.data.retention.apply"))
	} else {
		// The deletion and the file rewrite are two separate reports.
		fmt.Fprintln(out, cliText(tr, "cli.data.retention.vacuum"))
	}
}

// gcRemovalVerb is the verb of a gc summary line: the past one once --apply ran,
// the future one for the dry run.
func gcRemovalVerb(tr i18n.Translator, applied bool) string {
	if applied {
		return cliText(tr, "cli.data.gc.verb.deleted")
	}
	return cliText(tr, "cli.data.gc.verb.delete")
}

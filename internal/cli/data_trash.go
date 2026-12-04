package cli

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// trashBigBytes is the trash size from which `data usage` also suggests
// emptying it (data gc --trash), not only purging the expired entries.
const trashBigBytes int64 = 256 << 20

// usageTrashLargest is how many of the biggest entries the usage report names.
const usageTrashLargest = 3

// collectTrashUsage measures the file_remove trash for `suga data usage`: the
// count and size of the entries, the expired part, the biggest entries and the
// gc command that acts on it. A missing or unreadable trash is an empty one.
func collectTrashUsage(dir string, now time.Time, tr i18n.Translator) store.UsageTrash {
	rep := store.UsageTrash{Dir: dir}
	if dir == "" {
		return rep
	}
	entries, err := native.ListTrash(dir, now, true)
	if err != nil {
		return rep
	}
	for _, e := range entries {
		rep.Entries++
		rep.Bytes += e.Bytes
		if e.Expired {
			rep.ExpiredEntries++
			rep.ExpiredBytes += e.Bytes
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Bytes > entries[j].Bytes })
	for _, e := range entries[:min(len(entries), usageTrashLargest)] {
		rep.Largest = append(rep.Largest, store.UsageTrashEntry{Name: e.Name, Bytes: e.Bytes, RemovedAt: e.At, Origin: e.Origin})
	}
	switch {
	case rep.Bytes >= trashBigBytes:
		rep.Suggestion = cliText(tr, "cli.data.usage.trash_hint_all", map[string]any{"bytes": humanBytes(rep.Bytes)})
		if rep.ExpiredEntries > 0 {
			rep.Suggestion = cliText(tr, "cli.data.usage.trash_hint_expired",
				map[string]any{"count": rep.ExpiredEntries, "bytes": humanBytes(rep.ExpiredBytes)}) + "; " + rep.Suggestion
		}
	case rep.ExpiredEntries > 0:
		rep.Suggestion = cliText(tr, "cli.data.usage.trash_hint_expired",
			map[string]any{"count": rep.ExpiredEntries, "bytes": humanBytes(rep.ExpiredBytes)})
	}
	return rep
}

// fillTrashUsage adds the trash section to a usage report and counts its bytes
// into the total.
func fillTrashUsage(rep *store.UsageReport) {
	rep.Trash = collectTrashUsage(wiring.TrashDir(), time.Now(), cliTranslator())
	rep.TotalBytes += rep.Trash.Bytes
}

// writeUsageTrash prints the trash rows of the usage table.
func writeUsageTrash(tw *tabwriter.Writer, rep store.UsageTrash, tr i18n.Translator) {
	fmt.Fprintf(tw, "%s\t%s\t%s\n", cliText(tr, "cli.data.usage.trash"),
		cliText(tr, "cli.data.usage.trash_cell", map[string]any{"count": rep.Entries, "expired": rep.ExpiredEntries,
			"expired_bytes": humanBytes(rep.ExpiredBytes)}), humanBytes(rep.Bytes))
}

// writeUsageTrashLargest prints the biggest trash entries below the table.
func writeUsageTrashLargest(out io.Writer, rep store.UsageTrash, tr i18n.Translator) error {
	if len(rep.Largest) == 0 {
		return nil
	}
	fmt.Fprintln(out, cliText(tr, "cli.data.usage.trash_largest"))
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, e := range rep.Largest {
		origin := e.Origin
		if origin == "" {
			origin = "-"
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", humanBytes(e.Bytes), e.RemovedAt.Local().Format("2006-01-02 15:04"), origin)
	}
	return tw.Flush()
}

// trashGCSelect says which trash entries `suga data gc` takes: the expired ones
// by default, every entry with --trash, those older than olderThan with
// --trash --older-than.
type trashGCSelect struct {
	all       bool
	olderThan time.Duration // with all: only entries older than this (0 = every entry)
}

func (s trashGCSelect) pick(entries []native.TrashEntry, now time.Time) []native.TrashEntry {
	var out []native.TrashEntry
	for _, e := range entries {
		switch {
		case !s.all && e.Expired, s.all && s.olderThan == 0, s.all && e.At.Before(now.Add(-s.olderThan)):
			out = append(out, e)
		}
	}
	return out
}

// runTrashGC lists (and with apply removes) the selected trash entries under
// the trash lock, and reports the count and the bytes. Without apply nothing is
// deleted. standalone: this is the whole gc run (no session part before it), so
// the dry run says how to apply.
func runTrashGC(out io.Writer, dir string, now time.Time, sel trashGCSelect, apply, standalone bool, olderText string) error {
	tr := cliTranslator()
	if dir == "" {
		return nil
	}
	entries, err := native.ListTrash(dir, now, true)
	if err != nil {
		return err
	}
	picked := sel.pick(entries, now)
	if apply && len(picked) > 0 {
		var removed int
		var bytes int64
		ran := native.WithTrashLock(dir, func() { removed, bytes = native.RemoveTrashEntries(picked) })
		if !ran {
			fmt.Fprintln(out, cliText(tr, "cli.data.gc.trash_busy"))
			return nil
		}
		writeTrashGCSummary(out, tr, true, removed, bytes, sel, olderText)
		return nil
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	var bytes int64
	for _, e := range picked {
		bytes += e.Bytes
		origin := e.Origin
		if origin == "" {
			origin = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", e.Name, e.At.Local().Format("2006-01-02 15:04"), humanBytes(e.Bytes), origin)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	writeTrashGCSummary(out, tr, false, len(picked), bytes, sel, olderText)
	if standalone && len(picked) > 0 {
		fmt.Fprintln(out, cliText(tr, "cli.data.gc.trash_apply"))
	}
	return nil
}

func writeTrashGCSummary(out io.Writer, tr i18n.Translator, applied bool, count int, bytes int64, sel trashGCSelect, olderText string) {
	scope := cliText(tr, "cli.data.gc.trash_scope_expired", map[string]any{"days": int(native.TrashRetention.Hours() / 24)})
	switch {
	case sel.all && sel.olderThan > 0:
		scope = cliText(tr, "cli.data.gc.trash_scope_older", map[string]any{"age": olderText})
	case sel.all:
		scope = cliText(tr, "cli.data.gc.trash_scope_all")
	}
	fmt.Fprintln(out, cliText(tr, "cli.data.gc.trash_summary", map[string]any{"verb": gcRemovalVerb(tr, applied),
		"count": count, "bytes": humanBytes(bytes), "scope": scope}))
}

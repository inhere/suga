package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// DefaultTrashMaxBytes is the default tools.remove.trash_max_bytes: the
	// most one file_remove may move into the trash. A bigger delete is only
	// done for good, and only when a person confirms it.
	DefaultTrashMaxBytes int64 = 256 << 20
	// DefaultTrashMaxTotal is the default tools.remove.trash_max_total: the
	// size above which the oldest trash entries are evicted.
	DefaultTrashMaxTotal int64 = 2 << 30
	// trashLockName is the lock file in the trash directory; whoever holds it
	// is the only process purging or evicting.
	trashLockName = ".purge.lock"
	// trashLockStale is how old a lock file must be to be taken over: a
	// crashed purge never blocks the next one for good.
	trashLockStale = 10 * time.Minute
)

// TrashEntry is one removal in the trash directory.
type TrashEntry struct {
	// Name is the directory name (<UTC stamp>-<random>); Path its absolute path.
	Name, Path string
	// At is the removal time read from the name.
	At time.Time
	// Bytes and Files are the content size (set only when listed with sizes).
	Bytes, Files int64
	// Origin is the removed path recorded in origin.json ("" when unreadable).
	Origin string
	// Expired: older than TrashRetention at the time of listing.
	Expired bool
}

// ListTrash lists the entries of trashDir, oldest first. Names that are not
// trash entries are skipped. withSize walks every entry to fill Bytes and
// Files (symlinks are not followed); a missing directory is an empty trash.
func ListTrash(trashDir string, now time.Time, withSize bool) ([]TrashEntry, error) {
	dirents, err := os.ReadDir(trashDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	cutoff := now.Add(-TrashRetention)
	var out []TrashEntry
	for _, e := range dirents {
		if !e.IsDir() || len(e.Name()) < len(trashStampLayout) {
			continue
		}
		at, perr := time.Parse(trashStampLayout, e.Name()[:len(trashStampLayout)])
		if perr != nil {
			continue
		}
		entry := TrashEntry{Name: e.Name(), Path: filepath.Join(trashDir, e.Name()), At: at, Expired: at.Before(cutoff)}
		entry.Origin = trashOriginPath(entry.Path)
		if withSize {
			entry.Bytes, entry.Files = dirSize(entry.Path)
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

// trashOriginPath reads the removed path from an entry's origin.json.
func trashOriginPath(entry string) string {
	raw, err := os.ReadFile(filepath.Join(entry, "origin.json"))
	if err != nil {
		return ""
	}
	var o struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(raw, &o) != nil {
		return ""
	}
	return o.Path
}

// dirSize totals the regular files below dir without following symlinks.
func dirSize(dir string) (bytes, files int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // best-effort: an unreadable part counts as nothing
		}
		if d.Type().IsRegular() {
			if info, ierr := d.Info(); ierr == nil {
				bytes += info.Size()
				files++
			}
		}
		return nil
	})
	return bytes, files
}

// TrashTotal is the summed size of entries.
func TrashTotal(entries []TrashEntry) (total int64) {
	for _, e := range entries {
		total += e.Bytes
	}
	return total
}

// RemoveTrashEntries deletes the entries; it returns how many were removed and
// their summed Bytes. The caller holds the trash lock when it should be the
// only one purging (WithTrashLock).
func RemoveTrashEntries(entries []TrashEntry) (removed int, bytes int64) {
	for _, e := range entries {
		if err := os.RemoveAll(e.Path); err == nil {
			removed++
			bytes += e.Bytes
		}
	}
	return removed, bytes
}

// WithTrashLock runs fn while holding <trashDir>/.purge.lock, so only one
// process purges or evicts at a time. It reports false, without running fn,
// when another process holds the lock (or the lock cannot be created):
// callers skip the work instead of waiting. The lock is a file created
// exclusively and removed afterwards; one older than trashLockStale is taken
// over, so a crashed holder blocks nobody for long. A trash directory that
// does not exist yet is not created: there is nothing to purge.
func WithTrashLock(trashDir string, fn func()) bool {
	lock := filepath.Join(trashDir, trashLockName)
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		if info, serr := os.Stat(lock); serr != nil || time.Since(info.ModTime()) < trashLockStale {
			return false
		}
		// Stale: replace it. Two takers racing here both remove and one of
		// them fails the exclusive create below.
		_ = os.Remove(lock)
		f, err = os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	}
	if err != nil {
		return false
	}
	_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
	_ = f.Close()
	defer os.Remove(lock)
	fn()
	return true
}

// PurgeExpiredTrash deletes the trash entries older than TrashRetention under
// the trash lock (best-effort: it skips when the lock is taken). It returns the
// number of removed entries and whether it ran.
func PurgeExpiredTrash(trashDir string, now time.Time) (removed int, ran bool) {
	entries, err := ListTrash(trashDir, now, false)
	if err != nil || len(entries) == 0 {
		return 0, err == nil
	}
	ran = WithTrashLock(trashDir, func() {
		var expired []TrashEntry
		for _, e := range entries {
			if e.Expired {
				expired = append(expired, e)
			}
		}
		removed, _ = RemoveTrashEntries(expired)
	})
	return removed, ran
}

// evictTrash removes the oldest entries until the trash is at most max bytes,
// never touching keep (the entry just added). Under the trash lock; skipped
// when it is taken. max <= 0 means no limit.
func evictTrash(trashDir string, now time.Time, max int64, keep string) {
	if max <= 0 {
		return
	}
	WithTrashLock(trashDir, func() {
		entries, err := ListTrash(trashDir, now, true)
		if err != nil {
			return
		}
		total := TrashTotal(entries)
		for _, e := range entries {
			if total <= max {
				return
			}
			if e.Path == keep {
				continue
			}
			if os.RemoveAll(e.Path) == nil {
				total -= e.Bytes
			}
		}
	})
}

// TrashOverflow describes a delete that does not fit the trash: the plan's
// bytes are over tools.remove.trash_max_bytes.
type TrashOverflow struct {
	// Abs is the absolute path, Rel the one shown (relative to its base).
	Abs, Rel     string
	Bytes, Files int64
	Limit        int64
}

// Refusal is what the model reads when the delete is refused: size, limit and
// the way out.
func (o TrashOverflow) Refusal() string {
	return fmt.Sprintf("file_remove: %s is %s (%d files), over the trash limit of %s (tools.remove.trash_max_bytes), "+
		"so it cannot go to the trash, and it is only deleted for good when a person confirms that. "+
		"Remove smaller parts one by one instead, or tell the user what should be deleted.",
		o.Rel, HumanBytes(o.Bytes), o.Files, HumanBytes(o.Limit))
}

// HumanBytes writes n with a binary unit (1.5GB, 256MB, 512B).
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	s := fmt.Sprintf("%.1f", float64(n)/float64(div))
	s = strings.TrimSuffix(s, ".0")
	return s + string("KMGTP"[exp]) + "B"
}

// TrashOverflowOf reports whether the call would move more than the trash
// limit into the trash. Approvers ask the person about it before the tool runs;
// the tool computes the same plan again when it executes and refuses unless a
// confirmation for this path is in the context.
func (t *FileRemoveTool) TrashOverflowOf(args map[string]any) (TrashOverflow, bool) {
	plan, err := PlanRemoveWithDirs(t.workspace, t.addDirs.WritePaths(), args)
	if err != nil {
		return TrashOverflow{}, false
	}
	return t.overflowOf(plan)
}

func (t *FileRemoveTool) overflowOf(plan RemovePlan) (TrashOverflow, bool) {
	if plan.Purge || t.trashMaxBytes <= 0 || plan.Bytes <= t.trashMaxBytes {
		return TrashOverflow{}, false
	}
	return TrashOverflow{Abs: plan.Abs, Rel: plan.Rel, Bytes: plan.Bytes, Files: plan.Files, Limit: t.trashMaxBytes}, true
}

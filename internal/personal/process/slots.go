// Registry slots: one process may register several sessions, each in its own
// slot with its own record file, socket and temporary file.

package process

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// KindChat is the Record.Kind of a chat process (what every Start* function
// registers).
const KindChat = "chat"

// KindWeb is the Record.Kind of a session a `suga web` process hosts.
const KindWeb = "web"

// slotTag is the file name part of a slot: empty for slot 0 (so the names of a
// single-session process do not change), ".<n>" for a slot n>=1.
func slotTag(slot int) string {
	if slot <= 0 {
		return ""
	}
	return "." + strconv.Itoa(slot)
}

// recordFileName is the record file of (pid, slot): <pid>.json or <pid>.<n>.json.
func recordFileName(pid, slot int) string {
	return fmt.Sprintf("%d%s.json", pid, slotTag(slot))
}

// recordTmpName is the temporary file a record is written through before it is
// renamed over its record file: one per slot, so two slots never share it.
func recordTmpName(pid, slot int) string {
	return recordFileName(pid, slot) + ".tmp"
}

// parseRecordFileName reads the PID and slot a record file name carries:
// <pid>.json is slot 0, <pid>.<n>.json with n>=1 is slot n. Any other shape
// (leading zeros, slot 0 spelled out, extra parts) is not a record file name.
func parseRecordFileName(name string) (pid, slot int, ok bool) {
	stem, found := strings.CutSuffix(name, ".json")
	if !found {
		return 0, 0, false
	}
	parts := strings.Split(stem, ".")
	if len(parts) < 1 || len(parts) > 2 {
		return 0, 0, false
	}
	pid, err := strconv.Atoi(parts[0])
	if err != nil || pid <= 0 || strconv.Itoa(pid) != parts[0] {
		return 0, 0, false
	}
	if len(parts) == 1 {
		return pid, 0, true
	}
	slot, err = strconv.Atoi(parts[1])
	if err != nil || slot < 1 || strconv.Itoa(slot) != parts[1] {
		return 0, 0, false
	}
	return pid, slot, true
}

// The slot table of this process: the slot numbers its registrations hold. The
// numbers are unique only inside the process (file names carry the PID), so a
// plain mutex-guarded set is all the allocation needs.
var (
	slotMu    sync.Mutex
	slotsHeld = map[int]bool{}
)

// AllocSlot reserves and returns the smallest slot number this process does not
// hold yet (0 when nothing is registered). Pass it as StartOptions.Slot; Close
// of the resulting Server returns it, and a caller whose StartWith fails
// returns it with ReleaseSlot. A chat registers with slot 0 and does not need
// AllocSlot.
func AllocSlot() int {
	slotMu.Lock()
	defer slotMu.Unlock()
	slot := 0
	for slotsHeld[slot] {
		slot++
	}
	slotsHeld[slot] = true
	return slot
}

// ReleaseSlot returns a slot reserved by AllocSlot to the table.
func ReleaseSlot(slot int) {
	slotMu.Lock()
	defer slotMu.Unlock()
	delete(slotsHeld, slot)
}

// markSlot records slot as held and reports whether it was free before.
func markSlot(slot int) bool {
	slotMu.Lock()
	defer slotMu.Unlock()
	if slotsHeld[slot] {
		return false
	}
	slotsHeld[slot] = true
	return true
}

// removeFileFn deletes one file of a registration; a variable so a test can make
// the delete fail.
var removeFileFn = os.Remove

// removeRetries and removeRetryDelay bound how long removeOwnFile keeps trying a
// delete that failed: on Windows a file another process has open (a `suga ps`
// or a scan reading the record) cannot be deleted until it closes it, which takes
// milliseconds. Without the retry a slot closed by a process that keeps running
// (an ACP server hosting other sessions) would leave a record under a live PID,
// and no scan removes that one.
var (
	removeRetries    = 10
	removeRetryDelay = 20 * time.Millisecond
)

// removeOwnFile deletes one file that belongs to the registration being cleaned
// up. A file that is already gone is the normal case; another failure is retried
// briefly (see removeRetries), then logged and left for the next scan to retry
// (GR109): it never changes the result of the scan or of Close.
func removeOwnFile(path string) {
	var err error
	for attempt := 0; attempt < removeRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(removeRetryDelay)
		}
		err = removeFileFn(path)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
	}
	slog.Warn("process registry: remove failed, the next scan retries", "path", path, "err", err)
}

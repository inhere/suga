// Client side of the process directory: scanning records, sending to a session, resolving selectors.

package process

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Scan is what reading a process directory found: the records it could read and
// the names of the record files it could not. A read of a record fails now and
// then on a loaded machine (a swapped-in page that does not come back in time),
// and such a file must not silently hide a session that is still running (issue
// suga-t0kp), so ScanDir reports it instead of dropping it like List does.
// Unreadable is empty in the normal case.
type Scan struct {
	Records []Record
	// Unreadable holds the file names below root of the record files that could
	// not be read (sorted). Their content is unknown: the session behind one of
	// them may well be online.
	Unreadable []string
}

// How a record file is read: one failed read can be a transient error of a
// loaded machine, so it is retried a few times before the file is reported as
// unreadable. The interval stays short: a directory listing of `suga ps` pays
// it only for a file that really fails.
const (
	recordReadAttempts = 3
	recordReadInterval = 20 * time.Millisecond
)

// recordReader reads one record file. ScanDir and readFileWith take it as a
// parameter, so a test can reproduce a failed read on every platform (a
// permission problem and a locked file behave differently per OS, the
// classification does not).
type recordReader func(path string) ([]byte, error)

// readFileWith reads one record file with read, retrying a failed read
// recordReadAttempts times in total. os.ErrNotExist is returned as it is: a
// record removed in the meantime belongs to a session that exited, which is a
// normal "not online" and not a read failure.
func readFileWith(path string, read recordReader) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		data, err := read(path)
		if err == nil || errors.Is(err, os.ErrNotExist) || attempt+1 >= recordReadAttempts {
			return data, err
		}
		time.Sleep(recordReadInterval)
	}
}

// List returns the records of the sessions that run right now. A record file
// whose read fails is left out: a listing (`suga ps`, gc, the short-name lookup)
// must not fail as a whole over one bad file. A caller that has to tell "no such
// session" from "cannot tell right now" reads the directory through ScanDir and
// resolves with ResolveScan.
func List(root string) ([]Record, error) {
	scan, err := ScanDir(root)
	if err != nil {
		return nil, err
	}
	return scan.Records, nil
}

// ScanDir reads the session records of root, keeping the records that could be
// read and naming the record files that could not: the caller decides what a
// failed read means for its question (see ResolveScan).
func ScanDir(root string) (Scan, error) { return scanDirWith(root, os.ReadFile) }

// scanDirWith is ScanDir with the record reader the reads go through.
func scanDirWith(root string, read recordReader) (Scan, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return Scan{Records: []Record{}}, nil
	}
	if err != nil {
		return Scan{}, err
	}
	records := make([]Record, 0)
	unreadable := make([]string, 0)
	for _, entry := range entries {
		// A name ending in .json that cannot be read as a file (a directory among
		// them) is reported like any other unreadable record: it is not dropped
		// silently, and nothing is removed on the strength of a name alone.
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(root, entry.Name())
		data, err := readFileWith(path, read)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				unreadable = append(unreadable, entry.Name())
			}
			continue
		}
		var record Record
		// The file name names a (pid, slot); a record whose own PID or slot differ
		// from it, or whose socket is not the trusted one of that pair, is not
		// trusted and is skipped untouched.
		namePID, nameSlot, named := parseRecordFileName(entry.Name())
		if json.Unmarshal(data, &record) != nil || record.PID <= 0 || !named || namePID != record.PID || nameSlot != record.Slot || !trustedSocket(record.Socket, root, record.PID, record.Slot) {
			continue
		}
		if !recordAlive(record) {
			// Only this record's own file and the trusted socket locations of its
			// (pid, slot) go: whichever of them the record named, only its dead
			// owner can have left either behind. Another slot of the same PID is
			// judged on its own record.
			removeOwnFile(path)
			for _, trusted := range trustedSocketPaths(root, record.PID, record.Slot) {
				removeOwnFile(trusted)
			}
			continue
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].SessionID < records[j].SessionID })
	sort.Strings(unreadable)
	return Scan{Records: records, Unreadable: unreadable}, nil
}

func Send(record Record, request Request) (Response, error) {
	if !recordAlive(record) {
		return Response{}, ErrNotOnline
	}
	conn, err := net.DialTimeout("unix", record.Socket, 2*time.Second)
	if err != nil {
		// The owner may have exited between the liveness check and the dial.
		if !recordAlive(record) {
			return Response{}, ErrNotOnline
		}
		return Response{}, fmt.Errorf("connect session socket: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if request.Type == "" {
		request.Type = "deliver"
	}
	request.SessionID = record.SessionID
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return Response{}, err
	}
	decoder := json.NewDecoder(conn)
	var response Response
	if err := decoder.Decode(&response); err != nil {
		return Response{}, err
	}
	if response.Error == codeImagesUnsupported {
		return response, ErrImagesUnsupported
	}
	if response.Error == codeImageRejected {
		return response, ErrImageRejected
	}
	if response.Error == "queue_full" {
		return response, ErrQueueFull
	}
	if response.Error == codeSessionClosed {
		return response, ErrNotOnline
	}
	if response.Error == codeUnknownMessage {
		return response, ErrUnknownMessage
	}
	if !response.OK {
		return response, fmt.Errorf("delivery failed: %s", response.Error)
	}
	// Only a message the server took into its queue or into the running turn is
	// waited for: one that goes straight into a turn (an idle chat) has nothing to
	// report later, which is the behaviour --wait always had. --wait-processed waits
	// for the terminal state of any message whose receiver still tracks it (design D4).
	if (!request.Wait && !request.WaitProcessed) ||
		(!response.Queued && !response.Steered && !request.WaitProcessed) {
		return response, nil
	}
	// Wait for the message's fate. A dropped connection means the chat died.
	_ = conn.SetDeadline(time.Time{})
	var final Response
	if err := decoder.Decode(&final); err != nil {
		return response, fmt.Errorf("%w: connection closed before the message ran", ErrNotOnline)
	}
	// A --wait-processed receipt that names its state (discarded at exit) is read by
	// the CLI like any other terminal state; the old error stays for --wait and for a
	// closing session that sent no state.
	if request.WaitProcessed && final.State == StateDiscarded {
		return final, nil
	}
	if final.Error == codeDiscarded || final.Error == codeSessionClosed {
		return final, fmt.Errorf("%w: the message was discarded before it ran", ErrNotOnline)
	}
	if request.WaitProcessed {
		// A --wait-processed sender reads the terminal state itself (the CLI decides
		// what exit code failed and discarded get): no error hides the state.
		return final, nil
	}
	if !final.OK {
		return final, fmt.Errorf("delivery failed: %s", final.Error)
	}
	return final, nil
}

var ErrNotOnline = errors.New("session process is not online")

// Status asks one running process for the state of a message ID (`suga send --id`,
// session_message action=status). ErrUnknownMessage means the process never saw the
// ID: it belongs to another process, or the chat restarted (design
// session-message-delivery D3).
func Status(record Record, id string) (string, error) {
	response, err := Send(record, Request{Type: TypeStatus, ID: id})
	if errors.Is(err, ErrUnknownMessage) {
		return "", ErrUnknownMessage
	}
	if err != nil {
		return "", err
	}
	return response.State, nil
}

// processAlive reports whether pid still runs the process that recorded procStart,
// for a caller that has no record (no socket to probe, see recordAlive).
func processAlive(pid int, procStart string) bool {
	return recordAlive(Record{PID: pid, ProcStart: procStart})
}

// The platform probes recordAlive builds on; variables so a test can simulate a
// process that exists but cannot be inspected (Windows ACCESS_DENIED on a system
// process that reused the PID, an unreadable /proc).
var (
	processExistsFn  = processExists
	processStartIDFn = processStartID
	probeSocketFn    = probeRecordSocket
)

// recordAlive reports whether the process that wrote record is still running.
// The PID alone is not proof: a dead owner's PID is soon reused. So the recorded
// start time is compared with the PID's current one. When the current start time
// cannot be read (the PID now belongs to a process this user may not open, or
// /proc is hidden) that comparison is impossible, and "cannot tell" must not mean
// "alive": the record's own session socket is probed instead, since a live suga
// answers there with its pid and a reused PID has no listener. An empty
// record.ProcStart (older record or unsupported platform) falls back to the PID alone.
func recordAlive(record Record) bool {
	if !processExistsFn(record.PID) {
		return false
	}
	if record.ProcStart == "" {
		return true
	}
	if current := processStartIDFn(record.PID); current != "" {
		return current == record.ProcStart
	}
	return probeSocketFn(record)
}

// probeRecordSocket pings the record's session socket with a short timeout and
// accepts the answer only when it names this record's PID and session (an older
// suga answers without them; reaching its socket at all still proves a listener).
func probeRecordSocket(record Record) bool {
	if record.Socket == "" {
		return false
	}
	for attempt := 0; attempt < 2; attempt++ {
		if probeOnce(record) {
			return true
		}
	}
	return false
}

func probeOnce(record Record) bool {
	conn, err := net.DialTimeout("unix", record.Socket, 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if err := json.NewEncoder(conn).Encode(Request{Type: "ping"}); err != nil {
		return false
	}
	var response Response
	if err := json.NewDecoder(conn).Decode(&response); err != nil || !response.OK {
		return false
	}
	return (response.PID == 0 || response.PID == record.PID) && (response.SessionID == "" || response.SessionID == record.SessionID)
}

// Resolve picks the live process a selector names. Three stages, each only
// ambiguous within itself: an exact session ID, then an exact short name
// (ignoring case), then a session ID prefix. The order matters, a full ID that
// is also another session's prefix or short name never turns ambiguous, and a
// short name that is also a prefix of several IDs still addresses one process.
func Resolve(records []Record, selector string) (Record, error) {
	selector = strings.TrimSpace(selector)
	// An empty selector would match every record without a short name below.
	if selector == "" {
		return Record{}, ErrNotOnline
	}
	stages := []func(Record) bool{
		func(record Record) bool { return record.SessionID == selector },
		func(record Record) bool { return strings.EqualFold(record.Name, selector) },
		func(record Record) bool { return strings.HasPrefix(record.SessionID, selector) },
	}
	for _, matches := range stages {
		var picked []Record
		for _, record := range records {
			if matches(record) {
				picked = append(picked, record)
			}
		}
		if len(picked) > 1 {
			// The candidates ride along so the caller can name them; delivery never
			// picks one itself.
			return Record{}, &AmbiguousError{Selector: selector, Candidates: picked}
		}
		if len(picked) == 1 {
			return picked[0], nil
		}
	}
	return Record{}, ErrNotOnline
}

var ErrAmbiguous = errors.New("session selector matches multiple processes")

// ErrRecordUnreadable is what ResolveScan reports when a selector matches none
// of the records that could be read while some record files of the directory
// could not be read at all: the session the selector names may be behind one of
// them, so the answer is "ask again", never "not online" (issue suga-t0kp).
var ErrRecordUnreadable = errors.New("session record cannot be read right now, try again")

// ResolveScan resolves selector against a scanned directory: Resolve over the
// records that could be read, with one difference. A selector that matches none
// of them while some record files could not be read gets ErrRecordUnreadable
// instead of ErrNotOnline, because the target may be one of those files; an
// ambiguous selector stays ambiguous (the target is certainly online), and an
// empty one stays a plain ErrNotOnline (it is a caller error, not a missing
// session).
func ResolveScan(scan Scan, selector string) (Record, error) {
	record, err := Resolve(scan.Records, selector)
	switch {
	case err == nil:
		return record, nil
	case len(scan.Unreadable) == 0, strings.TrimSpace(selector) == "", !errors.Is(err, ErrNotOnline):
		return record, err
	}
	return Record{}, fmt.Errorf("%w (%s)", ErrRecordUnreadable, strings.Join(scan.Unreadable, ", "))
}

package process

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// liveRecordFile writes the record of a session that is online right now (the
// PID of this test process) and returns it.
func liveRecordFile(t *testing.T, root, sessionID string) Record {
	t.Helper()
	record := Record{PID: os.Getpid(), SessionID: sessionID, Socket: filepath.Join(root, itoa(os.Getpid())+".sock"), Host: "test", State: "idle"}
	data, err := json.Marshal(record)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, itoa(record.PID)+".json"), data, 0o600)))
	return record
}

// stuckReader is a record reader that fails like a loaded machine does for the
// names in fail and reads every other file from disk. Failing a read by name is
// how a transient os.ReadFile failure is reproduced on every platform: an
// unreadable file is a permission problem on Unix and a sharing violation on
// Windows, while the classification of the error is the same.
func stuckReader(fail map[string]error) recordReader {
	return func(path string) ([]byte, error) {
		if err, stuck := fail[filepath.Base(path)]; stuck {
			return nil, err
		}
		return os.ReadFile(path)
	}
}

// strayRecord names a record file of a dead process that is listed but whose
// read fails, next to the live record of this test process.
func strayRecord(t *testing.T, root, name string) {
	t.Helper()
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, name), []byte("{}"), 0o600)))
}

// TestScanDirKeepsReadableRecordsAndNamesUnreadableOnes: one record file that
// cannot be read does not remove the other records from the listing (suga ps and
// the short-name lookup keep working), and it is reported instead of dropped
// (issue suga-t0kp).
func TestScanDirKeepsReadableRecordsAndNamesUnreadableOnes(t *testing.T) {
	root := shortProcessRoot(t)
	live := liveRecordFile(t, root, "session-live")
	strayRecord(t, root, "1.json")
	read := stuckReader(map[string]error{"1.json": errors.New("temporary read failure")})

	// List keeps its contract: the bad file is left out, the live record stays.
	records, err := List(root)
	assert.Require(t, assert.NoErr(t, err))
	assert.Len(t, records, 1)
	assert.Eq(t, live.SessionID, records[0].SessionID)

	// ScanDir surfaces what List leaves out, and a failed read of the bad file is
	// not a reason to drop the readable ones.
	scan, err := scanDirWith(root, read)
	assert.Require(t, assert.NoErr(t, err))
	assert.Len(t, scan.Records, 1)
	assert.Eq(t, live.SessionID, scan.Records[0].SessionID)
	assert.Eq(t, []string{"1.json"}, scan.Unreadable)

	// The unreadable record is kept for the next attempt: its owner may be online.
	_, err = os.Stat(filepath.Join(root, "1.json"))
	assert.NoErr(t, err)
}

// TestScanDirReportsDirectoryNamedLikeARecord is the same read failure through
// the real filesystem: a directory whose name ends in .json (a leftover an
// interrupted job or a person left behind) cannot be read either, and it is
// reported and left alone instead of silently swallowed or deleted.
func TestScanDirReportsDirectoryNamedLikeARecord(t *testing.T) {
	root := shortProcessRoot(t)
	liveRecordFile(t, root, "session-live")
	bad := filepath.Join(root, "5.json")
	assert.Require(t, assert.NoErr(t, os.Mkdir(bad, 0o700)))
	scan, err := ScanDir(root)
	assert.Require(t, assert.NoErr(t, err))
	assert.Len(t, scan.Records, 1)
	assert.Eq(t, []string{"5.json"}, scan.Unreadable)
	info, err := os.Stat(bad)
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, info.IsDir())
}

// TestScanDirTreatsRemovedRecordAsExitedSession: a record whose file disappears
// between the directory listing and the read belongs to a session that exited;
// that is a normal "not online", not a read failure.
func TestScanDirTreatsRemovedRecordAsExitedSession(t *testing.T) {
	root := shortProcessRoot(t)
	liveRecordFile(t, root, "session-live")
	strayRecord(t, root, "2.json")
	scan, err := scanDirWith(root, stuckReader(map[string]error{"2.json": fs.ErrNotExist}))
	assert.Require(t, assert.NoErr(t, err))
	assert.Len(t, scan.Records, 1)
	assert.Len(t, scan.Unreadable, 0)
	_, err = ResolveScan(scan, "session-gone")
	assert.True(t, errors.Is(err, ErrNotOnline))
}

// TestScanDirKeepsCleaningExitedSessions: an exited session is still left out of
// the listing and its record and socket are still removed, with or without an
// unreadable record next to it.
func TestScanDirKeepsCleaningExitedSessions(t *testing.T) {
	root := shortProcessRoot(t)
	liveRecordFile(t, root, "session-live")
	dead := Record{PID: int(^uint(0) >> 1), SessionID: "session-dead", Socket: filepath.Join(root, itoa(int(^uint(0)>>1))+".sock"), Host: "test"}
	data, err := json.Marshal(dead)
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, itoa(dead.PID)+".json"), data, 0o600)))
	assert.Require(t, assert.NoErr(t, os.WriteFile(dead.Socket, nil, 0o600)))
	strayRecord(t, root, "3.json")

	scan, err := scanDirWith(root, stuckReader(map[string]error{"3.json": errors.New("temporary read failure")}))
	assert.Require(t, assert.NoErr(t, err))
	assert.Len(t, scan.Records, 1)
	assert.Eq(t, "session-live", scan.Records[0].SessionID)
	for _, path := range []string{filepath.Join(root, itoa(dead.PID)+".json"), dead.Socket} {
		_, statErr := os.Stat(path)
		assert.True(t, errors.Is(statErr, os.ErrNotExist))
	}
}

// TestResolveScanTellsUnreadableFromOffline pins the resolution contract of the
// scanned directory: an unreadable record makes "no match" a retryable error, a
// real match, an ambiguous selector and an empty selector keep their answers.
func TestResolveScanTellsUnreadableFromOffline(t *testing.T) {
	live := Record{PID: 1, SessionID: "abc-1", Name: "suga-k7"}
	scan := Scan{
		Records:    []Record{live, {PID: 2, SessionID: "abc-2", Name: "same"}},
		Unreadable: []string{"9.json"},
	}
	t.Run("match among readable records wins", func(t *testing.T) {
		record, err := ResolveScan(scan, "suga-k7")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, live.SessionID, record.SessionID)
	})
	t.Run("ambiguous stays ambiguous", func(t *testing.T) {
		_, err := ResolveScan(scan, "abc-")
		assert.True(t, errors.Is(err, ErrAmbiguous))
	})
	t.Run("missing target may be unreadable", func(t *testing.T) {
		_, err := ResolveScan(scan, "suga-nowhere")
		assert.True(t, errors.Is(err, ErrRecordUnreadable))
		assert.False(t, errors.Is(err, ErrNotOnline))
		// The message names the files and says what to do.
		assert.ErrSubMsg(t, err, "9.json")
		assert.ErrSubMsg(t, err, "try again")
	})
	t.Run("empty selector stays a caller error", func(t *testing.T) {
		_, err := ResolveScan(scan, "  ")
		assert.True(t, errors.Is(err, ErrNotOnline))
	})
	t.Run("no unreadable record stays offline", func(t *testing.T) {
		_, err := ResolveScan(Scan{Records: scan.Records}, "suga-nowhere")
		assert.True(t, errors.Is(err, ErrNotOnline))
	})
}

// TestReadFileWithRetriesTransientFailure: a read that fails once or twice is
// repeated before the record is given up, which is what keeps a session from
// vanishing during a memory or IO spike; a missing file is not retried and a
// permanent failure is given up after the last attempt.
func TestReadFileWithRetriesTransientFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "4.json")
	assert.Require(t, assert.NoErr(t, os.WriteFile(path, []byte("record"), 0o600)))
	t.Run("transient failure is retried", func(t *testing.T) {
		attempts := 0
		data, err := readFileWith(path, func(p string) ([]byte, error) {
			attempts++
			if attempts < recordReadAttempts {
				return nil, errors.New("temporary read failure")
			}
			return os.ReadFile(p)
		})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "record", string(data))
		assert.Eq(t, recordReadAttempts, attempts)
	})
	t.Run("permanent failure gives up after the attempts", func(t *testing.T) {
		attempts := 0
		_, err := readFileWith(path, func(string) ([]byte, error) {
			attempts++
			return nil, errors.New("temporary read failure")
		})
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, recordReadAttempts, attempts)
	})
	t.Run("missing file is not retried", func(t *testing.T) {
		attempts := 0
		_, err := readFileWith(path, func(string) ([]byte, error) {
			attempts++
			return nil, fs.ErrNotExist
		})
		assert.True(t, errors.Is(err, fs.ErrNotExist))
		assert.Eq(t, 1, attempts)
	})
}

package process

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// startSlot registers one session of this test process in the given slot; every
// request it receives is reported on the returned channel.
func startSlot(t *testing.T, root, sessionID string, slot int) (*Server, chan string) {
	t.Helper()
	got := make(chan string, 4)
	server, err := StartWith(root, StartOptions{
		SessionID: sessionID, Name: sessionID + "-n", Cwd: t.TempDir(), Kind: "acp", Slot: slot,
		Deliver: func(mode, text, from string) (Delivery, <-chan error, error) {
			got <- sessionID + ":" + text
			return Delivery{Queued: true}, nil, nil
		},
	})
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = server.Close() })
	return server, got
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestRegistrySlots(t *testing.T) {
	t.Run("two slots of one process register, scan, ping and deliver", func(t *testing.T) {
		root := shortProcessRoot(t)
		first, firstGot := startSlot(t, root, "slot-a", 0)
		second, secondGot := startSlot(t, root, "slot-b", 1)
		pid := os.Getpid()

		assert.Eq(t, 0, first.Record().Slot)
		assert.Eq(t, 1, second.Record().Slot)
		assert.Eq(t, filepath.Join(root, itoa(pid)+".sock"), first.Record().Socket)
		assert.Eq(t, filepath.Join(root, itoa(pid)+".1.sock"), second.Record().Socket)
		assert.Eq(t, "acp", second.Record().Kind)
		assert.True(t, fileExists(filepath.Join(root, itoa(pid)+".json")))
		assert.True(t, fileExists(filepath.Join(root, itoa(pid)+".1.json")))

		records, err := List(root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, records, 2)
		for _, record := range []Record{first.Record(), second.Record()} {
			response, err := Send(record, Request{Type: "ping"})
			assert.Require(t, assert.NoErr(t, err))
			assert.True(t, response.OK)
			assert.Eq(t, record.SessionID, response.SessionID)
			response, err = Send(record, Request{Text: "hello", From: "gofer"})
			assert.Require(t, assert.NoErr(t, err))
			assert.True(t, response.Queued)
		}
		assert.Eq(t, "slot-a:hello", <-firstGot)
		assert.Eq(t, "slot-b:hello", <-secondGot)
	})

	t.Run("Close removes only its own slot", func(t *testing.T) {
		root := shortProcessRoot(t)
		first, _ := startSlot(t, root, "close-a", 0)
		second, _ := startSlot(t, root, "close-b", 1)
		pid := os.Getpid()

		assert.NoErr(t, second.Close())
		assert.False(t, fileExists(filepath.Join(root, itoa(pid)+".1.json")))
		assert.False(t, fileExists(filepath.Join(root, itoa(pid)+".1.sock")))
		assert.True(t, fileExists(filepath.Join(root, itoa(pid)+".json")))
		assert.True(t, fileExists(filepath.Join(root, itoa(pid)+".sock")))
		records, err := List(root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, records, 1)
		assert.Eq(t, "close-a", records[0].SessionID)
		response, err := Send(first.Record(), Request{Type: "ping"})
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, response.OK)
	})

	t.Run("Start of a slot leaves the socket of another slot alone", func(t *testing.T) {
		root := shortProcessRoot(t)
		first, _ := startSlot(t, root, "keep-a", 0)
		startSlot(t, root, "keep-b", 1)
		response, err := Send(first.Record(), Request{Type: "ping"})
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, response.OK)
	})

	t.Run("temporary files are per slot", func(t *testing.T) {
		assert.Eq(t, "42.json.tmp", recordTmpName(42, 0))
		assert.Eq(t, "42.3.json.tmp", recordTmpName(42, 3))
		root := shortProcessRoot(t)
		first, _ := startSlot(t, root, "tmp-a", 0)
		second, _ := startSlot(t, root, "tmp-b", 1)
		assert.NoErr(t, second.SetBusy(true))
		assert.NoErr(t, first.SetBusy(false))
		records, err := List(root)
		assert.Require(t, assert.NoErr(t, err))
		states := map[string]string{}
		for _, record := range records {
			states[record.SessionID] = record.State
		}
		assert.Eq(t, "idle", states["tmp-a"])
		assert.Eq(t, "busy", states["tmp-b"])
		matches, _ := filepath.Glob(filepath.Join(root, "*.tmp"))
		assert.Len(t, matches, 0)
	})

	t.Run("a reused PID's stale record is cleaned, the new process's slot stays", func(t *testing.T) {
		root := shortProcessRoot(t)
		live, _ := startSlot(t, root, "reuse-live", 1)
		pid := os.Getpid()
		if processStartID(pid) == "" {
			t.Skip("process start time is unavailable on this platform")
		}
		stale := Record{PID: pid, SessionID: "reuse-old", Socket: preferredSocketPath(root, pid, 0), ProcStart: "an-earlier-owner", Host: "test"}
		data, err := json.Marshal(stale)
		assert.Require(t, assert.NoErr(t, err))
		stalePath := filepath.Join(root, itoa(pid)+".json")
		assert.Require(t, assert.NoErr(t, os.WriteFile(stalePath, data, 0o600)))
		assert.Require(t, assert.NoErr(t, os.WriteFile(stale.Socket, nil, 0o600)))

		records, err := List(root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, records, 1)
		assert.Eq(t, "reuse-live", records[0].SessionID)
		assert.False(t, fileExists(stalePath))
		assert.False(t, fileExists(stale.Socket))
		assert.True(t, fileExists(filepath.Join(root, itoa(pid)+".1.json")))
		assert.True(t, fileExists(live.Record().Socket))
	})

	t.Run("a record whose slot differs from its file name is skipped", func(t *testing.T) {
		root := shortProcessRoot(t)
		pid := os.Getpid()
		write := func(name string, slot int) string {
			record := Record{PID: pid, SessionID: "mismatch-" + name, Slot: slot, Socket: preferredSocketPath(root, pid, slot), Host: "test"}
			data, err := json.Marshal(record)
			assert.Require(t, assert.NoErr(t, err))
			path := filepath.Join(root, name)
			assert.Require(t, assert.NoErr(t, os.WriteFile(path, data, 0o600)))
			return path
		}
		paths := []string{write(itoa(pid)+".2.json", 1), write(itoa(pid)+".json", 1), write(itoa(pid)+".1.json", 0)}
		// Not a record file name at all (slot 0 spelled out, leading zero).
		paths = append(paths, write(itoa(pid)+".0.json", 0), write(itoa(pid)+".01.json", 1))

		records, err := List(root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, records, 0)
		for _, path := range paths {
			assert.True(t, fileExists(path), path)
		}
	})

	t.Run("a record of an older version is recognized", func(t *testing.T) {
		root := shortProcessRoot(t)
		pid := os.Getpid()
		old := `{"pid":` + itoa(pid) + `,"session_id":"old-format","name":"","cwd":"","kind":"chat","socket":` +
			mustJSON(t, preferredSocketPath(root, pid, 0)) + `,"started_at":"2026-01-01T00:00:00Z","host":"test","state":"idle"}`
		assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, itoa(pid)+".json"), []byte(old), 0o600)))
		records, err := List(root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, records, 1)
		assert.Eq(t, 0, records[0].Slot)
		assert.Eq(t, "old-format", records[0].SessionID)

		// Slot 0 stays out of the JSON, so a new chat writes what it always wrote.
		data, err := json.Marshal(Record{PID: pid})
		assert.Require(t, assert.NoErr(t, err))
		assert.NotContains(t, string(data), `"slot"`)
		data, err = json.Marshal(Record{PID: pid, Slot: 2})
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, string(data), `"slot":2`)
	})

	t.Run("a failed delete of a dead record is logged as a warning", func(t *testing.T) {
		root := shortProcessRoot(t)
		deadPID := int(^uint(0) >> 1)
		dead := Record{PID: deadPID, SessionID: "dead", Slot: 1, Socket: preferredSocketPath(root, deadPID, 1), Host: "test"}
		data, err := json.Marshal(dead)
		assert.Require(t, assert.NoErr(t, err))
		recordPath := filepath.Join(root, itoa(deadPID)+".1.json")
		assert.Require(t, assert.NoErr(t, os.WriteFile(recordPath, data, 0o600)))
		assert.Require(t, assert.NoErr(t, os.WriteFile(dead.Socket, nil, 0o600)))

		var logs bytes.Buffer
		origLogger, origRemove := slog.Default(), removeFileFn
		t.Cleanup(func() { slog.SetDefault(origLogger); removeFileFn = origRemove })
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		removeFileFn = func(path string) error { return errors.New("injected delete failure") }
		origDelay := removeRetryDelay
		removeRetryDelay = time.Millisecond
		t.Cleanup(func() { removeRetryDelay = origDelay })

		scan, err := ScanDir(root)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, scan.Records, 0)
		assert.StrContains(t, logs.String(), "level=WARN")
		assert.StrContains(t, logs.String(), "injected delete failure")
		assert.StrContains(t, logs.String(), filepath.Base(recordPath))
		assert.StrContains(t, logs.String(), filepath.Base(dead.Socket))
		// Nothing was removed, so the next scan retries.
		assert.True(t, fileExists(recordPath))
		assert.True(t, fileExists(dead.Socket))
	})
	t.Run("a delete that fails briefly is retried (a reader had the file open)", func(t *testing.T) {
		root := shortProcessRoot(t)
		path := filepath.Join(root, "1.2.json")
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, []byte("{}"), 0o600)))

		var logs bytes.Buffer
		origLogger, origRemove, origDelay := slog.Default(), removeFileFn, removeRetryDelay
		t.Cleanup(func() { slog.SetDefault(origLogger); removeFileFn = origRemove; removeRetryDelay = origDelay })
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		removeRetryDelay = time.Millisecond
		failures := 2
		removeFileFn = func(p string) error {
			if failures > 0 {
				failures--
				return errors.New("sharing violation")
			}
			return os.Remove(p)
		}

		removeOwnFile(path)
		assert.False(t, fileExists(path))
		assert.Eq(t, 0, failures)
		assert.NotContains(t, logs.String(), "level=WARN")
	})
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	assert.Require(t, assert.NoErr(t, err))
	return string(data)
}

func TestSlotTable(t *testing.T) {
	t.Run("AllocSlot hands out the smallest free slot and Close returns it", func(t *testing.T) {
		root := shortProcessRoot(t)
		startSlot(t, root, "table-chat", 0)
		one := AllocSlot()
		two := AllocSlot()
		assert.Eq(t, 1, one)
		assert.Eq(t, 2, two)
		second, _ := startSlot(t, root, "table-one", one)
		assert.NoErr(t, second.Close())
		assert.Eq(t, 1, AllocSlot())
		ReleaseSlot(1)
		ReleaseSlot(2)
	})

	t.Run("file names carry the slot", func(t *testing.T) {
		assert.Eq(t, "7.json", recordFileName(7, 0))
		assert.Eq(t, "7.2.json", recordFileName(7, 2))
		for name, want := range map[string][2]int{"7.json": {7, 0}, "7.2.json": {7, 2}} {
			pid, slot, ok := parseRecordFileName(name)
			assert.True(t, ok, name)
			assert.Eq(t, want, [2]int{pid, slot})
		}
		for _, name := range []string{"7.0.json", "07.json", "7.02.json", "7.1.2.json", "x.json", "0.json", "7.json.tmp", "7.-1.json", ".json"} {
			_, _, ok := parseRecordFileName(name)
			assert.False(t, ok, name)
		}
	})

	t.Run("a socket is trusted for its own pid and slot only", func(t *testing.T) {
		root := shortProcessRoot(t)
		assert.True(t, trustedSocket(preferredSocketPath(root, 5, 1), root, 5, 1))
		assert.False(t, trustedSocket(preferredSocketPath(root, 5, 1), root, 5, 0))
		assert.False(t, trustedSocket(preferredSocketPath(root, 5, 0), root, 5, 1))
		assert.True(t, trustedSocket(fallbackSocketPath(root, 5, 2), root, 5, 2))
		assert.False(t, trustedSocket(fallbackSocketPath(root, 5, 2), root, 5, 0))
	})
}

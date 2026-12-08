package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/process"
)

// unreadableRecord makes the record file name under root readable nowhere: a
// directory named like a record fails os.ReadFile on every platform.
func unreadableRecord(t *testing.T, root, name string) {
	t.Helper()
	assert.Require(t, assert.NoErr(t, os.Mkdir(filepath.Join(root, name), 0o700)))
}

// TestPSListsDespiteUnreadableRecordAndWarns: one record that cannot be read does
// not fail `suga ps` nor hide the sessions it could read, and it is announced on
// stderr instead of dropped silently (issue suga-t0kp).
func TestPSListsDespiteUnreadableRecordAndWarns(t *testing.T) {
	home := shortCLIHome(t)
	t.Setenv("SUGA_HOME", home)
	// The warning is a catalog line: pin the language so the test does not depend
	// on the locale of the machine running it.
	t.Setenv("SUGA_LANGUAGE", "en")
	root := filepath.Join(home, "run")
	server, err := process.Start(root, "session-ps-1", "suga-ps", t.TempDir(), func(string, string, string) (process.Delivery, error) {
		return process.Delivery{}, nil
	})
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = server.Close() })
	unreadableRecord(t, root, "1.json")

	var stdout, stderr bytes.Buffer
	err = newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs([]string{"ps", "--json"})
	assert.Require(t, assert.NoErr(t, err))
	var records []process.Record
	assert.NoErr(t, json.Unmarshal(stdout.Bytes(), &records))
	assert.Len(t, records, 1)
	assert.Eq(t, "session-ps-1", records[0].SessionID)
	// The warning names the file and is the only thing on stderr.
	assert.StrContains(t, stderr.String(), "1.json")
	assert.StrContains(t, stderr.String(), "cannot be read")
}

// TestSendTellsUnreadableRecordFromOfflineSession: a selector that matches no
// readable record while a record file cannot be read exits 1 with a retry
// message; exit 3 would tell gofer and scripts that the session is gone
// (issue suga-t0kp).
func TestSendTellsUnreadableRecordFromOfflineSession(t *testing.T) {
	home := shortCLIHome(t)
	t.Setenv("SUGA_HOME", home)
	root := filepath.Join(home, "run")
	assert.Require(t, assert.NoErr(t, os.MkdirAll(root, 0o700)))
	unreadableRecord(t, root, "2.json")

	var stdout, stderr bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs([]string{"send", "--session", "suga-maybe", "--text", "hi"})
	assert.Require(t, assert.Err(t, err))
	assert.True(t, errors.Is(err, process.ErrRecordUnreadable))
	assert.False(t, errors.Is(err, process.ErrNotOnline))
	assert.Eq(t, 1, ExitCode(err))
	assert.StrContains(t, err.Error(), "please retry")
}

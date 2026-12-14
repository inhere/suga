package hooks

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

// TestFakeHookDirProcess is the fake hook command of the directory test: it
// writes its working directory to SUGA_FAKE_HOOK_DIR_LOG and exits before the
// testing framework prints anything.
func TestFakeHookDirProcess(t *testing.T) {
	logPath := os.Getenv("SUGA_FAKE_HOOK_DIR_LOG")
	if logPath == "" {
		return
	}
	cwd, err := os.Getwd()
	if err != nil || os.WriteFile(logPath, []byte(cwd), 0o600) != nil {
		os.Exit(3)
	}
	os.Exit(0)
}

// hookCwd runs one hook call through a client built with opts and returns the
// working directory the command saw.
func hookCwd(t *testing.T, opts ...Option) string {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "cwd.log")
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOOKS", "")
	t.Setenv("SUGA_FAKE_HOOK_DIR_LOG", logPath)
	assert.Require(t, assert.NoErr(t, gkconfig.Set("hooks.command",
		[]string{os.Args[0], "-test.run=^TestFakeHookDirProcess$"})))
	client, err := New(opts...)
	assert.Require(t, assert.NoErr(t, err))
	client.Call(context.Background(), Event{Name: "SessionStart", SessionID: "sg_dir"})
	data, err := os.ReadFile(logPath)
	assert.Require(t, assert.NoErr(t, err))
	return string(data)
}

func sameDir(t *testing.T, want, got string) {
	t.Helper()
	w, err := os.Stat(want)
	assert.Require(t, assert.NoErr(t, err))
	g, err := os.Stat(got)
	assert.Require(t, assert.NoErr(t, err))
	assert.True(t, os.SameFile(w, g))
}

// TestHookCommandDir: WithDir sets the working directory of the hook command;
// without it the command inherits the process directory.
func TestHookCommandDir(t *testing.T) {
	t.Run("WithDir runs the command there", func(t *testing.T) {
		dir := t.TempDir()
		sameDir(t, dir, hookCwd(t, WithDir(dir)))
	})
	t.Run("no WithDir inherits the process directory", func(t *testing.T) {
		proc, err := os.Getwd()
		assert.Require(t, assert.NoErr(t, err))
		sameDir(t, proc, hookCwd(t))
	})
}

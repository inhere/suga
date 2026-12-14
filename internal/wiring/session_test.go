package wiring

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// openTestSession opens a session and closes it at cleanup unless the test did.
func openTestSession(t *testing.T, spec SessionSpec) *Session {
	t.Helper()
	s, err := OpenSession(context.Background(), spec)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// startTask starts a function task for the session sid.
func startTask(m *tasks.Manager, sid string) error {
	ctx := api.WithSessionID(context.Background(), sid)
	_, err := m.Start(ctx, tasks.Spec{Kind: "test", Summary: "wait", Run: func(ctx context.Context, _ io.Writer, _ tasks.Reporter) (int, error) {
		<-ctx.Done()
		return 1, ctx.Err()
	}})
	return err
}

// runningTasks counts the running tasks of the session sid.
func runningTasks(m *tasks.Manager, sid string) int {
	n := 0
	for _, info := range m.List(sid) {
		if info.Status == tasks.Running {
			n++
		}
	}
	return n
}

func TestOpenSession(t *testing.T) {
	t.Run("two sessions are independent and close tasks before the runtime", func(t *testing.T) {
		callerDirsConfig(t, t.TempDir())
		t.Chdir(t.TempDir())
		a := openTestSession(t, SessionSpec{})
		b := openTestSession(t, SessionSpec{})
		assert.True(t, a.Tasks != b.Tasks)
		assert.True(t, a.Runtime != b.Runtime)
		assert.Eq(t, "", a.Dir)

		assert.NoErr(t, startTask(a.Tasks, "s-a"))
		assert.NoErr(t, startTask(b.Tasks, "s-b"))
		assert.NoErr(t, a.Close())
		// a's manager refuses new tasks; b is untouched.
		assert.Err(t, startTask(a.Tasks, "s-a"))
		assert.NoErr(t, startTask(b.Tasks, "s-b2"))
		// Close killed a's running task (its end reaches the store while the
		// runtime is still open: tasks are closed first) and left b's alone.
		assert.Eq(t, 0, runningTasks(a.Tasks, "s-a"))
		assert.Eq(t, 2, runningTasks(b.Tasks, "s-b")+runningTasks(b.Tasks, "s-b2"))
	})

	t.Run("an invalid hooks configuration only fails chat", func(t *testing.T) {
		callerDirsConfig(t, t.TempDir())
		t.Chdir(t.TempDir())
		t.Setenv("SUGA_HOOKS", "") // the package default switches hooks off
		assert.NoErr(t, gkconfig.Set("hooks.commands", "not a list"))

		run := openTestSession(t, SessionSpec{})
		assert.True(t, run.Hooks == nil)
		assert.Eq(t, 0, len(run.Models))

		_, err := OpenSession(context.Background(), SessionSpec{Options: Options{ChatMode: true}})
		assert.Err(t, err)
	})

	t.Run("chat fills hooks-side settings and models", func(t *testing.T) {
		callerDirsConfig(t, t.TempDir())
		t.Chdir(t.TempDir())
		s := openTestSession(t, SessionSpec{Options: Options{ChatMode: true}})
		assert.Eq(t, len(s.Runtime.ModelOptions()), len(s.Models))
		assert.True(t, s.Setup != nil)
	})

	t.Run("Dir sets the session directory", func(t *testing.T) {
		cfgWS, dir, proc := t.TempDir(), t.TempDir(), t.TempDir()
		callerDirsConfig(t, cfgWS)
		ruleFile := ruleProject(t, dir)
		t.Chdir(proc)

		s := openTestSession(t, SessionSpec{Dir: dir, Options: Options{AllowWrite: true}})
		assert.Eq(t, dir, s.Dir)
		writeRelative(t, s.Runtime, "w.txt")
		assert.True(t, fileExists(filepath.Join(dir, "w.txt")))
		assert.False(t, fileExists(filepath.Join(cfgWS, "w.txt")))
		assert.Contains(t, residentRuleFiles(t, s.Runtime), ruleFile)
	})

	t.Run("without Dir the configured workspace and process directory apply", func(t *testing.T) {
		cfgWS, proc := t.TempDir(), t.TempDir()
		callerDirsConfig(t, cfgWS)
		ruleFile := ruleProject(t, proc)
		t.Chdir(proc)

		s := openTestSession(t, SessionSpec{Options: Options{AllowWrite: true}})
		assert.Eq(t, "", s.Dir)
		writeRelative(t, s.Runtime, "w.txt")
		assert.True(t, fileExists(filepath.Join(cfgWS, "w.txt")))
		assert.False(t, fileExists(filepath.Join(proc, "w.txt")))
		assert.Eq(t, 1, countRuleFile(t, residentRuleFiles(t, s.Runtime), ruleFile))
	})
}

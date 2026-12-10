package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestFakeMode runs the real runner with --fake (no --config-from): the
// in-process fake model must answer, for each fake_mode a task can name, with
// the task's fake_reply, through both drivers.
func TestFakeMode(t *testing.T) {
	bin := buildSuga(t)
	for _, driver := range []string{"run", "acp"} {
		for _, mode := range []string{"text", "tool", "edit"} {
			t.Run(driver+"/"+mode, func(t *testing.T) {
				base := t.TempDir()
				tasks := filepath.Join(base, "tasks")
				dir := filepath.Join(tasks, "ft")
				assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "fixture"), 0o755))
				assert.NoErr(t, os.WriteFile(filepath.Join(dir, "fixture", "go.mod"), []byte("module evalfixture/ft\n"), 0o644))
				yaml := fmt.Sprintf("name: ft\nmode: allow-write\nfake_mode: %s\nfake_reply: FAKE-ANSWER-42\nprompt: say something\n", mode)
				assert.NoErr(t, os.WriteFile(filepath.Join(dir, "task.yaml"), []byte(yaml), 0o644))
				out := filepath.Join(base, "out")

				err := run([]string{"--fake", "--bin", bin, "--driver", driver, "--tasks-dir", tasks, "--out", out})
				assert.NoErr(t, err)
				rs := readResults(t, out)
				assert.Eq(t, 1, len(rs))
				assert.Eq(t, "", rs[0].Error)
				assert.Eq(t, true, rs[0].Fake)
				assert.Eq(t, "FAKE-ANSWER-42", rs[0].Answer)
			})
		}
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// judgeRunEnv is a minimal tasks dir, two variant dirs and a config source for
// the run(args) tests of --judge.
type judgeRunEnv struct {
	base, tasks, cfg, out string
	variants              []string
}

func newJudgeRunEnv(t *testing.T, nVariants int) judgeRunEnv {
	t.Helper()
	base := t.TempDir()
	e := judgeRunEnv{base: base, tasks: filepath.Join(base, "tasks"), cfg: filepath.Join(base, "cfg"), out: filepath.Join(base, "out")}
	td := filepath.Join(e.tasks, "jt")
	assert.NoErr(t, os.MkdirAll(filepath.Join(td, "fixture"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(td, "fixture", "go.mod"), []byte("module evalfixture/jt\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(td, "task.yaml"), []byte("name: jt\nprompt: placeholder prompt\n"), 0o644))
	assert.NoErr(t, os.MkdirAll(e.cfg, 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(e.cfg, "config.yaml"), []byte("model: fake/m1\n"), 0o644))
	for i := 0; i < nVariants; i++ {
		d := filepath.Join(base, "variants", string(rune('a'+i)))
		assert.NoErr(t, os.MkdirAll(d, 0o755))
		e.variants = append(e.variants, d)
	}
	return e
}

// args builds the run() arguments: the stub binary, the task dir, the
// variants, the output dir and extra flags.
func (e judgeRunEnv) args(bin string, extra ...string) []string {
	a := []string{"--bin", bin, "--tasks-dir", e.tasks, "--out", e.out}
	for _, v := range e.variants {
		a = append(a, "--variant", v)
	}
	return append(a, extra...)
}

func (e judgeRunEnv) resultsExist() bool {
	_, err := os.Stat(filepath.Join(e.out, "results.jsonl"))
	return err == nil
}

// TestRunJudgePreflight drives --judge through run(args): every precondition
// failure is an error that names the branch and leaves no results.jsonl; the
// positive control passes the preflight and runs.
func TestRunJudgePreflight(t *testing.T) {
	stub := evalStub(t)
	cases := []struct {
		name      string
		variants  int
		extra     []string
		prepare   func(t *testing.T, e judgeRunEnv)
		wantInErr string
	}{
		{name: "0 variants", variants: 0, extra: []string{"--judge", "--config-from"}, wantInErr: "2..8 variants"},
		{name: "1 variant", variants: 1, extra: []string{"--judge", "--config-from"}, wantInErr: "2..8 variants"},
		{name: "9 variants", variants: 9, extra: []string{"--judge", "--config-from"}, wantInErr: "2..8 variants"},
		{name: "no judge config source", variants: 2, extra: []string{"--judge", "--fake"}, wantInErr: "judge config"},
		{name: "source dir has no config.yaml", variants: 2, extra: []string{"--judge", "--config-from"},
			prepare:   func(t *testing.T, e judgeRunEnv) { assert.NoErr(t, os.Remove(filepath.Join(e.cfg, "config.yaml"))) },
			wantInErr: "config.yaml"},
		{name: "decide --help fails", variants: 2, extra: []string{"--judge", "--config-from"},
			prepare:   func(t *testing.T, e judgeRunEnv) { t.Setenv("EVAL_STUB_DECIDE_HELP_FAIL", "1") },
			wantInErr: "decide --help"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newJudgeRunEnv(t, c.variants)
			if c.prepare != nil {
				c.prepare(t, e)
			}
			extra := c.extra
			if extra[len(extra)-1] == "--config-from" {
				extra = append(append([]string{}, extra...), e.cfg)
			}
			err := run(e.args(stub, extra...))
			assert.Err(t, err)
			assert.True(t, strings.Contains(err.Error(), c.wantInErr), err.Error())
			assert.False(t, e.resultsExist())
		})
	}

	t.Run("positive control passes the preflight", func(t *testing.T) {
		e := newJudgeRunEnv(t, 2)
		assert.NoErr(t, run(e.args(stub, "--judge", "--config-from", e.cfg)))
		assert.True(t, e.resultsExist())
		_, err := os.Stat(filepath.Join(e.out, "judge-home", "config.yaml"))
		assert.NoErr(t, err)
		_, err = os.Stat(filepath.Join(e.out, "judge.jsonl"))
		assert.NoErr(t, err)
	})
	t.Run("without --judge nothing changes", func(t *testing.T) {
		e := newJudgeRunEnv(t, 1)
		assert.NoErr(t, run(e.args(stub, "--config-from", e.cfg)))
		assert.True(t, e.resultsExist())
		_, err := os.Stat(filepath.Join(e.out, "judge-home"))
		assert.True(t, os.IsNotExist(err))
	})
}

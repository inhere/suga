package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

func TestJudgeOrder(t *testing.T) {
	t.Run("fixed permutation, independent of the input order", func(t *testing.T) {
		want := []string{"v2", "v1", "v3"}
		assert.Eq(t, want, judgeOrder("task-a", 1, []string{"v1", "v2", "v3"}))
		assert.Eq(t, want, judgeOrder("task-a", 1, []string{"v3", "v1", "v2"}))
		assert.Eq(t, want, judgeOrder("task-a", 1, []string{"v2", "v3", "v1"}))
	})
	t.Run("round, task and k change the seed", func(t *testing.T) {
		seen := map[string]bool{}
		for round := 1; round <= 6; round++ {
			seen[strings.Join(judgeOrder("task-a", round, []string{"v1", "v2", "v3"}), ",")] = true
		}
		assert.True(t, len(seen) > 1, "six rounds gave one single order")
	})
}

func TestJudgeCandidateMissing(t *testing.T) {
	t.Run("empty answer", func(t *testing.T) {
		assert.True(t, judgeCandidateMissing(Result{Answer: " \n"}))
	})
	t.Run("runner failure with a leftover answer", func(t *testing.T) {
		assert.True(t, judgeCandidateMissing(Result{Answer: "partial", runFailed: true}))
	})
	t.Run("stats error only keeps the candidate", func(t *testing.T) {
		assert.False(t, judgeCandidateMissing(Result{Answer: "full", Error: "stats: boom"}))
	})
}

// judgeFixture builds a one-task set, two variants and their results for the
// runJudge tests; b's answer is empty unless given.
func judgeFixture(t *testing.T, bAnswer string, bFailed bool) (*options, []*Task, []*Variant, []Result) {
	t.Helper()
	base := t.TempDir()
	td := filepath.Join(base, "tasks", "jt")
	assert.NoErr(t, os.MkdirAll(filepath.Join(td, "fixture"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(td, "fixture", "go.mod"), []byte("module evalfixture/jt\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(td, "task.yaml"), []byte("name: jt\nprompt: placeholder prompt\n"), 0o644))
	tasks, err := loadTasks(filepath.Join(base, "tasks"), "*")
	assert.NoErr(t, err)
	out := filepath.Join(base, "out")
	assert.NoErr(t, os.MkdirAll(judgeHome(out), 0o755))
	o := &options{out: out, repeat: 1}
	rs := []Result{
		{Task: "jt", Repeat: 1, Variant: "va", Answer: "answer-of-va"},
		{Task: "jt", Repeat: 1, Variant: "vb", Answer: bAnswer, runFailed: bFailed},
	}
	return o, tasks, []*Variant{{Name: "vb"}, {Name: "va"}}, rs
}

func readJudgeRows(t *testing.T, out string) []map[string]any {
	t.Helper()
	f, err := os.Open(filepath.Join(out, "judge.jsonl"))
	assert.NoErr(t, err)
	defer f.Close()
	var rows []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m map[string]any
		assert.NoErr(t, json.Unmarshal(sc.Bytes(), &m))
		rows = append(rows, m)
	}
	return rows
}

func TestRunJudge(t *testing.T) {
	stub := evalStub(t)
	cases := []struct {
		name       string
		mode       string
		wantWinner bool
		wantErr    string
		wantCode   float64
	}{
		{name: "success maps the choice back to the variant", mode: "", wantWinner: true},
		{name: "exit 1 failure line", mode: "exit1", wantErr: "stub failed", wantCode: 1},
		{name: "exit 2 failure line", mode: "exit2", wantErr: "stub failed", wantCode: 2},
		{name: "choice out of range", mode: "range", wantErr: "not one of c1..c2"},
		{name: "output is not JSON", mode: "badjson", wantErr: "not JSON"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("EVAL_STUB_DECIDE", c.mode)
			t.Setenv("EVAL_STUB_CHOICE", "c2")
			o, tasks, variants, rs := judgeFixture(t, "answer-of-vb", false)
			rows, err := runJudge(o, stub, tasks, variants, rs)
			assert.NoErr(t, err)
			assert.Eq(t, 1, len(rows))
			row := readJudgeRows(t, o.out)[0]
			order := judgeOrder("jt", 1, []string{"va", "vb"})
			assert.Eq(t, order[1], row["order"].(map[string]any)["c2"])
			if c.wantWinner {
				assert.Eq(t, order[1], row["winner"]) // the stub picks c2
				assert.Eq(t, "decision", row["api"])
				assert.Nil(t, row["error"])
				return
			}
			assert.Nil(t, row["winner"])
			assert.Nil(t, row["api"]) // a failed group is a null api, whatever the failure line said
			assert.True(t, strings.Contains(row["error"].(string), c.wantErr), row["error"])
			if c.wantCode != 0 {
				assert.Eq(t, c.wantCode, row["code"])
			}
		})
	}

	t.Run("material carries the answers, the question and options do not", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "decide.log")
		t.Setenv("EVAL_STUB_DECIDE_LOG", logPath)
		o, tasks, variants, rs := judgeFixture(t, "answer-of-vb", false)
		_, err := runJudge(o, stub, tasks, variants, rs)
		assert.NoErr(t, err)
		raw, err := os.ReadFile(logPath)
		assert.NoErr(t, err)
		lines := strings.SplitN(string(raw), "\n", 2)
		assert.False(t, strings.Contains(lines[0], "answer-of-v"), lines[0]) // args line
		assert.True(t, strings.Contains(lines[1], "answer-of-va"))           // stdin material
		assert.True(t, strings.Contains(lines[1], "placeholder prompt"))
	})
	t.Run("missing candidates take part as no-answer", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "decide.log")
		t.Setenv("EVAL_STUB_DECIDE_LOG", logPath)
		for name, c := range map[string]struct {
			answer string
			failed bool
		}{"empty answer": {"", false}, "runner failure": {"leftover", true}} {
			o, tasks, variants, rs := judgeFixture(t, c.answer, c.failed)
			rows, err := runJudge(o, stub, tasks, variants, rs)
			assert.NoErr(t, err, name)
			assert.Eq(t, []string{"vb"}, rows[0].Missing, name)
			raw, _ := os.ReadFile(logPath)
			assert.True(t, strings.Contains(string(raw), judgeMissing), name)
			assert.False(t, strings.Contains(string(raw), "leftover"), name)
		}
	})
	t.Run("eval-side timeout records null with the timeout text", func(t *testing.T) {
		old := judgeTimeout
		judgeTimeout = 300 * time.Millisecond
		defer func() { judgeTimeout = old }()
		t.Setenv("EVAL_STUB_DECIDE", "sleep")
		t.Setenv("EVAL_STUB_SLEEP_MS", "5000")
		o, tasks, variants, rs := judgeFixture(t, "answer-of-vb", false)
		rows, err := runJudge(o, stub, tasks, variants, rs)
		assert.NoErr(t, err)
		assert.Nil(t, rows[0].Winner)
		assert.True(t, strings.Contains(rows[0].Error, "timed out"), rows[0].Error)
	})
	t.Run("unwritable judge.jsonl is an error", func(t *testing.T) {
		o, tasks, variants, rs := judgeFixture(t, "answer-of-vb", false)
		// A directory in the file's place makes the create fail on every OS.
		assert.NoErr(t, os.MkdirAll(filepath.Join(o.out, "judge.jsonl"), 0o755))
		_, err := runJudge(o, stub, tasks, variants, rs)
		assert.Err(t, err)
	})
}

func TestSummarizeJudge(t *testing.T) {
	s := func(v string) *string { return &v }
	rows := []judgeRow{
		{Winner: s("va"), API: s("decision")},
		{Winner: s("vb"), API: s("chat")},
		{Winner: s("va"), API: s("decision")},
		{Winner: nil}, // failed group: null api, not in the denominator
	}
	sum := summarizeJudge(rows)
	assert.Eq(t, 3, sum.Valid)
	assert.Eq(t, 2, sum.Wins["va"])
	assert.Eq(t, 1, sum.Wins["vb"])
	assert.Eq(t, map[string]int{"decision": 2, "chat": 1, "null": 1}, sum.API)
}

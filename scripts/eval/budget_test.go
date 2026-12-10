package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

func TestStatsUsage(t *testing.T) {
	n, err := statsUsage([]byte(`{"models":[{"input_tokens":10,"output_tokens":5,"cache_read_tokens":100,"cache_write_tokens":7},{"input_tokens":1,"output_tokens":2}],"tools":[]}`))
	assert.NoErr(t, err)
	assert.Eq(t, int64(125), n) // prompt incl. cache + output, children as extra model rows
	_, err = statsUsage([]byte("not json"))
	assert.Err(t, err)
	r := Result{InputTokens: 10, OutputToks: 5, CacheRead: 100, CacheWrite: 7}
	assert.Eq(t, int64(122), resultUsage(&r))
}

func TestBudgetLedger(t *testing.T) {
	t.Run("nil and zero limits impose nothing", func(t *testing.T) {
		var nilLedger *budgetLedger
		assert.False(t, nilLedger.enabled())
		assert.False(t, nilLedger.exhausted())
		assert.True(t, nilLedger.check(1<<40) == nil)
		nilLedger.add(5)
		assert.False(t, newBudgetLedger(0, 0).enabled())
		assert.True(t, newBudgetLedger(0, 0).check(1<<40) == nil)
	})
	t.Run("per-run limit", func(t *testing.T) {
		b := newBudgetLedger(0, 100)
		assert.True(t, b.check(100) == nil) // at the limit is not over it
		stop := b.check(101)
		assert.True(t, stop != nil)
		assert.Eq(t, "run", stop.Scope)
		assert.False(t, b.exhausted()) // a run limit never stops later runs
	})
	t.Run("total limit counts finished runs", func(t *testing.T) {
		b := newBudgetLedger(100, 0)
		b.add(60)
		assert.True(t, b.check(40) == nil)
		stop := b.check(41)
		assert.True(t, stop != nil)
		assert.Eq(t, "total", stop.Scope)
		assert.Eq(t, int64(101), stop.Used)
		assert.True(t, b.exhausted())
		assert.True(t, strings.Contains(stop.Error(), "budget_stopped"))
	})
	t.Run("exhausted once spent reaches the total", func(t *testing.T) {
		b := newBudgetLedger(100, 0)
		b.add(99)
		assert.False(t, b.exhausted())
		b.add(1)
		assert.True(t, b.exhausted())
		assert.Eq(t, int64(100), b.used())
	})
}

func TestWatchBudget(t *testing.T) {
	poll := 5 * time.Millisecond
	t.Run("run limit ends the run with the cause", func(t *testing.T) {
		ctx, stop := context.WithCancelCause(context.Background())
		defer stop(nil)
		var calls atomic.Int64
		read := func(context.Context, string) (int64, error) { return 40 * calls.Add(1), nil } // 40, 80, 120 ...
		end := watchBudget(ctx, poll, newBudgetLedger(0, 100), read, "sid", stop)
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("run was not stopped")
		}
		var bs *budgetStop
		assert.True(t, errors.As(context.Cause(ctx), &bs))
		assert.Eq(t, "run", bs.Scope)
		assert.Eq(t, int64(120), end())
	})
	t.Run("total limit counts earlier runs", func(t *testing.T) {
		ctx, stop := context.WithCancelCause(context.Background())
		defer stop(nil)
		b := newBudgetLedger(100, 0)
		b.add(70)
		read := func(context.Context, string) (int64, error) { return 40, nil }
		end := watchBudget(ctx, poll, b, read, "sid", stop)
		<-ctx.Done()
		end()
		var bs *budgetStop
		assert.True(t, errors.As(context.Cause(ctx), &bs))
		assert.Eq(t, "total", bs.Scope)
		assert.True(t, b.exhausted())
	})
	t.Run("under the limits nothing happens; read errors are skipped", func(t *testing.T) {
		ctx, stop := context.WithCancelCause(context.Background())
		defer stop(nil)
		var calls atomic.Int64
		read := func(context.Context, string) (int64, error) {
			if calls.Add(1)%2 == 1 {
				return 0, errors.New("session not there yet")
			}
			return 50, nil
		}
		end := watchBudget(ctx, poll, newBudgetLedger(1000, 1000), read, "sid", stop)
		time.Sleep(60 * time.Millisecond)
		assert.NoErr(t, ctx.Err())
		assert.Eq(t, int64(50), end())
	})
	t.Run("disabled ledger starts no reads", func(t *testing.T) {
		ctx, stop := context.WithCancelCause(context.Background())
		defer stop(nil)
		var calls atomic.Int64
		read := func(context.Context, string) (int64, error) { calls.Add(1); return 1 << 40, nil }
		end := watchBudget(ctx, poll, newBudgetLedger(0, 0), read, "sid", stop)
		time.Sleep(30 * time.Millisecond)
		assert.Eq(t, int64(0), end())
		assert.Eq(t, int64(0), calls.Load())
		assert.NoErr(t, ctx.Err())
	})
}

func TestOrderPlan(t *testing.T) {
	tasks := []*Task{{Name: "t1"}, {Name: "t2"}}
	vs := []*Variant{{Name: "a"}, {Name: "b"}}
	label := func(slots []runSlot) []string {
		var out []string
		for _, s := range slots {
			out = append(out, s.task.Name+"/"+variantName(s.variant)+"/"+string(rune('0'+s.round)))
		}
		return out
	}
	t.Run("default is task, variant, round", func(t *testing.T) {
		assert.Eq(t, []string{"t1/a/1", "t1/a/2", "t1/b/1", "t1/b/2", "t2/a/1", "t2/a/2", "t2/b/1", "t2/b/2"},
			label(planRuns(tasks, vs, 2, "")))
	})
	t.Run("interleave is round, task, variant", func(t *testing.T) {
		assert.Eq(t, []string{"t1/a/1", "t1/b/1", "t2/a/1", "t2/b/1", "t1/a/2", "t1/b/2", "t2/a/2", "t2/b/2"},
			label(planRuns(tasks, vs, 2, orderInterleave)))
	})
	t.Run("without variants there is one nil variant", func(t *testing.T) {
		assert.Eq(t, []string{"t1//1", "t2//1", "t1//2", "t2//2"}, label(planRuns(tasks, nil, 2, orderInterleave)))
	})
	t.Run("sortSerial restores the grouped order", func(t *testing.T) {
		var rs []Result
		for _, s := range planRuns(tasks, vs, 2, orderInterleave) {
			rs = append(rs, Result{Task: s.task.Name, Variant: s.variant.Name, Repeat: s.round})
		}
		sortSerial(rs, tasks, vs)
		var got []string
		for _, r := range rs {
			got = append(got, r.Task+"/"+r.Variant+"/"+string(rune('0'+r.Repeat)))
		}
		assert.Eq(t, label(planRuns(tasks, vs, 2, "")), got)
	})
	t.Run("option validation", func(t *testing.T) {
		assert.NoErr(t, (&options{order: orderInterleave}).checkBudget())
		assert.Err(t, (&options{order: "random"}).checkBudget())
		assert.Err(t, (&options{budgetTokens: -1}).checkBudget())
		assert.Err(t, (&options{runBudgetTokens: -1}).checkBudget())
	})
}

// budgetEnv runs runTaskSet against the stub suga binary (its stats report 15
// tokens per run) with two variants and one task.
type budgetEnv struct {
	stub, out, tasksDir string
	variants            []*Variant
	tasks               []*Task
}

func newBudgetEnv(t *testing.T) *budgetEnv {
	t.Helper()
	base := t.TempDir()
	e := &budgetEnv{stub: evalStub(t), out: filepath.Join(base, "out"), tasksDir: filepath.Join(base, "tasks")}
	taskDir := filepath.Join(e.tasksDir, "bt")
	assert.NoErr(t, os.MkdirAll(filepath.Join(taskDir, "fixture"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(taskDir, "fixture", "go.mod"), []byte("module evalfixture/bt\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(taskDir, "task.yaml"), []byte("name: bt\nprompt: hi\nchecks:\n  - {type: answer_contains, text: \"run ok\"}\n"), 0o644))
	var dirs []string
	for _, n := range []string{"a", "b"} {
		d := filepath.Join(base, "variants", n)
		assert.NoErr(t, os.MkdirAll(d, 0o755))
		dirs = append(dirs, d)
	}
	var err error
	e.variants, err = loadVariants(dirs)
	assert.NoErr(t, err)
	e.tasks, err = loadTasks(e.tasksDir, "*")
	assert.NoErr(t, err)
	assert.NoErr(t, os.MkdirAll(e.out, 0o755))
	return e
}

func (e *budgetEnv) run(t *testing.T, o *options) ([]Result, error) {
	t.Helper()
	o.bin, o.agent, o.out, o.timeout, o.tasksDir = e.stub, "suga", e.out, time.Minute, e.tasksDir
	if o.repeat == 0 {
		o.repeat = 1
	}
	jf, err := os.Create(filepath.Join(e.out, "results.jsonl"))
	assert.NoErr(t, err)
	defer jf.Close()
	err = runTaskSet(o, e.stub, "20260101-000000", e.tasks, e.variants, jf)
	return readResults(t, e.out), err
}

func TestBudgetRunTaskSet(t *testing.T) {
	t.Run("run limit ends a run and marks it", func(t *testing.T) {
		t.Setenv("EVAL_STUB_RUN_SLEEP_MS", "3000")
		e := newBudgetEnv(t)
		e.variants = e.variants[:1]
		started := time.Now()
		o := &options{runBudgetTokens: 50, budgetPoll: 20 * time.Millisecond,
			readUsage: func(context.Context, string) (int64, error) { return 100, nil }}
		rs, err := e.run(t, o)
		assert.NoErr(t, err) // a per-run stop does not fail the invocation
		assert.True(t, time.Since(started) < 2500*time.Millisecond, "the sleeping run was killed")
		assert.Eq(t, 1, len(rs))
		assert.True(t, rs[0].BudgetStopped)
		assert.False(t, rs[0].Passed)
		assert.True(t, strings.Contains(rs[0].Error, "budget_stopped"), rs[0].Error)
	})

	t.Run("total limit stops the invocation", func(t *testing.T) {
		e := newBudgetEnv(t)
		// 2 variants x 3 rounds = 6 runs of 15 tokens; the second one crosses 20.
		o := &options{budgetTokens: 20, repeat: 3}
		rs, err := e.run(t, o)
		assert.Err(t, err)
		assert.True(t, strings.Contains(err.Error(), "budget: used 30 tokens"), err.Error())
		assert.Eq(t, 2, len(rs)) // no further run started
		assert.Eq(t, int64(30), o.ledger.used())
	})

	t.Run("under the limits nothing changes", func(t *testing.T) {
		e := newBudgetEnv(t)
		o := &options{budgetTokens: 1000, runBudgetTokens: 1000, repeat: 2, budgetPoll: 10 * time.Millisecond}
		rs, err := e.run(t, o)
		assert.NoErr(t, err)
		assert.Eq(t, 4, len(rs))
		for _, r := range rs {
			assert.True(t, r.Passed)
			assert.False(t, r.BudgetStopped)
		}
		assert.Eq(t, int64(60), o.ledger.used())
	})

	t.Run("interleaved order in results.jsonl", func(t *testing.T) {
		e := newBudgetEnv(t)
		rs, err := e.run(t, &options{repeat: 2, order: orderInterleave})
		assert.NoErr(t, err)
		var got []string
		for _, r := range rs {
			got = append(got, r.Variant+string(rune('0'+r.Repeat)))
		}
		assert.Eq(t, []string{"a1", "b1", "a2", "b2"}, got)
	})
}

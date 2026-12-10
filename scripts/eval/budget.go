package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Token budgets (suga-vsim): --run-budget-tokens caps one run, --budget-tokens
// the sum of all runs of the invocation. Usage is the prompt of the parent and
// every child session (uncached + cache read/write) plus the output, read from
// `suga inspect stats --session <sid> --json` while a run is going.

// checkBudget validates --budget-tokens, --run-budget-tokens and --order.
func (o *options) checkBudget() error {
	if o.budgetTokens < 0 || o.runBudgetTokens < 0 {
		return errors.New("--budget-tokens and --run-budget-tokens must be >= 0")
	}
	if o.order != "" && o.order != orderInterleave {
		return fmt.Errorf("unknown --order %q (interleave)", o.order)
	}
	return nil
}

// defaultBudgetPoll is how often a running task's usage is read.
const defaultBudgetPoll = 30 * time.Second

// usageReader returns the tokens a session (children included) used so far.
type usageReader func(ctx context.Context, sid string) (int64, error)

// budgetStop is the cancel cause of a run the budget ended; it becomes the
// run's Error and sets Result.BudgetStopped.
type budgetStop struct {
	Scope string // "run" or "total"
	Used  int64  // tokens counted when the limit was crossed (total: spent + this run)
	Limit int64
}

func (e *budgetStop) Error() string {
	return fmt.Sprintf("budget_stopped: %s budget exceeded (%d > %d tokens)", e.Scope, e.Used, e.Limit)
}

// budgetLedger accumulates the usage of the finished runs and holds the limits
// (0 = no limit). A nil ledger imposes nothing.
type budgetLedger struct {
	mu      sync.Mutex
	total   int64
	perRun  int64
	spent   int64
	stopped bool // the total limit was crossed (by a poll or by a finished run)
}

func newBudgetLedger(total, perRun int64) *budgetLedger {
	return &budgetLedger{total: total, perRun: perRun}
}

func (b *budgetLedger) enabled() bool { return b != nil && (b.total > 0 || b.perRun > 0) }

// exhausted reports that no further run may start: the total limit is reached.
func (b *budgetLedger) exhausted() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stopped || (b.total > 0 && b.spent >= b.total)
}

// add books a finished run's usage.
func (b *budgetLedger) add(n int64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.spent += n
	if b.total > 0 && b.spent > b.total {
		b.stopped = true
	}
	b.mu.Unlock()
}

func (b *budgetLedger) used() int64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.spent
}

// check judges a run in progress that has used `used` tokens so far: nil while
// both limits hold, else the stop to end it with. The per-run limit is
// reported first when both are crossed.
func (b *budgetLedger) check(used int64) *budgetStop {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.perRun > 0 && used > b.perRun {
		return &budgetStop{Scope: "run", Used: used, Limit: b.perRun}
	}
	if b.total > 0 && b.spent+used > b.total {
		b.stopped = true
		return &budgetStop{Scope: "total", Used: b.spent + used, Limit: b.total}
	}
	return nil
}

// watchBudget polls read(sid) every `every` while a run goes and, the first
// time check reports a limit crossed, ends the run through stop(cause). The
// returned func stops the watcher (waiting for an in-flight poll) and returns
// the last usage it read (0 when no poll succeeded). A disabled ledger starts
// nothing.
func watchBudget(ctx context.Context, every time.Duration, b *budgetLedger, read usageReader, sid string, stop context.CancelCauseFunc) func() int64 {
	if !b.enabled() || read == nil {
		return func() int64 { return 0 }
	}
	var (
		mu   sync.Mutex
		last int64
	)
	wctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-wctx.Done():
				return
			case <-t.C:
			}
			// A failed read (the session does not exist yet, stats busy) is
			// skipped: the next poll retries.
			used, err := read(wctx, sid)
			if err != nil {
				continue
			}
			mu.Lock()
			last = used
			mu.Unlock()
			if cause := b.check(used); cause != nil {
				stop(cause)
				return
			}
		}
	}()
	return func() int64 {
		cancel()
		<-done
		mu.Lock()
		defer mu.Unlock()
		return last
	}
}

// statsUsage sums the usage of a `inspect stats --json` document: all prompt
// tokens (uncached input + cache read + cache write) plus output tokens.
func statsUsage(raw []byte) (int64, error) {
	var rep struct {
		Models []struct {
			In         int64 `json:"input_tokens"`
			Out        int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_tokens"`
			CacheWrite int64 `json:"cache_write_tokens"`
		} `json:"models"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(raw), &rep); err != nil {
		return 0, err
	}
	var n int64
	for _, m := range rep.Models {
		n += m.In + m.Out + m.CacheRead + m.CacheWrite
	}
	return n, nil
}

// resultUsage is the same quantity from a finished run's parsed stats.
func resultUsage(r *Result) int64 {
	return r.InputTokens + r.OutputToks + r.CacheRead + r.CacheWrite
}

// binUsageReader reads the usage through the real binary: `suga inspect stats
// --session <sid> --json` includes the child sessions.
func binUsageReader(bin, ws string, env []string) usageReader {
	return func(ctx context.Context, sid string) (int64, error) {
		out, err := runCmd(ctx, bin, []string{"inspect", "stats", "--session", sid, "--json"}, ws, env)
		if err != nil {
			return 0, err
		}
		return statsUsage(out)
	}
}

// runSlot is one (task, variant, round) run of the plan.
type runSlot struct {
	task    *Task
	variant *Variant // nil without --variant
	round   int
}

// planRuns lists the runs in execution order. The default order is task ->
// variant -> round (as before); "interleave" is round -> task -> variant, so a
// run stopped by a budget leaves the variants with the same rounds done.
func planRuns(tasks []*Task, variants []*Variant, repeat int, order string) []runSlot {
	vs := variantSet(variants)
	var slots []runSlot
	if order == orderInterleave {
		for round := 1; round <= repeat; round++ {
			for _, t := range tasks {
				for _, v := range vs {
					slots = append(slots, runSlot{t, v, round})
				}
			}
		}
		return slots
	}
	for _, t := range tasks {
		for _, v := range vs {
			for round := 1; round <= repeat; round++ {
				slots = append(slots, runSlot{t, v, round})
			}
		}
	}
	return slots
}

const orderInterleave = "interleave"

// sortSerial puts results back in the serial order (task, variant, round): the
// tables and compare group the rounds of a (task, variant) as adjacent rows.
// results.jsonl itself keeps the execution order.
func sortSerial(results []Result, tasks []*Task, variants []*Variant) {
	ti, vi := map[string]int{}, map[string]int{}
	for i, t := range tasks {
		ti[t.Name] = i
	}
	for i, v := range variants {
		vi[v.Name] = i
	}
	sort.SliceStable(results, func(a, b int) bool {
		ra, rb := results[a], results[b]
		if ti[ra.Task] != ti[rb.Task] {
			return ti[ra.Task] < ti[rb.Task]
		}
		if vi[ra.Variant] != vi[rb.Variant] {
			return vi[ra.Variant] < vi[rb.Variant]
		}
		return ra.Repeat < rb.Repeat
	})
}

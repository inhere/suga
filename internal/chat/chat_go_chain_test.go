package chat

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/inhere/suga/internal/host"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// openSnap is a plan snapshot with the given statuses ("c" completed, "p" open).
func snapOf(raw string, statuses ...string) personal.PlanSnapshot {
	snap := personal.PlanSnapshot{Exists: raw != "", Raw: raw}
	for i, st := range statuses {
		snap.Steps = append(snap.Steps, "step"+string(rune('A'+i)))
		if st == "c" {
			snap.Completed++
		} else {
			snap.Open++
		}
	}
	return snap
}

// chainAt is an active chain that started on `open` with n pushes so far.
func chainAt(open personal.PlanSnapshot, pushes int) *goChain {
	return &goChain{active: true, pushes: pushes, open: open, base: open}
}

func TestGoStopCode(t *testing.T) {
	open := snapOf("plan1", "p", "p")
	progressed := snapOf("plan1", "c", "p") // same chain plan, one more done
	t.Run("each code", func(t *testing.T) {
		cases := []struct {
			name string
			c    *goChain
			f    goFacts
			want string
		}{
			{"cancelled", chainAt(open, 1), goFacts{cur: open, cancelled: true}, goStopCancelled},
			{"exiting counts as cancelled", chainAt(open, 1), goFacts{cur: open, exiting: true}, goStopCancelled},
			{"failed (RunFailed without an error)", chainAt(open, 1), goFacts{cur: open, failed: true}, goStopFailed},
			{"cut (truncated, wrap-up, empty final, yielded)", chainAt(open, 1), goFacts{cur: open, cut: true}, goStopCut},
			{"user", chainAt(open, 1), goFacts{cur: open, user: true}, goStopUser},
			{"pending", chainAt(open, 1), goFacts{cur: open, pending: true}, goStopPending},
			{"denied", chainAt(open, 1), goFacts{cur: open, denied: true}, goStopDenied},
			{"asks (question or input required)", chainAt(open, 1), goFacts{cur: open, asks: true}, goStopAsks},
			{"plan_done", chainAt(open, 1), goFacts{cur: snapOf("plan1", "c", "c")}, goStopPlanDone},
			{"limit", chainAt(open, goChainLimit), goFacts{cur: progressed}, goStopLimit},
			{"no_progress", func() *goChain { c := chainAt(open, 3); c.stalls = 1; return c }(), goFacts{cur: open}, goStopNoProgress},
			{"nothing stops", chainAt(open, 3), goFacts{cur: progressed}, ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				assert.Eq(t, tc.want, goStopCode(tc.c, tc.f))
			})
		}
	})
	t.Run("order of the rows", func(t *testing.T) {
		all := goFacts{cancelled: true, failed: true, cut: true, user: true, pending: true, denied: true, asks: true, cur: snapOf("plan1", "c", "c")}
		c := chainAt(open, goChainLimit)
		c.stalls = 1
		want := []string{goStopCancelled, goStopFailed, goStopCut, goStopUser, goStopPending, goStopDenied, goStopAsks, goStopPlanDone, goStopLimit, goStopNoProgress}
		f := all
		for _, code := range want {
			assert.Eq(t, code, goStopCode(c, f))
			switch code {
			case goStopCancelled:
				f.cancelled = false
			case goStopFailed:
				f.failed = false
			case goStopCut:
				f.cut = false
			case goStopUser:
				f.user = false
			case goStopPending:
				f.pending = false
			case goStopDenied:
				f.denied = false
			case goStopAsks:
				f.asks = false
			case goStopPlanDone:
				f.cur = open
			case goStopLimit:
				c.pushes = 3
			}
		}
	})
	t.Run("does not change the chain", func(t *testing.T) {
		c := chainAt(open, 4)
		c.stalls = 1
		before := goChain{active: c.active, pushes: c.pushes, stalls: c.stalls, open: c.open, base: c.base}
		_ = goStopCode(c, goFacts{cur: open})
		assert.Eq(t, before.pushes, c.pushes)
		assert.Eq(t, before.stalls, c.stalls)
		assert.Eq(t, before.base, c.base)
	})
	t.Run("an old finished plan is not the chain's", func(t *testing.T) {
		done := snapOf("old", "c", "c")
		c := chainAt(done, 1)
		assert.Eq(t, "", goStopCode(c, goFacts{cur: done, toolOK: 1}))
		assert.Eq(t, goStopNoProgress, goStopCode(func() *goChain { c := chainAt(done, 1); c.stalls = 1; return c }(), goFacts{cur: done}))
	})
	t.Run("a new plan with the same text is the chain's", func(t *testing.T) {
		done := snapOf("old", "c", "c")
		assert.Eq(t, goStopPlanDone, goStopCode(chainAt(done, 1), goFacts{cur: snapOf("new", "c", "c")}))
	})
	t.Run("without a plan a successful tool call is progress", func(t *testing.T) {
		none := personal.PlanSnapshot{}
		c := chainAt(none, 1)
		c.stalls = 1
		assert.Eq(t, "", goStopCode(c, goFacts{cur: none, toolOK: 2}))
		assert.Eq(t, goStopNoProgress, goStopCode(c, goFacts{cur: none}))
	})
	t.Run("an explanation-only edit is not progress", func(t *testing.T) {
		edited := snapOf("plan1-edited", "p", "p") // Raw differs, steps and counts do not
		c := chainAt(open, 2)
		c.stalls = 1
		assert.Eq(t, goStopNoProgress, goStopCode(c, goFacts{cur: edited}))
	})
}

func TestDecideGoStep(t *testing.T) {
	open := snapOf("plan1", "p", "p")
	progressed := snapOf("plan1", "c", "p")
	promise := personal.NudgeFinding{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "p"}
	cont := &personal.StallVerdict{Decision: "continue", Finding: &personal.NudgeFinding{Rule: personal.NudgeRuleStallJudge, Kind: personal.NudgeKindStall, Evidence: "j"}}
	steps := []string{"b"}
	t.Run("rule evidence first, whatever the buckets say", func(t *testing.T) {
		c := chainAt(open, 2)
		line, push, stop, _ := decideGoStep(c, goFacts{cur: progressed}, &goMaterial{findings: []personal.NudgeFinding{promise}, verdict: cont}, steps)
		assert.Eq(t, "", stop)
		assert.Eq(t, personal.NudgePrompt([]personal.NudgeFinding{promise}), line)
		assert.Eq(t, []personal.NudgeFinding{promise}, push)
	})
	t.Run("then the chain's plan steps", func(t *testing.T) {
		line, push, stop, _ := decideGoStep(chainAt(open, 2), goFacts{cur: progressed}, &goMaterial{verdict: cont}, steps)
		assert.Eq(t, "", stop)
		assert.Eq(t, goPlanPrompt(steps), line)
		assert.Len(t, push, 1)
		assert.Eq(t, "计划还有 1 项未完成", push[0].Evidence)
	})
	t.Run("then the judge's continue", func(t *testing.T) {
		none := personal.PlanSnapshot{}
		c := chainAt(none, 2)
		line, push, stop, _ := decideGoStep(c, goFacts{cur: none, toolOK: 1}, &goMaterial{verdict: cont}, nil)
		assert.Eq(t, "", stop)
		assert.Eq(t, personal.NudgePrompt([]personal.NudgeFinding{*cont.Finding}), line)
		assert.Eq(t, []personal.NudgeFinding{*cont.Finding}, push)
	})
	t.Run("the judge's other answers stop", func(t *testing.T) {
		none := personal.PlanSnapshot{}
		for decision, want := range map[string]string{
			"done": goStopJudgeDone, "wait": goStopJudgeWait, "error": goStopJudgeError,
			"canceled": goStopJudgeError, "skipped": goStopDone,
		} {
			t.Run(decision, func(t *testing.T) {
				_, _, stop, _ := decideGoStep(chainAt(none, 2), goFacts{cur: none, toolOK: 1},
					&goMaterial{verdict: &personal.StallVerdict{Decision: decision}}, nil)
				assert.Eq(t, want, stop)
			})
		}
		t.Run("no verdict at all", func(t *testing.T) {
			_, _, stop, _ := decideGoStep(chainAt(none, 2), goFacts{cur: none, toolOK: 1}, nil, nil)
			assert.Eq(t, goStopDone, stop)
		})
	})
	t.Run("mode off uses only the plan steps", func(t *testing.T) {
		line, _, stop, _ := decideGoStep(chainAt(open, 2), goFacts{cur: progressed, modeOff: true},
			&goMaterial{findings: []personal.NudgeFinding{promise}, verdict: cont}, steps)
		assert.Eq(t, "", stop)
		assert.Eq(t, goPlanPrompt(steps), line)
		_, _, stop, _ = decideGoStep(chainAt(personal.PlanSnapshot{}, 2), goFacts{cur: personal.PlanSnapshot{}, toolOK: 1, modeOff: true},
			&goMaterial{verdict: cont}, nil)
		assert.Eq(t, goStopDone, stop)
	})
	t.Run("the update counts the push, the stalls and re-takes the baseline", func(t *testing.T) {
		c := chainAt(open, 2)
		_, _, _, next := decideGoStep(c, goFacts{cur: progressed}, &goMaterial{findings: []personal.NudgeFinding{promise}}, steps)
		assert.Eq(t, 3, next.pushes)
		assert.Eq(t, 0, next.stalls)
		assert.Eq(t, progressed, next.base)
		// no progress counts up
		_, _, _, next = decideGoStep(c, goFacts{cur: open}, &goMaterial{findings: []personal.NudgeFinding{promise}}, steps)
		assert.Eq(t, 1, next.stalls)
		// the decision itself leaves the chain alone
		assert.Eq(t, 2, c.pushes)
		assert.Eq(t, open, c.base)
	})
}

// chainOut is what a go chain test reads after runTurn.
func (h *goHarness) goStops(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, ev := range h.nudgeEvents(t) {
		if ev.Name == "go" {
			out = append(out, ev.Attrs)
		}
	}
	return out
}

// runChain types a first request, then `:go`, and runs both as chat does.
func (h *goHarness) runChain(t *testing.T, arg string) {
	t.Helper()
	assert.NoErr(t, h.state.runTurn("干活", false, nil))
	line, injected, ok := h.state.goTurn(arg)
	assert.Require(t, assert.True(t, ok))
	assert.NoErr(t, h.state.runTurn(line, injected, nil))
}

func wantStop(t *testing.T, h *goHarness, reason string, pushes int) {
	t.Helper()
	stops := h.goStops(t)
	assert.Require(t, assert.Len(t, stops, 1))
	assert.Eq(t, "go_stopped", stops[0]["action"])
	assert.Eq(t, reason, stops[0]["reason"])
	assert.Eq(t, float64(pushes), toFloat(stops[0]["pushes"]))
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return -1
}

const chainPromise = "接下来我去写 T5 单测。"

func TestGoChainPlanDone(t *testing.T) {
	prov := &scriptProv{replies: []string{chainPromise}}
	h := newGoHarness(t, prov)
	h.addPlan(t, "pending:a", "pending:b")
	prov.onCall = func(_ context.Context, i int) error {
		switch i {
		case 1: // the :go turn completes one step
			h.addPlan(t, "completed:a", "pending:b")
		case 2: // the first push turn completes the rest
			h.addPlan(t, "completed:a", "completed:b")
		}
		return nil
	}
	h.runChain(t, "")
	assert.Eq(t, 3, prov.requests())
	wantStop(t, h, goStopPlanDone, 2)
	// the push line and the stop line, rendered (no placeholder left)
	out := h.out.String()
	assert.StrContains(t, out, "↻ /go 自动推回（第 1/9 次）：")
	// the :go itself is push 1, so the chain pushed once by itself
	assert.StrContains(t, out, "⏹ /go 已停止：计划已完成（自动推回 1 次）")
	assert.StrNotContains(t, out, "{")
}

// TestGoChainStopLineCountsAutoPushes: the stop line counts only the pushes
// the chain made by itself - `:go 文字` is the person's own request (no push),
// an unwritten `:go` is itself push 1 (see TestGoChainPlanDone).
func TestGoChainStopLineCountsAutoPushes(t *testing.T) {
	prov := &scriptProv{replies: []string{chainPromise}}
	h := newGoHarness(t, prov)
	h.addPlan(t, "pending:a", "pending:b")
	prov.onCall = func(_ context.Context, i int) error {
		switch i {
		case 1: // the :go 文字 turn completes one step
			h.addPlan(t, "completed:a", "pending:b")
		case 2: // the chain's first push completes the rest
			h.addPlan(t, "completed:a", "completed:b")
		}
		return nil
	}
	h.runChain(t, "补完测试")
	wantStop(t, h, goStopPlanDone, 1)
	assert.StrContains(t, h.out.String(), "⏹ /go 已停止：计划已完成（自动推回 1 次）")
}

func TestGoChainLimit(t *testing.T) {
	prov := &scriptProv{replies: []string{chainPromise}}
	h := newGoHarness(t, prov)
	var steps []string
	for i := 0; i < 12; i++ {
		steps = append(steps, "pending:s"+string(rune('a'+i)))
	}
	h.addPlan(t, steps...)
	prov.onCall = func(_ context.Context, i int) error {
		if i == 0 {
			return nil
		}
		// every chain turn completes one more step
		next := make([]string, len(steps))
		for j := range steps {
			next[j] = steps[j]
			if j < i {
				next[j] = "completed:" + strings.TrimPrefix(steps[j], "pending:")
			}
		}
		h.addPlan(t, next...)
		return nil
	}
	h.runChain(t, "")
	assert.Eq(t, 1+goChainLimit, prov.requests()) // the typed turn plus ten chain turns
	wantStop(t, h, goStopLimit, goChainLimit)
	assert.StrContains(t, h.out.String(), "已推满 10 次")
}

func TestGoChainNoProgress(t *testing.T) {
	prov := &scriptProv{replies: []string{chainPromise}}
	h := newGoHarness(t, prov)
	h.runChain(t, "")
	// the :go turn and one push; the second turn without progress stops
	assert.Eq(t, 3, prov.requests())
	wantStop(t, h, goStopNoProgress, 2)
}

func TestGoChainStopCodes(t *testing.T) {
	t.Run("asks", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise, "接下来我去写 T5 单测，要我继续吗？"}}
		h := newGoHarness(t, prov)
		h.runChain(t, "")
		assert.Eq(t, 2, prov.requests())
		wantStop(t, h, goStopAsks, 1)
	})
	t.Run("failed", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		prov.onCall = func(_ context.Context, i int) error {
			if i == 2 {
				return errors.New("boom")
			}
			return nil
		}
		h := newGoHarness(t, prov)
		h.runChain(t, "")
		assert.Eq(t, 3, prov.requests())
		wantStop(t, h, goStopFailed, 2)
	})
	t.Run("user: a message queued with Tab", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				h.state.followUps.push("排队的消息")
			}
			return nil
		}
		h = newGoHarness(t, prov)
		h.runChain(t, "")
		// typed turn, :go turn, then the queued message as its own turn - no push
		assert.Eq(t, 3, prov.requests())
		assert.Eq(t, "排队的消息", prov.last(2))
		wantStop(t, h, goStopUser, 1)
	})
	t.Run("user: a mode change during the turn", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				h.state.runNudgeCommand(":nudge auto")
			}
			return nil
		}
		h = newGoHarness(t, prov)
		h.runChain(t, "")
		assert.Eq(t, 2, prov.requests())
		wantStop(t, h, goStopUser, 1)
	})
	t.Run("a :nudge that changes nothing does not stop", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				h.state.runNudgeCommand(":nudge hint") // already hint
				h.state.runNudgeCommand(":nudge")
				h.state.runNudgeCommand(":nudge bogus")
			}
			return nil
		}
		h = newGoHarness(t, prov)
		h.runChain(t, "")
		wantStop(t, h, goStopNoProgress, 2)
	})
	t.Run("a stopReq left from the prompt does not touch the next chain", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		h := newGoHarness(t, prov)
		h.state.nudge.chain.stopReq.Store(true)
		h.runChain(t, "")
		wantStop(t, h, goStopNoProgress, 2)
	})
	t.Run("pending: a queued delivery", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				_, _, _ = h.source.inbox.Enqueue(host.Queued{Line: "来自投递"})
			}
			return nil
		}
		h = newGoHarness(t, prov)
		h.runChain(t, "")
		// The chain did not push over the delivery (the first request is the typed
		// one, the second the :go turn); the loop runs the delivery next.
		assert.True(t, prov.requests() >= 2)
		if prov.requests() > 2 {
			assert.StrContains(t, prov.last(2), "来自投递")
		}
		wantStop(t, h, goStopPending, 1)
	})
	t.Run("pending: a task notice, only where taskPending is wired", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		h := newGoHarness(t, prov)
		h.source.inbox.SetTasks(nil, nil, func() bool { return true })
		h.runChain(t, "")
		wantStop(t, h, goStopPending, 1)

		// wake_on_exit off: chat.go leaves taskPending nil, a notice is no turn
		prov2 := &scriptProv{replies: []string{chainPromise}}
		h2 := newGoHarness(t, prov2)
		f := h2.state.goFactsOf(context.Background(), personal.RunResult{}, nil, false, false, 0)
		assert.False(t, f.pending)
	})
	t.Run("a held session message is not pending", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				h.state.sess.HoldSessionMessage("HELD")
			}
			return nil
		}
		h = newGoHarness(t, prov)
		h.runChain(t, "")
		wantStop(t, h, goStopNoProgress, 2)
		assert.Eq(t, 1, h.state.heldSessionCount())
	})
	t.Run("cancelled by Esc shows the stop line", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(ctx context.Context, i int) error {
			if i == 2 {
				h.state.currentTurn().endTurn(false)
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		h = newGoHarness(t, prov)
		h.runChain(t, "")
		wantStop(t, h, goStopCancelled, 2)
		assert.StrContains(t, h.out.String(), "⏹ /go 已停止：已取消")
	})
	t.Run("leaving chat ends the chain without a line", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				h.state.currentTurn().endTurn(true)
			}
			return nil
		}
		h = newGoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		line, injected, _ := h.state.goTurn("")
		// A second Ctrl-C during the turn leaves: Run closed the session itself.
		assert.NoErr(t, h.state.runTurn(line, injected, nil))
		assert.True(t, exited(h.state.sess))
		wantStop(t, h, goStopCancelled, 1)
		assert.StrNotContains(t, h.out.String(), "已停止")
	})
	t.Run("a turn cut short", func(t *testing.T) {
		// facts are pure: the exit reads Truncated/WrapUp/EmptyFinal/yielded
		for name, res := range map[string]personal.RunResult{
			"truncated": {Truncated: true}, "wrap up": {WrapUp: "max_steps"}, "empty final": {EmptyFinal: true},
			"yielded": {Status: agentcore.RunYielded}, "failed state": {State: personal.RunFailed},
			"input required": {State: personal.RunInputRequired},
		} {
			t.Run(name, func(t *testing.T) {
				h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
				h.state.nudge.chain.active = true
				f := h.state.goFactsOf(context.Background(), res, nil, false, false, 0)
				assert.True(t, f.cut || f.failed || f.asks)
			})
		}
	})
}

// A stop is recorded once per chain, however many ways the turn ends.
func TestGoChainStopRecordedOnce(t *testing.T) {
	h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
	h.state.nudge.chain.active = true
	h.state.endGoChain(goStopUser, true)
	h.state.endGoChain(goStopCancelled, true)
	wantStop(t, h, goStopUser, 0)
}

func TestGoChainOldPlanIsNotTheChains(t *testing.T) {
	t.Run("an old finished plan does not stop the chain at the first turn", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		h := newGoHarness(t, prov)
		h.addPlan(t, "completed:a", "completed:b")
		h.runChain(t, "")
		wantStop(t, h, goStopNoProgress, 2)
	})
	t.Run("a new plan with the same text does", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		h := newGoHarness(t, prov)
		h.addPlan(t, "completed:a", "completed:b")
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				// the same steps rewritten with an explanation: a different plan entry
				raw := `{"explanation":"redo","plan":[{"step":"a","status":"completed"},{"step":"b","status":"completed"}]}`
				_, err := h.repo.AppendEntries(context.Background(), h.sessID, store.NewEntry{Type: store.EntryPlan, JSON: json.RawMessage(raw)})
				assert.NoErr(t, err)
			}
			return nil
		}
		h.runChain(t, "")
		wantStop(t, h, goStopPlanDone, 1)
	})
}

func TestGoChainModeOffUsesOnlyPlanSteps(t *testing.T) {
	prov := &scriptProv{replies: []string{chainPromise}}
	h := newGoHarness(t, prov)
	h.state.nudge.mode.Store(int32(nudgeModeOff))
	stub := newStallStub()
	h.state.stallJudge = stub.fn
	h.addPlan(t, "pending:a", "pending:b", "pending:c")
	prov.onCall = func(_ context.Context, i int) error {
		switch i {
		case 1:
			h.addPlan(t, "completed:a", "pending:b", "pending:c")
		case 2:
			h.addPlan(t, "completed:a", "completed:b", "completed:c")
		}
		return nil
	}
	h.runChain(t, "")
	assert.Eq(t, 3, prov.requests())
	assert.StrContains(t, prov.last(2), "[继续] 计划还有")
	assert.Eq(t, 0, stub.calls)
	wantStop(t, h, goStopPlanDone, 2)
}

func TestGoChainJudge(t *testing.T) {
	t.Run("continue pushes, no_progress is checked before asking again", func(t *testing.T) {
		prov := &scriptProv{replies: []string{"x", "已完成 T4。写 T5 单测。"}}
		h := newGoHarness(t, prov)
		stub := newStallStub()
		h.state.stallJudge = stub.fn
		h.runChain(t, "")
		// typed, :go, one judged push; the push turn made no progress either, so
		// the chain stops before asking the judge again
		assert.Eq(t, 3, prov.requests())
		assert.Eq(t, 1, stub.calls)
		assert.Eq(t, []string{"干活"}, stub.requests) // nudge.request, nothing added
		wantStop(t, h, goStopNoProgress, 2)
	})
	t.Run("the judge runs without the promise bucket and says done", func(t *testing.T) {
		prov := &scriptProv{replies: []string{"x"}}
		h := newGoHarness(t, prov)
		stub := newStallStub()
		stub.finding = nil // decision done
		h.state.stallJudge = stub.fn
		h.state.nudge.pushed = map[string]int{personal.NudgeKindPromise: 5}
		var got personal.StallInput
		h.state.stallJudge = func(ctx context.Context, sid string, r personal.RunResult, in personal.StallInput) personal.StallVerdict {
			got = in
			return stub.fn(ctx, sid, r, in)
		}
		h.runChain(t, "")
		assert.True(t, got.IgnoreQuota)
		wantStop(t, h, goStopJudgeDone, 1)
	})
	t.Run("wait and error", func(t *testing.T) {
		for decision, want := range map[string]string{"wait": goStopJudgeWait, "error": goStopJudgeError} {
			t.Run(decision, func(t *testing.T) {
				h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
				h.state.stallJudge = func(context.Context, string, personal.RunResult, personal.StallInput) personal.StallVerdict {
					return personal.StallVerdict{Decision: decision}
				}
				h.runChain(t, "")
				wantStop(t, h, want, 1)
			})
		}
	})
}

// The pre-check in nudgeDecide prepares material and changes no chain count.
func TestGoChainPrecheckChangesNothing(t *testing.T) {
	h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
	h.state.stallJudge = newStallStub().fn
	c := &h.state.nudge.chain
	c.active, c.pushes, c.stalls = true, 4, 1
	c.open = snapOf("p", "p")
	c.base = c.open
	res := personal.RunResult{State: personal.RunCompleted, Status: agentcore.RunCompleted, Output: "已完成 T4。写 T5 单测。"}
	push, all := h.state.nudgeDecide(context.Background(), res, nil)
	assert.Empty(t, push)
	assert.Empty(t, all)
	assert.Eq(t, 4, c.pushes)
	assert.Eq(t, 1, c.stalls)
	assert.Eq(t, snapOf("p", "p"), c.base)
	assert.True(t, c.active)
	assert.NotNil(t, c.material)
	assert.Len(t, h.goStops(t), 0)
}

func TestGoChainAutoIsQuietAfterAStop(t *testing.T) {
	promise := personal.NudgeFinding{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "p"}
	in := autoPushInput{mode: nudgeModeAuto, keyboardChain: true, findings: []personal.NudgeFinding{promise}}
	assert.Len(t, decideAutoPush(in), 1)
	in.chainStopped = true
	assert.Empty(t, decideAutoPush(in))

	t.Run("nudgeDecide neither pushes nor asks the judge", func(t *testing.T) {
		h, stub, result := newStallHarness(t)
		h.state.nudge.chain.stoppedThisChain = true
		push, _ := h.state.nudgeDecide(context.Background(), result, nil)
		assert.Empty(t, push)
		assert.Eq(t, 0, stub.calls)
	})
	t.Run("auto pushes again after the next keyboard turn", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		h := newAutoHarness(t, prov)
		h.runChain(t, "")
		wantStop(t, h, goStopNoProgress, 2)
		assert.True(t, h.state.nudge.chain.stoppedThisChain)
		before := prov.requests()
		assert.NoErr(t, h.state.runTurn("再来", false, nil))
		assert.False(t, h.state.nudge.chain.stoppedThisChain)
		// the typed turn plus auto's two pushes
		assert.Eq(t, before+3, prov.requests())
	})
	t.Run("the auto exit rechecks a message queued with Tab", func(t *testing.T) {
		assert.False(t, autoPushGate(true, false, true, true, false, false))
		assert.True(t, autoPushGate(true, false, false, true, false, false))
	})
}

func TestGoChainOpening(t *testing.T) {
	t.Run("goTurn marks the opening, a plain turn is not one", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
		h.addPlan(t, "pending:a")
		_, _, ok := h.state.goTurn("")
		assert.True(t, ok)
		push, opening := h.state.beginNudgeTurn(true)
		assert.True(t, push)
		assert.True(t, opening)
		c := &h.state.nudge.chain
		assert.True(t, c.active)
		assert.Eq(t, 1, c.pushes) // a bare :go is itself the first push
		assert.Eq(t, 1, c.open.Open)
		assert.False(t, c.opening)
	})
	t.Run("with text the first turn is no push", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
		_, injected, ok := h.state.goTurn("批准")
		assert.True(t, ok)
		assert.False(t, injected)
		push, opening := h.state.beginNudgeTurn(false)
		assert.False(t, push)
		assert.True(t, opening)
		assert.Eq(t, 0, h.state.nudge.chain.pushes)
	})
	t.Run("nothing to continue opens nothing", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
		_, _, ok := h.state.goTurn("")
		assert.False(t, ok)
		assert.False(t, h.state.nudge.chain.opening)
	})
	t.Run("a typed or queued turn ends the active chain as user", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
		h.state.nudge.chain.active = true
		h.state.nudge.chain.stoppedThisChain = true
		_, opening := h.state.beginNudgeTurn(false)
		assert.False(t, opening)
		assert.False(t, h.state.nudge.chain.active)
		assert.False(t, h.state.nudge.chain.stoppedThisChain) // a keyboard turn
		wantStop(t, h, goStopUser, 0)
	})
	t.Run("opening clears stopReq and stoppedThisChain", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
		c := &h.state.nudge.chain
		c.stopReq.Store(true)
		c.stoppedThisChain = true
		h.state.goTurn("文字")
		h.state.beginNudgeTurn(false)
		assert.False(t, c.stopReq.Load())
		assert.False(t, c.stoppedThisChain)
	})
}

func TestGoChainRequest(t *testing.T) {
	t.Run("appendRequest", func(t *testing.T) {
		assert.Eq(t, "加", appendRequest("", "加"))
		assert.Eq(t, "原\n加", appendRequest("原", "加"))
	})
	t.Run(":go 文字 adds to the request and the typed turn does not replace it", func(t *testing.T) {
		prov := &scriptProv{replies: []string{chainPromise}}
		h := newGoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("原请求", false, nil))
		line, injected, ok := h.state.goTurn("批准实施")
		assert.Require(t, assert.True(t, ok))
		assert.Eq(t, "原请求\n（用户追加：批准实施）", h.state.nudge.request)
		assert.NoErr(t, h.state.runTurn(line, injected, nil))
		assert.StrContains(t, h.state.nudge.request, "原请求")
		assert.StrContains(t, h.state.nudge.request, "（用户追加：批准实施）")
	})
	t.Run("an empty request falls back to the latest typed one", func(t *testing.T) {
		prov := &scriptProv{replies: []string{"好的"}}
		h := newGoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("存下来的请求", false, nil))
		h.state.nudge.request = "" // like a resumed chat
		assert.Eq(t, "存下来的请求", h.state.stallRequest(context.Background()))
		h.state.nudge.request = "刚输入的"
		assert.Eq(t, "刚输入的", h.state.stallRequest(context.Background()))
	})
}

func TestGoChainTexts(t *testing.T) {
	// every stop code has a rendered reason, in both languages' fallback (zh) form
	for _, code := range []string{goStopCancelled, goStopFailed, goStopCut, goStopUser, goStopPending, goStopDenied, goStopAsks,
		goStopPlanDone, goStopLimit, goStopNoProgress, goStopJudgeDone, goStopJudgeWait, goStopJudgeError, goStopDone} {
		t.Run(code, func(t *testing.T) {
			h := newGoHarness(t, &scriptProv{replies: []string{"x"}})
			h.state.nudge.chain.active = true
			h.state.endGoChain(code, true)
			out := h.out.String()
			assert.StrContains(t, out, "⏹ /go 已停止：")
			assert.StrNotContains(t, out, "{")
			assert.StrNotContains(t, out, "status.go.reason")
		})
	}
}

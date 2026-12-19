package personal

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/internal/personal/store"
)

func TestPlanSnapshot(t *testing.T) {
	snap := func(t *testing.T, raw string) PlanSnapshot {
		f := newMaskFixture(t)
		f.session("s")
		f.turn("s", "t1", store.TurnCompleted)
		if raw != "" {
			f.add("s", "t1", store.EntryPlan, json.RawMessage(raw))
		}
		return f.runner.PlanSnapshot(f.ctx, "s")
	}
	t.Run("no plan", func(t *testing.T) {
		assert.Eq(t, PlanSnapshot{}, snap(t, ""))
	})
	t.Run("open steps", func(t *testing.T) {
		raw := `{"plan":[{"step":"a","status":"completed"},{"step":"b","status":"in_progress"},{"step":"c","status":"pending"}]}`
		got := snap(t, raw)
		assert.True(t, got.Exists)
		assert.Eq(t, raw, got.Raw)
		assert.Eq(t, []string{"a", "b", "c"}, got.Steps)
		assert.Eq(t, 2, got.Open)
		assert.Eq(t, 1, got.Completed)
	})
	t.Run("all completed", func(t *testing.T) {
		got := snap(t, `{"plan":[{"step":"a","status":"completed"},{"step":"b","status":"completed"}]}`)
		assert.True(t, got.Exists)
		assert.Eq(t, 0, got.Open)
		assert.Eq(t, 2, got.Completed)
	})
}

func TestTurnToolOK(t *testing.T) {
	count := func(t *testing.T, statuses ...string) int {
		f := newStallFixture(t, statuses...)
		return f.runner.TurnToolOK(context.Background(), f.sid, "turn1")
	}
	t.Run("ok and failed calls", func(t *testing.T) {
		assert.Eq(t, 2, count(t, "ok", "error", "ok"))
	})
	t.Run("only failed", func(t *testing.T) {
		assert.Eq(t, 0, count(t, "error"))
	})
	t.Run("no calls", func(t *testing.T) {
		assert.Eq(t, 0, count(t))
	})
}

func TestRecordNudgeStop(t *testing.T) {
	f := newStallFixture(t)
	RecordNudgeStop(context.Background(), f.runner, f.sid, "plan_done", 3)
	evs := eventsOf(t, f.repo, f.sid, store.EventNudge)
	assert.Require(t, assert.Len(t, evs, 1))
	assert.Eq(t, "go", evs[0].Name)
	assert.Eq(t, NudgeActionGoStopped, evs[0].Attrs["action"])
	assert.Eq(t, "plan_done", evs[0].Attrs["reason"])
	assert.Eq(t, float64(3), toFloat(evs[0].Attrs["pushes"]))
}

func TestStallJudge(t *testing.T) {
	for _, d := range []string{stalljudge.DecisionDone, stalljudge.DecisionWait} {
		t.Run(d, func(t *testing.T) {
			f := newStallFixture(t, "ok")
			f.reply = func() (stalljudge.Verdict, error) { return stalljudge.Verdict{Decision: d, Reason: "x"}, nil }
			v := f.runner.StallJudge(context.Background(), f.sid, stallResult(f), StallInput{})
			assert.Eq(t, d, v.Decision)
			assert.Nil(t, v.Finding)
		})
	}
	t.Run("continue", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		v := f.runner.StallJudge(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.Eq(t, "continue", v.Decision)
		assert.Require(t, assert.NotNil(t, v.Finding))
		assert.Eq(t, NudgeKindStall, v.Finding.Kind)
	})
	t.Run("error", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		f.reply = func() (stalljudge.Verdict, error) { return stalljudge.Verdict{}, stalljudge.ErrParse }
		v := f.runner.StallJudge(context.Background(), f.sid, stallResult(f), StallInput{})
		assert.Eq(t, "error", v.Decision)
		assert.Nil(t, v.Finding)
	})
	t.Run("canceled", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		ctx, cancel := context.WithCancel(context.Background())
		f.reply = func() (stalljudge.Verdict, error) {
			cancel()
			return stalljudge.Verdict{}, context.Canceled
		}
		v := f.runner.StallJudge(ctx, f.sid, stallResult(f), StallInput{})
		assert.Eq(t, "canceled", v.Decision)
	})
	t.Run("skipped when the screen fails", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		res := stallResult(f)
		res.Truncated = true
		v := f.runner.StallJudge(context.Background(), f.sid, res, StallInput{})
		assert.Eq(t, "skipped", v.Decision)
		assert.Eq(t, 0, f.calls)
	})
	t.Run("skipped when the judge is off", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		f.runner.cfg.StallJudge = nil
		assert.Eq(t, "skipped", f.runner.StallJudge(context.Background(), f.sid, stallResult(f), StallInput{}).Decision)
	})
	t.Run("IgnoreQuota passes a full promise bucket", func(t *testing.T) {
		f := newStallFixture(t, "ok")
		full := map[string]int{NudgeKindPromise: MaxNudgePromisePushes}
		assert.Eq(t, "skipped", f.runner.StallJudge(context.Background(), f.sid, stallResult(f), StallInput{Pushed: full}).Decision)
		assert.Eq(t, "continue", f.runner.StallJudge(context.Background(), f.sid, stallResult(f), StallInput{Pushed: full, IgnoreQuota: true}).Decision)
	})
	t.Run("IgnoreQuota keeps the tool and question screens", func(t *testing.T) {
		f := newStallFixture(t, "error")
		in := StallInput{IgnoreQuota: true}
		assert.Eq(t, "skipped", f.runner.StallJudge(context.Background(), f.sid, stallResult(f), in).Decision)
		f2 := newStallFixture(t, "ok")
		res := stallResult(f2)
		res.Output = "要我继续写 T5 吗？"
		assert.Eq(t, "skipped", f2.runner.StallJudge(context.Background(), f2.sid, res, in).Decision)
		assert.Eq(t, 0, f.calls+f2.calls)
	})
}

func TestLatestTypedRequest(t *testing.T) {
	f := newMaskFixture(t)
	t.Run("skips steer and context update entries", func(t *testing.T) {
		f.mixedSession("s1")
		f.turn("s1", "later", store.TurnCompleted)
		f.meta("s1", "later", "steer after", metaSteer)
		f.meta("s1", "later", "ctx update after", metaContextUpdate)
		assert.Eq(t, "third typed request", f.runner.LatestTypedRequest(f.ctx, "s1"))
		assert.Eq(t, f.runner.turnPrompt(f.ctx, "s1", RunRequest{Injected: true}), f.runner.LatestTypedRequest(f.ctx, "s1"))
	})
	t.Run("skips an injected request", func(t *testing.T) {
		f.session("s3")
		f.turn("s3", "t31", store.TurnCompleted)
		f.msg("s3", "t31", "user", "typed")
		f.meta("s3", "t31", "stop hook reply", metaInjected)
		assert.Eq(t, "typed", f.runner.LatestTypedRequest(f.ctx, "s3"))
	})
	t.Run("skips a rewound request", func(t *testing.T) {
		f.session("s2")
		f.turn("s2", "t21", store.TurnCompleted)
		f.msg("s2", "t21", "user", "kept request")
		cut := f.msg("s2", "t21", "assistant", "answer")
		f.turn("s2", "t22", store.TurnCompleted)
		f.msg("s2", "t22", "user", "undone request")
		f.rewind("s2", cut)
		assert.Eq(t, "kept request", f.runner.LatestTypedRequest(f.ctx, "s2"))
	})
	t.Run("no request", func(t *testing.T) {
		f.session("s4")
		assert.Eq(t, "", f.runner.LatestTypedRequest(f.ctx, "s4"))
	})
}

// TestTypedTexts covers suga-dhlz: only what a person typed counts as theirs.
func TestTypedTexts(t *testing.T) {
	f := newMaskFixture(t)
	t.Run("typed prompts and keyboard steers, not injected text", func(t *testing.T) {
		f.session("s1")
		f.turn("s1", "t1", store.TurnCompleted)
		f.msg("s1", "t1", "user", "first typed with a link")
		f.meta("s1", "t1", "stop hook reply", metaInjected)
		f.meta("s1", "t1", "task notice", metaTaskNotice)
		f.add("s1", "t1", store.EntryUser, SteerMessage(Steer{Text: "typed steer", Source: SteerSourceKeyboard}))
		f.add("s1", "t1", store.EntryUser, SteerMessage(Steer{Text: "other session steer", Source: "send:peer"}))
		f.turn("s1", "t2", store.TurnCompleted)
		f.msg("s1", "t2", "user", "second typed")
		assert.Eq(t, []string{"first typed with a link", "typed steer", "second typed"}, f.runner.TypedTexts(f.ctx, "s1"))
	})
	t.Run("a rewound request is dropped", func(t *testing.T) {
		f.session("s2")
		f.turn("s2", "t21", store.TurnCompleted)
		f.msg("s2", "t21", "user", "kept request")
		cut := f.msg("s2", "t21", "assistant", "answer")
		f.turn("s2", "t22", store.TurnCompleted)
		f.msg("s2", "t22", "user", "undone request")
		f.rewind("s2", cut)
		assert.Eq(t, []string{"kept request"}, f.runner.TypedTexts(f.ctx, "s2"))
	})
}

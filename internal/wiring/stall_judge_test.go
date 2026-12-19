package wiring

import (
	"context"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/judge/stalljudge"
)

// TestStallJudgeBuild: the stall judge is independent of the origin judge's
// switch and reaches the provider it was given when no model is configured.
func TestStallJudgeBuild(t *testing.T) {
	resetConfig(t)
	// resetConfig already sets tools.origin_judge.enabled=false; say it again.
	assert.NoErr(t, gkconfig.Set("tools.origin_judge.enabled", false))
	main := &judgeFake{reply: `{"decision":"continue","reason":"还有 T5"}`}
	judge := newStallJudge(appconfig.ModelSettings{}, main, personal.EstimateOptions{Mode: personal.EstimateOff})
	assert.Require(t, assert.NotNil(t, judge))

	v, err := judge(context.Background(), stalljudge.Input{UserRequest: "做 T5", AnswerTail: "写 T5 单测。"})
	assert.NoErr(t, err)
	assert.Eq(t, stalljudge.DecisionContinue, v.Decision)
	assert.Eq(t, int32(1), main.calls.Load())
	assert.Eq(t, stalljudge.Marker, firstLine(main.last.System))
}

func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	return s
}

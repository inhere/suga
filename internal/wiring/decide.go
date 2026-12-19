package wiring

// Assembly of "suga decide" (design 2026-12-05-decide-command): the decision
// model (System One) is asked first, the chat judge is the fallback, and the
// outer budget decides when to stop. The question, the validation and the
// mapping live in internal/decide; this file only picks models and the order.
//
// The models come from the configuration file (appconfig.ReadModelSettings("")):
// models.decision for System One, judgeModelSpec for the chat judge. They are
// not affected by the SDK's EngineOptions.Model, which only picks the main model
// of a session; a decision opens no session and writes nothing to the store.

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/decide"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
)

// defaultDecideTimeout bounds a whole decision (both paths) when the caller
// gives none.
const defaultDecideTimeout = 30 * time.Second

// newDecisionJudgeFn and buildDecideChatProvider are the test seams of Decide;
// production code never reassigns them.
var newDecisionJudgeFn = cachedDecisionJudge

// buildDecideChatProvider builds the chat judge's provider, only when the
// fallback runs. It is the stall judge's choice (judgeModelSpec, else the main
// model) with the budget estimator off: a decision is not a session turn.
var buildDecideChatProvider = func(settings appconfig.ModelSettings) (agentcore.Provider, error) {
	estimate := personal.EstimateOptions{Mode: personal.EstimateOff}
	if spec, ok := judgeModelSpec(settings); ok {
		return buildProviderWithEstimate(spec, estimate)
	}
	return buildMainProviderWithEstimate(settings, estimate)
}

// Decide answers req. timeout bounds the whole call (<= 0 means 30s); the
// decision model additionally keeps its own short timeout (decisionTimeout,
// applied inside ask as a child of the outer context, so the earlier deadline
// wins).
//
// Order: the decision model first, mapped by decide.FromDecision. When it is not
// configured or fails, the chat judge answers (decide.Judge) and the result
// carries the reason in Fallback. Exceptions: with req.NoFallback neither case
// falls back and the call fails; and once the outer context has ended nothing is
// left to fall back with, so the context's error is returned.
//
// The Result is returned on error too, carrying API (the path last tried),
// Fallback and MS. req is normalized here if the caller has not done so.
func Decide(ctx context.Context, req decide.Request, timeout time.Duration) (decide.Result, error) {
	start := time.Now()
	finish := func(res decide.Result, err error) (decide.Result, error) {
		res.MS = time.Since(start).Milliseconds()
		return res, err
	}
	if err := req.Normalize(); err != nil {
		return finish(decide.Result{}, err)
	}
	if timeout <= 0 {
		timeout = defaultDecideTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	settings, err := appconfig.ReadModelSettings("")
	if err != nil {
		return finish(decide.Result{}, err)
	}

	fallback := ""
	if dj := newDecisionJudgeFn(settings); dj != nil {
		ans, in, out, err := dj.ask(ctx, req.DecisionState(), req.DecisionQuestion())
		if err == nil {
			var res decide.Result
			if res, err = decide.FromDecision(req, ans); err == nil {
				res.InTokens, res.OutTokens = in, out
				return finish(res, nil)
			}
		}
		failed := decide.Result{API: decide.APISystemOne, InTokens: in, OutTokens: out}
		// An ended outer budget (deadline or cancellation) leaves nothing to fall
		// back with, whatever the decision model's own failure was.
		if cerr := ctx.Err(); cerr != nil {
			return finish(failed, cerr)
		}
		fallback = fallbackReason(err)
		failed.Fallback = fallback
		if req.NoFallback {
			return finish(failed, fmt.Errorf("decision model failed and fallback is disabled: %w", err))
		}
		slog.Warn("decide: decision model failed; falling back to the chat judge", "err", err)
	} else if req.NoFallback {
		return finish(decide.Result{API: decide.APISystemOne}, fmt.Errorf("decision model is not configured (models.decision) and fallback is disabled"))
	}

	p, err := buildDecideChatProvider(settings)
	if err != nil {
		return finish(decide.Result{API: decide.APIChat, Fallback: fallback}, err)
	}
	res, err := decide.Judge(ctx, p, req)
	res.Fallback = fallback
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			err = cerr
		}
		return finish(res, err)
	}
	return finish(res, nil)
}

package wiring

// The decision model (System One) path of the stall and origin judges: asked
// first when models.decision is set, with the chat judge as the fallback
// (design 2026-12-04). This file only assembles; the question, the answer
// validation and the mapping live in stalljudge / originjudge.

import (
	"context"
	"sync"
	"time"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

// decisionTimeout bounds one System One request (measured 0.6-1.8s); the rest
// of the judge's own budget (stall 20s, origin 45s) is left to the chat
// fallback. It is a variable only so tests can shorten it.
var decisionTimeout = 5 * time.Second

// fallbackReasonRunes caps the fallback reason written to the trace.
const fallbackReasonRunes = 200

// decisionJudge asks the decision model. The client is built on first use, so
// a judge that never fires costs nothing and a broken decision model only
// degrades to the chat judge.
type decisionJudge struct {
	model   string
	timeout time.Duration
	client  func() (judgecall.Decider, error)
}

// newDecisionJudge returns nil when models.decision is unset. The client takes
// base_url, api_key and headers of the decision model's own provider config and
// the global network.proxy selector, as the chat providers do.
func newDecisionJudge(settings appconfig.ModelSettings) *decisionJudge {
	if settings.Decision == nil {
		return nil
	}
	spec := *settings.Decision
	var (
		once   sync.Once
		built  judgecall.Decider
		bldErr error
	)
	return &decisionJudge{model: spec.APIModel(), timeout: decisionTimeout, client: func() (judgecall.Decider, error) {
		once.Do(func() {
			selector, err := networkProxySelector()
			if err != nil {
				bldErr = err
				return
			}
			built, bldErr = llm.NewDecisionClient(llm.DecisionConfig{
				BaseURL: spec.Provider.BaseURL, APIKey: spec.Provider.APIKey,
				Headers: spec.Provider.Headers, Proxy: networkProxyFunc(selector),
			})
		})
		return built, bldErr
	}}
}

// ask runs one System One question under the short timeout (a child of ctx, so
// ctx stays the judge's outer budget). The caller checks ctx.Err() on failure
// to tell the outer budget ending from a System One failure.
func (d *decisionJudge) ask(ctx context.Context, state map[string]any, q llm.DecisionQuestion) (llm.DecisionAnswer, int, int, error) {
	c, err := d.client()
	if err != nil {
		return llm.DecisionAnswer{}, 0, 0, err
	}
	dctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	return judgecall.Decide(dctx, c, d.model, state, q)
}

// fallbackReason is the trace text for a System One failure: redacted first,
// then cut to fallbackReasonRunes characters.
func fallbackReason(err error) string {
	r := []rune(redact.Secrets(err.Error()))
	if len(r) > fallbackReasonRunes {
		r = r[:fallbackReasonRunes]
	}
	return string(r)
}

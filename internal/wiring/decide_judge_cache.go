package wiring

import (
	"crypto/sha256"
	"fmt"
	"sync"

	appconfig "github.com/inhere/suga/internal/config"
)

// Decide re-reads the configuration on every call, so a fresh decision client
// (and a fresh TLS connection) per call cost about one extra second against a
// reused one (T1 measurement, plan 2026-12-05 next batch: 0.6–0.8s on a warm
// connection, 1.5–2.4s with a new client each call). A long-lived process (the
// SDK's Engine.Decide) keeps one decisionJudge per effective configuration;
// a changed model, endpoint, key, headers or proxy gets a new one. The CLI runs
// one decision per process and gains nothing here.
var decideJudgeCache struct {
	mu    sync.Mutex
	key   string
	judge *decisionJudge
}

// cachedDecisionJudge returns the decision judge for settings, reusing the last
// one while the configuration it was built from is unchanged. Only the latest
// configuration is kept: a decision process rarely alternates between two.
func cachedDecisionJudge(settings appconfig.ModelSettings) *decisionJudge {
	if settings.Decision == nil {
		return nil
	}
	key, err := decisionJudgeKey(settings.Decision)
	if err != nil {
		// The proxy setting is unreadable: build an uncached judge, whose client
		// build reports the same error.
		return newDecisionJudge(settings)
	}
	decideJudgeCache.mu.Lock()
	defer decideJudgeCache.mu.Unlock()
	if decideJudgeCache.judge == nil || decideJudgeCache.key != key {
		decideJudgeCache.key, decideJudgeCache.judge = key, newDecisionJudge(settings)
	}
	return decideJudgeCache.judge
}

// decisionJudgeKey identifies everything the decision client is built from.
// The api key enters only as a hash so the key string holds no secret; fmt
// prints maps in sorted key order, so equal headers give equal keys.
func decisionJudgeKey(spec *appconfig.ModelSpec) (string, error) {
	proxy, err := appconfig.ReadNetworkProxy()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%q|%q|%x|%v|%q|%q", spec.APIModel(), spec.Provider.BaseURL,
		sha256.Sum256([]byte(spec.Provider.APIKey)), spec.Provider.Headers, proxy.URL, proxy.Sites), nil
}

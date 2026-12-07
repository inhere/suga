package wiring

import (
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
)

// TestCachedDecisionJudge: the judge (and so its client and connection) is
// reused while the effective configuration is unchanged, and rebuilt when any
// input of the client changes.
func TestCachedDecisionJudge(t *testing.T) {
	settings := func(model, base, key string, headers map[string]string) appconfig.ModelSettings {
		return appconfig.ModelSettings{Decision: &appconfig.ModelSpec{Model: model,
			Provider: appconfig.ProviderConfig{ID: "p", BaseURL: base, APIKey: key, Headers: headers}}}
	}
	base := settings("m", "http://a", "k1", map[string]string{"x": "1", "y": "2"})

	t.Run("unset decision model gives nil", func(t *testing.T) {
		resetConfig(t)
		assert.True(t, cachedDecisionJudge(appconfig.ModelSettings{}) == nil)
	})
	t.Run("same configuration reuses the judge", func(t *testing.T) {
		resetConfig(t)
		first := cachedDecisionJudge(base)
		assert.Require(t, assert.True(t, first != nil))
		again := cachedDecisionJudge(settings("m", "http://a", "k1", map[string]string{"y": "2", "x": "1"}))
		assert.True(t, first == again)
	})
	t.Run("a changed client input rebuilds the judge", func(t *testing.T) {
		resetConfig(t)
		for name, s := range map[string]appconfig.ModelSettings{
			"model":   settings("m2", "http://a", "k1", base.Decision.Provider.Headers),
			"baseURL": settings("m", "http://b", "k1", base.Decision.Provider.Headers),
			"apiKey":  settings("m", "http://a", "k2", base.Decision.Provider.Headers),
			"headers": settings("m", "http://a", "k1", map[string]string{"x": "9"}),
		} {
			cur := cachedDecisionJudge(base)
			assert.True(t, cachedDecisionJudge(s) != cur, name)
		}
		cur := cachedDecisionJudge(base)
		assert.NoErr(t, gkconfig.Set("network", map[string]any{"proxy": map[string]any{"url": "http://127.0.0.1:10801"}}))
		assert.True(t, cachedDecisionJudge(base) != cur, "proxy")
	})
	t.Run("the cache key holds no api key", func(t *testing.T) {
		resetConfig(t)
		key, err := decisionJudgeKey(settings("m", "http://a", "secret-value-123", nil).Decision)
		assert.NoErr(t, err)
		assert.NotContains(t, key, "secret-value-123")
	})
}

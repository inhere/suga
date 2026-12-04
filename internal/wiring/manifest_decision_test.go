package wiring

import (
	"testing"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
)

// TestManifestDecisionModel: models.decision shows in the manifest with its
// type; other models carry no type.
func TestManifestDecisionModel(t *testing.T) {
	main := appconfig.ModelSpec{Provider: appconfig.ProviderConfig{ID: "openai", Type: appconfig.ProviderTypeOpenAI}, Model: "gpt-4o"}
	t.Run("set", func(t *testing.T) {
		dec := appconfig.ModelSpec{Provider: appconfig.ProviderConfig{ID: "cc", Type: appconfig.ProviderTypeSystemOne}, Model: "jev"}
		m := BuildManifest(ManifestInput{Settings: appconfig.ModelSettings{Main: main, Decision: &dec}})
		assert.Require(t, assert.NotNil(t, m.Models.Decision))
		assert.Eq(t, "jev", m.Models.Decision.Model)
		assert.Eq(t, "cc", m.Models.Decision.Provider)
		assert.Eq(t, "systemone", m.Models.Decision.Type)
		assert.Eq(t, "", m.Models.Main.Type)
	})
	t.Run("unset", func(t *testing.T) {
		m := BuildManifest(ManifestInput{Settings: appconfig.ModelSettings{Main: main}})
		assert.Nil(t, m.Models.Decision)
	})
}

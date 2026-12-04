package cli

import (
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/wiring"
)

// TestManifestTextDecisionModel: the text manifest lists the decision model
// with its type, and nothing when models.decision is unset.
func TestManifestTextDecisionModel(t *testing.T) {
	var m wiring.Manifest
	m.Models.Main = wiring.ManifestModel{Provider: "openai", Model: "gpt-4o"}
	t.Run("set", func(t *testing.T) {
		m.Models.Decision = &wiring.ManifestModel{Provider: "cc", Model: "jev", Type: "systemone"}
		var b strings.Builder
		assert.NoErr(t, writeManifestText(&b, m))
		assert.StrContains(t, b.String(), "decision  cc/jev (type systemone)")
	})
	t.Run("unset", func(t *testing.T) {
		m.Models.Decision = nil
		var b strings.Builder
		assert.NoErr(t, writeManifestText(&b, m))
		assert.StrNotContains(t, b.String(), "decision")
	})
}

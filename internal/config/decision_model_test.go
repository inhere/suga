package axconfig

import (
	"slices"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

// decisionProviders serves one conversation model and one decision (System One)
// model from the same provider. Tests prepend the `model:` line they need: a YAML
// document with two model: keys would be a duplicate key, not an override.
const decisionProviders = `
providers:
  cc:
    type: openai
    base_url: https://cc.example/v1
    models:
      chat: {}
      compact: {}
      jev-1.14.0:
        type: systemone
`

// TestSystemOneModelType covers the type itself: it is a model-level type only,
// and a decision model is not a dialogue provider.
func TestSystemOneModelType(t *testing.T) {
	t.Run("provider level is rejected", func(t *testing.T) {
		loadYAML(t, "providers:\n  cc:\n    type: systemone\n")
		_, err := ReadProviders()
		assert.Require(t, assert.ErrMsg(t, err, "providers.cc.type: systemone 只能设在模型上"))
	})
	t.Run("model level is accepted", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\n"+decisionProviders)
		providers, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, ProviderTypeOpenAI, providers["cc"].Type)
		assert.Eq(t, ProviderTypeSystemOne, providers["cc"].Models["jev-1.14.0"].Type)
		spec, err := ResolveModel("cc/jev-1.14.0", providers, "")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, ProviderTypeSystemOne, spec.Provider.Type)
	})
	t.Run("unknown model type is still rejected", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\nproviders:\n  cc:\n    type: openai\n    models:\n      chat:\n        type: gemini\n")
		_, err := ReadProviders()
		assert.Require(t, assert.ErrMsgContains(t, err, `unsupported type "gemini"`))
	})
	t.Run("decisions are not built as dialogue providers", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\nmodels:\n  decision: cc/jev-1.14.0\n"+decisionProviders)
		settings, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.NotNil(t, settings.Decision))
		_, err = BuildProviderWithProxy(*settings.Decision, nil)
		assert.Require(t, assert.ErrMsg(t, err, "cc/jev-1.14.0: type systemone 是判断模型，不能构建为对话 provider"))
	})
}

// TestDecisionModelSelection covers resolving models.decision and the direction
// check: it must point at a systemone model.
func TestDecisionModelSelection(t *testing.T) {
	t.Run("resolved and readable", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\nmodels:\n  decision: cc/jev-1.14.0\n"+decisionProviders)
		settings, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.NotNil(t, settings.Decision))
		assert.Eq(t, "cc/jev-1.14.0", settings.Decision.Ref())
		assert.Eq(t, ProviderTypeSystemOne, settings.Decision.Provider.Type)
		value, present, err := effectiveConfigValue("models.decision")
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, present)
		assert.Eq(t, "cc/jev-1.14.0", value)
	})
	t.Run("unset stays nil", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\n"+decisionProviders)
		settings, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		assert.Nil(t, settings.Decision)
		value, present, err := effectiveConfigValue("models.decision")
		assert.Require(t, assert.NoErr(t, err))
		assert.False(t, present)
		assert.Eq(t, "", value)
	})
	t.Run("a dialogue model is rejected", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\nmodels:\n  decision: cc/chat\n"+decisionProviders)
		_, err := ReadModelSettings("")
		assert.Require(t, assert.ErrMsg(t, err, "models.decision: cc/chat 不是判断模型，只能指向 type: systemone 的模型"))
	})
}

// TestDecisionModelExcludedFromTextPositions covers the second direction: no
// key that makes a model write text may resolve to a decision model.
func TestDecisionModelExcludedFromTextPositions(t *testing.T) {
	const suffix = " 是判断模型，只能用于 models.decision"
	cases := []struct{ name, doc, want string }{
		{"main model", "model: cc/jev-1.14.0\n", "model: cc/jev-1.14.0" + suffix},
		{"fallback", "model: cc/chat\nfallback_models:\n  - cc/chat\n  - cc/jev-1.14.0\n", "fallback_models[1]: cc/jev-1.14.0" + suffix},
		{"compact_model", "model: cc/chat\ncompact_model: cc/jev-1.14.0\n", "compact_model: cc/jev-1.14.0" + suffix},
		{"models.compact", "model: cc/chat\nmodels:\n  compact: cc/jev-1.14.0\n", "models.compact: cc/jev-1.14.0" + suffix},
		{"models.idle", "model: cc/chat\nmodels:\n  idle: cc/jev-1.14.0\n", "models.idle: cc/jev-1.14.0" + suffix},
		{"models.handoff", "model: cc/chat\nmodels:\n  handoff: cc/jev-1.14.0\n", "models.handoff: cc/jev-1.14.0" + suffix},
		{"models.judge", "model: cc/chat\nmodels:\n  judge: cc/jev-1.14.0\n", "models.judge: cc/jev-1.14.0" + suffix},
		{"agents.model", "model: cc/chat\nagents:\n  model: cc/jev-1.14.0\n", "agents.model: cc/jev-1.14.0" + suffix},
		// The loose name matching resolves both short forms to the decision model;
		// the check must look at the resolved provider type, not the string.
		{"loose main model", "model: jev\n", "model: cc/jev-1.14.0" + suffix},
		{"loose models.judge", "model: cc/chat\nmodels:\n  judge: cc/jev\n", "models.judge: cc/jev-1.14.0" + suffix},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loadYAML(t, tc.doc+decisionProviders)
			_, err := ReadModelSettings("")
			assert.Require(t, assert.ErrMsgContains(t, err, tc.want))
		})
	}
	t.Run("dialogue models still resolve", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\nmodels:\n  judge: cc/compact\n  decision: cc/jev-1.14.0\n"+decisionProviders)
		settings, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "cc/compact", settings.Judge.Ref())
	})
}

// TestDecisionModelNotSwitchableInCatalog: the model catalog is what chat's
// :model, the ACP model list and the agent tools consume, so a decision model
// must never be a switch target listed there.
func TestDecisionModelNotSwitchableInCatalog(t *testing.T) {
	t.Run("configured decision model", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\nmodels:\n  decision: cc/jev-1.14.0\n"+decisionProviders)
		providers, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		settings, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		catalog := BuildModelCatalog(providers, settings)
		assert.Eq(t, []string{"cc/chat", "cc/compact"}, catalog.Switchable)
		decision := findCatalogModel(t, catalog, "cc/jev-1.14.0")
		assert.False(t, decision.CanSwitch)
		assert.Eq(t, ProviderTypeSystemOne, decision.Type)
		assert.Eq(t, 0, len(decision.Roles))
	})
	t.Run("decision model passed as a role", func(t *testing.T) {
		loadYAML(t, "model: cc/chat\n"+decisionProviders)
		providers, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		spec, err := ResolveModel("cc/jev-1.14.0", providers, "")
		assert.Require(t, assert.NoErr(t, err))
		// ReadModelSettings would reject this combination; the projection itself
		// must keep a decision model out of the switch list all the same.
		catalog := BuildModelCatalog(providers, ModelSettings{Main: spec, Compact: &spec})
		decision := findCatalogModel(t, catalog, "cc/jev-1.14.0")
		assert.Eq(t, []string{"current", "compact"}, decision.Roles)
		assert.False(t, decision.CanSwitch)
		assert.Eq(t, []string{"cc/chat", "cc/compact"}, catalog.Switchable)
	})
}

// TestDecisionConfigCrossCheck: the registry entry of models.decision and the
// `config set` cross-check (a type write re-reads the model settings).
func TestDecisionConfigCrossCheck(t *testing.T) {
	t.Run("protected model selection key", func(t *testing.T) {
		descriptor, err := MatchConfigKey("models.decision")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, ConfigTypeString, descriptor.Type)
		assert.Eq(t, "model", descriptor.Reader)
		assert.True(t, descriptor.Writable)
		assert.True(t, descriptor.Protected)
		assert.True(t, isModelSelectionKey("models.decision"))
		assert.NotEmpty(t, ConfigKeyDescription("models.decision"))
	})
	t.Run("type enum lists systemone", func(t *testing.T) {
		values := ConfigEnumValues("providers.<id>.models.<name>.type")
		assert.True(t, slices.Contains(values, ProviderTypeSystemOne))
	})
	t.Run("turning the main model into a decision model is refused", func(t *testing.T) {
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
		content := "model: cc/chat\nproviders:\n  cc:\n    type: openai\n    models:\n      chat:\n        type: systemone\n"
		err := ValidateConfigCandidate([]byte(content), "providers.cc.models.chat.type")
		assert.Require(t, assert.ErrMsgContains(t, err, "model: cc/chat 是判断模型，只能用于 models.decision"))
		assert.Eq(t, 2, err.(interface{ ExitCode() int }).ExitCode())
	})
	t.Run("a dotted model name is addressed the same way", func(t *testing.T) {
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
		content := "model: cc/jev-1.14.0\nproviders:\n  cc:\n    type: openai\n    models:\n      jev-1.14.0:\n        type: systemone\n"
		err := ValidateConfigCandidate([]byte(content), "providers.cc.models.jev-1.14.0.type")
		assert.Require(t, assert.ErrMsgContains(t, err, "model: cc/jev-1.14.0 是判断模型，只能用于 models.decision"))
	})
	t.Run("a provider level systemone is refused", func(t *testing.T) {
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
		content := "model: cc/chat\nproviders:\n  cc:\n    type: systemone\n    models:\n      chat: {}\n"
		err := ValidateConfigCandidate([]byte(content), "providers.cc.type")
		assert.Require(t, assert.ErrMsgContains(t, err, "providers.cc.type: systemone 只能设在模型上"))
	})
	t.Run("an unused decision model is accepted", func(t *testing.T) {
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
		content := "model: cc/chat\nproviders:\n  cc:\n    type: openai\n    models:\n      chat: {}\n      jev-1.14.0:\n        type: systemone\n"
		assert.NoErr(t, ValidateConfigCandidate([]byte(content), "providers.cc.models.jev-1.14.0.type"))
	})
	t.Run("setting models.decision through config set", func(t *testing.T) {
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
		content := "model: cc/chat\nmodels:\n  decision: cc/jev-1.14.0\n" + decisionProviders
		assert.NoErr(t, ValidateConfigCandidate([]byte(content), "models.decision"))
		// The unset path allows a config without a main model (isModelSelectionKey).
		assert.NoErr(t, ValidateConfigCandidate([]byte("providers:\n  cc:\n    type: openai\n    models:\n      jev-1.14.0:\n        type: systemone\n"), "models.decision", true))
	})
}

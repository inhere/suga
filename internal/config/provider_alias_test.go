package axconfig

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestReadProvidersAliases covers providers.<id>.aliases: both accepted shapes
// (YAML list and comma separated string) and the three refusals.
func TestReadProvidersAliases(t *testing.T) {
	t.Run("list form", func(t *testing.T) {
		loadYAML(t, `
providers:
  command-code:
    type: openai
    aliases: [cmdc, cc]
`)
		ps, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []string{"cmdc", "cc"}, ps["command-code"].Aliases)
	})

	t.Run("comma separated string is trimmed and deduplicated", func(t *testing.T) {
		loadYAML(t, `
providers:
  command-code:
    type: openai
    aliases: " cmdc , cc ,,cmdc "
`)
		ps, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []string{"cmdc", "cc"}, ps["command-code"].Aliases)
	})

	t.Run("unset aliases stay empty", func(t *testing.T) {
		loadYAML(t, "providers:\n  command-code:\n    type: openai\n")
		ps, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, len(ps["command-code"].Aliases))
	})

	t.Run("an alias must not be a provider id", func(t *testing.T) {
		loadYAML(t, `
providers:
  command-code:
    type: openai
    aliases: [openai]
`)
		_, err := ReadProviders()
		assert.ErrMsg(t, err, `providers.command-code.aliases: alias "openai" is already the id of provider "openai"`)
	})

	t.Run("an alias must not be another user provider id", func(t *testing.T) {
		loadYAML(t, `
providers:
  command-code:
    type: openai
    aliases: [opencode]
  opencode:
    type: openai
`)
		_, err := ReadProviders()
		assert.ErrMsg(t, err, `providers.command-code.aliases: alias "opencode" is already the id of provider "opencode"`)
	})

	t.Run("two providers may not share an alias", func(t *testing.T) {
		loadYAML(t, `
providers:
  command-code:
    type: openai
    aliases: [cc]
  other-gw:
    type: openai
    aliases: [cc]
`)
		_, err := ReadProviders()
		// The id order is sorted, so command-code is the first owner.
		assert.ErrMsg(t, err, `providers.other-gw.aliases: alias "cc" is already an alias of provider "command-code"`)
	})

	t.Run("an alias must not contain a slash", func(t *testing.T) {
		loadYAML(t, `
providers:
  command-code:
    type: openai
    aliases: ["cc/model"]
`)
		_, err := ReadProviders()
		assert.ErrMsg(t, err, `providers.command-code.aliases: alias "cc/model" must not contain "/" (a reference splits at the first "/")`)
	})
}

// TestResolveModelAlias covers the one place that turns an alias into the
// provider: ResolveModel.
func TestResolveModelAlias(t *testing.T) {
	const doc = `
model: command-code/main
providers:
  command-code:
    type: openai
    base_url: https://cc.example/v1
    aliases: [cmdc, cc]
    models:
      main: {}
      deepseek-v4.1-flash: {}
      deepseek-v4.1-flash-fast: {}
`
	providers := func(t *testing.T) map[string]ProviderConfig {
		t.Helper()
		loadYAML(t, doc)
		ps, err := ReadProviders()
		assert.Require(t, assert.NoErr(t, err))
		return ps
	}

	t.Run("an alias prefix resolves to its provider", func(t *testing.T) {
		ps := providers(t)
		spec, err := ResolveModel("cmdc/deepseek-v4.1-flash", ps, "")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "command-code", spec.Provider.ID)
		assert.Eq(t, "command-code/deepseek-v4.1-flash", spec.Ref()) // the official id, never the alias
		assert.Eq(t, "https://cc.example/v1", spec.Provider.BaseURL)
	})

	t.Run("the official id still resolves the same model", func(t *testing.T) {
		ps := providers(t)
		spec, err := ResolveModel("command-code/deepseek-v4.1-flash", ps, "")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "command-code/deepseek-v4.1-flash", spec.Ref())
	})

	t.Run("an unknown prefix stays one model id of the default provider", func(t *testing.T) {
		ps := providers(t)
		spec, err := ResolveModel("meta/llama-3", ps, "command-code")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "command-code", spec.Provider.ID)
		assert.Eq(t, "command-code/meta/llama-3", spec.Ref())
	})

	t.Run("an alias keeps the loose model match inside its provider", func(t *testing.T) {
		ps := providers(t)
		spec, err := ResolveModel("cmdc/flash", ps, "")
		assert.Require(t, assert.Err(t, err)) // several listed models contain "flash"
		assert.StrContains(t, err.Error(), "command-code/deepseek-v4.1-flash")
		assert.StrContains(t, err.Error(), "command-code/deepseek-v4.1-flash-fast")

		spec, err = ResolveModel("cmdc/DeepSeek-V4.1-Flash", ps, "")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "command-code/deepseek-v4.1-flash", spec.Ref())
	})
}

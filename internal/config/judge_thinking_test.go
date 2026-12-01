package axconfig

import (
	"os"
	"path/filepath"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

// loadJudgeConfig loads a config file body under a temp SUGA_HOME.
func loadJudgeConfig(t *testing.T, body string) {
	t.Helper()
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	root := t.TempDir()
	t.Setenv("SUGA_HOME", root)
	t.Setenv("SUGA_CONFIG", "")
	t.Setenv("SUGA_MODEL", "")
	t.Chdir(t.TempDir())
	assert.Require(t, assert.NoErr(t, os.WriteFile(filepath.Join(root, "config.yaml"), []byte(body), 0o600)))
	assert.Require(t, assert.NoErr(t, Load()))
}

func TestJudgeThinkingSetting(t *testing.T) {
	t.Run("unset is empty", func(t *testing.T) {
		loadJudgeConfig(t, "model: openai/m\n")
		s, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "", s.JudgeThinking)
	})
	t.Run("read and normalized", func(t *testing.T) {
		loadJudgeConfig(t, "model: openai/m\nmodels:\n  judge_thinking: \" OFF \"\n")
		s, err := ReadModelSettings("")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "off", s.JudgeThinking)
	})
	t.Run("invalid value is rejected", func(t *testing.T) {
		loadJudgeConfig(t, "model: openai/m\nmodels:\n  judge_thinking: bogus\n")
		_, err := ReadModelSettings("")
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "models.judge_thinking: unknown thinking level")
	})
	t.Run("effective value", func(t *testing.T) {
		loadJudgeConfig(t, "model: openai/m\nmodels:\n  judge_thinking: low\n")
		v, ok, err := effectiveConfigValue("models.judge_thinking")
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, ok)
		assert.Eq(t, "low", v)
	})
	t.Run("protected and writable", func(t *testing.T) {
		d, err := MatchConfigKey("models.judge_thinking")
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, d.Writable)
		assert.True(t, d.Protected)
		assert.Eq(t, ConfigTypeEnum, d.Type)
		assert.False(t, isModelSelectionKey("models.judge_thinking"))
	})
}

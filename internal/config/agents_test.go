package axconfig

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

func TestReadAgentSettings(t *testing.T) {
	load := func(t *testing.T, body string) {
		t.Helper()
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
		root := t.TempDir()
		t.Setenv("SUGA_HOME", root)
		t.Setenv("SUGA_CONFIG", "")
		t.Chdir(t.TempDir())
		assert.NoErr(t, os.WriteFile(filepath.Join(root, "config.yaml"), []byte(body), 0600))
		assert.NoErr(t, Load())
	}
	t.Run("defaults", func(t *testing.T) {
		load(t, "model: openai/m\n")
		got, err := ReadAgentSettings()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, DefaultAgentSettings, got)
	})
	t.Run("set", func(t *testing.T) {
		load(t, "agents:\n  enabled: false\n  worker: false\n  model: openai/small\n  max_steps: 12\n  max_tokens: 1000\n  timeout: 90s\n")
		got, err := ReadAgentSettings()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, AgentSettings{Enabled: false, Worker: false, Model: "openai/small", MaxSteps: 12, MaxTokens: 1000, Timeout: 90 * time.Second}, got)
	})
	t.Run("errors", func(t *testing.T) {
		for body, msg := range map[string]string{
			"agents:\n  enabled: maybe\n":   "agents.enabled must be true or false",
			"agents:\n  worker: maybe\n":    "agents.worker must be true or false",
			"agents:\n  max_steps: 0\n":     "agents.max_steps must be a whole number >= 1",
			"agents:\n  max_tokens: lots\n": "agents.max_tokens must be a whole number >= 1",
			"agents:\n  timeout: 0\n":       "agents.timeout",
		} {
			load(t, body)
			_, err := ReadAgentSettings()
			assert.ErrMsgContains(t, err, msg)
		}
	})
}

func TestReadNudgeSetting(t *testing.T) {
	reset := func(t *testing.T) {
		t.Helper()
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
	}
	t.Run("default on", func(t *testing.T) {
		reset(t)
		on, err := ReadNudgeSetting()
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, on)
	})
	t.Run("values", func(t *testing.T) {
		for raw, want := range map[string]bool{"on": true, "true": true, "off": false, "false": false, " OFF ": false} {
			reset(t)
			assert.NoErr(t, gkconfig.Set("agents.nudge", raw))
			on, err := ReadNudgeSetting()
			assert.Require(t, assert.NoErr(t, err))
			assert.Eq(t, want, on)
		}
	})
	t.Run("invalid value", func(t *testing.T) {
		reset(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge", "sometimes"))
		_, err := ReadNudgeSetting()
		assert.ErrMsgContains(t, err, "agents.nudge must be on or off")
	})
}

func TestReadNudgeChatSetting(t *testing.T) {
	reset := func(t *testing.T) {
		t.Helper()
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
	}
	t.Run("default hint", func(t *testing.T) {
		reset(t)
		mode, err := ReadNudgeChatSetting()
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "hint", mode)
	})
	t.Run("values", func(t *testing.T) {
		for raw, want := range map[string]string{"hint": "hint", "auto": "auto", " AUTO ": "auto"} {
			reset(t)
			assert.NoErr(t, gkconfig.Set("agents.nudge_chat", raw))
			mode, err := ReadNudgeChatSetting()
			assert.Require(t, assert.NoErr(t, err))
			assert.Eq(t, want, mode)
		}
	})
	t.Run("invalid value falls back to hint with an error", func(t *testing.T) {
		reset(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge_chat", "off"))
		mode, err := ReadNudgeChatSetting()
		assert.ErrMsgContains(t, err, "agents.nudge_chat must be hint or auto")
		assert.Eq(t, "hint", mode)
	})
	t.Run("config set validates before writing", func(t *testing.T) {
		loadYAML(t, "agents:\n  nudge_chat: bad\n")
		assert.ErrMsgContains(t, ValidateConfigKey("agents.nudge_chat"), "must be hint or auto")
		loadYAML(t, "agents:\n  nudge_chat: auto\n")
		assert.NoErr(t, ValidateConfigKey("agents.nudge_chat"))
	})
}

func TestReadNudgeJudgeSetting(t *testing.T) {
	reset := func(t *testing.T) {
		t.Helper()
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
	}
	t.Run("default on", func(t *testing.T) {
		reset(t)
		on, err := ReadNudgeJudgeSetting()
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, on)
	})
	t.Run("values", func(t *testing.T) {
		for raw, want := range map[string]bool{"on": true, "true": true, "off": false, "false": false, " OFF ": false} {
			reset(t)
			assert.NoErr(t, gkconfig.Set("agents.nudge_judge", raw))
			on, err := ReadNudgeJudgeSetting()
			assert.Require(t, assert.NoErr(t, err))
			assert.Eq(t, want, on)
		}
	})
	t.Run("invalid value", func(t *testing.T) {
		reset(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge_judge", "sometimes"))
		_, err := ReadNudgeJudgeSetting()
		assert.ErrMsgContains(t, err, "agents.nudge_judge must be on or off")
	})
	t.Run("config set validates before writing", func(t *testing.T) {
		loadYAML(t, "agents:\n  nudge_judge: bad\n")
		assert.ErrMsgContains(t, ValidateConfigKey("agents.nudge_judge"), "must be on or off")
		loadYAML(t, "agents:\n  nudge_judge: off\n")
		assert.NoErr(t, ValidateConfigKey("agents.nudge_judge"))
	})
}

// TestValidateConfigKeyAgentsNudge: `config set agents.nudge` is validated
// before it is written, like agents.nudge_chat and agents.nudge_judge.
func TestValidateConfigKeyAgentsNudge(t *testing.T) {
	t.Run("invalid value is refused", func(t *testing.T) {
		loadYAML(t, "agents:\n  nudge: maybe\n")
		assert.ErrMsgContains(t, ValidateConfigKey("agents.nudge"), "agents.nudge must be on or off")
	})
	t.Run("valid values pass", func(t *testing.T) {
		for _, raw := range []string{"on", "off", "true", "false"} {
			loadYAML(t, "agents:\n  nudge: "+raw+"\n")
			assert.NoErr(t, ValidateConfigKey("agents.nudge"), raw)
		}
	})
}

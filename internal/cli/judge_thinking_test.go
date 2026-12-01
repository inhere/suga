package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestConfigSetJudgeThinking goes through the real command dispatch: a bad
// level is refused, a valid one is written (protected keys are writable by a
// human outside a session).
func TestConfigSetJudgeThinking(t *testing.T) {
	t.Run("bogus is refused", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		before := readConfigFile(t, home+"/config.yaml")
		err := runConfigProtected(t, strings.NewReader(""), "config", "set", "models.judge_thinking", "bogus")
		assert.Require(t, assert.Err(t, err))
		assert.StrContains(t, err.Error(), "models.judge_thinking")
		assert.Eq(t, before, readConfigFile(t, home+"/config.yaml"))
	})
	t.Run("off is written", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		assert.Require(t, assert.NoErr(t, runConfigProtected(t, strings.NewReader(""), "config", "set", "models.judge_thinking", "off")))
		body := readConfigFile(t, home+"/config.yaml")
		assert.StrContains(t, body, "judge_thinking:")
		assert.StrContains(t, body, "off")
	})
}

// TestStallRequest: an injected run's judge request is the session's latest
// typed request, any other run's is its prompt.
func TestStallRequest(t *testing.T) {
	typed := func(_ context.Context, sid string) string { return "typed in " + sid }
	t.Run("injected takes the typed request", func(t *testing.T) {
		got := stallRequest(context.Background(), personalOptions{Prompt: "[hook reply]", Injected: true}, typed, "s1")
		assert.Eq(t, "typed in s1", got)
	})
	t.Run("not injected keeps the prompt", func(t *testing.T) {
		got := stallRequest(context.Background(), personalOptions{Prompt: "do it"}, typed, "s1")
		assert.Eq(t, "do it", got)
	})
}

package extproc

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestStripCredentials(t *testing.T) {
	parent := []string{
		"PATH=/bin", "GOFER_URL=http://x", "GOFER_TOKEN=t", "GOFER_JOB_ID=1",
		"ANTHROPIC_API_KEY=a", "openai_api_key=o", "DEEPSEEK_API_KEY=d",
		"FOO_AUTH_TOKEN=x", "CUSTOM_API_KEY=y", "API_KEY_HINT=keep", "=C:=C:\\x",
	}
	t.Run("strips credentials and keeps the rest", func(t *testing.T) {
		env := StripCredentials(parent, nil)
		assert.Eq(t, []string{"PATH=/bin", "GOFER_URL=http://x", "GOFER_TOKEN=t", "GOFER_JOB_ID=1", "API_KEY_HINT=keep", "=C:=C:\\x"}, env)
	})
	t.Run("configured env wins and may carry credentials", func(t *testing.T) {
		env := StripCredentials(parent, []string{"OPENAI_API_KEY=explicit", "PATH=/custom"})
		assert.Eq(t, "OPENAI_API_KEY=explicit", env[len(env)-2])
		assert.Eq(t, "PATH=/custom", env[len(env)-1])
		assert.NotContains(t, env, "ANTHROPIC_API_KEY=a")
	})
}

// TestEnvHelpers pins the env list helpers shared by hooks and shell_exec:
// names are compared without case and an inherited entry is dropped before it
// is overridden.
func TestEnvHelpers(t *testing.T) {
	env := []string{"PATH=/bin", "SUGA_SESSION_ID=parent", "suga_home=/h", "SUGA_HOME=/h2", "GOFER_SESSION_ID=g"}
	extra := []string{"SUGA_SESSION_ID=sess-1", "SUGA_TURN_ID=turn-1"}

	t.Run("DropEnv drops names without case", func(t *testing.T) {
		assert.Eq(t, []string{"PATH=/bin", "GOFER_SESSION_ID=g"}, DropEnv(env, []string{"SUGA_SESSION_ID", "SUGA_HOME"}))
	})
	t.Run("OverrideEnv replaces inherited entries and appends new ones", func(t *testing.T) {
		assert.Eq(t, []string{"PATH=/bin", "suga_home=/h", "SUGA_HOME=/h2", "GOFER_SESSION_ID=g", "SUGA_SESSION_ID=sess-1", "SUGA_TURN_ID=turn-1"}, OverrideEnv(env, extra))
		assert.Eq(t, env, OverrideEnv(env, nil))
	})
	t.Run("EnvHas checks names without case", func(t *testing.T) {
		assert.True(t, EnvHas(extra, "suga_session_id"))
		assert.False(t, EnvHas(extra, "SUGA_SESSION_NAME"))
		assert.False(t, EnvHas(nil, "SUGA_SESSION_ID"))
	})
}

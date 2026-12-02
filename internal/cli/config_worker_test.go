package cli

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestConfigSetAgentsWorker drives `suga config set agents.worker false`
// through the real root dispatch (GR110), the way the task's verification asks
// for it. agents.worker is a writable protected key (design 2026-12-02 D1): it
// decides whether the agent tool may start a write-capable worker sub-agent, so
// only a human at a terminal outside suga can change it - a suga session (the
// model, through a shell tool) cannot lift that limit on itself.
func TestConfigSetAgentsWorker(t *testing.T) {
	// configGet runs `config get <key>` and returns its stdout.
	configGet := func(t *testing.T, key string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		err := newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs([]string{"config", "get", key})
		assert.Require(t, assert.NoErr(t, err))
		return stdout.String()
	}

	t.Run("the effective default is true", func(t *testing.T) {
		setupConfigCLI(t, "model: openai/config\n")
		assert.StrContains(t, configGet(t, "agents.worker"), "agents.worker = true")
	})

	t.Run("a terminal outside a session sets and unsets it", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		configPath := filepath.Join(home, "config.yaml")

		assert.NoErr(t, runConfigProtected(t, strings.NewReader(""), "config", "set", "agents.worker", "false"))
		assert.StrContains(t, readConfigFile(t, configPath), "worker: false")
		// The reader reports the written value, not the default.
		assert.StrContains(t, configGet(t, "agents.worker"), "agents.worker = false")

		assert.NoErr(t, runConfigProtected(t, strings.NewReader(""), "config", "unset", "agents.worker"))
		assert.NotContains(t, readConfigFile(t, configPath), "worker:")
		assert.StrContains(t, configGet(t, "agents.worker"), "agents.worker = true")
	})

	t.Run("a suga session is refused and nothing is written", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		t.Setenv("SUGA_SESSION_ID", "session-1")
		configPath := filepath.Join(home, "config.yaml")
		before := readConfigFile(t, configPath)

		// Turning it off is refused like turning it on: the gate is the key, not
		// the direction of the write.
		err := runConfigProtected(t, strings.NewReader(""), "config", "set", "agents.worker", "false")
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 2, ExitCode(err))
		assert.StrContains(t, err.Error(), "agents.worker")
		assert.StrContains(t, err.Error(), "config.yaml")
		assert.Eq(t, before, readConfigFile(t, configPath))
	})

	t.Run("a piped stdin outside a session is refused", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		configStdinIsTerminal = func(io.Reader) bool { return false }
		configPath := filepath.Join(home, "config.yaml")
		before := readConfigFile(t, configPath)

		err := runConfigProtected(t, strings.NewReader(""), "config", "set", "agents.worker", "false")
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 2, ExitCode(err))
		assert.StrContains(t, err.Error(), "agents.worker")
		assert.Eq(t, before, readConfigFile(t, configPath))
	})

	t.Run("an invalid value is an input error without writes", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		configPath := filepath.Join(home, "config.yaml")
		before := readConfigFile(t, configPath)

		err := runConfigProtected(t, strings.NewReader(""), "config", "set", "agents.worker", "maybe")
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 2, ExitCode(err))
		assert.StrContains(t, err.Error(), "agents.worker")
		assert.Eq(t, before, readConfigFile(t, configPath))
	})
}

package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func configRun(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs(args)
	return stdout.String(), err
}

func configListOut(t *testing.T) string {
	t.Helper()
	out, err := configRun(t, "config", "list")
	assert.Require(t, assert.NoErr(t, err))
	return out
}

func TestConfigListCompact(t *testing.T) {
	t.Run("header names the config file", func(t *testing.T) {
		home := setupConfigCLI(t, "model: openai/config\n")
		t.Setenv("SUGA_LANGUAGE", "en")
		out := configListOut(t)
		first := strings.SplitN(out, "\n", 2)[0]
		assert.Eq(t, "# config file: "+filepath.Join(home, "config.yaml"), first)
	})

	t.Run("one line per key with the source at the end", func(t *testing.T) {
		setupConfigCLI(t, "model: openai/config\nlanguage: en\n")
		t.Setenv("SUGA_LANGUAGE", "")
		t.Setenv("SUGA_MODEL", "")
		out := configListOut(t)
		assert.StrContains(t, out, "  model = openai/config  (config)\n")
		assert.StrContains(t, out, "  agents.enabled = true  (default)\n")
		assert.StrNotContains(t, out, "source = ")
		t.Setenv("SUGA_MODEL", "deepseek/env")
		out = configListOut(t)
		assert.StrContains(t, out, "  model = deepseek/env  (env:SUGA_MODEL)\n")
	})

	t.Run("an unknown key is flagged but free-form maps are not", func(t *testing.T) {
		setupConfigCLI(t, "model: openai/config\nbogus_key: 1\nproviders:\n  openai:\n    headers:\n      X-Foo: bar\nchat:\n  colors:\n    user: red\n")
		t.Setenv("SUGA_LANGUAGE", "en")
		out := configListOut(t)
		assert.StrContains(t, out, "! bogus_key = unknown key")
		assert.StrNotContains(t, out, "X-Foo")
		assert.StrNotContains(t, out, "! chat.colors")
		assert.StrContains(t, out, "# problems: 1")
	})

	t.Run("a failing value does not abort the list", func(t *testing.T) {
		setupConfigCLI(t, "model: openai/config\nagents:\n  timeout: soon\n")
		t.Setenv("SUGA_LANGUAGE", "en")
		out, err := configRun(t, "config", "list")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, out, "! agents.enabled = error:")
		assert.StrContains(t, out, "soon")
		assert.StrContains(t, out, "! agents.timeout = same error as agents.enabled")
		// One bad value is one problem, however many keys share its reader.
		assert.Eq(t, 1, len(regexp.MustCompile(`(?m)^# problems: 1 \(\d+ keys affected\)$`).FindAllString(out, -1)))
		assert.StrContains(t, out, "  transcripts = true  (default)")
	})

	t.Run("no ANSI codes and no summary when clean", func(t *testing.T) {
		setupConfigCLI(t, "model: openai/config\n")
		t.Setenv("SUGA_LANGUAGE", "en")
		out := configListOut(t)
		assert.False(t, regexp.MustCompile("\x1b\\[").MatchString(out))
		assert.StrNotContains(t, out, "# problems")
	})
}

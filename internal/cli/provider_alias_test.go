package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
)

// TestModelsCommandShowsOfficialIDForAlias: the alias may also be written in
// the configuration itself, and the offline catalog still shows the official
// provider id (the alias never reaches the output).
func TestModelsCommandShowsOfficialIDForAlias(t *testing.T) {
	setupConfigCLI(t, `
model: cmdc/main
providers:
  command-code:
    type: openai
    base_url: http://127.0.0.1:1/v1
    aliases: cmdc
    models:
      main: {}
`)
	var stdout, stderr bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(""), &stdout, &stderr).RunWithArgs([]string{"models"})
	assert.NoErr(t, err)
	assert.StrContains(t, stdout.String(), "* command-code/main")
	assert.NotContains(t, stdout.String(), "cmdc")
	assert.Eq(t, "", stderr.String())
}

// TestRunResolvesProviderAlias drives the real run command with a model
// reference that uses a provider alias: the request must reach the provider
// declaring the alias, and everything recorded (session meta) must carry the
// official provider id instead of the alias.
func TestRunResolvesProviderAlias(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SUGA_HOME", "") // fall back to HOME/.suga despite the TestMain default
	workspace := t.TempDir()
	t.Chdir(workspace)
	_ = gkconfig.Set("workspace", workspace)
	_ = gkconfig.Set("model", "command-code/main")

	var requestedModel string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		requestedModel = body.Model
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"alias-reply"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(server.Close)
	// command-code is a custom provider: no preset, so it needs type and base_url.
	assert.NoErr(t, gkconfig.Set("providers", map[string]any{"command-code": map[string]any{
		"type": "openai", "api_key": "local-test-key", "base_url": server.URL,
		"aliases": []string{"cmdc"},
		"models":  map[string]any{"main": map[string]any{"model_id": "upstream-main"}},
	}}))

	var stdout, stderr bytes.Buffer
	err := RunPersonalCLI(context.Background(), "run", []string{
		"--prompt", "hi", "--read-only", "--output-format", "stream-json",
		"--model", "cmdc/main", "--session-id", "alias-test-session",
	}, strings.NewReader(""), &stdout, &stderr)
	assert.Require(t, assert.NoErr(t, err))
	assert.StrContains(t, stdout.String(), `"result":"alias-reply"`)
	assert.Eq(t, "upstream-main", requestedModel) // the provider's own model_id

	repo, err := store.Open(filepath.Join(home, ".suga", "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	defer repo.Close()
	stored, err := repo.GetSession(context.Background(), "alias-test-session")
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "command-code", stored.Meta["provider"]) // the official id, never "cmdc"
	assert.Eq(t, "main", stored.Meta["model"])
}

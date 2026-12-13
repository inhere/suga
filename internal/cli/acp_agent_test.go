package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

// recordedACPRequest is one model request the fake provider received: the model
// and the tool names of the turn's tool table.
type recordedACPRequest struct {
	Model string
	Tools []string
}

// recordingProvider answers every request with a fixed text and keeps what the
// requests carried, so a test can assert the narrowing a runtime applied.
type recordingProvider struct {
	mu       sync.Mutex
	requests []recordedACPRequest
	server   *httptest.Server
}

func newRecordingProvider(t *testing.T) *recordingProvider {
	t.Helper()
	p := &recordingProvider{}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		record := recordedACPRequest{Model: body.Model}
		for _, tool := range body.Tools {
			record.Tools = append(record.Tools, tool.Function.Name)
		}
		p.mu.Lock()
		p.requests = append(p.requests, record)
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`)
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *recordingProvider) url() string { return p.server.URL }

// last is the request of the latest turn.
func (p *recordingProvider) last() recordedACPRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.requests) == 0 {
		return recordedACPRequest{}
	}
	return p.requests[len(p.requests)-1]
}

// writeAgentDef writes one project definition of the workspace.
func writeAgentDef(t *testing.T, workspace, name, body string) {
	t.Helper()
	dir := filepath.Join(workspace, ".suga", "agents")
	assert.NoErr(t, os.MkdirAll(dir, 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644))
}

// acpSelectOption is one config option request of an ACP client.
func acpSelectOption(sessionID acp.SessionId, configID, value string) acp.SetSessionConfigOptionRequest {
	return acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: sessionID, ConfigId: acp.SessionConfigId(configID), Value: acp.SessionConfigValueId(value),
	}}
}

// acpConfigValue is the current value of one select of an option list.
func acpConfigValue(options []acp.SessionConfigOption, id string) string {
	for _, option := range options {
		if option.Select != nil && string(option.Select.Id) == id {
			return string(option.Select.CurrentValue)
		}
	}
	return ""
}

// acpConfigValues are the values one select of an option list offers.
func acpConfigValues(options []acp.SessionConfigOption, id string) []string {
	for _, option := range options {
		if option.Select == nil || string(option.Select.Id) != id || option.Select.Options.Ungrouped == nil {
			continue
		}
		values := make([]string, 0, len(*option.Select.Options.Ungrouped))
		for _, value := range *option.Select.Options.Ungrouped {
			values = append(values, string(value.Value))
		}
		return values
	}
	return nil
}

func TestAppACPAgentConfigOptionNarrowsTheSession(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", shortTestHome(t))
	t.Setenv("SUGA_MODEL", "")
	provider := newRecordingProvider(t)
	setAgentTestModels(t, provider.url())
	assert.NoErr(t, gkconfig.Set("model", "openai/base-model"))
	cwd := t.TempDir()
	writeAgentDef(t, cwd, "coder", "---\nname: coder\ndescription: narrow writer\nmodel: openai/agent-model\ntools: [file_read]\n---\nWrite code carefully.\n")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, _ := connectAppACP(t)
	_, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	assert.NoErr(t, err)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.NoErr(t, err)
	// The definition of the workspace is offered with its source.
	assert.Eq(t, []string{"architect", "coder", "reviewer", "supervisor"}, acpConfigValues(created.ConfigOptions, "agent"))

	// Without a definition the session keeps the base model and the write tools.
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
	plain := provider.last()
	assert.Eq(t, "base-model", plain.Model)
	assert.True(t, containsTool(plain.Tools, "file_write"), "tools: %v", plain.Tools)

	other, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.NoErr(t, err)
	selected, err := conn.SetSessionConfigOption(ctx, acpSelectOption(other.SessionId, "agent", "coder"))
	assert.NoErr(t, err)
	assert.Eq(t, "coder", acpConfigValue(selected.ConfigOptions, "agent"))
	// The definition's model is the session's until the client picks another.
	assert.Eq(t, "openai/agent-model", acpConfigValue(selected.ConfigOptions, "model"))

	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: other.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
	narrowed := provider.last()
	assert.Eq(t, "agent-model", narrowed.Model)
	assert.True(t, containsTool(narrowed.Tools, "file_read"), "tools: %v", narrowed.Tools)
	assert.False(t, containsTool(narrowed.Tools, "file_write"), "tools: %v", narrowed.Tools)

	// The client's model select beats the definition's model.
	_, err = conn.SetSessionConfigOption(ctx, acpSelectOption(other.SessionId, "model", "openai/client-model"))
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: other.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
	assert.Eq(t, "client-model", provider.last().Model)

	// The agent is fixed once a prompt ran.
	_, err = conn.SetSessionConfigOption(ctx, acpSelectOption(other.SessionId, "agent", "coder"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "first prompt"), err.Error())
}

// setAgentTestModels points the preset openai provider at baseURL and declares
// the three models the agent tests pick between (a model switch only accepts a
// configured one).
func setAgentTestModels(t *testing.T, baseURL string) {
	t.Helper()
	models := map[string]any{}
	for _, name := range []string{"base-model", "agent-model", "client-model"} {
		models[name] = map[string]any{}
	}
	assert.NoErr(t, gkconfig.Set("providers", map[string]any{"openai": map[string]any{
		"type": "openai", "api_key": "local-test-key", "base_url": baseURL, "models": models,
	}}))
}

func containsTool(tools []string, name string) bool {
	for _, tool := range tools {
		if tool == name {
			return true
		}
	}
	return false
}

func TestAppACPAgentReadOnlyPinsTheSession(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", shortTestHome(t))
	t.Setenv("SUGA_MODEL", "")
	provider := newRecordingProvider(t)
	setAgentTestModels(t, provider.url())
	assert.NoErr(t, gkconfig.Set("model", "openai/base-model"))
	cwd := t.TempDir()
	writeAgentDef(t, cwd, "reviewer", "---\nname: reviewer\ndescription: read only reviewer\nread_only: true\n---\nReview carefully.\n")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, _ := connectAppACP(t)
	_, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	assert.NoErr(t, err)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.NoErr(t, err)
	selected, err := conn.SetSessionConfigOption(ctx, acpSelectOption(created.SessionId, "agent", "reviewer"))
	assert.NoErr(t, err)
	assert.Eq(t, "read_only", acpConfigValue(selected.ConfigOptions, "mode"))
	assert.Eq(t, []string{"read_only"}, acpConfigValues(selected.ConfigOptions, "mode"))

	// Both paths back to the default mode are refused.
	_, err = conn.SetSessionConfigOption(ctx, acpSelectOption(created.SessionId, "mode", "default"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "read_only"), err.Error())
	_, err = conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: created.SessionId, ModeId: "default"})
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "read_only"), err.Error())

	// The turn runs without the write tools.
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
	assert.NoErr(t, err)
	assert.False(t, containsTool(provider.last().Tools, "file_write"), "tools: %v", provider.last().Tools)

	// A new connection restores the definition and the read-only mode.
	resumed, err := conn.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
	assert.NoErr(t, err)
	assert.Eq(t, "read_only", string(resumed.Modes.CurrentModeId))
	assert.Eq(t, "reviewer", acpConfigValue(resumed.ConfigOptions, "agent"))
	_, err = conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: created.SessionId, ModeId: "default"})
	assert.Require(t, assert.Err(t, err))
}

func TestAppACPAgentUnknownNameIsRefused(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", shortTestHome(t))
	t.Setenv("SUGA_MODEL", "")
	setTestProvider(t, "http://127.0.0.1:1")
	assert.NoErr(t, gkconfig.Set("model", "openai/base-model"))
	cwd := t.TempDir()
	writeAgentDef(t, cwd, "reviewer", "---\nname: reviewer\nread_only: true\n---\nReview.\n")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, _ := connectAppACP(t)
	_, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	assert.NoErr(t, err)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.NoErr(t, err)
	_, err = conn.SetSessionConfigOption(ctx, acpSelectOption(created.SessionId, "agent", "nope"))
	assert.Require(t, assert.Err(t, err))
	assert.True(t, strings.Contains(err.Error(), "nope"), err.Error())
}

// A session without a definition keeps the model the client picked for every
// later turn, and a new server (session/load, session/resume) restores it.
func TestAppACPClientModelSurvivesTurnsAndRestarts(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", shortTestHome(t))
	t.Setenv("SUGA_MODEL", "")
	provider := newRecordingProvider(t)
	setAgentTestModels(t, provider.url())
	assert.NoErr(t, gkconfig.Set("model", "openai/base-model"))
	cwd := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	prompt := func(conn *acp.ClientSideConnection, id acp.SessionId) string {
		t.Helper()
		_, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: id, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
		assert.NoErr(t, err)
		return provider.last().Model
	}

	conn, _ := connectAppACP(t)
	_, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	assert.NoErr(t, err)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	_, err = conn.SetSessionConfigOption(ctx, acpSelectOption(created.SessionId, "model", "openai/client-model"))
	assert.NoErr(t, err)

	t.Run("the pick holds for every later turn", func(t *testing.T) {
		assert.Eq(t, "client-model", prompt(conn, created.SessionId))
		assert.Eq(t, "client-model", prompt(conn, created.SessionId))
	})
	t.Run("session/load in a new server uses the session's model", func(t *testing.T) {
		// A server holds its session until it is closed: the first lets go before a
		// new one stands in for a restart.
		_, err := conn.CloseSession(ctx, acp.CloseSessionRequest{SessionId: created.SessionId})
		assert.Require(t, assert.NoErr(t, err))
		next, _ := connectAppACP(t)
		loaded, err := next.LoadSession(ctx, acp.LoadSessionRequest{SessionId: created.SessionId, Cwd: cwd, McpServers: []acp.McpServer{}})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "openai/client-model", acpConfigValue(loaded.ConfigOptions, "model"))
		assert.Eq(t, "client-model", prompt(next, created.SessionId))
		_, err = next.CloseSession(ctx, acp.CloseSessionRequest{SessionId: created.SessionId})
		assert.NoErr(t, err)
	})
	t.Run("session/resume in a new server uses the session's model", func(t *testing.T) {
		next, _ := connectAppACP(t)
		resumed, err := next.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: created.SessionId, Cwd: cwd})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, "openai/client-model", acpConfigValue(resumed.ConfigOptions, "model"))
		assert.Eq(t, "client-model", prompt(next, created.SessionId))
	})
}

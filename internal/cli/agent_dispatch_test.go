package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

// dispatchRequest is one model request the fake provider received, reduced to
// what the dispatch tests assert: the model and the agent tool's schema.
type dispatchRequest struct {
	Model string
	// AgentSchema is function.parameters of the tool named "agent"; nil when the
	// request did not offer that tool at all.
	AgentSchema map[string]any
}

// agentEnum is the enum of the agent parameter (nil = the tool has no agent
// parameter, i.e. the session offered no definition).
func (r dispatchRequest) agentEnum() []any {
	if r.AgentSchema == nil {
		return nil
	}
	props, _ := r.AgentSchema["properties"].(map[string]any)
	agent, _ := props["agent"].(map[string]any)
	if agent == nil {
		return nil
	}
	enum, _ := agent["enum"].([]any)
	return enum
}

// agentDescription is the agent parameter's description: the name: description
// lines the model reads.
func (r dispatchRequest) agentDescription() string {
	if r.AgentSchema == nil {
		return ""
	}
	props, _ := r.AgentSchema["properties"].(map[string]any)
	agent, _ := props["agent"].(map[string]any)
	desc, _ := agent["description"].(string)
	return desc
}

// dispatchProvider answers every request with a plain answer and keeps what the
// requests carried, so a test can assert the tool schema a session offered.
type dispatchProvider struct {
	mu       sync.Mutex
	requests []dispatchRequest
	server   *httptest.Server
}

func newDispatchProvider(t *testing.T) *dispatchProvider {
	t.Helper()
	p := &dispatchProvider{}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
			Tools []struct {
				Function struct {
					Name       string         `json:"name"`
					Parameters map[string]any `json:"parameters"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		record := dispatchRequest{Model: body.Model}
		for _, tool := range body.Tools {
			if tool.Function.Name == "agent" {
				record.AgentSchema = tool.Function.Parameters
			}
		}
		p.mu.Lock()
		p.requests = append(p.requests, record)
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`)
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *dispatchProvider) url() string { return p.server.URL }

// last is the request of the latest turn.
func (p *dispatchProvider) last() dispatchRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.requests) == 0 {
		return dispatchRequest{}
	}
	return p.requests[len(p.requests)-1]
}

// writeUserAgentFile writes $SUGA_HOME/agents/<name>.md, a user definition.
func writeUserAgentFile(t *testing.T, name, body string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("SUGA_HOME"), "agents")
	assert.NoErr(t, os.MkdirAll(dir, 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644))
}

// TestAgentListDispatch covers the reason column of `agent ls`: the same rule the
// runtime applies, under the default configuration (design 方案 5).
func TestAgentListDispatch(t *testing.T) {
	ws := setupAddDirsRun(t)
	setTestProvider(t, "http://127.0.0.1:1")
	writeAgentFile(t, ws, "reader", "---\nname: reader\ndescription: reads only\ntools: [file_read, file_grep]\nread_only: true\n---\nx\n")
	writeAgentFile(t, ws, "far", "---\nname: far\nmodel: openai/not-listed\n---\nx\n")
	writeAgentFile(t, ws, "typo", "---\nname: typo\ntools: [file_reed]\n---\nx\n")
	writeAgentFile(t, ws, "nowhere", "---\nname: nowhere\ntools: [memory]\n---\nx\n")

	listing := func(t *testing.T) agentListing {
		t.Helper()
		out, err := runCLI(t, context.Background(), "agent", "ls", "--json")
		assert.Require(t, assert.NoErr(t, err))
		var l agentListing
		assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(out), &l)))
		return l
	}
	rows := func(t *testing.T) map[string]agentRow {
		t.Helper()
		l := listing(t)
		byName := make(map[string]agentRow, len(l.Agents))
		for _, row := range l.Agents {
			byName[row.Name] = row
		}
		assert.Len(t, byName, 8) // 4 here + the 4 built-in ones
		return byName
	}

	t.Run("a usable definition is dispatchable", func(t *testing.T) {
		// No model, tools inside explore's cap: the JSON leaves dispatch_error
		// empty (the field is omitted) for it.
		assert.Eq(t, "", rows(t)["reader"].DispatchError)
	})
	t.Run("a model outside the switchable set", func(t *testing.T) {
		row := rows(t)["far"]
		assert.StrContains(t, row.DispatchError, "switchable model set")
		assert.Eq(t, "", row.Error) // the check passes: only dispatch is blocked
	})
	t.Run("a failed check is the dispatch error too", func(t *testing.T) {
		row := rows(t)["typo"]
		assert.StrContains(t, row.Error, "unknown tool file_reed")
		assert.Eq(t, row.Error, row.DispatchError)
	})
	t.Run("tools no sub-agent type offers", func(t *testing.T) {
		row := rows(t)["nowhere"]
		assert.Eq(t, "", row.Error)
		assert.StrContains(t, row.DispatchError, "nothing")
	})
	t.Run("text has a dispatch column", func(t *testing.T) {
		out, err := runCLI(t, context.Background(), "agent", "ls")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "dispatchable")
		assert.StrContains(t, out, "not dispatchable: ")
		assert.StrContains(t, out, "switchable model set")
	})
}

// TestRunAgentDispatch covers the chat/run side of design 方案 4 through the real
// command tree: with no --agent the agent tool still offers the workspace's
// definitions, --agent X does not restrict the dispatch list to X (Q2), and
// --no-project-rules drops the project definitions.
func TestRunAgentDispatch(t *testing.T) {
	ws := setupAddDirsRun(t)
	provider := newDispatchProvider(t)
	setTestProvider(t, provider.url())
	writeAgentFile(t, ws, "reviewer", "---\nname: reviewer\ndescription: review only\ntools: [file_read, file_grep]\nread_only: true\n---\nReview.\n")
	writeAgentFile(t, ws, "plain", "---\nname: plain\n---\nPlain writer.\n")
	writeUserAgentFile(t, "helper", "---\nname: helper\ndescription: user helper\n---\nHelp.\n")

	t.Run("no --agent offers every definition", func(t *testing.T) {
		_, _, err := runAddDirs(t, "--session-id", "dispatch-none-session")
		assert.NoErr(t, err)
		got := provider.last()
		assert.Eq(t, []any{"architect", "coder", "helper", "plain", "reviewer", "supervisor"}, got.agentEnum())
		// The description the model reads lists the same names with their words.
		assert.StrContains(t, got.agentDescription(), "reviewer: review only")
	})
	t.Run("--agent X still dispatches the others", func(t *testing.T) {
		_, stderr, err := runAddDirs(t, "--session-id", "dispatch-plain-session", "--agent", "plain")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, stderr, "agent plain (project .suga/agents/plain.md)")
		// The main session is narrowed by plain, the dispatch list is not: plain
		// has no whitelist, so every definition stays dispatchable.
		assert.Eq(t, []any{"architect", "coder", "helper", "plain", "reviewer", "supervisor"}, provider.last().agentEnum())
	})
	t.Run("--no-project-rules drops the project definitions", func(t *testing.T) {
		_, _, err := runAddDirs(t, "--session-id", "dsp-noproject", "--no-project-rules")
		assert.NoErr(t, err)
		// Only the user definitions are left (the built-in ones too): a project definition is project content
		// like the project rules the flag skips.
		assert.Eq(t, []any{"architect", "coder", "helper", "supervisor"}, provider.last().agentEnum())
	})
	t.Run("--resume loads the latest files", func(t *testing.T) {
		_, _, err := runAddDirs(t, "--session-id", "dispatch-resume-session")
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []any{"architect", "coder", "helper", "plain", "reviewer", "supervisor"}, provider.last().agentEnum())
		// The files change between the two runs (design Q3=A: the latest content).
		assert.NoErr(t, os.Remove(filepath.Join(ws, ".suga", "agents", "reviewer.md")))
		writeAgentFile(t, ws, "later", "---\nname: later\ndescription: added later\n---\nLater.\n")
		_, _, err = runAddDirs(t, "--resume", "dispatch-resume-session")
		assert.NoErr(t, err)
		assert.Eq(t, []any{"architect", "coder", "helper", "later", "plain", "reviewer", "supervisor"}, provider.last().agentEnum())
	})
}

// TestACPAgentDispatch: every prompt of an ACP session opens a runtime, so every
// prompt loads the workspace's definitions (design 方案 4): the turn's request
// offers them, and a definition written between two prompts shows up in the
// second one.
func TestACPAgentDispatch(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", shortTestHome(t))
	t.Setenv("SUGA_MODEL", "")
	provider := newDispatchProvider(t)
	setTestProvider(t, provider.url())
	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	cwd := t.TempDir()
	writeAgentDef(t, cwd, "reviewer", "---\nname: reviewer\ndescription: review only\ntools: [file_read]\nread_only: true\n---\nReview.\n")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, _ := connectAppACP(t)
	_, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	assert.NoErr(t, err)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.Require(t, assert.NoErr(t, err))
	prompt := func() dispatchRequest {
		t.Helper()
		_, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("hi")}})
		assert.Require(t, assert.NoErr(t, err))
		return provider.last()
	}

	t.Run("the turn's tool schema offers the definition", func(t *testing.T) {
		got := prompt()
		assert.Eq(t, []any{"architect", "coder", "reviewer", "supervisor"}, got.agentEnum())
		assert.StrContains(t, got.agentDescription(), "reviewer: review only")
	})
	t.Run("the next prompt loads the file written meanwhile", func(t *testing.T) {
		writeAgentDef(t, cwd, "second", "---\nname: second\ndescription: written mid-session\n---\nSecond.\n")
		assert.Eq(t, []any{"architect", "coder", "reviewer", "second", "supervisor"}, prompt().agentEnum())
	})
	t.Run("a definition that fails its check is not offered", func(t *testing.T) {
		writeAgentDef(t, cwd, "typo", "---\nname: typo\ntools: [file_reed]\n---\nTypo.\n")
		assert.Eq(t, []any{"architect", "coder", "reviewer", "second", "supervisor"}, prompt().agentEnum())
	})
}

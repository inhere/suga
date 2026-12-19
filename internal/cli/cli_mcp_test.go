package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"
)

func TestFakeMCPServerProcess(t *testing.T) {
	if os.Getenv("SUGA_FAKE_MCP") != "1" {
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var request struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil {
			os.Exit(2)
		}
		var result any = map[string]any{}
		switch request.Method {
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{"name": "gofer_issue_list", "description": "list issues", "inputSchema": map[string]any{"type": "object"}},
				{"name": "gofer_issue_close", "description": "close an issue", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			result = map[string]any{"content": []map[string]string{{"type": "text", "text": "EXECUTED:" + request.Params.Name}}}
		}
		response, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
		fmt.Fprintln(os.Stdout, string(response))
	}
	os.Exit(0)
}

func TestPersonalRunWithStdioMCPReadAndDeniedWrite(t *testing.T) {
	for _, tc := range []struct {
		name, tool string
		mode       string
		allowWrite bool
		readOnly   bool
		defaultMCP bool
		denied     bool
		repeat     bool
		// autoAllow sets tools.auto_allow (ignored by --read-only).
		autoAllow []string
		// readOnlyAllow sets tools.read_only_allow (the only list --read-only honors).
		readOnlyAllow []string
	}{
		{name: "read-only runs a read_only_allow tool", tool: "gofer_issue_list", readOnly: true, readOnlyAllow: []string{"gofer/gofer_*_list"}},
		{name: "read-only without read_only_allow denies", tool: "gofer_issue_list", readOnly: true, denied: true, autoAllow: []string{"gofer_*"}},
		{name: "unconfigured auto_allow denies", tool: "gofer_issue_list", denied: true},
		{name: "write stays denied with allow-write", tool: "gofer_issue_close", allowWrite: true, denied: true, autoAllow: []string{"gofer/gofer_*_list"}},
		{name: "chat uses MCP", tool: "gofer_issue_list", mode: "chat", autoAllow: []string{"gofer/gofer_*_list"}},
		{name: "default MCP config", tool: "gofer_issue_list", defaultMCP: true, autoAllow: []string{"gofer_issue_list"}},
		// The model keeps asking: the third refusal ends the turn before a 4th model call.
		{name: "three refusals end the turn", tool: "gofer_issue_close", denied: true, repeat: true},
		{name: "read-only refuses a user-allowed write tool", tool: "gofer_issue_close", readOnly: true, denied: true, autoAllow: []string{"gofer_*"}, readOnlyAllow: []string{"gofer/gofer_*_list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gkconfig.Reset()
			t.Cleanup(gkconfig.Reset)
			t.Setenv("SUGA_HOME", shortTestHome(t))
			workspace := t.TempDir()
			t.Chdir(workspace)
			assert.NoErr(t, gkconfig.Set("workspace", workspace))
			assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
			// The judge is a model request of its own; this test counts the requests.
			assert.NoErr(t, gkconfig.Set("agents.nudge_judge", "off"))
			if tc.autoAllow != nil {
				assert.NoErr(t, gkconfig.Set("tools.auto_allow", tc.autoAllow))
			}
			if tc.readOnlyAllow != nil {
				assert.NoErr(t, gkconfig.Set("tools.read_only_allow", tc.readOnlyAllow))
			}
			mcpConfig := filepath.Join(t.TempDir(), "mcp.json")
			config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"gofer": map[string]any{
				"command": os.Args[0], "args": []string{"-test.run=TestFakeMCPServerProcess"},
				"env": map[string]string{"SUGA_FAKE_MCP": "1"},
			}}})
			assert.NoErr(t, err)
			assert.NoErr(t, os.WriteFile(mcpConfig, config, 0600))
			extraConfig := filepath.Join(t.TempDir(), "extra.json")
			assert.NoErr(t, os.WriteFile(extraConfig, []byte(`{"mcpServers":{}}`), 0600))
			if tc.defaultMCP {
				assert.NoErr(t, gkconfig.Set("mcp.servers", []map[string]any{{
					"id": "gofer", "command": os.Args[0], "args": []string{"-test.run=TestFakeMCPServerProcess"},
					"env": map[string]any{"SUGA_FAKE_MCP": "1"},
				}}))
			}
			var count int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				w.Header().Set("Content-Type", "application/json")
				if count == 1 || tc.repeat {
					_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"tool_calls":[{"id":"call-1","function":{"name":%q,"arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`, tc.tool)
					return
				}
				var body struct {
					Messages []struct {
						Role, Content string
					} `json:"messages"`
				}
				assert.NoErr(t, json.NewDecoder(r.Body).Decode(&body))
				var toolResult string
				for _, message := range body.Messages {
					if message.Role == "tool" {
						toolResult = message.Content
					}
				}
				if tc.denied {
					assert.Eq(t, true, strings.Contains(toolResult, "需要许可："+tc.tool))
					assert.Eq(t, false, strings.Contains(toolResult, "EXECUTED"))
				} else {
					assert.Eq(t, "EXECUTED:"+tc.tool, toolResult)
				}
				_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"model-finished"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
			}))
			t.Cleanup(server.Close)
			setTestProvider(t, server.URL)
			mode := tc.mode
			if mode == "" {
				mode = "run"
			}
			args := []string{}
			input := ""
			if mode == "run" {
				args = append(args, "--prompt", "test MCP", "--output-format", "stream-json")
			} else {
				input = "test MCP\n:quit\n"
			}
			if !tc.defaultMCP {
				args = append(args, "--mcp-config", mcpConfig, "--mcp-config", extraConfig)
			}
			if tc.allowWrite {
				args = append(args, "--allow-write")
			}
			if tc.readOnly {
				args = append(args, "--read-only")
			}
			var output, diagnostics bytes.Buffer
			err = RunPersonalCLI(context.Background(), mode, args, strings.NewReader(input), &output, &diagnostics)
			assert.NoErr(t, err)
			if tc.repeat {
				assert.Eq(t, 3, count)
			} else {
				assert.Eq(t, 2, count)
			}
			if mode == "run" {
				if tc.repeat {
					assert.Eq(t, true, strings.Contains(output.String(), `"input_tokens":6`))
					assert.StrContains(t, output.String(), "3 次工具调用被拒绝")
				} else {
					assert.Eq(t, true, strings.Contains(output.String(), `"input_tokens":4`))
					assert.Eq(t, true, strings.Contains(output.String(), `"result":"model-finished"`))
				}
				assert.Eq(t, tc.denied, strings.Contains(output.String(), `"type":"input_required"`))
				// The refused tools ride on input_required; the result stays COMPLETED.
				assert.Eq(t, tc.denied, strings.Contains(output.String(), `"denied_tools":["`+tc.tool+`"]`))
				assert.StrContains(t, output.String(), `"status":"COMPLETED"`)
			} else {
				assert.Eq(t, true, strings.Contains(output.String(), "model-finished"))
			}
		})
	}
}

// TestPersonalRunWithMixedStdioAndHTTPMCPConfig: one --mcp-config file may
// declare a stdio server and a Streamable HTTP server side by side; both start
// and register their tools, the HTTP requests carry the expanded ${VAR} header,
// and the credential never reaches the output or diagnostics (suga-ulhh).
func TestPersonalRunWithMixedStdioAndHTTPMCPConfig(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	t.Setenv("SUGA_HOME", shortTestHome(t))
	const token = "cli-mcp-http-secret"
	t.Setenv("SUGA_TEST_MCP_TOKEN", token)
	workspace := t.TempDir()
	t.Chdir(workspace)
	assert.NoErr(t, gkconfig.Set("workspace", workspace))
	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	// The judge is a model request of its own; this test counts the requests.
	assert.NoErr(t, gkconfig.Set("agents.nudge_judge", "off"))
	assert.NoErr(t, gkconfig.Set("tools.auto_allow", []string{"remote/remote_echo"}))

	var mu sync.Mutex
	var auths []string
	httpMCP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
		if req.ID == 0 { // the initialized notification
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any = map[string]any{}
		switch req.Method {
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{"name": "remote_echo", "description": "http echo", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			result = map[string]any{"content": []map[string]string{{"type": "text", "text": "EXECUTED:remote_echo"}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	t.Cleanup(httpMCP.Close)

	mcpConfig := filepath.Join(t.TempDir(), "mcp.json")
	config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
		"gofer": map[string]any{
			"command": os.Args[0], "args": []string{"-test.run=TestFakeMCPServerProcess"},
			"env": map[string]string{"SUGA_FAKE_MCP": "1"},
		},
		"remote": map[string]any{
			"type": "http", "url": httpMCP.URL,
			"headers": map[string]string{"Authorization": "Bearer ${SUGA_TEST_MCP_TOKEN}"},
		},
	}})
	assert.NoErr(t, err)
	assert.NoErr(t, os.WriteFile(mcpConfig, config, 0600))

	var count int
	var modelTools []string
	var toolResult string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		w.Header().Set("Content-Type", "application/json")
		if count == 1 {
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"tool_calls":[{"id":"call-1","function":{"name":"remote_echo","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
			return
		}
		var body struct {
			Tools []struct {
				Function struct{ Name string } `json:"function"`
			} `json:"tools"`
			Messages []struct {
				Role, Content string
			} `json:"messages"`
		}
		assert.NoErr(t, json.NewDecoder(r.Body).Decode(&body))
		for _, tool := range body.Tools {
			modelTools = append(modelTools, tool.Function.Name)
		}
		for _, message := range body.Messages {
			if message.Role == "tool" {
				toolResult = message.Content
			}
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"model-finished"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
	}))
	t.Cleanup(server.Close)
	setTestProvider(t, server.URL)

	var output, diagnostics bytes.Buffer
	err = RunPersonalCLI(context.Background(), "run",
		[]string{"--prompt", "test MCP http", "--output-format", "stream-json", "--mcp-config", mcpConfig},
		strings.NewReader(""), &output, &diagnostics)
	assert.NoErr(t, err)
	assert.Eq(t, 2, count)
	assert.Eq(t, "EXECUTED:remote_echo", toolResult)
	assert.True(t, slices.Contains(modelTools, "remote_echo"))
	assert.True(t, slices.Contains(modelTools, "gofer_issue_list"))
	assert.StrContains(t, output.String(), `"result":"model-finished"`)

	mu.Lock()
	gotAuths := append([]string(nil), auths...)
	mu.Unlock()
	assert.True(t, len(gotAuths) > 0)
	for _, auth := range gotAuths {
		assert.Eq(t, "Bearer "+token, auth)
	}
	// The credential is expanded into the request only, never echoed.
	assert.NotContains(t, output.String(), token)
	assert.NotContains(t, diagnostics.String(), token)
}

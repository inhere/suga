package acpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/mock"
)

// The tool_call snapshot pins what gofer's kind-based auto approval reads: the
// tool_call / tool_call_update notifications and the permission requests the
// client receives, in the order it receives them, for a write, a read, an
// execute and a refused write. testdata/tool_call_baseline.json was recorded on
// the main branch before ACP went through the host (commit 70682830) by running
// this test with SUGA_TOOL_CALL_BASELINE=<path>; every later run must produce the
// same sequence field by field, except that a tool_call_update may now carry the
// content of the tool result (which the baseline never had).

// orderedClient is a testACPClient that also keeps the tool notifications and the
// permission requests in the one order the client got them.
type orderedClient struct {
	testACPClient
	logMu sync.Mutex
	log   []map[string]any
}

func (c *orderedClient) add(kind string, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		panic(err)
	}
	c.logMu.Lock()
	c.log = append(c.log, map[string]any{kind: decoded})
	c.logMu.Unlock()
}

func (c *orderedClient) RequestPermission(ctx context.Context, req acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	c.add("request_permission", map[string]any{"toolCall": req.ToolCall, "options": req.Options})
	return c.testACPClient.RequestPermission(ctx, req)
}

func (c *orderedClient) SessionUpdate(ctx context.Context, n acp.SessionNotification) error {
	if n.Update.ToolCall != nil || n.Update.ToolCallUpdate != nil {
		c.add("update", n.Update)
	}
	return c.testACPClient.SessionUpdate(ctx, n)
}

// toolCallSequence runs one prompt that makes the one tool call and returns what
// the client saw of it, with the workspace path masked.
func toolCallSequence(t *testing.T, tool *countingTool, call mock.Step, answer acp.PermissionOptionId) []map[string]any {
	t.Helper()
	cwd := t.TempDir()
	path := filepath.Join(cwd, "a.txt")
	assert.NoErr(t, os.WriteFile(path, []byte("old\n"), 0o644))
	tool.writePath = path
	provider := mock.NewProvider(call, mock.Final("done"))
	client := &orderedClient{testACPClient: testACPClient{selected: answer}}
	conn := connectPersonalACP(t, testACPRuntime(t, provider, tool), client)
	ctx := testCtx(t)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("go")}})
	assert.NoErr(t, err)
	client.logMu.Lock()
	defer client.logMu.Unlock()
	raw, err := json.Marshal(client.log)
	assert.NoErr(t, err)
	masked := strings.ReplaceAll(string(raw), strings.ReplaceAll(cwd, `\`, `\\`), "<cwd>")
	masked = strings.ReplaceAll(masked, `\\`, "/")
	var out []map[string]any
	assert.NoErr(t, json.Unmarshal([]byte(masked), &out))
	return out
}

func TestToolCallSnapshot(t *testing.T) {
	got := map[string][]map[string]any{
		"write":   toolCallSequence(t, &countingTool{name: "file_write"}, mock.ToolCall("w-1", "file_write", map[string]any{"path": "a.txt", "content": "new\n", "line": 3}), "allow"),
		"read":    toolCallSequence(t, &countingTool{name: "file_read"}, mock.ToolCall("r-1", "file_read", map[string]any{"path": "a.txt"}), "reject"),
		"execute": toolCallSequence(t, &countingTool{name: "shell_exec"}, mock.ToolCall("x-1", "shell_exec", map[string]any{"command": "echo hi"}), "allow"),
		"refused": toolCallSequence(t, &countingTool{name: "file_write"}, mock.ToolCall("d-1", "file_write", map[string]any{"path": "a.txt", "content": "new\n"}), "reject"),
	}
	if out := os.Getenv("SUGA_TOOL_CALL_BASELINE"); out != "" {
		data, err := json.MarshalIndent(got, "", "  ")
		assert.NoErr(t, err)
		assert.NoErr(t, os.WriteFile(out, append(data, '\n'), 0o644))
		return
	}
	data, err := os.ReadFile(filepath.Join("testdata", "tool_call_baseline.json"))
	assert.NoErr(t, err)
	var want map[string][]map[string]any
	assert.NoErr(t, json.Unmarshal(data, &want))
	// The only allowed difference: the result content of a tool_call_update.
	for _, seq := range got {
		for _, entry := range seq {
			if update, ok := entry["update"].(map[string]any); ok && update["sessionUpdate"] == "tool_call_update" {
				delete(update, "content")
			}
		}
	}
	assert.Eq(t, len(want), len(got))
	for name, seq := range want {
		wantJSON, _ := json.MarshalIndent(seq, "", "  ")
		gotJSON, _ := json.MarshalIndent(got[name], "", "  ")
		assert.Eq(t, string(wantJSON), string(gotJSON), name)
	}
}

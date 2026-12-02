package llm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	agentcoreapi "github.com/inhere/suga/pkg/agentcore/api"
)

// TestReplayedToolCallArgumentsAreAnObject (suga-cy2q): a tool call whose
// arguments failed to decode is kept in the history with nil arguments; every
// encoder must replay it as an empty object, never as null, or an
// OpenAI-compatible gateway rejects each later request of the session.
func TestReplayedToolCallArgumentsAreAnObject(t *testing.T) {
	msgs := []agentcoreapi.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", ToolCall: &agentcoreapi.ToolCall{CallID: "c1", Name: "file_grep",
			ArgumentsError: "decode tool call \"file_grep\" arguments: invalid character '*'"}},
		{Role: "tool", ToolResult: &agentcoreapi.ToolResult{CallID: "c1", Content: "error: not run"}},
	}
	req := &agentcoreapi.GenerateRequest{Messages: msgs}

	t.Run("openai chat completions", func(t *testing.T) {
		body := NewOpenAIProvider(OpenAIConfig{Model: "m"}).buildRequestBody(req, "m", false)
		data, err := json.Marshal(body)
		assert.NoErr(t, err)
		assert.StrContains(t, string(data), `"arguments":"{}"`)
		assert.False(t, strings.Contains(string(data), `"arguments":"null"`))
	})
	t.Run("responses", func(t *testing.T) {
		p := NewResponsesProvider(ResponsesConfig{OpenAIConfig: OpenAIConfig{Model: "m"}})
		data, err := json.Marshal(p.buildInput(msgs, false))
		assert.NoErr(t, err)
		assert.StrContains(t, string(data), `"arguments":"{}"`)
		assert.False(t, strings.Contains(string(data), `"arguments":"null"`))
	})
	t.Run("decoded arguments are kept", func(t *testing.T) {
		assert.Eq(t, `{"path":"."}`, toolArgumentsJSON(map[string]any{"path": "."}))
	})
}

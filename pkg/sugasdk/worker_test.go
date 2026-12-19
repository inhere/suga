package sugasdk

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
)

// workerScript answers the model requests in order from replies (the last one
// repeats); bodies collects every request.
func workerScript(t *testing.T, replies []string) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		n := len(bodies)
		bodies = append(bodies, string(raw))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, replies[min(n, len(replies)-1)])
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

const workerUsage = `"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}`

func workerCall(id, name string, args map[string]any) string {
	raw, _ := json.Marshal(args)
	quoted, _ := json.Marshal(string(raw))
	return `{"choices":[{"message":{"tool_calls":[{"id":"` + id + `","function":{"name":"` + name + `","arguments":` + string(quoted) + `}}]},"finish_reason":"tool_calls"}],` + workerUsage + `}`
}

func workerText(text string) string {
	return `{"choices":[{"message":{"content":"` + text + `"},"finish_reason":"stop"}],` + workerUsage + `}`
}

// agentSchema is the agent tool's parameter properties from a request body.
func agentSchema(t *testing.T, body string) map[string]any {
	t.Helper()
	var req struct {
		Tools []struct {
			Function struct {
				Name       string         `json:"name"`
				Parameters map[string]any `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(body), &req)))
	for _, tl := range req.Tools {
		if tl.Function.Name == "agent" {
			props, _ := tl.Function.Parameters["properties"].(map[string]any)
			return props
		}
	}
	t.Fatal("no agent tool in the request")
	return nil
}

func typeEnum(props map[string]any) []any {
	typ, _ := props["type"].(map[string]any)
	enum, _ := typ["enum"].([]any)
	return enum
}

type recordingApprover struct {
	mu    sync.Mutex
	names []string
	calls []api.ToolCall
}

func (a *recordingApprover) Decide(_ context.Context, call api.ToolCall, _ api.Tool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.names = append(a.names, call.Name)
	a.calls = append(a.calls, call)
	return nil
}

func TestWorkerSDK(t *testing.T) {
	ctx := context.Background()
	open := func(t *testing.T, replies []string, opts SessionOptions) (*Session, *[]string) {
		t.Helper()
		srv, bodies := workerScript(t, replies)
		home := sdkTestHome(t, srv.URL)
		engine, err := Open(ctx, EngineOptions{SugaHome: home})
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = engine.Close() })
		opts.Workspace = t.TempDir()
		session, err := engine.OpenSession(ctx, "", opts)
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = session.Close() })
		return session, bodies
	}
	t.Run("AllowWrite false: no worker", func(t *testing.T) {
		s, bodies := open(t, []string{workerText("ok")}, SessionOptions{Approver: allowAll{}})
		_, err := s.Send(ctx, Prompt{Text: "hi"}, nil)
		assert.Require(t, assert.NoErr(t, err))
		props := agentSchema(t, (*bodies)[0])
		assert.False(t, slices.Contains(typeEnum(props), any("worker")))
		// cwd is offered for every sub-agent type, worker or not (8a740036).
		_, hasCwd := props["cwd"]
		assert.True(t, hasCwd)
	})
	t.Run("AllowWrite true: worker without background", func(t *testing.T) {
		s, bodies := open(t, []string{workerText("ok")}, SessionOptions{AllowWrite: true, Approver: allowAll{}})
		_, err := s.Send(ctx, Prompt{Text: "hi"}, nil)
		assert.Require(t, assert.NoErr(t, err))
		props := agentSchema(t, (*bodies)[0])
		assert.True(t, slices.Contains(typeEnum(props), any("worker")))
		_, hasCwd := props["cwd"]
		assert.True(t, hasCwd)
		_, hasBG := props["background"]
		assert.False(t, hasBG, "sugasdk has no Tasks")
	})
}

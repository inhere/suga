package sugasdk

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// TestWorkerSDKAsk: a worker's write is judged by the host Approver (no policy
// pre-judgement in sugasdk); with a nil Approver the main agent call itself is
// refused, so no worker can start.
func TestWorkerSDKAsk(t *testing.T) {
	ctx := context.Background()
	run := func(t *testing.T, approver tools.Approver) (*Session, string) {
		t.Helper()
		srv, _ := workerScript(t, []string{
			workerCall("m1", "agent", map[string]any{"type": "worker", "prompt": "write it", "description": "w"}),
			workerCall("w1", "file_write", map[string]any{"path": "w.txt", "content": "hi"}),
			workerText("worker done"),
			workerText("main done"),
		})
		home := sdkTestHome(t, srv.URL)
		engine, err := Open(ctx, EngineOptions{SugaHome: home})
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = engine.Close() })
		ws := t.TempDir()
		s, err := engine.OpenSession(ctx, "", SessionOptions{Workspace: ws, AllowWrite: true, Approver: approver})
		assert.Require(t, assert.NoErr(t, err))
		t.Cleanup(func() { _ = s.Close() })
		_, err = s.Send(ctx, Prompt{Text: "go"}, nil)
		assert.Require(t, assert.NoErr(t, err))
		return s, ws
	}
	t.Run("the host Approver decides the worker's write", func(t *testing.T) {
		rec := &recordingApprover{}
		_, ws := run(t, rec)
		assert.True(t, slices.Contains(rec.names, "agent"))
		assert.True(t, slices.Contains(rec.names, "file_write"))
		data, err := os.ReadFile(filepath.Join(ws, "w.txt"))
		assert.NoErr(t, err)
		assert.Eq(t, "hi", string(data))
		for _, c := range rec.calls {
			if c.Name == "file_write" {
				p, _ := c.Arguments["path"].(string)
				assert.True(t, filepath.IsAbs(p), "the worker's path reaches the approver absolute: %s", p)
				assert.True(t, strings.HasSuffix(filepath.ToSlash(p), "/w.txt"))
			}
		}
	})
	t.Run("an Approver that refuses the write leaves no file", func(t *testing.T) {
		_, ws := run(t, tools.ApproverFunc(func(_ context.Context, call api.ToolCall, _ api.Tool) error {
			if call.Name == "file_write" {
				return tools.Denied("no")
			}
			return nil
		}))
		_, err := os.Stat(filepath.Join(ws, "w.txt"))
		assert.True(t, os.IsNotExist(err))
	})
}

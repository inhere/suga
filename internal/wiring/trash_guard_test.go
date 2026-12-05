package wiring

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// trashFixture is a workspace with a 1.2KB directory "big" and a file_remove
// whose per-call trash limit is 1KB.
func trashFixture(t *testing.T, ws string) (*native.FileRemoveTool, string, map[string]any) {
	t.Helper()
	assert.NoErr(t, os.MkdirAll(filepath.Join(ws, "big"), 0o755))
	for _, n := range []string{"a", "b", "c"} {
		assert.NoErr(t, os.WriteFile(filepath.Join(ws, "big", n), []byte(strings.Repeat("x", 400)), 0o644))
	}
	tool := native.NewFileRemoveTool(ws, filepath.Join(t.TempDir(), "trash"))
	tool.SetTrashLimits(1024, 0)
	return tool, filepath.Join(ws, "big"), map[string]any{"path": "big", "recursive": true}
}

// removeVia runs file_remove through a real approval layer over approver.
func removeVia(tool *native.FileRemoveTool, approver tools.Approver, ctx context.Context, args map[string]any) (*tools.Approval, error) {
	reg := tools.NewRegistry()
	reg.Register(tool)
	ap := tools.NewApproval(reg, approver)
	_, err := ap.ExecuteTool(ctx, agentcore.ToolCall{CallID: "c", Name: "file_remove", Arguments: args})
	return ap, err
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestTrashOverflowGuard(t *testing.T) {
	allow := tools.ApproverFunc(func(context.Context, agentcore.ToolCall, agentcore.Tool) error { return nil })

	t.Run("chat asks even with approval auto; y deletes for good", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		asker := &scriptedAsker{answers: []string{"y"}}
		guard := guardDangerous(testChatApprover(nil, true, asker, ws, nil), tools.ApprovalModeDefault)
		ctx, report := tools.WithApprovalReport(context.Background())
		_, err := removeVia(tool, guard, ctx, args)
		assert.Require(t, assert.NoErr(t, err))
		assert.False(t, exists(big))
		assert.Require(t, assert.Len(t, asker.questions, 1))
		assert.StrContains(t, asker.questions[0].Details[0], "回收区放不下")
		assert.StrContains(t, asker.questions[0].Details[0], "1.2KB")
		assert.StrContains(t, asker.questions[0].Prompt, "[y/N]")
		assert.Eq(t, tools.ApprovedByUser, report.Source)
		assert.True(t, report.PermanentRemove)
		assert.Eq(t, int64(1200), report.PermanentBytes)
	})
	t.Run("n, empty and Ctrl-C style answers refuse and leave the files", func(t *testing.T) {
		for _, answer := range []string{"n", "", "no", "yess"} {
			ws := t.TempDir()
			tool, big, args := trashFixture(t, ws)
			asker := &scriptedAsker{answers: []string{answer}}
			guard := guardDangerous(testChatApprover(nil, true, asker, ws, nil), tools.ApprovalModeDefault)
			_, err := removeVia(tool, guard, context.Background(), args)
			assert.ErrMsgContains(t, err, "over the trash limit")
			assert.ErrMsgContains(t, err, "declined")
			assert.True(t, exists(big), answer)
		}
	})
	t.Run("an explicit deny rule refuses before the question", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		asker := &scriptedAsker{answers: []string{"y"}}
		deny := approvalrules.Rule{Source: approvalrules.SourceProject, Tool: "file_remove", Path: []string{"big"},
			Root: ws, Modes: []approvalrules.Mode{approvalrules.ModeChat}, Action: approvalrules.Deny}
		policy := approvalPolicy{Mode: approvalrules.ModeChat, Workspace: ws, Rules: []approvalrules.Rule{deny}, compiled: true, rulesEnabled: true,
			Defaults: defaultApprovalDefaults(approvalrules.ModeChat, true, tools.ApprovalModeDefault)}
		approver := newChatApprover(chatApproverOptions{gate: newCLIMCPGateWithPolicy(policy), auto: true, asker: asker, workspace: ws})
		_, err := removeVia(tool, guardDangerous(approver, tools.ApprovalModeDefault), context.Background(), args)
		assert.ErrMsgContains(t, err, "拒绝执行 file_remove")
		assert.Len(t, asker.questions, 0)
		assert.True(t, exists(big))
	})
	t.Run("trust still asks", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		asker := &scriptedAsker{answers: []string{"n"}}
		guard := guardDangerous(testChatApprover(nil, true, asker, ws, nil), tools.ApprovalModeTrust)
		_, err := removeVia(tool, guard, context.Background(), args)
		assert.Err(t, err)
		assert.Len(t, asker.questions, 1)
		assert.True(t, exists(big))
	})
	t.Run("no terminal refuses", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		guard := guardDangerous(testChatApprover(nil, false, &scriptedAsker{err: tools.ErrCannotAsk}, ws, nil), tools.ApprovalModeDefault)
		_, err := removeVia(tool, guard, context.Background(), args)
		assert.ErrMsgContains(t, err, "over the trash limit")
		assert.True(t, exists(big))
	})
	t.Run("run and ACP (no chat approver) refuse without asking", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		_, err := removeVia(tool, guardDangerous(allow, tools.ApprovalModeDefault), context.Background(), args)
		assert.True(t, errors.Is(err, tools.ErrDenied))
		assert.ErrMsgContains(t, err, "1.2KB")
		assert.True(t, exists(big))
	})
	t.Run("approval switched off entirely: the tool refuses by itself", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		_, err := removeVia(tool, allow, context.Background(), args) // an allow-all approver, no guard
		assert.ErrMsgContains(t, err, "over the trash limit")
		assert.True(t, exists(big))
	})
	t.Run("under the limit does not ask", func(t *testing.T) {
		ws := t.TempDir()
		tool, big, args := trashFixture(t, ws)
		tool.SetTrashLimits(1<<20, 0)
		asker := &scriptedAsker{}
		guard := guardDangerous(allow, tools.ApprovalModeDefault)
		_, err := removeVia(tool, guard, context.Background(), args)
		assert.NoErr(t, err)
		assert.False(t, exists(big))
		assert.Len(t, asker.questions, 0)
	})
}

func TestTrashOverflowWorker(t *testing.T) {
	setup := func(t *testing.T, answer string) (*workerEnv, *native.FileRemoveTool, string, map[string]any) {
		e := newChatWorkerEnv(t, func(tools.Question) string { return answer }, true)
		tool, big, args := trashFixture(t, e.cwd)
		args["path"] = big
		return e, tool, big, args
	}
	t.Run("chat worker: y deletes for good, n refuses", func(t *testing.T) {
		e, tool, big, args := setup(t, "y")
		_, err := removeVia(tool, e.ap, e.ctx, args)
		assert.Require(t, assert.NoErr(t, err))
		assert.False(t, exists(big))
		assert.Len(t, e.cc.asker.questions, 1)
		assert.NotEmpty(t, e.cc.asker.questions[0].Source) // shown as the worker's question

		e, tool, big, args = setup(t, "n")
		_, err = removeVia(tool, e.ap, e.ctx, args)
		assert.Err(t, err)
		assert.True(t, isHumanDenial(err))
		assert.True(t, exists(big))
	})
	t.Run("ACP and SDK workers refuse without asking", func(t *testing.T) {
		asker := &fakeWorkerAsker{reply: tools.WorkerReplyAllow}
		e := newACPWorkerEnv(t, &fakeWorkerPolicy{verdict: tools.WorkerAllow}, asker)
		tool, big, args := trashFixture(t, e.cwd)
		args["path"] = big
		_, err := removeVia(tool, e.ap, e.ctx, args)
		assert.True(t, isRefusal(err))
		assert.Len(t, asker.questions, 0)
		assert.True(t, exists(big))

		e = newSDKWorkerEnv(t, tools.ApproverFunc(func(context.Context, agentcore.ToolCall, agentcore.Tool) error { return nil }))
		tool, big, args = trashFixture(t, e.cwd)
		args["path"] = big
		_, err = removeVia(tool, e.ap, e.ctx, args)
		assert.True(t, isRefusal(err))
		assert.True(t, exists(big))
	})
	t.Run("a background worker's question goes to the person through forward", func(t *testing.T) {
		e, tool, big, args := setup(t, "y")
		var layers []string
		e.ap.background = true
		e.ap.forward = func(_ context.Context, q tools.WorkerQuestion) (tools.WorkerReply, tasks.ApprovalAnswer, error) {
			layers = append(layers, q.Layer)
			return tools.WorkerReplyAllow, tasks.ApprovalAnswer{Outcome: tasks.AnswerAllow}, nil
		}
		_, err := removeVia(tool, e.ap, e.ctx, args)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []string{"trash"}, layers)
		assert.False(t, exists(big))
		assert.Len(t, e.cc.asker.questions, 0) // nobody asked in place: it went to task approve
	})
	t.Run("task approve asks the trash layer in the main chat", func(t *testing.T) {
		e, tool, big, _ := setup(t, "y")
		q := tools.WorkerQuestion{Call: agentcore.ToolCall{Name: "file_remove", Arguments: map[string]any{"path": big, "recursive": true}},
			Tool: tool, Cwd: e.cwd, Layer: workerLayerTrash, Forced: true}
		reply, err := e.cc.approver.askWorkerLayer(e.ctx, q)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, reply)
		assert.Len(t, e.cc.asker.questions, 1)
		assert.StrContains(t, e.cc.asker.questions[0].Details[0], "回收区放不下")
	})
	t.Run("a background worker without a way to ask is refused", func(t *testing.T) {
		e, tool, big, args := setup(t, "y")
		e.ap.background = true
		_, err := removeVia(tool, e.ap, e.ctx, args)
		assert.True(t, isRefusal(err))
		assert.True(t, exists(big))
	})
}

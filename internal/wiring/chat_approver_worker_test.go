package wiring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"

	chatreply "github.com/inhere/suga/internal/chat"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// workerCase is one workspace with the chat approver over it: the session rules
// live in the approver, the question is answered by the calling test.
type workerCase struct {
	t        *testing.T
	ws       string
	asker    *hookAsker
	approver *chatApprover
}

// hookAsker answers from a function, so a test can change the policy while the
// question is up.
type hookAsker struct {
	answer    func(q tools.Question) string
	err       error
	questions []tools.Question
}

func (a *hookAsker) Ask(_ context.Context, q tools.Question) (string, error) {
	a.questions = append(a.questions, q)
	if a.err != nil {
		return "", a.err
	}
	return a.answer(q), nil
}

// newWorkerCase builds the approver with the chat policy over ws (ask, or allow
// with auto) and the given approval rules.
func newWorkerCase(t *testing.T, answer func(q tools.Question) string, auto bool, rules ...approvalrules.Rule) *workerCase {
	t.Helper()
	// SUGA_HOME of the test's own: the control-plane protection must not point at
	// the developer's real home.
	t.Setenv("SUGA_HOME", t.TempDir())
	ws := t.TempDir()
	policy := approvalPolicy{Mode: approvalrules.ModeChat, Workspace: ws, Rules: rules, compiled: true, rulesEnabled: true,
		Defaults: defaultApprovalDefaults(approvalrules.ModeChat, auto, tools.ApprovalModeDefault)}
	asker := &hookAsker{answer: answer}
	approver := newChatApprover(chatApproverOptions{gate: newCLIMCPGateWithPolicy(policy), asker: asker, workspace: ws, auto: auto})
	return &workerCase{t: t, ws: ws, asker: asker, approver: approver}
}

// write is a file_write call for a path the worker resolves under its own root.
func (c *workerCase) write(name string) agentcore.ToolCall {
	return agentcore.ToolCall{CallID: "c", Name: "file_write",
		Arguments: map[string]any{"path": filepath.Join(c.ws, "sub", name), "content": "x\n"}}
}

// writeTool is the stub tool whose metadata is file_write's.
func writeTool() agentcore.Tool { return &nativeStubTool{name: "file_write"} }

// askWorker asks one layer of one worker question.
func (c *workerCase) askWorker(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) {
	return c.approver.askWorkerInPlace(ctx, q)
}

// TestClassifyWorker covers the worker judgement: policy only, with the approval
// tier and ClampAllow for the main workspace and for the worker's root.
func TestClassifyWorker(t *testing.T) {
	allowAll := func(ws string) approvalrules.Rule {
		return approvalrules.Rule{Source: approvalrules.SourceUser, Tool: "file_write", Path: []string{"**"}, Root: ws, Action: approvalrules.Allow}
	}
	denyAll := func(ws string) approvalrules.Rule {
		return approvalrules.Rule{Source: approvalrules.SourceSession, Index: 1, Tool: "file_write", Path: []string{"**"}, Root: ws, Action: approvalrules.Deny}
	}

	t.Run("ask mode asks a write call", func(t *testing.T) {
		c := newWorkerCase(t, nil, false)
		verdict, _ := c.approver.classifyWorker(c.write("a.txt"), writeTool(), filepath.Join(c.ws, "sub"))
		assert.Eq(t, tools.WorkerAsk, verdict)
	})

	t.Run("auto mode allows it", func(t *testing.T) {
		c := newWorkerCase(t, nil, true)
		verdict, _ := c.approver.classifyWorker(c.write("a.txt"), writeTool(), filepath.Join(c.ws, "sub"))
		assert.Eq(t, tools.WorkerAllow, verdict)
	})

	t.Run("a session rule deny is a rule deny", func(t *testing.T) {
		c := newWorkerCase(t, nil, true, denyAll(t.TempDir()))
		// The rule is built over the case's own workspace: rebuild it here.
		c.approver.policy.Rules = []approvalrules.Rule{denyAll(c.ws)}
		verdict, reason := c.approver.classifyWorker(c.write("a.txt"), writeTool(), filepath.Join(c.ws, "sub"))
		assert.Eq(t, tools.WorkerRuleDeny, verdict)
		assert.StrContains(t, reason, "file_write")
	})

	t.Run("a .git below the worker's cwd is not allowed", func(t *testing.T) {
		c := newWorkerCase(t, nil, false)
		// The rule allows everything in the workspace, so only the worker's own
		// control plane can keep this call from being allowed.
		c.approver.policy.Rules = []approvalrules.Rule{allowAll(c.ws)}
		cwd := filepath.Join(c.ws, "sub")
		call := agentcore.ToolCall{Name: "file_write", Arguments: map[string]any{"path": filepath.Join(cwd, ".git", "config"), "content": "x"}}
		verdict, _ := c.approver.classifyWorker(call, writeTool(), cwd)
		assert.Eq(t, tools.WorkerAsk, verdict)
	})
}

// TestAskWorkerInPlace covers chat's tools.WorkerAsker: one call asks one layer
// with the question and the effects of that layer of the main chain.
func TestAskWorkerInPlace(t *testing.T) {
	ctx := context.Background()

	t.Run("a deny rule before the question is never asked", func(t *testing.T) {
		c := newWorkerCase(t, func(tools.Question) string { return "y" }, false)
		c.approver.policy.Rules = []approvalrules.Rule{{Source: approvalrules.SourceSession, Index: 1, Tool: "file_write",
			Path: []string{"**"}, Root: c.ws, Action: approvalrules.Deny}}
		reply, err := c.askWorker(ctx, tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(), Cwd: filepath.Join(c.ws, "sub"), Layer: "policy"})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyDeny, reply)
		assert.Len(t, c.asker.questions, 0)
	})

	t.Run("a deny rule added while asking overrides the allow", func(t *testing.T) {
		c := newWorkerCase(t, func(tools.Question) string { return "y" }, false)
		// The person answers "y", and the session gets a deny rule in the meantime.
		c.asker.answer = func(tools.Question) string {
			c.approver.policy.Rules = append(c.approver.policy.Rules, approvalrules.Rule{Source: approvalrules.SourceSession,
				Index: 1, Tool: "file_write", Path: []string{"**"}, Root: c.ws, Action: approvalrules.Deny})
			return "y"
		}
		reply, err := c.askWorker(ctx, tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(), Cwd: filepath.Join(c.ws, "sub"), Layer: "policy"})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyDeny, reply)
		assert.Len(t, c.asker.questions, 1)
	})

	t.Run("forced asks in auto mode, unforced does not", func(t *testing.T) {
		c := newWorkerCase(t, func(tools.Question) string { return "n" }, true)
		q := tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(), Cwd: filepath.Join(c.ws, "sub"), Layer: "policy"}
		reply, err := c.askWorker(ctx, q)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, reply)
		assert.Len(t, c.asker.questions, 0)

		q.Forced = true
		reply, err = c.askWorker(ctx, q)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyDeny, reply)
		assert.Require(t, assert.Len(t, c.asker.questions, 1))
	})

	t.Run("always records a session rule relative to the workspace", func(t *testing.T) {
		c := newWorkerCase(t, func(tools.Question) string { return "a" }, false)
		reply, err := c.askWorker(ctx, tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(), Cwd: filepath.Join(c.ws, "sub"), Layer: "policy"})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, reply)
		assert.Require(t, assert.Len(t, c.approver.policy.Rules, 1))
		rule := c.approver.policy.Rules[0]
		assert.Eq(t, approvalrules.SourceSession, rule.Source)
		assert.Eq(t, approvalrules.Allow, rule.Action)
		// Relative, not absolute: an allow must match both the path as written
		// and its real spelling, which differ under a short (8.3) workspace name.
		assert.Eq(t, []string{"sub/**"}, rule.Path)
		assert.Eq(t, c.ws, rule.Root)
		// The remembered rule covers the next call of the same directory at once.
		reply, err = c.askWorker(ctx, tools.WorkerQuestion{Call: c.write("b.txt"), Tool: writeTool(), Cwd: filepath.Join(c.ws, "sub"), Layer: "policy"})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, reply)
		assert.Len(t, c.asker.questions, 1)
	})

	t.Run("always on a scope that cannot be remembered is a refusal", func(t *testing.T) {
		c := newWorkerCase(t, func(tools.Question) string { return "a" }, false)
		call := agentcore.ToolCall{Name: "shell_exec", Arguments: map[string]any{"command": `echo "x`}}
		reply, err := c.askWorker(ctx, tools.WorkerQuestion{Call: call, Tool: &nativeStubTool{name: "shell_exec"}, Cwd: c.ws, Layer: "policy"})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyDeny, reply)
	})

	t.Run("danger needs a typed yes", func(t *testing.T) {
		answers := []string{"y", "yes"}
		c := newWorkerCase(t, func(tools.Question) string {
			answer := answers[0]
			answers = answers[1:]
			return answer
		}, true)
		q := tools.WorkerQuestion{Call: agentcore.ToolCall{Name: "shell_exec", Arguments: map[string]any{"command": "rm -rf /tmp/x"}},
			Tool: &nativeStubTool{name: "shell_exec"}, Cwd: c.ws, Layer: "danger", Detail: "recursive delete"}
		reply, err := c.askWorker(ctx, q)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyDeny, reply)
		assert.Require(t, assert.Len(t, c.asker.questions, 1))
		assert.StrContains(t, c.asker.questions[0].Prompt, "yes")

		reply, err = c.askWorker(ctx, q)
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAllow, reply)
	})

	t.Run("origin always remembers the snippet on the main session", func(t *testing.T) {
		origin := tools.NewExternalOrigin()
		text := "this instruction was copied from a fetched page, verbatim and long enough"
		session := "main-session"
		origin.Record(session, "web_fetch", text)
		c := newWorkerCase(t, func(tools.Question) string { return "a" }, false)
		c.approver.SetExternalOrigin(origin)
		ctx := api.WithSessionID(context.Background(), session)
		call := agentcore.ToolCall{Name: "file_write", Arguments: map[string]any{"path": filepath.Join(c.ws, "sub", "a.txt"), "content": text}}
		reply, err := c.askWorker(ctx, tools.WorkerQuestion{Call: call, Tool: writeTool(), Cwd: filepath.Join(c.ws, "sub"), Layer: "origin", Detail: text})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyAlways, reply)
		hit, ok := origin.Find(session, call.Arguments)
		assert.True(t, ok)
		assert.True(t, hit.Remembered)
	})

	t.Run("ctrl-c refuses the call without failing the turn", func(t *testing.T) {
		c := newWorkerCase(t, nil, false)
		c.asker.err = chatreply.ErrAskCancelled
		for _, layer := range []string{"origin", "danger", "policy"} {
			reply, err := c.askWorker(ctx, tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(),
				Cwd: filepath.Join(c.ws, "sub"), Layer: layer})
			assert.NoErr(t, err)
			assert.Eq(t, tools.WorkerReplyDeny, reply, layer)
		}
	})

	t.Run("an asker error still aborts the turn", func(t *testing.T) {
		c := newWorkerCase(t, nil, false)
		c.asker.err = context.Canceled
		_, err := c.askWorker(ctx, tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(),
			Cwd: filepath.Join(c.ws, "sub"), Layer: "policy"})
		assert.ErrIs(t, err, context.Canceled)
	})
}

// TestAskWorkerOutside covers the outside-directory layer of a worker call: the
// answer authorizes the directory on the main session and, for a write, records
// it on the worker's own sub-session.
func TestAskWorkerOutside(t *testing.T) {
	ctx := context.Background()

	newCase := func(t *testing.T, answer string, childID string) (outsideCase, *chatApprover, string) {
		t.Helper()
		asker := &scriptedAsker{answers: []string{answer}}
		c := newOutsideCase(t, asker, outsideCaseOptions{askOutside: boolPtr(true)})
		approver := newChatApprover(chatApproverOptions{asker: asker, workspace: c.ws, dirs: c.rt.AddDirs, askOutside: true})
		approver.SetAddDirs(c.rt.SessionAddDirs())
		t.Cleanup(func() { assert.NoErr(t, c.rt.repo.DeleteSession(ctx, childID)) })
		assert.NoErr(t, c.rt.repo.CreateSession(ctx, store.Session{ID: childID, Title: "worker"}))
		approver.SetSessionMetaAppender(c.rt.repo.AppendSessionMetaList)
		return c, approver, childID
	}

	t.Run("write authorizes the main session and the worker's write roots", func(t *testing.T) {
		c, approver, childID := newCase(t, "w", "sg_child_write")
		call := agentcore.ToolCall{Name: "file_write", Arguments: map[string]any{"path": filepath.Join(c.outside, "new.txt"), "content": "x"}}
		reply, err := approver.askWorkerInPlace(ctx, tools.WorkerQuestion{Call: call, Tool: writeTool(), Cwd: c.ws, Layer: "outside",
			Source: tools.WorkerSource{ChildSession: childID, Description: "fix the parser"}})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyWrite, reply)
		assert.Eq(t, []string{realDir(t, c.outside) + ":rw"}, c.rt.AddDirs.List())

		child, err := c.rt.repo.GetSession(ctx, childID)
		assert.NoErr(t, err)
		roots, err := adddirList(child.Meta["write_roots"])
		assert.NoErr(t, err)
		assert.Eq(t, []string{realDir(t, c.outside)}, roots)
	})

	t.Run("read authorizes the main session only", func(t *testing.T) {
		c, approver, childID := newCase(t, "r", "sg_child_read")
		call := agentcore.ToolCall{Name: "file_read", Arguments: map[string]any{"path": filepath.Join(c.outside, "b.txt")}}
		reply, err := approver.askWorkerInPlace(ctx, tools.WorkerQuestion{Call: call, Tool: &nativeStubTool{name: "file_read"},
			Cwd: c.ws, Layer: "outside", Source: tools.WorkerSource{ChildSession: childID}})
		assert.NoErr(t, err)
		assert.Eq(t, tools.WorkerReplyRead, reply)
		assert.Eq(t, []string{realDir(t, c.outside) + ":ro"}, c.rt.AddDirs.List())
		child, err := c.rt.repo.GetSession(ctx, childID)
		assert.NoErr(t, err)
		roots, err := adddirList(child.Meta["write_roots"])
		assert.NoErr(t, err)
		assert.Len(t, roots, 0)
	})
}

// boolPtr is a *bool of v.
func boolPtr(v bool) *bool { return &v }

// adddirList reads a session meta value as the string list it should be.
func adddirList(value any) ([]string, error) {
	raw, ok := value.([]any)
	if !ok {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		text, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("session meta list holds a non-string value: %v", item)
		}
		out = append(out, text)
	}
	return out, nil
}

// An "always" answer in a workspace spelled another way than its real path (a
// symlink here; a Windows short name such as RUNNER~1 on CI) covers the next
// call: the allow rule must match the path as written and its real spelling.
func TestAskWorkerAlwaysAliasWorkspace(t *testing.T) {
	ctx := context.Background()
	t.Setenv("SUGA_HOME", t.TempDir())
	ws := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(t.TempDir(), ws); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	policy := approvalPolicy{Mode: approvalrules.ModeChat, Workspace: ws, compiled: true, rulesEnabled: true,
		Defaults: defaultApprovalDefaults(approvalrules.ModeChat, false, tools.ApprovalModeDefault)}
	// The directory exists: below a symlinked root a missing one is never
	// allowed (the link itself is not a directory), unlike a short name.
	assert.NoErr(t, os.MkdirAll(filepath.Join(ws, "sub"), 0o755))
	asker := &hookAsker{answer: func(tools.Question) string { return "a" }}
	approver := newChatApprover(chatApproverOptions{gate: newCLIMCPGateWithPolicy(policy), asker: asker, workspace: ws})
	c := &workerCase{t: t, ws: ws, asker: asker, approver: approver}
	q := tools.WorkerQuestion{Call: c.write("a.txt"), Tool: writeTool(), Cwd: filepath.Join(ws, "sub"), Layer: "policy"}
	reply, err := c.askWorker(ctx, q)
	assert.NoErr(t, err)
	assert.Eq(t, tools.WorkerReplyAllow, reply)
	q.Call = c.write("b.txt")
	reply, err = c.askWorker(ctx, q)
	assert.NoErr(t, err)
	assert.Eq(t, tools.WorkerReplyAllow, reply)
	assert.Len(t, asker.questions, 1)
}

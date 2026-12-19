package acpserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// frontendFor is a ready acpFrontend whose agent talks to client over pipes.
func frontendFor(t *testing.T, client acp.Client, notices bool) *acpFrontend {
	t.Helper()
	clientToAgentR, clientToAgentW := io.Pipe()
	agentToClientR, agentToClientW := io.Pipe()
	agent := New(nil, false)
	agent.notices = notices
	agent.SetConnection(acp.NewAgentSideConnection(agent, agentToClientW, clientToAgentR))
	_ = acp.NewClientSideConnection(client, clientToAgentW, agentToClientR)
	t.Cleanup(func() {
		_ = clientToAgentW.Close()
		_ = clientToAgentR.Close()
		_ = agentToClientW.Close()
		_ = agentToClientR.Close()
	})
	fe := &acpFrontend{agent: agent}
	fe.setID("s1")
	fe.markReady()
	return fe
}

// waitUpdates is updatesOf once at least n updates arrived (notifications are
// delivered to the client asynchronously); bounded by the test's context.
func waitUpdates(t *testing.T, c *testACPClient, n int) []acp.SessionUpdate {
	t.Helper()
	ctx := testCtx(t)
	for len(updatesOf(c)) < n && ctx.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	return updatesOf(c)
}

func updatesOf(c *testACPClient) []acp.SessionUpdate {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []acp.SessionUpdate
	for _, n := range c.updates {
		out = append(out, n.Update)
	}
	return out
}

func TestToolCallPrecedesPermissionRequestAndResultHasContent(t *testing.T) {
	seq := toolCallSequence(t, &countingTool{name: "file_write"}, mock.ToolCall("w-9", "file_write", map[string]any{"path": "a.txt", "content": "new\n"}), "allow")
	var order []string
	var closing map[string]any
	for _, entry := range seq {
		if _, ok := entry["request_permission"]; ok {
			order = append(order, "request")
			continue
		}
		update := entry["update"].(map[string]any)
		order = append(order, update["sessionUpdate"].(string)+":"+update["status"].(string))
		if update["status"] == "completed" {
			closing = update
		}
	}
	assert.Eq(t, []string{"tool_call:pending", "request", "tool_call_update:in_progress", "tool_call_update:completed"}, order)
	// toolCallSequence keeps the closing update's content; the result text is the only one.
	content := closing["content"].([]any)
	assert.Eq(t, 1, len(content))
	assert.True(t, strings.HasPrefix(content[0].(map[string]any)["content"].(map[string]any)["text"].(string), "written"))
}

func TestEventsCarryMessageIDAndThoughts(t *testing.T) {
	step := func(s mock.Step, thought, text string) mock.Step {
		return mock.Stream(s,
			agentcore.StreamEvent{Kind: agentcore.StreamEventReasoningDelta, Delta: thought},
			agentcore.StreamEvent{Kind: agentcore.StreamEventTextDelta, Delta: text},
			agentcore.StreamEvent{Kind: agentcore.StreamEventMessageStop})
	}
	provider := mock.NewProvider(
		step(mock.ToolCall("r-1", "file_read", map[string]any{"path": "a.txt"}), "think-1", "text-1"),
		step(mock.Final("text-2"), "think-2", ""),
	)
	client := &testACPClient{selected: "allow"}
	conn := connectPersonalACP(t, testACPRuntime(t, provider, &countingTool{name: "file_read"}), client)
	ctx := testCtx(t)
	created, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: t.TempDir(), McpServers: []acp.McpServer{}})
	assert.NoErr(t, err)
	_, err = conn.Prompt(ctx, acp.PromptRequest{SessionId: created.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("go")}})
	assert.NoErr(t, err)
	var thoughts, texts []string
	var thoughtIDs, textIDs []string
	for _, u := range updatesOf(client) {
		if c := u.AgentThoughtChunk; c != nil {
			thoughts = append(thoughts, c.Content.Text.Text)
			thoughtIDs = append(thoughtIDs, string(*c.MessageId))
		}
		if c := u.AgentMessageChunk; c != nil {
			texts = append(texts, c.Content.Text.Text)
			textIDs = append(textIDs, string(*c.MessageId))
		}
	}
	assert.Eq(t, []string{"think-1", "think-2"}, thoughts)
	assert.Eq(t, []string{"text-1"}, texts)
	// The thought and the text of one model call share a messageId; the next call has a new one.
	assert.Eq(t, thoughtIDs[0], textIDs[0])
	assert.True(t, thoughtIDs[0] != thoughtIDs[1])
}

func TestTurnInputOfOtherSourcesIsUserMessage(t *testing.T) {
	client := &testACPClient{}
	fe := frontendFor(t, client, false)
	fe.Event(host.Event{Kind: host.EventTurnInput, TurnInput: &host.TurnInput{Text: "from prompt", Source: host.SourcePrompt, Merged: 1}})
	fe.Event(host.Event{Kind: host.EventTurnInput, TurnInput: &host.TurnInput{Text: "from send", Source: host.SourceSend, Merged: 1}})
	got := waitUpdates(t, client, 1)
	assert.Eq(t, 1, len(got))
	assert.Eq(t, "from send", got[0].UserMessageChunk.Content.Text.Text)
}

func TestNoticeMapping(t *testing.T) {
	n := host.Notice{Kind: host.NoticeSteerFull}
	t.Run("client declared notices", func(t *testing.T) {
		client := &testACPClient{}
		frontendFor(t, client, true).Notice(n)
		got := waitUpdates(t, client, 1)
		assert.Eq(t, 1, len(got))
		assert.True(t, got[0].Notice != nil && got[0].Notice.Title != "")
		assert.Eq(t, acp.NoticeSeverityWarning, got[0].Notice.Severity)
	})
	t.Run("otherwise a thought", func(t *testing.T) {
		client := &testACPClient{}
		frontendFor(t, client, false).Notice(n)
		got := waitUpdates(t, client, 1)
		assert.Eq(t, 1, len(got))
		assert.True(t, got[0].Notice == nil && got[0].AgentThoughtChunk != nil)
	})
}

func TestAskMapsOptionsAndCancel(t *testing.T) {
	options := []tools.Option{
		{Reply: "y", Label: "approval.option.allow_once", Category: tools.OptionAllowOnce},
		{Reply: "a", Label: "approval.option.allow_always", Category: tools.OptionAllowAlways},
		{Reply: "n", Label: "approval.option.reject_once", Category: tools.OptionRejectOnce, Default: true},
		{Reply: "d", Label: "approval.option.reject_always", Category: tools.OptionRejectAlways},
		{Reply: "", Label: "approval.option.persist_session", Category: tools.OptionChoice},
	}
	q := tools.Question{Tool: "file_write", ID: "q1", CallID: "c1", Kind: tools.QuestionToolApproval, Options: options}
	t.Run("the reply of the chosen option goes back", func(t *testing.T) {
		client := &testACPClient{selected: "a"}
		reply, err := frontendFor(t, client, false).Ask(testCtx(t), q)
		assert.NoErr(t, err)
		assert.Eq(t, "a", reply)
		var kinds []acp.PermissionOptionKind
		for _, o := range client.requests[0].Options {
			kinds = append(kinds, o.Kind)
		}
		assert.Eq(t, []acp.PermissionOptionKind{acp.PermissionOptionKindAllowOnce, acp.PermissionOptionKindAllowAlways,
			acp.PermissionOptionKindRejectOnce, acp.PermissionOptionKindRejectAlways, acp.PermissionOptionKindAllowOnce}, kinds)
		assert.Eq(t, acp.ToolCallId("c1"), client.requests[0].ToolCall.ToolCallId)
	})
	t.Run("an empty reply keeps its meaning", func(t *testing.T) {
		client := &testACPClient{selected: "option-4"}
		reply, err := frontendFor(t, client, false).Ask(testCtx(t), q)
		assert.NoErr(t, err)
		assert.Eq(t, "", reply)
	})
	t.Run("a cancelled request is ErrAskCancelled", func(t *testing.T) {
		client := &testACPClient{cancelOutcome: true}
		_, err := frontendFor(t, client, false).Ask(testCtx(t), q)
		assert.True(t, errors.Is(err, tools.ErrAskCancelled))
		assert.True(t, errors.Is(err, context.Canceled))
	})
	t.Run("the guards ACP refuses are not asked", func(t *testing.T) {
		for _, kind := range []tools.QuestionKind{tools.QuestionDanger, tools.QuestionTrashOverflow, tools.QuestionExternalOrigin} {
			client := &testACPClient{selected: "y"}
			dangerous := q
			dangerous.Kind = kind
			_, err := frontendFor(t, client, false).Ask(testCtx(t), dangerous)
			assert.True(t, errors.Is(err, tools.ErrCannotAsk))
			assert.Eq(t, 0, len(client.requests))
		}
	})
}

func TestDisconnectedClientWarnsOnceThenSummarizes(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	fe := frontendFor(t, &testACPClient{}, false)
	// The client goes away: every write fails from now on.
	clientToAgentR, clientToAgentW := io.Pipe()
	agentToClientR, agentToClientW := io.Pipe()
	_ = agentToClientR.Close()
	_ = clientToAgentR.Close()
	_ = clientToAgentW.Close()
	fe.agent.SetConnection(acp.NewAgentSideConnection(fe.agent, agentToClientW, clientToAgentR))
	for i := 0; i < 3; i++ {
		fe.Notice(host.Notice{Kind: host.NoticeSteerFull})
	}
	fe.ExitStep(host.StepCloseInput)
	text := logs.String()
	assert.Eq(t, 1, strings.Count(text, "sending to the client failed"))
	assert.Eq(t, 1, strings.Count(text, "could not be sent to the client"))
	assert.True(t, strings.Contains(text, "count=3"))
}

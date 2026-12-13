package personal

import (
	"context"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
)

// TestMessageIDPerModelCall: the text, reasoning and stop events of one model
// call carry the same <turnID>-<n>, the next model call a new n, and events of
// other kinds carry none.
func TestMessageIDPerModelCall(t *testing.T) {
	repo := openObserveRepo(t)
	chunk := func(kind agentcore.StreamEventKind, delta string) agentcore.StreamEvent {
		return agentcore.StreamEvent{Kind: kind, Delta: delta}
	}
	stop := agentcore.StreamEvent{Kind: agentcore.StreamEventMessageStop}
	first := mock.Stream(mock.ToolCall("c1", "no_such_tool", map[string]any{}),
		chunk(agentcore.StreamEventReasoningDelta, "think"), chunk(agentcore.StreamEventTextDelta, "a"), chunk(agentcore.StreamEventTextDelta, "b"), stop)
	second := mock.Stream(mock.Final("done"),
		chunk(agentcore.StreamEventTextDelta, "c"), stop)
	runner, err := New(Config{Repository: repo, Provider: mock.NewProvider(first, second)})
	assert.NoErr(t, err)

	var got []Event
	res, err := runner.Run(context.Background(), RunRequest{Prompt: "hi", Emit: func(_ context.Context, ev Event) error {
		got = append(got, ev)
		return nil
	}})
	assert.NoErr(t, err)

	var ids []string
	for _, ev := range got {
		switch ev.Kind {
		case "reasoning_delta", "text_delta", "message_stop":
			ids = append(ids, ev.MessageID)
		default:
			assert.Eq(t, "", ev.MessageID, ev.Kind)
		}
	}
	one, two := res.TurnID+"-1", res.TurnID+"-2"
	assert.Eq(t, []string{one, one, one, one, two, two}, ids)
}

// TestMessageIDWithoutMessageStop: a call that only thought and then asked for
// a tool streams no message_stop (providers send one only after answer text);
// the next call still gets a new ID because requests are counted, not stops.
func TestMessageIDWithoutMessageStop(t *testing.T) {
	repo := openObserveRepo(t)
	first := mock.Stream(mock.ToolCall("c1", "no_such_tool", map[string]any{}),
		agentcore.StreamEvent{Kind: agentcore.StreamEventReasoningDelta, Delta: "think"})
	second := mock.Stream(mock.Final("done"),
		agentcore.StreamEvent{Kind: agentcore.StreamEventReasoningDelta, Delta: "again"},
		agentcore.StreamEvent{Kind: agentcore.StreamEventTextDelta, Delta: "done"},
		agentcore.StreamEvent{Kind: agentcore.StreamEventMessageStop})
	runner, err := New(Config{Repository: repo, Provider: mock.NewProvider(first, second)})
	assert.NoErr(t, err)

	var ids []string
	res, err := runner.Run(context.Background(), RunRequest{Prompt: "hi", Emit: func(_ context.Context, ev Event) error {
		if ev.Kind == "reasoning_delta" || ev.Kind == "text_delta" || ev.Kind == "message_stop" {
			ids = append(ids, ev.MessageID)
		}
		return nil
	}})
	assert.NoErr(t, err)
	one, two := res.TurnID+"-1", res.TurnID+"-2"
	assert.Eq(t, []string{one, two, two, two}, ids)
}

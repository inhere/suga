package personal

import (
	"context"
	"fmt"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal/store"
)

type captureEventSink struct{ events []store.Event }

func (s *captureEventSink) AppendEvent(_ context.Context, e store.Event) (store.Event, error) {
	s.events = append(s.events, e)
	return e, nil
}

// TestRecorderRedactsEventSecrets: the recorder masks credentials in a trace
// event's error and string attrs at the single write path, including nested
// groups and lists, while keeping their shape and non-string values.
func TestRecorderRedactsEventSecrets(t *testing.T) {
	sink := &captureEventSink{}
	rec := &recorder{sink: sink}
	rec.record(context.Background(), store.Event{
		SessionID: "s1", Kind: store.EventModel, Name: "provider",
		Error: `Get "https://api.example.com/v1?token=canary-token&x=1": unauthorized`,
		Attrs: map[string]any{
			"url":    "https://api.example.com/v1?api_key=canary-key",
			"argv":   "--api-key canary-argv --verbose",
			"nested": map[string]any{"err": "mcp start --token=canary-eq"},
			"list":   []any{"password=canary-list", 12},
			"count":  2,
		},
	})
	assert.Require(t, assert.Eq(t, 1, len(sink.events)))
	e := sink.events[0]
	assert.StrContains(t, e.Error, `token=[REDACTED]&x=1`)
	assert.Eq(t, "https://api.example.com/v1?api_key=[REDACTED]", e.Attrs["url"])
	assert.Eq(t, "--api-key [REDACTED] --verbose", e.Attrs["argv"])
	nested, ok := e.Attrs["nested"].(map[string]any)
	assert.True(t, ok)
	assert.Eq(t, "mcp start --token=[REDACTED]", nested["err"])
	list, ok := e.Attrs["list"].([]any)
	assert.True(t, ok)
	assert.Eq(t, "password=[REDACTED]", list[0])
	assert.Eq(t, 12, list[1])
	assert.Eq(t, 2, e.Attrs["count"])
	assert.StrNotContains(t, fmt.Sprint(e.Attrs), "canary")
}

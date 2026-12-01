// Package judgecall is the provider-call half shared by the small-model
// judges (originjudge, stalljudge): send one system+user request, collect the
// reply text with its usage, and decode a strict single JSON object. Prompts
// and decision rules stay with each judge.
package judgecall

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/api"
)

// ErrEmpty marks a provider call that returned no result.
var ErrEmpty = errors.New("judgecall: empty result")

// Call sends system+user to p (Stream when p is an api.StreamingProvider,
// collecting text deltas and resetting on a restart retry; otherwise Generate),
// falls back to res.Content when the streamed text is empty, and returns the
// raw text with the call's usage. A cancelled ctx returns ctx.Err(); a nil
// result returns ErrEmpty with zero usage.
func Call(ctx context.Context, p api.Provider, system, user string, maxTokens int) (text string, in, out int, err error) {
	req := &api.GenerateRequest{
		System:    system,
		Messages:  []api.Message{{Role: "user", Content: user}},
		MaxTokens: maxTokens,
	}
	var res *api.GenerateResult
	if sp, ok := p.(api.StreamingProvider); ok {
		var buf strings.Builder
		res, err = sp.Stream(ctx, req, func(_ context.Context, ev api.StreamEvent) error {
			switch ev.Kind {
			case api.StreamEventTextDelta:
				buf.WriteString(ev.Delta)
			case api.StreamEventRetry:
				// The failed attempt restarts its text from the beginning.
				if restart, _ := ev.Metadata["restart"].(bool); restart {
					buf.Reset()
				}
			}
			return nil
		})
		text = buf.String()
	} else {
		res, err = p.Generate(ctx, req)
	}
	if cerr := ctx.Err(); cerr != nil {
		return "", 0, 0, cerr
	}
	if err != nil {
		return "", 0, 0, err
	}
	if res == nil {
		return "", 0, 0, ErrEmpty
	}
	if strings.TrimSpace(text) == "" {
		text = res.Content
	}
	return text, res.Usage.InputTokens, res.Usage.OutputTokens, nil
}

// DecodeStrict decodes exactly one JSON object into v with unknown fields
// rejected and nothing but whitespace after it.
func DecodeStrict(text string, v any) error {
	text = strings.TrimSpace(text)
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	// Anything after the first value (another object, prose) is a failure.
	if int(dec.InputOffset()) != len(text) {
		return errors.New("trailing content")
	}
	return nil
}

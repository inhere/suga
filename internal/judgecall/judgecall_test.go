package judgecall

import (
	"context"
	"errors"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
)

type genP struct {
	res *api.GenerateResult
	err error
	req *api.GenerateRequest
}

func (p *genP) Name() string { return "gen" }
func (p *genP) Generate(_ context.Context, r *api.GenerateRequest) (*api.GenerateResult, error) {
	p.req = r
	return p.res, p.err
}

type streamP struct {
	events []api.StreamEvent
	res    *api.GenerateResult
}

func (p *streamP) Name() string { return "stream" }
func (p *streamP) Generate(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
	return nil, errors.New("Generate must not be called")
}
func (p *streamP) Stream(ctx context.Context, _ *api.GenerateRequest, emit api.StreamFunc) (*api.GenerateResult, error) {
	for _, ev := range p.events {
		if err := emit(ctx, ev); err != nil {
			return nil, err
		}
	}
	return p.res, nil
}

func TestCall(t *testing.T) {
	use := api.Usage{InputTokens: 4, OutputTokens: 2}
	delta := func(s string) api.StreamEvent { return api.StreamEvent{Kind: api.StreamEventTextDelta, Delta: s} }
	retry := func(r bool) api.StreamEvent {
		return api.StreamEvent{Kind: api.StreamEventRetry, Metadata: map[string]any{"restart": r}}
	}

	t.Run("generate", func(t *testing.T) {
		p := &genP{res: &api.GenerateResult{Content: "hi", Usage: use}}
		text, in, out, err := Call(context.Background(), p, "sys", "usr", 77)
		assert.NoErr(t, err)
		assert.Eq(t, "hi", text)
		assert.Eq(t, 4, in)
		assert.Eq(t, 2, out)
		assert.Eq(t, "sys", p.req.System)
		assert.Eq(t, 77, p.req.MaxTokens)
		assert.Eq(t, "usr", p.req.Messages[0].Content)
	})
	t.Run("stream restart", func(t *testing.T) {
		p := &streamP{events: []api.StreamEvent{delta("bad"), retry(true), delta("ok")}, res: &api.GenerateResult{Usage: use}}
		text, _, _, err := Call(context.Background(), p, "s", "u", 1)
		assert.NoErr(t, err)
		assert.Eq(t, "ok", text)
	})
	t.Run("stream keep on non-restart", func(t *testing.T) {
		p := &streamP{events: []api.StreamEvent{delta("a"), retry(false), delta("b")}, res: &api.GenerateResult{Usage: use}}
		text, _, _, err := Call(context.Background(), p, "s", "u", 1)
		assert.NoErr(t, err)
		assert.Eq(t, "ab", text)
	})
	t.Run("content fallback", func(t *testing.T) {
		p := &streamP{res: &api.GenerateResult{Content: "c", Usage: use}}
		text, _, _, err := Call(context.Background(), p, "s", "u", 1)
		assert.NoErr(t, err)
		assert.Eq(t, "c", text)
	})
	t.Run("nil result", func(t *testing.T) {
		text, in, out, err := Call(context.Background(), &genP{}, "s", "u", 1)
		assert.True(t, errors.Is(err, ErrEmpty))
		assert.Eq(t, "", text)
		assert.Eq(t, 0, in+out)
	})
	t.Run("provider error", func(t *testing.T) {
		boom := errors.New("boom")
		_, _, _, err := Call(context.Background(), &genP{err: boom}, "s", "u", 1)
		assert.True(t, errors.Is(err, boom))
	})
	t.Run("cancelled ctx", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, _, err := Call(ctx, &genP{res: &api.GenerateResult{Content: "x"}}, "s", "u", 1)
		assert.Eq(t, context.Canceled, err)
	})
}

func TestDecodeStrict(t *testing.T) {
	type v struct {
		A string `json:"a"`
	}
	t.Run("ok with whitespace", func(t *testing.T) {
		var x v
		assert.NoErr(t, DecodeStrict(" {\"a\":\"1\"}\n", &x))
		assert.Eq(t, "1", x.A)
	})
	for name, in := range map[string]string{
		"trailing": `{"a":"1"} x`,
		"two":      `{"a":"1"}{"a":"2"}`,
		"unknown":  `{"a":"1","b":2}`,
		"not json": `hello`,
	} {
		t.Run(name, func(t *testing.T) {
			var x v
			assert.Err(t, DecodeStrict(in, &x))
		})
	}
}

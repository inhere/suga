package stalljudge

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
)

type genProvider struct {
	reply string
	err   error
	req   *api.GenerateRequest
}

func (p *genProvider) Name() string { return "fake" }
func (p *genProvider) Generate(_ context.Context, req *api.GenerateRequest) (*api.GenerateResult, error) {
	p.req = req
	if p.err != nil {
		return nil, p.err
	}
	return &api.GenerateResult{Content: p.reply, Usage: api.Usage{InputTokens: 11, OutputTokens: 7}}, nil
}

type blockingProvider struct{}

func (blockingProvider) Name() string { return "block" }
func (blockingProvider) Generate(ctx context.Context, _ *api.GenerateRequest) (*api.GenerateResult, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func sampleInput() Input {
	return Input{
		UserRequest: "实现 T5 并写单测",
		AnswerTail:  "已完成 T4。写 T5 单测。",
		ToolCount:   7,
		LastTools:   []ToolCall{{Name: "edit_file", OK: true}, {Name: "shell_exec", OK: false}},
	}
}

func TestJudgeVerdicts(t *testing.T) {
	for _, d := range []string{DecisionContinue, DecisionDone, DecisionWait} {
		t.Run(d, func(t *testing.T) {
			p := &genProvider{reply: `{"decision":"` + d + `","reason":"因为"}`}
			v, err := Judge(context.Background(), p, sampleInput())
			assert.NoErr(t, err)
			assert.Eq(t, d, v.Decision)
			assert.Eq(t, "因为", v.Reason)
			assert.Eq(t, 11, v.InTokens)
			assert.Eq(t, 7, v.OutTokens)
		})
	}
}

func TestJudgeStrictParse(t *testing.T) {
	for name, reply := range map[string]string{
		"extra field":      `{"decision":"continue","reason":"x","more":1}`,
		"trailing text":    `{"decision":"continue","reason":"x"} ok`,
		"unknown decision": `{"decision":"allow","reason":"x"}`,
		"missing reason":   `{"decision":"continue"}`,
		"not json":         "continue",
		"fenced":           "```json\n{\"decision\":\"done\",\"reason\":\"x\"}\n```",
	} {
		t.Run(name, func(t *testing.T) {
			v, err := Judge(context.Background(), &genProvider{reply: reply}, sampleInput())
			assert.True(t, errors.Is(err, ErrParse))
			// usage still comes back for the caller to record
			assert.Eq(t, 11, v.InTokens)
		})
	}
	t.Run("nil result", func(t *testing.T) {
		_, err := Judge(context.Background(), nilProvider{}, sampleInput())
		assert.True(t, errors.Is(err, ErrParse))
	})
}

type nilProvider struct{}

func (nilProvider) Name() string { return "nil" }
func (nilProvider) Generate(context.Context, *api.GenerateRequest) (*api.GenerateResult, error) {
	return nil, nil
}

func TestJudgePrompt(t *testing.T) {
	t.Run("secrets are redacted", func(t *testing.T) {
		in := sampleInput()
		in.UserRequest = "deploy with api_key=sk-test-123"
		in.AnswerTail = "set api_key=sk-test-123 then continue"
		p := &genProvider{reply: `{"decision":"done","reason":"x"}`}
		_, err := Judge(context.Background(), p, in)
		assert.NoErr(t, err)
		assert.False(t, strings.Contains(p.req.System+p.req.Messages[0].Content, "sk-test-123"))
	})
	t.Run("long input is cut", func(t *testing.T) {
		in := sampleInput()
		in.UserRequest = strings.Repeat("请", 5000)
		in.AnswerTail = strings.Repeat("a", 3000) + "END"
		in.LastTools = nil
		for i := 0; i < 9; i++ {
			in.LastTools = append(in.LastTools, ToolCall{Name: "tool" + string(rune('A'+i)), OK: true})
		}
		p := &genProvider{reply: `{"decision":"done","reason":"x"}`}
		_, err := Judge(context.Background(), p, in)
		assert.NoErr(t, err)
		msg := p.req.Messages[0].Content
		assert.True(t, len(msg) < 2300+1200)
		assert.True(t, strings.Contains(msg, "END"))
		assert.StrContains(t, msg, "已截断")
		assert.StrContains(t, msg, "toolI")
		assert.False(t, strings.Contains(msg, "toolD"))
		assert.StrContains(t, msg, "共 7 次")
	})
	t.Run("system first line is the marker", func(t *testing.T) {
		p := &genProvider{reply: `{"decision":"done","reason":"x"}`}
		_, err := Judge(context.Background(), p, sampleInput())
		assert.NoErr(t, err)
		assert.Eq(t, Marker, strings.SplitN(p.req.System, "\n", 2)[0])
		assert.Eq(t, 2048, p.req.MaxTokens)
	})
}

func TestJudgeCtx(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Judge(ctx, blockingProvider{}, sampleInput())
	assert.Eq(t, context.Canceled, err)
}

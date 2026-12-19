// Package judgecall is the provider-call half shared by the small-model
// judges (originjudge, stalljudge): send one system+user request, collect the
// reply text with its usage, and decode a strict single JSON object. Prompts
// and decision rules stay with each judge.
package judgecall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/redact"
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

// DecodeCall sends system+user through Call and decodes the reply with parse.
// An empty reply becomes parseErr with "empty result"; a parse error is
// returned with the call's usage, so the caller decides whether to keep it.
// A cancelled ctx returns ctx.Err().
func DecodeCall[T any](ctx context.Context, p api.Provider, system, user string, maxTokens int, parse func(string) (T, error), parseErr error) (v T, in, out int, err error) {
	text, in, out, err := Call(ctx, p, system, user, maxTokens)
	if err != nil {
		if errors.Is(err, ErrEmpty) {
			var zero T
			return zero, 0, 0, fmt.Errorf("%w: empty result", parseErr)
		}
		return v, 0, 0, err
	}
	v, err = parse(text)
	return v, in, out, err
}

// RequestText is the trusted user request of a judge prompt: trimmed, redacted
// and cut to max bytes; an empty request becomes "未知".
func RequestText(userRequest string, max int) string {
	request := strings.TrimSpace(redact.Secrets(userRequest))
	if request == "" {
		request = "未知"
	}
	return Truncate(request, max)
}

// Truncate cuts s to at most max bytes on a rune boundary, marking the cut.
func Truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…[已截断]"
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

// QuestionID is the id of the one question a decision request carries.
const QuestionID = "q"

// ProbTolerance is how far the probabilities of an answer may sum from 1
// before the answer is rejected as unrecognisable (design 2026-12-04).
const ProbTolerance = 0.02

// ErrUnrecognized marks a System One answer that fails validation: the host
// must not map it to a verdict and falls back to the chat judge instead.
var ErrUnrecognized = errors.New("judgecall: unrecognized decision answer")

// Decider is the System One call the judges need; *llm.DecisionClient
// implements it, tests use a fake.
type Decider interface {
	Decide(ctx context.Context, req llm.DecisionRequest) (llm.DecisionResponse, error)
}

// Decide sends one choice question about state to the decision model and
// returns that question's answer with the call's usage. A response with any
// answer other than QuestionID, a missing one, or one whose type is not the
// question's returns ErrUnrecognized.
func Decide(ctx context.Context, d Decider, model string, state map[string]any, q llm.DecisionQuestion) (ans llm.DecisionAnswer, in, out int, err error) {
	res, err := d.Decide(ctx, llm.DecisionRequest{
		Model:     model,
		State:     state,
		Questions: map[string]llm.DecisionQuestion{QuestionID: q},
	})
	if err != nil {
		return llm.DecisionAnswer{}, 0, 0, err
	}
	if len(res.Answers) != 1 {
		return llm.DecisionAnswer{}, res.InputTokens, res.OutputTokens, fmt.Errorf("%w: %d answers", ErrUnrecognized, len(res.Answers))
	}
	a, ok := res.Answers[QuestionID]
	if !ok {
		return llm.DecisionAnswer{}, res.InputTokens, res.OutputTokens, fmt.Errorf("%w: answer for another question", ErrUnrecognized)
	}
	if a.Type != q.Type {
		return llm.DecisionAnswer{}, res.InputTokens, res.OutputTokens, fmt.Errorf("%w: answer type %q, want %q", ErrUnrecognized, a.Type, q.Type)
	}
	return a, res.InputTokens, res.OutputTokens, nil
}

// ValidateChoice checks a choice answer against the question's options and
// returns its probabilities. It fails (ErrUnrecognized) unless: the type is
// choice; the choice is one of options; every option has a probability and no
// other id appears; each probability is finite and within [0,1]; and they sum
// to 1 within ProbTolerance. Judges map only a validated answer to a verdict.
func ValidateChoice(ans llm.DecisionAnswer, options map[string]string) (map[string]float64, error) {
	if ans.Type != "choice" {
		return nil, fmt.Errorf("%w: type %q", ErrUnrecognized, ans.Type)
	}
	if _, ok := options[ans.Choice]; !ok {
		return nil, fmt.Errorf("%w: choice %q is not an option", ErrUnrecognized, ans.Choice)
	}
	if len(ans.Probabilities) != len(options) {
		return nil, fmt.Errorf("%w: %d probabilities for %d options", ErrUnrecognized, len(ans.Probabilities), len(options))
	}
	sum := 0.0
	for id := range options {
		p, ok := ans.Probabilities[id]
		if !ok {
			return nil, fmt.Errorf("%w: no probability for %q", ErrUnrecognized, id)
		}
		if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1 {
			return nil, fmt.Errorf("%w: probability of %q is %v", ErrUnrecognized, id, p)
		}
		sum += p
	}
	if math.Abs(sum-1) > ProbTolerance {
		return nil, fmt.Errorf("%w: probabilities sum to %v", ErrUnrecognized, sum)
	}
	probs := make(map[string]float64, len(options))
	for id := range options {
		probs[id] = ans.Probabilities[id]
	}
	return probs, nil
}

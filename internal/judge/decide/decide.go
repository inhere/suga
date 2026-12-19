// Package decide is the domain of "suga decide": a caller-supplied single-choice
// (or scoring) question about some material, asked of the decision model
// (System One) first and of the chat judge as the fallback (design
// 2026-12-05-decide-command). It validates and normalizes the request,
// scrubs the material, builds the System One question, maps an answer to a
// Result (threshold override, expected score) and runs the chat judge. It
// only builds, validates and maps; choosing models, timeouts and the fallback
// order is wiring's job, so the package must not import internal/wiring,
// internal/cli or pkg/sugasdk (layering_test.go).
package decide

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

// Limits of a request.
const (
	// MaxStateBytes caps the serialized material after redaction. A longer
	// material is rejected, never cut: cutting would change what is judged.
	MaxStateBytes = 32 << 10
	// MinOptions and MaxOptions bound the options of a single-choice request.
	MinOptions = 2
	MaxOptions = 8
	// ScoreLimit is the highest score a scoring request may use (0..10).
	ScoreLimit = 10
)

// API values of Result.API.
const (
	APISystemOne = "systemone"
	APIChat      = "chat"
)

// DecidedBy values of Result.DecidedBy.
const (
	// DecidedByModel: the model chose the option (decision model or chat judge).
	DecidedByModel = "model"
	// DecidedByThreshold: the decision model's probability of its choice was
	// below MinProb, so the choice became Else.
	DecidedByThreshold = "threshold"
)

// ErrInvalid marks a request error (exit code 2 of the command): every error
// Normalize returns wraps it, and no model has been called.
var ErrInvalid = errors.New("decide: invalid request")

// ErrNoAnswer marks a chat judge reply that is not a valid choice.
var ErrNoAnswer = errors.New("decide: reply is not a valid choice")

// idPattern is the rule of an option id.
var idPattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// Option is one choice: an id the result carries back and a one-line meaning.
type Option struct {
	ID, Desc string
}

// ScoreRange is the integer interval of a scoring request, both ends included.
type ScoreRange struct {
	Min, Max int
}

// Request is one decision. Question is the trusted instruction (what to judge
// and by which standard); State is the material being judged and is treated as
// untrusted data. With Score set the request is a scoring one: every score of
// the range is an option, Options only overrides the descriptions (anchors).
// Call Normalize once before any other method.
type Request struct {
	Question string
	Options  []Option
	State    map[string]any
	// MinProb and Else: when the decision model's probability of its choice is
	// below MinProb the result is Else. Both or neither; not with Score.
	MinProb float64
	Else    string
	Score   *ScoreRange
	// NoFallback is read by the caller that owns the fallback chain; the
	// domain only carries it.
	NoFallback bool

	// normalized is set by a successful Normalize, which makes a second call a
	// no-op: the layers that call it (the command, the SDK, wiring) each
	// validate defensively, and scrubbing twice would re-scrub colliding keys.
	normalized bool
}

// Result is the outcome of one decision and the JSON line of `suga decide
// --json`. Probs is null for a chat judge answer, threshold_checked is only
// present when a threshold was set, score and score_range only for scoring.
type Result struct {
	Choice           string             `json:"choice"`
	DecidedBy        string             `json:"decided_by"`
	ThresholdChecked *bool              `json:"threshold_checked,omitempty"`
	Probs            map[string]float64 `json:"probs"`
	Score            *float64           `json:"score,omitempty"`
	ScoreRange       []int              `json:"score_range,omitempty"`
	API              string             `json:"api"`
	Fallback         string             `json:"fallback"`
	Reason           string             `json:"reason"`
	MS               int64              `json:"ms"`
	InTokens         int                `json:"in_tokens"`
	OutTokens        int                `json:"out_tokens"`
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Normalize validates the request and prepares it for use, in this order:
// scoring options are generated, the question and options are checked, the
// threshold is checked, the material is scrubbed, and the scrubbed material is
// measured. It rewrites Options (scoring) and State in place. Every error wraps
// ErrInvalid.
func (r *Request) Normalize() error {
	if r.normalized {
		return nil
	}
	scoring := r.Score != nil
	if scoring {
		if err := r.buildScoreOptions(); err != nil {
			return err
		}
	}
	if strings.TrimSpace(r.Question) == "" {
		return invalidf("question is empty")
	}
	if !scoring && (len(r.Options) < MinOptions || len(r.Options) > MaxOptions) {
		return invalidf("need %d-%d options, got %d", MinOptions, MaxOptions, len(r.Options))
	}
	seen := make(map[string]bool, len(r.Options))
	for _, o := range r.Options {
		if !idPattern.MatchString(o.ID) {
			return invalidf("option id %q must match [a-z0-9_-]{1,32}", o.ID)
		}
		if seen[o.ID] {
			return invalidf("duplicate option id %q", o.ID)
		}
		seen[o.ID] = true
		if strings.TrimSpace(o.Desc) == "" {
			return invalidf("option %q has no description", o.ID)
		}
	}
	if err := r.checkThreshold(seen); err != nil {
		return err
	}
	if err := r.scrubState(); err != nil {
		return err
	}
	r.normalized = true
	return nil
}

// checkThreshold validates MinProb/Else against the option ids. They are a
// pair, Else must be an option, and scoring has no threshold (the caller
// compares the score itself).
func (r *Request) checkThreshold(ids map[string]bool) error {
	has := r.MinProb != 0 || r.Else != ""
	if r.Score != nil {
		if has {
			return invalidf("a threshold (min-prob, else) cannot be combined with scoring")
		}
		return nil
	}
	if !has {
		return nil
	}
	if math.IsNaN(r.MinProb) || r.MinProb <= 0 || r.MinProb > 1 {
		return invalidf("min-prob %v must be in (0, 1]", r.MinProb)
	}
	if r.Else == "" {
		return invalidf("min-prob needs an else option")
	}
	if !ids[r.Else] {
		return invalidf("else %q is not an option", r.Else)
	}
	return nil
}

// DecisionQuestion is the System One question: a choice over the options. A
// scoring request appends the range and its direction to the instructions, so
// the model does not depend on the order of the options.
func (r Request) DecisionQuestion() llm.DecisionQuestion {
	instructions := r.Question
	if r.Score != nil {
		instructions += "\n" + scoreInstruction(*r.Score)
	}
	return llm.DecisionQuestion{Type: "choice", Instructions: instructions, Options: r.optionMap()}
}

// DecisionState is the material to send: redacted and measured by Normalize.
func (r Request) DecisionState() map[string]any {
	if r.State == nil {
		return map[string]any{}
	}
	return r.State
}

func (r Request) optionMap() map[string]string {
	m := make(map[string]string, len(r.Options))
	for _, o := range r.Options {
		m[o.ID] = o.Desc
	}
	return m
}

// FromDecision validates a System One answer for r and maps it to a Result.
// An invalid answer returns an error wrapping judgecall.ErrUnrecognized and no
// Result content (the caller falls back). A single-choice answer below MinProb
// becomes Else (decided_by=threshold); a scoring one gets the expected score.
// The caller fills API-independent fields it owns (MS, tokens, Fallback).
func FromDecision(r Request, ans llm.DecisionAnswer) (Result, error) {
	probs, err := judgecall.ValidateChoice(ans, r.optionMap())
	if err != nil {
		return Result{}, err
	}
	res := Result{Choice: ans.Choice, DecidedBy: DecidedByModel, Probs: probs, API: APISystemOne}
	if r.Score != nil {
		fillScore(&res, *r.Score, probs)
		return res, nil
	}
	if r.MinProb > 0 {
		checked := true
		res.ThresholdChecked = &checked
		if probs[ans.Choice] < r.MinProb {
			res.Choice, res.DecidedBy = r.Else, DecidedByThreshold
		}
	}
	return res, nil
}

// scrubState replaces r.State with its scrubbed copy and checks its size. Three
// layers, because each sees what the others cannot:
//  1. keys go through redact.Secrets (a key can carry a secret) and keys that
//     collide after that get "#2", "#3" suffixes instead of overwriting;
//  2. string values go through redact.Secrets one by one, and a string under a
//     secret-looking key ("api_key": "...") is replaced, because the value
//     alone does not show it is a secret;
//  3. the serialization as a whole goes through redact.Secrets once more. It
//     is adopted only while it still is a JSON object: the pattern may eat the
//     closing quote of a value that layers 1 and 2 already masked, and the
//     material then stays as layers 1 and 2 left it.
//
// The size limit applies to the final serialization, in bytes.
func (r *Request) scrubState() error {
	if len(r.State) == 0 {
		r.State = map[string]any{}
		return nil
	}
	// A JSON round trip first, so that any Go value of the caller (typed maps,
	// structs) becomes plain JSON data the walk below understands.
	raw, err := marshalPlain(r.State)
	if err != nil {
		return invalidf("state is not valid JSON data: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var plain map[string]any
	if err := dec.Decode(&plain); err != nil {
		return invalidf("state must be a JSON object: %v", err)
	}
	scrubbed := scrubMap(plain)
	out, err := marshalPlain(scrubbed)
	if err != nil {
		return invalidf("state is not valid JSON data: %v", err)
	}
	if whole := redact.Secrets(string(out)); whole != string(out) {
		var again map[string]any
		d := json.NewDecoder(strings.NewReader(whole))
		d.UseNumber()
		if d.Decode(&again) == nil && !d.More() {
			scrubbed, out = again, []byte(whole)
		}
	}
	if len(out) > MaxStateBytes {
		return invalidf("state is %d bytes after redaction, the limit is %d", len(out), MaxStateBytes)
	}
	r.State = scrubbed
	return nil
}

// marshalPlain is json.Marshal without HTML escaping, so the measured size is
// the size of what is sent.
func marshalPlain(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func scrubAny(v any) any {
	switch x := v.(type) {
	case string:
		return redact.Secrets(x)
	case map[string]any:
		return scrubMap(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = scrubAny(e)
		}
		return out
	default:
		return v
	}
}

// scrubMap copies m with scrubbed keys and values. Keys are visited in sorted
// order so which of two colliding keys keeps the plain name does not depend on
// map iteration.
func scrubMap(m map[string]any) map[string]any {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make(map[string]any, len(m))
	for _, k := range keys {
		nk := redact.Secrets(k)
		if _, taken := out[nk]; taken {
			for i := 2; ; i++ {
				cand := fmt.Sprintf("%s#%d", nk, i)
				if _, used := out[cand]; !used {
					nk = cand
					break
				}
			}
		}
		if _, ok := m[k].(string); ok && secretKey(k) {
			out[nk] = "[REDACTED]"
			continue
		}
		out[nk] = scrubAny(m[k])
	}
	return out
}

// secretKey reports whether a string value under key would be masked by
// redact.Secrets when written as `"key":"value"`, the shape of the pattern for
// keys such as api_key, token, password.
func secretKey(key string) bool {
	kb, err := json.Marshal(key)
	if err != nil {
		return false
	}
	probe := string(kb) + `:"x"`
	return redact.Secrets(probe) != probe
}

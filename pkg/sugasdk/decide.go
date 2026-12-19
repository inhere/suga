package sugasdk

// Decisions: one caller-supplied question answered by the decision model
// (System One) with the chat judge as the fallback, the same implementation the
// `suga decide` command uses (design 2026-12-05-decide-command).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/inhere/suga/internal/judge/decide"
	"github.com/inhere/suga/internal/wiring"
)

// ErrDecideInvalid marks a DecideRequest the domain rejects: a bad question,
// options, threshold, score range or material. It is the SDK counterpart of the
// command's exit code 2; every parameter error satisfies it (together with
// decide.ErrInvalid), and no model has been called. Every other Decide error is
// a failure of the decision itself (exit code 1).
var ErrDecideInvalid = errors.New("sugasdk: invalid decide request")

// decideFn is what Engine.Decide calls; tests replace it to script the domain
// answer. Production code never reassigns it.
var decideFn = wiring.Decide

// DecideOption is one choice of a decision: an id the result carries back and a
// one-line meaning.
type DecideOption struct {
	ID, Desc string
}

// DecideRequest is one decision. Question is the trusted instruction (what to
// judge and by which standard); State is the material being judged (one message,
// a PR description, a task output) and is treated as untrusted data, so any
// background the question needs belongs in Question. With ScoreMax > 0 the
// request is a scoring one: every score of ScoreMin..ScoreMax is an option and
// Options only overrides the description of a score (an anchor).
type DecideRequest struct {
	Question string
	Options  []DecideOption
	State    map[string]any
	// MinProb and Else: when the decision model's probability of its choice is
	// below MinProb the result becomes Else. Both or neither, not with scoring.
	MinProb float64
	Else    string
	// ScoreMin and ScoreMax are the integer interval of a scoring request (both
	// ends included, 0 <= min < max <= 10). ScoreMax > 0 selects scoring mode;
	// a value of 0 keeps the single-choice mode.
	ScoreMin, ScoreMax int
	// NoFallback refuses the chat judge: a decision model that is not configured
	// or fails makes Decide fail instead of answering in another way.
	NoFallback bool
	// Timeout bounds the whole decision, both paths included (0 = 30s).
	Timeout time.Duration
}

// DecideResult is the outcome of one decision: the choice, the path that made it
// and the numbers of that call. Its fields and JSON tags are those of the
// command's `suga decide --json` line. Probs is nil when the chat judge answered;
// ThresholdChecked is only set when a threshold was requested; Score and
// ScoreRange only exist for a scoring request.
type DecideResult struct {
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

// Decide answers req: one single-choice question, or a scoring one when
// req.ScoreMax is set, without opening a session and without writing to the
// store.
//
// The models come from the loaded configuration: models.decision (System One)
// first, then the chat judge (models.judge, else the compact model, else the
// main model). EngineOptions.Model / SessionOptions.Model do not apply here -
// they pick the main model of a session, which a decision is not.
//
// A parameter error wraps ErrDecideInvalid (and decide.ErrInvalid) and no model
// has been called. Every other failure returns the Result too, carrying API (the
// path last tried), Fallback (why the decision model did not answer) and MS, so
// the caller can record the attempt; whether to accept it is the caller's call,
// as is the meaning of ThresholdChecked=false (a chat judge answer has no
// probabilities to compare with MinProb).
func (e *Engine) Decide(ctx context.Context, req DecideRequest) (DecideResult, error) {
	res, err := decideFn(ctx, req.internal(), req.Timeout)
	out := convertDecideResult(res)
	if err != nil {
		if errors.Is(err, decide.ErrInvalid) {
			return out, fmt.Errorf("%w: %w", ErrDecideInvalid, err)
		}
		return out, err
	}
	return out, nil
}

// internal converts the public request into the domain one. The material map is
// handed over as is: the domain copies what it needs (it scrubs into a new map).
func (r DecideRequest) internal() decide.Request {
	req := decide.Request{Question: r.Question, State: r.State, MinProb: r.MinProb, Else: r.Else, NoFallback: r.NoFallback}
	if len(r.Options) > 0 {
		req.Options = make([]decide.Option, len(r.Options))
		for i, o := range r.Options {
			req.Options[i] = decide.Option{ID: o.ID, Desc: o.Desc}
		}
	}
	// ScoreMax > 0 is the scoring mode: ScoreMax alone says so, ScoreMin without
	// it stays a single-choice request (a score of 0 is a valid lower end).
	if r.ScoreMax > 0 {
		req.Score = &decide.ScoreRange{Min: r.ScoreMin, Max: r.ScoreMax}
	}
	return req
}

// convertDecideResult maps the domain result field by field. The pointer, map
// and slice fields are shared: the domain result is a value nothing writes to
// after Decide returns.
func convertDecideResult(res decide.Result) DecideResult {
	return DecideResult{
		Choice:           res.Choice,
		DecidedBy:        res.DecidedBy,
		ThresholdChecked: res.ThresholdChecked,
		Probs:            res.Probs,
		Score:            res.Score,
		ScoreRange:       res.ScoreRange,
		API:              res.API,
		Fallback:         res.Fallback,
		Reason:           res.Reason,
		MS:               res.MS,
		InTokens:         res.InTokens,
		OutTokens:        res.OutTokens,
	}
}

package decide

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// buildScoreOptions replaces r.Options with one option per score of the range
// (id = the score as a decimal string). The options the caller gave only
// override the description of a score (an anchor, e.g. "1=missing key info"):
// the id must be a score of the range and may appear once. Any number of
// anchors is allowed; the 8-option limit of single choice does not apply.
func (r *Request) buildScoreOptions() error {
	sr := *r.Score
	if sr.Min < 0 || sr.Max > ScoreLimit || sr.Min >= sr.Max {
		return invalidf("score range %d..%d must satisfy 0 <= min < max <= %d", sr.Min, sr.Max, ScoreLimit)
	}
	anchors := make(map[int]string, len(r.Options))
	for _, o := range r.Options {
		n, err := strconv.Atoi(o.ID)
		// Itoa(n) != id rejects "03", "+3" and the like: ids stay canonical.
		if err != nil || strconv.Itoa(n) != o.ID {
			return invalidf("score option id %q is not an integer", o.ID)
		}
		if n < sr.Min || n > sr.Max {
			return invalidf("score option %d is outside %d..%d", n, sr.Min, sr.Max)
		}
		if _, dup := anchors[n]; dup {
			return invalidf("duplicate option id %q", o.ID)
		}
		if strings.TrimSpace(o.Desc) == "" {
			return invalidf("option %q has no description", o.ID)
		}
		anchors[n] = o.Desc
	}
	opts := make([]Option, 0, sr.Max-sr.Min+1)
	for n := sr.Min; n <= sr.Max; n++ {
		desc, ok := anchors[n]
		if !ok {
			desc = fmt.Sprintf("%d分（%d 最差，%d 最好）", n, sr.Min, sr.Max)
		}
		opts = append(opts, Option{ID: strconv.Itoa(n), Desc: desc})
	}
	r.Options = opts
	return nil
}

// scoreInstruction is the sentence appended to the question of a scoring
// request: range and direction, so no option order has to carry them.
func scoreInstruction(sr ScoreRange) string {
	return fmt.Sprintf("按 %d–%d 打分，%d 最差，%d 最好", sr.Min, sr.Max, sr.Min, sr.Max)
}

// fillScore sets the scoring fields of res from a validated answer: Choice is
// the score with the highest probability (a tie goes to the lower score, the
// conservative one), Score the expected score sum(score*p)/sum(p) rounded to
// two decimals. Dividing by the sum normalizes an answer whose probabilities
// add up to 0.98 (inside judgecall.ProbTolerance).
func fillScore(res *Result, sr ScoreRange, probs map[string]float64) {
	var weighted, total float64
	best, bestP := sr.Min, -1.0
	for n := sr.Min; n <= sr.Max; n++ { // ascending: a tie keeps the lower score
		p := probs[strconv.Itoa(n)]
		weighted += float64(n) * p
		total += p
		if p > bestP {
			best, bestP = n, p
		}
	}
	score := math.Round(weighted/total*100) / 100
	res.Choice = strconv.Itoa(best)
	res.Score = &score
	res.ScoreRange = []int{sr.Min, sr.Max}
}

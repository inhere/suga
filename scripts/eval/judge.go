package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// judgeMinVariants and judgeMaxVariants bound the candidates of one blind
// judgement: `suga decide` takes 2..8 options.
const (
	judgeMinVariants = 2
	judgeMaxVariants = 8
)

// judgeHome is the SUGA_HOME of the judge, under the output directory.
func judgeHome(out string) string { return filepath.Join(out, "judge-home") }

// judgePreflight checks the --judge preconditions before any result is
// written: the variant count, a config source for the judge, a judge-home with
// a config.yaml and a suga binary that has `decide`. Any failure is an
// argument error, never a silent skip.
func judgePreflight(o options) error {
	if n := len(o.variants); n < judgeMinVariants || n > judgeMaxVariants {
		return fmt.Errorf("--judge needs %d..%d variants, got %d", judgeMinVariants, judgeMaxVariants, n)
	}
	if o.judgeConfigFrom == "" {
		return errors.New("--judge needs a judge config source: give --config-from or --judge-config-from")
	}
	home := judgeHome(o.out)
	if err := os.MkdirAll(home, 0o755); err != nil {
		return fmt.Errorf("judge-home: %w", err)
	}
	// writeConfig does not create the directory and always writes config.yaml
	// on success, so a source dir without config.yaml fails right here.
	if err := writeConfig(home, o.judgeConfigFrom, 0, nil); err != nil {
		return fmt.Errorf("judge-home config.yaml: %w", err)
	}
	bin, err := filepath.Abs(o.bin)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := runCmd(ctx, bin, []string{"decide", "--help"}, home, isolatedEnv(home)); err != nil {
		return fmt.Errorf("--judge: this suga binary cannot run `decide --help` (too old?): %w", err)
	}
	return nil
}

// judgeSeedTag versions the shuffle seed: changing the algorithm means a new tag.
const judgeSeedTag = "eval-judge-v1"

// judgeMissing is the text of a candidate that delivered nothing; it takes part
// in the judgement (a crashed variant counts against itself).
const judgeMissing = "[无回答]"

// judgeQuestion is the trusted instruction of every judgement: the order of
// the criteria. The answers themselves only travel in the --state-file
// material, never in the question or the option descriptions.
const judgeQuestion = "先看是否交付了任务要的东西，再看形状是否符合任务要求，再看是否符合任务提示词中给出的要求和材料，最后看内部是否自洽；长度和措辞打磨不是优点；[无回答]视为未交付。选出最好的候选。"

// judgeTimeout bounds one `suga decide` call from the eval side; it is above
// decide's own --timeout (60s), so decide reports its own timeout first. A var
// so the test can shorten it.
var judgeTimeout = 90 * time.Second

// judgeRow is one judge.jsonl line. Winner and API are pointers without
// omitempty: a failed judgement writes them as explicit nulls.
type judgeRow struct {
	Task      string             `json:"task"`
	Round     int                `json:"round"`
	K         int                `json:"k"`
	Order     map[string]string  `json:"order"`
	Winner    *string            `json:"winner"`
	Missing   []string           `json:"missing"`
	Probs     map[string]float64 `json:"probs,omitempty"`
	DecidedBy string             `json:"decided_by,omitempty"`
	API       *string            `json:"api"`
	Fallback  string             `json:"fallback,omitempty"`
	Ms        int64              `json:"ms,omitempty"`
	InTokens  int                `json:"in_tokens,omitempty"`
	OutTokens int                `json:"out_tokens,omitempty"`
	Error     string             `json:"error,omitempty"`
	Code      int                `json:"code,omitempty"`
}

// judgeOutcome is the part of `suga decide --json` the eval reads: the success
// fields and, on failure, error and code (the two shapes share one struct).
type judgeOutcome struct {
	Choice    string             `json:"choice"`
	DecidedBy string             `json:"decided_by"`
	Probs     map[string]float64 `json:"probs"`
	API       string             `json:"api"`
	Fallback  string             `json:"fallback"`
	Ms        int64              `json:"ms"`
	InTokens  int                `json:"in_tokens"`
	OutTokens int                `json:"out_tokens"`
	Error     string             `json:"error"`
	Code      int                `json:"code"`
}

// judgeOrder returns the variant behind c1..ck: the names sorted first (so the
// result does not depend on the --variant order), then shuffled by a PCG seeded
// from sha256("<task>|<round>|<k>|eval-judge-v1"), so reruns agree.
func judgeOrder(task string, round int, names []string) []string {
	order := append([]string{}, names...)
	sort.Strings(order)
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%d|%s", task, round, len(order), judgeSeedTag))
	rng := rand.New(rand.NewPCG(binary.BigEndian.Uint64(sum[:8]), binary.BigEndian.Uint64(sum[8:16])))
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	return order
}

// judgeCandidateMissing reports whether r delivered nothing usable: an empty
// answer, a runner-side failure or a failed turn. r.Error is not used: it is
// also set when only the stats collection failed and the answer is complete.
func judgeCandidateMissing(r Result) bool {
	return strings.TrimSpace(r.Answer) == "" || r.runFailed
}

// runJudge judges every (task, round) of results once and writes
// <out>/judge.jsonl, one row per group. A group whose judge fails gets a null
// winner; only a failure to write the file is an error.
func runJudge(o *options, bin string, tasks []*Task, variants []*Variant, results []Result) ([]judgeRow, error) {
	names := make([]string, 0, len(variants))
	for _, v := range variants {
		names = append(names, v.Name)
	}
	home := judgeHome(o.out)
	f, err := os.Create(filepath.Join(o.out, "judge.jsonl"))
	if err != nil {
		return nil, err
	}
	enc := json.NewEncoder(f)
	var rows []judgeRow
	for _, t := range tasks {
		for round := 1; round <= o.repeat; round++ {
			byVariant := map[string]Result{}
			for _, r := range results {
				if r.Task == t.Name && r.Repeat == round {
					byVariant[r.Variant] = r
				}
			}
			if len(byVariant) == 0 {
				continue
			}
			row := judgeGroup(bin, home, t, round, names, byVariant)
			rows = append(rows, row)
			if err := enc.Encode(row); err != nil {
				f.Close()
				return nil, err
			}
		}
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	fmt.Printf("judge: %s\n", filepath.Join(o.out, "judge.jsonl"))
	return rows, nil
}

// judgeGroup runs one blind judgement over the candidates of a (task, round).
func judgeGroup(bin, home string, t *Task, round int, names []string, byVariant map[string]Result) judgeRow {
	order := judgeOrder(t.Name, round, names)
	row := judgeRow{Task: t.Name, Round: round, K: len(order), Order: map[string]string{}, Missing: []string{}}
	candidates := map[string]string{}
	args := []string{"decide", "--json", "-q", judgeQuestion}
	ids := map[string]string{} // c1.. -> variant
	for i, name := range order {
		id := fmt.Sprintf("c%d", i+1)
		ids[id] = name
		row.Order[id] = name
		r, ok := byVariant[name]
		if !ok || judgeCandidateMissing(r) {
			candidates[id] = judgeMissing
			row.Missing = append(row.Missing, name)
		} else {
			candidates[id] = r.Answer
		}
		args = append(args, "--option", fmt.Sprintf("%s=候选 %d", id, i+1))
	}
	sort.Strings(row.Missing)
	args = append(args, "--state-file", "-", "--timeout", "60s")
	material, err := json.Marshal(map[string]any{"task": strings.Join(t.Turns(), "\n\n"), "candidates": candidates})
	if err != nil {
		row.Error = "material: " + err.Error()
		return row
	}

	stdout, code, runErr := runDecide(context.Background(), bin, args, material, home, isolatedEnv(home))
	var out judgeOutcome
	parsed := json.Unmarshal(bytes.TrimSpace(stdout), &out) == nil
	switch {
	case runErr != nil: // the process could not run or was killed by the eval-side timeout
		row.Error, row.Code = runErr.Error(), code
	case code != 0:
		row.Code = code
		if parsed && out.Error != "" {
			row.Error, row.Code = out.Error, out.Code
		} else {
			row.Error = fmt.Sprintf("decide exited %d without an error line", code)
		}
	case !parsed:
		row.Error = "decide output is not JSON: " + strings.TrimSpace(string(stdout))
	case ids[out.Choice] == "":
		row.Error = fmt.Sprintf("decide choice %q is not one of c1..c%d", out.Choice, len(order))
	default:
		w, api := ids[out.Choice], out.API
		row.Winner, row.API = &w, &api
		row.Probs, row.DecidedBy, row.Fallback = out.Probs, out.DecidedBy, out.Fallback
		row.Ms, row.InTokens, row.OutTokens = out.Ms, out.InTokens, out.OutTokens
	}
	return row
}

// runDecide runs bin with args, feeding stdin, under judgeTimeout. It returns
// the stdout and the exit code; err is set when the process did not exit by
// itself with a code (cannot start, timeout).
func runDecide(ctx context.Context, bin string, args []string, stdin []byte, dir string, env []string) (stdout []byte, exitCode int, err error) {
	ctx, cancel := context.WithTimeout(ctx, judgeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdin = bytes.NewReader(stdin)
	var so bytes.Buffer
	cmd.Stdout = &so
	runErr := cmd.Run()
	if runErr == nil {
		return so.Bytes(), 0, nil
	}
	if ctx.Err() != nil {
		return so.Bytes(), -1, fmt.Errorf("decide timed out after %s (eval side): %w", judgeTimeout, ctx.Err())
	}
	var ee *exec.ExitError
	if errors.As(runErr, &ee) {
		return so.Bytes(), ee.ExitCode(), nil
	}
	return so.Bytes(), -1, runErr
}

// judgeSummary is what compare.md shows of a judge.jsonl: per variant wins, the
// groups that count (winner not null), and the judge api distribution.
type judgeSummary struct {
	Wins  map[string]int
	Valid int // groups with a winner: the denominator of every variant
	API   map[string]int
}

// summarizeJudge counts rows; a failed group adds to the "null" api bucket and
// not to the denominator.
func summarizeJudge(rows []judgeRow) *judgeSummary {
	s := &judgeSummary{Wins: map[string]int{}, API: map[string]int{}}
	for _, r := range rows {
		if r.Winner == nil {
			s.API["null"]++
			continue
		}
		s.Valid++
		s.Wins[*r.Winner]++
		api := "null"
		if r.API != nil && *r.API != "" {
			api = *r.API
		}
		s.API[api]++
	}
	return s
}

// winCell is the "胜场 / 有效场次" cell of one variant ("-" without a valid group).
func (s *judgeSummary) winCell(variant string) string {
	if s.Valid == 0 {
		return "-"
	}
	return fmt.Sprintf("%d / %d", s.Wins[variant], s.Valid)
}

// apiLine lists the judge api distribution, e.g. "decision 18 · chat 2 · null 1":
// by count descending then name, "null" (failed groups) last.
func (s *judgeSummary) apiLine() string {
	names := make([]string, 0, len(s.API))
	for n := range s.API {
		names = append(names, n)
	}
	sort.Slice(names, func(i, k int) bool {
		a, b := names[i], names[k]
		if (a == "null") != (b == "null") {
			return b == "null"
		}
		if s.API[a] != s.API[b] {
			return s.API[a] > s.API[b]
		}
		return a < b
	})
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s %d", n, s.API[n]))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " · ")
}

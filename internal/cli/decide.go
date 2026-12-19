package cli

// `suga decide` (design 2026-12-05-decide-command): one choice, or one score,
// judged from some material by the configured judge models. The command only
// collects and checks its input, reads the material, calls wiring.Decide
// (behind decideFn) and prints the result; the question, the validation, the
// scrubbing and the choice of models belong to internal/decide and
// internal/wiring.
//
// Exit codes: 2 for a request or material error (no model was called, request
// validation happens here before the call), 1 for a decision that produced no
// choice. The returned error is what the process prints on stderr; with --json
// a failure is also one JSON line on stdout.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gookit/goutil/cflag"
	"github.com/gookit/goutil/cflag/capp"
	"github.com/inhere/suga/internal/judge/decide"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

const (
	// defaultDecideCommandTimeout bounds a whole decision when --timeout is not
	// given; minDecideCommandTimeout is the smallest value --timeout accepts.
	defaultDecideCommandTimeout = 30 * time.Second
	minDecideCommandTimeout     = time.Second
)

// decideFn is wiring.Decide behind a variable so the command tests answer
// without a configuration file or a model.
var decideFn = wiring.Decide

// decideOptions holds the flags of `suga decide`.
type decideOptions struct {
	question   string
	options    cflag.Strings
	score      string
	stateFile  string
	minProb    float64
	elseID     string
	noFallback bool
	timeout    time.Duration
	asJSON     bool
}

// decideErrorLine is the JSON line of a failed decision (--json): the message
// after redaction, the exit code and whatever the last attempt reported.
type decideErrorLine struct {
	Error    string `json:"error"`
	Code     int    `json:"code"`
	API      string `json:"api"`
	Fallback string `json:"fallback"`
	MS       int64  `json:"ms"`
}

// newDecideCommand builds `suga decide`: the single-choice form takes the
// options from the caller, the scoring form derives them from --score.
func newDecideCommand(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) *capp.Cmd {
	var opts decideOptions
	cmd := capp.NewCmd("decide", "Decide one choice or one score from the caller's options with the configured judge models", func(c *capp.Cmd) error {
		return runDecide(ctx, c, opts, stdin, stdout, stderr)
	})
	cmd.SetOutput(stderr)
	cmd.Usage = "suga decide -q <question> --option <id>=<desc> [--option <id>=<desc> ...] [options]\n" +
		"       suga decide -q <question> --score <min>..<max> [--option <score>=<desc> ...] [options]"
	cmd.Example = `suga decide -q "这条消息是否需要接成工作项？" --option accept=需要处理 --option ignore=忽略 --state-file msg.txt --json
suga decide -q "这段代码的完成度如何？" --score 1..5 --state-file - --json
suga decide -q "是否放行？" --option allow=放行 --option deny=拒绝 --min-prob 0.8 --else deny --no-fallback`
	cmd.LongHelp = `The question and the options are the caller's trusted instruction; the material
given with --state-file is what gets judged, and is treated as untrusted data.

The decision model (models.decision) is asked first; when it is not configured
or fails, the chat judge answers instead and the result says so. --no-fallback
turns that fallback into a failure.

Exit codes: 0 a choice (or a score) was made; 1 no choice (both paths failed,
--no-fallback, no usable model, timeout); 2 request or material error, no model
was called.`
	cmd.StringVar(&opts.question, "question", "", "what to judge and by which standard, the caller's trusted instruction;;q")
	cmd.Var((*cflag.Strings)(&opts.options), "option", "<id>=<description> of one choice (repeatable, with --score the id is a score of the range and only overrides its description)")
	cmd.StringVar(&opts.score, "score", "", "scoring mode, the range <min>..<max> with 0 <= min < max <= 10, every score of the range becomes an option")
	cmd.StringVar(&opts.stateFile, "state-file", "", "file holding the material being judged, - for stdin (a JSON object is parsed, anything else is sent as text)")
	cmd.Float64Var(&opts.minProb, "min-prob", 0, "probability the decision model must reach for its choice, in (0, 1] (needs --else, not with --score)")
	cmd.StringVar(&opts.elseID, "else", "", "option the result becomes when the decision model's probability is below --min-prob")
	cmd.BoolVar(&opts.noFallback, "no-fallback", false, "fail instead of asking the chat judge when the decision model is not configured or fails")
	cmd.DurationVar(&opts.timeout, "timeout", defaultDecideCommandTimeout, "upper bound of the whole decision, at least 1s")
	cmd.BoolVar(&opts.asJSON, "json", false, "write the result as one JSON line (a failure writes a JSON error line)")
	return cmd
}

// runDecide validates the input, asks for the decision and prints it.
func runDecide(ctx context.Context, c *capp.Cmd, opts decideOptions, stdin io.Reader, stdout, stderr io.Writer) error {
	req, err := buildDecideRequest(c, opts, stdin)
	if err != nil {
		// Not a model error: request errors exit 2 and report no API.
		return decideFail(err, 2, decide.Result{}, opts.asJSON, stdout)
	}
	res, err := decideFn(ctx, req, opts.timeout)
	if err != nil {
		code := 1
		if errors.Is(err, decide.ErrInvalid) {
			code = 2
		}
		return decideFail(err, code, res, opts.asJSON, stdout)
	}
	return writeDecideResult(stdout, stderr, req, res, opts.asJSON)
}

// buildDecideRequest turns the flags into a normalized request. Every check
// that can reject the request runs here, so exit code 2 always means no model
// was called; Normalize then validates the rest (ids, the threshold, the
// material after redaction) and is idempotent for wiring.
func buildDecideRequest(c *capp.Cmd, opts decideOptions, stdin io.Reader) (decide.Request, error) {
	if args := c.RemainArgs(); len(args) > 0 {
		return decide.Request{}, errors.New(cliText(cliTranslator(), "cli.decide.unexpected_args", map[string]any{"args": strings.Join(args, " ")}))
	}
	req := decide.Request{Question: opts.question, MinProb: opts.minProb, Else: opts.elseID, NoFallback: opts.noFallback}
	if strings.TrimSpace(opts.score) != "" {
		sr, err := parseDecideScore(opts.score)
		if err != nil {
			return decide.Request{}, err
		}
		req.Score = &sr
	}
	options, err := parseDecideOptions(opts.options)
	if err != nil {
		return decide.Request{}, err
	}
	req.Options = options
	// The zero value of --min-prob is also a value the caller can write, so an
	// explicit 0 (or NaN) is refused here: Normalize reads a zero as "no
	// threshold" and could not tell the two apart.
	if decideFlagSet(c, "min-prob") && !(opts.minProb > 0 && opts.minProb <= 1) {
		return decide.Request{}, fmt.Errorf("--min-prob %v must be in (0, 1]", opts.minProb)
	}
	if opts.timeout < minDecideCommandTimeout {
		return decide.Request{}, fmt.Errorf("--timeout %s must be at least %s", opts.timeout, minDecideCommandTimeout)
	}
	state, err := readDecideState(opts.stateFile, stdin)
	if err != nil {
		return decide.Request{}, err
	}
	req.State = state
	if err := req.Normalize(); err != nil {
		return decide.Request{}, err
	}
	return req, nil
}

// parseDecideScore parses --score <min>..<max>: two integers, 0 <= min < max <=
// decide.ScoreLimit. Normalize checks the same rule; doing it here keeps the
// message about the flag the caller wrote.
func parseDecideScore(value string) (decide.ScoreRange, error) {
	lo, hi, ok := strings.Cut(strings.TrimSpace(value), "..")
	if !ok {
		return decide.ScoreRange{}, fmt.Errorf("--score %q must be <min>..<max>, for example 1..5", value)
	}
	min, err := strconv.Atoi(strings.TrimSpace(lo))
	if err != nil {
		return decide.ScoreRange{}, fmt.Errorf("--score %q: %q is not an integer", value, strings.TrimSpace(lo))
	}
	max, err := strconv.Atoi(strings.TrimSpace(hi))
	if err != nil {
		return decide.ScoreRange{}, fmt.Errorf("--score %q: %q is not an integer", value, strings.TrimSpace(hi))
	}
	if min < 0 || max > decide.ScoreLimit || min >= max {
		return decide.ScoreRange{}, fmt.Errorf("--score %q must satisfy 0 <= min < max <= %d", value, decide.ScoreLimit)
	}
	return decide.ScoreRange{Min: min, Max: max}, nil
}

// parseDecideOptions splits every --option value at its first "=", so a
// description may contain "=" itself.
func parseDecideOptions(values []string) ([]decide.Option, error) {
	options := make([]decide.Option, 0, len(values))
	for _, value := range values {
		id, desc, ok := strings.Cut(value, "=")
		if !ok {
			return nil, fmt.Errorf("--option %q must be <id>=<description>", value)
		}
		options = append(options, decide.Option{ID: strings.TrimSpace(id), Desc: desc})
	}
	return options, nil
}

// readDecideState reads the material: a JSON object is used as it is, anything
// else becomes {"text": <original>}, and empty material is an empty object. A
// material that starts with "{" must parse: falling back to text would judge
// something other than what the caller meant.
func readDecideState(path string, stdin io.Reader) (map[string]any, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	var (
		data []byte
		err  error
	)
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("read state %q: %w", path, err)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("state %q must be valid UTF-8", path)
	}
	text := string(data)
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	if strings.HasPrefix(strings.TrimSpace(text), "{") {
		dec := json.NewDecoder(strings.NewReader(text))
		dec.UseNumber()
		var state map[string]any
		if err := dec.Decode(&state); err != nil {
			return nil, fmt.Errorf("state %q is not a JSON object: %v", path, err)
		}
		// Trailing content is a broken object, not text: report it instead of
		// judging half of the caller's material.
		var extra json.RawMessage
		if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("state %q has content after the JSON object", path)
		}
		return state, nil
	}
	return map[string]any{"text": text}, nil
}

// decideFlagSet reports whether the caller wrote the flag. The value alone
// cannot tell "not given" from a zero default.
func decideFlagSet(c *capp.Cmd, name string) bool {
	set := false
	c.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

// decideFail reports a failed decision: with --json one JSON line on stdout
// (the message redacted, the exit code and the last attempted API), then the
// error that carries the exit code and becomes the stderr line.
func decideFail(err error, code int, res decide.Result, asJSON bool, stdout io.Writer) error {
	if asJSON {
		line := decideErrorLine{Error: redact.Secrets(err.Error()), Code: code, API: res.API, Fallback: res.Fallback, MS: res.MS}
		// A broken stdout cannot be reported any better: the exit code and the
		// returned error stay the answer.
		_ = json.NewEncoder(stdout).Encode(line)
	}
	return processExitError{code: code, err: err}
}

// writeDecideResult prints a decided result. Text mode is what a shell reads:
// the choice, or the score for a scoring request. The one thing text mode
// cannot carry is an unchecked threshold (the answer came from the chat judge,
// which gives no probabilities), so that warning goes to stderr; --json carries
// it as threshold_checked.
func writeDecideResult(stdout, stderr io.Writer, req decide.Request, res decide.Result, asJSON bool) error {
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(res); err != nil {
			return err
		}
		return nil
	}
	if req.Score != nil {
		text := res.Choice
		if res.Score != nil {
			text = strconv.FormatFloat(*res.Score, 'f', -1, 64)
		}
		_, err := fmt.Fprintln(stdout, text)
		return err
	}
	if _, err := fmt.Fprintln(stdout, res.Choice); err != nil {
		return err
	}
	if res.ThresholdChecked == nil || *res.ThresholdChecked {
		return nil
	}
	tr := cliTranslator()
	line := cliText(tr, "cli.decide.threshold_unchecked")
	if res.Fallback != "" {
		line = cliText(tr, "cli.decide.threshold_unchecked_fallback", map[string]any{"reason": res.Fallback})
	}
	fmt.Fprintln(stderr, line)
	return nil
}

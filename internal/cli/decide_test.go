package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/judge/decide"
)

// decideCall is one recorded call of the stubbed decision.
type decideCall struct {
	req     decide.Request
	timeout time.Duration
}

// stubDecide answers every decision with res and err and records the calls, so
// no model and no configuration are needed.
func stubDecide(t *testing.T, res decide.Result, err error) *[]decideCall {
	t.Helper()
	calls := &[]decideCall{}
	prev := decideFn
	decideFn = func(_ context.Context, req decide.Request, timeout time.Duration) (decide.Result, error) {
		*calls = append(*calls, decideCall{req: req, timeout: timeout})
		return res, err
	}
	t.Cleanup(func() { decideFn = prev })
	return calls
}

// runDecideCLI drives the real command dispatch with stdin and returns stdout,
// stderr and the command's error.
func runDecideCLI(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := newCLI(context.Background(), strings.NewReader(stdin), &stdout, &stderr).
		RunWithArgs(append([]string{"decide"}, args...))
	return stdout.String(), stderr.String(), err
}

// decideTestHome isolates the configuration lookup of the command's translator.
func decideTestHome(t *testing.T) {
	t.Helper()
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_LANGUAGE", "zh")
}

// decodeDecideErrorLine decodes the single JSON error line of a failed --json run.
func decodeDecideErrorLine(t *testing.T, stdout string) decideErrorLine {
	t.Helper()
	var line decideErrorLine
	assert.NoErr(t, json.Unmarshal([]byte(stdout), &line))
	return line
}

// boolPtr and floatPtr build the optional result fields.
func boolPtr(v bool) *bool { return &v }

func floatPtr(v float64) *float64 { return &v }

// TestDecideCommandParameterErrors: every bad request exits 2 without calling
// the model, and --json still writes the error line.
func TestDecideCommandParameterErrors(t *testing.T) {
	decideTestHome(t)
	calls := stubDecide(t, decide.Result{Choice: "accept"}, nil)
	options := []string{"--option", "accept=需要处理", "--option", "ignore=忽略"}
	nineOptions := []string{"--option", "a=一", "--option", "b=二", "--option", "c=三", "--option", "d=四",
		"--option", "e=五", "--option", "f=六", "--option", "g=七", "--option", "h=八", "--option", "i=九"}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "missing question", args: options, want: "question is empty"},
		{name: "one option", args: append([]string{"-q", "接不接？"}, "--option", "accept=需要处理"), want: "need 2-8 options"},
		{name: "nine options", args: append([]string{"-q", "接不接？"}, nineOptions...), want: "need 2-8 options"},
		{name: "option without equals", args: []string{"-q", "接不接？", "--option", "accept"}, want: "must be <id>=<description>"},
		{name: "illegal id", args: []string{"-q", "接不接？", "--option", "Accept=需要处理", "--option", "ignore=忽略"}, want: "must match [a-z0-9_-]{1,32}"},
		{name: "duplicate id", args: []string{"-q", "接不接？", "--option", "accept=需要处理", "--option", "accept=忽略"}, want: "duplicate option id"},
		{name: "min-prob above one", args: append([]string{"-q", "接不接？", "--min-prob", "1.5", "--else", "ignore"}, options...), want: "min-prob"},
		{name: "min-prob zero", args: append([]string{"-q", "接不接？", "--min-prob", "0", "--else", "ignore"}, options...), want: "must be in (0, 1]"},
		{name: "min-prob without else", args: append([]string{"-q", "接不接？", "--min-prob", "0.8"}, options...), want: "needs an else option"},
		{name: "else without min-prob", args: append([]string{"-q", "接不接？", "--else", "ignore"}, options...), want: "min-prob"},
		{name: "score without dots", args: []string{"-q", "打几分？", "--score", "1-5"}, want: "must be <min>..<max>"},
		{name: "score reversed", args: []string{"-q", "打几分？", "--score", "5..1"}, want: "0 <= min < max <= 10"},
		{name: "score above limit", args: []string{"-q", "打几分？", "--score", "0..11"}, want: "0 <= min < max <= 10"},
		{name: "score not integers", args: []string{"-q", "打几分？", "--score", "a..b"}, want: "is not an integer"},
		{name: "score with threshold", args: []string{"-q", "打几分？", "--score", "1..5", "--min-prob", "0.5", "--else", "3"}, want: "cannot be combined with scoring"},
		{name: "timeout below one second", args: append([]string{"-q", "接不接？", "--timeout", "500ms"}, options...), want: "at least 1s"},
		{name: "positional argument", args: []string{"-q", "接不接？", "--option", "accept=需要处理", "--option", "ignore=忽略", "extra"}, want: "不接受位置参数：extra"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(*calls)
			stdout, _, err := runDecideCLI(t, "", append([]string{"--json"}, tc.args...)...)
			assert.Require(t, assert.Err(t, err))
			assert.Eq(t, 2, ExitCode(err))
			assert.StrContains(t, err.Error(), tc.want)
			assert.Eq(t, before, len(*calls)) // no model was called
			line := decodeDecideErrorLine(t, stdout)
			assert.Eq(t, 2, line.Code)
			assert.Eq(t, "", line.API)
			assert.StrContains(t, line.Error, tc.want)
		})
	}
}

// TestDecideCommandMaterialErrors: a material that cannot be used as given is a
// request error too (exit 2, no model called).
func TestDecideCommandMaterialErrors(t *testing.T) {
	decideTestHome(t)
	calls := stubDecide(t, decide.Result{Choice: "accept"}, nil)
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, data, 0o600)))
		return path
	}
	valid := []string{"-q", "接不接？", "--option", "accept=需要处理", "--option", "ignore=忽略", "--json"}

	for _, tc := range []struct {
		name  string
		state string
	}{
		{name: "missing file", state: filepath.Join(dir, "absent.json")},
		{name: "not utf-8", state: write("bad-utf8.txt", []byte{0xff, 0xfe, 0x41})},
		{name: "object that does not parse", state: write("bad.json", []byte(`{"message":`+"\n"))},
		{name: "over the size limit", state: write("big.json", []byte(`{"text":"`+strings.Repeat("x", 33<<10)+`"}`))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(*calls)
			stdout, _, err := runDecideCLI(t, "", append(valid, "--state-file", tc.state)...)
			assert.Require(t, assert.Err(t, err))
			assert.Eq(t, 2, ExitCode(err))
			assert.Eq(t, before, len(*calls))
			assert.Eq(t, 2, decodeDecideErrorLine(t, stdout).Code)
		})
	}

	t.Run("trailing content after the object", func(t *testing.T) {
		stdout, _, err := runDecideCLI(t, "", append(valid, "--state-file", write("trailing.json", []byte(`{"a":1} {"b":2}`)))...)
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 2, ExitCode(err))
		assert.StrContains(t, decodeDecideErrorLine(t, stdout).Error, "after the JSON object")
	})
}

// TestDecideCommandSingleChoice covers the single-choice success path: the text
// line, the parsed options, the default timeout and the JSON line.
func TestDecideCommandSingleChoice(t *testing.T) {
	decideTestHome(t)
	res := decide.Result{Choice: "accept", DecidedBy: decide.DecidedByModel, API: decide.APISystemOne,
		Probs: map[string]float64{"accept": 0.91, "ignore": 0.09}, MS: 712, InTokens: 640, OutTokens: 38}

	t.Run("text mode prints only the choice", func(t *testing.T) {
		calls := stubDecide(t, res, nil)
		stdout, stderr, err := runDecideCLI(t, "", "-q", "是否需要接成工作项？",
			"--option", "accept=需要处理=要跟进", "--option", "ignore=忽略")
		assert.NoErr(t, err)
		assert.Eq(t, "accept\n", stdout)
		assert.Eq(t, "", stderr)
		assert.Require(t, assert.Eq(t, 1, len(*calls)))
		assert.Eq(t, "是否需要接成工作项？", (*calls)[0].req.Question)
		// The description may contain "=": only the first one splits.
		assert.Eq(t, []decide.Option{{ID: "accept", Desc: "需要处理=要跟进"}, {ID: "ignore", Desc: "忽略"}}, (*calls)[0].req.Options)
		assert.Eq(t, defaultDecideCommandTimeout, (*calls)[0].timeout)
		assert.Eq(t, 0, len((*calls)[0].req.State))
	})

	t.Run("timeout is passed through", func(t *testing.T) {
		calls := stubDecide(t, res, nil)
		_, _, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略", "--timeout", "5s")
		assert.NoErr(t, err)
		assert.Require(t, assert.Eq(t, 1, len(*calls)))
		assert.Eq(t, 5*time.Second, (*calls)[0].timeout)
	})

	t.Run("threshold and no-fallback reach the request", func(t *testing.T) {
		calls := stubDecide(t, res, nil)
		_, _, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略",
			"--min-prob", "0.8", "--else", "ignore", "--no-fallback")
		assert.NoErr(t, err)
		assert.Require(t, assert.Eq(t, 1, len(*calls)))
		assert.Eq(t, 0.8, (*calls)[0].req.MinProb)
		assert.Eq(t, "ignore", (*calls)[0].req.Else)
		assert.True(t, (*calls)[0].req.NoFallback)
	})

	t.Run("json mode prints one complete line", func(t *testing.T) {
		stubDecide(t, res, nil)
		stdout, stderr, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略", "--json")
		assert.NoErr(t, err)
		assert.Eq(t, "", stderr)
		assert.Eq(t, 1, strings.Count(stdout, "\n"))
		var got map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(stdout), &got))
		assert.Eq(t, "accept", got["choice"])
		assert.Eq(t, "model", got["decided_by"])
		assert.Eq(t, "systemone", got["api"])
		assert.Eq(t, "", got["fallback"])
		assert.Eq(t, float64(712), got["ms"])
		assert.Eq(t, float64(640), got["in_tokens"])
		assert.Eq(t, float64(38), got["out_tokens"])
		probs, ok := got["probs"].(map[string]any)
		assert.Require(t, assert.True(t, ok))
		assert.Eq(t, 0.91, probs["accept"])
		// A single-choice decision without a threshold has no threshold_checked.
		_, has := got["threshold_checked"]
		assert.False(t, has)
	})

	t.Run("json mode reports a fallback answer", func(t *testing.T) {
		chat := decide.Result{Choice: "ignore", DecidedBy: decide.DecidedByModel, API: decide.APIChat,
			Fallback: "decision model timed out", Reason: "不需要跟进", MS: 2400}
		stubDecide(t, chat, nil)
		stdout, _, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略", "--json")
		assert.NoErr(t, err)
		assert.StrContains(t, stdout, `"probs":null`)
		var got decide.Result
		assert.NoErr(t, json.Unmarshal([]byte(stdout), &got))
		assert.Eq(t, "chat", got.API)
		assert.Eq(t, "decision model timed out", got.Fallback)
		assert.Eq(t, "不需要跟进", got.Reason)
		assert.True(t, got.Probs == nil)
	})
}

// TestDecideCommandScoring covers the scoring mode: the generated options and
// anchors, the expected score in text mode and the score fields of the JSON line.
func TestDecideCommandScoring(t *testing.T) {
	decideTestHome(t)
	res := decide.Result{Choice: "4", DecidedBy: decide.DecidedByModel, API: decide.APISystemOne,
		Score: floatPtr(3.42), ScoreRange: []int{1, 5},
		Probs: map[string]float64{"1": 0.02, "2": 0.08, "3": 0.3, "4": 0.5, "5": 0.1}, MS: 900}

	t.Run("text mode prints the expected score", func(t *testing.T) {
		calls := stubDecide(t, res, nil)
		stdout, stderr, err := runDecideCLI(t, "", "-q", "完成度如何？", "--score", "1..5",
			"--option", "1=缺少关键信息", "--option", "5=可以直接开工")
		assert.NoErr(t, err)
		assert.Eq(t, "3.42\n", stdout)
		assert.Eq(t, "", stderr)
		assert.Require(t, assert.Eq(t, 1, len(*calls)))
		req := (*calls)[0].req
		assert.Require(t, assert.True(t, req.Score != nil))
		assert.Eq(t, decide.ScoreRange{Min: 1, Max: 5}, *req.Score)
		assert.Eq(t, 5, len(req.Options))
		assert.Eq(t, "1", req.Options[0].ID)
		assert.Eq(t, "缺少关键信息", req.Options[0].Desc)
		assert.Eq(t, "2分（1 最差，5 最好）", req.Options[1].Desc)
		assert.Eq(t, "可以直接开工", req.Options[4].Desc)
	})

	t.Run("chat judge answer prints its tier", func(t *testing.T) {
		chat := decide.Result{Choice: "3", DecidedBy: decide.DecidedByModel, API: decide.APIChat,
			Score: floatPtr(3), ScoreRange: []int{1, 5}, MS: 2000}
		stubDecide(t, chat, nil)
		stdout, stderr, err := runDecideCLI(t, "", "-q", "完成度如何？", "--score", "1..5")
		assert.NoErr(t, err)
		assert.Eq(t, "3\n", stdout)
		assert.Eq(t, "", stderr)
	})

	t.Run("json mode carries score and range", func(t *testing.T) {
		stubDecide(t, res, nil)
		stdout, _, err := runDecideCLI(t, "", "-q", "完成度如何？", "--score", "1..5", "--json")
		assert.NoErr(t, err)
		var got map[string]any
		assert.NoErr(t, json.Unmarshal([]byte(stdout), &got))
		assert.Eq(t, 3.42, got["score"])
		assert.Eq(t, []any{float64(1), float64(5)}, got["score_range"])
		assert.Eq(t, "4", got["choice"])
	})
}

// TestDecideCommandThresholdWarning: an unchecked threshold is invisible in the
// bare value, so text mode warns on stderr; --json carries the flag instead.
func TestDecideCommandThresholdWarning(t *testing.T) {
	decideTestHome(t)
	unchecked := decide.Result{Choice: "ignore", DecidedBy: decide.DecidedByModel, API: decide.APIChat,
		ThresholdChecked: boolPtr(false), Fallback: "decision model timed out after 5s", MS: 2600}
	base := []string{"-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略", "--min-prob", "0.8", "--else", "ignore"}

	t.Run("warns with the fallback reason", func(t *testing.T) {
		stubDecide(t, unchecked, nil)
		stdout, stderr, err := runDecideCLI(t, "", base...)
		assert.NoErr(t, err)
		assert.Eq(t, "ignore\n", stdout)
		assert.Eq(t, "[decide] 阈值未检验：答复来自对话判断（回退原因：decision model timed out after 5s）\n", stderr)
	})

	t.Run("warns without a reason", func(t *testing.T) {
		noReason := unchecked
		noReason.Fallback = ""
		stubDecide(t, noReason, nil)
		stdout, stderr, err := runDecideCLI(t, "", base...)
		assert.NoErr(t, err)
		assert.Eq(t, "ignore\n", stdout)
		assert.Eq(t, "[decide] 阈值未检验：答复来自对话判断\n", stderr)
	})

	t.Run("english catalog", func(t *testing.T) {
		t.Setenv("SUGA_LANGUAGE", "en")
		stubDecide(t, unchecked, nil)
		_, stderr, err := runDecideCLI(t, "", base...)
		assert.NoErr(t, err)
		assert.StrContains(t, stderr, "threshold not checked: the answer came from the chat judge")
		assert.StrContains(t, stderr, "decision model timed out after 5s")
	})

	t.Run("a checked threshold does not warn", func(t *testing.T) {
		checked := unchecked
		checked.ThresholdChecked = boolPtr(true)
		stubDecide(t, checked, nil)
		_, stderr, err := runDecideCLI(t, "", base...)
		assert.NoErr(t, err)
		assert.Eq(t, "", stderr)
	})

	t.Run("scoring mode does not warn", func(t *testing.T) {
		scored := decide.Result{Choice: "3", DecidedBy: decide.DecidedByModel, API: decide.APIChat,
			ThresholdChecked: boolPtr(false), Score: floatPtr(3), ScoreRange: []int{1, 5}}
		stubDecide(t, scored, nil)
		stdout, stderr, err := runDecideCLI(t, "", "-q", "完成度如何？", "--score", "1..5")
		assert.NoErr(t, err)
		assert.Eq(t, "3\n", stdout)
		assert.Eq(t, "", stderr)
	})

	t.Run("json mode does not warn", func(t *testing.T) {
		stubDecide(t, unchecked, nil)
		stdout, stderr, err := runDecideCLI(t, "", append(base, "--json")...)
		assert.NoErr(t, err)
		assert.Eq(t, "", stderr)
		assert.StrContains(t, stdout, `"threshold_checked":false`)
	})
}

// TestDecideCommandMaterial covers the three material forms and stdin.
func TestDecideCommandMaterial(t *testing.T) {
	decideTestHome(t)
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, []byte(content), 0o600)))
		return path
	}
	base := []string{"-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略"}

	for _, tc := range []struct {
		name  string
		stdin string
		state []string
		want  map[string]any
	}{
		{name: "json object file", state: []string{"--state-file", write("state.json", `{"message":"需要跟进的事"}`)},
			want: map[string]any{"message": "需要跟进的事"}},
		{name: "text file", state: []string{"--state-file", write("state.txt", "第一行\n第二行\n")},
			want: map[string]any{"text": "第一行\n第二行\n"}},
		{name: "json object on stdin", stdin: `{"message":"stdin"}`, state: []string{"--state-file", "-"},
			want: map[string]any{"message": "stdin"}},
		{name: "text on stdin", stdin: "只是文字", state: []string{"--state-file", "-"},
			want: map[string]any{"text": "只是文字"}},
		{name: "empty stdin", stdin: "", state: []string{"--state-file", "-"}, want: map[string]any{}},
		{name: "no material", want: map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := stubDecide(t, decide.Result{Choice: "accept", API: decide.APISystemOne}, nil)
			_, _, err := runDecideCLI(t, tc.stdin, append(base, tc.state...)...)
			assert.NoErr(t, err)
			assert.Require(t, assert.Eq(t, 1, len(*calls)))
			assert.Eq(t, tc.want, (*calls)[0].req.State)
		})
	}
}

// TestDecideCommandFailureLine: a failed decision exits 1 (or 2 for a request
// error) and --json writes the redacted error line with the last attempt.
func TestDecideCommandFailureLine(t *testing.T) {
	decideTestHome(t)

	t.Run("model failure exits 1 with a redacted line", func(t *testing.T) {
		failed := decide.Result{API: decide.APIChat, Fallback: "decision model failed", MS: 2310}
		stubDecide(t, failed, errors.New("upstream refused: api_key=sk-fake-123 not accepted"))
		stdout, stderr, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略", "--json")
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 1, ExitCode(err))
		line := decodeDecideErrorLine(t, stdout)
		assert.Eq(t, 1, line.Code)
		assert.Eq(t, "chat", line.API)
		assert.Eq(t, "decision model failed", line.Fallback)
		assert.Eq(t, int64(2310), line.MS)
		assert.StrContains(t, line.Error, "[REDACTED]")
		assert.StrNotContains(t, line.Error, "sk-fake-123")
		// The command leaves the stderr line to the process, which prints the
		// returned error once.
		assert.Eq(t, "", stderr)
	})

	t.Run("an invalid request from the decision exits 2", func(t *testing.T) {
		stubDecide(t, decide.Result{API: decide.APISystemOne}, fmt.Errorf("%w: something broke", decide.ErrInvalid))
		stdout, _, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略", "--json")
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 2, ExitCode(err))
		assert.Eq(t, 2, decodeDecideErrorLine(t, stdout).Code)
	})

	t.Run("text mode keeps stdout empty", func(t *testing.T) {
		stubDecide(t, decide.Result{API: decide.APIChat}, errors.New("no model available"))
		stdout, _, err := runDecideCLI(t, "", "-q", "接不接？", "--option", "accept=需要", "--option", "ignore=忽略")
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, 1, ExitCode(err))
		assert.Eq(t, "", stdout)
	})
}

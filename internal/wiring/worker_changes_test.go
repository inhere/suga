package wiring

// Tests of the worker's change list: the shell commands it names carry the exit
// code the tool result reported, the list stays in run order, and it stays
// within maxShellListed entries while keeping the failures it can.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore"
)

// fakeRegistry is the inner registry the change list wraps: it answers every
// call with one fixed result, so the test sees exactly what reaches the list.
type fakeRegistry struct {
	res  *agentcore.ToolResult
	err  error
	runs int
}

func (r *fakeRegistry) ListTools(context.Context) ([]agentcore.ToolSchema, error) { return nil, nil }

func (r *fakeRegistry) Get(string) (agentcore.Tool, error) { return nil, errors.New("no tools") }

func (r *fakeRegistry) ExecuteTool(context.Context, agentcore.ToolCall) (*agentcore.ToolResult, error) {
	r.runs++
	return r.res, r.err
}

// changesShellCall is one shell_exec call with cmd.
func changesShellCall(cmd string) agentcore.ToolCall {
	return agentcore.ToolCall{Name: "shell_exec", Arguments: map[string]any{"command": cmd}}
}

// shellResult is a shell result whose metadata carries exit as "exit_code"; the
// nil argument stands for a result without an exit code.
func shellResult(exit any) *agentcore.ToolResult {
	res := &agentcore.ToolResult{Name: "shell_exec", Metadata: map[string]any{}}
	if exit != nil {
		res.Metadata["exit_code"] = exit
	}
	return res
}

// cmdName is the command of the i-th run (1-based).
func cmdName(i int) string { return "c" + strconv.Itoa(i) }

// runShells records n runs named c1..cn: exit 2 at the 1-based indexes in
// fails, exit 0 otherwise.
func runShells(c *workerChanges, n int, fails map[int]bool) {
	for i := 1; i <= n; i++ {
		exit := 0
		if fails[i] {
			exit = 2
		}
		c.record(changesShellCall(cmdName(i)), shellResult(exit))
	}
}

// seq is the 1-based indexes from..to.
func seq(from, to int) []int {
	out := make([]int, 0, to-from+1)
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

// wantText renders the list a test expects: the given runs in that order, then
// the omitted line when omitted > 0.
func wantText(fails map[int]bool, omitted int, indexes ...int) string {
	lines := make([]string, 0, len(indexes)+1)
	for _, i := range indexes {
		exit := "0"
		if fails[i] {
			exit = "2"
		}
		lines = append(lines, fmt.Sprintf("- $ %s (exit %s)", cmdName(i), exit))
	}
	if omitted > 0 {
		lines = append(lines, fmt.Sprintf("- ... and %d more command(s)", omitted))
	}
	return strings.Join(lines, "\n")
}

func TestWorkerChanges(t *testing.T) {
	t.Run("exit codes", func(t *testing.T) {
		c := newWorkerChanges(t.TempDir())
		c.record(changesShellCall("go test ./a"), shellResult(0))
		c.record(changesShellCall("go test ./b"), shellResult(2))
		c.record(changesShellCall("go test ./slow"), shellResult(-1)) // timeout: a normal result
		c.record(changesShellCall("go test ./quiet"), shellResult(nil))
		c.record(changesShellCall("go test ./json"), shellResult(float64(3)))

		want := strings.Join([]string{
			"- $ go test ./a (exit 0)",
			"- $ go test ./b (exit 2)",
			"- $ go test ./slow (exit -1)",
			"- $ go test ./quiet (exit ?)",
			"- $ go test ./json (exit 3)",
		}, "\n")
		assert.Eq(t, want, c.Text())
		assert.Eq(t, 5, c.shellRuns)
	})

	t.Run("isError result is not listed", func(t *testing.T) {
		inner := &fakeRegistry{}
		ch := newWorkerChanges(t.TempDir())
		reg := &changesRegistry{inner: inner, ch: ch}

		inner.res = &agentcore.ToolResult{Name: "shell_exec", IsError: true, Metadata: map[string]any{"exit_code": 1}}
		res, err := reg.ExecuteTool(context.Background(), changesShellCall("rm -rf build"))
		assert.NoErr(t, err)
		assert.Require(t, assert.NotNil(t, res))
		assert.Eq(t, "", ch.Text())
		assert.Eq(t, 0, ch.shellRuns)

		// The same call succeeding does land in the list.
		inner.res = &agentcore.ToolResult{Name: "shell_exec", Metadata: map[string]any{"exit_code": 0}}
		_, err = reg.ExecuteTool(context.Background(), changesShellCall("make lint"))
		assert.NoErr(t, err)
		assert.Eq(t, "- $ make lint (exit 0)", ch.Text())
	})

	t.Run("35 runs with 3 failures keep every failure", func(t *testing.T) {
		c := newWorkerChanges(t.TempDir())
		fails := map[int]bool{5: true, 20: true, 33: true}
		runShells(c, 35, fails)

		// The failures squeeze out the latest successes (c30, c32 arrive as
		// failures after c31 and c34 were dropped), so the kept successes are
		// the earliest ones and the order stays the run order.
		assert.Eq(t, 35, c.shellRuns)
		listed := append(seq(1, 29), 33)
		assert.Eq(t, wantText(fails, 5, listed...), c.Text())
	})

	t.Run("35 failures keep the first 30", func(t *testing.T) {
		c := newWorkerChanges(t.TempDir())
		fails := map[int]bool{}
		for i := 1; i <= 35; i++ {
			fails[i] = true
		}
		runShells(c, 35, fails)

		assert.Eq(t, 35, c.shellRuns)
		assert.Eq(t, wantText(fails, 5, seq(1, maxShellListed)...), c.Text())
	})

	t.Run("30 successes then 2 failures evict the latest successes", func(t *testing.T) {
		c := newWorkerChanges(t.TempDir())
		fails := map[int]bool{31: true, 32: true}
		runShells(c, 32, fails)

		assert.Eq(t, 32, c.shellRuns)
		listed := append(seq(1, 28), 31, 32)
		assert.Eq(t, wantText(fails, 2, listed...), c.Text())
	})
}

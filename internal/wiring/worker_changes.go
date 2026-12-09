package wiring

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

const (
	// maxShellLabel is how many runes of a shell command the change list keeps.
	maxShellLabel = 160
	// maxShellListed is how many commands the change list names; the counter
	// still counts every run.
	maxShellListed = 30
)

// shellRun is one shell command a worker ran, with the exit status its result
// reported: "0" for success, the code itself (e.g. "2") for a failure, "-1"
// for a run the time limit killed (a normal result), "?" when the result
// carried no exit code.
type shellRun struct {
	cmd  string
	exit string
}

// workerChanges is what one worker did: the files its successful writes touched
// (with how often), the shell commands that ran, and the counters the parent
// reads in the result (approvals, refusals, steers). It is safe for concurrent
// use: a worker's tool calls may run in parallel.
type workerChanges struct {
	cwd string

	mu        sync.Mutex
	files     []string // first-write order, display paths
	writes    map[string]int
	shells    []shellRun // redacted, cut commands in run order, capped at maxShellListed
	shellRuns int
	delivered int
	returned  int
	approvals int
	denied    int
}

func newWorkerChanges(cwd string) *workerChanges {
	return &workerChanges{cwd: cwd, writes: map[string]int{}}
}

// displayPath is path relative to the worker's root when it lies below it,
// otherwise the absolute path (a write into an added directory).
func (c *workerChanges) displayPath(path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.cwd, path)
	}
	path = filepath.Clean(path)
	if rel, err := filepath.Rel(c.cwd, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

// record notes one successful call; reads and other tools change nothing. res is
// the result the call returned: a shell command's exit code comes from its
// metadata (the tool result knows the status, the arguments do not).
func (c *workerChanges) record(call agentcore.ToolCall, res *agentcore.ToolResult) {
	switch call.Name {
	case "file_write", "file_edit", "file_remove":
		path, _ := call.Arguments["path"].(string)
		if path == "" {
			return
		}
		name := c.displayPath(path)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.writes[name] == 0 {
			c.files = append(c.files, name)
		}
		c.writes[name]++
	case "shell_exec":
		command, _ := call.Arguments["command"].(string)
		command = strings.Join(strings.Fields(redact.Secrets(command)), " ")
		if r := []rune(command); len(r) > maxShellLabel {
			command = string(r[:maxShellLabel]) + "..."
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.shellRuns++
		c.addShellLocked(shellRun{cmd: command, exit: exitCodeOf(res)})
	}
}

// exitCodeOf is the exit status a result reports for the change list: the int
// (or float64, for results decoded from JSON) under "exit_code", "?" when the
// result carries none. A run the time limit killed reports -1 and is listed
// like any other finished run.
func exitCodeOf(res *agentcore.ToolResult) string {
	if res == nil {
		return "?"
	}
	switch v := res.Metadata["exit_code"].(type) {
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.Itoa(int(v))
	}
	return "?"
}

// addShellLocked appends one run while keeping the list at most maxShellListed
// long. The parent checks the failing commands' exit codes, so a failure that
// arrives when the list is full squeezes out the latest successful run still
// listed; the successes that stay are the earliest, and the list keeps run
// order. When everything listed failed the new run is dropped, and a new
// success is dropped too: the storage must stay bounded (keeping every failure
// would not, a deliberate departure from the design), and the omitted count
// still accounts for the drop. The caller holds c.mu.
func (c *workerChanges) addShellLocked(run shellRun) {
	if len(c.shells) >= maxShellListed {
		if run.exit == "0" {
			return // the earliest successes are listed already
		}
		evict := -1
		for i := len(c.shells) - 1; i >= 0; i-- {
			if c.shells[i].exit == "0" {
				evict = i
				break
			}
		}
		if evict < 0 {
			return // every listed run failed: keep them, drop the new one
		}
		c.shells = append(c.shells[:evict], c.shells[evict+1:]...)
	}
	c.shells = append(c.shells, run)
}

func (c *workerChanges) addApproval()      { c.mu.Lock(); c.approvals++; c.mu.Unlock() }
func (c *workerChanges) addDenied()        { c.mu.Lock(); c.denied++; c.mu.Unlock() }
func (c *workerChanges) addDelivered()     { c.mu.Lock(); c.delivered++; c.mu.Unlock() }
func (c *workerChanges) addReturned(n int) { c.mu.Lock(); c.returned += n; c.mu.Unlock() }

// handBack moves n messages the inbox took (counted as delivered when bind
// handed them to the inbox) to returned: the run ended before any request
// carried them, so they never reached the worker's model (D8 counts delivered
// and undelivered messages apart).
func (c *workerChanges) handBack(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.delivered = max(0, c.delivered-n)
	c.returned += n
}

// Text is the readable change list: the files with their write counts, then the
// shell commands that ran. "" when the worker changed nothing.
func (c *workerChanges) Text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var b strings.Builder
	for _, name := range c.files {
		fmt.Fprintf(&b, "- %s (%d write(s))\n", name, c.writes[name])
	}
	for _, run := range c.shells {
		fmt.Fprintf(&b, "- $ %s (exit %s)\n", run.cmd, run.exit)
	}
	// Every run is either listed or omitted (a dropped new run and an evicted
	// listed one both land here), so the difference is the omitted count.
	if extra := c.shellRuns - len(c.shells); extra > 0 {
		fmt.Fprintf(&b, "- ... and %d more command(s)\n", extra)
	}
	return strings.TrimRight(b.String(), "\n")
}

// Fill copies the change list and the counters into the report. Returned (the
// messages that did not reach the worker) is the caller's: it owns their text.
func (c *workerChanges) Fill(rep *native.AgentReport) {
	text := c.Text()
	c.mu.Lock()
	defer c.mu.Unlock()
	rep.Changes = text
	rep.Files = append([]string(nil), c.files...)
	rep.FilesChanged = len(c.files)
	rep.ShellRuns = c.shellRuns
	rep.SteersDelivered = c.delivered
	rep.SteersReturned += c.returned
	rep.Denied = c.denied
	rep.Approvals = c.approvals
}

// changesRegistry counts the calls that really ran: it wraps the approval
// stack, so a call the approver refused, or one whose tool failed, never lands
// in the change list.
type changesRegistry struct {
	inner interface {
		agentcore.ToolRegistry
		tools.Lookup
	}
	ch *workerChanges
}

func (r *changesRegistry) ListTools(ctx context.Context) ([]agentcore.ToolSchema, error) {
	return r.inner.ListTools(ctx)
}

func (r *changesRegistry) Get(name string) (agentcore.Tool, error) { return r.inner.Get(name) }

func (r *changesRegistry) ExecuteTool(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	res, err := r.inner.ExecuteTool(ctx, call)
	if err == nil && res != nil && !res.IsError {
		r.ch.record(call, res)
	}
	return res, err
}

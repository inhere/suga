package wiring

import (
	"context"
	"fmt"
	"path/filepath"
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

// workerChanges is what one worker did: the files its successful writes touched
// (with how often), the shell commands that ran, and the counters the parent
// reads in the result (approvals, refusals, steers). It is safe for concurrent
// use: a worker's tool calls may run in parallel.
type workerChanges struct {
	cwd string

	mu        sync.Mutex
	files     []string // first-write order, display paths
	writes    map[string]int
	shells    []string // redacted, cut commands, capped at maxShellListed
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

// record notes one successful call; reads and other tools change nothing.
func (c *workerChanges) record(call agentcore.ToolCall) {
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
		if len(c.shells) < maxShellListed {
			c.shells = append(c.shells, command)
		}
	}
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
	for _, command := range c.shells {
		fmt.Fprintf(&b, "- $ %s\n", command)
	}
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
		r.ch.record(call)
	}
	return res, err
}

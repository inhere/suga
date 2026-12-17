package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// AgentWorker is the sub-agent type that may write files and run commands in
// its own workspace root (cwd). It is offered only after SetWorker(true); every
// write is judged by the main session's policy, and what needs a person is
// asked through the main session (see the design: writable sub-agent).
const AgentWorker = "worker"

// SetWorker offers type worker (and the cwd argument) in the schema; the host
// decides by entry point and by the agents.worker setting.
func (t *AgentTool) SetWorker(on bool) { t.worker = on }

// maxFilesLabel bounds the files label (a JSON array of written paths).
const maxFilesLabel = 50

// workerDescription is the worker paragraph of the tool description: hints
// for the model only, nothing here is enforced at run time.
const workerDescription = "\n\nType worker is a sub-agent that can also write files and run shell commands, " +
	"in the workspace root cwd (default: this session's), and returns a change list with its report. " +
	"Hand each worker one change with a clear boundary, and name the acceptance command that proves it. " +
	"When checking, read that command's exit code in the change list (`- $ <cmd> (exit N)`), " +
	"and read only the files the list names. " +
	"Workers running in parallel must not edit the same files: when they might overlap, run them one after another, " +
	"or first create a git worktree with shell and give each worker its own through cwd, then merge the results yourself. " +
	"A background worker's result reaches you with your next request; task send adds requirements while it runs. " +
	"When a worker needs approval it sends you an approval request: pass it to the person with task approve, " +
	"or refuse it with task deny. " +
	"Under ACP a background task may be ended when the prompt ends, so task wait for it within the same prompt."

// addWorkerSchema adds worker to the type enum.
func (t *AgentTool) addWorkerSchema(props map[string]any) {
	if typ, ok := props["type"].(map[string]any); ok {
		enum, _ := typ["enum"].([]any)
		desc, _ := typ["description"].(string)
		props["type"] = map[string]any{"type": "string", "enum": append(append([]any{}, enum...), AgentWorker),
			"description": desc + "; worker: also writes files and runs commands in cwd, returns a change list"}
	}
}

// addCwdSchema adds cwd to every sub-agent type: it is the sub-agent's
// workspace root, so a subdirectory narrows the tree its file tools read.
func (*AgentTool) addCwdSchema(props map[string]any) {
	props["cwd"] = map[string]any{"type": "string", "description": "Workspace root: an existing directory in the workspace " +
		"or an allowed added directory (worker: :rw only; default: current workspace); a subdirectory narrows reads."}
}

// checkCwdArgs validates the type and cwd arguments before anything else runs:
// worker must be on, and cwd is trimmed into req.Cwd for every type. The host
// checks the directory against the workspace and added directories.
func (t *AgentTool) checkCwdArgs(req *AgentRequest, cwd any) error {
	text, _ := cwd.(string)
	text = strings.TrimSpace(text)
	if req.Type == AgentWorker && !t.worker {
		return errors.New("agent: type worker is not available")
	}
	req.Cwd = text
	return nil
}

// hasWorkerReport reports whether rep holds anything a worker (or a delivered
// message) left: a change list, files, counters or undelivered messages.
func hasWorkerReport(rep AgentReport) bool {
	return rep.Changes != "" || len(rep.Returned) > 0 || len(rep.Files) > 0 || rep.FilesChanged != 0 ||
		rep.ShellRuns != 0 || rep.SteersDelivered != 0 || rep.SteersReturned != 0 || rep.Denied != 0 || rep.Approvals != 0
}

// workerCounts is the counters in a fixed order, for the text and the end event.
func workerCounts(rep AgentReport) [][2]any {
	return [][2]any{{"files_changed", rep.FilesChanged}, {"shell_runs", rep.ShellRuns},
		{"steers_delivered", rep.SteersDelivered}, {"steers_returned", rep.SteersReturned},
		{"denied", rep.Denied}, {"approvals", rep.Approvals}}
}

// workerSection is the change list that closes a worker's result on every end
// path (finished, failed, timed out, killed, foreground): the host's change
// text, the counters, and the messages that never reached the worker. It is ""
// for a read-only type with nothing to say, and otherwise starts with a newline
// (it follows the footer line).
func workerSection(req AgentRequest, rep AgentReport) string {
	if req.Type != AgentWorker && !hasWorkerReport(rep) {
		return ""
	}
	var b strings.Builder
	if req.Type == AgentWorker {
		b.WriteString("\n[worker changes")
		if req.Cwd != "" {
			b.WriteString(" in " + req.Cwd)
		}
		b.WriteString("]\n")
		if c := strings.TrimSpace(rep.Changes); c != "" {
			b.WriteString(c)
		} else {
			b.WriteString("(no changes reported)")
		}
		parts := make([]string, 0, 6)
		for _, kv := range workerCounts(rep) {
			parts = append(parts, fmt.Sprintf("%s=%d", kv[0], kv[1]))
		}
		b.WriteString("\n[" + strings.Join(parts, " ") + "]")
	} else if c := strings.TrimSpace(rep.Changes); c != "" {
		b.WriteString("\n" + c)
	}
	if len(rep.Returned) > 0 {
		b.WriteString("\n[messages that did not reach the sub-agent]")
		for _, m := range rep.Returned {
			b.WriteString("\n- " + m)
		}
	}
	return b.String()
}

// workerMeta adds a worker's counters and cwd to a foreground result's metadata.
func workerMeta(meta map[string]any, req AgentRequest, rep AgentReport) {
	if req.Type != AgentWorker {
		return
	}
	meta["cwd"] = req.Cwd
	for _, kv := range workerCounts(rep) {
		meta[kv[0].(string)] = kv[1]
	}
}

// startWorkerLabels marks a worker task at its start, so the listing shows its
// type and root while it runs.
func startWorkerLabels(r tasks.Reporter, req AgentRequest) {
	if req.Type == AgentWorker {
		r.Label("agent_type", AgentWorker)
		r.Label("cwd", req.Cwd)
	}
}

// endWorkerReport writes the counters and the written-file list of a finished
// background run to the task (its end event reaches the trace). A read-only
// run writes them only when something non-zero came back (e.g. delivered
// messages), so its end event stays as it was.
func endWorkerReport(r tasks.Reporter, req AgentRequest, rep AgentReport) {
	if req.Type != AgentWorker && !hasWorkerReport(rep) {
		return
	}
	for _, kv := range workerCounts(rep) {
		r.Count(kv[0].(string), kv[1].(int))
	}
	if req.Type == AgentWorker || len(rep.Files) > 0 {
		files := rep.Files
		if len(files) > maxFilesLabel {
			files = files[:maxFilesLabel]
		}
		if files == nil {
			files = []string{}
		}
		if data, err := json.Marshal(files); err == nil {
			r.Label("files", string(data))
		}
	}
}

package wiring

import (
	"context"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// WorkerOptions is what an entry gives the runtime to run workers (sub-agents
// that may write). Enabled is the entry's switch: chat, ACP with a writable
// session, sugasdk with AllowWrite. The other fields are the ACP seams.
type WorkerOptions struct {
	Enabled bool
	Origin  *tools.ExternalOrigin // ACP: session-level set
	Policy  tools.WorkerPolicy    // ACP
	Asker   tools.WorkerAsker     // ACP: the prompt's gate
}

// wireWorker connects the worker pieces (wiring only: the judgement lives in
// worker_judge.go). A nil sa or agentTool (agents.enabled: false) skips it, and
// the agent tool then never offers type worker. taskTool may be nil too
// (no Tasks, or tools.disabled dropped task): the worker still runs, only
// background features that need the task tool are skipped.
func wireWorker(opts Options, sa *subAgents, agentTool *native.AgentTool, taskTool *native.TaskTool,
	chat *chatApprover, origin *tools.ExternalOrigin, judge *originJudge, allowWrite bool, settings appconfig.AgentSettings) {
	if sa == nil || agentTool == nil {
		return
	}
	// The entry decides: SetWorker never looks at anything but the options, the
	// agents.worker setting, the write switch and --read-only.
	on := opts.Worker.Enabled && settings.Worker && allowWrite && !opts.ReadOnly
	agentTool.SetWorker(on)
	if !on {
		return
	}
	sa.worker = &workerHost{chat: chat, policy: opts.Worker.Policy, asker: opts.Worker.Asker, origin: origin,
		judge: judge, parent: sa.fork, tasks: opts.Tasks, approval: opts.ApprovalMode, translator: sa.translator}
	wireTaskApprovals(sa.worker, taskTool, chat)
	if chat == nil {
		// sugasdk: the host Approver is asked in the policy layer.
		if opts.Worker.Policy == nil {
			sa.worker.fallback = opts.Approver
		}
		return
	}
	// The origin layer's "allow this snippet" is recorded on the main session's
	// set; the outside layer's [w] answer is recorded on the worker's own
	// sub-session.
	chat.SetExternalOrigin(origin)
	chat.SetSessionMetaAppender(appendSessionMetaList)
}

// appendSessionMetaList appends value to a session meta list through a store
// handle of its own (the runtime's store opens after the worker wiring).
func appendSessionMetaList(ctx context.Context, sessionID, key, value string) error {
	dbPath, err := appconfig.ResolveCoreStorePath()
	if err != nil {
		return err
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = repo.Close() }()
	return repo.AppendSessionMetaList(ctx, sessionID, key, value)
}

// taskToolOf is the task tool registered in registry, nil when it is not there.
func taskToolOf(registry *tools.Registry) *native.TaskTool {
	t, err := registry.Get("task")
	if err != nil {
		return nil
	}
	task, _ := t.(*native.TaskTool)
	return task
}

// wireTaskApprovals connects task approve / deny to the forced Ask of the entry:
// chat asks in place; ACP's asker (the prompt's gate) comes with T9. A nil
// taskTool (tools.disabled dropped task) or no task manager wires nothing.
func wireTaskApprovals(host *workerHost, taskTool *native.TaskTool, chat *chatApprover) {
	if taskTool == nil || host.tasks == nil {
		return
	}
	var ask tools.WorkerAsker = host.asker
	if chat != nil {
		ask = workerAskFunc(chat.askWorkerInPlace)
	}
	host.approvals = &taskApprovals{tasks: host.tasks, ask: ask, wait: workerApprovalWait, tr: host.translator}
	taskTool.SetApprovals(host.approvals)
}

package tools

import (
	"context"

	"github.com/inhere/suga/pkg/agentcore/api"
)

// WorkerSource says which worker sub-agent a question or request comes from;
// it is shown with the prompt and stored with a forwarded request.
type WorkerSource struct{ TaskID, RequestID, Description, ChildSession, ParentSession string }

// WorkerVerdict is how the main session's policy judges one worker call.
type WorkerVerdict int

const (
	// WorkerAllow: the call may run.
	WorkerAllow WorkerVerdict = iota
	// WorkerRuleDeny: a rule (or an allow-list) refuses it; it becomes a plain
	// error result and is never asked.
	WorkerRuleDeny
	// WorkerAsk: a person has to answer.
	WorkerAsk
)

// WorkerQuestion is one question a worker call raises. One question is one
// layer of the main chain, asked in the chain's order (origin, danger,
// outside, policy). Call.Arguments path values are already absolute, resolved
// against Cwd (design D3.3).
type WorkerQuestion struct {
	Call api.ToolCall
	Tool api.Tool
	// Cwd is the worker's workspace root.
	Cwd string
	// Layer is "origin", "danger", "trash", "outside" or "policy".
	Layer string
	// Detail is redacted: the origin snippet and judge reason, the danger
	// reason, or the outside directory.
	Detail string
	// Forced: set by task approve; the policy layer asks even when rules or
	// auto mode would allow.
	Forced bool
	Source WorkerSource
}

// WorkerReply is the person's answer to one layer: origin allow/always
// (snippet); danger allow (typed yes); outside read/write; policy
// allow/always (a session rule). Deny is valid on every layer.
type WorkerReply string

const (
	WorkerReplyAllow  WorkerReply = "allow"
	WorkerReplyAlways WorkerReply = "always"
	WorkerReplyRead   WorkerReply = "read"
	WorkerReplyWrite  WorkerReply = "write"
	WorkerReplyDeny   WorkerReply = "deny"
)

// WorkerAsker asks the person one layer of a worker call (the main turn's own
// prompt for a foreground worker, a forced ask for a task approve).
type WorkerAsker interface {
	AskWorker(ctx context.Context, q WorkerQuestion) (WorkerReply, error)
}

// WorkerPolicy judges a worker call by the main session's policy. cwd is the
// worker's workspace root; the returned string is the reason or detail.
type WorkerPolicy interface {
	DecideWorker(ctx context.Context, call api.ToolCall, tool api.Tool, cwd string) (WorkerVerdict, string)
}

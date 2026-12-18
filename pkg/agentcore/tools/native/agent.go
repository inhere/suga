package native

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Sub-agent types (the agent tool's type argument).
const (
	AgentExplore  = "explore"  // workspace read-only tools
	AgentResearch = "research" // explore plus web_fetch and web_search
	// AgentFork starts from this conversation's request prefix and always runs
	// as a background task (read-only; only its report comes back).
	AgentFork = "fork"
)

// AgentRequest is one sub-agent run.
type AgentRequest struct {
	Type, Description, Prompt string
	// Model is the per-call model ref ("" = the default sub-agent model); a
	// fork never takes one.
	Model string
	// Agent is the agent definition's name ("" = none); the host looks it up,
	// and a fork never takes one.
	Agent string
	// ParentSession, ParentTurn and CallID name the turn's tool call that
	// started it (SubAgents.Scope fills the first two at the call).
	ParentSession, ParentTurn, CallID string
	// FromCommand marks the entries a host command starts on its own (chat's
	// :bg), where no turn runs and so no call exists to continue from: the
	// fork seed is the between-turns one. A model-driven call never sets it,
	// not even when its CallID is empty - the seed then follows CallID and
	// refuses with no_request.
	FromCommand bool
	// Background: it runs as a task; the host marks the parent session
	// tainted itself when the sub-agent read external content (the report
	// reaches the model through a notice or the task tool, not this result).
	Background bool
	// Seed is what ForkSeeder returned for a fork (a fork runs only with one);
	// the host owns its type, so it stays opaque here.
	Seed any
	// Cwd is the sub-agent's workspace root as the model gave it (the host
	// validates it against the workspace and added directories); empty means
	// the session's workspace.
	Cwd string
	// Mailbox is the background run's channel for messages from the parent
	// (the host Binds it once the child session exists) and approval requests
	// out; nil for a foreground run.
	Mailbox *tasks.Mailbox
}

// AgentReport is the outcome of a sub-agent run.
type AgentReport struct {
	SessionID string
	Report    string
	// Stop is why it ended: final, max_steps, max_tokens, timeout, cancelled,
	// context (a fork reached the context threshold) or failed.
	Stop      string
	Steps     int
	ToolCalls int
	Usage     api.Usage
	Duration  time.Duration
	// Tainted: the sub-agent read external content.
	Tainted bool
	// Model is the <provider>/<model> the sub-agent ran on; ModelChanged is
	// true when it differs from the default sub-agent model.
	Model        string
	ModelChanged bool
	// Agent is the definition the sub-agent ran with ("" = none).
	Agent string

	// What a worker did, filled by the host (zero for the read-only types);
	// see agent_worker.go. Changes is the readable change list, Files the
	// paths written, Returned the messages from the parent that never reached
	// it.
	Changes                                                                     string
	Returned, Files                                                             []string
	FilesChanged, ShellRuns, SteersDelivered, SteersReturned, Denied, Approvals int
}

// AgentChoice is one agent definition the agent tool offers through its agent
// argument.
type AgentChoice struct{ Name, Description string }

const (
	// maxAgentChoices caps the definitions listed in the schema (the enum and
	// the description share the one list): ~3KB at most, as the schema goes
	// with every request.
	maxAgentChoices = 20
	// maxChoiceDescRunes cuts one definition's description in the schema.
	maxChoiceDescRunes = 120
)

// SubAgents runs sub-agents for the agent tool; the host implements it.
type SubAgents interface {
	// Scope returns the session and turn of the tool call ctx belongs to.
	Scope(ctx context.Context) (session, turn string)
	// RunAgent runs req and returns its report; an error comes with the
	// report so far (its SessionID set when the session was created).
	RunAgent(ctx context.Context, req AgentRequest) (AgentReport, error)
}

// ForkSeeder provides the request snapshot a fork starts from. It extends
// SubAgents optionally (a type assertion), so a host that does not implement
// it keeps working: the fork type then reports itself as unavailable.
type ForkSeeder interface {
	// ForkSeed returns the seed for the fork of req (the host's own type,
	// handed back in AgentRequest.Seed) or the reason the fork cannot start.
	ForkSeed(ctx context.Context, req AgentRequest) (any, error)
}

// ForkLimitError refuses a fork because the session already runs its limit of
// background tasks: a fork waits for no slot, the caller tells the user how to
// make room.
type ForkLimitError struct{ Running, Limit int }

func (e *ForkLimitError) Error() string {
	return fmt.Sprintf("agent: %d background tasks are running (limit %d); "+
		"task wait or task kill one before starting a fork", e.Running, e.Limit)
}

// agentNoticeLines are the report lines a background sub-agent's notice shows.
const agentNoticeLines = 12

// forkNoticeRunes is how long a fork's report may be and still reach the
// session whole (footer excluded): the report is the point of a fork, so it is
// shortened only past this size.
const forkNoticeRunes = 4000

// AgentTool hands a task to a sub-agent: a model run in a session of its own
// with read-only tools; only its final report comes back, so exploring many
// files does not fill this conversation.
type AgentTool struct {
	agents SubAgents
	// tasks runs background: true sub-agents; nil hides the option.
	tasks *tasks.Manager
	// models are the refs the model argument may take (sorted by the host);
	// the argument exists only with two or more.
	models []string
	// worker offers type worker (SetWorker).
	worker bool
	// defs are the definitions the agent argument offers (sorted, capped,
	// descriptions cut; SetDefinitions); defsMore: some were left out.
	defs     []AgentChoice
	defsMore bool
}

// NewAgentTool returns the agent tool over agents.
func NewAgentTool(agents SubAgents) *AgentTool { return &AgentTool{agents: agents} }

// SetTasks enables background: true (the host owns m).
func (t *AgentTool) SetTasks(m *tasks.Manager) { t.tasks = m }

// SetModels sets the refs the model argument accepts; fewer than two hides it.
func (t *AgentTool) SetModels(refs []string) { t.models = slices.Clone(refs) }

// SetDefinitions sets the agent definitions the agent argument offers: sorted
// by name, the first 20 kept, each description cut to 120 characters. Nil or
// empty hides the argument, leaving the schema as it was without definitions.
func (t *AgentTool) SetDefinitions(choices []AgentChoice) {
	t.defs, t.defsMore = nil, false
	if len(choices) == 0 {
		return
	}
	sorted := slices.Clone(choices)
	slices.SortFunc(sorted, func(a, b AgentChoice) int { return strings.Compare(a.Name, b.Name) })
	if len(sorted) > maxAgentChoices {
		sorted, t.defsMore = sorted[:maxAgentChoices], true
	}
	for i := range sorted {
		// One line each: the description lists them line by line.
		d := strings.Join(strings.Fields(sorted[i].Description), " ")
		if r := []rune(d); len(r) > maxChoiceDescRunes {
			d = string(r[:maxChoiceDescRunes])
		}
		sorted[i].Description = d
	}
	t.defs = sorted
}

func (t *AgentTool) Name() string { return "agent" }

// Description skips the type restatement: the type parameter's own description
// names both values and what each gets (docs/research/
// 2026-10-23-fixed-prefix-tools-report.md 三 #21).
func (t *AgentTool) Description() string {
	// What the sub-agent starts from differs by type, so the sentence says both;
	// fork is offered only together with tasks, so an explore/research-only tool
	// does not mention it.
	starts := "it sees nothing of this conversation"
	if t.tasks != nil {
		starts = "explore and research start empty, seeing nothing of this conversation, while fork carries all of it"
	}
	desc := "Hand a self-contained exploration or research task to a sub-agent: it works in a context of its own with " +
		"read-only tools and returns only its report, so reading many files does not fill this conversation. " +
		"Use it when the task means reading or searching widely (tracing callers across a codebase, comparing " +
		"implementations, surveying a dependency) and you only need the conclusion; for one or two files, read them " +
		"yourself. Give it a full prompt: what to find, where, and what the report should hold (findings with " +
		"file:line). The sub-agent cannot write files, run commands or ask the user; " + starts + ". " +
		"Its report is the result: do not repeat its searches to check it; read only what you then need to change. " +
		"When the report lacks evidence, read only the file:line it names."
	if t.worker {
		desc += workerDescription
	}
	if t.tasks != nil {
		desc += " With background: true it runs as a background task and returns a task id at once; you are told " +
			"when it ends (task wait / task output read its report): start several to explore in parallel. " +
			"Then do work that does not overlap it, or task wait for it: do not explore what it covers yourself."
	}
	return desc
}

// ToolMeta: it only reads (through its sub-agent), so it needs no approval
// and is available in read-only sessions.
func (*AgentTool) ToolMeta() tools.Meta {
	return tools.Meta{Category: tools.CategoryOther, ReadOnly: true}
}

func (t *AgentTool) Schema() api.ToolSchema {
	types := []any{AgentExplore, AgentResearch}
	typeDesc := "explore (default): workspace read tools; research: also the web"
	props := map[string]any{
		"description": map[string]any{"type": "string", "description": "A short label for the task (3-8 words), shown to the user"},
		"prompt":      map[string]any{"type": "string", "description": "The full task for the sub-agent: what to find, where to look, what to report"},
		"type":        map[string]any{"type": "string", "enum": types, "description": typeDesc},
	}
	if t.tasks != nil {
		// A fork always runs as a task, so it is offered only with one.
		types = append(types, AgentFork)
		props["type"] = map[string]any{"type": "string", "enum": types, "description": typeDesc +
			"; fork: carries this whole conversation's context, runs in the background, read-only"}
		props["background"] = map[string]any{"type": "boolean", "description": "Run as a background task: return a task id at once, report when it ends"}
	}
	t.addCwdSchema(props)
	if t.worker {
		t.addWorkerSchema(props)
	}
	if len(t.models) >= 2 {
		// []any like type's enum: the agentcore pre-validation then rejects a
		// value outside the list before Execute runs.
		enum := make([]any, len(t.models))
		for i, ref := range t.models {
			enum[i] = ref
		}
		props["model"] = map[string]any{"type": "string", "enum": enum,
			"description": "Model for this sub-agent; omit for the default sub-agent model. Not for type fork."}
	}
	if len(t.defs) > 0 {
		enum := make([]any, len(t.defs))
		var b strings.Builder
		b.WriteString("Run the sub-agent with this agent definition: its instructions are added, it may narrow the tools " +
			"and set the model; omit for none. Not for type fork. Available:")
		for i, d := range t.defs {
			enum[i] = d.Name
			b.WriteString("\n" + d.Name + ": " + d.Description)
		}
		if t.defsMore {
			b.WriteString("\n(more definitions: suga agent ls)")
		}
		props["agent"] = map[string]any{"type": "string", "enum": enum, "description": b.String()}
	}
	return api.ToolSchema{Name: t.Name(), Description: t.Description(), InputSchema: map[string]any{
		"type": "object", "properties": props, "required": []any{"description", "prompt"},
	}}
}

func (t *AgentTool) Execute(ctx context.Context, call api.ToolCall) (*api.ToolResult, error) {
	args := call.Arguments
	req := AgentRequest{CallID: call.CallID}
	req.Description, _ = args["description"].(string)
	req.Prompt, _ = args["prompt"].(string)
	req.Type, _ = args["type"].(string)
	req.Description, req.Prompt, req.Type = strings.TrimSpace(req.Description), strings.TrimSpace(req.Prompt), strings.TrimSpace(req.Type)
	if req.Type == "" {
		req.Type = AgentExplore
	}
	if err := t.checkCwdArgs(&req, args["cwd"]); err != nil {
		return nil, err
	}
	if req.Type != AgentWorker && !slices.Contains([]string{AgentExplore, AgentResearch, AgentFork}, req.Type) {
		return nil, fmt.Errorf("agent: type must be explore, research or fork, got %q", req.Type)
	}
	model, _ := args["model"].(string)
	if req.Model = strings.TrimSpace(model); req.Model != "" {
		// Before Scope(): a refused call must not touch the session.
		if req.Type == AgentFork {
			return nil, errors.New("agent: model cannot be used with type fork (a fork runs on this session's model to reuse its cache)")
		}
		// Fallback for direct calls; the pre-validation rejects it first.
		if !slices.Contains(t.models, req.Model) {
			return nil, fmt.Errorf("agent: model %q is not configured; choose one of: %s", req.Model, strings.Join(t.models, ", "))
		}
	}
	agent, _ := args["agent"].(string)
	if req.Agent = strings.TrimSpace(agent); req.Agent != "" && req.Type == AgentFork {
		// Before Scope(), like model: a fork carries the whole conversation, so
		// a definition's instructions on top of it would be unclear.
		return nil, errors.New("agent: agent cannot be used with type fork (a fork runs as this session, not as a definition)")
	}
	if req.Prompt == "" {
		return nil, errors.New("agent: prompt is required")
	}
	if req.Description == "" {
		req.Description = firstWords(req.Prompt, 6)
	}
	req.ParentSession, req.ParentTurn = t.agents.Scope(ctx)
	if req.Type == AgentFork {
		// background is ignored: a fork has no synchronous form (it would be a
		// plain sub-agent run).
		return t.executeFork(ctx, call, req), nil
	}
	if bg, _ := args["background"].(bool); bg && t.tasks != nil {
		return t.startBackground(ctx, call, req)
	}
	rep, err := t.agents.RunAgent(ctx, req)
	if err != nil && ctx.Err() != nil {
		return nil, err // the turn was cancelled: it ends with it
	}
	return agentResult(call, req, rep, err), nil
}

// agentResult is the tool result of a sub-agent run. A failure is a tool
// error (not a Go error) so the host still sees the metadata, the taint mark
// included.
func agentResult(call api.ToolCall, req AgentRequest, rep AgentReport, err error) *api.ToolResult {
	meta := map[string]any{"child_session_id": rep.SessionID, "agent_type": req.Type, "description": req.Description,
		"steps": rep.Steps, "tool_calls": rep.ToolCalls, "duration_ms": rep.Duration.Milliseconds(), "background": req.Background,
		"input_tokens": rep.Usage.InputTokens, "cache_read_tokens": rep.Usage.CacheReadTokens,
		"output_tokens": rep.Usage.OutputTokens, "cost_usd": rep.Usage.CostUSD, "stop": rep.Stop}
	if rep.Tainted {
		meta["external"] = true // the report carries what the sub-agent read
	}
	if rep.Model != "" {
		meta["model"] = rep.Model
	}
	if rep.Agent != "" {
		meta["agent"] = rep.Agent // the trace takes its agent attr from here
	}
	workerMeta(meta, req, rep)
	res := &api.ToolResult{CallID: call.CallID, Name: "agent", Metadata: meta}
	if err != nil {
		res.IsError = true
		res.Content = fmt.Sprintf("sub-agent failed: %v\n%s", err, agentFooter(req.Type, rep)) + workerSection(req, rep)
		return res
	}
	res.Content = strings.TrimSpace(rep.Report) + "\n\n" + agentFooter(req.Type, rep) + workerSection(req, rep)
	return res
}

// agentFooter is the closing line of a report: where it ran and what it cost.
// A run that left the default sub-agent model names that model too, so the
// caller knows which one wrote the report; every other run keeps the old text.
// A run with an agent definition names its type and the definition.
func agentFooter(typ string, rep AgentReport) string {
	id := orNone(rep.SessionID)
	if rep.Agent != "" {
		id += " · " + typ + " · " + rep.Agent
	}
	model := ""
	if rep.ModelChanged {
		model = " · " + rep.Model
	}
	return fmt.Sprintf("[sub-agent %s · %d steps · in %s (cache %s) / out %s · %s · stop=%s%s]",
		id, rep.Steps, kTokens(rep.Usage.InputTokens), kTokens(rep.Usage.CacheReadTokens),
		kTokens(rep.Usage.OutputTokens), rep.Duration.Round(time.Second), orNone(rep.Stop), model)
}

// startBackground runs req as an agent task: the report goes to the task's
// output and, on its end, a notice with it (a fork's whole report up to its
// size limit: see agentNotice).
func (t *AgentTool) startBackground(ctx context.Context, call api.ToolCall, req AgentRequest) (*api.ToolResult, error) {
	info, err := t.startAgentTask(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("agent: background: %w", err)
	}
	return startedResult(call, req, info), nil
}

// executeFork starts a fork task for the model. A refusal (no seed, the task
// limit) is a tool error result: the model reports it and the turn goes on.
func (t *AgentTool) executeFork(ctx context.Context, call api.ToolCall, req AgentRequest) *api.ToolResult {
	info, err := t.StartFork(ctx, req)
	if err != nil {
		return forkRefusal(call, err)
	}
	return startedResult(call, req, info)
}

// StartFork starts req as a fork task and returns the task. The agent tool and
// the :bg command both start forks here, so both refuse in the same way.
func (t *AgentTool) StartFork(ctx context.Context, req AgentRequest) (tasks.Info, error) {
	req.Type, req.Background = AgentFork, true
	// The marker stays as the caller set it: the seed path depends on it.
	if t.tasks == nil {
		return tasks.Info{}, errors.New("agent: fork needs background tasks")
	}
	seeder, ok := t.agents.(ForkSeeder)
	if !ok {
		return tasks.Info{}, errors.New("agent: fork is not available")
	}
	// Refuse at the limit instead of queueing (D5). The manager refuses too, but
	// only here are the numbers known, for the message the caller shows.
	running, limit := len(t.tasks.Running(api.SessionIDFrom(ctx))), t.tasks.Limits().MaxRunning
	if limit > 0 && running >= limit {
		return tasks.Info{}, &ForkLimitError{Running: running, Limit: limit}
	}
	// The seed comes after the checks: a fork that cannot start must not pay for
	// (or be refused by) a request snapshot it never uses.
	seed, err := seeder.ForkSeed(ctx, req)
	if err != nil {
		return tasks.Info{}, err
	}
	req.Seed = seed
	return t.startAgentTask(ctx, req)
}

// startAgentTask starts the task behind both kinds of background sub-agent
// (plain and fork): the report goes to its output, its end notice to the
// session, its counters and labels to the trace. The notice differs for a fork
// (D4): its report is what the caller waited for, so it travels whole up to
// forkNoticeRunes; a plain agent keeps sending its first lines.
func (t *AgentTool) startAgentTask(ctx context.Context, req AgentRequest) (tasks.Info, error) {
	req.Background = true
	// Every background sub-agent gets a mailbox: task send reaches it, a worker
	// files approval requests through it. The same one is on the Spec (the
	// manager closes it when the task ends) and on the request (the host binds
	// the child session to it).
	mb := tasks.NewMailbox()
	req.Mailbox = mb
	return t.tasks.Start(ctx, tasks.Spec{Kind: "agent", Summary: "agent: " + req.Description, NoEndNotice: true, Mailbox: mb,
		Run: func(ctx context.Context, out io.Writer, r tasks.Reporter) (int, error) {
			// Before RunAgent: from here Notify and the progress work, and a
			// request filed by the child finds its Reporter.
			mb.Attach(r)
			startWorkerLabels(r, req)
			if req.Model != "" {
				// The requested ref is known before the run: the listing can show it
				// while the task still runs; the model it really used comes at the end.
				r.Label("model_param", req.Model)
			}
			rep, err := t.agents.RunAgent(ctx, req)
			// Messages that never reached a child session come back in the result.
			if left := mb.Close(); len(left) > 0 {
				rep.Returned = append(rep.Returned, left...)
				rep.SteersReturned += len(left)
			}
			// What the sub-agent spent and where it ran go to the task's end
			// event (trace, --analyze), as on a synchronous call's tool event.
			r.Count("steps", rep.Steps)
			r.Count("tool_calls", rep.ToolCalls)
			r.Count("input_tokens", rep.Usage.InputTokens)
			r.Count("cache_read_tokens", rep.Usage.CacheReadTokens)
			r.Count("output_tokens", rep.Usage.OutputTokens)
			r.Label("child_session_id", rep.SessionID)
			r.Label("stop", rep.Stop)
			r.Label("cost_usd", strconv.FormatFloat(rep.Usage.CostUSD, 'f', -1, 64))
			if rep.Model != "" {
				r.Label("model", rep.Model)
			}
			if rep.Agent != "" {
				r.Label("agent", rep.Agent) // the trace takes its agent attr from here
			}
			if req.Type == AgentFork {
				// The kind stays "agent" (the consumers of Kind look for the
				// "agent: " summary); the label is what tells a fork apart.
				r.Label("agent_type", AgentFork)
			}
			endWorkerReport(r, req, rep)
			footer := agentFooter(req.Type, rep)
			section := workerSection(req, rep)
			if err != nil {
				if r.Killed() {
					// The task was ended on purpose (:tasks -k, chat exit): the report is
					// cancelled with it, and a failure notice would wake a turn nobody
					// asked for (its notice used to interrupt the line being typed).
					fmt.Fprintf(out, "已终止\n%s%s\n", footer, section)
					// The change list still reaches the session, but quietly: a
					// wake-up would start a turn nobody asked for.
					if section != "" {
						mb.QuietNotify(fmt.Sprintf("agent %q was killed%s", req.Description, section))
					}
					return 1, nil
				}
				fmt.Fprintf(out, "sub-agent failed: %v\n%s%s\n", err, footer, section)
				r.Label("agent_done", "1")
				r.Notify(fmt.Sprintf("agent %q failed: %v (%s)", req.Description, err, footer) + section)
				return 1, nil
			}
			fmt.Fprintf(out, "%s\n\n%s%s\n", strings.TrimSpace(rep.Report), footer, section)
			// No Progress: it would return a task wait before the end.
			r.Label("agent_done", "1")
			r.Notify(agentNotice(req, rep) + "\n" + footer + section)
			return 0, nil
		}})
}

// agentNotice is the notice a finished background sub-agent leaves: the start
// of its report. Only a fork carries the report whole (D4), up to its size
// limit; a longer one, and every plain agent, is cut to its first lines.
func agentNotice(req AgentRequest, rep AgentReport) string {
	head, cut := firstLines(rep.Report, agentNoticeLines)
	if req.Type == AgentFork {
		if body := strings.TrimSpace(rep.Report); utf8.RuneCountInString(body) <= forkNoticeRunes {
			// Runes, not bytes: the directive allows 4000 characters of report.
			head, cut = body, false
		} else {
			cut = true // the head holds every line it can, not all the text
		}
	}
	text := fmt.Sprintf("agent %q finished (stop=%s):\n%s", req.Description, rep.Stop, head)
	if cut {
		text += "\n[report cut; task output reads it all]"
	}
	return text
}

// startedResult is the tool result telling the model the task started.
func startedResult(call api.ToolCall, req AgentRequest, info tasks.Info) *api.ToolResult {
	kind := "agent"
	if req.Type == AgentFork {
		kind = "fork"
	}
	meta := map[string]any{"task_id": info.ID, "background": true, "description": req.Description, "agent_type": req.Type}
	if req.Agent != "" {
		meta["agent"] = req.Agent
	}
	return &api.ToolResult{
		CallID: call.CallID,
		Name:   "agent",
		Content: fmt.Sprintf("[background %s task %s started: %s]\nYou are told when it ends with the start of its report; "+
			"task wait blocks on it, task output reads the whole report, task kill stops it.", kind, info.ID, req.Description),
		Metadata: meta,
	}
}

// forkRefusal is the tool result of a fork the host did not start: the model
// gets the reason and, when the host has an explanation for the user, its hint.
func forkRefusal(call api.ToolCall, err error) *api.ToolResult {
	text := err.Error()
	if !strings.HasPrefix(text, "agent: ") {
		text = "agent: " + text
	}
	var hint interface{ Hint() string }
	if errors.As(err, &hint) {
		if h := hint.Hint(); h != "" {
			text += "\n" + h
		}
	}
	return &api.ToolResult{CallID: call.CallID, Name: "agent", IsError: true, Content: text,
		Metadata: map[string]any{"agent_type": AgentFork}}
}

// firstWords is up to n words of s, as a default description.
func firstWords(s string, n int) string {
	words := strings.Fields(s)
	if len(words) > n {
		words = words[:n]
	}
	return strings.Join(words, " ")
}

// firstLines is the first n lines of s and whether more followed.
func firstLines(s string, n int) (string, bool) {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n"), false
	}
	return strings.Join(lines[:n], "\n"), true
}

// kTokens renders a token count as 85k / 1.2M / 640.
func kTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%dk", n/1000)
	default:
		return fmt.Sprint(n)
	}
}

func orNone(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

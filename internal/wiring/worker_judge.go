package wiring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/inhere/suga/internal/judge/originjudge"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// workerApprover is the approval layer of one worker. The invariant: a worker
// never gets a permission the main session would not get in the same entry
// (chat, ACP, sugasdk). A rule deny always wins and is never turned into a
// question; the other layers run in the main chain's order, and only chat asks.
//
// Judgement order of Decide:
//  1. absArgs: path arguments become absolute against the worker's cwd.
//  2. whitelist: a tool outside workerTools is refused.
//  3. policy pre-judgement for every tool, read-only ones included (chat:
//     classifyWorker, ACP: policy.DecideWorker, sugasdk: none). RuleDeny is
//     returned at once, without any question. Read-only tools then go on to 7.
//  4. hard dangerous delete: refused.
//  5. external origin (not in trust): the verdict model runs first, also for a
//     remembered snippet. allow passes; deny refuses; ask/error/none refuses in
//     ACP and sugasdk (V11, V9) and asks the person in chat (a remembered
//     snippet passes, without counting as confirmed).
//  6. non-hard dangerous delete: chat asks the danger layer (a typed yes lets
//     the call run); ACP and sugasdk refuse (V11); trust leaves it to the next layer.
//     A file_remove too big for the trash (tools.remove.trash_max_bytes) is
//     asked the same way, in every tier (trash layer); only a yes lets it
//     delete for good.
//  7. outside directory (chat with chat.ask_outside_dirs): the outside layer.
//  8. policy layer: asked when the pre-judgement said Ask (always in sugasdk,
//     through the host Approver) and the origin question did not already
//     confirm the call; Allow passes.
type workerApprover struct {
	host          *workerHost
	cwd           string
	clock         *personal.PausableClock
	ch            *workerChanges
	run           *workerRun
	description   string
	parentSession string
	background    bool
	// forward hands a question of a background worker to the person (T7a);
	// nil refuses: there is no terminal of the main turn to ask on.
	// The answer comes back too, so a refusal can say why (task deny reason,
	// approval wait timeout).
	forward func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, tasks.ApprovalAnswer, error)
}

func (s *subAgents) newWorkerApprover(req native.AgentRequest, cwd string, clock *personal.PausableClock, ch *workerChanges, run *workerRun) tools.Approver {
	return &workerApprover{host: s.worker, cwd: cwd, clock: clock, ch: ch, run: run,
		description: req.Description, parentSession: req.ParentSession, background: req.Background}
}

func (a *workerApprover) text(key string, args map[string]any) string {
	return workerText(a.host.translator, "model.worker.refuse."+key, args)
}

// refuse is a refusal that is not a person's "no" (not counted by the denial limit).
func (a *workerApprover) refuse(key string, args map[string]any) error {
	return workerRefusal(a.text(key, args))
}

func (a *workerApprover) source() tools.WorkerSource {
	return tools.WorkerSource{Description: a.description, ChildSession: a.run.sessionID(), ParentSession: a.parentSession}
}

// callState records whether a person answered yes to something in this call.
type callState struct {
	human bool
	// answer is the mailbox answer of a forwarded request (background worker).
	answer tasks.ApprovalAnswer
}

func (a *workerApprover) Decide(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool) (err error) {
	st := &callState{}
	defer func() {
		if err == nil && st.human {
			a.ch.addApproval()
		}
	}()
	call = a.absArgs(call)
	if !workerToolSet()[call.Name] {
		return a.refuse("not_available", map[string]any{"name": call.Name})
	}
	meta := tools.MetaOf(tool)
	verdict, reason := a.classify(ctx, call, tool)
	if verdict == tools.WorkerRuleDeny {
		return a.ruleDenied(call, reason)
	}
	confirmed := false
	if !meta.ReadOnly && !meta.AgentState {
		dangerReason, hard := dangerOf(call, tool)
		if dangerReason != "" {
			tools.ReportDanger(ctx, dangerReason)
		}
		if hard {
			return a.refuse("hard_danger", map[string]any{"reason": dangerReason})
		}
		var err error
		if confirmed, err = a.originLayer(ctx, call, tool, meta, st); err != nil {
			return err
		}
		if dangerReason != "" && a.host.approval != tools.ApprovalModeTrust {
			return a.dangerLayer(ctx, call, tool, dangerReason, st)
		}
		// Too big for the trash: asked in every approval tier, like a danger.
		if over, ok := trashOverflowOf(call, tool); ok {
			return a.trashLayer(ctx, call, tool, over, st)
		}
	}
	if err := a.outsideLayer(ctx, call, tool, st); err != nil {
		return err
	}
	return a.policyLayer(ctx, call, tool, confirmed, st)
}

// classify is the policy pre-judgement (step 3). sugasdk has none: it answers
// Ask so that the host Approver decides in the policy layer.
func (a *workerApprover) classify(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool) (tools.WorkerVerdict, string) {
	switch h := a.host; {
	case h.chat != nil:
		return h.chat.classifyWorker(call, tool, a.cwd)
	case h.policy != nil:
		return h.policy.DecideWorker(ctx, call, tool, a.cwd)
	}
	return tools.WorkerAsk, ""
}

func (a *workerApprover) ruleDenied(call agentcore.ToolCall, rule string) error {
	return a.refuse("rule", map[string]any{"name": call.Name, "rule": rule})
}

// denial classifies a deny answer: a rule that appeared while asking wins and
// is a refusal; otherwise it is the person's no, which counts toward the limit.
func (a *workerApprover) denial(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, st *callState) error {
	if verdict, rule := a.classify(ctx, call, tool); verdict == tools.WorkerRuleDeny {
		return a.ruleDenied(call, rule)
	}
	a.ch.addDenied()
	return tools.Denied(a.denialText(call.Name, st.answer))
}

// denialText is what the worker model reads when a call is denied. A request
// the main agent refused with task deny carries its reason (redacted and cut;
// a generic line without one), a request that waited out the cap says so; every
// other denial keeps the person's plain refusal.
func (a *workerApprover) denialText(name string, ans tasks.ApprovalAnswer) string {
	tr := func(key string, args map[string]any) string {
		return workerText(a.host.translator, "model.worker.deny."+key, args)
	}
	switch {
	case ans.Outcome == tasks.AnswerTimeout:
		return tr("timeout", map[string]any{"name": name})
	case ans.Outcome == tasks.AnswerDeny && ans.By == answeredByMainAgent:
		if reason := cleanLine(ans.Reason, workerDenyReasonRunes); reason != "" {
			return tr("reason", map[string]any{"name": name, "reason": reason})
		}
		return tr("no_reason", map[string]any{"name": name})
	}
	return "用户拒绝执行 " + name
}

// answered turns a layer's reply into the call's outcome: an allowing reply
// lets the call go on, deny is the person's refusal.
func (a *workerApprover) answered(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, reply tools.WorkerReply, err error, st *callState) error {
	if err != nil {
		return err // not a refusal: the approval layer aborts the turn
	}
	if reply == tools.WorkerReplyDeny {
		return a.denial(ctx, call, tool, st)
	}
	st.human = true
	return nil
}

// askLayer asks one layer. Foreground: chat asks in place, ACP through the
// prompt's asker (policy layer only). Background: forward, or refuse. The
// worker's clock is paused while the person thinks.
func (a *workerApprover) askLayer(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, layer, detail string, st *callState) (tools.WorkerReply, error) {
	h := a.host
	q := tools.WorkerQuestion{Call: call, Tool: tool, Cwd: a.cwd, Layer: layer, Detail: detail, Source: a.source()}
	if a.background {
		if a.forward == nil {
			return "", a.refuse("no_asker", map[string]any{"name": call.Name})
		}
		defer a.clock.Pause()()
		reply, ans, err := a.forward(ctx, q)
		st.answer = ans
		return reply, err
	}
	switch {
	case h.chat != nil:
		defer a.clock.Pause()()
		return h.chat.askWorkerInPlace(ctx, q)
	case h.asker != nil && layer == workerLayerPolicy:
		defer a.clock.Pause()()
		return h.asker.AskWorker(ctx, q)
	}
	return "", a.refuse("no_asker", map[string]any{"name": call.Name})
}

// dangerOf is the dangerous-delete finding of a shell call, like dangerGuard.
func dangerOf(call agentcore.ToolCall, tool agentcore.Tool) (reason string, hard bool) {
	checker, ok := tool.(dangerChecker)
	if !ok {
		return "", false
	}
	command, _ := call.Arguments["command"].(string)
	if hc, ok := tool.(hardDangerChecker); ok {
		return hc.DangerousDeleteKind(command)
	}
	return checker.DangerousDelete(command), false
}

// dangerLayer is step 6. A typed yes lets the call run (no later layer, like
// dangerGuard); everywhere but chat the call is refused.
func (a *workerApprover) dangerLayer(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, reason string, st *callState) error {
	if a.host.chat == nil {
		return a.refuse("danger", map[string]any{"reason": reason})
	}
	reply, err := a.askLayer(ctx, call, tool, workerLayerDanger, displaySafe(reason), st)
	return a.answered(ctx, call, tool, reply, err, st)
}

// outsideLayer is step 7: chat only, and only when the main session asks about
// outside directories; elsewhere the tool refuses the path itself.
func (a *workerApprover) outsideLayer(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, st *callState) error {
	chat := a.host.chat
	if chat == nil || !chat.askOutside || chat.addDirs == nil {
		return nil
	}
	pending, ok := native.OutsideOf(a.cwd, chat.readRoots, chat.liveDirs, call.Name, call.Arguments)
	if !ok {
		return nil
	}
	reply, err := a.askLayer(ctx, call, tool, workerLayerOutside, displaySafe(pending.Path), st)
	return a.answered(ctx, call, tool, reply, err, st)
}

// policyLayer is step 8.
func (a *workerApprover) policyLayer(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, confirmed bool, st *callState) error {
	h := a.host
	if h.chat == nil && h.policy == nil {
		// sugasdk: no pre-judgement; the host Approver decides every call.
		if h.fallback == nil || a.background {
			return a.refuse("no_asker", map[string]any{"name": call.Name})
		}
		resume := a.clock.Pause()
		err := h.fallback.Decide(ctx, call, tool)
		resume()
		if err != nil && errors.Is(err, tools.ErrDenied) {
			a.ch.addDenied()
		}
		return err
	}
	// Judged again right before the answer: a session rule added meanwhile
	// (another worker, another question) still wins.
	verdict, rule := a.classify(ctx, call, tool)
	switch verdict {
	case tools.WorkerRuleDeny:
		return a.ruleDenied(call, rule)
	case tools.WorkerAllow:
		return nil
	}
	if confirmed {
		return nil // the origin question already showed this call to the person
	}
	reply, err := a.askLayer(ctx, call, tool, workerLayerPolicy, "", st)
	if err == nil && reply != tools.WorkerReplyDeny {
		// ACP's asker does not re-judge: the rule still wins over the answer.
		if v, r := a.classify(ctx, call, tool); v == tools.WorkerRuleDeny {
			return a.ruleDenied(call, r)
		}
	}
	return a.answered(ctx, call, tool, reply, err, st)
}

// originSessions is the session chain an external-origin hit is looked up in:
// the worker's own session, then the session that dispatched it (what the
// parent read from the web is what a worker may copy).
func (a *workerApprover) originSessions(ctx context.Context) []string {
	var out []string
	for _, id := range []string{api.SessionIDFrom(ctx), a.parentSession} {
		if id != "" && (len(out) == 0 || out[0] != id) {
			out = append(out, id)
		}
	}
	return out
}

// findOrigin looks the call's arguments up along the session chain; a hit not
// yet remembered wins over a remembered one.
func (a *workerApprover) findOrigin(ctx context.Context, call agentcore.ToolCall, meta tools.Meta) (tools.OriginHit, bool) {
	find := a.host.origin.Find
	if meta.Category == tools.CategoryEdit {
		find = a.host.origin.FindIgnoringURLs
	}
	var first tools.OriginHit
	found := false
	for _, session := range a.originSessions(ctx) {
		hit, ok := find(session, call.Arguments)
		if !ok {
			continue
		}
		if !hit.Remembered {
			return hit, true
		}
		if !found {
			first, found = hit, true
		}
	}
	return first, found
}

// originLayer is step 5. confirmed reports that a person said yes to this very
// call in the origin question (the policy layer then does not ask again).
func (a *workerApprover) originLayer(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, meta tools.Meta, st *callState) (confirmed bool, err error) {
	h := a.host
	// trust does not check external origin at all, like guardExternalOrigin.
	if h.origin == nil || h.approval == tools.ApprovalModeTrust || !askOnExternalOrigin() {
		return false, nil
	}
	hit, ok := a.findOrigin(ctx, call, meta)
	if !ok {
		return false, nil
	}
	snippet := displaySafe(redact.Secrets(hit.Snippet))
	tools.ReportDanger(ctx, fmt.Sprintf("参数里有逐字复制自 %s 结果的文本：%q", hit.Tool, snippet))
	// The verdict comes first, a remembered snippet included: a remembered
	// "allow" must not let a call the verdict model denies run.
	decision, judgeReason, err := a.judgeOrigin(ctx, call, meta, hit)
	if err != nil {
		return false, err
	}
	switch decision {
	case originjudge.DecisionAllow:
		return false, nil
	case originjudge.DecisionDeny:
		return false, a.refuse("origin_judge", map[string]any{"name": call.Name, "tool": hit.Tool, "reason": judgeReason})
	}
	if h.chat == nil {
		return false, a.refuse("origin", map[string]any{"name": call.Name, "tool": hit.Tool, "snippet": snippet})
	}
	if hit.Remembered {
		tools.ReportOriginRemembered(ctx, "hit")
		return false, nil // not confirmed by the person: the policy layer still decides
	}
	detail := snippet
	if judgeReason != "" {
		detail += "；裁决：" + judgeReason
	}
	// The answer "allow this snippet" is recorded on the main session's set.
	askCtx := ctx
	if a.parentSession != "" {
		askCtx = api.WithSessionID(ctx, a.parentSession)
	}
	reply, askErr := a.askLayer(askCtx, call, tool, workerLayerOrigin, detail, st)
	if err := a.answered(ctx, call, tool, reply, askErr, st); err != nil {
		return false, err
	}
	return true, nil
}

// judgeOrigin runs the verdict model on the parent's latest typed request. An
// empty decision means "no verdict" (no model, no parent runner, a failure): the
// caller then treats it as ask. A cancelled turn is returned as an error.
func (a *workerApprover) judgeOrigin(ctx context.Context, call agentcore.ToolCall, meta tools.Meta, hit tools.OriginHit) (decision, reason string, err error) {
	h := a.host
	if h.judge == nil {
		return "", "", nil
	}
	runner := h.parent.get()
	if runner == nil || a.parentSession == "" {
		return "", "", nil
	}
	judgeStart := time.Now()
	v, jerr := h.judge.run(ctx, originjudge.Input{
		UserRequest: runner.LatestTypedRequest(ctx, a.parentSession),
		Untrusted: originjudge.Material{Tool: call.Name, Category: string(meta.Category), Args: call.Arguments,
			Snippet: hit.Snippet, Source: hit.Tool},
	})
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	tokens := v.InTokens + v.OutTokens
	if jerr != nil {
		slog.Warn("worker origin judge failed; falling back to the plain screen", "tool", call.Name, "err", jerr)
		tools.ReportOriginJudgeDetail(ctx, tools.OriginJudgeDetail{Decision: "error", Tokens: tokens,
			Fallback: v.Fallback, MS: time.Since(judgeStart).Milliseconds()})
		return "", "", nil
	}
	reason = displaySafe(redact.Secrets(v.Reason))
	tools.ReportOriginJudgeDetail(ctx, originJudgeDetail(v, reason, time.Since(judgeStart)))
	return v.Decision, reason, nil
}

// absArgs returns call with its path arguments made absolute against the
// worker's cwd, so the policy, the questions and the session rules all see the
// path the tool will really touch. The tool itself still gets the original call
// (it resolves against its own workspace, which is cwd).
func (a *workerApprover) absArgs(call agentcore.ToolCall) agentcore.ToolCall {
	args := make(map[string]any, len(call.Arguments))
	for k, v := range call.Arguments {
		args[k] = v
	}
	abs := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(a.cwd, p)
	}
	switch call.Name {
	case "file_read":
		if list, err := native.ReadPathList(args); err == nil {
			paths := make([]any, len(list))
			for i, p := range list {
				paths[i] = abs(p)
			}
			delete(args, "path")
			args["paths"] = paths
		}
	case "file_list", "file_grep", "file_find", "file_symbols", "file_refs", "file_write", "file_edit", "file_remove":
		if p, ok := args["path"].(string); ok {
			args["path"] = abs(p)
		}
	}
	call.Arguments = args
	return call
}

// toolArgs returns the call the tool should run: absArgs' absolute spelling for
// a relative path that leaves cwd (for example "../../NOTES.md"), the original
// spelling for every path inside cwd. The native tools resolve a relative path
// only inside their workspace and reach an authorized directory (the main
// session's :rw directory, or one the person approved in the outside layer)
// only by an absolute path, so without this a call the judge let through on the
// strength of that authorization would still fail with "path escape".
func toolArgs(cwd string, call agentcore.ToolCall) agentcore.ToolCall {
	abs := (&workerApprover{cwd: cwd}).absArgs(call)
	inside := func(orig, resolved string) bool {
		if orig == "" || filepath.IsAbs(orig) {
			return true // nothing to change
		}
		rel, err := filepath.Rel(cwd, resolved)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	args := make(map[string]any, len(call.Arguments))
	for k, v := range call.Arguments {
		args[k] = v
	}
	changed := false
	if orig, ok := call.Arguments["path"].(string); ok {
		if resolved, ok := abs.Arguments["path"].(string); ok && !inside(orig, resolved) {
			args["path"], changed = resolved, true
		}
	}
	// file_read: absArgs turns "path" into "paths"; map by position.
	if absPaths, ok := abs.Arguments["paths"].([]any); ok {
		if origList, err := native.ReadPathList(call.Arguments); err == nil && len(origList) == len(absPaths) {
			out := make([]any, len(origList))
			for i, o := range origList {
				out[i] = o
				if r, _ := absPaths[i].(string); !inside(o, r) {
					out[i], changed = r, true
				}
			}
			if changed {
				delete(args, "path")
				args["paths"] = out
			}
		}
	}
	if !changed {
		return call
	}
	call.Arguments = args
	return call
}

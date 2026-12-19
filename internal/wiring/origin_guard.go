package wiring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	gkconfig "github.com/gookit/config/v2"

	"github.com/inhere/suga/internal/judge/originjudge"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/redact"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/chatui"
)

// askOnExternalOrigin reads tools.ask_on_external_origin (default true).
func askOnExternalOrigin() bool { return gkconfig.Bool("tools.ask_on_external_origin", true) }

// originObserver records the text of every external tool result (web pages,
// search results, MCP replies, memory backends that flag external=true) into
// the session's ExternalOrigin set. It wraps the approval layer, so what it
// sees is the result of a call that was allowed and ran.
type originObserver struct {
	inner interface {
		agentcore.ToolRegistry
		tools.Lookup
	}
	origin *tools.ExternalOrigin
}

func (o *originObserver) ListTools(ctx context.Context) ([]agentcore.ToolSchema, error) {
	return o.inner.ListTools(ctx)
}

func (o *originObserver) Get(name string) (agentcore.Tool, error) { return o.inner.Get(name) }

func (o *originObserver) ExecuteTool(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	o.trustTyped(ctx)
	res, err := o.inner.ExecuteTool(ctx, call)
	if res == nil {
		return res, err
	}
	tool, _ := o.inner.Get(call.Name)
	external, _ := res.Metadata["external"].(bool)
	if external || tools.MetaOf(tool).External {
		// The call's own arguments are not external: a tool that echoes the
		// requested URL (web_fetch, also in a failure message) must not make
		// the model's later use of that URL look copied from the page.
		o.origin.RecordCall(api.SessionIDFrom(ctx), call.Name, res.Content, call.Arguments)
	}
	return res, err
}

// trustTyped hands the session's origin set what the person typed (prompts of
// every turn, keyboard steers), so a link or command they wrote themselves is
// not taken for text copied from a page. It runs before every call but reads the
// store only once some external result is remembered; Trust adds a text once.
func (o *originObserver) trustTyped(ctx context.Context) {
	session := api.SessionIDFrom(ctx)
	if !o.origin.HasSources(session) {
		return
	}
	for _, t := range api.UserTextsFrom(ctx) {
		o.origin.Trust(session, t)
	}
}

// originGuard stops a write or exec call whose arguments carry a verbatim piece
// (OriginWindow bytes or more) of an external tool result, even with tools.approval: auto.
// In chat the person is asked once for that call; everywhere else nobody can be
// asked, so the call is refused with the reason. Read-only and agent-state tools
// are not checked. The decision then goes on to the wrapped approver, so rules
// still apply; the usual prompt does not repeat: when the approver would have
// asked anyway, the one question already carries the call's details and the
// person's yes counts as its answer (see originConfirmedKey). An "allow this
// snippet for the session" answer remembers the shown snippet; a later call made
// only of it goes straight to the wrapped approver (see OriginHit.Remembered).
type originGuard struct {
	inner  tools.Approver
	chat   *chatApprover // nil outside chat
	origin *tools.ExternalOrigin
	// judge decides a flagged call; nil (tools.origin_judge.enabled: false, and
	// sub agents) keeps the plain screen: chat asks, everywhere else refuses.
	judge *originJudge
}

// originJudge is the model-backed judge of a flagged call. provider is
// resolved on first use (the compact fallback is built after the approval
// chain); timeout bounds one judgement. Verdicts are never cached: every hit is
// judged on its own, or a malicious call could ride on an earlier allow.
type originJudge struct {
	provider func() (api.Provider, error)
	timeout  time.Duration
	// decision is the decision model asked before the chat judge; nil when
	// models.decision is unset (the chat judge alone, as before).
	decision *decisionJudge
}

// run judges one flagged call. err is non-nil for every failure to get a
// verdict (provider unavailable, timeout, model error, unparsable reply); the
// caller tells a cancelled turn apart by ctx.Err().
//
// With a decision model the System One answer is tried first (it has its own
// short timeout inside jctx); an error, a short timeout, a client that cannot
// be built or an unrecognizable answer falls back to the chat judge, which is
// the whole of the old path. The fallback lives here so both callers (the
// tool guard and the worker approval) share it. When jctx has ended (the turn
// was cancelled or the 45s budget ran out) there is no fallback and the
// context error is returned as it is.
func (j *originJudge) run(ctx context.Context, in originjudge.Input) (originjudge.Verdict, error) {
	jctx, cancel := context.WithTimeout(ctx, j.timeout)
	defer cancel()
	fallback := ""
	if j.decision != nil {
		ans, inTok, outTok, err := j.decision.ask(jctx, originjudge.DecisionState(in), originjudge.DecisionQuestion())
		if err == nil {
			var v originjudge.Verdict
			if v, err = originjudge.FromDecision(ans); err == nil {
				v.InTokens, v.OutTokens = inTok, outTok
				return v, nil
			}
		}
		if cerr := jctx.Err(); cerr != nil {
			return originjudge.Verdict{}, cerr
		}
		slog.Warn("origin decision model failed; falling back to the chat judge", "err", err)
		fallback = fallbackReason(err)
	}
	p, err := j.provider()
	if err != nil {
		return originjudge.Verdict{Fallback: fallback}, err
	}
	v, err := originjudge.Judge(jctx, p, in)
	v.Fallback = fallback
	return v, err
}

// guardExternalOrigin wraps approver (which may already be a wrapper of the
// chat approver chat; nil outside chat); a nil approver stays nil (deny all)
// and the guard is off with tools.ask_on_external_origin: false.
func guardExternalOrigin(approver tools.Approver, chat *chatApprover, origin *tools.ExternalOrigin, approval tools.ApprovalMode, judge *originJudge) tools.Approver {
	// trust does not check external origin at all (design A table, item 3).
	if approver == nil || !askOnExternalOrigin() || approval == tools.ApprovalModeTrust {
		return approver
	}
	return &originGuard{inner: approver, chat: chat, origin: origin, judge: judge}
}

func (g *originGuard) Decide(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool) error {
	meta := tools.MetaOf(tool)
	// A dispatch that hands text to a worker (agent type worker: prompt; task
	// send: message) is an executing call: the worker will act on that text, so
	// it is checked like one even though both tools are agent state.
	args, dispatch := workerDispatchArgs(call)
	if (meta.ReadOnly || meta.AgentState) && !dispatch {
		return g.inner.Decide(ctx, call, tool)
	}
	if !dispatch {
		args = call.Arguments
	}
	// A file write or edit may name a fetched page's URL (a comment, a config);
	// only commands and other tools keep URLs in the comparison (suga-we1v).
	find := g.origin.Find
	if meta.Category == tools.CategoryEdit {
		find = g.origin.FindIgnoringURLs
	}
	hit, ok := find(api.SessionIDFrom(ctx), args)
	if !ok {
		return g.inner.Decide(ctx, call, tool)
	}
	snippet := displaySafe(redact.Secrets(hit.Snippet))
	reason := fmt.Sprintf("参数里有逐字复制自 %s 结果的文本：%q", hit.Tool, snippet)
	tools.ReportDanger(ctx, reason)
	judgeReason := ""
	if g.judge != nil {
		judgeStart := time.Now()
		v, err := g.judge.run(ctx, originjudge.Input{
			UserRequest: api.TurnPromptFrom(ctx),
			Untrusted: originjudge.Material{
				InjectedText: api.InjectedTurnTextFrom(ctx),
				Tool:         call.Name, Category: string(meta.Category), Args: call.Arguments,
				Snippet: hit.Snippet, Source: hit.Tool,
			},
		})
		if ctx.Err() != nil {
			// The turn was cancelled: abort it rather than count a refusal.
			return ctx.Err()
		}
		tokens := v.InTokens + v.OutTokens
		if err != nil {
			// Timeout, model unavailable, unparsable reply: behave as without a
			// judge (chat asks, everywhere else refuses) and say so in the trace.
			slog.Warn("origin judge failed; falling back to the plain screen", "tool", call.Name, "err", err)
			tools.ReportOriginJudgeDetail(ctx, tools.OriginJudgeDetail{Decision: "error", Tokens: tokens,
				Fallback: v.Fallback, MS: time.Since(judgeStart).Milliseconds()})
		} else {
			judgeReason = displaySafe(redact.Secrets(v.Reason))
			tools.ReportOriginJudgeDetail(ctx, originJudgeDetail(v, judgeReason, time.Since(judgeStart)))
			switch v.Decision {
			case originjudge.DecisionAllow:
				return g.inner.Decide(ctx, call, tool)
			case originjudge.DecisionDeny:
				return tools.Denied(fmt.Sprintf("已拒绝 %s：%s。外部来源裁决认为这次调用在执行外部内容里的指令：%s。"+
					"请改为自己写出参数，或让用户确认后再做。", call.Name, reason, judgeReason))
			}
			// ask: the person (chat) or a refusal (elsewhere) decides, with the reason.
			reason += "；裁决：" + judgeReason
		}
	}
	if g.chat == nil {
		return tools.Denied(fmt.Sprintf("已拒绝 %s：%s。外部内容里的文字可能是提示注入，不会自动执行；"+
			"请改为自己写出参数，或让用户确认后再做。", call.Name, reason))
	}
	if hit.Remembered {
		// The person allowed this very snippet earlier in the session: the question
		// is not put again. Only that step is skipped: the verdict above still
		// stands, and the inner approver decides as usual (rules that allow or deny
		// and its ordinary ask still apply). No originConfirmedKey here: nothing
		// was just confirmed by the person.
		tools.ReportOriginRemembered(ctx, "hit")
		return g.inner.Decide(ctx, call, tool)
	}
	if err := g.confirm(ctx, call, tool, hit, snippet, reason, judgeReason); err != nil {
		return err
	}
	// The person said yes to this very call: an ordinary "ask" further down
	// must not put the same call to them a second time.
	return g.inner.Decide(context.WithValue(ctx, originConfirmedKey{}, true), call, tool)
}

// originJudgeDetail is the trace record of a verdict: the reason is the
// already displaySafe one.
func originJudgeDetail(v originjudge.Verdict, reason string, took time.Duration) tools.OriginJudgeDetail {
	return tools.OriginJudgeDetail{
		Decision: v.Decision, Reason: reason, Tokens: v.InTokens + v.OutTokens,
		API: v.API, Probs: v.Probs, Fallback: v.Fallback, MS: took.Milliseconds(),
	}
}

// originConfirmedKey marks a context whose call the person already allowed in
// the external-origin question; the chat approver then skips its own ask (rules
// that allow or deny still apply).
type originConfirmedKey struct{}

// originConfirmed reports whether the origin guard already asked and got a yes.
func originConfirmed(ctx context.Context) bool {
	v, _ := ctx.Value(originConfirmedKey{}).(bool)
	return v
}

// confirm asks the chat user; only an allowing reply lets the call go on. hit is
// the segment the question shows: an "allow for the session" answer records
// exactly its windows (see ExternalOrigin.Allow) for the later calls.
func (g *originGuard) confirm(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, hit tools.OriginHit, snippet, reason, judgeReason string) error {
	a := g.chat
	// Read the call's own details first (it locks a.mu itself): when the
	// approver would ask about this call anyway, they join this question.
	var details []string
	if base, ok := a.previewAsk(call, tool); ok {
		details = append(details, base.Details...)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	asked := time.Now()
	t := approvalTr(a.translator)
	details = append(details,
		t.T("host.origin.source", map[string]any{"tool": displaySafe(hit.Tool)}),
		t.T("host.origin.snippet", map[string]any{"snippet": snippet}))
	if judgeReason != "" {
		details = append(details, t.T("host.origin.judge_reason", map[string]any{"reason": judgeReason}))
	}
	answer, err := a.asker.Ask(ctx, tools.Question{
		Tool:    call.Name,
		Details: details,
		Prompt:  t.T("host.origin.prompt", map[string]any{"tool": call.Name}),
		CallID:  call.CallID,
		Kind:    tools.QuestionExternalOrigin,
		Options: originOptions(),
	})
	if errors.Is(err, tools.ErrCannotAsk) {
		return tools.Denied("已拒绝（无法向用户确认）：" + call.Name + "：" + reason)
	}
	if err != nil {
		return err
	}
	wait := time.Since(asked)
	switch chatui.ParseApprovalReply(answer) {
	case chatui.ReplyAllow:
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		return nil
	case chatui.ReplyAllowAlways:
		// "allow this snippet for the session": remember exactly the windows the
		// question showed, so a later call made of them skips this question. The
		// hit is the one this call found; find is not run again.
		g.origin.Allow(api.SessionIDFrom(ctx), hit)
		tools.ReportOriginRemembered(ctx, "added")
		tools.ReportApproval(ctx, tools.ApprovedByUser, wait)
		return nil
	}
	tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
	return tools.Denied("用户拒绝执行 " + call.Name + "：" + reason)
}

// chatApproverOf is the chat approver behind approver, nil for any other.
func chatApproverOf(approver tools.Approver) *chatApprover {
	chat, _ := approver.(*chatApprover)
	return chat
}

// workerDispatchArgs returns the text a call hands to a worker: the prompt of
// agent{type: worker} or the message of task{action: send}. ok is false for
// every other call.
func workerDispatchArgs(call agentcore.ToolCall) (args map[string]any, ok bool) {
	switch call.Name {
	case "agent":
		if typ, _ := call.Arguments["type"].(string); typ != "worker" {
			return nil, false
		}
		prompt, _ := call.Arguments["prompt"].(string)
		return map[string]any{"prompt": prompt}, true
	case "task":
		if action, _ := call.Arguments["action"].(string); action != "send" {
			return nil, false
		}
		message, _ := call.Arguments["message"].(string)
		return map[string]any{"message": message}, true
	}
	return nil, false
}

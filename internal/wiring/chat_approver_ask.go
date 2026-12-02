package wiring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	chatreply "github.com/inhere/suga/internal/chat"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	approvalrules "github.com/inhere/suga/pkg/agentcore/tools/rules"
)

// askAndApply puts question q to the person and applies the answer, with the
// session rule effects of the main chat chain. It is the asking half of Decide:
// the caller has already applied the rules, the mode and the approval tier.
func (a *chatApprover) askAndApply(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, scope approvalScope, q tools.Question) error {
	name := call.Name
	a.mu.Lock()
	defer a.mu.Unlock()
	asked := time.Now()
	answer, err := a.asker.Ask(ctx, q)
	if errors.Is(err, tools.ErrCannotAsk) {
		return tools.Denied(fmt.Sprintf("无法确认执行 %s（标准输入不是终端），已拒绝；如需在 chat 中自动放行，请设置 tools.approval: auto", name))
	}
	if err != nil {
		return err // not a refusal: the approval layer aborts the turn
	}
	wait := time.Since(asked)
	if !a.usePolicy {
		switch chatreply.ParseApprovalReply(answer) {
		case chatreply.ReplyAllow:
			tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
			return nil
		case chatreply.ReplyAllowAlways:
			a.always[name] = true
			tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
			return nil
		}
		tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		return tools.Denied("用户拒绝执行 " + name)
	}

	reply := chatreply.ParseApprovalReply(answer)
	switch reply {
	case chatreply.ReplyAllow:
		tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
		return nil
	case chatreply.ReplyAllowAlways, chatreply.ReplyDenyAlways:
		if reply == chatreply.ReplyAllowAlways && !scope.allowAlways {
			tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
			return tools.Denied("用户拒绝执行 " + name)
		}
		decision := approvalrules.Allow
		if reply == chatreply.ReplyDenyAlways {
			decision = approvalrules.Deny
		}
		if scope.rule.Tool == "" {
			scope.rule.Tool = name
		}
		scope.rule.Source = approvalrules.SourceSession
		scope.rule.Index = a.nextSessionRuleIndex()
		scope.rule.Action = decision
		a.policy.Rules = append(a.policy.Rules, scope.rule)
		tools.ReportRule(ctx, scope.rule.Summary(), approvalScopeAttr(call.Name, scope.key))
		if decision == approvalrules.Allow {
			// 这一次调用是人在提示里批准的（选“总是允许”也算批准了这一次），
			// 模型可见结果会注明；之后由记住的会话规则放行的调用不再注明。
			tools.ReportApprovalAnswer(ctx, tools.ApprovedByUser, wait)
		} else {
			tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		}
		if a.policy.PersistAsk {
			persistAnswer, persistErr := a.asker.Ask(ctx, tools.Question{Tool: "approval_rule", Prompt: chatreply.PersistPromptWithTranslator(a.translator, string(decision))})
			if persistErr != nil {
				// The session rule is already active. A failed follow-up must not
				// turn a successful approval into a failed tool call.
				slog.Warn("approval rule persistence prompt failed", "action", decision, "err", persistErr)
			} else {
				switch destination := chatreply.ParsePersistReply(persistAnswer); destination {
				case chatreply.PersistUser, chatreply.PersistProject:
					if persistErr := a.persistRule(ctx, destination, scope.rule); persistErr != nil {
						// Writeback is best effort: this call keeps using the session rule.
						slog.Warn("persist approval rule", "action", decision, "err", persistErr)
					}
				}
			}
		}
		if decision == approvalrules.Deny {
			return tools.Denied(fmt.Sprintf("规则 %s 拒绝执行 %s", scope.rule.Summary(), name))
		}
		return nil
	default:
		tools.ReportApproval(ctx, tools.AskedAndDenied, wait)
		return tools.Denied("用户拒绝执行 " + name)
	}
}

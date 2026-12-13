package acpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// acpOptionKinds maps the neutral option category of an approval question onto
// the four ACP permission option kinds. A choice that is neither an allow nor a
// refusal (the scope of an outside-directory grant, where a rule is saved) is a
// grant of something, so it is announced as allow_once.
var acpOptionKinds = map[tools.OptionCategory]acp.PermissionOptionKind{
	tools.OptionAllowOnce:    acp.PermissionOptionKindAllowOnce,
	tools.OptionAllowAlways:  acp.PermissionOptionKindAllowAlways,
	tools.OptionRejectOnce:   acp.PermissionOptionKindRejectOnce,
	tools.OptionRejectAlways: acp.PermissionOptionKindRejectAlways,
	tools.OptionChoice:       acp.PermissionOptionKindAllowOnce,
}

// optionNames are the client-facing names of the option labels (opaque i18n keys
// of wiring/approval_options.go); a label this table does not know is shown as
// its key.
var optionNames = map[string]string{
	"approval.option.allow_once":      "Allow once",
	"approval.option.allow_always":    "Allow always",
	"approval.option.reject_once":     "Reject",
	"approval.option.reject_always":   "Reject always",
	"approval.option.outside_read":    "Read only",
	"approval.option.outside_write":   "Read and write",
	"approval.option.persist_user":    "Save to user rules",
	"approval.option.persist_project": "Save to project rules",
	"approval.option.persist_session": "This session only",
}

// askRefused are the question kinds ACP still refuses without asking the client
// (design D6): their guards only ever ask a person who can tell the danger, and
// a client that approves automatically must not answer them.
var askRefused = map[tools.QuestionKind]bool{
	tools.QuestionDanger:         true,
	tools.QuestionTrashOverflow:  true,
	tools.QuestionExternalOrigin: true,
}

// permissionOptions turns the options of a question into ACP permission options
// and the reply each option id stands for. The id is the reply when it has one
// and no earlier option took it, else a positional one.
func permissionOptions(options []tools.Option) ([]acp.PermissionOption, map[acp.PermissionOptionId]string) {
	out := make([]acp.PermissionOption, 0, len(options))
	replies := make(map[acp.PermissionOptionId]string, len(options))
	for i, option := range options {
		id := acp.PermissionOptionId(option.Reply)
		if _, taken := replies[id]; id == "" || taken {
			id = acp.PermissionOptionId(fmt.Sprintf("option-%d", i))
		}
		kind, ok := acpOptionKinds[option.Category]
		if !ok {
			kind = acp.PermissionOptionKindRejectOnce
		}
		name := optionNames[option.Label]
		if name == "" {
			name = option.Label
		}
		out = append(out, acp.PermissionOption{Kind: kind, Name: name, OptionId: id})
		replies[id] = option.Reply
	}
	return out, replies
}

// Ask puts a question to the client as session/request_permission: its options
// become the ACP options by category and the chosen one's reply goes back to the
// source. A client that cancels ends the question with tools.ErrAskCancelled;
// the questions of the guards ACP refuses, and a client that cannot be asked,
// answer tools.ErrCannotAsk (the source then refuses).
func (f *acpFrontend) Ask(ctx context.Context, q tools.Question) (string, error) {
	conn := f.agent.connection()
	if conn == nil || askRefused[q.Kind] || len(q.Options) == 0 {
		return "", tools.ErrCannotAsk
	}
	id := q.CallID
	if id == "" {
		id = q.ID
	}
	options, replies := permissionOptions(q.Options)
	title := q.Tool
	if title == "" {
		title = q.Prompt
	}
	call := acp.ToolCallUpdate{ToolCallId: acp.ToolCallId(id), Title: acp.PatchSet(title)}
	if len(q.Details) > 0 {
		call.Content = acp.PatchSet([]acp.ToolCallContent{acp.ToolContent(acp.TextBlock(strings.Join(q.Details, "\n")))})
	}
	decision, err := conn.RequestPermission(ctx, acp.RequestPermissionRequest{SessionId: f.sessionID(), ToolCall: call, Options: options})
	if err != nil {
		if ctx.Err() != nil {
			return "", tools.ErrAskCancelled
		}
		return "", errors.Join(tools.ErrCannotAsk, err)
	}
	if decision.Outcome.Cancelled != nil {
		return "", tools.ErrAskCancelled
	}
	if decision.Outcome.Selected != nil {
		if reply, ok := replies[decision.Outcome.Selected.OptionId]; ok {
			return reply, nil
		}
	}
	return "", tools.ErrCannotAsk
}

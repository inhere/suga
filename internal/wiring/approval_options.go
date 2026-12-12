package wiring

import "github.com/inhere/suga/pkg/agentcore/tools"

// Option labels are opaque i18n keys the front end resolves; the terminal asker
// never reads them. Each constructor below mirrors the answer line its source
// parses (chatui.ParseApprovalReply, outsideAnswer, permanentYes, the "yes"
// check of the danger layers, chatui.ParsePersistReply), so a Reply handed back
// to that source means exactly what its Category says.

var (
	optAllowOnce = func(reply string) tools.Option {
		return tools.Option{Reply: reply, Label: "approval.option.allow_once", Category: tools.OptionAllowOnce}
	}
	optAllowAlways = tools.Option{Reply: "a", Label: "approval.option.allow_always", Category: tools.OptionAllowAlways}
	optRejectOnce  = func(def bool) tools.Option {
		return tools.Option{Reply: "n", Label: "approval.option.reject_once", Category: tools.OptionRejectOnce, Default: def}
	}
	optRejectAlways = tools.Option{Reply: "d", Label: "approval.option.reject_always", Category: tools.OptionRejectAlways}
)

// approvalOptions are the answers of a write-approval question, in the order
// and with the choices of its prompt: "a" only when the prompt offers it (not for
// an unsafe shell command, whose allow scope must never bypass the command
// safety matcher), "d" only when the prompt shows it, "n" is the default.
func approvalOptions(allowAlways, rejectAlways bool) []tools.Option {
	opts := []tools.Option{optAllowOnce("y")}
	if allowAlways {
		opts = append(opts, optAllowAlways)
	}
	if rejectAlways {
		opts = append(opts, optRejectAlways)
	}
	return append(opts, optRejectOnce(true))
}

// originOptions are the answers of an external-origin question: allow once,
// allow this snippet for the session, refuse (the default).
func originOptions() []tools.Option {
	return []tools.Option{optAllowOnce("y"), optAllowAlways, optRejectOnce(true)}
}

// memoryOptions are the answers of a memory-write confirmation: allow once,
// "always" for the session, refuse (the default).
func memoryOptions() []tools.Option {
	return []tools.Option{optAllowOnce("y"), optAllowAlways, optRejectOnce(true)}
}

// dangerOptions are the answers of a dangerous-delete question: only a typed
// "yes" allows it; there is no "always".
func dangerOptions() []tools.Option {
	return []tools.Option{optAllowOnce("yes"), optRejectOnce(false)}
}

// trashOptions are the answers of a trash-overflow question: y allows the
// permanent delete once, anything else (the default, Enter) refuses.
func trashOptions() []tools.Option {
	return []tools.Option{optAllowOnce("y"), optRejectOnce(true)}
}

// outsideOptions are the answers of an outside-directory question: read-only
// and, except in a --read-only session, read-write; anything else refuses.
func outsideOptions(readOnly bool) []tools.Option {
	opts := []tools.Option{{Reply: "r", Label: "approval.option.outside_read", Category: tools.OptionChoice}}
	if !readOnly {
		opts = append(opts, tools.Option{Reply: "w", Label: "approval.option.outside_write", Category: tools.OptionChoice})
	}
	return append(opts, optRejectOnce(false))
}

// persistOptions are the answers of the rule write-back follow-up: user level
// and, for a deny rule only (the prompt offers it only then), project level;
// Enter keeps the rule in this session.
func persistOptions(deny bool) []tools.Option {
	opts := []tools.Option{{Reply: "u", Label: "approval.option.persist_user", Category: tools.OptionChoice}}
	if deny {
		opts = append(opts, tools.Option{Reply: "p", Label: "approval.option.persist_project", Category: tools.OptionChoice})
	}
	return append(opts, tools.Option{Reply: "", Label: "approval.option.persist_session", Category: tools.OptionChoice, Default: true})
}

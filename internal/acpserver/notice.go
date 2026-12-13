package acpserver

import (
	"fmt"
	"strings"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
)

// noticeText is what an ACP client is told for one host notice: a stand-alone
// title and the severity hint of the ACP notice update. An empty Title means
// the notice has nothing to show.
type noticeText struct {
	Title    string
	Severity acp.NoticeSeverity
}

// formatNotice words a host notice for an ACP client. The words come from the
// catalogs the terminal front end uses where it has them; the rest is plain
// English (the same text chat prints for it).
func formatNotice(tr i18n.Translator, n host.Notice) noticeText {
	str := func(key string) string { s, _ := n.Args[key].(string); return s }
	num := func(key string) int { i, _ := n.Args[key].(int); return i }
	info := func(title string) noticeText { return noticeText{strings.TrimSpace(title), acp.NoticeSeverityInfo} }
	warn := func(title string) noticeText { return noticeText{strings.TrimSpace(title), acp.NoticeSeverityWarning} }
	switch n.Kind {
	case host.NoticeDeliveryArrived, host.NoticeTaskFinished, host.NoticeSteerWaiting, host.NoticeSteerDelivered:
		return info(str("text"))
	case host.NoticeSteerReturned:
		return info(tr.T("status.steering.back_hint", map[string]any{"count": num("n")}))
	case host.NoticeHookNotice:
		return info(str("text"))
	case host.NoticeIdleStatus:
		switch str("state") {
		case "running":
			return info(tr.T("status.idle.running"))
		case "done":
			return info(tr.T("status.idle.done", map[string]any{"before": num("before"), "after": num("after")}))
		default:
			return warn(tr.T("status.idle.failed", map[string]any{"error": str("error")}))
		}
	case host.NoticeCompaction:
		return info(fmt.Sprintf("Compacted context: ~%d -> ~%d tokens (estimate)", num("before"), num("after")))
	case host.NoticeTakenOver:
		return warn(tr.T("status.session.taken_over", map[string]any{"pid": n.Args["by"]}))
	case host.NoticeRegisterFailed:
		return warn(tr.T("status.session.socket_failed", map[string]any{"error": str("error")}))
	case host.NoticeExitWarning:
		return warn(exitWarningTitle(n))
	case host.NoticeTookOver:
		return info(tr.T("status.session.took_over", n.Args))
	case host.NoticeInteractiveMarkFailed:
		return warn(fmt.Sprintf("warning: record interactive use of %s: %s", str("session"), str("error")))
	case host.NoticeNameSaveFailed:
		return warn(tr.T("status.session.name_save_failed", map[string]any{"name": str("name"), "error": str("error")}))
	case host.NoticeNameTaken:
		return warn(tr.T("status.session.name_taken", map[string]any{"stored": str("stored"), "name": str("name")}))
	case host.NoticeSessionQueued:
		return info(tr.T("status.session.queued", map[string]any{"name": host.SafeSender(str("from_name")), "hops": num("hops")}))
	case host.NoticeSteerFull:
		return warn(tr.T("status.steering.full"))
	}
	return info(string(n.Kind))
}

// exitWarningTitle is the line for one of the warnings a closing session gives.
func exitWarningTitle(n host.Notice) string {
	count, _ := n.Args["n"].(int)
	what, _ := n.Args["what"].(string)
	switch what {
	case host.ExitDiscardedQueue:
		return fmt.Sprintf("%d queued message(s) were discarded on exit and not run.", count)
	case host.ExitHeldSession:
		return fmt.Sprintf("%d session message(s) were still waiting for the next input on exit.", count)
	case host.ExitFollowUps:
		return fmt.Sprintf("%d queued follow-up message(s) were not run on exit.", count)
	case host.ExitSteersDropped:
		return fmt.Sprintf("%d inserted message(s) were not run on exit.", count)
	}
	return what
}

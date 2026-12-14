package chat

import (
	"bytes"
	"context"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

func notice(kind host.NoticeKind, args map[string]any) host.Notice {
	return host.Notice{Kind: kind, Args: args}
}

// TestFormatNoticeEveryKind pins the text and the sink of each notice kind to
// what chat printed before the notices went through host.Notice.
func TestFormatNoticeEveryKind(t *testing.T) {
	cases := []struct {
		name string
		n    host.Notice
		sink noticeSink
		text string
	}{
		{"delivery_arrived", notice(host.NoticeDeliveryArrived, map[string]any{"text": "[from a] hi"}), sinkExternal, "[from a] hi"},
		{"task_finished", notice(host.NoticeTaskFinished, map[string]any{"text": "task t1 finished"}), sinkExternal, "task t1 finished"},
		{"steer_returned notice", notice(host.NoticeSteerReturned, map[string]any{"form": "notice", "lead": "turn cancelled", "n": 2}), sinkNotice, "turn cancelled，2 条插话已放回输入行"},
		{"steer_returned notice none", notice(host.NoticeSteerReturned, map[string]any{"form": "notice", "lead": "turn cancelled", "n": 0}), sinkNotice, "turn cancelled"},
		{"steer_returned hint", notice(host.NoticeSteerReturned, map[string]any{"form": "hint", "n": 3}), sinkHint, "3 条插话已放回输入行"},
		{"hook_notice", notice(host.NoticeHookNotice, map[string]any{"text": "careful\x1b[31m"}), sinkWriter, "careful"},
		{"hook_notice input", notice(host.NoticeHookNotice, map[string]any{"text": "ok", "via": "input"}), sinkInput, "ok"},
		{"hook_notice empty", notice(host.NoticeHookNotice, map[string]any{"text": ""}), sinkNone, ""},
		{"idle running", notice(host.NoticeIdleStatus, map[string]any{"state": "running"}), sinkHint, "✦ 空闲整理中…"},
		{"idle done", notice(host.NoticeIdleStatus, map[string]any{"state": "done", "before": 900, "after": 300}), sinkHint, "✦ 已整理上下文：900 → 300 token"},
		{"idle failed", notice(host.NoticeIdleStatus, map[string]any{"state": "failed", "error": "boom"}), sinkHint, "✦ 空闲整理失败：boom"},
		{"compaction", notice(host.NoticeCompaction, map[string]any{"before": 1200, "after": 400}), sinkInput, "Compacted context: ~1200 -> ~400 tokens (estimate)"},
		{"taken_over", notice(host.NoticeTakenOver, map[string]any{"by": "4321"}), sinkWriter, "会话已被 pid 4321 接管，本窗口退出。"},
		{"register_failed", notice(host.NoticeRegisterFailed, map[string]any{"error": "path too long"}), sinkWriter,
			"提示：本会话未注册本地会话 socket（path too long），因此收不到 suga send 与 gofer 投递；建议缩短 SUGA_HOME 路径。聊天继续运行。"},
		{"exit discarded", notice(host.NoticeExitWarning, map[string]any{"what": host.ExitDiscardedQueue, "n": 2}), sinkWriter, "Warning: 2 queued message(s) were discarded on exit and not run."},
		{"exit held", notice(host.NoticeExitWarning, map[string]any{"what": host.ExitHeldSession, "n": 1}), sinkWriter, "Warning: 1 session message(s) were still waiting for your next input on exit."},
		{"exit follow-ups", notice(host.NoticeExitWarning, map[string]any{"what": host.ExitFollowUps, "n": 3}), sinkWriter, "Warning: 3 queued follow-up message(s) were not run on exit."},
		{"exit steers", notice(host.NoticeExitWarning, map[string]any{"what": host.ExitSteersDropped, "n": 4}), sinkWriter, "Warning: 4 inserted message(s) were not run on exit."},
		{"exit local", notice(host.NoticeExitWarning, map[string]any{"what": host.ExitLocalContext}), sinkWriter, "Warning: local command results (!!) were not sent to the model and were discarded."},
		{"exit lost reply", notice(host.NoticeExitWarning, map[string]any{"what": host.ExitLostReply, "text": "reply"}), sinkWriter, "Warning: hook reply was not delivered: reply"},
		{"lost reply", notice(host.NoticeLostReply, map[string]any{"text": "late reply"}), sinkWriter, "Note: delivering hook reply received while interrupting: late reply"},
		{"stop background failed", notice(host.NoticeStopBackgroundFailed, map[string]any{"error": "no slot"}), sinkNotice, testTranslator.T("status.stop_hook.background_failed", map[string]any{"error": "no slot"})},
		{"title", notice(host.NoticeTitle, map[string]any{"title": "fix the bug"}), sinkNone, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := formatNotice(nil, c.n)
			assert.Eq(t, c.sink, got.sink)
			assert.Eq(t, c.text, got.text)
		})
	}
}

// TestTermFrontendNoticeRouting checks each sink prints its line, one per line,
// on the writer it always used.
func TestTermFrontendNoticeRouting(t *testing.T) {
	var out, werr, input bytes.Buffer
	f := &termFrontend{render: newRenderer(rendererOptions{Out: &out, Err: &werr}), w: &werr, input: &input}
	f.Notice(notice(host.NoticeIdleStatus, map[string]any{"state": "running"}))
	f.Notice(notice(host.NoticeDeliveryArrived, map[string]any{"text": "msg"}))
	f.Notice(notice(host.NoticeSteerReturned, map[string]any{"form": "notice", "lead": "lead", "n": 1}))
	f.Notice(notice(host.NoticeTakenOver, map[string]any{"by": "9"}))
	f.Notice(notice(host.NoticeCompaction, map[string]any{"before": 2, "after": 1}))
	f.Notice(notice(host.NoticeHookNotice, map[string]any{"text": ""}))
	assert.Eq(t, "✦ 空闲整理中…\nmsg\nlead，1 条插话已放回输入行\n", out.String())
	assert.Eq(t, "会话已被 pid 9 接管，本窗口退出。\n", werr.String())
	assert.Eq(t, "Compacted context: ~2 -> ~1 tokens (estimate)\n", input.String())
}

// TestTermFrontendTitleNotice: the title notice moves the terminal title and prints
// nothing.
func TestTermFrontendTitleNotice(t *testing.T) {
	var out bytes.Buffer
	var got string
	f := &termFrontend{render: newRenderer(rendererOptions{Out: &out, Err: &out}), w: &out}
	f.bindOut(&out, func(title string) { got = title })
	f.Notice(notice(host.NoticeTitle, map[string]any{"title": "fix the bug"}))
	assert.Eq(t, "fix the bug", got)
	assert.Eq(t, "", out.String())
}

// TestTermFrontendAskWithoutAsker: no asker bound means nobody can answer.
func TestTermFrontendAskWithoutAsker(t *testing.T) {
	_, err := (&termFrontend{}).Ask(context.Background(), tools.Question{})
	assert.Eq(t, tools.ErrCannotAsk, err)
}

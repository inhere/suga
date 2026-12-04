package wiring

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// The refusal text of a background worker's call is what the worker model reads
// as the tool result: it must say why (task deny reason, approval timeout).
func TestWorkerDenyResultText(t *testing.T) {
	denyWith := func(t *testing.T, reason string) error {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		res := decideAsync(e, writeCall("a.txt"), writeTool())
		reqs := h.waitPending(1)
		assert.NoErr(t, mustDeny(t, h, reqs[0].ID, reason))
		return waitErr(t, res)
	}

	t.Run("task deny with a reason carries it, redacted and cut", func(t *testing.T) {
		err := denyWith(t, "use the staging path\ninstead")
		assert.Require(t, assert.Err(t, err))
		assert.True(t, isHumanDenial(err), "still counts toward the denial limit: %v", err)
		assert.StrContains(t, err.Error(), "use the staging path instead")
		assert.StrContains(t, err.Error(), "file_write")

		long := denyWith(t, "api_key=hunter2secretvalue "+strings.Repeat("长", 500))
		assert.NotContains(t, long.Error(), "hunter2secretvalue")
		assert.Lt(t, len([]rune(long.Error())), 500)
		assert.StrContains(t, long.Error(), "…")
	})

	t.Run("task deny without a reason gives a generic line", func(t *testing.T) {
		err := denyWith(t, "")
		assert.Require(t, assert.Err(t, err))
		assert.True(t, isHumanDenial(err), "%v", err)
		assert.StrContains(t, err.Error(), "主 agent 拒绝了这次请求，未给出原因")
	})

	t.Run("an approval wait that times out says so", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "y" }, false)
		e.ap.forward = func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, tasks.ApprovalAnswer, error) {
			return forwardAsk(ctx, h.mb, h.ev, h.clock, q, 30*time.Millisecond)
		}
		err := waitErr(t, decideAsync(e, writeCall("a.txt"), writeTool()))
		assert.Require(t, assert.Err(t, err))
		assert.True(t, isHumanDenial(err), "%v", err)
		assert.StrContains(t, err.Error(), "审批等待超时")
	})

	t.Run("a person's no keeps the plain refusal", func(t *testing.T) {
		h := newApprovalHarness(t)
		e := forwardedEnv(t, h, func(tools.Question) string { return "n" }, false)
		res := decideAsync(e, writeCall("a.txt"), writeTool())
		reqs := h.waitPending(1)
		_, err := h.approvals(workerAskFunc(e.cc.approver.askWorkerInPlace)).Approve(h.ctx, h.sid, h.taskID, reqs[0].ID)
		assert.NoErr(t, err)
		assert.Eq(t, "用户拒绝执行 file_write", waitErr(t, res).Error())
	})
}

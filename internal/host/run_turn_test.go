package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// submitSteer inserts a message into the running turn, as the person's keyboard does.
func submitSteer(t *testing.T, sess *Session, text string) {
	t.Helper()
	res := sess.Submit(Input{Text: text, Mode: ModeSteer})
	assert.Eq(t, DispositionSteered, res.Disposition)
}

func TestRunTurnSteers(t *testing.T) {
	t.Run("a completed turn hands the undelivered message back and it runs next", func(t *testing.T) {
		var sess *Session
		model := &testModel{steps: []modelStep{then(func() { submitSteer(t, sess, "extra") }, say("r1")), say("r2")}}
		fe := newTestFront(sendLine("a"))
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 2))
		assert.Eq(t, "extra", inputs[1].Text)
		// The person typed it here: the turn is their own input.
		assert.False(t, inputs[1].Injected)
		assert.Eq(t, SourceKeyboard, inputs[1].Source)
		assert.Len(t, fe.reportsCopy()[0].Returned, 1)
		assert.Len(t, fe.returned, 0)
	})

	t.Run("a cancelled turn gives its messages back to the front end and does not run them", func(t *testing.T) {
		var sess *Session
		model := &testModel{steps: []modelStep{then(func() {
			submitSteer(t, sess, "extra")
			sess.CurrentTurn().Cancel()
		}, failOnCancel)}}
		fe := newTestFront(sendLine("a"))
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.Len(t, fe.turnInputs(), 1)
		assert.Eq(t, [][]string{{"extra"}}, fe.returned)
		rep := fe.reportsCopy()[0]
		assert.True(t, rep.Cancelled)
		assert.False(t, rep.Completed)
	})

	t.Run("a message of another session that was handed back runs with its label as a Pre", func(t *testing.T) {
		req := steerTurnOf([]personal.Steer{
			{ID: "k1", Text: "mine", Source: personal.SteerSourceKeyboard},
			{ID: "s1", Text: "[from x] theirs", Source: "send:x"},
		})
		assert.Eq(t, "mine", req.Input.Text)
		assert.False(t, req.Input.Injected)
		assert.Eq(t, []string{"k1", "s1"}, req.SteerIDs)
		assert.Require(t, assert.Len(t, req.Pre, 1))
		assert.Eq(t, "send:x", req.Pre[0].Source)
		only := steerTurnOf([]personal.Steer{{ID: "s1", Text: "theirs", Source: "send:x"}})
		assert.True(t, only.Input.Injected)
		assert.Len(t, only.Pre, 0)
	})

	t.Run("a turn the exit ended drops its messages, counts them and ignores a push", func(t *testing.T) {
		var sess *Session
		model := &testModel{steps: []modelStep{then(func() {
			submitSteer(t, sess, "extra")
			sess.Close(CloseExit)
		}, failOnCancel)}}
		fe := newTestFront(sendLine("a"))
		pushes := 0
		fe.afterTurn = func(TurnReport) (*TurnRequest, bool) {
			pushes++
			return &TurnRequest{Input: Input{Text: "push", Injected: true}, Push: true}, true
		}
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.Eq(t, 1, pushes)
		assert.Len(t, fe.turnInputs(), 1)
		assert.True(t, fe.reportsCopy()[0].Outcome.Exited)
		assert.True(t, closed(sess))
		var dropped []Notice
		for _, n := range fe.noticesOf(NoticeExitWarning) {
			if n.Args["what"] == ExitSteersDropped {
				dropped = append(dropped, n)
			}
		}
		assert.Require(t, assert.Len(t, dropped, 1))
		assert.Eq(t, 1, dropped[0].Args["n"])
	})

	t.Run("a cancelled turn still lets the queued follow-up run", func(t *testing.T) {
		model := &testModel{steps: []modelStep{
			then(func() {}, failOnCancel), say("r2"),
		}}
		var sess *Session
		model.steps[0] = then(func() { sess.CurrentTurn().Cancel() }, failOnCancel)
		fe := newTestFront(sendLine("a"))
		queued := false
		fe.turnStarted = func(*Turn) {
			if !queued {
				queued = true
				fe.queueFollowUp("fu")
			}
		}
		sess = openLoop(t, model, fe, nil)
		assert.NoErr(t, runLoop(t, sess, fe))
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 2))
		assert.Eq(t, "fu", inputs[1].Text)
		reports := fe.reportsCopy()
		assert.True(t, reports[0].Cancelled)
		assert.True(t, reports[1].Completed)
	})
}

func TestRunTurnPush(t *testing.T) {
	t.Run("a push turn cuts the Stop wait short, keeps the held messages and carries the lost reply", func(t *testing.T) {
		var sess *Session
		model := &testModel{steps: []modelStep{
			then(func() { sess.HoldSessionMessage("HELD-MSG") }, say("r1")),
			say("r2"), say("r3"),
		}}
		fe := newTestFront(sendLine("a"), sendLine("b"))
		pushed := false
		fe.afterTurn = func(TurnReport) (*TurnRequest, bool) {
			if pushed {
				return nil, false
			}
			pushed = true
			return &TurnRequest{Input: Input{Text: "push", Injected: true}, Push: true}, true
		}
		interrupted := false
		hooks := &loopHooks{log: &callLog{}, stops: []*fakeStopWait{openWaitStop("late reply", &interrupted)}}
		sess = openLoop(t, model, fe, func(o *OpenOptions) { o.Hooks = hooks })
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.True(t, interrupted)
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 3))
		assert.Eq(t, "push", inputs[1].Text)
		// The held message waits for the person's own next turn, not the push.
		assert.Eq(t, 0, model.count(1, "HELD-MSG"))
		assert.True(t, model.count(2, "HELD-MSG") > 0)
		// The reply the wait had received joins the push turn, announced by a notice.
		lost := fe.noticesOf(NoticeLostReply)
		assert.Require(t, assert.Len(t, lost, 1))
		assert.Eq(t, "late reply", lost[0].Args["text"])
		assert.True(t, model.count(1, "late reply") > 0)
		assert.Contains(t, fe.phases(), PhaseStopWait)
	})
}

func TestRunTurnFollowUpCutsTheStopWait(t *testing.T) {
	t.Run("a queued follow-up cuts the Stop wait short and its reply joins that turn", func(t *testing.T) {
		model := &testModel{steps: []modelStep{say("r1"), say("r2")}}
		fe := newTestFront(sendLine("a"))
		queued := false
		fe.turnStarted = func(*Turn) {
			if !queued {
				queued = true
				fe.queueFollowUp("next")
			}
		}
		interrupted := false
		hooks := &loopHooks{log: &callLog{}, stops: []*fakeStopWait{openWaitStop("late reply", &interrupted)}}
		sess := openLoop(t, model, fe, func(o *OpenOptions) { o.Hooks = hooks })
		assert.NoErr(t, runLoop(t, sess, fe))
		// The wait of the first turn was cut short by the follow-up the front end took.
		assert.True(t, interrupted)
		inputs := fe.turnInputs()
		assert.Require(t, assert.Len(t, inputs, 2))
		assert.Eq(t, "next", inputs[1].Text)
		assert.True(t, model.count(1, "late reply") > 0)
	})
}

// loopGateHooks is the loop hook client that is also a PreToolUse gate.
type loopGateHooks struct {
	*loopHooks
	*gateTestClient
}

func TestRunTurnToolHooks(t *testing.T) {
	run := func(t *testing.T, gate *gateTestClient) (*gateTestTool, *loopHooks, *testModel) {
		tool := &gateTestTool{}
		reg := tools.NewRegistry()
		reg.Register(tool)
		approval := tools.NewApproval(reg, tools.ApproverFunc(func(context.Context, agentcore.ToolCall, agentcore.Tool) error { return nil }))
		model := &testModel{steps: []modelStep{callTool("c1", "file_write", map[string]any{"path": "a.txt"}), say("done")}}
		hooks := &loopHooks{log: &callLog{}}
		fe := newTestFront(sendLine("write it"))
		runner := loopRunner(t, model, func(c *personal.Config) { c.Tools = approval })
		o := chatOpen(runner, fe)
		o.Register = false
		o.Hooks = loopGateHooks{loopHooks: hooks, gateTestClient: gate}
		o.SetCallRewriter = approval.SetRewriter
		sess, err := Open(testCtx(t), o)
		assert.Require(t, assert.NoErr(t, err))
		sess.SetInput(fe.src)
		t.Cleanup(func() { sess.Close(CloseExit) })
		assert.NoErr(t, runLoop(t, sess, fe))
		assert.True(t, fe.reportsCopy()[0].Completed)
		return tool, hooks, model
	}

	t.Run("a PreToolUse refusal keeps the tool from running and reaches the model", func(t *testing.T) {
		tool, _, model := run(t, &gateTestClient{tool: "file_write", response: sugahooks.Response{Decision: "deny", Reason: "NOT-ALLOWED"}})
		assert.Eq(t, 0, tool.runs)
		assert.True(t, model.count(1, "NOT-ALLOWED") > 0)
	})

	t.Run("an allowed tool runs and PostToolUse follows its result", func(t *testing.T) {
		tool, hooks, _ := run(t, &gateTestClient{tool: "file_write"})
		assert.Eq(t, 1, tool.runs)
		post := hooks.eventsNamed("PostToolUse")
		assert.Require(t, assert.Len(t, post, 1))
		assert.Eq(t, "file_write", post[0].ToolName)
		assert.Eq(t, "ok", post[0].ToolOutput)
	})
}

func TestRunTurnEarlyReturn(t *testing.T) {
	t.Run("a turn that fails before its receipt settles its deliveries as failed", func(t *testing.T) {
		boom := errors.New("no turn runner")
		var settled <-chan error
		var sess *Session
		fe := newTestFront(func(*testFront) {
			var err error
			_, settled, err = sess.EnqueueDelivery("m1", true, "hello", "cli", "", 0, nil)
			assert.NoErr(t, err)
		})
		sess = openLoop(t, &testModel{}, fe, func(o *OpenOptions) {
			o.TurnRunner = func(context.Context) (*personal.Runner, func() error, error) { return nil, nil, boom }
		})
		err := runLoop(t, sess, fe)
		assert.True(t, errors.Is(err, boom))
		state, ok := sess.Inbox().DeliveryState("m1")
		assert.True(t, ok)
		assert.Eq(t, personalprocess.StateFailed, state)
		select {
		case err := <-settled:
			assert.True(t, errors.Is(err, personalprocess.ErrFailed))
		case <-time.After(time.Second):
			t.Fatal("the delivery got no receipt")
		}
		// No turn began, so the busy flag the loop set is down again.
		assert.False(t, sess.Inbox().Busy())
	})
}

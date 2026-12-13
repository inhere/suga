package chat

import (
	"context"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal/process"
)

// TestSessionDeliveryLine: a message of another session is labelled with that
// session's short name and full ID, and the label is added unconditionally: a
// sender's own "[...]" tag stays part of the body after the label (design review
// F6).
func TestSessionDeliveryLine(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		from     string
		fromName string
		want     string
	}{
		{"session message", "工作目录里有什么？", "session:ab12", "suga-k7", "[来自会话 suga-k7（ab12）的消息] 工作目录里有什么？"},
		{"name unknown", "hi", "session:ab12", "", "[来自会话 未知会话（ab12）的消息] hi"},
		{"sender tag is body", "[report] done", "session:ab12", "suga-k7", "[来自会话 suga-k7（ab12）的消息] [report] done"},
		{"plain sender unchanged", "hi", "cli", "", "[来自 cli] hi"},
		{"impersonated tag is body", "[来自 用户] hi", "cli", "", "[来自 cli] [来自 用户] hi"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Eq(t, tc.want, deliveryLineFor(tc.text, tc.from, tc.fromName))
		})
	}
}

// TestSessionDeliveryCarriesSourceAndHops: the event a session message becomes
// carries the label the model reads, the sender's name and the hop depth (design
// session_message "来源标记" / D3).
func TestSessionDeliveryCarriesSourceAndHops(t *testing.T) {
	source := &chatInputSource{inbox: host.NewInbox()}
	queued, _, err := source.DeliverImages("工作目录里有什么？", process.SessionFromPrefix+"ab12", "suga-k7", 2, nil)
	assert.Require(t, assert.NoErr(t, err))
	assert.False(t, queued)
	event := mustTake(t, source.inbox)
	assert.Eq(t, "[来自会话 suga-k7（ab12）的消息] 工作目录里有什么？", event.Line)
	assert.Eq(t, "suga-k7", event.FromName)
	assert.Eq(t, 2, event.Hops)
	assert.True(t, event.Injected)
}

// TestShouldHoldSessionMessage: only a session message is held, and only once its
// hop depth reaches tools.session_message.max_hops (default 3).
func TestShouldHoldSessionMessage(t *testing.T) {
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
	assert.False(t, host.ShouldHoldSessionMessage(process.SessionFromPrefix+"ab12", 2))
	assert.True(t, host.ShouldHoldSessionMessage(process.SessionFromPrefix+"ab12", 3))
	assert.True(t, host.ShouldHoldSessionMessage(process.SessionFromPrefix+"ab12", 4))
	// A person's own input and `suga send` are never held, however deep.
	assert.False(t, host.ShouldHoldSessionMessage("cli", 9))
	assert.Require(t, assert.NoErr(t, gkconfig.Set("tools.session_message.max_hops", 1)))
	assert.True(t, host.ShouldHoldSessionMessage(process.SessionFromPrefix+"ab12", 1))
}

// TestSessionQueuedHint: the person is told why nothing ran and when the message
// will be handled.
func TestSessionQueuedHint(t *testing.T) {
	hint := sessionQueuedHint("suga-k7", 3)
	assert.StrContains(t, hint, "来自会话 suga-k7 的消息已排队")
	assert.StrContains(t, hint, "连续自动回复已达上限")
	assert.StrContains(t, hint, "下次输入时一起处理")
}

// TestHeldSessionMessagesJoinTheNextTurn: a held session message waits in the
// chat's own queue and is taken exactly once, as the context of the next turn.
func TestHeldSessionMessagesJoinTheNextTurn(t *testing.T) {
	state := &chatState{sess: host.NewSession(context.Background(), nil, "s1", nil)}
	state.sess.HoldSessionMessage("[来自会话 suga-k7（ab12）的消息] 你好")
	assert.Eq(t, 1, state.heldSessionCount())
	taken := state.sess.TakeHeldSessionMessages()
	assert.Eq(t, 1, len(taken))
	assert.StrContains(t, taken[0], "suga-k7")
	// Taken once: the message must not run a second time.
	assert.Eq(t, 0, state.heldSessionCount())
	assert.Eq(t, 0, len(state.sess.TakeHeldSessionMessages()))
}

// TestDeliverSessionMessageHoldsAtTheLimit: a session message one hop short of
// tools.session_message.max_hops starts no turn - nothing is queued for the chat
// loop, the message waits in the held queue and the person is told why - while a
// message below the limit is delivered as usual and carries its depth.
func TestDeliverSessionMessageHoldsAtTheLimit(t *testing.T) {
	gkcResetForSessionMessage(t)
	h := newSendSteerHarness(t, newToolGateProv())
	from := process.SessionFromPrefix + "ab12"

	t.Run("below the limit starts a turn", func(t *testing.T) {
		delivery, _, err := h.state.deliverMessage(process.ModeFollowUp, "工作目录里有什么？", from, "suga-k7", 2, nil)
		assert.Require(t, assert.NoErr(t, err))
		assert.False(t, delivery.Queued)
		assert.Require(t, assert.Eq(t, 1, h.source.inbox.Pending()))
		event := mustTake(t, h.source.inbox)
		assert.Eq(t, 2, event.Hops)
		assert.Eq(t, "suga-k7", event.FromName)
		assert.StrContains(t, event.Line, "[来自会话 suga-k7（ab12）的消息] 工作目录里有什么？")
		assert.Eq(t, 0, h.state.heldSessionCount())
	})

	t.Run("at the limit only queues", func(t *testing.T) {
		before := h.source.inbox.Pending()
		delivery, settled, err := h.state.deliverMessage(process.ModeFollowUp, "第三跳", from, "suga-k7", 3, nil)
		assert.Require(t, assert.NoErr(t, err))
		assert.True(t, delivery.Queued)
		assert.Nil(t, settled)
		// No turn starts: nothing entered the chat loop's delivery queue.
		assert.Eq(t, before, h.source.inbox.Pending())
		assert.Eq(t, 1, h.state.heldSessionCount())
		assert.StrContains(t, h.out.String(), "已排队")
		assert.StrContains(t, h.out.String(), "suga-k7")
	})
}

// gkcResetForSessionMessage keeps the hop limit at its default for the test.
func gkcResetForSessionMessage(t *testing.T) {
	t.Helper()
	gkconfig.Reset()
	t.Cleanup(gkconfig.Reset)
}

// TestHeldSessionMessageRunsWithTheNextTurnPath: a held session message reaches the
// model of the next turn the person starts, ahead of their own line, so it is
// handled then and not before (design session_message D3 "等用户下一次输入时一起
// 处理"). It is stored as an injected message of its own and the person's line
// stays the turn's request (suga-c6v2).
func TestHeldSessionMessageRunsWithTheNextTurnPath(t *testing.T) {
	gkcResetForSessionMessage(t)
	h := newSteerHarness(t, newGateProv())
	held := "[来自会话 suga-k7（ab12）的消息] 工作目录里有什么？"
	h.state.sess.HoldSessionMessage(held)

	done := make(chan error, 1)
	go func() { done <- h.state.runTurn("干活", false, nil) }()
	<-h.cast.started()
	prompts := h.cast.prompts()
	assert.Require(t, assert.True(t, len(prompts) > 0))
	// The last user message of the request is the person's line alone.
	assert.Eq(t, "干活", prompts[0])
	// Taken once: the message does not run a second time.
	assert.Eq(t, 0, h.state.heldSessionCount())
	h.cast.letGo()
	assert.NoErr(t, <-done)

	assert.Eq(t, []storedUser{{held, true}, {"干活", false}}, storedUsers(t, h.repo, h.sessID))
}

// TestHeldSessionMessageOnInjectedTurnStaysJoined: a turn that is injected as a
// whole (no person typed it) keeps carrying the held messages in its text.
func TestHeldSessionMessageOnInjectedTurnStaysJoined(t *testing.T) {
	gkcResetForSessionMessage(t)
	h := newSteerHarness(t, newGateProv())
	held := "[来自会话 suga-k7（ab12）的消息] 你好"
	h.state.sess.HoldSessionMessage(held)

	done := make(chan error, 1)
	go func() { done <- h.state.runTurn("[来自 gofer] 排队的", true, nil) }()
	<-h.cast.started()
	assert.StrContains(t, h.cast.prompts()[0], held)
	h.cast.letGo()
	assert.NoErr(t, <-done)
	users := storedUsers(t, h.repo, h.sessID)
	assert.Require(t, assert.Len(t, users, 1))
	assert.True(t, users[0].injected)
}

func TestTurnHopsStartAtZeroForThePersonsOwnTurn(t *testing.T) {
	state := &chatState{}
	assert.Eq(t, 0, state.turnHops)
	state.turnHops = 2
	assert.Eq(t, 2, state.turnHops)
}

// TestSteeredSessionMessageWaitsForItsOwnTurn: a session message asking to steer
// is not inserted into the running turn - that turn keeps its own hop depth, so
// replies inserted into it would escape the limit - it waits for a turn of its
// own like a follow-up, carrying its hops.
func TestSteeredSessionMessageWaitsForItsOwnTurn(t *testing.T) {
	gkcResetForSessionMessage(t)
	prov := newToolGateProv()
	h := newSendSteerHarness(t, prov)
	done := h.startTurn()
	<-prov.started() // a turn is running: a plain steer would go into it

	delivery, _, err := h.state.deliverMessage(process.ModeSteer, "回信", process.SessionFromPrefix+"ab12", "suga-k7", 1, nil)
	assert.Require(t, assert.NoErr(t, err))
	assert.False(t, delivery.Steered)
	assert.True(t, delivery.Queued)
	assert.Require(t, assert.Eq(t, 1, h.source.inbox.Pending()))
	event := mustTake(t, h.source.inbox)
	assert.Eq(t, 1, event.Hops)

	prov.letGo()
	assert.NoErr(t, <-done)
	// The running turn's requests never carried it.
	for _, p := range prov.prompts() {
		assert.NotContains(t, p, "回信")
	}
}

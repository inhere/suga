package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"

	gkconfig "github.com/gookit/config/v2"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/mock"
)

// scriptProv answers each model request with the next scripted text (the last
// one repeats) and records every request's user messages, so a test can read
// what the model was sent.
type scriptProv struct {
	mu      sync.Mutex
	replies []string
	calls   [][]string
}

func (p *scriptProv) Name() string { return "script" }

func (p *scriptProv) Generate(_ context.Context, req *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
	var users []string
	for _, m := range req.Messages {
		if m.Role == "user" {
			users = append(users, m.Content)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, users)
	reply := p.replies[min(len(p.calls)-1, len(p.replies)-1)]
	return &agentcore.GenerateResult{Content: reply, FinishReason: agentcore.FinishFinal}, nil
}

// last is the last user message of request i (the turn's own input).
func (p *scriptProv) last(i int) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[i][len(p.calls[i])-1]
}

// requests is how many model requests were made.
func (p *scriptProv) requests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

// goHarness is a chatState on the fake terminal with a real runner.
type goHarness struct {
	*askHarness
	state  *chatState
	repo   *store.Store
	sessID string
}

func newGoHarness(t *testing.T, provider agentcore.Provider) *goHarness {
	t.Helper()
	h := newAskHarness(t)
	h.source.SetSteering(true)
	runner, repo := newCLITestRunner(t, provider)
	model, err := runner.NewSession(context.Background(), "", "go test")
	assert.Require(t, assert.NoErr(t, err))
	render := newRenderer(rendererOptions{Out: h.out, Err: h.out})
	state := &chatState{
		ctx: context.Background(), runner: runner, source: h.source, render: render,
		stderr: h.out, sessionID: model.ID, stats: &chatStats{},
		idle:     newIdleConsolidation(runner, model.ID, 0, 0, render, nil, nil),
		steering: true,
	}
	t.Cleanup(func() { state.idle.Close() })
	return &goHarness{askHarness: h, state: state, repo: repo, sessID: model.ID}
}

// addPlan stores a plan entry in the session: steps are "status:step" pairs.
func (h *goHarness) addPlan(t *testing.T, steps ...string) {
	t.Helper()
	var items []map[string]string
	for _, s := range steps {
		status, step, _ := strings.Cut(s, ":")
		items = append(items, map[string]string{"step": step, "status": status})
	}
	raw, err := json.Marshal(map[string]any{"plan": items})
	assert.Require(t, assert.NoErr(t, err))
	_, err = h.repo.AppendEntries(context.Background(), h.sessID, store.NewEntry{Type: store.EntryPlan, JSON: raw})
	assert.Require(t, assert.NoErr(t, err))
}

// nudgeEvents are the session's "nudge" trace events.
func (h *goHarness) nudgeEvents(t *testing.T) []store.Event {
	t.Helper()
	events, err := h.repo.ListEvents(context.Background(), store.EventFilter{SessionID: h.sessID, Kinds: []string{store.EventNudge}})
	assert.Require(t, assert.NoErr(t, err))
	return events
}

func promiseEvidence() []personal.NudgeFinding {
	return []personal.NudgeFinding{
		{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "结尾说接下来我去写 T5 单测"},
		{Rule: personal.NudgeRulePlanOpen, Kind: personal.NudgeKindPlanOpen, Evidence: "计划还有 2 项未完成"},
	}
}

// TestGoTurn covers the four cases of :go (design D1).
func TestGoTurn(t *testing.T) {
	t.Run("evidence", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.nudge.last = promiseEvidence()
		line, injected, ok := h.state.goTurn("")
		assert.True(t, ok)
		assert.True(t, injected)
		assert.Eq(t, personal.NudgePrompt(promiseEvidence()), line)
		assert.True(t, h.state.nudge.nextPush)
		assert.True(t, h.state.nudge.chainKeyboard)
		events := h.nudgeEvents(t)
		assert.Len(t, events, 2)
		assert.Eq(t, "pushed", events[0].Attrs["action"])
		assert.Eq(t, 1, h.state.nudge.pushed[personal.NudgeKindPromise])
		assert.Eq(t, 1, h.state.nudge.pushed[personal.NudgeKindUnverifiedWrite])
	})
	t.Run("plan only", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.addPlan(t, "completed:写好 T1", "pending:写 T5 单测", "in_progress:跑回归")
		line, injected, ok := h.state.goTurn("")
		assert.True(t, ok)
		assert.True(t, injected)
		assert.Eq(t, "[继续] 计划还有 2 步未完成：\n- 写 T5 单测\n- 跑回归\n请继续完成，或说明为什么不需要继续。", line)
		assert.True(t, h.state.nudge.nextPush)
		events := h.nudgeEvents(t)
		assert.Require(t, assert.Len(t, events, 1))
		assert.Eq(t, "go-plan", events[0].Attrs["rule"])
		assert.Eq(t, personal.NudgeKindPlanOpen, events[0].Attrs["kind"])
		assert.Eq(t, "计划还有 2 项未完成", events[0].Attrs["evidence"])
	})
	t.Run("nothing to continue", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		_, _, ok := h.state.goTurn("")
		assert.False(t, ok)
		assert.False(t, h.state.nudge.nextPush)
		assert.StrContains(t, h.out.String(), "没有可继续的内容")
		assert.Len(t, h.nudgeEvents(t), 0)
	})
	t.Run("with text", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.addPlan(t, "pending:写 T5 单测")
		h.state.nudge.last = promiseEvidence()
		line, injected, ok := h.state.goTurn("批准实施")
		assert.True(t, ok)
		assert.False(t, injected)
		assert.Eq(t, "批准实施", line)
		assert.False(t, h.state.nudge.nextPush)
		assert.Eq(t, "[suga 附] 计划未完成：写 T5 单测；上一回合收工检查：结尾说接下来我去写 T5 单测；计划还有 2 项未完成", h.state.nudge.note)
		assert.Len(t, h.nudgeEvents(t), 0)
	})
	t.Run("note without plan or evidence is empty", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		line, _, ok := h.state.goTurn("继续")
		assert.True(t, ok)
		assert.Eq(t, "继续", line)
		assert.Eq(t, "", h.state.nudge.note)
	})
	t.Run("note is limited to 8 items of 120 runes", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		var steps []string
		for i := 1; i <= 9; i++ {
			steps = append(steps, fmt.Sprintf("pending:步骤%d", i))
		}
		h.addPlan(t, steps...)
		h.state.nudge.last = []personal.NudgeFinding{{Rule: "r", Kind: personal.NudgeKindPromise, Evidence: strings.Repeat("长", 200)}}
		_, _, _ = h.state.goTurn("继续")
		note := h.state.nudge.note
		assert.StrContains(t, note, "步骤8")
		assert.StrNotContains(t, note, "步骤9")
		_, evidence, ok := strings.Cut(note, "上一回合收工检查：")
		assert.Require(t, assert.True(t, ok))
		assert.Eq(t, 120, len([]rune(evidence)))
		assert.True(t, strings.HasSuffix(evidence, "..."))
	})
}

// TestGoEvidenceInvalidation: the evidence belongs to the turn that made it; a new
// turn, :compact, :rewind and :undo drop it.
func TestGoEvidenceInvalidation(t *testing.T) {
	t.Run("a new turn starts without evidence", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.nudge.last = promiseEvidence()
		h.state.beginNudgeTurn(false)
		assert.Len(t, h.state.nudge.last, 0)
		_, _, ok := h.state.goTurn("")
		assert.False(t, ok)
	})
	t.Run("clearNudgeEvidence", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.nudge.last = promiseEvidence()
		h.state.clearNudgeEvidence()
		assert.Len(t, h.state.nudge.last, 0)
	})
	t.Run("chat: :go uses the evidence, after :compact the plan", func(t *testing.T) {
		for _, compact := range []bool{false, true} {
			prov := &scriptProv{replies: []string{"接下来我去写 T5 单测。", "好的"}}
			runner, repo := newCLITestRunner(t, prov)
			model, err := runner.NewSession(context.Background(), "", "go chat")
			assert.Require(t, assert.NoErr(t, err))
			raw := `{"plan":[{"step":"写 T5 单测","status":"pending"}]}`
			_, err = repo.AppendEntries(context.Background(), model.ID, store.NewEntry{Type: store.EntryPlan, JSON: json.RawMessage(raw)})
			assert.Require(t, assert.NoErr(t, err))
			input := "干活\n:go\n:quit\n"
			if compact {
				input = "干活\n:compact\n:go\n:quit\n"
			}
			var stdout, stderr strings.Builder
			assert.NoErr(t, Run(context.Background(), runner, Options{SessionID: model.ID},
				strings.NewReader(input), &stdout, &stderr, nil))
			assert.Require(t, assert.True(t, prov.requests() >= 2))
			if compact {
				assert.StrContains(t, prov.last(prov.requests()-1), "[继续] 计划还有 1 步未完成")
			} else {
				assert.StrContains(t, prov.last(prov.requests()-1), "[收工检查]")
			}
		}
	})
}

// TestLocalSystemContext: the three parts of a turn's extra context all reach the
// model, in the order "!!" result, :go note, hook context; an empty part leaves
// no blank.
func TestLocalSystemContext(t *testing.T) {
	t.Run("all three in order", func(t *testing.T) {
		got := localSystemContext("LOCAL", "NOTE", "HOOK")
		assert.Eq(t, appendContext(appendContext("LOCAL", "NOTE"), "HOOK"), got)
		assert.True(t, strings.Index(got, "LOCAL") < strings.Index(got, "NOTE"))
		assert.True(t, strings.Index(got, "NOTE") < strings.Index(got, "HOOK"))
	})
	t.Run("empty parts", func(t *testing.T) {
		assert.Eq(t, "NOTE", localSystemContext("", "NOTE", ""))
		assert.Eq(t, appendContext("LOCAL", "HOOK"), localSystemContext("LOCAL", "", "HOOK"))
		assert.Eq(t, "", localSystemContext("", "", ""))
	})
}

// TestGoNoteReachesModelApart: a `:go 文字` turn sends the words as the request and
// the note as a user message of its own, so the request text stays the person's.
func TestGoNoteReachesModelApart(t *testing.T) {
	prov := &scriptProv{replies: []string{"好的"}}
	h := newGoHarness(t, prov)
	h.addPlan(t, "pending:写 T5 单测")
	line, injected, ok := h.state.goTurn("批准实施")
	assert.Require(t, assert.True(t, ok))
	assert.NoErr(t, h.state.runTurn(line, injected, nil))
	assert.Require(t, assert.Eq(t, 1, prov.requests()))
	assert.Eq(t, "批准实施", prov.last(0))
	users := prov.calls[0]
	assert.StrContains(t, users[len(users)-2], "[suga 附] 计划未完成：写 T5 单测")
	// the note belongs to that turn only
	assert.Eq(t, "", h.state.nudge.note)
}

// TestNudgeCommandDisplay: `:nudge` shows the mode and its source, a valid
// argument changes it, an invalid one leaves it; agents.nudge off wins over auto.
func TestNudgeCommandDisplay(t *testing.T) {
	reset := func(t *testing.T) {
		t.Helper()
		gkconfig.Reset()
		t.Cleanup(gkconfig.Reset)
	}
	t.Run("config source then session source", func(t *testing.T) {
		reset(t)
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.runNudgeCommand(":nudge")
		assert.StrContains(t, h.out.String(), "收工检查：hint（配置）")
		h.state.runNudgeCommand(":nudge auto")
		assert.Eq(t, nudgeModeAuto, h.state.nudge.getMode())
		h.state.runNudgeCommand(":nudge")
		assert.StrContains(t, h.out.String(), "收工检查：auto（本会话）")
	})
	t.Run("starts from agents.nudge_chat", func(t *testing.T) {
		reset(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge_chat", "auto"))
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.initNudgeMode()
		assert.Eq(t, nudgeModeAuto, h.state.nudge.getMode())
	})
	t.Run("invalid agents.nudge_chat reports once and stays hint", func(t *testing.T) {
		reset(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge_chat", "bad"))
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.initNudgeMode()
		assert.Eq(t, nudgeModeHint, h.state.nudge.getMode())
		assert.Eq(t, 1, strings.Count(h.out.String(), "agents.nudge_chat must be hint or auto"))
	})
	t.Run("bad argument keeps the mode", func(t *testing.T) {
		reset(t)
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		assert.NotEmpty(t, nudgeArgError(h.state.tr(), ":nudge foo"))
		assert.Empty(t, nudgeArgError(h.state.tr(), ":nudge off"))
		assert.Empty(t, nudgeArgError(h.state.tr(), ":nudge"))
		assert.Empty(t, nudgeArgError(h.state.tr(), ":nudge -h"))
		h.state.runNudgeCommand(":nudge foo")
		assert.Eq(t, nudgeModeHint, h.state.nudge.getMode())
		assert.StrContains(t, h.out.String(), "未知参数：foo")
	})
	t.Run("agents.nudge off beats auto", func(t *testing.T) {
		reset(t)
		assert.NoErr(t, gkconfig.Set("agents.nudge", "off"))
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.runNudgeCommand(":nudge auto")
		assert.Eq(t, nudgeModeHint, h.state.nudge.getMode())
		assert.StrContains(t, h.out.String(), "auto 不生效")
	})
}

// TestNudgeCheckModes: a real runner and provider finish a turn that promises and
// leaves a plan step open. Hint mode traces and shows it with the :go hint, off
// mode does neither.
func TestNudgeCheckModes(t *testing.T) {
	run := func(t *testing.T, mode nudgeMode) *goHarness {
		t.Helper()
		h := newGoHarness(t, &scriptProv{replies: []string{"接下来我去写 T5 单测。"}})
		h.addPlan(t, "pending:写 T5 单测")
		h.state.nudge.mode.Store(int32(mode))
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		return h
	}
	t.Run("hint", func(t *testing.T) {
		h := run(t, nudgeModeHint)
		assert.StrContains(t, h.out.String(), "⚠ ")
		assert.StrContains(t, h.out.String(), ":go 让模型继续")
		events := h.nudgeEvents(t)
		assert.True(t, len(events) >= 1)
		assert.Eq(t, "hinted", events[0].Attrs["action"])
		assert.True(t, len(h.state.nudge.last) >= 1)
	})
	t.Run("off", func(t *testing.T) {
		h := run(t, nudgeModeOff)
		assert.StrNotContains(t, h.out.String(), "⚠")
		assert.Len(t, h.nudgeEvents(t), 0)
		assert.Len(t, h.state.nudge.last, 0)
	})
}

// TestNudgeHintText: evidence is shown without terminal control sequences and at
// most 120 runes per piece.
func TestNudgeHintText(t *testing.T) {
	t.Run("plain evidence is joined", func(t *testing.T) {
		assert.Eq(t, "a；b", nudgeHintText([]personal.NudgeFinding{{Evidence: "a"}, {Evidence: "b"}}))
	})
	t.Run("control sequences and length", func(t *testing.T) {
		got := nudgeHintText([]personal.NudgeFinding{{Evidence: "\x1b[31m红" + strings.Repeat("长", 200)}})
		assert.StrNotContains(t, got, "\x1b")
		assert.StrNotContains(t, got, "[31m")
		assert.Eq(t, 120, len([]rune(got)))
		assert.True(t, strings.HasSuffix(got, "..."))
	})
}

// TestGoInRunningTurn: during a turn :go goes back to the input line without
// reaching the model, :nudge runs on the spot (a bad argument changes nothing).
func TestGoInRunningTurn(t *testing.T) {
	h := newSteerHarness(t, newGateProv())
	done := h.startTurn()
	<-h.cast.started()

	h.kb.Type(":nudge foo\r")
	waitUntil(t, "the bad argument usage", func() bool { return strings.Contains(h.out.String(), "未知参数：foo") })
	assert.Eq(t, nudgeModeHint, h.state.nudge.getMode())
	h.kb.Type(":nudge auto\r")
	waitUntil(t, "the mode is set", func() bool { return h.state.nudge.getMode() == nudgeModeAuto })
	h.kb.Type(":go\r")
	waitUntil(t, "the busy hint", func() bool { return strings.Contains(h.out.String(), "等它结束再发 :go") })
	assert.Eq(t, ":go", h.turnInputLine(t))

	h.cast.letGo()
	assert.NoErr(t, <-done)
	// none of the three lines reached the model as a steering message
	assert.Eq(t, []string{"干活"}, h.cast.prompts())
}

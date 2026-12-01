package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"

	gkconfig "github.com/gookit/config/v2"

	sugahooks "github.com/inhere/suga/internal/hooks"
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
	// hops is the automatic-reply depth of each request's turn.
	hops []int
	// onCall, when set, runs at the start of request i (0-based); an error it
	// returns is the request's failure, and it may block or cancel the turn.
	onCall func(ctx context.Context, i int) error
}

func (p *scriptProv) Name() string { return "script" }

func (p *scriptProv) Generate(ctx context.Context, req *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
	var users []string
	for _, m := range req.Messages {
		if m.Role == "user" {
			users = append(users, m.Content)
		}
	}
	p.mu.Lock()
	p.calls = append(p.calls, users)
	p.hops = append(p.hops, personal.TurnHops(ctx))
	i := len(p.calls) - 1
	reply := p.replies[min(i, len(p.replies)-1)]
	onCall := p.onCall
	p.mu.Unlock()
	if onCall != nil {
		if err := onCall(ctx, i); err != nil {
			return nil, err
		}
	}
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
			// The :go turn is request 1 (request 2 after :compact, which asks the
			// model for the summary); the go chain may push more after it (until
			// the plan is done or nothing moves), so the index is fixed instead
			// of "the last request".
			if compact {
				assert.StrContains(t, prov.last(2), "[继续] 计划还有 1 步未完成")
			} else {
				assert.StrContains(t, prov.last(1), "[收工检查]")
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
	// `:go 文字` opens a go chain: the plan step is still open, so the chain
	// pushes once more and then stops with no_progress.
	assert.Require(t, assert.Eq(t, 2, prov.requests()))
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
	waitUntil(t, "the busy hint", func() bool { return strings.Contains(h.out.String(), "回合结束后再发 :go") })
	assert.Eq(t, ":go", h.turnInputLine(t))

	h.cast.letGo()
	assert.NoErr(t, <-done)
	// none of the three lines reached the model as a steering message
	assert.Eq(t, []string{"干活"}, h.cast.prompts())
}

// TestDecideAutoPush: auto pushes only for a keyboard chain, a non-question
// answer, nothing inserted or queued, and findings below their limits.
func TestDecideAutoPush(t *testing.T) {
	promise := personal.NudgeFinding{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "p"}
	base := autoPushInput{mode: nudgeModeAuto, keyboardChain: true, findings: []personal.NudgeFinding{promise}}
	t.Run("everything satisfied pushes", func(t *testing.T) {
		assert.Eq(t, []personal.NudgeFinding{promise}, decideAutoPush(base))
	})
	for name, mutate := range map[string]func(*autoPushInput){
		"hint mode":            func(in *autoPushInput) { in.mode = nudgeModeHint },
		"off mode":             func(in *autoPushInput) { in.mode = nudgeModeOff },
		"not a keyboard chain": func(in *autoPushInput) { in.keyboardChain = false },
		"answer asks":          func(in *autoPushInput) { in.asks = true },
		"inserted messages":    func(in *autoPushInput) { in.hasBacks = true },
		"queued follow-up":     func(in *autoPushInput) { in.hasFollowUp = true },
		"over the limit":       func(in *autoPushInput) { in.pushed = map[string]int{personal.NudgeKindPromise: 2} },
		"no findings":          func(in *autoPushInput) { in.findings = nil },
	} {
		t.Run(name+" does not push", func(t *testing.T) {
			in := base
			mutate(&in)
			assert.Empty(t, decideAutoPush(in))
		})
	}
}

// stopHooks is a hook client whose Stop wait never ends by itself: Interrupt is
// counted and reports a reply that had already arrived.
type stopHooks struct {
	mu         sync.Mutex
	interrupts int
	released   chan sugahooks.Result
}

// release ends every Stop wait started so far (a background Stop task is
// waited for when its task manager closes).
func (h *stopHooks) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released != nil {
		close(h.released)
		h.released = nil
	}
}

func (h *stopHooks) Call(context.Context, sugahooks.Event) sugahooks.Response {
	return sugahooks.Response{}
}

func (h *stopHooks) StartStop(ctx context.Context, _ sugahooks.Event) sugahooks.Wait {
	h.mu.Lock()
	if h.released == nil {
		h.released = make(chan sugahooks.Result)
	}
	released := h.released
	h.mu.Unlock()
	done := make(chan sugahooks.Result, 1)
	// The wait ends with its context (a killed background Stop) or on release.
	go func() {
		select {
		case <-released:
		case <-ctx.Done():
		}
		done <- sugahooks.Result{}
		close(done)
	}()
	return &fakeStopWait{done: done, interrupt: func() {
		h.mu.Lock()
		h.interrupts++
		h.mu.Unlock()
	}, lost: "hook 回复"}
}

func (h *stopHooks) PostToolName(string) (string, bool) { return "", false }

func (h *stopHooks) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.interrupts
}

// autoHarness is a goHarness in auto mode whose model always promises (unless
// replies say otherwise).
func newAutoHarness(t *testing.T, prov *scriptProv) *goHarness {
	t.Helper()
	h := newGoHarness(t, prov)
	h.state.nudge.mode.Store(int32(nudgeModeAuto))
	return h
}

// pushedEvidence is the count of "pushed" trace events.
func (h *goHarness) pushedCount(t *testing.T) int {
	t.Helper()
	n := 0
	for _, ev := range h.nudgeEvents(t) {
		if ev.Attrs["action"] == "pushed" {
			n++
		}
	}
	return n
}

// TestRunTurnAutoPush drives runTurn in auto mode with a real runner and a
// scripted provider (design D2).
func TestRunTurnAutoPush(t *testing.T) {
	const promise = "接下来我去写 T5 单测。"
	t.Run("promise is pushed twice, then only a hint", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		h := newAutoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		assert.Eq(t, 3, prov.requests())
		first := h.nudgeEvents(t)[0]
		want := personal.NudgePrompt([]personal.NudgeFinding{{
			Rule: first.Attrs["rule"].(string), Kind: personal.NudgeKindPromise, Evidence: first.Attrs["evidence"].(string),
		}})
		assert.Eq(t, want, prov.last(1))
		assert.Eq(t, want, prov.last(2))
		assert.Eq(t, 2, h.pushedCount(t))
		assert.StrContains(t, h.out.String(), "自动继续")
		// the push turns do not reset the count and carry no hop depth
		assert.Eq(t, []int{0, 0, 0}, prov.hops)
		// at the limit the evidence is a plain hint again
		assert.StrContains(t, h.out.String(), ":go 让模型继续")
	})
	t.Run("promise and open plan: two evidence then one", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		h := newAutoHarness(t, prov)
		h.addPlan(t, "pending:写 T5 单测")
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		assert.Eq(t, 3, prov.requests())
		assert.Eq(t, 3, h.pushedCount(t))
	})
	t.Run("an injected turn is only hinted", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		h := newAutoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("来自投递", true, nil))
		assert.Eq(t, 1, prov.requests())
		assert.Eq(t, 0, h.pushedCount(t))
		assert.StrContains(t, h.out.String(), ":go 让模型继续")
	})
	t.Run("a question is not pushed", func(t *testing.T) {
		prov := &scriptProv{replies: []string{"接下来我去写 T5 单测，要我继续吗？"}}
		h := newAutoHarness(t, prov)
		h.addPlan(t, "pending:写 T5 单测")
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		assert.Eq(t, 1, prov.requests())
		assert.Eq(t, 0, h.pushedCount(t))
	})
	t.Run("held session messages wait for the person's own turn", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		h := newAutoHarness(t, prov)
		prov.onCall = func(_ context.Context, i int) error {
			if i == 0 {
				h.state.sessionMu.Lock()
				h.state.sessionHeld = append(h.state.sessionHeld, "HELD-MSG")
				h.state.sessionMu.Unlock()
			}
			return nil
		}
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		for i := 1; i <= 2; i++ {
			assert.StrNotContains(t, strings.Join(prov.calls[i], "\n"), "HELD-MSG")
		}
		assert.Eq(t, 1, h.state.heldSessionCount())
		assert.NoErr(t, h.state.runTurn("再来", false, nil))
		// The person's turn carries it: as an injected message of its own in front
		// of the typed line (suga-c6v2), no longer joined into that line.
		assert.StrContains(t, strings.Join(prov.calls[3], "\n"), "HELD-MSG")
		assert.Eq(t, "再来", prov.last(3))
	})
	t.Run("a Stop hook wait is interrupted and its reply joins the push", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise, "好了。"}}
		h := newAutoHarness(t, prov)
		hooks := &stopHooks{}
		h.state.hooks = hooks
		h.state.baseEvent = func(name string) sugahooks.Event { return sugahooks.Event{Name: name} }
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		assert.Eq(t, 2, prov.requests())
		assert.Eq(t, 1, hooks.count())
		assert.StrContains(t, strings.Join(prov.calls[1], "\n"), "hook 回复")
	})
	t.Run("a background Stop has no wait to interrupt, the push still happens", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise, "好了。"}}
		h := newAutoHarness(t, prov)
		hooks := &stopHooks{}
		h.state.hooks = hooks
		h.state.baseEvent = func(name string) sugahooks.Event { return sugahooks.Event{Name: name} }
		h.state.bgStop, _ = newBackgroundStop(t)
		h.state.bgStop.hooks = hooks
		t.Cleanup(hooks.release)
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		hooks.release()
		assert.Eq(t, 2, prov.requests())
		assert.Eq(t, 0, hooks.count())
	})
	t.Run("a failed push turn is not followed by another", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		prov.onCall = func(_ context.Context, i int) error {
			if i == 1 {
				return errors.New("boom")
			}
			return nil
		}
		h := newAutoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		assert.Eq(t, 2, prov.requests())
		assert.Eq(t, 1, h.pushedCount(t))
	})
	t.Run("a cancelled push turn is not followed by another", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		var h *goHarness
		prov.onCall = func(ctx context.Context, i int) error {
			if i == 1 {
				// the person presses Esc during the push turn
				h.state.currentTurn().endTurn(false)
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		h = newAutoHarness(t, prov)
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		assert.Eq(t, 2, prov.requests())
		assert.Eq(t, 1, h.pushedCount(t))
	})
	t.Run("leaving chat during the turn pushes nothing", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		var h *goHarness
		prov.onCall = func(_ context.Context, i int) error {
			if i == 0 {
				// a second Ctrl-C while the turn runs
				h.state.currentTurn().endTurn(true)
			}
			return nil
		}
		h = newAutoHarness(t, prov)
		err := h.state.runTurn("干活", false, nil)
		assert.ErrIs(t, err, errExitChat)
		assert.Eq(t, 1, prov.requests())
		assert.Eq(t, 0, h.pushedCount(t))
		assert.StrNotContains(t, h.out.String(), "自动继续")
	})
	t.Run("a bare :go counts as the chain's first push", func(t *testing.T) {
		prov := &scriptProv{replies: []string{promise}}
		h := newAutoHarness(t, prov)
		h.state.nudge.last = []personal.NudgeFinding{{Rule: personal.NudgeRulePromiseZh, Kind: personal.NudgeKindPromise, Evidence: "结尾说接下来"}}
		line, injected, ok := h.state.goTurn("")
		assert.Require(t, assert.True(t, ok))
		assert.NoErr(t, h.state.runTurn(line, injected, nil))
		// :go used one of the two promise pushes: one more is left
		assert.Eq(t, 2, prov.requests())
		assert.Eq(t, 2, h.pushedCount(t))
	})
}

// TestAutoPushGate: the exit of runOneTurn pushes only after a normal, complete
// turn with nothing inserted and chat not being left. A turn whose evidence a
// cancel or an exit raced with becomes a hint (runOneTurn), never a push.
func TestAutoPushGate(t *testing.T) {
	t.Run("all conditions", func(t *testing.T) {
		assert.True(t, autoPushGate(true, false, false, true, false, false))
	})
	for name, args := range map[string][6]bool{
		"nothing decided":   {false, false, false, true, false, false},
		"inserted messages": {true, true, false, true, false, false},
		"queued follow-up":  {true, false, true, true, false, false},
		"not completed":     {true, false, false, false, false, false},
		"cancelled":         {true, false, false, true, true, false},
		"exited":            {true, false, false, true, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			assert.False(t, autoPushGate(args[0], args[1], args[2], args[3], args[4], args[5]))
		})
	}
}

// stallStub counts the calls of chatState.stallJudge and plays its answer.
type stallStub struct {
	calls    int
	requests []string
	finding  *personal.NudgeFinding
	// during runs inside the call (a message queued or a mode change while the
	// judge works).
	during func()
}

func (st *stallStub) fn(_ context.Context, _ string, _ personal.RunResult, in personal.StallInput) personal.StallVerdict {
	st.calls++
	st.requests = append(st.requests, in.UserRequest)
	if st.during != nil {
		st.during()
	}
	if st.finding == nil {
		return personal.StallVerdict{Decision: "done"}
	}
	return personal.StallVerdict{Decision: "continue", Finding: st.finding}
}

func newStallStub() *stallStub {
	return &stallStub{finding: &personal.NudgeFinding{
		Rule: personal.NudgeRuleStallJudge, Kind: personal.NudgeKindStall, Evidence: "判定模型认为没做完：还有 T5",
	}}
}

// stallHarness is an auto-mode chat on a keyboard chain with the stub judge; its
// result ends with a plain statement that the rules do not match.
func newStallHarness(t *testing.T) (*goHarness, *stallStub, personal.RunResult) {
	t.Helper()
	h := newAutoHarness(t, &scriptProv{replies: []string{"x"}})
	h.state.nudge.chainKeyboard = true
	h.state.nudge.request = "做 T5"
	stub := newStallStub()
	h.state.stallJudge = stub.fn
	return h, stub, personal.RunResult{State: personal.RunCompleted, Status: agentcore.RunCompleted, Output: "已完成 T4。写 T5 单测。"}
}

func TestNudgeDecide(t *testing.T) {
	ctx := context.Background()
	t.Run("judges and pushes a continue", func(t *testing.T) {
		h, stub, result := newStallHarness(t)
		push, all := h.state.nudgeDecide(ctx, result, nil)
		assert.Eq(t, 1, stub.calls)
		assert.Eq(t, []string{"做 T5"}, stub.requests)
		assert.Eq(t, []personal.NudgeFinding{*stub.finding}, push)
		assert.Eq(t, []personal.NudgeFinding{*stub.finding}, all)
	})
	t.Run("a judge that says no leaves nothing", func(t *testing.T) {
		h, stub, result := newStallHarness(t)
		stub.finding = nil
		push, all := h.state.nudgeDecide(ctx, result, nil)
		assert.Eq(t, 1, stub.calls)
		assert.Len(t, push, 0)
		assert.Len(t, all, 0)
	})
	gates := map[string]func(h *goHarness, r *personal.RunResult) *turnInput{
		"hint mode": func(h *goHarness, _ *personal.RunResult) *turnInput {
			h.state.nudge.mode.Store(int32(nudgeModeHint))
			return nil
		},
		"off mode": func(h *goHarness, _ *personal.RunResult) *turnInput {
			h.state.nudge.mode.Store(int32(nudgeModeOff))
			return nil
		},
		"not a keyboard chain": func(h *goHarness, _ *personal.RunResult) *turnInput {
			h.state.nudge.chainKeyboard = false
			return nil
		},
		"ends with a question": func(_ *goHarness, r *personal.RunResult) *turnInput {
			r.Output = "T4 完成了，要我继续写 T5 吗？"
			return nil
		},
		"a queued follow-up": func(h *goHarness, _ *personal.RunResult) *turnInput {
			h.state.followUps.push("下一条")
			return nil
		},
		"a returned steer": func(_ *goHarness, r *personal.RunResult) *turnInput {
			r.ReturnedSteers = []personal.Steer{{Text: "插话"}}
			return nil
		},
		"an unaccepted steer": func(_ *goHarness, _ *personal.RunResult) *turnInput {
			return &turnInput{steers: []turnSteer{{msg: personal.Steer{Text: "插话"}, accepted: false}}}
		},
		"pushable rule evidence": func(_ *goHarness, r *personal.RunResult) *turnInput {
			r.Output = "接下来我去写 T5 单测。"
			return nil
		},
	}
	for name, setup := range gates {
		t.Run("no judge: "+name, func(t *testing.T) {
			h, stub, result := newStallHarness(t)
			turn := setup(h, &result)
			h.state.nudgeDecide(ctx, result, turn)
			assert.Eq(t, 0, stub.calls)
		})
	}
	t.Run("an accepted steer does not block the judge", func(t *testing.T) {
		h, stub, result := newStallHarness(t)
		turn := &turnInput{steers: []turnSteer{{msg: personal.Steer{Text: "插话"}, accepted: true}}}
		h.state.nudgeDecide(ctx, result, turn)
		assert.Eq(t, 1, stub.calls)
	})
}

// TestNudgeDecideRecheck: a message queued, or a mode change, while the judge
// ran drops the push; the verdict is then shown as a hint.
func TestNudgeDecideRecheck(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(h *goHarness) func(){
		"a message queued": func(h *goHarness) func() { return func() { h.state.followUps.push("下一条") } },
		"mode changed to hint": func(h *goHarness) func() {
			return func() { h.state.nudge.mode.Store(int32(nudgeModeHint)) }
		},
	}
	for name, during := range cases {
		t.Run(name, func(t *testing.T) {
			h, stub, result := newStallHarness(t)
			stub.during = during(h)
			push, all := h.state.nudgeDecide(ctx, result, nil)
			assert.Eq(t, 1, stub.calls)
			assert.Len(t, push, 0)
			assert.Eq(t, []personal.NudgeFinding{*stub.finding}, all)
			// the evidence stays for :go and is shown as a hint, not pushed
			assert.Eq(t, all, h.state.nudge.last)
			h.state.nudgeShow(push, all)
			assert.StrContains(t, h.out.String(), "判定模型认为没做完：还有 T5")
			events := h.nudgeEvents(t)
			assert.Require(t, assert.Len(t, events, 1))
			assert.Eq(t, "hinted", events[0].Attrs["action"])
			assert.Eq(t, personal.NudgeKindStall, events[0].Attrs["kind"])
		})
	}
	t.Run("an unaccepted steer that arrived meanwhile", func(t *testing.T) {
		h, stub, result := newStallHarness(t)
		turn := &turnInput{}
		stub.during = func() {
			turn.mu.Lock()
			turn.steers = append(turn.steers, turnSteer{accepted: false})
			turn.mu.Unlock()
		}
		push, all := h.state.nudgeDecide(ctx, result, turn)
		assert.Len(t, push, 0)
		assert.Len(t, all, 1)
	})
}

func TestUnacceptedCount(t *testing.T) {
	t.Run("nil turn", func(t *testing.T) {
		var turn *turnInput
		assert.Eq(t, 0, turn.unacceptedCount())
	})
	t.Run("counts only the messages the turn did not take", func(t *testing.T) {
		turn := &turnInput{steers: []turnSteer{{accepted: true}, {accepted: false}, {accepted: false}}}
		assert.Eq(t, 2, turn.unacceptedCount())
	})
}

// TestGoContinueFallback: `:go` without evidence or plan sends the generic
// continue request once the session has had a turn.
func TestGoContinueFallback(t *testing.T) {
	t.Run("a session that had a turn", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		h.state.nudge.hadTurn, h.state.nudge.hadTurnKnown = true, true
		line, injected, ok := h.state.goTurn("")
		assert.True(t, ok)
		assert.True(t, injected)
		assert.Eq(t, goContinuePrompt, line)
		assert.True(t, h.state.nudge.nextPush)
		assert.True(t, h.state.nudge.chainKeyboard)
		assert.Eq(t, 1, h.state.nudge.pushed[personal.NudgeKindPromise])
		events := h.nudgeEvents(t)
		assert.Require(t, assert.Len(t, events, 1))
		assert.Eq(t, personal.NudgeRuleGoContinue, events[0].Attrs["rule"])
		assert.Eq(t, personal.NudgeKindStall, events[0].Attrs["kind"])
		assert.Eq(t, "pushed", events[0].Attrs["action"])
	})
	t.Run("a new session still says nothing to continue", func(t *testing.T) {
		h := newGoHarness(t, mock.NewProvider(mock.Final("x")))
		_, _, ok := h.state.goTurn("")
		assert.False(t, ok)
		assert.StrContains(t, h.out.String(), "没有可继续的内容")
	})
	t.Run("a finished turn in this chat counts", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"好了。"}})
		assert.NoErr(t, h.state.runTurn("干活", false, nil))
		_, _, ok := h.state.goTurn("")
		assert.True(t, ok)
	})
	t.Run("hadTurn reads the store: a resumed session counts, an empty one does not", func(t *testing.T) {
		h := newGoHarness(t, &scriptProv{replies: []string{"好了。"}})
		assert.False(t, h.state.sessionHadTurn())
		// a turn run elsewhere (before --resume): this chat has not seen it yet
		h2 := newGoHarness(t, &scriptProv{replies: []string{"好了。"}})
		_, err := h2.state.runner.Run(context.Background(), personal.RunRequest{SessionID: h2.sessID, Prompt: "旧回合"})
		assert.NoErr(t, err)
		assert.True(t, h2.state.sessionHadTurn())
	})
}

// TestNudgeRequestNotOverwritten: the request the judge reads is the last one
// typed; an injected turn leaves it alone.
func TestNudgeRequestNotOverwritten(t *testing.T) {
	h := newGoHarness(t, &scriptProv{replies: []string{"好了。"}})
	assert.NoErr(t, h.state.runTurn("干活", false, nil))
	assert.Eq(t, "干活", h.state.nudge.request)
	assert.NoErr(t, h.state.runTurn("[任务通知] 完成", true, nil))
	assert.Eq(t, "干活", h.state.nudge.request)
	assert.NoErr(t, h.state.runTurn("再来", false, nil))
	assert.Eq(t, "再来", h.state.nudge.request)
}

// TestRunTurnStallPush drives runTurn in auto mode with the stub judge: a
// continue is pushed like a promise (bucket of 2), the answer is on screen before
// the judgement, and the pushed turn gets the judge's evidence.
func TestRunTurnStallPush(t *testing.T) {
	prov := &scriptProv{replies: []string{"已完成 T4。写 T5 单测。"}}
	h := newAutoHarness(t, prov)
	stub := newStallStub()
	answered := false
	stub.during = func() { answered = strings.Contains(h.out.String(), "写 T5 单测。") }
	h.state.stallJudge = stub.fn
	assert.NoErr(t, h.state.runTurn("干活", false, nil))
	assert.True(t, answered)
	// first turn, then two judge-driven pushes; the bucket is full for a third
	assert.Eq(t, 3, prov.requests())
	// the stub does not screen the quota the way Runner.StallFinding does, so it
	// is still asked after the second push; NudgePushes then refuses the third.
	assert.Eq(t, 3, stub.calls)
	assert.Eq(t, []string{"干活", "干活", "干活"}, stub.requests)
	assert.Eq(t, 2, h.pushedCount(t))
	assert.StrContains(t, prov.last(1), "stall-judge：判定模型认为没做完：还有 T5")
	assert.StrContains(t, h.out.String(), "自动继续")
}

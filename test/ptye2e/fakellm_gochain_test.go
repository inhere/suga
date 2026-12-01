//go:build ptye2e

package ptye2e

import (
	"strings"
	"sync"
)

// goPlanState is the goplan mode's memory across requests: whether the session
// got its plan and how many steps the fake has completed.
type goPlanState struct {
	mu    sync.Mutex
	wrote bool
	done  int
}

// goPlanCall is the goplan mode (chat go chain scenarios, chat_go_chain_test.go).
//
// An ordinary turn (a typed request) writes a GoPlanSteps-step plan with the
// first step in progress - unless GoPlanOnce is set and the session already got
// a plan - and answers with Reply (a promise to continue). A push turn (a user
// message starting with "[收工检查]" or "[继续]") first calls a shell_exec when
// GoPlanDenyTool is set (the scenario denies it at the approval question), then,
// unless GoPlanStall is set, completes the next plan step with update_plan; when
// every step is done it calls nothing. Every turn ends with the text Reply.
func (f *fakeLLM) goPlanCall(user string, step int, tools []string) *toolCall {
	if len(tools) == 0 {
		return nil // the compaction summary and the judge get text
	}
	steps := f.GoPlanSteps
	if steps <= 0 {
		steps = 3
	}
	f.goPlan.mu.Lock()
	defer f.goPlan.mu.Unlock()
	plan := func(done int) *toolCall {
		items := make([]any, 0, steps)
		for i := 0; i < steps; i++ {
			status := "pending"
			switch {
			case i < done:
				status = "completed"
			case i == done:
				status = "in_progress"
			}
			items = append(items, map[string]any{"step": "步骤" + string(rune('A'+i)), "status": status})
		}
		return &toolCall{"update_plan", map[string]any{"plan": items}}
	}
	if !strings.HasPrefix(user, "[收工检查]") && !strings.HasPrefix(user, "[继续]") {
		if step >= 1 || (f.GoPlanOnce && f.goPlan.wrote) {
			return nil
		}
		f.goPlan.wrote, f.goPlan.done = true, 0
		return plan(0)
	}
	var calls []func() *toolCall
	if f.GoPlanDenyTool {
		calls = append(calls, func() *toolCall {
			return &toolCall{"shell_exec", map[string]any{"command": osCommand("echo ok", "Write-Output ok")}}
		})
	}
	if !f.GoPlanStall && f.goPlan.done < steps {
		calls = append(calls, func() *toolCall {
			f.goPlan.done++
			return plan(f.goPlan.done)
		})
	}
	if step < len(calls) {
		return calls[step]()
	}
	return nil
}

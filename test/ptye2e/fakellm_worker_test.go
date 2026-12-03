//go:build ptye2e

package ptye2e

import (
	"regexp"
	"strings"
)

// The worker mode of the shared fake model (writable sub-agent W1-W12,
// chat_worker_test.go). A request whose system prompt carries workerPromptMarker
// is a worker sub-agent's own model call; every other request is the main
// session's, which runs MainScript and answers a worker's approval request with
// task approve / task deny.
//
// The script index of a worker is the number of tool results in the request
// (not the step since the last user message), so a message from the main agent
// - a steer, which is a user message - does not rewind it.
//
//	worker mode
//		MainScript       the main session's calls, by its step
//		WorkerScript     the worker's calls, by its tool result count
//		MainDeny         the main session answers a request with task deny
//		MainHold         the main session leaves a request notice unanswered, so
//		                 a scenario can end the worker first
//		WorkerWaitSend   the worker answers every request with a read-only
//		                 listing until the main agent's message arrived, so a
//		                 task send has a turn to land in
//		WorkerScripts    scripts per worker, picked by a text of the task
//		MainScripts      main session scripts, picked by a text of the person's line
//
// The main session's own text reply is Reply, so does the worker's.

// workerPromptMarker is what a worker's system prompt carries (G2): a request
// holding it is the worker's own model call, not the main session's.
const workerPromptMarker = "suga worker sub-agent"

// parentMessage is the prefix task send puts on a message for the sub-agent.
const parentMessage = "[来自主 agent 的消息] "

// isWorkerRequest reports a request made by a worker sub-agent.
func (f *fakeLLM) isWorkerRequest(messages []fakeMessage) bool {
	for _, m := range messages {
		if m.Role == "system" && strings.Contains(m.text(), workerPromptMarker) {
			return true
		}
	}
	return false
}

// toolResults counts the tool results of the request: the worker script's index.
func toolResults(messages []fakeMessage) int {
	n := 0
	for _, m := range messages {
		if m.Role == "tool" {
			n++
		}
	}
	return n
}

// hasParentMessage reports whether a message from the main agent is in the
// conversation (task send).
func hasParentMessage(messages []fakeMessage) bool {
	for _, m := range messages {
		if m.Role == "user" && strings.Contains(m.text(), parentMessage) {
			return true
		}
	}
	return false
}

// workerCall is the worker mode's script: the worker's own steps, or the main
// session's steps and its handling of a worker approval notice.
func (f *fakeLLM) workerCall(user string, step int, messages []fakeMessage, toolDone bool) *toolCall {
	if f.isWorkerRequest(messages) {
		return f.workerStep(user, messages)
	}
	if approve := f.approveCall(user, step, messages); approve != nil {
		return approve
	}
	for key, script := range f.MainScripts {
		if strings.Contains(user, key) {
			return scriptCall(script, step)
		}
	}
	return scriptCall(f.MainScript, step)
}

// workerStep answers one worker request: while WorkerWaitSend is set and the
// main agent has not written yet, a read-only listing keeps the turn open (the
// message then arrives with the next request); afterwards the script's step
// counts the tool results that follow the message. WorkerScripts overrides
// WorkerScript for the workers whose task text contains its key, so one
// scenario can run two workers with different scripts. task is the worker's own
// task text.
func (f *fakeLLM) workerStep(task string, messages []fakeMessage) *toolCall {
	idx := toolResults(messages)
	if f.WorkerWaitSend {
		if !hasParentMessage(messages) {
			return &toolCall{"file_list", map[string]any{"path": "."}}
		}
		idx = resultsAfterParent(messages)
	}
	for key, script := range f.WorkerScripts {
		if strings.Contains(task, key) {
			return scriptCall(script, idx)
		}
	}
	return scriptCall(f.WorkerScript, idx)
}

// resultsAfterParent counts the tool results that follow the last message from
// the main agent (0 while none came).
func resultsAfterParent(messages []fakeMessage) int {
	n := 0
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" && strings.Contains(messages[i].text(), parentMessage) {
			return n
		}
		if messages[i].Role == "tool" {
			n++
		}
	}
	return n
}

// scriptCall picks the step of a script; nil ends the turn with the reply.
func scriptCall(script []toolCall, step int) *toolCall {
	if step < 0 || step >= len(script) {
		return nil
	}
	return &script[step]
}

// noticeRequest finds a worker approval request in the user message of this
// request: the notice the worker filed (worker.approval.*), naming the request
// id and its layer.
var noticeRequest = regexp.MustCompile(`请求 (r\d+)（(\w+) 层）`)

// noticeTask finds the task a request notice belongs to: the task line right
// before it (`- t1 (agent) reports:`) names the background worker.
var noticeTask = regexp.MustCompile(`(?m)^- (\w+) \(agent\) reports:`)

// startedTask finds the task id a background sub-agent was started with.
var startedTask = regexp.MustCompile(`background agent task (\w+) started`)

// approveCall answers a worker's approval notice: task approve, or task deny
// when MainDeny is set, for the first request of the notice that is still
// unanswered. A notice carries every request still waiting (a newer notice
// replaces the older one), so one notice can need several calls. MainHold leaves
// the notice alone: the worker keeps waiting for an answer nobody gives.
func (f *fakeLLM) approveCall(user string, step int, messages []fakeMessage) *toolCall {
	if f.MainHold || !strings.Contains(user, "有待批准的请求") {
		return nil
	}
	f.mu.Lock()
	if f.answeredRequests == nil {
		f.answeredRequests = map[requestKey]bool{}
	}
	var next requestKey
	found := false
	for _, key := range noticeRequests(user) {
		// A request id is unique per task's mailbox, not per session: two workers
		// file their own r1.
		if !f.answeredRequests[key] {
			next, found = key, true
			break
		}
	}
	if found {
		f.answeredRequests[next] = true
	}
	f.mu.Unlock()
	if !found {
		return nil
	}
	args := map[string]any{"id": next.task, "request": next.request}
	action := "approve"
	if f.MainDeny {
		action, args["reason"] = "deny", "worker smoke denies it"
	}
	args["action"] = action
	return &toolCall{"task", args}
}

// requestKey names one approval request: the task whose mailbox holds it and the
// request id inside that mailbox.
type requestKey struct{ task, request string }

// noticeTaskID is the task of the first request notice in user: the last task
// line before that notice ("" when none precedes it).
func noticeTaskID(user string) string {
	keys := noticeRequests(user)
	if len(keys) == 0 {
		return ""
	}
	return keys[0].task
}

// noticeRequests lists the requests a task notice carries, in order: every
// task block of the notice (`- t1 (agent) reports:`) followed by the request
// lines it holds.
func noticeRequests(user string) []requestKey {
	var out []requestKey
	task := ""
	for _, line := range strings.Split(user, "\n") {
		if m := noticeTask.FindStringSubmatch(line); m != nil {
			task = m[1]
		}
		if m := noticeRequest.FindStringSubmatch(line); m != nil && task != "" {
			out = append(out, requestKey{task: task, request: m[1]})
		}
	}
	return out
}

// SetWorkerScript changes the worker's script between the phases of a scenario.
func (f *fakeLLM) SetWorkerScript(script []toolCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.WorkerScript = script
}

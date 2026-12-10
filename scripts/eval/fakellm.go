package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// fakeModel is a minimal OpenAI-compatible chat/completions server. It backs
// the runner's --fake mode (startFake, in-process; the Python fakellm of the
// old ptysmoke is retired) and the ACP driver tests.
//
// With Mode empty, answers are scripted by the last user message (tests):
// "narrate" first answers with narration text plus a shell_exec call and, once
// the tool result is in, with "after tool"; "slow" never answers in time;
// anything else answers "ans:<its first word>".
//
// With Mode set (a task's fake_mode), every user message is answered the same
// way, so a --fake run is deterministic (pipeline check only):
//
//	text  the text Reply
//	tool  one shell_exec call, then Reply once the tool result is in
//	edit  one file_grep call, then Reply (the old script's follow-up file_edit
//	      of its smoke target is dropped: eval fixtures have no such file)
//
// Reply defaults to fakeDefaultReply. Every request is logged.
type fakeModel struct {
	Mode  string
	Reply string

	mu   sync.Mutex
	reqs []fakeReq
}

const fakeDefaultReply = "完成"

type fakeReq struct {
	User     string   // text of the last user message
	LastRole string   // role of the last message (tool = a tool result is in)
	Tools    []string // names of the offered tools
	All      string   // the text of every message (the definition prompt is among them)
}

func (f *fakeModel) log() []fakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeReq(nil), f.reqs...)
}

// messageText reads the text of a chat message content: a string or a list of parts.
func messageText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return ""
}

func toolCallDelta(name, args string) map[string]any {
	return map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_1",
		"function": map[string]any{"name": name, "arguments": args}}}}
}

// plan returns the streamed deltas for a request; slow reports a request that
// must never be answered in time.
func (f *fakeModel) plan(req fakeReq) (deltas []map[string]any, slow bool) {
	if f.Mode != "" {
		reply := f.Reply
		if reply == "" {
			reply = fakeDefaultReply
		}
		// A tool result in means the call of this turn is done: answer.
		if req.LastRole != "tool" {
			switch f.Mode {
			case "tool":
				return []map[string]any{toolCallDelta("shell_exec", `{"command":"echo fake-eval"}`)}, false
			case "edit":
				return []map[string]any{toolCallDelta("file_grep", `{"pattern":"fake-eval"}`)}, false
			}
		}
		return []map[string]any{{"content": reply}}, false
	}
	switch {
	case strings.Contains(req.User, "slow"):
		return nil, true
	case strings.Contains(req.User, "narrate") && req.LastRole != "tool":
		return []map[string]any{{"content": "narration before tool"}, toolCallDelta("shell_exec", `{"command":"echo hi"}`)}, false
	case strings.Contains(req.User, "narrate"):
		return []map[string]any{{"content": "after tool"}}, false
	}
	first, _, _ := strings.Cut(strings.TrimSpace(req.User), " ")
	return []map[string]any{{"content": "ans:" + first}}, false
}

func (f *fakeModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) == 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	req := fakeReq{LastRole: body.Messages[len(body.Messages)-1].Role}
	for _, m := range body.Messages {
		if m.Role == "user" {
			req.User = messageText(m.Content)
		}
		req.All += messageText(m.Content) + "\n"
	}
	for _, t := range body.Tools {
		req.Tools = append(req.Tools, t.Function.Name)
	}
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	f.mu.Unlock()

	deltas, slow := f.plan(req)
	if slow {
		select {
		case <-time.After(time.Minute):
		case <-r.Context().Done():
			return
		}
	}
	usage := map[string]any{"prompt_tokens": 10, "completion_tokens": 2, "total_tokens": 12}
	if !body.Stream { // non-streaming calls (summaries) get one JSON body
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fake", "object": "chat.completion", "usage": usage,
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "ok"}}}})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(chunk any) {
		data, _ := json.Marshal(chunk)
		fmt.Fprintf(w, "data: %s\n\n", data)
		w.(http.Flusher).Flush()
	}
	for _, d := range deltas {
		send(map[string]any{"choices": []any{map[string]any{"delta": d}}})
	}
	send(map[string]any{"choices": []any{}, "usage": usage})
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// startFake serves a fakeModel in this process on a free loopback port and
// returns a stop func and the port. mode is the task's fake_mode, reply its
// fake_reply (empty: the default). The server also stops when ctx is done.
func startFake(ctx context.Context, mode, reply string) (func(), int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	srv := &http.Server{Handler: &fakeModel{Mode: mode, Reply: reply}}
	go func() { _ = srv.Serve(l) }()
	stop := func() { _ = srv.Close() }
	go func() { <-ctx.Done(); stop() }()
	return stop, l.Addr().(*net.TCPAddr).Port, nil
}

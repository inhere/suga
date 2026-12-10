package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/gookit/goutil/x/assert"
)

// acpFakeModel is a minimal OpenAI-compatible chat/completions server for the
// ACP driver tests (the Python fakellm of the old runner is retired and the Go
// one lives behind the ptye2e build tag). Answers are scripted by the last user
// message: "narrate" first answers with narration text plus a shell_exec call
// and, once the tool result is in, with "after tool"; "slow" never answers in
// time; anything else answers "ans:<its first word>". Every request is logged.
type acpFakeModel struct {
	mu   sync.Mutex
	reqs []acpFakeReq
}

type acpFakeReq struct {
	User     string   // text of the last user message
	LastRole string   // role of the last message (tool = a tool result is in)
	Tools    []string // names of the offered tools
	All      string   // the text of every message (the definition prompt is among them)
}

func (f *acpFakeModel) log() []acpFakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]acpFakeReq(nil), f.reqs...)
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

func (f *acpFakeModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	req := acpFakeReq{LastRole: body.Messages[len(body.Messages)-1].Role}
	for _, m := range body.Messages {
		switch m.Role {
		case "user":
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

	var deltas []map[string]any
	switch {
	case strings.Contains(req.User, "slow"):
		select {
		case <-time.After(time.Minute):
		case <-r.Context().Done():
			return
		}
	case strings.Contains(req.User, "narrate") && req.LastRole != "tool":
		deltas = append(deltas, map[string]any{"content": "narration before tool"},
			map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_1",
				"function": map[string]any{"name": "shell_exec", "arguments": `{"command":"echo hi"}`}}}})
	case strings.Contains(req.User, "narrate"):
		deltas = append(deltas, map[string]any{"content": "after tool"})
	default:
		first, _, _ := strings.Cut(strings.TrimSpace(req.User), " ")
		deltas = append(deltas, map[string]any{"content": "ans:" + first})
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

// acpEnv is a runnable evaluation: the real suga binary (built once), a fake
// model, a config source pointing at it, tasks and variant dirs.
type acpEnv struct {
	bin, tasks, cfg, out string
	model                *acpFakeModel
	base                 string
}

var (
	acpBuildOnce sync.Once
	acpBuildBin  string
	acpBuildErr  error
)

// buildSuga builds cmd/suga once per test binary.
func buildSuga(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the suga binary")
	}
	acpBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "eval-acp-bin-")
		if err != nil {
			acpBuildErr = err
			return
		}
		acpBuildBin = filepath.Join(dir, "suga")
		if runtime.GOOS == "windows" {
			acpBuildBin += ".exe"
		}
		out, err := exec.Command("go", "build", "-o", acpBuildBin, "github.com/inhere/suga/cmd/suga").CombinedOutput()
		if err != nil {
			acpBuildErr = fmt.Errorf("go build: %v: %s", err, out)
		}
	})
	if acpBuildErr != nil {
		t.Fatal(acpBuildErr)
	}
	return acpBuildBin
}

func newACPEnv(t *testing.T) *acpEnv {
	t.Helper()
	bin := buildSuga(t)
	fake := &acpFakeModel{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	base := t.TempDir()
	e := &acpEnv{bin: bin, model: fake, base: base, tasks: filepath.Join(base, "tasks"), cfg: filepath.Join(base, "cfg"), out: filepath.Join(base, "out")}
	assert.NoErr(t, os.MkdirAll(e.cfg, 0o755))
	cfg := fmt.Sprintf("model: fake/m1\nproviders:\n  fake:\n    type: openai\n    base_url: %s/v1\n    api_key: k\n", srv.URL)
	assert.NoErr(t, os.WriteFile(filepath.Join(e.cfg, "config.yaml"), []byte(cfg), 0o644))
	return e
}

// addTask writes tasks/<name>/task.yaml (yaml is the body after the name line).
func (e *acpEnv) addTask(t *testing.T, name, yaml string) {
	t.Helper()
	dir := filepath.Join(e.tasks, name)
	assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "fixture"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, "fixture", "go.mod"), []byte("module evalfixture/"+name+"\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, "task.yaml"), []byte("name: "+name+"\n"+yaml), 0o644))
}

// addVariant writes a variant dir with an optional agent file.
func (e *acpEnv) addVariant(t *testing.T, name, agent string) string {
	t.Helper()
	dir := filepath.Join(e.base, "variants", name)
	assert.NoErr(t, os.MkdirAll(dir, 0o755))
	if agent != "" {
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "agent"), []byte(agent+"\n"), 0o644))
	}
	return dir
}

func (e *acpEnv) run(t *testing.T, extra ...string) error {
	t.Helper()
	args := append([]string{"--bin", e.bin, "--driver", "acp", "--config-from", e.cfg, "--tasks-dir", e.tasks, "--out", e.out}, extra...)
	return run(args)
}

func readResults(t *testing.T, out string) []Result {
	t.Helper()
	f, err := os.Open(filepath.Join(out, "results.jsonl"))
	assert.NoErr(t, err)
	defer f.Close()
	var rs []Result
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var r Result
		assert.NoErr(t, json.Unmarshal(sc.Bytes(), &r))
		rs = append(rs, r)
	}
	return rs
}

func hasTool(tools []string, name string) bool {
	for _, n := range tools {
		if n == name {
			return true
		}
	}
	return false
}

// TestACPDriver runs real `suga acp` sessions against the fake model.
func TestACPDriver(t *testing.T) {
	t.Run("two turns, session id, read-only vs allow-write", func(t *testing.T) {
		e := newACPEnv(t)
		e.addTask(t, "acp-ro", "prompts:\n  - first question\n  - second question\nchecks:\n  - {type: answer_contains, text: \"ans:second\"}\n")
		e.addTask(t, "acp-rw", "mode: allow-write\nprompt: writer job\nchecks:\n  - {type: answer_contains, text: \"ans:writer\"}\n")
		assert.NoErr(t, e.run(t))
		rs := readResults(t, e.out)
		assert.Eq(t, 2, len(rs))
		for _, r := range rs {
			assert.Eq(t, "", r.Error)
			assert.True(t, r.Passed)
			// The id session/new returned replaced the pre-generated eval-... one, and
			// the stats read through it found the session's calls.
			assert.False(t, strings.HasPrefix(r.SessionID, "eval-"), r.SessionID)
			assert.True(t, r.Calls > 0, "stats read through the ACP session id")
		}
		assert.Eq(t, "acp-ro", rs[0].Task)
		assert.Eq(t, 2, len(rs[0].Turns))
		assert.Eq(t, "ans:first", rs[0].Turns[0].Answer)
		assert.Eq(t, "ans:second", rs[0].Turns[1].Answer)
		assert.Eq(t, "ans:second", rs[0].Answer)
		// The read-only task's session mode is read_only (no write tools offered),
		// the allow-write task keeps the default mode (write tools, worker on).
		for _, req := range e.model.log() {
			if len(req.Tools) == 0 {
				continue
			}
			switch {
			case strings.Contains(req.User, "question"):
				assert.False(t, hasTool(req.Tools, "file_write"), req.Tools)
			case strings.Contains(req.User, "writer"):
				assert.True(t, hasTool(req.Tools, "file_write"), req.Tools)
			}
		}
	})

	t.Run("answer is the text after the last tool call", func(t *testing.T) {
		e := newACPEnv(t)
		e.addTask(t, "acp-narrate", "mode: allow-write\nprompt: narrate then answer\nchecks:\n  - {type: answer_contains, text: \"after tool\"}\n  - {type: answer_not_contains, text: \"narration\"}\n")
		assert.NoErr(t, e.run(t))
		rs := readResults(t, e.out)
		assert.Eq(t, 1, len(rs))
		assert.Eq(t, "", rs[0].Error)
		assert.Eq(t, "after tool", rs[0].Answer)
		assert.True(t, rs[0].Passed)
		assert.True(t, rs[0].ToolCalls > 0, "the shell_exec ran (permission allowed once)")
	})

	t.Run("variant agent definition is selected", func(t *testing.T) {
		e := newACPEnv(t)
		e.addTask(t, "acp-agent", "prompt: hello there\nchecks:\n  - {type: answer_contains, text: \"ans:hello\"}\n")
		plain := e.addVariant(t, "on", "")
		sup := e.addVariant(t, "supervisor", "supervisor")
		assert.NoErr(t, e.run(t, "--variant", plain, "--variant", sup))
		rs := readResults(t, e.out)
		assert.Eq(t, 2, len(rs))
		var withDef, without int
		for _, req := range e.model.log() {
			if !strings.Contains(req.User, "hello") {
				continue
			}
			if strings.Contains(req.All, "Work in four phases") {
				withDef++
			} else {
				without++
			}
		}
		assert.True(t, withDef > 0, "the supervisor definition reaches the model")
		assert.True(t, without > 0, "the variant without an agent file runs the default")
	})

	t.Run("timeout ends the server process tree", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("process scan through /proc")
		}
		e := newACPEnv(t)
		e.addTask(t, "acp-slow", "prompt: slow please\n")
		started := time.Now()
		assert.NoErr(t, e.run(t, "--timeout", "4s"))
		assert.True(t, time.Since(started) < 40*time.Second)
		rs := readResults(t, e.out)
		assert.Eq(t, 1, len(rs))
		assert.False(t, rs[0].Passed)
		assert.True(t, rs[0].Error != "", "the timeout is the run's error")
		// No process of this evaluation's SUGA_HOME is left.
		home := filepath.Join(e.out, "acp-slow", "home")
		assert.Eq(t, 0, processesWithEnv(t, "SUGA_HOME="+home))
	})

	t.Run("option errors", func(t *testing.T) {
		e := newACPEnv(t)
		e.addTask(t, "acp-x", "prompt: x\n")
		assert.Err(t, e.run(t, "--agent", "omp"))
		assert.Err(t, run([]string{"--driver", "bogus", "--bin", e.bin, "--config-from", e.cfg, "--tasks-dir", e.tasks}))
		assert.Err(t, e.run(t, "--suga-args", "--foo"))
	})
}

// processesWithEnv counts the live processes whose environment has the given
// KEY=VALUE entry (Linux /proc), ignoring this process.
func processesWithEnv(t *testing.T, kv string) int {
	t.Helper()
	entries, err := filepath.Glob("/proc/[0-9]*/environ")
	assert.NoErr(t, err)
	n := 0
	for _, p := range entries {
		if strings.Contains(p, fmt.Sprintf("/proc/%d/", os.Getpid())) {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, e := range strings.Split(string(raw), "\x00") {
			if e == kv {
				n++
			}
		}
	}
	return n
}

// TestACPClientAnswer pins the answer rule of a turn: a new tool call clears
// the narration before it, and a late tool update (a background task or worker
// ending after the final reply) keeps the final reply.
func TestACPClientAnswer(t *testing.T) {
	chunk := func(text string) acp.SessionNotification {
		return acp.SessionNotification{Update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
			Content: acp.ContentBlock{Text: &acp.ContentBlockText{Text: text}}}}}
	}
	call := acp.SessionNotification{Update: acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{}}}
	update := acp.SessionNotification{Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{}}}
	ctx := context.Background()

	t.Run("narration before a tool call is dropped", func(t *testing.T) {
		c := &acpClient{}
		for _, n := range []acp.SessionNotification{chunk("let me look"), call, update, chunk("final reply")} {
			assert.NoErr(t, c.SessionUpdate(ctx, n))
		}
		assert.Eq(t, "final reply", c.text())
	})
	t.Run("a late tool update keeps the final reply", func(t *testing.T) {
		c := &acpClient{}
		for _, n := range []acp.SessionNotification{call, chunk("final reply"), update} {
			assert.NoErr(t, c.SessionUpdate(ctx, n))
		}
		assert.Eq(t, "final reply", c.text())
	})
}

//go:build ptye2e

package ptye2e

import (
	"fmt"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gookit/gopty/ptytest"
)

// memoryJudged is the end line of a write the decision model approved (design
// 2026-12-07 judged-memory-visibility); an asked write keeps memorySaved.
const memoryJudged = `已记住（判断放行）：Smoke rule（project）`

// memoryJudgeRun is one chat over a fake chat model and a fake System One
// endpoint (suag-5qb4 T4): the session, its child environment and working
// directory for `inspect trace`, and the decision endpoint so a scenario can
// count its calls.
type memoryJudgeRun struct {
	session *ptytest.Session
	env     []string
	work    string
	sys     *fakeSystemOne
}

// startMemoryJudge starts a chat whose sessions become tainted by a shell_exec
// (memory.taint_tools) and whose memory.write_tainted is judge, with
// models.decision pointing at a fake System One endpoint that answers choice
// with p_allow = allow. The decision model is a systemone model of the fake
// provider with a base_url of its own, so the client posts to <fake>/systemone
// while the conversation keeps going to the chat endpoint.
func startMemoryJudge(t *testing.T, binary, choice string, allow float64) memoryJudgeRun {
	t.Helper()
	sys := &fakeSystemOne{Choice: choice, Allow: allow}
	sysServer := httptest.NewServer(sys)
	t.Cleanup(sysServer.Close)
	server := httptest.NewServer(&fakeLLM{Mode: "memory", Delay: 300 * time.Millisecond})
	t.Cleanup(server.Close)

	home, work := t.TempDir(), t.TempDir()
	o := chatOpts{
		Home: home, Work: work, URL: server.URL,
		ProviderExtra: fmt.Sprintf("    models:\n      m1: {}\n      sysone:\n        type: systemone\n        base_url: %s\n", sysServer.URL),
		ToolsExtra:    "  approval: auto\n",
		MemoryExtra:   "  write_tainted: judge\n  taint_tools: [shell_exec]\n",
		Extra:         "models:\n  decision: fake/sysone\n",
	}
	s, env := startChatOpts(t, binary, o)
	return memoryJudgeRun{session: s, env: env, work: work, sys: sys}
}

// TestChatMemoryJudge covers the decision-model step in front of chat's memory
// question end to end (design 2026-12-05 judge-fewer-approvals, suag-5qb4 T4):
//
//	allow (p_allow 0.95): the write happens without the question, the trace
//	  carries memory_judge add=allow and the decision endpoint was called
//	ask:                   the question is asked, y writes, the trace carries
//	                      memory_judge add=ask
//
// A session is made tainted by a shell_exec first, and the fake chat model then
// adds one memory ("Smoke rule"), which is what the judge decides about. Every
// turn ends on its own "tokens · " status line (waitTurnEnd), never on the "❯"
// echo of the line that started it.
func TestChatMemoryJudge(t *testing.T) {
	binary := buildSuga(t)

	// taintedAdd sends the turn's request and returns a mark taken before it, so
	// the checks only see this turn's output. The turn is the fake model's memory
	// script: shell_exec (which taints the session), then the memory add.
	taintedAdd := func(t *testing.T, s *ptytest.Session) int {
		t.Helper()
		mark := s.Mark()
		s.SendLine("跑一下再记")
		until(t, s, "the shell call ran", `⎿ ok: SMOKE_OK`, mark)
		return mark
	}

	t.Run("allow writes without asking", func(t *testing.T) {
		r := startMemoryJudge(t, binary, "allow", 0.95)
		s := r.session
		mark := s.Mark()
		until(t, s, "banner", `Suga chat · fake/m1`, mark)
		until(t, s, "❯ prompt", `❯ `, mark)

		m := taintedAdd(t, s)
		until(t, s, "written as judge-approved", memoryJudged, m)
		waitTurnEnd(t, s, m)
		// The judged allow is the point: the question never comes up. Checked on
		// the byte stream and on the screen: a repainted row can hide the text
		// from the stream.
		check(t, "allow: no memory question", !s.Contains(memoryQuestion, m))
		check(t, "allow: screen has no question", !screenContains(t, s, `写入记忆？`))

		session := ctrlCTwice(t, s)
		check(t, "session id", session != "")
		check(t, "allow: the decision model was called", r.sys.Calls() >= 1)
		check(t, "allow: decisions go to /systemone", pathsAre(r.sys.Paths(), "/systemone"))
		if session == "" {
			return
		}
		events := traceEvents(t, binary, r.work, r.env, session)
		ev := findEvent(events, "memory_judge", "add")
		check(t, "trace: a memory_judge add event", ev != nil)
		if ev == nil {
			return
		}
		check(t, "trace: verdict allow", ev["status"] == "allow")
		a := attrs(ev)
		p, _ := a["p"].(float64)
		check(t, "trace: p_allow", p >= 0.94 && p <= 0.96)
		check(t, "trace: decided by the judge step", a["step"] == "judge")

		// The write event says who approved it and keeps the title.
		w := findEvent(events, "memory_write", "add")
		check(t, "trace: a memory_write add event", w != nil)
		if w != nil {
			check(t, "trace: approved_by judge", attrs(w)["approved_by"] == "judge")
			check(t, "trace: title kept", attrs(w)["title"] == "Smoke rule")
		}
		// `suga memory judged` lists it from the trace.
		listed := runMemoryJudged(t, binary, r.work, r.env, session)
		check(t, "memory judged lists the title", strings.Contains(listed, `"title":"Smoke rule"`))
	})

	t.Run("ask falls back to the question", func(t *testing.T) {
		r := startMemoryJudge(t, binary, "ask", 0.1)
		s := r.session
		mark := s.Mark()
		until(t, s, "banner", `Suga chat · fake/m1`, mark)
		until(t, s, "❯ prompt", `❯ `, mark)

		m := taintedAdd(t, s)
		until(t, s, "the question is asked", memoryQuestion, m)
		// The doubt of the decision model ends in the question, not in a write.
		check(t, "ask: nothing written yet", !s.Contains(memorySaved, m))
		s.SendLine("y")
		until(t, s, "y: written", memorySaved, m)
		waitTurnEnd(t, s, m)
		// Answered by the person: the plain wording, not the judged one.
		check(t, "ask: no judged wording", !s.Contains(`判断放行`, m))

		session := ctrlCTwice(t, s)
		check(t, "session id", session != "")
		check(t, "ask: the decision model was called", r.sys.Calls() >= 1)
		if session == "" {
			return
		}
		events := traceEvents(t, binary, r.work, r.env, session)
		ev := findEvent(events, "memory_judge", "add")
		check(t, "trace: a memory_judge add event", ev != nil)
		if ev == nil {
			return
		}
		check(t, "trace: verdict ask", ev["status"] == "ask")
		w := findEvent(events, "memory_write", "add")
		check(t, "trace: a memory_write add event", w != nil)
		if w != nil {
			_, has := attrs(w)["approved_by"]
			check(t, "trace: no approved_by on an asked write", !has)
		}
	})

	// The judge asks one choice question about the memory, so the endpoint sees
	// the protocol's body shape and not a chat request.
	t.Run("the decision request is a choice question on the memory", func(t *testing.T) {
		r := startMemoryJudge(t, binary, "allow", 0.95)
		s := r.session
		mark := s.Mark()
		until(t, s, "❯ prompt", `❯ `, mark)
		m := taintedAdd(t, s)
		until(t, s, "written", memoryJudged, m)
		waitTurnEnd(t, s, m)
		check(t, "session id", ctrlCTwice(t, s) != "")

		reqs := r.sys.Requests()
		check(t, "the endpoint was called", len(reqs) > 0)
		if len(reqs) == 0 {
			return
		}
		q, ok := reqs[0].Questions["q"]
		check(t, "question q is a choice", ok && q.Type == "choice")
		check(t, "the choice carries both options", ok && q.Criteria["allow"] != "" && q.Criteria["ask"] != "")
		mem, ok := reqs[0].State["memory"].(map[string]any)
		check(t, "the state carries the memory", ok && mem["title"] == "Smoke rule")
	})
}

// runMemoryJudged runs `suga memory judged --session <id> --json` in the chat's
// working directory and environment and returns its output.
func runMemoryJudged(t *testing.T, binary, work string, env []string, session string) string {
	t.Helper()
	cmd := exec.Command(binary, "memory", "judged", "--session", session, "--json")
	cmd.Dir, cmd.Env = work, env
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("memory judged: %v", err)
	}
	return string(out)
}

// screenContains reports whether the screen shows pattern anywhere (a wrapped
// row joined again), so a scenario can assert that something did not happen.
func screenContains(t *testing.T, s *ptytest.Session, pattern string) bool {
	t.Helper()
	return regexpMatch(pattern, screenText(s, chatCols))
}

// pathsAre reports whether every recorded request path is path and at least one
// request was recorded: the decision client posts to <base>/systemone, not to
// the chat endpoint's path.
func pathsAre(paths []string, path string) bool {
	if len(paths) == 0 {
		return false
	}
	for _, p := range paths {
		if p != path {
			return false
		}
	}
	return true
}

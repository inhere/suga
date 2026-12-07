package wiring

// Tests of the decision-model step in front of chat's memory-add question
// (suag-5qb4 T3): the mounting gate, every path of judgeMemoryConfirm with a
// counting fake decision model inside real turns, and two assembly cases that
// check where the judge model comes from. All texts are placeholders.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/memory"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// fakeMemDecider counts calls and answers with a fixed answer or error.
type fakeMemDecider struct {
	calls int
	ans   llm.DecisionAnswer
	err   error
}

func (f *fakeMemDecider) ask(context.Context, map[string]any, llm.DecisionQuestion) (llm.DecisionAnswer, int, int, error) {
	f.calls++
	return f.ans, 0, 0, f.err
}

func memAnswer(choice string, allow float64) llm.DecisionAnswer {
	return llm.DecisionAnswer{Type: "choice", Choice: choice,
		Probabilities: map[string]float64{"allow": allow, "ask": 1 - allow}}
}

// seqProbe answers CanAsk from a sequence; the last value repeats.
type seqProbe struct {
	mu    sync.Mutex
	seq   []bool
	calls int
}

func (p *seqProbe) CanAsk() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := min(p.calls, len(p.seq)-1)
	p.calls++
	return p.seq[i]
}

// judgeRig is a memory runtime whose confirm is judgeMemoryConfirm over a fake
// decision model, with the question counted.
type judgeRig struct {
	env    *memEnv
	origin *tools.ExternalOrigin
	probe  *seqProbe
	asks   int
	always map[string]bool
	// confirm is the judged confirm function itself, for direct calls.
	confirm MemoryConfirmFunc
}

// copied is a placeholder fragment longer than the copy window.
const copied = "alpha-bravo-charlie-delta-echo-foxtrot-golf-hotel-india-juliet"

func newJudgeRig(t *testing.T, judge memoryDecider, canAsk ...bool) *judgeRig {
	t.Helper()
	r := &judgeRig{origin: tools.NewExternalOrigin(), probe: &seqProbe{seq: canAsk}, always: map[string]bool{}}
	if len(canAsk) == 0 {
		r.probe.seq = []bool{true}
	}
	ask := func(context.Context, memory.Scope, memory.Op) error { r.asks++; return nil }
	r.env = newMemEnv(t, memoryWritePolicy{Write: memoryWriteAuto, Tainted: memoryTaintedJudge}, false,
		func(ctx context.Context, s memory.Scope, op memory.Op) error { return r.confirm(ctx, s, op) })
	r.env.host.bindOrigin(r.origin)
	r.confirm = judgeMemoryConfirm(memoryJudgeDeps{judge: judge, host: r.env.host,
		always: func(s string) bool { return r.always[s] }, probe: r.probe}, ask)
	return r
}

// verdicts lists the memory_judge events of a session as "action:verdict".
func (r *judgeRig) verdicts(t *testing.T, sid string) []string {
	t.Helper()
	var out []string
	for _, e := range eventsOfKind(t, r.env.repo, sid, "memory_judge") {
		out = append(out, e.Name+":"+e.Status)
	}
	return out
}

func TestMemoryJudgeEnabled(t *testing.T) {
	// The base row is the only open one; every other row flips one condition.
	cases := []struct {
		name          string
		chat          bool
		approval      string
		tainted       string
		haveConfirmer bool
		want          bool
	}{
		{"chat, below trust, judge, confirmer", true, "", memoryTaintedJudge, true, true},
		{"auto tier is below trust", true, "auto", memoryTaintedJudge, true, true},
		{"not chat (ACP, SDK, run)", false, "", memoryTaintedJudge, true, false},
		{"trust", true, string(tools.ApprovalModeTrust), memoryTaintedJudge, true, false},
		{"ask", true, "", memoryTaintedAsk, true, false},
		{"deny", true, "", memoryTaintedDeny, true, false},
		{"allow", true, "", memoryTaintedAllow, true, false},
		{"no confirmer", true, "", memoryTaintedJudge, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Eq(t, c.want, memoryJudgeEnabled(c.chat, c.approval, c.tainted, c.haveConfirmer))
		})
	}
}

func TestMemoryJudgeConfirm(t *testing.T) {
	// one runs a tainted turn adding one memory; prep may seed the session.
	one := func(t *testing.T, r *judgeRig, args map[string]any, prep func(sid string)) (sid string, results []personal.Event) {
		t.Helper()
		sid = r.env.session(t, true)
		if prep != nil {
			prep(sid)
		}
		results, err := r.env.turn(t, sid, args)
		assert.Require(t, assert.NoErr(t, err))
		return sid, results
	}

	t.Run("allow writes without asking", func(t *testing.T) {
		dec := &fakeMemDecider{ans: memAnswer("allow", 0.95)}
		r := newJudgeRig(t, dec)
		sid, results := one(t, r, addArgs("One"), nil)
		assert.False(t, results[0].IsError)
		assert.Eq(t, 0, r.asks)
		assert.Eq(t, 1, dec.calls)
		assert.Eq(t, []string{"one"}, r.env.entries(t))
		assert.Eq(t, []string{"add:allow"}, r.verdicts(t, sid))
		ev := eventsOfKind(t, r.env.repo, sid, "memory_judge")[0]
		assert.Eq(t, 0.95, ev.Attrs["p"])
		assert.Eq(t, "judge", ev.Attrs["step"])
	})
	t.Run("ask answer and low probability ask the person", func(t *testing.T) {
		for name, ans := range map[string]llm.DecisionAnswer{
			"ask choice":      memAnswer("ask", 0.1),
			"allow below 0.8": memAnswer("allow", 0.79),
		} {
			t.Run(name, func(t *testing.T) {
				dec := &fakeMemDecider{ans: ans}
				r := newJudgeRig(t, dec)
				sid, _ := one(t, r, addArgs("One"), nil)
				assert.Eq(t, 1, r.asks)
				assert.Eq(t, 1, dec.calls)
				assert.Eq(t, []string{"add:ask"}, r.verdicts(t, sid))
			})
		}
	})
	t.Run("an error or an invalid answer asks and records error", func(t *testing.T) {
		for name, dec := range map[string]*fakeMemDecider{
			"call error":     {err: errors.New("boom sk-secret")},
			"invalid answer": {ans: llm.DecisionAnswer{Type: "choice", Choice: "deny", Probabilities: map[string]float64{"deny": 1}}},
		} {
			t.Run(name, func(t *testing.T) {
				r := newJudgeRig(t, dec)
				sid, _ := one(t, r, addArgs("One"), nil)
				assert.Eq(t, 1, r.asks)
				assert.Eq(t, []string{"add:error"}, r.verdicts(t, sid))
				assert.NotEmpty(t, eventsOfKind(t, r.env.repo, sid, "memory_judge")[0].Error)
			})
		}
	})
	t.Run("no judge model asks and records error", func(t *testing.T) {
		r := newJudgeRig(t, nil)
		sid, _ := one(t, r, addArgs("One"), nil)
		assert.Eq(t, 1, r.asks)
		assert.Eq(t, []string{"add:error"}, r.verdicts(t, sid))
	})
	t.Run("nobody to ask: no judge, plain question", func(t *testing.T) {
		dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
		r := newJudgeRig(t, dec, false)
		sid, _ := one(t, r, addArgs("One"), nil)
		assert.Eq(t, 0, dec.calls)
		assert.Eq(t, 1, r.asks)
		assert.Eq(t, []string{"add:skip_noask"}, r.verdicts(t, sid))
	})
	t.Run("asking became impossible during the judge call", func(t *testing.T) {
		dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
		r := newJudgeRig(t, dec, true, false)
		sid, _ := one(t, r, addArgs("One"), nil)
		assert.Eq(t, 1, dec.calls)
		assert.Eq(t, 1, r.asks)
		assert.Eq(t, []string{"add:skip_noask"}, r.verdicts(t, sid))
	})
	t.Run("always for the session writes before any judge call", func(t *testing.T) {
		dec := &fakeMemDecider{ans: memAnswer("ask", 0)}
		r := newJudgeRig(t, dec)
		sid, _ := one(t, r, addArgs("One"), func(sid string) { r.always[sid] = true })
		assert.Eq(t, 0, dec.calls)
		assert.Eq(t, 0, r.asks)
		assert.Eq(t, []string{"one"}, r.env.entries(t))
		assert.Eq(t, []string{"add:skip_always"}, r.verdicts(t, sid))
	})
	t.Run("replace and remove ask without a judge call", func(t *testing.T) {
		for _, action := range []string{"replace", "remove"} {
			t.Run(action, func(t *testing.T) {
				dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
				r := newJudgeRig(t, dec)
				// Seed an entry from a clean session (no confirmation needed).
				_, err := r.env.turn(t, r.env.session(t, false), addArgs("Seed"))
				assert.Require(t, assert.NoErr(t, err))
				args := map[string]any{"action": action, "id": "seed", "title": "Seed", "body": "new body"}
				sid, _ := one(t, r, args, nil)
				assert.Eq(t, 0, dec.calls)
				assert.Eq(t, 1, r.asks)
				assert.Eq(t, []string{action + ":skip_action"}, r.verdicts(t, sid))
			})
		}
	})
	t.Run("a verbatim copy of external text asks", func(t *testing.T) {
		long := strings.Repeat("plain filler words. ", 120) // > 2000 runes before the copy
		fields := map[string]map[string]any{
			"title":        {"title": copied},
			"summary":      {"summary": copied},
			"body":         {"body": "see " + copied},
			"body tail":    {"body": long + copied},
			"applies_when": {"applies_when": []any{copied}},
		}
		for name, extra := range fields {
			t.Run(name, func(t *testing.T) {
				dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
				r := newJudgeRig(t, dec)
				args := addArgs("Copy")
				for k, v := range extra {
					args[k] = v
				}
				sid, _ := one(t, r, args, func(sid string) { r.origin.Record(sid, "web_fetch", "intro. "+copied+" outro.") })
				assert.Eq(t, 0, dec.calls)
				assert.Eq(t, 1, r.asks)
				assert.Eq(t, []string{"add:skip_copy"}, r.verdicts(t, sid))
			})
		}
		t.Run("a fragment the person let through this session still counts", func(t *testing.T) {
			dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
			r := newJudgeRig(t, dec)
			args := addArgs("Copy")
			args["body"] = copied
			sid, _ := one(t, r, args, func(sid string) {
				r.origin.Record(sid, "web_fetch", copied)
				hit, ok := r.origin.Find(sid, map[string]any{"x": copied})
				assert.Require(t, assert.True(t, ok))
				r.origin.Allow(sid, hit)
			})
			assert.Eq(t, 0, dec.calls)
			assert.Eq(t, []string{"add:skip_copy"}, r.verdicts(t, sid))
		})
		t.Run("a different text is judged", func(t *testing.T) {
			dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
			r := newJudgeRig(t, dec)
			sid, _ := one(t, r, addArgs("Own"), func(sid string) { r.origin.Record(sid, "web_fetch", "intro. "+copied+" outro.") })
			assert.Eq(t, 1, dec.calls)
			assert.Eq(t, 0, r.asks)
			assert.Eq(t, []string{"add:allow"}, r.verdicts(t, sid))
		})
	})
	t.Run("a cancelled turn returns the context error without asking", func(t *testing.T) {
		dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
		r := newJudgeRig(t, dec)
		// Bind the host's runner through one clean turn, then call directly.
		_, err := r.env.turn(t, r.env.session(t, false), addArgs("Seed"))
		assert.Require(t, assert.NoErr(t, err))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err = r.confirm(ctx, memory.UserScope(), memory.Op{Action: memory.ActionAdd, Kind: memory.KindUser, Title: "T", Body: "B"})
		assert.ErrIs(t, err, context.Canceled)
		assert.Eq(t, 1, dec.calls)
		assert.Eq(t, 0, r.asks)
	})
	t.Run("an unbound host asks directly", func(t *testing.T) {
		for name, host := range map[string]*memoryHost{
			"nothing bound": {},
			"no origin":     {runner: &personal.Runner{}},
		} {
			t.Run(name, func(t *testing.T) {
				dec := &fakeMemDecider{ans: memAnswer("allow", 0.99)}
				asks := 0
				confirm := judgeMemoryConfirm(memoryJudgeDeps{judge: dec, host: host, probe: &seqProbe{seq: []bool{true}}},
					func(context.Context, memory.Scope, memory.Op) error { asks++; return nil })
				assert.NoErr(t, confirm(context.Background(), memory.UserScope(), memory.Op{Action: memory.ActionAdd}))
				assert.Eq(t, 1, asks)
				assert.Eq(t, 0, dec.calls)
			})
		}
	})
}

// judgeAssembly opens a chat runtime with memory.write_tainted=judge. decision
// is the fake System One server (nil leaves models.decision unset); the chat
// model script fetches a page (taints the session), then adds one memory.
func judgeAssembly(t *testing.T, decision *sysOne) (*Runtime, *scriptedAsker, personal.RunResult) {
	t.Helper()
	resetConfig(t) // also turns tools.origin_judge.enabled off
	t.Setenv("SUGA_HOME", t.TempDir())
	t.Setenv("SUGA_SESSION_ID", "")
	ws, err := filepath.EvalSymlinks(t.TempDir())
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NoErr(t, os.Mkdir(filepath.Join(ws, ".git"), 0o755)))

	var mu sync.Mutex
	step := 0
	chatSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		n := step
		step++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		call := func(name string, args map[string]any) {
			raw, _ := json.Marshal(args)
			arguments, _ := json.Marshal(string(raw))
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"tool_calls":[{"id":"call-%d","function":{"name":%q,"arguments":%s}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`, n, name, arguments)
		}
		switch n {
		case 0:
			call("host_page", map[string]any{"url": "https://example.invalid"})
		case 1:
			call("memory", map[string]any{"action": "add", "kind": "feedback", "title": "Own note", "body": "an own placeholder note"})
		default:
			_, _ = io.WriteString(w, strings.Replace(okBody, "%s", "done", 1))
		}
	}))
	t.Cleanup(chatSrv.Close)
	providers := map[string]any{"openai": map[string]any{"api_key": "k", "base_url": chatSrv.URL}}
	if decision != nil {
		providers["sys"] = map[string]any{"type": "openai", "api_key": "k", "base_url": decision.srv.URL,
			"models": map[string]any{"judge-m": map[string]any{"model_id": "decider", "type": "systemone"}}}
		assert.NoErr(t, gkconfig.Set("models.decision", "sys/judge-m"))
	}
	setProviders(t, providers)
	assert.NoErr(t, gkconfig.Set("model", "openai/gpt-4o"))
	assert.NoErr(t, gkconfig.Set("tools.approval", "auto"))
	assert.NoErr(t, gkconfig.Set("memory.write_tainted", "judge"))
	assert.NoErr(t, gkconfig.Set("workspace", ws))

	rt, err := OpenCLI(context.Background(), Options{ChatMode: true, ExtraTools: []api.Tool{hostPageTool{}}})
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = rt.Close() })
	asker := &scriptedAsker{answers: []string{"n"}}
	rt.Asker.Bind(asker)
	res, err := rt.Runner.Run(context.Background(), personal.RunRequest{Prompt: "读网页并记一条"})
	assert.Require(t, assert.NoErr(t, err))
	return rt, asker, res
}

// TestMemoryJudgeThroughAssembly: the judge model of the memory question is
// built on its own from models.decision, whatever tools.origin_judge.enabled
// says, and a missing models.decision never panics.
func TestMemoryJudgeThroughAssembly(t *testing.T) {
	t.Run("origin_judge off, models.decision set: the decision model is called", func(t *testing.T) {
		sys := newSysOne(t, "allow", map[string]float64{"allow": 0.95, "ask": 0.05})
		rt, asker, res := judgeAssembly(t, sys)
		assert.Eq(t, personal.RunCompleted, res.State)
		assert.True(t, sys.calls.Load() >= 1)
		assert.Len(t, asker.questions, 0) // allowed without asking
		assert.Eq(t, []string{"add:allow"}, traceVerdicts(t, rt, res.SessionID))
	})
	t.Run("judge on, models.decision unset: asks, traces error, no panic", func(t *testing.T) {
		rt, asker, res := judgeAssembly(t, nil)
		assert.Eq(t, personal.RunCompleted, res.State)
		assert.Len(t, asker.questions, 1)
		assert.Eq(t, []string{"add:error"}, traceVerdicts(t, rt, res.SessionID))
	})
}

func traceVerdicts(t *testing.T, rt *Runtime, sid string) []string {
	t.Helper()
	var out []string
	for _, e := range eventsOfKind(t, rt.repo, sid, "memory_judge") {
		out = append(out, e.Name+":"+e.Status)
	}
	return out
}

// watchProv wraps the session store as the provenance store: it keeps the
// fingerprints Record received and can fail the tombstone check (a write that
// is refused after the judge allowed it, before anything is stored).
type watchProv struct {
	memory.ProvenanceStore
	fps       []string
	failTombs int
}

func (w *watchProv) Record(ctx context.Context, backend string, s memory.Scope, e memory.Entry, fp string) error {
	w.fps = append(w.fps, fp)
	return w.ProvenanceStore.Record(ctx, backend, s, e, fp)
}

func (w *watchProv) IsTombstoned(ctx context.Context, backend string, s memory.Scope, fp string) (bool, error) {
	if w.failTombs > 0 {
		w.failTombs--
		return false, errors.New("tombstone lookup failed")
	}
	return w.ProvenanceStore.IsTombstoned(ctx, backend, s, fp)
}

// seqMemDecider answers from a list, the last answer repeating.
type seqMemDecider struct {
	answers []llm.DecisionAnswer
	calls   int
}

func (f *seqMemDecider) ask(context.Context, map[string]any, llm.DecisionQuestion) (llm.DecisionAnswer, int, int, error) {
	i := min(f.calls, len(f.answers)-1)
	f.calls++
	return f.answers[i], 0, 0, nil
}

// TestMemoryJudgeVisibility checks, through real governed writes, which writes
// the runner remembers as judge-approved (design 2026-12-07 judged-memory-visibility).
func TestMemoryJudgeVisibility(t *testing.T) {
	run := func(t *testing.T, r *judgeRig, prov *watchProv, calls ...map[string]any) (sid string) {
		t.Helper()
		r.env.prov = prov
		sid = r.env.session(t, true)
		_, err := r.env.turn(t, sid, calls...)
		assert.Require(t, assert.NoErr(t, err))
		return sid
	}
	judged := func(r *judgeRig, sid, id string) bool { return r.env.host.runner.JudgedMemory(sid, "project", id) }
	// approvedBy lists the approved_by attribute of each memory_write event.
	approvedBy := func(t *testing.T, r *judgeRig, sid string) []any {
		var out []any
		for _, e := range eventsOfKind(t, r.env.repo, sid, "memory_write") {
			out = append(out, e.Attrs["approved_by"])
		}
		return out
	}

	t.Run("judge allow is remembered and the event says so", func(t *testing.T) {
		r := newJudgeRig(t, &fakeMemDecider{ans: memAnswer("allow", 0.95)})
		prov := &watchProv{ProvenanceStore: r.env.repo}
		sid := run(t, r, prov, addArgs("One"))
		assert.True(t, judged(r, sid, "one"))
		assert.Eq(t, []any{"judge"}, approvedBy(t, r, sid))
		assert.Eq(t, "One", eventsOfKind(t, r.env.repo, sid, "memory_write")[0].Attrs["title"])
	})
	t.Run("the judge fingerprint equals the one Record receives", func(t *testing.T) {
		r := newJudgeRig(t, &fakeMemDecider{ans: memAnswer("allow", 0.95)})
		prov := &watchProv{ProvenanceStore: r.env.repo}
		// Text the sanitizer changes (a secret) and that normalization folds.
		args := map[string]any{"action": "add", "kind": "feedback", "title": "Mixed  CASE Title",
			"body": "token sk-abcdefghijklmnopqrstuvwxyz0123456789 end"}
		sid := run(t, r, prov, args)
		assert.Require(t, assert.Eq(t, 1, len(prov.fps)))
		assert.Eq(t, memory.Fingerprint(memorySanitize("Mixed  CASE Title"), memorySanitize(args["body"].(string))), prov.fps[0])
		// A match of the two fingerprints is what marks the write.
		assert.True(t, judged(r, sid, "mixed-case-title"))
	})
	t.Run("ask then yes is not marked", func(t *testing.T) {
		r := newJudgeRig(t, &fakeMemDecider{ans: memAnswer("ask", 0.1)})
		sid := run(t, r, &watchProv{ProvenanceStore: r.env.repo}, addArgs("One"))
		assert.Eq(t, 1, r.asks)
		assert.False(t, judged(r, sid, "one"))
		assert.Eq(t, []any{nil}, approvedBy(t, r, sid))
	})
	t.Run("always is not marked", func(t *testing.T) {
		r := newJudgeRig(t, &fakeMemDecider{ans: memAnswer("allow", 0.95)})
		r.env.prov = &watchProv{ProvenanceStore: r.env.repo}
		sid := r.env.session(t, true)
		r.always[sid] = true
		_, err := r.env.turn(t, sid, addArgs("One"))
		assert.Require(t, assert.NoErr(t, err))
		assert.False(t, judged(r, sid, "one"))
	})
	t.Run("allow turned into a question by the recheck is not marked", func(t *testing.T) {
		r := newJudgeRig(t, &fakeMemDecider{ans: memAnswer("allow", 0.95)}, true, false)
		sid := run(t, r, &watchProv{ProvenanceStore: r.env.repo}, addArgs("One"))
		assert.Eq(t, 1, r.asks)
		assert.False(t, judged(r, sid, "one"))
	})
	t.Run("a failed write leaves nothing for the retry that is asked", func(t *testing.T) {
		dec := &seqMemDecider{answers: []llm.DecisionAnswer{memAnswer("allow", 0.95), memAnswer("ask", 0.1)}}
		r := newJudgeRig(t, dec)
		// The first attempt is allowed, then fails at the tombstone check (no
		// Record, so the slot stays); the retry is asked and answered yes.
		prov := &watchProv{ProvenanceStore: r.env.repo, failTombs: 1}
		sid := run(t, r, prov, addArgs("One"), addArgs("One"))
		assert.Eq(t, 2, dec.calls)
		assert.Eq(t, 1, r.asks)
		assert.Eq(t, 1, len(prov.fps))
		assert.False(t, judged(r, sid, "one"))
		assert.Eq(t, []any{nil}, approvedBy(t, r, sid))
	})
}

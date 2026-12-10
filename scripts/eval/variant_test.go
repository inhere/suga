package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/gookit/goutil/x/assert"
)

func TestParseEnvFile(t *testing.T) {
	t.Run("valid lines, comments and blanks skipped", func(t *testing.T) {
		env, err := parseEnvFile("v", []byte("# comment\n\nCASEVAR=hello world\nOTHER=1\n"))
		assert.NoErr(t, err)
		assert.Eq(t, map[string]string{"CASEVAR": "hello world", "OTHER": "1"}, env)
	})
	t.Run("line without = is rejected", func(t *testing.T) {
		_, err := parseEnvFile("v", []byte("BROKEN\n"))
		assert.Err(t, err)
	})
	t.Run("isolation variables are rejected", func(t *testing.T) {
		for _, k := range []string{"SUGA_HOME", "HOME", "USERPROFILE", "suga_config"} {
			_, err := parseEnvFile("v", []byte(k+"=x\n"))
			assert.Err(t, err)
		}
	})
}

func TestMergeConfig(t *testing.T) {
	base := map[string]any{
		"model":   "fake/m1",
		"context": map[string]any{"fold_at": 0.5, "keep": true},
	}
	top := map[string]any{
		"context": map[string]any{"fold_at": 0, "new": 1},
		"tools":   map[string]any{"allow_write": true},
	}
	mergeConfig(base, top)
	assert.Eq(t, "fake/m1", base["model"])                       // non-map base keys survive
	assert.Eq(t, true, base["context"].(map[string]any)["keep"]) // sibling keys survive
	assert.Eq(t, 0, base["context"].(map[string]any)["fold_at"])
	assert.Eq(t, 1, base["context"].(map[string]any)["new"])
	assert.Eq(t, true, base["tools"].(map[string]any)["allow_write"])
}

func TestLoadVariant(t *testing.T) {
	t.Run("full variant dir", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "fold-off")
		assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "workspace"), 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("context:\n  fold_at: 0\n"), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "env"), []byte("CASEVAR=1\n"), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "workspace", "a.txt"), []byte("hi"), 0o644))

		v, err := loadVariant(dir)
		assert.NoErr(t, err)
		assert.Eq(t, "fold-off", v.Name)
		assert.Eq(t, "0", fmt.Sprint(v.Config["context"].(map[string]any)["fold_at"]))
		assert.Eq(t, "1", v.Env["CASEVAR"])
		assert.NotEmpty(t, v.WorkDir)
	})
	t.Run("empty dir gets no config, env or workspace", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "plain")
		assert.NoErr(t, os.MkdirAll(dir, 0o755))
		v, err := loadVariant(dir)
		assert.NoErr(t, err)
		assert.Eq(t, "plain", v.Name)
		assert.Nil(t, v.Config)
		assert.Nil(t, v.Env)
		assert.Eq(t, "", v.WorkDir)
	})
	t.Run("missing dir and dir with bad config fail", func(t *testing.T) {
		_, err := loadVariant(filepath.Join(t.TempDir(), "nope"))
		assert.Err(t, err)
		bad := filepath.Join(t.TempDir(), "bad")
		assert.NoErr(t, os.MkdirAll(bad, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(bad, "config.yaml"), []byte("{not yaml"), 0o644))
		_, err = loadVariant(bad)
		assert.Err(t, err)
	})
	t.Run("workspace file below a subdirectory", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "wsv")
		assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "workspace", ".agents", "skills"), 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "workspace", ".agents", "skills", "s.md"), []byte("skill"), 0o644))
		v, err := loadVariant(dir)
		assert.NoErr(t, err)
		assert.NotEmpty(t, v.WorkDir)
	})
}

func TestWithVariantEnv(t *testing.T) {
	assert.Eq(t, []string{"A=1"}, withVariantEnv([]string{"A=1"}, nil))
	v := &Variant{Env: map[string]string{"B": "2"}}
	assert.Eq(t, []string{"A=1", "B=2"}, withVariantEnv([]string{"A=1"}, v))
}

func TestApplyVariantConfigOverlay(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	assert.NoErr(t, os.MkdirAll(home, 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(home, "config.yaml"), []byte("model: fake/m1\nmemory:\n  user:\n    backend: files\n"), 0o600))
	v, err := loadVariant(func() string {
		d := filepath.Join(t.TempDir(), "v")
		assert.NoErr(t, os.MkdirAll(d, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(d, "config.yaml"), []byte("model: fake/m2\ncontext:\n  fold_at: 0\n"), 0o644))
		return d
	}())
	assert.NoErr(t, err)
	assert.NoErr(t, applyVariantConfig(home, v))

	var got struct {
		Model   string `yaml:"model"`
		Context struct {
			FoldAt float64 `yaml:"fold_at"`
		} `yaml:"context"`
		Memory map[string]any `yaml:"memory"`
	}
	raw, err := os.ReadFile(filepath.Join(home, "config.yaml"))
	assert.NoErr(t, err)
	assert.NoErr(t, yaml.Unmarshal(raw, &got))
	assert.Eq(t, "fake/m2", got.Model) // variant wins
	assert.Eq(t, 0.0, got.Context.FoldAt)
	assert.Eq(t, "files", got.Memory["user"].(map[string]any)["backend"]) // base leaf kept
}

func TestApplyVariantWorkspace(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "v", "workspace")
	assert.NoErr(t, os.MkdirAll(filepath.Join(src, "sub"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(src, "AGENTS.md"), []byte("variant rules"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(src, "sub", "b.txt"), []byte("b"), 0o644))
	ws := filepath.Join(root, "ws")
	assert.NoErr(t, os.MkdirAll(ws, 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("task rules"), 0o644))

	assert.NoErr(t, applyVariantWorkspace(ws, nil)) // no variant: no change
	b, err := os.ReadFile(filepath.Join(ws, "AGENTS.md"))
	assert.NoErr(t, err)
	assert.Eq(t, "task rules", string(b))

	v := &Variant{WorkDir: src}
	assert.NoErr(t, applyVariantWorkspace(ws, v))
	b, err = os.ReadFile(filepath.Join(ws, "AGENTS.md"))
	assert.NoErr(t, err)
	assert.Eq(t, "variant rules", string(b)) // same-named file overwritten
	_, err = os.Stat(filepath.Join(ws, "sub", "b.txt"))
	assert.NoErr(t, err)
}

// evalStub builds a stand-in suga binary for the variant e2e test: `run`
// answers with a stream-json result line carrying its CASEVAR env value (so
// the test sees the variant env), `inspect stats|trace` reply minimal JSON.
func evalStub(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "stub")
	assert.NoErr(t, os.MkdirAll(src, 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(src, "main.go"), []byte(`package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func main() {
	// EVAL_STUB_DIR switches on the trace stand-in of the sub-agent metrics
	// test: every "run" bumps a counter file of its session (--session-id), and
	// "inspect trace <sid> --json" prints the JSONL of that session from the
	// directory: <dir>/parent.jsonl for the eval's own session ("eval-..."),
	// <dir>/<sid>.jsonl for any other (a child), where the parent's events carry
	// turn_id t1, t2, ... and only those of the first n turns (n = runs so far)
	// are printed, as the trace of a session that has run n times would be.
	if dir := os.Getenv("EVAL_STUB_DIR"); dir != "" && len(os.Args) > 2 {
		if os.Args[1] == "run" {
			for i, a := range os.Args {
				if a == "--session-id" && i+1 < len(os.Args) {
					cf := filepath.Join(dir, "count-"+os.Args[i+1])
					n := 0
					if b, err := os.ReadFile(cf); err == nil {
						n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
					}
					os.WriteFile(cf, []byte(strconv.Itoa(n+1)), 0o644)
				}
			}
		}
		if os.Args[1] == "inspect" && os.Args[2] == "trace" && len(os.Args) > 4 && os.Args[4] == "--json" {
			sid, file, limit := os.Args[3], os.Args[3]+".jsonl", 1<<30
			if strings.HasPrefix(sid, "eval-") {
				file = "parent.jsonl"
				b, _ := os.ReadFile(filepath.Join(dir, "count-"+sid))
				limit, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			}
			f, err := os.Open(filepath.Join(dir, file))
			if err != nil {
				os.Exit(1)
			}
			re := regexp.MustCompile("\"turn_id\":\"t(\\d+)\"")
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				if m := re.FindStringSubmatch(sc.Text()); m != nil {
					if n, _ := strconv.Atoi(m[1]); n > limit {
						continue
					}
				}
				fmt.Println(sc.Text())
			}
			return
		}
	}
	if len(os.Args) > 2 && os.Args[1] == "run" {
		// EVAL_STUB_RUN_SLEEP_MS makes a run last, so the budget watcher can end it.
		if ms, _ := strconv.Atoi(os.Getenv("EVAL_STUB_RUN_SLEEP_MS")); ms > 0 {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		fmt.Printf("{\"type\":\"result\",\"result\":\"run ok CASEVAR=%s\"}\n", os.Getenv("CASEVAR"))
		return
	}
	// decide: the blind-judge stand-in. EVAL_STUB_DECIDE_HELP_FAIL makes
	// "decide --help" exit 1; with --json it reads the material from stdin,
	// appends the arguments and material to EVAL_STUB_DECIDE_LOG (if set) and
	// answers per EVAL_STUB_DECIDE: "" = ok (choice EVAL_STUB_CHOICE, default
	// c1), "exit1"/"exit2" = failure line + exit code, "badjson", "range" (choice
	// c9), "sleep" (EVAL_STUB_SLEEP_MS, then ok).
	if len(os.Args) > 2 && os.Args[1] == "decide" {
		if os.Args[2] == "--help" {
			if os.Getenv("EVAL_STUB_DECIDE_HELP_FAIL") != "" {
				os.Exit(1)
			}
			return
		}
		in, _ := io.ReadAll(os.Stdin)
		if p := os.Getenv("EVAL_STUB_DECIDE_LOG"); p != "" {
			if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				fmt.Fprintf(f, "%q\n%s\n", os.Args[2:], in)
				f.Close()
			}
		}
		choice := os.Getenv("EVAL_STUB_CHOICE")
		if choice == "" {
			choice = "c1"
		}
		switch os.Getenv("EVAL_STUB_DECIDE") {
		case "exit1", "exit2":
			code := 1
			if os.Getenv("EVAL_STUB_DECIDE") == "exit2" {
				code = 2
			}
			fmt.Printf(`+"`"+`{"error":"stub failed","code":%d,"api":"chat","fallback":"stub reason","ms":3}`+"`"+`+"\n", code)
			os.Exit(code)
		case "badjson":
			fmt.Println("not json")
			return
		case "range":
			choice = "c9"
		case "sleep":
			ms, _ := strconv.Atoi(os.Getenv("EVAL_STUB_SLEEP_MS"))
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		fmt.Printf(`+"`"+`{"choice":"%s","decided_by":"model","probs":{"c1":0.6,"c2":0.4},"api":"decision","fallback":"","ms":7,"in_tokens":11,"out_tokens":2}`+"`"+`+"\n", choice)
		return
	}
	if len(os.Args) > 0 && os.Args[1] == "inspect" {
		if len(os.Args) > 2 && os.Args[2] == "stats" {
			fmt.Println(`+"`"+`{"models":[{"calls":1,"input_tokens":10,"output_tokens":5}],"tools":[]}`+"`"+`)
		} else {
			fmt.Println("[]")
		}
	}
}
`), 0o644))
	out := filepath.Join(t.TempDir(), "stub-suga.exe") // .exe (also valid on Linux)
	bo, err := exec.Command("go", "build", "-o", out, filepath.Join(src, "main.go")).CombinedOutput()
	if err != nil {
		t.Fatal("build stub:", err, string(bo))
	}
	return out
}

// TestVariantEndToEnd runs two variants through runTaskSet (the real loop of
// scripts/eval) against a stub suga binary: the config overlay lands in each
// variant's temp SUGA_HOME, the workspace files are copied, the variant env
// reaches the agent, results.jsonl carries variant and compare.md is written.
func TestVariantEndToEnd(t *testing.T) {
	stub := evalStub(t)
	base := t.TempDir()

	// Two variants: fold-off (fold_at 0) and fold-on (0.5), each with its own
	// env value and workspace file.
	for i, name := range []string{"fold-off", "fold-on"} {
		dir := filepath.Join(base, "variants", name)
		assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "workspace"), 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "config.yaml"), fmt.Appendf(nil, "context:\n  fold_at: %d\n", i), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "env"), fmt.Appendf(nil, "CASEVAR=v%denv\n", i+1), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "workspace", "extra.txt"), fmt.Appendf(nil, "mark-%s\n", name), 0o644))
	}

	taskDir := filepath.Join(base, "tasks", "vare2e")
	assert.NoErr(t, os.MkdirAll(filepath.Join(taskDir, "fixture"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(taskDir, "fixture", "go.mod"), []byte("module evalfixture/vare2e\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(taskDir, "task.yaml"), []byte("name: vare2e\nprompt: hi\nchecks:\n  - {type: answer_contains, text: \"run ok\"}\n"), 0o644))

	out := filepath.Join(base, "out")
	assert.NoErr(t, os.MkdirAll(out, 0o755))
	variants, err := loadVariants([]string{
		filepath.Join(base, "variants", "fold-off"),
		filepath.Join(base, "variants", "fold-on"),
	})
	assert.NoErr(t, err)
	assert.Eq(t, 2, len(variants))

	tasks, err := loadTasks(filepath.Join(base, "tasks"), "*")
	assert.NoErr(t, err)
	assert.Eq(t, 1, len(tasks))

	jf, err := os.Create(filepath.Join(out, "results.jsonl"))
	assert.NoErr(t, err)
	defer jf.Close()
	o := &options{bin: stub, agent: "suga", out: out, timeout: time.Minute, tasksDir: filepath.Join(base, "tasks"), repeat: 1}
	assert.NoErr(t, runTaskSet(o, stub, "20260101-000000", tasks, variants, jf))

	for i, name := range []string{"fold-off", "fold-on"} {
		root := filepath.Join(out, name, "vare2e")
		t.Run("variant "+name, func(t *testing.T) {
			// Config overlay landed in the temp SUGA_HOME config.
			raw, err := os.ReadFile(filepath.Join(root, "home", "config.yaml"))
			assert.NoErr(t, err)
			assert.True(t, strings.Contains(string(raw), fmt.Sprintf("fold_at: %d", i)))
			// Workspace file copied in.
			wraw, err := os.ReadFile(filepath.Join(root, "ws", "extra.txt"))
			assert.NoErr(t, err)
			assert.Eq(t, fmt.Sprintf("mark-%s\n", name), string(wraw))
		})
	}

	// results.jsonl: one line per variant with the variant field, the stub's
	// answer carries the per-variant CASEVAR value.
	fr, err := os.ReadFile(filepath.Join(out, "results.jsonl"))
	assert.NoErr(t, err)
	lines := strings.Split(strings.TrimSpace(string(fr)), "\n")
	assert.Eq(t, 2, len(lines))
	var res []Result
	for _, l := range lines {
		var r Result
		assert.NoErr(t, json.Unmarshal([]byte(l), &r))
		res = append(res, r)
	}
	assert.Eq(t, "fold-off", res[0].Variant)
	assert.Eq(t, "fold-on", res[1].Variant)
	for i, res1 := range res {
		t.Logf("e2e debug %d: answer=%q error=%q", i, res1.Answer, res1.Error)
	}
	assert.True(t, strings.Contains(res[0].Answer, "CASEVAR=v1env"), res[0].Answer)
	assert.True(t, strings.Contains(res[1].Answer, "CASEVAR=v2env"), res[1].Answer)
	assert.True(t, res[0].Passed)
	assert.True(t, res[1].Passed)

	// compare.md exists and lists both variants and the task.
	cmp, err := os.ReadFile(filepath.Join(out, "compare.md"))
	assert.NoErr(t, err)
	cs := string(cmp)
	assert.True(t, strings.Contains(cs, "fold-off"))
	assert.True(t, strings.Contains(cs, "fold-on"))
	assert.True(t, strings.Contains(cs, "vare2e"))

	// Without any trace of its own the stub gives no sub-agent fields: the
	// rows and compare.md above carry none of them.
	assert.False(t, strings.Contains(string(fr), "parent_calls"), string(fr))
	assert.False(t, strings.Contains(cs, "agent_calls"), cs)

	t.Run("sub-agent metrics through run()", func(t *testing.T) {
		tr := t.TempDir() // the stub's trace directory (EVAL_STUB_DIR)
		ev := func(lines ...string) string { return strings.Join(lines, "\n") + "\n" }
		assert.NoErr(t, os.WriteFile(filepath.Join(tr, "parent.jsonl"), []byte(ev(
			mdl("t1", 1000, 600, "ok", ""),
			bgAgent("t1", "t1"), // background dispatch: the session is on the task event
			taskEv("t1", "sg_child1"),
			tool("t1", "file_read", "pkg/a/x.go", ""), // overlaps the child's read
			tool("t1", "file_grep", "", ""),           // no path: workspace root
			tool("t1", "file_read", "docs/y.md", ""),  // untouched by the child
			mdl("t1", 1500, 1000, "ok", ""),
			mdl("t2", 2000, 0, "ok", ""),
			mdl("t2", 300, 0, "ok", "compact"),
			tool("t2", "file_read", "pkg/a/x.go", ""), // another turn: not a re-read
			bgAgent("t2", "t1"),                       // the task name restarts at t1 in run 2
			taskEv("t1", "sg_child2"),
			tool("t2", "file_read", "docs/y.md", ""), // overlaps sg_child2's read
			mdl("t2", 2500, 0, "ok", ""),
		)), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(tr, "sg_child1.jsonl"), []byte(ev(
			mdl("c1", 700, 0, "ok", ""),
			tool("c1", "file_read", "pkg/a", ""),
			mdl("c1", 700, 0, "ok", ""),
		)), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(tr, "sg_child2.jsonl"), []byte(ev(
			mdl("c2", 500, 0, "ok", ""),
			tool("c2", "file_read", "docs", ""),
		)), 0o644))

		vdir := filepath.Join(t.TempDir(), "subv")
		assert.NoErr(t, os.MkdirAll(vdir, 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(vdir, "env"), []byte("EVAL_STUB_DIR="+tr+"\n"), 0o644))
		cfg := t.TempDir()
		assert.NoErr(t, os.WriteFile(filepath.Join(cfg, "config.yaml"), []byte("model: fake/m1\n"), 0o644))
		tdir := filepath.Join(t.TempDir(), "tasks", "twoturn")
		assert.NoErr(t, os.MkdirAll(filepath.Join(tdir, "fixture"), 0o755))
		assert.NoErr(t, os.WriteFile(filepath.Join(tdir, "fixture", "go.mod"), []byte("module evalfixture/twoturn\n"), 0o644))
		assert.NoErr(t, os.WriteFile(filepath.Join(tdir, "task.yaml"), []byte("name: twoturn\nprompts: [one, two]\n"), 0o644))
		out := filepath.Join(t.TempDir(), "out")

		assert.NoErr(t, run([]string{"--bin", stub, "--config-from", cfg, "--tasks-dir", filepath.Dir(tdir),
			"--task", "twoturn", "--variant", vdir, "--out", out}))

		raw, err := os.ReadFile(filepath.Join(out, "results.jsonl"))
		assert.NoErr(t, err)
		var r Result
		assert.NoErr(t, json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &r))
		m := r.SubagentMetrics
		assert.NotNil(t, m, string(raw))
		// The stub prints only the first n turns after the n-th run, so the
		// split gives each turn its own events.
		assert.Eq(t, 2, len(m.TurnContext))
		assert.Eq(t, int64(1500), *m.TurnContext[0])
		assert.Eq(t, int64(2500), *m.TurnContext[1])
		assert.Eq(t, []int64{2500, 4800}, m.TurnParentPrompt)
		assert.Eq(t, []bool{false, true}, m.TurnHasCompact)
		assert.Eq(t, 5, m.ParentCalls)
		assert.Eq(t, int64(7300), m.ParentPromptTokens)
		assert.Eq(t, int64(300), m.ParentCompactTokens)
		assert.Eq(t, 2, m.AgentCalls)
		assert.Eq(t, 3, m.ChildCalls)
		assert.Eq(t, int64(1900), m.ChildPromptTokens)
		assert.Eq(t, 5, m.ParentReadCalls)
		assert.Eq(t, 3, m.PostAgentReads)
		assert.Eq(t, 1, m.PostAgentReadsRootless)
		assert.Eq(t, int64(10-7300-1900), m.UsageGap) // the stub's stats report 10 prompt tokens
		assert.True(t, strings.Contains(string(raw), `"parent_prompt_tokens":7300`), string(raw))

		md, err := os.ReadFile(filepath.Join(out, "compare.md"))
		assert.NoErr(t, err)
		assert.True(t, strings.Contains(string(md), "| 后续回合父提示量 | 末回合上下文 | 总提示量 | cost_usd | agent_calls | post_agent_reads | 子会话占比% |"), string(md))
		assert.True(t, strings.Contains(string(md), "| 4800 (4800-4800) | 2500 (2500-2500) | 10 (10-10) | 0.0000 (0.0000-0.0000) | 2 (2-2) | 3 (3-3) | 20.7 (20.7-20.7) |"), string(md))
	})
}

// TestVariantNoVariantUnchanged: without --variant the output structure is
// exactly the old one (<out>/<task>/, no variant field, no compare.md).
func TestVariantNoVariantUnchanged(t *testing.T) {
	stub := evalStub(t)
	base := t.TempDir()
	taskDir := filepath.Join(base, "tasks", "plain")
	assert.NoErr(t, os.MkdirAll(filepath.Join(taskDir, "fixture"), 0o755))
	assert.NoErr(t, os.WriteFile(filepath.Join(taskDir, "fixture", "go.mod"), []byte("module evalfixture/plain\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(taskDir, "task.yaml"), []byte("name: plain\nprompt: hi\n"), 0o644))

	out := filepath.Join(base, "out")
	assert.NoErr(t, os.MkdirAll(out, 0o755))
	tasks, err := loadTasks(filepath.Join(base, "tasks"), "*")
	assert.NoErr(t, err)
	jf, err := os.Create(filepath.Join(out, "results.jsonl"))
	assert.NoErr(t, err)
	defer jf.Close()
	o := &options{bin: stub, agent: "suga", out: out, timeout: time.Minute, tasksDir: filepath.Join(base, "tasks"), repeat: 1}
	assert.NoErr(t, runTaskSet(o, stub, "20260101-000000", tasks, nil, jf))

	// Still directly under out/, no compare.md, no variant field.
	if _, err := os.Stat(filepath.Join(out, "plain", "ws")); err != nil {
		t.Fatal("expected <out>/plain/ws:", err)
	}
	if _, err := os.Stat(filepath.Join(out, "compare.md")); err == nil {
		t.Fatal("compare.md must not be written without --variant")
	}
	fr, err := os.ReadFile(filepath.Join(out, "results.jsonl"))
	assert.NoErr(t, err)
	assert.True(t, !strings.Contains(string(fr), "variant"), string(fr))
}

func TestWriteCompareMarksDifferences(t *testing.T) {
	rs := []Result{
		{Task: "a", Variant: "v1", Passed: true, Calls: 5, InputTokens: 100, DurationMs: 8000, CacheHit: 0.2},
		{Task: "a", Variant: "v2", Error: "run: context deadline exceeded", Calls: 3, InputTokens: 50, DurationMs: 1000},
	}
	out := t.TempDir()
	assert.NoErr(t, writeCompare(out, []*Variant{{Name: "v1"}, {Name: "v2"}}, rs, nil))
	raw, err := os.ReadFile(filepath.Join(out, "compare.md"))
	assert.NoErr(t, err)
	s := string(raw)
	assert.True(t, strings.Contains(s, "TIMEOUT"))
	assert.True(t, strings.Contains(s, "**是**")) // statuses differ
	assert.True(t, strings.Contains(s, "1/1"))   // variant 总览通过数
}

// compareGoldenResults is the fixed input of the compare.md golden test.
func compareGoldenResults() []Result {
	return []Result{
		{Task: "task-a", Variant: "v1", Passed: true, Calls: 5, InputTokens: 100, CacheRead: 50, CacheHit: 0.33, DurationMs: 8000, TurnMs: 7000, CompactionMs: 500, ProviderFaultMs: 100, Web: "off"},
		{Task: "task-a", Variant: "v2", Passed: true, Calls: 4, InputTokens: 80, CacheRead: 60, CacheHit: 0.43, DurationMs: 6000, TurnMs: 5500, Web: "off"},
		{Task: "task-b", Variant: "v1", Passed: true, Calls: 3, InputTokens: 60, DurationMs: 4000, TurnMs: 4000, Web: "off"},
		{Task: "task-b", Variant: "v2", Error: "run: context deadline exceeded", Calls: 2, InputTokens: 30, DurationMs: 1000, TurnMs: 1000, Web: "off"},
	}
}

// TestWriteCompareGolden pins the compare.md of a run without --judge byte
// for byte: the blind-judge columns must not change it.
func TestWriteCompareGolden(t *testing.T) {
	out := t.TempDir()
	assert.NoErr(t, writeCompare(out, []*Variant{{Name: "v1"}, {Name: "v2"}}, compareGoldenResults(), nil))
	got, err := os.ReadFile(filepath.Join(out, "compare.md"))
	assert.NoErr(t, err)
	want, err := os.ReadFile(filepath.Join("testdata", "compare-golden.md"))
	assert.NoErr(t, err)
	assert.Eq(t, string(want), string(got))
}

// TestWriteCompareJudgeColumn: a judge summary adds the win-rate column (null
// groups are not in the denominator) and the api distribution line; the rest
// of the file is the golden compare.md.
func TestWriteCompareJudgeColumn(t *testing.T) {
	s := func(v string) *string { return &v }
	sum := summarizeJudge([]judgeRow{
		{Winner: s("v1"), API: s("decision")},
		{Winner: s("v2"), API: s("chat")},
		{Winner: s("v1"), API: s("decision")},
		{Winner: nil}, // failed group
	})
	out := t.TempDir()
	assert.NoErr(t, writeCompare(out, []*Variant{{Name: "v1"}, {Name: "v2"}}, compareGoldenResults(), sum))
	raw, err := os.ReadFile(filepath.Join(out, "compare.md"))
	assert.NoErr(t, err)
	got := string(raw)
	assert.True(t, strings.Contains(got, "| WEB | 盲评胜率 |"), got)
	assert.True(t, strings.Contains(got, "| off | 2 / 3 |"), got) // v1: 2 wins of 3 valid groups
	assert.True(t, strings.Contains(got, "| off | 1 / 3 |"), got) // v2
	assert.True(t, strings.Contains(got, "评审 api 分布：decision 2 · chat 1 · null 1"), got)
	assert.True(t, strings.Contains(got, "## 逐任务对比"))
}

// TestVariantAgentFile covers the `agent` file of a variant dir: one
// definition name, blank lines and #-comments skipped, anything else rejected.
func TestVariantAgentFile(t *testing.T) {
	load := func(t *testing.T, content *string) (*Variant, error) {
		t.Helper()
		dir := t.TempDir()
		if content != nil {
			assert.NoErr(t, os.WriteFile(filepath.Join(dir, "agent"), []byte(*content), 0o644))
		}
		return loadVariant(dir)
	}
	str := func(s string) *string { return &s }

	t.Run("no agent file", func(t *testing.T) {
		v, err := load(t, nil)
		assert.NoErr(t, err)
		assert.Eq(t, "", v.Agent)
		assert.Eq(t, "", variantAgent(v))
		assert.Eq(t, "", variantAgent(nil))
	})
	t.Run("one name", func(t *testing.T) {
		v, err := load(t, str("supervisor\n"))
		assert.NoErr(t, err)
		assert.Eq(t, "supervisor", v.Agent)
	})
	t.Run("blank lines, comments and CRLF", func(t *testing.T) {
		v, err := load(t, str("# the definition\r\n\r\n  supervisor  \r\n\n"))
		assert.NoErr(t, err)
		assert.Eq(t, "supervisor", v.Agent)
	})
	t.Run("empty file is an error", func(t *testing.T) {
		_, err := load(t, str("\n  \n# only a comment\n"))
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "no definition name")
	})
	t.Run("two names are an error", func(t *testing.T) {
		_, err := load(t, str("supervisor\nexplore\n"))
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "more than one")
	})
	t.Run("invalid names are an error", func(t *testing.T) {
		for _, bad := range []string{"Supervisor", "super visor", "../x", strings.Repeat("a", 33), "a.md"} {
			_, err := load(t, str(bad+"\n"))
			assert.Err(t, err, bad)
			assert.StrContains(t, err.Error(), "invalid definition name")
		}
	})
	t.Run("shipped supervisor-eval groups", func(t *testing.T) {
		on, err := loadVariant(filepath.Join("variants", "supervisor-eval", "on"))
		assert.NoErr(t, err)
		assert.Eq(t, "on", on.Name)
		assert.Eq(t, "", on.Agent)
		sup, err := loadVariant(filepath.Join("variants", "supervisor-eval", "supervisor"))
		assert.NoErr(t, err)
		assert.Eq(t, "supervisor", sup.Agent)
		// Both groups run their sub-agents on the same cheap model (plan 0.3), so
		// the only difference between them is the agent definition.
		assert.Eq(t, on.Config, sup.Config)
		assert.Eq(t, map[string]any{"model": "command-code/deepseek-v4.1-flash"}, sup.Config["agents"])
	})
}

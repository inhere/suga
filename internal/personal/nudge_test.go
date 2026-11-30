package personal

import (
	"fmt"
	"github.com/inhere/suga/pkg/agentcore"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// call builds one tool call as the turn's events report it.
func call(name string, ok bool, targets ...string) NudgeToolCall {
	return NudgeToolCall{Name: name, OK: ok, Targets: targets}
}

// shellCall builds one command-carrying check call as the turn's events report
// it (the command lives in the event's attrs).
func shellCall(ok bool, command string) NudgeToolCall {
	return NudgeToolCall{Name: defaultCheckTool, OK: ok, Command: command}
}

// builtinTestRules are the built-in rules for the tests below.
func builtinTestRules() []NudgeRule { return compileBuiltinRules() }

// ruleNames returns the rule names of the loaded rules, in order.
func ruleNames(rules []NudgeRule) []string {
	out := make([]string, 0, len(rules))
	for _, rule := range rules {
		out = append(out, rule.Name)
	}
	return out
}

// rules returns the rule names of the findings in order.
func rules(findings []NudgeFinding) []string {
	out := make([]string, 0, len(findings))
	for _, finding := range findings {
		out = append(out, finding.Rule)
	}
	return out
}

func TestCheckNudgeUnverified(t *testing.T) {
	tests := []struct {
		name  string
		calls []NudgeToolCall
		plan  *native.Plan
		want  string // evidence part that must appear; "" = no unverified-write
	}{
		{
			name:  "a write followed by a command is verified",
			calls: []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "go test ./...")},
			want:  "",
		},
		{
			name:  "a command outside check_command is not a check",
			calls: []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "ls")},
			want:  "最后修改 a.go 之后没有运行测试/构建等检查命令",
		},
		{
			name:  "a command inside check_command is a check",
			calls: []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "make check")},
			want:  "",
		},
		{
			name:  "a write without a following command is unverified",
			calls: []NudgeToolCall{call("file_write", true, "a.go"), call("file_read", true)},
			want:  "最后修改 a.go 之后没有运行测试/构建等检查命令",
		},
		{
			name:  "the command has to follow the last write",
			calls: []NudgeToolCall{call("file_write", true, "a.go"), shellCall(true, "go vet ./..."), call("file_remove", true, "b.go")},
			want:  "b.go",
		},
		{
			name:  "a failed command still counts as run",
			calls: []NudgeToolCall{call("file_write", true, "a.go"), shellCall(false, "go test ./...")},
			want:  "",
		},
		{
			name:  "a failed write is not a change",
			calls: []NudgeToolCall{call("file_write", false, "a.go")},
			want:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := CheckNudge(builtinTestRules(), tt.calls, nil, "summary", true)
			if tt.want == "" {
				assert.NotContains(t, rules(findings), NudgeRuleUnverifiedWrite)
				return
			}
			assert.Require(t, assert.Contains(t, rules(findings), NudgeRuleUnverifiedWrite))
			assert.StrContains(t, findings[0].Evidence, tt.want)
		})
	}
	t.Run("an empty check_command accepts every command", func(t *testing.T) {
		rule := NudgeRule{Name: "w", Kind: NudgeKindUnverifiedWrite} // no check_command
		findings := CheckNudge([]NudgeRule{rule}, []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "echo hi")}, nil, "", true)
		assert.Len(t, findings, 0)
	})
	t.Run("a custom check_command matches what it names", func(t *testing.T) {
		rule := NudgeRule{Name: "w", Kind: NudgeKindUnverifiedWrite, CheckCommand: "^test "}
		rule.compile()
		findings := CheckNudge([]NudgeRule{rule}, []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "test ./...")}, nil, "", true)
		assert.Len(t, findings, 0)
	})
	t.Run("custom write/check tools are honored", func(t *testing.T) {
		rule := NudgeRule{Name: "w", Kind: NudgeKindUnverifiedWrite,
			WriteTools: []string{"file_write"}, CheckTools: []string{"agent"}}
		rule.compile()
		findings := CheckNudge([]NudgeRule{rule}, []NudgeToolCall{call("file_edit", true, "a.go")}, nil, "", true)
		assert.Len(t, findings, 0)
		findings = CheckNudge([]NudgeRule{rule}, []NudgeToolCall{call("file_write", true, "b.go")}, nil, "", true)
		assert.Require(t, assert.Len(t, findings, 1))
		assert.StrContains(t, findings[0].Evidence, "最后修改 b.go")
	})
	t.Run("open plan steps are their own rule", func(t *testing.T) {
		plan := &native.Plan{Steps: []native.PlanStep{{Step: "write the code", Status: native.PlanPending}, {Step: "run tests", Status: native.PlanInProgress}, {Step: "done", Status: native.PlanCompleted}}}
		findings := CheckNudge(builtinTestRules(), nil, plan, "", true)
		assert.Require(t, assert.Len(t, findings, 1))
		assert.Eq(t, NudgeRulePlanOpen, findings[0].Rule)
		assert.Eq(t, NudgeKindPlanOpen, findings[0].Kind)
		assert.StrContains(t, findings[0].Evidence, "计划还有 2 项未完成：write the code；run tests")
	})
	t.Run("a completed plan is done", func(t *testing.T) {
		plan := &native.Plan{Steps: []native.PlanStep{{Step: "write the code", Status: native.PlanCompleted}}}
		assert.Len(t, CheckNudge(builtinTestRules(), nil, plan, "", true), 0)
	})
	t.Run("both kinds make two findings in rule order", func(t *testing.T) {
		plan := &native.Plan{Steps: []native.PlanStep{{Step: "run tests", Status: native.PlanPending}}}
		findings := CheckNudge(builtinTestRules(), []NudgeToolCall{call("file_edit", true, "a.go")}, plan, "", true)
		assert.Require(t, assert.Len(t, findings, 2))
		assert.Eq(t, NudgeRuleUnverifiedWrite, findings[0].Rule)
		assert.Eq(t, NudgeKindUnverifiedWrite, findings[0].Kind)
		assert.StrContains(t, findings[0].Evidence, "a.go")
		assert.Eq(t, NudgeRulePlanOpen, findings[1].Rule)
		assert.StrContains(t, findings[1].Evidence, "run tests")
	})
}

// TestCheckNudgeUnverifiedIgnorePaths covers suga-n03u: a write of documents
// only asks for no check, and the rule looks at the last write of other files.
func TestCheckNudgeUnverifiedIgnorePaths(t *testing.T) {
	tests := []struct {
		name  string
		calls []NudgeToolCall
		want  string // evidence part that must appear; "" = no unverified-write
	}{
		{
			name:  "a design doc edit needs no check",
			calls: []NudgeToolCall{call("file_edit", true, "deploy-hub/docs/design/roadmap.md")},
		},
		{
			name:  "plain text and docs dirs need no check",
			calls: []NudgeToolCall{call("file_write", true, "notes.txt"), call("file_write", true, `C:\work\repo\docs\api\spec.yaml`)},
		},
		{
			name:  "a code edit before a doc edit is still unverified",
			calls: []NudgeToolCall{call("file_edit", true, "a.go"), call("file_edit", true, "README.md")},
			want:  "最后修改 a.go 之后没有运行测试/构建等检查命令",
		},
		{
			name:  "a check after the code edit covers a later doc edit",
			calls: []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "go test ./..."), call("file_edit", true, "README.md")},
		},
		{
			name:  "a write naming a doc and code is not ignored",
			calls: []NudgeToolCall{call("file_remove", true, "a.md", "b.go")},
			want:  "a.md, b.go",
		},
		{
			name:  "a write without a target is not ignored",
			calls: []NudgeToolCall{call("file_write", true)},
			want:  "最后修改 文件",
		},
		{
			name:  "md inside a name is not an extension",
			calls: []NudgeToolCall{call("file_edit", true, "cmd/mdtool/main.go")},
			want:  "cmd/mdtool/main.go",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := CheckNudge(builtinTestRules(), tt.calls, nil, "summary", true)
			if tt.want == "" {
				assert.NotContains(t, rules(findings), NudgeRuleUnverifiedWrite)
				return
			}
			assert.Require(t, assert.Contains(t, rules(findings), NudgeRuleUnverifiedWrite))
			assert.StrContains(t, findings[0].Evidence, tt.want)
		})
	}
	t.Run("a rule file's ignore_paths replace the default list", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "rules.yaml")
		assert.NoErr(t, os.WriteFile(file, []byte("rules:\n  - name: unverified-write\n    ignore_paths: ['*.json', 'fixtures/**']\n"), 0o644))
		loaded, errs := LoadNudgeRules(file)
		assert.Empty(t, errs)
		findings := CheckNudge(loaded, []NudgeToolCall{call("file_edit", true, "a.json"), call("file_edit", true, "x/fixtures/b.go")}, nil, "", true)
		assert.NotContains(t, rules(findings), NudgeRuleUnverifiedWrite)
		findings = CheckNudge(loaded, []NudgeToolCall{call("file_edit", true, "README.md")}, nil, "", true)
		assert.Contains(t, rules(findings), NudgeRuleUnverifiedWrite)
	})
	t.Run("a bad ignore_paths pattern fails the file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "rules.yaml")
		assert.NoErr(t, os.WriteFile(file, []byte("rules:\n  - name: unverified-write\n    ignore_paths: ['[']\n"), 0o644))
		_, errs := LoadNudgeRules(file)
		assert.Require(t, assert.Len(t, errs, 1))
		assert.StrContains(t, errs[0].Error(), "ignore_paths")
	})
}

func TestCheckNudgeUnverifiedScriptRun(t *testing.T) {
	// The real sequences of the 2026-10-22 long-session run
	// (docs/research/2026-10-22-longsession-cost-analysis.md #5): the model
	// wrote a script under tmp/ and ran it back - 4 of 5 hits of the built-in
	// rule were that false positive, the notes_index one was real.
	tests := []struct {
		name     string
		calls    []NudgeToolCall
		wantFire bool
	}{
		{
			// Sequence t2 of the run.
			name: "run the written python script back",
			calls: []NudgeToolCall{
				call("file_write", true, "tmp/analyze_orders.py"),
				shellCall(true, "python tmp/analyze_orders.py"),
			},
		},
		{
			// Sequence t5 of the run: the go run with a Windows path was the
			// verification; gofmt/vet alone would not have counted.
			name: "run the written go file back with a windows path",
			calls: []NudgeToolCall{
				call("file_write", true, "tmp/mono_clock_demo.go"),
				shellCall(true, "go run .\\tmp\\mono_clock_demo.go"),
			},
		},
		{
			// Sequence t8 of the run.
			name: "run the written python checker back",
			calls: []NudgeToolCall{
				call("file_write", true, "tmp/check_orders_1000_1100.py"),
				shellCall(true, "python tmp/check_orders_1000_1100.py"),
			},
		},
		{
			// Sequence t16 of the run: the script was run back twice.
			name: "run the written python script back twice with a windows path",
			calls: []NudgeToolCall{
				call("file_write", true, "tmp/verify_vendor_baseline.py"),
				shellCall(true, "python .\\tmp\\verify_vendor_baseline.py"),
				shellCall(true, "python .\\tmp\\verify_vendor_baseline.py"),
			},
		},
		{
			// Sequence t18 of the run: only viewers ran, so this must still fire
			// (the real gap the whitelist expansion must keep reporting). The run
			// wrote notes_index.md; documents need no check since suga-n03u, so
			// the viewers-only gap is kept on a script file.
			name: "only directory and file viewers ran",
			calls: []NudgeToolCall{
				call("file_write", true, "notes_index.py"),
				shellCall(true, "Get-ChildItem"),
				shellCall(true, "Get-Content notes_index.py"),
			},
			wantFire: true,
		},
		{
			// A viewer between the write and the script run does not matter.
			name: "a viewer before the script run",
			calls: []NudgeToolCall{
				call("file_write", true, "tmp/analyze_orders.py"),
				shellCall(true, "ls"),
				shellCall(true, "python3 tmp/analyze_orders.py"),
			},
		},
		// The other shapes of the whitelist, each as a write + one check call.
		{name: "py with a windows path", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "py .\\tmp\\x.py")}},
		{name: "python with a flag", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "python -u tmp/x.py")}},
		{name: "node with a ts file", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.ts"), shellCall(true, "node tmp/x.ts")}},
		{name: "deno run", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.ts"), shellCall(true, "deno run -A tmp/x.ts")}},
		{name: "bun", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.js"), shellCall(true, "bun tmp/x.js")}},
		{name: "bash", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.sh"), shellCall(true, "bash tmp/x.sh")}},
		{name: "sh", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.sh"), shellCall(true, "sh ./tmp/x.sh")}},
		{name: "pwsh -File", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.ps1"), shellCall(true, "pwsh -File .\\tmp\\x.ps1")}},
		{name: "powershell -File", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.ps1"), shellCall(true, "powershell -File tmp/x.ps1")}},
		{name: "ruby", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.rb"), shellCall(true, "ruby tmp/x.rb")}},
		{name: "go run inside a chained command", calls: []NudgeToolCall{call("file_edit", true, "tmp/demo.go"), shellCall(true, "cd tmp && go run ./demo.go")}},
		// Viewers keep not counting: they look at the work without running
		// anything of it back.
		{name: "ls alone", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "ls")}, wantFire: true},
		{name: "dir alone", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "dir tmp")}, wantFire: true},
		{name: "cat of the written script", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "cat tmp/x.py")}, wantFire: true},
		{name: "Get-Content of the written script", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "Get-Content tmp/x.py")}, wantFire: true},
		{name: "Get-ChildItem of the written script", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "Get-ChildItem tmp")}, wantFire: true},
		// The runner has to run back the script, not just name it.
		{name: "deno fmt is not a run", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.ts"), shellCall(true, "deno fmt tmp/x.ts")}, wantFire: true},
		{name: "python without a script path", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(true, "python --version")}, wantFire: true},
		// The old half of the command keep counting.
		{name: "go test still counts", calls: []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "go test ./...")}},
		{name: "python -m pytest still counts", calls: []NudgeToolCall{call("file_edit", true, "a.py"), shellCall(true, "python -m pytest -q")}},
		{name: "make still counts", calls: []NudgeToolCall{call("file_edit", true, "a.go"), shellCall(true, "make check test")}},
		// A failed script run also counts as a check that ran (like go test). For
		// parity with the old half, see TestCheckNudgeUnverified's failed cases.
		{name: "a failed script run counts", calls: []NudgeToolCall{call("file_edit", true, "tmp/x.py"), shellCall(false, "python tmp/x.py")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := CheckNudge(builtinTestRules(), tt.calls, nil, "summary", true)
			got := rules(findings)
			if tt.wantFire {
				assert.Require(t, assert.Contains(t, got, NudgeRuleUnverifiedWrite))
			} else {
				assert.NotContains(t, got, NudgeRuleUnverifiedWrite)
			}
		})
	}
}

func TestCheckNudgePromise(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		plain bool
		want  bool
	}{
		{name: "chinese promise", text: "文件已经改好。接下来我去跑测试。", plain: true, want: true},
		{name: "chinese next step", text: "下一步我会补上测试。", plain: true, want: true},
		// The reply script chat_nudge.py's fake model sends (make smoke-chat): it has
		// to keep hitting promise-zh after the patterns were tightened.
		{name: "chinese promise of the nudge smoke", text: "文件已写入。接下来我去跑测试。", plain: true, want: true},
		{name: "chinese let me", text: "让我先运行一下单元测试", plain: true, want: true},
		{name: "chinese first person will", text: "改动都做完了，我会去跑集成测试。", plain: true, want: true},
		{name: "chinese first person 先", text: "我先运行一遍单元测试，再看结果。", plain: true, want: true},
		{name: "chinese first person 来", text: "我来检查一下构建。", plain: true, want: true},
		{name: "chinese 马上", text: "马上跑一遍完整测试。", plain: true, want: true},
		{name: "chinese 这就", text: "我这就去修改配置。", plain: true, want: true},
		{name: "chinese 接下来就", text: "接下来就开始补测试。", plain: true, want: true},
		{name: "english i will", text: "The file is written. I'll now run the tests.", plain: true, want: true},
		{name: "english next i will", text: "Done with the edit. Next, I'll check the build.", plain: true, want: true},
		{name: "english let me", text: "Let me run the test suite first", plain: true, want: true},
		// The report of 2026-10-22 (第三十一批 S3): a sub-agent described its test
		// procedure and the old (我)?(先|再...)-verb pattern read it as a promise.
		{name: "a described procedure is not a promise", text: "验证手法：先读取只读接口的 schema，再跑一遍只读接口，最后对比输出。", plain: true, want: false},
		{name: "a bare 再跑 is a description", text: "再跑一次测试就能通过。", plain: true, want: false},
		{name: "a described two-step test", text: "测试分两步：先运行单元测试，再跑集成测试。", plain: true, want: false},
		{name: "no first person marker", text: "这段代码先检查长度再解析。", plain: true, want: false},
		{name: "first person, past tense", text: "我跑了一遍测试，结果都通过。", plain: true, want: false},
		{name: "english past tense", text: "I ran the tests and they passed.", plain: true, want: false},
		{name: "a question is the person's decision", text: "要我接着跑测试吗？", plain: true, want: false},
		{name: "a trailing question mark", text: "接下来我去跑测试？", plain: true, want: false},
		{name: "a promise followed by a summary", text: "接下来我会跑测试。\n\n总结：本次只改了文档，测试未运行。", plain: true, want: false},
		{name: "a plain summary", text: "所有改动已完成，测试通过。", plain: true, want: false},
		{name: "a promise in an answer with tool calls", text: "接下来我去跑测试。", plain: false, want: false},
		{name: "an empty answer", text: "", plain: true, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := CheckNudge(builtinTestRules(), nil, nil, tt.text, tt.plain)
			assert.Eq(t, tt.want, len(findings) > 0)
			if tt.want {
				assert.Eq(t, NudgeKindPromise, findings[0].Kind)
				assert.Require(t, strings.HasPrefix(findings[0].Rule, "promise-"))
				assert.StrContains(t, findings[0].Evidence, "结尾说")
			}
		})
	}
	t.Run("only the end of a long answer is searched", func(t *testing.T) {
		// The promise sits far above the last ~300 characters: it is history.
		text := "接下来我去跑测试。\n" + longText(400)
		assert.Len(t, CheckNudge(builtinTestRules(), nil, nil, text, true), 0)
	})
	t.Run("the evidence stays on one line", func(t *testing.T) {
		plan := &native.Plan{Steps: []native.PlanStep{{Step: "run\nthe   tests", Status: native.PlanPending}}}
		findings := CheckNudge(builtinTestRules(), []NudgeToolCall{call("file_edit", true, "a.go")}, plan, "接下来我会跑测试\n并修复", true)
		assert.Require(t, assert.Len(t, findings, 3))
		for _, finding := range findings {
			assert.False(t, strings.Contains(finding.Evidence, "\n"))
			assert.False(t, strings.Contains(finding.Evidence, "  "))
		}
	})
}

func TestLoadNudgeRules(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "user.yaml")
	assert.NoErr(t, os.WriteFile(user, []byte("rules:\n  - name: promise-later\n    kind: promise\n    patterns: ['我稍后(会|再)']\n"), 0o644))

	t.Run("the found names", func(t *testing.T) {
		rules, errs := LoadNudgeRules()
		assert.Empty(t, errs)
		assert.Eq(t, []string{NudgeRulePromiseZh, NudgeRulePromiseEn, NudgeRuleUnverifiedWrite, NudgeRulePlanOpen}, ruleNames(rules))
	})
	t.Run("a missing file is skipped", func(t *testing.T) {
		rules, errs := LoadNudgeRules(filepath.Join(t.TempDir(), "missing.yaml"))
		assert.Empty(t, errs)
		assert.Eq(t, []string{NudgeRulePromiseZh, NudgeRulePromiseEn, NudgeRuleUnverifiedWrite, NudgeRulePlanOpen}, ruleNames(rules))
	})
	t.Run("a new promise rule is appended", func(t *testing.T) {
		rules, errs := LoadNudgeRules(user)
		assert.Empty(t, errs)
		assert.Require(t, assert.Len(t, rules, 5))
		assert.Eq(t, "promise-later", rules[4].Name)
		assert.Eq(t, NudgeKindPromise, rules[4].Kind)
		assert.Eq(t, user, rules[4].Source)
	})
	t.Run("a file replaces a same-name rule whole and a disabled entry removes it", func(t *testing.T) {
		disabled := filepath.Join(dir, "disabled.yaml")
		assert.NoErr(t, os.WriteFile(disabled, []byte("rules:\n  - name: plan-open\n    enabled: false\n"), 0o644))
		rules, errs := LoadNudgeRules(disabled)
		assert.Empty(t, errs)
		assert.NotContains(t, ruleNames(rules), NudgeRulePlanOpen)
		// A whole replacement forgets the old fields: a check_command entry
		// rebuilds the rule from the kind's defaults.
		check := filepath.Join(dir, "check.yaml")
		assert.NoErr(t, os.WriteFile(check, []byte("rules:\n  - name: unverified-write\n    check_command: ^test \n"), 0o644))
		rules, errs = LoadNudgeRules(check)
		assert.Empty(t, errs)
		assert.Require(t, assert.Len(t, rules, 4))
		var hit bool
		for i := range rules {
			if rules[i].Name != NudgeRuleUnverifiedWrite {
				continue
			}
			hit = true
			assert.StrContains(t, fmt.Sprint(rules[i].CheckCommand), "^test")
		}
		assert.True(t, hit)
	})
	t.Run("workspace overrides suga home", func(t *testing.T) {
		homeFile := filepath.Join(dir, "home.yaml")
		assert.NoErr(t, os.WriteFile(homeFile, []byte("rules:\n  - name: promise-zh\n    enabled: false\n"), 0o644))
		wsFile := filepath.Join(dir, "ws.yaml")
		assert.NoErr(t, os.WriteFile(wsFile, []byte("rules:\n  - name: plan-open\n    kind: plan_open\n"), 0o644))
		rules, errs := LoadNudgeRules(homeFile, wsFile)
		assert.Empty(t, errs)
		assert.NotContains(t, ruleNames(rules), NudgeRulePromiseZh)
		assert.Require(t, assert.Contains(t, ruleNames(rules), NudgeRulePlanOpen))
		for _, rule := range rules {
			if rule.Name == NudgeRulePlanOpen {
				assert.Eq(t, wsFile, rule.Source)
			}
		}
	})
	t.Run("a broken pattern, unknown kind and missing kind are reported", func(t *testing.T) {
		bad := filepath.Join(dir, "bad.yaml")
		assert.NoErr(t, os.WriteFile(bad, []byte("rules:\n  - name: broken\n    kind: promise\n    patterns: ['(真']\n"), 0o644))
		_, errs := LoadNudgeRules(bad)
		assert.Require(t, assert.Len(t, errs, 1))
		assert.StrContains(t, errs[0].Error(), "broken")

		unknown := filepath.Join(dir, "unknown.yaml")
		assert.NoErr(t, os.WriteFile(unknown, []byte("rules:\n  - name: odd\n    kind: mystery\n"), 0o644))
		_, errs = LoadNudgeRules(unknown)
		assert.Require(t, assert.Len(t, errs, 1))
		assert.StrContains(t, errs[0].Error(), "rule odd")

		kindless := filepath.Join(dir, "kindless.yaml")
		assert.NoErr(t, os.WriteFile(kindless, []byte("rules:\n  - name: fresh\n"), 0o644))
		_, errs = LoadNudgeRules(kindless)
		assert.Require(t, assert.Len(t, errs, 1))
		assert.StrContains(t, errs[0].Error(), "kind must be one of")
	})
	t.Run("compileBuiltinRules keeps a broken pattern out", func(t *testing.T) {
		for _, rule := range compileBuiltinRules() {
			assert.Require(t, assert.NoErr(t, rule.compile()))
		}
	})
}

// longText is n characters of filler that contains no promise.
func longText(n int) string {
	out := make([]rune, 0, n)
	for len(out) < n {
		out = append(out, []rune("填充文字 ")...)
	}
	return string(out)
}

// TestShellCommandAttrIsRedacted: the trace keeps the shell command for the
// check_command rule, redacted like the other call attributes.
func TestShellCommandAttrIsRedacted(t *testing.T) {
	attrs := map[string]any{}
	call := agentcore.ToolCall{Name: "shell_exec", Arguments: map[string]any{
		"command": "curl -H 'Authorization: Bearer sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789' https://x"}}
	addCallAttrs(attrs, call, &agentcore.ToolResult{}, "")
	command, _ := attrs["command"].(string)
	assert.StrContains(t, command, "curl")
	assert.NotContains(t, command, "sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789")
}

// TestPromiseEvidenceQuotesFromTheEarliestMatch: overlapping patterns quote
// the whole promise, whatever their order.
func TestPromiseEvidenceQuotesFromTheEarliestMatch(t *testing.T) {
	late := regexp.MustCompile(`我(会|将|要|来|去)`)
	early := regexp.MustCompile(`接下来(我)?(会|将|要|来|去)`)
	got := promiseEvidence([]*regexp.Regexp{late, early}, "文件已写入。接下来我去跑测试。")
	assert.Eq(t, "结尾说接下来我去跑测试。", got)
}

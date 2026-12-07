# 规格轴评审第 1 轮：评测盲评（eval --judge）实施计划

- 评审轴：Spec/Executability（规格轴）
- 轮次：1
- 候选：`docs/plans/2026-12-07-eval-blind-judge-plan.md` Draft 0.1，commit `4d6a5bec`
- 对照：已批准设计 `docs/design/2026-12-07-eval-blind-judge-design.md` 0.3
- 结论：**PASS**（无 CORE_BLOCKING）；5 条 CORE_CORRECTIVE（P-1…P-5），3 条 SUGGESTION。

## 代码事实核对

- `main.go` 806 行；`main()` 调 `run() error`（129–134），`run` 用全局 `flag`，`compare` 子命令经 `os.Args[1]` 分流（137）；`flag.Visit` 在 168 行（计划写 167）；`results.jsonl` 在 241 行创建，`MkdirAll(o.out)` 在 228 行。
- `runTaskSet`（252）把 `runTask` 的 err 合入 `r.Error`（261–262）；回合出错在 `runTask` 内写 `r.Error`（385–387），`r.Answer` 取失败回合的回答（389–391）；stats 失败也写 `r.Error`（396–400）。`Result`/`TurnRun`（task.go:110）没有区分这三者的字段。
- “home 复制函数”实为 `writeConfig(home, fromDir, fakePort, sets)`（611）：不建目录；源目录缺 `config.yaml` 即报错，成功则必写 `config.yaml`。
- `isolatedEnv`（518）继承 `os.Environ()` 仅去掉 HOME/SUGA_* 等，`t.Setenv` 控制 stub 模式可行；`evalStub`（variant_test.go:157）是 `go build` 的 Go 程序，Linux/Windows 通用。
- `runCmd`（495）无 stdin 参数，错误用 `%v` 包装，丢失 `*exec.ExitError`。
- `suga decide`（internal/cli/decide.go）：`-q`/`--question`、`--option` 可重复、`--state-file -`、`--timeout`（≥1s，默认 30s）、`--json`；退出码 0/1/2；失败行 `error/code/api/fallback/ms`（59–65、259–266），成功行即 `decide.Result` 的 JSON。计划解析规则与之相符。
- 实测：旧构建 `tmp/smoke/suga decide --help` 退出 1（`input not exists command "decide"`），当前源码构建退出 0——预检能区分新旧二进制。
- `writeCompare` 仅 main.go:277 与 variant_test.go:315 调用；现有测试只做子串断言。仓库无现成 variant 目录（`testdata/` 只有 `tasks`）。

## 发现

### P-1 CORE_CORRECTIVE（MISSING_FUNCTION）“runTask 出错 / 回合出错”没有可用信号
- 证据：T2 要求按三种判据记 `[无回答]` 且“不用 `r.Error` 判断”，但 `runTaskSet` 只留下 `[]Result`，三种出错与 stats 失败都只体现在 `r.Error`；回合出错时 `r.Answer` 可能是失败回合的残缺回答。
- 修法：T2 动作写明信号来源——`runTaskSet` 记下 `runTask` 的 err（并列切片或 `Result` 未导出字段，`json:"-"`），`runTask` 在 `runErr != nil` 时置同一标记；禁止新增带 json tag 的字段（会改 `results.jsonl`）。用例分别构造 runTask 出错、回合出错、stats 出错（后者应正常参评）。
- user_visible_effect: true（`judge.jsonl` 的 `missing`/`winner` 正确性）

### P-2 CORE_CORRECTIVE 预检失败用例可能“因别的错误而通过”
- 证据：T1 只断言“返回非 0 且无 `results.jsonl`”。`run` 在预检前还有 bin 存在、`--fake/--config-from`、任务目录（默认 `scripts/eval/testdata/tasks` 相对 cwd，测试 cwd 下不存在）等检查，任一参数配错都让用例空过；反向验证也只对 variant 数一项。另：`run` 现在返回 `error`，计划“`os.Exit(run(...))` 或保留现有方式”二选一未定，与“返回非 0”断言不一致；预检插入点未写。
- 修法：定 `run(args []string) error`，`compare` 分流改看 `args`；预检放在 bin 解析与 `MkdirAll(o.out)` 之后、`os.Create(results.jsonl)` 之前；每个失败用例断言错误文本含该分支关键字；加一个正向对照（同一组参数、合法 `--judge-config-from` 含 `config.yaml`、不用 `--fake` 以免拉起 python fakellm）确认预检通过且 `results.jsonl` 存在。
- user_visible_effect: false

### P-3 CORE_CORRECTIVE judge-home 建法与“无 config.yaml”分支不唯一
- 证据：`writeConfig` 成功必写 `config.yaml`，所以“judge-home 无 config.yaml”只能由“`--judge-config-from` 目录缺 `config.yaml`”触发；`writeConfig` 不建目录；`sets` 参数传什么未写（`--suga-set` 与 web 禁用项不应进评审器配置）。
- 修法：CAP-02 与 T1 写明 `os.MkdirAll(<out>/judge-home)` 后 `writeConfig(home, judgeConfigFrom, 0, nil)`；用例构造方式写为“评审配置来源目录无 `config.yaml`”，断言错误文本。
- user_visible_effect: false

### P-4 CORE_CORRECTIVE “不开 --judge 时 compare.md 逐字不变”无法验证；T3 文件漏 main.go
- 证据：现有 `TestWriteCompareMarksDifferences` 只查子串；计划没写如何得到“改动前的期望输出”。T3 改 `writeCompare` 签名必改 main.go:277，但 T3 文件清单无 `main.go`。
- 修法：T3 第一步在未改的 `compare.go` 上生成并提交 golden（固定 `[]Result` 输入的完整 `compare.md`），再改代码，nil 汇总用例与 golden 全等比较；T3 文件加 `scripts/eval/main.go`。
- user_visible_effect: true（完成定义 3 的不变性）

### P-5 CORE_CORRECTIVE T4 真实运行不可直接执行、验收不可观察
- 证据：仓库无 variant 目录；任务、`--config-from`/`--judge-config-from`、`--bin`（Windows 需 `.exe`，默认指向旧 `tmp/smoke/suga`）均未定；“合理”不可判定。
- 修法：写出完整命令（构建到 worktree 下 tmp 的 exe、两个在 tmp 下新建的最小 variant 目录、具体 1–2 个只读任务名、配置来源目录）；验收写成：`judge.jsonl` 行数 = 任务数×repeat，`order` 为 c1..c2 的双射，至少一行 `winner` 非 null 且 `api` 非空，`compare.md` 含“盲评胜率”与 api 分布行，主机 job id 记入 `verify.md`。
- user_visible_effect: false

### P-6 SUGGESTION 评审器调用的执行细节
- `runCmd` 无 stdin 且丢失退出码：T2 写明新建带 `cmd.Stdin` 的执行函数，用 `errors.As(*exec.ExitError)` 取码；eval 侧另加上下文超时（如 90s，大于 `--timeout 60s`）防进程挂起，并补“超时”用例（设计方案 5 列了超时，计划用例未列）。
- user_visible_effect: false

### P-7 SUGGESTION 两处规则写死
- 种子：写明 `binary.BigEndian` 取 `[0:8]`、`[8:16]`；api 分布：写明失败组一律计 `null`（失败行可能带非空 `api`）。
- user_visible_effect: false

### P-8 SUGGESTION 行号：`flag.Visit` 在 main.go:168。
- user_visible_effect: false

## 设计覆盖

D1–D4、D6、D7、方案 6/7 均有对应任务与验证；D5（deferred）由“排除”节承接，未超出设计。CHANGELOG 一条为仓库惯例的文档动作，不扩功能。

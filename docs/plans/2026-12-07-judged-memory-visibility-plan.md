<!-- template_id: plan; template_version: 1.3.1 -->
# 判断放行的记忆可见化实施计划

> 状态：Draft 0.2 / 已批准（用户 2026-12-07 原话“批准 i8fd 计划 0.2 与 3eae 计划 0.2，开始执行”；含未做确认轮的纠正修订）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿，消费已批准设计 0.2，吸收设计第 2 轮 SUGGESTION（S2-1 查询函数取自 runner、S2-2 表项删除位置与清槽位置、M2-2 状态归 personal） |
| 0.2 | 2026-12-07 | Claude | 第 1 轮两轴评审（均 PASS）后的纠正修订，未做确认轮：设槽移到 allow 后 `CanAsk` 复查之后（P-1）；Record 每次无条件调 Match，是否附加属性由事件 action 决定（P-2）；第三个冒烟子测试同步新文案（P-3）；清洗函数抽成共用变量并用真实 `Governed` 断言指纹一致（P-4）；T3 验证含 `Catalog`（P-5）；状态挂 `recorder`、runner.go 不加行（PM-1）；`--since` 复用 `parseSince`、`--session` 沿用 `runStats` 的 `WithAgents`（PM-2、P-6）；`runCLI` 出处（P-7）；第二次反向验证（P-8）；文件清单与方法签名（P-9、PM-3）；Record 错误原样返回（PM-4）；可追溯补 D3、baseline（PM-6）；PM-5 不采纳（指纹在 wiring 计算，personal 只比对 fp 字符串，见 T2） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.2：判断放行的记忆 add 在 chat 回合结束行显示“已记住（判断放行）”，trace `memory_write` 带 `approved_by: judge` 与标题，`suga memory judged` 列出它们。
- scope freeze：只做设计 0.2 的范围；不改判断逻辑、阈值、问法、确认门；不改 `pkg/agentcore`；不加撤销命令。
- 暴露度：Full（同设计）。review budget：两轴独立评审，ledger schema 2.2.0，第 1 轮全 PASS 即止；报告在 `docs/review/2026-12-07-judged-memory-visibility-plan/`。

## 目标与完成定义

1. 判断放行并写入成功的 add：结束行为“已记住（判断放行）：标题（范围）”；用户答 y 或“总是允许”的写入照旧显示“已记住：…”。
2. 对应 `memory_write` 事件带 `approved_by: judge` 与脱敏、截到 120 字符的 `title`；其他写入不带。
3. `suga memory judged [--session <id>] [--since 7d] [--limit 50] [--json]` 按时间倒序列出判断写入（先过滤后取最新 N）。
4. 容器 `go test -race ./...`、staticcheck、`make smoke-go` 与主机 Windows `go test ./...`、`make smoke-go` 通过；合入 main、主机安装；不 push、不发版。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）：`internal/personal`（状态、事件属性）、`internal/wiring`（清槽、设槽、Record/observe 调用）、`internal/chat`（结束行）、`internal/cli`（新命令）、i18n、`test/ptye2e`、README、README.zh-CN、CHANGELOG。
- 排除：push、发版；子 agent 写入在主会话结束行的标注；按“总是允许”/答 y 区分来源；ACP、SDK、run 的显示。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做建 worktree、构建、测试、合并与 `make install`。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-07-judged-memory-visibility-design.md` Draft 0.2，用户 2026-12-07 原话“批准 i8fd 设计 0.2 与 3eae 设计 0.3；suga-fuqg 按你建议先用 md”，记录于 issue `suga-i8fd`。
- 设计评审：`docs/review/2026-12-07-judged-memory-visibility/`（两轮，ledger PASS）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 写入关联与指纹 | `pkg/agentcore/memory/governed.go`（`Record(ctx, backend, s, e, fp)`、`Fingerprint`、`Sanitize`） | 是：Record 参数 `fp` 即清洗后指纹 | 无 | DIRECT_REUSE | none | 不改 agentcore |
| CAP-02 | 会话内状态 | `internal/personal` 的 `recorder`（`observe.go:78`，626 行；`Runner.rec` 在 `runner.go:450`/`485`）与 `RecordMemoryEvent` | 部分 | `internal/personal/memory_judged.go` 新增加锁的槽与表，实例挂在 `recorder` 上（`runner.go` 现 999 行，不加行） | OWNER_EXTENSION | none | 进程内、按会话、上限 256 |
| CAP-03 | 事件属性 | `Runner.RecordMemoryEvent`（`internal/personal/memory.go:100`） | 部分 | 函数内部按 `ev.Action` 与表状态附加属性、维护表项，签名不变 | OWNER_EXTENSION | none | 不改 `memory.Event` |
| CAP-04 | 渲染查询 | `chat.Run(ctx, runner *personal.Runner, …)`（`internal/chat/chat.go:225`）组装 `rendererOptions`（`chat.go:446`） | 是：直接取 `runner.JudgedMemory` | `rendererOptions` 加一个函数字段 | OWNER_EXTENSION | none | 不经 `chat.Options`、`runtime.go`、`cli/chat.go` |
| CAP-05 | 事件查询与 CLI | `store.ListEvents`、`internal/cli/memory.go`、`parseSince`（`internal/cli/stats.go:50`）、`runStats` 的 `EventFilter{SessionID, WithAgents: true}`（`stats.go:69`）、测试辅助 `runCLI`（`internal/cli/stats_export_test.go:60`） | 是 | 新子命令文件，直接调用 `parseSince` | OWNER_EXTENSION | none | 不新增第二个 `--since` 解析器 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- Workspace baseline（2026-12-07）：main 包含本计划 0.1 提交 `731f7250`；`git status` 只有 tracker 与用户自己的无关改动。
- 开工：主机 job 运行 `tmp/suga-nb/mkwt.ps1 -Name jv -Branch feat/jv -Base main` 建 worktree `inhere-tools/suga/.worktrees/jv`；容器内不建、不 prune worktree。
- 执行：所有任务顺序在 `.worktrees/jv`、分支 `feat/jv` 上做，同一时刻一个执行者。容器内 git 用 `git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git/worktrees/jv --work-tree=. <子命令>`（不 export `GIT_DIR`/`GIT_WORK_TREE`）；Go 测试带 `TMPDIR=/tmp/sgotmp GOWORK=off`；下文命令的运行目录均为该 worktree。
- 任务书约束：`github.com/gookit/goutil/x/assert` 断言、同一方法多用例用 `t.Run`；关键逻辑加注释；单文件 ≤1000 行（`internal/chat/chat.go` 现 962 行，只加一行字段赋值；`internal/personal/runner.go` 现 999 行，不得加行）；禁止删注释与无关重排；只提交自己的文件；同步等待，不起后台空等。
- fail-closed：
  - 需要改 `pkg/agentcore` 的任何代码，或改确认门/判断结论 → Semantic Amendment，停止回到计划评审。
  - `chat.Run` 取不到 runner 的查询方法、需要新增 `chat.Options` 字段 → 停止报告（与 S2-1 不符）。
  - 任何文件超过 1000 行 → 先拆分，仍超则停止。

## 波次与依赖

- 波次 1：T1（personal 状态）→ T2（wiring 接入）。波次末 `go test -race ./internal/personal/ ./internal/wiring/`。
- 波次 2：T3（chat 结束行与 i18n）、T4（`suga memory judged`），依赖 T2，顺序执行。
- 波次 3：T5（ptye2e、文档）→ T6（全量验证、合并、安装）。

执行者：T1–T5 由实施者在 `feat/jv` 上各一个提交；我在下一个任务开始前审查 `diff --stat`（删除行）与关键改动；T6 由我做。

## 任务

### T1 会话内判断放行状态（internal/personal）

- 文件: `internal/personal/memory_judged.go`（新）、`internal/personal/memory_judged_test.go`（新）、`internal/personal/memory.go`、`internal/personal/observe.go`（`recorder` 加一个字段 `judged *judgedMemory`）、`internal/personal/runner.go` 中 `rec := &recorder{…}`（`:485`）同一行内初始化，不加行
- 动作:
  - `judgedMemory`（`sync.Mutex`）：每会话一个待写入槽 `{scopeKind, fp, title}`，以及表 `map[{scopeKind,id}]title`（每会话上限 256，超出丢最旧）。
  - `Runner` 导出方法（签名固定）：
    - `ClearJudgedPending(session string)`
    - `SetJudgedPending(session, scopeKind, title, fp string)`
    - `MatchJudgedWrite(session, scopeKind, id, fp string)`：Record 每次都调用（不区分 action，Record 拿不到 action）；槽的 scope 与 fp 都相同则把 `{scopeKind,id}→title` 记为“本次写入命中”；不论命中与否清槽。
    - `JudgedMemory(session, scopeKind, id string) bool`：类型与 `rendererOptions.JudgedMemory` 一致，供直接赋值。
  - `RecordMemoryEvent`（签名不变，S2-2，表项维护统一在此）：`ev.Action == add` 且本次写入命中 → 入表并附加 `approved_by: judge` 与 `title`（`redact.Secrets`，截 120 rune）；未命中的 add、以及 replace/remove（remove 也发 `memory_write`，id 为旧条目）→ 删除同 `{scopeKind,id}` 的表项并清“本次命中”。`memory_denied` 不动表。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Judged' ./internal/personal/`
- 完成标准: 用例覆盖：命中写入；fp 不同不命中；写入失败后槽残留、下一次 `ClearJudgedPending` 后答 y 写入不命中；replace 经 Match 后不入表；同 id 后续 replace/remove、删除后同 slug 再 add 未命中均删表项；user 与 project 同 id 互不影响；上限淘汰；并发调用 -race 通过；事件属性有/无 `approved_by` 与标题截断脱敏；`wc -l internal/personal/runner.go` 仍 ≤1000。
- 依赖: 无

### T2 wiring 接入

- 文件: `internal/wiring/memory_judge.go`、`internal/wiring/memory_runtime.go`、对应 `_test.go`
- 动作:
  - `judgeMemoryConfirm` 返回的函数开头（“未绑定”判断之后、取 session 之后立即）调用 `ClearJudgedPending`。
  - 只在最后一步放行处设槽：allow 之后的 `CanAsk` 复查（`memory_judge.go:142-145`）通过、`record(memoryJudgeAllow…)` 之前调用 `SetJudgedPending`；复查转询问时不设槽。`gate` 的 `MemoryWrite`（always）不设槽。
  - 指纹：把 `memory_runtime.go:160` 写死的 `redact.Clean` 抽成包级共用变量（如 `memorySanitize`），`memory.Policy.Sanitize` 与判断层都用它，按 `memory.Fingerprint(memorySanitize(title), memorySanitize(body))` 计算。
  - `memoryHost.Record` 先调 `prov.Record`，再无条件调 `MatchJudgedWrite(session, s.Kind, e.ID, fp)`；`prov.Record` 的错误原样返回（GR109）。wiring 不持有状态（GR108）。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'MemoryJudge|MemoryHost' ./internal/wiring/`
- 完成标准: 装配级用例：判断 allow → 写入后 `JudgedMemory` 为真、事件带属性；判断 ask 后答 y → 为假；always → 为假；allow 后 `CanAsk` 复查失败转询问、答 y → 为假；判断 allow 但后端写入失败 → 重试经 ask 答 y 为假；用真实 `Governed` 加记录 fp 的假 `ProvenanceStore` 断言判断层算出的指纹与 Record 收到的 `fp` 相等。
- 依赖: T1

### T3 chat 结束行与文案

- 文件: `internal/chat/render.go`（`rendererOptions` 加 `JudgedMemory func(session, scope, id string) bool`）、`internal/chat/render_memory.go`、`internal/chat/chat.go`（组装处一行 `JudgedMemory: runner.JudgedMemory`）、`internal/i18n/catalog/{zh,en}/approval.ini`（`render.memory.add_judged = 已记住（判断放行）：{title}（{scope}）` / `Remembered (judge): {title} ({scope})`）、渲染测试
- 动作: `noteMemory` 对 add 且 `event.SessionID`、scope、id 命中时用新键；函数为 nil 时行为不变。子 agent 写入不在此路径（设计决定，不处理）。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'Memory|Catalog' ./internal/chat/ ./internal/i18n/...`
- 完成标准: 渲染用例：命中显示新文案、未命中与 nil 显示原文案；replace/remove 不受影响；i18n 两份键齐全（`TestCatalogParity` 通过）。
- 依赖: T2

### T4 `suga memory judged`

- 文件: `internal/cli/memory_judged.go`（新）、`internal/cli/memory_judged_test.go`（新）、`internal/cli/memory.go`（注册一行）
- 动作: capp 声明 `--session`、`--since`（默认 `7d`，直接用 `parseSince` 解析，格式 `<n>h`/`<n>d`）、`--limit`（默认 50）、`--json`（SR2003）；`ListEvents(Kinds: memory_write, Since, SessionID, WithAgents: true)`（同 `runStats`）不传 `Limit`，内存中过滤 `approved_by == judge`，按时间倒序取前 N；表格列：时间、会话、范围、id、标题；无结果打印一行说明。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'MemoryJudged' ./internal/cli/`
- 完成标准: 经 `runCLI(t, ctx, "memory", "judged", …)`（`stats_export_test.go:60`）真实分发（GR110）；用例：超过 N 条旧的非判断写入在前时仍列出最新判断写入；`--session` 含子会话；`--json` 每行一个对象；`--since` 非法值报参数错误。
- 依赖: T2

### T5 端到端冒烟与文档

- 文件: `test/ptye2e/chat_memory_judge_test.go`、README.md、README.zh-CN.md、CHANGELOG.md
- 动作:
  - 冒烟：复用现有子测试（各起一个 chat，`startMemoryJudge` 分别配置 allow 0.95 与 ask 0.1）。第三个子测试（`chat_memory_judge_test.go:145-165`，allow 0.95，`:151` 等待 `memorySaved`）同步改等待新文案，否则 `make smoke-go` 超时。allow 子测试把等待串改为 `已记住（判断放行）：Smoke rule（project）`，并断言 trace 中 `memory_write` add 事件 `approved_by == "judge"` 且有 `title`；ask 子测试（答 y）断言结束行为原 `memorySaved`、不含“判断放行”，事件无 `approved_by`。另在 allow 子测试结束后跑 `suga memory judged --session <id> --json`，断言列出该标题。
  - 反向验证：临时去掉 T1 中 add 事件附加属性的那一行（确认改后 `go vet ./internal/personal/` 能编译），allow 子测试的 trace 检查应失败；再临时去掉 `chat.go` 中 `JudgedMemory: runner.JudgedMemory` 赋值，结束行检查应失败；两次都记录失败用例名后恢复。
  - 文档：README 与 README.zh-CN 的记忆一节写明判断放行的显示、`approved_by` 与 `suga memory judged`（从本版本起记录）；CHANGELOG `[未发布]` 加一条。
- 验证: `make smoke-go`（容器）；`grep -n "memory judged" README.md README.zh-CN.md CHANGELOG.md`
- 完成标准: 冒烟全部通过；反向验证记录在提交说明；三份文档均有对应条目。
- 依赖: T3、T4

### T6 全量验证、合并、安装

- 文件: 无新文件（合并提交、tracker）
- 动作: 容器 `go test -race ./...`、`GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`、`make smoke-go`；主机 Windows（gofer exec job）`go test ./...` 与 `make smoke-go`；主机以 `-F <绝对路径>` 合并 `feat/jv` 到 main 并检查 `is_ancestor=0`；核对 CHANGELOG 已发布小节与最新 tag 逐字一致（多出的行移回 `[未发布]`）；主机 `make install`；主机脚本删除 worktree 与分支；更新 plan todo 与 issue `suga-i8fd`。
- 验证: 各命令退出码 0；`git merge-base --is-ancestor feat/jv main` 为真；主机 `suga version` 显示新提交。
- 完成标准: main 含本功能，主机已安装；未 push、未发版。
- 依赖: T1–T5

## 回滚与恢复

- 恢复点：本计划提交时的 main HEAD。
- 未合入前可直接丢弃 `feat/jv`；合入后 `git revert` 合并提交即可，新属性被旧版本忽略，无数据迁移。

## 人工 Gate

1. 计划批准（本文档）。
2. 当前执行请求（批准时可一并给出）。
3. 外部动作：本计划不含 push 与发版；如需发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 总体方案 1–3 槽与表、清槽、失效 | T1、T2 | personal 与 wiring 用例 |
| 方案 4 trace 属性 | T1、T5 | 事件用例、ptye2e trace 检查 |
| 方案 5 结束行（S2-1 取自 runner） | T3、T5 | 渲染用例、ptye2e |
| 方案 6、D4、D6 列表命令 | T4、T5 | CLI 分发用例、ptye2e |
| D1 只标 add | T1、T3 | 用例 |
| D3 列表只读 trace | T4 | CLI 用例不查记忆后端 |
| D2 不改 agentcore | T1–T4 | `git diff --stat main -- pkg/agentcore` 为空 |
| D5 验证 | T5、T6 | 冒烟、反向验证、全量 |
| 安全：不改确认门 | T2 | 现有判断用例不变且通过 |

## 完成 Gate 与剩余工作

- 完成 Gate：T1–T6 完成标准全部满足，main 合入并主机安装。
- 进入 COMPLETE 时在 plan 进度（gofer plan 与 issue `suga-i8fd` 评论）写不超过 8 行的完成总结：主旨、最终状态、自主决策、提交数与区间、耗时（首末提交）、剩余项；并按 Plan Closure 合同做一次性 retrospective 提示。
- 剩余工作：用户体验 `memory.write_tainted: judge` 时用新显示与 `suga memory judged` 观察；发版待用户授权。

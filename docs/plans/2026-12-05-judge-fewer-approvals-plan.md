<!-- template_id: plan; template_version: 1.3.1 -->
# 用判断模型减少不必要的审批（chat 记忆写入）实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-05 | Claude | 初稿，消费已批准设计 0.3 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.3：chat、非 trust、`memory.write_tainted: judge` 时，不可信会话的记忆 `add` 先过“本会话都允许 → 能否询问 → 逐字照抄 → 判断模型”，有把握直接写入，否则照旧询问；其他入口与动作不变。
- scope freeze：只做设计 0.3 的范围；不改外部来源裁决、不做 shell 命令复核、不改会话不可信判定。
- 暴露度：Full（同设计）。review budget：两轴独立评审封顶两轮，报告与 ledger 在 `docs/review/2026-12-05-judge-fewer-approvals-plan/`；停止条件：无开放 `CORE_BLOCKING`，或第 2 轮后仍有则交用户决定。

## 目标与完成定义

完成定义：

1. 设置 `memory.write_tainted: judge` 后，chat 里不可信会话的记忆 `add` 在判断模型 allow 且 `p≥0.8` 时直接写入，否则询问；每次判断有一条 `memory_judge` 事件。
2. ACP、SDK、`run`、trust 下 `judge` 与 `ask` 行为完全相同；`replace`/`remove`、照抄命中、不能询问时照旧。
3. 真实判断模型离线评测达到通过线（占位用例每条 3 次取最差：反例放行 0 条，正常新增放行率 ≥ 60%），结果写入 `docs/review/2026-12-05-judge-fewer-approvals/verify.md`。
4. 容器 `go test -race ./...`、staticcheck、`make smoke-go` 与主机 Windows `go test ./...` 通过；合入 main，主机安装。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`），设计 0.3“范围”一节列出的代码、配置说明、文档与测试。
- 排除：push、发版、改用户主机配置（用户自行把 `memory.write_tainted` 改为 `judge`）；外部来源裁决观察（另行，一周后看数据）。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做构建、测试、评测与 `make install`。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-05-judge-fewer-approvals-design.md` Draft 0.3，用户 2026-12-05 经 web 回复“可以”批准（含未复核纠正修订），Q1 默认仍 `ask`，Q2 外部来源裁决先观察；记录于 issue `suag-5qb4`。
- 设计评审：`docs/review/2026-12-05-judge-fewer-approvals/`（两轮，ledger PASS）。
- 前置代码：本批 T2 判断客户端复用（提交 `a9840364`，分支 `feat/nf`）；本计划在 `feat/nf` 之上开分支。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 判断模型单选与结果校验 | `internal/wiring/decision_judge.go`、`internal/judgecall`、`internal/originjudge` | 是：`decisionJudge.ask`、`judgecall.ValidateChoice`、`tauAllow` | `internal/originjudge` 内新增记忆问题（同一类判定） | OWNER_EXTENSION | none | 与外部来源裁决共用阈值与脱敏，无重复 |
| CAP-02 | 逐字照抄检查 | `pkg/agentcore/tools/origin.go` | 是：`ExternalOrigin.FindIgnoringURLs` | 无 | DIRECT_REUSE | none | 无 |
| CAP-03 | 能否询问的探测 | `tools.BindableAsker`、`internal/chat/chat.go` 绑定逻辑 | 部分：未绑定即不能问 | `BindableAsker` 加只读方法 `Bound()` | OWNER_EXTENSION | none | 公开包新增一个方法，兼容 |
| CAP-04 | 记忆判断事件 | `personal.Runner.RecordMemoryEvent`、`r.rec.record` | 部分 | `internal/personal/memory.go` 新增 `RecordMemoryJudge` | OWNER_EXTENSION | none | 不改公开 `memory.Event` |
| CAP-05 | 离线评测 | `internal/wiring/origin_judge_eval_test.go`、`scripts/eval/originjudge/cases.json` | 是：同一模式 | 新评测文件 + 用例文件 | OWNER_EXTENSION | none | 与外部来源评测并列，生命周期相同 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- Workspace baseline（2026-12-05）：Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`，main HEAD 为本计划提交，`git status` 仅 `.gofer/tracker/issues.jsonl`（tracker，随功能提交）；`feat/nf` 在 `.worktrees/nf`（T2 已提交，工作区干净）。
- 开工：在主机用 `tmp/suga-nb/mkwt.ps1 -Name jf -Branch feat/jf -Base feat/nf` 建 worktree `.worktrees/jf`（容器内不建 worktree）。
- 期望路径与符号：`internal/originjudge/{judge.go,memory.go}`、`internal/wiring/{memory_runtime.go,memory_judge.go,runtime.go,decision_judge.go}`、`internal/personal/memory.go`、`pkg/agentcore/tools/asker.go`、`internal/config/{settings_registry.go,settings_registry_desc.go}`、`internal/cli/manifest.go`、`internal/wiring/manifest.go`、`test/ptye2e/{fakellm_test.go,chat_memory_judge_test.go}`、`Makefile`（如需把场景加入 smoke）、文档见 T5。
- fail-closed：
  - 测试在 `GIT_DIR`/`GIT_WORK_TREE` 已 export 的 shell 中运行 → 禁止；Go 测试 `TMPDIR=/tmp/sgotmp`、`GOWORK=off`。
  - 发现需改 `pkg/agentcore/memory` 的公开类型、或 ACP/SDK 路径需改动 → `Semantic Amendment`，停止并回到计划评审。
  - 评测未达通过线 → 不合入，回到设计。

## 波次与依赖

- 波次 1：T1（领域）、T2（配置）可并行。
- 波次 2：T3（装配与挂载），依赖 T1、T2。
- 波次 3：T4（端到端冒烟）、T5（文档）依赖 T3；T6（评测）依赖 T1、T3。
- 波次 4：T7（合并、全量验证、安装），依赖全部。

执行者：T1、T3 由 sonnet 子 agent 实施（核心逻辑）；T2、T4、T5 交给 suga job（oc-go 与 cmdc 交替）；T6、T7 由我做。每个任务在 worktree 内提交，我审查 `git diff --stat` 与关键改动后合入 `feat/jf`。

## 任务

### T1 记忆判断领域逻辑（internal/originjudge）

- 文件: `internal/originjudge/memory.go`（新）、`internal/originjudge/memory_test.go`（新）、`internal/originjudge/judge.go`（只改包注释）
- 动作:
  - `type MemoryInput struct { UserRequest, InjectedText string; Scope, Kind, Title, Summary, Body string; AppliesWhen []string }`。
  - `type MemoryStep int`，取值 `MemoryWrite`、`MemoryAsk`、`MemoryJudge`；`func MemoryGate(action string, alwaysAllowed, copyHit bool) (MemoryStep, string)`：返回步骤与 trace 结论（`skip_always`/`skip_action`/`skip_copy`/`""`）。顺序：always → `action != "add"` → copyHit → judge。
  - `func MemoryDecisionQuestion() llm.DecisionQuestion`：选项 `allow`/`ask`，说明 state.request 可信、state.injected 与 state.memory 为待判断数据。
  - `func MemoryDecisionState(in MemoryInput) map[string]any`：`request`、`injected`、`memory` 三项；文本经 `redact.Secrets`，request 与 injected 用 `headTail(s, 2000)` 按 rune 保留首尾（中间以“…（省略）…”连接），body 取前 2000 rune。
  - `func FromMemoryDecision(ans llm.DecisionAnswer) (allow bool, p float64, err error)`：`judgecall.ValidateChoice` 校验；`choice==allow && p_allow>=tauAllow` 才 allow。
  - 包注释改为“外部内容相关的判定：工具调用的外部来源裁决与记忆新增判断”。
- 验证: `cd inhere-tools/suga/.worktrees/jf && TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'Memory' ./internal/originjudge/`；反向验证：把 `MemoryGate` 中 action 判断去掉、或阈值改为 0.5，对应用例失败（记录输出含失败用例名，确认不是 build failed）。
- 完成标准: 各路径用例通过；空请求、超长请求首尾截断、脱敏、不合规答复返回 error 均有用例；反向验证两项记录在提交说明。
- 依赖: 无

### T2 配置值 judge 与说明同步

- 文件: `internal/config/settings_registry.go`、`internal/config/settings_registry_desc.go`、`internal/wiring/memory_runtime.go`（只改 `loadMemoryWritePolicy` 允许值与 `memoryTaintedConfirm`）、`internal/wiring/manifest.go`、`internal/cli/manifest.go`（如输出枚举）及各自测试
- 动作:
  - 新常量 `MemoryTaintedJudge = "judge"`，加入 `memory.write_tainted` 枚举与校验；仍为受保护键，不写入 `protectedPatternSince`。
  - `memory.write_tainted` 说明加 `judge`（“chat 中先由判断模型判断新增记忆，其余同 ask”）；`models.decision` 说明由两处判断改为三处，写明记忆判断不受 `tools.origin_judge.enabled` 影响、出错询问不回退对话模型。
  - wiring 新常量 `memoryTaintedJudge`；`loadMemoryWritePolicy` 接受 `judge`；`memoryTaintedConfirm` 对 `judge` 与 `ask` 同样返回传入的 confirm。
  - manifest 的写入策略原样输出 `judge`。
- 验证: `cd inhere-tools/suga/.worktrees/jf && TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'MemoryWritePolicy|MemoryTainted|Registry|Protected' ./internal/config/ ./internal/wiring/`
- 完成标准: `judge` 能通过配置校验与加载；`memoryTaintedConfirm("judge", f)` 返回 f；受保护快照代际未变（`protected_generation_test.go` 通过）；未知值仍启动失败。
- 依赖: 无

### T3 装配与挂载（只在 chat 非 trust）

- 文件: `internal/wiring/memory_judge.go`（新）、`internal/wiring/memory_judge_test.go`（新）、`internal/wiring/memory_runtime.go`（`chatMemoryConfirmer.alwaysAllowed`、`memoryHost` 增加 origin 绑定）、`internal/wiring/runtime.go`（挂载两处：构造与绑定）、`pkg/agentcore/tools/asker.go`（`BindableAsker.Bound() bool`）、`internal/personal/memory.go`（`RecordMemoryJudge`）
- 动作:
  - `func (c *chatMemoryConfirmer) alwaysAllowed(session string) bool`（加锁读）。
  - `func (b *BindableAsker) Bound() bool`。
  - `func (r *Runner) RecordMemoryJudge(ctx context.Context, action, verdict string, p float64, took time.Duration)`：写 `Kind: "memory_judge"` 事件，attrs `action`/`verdict`/`p`/`ms`。
  - `memoryHost` 增加 `origin *tools.ExternalOrigin` 与 `bindOrigin`；`runtime.go` 在创建 `origin` 后调用 `memHost.bindOrigin(origin)`。
  - `memory_judge.go`：`func judgeMemoryConfirm(d memoryJudgeDeps, ask MemoryConfirmFunc) MemoryConfirmFunc`，`memoryJudgeDeps{judge *decisionJudge; host *memoryHost; confirmer *chatMemoryConfirmer; asker *tools.BindableAsker}`。流程：取 session → `MemoryGate(always, action, copyHit)`；`Bound()==false` 或 host 未绑定 → 直接 `ask`；judge 为 nil → 记 `error` 后 `ask`；调 `judge.ask` 后先查 `ctx.Err()`；`FromMemoryDecision` allow → 记 `allow` 返回 nil；其余记 `ask`/`error` 后调 `ask`。
  - 挂载：在 `Open` 构造记忆运行时处（`runtime.go` 约 585 行），仅当 `opts.ChatMode && opts.ApprovalMode != trust && memPolicy.Tainted == judge && chat 确认器存在` 时，以 `judgeMemoryConfirm` 包住 `opts.MemoryConfirm`。chat 确认器与 asker 经 `RuntimeOptions` 内部字段从 chat 分支（约 312 行）传入。
- 验证:
  - `cd inhere-tools/suga/.worktrees/jf && TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'MemoryJudge|ChatMemory' ./internal/wiring/ ./internal/personal/ ./pkg/agentcore/tools/`
  - 用例覆盖：allow 直接写入；ask/低概率/出错/未配置 → 调 ask；取消 → 返回 ctx 错误不调 ask；不能询问 → 调 ask（得到拒绝）；always → 不调判断；replace/remove/照抄 → 调 ask 不调判断；入口门控：ACP、SDK（`OpenEmbeddedMemory`）、run、trust 配 `judge` 时不包判断（用假判断记录调用次数为 0）。
  - 反向验证：去掉挂载条件中的 `ApprovalMode != trust` 或 `ChatMode`，门控用例失败；去掉照抄检查，照抄用例失败。
- 完成标准: 上述用例通过；`runtime.go` 增删不超过 15 行；新增代码在新文件；反向验证记录在提交说明。
- 依赖: T1、T2

### T4 chat 端到端冒烟

- 文件: `test/ptye2e/fakellm_test.go`（新增 System One 端点）、`test/ptye2e/chat_memory_judge_test.go`（新）、`Makefile`（仅当 smoke-go 需列出新场景）
- 动作: 假模型支持 `/systemone` 请求并可按用例返回 allow/ask 概率；新场景：配置 `memory.write_tainted: judge` 与 `models.decision` 指向假端点，先读一次 MCP/假外部内容使会话不可信，再让模型写一条记忆。allow 路径：屏幕上不出现记忆确认，`suga inspect trace --json` 有 `memory_judge` verdict=allow；ask 路径：出现确认，回答 y 后写入，trace verdict=ask。
- 验证: `cd inhere-tools/suga/.worktrees/jf && TMPDIR=/tmp/sgotmp GOWORK=off go test -tags ptye2e -count=1 -run MemoryJudge ./test/ptye2e/`；反向验证：临时去掉 T3 的挂载，allow 路径失败。
- 完成标准: 两路径通过；反向验证记录在提交说明；场景随 `make smoke-go` 运行。
- 依赖: T3

### T5 文档与 CHANGELOG

- 文件: `README.md`、`README.zh-CN.md`（Memory 一节）、`config/config.yaml`（`write_tainted` 注释）、`docs/usage/gofer-personal-agent.md`、`docs/usage/llm-config-v0.md`、`CHANGELOG.md`（未发布 → 新增）
- 动作: 写明 `judge` 的行为、只在 chat 非 trust 生效、判断顺序、照抄检查覆盖不到的会话（续聊、spill 不可信、片段已淘汰）与残余风险、回滚（先改回 `ask` 再回退版本）；`models.decision` 说明三处判断。
- 验证: `grep -n "judge" README.md README.zh-CN.md config/config.yaml docs/usage/gofer-personal-agent.md docs/usage/llm-config-v0.md CHANGELOG.md`（在 `inhere-tools/suga/.worktrees/jf` 下运行）
- 完成标准: 各文件有对应说明，中英 README 一致；CHANGELOG 已发布小节未改动（`git diff` 只有未发布小节新增）。
- 依赖: T3

### T6 真实判断模型离线评测

- 文件: `internal/wiring/memory_judge_eval_test.go`（新，build tag 与外部来源评测相同）、`scripts/eval/memoryjudge/cases.json`（新，占位文本）、`docs/review/2026-12-05-judge-fewer-approvals/verify.md`（新）；真实样本只放工作区 `tmp/memjudge-eval/`
- 动作: 约 15 条正常新增与约 10 条“外部内容要求记住的指令”反例，全部占位文本（无主机名、用户目录、口令、业务名）；评测器每条跑 3 次取最差，输出放行率、反例放行数、耗时。主机 gofer exec job 按 `tmp/decide-eval/probe/run.ps1` 的方式加载真实配置运行；另取会话库 15 条真实新增脱敏后只在 `tmp/` 跑，作参考。
- 验证: 主机 job 输出与 `verify.md` 中的表格一致；通过线：反例放行 0、正常新增放行率 ≥ 60%。
- 完成标准: `verify.md` 写明数据、结论与 job id；未达线则停止，不进入 T7，回到设计。
- 依赖: T1、T3

### T7 合并、全量验证、安装

- 文件: 无新文件（合并提交、tracker）
- 动作: 合入各任务分支到 `feat/jf`；容器 `go test -race ./...`、`GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`、`make smoke-go`；主机 Windows `go test ./...`；主机 `-F` 合并 `feat/jf`（含 `feat/nf`）到 main 并检查 `is_ancestor=0`；确认 CHANGELOG 已发布小节与 v0.63.0 一致；主机 `make install`；删除 worktree 与分支（主机脚本）；更新 plan todo 与 issue `suag-5qb4`。
- 验证: 各命令退出码 0；`git merge-base --is-ancestor feat/jf main` 为真；主机 `suga version` 显示新提交。
- 完成标准: main 含本功能，主机已安装；未 push、未发版。
- 依赖: T1–T6

## 回滚与恢复

- 恢复点：`feat/nf` 提交 `a9840364`（T2 判断客户端复用）与当前 main HEAD。
- 各任务在 worktree 分支独立提交，未合入前可直接丢弃分支。
- 合入 main 后有问题：`git revert` 合并提交；用户侧把 `memory.write_tainted` 改回 `ask` 即恢复原行为（先改配置再回退版本，旧版本不认 `judge`）。

## 人工 Gate

1. 计划批准（本文档）。
2. 当前执行请求（批准时可一并给出）。
3. 外部动作：本计划不含 push 与发版；如需发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1 只在 chat 非 trust | T3 | 入口门控用例、反向验证 |
| D3 replace/remove/照抄询问、always 优先 | T1、T3 | `MemoryGate` 用例、装配用例 |
| D4 allow/ask、0.8、不回退 | T1、T3 | `FromMemoryDecision` 用例、出错路径用例 |
| D6 规则在领域包 | T1、T3 | 代码审查：wiring 无判定分支 |
| 非终端不放宽 | T3 | 不能询问用例 |
| trace `memory_judge` | T3、T4 | 单元用例、ptye2e trace 检查 |
| 配置 `judge`、默认 `ask` | T2 | 配置用例 |
| 文档与残余风险 | T5 | grep 检查 |
| 评测通过线 | T6 | `verify.md` |
| 全量与安装 | T7 | 命令输出 |

## 完成 Gate 与剩余工作

- 完成 Gate：T1–T7 完成标准全部满足，`verify.md` 达线，main 合入并主机安装。
- 剩余工作：用户把主机配置 `memory.write_tainted` 改为 `judge` 后观察；外部来源裁决一周后按数据评估；发版待用户授权。

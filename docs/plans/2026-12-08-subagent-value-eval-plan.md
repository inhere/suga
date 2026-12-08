<!-- template_id: plan; template_version: 1.3.1 -->
# 子 agent 价值评测实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿，消费已批准设计 0.4（Q1=A，追加 hy4-flash 组） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：按设计 0.4 给 `scripts/eval` 加父/子分开的指标、加 3 个多轮任务与 4 个 variant，预跑后完整评测，按事先判据写报告。
- scope freeze：只改 `scripts/eval`（含 `README.md`）、新增 `docs/research/` 报告；不改 suga 本体；报告的建议项只开 issue。
- 暴露度：Full（同设计）。review budget：两轴各一轮，有 `CORE_BLOCKING` 时修订后一轮闭合确认；建 ledger。

## 目标与完成定义

1. 结果行有设计方案 1 的全部字段（`parent_*`、`turn_context`、`turn_parent_prompt`、`turn_has_compact`、`agent_calls`、`child_prompt_tokens`、`child_calls`、`usage_gap`、`post_agent_reads`、`post_agent_reads_rootless`、`parent_read_calls`）；没有父 trace 时这些字段为 null 或缺省，现有字段与 `compare.md` 现有列逐字不变。
2. `compare.md` 的 variant 总览在有新字段时多出设计列出的列（中位数与最小–最大）。
3. 任务 `multi-survey-fix-glob`、`multi-survey-model-type`、`multi-module-qa` 可运行，判分在各自 ref 上经核实；variant 目录 `scripts/eval/variants/subagent-value/{off,on,on-cheap,on-cheap-hy}` 就绪，`on-hint` 按规则备用。
4. 预跑、完整评测在主机完成；报告 `docs/research/<完成日期>-subagent-value-report.md` 按判据给出分级结论；建议项开 issue；`suag-cwyp` 关闭。
5. 容器 `go vet ./scripts/eval/`、`go test -race -count=1 ./scripts/eval/`，主机 Windows `go test -count=1 ./scripts/eval/` 通过；不 push、不发版。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）`scripts/eval/` 与 `docs/research/`。
- 排除：suga 本体（`cmd/`、`internal/`、`pkg/`）；盲评；push、发版。
- 授权：本地提交为默认授权；**本计划批准即授权 T3 预跑与 T4 完整评测的真实模型调用**（主机，`--config-from ~/.suga`），按设计的成本停止条件执行。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-08-subagent-value-eval-design.md` 0.4，用户 2026-12-08 原话“再加上 hy4-flash 他比 ds v4.1 更便宜，cmdc oc-go 里都有；批准 cwyp 设计 0.3（Q1=A）”。
- 设计评审：`docs/review/2026-12-08-subagent-value-eval/`（两轴两轮，ledger `review-ledger.json`）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 读父/子会话 trace | `runCmd(... "inspect","trace",sid,"--json")` 已用于 `firstMainCall`（`scripts/eval/trace.go:21`） | 是 | 新解析函数复用同一取 trace 调用 | OWNER_EXTENSION | none | 同一文件族内扩展 |
| CAP-02 | 多轮、仓库模式、variant、repeat | `scripts/eval` 现有 `prompts`、`repo`、`acceptance`、`--variant`、`--repeat` | 是 | 无 | DIRECT_REUSE | none | 无 |
| CAP-03 | 汇总列 | `compare.md` 生成（`compare.go`）、`cachebucket.go` 先例 | 是 | 增列 | OWNER_EXTENSION | none | 无 |
| CAP-04 | 端到端测试 | `TestVariantEndToEnd`（`variant_test.go`，假 suga 二进制 + `runTaskSet`） | 是 | 假二进制按会话输出 trace | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NM-01 | CAP-01 | `scripts/eval/subagent_metrics.go`（同包新文件） | `trace.go`（68 行，只有首调用与故障耗时）、`main.go`（840 行） | 无按回合/工具事件解析 | 放进 `main.go` 会逼近 1000 行上限 | 单文件行数（AGENTS.md） | `scripts/eval` 包内，随评测运行器 | 若后续合并进 `trace.go` 直接移动 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- 运行目录：worktree `.worktrees/ve`（相对 suga Git root，主机建，分支 `feat/value-eval`）；容器 Go 命令前加 `TMPDIR=/tmp/sgotmp GOWORK=off`；git 单条命令前缀 `--git-dir`/`--work-tree`，不 export。评测（T3、T4）在主机该 worktree 根运行（仓库模式要求在 suga 仓库根执行）。
- workspace baseline（计划提交时，branch `main`）：HEAD `1491367e`；`git status --short` 为空。实施基线以建 worktree 时 main HEAD 为准。
- 评测二进制：主机在 worktree 根 `go build -o tmp/smoke/suga.exe ./cmd/suga`（即 main 当前代码）。
- fail-closed：预跑中 trace 缺 `turn_id`/`child_session_id`/`attrs.target` 任一（设计“待预跑核实”项）即停，回到设计；`usage_gap` 普遍超过 1% 即停查口径；单次运行提示量超过 2M 即停交给用户。

## 波次与依赖

- 波次 1：T1（sonnet）与 T2（suga command-code）并行（文件不重叠：T1 改 `.go`，T2 只加 `testdata/tasks/`、`variants/`）；波次末：`go vet ./scripts/eval/`、`go test -race -count=1 ./scripts/eval/`、主机 Windows `go test -count=1 ./scripts/eval/`。
- 波次 2（我）：T3 预跑 → T4 完整评测 → T5 报告与收尾。

## 任务

### T1 父/子分开的指标与汇总列

- 文件: 新 `scripts/eval/subagent_metrics.go`（+ `_test.go`）；`main.go`（结果字段与调用，仅增量）；`compare.go`（汇总列）；`variant_test.go`（假二进制扩展）；`README.md`（新字段说明）。
- 动作:
  - 每回合：`runTask`（`main.go:318`）逐轮 `suga run` 之后取父会话 trace，本轮新出现的 `turn_id` 归入该轮（设计“回合”定义）；回合无 ok model 事件时该轮值为 null；回合内有 `purpose=compact` 的 model 事件时 `turn_has_compact[i]=true`。
  - 任务结束：父 trace 全部 model 事件求 `parent_*`（`input_tokens` 为提示量，`parent_compact_tokens` 单列）；`agent` 工具事件计 `agent_calls`，按 `child_session_id` 去重逐个取子会话 trace，求 `child_prompt_tokens`、`child_calls`；`usage_gap` = stats 的 `input+cache_read+cache_write` −（父+子提示量）。
  - 复查：父会话每次 `agent` 工具事件之后、同一 `turn_id` 内的读/搜工具事件（`file_read`、`file_grep`、`file_find`、`file_list`、`file_symbols`、`file_refs`），其 `attrs.target` 与该子会话读/搜事件的 `attrs.target` 重叠（相同或目录前缀，统一 `/` 分隔）计入 `post_agent_reads`；父事件无 `target` 时按工作区根计入，并计入 `post_agent_reads_rootless`；`parent_read_calls` 为父会话全部读/搜事件数。
  - `compare.md`：有任一结果带新字段时，variant 总览追加列：后续回合父提示量（`turn_parent_prompt[1:]` 之和）、末回合上下文、总提示量、`cost_usd`、`agent_calls`、`post_agent_reads`、子会话占比，各为“中位数（最小–最大）”。无新字段时输出逐字不变。
- 验证（运行目录 `.worktrees/ve`）: `go test -count=1 -run 'TestSubagentMetrics|TestTurnSplit|TestPostAgentReads|TestVariantEndToEnd|TestCompareMdUnchangedWithoutSubagentFields' ./scripts/eval/`。用例：回合切分（含无 ok 事件、含压缩）、子会话求和与去重、`usage_gap` 口径、路径重叠（相同、前缀、无 target、不同子会话）；`TestVariantEndToEnd` 扩展假二进制按会话 id 输出父/子 trace，经 `run([]string{...})` 入口（GR110）断言 `results.jsonl` 新字段与 `compare.md` 新列；旧结果 `compare.md` 逐字不变（以改动前生成的 golden 比对）。反向验证：去掉路径重叠判断（全部计入），`TestPostAgentReads` 失败。
- 完成标准: 上述用例通过；`main.go` ≤1000 行。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T2 任务与 variant

- 文件: `scripts/eval/testdata/tasks/{multi-survey-fix-glob,multi-survey-model-type,multi-module-qa}/task.yaml`（仓库任务的验收目录照抄对应 `repo-*` 任务）；`scripts/eval/variants/subagent-value/{off,on,on-cheap,on-cheap-hy,on-hint}/`；`README.md` 一节。
- 动作:
  - 三个任务按设计方案 2 写提示词（不提子 agent，后一轮追问前一轮答案）。`multi-survey-fix-glob` 用 ref `f1676ff` 与 `repo-fix-glob` 的验收；`multi-survey-model-type` 用 `repo-feat-model-type` 的 ref `6f792b6` 与验收；`multi-module-qa` 用 ref `v0.64.0`。
  - 每个 `answer_contains` 的期望值必须在对应 ref 上核实：`git grep -n '<期望值>' <ref> -- '*.go'` 有命中；对 `multi-module-qa` 另确认 `git grep -n '<期望值>' <ref> -- '*.md'` 无命中（答案不在文档里）。核实命令与输出写进任务目录的 `VERIFY.md`。
  - variant：`off`（`agents: {enabled: false}`）、`on`（空 `config.yaml`）、`on-cheap`（`agents: {model: opencode-go/deepseek-v4.1-flash}`）、`on-cheap-hy`（`agents: {model: opencode-go/hy4-flash}`）、`on-hint`（`workspace/AGENTS.md` 一句“大范围调研先派 explore 子 agent，报告就是结果”）。
- 验证: 新增 `TestValueEvalTasksLoad`（`task_test.go`，加载三个新任务与五个 variant 目录，断言 ref、轮次数与 `agents` 配置）；`go test -count=1 -run 'TestValueEvalTasksLoad' ./scripts/eval/`；`VERIFY.md` 每条期望值有 `*.go` 命中、`multi-module-qa` 的无 `*.md` 命中。
- 完成标准: 上述通过；我逐条复核 `VERIFY.md`。
- 依赖: 无（与 T1 并行）。
- 推荐执行者: suga（command-code deepseek-v4.1-flash）。

### T3 预跑

- 文件: 无（输出 `tmp/eval/value-pre/`，不入库）。
- 动作与命令（主机，worktree 根）：`go build -o tmp/smoke/suga.exe ./cmd/suga`；对 `multi-module-qa` 与 `multi-survey-fix-glob` 各跑一次：`go run ./scripts/eval --task <任务> --config-from %USERPROFILE%\.suga --variant scripts/eval/variants/subagent-value/off --variant .../on --variant .../on-cheap --variant .../on-cheap-hy --out tmp/eval/value-pre/<任务>`。
- 验证: 读 `results.jsonl`：新字段非空、`usage_gap` 绝对值 ≤ 总提示量 1%、`cost_usd>0`（为 0 的 variant 记下，判据改比提示量）；抽一个 `on` 运行的父 trace 核对 `turn_id`、`child_session_id`、`attrs.target` 存在；`on` 组 `agent_calls` 平均 < 1 时 T4 加 `on-hint`；单次提示量 > 2M 时停下交给用户。
- 完成标准: 以上核对写进 `suag-cwyp` 评论。
- 依赖: T1、T2 合入 worktree。

### T4 完整评测

- 动作与命令（主机）：对 4 个任务（3 个新任务 + `explore-callers`）各一次 `go run ./scripts/eval --task <任务> --config-from %USERPROFILE%\.suga <各 variant> --repeat 3 --timeout 30m --out tmp/eval/value-full/<任务>`，任务之间顺序执行；第一个任务完成后抽查一个 `on-cheap-hy` 运行的 trace。
- 验证: 每个任务的 `compare.md` 存在；失败/超时的运行记下原因（运行器错误重跑一次，模型失败不重跑）。
- 完成标准: 4 个任务结果齐全。
- 依赖: T3。

### T5 报告与收尾

- 文件: `docs/research/<完成日期>-subagent-value-report.md`；`CHANGELOG.md` 不涉及（`scripts/eval` 不进发布产物，按既有惯例不记）。
- 动作: 按设计方案 5 的判据逐任务、逐 variant 给分级结论；列中位数与范围、回合上下文曲线、复查频率、`usage_gap` 超 1% 的运行、成本与耗时、主模型与价格缺失说明；建议项各开 issue（`gofer issue create … -l suga`）；合并 `feat/value-eval`（先提交 tracker，确认 `merge_rc=0` 与 `is_ancestor=0` 后单独清理）。
- 验证: 报告每个结论可追溯到 `tmp/eval/value-full/*/results.jsonl` 的数值（报告附各表的生成命令）。
- 完成标准: 报告与 issue 就绪，`suag-cwyp` 关闭，plan todo T06 done。
- 依赖: T4。

## 回滚与恢复

- T1、T2 各自独立提交，可单独 revert；评测输出在 `tmp/`，不入库。
- 恢复点：每个任务的最后提交；T4 中断时按任务粒度重跑未完成的任务；进度记在 plan `plan-2612081114-4e179b` 的 T06 todo 评论。

## 人工 Gate

- 本计划批准后才开始 T1；批准同时授权 T3、T4 的真实模型运行。
- 预跑触发停止条件时回到用户。
- push、发版需另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 方案 1 父/子指标、回合、子会话、`usage_gap`、复查 | T1 | T1 用例与反向验证、T3 核对 |
| 方案 1 `compare.md` 新列、旧输出不变 | T1 | `TestVariantEndToEnd`、`TestCompareMdUnchangedWithoutSubagentFields` |
| 方案 2 三个多轮任务、防泄露、判分核实 | T2 | `VERIFY.md`、`TestValueEvalTasksLoad` |
| 方案 3 / Q1=A / 0.4 追加 variant | T2 | `TestValueEvalTasksLoad` |
| 方案 4 预跑、`on-hint` 规则、停止条件 | T3 | T3 核对记录 |
| 方案 4 完整跑与中途抽查 | T4 | 结果齐全、抽查记录 |
| 方案 5 判据与分级、方案 6 报告 | T5 | 报告可追溯 |
| D1 不强制派发 | T2 | 提示词评审（不含子 agent 字样） |
| D2 子会话逐个读 trace | T1 | 子会话求和用例 |
| D3 不改本体 | 全部 | `git diff --stat` 只含 `scripts/eval/`、`docs/` |
| D4 不做盲评 | T3、T4 | 命令不带 `--judge` |

## 完成 Gate 与剩余工作

- 完成：T1–T5 完成标准满足。
- 剩余：报告建议项的 issue；设计 deferred（定义派发评测、非 suga 对照）保持 deferred。

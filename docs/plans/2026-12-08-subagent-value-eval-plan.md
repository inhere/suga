<!-- template_id: plan; template_version: 1.3.1 -->
# 子 agent 价值评测实施计划

> 状态：Draft 0.2 / 已批准（用户 2026-12-08 原话“批准 cwyp 计划 0.2，评测累计上限 60M”；含第 1 轮后未复核修订，已于 Gate 披露；授权 T3/T4 真实模型运行，累计 ≤60M、单次 ≤2M）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿，消费已批准设计 0.4（Q1=A，追加 hy4-flash 组） |
| 0.2 | 2026-12-08 | Claude | 第 1 轮两轴均 PASS（无 CORE_BLOCKING）后的**未复核修订**：T4 按（任务, variant）拆成 gofer job，单 job ≤5400s，跨 variant 用 `eval compare` 对比（P-1）；新任务显式 `timeout: 25m`、命令带 `--timeout 25m`（P-2）；防泄露查全部非 Go 文件与提示词、期望值最短 8 字符（P-3）；假二进制带计数状态（P-4）；命令写进 `.cmd` 脚本给出真实路径（P-5、PM-6）；CAP-01 写明父 trace 复用 `runTask` 已取的结果（PM-1）；baseline 与 expected symbols（PM-2）；累计提示量上限与 T4 停止条件（PM-3）；共享文件归属（PM-4）；D3 校验含 tracker（PM-5） |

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
- 授权：本地提交为默认授权；**本计划批准即授权 T3 预跑与 T4 完整评测的真实模型调用**（主机，配置来源为用户主目录下 `.suga`），上限：T3+T4（含重跑）累计提示量 ≤ **60M**（批准语句点名该上限，用户可改），单次运行 ≤ 2M；触及任一上限即停交给用户。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-08-subagent-value-eval-design.md` 0.4，用户 2026-12-08 原话“再加上 hy4-flash 他比 ds v4.1 更便宜，cmdc oc-go 里都有；批准 cwyp 设计 0.3（Q1=A）”。
- 设计评审：`docs/review/2026-12-08-subagent-value-eval/`（两轴两轮，ledger `review-ledger.json`）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 读父/子会话 trace | `runTask` 已取父会话 trace（`runCmd(... "inspect","trace",sid,"--json")`，`main.go:438`，供 `firstMainCall`/`providerFaultMs` 解析）；`probe.go:155` 同样取 trace | 是 | 父会话直接复用 `runTask` 已取的 trace，只为子会话新增取数；新解析函数放同包新文件 `subagent_metrics.go`（同一 owner `scripts/eval` 包，不是新 Module；`main.go` 已 840 行，避免逼近 1000 行上限） | OWNER_EXTENSION | none | 同一文件族内扩展 |
| CAP-02 | 多轮、仓库模式、variant、repeat | `scripts/eval` 现有 `prompts`、`repo`、`acceptance`、`--variant`、`--repeat` | 是 | 无 | DIRECT_REUSE | none | 无 |
| CAP-03 | 汇总列 | `compare.md` 生成（`compare.go`）、`cachebucket.go` 先例 | 是 | 增列 | OWNER_EXTENSION | none | 无 |
| CAP-04 | 端到端测试 | `TestVariantEndToEnd`（`variant_test.go`，假 suga 二进制 + `runTaskSet`） | 是 | 假二进制按会话输出 trace | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- 运行目录：worktree `.worktrees/ve`（相对 suga Git root，主机建，分支 `feat/value-eval`）；容器 Go 命令前加 `TMPDIR=/tmp/sgotmp GOWORK=off`；git 单条命令前缀 `--git-dir`/`--work-tree`，不 export。评测（T3、T4）在主机该 worktree 根运行（仓库模式要求在 suga 仓库根执行）。主机命令一律写进 WP `tmp/suga-ve/*.cmd`（cmd 批处理，`%USERPROFILE%` 在脚本内展开），由 `gofer job run … -a exec --runner local -- cmd /c <脚本>` 执行。
- workspace baseline（计划提交时，suga Git root，branch `main`）：HEAD 为本计划所在提交（`git log -1 -- docs/plans/2026-12-08-subagent-value-eval-plan.md`）；`git status --short` 只有 `?? docs/review/2026-12-08-subagent-value-eval-plan/`（本计划评审报告，随下一次计划提交入库，in-scope）。实施基线以建 worktree 时 main HEAD 为准，记入 progress；worktree 开始时须干净。
- expected paths/symbols：`scripts/eval/main.go` `runTaskSet`（:276）、`runTask`（:318）、取父 trace（:438）、`Result`（`FirstUncached`、`CostUSD`）；`trace.go` `traceCall`、`firstMainCall`；`compare.go`（`compare.md` 生成）；`variant_test.go` `TestVariantEndToEnd` 与假二进制；`task.go` `effectiveTimeout`（任务 `timeout` 优先于 `--timeout`，:229-234）；`compare_cmd.go` `runCompare`（`eval compare <基线目录> <候选目录>`）。
- 评测二进制：主机在 worktree 根 `go build -o tmp/smoke/suga.exe ./cmd/suga`（即 main 当前代码）。
- fail-closed：预跑中 trace 缺 `turn_id`/`child_session_id`/`attrs.target` 任一（设计“待预跑核实”项）即停，回到设计；预跑运行中超过 1/5 的 `usage_gap` 绝对值超过该运行总提示量 1% 即停查口径；单次运行提示量超过 2M 或累计超过 60M 即停交给用户。

## 波次与依赖

- 波次 1：T1（sonnet）与 T2（suga command-code）并行。文件归属：T1 独占全部 `.go` 文件与 `README.md`；T2 只加 `testdata/tasks/multi-*/` 与 `variants/subagent-value/`（不改 `.go`、不改 README）；任务加载测试 `TestValueEvalTasksLoad` 与 README 的任务/variant 一节由我在 T1、T2 都完成后于波次末补（T2b）。波次末：`go vet ./scripts/eval/`、`go test -race -count=1 ./scripts/eval/`、主机 Windows `go test -count=1 ./scripts/eval/`。
- 波次 2（我）：T3 预跑 → T4 完整评测 → T5 报告与收尾。

## 任务

### T1 父/子分开的指标与汇总列

- 文件: 新 `scripts/eval/subagent_metrics.go`（+ `_test.go`）；`main.go`（结果字段与调用，仅增量）；`compare.go`（汇总列）；`variant_test.go`（假二进制扩展）；`README.md`（新字段说明）。
- 动作:
  - 每回合：`runTask`（`main.go:318`）逐轮 `suga run` 之后取父会话 trace，本轮新出现的 `turn_id` 归入该轮（设计“回合”定义）；回合无 ok model 事件时该轮值为 null；回合内有 `purpose=compact` 的 model 事件时 `turn_has_compact[i]=true`。
  - 任务结束：父 trace 全部 model 事件求 `parent_*`（`input_tokens` 为提示量，`parent_compact_tokens` 单列）；`agent` 工具事件计 `agent_calls`，按 `child_session_id` 去重逐个取子会话 trace，求 `child_prompt_tokens`、`child_calls`；`usage_gap` = stats 的 `input+cache_read+cache_write` −（父+子提示量）。
  - 复查：父会话每次 `agent` 工具事件之后、同一 `turn_id` 内的读/搜工具事件（`file_read`、`file_grep`、`file_find`、`file_list`、`file_symbols`、`file_refs`），其 `attrs.target` 与该子会话读/搜事件的 `attrs.target` 重叠（相同或目录前缀，统一 `/` 分隔）计入 `post_agent_reads`；父事件无 `target` 时按工作区根计入，并计入 `post_agent_reads_rootless`；`parent_read_calls` 为父会话全部读/搜事件数。
  - `compare.md`：有任一结果带新字段时，variant 总览追加列：后续回合父提示量（`turn_parent_prompt[1:]` 之和）、末回合上下文、总提示量、`cost_usd`、`agent_calls`、`post_agent_reads`、子会话占比，各为“中位数（最小–最大）”。无新字段时输出逐字不变。
- 验证（运行目录 `.worktrees/ve`）: `go test -count=1 -run 'TestSubagentMetrics|TestTurnSplit|TestPostAgentReads|TestVariantEndToEnd|TestCompareMdUnchangedWithoutSubagentFields' ./scripts/eval/`。用例：回合切分（含无 ok 事件、含压缩）、子会话求和与去重、`usage_gap` 口径、路径重叠（相同、前缀、无 target、不同子会话）；`TestVariantEndToEnd` 扩展假二进制（带计数文件：第 n 次 `run` 后 `inspect trace` 只输出前 n 个回合的事件；按会话 id 区分父/子 trace），经 `run([]string{...})` 入口（GR110）断言 `results.jsonl` 新字段与 `compare.md` 新列；旧结果 `compare.md` 逐字不变（以改动前生成的 golden 比对）。反向验证：去掉路径重叠判断（全部计入），`TestPostAgentReads` 失败。
- 完成标准: 上述用例通过；`main.go` ≤1000 行。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T2 任务与 variant

- 文件: `scripts/eval/testdata/tasks/{multi-survey-fix-glob,multi-survey-model-type,multi-module-qa}/`（`task.yaml`、`VERIFY.md`，仓库任务的验收目录照抄对应 `repo-*` 任务）；`scripts/eval/variants/subagent-value/{off,on,on-cheap,on-cheap-hy,on-hint}/`。
- 动作:
  - 三个任务按设计方案 2 写提示词（不提子 agent，后一轮追问前一轮答案），每个 `task.yaml` 显式写 `timeout: 25m`。`multi-survey-fix-glob` 用 ref `f1676ff` 与 `repo-fix-glob` 的验收；`multi-survey-model-type` 用 `repo-feat-model-type` 的 ref `6f792b6` 与验收；`multi-module-qa` 用 ref `v0.64.0`。
  - 每个 `answer_contains` 的期望值必须在对应 ref 上核实：`git grep -n '<期望值>' <ref> -- '*.go'` 有命中；对 `multi-module-qa` 另确认 `git grep -n '<期望值>' <ref> -- . ':!*.go'` 无命中（答案不在文档、配置、测试数据等非 Go 文件里），且期望值不出现在任何一轮提示词中；期望值至少 8 个字符且不是常见英文单词（避免子串误判）。核实命令与输出写进任务目录的 `VERIFY.md`。
  - variant：`off`（`agents: {enabled: false}`）、`on`（空 `config.yaml`）、`on-cheap`（`agents: {model: opencode-go/deepseek-v4.1-flash}`）、`on-cheap-hy`（`agents: {model: opencode-go/hy4-flash}`）、`on-hint`（`workspace/AGENTS.md` 一句“大范围调研先派 explore 子 agent，报告就是结果”）。
- 验证: `VERIFY.md` 每条期望值有 `*.go` 命中，`multi-module-qa` 的非 Go 文件无命中、提示词不含、长度 ≥8；任务可加载由 T2b 的测试覆盖。
- 完成标准: 上述通过；我逐条复核 `VERIFY.md`。
- 依赖: 无（与 T1 并行）。
- 推荐执行者: suga（command-code deepseek-v4.1-flash）。

### T2b 任务加载测试与 README（波次末，我）

- 文件: `scripts/eval/task_test.go`、`scripts/eval/README.md`。
- 动作: 新增 `TestValueEvalTasksLoad`：加载三个新任务与五个 variant 目录，断言 ref、轮次数、`timeout` 为 25m、各 variant 的 `agents` 配置；README 加“子 agent 价值评测”一节（任务、variant、新字段的用法）。
- 验证: `go test -count=1 -run 'TestValueEvalTasksLoad' ./scripts/eval/`；随后波次末检查。
- 完成标准: 用例通过；波次末检查通过。
- 依赖: T1、T2。

### T3 预跑

- 文件: 无（输出 `tmp/eval/value-pre/`，不入库）。
- 动作与命令（主机，worktree 根）：脚本 `tmp/suga-ve/pre.cmd`（WP 下）内容：`cd /d <WP>\inhere-tools\suga\.worktrees\ve`、`go build -o tmp\smoke\suga.exe .\cmd\suga`，然后对 `multi-module-qa` 与 `multi-survey-fix-glob` 各执行 `go run ./scripts/eval --bin tmp/smoke/suga --task <任务> --config-from %USERPROFILE%\.suga --timeout 25m --variant scripts/eval/variants/subagent-value/off --variant scripts/eval/variants/subagent-value/on --variant scripts/eval/variants/subagent-value/on-cheap --variant scripts/eval/variants/subagent-value/on-cheap-hy --out tmp/eval/value-pre/<任务>`；两个任务各提交一个 gofer job（`--timeout 5400`）。
- 验证: 读 `results.jsonl`：新字段非空、`usage_gap` 绝对值 ≤ 总提示量 1%、`cost_usd>0`（为 0 的 variant 记下，判据改比提示量）；抽一个 `on` 运行的父 trace 核对 `turn_id`、`child_session_id`、`attrs.target` 存在；`on` 组 `agent_calls` 平均 < 1 时 T4 加 `on-hint`；单次提示量 > 2M 时停下交给用户。
- 完成标准: 以上核对写进 `suag-cwyp` 评论。
- 依赖: T1、T2 合入 worktree。

### T4 完整评测

- 动作与命令（主机）：按（任务, variant）拆成 16 个 gofer job（4 任务 × 4 variant，追加 `on-hint` 时每任务再加 1 个），每个 job 运行脚本 `tmp/suga-ve/full-<任务>-<variant>.cmd`：`go run ./scripts/eval --bin tmp/smoke/suga --task <任务> --config-from %USERPROFILE%\.suga --timeout 25m --variant scripts/eval/variants/subagent-value/<variant> --repeat 3 --out tmp/eval/value-full/<任务>/<variant>`；job `--timeout 5400`（3 次 × ≤25m 在上限内）。同一任务的 4 个 job 可并行，任务之间顺序执行；第一个任务完成后抽查一个 `on-cheap-hy` 运行的 trace，并累计已用提示量。
- 停止条件：累计提示量（各 `results.jsonl` 的 stats 提示量之和，含 T3）将超过 60M，或任一运行超过 2M，停下交给用户；运行器错误的运行重跑一次（计入累计），模型失败不重跑；job 超时的（任务, variant）记下，不自动重跑。
- 验证: 每个（任务, variant）的 `results.jsonl` 有 3 行、`compare.md` 存在；跨 variant 对比用 `go run ./scripts/eval compare tmp/eval/value-full/<任务>/off tmp/eval/value-full/<任务>/<variant> --report tmp/eval/value-full/<任务>/compare-off-vs-<variant>.md`。
- 完成标准: 4 个任务 × 各 variant 结果与对比报告齐全，或停止条件已触发并记录。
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
- 2026-12-08 预跑触发单次上限（问答任务单次 2.0–3.3M）后交回用户；用户原话“cwyp 选 A：累计 90M、单次 4M”：上限改为累计 ≤90M、单次 ≤4M，每组仍跑 3 次；本节与前文 60M/2M 以此为准。
- 2026-12-08 修复后验证运行单次 4.17M 再次触发后交回用户；用户原话“cwyp 单次上限选 A：6M，累计 90M；这次改用 cmdc 的模型”：单次上限改为 6M（防失控），累计 90M，每个任务跑完核对累计、预计超出即停；`on-cheap`/`on-cheap-hy` 的子 agent 模型改为 `command-code/deepseek-v4.1-flash`、`command-code/hy4-flash`（主模型不变）。
- 2026-12-09 完整评测问答任务 `on-cheap-hy` 一次运行 6.25M（子 agent 5.15M）触发单次上限后交回用户；用户原话“cwyp 选 A：继续剩下三个任务，累计 90M”：该次结果照常计入并在报告中标出，继续其余三个任务，单次 6M、累计 90M 不变。
- 预跑触发停止条件时回到用户。
- push、发版需另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 方案 1 父/子指标、回合、子会话、`usage_gap`、复查 | T1 | T1 用例与反向验证、T3 核对 |
| 方案 1 `compare.md` 新列、旧输出不变 | T1 | `TestVariantEndToEnd`、`TestCompareMdUnchangedWithoutSubagentFields` |
| 方案 2 三个多轮任务、防泄露、判分核实 | T2、T2b | `VERIFY.md`、`TestValueEvalTasksLoad` |
| 方案 3 / Q1=A / 0.4 追加 variant | T2、T2b | `TestValueEvalTasksLoad` |
| 方案 4 预跑、`on-hint` 规则、停止条件与累计上限 | T3、T4 | T3 核对记录、T4 累计记录 |
| 方案 4 完整跑与中途抽查 | T4 | 结果齐全、抽查记录 |
| 方案 5 判据与分级、方案 6 报告 | T5 | 报告可追溯 |
| D1 不强制派发 | T2 | 提示词评审（不含子 agent 字样） |
| D2 子会话逐个读 trace | T1 | 子会话求和用例 |
| D3 不改本体 | 全部 | `git diff --stat main..feat/value-eval` 只含 `scripts/eval/`、`docs/`、`.gofer/tracker/` |
| D4 不做盲评 | T3、T4 | 命令不带 `--judge` |

## 完成 Gate 与剩余工作

- 完成：T1–T5 完成标准满足。
- 剩余：报告建议项的 issue；设计 deferred（定义派发评测、非 suga 对照）保持 deferred。

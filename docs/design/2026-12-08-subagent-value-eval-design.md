<!-- template_id: design; template_version: 1.2.0 -->
# 子 agent 价值评测设计

> 状态：Draft 0.4 / 已批准（用户 2026-12-08 原话“再加上 hy4-flash 他比 ds v4.1 更便宜，cmdc oc-go 里都有；批准 cwyp 设计 0.3（Q1=A）”：Q1=A，并按用户要求增加 hy4-flash 子模型组，即 0.4；0.3 为第 2 轮后未复核修订，已于 Gate 披露）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿：issue `suag-cwyp`，用户 2026-12-08 原话“cwyp 开始设计” |
| 0.2 | 2026-12-08 | Claude | 第 1 轮两轴评审（spec BLOCKED、standards PASS）修订：子会话用量改为按 `child_session_id` 逐个读子会话 trace 求和，父/子统一用含缓存的提示量、父侧取全部 model 事件，stats 总量只作校验（S-1）；复查调用只算与子 agent 读过路径重叠的读，另附可比的读调用总数（S-2）；回合对齐按每次 `suga run` 新增的 `turn_id`，缺失写 null、标注回合内压缩（S-3）；去掉盲评（S-4）；任务轮次改为相互依赖、主指标改为后续回合父提示量与 `cost_usd`，预跑派发不足时自动加 `on-hint`（S-5，原 Q1 改为规则）；中位数与范围、事先写好判据与结论分级（S-6）；问答任务 ref 取 `v0.64.0` 并在其上核实答案（S-7）；暴露度如实判为 Full（M-1、M-2）；收回过度的事实表述（M-3）；GR110 按原意引用并安排分发测试（M-4）；新解析放 `trace.go`/新文件（M-5） |
| 0.3 | 2026-12-08 | Claude | 第 2 轮两轴均 PASS 后的**未复核修订**：复查的路径改用工具事件结构化的 `attrs.target`（`arg` 是截断摘要），无 path 的搜索按工作区根计并单列（R2-1）；成本缺价格（`cost_usd` 为 0）时判据只比较提示量，预跑核对（R2-2）；`usage_gap` 超总量 1% 的运行标注（R2-3）；补“倾向有害”条件（R2-4）；trace 字段的出处改为实际核对的导出文件，并列入预跑核对项（N-1） |
| 0.4 | 2026-12-08 | Claude | 用户批准时追加：variant `on-cheap-hy`（`agents.model: opencode-go/hy4-flash`，与 `on-cheap` 同一 provider，只换模型）；Q1=A 定为 `opencode-go/deepseek-v4.1-flash`；运行数与成本估计相应更新 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：用多轮、相互依赖的真实模型评测回答“子 agent 值不值得开”：开/关子 agent 时父会话的上下文大小、后续回合成本、总成本、正确率，父会话复查子 agent 报告的频率；并评估 `agents.model` 配成便宜模型的效果。
- scope freeze：只改评测运行器 `scripts/eval`（新指标、新任务、variant 样例）与写评测报告；**不改 suga 本体**（工具描述、系统提示词、默认值）。评测结论若要求改本体，另开 issue。
- 暴露度：Full。正向事实：suga 仓库公开、有 GitHub release 与多个 `v0.x` tag（`release.yml`）。评测运行器本身不进入发布产物（`Makefile` `MAIN_DIR := ./cmd/suga`，`build-all` 只构建该入口），结果文件只由同目录 `compare` 子命令读取；运行时把 `--config-from` 目录的 `.env` 读进子进程环境（已有机制，不复制文件、不写进结果）；revert 即可恢复。
- review budget：两轴（spec、standards）评审，建 ledger；本轮 spec 有 `CORE_BLOCKING`，修订后做第 2 轮闭合确认。停止条件：第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户。

## 背景与目标

issue `suag-cwyp`（2026-10-13）：单轮评测 `explore-callers`（`docs/design/2026-10-13-subagents-design.md:170-185`）里，开启子 agent 时两组都 2/2，但窄任务下总 token 与耗时更高（138–172k 对 64k，52s 对 27s）；子 agent 倾向读完全部文件，父会话拿到报告后仍会复查。子 agent 的价值在于父会话上下文更小（该例父会话末次输入约 20k，子 agent 自身到 68k），单轮评测反映不出来。待做：

1. 多轮或大范围探索评测，对比开/关子 agent 时父会话的上下文大小、后续回合成本与总成本；
2. 观察父会话复查报告的频率；
3. 评估 `agents.model` 配成更便宜模型时的效果。

用户可见结果：一份评测报告（`docs/research/`），按事先写好的判据给出“默认开/关、什么任务值得派、便宜子模型是否可用”的分级结论与数据；评测运行器多出父/子分开的指标，以后改子 agent 相关提示词时可复跑同一套任务。

## 名词

- 父会话：用户直接对话的会话；子会话：`agent` 工具起的子 agent 会话。
- 提示量：一次模型调用的提示 token，含缓存读写（trace model 事件 `input_tokens`；stats 的 `input_tokens` 是未缓存量，提示量 = stats `input + cache_read + cache_write`）。
- 回合：任务 `prompts[i]` 的一次 `suga run`；回合的事件 = 该次运行后 trace 中新出现的 `turn_id` 下的事件。
- 回合上下文：回合内父会话最后一次 ok 的 model 调用的提示量。
- 后续回合：第 2 轮起的回合（第 1 轮的派发若有价值，应体现在后续回合父提示量更小）。
- 复查调用：父会话在某次 `agent` 工具结果之后、同一回合内发起的读/搜工具调用（`file_read`、`file_grep`、`file_find`、`file_list`、`file_symbols`、`file_refs`），其 `attrs.target` 与该子会话读/搜工具事件的 `attrs.target` 重叠（相同路径，或一方是另一方的目录前缀）；没有 `target` 的调用（未给 path 的搜索）按工作区根计，即与任何路径重叠，另单独计数。

## 范围与非目标

范围：

- `scripts/eval`：结果新增父/子分开的指标、回合上下文、复查计数与校验差值；`compare.md` 增加对应列（中位数与范围）；`compare` 子命令经真实分发测试；
- 新增 3 个多轮评测任务（见方案 2），保留 `explore-callers` 作窄任务对照；
- variant 样例目录（`off`、`on`、`on-cheap`，按规则追加 `on-hint`）；
- 真实模型预跑与完整评测，写报告。

非目标（deferred）：

- 改 `agent` 工具描述、子 agent 系统提示词或 `agents.enabled` 默认值（结论出来后另开 issue）；
- agent 定义（第二期）的派发价值评测；
- 盲评（只看最终回答，各组都通过时近似随机；正确性由 `answer_contains` 与验收测试判定）；
- 非 suga agent（Claude Code、omp）的对照。

受影响项目：仅 suga 的 `scripts/eval` 与 `docs/research/`。

## 已确认事实与规范

- `suga inspect stats --session <id>` 的用量包含子会话（`internal/cli/stats.go:68-69`，`WithAgents: true`），含父会话的压缩与失败调用；评测运行器的 `calls/input/cache/cost` 取自它（`scripts/eval/main.go:430`、`parseStats`），其中 `input_tokens` 为未缓存量。现有结果分不出父会话。
- `scripts/eval/trace.go` 目前只从 trace 取首次主调用（`firstMainCall`，`:21`，跳过 `purpose=compact`）与失败重试耗时（`providerFaultMs`，`:49`），没有按回合或按工具事件的解析，本期新增。`traceCall.Input` 为含缓存的提示量（`uncached()` 为它减去缓存读写，`:17`）。
- trace 的 model 与工具事件都带 `turn_id`；`agent` 工具事件 attrs 含 `child_session_id`、`agent_type`、`input_tokens`、`cache_read_tokens`、`model`（2026-12-08 第二期真实探测的会话 `sg_gkohc7a2p1mo` 与子会话 `sg_pmj6vpgghg93` 的 `suga inspect trace --json` 导出，存于工作区 `tmp/suga-sd/trace-*.jsonl`，不入库；预跑再核对一次）。每次 `suga run` 新建 `turn_id`（`internal/personal/runner.go:607`）。读/搜工具事件的 `arg` 是截断到 160 字符、工作区路径换成 `<ws>` 的摘要，结构化的路径在 `attrs.target`（来自参数 `path`/`dir`/`paths`，`internal/personal/observe.go:491-505`）。
- 已有能力（`scripts/eval/README.md`）：多轮 `prompts`、仓库模式 `repo: {ref}` 与注入验收测试 `acceptance`、`--variant`（`config.yaml` 叠加、`workspace/` 覆盖文件）、`--repeat`、`compare` 台账。
- 现有仓库任务 `repo-fix-glob`（ref `f1676ff`，验收 `TestAcceptGlobRelativeToSearchPath`）与 `repo-feat-model-type`（起点 `b121dab^`，验收 `TestAcceptModelTypeOverride`）已验证在起点失败、在原提交通过。
- `explore-callers` 的提示词写了“如果你有 agent 工具，先派一个 explore 子 agent”（强制派发）。
- 同组波动：2026-10-13 记录中同一 variant 两次提示量 51k 与 224k（`docs/design/2026-10-13-subagents-design.md:178`），差 4 倍以上。
- `scripts/eval/main.go` 现 840 行（单文件 ≤1000 行，项目 AGENTS.md）。
- 规范：GR110（CLI 经真实分发测试：`compare` 新列经 `scripts/eval` 的命令入口测试）、SR1405（不预建抽象）。维护者做法（非仓库规范）：改发给模型的请求前先 1 轮预跑查 trace，完整评测中途抽查。

## 总体方案

1. **父/子分开的指标**（每个结果行新增；解析放 `trace.go` 或新文件 `subagent_metrics.go`）：
   - 父会话（父 trace 的全部 model 事件，含压缩与失败事件，另列其中的压缩提示量）：`parent_calls`、`parent_prompt_tokens`、`parent_uncached_tokens`、`parent_compact_tokens`；
   - 回合：`turn_context`（每回合一个值，回合无 ok model 事件写 null）、`turn_parent_prompt`（每回合父提示量之和）、`turn_has_compact`（回合内有压缩调用）；
   - 子会话：`agent_calls`；按 `agent` 工具事件的 `child_session_id` 逐个取子会话 trace，`child_prompt_tokens`、`child_calls`；
   - 校验：`usage_gap` = stats 提示量（`input + cache_read + cache_write`）−（父 + 子提示量），非 0 时写进结果供排查，不参与结论；超过该运行总提示量 1% 的在报告中标注；
   - 复查：`post_agent_reads`（按名词定义，路径重叠）、其中无 `target` 的 `post_agent_reads_rootless`，与 `parent_read_calls`（父会话全部读/搜调用数，各 variant 可比）；
   - `compare.md` 的 variant 总览加列（各列给中位数与最小–最大）：后续回合父提示量、末回合上下文、总提示量、`cost_usd`、`agent_calls`、`post_agent_reads`、子会话提示量占比。没有这些字段的旧结果，现有列与输出不变。
2. **新任务**（`scripts/eval/testdata/tasks/`，提示词不提子 agent，轮次相互依赖）：
   - `multi-survey-fix-glob`（仓库模式，ref `f1676ff`）：第 1 轮调研 `file_grep`/`file_find`/目录遍历如何处理 glob 与搜索路径，回答各自入口函数；第 2 轮追问“你找到的这几个入口共用哪段匹配逻辑、给了 `path` 时匹配串是什么”；第 3 轮给 `repo-fix-glob` 的症状要求修复。判分：前两轮 `answer_contains`（计划阶段在 ref 上核实符号名），第 3 轮沿用验收测试。
   - `multi-survey-model-type`（仓库模式，ref 同 `repo-feat-model-type`）：第 1 轮调研 provider 与模型配置如何解析、请求如何构造；第 2 轮追问“按你的调研，模型级覆盖 provider 的 type 应在哪一层做”；第 3 轮实现（原任务提示词）。判分：沿用原验收测试。
   - `multi-module-qa`（仓库模式，ref `v0.64.0`，早于本期任务文件落库）：5 轮，第 1 轮调研会话分段与压缩的整体流程；第 2–4 轮各追问上一轮答案中的一个具体环节（例如“你提到的交接，在哪个函数决定换段、阈值从哪个配置键读”），答案是只在代码里出现的符号或常量；第 5 轮要求汇总。判分：每轮一个 `answer_contains`（计划阶段在 ref 上核实，并确认答案不在该 ref 的 docs/README 里直接出现）。
   - 对照：`explore-callers`（单轮窄任务，保留原提示词）。
3. **variant**（`scripts/eval/variants/subagent-value/`）：`off`（`agents.enabled: false`）、`on`（默认）、`on-cheap`（`agents.model: opencode-go/deepseek-v4.1-flash`，Q1=A）、`on-cheap-hy`（`agents.model: opencode-go/hy4-flash`，用户 2026-12-08 追加：比 deepseek-v4.1-flash 更便宜；同一 provider，只换模型）。`off` 少一个 `agent` 工具，提示前缀与 `on` 不同，这是两种真实配置之间的差别，报告里单列首次调用的提示量（`first_call_uncached` 已有），不做抵消。主模型为 `--config-from ~/.suga` 的默认模型，评测时记入报告。
4. **执行**：
   - 预跑：每个 variant 跑 `multi-module-qa` 与 `multi-survey-fix-glob` 各 1 次，核对新指标取值、`usage_gap`、子 agent 是否被调用、trace 字段（`turn_id`、`child_session_id`、`attrs.target`）与 `cost_usd > 0`（缺价格的模型在判据中只比较提示量）；若 `on` 组 `agent_calls` 平均 < 1，追加 variant `on-hint`（工作区 `AGENTS.md` 写“大范围调研先派 explore 子 agent，报告就是结果”）；预跑单次运行超过 2M 提示量时停下交给用户决定是否缩减。
   - 完整跑：4 任务 × 各 variant × `--repeat 3`；中途抽查一次 trace。
5. **判据（事先写定）与结论分级**：对每个多轮任务比较 `on`/`on-cheap`/`on-cheap-hy` 与 `off` 的中位数（两个便宜组之间另比较通过次数与成本）：
   - “明确有益”：后续回合父提示量中位数低 ≥30%，且总 `cost_usd` 中位数不高于 `off` 的 1.2 倍，且通过次数不少于 `off`，且三次的范围不与 `off` 重叠；
   - “倾向有益”：上述中位数条件满足但范围重叠；“倾向有害”：后续回合父提示量中位数不低于 `off`，或总成本中位数高于 `off` 的 1.2 倍，或通过次数少于 `off`；
   - 某组 `cost_usd` 为 0（缺价格）时，成本条件改为总提示量中位数不高于 `off` 的 1.2 倍；
   - “无结论”：其余。
   报告只按这三级表述，不从 3 次样本推断显著性。
6. **报告**：`docs/research/<完成日期>-subagent-value-report.md`：各 variant × 任务的通过次数、指标中位数与范围、回合上下文曲线、复查频率、`usage_gap`、成本与耗时；按判据的分级结论与建议，建议项各开 issue。

## 架构

代码组织：只动 `scripts/eval`。按回合与工具事件的 trace 解析放 `trace.go` 或新文件 `subagent_metrics.go`（不加大 `main.go`）；结果结构字段与填充放 `main.go`（仅字段与调用）；汇总列放 `compare*.go`；任务放 `testdata/tasks/`，variant 放 `variants/subagent-value/`。参照：现有 `cachebucket.go` 同样从 trace 派生指标并进入 `compare.md`。

## 关键流程

```mermaid
flowchart LR
  V[variant] --> R[逐轮 suga run]
  R -->|每轮后| T[父 trace: 新 turn_id 归入该轮]
  T --> P[父 model 事件: parent_* / turn_*]
  T --> A[agent 工具事件: child_session_id / 复查]
  A --> C[子会话 trace: child_*]
  R --> S[stats 总量]
  S --> G[usage_gap 校验]
  P --> G
  C --> G
  P --> CMP[compare.md 中位数与范围 + 报告判据]
  A --> CMP
  C --> CMP
```

## 安全、数据、运维与回滚

- 只读 `--config-from` 的配置，并把其 `.env` 读进子进程环境（已有机制，不复制文件）；结果写 `tmp/eval/`（不入库）；报告只含聚合数据。
- 成本：预估每次运行 0.3–1M 提示量（多以缓存读为主）；完整跑 48 次（4 任务 × 4 variant × 3；追加 `on-hint` 时 60 次），约 15–50M 提示量；预跑超阈值时停下。
- 回滚：revert；评测运行器不进入发布产物。

## 决策

- D1 不强制派发：新任务提示词不提子 agent，衡量默认工具描述下的自然使用；派发不足时按规则追加 `on-hint`（原 Q1 改为此规则）。
- D2 子会话用量逐个读子会话 trace，统一用含缓存的提示量；stats 总量只用于校验。
- D3 本期只测量不改本体，避免评测对象在评测中途变化。
- D4 不做盲评：正确性由 `answer_contains` 与验收测试判定。

## 待确认事项

- Q1 便宜子模型：已定 A `opencode-go/deepseek-v4.1-flash`，并追加 `opencode-go/hy4-flash`（用户 2026-12-08）。

## 结论与人工计划 Gate

第 2 轮闭合评审后请用户批准设计（含 Q1）；批准只授权进入实施计划，不授权实施与真实评测运行。

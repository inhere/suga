<!-- template_id: design; template_version: 1.2.0 -->
# 子 agent 价值评测设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿：issue `suag-cwyp`，用户 2026-12-08 原话“cwyp 开始设计” |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：用多轮、大范围探索的真实模型评测回答“子 agent 值不值得开”：开/关子 agent 时父会话的上下文大小、后续回合成本、总成本、正确率，以及父会话复查报告的频率；并评估 `agents.model` 配成便宜模型的效果。
- scope freeze：只改评测运行器 `scripts/eval`（新指标、新任务、variant 样例）与写评测报告；**不改 suga 本体**（工具描述、系统提示词、默认值）。评测结论若要求改本体，另开 issue。
- 暴露度：评测运行器只在仓库内 `go run ./scripts/eval` 使用，不进入发布产物（`Makefile` `MAIN_DIR := ./cmd/suga`，`build-all` 只构建该入口）；结果文件只由同目录的 `compare` 子命令读取；revert 即可恢复；不涉及凭据（只读 `--config-from` 目录，已有机制）。
- review budget：一轮两轴（规格/可执行性、规范）评审；有 `CORE_BLOCKING` 时修订后一轮闭合确认；建 ledger。停止条件：第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户。

## 背景与目标

issue `suag-cwyp`（2026-10-13）：单轮评测 `explore-callers`（`docs/design/2026-10-13-subagents-design.md:170-185`）里，开启子 agent 时两组都 2/2，但窄任务下总 token 与耗时更高（138–172k 对 64k，52s 对 27s）；子 agent 倾向读完全部文件，父会话拿到报告后仍会复查。子 agent 的价值在于父会话上下文更小（该例父会话末次输入约 20k，子 agent 自身到 68k），单轮评测反映不出来。待做：

1. 多轮或大范围探索评测，对比开/关子 agent 时父会话的上下文大小、后续回合成本与总成本；
2. 观察父会话复查报告的频率；
3. 评估 `agents.model` 配成更便宜模型时的效果。

用户可见结果：一份评测报告（`docs/research/`），给出“默认开/关、什么任务值得派、便宜子模型是否可用”的结论与数据；评测运行器多出父/子分开的指标，以后改子 agent 相关提示词时可以复跑同一套任务对比。

## 名词

- 父会话：用户直接对话的会话；子会话：`agent` 工具起的子 agent 会话（Meta `parent`）。
- 父上下文：父会话某次模型调用的提示 token（trace model 事件 `input_tokens`，含缓存读写）。
- 回合上下文：每个 `prompts[i]` 结束时父会话最后一次模型调用的父上下文。
- 复查调用：同一回合内、父会话在某次 `agent` 工具结果之后发起的读/搜工具调用（`file_read`、`file_grep`、`file_find`、`file_list`、`file_symbols`、`file_refs`）。

## 范围与非目标

范围：

- `scripts/eval`：结果新增父/子分开的指标与复查计数；`compare.md` 增加对应列；
- 新增 3 个多轮评测任务（见方案 2），保留 `explore-callers` 作窄任务对照；
- 新增 variant 样例目录（关、开、开+便宜子模型）；
- 真实模型跑一轮完整评测（3 variant × 4 任务 × 3 次），写报告。

非目标（deferred）：

- 改 `agent` 工具描述、子 agent 系统提示词或 `agents.enabled` 默认值（结论出来后另开 issue）；
- agent 定义（第二期）的派发价值评测；
- 盲评之外的人工判分；
- 非 suga agent（Claude Code、omp）的对照。

受影响项目：仅 suga 的 `scripts/eval` 与 `docs/research/`。

## 已确认事实与规范

- `suga inspect stats --session <id>` 的用量包含子会话（`internal/cli/stats.go:68-69`，`WithAgents: true`），评测运行器的 `calls/input/cache/cost` 取自它（`scripts/eval/main.go:430`、`parseStats`），所以现有结果是父+子的总量，分不出父会话。
- 评测运行器已解析父会话 trace 的 model 事件（`scripts/eval/trace.go:9-35`，`traceCall`：`input_tokens`、`cache_read_tokens`、`cache_write_tokens`，跳过 `purpose=compact`），`input_tokens` 是含缓存的提示总量（`uncached()` 为它减去缓存读写）。
- trace 的 `agent` 工具事件 attrs 含 `child_session_id`、`input_tokens`、`cache_read_tokens`、`agent_type`、`model`（本期 T5 真实探测 `sg_gkohc7a2p1mo` 实际输出）；事件带 `turn_id`。
- 已有能力（`scripts/eval/README.md`）：多轮 `prompts`、仓库模式 `repo: {ref}` 与注入验收测试 `acceptance`、`--variant`（`config.yaml` 叠加、`workspace/` 覆盖文件）、`--repeat`、`--judge` 盲评（`suga decide`，只看提示词与最终回答，材料超 32KB 报错）、`compare` 台账。
- 现有仓库任务 `repo-fix-glob`（ref `f1676ff`，验收 `TestAcceptGlobRelativeToSearchPath`）与 `repo-feat-model-type`（起点 `b121dab^`，验收 `TestAcceptModelTypeOverride`）已验证在起点失败、在原提交通过。
- `explore-callers` 的提示词写了“如果你有 agent 工具，先派一个 explore 子 agent”（强制派发）。
- 规范：GR110（真实入口验证）、SR1405（不预建抽象）、改模型请求类工作先 1 轮预跑查 trace 再完整评测并中途抽查（工作区约定）。

## 总体方案

1. **父/子分开的指标**（`scripts/eval`，每个结果行新增）：
   - `parent_calls`、`parent_prompt_tokens`（父会话 model 事件 `input_tokens` 之和）、`parent_uncached_tokens`；
   - `turn_context`：数组，每个 `prompts[i]` 一个值（回合上下文）；`max_context`：父会话单次调用的最大父上下文；
   - `agent_calls`（父会话 `agent` 工具事件数）、`child_prompt_tokens`（总量减父会话，即全部子会话之和）；
   - `post_agent_reads`：复查调用数；
   - `compare.md` 的 variant 总览加列：平均 `parent_prompt_tokens`、平均末回合 `turn_context`、平均 `agent_calls`、平均 `post_agent_reads`、平均子会话占比。不加这些任务时现有列与输出不变。
2. **新任务**（`scripts/eval/testdata/tasks/`，均为多轮、不强制派发，提示词只描述要做的事）：
   - `multi-survey-fix-glob`（仓库模式，ref 同 `repo-fix-glob`）：第 1 轮调研 `file_grep`/`file_find`/遍历如何处理 glob 与搜索路径并回答入口函数；第 2 轮追问共用的匹配逻辑在哪；第 3 轮给出 `repo-fix-glob` 的症状要求修复。判分：前两轮 `answer_contains`（计划阶段在 ref 上核实符号名），第 3 轮沿用 `repo-fix-glob` 的验收测试。
   - `multi-survey-model-type`（仓库模式，ref 同 `repo-feat-model-type`）：第 1 轮调研 provider 与模型配置如何解析、模型请求如何构造；第 2 轮实现模型级 `type`/`base_url` 覆盖（原任务提示词）。判分：沿用原验收测试。
   - `multi-module-qa`（仓库模式，ref 为当前 main 的一个固定提交，计划阶段定）：5 轮独立的大范围问答，每轮问一个不同模块（会话分段、记忆、后台任务、审批、MCP）里的一个具体事实；最后一轮要求汇总前面的结论。判分：每个事实一个 `answer_contains`（最后一轮汇总里出现），盲评只对这一任务开启（其余任务以验收测试为准）。
   - 对照：`explore-callers`（单轮窄任务，保留原提示词）。
3. **variant**（`scripts/eval/variants/subagent-value/`）：
   - `off`：`agents.enabled: false`；
   - `on`：默认（子 agent 开、`agents.model` 未设，与父模型相同）；
   - `on-cheap`：`agents.model` 设为更便宜的模型（默认 `opencode-go/deepseek-v4.1-flash`，见 Q2）。
   主模型用 `--config-from ~/.suga` 的默认模型，评测时记入报告。
4. **执行**：先预跑（每个 variant 跑 `multi-module-qa` 1 次，检查 trace 里新指标的取值与子 agent 是否被调用），再完整跑 `--repeat 3`（36 次运行），中途抽查一次 trace。
5. **报告**：`docs/research/2026-12-xx-subagent-value-report.md`：各 variant × 任务的通过率、父/子 token、回合上下文曲线、复查频率、成本与耗时、盲评胜率；结论与建议（是否改默认、是否收紧工具描述、便宜子模型是否可用），建议项各开 issue。

## 架构

代码组织：只动 `scripts/eval`（`trace.go` 增加父会话按回合与工具事件的解析；`main.go` 的结果结构与填充；`compare*.go` 的汇总列；任务与 variant 放 `testdata/tasks/`、`variants/`），沿用现有文件分工；不新建包。参照：现有 `cachebucket.go` 同样从 trace 派生指标并进 `compare.md`。

## 关键流程

```mermaid
flowchart LR
  V[variant off/on/on-cheap] --> R[eval 运行任务 prompts 逐轮 suga run]
  R --> S[inspect stats --session 总量 含子会话]
  R --> T[inspect trace 父会话]
  T --> P[父会话 model 事件: parent_* / turn_context]
  T --> A[agent 工具事件: agent_calls / 复查调用]
  S --> C[child = 总量 - 父]
  P --> CMP[compare.md + 报告]
  A --> CMP
  C --> CMP
```

## 安全、数据、运维与回滚

- 只读 `--config-from` 的配置与 `.env`（已有机制，不复制）；结果写 `tmp/eval/`（不入库），报告只含聚合数据，不含提示词全文以外的私有内容。
- 成本：预估每次运行 0.3–1M 提示 token（多以缓存读为主），36 次约 10–30M；预跑后若单次超过 2M 提示 token，停下汇报再决定是否缩减任务或轮次。
- 回滚：revert；评测运行器不进入发布产物。

## 决策

- D1 不强制派发：新任务提示词不提子 agent，衡量模型在默认工具描述下的自然使用；`explore-callers` 保留强制提示，作为“派了也不划算”的对照。
- D2 子会话用量用“总量减父会话”得到，不逐个解析子会话 trace（总量已含全部子会话，避免重复实现）。
- D3 本期只测量不改本体，避免评测对象在评测中途变化。

## 待确认事项

- Q1 是否加第 4 个 variant `on-hint`（工作区 `AGENTS.md` 写“大范围调研先派 explore 子 agent”）：**A 不加（推荐）**，先看自然使用；若 `on` 组几乎不派子 agent，再补跑；B 加，运行数增至 48 次。
- Q2 便宜子模型：**A `opencode-go/deepseek-v4.1-flash`（推荐，现有派活主力之一）**；B `command-code/deepseek-v4.1-flash`；C 其他（请指定）。

## 结论与人工计划 Gate

两轴评审后请用户批准设计（含 Q1、Q2）；批准只授权进入实施计划，不授权实施与真实评测运行。

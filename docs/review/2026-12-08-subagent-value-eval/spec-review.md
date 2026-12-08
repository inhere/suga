# 设计评审：子 agent 价值评测（规格/可执行性轴）

- 对象：`docs/design/2026-12-08-subagent-value-eval-design.md`（Draft 0.1）
- 提交：e37ac87d
- 轴：spec；轮次：1
- 来源 issue：suag-cwyp

## 已核实属实的事实

- `internal/cli/stats.go:69` 使用 `WithAgents: true`，`internal/personal/store/report.go:115` 把子会话并入；`trace.go` 的 `traceCall` 与跳过 `purpose=compact` 属实；`agent` 工具事件带 `child_session_id`（`pkg/agentcore/tools/native/agent.go:333`）；`ListEvents` 有 `turn_id`，trace JSON 含 `turn_id`（`internal/personal/trace.go:20`）；评测每个 prompt 一次 `suga run --session-id`（`scripts/eval/main.go:392`）。
- 2026-10-13 评测记录与 explore-callers 提示词、repo-fix-glob / repo-feat-model-type 的 ref 与验收属实。
- 子 agent 的 trace 不在父 trace 内（`inspect trace <sid>` 不带 WithAgents），所以“父 trace 之和”是纯父会话。

## 发现

### S-1 CORE_BLOCKING：`child_prompt_tokens = 总量 − 父会话` 的口径会算错（BUG，导致错误结论）

证据：
- `scripts/eval/main.go:585-` `parseStats` 的 `InputTokens` 来自 stats 的 `SUM(MAX(input_tokens - cache_read - cache_write, 0))`（`internal/personal/store/report.go:~150`），是**未缓存**输入；而设计的 `parent_prompt_tokens` 取 trace `input_tokens`，是**含缓存**的总提示量（`trace.go:9-12`）。两者相减量纲不同，子会话用量会被算成负数或严重偏差。
- stats 统计的是 `reportKinds` 内所有 model 事件：包含父会话的 `purpose=compact` 调用、`status=error` 的失败尝试（`report.go` 对 error 状态计 ErrorRate，tokens 也累加），而设计的父指标跳过 compact、只取 ok 事件（D2 与 `firstMainCall` 口径）。多轮任务（5 轮问答、会话分段/摘要）恰好容易触发压缩，差值会把父会话的压缩与重试算进“子会话”。
- 设计的“子会话占比”因此不可靠，而这是结论 2（成本）的核心列。

改法：
1. 明确单位：`stats_prompt = InputTokens + CacheRead + CacheWrite`；父会话在同一口径下取 trace 中**所有** model 事件（含 compact、含 error，不分 purpose/status）求和 = `parent_all_prompt`，`child_prompt = stats_prompt − parent_all_prompt`；另单列 `parent_main_prompt`（仅 ok 且非 compact）、`parent_compact_prompt`、`parent_failed_calls`。
2. 或更直接：D2 改为按 `agent` 工具事件的 `child_session_id` 去取子会话 trace 求和（`inspect trace <child> --json`，评测里已有 `runCmd`），用“总量−父”仅作交叉校验，不一致时标红。任务书加断言：`child_prompt >= 0` 且 `off` 变体 `child_prompt == 0`。
3. 费用同理：`cost_usd` 取 stats 总量；`on-cheap` 的价格不同，token 对比不能代替成本对比。预跑时检查便宜模型的 `cost_usd` 是否非 0（价格未配则为 0，成本结论失效）。

### S-2 CORE_CORRECTIVE（user_visible_effect: true）：“复查调用”会把修复任务里必要的读文件算成复查

证据：设计名词节定义“同一回合内、`agent` 工具结果之后的读/搜工具调用”。新任务 `multi-survey-fix-glob` / `multi-survey-model-type` 的最后一轮要修改代码；编辑前读文件是必须动作（`repo-fix-glob` 要求补测试、改 `native/` 下文件），这些读会全部计入 `post_agent_reads`，“复查频率”被高估，且 off 变体恒为 0，比较无意义。issue 第二问要的是“拿到报告后仍重复搜索”。

改法：
- 复查只在**纯只读回合**统计（survey/问答回合，不含带 `acceptance` 或写入的回合），或只统计与子会话读过的路径/模式重叠的父读调用（需要子 trace，见 S-1.2）。
- 同时报告 `parent_read_tool_calls`（父会话读/搜类调用总数，`ToolCounts` 已有）作为 on/off 都可比的基线；复查用“on 比 off 多/少多少”表达，而不是只看绝对值。
- 事件顺序：`agent` 工具事件在结束时落库，`started_at` 为开始时间；并行工具调用时先后可能反转。写明用事件 `id`（落库序）还是 `started_at`，并对并行调用在计划里加一条单测。

### S-3 CORE_CORRECTIVE（user_visible_effect: true）：回合上下文与 `prompts[i]` 的对应未规定边界情形

证据：`turn_context` 取每个回合“最后一次”父 model 调用。设计未定义：(a) 回合内无 ok 的 model 事件（失败）；(b) 回合内触发压缩/分段（`input_tokens` 此后骤降，曲线非单调，容易被读成“子 agent 让上下文变小”）；(c) 每个 `suga run` 的 `turn_id` 是否唯一对应一个 prompt（`run.go` 里未见 turn 复用说明，应在预跑核实）；(d) 评测对 `compact_after` 任务会强制压缩，新任务不用，但自动压缩仍可能发生。

改法：按 `turn_id` 首次出现顺序对齐 `prompts[i]`，缺失回合写 null 而不是错位；每回合同时记 `turn_calls`、`turn_has_compact`（该回合内有 compact 事件或 segment 变化，`parseSegmentChanges` 已有）；报告里含压缩的运行单独标注或排除出上下文曲线均值。预跑检查项加“turn_id 数 == 已完成 prompts 数”。

### S-4 CORE_CORRECTIVE（user_visible_effect: true）：盲评的现有能力与设计不符

证据：
- `--judge` 是全局开关（`main.go:174`，`judge.go:136-` 遍历全部任务），没有“只对 multi-module-qa 开启”的机制；设计写“盲评只对这一任务开启”。要么改 judge 代码（超出“只加指标”的范围声明），要么拆成两次运行。
- 评审材料只有任务提示词与各候选的**最终回答**（`judge.go:175-`，`r.Answer`），不含过程与成本；验收测试已通过的候选基本都是同质的，盲评胜率在 3 个都 PASS 时近似随机，没有区分力；最终回合“汇总”也只能比汇总文字。
- `judge.go:36` 要求 2..8 variant，3 个可行；32KB 材料上限对 5 轮汇总一般够，但任务提示词是 `Turns()` 全部拼接，需确认。

改法：在设计里二选一并写明：(1) 去掉盲评，以 `answer_contains` 命中事实数为正确率（更可靠）；或 (2) 盲评只用于 `multi-module-qa` 且单独一次 `--task multi-module-qa --judge` 运行，并声明它只是辅助、不进结论的主要依据。把“盲评胜率”从报告必填列改为可选。

### S-5 CORE_CORRECTIVE（user_visible_effect: true）：任务可能测不出“后续回合成本”差异

证据：
- `multi-survey-model-type` 只有 2 轮，且第 2 轮就是实现；子 agent 的价值（父上下文小 → 后续回合便宜）需要“调研之后还有多轮、且每轮都带着调研上下文”。2 轮下只有 1 个后续回合，差异淹没在噪声里。`multi-module-qa` 5 轮互相独立（每轮问不同模块），后一轮并不需要前一轮的内容，父上下文差异只体现在**缓存读取量**，不体现在正确性上；设计没有说明成本如何受益（on 更便宜是因为缓存读取更少，而缓存读按折价计费，节省会被低估）。
- 关闭变体下 `agent` 工具不在工具列表里，父会话前缀（工具 schema 与系统提示词）本身就不同，`FirstUncached` 与首次缓存写不同；on/off 的“总成本”差里混入了工具描述的固定开销。需要把首轮前缀开销（`first_call_prompt`）单列并从后续回合成本里剔除，否则“后续回合成本”被固定差混淆。
- 提示词不提子 agent（D1）下，模型可能在 on 组几乎不派发（`agent_calls=0`），on 与 off 实质相同，结论变成“没派就没差”。Q1 的“补跑 on-hint”应改为在预跑里就设判据：预跑 `agent_calls` 平均 < 1 时直接加 on-hint，别等完整跑后再补。

改法：
- `multi-module-qa` 增加依赖：第 3~5 轮的问题引用前轮的结论（“结合你前面看到的 X，Y 模块里……”），最后一轮汇总；或增加 survey 之后的追问轮数到 ≥3。`multi-survey-model-type` 加 1 轮追问（例如“补充文档”）使有 ≥2 个后续回合。
- 报告里把成本拆成：`first_call_prompt`（固定前缀）、`survey 回合`（调研回合 parent+child）、`后续回合`（父会话缓存读+未缓存）三段，以“后续回合”为 issue 第一问的主答案。
- 成本以 `cost_usd` 为主、token 为辅（缓存读与未缓存的价格差大），并在报告里写明价格来源。

### S-6 CORE_CORRECTIVE（user_visible_effect: true）：统计意义与随机性——repeat 3 过小，结论措辞需限制

证据：2026-10-13 的评测记录里同一 variant 的 138k 对 51k/224k 波动已超过 4 倍（`2026-10-13-subagents-design.md:170-185` 表格括号）；设计每格仅 3 次（36 次运行共 12 格）。此量级上用“平均”下“默认开/关”结论，会被一次异常运行翻转。

改法：报告只给中位数与最小–最大（`compare` 已有）并显式声明样本量；结论分级为“明确/倾向/不确定”；预设判据（例如“on 的后续回合成本中位数低于 off 且 3 次中至少 2 次更低才称倾向有利”）写进设计，不要事后定。预跑后若 on/off 单格波动大于 2 倍，把 `--repeat` 提到 5 或只对关键任务（`multi-module-qa`、`multi-survey-fix-glob`）加到 5，并更新成本估计。

### S-7 CORE_CORRECTIVE（user_visible_effect: false）：`multi-module-qa` 的 ref 与答案泄露、事实稳定性

证据：设计只说“ref 为当前 main 的一个固定提交，计划阶段定”。仓库模式是 `git archive <ref>`（`repo.go:60-66`）整树解包，ref 内含 `docs/` 与 `scripts/eval/testdata`；若 ref 晚于任务文件落库，agent 可以直接从 `task.yaml` 读到 `answer_contains` 的答案；docs 里也有这些模块的设计说明，问答任务会退化成“读 docs”。

改法：ref 取早于新任务提交的提交；问题选择只能从代码确认的事实（常量值、默认值、函数名），并在计划里用 `grep` 在该 ref 上核实每个 `answer_contains`；在 agent 工作区里排除 `docs/`（用 variant `workspace/` 覆盖不可删除文件时，改为在任务 `repo` 选项里加排除，或接受并在报告里注明）。

### S-8 SUGGESTION：成本与预跑门限

- “单次超过 2M 提示 token 就停”以哪个量为准未定义；应以 S-1 的 `stats_prompt`（含子会话、含缓存）为准，并同时设 `cost_usd` 上限。
- 36 次预估 10–30M 与单次 0.3–1M 一致，但 `on-cheap` 与 `off` 的差别没有计入失败重试；加“失败/超时的运行也计入预算”。
- 预跑只跑 `multi-module-qa` 一个任务不足以验证仓库任务的验收注入和指标，建议预跑改为每个 variant × `multi-survey-fix-glob` 1 次 + `multi-module-qa` 1 次。

### S-9 SUGGESTION：便宜子模型的比较要控制变量

`on-cheap` 与 `on` 的差异既有模型能力，也有子 agent 报告质量；应把“父会话是否因报告质量差而复查更多/答错”作为主要指标（`post_agent_reads`、事实命中数），并记录子会话的模型名（`agent` 事件 attrs 有 `model`），预跑核实 `agents.model` 真的生效（`internal/config/providers.go:789-794` 说明由 agent 工具自己解析，且拒绝决策模型）。另外 `opencode-go/deepseek-v4.1-flash` 是否在 `--config-from ~/.suga` 的 providers 里存在，要在计划第一步检查，缺失会让该 variant 全部失败而不是比较。

### S-10 SUGGESTION：结论可追溯

“用户可见结果”是报告，但设计没规定数据落点：建议报告附 `results.jsonl`/`compare.md` 的路径与提交（`tmp/eval/` 不入库，报告里应嵌入关键表格与每格 raw 值），并记录 suga 二进制提交、主模型、各 variant 的 `config.yaml` 内容，保证以后改提示词复跑能对比。新增指标字段的单测（`trace_test.go` 增加固定 JSONL 样例：含压缩、失败、两个子会话、并行读）应列入计划。

## 汇总

| 级别 | 数量 | ID |
|---|---|---|
| CORE_BLOCKING | 1 | S-1 |
| CORE_CORRECTIVE | 5 | S-2、S-3、S-4、S-5、S-6（user_visible_effect: true）；S-7（false） |
| SUGGESTION | 3 | S-8、S-9、S-10 |

（CORE_CORRECTIVE 实为 6 条：S-2 至 S-7。）

结论：BLOCKED（S-1 修订后可进入第 2 轮闭合确认）

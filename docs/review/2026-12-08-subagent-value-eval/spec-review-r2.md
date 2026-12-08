# 设计评审：子 agent 价值评测（规格/可执行性轴）第 2 轮闭合

- 对象：`docs/design/2026-12-08-subagent-value-eval-design.md`（Draft 0.2）
- 提交：9ac2f129
- 轴：spec；轮次：2
- 范围：只核对第 1 轮 S-1…S-7 是否闭合、修订是否引入新的 CORE_BLOCKING。

## S-1…S-7 闭合情况

| ID | 结果 | 依据 |
|---|---|---|
| S-1 | 闭合 | 名词节统一为含缓存提示量（stats `input+cache_read+cache_write`）；父侧取父 trace 全部 model 事件（含压缩与失败）；子会话按 `child_session_id` 读子 trace（D2）；`usage_gap` 作校验。stats 与父+子的事件集合一致（stats 只聚合 `reportKinds`，子会话按 meta parent 直接子会话，`report.go:115`），口径自洽。 |
| S-2 | 部分闭合，见 R2-1 | 复查改为同回合、`agent` 结果之后、路径与子会话重叠，并增加 `parent_read_calls` 基线；但路径来源写成 `arg`，不可靠。 |
| S-3 | 闭合 | 回合 = 每次 `suga run` 新出现的 `turn_id`（`internal/personal/runner.go:607` 每次 run 新建 turn id，与评测每个 prompt 一次 `suga run` 对应）；无 ok 事件写 null；增 `turn_has_compact`、`turn_parent_prompt`。 |
| S-4 | 闭合 | 盲评移出范围（D4），改用 `answer_contains` 与验收测试。 |
| S-5 | 闭合 | 任务改为相互依赖的追问；`off` 的前缀差异单列不抵消；`on` 派发不足时预跑后按规则加 `on-hint`；后续回合有定义。 |
| S-6 | 闭合 | 判据事先写定，三级表述，不推断显著性。 |
| S-7 | 闭合 | tag `v0.64.0` 存在，且该 tag 的树里没有 `scripts/eval/testdata/tasks/multi*`；计划阶段核对 `answer_contains` 不在 docs/README 直接出现。 |

## 新发现

### R2-1 CORE_CORRECTIVE（user_visible_effect: true）：复查的路径重叠不能“从 `arg` 算出”

证据：
- `arg` 是 `summarizeToolArgs` 生成的一行摘要（`internal/personal/transcript.go:100`），截断到 160 字符，工作区路径被 `shortenWorkspace` 换成 `<ws>`（`internal/personal/observe.go:455-456`），多个 `paths` 与含空格的路径无法按空白可靠切分。
- 事件里已有结构化的 `target`（路径/目录字符串列表，`observe.go:491-505`，取 `path`、`dir`、`paths`），应当用它。
- `file_grep`、`file_find`、`file_refs` 等不给 `path` 时没有 `target`（默认搜整个工作区），“相对子会话路径是否重叠”没有定义：全部算重叠会把大多数复查算成命中，全部不算会漏掉。

改法：重叠改用 `attrs.target`（父、子都用）；归一为相对工作区的 slash 路径后比较（相同文件或目录前缀）；没有 `target` 的搜索视为工作区根，与任何路径重叠，并把这类调用单独计入 `post_agent_reads_unscoped`，报告里分开列。在 `trace_test.go` 用固定 JSONL 覆盖：相对/绝对路径、目录前缀、无 target、并行调用的顺序（按事件 id 落库序，写明）。

### R2-2 CORE_CORRECTIVE（user_visible_effect: true）：判据里的成本条件在价格缺失时恒真

证据：“明确有益”要求 `cost_usd` 中位数不高于 `off` 的 1.2 倍。`cost_usd` 由事件 attrs 里的价格计算（`reportNumExpr("cost_usd")`，`report.go`）；便宜模型或未配价格的模型成本为 0 时，该条件恒真，`on-cheap` 会被误判为“明确有益”。第 1 轮已提出，修订未收入。

改法：预跑检查项加“各 variant 每次运行 `cost_usd > 0`”，否则停下；`on-cheap` 的成本判据在价格缺失时降级为只比较提示量，并在报告里写明。

### R2-3 SUGGESTION：`usage_gap` 非 0 的处理

设计写“不参与结论”，但 `child_prompt_tokens` 与子会话占比来自子 trace，gap 不为 0 说明子会话漏算（例如子 `agent` 事件缺 `child_session_id`）。建议：预跑要求 gap 为 0，完整跑里 |gap| 超过总提示量 1% 的运行在 `compare.md` 里标注，并在报告里列出。

### R2-4 SUGGESTION：“倾向有害”的方向条件

判据只写了“明确有益”的数值条件，“倾向有益/有害”写作“满足方向但范围重叠”。建议补一句：有害 = 后续回合父提示量中位数更高，或通过次数少于 `off`，使分级可被计划直接实现。

## 汇总

CORE_BLOCKING 0；CORE_CORRECTIVE 2（R2-1、R2-2，均 user_visible_effect: true）；SUGGESTION 2（R2-3、R2-4）。

修订未引入新的 CORE_BLOCKING；S-1 已闭合。

结论：PASS（R2-1、R2-2 在实施计划里落实即可）

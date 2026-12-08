# 子 agent 使用 agent 定义设计 — 规范/结构评审（第 2 轮，纠正确认）

- 评审对象：docs/design/2026-12-08-subagent-definitions-design.md（Draft 0.2）
- 候选提交：61eebcb2
- 评审轴：standards（规范/结构）
- 轮次：2（纠正确认，只核对第 1 轮 M-1…M-8 的闭合情况，以及修订是否引入新问题）
- 方式：只读；依据同第 1 轮；设计行号以 0.2 的章节为准。

## 第 1 轮发现闭合情况

| ID | 状态 | 核对 |
|---|---|---|
| M-1 | 已闭合（残留文字见 N-1） | 方案 4 与架构改为由 `internal/cli` 复用 `agentRoots`/`agentChecks` 加载，结果经 `AgentOptions.Dispatch` 传入，零值即无可派发定义。 |
| M-2 | 已闭合 | 数据挂在 `agent_options.go`；runtime.go 注明现 996 行，只做转交，“≤1000 行”列入验收。 |
| M-3 | 已闭合（接线点见 N-2） | 架构列入 `manifest.go:620-631` 调用 `SetDefinitions`；验收含“manifest 逐字不变”。 |
| M-4 | 已闭合（判定归属见 N-2） | “可派发”含模型归一化后在可切换集合内、交集非空；`dispatchable` 改为 `dispatch_error`，与派发规则一致，也不再重复 error 列。 |
| M-5 | 已闭合 | scope freeze 逐项列出接口面；thinking 对子 agent 列为不生效并在 README 注明，理由引用 `childModels` 传空。 |
| M-6 | 已闭合 | 新增“验收要点”：单测与反向验证、GR110 的 `app.Run` 测试、ptye2e（进度行/页脚、trace attr、工具表）、真实 provider、ACP probe、行数与分层测试，覆盖 AGENTS.md:31-35 的要求。 |
| M-7 | 已闭合 | 交集为空时派发前拒绝；enum 与描述同一组，均截到前 20 个。 |
| M-8 | 已闭合 | 给出 20 的体量依据（约 3KB）。 |

## 新发现

### N-1 CORE_CORRECTIVE / GR108·文内一致性 — 流程图与受影响项目仍是 0.1 的写法
- 证据：关键流程图仍画 `W->>D: 缓存列表 Find("reviewer") + Resolve(只收窄)`，即 wiring 在派发时调用 agentdef 查找并解析；而方案 4 与架构已改为 cli 预先解析好 `Dispatch []agentdef.Effective`，wiring 只在已解析列表里按名取。“受影响项目”仍写“若未提供定义根目录，则无可派发定义”，而 0.2 已改为“`Dispatch` 零值即无可派发定义”。
- 问题：计划或实施者若照流程图做，会在 wiring 里再调一次 Resolve，回到 M-1 想避免的重复实现。
- 修法：流程图改为 `W->>W: 在 Dispatch 中按名取（已解析）`，去掉 D 参与者或改成 cli 加载阶段的一步；“受影响项目”改用零值的说法。
- user_visible_effect: false

### N-2 CORE_CORRECTIVE / GR108·重复实现 — “可派发”判定没有唯一归属，manifest 的数据来源也没写
- 证据：方案 1 的可派发条件依赖三处：wiring 内的类型上限 `subAgentTools`（subagent.go:84-87，未导出）、未导出的可切换模型集 `configuredModelOptions`（runtime_build.go:228），以及 cli 侧的 `--no-project-rules`。架构把派发校验放在 `wiring/subagent_def.go`，又让 cli 在加载时过滤不可派发项，`agent ls` 也要输出 `dispatch_error`。`agent ls` 没有主会话白名单。`ManifestOptions`（manifest.go:559）现在没有 Agent 字段，架构的 cli 一节只列了 chat/run/ACP 三处，没有列 manifest 命令。
- 问题：cli（过滤 schema enum）、`agent ls`（原因列）、wiring（派发时校验）三处若各写一份判定，正是 M-4 修订要消除的不一致；manifest 拿不到 Dispatch，M-3 的“manifest 与真实请求一致”就无法实现。
- 修法：写明一个导出的判定函数（例如在 wiring 与 `KnownToolName` 并列，返回不可派发原因），cli 过滤和 `agent ls` 都调用它（`agent ls` 按“无主会话白名单”调用）；派发时只做本次调用的交集与 type 组合检查。`ManifestOptions` 增加同一个 `Dispatch` 输入，并在 cli 加载点中列出 manifest 命令。
- user_visible_effect: false

### N-3 SUGGESTION / scope freeze — `--no-project-rules` 的新语义未列入接口面
- 方案 1 让 `--no-project-rules` 同时排除项目定义的派发。这改变了一个已有 flag 的含义，建议加进 scope freeze 的接口面清单，并在 flag 帮助文本或 README 中同步说明。

## 结论

PASS。M-1 至 M-8 均已闭合，修订没有引入 CORE_BLOCKING，也没有新增 user_visible_effect: true 的纠正项，按 ledger 2.2.0 不需要再开一轮。N-1、N-2 建议在写计划前顺手修订（或直接写进计划任务），不需要再评审。

# 子 agent 使用 agent 定义设计 — 规格/正确性评审（第 2 轮，纠正确认）

- 评审对象：docs/design/2026-12-08-subagent-definitions-design.md（Draft 0.2）
- 提交：61eebcb2
- 评审轴：spec
- 轮次：2（只核对第 1 轮 S-1…S-6 的闭合情况与修订是否引入新的 CORE_BLOCKING；不做全面评审）
- 方式：只读，对照代码核实。设计行号按 61eebcb2 计。

## 第 1 轮条目闭合情况

| ID | 状态 | 依据 |
|---|---|---|
| S-1 模型归一化 / 可派发 | 已闭合 | :58 写明按可切换集合 `Ref()` 归一化，与调用参数 `model` 同一校验；不可派发的定义不进 schema，`agent ls` 给原因（`dispatch_error`）。 |
| S-2 thinking | 已闭合 | :61 明确定义 thinking 对子 agent 不生效、README 注明；与 `childModels` 固定传空一致（subagent.go:313）。 |
| S-3 ACP 每回合重载 | 已闭合（留一处措辞） | :64 如实写明 ACP 每 prompt 重开运行时（acpserver/server.go:363，cli/acp.go:77）、文件改动后 schema 变化一次，并作为本期接受项。残留：:101 “schema 在会话内稳定”未加“chat/run”限定，与 :64 不一致，改成“chat/run 会话内稳定；ACP 见 4”即可。 |
| S-4 加载位置 / Options 字段 | 部分闭合 → 见 R2-1、R2-2 | :62、:72、:76 定为 cli 加载、经 `AgentOptions.Dispatch` 传入、wiring 不读文件，方向正确。残留：:44 仍写“SDK 未提供定义根目录”，应改为“未填 `Dispatch`”；:89 流程图仍画派发时 `Resolve`，与 :62 “传入已解析列表”不一致。填充点与字段类型的问题见下。 |
| S-5 空交集 | 已闭合 | :58、:60 派发前拒绝，且对任何类型都为空的定义不进 schema。 |
| S-6 信任论证 | 已闭合 | :99 改引项目 skills 先例，事实成立：README（61eebcb2）“Skills”节列出 `<workspace>/.agents/skills`、`<workspace>/skills` 自动扫描、进入 skills 列表（README:202、:209；设计引的 :203、:210 各偏一行，属行号笔误）；wiring/skills.go:25-28 按 workspace 加载。`--no-project-rules` 事实成立：chat/run 共用 `NewPersonalCommand` 注册该开关（cli/run.go:52,301,340），wiring `Options.NoProjectRules`（runtime.go:94）。注：ACP 没有该开关（acp.go:103-105 不设 `NoProjectRules`），所以 :59 的排除只对 chat/run 有意义，不构成错误。Q1 增加 C。 |

## 修订引入的问题

### R2-1 CORE_CORRECTIVE / MISSING_FUNCTION — chat/run 没有“已有加载点”可填 `Dispatch`
- 证据：设计 :76 “chat/run/ACP 三处在已有加载点填 `Dispatch`”。chat 与 run 的唯一加载点是 `applyAgent`（cli/run.go:186 → cli/agent_flag.go:96），它在没有 `--agent` 时直接返回（agent_flag.go:100-102），`o.agent` 也只在有 `--agent` 时构造（agent_flag.go:133）。ACP 的 `acpAgents(workspace)` 则每回合无条件 `Load`（acp.go:77），那里可以填。
- 场景：按设计字面实施，最常见的“不带 `--agent` 的 chat/run”永远拿不到可派发列表，功能只在 `--agent` 会话和 ACP 中出现；三入口不一致。
- 修法：写明 chat/run 在 `applyAgent` 的 early return 之前（或旁边另起一步）无条件 `Load`+筛选并填 `o.agent.Dispatch`，不依赖 `--agent`；ACP 在 acp.go:77 之后填，且不放在 `if agent != nil`（acp.go:106）分支内。chat/run 共用 `NewPersonalCommand`，所以实际是两处而非三处。
- user_visible_effect: true

### R2-2 CORE_CORRECTIVE / BUG — `Dispatch []agentdef.Effective` 缺 description，且 `Resolve` 用哪组 Flags 未定
- 证据：`agentdef.Effective` 没有 `Description` 字段（agentdef/resolve.go:22-38），而 :57 schema 要列 `名字: description`。`Resolve` 让 `Flags.Model` 覆盖定义的 `model`、`Flags.ReadOnly` 并入只读（resolve.go:45-56）；cli 手头现成的 Flags 是主会话的（agent_flag.go:107-110，含 `--model`）。
- 场景：若按 :72 的类型实施，schema 拿不到描述；若用主会话 Flags 调 `Resolve` 生成 `Dispatch`，带 `--model` 的会话里每个被派发定义的 `model` 被静默换成主会话模型，:61 的优先级（调用参数 > 定义 > agents.model > 父）失效。
- 修法：`Dispatch` 用 `[]agentdef.Definition`（或给条目加 description），派发时以空 Flags（只放调用参数 `model`）调 `Resolve`；在 :62 写明“Dispatch 的解析不带主会话的命令行 Flags”。
- user_visible_effect: true

## 新的 CORE_BLOCKING

无。能力边界未变：`Dispatch` 只是数据，收窄仍在 wiring 的 `restrictToAllowed` 之后叠加（:73），子会话仍无 MCP/late/`agent`/`task` 工具；R2-1、R2-2 只影响功能是否出现与模型选择，不放宽能力。

## 结论

PASS（CORE_BLOCKING 0；CORE_CORRECTIVE 2：R2-1、R2-2，建议写计划前修进设计；另有措辞残留 3 处：:101、:44、:89，及 README 行号偏一行）。

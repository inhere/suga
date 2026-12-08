<!-- template_id: design; template_version: 1.2.0 -->
# 子 agent 使用 agent 定义（suga-fuqg 第二期）设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿：用户 2026-12-08 选定下一批“按推荐顺序进行”，第 1 项为 fuqg 第二期子 agent 类型 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。核心目标：主会话的模型能用 `agent` 工具按名派发一个 agent 定义（如只读的 reviewer），子 agent 带上该定义的提示词、模型与工具白名单。
- scope freeze：只收窄、不放宽，沿用第一期能力基准；不新增定义字段；新增的只有 `agent` 工具的一个可选参数与它的宿主接线。
- 暴露度：Full（SR1409）：改变发给模型的工具 schema（外部 Interface），触及子 agent 工具边界；suga 有公开 release（tag `v0.64.0`，GitHub 公开仓库，release 二进制与 `make install`）。
- review budget：两轴独立评审，ledger schema 2.2.0；第 2 轮起只因上一轮开放的 `CORE_BLOCKING` 进行；停止条件同 `planning-core-rigorous.md`。

## 背景与目标

第一期（设计 `docs/design/2026-12-07-agent-definition-files-design.md` 0.2，已合入 v0.64.0）让用户用 `--agent <name>` 以某个定义启动主会话；用户当时选 Q1=A，“子 agent 类型第二期”。第二期让模型在会话中派发定义：

```text
主会话模型调用 agent 工具：
  {"type": "explore", "agent": "reviewer", "description": "审 diff", "prompt": "..."}
→ 子 agent 以 explore 的工具为上限，再按 reviewer 的白名单收窄，系统提示词追加 reviewer 正文，模型用 reviewer 的 model（若有）
```

用户可见结果：定义在主会话与子 agent 两处复用；`suga agent ls` 标出哪些定义可被派发；trace 与 chat 进度行显示子 agent 用了哪个定义。

## 名词

- 定义：第一期的 `agents/<name>.md`（`name/description/model/thinking/tools/read_only` + 正文）。
- 内置类型：`agent` 工具现有的 `explore`、`research`、`fork`、`worker`（`pkg/agentcore/tools/native/agent.go:19-25`、`agent_worker.go:16`）。
- 类型上限：内置类型的工具集（`internal/wiring/subagent.go:84-87`；worker 另见 `subagent_worker.go`）。

## 范围与非目标

范围：`agent` 工具新增可选参数 `agent`；宿主按定义收窄子 agent 的工具、追加提示词、选模型；schema 中列出可派发定义；trace/进度/`agent ls` 显示；chat 与 ACP、run 三个入口一致（子 agent 由同一 `wiring` 装配）。

非目标（deferred）：定义里写默认内置类型或新增字段；`fork` 使用定义（fork 带父会话全部上下文，叠加定义提示词语义不清）；按定义放宽任何能力；子 agent 再派子 agent 的规则变化；运行中热加载定义。

受影响项目：仅 suga。gofer（ACP 客户端）与 xhen（SDK）不需改动；xhen 经 SDK 创建的会话若未提供定义根目录，则无可派发定义，行为不变。

## 已确认事实与规范

- 子 agent 工具表：`subAgents.toolRegistry(kind)` 取类型上限，再 `applyDisabledTools`，再 `restrictToAllowed(registry, s.agentTools)`（主会话定义的白名单）（`internal/wiring/subagent.go:356-375`）；worker 同理（`subagent_worker.go:347`）。
- 子 agent 模型：`childModels(perCall)` 依次取父模型、`agents.model`、调用参数 `model`（必须是可切换模型集 `modelSpecs` 之一）（`subagent.go:308-330`）。
- 定义解析与收窄：`internal/agentdef` 的 `Load`/`Resolve`/`Check`；`Resolve` 只收窄（第一期不变式：任何定义都不超过不带 `--agent` 的同一命令）。
- 提示词：`personal.Config.AgentPrompt` 已存在，作为段内独立块持久化（`internal/personal/runner.go:98-101`、`segment.go:50`）。
- 工具 schema 进入请求前缀，变化会影响缓存命中（gofer memory `suga-cache-hit-focus`）。
- 规范：SR1403/SR1405（最小充分、不抽象）、GR108（装配只装配）、GR104（单文件 ≤1000 行）、GR110（CLI 真实分发测试，适用于 `agent ls` 变化）。

## 总体方案

1. **参数**：`agent` 工具新增可选字符串参数 `agent`（定义名）。仅当本会话有可派发定义时出现在 schema 中，值为 `enum`；描述里逐个列出 `名字: description`（最多 20 个，按名字排序，超出时只列前 20 个并提示 `suga agent ls`）。
2. **能力上限**：子 agent 的能力 = 内置类型上限 ∩ 主会话定义白名单（已有）∩ 被派发定义的白名单；被派发定义 `read_only: true` 时与 `worker` 组合直接拒绝（错误回给模型：“定义 X 只读，换 explore/research”）。`fork` 带 `agent` 拒绝。不能借定义得到类型上限外的工具。
3. **提示词与模型**：子 agent 的 `AgentPrompt` = 被派发定义正文；模型优先级：调用参数 `model` > 定义 `model` > `agents.model` > 父模型；定义的 `model` 必须在 `modelSpecs` 中，否则拒绝（与 per-call `model` 相同规则）。`thinking` 同理只在该模型支持时生效。
4. **加载时点**：主会话装配运行时时 `agentdef.Load` 一次并缓存列表（与第一期同一 `Roots`）；schema 在会话内稳定。派发时用缓存的定义（不在每次调用读文件），恢复会话时重新加载（与第一期 Q3=A 一致）。
5. **记录**：子会话 Meta 写 `agent`（与第一期同结构）；trace 子 agent 事件 attrs 加 `agent`；chat 进度行与报告页脚显示 `explore · reviewer`；`suga agent ls` 增一列/字段 `dispatchable`（无校验错误即为 true）。

## 架构

代码组织（参照第一期与 `internal/wiring` 现有分层，GR108）：

- `pkg/agentcore/tools/native/agent.go`：`AgentRequest` 加 `Agent string`；`AgentTool` 加 `SetDefinitions([]AgentChoice)`（名字+描述），schema/描述据此生成；校验 `fork`+`agent` 拒绝。不依赖 `internal/*`（`layering_test.go` 守住）。
- `internal/wiring/subagent.go`/`subagent_worker.go`：`subAgents` 持有 `defs agentdef.Listing` 与 `resolve` 函数；`toolRegistry`/`assembleWorker` 在现有 `restrictToAllowed(…, s.agentTools)` 之后再按被派发定义收窄；`childModels` 接受定义模型。单独新文件 `subagent_def.go` 放解析与校验，避免 subagent.go 超过 1000 行。
- `internal/wiring/runtime.go`：只把已加载的列表传给 `subAgents` 与 `AgentTool`（一行级接线，不加逻辑）。
- `internal/cli/agent.go`：`agent ls` 输出 `dispatchable`。

## 关键流程

```mermaid
sequenceDiagram
  participant M as 主会话模型
  participant T as agent 工具
  participant W as wiring.subAgents
  participant D as agentdef
  M->>T: agent{type, agent:"reviewer", prompt}
  T->>T: fork+agent？拒绝
  T->>W: RunAgent(req)
  W->>D: 缓存列表 Find("reviewer") + Resolve(只收窄)
  W->>W: 类型上限 ∩ 主定义白名单 ∩ reviewer 白名单；read_only+worker 拒绝
  W->>W: 选模型（参数 > 定义 > agents.model > 父）
  W-->>M: 报告（页脚含 reviewer）
```

失败（未知名、校验错误、只读+worker、模型不在集合内）都作为工具错误返回给模型，不中断主回合。

## 安全、数据、运维与回滚

- 安全：能力只收窄，复用第一期 `restrictToAllowed` 与 `Resolve`；子 agent 审批策略、外部来源守卫不变。项目定义的提示词进入子 agent 系统提示词，与第一期进入主会话同等信任（第一期 Q2=A：项目定义不需首次确认）。
- 数据：只新增 Meta/trace 字段，无迁移；旧版本读到新字段忽略。
- 缓存：schema 在会话内稳定；无定义时 schema 与现在逐字相同（验收项）。
- 回滚：revert 即可；无持久格式变化。

## 决策

- D1 参数而非新类型：定义与内置类型正交，类型决定能力上限，定义只收窄；避免“reviewer 能做什么”依赖定义内容推断。
- D2 `fork` 不支持定义（见非目标）。
- D3 schema 只在有定义时变化，保证无定义用户的请求前缀不变。

## 待确认事项

- Q1 哪些定义可被派发：**A 所有无校验错误的定义（推荐，最小）**；B 只有在头部写 `dispatch: true` 的定义（需新增字段，超出 scope freeze）。
- Q2 主会话以 `--agent X` 启动时，模型能否派发其他定义 Y：**A 能，但工具仍受 X 的白名单约束（推荐，符合“只收窄”）**；B 只能派发 X 自己。

## 结论与人工计划 Gate

完成两轴评审后请用户批准设计（含 Q1、Q2 选择）；批准只授权进入实施计划，不授权实施。

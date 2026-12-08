<!-- template_id: design; template_version: 1.2.0 -->
# 子 agent 使用 agent 定义（suga-fuqg 第二期）设计

> 状态：Draft 0.3 / 已批准（用户 2026-12-08 原话“批准 fuqg 第二期设计 0.3（Q1=A）”：Q1=A 项目与用户定义都可派发，`--no-project-rules` 排除项目定义；0.3 含第 2 轮后的未复核修订，已在 Gate 披露）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿：用户 2026-12-08 选定下一批“按推荐顺序进行”，第 1 项为 fuqg 第二期子 agent 类型 |
| 0.2 | 2026-12-08 | Claude | 第 1 轮两轴评审（均 PASS，无 CORE_BLOCKING）修订：加载由 cli 完成、经 `AgentOptions.Dispatch` 传入（M-1、S-4）；数据挂 agent_options.go、runtime.go ≤1000 行验收（M-2）；manifest 同步（M-3）；“可派发”含模型归一化后在可切换集合内，`agent ls` 只加不可派发原因（M-4、S-1）；thinking 对子 agent deferred（S-2）；ACP 每回合重载的影响写明（S-3）；白名单交集为空派发前拒绝（S-5）；项目定义自动进入 schema 的信任论证改引项目 skills 先例、`--no-project-rules` 排除项目定义、description 截断，Q1 增加选项 C（S-6）；scope freeze 列全接口面（M-5）；验收清单（M-6）；上限 20 的依据与 enum 同步截断（M-7、M-8） |
| 0.3 | 2026-12-08 | Claude | 第 2 轮纠正确认（两轴均 PASS，共 4 条 CORE_CORRECTIVE）后的**未复核修订**：`Dispatch` 改为 `[]agentdef.Definition`，派发时以空 Flags `Resolve`，主会话 `--model` 不改写被派发定义的模型（R2-2）；chat/run 无条件加载定义（不依赖 `--agent`），ACP 在 `acp.go:77` 之后无条件填（R2-1）；“可派发”判定由 wiring 导出唯一函数供 cli 过滤、`agent ls`、派发三处共用，`ManifestOptions` 增加 `Dispatch` 并由 manifest 命令填入（N-2）；流程图与“受影响项目”措辞对齐、`--no-project-rules` 列入接口面、“会话内稳定”限定 chat/run、README 行号更正（N-1、N-3、措辞残留） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。核心目标：主会话的模型能用 `agent` 工具按名派发一个 agent 定义（如只读的 reviewer），子 agent 带上该定义的提示词、模型与工具白名单。
- scope freeze：只收窄、不放宽，沿用第一期能力基准；不新增定义字段。对外接口面限于：`agent` 工具可选参数 `agent`（schema 与 `suga manifest`）、子会话 Meta `agent`、trace 子 agent 事件 attr `agent`、chat 进度行与报告页脚的定义名、`suga agent ls` 的不可派发原因（文本一列、JSON 字段 `dispatch_error`）；chat/run 已有的 `--no-project-rules` 增加“排除项目定义的派发”这一含义（ACP 无此开关，不适用）。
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

受影响项目：仅 suga。gofer（ACP 客户端）与 xhen（SDK）不需改动；`AgentOptions.Dispatch` 零值即无可派发定义：xhen 经 SDK 创建的会话不填它，行为不变。

## 已确认事实与规范

- 子 agent 工具表：`subAgents.toolRegistry(kind)` 取类型上限，再 `applyDisabledTools`，再 `restrictToAllowed(registry, s.agentTools)`（主会话定义的白名单）（`internal/wiring/subagent.go:356-375`）；worker 同理（`subagent_worker.go:347`）。
- 子 agent 模型：`childModels(perCall)` 依次取父模型、`agents.model`、调用参数 `model`（必须是可切换模型集 `modelSpecs` 之一）（`subagent.go:308-330`）。
- 定义解析与收窄：`internal/agentdef` 的 `Load`/`Resolve`/`Check`；`Resolve` 只收窄（第一期不变式：任何定义都不超过不带 `--agent` 的同一命令）。
- 提示词：`personal.Config.AgentPrompt` 已存在，作为段内独立块持久化（`internal/personal/runner.go:98-101`、`segment.go:50`）。
- 工具 schema 进入请求前缀，变化会影响缓存命中（gofer memory `suga-cache-hit-focus`）。
- 规范：SR1403/SR1405（最小充分、不抽象）、GR108（装配只装配）、GR104（单文件 ≤1000 行）、GR110（CLI 真实分发测试，适用于 `agent ls` 变化）。

## 总体方案

1. **参数**：`agent` 工具新增可选字符串参数 `agent`（定义名）。仅当本会话有可派发定义时出现在 schema 中；`enum` 与描述同一组：按名字排序取前 20 个，描述逐个列出 `名字: description`（description 截到 120 字符），超出 20 个时描述末尾提示其余见 `suga agent ls`。上限 20 的依据：每项约 40–150 字符，20 项约 3KB，控制 schema 体量（每次请求都带）；`agents.*` 现无对应配置，需要时再加。
   - 可派发的判定只有一个归属：`internal/wiring/subagent_def.go` 导出的判定函数（它持有类型上限与可切换模型集），cli 过滤 `Dispatch`、`agent ls` 的原因列与派发时的复核都调用它。
   - 可派发 = 第一期 `Check` 无错误，且定义的 `model`（若有）按可切换模型集的 `Ref()` 归一化后存在（与调用参数 `model` 同一校验），且三方白名单交集（见 2）对至少一个内置类型非空。不可派发的定义不进 schema，`agent ls` 显示原因。
   - `--no-project-rules` 时项目定义不可派发（只剩用户定义），与它排除项目规则一致。
2. **能力上限**：子 agent 的能力 = 内置类型上限 ∩ 主会话定义白名单（已有）∩ 被派发定义的白名单；被派发定义 `read_only: true` 时与 `worker` 组合直接拒绝（错误回给模型：“定义 X 只读，换 explore/research”）。`fork` 带 `agent` 拒绝。本次调用的交集为空时派发前拒绝（错误写明交集为空，不起一个无工具的子 agent）。不能借定义得到类型上限外的工具：子会话只注册 catalog 中类型白名单内的工具，无 MCP/late 工具、无 `agent`/`task` 工具（评审 S 轴核实）。
3. **提示词与模型**：子 agent 的 `AgentPrompt` = 被派发定义正文；模型优先级：调用参数 `model` > 定义 `model` > `agents.model` > 父模型；定义 `model` 的校验见 1。定义的 `thinking` 对子 agent 不生效（子 agent 现在没有 thinking 通路，`childModels` 固定传空），`agent ls` 不因此报错，README 注明。
4. **加载时点**：由 `internal/cli` 在打开运行时前加载并校验（复用第一期 `agentRoots`/`agentChecks` 与 `agentdef.Load/Check`，不在 wiring 重做加载），结果作为 `wiring.AgentOptions.Dispatch`（`[]agentdef.Definition`，含 description 与来源）传入；派发时 wiring 对被选中的定义以空 `agentdef.Flags` 调 `Resolve`，因此主会话的 `--model`、`--read-only` 等命令行参数不会改写被派发定义（能力上限由第 2 条的交集保证）。加载不依赖 `--agent`：chat/run 当前唯一的加载点 `applyAgent` 在没有 `--agent` 时提前返回（`internal/cli/agent_flag.go:100-102`），实现须改为无条件加载列表、仅主会话定义的应用仍以 `--agent` 为条件；ACP 在 `internal/cli/acp.go:77` 之后、`if agent != nil` 分支之外填入。零值 = 无可派发定义，xhen 经 SDK 的会话因此不受影响。
   - chat、run：进程启动时加载一次，因此 chat/run 会话内 schema 稳定；恢复会话时重新加载（与第一期 Q3=A 一致）。
   - ACP：每个 prompt 重开运行时（`internal/cli/acp.go`），列表随之每回合加载。定义文件在会话中途被改动时，下一回合 schema 随之变化，前缀缓存失效一次；文件不变时 schema 逐字相同。本期接受这一点，不在 ACP 会话状态里另缓存（SR1403）。
5. **记录**：子会话 Meta 写 `agent`（与第一期同结构）；trace 子 agent 事件 attrs 加 `agent`；chat 进度行与报告页脚显示 `explore · reviewer`；`suga agent ls` 对不可派发的定义加原因（文本一列，JSON `dispatch_error`；空 = 可派发）。

## 架构

代码组织（参照第一期与 `internal/wiring` 现有分层，GR108）：

- `pkg/agentcore/tools/native/agent.go`：`AgentRequest` 加 `Agent string`；`AgentTool` 加 `SetDefinitions([]AgentChoice)`（名字+描述），schema/描述据此生成；校验 `fork`+`agent` 拒绝。不依赖 `internal/*`（`layering_test.go` 守住）。
- `internal/wiring/agent_options.go`：`AgentOptions` 加 `Dispatch []agentdef.Definition`；可派发判定（导出）与派发校验（交集、只读+worker、fork、空 Flags `Resolve`）放新文件 `internal/wiring/subagent_def.go`。
- `internal/wiring/subagent.go`/`subagent_worker.go`：`toolRegistry`/`assembleWorker` 在现有 `restrictToAllowed(…, s.agentTools)` 之后再按被派发定义收窄；`childModels` 接受定义模型。
- `internal/wiring/runtime.go`（现 996 行）：只把 `opts.Agent.Dispatch` 交给 `subAgents` 与 `AgentTool`，不加逻辑；验收 ≤1000 行。
- `internal/wiring/manifest.go:620-631`：`ManifestOptions` 加 `Dispatch`，同样经判定函数后调用 `SetDefinitions`，`suga manifest` 的 schema 与真实请求一致。
- `internal/cli`：chat/run 无条件加载并填 `Dispatch`（见 4），ACP 同上，manifest 命令填 `ManifestOptions.Dispatch`；`agent ls` 调判定函数输出不可派发原因。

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
  W->>W: 在 Dispatch 中按名找 reviewer，复核可派发
  W->>D: Resolve(reviewer, 空 Flags)（只收窄）
  W->>W: 类型上限 ∩ 主定义白名单 ∩ reviewer 白名单；read_only+worker 拒绝
  W->>W: 选模型（参数 > 定义 > agents.model > 父）
  W-->>M: 报告（页脚含 reviewer）
```

失败（未知名、校验错误、只读+worker、模型不在集合内）都作为工具错误返回给模型，不中断主回合。

## 安全、数据、运维与回滚

- 安全：能力只收窄，复用第一期 `restrictToAllowed` 与 `Resolve`；子 agent 审批策略、外部来源守卫不变。与第一期不同，项目定义的 description 会自动进入主会话 schema、由模型决定派发，不再以用户显式选择为前提。信任依据改为项目 skills 的先例：工作区 `.agents/skills` 与 `skills` 下的 skill 描述同样自动进入 skills 列表并由模型选用（README:202、209）；项目 AGENTS.md 同样自动进入系统提示词。缓解：description 截断、`--no-project-rules` 排除项目定义、能力只收窄（最坏情况是被诱导派发一个更窄的子 agent）。若不接受此前提，选 Q1=C。
- 数据：只新增 Meta/trace 字段，无迁移；旧版本读到新字段忽略。
- 缓存：chat/run 的 schema 在会话内稳定，ACP 见 4；无定义时 schema 与现在逐字相同（验收项）。
- 回滚：revert 即可；无持久格式变化。

## 决策

- D1 参数而非新类型：定义与内置类型正交，类型决定能力上限，定义只收窄；避免“reviewer 能做什么”依赖定义内容推断。
- D2 `fork` 不支持定义（见非目标）。
- D3 schema 只在有定义时变化，保证无定义用户的请求前缀不变。

## 待确认事项

- Q1 哪些定义可被派发：**A 所有可派发的定义，含项目与用户（推荐，与项目 skills 同等信任）**；B 只有在头部写 `dispatch: true` 的定义（需新增字段，超出 scope freeze）；C 只派发用户定义（`$SUGA_HOME/agents`），项目定义只能经 `--agent` 用于主会话。
- Q2 主会话以 `--agent X` 启动时，模型能否派发其他定义 Y：**A 能，但工具仍受 X 的白名单约束（推荐，符合“只收窄”）**；B 只能派发 X 自己。

## 验收要点（供计划细化）

- 单测：交集计算、只读+worker/fork/空交集拒绝、模型归一化与优先级、无定义时 schema 与 manifest 逐字不变、有定义时 enum/描述截断；反向验证（去掉收窄确认会失败）。
- `suga agent ls` 经 `app.Run` 分发的测试（GR110），含不可派发原因。
- ptye2e：chat 中假模型派发 reviewer，进度行/页脚显示定义名，trace 有 `agent` attr，写工具不在子 agent 工具表。
- 真实 provider 一轮带工具调用的派发；ACP probe（`acp_probe.py`）一轮派发。
- runtime.go ≤1000 行；`pkg/agentcore` 分层测试通过。

## 结论与人工计划 Gate

完成两轴评审后请用户批准设计（含 Q1、Q2 选择）；批准只授权进入实施计划，不授权实施。

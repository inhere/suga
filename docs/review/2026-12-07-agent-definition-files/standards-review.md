# agent 定义文件设计 — 规范/治理评审

- 评审轴：Standards/Governance
- 轮次：1
- 候选：d7e5ef59（docs/design/2026-12-07-agent-definition-files-design.md，Draft 0.1）
- 结论：PASS（无 CORE_BLOCKING；5 条 CORE_CORRECTIVE 应在写计划前修进设计）
- 方式：只读；规范依据为已加载 payload（design-contract、planning-core-rigorous、SR1403/1405/1409/1410、GR104/108、SR2004）与仓库 AGENTS.md；设计行号按候选文件计。

## 合同完整性摘要

模板头（template_id 1.2.0）、`Draft 0.1`、修订记录、思考模式/核心目标/scope freeze/review budget/停止条件（:14-17）、背景、名词、范围非目标、事实带证据、方案、架构、流程、安全回滚、决策、待确认、Gate（:126-128）齐全。缺“受影响项目”（见 M-5）。SR1409 选 Full 正确：改变工具与审批边界、引入新指令来源，且 suga 有公开 tag（v0.x）。

## 发现

### M-1 CORE_CORRECTIVE / AUTHORITY — 决策抢先回答了待确认项，D2 无用户依据
- 证据：issue suga-fuqg 05:57 评论列“待用户定：格式、用途（主会话/子 agent）、安全边界”，用户之后只定了格式（08:26“按你建议先用 md”）。设计把用途写成 D2（:113），把安全边界写成 D3/D4（:114-115），而 Q1/Q3（:122,:124）又在问同一件事；D7（:118）与 Q2（:123）同理。D3 已假定 Q1=A。
- 问题：design-contract 质量检查要求“区分已确认事实、决策、提案和开放问题”；用户批准时无法分辨哪些是已定、哪些待选，D2 实为用户待定的核心选择却列为决策。
- 修法：D2 改为 Q4（推荐 A：第一期只主会话）或注明“作者提案，随 Q 批准”；D3/D4/D7 改写为“按 Q1/Q3/Q2 的选择”，不在决策节预设答案。
- user_visible_effect: false

### M-2 CORE_CORRECTIVE / SR1403·SR1410 — 推荐项超出最小充分，且与安全边界冲突
- 证据：Q1 推荐 A（用户定义可放宽，:122），理由是“一条命令就可写”；而现有 `--allow-write`/`--approve` 已能做到（run.go:286-288）。规格轴 S-1 证明放宽字段在现有保护机制外。范围还含 `skills` 限制字段（:66）、ACP select（:86）、恢复按名重载（:77），用户原话只有“定义一个 agent，看看怎么设计”。
- 问题：SR1410 默认最小充分方案，重机制须证明局部方案不足；放宽字段带来新的受保护面却只省一个命令行参数。
- 修法：Q1 推荐改为 B（第一期只收窄），放宽列入 deferred 并写触发条件；`skills` 字段若无现成用例按 SR1405 移入 deferred，或在背景里给出用例。ACP select 与恢复沿用可保留，但需在背景写明用户结果（gofer/IDE 经 ACP 使用）。
- user_visible_effect: true（第一期可用字段）

### M-3 CORE_CORRECTIVE / GR108·SR2004 — 策略逻辑放在装配层，新包放进公开 pkg
- 证据：`internal/wiring/agentdef.go` 承担“按来源检查放宽字段、合并进 Options、工具名校验”（:84）——来源判定与交集规则是安全策略业务逻辑，GR108 要求装配只连线。新包放在 `pkg/agentcore/agentdef`（:83），pkg/agentcore 是 xhen 经 SDK 使用的公开能力层（AGENTS.md 分层一节），且 layering_test.go:35-38 要求新包登记依赖表。
- 问题：策略在 wiring 里难以脱离运行时单测；定义文件格式是 suga 产品配置，进入公开 API 后变更受兼容约束，且无内核/native 使用方。
- 修法：解析、来源与收窄/交集规则放 `internal/agentdef`（或 `internal/config`），给出纯函数 `Resolve(defs, cliFlags) (Effective, error)`；wiring 只调用并把结果填入 Options。若坚持放 pkg，按 SR2004 在“代码组织”写理由并列出 layering 表新增项。参照写全：skills 发现在 wiring/skills.go，gofer roles 的仓库路径。
- user_visible_effect: false

### M-4 CORE_CORRECTIVE / GR104 — runtime.go 已 993 行
- 证据：`wc -l internal/wiring/runtime.go` = 993；设计要给 `Options` 加白名单、定义来源等字段并在 Open 合并（:84,:91）。
- 修法：设计或计划写明新增字段/合并代码放新文件（如 `wiring/agentdef.go` 内定义嵌入结构 `Options.Agent`），runtime.go 只加一行引用；必要时先拆 Options 到 `options.go`。
- user_visible_effect: false

### M-5 CORE_CORRECTIVE / 合同·三项目分工 — 未写受影响项目与 gofer/xhen 的边界
- 证据：design-contract 必需内容含“受影响项目”；设计只在 :81 提“参照 gofer roles”。AGENTS.md 三项目分工：人设与意图属 xhen，执行编排与 roles 属 gofer，suga 是执行引擎；“新功能先按归属落到对应项目；不在另一侧复制一套”。
- 问题：定义文件含提示词、模型、工具，易与 gofer `roles.<name>`（填 agent/model/提示）及 xhen 人设重叠，设计未说明谁是真源、gofer 是否改为传 `--agent`。
- 修法：加一段“受影响项目”：本期只改 suga；agent 定义是 suga 的执行预设（工具/权限/提示），不承载人设；gofer roles 可选择传 `--agent <name>`，连接契约不变、gofer 不复制定义解析；xhen 经 sugasdk 不受影响（或写明 SDK 是否暴露该选项，属 deferred）。
- user_visible_effect: false

### M-6 SUGGESTION / SR1409 — 暴露度引用可核实事实
- :16 写“suga 有公开 release”，建议附可核对事实（tag 名、发布渠道/安装方式），与同仓库前例评审 S-5 一致。

### M-7 SUGGESTION / 事实与提案分开 — 背景中的用户意图
- :21 “用户希望为常用角色（评审、只读调研、写代码）各存一份定义”未见用户原话（issue 只有“定义一个 agent”），建议标为作者推断或引用来源。

### M-8 SUGGESTION / CLI 命名与测试
- 新顶层 `suga agents`（:85）与现有配置命名空间 `agents.*`（子 agent 设置，config/agents.go:12-33、settings_registry.go:204-212）同名不同义，建议在 README 区分或改名（如 `suga agent ls`）。计划须含经 `app.Run` 分发的 `--agent` 与 `agents ls` 测试（GR110），参数声明遵守 SR2003；`--agent` 在 run.go 的共用 `NewPersonalCommand` 里注册一次即覆盖 chat/run（run.go:265-291），:85 “run.go/chat.go 加”可简化。

## 待确认事项评价

Q1、Q2、Q3 都是用户该拍板的核心问题（权限放宽、恢复语义、项目信任）；但 Q1/Q2 的推荐项与规格轴 S-1 冲突，应改推荐或补保护机制。缺 D2 对应的问题（M-1）。

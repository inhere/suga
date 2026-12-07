<!-- template_id: design; template_version: 1.2.0 -->
# agent 定义文件（agents/<name>.md）设计

> 状态：Draft 0.2 / 已批准（用户 2026-12-07 原话“fuqg 设计 0.2 按 A/A/A 批准”：Q1=A 只用于主会话，子 agent 类型第二期；Q2=A 项目定义不需首次确认；Q3=A 恢复用最新内容）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿：用户 2026-12-07 要求“支持加载 agents/xxx.yaml 定义一个 agent”，后定“suga-fuqg 按你建议先用 md”，旧 `config/agents/*.md` 改写为示例 |
| 0.2 | 2026-12-07 | Claude | 第 1 轮两轴评审修订：第一期所有定义只能收窄，去掉 `allow_write`/`approve`，项目定义只在值构成放宽时报错（S-1、M-2、S-6）；`skills` 字段 deferred（M-2）；工具白名单两阶段应用、MCP 与子 agent、与 `tools.disabled` 的交集、示例用真实工具名（S-2）；ACP 选择时点、会话内固定、mode 不能放宽、load/resume（S-3）；定义正文独立持久化、模型优先级、`--session-id`、读 Meta 位置（S-4）；事实更正（S-5）；冲突行为与命令行提示一致（S-7）；Q3 引 `project_trust` 先例（S-8）；用途改为待确认、决策不预设 Q 的答案（M-1）；新包 `internal/agentdef`、runtime.go 不加逻辑（M-3、M-4）；受影响项目与 gofer/xhen 边界（M-5）；发布事实、背景意图标注、命名与 GR110（M-6–M-8） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。核心目标：用户能在一个 md 文件里定义一个具名 agent（提示词、模型、工具、只读），用 `--agent <name>` 启动会话。
- scope freeze：只收窄、不放宽；子 agent 类型（待 Q1）、`skills` 限制、放宽字段、per-agent 预算/hooks/mcp/审批规则均 deferred。
- 暴露度：Full（SR1409）：引入新的指令来源（项目目录内的提示词），触及工具边界；suga 有公开 release（tag `v0.63.0`，GitHub 公开仓库，`make install` 与 release 二进制安装）。
- review budget：两轴独立评审，ledger schema 2.2.0；第 2 轮起只因上一轮开放的 `CORE_BLOCKING` 进行；停止条件同 `planning-core-rigorous.md`。

## 背景与目标

用户原话（2026-12-07，issue `suga-fuqg`）：“支持加载 agents/xxx.yaml 定义一个 agent”，格式后定为 md。作者推断的用法：为常用角色（如只读评审、调研）各存一份定义，启动时按名选用，替代每次手敲 `--model`、`--read-only`、`--append-system-prompt`。用户可见结果：

```text
suga chat --agent reviewer
suga run --agent researcher -p "调研 X"
suga agent ls            # 列出定义、来源与校验错误
```

ACP 客户端（gofer、IDE）在会话配置里多一个 “Agent” 选择。

## 名词

- agent 定义：一个 `<name>.md` 文件，开头 yaml frontmatter，正文为提示词。
- 用户定义：`$SUGA_HOME/agents/` 下；项目定义：`<workspace>/.suga/agents/` 下。
- 收窄：相对不带 `--agent` 时同一会话的能力，减少工具、设为只读、换已配置模型、追加提示词。放宽：增加写权限、审批档、工具或请求去向。

## 范围与非目标

范围：`internal/agentdef`（解析、发现、收窄规则）、`--agent`（chat、run）、ACP 选项、会话记下 agent 并在恢复时沿用、`suga agent ls`、改写 `config/agents/*.md` 为示例、README 与 CHANGELOG。

受影响项目：只改 suga。agent 定义是 suga 的执行预设（工具、只读、模型、追加提示），不承载人设与意图（属 xhen）；gofer `roles.<name>` 需要时传 `--agent <name>`，连接契约不变，gofer 不复制定义解析；xhen 经 `sugasdk` 不受影响，SDK 是否暴露该选项 deferred。

非目标（deferred）：子 agent 类型（见 Q1）；放宽字段（`allow_write`、`approve` 等，放宽仍用命令行与受保护键）；`skills` 限制；per-agent 预算、hooks、mcp、审批规则；yaml 单文件格式；运行中切换 agent。

## 已确认事实与规范

1. 没有按名选预设的机制；`config/agents/{architect,coder,reviewer}.md` 无代码引用，字段 `name/role/expertise/tools/constraints` 不是 suga 的字段；工具名需按 catalog 核对（`file_grep`、`file_find`、`shell_exec` 等，`pkg/agentcore/tools/native/catalog.go:123-208`）。
2. `config.yaml` 与 `.env` 只从 `SUGA_HOME` 读，不读项目目录（`internal/config/load.go:89-91`）。
3. 受保护键 71 个（`internal/config/settings_registry.go:114-330`，如 `tools.allow_write`、`tools.approval`、`mcp.servers`、`models.decision`、`tools.approval_rules.project_trust` :328）；受保护快照只比对 config 文件（`protected_snapshot.go:32-37`）；`IsProtectedPath` 只拦文件工具，`shell_exec` 可写 `$SUGA_HOME` 下的任意文件（`tools/rules/rules.go:232-238`）。`<ws>/.suga` 在受保护路径内（`rules.go:293-297`）。`ApprovalMode` 不来自配置（`internal/wiring/runtime.go:56-58`）。
4. `models.decision` 不能用于对话位置（`internal/config/providers.go:761-772` `checkNotDecisionModel`）；`--model` 经 `ResolveModel` 只解析到已配置 provider。
5. skills 发现参照：`defaultSkillRoots` 先 workspace 后 `SUGA_HOME`（`internal/wiring/skills.go:72-91`）；frontmatter 解析 `pkg/agentcore/skills/parser.go:43-67`。
6. 主会话参数：`--model`、`--thinking`、`--read-only`、`--allow-write`、`--approve`、`--append-system-prompt`（`internal/cli/run.go:276-291`），在 `NewPersonalCommand`（`run.go:259`）注册，chat 与 run 共用。`--approve trust` 与 `--read-only` 同时给出时现为提示而非报错（`run.go:144-147`）。
7. 追加提示词是段上下文单一 `append_prompt` 节，调用方给了值就整体替换已存值（`internal/personal/segment.go:184-189`）；chat 恢复时在装配前从 `Meta["model"]` 取上次 `:model`（`run.go:148-162`）；`--session-id` 也续用已有会话（`run.go:633-640`）。
8. 工具两阶段注册：`lateToolNames`（agent、memory、skill、task、tool_search 等，`internal/wiring/capabilities.go:157`）与 MCP 工具在快照后注册；`applyDisabledTools` 对照 `native.Catalog()` 报未知名（`tools_disabled.go:18-30`）。
9. ACP 每个 prompt 重开运行时，会话状态只有 cwd/servers/mode/always（`internal/acpserver/server.go:305-321`）；mode 可经 `session/set_mode` 或 config option 在 default/read_only 间切换（`config_options.go:101-112`）；另有 `session/resume`（`session_list.go:194`）。
10. 项目审批规则须经 `tools.approval_rules.project_trust` 的 SHA-256 钉住才生效（`internal/config/approval_rules.go:100-109`）。
11. 规则：GR104（`runtime.go` 993 行）、GR107、GR108、GR110、SR2003、SR2004。

## 总体方案

文件格式：

```markdown
---
name: reviewer            # 必填，须与文件名一致，[a-z0-9_-]{1,32}
description: 只读评审改动，指出缺陷
model: deepseek/ds-flash  # 可选，同 --model 写法，只能解析到已配置 provider
thinking: low             # 可选
tools: [file_read, file_grep, file_find, file_list, shell_exec]  # 可选白名单；缺省=不限制
read_only: true           # 可选
---
提示词正文（追加到系统提示，不替换基础提示）
```

- 发现：`<workspace>/.suga/agents/*.md` 与 `$SUGA_HOME/agents/*.md`，同名项目优先；启动时打印一行来源（`agent reviewer (project .suga/agents/reviewer.md)`），ACP 选项标签带来源，`suga agent ls` 列出全部及错误（单个文件出错不中断列表）。
- 只收窄：定义的每个字段只能收窄（见名词）；第一期没有放宽字段，所以用户定义与项目定义规则相同。`read_only: false` 合法（等于不设）。未知字段报错，旧格式的 `role/expertise/constraints` 和常见外来字段（如 `color`）给迁移提示。
- 合并（纯函数 `agentdef.Resolve(def, flags) (Effective, error)`）：命令行 `--model` > 会话上次 `:model` > 定义 `model`；`--read-only` 可再收窄；`--allow-write` 遇定义 `read_only: true` 报错；`--approve trust` 遇定义只读按现有行为提示（事实 6），不改变只读。
- 工具白名单：与 `tools.disabled` 同样两阶段应用——第一阶段校验名字（catalog、late 工具、MCP 的 `server/tool` 名），未知名报错；最终注册集合 = 原集合 − disabled ∩ 白名单。白名单里写了已被 disabled 的名字视为已知、不注册，`agent ls` 标出。子 agent：子 agent 工具 = 类型白名单 ∩ 定义白名单；白名单不含 `agent` 时不注册 agent 工具，不含写工具时 worker 无写工具。
- 提示词持久化：定义正文作为段上下文独立的 `agent_prompt` 节，与 `append_prompt` 分开，两者都追加（定义在前），恢复时互不覆盖。
- 会话：`Meta["agent"]` 记名字与来源；恢复（`--resume`、`--session-id`、ACP load/resume）在 cli 装配前读 Meta，未给 `--agent` 时按名重新加载；给了不同名字报错，需开新会话；原会话无 agent 时给 `--agent` 也报错。定义已删除则报错。

## 架构

代码组织（参照 skills 发现与 gofer `roles`，SR2004）：

- `internal/agentdef`（新）：`Parse`、`Load(roots)`、`Definition`、校验、`Resolve`（合并与收窄规则，纯函数，单测覆盖）；不放 `pkg/agentcore`（产品配置，无内核使用方）。
- `internal/wiring/agent_options.go`（新）：只把 `Effective` 填进 `Options`（新增 `Options.Agent` 嵌入结构定义在此文件），并在两阶段注册处调用白名单过滤；`runtime.go` 只加字段引用一行。
- `internal/cli`：`--agent` 在 `NewPersonalCommand` 注册一次；恢复路径读 Meta；新 `agent.go` 实现 `suga agent ls [--json]`（单数，避免与配置 `agents.*` 子 agent 设置混淆）。
- `internal/acpserver`：会话状态记 agent；config option “Agent”。
- `config/agents/*.md`：改写为新格式示例（真实工具名）。

```text
cli --agent / Meta["agent"] / ACP select --> agentdef.Load([ws/.suga/agents, home/agents])
   --> agentdef.Resolve(def, flags) --> wiring 填 Options --> OpenCLI/Open
   --> 段上下文 agent_prompt 节；Meta["agent"]；两阶段注册后按白名单过滤
```

## 关键流程

1. 启动：找不到、解析失败、校验失败都在打开会话前报错退出（退出码同参数错误），不回退为无 agent。
2. ACP：`session/new` 后、首个 prompt 前可设 Agent；之后只显示。定义在会话内固定：首个 prompt 时读一次并缓存在会话状态，后续每回合重开运行时用缓存，不重读文件。定义 `read_only: true` 时 mode 只提供 read_only，`set_mode` 到 default 拒绝。`session/load`、`session/resume` 从 Meta 恢复并重新加载。
3. 恢复：读 `Meta["agent"]` → 重新加载同名定义（取最新内容，见 Q3）→ `Resolve`。因为定义只能收窄，最新内容不会让恢复的会话获得原会话没有的能力。

## 安全、数据、运维与回滚

- 只收窄消除了 S-1 的路径：模型即使用 shell 改写 `$SUGA_HOME/agents/*.md`，也只能让会话少些能力或换已配置模型、改提示词；写权限、审批档仍只来自命令行与受保护键。
- 提示词：项目定义正文与项目 AGENTS.md 同级（打开工作区即选择信任的指令），不标记会话不可信；差别是 AGENTS.md 自动加载，项目定义需用户显式 `--agent`。是否需要首次确认见 Q2。
- 请求去向：`model` 只能解析到 config.yaml 已配置的 provider，与 `--model`、ACP 模型选择同级，不新增目的地；`models.decision` 类判断模型报错。注意费用放大：项目定义可选最贵的已配置模型，启动行显示所用模型。
- 同名覆盖：项目定义会顶替用户同名定义，启动行与 ACP 标签显示来源。
- 无数据迁移；`Meta["agent"]` 与 `agent_prompt` 为新增，旧版本忽略。回滚 revert 即可。

## 决策

- D1 格式只支持 md + frontmatter（用户 2026-12-07）。
- D2 第一期只收窄：无放宽字段，项目与用户定义规则相同；放宽 deferred。
- D3 未知字段报错并给迁移提示。
- D4 新包 `internal/agentdef`，wiring 只填 Options（GR108）；`runtime.go` 不加逻辑（GR104）。
- D5 定义正文独立持久化为 `agent_prompt`；模型优先级 命令行 > 会话 `:model` > 定义。
- D6 验证：`agentdef` 单测（解析、校验、Resolve 组合表）；`--agent` 与 `agent ls` 经 `app.Run` 分发测试（GR110）；ACP 选项与 mode 拒绝的测试；恢复路径测试。

## 待确认事项

- Q1 用途：A 第一期只用于主会话（推荐，最小）；B 同时作为 `agent` 工具的子 agent 类型，让模型能派发 reviewer 等。
- Q2 项目定义首次使用是否确认：A 不确认（推荐：只能收窄、需显式 `--agent`；与项目审批规则需 `project_trust` 钉住不同，后者可放宽）；B 像 `project_trust` 一样按内容 SHA-256 钉住，变了要在终端确认。
- Q3 恢复会话时定义已修改：A 用最新内容（推荐：只收窄下不会放宽，与规则文件一致）；B 记内容指纹，变了先提示。

## 结论与人工计划 Gate

按 D1–D6 与 Q1–Q3 的选择实施；按推荐预计 10–12 个文件、约 500 行（含测试）。需用户定 Q1–Q3 并批准本设计后再写计划；本设计不授权实施。

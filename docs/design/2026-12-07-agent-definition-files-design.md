<!-- template_id: design; template_version: 1.2.0 -->
# agent 定义文件（agents/<name>.md）设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿：用户 2026-12-07 要求“支持加载 agents/xxx.yaml 定义一个 agent”，后定“suga-fuqg 按你建议先用 md”，旧 `config/agents/*.md` 改写为示例 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。核心目标：用户能在一个 md 文件里定义一个具名 agent（提示词、模型、工具、只读），用 `--agent <name>` 启动主会话。
- scope freeze：第一期只做主会话（chat、run、ACP）选用；子 agent 类型、按 agent 配预算、hooks、mcp 白名单均 deferred。
- 暴露度：Full（SR1409）：引入新的指令来源（项目目录内的提示词），触及工具与权限边界；suga 有公开 release。
- review budget：两轴独立评审，ledger schema 2.2.0，第 1 轮全 PASS 即止；停止条件同 `planning-core-rigorous.md`。

## 背景与目标

用户希望为常用角色（评审、只读调研、写代码）各存一份定义，启动时按名选用，而不是每次手敲 `--model`、`--read-only`、`--append-system-prompt`。用户可见结果：

```text
suga chat --agent reviewer
suga run --agent researcher -p "调研 X"
```

ACP 客户端在会话配置里多一个 “Agent” 选择。`suga agents ls` 列出可用定义及来源与校验错误。

## 名词

- agent 定义：一个 `<name>.md` 文件，开头 yaml frontmatter，正文为提示词。
- 用户定义：`$SUGA_HOME/agents/` 下的定义；项目定义：`<workspace>/.suga/agents/` 下的定义。
- 收窄 / 放宽：相对不带 `--agent` 时同一会话的能力，减少工具或写权限为收窄；增加为放宽。

## 范围与非目标

范围：解析与发现、`--agent`（chat、run）、ACP 选项、会话记下 agent 名并在恢复时沿用、`suga agents ls`、改写 `config/agents/*.md` 为示例、README 与 CHANGELOG。

非目标（deferred）：作为 `agent` 工具的子 agent 类型；per-agent 预算、hooks、mcp 服务器、审批规则；yaml 单文件格式（用户定先用 md）；运行中切换 agent。

## 已确认事实与规范

1. 没有按名选预设的机制；`config/agents/{architect,coder,reviewer}.md` 无代码引用，字段 `name/role/expertise/tools/constraints`，工具名 `shell_exec` 不是真实工具名（`config/agents/reviewer.md:9-11`）。
2. `config.yaml` 与 `.env` 只从 `SUGA_HOME` 读，不读项目目录（`internal/config/load.go:90-93` 注释）。
3. 受保护键 71 个，含 `tools.allow_write`、`tools.approval`、`tools.shell`、`mcp.servers`、`agents.worker`、`models.judge`、`models.decision`（`internal/config/settings_registry.go:114-259`）；`models.decision` 不能用于对话位置（`internal/config/providers.go:761-772` 的 `checkNotDecisionModel`）。
4. skills 发现参照：`defaultSkillRoots` 先 workspace 后 `SUGA_HOME`，同名 workspace 覆盖用户（`internal/wiring/skills.go:72-91`）；frontmatter 解析 `pkg/agentcore/skills/parser.go:43-67`（CRLF、BOM、空 frontmatter）。
5. 主会话可调参数已有：`--model`、`--thinking`、`--read-only`、`--allow-write`、`--approve`、`--append-system-prompt`（`internal/cli/run.go:276-291`），对应 `wiring.Options`（`internal/wiring/runtime.go:28-100`），入口 `OpenCLI`（`:253`）与 `Open`（`:399`）。
6. 追加提示词作为段上下文的 `append_prompt` 节持久化，恢复时沿用（`internal/personal/segment.go:49,113,184-189,288`）；会话 `Meta` 为自由键（`internal/personal/store/types.go:156-166`）。
7. 工具名校验参照 `applyDisabledTools`：对照 `native.Catalog()` 报未知名（`internal/wiring/tools_disabled.go:18-30`）。
8. ACP 会话配置已有 model 与 mode 两个 select（`internal/acpserver/config_options.go:20-50`）。
9. 规则：GR107 入口薄、GR108、GR110、SR2003、SR2004；项目规则文件（AGENTS.md 链）已作为可信指令加载（`internal/wiring/context.go`）。

## 总体方案

文件格式：

```markdown
---
name: reviewer            # 必填，须与文件名一致，[a-z0-9_-]{1,32}
description: 只读评审改动，指出缺陷
model: deepseek/ds-flash  # 可选，同 --model 写法
thinking: low             # 可选
tools: [file_read, grep, glob, shell]   # 可选，白名单；缺省=不限制
read_only: true           # 可选
skills: [go-review]       # 可选，限制可加载的 skills；缺省=不限制
allow_write: true         # 仅用户定义可用（放宽）
approve: auto             # 仅用户定义可用（放宽）
---
提示词正文（追加到系统提示，不替换基础提示）
```

- 发现：`<workspace>/.suga/agents/*.md` 与 `$SUGA_HOME/agents/*.md`，同名项目优先；`suga agents ls` 显示来源与错误。
- 应用顺序：配置 → agent 定义 → 命令行。命令行对同一项优先（如 `--model`），但最终能力取“定义允许”与“命令行要求”的交集：定义 `read_only: true` 时 `--allow-write` 报错；`tools` 白名单之外的工具不注册。
- 收窄字段（项目与用户定义都可用）：`model`、`thinking`、`tools`、`read_only`、`skills`、正文。
- 放宽字段（仅用户定义）：`allow_write`、`approve`；项目定义写了即加载失败并报错（不静默忽略）。其余放宽项（mcp、worker、env、add-dir、审批规则）第一期不提供字段。
- 会话：`Meta["agent"]` 记名字与来源；恢复时若未给 `--agent` 则按名重新加载（文件已改则用新内容，`suga sessions show` 可见名字）；给了不同的名字报错，需 `--from` 开新会话。

## 架构

代码组织（参照 skills 与 gofer `roles`，SR2004）：

- `pkg/agentcore/agentdef`（新）：`Parse`、`Load(roots)`、`Definition` 与校验（名字、未知字段、字段类型）；不依赖 `internal/*`。
- `internal/wiring/agentdef.go`（新）：发现路径、按来源检查放宽字段、把定义合并进 `Options`（模型、只读、追加提示、工具白名单），工具名对照 `native.Catalog()` 与已注册工具。
- `internal/cli`：`run.go`/`chat.go` 加 `--agent`；新 `agents.go` 实现 `suga agents ls [--json]`。
- `internal/acpserver/config_options.go`：第三个 select “Agent”（仅新会话可选；已有会话只显示）。
- `config/agents/*.md`：改写为新格式示例（真实工具名），README 说明复制到 `$SUGA_HOME/agents/` 使用。

```text
cli --agent / ACP select --> wiring.resolveAgent(name, ws) --> agentdef.Load([ws/.suga/agents, home/agents])
   --> 来源检查（项目定义含放宽字段→错误） --> 合并 Options --> OpenCLI/Open
   --> 追加提示进段上下文 append_prompt；Meta["agent"]
```

## 关键流程

1. 启动：解析 `--agent`；找不到、解析失败、校验失败都在打开会话前报错退出（退出码同参数错误），不回退为无 agent。
2. 合并：`--append-system-prompt` 与定义正文同时存在时两者都追加（定义在前）；`--model` 覆盖定义的 `model`；`--read-only` 可在任何定义上再收窄。
3. 工具白名单：在 `tools.disabled` 之后应用，白名单中的未知名报错；白名单与只读同时存在时取交集（只读会去掉白名单里的写工具，不报错）。
4. 恢复：读 `Meta["agent"]` → 重新加载同名定义；定义已删除则报错并提示 `--from` 或去掉该会话的 agent（`suga sessions` 不改历史）。
5. ACP：`session/new` 时可选 agent；`session/load` 沿用会话记录。

## 安全、数据、运维与回滚

- 项目定义的提示词与项目 AGENTS.md 同等对待：都是用户打开该工作区时选择信任的指令，不标记会话为不可信（taint 针对运行中读到的外部内容）。但项目定义只能收窄能力，放宽必须来自 `SUGA_HOME`，与受保护键只能由终端里的人改的原则一致（事实 2、3）。
- `model` 指向 `models.decision` 类判断模型时报错（复用 `checkNotDecisionModel`）；指向其他已配置模型照常；不能借定义改 `models.judge`、`models.decision` 等受保护键。
- 未知 frontmatter 字段：报错（防止写错放宽字段名后以为生效）；旧格式的 `role/expertise/constraints` 给出迁移提示。
- 无数据迁移；`Meta["agent"]` 为新增自由键，旧版本忽略。回滚 revert 即可，`--agent` 消失。

## 决策

- D1 格式只支持 md + frontmatter（用户 2026-12-07）。
- D2 第一期只用于主会话；子 agent 类型 deferred。
- D3 项目定义只能收窄；`allow_write`、`approve` 仅用户定义可用，项目定义出现即报错。
- D4 项目提示词不标记 taint，与项目规则同级。
- D5 未知字段报错。
- D6 命令行优先但不放宽；定义与命令行冲突的放宽请求报错。
- D7 会话记名字、恢复时按名重载最新内容。

## 待确认事项

- Q1 用户定义能否放宽（`allow_write`、`approve`）：A 可以（推荐：让“写代码 agent”一条命令就可写）；B 第一期都只能收窄。
- Q2 恢复会话时定义已修改：A 用最新内容（推荐，简单，与规则文件一致）；B 记下内容指纹，变了就提示。
- Q3 项目定义首次使用是否询问：A 不问（推荐，与项目 AGENTS.md 一致，且只能收窄）；B 第一次使用某个项目定义时在终端确认。

## 结论与人工计划 Gate

按 D1–D7 与 Q1–Q3 的选择实施，预计 10–12 个文件、约 500 行（含测试）。需用户定 Q1–Q3 并批准本设计后再写计划；本设计不授权实施。

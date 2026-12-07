<!-- template_id: plan; template_version: 1.3.1 -->
# agent 定义文件（agents/<name>.md）实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿，消费已批准设计 0.2（用户 A/A/A），吸收设计第 2 轮 SUGGESTION：能力基准措辞与 README 说明（S2-1）、`read_only` 与 `--read-only` 等价及 ACP 两条改 mode 路径（S2-2）、`thinking` 与 run 恢复的模型（S2-3）、决策来源（M2-1）、Q3 按 A（M2-2） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.2 第一期：`suga chat/run --agent <name>` 与 ACP “Agent” 选项按 md 定义收窄会话（工具白名单、只读、模型、thinking、追加提示词），会话记名、恢复时按名加载最新定义；`suga agent ls` 列出定义。
- scope freeze：只做设计 0.2 范围；不做子 agent 类型（Q1=A）、首次信任确认（Q2=A）、内容钉住（Q3=A）、放宽字段、`skills` 字段、SDK 选项；不改 `pkg/agentcore`。
- 暴露度：Full（同设计）。review budget：两轴独立评审，ledger schema 2.2.0，第 1 轮全 PASS 即止；报告在 `docs/review/2026-12-07-agent-definition-files-plan/`。

## 目标与完成定义

1. 定义文件（`<ws>/.suga/agents/*.md`、`$SUGA_HOME/agents/*.md`，同名项目优先）按设计格式解析；未知字段、名字不符、未知工具名、判断模型、构成放宽的值都在打开会话前报错。
2. 带 `--agent` 的会话能力不超过不带 `--agent` 的同一命令（S2-1 基准）：工具 = 原集合 − disabled ∩ 白名单；`read_only: true` 与 `--read-only` 全部效果等价（MCP 只读门、`MemoryReadOnly`、add-dir 收窄为只读、worker 关闭）；`thinking` 与 `--thinking` 同级。
3. 启动时 stderr 打印一行 `agent <name> (<project|user> <相对路径>) model <ref>`；`suga agent ls [--json]` 列出名字、来源、描述、错误。
4. `Meta["agent"]` 记名字与来源；`--resume`、`--session-id`、ACP `session/load`/`session/resume` 按名加载最新定义；定义正文存为独立的 `agent_prompt` 节，与 `append_prompt` 互不覆盖。
5. ACP：首个 prompt 前可选 Agent；定义只读时 `session/set_mode` 与 config option 两条路切到 `default` 都拒绝。
6. 容器 `go test -race ./...`、staticcheck、`make smoke-go` 与主机 Windows `go test ./...`、`make smoke-go` 通过；合入 main、主机安装；不 push、不发版。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）：`internal/agentdef`（新）、`internal/wiring`（新文件填 Options、白名单过滤）、`internal/cli`（`--agent`、恢复、`agent ls`）、`internal/acpserver`、`internal/personal`（段节与 Meta）、`test/ptye2e`、`config/agents/*.md`、README、README.zh-CN、`docs/usage/gofer-personal-agent.md`、CHANGELOG。
- 排除：push、发版；设计 deferred 各项；gofer 侧改动。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做建 worktree、构建、测试、合并与 `make install`。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-07-agent-definition-files-design.md` Draft 0.2，用户 2026-12-07 原话“fuqg 设计 0.2 按 A/A/A 批准”（issue `suga-fuqg`）。格式决定原话“suga-fuqg 按你建议先用 md”。
- 设计评审：`docs/review/2026-12-07-agent-definition-files/`（两轮，ledger PASS）。决策来源（M2-1）：D1 用户定；D2–D6 为作者提案，随设计批准生效。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | frontmatter 解析 | `pkg/agentcore/skills/parser.go:43-67` | 部分：分隔与 yaml 解码写法 | `internal/agentdef` 自带严格解码（`yaml` KnownFields） | MINIMAL_NEW_MODULE | skills 解析宽松回退（`parser.go:121`），不符合未知字段报错；收窄规则无现有属主 | 不改 skills 解析 |
| CAP-02 | 发现根 | `defaultSkillRoots`（`internal/wiring/skills.go:72-91`）、`ResolveSugaHome` | 是：home 解析 | `agentdef.Roots(ws, home)` | DIRECT_REUSE | none | 无 |
| CAP-03 | 模型校验 | `ResolveModel`、`checkNotDecisionModel`（`internal/config/providers.go:761-772`） | 是 | 无 | DIRECT_REUSE | none | 不新增请求去向 |
| CAP-04 | 工具名与过滤 | `native.Catalog()`、`lateToolNames`（`internal/wiring/capabilities.go:157`）、`applyDisabledTools` 的 5 个调用点（`capabilities.go:133`、`runtime_build.go:288`、`subagent.go:367`、`subagent_worker.go:344`、`manifest.go:647`） | 部分 | `internal/wiring/agent_options.go` 新增 `applyAgentTools`，在同一组调用点之后调用 | OWNER_EXTENSION | none | 与 disabled 同一应用点，不另造注册路径 |
| CAP-05 | 段上下文节 | `append_prompt`（`internal/personal/segment.go:49`、`82`、`237`、`287`） | 部分 | 新增 `agent_prompt` 字段与 Meta 键 `personal_agent_prompt`，照 `append_prompt` 写法 | OWNER_EXTENSION | none | 旧版本忽略新键 |
| CAP-06 | 恢复前读 Meta | `wiring.SessionModelReference`（`internal/cli/run.go:148-162`） | 部分 | 新增 `wiring.SessionAgent(ctx, id)` 同样在装配前读 | OWNER_EXTENSION | none | 无 |
| CAP-07 | CLI 分发测试 | `runCLI`（`internal/cli/stats_export_test.go:60`） | 是 | 无 | DIRECT_REUSE | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NEW-01 | CAP-01 | `internal/agentdef` | `pkg/agentcore/skills`、`internal/config` | skills 是内核能力层且宽松解析；config 只读 SUGA_HOME | 放 config 会混入项目目录读取与收窄规则 | 收窄规则需单一属主（GR108） | 产品配置，cli/wiring/acpserver 共用 | 第二期子 agent 类型复用同包 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- Workspace baseline（2026-12-07）：main 包含设计批准提交 `ad9ddffc`。
- 开工：主机 job `tmp/suga-nb/mkwt.ps1 -Name ad -Branch feat/ad -Base main` 建 `inhere-tools/suga/.worktrees/ad`；容器内不建、不 prune worktree。
- 执行：任务顺序在 `.worktrees/ad`、分支 `feat/ad` 上做。容器内 git 用 `git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git/worktrees/ad --work-tree=. <子命令>`；Go 测试带 `TMPDIR=/tmp/sgotmp GOWORK=off`。
- 任务书约束：`github.com/gookit/goutil/x/assert`、`t.Run`；关键逻辑加注释；单文件 ≤1000 行（`internal/wiring/runtime.go` 现 993 行，只加 `Agent` 字段一行；`internal/cli/run.go` 702 行，新逻辑放新文件）；禁止删注释与无关重排；只提交自己的文件；同步等待。
- fail-closed：需要改 `pkg/agentcore`、新增放宽能力的路径、或某处只读效果与 `--read-only` 无法等价 → 停止回到计划评审。

## 波次与依赖

- 波次 1：T1（agentdef）。
- 波次 2：T2（主会话接入、`agent ls`）→ T3（会话记名与恢复）→ T4（ACP）。
- 波次 3：T5（ptye2e、示例、文档）→ T6（全量验证、合并、安装）。
- 执行者：T1–T5 由实施者在 `feat/ad` 上各一个提交，我在下一任务前审查 `diff --stat` 与关键改动；T6 由我做。

## 任务

### T1 `internal/agentdef`：解析、发现、收窄

- 文件: `internal/agentdef/{def.go,load.go,resolve.go}` 与 `_test.go`（新）
- 动作: `Definition{Name, Description, Model, Thinking, Tools []string, ReadOnly *bool, Prompt, Source{Kind project|user, Path}}`；`Parse(path, data)` 严格解码，未知字段报错，`role/expertise/constraints/color` 等给迁移提示；名字 `[a-z0-9_-]{1,32}` 且等于文件名；`Load(roots)` 返回定义与逐文件错误（同名项目优先，记被顶替的用户定义）；`Resolve(def, Flags) (Effective, error)`：模型优先级 命令行 > 会话 `:model` > 定义；`--allow-write` 遇定义只读报错；`--approve trust` 遇定义只读返回提示文本（同 `run.go:144-147`）；`read_only: false` 等于未设。工具名校验以注入的已知名集合进行（catalog + late + MCP 名在 T2 提供）。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 ./internal/agentdef/`
- 完成标准: 用例表覆盖：合法文件；缺 name/名字不符/未知字段/旧字段提示；同名覆盖与被顶替记录；单个坏文件不影响其他；Resolve 组合（各优先级、只读与 allow-write、trust 提示）。
- 依赖: 无

### T2 主会话 `--agent` 与 `suga agent ls`

- 文件: `internal/wiring/agent_options.go`（新：`AgentOptions` 结构、`applyAgentTools`、模型校验调用）、`internal/wiring/runtime.go`（`Options` 加 `Agent AgentOptions` 一行）、`applyDisabledTools` 5 个调用点各加一次 `applyAgentTools`、`internal/cli/agent_flag.go`（新：加载与 Resolve、启动行）、`internal/cli/run.go`（`NewPersonalCommand` 注册 `--agent`，`wiringOptions` 填字段，调用新文件函数，净增 ≤15 行）、`internal/cli/agent.go`（新：`suga agent ls [--json]`）、根命令注册、测试
- 动作: 定义只读时把 `ReadOnly`、`MemoryReadOnly`、add-dir 只读、`Worker.Enabled=false` 一并设置（S2-2，与 `--read-only` 等价）；白名单在两阶段注册后应用，未知名报错，已被 disabled 的名字记为已知不注册；子 agent 与 worker 的工具集同样取交集；定义正文经 `AgentPrompt` 传给段上下文（T3 落库）；`thinking` 进入 `Options.Thinking`（命令行优先）。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Agent' ./internal/wiring/ ./internal/cli/`
- 完成标准: 经 `runCLI(t, ctx, "run", "--agent", …)` 与 `runCLI(t, ctx, "agent", "ls", "--json")` 真实分发（GR110）；用例：只读定义下 Options 四项均为只读；白名单交集含 late 工具与子 agent；未知工具名、判断模型、定义缺失均在打开前报错；`--allow-write` 冲突报错；`agent ls` 显示来源与错误；`wc -l internal/wiring/runtime.go internal/cli/run.go` ≤1000。
- 依赖: T1

### T3 会话记名、`agent_prompt` 与恢复

- 文件: `internal/personal/segment.go`（`AgentPrompt` 字段、`personal_agent_prompt` Meta 键、`agent_prompt` 节在 `append_prompt` 之前）、`internal/wiring/` 新增 `SessionAgent`（与 `SessionModelReference` 同文件或新文件）、`internal/cli/agent_flag.go`、测试
- 动作: 新会话写 `Meta["agent"]`（名字与来源）；恢复（`--resume`、`--session-id`）在装配前读：未给 `--agent` 时按名加载最新定义（Q3=A），给了不同名字报错并提示开新会话，原会话无 agent 时给 `--agent` 报错，定义已删除报错；`--append-system-prompt` 与 `--clear-append-system-prompt` 只作用于 `append_prompt`。run 恢复不读会话 `:model`（现状只 chat 读，S2-3），优先级表据此写入 README。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Agent|Segment' ./internal/personal/ ./internal/wiring/ ./internal/cli/`
- 完成标准: 用例：恢复后两节都在且互不覆盖；改定义后恢复取新内容；名字冲突、无 agent 会话加 `--agent`、定义删除三种报错；`--session-id` 续用路径同样生效。
- 依赖: T2

### T4 ACP Agent 选项与 mode 约束

- 文件: `internal/acpserver/config_options.go`、`internal/acpserver/server.go`（`sessionState` 加 agent 缓存）、`internal/acpserver/session_list.go`（resume）、`internal/cli/acp.go`（`OpenRuntime` 传 `Agent` 并在定义只读时按只读装配）、测试
- 动作: config option `agent`（列出定义，标签带来源）；只在首个 prompt 前可设，之后设置返回 InvalidParams；首个 prompt 时加载一次缓存，后续回合用缓存；定义只读时 `SetSessionMode`（`server.go:275`）与 config option mode（`config_options.go:101`）设 `default` 均拒绝；`session/load`、`session/resume` 从 Meta 恢复。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Agent' ./internal/acpserver/ ./internal/cli/`
- 完成标准: 用例：选项列出与来源；首 prompt 后改 agent 被拒；两条路径切 default 被拒；load/resume 后 agent 与只读保持；未选 agent 时行为与现状一致（现有 ACP 用例全过）。
- 依赖: T3

### T5 端到端冒烟、示例与文档

- 文件: `test/ptye2e/chat_agent_test.go`（新）、`config/agents/{architect,coder,reviewer}.md`（改写）、README.md、README.zh-CN.md、`docs/usage/gofer-personal-agent.md`、CHANGELOG.md
- 动作:
  - 冒烟：工作区写 `.suga/agents/reviewer.md`（`read_only: true`、白名单不含写工具），`startChatIn(..., args=["--agent","reviewer"])`；断言启动行含 `agent reviewer (project`；假模型发起一次 `file_write`，断言被拒（工具不存在或只读拒绝）且文件未创建；`suga inspect trace --json` 断言工具未执行。反向验证：临时去掉 T2 中只读传递那一行（确认能编译），写入应成功、检查失败；记录后恢复。
  - 示例：三份旧文件改为新格式与真实工具名，`suga agent ls` 能解析（单测加载 `config/agents`）。
  - 文档：用法、字段、发现与覆盖、优先级表、恢复规则；写明“带 `--agent` 的能力不超过不带它的同一命令；定义是便利预设，挡不住能运行 shell 的模型改写定义”（S2-1）；gofer 接入写 `--agent` 用法；CHANGELOG `[未发布]` 一条。
- 验证: `make smoke-go`（容器）；`grep -n "\-\-agent" README.md README.zh-CN.md docs/usage/gofer-personal-agent.md CHANGELOG.md`
- 完成标准: 冒烟通过；反向验证记录在提交说明；示例可解析；四份文档均有条目。
- 依赖: T4

### T6 全量验证、合并、安装

- 文件: 无新文件（合并提交、tracker）
- 动作: 容器 `go test -race ./...`、`GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`、`make smoke-go`；主机 Windows（gofer exec job）`go test ./...` 与 `make smoke-go`；主机以 `-F <绝对路径>` 合并 `feat/ad` 到 main，检查 `is_ancestor=0`；`diff <(git show <最新tag>:CHANGELOG.md | 该节) <(当前同节)` 核对已发布小节逐字一致；主机 `make install`；删除 worktree 与分支；更新 plan todo 与 issue `suga-fuqg`。
- 验证: 各命令退出码 0；`git merge-base --is-ancestor feat/ad main` 为真；主机 `suga version` 显示新提交；`suga agent ls` 在主机可运行。
- 完成标准: main 含本功能，主机已安装；未 push、未发版。
- 依赖: T1–T5

## 回滚与恢复

- 恢复点：本计划提交时的 main HEAD。
- 未合入前丢弃 `feat/ad`；合入后 `git revert` 合并提交，`Meta["agent"]` 与 `personal_agent_prompt` 被旧版本忽略，无数据迁移。

## 人工 Gate

1. 计划批准（本文档）。
2. 当前执行请求（批准时可一并给出）。
3. 外部动作：本计划不含 push 与发版；如需发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 格式、D1、D3 未知字段 | T1 | agentdef 用例 |
| 发现与同名覆盖、来源显示 | T1、T2、T5 | 用例、`agent ls`、冒烟启动行 |
| D2 只收窄、能力基准（S2-1） | T1、T2、T5 | Resolve 用例、只读等价用例、冒烟与反向验证 |
| 工具白名单两阶段、子 agent | T2 | wiring 用例 |
| D5 `agent_prompt`、模型优先级、run 恢复（S2-3） | T3 | 恢复用例 |
| ACP 选择时点、mode 两条路（S2-2） | T4 | acpserver 用例 |
| D4 包归属、GR104 | T1、T2 | `wc -l`、包结构审查 |
| D6 验证、GR110 | T2、T5、T6 | `runCLI` 分发、冒烟、全量 |
| Q1=A、Q2=A、Q3=A | T2、T3 | 无子 agent 类型改动；无信任确认；恢复取最新用例 |

## 完成 Gate 与剩余工作

- 完成 Gate：T1–T6 完成标准全部满足，main 合入并主机安装。
- 进入 COMPLETE 时在 gofer plan 与 issue `suga-fuqg` 写不超过 8 行的完成总结（主旨、最终状态、自主决策、提交数与区间、耗时、剩余项），并做一次性 retrospective 提示。
- 剩余工作：第二期子 agent 类型（单独设计）；`skills` 字段；SDK 选项；发版待用户授权。

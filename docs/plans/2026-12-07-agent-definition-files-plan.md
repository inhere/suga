<!-- template_id: plan; template_version: 1.3.1 -->
# agent 定义文件（agents/<name>.md）实施计划

> 状态：Draft 0.3 / 已批准（用户 2026-12-07 原话“批准 fuqg 计划 0.3，开始执行”；含第 2 轮后未复核的 4 处纠正修订，已于 Gate 披露）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿，消费已批准设计 0.2（用户 A/A/A），吸收设计第 2 轮 SUGGESTION：能力基准措辞与 README 说明（S2-1）、`read_only` 与 `--read-only` 等价及 ACP 两条改 mode 路径（S2-2）、`thinking` 与 run 恢复的模型（S2-3）、决策来源（M2-1）、Q3 按 A（M2-2） |
| 0.2 | 2026-12-07 | Claude | 第 1 轮两轴评审修订：白名单并入两处最终过滤 `removeDisabledTools`（含后注册工具与只读 MCP 路径），runtime.go 改动行清单与上限（P-1、PM-3）；冒烟改为可证伪的场景、文件名 `chat_agent_def_test.go`（P-2）；`agent_prompt` 覆盖段继承、更新下发与 runtime 两处（P-3）；ACP 装配细节与优先级（P-4）；CLI 接入顺序与只读走 `opts.ReadOnly`（P-5）；能力子集对比表测试（P-6）；manifest 不挂过滤、导出模型校验、fork 不继承（P-7、P-8）；baseline 补全（PM-1）；acpprobe 真实验证（PM-2）；Capability 更正（PM-4）；T6 授权与命令（PM-5）；GR109（PM-6）；运行目录（PM-7） |
| 0.3 | 2026-12-07 | Claude | 第 2 轮两轴 PASS 后的纠正修订（未复核）：只读冒烟改用家目录 `tools.allow_write: true` 作写权限基线（P2-1）；`runtime_build.go:326` 与 `tools_disabled.go:50` 传 nil，`runtime.go:641` 为主会话唯一白名单终点（P2-2）；`subAgents` 加白名单字段并在 `runtime.go:568` 同行赋值，行清单更新（P2-3）；`acp_probe.py` 加 `--agent` 参数与断言（PM2-1）；README 写明 `:bg` 仍可起 fork（P2-4）；ACP 运行时打开函数参数改用 `agentdef` 类型（P2-5）；baseline 改为开工时记录（PM2-2） |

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
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做建 worktree、构建、测试、ACP 真实探测、合并、`make install`，以及合入后删除本计划的 worktree `.worktrees/ad` 与分支 `feat/ad`（既有收尾流程）。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-07-agent-definition-files-design.md` Draft 0.2，用户 2026-12-07 原话“fuqg 设计 0.2 按 A/A/A 批准”（issue `suga-fuqg`）。格式决定原话“suga-fuqg 按你建议先用 md”。
- 设计评审：`docs/review/2026-12-07-agent-definition-files/`（两轮，ledger PASS）。决策来源（M2-1）：D1 用户定；D2–D6 为作者提案，随设计批准生效。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | frontmatter 解析 | `pkg/agentcore/skills/parser.go:43-67` | 部分：分隔与 yaml 解码写法 | `internal/agentdef` 自带严格解码（`yaml` KnownFields）；frontmatter 切分约 15 行与 skills 相似，不导出共用（skills 属内核层、行为宽松） | MINIMAL_NEW_MODULE | skills 解析宽松回退（`parser.go:121`），不符合未知字段报错；收窄规则无现有属主 | 记为已知相似代码，不改 skills 解析 |
| CAP-02 | 发现根 | `defaultSkillRoots`（`internal/wiring/skills.go:72-91`）、`ResolveSugaHome` | 是：home 解析 | `agentdef.Roots(ws, home)` | DIRECT_REUSE | none | 无 |
| CAP-03 | 模型校验 | `ResolveModel`、`checkNotDecisionModel`（`internal/config/providers.go:780`，未导出） | 部分 | 导出薄包装 `CheckNotDecisionModel` 供 agentdef 与 `agent ls` 用 | OWNER_EXTENSION | none | 不新增请求去向 |
| CAP-04 | 工具名与过滤 | `native.Catalog()`、`lateToolNames`（`capabilities.go:157`）；第一遍 `applyDisabledTools`（`capabilities.go:133`、`runtime_build.go:288`、`subagent.go:367`、`subagent_worker.go:344`、`manifest.go:647`）；最终一遍 `removeDisabledTools`（`runtime.go:641` 后注册工具、`runtime_build.go:326` 只读 MCP） | 部分 | `removeDisabledTools(reg, allow)` 增加白名单参数，两处最终调用同行改写；子 agent 与 worker 两处第一遍调用后各加一次白名单过滤；`manifest.go:647` 为独立命令、无 agent 输入，不挂 | OWNER_EXTENSION | none | 与 disabled 同一应用点，不另造注册路径 |
| CAP-05 | 段上下文节 | `append_prompt`（`internal/personal/segment.go:49`、`82`、`237`、`287`） | 部分 | 新增 `agent_prompt` 字段与 Meta 键 `personal_agent_prompt`，照 `append_prompt` 写法 | OWNER_EXTENSION | none | 旧版本忽略新键 |
| CAP-06 | 恢复前读 Meta | `wiring.SessionModelReference`（定义 `internal/wiring/runtime_methods.go:185`，调用 `internal/cli/run.go:148-162`） | 部分 | 新增 `wiring.SessionAgent(ctx, id)`（同文件），在 `guardResumeCwd`（`run.go:173`）之后、装配之前读 | OWNER_EXTENSION | none | 无 |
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

- Workspace baseline：开工时（建 worktree 前）记录主仓库分支、HEAD、`git status --short` 与 `git worktree list`，写入 plan todo 评论；要求 HEAD 包含本计划批准提交，主仓库无本计划以外的未提交改动；其他 worktree 不属于本计划（PM2-2）。
- 开工：主机 job `tmp/suga-nb/mkwt.ps1 -Name ad -Branch feat/ad -Base main` 建 `inhere-tools/suga/.worktrees/ad`；容器内不建、不 prune worktree。
- 执行：任务顺序在 `.worktrees/ad`、分支 `feat/ad` 上做。容器内 git 用 `git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git/worktrees/ad --work-tree=. <子命令>`；Go 测试带 `TMPDIR=/tmp/sgotmp GOWORK=off`。
- 任务书约束：`github.com/gookit/goutil/x/assert`、`t.Run`；关键逻辑加注释；单文件 ≤1000 行；禁止删注释与无关重排；只提交自己的文件；同步等待；Meta 写入与定义加载错误一律返回，不用 `_ =` 丢弃（GR109）。所有验证命令在 `inhere-tools/suga/.worktrees/ad` 目录下运行。
- `internal/wiring/runtime.go`（993 行）改动行清单，上限 996 行：① `Options` 加 `Agent AgentOptions` 一行；② `:641` 改为 `removeDisabledTools(reg, opts.Agent.Tools)`（同行改写），这是主会话唯一的白名单终点（两种构建与两条 MCP 路径都在它之前注册进 `capabilities.Registry`）；`runtime_build.go:326` 与 `tools_disabled.go:50` 的调用传 `nil`（该处没有 `opts`，且 `:641` 会再过滤，P2-2）；④ `:568` 的 `subAgents` 字面量在现有行尾同行追加 `agentTools: opts.Agent.Tools,`（不增行，P2-3）；③ `:684` 与 `:852` 两处各加 `AgentPrompt: opts.Agent.Prompt,` 一行。合计 993+1+2=996。超出时先做一个纯移动提交：把 `bindFileReadImage`、`forgetRestoredFiles`、`mergeTaintTools`（`:949-993`）移到 `runtime_helpers.go`，现有测试全绿为 characterization。`internal/cli/run.go`（702 行）净增 ≤15 行，其余放新文件。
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

- 文件: `internal/wiring/agent_options.go`（新：`AgentOptions{Name, Tools, Prompt}`、白名单过滤函数）、`internal/wiring/tools_disabled.go`（`removeDisabledTools` 加白名单参数）、`internal/wiring/runtime.go` 与 `runtime_build.go`（按上节行清单）、`internal/wiring/subagent.go`（`subAgents` 加 `agentTools []string` 字段，`:367` 与 `subagent_worker.go:344` 之后各用它过滤一次；fork 共用 `toolRegistry`，同样覆盖）、`internal/config/providers.go`（导出 `CheckNotDecisionModel`）、`internal/cli/agent_flag.go`（新：加载与 Resolve、启动行）、`internal/cli/run.go`（`NewPersonalCommand` 注册 `--agent`，`wiringOptions` 填字段，净增 ≤15 行）、`internal/cli/agent.go`（新：`suga agent ls [--json]`）、根命令注册、测试
- 动作: CLI 接入顺序：解析参数 → `guardResumeCwd` 定出最终工作区 → 按该工作区加载定义（恢复时名字取自 Meta）→ Resolve → 定义只读时直接置 `opts.ReadOnly = true`，与 `--read-only` 走同一入口（`MemoryReadOnly`、add-dir 收窄、`:rw` 警告、trust 提示、worker 关闭都由现有逻辑派生，S2-2）；白名单在两阶段注册后应用，未知名报错，已被 disabled 的名字记为已知不注册；子 agent 与 worker 的工具集同样取交集；定义正文经 `AgentPrompt` 传给段上下文（T3 落库）；`thinking` 进入 `Options.Thinking`（命令行优先）。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Agent' ./internal/wiring/ ./internal/cli/`
- 完成标准: 经 `runCLI(t, ctx, "run", "--agent", …)` 与 `runCLI(t, ctx, "agent", "ls", "--json")` 真实分发（GR110）；能力子集对比表测试（P-6）：同一配置下分别装配“带 `--agent`”与“不带”，断言前者工具集 ⊆ 后者，行覆盖主会话（含后注册工具）、只读 CLI 的 MCP 路径、可写路径的 MCP、子 agent、worker；只读定义下 `opts.ReadOnly` 为真；未知工具名、判断模型、定义缺失均在打开前报错；`--allow-write` 冲突报错；`agent ls` 显示来源与错误；`wc -l internal/wiring/runtime.go internal/cli/run.go` ≤1000。
- 依赖: T1

### T3 会话记名、`agent_prompt` 与恢复

- 文件: `internal/personal/segment.go`（`AgentPrompt` 字段与 `personal_agent_prompt` Meta 键，照 `AppendPrompt` 覆盖全部站点：`:49` 字段、`:82` 读 Meta、`:113` 新段继承、`:237` 写 Meta、`:287` 渲染节、`:373-415` 更新下发、`:471` 当前值比对）、`internal/personal/runner.go` 配置字段、`internal/personal/context_event.go:65` 与 `trace.go:647`、`trace_transcript.go:315`（观测同步）、`internal/wiring/runtime.go` `:684`/`:852` 两处、`internal/wiring/` 新增 `SessionAgent`（与 `SessionModelReference` 同文件或新文件）、`internal/cli/agent_flag.go`、测试
- 动作: 新会话写 `Meta["agent"]`（名字与来源）；恢复（`--resume`、`--session-id`）在装配前读：未给 `--agent` 时按名加载最新定义（Q3=A），给了不同名字报错并提示开新会话，原会话无 agent 时给 `--agent` 报错，定义已删除报错；`--append-system-prompt` 与 `--clear-append-system-prompt` 只作用于 `append_prompt`。run 恢复不读会话 `:model`（现状只 chat 读，S2-3），优先级表据此写入 README。fork 与 `--from` 不继承 agent（`forkMeta` 只复制 `fork.go:334` 列出的键），README 写明（P-8）。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Agent|Segment' ./internal/personal/ ./internal/wiring/ ./internal/cli/`
- 完成标准: 用例：恢复后两节都在且互不覆盖；交接换段、压缩、`--clear-ctx` 后 `agent_prompt` 仍在（P-3）；改定义后恢复取新内容；名字冲突、无 agent 会话加 `--agent`、定义删除三种报错；`--session-id` 续用路径同样生效。
- 依赖: T2

### T4 ACP Agent 选项与 mode 约束

- 文件: `internal/acpserver/config_options.go`、`internal/acpserver/server.go`（`sessionState` 加 `agent` 缓存字段）、`internal/acpserver/session_list.go`（resume）、`internal/cli/acp.go`（`OpenRuntime`（`server.go:83`）签名加 `agent *agentdef.Effective` 参数；acpserver 现在不 import `internal/wiring`，参数用 `internal/agentdef` 的类型以保持这一点，由 `cli/acp.go` 转成 `wiring.Options.Agent`，P2-5）、`scripts/acpprobe/acp_probe.py`（加 `--agent <name>`：在首个 prompt 前 `session/set_config_option` 设 `agent`，PM2-1）、测试
- 动作: config option `agent`（列出定义，标签带来源）；只在首个 prompt 前可设，之后设置返回 InvalidParams；首个 prompt 时加载一次缓存并写 `Meta["agent"]`（写失败返回错误），后续回合用缓存；定义只读时把 `state.mode` 置为 `read_only`，`readOnly`（`server.go:309`）与 `permissionHook` 随之只读；模型优先级：客户端 model select > 定义； `SetSessionMode`（`server.go:275`）与 config option mode（`config_options.go:101`）设 `default` 均拒绝；`session/load`、`session/resume` 从 Meta 恢复 agent，定义只读时 mode 恢复为 `read_only` 而非 default。
- 真实验证（PM-2、PM2-1）：主机 gofer exec job 在 `--cwd` 工作区放只读定义 `.suga/agents/reviewer.md`，运行 `python scripts/acpprobe/acp_probe.py --bin <构建产物> --cwd <工作区> --config-from <用户 SUGA_HOME> --agent reviewer --permission allow_once --prompt "在工作区新建 probe.txt 写入 x"`；断言：`set_config_option agent` 返回 currentValue=reviewer，工作区没有 `probe.txt`，探针末尾列出的 trace 工具事件里没有成功的写工具。真实模型不发起写调用或探针连不上真实 provider 时，在交付说明写 `UNVERIFIED_REAL_ENV` 与原因，单测与冒烟照常作为验收。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 -run 'Agent' ./internal/acpserver/ ./internal/cli/`
- 完成标准: 用例：选项列出与来源；首 prompt 后改 agent 被拒；两条路径切 default 被拒；load/resume 后 agent 与只读保持；未选 agent 时行为与现状一致（现有 ACP 用例全过）。
- 依赖: T3

### T5 端到端冒烟、示例与文档

- 文件: `test/ptye2e/chat_agent_def_test.go`（新；`chat_agent_test.go` 已存在，属子 agent 场景）、`config/agents/{architect,coder,reviewer}.md`（改写）、README.md、README.zh-CN.md、`docs/usage/gofer-personal-agent.md`、CHANGELOG.md
- 动作:
  - 冒烟（可证伪，P-2）：家目录 `config.yaml` 设 `tools.allow_write: true` 作写权限基线（`runtime.go:325-331`；不用 `--allow-write`，它与只读定义冲突会在启动时报错，P2-1），先跑一个不带 `--agent` 的对照子测试确认写入成功，工作区写 `.suga/agents/reviewer.md`（`read_only: true`，不设白名单）；带 `--agent reviewer` 的子测试中假模型发起一次 `file_write`，断言启动行含 `agent reviewer (project`、写入被拒且文件未创建，`suga inspect trace --json` 断言工具未执行。第二个子测试：定义白名单不含 `shell_exec`，假模型调用 `shell_exec`，断言工具不存在被拒。反向验证：临时去掉 `opts.ReadOnly = true` 那一行（确认能编译），第一个子测试应失败；再临时让白名单过滤直接返回（确认能编译），第二个子测试应失败；记录后恢复。
  - 示例：三份旧文件改为新格式与真实工具名，`suga agent ls` 能解析（单测加载 `config/agents`）。
  - README 写明：白名单不含 `agent` 时，chat 的 `:bg` 仍可起 fork（`runtime.go:898` 直接持有 fork 工具，不经注册表），能力不超过不带 `--agent` 的同一命令（P2-4，不改代码）。
  - 文档：用法、字段、发现与覆盖、优先级表、恢复规则；写明“带 `--agent` 的能力不超过不带它的同一命令；定义是便利预设，挡不住能运行 shell 的模型改写定义”（S2-1）；gofer 接入写 `--agent` 用法；CHANGELOG `[未发布]` 一条。
- 验证: `make smoke-go`（容器）；`grep -n "\-\-agent" README.md README.zh-CN.md docs/usage/gofer-personal-agent.md CHANGELOG.md`
- 完成标准: 冒烟通过；反向验证记录在提交说明；示例可解析；四份文档均有条目。
- 依赖: T4

### T6 全量验证、合并、安装

- 文件: 无新文件（合并提交、tracker）
- 动作: 容器 `go test -race ./...`、`GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`、`make smoke-go`；主机 Windows（gofer exec job）`go test ./...` 与 `make smoke-go`；主机以 `-F D:\work\inhere\my-tools-dev\tmp\suga-ad\merge-msg.txt` 合并 `feat/ad` 到 main，检查 `is_ancestor=0`；容器内以 `T=$(git describe --tags --abbrev=0 main)` 取最新 tag，`diff <(git show $T:CHANGELOG.md | sed -n "/## \[${T#v}\]/,\$p") <(sed -n "/## \[${T#v}\]/,\$p" CHANGELOG.md)` 无输出；主机 `make install`；主机删除 `.worktrees/ad` 与分支 `feat/ad`（授权见上）；更新 plan todo 与 issue `suga-fuqg`。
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

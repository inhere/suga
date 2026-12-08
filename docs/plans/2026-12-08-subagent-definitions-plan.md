<!-- template_id: plan; template_version: 1.3.1 -->
# 子 agent 使用 agent 定义（suga-fuqg 第二期）实施计划

> 状态：Draft 0.3 / 已批准（用户 2026-12-08 原话“批准 fuqg 第二期计划 0.3，开始执行”；含第 2 轮后未复核的纠正修订，已于 Gate 披露）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿，消费已批准设计 0.3（Q1=A） |
| 0.2 | 2026-12-08 | Claude | 第 1 轮两轴评审（均 BLOCKED）修订：子 runner 同时填 `AgentPrompt` 与 `AgentMeta`，删 `ChildRequest.Agent`（P-1）；新增 chat 进度行任务 T3b、屏幕断言改为状态行、页脚经 trace/工具结果断言（P-2、PM-1）；派发判定按运行时实际环境（提供的类型、disabled、模型集）在 wiring 内计算，`agent ls` 用同一函数按配置构造环境，`Check` 失败的定义 `dispatch_error` 即为该错误（P-3、P-4、PM-8）；`Dispatch` 赋值位置（P-5）；`agent ls` 不加任何开关、`--no-project-rules` 只用于 chat/run（P-6、PM-3）；trace attr 由工具结果 Label 写入（P-7）；manifest 经 `runCLI` 的基线回放用例（PM-2）；命令运行目录与 T5 具体命令（PM-4）；包级检查移到波次末（PM-5）；workspace baseline（PM-6）；可追溯表 exact（PM-7） |
| 0.3 | 2026-12-08 | Claude | 第 2 轮两轴均 PASS 后的**未复核修订**：前台派发的 `agent` 写进工具结果 Metadata（P-7 余项）；T3 补 `--resume` 用例（R2-1）；吸收建议：golden 与基线回放用隔离临时工作区（基线已含仓库 `.suga/agents`）、`DispatchReasons` 的 worker 按 chat 口径计入且只对生效（未被同名覆盖）的定义给原因、状态行格式 `<description> · <name>` 为有意选择（task 摘要行不变）、T3b 文件含 `render.go:195`、“不再读配置”改为不另读模型集、T4 页脚断言以假模型记录的请求为来源 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.3：`agent` 工具可选参数 `agent` 按名派发定义；能力 = 内置类型上限 ∩ 主会话定义白名单 ∩ 被派发定义白名单；提示词、模型按设计优先级；schema、manifest、`agent ls`、Meta、trace、页脚一致。
- scope freeze：只做设计 0.3 范围；不做 `fork` 用定义、定义 `thinking` 对子 agent 生效、新定义字段、ACP 会话级缓存。
- 暴露度：Full（同设计）。review budget：两轴独立评审，ledger schema 2.2.0，第 1 轮全 PASS 即止；报告在 `docs/review/2026-12-08-subagent-definitions-plan/`。

## 目标与完成定义

1. 有可派发定义时，`agent` 工具 schema 多一个参数 `agent`（enum 与描述同一组，按名排序前 20 个，description 截到 120 字符）；无可派发定义时 `agent` 工具 schema/描述与 `suga inspect manifest --json` 输出与基线逐字相同。
2. 派发：在本会话的可派发列表中按名找到定义 → `agentdef.Resolve(def, agentdef.Flags{})` → 工具 = 类型上限 − disabled ∩ 主定义白名单 ∩ 被派发定义白名单；`read_only`+`worker`、`fork`+`agent`、本次类型交集为空、未知名都在起子会话前以工具错误返回（主回合不中断）。
3. 模型：调用参数 `model` > 定义 `model` > `agents.model` > 父模型；定义 `model` 按本会话可切换模型集 `Ref()` 归一化后校验；主会话 `--model` 不改写被派发定义的模型。子会话的定义正文进入其系统提示词（`agent_prompt` 节）。定义 `thinking` 对子 agent 不生效。
4. 子会话 Meta `agent`（`{name, source}`，同第一期）；trace 子 agent 事件 attr `agent`；工具结果页脚 `<type> · <name>`；chat 运行中的子 agent 状态行显示 `<description> · <name>`。
5. `suga agent ls`（不新增参数）：`Check` 失败的定义照旧在错误列；其余定义按默认配置计算不可派发原因，文本加一列，`--json` 加 `dispatch_error`（空 = 可派发；`Check` 失败时为该错误）。
6. chat/run 不带 `--agent` 也提供可派发定义；`--no-project-rules` 时 chat/run 去掉项目定义；ACP 每个 prompt 加载；`inspect manifest` 同样提供。恢复会话按最新文件加载（同第一期 Q3=A）。
7. 容器 `go test -race ./...`、staticcheck、`make smoke-go`，主机 Windows `go test ./...`、`make smoke-go` 通过；真实 provider 一轮派发与 ACP probe 一轮派发；合入 main、主机安装；不 push、不发版。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）：`pkg/agentcore/tools/native/agent.go`（参数、schema、页脚）、`internal/wiring`（`agent_options.go`、新 `subagent_def.go`、`subagent.go`、`subagent_worker.go`、`runtime.go` 仅接线、`manifest.go`）、`internal/personal/observe.go` attr 列表、`internal/chat/render_agents.go`（状态行）、`internal/cli`（`agent_flag.go`、`acp.go`、`agent.go`、`manifest.go`）、`test/ptye2e`、`README*.md`、`CHANGELOG.md`。
- 排除：push、发版；设计 deferred 各项；gofer、xhen 改动；`agent ls` 新增任何参数（包括 `--no-project-rules`）。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做建 worktree、构建、测试、真实探测、合并、`make install`，以及合入后删除本计划的 worktree 与分支（既有收尾流程）。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-08-subagent-definitions-design.md` Draft 0.3，用户 2026-12-08 原话“批准 fuqg 第二期设计 0.3（Q1=A）”。
- 设计评审：`docs/review/2026-12-08-subagent-definitions/`（两轮，ledger PASS；0.3 为第 2 轮后的未复核修订，已在 Gate 披露）。
- 第一期：设计/计划 `2026-12-07-agent-definition-files-*`（v0.64.0 已发布）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 定义加载与校验 | `agentdef.Load/Check`、`internal/cli` 的 `agentRoots`/`agentChecks`（`agent_flag.go`） | 是 | 无条件加载拆成小函数，`applyAgent` 继续只管主会话定义 | DIRECT_REUSE | none | 不在 wiring 重做加载 |
| CAP-02 | 只收窄解析 | `agentdef.Resolve` | 是 | 空 Flags 调用 | DIRECT_REUSE | none | 无 |
| CAP-03 | 工具收窄 | `restrictToAllowed`（`internal/wiring/agent_options.go`）、`subAgents.toolRegistry`（`subagent.go:356-375`）、`subagent_worker.go:347` | 是 | 在现有调用后再调一次 | DIRECT_REUSE | none | 无 |
| CAP-04 | 模型校验与选择 | `childModels`（`subagent.go:308-330`）、`modelSpecs`、`sortedModelRefs` | 部分 | `childModels` 增一个定义模型入参 | OWNER_EXTENSION | none | 与 per-call `model` 同一校验 |
| CAP-05 | 子会话提示词 | `personal.Config.AgentPrompt`（`runner.go:98-101`） | 是 | 子 runner 构造时填入 | DIRECT_REUSE | none | 无 |
| CAP-06 | CLI 分发测试 | `runCLI`（`internal/cli/stats_export_test.go:60`） | 是 | 无 | DIRECT_REUSE | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- 运行目录：除另注明外，所有命令在 worktree 根 `.worktrees/sd` 运行（相对 suga Git root）；容器内 Go 命令前加 `TMPDIR=/tmp/sgotmp GOWORK=off`；git 用单条命令前缀 `--git-dir=<suga>/.git/worktrees/sd --work-tree=.`，不 export。
- workspace baseline（计划提交时，suga Git root，branch `main`）：HEAD `3d62764d`（之后只会多出本计划与评审文档提交，实施基线以建 worktree 时的 main HEAD 为准并记入 progress）；`git status --short`：` M .gofer/tracker/issues.jsonl`、` M .gofer/tracker/memories.jsonl`、`?? .gofer/tracker/memories-archive.jsonl` 归 tracker（随 tracker 提交，实施不碰），`docs/review/2026-12-08-subagent-definitions-plan/` 归本计划评审（随计划提交）。worktree 内开始时须干净。
- expected symbols：`native.AgentRequest/AgentReport/AgentTool.SetModels/agentFooter`（`agent.go:291`）、工具结果 `Label`（`agent.go:372-389`、`agent_worker.go:131`）、`AgentOptions`、`subAgents.toolRegistry/childModels/assemble/assembleWorker`、`personal.Config.AgentPrompt/AgentMeta`（`runner.go:98-101`，`segment.go:208-211` 只在 `AgentMeta != nil` 时用 `AgentPrompt`）、`agentAttrKeys`（`observe.go:560`）、`agentCallDetails`（`internal/chat/render_agents.go:152`）、`personalOptions.applyAgent`（`agent_flag.go:96`，`:133` 整体赋值 `o.agent`）、ACP `opts`（`acp.go:103-111`）。
- fail-closed：`runtime.go` 超过 1000 行、`pkg/agentcore/layering_test.go` 失败、无定义时 golden 不等，任一出现即停在该任务修正。
- 实施中发现需要改设计 0.3 未列的外部接口（新配置键、新定义字段、改 ACP 协议、`agent ls` 新参数）为 Semantic Amendment，停止回到 Gate。

## 波次与依赖

- 波次 1（sonnet 子 agent，核心）：T1 → T2；波次末：`go test -race -count=1 ./pkg/agentcore/... ./internal/wiring/... ./internal/personal/...`、`go vet ./...`。
- 波次 2（suga，cmdc/oc-go 交替）：T3（依赖 T2）→ T3b（依赖 T1）→ T4（依赖 T3、T3b）；波次末：`go test -race -count=1 ./internal/cli/... ./internal/acpserver/... ./internal/chat/...`、`go vet ./...`。
- 波次 3（我）：T5。

## 任务

### T1 `agent` 工具参数、schema、页脚与 trace 标签（pkg/agentcore）

- 文件: `pkg/agentcore/tools/native/agent.go`、`agent_test.go`（必要时 `agent_worker.go`）。
- 动作: `AgentRequest` 加 `Agent string`；`type AgentChoice struct{ Name, Description string }`；`func (t *AgentTool) SetDefinitions(choices []AgentChoice)`（拷贝、按 Name 排序、截前 20、description 截 120 字符；nil/空 = 不提供参数）；有 choices 时 schema 加 `agent`（`type: string`、`enum`），描述末尾逐行 `name: description`，超 20 个时提示 `suga agent ls`；解析参数时 `fork`+`agent` 返回错误；`AgentReport` 加 `Agent string`；`agentFooter` 在有定义时显示 `<type> · <name>`；后台路径 `r.Label("agent", name)`（与 `agent_type` 同处）；前台路径没有 Reporter，在 `agentResult`/`startedResult` 的工具结果 Metadata 写 `agent`，trace 从 Metadata 取得 attr。不 import `internal/*`。
- 验证（运行目录同上）: `go test -count=1 -run 'TestAgent' ./pkg/agentcore/tools/native/`。golden：在隔离临时目录（不在仓库内，基线提交已含仓库 `.suga/agents`）中，先在基线提交上把未调用 `SetDefinitions` 时 `Schema()`、`Description()` 的 JSON 写成 testdata，再在改动后比对逐字相等（基线回放）。反向验证：删掉 `fork`+`agent` 检查，对应用例失败。
- 完成标准: 上述用例通过；golden 文件与生成它的基线提交号记在提交说明。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T2 派发环境、校验、收窄与接线（internal/wiring、internal/personal）

- 文件: `internal/wiring/agent_options.go`、新 `internal/wiring/subagent_def.go`（+ `_test.go`）、`subagent.go`、`subagent_worker.go`、`runtime.go`（仅接线）、`manifest.go`；`internal/personal/observe.go`。
- 动作:
  - `AgentOptions` 加 `Dispatch []agentdef.Definition`（cli 已做过 `Check`，只含无错误定义）；`ManifestOptions` 加 `Dispatch []agentdef.Definition`。
  - `subagent_def.go`：`type dispatchEnv struct{ types []string; parentTools []string; models map[string]appconfig.ModelSpec }`（`types` = 本会话 `agent` 工具实际提供的 explore/research/worker；`parentTools` nil = 主会话无白名单；类型上限已扣除 disabled），`func dispatchError(def agentdef.Definition, env dispatchEnv) string`（空 = 可派发：定义 model 归一化后在 `models` 内；对 `types` 中至少一个类型交集非空，只读定义不计 worker）。运行时由 `Open` 在 `wireWorker`（`runtime.go:652`）之后、`personal.New`（`:760`）之前，用已有的 `modelSpecs`、worker 开关与 disabled 结果构造 env 并过滤 `Dispatch`（不另读模型集）。导出 `func DispatchReasons(workspace string, defs []agentdef.Definition) (map[string]string, error)`：按默认配置（无 `--model`、读 `agents.*` 与 `tools.disabled`，worker 按 chat 口径计入）构造 env，供 `agent ls`；map 键为定义名，只含生效定义（被同名覆盖的文件不给原因）；读配置失败返回 error。
  - 派发路径：`RunAgent`/`runWorker` 在 `req.Agent != ""` 时在已过滤列表中按名找定义（找不到 = 未知名）→ `agentdef.Resolve(def, agentdef.Flags{})` → `read_only`+`worker` 拒绝 → 本次类型交集为空拒绝；`toolRegistry`/`assembleWorker` 在 `restrictToAllowed(…, s.agentTools)` 之后再 `restrictToAllowed(…, eff.Tools)`；`childModels` 增定义模型入参；子 runner 的 `personal.Config` 同时填 `AgentPrompt: eff.Prompt` 与 `AgentMeta: {name, source}`（与第一期主会话相同结构，`AgentMeta` 让 `agent_prompt` 节生效并写子会话 Meta）；`AgentReport.Agent` 回填。拒绝文案走 `s.translator`（wiring 已 import `internal/i18n`），中英文目录同步加键。
  - `observe.go` 的 `agentAttrKeys` 加 `agent`（值由 T1 的 Label 提供）。
  - `runtime.go`：只加构造 env、过滤、`SetDefinitions` 与交给 `subAgents` 的接线（验收 ≤1000 行）；`manifest.go:620-631` 同样处理。
- 验证: `go test -count=1 -run 'Dispatch|SubAgent' ./internal/wiring/`；用例覆盖交集、只读+worker、空交集、未知名、模型优先级与归一化、主会话 `--model` 不改写定义模型、子会话系统提示词含定义正文（读子 runner 的请求或段 `agent_prompt`）、Meta `agent`、trace attr；反向验证：去掉被派发定义的 `restrictToAllowed` 后收窄用例失败。`wc -l internal/wiring/runtime.go` ≤1000。
- 完成标准: 上述用例通过，`runtime.go` ≤1000 行。
- 依赖: T1。
- 推荐执行者: sonnet 子 agent。

### T3 cli 加载、ACP、manifest 与 `agent ls`

- 文件: `internal/cli/agent_flag.go`、`acp.go`、`agent.go`、`manifest.go` 及对应测试。
- 动作: 新小函数加载定义并丢掉 `Check` 失败项（复用 `agentRoots`/`agentChecks`）；chat/run 在 `guardResumeCwd` 与 `applyAgent` **之后** 设 `o.agent.Dispatch`（`applyAgent` 在 `:133` 整体赋值 `o.agent`，所以必须在它之后），`NoProjectRules` 时去掉 `Source.Kind == project` 的定义；ACP 在 `acp.go` 声明 `opts` 并执行完 `if agent != nil` 块之后设 `opts.Agent.Dispatch`；`inspect manifest` 填 `ManifestOptions.Dispatch`；`agent ls` 调 `wiring.DispatchReasons`，文本加原因列，JSON 加 `dispatch_error`（`Check` 失败的定义填其错误）。**不给 `agent ls` 加任何参数。**
- 验证: 经 `runCLI`：`agent ls --json` 含 `dispatch_error`（可派发、模型不在集合、`Check` 失败三种）；`inspect manifest --json` 在无定义的隔离临时工作区与基线逐字相同（基线回放：`git archive <基线> | tar -x -C /tmp/sgotmp/base` 上跑同一用例生成期望值），有定义时含 `agent` 参数；不带 `--agent` 的 `run` 用假 provider 记录请求，工具 schema 含 `agent` 参数；`--no-project-rules` 时不含项目定义；`--agent X` 同时可派发 Y；`--resume` 用例（改定义文件后恢复，schema 反映新内容）；ACP 一个用例：prompt 的工具 schema 含定义。`go test -count=1 -run 'Agent|Manifest' ./internal/cli/`。
- 完成标准: 上述用例通过。
- 依赖: T2。
- 推荐执行者: suga（cmdc deepseek-v4.1-flash）。

### T3b chat 状态行显示定义名

- 文件: `internal/chat/render_agents.go`、`internal/chat/render.go`（`:195` `agentProgressState`）及其测试。
- 动作: `agentCallDetails` 同时解析 `agent`；`agentProgressState`/`agentStatusPart` 加 `agent`；状态行标签在有定义时为 `<description> · <agent>`（description 照旧截 24）。这是有意选择：状态行原本以 description 区分子 agent，保留它再附定义名；task 摘要行（`render_agents.go:88`、`:231`）不变。
- 验证: `go test -count=1 -run 'Agent' ./internal/chat/`：有/无 `agent` 参数两种标签；反向验证一次。
- 完成标准: 用例通过；无 `agent` 时标签与原来逐字相同。
- 依赖: T1。
- 推荐执行者: suga（oc-go deepseek-v4.1-flash），与 T3 顺序执行。

### T4 端到端冒烟与文档

- 文件: `test/ptye2e/chat_agent_dispatch_test.go`（新）、`README.md`、`README.zh-CN.md`、`docs/usage/gofer-personal-agent.md`（ACP 一句）、`CHANGELOG.md`。
- 动作: 冒烟：工作区放只读 `reviewer`（白名单不含 `file_grep`）；假模型调用 `agent{type: explore, agent: reviewer}` 且子 agent 回合稍慢；断言屏幕状态行含 `· reviewer`（屏幕模型）；回合结束后 `suga inspect trace --json` 中子 agent 事件 attr `agent` = reviewer；假模型记录的主会话下一次请求里 agent 工具结果含 `explore · reviewer`（trace 只存 attrs，不以它判断页脚）；子 agent 收到的工具表不含写工具与 `file_grep`，系统提示词含定义正文；`worker`+只读定义被拒且主回合继续。反向验证一次（去掉被派发定义收窄，冒烟失败）。文档：README 中英“Agent 定义”节补“子 agent 派发”（用法、能力上限、`--no-project-rules`、thinking 不生效、ACP 每回合加载）；CHANGELOG `[未发布]` 新增一条。
- 验证: `go test -tags ptye2e -count=1 -run 'TestChatAgentDispatch' -timeout 30m ./test/ptye2e/`；回合结束用 `waitTurnEnd`，行内容用屏幕模型。
- 完成标准: 冒烟通过且反向验证记录在汇报中；文档不改已发布小节。
- 依赖: T3、T3b。
- 推荐执行者: suga（oc-go deepseek-v4.1-flash）。

### T5 全量验证、真实探测、合并、安装

- 文件: 无新文件（主机脚本在 WP `tmp/suga-sd/`）。
- 动作与命令:
  - 容器（运行目录 `.worktrees/sd`）：`TMPDIR=/tmp/sgotmp GOWORK=off go test -race -count=1 ./...`；`go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`（输出须为空）；`go test -tags ptye2e -count=1 -timeout 60m ./test/ptye2e/`。
  - 主机 Windows：`gofer job run -p my-tools-dev -a exec --runner local --sync --cwd inhere-tools/suga/.worktrees/sd -- cmd /c "go test -count=1 ./... && make smoke-go"`。
  - 真实 provider：在 `tmp/suga-sd/ws`（放只读 reviewer 定义）用主机构建的二进制 `suga run -p "请派发 reviewer 子 agent 读一下 README 并概括"`，再 `suga inspect trace --json` 核对子 agent 事件 attr `agent` 与工具表。
  - ACP：`python scripts/acpprobe/acp_probe.py --bin <构建> --cwd <同上 ws> --config-from %USERPROFILE%\.suga --prompt "请派发 reviewer 子 agent 读一下 README 并概括"`，核对 trace。
  - 主机合并 `feat/sd`：先提交 tracker；确认 `merge_rc=0`、`is_ancestor=0` 后再单独跑清理；核对 CHANGELOG 已发布小节与 tag v0.64.0 一致；`make install`。
- 验证: 各命令输出；真实探测记录 trace 片段；做不到时记 `UNVERIFIED_REAL_ENV` 并说明。
- 完成标准: 全部通过，`suga-fuqg` 评论与 plan todo 记录结果。
- 依赖: T1–T4。

## 回滚与恢复

- 每个任务独立提交；任一任务失败时在 worktree 内 revert 该任务提交。合入后问题用 revert 合并提交恢复；无持久格式变化。
- 恢复点：每个任务的最后提交；进度记在 plan `plan-2612081114-4e179b` 的 T04 todo 评论。

## 人工 Gate

- 本计划批准后才开始 T1。
- push、发版需用户另行授权（本计划不包含）。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 方案 1 参数、enum/描述截断 | T1 | T1 用例 |
| 方案 1 无定义逐字不变（schema、manifest） | T1、T3 | T1 golden、T3 manifest 基线回放 |
| 方案 1 可派发判定（模型归一化、交集非空、只读不计 worker） | T2、T3 | T2 `dispatchError` 用例、T3 `agent ls --json` |
| 方案 1 `--no-project-rules` 排除项目定义（Q1=A） | T3 | T3 run 用例 |
| 方案 2 能力上限与拒绝条件、失败不中断主回合 | T1（fork）、T2 | T2 用例与反向验证、T4 冒烟（worker 被拒且回合继续）、T5 真实探测 |
| 方案 3 模型优先级、主会话 `--model` 不改写、提示词进入子会话、thinking 不生效 | T2、T4（文档） | T2 用例、T4 冒烟系统提示词断言 |
| 方案 4 chat/run 无条件加载、`--agent X` 可派发 Y（Q2 已并入设计） | T3 | T3 run 用例 |
| 方案 4 ACP 每回合加载 | T3 | T3 ACP 用例、T5 ACP probe |
| 方案 4 恢复会话按最新文件加载 | T3 | T3 run `--resume` 用例（改定义文件后恢复，schema 反映新内容） |
| 方案 5 Meta、trace attr、页脚、状态行 | T1、T2、T3b | T2 Meta/attr 用例、T3b 用例、T4 冒烟 |
| 方案 5 `agent ls` 原因列与 `dispatch_error` | T3 | T3 用例 |
| D1 参数而非新类型 | T1 | T1 schema 用例 |
| D2 fork 不支持定义 | T1 | T1 用例 |
| D3 schema 只在有定义时变化 | T1、T3 | T1 golden、T3 manifest |
| 安全：只收窄 | T2 | T2 反向验证、T4 反向验证 |
| 验收：GR110、runtime.go ≤1000、分层、ptye2e、真实 provider、ACP、Windows | T2、T3、T4、T5 | 对应任务验证与波次末检查 |

## 完成 Gate 与剩余工作

- 完成：T1–T5 完成标准满足，`suga-fuqg` 评论记录第二期结果，plan todo T04 置 done；在 progress 写 ≤8 行完成总结。
- 剩余：子 agent 价值评测（`suag-cwyp`，本批 T06）在合入后进行；设计 deferred 各项保持 deferred。

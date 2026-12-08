# 子 agent 使用 agent 定义 实施计划 评审（规格/可执行轴）

- 对象：`docs/plans/2026-12-08-subagent-definitions-plan.md` Draft 0.1（消费设计 0.3，Q1=A）
- 提交：b6f7056f
- 轴：spec（规格 / 可执行）
- 轮次：1
- 方法：逐任务对照真实代码核实符号、行号、调用链与验证命令；只读。

## 已核实无误

- 行号与符号均存在且准确：`agent.go:291 agentFooter`、`agent.go:181 Schema`、`agent_worker.go` `checkWorkerArgs/addWorkerSchema`；`subagent.go:84-87 subAgentTools`、`308-330 childModels`、`356-375 toolRegistry`；`subagent_worker.go:347 restrictToAllowed`；`runtime.go` 996 行、`runtime.go:569-576` subAgents/AgentTool 构造；`manifest.go:620-631`；`observe.go:560 agentAttrKeys`；`runner.go:98-101 AgentPrompt/AgentMeta`；`agent_flag.go:96 applyAgent`、`100-102` 提前返回；`acp.go:77 acpAgents`；`internal/cli/manifest.go:25`；`stats_export_test.go:60 runCLI`；`test/ptye2e/chat_turn_test.go:278 waitTurnEnd`；`scripts/acpprobe/acp_probe.py`；Makefile `smoke-go`；README 中英“Agent 定义”节、CHANGELOG `[未发布]` 均存在。
- 依赖方向无环：`internal/agentdef` 只依赖 `internal/config`，wiring 引入 agentdef 不成环；`pkg/agentcore` 侧只加 `AgentChoice`/字符串，不触 `internal/*`。
- 能力边界：子 agent 注册表只来自 `native.BuildTools` ∩ 类型白名单（`subagent.go:363-367`）/ `workerToolSet`（`subagent_worker.go:334-343`），再 `applyDisabledTools`、`restrictToAllowed(s.agentTools)`；在其后追加 `restrictToAllowed(eff.Tools)` 只能删除；`Resolve(def, Flags{})` 不加任何能力（`resolve.go:46-70`）；fork 在 `Execute` 拒绝，`:bg` 走 `StartFork` 不带 agent。未发现放宽路径。
- 反向验证可证伪：T4 定义白名单不含 `file_grep`（explore 上限含它），去掉被派发定义收窄后 `file_grep` 出现在子 agent 工具表，断言失败；T2 同理（前提是用例的定义白名单严格窄于类型上限，见 S-5）。

## CORE_BLOCKING

### P-1 子会话 AgentPrompt 只填 Config.AgentPrompt 不会生效（BUG / MISSING_FUNCTION）

- 证据：`internal/personal/segment.go:208-211` `currentAgentPrompt` 仅在 `r.cfg.AgentMeta != nil` 时返回 `cfg.AgentPrompt`，否则返回已持久化值（新子会话为空）；`segment.go:119` 新段快照经它取值。计划 T2 写“子 runner `AgentPrompt` = `eff.Prompt`；`ChildRequest` 加 `Agent` 写 Meta”，Meta 经 `ChildRequest`（`RunChild` 的 extra meta）写入，子 runner `AgentMeta` 仍为 nil → 定义正文不会进入子 agent 系统提示词。T2 验证清单不含提示词断言，问题要到 T4（弱模型）才暴露。
- 改法：子 runner 构造（`subagent.go:assemble` 的 `personal.New(personal.Config{…})`、`subagent_worker.go:assembleWorker` 同处）同时填 `AgentPrompt: eff.Prompt` 与 `AgentMeta: {name, source}`；`runner_sessions.go:173-175` 已据此写 `Meta["agent"]`，`ChildRequest.Agent` 与 `internal/personal/subagent.go` 改动删除（CAP-05 才真正是 DIRECT_REUSE）。T2 验证加“子会话首段 `agent_prompt` 节含定义正文、Meta `agent` = {name, source}”。

### P-2 设计第 5 条“chat 进度行显示 `explore · reviewer`”未落任务；T4 屏幕断言按现有渲染不可达（MISSING_FUNCTION）

- 证据：设计 0.3 方案 5、目标“trace 与 chat 进度行显示子 agent 用了哪个定义”。计划目标 4 只写页脚，范围未列 `internal/chat`。chat 只渲染 `ToolResultLine`（`pkg/chatui` `ToolResultLine` 取结果文本首行截断，`internal/chat/render.go:414`）与 `finishAgent` 的摘要行（`internal/chat/render_agents.go:195-205`，只含 description/调用数/耗时；`AgentSummary` 见 `runner.go:274-283`、`runner_events.go:76-90`）。页脚是结果最后一行，不上屏，T4 “断言屏幕页脚含 `explore · reviewer`”无法通过，弱模型会卡住或乱改渲染。
- 改法：新增 T2/T3 子项：`AgentSummary` 加 `Type/Agent`（`agentSummary` 从 metadata `agent_type`/`agent` 取），`render_agents.go` 摘要行与 `agent_progress: full` 的入口行有定义时显示 `<type> · <name>`（i18n catalog `approval.render.agent.summary` 增参数，中英同步）；范围列入 `internal/chat`、`internal/i18n/catalog`。T4 改为断言摘要行含 `explore · reviewer`，页脚用 `suga inspect trace --json` 或工具结果内容（单测）核对。

## CORE_CORRECTIVE

### P-3 `DispatchError` 不含 `Check`，`agent ls --json` 会对校验失败的定义给出空 `dispatch_error`

- user_visible_effect：`suga agent ls --json` 中带未知工具名的定义同时出现 `error: …` 与 `dispatch_error: ""`（=可派发），与设计“可派发 = Check 无错误 且 …”“判定只有一个归属”矛盾。
- 证据：计划 T2 “`Check` 已由 cli 做过的不重复”；`agent ls` 的 `buildAgentListing`（`internal/cli/agent.go:76-94`）单独跑 Check。白名单中未知工具名在交集计算中被忽略，交集仍可非空。
- 改法：`DispatchError` 内部先跑 `agentdef.Check`（checks 用 `KnownToolName` 与同一模型归一化函数，均在 wiring 内可得），即唯一判定；cli 的 `agentChecks` 可改为调用它或保留给 `--agent`。

### P-4 `DispatchError(def, parentTools)` 拿不到“本会话提供的类型”和“本会话的可切换模型集”，会把不可用定义放进 enum

- user_visible_effect：run / ACP 只读回合不提供 worker（`run.go` `Worker: Enabled: mode=="chat"`；`acp.go` `Enabled: !readOnly`），白名单只与 worker 上限相交的定义（如 `tools: [shell_exec, file_write]`）仍进 schema，模型每次派发都被“交集为空”拒绝；`tools.disabled` 同理。模型集：运行时用 `configuredModelOptions(opts.Model)`（`runtime.go:451`，`--model` 会影响可切换集），函数若自行读配置则与运行时不同且每个定义重复读配置（ACP 每回合）。
- 改法：签名改为显式入参，例如 `DispatchError(def, parentTools []string, types []string, models map[string]appconfig.ModelSpec) string`（或一个在 runtime 构造一次的小结构），runtime 传 `modelSpecs` 与实际提供的类型（worker 是否开启在 `runtime_worker.go` 决定）；`agent ls` 传全部类型与 `configuredModelOptions("")`。交集计算扣除 `tools.disabled`（`appconfig.DisabledToolNames`）。派发时的“本次交集为空”直接以构造后的注册表 `len(registry.List())==0` 判定，避免第二套计算。模型归一化用一个 helper（`ReadModelSettings(def.Model).Main.Ref()` 后查 map），`childModels` 与 `DispatchError` 共用。

### P-5 两处入口的 `AgentOptions` 整体赋值会清掉 `Dispatch`；chat/run 加载时点未定

- user_visible_effect：带 `--agent X` 的 chat/run、或在 ACP 里选了定义的会话，schema 中没有 `agent` 参数（Q2=A 失效）。
- 证据：`agent_flag.go:133` `o.agent = wiring.AgentOptions{Name:…, Prompt:…}`；`acp.go` `if agent != nil { … opts.Agent = wiring.AgentOptions{…} }`（位于 `opts := wiring.Options{…}` 之后）。计划 T3 只说“ACP 在 `acp.go:77` 之后、`if agent != nil` 之外填”——在 77 行处 `opts` 尚未声明，填在 if 之前会被覆盖。chat/run 新加载函数若早于 `guardResumeCwd`（`run.go:178`，可能切换进程目录）会读错工作区的项目定义。
- 改法：T3 写死位置：chat/run 在 `run.go:186 applyAgent` 之后调用新函数，只赋 `o.agent.Dispatch = …`（字段赋值）；ACP 在 `if agent != nil {…}` 块之后、`wiring.Open` 之前 `opts.Agent.Dispatch = …`；各加一条带 `--agent`/选中定义时 schema 仍含 `agent` 参数的用例。

### P-6 `agent ls` 没有 `--no-project-rules`，计划要求的“原因写明”无法实现或会引入范围外接口

- user_visible_effect：弱模型可能给 `agent ls` 新增 `--no-project-rules` 开关（设计 scope freeze 只给 chat/run 的该开关增加含义），或写出永远不触发的分支。
- 证据：`internal/cli/agent.go:45-68` 只有 `--json`；`--no-project-rules` 定义在 `run.go:301`。计划目标 5 与 T3 “`--no-project-rules` 的项目定义原因写明”。
- 改法：删去 ls 中该原因；`--no-project-rules` 只在 chat/run 加载时剔除项目定义（不经 `DispatchError`，无需原因文案）。若确需在 ls 中体现，作为 Semantic Amendment 回设计。

### P-7 trace attr `agent` 的数据来源未分配，前台与后台都会缺失

- user_visible_effect：`suga inspect trace --json` 的子 agent 事件没有 `agent`。
- 证据：`observe.go:514-519` 只从工具结果 `Metadata` 拷 `agentAttrKeys`；`Metadata` 由 `pkg/agentcore/tools/native/agent.go` 的 `agentResult`（前台）/`startedResult`（后台开始）生成，后台结束事件来自 `startAgentTask` 的 `r.Label(...)`。计划 T1 只加 `AgentReport.Agent` 与页脚，T2 只加 attr 键名，没有任务写 `meta["agent"]`/`r.Label("agent", …)`。
- 改法：T1 加：`req.Agent != ""` 时 `agentResult`、`startedResult` 的 metadata 写 `agent`，`startAgentTask` 写 `r.Label("agent", req.Agent)`（取 `req`，失败/拒绝路径也有）；T2 的 attr 用例从真实 `agentResult` 产出走一遍。

## SUGGESTION

- S-1 T1 golden 要列组合：`NewAgentTool` 默认、`SetTasks`、`SetWorker(true)`、`SetModels(≥2)` 及全开，`Schema()` 与 `Description()` 各一份；另在 T2 加 `LoadManifest` 无定义时 tools 段 golden（设计验收含 manifest 逐字不变，T1 golden 不覆盖 manifest 装配）。
- S-2 明确定义列表写进 `agent` 参数的 `description`，不写进工具 `Description()`（否则无定义判定之外还会影响工具描述 golden 的边界）；`agentFooter(rep)` 无类型信息，需加 `Type` 或改为传 `req`。
- S-3 enum 只含前 20 个，超出的名字会被 agentcore 预校验拒绝；描述里“其余见 `suga agent ls`”对模型无用，建议改成“仅列出的可用”，wiring 查找也限于这 20 个以保持一致。
- S-4 `toolRegistry(kind)`/`assemble(kind, seed, perCall)` 需改签名传入 `eff`（现有 5 个测试调用点：`agent_options_test.go:112-114`、`extra_tools_test.go:168`、`native_tools_test.go:265`、`read_deny_test.go:109`、`subagent_test.go:32/75`），计划写明以免实现者改用 subAgents 上的可变字段（并发子 agent 会互相污染）。
- S-5 T2 反向验证明确：用例定义白名单须严格窄于类型上限（如 explore + `tools: [file_read]`），并对 worker 路径也做一次（`assembleWorker` 的收窄独立于 `toolRegistry`）。
- S-6 ACP：`acpAgents`（`internal/cli/acp_agent.go:14-32`）已 `agentdef.Load` 一次，`Dispatch` 应复用其 `listing.Defs`，避免每回合重复加载；`acp_agent.go` 列入 T3 文件。
- S-7 `runtime.go` 只余 4 行：接线写成 `subagent_def.go` 中一个函数（输入 `opts.Agent`、`modelSpecs`、类型集，返回过滤后列表与 choices），runtime 只加 1–2 行。
- S-8 T3 给弱模型指明现成测试脚手架：`internal/cli/acp_agent_test.go`、`internal/cli/subagent_test.go`、`internal/cli/agent_test.go`；`DispatchError` 返回 string 无 translator，文案统一英文（与 `agent ls` 现有 ERROR 文案一致），删去“走 i18n 目录”的分支说法。
- S-9 子会话 Meta 写 `agent` 后，`wiring.SessionAgent`（`runtime_methods.go:199`）与 ACP `agent_option.go:24` 会把它当主会话定义：`suga chat --resume <子会话>` 将自动套用该定义。属只收窄，可接受，建议 README 一句说明或在 T2 加用例确认行为。

## 结论

CORE_BLOCKING 2（P-1、P-2），CORE_CORRECTIVE 5（P-3～P-7），SUGGESTION 9。

BLOCKED

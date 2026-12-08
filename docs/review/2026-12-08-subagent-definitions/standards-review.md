# 子 agent 使用 agent 定义设计 — 规范/结构评审

- 评审对象：docs/design/2026-12-08-subagent-definitions-design.md（Draft 0.1）
- 候选提交：e1dfc492
- 评审轴：standards（规范/结构）
- 轮次：1
- 结论：PASS（无 CORE_BLOCKING；6 条 CORE_CORRECTIVE，其中 2 条 user_visible_effect: true）
- 方式：只读；依据为已加载规范包（design-contract、planning-core-rigorous、SR1403/1405/1409/1410、GR104/108/110、SR2004）与仓库 AGENTS.md；设计行号按候选文件计，代码行号按 e1dfc492 工作树计。

## 合同完整性摘要

模板头（design 1.2.0）、`Draft 0.1`、修订记录（:6-12）、思考模式/核心目标/scope freeze/暴露度/review budget 与停止条件（:14-17）、背景与用户结果（:19-29）、名词、范围/非目标/受影响项目（:37-43）、事实与证据、方案、架构与代码组织、流程图、安全数据回滚、决策、待确认、Gate（:108-110）齐全。

事实核对：`subagent.go:84-87`（类型工具表）、`:356-375`（toolRegistry → applyDisabledTools → restrictToAllowed）、`:308-330`（childModels）、`subagent_worker.go:347`、`native/agent.go:19-25`、`agent_worker.go:16`、`personal/runner.go:98-101`、`segment.go:50` 均与代码一致。

SR1409 选 Full 证据可核实：本地 tag `v0.64.0`，origin 为 `github.com/inhere/suga`，`.github/workflows/release.yml` 存在，README:41 给出 `make install`；本候选改变发给模型的工具 schema 与子 agent 工具边界，Full 与两轴评审成立。

决策（D1–D3）与待确认（Q1/Q2）分开，Q1-B 明确标出超出 scope freeze，符合 SR1405。

## 发现

### M-1 CORE_CORRECTIVE / GR108·重复实现 — 定义在哪一层加载不清，按字面会在 wiring 里重做 cli 已有的加载与校验
- 证据：方案 4（:59）写“主会话装配运行时时 `agentdef.Load` 一次并缓存”，架构（:67）写 `subAgents` 持有 `defs agentdef.Listing` 与 `resolve` 函数，又说 runtime.go“只把已加载的列表传给”（:68）。现状里加载与校验全在 `internal/cli`：`agentRoots`/`agentChecks`/`loadAgent`（`internal/cli/agent_flag.go:20-55`）、ACP 的 `acpAgents`（`acp_agent.go:14-31`）、`agent ls` 的 `buildAgentListing`（`agent.go:73-95`）；`internal/wiring` 除注释外不引用 agentdef，`Options.Agent` 只收已解析的 `AgentOptions`（`agent_options.go:14-25`）。:43 又说 xhen“未提供定义根目录”则无定义，暗示 wiring.Options 要新增 roots 字段。
- 问题：若 wiring 自己 Load，就要复制 roots 解析（依赖 SUGA_HOME）与 `agentChecks`（cli 依赖 `wiring.KnownToolName`，反向搬会重复或形成循环），chat/run 与 ACP 两条 cli 路径也会和 wiring 各加载一次，“可派发”判定出现多份实现；SDK 默认行为也取决于这里的选择。
- 修法：写明由 cli 层（复用 `agentRoots`+`agentChecks`）加载并校验一次，把可派发定义的已校验结果（名、描述、白名单、模型、正文、来源）经 `Options.Agent`（扩展 `AgentOptions`，或在 agent_options.go 新增类型）传入；wiring 只把它交给 `subAgents` 与 `AgentTool`。零值等于“无可派发定义”，这样“xhen 不受影响”由类型零值保证，不再需要“定义根目录”这个说法。
- user_visible_effect: false

### M-2 CORE_CORRECTIVE / GR104 — 行数风险点写错了文件：runtime.go 已 996 行
- 证据：`wc -l`：runtime.go 996、subagent.go 484、subagent_worker.go 504、native/agent.go 512。设计拿“避免 subagent.go 超过 1000 行”作为新建 `subagent_def.go` 的理由（:67），却说 runtime.go 只加“一行级接线”（:68）；`Options` 定义在 runtime.go:30-45，`subAgents{…}` 与 `NewAgentTool` 的构造在 runtime.go:569-575，传列表至少要改这两处，若在 Options 加字段还要再加行。
- 修法：代码组织写明新数据挂在 `AgentOptions`（agent_options.go），runtime.go 净增不超过 3 行；计划加 `wc -l internal/wiring/runtime.go ≤ 1000` 验收，超了先把 Options 拆到 options.go。subagent_def.go 的理由改为职责分离。
- user_visible_effect: false

### M-3 CORE_CORRECTIVE / 遗漏改动站点 — manifest 的 agent 工具 schema 未列入
- 证据：`internal/wiring/manifest.go:620-631` 单独构造 `native.NewAgentTool(nil)` 并 `SetModels`，注释写“The same model set as the runtime registration, so the manifest's schema shows the model argument too”。设计只在 runtime 接线 `SetDefinitions`（:66-68），D3/缓存一节（:94、:101）把“schema 只在有定义时变化”列为验收。
- 问题：`suga manifest` 是检查请求前缀与缓存的工具；不同步时，有定义的会话里 manifest 显示的 agent schema 与真实请求不一致，正好在本设计关心的缓存诊断上给出错误信息。
- 修法：架构列入 manifest.go，与 runtime 用同一来源（M-1 的列表）调用 `SetDefinitions`；验收加“有定义时 manifest 与真实请求的 agent schema 逐字相同”。
- user_visible_effect: true

### M-4 CORE_CORRECTIVE / SR1403·一致性 — `dispatchable` 与派发时的模型规则不一致，且在 Q1=A 下与现有 error 列重复
- 证据：方案 5（:60）定义 `dispatchable` 为“无校验错误”，即 `agentdef.Check`；`agent ls` 的模型校验是 `appconfig.ReadModelSettings`（`agent_flag.go:20-28`，任意已配置模型均通过）。方案 3（:58）要求派发时定义的 `model` 必须在 `modelSpecs`（可切换模型集）内，否则拒绝。`agent ls` 已经输出每条的 `Error`（`agent.go:83-85`）。
- 问题：模型已配置但不在可切换集合内的定义，会在 `agent ls` 里显示 `dispatchable: true`，出现在 schema enum 里，派发时却被拒绝。若改成按 enum 判定，Q1=A 时 `dispatchable` 恒等于 `error == ""`，属于不带新信息的输出字段（SR1403）。
- 修法：二选一并写进设计。(a) 用同一个判定函数（Check 加 modelSpecs 检查）同时决定 schema enum 与 `dispatchable`，并在 `agent ls` 里写出不可派发的原因；(b) 去掉 `dispatchable`，enum 只收通过 Check 与 modelSpecs 的定义，`agent ls` 的 error/note 列写明“模型不在可切换集合，无法派发”。
- user_visible_effect: true

### M-5 CORE_CORRECTIVE / SR1108·scope freeze — 冻结声明比范围窄，thinking 行为无事实依据
- 证据：scope freeze（:15）称“新增的只有 `agent` 工具的一个可选参数与它的宿主接线”；范围与方案还包括 `agent ls` 的新字段（JSON 输出属外部 CLI 接口，:60/:69）、子会话 Meta、trace attrs、chat 进度行与报告页脚（:60）、schema 描述里的定义清单（:56）。方案 3 写“`thinking` 同理只在该模型支持时生效”（:58），但子 agent 目前没有 thinking 通路：`childModels` 调用 `loadRuntimeSettings(…, "", …)`（subagent.go:313），thinking 固定为空；“已确认事实”一节没有对应证据。
- 问题：评审者与计划按 scope freeze 判断是否扩围，声明漏列对外接口面就会让后续扩围难以识别；thinking 需要新接线，语义也没定（不支持时静默忽略还是报错）。
- 修法：scope freeze 逐项列出上述对外面（工具参数、schema 描述、`agent ls` 字段、Meta/trace 字段、chat 进度/页脚）。thinking 二选一：列入非目标（deferred），或在事实里给出接线点（`loadRuntimeSettings` 的 thinking 参数）并写明不支持时的行为。
- user_visible_effect: false

### M-6 CORE_CORRECTIVE / AGENTS.md 验证·GR110 — 没有可观察的验收点，仓库强制的探针没写
- 证据：全文唯一的验收项是“无定义时 schema 与现在逐字相同”（:94）。本设计改变了 chat 渲染（进度行、报告页脚 `explore · reviewer`，:60），AGENTS.md:32-33 要求用 `test/ptye2e` 加场景（已有 `chat_agent_def_test.go`、`fakellm_agent_test.go` 可扩展）并做反向验证；工具 schema 新增 enum 参数会经过各 provider 适配器，AGENTS.md:34 要求至少跑一轮真实 provider 的工具调用；:39 声称 ACP 入口一致，按 AGENTS.md:35 需用 `scripts/acpprobe/acp_probe.py` 实测；`agent ls` 的输出变化按 GR110 需经 `app.Run` 分发的测试覆盖。
- 修法：补“验收”小节（或在 Gate 前列出），至少包括：无定义 schema 逐字不变；有定义时 enum 与描述内容符合预期，且与 manifest 一致（M-3）；fork+agent、read_only+worker、未知名、模型不在集合各自返回工具错误且主回合继续；子 agent 工具集等于三方交集（单测）；ptye2e 场景断言进度行/页脚，并用 `suga inspect trace --json` 检查 trace attrs 的 `agent`；真实 provider 跑一轮带 `agent` 参数的派发；ACP probe 跑一轮；`agent ls --json` 的 app.Run 测试。
- user_visible_effect: false

### M-7 SUGGESTION / 边界未定 — 交集为空与 enum/描述截断
- 被派发定义的白名单与类型上限没有交集时（如 `tools: [file_write]` 配 explore），子 agent 会以零工具启动；建议写明直接拒绝并给出原因。方案 1 规定描述最多列 20 个，但 enum 是否也截断没说：enum 全量而描述截断时，模型会看到没有说明的名字；enum 也截断时，第 21 个以后的定义无法派发。建议写明。

### M-8 SUGGESTION / SR1405 — 20 个上限缺依据
- “最多 20 个”（:56）没有给出依据（前缀长度、实测定义数量），建议注明理由，或写成与 schema 体积挂钩的说明，避免日后变成没人敢改的常量。

## 待确认事项评价

Q1、Q2 都属于需要用户拍板的授权/能力边界问题，推荐项与“只收窄”的不变式一致。Q2-A 在代码里已有依据（`restrictToAllowed(registry, s.agentTools)` 在子 agent 与 worker 上都生效），建议在 Q2 中注明这一点，让用户知道选 A 不需要新机制。

## 结论

PASS。无 CORE_BLOCKING。写实施计划前应先修订 M-1 至 M-6；其中 M-3、M-4 改变用户可见输出，修订后按 ledger 2.2.0 可做一轮纠正确认。

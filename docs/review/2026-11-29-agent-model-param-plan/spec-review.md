<!-- template_id: review; template_version: 1.2.0 -->
# suga agent 工具按次指定子 agent 模型 实施计划 评审（Spec/Executability 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `8f73bdcd`；subject `docs/plans/2026-11-29-agent-model-param-plan.md`；消费已批准设计 `docs/design/2026-11-29-agent-model-param-design.md` 0.3
- 修订版本: Draft 0.1
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY；未参与该计划编写或修订）
- 日期: 2026-11-29
- 排除项: Standards/Governance 轴（结构条目、代码组织、AGENTS.md ptye2e 适用性等）；设计本身的决策（D1–D10 已批准）；实施代码

## 输入与方法

- 已读：两份 IDEV-STD payload（C0TJVugR8Kpr8ZAERo543A、L1pSw4v7EitW46DpcPDbLQ，含 review/plan 合同、plan-closure、review 模板）；`AGENTS.md`；计划全文；设计全文。
- 对照代码：`pkg/agentcore/tools/native/agent.go`、`agent_test.go`、`agent_fork_test.go`；`internal/wiring/subagent.go`、`subagent_test.go`、`subagent_fork.go`（引用处）、`runtime.go`（:231-233、:442、:557-569、:897-898）、`runtime_build.go`（`configuredModelOptions`、`priceLookup`、`buildMainProvider*`）、`runtime_methods.go`、`manifest.go`（:575-620、`loadRuntimeSettings`）、`manifest_test.go`（`manifestConfig`）、`providers_test.go`（`setProviders`）、`localenv.go`；`internal/config/providers.go`（`ResolveModel`、`modelKey`、`ReadProviders`、`ReadModelSettings`、`PriceLookup`）、`model_catalog.go`；`internal/personal/observe.go`、`trace.go`、`trace_test.go`、`tasks.go`；`internal/chat/chat_commands.go`、`chat_commands_test.go`；`internal/cli/subagent_test.go`、`testconfig_test.go`；`pkg/agentcore/tool_validation.go`、`runtime.go`（`prepareToolCalls` 调用点）；`pkg/agentcore/tasks/tasks.go`（Label）。
- 方法：逐任务核对符号、签名与调用点；逐条推演 R1–R10 的编译性与目标断言；逐条对照设计“验证”与 D1–D10 的落点；grep 核对 `-run` 名称。

## 验收标准

逐项核对结果（无问题的只记结论）：

- 文件/符号/签名：`AgentTool.Schema/Execute`、`AgentRequest`、`AgentReport`、`agentResult`、`agentFooter`、`startAgentTask`、`subAgents.assemble/build/RunAgent`、`configuredModelOptions`、`agentAttrKeys`、`agentTraceParts`、`chatTaskLine`、`loadManifest` 均存在；`ModelOption.Ref()` 存在（runtime.go:157）；`tasks.Reporter.Label` 与 `Info.Labels` 存在且全部 Label 进 trace（personal/tasks.go:198）。`assemble` 新返回值与 `childModels` 的 providers 来源未写明，见 PKF2。
- `SetModels` 两处注册：计划写了 runtime.go 的 `forkTool`（`modelOptions` 在 :442 已算好，早于 :559）与 manifest.go:614；仓库内只有这两处 `NewAgentTool`。通过。manifest 一处没有验证，见 PKF4。
- `childModels` 只换 Main：`rs` 按 `s.mainModel` 走 `ReadModelSettings`，与父 runtime 的 `settings.Fallbacks`（runtime.go:898）同源；`buildMainProviderWithEstimate(rs.models)` 与 `priceLookup(rs.models)` 在换 Main 后计算，provider、key、窗口、价格、输出上限随所选 spec，fallback/compact 不变。通过。但 `agents.model` 裸引用的默认 provider 与现状不同，见 PKF1。
- 第二 provider 测试：`setProviders` + 用户 provider（须带 `type`）+ `models` 可在 wiring 用 httptest 构造；`manifestConfig` 的 openai 无 models 列表，所以 ⑦ 在正确实现下得 `openai/gpt-4o-mini`，在 R4 下得 `other/gpt-4o-mini`，可以区分。cli 场景可构造，但计划少了配置细节，见 PKF2。
- `-run` 名称：已有的 `TestAgentTool`、`TestSubAgentModel`、`TestLayering`（pkg/agentcore）、`TestTraceAgentLines`、`TestRunWithSubAgent`、`TestRunWithFork` 都存在；新加的 `TestAgentModel`、`TestBuildChatTasksModel`、`TestObserveAgentModelAttr`、`TestAgentFooter` 目前没有同名测试，不会误匹配已有用例。通过。
- R1–R10：都能编译，并且会让各自的目标断言失败（推演：R1→③ 拿到 nil error；R2→④ Scope 计数变 1；R3→⑥；R4→⑦ 改绑到 other；R5→② 单模型；R6→⑧ 前缀；R7→false 页脚；R8→只有 `model` 的行；R9→observe/GR110 attr；R10→请求打到第一服务器、带第一服务器的 key）。通过。注意 R1 只在 enum 是 `[]string` 时才对应真实运行路径，见 PKF3。
- 设计“验证”落点：native 单测（T1 ①–⑤、T2 页脚与 `:tasks`）；wiring 优先级（⑥）；接线与 trace（T2 GR110）；GR110 + 跨 provider（T2）；反向（R1、R3 等）；真实 provider 不需要（T3）。“有序”只验证了“与入参同序”，排序本身和描述文案没有断言，见 PKF4。GR110 的“裸 fallback 未改绑”挪到了 ⑦，见 PKF5。
- SR1301 安全核对：鉴权（认证/授权）——不适用，没有新增入口；注入防护——不适用，没有拼接命令或 SQL；秘密不进日志/输出/仓库——已核对，meta 和 trace 只记 `<provider>/<model>`，key 只在 provider 内部用；GR110 断言的是请求头，不进 trace；入参校验——已核对，enum 加 Execute 精确匹配，fork 带 model 在 `Scope()` 之前报错；资源归属——已核对，只能选可选模型集里的 spec，每个 spec 自带 provider 和凭据，不跨 provider 传递。

## 发现

### PKF1 [MEDIUM] `childModels` 解析 `agents.model` 裸引用时，默认 provider 与现状不同（CORE_CORRECTIVE，user_visible_effect: true）

- 证据: 计划 T1 写的是“默认 spec = `appconfig.ResolveModel(s.settings.Model, providers, rs.models.Main.Provider.ID)`”，其中 `rs` 按 `s.mainModel`（`--model` / `SUGA_MODEL`）加载。现状是 `subagent.go:173` → `loadRuntimeSettings(agents.model)` → `ReadModelSettings(flagModel)`，裸引用的默认 provider 取配置 `model` 的 provider（providers.go:639-646），不取 `--model` 的。`ResolveModel` 在默认 provider 没有 models 列表时直接绑定，不做宽松匹配（providers.go:476-486）。
- 影响: 设置举例：配置 `model: p1/a`，`agents.model: b`（只在 p1 下列出），启动时 `--model anthropic/x`（预设 provider，没有 models 列表；gofer 派 job 常带 `--model`）。不传 per-call 时，现状子 agent 跑 `p1/b`，照计划实施后会跑 `anthropic/b`，请求发到另一个端点，大概率失败。这违反 D3 的“现状保留”，也不在设计披露的两条用户可见差异里。现有 `TestSubAgentModel` 用的是同 provider 的 `openai/gpt-4.1`，测不出这个差异。只有“默认 provider 没有 models 列表或也列了该名字”时才会出现，范围窄，所以不判阻断。
- 建议: 默认 spec 改用 `appconfig.ReadModelSettings(s.settings.Model)` 的 `.Main`，与现状逐字等价（失败时加前缀 `agents.model:`）；或者把默认 provider 定为配置 `model` 的 provider。⑥ 再加一个子用例：`mainModel` 用另一个没有 models 列表的 provider，裸 `agents.model` 仍落在配置 `model` 的 provider 上。

### PKF2 [LOW] T1/T2 有几处签名和测试输入没写明，同类一次列全（CORE_CORRECTIVE，user_visible_effect: false）

- 证据与出现点:
  1. 计划称“签名为合同”，写了 `assemble(kind, seed, perCall)`，但 `RunAgent` 要填 `rep.Model = rs.models.Main.Ref()` 和 `rep.ModelChanged`，而 `rs`、`changed` 只在 `assemble` 内部；`assemble` 的返回值（现在是 `(*personal.Runner, func(), error)`）怎么改没有写，`build(kind)` 也随之受影响。
  2. `childModels` 里传给 `ResolveModel` 的 `providers` 从哪来没写（`subAgents` 不持有它，需要 `appconfig.ReadProviders()`）；`loadRuntimeSettings(s.mainModel)` 出错时用什么前缀也没写（现在统一是 `agents.model:`）。
  3. ⑧ 的“坏 `agents.model`”没给具体值。默认 provider 为 openai（没有 models 列表）时，`nope/x`、`foo` 这类值都会被原样接受、不报错，只有 `openai/` 这类会报错（providers.go:463-470）。
  4. ⑥ 和 GR110 的 provider `other` 没写必须带 `type`（`ReadProviders` 要求用户 provider 带 type）。GR110 没写 `models: {m1: {}}`：缺了它，`other/m1` 不进可选模型集，enum 不足 2 项，调用会被拒。
  5. GR110 子场景要在同一个 `TestRunWithSubAgent` 里，而现有断言 `assert.Len(t, all, 2)`、`rep.Models` 长度 1 依赖独立的 store。计划写了“新配置”，没写子场景要用自己的 `SUGA_HOME`/workspace。`subAgentServer` 的 agent 参数是写死的（subagent_test.go:70），也不记录请求头，需要参数化，并记录 `Authorization` 和 `model`。
- 影响: 照计划实施会先撞上失败再自己补，T2 的执行者是较弱的 flash 模型，返工风险更高。不同的补法最终用户可见结果相同，所以不判阻断。
- 建议: 在 T1 写明 `assemble` 的返回值（例如多返回 `ref string, changed bool`，`build` 丢弃）、providers 来源和 loadRuntimeSettings 的错误前缀；⑧ 给值 `openai/`。在 ⑥ 和 GR110 写出完整的 provider 配置（`type: openai`、`base_url`、`api_key`、`models`）。在 GR110 写明子场景用独立的 `SUGA_HOME`/workspace，并把 server 改成可传入 agent 参数、记录请求头的形式。

### PKF3 [LOW] `model` enum 的元素类型没定，决定真实运行时由谁拒绝非法值（CORE_CORRECTIVE，user_visible_effect: false）

- 证据: 计划写的是 `"enum":models`，`models` 是 `[]string`。`agentcore` 在 Execute 之前会跑 `prepareToolCalls` 预校验（pkg/agentcore/runtime.go:499），只认 `schema["enum"].([]any)`（tool_validation.go:268）。现有 `type` 的 enum 用的是 `[]any`（agent.go:149）。
- 影响: 用 `[]string`，预校验跳过，由 Execute 按 D1 文案报错。用 `[]any`，非法值在预校验就被拒，模型看到的是 `argument "model" must be one of ...`，D1 的文案和 ③、R1 只覆盖直接调用 Execute 的路径。两种都能拒绝非法值，只是文案和入口不同。
- 建议: 在 T1 写明取哪一种。若要求真实运行时出现 D1 文案，就明确用 `[]string` 并注明原因；若与 `type` 保持一致用 `[]any`，则写明预校验文案可以接受，③ 只作为 Execute 的兜底。

### PKF4 [LOW] D2 的“排序”、描述文案和 manifest 一处 `SetModels` 没有任何断言（CORE_CORRECTIVE，user_visible_effect: false）

- 证据: ① 只断言 enum 与 `SetModels` 入参同序。排序靠 runtime.go 传入 `modelOptions`（目录已排序，model_catalog.go:96-98），没有测试核对接线时传的确实是这份列表，而不是从 `modelSpecs` map 遍历出来的。描述里的“Not for type fork”没有断言。manifest.go:614 的 `SetModels` 在可追溯表里没有对应验证，而这份 schema 会通过 `LoadLocalEnv` 的 `InputSchema` 对外输出（localenv.go:104-105）。
- 影响: 接线写错（map 无序或漏掉 manifest）时所有用例仍然通过；进程内 enum 不变，核心验收不受影响。
- 建议: 加一个 wiring 断言，例如 `LoadLocalEnv` 里 agent 的 `InputSchema.properties.model.enum` 等于 `configuredModelOptions` 已排序的 ref；runtime 一处可复用同一断言，或在 ① 里断言描述含 `fork`。

### PKF5 [LOW] 设计列在 GR110 下的“裸 fallback 引用未改绑”在计划里改由 ⑦ 覆盖，但没有写明这是偏离（CORE_CORRECTIVE，user_visible_effect: false）

- 证据: 设计“验证”的 GR110 条目包含“且裸 fallback 引用未改绑”。计划 T2 的 GR110 断言没有这一项，它落在 T1 ⑦ 和 R4；可追溯表 D5 行写了 ⑦，但没说明 GR110 去掉了这项断言。
- 影响与判断: 不做端到端检查可以接受。`assemble` 把 `childModels` 返回的 `rs.models` 整体交给 `buildMainProviderWithEstimate` 和 `priceLookup`，fallback 只可能在 `childModels` 里重新解析，⑦ 加 R4 正好钉住这一点。端到端要触发 fallback，得让主请求先失败，成本高、收益低。要补的只是文档留痕。
- 建议: 在 T2 或可追溯表加一句：“GR110 不断言 fallback，改由 ⑦/R4 覆盖，理由是 assemble 整体使用 rs.models”。

## 覆盖缺口与限制

- 只做静态推演，没有实际编译或运行 R1–R10，也没有预跑 focused 命令。
- 没有评审 Standards/Governance 轴，包括 `:tasks` 属于只在 chat 出现的行为、是否应补 ptye2e（AGENTS.md 验证节），这一项留给另一轴。
- `skills/suga-guide/references/tools.md#子agent` 内置指南没有列入文档更新；设计没有要求，记为可选的后续增强（DEFERRED_ENHANCEMENT），不单列编号。

## 结论

PASS：没有 `CORE_BLOCKING`。PKF1–PKF5 都是 `CORE_CORRECTIVE`，其中 PKF1 标了 `user_visible_effect: true`，建议计划批准前修正。

## 剩余风险与后续

- 修正 PKF1 时，⑥ 要加跨 provider 的裸 `agents.model` 子用例，否则这处回归没有测试能发现。
- T2 由 flash 模型在 Windows 主机执行；PKF2 的第 4、5 项不补，返工概率较高。
- 按 ledger 2.2.0 的规则，PKF1 带 `user_visible_effect: true`，修订后可以开一轮纠正确认轮，只复核 changed/dependent scope。

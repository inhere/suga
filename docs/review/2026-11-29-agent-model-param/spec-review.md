<!-- template_id: review; template_version: 1.2.0 -->
# suga-kdv1 agent 工具按次指定子 agent 模型 设计评审（第 1 轮 · Spec/Executability 轴）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `1940ea7b`；subject `docs/design/2026-11-29-agent-model-param-design.md`
- 修订版本: Draft 0.2
- 评审者: 独立 reviewer（Spec/Executability 轴，子 agent，未参与本设计起草与修订）
- 日期: 2026-11-29
- 排除项: 用户已定的 Q1/Q2/Q3（D8–D10）不再评判；Standards/Governance 轴（代码组织与 GR107–GR110 结构核对）归另一轴；REPORT_ONLY，不修改仓库

## 输入与方法

- 全量读取：review-contract payload（`tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`）、`AGENTS.md`、设计全文。
- 对照代码：`pkg/agentcore/tools/native/agent.go`（全文）；`internal/wiring/subagent.go`（RunAgent/assemble）、`runtime.go:391-570`、`runtime_build.go:33-60,162-185,266`、`runtime_methods.go:1-60`、`manifest.go:575-640,682-731`；`internal/config/model_catalog.go:150-200`、`providers.go:444-490,631-690,745-758`、`agents.go:19-28`；`internal/personal/observe.go:538`、`trace.go:296,399-420`、`tasks.go:188-210`；`internal/wiring/subagent_test.go:24-44`；补读同类消费者 `internal/chat/render_agents.go:62,88,226-229`、`internal/acpserver/policy.go:484-490`、`internal/chat/chat_commands.go:91`、`internal/cli/acp.go:40-110`、`internal/cli/run.go:116-145`、`internal/cli/subagent_test.go:1-110`。
- 方法：逐条核对调度方要求的 7 个问题，对每个新增机制先问必要性再问内部有效性。

## 验收标准

- 核心验收：per-call `model` 只能取 `:model` 可选集；所选模型真正驱动子 Runner 的 provider、窗口、价格、fallback；fork 带 `model` 明确拒绝；trace / 任务 / 页脚显示实际模型；不破坏 `agent: ` 前缀契约与缓存前缀稳定；验证可证明以上行为。
- 合同：review-contract（CORE_BLOCKING 限五类并需 necessity proof）、SR1403/SR1409、GR108/GR110、SR1301。

逐问核对结论（事实）：

1. 枚举集合：`configuredModelOptions(opts.Model)`（`runtime_build.go:162`）→ `SwitchableModelSpecs`（`model_catalog.go:185`）= `:model` 用的同一 `modelSpecs`/`modelOptions`（`runtime_methods.go:36`），catalog 已排序。round-trip 一致：可选集的 ref 用 `ResolveModel(ref, providers, "")` 得到，子 Runner 的 `ReadModelSettings(ref)` 对显式 `<provider>/<model>` 走同一解析。进程内稳定：配置为进程级 gookit 全局，只有 `suga config` 子命令会 `Reload`（`internal/cli/config.go:230`），chat/ACP 内无重载入口。
2. 工具表重建：`:model` 只切 Runner 并改 `view_image` 可见性（`runtime_methods.go:58`），不重建 agent 工具；ACP 每个 prompt 重开 runtime（`acp.go:43,84`），sugasdk 每会话 `wiring.Open`，都从同一进程配置重算，枚举不变。MCP 重载与分段不触碰 agent 工具。跨进程 resume 时 `opts.Model` 取会话所选模型（`run.go:138-141`），只有该模型不在 providers 列表等极端情形会让集合变化（见限制）。
3. 模型到子 Runner：`assemble` 把引用交给 `loadRuntimeSettings`→`ReadModelSettings`，`Main` 决定 provider（`buildMainProviderWithEstimate`，凭据来自该 spec 的 provider 配置，与 `:model` 同路径）、窗口、`MaxOutputTokensFor`、价格（`PriceLookup` 含 Main，`providers.go:745`）。跨 provider 可工作，但 fallback/compact 会按所选 provider 重新解析（KF1）。
4. fork 错误路径：设计写“返回错误”，未定形式与位置（KF3）。
5. manifest 第二处注册：设计已覆盖（`manifest.go:613`；`loadManifest` 有 `opts.Model` 可调 `configuredModelOptions`）。
6. 前缀契约：5 处消费者（`agent.go:287` 生产方、`render_agents.go:62/226` 判 Kind 与前缀、`render_agents.go:88/229` TrimPrefix 取描述、`analyze.go:244` 判 Kind）只依赖 `Kind=="agent"` 与 `agent: ` 前缀，`agent: <描述> [<ref>]` 保持契约；后缀会进入状态行与完成摘要显示（KF5）。
7. 验证：单测 + wiring 优先级 + httptest 接线 + 反向验证可证明核心行为；GR110 入口写法与仓库实际不符、缺跨 provider 用例（KF4、KF1）。

## 发现

### KF1 [MEDIUM] 跨 provider 的 per-call 模型：fallback/compact 按所选 provider 重新解析，与 `:model` 行为不一致且无用例

- disposition: CORE_CORRECTIVE；user_visible_effect: true
- 证据: `subagent.go:171` 每次 `loadRuntimeSettings(s.workspace, model, ...)`；`providers.go:663-688` 以 `main.Provider.ID` 为默认 provider 重新解析 `compact_model`/`models.*`/`fallback_models` 的裸引用；`ResolveModel` 对裸名做宽松匹配，多个匹配即报错（`providers.go:449-451`）。而 `:model` 复用启动时已解析的 `rt.fallbacks`（`runtime_methods.go:47`）。设计 D5 与“已确认事实”写“fallback 链随所选模型”，实际是全局 `fallback_models` 列表、仅裸引用随所选 provider 变；`assemble` 的失败统一包成 `agents.model: %w`（`subagent.go:173`）。验证节只有同 provider 用例（`subagent_test.go:24-44`、`internal/cli/subagent_test.go` 单一 openai 假端点）。
- 影响: 选了与父不同 provider 的模型时，(a) 裸 fallback 可能绑到错误 provider，或因歧义匹配使子 Runner 构建失败——枚举里列出的模型却不可用；(b) 失败信息归因为 `agents.model`，误导用户。属既有 `agents.model` 路径的同一行为，但本功能让跨 provider 选择成为日常用法。
- 建议: 在 D5 写明二选一并据此测试：① 子 Runner 复用父 runtime 已解析的 fallbacks（与 `:model` 一致，推荐）；② 明确沿用现有重新解析并接受上述行为。错误前缀按来源区分（per-call 写 `model %q:`）。wiring 测试加一个第二 provider（不同 base_url/api_key）的用例，断言子请求打到第二个端点且带其凭据。

### KF2 [LOW] “已确认事实/决策”中三处表述与代码不符（同类穷尽）

- disposition: CORE_CORRECTIVE；user_visible_effect: false
- 证据与出现点:
  1. D2“`:model` 不改配置也不重建工具表”：`SwitchModel` 会改 `view_image` 可见性（`runtime_methods.go:56-58`），工具表随模型变；agent 的枚举不受影响，结论成立但理由不准。
  2. D5/事实第 4 条“fallback 链随所选模型”：见 KF1。
  3. 安全第 2 条与 D9“`agents.max_tokens` 与父会话 budget 仍生效/兜底”：父 budget 只约束前台子 agent（`subagent.go` 字段注释 `budget`；`runner_finish.go:107-110` `!meter.parentBackground`）；后台子 agent 只受 `agents.max_steps/max_tokens/timeout`（默认 30/400k/10m，`agents.go:28`）约束。
- 影响: 不改变实现结果，但费用兜底的论证依据不准确，实施者可能为后台场景误加/漏测 budget 断言。
- 建议: 三处各改一句为准确表述；D9 写成“前台另受父 budget”。

### KF3 [LOW] fork 带 `model` 的拒绝形式与位置未定

- disposition: CORE_CORRECTIVE；user_visible_effect: false
- 证据: `Execute` 现有两种错误形态：参数类错误返回 Go error（`agent.go:179,182`），fork 拒绝返回 `forkRefusal` 工具错误结果（带 `agent_type` meta，`agent.go:250-255,361-374`）；fork 分支在 `t.agents.Scope(ctx)`（宿主调用）之后（`agent.go:187-192`）。设计“关键流程 2”与 D4 只写“返回错误”，验证写“不调用宿主”。
- 影响: 两种实现都能让模型看到错误，但若放在 `Scope` 之后，“不调用宿主”的用例按字面会失败或需放宽；trace 中工具事件 meta 也会不同。
- 建议: 定为“参数校验阶段（`Scope` 之前）返回 Go error，文案 `agent: model cannot be used with type fork (a fork runs on this session's model to reuse its cache)`”，与 type 校验同处；`model` 参数描述加一句 “not for fork”，减少模型无效调用。

### KF4 [LOW] GR110 验证入口写法与仓库实际不符

- disposition: CORE_CORRECTIVE；user_visible_effect: false
- 证据: 设计写“经 `app.Run([]string{"run", ...})`”；仓库无此入口，现有经真实命令解析的子 agent 端到端测试是 `RunPersonalCLI(ctx, "run", args, ...)`（`internal/cli/run.go:116-121` → `NewPersonalCommand(...).Parse(args)`；用例 `internal/cli/subagent_test.go:80-` `TestRunWithSubAgent`，假端点按系统提示区分父子）。
- 影响: 实施者照字面找不到入口，可能另写直调处理函数的测试，不满足 GR110。
- 建议: 改为“扩展 `TestRunWithSubAgent`（`RunPersonalCLI` 经 run 命令解析）：父模型调 `agent` 带 `model`，断言子请求体 `model` 字段为所选模型、trace 工具事件有 `model` attr”。同一用例可兼作 KF1 的跨 provider 断言。

### KF5 [LOW] Summary 后缀 `[<ref>]` 会出现在 chat 状态行与后台完成摘要

- disposition: CORE_CORRECTIVE；user_visible_effect: true
- 证据: `render_agents.go:88` 与 `:229` 用 `TrimPrefix(info.Summary, "agent: ")` 作描述（后者再 `truncateLine(name, 40)`）；`:tasks`（`chat_commands.go:91`）、task 工具列表、trace task 事件 `arg`（`tasks.go:189`）都直接用 Summary。前缀契约保持（全部消费者只判 `Kind` 与前缀，已穷尽），但显示会变。
- 影响: 状态行与完成摘要多出模型后缀，长描述在 40 字截断下可能被挤掉；前台进度条目（描述来自请求）与“只知任务”的条目显示不一致。纯显示，不破坏契约。
- 建议: 在 D6 写明接受这些显示面带后缀（或改为只在 `:tasks` 渲染时从 Label `model` 拼后缀，Summary 不变）；任选其一即可。

## 覆盖缺口与限制

- 未运行代码与测试；结论基于静态阅读。
- 跨进程 resume：`run.go:138-141` 以会话所选模型作 `opts.Model`，若某会话主模型是不在 `providers.*.models` 的宽松引用，resume 后可选集可能与原进程不同，工具 schema 变化导致该会话缓存前缀失效。属既有配置/会话边缘情形，记为 DEFERRED_ENHANCEMENT，不要求本次处理。
- SR1301：鉴权——不适用（不改认证/授权，凭据沿用各 provider 配置，同 `:model`）；注入——不适用；秘密——已核对（枚举只含 `<provider>/<model>`，不含 key/base_url）；入参校验——已核对（D1 精确匹配，不走宽松匹配）；资源归属——不适用。
- 未评估代码组织与结构条目（Standards 轴职责）。

## 结论

PASS。无 `CORE_BLOCKING`：枚举即 `:model` 可选集且进程内稳定；per-call 模型经 `loadRuntimeSettings` 真正驱动子 Runner 的 provider/凭据/窗口/价格/输出上限；manifest 第二处注册已覆盖；`agent: ` 前缀契约保持；验证（单测、wiring 优先级、接线、反向验证）可证明核心行为。KF1–KF5 均为 CORE_CORRECTIVE，建议计划批准前在设计或计划中修正，其中 KF1、KF5 标 `user_visible_effect: true`。

## 剩余风险与后续

- KF1 若选“沿用重新解析”，跨 provider 选择时 fallback 行为与 `:model` 不同，需在用法文档说明。
- 后台子 agent 选贵模型时只受 `agents.*` 上限约束（KF2-3）；默认上限存在，风险可控。
- resume 边缘情形（见限制）留作后续 issue 候选。

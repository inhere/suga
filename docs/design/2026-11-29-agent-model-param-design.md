<!-- template_id: design; template_version: 1.2.0 -->
# agent 工具按次指定子 agent 模型 设计

> 状态：Draft 0.3 / 已批准进入计划（2026-11-29）；issue `suga-kdv1`

- 思考模式：RIGOROUS；核心目标：`agent` 工具加可选 `model`，模型可把便宜的搜索交给便宜模型、难的分析交给强模型。
- scope freeze：`agent` 工具参数与校验、子 agent 模型优先级、trace / `:tasks` / 页脚显示实际模型；其余 deferred。
- 暴露度：Full（见“安全”第 1 条）；review budget：两轴评审，第 1 轮全 PASS 即止，报告与 ledger 在 `docs/review/2026-11-29-agent-model-param/`（`standards-review.md`、`spec-review.md`、`review-ledger.json`）；停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-29 | Claude | 初稿 |
| 0.2 | 2026-11-29 | Claude | 用户 2026-11-29“kdv1 Q1 选 A，Q2 选 A，Q3 选 A”：Q1–Q3 转为 D8–D10，待确认清空 |
| 0.3 | 2026-11-29 | Claude | 第 1 轮后的未复核修订（两轴 PASS，见下表）：子 agent 复用父 runtime 的 fallback/compact；fork 带 model 改为参数校验期报错；显示改动收窄；更正三处事实 |

第 1 轮处理：

| 发现 | 处理 |
|---|---|
| KF1 | D5：rs 按父模型加载、只换 Main，fallback/compact 与父 runtime 相同（同 `:model`）；错误前缀 `agent model:` / `agents.model:`；验证加第二 provider |
| KF2 | 更正 D2（`view_image`）、D5（全局 fallback 列表）、安全第 2 条与 D9（budget 只管前台） |
| KF3 | D4：`Scope()` 之前与 type 校验同处返回 Go error；参数描述写明 fork 不可用 |
| KF4 | GR110 改为扩展 `TestRunWithSubAgent`（`RunPersonalCLI(ctx, "run", ...)`），兼作 KF1 断言 |
| KF5、KS3 | D6：Summary 不变，`:tasks` 从 Label 拼 `[<ref>]`；页脚只在与默认不同时追加；去掉截断；各写必要性并补断言 |
| KS1 | 声明补评审目录与 ledger；范围补“受影响项目：仅 suga” |
| KS2 | 安全第 1 条补决定权转移与按 provider 取凭据 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

用户 2026-11-29：“登记子 agent 指定模型”。现在 `agents.model` 对全部 explore/research 子 agent 一刀切；目标是每次调用可选模型，且只能选配置里已有的模型。

## 名词

- 可选模型集：`:model` 可切换的同一组 `<provider>/<model>`（`providers.*.models` 键 + 主模型、`compact_model`、`fallback_models` 引用）。

## 范围与非目标

- 范围：explore / research 子 agent（前台与后台）。受影响项目：仅 suga（gofer 经 `-a suga`、xhen 经 SDK 无需改动）。
- 非目标：fork（固定主会话模型以复用缓存）；新 provider、裸 endpoint；按模型的步数/token 上限；`agents.model` 为空时默认跟随 `:model` 切换后的当前模型（维持现状，另登记 issue，D8）。

## 已确认事实与规范

- 工具无 model 参数：`pkg/agentcore/tools/native/agent.go:148`（Schema）、`:168`（Execute，type 非法直接返回错误 `:179`）。
- 现有优先级：`agents.model` > 父进程启动时的 `--model`（`opts.Model`）> 配置 `model`：`internal/wiring/subagent.go:165-168`、`internal/wiring/runtime.go:558`。`agents.model` 为空时用的是**启动模型**，不是 `:model` 切换后的当前模型（`runtime_methods.go:31` 只切主 Runner）。
- fork 用种子里的父模型：`subagent.go:170`、`subagent_fork.go:81`。
- 子 Runner 的窗口、价格、输出上限从解析出的模型来：`subagent.go:173`、`:219`、`:220`、`:248`；`fallback_models` 是一份全局列表，但子 Runner 每次按所选模型的 provider 重新解析裸引用（`subagent.go:173` → `providers.go:663-688`），`:model` 则复用启动时已解析的 `rt.fallbacks`（`runtime_methods.go:47`）；`agents.max_steps/max_tokens/timeout` 与模型无关：`:237`。
- 父 budget 只约束前台子 agent（`internal/personal/runner_finish.go:108-110`），后台子 agent 只受 `agents.*` 上限（`agents.go:28`）。
- 可选模型集在启动时构建一次：`runtime.go:442` → `runtime_build.go:162` → `internal/config/model_catalog.go:185`；`:model` 用同一 map 精确匹配并在错误里列出可选名：`runtime_methods.go:35-41`。
- `ResolveModel` 有宽松匹配，未列出的名字会原样保留：`internal/config/providers.go:452`；所以不能直接拿它校验工具参数。
- trace 只记 `agentAttrKeys`：`internal/personal/observe.go:539`；渲染在 `internal/personal/trace.go:398`；`:tasks` 行只显示 Summary：`internal/chat/chat_commands.go:91`；页脚 `agent.go:225`；后台任务 Summary 须以 `agent: ` 开头：`agent.go:287`。
- manifest 单独注册一个无宿主的 agent 工具：`internal/wiring/manifest.go:613`。
- 规范：SR1403、SR1409、GR108、GR110。

## 总体方案

工具层只做“参数在不在可选模型集里”的精确校验；宿主按父模型加载 runtime 设置后只换 Main，子 Runner 其余构建不变；实际模型回填到报告并进 trace。

## 架构

代码组织（参照现有子 agent 实现，不新增包）：

- `pkg/agentcore/tools/native/agent.go`：`SetModels([]string)`；Schema 加 `model`；Execute 校验；`AgentRequest.Model`、`AgentReport.Model`/`ModelChanged`；页脚与任务 Label。
- `internal/wiring/runtime.go`：用 `modelOptions` 的 ref 调 `SetModels`（只装配，GR108）；`manifest.go:614` 同样传入，保持 manifest 与运行时 schema 一致。
- `internal/wiring/subagent.go`：`subAgents` 多存可选模型集 map；`assemble` 多收 per-call 引用，`RunAgent` 填 `AgentReport.Model = rs.models.Main.Ref()`。
- `internal/chat/chat_commands.go:91`：Label `model_param` 存在时行尾加 `[<ref>]`。
- `internal/personal/observe.go`、`trace.go`：`agentAttrKeys` 加 `model`，渲染 `model=`。

## 关键流程

1. 启动：可选模型集排序后交给工具；少于 2 个时不出现 `model` 参数。
2. 调用：与 type 校验同处、`Scope()` 之前：`type: fork` 带 `model` → Go error；`model` 不在集内 → Go error；为空 → 现有优先级。
3. 运行：宿主按父模型加载 rs，把 `rs.models.Main` 换成所选 spec；窗口、价格、输出上限随之变化，fallback/compact 与父 runtime 相同。
4. 结束：报告带实际模型，进 tool 结果 meta 与任务 Label `model`（trace）；按次传入时任务开始即设 Label `model_param`。

## 安全、数据、运维与回滚

1. 暴露度 Full：仓库公开、推 tag 发三平台 release，README 有对外安装方式，无“没有外部用户”的依据，SR1409 按不明处理。本次不是安全放宽：只能选用户已配置、本可 `:model` 切换的模型，不碰工具白名单与审批。决定权由人（`:model`）转给模型，`suga run` 与 ACP 下本来就没有 `:model`；但目的地仍限于已配置的 provider。凭据按 provider 各自读取 key（`providers.go:190`），不跨 provider 传递。
2. 费用：模型可能选更贵的模型；`agents.max_steps/max_tokens/timeout` 始终生效，前台子 agent 另受父 budget（用量按所选模型计价）。
3. 数据：只新增 tool 结果 meta 键与任务 Label；旧版本忽略未知键。回滚：revert。

## 决策

- D1 取值：只接受可选模型集里的规范 `<provider>/<model>`，精确匹配，不走宽松匹配；错误沿用 `:model` 写法 `model %q is not configured; choose one of: ...`，全部列出。
- D2 暴露：用 JSON Schema `enum`，启动时由配置生成并排序，之后不变；`:model` 只改 `view_image` 的可见性，不改配置也不碰 agent 工具，枚举保持稳定；描述写“省略则用默认子 agent 模型；fork 不可用”。
- D3 优先级：per-call `model` > `agents.model` > 启动模型（`--model` / `SUGA_MODEL` / `model`）；现状保留，不改为跟随 `:model`（D8）。
- D4 fork：带 `model` 在参数校验期（`Scope()` 之前，与 type 校验同处）返回 Go error：`agent: model cannot be used with type fork (a fork runs on this session's model to reuse its cache)`。不选静默忽略：模型会以为拿到了便宜的运行。
- D5 模型与上限：非 fork 子 agent 按父模型加载 rs、只把 Main 换成所选 spec，复用父 runtime 已解析的 fallback/compact，不按所选 provider 重新解析裸引用（同 `:model`）；窗口、价格、输出上限随所选模型；`agents.*` 与 budget 不按模型区分。错误前缀按来源：按次传入写 `agent model:`，配置写 `agents.model:`。
- D6 可见：tool meta 与 trace attr `model`、任务 Label `model`（核心验收）；Summary 不变。`:tasks` 仅在按次传了 `model` 时由 Label `model_param` 拼出 `[<ref>]`——用户能看出哪个后台任务换了模型（费用不同）。页脚只在所选模型与默认子 agent 模型不同时（`ModelChanged`）追加——主模型据此知道报告出自哪个模型，其余调用的结果文本不变。
- D7 开关：不加 `agents.allow_model_param`；选模型不是安全边界，费用由已有上限兜底。
- D8 默认模型：本次不改为跟随 `:model`，现状写入非目标，另登记 issue。
- D9 覆盖：per-call `model` 可覆盖 `agents.model`，由 `agents.max_tokens` 兜底，前台另受父 budget。
- D10 暴露度：维持 Full，走两轴评审。

## 验证

- 单测（native）：两次 Schema 的 enum 相同且有序；少于 2 个模型时无参数；未知值报 Go error 并列出全部可选名；fork + model 报 Go error 且不调用 `Scope()`；页脚仅 `ModelChanged` 时含模型；`:tasks` 行仅有 `model_param` 时含 `[<ref>]`。
- 单测（wiring）：扩展 `TestSubAgentModel`（`subagent_test.go:24`）覆盖 per-call > `agents.model` > 启动模型。
- 接线：httptest 记录子请求体，带 `model` 调用时请求的模型 id 为所选模型，trace 事件有 `model` attr。
- GR110 + 跨 provider：扩展 `TestRunWithSubAgent`（`internal/cli/subagent_test.go:81`，入口 `RunPersonalCLI(ctx, "run", ...)`）：配第二个 provider（不同 base_url 与 key），父模型调 `agent` 带该 provider 的模型，断言子请求打到第二个端点、带其 key、`model` 字段为所选模型，且裸 fallback 引用未改绑，trace 工具事件有 `model` attr。
- 反向：去掉校验、去掉优先级中的 `req.Model`，对应用例须失败（先确认能编译）。
- 真实 provider：不需要，协议路径不变。

## 待确认事项

无。选项记录（用户 2026-11-29 均选 A）：

- Q1 默认是否跟随 `:model`：A 不改，另登记 issue；B 本次一起改。→ A（D8）
- Q2 per-call 能否覆盖 `agents.model`：A 可覆盖；B 设了即锁定。→ A（D9）
- Q3 暴露度：A 维持 Full；B 给出依据后入本机工具档。→ A（D10）

## 结论与人工计划 Gate

按 D1–D10 实施，预计 7 个文件、约 170 行。

与用户选择之外的用户可见差异：`agents.model` 指向另一 provider 时，裸 fallback 引用不再改绑到该 provider（D5，与 `:model` 一致）；所选模型与默认不同时，子 agent 结果页脚多一个模型名（D6）。

待确认项已由用户定（D8–D10）；需用户批准本设计后再写计划；本设计不授权实施。

批准记录：2026-11-29 用户原话“批准 suga 子 agent 指定模型设计 0.3（接受未复核修订），开始写计划”。授权进入计划，不授权实施。

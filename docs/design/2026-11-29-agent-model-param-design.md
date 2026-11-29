<!-- template_id: design; template_version: 1.2.0 -->
# agent 工具按次指定子 agent 模型 设计

> 状态：Draft 0.2 / 待人工计划批准；issue `suga-kdv1`

- 思考模式：RIGOROUS；核心目标：`agent` 工具加可选 `model`，模型可把便宜的搜索交给便宜模型、难的分析交给强模型。
- scope freeze：`agent` 工具参数与校验、子 agent 模型优先级、trace / `:tasks` / 页脚显示实际模型；其余 deferred。
- 暴露度：Full（见“安全”第 1 条）；review budget：两轴评审，第 1 轮全 PASS 即止；停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-29 | Claude | 初稿 |
| 0.2 | 2026-11-29 | Claude | 用户 2026-11-29“kdv1 Q1 选 A，Q2 选 A，Q3 选 A”：Q1–Q3 转为 D8–D10，待确认清空 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

用户 2026-11-29：“登记子 agent 指定模型”。现在 `agents.model` 对全部 explore/research 子 agent 一刀切；目标是每次调用可选模型，且只能选配置里已有的模型。

## 名词

- 可选模型集：`:model` 可切换的同一组 `<provider>/<model>`（`providers.*.models` 键 + 主模型、`compact_model`、`fallback_models` 引用）。

## 范围与非目标

- 范围：explore / research 子 agent（前台与后台）。
- 非目标：fork（固定主会话模型以复用缓存）；新 provider、裸 endpoint；按模型的步数/token 上限；`agents.model` 为空时默认跟随 `:model` 切换后的当前模型（维持现状，另登记 issue，D8）。

## 已确认事实与规范

- 工具无 model 参数：`pkg/agentcore/tools/native/agent.go:148`（Schema）、`:168`（Execute，type 非法直接返回错误 `:179`）。
- 现有优先级：`agents.model` > 父进程启动时的 `--model`（`opts.Model`）> 配置 `model`：`internal/wiring/subagent.go:165-168`、`internal/wiring/runtime.go:558`。`agents.model` 为空时用的是**启动模型**，不是 `:model` 切换后的当前模型（`runtime_methods.go:31` 只切主 Runner）。
- fork 用种子里的父模型：`subagent.go:170`、`subagent_fork.go:81`。
- 子 Runner 的窗口、价格、输出上限、fallback 链都从解析出的模型来：`subagent.go:173`、`:177`、`:219`、`:220`、`:248`；`agents.max_steps/max_tokens/timeout` 与模型无关：`:237`。
- 可选模型集在启动时构建一次：`runtime.go:442` → `runtime_build.go:162` → `internal/config/model_catalog.go:185`；`:model` 用同一 map 精确匹配并在错误里列出可选名：`runtime_methods.go:35-41`。
- `ResolveModel` 有宽松匹配，未列出的名字会原样保留：`internal/config/providers.go:452`；所以不能直接拿它校验工具参数。
- trace 只记 `agentAttrKeys`：`internal/personal/observe.go:539`；渲染在 `internal/personal/trace.go:398`；`:tasks` 行只显示 Summary：`internal/chat/chat_commands.go:91`；页脚 `agent.go:225`；后台任务 Summary 须以 `agent: ` 开头：`agent.go:287`。
- manifest 单独注册一个无宿主的 agent 工具：`internal/wiring/manifest.go:613`。
- 规范：SR1403、SR1409、GR108、GR110。

## 总体方案

工具层只做“参数在不在可选模型集里”的精确校验，宿主按优先级把模型引用交给已有的 `loadRuntimeSettings`，子 Runner 其余构建不变；实际模型回填到报告，trace、任务、页脚各加一处显示。

## 架构

代码组织（参照现有子 agent 实现，不新增包）：

- `pkg/agentcore/tools/native/agent.go`：`SetModels([]string)`；Schema 加 `model`；Execute 校验；`AgentRequest.Model`、`AgentReport.Model`；页脚、任务 Label 与 Summary。
- `internal/wiring/runtime.go`：用 `modelOptions` 的 ref 调 `SetModels`（只装配，GR108）；`manifest.go:614` 同样传入，保持 manifest 与运行时 schema 一致。
- `internal/wiring/subagent.go`：`assemble` 多收一个 per-call 引用，`RunAgent` 填 `AgentReport.Model = rs.models.Main.Ref()`。
- `internal/personal/observe.go`、`trace.go`：`agentAttrKeys` 加 `model`，渲染 `model=`。

## 关键流程

1. 启动：可选模型集排序后交给工具；少于 2 个时不出现 `model` 参数。
2. 调用：`model` 为空 → 现有优先级；非空 → 精确匹配，不在集内返回错误；`type: fork` 带 `model` → 返回错误。
3. 运行：宿主以 per-call 引用构建子 Runner，窗口、价格、输出上限、fallback 链随之变化。
4. 结束：报告带实际模型，进 tool 结果 meta / 任务 Label / 页脚。

## 安全、数据、运维与回滚

1. 暴露度 Full：仓库公开、推 tag 发三平台 release，README 有对外安装方式，无“没有外部用户”的依据，SR1409 按不明处理。本次不是安全放宽：只能选用户已配置、本可 `:model` 切换的模型，不碰凭据、工具白名单与审批。
2. 费用：模型可能选更贵的模型；`agents.max_tokens` 与父会话 budget 仍生效（用量按所选模型计价）。
3. 数据：只新增 tool 结果 meta 键与任务 Label；旧版本忽略未知键。回滚：revert。

## 决策

- D1 取值：只接受可选模型集里的规范 `<provider>/<model>`，精确匹配，不走宽松匹配；错误沿用 `:model` 写法 `model %q is not configured; choose one of: ...`，超过 20 个截断为 `... N more`。
- D2 暴露：用 JSON Schema `enum`，启动时由配置生成并排序，之后不变；`:model` 不改配置也不重建工具表，前缀保持稳定；描述只写一句“省略则用默认子 agent 模型”。
- D3 优先级：per-call `model` > `agents.model` > 启动模型（`--model` / `SUGA_MODEL` / `model`）；现状保留，不改为跟随 `:model`（D8）。
- D4 fork：带 `model` 直接返回错误，说明 fork 用本会话模型以复用缓存。不选静默忽略：模型会以为拿到了便宜的运行。
- D5 上限：窗口、价格、输出上限、fallback 链随所选模型；`agents.max_steps/max_tokens/timeout` 与 budget 不按模型区分。
- D6 可见：trace attr `model`、任务 Label `model`、页脚追加模型；`:tasks` 仅在传了 `model` 时 Summary 写成 `agent: <描述> [<ref>]`（任务开始时已知）。
- D7 开关：不加 `agents.allow_model_param`；选模型不是安全边界，费用由已有上限兜底。
- D8 默认模型：本次不改为跟随 `:model`，现状写入非目标，另登记 issue。
- D9 覆盖：per-call `model` 可覆盖 `agents.model`，由 `agents.max_tokens` 与 budget 兜底。
- D10 暴露度：维持 Full，走两轴评审。

## 验证

- 单测（native）：两次 Schema 的 enum 相同且有序；少于 2 个模型时无参数；未知值报错并列出可选名；fork + model 报错且不调用宿主。
- 单测（wiring）：扩展 `TestSubAgentModel`（`subagent_test.go:24`）覆盖 per-call > `agents.model` > 启动模型。
- 接线：httptest 记录子请求体，带 `model` 调用时请求的模型 id 为所选模型，trace 事件有 `model` attr。
- GR110：经 `app.Run([]string{"run", ...})` 的脚本化 provider 让主模型调 `agent` 并带 `model`，断言子会话模型与 trace 输出。
- 反向：去掉校验、去掉优先级中的 `req.Model`，对应用例须失败（先确认能编译）。
- 真实 provider：不需要，协议路径不变。

## 待确认事项

无。选项记录（用户 2026-11-29 均选 A）：

- Q1 默认是否跟随 `:model`：A 不改，另登记 issue；B 本次一起改。→ A（D8）
- Q2 per-call 能否覆盖 `agents.model`：A 可覆盖；B 设了即锁定。→ A（D9）
- Q3 暴露度：A 维持 Full；B 给出依据后入本机工具档。→ A（D10）

## 结论与人工计划 Gate

按 D1–D10 实施，预计 6 个文件、约 150 行。待确认项已由用户定（D8–D10）；需用户批准本设计后再写计划；本设计不授权实施。

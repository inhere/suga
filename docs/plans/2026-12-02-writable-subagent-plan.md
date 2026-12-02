<!-- template_id: plan; template_version: 1.3.1 -->
# 可写子 agent（worker）实施计划

> 状态：Draft 0.2
> issue：suga-z23s

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：按已批准设计 0.6 落地 `agent{type: worker}`，包括：
  - 可写文件、可执行 shell，可前台、后台、并行；
  - Ask 只由人回答：前台当场问，后台经主 agent 的 `task approve` 强制问人；
  - `task send`；worker 检查点与撤销；写入账本；
  - ACP 会话级状态；sugasdk 跟随 `AllowWrite`。
- scope freeze：
  - 只做设计 0.6 的 D1–D10 与“验证”一节；设计“后续（不在本期）”与非目标不进计划。
  - 设计没写到、本计划必须补的实现细节列在“设计缺口的处理”（G1–G13）。
  - 改了设计原文或验证方式的，单列在“相对设计的偏离与新增”表（V1–V8），批准时请用户逐项确认。
  - 实施中发现的语义变化返回计划 Gate。
- review budget：
  - 两轴评审（standards / spec），封顶两轮，报告与 ledger 放 `docs/review/2026-12-02-writable-subagent-plan/`。
  - 第 1 轮：standards PASS（PG1–PG7），spec BLOCKED（PS1–PS27，其中 3 项 CORE_BLOCKING），已在 0.2 处理（见“第 1 轮处理”）。
  - 第 2 轮仍有 `CORE_BLOCKING` 时，交用户三选一：再评一轮 / scope-reset / 接受风险。
  - 停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：5 个波次 12 个任务；按代码补齐设计未定义的签名（`AgentTool.SetWorker`、`tasks.Mailbox`、`tools.WorkerAsker`、`PausableClock`、预开收件箱、进程级写入账本等）；（同版本元数据修正）T4 移到 W2、不写桩；去掉 `SUGA_TEST_WORKER_APPROVAL_WAIT` 钩子，等待超时只做单测 |
| 0.2 | 2026-12-02 | Claude | 处理第 1 轮评审（spec PS1–PS27、standards PG1–PG7），逐项见“第 1 轮处理”。主要改动：<br>- 结构：T5、T7 各拆成 a/b，T9 排在 T7a 之后，共 7 个波次 15 个任务。<br>- 新机制：D8 结构化计数与审批事件；`Mailbox.Attach/Notify/Withdraw`，`Take` 带取消信号；预开收件箱的交接锁；缓冲容量。<br>- 判定：worker 的外部来源恢复裁决模型（chat/sugasdk）。<br>- 落点：运行判定来源、`runtime_worker.go` 与 `runtime.go` 行数预算、`chat.go` 不改（撤销回调走 personal 观察者）。<br>- 文档与校验：偏离与新增表、schema 再生成、`SKILL.md`、Windows 命令、授权细化 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

第 1 轮处理（报告 `docs/review/2026-12-02-writable-subagent-plan/spec-review.md`、`standards-review.md`；0.2 未复核）：

| 发现 | 处理 |
|---|---|
| PS1（阻断） | T1：`AgentReport` 加结构化计数，前台写进工具结果 metadata，后台用 `r.Count` 写进任务结束事件。T3：`agentAttrKeys` 加这些键（`observe.go:539`）。T5b、T7a 填数。T7a：审批请求与回答用 `Runner.RecordEvent`（`observe.go:590`）写进子会话，attrs 带 `parent_session_id`。各有单测；W1 只断言已实现的字段 |
| PS2（阻断） | T1：`Mailbox.Attach(r Reporter)` 在 `startAgentTask` 的 `Run` 闭包里、`RunAgent` 之前调用。`Mailbox.Notify/QuietNotify` 转给 Reporter，wiring 只拿 `req.Mailbox`。`forwardAsk` 签名不再带 Reporter |
| PS3（阻断） | T9 依赖 T7a，与 T7b 同在 W5；可追溯表与 Gate 的并行披露同步更新 |
| PS4、PS24 | T3：新增 `Runner.SteerChild`，查表与 push 都在 `steerMu` 下完成，返回值区分两种“已排队”。`openSteerInbox` 在 `steerMu` 内锁旧收件箱、置 `closed` 并移走 `pending`。补 100 轮交错用例与反向验证 |
| PS5 | T1：`Mailbox.Withdraw(id, outcome)`；`Take` 另返回 `done <-chan struct{}`。T7a：`forwardAsk` 每个退出分支都撤回；`Approve` 用 `done` 派生 ctx。被 `Take` 的请求不再计 30 分钟上限（正在问人）。各补单测 |
| PS6 | `Mailbox.Notify` 先 `r.Notify` 再 `r.Progress("awaiting approval (N)")`，`task wait` 以 `WaitUpdated` 返回。T7a 补 `task wait` 用例 |
| PS7 | `MailboxCapacity = 8`，与 `steerCapacity` 一致；Bind 前超出时 `Deliver` 返回 `ErrQueueFull`。补单测 |
| PS8 | worker 的 Runner 不设 `DeadlineEnv`，作业截止由主会话把关（V5）；T5b 用例断言 |
| PS9 | worker 子会话的所有根（含 `Cwd`）都经 `workerRootTrusted`；补“`cwd` 位于已移除的附加目录”一例和反向验证 |
| PS10 | 撤销的“运行中”只看进程内登记表（chat 进程拥有它的 worker）。跨进程淘汰（`suga data gc`）把 meta `worker_state=running` 视为运行中，只在 `worker_started_at` 距今不超过 `agents.timeout + 30m` 时成立，否则视为残留。G4、T4 已改写 |
| PS11 | 主会话包装按调用时的 `api.SessionIDFrom(ctx)` 分区，worker 包装固定为父会话 id；补“同一个包装、两个会话”用例 |
| PS12、PG1 | 不改 `chat.go`：撤销恢复文件后，经 personal 的进程级观察者 `SetRestoreObserver` 通知账本（T4 加观察者，T8 注册），chat 不需要新 `Options` 字段 |
| PS13、PG2 | 新文件 `internal/wiring/runtime_worker.go` 放全部 worker 接线。`runtime.go` 总增量 ≤ +10 行：T5b ≤ +7，T8 ≤ +3，T7a 为 0。T5b、T8 完成标准写 `wc -l` 上限 |
| PS14 | T7b 文件加 `wiring/subagent.go`（只读后台分支传 `OnSession` 绑定 Mailbox，③） |
| PS15 | `:diff` 按来源显示交 T6。D9 前缀 `[来自主 agent 的消息]` 交 T7b（i18n 键 + 断言）。worker 的目录外访问交 T5b（前台问、后台转交），T7a 补“总是允许 / 批准目录外作用于主会话”（⑦）用例 |
| PS16 | T1：失败、超时、kill 三个分支的输出与通知都附改动清单，补用例。T9：加 ACP 前台 worker Ask 用例 |
| PS17 | 恢复设计 D3.2 第 3 条：裁决模型可用的入口（chat、sugasdk，运行时与会话同寿）用裁决模型，用户请求取父会话的 `LatestTypedRequest`；ACP 的裁决模型属于 prompt 运行时，命中即 Ask。G9 改写 |
| PS18 | 列入偏离表 V1，人工 Gate 第 1 条请用户确认；可追溯表 W10 一行如实标注 |
| PS19 | T4 回归改为 `-run 'TestSnapshot\|TestNativeEnvSnapshot'` 与 `-run 'TestGC\|TestUndo'`，输出不得含 `no tests to run` |
| PS20 | T1：`WorkerQuestion.Call.Arguments` 的路径参数已按 `Cwd` 改写成绝对路径（T5b 在判定前完成）。T9 断言 locations 与 diff 在 worker 的 `cwd` 之下 |
| PS21 | T4 定义标签：去掉 `sg_` 后取前 6 位，同一父会话下冲突则逐位延长到唯一；多回合加 `.<序号>`。T6 的解析用例照此写 |
| PS22、PS23 | G7 改正：`markSeen` 只丢结束通知（`tasks.go:684-697`），`QuietNotify` 解决的是“不调 `OnNotice`”。`QuietNotify` 替换同任务挂着的请求通知并加进 `Reporter` 接口；反向验证改为“`QuietNotify` 调了 `OnNotice`”。T1 文件加 `format.go` |
| PS25 | T7a 的超时用例自带 2 s `time.After` 守卫 |
| PS26 | T8：`newWriteLedger()` 供测试，生产取单例；chat 退出时 `Release(main)`；ACP 进程内的分区保留到进程结束，列为残余 |
| PS27 | T5b：`TestToolSchemaBudget` 加带 Tasks 与 Worker 的子测，按该文件注释的流程重测 `agent`、`task` 上限。安全与运维写明 `tasks.max_duration` 按真实时间计（T11） |
| PG3 | T2：`make schema` 再生成 `schema/config.schema.json`，用 `TestConfigSchemaUpToDate` 校验。T11：加 `skills/suga-guide/SKILL.md`（`:168` 子 agent 只读、`:199` gofer 摘要）。T12：Windows ptye2e 用 `suga-verify.yaml:52` 的命令 |
| PG4 | 新增“相对设计的偏离与新增”表；T12 把它回写到设计的实施记录 |
| PG5 | 授权逐项写明：真实模型用 command-code `deepseek/deepseek-v4.1-flash`，一个会话 ≤ 30 次模型调用；acpprobe 只读真实 config/.env；Windows autocrlf clone 位置；gofer plan/todo 写入 |
| PG6 | T5 拆成 T5a/T5b、T7 拆成 T7a/T7b，各为一次子 agent 运行（≤ 5400 s），提交边界写在任务里 |
| PG7 | T10 的反向验证按子测试跑；可追溯表加“设计反向验证条目”列；回滚写明 ACP/sugasdk 同样适用；T11 加过时描述的反向 grep |

## 目标与完成定义

1. worker 能力（D1、D2、D10）：
   - chat、ACP、sugasdk（`AllowWrite`）提供 `type: worker`；`suga run`、`--read-only`、ACP `read_only`、`agents.worker: false` 不提供；
   - 工具集为 explore 白名单加四个写/执行工具；
   - `cwd` 按真实路径校验。
2. 审批（D3、D4、D5）：
   - worker 的调用按主会话策略三分：Allow / 规则拒绝 / Ask；
   - 外部来源命中在 chat/sugasdk 经裁决模型判定，在 ACP 直接 Ask；
   - 前台 Ask 当场问人，带来源和 diff；
   - 后台 Ask 生成审批请求：`task approve` 强制问人，`task deny` 直接拒绝，30 分钟未处理按拒绝；
   - worker 结束后请求作废；
   - ACP 权限请求的标题保持原工具名，来源放 `_meta.suga.worker`。
3. 状态与撤销（D6–D9）：
   - 子会话 meta 记 `write_roots`、`worker_state`、`worker_started_at`；
   - `:checkpoints` 合并列出 `w:<标签>`，`:undo w:<标签>` 可撤销，运行中拒绝；
   - 有 worker 运行时拒绝 `:undo` 主回合与 `:rewind`；两种淘汰跳过运行中的子会话；
   - 写入账本在启动过 worker 的会话生效；
   - 改动清单与 trace 计数在完成、超时、kill、出错四种结束路径都写出；
   - 等待审批暂停 worker 计时；
   - `task send` 对所有后台子 agent 可用，回合前缓冲，带 `[来自主 agent 的消息]` 前缀；
   - `:diff` 按来源显示。
4. 设计“验证”一节的项目全部完成，只有偏离表 V1 例外（W10 的等待超时改由单测覆盖）：
   - 单测清单；
   - ptye2e W1–W12 进 `make smoke-go`；
   - ACP 不自动允许客户端的用例；
   - 设计列出的 14 项反向验证，每项对到任务里的具体条目（见可追溯表），结果写进提交说明；
   - Windows 主机跑 W1–W12 与 ACP 用例。
5. 收尾：
   - 文档同步面完成；
   - 全量 `-race`、staticcheck、Linux `make smoke-go`、Windows `go test ./...` 与 ptye2e 都通过；
   - 真实模型验证完成，或在交付说明写明 UNVERIFIED_REAL_ENV；
   - 偏离表回写设计；合并到本地 main 并清理。

## 范围、排除项与授权

- 范围（按包列出；括号为 `b60d992a` 时的行数，标 ⚠ 的接近 1000 行，只加接线，逻辑放新文件）：
  - `pkg/agentcore/tools/native/`：`agent.go`（463）、`task.go`（196）；新 `agent_worker.go`、`task_worker.go` 及测试。
  - `pkg/agentcore/tasks/`：`tasks.go`（860 ⚠，≤ +30 行接线）、`format.go`（`Describe`）；新 `deliver.go`、`deliver_test.go`。
  - `pkg/agentcore/tools/`：`asker.go`（61，`Question` 加字段）；新 `worker.go`。
  - `internal/config/`：
    - `agents.go`（118）、`agents_test.go`；
    - `settings_registry.go`（819 ⚠，一行）、`settings_registry_readers.go`（661）、`settings_registry_desc.go`、`settings_protected_test.go`；
    - `schema/config.schema.json`（再生成）。
  - `internal/personal/`：
    - 修改：`subagent.go`（243）、`steer.go`（437）、`observe.go`（602，`agentAttrKeys` 一行）、`undo.go`（547）、`undo_restore.go`（438，观察者一行）、`snapshots.go`（601，一个字段）、`snapshot_retention.go`（639）；
    - 新文件：`child_clock.go`、`subagent_worker.go`、`undo_worker.go` 及测试；`store/children.go`；
    - `runner.go`（999 ⚠）**不改**。
  - `internal/wiring/`：
    - 修改：`subagent.go`（454）、`runtime.go`（978 ⚠，总计 ≤ +10 行）、`chat_approver.go`（677，提问半段移出）、`origin_guard.go`（244）、`snapshots.go`（150）、`manifest.go`（738，一行）、`tool_schema_budget_test.go`；
    - 新文件：`runtime_worker.go`、`subagent_worker.go`、`worker_judge.go`、`worker_approval.go`、`chat_approver_ask.go`、`write_ledger.go` 及测试。
  - `internal/chat/`：`ask.go`（326）、`chat_undo.go`（392）、`chat_commands.go`（454）、`chat_rewind.go`（277）、`diff.go`（180）、`render.go`（847，`agent_progress` 分支几行）；新 `chat_undo_worker.go` 及测试。`chat.go`（962 ⚠）、`chat_input.go`（921 ⚠）**不改**。
  - `internal/acpserver/`：`server.go`（621，接线）、`policy.go`（580，接线）；新 `session_state.go`、`worker_ask.go` 及测试。
  - `internal/cli/`：`chat.go`（203）、`acp.go`（138）、`data_gc.go`（337）、`undo.go`（379）；`run.go` 只确认不传开关。
  - `pkg/sugasdk/session.go`（545，一行）；新 `worker_test.go`。
  - i18n：`internal/i18n/catalog/{en,zh}/` 的 `host.ini`、`status.ini`、`cmd.ini`、`model.ini`（新增键，`TestCatalogParity` 守住）。
  - `test/ptye2e/`：新 `chat_worker_test.go`、`fakellm_worker_test.go`；`fakellm_test.go`（862，`switch` 一行）。
  - 文档：
    - `README.md`、`README.zh-CN.md`；
    - `skills/suga-guide/SKILL.md`、`skills/suga-guide/references/{config,tools,chat,gofer}.md`；
    - `docs/usage/gofer-personal-agent.md`；`CHANGELOG.md`「未发布」；
    - 设计文档追加实施记录（T12）。
- 排除：
  - 设计非目标与“后续”：run 里的 worker、自动 worktree 隔离、子 agent 再开子 agent、worker 单独上限、人在 chat 直接给子 agent 发消息、`:rewind` 回退 worker 改动、shell 写入进账本。
  - CLI `suga undo` 不支持 `w:<标签>`（设计只要求 chat 的 `:undo`）。
  - 只读子 agent 除 `task send` 外行为不变。
  - 存储 schema 不改。
  - 发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求将逐项覆盖以下动作。
  - gofer 进度：`gofer plan create` 一个 plan，加 T1–T12 共 15 个 todo，实施中更新状态。
  - 主机建 worktree（gofer exec job）：
    - 集成：`.worktrees/worker`（分支 `feat/worker`，从 main 切出）；
    - 任务：`.worktrees/worker-t<N>`（分支 `feat/worker-t<N>`，从当时的 `feat/worker` 切出）。
  - 提交与合并：本地提交；任务分支合入 `feat/worker`；`feat/worker` 合入本地 main；删除 worktree 与分支。
  - 子 agent（sonnet）调用模型 provider（每个任务一次运行，≤ 5400 s）。
  - 主机 job：
    - gofer workflow `suga-verify`；
    - Windows 验证：在 WP 的 `tmp/suga-z23s/win/` 下 autocrlf clone `feat/worker`，跑 `go test ./...`，再跑 `go test -tags ptye2e -count=1 -timeout 40m ./test/ptye2e/`（与 `suga-verify.yaml:52` 同一命令）。
  - 真实模型验证（联网，产生费用）：
    - chat：command-code `deepseek/deepseek-v4.1-flash`，一个会话，≤ 30 次模型调用；
    - ACP：`scripts/acpprobe/acp_probe.py` 冒烟一次，同一模型，≤ 10 次调用。脚本只读主机真实的 `config.yaml` 与 `.env`，不复制，SUGA_HOME 隔离。
  - 收尾：关 issue suga-z23s；tracker 提交；设计文档追加实施记录（只追加，不改已批准正文）。
- `host_or_non_offline_action=REQUIRED`。下列动作都不推送、不发布：
  - 主机 worktree、合并与清理（gofer exec job）；
  - 子 agent 与真实模型调用 provider（联网，产生费用）；
  - Windows 测试与 ptye2e（主机 job）；
  - acpprobe 读取真实配置（只读）。

## 输入与批准证据

- 设计：`docs/design/2026-12-02-writable-subagent-design.md` Draft 0.6（内容提交 `2d481540`，批准记录 `b60d992a`）。
- 批准原话（2026-12-02）：“批准设计 0.6”。批准请求披露了三点，用户一并批准：
  - 第 2 轮两轴 PASS；
  - 0.5（审批转交）与 0.6（sugasdk 跟随 `AllowWrite`）的修订未复核；
  - 待确认 ②–⑧ 七处细化。
- 设计评审：`docs/review/2026-12-02-writable-subagent/`，两轴两轮，ledger PASS（`cdebce29`）。
- 计划评审第 1 轮：`docs/review/2026-12-02-writable-subagent-plan/`（spec BLOCKED、standards PASS），处理见“第 1 轮处理”。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | worker 的构建 | `subAgents.assemble`（`wiring/subagent.go:170-264`）、`toolRegistry`（:327-345） | 部分 | `assemble` 按类型分流到新 `assembleWorker`，复用 provider、store、Runner 配置段 | OWNER_EXTENSION | 现有只读白名单 `BuildTools(env,false)`、快照器为 nil、审批是快照加非交互 | 一条构建路径，worker 只换工具集、审批包装与 env |
| CAP-02 | 后台任务的消息与审批通道 | `tasks.Spec`、`Reporter`（`tasks.go:90-138`）、`Manager.Get/List/Wait` | 否 | `Reporter` 只出不进、只在 `Run` 内可得；改 `Reporter` 做不到“登记即可投递” | MINIMAL_NEW_MODULE | 任务没有入站通道；`Notify` 同任务新通知替换旧通知（`tasks.go:513-527`）且不唤醒 Wait；登记到回合开始之间的消息无处可放（SR2-11） | 与任务同生命周期，任务结束时 `Mailbox.Close` |
| CAP-03 | 主→子消息 | `Runner.Steer`、`steerInbox`（`steer.go:96-240`）、`RunResult.ReturnedSteers` | 是 | 加预开收件箱与 `SteerChild`，`RunChild` 返回 `Returned` | OWNER_EXTENSION | 回合前 `Steer` 返回 false（N7）；`RunChild` 丢弃退回消息（`subagent.go:106`）；`Steer` 释放 `steerMu` 后才 push（`steer.go:233-238`） | 不改主会话 N7 语义：只有 `RunChild` 预开 |
| CAP-04 | 主会话策略判定 | `approvalPolicy.Decide`（`approval_policy.go:195`）、`targetFor`（:144）、`chatApprover.Decide`（`chat_approver.go:128-278`） | 部分 | 新 `chatApprover.classifyWorker` 在 `a.mu` 内只判定；提问半段抽到 `askAndApply` 供 Decide 与强制 Ask 共用 | OWNER_EXTENSION | 现有判定与提问写在一个函数里，无法“只判定”或“跳过规则强制问” | 抽取是移动不是重写，Decide 行为不变 |
| CAP-05 | 危险命令判定 | `dangerChecker`、`hardDangerChecker`（`danger_guard.go:15-24`） | 是 | worker 判定直接调接口，不经 `dangerGuard` | THIN_ADAPTER | none | 无 |
| CAP-06 | 外部来源会话链与裁决 | `ExternalOrigin.Find/FindIgnoringURLs`（`tools/origin.go:135-147`）、`originJudge.run`（`origin_guard.go:85`） | 是 | wiring 里对会话链逐个 `Find`；裁决沿用 `originJudge` | THIN_ADAPTER | 只按单个会话 id 查 | 不改 `pkg` 的 `ExternalOrigin` |
| CAP-07 | 提问带来源与 diff | `tools.Question`（`asker.go:14-22`）、`diffview.Call`（`runner_events.go:56`）、`Renderer.ApprovalDiff`（`chat/diff.go:142`） | 部分 | `Question` 加 `Source/Workspace/Args`，chat 有来源时按参数算 diff | OWNER_EXTENSION | `ApprovalDiff` 按工具名取渲染器状态（F17） | 无 |
| CAP-08 | ACP 会话级状态 | `sessionState.always`（`server.go:85-97`）、`permissionHook`（`policy.go:121-311`） | 部分 | 新 `session_state.go` 持外部来源实例与最近一次 `Policy/Lookup`，`permissionHook` 实现 `tools.WorkerAsker` | OWNER_EXTENSION | hook 与外部来源每个 prompt 一份（F16） | 会话关闭时随 `sessionState` 释放 |
| CAP-09 | 快照与撤销 | `SessionSnapshots`、`UndoCore`、`snapshotRootStatus`（`undo.go:258-300`）、`collectEligibleCheckpoints`（`snapshot_retention.go:589`） | 部分 | worker 用现有快照器（作用域取 ctx，`snapshots.go:349`）；撤销与淘汰加 worker 判定 | OWNER_EXTENSION | 子会话 meta 没有附加目录；淘汰没有“运行中”概念（SR2-9） | 无新存储格式 |
| CAP-10 | 可暂停计时 | `Config.Now`（`runner.go:134-139`）、`limitHook.past`（`subagent.go:206-217`） | 部分 | 新 `PausableClock`，`Config.Now` 注入其 `Now`，`RunChild` 硬截止改由它驱动 | OWNER_EXTENSION | 硬截止是 `context.WithTimeout`（`subagent.go:101-105`） | 只在 `ChildRequest.Clock` 非 nil 时启用；worker 不设 `DeadlineEnv`（V5） |
| CAP-11 | 运行中判定 | `store.SessionRunning`（`runner.go:907`）、`rewindPreconditions`（`rewind_target.go:196-206`） | 部分 | 进程内 worker 登记表 + 子会话 meta `worker_state`/`worker_started_at` | OWNER_EXTENSION | `SessionRunning` 只覆盖回合内且崩溃后残留；`:undo` 不查任务 | 见 G4 |
| CAP-12 | 端到端假模型 | `fakellm_agent_test.go` 的 `isSubAgent`/`subAgentPlan` | 部分 | 新 `worker` 模式，按系统提示区分主会话与 worker | OWNER_EXTENSION | 现有子 agent 脚本只读 | 测试代码 |
| CAP-13 | 跨入口的 worker 提问与判定契约 | `tools.Asker`、`tools.Approver`、`TurnGate`（`server.go:74-79`） | 否 | `Asker` 只有文字问答，不带调用与来源；`Approver` 不能“只判定” | MINIMAL_NEW_MODULE | wiring 与 acpserver 互不导入（非测试代码），chat 与 ACP 要实现同一契约 | 只含类型与接口；wiring 消费，chat/acpserver/sugasdk 实现 |
| CAP-14 | 跨 worker 的写入保护 | FileGuard（`file_guard.go:12-26`、`:113-131`） | 否 | 改 FileGuard 会改变没用过 worker 的会话（违反 ⑥），而且它按工具集、size+mtime 判断、非原子、可关 | MINIMAL_NEW_MODULE | 跨 worker 静默覆盖（SR2-8） | 进程级单例，按主会话 id 分区，未激活时透传 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NM-01 | CAP-02 | `pkg/agentcore/tasks/deliver.go`（`Mailbox`） | `Reporter`、`Info.Labels`、`Notify` | 没有入站通道 | `Reporter` 只在 `Run` 内可得，做不到登记即可投递 | 登记到回合开始之间的消息无处可放（SR2-11） | `tasks.Manager` 持有，任务结束 `Close` | 与 `tasks.go` 同包的新文件，不另起包 |
| NM-02 | CAP-13 | `pkg/agentcore/tools/worker.go`（`WorkerAsker`、`WorkerPolicy`、`WorkerQuestion`） | `tools.Asker`、`tools.Approver`、`TurnGate` | `Asker` 不带调用与来源；`Approver` 不能只判定 | 在 `Asker`/`Approver` 上加方法会迫使所有现有实现改签名 | chat 与 ACP 要实现同一契约，两包互不导入 | wiring 消费，chat/acpserver/sugasdk 实现 | 契约文件，不含逻辑 |
| NM-03 | CAP-14 | `internal/wiring/write_ledger.go` | FileGuard | FileGuard 语义不同且可关 | 改 FileGuard 会影响没用过 worker 的会话 | 跨 worker 静默覆盖（SR2-8） | 进程级单例，按主会话 id 分区 | wiring 内一个文件 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 单独的 worker 包 | CAP-01 | 删掉后只是 wiring 里的几个文件；worker 与只读子 agent 共用构建、模型选择与 Runner 配置，拆包只会多出接口 |
| 新的 worker 专用审批器层级 | CAP-04 | 设计要求按主会话审批链判定；另起一套会出现两份规则来源 |

## 前置检查与 fail-closed 条件

- workspace baseline（0.2 写作时）：Git root `inhere-tools/suga`，branch `main`，HEAD `0ddf4ae7`（未推送）。`docs/review/2026-12-02-writable-subagent-plan/` 未跟踪（评审报告）。实施开始时重新记录。
- expected symbols（每个任务开工前 `grep` 确认，缺失即停）：
  - native：`AgentTool`、`NewAgentTool`、`SetTasks`、`SetModels`、`AgentRequest`、`AgentReport`、`startAgentTask`、`agentResult`、`agentNotice`、`TaskTool`、`NewTaskTool`、`BuildTools`。
  - tasks：
    - `Spec`、`Reporter`、`reporter`；
    - `Manager.Start/Kill/markSeen/finish/List/Wait`；
    - `Info.Labels`、`Describe`（`format.go:13`）。
  - tools：
    - 审批与提问：`Question`、`Asker`、`Denied`、`ErrDenied`、`ErrCannotAsk`、`ReportApproval`、`AskedAndDenied`；
    - 外部来源：`ExternalOrigin.Find/FindIgnoringURLs/Record/Allow`。
  - personal：
    - 子 agent 与消息：`RunChild`、`ChildRequest`、`ChildResult`、`childProgress`、`Config.Now`、`Runner.Steer`、`openSteerInbox`、`steerInbox.returned`、`RunResult.ReturnedSteers`；
    - 事件与请求：`Runner.RecordEvent`、`agentAttrKeys`、`LatestTypedRequest`；
    - 撤销与淘汰：`UndoCore`、`snapshotRootStatus`、`restoreFile`、`collectSessionCheckpoints`、`collectEligibleCheckpoints`、`rewindPreconditions`；
    - 其他：`DenialLimit`、`Event.Change`。
  - wiring：
    - 子 agent：`subAgents`、`subAgentTools`、`assemble`、`childPolicy`、`subAgentPrompt`、`subAgentEnvironment`；
    - 审批：`chatApprover.Decide/scopeFor/questionFor/askOutsideDir`、`approvalPolicy.targetFor/Decide`；
    - 外部来源：`guardExternalOrigin`、`originGuard.Decide`、`originObserver`、`originJudge`；
    - 其他：`configuredSnapshotter`、`nativeEnvWithSnapshot`、`Options`、`TestToolSchemaBudget`。
  - acpserver：`sessionState`、`permissionHook.Decide/decide`、`TurnGate`、`callTitle`、`toolLocations`、`toolDiff`。
  - chat：`chatAsker.Ask`、`Renderer.ApprovalDiff/ShowDiff`、`parseUndoCommand`、`runUndo`、`runCheckpoints`、`BuildChatTasks`、`runRewind`。
- 执行模型（本计划假定）：
  - 分工：
    - 实施由 sonnet 子 agent 完成，每个任务一个 worktree（主机建），同一波次内的任务并行；
    - 我（协调会话）审查 diff、在主机把任务分支合入 `feat/worker`、开下一波；
    - 最终全量验证、Windows 主机运行、真实模型验证、合并与清理也由我做。
  - worktree：一律经主机 gofer exec job 执行 `git -C inhere-tools/suga worktree add .worktrees/worker-t<N> -b feat/worker-t<N> feat/worker`，保留完整输出，再用 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。
  - 合并：
    - 主机 job 直接跑 `git -C inhere-tools/suga/.worktrees/worker merge --no-ff -F <主机绝对路径> feat/worker-t<N>`，带完整输出；
    - 之后 `merge-base --is-ancestor` 为 0 才删任务 worktree（`worktree remove --force`，单个删除）。
  - 运行环境：
    - 测试用 `TMPDIR=/tmp/sgotmp/worker-t<N>`；
    - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/worker-t<N> GIT_WORK_TREE=.`，不 export，不和测试放在同一条命令里。
  - 提交：
    - 每个任务的提交边界写在任务里；
    - 首个提交不晚于开始后 20 分钟；
    - 推送、发版需用户另行授权。
- 进度：先建 gofer plan，再建 15 个 todo（`--cwd inhere-tools/suga`，依赖按“波次与依赖”）：

  ```text
  gofer plan create --title "suga 可写子 agent worker" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-12-02-writable-subagent-plan.md；issue suga-z23s"
  ```

- 任务书约束（每个任务书都写明）：
  - 改动范围：
    - 只改本任务列出的文件；
    - 不删注释，不压缩或重排无关代码，`git diff --stat` 的删除行要能逐行解释；
    - 关键逻辑加注释。
  - 依赖：不用 `web_fetch`；go.mod/go.sum 允许改，但预期不改；不新增第三方依赖。
  - 分层：
    - `pkg/agentcore` 不依赖 `internal/*`（`layering_test.go` 守住）；
    - 新契约放 `pkg/agentcore/tools`、`tasks`、`native`，接线放 `internal/wiring`；
    - 遵守 G021–G024 与 idevstd 规范。
  - 行数：
    - 单文件不超过 1000 行，新文件同样受限；
    - 标 ⚠ 的文件按任务给的行数预算只加接线；
    - `runner.go`、`chat.go`、`chat_input.go` 不改。
  - 测试写法：
    - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里；
    - 不在 export 了 `GIT_DIR`/`GIT_WORK_TREE` 的 shell 里跑测试；
    - 每条 `-run` 命令都检查输出不含 `no tests to run`。
  - git 操作：
    - 只暂存本任务的文件，提交前核对 `git diff --cached --name-only`；
    - 禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 运行方式：命令用 `--sync`，不起空等的后台任务。
  - 既有测试：
    - 只允许两类改动：为新签名做的机械修改，以及任务里列明的语义适配，逐个写进提交说明；
    - 在既有表格驱动测试里新增用例不受此限。
- 反向验证写法：
  - 临时改动必须能编译；
  - 输出里有对应断言失败，且没有 `[build failed]`；
  - 端到端只跑对应子测试；
  - 恢复后把命令与失败行写进提交说明。
- 设计缺口的处理（实现细节，不改设计语义；改了原文的见偏离表）：
  - G1：设计写的 `AgentOptions.Worker` 在代码里不存在。沿用 `SetTasks/SetModels` 的写法，定义 `AgentTool.SetWorker(on bool)`（T1）。
  - G2：设计没写 worker 的系统提示与环境段，而现有 `subAgentPrompt` 写着“read-only”。worker 用新的 `workerPrompt()`（含标记串 `suga worker sub-agent`，假模型据此识别）与 `workerEnvironment(cwd, writeRoots)`（T5b）。
  - G3：子会话 `Cwd` 已由 Runner 的 `Workspace` 写入（`runner_sessions.go:152`），worker 以 `cwd` 为 Workspace，不必重复记录。运行状态改用 meta 键 `worker_state`，见 V2（T3）。
  - G4：运行判定的来源：
    - 撤销（`:undo w:`、`:undo` 主回合）只看进程内登记表 `personal.WorkerRunning`。worker 只活在派它的 chat/ACP 进程里，这个进程就是执行撤销的进程。
    - 本进程的淘汰也看登记表。
    - 跨进程淘汰（`suga data gc`、`suga undo` 构造的快照库）看 meta：`worker_state=running` 且 `worker_started_at` 距今 ≤ `agents.timeout + 30m` 才算运行中，超过视为崩溃残留。
    - 见 V3（T3、T4）。
  - G5：回合前缓冲。`runner.go` 不能加字段，所以分两段交接：
    - 会话建立前：消息在 `tasks.Mailbox` 里缓冲，容量 8；
    - 会话建立后：`RunChild` 预开收件箱，`Mailbox.Bind` 在 `Mailbox.mu` 内经 `SteerChild` 移交；
    - 回合开始：`openSteerInbox` 在 `steerMu` 内锁住预开收件箱、置 `closed` 并继承 `pending`；
    - `SteerChild` 的查表与 push 都在 `steerMu` 下完成，不会推进已被替换的收件箱（T1、T3、T7b）。
  - G6：同一 worker 并发多个请求时，`Notify` 会替换未取走的旧通知。所以通知文字每次列出该任务全部未处理请求（T7a）。
  - G7：kill 时要求“不唤醒”。`Notify` 会调 `OnNotice` 唤醒 chat，所以加 `QuietNotify`：不调 `OnNotice`，并替换同任务挂着的请求通知。agent 任务是 `NoEndNotice`（`agent.go:330`），`markSeen` 只丢结束通知（`tasks.go:684-697`），不影响运行中通知（T1）。
  - G8：ACP 每个 prompt 一个运行时，账本挂在运行时上会跨 prompt 丢失。所以写入账本是进程级单例，按主会话 id 分区（T8）。
  - G9：worker 的外部来源命中与主会话一样走裁决模型，用户请求取父会话的 `LatestTypedRequest`（D3.2 第 3 条）。裁决模型只在与会话同寿的运行时上可用（chat、sugasdk）；ACP 的裁决模型属于 prompt 运行时、随 prompt 关闭，所以 ACP 下 worker 命中即 Ask（T5b）。
  - G10：`:rewind` 在有后台任务运行时已被拒绝（`rewind_target.go:196-206`），所以对后台 worker 来说，D6 的 `:rewind` 拒绝已经成立。只需补 `:undo` 主回合的拒绝，以及 `:rewind` 后的 worker 检查点提示（T6）。
  - G11：store 没有按父会话列子会话的函数，新增 `(*Store).ListChildSessions`（T4）。
  - G12：worker 检查点标签取法：去掉 `sg_` 后取前 6 位，同一父会话下冲突则逐位延长到唯一；多回合加 `.<序号>`，按回合创建顺序编号（T4）。
  - G13：撤销后通知账本，不经 chat：
    - personal 加进程级观察者 `SetRestoreObserver(func(sessionID string, paths []string))`；
    - `restoreFile` 成功后回调；
    - wiring 的账本注册它，worker 子会话映射到父会话分区（T4、T8）；
    - `chat.go` 不改。
- fail-closed：
  - `go build ./...`、focused 测试或反向验证不符合预期时，停止并记录；
  - 遇到他人改动时停止；
  - ⚠ 文件超出行数预算时停止并报告；
  - 实施中发现新路径或新符号，按计划合同的四类分类；语义变化返回计划 Gate。

### 相对设计的偏离与新增

批准时请用户逐项确认。T12 把本表回写到设计文档的实施记录。

| ID | 类别 | 设计原文 | 本计划 | 理由 |
|---|---|---|---|---|
| V1 | 验证偏离 | “验证”W10：`task deny` 和等待超时（测试把上限调短）在 ptye2e 里都让 worker 收到拒绝；反向验证 W10 为“去掉等待上限” | 等待超时只在 T7a 单测里验证（`taskApprovals.wait` 设为 50ms，反向验证“去掉等待上限”在单测里做）；ptye2e W10 只测 `task deny` 与 3 次拒绝上限，端到端反向验证改为“去掉拒绝上限计数” | 端到端缩短上限需要在生产代码里加测试钩子或配置键，前者无先例，后者是设计没有的新配置 |
| V2 | 原文替换 | D6、架构：子会话 meta 记 `status`，运行状态取 `status=running` | meta 键 `worker_state`（`running`/`ended`）加 `worker_started_at` | `status` 与 `store.Session.Status`（回合内为 `running`）同名，混用会误判 |
| V3 | 原文细化 | D6：撤销与淘汰按 `status=running` 判断 | 撤销只看进程内登记表；跨进程淘汰看 meta，并按 `agents.timeout + 30m` 识别残留 | 崩溃后残留的 meta 不能把撤销永久锁死，跨进程又看不到登记表 |
| V4 | 落点变化 | 架构：`approval_policy.go` 判定接受调用方工作区 | 判定放在 `chat_approver_ask.go` 的 `classifyWorker` 与 `worker_judge.go`；`approval_policy.go` 不改，路径在进入 `targetFor` 前改写成绝对路径 | 判定要在 `chatApprover.mu` 内读会话规则，放在审批器里只需一处加锁 |
| V5 | 新增行为 | D8 未提作业截止 | worker 的 Runner 不设 `DeadlineEnv` | `Config.Now` 同时驱动作业截止提示（`runner.go:526`），而暂停时钟会让剩余时间算错；作业截止由主会话把关 |
| V6 | 范围细化 | D6：`:diff` 中 worker 的写入按来源显示，后台 worker 的写入在它结束时计入 | 前台 worker 的写入按调用参数显示完整 diff 并标来源；后台 worker 结束时只列出改动文件与次数（来自改动清单），不显示 hunk | 后台调用的参数不在 chat 进程里，trace 只存截断的摘要 |
| V7 | 新增公共面 | 架构只列 `deliver.go`、`subagent_worker.go`、`worker_approval.go`、`write_ledger.go`、`session_state.go` | 另增以下几类 | 均为设计语义的展开，见 G1–G13 |
| V8 | 新增约束 | — | `task send` 的 Bind 前缓冲上限 8 条；写入账本的分区在 ACP 进程里保留到进程结束 | 防丢消息；ACP 没有会话关闭钩子通到 wiring |

V7 另增的公共面：

- 新文件：
  - `pkg/agentcore/tools/worker.go`；
  - `native/agent_worker.go`、`task_worker.go`；
  - `personal/child_clock.go`、`subagent_worker.go`、`undo_worker.go`、`store/children.go`；
  - `wiring/runtime_worker.go`、`worker_judge.go`、`chat_approver_ask.go`；
  - `acpserver/worker_ask.go`；
  - `chat/chat_undo_worker.go`。
- 新 API：
  - `tasks.Mailbox`、`QuietNotify`；
  - `Runner.SteerChild`、`ListChildSessions`、`SetRestoreObserver`、`PausableClock`。
- 改动的既有文件：`wiring/manifest.go`、`runtime_methods.go`、`cli/data_gc.go`、`cli/undo.go`。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心）∥ T2 ∥ T3（核心） | pkg 契约；配置键；personal 运行侧。三者文件不相交 |
| W2 | T4 ∥ T5a | personal 撤销与淘汰；chat 审批器抽取与 worker 提问（行为不变的重构加新方法） |
| W3 | T5b（核心）∥ T6 | wiring worker 构建、判定、入口；chat 检查点、撤销、`:tasks`、`:diff` |
| W4 | T7a（核心）∥ T8 | 后台审批转交；写入账本 |
| W5 | T7b ∥ T9 | `task send` 绑定与 kill；ACP 会话级状态 |
| W6 | T10 ∥ T11 | ptye2e W1–W12 与假模型；文档同步面 |
| W7 | T12 | 全量、Windows、真实模型、回写设计、合并与清理（我执行） |

- 依赖：
  - T4 依赖 T3；T5a 依赖 T1；
  - T5b 依赖 T1、T2、T3、T5a；T6 依赖 T1、T4；
  - T7a 依赖 T5b；T8 依赖 T4、T5b；
  - T7b 依赖 T7a；T9 依赖 T7a；
  - T10 依赖 T6、T7b、T8、T9；T11 依赖 T6、T7b、T8、T9（文案以实现为准）。
- 同波次的接触面：
  - W4：
    - T7a 只改 `worker_approval.go`、`runtime_worker.go`（`SetApprovals`），以及 `subagent_worker.go` 中 `workerAsk` 的后台分支；
    - T8 只在 `runtime.go`（≤ +3 行）与 `subagent_worker.go` 的 `assembleWorker` 注册表处各加包装。
  - W5：
    - T7b 改 `subagent.go`、`subagent_worker.go` 的 `OnSession`；
    - T9 不改 wiring，只消费 T5b 定义的 `WorkerOptions` 字段与 T7a 的 `taskApprovals`。
  - 合并冲突由我处理。
- 每个任务为一次子 agent 运行（gofer job `--timeout 5400`），超时前没完成的部分在提交说明里列出，由我决定续派。

## 任务

### T1 pkg 契约：worker 类型、`task` 新动作、任务通道、提问字段

- 文件：
  - native：`agent.go`、新 `agent_worker.go`、`task.go`、新 `task_worker.go`；新测试放 `agent_worker_test.go`、`task_worker_test.go`（`agent_test.go` 已有 367 行，不往里加）。
  - tasks：`tasks.go`（⚠ ≤ +30 行）、`format.go`、新 `deliver.go`、`deliver_test.go`。
  - tools：`asker.go`、新 `worker.go`。
- 动作：
  1. native（逻辑放 `agent_worker.go`，`agent.go` 只加分支）：

     ```go
     const AgentWorker = "worker" // writes files and runs shell (design D1)
     // SetWorker offers type worker (the host decides D1's conditions).
     func (t *AgentTool) SetWorker(on bool)
     // AgentRequest gains:
     //   Cwd     string          // worker only: its workspace root, validated by the host (D10)
     //   Mailbox *tasks.Mailbox  // background runs only: the task's message/approval channel (D4, D9)
     // AgentReport gains (D8; zero for read-only types):
     //   Changes  string   // the change list text
     //   Returned []string // main-agent messages never delivered
     //   FilesChanged, ShellRuns, SteersDelivered, SteersReturned, Denied, Approvals int
     ```

     - `Schema`：worker 开时 enum 加 `worker`，加 `cwd` 参数（说明“worker only”）。`Description` 加 D2 五条提示，独立成段，worker 关时不出现。`ToolMeta` 不变（仍 `ReadOnly: true`）。
     - `Execute`：类型校验加 `worker`；非 worker 带 `cwd` 返回错误；worker 未开时返回 “type worker is not available”。
     - `startAgentTask`：
       - 所有后台子 agent 都建 `tasks.NewMailbox()`，放进 `Spec.Mailbox` 与 `req.Mailbox`；
       - `Run` 闭包开头、`RunAgent` 之前调 `req.Mailbox.Attach(r)`（PS2）；
       - worker 加 `r.Label("agent_type", "worker")`、`r.Label("cwd", req.Cwd)`；
       - 结束时用 `r.Count` 写六个计数（`files_changed`、`shell_runs`、`steers_delivered`、`steers_returned`、`denied`、`approvals`）。
     - 改动清单在四种结束路径都写出（PS16）：
       - 完成：`agentNotice` 附上；
       - 失败或超时（`agent.go:366` 分支）：输出与 `r.Notify` 文字附上；
       - kill（`r.Killed()` 分支）：输出附上，再调 `req.Mailbox.QuietNotify`；
       - 前台的 `agentResult` 也附上，计数写进 metadata（键同上）。
  2. tasks（`deliver.go`）：

     ```go
     const MailboxCapacity = 8 // = personal.steerCapacity: a buffer the inbox can take whole (PS7)
     type DeliverState string
     const (
         DeliverQueuedNotStarted DeliverState = "queued_not_started" // 已排队（尚未开始）
         DeliverQueued           DeliverState = "queued"             // 已排队，下一步送达
     )
     var (
         ErrNotDeliverable = errors.New("task does not take messages")
         ErrTaskEnded      = errors.New("task has ended")
         ErrTaskClosing    = errors.New("task is finishing")
         ErrQueueFull      = errors.New("message queue is full")
         ErrRequestUnknown = errors.New("no such approval request")
     )
     type Mailbox struct { /* mu; r Reporter; deliver func; buf []string; ended bool; reqs map[string]*approvalSlot; seq int */ }
     func NewMailbox() *Mailbox
     // Attach binds the task's reporter (called inside RunFunc before the host runs).
     func (b *Mailbox) Attach(r Reporter)
     // Notify leaves a waking notice and wakes Wait: r.Notify then r.Progress (PS6).
     func (b *Mailbox) Notify(text, progress string)
     // QuietNotify leaves a notice that does not wake the host (kill path, G7).
     func (b *Mailbox) QuietNotify(text string)
     // Deliver: buffered (cap MailboxCapacity) until Bind, then handed to the bound func.
     func (b *Mailbox) Deliver(text string) (DeliverState, error)
     // Bind sets the receiver and hands it the buffer in order, all under b.mu (SR2-11);
     // a message the receiver refuses goes to the returned list (never dropped).
     func (b *Mailbox) Bind(fn func(text string) (DeliverState, error)) (refused []string)
     // Close ends the mailbox: open requests are answered AnswerEnded and their done
     // channels closed; later Deliver/Take return ErrTaskEnded.
     func (b *Mailbox) Close() []string
     type ApprovalRequest struct {
         ID, Tool, Summary string // Summary: path or command, redacted and cut
         Payload           any    // the host's own request
         Created           time.Time
     }
     type ApprovalAnswer struct {
         Outcome string // AnswerAllow, AnswerDeny, AnswerTimeout, AnswerEnded
         By      string // "user", "main_agent", "timeout", "ended"
         Reason  string
     }
     func (b *Mailbox) Request(req ApprovalRequest) (id string, answer <-chan ApprovalAnswer)
     // Take marks a request as being asked (a second Take gets ErrRequestUnknown).
     // done closes when the request is withdrawn or the mailbox closes (PS5);
     // answer delivers once and reports false when it was withdrawn or closed.
     func (b *Mailbox) Take(id string) (req ApprovalRequest, answer func(ApprovalAnswer) bool, done <-chan struct{}, err error)
     // Withdraw removes a request (timeout, worker ctx end); Take then fails and done closes.
     func (b *Mailbox) Withdraw(id, outcome string)
     func (b *Mailbox) Pending() []ApprovalRequest // not yet taken
     func (m *Manager) Mailbox(sessionID, id string) (*Mailbox, error) // ErrUnknownTask, ErrNotDeliverable
     ```

     - `Reporter` 接口加 `QuietNotify(text string)`，由 `reporter` 实现：不调 `OnNotice`，替换同任务挂着的运行中通知（PS22、PS23）。
     - `tasks.go` 接线：
       - `Spec.Mailbox *Mailbox`，`task` 持有它；
       - `finish` 调 `Close`；
       - `snapshot` 把 `len(Pending())` 写进新字段 `Info.Approvals int`。
     - `format.go` 的 `Describe`：`Approvals > 0` 时加 `awaiting approval (N)`。
  3. native `task.go` + `task_worker.go`：enum 加 `send`、`approve`、`deny`；参数加 `message`、`request`、`reason`。

     ```go
     // TaskApprovals answers a worker's approval request (the host implements it;
     // nil makes approve/deny report that no request exists).
     type TaskApprovals interface {
         Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
         Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
     }
     func (t *TaskTool) SetApprovals(a TaskApprovals)
     ```

     - `send`：`m.Mailbox(sid,id)` → `Deliver`，按 D9 的返回值写结果文字。
     - `approve`/`deny`：交给 `TaskApprovals`。
     - 描述补三个动作，写明只作用于本会话的任务。
  4. tools：
     - `Question` 加 `Source string`（`worker: <描述>`，空为主回合）、`Workspace string`、`Args map[string]any`（宿主据此自算 diff）。
     - 新 `worker.go`：

     ```go
     type WorkerSource struct{ TaskID, RequestID, Description, ChildSession, ParentSession string }
     type WorkerVerdict int // WorkerAllow, WorkerRuleDeny, WorkerAsk
     // WorkerQuestion is one worker call put to the person (D3.4 foreground, D4.2 approve).
     // Call.Arguments path values are already absolute, resolved against Cwd (D3.3, PS20).
     type WorkerQuestion struct {
         Call   api.ToolCall
         Tool   api.Tool
         Cwd    string
         Reason string // "ask", "danger", "origin", "outside"
         Detail string // danger reason, origin snippet and judge reason, or outside dir; redacted
         Forced bool   // task approve: ask even when rules or auto would allow
         Source WorkerSource
     }
     type WorkerReply string // WorkerReplyAllow, WorkerReplyAlways, WorkerReplyDeny
     type WorkerAsker interface {
         AskWorker(ctx context.Context, q WorkerQuestion) (WorkerReply, error)
     }
     // WorkerPolicy classifies a worker call against the main session's policy
     // without asking (ACP implements it per session, D5).
     type WorkerPolicy interface {
         DecideWorker(ctx context.Context, call api.ToolCall, tool api.Tool, cwd string) (WorkerVerdict, string)
     }
     ```

- 提交边界：提交 1 为 tasks 与 tools（`deliver.go`、接线、`worker.go`、`Question`）；提交 2 为 native（`agent`/`task` 两个工具）。
- 验证（运行目录：worktree 根，前缀 `TMPDIR=/tmp/sgotmp/worker-t1`）：
  - `go test -race ./pkg/agentcore/tasks/ -run 'TestMailbox|TestQuietNotify|TestDescribeApprovals'`：
    - 缓冲后 Bind 顺序不丢；
    - Bind 与并发 Deliver 交错 100 轮不丢不重；
    - 缓冲第 9 条返回 `ErrQueueFull`；
    - Bind 时接收方拒收的消息进 `refused`；
    - Withdraw 后 Take 失败、`done` 关闭、`answer` 返回 false；
    - Close 后请求得 `AnswerEnded`；Take 两次时第二次报错；
    - `Notify` 让并发的 `Manager.Wait` 以 `WaitUpdated` 返回；
    - `QuietNotify` 不调 `OnNotice`，且替换同任务的旧通知。
  - `go test -race ./pkg/agentcore/tools/native/ -run 'TestAgentWorker|TestTaskWorker'`：
    - `TestAgentWorkerSchema`：开/关时的 enum、`cwd`、描述段落；
    - `TestAgentWorkerArgs`：非 worker 带 cwd 报错、worker 未开时报错；
    - `TestAgentWorkerEndPaths`：用假 `SubAgents` 分别走完成、失败、`max_duration` 超时、kill，输出与通知都含改动清单，计数进任务 `Counters`、前台进 metadata；
    - `TestTaskWorkerSend`：未绑定、已绑定、已结束、队满、不可投递；
    - `TestTaskWorkerApproveDeny`：nil 实现、参数转交。
  - 回归：`go test -race ./pkg/agentcore/tools/native/ -run 'TestAgent|TestTask'` 不改即过。
  - 反向验证：
    - `Bind` 不在锁内移交：交错用例失败；
    - `QuietNotify` 调了 `OnNotice`：`TestQuietNotify` 失败；
    - `Mailbox.Notify` 不调 `Progress`：Wait 用例失败。
  - 波次末：`go test -race ./pkg/...`、`go vet ./pkg/...`。
- 完成标准：
  - 测试与反向验证符合预期；
  - `tasks.go` 增量 ≤ 30 行，且不超过 1000 行；
  - `layering_test.go` 通过。
- 依赖：无。

### T2 配置键 `agents.worker`

- 文件：
  - `internal/config/`：`agents.go`、`agents_test.go`、`settings_registry.go`（⚠ 一行）、`settings_registry_readers.go`、`settings_registry_desc.go`、`settings_protected_test.go`；
  - `schema/config.schema.json`（`make schema` 再生成）；
  - 新 `internal/cli/config_worker_test.go`。
- 动作：
  - `AgentSettings` 加 `Worker bool`，`DefaultAgentSettings.Worker = true`；
  - `ReadAgentSettings` 读 `agents.worker`，非 bool 报错（写法同 `agents.enabled`）；
  - 注册 `{Pattern: "agents.worker", Type: ConfigTypeBool, Writable: true, Reader: "agents", Protected: true}`；
  - 读取器与说明各加分支；受保护分类表加一行；
  - 运行 `make schema`。
- 提交边界：一个提交。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t2`）：
  - `go test -race ./internal/config/ -run 'AgentSettings|Protected|Registry|TestConfigSchemaUpToDate|TestConfigJSONSchema' -v`：默认 true、`false` 生效、非法值报错、受保护、schema 最新。
  - `go test -race ./internal/cli/ -run TestConfigSetAgentsWorker -v`：经 `app.Run` 分发 `config set agents.worker false`，在会话外成功。
  - 反向验证：
    - 去掉 `Protected`：受保护测试失败；
    - 不跑 `make schema`：`TestConfigSchemaUpToDate` 失败。
- 完成标准：测试与反向验证符合预期。
- 依赖：无。

### T3 personal 运行侧：子会话 meta、退回消息、交接锁、可暂停时钟、trace 键

- 文件：
  - `internal/personal/`：`subagent.go`、`steer.go`、`observe.go`（`agentAttrKeys` 一行）；
  - 新 `child_clock.go`、`subagent_worker.go`；
  - 测试新 `subagent_worker_test.go`、`child_clock_test.go`、`steer_child_test.go`（`steer_test.go` 已 803 行，不往里加）。
  - `runner.go` 不改。
- 动作：
  1. `child_clock.go`：

     ```go
     // PausableClock is a worker's run clock: time spent waiting for approval does
     // not count against agents.timeout (design D4.5, D8, SR2-10).
     type PausableClock struct{ /* mu, base func() time.Time, paused time.Duration, since time.Time, depth int, wake chan */ }
     func NewPausableClock(base func() time.Time) *PausableClock
     func (c *PausableClock) Now() time.Time        // base minus paused time; frozen while paused
     func (c *PausableClock) Pause() (resume func()) // nestable (parallel asks); resume is idempotent
     // Deadline cancels the returned ctx once Now() passes start+d.
     func (c *PausableClock) Deadline(parent context.Context, d time.Duration) (context.Context, context.CancelFunc)
     ```

  2. `ChildRequest` 与 `ChildResult` 的新字段：
     - `ChildRequest` 加 `Clock *PausableClock`、`Cwd string`、`WriteRoots []string`、`OnSession func(sessionID string)`；
     - `ChildResult` 加 `Returned []Steer`。
  3. `RunChild` 的改动：
     - worker 类型（`Type == "worker"`）：
       - meta 加 `write_roots`、`worker_state=running`、`worker_started_at`（RFC3339），并 `registerWorker(sess.ID, req.ParentSession)`；
       - `defer` 里不论哪条结束路径都写 `worker_state=ended`（用 `context.WithoutCancel`）并注销登记。
     - 建会话后先 `child.preOpenSteerInbox(sess.ID)`，再调 `req.OnSession(sess.ID)`。
     - 硬截止：`req.Clock != nil` 时用 `req.Clock.Deadline(runCtx, req.Timeout+childHardGrace)`，否则保持 `context.WithTimeout`。
     - `out.Returned = res.ReturnedSteers`。
     - `childProgress`：`req.Cwd != ""` 时为写工具的 `agent_progress` 事件设 `Change = diffview.Call(req.Cwd, name, args)`，供 chat 的 `:diff`（V6）。
  4. `steer.go`（PS4、PS24）：

     ```go
     // preOpenSteerInbox opens an inbox before the child's turn exists (RunChild only).
     func (r *Runner) preOpenSteerInbox(sessionID string)
     // SteerChild pushes msg under steerMu (lookup and push in one critical section);
     // preStart reports the inbox was the pre-opened one (queued, not started).
     func (r *Runner) SteerChild(sessionID string, msg Steer) (preStart bool, err error)
     ```

     - `steerInbox` 加 `preStart bool`。
     - `openSteerInbox` 在 `steerMu` 内：若旧收件箱是 `preStart`，就锁 `old.mu`、置 `closed`、移走 `pending` 并入新收件箱。
     - 锁序固定为 `steerMu` → `in.mu`。
     - `Steer`（主会话用）行为不变，N7 保持。
     - `SteerChild` 的返回：收件箱已关闭时返回 `ErrSteerClosing`（新），没有收件箱时返回 `ErrSteerNoInbox`（新）。
  5. `subagent_worker.go`：
     - 进程内登记表：`func WorkerRunning(childID string) bool`、`func RunningWorkers(parentID string) []string`；
     - meta 键常量：`MetaWriteRoots = "write_roots"`、`MetaWorkerState = "worker_state"`、`MetaWorkerStartedAt = "worker_started_at"`。
  6. `observe.go`：`agentAttrKeys` 加 `files_changed`、`shell_runs`、`steers_delivered`、`steers_returned`、`denied`、`approvals`、`cwd`（PS1，前台计数进工具事件 attrs）。
- 提交边界：提交 1 为时钟、登记表与 `RunChild`；提交 2 为 `steer.go` 交接与 `observe.go`。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t3`）：
  - `go test -race ./internal/personal/ -run 'TestRunChild|TestPausableClock|TestSteerChild|TestPreOpenSteer|TestWorkerRegistry|TestAgentAttrs' -v`：
    - `TestRunChildReturnedSteers`：未送达的消息进 `Returned`；
    - `TestPreOpenSteerInbox`：回合前 `SteerChild` 被接受，并在第一次请求送达；主会话没有回合时 `Steer` 仍返回 false；
    - `TestSteerChildHandoffRace`：100 轮 `SteerChild` 与 `openSteerInbox` 交错，每条 accepted 的消息要么在第一次请求送达，要么在 `Returned` 里；
    - `TestPausableClock`：暂停期间 `Now` 不走；嵌套暂停；暂停时 `Deadline` 不触发，恢复后按剩余时间触发；
    - `TestRunChildWorkerMeta`：`write_roots`、`worker_state` 从 running 到 ended，出错与取消路径也写 ended；
    - `TestRunChildClockDeadline`：假时钟驱动硬截止；
    - `TestAgentAttrs`：新键进工具事件。
  - 回归：`go test -race ./internal/personal/ -run 'TestSteer|TestSubAgent|TestRunChild'` 中既有用例不改即过。
  - 反向验证：
    - `openSteerInbox` 不锁旧收件箱：交错用例失败；
    - `defer` 不写 ended：取消路径用例失败。
  - 波次末：`go test -race ./internal/personal/`。
- 完成标准：测试与反向验证符合预期；`runner.go` 未改。
- 依赖：无。

### T4 personal 撤销与淘汰：worker 检查点、根目录复核、运行判定、撤销观察者

- 文件：
  - `internal/personal/`：`undo.go`（接线）、`undo_restore.go`（观察者回调一行）、新 `undo_worker.go`、`snapshots.go`（一个字段）、`snapshot_retention.go`、新 `store/children.go`；
  - 测试：新 `undo_worker_test.go`、`snapshot_retention_worker_test.go`、`store/children_test.go`；
  - `internal/wiring/snapshots.go`（`ensureStore` 设运行判定）；
  - `internal/cli/data_gc.go`、`internal/cli/undo.go`（设跨进程运行判定）。
- 动作：
  1. `store/children.go`：`func (s *Store) ListChildSessions(ctx context.Context, parentID string) ([]Session, error)`，条件 `json_extract(meta_json,'$.parent_session_id') = ?`，写法同 `events.go:45`。
  2. `undo_worker.go`：

     ```go
     // WorkerCheckpoint is one turn of a worker child session (design D6).
     type WorkerCheckpoint struct {
         Label   string // w:<6+ chars of the id without sg_>[.<turn seq>] (G12)
         ChildID string
         Running bool   // WorkerRunning(ChildID): the in-process registry (G4)
         Checkpoint
     }
     var ErrWorkerRunning = errors.New("worker is still running")
     func (u *UndoCore) WorkerCheckpoints(ctx context.Context, parentID string) ([]WorkerCheckpoint, error)
     func (u *UndoCore) UndoWorker(ctx context.Context, parentID, label string, force bool) (UndoResult, error)
     // workerRootTrusted: root is in the child's write_roots and, now, inside the
     // parent's cwd or one of its writable added directories (SR2-9, PS9).
     func workerRootTrusted(parent, child store.Session, root string) bool
     // workerLabels assigns stable labels; ids keep their label as others are pruned.
     func workerLabels(children []store.Session) map[string]string
     // SetRestoreObserver registers the process-wide callback told of every restored
     // file (sessionID, absolute paths); nil clears it (G13).
     func SetRestoreObserver(fn func(sessionID string, paths []string))
     ```

     - `WorkerCheckpoints` 只取 `agent_type=worker` 的子会话。
     - `UndoWorker`：运行中返回 `ErrWorkerRunning`；其余沿用 `Undo` 的冲突检查与 force；用子会话 id 走 `withSession`。
     - `annotateRoots`：子会话是 worker 时，**所有**根（含子会话 `Cwd`）都只经 `workerRootTrusted` 判定（PS9）。
     - `restoreFile` 成功后调用观察者。
  3. 淘汰：
     - `SessionSnapshots` 加字段 `running func(sessionID string) bool`；
     - `snapshot_retention.go` 加 `func (s *SessionSnapshots) SetRunningCheck(fn func(string) bool)`；
     - `cleanupSessionLocked` 与 `collectEligibleCheckpoints` 都跳过 `running(sessionID)` 为真的会话。
  4. 运行判定接线（G4、V3）：
     - wiring：设为 `personal.WorkerRunning`；
     - `data_gc.go`、`cli/undo.go`：设为 `personal.MetaWorkerRunning(repo, agentsTimeout)`。它读 meta，只有 `worker_state=running` 且 `worker_started_at` 距今 ≤ `agents.timeout + 30m` 时才返回 true。这个函数放在 `undo_worker.go`。
- 提交边界：提交 1 为 store 与 `undo_worker.go` 撤销部分；提交 2 为淘汰与 cli/wiring 接线。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t4`）：
  - `go test -race ./internal/personal/... -run 'TestWorkerCheckpoints|TestUndoWorker|TestWorkerRootTrusted|TestWorkerLabels|TestRetentionSkipsRunning|TestMetaWorkerRunning|TestRestoreObserver|TestListChildSessions' -v`：
    - 标签稳定：淘汰一个后其余标签不变；前缀冲突时延长；
    - 运行中拒绝；
    - `:rw` 附加目录的写入可撤销；附加目录被移除后不可撤销；
    - `cwd` 位于已移除的附加目录时不可撤销（PS9）；
    - 两种淘汰都跳过运行中的子会话；
    - meta 运行中但超过 `timeout+30m` 视为残留；
    - 只列 worker 类型；
    - 观察者收到恢复的路径。
  - 回归：
    - `go test -race ./internal/wiring/ -run 'TestSnapshot|TestNativeEnvSnapshot' -v`；
    - `go test -race ./internal/cli/ -run 'TestGC|TestUndo' -v`；
    - 都不改即过，且输出不含 `no tests to run`。
  - 反向验证：
    - 去掉 `workerRootTrusted` 对 `Cwd` 的复核：PS9 用例失败；
    - `collectEligibleCheckpoints` 不查运行判定：全局配额用例失败；
    - 去掉 `write_roots` 判定：附加目录用例失败（设计反向验证 W7 的单测侧）。
  - 波次末：`go test -race ./internal/personal/... ./internal/cli/ ./internal/wiring/`。
- 完成标准：测试与反向验证符合预期；`undo.go`、`undo_restore.go`、`snapshots.go`、`snapshot_retention.go` 的增量只是接线。
- 依赖：T3。

### T5a chat 审批器：提问半段抽取、worker 判定与当场提问

- 文件：
  - `internal/wiring/chat_approver.go`（提问半段移出）、新 `chat_approver_ask.go`、新 `chat_approver_worker_test.go`；
  - `internal/chat/ask.go`；
  - i18n `host.ini`（`[worker: …]` 前缀、目录外询问的来源行）。
- 动作：
  1. 移动：把 `Decide` 里 `originConfirmed` 之后的提问、解析、写会话规则、持久化追问（`chat_approver.go:190-278`）原样移为

     ```go
     func (a *chatApprover) askAndApply(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, scope approvalScope, q tools.Question) error
     ```

     `Decide` 改为调用它，行为不变。
  2. 新方法：

     ```go
     // classifyWorker decides a worker call under a.mu without asking (D3.1, V4):
     // args already absolute; ClampAllow runs for the main workspace and for cwd.
     func (a *chatApprover) classifyWorker(call agentcore.ToolCall, tool agentcore.Tool, cwd string) (tools.WorkerVerdict, string)
     // askWorkerInPlace is chat's tools.WorkerAsker: Forced skips rules and auto;
     // danger asks for "yes" like dangerGuard.confirm; origin asks like
     // originGuard.confirm (allow-always remembers the snippet); outside asks like
     // askOutsideDir and adds the directory to the main session (⑦); otherwise
     // askAndApply with Question{Source, Workspace: cwd, Args}.
     func (a *chatApprover) askWorkerInPlace(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)
     ```

     - 会话规则按绝对路径记录：`scopeFor` 拿到的就是绝对路径。
     - Ctrl-C（`errAskCancelled`，包着 `context.Canceled`）映射为 `WorkerReplyDeny`，主回合不中止（SR2-12）。
  3. `internal/chat/ask.go`：`q.Source != ""` 时，diff 用 `diffview.Call(q.Workspace, q.Tool, q.Args)`，提示前缀为 `[worker: <描述>]`。
- 提交边界：提交 1 只做移动（既有测试不改即过）；提交 2 加新方法、chat 侧改动与测试。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t5a`）：
  - `go test -race ./internal/wiring/ -run 'TestChatApprover|TestClassifyWorker|TestAskWorkerInPlace' -v`：
    - 既有用例不改即过；
    - `TestClassifyWorker`：ask 模式写调用为 Ask，auto 为 Allow，会话规则 deny 为 RuleDeny，`cwd` 下的 `.git` 不放行；
    - `TestAskWorkerInPlace`：Forced 在 auto 下仍问；always 写主会话规则（绝对路径）；danger 要求 yes；outside 批准后目录加进主会话；Ctrl-C 映射为 deny。
  - `go test -race ./internal/chat/ -run TestChatAsker -v`：有来源时 diff 来自参数而不是渲染器状态。
  - 反向验证：
    - `Forced` 不跳过 auto：Forced 用例失败（设计反向验证 W3 的单测侧）；
    - outside 批准不加主会话目录：⑦ 用例失败。
  - 波次末：`go test -race ./internal/wiring/ ./internal/chat/`、`go test ./internal/i18n/ -run TestCatalogParity`。
- 完成标准：
  - 测试与反向验证符合预期；
  - 提交 1 的 diff 只有移动与调用替换；
  - `chat_approver.go` 行数下降。
- 依赖：T1。

### T5b wiring：worker 构建、判定、前台 Ask、入口开关、sugasdk

- 文件：
  - `internal/wiring/`：
    - 新文件：`runtime_worker.go`、`subagent_worker.go`、`worker_judge.go`，测试 `subagent_worker_test.go`、`worker_judge_test.go`；
    - 修改：`subagent.go`（`assemble` 分流、`toolRegistry` 接受 worker、注释补适用范围）、`origin_guard.go`（派活特判）、`runtime.go`（⚠ ≤ +7 行）、`manifest.go`（一行 `SetWorker`）、`tool_schema_budget_test.go`。
  - `internal/cli/`：`chat.go`（`Worker: true`）、`acp.go`（`Worker: !readOnly`）。
  - `pkg/sugasdk/`：`session.go`（`Worker: opts.AllowWrite`）、新 `worker_test.go`。
  - i18n：`model.ini`（worker 提示与环境段）。
- 动作：
  1. `runtime_worker.go`（PS13）：

     ```go
     // WorkerOptions are the entry's worker settings (design D1, D5).
     type WorkerOptions struct {
         Enabled bool                  // the entry offers worker (chat, ACP, sugasdk with AllowWrite)
         Origin  *tools.ExternalOrigin // session-level origin set (ACP); nil = the runtime's own
         Policy  tools.WorkerPolicy    // ACP: the session's policy view
         Asker   tools.WorkerAsker     // ACP: the prompt's gate
     }
     // wireWorker sets the agent tool's worker switch and fills sa's worker host.
     func wireWorker(opts Options, sa *subAgents, agentTool *native.AgentTool, taskTool *native.TaskTool,
         chat *chatApprover, origin *tools.ExternalOrigin, judge *originJudge, allowWrite bool, settings appconfig.AgentSettings)
     ```

     `runtime.go` 只加以下几处，`wc -l runtime.go` ≤ 985：
     - `Options` 一个字段 `Worker WorkerOptions`（含注释 2 行）；
     - `origin` 改为优先取 `opts.Worker.Origin`（同行改写）；
     - `&subAgents{...}` 字面量提成变量（同行数）；
     - 一行 `wireWorker(...)`；
     - `taskTool` 提成变量（+1）。
  2. `subagent_worker.go`：

     ```go
     var workerTools = []string{"file_read", "file_list", "file_grep", "file_find", "file_symbols", "file_refs",
         "file_write", "file_edit", "file_remove", "shell_exec"} // explore whitelist + writes (D1, ④)
     // workerHost is what a worker needs from the main runtime, captured at Open.
     type workerHost struct {
         chat     *chatApprover
         policy   tools.WorkerPolicy
         asker    tools.WorkerAsker
         fallback tools.Approver        // sugasdk: the host's Approver (nil = deny every Ask)
         origin   *tools.ExternalOrigin // shared with the parent (D3.2)
         judge    *originJudge          // chat, sugasdk; nil in ACP (G9)
         typed    func(ctx context.Context, sessionID string) string // parent LatestTypedRequest
         tasks    *tasks.Manager
     }
     // resolveWorkerCwd validates D10: Abs, EvalSymlinks, existing dir, inside the
     // workspace or a writable added dir (real paths, case-insensitive on Windows).
     func resolveWorkerCwd(workspace string, dirs *native.AddDirs, cwd string) (string, error)
     func (s *subAgents) assembleWorker(req native.AgentRequest, cwd string, clock *personal.PausableClock, ch *workerChanges) (*personal.Runner, childModel, func(), error)
     // workerChanges is the change list and counters (D8): files and counts, shell
     // runs (redacted and cut like the trace), steers, approvals, denials.
     type workerChanges struct{ /* mu, files map[string]int, shell []string, steersIn, steersBack, approvals, denied */ }
     func (c *workerChanges) Text() string
     func (c *workerChanges) Fill(rep *native.AgentReport)
     ```

     - `RunAgent` 对 `worker` 的处理：
       - 校验 `cwd`（空则取主会话工作区）；
       - `WriteRoots` = `cwd` 加可写附加目录；
       - 建 `PausableClock(time.Now)`，传给 `Config.Now` 与 `ChildRequest.Clock`；
       - `ChildRequest.Cwd = cwd`；
       - 结束时 `ch.Fill(&rep)`，`rep.Returned` 取 `res.Returned` 的文字。
     - worker 的 Runner：
       - `Workspace: cwd`；`env = nativeEnvWithSnapshot(cwd, s.addDirs, s.snapshotter, s.readDeny)`；
       - 工具取 `BuildTools(env, true)` 后按 `workerTools` 过滤；
       - `PromptBuilder: staticPrompt(workerPrompt())`，`EnvironmentSource: workerEnvironment(cwd, roots)`（G2）；
       - **不设** `DeadlineEnv`（V5）；
       - `originObserver` 记进共享 `origin`；
       - 不用 `forkDenyTools`，改用 `workerDenyTools`（见下）。
  3. `worker_judge.go`：

     ```go
     // workerApprover decides a worker's calls with the main session's policy (D3).
     type workerApprover struct {
         host    workerHost
         parent  string
         cwd     string
         source  tools.WorkerSource
         clock   *personal.PausableClock
         changes *workerChanges
         background bool
         forward func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error) // T7a; nil = deny
     }
     func (w *workerApprover) Decide(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool) error
     // absArgs rewrites the call's path arguments against cwd (D3.3, PS20).
     func absArgs(call agentcore.ToolCall, cwd string) agentcore.ToolCall
     // workerRefusal is a refusal that must not count against the denial limit;
     // workerDenyTools turns it into an error result (like forkDenyTools).
     ```

     - 判定顺序：
       1. `absArgs`；
       2. 白名单内只读工具放行；
       3. 目录外（路径不在 `cwd`、主工作区与附加目录之内）：Ask，reason `outside`（PS15）；
       4. 硬危险删除：规则拒绝；
       5. 非硬危险：Ask，reason `danger`；
       6. 外部来源：按会话链 `[api.SessionIDFrom(ctx), parent]` 逐个 `Find`/`FindIgnoringURLs`；
       7. 策略判定。
     - 外部来源命中且不是 Remembered 时（G9、PS17）：
       - `host.judge != nil`：用 `originjudge.Input{UserRequest: host.typed(ctx, parent), ...}` 判定；allow 继续往下，deny 为规则拒绝，ask 或出错为 Ask（reason `origin`，Detail 含裁决理由）；
       - `host.judge == nil`（ACP）：直接 Ask。
     - 策略判定：
       - chat：`chatApprover.classifyWorker`；
       - ACP：`host.policy.DecideWorker`；
       - sugasdk：没有策略对象，Ask 交给 `host.fallback.Decide`（Approver 为 nil 时一律拒绝）。
     - Ask 的处理：
       - 先 `resume := clock.Pause()`；
       - 前台：chat 调 `chat.askWorkerInPlace`，ACP 调 `host.asker.AskWorker`，sugasdk 调 `fallback.Decide`；
       - 后台：调 `forward`，本任务为 nil，返回 `tools.Denied`（T7a 接上）。
     - 回答的处理：allow/always 放行；deny 返回 `tools.Denied`，计入 worker 的拒绝上限（F18）。
     - 规则拒绝、白名单拒绝、非交互入口的外部来源拒绝返回 `workerRefusal`。
     - `changes` 记录拒绝与 Ask 结果。
  4. 写入与 shell 计数：worker 注册表外包一层 `changesRegistry`，执行成功的写工具计 `files[path]++`，`shell_exec` 记命令（`redact.Secrets` 后截断）。
  5. `origin_guard.go`：在 `meta.ReadOnly || meta.AgentState` 早退之前，特判 `agent{type: worker}` 的 `prompt` 与 `task{action: send}` 的 `message`，按执行类查一次（chat 问，其他入口拒绝，D3.2）。
  6. `TestToolSchemaBudget`：加子测 `with_tasks_and_worker`（`Options{AllowWrite: true, Tasks: m, Worker: WorkerOptions{Enabled: true}}`），按文件注释的流程重测 `agent`、`task` 上限并更新 `toolSchemaBudget`（PS27）。
- 提交边界：提交 1 为构建、工具集、`cwd`、提示、入口开关、sugasdk；提交 2 为 `worker_judge.go`、派活特判、计数与 schema 预算。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t5b`）：
  - `go test -race ./internal/wiring/ -run 'TestWorker|TestResolveWorkerCwd|TestOriginGuard|TestSubAgent|TestToolSchemaBudget' -v`：
    - `TestWorkerTools`：含四个写/执行工具，不含 `web_fetch/web_search/agent/task`；
    - `TestWorkerJudgePolicy`：主会话策略三分；
    - `TestWorkerJudgeDenialClass`：人拒绝、Ctrl-C 为 `ErrDenied`；规则拒绝不是 `ErrDenied`；
    - `TestWorkerOriginChain`：父会话读到的外部文字出现在 worker 命令里时，经裁决替身判 ask 后为 Ask；裁决收到的用户请求是父会话的 `LatestTypedRequest`；judge 为 nil 时直接 Ask；
    - `TestWorkerDispatchOrigin`：派活 prompt 与 `task send` message 命中时，chat 问、非 chat 拒绝；
    - `TestWorkerCallerWorkspace`：规则目标、问题路径、会话规则都是绝对路径，`WorkerQuestion.Call.Arguments` 已是绝对路径；
    - `TestWorkerOutside`：前台目录外为 Ask，reason `outside`；
    - `TestWorkerDanger`：非硬危险为 Ask，硬危险为普通错误结果；
    - `TestResolveWorkerCwd`：工作区外、符号链接逃逸、`..`、不存在、只读附加目录，Windows 下大小写（`runtime.GOOS` 分支）；
    - `TestWorkerEntrySwitch`：run、`--read-only`、`agents.worker: false` 没有 worker，chat/ACP 有；
    - `TestWorkerClockPausedDuringAsk`；
    - `TestWorkerNoDeadlineEnv`：V5；
    - `TestWorkerChangesCounts`：计数与文本；
    - `TestToolSchemaBudget/with_tasks_and_worker`。
  - `go test -race ./pkg/sugasdk/ -run TestWorker -v`：
    - `AllowWrite` 为 false 时没有 worker；
    - 为 true 时有 worker、没有 `background`，worker 的 Ask 交给宿主 `Approver`；
    - `Approver` 为 nil 时 Ask 被拒。
  - 反向验证：
    - worker 改回 `newPolicyApprover` 快照：`TestWorkerJudgePolicy` 失败（设计反向验证 W1 的单测侧）；
    - 去掉会话链里的父会话：`TestWorkerOriginChain` 失败（W8）；
    - 去掉 worker 判定里的危险判定：`TestWorkerDanger` 失败（W9）；
    - 去掉 `EvalSymlinks`：符号链接逃逸用例失败（设计反向验证“`cwd` 校验”）；
    - `SetWorker` 不看入口：`TestWorkerEntrySwitch` 失败（W12）。
  - 波次末：`go test -race ./internal/wiring/ ./internal/cli/ ./pkg/sugasdk/ ./internal/chat/`。
- 完成标准：测试与反向验证符合预期；`wc -l internal/wiring/runtime.go` ≤ 985。
- 依赖：T1、T2、T3、T5a。

### T6 chat：`:checkpoints`/`:undo w:<标签>`、运行中拒绝、`:tasks`、`:diff` 来源

- 文件：
  - `internal/chat/`：`chat_undo.go`（解析与分发接线）、新 `chat_undo_worker.go`、`chat_commands.go`（`BuildChatTasks`）、`chat_rewind.go`、`diff.go`、`render.go`（`agent_progress` 分支几行）；
  - 测试：新 `chat_undo_worker_test.go`；
  - i18n：`status.ini`、`cmd.ini`。
- 动作：
  - `:undo`：
    - `parseUndoCommand` 接受 `w:<标签>[.<序号>]`，按 T4 的 G12 取法；`undoCommand` 加 `worker string`；
    - `runUndo` 对 worker 目标调 `UndoCore.UndoWorker`，遇 `ErrWorkerRunning` 显示“worker 仍在运行，先等待或 :tasks -k”；
    - 撤销主回合前：`personal.RunningWorkers(s.sessionID)` 非空就拒绝（D6、⑤、G4）。
  - `:checkpoints`：合并 `WorkerCheckpoints` 与主会话的行，按时间排序；worker 行显示 `w:<标签>`、描述、运行状态。
  - `:rewind`：成功后列出回退点之后的 worker 检查点，提示用 `:undo w:<标签>`（G10）。
  - `:tasks`：`BuildChatTasks` 在 `Approvals > 0` 时显示“等待审批（N）”。
  - `:diff`（V6）：
    - 前台：渲染器在 `agent_progress` 事件带 `Change` 时记入 `r.changes`，来源标签取 `event.Agent`，显示为 `[worker: <描述>]`；
    - 后台：任务结束时，从任务 `Labels["agent_type"]=="worker"` 与改动清单的文件列表加一条只列文件的来源条目。
- 提交边界：提交 1 为 `:undo` 与 `:checkpoints`；提交 2 为 `:rewind`、`:tasks`、`:diff`。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t6`）：
  - `go test -race ./internal/chat/ -run 'TestUndo|TestCheckpoints|TestChatTasks|TestRewind|TestParseUndo|TestDiff' -v`：
    - 解析 `w:3k9m2q`、`w:3k9m2q.2` 与非法串；
    - 有运行 worker 时 `:undo` 被拒；
    - 合并列表排序；
    - `:tasks` 显示等待审批；
    - `:diff` 前台带来源、后台只列文件。
  - `go test -race ./internal/i18n/ -run TestCatalogParity`。
  - 反向验证：去掉主回合 `:undo` 的运行检查，对应用例失败（设计 ⑤）。
- 完成标准：测试与反向验证符合预期；`chat.go`、`chat_input.go` 未改；`render.go` ≤ 1000 行。
- 依赖：T1、T4。

### T7a 后台审批转交：请求、`task approve`/`deny`、等待上限、事件

- 文件：
  - `internal/wiring/`：新 `worker_approval.go`、`worker_approval_test.go`；`runtime_worker.go`（`taskTool.SetApprovals`）；`subagent_worker.go`（`forward` 接线）；
  - i18n：`model.ini`（请求通知、结果文字）；
  - `runtime.go` 不改。
- 动作：

  ```go
  const workerApprovalWait = 30 * time.Minute // D4.5, user decision
  // workerRequest is the payload of a background worker's Ask (D4.1).
  type workerRequest struct {
      Question tools.WorkerQuestion
      Diff     string
  }
  // forwardAsk files the request, notifies the main session (waking task wait),
  // pauses the worker's clock and waits for an answer, the cap, or ctx end;
  // every exit except an answer withdraws the request (PS5).
  func forwardAsk(ctx context.Context, mb *tasks.Mailbox, rec workerEvents, clock *personal.PausableClock, q tools.WorkerQuestion, wait time.Duration) (tools.WorkerReply, error)
  // taskApprovals implements native.TaskApprovals for one runtime.
  type taskApprovals struct {
      tasks *tasks.Manager
      ask   tools.WorkerAsker // chat: askWorkerInPlace; ACP: the prompt's gate
      wait  time.Duration     // workerApprovalWait in production; tests construct short values
  }
  func (a *taskApprovals) Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
  func (a *taskApprovals) Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
  // workerEvents records approval_request / approval_answer events in the child
  // session (Runner.RecordEvent) with attrs parent_session_id, request_id, tool, outcome, by.
  type workerEvents interface{ Record(name string, attrs map[string]any) }
  ```

  - 请求：
    - `mb.Request` 登记；
    - `mb.Notify(text, "awaiting approval (N)")`：文字列出该任务全部未处理请求（G6），格式为“worker「<描述>」请求审批（<id>）：<工具> <路径或命令摘要>”，并提示用 `task approve` / `task deny`；
    - chat 空闲时经 `OnNotice` 唤醒；`task wait` 以 `WaitUpdated` 返回（PS6）。
  - `Approve`：
    - `Take` 取出请求后，用 `done` 派生 ctx，调 `ask.AskWorker(ctx, q{Forced: true})`；
    - 显示内容只来自存好的请求；
    - 回答 allow/always 时送回 `AnswerAllow`，always 与目录外批准作用于主会话（⑦）；
    - 回答 deny 或 Ctrl-C 时送回 `AnswerDeny`；
    - `answer` 返回 false 或 `done` 先关闭时，结果写“worker 已结束”，回答丢弃（D4.6）；
    - 返回给主 agent 的文字写明人的回答。
  - `Deny`：直接 `AnswerDeny`，`By: "main_agent"`，`reason` 转给 worker。
  - 等待：
    - `select` 于 answer、`time.After(wait)`、`ctx.Done()`；
    - 超时时 `Withdraw(AnswerTimeout)`，worker 收到“等待审批超时”；
    - 请求被 `Take` 后计时停在“正在问人”，上限只对没人处理的请求计；
    - 等待期间 `clock.Pause()`；
    - 超时与 deny 都返回 `tools.Denied`，计入 worker 的拒绝上限。
  - 事件与计数：请求与回答各记一条事件（PS1）；`changes.approvals++`。
- 提交边界：提交 1 为 `forwardAsk`、`Approve`/`Deny` 与单测；提交 2 为事件、计数与 runtime 接线。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t7a`）：
  - `go test -race ./internal/wiring/ -run 'TestWorkerApproval|TestTaskApprovals|TestForwardAsk' -v`：
    - `tools.approval: auto` 下 approve 仍问人（强制 Ask）；
    - deny 带原因；
    - 超时：`wait` 为 50ms，用例自带 2 s `time.After` 守卫（PS25）；
    - 超时后 approve 返回“worker 已结束”或“请求不存在”，不问人（PS5）；
    - `Take` 后不超时；
    - worker ctx 结束时 `done` 关闭，提问被撤下；
    - 同一 worker 两个并发请求的通知都列出；
    - `task wait` 期间发请求，wait 立即返回并含请求 id；
    - 等待期间时钟暂停；
    - always 与目录外批准作用于主会话（⑦）；
    - 事件带 `parent_session_id`。
  - 反向验证：
    - approve 不强制 Ask：auto 用例失败（W3 单测侧）；
    - 去掉等待上限：超时用例在 2 s 守卫处失败（设计反向验证 W10，V1）；
    - 超时分支不撤回：超时后 approve 用例失败；
    - 去掉请求通知：W2 单测侧失败。
  - 波次末：`go test -race ./internal/wiring/ ./pkg/agentcore/...`。
- 完成标准：测试与反向验证符合预期；`runtime.go` 未改。
- 依赖：T5b。

### T7b `task send` 接线、只读子 agent 绑定、kill 通知

- 文件：`internal/wiring/subagent.go`（只读后台分支传 `OnSession`）、`subagent_worker.go`（`OnSession` 投递体与 kill 路径）、新 `worker_send_test.go`；i18n `model.ini`（`[来自主 agent 的消息]` 前缀）。
- 动作：
  - `OnSession` 中调用 `refused := mb.Bind(func(text) ...)`。
    - 投递体经 `child.SteerChild(sid, Steer{Text: T("model.worker.parent_message", {text}), Source: "parent"})`；
    - 前缀 `[来自主 agent 的消息]` 来自 i18n 键，`{text}` 为原文（PS15）。
  - Bind 拒收的消息计入改动清单的“未送达”。
  - 返回值：
    - `preStart` 为 true：`DeliverQueuedNotStarted`；
    - 否则：`DeliverQueued`；
    - `ErrSteerQueueFull`：`tasks.ErrQueueFull`；
    - `ErrSteerClosing`：`tasks.ErrTaskClosing`。
  - 送达时子会话记 `steer_delivered`，来源 `parent`（personal 现有事件）；`changes.steersIn++`；退回的计入 `steersBack`。
  - 只读后台子 agent 同样绑定（③），只是没有改动清单。
  - kill：`r.Killed()` 时输出与 `mb.QuietNotify` 都带改动清单（G7）；`Mailbox.Close` 让挂着的请求作废。
- 提交边界：一个提交。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t7b`）：
  - `go test -race ./internal/wiring/ -run 'TestWorkerSend|TestWorkerKill|TestReadOnlySend' -v`：
    - 回合前、回合中、结束后三种返回；
    - 消息带前缀进入 worker 的下一次请求；
    - 未送达的进结果；
    - 只读后台子 agent 可收；
    - kill 后 quiet 通知含改动清单、不唤醒（`OnNotice` 未被调用）；
    - kill 时挂着的请求作废。
  - 反向验证：
    - 去掉 Deliver 缓冲（Bind 前直接拒绝）：回合前用例失败（W6 单测侧）；
    - 去掉 `Mailbox.Close` 作废：W11 单测侧失败。
- 完成标准：测试与反向验证符合预期。
- 依赖：T7a。

### T8 写入账本

- 文件：新 `internal/wiring/write_ledger.go`、`write_ledger_test.go`；`runtime.go`（⚠ ≤ +3 行，主注册表包装）；`subagent_worker.go`（worker 注册表包装一行）；`internal/cli/chat.go`（退出时 `ReleaseLedger`，一行）。
- 动作：

  ```go
  // writeLedger records file-tool writes, partitioned by main session (D7, G8).
  // A session's partition is inactive until Activate.
  type writeLedger struct{ /* mu (the process lock of D7), sessions map[string]*ledgerSession, parentOf map[string]string */ }
  func newWriteLedger() *writeLedger   // tests
  func processLedger() *writeLedger    // production singleton; registers personal.SetRestoreObserver once
  func (l *writeLedger) Activate(mainSession string)
  func (l *writeLedger) BindChild(childSession, mainSession string)
  func (l *writeLedger) MarkUndone(sessionID string, paths []string) // child ids map to their main partition
  func (l *writeLedger) Release(mainSession string)                  // chat exit
  // ledgerRegistry wraps a registry: file_read records a read; writes check, run and
  // record under l.mu. main == "" means "the call's own session" (main runtime, PS11).
  type ledgerRegistry struct{ inner registryLookup; l *writeLedger; main string; root func(ctx context.Context) string }
  ```

  - 写入者取 `api.SessionIDFrom(ctx)`。账本记录：最后写入者、写后 SHA256、序号；每个读者最后读到的序号（分段读也算读过）。
  - 写入检查：最后写入者是别人，且当前写入者在那之后没读过，就返回普通错误结果“<路径> 已被 <写入者> 改过，先读再写”。
  - 检查、执行、记账在 `l.mu` 内完成，同进程文件工具的写入因此串行。
  - 未 `Activate` 的分区直接透传。worker 开始时（`RunAgent` 开头）调 `Activate(parent)`，并 `BindChild`。
  - 撤销：`SetRestoreObserver` 回调里 `MarkUndone`，写入者记为 `undo`（G13）。
  - 包装位置：主会话与 worker 各一处，都放在 `tools.NewApproval` 的 inner 之下。
  - chat 退出时由 `internal/cli/chat.go` 的 defer 调 `wiring.ReleaseLedger(sessionID)`（一行，新导出包装函数放 `write_ledger.go`）；ACP 的分区保留到进程结束（V8）。
- 提交边界：一个提交。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t8`）：
  - `go test -race ./internal/wiring/ -run TestWriteLedger -v`，每个用例用 `newWriteLedger()`：
    - 未激活时透传；
    - A 写后 B 没读就写被拒，读后可写；
    - 主会话同样受约束（⑥）；
    - 同一个主包装下两个会话 id 分区正确（PS11）；
    - 两个 goroutine 读过同一文件后同时写，50 轮里每轮恰好一方被拒（SR2-8）；
    - 撤销观察者回调后需先读；
    - `file_remove` 记为写入；
    - `Release` 后分区消失。
  - 回归：`go test -race ./internal/chat/ -run TestUndo` 不改即过。
  - 反向验证：
    - 去掉账本检查：W5 单测侧失败；
    - 检查与写入不在同一把锁：并发用例失败。
- 完成标准：
  - 测试与反向验证符合预期；
  - 没用过 worker 的会话行为不变（既有 wiring/chat 测试不改即过）；
  - `wc -l internal/wiring/runtime.go` ≤ 988。
- 依赖：T4（观察者）、T5b。

### T9 ACP：会话级状态、worker 提问、标题保持工具名

- 文件：
  - `internal/acpserver/`：新 `session_state.go`、`worker_ask.go`、`worker_test.go`；
  - `server.go`：`sessionState` 加 `shared *sessionShared`；prompt 打开运行时后更新 `policy/lookup`；
  - `policy.go`：`permissionHook` 持 `shared` 指针；
  - `internal/cli/acp.go`：`gate.(acpserver.SessionGate)` 成立时传 `wiring.WorkerOptions{Enabled: !readOnly, Origin, Policy, Asker}`。
- 动作：

  ```go
  // sessionShared is what one ACP session keeps across prompts for its runtimes
  // and workers (design D5): the external-origin set, the latest policy view and
  // the mode, read on every worker decision.
  type sessionShared struct{ /* mu, origin *tools.ExternalOrigin, policy PolicyDecision, lookup func(string) agentcore.Tool, mode func() acp.SessionModeId, always *sessionPolicy */ }
  func (s *sessionShared) DecideWorker(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, cwd string) (tools.WorkerVerdict, string)
  // SessionGate is the optional side of TurnGate the runtime factory uses.
  type SessionGate interface {
      Origin() *tools.ExternalOrigin
      WorkerPolicy() tools.WorkerPolicy
      tools.WorkerAsker
  }
  func (h *permissionHook) AskWorker(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)
  ```

  - `DecideWorker`：
    - 每次读当前 mode，`read_only` 时写/执行一律规则拒绝；
    - 其余按最近一次 `policy` 加会话 `always` 判定；
    - 只持函数值与会话对象，不引用已关闭运行时的资源。
  - `AskWorker` 的顺序：
    1. 先 `SessionUpdate` 宣告 `tool_call`：后台 id 为 `worker-<task>-<req>`，前台为 `worker-<child>-<call>`。
    2. 再 `RequestPermission`：
       - `Title` 为原工具名（`callTitle`）；
       - `Locations`、`Content` 用 `toolLocations(q.Cwd, ...)`、`toolDiff(q.Cwd, ...)` 计算，参数已是绝对路径（PS20）；
       - `_meta` 带 `suga.worker: {task_id, request_id, description, child_session, parent_session}`；
       - content 加一行来源文字。
    3. 回答后发 `tool_call_update`，状态 completed 或 failed；`allow_always` 写进 `always`。
  - 请求在途时 ctx 结束（`Take` 的 `done` 关闭，即 worker 被 kill）：发 failed，回答丢弃（SR2-15）。
- 提交边界：提交 1 为 `session_state.go`、`DecideWorker` 与 `read_only` 用例；提交 2 为 `AskWorker` 与客户端用例。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t9`）：
  - `go test -race ./internal/acpserver/ -run 'TestWorker|TestSessionShared' -v`，测试客户端不自动允许（记录全部 `RequestPermission`，按脚本回答）：
    - 后台：prompt 1 派后台 worker 并结束；prompt 2 中主 agent `task approve`，权限请求标题等于原工具名，`_meta.suga.worker` 有来源，locations 与 diff 在 worker 的 `cwd` 之下；回答允许后 worker 写入；
    - 前台（PS16）：前台 worker 的 Ask 经当前 prompt 的 hook 发出，标题为原工具名；
    - 切到 `read_only` 后 worker 的写调用被拒；
    - prompt 1 关闭后，worker 的判定不访问已关闭资源（`-race`）；
    - 请求在途时 kill：`tool_call_update` 为 failed。
  - 反向验证：
    - 标题加来源前缀：标题断言失败；
    - `DecideWorker` 用派活时的 mode：`read_only` 用例失败。
  - 波次末：`go test -race ./internal/acpserver/ ./internal/cli/`。
- 完成标准：测试与反向验证符合预期；`server.go`、`policy.go` 只加接线。
- 依赖：T1、T5b、T7a。

### T10 ptye2e W1–W12 与假模型 worker 模式

- 文件：新 `test/ptye2e/fakellm_worker_test.go`、`chat_worker_test.go`；`fakellm_test.go`（`switch` 加 `case "worker":` 一行）。
- 动作：
  1. 假模型 `worker` 模式：
     - 系统提示含 `suga worker sub-agent` 的请求来自 worker（G2），否则来自主会话。
     - `WorkerScript`：worker 依次调用的工具，如 `file_write`、`shell_exec`、`file_read`。
     - `MainScript`：主会话的动作序列：
       - 调 `agent{type: worker, background?, cwd?}`；
       - 遇到含“请求审批”的任务通知时，调 `task approve` 或 `task deny`；
       - `task send`、`task wait`。
     - `WorkerWaitSend`：worker 第一轮先等一条父消息再写。
  2. 场景：
     - 顶层 `TestChatWorker`，子测试 `W1`–`W12`；
     - 屏幕用 vtscreen 断言；
     - 结束后用 `suga inspect trace --json` 只查已实现的字段：工具事件或任务事件的 `agent_type=worker`、`files_changed`、`shell_runs`、`approvals`、`steers_delivered`、`denied`，以及子会话的 `approval_request`/`approval_answer` 事件。
     - 各子测试：
       - W1 询问模式，前台写文件：提示含 `[worker: …]` 与该调用的 diff；trace 有 `agent_type=worker`、`files_changed=1`。
       - W2 后台 Ask：空闲时被唤醒，主 agent `task approve`，终端问人，允许后写入成功；trace 有 `approvals=1`。
       - W3 `tools.approval: auto` 下 `task approve` 仍问人。
       - W4 两个后台 worker 在不同 `cwd` 下并行写入，改动清单各自正确。
       - W5 A 写过的文件，B 没读就写，被拒。
       - W6 `task send` 回合前、回合中各一次，都送达并带前缀；结束后再发报错；未送达的出现在结果里。
       - W7 `:checkpoints` 列出 `w:<标签>`，`:undo` 后文件恢复；运行中撤销它和撤销主回合都被拒；`:rw` 附加目录的改动可撤销。
       - W8 主会话读了含命令的外部文本（假 MCP 夹具，参照 `fakellm_origin_test.go`），再派 worker 执行，被询问（裁决关闭时）。
       - W9 危险命令：前台要求输入 yes；后台经 `task approve` 同样要求 yes。
       - W10 `task deny` 让 worker 收到拒绝；连续 3 次拒绝后 worker 收尾并报告。等待超时由 T7a 单测覆盖（V1）。
       - W11 kill 正在等审批的 worker：迟到的 `task approve` 返回“worker 已结束”；主会话收到带改动清单的通知，空闲提示符没有被唤醒。
       - W12 `suga run` 与 `--read-only`：`agent` 工具 schema 的 `type` 里没有 worker（从 trace 的请求工具表读取）。
- 提交边界：提交 1 为假模型与 W1–W6；提交 2 为 W7–W12。
- 验证（运行目录：worktree 根）：
  - `TMPDIR=/tmp/sgotmp/worker-t10 go test -tags ptye2e ./test/ptye2e/ -run 'TestChatWorker' -count=1 -v`。
  - 反向验证（各一次，只跑 `-run 'TestChatWorker/W<N>$'`，结果写进提交说明）：
    - W1 worker 改回快照加非交互审批；
    - W2 去掉请求通知；
    - W3 approve 不强制 Ask；
    - W4 `cwd` 不作为工作区；
    - W5 去掉账本检查；
    - W6 去掉 Deliver 缓冲；
    - W7 去掉 `write_roots` 判定；
    - W8 去掉父会话链；
    - W9 去掉 worker 判定里的危险判定；
    - W10 去掉拒绝上限计数（V1）；
    - W11 去掉请求作废；
    - W12 去掉 run 的入口判断。
  - 波次末：`make smoke-go`（Linux 容器，整个 `test/ptye2e`）。整包耗时超过 Makefile 的 30m 时，在本任务调整 Makefile 超时并说明。
- 完成标准：
  - 12 个场景通过，反向验证的失败符合预期，`make smoke-go` 通过；
  - 新文件与 `fakellm_test.go` 都不超过 1000 行；`chat_worker_test.go` 超限时按场景拆成两个文件。
- 依赖：T6、T7b、T8、T9。

### T11 文档同步面

- 文件：
  - `README.md`、`README.zh-CN.md`；
  - `skills/suga-guide/SKILL.md`（`:168` 的“子 agent 只读”改写，`:199` 的 gofer 摘要行）；
  - `skills/suga-guide/references/` 下：
    - `config.md`：`agents.worker`；
    - `tools.md`：`agent` 的 worker 与 `cwd`，`task` 的 send/approve/deny；
    - `chat.md`：`:checkpoints`/`:undo w:<标签>`、`:tasks` 等待审批、`:diff` 来源、worker 提问前缀；
    - `gofer.md`：ACP 下 worker 审批经 `task approve`，标题保持工具名，`_meta.suga.worker`，off 模式下无人审批（⑧）；
  - `docs/usage/gofer-personal-agent.md`（同上 ACP 行为）；
  - `CHANGELOG.md`「未发布」新增条目。
- 动作：按实现写。安全一节如实写明以下几点：
  - worker 的权限不超过主会话；
  - `task approve` 的“总是允许”和目录外批准作用于主会话（⑦）；
  - shell 写入不在账本保护范围；
  - gofer off 模式下 worker 无人审批（⑧）；
  - 等审批期间 `tasks.max_duration` 按真实时间计；
  - worker 不接收作业截止提示（V5）；
  - 回滚方式：`agents.worker: false` 对 chat、ACP、sugasdk 都生效。
- 提交边界：一个提交。
- 验证：
  - `grep -n "agents.worker\|type: worker\|task approve\|w:<" README.md README.zh-CN.md skills/suga-guide/SKILL.md skills/suga-guide/references/*.md docs/usage/gofer-personal-agent.md CHANGELOG.md` 各有对应条目；
  - 反向检查：`grep -rn "子 agent 只读\|read-only sub-agent\|sub-agents only read" README.md README.zh-CN.md skills/` 不再有与 worker 矛盾的描述（只读子 agent 本身的描述除外，逐条核对）；
  - `git diff --stat` 只含这些文件；文档没有内部主机名或用户目录。
- 完成标准：文档与实现一致。
- 依赖：T6、T7b、T8、T9。

### T12 全量验证、Windows、真实模型、回写设计、合并与清理（我执行）

- 文件：没有新业务文件；主机脚本与输出放 `tmp/suga-z23s/`；计划文档追加实施记录；设计文档追加实施记录（偏离表 V1–V8）。
- 动作：
  1. 每波合并前审查：
     - 先看 `git diff --stat` 的删除行；
     - 再看分层、包归属、重复实现（G021–G024）；
     - grep 调用点确认接线；
     - 核对 `runtime.go` ≤ 988、`chat.go` 未改。
  2. 容器验证（`feat/worker` 集成 worktree，`TMPDIR=/tmp/sgotmp/worker`）：`go test -race ./...`、`go vet ./...`、`staticcheck ./...`、`make smoke-go`。
  3. 主机验证：
     - gofer workflow `suga-verify`（含 Linux race 与 ptye2e）；
     - Windows：在 WP 的 `tmp/suga-z23s/win/` 下 autocrlf clone `feat/worker`，跑 `go test ./...` 与 `go test -tags ptye2e -count=1 -timeout 40m ./test/ptye2e/`；W1–W12 与 ACP 用例在 ConPTY 下各跑一遍。
  4. 真实模型验证：
     - chat：用 command-code `deepseek/deepseek-v4.1-flash`，一个会话，≤ 30 次模型调用。主 agent 建两个 git worktree，各派一个后台 worker 修一处并跑测试，中途 `task send` 补一句，处理一次审批请求；检查 trace 与改动清单。
     - ACP：`scripts/acpprobe/acp_probe.py` 冒烟一次，≤ 10 次调用。它自动允许，只验证链路，不验证审批。
     - 做不到时在交付说明写 UNVERIFIED_REAL_ENV。
  5. 回写设计：在设计文档末尾追加“实施记录”，列出偏离表 V1–V8 与对应提交，不改已批准的正文（PG4）。
  6. 合并：
     - 主机 job 检查 main 干净；
     - `git -C inhere-tools/suga merge --no-ff -F <主机绝对路径> feat/worker`；
     - `merge-base --is-ancestor` 为 0 之后：关 issue suga-z23s、提交 tracker、删 worktree 与分支、标 plan done。
- 验证：每步输出存 `tmp/suga-z23s/`；`is_ancestor=0`。
- 完成标准：目标与完成定义 1–5 全部满足；完成总结 ≤8 行写进计划。
- 依赖：T1–T11。

## 回滚与恢复

- 任务级：
  - 每个任务的提交边界见任务；
  - 任务失败时在任务 worktree 内 `git revert`（不 reset），或丢弃任务分支重新派。
- 合并后发现问题：
  - revert 合并提交；
  - 或设 `agents.worker: false`（受保护键，人可以改）：chat、ACP、sugasdk 三个入口都不再出现 worker；
  - 其余改动对没有 worker 的会话没有行为变化：`task send` 只多一个动作，预开收件箱只在 `RunChild` 用，账本未激活时透传。
- 存储：只新增 meta 键（`write_roots`、`worker_state`、`worker_started_at`），不改 schema；回滚后旧版本忽略这些键。
- 恢复点：main `0ddf4ae7`（计划批准提交后以它为准）；worktree 删除前确认 `is_ancestor=0`。

## 人工 Gate

1. 计划批准（评审后）。批准时披露：
   - 执行分工：T1–T11 共 14 个任务由 sonnet 子 agent 完成，每个一次运行（≤ 5400 s）；七个波次，W1 三个、W2 两个、W3 两个、W4 两个、W5 两个、W6 两个任务并行；T12 由我执行。
   - 相对设计的偏离与新增 V1–V8，请逐项确认，特别是：
     - V1：W10 的等待超时由单测替代 e2e，反向验证换项；
     - V5：worker 不接收作业截止提示；
     - V6：后台 worker 的 `:diff` 只列文件。
   - 设计缺口 G1–G13 的处理。
   - 0.2 修订未复核。
   - 仪式成本。
2. 执行请求：逐项覆盖“范围、排除项与授权”一节列出的动作：
   - gofer plan/todo；
   - worktree 与本地提交；
   - 子 agent 调用 provider；
   - `suga-verify` 与 Windows 主机 job；
   - 真实模型验证（模型与调用上限）与 acpprobe 读取真实配置；
   - 回写设计；
   - 合并到本地 main 与清理；
   - 关 issue 与 tracker 提交。
3. 推送、发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 | 设计反向验证条目 → 任务反向验证 |
|---|---|---|---|
| D1 类型与开关（含 sugasdk） | T1、T2、T5b | `TestAgentWorkerSchema`、`TestWorkerEntrySwitch`、sugasdk `TestWorker`、W12 | W12 → T5b `SetWorker` 不看入口、T10 W12；`agents.worker` 受保护 → T2 |
| D2 派活提示 | T1 | `TestAgentWorkerSchema`（描述段落） | — |
| D3.1 主会话策略 | T5a、T5b | `TestClassifyWorker`、`TestWorkerJudgePolicy`、W1、W3 | W1 → T5b 快照审批、T10 W1 |
| D3.2 外部来源（会话链、派活与 send 检查、裁决用父会话请求） | T5b | `TestWorkerOriginChain`、`TestWorkerDispatchOrigin`、W8 | W8 → T5b 去父会话链、T10 W8 |
| D3.3 调用方工作区（含目录外） | T5a、T5b、T9 | `TestWorkerCallerWorkspace`、`TestWorkerOutside`、ACP locations 断言、W4 | W4 → T10 W4 |
| D3.4 前台 Ask | T5a、T5b、T9 | `TestAskWorkerInPlace`、W1、ACP 前台用例 | — |
| D3.5 拒绝分类 | T5a、T5b、T7a | `TestWorkerJudgeDenialClass`、W10 | — |
| D4.1–D4.2 请求与 `task approve` | T1、T7a | `TestWorkerApproval`、`TestForwardAsk`、W2、W3、W9 | W2 → T7a 去通知、T10 W2；W3 → T5a/T7a、T10 W3；W9 → T5b、T10 W9 |
| D4.3 ACP 标题与 `_meta` | T9 | ACP 不自动允许客户端用例 | — |
| D4.4 `task deny` | T1、T7a | `TestTaskApprovals`、W10 | — |
| D4.5 30 分钟上限与暂停计时 | T3、T7a | `TestForwardAsk` 超时用例（单测注入短等待，V1）、`TestPausableClock` | W10 → T7a 去等待上限（单测，V1）；T10 W10 改为去拒绝上限计数 |
| D4.6 作废 | T1、T7a、T7b、T9 | `TestMailbox`、`TestWorkerKill`、W11、ACP 在途 kill | W11 → T7b 去作废、T10 W11 |
| D4.7 可见性 | T1、T6 | `TestDescribeApprovals`、`TestChatTasks` | — |
| D5 ACP 会话级状态 | T9 | `TestSessionShared`、`read_only` 用例 | — |
| D6 检查点、撤销、淘汰、`:rewind`、`:diff` | T3、T4、T6 | `TestWorkerCheckpoints`、`TestUndoWorker`、`TestWorkerRootTrusted`、`TestRetentionSkipsRunning`、`TestDiff`、W7 | W7 → T4 去 `write_roots`、T10 W7 |
| D7 写入账本 | T4（观察者）、T8 | `TestWriteLedger`、W5 | W5 → T8 去账本检查、T10 W5 |
| D8 改动清单、trace 计数与事件、kill、计时 | T1、T3、T5b、T7a、T7b | `TestAgentWorkerEndPaths`、`TestAgentAttrs`、`TestWorkerChangesCounts`、`TestWorkerApproval`（事件）、`TestWorkerKill`、W1、W2、W11 | — |
| D9 `task send`（含前缀） | T1、T3、T7b | `TestTaskWorkerSend`、`TestSteerChildHandoffRace`、`TestWorkerSend`、W6 | W6 → T7b 去缓冲、T10 W6 |
| D10 `cwd` | T5b | `TestResolveWorkerCwd`、W4 | `cwd` 校验 → T5b 去 `EvalSymlinks` |
| W1–W12 | T10 | ptye2e `TestChatWorker/W1`–`W12` | 见上 |
| ACP（`task approve` 权限请求、前台 Ask、`read_only` 拒绝、`acpprobe` 冒烟） | T9、T12 | acpserver 用例；T12 真实冒烟 | — |
| Windows（W1–W12 与 ACP） | T12 | 主机 job 输出 | — |
| 真实模型 | T12 | 实施记录，或 UNVERIFIED_REAL_ENV | — |
| ② 等待审批暂停计时 | T3、T5b、T7a | `TestPausableClock`、`TestWorkerClockPausedDuringAsk`、`TestForwardAsk` | — |
| ③ `task send` 对只读后台子 agent 开放 | T1、T7b | `TestReadOnlySend` | — |
| ④ worker 只读部分取 explore 白名单 | T5b | `TestWorkerTools` | — |
| ⑤ 有 worker 运行时拒绝 `:undo` 主回合与 `:rewind` | T6（`:rewind` 已有拒绝，G10） | chat 用例、W7 | ⑤ → T6 去运行检查 |
| ⑥ 账本在启动过 worker 后生效、约束主会话 | T8 | `TestWriteLedger` | — |
| ⑦ `task approve` 的“总是允许”与目录外批准作用于主会话 | T5a、T7a、T11 | `TestAskWorkerInPlace`、`TestWorkerApproval`、文档 | — |
| ⑧ gofer off 模式下 worker 无人审批 | T9、T11 | 文档；行为沿用 F13（不改 gofer） | — |
| 偏离与新增 V1–V8 | Gate 1、T12 | 用户确认；设计实施记录 | — |
| 文档同步 | T11 | grep 与反向 grep | — |
| 全量与合并 | T12 | 全量命令、`suga-verify`、`is_ancestor` | — |

## 完成 Gate 与剩余工作

- 完成条件：所有任务（T1–T12，其中 T5、T7 各拆为 a/b 两个子任务）的完成标准全部满足，合并到本地 main 并清理；完成总结 ≤8 行。
- 剩余工作（不在本计划）：
  - 设计“后续”三项；
  - CLI `suga undo` 支持 `w:<标签>`；
  - ACP 进程内的账本分区保留到进程结束（V8）；
  - 崩溃残留的 `worker_state=running` 在 `agents.timeout + 30m` 内仍会挡住跨进程淘汰（V3）；
  - shell 与外部进程的写入不在账本保护范围（设计已知残余）；
  - 后台 worker 的 `:diff` 只列文件（V6）。

<!-- template_id: plan; template_version: 1.3.1 -->
# 可写子 agent（worker）实施计划

> 状态：Draft 0.5 / 已批准（2026-12-02）
> issue：suga-z23s

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：按已批准设计 0.6 落地 `agent{type: worker}`。worker 可写文件、执行 shell，可以前台、后台或并行运行，权限不超过主会话。
- scope freeze：
  - 只做设计 0.6 的 D1–D10 与“验证”一节；设计“后续”与非目标不做。
  - 实现细节的补充写在“设计缺口的处理”（G1–G12）。
  - 改动设计原文或验证方式的，写在“相对设计的偏离与新增”（V1–V11），批准时请用户逐项确认。
  - 实施中发现的语义变化返回计划 Gate。
- review budget：
  - 两轴评审（standards / spec），报告与 `review-ledger.json` 放 `docs/review/2026-12-02-writable-subagent-plan/`。
  - 第 1、2 轮：standards 均 PASS，spec 均 BLOCKED，已在 0.2、0.3 处理。
  - 第 3 轮（聚焦，用户 2026-12-02 选定）：spec BLOCKED（PS3-1、PS3-2），已在 0.4 处理；PS3-2 按用户选择 A。
  - 0.4 的处理是否复核、或接受风险，由用户决定（三选一：再评一轮 / scope-reset / 接受风险）。
  - 停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：5 个波次 12 个任务；按代码补齐设计未定义的签名（`AgentTool.SetWorker`、`tasks.Mailbox`、`tools.WorkerAsker`、`PausableClock`、预开收件箱、进程级写入账本等）；（同版本元数据修正）T4 移到 W2、不写桩；去掉 `SUGA_TEST_WORKER_APPROVAL_WAIT` 钩子，等待超时只做单测 |
| 0.2 | 2026-12-02 | Claude | 处理第 1 轮（PS1–PS27、PG1–PG7）：<br>- 拆分：T5、T7 各拆 a/b，T9 排在 T7a 之后；<br>- 新增：D8 计数与审批事件、Mailbox 的 `Attach/Withdraw/Take(done)`、预开收件箱的交接锁、`runtime_worker.go` 与行数预算、`chat.go` 不改、偏离表、授权细化 |
| 0.3 | 2026-12-02 | Claude | 处理第 2 轮（PS2-1–PS2-15、PG2-1–PG2-9 与第 1 轮的 6 项 PARTIAL）：<br>- worker 判定改为策略优先：规则拒绝永不转成 Ask，`task approve` 前后重判；<br>- Mailbox 不在锁内调 Reporter，`Withdraw` 返回是否撤回；<br>- 提前返回的消息进 `Returned`；运行判定改用心跳；<br>- 入口开关移到 `run.go`；账本处理已删除的文件；<br>- `:diff` 只记成功写入，后台用结构化文件列表；标签创建时固定；<br>- 偏离表加 V9、V10；任务数统一；GR108–GR110；真实模型夹具位置；篇幅压到 1150 行以内 |
| 0.4 | 2026-12-02 | Claude | 处理第 3 轮（PS3-1–PS3-8）：<br>- 判定：只读工具也先过策略；危险删除与外部来源在 ACP、sugasdk 按用户选择 A 直接拒绝（V11）；按主链的顺序逐层问，每层的选项与效果同主链；<br>- `:diff` 在 tool_call 时算好；通知串行化；账本对不存在的文件一律放行；<br>- 测试接缝；标签在写事务内分配；`taskTool` 判 nil |
| 0.5 | 2026-12-02 | Claude | 处理第 4 轮（窄范围）：外部来源层命中先裁决、已记住的片段也不跳过（PS4-1，阻断）；片段记在主会话；`write_roots` 在写事务内追加；`Progress` 在 `notifyMu` 内重设；T7a 请求来源措辞 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

评审处理摘要（详细内容见各轮报告）：

| 轮次 | 发现 | 处理 |
|---|---|---|
| 第 1 轮 | PS1–PS3（阻断） | D8 计数与事件写入 T1/T3/T5b/T7a；Reporter 经 `Mailbox.Attach` 交给 wiring；T9 改为依赖 T7a |
| 第 1 轮 | PS4–PS27 | 收件箱交接锁、请求撤回与取消信号、`task wait` 唤醒、缓冲容量、不传作业截止、根目录复核、运行判定、账本按 ctx 分区、`chat.go` 不改、`runtime.go` 预算、`:diff` 与消息前缀、目录外询问、四种结束路径、恢复裁决模型、W10 偏离、选择器、ACP 用 worker 的 cwd、标签、`QuietNotify`、schema 预算 |
| 第 1 轮 | PG1–PG7 | `chat.go` 不改；行数预算；`make schema`；`SKILL.md`；Windows 命令；偏离表；授权；任务拆分；可追溯列 |
| 第 2 轮 | PS2-1（阻断） | worker 判定的第 4 步先跑策略，规则拒绝直接返回、不产生请求；目录外、危险、外部来源只能增加 Ask 原因，批准只解除这些原因；`task approve` 问人前、回答后都在锁内重判，拒绝优先。新增 `TestWorkerDenyWins` 与反向验证（T5b、T7a） |
| 第 2 轮 | PS2-2、PS2-3、PS2-11 | Mailbox 不在 `b.mu` 内调 Reporter，计数用原子变量；`Withdraw` 返回 bool，已被 Take 的请求不撤回；进度按剩余请求数重设，`Describe` 不改（T1、T7a） |
| 第 2 轮 | PS2-4、PS2-15 | `RunChild` 在 `Run` 返回后摘下预开收件箱，消息并入 `Returned`；`ErrSteerNoInbox` 映射为 `ErrTaskClosing`；未绑定的缓冲在闭包里 `Close` 后进结果（T1、T3、T7b） |
| 第 2 轮 | PS2-5 | 改用心跳 meta `worker_seen_at`：每分钟刷新，暂停期间也刷新，5 分钟未刷新视为残留。wiring 进程内的淘汰也看 meta；`data_gc.go` 先开 store 再淘汰（T3、T4） |
| 第 2 轮 | PS2-6 | 入口开关放在 `run.go:314` 的 `wiringOptions`（`mode == "chat"`）；删去 `ReleaseLedger`，账本随进程退出释放（T5b、T8） |
| 第 2 轮 | PS2-7 | 账本：文件不存在、且记录为“已删除”或没有记录时放行；撤销观察者同时覆盖 `deleteAbsent`（T4、T8） |
| 第 2 轮 | PS2-8 | worker 的写调用只在成功的 tool_result 后才以 `agent_change` 事件交给 chat；后台任务写结构化 Label `files`（T1、T3、T6） |
| 第 2 轮 | PS2-9 | 标签在创建时算好并写进 meta `worker_label`，冲突时加 `-2` 后缀，之后不再改（T3） |
| 第 2 轮 | PS2-10、PG2-4 | 新增 V9（ACP 后台 worker 不用裁决模型）、V10（`steers` 拆成两个键）；V2 注明 `cwd` 不进 meta；“前台 Ask 走当前 prompt 的 hook”是设计 D5 原文，不算偏离 |
| 第 2 轮 | PS2-12–PS2-14 | 调整 T3、T5b 的提交边界使每个提交都能编译；统一任务数（14 个，13 个由子 agent 做）；账本在首次调用时绑定；`typed` 经 `forkHost` 延迟取得 |
| 第 3 轮 | PS3-1（阻断） | 判定第 3 步对所有工具（含只读）先跑策略，RuleDeny 直接拒绝（对照 `chat_approver.go:141`、`wiring/subagent.go:209`）；`TestWorkerDenyWins` 加只读工具一例，反向验证“只读提前放行”（T5b） |
| 第 3 轮 | PS3-2（阻断，用户选 A） | ACP、sugasdk 没有 chat 审批器：非硬危险删除、外部来源命中（裁决不是 allow）直接拒绝，同 `danger_guard.go:75`、`origin_guard.go:158`；只有 chat 会问。V9 改写，新增 V11，T11 文案随之改；补“不发权限请求、不生成审批请求”的用例（T5b、T9） |
| 第 3 轮 | PS3-3 | 不再合并成一个问题：按主链的顺序逐层问（外部来源 → 危险 → 目录外 → 策略），每层的选项与效果同主链；目录外的 r/w 同时更新主会话目录与 worker 的 `write_roots`；后台的 `task approve` 在一次强制 Ask 里逐层问；每次回答后重判策略（T1、T5a、T5b、T7a、T9） |
| 第 3 轮 | PS3-4–PS3-8 | `:diff`：tool_call 时算好 `Change` 暂存，成功后再发（T3）；`notifyMu` 让通知串行化，加 100 轮并发用例（T1）；账本对不存在的文件一律放行（T8）；`run.go` 包级 `openCLI` 变量与可注入的心跳间隔（T3、T5b）；标签在 store 写事务里分配；`taskTool` 为 nil 时跳过（T3、T5b、T7a）；V9 类别名 |
| 第 4 轮 | PS4-1（阻断）、PS4-2–PS4-5 | 外部来源层命中先裁决，已记住的片段遇 deny 也拒绝、遇 ask 只通过本层不算人已确认（T5b，新增用例与反向验证）；片段记在主会话；`write_roots` 写事务内追加；`Progress` 在 `notifyMu` 内重设；T7a 措辞 |
| 第 2 轮 | PG2-1–PG2-9 | 篇幅压缩；范围补 `Makefile` 与测试文件，V7 删掉 `runtime_methods.go`；Gate 点名 V2、V4 并给出仪式成本数字；`subagent_worker.go` ≤ 600 行；任务书写入 GR108–GR110；真实模型夹具位置；建 ledger |

## 目标与完成定义

1. 设计 0.6 的 D1–D10 按“任务”一节全部实现，偏离只限 V1–V11。可追溯表逐项给出任务与验证。
2. 设计“验证”一节全部完成（V1 例外）：
   - 单测；ptye2e W1–W12 进 `make smoke-go`；
   - ACP 用不自动允许的客户端测试；
   - 14 项反向验证的结果写进提交说明；
   - Windows 主机跑 W1–W12 与 ACP 用例。
3. 收尾：
   - 文档同步面完成；
   - 全量 `-race`、staticcheck、Linux `make smoke-go`、Windows `go test ./...` 与 ptye2e 全部通过；
   - 真实模型验证完成，或在交付说明写明 UNVERIFIED_REAL_ENV；
   - 偏离表回写设计；合并到本地 main 并清理。

## 范围、排除项与授权

- 范围：
  - 按包列出；括号内是 `b60d992a` 时的行数。
  - 标 ⚠ 的文件接近 1000 行，只加接线，逻辑放新文件。
  - 各项后注明负责的任务。

  | 包 | 改动的文件 | 新文件 |
  |---|---|---|
  | `pkg/agentcore/tools/native/` | `agent.go`（463）、`task.go`（196） | `agent_worker.go`、`task_worker.go` 及测试（T1） |
  | `pkg/agentcore/tasks/` | `tasks.go`（860 ⚠，≤ +30） | `deliver.go`、`deliver_test.go`（T1） |
  | `pkg/agentcore/tools/` | `asker.go`（61） | `worker.go`（T1） |
  | `internal/config/` | `agents.go`、`agents_test.go`、`settings_registry.go`（819 ⚠，一行）、`settings_registry_readers.go`、`settings_registry_desc.go`、`settings_protected_test.go`；`schema/config.schema.json` | —（T2） |
  | `internal/personal/` | `subagent.go`（243）、`steer.go`（437）、`observe.go`（602，`agentAttrKeys` 一行）、`undo.go`（547）、`undo_restore.go`（438）、`snapshots.go`（601，一个字段）、`snapshot_retention.go`（639）；`runner.go`（999 ⚠）不改 | `child_clock.go`、`subagent_worker.go`、`undo_worker.go`、`store/children.go` 及测试（T3、T4） |
  | `internal/wiring/` | `subagent.go`（454）、`runtime.go`（978 ⚠，合计 ≤ +10）、`chat_approver.go`（677，提问半段移出）、`origin_guard.go`（244）、`snapshots.go`（150）、`manifest.go`（738，一行）、`tool_schema_budget_test.go` | `runtime_worker.go`、`subagent_worker.go`（≤ 600 行）、`worker_changes.go`、`worker_judge.go`、`worker_approval.go`、`chat_approver_ask.go`、`write_ledger.go` 及测试（T5a、T5b、T7a、T7b、T8） |
  | `internal/chat/` | `ask.go`（326）、`chat_undo.go`（392）、`chat_commands.go`（454）、`chat_rewind.go`（277）、`render.go`（847，`agent_change` 分支）；`chat.go`（962 ⚠）、`chat_input.go`（921 ⚠）不改 | `chat_undo_worker.go`、`ask_worker_test.go`、`chat_undo_worker_test.go`（T5a、T6） |
  | `internal/acpserver/` | `server.go`（621）、`policy.go`（580）只加接线 | `session_state.go`、`worker_ask.go`、`worker_test.go`（T9） |
  | `internal/cli/` | `run.go`（`wiringOptions` 一行）、`acp.go`（138）、`data_gc.go`（337）、`undo.go`（379） | `config_worker_test.go`（T2）、`worker_entry_test.go`（T5b） |
  | `pkg/sugasdk/` | `session.go`（545，一行） | `worker_test.go`（T5b） |
  | i18n | `internal/i18n/catalog/{en,zh}/` 的 `host.ini`、`status.ini`、`cmd.ini`、`model.ini` | — |
  | `test/ptye2e/` | `fakellm_test.go`（862，一行）；`Makefile`（`smoke-go` 超时，最多一行，仅在需要时改） | `chat_worker_test.go`、`fakellm_worker_test.go`（T10） |
  | 文档 | `README.md`、`README.zh-CN.md`、`skills/suga-guide/SKILL.md`、`skills/suga-guide/references/{config,tools,chat,gofer}.md`、`docs/usage/gofer-personal-agent.md`、`CHANGELOG.md`；设计文档追加实施记录 | —（T11、T12） |

- 排除：
  - 设计非目标与“后续”；
  - CLI `suga undo` 不支持 `w:<标签>`；
  - 只读子 agent 除 `task send` 外行为不变；
  - 存储 schema 不改；
  - 发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求逐项覆盖以下动作：
  - gofer：建一个 plan，加 14 个 todo（T1–T12，T5、T7 各拆为 a/b），实施中更新状态。
  - worktree（主机 gofer exec job）：
    - 集成 worktree：`.worktrees/worker`，分支 `feat/worker`，从 main 切出；
    - 任务 worktree：`.worktrees/worker-t<N>`，分支 `feat/worker-t<N>`，从当时的 `feat/worker` 切出。
  - 提交与合并：本地提交；任务分支合入 `feat/worker`；`feat/worker` 合入本地 main；之后删除 worktree 与分支。
  - 子 agent：13 次 sonnet 运行，每个任务一次，每次 ≤ 5400 s，会调用模型 provider。
  - 主机验证 job：
    - gofer workflow `suga-verify`；
    - Windows：在 WP 的 `tmp/suga-z23s/win/` 下 autocrlf clone `feat/worker`，跑 `go test ./...`，再跑 `go test -tags ptye2e -count=1 -timeout 40m ./test/ptye2e/`（与 `suga-verify.yaml:52` 相同）。
  - 真实模型验证（联网，产生费用）：
    - 模型：command-code `deepseek/deepseek-v4.1-flash`；
    - 夹具：仓库建在 WP 的 `tmp/suga-z23s/real/` 下；chat 与 acpprobe 都用 `tmp/suga-z23s/real/home` 作隔离的 `SUGA_HOME`；worker 的 `cwd` 只在夹具内；
    - 调用量：chat 一个会话 ≤ 30 次模型调用，acpprobe ≤ 10 次；
    - 凭据：acpprobe 只读主机真实的 `config.yaml` 与 `.env`，不复制。
  - 收尾：
    - 回写设计实施记录（只追加）；
    - 关 issue suga-z23s，提交 tracker 与评审 ledger。
- `host_or_non_offline_action=REQUIRED`。以上主机 job、子 agent 与真实模型调用都不推送、不发布。

## 输入与批准证据

- 设计：`docs/design/2026-12-02-writable-subagent-design.md` Draft 0.6（内容提交 `2d481540`，批准记录 `b60d992a`）。
  - 批准原话（2026-12-02）：“批准设计 0.6”。
  - 用户一并批准了批准请求披露的三项：第 2 轮两轴 PASS；0.5、0.6 的修订未复核；七处细化 ②–⑧。
- 设计评审：`docs/review/2026-12-02-writable-subagent/`，两轴两轮，ledger PASS（`cdebce29`）。
- 计划评审：`docs/review/2026-12-02-writable-subagent-plan/`，第 1 轮（`6f3cbd06`）与第 2 轮（`aaaa7c3a`）。用户 2026-12-02 决定修成 0.3 后再评一轮。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | worker 的构建 | `subAgents.assemble`（`wiring/subagent.go:170-264`）、`toolRegistry`（:327-345） | 部分 | `assemble` 按类型分流到新 `assembleWorker` | OWNER_EXTENSION | 只读白名单 `BuildTools(env,false)`、快照器为 nil、审批是快照加非交互 | 一条构建路径 |
| CAP-02 | 后台任务的消息与审批通道 | `tasks.Spec`、`Reporter`（`tasks.go:90-138`）、`Manager.Wait` | 否 | `Reporter` 只出不进、只在 `Run` 内可得 | MINIMAL_NEW_MODULE | 任务没有入站通道；`Notify` 会替换同任务的旧通知；任务登记后、回合开始前的消息无处可放 | 与任务同生命周期 |
| CAP-03 | 主→子消息 | `Runner.Steer`、`steerInbox`（`steer.go:96-240`）、`RunResult.ReturnedSteers` | 是 | 加预开收件箱与 `SteerChild` | OWNER_EXTENSION | 回合前 `Steer` 返回 false；`RunChild` 丢弃退回消息（`subagent.go:106`）；`Steer` 先放锁再 push | 只有 `RunChild` 预开，主会话行为不变 |
| CAP-04 | 主会话策略判定 | `approvalPolicy.Decide`（`approval_policy.go:195`）、`chatApprover.Decide`（`chat_approver.go:128-278`） | 部分 | `classifyWorker` 在锁内只判定；提问半段抽成 `askAndApply` | OWNER_EXTENSION | 判定与提问写在同一函数里 | 抽取只移动代码，不改行为 |
| CAP-05 | 危险命令判定 | `dangerChecker`、`hardDangerChecker`（`danger_guard.go:15-24`） | 是 | worker 直接调用接口 | THIN_ADAPTER | none | 无 |
| CAP-06 | 外部来源会话链与裁决 | `ExternalOrigin.Find`（`tools/origin.go:135-147`）、`originJudge.run`（`origin_guard.go:85`） | 是 | 在 wiring 里按会话链逐个 `Find` | THIN_ADAPTER | 只能按单个会话 id 查 | 不改 pkg |
| CAP-07 | 提问带来源与 diff | `tools.Question`、`diffview.Call`、`Renderer.ApprovalDiff`（`chat/diff.go:142`） | 部分 | `Question` 加 `Source/Workspace/Args` | OWNER_EXTENSION | diff 按工具名取渲染器状态（F17） | 无 |
| CAP-08 | ACP 会话级状态 | `sessionState.always`（`server.go:85-97`）、`permissionHook`（`policy.go:121-311`） | 部分 | 新 `session_state.go` | OWNER_EXTENSION | hook 与外部来源每个 prompt 一份 | 随 `sessionState` 释放 |
| CAP-09 | 快照与撤销 | `SessionSnapshots`、`UndoCore`、`snapshotRootStatus`（`undo.go:258-300`）、`collectEligibleCheckpoints`（`snapshot_retention.go:589`） | 部分 | worker 用现有快照器（作用域取自 ctx） | OWNER_EXTENSION | 子会话没有附加目录信息；淘汰没有“运行中”的概念 | 不改存储格式 |
| CAP-10 | 可暂停计时 | `Config.Now`（`runner.go:134-139`）、`limitHook.past` | 部分 | `PausableClock` 驱动 `Config.Now` 与硬截止 | OWNER_EXTENSION | 硬截止是 `context.WithTimeout` | 只在 worker 上启用 |
| CAP-11 | 运行中判定 | `store.SessionRunning`（`runner.go:907`）、`rewindPreconditions`（`rewind_target.go:196-206`） | 部分 | 进程内登记表加心跳 meta | OWNER_EXTENSION | 只覆盖回合内，崩溃后残留 | 见 G4 |
| CAP-12 | 端到端假模型 | `fakellm_agent_test.go` 的 `isSubAgent` | 部分 | 新增 `worker` 模式 | OWNER_EXTENSION | 现有子 agent 脚本只读 | 测试代码 |
| CAP-13 | 跨入口的 worker 提问与判定契约 | `tools.Asker`、`tools.Approver`、`TurnGate`（`server.go:74-79`） | 否 | `Asker` 不带调用与来源，`Approver` 不能只判定 | MINIMAL_NEW_MODULE | wiring 与 acpserver 互不导入，却要实现同一契约 | 只含类型与接口 |
| CAP-14 | 跨 worker 的写入保护 | FileGuard（`file_guard.go:12-26`） | 否 | 改 FileGuard 会改变没用 worker 的会话 | MINIMAL_NEW_MODULE | 跨 worker 静默覆盖 | 进程级，未激活时透传 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NM-01 | CAP-02 | `pkg/agentcore/tasks/deliver.go`（`Mailbox`） | `Reporter`、`Info.Labels`、`Notify` | 没有入站通道 | `Reporter` 只在 `Run` 内可得 | 任务登记后、回合开始前的消息无处可放 | `tasks.Manager` 持有 | 同包新文件 |
| NM-02 | CAP-13 | `pkg/agentcore/tools/worker.go` | `tools.Asker`、`tools.Approver`、`TurnGate` | 不带调用与来源 | 给现有接口加方法会波及所有实现 | 两个包互不导入 | wiring 消费，chat/acpserver/sugasdk 实现 | 契约文件 |
| NM-03 | CAP-14 | `internal/wiring/write_ledger.go` | FileGuard | 语义不同，而且可以关闭 | 改它会影响没用 worker 的会话 | 跨 worker 静默覆盖 | 进程级单例 | wiring 内一个文件 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 单独的 worker 包 | CAP-01 | 删掉后只是 wiring 里的几个文件；拆成包只会多出接口 |
| worker 专用的审批器层级 | CAP-04 | 设计要求按主会话审批链判定，另起一层会有两份规则来源 |

## 前置检查与 fail-closed 条件

- 基线（写 0.3 时）：Git root `inhere-tools/suga`，branch `main`，HEAD `aaaa7c3a`（未推送），工作区干净。实施开始时重新记录。
- 开工前检查：每个任务开工前用 `grep` 确认任务里点名的现有符号都在，缺失就停下。
- 执行模型：
  - 分工：
    - 实施由 sonnet 子 agent 完成，每个任务一个主机建的 worktree，同波次的任务并行；
    - 我（协调会话）审查 diff，在主机把任务分支合入 `feat/worker`，再开下一波；
    - 最终全量验证、Windows、真实模型、合并与清理也由我做。
  - worktree：经主机 job 执行 `git -C inhere-tools/suga worktree add .worktrees/worker-t<N> -b feat/worker-t<N> feat/worker`，保留完整输出，再用 `git worktree list` 核对。容器里不执行 `worktree add/prune`。
  - 合并：
    - 主机 job 执行 `git -C inhere-tools/suga/.worktrees/worker merge --no-ff -F <主机绝对路径> feat/worker-t<N>`；
    - `merge-base --is-ancestor` 为 0 后，才用 `worktree remove --force` 单个删除任务 worktree。
  - 运行环境：
    - 测试设 `TMPDIR=/tmp/sgotmp/worker-t<N>`；
    - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/worker-t<N> GIT_WORK_TREE=.`，不 export，也不和测试放在同一条命令里。
  - 提交：
    - 每个任务的提交边界写在任务里，每个提交都要能编译；
    - 首个提交不晚于开工后 20 分钟；
    - 推送、发版另行授权。
- 进度：先建 gofer plan，再用 `add-todo ... --cwd inhere-tools/suga` 加 14 个 todo：

  ```text
  gofer plan create --title "suga 可写子 agent worker" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-12-02-writable-subagent-plan.md；issue suga-z23s"
  ```

- 任务书约束（每个任务书都写明）：
  - 修改范围：
    - 只改本任务列出的文件；
    - 不删注释，不压缩、不重排无关代码，`git diff --stat` 的删除行要能逐行解释；
    - 关键逻辑加注释。
  - 依赖：不用 `web_fetch`；go.mod/go.sum 可以改，但预期不改；不新增第三方依赖。
  - 分层与规范：
    - `pkg/agentcore` 不依赖 `internal/*`；
    - 遵守 G021–G024、idevstd 规范。
    - GR108：`runtime_worker.go` 只做连线，判定逻辑放 `worker_judge.go`、`worker_approval.go`、`write_ledger.go`；
    - GR109：改变用户可见状态的调用不丢弃错误：meta 写入、`answer` 投递、账本记账失败至少记 Warn 并带会话 id；
    - GR110：入口开关至少有一个测试经 `app.Run` 真实分发。
  - 行数：
    - 单文件不超过 1000 行，⚠ 文件按预算加；
    - `runner.go`、`chat.go`、`chat_input.go` 不改。
  - 测试写法：
    - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里；
    - 不在 export 了 `GIT_DIR`/`GIT_WORK_TREE` 的 shell 里跑测试；
    - 每条 `-run` 命令都检查输出不含 `no tests to run`。
  - git：
    - 只暂存本任务的文件，提交前核对 `git diff --cached --name-only`；
    - 禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 运行方式：命令加 `--sync`，不起空等的后台任务。
  - 既有测试：只允许为新签名做机械修改，以及任务里列明的适配；在表格驱动测试里加用例不受此限。
- 反向验证：
  - 临时改动必须能编译，输出里有对应断言的失败、没有 `[build failed]`；
  - 端到端只跑对应的子测试；
  - 恢复后把命令和失败行写进提交说明。
- 设计缺口的处理：
  - G1：设计写的 `AgentOptions.Worker` 在代码里不存在。按 `SetTasks/SetModels` 的写法，定义 `AgentTool.SetWorker(on bool)`。
  - G2：worker 用新的 `workerPrompt()` 与 `workerEnvironment(cwd, roots)`。现有 `subAgentPrompt` 写的是“read-only”。提示里带标记串 `suga worker sub-agent`，供假模型识别。
  - G3：子会话的 `Cwd` 由 Runner 的 `Workspace` 写入（`runner_sessions.go:152`），worker 以 `cwd` 作为 Workspace 即可。运行状态用 meta 键记录，见 V2。
  - G4：运行判定：
    - 撤销只看进程内登记表 `personal.WorkerRunning`：worker 只活在派它的进程里，撤销也只在这个进程里做。
    - 淘汰看“登记表，或 meta 心跳仍新鲜”。
    - 心跳：`RunChild` 每分钟刷新 `worker_seen_at`，暂停计时期间也刷新；超过 5 分钟没刷新视为崩溃残留（V3）。
  - G5：回合前缓冲与交接写在 T1、T3、T7b；拿锁的顺序是 `steerMu` → `in.mu`。
  - G6：同一 worker 同时有多个请求时，通知文字每次列出全部未处理的请求，因为 `Notify` 会替换旧通知。
  - G7：kill 时用 `QuietNotify`，不调 `OnNotice`。`markSeen` 只丢结束通知（`tasks.go:685-696`），agent 任务又是 `NoEndNotice`（`agent.go:330`）。
  - G8：ACP 每个 prompt 一个运行时，所以写入账本做成进程级单例，按主会话 id 分区。
  - G9：外部来源命中时，与主会话一样走裁决模型，用户请求取父会话的 `LatestTypedRequest`：
    - 裁决 allow：本层通过；deny：规则拒绝；ask 或出错：chat 问人，ACP 与 sugasdk 拒绝（同 `origin_guard.go:158-161`，V11）；
    - 没有裁决模型时按“ask”处理。chat、sugasdk、ACP 前台 worker 的裁决模型属于与 worker 同寿的运行时；ACP 后台 worker 派活那个 prompt 的运行时已关闭，没有裁决模型，所以命中即拒绝（V9）。
  - G10：`:rewind` 在有后台任务运行时已被拒绝（`rewind_target.go:196-206`）。只需补 `:undo` 主回合的拒绝，以及 `:rewind` 之后列出 worker 检查点的提示。
  - G11：新增 `(*Store).ListChildSessions`。
  - G12：撤销后经 personal 的进程级观察者 `SetRestoreObserver` 通知账本，覆盖恢复和删除两种结果，chat 不改。
- fail-closed：以下情况停止并记录：
  - 编译、focused 测试或反向验证不符合预期；
  - 遇到他人的改动；
  - ⚠ 文件超出预算；
  - 实施中发现新路径或新符号：按计划合同的四类分类处理，语义变化返回计划 Gate。

### 相对设计的偏离与新增

批准时请用户逐项确认；T12 把本表回写进设计的实施记录。

| ID | 类别 | 设计原文 | 本计划 | 理由 |
|---|---|---|---|---|
| V1 | 验证偏离 | W10：等待超时在 ptye2e 里（测试把上限调短）让 worker 收到拒绝；反向验证为“去掉等待上限” | 等待超时只在 T7a 单测里验证，“去掉等待上限”也在单测里反向验证；ptye2e W10 只测 `task deny` 与 3 次拒绝上限，端到端的反向验证改为“去掉拒绝上限计数” | 端到端要缩短上限，就得在生产代码里加测试钩子或新增配置键 |
| V2 | 原文替换 | D6、架构：子会话 meta 记 `cwd` 与 `status=running` | `cwd` 用会话的 `Cwd` 列，不写 meta；运行状态用 `worker_state`（running/ended）、`worker_seen_at` 心跳与 `worker_label` | `status` 与 `store.Session.Status` 同名，会混淆 |
| V3 | 原文细化 | D6：撤销与淘汰按 `status=running` 判断 | 撤销只看登记表；淘汰看登记表或心跳（5 分钟） | 崩溃残留不能把撤销永久锁住，跨进程又看不到登记表 |
| V4 | 落点变化 | 架构：`approval_policy.go` 接受调用方工作区 | 判定放在 `classifyWorker`（`chat_approver_ask.go`）与 `worker_judge.go`；路径先改写成绝对路径，`approval_policy.go` 不改 | 判定要在 `chatApprover.mu` 内读会话规则 |
| V5 | 新增行为 | D8 没有提到作业截止 | worker 的 Runner 不设 `DeadlineEnv` | `Config.Now` 也驱动作业截止提示（`runner.go:526`），暂停计时会让剩余时间算错 |
| V6 | 范围细化 | D6：`:diff` 按来源显示 worker 的写入 | 前台只记成功的写入，显示完整 diff；后台在结束时按 `files` 列表只列出文件 | 后台调用的参数不在 chat 进程里 |
| V7 | 新增公共面 | 架构只列了五个新文件 | 另增：`tools/worker.go`、`native/agent_worker.go`、`native/task_worker.go`、`personal/child_clock.go`、`personal/subagent_worker.go`、`personal/undo_worker.go`、`store/children.go`、`wiring/runtime_worker.go`、`wiring/worker_changes.go`、`wiring/worker_judge.go`、`wiring/chat_approver_ask.go`、`acpserver/worker_ask.go`、`chat/chat_undo_worker.go`；新 API：`tasks.Mailbox`、`Reporter.QuietNotify`、`Runner.SteerChild`、`ListChildSessions`、`SetRestoreObserver`、`PausableClock` | 都是设计语义的展开 |
| V8 | 新增约束 | — | `task send` 在 Bind 前最多缓冲 8 条；账本分区保留到进程退出 | 防止丢消息；ACP 没有会话关闭钩子通到 wiring |
| V9 | 裁决可用性 | D3.2：worker 的外部来源裁决用父会话的键盘请求，没有区分入口 | ACP 后台 worker 没有裁决模型，外部来源命中即拒绝（与 ACP 主链没有裁决时的行为相同） | 派活那个 prompt 的运行时（含裁决模型）随 prompt 关闭 |
| V11 | 设计内部冲突的裁定 | D3.1：“危险命令和外部来源命中都算 Ask”，没有区分入口；D1（sugasdk“宿主能让主 agent 做的事，worker 也只能做这些”）与 D3.5（“外部来源拒绝（非交互入口）”）却要求与主链一致 | 按用户 2026-12-02 的选择 A（原话“A”）：ACP 与 sugasdk 下，非硬危险删除与外部来源命中（裁决不是 allow）直接拒绝，同主链（`danger_guard.go:75`、`origin_guard.go:158`）；只有 chat 问人。trust 档同主链：危险交给内层，外部来源检查关闭 | worker 的权限不超过主会话；gofer off 模式下不会出现主 agent 做不了、worker 却能做的调用。T12 回写设计时注明 D3.1 由此裁定 |
| V10 | 字段名 | D8：父会话事件加 `steers` | 拆成 `steers_delivered` 与 `steers_returned` | 设计要求区分送达与未送达 |

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心）∥ T2 ∥ T3（核心） | pkg 契约；配置键；personal 运行侧 |
| W2 | T4 ∥ T5a | personal 撤销与淘汰；chat 审批器的抽取与 worker 方法 |
| W3 | T5b（核心）∥ T6 | wiring 中 worker 的构建、判定与入口；chat 的检查点、撤销、`:tasks`、`:diff` |
| W4 | T7a（核心）∥ T8 | 后台审批转交；写入账本 |
| W5 | T7b ∥ T9 | `task send` 绑定；ACP 会话级状态 |
| W6 | T10 ∥ T11 | ptye2e 与文档 |
| W7 | T12 | 全量验证、Windows、真实模型、回写设计、合并（我执行） |

- 依赖：
  - T4 ← T3；T5a ← T1；
  - T5b ← T1、T2、T3、T5a；T6 ← T1、T3、T4；
  - T7a ← T5b；T8 ← T4、T5b；
  - T7b ← T7a；T9 ← T5b、T7a；
  - T10、T11 ← T6、T7b、T8、T9。
- 同波次共用的文件：
  - W4：T7a 只改 `subagent_worker.go` 里 `forward` 的接线；T8 只改 `assembleWorker` 的注册表包装一行。
  - W5：T7b 改 `OnSession`；T9 不改 wiring。
  - 冲突由我合并解决。
- 共 14 个任务，13 个由子 agent 完成（每个任务一次 gofer job，`--timeout 5400`）；没完成的部分写进提交说明，由我决定是否续派。

## 任务

### T1 pkg 契约：worker 类型、`task` 新动作、任务通道、提问字段

- 文件：
  - native：`agent.go`、`task.go`，新 `agent_worker.go`、`task_worker.go`、`agent_worker_test.go`、`task_worker_test.go`；
  - tasks：`tasks.go`（≤ +30），新 `deliver.go`、`deliver_test.go`；
  - tools：`asker.go`，新 `worker.go`。
- 动作：
  1. native，逻辑放在 `agent_worker.go`：

     ```go
     const AgentWorker = "worker"
     func (t *AgentTool) SetWorker(on bool)
     // AgentRequest gains: Cwd string; Mailbox *tasks.Mailbox (background runs only)
     // AgentReport gains (zero for read-only types):
     //   Changes string; Returned []string; Files []string (written paths)
     //   FilesChanged, ShellRuns, SteersDelivered, SteersReturned, Denied, Approvals int
     ```

     - `Schema`：
       - worker 打开时，enum 加 `worker`，并加 `cwd` 参数；
       - `Description` 另起一段写 D2 的五条提示，worker 关闭时不出现；
       - `ToolMeta` 不变。
     - `Execute`：类型校验加入 `worker`；非 worker 带 `cwd` 报错；worker 未开时报 “type worker is not available”。
     - `startAgentTask`（所有后台子 agent）：
       - 建 `tasks.NewMailbox()`，同时放进 `Spec.Mailbox` 和 `req.Mailbox`；
       - 闭包开头、在 `RunAgent` 之前调 `Mailbox.Attach(r)`；
       - `RunAgent` 返回后执行 `left := Mailbox.Close()`，`left` 并入 `rep.Returned`；
       - worker 额外设 `Label("agent_type","worker")` 和 `Label("cwd", req.Cwd)`；
       - 结束时用 `r.Count` 写六个计数，用 `r.Label("files", <JSON 数组，最多 50 条>)` 写文件列表。
     - 四种结束路径都带改动清单：
       - 完成：经 `agentNotice`；
       - 失败与超时：经 `agent.go:366` 分支的输出与通知；
       - kill：输出里带，再调 `QuietNotify`；
       - 前台：`agentResult` 的文本里带，metadata 也写计数与 `cwd`。
  2. tasks：`deliver.go`

     ```go
     const MailboxCapacity = 8 // = personal.steerCapacity
     type DeliverState string // DeliverQueuedNotStarted, DeliverQueued
     var ErrNotDeliverable, ErrTaskEnded, ErrTaskClosing, ErrQueueFull, ErrRequestUnknown error
     type Mailbox struct { /* mu; r Reporter; deliver; buf; ended; reqs; seq; pending atomic.Int32 */ }
     func NewMailbox() *Mailbox
     func (b *Mailbox) Attach(r Reporter)
     // Notify / QuietNotify hold notifyMu for the whole call: take the text under
     // b.mu, release b.mu, call the Reporter, release notifyMu. notifyMu is never
     // taken inside a Reporter callback, so it forms no cycle with t.mu; the last
     // notice therefore always lists the latest pending set.
     func (b *Mailbox) Notify(text string)      // r.Notify, then r.Progress("awaiting approval (N)")
     func (b *Mailbox) QuietNotify(text string) // r.QuietNotify
     func (b *Mailbox) Deliver(text string) (DeliverState, error) // buffers up to MailboxCapacity before Bind
     func (b *Mailbox) Bind(fn func(text string) (DeliverState, error)) (refused []string)
     func (b *Mailbox) Close() []string // ends: open requests get AnswerEnded, done channels close; returns the unbound buffer
     type ApprovalRequest struct{ ID, Tool, Summary string; Payload any; Created time.Time }
     type ApprovalAnswer struct{ Outcome, By, Reason string } // Outcome: AnswerAllow/Deny/Timeout/Ended
     func (b *Mailbox) Request(req ApprovalRequest) (id string, answer <-chan ApprovalAnswer)
     func (b *Mailbox) Take(id string) (ApprovalRequest, func(ApprovalAnswer) bool, <-chan struct{}, error)
     // Withdraw removes an untaken request and reports true; a taken one stays (false).
     func (b *Mailbox) Withdraw(id, outcome string) bool
     func (b *Mailbox) Pending() []ApprovalRequest
     func (m *Manager) Mailbox(sessionID, id string) (*Mailbox, error)
     ```

     - 锁：
       - Mailbox 从不在持有 `b.mu` 时调用 Reporter，避免 `t.mu → b.mu` 反向加锁；通知另用 `notifyMu` 串行化，顺序为 `notifyMu` → `b.mu`（取文字后即放）→ Reporter；
       - 未处理请求数存在原子变量 `pending` 里，`snapshot` 读它，不拿 `b.mu`。
     - 进度：每次 `Request`、`Take`、`Withdraw`、`answer`、`Close` 之后，在 `notifyMu` 内按剩余未处理数重设 `Progress`，为 0 时清空（与通知同序）。`Describe` 不改。
     - `Reporter` 接口加 `QuietNotify(text string)`：不调 `OnNotice`，替换同一任务未取走的运行中通知。
     - `tasks.go` 接线：`Spec.Mailbox`；`finish` 调 `Close`（可重复调用）；新字段 `Info.Approvals` 取自原子计数。
  3. native `task.go` 加 `task_worker.go`：
     - enum 加 `send`、`approve`、`deny`，参数加 `message`、`request`、`reason`；
     - 新接口如下；`TaskApprovals` 为 nil 时，`approve`/`deny` 报告“没有该请求”：

     ```go
     type TaskApprovals interface {
         Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
         Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
     }
     func (t *TaskTool) SetApprovals(a TaskApprovals)
     ```

     - `send` 经 `Manager.Mailbox(...).Deliver`，按 D9 返回文字；描述写明这三个动作只作用于本会话的任务。
  4. tools：
     - `Question` 加 `Source`、`Workspace`、`Args`。
     - `worker.go`：

     ```go
     type WorkerSource struct{ TaskID, RequestID, Description, ChildSession, ParentSession string }
     type WorkerVerdict int // WorkerAllow, WorkerRuleDeny, WorkerAsk
     // Call.Arguments path values are already absolute, resolved against Cwd (D3.3).
     // One question is one layer of the main chain (asked in the chain's order).
     type WorkerQuestion struct {
         Call   api.ToolCall
         Tool   api.Tool
         Cwd    string
         Layer  string // "origin", "danger", "outside", "policy"
         Detail string // redacted: origin snippet and judge reason, danger reason, or the outside dir
         Forced bool   // task approve: the policy layer asks even when rules or auto allow
         Source WorkerSource
     }
     // WorkerReply per layer: origin allow/always(snippet); danger allow (typed yes);
     // outside read/write; policy allow/always (session rule). Deny on any layer.
     type WorkerReply string // WorkerReplyAllow, WorkerReplyAlways, WorkerReplyRead, WorkerReplyWrite, WorkerReplyDeny
     type WorkerAsker interface{ AskWorker(ctx context.Context, q WorkerQuestion) (WorkerReply, error) }
     type WorkerPolicy interface {
         DecideWorker(ctx context.Context, call api.ToolCall, tool api.Tool, cwd string) (WorkerVerdict, string)
     }
     ```

- 提交边界：
  1. tasks 与 tools；
  2. native。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t1`）：
  - `go test -race ./pkg/agentcore/tasks/ -run 'TestMailbox|TestQuietNotify' -v`，覆盖：
    - 先缓冲再 Bind，顺序不丢；Bind 与并发 Deliver 交错 100 轮，不丢不重；
    - 缓冲第 9 条返回 `ErrQueueFull`；接收方拒收的消息进 `refused`；
    - `Withdraw` 对未取走的请求返回 true，对已取走的返回 false，后者 `done` 不关闭；
    - `Close` 之后：请求得到 `AnswerEnded`；第二次 `Take` 报错；
    - `Notify` 会让并发的 `Wait` 以 `WaitUpdated` 返回；进度在请求清零后被清空；
    - `OnNotice` 回调里调 `Manager.Get`，`-race` 下不死锁；
    - 100 轮并发 `Request`，最终的通知包含全部未处理请求；
    - `QuietNotify` 不调 `OnNotice`，并替换旧通知。
  - `go test -race ./pkg/agentcore/tools/native/ -run 'TestAgentWorker|TestTaskWorker' -v`，覆盖：
    - schema 开关；参数校验；
    - 四种结束路径都带改动清单、计数、`files` 与 `cwd`；
    - 闭包 `Close` 返回的未绑定缓冲进了 `Returned`；
    - `send` 的五种返回；`approve`/`deny` 的转交。
  - 回归：`-run 'TestAgent|TestTask'` 下的既有用例不改即过。
  - 反向验证：
    - `Bind` 不在锁内移交：交错用例失败；
    - `QuietNotify` 调了 `OnNotice`：对应用例失败；
    - `Notify` 持锁调用 Reporter：死锁用例超时失败（用例自带 2 s 守卫）；
    - 去掉 `notifyMu`：并发通知用例失败。
  - 波次末：`go test -race ./pkg/...`、`go vet ./pkg/...`。
- 完成标准：测试与反向验证符合预期；`tasks.go` ≤ 890 行；`layering_test.go` 通过。
- 依赖：无。

### T2 配置键 `agents.worker`

- 文件：
  - `internal/config/`：`agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_registry_desc.go`、`settings_protected_test.go`；
  - `schema/config.schema.json`；
  - 新 `internal/cli/config_worker_test.go`。
- 动作：
  - `AgentSettings.Worker` 默认 true，由 `ReadAgentSettings` 读取；
  - 在注册表登记 `{Pattern: "agents.worker", Type: ConfigTypeBool, Writable: true, Reader: "agents", Protected: true}`；
  - 读取器、说明、受保护分类表各加一处；
  - 跑 `make schema`。
- 提交边界：一个提交。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t2`）：
  - `go test -race ./internal/config/ -run 'AgentSettings|Protected|Registry|TestConfigSchemaUpToDate' -v`；
  - `go test -race ./internal/cli/ -run TestConfigSetAgentsWorker -v`：经 `app.Run` 执行 `config set agents.worker false`。
  - 反向验证：去掉 `Protected`；不跑 `make schema`。两者都应让对应测试失败。
- 完成标准：测试与反向验证符合预期。
- 依赖：无。

### T3 personal 运行侧：收件箱交接、时钟、meta、标签、计数键

- 文件：
  - `internal/personal/`：`steer.go`、`subagent.go`、`observe.go`；
  - 新文件：`child_clock.go`、`subagent_worker.go`、`store/children.go`；
  - 测试：`steer_child_test.go`、`child_clock_test.go`、`subagent_worker_test.go`、`store/children_test.go`。
- 动作：
  1. `child_clock.go`：

     ```go
     type PausableClock struct{ /* ... */ }
     func NewPausableClock(base func() time.Time) *PausableClock
     func (c *PausableClock) Now() time.Time
     func (c *PausableClock) Pause() (resume func()) // nestable, idempotent resume
     func (c *PausableClock) Deadline(parent context.Context, d time.Duration) (context.Context, context.CancelFunc)
     ```

  2. `steer.go`：

     ```go
     func (r *Runner) preOpenSteerInbox(sessionID string)
     // takePreOpened removes a still pre-opened inbox and returns its pending steers.
     func (r *Runner) takePreOpened(sessionID string) []Steer
     func (r *Runner) SteerChild(sessionID string, msg Steer) (preStart bool, err error) // lookup and push under steerMu
     var ErrSteerClosing, ErrSteerNoInbox error
     ```

     - `openSteerInbox` 在 `steerMu` 内：遇到 `preStart` 的旧收件箱，先锁 `old.mu`，置 `closed`，再继承它的 `pending`。
     - 加锁顺序固定为 `steerMu` → `in.mu`。
     - 主会话的 `Steer` 不改。
  3. `store/children.go`：
     - `ListChildSessions(ctx, parentID)`：查询条件为 `json_extract(meta_json,'$.parent_session_id') = ?`，写法同 `events.go:45`。
  4. `subagent_worker.go`：
     - 进程内登记表：`WorkerRunning`、`RunningWorkers`；
     - meta 常量：`write_roots`、`worker_state`、`worker_seen_at`、`worker_label`；
     - 标签：在 `store/children.go` 加 `(*Store).AllocWorkerLabel(ctx, parentID, childID, prefix string) (string, error)`：
       - 在同一个写事务（`BEGIN IMMEDIATE`）里查同父会话下已有的标签，取 `prefix`（去掉 `sg_` 后的前 6 位），冲突时依次加 `-2`、`-3`…，再写进子会话 meta；
       - 写好之后不再改。
     - `func MetaWorkerRunning(sess store.Session, now time.Time) bool`：`worker_state=running`，且 `worker_seen_at` 在 5 分钟内。
  5. `subagent.go`：
     - `ChildRequest` 加 `Clock`、`Cwd`、`WriteRoots`、`OnSession`、`Heartbeat time.Duration`；`ChildResult` 加 `Returned`。
     - worker 的 meta：
       - 开始时写 `write_roots`、`worker_state=running`、`worker_seen_at`、`worker_label`；
       - 起一个心跳协程，按 `ChildRequest.Heartbeat` 刷新 `worker_seen_at`（0 表示 1 分钟；测试注入毫秒级间隔）；
       - `defer` 中，不论从哪条路径结束，都写 `worker_state=ended`、注销登记、停掉心跳。写入失败记 Warn。
     - 收件箱：
       - 建好会话后先 `preOpenSteerInbox`，再调 `OnSession`；
       - `Run` 返回后，`takePreOpened` 取回的消息并入 `out.Returned`。这条覆盖 `Run` 在开收件箱之前就返回的情况。
     - 截止与退回：
       - 有 `Clock` 时，硬截止用 `Clock.Deadline`；
       - `out.Returned` 追加 `res.ReturnedSteers`。
     - `childProgress`：
       - `tool_call` 仍转发为 `agent_progress`；
       - 有 `Cwd` 时，写工具的 `tool_call` 时刻（写入之前）用 `diffview.Call(req.Cwd, name, args)` 算出 `Change`，按 call id 暂存；对应的 `tool_result` 成功时发 `agent_change` 事件带上它，失败时丢弃。
  6. `observe.go`：
     - `agentAttrKeys` 加 `files_changed`、`shell_runs`、`steers_delivered`、`steers_returned`、`denied`、`approvals`、`cwd`。
- 提交边界：
  1. `child_clock.go`、`steer.go`、`store/children.go`，以及 `subagent_worker.go` 的登记表与标签；
  2. `subagent.go` 与 `observe.go`。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t3`）：
  - `go test -race ./internal/personal/... -run 'TestSteerChild|TestPreOpenSteer|TestPausableClock|TestRunChild|TestWorkerLabel|TestMetaWorkerRunning|TestListChildSessions|TestAgentAttrs|TestChildProgressChange' -v`，覆盖：
    - `SteerChild` 与 `openSteerInbox` 交错 100 轮：每条被接受的消息，要么在第一次请求里送达，要么出现在 `Returned`；
    - `Run` 在开收件箱前失败时，消息出现在 `Returned`；
    - 时钟：暂停期间 `Now` 不前进，暂停可嵌套，`Deadline` 在暂停时不触发；
    - meta：出错与取消两条路径也写 ended；暂停期间心跳仍在刷新；
    - 标签：前缀冲突时加 `-2`，旧标签不变；
    - `MetaWorkerRunning`：5 分钟边界的两侧；
    - 只有成功的写入才发 `agent_change`，且它的 `Change.Old`/`New` 与写入前后的内容一致（`file_write`、`file_edit`、`file_remove` 各一例）；
    - 两个子会话并发分配同前缀的标签，得到不同标签。
  - 回归：`-run 'TestSteer|TestSubAgent'` 下的既有用例不改即过。
  - 反向验证：
    - `openSteerInbox` 不锁旧收件箱：交错用例失败；
    - 去掉 `takePreOpened`：“开收件箱前失败”的用例失败；
    - 去掉 `defer` 里的 ended：取消路径的用例失败；
    - 改为在 tool_result 时才算 `Change`：内容一致的断言失败。
  - 波次末：`go test -race ./internal/personal/...`。
- 完成标准：测试与反向验证符合预期；`runner.go` 未改。
- 依赖：无。

### T4 personal 撤销与淘汰

- 文件：
  - `internal/personal/`：`undo.go`、`undo_restore.go`（两处回调各一行）、`snapshots.go`（一个字段）、`snapshot_retention.go`；
  - 新文件：`undo_worker.go`、`undo_worker_test.go`、`snapshot_retention_worker_test.go`；
  - 其他：`internal/wiring/snapshots.go`、`internal/cli/data_gc.go`、`internal/cli/undo.go`。
- 动作：
  1. `undo_worker.go`：

     ```go
     type WorkerCheckpoint struct{ Label, ChildID string; Running bool; Checkpoint } // Label from meta worker_label
     var ErrWorkerRunning = errors.New("worker is still running")
     func (u *UndoCore) WorkerCheckpoints(ctx context.Context, parentID string) ([]WorkerCheckpoint, error)
     func (u *UndoCore) UndoWorker(ctx context.Context, parentID, label string, force bool) (UndoResult, error)
     func workerRootTrusted(parent, child store.Session, root string) bool
     func SetRestoreObserver(fn func(sessionID string, paths []string))
     ```

     - `UndoWorker`：
       - worker 仍在运行（看 `WorkerRunning`）时拒绝；
       - 其余沿用 `Undo` 的冲突检查与 force。
       - 多回合的 worker 用 `<标签>.<回合序号>` 表示。
     - `annotateRoots`：子会话是 worker 时，所有根（含 `Cwd`）都只经 `workerRootTrusted` 判定。
     - 观察者：`restoreFile` 成功后回调；`deleteAbsent`（`undo_restore.go:284`）成功后也回调。
  2. 淘汰：
     - `SessionSnapshots.SetRunningCheck(fn)`；
     - `collectEligibleCheckpoints` 跳过运行中的会话；
     - `cleanupSessionLocked` 只在 `preserveTurn == ""` 时跳过，worker 自己写入时的修复照常进行。
  3. 运行判定接线：
     - wiring：`WorkerRunning(id) || MetaWorkerRunning(sess, now)`，后者经 store 查询，结果按秒缓存；
     - `data_gc.go`：先 `openCoreStore()`，再 `CleanupAll()`，判定用 `MetaWorkerRunning`；
     - `cli/undo.go`：同上。
- 提交边界：
  1. 撤销部分（`undo_worker.go`、观察者、根目录判定）；
  2. 淘汰部分与 cli/wiring 接线。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t4`）：
  - `go test -race ./internal/personal/... -run 'TestWorkerCheckpoints|TestUndoWorker|TestWorkerRootTrusted|TestRetentionSkipsRunning|TestRestoreObserver' -v`，覆盖：
    - 运行中拒绝撤销；
    - `:rw` 附加目录里的写入可以撤销，目录被移除后不可撤销；`cwd` 在已移除的附加目录里时也不可撤销；
    - 两种淘汰都跳过运行中的会话，包括只有心跳、不在本进程登记表里的会话；
    - 观察者收到恢复与删除两种结果。
  - 回归：
    - `go test -race ./internal/wiring/ -run 'TestSnapshot|TestNativeEnvSnapshot' -v`；
    - `go test -race ./internal/cli/ -run 'TestGC|TestUndo' -v`。
  - 反向验证：
    - 去掉对 `Cwd` 的根目录复核；
    - 淘汰不查运行判定；
    - 去掉 `write_roots` 判定（设计反向验证 W7 的单测部分）。
  - 波次末：`go test -race ./internal/personal/... ./internal/cli/ ./internal/wiring/`。
- 完成标准：测试与反向验证符合预期；被改的四个 personal 文件只加接线。
- 依赖：T3。

### T5a chat 审批器：抽取提问半段，新增 worker 判定与提问

- 文件：
  - `internal/wiring/`：`chat_approver.go`，新 `chat_approver_ask.go`、`chat_approver_worker_test.go`；
  - `internal/chat/`：`ask.go`，新 `ask_worker_test.go`；
  - i18n：`host.ini`。
- 动作：
  1. 原样移动 `Decide` 里 `originConfirmed` 之后的提问半段（`chat_approver.go:190-278`），成为 `askAndApply(ctx, call, tool, scope, q)`；`Decide` 改为调用它，行为不变。
  2. 新增两个方法：

     ```go
     // classifyWorker: under a.mu, policy only (rules, session rules, approval tier,
     // ClampAllow for the main workspace and for cwd); args already absolute.
     func (a *chatApprover) classifyWorker(call agentcore.ToolCall, tool agentcore.Tool, cwd string) (tools.WorkerVerdict, string)
     // askWorkerInPlace is chat's tools.WorkerAsker: one call asks one layer, with
     // the same question, options and effects as that layer of the main chain.
     // It re-runs classifyWorker before asking and after the answer: a RuleDeny
     // wins over any answer (no question, or a refusal) - rule deny is never asked.
     func (a *chatApprover) askWorkerInPlace(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)
     ```

     - 每层的问法与效果同主链：
       - `origin`：同 `originGuard.confirm`（`origin_guard.go:193-238`），允许或“本会话允许这段文字”（`ExternalOrigin.Allow`，记在**主会话**的外部来源实例上，与待确认 ⑦ 一致）；确认后跳过本调用的 `policy` 层，同 `originConfirmed`；
       - `danger`：同 `dangerGuard.confirm`，输入 yes 才放行，没有 always；
       - `outside`：同 `askOutsideDir`（`chat_approver.go:492-521`），回答 r/w 把目录加进主会话；选 w 时还把目录追加进该 worker 子会话的 `write_roots`：用 store 新增的 `AppendSessionMetaList(ctx, id, key, value)`，在 `beginWriteTx` 写事务里读出、去重、追加、写回（`PatchSessionMeta` 按键整值覆盖，不能直接用）。worker 的工具与主会话共用同一个 `*native.AddDirs`，所以新目录即时生效；
       - `policy`：走 `askAndApply` 的回答分支，always 沿用 `scope.allowAlways`（不允许时按拒绝）与 `PersistAsk` 追问；`Forced` 时即使规则或 auto 放行也问。
     - Ctrl-C（`errAskCancelled`）映射为拒绝，主回合不中止。
  3. `chat/ask.go`：
     - `q.Source != ""` 时，diff 用 `diffview.Call(q.Workspace, q.Tool, q.Args)` 计算；
     - 提示前缀为 `[worker: <描述>]`。
- 提交边界：
  1. 只做移动，既有测试不改即过；
  2. 新增的方法、chat 侧改动与测试。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t5a`）：
  - `go test -race ./internal/wiring/ -run 'TestChatApprover|TestClassifyWorker|TestAskWorkerInPlace' -v`，覆盖：
    - 三种判定：ask 模式下写调用为 Ask，auto 为 Allow，会话规则 deny 为 RuleDeny；
    - `cwd` 下的 `.git` 不放行；
    - Forced 在 auto 下仍然问；
    - 问之前已有 deny 规则：不问，直接拒绝；
    - 回答前新增了 deny 规则：允许被推翻，结果为拒绝；
    - 选 always 时写绝对路径的会话规则；受保护路径（`allowAlways=false`）上选 always 按拒绝；
    - danger 要求输入 yes；
    - origin 选“本会话允许”后记住片段，且不再问 `policy` 层；
    - outside 回答 w：目录加进主会话，且进了 worker 的 `write_roots`；回答 r：只读加入；
    - Ctrl-C 映射为拒绝。
  - `go test -race ./internal/chat/ -run TestAskWorker -v`：diff 来自调用参数。
  - 反向验证：
    - Forced 不跳过 auto；
    - 回答之后不重判规则：deny 优先的用例失败；
    - outside 批准后不加目录。
  - 波次末：`go test -race ./internal/wiring/ ./internal/chat/`、`go test ./internal/i18n/ -run TestCatalogParity`。
- 完成标准：
  - 测试与反向验证符合预期；
  - 提交 1 只有移动与调用替换；
  - `chat_approver.go` 行数下降。
- 依赖：T1。

### T5b wiring：worker 构建、判定、前台 Ask、入口开关、sugasdk

- 文件：
  - `internal/wiring/`：
    - 新文件：`runtime_worker.go`、`subagent_worker.go`（≤ 600 行）、`worker_changes.go`、`worker_judge.go`，测试 `subagent_worker_test.go`、`worker_judge_test.go`；
    - 修改：`subagent.go`、`origin_guard.go`、`runtime.go`（≤ +7）、`manifest.go`（一行）、`tool_schema_budget_test.go`。
  - `internal/cli/`：`run.go`（`wiringOptions` 中加 `Worker: wiring.WorkerOptions{Enabled: mode == "chat"}`；`OpenCLI` 调用改经包级变量 `openCLI`，+1 行）、`acp.go`（`Enabled: !readOnly`），新 `worker_entry_test.go`。
  - `pkg/sugasdk/`：`session.go`（`Enabled: opts.AllowWrite`），新 `worker_test.go`。
  - i18n：`model.ini`。
- 动作：
  1. `runtime_worker.go`（只做连线，GR108）：

     ```go
     type WorkerOptions struct {
         Enabled bool
         Origin  *tools.ExternalOrigin // ACP: session-level set
         Policy  tools.WorkerPolicy    // ACP
         Asker   tools.WorkerAsker     // ACP: the prompt's gate
     }
     func wireWorker(opts Options, sa *subAgents, agentTool *native.AgentTool, taskTool *native.TaskTool,
         chat *chatApprover, origin *tools.ExternalOrigin, judge *originJudge, allowWrite bool, settings appconfig.AgentSettings)
     ```

     - `runtime.go` 只做以下改动：
       - `Options` 加字段 `Worker WorkerOptions`（含注释 2 行）；
       - `origin` 优先取 `opts.Worker.Origin`（改写原行）；
       - `subAgents` 与 `taskTool` 各提成变量，在 `if agentSettings.Enabled` 之外声明（+2）；
       - 在 `origin`/`judge` 之后调一次 `wireWorker`（`runtime.go:634-640` 之后，+1）。
       - 完成后 `wc -l` ≤ 985。
     - `SetWorker(opts.Worker.Enabled && settings.Worker && allowWrite && !opts.ReadOnly)`；`agentTool` 或 `taskTool` 为 nil（`agents.enabled: false`、sugasdk 没有 Tasks、`tools.disabled` 去掉 `task`）时跳过对应接线，补一例。
  2. `subagent_worker.go`：

     ```go
     var workerTools = []string{"file_read", "file_list", "file_grep", "file_find", "file_symbols", "file_refs",
         "file_write", "file_edit", "file_remove", "shell_exec"}
     type workerHost struct {
         chat     *chatApprover
         policy   tools.WorkerPolicy
         asker    tools.WorkerAsker
         fallback tools.Approver        // sugasdk host Approver; nil = deny every Ask
         origin   *tools.ExternalOrigin
         judge    *originJudge          // nil for an ACP background worker (V9)
         parent   *forkHost             // late-bound parent Runner: LatestTypedRequest
         tasks    *tasks.Manager
     }
     func resolveWorkerCwd(workspace string, dirs *native.AddDirs, cwd string) (string, error) // Abs, EvalSymlinks, inside workspace/writable dirs; Windows case-insensitive
     func (s *subAgents) assembleWorker(req native.AgentRequest, cwd string, clock *personal.PausableClock, ch *workerChanges) (*personal.Runner, childModel, func(), error)
     ```

     - `RunAgent` 处理 worker：
       - 校验 `cwd`；`WriteRoots` 取 `cwd` 加可写的附加目录；
       - `PausableClock` 同时传给 `Config.Now` 与 `ChildRequest.Clock`；`ChildRequest.Cwd = cwd`；
       - 结束时 `ch.Fill(&rep)`，`rep.Returned` 由 `res.Returned` 转成文字。
     - worker 的 Runner：
       - `Workspace: cwd`；
       - 带快照器的 env；工具取 `BuildTools(env, true)` 后按白名单过滤；
       - `workerPrompt` / `workerEnvironment`；
       - 不设 `DeadlineEnv`（V5）；
       - `originObserver` 写进共享的 `origin`；
       - 用 `workerDenyTools`，`workerRefusal` 转成普通的错误结果。
  3. `worker_changes.go`：
     - `workerChanges`：记录文件与写入次数、shell 命令（`redact.Secrets` 后截断）、送达/退回的消息数、审批数、拒绝数；
     - 方法：`Text()`、`Fill(rep)`；
     - `changesRegistry`：只统计执行成功的调用。
  4. `worker_judge.go`：`workerApprover.Decide`。规则拒绝优先，之后按主链的层序逐层问（主链为 `originGuard` → `dangerGuard` → `chatApprover`，后者内部是目录外 → 策略，见 `runtime.go:640`、`chat_approver.go:128-189`）：
     1. `absArgs`：把路径参数按 `cwd` 改写成绝对路径。
     2. 白名单外的工具：白名单拒绝。
     3. 策略预判（所有工具，含只读，同 `chat_approver.go:141`、`wiring/subagent.go:209`）：chat 用 `classifyWorker`，ACP 用 `policy.DecideWorker`，sugasdk 没有这一步。RuleDeny 立刻返回规则拒绝，不生成任何问题或请求。只读工具只再经过第 7 步（目录外）和第 8 步（策略 Ask），不经第 4–6 步。
     4. 硬危险删除：规则拒绝。
     5. 外部来源层（按会话链 `[ctx 会话, parent]` 查，**只要命中就先跑裁决，已记住的片段也不例外**，同 `origin_guard.go:125-170` 的先裁决、后查记住）：裁决用父会话的 `LatestTypedRequest`（`host.parent.get()`）。allow：本层通过；deny：规则拒绝（已记住的片段同样拒绝）；ask、出错或没有裁决：ACP 与 sugasdk 一律拒绝（V11、V9，同 `origin_guard.go:158` 在查记住之前就拒绝）；chat 下已记住的片段本层通过，但不算人已确认，第 8 步照常判（同 `:162-170`），未记住的问 `origin` 层。trust 档不查这一层（同 `guardExternalOrigin`）。
     6. 非硬危险删除：chat 问 `danger` 层（输入 yes 后本调用放行，同 `danger_guard.go:79-81`，只多了第 3 步的规则预判）；ACP 与 sugasdk 拒绝（V11）；trust 档交给下一层。
     7. 目录外（chat 且主会话开启 `chat.ask_outside_dirs`）：问 `outside` 层。ACP 与 sugasdk 不问，路径交给工具自己拒绝，同主链（`askOutsideDir` 在 `a.addDirs == nil` 时直接跳过，`chat_approver.go:493`）。
     8. 策略层：预判结果为 Ask（或 sugasdk）时问 `policy` 层；第 5 步已由人确认的调用跳过本层（同 `originConfirmed`）。预判为 Allow 时放行。
     - 每次提问前暂停时钟，回答后恢复，并在锁内重判策略：变成 RuleDeny 就拒绝。任何一层回答 deny 就停止。
     - 提问的去向：
       - 前台：chat `askWorkerInPlace`；ACP `asker.AskWorker`（只会是 `policy` 层）；sugasdk `fallback.Decide`（为 nil 时拒绝）。
       - 后台：调 `forward`，把待问的层按顺序交给 T7a；本任务里 `forward` 为 nil，直接拒绝。
     - 结果分类：人拒绝、Ctrl-C、超时为 `tools.Denied`，计入拒绝上限；规则、白名单、硬危险、ACP/sugasdk 下的危险与外部来源拒绝为 `workerRefusal`。
  5. `origin_guard.go`：在 ReadOnly/AgentState 早退之前加特判，`agent{type: worker}` 的 `prompt` 与 `task{action: send}` 的 `message` 按执行类调用各查一次。
  6. `TestToolSchemaBudget` 加子测 `with_tasks_and_worker`，并更新 `agent`、`task` 的上限。
- 提交边界：
  1. 构建、工具集、`cwd`、提示、入口开关、sugasdk、计数。本提交里 worker 的审批器是全部拒绝的占位（`denyAllApprover`，写有注释），不沿用快照审批器。
  2. `worker_judge.go`、派活特判、schema 预算。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t5b`）：
  - `go test -race ./internal/wiring/ -run 'TestWorker|TestResolveWorkerCwd|TestOriginGuard|TestSubAgent|TestToolSchemaBudget' -v`，覆盖：
    - 工具集：不含 `web_fetch/web_search/agent/task`；
    - 策略：三种判定；`TestWorkerDenyWins`：有 deny 规则的写调用，即使在目录外、或命令带外部文字、或是危险命令，也被拒绝；deny 规则命中的 `file_read` 被拒绝；已记住的片段遇裁决 deny 且 `tools.approval: auto` 时被拒绝（PS4-1，反向验证：已记住的片段跳过裁决）；前台不提问、后台不生成请求（检查 `Mailbox.Pending` 为空）；
    - 逐层：chat 下“外部来源 + 策略 Ask”的调用先问 origin 层，确认后不再问 policy 层；危险命令输入 yes 后放行；
    - `TestWorkerNonChatDeny`：ACP（自动允许的 `WorkerAsker` 替身）与 sugasdk（放行一切的 Approver）下，非硬危险删除与外部来源命中（裁决为 ask）都被拒绝，且 asker/Approver 没被调用、没有审批请求；
    - 拒绝分类：人拒绝、Ctrl-C 为 `ErrDenied`，规则拒绝不是；
    - 外部来源：会话链能查到父会话读过的内容；裁决收到的是父会话的请求；没有 judge 时 chat 问、ACP 拒绝；
    - 派活内容检查；
    - 路径：问题里的路径与会话规则都用绝对路径；chat 下目录外的调用问 outside 层，ACP 下不问；
    - 危险命令：chat 非硬为问 danger 层，硬为拒绝；
    - `cwd` 校验：工作区外、符号链接、`..`、目录不存在、只读附加目录、Windows 大小写；
    - 时钟在等待期间暂停；不设 `DeadlineEnv`；计数正确；
    - schema 预算子测。
  - `go test -race ./internal/cli/ -run TestWorkerEntry -v`（GR110）：`run.go` 把 `wiring.OpenCLI` 的调用改为包级变量 `openCLI`（+1 行），测试替换它来截获 `wiring.Options` 后返回错误；经 `app.Run` 分发 `chat`、`run`、`chat --read-only`，断言只有 chat 的 `Worker.Enabled` 为 true。
  - `go test -race ./pkg/sugasdk/ -run TestWorker -v`：
    - `AllowWrite=false`：没有 worker；
    - `AllowWrite=true`：有 worker、没有 `background` 参数，Ask 交给宿主的 Approver；
    - Approver 为 nil：Ask 被拒绝。
  - 反向验证：
    - 把目录外、外部来源的 Ask 放到策略预判之前：`TestWorkerDenyWins` 失败；
    - 只读工具在预判前放行：只读 deny 用例失败；
    - ACP/sugasdk 下危险与外部来源改回 Ask：`TestWorkerNonChatDeny` 失败；
    - 改回快照审批器（W1 单测部分）；
    - 去掉父会话链（W8）；
    - 去掉危险判定（W9）；
    - 去掉 `EvalSymlinks`（`cwd` 校验）；
    - `SetWorker` 不看入口（W12）。
  - 波次末：`go test -race ./internal/wiring/ ./internal/cli/ ./pkg/sugasdk/ ./internal/chat/`。
- 完成标准：测试与反向验证符合预期；`runtime.go` ≤ 985 行；`subagent_worker.go` ≤ 600 行。
- 依赖：T1、T2、T3、T5a。

### T6 chat：检查点、撤销、`:tasks`、`:diff`

- 文件：
  - `internal/chat/`：`chat_undo.go`、`chat_commands.go`、`chat_rewind.go`、`render.go`；
  - 新文件：`chat_undo_worker.go`、`chat_undo_worker_test.go`；
  - i18n：`status.ini`、`cmd.ini`。
- 动作：
  - `:undo`：
    - `parseUndoCommand` 接受 `w:<标签>[.<序号>]`，标签格式为 6 位前缀，可带 `-N` 后缀；
    - 撤销 worker 时，`ErrWorkerRunning` 显示提示；
    - 撤销主回合时，`RunningWorkers(sessionID)` 不为空就拒绝。
  - `:checkpoints`：把 worker 的检查点并入主会话的列表，按时间排序。
  - `:rewind`：执行后列出回退点之后的 worker 检查点，并提示 `:undo w:<标签>`。
  - `:tasks`：`Info.Approvals > 0` 时显示“等待审批（N）”。
  - `:diff`（V6）：
    - 前台：`render.go` 处理 `agent_change` 事件，记入 `r.changes`，来源显示为 `[worker: <描述>]`；
    - 后台：任务结束时，从 `Labels["files"]` 读出文件列表，加一条只列文件的来源条目。
- 提交边界：
  1. `:undo` 与 `:checkpoints`；
  2. 其余。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t6`）：
  - `go test -race ./internal/chat/ -run 'TestUndo|TestCheckpoints|TestChatTasks|TestRewind|TestParseUndo|TestDiff' -v`，覆盖：
    - 标签解析，含 `-2` 后缀与 `.2` 回合序号；
    - 有 worker 运行时拒绝撤销主回合；
    - 合并后的检查点排序；
    - 等待审批的显示；
    - `:diff` 只记成功的写入，后台只列文件。
  - `go test -race ./internal/i18n/ -run TestCatalogParity`。
  - 反向验证：去掉撤销主回合前的运行检查，对应用例失败。
- 完成标准：测试与反向验证符合预期；`chat.go`、`chat_input.go` 未改；`render.go` ≤ 1000 行。
- 依赖：T1、T3、T4。

### T7a 后台审批转交

- 文件：
  - `internal/wiring/`：新 `worker_approval.go`、`worker_approval_test.go`；`runtime_worker.go`（加 `SetApprovals`）；`subagent_worker.go`（`forward` 接线）；
  - i18n：`model.ini`。
- 动作：

  ```go
  const workerApprovalWait = 30 * time.Minute
  type workerRequest struct{ Question tools.WorkerQuestion; Diff string }
  // forwardAsk files the request and waits. On the cap or ctx end it calls
  // Withdraw; only a true result ends the wait as timeout/ended, otherwise the
  // request is being asked and the wait goes on for its answer (or ctx end).
  func forwardAsk(ctx context.Context, mb *tasks.Mailbox, ev workerEvents, clock *personal.PausableClock, q tools.WorkerQuestion, wait time.Duration) (tools.WorkerReply, error)
  type taskApprovals struct {
      tasks *tasks.Manager
      ask   tools.WorkerAsker // chat: askWorkerInPlace; ACP: the prompt's gate
      wait  time.Duration
  }
  func (a *taskApprovals) Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
  func (a *taskApprovals) Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
  type workerEvents interface{ Record(name string, attrs map[string]any) } // child Runner.RecordEvent
  ```

  - 请求：
    - 用 `mb.Request` 登记；
    - `mb.Notify` 的文字列出该任务全部未处理的请求（G6），并提示使用 `task approve` / `task deny`；
    - 请求来自后台 worker 的待问层：chat 下可能有 origin、danger、outside、policy 四层；ACP 后台 worker 只有 `policy` 层；sugasdk 没有后台 worker。RuleDeny 的调用，以及 ACP 下的危险、外部来源调用，都不会走到这里。
  - `Approve`：
    1. `Take`；
    2. 用 `done` 派生 ctx，按 worker 交来的顺序逐层调 `ask.AskWorker`（origin → danger → outside → policy，`policy` 层带 `Forced: true`；origin 已确认时跳过 policy 层，但至少问一层）；任一层 deny 即停；
    3. `AskWorker` 每层问之前和回答之后各重判一次策略（T5a、T9），这期间变成 deny 的，按拒绝处理；
    4. 结果经 `answer` 送回 worker；`answer` 返回 false 或 `done` 先关闭时，结果写“worker 已结束”。
    - always 与目录外批准都作用于主会话（⑦）。
  - `Deny`：`AnswerDeny`，`By` 为 `main_agent`，带上 `reason`。
  - 等待：
    - 计时期间暂停 worker 的时钟；
    - 超时与 deny 都返回 `tools.Denied`，计入拒绝上限。
  - 事件：在子会话里记 `approval_request`、`approval_answer`，attrs 带 `parent_session_id`、`request_id`、`tool`、`outcome`、`by`；`approvals` 计数加一。
- 提交边界：
  1. `forwardAsk`、`Approve`/`Deny` 与对应单测；
  2. 事件、计数与接线。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t7a`）：
  - `go test -race ./internal/wiring/ -run 'TestForwardAsk|TestTaskApprovals|TestWorkerApproval' -v`，覆盖：
    - `auto` 下仍问人；
    - 多层请求（origin + policy）按顺序问，origin 确认后不再问 policy；某层 deny 后不再问后续层；
    - 请求发出后、`approve` 之前新增了 deny 规则：不问人，直接拒绝；
    - `TestWorkerDenyWins` 的后台版：判为 RuleDeny 的调用不生成请求；
    - 带原因的 deny；
    - 超时：`wait` 设 50ms，用例带 2 s 守卫；
    - `Take` 之后到点：`Withdraw` 返回 false，继续等回答；
    - 超时之后再 `approve`：返回“请求不存在”，不问人；
    - worker 的 ctx 结束时提问被撤下；
    - 两个并发请求都出现在通知里；
    - `task wait` 期间发出请求，wait 立即返回；
    - 时钟暂停；
    - ⑦：always 与目录外批准作用于主会话；
    - `taskTool` 为 nil 时不接线、不 panic；
    - 事件内容。
  - 反向验证：
    - approve 不强制 Ask（W3）；
    - 去掉等待上限（V1，被 2 s 守卫判失败）；
    - 超时时不调 Withdraw；
    - 回答后不重判；
    - 去掉通知（W2 单测部分）。
  - 波次末：`go test -race ./internal/wiring/ ./pkg/agentcore/...`。
- 完成标准：测试与反向验证符合预期；`runtime.go` 未改。
- 依赖：T5b。

### T7b `task send` 绑定、只读子 agent、kill

- 文件：`internal/wiring/subagent.go`（只读的后台分支传 `OnSession`）、`subagent_worker.go`（`OnSession`）、新 `worker_send_test.go`；i18n `model.ini`。
- 动作：
  - `OnSession` 里调 `refused := mb.Bind(...)`。
    - 投递体：`child.SteerChild(sid, Steer{Text: T("model.worker.parent_message", {text}), Source: "parent"})`，文字前缀为 `[来自主 agent 的消息]`。
    - 返回值映射：

      | `SteerChild` 的结果 | 返回 |
      |---|---|
      | `preStart` 为真 | `DeliverQueuedNotStarted` |
      | 其他成功 | `DeliverQueued` |
      | `ErrSteerQueueFull` | `ErrQueueFull` |
      | `ErrSteerClosing`、`ErrSteerNoInbox` | `ErrTaskClosing` |

    - `refused` 计入“未送达”。
  - 计数：送达加到 `steers_delivered`，退回的加到 `steers_returned`。
  - 只读的后台子 agent 也绑定（③），没有改动清单。
  - kill 分支在 T1。本任务只补 wiring 侧的 `Close` 用例：kill 之后挂着的请求被作废。
- 提交边界：一个提交。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t7b`）：
  - `go test -race ./internal/wiring/ -run 'TestWorkerSend|TestReadOnlySend|TestWorkerKillVoids' -v`，覆盖：
    - 回合前、回合中、回合收尾、结束后四种返回；
    - 消息带前缀进入 worker 的下一次请求；
    - 未送达的消息出现在结果里；
    - 只读子 agent 能收到；
    - kill 之后请求作废。
  - 反向验证：
    - 去掉 Bind 前的缓冲（W6 单测部分）；
    - 去掉 `Close` 作废（W11 单测部分）。
- 完成标准：测试与反向验证符合预期。
- 依赖：T7a。

### T8 写入账本

- 文件：`internal/wiring/` 下新 `write_ledger.go`、`write_ledger_test.go`；`runtime.go`（≤ +3）；`subagent_worker.go`（一行）。
- 动作：

  ```go
  type writeLedger struct{ /* mu, sessions, parentOf */ }
  func newWriteLedger() *writeLedger // tests
  func processLedger() *writeLedger  // singleton; registers personal.SetRestoreObserver once
  func (l *writeLedger) Activate(mainSession string)
  func (l *writeLedger) MarkUndone(sessionID string, paths []string)
  // main == "": partition = the call's session (main runtime); else the fixed
  // parent, and the call's session is bound as its child on first use.
  type ledgerRegistry struct{ inner registryLookup; l *writeLedger; main string; root func(ctx context.Context) string }
  ```

  - 每个路径的记录：最后写入者、写后的 SHA256 或“已删除”、序号；每个读者读到的序号（分段读也算读过）。
  - 写入检查（D7）：
    - 最后写入者是别人，且当前写入者在那之后没读过：拒绝，提示“<路径> 已被 <写入者> 改过，先读再写”。
    - 例外：文件当前不存在时一律放行，不看记录（被 shell 或外部进程删除的文件同样可以重建）。
  - `file_remove` 记为写入者删除。
  - 并发：检查、执行、记账都在 `l.mu` 内完成。
  - 激活：
    - 未激活的分区直接透传；
    - worker 开始时 `Activate(parent)`；子会话在首次调用时惰性绑定到父会话的分区。
  - 撤销：观察者回调 `MarkUndone`，把写入者记为 `undo`（删除时记“已删除”）。
  - 包装位置：主会话与 worker 各包一层，都放在 `tools.NewApproval` 的 inner 之下。
  - 分区保留到进程退出（V8）。
- 提交边界：一个提交。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t8`）：
  - `go test -race ./internal/wiring/ -run TestWriteLedger -v`，用 `newWriteLedger()`，覆盖：
    - 未激活时透传；
    - 没读就写被拒绝，读过可以写；
    - 主会话同样受约束（⑥）；
    - 同一个包装下两个会话 id 分到正确的分区；
    - 并发写 50 轮，每轮恰好一方被拒绝；
    - 被删除后由另一方重建：放行；记录为 A 写过、文件被 shell 删除后，B 可以创建；
    - 撤销删除后再建：放行；
    - 撤销恢复后：需要先读。
  - 回归：`go test -race ./internal/chat/ -run TestUndo` 不改即过。
  - 反向验证：
    - 去掉账本检查（W5 单测部分）；
    - 检查与写入不在同一把锁内：并发用例失败。
- 完成标准：
  - 测试与反向验证符合预期；
  - 没用 worker 的会话行为不变；
  - `runtime.go` ≤ 988 行。
- 依赖：T4、T5b。

### T9 ACP：会话级状态、worker 提问

- 文件：
  - `internal/acpserver/`：新 `session_state.go`、`worker_ask.go`、`worker_test.go`；`server.go`、`policy.go`（只加接线）；
  - `internal/cli/acp.go`：在 `gate.(acpserver.SessionGate)` 成立时，补上 `WorkerOptions` 的 `Origin`、`Policy`、`Asker`。
- 动作：

  ```go
  type sessionShared struct{ /* mu, origin, policy PolicyDecision, lookup, mode func() acp.SessionModeId, always */ }
  func (s *sessionShared) DecideWorker(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, cwd string) (tools.WorkerVerdict, string)
  type SessionGate interface {
      Origin() *tools.ExternalOrigin
      WorkerPolicy() tools.WorkerPolicy
      tools.WorkerAsker
  }
  func (h *permissionHook) AskWorker(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)
  ```

  - `DecideWorker`：
    - 每次判定都读当前 mode，`read_only` 时一律规则拒绝；
    - 其余按最近一次的 `policy` 加 `always` 判定；
    - 不引用已关闭运行时的资源。
  - `AskWorker`（ACP 只会收到 `policy` 层；危险与外部来源在 T5b 第 5、6 步已拒绝，目录外不问）：
    1. 问之前调 `DecideWorker`，判为 deny 就直接拒绝；
    2. 宣告 `tool_call`，id 为 `worker-<task>-<req>`（前台为 `worker-<child>-<call>`）；
    3. 发 `RequestPermission`：
       - `Title` 是原工具名；
       - `Locations` 与 `Content` 用 `q.Cwd` 计算；
       - `_meta` 带 `suga.worker: {task_id, request_id, description, child_session, parent_session}`；
       - content 里加一行来源说明；
    4. 收到回答后再判一次，deny 优先；
    5. 发 `tool_call_update`。
    - ctx 结束（`done` 关闭）时发 failed。
  - 按设计 D5，前台 worker 的 Ask 走当前 prompt 的 hook，这是设计原文，不算偏离。
- 提交边界：
  1. `session_state.go` 与 `DecideWorker`；
  2. `AskWorker` 与客户端用例。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t9`）：
  - `go test -race ./internal/acpserver/ -run 'TestWorker|TestSessionShared' -v`。测试客户端不自动允许，工厂在测试里自建（acpserver 不能导入 cli）。覆盖：
    - 后台：prompt 1 派出 worker；prompt 2 中 `task approve`，权限请求的标题是工具名，`_meta` 带来源，位置在 worker 的 `cwd` 下；允许后写入成功；
    - 前台：Ask 经当前 prompt 的 hook 发出；
    - 切到 `read_only` 后，worker 的写调用被拒绝；
    - prompt 1 关闭之后不访问已关闭的资源；
    - 请求在途时 kill：状态为 failed；
    - 请求发出后、回答前新增 deny 规则：结果为拒绝；
    - 前台、后台 worker 的非硬危险删除与外部来源命中：被拒绝，客户端收不到权限请求，任务上没有审批请求（V11）。
  - 反向验证：
    - 标题加上来源前缀：标题断言失败；
    - `DecideWorker` 用派活时的 mode：`read_only` 用例失败。
  - 波次末：`go test -race ./internal/acpserver/ ./internal/cli/`。
- 完成标准：测试与反向验证符合预期。
- 依赖：T5b、T7a。

### T10 ptye2e W1–W12 与假模型

- 文件：`test/ptye2e/` 下新 `fakellm_worker_test.go`、`chat_worker_test.go`；`fakellm_test.go`（一行）；`Makefile`（`smoke-go` 超时，最多一行，只在整包超过 30m 时改）。
- 动作：
  1. 假模型 `worker` 模式：
     - 系统提示含 `suga worker sub-agent` 的请求属于 worker；
     - `WorkerScript`、`MainScript` 给出两边的动作序列，主会话遇到“请求审批”的通知就调 `task approve`/`task deny`；
     - `WorkerWaitSend`：worker 先等一条消息再动手。
  2. 场景：顶层测试 `TestChatWorker`，子测试 W1–W12，用 vtscreen 断言屏幕；结束后用 `suga inspect trace --json` 只查已实现的键。
     - W1：询问模式下前台写文件。提示带 `[worker: …]` 与 diff；trace 有 `agent_type=worker`、`files_changed=1`。
     - W2：后台 Ask 唤醒空闲的主会话；`task approve` 问人，允许后写入成功；`approvals=1`，并有 `approval_request` 事件。
     - W3：`auto` 模式下 `task approve` 仍问人。
     - W4：两个 worker 在不同 `cwd` 下并行写入，各自的改动清单正确。
     - W5：worker 没读过就写被账本拒绝。
     - W6：`task send` 在回合前和回合中各发一次，都送达且带前缀；结束后发报错；未送达的进结果。
     - W7：`:checkpoints` 有 `w:<标签>`，`:undo` 能恢复；worker 运行中两种撤销都被拒绝；`:rw` 附加目录里的改动可以撤销。
     - W8：主会话读过外部文本后派 worker 执行其中命令，被询问（裁决关闭）。
     - W9：危险命令在前台和后台都要求输入 yes。
     - W10：`task deny` 与 3 次拒绝上限（V1）。
     - W11：kill 等审批中的 worker。之后 `approve` 返回“已结束”；通知带改动清单，且不唤醒。
     - W12：`suga run` 与 `--read-only` 下没有 worker。
- 提交边界：
  1. 假模型与 W1–W6；
  2. W7–W12。
- 验证：
  - `TMPDIR=/tmp/sgotmp/worker-t10 go test -tags ptye2e ./test/ptye2e/ -run 'TestChatWorker' -count=1 -v`。
  - 反向验证：只跑 `-run 'TestChatWorker/W<N>$'`，每个场景一次：
    - W1：改回快照审批；
    - W2：去掉请求通知；
    - W3：approve 不强制 Ask；
    - W4：`cwd` 不作为工作区；
    - W5：去掉账本检查；
    - W6：去掉 Bind 前的缓冲；
    - W7：去掉 `write_roots` 判定；
    - W8：去掉父会话链；
    - W9：去掉危险判定；
    - W10：去掉拒绝上限计数；
    - W11：去掉请求作废；
    - W12：去掉 run 的入口判断。
  - 波次末：`make smoke-go`。
- 完成标准：
  - 12 个场景通过，反向验证符合预期，`make smoke-go` 通过；
  - 文件不超过 1000 行，超了就按场景拆分。
- 依赖：T6、T7b、T8、T9。

### T11 文档同步面

- 文件：
  - `README.md`、`README.zh-CN.md`；
  - `skills/suga-guide/SKILL.md`（`:168` 子 agent 只读的说明、`:199` gofer 摘要）；
  - `skills/suga-guide/references/` 下：`config.md`（`agents.worker`）、`tools.md`（`agent` 的 worker 与 `cwd`、`task` 的三个新动作）、`chat.md`（`:checkpoints`、`:undo w:`、`:tasks`、`:diff`、提问前缀）、`gofer.md`（`task approve`、标题保持工具名、`_meta.suga.worker`、off 模式 ⑧）；
  - `docs/usage/gofer-personal-agent.md`；
  - `CHANGELOG.md` 的「未发布」。
- 动作：安全一节写明以下几点：
  - worker 的权限不超过主会话，规则拒绝不会变成审批请求；
  - ⑦：always 与目录外批准作用于主会话；
  - shell 写入不在账本保护范围内；
  - ⑧：gofer off 模式下 worker 无人审批；
  - `tasks.max_duration` 按真实时间计；
  - worker 不接收作业截止（V5）；
  - ACP 与 sugasdk 下，worker 的非硬危险删除与外部来源命中直接拒绝，与主 agent 相同；只有 chat 会问（V11）；ACP 后台 worker 没有裁决模型，外部来源命中即拒绝（V9）；
  - `agents.worker: false` 对 chat、ACP、sugasdk 都生效。
- 提交边界：一个提交。
- 验证：
  - 用 `grep` 查 `agents.worker`、`type: worker`、`task approve`、`w:<`，确认上述文件里都有对应条目；
  - 反向 `grep` `子 agent 只读|read-only sub-agent|sub-agents only read`，逐条确认没有与 worker 矛盾的说法；
  - `git diff --stat` 只有上面这些文件；文档里没有内部主机名或用户目录。
- 完成标准：文档与实现一致。
- 依赖：T6、T7b、T8、T9。

### T12 全量验证、Windows、真实模型、回写设计、合并（我执行）

- 文件：没有新的业务文件。主机脚本与输出放 `tmp/suga-z23s/`；在计划与设计文档末尾追加实施记录。
- 动作：
  1. 每波合并前审查：
     - 先看 `git diff --stat` 的删除行，检查分层、包归属、重复实现（G021–G024）；
     - grep 调用点，确认接线；
     - 行数：`runtime.go` ≤ 988，`subagent_worker.go` ≤ 600，`chat.go` 未改。
  2. 容器验证（`TMPDIR=/tmp/sgotmp/worker`）：`go test -race ./...`、`go vet ./...`、`staticcheck ./...`、`make smoke-go`。
  3. 主机验证：
     - 跑 `suga-verify`；
     - Windows：在 `tmp/suga-z23s/win/` 下 autocrlf clone，跑 `go test ./...` 与 `go test -tags ptye2e -count=1 -timeout 40m ./test/ptye2e/`。
  4. 真实模型（夹具与 `SUGA_HOME` 见“授权”）：
     - chat：主 agent 在夹具仓库里建两个 git worktree，各派一个后台 worker 修一处并跑测试；中途 `task send` 一次；处理一次审批请求；检查 trace 与改动清单。
     - acpprobe：冒烟一次，只验证链路。
     - 做不到时，在交付说明写 UNVERIFIED_REAL_ENV。
  5. 设计文档追加实施记录：V1–V11 与对应提交，不改已批准的正文。
  6. 合并：
     - 主机 job 先确认 main 干净；
     - 执行 `merge --no-ff -F <主机绝对路径> feat/worker`；
     - `is_ancestor=0` 之后：关 issue、提交 tracker 与 ledger、删除 worktree 与分支、标记 plan done。
- 验证：每步输出存进 `tmp/suga-z23s/`；`is_ancestor=0`。
- 完成标准：“目标与完成定义”全部满足；完成总结不超过 8 行。
- 依赖：T1–T11。

## 回滚与恢复

- 任务失败：在该任务的 worktree 里 `git revert`（不 reset），或丢弃任务分支重新派。
- 合并后发现问题，二选一：
  - revert 合并提交；
  - 设 `agents.worker: false`。这是受保护键，只有人能改；设置后 chat、ACP、sugasdk 都不再出现 worker。其余改动对没有 worker 的会话没有行为变化：`task send` 只是多一个动作，账本未激活时透传。
- 存储：只新增 meta 键（`write_roots`、`worker_state`、`worker_seen_at`、`worker_label`）；回滚后旧版本会忽略这些键。
- 恢复点：main `aaaa7c3a`（计划批准提交之后以那次提交为准）；删除 worktree 前确认 `is_ancestor=0`。

## 人工 Gate

1. 计划批准。批准时披露：
   - 分工：共 14 个任务，13 个由 sonnet 子 agent 完成，每个一次运行，不超过 5400 s；七个波次，W1 三个任务并行，W2–W6 各两个；T12 由我执行。
   - 偏离与新增 V1–V11，请逐项确认，重点是：
     - V1：W10 的等待超时改由单测覆盖；
     - V2：用 `worker_state`、心跳与 `worker_label` 代替设计里的 `status`；
     - V4：判定落在 `classifyWorker`，不改 `approval_policy.go`；
     - V5：worker 不接收作业截止；
     - V6：后台 worker 的 `:diff` 只列文件；
     - V9：ACP 后台 worker 没有裁决模型，外部来源命中即拒绝；
     - V11：设计 D3.1 的“都算 Ask”按用户选择 A 裁定为只在 chat 问，ACP 与 sugasdk 拒绝。
   - 设计缺口 G1–G12 的处理方式；0.4 的修订未经复核。
   - 仪式成本：
     - 设计评审两轮，报告共 530 行；
     - 计划评审已做三轮，前两轮报告共 842 行，第 3 轮 spec 报告 208 行；
     - 计划本身不超过 1150 行；
     - 批准请求用 `validate_document --companion` 的 ceremony 输出填写数字。
2. 执行请求：逐项覆盖“授权”一节列出的动作。
3. 推送、发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 | 设计反向验证 → 任务反向验证 |
|---|---|---|---|
| D1、D2 类型、开关、提示（含 sugasdk） | T1、T2、T5b | `TestAgentWorkerSchema`、`TestWorkerEntry`、sugasdk `TestWorker`、W12 | W12 → T5b、T10；`agents.worker` 受保护 → T2 |
| D3.1 主会话策略，拒绝优先，逐层问（V11） | T5a、T5b、T7a、T9 | `TestClassifyWorker`、`TestWorkerDenyWins`、`TestWorkerNonChatDeny`、`TestAskWorkerInPlace`、W1、W3 | W1 → T5b、T10 |
| D3.2 外部来源（会话链、派活检查、裁决） | T5b | `TestWorkerOriginChain`、`TestWorkerDispatchOrigin`、W8（V9） | W8 → T5b、T10 |
| D3.3、D3.4 调用方工作区、目录外、前台 Ask | T5a、T5b、T9 | `TestWorkerCallerWorkspace`、ACP locations、W1、W4 | W4 → T10 |
| D3.5 拒绝分类 | T5b、T7a | `TestWorkerJudgeDenialClass`、W10 | — |
| D4.1–D4.4 请求、approve、deny | T1、T7a | `TestForwardAsk`、`TestTaskApprovals`、W2、W3、W9、W10 | W2、W3、W9 → T7a/T5b、T10 |
| D4.3、D5 ACP | T9 | acpserver 用例 | — |
| D4.5 30 分钟上限与暂停 | T3、T7a | `TestForwardAsk`（V1）、`TestPausableClock` | W10 → T7a（V1）；T10 改为测拒绝上限 |
| D4.6、D4.7 作废与可见性 | T1、T6、T7a、T7b、T9 | `TestMailbox`、`TestWorkerKillVoids`、`TestChatTasks`、W11 | W11 → T7b、T10 |
| D6 检查点、撤销、淘汰、`:diff` | T3、T4、T6 | `TestUndoWorker`、`TestWorkerRootTrusted`、`TestRetentionSkipsRunning`、`TestDiff`、W7（V2、V3、V6） | W7 → T4、T10；⑤ → T6 |
| D7 账本 | T4、T8 | `TestWriteLedger`、W5 | W5 → T8、T10 |
| D8 改动清单、计数、事件、计时 | T1、T3、T5b、T7a | `TestAgentWorkerEndPaths`、`TestAgentAttrs`、事件用例、W1、W2、W11（V5、V10） | — |
| D9 `task send` | T1、T3、T7b | `TestSteerChild`、`TestWorkerSend`、W6 | W6 → T7b、T10 |
| D10 `cwd` | T5b | `TestResolveWorkerCwd`、W4 | `cwd` 校验 → T5b |
| ②–⑧ 细化 | T3/T5b/T7a（②）、T7b（③）、T5b（④）、T6（⑤）、T8（⑥）、T5a/T7a/T11（⑦）、T9/T11（⑧） | 对应单测与文档 | — |
| Windows、真实模型、文档、合并 | T11、T12 | 主机 job、实施记录、grep、`is_ancestor` | — |

## 完成 Gate 与剩余工作

- 完成条件：14 个任务的完成标准全部满足，已合并到本地 main 并清理，完成总结不超过 8 行。
- 剩余工作（不在本计划内）：
  - 设计“后续”中的三项；
  - CLI `suga undo` 支持 `w:<标签>`；
  - 账本分区保留到进程退出（V8）；
  - 崩溃残留的心跳最多挡住淘汰 5 分钟；
  - shell 与外部进程的写入不在账本保护范围内；
  - 后台 worker 的 `:diff` 只列文件（V6）。

## 批准记录

2026-12-02 用户原话：“批准计划 0.5；非核心的可以交给 oc-go OR cmdc 的 dsv4.1 做，减少你这边的用量消耗。”

- 回应的批准请求披露了：spec 四轮（第 3、4 轮为用户选“再评一轮”），standards 两轮 PASS；PS4-1 的修订未经独立复核；偏离 V1–V11；分工与真实模型的用量上限。
- 分工按用户的补充调整：标“核心”的 T1、T3、T5b、T7a 由 sonnet 子 agent 实施；T2、T4、T5a、T6、T7b、T8、T9、T10、T11 派 suga job（`opencode-go/deepseek-v4.1-flash` 与 `command-code/deepseek-v4.1-flash` 交替），任务书约束不变，审批与权限相关的改动逐行审查；T12 由我执行。

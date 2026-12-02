# 可写子 agent（worker）实施计划 spec 评审（第 1 轮）

- 对象：`docs/plans/2026-12-02-writable-subagent-plan.md` Draft 0.1（提交 `0ddf4ae7`）
- 输入：已批准设计 `docs/design/2026-12-02-writable-subagent-design.md` 0.6（设计固定，只判计划对设计与代码的符合度）
- 轴：spec / 可执行性（对抗性）。重点：sonnet 子 agent 照计划逐任务实施，能否一次做对、验收能否通过、是否偏离设计。
- 方法：在 HEAD `0ddf4ae7` 逐项核对计划点名的签名、类型、文件、行数、测试选择器与既有测试；对照设计 D1–D10、W1–W12、ACP 条目、细化 ②–⑧ 做可追溯性检查；推演并发与锁序。没有跑测试，没有改计划与设计。
- 结论：**BLOCKED**。3 条 CORE_BLOCKING（PS1–PS3），18 条 CORE_CORRECTIVE（PS4–PS21），6 条 NON_CORE（PS22–PS27）。

## 结论说明

- PS1：设计 D8 的 trace 字段（`files_changed`、`shell_runs`、`steers`、`denied`、`approvals`）以及“审批请求和回答记为事件”没有分配给任何任务。T10 的 W1 却要断言 trace 里有 `files_changed`，所以 T10 必然在 fail-closed 处停下。
- PS2：计划给的 `forwardAsk(..., r tasks.Reporter, ...)` 在 wiring 里拿不到 Reporter。`RunAgent(ctx, req)` 不带它，T7 的文件清单又不含 native。按计划写的签名，T7 无法实现。
- PS3：T9 与 T7 同在 W3 并行，T9 只依赖 T1、T5。但 T9 的验收用例要靠 T7 的 `task approve` 转交才能跑通，T5 留下的后台 Ask 直接返回 Denied。T9 在自己的 worktree 里通不过验收。

## 发现汇总

| ID | 级别 | 标题 | 涉及任务 |
|---|---|---|---|
| PS1 | CORE_BLOCKING | D8 trace 字段与审批事件无任务实现，W1 断言无法通过 | T1/T5/T7/T10 |
| PS2 | CORE_BLOCKING | wiring 拿不到 `tasks.Reporter`，`forwardAsk` 签名不可实现 | T1/T5/T7 |
| PS3 | CORE_BLOCKING | T9 验收依赖 T7，却与 T7 同波并行 | 波次 W3 |
| PS4 | CORE_CORRECTIVE | 预开收件箱交接有竞态，已接受的消息会丢（SR2-11） | T3 |
| PS5 | CORE_CORRECTIVE | Mailbox 没有撤回/超时作废；`Take` 不给取消信号（D4.5、D4.6、SR2-15） | T1/T7/T9 |
| PS6 | CORE_CORRECTIVE | 审批请求通知唤不醒 `task wait`（ACP 按 D2 正好在 wait） | T7 |
| PS7 | CORE_CORRECTIVE | Bind 前缓冲没有上限，交接时超出收件箱容量会丢消息 | T1/T7 |
| PS8 | CORE_CORRECTIVE | `Config.Now` 同时驱动作业截止提示，暂停时钟会让剩余时间算错 | T3/T5 |
| PS9 | CORE_CORRECTIVE | 子会话 `cwd` 这个根不再对照父会话复核（SR2-9） | T4 |
| PS10 | CORE_CORRECTIVE | 运行判定来源不对：进程内撤销被崩溃残留锁死；跨进程淘汰又看不到 | T4/T6 |
| PS11 | CORE_CORRECTIVE | 主会话账本包装把 `main` 固定在 Open 时，会话切换后分区错误 | T8 |
| PS12 | CORE_CORRECTIVE | T8 要改 chat `Options`（在 `chat.go`），计划却规定 `chat.go` 不改 | T8 |
| PS13 | CORE_CORRECTIVE | `runtime.go`（978 行）由 T5/T7/T8 三次加接线，会超过 1000 行 | T5/T7/T8 |
| PS14 | CORE_CORRECTIVE | ③ 只读后台子 agent 绑定 Mailbox 要改 `subagent.go`，T7 文件清单没有 | T7 |
| PS15 | CORE_CORRECTIVE | 设计条目漏项：`:diff` 按来源、`[来自主 agent 的消息]` 前缀、⑦ 目录外授权 | T5/T6/T7 |
| PS16 | CORE_CORRECTIVE | D8 “任何结束路径”的改动清单只覆盖完成与 kill；ACP 前台用例缺失 | T1/T9 |
| PS17 | CORE_CORRECTIVE | G9 去掉 worker 的外部来源裁决，D3.2 第 3 条落空，`typed` 成了死代码 | T5 |
| PS18 | CORE_CORRECTIVE | W10 的 e2e 超时与反向验证改写了设计“验证”节，需要明确的偏离批准 | T10 |
| PS19 | CORE_CORRECTIVE | T4 回归选择器 `TestPolicySnapshotter`、`TestDataGC` 不存在，回归检查形同空跑 | T4 |
| PS20 | CORE_CORRECTIVE | ACP `AskWorker` 的 locations/diff 按主会话 cwd 解析 worker 相对路径（D3.3） | T5/T9 |
| PS21 | CORE_CORRECTIVE | worker 检查点标签 `w:<名字>` 的取法没有定义（会话 id 是 `sg_` 随机串） | T4/T6 |
| PS22 | NON_CORE | G7 的事实不对：`markSeen` 只丢结束通知；kill 时要替换旧的请求通知 | T1 |
| PS23 | NON_CORE | 文件清单漏 `tasks/format.go`；`QuietNotify` 要写明放进 `Reporter` 接口 | T1 |
| PS24 | NON_CORE | `SteerState` 与 push 分两步，两种“已排队”可能报错 | T3/T7 |
| PS25 | NON_CORE | T7“去掉等待上限”的反向验证会挂到 go test 超时 | T7 |
| PS26 | NON_CORE | 账本进程单例：测试隔离与长生命周期 ACP 的内存 | T8 |
| PS27 | NON_CORE | 工具 schema 预算没覆盖 worker/新 task 动作；`tasks.max_duration` 按真实时间计 | T1/T5 |

## 详细发现

### PS1（CORE_BLOCKING）D8 trace 字段与审批事件没有任务实现

- 证据：
  - 设计 D8“trace”：父会话事件增加 `files_changed`、`shell_runs`、`steers`、`denied`、`approvals`；审批请求和回答记为事件，带 `parent_session_id`。
  - 计划只有文本改动清单：`AgentReport.Changes string`（计划第 181 行）、`workerChanges.Text()`（第 378-379 行）。T1、T5、T7 都没有写结构化计数，也没有审批事件。
  - 代码里没有 `files_changed`（全仓 grep 只在 `analyze.go` 有 `shell_runs`，含义是另一回事）。前台结果的元数据在 `agentResult`（`native/agent.go:243-247`）；后台在任务结束时由 `r.Count/r.Label` 写入（`agent.go:338-351`）。两处都没有计划。
  - 可追溯表 D8 一行（计划第 614 行）列了 trace，验证项却只有 `TestPausableClock`、`TestWorkerKill`、W1、W4、W11。
- 失败场景：T10 的 W1 要断言“trace 有 `agent_type=worker`、`files_changed`”（第 541 行），T10 第 540 行还要求查 `approvals`、`steers`、`denied`。没有任何实现，断言失败，实施者在 fail-closed 处停下，或者越出文件清单临时补写。
- 修复：
  1. 在 T1 写明：`AgentReport` 增加结构化计数（`FilesChanged`、`ShellRuns`、`SteersDelivered/Returned`、`Denied`、`Approvals`）；`agentResult` 写进 metadata，`startAgentTask` 用 `r.Count` 写进任务结束事件。
  2. 在 T5、T7 写明：由 `workerChanges` 填这些计数；审批请求与回答经 `personal` 现有的事件记录写进子会话，attrs 带 `parent_session_id`。
  3. 给每项加单测，并补进可追溯表。

### PS2（CORE_BLOCKING）wiring 拿不到 `tasks.Reporter`，`forwardAsk` 不可实现

- 证据：
  - `tasks.Reporter` 只在 `RunFunc` 闭包里可得（`tasks.go:107-111`、`agent.go:331`）。
  - `SubAgents.RunAgent(ctx, req)`（`agent.go:73-78`）只收 `AgentRequest`。计划只给它加了 `Cwd`、`Mailbox`（第 173-175 行），没有 Reporter，也没有通知函数。
  - T7 的 `forwardAsk(ctx, mb, r tasks.Reporter, ...)`（第 452 行）要调 `r.Notify`（第 462 行）。T7 的文件清单（第 440 行）不含 `native/agent.go`，而计划规定“只改本任务列出的文件”（第 122 行）。
  - 后台任务的 ctx 来自 `context.Background()`（`tasks.go:300`），不能从 ctx 取回 Reporter。
- 失败场景：T7 实施者要么越权改 T1 的 native 文件，要么停下。D4.1 的通知、G6 的“列出全部未处理请求”都落不了地。
- 修复：在 T1 定一种通道，二选一：
  - `Mailbox` 持有通知入口：`startAgentTask` 在 `Run` 闭包里调 `mb.attach(r)`，`Mailbox` 提供 `Notify(text)`，内部转给 `r.Notify` 加 `r.Progress`（见 PS6）；
  - 或者 `AgentRequest` 加 `Notify func(string)`，在闭包里赋值。

  写进 T1 的签名块与测试，再改 `forwardAsk` 的签名。

### PS3（CORE_BLOCKING）T9 的验收依赖 T7，波次却把两者并行

- 证据：
  - 波次 W3 是 T7 ∥ T8 ∥ T9（第 154 行）；依赖只写了“T9 依赖 T1、T5”（第 158 行）。
  - T9 的验收（第 529 行）：“prompt 2 中主 agent `task approve` → 权限请求标题等于原工具名…回答允许后 worker 写入”，并且要验证在途 kill。
  - 这需要 T7 的 `taskApprovals`、`forwardAsk`、`SetApprovals` 接线。T5 留下的后台 Ask 是 `tools.Denied("后台审批转交未接线")`（第 406 行）；T9 的 worktree 从 W2 之后的 `feat/worker` 切出，里面没有 T7 的代码。
- 失败场景：T9 的核心用例在它自己的分支上必然失败，反向验证“标题加来源前缀”也无从做起。
- 修复（任选其一）：
  - T9 依赖 T7，排在 T7 合入之后开工；
  - 把 T9 拆开：T9a（`session_state`、`DecideWorker`、`AskWorker` 用直接调用的单测）留在 W3，T9b（task approve 端到端 ACP 用例）放进 W4。

  同时更新可追溯表与人工 Gate 的并行披露。

### PS4（CORE_CORRECTIVE）预开收件箱交接有竞态，已接受的消息会丢（SR2-11）

- 证据：
  - `Runner.Steer` 在 `steerMu` 下取出收件箱指针，释放锁之后才在 `in.mu` 下 `push`（`steer.go:233-238`、`:95-112`）。
  - 计划 G5 与 T3 只写了“`openSteerInbox` 在同一把 `steerMu` 内继承预开收件箱的待送消息”（第 137、308 行）。
- 失败场景：
  1. Deliver 线程在 `steerMu` 下拿到预开收件箱的指针并释放锁；
  2. worker 回合开始，`openSteerInbox` 在 `steerMu` 下复制旧的 `pending`，然后替换收件箱；
  3. Deliver 线程再 `push` 进旧收件箱。

  结果：`push` 返回 accepted，`task send` 报“已排队”，消息却永远送不到，也不在 `Returned` 里。这正是 SR2-11 要防的情形。T1 的“Bind 与并发 Deliver 交错”只测 Mailbox 层，测不到这一处。
- 修复：
  - `openSteerInbox` 在 `steerMu` 内对旧收件箱加 `old.mu`，置 `closed`（或 `replaced`）并移走 `pending`；
  - `Steer` 遇到 `replaced` 的收件箱时重新查表再 push；也可以让 `push` 在 `steerMu` 下完成。
  - T3 加并发用例：100 轮 Steer 与 `openSteerInbox` 交错，消息不丢不重；反向验证去掉 `old.mu`。

### PS5（CORE_CORRECTIVE）Mailbox 没有撤回或超时作废；`Take` 不给取消信号

- 证据：
  - Mailbox API（第 216-221 行）只有 `Request`、`Take`、`Pending`、`Close`，没有按 id 撤回。
  - `forwardAsk` 的超时、ctx 结束分支（第 466 行）只返回 `Denied`，请求仍留在 `reqs` 里，`Pending()` 和 `Info.Approvals` 仍然计数，直到任务 `finish` 才 `Close`。
  - `Take` 只返回 `(req, answer func, err)`（第 219 行），没有完成或取消通道。
  - T9 要求“请求在途时 ctx 结束（worker 被 kill）→ 发 failed”（第 527 行）。但 `task approve` 的 ctx 是主 prompt 的回合 ctx，kill worker 不会取消它。
- 失败场景：
  1. 超时后 worker 已收到“等待审批超时”并继续运行。主 agent 再 `task approve`，`Take` 成功，人被问到并回答允许，`answer` 返回 true，主 agent 和人都以为放行生效了，worker 其实早已按拒绝处理。这违背 D4.5。
  2. 在途 kill 时 ACP 的权限请求不会结束，SR2-15 的 failed 用例无法实现。
  3. 已被 `Take` 的请求是否还会到 30 分钟超时，计划没写；人正在回答时超时，回答也会落空。
- 修复：
  - Mailbox 加 `Withdraw(id, outcome)`。`forwardAsk` 每个退出分支都撤回；撤回后 `Take` 返回 `ErrRequestUnknown`，`answer` 返回 false。
  - `Take` 另返回 `done <-chan struct{}`（请求撤回或 Mailbox 关闭时关闭）。`Approve` 用它派生 ctx 去问人，chat 撤下提问，ACP 发 failed。
  - 写明请求被 `Take` 后计时停在“正在问人”，30 分钟上限只对没人处理的请求计。
  - 单测各补一例。

### PS6（CORE_CORRECTIVE）审批请求通知唤不醒 `task wait`

- 证据：
  - `Manager.Wait` 只在 `t.done` 或 `updated` 时返回（`tasks.go:604-619`）。`updated` 只由 `Progress` 关闭（`tasks.go:527-539`）；`Notify` 不唤醒 Wait。接口注释写明的用法是“Count, Notify, then Progress”（`tasks.go:88-90`）。
  - 设计 D2 要求 ACP 下在同一个 prompt 里 `task wait`；计划第 462 行只写了 `r.Notify`。
- 失败场景：ACP（以及 chat 回合内）主 agent 正在 `task wait` worker 时，worker 发出审批请求。wait 要等到超时（默认 30 s，最长 `ShellTimeoutMax`）才返回，期间 worker 卡着等审批。W2 的假模型如果用 `task wait`，用例时间会变长或不稳定。
- 修复：通知之后调用 `r.Progress("awaiting approval (N)")`，`task wait` 以 `WaitUpdated` 返回并带出通知文字。T7 加用例：`task wait` 期间发请求，wait 立即返回并含请求 id。

### PS7（CORE_CORRECTIVE）Bind 前缓冲没有上限，交接时超出收件箱容量

- 证据：
  - `Mailbox` 字段只有 `buf []string`（第 197 行），没有容量；`ErrQueueFull` 只在 `TestTaskWorkerSend` 里出现。
  - 收件箱容量是 `steerCapacity = 8`（`steer.go:25`），超出时 `push` 返回 `ErrSteerQueueFull`（`steer.go:108-110`）。
- 失败场景：worker 开回合前连续 `task send` 10 条，每条都返回“已排队（尚未开始）”。Bind 交接时第 9、10 条进不了收件箱，计划没说怎么处理，消息就丢了。
- 修复：Bind 前的缓冲容量设为与 `steerCapacity` 相同，超出时 `Deliver` 返回 `ErrQueueFull`；或者交接失败的消息进 `Returned`。补单测。

### PS8（CORE_CORRECTIVE）`Config.Now` 也驱动作业截止提示

- 证据：
  - `personal.New` 用 `runner.clock()` 构造 `newDeadlineState(cfg.DeadlineEnv, ...)`（`runner.go:526`）；`deadlineState.hint` 用 `s.now()` 与环境变量给出的绝对截止时间比较（`deadline.go:119-130`）。
  - worker 的 Runner 沿用 `DeadlineEnv: s.deadlineEnv`（`wiring/subagent.go:235`），计划又把 `PausableClock.Now` 注入 `Config.Now`（第 382 行）。
- 失败场景：gofer job 里设了 `run.deadline_env`。worker 等审批 20 分钟后，`Now()` 比真实时间慢 20 分钟，提示词告诉模型还剩的时间多了 20 分钟，可能超过作业截止。`runner.go` 不能改（第 125 行），无法只给 limitHook 换时钟。
- 修复：二选一并写进“设计缺口的处理”：
  - worker 的 Runner 不设 `DeadlineEnv`，作业截止只由主会话把关；
  - 接受这一偏差，列为已知残余，并在人工 Gate 披露。

  T3/T5 用例写明所选行为。

### PS9（CORE_CORRECTIVE）子会话 `cwd` 这个根不再对照父会话复核（SR2-9）

- 证据：
  - 设计 D6：每个根目录在撤销时仍须位于主会话工作区或 `:rw` 附加目录之内。
  - 计划：只有 `snapshotRootStatus` 不信任的根才再经 `workerRootTrusted`（第 342 行）。
  - `snapshotRootStatus` 遇到 `SameDir(root, session.Cwd)` 直接判为可信（`undo.go:292-294`），worker 子会话的 `Cwd` 就是 worker 的 `cwd`（`runner_sessions.go:152`）。
- 失败场景：worker 的 `cwd` 在一个 `:rw` 附加目录里，人后来移除了这个附加目录。`:undo w:<名字>` 仍按子会话 `Cwd` 判为可信，向已不再授权的目录写回文件。
- 修复：子会话是 worker 时，所有根（包括 `Cwd`）都要经过 `workerRootTrusted`。`TestWorkerRootTrusted` 加“`cwd` 位于已移除的附加目录”一例，反向验证覆盖它。

### PS10（CORE_CORRECTIVE）运行判定来源不对

- 证据：
  - G4 与 T4：`WorkerCheckpoints.Running = WorkerRunning(id) || meta worker_state=running`（第 136、340 行）；`UndoWorker` 运行中返回 `ErrWorkerRunning`。
  - wiring 的淘汰判定只用进程内的 `personal.WorkerRunning`（第 343 行）。
  - 设计 D6 的淘汰依据是“`status=running` 的子会话”（持久状态）。
- 失败场景：
  1. 进程崩溃后 meta 残留 `running`，这个 worker 的 `:undo w:<名字>` 永远返回“仍在运行”。计划只把“快照不被淘汰”列为残余（第 637 行），没提撤销被锁死。
  2. 两个 suga 进程共用 `SUGA_HOME`（chat 加 ACP）：进程 B 的 `CleanupAll`（`snapshot_retention.go:336-386`）看不到进程 A 正在运行的 worker，会淘汰它的检查点。
- 修复：
  - 进程内的撤销判定以登记表为准；meta 为 `running` 但登记表没有时，再看子会话锁（`process.AcquireSessionLock` 能拿到即视为已崩溃）。
  - wiring 的淘汰判定用“登记表 || （meta running 且子会话锁被占用）”。
  - 残余项改写成实际行为，补单测。

### PS11（CORE_CORRECTIVE）主会话账本包装把 `main` 固定在 Open 时

- 证据：`ledgerRegistry{...; main string; root string}`（第 490 行）。主运行时在会话选定之前就已 Open；chat 的 `:new` 或切换会话、ACP 一个运行时服务多个调用，主会话 id 都只能从 ctx 取（`api.SessionIDFrom`）。
- 失败场景：chat 中 `:new` 之后，主会话的写入记进旧分区；或者 Open 时 `main=""`，主会话的写入始终不受约束，违背 ⑥。
- 修复：主运行时的包装按调用时的 `api.SessionIDFrom(ctx)` 取分区；worker 的包装固定为父会话 id。`TestWriteLedger` 加“同一个包装、两个会话 id”一例。

### PS12（CORE_CORRECTIVE）T8 要改 chat `Options`，计划却规定 `chat.go` 不改

- 证据：chat 的 `type Options struct` 在 `internal/chat/chat.go:49`。T8 要加 `Options.OnFilesRestored`（第 478 行）；范围一节写明 `chat.go`（962 ⚠）不改（第 37 行），T5、T6 的完成标准也要求它未改。fail-closed 规则（第 145 行）会让 T8 停下。
- 修复：授权 T8 在 `chat.go` 的 `Options` 加一个字段（写明行数增量）；或者把回调放进已有的、可从 chatState 取到的 wiring 句柄，只改 `chat_undo*.go`。

### PS13（CORE_CORRECTIVE）`runtime.go` 会超过 1000 行

- 证据：`internal/wiring/runtime.go` 978 行，`Options` 结构体也在里面（`runtime.go:29`）。
  - T5：4 个 `Options` 字段及注释、`origin` 选择、`SetWorker`、`subAgents` 的两个新字段与 `workerHost` 构造（第 356 行）；
  - T7：`SetApprovals` 一行；
  - T8：主注册表包装。

  合计约 20–30 行，余量只有 22 行。只有 T5 的完成标准写了“不超过 1000 行”。
- 修复：worker 相关的 `Options` 字段归入一个定义在 `subagent_worker.go` 的 `WorkerOptions` 结构体，`runtime.go` 里只放一行 `Worker WorkerOptions`；`workerHost` 由 `newWorkerHost(...)` 构造。T7、T8 也写明 `runtime.go` 的行数上限。

### PS14（CORE_CORRECTIVE）③ 只读后台子 agent 绑定 Mailbox 要改 `subagent.go`

- 证据：只读类型的 `RunChild` 调用在 `wiring/subagent.go:95-99`；T7 写了“只读后台子 agent 同样绑定（③）”（第 467 行），但 T7 的文件清单只有 `worker_approval.go`、`subagent_worker.go`、`runtime.go`、i18n（第 440 行）。T5 改 `subagent.go`，却只做分流。
- 修复：T7 文件清单加 `wiring/subagent.go`（只读分支传 `OnSession`），或者把这部分归到 T5，并在 W3 冲突约定里写明。

### PS15（CORE_CORRECTIVE）设计条目漏项

- `:diff`：设计 D6 最后一条要求 worker 的写入在 `:diff` 里按来源显示，后台 worker 的写入在它结束时计入。`:diff` 在 `internal/chat/diff.go:14`、`:154`。计划没有任务覆盖，可追溯表也没有这一行。
- D9 前缀：worker 的下一次请求要带 `[来自主 agent 的消息] …`。`SteerMessage` 原样用 `s.Text`（`steer.go:281-285`）。计划第 467 行只写 `Steer{Source: "parent"}`，没写前缀，也没有断言。
- ⑦ 与 D3.3：⑦ 的“批准访问目录外，作用于主会话”与 D3.3 的“目录外询问用绝对路径”。T5 的判定顺序（第 404 行）没有 `askOutsideDir`，T7 只覆盖“总是允许”。worker 触发的目录外访问是问人还是直接拒绝，计划没写。
- 修复：分别补进 T6（或 T5，`diff.go`）、T7、T5 的动作与用例，并在可追溯表加行。如果决定不做，返回设计 Gate。

### PS16（CORE_CORRECTIVE）“任何结束路径”只覆盖了完成与 kill；ACP 前台用例缺失

- 结束路径：
  - 证据：`startAgentTask` 的失败分支用的是 `r.Notify(fmt.Sprintf("agent %q failed: ..."))`（`agent.go:366`），不经过 `agentNotice`。计划只说 `agentResult`、`agentNotice` 在非空时附上改动清单，另加 kill 分支（第 180-181 行）。设计 D8 要求完成、超时、kill、出错四种都写；`tasks.max_duration` 到时（TimedOut）也走失败分支。
  - 修复：失败分支和输出文件也附上 `Changes`。T1 加“失败与超时路径含改动清单”的用例。
- ACP 前台用例：
  - 证据：可追溯表 D3.4 一行写了“ACP 前台用例”（第 603 行），T9 的验收（第 529 行）没有这个用例。
  - 修复：T9 加一例：前台 worker 的 Ask 经当前 prompt 的 hook 发出，标题为原工具名。

### PS17（CORE_CORRECTIVE）G9 去掉 worker 的外部来源裁决

- 证据：
  - 设计 D3.2 第 3 条：worker 里裁决模型用的“用户请求”取父会话的 `LatestTypedRequest`，说明设计预期 worker 会用裁决模型。
  - 计划 G9 规定 worker 不调裁决模型（第 141 行），T5 却仍设 `api.WithTurnPrompt(ctx, host.typed(...))`（第 407 行）。`TurnPromptFrom` 唯一的消费者是裁决模型（`origin_guard.go:127`），所以这行是死代码。
  - ACP 下，后台 worker 拿着 prompt 1 运行时的 `typed`，那时它的 Runner 与 store 已经关闭（`server.go:371`）。
- 判断：命中一律 Ask，比设计更保守，但计划声称“均不改变设计语义”，这里实际删掉了设计的一条机制。
- 修复（二选一）：
  - 在人工 Gate 显式披露为偏离设计，并删掉 `typed`；
  - 用会话级（ACP 为 `sessionShared` 持有）的裁决模型实现设计。

### PS18（CORE_CORRECTIVE）W10 改写了设计“验证”节

- 证据：
  - 设计 W10：“`task deny` 和等待超时（测试把上限调短）都让 worker 收到拒绝”；反向验证 W10 为“去掉等待上限”。
  - 计划 T10 把等待超时移出 e2e（第 550 行），反向验证 W10 改为“去掉拒绝上限计数”（第 555 行）。可追溯表仍写“反向验证 W1–W12 | T10”（第 619 行），像是照设计全部覆盖。
- 修复：在“设计缺口的处理”加一条，写明这是对已批准验证节的偏离（单测替代、反向验证换项），人工 Gate 第 1 条请用户明确批准；可追溯表 W10 一行如实标注。

### PS19（CORE_CORRECTIVE）T4 的回归选择器不存在

- 证据：
  - `internal/wiring` 没有 `TestPolicySnapshotter*`，现有的是 `TestSnapshot*`、`TestNativeEnvSnapshotConfiguration`；
  - `internal/cli` 没有 `TestDataGC*`，现有的是 `TestGCCommand`、`TestGCReport*`。
  - T4 第 346 行“不改即过”的检查实际上一个测试都不跑，空跑也会“通过”。
- 修复：改成 `-run 'TestSnapshot|TestNativeEnvSnapshot'` 与 `-run 'TestGC|TestUndo'`，并要求输出不含 `no tests to run`（T2 已有这条要求）。

### PS20（CORE_CORRECTIVE）ACP `AskWorker` 按主会话 cwd 解析 worker 相对路径

- 证据：`permissionHook` 用 `toolLocations(h.cwd, call.Arguments)`、`toolDiff(h.cwd, ...)`（`policy.go:162-163`），`h.cwd` 是主会话的 cwd。计划 T9 写“`Kind`、`Locations`、`Content`（diff 用绝对路径）照常”（第 527 行），没有说明用 `q.Cwd`，或者先把 `Call.Arguments` 改写成绝对路径。chat 侧 `askAndApply` 用 `scopeFor` 记会话规则时也有同样的前提。
- 失败场景：worker 的 `cwd` 是 `wt-a/`，调用 `file_edit{path: "x.go"}`。权限请求里显示主工作区的 `x.go` 和它的 diff，人批准的对象与实际写入的文件不一致，违背 D3.3。
- 修复：在 T1 的 `WorkerQuestion` 写明 `Call.Arguments` 的路径参数已按 `Cwd` 改写成绝对路径（由 T5 的 `classifyWorker` 前一步完成）；T9 断言 locations 与 diff 的路径在 worker 的 `cwd` 之下。

### PS21（CORE_CORRECTIVE）`w:<名字>` 的取法没有定义

- 证据：设计的例子是 `w:002-3k`；计划写的是 `"w:<child short name>"`（第 327 行），T6 测试解析 `w:002-3k`。实际会话 id 是 `sg_` 加 12 位随机字符（`personal/ids.go:25`），代码里没有“子会话名”或“短名”。
- 失败场景：T4 与 T6 各自发明一种取法，或者短名冲突后编号不唯一，“编号稳定”的验收无法判定。
- 修复：在 T4 定义取法，例如去掉 `sg_` 后取前 6 位，同父会话下冲突时延长到唯一，再加多回合 `.<序号>`。T6 的解析用例照此改写。

### PS22（NON_CORE）G7 的事实不对；kill 时应替换旧的请求通知

- `markSeen` 只删 `text == ""` 的结束通知（`tasks.go:650-660`），运行中的 `Notify` 通知不会被丢。agent 任务是 `NoEndNotice: true`（`agent.go:330`），kill 本来就不经 `finish` 的 `OnNotice`。所以 `QuietNotify` 真正要解决的只是“不调 `OnNotice`”。T1 的反向验证“`markSeen` 丢弃 quiet 通知”检验的是一个不存在的风险，应改为“`QuietNotify` 调了 `OnNotice`”。
- `QuietNotify` 还应像 `Notify` 一样替换同一任务挂着的审批请求通知，否则 kill 之后主 agent 还会读到过期的“请求审批”。

### PS23（NON_CORE）文件清单与接口声明

- `Describe` 在 `pkg/agentcore/tasks/format.go:13`，不在 `tasks.go`，T1 文件清单要补上。
- `QuietNotify` 要供 native 经 `r` 调用，应写明加进 `tasks.Reporter` 接口。现有实现只有 `tasks.reporter`，测试里没有其他实现，影响面小。

### PS24（NON_CORE）`SteerState` 与 push 分两步

先查状态再 push，回合可能恰好在两步之间开始，返回“已排队（尚未开始）”而实际已送达。建议由 `Steer` 或 `push` 在同一把锁里返回状态。

### PS25（NON_CORE）T7 的反向验证会挂到 go test 超时

去掉等待上限后，用例会一直阻塞到 go test 默认 10 分钟超时才 panic。用例里应自带 `time.After` 守卫，以“2 s 内未收到超时拒绝”判失败。

### PS26（NON_CORE）账本进程单例

- `processLedger()` 是全局状态，并行测试会互相污染。建议提供 `newWriteLedger()` 给测试用，生产代码才取单例。
- 会话分区从不释放，长生命周期的 ACP 进程会逐渐增长。可以在会话关闭或任务全部结束时清理。

### PS27（NON_CORE）schema 预算与任务时长

- `TestToolSchemaBudget` 用 `OpenCLI` 且不带任务管理器（`tool_schema_budget_test.go:70`），worker 默认开启后 chat 的 `agent`（D2 五条加 `cwd`）与 `task`（三个动作、三个参数）的固定前缀增长没有被度量。建议加一个带 Tasks 与 Worker 的预算子测，按该文件注释的流程重测上限。
- 等审批期间 `tasks.max_duration`（默认 2 h，`tasks.go:56`）按真实时间计，不会暂停。建议在安全与运维一节写明这一点。

## 可追溯性核对

| 设计条目 | 结论 |
|---|---|
| D1、D2、D10 | 覆盖（T1、T2、T5）；sugasdk 的 `Approver` 为 nil 时一律拒绝，建议写进 T5 用例 |
| D3.1、D3.5 | 覆盖 |
| D3.2 | 部分覆盖：裁决模型被 G9 去掉（PS17） |
| D3.3 | 部分覆盖：ACP locations/diff（PS20）、目录外询问（PS15） |
| D3.4 | chat 覆盖；ACP 前台缺用例（PS16） |
| D4.1 | 无法实现（PS2）；`task wait` 唤醒（PS6） |
| D4.2 | 覆盖（W3、W9） |
| D4.3 | 覆盖，但依赖 PS3 |
| D4.4 | 覆盖 |
| D4.5 | 超时后请求不作废（PS5）；e2e 偏离（PS18） |
| D4.6 | 在途取消不可实现（PS5） |
| D4.7 | 覆盖 |
| D5 | 覆盖，依赖 PS3 |
| D6 | 根目录复核（PS9）、运行判定（PS10）、标签（PS21）、`:diff` 缺失（PS15） |
| D7 | 分区（PS11）、chat 回调（PS12） |
| D8 | trace 缺失（PS1）、结束路径（PS16）、作业截止（PS8） |
| D9 | 交接竞态（PS4）、容量（PS7）、前缀（PS15） |
| W1–W12 | W1 受 PS1 阻断；W10 偏离（PS18）；其余有对应任务 |
| ACP 条目 | 依赖 PS3、PS5、PS20 |
| ② | 覆盖（PS8 是附带影响） |
| ③ | 文件清单缺口（PS14） |
| ④ | 覆盖 |
| ⑤ | 覆盖（G10 核实成立：`rewind_target.go:196-206`） |
| ⑥ | 覆盖，依赖 PS11 |
| ⑦ | 目录外部分缺失（PS15） |
| ⑧ | 覆盖（文档） |

## 已核实无问题的点

- 分层：新契约放在 `pkg/agentcore/tools`、`tasks`、`native`，都只引用 `pkg` 内的包，不依赖 `internal/*`。
- `tools.NewApproval` 的 inner 是接口（`approval.go:122-125`），可以插入账本包装。
- `nativeEnvWithSnapshot`（`capabilities.go:459`）、`PatchSessionMeta`（`store/sessions.go:199`）、`DenialLimit=3`（`denial.go:16`）都存在。
- ACP SDK 的 `RequestPermissionRequest.Meta` 存在（acp-go-sdk v0.20.0）。
- 子会话 `Cwd` 由 Runner 的 `Workspace` 写入（`runner_sessions.go:152`），G3 成立。
- `openSteerInbox` 在 `steer.go`，不在 `runner.go`，所以“`runner.go` 不改”可行（但见 PS4）。
- `limitHook` 的软截止确实取 `r.clock()`（`runner.go:865-868`）。
- 文件行数：除 PS13 外，其余触及的文件增量后都在 1000 行以内（`tasks.go` 860、`fakellm_test.go` 862、`settings_registry.go` 819）。
- W1 与 W2 内的文件不相交；W3 中 T7、T8 共用 `runtime.go` 与 `subagent_worker.go`，计划已写明由协调者合并。

# 可写子 agent（worker）实施计划 spec 评审（第 2 轮）

- 对象：`docs/plans/2026-12-02-writable-subagent-plan.md` Draft 0.2（提交 `5e0abdc2`）
- 输入：已批准设计 `docs/design/2026-12-02-writable-subagent-design.md` 0.6（设计固定）；第 1 轮报告 `spec-review.md`（PS1–PS27）
- 轴：spec / 可执行性（对抗性），第 2 轮。
- 方法：
  - 逐项核对 PS1–PS27 在 0.2 的处理，对照 HEAD 代码；
  - 检查 0.2 新增机制：`Mailbox.Attach/Withdraw/Take(done)`、`Runner.SteerChild` 与 `openSteerInbox` 继承、`SetRestoreObserver`、`AgentReport` 计数与 `agentAttrKeys`、按 ctx 会话分区的账本、`runtime_worker.go` 接线、`worker_started_at`；
  - 检查波次与依赖、同波文件冲突、提交边界、`-run` 选择器、⚠ 文件行数（`wc -l`）、各任务能否在所列文件内完成；
  - 核对偏离表 V1–V8 是否完整。
  - 没有跑测试，没有改计划与设计。
- 结论：**BLOCKED**。新发现 15 条：1 条 CORE_BLOCKING（PS2-1），9 条 CORE_CORRECTIVE（PS2-2–PS2-10），5 条 NON_CORE（PS2-11–PS2-15）。第 1 轮 27 条中 21 条 CLOSED、6 条 PARTIAL、0 条 OPEN。

## 结论说明

- PS2-1：T5b 的 worker 判定把“目录外”“外部来源”的 Ask 排在策略判定之前，并写明“allow/always 放行”。照此实现，被规则拒绝的调用只要同时在目录外或命中外部来源，就会变成 Ask。在后台，`task approve` 的强制 Ask 又不看规则，人一批准就执行。主会话里 `askOutsideDir` 批准之后、外部来源确认之后，仍然要过 `policy.Decide`（`chat_approver.go:131-165`），所以 worker 的权限超过了主会话。这违背设计 D3.1 与“安全 1”（权限上限）。
- 其余 PS1–PS3 三条阻断项已关闭。

## 第 1 轮发现的处理核对

| ID | 状态 | 证据 |
|---|---|---|
| PS1 | CLOSED | 计划 T1 动作 1（第 385-402 行）定义六个计数，前台进 metadata，后台用 `r.Count`。T3 动作 6 把这些键加进 `agentAttrKeys`（`observe.go:539`）。T7a 用 `RecordEvent` 记审批事件（`observe.go:590` 存在）。后台计数经 `recordTaskEnd`（`wiring/tasks.go:36`、`personal/tasks.go:195`）进 trace。键名差异见 PS2-10 |
| PS2 | CLOSED | `Mailbox.Attach(r)` 在 `Run` 闭包开头调用（第 395 行）。`startAgentTask` 的闭包结构（`agent.go:323-372`）允许这样做。锁序问题见 PS2-2 |
| PS3 | CLOSED | T9 依赖 T7a（第 1121 行），W5 与 T7b 并行；Gate 第 1 条已同步 |
| PS4 | CLOSED | `SteerChild` 在 `steerMu` 内查表并 push；`openSteerInbox` 在 `steerMu` 内锁旧收件箱、置 `closed`、移走 `pending`（第 589-603 行）。现有 `Steer` 先放锁再 push（`steer.go:233-238`），新函数避开了这一点。提前返回的路径见 PS2-4 |
| PS5 | PARTIAL | `Withdraw`、`Take` 返回 `done` 已加（第 445-452 行）。“请求被 Take 后不超时”（第 965 行）在给定 API 下不能原子实现，见 PS2-3 |
| PS6 | CLOSED | `Mailbox.Notify` 先 `r.Notify` 再 `r.Progress`（第 423-424 行）；`Wait` 在 `updated` 上返回并取走运行中通知（`tasks.go:634-637`）。残留进度见 PS2-11 |
| PS7 | CLOSED | `MailboxCapacity = 8`，与 `steerCapacity`（`steer.go:25`）一致 |
| PS8 | CLOSED | V5：worker 不设 `DeadlineEnv`；T5b 有 `TestWorkerNoDeadlineEnv`。`Config.Now` 只被 `runner.go:526`、`:866` 使用，去掉 DeadlineEnv 后只剩 `limitHook` |
| PS9 | CLOSED | T4：worker 的所有根（含 `Cwd`）都经 `workerRootTrusted`，有对应用例和反向验证（第 660、675、685 行） |
| PS10 | PARTIAL | 撤销改为只看登记表，成立。淘汰仍有两处缺口：wiring 进程启动时的 `CleanupAll`（`wiring/snapshots.go:101`）会扫全部会话，却只看本进程登记表；跨进程判定用的 `agents.timeout + 30m` 低估了带暂停的运行时长。见 PS2-5 |
| PS11 | CLOSED | `ledgerRegistry.main == ""` 时取 `api.SessionIDFrom(ctx)`（第 1040 行）；有“同一个包装、两个会话”用例 |
| PS12 | CLOSED | 改用 `SetRestoreObserver`，`chat.go` 不改。观察者漏掉了 `deleteAbsent`，见 PS2-7 |
| PS13 | CLOSED | `runtime.go` 978 行，T5b ≤ +7、T8 ≤ +3，上限 988。已核对：`wireWorker` 必须放在 `origin`/`judge` 之后（`runtime.go:634-640`），而 `&subAgents{}` 字面量在 `if agentSettings.Enabled` 块里（`:558-569`），提成变量要在块外声明（+1 行），仍在预算内 |
| PS14 | CLOSED | T7b 文件清单含 `wiring/subagent.go`（第 994 行） |
| PS15 | PARTIAL | D9 前缀、目录外询问已补。`:diff` 有两处缺口：前台按 tool_call 记入，后台“只列文件”没有数据来源。见 PS2-8 |
| PS16 | CLOSED | T1 列出四种结束路径（第 398-402 行），对应 `agent.go:358-369` 的分支；T9 有前台用例 |
| PS17 | PARTIAL | chat、sugasdk 已恢复裁决模型。ACP 的 worker 命中外部来源一律 Ask，这偏离了 D3.2 第 3 条，只写在 G9，没进偏离表。见 PS2-10 |
| PS18 | CLOSED | 列为偏离 V1，Gate 第 1 条请用户确认，可追溯表 D4.5、W10 两行已如实标注 |
| PS19 | CLOSED | 已核实存在：wiring 有 `TestSnapshotCleanupFailure…`、`TestSnapshotContinue…`、`TestSnapshotPermanent…`、`TestNativeEnvSnapshotConfiguration`；cli 有 `TestGCCommand`、`TestGCReport*`、`TestUndoCLISafetyAndExitCodes` |
| PS20 | CLOSED | `WorkerQuestion` 注释写明参数已是绝对路径；T5b 有 `absArgs`；T9 用 `q.Cwd` 并断言 locations |
| PS21 | PARTIAL | 取法已定义（G12），但“冲突时逐位延长”会改变已有标签，见 PS2-9 |
| PS22 | CLOSED | G7 已改正；`markSeen` 只删 `text == ""` 的通知（`tasks.go:685-696`） |
| PS23 | CLOSED | `format.go` 已进 T1 文件清单；`QuietNotify` 加进 `Reporter` 接口。`Reporter` 只有 `tasks.reporter` 一个实现（已 grep） |
| PS24 | CLOSED | `SteerChild` 在同一把锁里返回 `preStart` |
| PS25 | CLOSED | 用例自带 2 s 守卫 |
| PS26 | PARTIAL | 已加 `newWriteLedger()`。`Release` 放在 `cli/chat.go` 拿不到会话 id，见 PS2-6 |
| PS27 | CLOSED | 有 `TestToolSchemaBudget/with_tasks_and_worker`；现有测试只用 `OpenCLI(Options{AllowWrite: true})`（`tool_schema_budget_test.go:71`），子测试确有必要 |

## 新发现汇总

| ID | 级别 | 标题 | 涉及任务 |
|---|---|---|---|
| PS2-1 | CORE_BLOCKING | worker 判定中，目录外与外部来源的 Ask 被批准后直接放行，跳过规则拒绝 | T5b/T5a/T7a |
| PS2-2 | CORE_CORRECTIVE | Mailbox 调 Reporter 的锁序没有规定，`Notify` 持 `b.mu` 时会自锁 | T1 |
| PS2-3 | CORE_CORRECTIVE | `Withdraw` 无返回值、`Take` 不通知请求方，“Take 后不超时”不能原子实现 | T1/T7a |
| PS2-4 | CORE_CORRECTIVE | `Run` 在开收件箱前提前返回时，预开收件箱里的消息丢失；`ErrSteerNoInbox` 未映射 | T3/T7b |
| PS2-5 | CORE_CORRECTIVE | 运行判定：`timeout+30m` 在暂停计时下低估运行时长；进程启动时的全局淘汰只看本进程登记表 | T4 |
| PS2-6 | CORE_CORRECTIVE | 入口开关与账本释放的落点错：`cli/chat.go` 拿不到 `Options`，也不知道会话 id | T5b/T8 |
| PS2-7 | CORE_CORRECTIVE | 账本没有定义“文件已不存在”的情况；撤销观察者漏了 `deleteAbsent` | T4/T8 |
| PS2-8 | CORE_CORRECTIVE | `:diff` 前台在 tool_call 时记入，被拒的写入也算；后台“只列文件”没有结构化数据 | T3/T6/T1 |
| PS2-9 | CORE_CORRECTIVE | G12“冲突逐位延长”会改写已有标签，违背“编号固定” | T4/T6 |
| PS2-10 | CORE_CORRECTIVE | 偏离表不完整：ACP 不用裁决模型；trace 键名拆分；`cwd` 不进 meta | 偏离表/Gate |
| PS2-11 | NON_CORE | 进度“awaiting approval (N)”会残留，并与 `Describe` 的 Approvals 段重复 | T1 |
| PS2-12 | NON_CORE | 提交边界不可编译：T3 提交 1、T5b 提交 1 | T3/T5b |
| PS2-13 | NON_CORE | 任务数前后不一致（15 / 14 / 13） | 全文 |
| PS2-14 | NON_CORE | 若干绑定时机没写：`BindChild`、`host.typed`、`data_gc.go` 打开 store 的顺序 | T4/T5b/T8 |
| PS2-15 | NON_CORE | 文件清单与范围零散缺口 | T5a/T6/T7b/V7 |

## 详细发现

### PS2-1（CORE_BLOCKING）目录外与外部来源的 Ask 被批准后跳过策略判定

- 证据：
  - T5b 判定顺序（计划第 832-839 行）：3 目录外 → Ask；4 硬危险；5 非硬危险 → Ask；6 外部来源；7 策略判定。
  - “回答的处理：allow/always 放行”（第 851 行）。外部来源经裁决判 ask 时也是 Ask（第 841 行）。
  - 主会话的做法不同（`chat_approver.go:128-165`）：`askOutsideDir` 批准后**继续**走 `policy.Decide`，规则 Deny 仍然返回 `Denied`。外部来源确认后，`originConfirmed` 只跳过提问（`:186-189`），策略的 Deny 在它之前就已返回。
  - 后台路径：`task approve` 的强制 Ask“不看规则”（D4.2，计划第 712-716 行 `Forced skips rules`）。
  - 设计 D3.1：worker 按主会话的规则、会话规则判定。“安全 1”：worker 的权限不超过主会话。
- 失败场景：
  - 主会话有 deny 规则 `file_write ~/secrets/**`。worker 写 `~/secrets/x`，路径在目录外，判定在第 3 步变成 Ask(outside)。
  - 后台：主 agent `task approve`，强制 Ask 问人，人选“允许”，worker 写入成功。
  - 同样的调用由主会话发出，会先问目录、再被规则拒绝。
  - 外部来源同理：deny 规则命中的 shell 命令带外部文字，会变成 Ask(origin)，批准后执行。
- 修复：
  - 目录外与外部来源的批准只解除这一层，之后继续走第 4–7 步。也可以先跑策略判定：规则 Deny 先返回，再处理目录外与外部来源。
  - 强制 Ask 只能由 Ask 判定产生，Deny 不能转成请求。
  - T5b 加用例：目录外与外部来源两种 Ask 批准后，deny 规则仍然拒绝；T7a 加后台对应用例。反向验证：去掉批准后的续判，用例失败。

### PS2-2（CORE_CORRECTIVE）Mailbox 与 Reporter 的锁序

- 证据：
  - `reporter.Notify` 在放开 `m.mu` 后调 `OnNotice(r.t.snapshot())`（`tasks.go:513-527`）。
  - 计划让 `snapshot` 读 `len(Pending())`（第 460 行），`Pending` 要拿 `b.mu`，所以锁序是 `t.mu → b.mu`。
  - `Mailbox.Notify` 转给 `r.Notify`/`r.Progress`（第 423 行）。计划的结构注释把 `r Reporter` 和 `mu` 放在一起，没有说调用 `r` 之前要放锁。
- 失败场景：`Mailbox.Notify` 持 `b.mu` 调 `r.Notify`，`OnNotice` 里 `snapshot` 又拿 `b.mu`，同一个 goroutine 自锁，chat 被唤醒时卡死。`QuietNotify`、`Close` 与 `r.Progress`（拿 `t.mu`）也有同样风险。
- 修复：
  - T1 写明：Mailbox 不在 `b.mu` 内调用任何 Reporter 方法；文字在锁内算好，放锁后再调。
  - `snapshot` 在 `t.mu` 之外读 `Pending`，或者 Mailbox 维护一个原子计数。
  - `TestMailbox` 加一例：`Config.OnNotice` 里调 `Manager.Get`，`-race` 下不死锁。

### PS2-3（CORE_CORRECTIVE）“Take 后不超时”不能原子实现

- 证据：
  - `Request` 只返回 `(id, answer)`（第 445 行）；`Withdraw(id, outcome)` 没有返回值（第 451 行）。
  - T7a 要求“请求被 Take 后计时停在‘正在问人’”（第 965 行），并有用例“Take 后不超时”（第 976 行）。
  - T7a 不能改 `deliver.go`（T1 的文件）。
- 失败场景：`forwardAsk` 只能在超时时查 `Pending()` 是否还有这个 id，然后再 `Withdraw`。两步之间被 `Take`，`Withdraw` 会撤下正在问人的请求：`done` 关闭，chat 撤下提问，ACP 发 failed，人的回答被丢掉。
- 修复：在 T1 写明以下二选一，并补单测：
  - `Withdraw(id, outcome) bool`：已被 Take 时返回 false、不撤回；
  - `Request` 另返回 `taken <-chan struct{}`。

  T7a 超时分支只在 `Withdraw` 成功时返回超时，否则继续等回答或 ctx 结束。

### PS2-4（CORE_CORRECTIVE）预开收件箱在提前返回时丢消息

- 证据：
  - T3：建会话后先 `preOpenSteerInbox`，再 `OnSession`（第 585 行）。
  - `Run` 在开收件箱（`runner.go:764`）之前有多处提前返回：`gate.Acquire`、`LoadSession`、`injectUndoNotice`、`injectPreMessages`、`run_started` emit（`runner.go:553-721`）。
  - `RunResult.ReturnedSteers` 只在 `finish` 里经 `returnSteers(inbox…)` 产生（`runner_finish.go:141`）；提前返回时预开收件箱不会被继承，也不会被清掉。
  - T7b 只映射了 `ErrSteerQueueFull`、`ErrSteerClosing`（第 1003-1004 行）。回合结束后 `dropSteerInbox` 删掉收件箱（`steer.go:217-223`），之后 `SteerChild` 返回 `ErrSteerNoInbox`。
- 失败场景：
  - `task send` 已返回“已排队（尚未开始）”，worker 的 `Run` 在开回合前失败。消息既没有送达，也不在 `Returned` 里，违背 D9“结束时没送达的消息写进结果”和 SR2-11。
  - 回合结束到任务 `finish` 之间调 `task send`，得到一个未映射的错误。
- 修复：
  - T3：`RunChild` 在 `Run` 返回后，如果预开收件箱还在表里，就在 `steerMu` 内摘下它，把 `pending` 并入 `out.Returned`。加用例：`Run` 在开收件箱前失败时，消息出现在 `Returned`。
  - T7b：`ErrSteerNoInbox` 映射为 `tasks.ErrTaskClosing`（或 `ErrTaskEnded`），补用例。

### PS2-5（CORE_CORRECTIVE）运行判定的两处缺口

- 证据：
  - G4/V3：跨进程时，`worker_started_at` 距今 ≤ `agents.timeout + 30m` 才算运行中（第 285 行）。`agents.timeout` 默认 10 分钟（`config/agents.go:28`），合计 40 分钟。
  - D4.5：等待审批时暂停计时，每次最长 30 分钟，可以有多次；被 `Take` 后（正在问人）不计上限。前台 worker 等人回答没有上限。后台真实运行时长只受 `tasks.max_duration`（默认 2 h，`tasks.go:56`）约束。
  - G4 写“本进程的淘汰也看登记表”。wiring 的 `ensureStore` 在每个进程首次使用时调 `CleanupAll`（`wiring/snapshots.go:101`），它会扫 `sessionsDir` 下的全部会话（`snapshot_retention.go:336-386`），其中包括别的进程的 worker。
- 失败场景：
  - 后台 worker 等了一次审批（30 分钟），又干了 12 分钟，仍在运行。此时用户跑 `suga data gc`：meta 判定已超过 40 分钟，按残留处理，全局配额淘汰可能删掉它的检查点。D6 要求跳过运行中的子会话。
  - chat A 的 worker 正在运行，用户在同一个 `SUGA_HOME` 下新开 chat B 或 ACP 会话。B 首次快照时 `CleanupAll` 看不到 A 的登记表。这是第 1 轮 PS10 的场景 2，仍未解决。
- 修复：
  - 上限改为 `max(tasks.max_duration, agents.timeout) + 余量`，或者让 worker 定期刷新 `worker_heartbeat_at`，按心跳判定；
  - wiring 进程内的淘汰用“登记表 || meta 判定”；
  - 补单测：暂停 > 30 分钟的 worker 仍算运行中。

### PS2-6（CORE_CORRECTIVE）入口开关与账本释放的落点

- 证据：
  - chat 的 `wiring.Options` 由 `run.go:314` 的 `personalOptions.wiringOptions(mode)` 构造，在 `run.go:194-197` 调 `OpenCLI`。
  - `cli/chat.go` 的 `runChat` 收到的是已经打开的 `*wiring.Runtime`（`chat.go:18`），没有地方写 `Worker: true`。
  - 计划 T5b 却写 `internal/cli/chat.go（Worker: true）`，范围写“`run.go` 只确认不传开关”（第 121、746 行）。
  - T8 要在 `cli/chat.go` 的 defer 里 `ReleaseLedger(sessionID)`（第 1049 行）。会话 id 由 `chat.Run` 内部决定，`:new` 还会切换，`runChat` 拿不到。chat 退出时进程也随之结束，进程内账本本就会释放。
- 失败场景：T5b 实施者按清单找不到可写的位置，只能改未列出的 `run.go`，或者停下。`TestWorkerEntrySwitch`（chat 有、run 没有）依赖这一处。
- 修复：
  - T5b 文件清单改为 `run.go`（`wiringOptions` 里 `Worker: WorkerOptions{Enabled: mode == "chat"}`）；或者 wiring 内按 `opts.ChatMode` 推导，并改写范围说明。
  - T8 删除 `ReleaseLedger` 这一项，残余里写明“进程退出即释放”；或者在 chat 的会话切换处释放，那样要改 chat 文件，需写明。

### PS2-7（CORE_CORRECTIVE）账本的“文件不存在”语义与撤销删除

- 证据：
  - T8 的检查（第 1044 行）：最后写入者是别人，而且当前写入者之后没读过，就拒绝，提示“先读再写”。`file_remove` 记为写入（第 1059 行）。
  - 撤销后写入者记为 `undo`，之后任何人都要先读（D7）。
  - T4/G13 只在 `restoreFile` 成功后回调观察者（第 661 行）。worker 新建的文件被撤销时走 `deleteAbsent`（`undo_restore.go:284`，由 `restoreItem` 在 `:134-170` 分派），不会回调。
- 失败场景：
  - worker A `file_remove x`。主会话要重新创建 `x`：账本要求先读，`file_read` 读不存在的文件会失败，读的记录记不上，这个路径就永远写不了。
  - `:undo w:<标签>` 删除了 worker 新建的文件，账本不知道，最后写入者仍是 worker。主会话再建同名文件，被拒绝，而且同样读不了。
- 修复：
  - T8 写明：检查时文件不存在，且账本记录的最后状态是“已删除”，就放行（或者把不存在当作已读）。加用例：删除后由另一方重建。
  - T4 让观察者同时覆盖 `deleteAbsent`，`TestRestoreObserver` 加删除一例。

### PS2-8（CORE_CORRECTIVE）`:diff` 的数据来源

- 证据：
  - T3：`childProgress` 在 tool_call 时设 `Change = diffview.Call(...)`（第 588 行）。`childProgress` 只转发 `tool_call`（`subagent.go:162-171`），不转发结果。
  - T6：渲染器在 `agent_progress` 带 `Change` 时记入 `r.changes`（第 903 行）。主会话自己的流程是 tool_call 时只暂存 `pending`，tool_result 成功后才记入（`chat/diff.go:132-138`）。
  - 后台“从改动清单的文件列表加一条”（第 904 行）：T1 只给了 `AgentReport.Changes string` 与六个计数，任务 `Labels` 里没有文件列表，chat 只能拿到文本。
- 失败场景：
  - 前台 worker 的写入被人拒绝或执行失败，`:diff` 仍把它列成 worker 的改动，违背 D6“worker 的写入按来源显示”。
  - T6 实施者只能解析改动清单的文本，或者越界去改 T1 的文件。
- 修复：
  - T3 同时转发 worker 的 tool_result，或者在结果事件上带 `Change`；T6 照主会话流程，结果成功才记入。
  - T1 在任务结束时加一个结构化 Label（例如 `files`，路径列表，截断），供 T6 读取。
  - 各补一例。

### PS2-9（CORE_CORRECTIVE）标签延长会改写已有编号

- 证据：
  - G12：取去掉 `sg_` 后的前 6 位，同一父会话下冲突就逐位延长到唯一（第 298 行）。
  - `workerLabels(children)` 按当前子会话集合计算（第 651-652 行）。
  - 设计 D6：编号固定，不随列表变化。
- 失败场景：子会话 A 已显示为 `w:3k9m2q`。之后新建的 B 前 6 位与 A 相同，按规则 A、B 都延长到 7 位，A 的标签变了，人记下的 `w:3k9m2q` 失效或指错。会话 id 是 12 位随机 base32（`ids.go:18-25`），冲突概率低，但规则本身不满足“固定”。
- 修复：按创建顺序分配：早建的子会话保持最短唯一前缀，只有后来者延长。T4 加用例：新子会话前缀冲突时，旧标签不变。

### PS2-10（CORE_CORRECTIVE）偏离表 V1–V8 不完整

本表列出 V1–V8 之外的设计偏离：

| 设计原文 | 计划实际 | 位置 |
|---|---|---|
| D3.2 第 3 条：worker 里裁决模型用父会话的 `LatestTypedRequest`（不分入口） | ACP 下 worker 命中外部来源一律 Ask，不调裁决模型。前台 worker 用的当前 prompt 运行时其实仍有 judge（`runtime.go:635`） | G9（第 295 行）、T5b 第 842 行 |
| D8：父会话事件增加 `steers` | 拆成 `steers_delivered`、`steers_returned` | T1 第 397 行、T3 第 607 行 |
| D6、D8：子会话 meta 记录 `cwd` | 用 `sessions.cwd` 列，不写 meta | G3（第 281 行） |

- 前两项改变了可观察行为或字段名，按计划自己的规则（“改了设计原文的单列在偏离表”）应当进 V 表，并在 Gate 第 1 条请用户确认。第 3 项是表示方式的差别，可在 V2 旁注明。
- 计划声称“设计缺口处理不改设计语义”，ACP 这一条实际是更保守的语义变化。

### PS2-11（NON_CORE）进度文字残留与重复

- `Mailbox.Notify` 把 `Progress` 设成“awaiting approval (N)”（第 423 行），请求被回答、撤回或超时后没有人清除。`Describe` 本身打印 `Progress`（`format.go:31-33`），计划又在 `Approvals > 0` 时追加同样的文字（第 461 行）。结果是两段重复，回答之后还留着过期的那一段。
- 建议：
  - Mailbox 在 `Withdraw`、回答、`Take` 时按剩余数量重设进度（为 0 时清空）；
  - 或者 `Notify` 用别的进度文字，只让 `Describe` 按 `Approvals` 显示。

### PS2-12（NON_CORE）提交边界不可编译

- T3 提交 1 包含 `RunChild`，它调用 `preOpenSteerInbox`（第 585 行）。这个函数在 `steer.go`，属于提交 2（第 608 行），提交 1 编译不过。应把预开调用移到提交 2，或者把 `preOpenSteerInbox` 放进提交 1。
- T5b 提交 1 已经构建出带写工具的 worker，`worker_judge.go` 却在提交 2（第 857 行），提交 1 中 worker 用什么审批没写。应写明提交 1 用全部拒绝的审批器，不能沿用 `newPolicyApprover` 快照。

### PS2-13（NON_CORE）任务数前后不一致

实际是 14 个任务（T1–T4、T5a、T5b、T6、T7a、T7b、T8–T12），其中子 agent 做 T1–T11 共 13 个。几处写法各不相同：

- 修订记录写“15 个任务”（第 29 行）；
- 授权写“T1–T12 共 15 个 todo”（第 137 行），前置检查写“15 个 todo”（第 242 行）；
- Gate 写“T1–T11 共 14 个任务”（第 1243 行）。

批准时披露的数字应当准确。

### PS2-14（NON_CORE）若干绑定时机没写

- T8 写“worker 开始时（`RunAgent` 开头）`Activate(parent)` 并 `BindChild`”（第 1046 行）。`RunAgent` 开头还没有子会话 id，id 要到 `OnSession` 才有，而 `OnSession` 的投递体归 T7b。建议在 `ledgerRegistry` 首次调用时按 ctx 会话 id 惰性绑定。
- T5b 的 `host.typed` 要读主 Runner 的 `LatestTypedRequest`。主 Runner 在 `wireWorker` 之后才由 `personal.New` 创建，需要像 `forkHost` 那样延迟绑定。
- T4 要在 `data_gc.go` 设运行判定 `MetaWorkerRunning(repo, …)`。现有代码先调 `snapshots.CleanupAll()`（`data_gc.go:84`），之后才 `openCoreStore()`（`:93`），实施时要调整顺序，还要读 `agents.timeout`。

### PS2-15（NON_CORE）文件清单与范围的零散缺口

- T5a 要跑 `go test ./internal/chat/ -run TestChatAsker`（第 729 行），但 chat 包里目前没有这个测试，文件清单也没列 chat 的测试文件。
- V7 把 `runtime_methods.go` 列为“改动的既有文件”（第 337 行），但没有任何任务修改它。
- T7b 的 kill 项（第 1007 行）与 T1 的 kill 分支（第 401 行）重复。kill 分支在 `native/agent.go`，不在 T7b 的文件里，应写明 T7b 只做 wiring 侧的 `Close` 用例。
- T4 让 `cleanupSessionLocked` 跳过运行中的会话（第 665 行）。它也被 worker 自己的 `BeforeCall` 调用（`snapshots.go:175`），连带跳过了本会话残留部分目录的修复。建议只在 `preserveTurn == ""`（非本会话写入）时跳过。
- T3 把 `cwd` 加进 `agentAttrKeys`，T1 却没有把 `cwd` 写进前台结果的 metadata，这个键在工具事件里永远为空。
- `Mailbox.Close()` 返回未绑定时缓冲的消息，但 `finish` 不处理这个返回值。会话建立前失败（`OnSession` 没被调用）时，这些消息不会出现在结果里。

## 波次、依赖与行数核对

- 依赖：T9 → T7a、T10/T11 → T6、T7b、T8、T9，都已成立。W1–W7 没有前后颠倒。
- 同波冲突：
  - W1 三个任务的文件不相交，W2、W3、W5、W6 也不相交；
  - W4 中 T7a 与 T8 共用 `subagent_worker.go`，计划已写明由协调者合并。
- 行数（`wc -l` 于 `5e0abdc2`）：`runtime.go` 978（上限 988）、`tasks.go` 860（+30）、`runner.go` 999（不改）、`chat.go` 962（不改）、`render.go` 847、`fakellm_test.go` 862、`steer_test.go` 803、`agent_test.go` 367、`observe.go` 602、`snapshot_retention.go` 639。按计划增量都不超过 1000 行。
- `-run` 选择器：既有用例的选择器都能命中（见 PS19 一行与 `TestReadAgentSettings`、`TestProtected*`、`TestConfigSchemaUpToDate`、`TestCatalogParity`、`TestChatTasksCommand`、`TestParseUndoCommand`、`TestDiff*`、`TestRewind*`、`TestUndoConfirmationDefaultsToCancel`）。新测试名与现有名字不冲突。唯一缺口是 `TestChatAsker`（PS2-15）。

## 可追溯性（相对第 1 轮的变化）

| 设计条目 | 结论 |
|---|---|
| D3.1、安全 1 | 违反：判定顺序（PS2-1） |
| D3.2 | chat/sugasdk 覆盖；ACP 偏离未进偏离表（PS2-10） |
| D4.5 | 覆盖；Take 后计时有 TOCTOU（PS2-3） |
| D6 | 根目录复核已关闭；运行判定（PS2-5）、标签（PS2-9）、`:diff`（PS2-8）有缺口 |
| D7 | 分区已关闭；删除语义与撤销删除（PS2-7） |
| D8 | 计数与事件已覆盖；键名（PS2-10） |
| D9 | 交接竞态已关闭；提前返回丢消息（PS2-4） |
| D1 | 入口落点（PS2-6） |
| 其余 | 与第 1 轮核对一致，已关闭 |

## 已核实无问题的点

- `startAgentTask` 的闭包能在 `RunAgent` 之前 `Attach`；agent 任务是 `NoEndNotice`，kill 后 `QuietNotify` 留下的通知不会被 `markSeen` 删掉（只删 `text == ""` 的通知）。
- `Manager.Wait` 在 `updated` 上返回并取走运行中通知，`Notify` 加 `Progress` 能唤醒 `task wait`。
- `task` 工具是 `AgentState`（`task.go:52-54`），`task approve` 自身不经审批层；问人在 `Execute` 内进行。
- 子 agent 每次调用都构建自己的 Runner（`wiring/subagent.go:21-25`），预开收件箱不会跨 worker 串用。
- `tools.NewApproval` 的 inner 是接口（`approval.go:120-126`），账本包装可以放在它下面，问人发生在账本锁之外。
- acpserver 的测试已经导入 wiring（`policy_table_test.go`），T9 用真实运行时的端到端测试在包结构上可行；但不能导入 `internal/cli`，开运行时的工厂要在测试里重写。

# suga 宿主核心抽取实施计划 0.2 spec / 可执行性评审（第 2 轮，闭合确认）

- 对象：`docs/plans/2026-12-12-session-host-core-plan.md`，Draft 0.2，提交 f60eaa39。对应设计 0.4。
- 轴：spec 与可执行性。只读评审，没有跑测试。重点核对了五处：波次 B 重排后每步的中间态、T12 过渡期、T15 的 `OpenOptions`、T20 的回归门槛、T23 的端到端步骤。相关代码在 HEAD 上逐项核实。
- 分类规则同前。

## 一、第 1 轮逐条判定

| ID | 判定 | 依据 |
|---|---|---|
| PL-1 `ErrAskCancelled` 包装 | 已解决 | T05 第 1 条逐字保留 `fmt.Errorf("确认被取消: %w", context.Canceled)`；characterization 断言 `errors.Is` 与完整文本，有反向验证；ptye2e 覆盖审批中 Ctrl-C（`:162-168`） |
| PL-2 波次 B 中间态 | 部分解决 | 前端适配与 Notice 文案提前到 T13（`:269-278`）；回合中 Close 挪到 T16（`:328`）；T15 只处理空闲退出（`:314`）；约定 T13–T16 由 `chat.Run` 驱动（`:122`）。但 T15 的退出序列和登记依赖仍留在 chat 的状态，接口没写，见 PR2-4 |
| PL-3 T12 过渡期与 T17 收尾 | 已解决 | `holdTokens` 取代 `heldLocks`，`ownsHold` 只认本 Runner 的 token（`:259`）；undo 的 `HeldLock` 改签名，列了调用点（`:255`）。反向验证可以失败：用例里“另一个 Runner”没有 token，去掉 `HeldIn` 后它会去取 OS 锁并被挡住（`:263`）。T17 列出了所有需要带凭据的 ctx 来源（`:342`） |
| PL-4 `:clear` 不存在 | 已解决 | T11 第 8 组改为 `:compact`、`:undo`，`ClearContext` 由单测覆盖（`:247`） |
| PL-5 ptye2e 过滤 | 已解决 | focused 列表改用实际测试名（T05、T07、T09），已逐一核对存在；T08、T12–T16 每步跑全量 ptye2e |
| PL-6 T07 行号与 worker 出处 | 已解决 | 两处标签更正；`workerQuestion` 增加 kind、options 参数，五层各自传入，列入 `trash_guard.go:102`（`:182-185`） |
| PL-7 `Inbox.Next` 的输入 | 部分解决 | 有了 `InputSource{Lines, Activity}` 与 `StopWait`，终端调用留在 chat（`:272,286`）。但键盘读错误（Ctrl-C、EOF）没有通道，活动事件的握手应答也没写，见 PR2-3 |
| PL-8 按回合 Runner | 已解决 | `OpenOptions.TurnRunner`（`:301`）；T16 回合用它（`:326`），steer 交给当前回合的 Runner（`:327`）；T19 传入 ACP 的工厂（`:359`） |
| PL-9 Resume/Close 已存在 | 已解决 | T19 改为修改 `session_list.go` 中已有的实现（`:357`） |
| PL-10 run 参数 | 已解决（附补充，见 PR2-2） | `Claim`、`NewTitle`、`Existed()` 已加（`:304-313`），T22 引用的都是这些字段 |
| PL-11 T23 | 部分解决 | 改成了 `-a suga-acp`，加了 `job say`。但没有带 gofer 会话 job 必需的 `--session`，取锁检查用的 `suga run --session` 也不是正确的参数名，见 PR2-5 |
| PL-12 行数目标 | 已解决 | 改为 ≤700。按清单估算移动后约 640 和 630 行，可达 |
| PL-13 PromptResponse 映射 | 已解决 | T20 第 1 条列出要保持的映射；回归门槛中的四个测试名都存在（`prompt_error_kind_test.go:44,118`、`server_test.go:323,603`），`compat_test.go`、`denial_test.go` 也在 |
| PL-14 设计验收遗漏 | 已解决 | ACP 的 `messageId` 用例在 T21（`:387`），登记失败的 Notice 与 Warn 在 T19（`:362-363`） |
| PL-15 小项 | 已解决 | 扫描校验槽号（`:203`）、Notice 的 Title/Severity（`:384`）、改用函数名引用（`:153`）、T14 反向验证限定在单测（`:288`） |

## 二、0.2 的新问题与未尽项

没有新的 `CORE_BLOCKING`。下面五条修正项建议在批准前或在 T14–T16、T23 开工前补进计划。

### PR2-1 CORE_CORRECTIVE：T16 若让回合中的 `Close` 同步等到退出完成，会和回合收尾互相等待，发生死锁

证据：
- 回合中的按键由 `turnInput.consume` 所在的 goroutine 处理（`chat/steering.go:155-165`），退出键在其中调用 `handle → endTurn`。
- 回合收尾 `turnInput.end()` 会 `close(t.stop)` 并等 `<-t.done`，即等这个 consumer goroutine 结束（`:360-371`）。
- T16 第 3 条要求退出键改为调用 `Close`，并且“回合收尾结束后在会话 goroutine 上执行退出序列”。

场景：如果 `Close` 是同步的，consumer 在 `Close` 里等收尾，收尾在 `end()` 里等 consumer，两边互相等待，T11 第 7 组会挂到超时。

建议：
- T16 写明：回合中调用 `Close` 只做 BeginExit、标记 exiting、取消回合，然后立即返回，不等退出完成；
- 退出序列由会话 goroutine（T16 时是 chat 主循环，T17 后是宿主循环）在回合结束后执行；
- 需要等待完成的调用方另用 `Session.Done()` 一类的通道；
- 单测覆盖“从回合按键 goroutine 调用 Close 不阻塞”。

### PR2-2 CORE_CORRECTIVE：`OpenOptions` 还表达不了 chat 打开会话的两个细节

证据（`chat/chat.go:259-339`）：
- chat 的 `--resume` 要求会话已存在，否则报 `SessionNotFound`。`--session-id` 则是“有就续开（并按续开打标与检查），没有就用这个 id 新建”。表中只有 `SessionID`、`From`、“都空则新建”，分不出这两种。
- 现在的顺序是：打开会话 → 打印 `session id:` → 打印上下文通知 → `SetupSession`（add-dir、采用 cwd）→ claim/续开检查 → 持锁 → 登记。`host.Open` 把打开与 claim 合成一次调用后，被拒绝时 `session id:` 行会消失或晚于拒绝文案，`SetupSession` 也可能挪到登记之后。T11 第 2 组只断言拒绝文案，不一定能发现。
- `NewTitle` 为空时，chat 要的是 "New chat"，ACP 现在用空标题（`acpserver/server.go:224`），两者冲突。

建议：
- `OpenOptions` 增加 `Mode`（new / resume / load_or_create / handoff），和 `AfterOpen func(id string, created bool) error` 回调。前端在回调里打印 `session id:`、上下文通知，并执行 `SetupSession`；回调在 claim 之前调用。
- `NewTitle` 改为显式值，chat 传 "New chat"，ACP 传 ""。
- T11 第 2 组加一条断言：被拒绝时 `session id:` 行仍先于拒绝文案出现。

### PR2-3 CORE_CORRECTIVE：`InputSource` 缺少键盘读错误的通道，也没写活动事件的握手应答

证据：
- 现在的 `processChatInputEvent` 处理三种情况：
  - 读错误：Ctrl-C 返回 `lineedit.ErrInterrupt`，EOF，其他错误。这里先 Interrupt Stop 等待，再把错误交给主循环（`chat.go:924-933`），由主循环处理两次 Ctrl-C 退出、EOF 退出，以及 suga-b8ag（管道 EOF 时 Stop 仍在等待）。
  - 活动事件：在 Stop 被打断之后调用 `AckActivity()`。pump 的 `OnFirstByte` 要等这个应答，按键才交给行编辑器（`input_pump.go:163-181`）。
  - 整行输入：调用 `CompleteLine()`。
- 0.2 的 `InputSource` 只有 `Lines() <-chan Input` 与 `Activity() <-chan struct{}`，`Inbox.Next` 只返回 ctx 错误（`:272,286`）。

场景：从 T14 起，提示符处的 Ctrl-C 和 EOF 无法经 `Inbox.Next` 交回 chat，两次 Ctrl-C 退出、管道 EOF 退出都会失效，T14 的全量 ptye2e 会失败。如果 chat 适配层在 Inbox 打断 Stop 之前就应答活动事件，“按键先打断 Stop”的保证会变弱。

建议：
- `InputSource` 增加错误通道，或者让 `Input` 带 `Err`；`Inbox.Next` 遇到读错误时先 Interrupt Stop，再原样返回错误。
- 写明 chat 适配层的应答时机：`Activity()` 的发送被 Inbox 接收后再调 `AckActivity`。Inbox 在同一个 goroutine 里紧接着执行 Interrupt，所以与现在等价。行输入在返回给主循环前调 `CompleteLine`。
- T14 的验证加上 `TestChatPipeEOFExitsWithWaitingStopHook`、`TestChatInterrupt`（已在全量 ptye2e 中，这里点名作为必过项）。

### PR2-4 CORE_CORRECTIVE：T15 的退出序列要读 chat 持有的状态，接口没有说明

证据：
- T15 让 `Session.Close` 按 LIFO 发出全部六类退出警告（`:314`，`Args["what"]` 区分六类）。但其中三类的数据在 T15 时仍归 chat：follow-up 队列（`followup.go`）、插话丢弃计数 `steersDropped`（T16 才迁移回合）、`!!` 结果 `localContext`（前端状态，迁移后也留在 chat）。
- 清单中还有三步是前端自己的步骤，穿插在宿主步骤之间：`Asker.Bind(nil)`、`title.Restore`、`inputSource.Close`。
- 另外，T15 迁入 `register.go` 时，投递回调的 steer 分支要调用 chat 仍持有的当前回合（`steer_send.go` 的 `insertSendSteer` → `currentTurn`），计划没写过渡接口。

建议：
- T15 写明：`Close` 在固定位置调用前端提供的钩子。可以是 `Frontend` 上的 `ExitWarnings() []Notice` 加 `OnClosing(step)`，也可以是 `OpenOptions` 里的回调。这样 follow-up、插话、`!!` 三类警告由前端提供，前端自己的三步也在原位执行。
- T15 期间 steer 投递经一个由 chat 实现的临时接口进入当前回合，T16 迁移回合后删除。
- T11 第 3 组的断言保持不变，作为这一步的验收。

### PR2-5 CORE_CORRECTIVE：T23 的 gofer 端到端命令还跑不起来

证据：
- gofer 要让 ACP agent 跨回合留在同一个 job 里，需要 `--session`（`gofer/internal/commands/job.go:1558`）。不带它，job 是一次性的，`gofer job say` 无处投递。
- suga run 续接会话的参数是 `--session-id`/`--sid`（或 `--resume`），不是 `--session`。而且用 `suga run` 检查锁会真的跑一轮模型，并写进用户会话。

建议：
- 命令改为 `gofer job run -a suga-acp --session -p my-tools-dev --cwd inhere-tools/suga -- "<第一条 prompt>"`；
- 锁释放的检查改为不调模型：可以看 `<SUGA_HOME>/run/locks/<id>.lock` 能否被 `suga data gc --dry-run` 一类命令取到，也可以写一个只做 `AcquireSessionLock` 的小测试辅助，以 job 的方式在主机上跑；
- 整个端到端用临时 `SUGA_HOME`，或者用专门的测试会话。

### PR2-6 SUGGESTION

- T12 的进程级持有表建议按 `(root, sessionID)` 作键，或者把 root 放进 token。否则并行单测在不同临时 root 下用同一个会话 id（例如 `"s1"`，`recovery_test.go` 里很多）会互相报 `ErrSessionHeldInProcess`。
- “可注入短超时”涉及三处写死的 30s：`Run` 取锁处、`breakSegment`、`ClearContext`。建议明确用一个包级变量统一管理。

## 结论

PASS（没有 `CORE_BLOCKING`）。

- 第 1 轮 15 条：已解决 12 条，部分解决 3 条（PL-2、PL-7、PL-11）。
- 本轮修正项 5 个（PR2-1 至 PR2-5）。其中 PR2-1（回合中 Close 不能同步等待）和 PR2-3（`InputSource` 缺错误通道）会直接影响 T14、T16 能否通过全量 ptye2e，建议批准前写进计划。其余三条在对应任务开工前补齐即可。

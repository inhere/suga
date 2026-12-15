# suga web 设计 0.9 spec 轴评审（scope-reset 第 3 轮）

- 对象：`docs/design/2026-12-11-suga-web-design.md`，Draft 0.9，提交 df2bac53。
- 轴：spec（规格、可执行性与正确性）。只读评审。
- 重点：
  - 0.8 第 2 轮 spec 发现 R8S-1~R8S-11 是否闭合；
  - 输入独占锁（R8S-1，方案由用户 2026-12-14 定：“输入独占锁，另外的提示输入中拒绝掉”）。本轮不重开方案选择，只核对写法：持锁区间放到 `Session.Run` 实际的调用顺序里是否成立、会不会死锁、被拒的发送会不会丢消息；
  - 0.9 的其他改动：`SetCallRewriter`/`Translator`、续接沿用、`Run` 返回值分类、待答项与退回文字重发、空闲释放的“释放中”、InputSource 有界队列、`BeforeClaim`→`Setup`、服务级 ctx、广播不阻塞、`cwd_missing`。
- 方法：文档里的写法逐条回到 HEAD（df2bac53，含宿主核心二期 v0.68.0）的代码核对，不采信文档自述。读了以下代码：
  - `internal/host`：`loop.go`、`run_turn.go`、`turn.go`、`steer.go`、`state.go`、`close.go`、`inbox.go`、`open_options.go`、`session.go`（相关段）、`hooks.go`；
  - `internal/wiring/session.go`、`runtime_methods.go`；
  - `internal/cli/run.go`、`agent_flag.go`、`chat.go`；`internal/chat/chat.go:250-300`；`internal/acpserver/hosted.go`；`internal/hooks/hooks.go:150`；`pkg/agentcore/tasks/tasks.go:592`。

## 核对通过的事实（摘要）

- PreToolUse 门：
  - `OpenOptions.SetCallRewriter` 与 `Translator` 存在（`open_options.go:129-135`）。注释写明“nil installs no gate”。
  - runtime 有 `SetCallRewriter` 方法（`wiring/runtime_methods.go:93`）和 `Translator` 字段（`runtime_options.go:179`）。
  - chat 的传法见 `chat/chat.go:293`，0.9 的选项列表（第 252、470 行）与它一致。
- 续接沿用：
  - `SessionModelReference` 在 `cli/run.go:170-184`；
  - `applyAgent`→`resumeAgent` 在 `agent_flag.go:155-227`，“只能收窄”的语义在注释里；
  - `setDispatch` 在 `agent_flag.go:125-140`。
- `Run` 返回值：
  - 被接管时返回 `*TakenOverError`（`loop.go:261-265,317-318,363-366`）；
  - 其他 goroutine 调 `Close` 时，`closeNow` 最后执行 `s.cancel(nil)`（`close.go:104`），循环返回 `context.Canceled`；
  - 循环自己发起退出（`BeforeRead` 返回 false、`LoopQuit`、回合中开始的退出）时返回 nil（`loop.go:380-384`）。
  - 0.9 第 546-548 行的三类分类与以上一致。
- 空闲释放现查任务：
  - `tasks.Manager.List(sessionID)` 现查（`tasks.go:592`）；
  - 后台 Stop hook 以会话 ID 起任务（`host/hooks.go:195`），会出现在 `List` 里。
- Submit 的处置：
  - 退出中返回 `rejected`；没有回合时返回 `started`；回合中的 steer 交给 `turn.submit`；其余为 `returned`（`steer.go:169-183`）；
  - `queued` 确实不会出现，0.9 第 507 行已注明。
- 收尾窗口：
  - `TurnInputEnded` 在读处置结果之前调用（`run_turn.go:197-198`）；
  - `s.turn` 到 `Finish` 才清空（`turn.go:398-405`，由 `run_turn.go:175` 的 defer 调用）；
  - 收尾之后：要么 `runTurns` 末尾取 follow-up（`run_turn.go:77`），要么回到循环开头取 follow-up（`loop.go:275`），再进入 `BeforeRead`（`loop.go:283`）。
- `ExitStep(StepCloseInput)` 在 `closeNow` 里执行（`close.go:95`），执行时已没有当前回合（`close.go:44-56`）。
- `snapshot` 在不持宿主锁的情况下调用 `front.FollowUps()`，注释要求“前端的队列有自己的锁”（`state.go:66-69`）。
- `turn.record` 每记一条插话就调一次 `emitState`（`turn.go:241-245`），所以 HTTP goroutine 调 `Submit` 时会同步走到 `snapshot`→`FollowUps`→`Frontend.State`。

## R8 发现闭合表

| R8 编号 | 0.9 状态 | 说明 |
|---|---|---|
| R8S-1 | **方案已写，持锁写法未闭合** | 拒绝式输入锁写进了第 500-501 行，收尾窗口里的插话丢失和 follow_up 卡住在语义上都已消除。但持锁区间缺少释放点，写法会让循环 goroutine 自己卡死；`ExitStep`、`FollowUps`、`TakeFollowUp`、`ReturnSteers` 等回调与锁的关系也没写，见 R9S-1。另有两条旧测试与锁的语义矛盾，见 R9S-3 |
| R8S-2 | 已闭合 | 第 252、470 行补了 `SetCallRewriter`、`Translator`。测试（第 891 行）、端到端（第 899 行）、反向验证（第 911 行）都有 PreToolUse。剩下的选项缺口（`StopBackground`、`ApprovalMode`）见 R9S-5 |
| R8S-3 | 基本闭合 | 第 253 行写了沿用模型与 agent 的顺序，并抽成共用函数。抽取的范围还要说清楚，见 R9S-4 |
| R8S-4 | 分类已闭合，收尾有漏洞 | 三类分类正确。但“在 `Run` 返回、`Session.Done` 关闭后调用 `wiring.Session.Close`”在“其他错误”这一类里等不到 `Done`，见 R9S-2 |
| R8S-5 | 已闭合 | 第 388、575 行改为从待答项表重发全部未结束的待答项；测试在第 891 行 |
| R8S-6 | 已闭合 | 第 255 行现查 `tasks.Manager.List`。第 562 行仍写“任务结束即时发 State”，见 R9S-6 |
| R8S-7 | 已闭合 | 第 502 行：上限 20 的有界队列加转发 goroutine，写满返回 429，排着的行并入 `FollowUps` |
| R8S-8 | 已闭合 | 第 540 行：保留最近一次退回的文字，重连时重发 |
| R8S-9 | 已闭合 | 第 252、470 行：`BeforeClaim` 调 `Setup(ctx, info.SessionID)`，不调 `AdoptSessionCwd` |
| R8S-10 | 已闭合 | 第 254 行：服务级 ctx，退出时显式 `Close` 并等 `Done` |
| R8S-11 | 大部分闭合 | `Intercept` 的返回值、`queued`、`ExitStep`、广播不阻塞、`cwd_missing`、“释放中”都已写入。“`internal/host` 不改”的冲突还在，`cwd_missing` 怎么判定也没写，见 R9S-6 |

## 新发现

### R9S-1 CORE_BLOCKING（BUG）：输入独占锁的持锁区间没有释放点，照写实现时，follow_up 路径和“回合中退出”路径都会卡死

0.9 的写法（第 500 行）：

- “`TurnStarted` 在锁内设置‘当前回合’”；
- “`TurnInputEnded` 拿锁后清掉‘当前回合’并 `CloseInput`”；
- “回合收尾（读处置结果到下一次取输入）期间一直持锁”。

拿锁的点写了，放锁的点没写。“下一次取输入”也不对应任何回调。下面按 `Session.Run` 的实际调用顺序走一遍。

**死锁 1：收尾之后紧接着跑下一回合，`TurnStarted` 自己卡死。** 这正是锁要保护的 follow_up 路径。

1. 第 N 回合收尾：`TurnInputEnded` 拿到锁（`run_turn.go:197`）。
2. `runOne` 返回时 `next == nil`，`runTurns` 立刻 `takeFollowUp`（`run_turn.go:77`），然后进入第 N+1 回合的 `runOne`。走 `steerTurnOf`（`run_turn.go:280`）或推回（`:258`）时同样直接进入下一回合。
3. 中间不经过 `BeforeRead`，循环 goroutine 仍持着锁。
4. 第 N+1 回合 `BeginTurn` 之后调 `TurnStarted`（`run_turn.go:177`）。按“在锁内设置当前回合”去拿锁。Go 的 `sync.Mutex` 不可重入，这里永远拿不到。

结果是会话卡住，所有发送都拿不到锁，一直返回 409 `input_busy`。

**死锁 2：回合中退出，`ExitStep` 卡死。**

1. `suga web` Ctrl-C 时 web 对每个会话调 `Session.Close`（第 517 行）。回合中的 `Close` 只做标记（`close.go:46-55`）。
2. 循环 goroutine 走到 `TurnInputEnded`，拿锁。
3. `runOne` 第 19 步看到 `ExitPending`，返回 `exit=true`（`run_turn.go:250-252`）。
4. `turns` 调 `r.exit()`，在同一个 goroutine 里执行 `Close`→`closeNow`（`loop.go:369-383`）。
5. 走到 `exitStep(StepCloseInput)`（`close.go:95`）。0.9 要求这一步“关闭网页 InputSource 并拒绝之后的 HTTP 发送”（第 542 行）。拒绝 HTTP 发送最自然的写法，是在输入锁内设一个 closed 标志，而锁还在本 goroutine 手里，于是卡死。

后果：

- `Done` 不会关闭，`suga web` 退出时会等满 10 秒；
- 会话锁和登记槽的释放（`close.go:98-103`）都排在这一步之后，所以都不会执行，登记文件会残留到下次清理。

**同一类风险：持锁期间宿主还会同步调用前端的其他回调。** 下面任何一个也去拿输入锁，就会卡死：

- 循环 goroutine 持锁期间：
  - `TakeFollowUp`（`run_turn.go:77`）；
  - `ReturnSteers`（`:274`）；
  - `TurnEnded`、`AfterTurn`；
  - `FollowUps`：`Turn.End`→`setTurnActive(false)`→`emitState`→`snapshot`（`turn.go:394`，`state.go:66-69`）；
  - `ExitCounts`：`closeNow`→`exitWarnings`（`close.go:131`）。
- HTTP goroutine 持锁调 `Submit` 时：`turn.record`→`emitState`→`snapshot`→`FollowUps`（`turn.go:241-245`）。
- HTTP goroutine 持锁入队后调 `NotifyQueue` 时：同样会走到 `FollowUps`。

0.9 只写了 follow_up“进队列”，没写队列用哪把锁。

**其他缺口：**

- **`Run` 异常返回时锁没人放。** 回合中被 SIGINT 打断（`run_turn.go:214-218`），或者 `BeginTurn` 报错，`Run` 返回时锁还被占着。后续 HTTP 一直得到 `input_busy`，而不是 `host_changed`。
- **“停止”按钮没写怎么读“当前回合”。** 如果停止也用 TryLock 拿输入锁，碰巧和别的发送同时到达时，会被误判为“输入中”。
- **TryLock 会误拒。** 两个标签同时发送，或发送正赶上 `TurnStarted` 那一瞬间，都会得到 `input_busy`。这与“正在处理上一条输入”的提示不符。用户定的语义是“收尾期间拒绝”，不是“锁竞争时拒绝”。

**被拒的发送会不会丢消息：** 不会。409 时文字留在输入框（第 500 行），而且插话和 follow_up 都只在“当前回合”非空时才进 `Submit` 或队列。在 `TurnInputEnded` 之前完成的 `Submit` 都会记进 `t.steers`，`Outcome` 能读到（`run_turn.go:198`）。在 `TurnInputEnded` 之前入队的 follow_up 一定会被 `runTurns` 末尾取到，或者计入退出告警。所以只要把释放点写对，用户定的语义成立。

建议修正（不改方案，只把锁写成可执行的规格）：

1. 不要让一个 `sync.Mutex` 跨回调一直持着。改成“短互斥锁加状态字段”：web 前端每个会话一个短锁 `inMu`（只在下列临界区内持有），保护 `turn *host.Turn`、`wrapping bool`、`closed bool`。
2. 各回调的动作：

   | 位置 | 动作 |
   |---|---|
   | `TurnStarted(t)` | `inMu` 内设置 `turn = t`、`wrapping = false` |
   | `TurnInputEnded` | `inMu` 内设置 `turn = nil`、`wrapping = true`，出锁后调 `t.CloseInput()` |
   | `BeforeRead` | `inMu` 内设置 `wrapping = false`；返回 false 时同样先清标志 |
   | `Run` 返回（跑 `Run` 的 goroutine） | `inMu` 内设置 `wrapping = false`、`closed = true` |
   | `ExitStep(StepCloseInput)` | `inMu` 内设置 `closed = true`。这时循环 goroutine 不持 `inMu`，不会卡死 |

3. HTTP 发送在 `inMu` 内判断：
   - `closed`：409 `host_changed`；
   - `wrapping`：409 `input_busy`；
   - `turn != nil`：插话调 `Submit`，follow_up 入队；
   - 其他情况：经 InputSource 送一行。

   `inMu` 用阻塞的 `Lock`，不用 TryLock。拒绝只由 `wrapping` 决定，不由锁竞争决定。
4. 锁顺序写死：`inMu` → 队列锁（叶子锁）。
   - `FollowUps`、`TakeFollowUp`、`ExitCounts` 只拿队列锁；
   - `ReturnSteers`、`TurnEnded`、`AfterTurn`、`Frontend.State`/`Event`/`Notice` 都不拿 `inMu`。
5. “停止”在 `inMu` 内读出 `turn`，出锁后调 `Cancel`。
6. 在文档里写明这样做的效果：持锁区间从 `TurnInputEnded` 一直延续到下一回合的 `TurnStarted`，中间包括下一回合的 UserPromptSubmit hook 和首条命名。这段时间内的发送都得到 `input_busy`。
7. 测试补两条：
   - 回合 N 收尾时队列里有 follow_up，断言回合 N+1 正常开始、其间的插话可以 steered（会在 `TurnStarted` 卡死的实现应在这里超时失败）；
   - 回合中调 `Close`，断言 `Done` 在限定时间内关闭，登记槽已释放。
8. 反向验证：把释放点去掉（`TurnStarted` 改为加锁），第一个用例必须失败。

### R9S-2 CORE_CORRECTIVE（user_visible_effect: true）：`Run` 以“其他错误”返回时没人调 `Session.Close`，跑 `Run` 的 goroutine 一直等 `Done`

证据：

- 第 550 行写：“三种情况都由跑 `Run` 的 goroutine 在 `Run` 返回、`Session.Done` 关闭后调用 `wiring.Session.Close`”。
- 回合出错、又没有挂起的退出时，`Run` 只返回错误，不关闭会话（`loop.go:386-395`，注释写“the caller's deferred Close does the rest”）。chat 用 `defer sess.Close(host.CloseExit)` 关闭（`chat/chat.go:297`）。
- 被接管时 `Run` 也不关闭会话。0.9 第 251 行写了“web 前端关闭该会话（同 ACP 的 `watchTakeover`）”，这条路径已覆盖。但“其他错误”这一类（第 548 行）只写了“写日志、推 `notice`”。
- web 不设 `TurnRunner`，`BeginTurn` 不会出错。所以这条路径主要来自首条消息命名写库失败（`run_turn.go:134-137`），比较少见，但确实存在。

失败场景：

1. 网页会话的 `Run` 因写库失败返回。
2. 跑 `Run` 的 goroutine 去等 `Done`，等不到。会话锁和登记槽一直被本进程占着，会话表里这个会话仍是 `web_self`。
3. 用户再发送：
   - 循环已经不读 InputSource，这一行会排在队列里，不会运行；
   - 走打开路径时会碰到 `ErrSessionHeldInProcess`，按第 495 行“已在本进程托管”处理，也落到这个已经停掉的会话上。

   结果都是“发出去却不运行”，直到 30 分钟后空闲释放调 `Close` 才解开。

建议修正：

- 把第 550 行改为：跑 `Run` 的 goroutine 在 `Run` 返回后**一律**先调 `Session.Close`（错误类用 `CloseError`、接管用 `CloseTakenOver`，其余用 `CloseExit`；`Close` 是幂等的）；
- 再等 `Done`，再调 `wiring.Session.Close`，最后从会话表摘掉这个会话；
- 测试：让首条命名写库失败，断言 `Done` 关闭、`host` 回到 `none`、下一次发送重新打开会话。

### R9S-3 CORE_CORRECTIVE（user_visible_effect: false）：两条 0.8 留下的测试与输入锁矛盾，按输入锁的语义已经构造不出来

证据：

- 第 893 行“宿主接入”的测试里还有两条 0.8 的写法：
  - “回合收尾窗口里插话得到 `returned`，只运行一次且页面不回填”；
  - “回合结束与插话竞争得到 `started` 时改走输入行”。
- 0.9 有了输入锁以后：
  - 收尾窗口里的发送得到 409 `input_busy`（第 500 行，第 891 行的测试也这么写），不会进 `Submit`；
  - “当前回合”非空时 `s.turn` 一定非空（`TurnStarted` 在 `BeginTurn` 之后，清空在 `Finish` 之前），所以 `Submit` 只可能返回 `steered`、`returned`（插话收件箱已满或已关闭）或 `rejected`，不会返回 `started`。
- 第 506 行对 `started` 的说明（“HTTP 判定回合中、调用前回合已结束”）同样已经不会发生。

影响：

- 实施时这两条测试只能删掉或写成假测试；
- 和第 891 行的期望互相矛盾，验收无法判定。

建议修正：

- 删掉这两条测试，改为：
  - 回合进行中、模型已结束但 `TurnInputEnded` 之前插话，得到 `returned`，本回合完成后作为下一回合运行一次，页面不回填；
  - 回合被取消时，同一条经 `ReturnSteers` 回填。
- 第 506 行注明：有输入锁后 `Submit` 不会返回 `started`，映射保留只作防御。

### R9S-4 CORE_CORRECTIVE（user_visible_effect: true）：续接沿用的“共用函数”范围没划清，照 `run.go:170-215` 整段抽取会带上进程级的 cwd 守卫

证据：

- 第 253 行写：“照 `suga chat --resume` 的顺序（`internal/cli/run.go:170-215`）……这一段从 `runPersonalWithOptions` 抽成 chat 与 web 共用的函数”。
- 这个行号范围里不只有沿用模型和 agent，还有两步进程级的处理：
  - `effectiveWorkspace()`；
  - `guardResumeCwd(..., mode == "chat" && isTerminalInput(stdin), ...)`（`run.go:190-205`）。
- `guardResumeCwd` 会做两件事：
  - 在终端里询问，并可能把**进程**切到会话目录；
  - 非终端时，会话目录与进程目录不同就直接拒绝。
- `applyAgent` 还会往 `stderr` 打印启动行（`agent_flag.go:205-217`）。

失败场景：

- 实施者把 170-215 整段抽出来给 web 用。web 不是终端，于是凡是会话 cwd 与 `suga web` 启动目录不同的续接都会被拒绝，正好违背 0.8 的多目录设计（R7S-1）。
- 如果走的是切换进程目录的分支，会影响同进程里其他会话的相对路径。

建议修正：

- 写明共用函数只包含：
  1. `SessionModelReference`（未显式选模型时）；
  2. `applyAgent`（含 `resumeAgent`），workspace 参数由调用方传入；
  3. `setDispatch(workspace)`。
- 参数是 session id、workspace 和一个日志 writer。
- `guardResumeCwd`、`effectiveWorkspace`、`AdoptSessionCwd` 留在 chat 的调用方。
- web 传会话 cwd；`applyAgent` 的启动行写进服务端日志。

### R9S-5 CORE_CORRECTIVE（user_visible_effect: true）：`host.Open` 的选项仍少了 `StopBackground` 和 `ApprovalMode`

证据：

- chat 传了 `StopBackground: opts.StopBackground`（来自 `sugahooks.StopBackground()`，`cli/chat.go:128`）和 `ApprovalMode`（`chat/chat.go:282-283`）。R8S-2 的建议列表也含 `StopBackground`。
- 0.9 时序图里的选项（第 470 行）和第 252 行都没有这两项。
- `wiring.Session` 不带 `StopBackground`（`wiring/session.go:25-42`），它是 cli 侧读出的配置。`internal/web` 的依赖清单（第 274 行）不含 `internal/hooks`，所以 web 自己读不到，只能由工厂交给它。

影响：

- 用户配置了 `hooks.stop_background: true` 时，chat 把 Stop hook 当后台任务跑。网页会话却在每个回合后进入前台 Stop 等待：
  - 会话头的阶段显示 stop_wait；
  - 下一条发送会中断等待，hook 的回复变成 lost reply；
  - 同一会话在终端和网页上的行为不一样。
- 没有 `ApprovalMode` 时，`State.Session.Mode` 为空，会话头显示不出审批档位。

建议修正：

- 工厂返回值（或 `web.Deps`）带上 `StopBackground` 与审批档位，web 原样传给 `host.Open`；
- 第 470 行的选项列表补上这两项，`OnTaskNotices` 写明为 nil；
- 测试：`stop_background` 打开时，网页回合结束后 State 不进入 stop_wait，Stop hook 以任务形式出现。

### R9S-6 SUGGESTION：几处细节

- **按会话排队的行显示为 `started`。** “当前回合”为空、但循环已经从投递或任务唤醒取到输入、正准备开回合时，发送会经 InputSource 送一行并返回 `started`，实际上要等那个回合结束才运行。消息不会丢，排队数也会经 `FollowUps` 带出。建议页面以 State 的阶段为准显示，或者这时返回 `queued`。
- **第 562 行的残留表述。** 仍写着“任务结束即时发 State”（R8S-6 已指出，`wake_on_exit` 关闭时不成立）。空闲释放已改为现查，所以这里只影响页面上的任务数，建议更正表述。
- **依赖清单。** 空闲释放要调 `tasks.Manager.List`，`internal/web` 的依赖清单（第 274 行）应加 `pkg/agentcore/tasks`，或者写明经 `Deps` 的闭包取得。
- **`ExitCounts` 的口径。** 第 542 行写“返回 follow-up 队列长度”。建议写明它包含 InputSource 里还没被读取的行，与第 502 行“并入 `FollowUps` 计数”一致，退出告警才不会漏数。
- **`cwd_missing` 的判定。** 第 497 行没写怎么识别。建议在调工厂之前对会话 cwd 做 `os.Stat`，不存在就返回 409。不要去匹配 `OpenCLI` 或 hook `WithDir` 的错误文本。
- **“释放中”与会话表锁。** 第 255 行“先在会话表锁内把会话标为‘释放中’，再 `Session.Close`”，建议写明 `Close` 在会话表锁之外执行（`Close` 里有 SessionEnd hook），否则会拖住所有会话的 HTTP 请求。另外，“正好开始的回合被取消，其投递按 discarded 结算”：这条回合实际是被取消的，按 `SettleTurn(…, false)` 走失败结算（`steer.go:191-203`），措辞可以按实际改。
- **R7S-13 遗留。** 第 266 行把 `KindWeb` 列为 `internal/host` 的唯一改动，但第 524 行（“不改 `internal/host`”）和结论（“不再改 `internal/host` 与 `internal/chat`”）仍是旧说法，建议统一。

## 结论

BLOCKED。

阻断项 1 条：

- R9S-1：用户定的“输入独占锁、收尾期间拒绝”在语义上成立，被拒的发送也不会丢消息。但持锁区间只写了拿锁的点，没写放锁的点。照写实现时有两处卡死：
  - 收尾后紧接 follow_up、退回插话或推回的下一回合，`TurnStarted` 重入加锁，卡死；
  - 回合中退出时，`closeNow` 在同一个 goroutine 里调 `ExitStep(StepCloseInput)`，卡死。

  `FollowUps`、`ExitCounts` 等在持锁期间同步回调的方法与锁的关系也没写。修法只是规格上的补充：改为短锁加 `wrapping` 标志，写明各回调的动作和锁顺序。不改用户定的方案。

另有 CORE_CORRECTIVE 4 条：

- R9S-2：`Run` 以“其他错误”返回时，需要由 web 先调 `Session.Close` 再等 `Done`；
- R9S-3：两条旧测试与输入锁矛盾；
- R9S-4：续接沿用的抽取范围要排除 `guardResumeCwd`；
- R9S-5：`host.Open` 缺 `StopBackground` 与 `ApprovalMode`。

以及 1 组 SUGGESTION（R9S-6）。R8S-2、5、6、7、8、9、10 已闭合；R8S-3、4、11 基本闭合，剩余部分见上。

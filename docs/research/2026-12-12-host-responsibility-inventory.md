# suga 宿主核心抽取：事实盘点

- 仓库：`inhere-tools/suga`，HEAD `cd0c0431`。以下路径都相对仓库根。
- 盘点方式：只读。行号是盘点当时的状态；标“未核实”的条目没有直接读代码确认。
- 缩写：C=`internal/chat`，W=`internal/wiring`，A=`internal/acpserver`，P=`internal/personal`，PP=`internal/personal/process`，S=`pkg/sugasdk`，E=`test/ptye2e`。

## 0. 总体结构

- chat 的入口是 `C/chat.go:232 Run(ctx, runner, opts, stdin, stdout, stderr, hooks)`，共 1000 行，已经顶到 GR104 上限。它依次完成以下工作：
  - 会话打开：chat.go:259-298
  - claim 与会话锁：chat.go:333-347
  - 输入源与历史：chat.go:361-412
  - 渲染器：chat.go:466-492
  - 空闲整理：chat.go:499
  - Asker 绑定：chat.go:502-505
  - chatState：chat.go:512-523
  - 进程登记：chat.go:530-547
  - SessionStart：chat.go:555-561
  - 退出 defer：chat.go:565-605
  - 主循环：chat.go:622-775
- 单个回合由 `C/chat_turn.go:168 runTurn` 和 `runOneTurn` 完成。它们依次处理：held 消息、投递回执、UserPromptSubmit、`runner.Run`、PostToolUse、插话退回、通知、Stop hook、空闲整理、nudge 与 go 链。
- 宿主状态和终端对象混在同一个结构里：
  - `chatState`（chat_turn.go:27-147）同时持有 `source *chatInputSource`、`render *Renderer`、`title`，以及 server、bgStop、idle、tasks、sendSettled、sessionHeld、turnDeliveries 等宿主状态。
  - `chatInputSource`（C/chat_input.go:81-212）既是终端行编辑器（`terminal *lineedit.Terminal`，:131），又是宿主的输入队列：`deliveries` 在 :165，`deliveryStates`/`deliverySeen`/`deliveryWaiters` 在 :170-174，`taskWake`/`taskNotice`/`taskPending` 在 :178-183。
  - 下沉时必须先把这两个结构拆开。

## 1. 职责清单

列说明：
- “耦合点”指 chat 实现里依赖终端的具体调用。
- “ACP / run / sdk”列写现状。
- “难点”指下沉时会遇到的障碍。

| # | 职责 | chat 中的实现位置 | 与终端的耦合点 | ACP 现状 | run 现状 | sugasdk 现状 | 下沉难点 |
|---|---|---|---|---|---|---|---|
| 1 | 回合循环与输入合流（键盘、投递、Stop hook 回复、任务唤醒） | `nextChatInput` C/chat.go:821-914：两段 select，先取已到的键盘事件（:836），再等待 `source.Next()`、`stopDone`(:877)、`taskWake`(:843/887)、`deliveries`(:855/899)。投递合并见 `takeDelivery` C/chat_delivery.go:23，上限 `deliveryMergeLimit=10`(:17)。主循环在 chat.go:622-775 | 等待前先调 `source.Request(render.Prompt(...))`（:822）画提示符；`render.External(text)` 回显注入文本；`fmt.Fprintln(source)` 输出 Stop notice；键盘事件和投递队列在同一个 `chatInputSource` 里 | 无队列。每次 `Prompt` 请求就是一个回合（A/server.go:322-469）；回合进行中再来的 Prompt 会被拒绝（`state.cancel != nil` → InvalidParams，:330） | 只有一次 `runner.Run`（cli/run.go:530） | `Session.Send` 每次调用一个回合，`claimRequest` 防止并发（S/session.go:185、353） | 合流 select 与 `Request`/`Prompt` 绘制、`AckActivity`/`CompleteLine`（:917-939）是交织在一起的；`injected` 文本永远不会被当作命令处理，这条规则写在主循环的 switch 里（chat.go:680-685） |
| 2 | Tab 排队的 followup | C/followup.go：`queueFollowUp`(:102)、`runQueueCommand`(:147)；`runTurn` 回合结束后取 `takeFollowUp`（chat_turn.go:175） | 只能由键盘 Tab 产生 | 无 | 无 | 无 | 实质是宿主队列的一部分，可以和第 1 项一起下沉 |
| 3 | steer 插话、被退回的插话 | 键盘插话：`turnInput.insert` C/steering.go:200-272，调 `runner.Steer`(:238)。`suga send --steer`：`chatState.deliver` C/steer_send.go:44-104、`insertSendSteer`(:118)。退回：`steerReturns(result.ReturnedSteers, turnEnd.unaccepted())` chat_turn.go:401。未完成的回合用 `putSteersBack`（:514，放回输入行）并对 send 方结算 `ErrDiscarded`；已完成的回合把退回内容转成下一回合 `steerTurnOf`（:520-521）。Runner 侧拒收发生在 P/steer.go:96-112（inbox 关闭或空文本时 accepted=false），入口是 `Runner.Steer` P/steer.go:318 | `render.SteerWaiting/SteerLate`；`source.putBackLine` 把文字放回编辑行；回合中输入的是 `:undo` 一类命令时用 `render.Hint` 提示并退回（steering.go:205-232） | 无 steer | 无 | 有 `Session.Steer`（S/session.go:447-466），只透传给 `Runner.Steer`；没有退回处理（未核实 Send 是否把 ReturnedSteers 交给调用方） | 退回语义分两条路：“放回键盘输入行”只适用于终端，“转成下一回合或结算 send 回执”是宿主语义。`turnInput` 同时持有键盘生成号 `gen` 与宿主语义（steering.go:62-110） |
| 4 | hooks：SessionStart / UserPromptSubmit / PostToolUse / Stop / SessionEnd / PreToolUse | Client 在 cli/chat.go:22 由 `sugahooks.New` 构造。SessionStart 在 chat.go:555-561（`state.pendingContext` 收集附加上下文）。UserPromptSubmit 在 chat_turn.go:291-298。PostToolUse 在 :348-364（emit 回调中）。Stop 在 :466-476（`hooks.StartStop` 返回 Wait，由主循环 `stopDone` 消费；回复 `block`+reason 时作为注入回合，见 chat.go:877-886）。SessionEnd 在 chat.go:603。PreToolUse 由 `SetCallRewriter(newToolGate(...))` 接入（chat.go:251-253，C/hooks_gate.go）。trace 记录在 `recordHooks` C/hooks_record.go:28 | 结果都输出到终端：`showHookNotice(stderr/errWriter)`；PostToolUse 前后要 `render.stopThinking/startThinking`；Stop 等待期间键入任意内容会打断 Stop（`processChatInputEvent` 在 :917-939，`lostReply` 的处理见 chat_turn.go:300-305、chat.go:594-599） | 全部没有：A 不 import `internal/hooks` | 全部没有：cli/run.go 不用 sugahooks | 没有 sugahooks；SessionOptions.Hooks 是 `agentcore.Hook`，属于另一个层次（S/types.go:60-61） | Stop 的 Wait 与“下一次输入”交织（任何输入都会 Interrupt 它，`lostReply` 并入下一回合）；`stopHookActive`、`bgStop.takeBlocked` 两个标志跨回合存在；`internal/hooks` 也被 W/localenv.go 引用 |
| 5 | StopBackground（Stop hook 作为后台任务运行） | C/stop_background.go:24-84：用 `tasks.Start(Kind:"hook", NoEndNotice)` 跑 Stop，新的 Stop 会杀掉旧的；阻断结果通过 `takeBlocked` 传到下一回合（chat_turn.go:306）。开关是 `sugahooks.StopBackground()`（internal/hooks/hooks.go:150），在 chat.go:562-564 装配 | 无直接终端调用；失败时用 `render.Notice` 提示（chat_turn.go:473） | 无 | 无 | 无 | 依赖 tasks.Manager 与 sugahooks，本身和终端无关，可以直接下沉 |
| 6 | 后台任务：启动、完成通知、唤醒、退出处理 | 管理器 `wiring.NewTaskManager(onEnd)` 在 cli/run.go:213-220，回调往 `wake` chan 写一个信号；只有 chat 且 `WakeOnExit` 时才把它传给 chat（:250-255）。chat 在空闲时由 `taskWake` 唤醒（chat.go:843-854），`taskNotice` 调 `opts.Tasks.TakeNotices` + `personal.TaskNoticeText`（chat.go:402-411）。回合内的通知由 personal 层在每次请求前注入（P/tasks.go:103-131 `takeTaskNotices`），这一层所有宿主都有。退出：taskManager 在 runtime 关闭前 Close，任务被杀（cli/run.go:230、211 的注释） | 唤醒回调里调 `render.AgentTaskSummaries(infos)`；`render.External(text)` | 每个 ACP 进程一个管理器（cli/acp.go:46-54），onEnd 为 nil，**不唤醒**：通知要等下一次 Prompt 才进入；连接关闭时杀任务 | 回合结束后如果还有运行中的任务，再跑一个注入回合要求模型等待或杀掉，之后 `KillSession`（cli/run.go:708-728） | `wiring.Open` 没有传 Tasks（S/session.go:98-104）；SDK 是否有后台任务能力未核实，看起来没有 | 唤醒需要“宿主空闲时自己起回合”，ACP 协议本身没有 agent 主动起回合的机制；chat 与 run 的退出策略不同（杀掉 vs 先催一轮再杀） |
| 7 | 空闲整理与调度 | C/chat_idle.go：`newIdleConsolidation`(:65) 用 `schedule.Idle` 运行 `runner.Compact`；Touch/Pause/Resume/EndTurn/Compacted/Close(:81-136)；schedule 事件写入 trace(:167-205)。主循环每次有输入就 `idle.Touch()`（chat.go:667）；回合开始 Pause（chat_turn.go:277），结束 EndTurn（:479） | `render.Hint` 的三条状态行（chat_idle.go:138-158 内 `c.render.Hint(...)`），依赖 `*Renderer` | 无 | 无 | 无（SDK 有 `Session.Compact` 手动入口，S/session.go:482） | 只依赖 Renderer.Hint，换成事件回调即可。R6S-13 提出“空闲释放会杀运行中任务”，在 chat 里不存在（chat 不释放 runtime） |
| 8 | 进程登记 / socket 服务 / deliver / status / ping / takeover | `registerChatProcess` C/session_name.go:57-93：`process.List` → 解析短名 → `process.StartMessages(root, sid, name, cwd, [FeatureImages, FeatureHops], deliver, status)`。deliver 回调是 `state.deliverRequested`（steer_send.go:39），status 回调是 `inputSource.DeliveryState`（chat_input_delivery.go:146）；`SetTakeover(state.takeover)` 在 chat.go:545。忙闲状态由 `server.SetBusy` 设置（chat_turn.go:311-313、396-398）。协议在 PP/process.go：Record :22-42，Request :118-148（Hops :132、ID :148），Response :155-175，handle :487-591（ping :495-498，status :501/:622，takeover :505，deliver :509） | 登记失败只在 stderr 打一行（chat.go:536-542）；短名的提示文字直接写 stderr（session_name.go:86-90） | 不登记（C/session_claim.go:24-27 注释写明） | 不登记 | 不登记 | 见第 4 节：PP 全面按“一个 pid 一份记录、一个 socket”设计 |
| 9 | 投递状态机（消息 id 去重、回执、wait-processed） | `enqueueDelivery` C/chat_input_delivery.go:17-85：去重靠 `deliverySeen`，状态记在 `deliveryStates`，等待者在 `deliveryWaiters`。状态转换 `recordDeliveryStateLocked`(:94)、`deliveryStateErr`(:130)、`DiscardQueued`(:155)。回合结束 `settleTurnDeliveries` C/chat_delivery.go:67；held 用 `holdQueuedDeliveries`(:96)。状态常量 queued/steered/processed/failed/held/discarded 在 PP/process.go 约 :100-110 | 这些状态挂在 `chatInputSource` 上（和键盘共用锁 `s.mu`） | 无 | 无 | 有 `RequestStatus`（S/session.go:406），这是 SDK 自己的请求 id，和 socket 协议无关 | 状态机本身和终端无关，但它的 mutex 和 closed 标志与终端输入源共用 |
| 10 | hops 防环 | 发送端：W/session_message.go:211-218，`Hops: personal.TurnHops(ctx)+1`；回合 hops 由 `RunRequest.Hops` 经 `WithTurnHops` 写入（P/runner.go:374-378、616）。接收端 `shouldHoldSessionMessage` C/session_message.go:71-76（`hops >= appconfig.SessionMessageMaxHops()` 时 hold）；hold 的内容在下一次键盘回合前作为 `SteerSourceHeld` 预注入（chat_turn.go:246-260）；本回合 hops 取自 `in.hops`（chat.go:766） | `render.Hint(sessionQueuedHint...)`（steer_send.go:58）；退出时打印 held 计数（chat.go:574-576） | Record 不声明 FeatureHops，因为根本不登记 | 无 | 无 | hold 之后要等“人的下一次输入”才释放，这个语义以终端前端为前提；Web 前端需要等价的“人输入”信号 |
| 11 | 短名分配 | `resolveChatShortName` C/session_name.go:36-55，用 `process.TakenNames(records, os.Getpid())`；结果持久化用 `runner.SaveSessionShortName`（:78）。目录名取自 `chatNameDir`（:95） | 无（notice 写 stderr） | 无 | 无 | 无 | `TakenNames` 按 ownPID 排除（PP/shortname.go:102-106），同进程多会话会重名 |
| 12 | 会话间消息 session_message | 工具侧在 W/session_message.go：`Peers` :67-85（:77 排除 `PID==os.Getpid()`）、禁止发给自己 :112、`senderOf` :190-197（取第一条本 pid 的记录）。接收侧见第 9、10 项 | 无 | 工具可用，但发送方没有登记，`senderOf` 返回空 Record（:189 注释：run/ACP 从不登记） | 同 ACP | 未核实（SDK 是否注册该工具） | 三处都用 pid 识别“自己”，需要改为用 ctx 中的会话 id |
| 13 | 续开 claim 与 takeover | `claimSession` C/session_claim.go:71-122：只在 `source=="resume"` 时调用（chat.go:333-339）。用 `process.ClaimSession` 拿 claim 锁，`FindLive` 找出其他活进程；有冲突时拒绝，或在 `--takeover` 时 `RequestTakeover` + `WaitGone`；接管方标识是 `strconv.Itoa(os.Getpid())`（:98）。`holdSessionLockAfterTakeover` :126-141（takeover 后最多等 5s 让对方放锁）。被接管方：`chatState.takeover` :143-150 用 `takenOverError` 作为 cause 取消 Run ctx，`reportTakenOver` :160 输出一行后正常退出。claim 锁在登记之后释放（chat.go:548） | 拒绝或接管时的文字写 stderr；`isBusy` 读 `chatInputSource.busy`（session_claim.go:152） | 不检查（LoadSession 不 claim） | 不检查 | 不检查 | 被接管方的“退出”是取消整个 chat 进程的 Run；多会话进程里只应结束一个会话。`FindLive`/`WaitGone` 按 selfPID 排除（PP/takeover.go:78-86、156-176） |
| 14 | 会话锁 | chat 整个生命周期持有锁：`runner.HoldSessionLock`（P/gate.go:221-255，进程内用 `heldLocks` 去重，重复持有返回 no-op）。run/ACP/SDK 每个回合在 `Runner.Run` 里取锁（P/recovery.go:20-28 注释、P/runner.go:574） | 无 | 每回合 | 每回合 | 每回合 | `HoldSessionLock` 在同一 Runner 内对同一会话重复调用会返回 no-op（gate.go:228-232），进程内重复认领不会报错（R6S-11） |
| 15 | origin 与 MarkSessionUsedInteractively | 创建会话时记 `OriginChat`（chat.go:262、284、291）；续开时调 `markInteractivelyUsed`（chat.go:225-229，调用点 :275、:282）。实现在 P/session_origin.go:48-67，只对 run/acp 来源的会话打标 | warning 写 stderr | 创建会话记 `OriginACP`（A/server.go:224）；LoadSession 不打标 | `OriginRun`（cli/run.go:652、673、679）；续开不打标 | `OriginSDK`，或由宿主覆盖（S/session.go:87-93；`Runner.SessionOrigin` P/session_origin.go:26） | 打标条件是“交互式续开”。Web 属不属于交互式需要定义；目前打标只发生在 chat |
| 16 | 审批与提问 | 详见第 2 节。chat 在有终端时把 `chatAsker{source, render, notifier}` 绑到 `opts.Asker`（chat.go:502-505）；没有终端时不绑定，Ask 返回 `ErrCannotAsk`，调用方按拒绝处理 | `chatAsker.Ask` C/ask.go:49-58：`render.suspendStatus`，桌面通知，`presentation` 用 `render.ApprovalDiff(q.Tool)`（diff 取自渲染器记下的待执行调用）+ `render.ApprovalDetails/ApprovalPrompt`，然后 `source.Ask` 在终端读一行（ask.go:118-245） | `permissionHook` 走 ACP `RequestPermission`（A/policy.go:212-333） | `policyApprover`，不提问（W/runtime.go:287） | 宿主提供 `tools.Approver`；为 nil 时全部拒绝（S/types.go:66-67） | Question 没有 kind 和选项；主链的 diff 依赖 Renderer 的状态；`ErrAskCancelled` 定义在 C |
| 17 | 记忆确认 | `chatMemoryConfirmer` W/memory_runtime.go:233-277，经 Asker 提问，回答 y/a/其他；判定探针 `memoryJudgeChat{probe: asker}`（W/runtime.go:317） | 同第 16 项 | `ConfirmMemory` A/memory_confirm.go:27-70，只有 allow/reject 两个选项 | 未接 confirm（run 的行为未核实） | `MemoryConfirm func(ctx, req) bool`（S/session.go:157） | 同上 |
| 18 | 子 agent 进度与 worker 审批 | 进度：Renderer 处理事件（C/render_agents.go），运行中计数来自 `opts.Tasks.List(sessionID)`（chat.go:452-455）。worker 审批：`askWorkerInPlace` W/chat_approver_ask.go:186-226 分层（origin/danger/outside/trash/policy），worker 的 diff 由 `chatAsker.workerDiff` 用 `diffview.Call(q.Workspace, q.Tool, q.Args)` 生成（C/ask.go:78-89）。`task approve/deny` 走 `wireTaskApprovals`（W/runtime_worker.go:84-95） | 渲染与提问都走终端 | `permissionHook.AskWorker` A/worker_ask.go:59-158，只处理 policy 层，其他层直接拒绝（:63-65） | 无 Asker | 由宿主 Approver 判定（S/worker_ask_test.go:17-19 注释） | 各宿主对 worker 各层的覆盖不一致 |
| 19 | 本地命令 | 分发在 chat.go:686-762。纯终端或显示类：`:help` `:usage`（读 chatStats）、`:diff` `:code`（读 Renderer 缓存）、`:queue`、`:image`（待发图片）、`!cmd`/`!!cmd`（`native.LocalCommand` 在本机 shell 运行，输出到 source，C/local_cmd.go:79-135）。需要宿主或 Runner 能力的：`:compact`（runner.Compact + idle.Pause/Compacted/Resume，chat.go:714-726）、`:session [pin]`（SaveSessionMeta，chat_commands.go:353-370）、`:model`（ModelSwitch）、`:tasks [-k]`（tasks.List/Kill，chat_commands.go:133-190）、`:bg`（StartFork，chat_fork_bg.go:60）、`:fork`/`:rewind`/`:undo`/`:checkpoints`（runner.Fork/RewindPlan/ApplyRewind/Undo/UndoCore，chat_rewind.go:92-177，chat_undo.go:108-203，chat_undo_worker.go:49-120）、`:go`/`:nudge`（chat_go.go、chat_go_chain.go）、`:context`（ContextParts，chat_context.go:181-260）、`:skills`、`:add-dir`/`:dirs`/`:rm-dir`（SessionDirs） | 所有输出都是 `fmt.Fprintln(s.source, ...)`；回合进行中的命令拦截在 steering.go:205-232 | 无本地命令；只有 SetSessionMode/ConfigOption 切模式和模型（A/config_options.go:117） | 无 | 有 Compact，没有其他命令 | 命令解析与输出格式化是终端的事，但“回合进行中禁止 undo/rewind/fork/bg”这类约束是宿主规则 |
| 20 | undo / rewind 的确认 | 不经过 `tools.Asker`，直接调 `source.Ask(s.ctx, "", T(...))`：chat_undo.go:192、chat_rewind.go:103、chat_undo_worker.go:109。回答由 `undoConfirmed` 判定；没有终端时打印 notty 后取消（chat_undo.go:188-191） | 直接依赖终端输入源 | 无 | 无（另有 `suga undo` CLI，cli/undo.go） | 无 | 这是第二条提问通道，Web 前端也需要 |
| 21 | 桌面通知 | `chatNotifier` C/notify.go:22-65：向 stdout 写 OSC 9 或 BEL；回合超过 `NotifyAfter` 时通知（chat_turn.go:463-465），等待审批时也通知（ask.go:52） | 写 stdout 的转义序列；`WT_SESSION` 环境探测 | 无 | 无 | 无 | 纯终端，留在前端 |
| 22 | 中断与回合取消 | 提示符处：Ctrl-C 两次才退出，`takeInterrupt` + `exitConfirmWindow=3s`（chat.go:645-651，:968）。回合中：`turnInput.handle`/`endTurn` 取消 turnCtx，`keyExit` 时 `errExitChat`（steering.go:173-198、32；chat_turn.go:493-498）。提问中：Ctrl-C/Ctrl-D 返回 `errAskCancelled`（包裹 context.Canceled，ask.go:13-21）。被接管时取消 Run ctx（session_claim.go:143） | 按键来自 lineedit/pump（`turnKey`，C/input_pump.go:42） | `Cancel` 通知取消当前 turnCtx（A/server.go:531-543） | 进程信号（未核实具体处理） | `Session.Cancel`（S/session.go:382） | “取消本回合”与“退出整个会话”在 chat 里共用按键语义 |
| 23 | 用量与状态显示 | 回合状态 `render.Status(result, elapsed, deliveredCount)`（chat_turn.go:446/452），`:usage` 用 `BuildChatUsage(chatStats)`（chat_commands.go:420），退出汇总 `chatStats.print`（chat.go:972-1000）。数据源是 `personal.RunResult`（Usage/SessionUsage/LastInputTokens）、emit 中的 usage/budget 事件、`runner.ModelSettings`、`runner.ContextThreshold` | 全部由 Renderer 与 layout 格式化 | `usageUpdate`（A/usage.go:48），经 SessionUpdate 推送（server.go:441-509） | `runSummary`（cli/run.go:688-702，借用 `chat.ModelLabel`/`chat.FormatElapsed`） | `Result` 字段 | 数据是共用的，格式化各宿主自己做；run 反向依赖 C 的两个格式化函数 |
| 24 | 上下文通知 | cli 用 `wiring.ContextNotices(...)` 生成（cli/chat.go:77-80），chat 在 stderr 打印一次（chat.go:300-305） | stderr | 只写日志（chat.go:299-301 的注释） | 只写日志 | 未核实 | 低 |
| 25 | 受保护配置提示 | chat：横幅中显示（C/protected_banner.go:12），横幅显示后由 `OnBannerShown` 推进快照（chat.go:609-612，cli/chat.go:83-92） | Renderer 横幅 | 有一次性提示（测试 cli `ACPProtectedNoticeOnce`；实现位置未核实） | stderr 打印、不推进快照（cli/run.go:281-286） | 有（S/protected_notice_test.go） | “何时推进快照”是宿主语义 |
| 26 | 退出流程 | defer 依次执行（chat.go:565-605）：`DiscardQueued` 让排队投递失败、held 计数、未跑的 followup、`discardPendingSendSteers`、`steersDropped`、`!!` 残留、Stop Wait 的 Interrupt 与 lostReply、SessionEnd hook；随后关闭 idle、输入源、process server 和会话锁，最后打印 exit summary（:315、:318-326） | 全部是 stderr 警告；`render.endThinking`（:621） | 回合结束即清理；连接关闭时杀任务 | `finishBackgroundTasks` | `Session.Close`（S/session.go:495） | defer 的顺序有语义（例如 render 先下线，process server 在锁之前关闭） |
| 27 | 会话打开与 handoff（补） | `--from` 走 `runner.Handoff`，`--resume`/`--session-id`/新建分别处理（chat.go:259-298）；`SetupSession`（add-dir、cwd 采纳，cli/run.go:236-249）；续开时 `showLastReply`（chat.go:616-618，:779） | 打印 `session id:` 行；Renderer.LastReply | NewSession/LoadSession + `replayHistory`（A/replay.go:45） | `openRequestedSession`（cli/run.go:650-686），与 chat 的逻辑几乎重复 | `openSessionID`（S/session.go:124） | 至少四份打开会话的逻辑 |
| 28 | 会话标题与终端标题（补） | 第一条消息时调 `runner.SetSessionTitle`（chat_turn.go:282-287）；终端标题见 C/terminal_title.go | 终端标题是 OSC 序列 | 未核实 | 用 prompt 作 title | 未核实 | 设置会话标题属于宿主职责，终端标题属于前端 |
| 29 | nudge 与 `:go` 链（补） | `nudgeDecide`、`autoPushGate`、`goChainExit`（chat_turn.go:425-519，C/chat_nudge.go、chat_go_chain.go），可能自动推进下一回合 | 用 Renderer 提示 | 只记录 finding（A/server.go:437-439） | `nudgeAfterTurn`（cli/run.go:539） | 未核实 | 是否自动续回合属于宿主策略 |
| 30 | 图片输入（补） | `:image`、Alt+V 粘贴、投递图片 `verifyDeliveryImages`（C/delivery_images.go，steer_send.go:46） | 剪贴板、终端按键 | Prompt 的 Image ContentBlock | `--image` | Prompt.Images | 投递图片的校验属于宿主 |

## 2. 审批与提问全集

### 2.1 `tools.Question` 与取消语义

- 定义在 `pkg/agentcore/tools/asker.go`：
  - `Question{Tool, Details []string, Prompt, Source, Workspace, Args}`，没有 kind 字段，也没有可选回答。
  - `ErrCannotAsk` 用来表示“无人可问”。
  - `BindableAsker.Bind/Ask/CanAsk`。
- 取消语义：
  - `errAskCancelled = fmt.Errorf("确认被取消: %w", context.Canceled)` 定义在 C/ask.go:16，导出名 `ErrAskCancelled` 在 :21。只有 W/chat_approver_ask.go:385 和 :458 用 `errors.Is` 识别它，把 worker 的这次提问按拒绝处理；主链收到它后直接返回 err，回合中止（chat_approver_ask.go:62-64）。
  - `ErrCannotAsk` 在各处都转成 Denied。

### 2.2 经 `tools.Asker` 发出的问题

| # | 类别 | 来源 | Question 字段填法 | 终端回答语法与解析位置 | ACP 对应做法 |
|---|---|---|---|---|---|
| Q1 | 主链写工具审批 | W/chat_approver.go:493-553 `questionFor`，经 `askAndApply` W/chat_approver_ask.go:53 | Tool=调用名，Details=关键参数，Prompt=`ApprovalPromptWithTranslator`（借自 C 的 :549-551）；**不带 Args，不带 Source** | `y/yes`=允许，`a/always`=总是允许，`d/deny`=总是拒绝，其他=拒绝。由 `chatui.ParseApprovalReply`（pkg/chatui/approval.go:21-33）解析，C 用 approval_reply.go:19 转发 | `RequestPermission`，选项 allow/allow_always/reject/reject_always（A/policy.go:281-333）；有 diff，由 `toolDiff` 从 args 生成（:458） |
| Q2 | 规则落盘追问 | chat_approver_ask.go:110 | Tool=`"approval_rule"`，只有 Prompt | `u/user`、`p/project`，其他（含回车）=只存会话。`ParsePersistReply`（chatui/approval.go:46） | 没有：ACP 的 always 只作用于会话（`sessionPolicy.add`，A/policy.go:59） |
| Q3 | 目录外访问 | chat_approver.go:423 `askOutsideDir`，问题由 :472-486 `outsideQuestion` 生成 | **Tool=被调用工具名**，和 Q1 无法区分；只读会话时 Prompt 换成只读版 | `r/ro/read/只读`、`w/rw/write/读写`，其他=拒绝。`outsideAnswer`（chat_approver.go:458-466） | 没有专门问题（outside 层在 ACP 的处理未核实；worker 的 outside 层直接拒绝） |
| Q4 | 危险删除 | W/danger_guard.go:86-116 `confirm` | Tool、Details=命令与原因、Prompt=`host.danger.prompt` | 只有 `yes` 算同意（大小写不敏感，:108），**`y` 不算** | 没有 chat 时 `g.chat==nil` 直接拒绝（danger_guard.go:76-79）。trust 模式放行（:73） |
| Q5 | 外部来源（注入防护） | W/origin_guard.go:258-304 `confirm` | Tool、Details、Prompt=`host.origin.prompt` | `ParseApprovalReply`：y=允许，a=记住片段（`g.origin.Allow`），其他=拒绝（:288-303） | 未核实：guardExternalOrigin 的 chat 参数为 nil 时的行为没有读 |
| Q6 | 回收站溢出时永久删除 | W/trash_guard.go:58-90（Ask 在 :73） | Tool、Details=[detail]、Prompt | `y/yes`（`permanentYes` :43-49） | 无法提问时拒绝（:75，注释 :50-56 写明 run/ACP/SDK 都拒绝） |
| Q7-Q11 | worker 各层：origin（chat_approver_ask.go:228-258，Ask 在 :238）、danger（:277-303，Ask :287，只认 `yes`）、outside（:306-346，Ask :317，`outsideAnswer`）、trash（trash_guard.go:93-117，Ask :102）、policy（:365-392，经 askAndApply，语法同 Q1/Q2） | `workerQuestion`（:445-452） | **带 Source、Workspace、Args**；chat 端用 `host.worker.prompt` 前缀，diff 由 `diffview.Call(Args)` 生成（C/ask.go:67-89） | 各层回答语法见左列 | `AskWorker` 只处理 policy 层，其他层直接拒绝（A/worker_ask.go:63-65）；选项同 Q1（:105-110） |
| Q12 | 记忆写入确认 | W/memory_runtime.go:245-277，问题由 `memoryQuestion` 生成（:279-305） | Tool=`"memory"`、Details、Prompt=`host.memory.prompt` | `y/yes`=允许，`a/always`=本会话总是允许，其他=拒绝（:259-268） | allow/reject 两个选项（A/memory_confirm.go:48-51） |

另有两类不经过 `tools.Asker` 的提问：
- undo/rewind/undo-worker 的确认，见第 1 节第 20 项，用 `source.Ask` 加 `undoConfirmed`。
- 回合中的 nudge 卡顿判断不提问，只是 judge 模型调用。

### 2.3 两套策略的行为差异（已核实部分）

- **规则来源**：
  - chat 的 `chatApprover` 带 `approvalrules` 策略（会话、用户、项目三层，可以追问落盘），在 ModeChat 下装配（W/runtime.go:290-320）。
  - ACP 的 `permissionHook` 用 `runtime.ACPPolicy` 加进程内的 `sessionPolicy`（A/policy.go:39-90），always 只在会话内生效，不落盘。
- **ACP 只读与 trust**：
  - ACP read_only 模式下，非读工具直接 `ErrReadOnly`（:250-252）。
  - trust 且未被 clamp 时直接放行（:264-267）。
- **取消**：
  - ACP 用户取消时返回 `context.Canceled`（:305-307），回合中止。
  - chat 在主链上效果相同，worker 上则按拒绝处理。
- **无人可问**：chat 在非 tty 时 Asker 未绑定，所有问题都 `ErrCannotAsk`，统一拒绝（chat.go:502 的条件）。
- **危险删除、回收站、外部来源**：ACP 与 SDK 只有“拒绝”或“trust 放行”两种结果，chat 可以人工确认。
- **wiring 依赖 chat**：W 导入 `internal/chat`（别名 chatreply），只用审批回答符号与 `ErrAskCancelled`（chat_approver.go:16、241-251、549-551；chat_approver_ask.go:67-117、385、458；origin_guard.go:288-292）。因此 `pkg/sugasdk` 经 W **传递依赖 internal/chat**，用 `go list -deps ./pkg/sugasdk` 可以看到该包；A 不传递依赖 C。

## 3. 包依赖现状

### 3.1 C 导入的 suga 内部包（21 个，括号内为导入它的非测试文件数）

- internal：i18n(25)、personal(23)、personal/process(10)、output/termtext(9)、config(9)、personal/store(5)、hooks(5)、output(3)、diffview(3)、adddir(1)
- pkg：agentcore(13)、agentcore/tasks(7)、chatui(6)、agentcore/tools(6)、agentcore/tools/native(5)、chatui/lineedit(4)、agentcore/redact(4)、agentcore/api(3)、chatui/lineedit/pump(2)、agentcore/schedule(2)、chatui/termtext(1)

已用 `go list -f '{{.Imports}}' ./internal/chat` 核对这份清单。

### 3.2 谁导入了 C

只有 cli 与 wiring 两个包。

- **internal/cli**：
  - chat.go：`chat.Run`、`Options`、`ModelOption`、`SkillInfo`、`ContextReport`、`ContextPart`、`ContextFile`（cli/chat.go:64-200）
  - run.go:492、689、701、734：`chat.ModelLabel`、`chat.FormatElapsed`
  - run_image.go:31：`chat.ModelLabel`
- **internal/wiring**：见 2.3 末条。
- **测试**：W/chat_approver_worker_test.go:228、W/worker_judge_test.go:303 使用 `ErrAskCancelled`。

### 3.3 分层守卫（全仓 4 个 layering_test）

1. `pkg/agentcore/layering_test.go`：
   - agentcore 子树不得导入 agentcore 以外的任何 `github.com/inhere/suga/` 包（:91-104）。
   - 每个包只能导入 `layerAllowed` 表（:38-79）中登记的 agentcore 包（:106-135），覆盖 Imports、TestImports、XTestImports。
   - 影响：宿主核心不能放在 `pkg/agentcore` 下，因为它需要 `internal/personal`、`internal/hooks`。
2. `internal/decide/layering_test.go:17-27`：decide 的传递依赖不得包含 wiring、cli、sugasdk。
3. `pkg/chatui/layering_test.go:10-20`：chatui 不得导入任何 `/internal/`。可以利用这一点：审批回答的解析已经在 chatui 里，W 完全可以直接用 chatui，不必经过 C。
4. `pkg/agentcore/tools/native/codeintel/layering_test.go:38-44`：与本议题无关。

目前没有守卫阻止 W 或 S 依赖 `internal/chat`。抽出宿主核心后，可以新增一条“核心包与 S 的传递依赖里不含 internal/chat”的守卫，属于候选。

### 3.4 GR104 风险：800 行及以上的非测试文件

| 行数 | 文件 |
|---|---|
| 1000 | C/chat.go（已到上限） |
| 1000 | P/runner.go（已到上限） |
| 997 | W/runtime.go |
| 990 | PP/process.go（多会话改造的主要文件） |
| 949 | C/render.go |
| 934 | P/analyze.go |
| 923 | C/chat_input.go |
| 855 | P/compact.go |

A、cli、S 下都没有 800 行以上的文件。chat.go、chat_input.go、process.go、runtime.go 在改动前需要先拆分。

## 4. 进程登记中的 pid 假设（PP）

| # | 位置 | 假设 | 对“一个进程托管多个会话”的影响 |
|---|---|---|---|
| 1 | PP/process.go:310-311 `preferredSocketPath` → `<root>/<pid>.sock`；回退路径 :325-326 为 `<hash(root)>-<pid>.sock`；Start 时用 `os.Getpid()`（:386-387），并且先无条件 `os.Remove(socket)`（约 :404） | 一个 pid 一个 socket | 第二个会话 Start 会删掉第一个会话的 socket 路径并重新 Listen，第一个 listener 成为孤儿 |
| 2 | :392 `recordPath = <root>/<pid>.json`；:393-400 把同 PID、同 ProcStart 的记录认作自己；写入在 :445-449、:469-473 | 一个 pid 一份记录 | 记录互相覆盖；两个 Server 的 SetBusy 和 persistRecord 写同一个文件，state 来回跳 |
| 3 | :459-460 Close 删除 `<pid>.json` 与 socket | 同上 | 任一会话关闭都会删掉同进程其他会话的登记 |
| 4 | :749 扫描要求 `Base == "<PID>.json"`，并且 `trustedSocket(record.Socket, root, PID)`（:353-364） | 文件名、socket 必须由 pid 推出 | 改成每会话一个文件或 socket 后，新记录会被静默丢弃；旧版本二进制也读不到新记录（R6S-10） |
| 5 | :752-758 记录判死后，删除记录和该 pid 的全部候选 socket | 清理粒度是 pid | 多会话共享 pid 时会被成批删除；叠加 PID 复用会误删活进程的 socket（R6S-4） |
| 6 | `recordAlive` :886-897（processExists、ProcStart、socket 探活）；`probeOnce` :928 要求 `response.PID==record.PID && response.SessionID==record.SessionID`；ping 只回 `s.Record()` 那一条的 SessionID（:495-498） | 一个 socket 只对应一个会话 | 共用 socket 时，探测其他会话会因 SessionID 不符被判死，接着被删除 |
| 7 | :509 deliver 要求 `request.SessionID == s.Record().SessionID`；客户端 `Send` :785 强制改写 SessionID | 一个 Server 只有一个会话 | 共用 socket 需要按 SessionID 路由 |
| 8 | Server 结构 :257-271 只有一个 record、一个 listener，以及各一份 messages/status/takeover 回调 | 同上 | — |
| 9 | `Resolve` :936-964 按全名、短名、前缀匹配，多条命中时返回 AmbiguousError | — | 被覆盖掉的会话无法解析；同进程重名的会话会报歧义 |
| 10 | PP/takeover.go:78-86 `FindLive(records, sid, selfPID)`、:156-176 `WaitGone` 按 selfPID 排除；`handleTakeover` :119-133 只对 Server 自己的会话生效；接管方 `by` 是 pid（C/session_claim.go:98） | 自己就是这个 pid | 同进程内的重复认领查不出来（R6S-11）；被接管时退出的是整个 chat Run |
| 11 | PP/shortname.go:102-106 `TakenNames(records, ownPID)` 跳过本 pid | — | 同进程会话可能重名 |
| 12 | W/session_message.go:77 `Peers` 排除本 pid、:112 禁止发给自己、:190-197 `senderOf` 取第一条本 pid 记录 | — | 同进程会话互相看不见，消息来源标错（R6S-3） |
| 13 | cli/data_gc.go:255-260、gc_spill.go:55-61、gc_maintenance.go:128-136 用 `List` 的 SessionID 判断会话活跃 | — | 被覆盖的会话会被判为不活跃；data_gc.go:270 的会话锁还能兜底 |
| 14 | 不依赖 pid 的部分：claim 锁 `claim-<sessionID>`（takeover.go:180）、`AcquireSessionLock`（PP/lock.go:32-49）按 sessionID 加锁，只有展示信息带 pid（:15、:79）；消息 id 格式 `<pid>-<nanotime>`（cli/send.go:215）全局唯一 | — | 这一层兼容多会话 |

## 5. 测试资产（重构回归网）

### 5.1 ptye2e

E 目录下的场景测试都带 `//go:build ptye2e`，驱动真实二进制，通过 `make smoke-go` 运行。与宿主职责直接相关的场景：

- **回合与队列**：chat_smoke、chat_turn（:queue、:tasks、退出时显示 resume 命令）、chat_delivery（回执，failed/held/discarded 时的退出码）、chat_send_image
- **插话**：chat_steer*（同回合、转入下一回合、followup、abort、send、hook 等）、chat_pre_injected（held 与混合退回的存储）
- **hooks**：chat_hooks_eof、chat_pipe_stays_open、chat_multi_hooks（Stop 的 block-once/wait/silent、Interrupt）、chat_observe（UserPromptSubmit）、chat_watch、chat_pretool
- **任务**：chat_tasks（任务结束唤醒空闲 chat；run 退出时杀任务）、chat_agent、chat_fork、chat_worker(+more)
- **空闲整理**：chat_idle
- **进程**：chat_session_message（hops 上限）、chat_shortname、chat_resume_live（拒绝、--takeover、对方回合中拒绝接管）、chat_resume*
- **审批**：chat_approval、chat_danger、chat_trust、chat_rules、chat_origin_*、chat_edit、chat_memory、chat_memory_judge、chat_trusted_memory
- **命令与其他**：chat_commands、chat_bang、chat_slash_prefix、chat_adddir*、chat_undo、chat_rewind、chat_go_chain、chat_nudge、chat_interrupt、chat_tool_ctrlc、chat_status_metrics、chat_spinner、chat_budget、chat_protected_config

### 5.2 单元测试

| 职责 | 主要测试 | 评估 |
|---|---|---|
| 输入合流 | C/chat_delivery_test.go（NextChatInputMergesQueuedDeliveries 等）、input_pump_test、followup_test、chat_hooks_test | 只有 chat；任务唤醒这条路没有单元测试 |
| steer | C/steering_test、steer_send_test、ask_steer_test；P/steer_test；cli/send_steer_test；PP/mode_test | 好 |
| hooks、StopBackground | C/chat_hooks_test（16 个）、hooks_multi_test、stop_background_test（1 个）、chat_hooks_eof/pipe/config_test | 只有 chat |
| 后台任务 | P/tasks_test、agentcore/tasks；cli/acp_tasks_test | 唤醒和退出杀任务只有 ptye2e |
| 空闲整理 | C/chat_idle_test（1 个）、chat_status_en_test | 只有 chat |
| 进程协议 | PP/process_test、messages_test、wait_test、takeover_test、identity_test、scan_test；C/chat_delivery_test（去重、回执）、chat_process_test、session_message_test；P/hops_test | 协议层好；没有多会话或 PID 复用用例 |
| 短名 | PP/shortname_test、P/shortname_test、C/session_name_test、cli/send_test | 只有 chat |
| claim、takeover | C/session_claim_test（2 个）、PP/takeover_test | 薄 |
| 会话锁 | PP/lock_test、P/recovery_test、cli/gc_test | 原语好；chat 持锁流程没有直接测试 |
| origin、MarkSessionUsedInteractively | P/session_origin_test、W/session_origin_test、cli/sessions_test | **chat 调用点（chat.go:225-282）无覆盖** |
| 审批 | W/chat_approver*_test、danger_guard_test、approval_policy*；C/ask_test、approval_reply_test；A/server_test、policy_table_test、approval_mode_test、denial_test | 好（两套各自覆盖） |
| 记忆确认 | W/memory_runtime_test、memory_judge_test；A/memory_confirm_test；S/guards_test | 好 |
| worker | W/worker_approval_test；A/worker_test；S/worker_ask_test；C/ask_worker_test | 好 |
| 本地命令 | C/local_cmd_test（11 个）、chat_usage_test、chat_commands_test、chat_context_test | 只有 chat |
| undo、rewind | C/chat_undo*_test、chat_rewind_test；P/undo_*、rewind_test；cli/undo_test | 好 |
| 通知 | C/notify_test（1 个） | 薄 |
| 中断 | C/steering_test（RunTurnAbort…、SecondCtrlC…）、ctrlc_clear_test；A/server_test（Cancel）、close_during_turn_test；S/cancel_test | 好 |
| 用量、状态 | C/status_test 等；A/usage_test（9 个）；cli/usage_output_test | 好 |
| 上下文通知 | C/chat_session_test（ContextNoticeOnce）、W/context_test | 只有 chat |
| 受保护配置 | C/protected_banner_test、W/protected_test、cli/protected_test、S/protected_notice_test | 好 |
| 退出流程 | C/chat_session_test、chat_hooks_test（EOF）、steer_send_test（ExitDiscards…）、chat_delivery_test（ExitIsNoBarrier） | 只有 chat |

### 5.3 缺口

- 完全没有测试：
  - 同一进程托管多会话（登记、ping、短名、senderOf、FindLive）
  - PID 复用时残留多份记录
  - chat 调用 MarkSessionUsedInteractively
- 只有 ptye2e 覆盖：任务唤醒、退出时杀任务、takeover 端到端。
- 下沉后的核心需要一套**不依赖终端**的单元测试。现有 chat 单测大多通过 `chatInputSource` 和 `Renderer` 构造（C/testctx_test.go、main_test.go），不能直接复用。

## 6. 自然切分边界（候选，只列事实依据）

1. **审批回答与取消错误从 C 移出（成本最低）**
   - 依据：回答解析已经在 `pkg/chatui/approval.go`；C/approval_reply.go 只是 42 行的转发层；W 对 C 的依赖仅限这些符号和 `ErrAskCancelled`。
   - 候选：把 `ErrAskCancelled` 移到 `pkg/agentcore/tools`（与 `ErrCannotAsk` 放在一起），W 直接用 chatui，从而切断 W→C 与 S→C 的传递依赖。`chat.ModelLabel`/`FormatElapsed` 同理，可移到 output 层。
2. **给 Question 加类别（kind）与可选回答**
   - 依据：2.2 中的 12 类问题有 5 种回答语法；Q1 与 Q3 的 Tool 字段相同，靠 Tool 无法区分；ACP 已经用“选项 id”的方式处理。
   - 候选：在 `tools.Question` 上加 Kind 与 Options，回答改为结构化 id，各宿主自己渲染。undo/rewind 的确认也并入同一个 Asker。
3. **投递状态机与输入合流**
   - 依据：`chatInputSource` 的 deliveries、deliveryStates、deliveryWaiters、taskWake 与 terminal 字段共存（chat_input.go:131-183）；`nextChatInput` 中只有 `Request`/`render.External`/`fmt.Fprintln(source)` 是终端调用。
   - 候选：宿主核心持有一个“输入事件流”，来源包括前端输入、投递、Stop 结果、任务唤醒。前端只负责产出“人输入”事件和显示。
4. **回合编排**
   - 依据：`runOneTurn`（chat_turn.go:227-522）中的终端调用集中在 render.*、source.SetBusy、title.Set、notifier。其余部分（held 预注入、hooks、`runner.Run`、退回插话、回执结算、idle、Stop 启动、nudge/go 推进）都是宿主语义。
   - 候选：核心负责回合编排，通过事件或观察者接口把 `personal.Event` 和宿主通知交给前端。
5. **会话生命周期**
   - 依据：打开会话（四份实现：chat.go:259-298、cli/run.go:650-686、A/server.go:224、S/session.go:124）、origin 与打标、claim+锁（session_claim.go，只依赖 runner 与 process；stderr 文字可以改为返回错误）、进程登记（session_name.go:57-93）、SessionStart/End、退出清理（chat.go:565-605 中除了打印以外的逻辑）。
   - 候选：做成核心的 `Open/Close`，前端只负责打印。
6. **后台服务**
   - 依据：idle（只依赖 Renderer.Hint）、backgroundStop（不依赖终端）、任务唤醒（回调里只有 `render.AgentTaskSummaries`）。
   - 候选：直接下沉，显示改为事件。
7. **留在终端前端的部分**
   - lineedit、pump、按键、历史、补全、粘贴、剪贴板图片
   - Renderer、layout、颜色、spinner、终端标题、OSC 通知
   - `!cmd` 本地命令的 IO
   - 命令解析与 `:help`/`:usage`/`:diff`/`:code` 的格式化
8. **进程登记要先改模型，才能接入多会话宿主**
   - 依据：见第 4 节的 14 个假设点。
   - 候选：要么改成“每会话一份记录、socket 按会话路由”，要么规定一个进程只托管一个可投递会话。哪种都要先拆 PP/process.go（990 行）。
9. **前置拆分**
   - C/chat.go（1000 行）与 chat_input.go（923 行）在任何改动前都要先按上面的边界拆开。W/runtime.go（997 行）在改审批装配时也要拆。

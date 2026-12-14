# suga web 设计 0.8 spec 轴评审（scope-reset 第 2 轮，闭合轮）

- 对象：`docs/design/2026-12-11-suga-web-design.md`，Draft 0.8，提交 0ab884f5。
- 轴：spec（规格与正确性）。只读评审。
- 重点：
  - 0.7 第 1 轮 spec 发现 R7S-1~R7S-15 是否真正闭合；
  - 0.8 新增或改写的内容：会话循环（D13）的 LoopFront 对照表、ExitHooks、`Run` 出错处理、Notice 处理表、`Submit` 五种处置、follow_up 走 `TakeFollowUp`、打开单飞、`CanAsk` 恒 true、按 `State.Waiting` 重发、`wiring.OpenSession` 组装与 `Dir`。
- 方法：文档里的写法逐条回到 HEAD（0ab884f5，含宿主核心二期 v0.68.0）的代码核对，不采信文档自述。读了以下代码：
  - `internal/host`：`loop.go`、`run_turn.go`、`state.go`、`ask.go`、`close.go`、`steer.go`、`turn.go`、`inbox.go`、`open_options.go`、`session.go` 相关段；
  - `internal/wiring/session.go`；
  - `internal/cli/run.go`、`agent_flag.go`、`session_dir_test.go`；
  - chat 的 `loopFront` 与插话消费者（`internal/chat/chat_turn.go`、`chat_loop.go`、`steering.go`、`chat.go`）。

## 核对通过的事实（摘要）

- 会话循环：
  - `Session.Run(front LoopFront)` 在 `loop.go:222`，`LoopFront` 接口在 `loop.go:15-55`，与文档的回调列表一致。
  - `Run` 在没人调用时自己调 `Start`（`loop.go:236-241`），SessionStart 的上下文只给第一回合（`:250-254`）。
  - Stop 等待的中断与 `Lost`：`loop.go:281-310`。`stopHookActive`：`:305-309`、`run_turn.go:160-161`。
  - `ExitPending` 后由跑回合的 goroutine 再 `Close` 并等 `Done`：`loop.go:369-384`。
- 回合与输入：
  - 回合前后设置与清除 Inbox busy：`run_turn.go:163,201`。
  - 网页 InputSource 来的输入行会结束 Stop 等待（`inbox.go:205-210`），不依赖 `Activity`。
  - follow_up 在回合结束后、等新输入之前取出：`run_turn.go:73-82`，`loop.go:275`。
  - `TurnRequest` 带 `Batch`/`Pre`/`SteerIDs`/`Push`（`run_turn.go:24-44`），`TurnReport` 带 `Outcome`、`Completed`/`Cancelled`/`Interrupted`、`Returned`（`:47-62`）。
- 提问与 State：
  - `askBinding.Ask` 每次先调 `CanAsk`，再填 `Question.ID = "q-<n>"`，登记等待项后调 `Frontend.Ask`（`ask.go:35-45`）。`Close` 解绑 Asker（`close.go:91`）。
  - State 的快照在 `state.go:105-147`：Phase 由等待中的问题、`turnActive`、Stop 等待推出；`Queue.FollowUp` 取 `front.FollowUps()`；`Tasks.Running` 取 `Tasks.List`。
- Open 选项：
  - `OpenOptions.Dir` 决定 hook 事件 cwd、登记 Cwd、短名、PreToolUse 门（`open_options.go:78-81`，`session.go:262-265`，`register.go:195-209`）。
  - PreToolUse 门由 `Open` 经 `SetCallRewriter` 装上（`session.go:321-322`）。
- 运行时组装：
  - `wiring.OpenSession` 的 `SessionSpec.Dir` 同时设置 `Workspace` 与 `RuleCWD`，hook 命令也在这个目录里运行（`wiring/session.go:63-65,83-85`）。`OpenCLI` 优先取调用方给的 `Workspace`/`RuleCWD`（`runtime_options.go:260-277`）。
  - 新会话记录的 cwd 取 `r.cfg.Workspace`，也就是 `Dir`（`personal/runner_sessions.go:155`）。
  - `internal/cli/session_dir_test.go:381-405` 在一个进程里按两个目录分别组装两个会话并验收。
- Notice：`frontend.go:80-129` 共 20 种。0.8 的 Notice 处理表全部覆盖（写入失败 4 种、状态 15 种、`title` 1 种）。
- Kind 与登记槽：Kind 不是 chat 时分配登记槽（`session.go:285`）。第一个网页会话用槽 0，0.8 已写明（第 832 行）。
- rule_persist 的选项里有 `Reply:""` 的默认项（`wiring/approval_options.go:74-80`），0.8 第 558 行已按“等于某个选项的 `Reply`”校验。

## R7 发现闭合表

| R7 编号 | 0.8 状态 | 说明 |
|---|---|---|
| R7S-1 | 已闭合 | `SessionSpec.Dir` 加 `OpenOptions.Dir` 覆盖了工作区、规则、审批规则、hook 目录、登记 cwd、新会话记录的 cwd，并有 T08 验收测试。前提是两处都传同一个目录，0.8 时序图（第 464 行）和架构（第 250 行）都写了 |
| R7S-2 | **未闭合** | 门已经进了宿主（`session.go:321-322`），但只有 `OpenOptions.SetCallRewriter` 非空时才会装上。0.8 列出的 `host.Open` 选项里没有它，测试和反向验证也没有 PreToolUse，见 R8S-2 |
| R7S-3 | 已闭合 | State、`Question.ID`、经宿主提问都已存在。剩余问题：`State.Waiting` 只带最后一个问题，见 R8S-5 |
| R7S-4 | 文档已闭合，机制有漏洞 | `returned` 不回填、按下一回合运行，这一点写对了。但回合收尾窗口里 `Submit` 的 `returned` 实际会被丢掉，见 R8S-1 |
| R7S-5 | 已闭合 | Start、busy、Stop 等待与 `Lost`、`stopHookActive`、`ExitPending` 收尾都在 `Session.Run` 里，web 实现了 `ExitHooks` |
| R7S-6 | 已闭合（不再适用） | 二期的 `TurnRequest`/`TurnReport` 已带全这些字段。web 在 `TurnStarted` 里调 `SetSteerable`；标题有 `NoticeTitle`；follow-up 排在投递之前 |
| R7S-7 | **部分闭合** | 任务管理器、唤醒、hooks、空闲设置、`Setup` 已进 `wiring.OpenSession`。但 `applyAgent`/`resumeAgent`（续接时按会话记录的 agent 收窄）和 `SessionModelReference`（续接沿用会话模型）仍只在 `cli/run.go:170-215`，0.8 没有写，见 R8S-3。`Setup` 怎么交给 `host.Open` 也写错了，见 R8S-9 |
| R7S-8 | 已闭合 | 五种处置都已映射。注：`Submit` 现在不会返回 `queued`（`steer.go:10-24`），见 R8S-11 |
| R7S-9 | 已闭合 | 第 558 行 |
| R7S-10 | 已闭合 | 第 838 行 |
| R7S-11 | 已闭合 | 第 488-489 行 |
| R7S-12 | 已闭合 | 第 832 行 |
| R7S-13 | 基本闭合 | `observe.go:360` 和 `denial` 的写法已更正。`OpenOptions.Origin`/`Kind` 的注释（`open_options.go:67,92`）要加 web，但 0.8 又写“`internal/host` 不改”（第 262 行），两处冲突，见 R8S-11 |
| R7S-14 | 已闭合 | 第 839 行 |
| R7S-15 | 已闭合 | 第 105 行：与 `suga web` 能力相同 |

## 新发现

### R8S-1 CORE_BLOCKING（BUG / DATA）：回合收尾窗口里的插话会丢失；回合末尾排入的 follow_up 会卡住，直到下一个输入才运行

证据：

- **插话丢失：**
  - 宿主在 `TurnInputEnded` 之后读取回合的处置结果：`rep.Outcome = hostTurn.Outcome()`（`run_turn.go:197-198`）。
  - 但会话的当前回合 `s.turn` 一直保留到 `Finish` 才清空（`turn.go:395-405`）。`Finish` 是 `runOne` 返回时的 defer（`run_turn.go:175`），在它之前还要跑 `TurnEnded`、启动 Stop hook、`idle.EndTurn`、`AfterTurn`（`:221-247`）。
  - 这段窗口里调用 `Session.Submit(steer)`：`s.turn` 不为 nil，走 `turn.submit`（`steer.go:18-21`）。`turn.submit` 不检查 `inputClosed`；`CloseInput` 只拦 `steerFrom`（`turn.go:313-318`）。`runner.Steer` 对已关闭的插话收件箱返回 false（`personal/steer.go:109-111`），所以结果是 `returned`。
  - `record` 把这条消息记进 `t.steers`（`turn.go:336`），可处置结果已经读过，它不会进 `rep.Returned`：既不作为下一回合运行，也不经 `ReturnSteers` 交回。
  - chat 没有这个问题：插话的消费者在 `TurnInputEnded` 里停掉（`chat_turn.go:177-181`，`steering.go` 的 `turnInput.end`），处置结果读出之后不会再有 `Submit`。网页的 `Submit` 来自 HTTP goroutine，什么时候来都有可能。
  - 0.8 对 `returned` 的承诺是“宿主会在本回合正常结束后把它作为下一个输入运行……不放回输入框”（第 496 行）。在这个窗口里，这个承诺不成立。
  - 0.8 写的 `TurnInputEnded` 做法是“`t.CloseInput()`，清掉当前回合引用”（第 527 行）。但 `CloseInput` 挡不住 `Submit`；文档也没有要求“判定是否在回合中”和调用 `Submit` 必须与清掉回合引用互斥。
- **follow_up 卡住：**
  - 前端的 follow-up 队列只在两个点取：循环开头（`loop.go:275`）和 `runTurns` 末尾（`run_turn.go:77`）。
  - 循环进入 `Inbox.Next` 后，只有输入行、投递、任务唤醒、Stop 结果能唤醒它（`inbox.go:192-276`）。`NotifyQueue` 只发 State，不唤醒（`loop.go:160`）。
  - 如果 HTTP 判定“回合中”，但入队发生在 `runTurns` 已经取过队列之后，这条 follow_up 会一直留在队列里，直到有下一个输入才运行。期间页面显示“已排队”。

场景：

1. 网页回合刚完成，宿主正在启动 Stop hook（或在 `AfterTurn` 里）。用户点“插话”发送“再跑一遍测试”。
2. 服务端返回 200 `returned`，页面提示“这条会在本回合结束后运行”，不回填输入框。
3. 实际上这条消息不会运行，也不会退回，就这样消失了。

follow_up 的情况类似：用户排了一条消息，页面显示已排队，会话却一直空闲。

建议修正：

- 在“web 前端的循环回调”与“网页对话”第 3 条写明回合闸门：
  - web 前端用一把锁保护“当前回合引用”。`TurnStarted` 在锁内设置引用；`TurnInputEnded` 在同一把锁内清掉引用（之后再 `CloseInput`）。
  - HTTP 的插话与 follow_up 在这把锁内判断，并在锁内完成 `Submit` 或入队：
    - 引用不为 nil：插话调 `Submit`；follow_up 进队列（`runTurns` 末尾一定会取到）。
    - 引用为 nil：两种模式都改为经 InputSource 送一行，返回 `started`。
  - 与 chat“先停消费者、再读处置结果”等价。
- 测试：
  - 用阻塞的 `AfterTurn` 或 Stop hook 把回合停在收尾窗口，这时插话，断言消息只运行一次；
  - 同一窗口里排 follow_up，断言不需要别的输入也会运行。
- 反向验证：去掉闸门，这两个用例必须失败。

### R8S-2 CORE_BLOCKING（SECURITY）：`host.Open` 没有传 `SetCallRewriter`，网页会话的 PreToolUse hook 仍不执行（R7S-2 未闭合）

证据：

- PreToolUse 门只有在 `o.SetCallRewriter != nil` 时才会装上（`session.go:321-322`；`open_options.go` 的注释：“nil installs no gate”）。
- chat 传的是 `SetCallRewriter: opts.SetCallRewriter, Translator: opts.Translator`（`chat/chat.go:293`，来自 `runtime.SetCallRewriter`，`cli/chat.go:144`）。T08 验收也是这样传的（`cli/session_dir_test.go:405`）。
- `wiring.Session` 不带这个函数（`wiring/session.go:25-42`），它在 `Runtime` 上。
- 0.8 列出的 `host.Open` 选项是“Kind web, Dir, Register, HoldLock, Claim, Interactive, Hooks, Tasks, TaskWake, Idle, Asker, CanAsk, Frontend”（第 464 行；第 238 行同类），没有 `SetCallRewriter`。第 250 行又写“返回的 `wiring.Session` 已带 hooks……web 原样交给 `host.Open`，不另抽函数”，照着实现不会有门。
- 测试与反向验证（第 861-878 行）只写了 UserPromptSubmit、Stop、SessionStart/End，没有 PreToolUse。

场景：用户配置了 PreToolUse hook，用来拦截 `git push`。网页会话在 `auto`/`trust` 档位下执行 `shell_exec git push`，调用被放行。同一个会话在终端 chat 里会被拒绝。

建议修正：

- 时序图与架构里的 `host.Open` 选项补全为与 chat 同一组：
  - `Origin`（新建用 `web`）、`NewTitle`、`ApprovalMode`；
  - `BeforeClaim`（调 `Setup`，见 R8S-9）；
  - `StopBackground`、`OnTaskNotices`（可为 nil）；
  - `SetCallRewriter: Runtime.SetCallRewriter`、`Translator: Runtime.Translator`。
- 测试：网页会话里 PreToolUse 返回 deny 时调用被拒，trace 有 hook 事件。
- 反向验证：不传 `SetCallRewriter`，这个用例必须失败。

### R8S-3 CORE_BLOCKING（SECURITY）：续接时没有按会话记录的 agent 收窄，也没有沿用会话模型（R7S-7 部分未闭合）

证据：

- 续接一个用 `--agent` 建的会话时，chat/run 由 `applyAgent → resumeAgent` 读出会话记录的 agent（`wiring.SessionAgent`，`runtime_methods.go:188-208`），重新加载定义并收窄选项：Tools、Prompt、ReadOnly、Model（`cli/agent_flag.go:150-227`）。
- 定义的语义是“只能收窄”（`agent_flag.go` 的 `resumeAgent` 注释）。这一步只在 `internal/cli` 里，`wiring.OpenSession` 不做（`wiring/session.go:47-97`）。
- 续接时沿用会话的模型，由 `SessionModelReference` 读出（`cli/run.go:170-182`），同样只在 cli 里。
- 0.8 的工厂只写了“`Options` 与 `suga chat` 同为 ChatMode，带模型与审批档位”和“按 cwd 加载可派发的 agent 定义（同 chat 的 `setDispatch`）”（第 250 行），没有 `applyAgent`/`resumeAgent`，也没有续接时的模型来源。修订记录把 R7S-7 记为“不再适用”。

场景：

- gofer 用 `--agent reviewer`（read_only，工具白名单）派发的会话，在网页上续接后得到完整的写工具和 shell，能力超出这个会话原有的边界（SECURITY）。
- 用户在 chat 里 `:model` 切换过模型的会话，在网页续接后悄悄换回配置默认模型。

建议修正：

- 工厂（`internal/cli` 里的 `web.Deps.OpenSession`）在续接时照 `run.go:170-215` 的顺序执行：
  - 先读 `SessionModelReference`（网页没有显式选模型时）；
  - 再 `applyAgent`（含 `resumeAgent`）和 `setDispatch`，workspace 用会话 cwd。
- 最好把这一段从 `runPersonalWithOptions` 抽成 chat 和 web 共用的函数，避免分叉。
- 测试：
  - 续接一个 read_only agent 会话，写工具不在工具表里；
  - 续接一个切换过模型的会话，模型保持不变。
- 反向验证：去掉 `applyAgent`，第一个用例必须失败。

### R8S-4 CORE_CORRECTIVE（user_visible_effect: true）：`Session.Run` 返回值的分类写错了

证据：

- 0.8 第 535 行写：“返回 nil 是正常结束（关闭、空闲释放、被接管）；返回错误时……推 `notice`……并关闭该会话”。代码里的情况是：
  - 被接管：`Run` 返回 `*TakenOverError`（`loop.go:261-265,317-318,363-366`），不是 nil。
  - 空闲释放或 `suga web` 退出，从别的 goroutine 调 `Session.Close`：`closeNow` 最后 `s.cancel(nil)`（`close.go:104`），`Inbox.Next` 返回 `ctx.Err()`，`endErr` 返回 `context.Canceled`（`loop.go:315-318`），也不是 nil。
  - 只有循环自己发起的退出（`BeforeRead` 返回 false、`InputError` 返回 `LoopQuit`、回合中开始的退出）才返回 nil。

影响：

- 每次空闲释放和退出，页面都会收到一条错误 notice，服务端也记一条错误日志。
- 被接管时，页面会显示成错误，而不是“这个会话已由 pid N 接管”（第 569 行）。
- 照“返回错误就关闭”实现，空闲释放路径会对 `wiring.Session.Close` 调第二次（`Tasks.Close`、`Runtime.Close` 不保证幂等）。

建议修正：

- 按以下分类写：
  - `errors.As(err, *TakenOverError)` → 被接管；
  - web 自己发起了 Close（释放或退出）且 `errors.Is(err, context.Canceled)` → 正常结束；
  - 其余为错误。
- 写明 `wiring.Session.Close` 由一处负责，例如 `Run` 的 goroutine 在 `Run` 返回、`Done` 关闭之后调用。

### R8S-5 CORE_CORRECTIVE（user_visible_effect: true）：`State.Waiting` 只带最后一个问题，按它重发会漏掉同时等待的其他问题

证据：

- `snapshot` 只取 `s.waiting[n-1]`（`state.go:107-110`）。
- 多个工具 goroutine 可以同时提问（`ask.go:40-41` 的注释），例如并行的 worker 子 agent。
- 0.8 第 560 行写：“下次打开时流按最近的 `State.Waiting`（问题 ID）重发对应待答项”。

场景：两个子 agent 同时等审批，用户关掉页面后再打开，只看到一张卡片。另一个问题没有卡片，对应的子 agent 一直等着，回合卡住。

建议修正：重连时从 web 前端自己的待答项表（`pending.go` 本来就要按 qid 路由回答）重发全部未结束的待答项。`State.Waiting` 只用于会话头显示阶段。测试加上“两个问题同时等待时重连，两张卡片都在”。

### R8S-6 CORE_CORRECTIVE（user_visible_effect: true）：空闲释放判断用的 `Tasks.Running` 可能过期，任务结束时不一定发 State

证据：

- State 只在 `emitState` 时重新统计 `Tasks.Running`（`state.go:139-145`）。
- 任务结束时发 State 的唯一来源是 `Inbox.taskWoke` 里的 `changed()`（`inbox.go:316-326`），它需要设置了 `TaskWake`（`tasks.wake_on_exit` 打开，`wiring/session.go:93-95`），而且循环正好停在 `Inbox.Next`。
- 后台 Stop hook（`bgStop.Start`，`run_turn.go:237`）在 `End` 发出 State 之后才启动，之后没有新的 State。
- 0.8 第 547 行写“任务结束即时发 State”，第 251 行按 State 的 `Tasks.Running` 判断释放。

影响：

- `wake_on_exit` 关闭时，任务结束后缓存的 Running 一直大于 0，会话永远不会空闲释放，会话锁一直被占（R7S-10 的后果变成直到 `suga web` 退出）。
- 反过来，后台 Stop hook 任务可能不在缓存里，被空闲释放杀掉。

建议修正：

- 空闲释放判断时，直接对会话的 `tasks.Manager` 调 `List(sessionID)` 现查运行中的任务。管理器经 `Deps`/工厂返回值交给 web；它在 `pkg/agentcore/tasks`，不违反分层。
- 更正第 547 行的表述。

### R8S-7 CORE_CORRECTIVE（user_visible_effect: true）：网页 InputSource 的 `Lines` 通道没有写缓冲与不阻塞要求

证据：

- 宿主只在 `Inbox.Next` 里读 `Lines()`（`inbox.go:204,233`）。
- 以下时候循环不在 `Next` 里：回合中；收尾后立刻接着跑的回合（退回插话组成的回合 `steerTurnOf`、follow_up、推回）。
- 按 R8S-1 的闸门，“引用为 nil 就送一行”可能正赶上投递或任务唤醒刚开始的回合。0.8 没有写 `Lines` 的容量和写入方式。

影响：如果用无缓冲通道直接写，HTTP 请求会一直阻塞到下一回合结束。页面的“发送”一直转圈，期间其他标签发的消息也会排在后面。

建议修正：

- `input.go` 用带上限的内存队列加一个转发 goroutine（或带缓冲的通道并非阻塞写入）。写满时返回 429 `queue_full`。
- 写明这类“已送出、等循环读取”的行在 State 里怎么计数（例如并入 follow-up 计数），让页面能显示出来。

### R8S-8 CORE_CORRECTIVE（user_visible_effect: true）：`ReturnSteers` 交回的文字在没有页面连着时会丢

证据：

- 0.8 的 `ReturnSteers` 做法是“经流的 `returned` 事件交给页面，放回输入框”（第 531 行）。
- 内存事件不续传，重连不补发（第 382 行）。
- chat 的做法是放回输入行，不会丢。

场景：用户发出插话后关掉页面，或网络断开，回合随后失败。退回的插话没有任何页面收到；下次打开时既没有回填，也没有提示。

建议修正：web 前端为每个会话保留最近一次退回的文字，直到有页面取走（或下一次发送）。重连时与待答项一样重发一次。

### R8S-9 CORE_CORRECTIVE（user_visible_effect: true）：`wiring.Session.Setup` 不能“原样交给 `host.Open`”

证据：

- `host.OpenOptions` 没有 Setup 字段（`open_options.go:62-139`）。`Setup`（`ApplyAddDirs`）要在会话 ID 确定后、第一回合前，通过 `BeforeClaim` 调用：
  - chat 经 `opts.setupSession`（`cli/run.go:224-238`，`chat/chat.go:269-272`）；
  - T08 测试直接写 `BeforeClaim: ... sess.Setup(...)`（`session_dir_test.go:400`）。
- 0.8 第 250 行写“返回的 `wiring.Session` 已带……`Setup`，web 原样交给 `host.Open`”，时序图里也没有 `BeforeClaim`。

影响：网页续接的会话里，之前 `:add-dir` 加的目录不生效，每次访问都会问目录外访问（与 R7S-7 指出的影响相同）。

建议修正：写明 `BeforeClaim` 调 `Setup(ctx, info.SessionID)`。网页会话的 cwd 固定为会话 cwd，不需要 `AdoptSessionCwd`，这一点也写上。

### R8S-10 CORE_CORRECTIVE（user_visible_effect: true）：`host.Open`/`wiring.OpenSession` 用哪个 ctx 没有写

证据：

- 会话的 `hostedCtx` 从 `Open` 的 ctx 派生（`session.go:118-122`）。
- 文档没有写打开时用哪个 ctx。HTTP handler 里最顺手的是 `r.Context()`，而它在 POST 返回时就结束。
- 0.8 只写了“每个网页会话一个 goroutine 跑 `Session.Run`”。

影响：

- 如果用请求的 ctx，会话在第一次 POST 返回后立刻结束，回合被中断。
- 如果用进程的信号 ctx，Ctrl-C 会先取消所有会话的 ctx，回合按 Interrupted 处理、不跑 Stop（`run_turn.go:214-219`）。这与“退出时对每个会话 `Session.Close`，回合中先标记退出”（第 508 行）的顺序不一致。

建议修正：写明网页会话用服务级的长生命周期 ctx（不是请求 ctx，也不直接挂在 SIGINT 上）。退出时由 web 前端对每个会话显式 `Close`，再等 `Done`。

### R8S-11 SUGGESTION：几处细节

- **空闲释放与新回合竞争。**
  - 空闲判断和 `Close` 不是原子的。判断完成后，如果投递或任务唤醒正好开始一个回合，`Close` 走“回合中”分支，会取消这个刚开始的回合（`close.go:46-55`）。
  - 建议：在会话表锁内先把会话标为“释放中”，HTTP 发送遇到这个状态时等待释放完成后重新打开。写明正好赶上的投递按 discarded 结算，这是可以接受的。
- **`Intercept` 返回值。** “不拦截”必须返回 `Decision{Turn: &TurnRequest{Input: in}}`。返回零值会被当作已处理而丢掉输入（`loop.go:339-340`）。另外，chat 在这里调 `Idle().Touch()`（`chat_loop.go:45`）。web 不调时，空闲计时仍由回合的 Pause/EndTurn 维持，这一点写明即可。
- **`queued` 处置。** 当前 `Submit` 不会返回 `queued`（`steer.go:10-24`），映射可以保留，但要注明这一点。
- **`ExitStep(StepCloseInput)`。** `closeNow` 执行时已经没有当前回合（回合中的 `Close` 会先延后）。这一步应改为关闭网页 InputSource，并拒绝后续 HTTP 发送。
- **`Frontend.Event`。** 它在回合的 runner goroutine 里同步调用（`turn.go:186`）。进程内广播给多个流时要写明不阻塞（慢连接丢弃或断开），否则一个卡住的标签会拖慢回合。
- **续接时 cwd 已不存在。** 会话记录的 cwd 被删除后，`OpenSession`（hook 的 `WithDir`、规则路径）会失败。建议映射为 409 加明确提示，不要返回 500。
- **R7S-13 遗留。** `OpenOptions.Origin`/`Kind` 的注释（`open_options.go:67,92`）要加 web，与“`internal/host` 不改”（第 262 行）冲突。可以把这一处注释修改列为例外。
- **行号。** `host.Open` 在 `session.go:247`（文档写 `:225`）；chat 的 `host.Open` 调用在 `chat/chat.go:258-294`（文档写 `:268-297`）；`tools.Question` 在 `asker.go:61` 起（文档写 `:26-44`）。

## 结论

BLOCKED。

阻断项有 3 条：

- R8S-1：回合收尾窗口（处置结果已读、`Finish` 之前）里经 `Submit` 的插话被记成 `returned` 后既不运行也不退回，页面却告诉用户它会运行；同类竞争会让 follow_up 卡在队列里。web 前端需要与 `TurnStarted`/`TurnInputEnded` 同锁的回合闸门。
- R8S-2：`host.Open` 的选项里没有 `SetCallRewriter`，PreToolUse 门不会装上，R7S-2 实际没有闭合。
- R8S-3：续接时没有按会话记录的 agent 收窄（read_only、工具白名单失效），也没有沿用会话模型，R7S-7 只闭合了一部分。

另有 7 条 CORE_CORRECTIVE（R8S-4 至 R8S-10，影响都对用户可见）和 1 组 SUGGESTION（R8S-11）。R7 的其余发现（R7S-1、3、5、6、8-15）已经闭合或不再适用。

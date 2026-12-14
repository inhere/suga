# 宿主核心二期设计 spec 轴评审（第 1 轮）

- 对象：`docs/design/2026-12-14-session-host-core-phase2-design.md`，Draft 0.1。
- 提交：d67fa55f（main）。
- 轴：spec（规格与正确性）。只读评审。
- 方法：文档里的代码事实与行号逐条回到代码核对。“下沉 vs 留在前端”的划分和 `LoopFront`/`TurnRequest`/`TurnReport` 草案，对照 `internal/chat/chat_loop.go`（295 行）、`chat_turn.go`（519 行）、`chat.go`（540 行）全文，以及 `followup.go`、`steering.go`、`frontend.go`、`ask.go`、`chat_go.go`、`chat_go_chain.go`、`chat_nudge.go` 逐个执行点走查：每一步问“二期后由谁做、靠哪个回调做、顺序是否不变”。另外核对 R7S-1~R7S-7、R7G-1 的闭合情况，以及 Asker、State、Dir、`OpenChatSession`、PreToolUse 迁移和验收/反向验证。

## 核对通过的事实（摘要）

- 会话循环：`nextChatInput` 先 `source.Request` 再 `Inbox.Next`，`Lost` 并入 `lostReply`（`chat_loop.go:239-265`）。`StopDone` 且无输入时继续等，Stop 回复开启的输入设 `stopHookActive`（`:28-38`）。`idle.Touch` 在所有 `:` 命令判断之前（`:76`，`:compact` 在 `:116-127`）。回合后检查 `ExitPending`，经 `leave` 调 `Close` 并等 `Done`（`:177-194`）。
- `Inbox.SetBusy`：前端在 `chat_input.go:245-248` 调用（经 `chat_turn.go:297,310,386`）；ACP 在 `acpserver/server.go:398,412`。`takeover` 与 `Guard` 只看 `inbox.Busy()`（`host/session.go:210-219`、`host/guard.go:19`）。`BeginTurn` 只设登记的 busy（`turn.go:144`，`session.go:180-184`）。
- `Session.Start`：`host/session.go:412-427`。只有 started 的会话，`closeNow` 才做退出告警和 SessionEnd（`close.go:80-85`）。
- 回合驱动各行号：held（`chat_turn.go:230-252`）、批次结算的 defer（`:253-262`）与 `:406`、标题（`:269-277`）、UserPromptSubmit 与 `lostReply`（`:278-293`）、`stopHookActive || TakeBlocked`（`:295`）、`BeginTurn`→`startTurnInput`→`Run`（`:308-361`）、nudge（`:369-375`）、交还插话与结算（`:398-407`）、错误分类（`:412-457`）、Stop 启动（`:463-474`）、`EndTurn`（`:476`）、推回与 `:go` 链（`:480-501`）、交还插话处置（`:502-518`）。`SetSteerable`/`CloseInput` 在 `steering.go:72,266`。follow_up：`chat_turn.go:161-176`、`followup.go:118-137`。均与文档一致。
- `OpenCLI`：chat 模式下建 `BindableAsker`（`runtime_options.go:286-302`），工作区取 `ResolveWorkspacePath`，`RuleCWD` 取 `os.Getwd`（`:260-267`），并在 `:322` 覆盖。`capabilities.go:308`、`manifest.go:593`、`rules.go:87`、`config/approval_rules.go:103` 只在工作区为空时回退。新会话记录的 cwd 取 `r.cfg.Workspace`（`personal/runner_sessions.go:155`）。
- `BindableAsker` 未绑定时返回 `ErrCannotAsk`（`asker.go:98-128`）。`Question.ID` 的注释写“由宿主填”（`asker.go:79-81`），实际没人填。`termFrontend.State` 只保存不读（`chat/frontend.go:154-159`）。
- `toolGate` 共 94 行，cwd 取自 `os.Getwd()`（`hooks_gate.go:38`），出错和 deny 都拒绝调用（`:66-75`）。装配在 `chat.go:229-235`。
- `SetupLogging` 在 `wiring/logging.go:30`。`OpenCLI` 内的一次性动作 `warnReadRootsOnce`（`capabilities.go:296`）、`trashPurgeOnce`（`trash_purge.go:13`）属实。`tasks.Manager.Running` 在 `tasks.go:798`（文档写 799，差一行）。
- 已有基线：`test/ptye2e/chat_host_char_test.go` 的 8 组用例，加上 `internal/personal/hold_char_test.go`。

行号偏差：

- `Session.Start` 的调用点是 `chat.go:489`，不是文档里的 `chat.go:518`（第 32、93 行）。518 行在 `chatStats` 里，这个号是从 web 0.7 评审抄来的旧行号。
- `registerProcess` 取 cwd 在 `register.go:206`，不是 `:203`。

## R7S / R7G 闭合情况

| 编号 | 二期状态 | 说明 |
|---|---|---|
| R7S-1 / R7G-1 | 部分解决 | 已有 `Options.Dir`、`OpenOptions.Dir`，宿主三处 `Getwd` 也会改掉。漏掉两处：`cli_mcp.go:61` 无条件按进程目录读项目审批规则；agent 定义按 `effectiveWorkspace()` 加载。见 H2S-3。hook 进程本身仍在进程 cwd 里运行，见 H2S-9 |
| R7S-2 | 基本解决 | 门迁入宿主，装配点移到 `Open`。细节见 H2S-12 |
| R7S-3 | 部分解决 | `ID`、`Frontend.Ask`、`State` 都有了归属。但宿主的包装丢了 `AskProbe`（H2S-2）。State 的发出点和字段缺投递队列、前端队列、任务开始（H2S-10） |
| R7S-4 | 不在本期 | web 的 HTTP 映射，留给 web 0.8 |
| R7S-5 | 大部分解决 | Busy、Start、ExitPending、Lost、`stopHookActive` 都由宿主循环负责。仍有两处没闭合：web 的输入行不会打断 Stop 等待（H2S-5）；`ExitHooks` 依赖的状态迁到宿主后，文档却写 `ExitHooks` 不变（H2S-8） |
| R7S-6 | 大部分解决 | `Batch`、`Pre`、`Push`、`SettleSendSteers`、`NoticeTitle`、follow_up 优先都写了。但前端缺回合开始与输入结束两个回调（H2S-1），推回回合不打断 Stop 等待（H2S-6） |
| R7S-7 | 解决（方向） | 组装从 `run.go` 的 chat 分支和 `chat.go` 一起抽出。多次调用的副作用见 H2S-4、H2S-11 |

## 发现

### H2S-1 CORE_BLOCKING（MISSING_FUNCTION / BUG）：`LoopFront` 没有“回合开始”和“回合输入结束”两个回调，chat 在回合内的终端行为没法保持

证据：

- 回合开始时，chat 在宿主步骤中间做了几件只有前端能做的事：
  - `s.source.SetBusy(true)`（`chat_turn.go:297`）。它不只是 `Inbox.SetBusy`，还会切换终端模式（`chat_input.go:240-276`）：steering 关闭时退回 cooked 模式，让 Ctrl-C 成为 SIGINT；steering 打开时进入 raw 模式。注释写明，不切换的话“Ctrl-C would arrive as byte 0x03 and never interrupt the turn”。
  - `s.render.BeginTurn()`（`:316`）。
  - `startTurnInput(hostTurn)`（`:324`）。它打开插话读取，有条件地调用 `SetSteerable(true)`（只在 steering 打开且 `RequestSteer` 成功时，`steering.go:62-82`），装上 Tab/Up 回调，并启动消费协程。
  - `takePendingImages()` 和 `localContext`（`:331,334`）。
  - nudge 的开局记账：`beginNudgeTurn`、`nudge.request = line`、`takeNudgeNote`（`:218-225`）。
- 回合结束时，必须先 `turn.end()`，宿主才能读 `Outcome()`（`:380-382`）。`end()` 会 `CloseInput`，停掉消费协程，并 `drain` 残留按键（`steering.go:258-288`）。`drain` 里的第二次 Ctrl-C 会把回合标成 `exited`，直接影响 `Outcome().Exited`。
- 草案只有 `BeforeRead`/`TakeFollowUp`/`InputError`/`Intercept`/`AfterAnswer`/`AfterTurn`/`ReturnSteers`。宿主步骤 1 调 `Inbox.SetBusy`，步骤 5 无条件调 `SetSteerable(true)`，步骤 7 自己调 `CloseInput`（文档第 245、249、251 行，职责表第 146 行）。
- 宿主自己生成的回合不经过 `Intercept`：完成回合交还插话形成的下一回合（步骤 11）。chat 现在对这类回合同样会取 pending 图片、做 nudge 开局（例如有人插话时 `endGoChain(goStopUser)`，见 `chat_go.go:135-163`）。

场景：

1. `chat.steering=false`（或者输入是管道）时，回合中按 Ctrl-C。宿主只调了 `Inbox.SetBusy`，终端还停在提示符读行时的 raw 模式，于是 Ctrl-C 成了字节 0x03，回合打不断。这和现在“Ctrl-C 结束 chat、退出码 130”的行为不同。
2. `chat.steering=false` 时，宿主无条件 `SetSteerable(true)`。回合中 `suga send --steer` 的消息会被插进回合，而现在它们排到下一回合（`turn.go:293-307`）。
3. steering 打开时，回合输入的消费协程没有地方启动。回合中打字、Esc、Tab 全部失效。即使在 `AfterAnswer` 或 `AfterTurn` 里补启动，第二次 Ctrl-C 的 `drain` 也发生在宿主读 `Outcome` 之后，`Exited` 判定就会丢失。
4. go 链进行中，用户插了话，回合完成后这条插话作为下一回合运行。这一回合不经过前端，链不会以 `goStopUser` 结束，stall judge 用的仍是旧的 `nudge.request`。

建议：

- 给 `LoopFront` 加两个固定点：
  - `BeginTurn(t *Turn, req *TurnRequest) (steerable bool)`：在 `BeginTurn` 之后、`Run` 之前调用。前端在这里切终端模式、开插话读取、补图片和 SystemContext、做 nudge 开局，并返回是否 `SetSteerable`。
  - `EndInput(t *Turn)`：在 `Outcome()` 之前调用。前端在这里停掉读取、drain 残留按键。
- 写明 `SetBusy` 怎么拆：宿主调 `Inbox.SetBusy`，前端在 `BeginTurn`/`AfterTurn` 里管终端模式；或者把 chat 的 `chatInputSource` 作为 Busy 的观察者。
- 每个回合都要调用这两个回调，包括宿主生成的回合（交还插话、follow_up、push）。
- 基线补两项：steering 关闭时回合中 Ctrl-C 以 130 退出；steering 关闭时 `send --steer` 排到下一回合。

### H2S-2 CORE_BLOCKING（SECURITY）：宿主包装 Asker 后，`AskProbe.CanAsk` 失真，记忆写入的“没人能答就不放宽”被打开

证据：

- 记忆裁决用 `d.probe.CanAsk()` 决定能不能跳过询问（`wiring/memory_judge.go:109,145`）。`MemoryGate` 在 `!canAsk` 时强制走 `MemoryAsk`（`originjudge/memory.go:64-65`）。
- `BindableAsker.CanAsk` 会转问被绑定的 asker；被绑定的 asker 没实现 `AskProbe` 时，一律当作“能问”（`asker.go:143-157`）。chat 的 `chatAsker.CanAsk` 只在有终端且输入未关闭时为真（`chat/ask.go:24-36`）。
- 现在 chat 只在 `inputSource.terminal != nil` 时绑定（`chat.go:437-440`）。管道输入时不绑定，`CanAsk` 为假。
- 二期设计：`Open` 在 `OpenOptions.Asker` 非空时就绑定宿主自己的 asker（文档第 225-230 行）。文档没有写这个 asker 要实现 `AskProbe` 并转问前端，也没有写管道模式下不绑定或者应答 `ErrCannotAsk`。

场景：用管道运行 `suga chat`（例如脚本驱动），会话已被外部内容污染（tainted）。模型写入一条记忆。现在：`CanAsk=false`，走 `MemoryAsk`，得到 `ErrCannotAsk`，写入被拒。二期后：宿主的 asker 没实现 `AskProbe`，`CanAsk` 为真，判定模型判 allow，记忆直接写入，没有任何人确认。web 也一样：页面关闭、没有订阅者时，`CanAsk` 仍为真。

建议：

- 宿主的 asker 必须实现 `tools.AskProbe`，把 `CanAsk` 转给前端。可以给 `Frontend` 加一个可选接口 `AskProbe`，没实现时按“不能问”处理（宿主侧 fail closed）。
- chat 的 `Frontend.Ask` 在没有终端时返回 `ErrCannotAsk`，`CanAsk` 返回 false。
- 基线补一项：管道 chat 中被污染会话的记忆写入，trace 里 `memory_judge` 的 step 为 `skip_noask` 并且写入被拒。反向验证：去掉 `AskProbe` 转发后，这个用例必须失败。

### H2S-3 CORE_BLOCKING（SECURITY / AUTHORITY）：`Dir` 没有覆盖审批规则的加载，也没有覆盖 agent 定义；文档“其余回退点不会触达”的说法不成立

证据：

- `OpenCLI` 在第 275 行调 `newCLIMCPGate`，后者无条件用 `appconfig.ResolveWorkspacePath()` 读用户和项目审批规则（`cli_mcp.go:61`，读 `<workspace>/.suga/` 下的规则文件，见 `config/approval_rules.go:99-110`、`wiring/approval_policy.go:118-127`）。chat 模式的 `chatApprover` 直接沿用这份 `gate.policy`（`runtime_options.go:290-316`）。R7S-1 原文把 `cli_mcp.go:61` 列在内，二期“已确认事实”第 110 行把它漏掉了。
- agent 定义（`--agent`、可派发列表）按 `effectiveWorkspace()` 加载（`cli/agent_flag.go:129-133,201-205`）。文档缺口表第 39 行把“agent 定义”列为组装内容，但 `OpenChatSession` 的返回清单（第 71 行）里没有它，`Dir` 一节也没提。

场景：在 `~/a` 启动的进程托管一个 `Dir=~/b` 的会话（验收第 3 项：两个不同目录并行）。

- 项目审批规则读的是 `~/a/.suga/` 的：`~/b` 里的 deny 规则不生效，`~/a` 的 allow 规则却作用在 `~/b` 的会话上。
- 可派发的项目 agent 定义也是 `~/a` 的。

文档的目录验收只断言“规则来源”，指的是 AGENTS.md 一类的项目规则，查不出审批规则用错了目录。

建议：

- `Options.Dir` 非空时，`newCLIMCPGate` 改为接收 workspace 参数。
- 把 agent 定义加载（`applyAgent`/`setDispatch`）搬进 `OpenChatSession` 并改取 `Dir`，或者在文档里写明它仍取进程目录，并列为已知限制。
- 目录验收补一项：两个会话各自的项目审批 deny 规则只作用于自己的工具调用。反向验证：`cli_mcp.go` 恢复成 `ResolveWorkspacePath()` 后，这个用例必须失败。
- 修正第 110 行的事实陈述。

### H2S-4 CORE_BLOCKING（MISSING_FUNCTION）：一个进程里第二个 chat 种类的会话会登记失败，目标 3 的“`suga ps` 目录都对”做不到

证据：

- 只有 `Kind` 不是 chat 时才 `AllocSlot`（`host/session.go:254-261`），chat 种类固定用槽 0。
- `StartWith` 遇到“本进程同槽已有登记”时返回 `this process already owns a chat registration`（`personal/process/process.go:368-376`）。`Open` 只发一个 `NoticeRegisterFailed`，然后照常继续（`session.go:293-303`）。
- 文档写 `OpenChatSession` 可以多次调用（第 239 行），验收要求“同一进程两个不同 `Dir` 的会话并行……登记 `Cwd` 正确”（第 45、301 行）。全文没有写第二个会话用什么 `Kind`，也没写槽怎么分配。

场景：按验收写测试，两个会话都用 `KindChat` 打开。第二个没有登记记录和 socket：`suga ps` 看不到它，`suga send` 投不进去，`--takeover` 的“回合中拒绝”也就无从谈起。目录验收要么失败，要么只能断言第一个会话。

建议：

- 写明 `OpenChatSession` 和 `host.Open` 的使用方怎么选 `Kind`（web 用新 `KindWeb`，走 `AllocSlot`）。
- 或者把“chat 种类不分配槽”改成“每个进程只有第一个 chat 会话用槽 0”。
- 目录验收的两个会话都要断言登记记录。

### H2S-5 CORE_BLOCKING（BUG）：输入行到达时宿主不打断 Stop 等待，R7S-5 的“Stop 等待泄漏”在无按键活动的前端上仍然存在

证据：

- `Inbox.Next` 收到 `Lines()` 时直接返回，不调 `interrupt`（`inbox.go:180-181,199-200`，`line` 在 `:248-253`）。只有 `Activity`、投递、任务唤醒、读错误才会打断。
- chat 不出问题，是因为每一行之前一定先有第一次按键产生的 `Activity`。
- 二期取输入流程（文档第 262-266 行）只在 `TakeFollowUp` 取到内容时打断（步骤 2）。步骤 3 只写了“`Interrupted` 时丢弃等待”。`InputSource` 的合同（`frontend.go:240-252`）也没要求前端在 `Lines` 之前先发 `Activity`。
- chat 循环在“有行、没有 interrupted、没有 stopDone”时保留 `waiting`（`chat_loop.go:28-35`），下一个回合的 Stop 会覆盖它（`chat_turn.go:468`）。

场景：web（第一个使用方）配置了同步 Stop hook。回合结束后宿主阻塞在 `Inbox.Next` 等 Stop。用户在页面发来一行，经 `Lines()` 到达，没有 `Activity`。新回合开始，旧的等待没有被打断，也没有被消费。新回合的 Stop 覆盖旧等待，旧 hook 的 block 回复丢失，等待协程泄漏。这正是 R7S-5 第 2 点的场景，二期声称已覆盖。

建议：

- 宿主在 `Next` 返回 `HasInput` 而且 `stop != nil` 时打断等待，回复并入 `Lost`。chat 下这时等待已经被 `Activity` 打断过，结果不变。
- 或者在 `InputSource` 合同里规定“每行之前必须先发 `Activity`”，并由宿主测试固定下来。
- 宿主测试补一项：无 `Activity` 的测试前端在 Stop 等待中送一行，hook 的回复并入下一回合。

### H2S-6 CORE_CORRECTIVE：push 回合（`:go` 链、自动推回）开始前要打断 Stop 等待，步骤 11 没写

证据：`autoPushTurn` 和 `goChainExit` 在返回 push 回合前都会调 `interruptStopWait`（`chat_go.go:398`、`chat_go_chain.go:298`）。二期把等待交给宿主管理，但步骤 11 只对“完成回合的交还插话”打断等待（文档第 255 行）。`AfterTurn` 只返回 `*TurnRequest`，前端已经碰不到等待。

场景：同步 Stop hook 加 `:nudge auto`。自动推回回合在旧的 Stop 等待仍在时开始，结束时新的 Stop 覆盖旧等待，旧回复丢失。

建议：在步骤 11 写明，凡是立即运行的下一回合（push、交还插话、follow_up），开始前都由宿主打断 Stop 等待，回复并入 `lostReply`。基线补“自动推回 + 同步 Stop hook：hook 回复进入推回回合”。

### H2S-7 CORE_CORRECTIVE：错误分类与渲染时机、SIGINT 路径、Exited 检查顺序，与 chat 现状不一致或者没写

证据与问题：

1. SIGINT 路径。`s.ctx.Err() != nil` 时（steering 关闭时 Ctrl-C 是 SIGINT），chat 不发 Stop hook，不调 `idle.EndTurn`，把 `backs` 计入 `steersDropped`，结束 go 链，然后返回 `ctx.Err()`，CLI 以 130 退出（`chat_turn.go:420-428`）。文档步骤 9 写“启动 Stop”且不分情况，`TurnReport` 和 `Run` 的返回值也没写这条路径。
2. 渲染时机。chat 在 Stop 启动之前就渲染完：`render.Error`、取消提示、`Status` 行、`denied_tools`、`nudgeShow`、长回合通知（`:417-462`）。Stop 启动失败的提示（`:471`）在 Status 行之后。草案只有 `AfterAnswer`（正常产出时）和 `AfterTurn`（在 `EndTurn` 之后，步骤 10、11），失败和取消路径的渲染只能挪到 Stop 启动之后，屏幕上的先后顺序会变。
3. Exited 检查顺序。chat 先检查 `turnEnd.Exited`，再处理交还插话（`:490-495`，在 `:502-518` 之前），退出时交还插话不运行，只计入 `steersDropped`。文档把 Exited 放在最后一步 12，排在步骤 11“完成回合的交还插话作为下一回合运行”之后。如果 Close 恰好在回合完成时到达（completed 为真且 exited 为真），会在退出中的会话上再开一个回合。
4. 宿主发出的通知去哪。chat 把 UserPromptSubmit、PostToolUse 的 hook 通知写到 `errWriter()`（steering 打开时是 `steerOut`，`chat_turn.go:285,358`），PostToolUse 前后还会 `stopThinking`/`startThinking`。`lostReply` 的提示是英文行 `Note: delivering hook reply…`（`:290`）。宿主改发 `Frontend.Notice` 后，chat 的 `termFrontend` 用的 `w` 是 `stderr`，不是 `errOut`（`chat.go:239`），通知会盖在输入行上。lost reply、后台 Stop 失败、`Waiting for more input.` 也都没有对应的 Notice 种类（文档只加了 `NoticeTitle`）。
5. 取输入时的前端动作。StopDone 且无输入时 chat 打一个空行，有输入时 `render.External`（`chat_loop.go:256-262`）；行读成功后 `clearInterrupt()`（`:59`）；`leave` 在 `Close` 之前调 `render.endThinking()`（`:189`）。草案里没有对应的点。

建议：

- 给 `TurnReport` 加 `ProcessCancelled`。这种回合不启动 Stop、不调 `EndTurn`，`Run` 返回 `ctx.Err()`。
- 把前端回调拆成“回合结束渲染”（`End` 之后、结算之后、Stop 之前，传入完整 `TurnReport`）和“下一回合决定”（Stop 与 `EndTurn` 之后）两个点。
- 把 Exited 检查提到交还插话处置之前。
- 列出新增的 Notice 种类（lost reply 投递、后台 Stop 失败、等待更多输入），并写明 chat 对 hook 通知的去向（`errWriter`，带 `stopThinking` 包裹）。
- 用一句话写清 StopDone 时的前端提示由谁做（可以作为 `BeforeRead` 的参数，或者新增 Notice）。

### H2S-8 CORE_CORRECTIVE：`ExitHooks` 并非“不变”，它依赖的状态迁到了宿主

证据：

- `ExitCounts` 里的 `steersDropped` 由 chat 回合在 SIGINT 和 Exited 路径上累加（`chat_turn.go:426,493`）。
- `ExitLostReply` 读的是 chat 的 `s.waiting` 和 `s.lostReply`，并会打断等待（`chat/frontend.go:64-72`）。
- 二期后这些都由宿主的回合驱动和循环持有。文档第 272 行写“`ExitHooks`……不变，只去掉 Asker 解绑”。

场景：照文档实施，chat 的 `exitLost` 读到的 `waiting` 永远是 nil。退出时打不断宿主手里的 Stop 等待，“hook 回复未送达”的退出告警消失，`TestChatHostCharStopLostReply` 一类基线会失败或漏判。

建议：把 `steersDropped`、lost reply、Stop 等待在退出时的打断改为宿主内部处理。`ExitHooks.ExitCounts` 只留前端自有的 follow_up 数和 `!!` 待发标志，接口相应收窄。

### H2S-9 CORE_CORRECTIVE：`Dir` 的说法有歧义；chat 传进程目录会忽略配置项 `workspace`；hook 进程的 cwd 没有随 `Dir` 变

证据：

- 第 236 行写“`Dir` 为空时保持现状（chat、run）”，第 238 行又写“chat……以进程目录作为 `Dir` 传入”，没有说清是 `wiring.Options.Dir` 还是 `host.OpenOptions.Dir`。现在 chat 的工作区取配置项 `workspace`，否则进程目录（`config/paths.go:51-63`）。如果 chat 给 `wiring.Options.Dir` 传进程目录，配置了 `workspace` 的用户会换到另一个工作区，属于行为变化。
- hook 命令用 `exec.CommandContext` 启动，没有设置 `Dir`（`internal/hooks/hooks.go:438`），进程 cwd 不随会话变化。目标 3 写的“hook 的 cwd 都对”只对事件字段 `CWD` 成立。

建议：写明 chat 只设 `host.OpenOptions.Dir`（等于进程目录），`wiring.Options.Dir` 保持为空。目标 3 和验收改为“hook 事件的 `cwd` 字段”，或者在本期顺带让 hook 进程的 `cmd.Dir` 取会话目录（属于行为面扩大，要列入范围）。

### H2S-10 CORE_CORRECTIVE：State 的发出点和字段装不下所列语义；并发提问、回合外提问时 Phase 会错

证据：

- `Queue` 只有 `Steer`、`FollowUp`、`Held`（`frontend.go:165-166`），没有排队中的投递数，文档却在“投递入队、取走后”发 State。`FollowUp` 是前端自己的队列，`LoopFront` 没有地方报告它的长度。
- `SessionInfo` 现有字段是 `ID`、`Model`、`Mode`，文档要的是 ID、Title、Model、Mode、Cwd，但代码组织表只写了“补全注释”。`:model` 切换模型后不会重发 State。
- 提问可能来自后台 worker 子 agent，这时不在回合里（R7S-3 的场景），而且可能有两个同时进行。文档说“返回后发 State（回到 turn）”，`Waiting` 只能放一个。
- 任务数只在“唤醒与结束通知”时发出，任务开始（工具或 `:bg` 启动的后台任务）不会触发。web 拿它判断空闲释放时会读到旧值 0，正是 R7S-3 的“杀后台任务”场景。

建议：

- 给 `Queue` 加投递计数，前端队列长度由 `LoopFront` 报告。
- Phase 按“当前是否有回合、未答问题的集合”推导，不写死成“回到 turn”。`Waiting` 改为列表，或者写明只报最早的一个。
- 任务开始时也发出（`tasks.Manager` 的启动回调或 `Tasks.List` 轮询）。
- `SessionInfo` 的新增字段写进代码组织表。

### H2S-11 CORE_CORRECTIVE：`OpenChatSession` 多次调用时的进程级副作用没有逐项列出

证据：`EnsureBuiltinAgents`（写 `$SUGA_HOME/agents`，`agent_flag.go:128,194`）、`StartTrashPurge`（once）、`warnReadRootsOnce`、受保护配置快照的 `Advance`（`cli/chat.go:93-101`，作用于整个进程）、`SessionModelReference` 读续接会话的模型（`run.go:168-181`），都在 cli 的 chat 路径上。文档只说了日志和两个 once（第 111 行），`OpenChatSession` 的返回清单也没写哪些步骤留在 cli。

建议：列一张表，对每一步写明它在 `OpenChatSession` 里还是留在 cli，是不是进程级动作，多次调用是否安全（例如 `Advance` 只能由 chat 在横幅显示后调用，web 不能调用）。

### H2S-12 CORE_CORRECTIVE：PreToolUse 迁移的三处细节

证据：

1. 门必须从原始 hooks 客户端取：`GateOf(o.Hooks)`。不能从 `RecordHooks` 包装后的 `s.hooks` 取，chat 注释写明了这一点（`chat.go:230-232`，`session.go:285`）。
2. 拒绝文本走 i18n 的 `model.hook.*` 键（`chat/i18n.go:35-37`，目录在 `internal/i18n/catalog/*/model.ini:30`）。现在 `host` 不 import `i18n`，`OpenOptions` 也没有 Translator，二期要加。
3. `recorder` 现在是 runner（`chat.go:234`），迁入后要写明是 `o.Runner`。

建议：在“安全”一节写明这三点。反向验证除了“去掉装配”，再加一条：改成 `GateOf(s.hooks)` 后用例必须失败（可以直接复用已有的 `test/ptye2e/chat_pretool_test.go`，基线第 5 项与它重复）。

### H2S-13 CORE_CORRECTIVE：follow_up 走 `BeforeRead` 和 `Intercept`，会改变 chat 的屏幕和命令语义

证据：chat 在回合结束后，在 `runTurn` 内部直接取 follow_up（`chat_turn.go:161-172`），不重画提示符，不调 `idle.Touch`，也不经过命令解析（Tab 排队时只拦本地命令和表内 `:` 命令，`followup.go:102-113`）。文档的取输入流程是先 `BeforeRead`（chat 画提示符，也就是发起 `source.Request`），再 `TakeFollowUp`，取到后交给 `Intercept`。

场景：

- 回合结束后先出现一个空提示符，紧接着 follow_up 回合开始，屏幕和现在不同（`chat_steer_screen_test` 一类用例按屏幕判断）。
- 排队的 `/tmp/x 文件` 这类以 `/` 开头的消息会经过 `canonCommandLine` 和 `unknownCommandHint`，可能被当成命令处理。

建议：`TakeFollowUp` 放在 `BeforeRead` 之前。follow_up 作为 `Decision{Turn}` 直接运行，不经过 `Intercept`；或者 `Intercept` 收到带 `Source=followup` 的输入时只走消息分支。

### H2S-14 CORE_CORRECTIVE：基线和反向验证守不住上面这些行为

对照以上发现，基线 1-8 项缺少下列用例，且各项都可以用 ptye2e 加假模型自动验证：

- steering 关闭时回合中 Ctrl-C 以 130 退出，并且不发 Stop（H2S-1、H2S-7）；
- steering 关闭时 `send --steer` 排到下一回合（H2S-1）；
- 第二次 Ctrl-C 在回合收尾时到达，交还插话不运行，退出告警计数正确（H2S-7 第 3 点，已有 `TestChatHostCharSecondCtrlC` 可以扩展）；
- 管道 chat 中被污染会话的记忆写入走 `skip_noask`（H2S-2）；
- 自动推回打断同步 Stop 等待（H2S-6）；
- follow_up 回合之前没有多余的提示符（H2S-13）；
- steering 打开时 PostToolUse 的 hook 通知不盖在输入行上（H2S-7 第 4 点）。

反向验证还要加：去掉 `AskProbe` 转发、`cli_mcp` 改回进程目录、push 回合不打断等待，各自对应的用例必须失败。

### H2S-15 SUGGESTION

- 修正行号：`chat.go:518` 改为 `chat.go:489`，`register.go:203` 改为 `:206`，`tasks.go:799` 改为 `:798`。
- chat 现在的 `turn_input` 事件只有两种 Source：keyboard 和 followup（`turnSource` 没有赋值的地方，`chat_turn.go:298-305`）。二期由宿主按 `Inbox` 的真实来源（send、task、stop_hook）填写。这对 chat 没有可见变化，web 会看到真实来源。建议写成有意的改进，并在宿主测试里断言。
- `wiring.Options` 已有 `Workspace` 和 `RuleCWD`，只是被 `OpenCLI` 覆盖了（`runtime_options.go:29-32,322`）。可以考虑不新增 `Dir`，改为“调用方给了就不覆盖”，少一个同义字段。
- Q3 的发版推荐（与 web 一起发）会让安全边界的移动（PreToolUse、Asker）晚于实现很久才有真实使用。建议二期单独发一个预发布版本，在 gofer 和日常 chat 上跑一段时间。

## 结论

BLOCKED。

阻断项 5 条：

- H2S-1：`LoopFront` 没有“回合开始”和“回合输入结束”两个回调。chat 回合内的终端模式切换、插话读取、条件性 `SetSteerable`、第二次 Ctrl-C 的判定、宿主生成回合的 nudge 和图片处理都无处安放，终端行为必然改变。
- H2S-2：宿主包装 Asker 后丢了 `AskProbe`，无人能答时 `CanAsk` 变为真，记忆写入的门被打开（SECURITY）。
- H2S-3：`Dir` 没有覆盖 `cli_mcp.go:61` 的审批规则加载和 agent 定义，别的目录的会话会用进程目录的项目审批规则（SECURITY / AUTHORITY）。文档事实漏列了这一处。
- H2S-4：一个进程里第二个 chat 种类的会话固定用槽 0，登记失败，目标 3 和目录验收做不到。
- H2S-5：输入行到达时宿主不打断 Stop 等待，没有按键 `Activity` 的前端（web）仍会丢失 hook 回复、泄漏等待协程，R7S-5 没有闭合。

另有 CORE_CORRECTIVE 9 条（H2S-6 至 H2S-14），SUGGESTION 1 条（H2S-15，含 4 点）。

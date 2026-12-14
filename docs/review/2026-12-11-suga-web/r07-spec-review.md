# suga web 设计 0.7 spec 轴评审（scope-reset 第 1 轮）

- 对象：`docs/design/2026-12-11-suga-web-design.md`，Draft 0.7，提交 0465fc70。
- 轴：spec（规格与正确性）。只读评审。重点是 0.7 改动的部分：web 前端接 `internal/host`、D13 回合驱动下沉、待答项改用 `tools.Question` 结构化字段、D10 改用多槽登记，以及 0.6 的 R6S-1~R6S-14 是否已解决。
- 方法：文档里的代码事实与机制假设逐条回到代码核对（HEAD 0465fc70，即 v0.67.0 之后的文档提交）。D13 对照 `internal/chat/chat_turn.go` 全文（519 行）、`chat_loop.go` 全文（295 行），以及 `chat.go` 里 `chat.Run` 的会话组装部分。网页对话流程（会话循环、follow_up/steer、空闲投递、停止、关闭释放、被接管）、待答项、接到网页，按 `internal/host` 的实际接口逐步走查。

## 核对通过的事实（摘要）

- `host.Open`：`session.go:225`；`OpenOptions`：`open_options.go:60`，字段与文档一致（Kind、Register、HoldLock、Claim、Takeover、Interactive、Hooks、StopBackground、Tasks/TaskWake、Idle、TurnRunner、Frontend）。Kind 不是 chat 时分配登记槽（`session.go:254-261`），web 可以直接用。
- `ClaimError` 的原因 `live_elsewhere`、`takeover_busy` 等，以及 `TakenOverError`：`register.go:40-74`。`personal.ErrSessionHeldInProcess`：`hold.go:30`，它包着 `process.ErrSessionLocked`（`hold.go:72`），所以文档里“先判 HeldInProcess、再判 Locked”的顺序是对的。`process.ErrSessionLocked`：`lock.go:27`。takeover 后等锁的 `holdSessionLockAfterTakeover` 已在宿主核心里（`register.go:143-156`）。
- `Frontend` 接口：`frontend.go:18-29`。`State`、`Phase`、`Waiting`、`Queue`、`Tasks` 类型：`frontend.go:140-172`。`TurnInput`、`TurnEnd`：`:56-73`。
- `Session.Submit`：`steer.go:10-24`。`Inbox.Next`、`TakeQueued`：`inbox.go:170-248`。`BeginTurn`/`BeginTurnOn`/`Turn.Run`/`End`/`Finish`：`turn.go:115-385`。`Turn.Cancel`：`turn.go:194`。`SettleTurn`：`steer.go:32-45`。
- `tools.Question` 的 `ID`、`CallID`、`Kind`（7 类）、`Options`（Reply、Label、Category、Default），`ErrAskCancelled` 在 `tools` 包：`pkg/agentcore/tools/asker.go:14-89`。主链写审批现在带 `Args`（`wiring/chat_approver.go:558`），所以“Args 非空时生成 diff”对主链成立。`internal/diffview` 存在，只依赖 `pkg/agentcore/tools/native`。
- 多槽：`process/slots.go:23-65`。按托管会话判断“自己”：`wiring/session_message.go:79-90`、`:219-222`；`TakenNames` 按 (pid, slot) 跳过：`process/shortname.go:103-107`；`FindLive` 按 (pid, slot) 排除：`process/takeover.go:80-87`。
- ACP 前端：`acpserver/hosted.go:33-60`（`Start`、`SetQueueWhenIdle`、`watchTakeover`），`openRefusal` 对 `ErrSessionLocked` 的处理：`:119`。
- 投递：`Send`（`process_client.go:130`）、`ErrNotOnline`（`:208`）、`ErrRecordUnreadable`（`:334`）、`ResolveScan`（`:343`）、`ScanDir`（`:76`）、`ErrQueueFull`（`process.go:650`）、`invalid_request`（`process.go:477,495,615`）。`personal.ErrSteerQueueFull`：`personal/steer.go:30`。
- 错误字段：tool 事件的占位文本在 `observe.go:360`（文档写 357-359，差一行）。model attrs `attempt`/`streamed`/`retries`/`retry_wait_ms`/`retry_reason`/`fallback`：`observe.go:166-196`。`ToolErrors` 把 `EventDenial` 也算进去：`analyze.go:279,312-314`。`ShellFailures` 的判定是 status 非 ok 或 exit_code 非 0：`analyze.go:344-347`。`Retries`/`RetryWaitMs`/`FailedAttempts`：`analyze.go:86-108,256-257,385`。
- 来源：`store/session_origin.go:13-17`。`InteractiveSession` 遇到未知 origin 按交互类处理（`:47-56`），所以 `web` 会话归入较长的保留期，不需要改 gc。`originWanted` 默认只列 chat：`cli/sessions.go:452-463`。`MarkSessionUsedInteractively` 只给 run、acp 来源的会话打标：`personal/session_origin.go:48-56`。
- 逐字事件：`personal.Event.MessageID` 覆盖 `text_delta`/`reasoning_delta`（`runner_types.go:282-292`，`runner.go:289`）。

## 0.6 发现的闭合情况

| 0.6 编号 | 0.7 状态 | 说明 |
|---|---|---|
| R6S-1 | 基本解决 | Kind、Options、Args、`ErrAskCancelled` 都已在 `tools` 包里。剩下 `Question.ID` 没有人填，见 R7S-3 |
| R6S-2 | 部分解决 | 投递状态机、hops、短名、任务唤醒、空闲整理、hooks 记录，由 `host.Open` 提供。PreToolUse（R7S-2）、`Session.Start`、回合中拒绝接管、Stop 等待中断（R7S-5）仍没有分配 |
| R6S-3 | 已解决 | 宿主核心按托管会话判断“自己”（见上） |
| R6S-4 | 已解决 | 每个槽有自己的记录和 socket，清理只删本 (pid, slot) 的文件 |
| R6S-5 | 已解决 | 不再共用 socket |
| R6S-6 | **未解决** | `wiring.OpenCLI` 仍然从进程取工作区和 cwd，见 R7S-1 |
| R6S-7 | 已解决 | 问题数与错误事件数分开命名，不声称与 `AnalyzeTrace` 相等 |
| R6S-8 | 已解决 | 行号差一行（R7S-13） |
| R6S-9 | 已解决（计划改 `originWanted`、打 Interactive） | — |
| R6S-10 | 交给宿主核心设计 | 第一个网页会话用的是槽 0，见 R7S-12 |
| R6S-11 | 部分解决 | 等锁逻辑已下沉，错误映射写了。进程内单飞没有写，见 R7S-11 |
| R6S-12 | 部分解决 | `batch` 已删除。“网页持锁会让后续 `suga run --session` 回合失败”没有列为已知行为，见 R7S-10 |
| R6S-13 | 字面上已解决，实际没有 | 判断依据 `State.Tasks.Running` 宿主从不发送，见 R7S-3 |
| R6S-14 | 已解决 | — |

## 发现

### R7S-1 CORE_BLOCKING（BUG / SECURITY）：网页会话没法按会话自己的 cwd 组装，工具、规则、目录边界都会落在 `suga web` 的启动目录（R6S-6 未解决）

证据：

- `wiring.OpenCLI` 不收 cwd 参数。工作区取 `appconfig.ResolveWorkspacePath()`，也就是配置的 `workspace`，否则用 `os.Getwd()`（`config/paths.go:51-63`）；`RuleCWD` 取 `os.Getwd()`（`wiring/runtime_options.go:260-267`），再在 `:322` 覆盖 `opts.Workspace`。`cli_mcp.go:61`、`capabilities.go:308`、`manifest.go:593`、`rules.go:87` 也都退回到 `ResolveWorkspacePath()`。
- 新会话记录的 cwd 是 `r.cfg.Workspace`（`personal/runner_sessions.go:155`），也就是进程的工作区，不是对话框里选的目录。
- 宿主核心有三处也取进程 cwd：
  - `host.NewSessionOn` 的 `cwd, _ := os.Getwd()`（`host/session.go:105`），hook 事件的 `CWD` 取它（`:394`）；
  - `registerProcess` 用 `os.Getwd()` 写登记记录的 `Cwd`（`host/register.go:203-208`）；
  - chat 的 PreToolUse 门（`chat/hooks_gate.go:38`）也是。
- chat 续开另一个目录里的会话时，cwd 检查可能把进程 `Chdir` 到会话目录（`cli/run.go:184-198`，`personal/cwd.go:14-22`）。这是进程级操作，一个 `suga web` 进程里同时跑多个不同目录的会话时不能用。
- 文档写“`OpenSession` 工厂用 `wiring.OpenCLI` 按 cwd、模型、审批档位组装”（设计第 245 行），修订记录还把它列为 R6S-6 的解决。但代码里没有这样的入口，文档也没有写要新增。

场景：

- 在 `~` 运行 `suga web`，新建会话选 `~/work/suga`。会话记成 `~`；`shell_exec` 在 `~` 下执行；项目规则（AGENTS.md）读的是 `~` 的；写审批与目录外访问的边界是 `~`，比用户选的项目大得多（SECURITY）。
- 续接一个 cwd 是 `~/work/xhen` 的历史会话，工具在 `suga web` 的启动目录里跑。chat 在这种情况下会询问或拒绝（`personal/cwd.go:14-22`），网页什么都不说。

建议修正：

- 在 `internal/wiring` 新增按指定目录组装 chat 模式 runtime 的入口（例如 `OpenChatAt(ctx, dir, opts)`），把 `OpenCLI` 里与 cwd 无关的 ChatMode 组装抽出来共用。Workspace、RuleCWD、MCP 门的策略、session 记录的 cwd 都从参数取，不读进程 cwd。
- 写明它与配置项 `workspace` 的关系（建议网页会话一律用会话 cwd）。
- 宿主核心的 `Session.cwd`、登记 `Cwd`、`nameDir` 的回退值改为取会话 cwd，或由 `OpenOptions` 传入。这一项改 `internal/host`，要进入“范围”一节。
- 测试：两个不同目录的网页会话同时运行，各自的 `shell_exec` 工作目录、hook 事件的 `cwd`、`suga ps` 的 cwd 都正确。

### R7S-2 CORE_BLOCKING（SECURITY）：PreToolUse hook 在网页会话里不会执行

证据：

- PreToolUse 是 chat 自己装上的：`chat.Run` 从 hooks 客户端取出 `ToolGate`，用 `internal/chat/hooks_gate.go` 的 `newToolGate` 包一层，再交给 `runtime.SetCallRewriter`（`chat/chat.go:229-233`，`cli/chat.go:155`）。
- 这个门会拒绝调用：hook 返回 `deny`/`block`/`reject` 时拒绝，hook 出错时也拒绝（fail closed，`hooks_gate.go:17-26` 和 `denyDecision`）。
- `host.Open` 的 `Hooks` 只覆盖 SessionStart/SessionEnd/Stop 的记录（`host/hooks.go`）。宿主核心设计明确写了 ACP“不执行 hooks（含 PreToolUse）”（宿主核心设计第 86 行）。
- 0.7 设计：
  - `internal/web` 禁止 import `internal/chat`；
  - D13 下沉表只有 UserPromptSubmit、PostToolUse、Stop；
  - 工厂返回的会话参数只有“hooks、任务管理器与唤醒、空闲设置、模型列表”；
  - 全文没有出现 PreToolUse 和 `SetCallRewriter`。
  
  但能力矩阵与“用户可见结果”承诺网页会话的 hooks 与 chat 相同。

场景：用户配置了 PreToolUse hook，用来拦截 `git push` 或写受保护目录。在审批档位 `auto`/`trust` 的网页会话里，模型调用 `shell_exec git push`，hook 不执行，调用被放行。同一个会话在终端 chat 里会被拒绝。

建议修正：

- 把 `toolGate` 从 `internal/chat` 下沉到 `internal/host` 或 `internal/hooks`。它依赖的只有 `sugahooks`、`host.EventRecorder`、i18n，不涉及终端。
- 由 `OpenSession` 工厂（或 `host.Open` 的一个选项）为 chat 和 web 共同装上。
- 测试与反向验证：网页会话里 PreToolUse 返回 deny 时，调用被拒绝，trace 有 hook 事件；去掉装配后这个用例必须失败。

### R7S-3 CORE_BLOCKING（MISSING_FUNCTION）：文档当作宿主核心现成能力的 `Frontend.State`、`Question.ID` 和“Asker 经宿主转到 `Frontend.Ask`”，在 v0.67.0 都不存在

证据：

- `Frontend.State` 没有调用方：在 `internal`、`pkg` 里搜 `.State(` 和 `frontend.State`，只有两个实现：ACP 的空实现（`acpserver/frontend.go:210`），以及 chat 的“只保存，T17 前不读”（`chat/frontend.go:154-160`）。宿主核心设计也写了“本期只实现 chat 实际读取的字段……其余随 web 设计补齐”（宿主核心设计第 207 行）。
- `Question.ID` 没有人填：注释写着“the host fills it before Ask”（`asker.go:79-81`），但全仓库没有给它赋值的代码。ACP 用的是 `q.CallID`，为空时才退回 `q.ID`（`acpserver/ask.go:84-86`）。
- 宿主不调用 `Frontend.Ask`：`internal/host` 里没有任何地方调用它。审批、记忆确认走的是 `wiring.OpenCLI` 造的 `tools.BindableAsker`（`runtime_options.go:298`），要由前端自己 `Bind`。chat 在 `chat/chat.go:438` 绑定，退出时在 `StepUnbindAsker` 解绑（`:446-449`）。没绑定时一律返回 `ErrCannotAsk`，审批按拒绝处理（`asker.go:98-128`）。
- 0.7 依赖这三项的地方：
  - 架构图和时序图：`R->>H: Asker.Ask(Question)`、`H->>F: Frontend.Ask`；
  - 待答项的 `qid: q.ID`，以及 `POST pending/{qid}`；
  - 流里 `session` 事件的“`Frontend.State`：阶段、等待中的问题、队列、后台任务数”；
  - 会话头 `web_self` 带 `Frontend.State`；
  - 空闲释放条件“State 为 idle……`Tasks.Running` 为 0”（第 246 行，也是 R6S-13 的修正）。

场景：

- 照文档实现：web 前端实现了 `Ask`，但没有绑定 runtime 的 `BindableAsker`。每个写工具审批都返回 `ErrCannotAsk`，按拒绝处理，网页上看不到待答项卡片。
- 待答项的 qid 都是空字符串，`POST /pending/` 匹配不到路由。两个 worker 子 agent 同时提问时，两个问题无法区分。
- `Tasks.Running` 一直是零值：用户关掉页面 30 分钟后，空闲释放照常进行，释放 runtime 时任务管理器关闭，正在跑的后台 agent 或 watch 被杀掉。R6S-13 实际没有修好。而 `Phase` 一直是零值 `""`，所以按“State 为 idle”实现的话又永远不会释放。

建议修正（二选一，写进设计和“范围”）：

- 在宿主核心补上：`Open` 包装 runtime 的 Asker，填 `ID` 后调用 `Frontend.Ask`；在 BeginTurn/End、Ask 进出、队列变化、任务数变化时发 `State`。这样 chat 也受影响，要列入行为基线。
- 或者由 web 前端自己做，并写明做法：
  - 绑定 `runtime.Asker`，在 `ExitStep(StepUnbindAsker)` 时解绑；
  - qid 由前端生成；
  - 阶段由 `turn_input`/`turn_end` 加上待答项状态推出；
  - 后台任务数取 `tasks.Manager.List(sessionID)` 里运行中的项；
  - 修订第 172 行的事实描述。

### R7S-4 CORE_BLOCKING（BUG）：插话被退回时映射成 409/429 并“把文字放回输入框”，和宿主语义冲突，同一条消息会执行两次

证据：

- `Turn.submit` 无论回合收没收下都会记录这条消息（`turn.go:322-327`）。没收下的会出现在 `Outcome().Unaccepted()`。
- `chat_turn.go:398` 把它们并入 `backs`。回合正常完成时，`backs` 作为下一个回合立刻运行（`:514-518`，D13 表里也写了“完成的回合把它们作为下一个输入返回”）。
- 收件箱满时（`Err = ErrSteerQueueFull`），同样记录并按上面处理。
- chat 对 `Returned` 不放回输入行，只提示“已满，作为下一条输入”或“来晚了”（`chat/steering.go:205-216`）。
- 0.7“网页对话”第 3 条写的是：`Returned` 时返回 429 `queue_full` 或 409 `not_accepted`，“都带原文，页面把文字放回输入框”。

场景：

1. 回合快结束时，用户插话“把 build/ 目录删掉”。
2. 回合正在收尾，没有收下这条插话，服务端返回 409，页面把文字放回输入框。
3. 回合正常完成，宿主把这条插话当作下一个回合直接运行。
4. 用户看到输入框里还有这段文字，以为没发出去，再点发送，同一个指令执行了两次。

建议修正：

- `Returned` 返回 200，带 `disposition:"returned"`（收件箱满时另带 `queue_full` 标记），页面提示“这条会在本回合结束后作为下一条运行”，不放回输入框。
- 只有回合被取消或失败、宿主经 D13 的“交还前端”路径把文字交回时，才放回输入框（与 chat 的 `putSteersBack` 一致）。
- 测试：回合收尾窗口里插话，确认只运行一次，并且页面不回填。

### R7S-5 CORE_BLOCKING（BUG）：会话循环层的职责没有分配：回合中会被接管、Stop 等待泄漏、`Session.Start` 和退出收尾缺失

D13 只对照了 `chat_turn.go`。下面这些在 `chat_loop.go` 和 `chat.Run` 里，0.7 既没有放进 `RunTurn`，也没有写进 web 的会话循环：

证据与场景：

1. 回合中拒绝接管依赖前端设置 `Inbox.SetBusy`。
   - `Session.takeover` 只看 `s.inbox.Busy()`（`host/session.go:210-219`），`Guard` 也一样（`guard.go:19`）。`BeginTurn` 只设置登记记录的 busy（`turn.go:144`，`session.go:180-184`），不设置 Inbox 的。
   - Inbox 的 busy 由前端设置：chat 在 `chat_input.go:248`（由 `chat_turn.go:297,310,386` 调用），ACP 在 `acpserver/server.go:398,412`。
   - 文档说“回合中的网页会话拒绝被接管（宿主核心现有行为）”（第 171、541 行），这个归属是错的。
   - 场景：网页会话正在跑回合，用户在终端执行 `suga chat --resume <id> --takeover`。宿主接受请求，用 `TakenOverError` 取消会话 ctx，网页上正在进行的回合被中途杀掉。
2. Stop 等待不会被网页输入打断。
   - `Inbox.Next` 收到一行输入时直接返回，不中断 Stop 等待（`inbox.go:180,199`）。只有 `Activity` 和投递、任务唤醒会中断。
   - chat 靠第一次按键产生 `Activity`，还在 `takeFollowUp`、下一回合前调用 `interruptStopWait`（`followup.go:118-137`，`chat_turn.go:517`）。
   - 0.7 让回合中的 follow_up 进 InputSource 行队列，由 `Inbox.Next` 取出，web 的 InputSource 也没写要发 `Activity`。
   - 场景：配置了同步 Stop hook（例如等远端回复的 hook 服务），用户在回合中排了一条 follow_up。回合结束、Stop hook 开始等待后，`Inbox.Next` 立刻返回这一行，新回合开始，旧的等待既没有中断也没有被消费。新回合结束时 `waiting` 被新的等待覆盖（`chat_turn.go:468`），旧 hook 的 block 回复和 lost reply 都丢了，等待的 goroutine 也泄漏。
   - 同类还有：`NextResult.Lost` 要并入下一回合（`chat_loop.go:248`）；Stop 回复开启的回合要设置 `stopHookActive`（`:30-34`），否则 hook 一直收到 `stop_hook_active=false`，可能无限续跑；`StopDone` 但没有输入时继续等（`:36-38`）。
3. `Session.Start` 没有调用。
   - 它负责：执行 SessionStart hook 并返回首回合的附加上下文，建立后台 Stop（`bgStop`），并标记 `started`（`host/session.go:412-427`）。只有标记了 `started`，`Close` 才会做退出告警、结算排队投递（`DiscardQueued`）和 SessionEnd hook（`close.go:80-85`）。
   - chat 在 `chat.go:518` 调用，ACP 在 `hosted.go:47` 调用；0.7 全文没有提到。
   - 场景：网页会话的 SessionStart/SessionEnd hook 不执行，`hooks.stop_background` 不生效。退出时排队的 `suga send --wait-processed` 不会按 discarded 结算。
4. 回合中 `Close` 的收尾。
   - `Close` 在回合中只是开始退出（`close.go:44-56`），要由跑回合的 goroutine 在收尾后检查 `ExitPending` 再调用一次 `Close`（`chat_loop.go:177-194`）。
   - 0.7 写了“等 `Session.Done`（最多 10s）”，但没写会话循环要这样做；不做的话 `Done` 永远不会关闭，每次退出都要等满 10s 超时，锁和登记也不会按顺序释放。
5. `ExitHooks` 没有实现。退出告警需要前端报告排队的 follow_up 数、丢弃的插话、lost reply，还要解绑 Asker（`open_options.go:359-377`）；web 的行队列（上限 20 条）正好属于 follow_up。

建议修正：

- 在“网页对话”里加“会话循环职责表”，逐项写清由 `RunTurn` 负责、web 循环负责还是明确不做：`Inbox.SetBusy`、Stop 等待的中断与 `Lost`、`stopHookActive`、`Session.Start` 及其返回的上下文、`ExitPending` 后再次 `Close`、`ExitHooks` 四个方法、`idle.Touch`。
- 更正第 171、541 行的归属。
- 测试补充：网页回合中 `--takeover` 被拒（`takeover_busy`）；follow_up 排队加同步 Stop hook 时，hook 的 block 回复不丢；SessionStart 和 SessionEnd 都执行。

### R7S-6 CORE_CORRECTIVE：D13 的下沉与保留划分有缺项，`TurnRequest`/`TurnReport` 承载不了 chat 现有行为

对照 `chat_turn.go` 全文，下沉表与接口草案缺少以下内容（chat 回到 `RunTurn` 后会因此变化，或者 web 会缺功能）：

- 投递批次：`SettleTurn` 需要 `[]host.Queued`（`NextResult.Batch`，`chat_turn.go:253,260,406`），`host.Input.Deliveries` 只有 ID 与来源（`frontend.go:195-212`）。`TurnRequest` 要另外带上 `Batch`。
- 交还消息的 `pre`：`steerTurn.pre` 会作为 `PreInjected` 进入下一回合（`:231-247,336`），与 held 消息的顺序有约定（held 在前）。
- push 回合：`:go` 和自动推回的回合不取 held 消息（`:233`），推回链在 `beginNudgeTurn` 里读 held 之前的 `line`（`:218-224`）。`TurnRequest` 需要“push 回合”标志。nudge 留在 chat 的话，`RunTurn` 至少要接受这个标志，否则 chat 的推回回合会吞掉 held 消息，行为改变。
- 交还消息作为下一回合开始时，要用 `SettleSendSteers(next.ids, nil)` 告诉 `send --steer --wait` 的发送方（`:176`）；下一回合开始前要中断刚启动的 Stop 等待（`:517`）。表里只有“作为下一个输入返回”。
- 结束判定：`autoPushGate`、`goChainExit` 需要 `len(backs)`、`completed`、`cancelled`、`turnEnd.Exited`（`:480-489`）；状态行需要 `DeliveredCount`（`:447,455`）；进程 ctx 结束时要区分 Ctrl-C 退出（`:420-428`）和 `ErrAborted`（`:429-431`）。`TurnReport` 要列全这些字段，或者直接带 `TurnOutcome`。
- 插话入口：chat 在回合开始时调用 `SetSteerable(true)`，结束时调用 `CloseInput`（`steering.go:72,266`）。不调用的话，`suga send --steer` 在回合中只会排队到下一回合（`turn.go:164-170`，`:300-318`）。web 也要调用；表里没有写由谁做。
- 标题：表里写“首条消息命名会话，经 Notice 告诉前端”，但 `NoticeKind` 里没有标题类（`frontend.go:78-121`）。要写明新增 Notice 种类或 Event。
- follow_up 的顺序：chat 用 Tab 排队的消息在回合结束后最先运行，排在投递和任务唤醒之前（`chat_turn.go:161-172`）。web 由 `Inbox.Next` 取出，在 Go 的 select 里与投递随机竞争（`inbox.go:179-196`），顺序和 chat 不同。要写明这是接受的差异，还是在 web 循环里先取自己的行队列。

建议修正：把签名草案补全（或者写明“`RunTurn` 收 `NextResult` 与 `steerTurn` 等价物”），下沉表加上上面各项。给 T11 基线补“push 回合不吞 held 消息”和“交还消息成回合时 `--wait` 收到 running”两个用例。

### R7S-7 CORE_CORRECTIVE：`OpenSession` 工厂要抽出的内容大多不在 `internal/cli/chat.go`

证据：任务管理器与唤醒通道（`cli/run.go:210-219`）、`setupSession`（`ApplyAddDirs`、`AdoptSessionCwd`，`:236-249`）、`applyAgent`/`setDispatch`（`:200-208`）、`StartTrashPurge`（`:234`）、cwd 检查（`:184-198`），以及“先关任务管理器、再关 runtime”的顺序（`:226-229`），都在 `cli/run.go`。`cli/chat.go` 只有 hooks 客户端、空闲设置与模型列表（`:22-29,64-76`）。

影响：只照文档从 `chat.go` 抽函数，网页续接的会话里，之前 `:add-dir` 加的目录不会生效（每次访问都会问目录外访问），后台任务的唤醒通道也没有来源。

建议修正：代码组织一节改为从 `run.go` 的 chat 分支和 `chat.go` 一起抽出，列出工厂的返回值（runtime、hooks、任务管理器与唤醒、空闲设置、模型列表、`setupSession`、释放函数及释放顺序）。

### R7S-8 CORE_CORRECTIVE：`Submit` 的处置结果没有写全

证据：`Submit` 有五种处置结果（`frontend.go:217-223`，`steer.go:15-23`）。文档只写了 `Returned`。

- `Started`：HTTP 判断“回合进行中”后、调用 `Submit` 前，回合结束了，`Submit` 返回 `Started`（“the caller runs it”）。这时要改走 InputSource，否则这条插话直接丢失。
- `Rejected`：会话正在退出、被接管或空闲释放，要映射为 409（例如 `host_changed`）。
- 空闲时选 `steer` 模式发送，按文档走 InputSource 开回合，这与 `Started` 一致，应该写明。

建议修正：在第 3 条里写全五种处置结果的 HTTP 映射和页面行为，测试加上“回合结束时竞争插话”的用例。

### R7S-9 CORE_CORRECTIVE：rule_persist 第二问的条件与空回复

证据：

- 第二问在“总是允许”和“总是拒绝”之后都会出现，并且只在 `policy.PersistAsk` 打开时才问（`wiring/chat_approver_ask.go:90-111`）。
- 第二问的选项里有 `Reply:""` 的默认项（只存在本会话，`approval_options.go:74-80`），记忆确认等也可能有空回复。

场景：页面只在“总是允许”后预期第二张卡片，“总是拒绝”之后的第二问会显示成没有上下文的卡片。服务端如果按“`reply` 为空就 400”（与消息接口同样的写法）校验，用户选默认项时就会被拒绝。

建议修正：第 3 条和界面第 12 条改为“总是允许或总是拒绝之后，按配置可能有第二问”。写明 `reply:""` 是合法值，校验时按“是否等于某个选项的 `Reply`”判断，不按“非空”判断。测试加上空 `Reply` 的用例。

### R7S-10 CORE_CORRECTIVE：网页会话持锁对 `suga run --session`（gofer）的影响没有列出（R6S-12 的建议未采纳）

证据：`suga run` 每个回合取一次会话锁，不登记（`host/register.go:22-25`）。网页会话从打开到空闲释放（默认 30 分钟）一直持有会话锁（`HoldLock:true`）。

场景：一个 gofer 派发的会话，在两次 `suga run --session` 之间被网页续接。之后 30 分钟内 gofer 的 run 回合都会因为 `ErrSessionLocked` 失败。网页上“发送”看到的是 `host=none`，事先看不出会有这个后果。

建议修正：在“安全、数据、运维”或宿主表里列为已知行为（与 chat 相同）。可以考虑在会话头对 origin 为 run、acp 的会话提示“续接后在空闲释放前，后台 run 会拿不到锁”。

### R7S-11 CORE_CORRECTIVE：同一进程内对同一会话的并发打开没有防护（R6S-11 的单飞建议未采纳）

证据：

- claim 锁会串行化两次打开，第一次登记成功后，第二次得到 `ClaimError`（`register.go:89-113`）。
- 但登记失败只发一个 `NoticeRegisterFailed`，不算失败（`session.go:294-303`）。这时第二次打开能通过 claim，然后在持有表上得到 `ErrSessionHeldInProcess`（`hold.go:72`）。文档说这“不会出现……出现即 500”（第 484 行）。
- 两个标签同时点发送时，正常情况下第二个会得到 409 `host_changed`，但这个会话其实正是本进程在托管。

建议修正：web 前端按会话 ID 单飞：第二个请求等第一次打开完成后直接走 `web_self` 分支。`ErrSessionHeldInProcess` 也映射为“已在本进程托管”，改走第 3 条，不返回 500。

### R7S-12 SUGGESTION：第一个网页会话用的是槽 0

证据：`AllocSlot` 返回最小的空闲槽号，进程里还没有登记时返回 0（`process/slots.go:75-89`），所以 `suga web` 的第一个会话登记为 `<pid>.json`。

建议：第 498 行和第 804 行“老版本看不到槽 n≥1”是对的，可以补一句：第一个网页会话老版本看得到，按 chat 处理（老版本不认识 Kind）。老版本的 `--takeover` 会照常发 takeover 请求，网页会话空闲时接受。

### R7S-13 SUGGESTION：几处事实细节

- `observe.go:357-359` 应为 `:360`。
- 问题类别“拒绝”里的“tool 事件 status=denied”实际不存在：拒绝时事件的 kind 会改成 `denial`（`observe.go:354-356`）。写成“`denial` 事件”即可，避免实现时重复计数。
- `OpenOptions.Origin` 和 `Kind` 的注释只列了 chat、run、acp（`open_options.go:67,81`），加 web 时一并更新注释。

### R7S-14 SUGGESTION：每个网页会话一套 runtime 的资源开销

每个 `OpenCLI` runtime 都会各自启动 MCP 服务器子进程，各自建任务管理器。一个 `suga web` 里开 N 个会话，就有 N 套 MCP 进程。建议在运维一节写明，并说明空闲释放会回收它们。

### R7S-15 SUGGESTION：`inspect trace --web` 是否带写能力（R6S-17）仍未写明

第 102、256 行写“改为启动同一服务”。建议明确它与 `suga web` 完全相同（包括网页对话），或者只读。

## 结论

BLOCKED。

阻断项有 5 条：

- R7S-1：网页会话的工作区、规则、hook cwd、登记 cwd 都取 `suga web` 进程的 cwd，没法按会话目录组装（R6S-6 未解决）。工具会在错误目录执行，目录边界也会变大。
- R7S-2：PreToolUse hook 的装配在 `internal/chat` 里，网页会话不会执行。用户配置的拦截规则在网页上失效。
- R7S-3：`Frontend.State`、`Question.ID`、宿主经 `Frontend.Ask` 提问，在 v0.67.0 都不存在。按文档实现的话，审批一律被拒，待答项无法寻址，空闲释放会杀掉后台任务。
- R7S-4：插话被退回时返回 409/429 并回填输入框，而宿主会把它作为下一回合运行，同一条消息会执行两次。
- R7S-5：会话循环层职责没有分配：Inbox busy（回合中会被接管并杀掉回合）、Stop 等待的中断与 lost reply、`Session.Start`、`ExitPending` 收尾、`ExitHooks`。

另有 6 条 CORE_CORRECTIVE（R7S-6 至 R7S-11）需在修订中更正，4 条 SUGGESTION（R7S-12 至 R7S-15）。

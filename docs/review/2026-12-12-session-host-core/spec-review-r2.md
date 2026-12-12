# suga 宿主核心抽取设计 0.2 spec 轴评审（第 2 轮，闭合确认）

- 对象：`docs/design/2026-12-12-session-host-core-design.md`，Draft 0.2，提交 479dcd7b。另参考 `docs/research/2026-12-12-agent-host-architecture-survey.md`。
- 轴：spec。只读评审，没有跑测试。0.2 新增的机制都回到 HEAD 的代码，以及 acp-go-sdk v0.20.0 的类型做了核对。
- 第 1 轮报告：`spec-review.md`（HS-1 至 HS-16）。

## 一、第 1 轮逐条判定

| ID | 判定 | 依据（0.2 段落 / 代码） |
|---|---|---|
| HS-1 ACP 自锁 | 已解决（有补充，见 HS2-3） | 进程内持有表加 ctx 凭据（`:315-319`、D8 `:406`）；ACP 每回合的 ctx 带凭据（`:337`）。对 ACP 的 Prompt 路径成立 |
| HS-2 ACP 下 Stop hook 挂起、不收敛 | 已解决 | ACP 本期不执行 hooks（`:82`、S6.5 `:343`、D7 `:405`） |
| HS-3 D6 前提与自动批准 | 已解决 | 事实改正（`:117`）；D6 维持拒绝，并写明理由与后续开放条件（`:404`）；安全一节写“ACP 不新增可作答的问题类别”（`:356`） |
| HS-4 前端接口 | 部分解决 | `Activity`（`:182,197`）和 `SubmitResult`（`:196`）解决了按键打断 Stop、插话放回输入行。但“`Cancel` 只取消回合，退出由前端调 `Close`”在回合中退出时会改变屏幕输出，还有竞态，见 HS2-1 |
| HS-5 ACP 生命周期 | 已解决 | new/load/resume/close、同连接重复 load、跨连接冲突、usage_test 改写都已写明（`:335-339`）；同进程重复认领由持有表查出（`:319`） |
| HS-6 用户可见变化 | 部分解决 | `chat --resume` 被拒、takeover、gc 都写进了用户可见结果（`:49`）和兼容一节（`:379-380`）。但“`data gc` 跳过该会话的维护”与代码不符，见 HS2-4 |
| HS-7 多槽细节 | 已解决 | 回退路径按槽命名、临时文件按槽、`slot` 字段、Kind 由调用方传入、进程内分配互斥（`:298-301`） |
| HS-8 子 agent 身份 | 部分解决 | 改为按托管会话识别（`:303-306`），但 ctx 继承在后台任务里断开，见 HS2-2 |
| HS-9 undo/rewind 终端表现 | 已解决 | 确认留在 chat 前端，不改（`:293`） |
| HS-10 选项模型 | 已解决 | `OptionCategory` 加 `Default`，按调用生成，三个变体都有测试（`:262-290,390`）；ACP 的取消映射为 `ErrAskCancelled`（`:345`） |
| HS-11 ACP 投递语义 | 已解决 | 空闲投递记为 queued，`--wait` 不会立即返回；held 不因 Prompt 释放；hops 取最大值（`:342`），与 chat 合并时取最大值一致（`chat_delivery.go:27-36`） |
| HS-12 PreToolUse | 已解决 | 明确 ACP 不执行，含 PreToolUse（`:82`） |
| HS-13 退出序列、锁切分、接管并发 | 已解决（留待计划） | `busy` 归宿主、`closed` 各自一份（`:323`）；takeover 经 Session 互斥锁串行化（`:328`）；退出序列按实际 LIFO 在计划中逐条列出，并由 characterization 固定（`:330`） |
| HS-14 run 范围 | 已解决 | 只换 Open，回合仍直接调 `runner.Run`（`:349-350`） |
| HS-15 S2 事实 | 已解决 | 文案保持“确认被取消”，`ApprovalPromptWithTranslator` 已在 chatui（`:239-241`） |
| HS-16 测试与反向验证 | 已解决（小缺口见 HS2-6） | gofer 主机端到端（`:393`）、反向验证清单扩充（`:395`）、select 语义改正（`:325`） |

## 二、0.2 新增内容的核对

核对通过：
- acp-go-sdk v0.20.0 有 `user_message_chunk`、`session_info_update`、`current_mode_update`、`notice`（`types_gen.go:11025-11053`），也有客户端能力 `session.notices`（`:1235`）。`ContentChunk.MessageId` 存在（`:1931`）。
- personal 已有 turnID（`observeScopeFrom(ctx).turnID`、`budget.go:83`），所以 `<turnID>-<序号>` 的 MessageID 可实现。
- `tool_call` 事件由 `toolEventHook` 在执行前发出，带 CallID（`personal/runner_events.go:18-69`）。chat 的审批 diff 就依赖它先于审批到达，所以把 ACP 的工具上报移到 Event 出口，在时序上可行。
- 多槽：临时文件、`slot` 字段、回退路径、分配互斥都已补上。PID 复用时按 ProcStart 单独清理（`:302`）。
- ACP 空闲时接受 takeover、回合中拒绝，与 chat 一致（`:340`）。

### HS2-1 CORE_BLOCKING（BUG）：“退出 = 先 `Cancel` 再 `Close`”会改变回合中退出时的终端输出，并可能在两次调用之间开一个新回合

证据：
- 0.2 写明“回合中退出键先取消再退出”，`Cancel` 只取消回合（`:183,198`）。
- 现在回合收尾按 `turnEnd.exited` 分两路（`chat/steering.go:189-195` 的 `endTurn(exit)`，`chat_turn.go:487-498`）：
  - 退出时，插话计入 `steersDropped`，退出警告打印“%d inserted message(s) were not run on exit”（`chat.go:585-589`）；go 链以 `endGoChain(stop, !exiting)` 静默结束（`chat_go_chain.go:286-288`）；随后直接返回 `errExitChat`，不再取下一个输入。
  - 只取消时，插话退回输入行（`putSteersBack`），go 链打印停止行，主循环继续取下一个输入。
- 回合收尾迁入 `host.Turn` 之后，核心只看到“被取消”，看不到“正在退出”。

场景：
- 回合中按两次 Ctrl-C：go 链多打一行停止提示；插话被放回输入行，而不是计入退出警告，警告行消失。
- `Cancel` 返回后、`Close` 到来之前，核心的合流从队列里取走一条 `suga send` 投递（或任务唤醒）并开了新回合。这条投递原本应在退出时按 discarded 结算（`DiscardQueued`），现在被处理了一半，还多耗了 token。

建议：
- 二选一：`Close(reason)` 在回合进行中先标记 exiting，再取消回合 ctx；或者 `Cancel(exit bool)`。
- 回合收尾按 exiting 走原来的退出分支，exiting 之后 Inbox 不再取新输入。
- characterization 加“回合中第二次 Ctrl-C”的 ptye2e 断言：退出警告的计数、没有 go 链停止行、排队投递 discarded。

### HS2-2 CORE_CORRECTIVE：托管会话的 ctx 标记在后台任务里会丢失，子 agent 的消息来源和“禁止发给自己”回到第 1 轮的问题

证据：
- 后台任务一律在新的 `context.Background()` 里运行（`pkg/agentcore/tasks/tasks.go:316`）。后台子 agent 和 worker 的回合因此拿不到 `host.WithHostedSession` 的值。
- 0.2 只写了“子 agent 回合继承它”（`:303`）。现在按 pid 判断，不依赖 ctx。

场景：chat 里的后台 agent 调 session_message：`senderOf` 找不到槽，来源变成空；“禁止发给自己”也不再拦截它给父会话发消息。

建议：
- 写明标记的传递方式：tasks 启动时显式复制这个值，或者 personal 记录子会话到根会话的映射，由宿主查表。
- 判不出时回退到“本进程唯一托管会话”或按 pid 拒绝。
- ctx 键建议定义在 `internal/personal`，不要定义在 `internal/host`，免得 wiring 依赖 host。
- S4 测试的“含子 agent 回合”要包括后台任务。

### HS2-3 CORE_CORRECTIVE：持有表只改了 `Runner.Run`，另外三处仍只认 Runner 自己的 `heldLocks`

证据：
- 除了 `runner.go:569-582`，还有三处在取锁前只查本 Runner 的 `heldLocks`：`compact.go:816-824`（`breakSegment`：手动或空闲整理）、`segment_clear.go:61-69`（`ClearContext`）、`undo_runner.go:72-78`（undo 判断是否已持锁）。
- 0.2 只写了“`Runner.Run` 检查 ctx 凭据”“`HoldSessionLock` 改为基于持有表”（`:317-318`）。

场景：
- 实施时如果去掉 `heldLocks`、只认凭据，chat 的 `:compact`、空闲整理、`:undo` 会在 30s 后报会话被锁（chat 自己持着锁）。
- 如果 `heldLocks` 留着，两套机制并存，ACP 的凭据只对 `Run` 有效。现在不出错，但 web 若在每回合 runtime 上调 Compact，会自锁。

建议：在持有表一节列出全部四个检查点，统一为“ctx 凭据或本进程持有表命中”，并为每处补“持有中可执行”的单测。

### HS2-4 CORE_CORRECTIVE：“`data gc` 跳过该会话的维护”与代码不符，维护窗口会被整个拒绝

证据：维护窗口（`gc --vacuum`、spill 压缩等）只要存在任何登记记录，就整体拒绝：“this ledger is in use, stop these suga processes first”（`cli/gc_maintenance.go:128-140`）。只有普通 `data gc` 按会话跳过（`data_gc.go:255-277`）。0.2 在 `:49,364,414` 都写成“跳过该会话”。

场景：gofer 有任何 suga-acp 会话开着，`suga data gc --vacuum` 和 spill 压缩的 apply 就全部失败。原来只在回合进行中才失败。

建议：用户可见结果、Q3 和 CHANGELOG 按实际行为写；或者设计里改维护窗口的判定（例如只看持锁中的回合）。

### HS2-5 CORE_CORRECTIVE：ACP 事件统一出口要写明与原权限 hook 上报一致的字段和时序

证据：
- 现在 `permissionHook.BeforeTool` 发的 `tool_call` 带 kind、locations、diff 内容、rawInput（`acpserver/policy.go:178-206`）。`RequestPermission` 引用同一个 toolCallId。
- gofer 按 kind 做自动批准和记忆（`gofer/internal/runner/acp/runner.go:968-985`）。
- worker 的问题经 `AskWorker` 走另一条上报（`worker_ask.go`）。
- 0.2 只写了“从权限 hook 移到 `Frontend.Event`”（`:344`）。`personal.Event` 只有 ToolName、CallID、ToolArgs、Change，kind 要靠 runtime 的 `LookupTool` 才能算出。

场景：迁移后的 `tool_call` 缺 kind，或者 locations、diff 晚于 `request_permission` 到达，gofer 的 auto_allow_kind 判定和日志都会变；子 agent 的工具调用没有对应的 `tool_call`。另外工具结果的内容会进入 gofer 的 acp.jsonl，没有写是否脱敏、是否截断。

建议：
- 写明 `tool_call` 的字段与现在一致：kind 由前端按回合的 `LookupTool` 计算，与原来同源；
- 写明时序：`tool_call` 先于 `request_permission`；
- 写明 worker 调用的处理；
- 工具结果按现有 trace 的脱敏与大小上限截断；
- S6 测试断言字段和顺序，并把“工具上报字段与 0.1 版一致”加入反向验证。

### HS2-6 SUGGESTION：小项

- `Activity` 同时“刷新空闲计时”（`:182`），但现在只有完整的一行输入才 `idle.Touch()`（`chat.go:667`），按键不刷新。照写会改变空闲整理开始的时间。建议 Activity 只打断 Stop，不刷新计时；或者把这个变化写明。
- ACP 的 LoadSession 现在先重放历史再登记状态（`server.go:276-297`）。接入 `host.Open` 后，应先 Open（续开检查、持锁）再重放，避免被拒绝的 load 已经给客户端推了历史。
- 反向验证（`:395`）再补两项：`Activity` 打断 Stop，以及 HS2-1 的“回合中退出不取新输入”。
- 一个 suga 会话的 agent key 是 suga，但它当前由 ACP 托管时，gofer 的 `suga send` 投递会从“不在线、稍后重试”变成“排队到下一个 Prompt”（`gofer/internal/mail/deliverer.go:436-470`）。建议在兼容一节写一句。

## 结论

BLOCKED。

- 第 1 轮 16 条：已解决 13 条（HS-1、HS-13、HS-16 附带补充项），部分解决 3 条（HS-4、HS-6、HS-8）。
- 本轮新增阻断项 1 个：HS2-1。修正方法明确，改动小：退出语义交给 `Close` 或 `Cancel(exit)`，exiting 之后不再取输入，并补 characterization。
- 修正项 4 个：HS2-2 至 HS2-5。
- 按设计的停止条件，第 2 轮仍有 `CORE_BLOCKING`，交给用户决定。

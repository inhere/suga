# suga 宿主核心抽取设计 0.3 spec 轴评审（第 3 轮，闭合确认）

- 对象：`docs/design/2026-12-12-session-host-core-design.md`，Draft 0.3，提交 5afe0263。用 `git diff 479dcd7b 5afe0263` 对照了 0.2 → 0.3 的全部改动。
- 轴：spec。只读评审，没有跑测试。只做闭合确认：逐条判定第 2 轮的 HS2-1 至 HS2-6，并检查 0.3 的其他改动有没有引入新的阻断。
- 行号：设计文档按 0.3；代码按 HEAD。

## 一、第 2 轮逐条判定

| ID | 判定 | 依据 |
|---|---|---|
| HS2-1 回合中退出 | 已解决（附一条澄清，见 HS3-1） | 接口语义 `:199-200`：`Close` 在回合中先标 exiting，Inbox 停止取输入，再取消回合；回合收尾按“退出”处理；退出键和提示符处第二次 Ctrl-C 都直接调 `Close`，不先调 `Cancel`。characterization 补了“回合中第二次 Ctrl-C 的屏幕与投递结算”（`:398`），反向验证有“回合中 Close 不再取新输入”（`:401`） |
| HS2-2 后台任务的托管会话 id | 部分解决（见 HS3-2） | ctx 键改到 personal（`:305`），并要求后台任务启动时显式带入。但引用的位置错了，带入点又在 agentcore 里，不能 import personal |
| HS2-3 四处取锁点 | 已解决 | `:319` 列全 `runner.go:569-582`、`compact.go:816`、`segment_clear.go:61`、`undo_runner.go:72-78`；characterization 固定 `:compact`/`:clear`/`:undo` 不自锁（`:398`）；反向验证覆盖四处（`:401`） |
| HS2-4 gc 描述 | 已解决 | 用户可见结果（`:50`）、数据一节（`:370`）、Q3（`:420`）都按“有任何登记即整体拒绝”写，与 `cli/gc_maintenance.go:128-140` 一致 |
| HS2-5 ACP 工具事件出口 | 已解决 | `:346-350`：`tool_call` 的字段由同一组函数生成（即 `policy.go:188-201` 的 `toolKind`/`toolLocations`/`toolDiff`/`toolRawInput`/`callTitle`）；`request_permission` 排在 `tool_call` 之后；worker 不变；结果内容经脱敏并沿用现有截断。S6 测试有断言（`:399`）。另核实：provider 层拒收缺 CallID 的响应（`agentcore/api/provider.go:155`），所以 `personal` 的 `tool_call` 事件一定带 CallID，能与 `request_permission` 的 toolCallId 对上 |
| HS2-6 小项 | 已解决 | `Activity` 不刷新空闲计时（`:198`）；load 先 Open 再回放，冲突时不回放（`:338`）；反向验证补了 Activity 与回合中 Close（`:401`）；兼容一节补了“不在线 → 排队到下一个 Prompt”（`:385`） |

## 二、HS2-1 新语义与 chat 现有退出路径的对照

现有路径：
- 回合中按退出键：`turnInput.endTurn(exit=true)` 置 `exited`，再取消回合 ctx（`chat/steering.go:189-195`）。
- `runOneTurn` 照常走完收尾，顺序是：渲染中断与状态、计算 `stopMessage`、启动 Stop（前台或后台）、`idle.EndTurn`（`chat_turn.go:440-480`）。
- 之后 `goChainExit(..., exiting)` 静默结束 go 链（`chat_go_chain.go:286-288`）。exited 分支把插话计入 `steersDropped` 并返回 `errExitChat`，不进入 `!completed` 时的退回分支，也不取下一个输入（`chat_turn.go:487-498`）。
- 主循环随即退出，defer 依次执行退出序列：`DiscardQueued`，再 `discardPendingSendSteers` 和插话丢弃警告，再中断 Stop 并打印 `lostReply`，再 SessionEnd（`chat.go:565-605`）。

0.3 的语义对应关系：
- 标记 exiting 对应 `exited`；取消回合对应 `cancel()`。
- 收尾“按退出处理”覆盖 go 链静默和插话计数两点。
- “Inbox 停止取输入”对应 `errExitChat` 之后主循环不再调用 `nextChatInput`。
- 排队投递留给退出序列按 discarded 结算，与 `DiscardQueued` 一致。

结论：与现有退出路径一致；第 2 轮指出的“`Cancel` 与 `Close` 之间开新回合”的竞态已消除。剩下一处时序要写明，见 HS3-1。

## 三、0.3 其他改动的核对

- 四处取锁点：全部列出。chat 的 `:compact`/`:clear`/`:undo` 用的是 chat 自己的 `s.ctx`，前端执行命令时要用宿主给的、带凭据的 ctx；这一点由 characterization 兜住（`:398`），不另立条目。
- ACP 工具事件出口：可行，理由见 HS2-5 一行。权限 hook 里那张按调用记状态的表（`pendingCall.state`，`policy.go:360-397`）现在保证“被拒的调用只发一次 failed”。迁移后由 `tool_result` 统一发 completed/failed，拒绝路径也不再单独发 failed，不会重复。这一点计划里按“状态序列与现状一致”断言即可。
- `State` 不映射到 ACP：只是去掉了一项 0.2 新增的出站内容，没有回归风险。
- `MessageID` 不经 sugasdk：已核实 `sugasdk.convertEvent` 逐字段复制（`pkg/sugasdk/types.go:354-355`），SDK 公开类型不变，属实。
- gc 描述：与代码一致。
- GR109 表：“会话锁是 OS 文件锁，随进程退出释放”与 `lock_unix.go`/`lock_windows.go` 一致。

没有发现新的阻断问题。

### HS3-1 CORE_CORRECTIVE：写明 `Close` 要等回合收尾结束后再执行退出序列，并写明 exiting 期间进来的输入怎么处理

证据：
- `:200` 写了先标 exiting、再取消、收尾按退出处理，但没有写退出序列（`DiscardQueued`、中断 Stop、SessionEnd、关登记、释放锁）由谁执行、什么时候开始。
- 在 chat 里，`Close` 来自按键所在的 goroutine，回合在宿主自己的 goroutine 上跑。如果 `Close` 取消回合后不等收尾，就直接执行退出序列，会和回合尾部并发：
  - 回合尾部会启动 Stop（`chat_turn.go:466-476`），可能发生在 SessionEnd 之后；
  - `settleTurnDeliveries` 可能发生在释放锁之后。
- 另外，exiting 期间进来的 `Submit(steer)`（键盘或 `suga send --steer`）应该怎么返回，没有写。现在 exit 之后插话计入丢弃，`send --steer --wait` 的发送方由 `discardPendingSendSteers` 收到 discarded。

建议：在 `:200` 补两句：
- `Close` 等当前回合的收尾结束后，在会话所属的 goroutine 上执行退出序列；回合不响应取消时，与现在一样一直等。
- exiting 之后 `Submit` 一律返回不接受；已经插入的 send steer 由退出序列按 discarded 结算。

characterization 的“回合中第二次 Ctrl-C”断言按这个顺序写：先看到回合中断，再出现退出警告，再执行 SessionEnd。这是措辞层面的澄清，计划阶段写清即可，不阻断。

### HS3-2 CORE_CORRECTIVE：后台任务带入托管会话 id 的位置引用错了，带入点受 agentcore 分层约束

证据：
- 0.3 `:305` 写的是“后台任务在新的 `context.Background()` 里运行（`personal/tasks.go:316`）”。实际位置是 `pkg/agentcore/tasks/tasks.go:316`；`internal/personal/tasks.go` 只有 221 行。
- 启动后台子 agent 的地方是 `pkg/agentcore/tools/native/agent.go:439`，它的 `tasks.Spec.Run` 闭包也在 agentcore 里。按 `pkg/agentcore/layering_test.go`，这两处都不能 import `internal/personal`，所以没法直接写 `personal.WithHostedSession`。

场景：实施者照“启动时从发起回合的 ctx 取出并写入任务 ctx”去做，要么违反分层守卫，要么只好在 agentcore 里再定义一个键，两套键并存。

建议：二选一写进 S4.6：
- (a) 在 agentcore 的任务启动处，用 agentcore 已有的中性机制带过去。例如把 `api.SessionIDFrom` 这类 ctx 值的转移做成 `tasks.Spec` 上一个通用的“保留 ctx 值”的钩子，由 wiring 注入要保留哪个键。
- (b) wiring 的子 agent 执行（`wiring/subagent.go:131` 已有 `ParentSession`）沿父会话链找到托管会话，在子 agent 回合的 ctx 里补写。

同时把引用改成 `pkg/agentcore/tasks/tasks.go:316`。反向验证里“含后台子 agent”（`:401`）保持不变。

## 结论

PASS。

- 第 2 轮的 HS2-1 至 HS2-6：已解决 5 条，部分解决 1 条（HS2-2）。
- HS2-1 的新语义与 chat 现有退出路径一致，没有发现新的竞态，只需补一处时序说明（HS3-1）。
- 0.3 的其他改动没有引入新的 `CORE_BLOCKING`。
- 剩下 2 个 `CORE_CORRECTIVE`（HS3-1 的时序与 exiting 期间的输入、HS3-2 的引用更正与带入点），都是措辞和落点层面的问题，可在编写实施计划时一并写清，不影响进入人工计划 Gate。

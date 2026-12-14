# 宿主核心二期设计 spec 轴评审（第 2 轮闭合确认）

- 对象：`docs/design/2026-12-14-session-host-core-phase2-design.md`，Draft 0.2。
- 提交：dd0b9b29（main）。
- 轴：spec（规格与正确性）。只读评审。
- 范围：
  - 核对第 1 轮的 CORE_BLOCKING（H2S-1~H2S-5）是否真正闭合；
  - 核对修订有没有引入新的 CORE_BLOCKING；
  - CORE_CORRECTIVE 只看是否处理过。
- 方法：0.2 的新回调、回合步骤 1-21、取输入流程、审批提问、目录各节，逐条回到代码对照：
  - `internal/chat`：`chat_turn.go`、`chat_loop.go`、`chat_input.go`、`steering.go`、`followup.go`、`ask.go`；
  - `internal/host`：`inbox.go`、`close.go`、`session.go`；
  - `pkg/chatui/lineedit/pump/pump.go`；
  - `internal/wiring`：`cli_mcp.go`、`runtime_options.go`；
  - `internal/cli`：`agent_flag.go`。

## 第 1 轮 CORE_BLOCKING 闭合情况

### H2S-1 CLOSED：`LoopFront` 缺回合开始和回合输入结束两个回调

依据：

- 新增四个回调（设计第 198-202 行）：
  - `PrepareTurn`：回合步骤 1，在取 held 之前，对应 `chat_turn.go:215-225` 的 nudge 开局和 `nudge.request`；
  - `TurnStarted(t)`：步骤 9，在 `BeginTurn` 之后、`Run` 之前，对应 `:316,324`；
  - `TurnInputEnded()`：步骤 12，在读 `Outcome` 之前，对应 `:380-382`。第二次 Ctrl-C 的 drain（`steering.go:258-288`）因此仍能记下 Exited；
  - `TurnEnded`：步骤 15，在结算之后、Stop 之前，对应 `:406` 之后到 `:463` 之前的渲染。
- 职责表写明：
  - `SetSteerable` 由前端在 `TurnStarted` 里决定，chat 只在 steering 打开时调用，对应 `steering.go:62-72`；
  - 终端模式切换由前端做；
  - `PrepareTurn` 对宿主生成的回合（交还插话、follow_up、push）同样调用（设计第 148-150、156 行）。
- SIGINT 路径：步骤 14 报告 `Interrupted`，调 `TurnEnded`，不发 Stop，`Run` 返回 ctx 错误，对应 `chat_turn.go:420-428`。
- 基线补了第 9、10、12 项（steering 关闭时的 Ctrl-C 与 `send --steer`、第二次 Ctrl-C、SIGINT 退出码 130）。

残留：终端模式切换从 `BeginTurn` 之前（`chat_turn.go:297` 对 `:308`）挪到了 `BeginTurn` 之后（`TurnStarted`）。窗口只有 `BeginTurn` 内的一次登记写，基线 9 能兜住，记为 H2S-19（SUGGESTION）。

### H2S-2 CLOSED：宿主包装 Asker 后丢了 `AskProbe`

依据：

- 绑定条件改为 `OpenOptions.Asker` 非空且 `CanAsk()` 为 true（设计第 230 行）。不绑定时 `BindableAsker.CanAsk` 仍为 false（`asker.go:143-151`）。
- chat 传入“stdin 是终端”，与现在 `chatInputSource` 判定终端的条件一致（`chat_input.go:186`，`chat.go:437`）。
- 宿主 asker 实现 `AskProbe`（第 174 行）。安全一节写明“记忆判定的‘能否问人’不变”（第 294 行）。
- 基线 11（管道 chat）、宿主测试“`CanAsk` 为 false 时不绑定”、反向验证都已列出。

残留：设计没写宿主 asker 的 `CanAsk` 是否转问前端；chat 的 `chatAsker.CanAsk` 还会看输入是否已关闭（`ask.go:27-36`）。按现有退出顺序，输入只在 `StepCloseInput` 关闭（`chat_input.go:492-503`，唯一调用点 `chat.go:453`），而它排在 `StepUnbindAsker` 之后（`close.go:86-89`）。所以即使宿主侧返回常量 true，也不会在无人能答时放宽。记为 H2S-18（SUGGESTION）。

### H2S-3 CLOSED：`Dir` 漏掉审批规则加载和 agent 定义

依据：

- 事实一节补上了 `cli_mcp.go:61`、`agent_flag.go:129-133`、`hooks.go:438`（设计第 38、124 行）。
- 方案（第 71、243-244 行）：
  - `OpenCLI` 在调用方给了 `Workspace`/`RuleCWD` 时不覆盖；
  - `newCLIMCPGate` 按这个工作区加载审批规则；
  - `SessionSpec.Dir` 同时决定 agent 定义的加载目录和 hook 进程目录。
- chat、run 不传目录，结果不变，配置项 `workspace` 照旧生效（第 243、245 行）。这也闭合了 H2S-9。
- 目录验收断言“A 的 deny 规则不作用于 B”，反向验证覆盖“不覆盖工作区”和“审批规则按工作区加载”两项（第 319、321 行）。

### H2S-4 CLOSED：同一进程第二个 chat 种类会话登记失败

依据：

- 非目标写明“一个进程只托管一个 chat 种类的会话（槽 0）”（第 82 行）。
- 事实一节写了槽的分配规则（第 130 行，`host/session.go:253-261`）。
- 目标 3 和目录验收改为“两个非 chat 会话”，走 `AllocSlot`（第 45、246、319 行）。按 `process.go:368-376`，非 chat 种类每个槽有各自的记录和 socket，验收可以做到。

### H2S-5 CLOSED：输入行到达时宿主不打断 Stop 等待

依据：

- `Inbox.Next` 收到输入行且有 Stop 等待时，先打断等待，回复进 `Lost`（第 67、176、278 行，D9），宿主测试覆盖“无 `Activity` 时打断”。
- 我核对了“chat 不受影响”这一说法：
  - pump 在第一个字节处做 activity 握手，必须等宿主 `AckActivity` 之后字节才交给编辑器（`pump.go:44,185-186`，`chat_input.go:452-457`）；
  - 管道输入每次读取都新建 `chatActivityReader`（`chat_input.go:600`），同样有握手；
  - `Inbox.Next` 在 `Activity` 分支里打断后把 `stop` 置空（`inbox.go:182-186,201-205`）。

  所以 chat 的输入行到达时，等待已经被打断，新增的分支不会触发。`Next` 只有 chat 调用（`chat_loop.go:247`），ACP 不受影响。
- push 回合开始前也打断等待（步骤 18，H2S-6 一并处理）。

## CORE_CORRECTIVE 处理情况（只看是否处理）

| 编号 | 处理 |
|---|---|
| H2S-6 | 已处理（步骤 18、20、21 都先打断等待；宿主测试“push 回合前打断”） |
| H2S-7 | 已处理（步骤 13-21 按真实顺序重写；SIGINT、Exited 先于交还插话、`NoticeLostReply`、后台 Stop 失败的 Notice） |
| H2S-8 | 已处理（丢弃的插话与 lost reply 由宿主计数，`ExitHooks` 收窄为前端排队数、标题、输入） |
| H2S-9 | 已处理（chat 不传目录；hook 进程目录随 `Dir`） |
| H2S-10 | 已处理（`Queue.Deliveries`、`FollowUps()`、`NotifyQueue`、Phase 推导、并发提问）。任务开始不单独发 State 是有意的取舍，写明了 |
| H2S-11 | 部分处理（第 132 行列了日志、两个 once、MCP 与任务管理器；`EnsureBuiltinAgents`、受保护快照 `Advance`、`SessionModelReference` 仍没有逐项写明归属）。不阻断，留给实施计划 |
| H2S-12 | 已处理（`GateOf(o.Hooks)`、recorder、`o.Translator`、`host → internal/i18n`） |
| H2S-13 | 已处理（`TakeFollowUp` 返回 `*TurnRequest`，不经提示符和 `Intercept`）。但措辞引出 H2S-16 |
| H2S-14 | 已处理（基线 9-12，宿主测试与反向验证补齐） |
| H2S-15 | 已处理（行号已更正，Q2 改为单独发版） |

## 新发现

### H2S-16 CORE_CORRECTIVE：步骤 21 的“否则”可能把“取消或失败回合之后取 follow_up”漏掉

证据：

- chat 在交还插话放回输入行之后返回 `nil, nil`（`chat_turn.go:505-512`），`runTurn` 随即 `takeFollowUp`（`:161-172`，注释写明“a cancelled turn included”）。
- 0.2 的取输入流程不再有 `TakeFollowUp`（第 276-281 行），只剩步骤 21。步骤 21 写的是“否则 `TakeFollowUp()`”，紧接在步骤 20“取消或失败 → `ReturnSteers`；完成 → …”之后。

场景：回合中用户按 Tab 排了一条消息，又插了一条话，然后按 Esc 取消回合。如果“否则”被理解成“步骤 20 两个分支都没走”，排队的消息不会运行，宿主回到 `BeforeRead` 画提示符。这和现在“取消后立即运行排队消息”不同，排队消息要等下一个回合结束才会运行。

建议：步骤 21 改为“步骤 20 取消或失败分支之后、或没有交还插话时：`TakeFollowUp`”。基线加“取消回合 + Tab 排队：排队消息立即运行”。

### H2S-17 CORE_CORRECTIVE：push 回合（步骤 18）排在 Exited 检查（步骤 19）之前，宿主应自己守住

证据：

- chat 在决定 push 时把 exited 传进去：`autoPushGate(..., turnEnd.Exited)` 和 `goChainExit(..., exiting=turnEnd.Exited, ...)`（`chat_turn.go:480-489`），Exited 时不会 push，然后在 `:490-495` 退出。
- 0.2 让宿主先接受 `AfterTurn` 返回的 push 并立即运行（步骤 18），再检查 Exited（步骤 19）。正确性全靠前端自己判断 exited。

建议：在宿主侧写明不变式：`Outcome.Exited` 或 `ExitPending()` 时，忽略 `AfterTurn` 返回的 push，直接进入步骤 19。也可以把步骤 19 移到步骤 18 之前。宿主测试加“前端在 Exited 时仍返回 push，宿主不运行”。

### H2S-18 SUGGESTION：写明宿主 asker 的 `CanAsk` 怎么算

建议写成：已绑定，并且前端实现了 `AskProbe` 时按前端的结果（chat 的 `chatAsker.CanAsk` 还会看输入是否已关闭，见 `ask.go:27-36`）；前端没有实现 `AskProbe` 时为 true。这样不必依赖 `close.go:86-89` 的解绑先于关闭输入这一顺序。

### H2S-19 SUGGESTION：终端模式切换挪到了 `BeginTurn` 之后

`chat_turn.go:297` 的 `source.SetBusy(true)` 原本在 `BeginTurn`（`:308`）之前。0.2 改到 `TurnStarted`。中间只有登记 busy 和 `turn_input` 事件，影响很小。建议在实施计划里写明这个先后变化，并让基线 9 在回合一开始就发 Ctrl-C。

## 结论

PASS。

第 1 轮的 5 条 CORE_BLOCKING（H2S-1~H2S-5）都已闭合，修订没有引入新的 CORE_BLOCKING。新增 2 条 CORE_CORRECTIVE（H2S-16、H2S-17），可以在实施计划里落实；2 条 SUGGESTION（H2S-18、H2S-19）。H2S-11 部分处理，留给实施计划逐项列出。

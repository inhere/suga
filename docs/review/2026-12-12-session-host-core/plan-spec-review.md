# suga 宿主核心抽取实施计划 0.1 spec / 可执行性评审（第 1 轮）

- 对象：`docs/plans/2026-12-12-session-host-core-plan.md`，Draft 0.1，提交 48b71518。对应设计 0.4（e0ae3ca3）。
- 轴：spec 与可执行性。只读评审，没有跑测试。凡是任务里写了文件、函数、行号、测试名、SDK 能力的，都回到 HEAD（48b71518，代码与 3ca87b03 相同）以及 acp-go-sdk v0.20.0 逐项核对。
- 分类规则同设计评审：CORE_BLOCKING 仅限 BUG、SECURITY、DATA、MISSING_FUNCTION、AUTHORITY 中会阻断实施或导致错误结果的问题；其余为 CORE_CORRECTIVE 或 SUGGESTION。

## 核对通过（摘要）

- T01 列出的函数都在 `chat_input.go`：Deliver 系列与 deliveryLine 系列在 `:276-356`，raw 系列在 `:680-793`，`chatTerminalIO`/`lockedWriter` 在 `:900-923`。
- T02 列出的函数都在 `process.go`：路径函数在 `:306-366`，扫描与客户端在 `:694-990`。
- T03：`Open` 在 `runtime.go:400` 起，约 550 行；移出 `Options`/`ModelOption`/`Runtime`/`OpenCLI` 等（`:30-399`）和三个尾部函数（`:953-997`）之后，文件不超过 700 行，目标可达。
- T04：`runner.go` 第 1–471 行是类型与常量，`New`/`Run`/`turnHooks` 合计约 400 行，目标可达。
- 设计第 3 轮的两条 CORRECTIVE 都已落到任务里：HS3-1（Close 等回合收尾、exiting 期间不接受 Submit、send steer 按 discarded 结算）在 T15 第 2 条；HS3-2（由 wiring 子 agent 执行器补写托管会话 id，agentcore 不改）在 T09 第 4 条。
- T11 第 3 组的退出顺序与 `chat.go` 现有 defer 的 LIFO 执行顺序逐条一致（`:622,565,504,501,496,416,333,321,318,239`）。
- acp-go-sdk v0.20.0 具备计划用到的全部能力：`ResumeSession`/`CloseSession`，`ContentChunk.MessageId`（`types_gen.go:1931`），`ClientSessionCapabilities.Notices`，`SessionUpdateNotice`（字段 Title、Severity、Description），`user_message_chunk` 与 thought 的构造函数。
- `.gofer/workflows/suga-verify.yaml` 存在。

## 发现

### PL-1 CORE_BLOCKING（BUG）：T05 把 `ErrAskCancelled` 定义成 `errors.New("确认被取消")`，丢掉了对 `context.Canceled` 的包装

证据：
- 现有定义是 `fmt.Errorf("确认被取消: %w", context.Canceled)`（`internal/chat/ask.go:16`）。注释写明：包着 `context.Canceled`，“so the runner records the turn as cancelled”（`:13-15`）。
- approval 层把它包进 `tools.ErrAborted` 时保留原因（`pkg/agentcore/tools/approval.go:16-31`）。
- 设计 0.4 S2 只要求“文案保持”，没有说可以去掉包装。

场景：chat 主链审批时按 Ctrl-C，回合不再被识别为“取消”，而是当作普通错误。屏幕上的结束行、trace 里的状态、`turn_end` 都会变。错误文本也从“确认被取消: context canceled”变成“确认被取消”。这违反“chat 行为不变”。

建议：
- T05 改为 `var ErrAskCancelled = fmt.Errorf("确认被取消: %w", context.Canceled)`，放在 `pkg/agentcore/tools`。只用标准库，满足分层守卫。
- 完成标准加一条单测：`errors.Is(tools.ErrAskCancelled, context.Canceled)` 成立。
- 反向验证：去掉 `%w`，这条测试和 `ctrlc_clear_test` 必须失败。

### PL-2 CORE_BLOCKING（MISSING_FUNCTION）：T15/T16 把输出改成发 Notice/Event，但 chat 的 Frontend 实现和 Notice 文案到 T17 才出现，中间状态做不到“chat 行为不变”

证据：
- T15 第 2 条：退出序列的“每条警告以 `Notice{exit_warning}` 发给前端”；第 3 条：takeover 发 `Notice{taken_over}`。T16：`render.*`、`title.Set`、notifier 改为 Frontend 回调。
- `internal/chat/frontend.go`（实现 `host.Frontend`）和 `render_notice.go`（Notice 文案）都排在 T17 才新增。
- T15 的验证要求 T11 第 2、3、4 组（接管文案、退出顺序、打标）通过；T16 要求第 5、6 组通过，完成标准都是“chat 行为不变”。
- 另外，T15 的 Close 语义（先 BeginExit，取消回合，等回合收尾）依赖“回合由宿主驱动”，但回合编排要到 T16 才迁入 `host.Turn`。T15 时宿主既不知道回合何时开始，也不知道何时结束。

场景：照计划顺序做到 T15，退出警告、接管提示要么根本不显示（没有 Frontend 接收），要么只能临时保留 chat 原来的打印。前者让 T11 第 2、3 组失败；后者让 T15 的“迁移”名不副实，相当于两套并存。T15 的“回合中 Close 的 exiting 语义”单测也无从写起。

建议：
- 把 `internal/chat/frontend.go` 和 `render_notice.go` 移到 T13 或 T15 开头：先建好前端适配，Notice 文案逐字等于现有输出。之后每迁一项，就把 chat 原来的打印替换成 Notice。
- 把“回合中 Close 的 exiting 语义”的实现和验证从 T15 挪到 T16（回合迁入之后）；或者在 T15 明确给出临时接口，让 chat 回合在开始和结束时通知宿主。
- 每个任务写明当时有哪些代码仍留在 chat、通过什么接口和宿主交互。

### PL-3 CORE_CORRECTIVE：T12 过渡期的两套持锁和 T17 的收尾写得不够，反向验证可能失败不了

证据：
- T12 第 3 条把取锁点改为 `heldIn(ctx, id) || r.heldLocks[...]`，但没写 `HoldSessionLock` 是否还往 `heldLocks` 里写。只要还写，“去掉 `compact.go` 的凭据检查”之后 chat 的 `:compact` 仍然经 `heldLocks` 放行，反向验证不会失败。
- undo 的持锁判断是不带 ctx 的闭包：`core.HeldLock = r.heldLockForUndo()`（`undo_runner.go:14,72-78`），签名为 `HeldLock func(sessionID string) bool`（`undo.go:118`），使用点在 `undo.go:219,245`。“改为 `heldIn(ctx, id)`”需要改这个签名，计划没列出。
- T17 删除 `heldLocks` 之后，chat 所有经过这四处的调用都必须使用带凭据的 ctx：回合 ctx、命令执行的 `s.ctx`、空闲整理 goroutine 的 ctx（`compact.go:799` 的 `breakSegment(..., segmentReasonIdle)`）、后台 Stop。计划只验证 `:compact`、`:undo`，空闲整理拿不到凭据时会等 30s 后静默失败。

建议：
- T12 写明过渡期 `HoldSessionLock` 不再写 `heldLocks`（或者反向验证改用一个不经 `heldLocks` 的新 Runner）。
- 把 undo 的签名改为 `HeldLock func(ctx, sessionID) bool` 列进 T12 的文件与动作。
- T17 列出 chat 中所有需要带凭据的 ctx 来源，并加一条空闲整理在持锁期间成功的用例（`TestChatIdle` 或单测）。

### PL-4 CORE_CORRECTIVE：T11 第 8 组的 `:clear` 在 chat 里不存在

证据：chat 没有清上下文的命令。`:image clear`、`:queue clear` 只是子参数（`chat_commands.go:413`、`followup.go:154`）。`Runner.ClearContext` 的唯一调用方是 `suga run --clear-ctx`（`cli/run.go:474`），而 run 不长期持锁。

场景：第 8 组在基线上写不出来，按 fail-closed 规则任务会停住；`segment_clear.go` 这一处取锁点也就没有持锁场景可验证。

建议：第 8 组改为 `:compact`、`:undo`、`:rewind`、空闲整理。`segment_clear.go` 只用持有表的单测覆盖（带凭据的 ctx 调 `ClearContext` 不自锁）。设计 0.4 S5 和 T12 里的“`:clear`”一并更正。

### PL-5 CORE_CORRECTIVE：各任务的 ptye2e `-run` 过滤与实际测试名对不上，中间任务的“chat 行为不变”没有被验证到

证据（实际测试名见 `test/ptye2e`）：
- T08 `'Send|Ps|Takeover|Session'`：`Ps`、`Takeover` 匹配不到任何测试；漏了 `TestChatResumeLive`（续开与接管）、`TestChatShortName`、`TestChatDelivery`。
- T09 `'SessionMessage|Send'`：漏了 `TestChatShortName`，而 `TakenNames` 正是 T09 改的。
- T12 `'Compact|Clear|Undo|Resume'`：没有名为 Compact 或 Clear 的测试；漏了 `TestChatIdle`、`TestChatRewind`。
- T14 `'Send|Deliver|Queue|Steer'`：`Queue` 匹配不到；漏了 `TestChatTasks`（任务唤醒正是 T14 迁移的）、`TestChatHeldSessionMessageStoredInjected`、`TestChatMixedSteerReturnStoredSplit`。
- T16 `'Steer|Stop|Hook'`：漏了 `TestChatGoChain`、`TestChatNudge`、`TestChatGoNudge`、`TestChatInterrupt`、`TestChatToolCtrlC`、`TestChatPretool`、`TestChatObserve`、`TestChatIdle`、`TestChatStatusMetrics`。这些都是回合编排迁移会触及的。
- T07 `'Approv|Danger|Trash|Origin|Memory'`：漏了 `TestChatRules`（规则落盘追问）、`TestChatWorker`（worker 各层）、`TestChatEdit`（主链补 `Args` 后的 diff）、`TestChatTrust`。

建议：
- T14、T15、T16 都改动 chat 的运行路径，每个任务都在容器里跑全量 ptye2e（约 60 分钟）。
- T07、T08、T09、T12 的过滤按上面补全，并删掉匹配不到任何测试的项。

### PL-6 CORE_CORRECTIVE：T07 的出处行号标反了，worker 各层的出处不全

证据：
- `chat_approver.go:485` 是目录外访问问题（`outsideQuestion` 的返回），`:553` 是写审批（`questionFor` 的返回）。计划把两者标反了。
- worker 的五层（origin、danger、outside、trash、policy）共用 `workerQuestion`（`chat_approver_ask.go:446-449`），调用点分别在 `:238,287,317`、`trash_guard.go:102`，以及 `askAndApply` 内的 worker policy。计划只列了 `:446`，没写 `workerQuestion` 要按层接收 Kind 和 Options。worker 回收站（`trash_guard.go:102`）没列。

建议：
- 更正两处标签。
- T07 列出 worker 五层的调用点，写明 `workerQuestion` 增加 `kind`、`options` 参数。
- 测试覆盖 worker 每一层的 Options。

### PL-7 CORE_CORRECTIVE：T14 的 `Inbox.Next(ctx, keyboard <-chan)` 没有说明 Stop 等待、活动事件和终端调用放在哪里

证据：
- 现在的 `nextChatInput`（`chat.go:821-905`）除了键盘、投递、唤醒，还处理三件事：
  - Stop 等待的 `stopDone`，以及注入回合、`lostReply`；
  - 活动事件（`processChatInputEvent` 的 `AckActivity`/`CompleteLine`，`:917-939`）；
  - 终端调用 `source.Request(render.Prompt(...))`、`render.External`、`fmt.Fprintln(source)`。
- `chatInputEvent` 是 chat 的类型，host 不能 import。
- hooks（Stop）要到 T15 才迁入。

建议：
- T14 写明 `Inbox.Next` 的输入：host 自己定义的键盘事件类型，区分行、活动、错误；Stop 等待通道作为参数，或者 T14 先不碰 Stop，留在 chat。
- 写明返回值，以及哪些终端调用留在 chat 一侧（Request、回显、Stop 提示的打印）。
- 单测覆盖“活动事件打断 Stop”在 T14 状态下仍成立。

### PL-8 CORE_CORRECTIVE：`OpenOptions` 只有一个 `Runner`，与 ACP“每回合新开 runtime”不匹配

证据：
- 设计 0.4 的“架构”一节写的是“前端从 wiring 拿 runtime（或按回合开 runtime 的工厂，ACP 用后者）交给核心”。但 T15 的 `OpenOptions{Runner, ...}` 只有单个 Runner。
- ACP 在 NewSession、LoadSession 时开的 runtime 用完即关（`acpserver/server.go:220-237,248-297`），之后再用它就是用已关闭的 store。
- 宿主在空闲和回合中需要 Runner 的地方有：投递时 `verifyDeliveryImages` 用 `runner.SessionsDir()`（`steer_send.go:46`）；`send --steer` 要调“当前回合那个 Runner”的 `Steer`（T20 第 2 条）。

建议：T15 的 `OpenOptions` 加上“回合 runtime 提供方”（chat 传固定 runtime，ACP 传按回合的工厂），并写明当前回合的 Runner 怎么交给 Inbox 和 steer。T19、T20 按此实现，并补一条单测“ACP 空闲投递带图片的校验”。

### PL-9 CORE_CORRECTIVE：T19 说新文件实现 `ResumeSession`/`CloseSession`，但两者已经存在

证据：`internal/acpserver/session_list.go:195`（`ResumeSession`）、`:274`（`CloseSession`），现有测试 `lifecycle_test.go:58-90`。

建议：T19 改为修改 `session_list.go` 的这两个方法（加 `host.Open`/`Close`），不新建同名实现。现有 `TestACPResumeAndClose` 作为回归。

### PL-10 CORE_CORRECTIVE：T22 用了 `OpenOptions` 里没有的参数，也缺 run 与 chat 的差异参数

证据：
- T22 写 `host.Open(Register=false, HoldLock=false, Claim=false)`，但 T15 的 `OpenOptions` 没有 `Claim`。
- run 打开会话与 chat 有三处不同（`cli/run.go:649-686`）：
  - 标题用 prompt，chat 用 "New chat"；
  - origin 是 `OriginRun`；
  - 返回 `existed` 给 `--clear-ctx` 用。

  `OpenOptions` 里这些都没有。

建议：T15 的 `OpenOptions` 补上 `Title`、`Origin`、续开检查开关（统一命名），`Open` 返回 `existed`。T22 引用同名字段，并加一条单测断言 run 新建会话的标题与 origin 不变。

### PL-11 CORE_CORRECTIVE：T23 的 gofer 端到端用了 `-a suga`，那是 `suga run`，不是 ACP

证据：gofer 内置模板里，`suga` 是 CLI agent（`run --prompt`），ACP 是 `suga-acp`（`gofer/internal/agent/templates.go:150-185`）。设计 0.4 测试一节同样写的是 `-a suga`。另外，ACP 会话空闲时投递要等下一个 Prompt 才进入回合，单个 `--sync` 的一次性 job 结束得很快，“运行中 `suga ps` 能看到”“下一回合出现”都很难观察到。

建议：
- 改为 `-a suga-acp` 的会话 job：第一个 prompt 让模型执行一个耗时工具，期间跑 `suga ps`、`suga send`；然后用 `gofer job say` 发第二个 prompt，确认投递并入该回合；job 结束后检查登记文件与锁已释放。
- 设计 0.4 的同一处一并更正。

### PL-12 CORE_CORRECTIVE：T01、T02 的“三个文件各 ≤600 行”按列出的函数做不到

证据：
- T01 移出 Deliver 系列（约 80 行）和 raw 系列（`:366-429` 的 win32、`:680-793`、`:900-923`，共约 200 行）之后，`chat_input.go` 还剩约 640 行。
- T02 移出路径函数（约 60 行）和扫描客户端（`:694-990`，约 300 行）之后，`process.go` 还剩约 630 行。另外，`Scan`、`recordReader`、`ErrNotOnline` 等类型和变量是否随迁也没列。

建议：完成标准改成 GR104 的 ≤1000 行，加上“主文件明显变小”这类可核对的目标；或者补全要移动的函数和类型清单。纯移动任务的判定仍以“diff 只有移动”为准。

### PL-13 CORE_CORRECTIVE：T20 改成“等 `turn_end` 返回 PromptResponse”，没写怎么保住现有的 stopReason 与错误数据映射

证据：现在的 Prompt 按 runErr 与 result 生成（`server.go:420-479`）：
- cancelled 时先补发用量（`:422-430`）；
- `ErrPermissionDenied`/`ErrReadOnly` → refusal；
- `DenialLimitReached` → refusal；
- `RunYielded` → max_turn_requests；
- `promptError` 带 `error_kind`/`reset_at`（gofer 据此分类）。

`turn_end{Status, ErrorKind, Summary}` 不一定能还原这些信息。

建议：T20 写明 `turn_end` 需要携带的字段（原 error、result 的 DenialLimitReached 与 Status、预算快照），或者 Prompt 仍直接拿到 `Runner.Run` 的返回值。把 `prompt_errors_test`、`prompt_error_kind_test`、`denial_test`、`close_during_turn_test`、`usage_test` 列为 T20 的回归门槛。

### PL-14 CORE_CORRECTIVE：漏了设计 0.4 的两项验收

- 设计 S6 测试新增了 ACP 侧的 `MessageID`（同一次模型调用的 chunk 带相同 `messageId`），T21 的验证没列。
- 设计 GR109 表中“ACP 登记失败：写日志并继续，以 Notice 告知”，T19 没有对应的动作和用例。

建议：T21 的验证补上 MessageID 用例，T19 补上登记失败的用例。

### PL-15 SUGGESTION：小项

- T08 扫描时校验文件名里的槽号等于 `record.Slot`，防止伪造记录借用别的槽的 socket 路径。另外写明 chat 续开检查在登记之前调用 `FindLive` 时 self 的槽怎么传（未登记时同 pid 的记录一律视为冲突）。
- T21 的 Notice → `notice` 映射要填 `Title`（必填）和 `Severity`，写明从 `NoticeKind` 怎么取值。
- T04 拆分后，T12 和 T13 引用的 `runner.go:569-582` 等行号会失效，建议只写函数名。
- T14 的反向验证“去掉 BeginExit，‘回合中 Close 不再取新输入’用例失败”：T14 时 chat 还没调用 BeginExit，只有 Inbox 单测能失败，建议写明这一点。

## 结论

BLOCKED。

- 阻断项 2 个：
  - PL-1：`ErrAskCancelled` 丢了 `context.Canceled` 包装，审批时按 Ctrl-C 的回合语义会变；
  - PL-2：T15/T16 的中间状态缺 chat 的前端适配，exiting 语义早于回合迁移，照计划做不到“每步 chat 行为不变”。
- 修正项 12 个：PL-3 至 PL-14。
- 修订后需要第 2 轮确认。

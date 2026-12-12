# suga 宿主核心抽取设计 0.1 spec 轴评审（第 1 轮）

- 对象：`docs/design/2026-12-12-session-host-core-design.md`，Draft 0.1，提交 e80025f9。
- 轴：spec（规格与正确性）。只读评审，没有跑测试。
- 方法：设计和盘点（`docs/research/2026-12-12-host-responsibility-inventory.md`）里的事实与机制假设，逐条回到 HEAD（e80025f9）的代码核对。涉及 gofer 的部分读了 `inhere-tools/gofer` 当前工作区的源码。行号以 HEAD 为准。

## 核对通过的事实（摘要）

- 进程登记：`<pid>.json`/`<pid>.sock`（`process.go:311,392`）；Start 先删本 pid 的 socket（`:403-404`）；Close 删除 `<pid>.json` 和 socket（`:459-460`）；扫描只接受文件名等于 `<pid>.json` 的记录，其他 `.json` 跳过、不删（`:749`）。所以“老版本跳过 `<pid>.<n>.json`、不删除”成立。判死后会删掉该 pid 的两个候选 socket（`:752-758`）；探活要求 PID 和 SessionID 都相符（`:928`）；deliver 要求请求的会话等于本 Server 的会话（`:509`）。
- `FindLive`/`WaitGone` 按 selfPID 排除（`takeover.go:78-86,154-176`）；`TakenNames` 按 ownPID 排除（`shortname.go:102-106`）；`Peers`、禁止发给自己、`senderOf` 都按 pid 判断（`wiring/session_message.go:77,112,190-197`）。
- Windows 下仍然用 AF_UNIX（`net.Listen("unix")`），不走命名管道。槽 n 的 `<pid>.<n>.sock` 只比原来长 2–3 个字符，路径长度校验和回退目录（`process_windows.go:45-81`）照样适用。
- 审批：`ParseApprovalReply`/`ParsePersistReply` 已在 `pkg/chatui/approval.go:21-55`；`ErrAskCancelled` 在 `internal/chat/ask.go:16-21`，worker 路径靠它把取消当作拒绝（`chat_approver_ask.go:385`）。危险删除只认 `yes`（`danger_guard.go:107`），目录外访问认 `r/w`（`chat_approver.go:458-466`），回收站认 `y/yes`（`trash_guard.go:43-49`）。每类问题的回答都能用有限个选项列出（另见 HS-10 的变体问题）。
- undo/rewind 的确认直接调 `source.Ask(s.ctx, "", T(...))`（`chat_undo.go:192`、`chat_rewind.go:103`），没有终端时打印 notty 后取消（`chat_undo.go:188-191`）。
- 会话锁用 flock/LockFileEx，锁跟着文件描述符走（`process/lock_unix.go:13`）；`HoldSessionLock` 在同一个 Runner 里对同一会话重复调用时返回 no-op（`personal/gate.go:228-232`）。

## 发现

### HS-1 CORE_BLOCKING（BUG）：ACP“生命周期持有会话锁”与 ACP 每个 Prompt 新开一个 runtime 的结构冲突，按 S6 实施后每次 Prompt 都会被自己的锁挡住

证据：
- ACP 没有长期存在的 runtime：NewSession、LoadSession、ResumeSession 各开一个 runtime，用完立即关闭（`acpserver/server.go:220,248`、`session_list.go:200`）；每个 Prompt 再新开一个（`server.go:363`），里面是一个新的 `personal.Runner`。
- `Runner.Run` 只认本 Runner 的 `heldLocks`；不在其中时，会在 30s 内重新 `AcquireSessionLockContext`（`personal/runner.go:569-582`）。
- flock 按打开的文件描述（open file description）计：同一个进程里另开一个 fd 去锁同一个文件，也会失败。
- 设计 S6.1（`:298`）、能力表（`:195`）、D 段都写“ACP 生命周期持锁”，`host.Open` 在打开时持锁。设计没有说明 ACP 是改成“每个会话一个长期 runtime”，还是让每回合的 Runner 认可宿主已经持有的锁。

场景：NewSession → `host.Open` 由开会话用的 Runner 持锁（这个 runtime 随后关闭，锁的归属也不清楚）。第一个 Prompt 新开 runtime，`Runner.Run` 拿不到锁，等 30s 后返回 `ErrSessionLocked`。gofer 的每个 suga-acp job 都会失败。同样的结构问题还会波及登记槽、Inbox、后台 Stop、任务唤醒：它们都需要一个跨回合存在的宿主对象，而 ACP 的 Asker、permissionHook、PreToolUse 网关都是每回合装配的。

建议：S6 先定 ACP 的宿主对象模型，二选一写进设计：
- (a) 每个托管会话持有一个长期 runtime。需要说明模式（read_only）、模型选择、agent 定义、MCP servers 这些现在每回合重新装配的东西怎么切换。
- (b) 进程级锁表：`personal` 新增“由宿主持有、各 Runner 共享”的锁登记，`Runner.Run` 据此判定 `heldByChat`。

无论选哪个，都要补单测：ACP 会话在持锁状态下 Prompt 能在 1s 内开始回合。反向验证：去掉共享，测试必须失败。

### HS-2 CORE_BLOCKING（BUG）：ACP 照 chat 执行 Stop hook，会让现有的 gofer hook 配置把每个 Prompt 挂起至多约 2 小时，block 型续跑在 ACP 下没有上限

证据：
- 设计 S6.3（`:300`）要求 Prompt“等本回合（含 Stop hook 触发的注入回合）结束再返回”；S6.5（`:302`）要求 hooks“照 chat 执行”。
- 文档推荐、用户实际在用的配置是 `hooks.command: [gofer, hook, generic, --agent, suga]` 加 `stop_args: [--wait, 7140]`、`stop_wait_sec: 7140`（`docs/usage/gofer-personal-agent.md:452-466`），Stop 最多等 `stop_wait_sec+2` 秒（同文件 `:268`，`internal/hooks/hooks.go:221-223`）。
- chat 里这个等待不挡人：提示符照常显示，任何按键、投递、任务唤醒都会 Interrupt 它（`chat/chat.go:831-905,918-923`）。ACP 回合中再来的 Prompt 被拒绝（`server.go:330`），能打断的只有 session/cancel。
- 续跑条目（`hooks.commands` 里的 `continuation_hook`，同文档 `:269,468`）返回 block 时会注入新回合。chat 靠人打字来终止，ACP 里没有对应的终止条件。
- 后台 Stop（`stop_background`）的 block 结果要到下一回合才取（`chat_turn.go:308`），和“在一次 Prompt 内完成”互相矛盾。
- Q2（`:362`）推荐的“hook 输入加 host 字段、脚本自己判断”在升级当时不生效：现有的 gofer hook 脚本不认这个字段。

场景：
- gofer 拉起的 suga-acp job，每个 Prompt 的 PromptResponse 都要等 gofer hook 的 Stop 等满（或等 web 回复），job 一直显示运行中。
- 配了续跑 hook 的用户，一个 Prompt 内可能无限续跑，直到 gofer 的 job 超时。
- 用 `gofer hook generic` 的 SessionStart 时，ACP 会话还可能被 gofer 再登记成一个 hook 会话，与 job 会话重复（未核实 gofer 侧的处理）。

建议：
- ACP 的 hooks 默认关闭或按事件显式开启（配置开关，例如 `hooks.hosts`）。不要只靠脚本自己判断 host 字段。
- 在 ACP 下定义 Stop 的语义：要么不等待（Prompt 先返回，Stop 的 block 结果并入下一个 Prompt），要么给出注入回合数的上限和等待上限，并写明 `stop_wait_sec` 在 ACP 下是否生效。
- 后台 Stop 在 ACP 下的行为单独写一条。
- 补 ACP 单测“配置等待型 Stop 时 Prompt 在 X 内返回”，并补 acpprobe 带 hooks 的场景。
- “gofer 不需改动”（`:81,328`）要在这一项定案后重新核实。

### HS-3 CORE_BLOCKING（SECURITY / MISSING_FUNCTION）：D6 的前提不成立；如果硬接上，gofer 默认会自动批准危险删除

证据：
- 危险删除、回收站、外部来源三个守卫只在有 `chatApprover` 时才提问，否则直接拒绝（`wiring/danger_guard.go:78`、`trash_guard.go:59`、`origin_guard.go:214`）。`chatApprover` 只从 `opts.Approver` 取（`runtime.go:652,657` 的 `chatApproverOf`）。ACP 的 Approver 是 `permissionHook`，不是 `chatApprover`。
- 目录外访问也只在 `chatApprover.askOutsideDir` 里问（`chat_approver.go:423`）；ACP 里由工具自己拒绝。
- 所以 S3 只给 `Question` 加 `Kind`/`Options`、S6.7 又写“ACP 审批策略不变”，ACP 仍然收不到这些问题。S6.6 的“因此可以在 ACP 客户端作答”没有实现路径。
- gofer 作为 ACP 客户端，默认 `permission_policy` 不设，即自动批准，且优先选 allow_once（`gofer/internal/config/model.go:3369`、`gofer/internal/runner/acp/runner.go:968-985`）。`acpprobe` 也自动允许。

场景：如果实施者为了 D6 给 ACP 装上能提问的守卫，gofer 默认配置下的 job 会自动答 yes：危险删除、回收站永久删除、外部来源注入防护全部放行。原来它们一律拒绝，这是安全边界被放宽。设计 `:317` 只说“由 ACP 客户端的人决定”，没有考虑自动作答的客户端。

建议：
- D6 默认不开放。若开放，需要同时满足：ACP 侧新增显式开关（进程参数或配置，默认关）；危险类问题在 RequestPermission 上用独立的 toolCall kind/标记，让 gofer 的 auto_allow 不能按普通 kind 放行；文档写明 gofer `approval: off` 下的后果。
- 写清 ACP 侧由谁提问、哪个组件持有 Asker：wiring 需要一个“非 chat 的守卫提问者”，或者 `permissionHook` 实现 `tools.Asker` 并被守卫识别。
- 把“开放”与“问题结构化”拆成两个决策。

### HS-4 CORE_BLOCKING（MISSING_FUNCTION）：S5 的前端接口不足以保持 chat 行为不变，“下一次输入”的信号定义错了

证据：
- Stop 等待是被“活动”事件打断的，也就是第一个按键，不是提交的整行：`processChatInputEvent` 在 `event.activity` 时 Interrupt 并 `AckActivity`（`chat/chat.go:917-923`）；整行提交时 Stop 早已结束。设计 `:187,290` 写成“由 `Submit` 触发”。
- 回合中第二次 Ctrl-C 是“退出会话”，不是“取消回合”。`turnEnd.exited` 决定了：插话计入 `steersDropped`，go 链静默结束，不做自动推进，返回 `errExitChat`（`chat_turn.go:479-498`）。接口只有 `Cancel()`，表达不了这个区别。
- 回合中键盘插话通过 `turnInput`（带键盘生成号 gen）调 `runner.Steer`；被拒时用 `putBackLine` 放回编辑行（`steering.go:62-110,200-272`）。`Submit(mode=steer)` 没有返回“接受/未接受”的同步结果，前端无法决定是否把文字留在编辑行。

场景：
- 人刚开始打字，Stop hook 恰好返回 block：现在第一个按键就打断了 Stop，block 不会开回合。改造后要等提交，期间 Stop 的回复会注入一个回合，人正在输入时屏幕上冒出 hook 回合。
- 回合中连按两次 Ctrl-C：核心只当作取消，go 链继续推进，或者把插话转成下一回合，没有退出。

建议：D3 的接口补上：
- `Session.Activity()`：人开始输入，打断 Stop 等待；或者把它并入 `Submit` 之前的一个独立入口。
- `Cancel(reason)`，区分 turn 和 exit。
- `Submit` 的 steer 模式同步返回 accepted。
- S5 测试加三条无终端单测：活动打断 Stop、exit 取消不推进、steer 未接受时返回给前端。
- 对应的 ptye2e（`chat_multi_hooks` 的 Interrupt、`chat_steer*`、`chat_interrupt`）作为反向验证目标。

### HS-5 CORE_CORRECTIVE：ACP 会话生命周期只覆盖 New/Load，漏了 resume、close、同连接重复 load，以及同一进程里的第二个连接

证据：
- `ResumeSession`（`session_list.go:195`）、`CloseSession`（`:274`）已经实现。同一连接内重复 load/resume 时保留会话内的 always 规则（`server.go:291-297`、`session_list.go:247-260`），是有意支持的行为。
- 现有测试在同一测试进程里开第二个连接，load 第一个连接未关闭的会话（`acpserver/usage_test.go:195-250`）。
- 设计 S4.4 规定“同进程其他槽的同会话记录视为冲突”，S6.2 规定冲突时报错（`:299`）。
- `HoldSessionLock` 在同一 Runner 内重复调用时返回 no-op（`gate.go:228-232`）：先关闭的那一方会把锁释放，另一方失去保护。

场景：
- Zed、gofer 在同一连接里对同一会话再次 load 或 resume，被当成“另一个宿主”拒绝。
- 上面的测试改造后失败，设计没有说明要改测试还是改行为。
- 客户端对 session/close 的调用不触发 `host.Close`，SessionEnd 不执行，登记槽和锁要到进程退出才释放。

建议：S6 补一张表，列出 new/load/resume/close、连接断开、进程被杀各自对应的 host 操作：
- 同连接再次 load/resume 复用已托管的会话，只重放历史；
- close 等价于 `host.Close`；
- 同进程的另一个连接按冲突处理还是复用，要明确并同步改测试。

同时把 `HoldSessionLock` 的“重复持有返回 no-op”改为拒绝或引用计数，写进 S4/S5。

### HS-6 CORE_CORRECTIVE：用户可见结果漏了几项破坏性变化，“gofer 不需改动”缺少依据

证据与场景：
- 用户从 gofer job 输出复制 `suga chat --resume <id>`（gofer 用 `SessionCapture` 抓的正是这一行，`gofer/internal/agent/registry.go:306-309`）。在对应的 suga-acp 会话还开着时（session job 等待输入期间进程一直在），这条命令会被 `status.session.live_elsewhere` 拒绝。加 `--takeover` 时，ACP 托管会话是否注册 takeover 处理、ACP 客户端如何得知会话已被接管，设计都没写（S6.2 只说 ACP 不发起 takeover）。
- `suga data gc` 的维护窗口在任何登记记录存在时都拒绝（`cli/gc_maintenance.go:120-133`）。ACP 会话登记并持锁之后，只要 gofer 有 suga-acp 会话开着，维护就跑不了；原来只在回合进行中才会被挡。
- gofer 用 ACP `session/load` 续接一个用户正在 chat 里打开的会话，原来可以交错进行，改造后被拒。gofer 怎么归类这个错误（`job/error_kind.go`）没有核实。
- Q3 只讨论了 `suga run`。

建议：把这几项写进“用户可见结果”和 CHANGELOG 的“变更”。为 ACP 托管会话定义 takeover 语义：建议空闲时接受，结束托管会话，并以 thought 或错误告知客户端。补一个经 gofer 主机 job 跑的端到端核对：suga-acp session job 加 `suga send` 加 `chat --resume` 的拒绝文案。

### HS-7 CORE_CORRECTIVE：多槽方案漏了几处按 pid 命名的写入，以及槽的身份

证据：
- `persistRecord` 和 `writeRecord` 的临时文件都是 `<pid>.json.tmp`（`process.go:445,469`）。两个槽同时 `SetBusy` 时，会写同一个临时文件，再分别 rename 到各自的目标：槽 1 的 `<pid>.1.json` 可能拿到槽 0 的内容（SessionID 错），另一次 rename 报 ENOENT。
- `Record`（`process.go:22-42`）没有槽号。S4.4 要求“同 pid 且同槽”排除，但扫描方只有记录内容。只能从 socket 文件名反推，设计没有写。
- 回退 socket 路径 `<hash>-<pid>.sock`（`:325-326`）在槽 n 下怎么命名，没有写。
- “分配第一个空闲槽号”需要进程内互斥；“空闲”的判定（文件不存在，或文件里的 ProcStart 与本进程不同）也没写。现有 Start 遇到同 pid 同 ProcStart 的记录直接报错（`:398-401`）。
- `Kind: "chat"` 写死（`:411`），ACP 会话在 `suga ps` 里也会显示成 chat。

建议：S4 补上：
- 临时文件按槽命名（`<pid>.<n>.json.tmp`）；
- Record 加 `slot` 字段（老版本忽略未知字段，兼容），信任校验按 (pid, slot) 推出首选路径和回退路径 `<hash>-<pid>.<n>.sock`；
- 槽分配持有进程级 mutex，并写明“空闲”的定义；
- Kind 按宿主填写。

测试加“两槽并发 SetBusy 后各自记录正确”。

### HS-8 CORE_CORRECTIVE：“按 ctx 的会话 id 识别自己”没有考虑子 agent 和 worker 的回合

证据：`currentSessionID` 取 `personal.CurrentTurn(ctx)`（`wiring/session_message.go:59-64`）。在子 agent 或 worker 的回合里，这是子会话的 id，不是托管会话的 id。现在 `senderOf` 和“禁止发给自己”按 pid 判断，子会话自然归到本进程的 chat 会话。

场景：改成按会话判断之后，子会话查不到对应的槽：
- `senderOf` 返回空，消息来源标成子会话 id，`FromName` 为空；
- “禁止发给自己”不再拦截子 agent 给父 chat 会话发消息，会形成自环，只剩 hops 兜底。

（session_message 工具对子 agent 是否可用未核实；如果不可用，这条降为文档补充。）

建议：S4.4 写明从 ctx 找托管会话的规则（子会话取根会话或父会话，`personal` 是否已有根会话 id 要核实），并加单测。

### HS-9 CORE_CORRECTIVE：undo/rewind 改走 `chatAsker` 会改变终端表现

证据：
- `chatAsker.Ask` 会对所有问题：发桌面通知 `approval.notify.waiting`（`chat/ask.go:55`）；用 `ApprovalPrompt` 把提示涂成黄色（`render.go:755-757`）；`ApprovalDiff(q.Tool)`、`ApprovalDetails` 会调 `stopThinking`；还会挂起和恢复状态行。
- 现在的 undo/rewind 确认是不着色、不通知的 `source.Ask(ctx, "", text)`（`chat_undo.go:192`、`chat_rewind.go:103`、`chat_undo_worker.go:109`）。
- 设计 S3（`:267`）说“终端零变化”，但没有给这一类问题留例外。

场景：开了 `chat.notify` 的用户每次 `:undo` 都会收到一条“等待审批”的桌面通知；确认行的颜色也变了。字节级输出变化，ptye2e 的屏幕比对可能看不出来。

建议：`chatAsker` 按 `KindUndoConfirm` 走原来的纯文本路径，不通知、不着色。补 notify 单测，以及 undo 确认的字节级断言。

### HS-10 CORE_CORRECTIVE：`Option` 只有一个 `Deny` 布尔值，不够映射 ACP 和按调用变化的问题

证据：
- ACP 选项有四种 kind：allow_once、allow_always、reject_once、reject_always（`acpserver/policy.go:281-333`）。gofer 按 kind 记住 allow_always，并优先选 allow_once（`gofer/internal/runner/acp/runner.go:968-985`）。只有一个 Deny 位，分不出 `y` 和 `a`、`n` 和 `d`。
- 同一类问题的可选回答会随调用变化：
  - 不安全的 shell 命令不提供 “a”（`chatui/approval.go:66-75` 的 `allowAlways=false`），但解析仍然认 “a”，`askAndApply` 再把它判为拒绝（`chat_approver_ask.go:82-85`）；
  - `usePolicy=false` 时 “d” 只是普通拒绝（`:65-77`）；
  - 只读会话的目录外访问问题只提示 r，但 `outsideAnswer` 仍然接受 w（`chat_approver.go:458-486`）；
  - 规则落盘追问没有拒绝项，回车就是“只存会话”（`chatui/approval.go:46-55`），所以设计里“Deny=无人作答时的默认”这个语义不成立。
- ACP 的取消结果在 worker 路径上应该映射为 `tools.ErrAskCancelled`（拒绝本次调用），在主链上应该映射为 ctx 取消（中止回合）。设计没写。

建议：
- `Option` 改为 `{Reply, Label, Effect(allow_once|allow_always|reject_once|reject_always|choice), Default bool}`；
- 由构造问题的地方按本次调用的变体生成 Options，S3 测试逐个变体断言；
- 写明 ACP 的 cancelled 结果映射到 `tools.ErrAskCancelled`。

### HS-11 CORE_CORRECTIVE：ACP 下的投递语义没有定义清楚（ack、hops、held）

证据：
- chat 的 ack 用 `queued := s.busy || len(s.deliveries) > 0` 计算（`chat_input_delivery.go:70`）。空闲时是 false，表示“立即开回合”。`Send` 和 `handle` 在 `!Queued && !Steered` 时不等第二段回执（`process.go:566-570` 及 `Send` 末段）。ACP 空闲时不会开回合，照抄这段逻辑会让 `suga send --wait` 直接返回，像已经处理过一样。
- 设计把 ACP 的 Prompt 当作 `Submit`（`:300`），于是它也成了“人的下一次输入”：会释放因 hops 超限而 held 的消息（`:187`）。但 gofer 的 Prompt 可能是自动产生的（mail 的 `job say`，`gofer/internal/mail/deliverer.go:28-31`）。
- 投递并入 Prompt 回合后，这个回合的 hops 取多少，设计没写。chat 里人开的回合 hops 为 0。

场景：
- `suga send --wait` 发到空闲的 ACP 会话，立即返回成功，但消息还在排队，会话关闭时被丢弃。
- 两个 gofer 会话互发 session_message，到达上限后被 held；gofer 的自动 Prompt 又把它们放出来，hops 防环失效。

建议：
- ACP 空闲投递的 ack 一律 `Queued=true`（状态 queued）；
- 并入回合的 hops 取所并入投递的最大值；
- ACP 的 Prompt 不算“人的输入”，不释放 held；或者给出等价的显式机制；
- 写明并入的顺序（Prompt 在前还是投递在前）和图片上限。

S6 的测试逐条覆盖。

### HS-12 CORE_CORRECTIVE：没有说明 PreToolUse 在 ACP 下是否生效

证据：chat 通过 `SetCallRewriter(newToolGate(...))` 在 runtime 上安装 PreToolUse 网关（`chat/chat.go:248-253`），它的失败会 fail closed（`docs/usage/gofer-personal-agent.md:268`）。设计的用户可见结果和 S6.5 只列了五个事件（`:46,302`），没有 PreToolUse；ACP 每回合新开的 runtime 也没有安装网关的地方。

场景：用户用 PreToolUse 做安全拦截。ACP 下 Stop、SessionStart 等 hook 都执行了，唯独拦截没有生效，容易被误以为“hooks 已在 ACP 生效”。

建议：明确 ACP 是否启用 PreToolUse。启用时写明每回合 runtime 的安装点；不启用时在文档和 CHANGELOG 里写清楚。

### HS-13 CORE_CORRECTIVE：退出序列与锁的切分写得不准，有引入竞态的风险

证据：
- 实际的退出顺序由 defer 的后进先出决定（`chat/chat.go:318-622`）：`render.endThinking` → 警告、Stop 的 Interrupt、SessionEnd（`:565-605`）→ `Asker.Bind(nil)`（`:504`）→ `idle.Close`（`:501`）→ `title.Restore`（`:496`）→ `inputSource.Close`（`:416`）→ `releaseClaim`（`:333`）→ processServer.Close 与释放锁（`:321-328`）→ 退出汇总 `stats.print`（`:318`）。设计 `:293` 的列表漏了中间穿插的前端步骤，以及最后的汇总。
- `enqueueDelivery` 在同一把锁内检查 `closed`、计算 `busy`、入队（`chat_input_delivery.go:30-77`）。设计只说 deliveries 等字段迁入 Inbox、“有自己的锁”，没说 `busy`、`closed` 归谁。
- 接管回调在 socket goroutine 上执行，先检查 `isBusy` 再 `cancelRun`（`session_claim.go:143-150`）。设计 S5.6 说“核心收到 takeover 时结束托管会话（关闭登记、释放锁）”，如果直接在回调里执行 Close，会和前端主循环的 Submit、Close 并发。

建议：
- 写明 Inbox 持有 `busy` 与 `closed`，ack 计算和入队在 Inbox 的同一把锁内完成；
- `Session.Close` 由会话所有者的 goroutine 执行，takeover 只取消 ctx 并发 Notice；
- 退出序列用“核心步骤 + 前端钩子点”的形式列全，包括 Asker 解绑、终端标题恢复、退出汇总的位置。

### HS-14 SUGGESTION：S7 的 run 接入范围过大，可能改变 run 的行为

证据：
- run 的打开逻辑和 chat 有差异：标题用 prompt（`cli/run.go:652,673,679`），chat 用 "New chat"；`existed` 返回值供 `--clear-ctx` 使用（`:645-686`）；run 不打标。
- `host.Turn` 若沿用 chat 的“第一条消息设置会话标题”（`chat_turn.go:282-287`），会改写 run 会话的标题。
- run 回合之后的处理（`nudgeAfterTurn`、`verifyAfterTurn`、输出契约、`finishBackgroundTasks`，`run.go:530-560`）都是 run 自己的。

建议：S7 只把 `openRequestedSession` 换成参数化的 `host.Open`（标题、origin、是否打标、返回 existed），回合仍调 `runner.Run`。如果确实要用 `host.Turn`，列出具体走哪几步，并加“标题和 origin 不变”的断言。

### HS-15 SUGGESTION：S2 的小处事实

- `ApprovalPromptWithTranslator` 已经在 `pkg/chatui/approval.go:66`，S2.2 的“移到 chatui”应改为“改用 chatui 的现有函数”。
- `ErrAskCancelled` 的文本会从“确认被取消”改成 "ask cancelled"（`:225`）。它可能出现在 trace 或工具结果里，建议保留原文，或者先核实没有可见出口。

### HS-16 SUGGESTION：测试、反向验证与可观察性

- 反向验证（`:344`）补上 HS-1、HS-2、HS-4、HS-7、HS-11 对应的项：ACP 持锁后 Prompt 能及时开始；ACP 的 Stop 有界；活动打断 Stop；两槽并发写记录；空闲 ACP 投递的 ack 为 queued。
- S6 的 acpprobe 加“配置 hooks 后跑一轮”和“`suga send --wait` 到空闲 ACP 会话”。补一个经 gofer 主机 job 的端到端验收，覆盖 suga-acp job 被投递、被 `chat --resume` 拒绝的文案。
- 设计 `:186` 说“已到的人输入优先”，与代码不符：第一段 select 在键盘、任务唤醒、投递之间是随机挑选的（`chat.go:831-863`），只有 Stop 结果被排在后面。迁移时不要把它写成严格优先级，除非有意改变行为。
- 回滚：S6 单独 revert 后，ACP 会话不再登记，但已经写入的 `<pid>.<n>.json` 和锁文件的清理路径应在回滚一节写明。

## 结论

BLOCKED。

- 阻断项 4 个：HS-1（ACP 锁与每回合 runtime 冲突）、HS-2（ACP 下 Stop hook 挂起、不收敛，破坏 gofer 现有配置）、HS-3（D6 前提不成立；硬接上后 gofer 会自动批准危险操作）、HS-4（前端接口缺少活动信号和退出语义，终端行为会变）。
- 修正项 9 个：HS-5 到 HS-13。
- 修订后需要第 2 轮闭合确认。

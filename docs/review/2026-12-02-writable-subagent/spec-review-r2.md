# 第 2 轮评审：spec 轴（对抗性）

- 评审对象：`docs/design/2026-12-02-writable-subagent-design.md` Draft 0.4（提交 `2649a46a`）
- 轴：spec（设计能否在现有代码上按写的实现；状态转换、竞态、失败模式、可信边界、验证有效性）
- 方法：逐条对照第 1 轮发现（`spec-review.md` SF1–SF15）与 0.4 的处理表，按 `2649a46a` 的代码阅读核实（含 gofer `internal/runner/acp/runner.go`、`internal/config/model.go`）；未运行测试。用户已定的决定（后台/并行、隔离由主 agent 安排、run 禁用、默认开启、Ask 经主会话由人回答、允许 shell、沿用 `agents.*`）不作为问题提出。CORE_BLOCKING 只用于“按所写无法实现或不安全”；设计已点名、只需实现工作的不算。
- 结论：**PASS**（0 项 CORE_BLOCKING；8 项 CORE_CORRECTIVE 需在批准前或实施计划中落定；7 项 NON_CORE）

## 第 1 轮发现的处理状态

| ID | 状态 | 说明 |
|---|---|---|
| SF1 | PARTIAL | chat 侧三条建议都已写入 D3.2，`originGuard.Decide` 在 `ReadOnly/AgentState` 早退（`origin_guard.go:107-110`）之前按名字+`type`/`action` 特判即可实现；`LatestTypedRequest` 已存在（`chat_go_chain.go:332`、`nudge_go_test.go:136`）。缺口：worker 自己读到的外部内容记到哪个 `ExternalOrigin` 实例没写（现状每个子 agent 新建一份，`subagent.go:208`），以及 ACP 下外部来源集合是每个 prompt 一份（`runtime.go:634`），“继承父会话集合”在 ACP 里只覆盖派活那个 prompt。见 SR2-5、SR2-14 |
| SF2 | PARTIAL | `chat_approver.go`、`danger_guard.go` 的锁分层写清了，但 `originGuard.confirm` 也在 `a.mu` 内问人（`origin_guard.go:201-215`），D4.1 与架构一节都没列，worker 的外部来源问题会再次冻结主会话。“再检查一遍”的语义未定义。见 SR2-1、SR2-2 |
| SF3 | PARTIAL | 数据模型改为“子会话回合 = worker 检查点”，可行：`scopeIDs` 本来从 ctx 取，子会话 `Cwd` 来自 `r.cfg.Workspace`（`runner_sessions.go:152`），worker 用 `cwd` 作 Workspace 即可。缺口：`:rw` 附加目录的根目录信任读的是子会话自己的 meta（`undo.go:290-296`），子会话没有这份 meta；“运行中”的判定没有现成来源（子 Runner 不持主 Runner 的 gate，`undo_runner.go:41-47`，`assemble` 不设 `LockRoot`）。见 SR2-9 |
| SF4 | PARTIAL | 空闲借读、回答后重开读取、Ctrl-C 只拒绝本次、撤下问题都已写入。缺口：问题跨回合边界（回合在 worker 问题显示时结束、或空闲问题显示时被唤醒开回合）未定义；“取消当前读取、保存光标”在 `lineedit` 没有对应 API。见 SR2-3、SR2-4 |
| SF5 | PARTIAL | 会话级审批对象、先宣告再请求、id 前缀、读当前 mode、prompt 间挂起都已写入；`state.always` 本来就是会话级（`server.go:302`），方向可行，任务管理器也是进程级（`acp.go:44-52`），worker 能跨 prompt 存活。缺口：除 hook 外，worker 审批链的其他层（外部来源、裁决、危险命令、`ACPPolicy`、`LookupTool`）仍属于派活那个 prompt 的运行时，运行时在 `server.go:378` 关闭；标题加来源会破坏 gofer 按标题匹配工具名的策略。见 SR2-5、SR2-6、SR2-7 |
| SF6 | CLOSED | D3.3 明确审批收到按调用方工作区解析的绝对路径，覆盖 `targetFor`、`fullPath`、删除规划、`OutsideOf`、ACP 位置与 diff；子会话 Workspace 用 `cwd`。危险删除的“工作区外”按 shell 工具自己的 workspace 判断（`native/danger.go:49-64`），worker 的 shell 以 `cwd` 为准时只会更严 |
| SF7 | CLOSED | 问题对象自带来源与 diff，chat 不再按工具名取 `Renderer.pending`（`diff.go:141-143`） |
| SF8 | PARTIAL | 账本的规则写清了，但检查、写入、记账三步的原子性没写，两个 worker 同时通过检查的并发覆盖仍在；账本放在哪一层、“读过”从哪来未定。见 SR2-8 |
| SF9 | CLOSED | `Deliver` 在登记时可用、回合前缓冲、`ReturnedSteers` 写进结果、返回值区分已排队。缓冲并入收件箱的交接点见 SR2-11（NON_CORE） |
| SF10 | CLOSED | 人回答的拒绝保留 `ErrDenied`，沿用 `DenialLimit = 3`（`denial.go:16`）。如何区分“人拒绝”与“规则拒绝”见 SR2-12（NON_CORE） |
| SF11 | CLOSED | 任何结束路径写改动清单、kill 发不唤醒通知、等待审批暂停计时。暂停计时的实现点见 SR2-10（NON_CORE）；与 ACP 挂起组合出的无界等待见 SR2-7 |
| SF12 | PARTIAL | W1–W12 与 ACP 不自动允许的客户端已补，反向验证覆盖面明显扩大。仍缺：SR2-1（外部来源问题不持锁）、SR2-2（排队中的过期问题）、SR2-3（跨回合边界）、SR2-5（prompt 结束后 worker 的审批链）、SR2-6（gofer 标题匹配）、SR2-8（并发写同一文件）的用例 |
| SF13 | PARTIAL | F2、F8–F10、F12 已修正，F13–F15、F17、F18 与代码一致；F16 的“`h.calls` 只增不减”不对（`AfterTool` 会删，`policy.go:364`），只有从不经 `AfterTool` 的调用才会留下。见 SR2-13 |
| SF14 | CLOSED | D4.1 写明 FIFO；“等待审批”由审批链设置任务标签 |
| SF15 | CLOSED | D3.3 写明目录外授权加到主会话（与 `chat_approver.go:510` 行为一致）；D2 写明 ACP 单 prompt 要在同一 prompt 内 `task wait` |

## 新发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| SR2-1 | CORE_CORRECTIVE | `originGuard.confirm` 在 `chatApprover.mu` 内问人，D4.1 漏列；worker 的外部来源问题挂起时主会话再次整体卡住（SF2 复发） |
| SR2-2 | CORE_CORRECTIVE | “放锁问人→重新拿锁→再检查”没有定义：排队中的问题在显示前不重判，回答后规则已变时谁优先、always 对重复排队的调用、持久化追问的插队都未定 |
| SR2-3 | CORE_CORRECTIVE | 问题跨回合边界的状态转换未定义：worker 问题借用插话读取时主回合结束，`Ask` 的 defer 仍会重开插话读取；空闲问题显示时任务通知唤醒新回合；“谁来服务队列”在回合中与空闲时不是同一个协程 |
| SR2-4 | NON_CORE | `lineedit` 没有“取消读取”和保存光标的 API；现有借读机制（`TakeLine`/`SetPendingLine`）够用，设计应改写或点名新 API |
| SR2-5 | CORE_CORRECTIVE | ACP 下 worker 审批链除 hook 外都属于派活 prompt 的运行时，prompt 结束即关闭；外部来源集合每个 prompt 一份 |
| SR2-6 | CORE_CORRECTIVE（安全，跨项目） | ACP 标题加 `[worker: …]` 前缀后，gofer 按标题做的 `ask_tools`/`auto_allow_tools` 名字匹配失效，运营者显式要求必问的工具在 kind 被放行时会被自动放行 |
| SR2-7 | CORE_CORRECTIVE | 等待审批暂停计时 + ACP prompt 间挂起 Ask = 无上限等待：IDE 客户端里没有人看得到，worker 一直占着名额；待确认事项 ②④ 没把这个组合交给用户 |
| SR2-8 | CORE_CORRECTIVE | 写入账本的检查—写入—记账不原子，并发覆盖仍会静默发生；挂载层、读记录来源、撤销后的账本更新未定 |
| SR2-9 | CORE_CORRECTIVE | worker 检查点：`:rw` 目录里的写入在子会话下判为不可恢复，与 D6 自述的安全边界矛盾；“运行中”没有数据来源，全局配额淘汰会淘汰运行中 worker 的检查点 |
| SR2-10 | NON_CORE | 暂停计时需要可暂停的时钟：`RunChild` 的硬截止是 `context.WithTimeout`，Runner 的软截止用 `Config.Now` |
| SR2-11 | NON_CORE | `Deliver` 缓冲并入收件箱的交接点有窗口 |
| SR2-12 | NON_CORE | “人拒绝/规则拒绝”的分类没有信号来源；Ctrl-C 的 `errAskCancelled` 需映射为拒绝 |
| SR2-13 | NON_CORE | F16 事实不准确 |
| SR2-14 | NON_CORE | worker 的只读白名单取 explore 还是 research 未定；若含 `web_fetch`，worker 读到的外部内容必须记进共享的 `ExternalOrigin` 实例 |
| SR2-15 | NON_CORE | ACP 下 kill 一个权限请求在途的 worker：`tool_call` 如何关闭、迟到的回答如何处理未写 |

## 详细发现

### SR2-1 CORE_CORRECTIVE：外部来源确认仍在审批器锁内问人

失败场景：chat，主会话读过一个网页，派出后台 worker；worker 的 `shell_exec` 参数逐字带了网页里的命令，`originGuard` 命中后走 `confirm` 问人，人暂时不在。主 agent 的下一个工具调用（哪怕是 `file_read`）进入 `chatApprover.Decide`，在 `a.mu.Lock()`（`chat_approver.go:142`）上阻塞，主会话整体停住——与第 1 轮 SF2 的失败相同，只是换了一个问人的入口。

证据：
- `internal/wiring/origin_guard.go:201-215`：`a.mu.Lock(); defer a.mu.Unlock()` 之后 `a.asker.Ask`。
- 设计 D4.1 只写 `chatApprover.mu` 与 `danger_guard`；架构一节对 `origin_guard.go` 只写“`Find` 接受会话链、派活内容过检查”。
- 其他直接调 `asker.Ask` 的入口：`askOutsideDir`（`chat_approver.go:492-525`，不持锁）、持久化追问（`chat_approver.go:245`）、`newChatMemoryConfirmer`（`memory_runtime.go:212`）。

建议：D4.1 改为“所有经 `asker` 的提问都不持任何审批器锁”，逐个列出 `chat_approver.Decide`、`dangerGuard.confirm`、`originGuard.confirm`、持久化追问；问题队列实现为 `tools.Asker` 本身，所有提问入口自然经过它。W3 增加“worker 的外部来源问题挂起时主回合只读调用照常完成”，反向验证恢复 `confirm` 持锁。

### SR2-2 CORE_CORRECTIVE：“放锁问人、重新拿锁、再检查”语义未定义

失败场景：
1. 三个后台 worker 先后要写 `internal/a/*.go`，三个问题按 FIFO 排队。人对第一个回答“总是允许”，会话规则写入；后两个问题已在锁外排队，设计没说显示前要重判，人被再问两遍——还可能对第二个回答“拒绝”，与刚写的 always 冲突。
2. worker A 的问题排队期间，人对主回合的问题回答“总是拒绝 `internal/**`”。A 的问题随后显示，人回答“允许”；重新拿锁后“再检查一遍”命中刚写的 deny——放行还是拒绝？设计没说。
3. `PersistAsk` 打开时，回答 always 后还要追问一次“存到哪”（`chat_approver.go:244-257`）。在锁外实现后，这个追问会排到别的 worker 问题之后，或被别的问题插在中间，而追问没有 `[worker: …]` 前缀，人不知道它属于哪个回答。

证据：现有代码判定只在 `a.mu` 内短暂持有（`chat_approver.go:141-144`），问人才长时间持锁（`:196-203`）；把锁拿掉后，“判定—提问—写规则”之间的窗口就是这里列的三种情形。

建议：D4.1 写明：(a) 问题出队、显示前在锁内重判，已被规则决定的直接按规则返回，不再显示；(b) 回答后在锁内重判，deny（规则或会话规则）优先于这次的 allow；(c) 持久化追问和原问题作为一个原子单元出队，带同一来源前缀。补单测：同 scope 两个排队问题，第一个回答 always 后第二个不显示。

### SR2-3 CORE_CORRECTIVE：问题跨回合边界的状态转换未定义

失败场景：
1. 主回合运行中（steering 开），后台 worker 提问，`chatInputSource.Ask` 借用插话读取（`ask.go:131-147`）。人还没回答，主回合结束；主循环转入空闲并 `Request` 提示符读取（`chat.go:784-795`）。随后人回答，`Ask` 的 defer 因 `prevMode == modeSteer && ctx.Err() == nil`（worker 的 ctx 没被取消）重新 `request(steerPrompt, modeSteer, …)`（`ask.go:115-123`）——空闲状态下出现一个插话读取，与主循环的提示符读取并存；`endAsk` 还按 `s.steering` 决定 raw/cooked（`ask.go:259-264`）。
2. 空闲时 worker 问题正显示，另一个后台 worker 结束，`tasks.wake_on_exit` 要唤醒主会话开新回合。若主循环正同步服务这个问题，唤醒被推迟到回答之后（可接受，但要写明）；若不是同步服务，新回合会在问题显示时开始，steering 读取与问题争用同一个读取。
3. D4.2 说“回合中由插话读取来服务”，D4.3 说“空闲时由主循环取出问题”。回合中真正调用 `Ask` 的是 worker 自己的协程，空闲时是主循环；同一个问题在边界上从哪一方移交给哪一方，没有定义。

建议：D4 增加一张状态表：问题显示中 × {回合结束、回合开始（输入/唤醒/投递）、worker 被 kill、chat 退出}，写明每种转换后读取的模式、raw 状态、是否重开读取，以及谁负责重开。最简单的是规定：问题的显示与回答只由主循环所在的一个“提问服务”协程执行，回合中它借插话读取，回合结束/开始的转换先等当前问题结束或把它挪到下一种读取上。补 ptye2e：worker 问题显示时主回合结束，回答后键盘仍可输入并能提交下一条消息。

### SR2-4 NON_CORE：空闲抢占的 `lineedit` 能力

D4.3 写“主循环取消当前的输入读取，保存半行和光标”。`pkg/chatui/lineedit` 没有取消阻塞中 `ReadLine` 的 API；`TakeLine`（`take.go:13-31`）只取出行内容、光标回到行尾；放回用 `SetPendingLine`（`take.go:34-40`），光标也在行尾。现有 `settlePendingRead`（`ask.go:182-225`）走的是“借用正在进行的读取”，不需要取消。建议 D4.3 改写为借读方式（光标回到行尾），或把“取消读取并保存光标”列为 `lineedit` 的新增工作。

### SR2-5 CORE_CORRECTIVE：ACP 下 worker 审批链的其余层随 prompt 关闭

失败场景：prompt 1 派出后台 worker，prompt 1 结束，`runtime.close()`（`server.go:378`）。D5 让 hook 变成会话级，但 worker 的审批链是 `NewApproval(guardExternalOrigin(guardDangerous(hook), …, origin, …, judge))`，其中：
- `origin` 是 `wiring.Open` 每次新建的（`runtime.go:634`），ACP 每个 prompt 一份。prompt 2 里主 agent 读到的外部内容只在 prompt 2 的实例里；worker 拿着 prompt 1 的实例。D3.2 的“继承父会话的外部来源集合”在 ACP 下等于“继承派活那个 prompt 读到的”。
- `judge` 用 prompt 1 运行时的 provider 与预算；`hook.policy = runtime.ACPPolicy`、`hook.lookup = runtime.LookupTool`（`server.go:313-316`）都指向已关闭的运行时。

设计没写哪些层在 ACP 下是会话级、哪些沿用派活时的实例，以及运行时关闭后它们是否仍可用。

建议：D5 写明 worker 在 ACP 下的审批链组成：会话级对象持有 mode、always、连接、规则（`ACPPolicy` 快照或会话级来源）；外部来源集合提升为 ACP 会话级（或写明“prompt 本地”并说明 `task send` 已在发送时检查所以残余风险有限）；裁决模型与危险命令判断不依赖已关闭的运行时资源。补 ACP 用例：prompt 1 派 worker、prompt 1 结束后 worker 的写调用仍按当前 mode 和规则判定，且不访问已关闭的资源（`-race` 下跑）。

### SR2-6 CORE_CORRECTIVE（安全，跨项目）：标题前缀破坏 gofer 的工具名策略

失败场景：gofer job 审批模式 ask，运营者配置 `auto_allow_kinds: [read, execute]` 并在 `ask_tools` 里列了 `shell_exec`，意思是“执行类一般放行，但 `shell_exec` 必须问我”。主 agent 自己的 `shell_exec` 标题是 `shell_exec`，命中 `ask_tools`，被交给人。worker 的 `shell_exec` 按 D3.4 标题带来源，比如 `[worker: fix] shell_exec`，`approvalToolMatches` 按名字精确比较（忽略大小写和 `mcp__` 前缀）不再命中，落到 `AutoAllow(kind)` 被自动放行。worker 的权限超过了主会话，违反核心目标。反方向（`auto_allow_tools` 列了某工具）只会多问，不危险。

证据：
- gofer `internal/runner/acp/runner.go:974-992`：`toolAutoAllowed` 先于 kind 判定；`:998` `h.policy.AsksTool(raw)`；`:1408-1413` `toolCallTitle` 直接返回 `tc.Title`，标题就是 gofer 认的工具名。
- gofer `internal/config/model.go:2965-2980`：`AsksTool`/`approvalToolMatches` 按名字比较。
- suga `internal/acpserver/policy.go:483-492`：`callTitle` 现在就是工具名（`agent` 例外），gofer 依赖这一点。
- 默认配置下 edit/execute 在 `DefaultApprovalAskKinds`（`model.go:2873-2877`），所以默认安全；只有运营者放行了 kind 又用 `ask_tools` 收紧时出问题。

建议：worker 调用的 `title` 保持工具名不变，来源放进 `content`（一段文字）或 `_meta`；若坚持改标题，需先在 gofer 侧把“去掉来源前缀再匹配”作为跨项目契约落地，并在 ST4/F13 写明。补 ACP 用例断言 worker 的 `tool_call.title == call.Name`。另外 D5 说“没有 prompt 在跑时 Ask 挂起”，但同一时段 worker 规则放行的调用仍要发 `tool_call`/`completed` 通知——这同样是 prompt 之外的 `session/update`，与挂起 Ask 的理由矛盾，需写明是否也挂起或丢弃。

### SR2-7 CORE_CORRECTIVE：暂停计时与 prompt 间挂起组合出无界等待

失败场景：IDE 类 ACP 客户端，prompt 1 派后台 worker 后结束，模型没有 `task wait`。worker 遇到 Ask，按 D5 挂起到下一个 prompt；按 D8 计时暂停。人不再发 prompt（或客户端不知道有东西在等），worker 永远不结束、不超时，一直占着 `tasks.max_running` 名额，ACP 连接不关就不释放；客户端上看不到任何提示。chat 下人离开同理，但至少终端上有“N 个审批等待中”。

待确认事项 ② 和 ④ 分别列出“一直等、暂停计时”和“prompt 间挂起”，但没有把两者组合的后果交给用户。

建议：二选一写进设计并交用户确认：(a) 挂起的 Ask 设上限（例如 `agents.timeout` 计入挂起时间，或挂起超过固定时长按拒绝处理并写进改动清单）；(b) 保持无上限，但安全/运维一节写明“ACP 下 worker 可能无限挂起，只能靠 `task kill` 或断开连接释放”。

### SR2-8 CORE_CORRECTIVE：写入账本不原子，挂载层未定

失败场景：worker A 和 B 都读过 `x.go`（最后写入者是主会话）。A、B 几乎同时 `file_write x.go`：两者都查账本——最后写入者不是自己，但“在那之后读过”成立——都通过；A 写入并记账，B 随后写入覆盖 A，B 的检查发生在 A 记账之前，A 的改动被静默覆盖。第 1 轮 SF8 指出的“检查与写入之间没有锁”在账本上原样复现。

其他未定点：
- 挂载层：账本在 `internal/wiring/write_ledger.go`，文件工具在 `pkg/agentcore/tools/native`（分层不允许反向依赖）。要么像 FileGuard/快照器一样经 `native` 的接口注入，要么在 wiring 包一层工具注册表（写前查、写后记、`file_read` 后记读）。两种都可以，但“读过”需要按写入者（会话 id）记录，`file_read` 的分段读算不算读过也要定。
- `:undo w<N>` 恢复文件后，账本里最后写入者与 `SHA256After` 已失效，主会话再写这个文件会被误拒或误放。
- `SHA256After` 记下后用来做什么没写（检测账本外的修改？）。

建议：D7 写明“同一绝对路径的检查—写入—记账在一把按路径的锁内完成”；写明挂载层（推荐 wiring 的注册表包装，`native` 不变）；写明撤销与 `file_remove` 更新账本；`SHA256After` 用于“写前磁盘哈希与账本不符时视为外部修改，要求先读”。W5 增加并发用例：两个 worker 读过同一文件后同时写，恰好一方被拒。

### SR2-9 CORE_CORRECTIVE：worker 检查点的根目录信任与“运行中”判定

失败场景：
1. worker 写主会话的 `:rw` 附加目录 `/data/x`（D10 允许）。快照 `Root` 是该目录；撤销时 `snapshotRootStatus` 只信任“会话 cwd”或“这个会话 meta 里的可写附加目录”（`undo.go:279-296`，`session.Meta[adddir.MetaKey]`）。传入的是**子会话**，子会话 meta 里没有附加目录，判为不可信，`:undo w<N>` 跳过这些文件并提示“会话目录已变更”。D6“安全边界”一节说撤销范围包括 `:rw` 附加目录，与实际行为矛盾。
2. “运行中的 worker 不可撤销、不参与淘汰”：`UndoCore.withSession` 拿的是主 Runner 上按会话 id 的 gate（`undo_runner.go:41-47`）和 `LockRoot` 文件锁；子 Runner 是另一个实例，`assemble` 没设 `LockRoot`（`subagent.go:224-256`），所以对子会话 id 拿锁总是成功，现有加锁不能挡住运行中的 worker。快照淘汰按会话内 `KeepTurns`（子会话通常只有一个回合，不会被淘汰）之外，还有全局配额路径 `collectEligibleCheckpoints`（`snapshot_retention.go:589-610`），`eligible` 只看记录完整且状态 open（`:530`），运行中 worker 的检查点写过一次后就符合条件。
3. `w<N>` 编号：按时间排序合并后，早期检查点被淘汰时编号是否平移没写，人看到的 `w3` 前后可能指向不同检查点。

建议：(1) worker 子会话 meta 写入派活时主会话可写附加目录的快照（或撤销时按 `parent_session_id` 读父会话的附加目录），并写进安全一节；(2) 写明“运行中”的数据来源（任务管理器里该子会话 id 的任务状态，或子会话 meta 的 running 标记由 `RunChild` 开始/结束时设置），撤销与两条淘汰路径（会话内、全局配额）都查它；(3) `w<N>` 用稳定编号（例如按子会话创建顺序分配并持久化，或直接显示子会话短 id）。

### SR2-10 NON_CORE：暂停计时的实现点

`RunChild` 的硬截止是 `context.WithTimeout(runCtx, req.Timeout+childHardGrace)`（`personal/subagent.go:101-105`），不能暂停；Runner 的软截止是 `limits.now().Add(RunTimeout)`（`runner.go:865-868`），时钟来自 `Config.Now`（`runner.go:134-135`）。建议 D8 写明用同一个可暂停的时钟驱动两者：`Config.Now` 传入可暂停时钟，硬截止改为由该时钟驱动的自定义取消，审批包装在提问开始/结束时暂停/恢复。

### SR2-11 NON_CORE：`Deliver` 缓冲的交接窗口

D9 说回合开始前先缓冲、“开回合时并入收件箱”。收件箱在 `Runner.Run` 内部打开（`runner.go:764` 附近的 `openSteerInbox`）。若外部先排空缓冲、再在收件箱打开后调用 `Steer`，排空与打开之间到达的消息会落进已排空的缓冲或被 `Steer` 拒绝。建议 `RunRequest` 增加初始消息字段，由 `Run` 在打开收件箱的同一把锁内并入；或 `Deliver` 与缓冲切换共用一把锁，切换后统一走 `Steer`。

### SR2-12 NON_CORE：拒绝分类的信号来源

D3.5 要求规则拒绝转普通结果、人回答的拒绝保留 `ErrDenied`。两者都是 `tools.Denied(...)`；ACP 下宿主拒绝与规则拒绝也是同一种错误。worker 的审批包装需要额外信号区分（例如 `approvalReportOf(ctx)` 里的 `AskedAndDenied` 来源，`approval.go:160-163`）。另外 chat 下 Ctrl-C 返回的 `errAskCancelled` 包着 `context.Canceled`（`ask.go:14`），审批层会把它包成 `abortedError`（`approval.go:154-158`）中止 worker 回合；D4.4 要求“只拒绝本次”，需在队列或包装层把它映射为人回答的拒绝。建议在架构一节写明这两个映射点。

### SR2-13 NON_CORE：F16 事实修正

F16 说 `h.calls` 只增不减；`AfterTool` 会 `delete(h.calls, id)`（`internal/acpserver/policy.go:363-364`）。准确说法：只有经 `Decide` 兜底分支登记、却从不经过 `AfterTool` 的调用（第 1 轮的 worker 情形）才会留下。

### SR2-14 NON_CORE：worker 白名单与外部内容记录

D1 写“只读白名单，加上写工具和 shell”，但只读白名单有两份（`subagent.go:78-81`：explore 不含 `web_fetch`/`web_search`，research 含）。若 worker 含网页工具，它读到的内容由 `originObserver` 记进 `assemble` 新建的 `ExternalOrigin`（`subagent.go:208`、`:221`），而 D3.1 让 worker 用主会话审批链里的实例查找——worker 自己读到的注入文字会查不到，比现在的子 agent 还弱。建议写明白名单取哪份；若含网页工具，`originObserver` 必须记进同一个共享实例（以子会话 id 为键），`Allow` 的会话归属也随之写明。

### SR2-15 NON_CORE：ACP 下 kill 与在途权限请求

D4.5 只写了 chat 的撤下问题。ACP 下 worker 被 kill 时，可能已有一个 `session/request_permission` 在途：客户端的对话框仍在，回答迟到后应被忽略；对应的 `tool_call` 要发 `failed` 并从会话级对象删除。建议 D5 补一句，并在 ACP 测试客户端里加“请求在途时 kill”的用例。

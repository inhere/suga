# suga web 设计 0.6 spec 轴评审（scope-reset 第 1 轮）

- 对象：`docs/design/2026-12-11-suga-web-design.md`，Draft 0.6，提交 394ef429。
- 轴：spec（规格与正确性）。只读评审；重点是 0.6 新增与改动的部分：webhost、待答项与 D11、D10 进程登记、ClaimSession 下沉、接到网页、问题视图。
- 方法：文档中的事实引用和机制假设都回到代码逐条核对。下文的行号以 HEAD（c0902cc4，比 394ef429 晚两个提交，没有改动相关代码）为准。

## 核对通过的事实（摘要）

- `process.go`：Record 字段（22-41）；`<pid>.json`/`<pid>.sock`（311、392）；Start 遇到本进程已有登记时报错（398-401）；`scanDirWith` 只接受 `<pid>.json`，其他 `.json` 跳过、不删（749）；socket 信任只看 pid（`trustedSocketPaths` 353-366）；`recordAlive` 读不到启动时间时探测 socket（886-900）；deliver/status/takeover 请求都带 `session_id`（`Send` 在 781 写入）。
- `takeover.go`：`RequestTakeover`、`WaitGone`、`process.ClaimSession`（claim 锁）；chat 的 `takeover` 在有回合时返回 `ErrTakeoverBusy`（`chat/session_claim.go:142-148`）。
- `gate.go:221` `HoldSessionLock` 用的是 flock/LockFileEx，锁跟着文件描述符走，同一进程里两个 Runner 也会互斥，所以“每个网页会话一套 runtime、各自持会话锁”成立。
- `store.Open` 同一进程共享一个 `*sql.DB`（`store.go:151-250`），一个进程开多个 runtime 不会互相争 SQLite 写锁。
- `Runner.Steer`（`steer.go:318`）和 `steerCapacity = 8`、`process.MaxQueue = 8` 都存在。
- `tools.BindableAsker`（`pkg/agentcore/tools/asker.go`）与 chat 绑定（`chat/chat.go:503`）属实。审批、目录外访问、子 agent、记忆确认都走 `asker.Ask` 也属实。
- `AnalyzeTrace` 的 `ToolErrors`（analyze.go:313-315）、`Retries`/`RetryWaitMs`（256-257）都存在；model 事件的 `attempt`/`retries`/`retry_wait_ms`/`retry_reason`/`fallback` attrs 都存在（observe.go:166-195）；失败尝试的 `status=error` 也属实（observe.go:234-239）。
- i18n 文案 `status.session.*` 在共享目录 `internal/i18n/catalog`，不属于 chat 私有。

## 发现

### R6S-1 CORE_BLOCKING（MISSING_FUNCTION）：`tools.Question` 不足以生成待答项的 kind、options 与 diff，D11 照文档无法实现

证据：

- `pkg/agentcore/tools/asker.go:14-32`：Question 只有 Tool、Details、Prompt、Source、Workspace、Args，没有 kind，也没有可选回答。
- 同一个 Asker 上实际有至少七类问题，回答语法各不相同：
  - 写工具审批：`y/a/d/其他=拒绝`，`chatui.ParseApprovalReply`；
  - 目录外访问：`r/w/n`，`wiring/chat_approver.go:458-468 outsideAnswer`。它的 Tool 字段就是被调用工具的名字，和写工具审批无法区分（`:472-485`）；
  - 选了 a/d 后还会追问写入哪个规则文件：`Tool:"approval_rule"`，回答 `u/p/回车`（`chat_approver_ask.go:110-120`）；
  - 危险命令：`danger_guard.go:93`；
  - 外部来源（注入防护）：`origin_guard.go:276`；
  - 回收站：`trash_guard.go:73,102`；
  - worker 的各层：`chat_approver_ask.go:238,287,317`；
  - 记忆确认：`y/a/其他`，`memory_runtime.go:252-268`。
- 主链的问题不带 Args（`chat_approver.go:485,553`）。chat 的 diff 取自渲染器记下的待执行调用（`chat/diff.go:190 ApprovalDiff(q.Tool)`），只有 worker 问题用 `Question.Args`（`chat/ask.go:67-89`）。文档写的“diff 用 diffview 对 `Question.Args` 生成”对主链不成立。
- 文档的选项里有“拒绝并说明”，但审批回答里没有这一项，非 y/a/d 的输入一律按拒绝处理。
- 取消用的 `ErrAskCancelled` 定义在 `internal/chat/ask.go:16-21`。worker 路径用 `errors.Is(err, chatreply.ErrAskCancelled)` 认它（`chat_approver_ask.go:385,458`），而 webhost 按设计不能依赖 `internal/chat`。如果 webhost 自己造一个包着 `context.Canceled` 的错误，worker 审批的取消会变成中止主回合，不再是“拒绝这一次调用”。
- 记忆判定用 `CanAsk` 探测有没有人能回答（`runtime.go:311`，`memoryJudgeChat{probe: asker}`）。网页 Asker 在“没有页面在看”时返回什么，文档没有写。

场景：

- 网页把目录外访问问题当成写审批，给出“允许一次 = y”，后端按 `outsideAnswer` 解析成拒绝；
- “总是允许”之后的追问 `approval_rule` 没有对应卡片，页面卡住；
- 危险命令或注入防护的问题被显示成普通审批。

建议修正：

- 给 `tools.Question` 加 `Kind` 和 `Options []{Label, Answer}`，由各提问点填写。终端照旧用 Prompt，网页按 Options 渲染。这会改 `pkg/agentcore`，所以要同时修订“本项不改公开包”（第 116 行），并说明这是向后兼容的新增字段。
- kind 列表补全：approval、outside_dir、approval_rule_persist、danger、origin、trash、worker_*、memory。
- diff 改为由 webhost 根据 Emit 的工具开始事件记下待执行调用，再交给 diffview，与 chat 的做法一致。
- 删掉“拒绝并说明”。
- 把 `ErrAskCancelled` 下沉到 `pkg/agentcore/tools` 或 `pkg/chatui`，chat 与 webhost 共用。
- 写明网页 Asker 的 `CanAsk` 语义：建议进程在就返回 true，因为待答项会一直等。

### R6S-2 CORE_BLOCKING（MISSING_FUNCTION）：chat 宿主层的职责没有分配给 webhost，网页会话行为会与 chat 不一致且丢功能

证据：

- `Runner.Run` 只跑回合。下面这些都在 `internal/chat` 和 `cli/chat.go` 里，ACP 也基本没有（`grep` 在 `internal/acpserver` 里找不到 hooks、TakeNotices、idle）。webhost 按设计又不能依赖 `internal/chat`。
  - hooks：`cli/chat.go:22 sugahooks.New`。SessionStart 在 `chat.go:553-560`，UserPromptSubmit/Stop 和工具结果 hook 在 `chat_turn.go:342` 一带。
  - 后台任务完成通知与唤醒：`chat.go:396-411` 的 `TaskWake`、`TakeNotices`、`TaskNoticeText`。没有这一段，后台 agent 或 shell 结束后，结果永远回不到模型。
  - 空闲整理：`chat.go:497 newIdleConsolidation`。文档的时间线还专门列了“整理与调度”。
  - socket 投递的完整语义，包括消息 ID 去重、queued/steered/processed/failed/held/discarded 状态、`--wait`/`--wait-processed` 回执、status 查询（`chat/steer_send.go`、`chat_input.go:295-301`、`session_name.go:66-73`）。另有 `FeatureImages` 与 `FeatureHops`：Record 声明了 hops，就必须真的在自动回复上限处扣住消息，否则会话之间会互相回复成环。
  - 插话被拒（`Runner.Steer` 在回合收尾时返回 accepted=false，`steer.go:311-322`）要退回队列；回合结束时 `ReturnedSteers` 怎么处理（chat 把它们改为 held，留给下一次输入）也要定。
  - 短名的分配与保存：`session_name.go:35-90`。
  - 续接非 chat 会话时调用 `MarkSessionUsedInteractively`：`chat.go:226`。
- 文档只写了“照 acpserver 的结构”和“审批沿用 chat”，没有列出这些职责。“测试”一节也没有对应用例。

场景：

- 网页会话里起一个后台 agent，回合结束后它的结果再也不会进入对话；
- 用户配置的 SessionStart/Stop hook 在网页会话里不执行；
- `suga send --wait-processed` 到网页会话拿不到终态；
- 另一个会话用 session_message 给网页会话发消息，两边无限自动回复。

建议修正：在“网页对话”中加一张“宿主职责对照表”，列 chat 的每项职责在 webhost 里怎么处理：实现、下沉共用（例如把 delivery 状态机、任务通知、idle 下沉到 `internal/personal`）或明确不支持。不支持的项，Record 不得声明对应 feature。测试一节补上对应用例。

### R6S-3 CORE_BLOCKING（BUG）：D10 下“一个 pid 一个会话”的假设散在多处，按“现有逻辑生效”会把消息记在错误的会话名下

证据：

- `wiring/session_message.go:191-198 senderOf` 返回第一条 `PID == os.Getpid()` 的记录作为发送方。同一个 web 进程跑 A、B 两个会话时，B 发出的 session_message 可能标成 A，对方会回复给 A。
- 同文件 `:67-85 Peers` 排除本 pid 的全部记录，同一 web 进程里的会话互相看不到。
- `process/shortname.go:102-115 TakenNames(records, ownPID)` 跳过本 pid 的记录。同一进程里的两个网页会话可能生成相同短名，之后 `Resolve` 按短名查会得到 `ErrAmbiguous`。
- `process/takeover.go:83-91 FindLive` 和 `WaitGone` 按 pid 排除自己，同一进程里重复认领同一会话时查不出来（见 R6S-11）。

场景：两个网页会话在同一个 `suga web` 里互发消息，回复送错会话；两个网页会话短名相同，`suga send <短名>` 报歧义。

建议修正：D10 增加一条，凡是用 pid 判断“自己”的地方都改为按 (pid, session_id) 判断，并逐项列出：`senderOf` 按 ctx 里的当前会话 ID 匹配，`Peers` 只排除当前会话，`TakenNames` 不跳过本 pid 下其他会话的名字，`FindLive` 的调用方另做进程内判重。测试补“同进程两个会话互发消息、短名不重复”。

### R6S-4 CORE_BLOCKING（BUG）：D10 的“死进程清理时删除该 pid 的全部登记”在 PID 复用时会删掉活进程的 socket 和登记

证据：

- `process.go:752-760`：一条记录判为死，就删掉这条记录和该 pid 的所有可信 socket 路径。
- 今天不出问题，是因为一个 pid 只有 `<pid>.json` 一个名字，而新进程启动时会先删掉同名旧记录（`:392-402`）。
- D10 之后：web 进程 P 崩溃，留下 `P.1.json`、`P.2.json`；P 被一个新 chat 复用，chat 只删 `P.json`。之后任何一次 ScanDir 读到 `P.1.json`，启动时间不符，判为死，于是删掉 `P.sock`，这正是活着的 chat 的 socket。反过来，旧 chat 留下的 `P.json` 也会因为“删除该 pid 全部登记”带走复用了 P 的 web 进程的 `P.n.json` 和共用 socket。
- Windows 上 PID 复用很常见。

场景：活着的 chat 或网页会话突然收不到 `suga send`，dial 失败，报 `connect session socket`；网页会话从 `suga ps` 消失，终端 `--resume` 的唯一性检查也随之失效。

建议修正：

- 新进程（chat 和 web）起 socket 前，先删掉本 pid 的全部旧登记（`P.json`、`P.*.json`），且只删 ProcStart 与自己不同的那些。
- 死记录清理只删这条记录本身。只有同 pid 下已经没有活记录时，才删 socket。
- 同 pid 下记录的启动时间不一致时，以与当前进程启动时间一致的那条为准。
- 测试补“PID 复用 + 残留 `P.n.json`”。

### R6S-5 CORE_CORRECTIVE：共用 socket 的 ping 应答未定义，存活探测可能误判

证据：`process.go:497-501`。ping 应答带 `SessionID: rec.SessionID`，即单条记录的会话。`probeOnce`（`:914-934`）发的 ping 不带 session_id，并要求应答的 SessionID 为空或与记录相同。共用 socket 按 session_id 分发 ping 时，没有可分发的依据。

场景：读不到进程启动时间时（另一用户的进程、隐藏的 /proc）会走 socket 探测。若共用 socket 应答第一个会话的 ID，其他网页会话的记录会被判为死，并被 ScanDir 删除（再叠加 R6S-4 会更糟）。

建议修正：写明共用 socket 的 ping 应答 `SessionID` 留空，或者对带 session_id 的 ping 按会话应答，并让 `probeOnce` 带上记录的 session_id。

### R6S-6 CORE_CORRECTIVE：webhost 的 runtime 组装没有现成入口，“同 ACP”与“沿用 chat 审批”互相矛盾

证据：

- chat 的审批器（`chatApprover`）、`BindableAsker` 和记忆确认只在 `wiring.OpenCLI` 的 ChatMode 分支里组装（`runtime.go:290-327`）。
- OpenCLI 的工作区取 `appconfig.ResolveWorkspacePath()`（配置的 `workspace`，否则 `os.Getwd()`，`config/paths.go:51-63`），cwd 取 `os.Getwd()`（`runtime.go:266`），都是进程级的值。
- ACP 走 `wiring.Open`，显式传 Workspace，但审批器是 ACP 自己的 gate（`cli/acp.go:96-128`），没有 chat 审批器。
- 文档说的“与 ACP 的组装共用 wiring 已有函数”，没有一个函数能“按指定 cwd 组装 chat 模式 runtime”。另外，配置了全局 `workspace` 时，chat 的工作区会被它覆盖；网页会话要不要照样被覆盖，文档也没写。

建议修正：在“代码组织”中写明新增 wiring 入口（例如 `OpenChatAt(ctx, cwd, opts)`），把 OpenCLI 里与 cwd 无关的 ChatMode 组装抽出来共用。写明网页会话的 workspace 取会话 cwd，并说明与配置 `workspace` 的关系。

### R6S-7 CORE_CORRECTIVE：问题计数与 `AnalyzeTrace` 的“一致”说法不成立；三处计数口径不同

证据：

- `FailedAttempts` 统计的是“失败或没有报告用量”的尝试（`store/cachebucket.go:284-297`，analyze.go:86-88），比 `status=error` 的 model 事件多。
- `ToolErrors` 统计 `EventTool` 和 `EventDenial` 中 `Status != ok` 的全部（analyze.go:279、313-315），其中包括 denied（observe.go:354）。问题视图把“拒绝”单列，“工具失败”又加进了 shell 退出码非 0、但 status 为 ok 的调用。两边对不上。
- 会话列表的 store 聚合只数 `status=error`（文档“问题与错误”3），不含重试（status ok）、denied、interrupted（admit.go:36）。会话头和问题视图的计数却包含这些。同一会话在列表和会话头上会显示两个不同的数。

场景：按文档写的“计数一致”测试必然失败；或者实现者为了让它通过，去改 `AnalyzeTrace` 的口径。

建议修正：

- 明确定义各类别的口径：工具失败 = tool 事件 status=error，shell 非 0 退出另列为子类；模型失败 = model 事件 status=error。
- 与分析视图对齐时，改为对齐新增字段（或在问题视图标明 `FailedAttempts` 含“无用量”），不要声称与现有字段相等。
- 会话列表的计数要么用同一口径，要么改名为“错误事件数”，并写明与问题总数不同。

### R6S-8 CORE_CORRECTIVE：多数工具失败的错误文本只是占位，模型错误没有 HTTP 状态字段

证据：

- `observe.go:357-359`：工具返回 `IsError` 结果时（shell 失败、文件不存在等最常见的失败），事件的 error 固定为 `"tool reported an error result"`，真实错误在对应的 tool 条目里。
- model 事件没有 HTTP 状态 attr，只有 error 文本和 `reset_at`（observe.go:234-239）。
- denial 的原因（策略、用户、注入防护）只在 error 文本里，没有结构化字段。

场景：问题视图的“错误首行”大量显示同一句占位文字。按“同一工具同一错误首行合并”的规则，不同的失败会被合并成一行。

建议修正：错误首行改为优先取对应 tool 条目的结果正文（按 `attrs.call_id` 关联条目）。“HTTP 状态或错误类别”改为从 error 文本里解析，或者删掉；拒绝原因写明怎么分类（解析文本，或在 observe 里新增 attr）。

### R6S-9 CORE_CORRECTIVE：新 origin `web` 在 `suga session list` 默认被隐藏；续接非 chat 会话没有标记“交互使用”

证据：

- `cli/sessions.go:452-462 originWanted`：默认只列 chat（加 `--agents` 时再含 agent），帮助文本（`:66`）只列了 chat/run/acp/agent。
- `chat.go:226` 续接时调用 `MarkSessionUsedInteractively`，保留期策略靠这个标记（`store/session_origin.go:44-57`）。

场景：

- 网页新建的会话在终端 `suga session list` 默认看不到。
- 网页续接一个 run 或 ACP 会话后，`data gc --retention` 仍按批处理的短保留期回收它。

建议修正：

- `originWanted` 的默认值包含 web，或把交互类 origin 定义为 chat+web；同步更新帮助文本。
- webhost 续接时调用 `MarkSessionUsedInteractively`。
- “不改 CLI”的范围相应说明。

### R6S-10 CORE_CORRECTIVE：对老版本行为的描述不完整

证据：老版本读不到 `<pid>.<n>.json`（`process.go:749`），因此：

- 老 `suga chat --resume <网页会话>` 的存活检查会通过，随后在 `HoldSessionLock` 上失败，报 `ErrSessionLocked`。用户看到的是“会话被锁”，不是“已在别处运行”，`--takeover` 也无效。
- 老 `suga send` 和走老版本二进制的 gofer 投递得到 `ErrNotOnline`。
- 老版本 `gc` 的 `acquireMaintenanceWindow`（`cli/gc_maintenance.go:122-140`）和 `newGCSessionHold`（`data_gc.go:253-262`）看不到网页会话；只有会话锁那一层还在保护。

建议修正：在“数据”和“回滚”中写全这些后果，并说明可以接受的理由；或者要求混用版本时先退出 `suga web`。

### R6S-11 CORE_CORRECTIVE：同一进程内对同一会话的重复认领没有防护；ClaimSession 下沉的范围不全

证据：

- `FindLive` 排除本 pid（`takeover.go:83-91`）。两个标签同时对 `host=none` 的会话点发送时，两次 `ClaimSession` 都会通过。第二个新 runtime 的 `HoldSessionLock` 是另一个 fd，会得到 `ErrSessionLocked`，文档没有写它映射到哪个 HTTP 结果。
- takeover 之后等旧进程放锁的 `holdSessionLockAfterTakeover`（`chat/session_claim.go:124-140`）同样在 chat 里，网页的“接到网页”也需要它，文档只说下沉 `claimSession`。
- `process.ClaimSession` 已经存在（`takeover.go:180`），新的 `personal.ClaimSession` 同名不同义。

建议修正：

- webhost 按会话 ID 做进程内单飞，第二个请求等第一个完成后直接进入 web_self；
- `holdSessionLockAfterTakeover` 一并下沉；
- 新函数换个名字（例如 `personal.ClaimLiveSession`），并写明 `ErrSessionLocked` 映射为 409 `host_changed`。

### R6S-12 CORE_CORRECTIVE：`host=batch` 无从判定

证据：`chat/session_claim.go:24-27`：run 和 ACP 不登记进程记录。会话头的 `host` 字段要带 pid 和 state，但对 run/ACP 无从得到。唯一可用的信号是 `sessions.status=running`（只在回合进行中才设置），以及能否拿到会话锁。

场景：

- run/ACP 两个回合之间，会话显示为 `none`。用户点发送，网页拿走会话锁，下一次 gofer 的 `suga run --session` 回合会因 `ErrSessionLocked` 失败。
- 崩溃留下的 `status=running` 会让会话永远显示为“不可输入”。

建议修正：写明判定规则：没有进程记录且 `status=running` 时为 batch，不带 pid；探测锁只读，或者用 `TryAcquire` 后立即释放。同时把“网页接管会让后续 run/ACP 回合拿不到锁”列为已知行为，与 chat 相同。

### R6S-13 CORE_CORRECTIVE：空闲释放会杀掉仍在运行的后台任务

证据：空闲判定只看“没有回合、没有待答项、没有流”（“网页对话”第 5 条）。释放 runtime 会关闭任务管理器，后台 shell、watch、agent 随之结束（ACP 的写法是 `defer taskManager.Close()`，`cli/acp.go:50-54`）。

场景：用户在网页会话里起了一个 watch 或后台 agent，关掉页面 30 分钟后任务被静默杀掉。

建议修正：空闲条件加上“该会话没有运行中的后台任务”；或者写明释放时停止后台任务，并在时间线里记一条事件。

### R6S-14 CORE_CORRECTIVE：新装环境下 `store.OpenReadOnly` 会失败，`suga web` 无法开始第一次对话

证据：`store.go:274-299`：文件不存在，或库还没有迁移账本时直接报错（“run a suga session against it first”）。

场景：新用户安装后第一个命令就是 `suga web`，查看用的句柄打不开，“新会话”也就无从开始。

建议修正：启动时库不存在，则先由写入路径（`store.Open`，即 wiring 组装时）建库，再开只读句柄；或者只读句柄延迟打开，此时列表显示为空。

### R6S-15 SUGGESTION：`process.go` 已有 990 行，D10 会突破 GR104

证据：`wc -l internal/personal/process/process.go` 为 990。

建议修正：在“代码组织”中写明 D10 的多会话登记与分发放进新文件（例如 `process/multi.go`）。

### R6S-16 SUGGESTION：几处事实需要刷新

- 第 180 行“`suga-dt57` 开发中”：该项已随 v0.66.1 changelog 关闭（c0902cc4），`StreamEventReasoningDelta` 已在 `pkg/agentcore/types.go:68`。
- 第 159 行 `process.go:709,913`：ScanDir 在 720 行，ResolveScan 在 981 行（709 是 List，913 是 probeOnce）。

### R6S-17 SUGGESTION：退出语义与 `inspect trace --web` 的写能力需要统一

- “启动与鉴权”第 6 条写“Ctrl-C 退出”，“运维”写“有回合时提示再按一次”，两处不一致，应合并成一条。
- `inspect trace --web` “启动同一服务”，是否也带 webhost 的写能力（新建会话、接管），文档没有写。建议明确为只读，或者与 `suga web` 完全相同。

### R6S-18 SUGGESTION：`errors=1` 的筛选要扫全部错误事件

证据：events 表只有 `session_id`、`turn_id`、`started_at` 三个索引（迁移文件），没有 status 索引。

建议：写明 `errors=1` 是先按会话分页、再查计数，还是全表聚合；数据量大时考虑缓存，或加部分索引（加索引需要迁移，与“不改表结构”冲突，需要取舍）。

## 结论

BLOCKED。

阻断项有 4 条：

- R6S-1：待答项的 kind、选项和 diff 无法从 `tools.Question` 得到，并且与“不改公开包”冲突。
- R6S-2：chat 宿主层的职责（hooks、后台任务通知、空闲整理、投递状态机与 hops）没有分配给 webhost。
- R6S-3：pid 级“自己”的判断在多会话进程里把消息记在错误的会话名下、生成重复短名。
- R6S-4：D10 的清理规则在 PID 复用时删掉活进程的 socket 和登记。

另有 10 条 CORE_CORRECTIVE（R6S-5 至 R6S-14）需在修订中更正，4 条 SUGGESTION。

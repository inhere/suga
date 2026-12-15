# suga web 一期实施计划 Draft 0.1 评审：spec（可执行性与正确性）轴

## 评审目标与范围

- 对象：[suga web 一期实施计划](../../plans/2026-12-14-suga-web-plan.md) Draft 0.1，提交 `09bfb52e`，第 1 轮，全量读。
- 评审者：Claude（spec 轴独立子 agent，只读，未参与该计划的编写）；日期 2026-12-14。
- 轴：spec。看三件事：
  - 计划是否完整、唯一地实现设计的一期范围；
  - 每个任务能否照写执行；
  - 任务里写的代码事实与宿主回调顺序是否与 HEAD 一致。
- 重点：
  - R9S-1 输入锁任务（T11、T14）放到 `Session.Run` 的实际调用顺序里是否成立；
  - 网页会话工厂与 `host.Open` 选项（T10、T13）；
  - `Run` 返回值的分类与收尾（T13）；
  - 续接沿用的抽取范围（T09）。
- 排除项：
  - 设计已定事项不重开（D1–D13、R9S-1 的接受、前端栈、Q5/Q6 推荐）；
  - 规范与治理面归 standards 轴（见同目录 [standards 报告](plan-standards-review.md)）；
  - review ledger 由主 Agent 维护。

## 输入与方法

- 依据：
  - [suga web 设计](../../design/2026-12-11-suga-web-design.md) Approved 1.1；
  - 设计评审 [ledger](../2026-12-11-suga-web/review-ledger-r07.json)（`RISK_ACCEPTED`，`accepted_blocker_ids: [R9S-1]`）；
  - 第 3 轮 [spec 报告](../2026-12-11-suga-web/r09-spec-review.md) 的 R9S-1 至 R9S-6；
  - 格式参照 [宿主核心二期计划](../../plans/2026-12-14-session-host-core-phase2-plan.md)。
- 方法：计划里的写法逐条回到 HEAD（`09bfb52e`）代码核对，不采信计划自述。设计的接口表、关键流程、测试与反向验证清单逐项对到任务。读过的代码：
  - `internal/host`：`loop.go`、`run_turn.go`、`close.go`、`turn.go`、`steer.go`、`inbox.go`（`Next`）、`open_options.go`、`session.go`（`Open`、`openSession`、`NewSessionOn`）、`register.go`、`frontend.go`、`layering_test.go`、`testfront_test.go`；
  - `internal/chat/chat.go:230-300`、`internal/cli/{run,chat,agent_flag,trace,sessions}.go`、`internal/wiring/{session,runtime_build}.go`；
  - `internal/hooks/{hooks,pipeline}.go`（`StartStop`）；
  - `internal/personal/{hold,session_origin}.go`、`internal/personal/store/{store,types,toolbody,session_origin}.go`、`internal/personal/process/{process,process_client,slots}.go`；
  - `.gitignore`、`Makefile`、`.github/workflows/{go,release}.yml`、`spike/web-ui/{package.json,vite.config.ts}`。
- 规范：本轴不另行加载 idevstd 规范包（standards 轴已加载并核对），分级按任务书给定的口径。
- 不跑测试，不改其他文件。

## 验收标准

- 设计一期的每个接口、流程、安全要求、测试与反向验证都分到唯一任务，没有计划自行发明的设计外行为。
- 每个任务的文件、动作、签名、验证命令（运行目录、focused 命令）与完成标准具体、可观察，照写能执行出预期结果。
- 依赖顺序正确：后端接口先于前端接入；续接抽取前先补 chat 基线并做基线回放。
- 任务里的代码事实（文件:行号、类型、函数名）与 HEAD 一致。
- R9S-1 的短锁写法在 `Session.Run` 的实际调用顺序下不卡死、不丢消息；三条卡死路径的用例与反向验证能真的失败。
- 分级：BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY 为 `CORE_BLOCKING`；需更正的为 `CORE_CORRECTIVE`，并标 `user_visible_effect`；其余为 SUGGESTION。

## 核对通过的事实摘要

- R9S-1 已转为任务。计划“风险”R9S-1 行与 T11 动作 3–4 的写法与 R9S-1 建议表一致：
  - 短锁 `inMu` 只保护 `turn`、`wrapping`、`closed`；
  - `TurnStarted` 设 turn、清 wrapping；`TurnInputEnded` 清 turn、置 wrapping，出锁后 `CloseInput`；
  - `BeforeRead` 清 wrapping；`ExitStep(StepCloseInput)` 置 closed；
  - 阻塞 `Lock`，先判 closed 再判 wrapping；锁顺序 `inMu` → 队列锁；停止在锁内读 turn、出锁后 `Cancel`。

  按代码走了一遍：
  - `TurnStarted` 在 `BeginTurn` 之后调用，此时循环 goroutine 不持任何锁（`run_turn.go:167-177`）；`TurnInputEnded` 在 `Outcome`/`End` 之前（`:197-200`）；
  - follow_up 接续走 `runTurns`（`:73-83`）、退回插话走 `steerTurnOf`（`:277-280`），都在下一回合的 `TurnStarted` 清掉 wrapping，中间不经过 `BeforeRead`，短锁不会重入；
  - 回合中退出：`Close` 只做标记（`close.go:44-55`），循环 goroutine 在 `turns` 里调 `r.exit()`（`loop.go:369-373`），走到 `closeNow`→`ExitStep(StepCloseInput)`（`close.go:95`）时不持 `inMu`，不卡死；
  - HTTP 持 `inMu` 调 `Session.Submit`→`turn.submit`→`record`→`emitState`（`steer.go:10-24`、`turn.go:244-248`）只会回调 `State`/`FollowUps`，两者都不拿 `inMu`；
  - 反向验证“`TurnInputEnded` 拿锁到下一次 `TurnStarted`/`BeforeRead` 才放”在路径 ①、③ 上确实会卡死，能被 10s 超时捕获。
- `host.Open` 选项（T10、T13）与 chat 逐项对齐（`chat/chat.go:258-290`），含 R9S-5 要的 `StopBackground` 与 `ApprovalMode`：
  - `Runner`、`Dir`、`Hooks`、`StopBackground`、`Tasks`、`TaskWake`、`Idle`、`Asker`、`CanAsk`；
  - `SetCallRewriter`、`Translator`、`ApprovalMode`、`BeforeClaim`→`Setup`，不调 `AdoptSessionCwd`；
  - `Kind`/`Register`/`HoldLock`/`Claim`/`Interactive`/`Takeover`。

  另外核实了三点：
  - 续接时 `Origin` 不传也无影响：`openSession` 在 `OpenResume` 分支不读 `Origin`（`session.go:381-389`）；
  - web 的 Kind 非 chat，会分配独立槽（`session.go:285-292`）；
  - `sugahooks.StopBackground()` 在 `hooks.go:150`。
- `Run` 返回分类（T13 动作 3）覆盖三类，且“一律先 `Session.Close` 再等 `Done` 再 `Runtime.Close`”闭合了 R9S-2。两条依据：
  - 被接管与其他错误时 `Run` 不自己关会话（`loop.go:360-368`、`:389-395`）；
  - web 自己 `Close` 时，`Run` 以 nil 返回（`InputError`→`LoopQuit`→`exit`）或以 `context.Canceled` 返回（`Inbox.Next` 的 `ctx.Done`，`inbox.go:269-270`）。
- 续接抽取（T09）的范围正确，闭合了 R9S-4：
  - 只抽 `SessionModelReference`、`applyAgent`（含 `resumeAgent`）、`setDispatch` 三步；
  - `guardResumeCwd`、`effectiveWorkspace`、`AdoptSessionCwd` 留在 chat（`run.go:170-246`）；
  - 基线提交 `e99e53b7`，两平台回放，“抽取后改断言即停”。
- 投递映射（T15）与代码一致：
  - `ErrNotOnline`（`process_client.go:208`）、`ErrRecordUnreadable`（`:334`）、`ErrQueueFull`（`process.go:650`）；
  - `delivery failed: %s` 的格式（`process_client.go:171-173`）；
  - `Request.ID`/`From`/`Mode` 字段存在，`ModeFollowUp`/`ModeSteer` 取值相符。
- 其他核对相符的事实：
  - `originWanted`（`sessions.go:452-463`）与 `-r` 共用 `listSessionRows`（`resume_pick.go:72`）；
  - `InteractiveSession` 的默认分支、`.gitignore` 第 9 行 `dist/`；
  - `entries` 主键 `(session_id, seq)`、`events` 的 `idx_events_session`；
  - `internal/host/layering_test.go:19` 已含 `internal/web`；
  - `Tasks.List`（`tasks.go:592`）、`HydrateEntries`（`toolbody.go:523`）；
  - `OpenReadOnly` 不建库不迁移（`store.go:270-300`）。
- 覆盖面：
  - 设计接口表 17 个接口、“网页对话”的 7 条、“投递”的 5 条、“接到网页”的 5 条、“待答项”的 6 条、“Notice 处理”表、构建与 CI、旧页面对照 7 行、端到端六组，都能在 T01–T22 找到唯一归属；
  - 依赖顺序是后端（T01–T15）先于前端接入（T16–T18，T16 只用只读接口提前起步），T09 基线先于 T10 工厂。

## 发现

### WPS-1 CORE_BLOCKING（BUG/DATA）：T13 把 `runReturned()` 排在收尾的最后，`Run` 返回到 `ExitStep` 之间发来的消息会得到 `started` 却永不运行

证据：

- 计划 T13 动作 3（第 398 行）的顺序是：分类 → `Session.Close` → 等 `Done` → `Runtime.Close` → 从表摘除 → `loopFront.runReturned()`。设计与 R9S-1 建议表要求“`Run` 返回时（跑 `Run` 的 goroutine）在 `inMu` 内置 `closed`”。计划“风险”行也写“`Run` 返回清 wrapping”。
- 被接管和“其他错误”两类返回时，`Run` 没有关会话（`loop.go:363-368`、`:389-395`），`closed` 仍为 false，`turn` 为 nil。之后 `Session.Close`→`closeNow` 的顺序是：
  1. `exitWarnings`，其中 `ExitCounts` 在此读数（`close.go:84`、`:131`）；
  2. SessionEnd hook（`:86`，同步，可能数秒）；
  3. 最后才 `ExitStep(StepCloseInput)`（`:95`）。
- 这期间会话仍在会话表里，按 `web_self` 分流（T14 动作 2）。HTTP 发送拿到 `inMu` 后看到 `closed=false`、`wrapping=false`、`turn=nil`，就经 `webInput` 送一行并返回 `started`（T11 动作 3）。循环已经退出，没人再读这一行。它也不在退出告警里，因为 `ExitCounts` 已经读过了。
- `suga web` 退出时（T13 动作 5 对每个会话 `Close`）同理：空闲会话的 `closeNow` 在调用方 goroutine 里执行 SessionEnd hook，期间的发送同样会被收下后丢掉。“释放中”标记只覆盖空闲释放这一条路径（动作 4）。

失败场景：用户在网页会话里发消息时，会话正好被终端 `--takeover` 接走（或首条命名写库失败）。SessionEnd hook 跑 3 秒，这期间页面提示已开始，消息却从未运行，也没有任何告警。

建议：

- T13 动作 3 改为 `Run` 返回后**第一步**调 `loopFront.runReturned()`（锁内清 wrapping、置 closed），再分类与 `Close`；
- web 自己发起的 `Close`（空闲释放、服务退出）在调用 `Session.Close` 之前先置 closed（例如 `loopFront.beginClose()`）。回合中的会话此时本来就在退出，`Session.Submit` 也只会返回 `rejected`，提前拒绝不改变语义；
- 加一条用例：阻塞的 SessionEnd hook 加被接管（或服务退出），hook 执行期间发送得到 409 `host_changed`。反向验证：把 `runReturned` 挪回最后，该用例得到 `started`。

### WPS-2 CORE_BLOCKING（MISSING_FUNCTION）：新建网页会话不调 `setDispatch`，agent 工具拿不到用户与项目的 agent 定义

证据：

- T10 动作 1（第 361 行）只在续接时调 `carryResume`，而 `setDispatch` 只在 `carryResume` 里面（T09 动作 2）。新建会话的工厂路径里没有任何 `setDispatch` 调用。
- chat 对每个会话（新建与续接）都调 `opts.setDispatch(agentWorkspace)`（`run.go:213`）。
- `wireDispatch` 在 `defs` 为空时直接返回，agent 工具不登记任何可派发定义（`internal/wiring/subagent_def.go:124-126`）。
- 设计“架构”（第 255 行）对所有网页会话都写了“工厂另按 cwd 加载可派发的 agent 定义（同 chat 的 `setDispatch`）”，不限于续接。

失败场景：在有项目 agent 定义（如 `.suga/agents/reviewer.md`）的目录里用网页“新会话”。模型调 agent 工具时只看到内置类型，派不了项目定义；同一目录下 `suga chat` 能派。这是网页对话少了一项与 chat 相同的能力。

建议：

- T10 动作 1 写明：新建与续接都以 `workspace=req.Cwd` 调 `setDispatch`（含 `wiring.EnsureBuiltinAgents`）；续接另外先做模型沿用与 `applyAgent`；
- 验证加“新建会话在目录 A 能派 A 的项目定义、目录 B 的会话不能”的用例；
- 反向验证：新建路径去掉 `setDispatch`，该用例失败。

### WPS-3 CORE_CORRECTIVE（user_visible_effect: false）：“阻塞的 Stop hook 让回合停在收尾窗口”构造不出来，`input_busy` 用例按写法会拿到 `started`

证据：

- T14 动作 4（第 413 行）：“回合停在收尾窗口（阻塞的 Stop hook）时插话得 `input_busy`、文字留在输入框，之后再发只运行一次”。T11 的“收尾窗口发送得 `input_busy`”（第 376 行）也没写怎么让窗口停住。
- Stop hook 是异步启动的：`StartStop` 起 goroutine 后立即返回 `Wait`（`hooks.go:402-422`、`pipeline.go:133-143`）。`runOne` 随后跑 `AfterTurn` 并返回（`run_turn.go:231-262`），循环回到 `BeforeRead`，wrapping 被清掉（`loop.go:283`）。之后在 `Inbox.Next` 里等 Stop（`:294`）。
- 这时的发送：`turn=nil`、`wrapping=false`，经 `webInput` 送一行，返回 `started`，并且打断 Stop 等待（`inbox.go:202-210`）。所以按写法，这条用例会失败，或者被实施者改断言。按 fail-closed 规则，这会被当作行为变化而停下。
- 收尾窗口真正同步、可以停住的位置有两类：
  - `TurnInputEnded` 之后的 `TurnEnded`/`AfterTurn`；
  - 有 follow_up 时下一回合 `BeginTurn` 之前的 UserPromptSubmit hook（`run_turn.go:144-152`，同步 `hooks.Call`）。

建议：

- T11、T14 的 `input_busy` 用例改为：回合 N 收尾时队列里有 follow_up，回合 N+1 的 UserPromptSubmit hook 阻塞。断言阻塞期间发送得 `input_busy`、放行后再发只运行一次；
- 原“阻塞的 Stop hook”另写一条断言：Stop 等待中发送得 `started`，打断等待，hook 的回复作为 lost reply 并入下一回合；
- 这只改用例构造，不改设计语义。

### WPS-4 CORE_CORRECTIVE（user_visible_effect: false）：“去掉 `Claim`”的反向验证按计划写法不会失败

证据：

- T14 验证（第 414 行）：“去掉 `Claim`（同进程外 chat 续开不再被拒，用测试进程起第二个 `host.Open` 模拟）”。T22（第 493 行）：“去掉 `Claim`（网页会话开着时 chat 续开不再被拒，e2e 用例失败）”。
- chat 续开被拒，靠的是 chat 自己的 `Claim`：`claimSession` 扫到网页会话的登记记录（来自 `Register`），返回 `ClaimError{live_elsewhere}`（`register.go:100-113`）。此外还有网页会话的 `HoldLock`：
  - 同进程第二次 `AcquireHold` 返回 `ErrSessionHeldInProcess`（`hold.go:67-73`）；
  - 跨进程时会话文件锁被占。

  两者都与网页这一侧是否传 `Claim` 无关。
- 网页一侧的 `Claim` 只在“网页打开别人正托管的会话”时起作用（`session.go:295-301`）：
  - 有 `Claim`：返回 `ClaimError`→409 `host_changed`，`Takeover` 也只在 `claimSession` 里处理；
  - 没有 `Claim`：落到 `HoldLock` 的 `ErrSessionLocked`→409 `session_busy`，接管不再生效。

建议：

- 反向验证改为：终端 chat（或第二个宿主）开着某会话时，网页续接得 409 `host_changed`、`POST /takeover` 成功；去掉网页的 `Claim` 后，前者变成 `session_busy`，后者失败；
- “网页会话开着时 chat 续开被拒”保留为正向用例，不作为 `Claim` 的反向验证。

### WPS-5 CORE_CORRECTIVE（user_visible_effect: false）：触发退出的 ctx 与网页会话运行用的服务级 ctx 没分开，退出会让回合按“进程中断”结束

证据：

- 几处写法：
  - T05 接口：`NewServer(ctx, …)`，“`Serve` ctx 结束时关闭全部流与网页会话”（第 240-242 行）；
  - T07 动作 2：第二次 Ctrl-C“取消服务级 ctx”；
  - T13 动作 1：`open(ctx 服务级, req)`，`wiring.OpenSession`、`host.Open` 用同一个 ctx。
- `host.Open` 把传入的 ctx 派生为会话 ctx（`session.go:122-126`）。这个 ctx 一旦被取消：
  - 回合按 Step 14 记为 Interrupted、不跑 Stop hook，`Run` 以 ctx 错误返回（`run_turn.go:214-218`）；
  - `wiring.OpenSession` 组装的 runtime 也挂在它上面。
- 设计“架构”第 257 行要求：“不直接挂在 SIGINT 上；退出时由 web 前端对每个会话显式 `Close`、等 `Done`”。

建议：

- 计划写明两个 ctx：
  - `Serve` 监听的“停止信号 ctx”（Ctrl-C 取消）；
  - 网页会话的“基础 ctx”：不随信号取消，在全部会话 `Close`/`Done`（或 10s 超时）之后才取消。
- T13 用例断言：退出时正在跑的回合以 `turn_end` cancelled 结束（经 `Close`），而不是 Interrupted。

### WPS-6 CORE_CORRECTIVE（user_visible_effect: true）：`ErrNoStore` 在代码里不存在，计划没写由谁定义、怎么从 `OpenReadOnly` 的错误映射过来

证据：

- 计划第 224 行（`Deps.OpenStore` 注释）、T06 动作 5（第 320 行）、T10 动作 3（第 363 行）都依赖 `ErrNoStore`，但仓库里没有这个标识符。
- `OpenReadOnly` 对“文件不存在”返回包着 `os.Stat` 错误的 `fmt.Errorf`；对“库未初始化”返回无类型的文本错误（`store.go:279-298`）。
- 计划排除了改 store 的写法（只加只读查询），“接口”节又是“签名以此为准”。实施者要么自己发明，要么匹配错误文本。

失败场景：新装环境打开 `suga web`，会话列表返回 500，而不是空状态。设计“数据”第 2 条要求不报错。

建议：

- 在 `internal/web/deps.go` 定义 `var ErrNoStore`；
- cli 的 `OpenStore` 在 `errors.Is(err, fs.ErrNotExist)` 时返回它；“未初始化”的处理要写明（例如打开前先 `os.Stat` 库文件，或同样映射）；
- T06 加用例：库文件不存在时列表为空、会话头 404；
- T10 加用例：首个会话建库后下一次请求能读到。

### WPS-7 CORE_CORRECTIVE（user_visible_effect: true）：`inspect trace --json` 加 `issues` 的输出形状没定，“每行对象加 `issues`”与 JSONL 输出冲突

证据：

- T04 动作 3（第 294 行）：“`--json` 每行对象加 `issues`”。
- `inspect trace --json` 是一行一个事件对象的 JSONL（`personal/trace.go:85-111`）。每行都带整份问题列表，输出会膨胀 N 倍；如果只给“相关的那行”带，又没写关联规则。设计（第 581 行）只写了“`--json` 增加 `issues` 字段”。
- `--turn` 过滤下问题节的范围（全会话还是本回合）也没写。

建议：

- 定一种形状写进 T04，例如：JSONL 末尾追加一行 `{"kind":"issues","issues":[…],"counts":{…}}`，或者每个事件行只加 `issue:true` 标记再加末尾汇总行；
- 写明 `--turn` 下的范围；
- 用例断言形状，CHANGELOG（T23）照此描述。

### WPS-8 CORE_CORRECTIVE（user_visible_effect: true）：`suga web [session]` 接受 id 前缀与短名，T07 没有解析步骤

证据：

- 设计第 325 行：`session` 是“id、id 前缀或短名”，打开 `#/s/<id>?t=`。
- T07 动作 1（第 329 行）只写“声明可选位置参数”，没写把前缀或短名解析为完整 id。验证（第 332 行）也没有前缀与短名的用例。

失败场景：`suga web fix-config`（短名）打印 `#/s/fix-config`，页面请求 `/api/sessions/fix-config`，得到 404。

建议：

- T07 动作 1 加一步：用与 `session list`/`--resume` 相同的解析把选择器转成完整 id，未知或歧义时报错退出；
- 验证加前缀、短名、未知三条用例。`inspect trace --web` 是否同样接受短名，需要一并写明（现状只接受完整 id）。

### WPS-9 CORE_CORRECTIVE（user_visible_effect: false）：`inspect trace --web` 的分发测试会真的打开浏览器

证据：

- T07 验证（第 332 行）对 `inspect trace --web --addr 127.0.0.1:0 <id>` 做真实分发。`inspect trace` 没有 `--no-open`。
- `openBrowser` 是普通函数（`internal/cli/trace.go:170-185`）。在 Windows 上它执行 `rundll32 … FileProtocolHandler`；计划要求的 Windows `go test ./internal/cli/` 经主机 gofer job 运行，会在主机上弹出浏览器窗口。

建议：把 `openBrowser` 改为测试可替换的包级变量（或给服务一个注入的 opener），T07 用例里替换并断言被调用一次、URL 含 `#/s/<id>/timeline`。

### WPS-10 CORE_CORRECTIVE（user_visible_effect: false）：两条验证命令按写法要么永远不过，要么空跑

证据：

- T21 验证（第 485 行）：`grep -rn 'net/http' internal/personal/*.go` 为空。但 `internal/personal` 下有 5 个与 traceweb 无关的测试文件导入 `net/http`：
  - `context_update_test.go`；
  - `error_kind_test.go`；
  - `observe_request_id_test.go`；
  - `observe_retry_test.go`；
  - `observe_test.go`。

  这条命令永远不为空。
- T02 验证（第 276 行）：`go test ./internal/host/ -run Layering`。`internal/host/layering_test.go` 里的用例名是 `TestNoFrontendImports`、`TestNoChatTransitiveDependency`（`:29`、`:41`），正则不匹配任何用例，会以“no tests to run”空跑通过。
- 同类小问题：
  - T02 的 `TestSessionList`、`TestInteractiveSession` 在 HEAD 不存在（现有的是 `TestSessionsCommand`、`TestSessionsOriginDefault`，`InteractiveSession` 的断言在 `gc_retention_test.go:144-152`）；
  - T07 把 `internal/cli/trace_test.go` 列为“改”，但该文件不存在。

建议：

- T21 改为 `grep -ln '"net/http"' internal/personal/*.go | grep -v _test.go` 为空；
- T02 改为 `-run 'TestNoFrontendImports|TestNoChatTransitiveDependency'`；
- 新用例名在任务里写成“新增”，并在进度里记录“输出列出所跑用例名”。

### WPS-11 CORE_CORRECTIVE（user_visible_effect: true）：每个回合会推两次 `turn_end`

证据：

- 宿主在 `Turn.End` 里经 `Frontend.Event(EventTurnEnd)` 发一次 turn_end，带 Status/ErrKind/Summary（`turn.go:390`）。循环又调 `LoopFront.TurnEnded(rep)`（`run_turn.go:217`、`:221`）。
- 计划两处都写了推流：
  - T11 动作 4：“`TurnEnded` 交给前端发 `turn_end`”；
  - T12 动作 1：`Event` 转 `turn`（含“`turn_end` 状态与错误类别摘要”）。
- 页面会收到两条 turn_end：对话里出现两条结束系统行，或者两次收尾处理（逐字区替换、停止按钮复位）。

建议：只保留一个来源，并在 T11/T12 写明。例如：

- 流的 `turn_end` 只由 `Event(EventTurnEnd)` 产生；
- `TurnEnded` 只负责把 `rep.Err` 全文写日志（GR109），并补到同一事件的错误文本里（或推一条 `notice`）；
- 加一条用例：一个回合流里恰好一条 `turn_end`。

### WPS-12 CORE_CORRECTIVE（user_visible_effect: false）：`carryResume` 的单一签名与 chat 的两段调用顺序冲突，基线用例的写法也没定

证据：

- chat 的顺序（`run.go:170-213`）：模型沿用在 `guardResumeCwd` 之前；`applyAgent` 与 `setDispatch` 在它之后，且 workspace 取守卫之后的值。
- T09 一方面在“接口”节给了“签名以此为准”的单一函数 `carryResume(ctx, opts, sessionID, workspace, log, dirs)`；另一方面又写“chat 侧分两次调用或以参数区分，实施时选一种”（第 352 行）。
  - 一个函数做三步，无法在中间插入守卫；
  - workspace 参数在第一段时还不确定。

  这把一个影响 chat 行为顺序的接口决定留给了实施者。
- 基线回放要求“新增 characterization 用例先在基线提交上运行”。若用例名为 `TestResumeCarry` 并直接调用 `carryResume`，在基线提交上编译不过。

建议：

- 接口节改为两个函数（例如 `carryResumeModel(ctx, opts, sessionID) error` 与 `carryAgent(ctx, opts, workspace, log, dirs) error`），chat 在守卫前后分别调用。web 对续接两步都调；对新建会话只调后一步，并按 WPS-2 补 `setDispatch`；
- T09 写明基线用例的驱动方式：经 `newCLI(...).RunWithArgs("chat", "--resume", …)`，用 `openSession` 测试替身（`run.go:334`，先例 `agent_test.go:38`）捕获 `SessionSpec.Options` 中的模型与 agent 选项，不调用新函数。

### WPS-13 SUGGESTION：打开错误映射与 `host` 判定的细节

- `ErrSessionHeldInProcess` 包着 `process.ErrSessionLocked`（`hold.go:70-73`）。T13 动作 2 要写明“先判 `ErrSessionHeldInProcess`，再判 `ErrSessionLocked`”，否则同进程的第二次打开会被映射成 `session_busy`。
- `hostinfo`（T06 动作 2）的三个细节：
  - Kind `acp` 只在 `acpserver` 里有未导出的常量（`hosted.go:18`），web 不能 import，需写字面量；
  - 空 Kind 的旧记录按 chat 处理（`process.go:317-350`）；
  - 本进程会话表里有、但登记失败（`register_failed`）没有记录的会话，也应判为 `web_self`。

### WPS-14 SUGGESTION：`/api/info` 的模型列表从哪来没写

- `wiring.configuredModelOptions` 未导出（`runtime_build.go:228`），`wiring.Session.Models` 要等打开会话后才有。而计划禁止改 `internal/wiring`。
- 建议 T10 写明 cli 用 `appconfig.ReadProviders`/`ReadModelSettings`/`SwitchableModelSpecs` 组出列表（与离线 `models` 命令同一投影），避免实施时改 wiring 触发 `Semantic Amendment`，或在 cli 里复制一份。

### WPS-15 SUGGESTION：`StubBodyLen` 的口径

- `BodyRef.Len` 是外置的整条 entry JSON 的字节数（`toolbody.go:90-95`），不是正文文本的长度。
- T01 的“存根长度等于原文长度”应写成“等于外置的 entry JSON 字节数”，页面“共 N KB”按近似值理解。

### WPS-16 SUGGESTION：`internal/web` 测试替身要自建

- 宿主的 `testModel`、`loopRunner`、`openLoop`、`testFront` 都在 `package host` 的 `_test.go` 里（`testfront_test.go:291`、`:420-455`），`internal/web` 导入不了。
- T11 写的“用 host 测试前端同款假模型”应指明新建 `internal/web/testhelp_test.go`：假 provider、临时 store、`ProcessRoot`。另外写明哪些测试需要 `Register`（槽释放断言）。

### WPS-17 SUGGESTION：退出与运行计数

- 空闲会话的 `Session.Close` 在调用方 goroutine 里同步跑 SessionEnd hook（`close.go:59-62`、`:86`）。T13 动作 5 应写明对每个会话**并发**调用 `Close`，否则 N 个会话逐个执行，会超过 10s 上限。
- T07 的“还有 N 个会话在运行”需要服务暴露运行中回合数，但“接口”节的 `Server` 只有 `URL`、`Serve`。建议加一个方法（如 `RunningTurns() int`），由 T13 实现。

### WPS-18 SUGGESTION：InputSource 与 follow-up 队列合计上限的锁

- “与 follow-up 合计上限 20”需要同时读两个队列的长度。建议两者共用一把叶子锁 `qMu`，而不是两把叶子锁再定顺序。
- 转发 goroutine 阻塞在 `Lines` 通道发送时，不得持有 `qMu`；`Close` 时它要能退出。

### WPS-19 SUGGESTION：`register_failed` 进流的用例路径

- `register_failed` 在 `host.Open` 内发出（`session.go:336`）。新建会话时页面还没有该会话 id 的流，广播又不缓存，这条 notice 到不了页面。
- T14 的“出现在流与日志”应写明走续接路径（先订阅，再发送触发打开），或者为打开阶段的 notice 留一份重连时重发的缓存。

### WPS-20 SUGGESTION：计数与文字

- 设计“反向验证”一节列的是 17 项。计划第 34 行与 T24 写“18 项”，建议更正，避免 T24 汇总时对不上。
- T03 写“16 类行与‘其他’”，而 `TraceTimelineKind` 的取值连同 other 共 16 个，与设计表的 15 类加“其他”对应。建议统一说法。

### WPS-21 SUGGESTION：两处设计要求缺少验证点

- 设计“测试”的 web 前端清单含“停止”，T11/T14 没有明写停止用例。建议补一条：回合中 `POST /stop` 后回合 cancelled，未收下的插话经 `ReturnSteers` 回填；空闲时停止的返回值也写明。
- 设计“问题与错误”第 4 条要求：运行中的会话问题列表随流更新，新问题出现时徽标闪一次（`prefers-reduced-motion` 时不闪）。T17 没有列出，建议补到动作与 vitest。

### WPS-22 SUGGESTION：前端工程的几处可执行细节

- 原型的 `devDependencies` 含 `playwright-core`，不在 D2 栈内。T16 迁入时应写明去掉，以符合“前端依赖只取 D2 列出的栈及其测试工具”。
- T16 的 `grep -r "mock" web/dist/assets` 太宽，第三方库文本里可能含 `mock`。建议在假数据模块里放一个唯一标记字符串再 grep。
- `make web` 会把 `index.html` 拷进 `internal/webui/dist`，之后 T05 的“占位页”用例在本地就会失败。建议 `webui` 的处理逻辑接受注入的 `fs.FS`，用例不依赖工作区里的构建产物。

## 覆盖缺口与限制

- 未运行任何测试或构建。所有判断来自读代码与计划文字。
- 前端（T16–T18）只核对了动作与设计条目的对应、原型的依赖与构建配置，没有逐组件核对原型实现。
- 端到端（T22）六组的平台差异（Windows socket、ptye2e 辅助）只按计划文字核对，没有读 `test/ptye2e` 辅助代码。
- `suga-verify` 工作流模板、gofer job 参数未核对（属外部工具）。

## 结论

**BLOCKED**。

- `CORE_BLOCKING` 2 条：WPS-1（`runReturned` 顺序导致消息被收下后丢失）、WPS-2（新建网页会话缺 `setDispatch`）。
- `CORE_CORRECTIVE` 10 条：WPS-3 至 WPS-12，其中 `user_visible_effect: true` 的是 WPS-6、7、8、11。
- SUGGESTION 10 条：WPS-13 至 WPS-22。

R9S-1 的短锁写法本身已正确转成任务：放到 `Session.Run` 的实际调用顺序里不卡死，反向验证也能失败。阻塞项都在它周边的收尾与工厂写法上。两条 `CORE_BLOCKING` 的修法都只需在计划文字层面补写，不涉及设计变更。

## 剩余风险与后续

- 设计 1.0/1.1 是未复核修订（计划“风险”W-1）。本轮按代码核对了 T10–T14 的回调与锁写法，除上述发现外与 `internal/host` 的实际顺序相符。
- “收尾窗口内被拒”的时间窗包括下一回合的 UserPromptSubmit hook 与首条命名（R9S-1 已说明），hook 慢时用户会多次看到 `input_busy`。这是设计接受的行为，实施后宜在端到端里观察。
- R9S-6 的“按会话排队的行显示为 `started`”仍然存在（设计接受）：循环已取到投递、即将开回合时发送，返回 `started`，但要等那个回合结束才运行。页面应以 State 的阶段为准显示。

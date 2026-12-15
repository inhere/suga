<!-- template_id: review; template_version: 1.2.0 -->
# suga web 一期实施计划 Draft 0.2 评审：spec（可执行性与正确性）轴第 2 轮（闭合轮）

## 评审目标与范围

- 目标: [suga web 一期实施计划](../../plans/2026-12-14-suga-web-plan.md)。候选身份：Git root `inhere-tools/suga`，candidate commit `b3eee19d`，subject path [docs/plans/2026-12-14-suga-web-plan.md](../../plans/2026-12-14-suga-web-plan.md)。
- 修订版本: Draft 0.2（上轮 Draft 0.1，`09bfb52e`）。
- 评审者: Claude（spec 轴独立子 agent，只读；未参与 0.1/0.2 的编写与修订）。
- 日期: 2026-12-14
- 轴：spec，第 2 轮，闭合轮。按任务书只做三件事：
  - 逐条核对上轮 WPS-1 至 WPS-12 是否真正闭合；
  - 走查 0.2 新增内容，只报会导致错误行为或无法执行的问题；
  - 对新增问题分级。
- 排除项:
  - 不重新全面评审；未变章节沿用第 1 轮结论；
  - 设计已定事项不重开（D1–D13、R9S-1 的接受、W-5 已记录的设计文字更正）；
  - 规范与治理面归 standards 轴（第 1 轮 [standards 报告](plan-standards-review.md) PASS）；
  - review ledger 由主 Agent 维护。

## 输入与方法

- 依据：
  - 第 1 轮 [spec 报告](plan-spec-review.md)（BLOCKED：WPS-1、WPS-2）；
  - [suga web 设计](../../design/2026-12-11-suga-web-design.md) Approved 1.1；
  - 计划 0.2 修订记录中逐条的处理说明。
- 方法：
  - 读 `git diff 09bfb52e..b3eee19d -- docs/plans/2026-12-14-suga-web-plan.md`，再读“接口”“风险”节与 T04–T14 全文；
  - 每一条修法都回到 HEAD 代码核对调用顺序与标识符，不采信计划自述。
- 实际读过的代码：
  - `internal/host`：`loop.go`（`Run`、`loop`、`turns`、`exit`、`leave`）、`close.go`（`Close`、`closeNow`、`exitWarnings`）、`run_turn.go`（`runTurns`、`runOne` 步骤 6–21）、`state.go`（`emitState`、`snapshot`）、`frontend.go`（Phase 常量）、`open_options.go`（`Hooks` 类型）、`register.go`、`steer.go`；
  - `internal/cli`：`run.go:150-357`（续接沿用顺序、`openSession` 包级变量、`wiringOptions`）、`agent_flag.go`（`applyAgent`、`resumeAgent`、`setDispatch`、`loadDispatchable`）、`cwdcheck.go:52-97`、`trace.go:85-185`、`agent_test.go:31-50`、`commands_test.go:240-320`、`sessions_test.go`；
  - `internal/wiring`：`subagent_def.go`（`wireDispatch`）、`builtin_agents.go`（`EnsureBuiltinAgents`）、`runtime_build.go:220-250`（`configuredModelOptions`）；
  - `internal/personal`：`undo.go:325-366`（`ResolveSessionID`、`ErrSessionPrefixAmbiguous`）、`shortname.go`、`hold.go:25-80`、`trace.go:85-111`（`WriteTrace`）、`store/store.go:270-305`（`OpenReadOnly`）；
  - `internal/config`：`SwitchableModelSpecs`、`ReadProviders`、`ReadModelSettings`；
  - 解析 `inspect trace --json` 的调用方：`test/ptye2e/smoke_helpers_test.go:171`、`test/ptye2e/chat_model_test.go:158`、`scripts/acpprobe/acp_probe.py:243`、`:341`。
- 规范：已按 idevstd 加载 review 任务包（release 1.6.0，hash 已核对）；分级口径按任务书与评审报告合同。
- 不跑测试，不改其他文件。

## 验收标准

- WPS-1 至 WPS-12 的修法在 HEAD 代码的实际调用顺序下成立，且没有引入新的卡死、丢消息或不可执行步骤。
- 0.2 新增内容（两个 ctx 的划分、`carryResumeModel`/`carryAgent` 拆分与基线用例、`ResolveSessionSelector`、`ErrNoStore`、`--json` 的 issues 行、`qMu` 共锁）照写能实施，并得到预期结果。
- 分级：BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY 才是 `CORE_BLOCKING`；需更正的为 `CORE_CORRECTIVE`，并标 `user_visible_effect`；其余为 SUGGESTION。

## 上轮发现闭合核对

| 上轮 ID | 0.2 处理位置 | 结论 | 核对依据 |
|---|---|---|---|
| WPS-1 | 风险 R9S-1 行；T11 动作 4；T13 动作 3–5 与验证 | 闭合 | 见下文“WPS-1 时序核对” |
| WPS-2 | T10 动作 1 与验证；接口节 `carryAgent` | 闭合 | 见下文“WPS-2 核对” |
| WPS-3 | T11 验证；T14 动作 4；风险 W-5 | 闭合 | 回合 N 的 `TurnInputEnded` 置 wrapping 后，`runTurns` 取 follow_up 进 `runOne`。步骤 6 的同步 `hooks.Call(UserPromptSubmit)`（`run_turn.go:144-152`）在 `BeginTurn`/`TurnStarted`（`:167-177`）之前，阻塞期间 wrapping 一直为真，发送得 `input_busy`，可以构造出来。`Hooks` 是接口 `sugahooks.Client`（`open_options.go:101`、`hooks.go:95`），测试可自建替身；T05 只在非测试代码禁止 import `internal/hooks` |
| WPS-4 | T14 验证；T22 验证；风险 W-5 | 闭合 | 去掉网页一侧的 `Claim` 后，网页续接终端正托管的会话：从 `ClaimError`（409 `host_changed`）落到 `HoldLock` 的 `ErrSessionLocked`（409 `session_busy`），`Takeover` 也不再生效。反向验证能失败 |
| WPS-5 | 接口节 `NewServer`/`Serve` 注释；T05、T07 动作 3；T13 动作 1、5 | 闭合 | 见下文“两个 ctx” |
| WPS-6 | 接口节 `Deps.OpenStore` 与 `ErrNoStore`；T06 动作 5；T07 动作 1 | 闭合 | `OpenReadOnly` 对缺文件返回 `fmt.Errorf("open store read-only: %w", err)`（`store.go:279-281`），`errors.Is(err, fs.ErrNotExist)` 成立；“未初始化”明确按 500 返回原文 |
| WPS-7 | T04 动作 3 与验证 | 形状已定；连带一处既有用例未列出，见 WPS2-1 | `WriteTrace` 的 JSONL 里已有 `kind:"plan"` 这类非事件行（`trace.go:88-92`），末尾追加 `kind:"issues"` 行与之同构 |
| WPS-8 | 接口节 `ResolveSessionSelector`；T06 动作 6；T07 动作 1、4 | 闭合 | `ResolveSessionID` 对 0 匹配返回包着 `store.ErrSessionNotFound` 的错误（`undo.go:357-359`），据此回退到短名可以实现；短名在会话 meta 的 `short_name`（`shortname.go:13`、`store.Session.Meta`）；`inspect trace --web` 明确不扩展 |
| WPS-9 | T07 动作 2 与验证 | 闭合 | `openBrowser` 现为普通函数（`trace.go:171`），改为包级变量后可替换 |
| WPS-10 | T02、T07、T21 验证 | 闭合 | `TestSessionOriginHelpers`（`gc_retention_test.go:140`）、`TestOriginWanted`（`sessions_test.go:320`）、`TestSessionsOriginDefault`（`:285`）、`TestNoFrontendImports`/`TestNoChatTransitiveDependency`（`layering_test.go:29`、`:41`）都存在；T21 的 grep 已排除 `_test.go` |
| WPS-11 | T11 动作 4；T12 动作 1 与验证；T14 动作 4 | 闭合 | `TurnEnded` 只写日志，流里的 `turn_end` 只来自 `Event(EventTurnEnd)`，并有“恰好一条”用例 |
| WPS-12 | 接口节两个函数；T09 动作 1–2 | 闭合 | 见下文“WPS-2 核对”中的 chat 顺序 |

### WPS-1 时序核对

`Run` 的出口分两类，0.2 的两处补法各覆盖一类。

1. `Run` 不关会话就返回。共四条路径：
   - 被接管：`turns` 中 `endErr` 为 `TakenOverError`（`loop.go:363-367`），或 `Inbox.Next` 返回错误时 `endErr` 非空（`:315-318`）；
   - 其他错误：没有 `ExitPending` 时 `leave` 直接返回 err（`:389-395`）；
   - `BeginTurn` 失败（`run_turn.go:169-172`）；
   - 会话 ctx 结束（Step 14，`:214-218`）。

   这四条路径上 `closeNow`（含 `exitWarnings` 与 SessionEnd hook，`close.go:83-88`）都在 `Run` 返回之后，由 web 的 `Session.Close` 触发。0.2 把 `runReturned()` 放在“`Run` 返回后第一步”，`closed` 在 `closeNow` 开始前就已置位，此后发送一律得 `host_changed`。这与 SessionEnd hook 和 `ExitStep(StepCloseInput)`（`close.go:95`）的先后无关。

2. `Run` 自己跑完 `closeNow` 才返回（`exit()`/`leave()` 调 `Close`，`loop.go:380-395`）。触发条件只有三种：
   - `BeforeRead` 返回 false；
   - `Inbox.Next` 因 `BeginExit` 无输入；
   - Step 19 的 `Outcome.Exited || ExitPending()`（`run_turn.go:250-253`）。

   这三种都只在 web 自己调用 `Session.Close` 之后出现：web 前端的 `Intercept` 不返回 Quit，`InputError` 只在 `webInput` 被 `ExitStep(StepCloseInput)` 关闭后触发。0.2 要求 web 自己发起的 `Close`（空闲释放、服务退出）先 `beginClose()`。所以第 2 类出口里的 SessionEnd hook 执行期间，`closed` 也已为真。

3. 回合中发起的关闭不会卡死。`Close` 在有回合时只做标记，然后 `turn.exit()`（`close.go:44-55`）。`beginClose` 只短暂持 `inMu`，不跨任何宿主回调。`runReturned` 在 `Run` 返回之后执行，此时循环 goroutine 已不再回调。这两处都不改变第 1 轮已核实的“`inMu` 不跨回调持有”。

4. 反向验证能失败：
   - T13 的“把 `runReturned()` 挪回最后并去掉 `beginClose()`”覆盖两条用例：被接管走第 1 类出口，服务退出走第 2 类出口；
   - 去掉后，hook 执行期间 `closed=false`、`turn=nil`；接管情形 wrapping 也为 false，发送得 `started`，用例失败。

5. 残留窗口：第 1 类出口里，从循环决定返回到 `runReturned()` 执行之间，只隔几条语句。如果恰在其间发送，该行会进 `webInput`，但随后 `closeNow` 的 `ExitCounts` 会把它计入退出告警（`close.go:131-139`），不会被静默丢弃。这不构成阻断，见 WPS2-2。

### WPS-2 核对

- 新建网页会话的 `personalOptions` 中 `ResumeID`、`SessionID` 都为空，所以：
  - `carryAgent` 里 `applyAgent` 的 `resumeAgent` 直接返回（`agent_flag.go:153-158`）；
  - `Agent==""` 时 `applyAgent` 不改选项（`:191-193`）；
  - 随后 `setDispatch(req.Cwd)` 按 cwd 加载可派发定义，并写入 `o.agent.Dispatch`（`:125-140`）。
- `wiringOptions` 把 `o.agent` 原样传给 `wiring.Options.Agent`（`run.go:343`）。`wireDispatch` 按每个 runtime 设置 `tool.SetDefinitions`（`subagent_def.go:124-135`），不是进程级单例，所以两个目录的网页会话互不串。
- `EnsureBuiltinAgents` 按 SUGA_HOME 只释放一次（`builtin_agents.go:43`），多次调用无副作用。
- chat 一侧（WPS-12）：
  - 现顺序为模型沿用（`run.go:169-182`）→ `effectiveWorkspace`/`guardResumeCwd`（`:188-198`）→ 再取 `effectiveWorkspace` → `applyAgent` → `setDispatch`（`:201-213`）；
  - 拆成 `carryResumeModel`（守卫前）与 `carryAgent`（守卫后）后，调用位置一一对应，chat 行为不变；`mode == "chat"` 的判断留在调用方。
- 基线用例的驱动方式与现有 `agentOpen`（`agent_test.go:33-50`）同构：替换 `openSession`（`run.go:334`）返回哨兵错误，捕获 `SessionSpec.Options`。在基线提交上无需新函数即可编译。

### 两个 ctx

- `WithCancel(WithoutCancel(ctx))` 让会话基础 ctx 不随命令 ctx（`signal.NotifyContext`）取消。`host.Open` 派生的 `hostedCtx` 不会因第一次 Ctrl-C 结束，Step 14 的 Interrupted 分支（`run_turn.go:214`）只在 10s 超时后基础 ctx 被取消时才可能触发。
- 服务退出时回合中的会话走 `beginClose` → `Close`：`turn.exit()` 取消该回合，Step 19 退出。T13 的“cancelled 而非 Interrupted”用例可以构造。
- 第二次 Ctrl-C：`signal.NotifyContext` 的 ctx 取消后，其信号登记仍在，信号不会恢复为默认的终止行为。T07 另登记的 `os.Interrupt` 通道也能收到第二次信号，两段退出可以实现。

### `qMu` 共锁

- `FollowUps` 在宿主里只用于 `State.Queue.FollowUp`（`state.go:68`），把未读行并入它只影响显示，不会让循环误以为有 follow_up 可取。
- `emitState` 通过 `emitMu` 防重入，`State` 回调不拿 `inMu`（`state.go:18-38`）。计划要求 `NotifyQueue` 在锁外调用，锁顺序 `inMu` → `qMu` 不会反转。

## 发现

### WPS2-1 [LOW] CORE_CORRECTIVE（user_visible_effect: false）：`--json` 末尾问题行会让既有用例 `TestTraceCommand/turn_filter_with_json` 失败，T04 没有列出这处更新

- 证据:
  - T04 动作 3（计划第 322 行）要求 `--json` 末尾总是追加一行 `kind:"issues"`（无问题也输出），验证写“JSON 前 N 行与改动前逐行相同”。
  - 既有用例 `internal/cli/commands_test.go:258-264` 断言 `inspect trace trace-s1 --turn t2 --json` 的输出**恰好 1 行**，且该行是 denial 事件。denial 属于设计“问题与错误”1 的七类之一，所以追加的问题行 `total` 为 1。改动后该用例得到 2 行而失败。
  - T04 的“文件”只列了 `trace.go` 与新增的 `trace_issues_test.go`，没有 `commands_test.go`。实施者会在 W1 末的 `go test ./internal/cli/` 遇到红测试，并且计划没说这次断言修改属于预期。
  - 同类穷尽：仓库里解析 `inspect trace --json` 的其他位置都按 `kind`/`attrs` 过滤，不受影响：
    - `internal/cli/commands_test.go:311-318`；
    - `test/ptye2e/smoke_helpers_test.go:171-186` 的 `traceEvents`（会把问题行收进事件列表，80 处调用方都按 kind 查找）；
    - `test/ptye2e/chat_model_test.go:158-166`；
    - `scripts/acpprobe/acp_probe.py:243-252`、`:341-355`。
- 影响: 不改变用户可见结果（JSONL 形状设计已定，CHANGELOG 已列入 T23），但会出现“按计划实施却需要改既有断言”的情形。计划的 fail-closed 只给 T09 定了“改断言即停”，这里会让实施者自行判断，增加一次停顿或无记录的断言修改。
- 建议: T04“文件”加入 `internal/cli/commands_test.go`，验证写明把该子用例改为：第 1 行为 denial、末行 `kind:"issues"` 且 `total:1`；同时把该子用例名加到 T04 的 `-run`。

### WPS2-2 SUGGESTION：在 T13 注释里写明 `runReturned` 之前的残留窗口

- 证据: 见上文“WPS-1 时序核对”第 5 点。空闲会话被接管时，`Inbox.Next` 返回错误（`loop.go:315-318`），到跑 `Run` 的 goroutine 执行 `runReturned()` 之间，发送仍可能得 `started`。该行由 `ExitCounts` 计入退出告警（`close.go:131-139`），不会被静默丢弃。
- 影响: 极小概率下，页面先显示“已开始”，随后显示退出告警。
- 建议: T13 动作 3 加一句注释说明这个窗口与它的兜底（退出告警），不需要加机制。

### WPS2-3 SUGGESTION：空闲释放的判定与 `beginClose()` 之间没有复核

- 证据: T13 动作 4 是先按 State idle、无待答项、无订阅流判定空闲，再到“表锁内标释放中 → 锁外 `beginClose()` → `Session.Close`”。在判定之后、`beginClose()` 之前，可能有两种输入到达：
  - 一次无流的 HTTP 发送（页面 `document.hidden` 时断流，T16 动作 4）；
  - 一次 `suga send` 投递（不经 `inMu`）。

  这时循环会开一个回合，随后的 `Session.Close` 会取消它（`close.go:44-55`）。
- 影响: 小概率下，30 分钟空闲后恰好在检查时刻送达的消息，回合被取消（有 `turn_end` cancelled 与退出告警，不静默）。
- 建议: 让 `beginClose()` 在 `inMu` 内同时检查 `turn`/`wrapping`，不空闲就返回 false 并放弃本次释放；或者标释放中后，用 `Frontend.State` 复核一次阶段仍为 idle。

### WPS2-4 SUGGESTION：T07 的“运行回合数替身”没写注入点

- 证据: T07 验证要“运行回合数替身为 1”。但 `Server.RunningTurns()` 是具体类型上的方法，T13 之前恒为 0（接口节第 265 行），`internal/cli` 测试无法直接替换它。
- 建议: 写明 `web.go` 用包级变量（例如 `var runningTurns = (*web.Server).RunningTurns`）读取运行数，测试替换它，与 `openBrowser`、interrupt 通道的做法一致。

### WPS2-5 SUGGESTION：T09 基线用例需让会话的记录目录与进程 cwd 一致

- 证据: 基线用例经 `RunWithArgs("chat","--resume",…)` 运行，stdin 为 `strings.Reader`，非终端。会话记录的 cwd 与进程 cwd 不同时，`guardResumeCwd` 在非交互下直接报错（`cwdcheck.go:75-83`），用例在 `openSession` 替身之前就失败。
- 影响: 用例会在基线提交上不通过，触发 T09 的 fail-closed“停，修用例”，多一次往返。
- 建议: T09 动作 1 写明：建会话时把 cwd 设为测试 workspace（与 `setupAddDirsRun` 的工作目录相同），或者在测试里 chdir 到会话目录。

## 覆盖缺口与限制

- 闭合轮只读 0.1→0.2 的 diff 与相关任务全文；前端（T16–T18）、构建（T19）、fixture（T20）、端到端（T22）的变更只核对了与 WPS 修法、WPG 修法相关的文字，未重新逐组件核对。
- 未运行任何测试或构建，所有判断来自读代码与计划文字。
- `signal.NotifyContext` 在 Windows 控制台下第二次 Ctrl-C 的投递只按 Go 标准库语义判断，没有实测；T22 的 `TestWebCtrlC` 在两平台运行，可以覆盖。
- SR1301 安全核对（只看 0.2 变更面）：
  - 鉴权：已核对，T05 未变，token/Host/Origin 用例与反向验证仍在；
  - 注入防护：已核对，T02 的 `IN` 按 `?` 占位、以参数传入，并有含引号 id 的用例；
  - 秘密不进日志：已核对，T05、T07 要求打印地址与日志不含 token；
  - 入参校验：已核对，T14 的 mode、text 上限，T12 的 Options 校验未变；
  - 资源归属：已核对，接管只对空闲 chat/web，ACP 拒绝（T15）。`ResolveSessionSelector` 只读本机 store，不适用越权。

## 结论

**PASS**。

- WPS-1 至 WPS-12 全部闭合：
  - WPS-1：`runReturned()` 前移，加上 web 自发关闭前的 `beginClose()`，覆盖 `Run` 的两类出口，SessionEnd hook 期间的发送一律得 `host_changed`，且不引入新的锁重入；
  - WPS-2：新建与续接都经 `carryAgent` 调 `setDispatch`，按 runtime 生效。
- 本轮 `CORE_BLOCKING` 0 条。
- `CORE_CORRECTIVE` 1 条：WPS2-1，`user_visible_effect: false`，不触发纠正确认轮，修订时直接写入即可。
- SUGGESTION 4 条：WPS2-2 至 WPS2-5。

## 剩余风险与后续

- 计划可进入人工计划 Gate。按 review ledger schema 2.2.0，本轮无开放 `CORE_BLOCKING`，也没有 `user_visible_effect: true` 的纠正项，不再开新一轮。如果按 WPS2-1 修订，按“未复核修订”披露。
- WPS2-2、WPS2-3 是两个都有退出告警或 cancelled 兜底的小概率窗口。实施后宜在 T13 用例或端到端里观察一次。
- 第 1 轮“剩余风险”里的两项仍然存在，均为设计已接受的行为：
  - UserPromptSubmit hook 慢时，收尾窗口内用户会多次看到 `input_busy`；
  - R9S-6：按会话排队的行显示为 `started`。

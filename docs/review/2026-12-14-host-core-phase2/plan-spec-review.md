# 宿主核心二期实施计划 spec 轴评审（第 1 轮）

- 对象：`docs/plans/2026-12-14-session-host-core-phase2-plan.md`，Draft 0.1（提交 9706e8d6）。
- 依据：`docs/design/2026-12-14-session-host-core-phase2-design.md`，Approved 0.3（提交 e7f4cefb）。
- 轴：Spec / Executability。只读评审，不扩大设计范围。
- 方法：计划每个任务的文件、动作、验证命令逐条回到代码对照：
  - `internal/chat`：`chat.go`、`frontend.go`、`ask.go`、`chat_loop.go`、`chat_turn.go`、`hooks_gate.go`、`i18n.go` 及测试；
  - `internal/host`：`open_options.go`、`session.go`、`close.go`、`inbox.go`、`frontend.go`、`testhelp_test.go`、`layering_test.go`；
  - `internal/wiring`：`runtime_options.go`、`cli_mcp.go`；`internal/hooks/hooks.go`；
  - `internal/cli`：`run.go`、`chat.go`、`agent_flag.go`、`agent_test.go`、`worker_entry_test.go`、`main_test.go`；
  - `test/ptye2e`：测试名、`buildSuga`、`terminate_*_test.go`。

## 结论

**BLOCKED**：1 项 CORE_BLOCKING（P2S-1），另有 11 项 CORE_CORRECTIVE、7 项 SUGGESTION。

对评审重点的简答：

1. 覆盖：D1–D10 在可追溯表里都有归属。漏项有三类：
   - 反向验证表中有 3 项没分到任何任务（P2S-9）；
   - D10 与 State 的部分字段没有对应验证（P2S-8、P2S-9）；
   - `SessionSpec.Dir` 的 agent 定义加载只改了一半（P2S-7）。
2. 中间态：
   - T04 装门不会重复：chat 在同一任务里删掉 `chat.go:229-235` 的自装，`suga run` 不传 hooks（`cli/run.go:653-666`），ACP 不传 `SetCallRewriter`。
   - 但 T04 让宿主 asker 调 `Frontend.Ask`，chat 的 `termFrontend.Ask` 现在永远返回 `ErrCannotAsk`，计划没有接上，终端审批会全部变成拒绝（P2S-1）。
   - T05 改 `Inbox.Next` 对旧循环兼容：旧循环在 `Interrupted` 时清 `state.waiting`（`chat_loop.go:28-29`），并在 `chat_loop.go:248` 并入 `Lost`。
3. 接口：大体可实现。有歧义的地方：
   - `ExitHooks` 的新形状、`Session.Start` 的归属没定（P2S-2、P2S-3）；
   - run 模式下 hooks/idle 的取舍没写（P2S-5）；
   - `openCLI` 测试接缝会失效（P2S-4）。
4. 验证命令：
   - T03 的 ptye2e 正则匹配不到任何实际场景（P2S-6）；
   - T02、T04 的包测试范围不够（P2S-10、P2S-11）；
   - Windows 基线回放用 `git archive` 有已知 CRLF 漏检（P2S-12）。
5. T08：同进程开两个非 chat 会话可行（非 chat 种类分配空闲槽，`host/session.go:253-254`；ACP 已在一个进程里开多个 runtime）。但有三处要写清（P2S-13）：
   - 测试前端没法复用 host 包的 `_test.go`；
   - hooks 是全局配置，做不到“每个目录各放一个 hook”；
   - hook 命令要能在 Windows 上跑。

## 发现

### P2S-1 CORE_BLOCKING：T04 没有把 chat 的 `Frontend.Ask` 接到 `chatAsker`，切换后终端审批全部变成拒绝

证据：

- 计划 T04 动作 2（plan:234）：宿主 asker 在 `CanAsk` 为 true 时“调 `Frontend.Ask`”。T04 的文件清单只有 `internal/chat/chat.go`（plan:231），动作是“删除自己的绑定与装门”。
- `internal/chat/frontend.go:26-27`：`termFrontend.asker` 字段没有任何赋值点（`grep` 全包，只在 `:148,151` 读）。
- `internal/chat/frontend.go:146-152`：`asker == nil` 时返回 `tools.ErrCannotAsk`。
- 现在真正答题的是 `chatAsker`：`chat.go:437-440` 把它直接 `Bind` 到 runtime 的 `BindableAsker`，不经 `termFrontend`。
- `chatAsker` 依赖 `inputSource` 与 `render`，这两样在 `host.Open` 之后才建（`chat.go:318,406`）。宿主在 `Open` 时就绑定了，chat 必须在 `front.bind` 时补上 asker。`CanAsk` 闭包在 `inputSource` 建好之前要返回 false。

影响：

- 照计划做，T04 合并后有终端的 chat 里每个需要确认的工具调用都会收到 `ErrCannotAsk`，按拒绝处理。
- 这是安全边界上的可见行为回退：审批从“问人”变成“全部拒绝”。
- T04 列出的 `chat_approval_test.go` ptye2e 会失败，任务按计划无法完成。

建议：

- T04 文件清单加入 `internal/chat/frontend.go`。动作写明：
  - `termFrontend` 在 `bind` 时持有 `chatAsker`；对 `asker` 字段的读写加 `mu`，因为 `Ask` 来自工具 goroutine；
  - `OpenOptions.CanAsk` 传一个闭包，在 `inputSource` 为 nil 时返回 false，否则调用 `chatAsker.CanAsk`（`ask.go:27-37`）；
  - 删掉 `chat.go:436-440` 的 `Bind` 与 `:446-449` 的解绑。
- T04 验证加一条宿主测试：绑定后 `Frontend.Ask` 被调用，且带 `ID`。
- T04 验证加 ptye2e `TestChatApproval`（有终端时能答 y/n）的正向断言。

### P2S-2 CORE_CORRECTIVE：`Session.Run` 下 `Session.Start` 由谁调用、首回合如何拿到 SessionStart 上下文没有写

证据：

- `host/session.go:407-428`：`Start` 执行 SessionStart、建后台 Stop，并返回 `startContext`。
- chat 现在在 Banner 之前调用 `Start`，返回值放进 `pendingContext`（`chat.go:489-492`）。
- 设计把 SessionStart/End 归给宿主（设计:153），把 SessionStart 上下文进首回合列为基线 6（设计:313）。
- 计划的 `LoopFront` 与 `Session.Run` 签名（plan:116-134）没有这一步，T06 与 T07 都没提。

影响：

- 如果 `Run` 内部调用 `Start`，SessionStart 的提示会从 Banner 之前移到之后，终端输出顺序会变。
- 如果 chat 仍自己调用，宿主回合驱动要从 `s.startContext` 取上下文，不能再靠前端的 `pendingContext`。
- 两种实现都可能出现，基线 6 只断言上下文进了首回合，测不出提示顺序。

建议：在接口一节写明“前端在 `Run` 之前调用 `Start`（chat 保持 Banner 之前）；`Run` 首回合的 hook 上下文从 `startContext` 起算”，或者写明另一种取舍。T06 宿主测试加一条：未调用 `Start` 时 `Run` 怎么处理。

### P2S-3 CORE_CORRECTIVE：退出告警计数迁入宿主后，`ExitHooks` 的新形状与改动任务没有定

证据：

- `host/open_options.go:109-118`：现在的 `ExitHooks` 有三个方法：`ExitCounts() (followUps, steersDropped, localPending)`、`ExitLostReply()`、`ExitStep`。
- `close.go:121-148` 用它们出告警。
- 设计“退出”一节（设计:289）：丢弃的插话数与 lost reply 由宿主计数，前端经 `ExitHooks` 只报告自己的排队数。
- 计划接口一节（plan:113-187）没有 `ExitHooks` 的新签名。
- T07 动作 3（plan:267）删除 chat 里“退出计数中的丢弃插话与 lost reply”，但没有任务改 `close.go` 的 `exitWarnings`。T06 的文件清单也不含 `close.go`（plan:255）。

影响：

- T07 删掉 chat 的计数后，宿主没有对应来源，告警会丢。基线 10 要求“插话计入退出告警”。
- 如果 T06 就改 `exitWarnings`，T06 时 chat 仍走旧循环，可能出现重复计数或漏数。

建议：

- 接口一节写出新的 `ExitHooks`，例如 `ExitCounts() (followUps int, localPending bool)`，`ExitLostReply` 移除或改由宿主实现。
- 指定由 T06 还是 T07 改 `close.go`。
- 写明 T06 中间态的计数规则：宿主计数器只由 `Session.Run` 驱动；旧循环下为 0，告警仍来自 chat。

### P2S-4 CORE_CORRECTIVE：T03 让 GR110 分发测试依赖的 `openCLI` 接缝失效

证据：

- `cli/run.go:347-348`：`var openCLI = wiring.OpenCLI` 是测试接缝。
- `cli/agent_test.go:36-41` 与 `cli/worker_entry_test.go:24-31,39` 用它截获 `wiring.Options`，并断言 `ErrIs(err, errStop)`。
- T03（plan:218-226）把 `openCLI` 收进 `wiring.OpenSession`。cli 再也不调用这个变量，这些测试会真的去开 runtime，`errStop` 断言失败。
- T03 的完成标准只写“`go test ./internal/cli/` 通过（含现有 chat/run 分发测试，GR110）”。

影响：实施者要么改测试，可能削弱 GR110 截获，要么临时另造接缝。计划没有给出选择，容易出现不一致或削弱的实现。

建议：T03 写明接缝改为 `var openSession = wiring.OpenSession`，截获 `SessionSpec.Options`；`agent_test.go`、`worker_entry_test.go` 只改接缝，断言内容不变。

### P2S-5 CORE_CORRECTIVE：`OpenSession` 在 run 模式下是否创建 hooks、读空闲设置、建模型列表没有写

证据：

- 现在只有 chat 创建 hooks 客户端、读空闲设置（`cli/chat.go:22-29`）。`suga run` 的 `host.Open` 不带 hooks（`cli/run.go:653-666`）。
- 计划 T03 动作 1（plan:220）把“`cli/chat.go` 的 hooks 客户端、空闲设置、模型列表收进 `OpenSession`”，没有按 `Mode` 区分。`SessionSpec.Mode` 的注释也只写了取值（plan:169）。

影响：

- 如果 run 也调用 `sugahooks.New()` 与 `appconfig.ReadIdleSettings()`，hooks 或 idle 配置写错时 `suga run` 会启动失败。现在 run 不读这些配置，这是 run 的行为变化，违反 D7/Q1“run 只换组装入口”。
- 唤醒通道的条件（plan:177“仅 chat 且 wake_on_exit”）写了，hooks/idle 没写。

建议：`Session` 结构体注释写明 `Hooks`、`Idle`、`Models` 只在 `Mode=="chat"` 时填，run 为零值。T03 加一条单测：run 模式在 hooks 配置非法时仍能打开。

### P2S-6 CORE_CORRECTIVE：T03 的 ptye2e 正则实际只匹配一个空辅助用例

证据：

- 计划 T03 验证（plan:225）：`-run 'TestChatSmoke|TestRun|TestHostChar'`。
- `test/ptye2e` 实际的测试名：
  - `TestChatPTYSmoke*`，`TestChatSmoke` 匹配不到；
  - 没有以 `TestRun` 开头的用例；
  - 一期特征用例叫 `TestChatHostChar*`（`chat_host_char_test.go:154-519`），不含子串 `TestHostChar`；
  - `TestHostChar` 只匹配 `TestHostCharHookHelper`（`:53`），它是 hook 辅助进程，不设环境变量时直接返回。
- T01 的 `-run 'TestHostChar2'`（plan:200）也要求新用例必须以 `TestHostChar2` 开头，而现有命名惯例是 `TestChatHostChar*`。

影响：T03 的组装迁移在 ptye2e 层没有任何回归验证，到波次 A 末才跑全量。T01 的新用例如果按惯例命名，回放命令也会空跑并显示 ok。

建议：

- T03 改为 `-run 'TestChatPTYSmoke|TestChatHostChar|TestHostChar2'`，并加一条 run 的 ptye2e 或分发用例。
- T01 明确新用例的前缀，让回放正则必然命中；完成标准要求回放输出里出现被执行的用例名，不能只看 ok。

### P2S-7 CORE_CORRECTIVE：agent 定义按会话目录加载只改了 `applyAgent`，漏了设计引用的 `setDispatch`；`Dir` 非空时由谁加载也没写

证据：

- 设计缺口表引用 `cli/agent_flag.go:129-133`（设计:39），那是 `setDispatch` 的 `effectiveWorkspace()`。
- `applyAgent` 的 `effectiveWorkspace()` 在 `:201`。
- 计划 T03 动作 3（plan:222）只写“`applyAgent` 的目录来源改为参数”。
- 设计（设计:245）：`SessionSpec.Dir` 非空时 agent 定义按 `Dir` 加载。计划的 `OpenSession` 把 agent 定义当作调用方传入的 `Options`（plan:170），没写 `Dir` 非空时由谁按 `Dir` 加载。T08 也不验证这一项。

影响：可派发的 agent 定义仍按进程目录加载，非 cli 使用方无法让项目级 agent 定义跟随会话目录，和设计不一致。

建议：T03 动作 3 改为“`applyAgent` 与 `setDispatch` 都接收目录参数”，并写明 `Dir` 非空的使用方自行用 `Dir` 调用 agent 定义的加载入口。T08 加一条断言：A 的项目 agent 定义只出现在 A 的派发列表里。

### P2S-8 CORE_CORRECTIVE：`State` 的验证只覆盖了 phase 序列的一部分，任务顺序也让部分字段在 T05 无法实现

证据：

- 设计 State 一节（设计:237-239）规定了：
  - 发出点：`Start`、`BeginTurn`/`End`、提问进出、Stop 等待开始与结束、`Submit`、投递入队与取走、`NotifyQueue`、任务结束与唤醒、`Close`；
  - `stop_wait` 阶段；
  - `Queue.Steer/FollowUp/Deliveries/Held`；
  - `Session.Title/Cwd`。
- 计划 T05 的验证（plan:249）只有：turn→waiting→turn、回合外提问回到 idle、`Tasks.Running`。
- T05 动作 1 要求 `Queue.FollowUp` 来自前端，但 `LoopFront.FollowUps()` 与 `NotifyQueue` 在 T06 才定义（plan:120,134）。
- `stop_wait` 由 `Session.Run` 持有 Stop 等待后才能知道，同样在 T06 之后。
- T06 的验证清单（plan:257）没有 State 项。

影响：`stop_wait`、队列计数、各发出点、`Title`/`Cwd` 没有验证。web 依赖这些字段，二期的验收会留空。

建议：

- T05 只做不依赖循环的部分，`FollowUp` 在没有 `LoopFront` 时为 0。
- T06 验证加 State 项：`stop_wait` 进出；`Submit`/投递/`NotifyQueue`/任务唤醒/`Close` 各发一次；`Queue` 各计数；`Session.Title` 在命名后更新；`Cwd` 等于 `Dir`。

### P2S-9 CORE_CORRECTIVE：设计反向验证表有 3 项没分到任务，D10 没有验证点

证据：

- 设计反向验证（设计:323）有 13 项。计划各任务的反向验证（plan:212,237,249,257,277）缺 3 项：
  - `SetBusy`（基线 7）：T07 的验证（plan:269）没有反向验证；
  - `CanAsk` 每次调用取值：T04 只有“去掉 `CanAsk` 判断（基线 11 失败）”，这测的是有没有判断，不是“每次调用”还是“绑定时定死”；
  - 取消回合后仍取 follow_up：T06 的反向验证只列了 push、提前返回、Exited 三项（plan:257），测试列表里有这条用例，但没写反向验证。
- D10（`turn_input` 来源）：可追溯表写“T06 宿主测试断言来源”（plan:321），T06 的验证清单（plan:257）没有这一项。
- 设计宿主测试列表中的“宿主解绑 Asker”（设计:320）不在 T04 的验证里（plan:237）。

影响：T09 只“汇总”反向验证表（plan:284）。没有分到任务的项目到最后才补，失败时已经过了对应的合并点。

建议：

- `SetBusy` 的反向验证放 T07，用基线 7 的 ptye2e。
- `CanAsk` 动态的反向验证放 T04：把实现改成绑定时取一次，输入关闭后提问的用例必须失败。
- “取消后 follow_up”的反向验证放 T06。
- T06 加一条断言 `turn_input.Source` 分别为 send、task、stop_hook。
- T04 加一条解绑测试。

### P2S-10 CORE_CORRECTIVE：T02 只跑 `-run 'Workspace|Dir|Approval'`，覆盖不到 `OpenCLI` 改动波及的 wiring 全包

证据：

- T02 改 `OpenCLI` 的工作区来源，并给 `newCLIMCPGate` 加参数（plan:209）。
- `newCLIMCPGate` 现有约 10 个测试调用点：`chat_approver_compat_test.go:17`、`approval_mode_test.go:158,161`、`cli_mcp_test.go:17,132`、`chat_approver_test.go:95`、`approval_table_test.go:141,143`、`tool_visibility_test.go:25`。
- `OpenCLI` 有几十个测试调用点。已有调用方显式传 `Workspace`：`manifest_t10_test.go:49`；生产代码里是 `cli/acp.go:103`，走 `wiring.Open`，不受影响。
- 计划完成标准只要求 focused 与 `go test ./internal/cli/`（plan:213）。

影响：`manifest_t10_test` 这类“传了 `Workspace`、原来被覆盖”的用例改变语义后，失败不会在 T02 暴露。

建议：T02 完成标准加 `go test ./internal/wiring/ ./internal/hooks/` 全包。在进度里记录 `manifest_t10_test.go:49` 在新语义下的结果。

### P2S-11 CORE_CORRECTIVE：T04 的验证不含 `internal/chat` 单测，而 `TestChatApprovalOutcomes` 依赖“无终端时不绑定”

证据：

- `internal/chat/chat_approval_test.go:71-77` 自己 `Bind` 一个返回 `ErrAskCancelled` 的 asker，并把它作为 `Options.Asker` 传入。注释写的是“stdin is not a terminal, so Run leaves this test binding in place”，断言“已取消”。
- T04 后宿主在 `Open` 时把自己的 asker 绑上去，覆盖测试的绑定；非终端下 `CanAsk` 为 false，结果变成 `ErrCannotAsk`，断言会失败。
- T04 的验证只有 host 包与 ptye2e（plan:237）。
- 另外 `internal/chat/hooks_multi_test.go:234` 也调用 `newToolGate`，T04 只写了迁移 `hooks_gate*_test.go`。

影响：T04 合并时 chat 单测是红的；或者实施者为了通过而改断言，没有判断这是不是行为变化。

建议：T04 验证加 `go test ./internal/chat/`，并写明：

- 该用例改为不传 `Options.Asker`，或者经测试前端给 `CanAsk=true` 的路径。“问题被取消只结束本回合”的断言保持不变；
- `hooks_multi_test.go:234` 随门迁到 host 或改用宿主装门。

### P2S-12 CORE_CORRECTIVE：Windows 基线回放用 `git archive`，会漏掉 CI 上的 CRLF 失败

证据：

- 计划统一约定（plan:92）：`git archive <基线> | tar -x`，两平台同法。
- 工作区既有经验（memory“Windows 验收用 autocrlf clone”）：`git archive` 导出的是 LF 源码，曾漏掉 CI 在 Windows CRLF 检出下的失败。

影响：T01 的“基线两平台通过”在 Windows 上可能是假阳性，T07/T09 的“断言不改再通过”就失去了可信的对照。

建议：Windows 回放改用 `git clone -c core.autocrlf=true` 加 `checkout <基线>`，或者在 `git worktree add` 出来的临时 worktree 里跑。容器端可以保留 `git archive`。

### P2S-13 CORE_CORRECTIVE：T08 在 `internal/cli` 同进程开两个会话可行，但测试前端、hook 配置与平台可移植性没写清

证据：

- 可行性方面：
  - 非 chat 种类在 `Register` 时分配空闲槽（`host/session.go:253-254`），会话锁按会话 ID 分开；
  - cli 的 `TestMain` 统一设了 `SUGA_HOME`（`cli/main_test.go:11-16`）；
  - cli 包没有 `t.Parallel`，`Chdir` 到 C 安全；
  - 多个 cli 测试已用 `httptest` 假模型（例如 `cli/acp_test.go`）。
- 问题：
  - T06 的测试前端放在 `internal/host/testfront_test.go`（plan:255），是 `_test.go`，cli 包不能 import。T08 要自己实现 `LoopFront` 加 `Frontend`，或者直接用 `BeginTurn`/`Turn.Run`，计划没写。
  - hooks 配置是全局的 `hooks.command`/`hooks.commands`（`hooks/hooks.go:218-233`），不能“两个目录各放一个记录 cwd 的 hook”（plan:276）。只能是同一个 hook 命令在两个会话里各自运行，用 `WithDir` 与事件 `cwd` 区分。
  - T09 要求 Windows `go test ./...`（plan:285）。hook 命令要能在 Windows 上执行，可以参照 ptye2e 用测试二进制自身作辅助进程（`TestHostCharHookHelper`）。
  - `SessionSpec.Mode` 与 `Options.ChatMode` 重复（plan:169-170）。T08 用“chat 模式审批”加“非 chat 种类”，要写明 `Kind` 取值与 `ChatMode=true`。

影响：实施者可能按字面去找按目录配置 hook 的机制（没有这种机制），或者写出只在 Linux 能跑的 hook 脚本，T09 在 Windows 上失败。

建议：T08 动作改为：

- 一个全局 hook 命令（测试二进制辅助进程）把 `cwd` 与事件 `cwd` 写到以会话 ID 命名的文件；
- cli 测试内自建最小 `LoopFront`/`Frontend`，或者直接驱动 `Turn`；
- `Kind` 用固定的测试种类字符串，`ChatMode=true`；
- 在 Windows 上也跑 `go test ./internal/cli/ -run TestSessionDir`。

## SUGGESTION

### P2S-14：T04 的“门目录为会话目录”早于 T05 引入 `OpenOptions.Dir`

- 证据：T04 动作 1（plan:233）用会话目录；`Dir` 字段在 T05 动作 4 才接入（plan:248）。
- 建议：T04 的门取 `s.cwd`。现在 `s.cwd` 是 `NewSessionOn` 里的 `os.Getwd()`（`host/session.go:105`），T05 改 `s.cwd` 的来源后，门自动跟随，不用再改门的代码。

### P2S-15：设计要求 `layering_test` 禁止清单加 `internal/web`，计划没有

- 证据：设计:187；`host/layering_test.go:15-24`。
- 建议：放 T04，T04 同时新增 `host → internal/i18n` 依赖。

### P2S-16：迁走的门留下未使用的 i18n 常量

- 证据：`internal/chat/i18n.go:31-38` 的 `modelHook*` 只被 `hooks_gate.go` 使用。
- 影响：迁走后这些常量会被 staticcheck U1000 报出，T09 才发现。
- 建议：T04 一并迁到 host。

### P2S-17：GR104 新文件 ≤1000 行没有写进完成标准

- 证据：设计:324；计划 T07 只写“行数下降”（plan:270）。
- 建议：T06/T07 完成标准加 `wc -l` 检查。

### P2S-18：基线 12（SIGINT）在两平台的送达方式没写

- 证据：
  - unix 的 `terminateChat` 发的是 SIGTERM（`test/ptye2e/terminate_unix_test.go:12-16`）；
  - Windows 靠控制台辅助进程发 CTRL_C（`terminate_windows_test.go:15-30`）；
  - `cmd/suga/main.go:131-136` 把中断映射为 130。
- 建议：T01 写明 unix 用 `syscall.Kill(pid, SIGINT)`，Windows 复用 `TestConsoleCtrlCHelper`。

### P2S-19：`wiring.Session` 的字段类型与 host 选项的衔接

- `Models []ModelOption` 与 `Idle IdleSettings` 写明分别用 `wiring.ModelOption`（`runtime_options.go:154`）与 `appconfig.IdleSettings`（`config/idle.go:20`）。
- 写明 `OpenSession` 不产出 `host.OpenOptions`：调用方要把同一个 `Dir` 再填进 `host.OpenOptions.Dir`。也可以在 `Session` 上带出 `Dir`，避免两处不一致。

### P2S-20：中间态只在容器跑

- 证据：计划:111。T02（hook `cmd.Dir`）、T04（asker/门）、T05（Inbox）都可能有平台差异，但 Windows 到 T07 才第一次跑。
- 建议：波次 A、B 末各加一次 Windows `go test ./internal/host/ ./internal/wiring/ ./internal/hooks/ ./internal/chat/`（主机 exec job）。

## 统计

| 分级 | 编号 |
|---|---|
| CORE_BLOCKING | P2S-1 |
| CORE_CORRECTIVE | P2S-2 – P2S-13 |
| SUGGESTION | P2S-14 – P2S-20 |

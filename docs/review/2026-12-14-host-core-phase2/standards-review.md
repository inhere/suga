# 宿主核心二期设计 Draft 0.1 评审：standards（规范与结构）轴

- 评审对象：[宿主核心二期设计](../../design/2026-12-14-session-host-core-phase2-design.md)，Draft 0.1，提交 `d67fa55f`
- 轴：Standards/Governance（文档合同、分层与包归属、最小充分、测试与验收）
- 思考模式：`RIGOROUS`；只读评审，不改设计
- 对照：SR1101–SR1108、SR1401–SR1413（重点 SR1403/SR1405/SR1405.1/SR1410、SR1409）、GR104/GR107–GR110、SR2002–SR2004、LR001、设计文档合同（含 `DOC_REF_NOT_LINKED`）、严谨规划核心；仓库 `AGENTS.md`（分层、文件 ≤1000 行、测试要求）；一期 [宿主核心设计](../../design/2026-12-12-session-host-core-design.md)；来由评审 [r07-standards-review.md](../2026-12-11-suga-web/r07-standards-review.md)、[r07-spec-review.md](../2026-12-11-suga-web/r07-spec-review.md)
- 方法：逐节读设计全文；文中关于代码的说法中与规范相关的，回到代码核对（下文给出 文件:行号）；`idevstd script validate_document --kind design` 结果 `ok: true, errors: []`
- 核对过的代码：`internal/host/{frontend,open_options,session,register,close,guard,layering_test}.go`、`internal/chat/{chat,chat_turn,chat_loop,chat_input,hooks_gate,frontend,followup,i18n}.go`、`internal/wiring/{runtime_options,cli_mcp,approval_policy,rules,runtime_methods,layering_test}.go`、`internal/config/{paths,approval_rules}.go`、`internal/cli/{run,chat,agent_flag}.go`、`internal/hooks/hooks.go`、`internal/acpserver/server.go`、`pkg/agentcore/tools/asker.go`、`pkg/agentcore/tasks/tasks.go`、`internal/personal/runner_sessions.go`

## 总体判断

- 文档合同齐全：修订记录（0.1 初稿）、思考模式、核心目标、scope freeze、暴露度、review budget、停止条件、待确认（Q1–Q3）、人工 Gate 都在；validator 通过。
- 暴露度判为 Full，依据可核实：仓库有 `.github/workflows/release.yml`，有 tag `v0.67.0`；本项移动 PreToolUse 门与审批提问的绑定点，属于安全边界（SR1409）。review budget 是两轴独立评审加新 ledger，第 1 轮全 PASS 即止，第 2 轮仍阻断就交用户，符合 ledger 2.2.0 规则。
- 范围有依据：D1 引用了用户原话；一期设计已把回合编排划给 `internal/host`（一期设计代码组织表 `turn.go`“自 `chat_turn.go` 的非渲染部分”），`Question.ID`、`Ask` 经 Frontend、`State` 也是一期已批准的接口。二期是补齐，不是新开平台。
- 包归属总体正确：D3 的理由成立，`hooks_gate` 要调用 `host.RecordHookRun`，而 `internal/host` 已经 import `internal/hooks`，放进 hooks 会形成循环；组装放 wiring 符合 GR108。
- 但“会话目录”一节的核心说法与代码不符。`Dir` 非空时，审批策略的根目录和项目审批规则仍然取进程目录，设计却说剩下的回退点“不会触达”。这是安全边界问题（H2G-1）。

## 发现

### H2G-1 CORE_BLOCKING（SECURITY）：`Options.Dir` 覆盖不全，审批策略根目录与项目审批规则仍取进程目录

- 证据：
  - 设计 `:110` 列出的回退点只有 `capabilities.go:308`、`manifest.go:593`、`rules.go:87`、`config/approval_rules.go:103`；`:236` 写“`Dir` 非空时 `Workspace = RuleCWD = Dir`，不读进程目录和配置项 `workspace`……其余回退点只在工作区为空时触发，因而不会触达”。
  - 漏了一处无条件读取：`internal/wiring/cli_mcp.go:60-61` 的 `newCLIMCPGate` 直接调 `compileCLIApprovalPolicy(appconfig.ResolveWorkspacePath(), …)`，不看调用方的工作区。`OpenCLI` 在 `runtime_options.go:275` 调它，在 `:279`、`:285` 用它的 `gate.policy`；chat 模式在 `:299-301` 只改了 `Mode/Defaults/Baseline`，再交给 `newChatApprover`（`chat_approver.go:101` 的 `a.policy = opts.gate.policy`）。
  - 这份策略的 `Workspace` 来自 `LoadApprovalRules(workspace)`（`rules.go:81-94`），项目审批规则文件也按它定位（`config/approval_rules.go:101-110`，`<workspace>/.suga/<rules>`）；匹配时 `Root`/`Workspace` 取 `p.Workspace`（`approval_policy.go:98,147`），`ClampAllow` 的保护边界也按它算（`approval_policy.go:220`），相对路径作用域也按它算（`:252`）。
  - 同类的进程目录读取还有两处，设计没有提：
    - 项目 agent 定义：`cli/agent_flag.go:129-133` 的 `setDispatch` 用 `effectiveWorkspace()` 加载可派发定义；设计 `:39` 把“agent 定义”列为会话组装缺口，`:71` 的 `OpenChatSession` 返回清单里却没有它。
    - hook 进程本身：`internal/hooks/hooks.go:438` 起进程时没有设 `cmd.Dir`，hook 命令在进程目录里运行。设计只改了事件字段 `CWD`（`:237`），用户可见结果 3（`:45`）却写“hook 的 cwd……都对”。
- 失败场景：进程目录是 `/p/b`，`/p/b/.suga/` 下有放行写入或 shell 的项目审批规则；用 `Dir=/p/a` 打开会话。会出现三个问题：
  - runtime 的工具在 `/p/a` 执行，审批却按 `/p/b` 的项目规则放行；
  - `/p/a` 自己的项目拒绝规则没有加载；
  - `ClampAllow` 的工作区保护边界落在 `/p/b`。

  模型在 `/p/a` 的写入和命令得到了另一个项目的放行，安全边界错位。这正是 R7G-1 要解决的问题，二期按现在的写法实施仍会复现。另外，验收（`:301`）只查 `shell_exec` 目录、规则来源、hook 事件 `cwd` 和登记 `Cwd`，没有要求进程目录与两个 `Dir` 都不同。如果其中一个会话的 `Dir` 恰好等于进程目录，这个缺陷测不出来。
- 建议：
  - “会话目录”一节列全 `OpenChatSession` 可达的进程目录读取点：`ResolveWorkspacePath`、`os.Getwd`、`effectiveWorkspace`、hook 进程目录，逐个写明 `Dir` 非空时怎么处理。`newCLIMCPGate` 改为接收工作区参数。
  - 写明 hook 进程的工作目录是否随 `Dir`，并让用户可见结果 3 与之一致。
  - 写明 agent 定义的加载归属与目录来源。
  - 目录验收改为：进程目录是第三个目录；`Dir=A` 下的项目审批拒绝规则生效，`B` 的放行规则不生效；项目 agent 定义按各自目录加载；hook 进程的 `pwd` 正确。
  - 反向验证加一条：把 `newCLIMCPGate` 改回 `ResolveWorkspacePath()`，审批规则用例必须失败。

### H2G-2 CORE_CORRECTIVE：Asker 改由宿主绑定后，“无终端不能答”的条件没有写，缺基线与反向验证

- 证据：
  - 现在 chat 只在 stdin 是终端时绑定 Asker：`internal/chat/chat.go:437` 的条件是 `opts.Asker != nil && inputSource.terminal != nil`。`cli/chat.go:17` 的注释写的也是“bound by chat when stdin is a terminal”。管道输入的 chat 因此对所有审批返回 `ErrCannotAsk`，按拒绝处理（`asker.go:98-128`）。
  - 二期 `:225` 写 `OpenOptions.Asker` 非空时由 `Open` 绑定，`:173` 写“`chatAsker` 成为 chat `Frontend.Ask` 的实现”，没有保留终端条件。一期设计已规定“chat 无终端返回 `ErrCannotAsk`”（一期设计“前端接口”节），二期没有落到流程与测试里。
  - 现在 chat 的 Asker 在 `render`、`inputSource` 建好后（`chat.go:434-439`）才绑定；改为 `Open` 绑定后，绑定到界面就绪之间的提问怎么处理，文中也没写。
- 后果：如果实施时把 `chatAsker` 直接作为 `Frontend.Ask`，`printf 'y\n' | suga chat` 这类管道输入就会回答审批问题，原本 fail closed 的路径变成可被放行。
- 建议：
  - 写明 chat 的 `Frontend.Ask` 在没有终端（或界面未就绪）时返回 `tools.ErrCannotAsk`。
  - 基线补一条：管道输入的 chat，写审批被拒绝，trace 里是拒绝。
  - 反向验证：去掉终端判断后该用例失败。

### H2G-3 CORE_CORRECTIVE：PreToolUse 门迁入 host 所需的选项与依赖没写全，“依赖方向不变”不准确

- 证据：
  - `hooks_gate.go` 的拒绝文案经 `trOf(g.translator)` 和 chat 包里的目录键 `modelHookPreTool*`（`internal/chat/i18n.go:8-13,34-38`）渲染，构造时要传入 `opts.Translator`（`chat.go:234`）。`host.OpenOptions` 没有 Translator 字段（`open_options.go:60-105`），`internal/host` 现在也不 import `internal/i18n`（`go list -f '{{.Imports}}' ./internal/host`）。设计 `:65`、`:171` 的新选项只有 `Dir`、`Asker`、`SetCallRewriter`。
  - `internal/host` 的包注释（`frontend.go:3-5`）写“words shown to a person are formatted by the front end, never here”。PreToolUse 的拒绝文案是给模型看的，不算违反，但这是包约定的一个例外，文中应写明。
  - `:180` 的依赖方向写 `host → personal、personal/process、hooks、pkg/agentcore/tools`，而 host 实际还 import `internal/config`、`personal/store`、`pkg/agentcore`、`agentcore/api`、`schedule`、`tasks`；二期又新增 `host → internal/i18n`。`:106` 说 `toolGate` “只依赖 `internal/hooks`、`host.EventRecorder`、i18n”，漏了 chat 包内的 `trOf` 与目录键。
- 建议：
  - 新选项加 `Translator`，`trOf` 与三个目录键一并迁入 host。
  - 依赖方向写实际清单并标出新增的 `internal/i18n`；包注释补一句“模型可见的拒绝文案例外”。
  - D3 的理由可补一句：放进 `internal/hooks` 会与 `host → hooks` 形成循环。

### H2G-4 CORE_CORRECTIVE：“顺序与 chat 现在一致”与关键流程不符，终端输出出口缺 Notice

- 证据：
  - `:245` 第 1 步是 `Inbox.SetBusy(true)`，`:258` 声称顺序与现在一致。现在 chat 是先 `idle.Pause`（`chat_turn.go:264`），再命名（`:269-275`）、UserPromptSubmit（`:276-284`）、并入 `lostReply`（`:285-290`），之后才 `SetBusy(true)`（`:297`）。提前 `SetBusy` 会让 UserPromptSubmit 运行期间的接管也被拒（takeover_busy），行为有变化；也可能就是有意这样改，但文中没有作为决定写出来。
  - 现在 chat 回合里有几处直接写终端：`lostReply` 的 “Note: delivering hook reply…”（`chat_turn.go:287`）、UserPromptSubmit 的 hook 提示（`:283`）。宿主不能写终端，现有 Notice 可以承接后者（`NoticeHookNotice`），前者没有对应种类。二期只新增了 `NoticeTitle`（`:67`）。
  - 首条消息命名失败时，现在会结束 chat（`chat_turn.go:270-272`）。`:247` 只写“写标题，发 `NoticeTitle`”，没写失败怎么处理（GR109，见 R7G-3）。
  - 系统上下文现在按 `localSystemContext(localContext, nudgeNote, pendingContext)` 的顺序拼接（`chat_turn.go:334`），其中 pending 属于宿主，另外两项属于 chat。`TurnRequest.SystemContext`（`:208`）只写了“chat 的 `!!` 结果”，没提 nudge 提示，也没写拼接顺序。
- 建议：
  - `SetBusy` 的位置二选一：照搬现有顺序；或者作为决定写入，并修改“顺序一致”的说法。
  - 补齐 `lostReply` 提示的 Notice 种类。
  - 写明命名失败时 `Run` 返回错误。
  - 写明 `SystemContext` 由前端拼好哪些部分、宿主追加 pending 的顺序。

### H2G-5 CORE_CORRECTIVE：`OpenChatSession` 的边界没划清，`suga run` 共用的组装会被复制

- 证据：
  - `cli/run.go:200-240` 这段组装不止 chat 用，run 也走：`applyAgent`、`setDispatch`、`NewTaskManager`、`openCLI`、`StartTrashPurge`、`setupSession`（含 `AdoptSessionCwd`），分支要到 `:251`（`if mode == "chat"`）才分开。设计 `:72` 写“chat 改用 `OpenChatSession`”，Q2 又写 run 不改。
  - 照这样实施，同一段组装会在 `wiring.OpenChatSession` 与 `cli/run.go` 各有一份。仓库的派活规范要求审查重复实现，GR108 也要求装配集中在装配层。
  - `setupSession` 里的 `cwdAction`（`run.go:242`）是 cli 交互检查的结果，搬进 wiring 后只能作为参数传入，文中没写。
  - 文件名 `internal/wiring/session.go` 比较笼统，wiring 下已有 `session_message.go`、`sessionenv.go`、`sessionadddirs.go`。
- 建议：
  - 写明 run 与 chat 共用的下层函数（例如 wiring 里一个“按 Options 组装 runtime + 任务管理器 + 释放顺序”的函数，chat 在其上再加 hooks、空闲、模型列表），或写明 run 保留原路径的理由。
  - 把 agent 定义加载与 cwd 交互结果列进 `SessionSpec` 的入参。
  - 文件名改为 `chat_session.go`。

### H2G-6 CORE_CORRECTIVE：仓库内文档引用没写成相对链接（`DOC_REF_NOT_LINKED`）

- 证据：
  - web 设计在 `:20`（“web 设计 0.7”）、`:46`（“修订为 0.8”）、`:77`、`:308`（“web 0.7 的 D13”）都只写了名称，没有链接到 [suga web 设计](../../design/2026-12-11-suga-web-design.md)。
  - `:115`、`:290` 的“一期 T11”没有链接到 [宿主核心计划](../../plans/2026-12-12-session-host-core-plan.md)。
  - validator 没报。
- 建议：改成相对链接。属于元数据修正，不递增版本（SR1103）。

### H2G-7 CORE_CORRECTIVE：反向验证没覆盖安全与唯一性的几个点

- 证据：`:303` 的反向验证有 `SetBusy`、打断 Stop 等待、push 标志、PreToolUse 装配、ID 填写、`Dir`。下面几项没有：
  - Asker 由宿主绑定：去掉宿主绑定后，审批问答用例应失败。现在“没绑定 = 全部拒绝”，正向用例碰巧也能通过一部分，比如断言“被拒”的用例。
  - 无终端不能答（见 H2G-2）。
  - `Question.ID` 唯一：现有一项只能证明“填了”。应断言同一会话里先后两个问题的 ID 不同；如果跨会话也要求唯一，再补一条。
  - 提前返回路径的结算（`:252`“任何提前返回的路径也结算”）：去掉后，`--wait` 的发送方会一直等下去（DATA）。现在只有正常与取消路径在基线里。
  - `Close` 的 `StepUnbindAsker` 改由宿主执行（`:230`、`:272`）：没有用例证明退出后不再有人回答问题。
  - 目录用例的前提见 H2G-1：进程目录必须与两个 `Dir` 都不同。
- 建议：宿主测试与基线各补对应用例，反向验证清单逐条对应到用例。

### H2G-8 SUGGESTION：`LoopFront` 不是无证据抽象，但每个方法的使用方应写明

- 证据：
  - 会话循环下沉有依据：R7S-5、R7S-6，一期设计的归属，用户原话；Stop 等待、`SetBusy`、`Lost` 这些语义 web 也必须一样。chat 与 web 两个使用方满足 SR1405.1。
  - 7 个方法中，`AfterAnswer`（nudge）、`AfterTurn`（`:go`、自动推回）、`BeforeRead(waitingStop)`（画提示符）、`InputError`（Ctrl-C、EOF）目前只有 chat 用，web 是否需要没有说明。
  - `AfterAnswer` 收 `*TurnReport`，`AfterTurn` 收值，不一致。
  - `:221` 说 `Input` 已带投递批次，`TurnRequest` 又有单独的 `Batch`，同一数据有两处。
- 建议：
  - 接口草案旁注明每个方法的 chat 与 web 用法；web 只做空实现的，写明是为 chat 的现有行为保留（SR1405）。
  - 批次只放一处；参数传递方式在计划里统一。

### H2G-9 SUGGESTION：`State` 与 `Question.ID` 二期没有界面使用方，`State` 字段的描述与改动量不符

- 证据：
  - chat 继续忽略 `State`（`:232`，`chat/frontend.go:154-160`），ACP 照旧用 `CallID`（`:78`），所以二期里唯一的使用方是宿主测试。核心目标（`:19`）明确包括“状态”与“审批提问”，一期设计也已批准，所以留在本期可以接受。
  - `:172` 说 `frontend.go` 只是“`State` 字段补全注释”，但 `:231` 要求 `Session` 带 Title、Cwd，而现有 `SessionInfo` 只有 `ID, Model, Mode`（`frontend.go:172`），实际是加字段。
- 建议：代码组织表写成“`SessionInfo` 加 Title、Cwd”。如果要进一步压缩范围，`State` 的发出点可以只保留 web 一期真正渲染的部分，其余留到 web 设计（SR1405）。

### H2G-10 SUGGESTION：分层守卫

- 证据：
  - `:180` 说在 host 的禁止清单里“另加 `internal/web`”。这个包现在不存在，加了没有害处，但它属于 web 的范围。
  - 二期之后 host 承担了整个会话循环，更容易被顺手引入前端依赖。现有传递检查只覆盖 `internal/chat`（`internal/host/layering_test.go:40-49`），`internal/wiring`、`internal/cli` 只查直接 import（`:28-37`）。
- 建议：传递检查扩到 `internal/wiring`、`internal/cli`、`internal/acpserver`；`internal/web` 等到 web 一期再加。

### H2G-11 SUGGESTION：小处的事实与写法

- `:32`、`:93` 写 chat 在 `chat.go:518` 调用 `Session.Start`。实际在 `chat.go:489`（`state.pendingContext = sess.Start()`），`:518` 是 `chatStats` 的字段。
- `:38` 写 `host/register.go:203`，`os.Getwd()` 实际在 `register.go:206`。
- `:238` 的“以进程目录作为 `Dir` 传入”指的是 `host.OpenOptions.Dir`，不是 `wiring.Options.Dir`，建议写明。如果 chat 给 wiring 也传了 `Dir`，配置项 `workspace` 会被忽略（`:236`），终端行为会变（`config/paths.go:51-63`）。
- GR110：chat 的真实分发测试已有（`internal/cli/approval_flags_test.go:97` 的 `RunWithArgs([]string{"chat", …})`），可以直接点名。

## 已核对、无问题

- SR1103：0.1 初稿，修订记录有版本、日期、作者、摘要。
- SR1108：思考模式 `RIGOROUS`；核心目标、scope freeze、非目标、review budget、停止条件都在；扩围（会话循环整体下沉）引用了用户原话，不是静默扩围。
- SR1409：Full 的依据可核实（`release.yml`、`v0.67.0`），理由是安全边界，不靠项目自述。
- 人工 Gate：结论写明批准只授权写计划、不授权实施；Q1–Q3 待确认。Q3（发版节奏）不影响设计内容，可以在计划 Gate 一并定。
- GR104：现有行数 `chat_turn.go` 519、`chat_loop.go` 295、`chat.go` 540、`chat_input.go` 611、`host/session.go` 428、`host/turn.go` 385、`wiring/runtime_options.go` 395、`cli/run.go` 718、`cli/chat.go` 204。下沉后 chat 两个文件变小；新的 `loop.go`、`run_turn.go` 合计约来自 chat 的 500 行，分两个文件；`run.go` 搬出组装后变小，都没有超限风险。
- GR108：组装放 wiring，wiring 不能 import chat（`internal/wiring/layering_test.go:22-37`），所以 `OpenChatSession` 只能返回中立类型，模型列表转 `chat.ModelOption` 留在 cli，与现状（`cli/chat.go:64-76`）一致。注意事项见 H2G-5。
- D3：`internal/host` 已 import `internal/hooks`，`RecordHookRun`、`EventRecorder` 在 host，门放进 hooks 会成环；放 host 是对的。
- GR109：`:282` 写明沿用现有错误处理、不得改为忽略。命名失败的处理见 H2G-4。
- GR110：chat 已有真实分发测试，二期不新增命令。
- SR2002：host、wiring 现有测试用 `github.com/gookit/goutil/x/assert`，没有使用已弃用的 `testutil/assert`。
- SR2004：参照了一期结构与 gofer，偏离（组装放 wiring 而不放 cli）在 `:178` 写了理由。
- LR001：设计里没有本机工作区绝对路径。
- 代码事实抽查无误：
  - `SetBusy` 位置（`chat_input.go:245-248`、`chat_turn.go:297,310,386`、`acpserver/server.go:398,412`）
  - takeover 判断（`host/session.go:210-219`、`guard.go:19`）
  - `Start`/`Close` 的 started 条件（`session.go:412-427`、`close.go:80-85`）
  - `Question.ID` 注释（`asker.go:79-81`）
  - `State` 只存不读（`chat/frontend.go:154-160`）
  - `OpenCLI` 覆盖工作区（`runtime_options.go:260-267,322`）
  - `Tasks.Running`（`tasks.go:799`）
  - 新会话 cwd 取 `r.cfg.Workspace`（`runner_sessions.go:155`）
  - 两处 `sync.Once`（`capabilities.go:296`、`trash_purge.go:13`）

## 结论

BLOCKED（1 条 CORE_BLOCKING：H2G-1）。

- H2G-1：设计说 `Dir` 非空后其余进程目录回退点“不会触达”，但 `newCLIMCPGate`（`cli_mcp.go:61`）无条件按进程目录加载项目审批规则并确定策略根目录。一个进程里按 `Dir=A` 打开的会话，会用进程目录 B 的项目审批规则与保护边界放行 A 中的写入和命令。项目 agent 定义、hook 进程目录也没有跟随 `Dir`，验收也测不出来。修订量不大：列全读取点并逐个处理，验收改为进程目录与两个 `Dir` 都不同，加审批规则用例与反向验证。修订后按 review budget 做第 2 轮闭合确认。
- CORE_CORRECTIVE 6 条（H2G-2～H2G-7），进入计划前修订。H2G-2 涉及审批 fail closed，建议与 H2G-1 一起修。
- SUGGESTION 4 条（H2G-8～H2G-11）。

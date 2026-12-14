# suga web 设计 Draft 0.7 评审：standards（规范与结构）轴

- 评审对象：`docs/design/2026-12-11-suga-web-design.md`，Draft 0.7，提交 `0465fc70`
- 轴：Standards/Governance（文档合同、分层与包归属、最小充分、测试与验收）
- 思考模式：`RIGOROUS`；只读评审，不改设计
- 对照：SR1101–SR1108、SR1401–SR1413（重点 SR1403/SR1405/SR1405.1/SR1410、SR1409）、GR104/GR107–GR110、SR2002–SR2004、LR001、设计文档合同（含 `DOC_REF_NOT_LINKED`）、严谨规划核心；仓库 `AGENTS.md`（分层、文件 ≤1000 行、测试要求）；上一轮 [r06-standards-review.md](r06-standards-review.md)
- 方法：逐节读设计全文；按文中引用回到代码核对（下文给出 文件:行号）；`idevstd script validate_document --kind design` 结果 `ok: true, errors: []`
- 核对过的代码：`internal/wiring/runtime_options.go`、`internal/config/paths.go`、`internal/cli/{chat,acp,root,trace,timeline,sessions}.go`、`internal/chat/{chat,chat_turn}.go`、`internal/host/*.go`（含 `layering_test.go`）、`internal/acpserver/hosted.go`、`internal/personal/{timeline,traceweb,hold,observe}.go`、`internal/personal/process/{process,process_client,slots,lock}.go`、`internal/personal/store/{session_origin,sessions,store,toolbody}.go`、`pkg/agentcore/tools/asker.go`、宿主核心设计 `docs/design/2026-12-12-session-host-core-design.md`

## 总体判断

- 文档合同齐全：修订记录（0.7 是语义变化，递增正确）、思考模式、核心目标、scope freeze、暴露度、review budget、停止条件、待确认、Gate 都在；validator 通过。
- 暴露度判为 Full，依据可核实：仓库有 `.github/workflows/release.yml`，有 tag `v0.67.0`；新增本机 HTTP 监听，网页能跑回合、回答审批，改变了安全边界（SR1409）。review budget 用 scope-reset 新开 ledger，第 1 轮全 PASS 即止，第 2 轮仍阻断就交用户，符合 ledger 2.2.0 规则。
- 改接 `internal/host` 后，0.6 的大部分接缝问题已经消失：`ErrAskCancelled` 已在 `tools` 包（`pkg/agentcore/tools/asker.go:19`），`Question` 带 Kind/Options，多槽登记、唯一性、takeover 都在 host。
- D13 有足够依据（见 R7G-6），不算无证据抽象。
- 但 R6G-1 没有真正解决。0.7 指定的 `wiring.OpenCLI` 只能取进程 cwd，没法按会话 cwd 组装 runtime。按文中写法实施，网页会话会在错误的目录里执行工具（R7G-1）。

## 发现

### R7G-1 CORE_BLOCKING（BUG）：`wiring.OpenCLI` 不能按会话 cwd 组装 runtime，R6G-1 只是换了说法

- 证据：
  - 设计 `:245` 写网页会话 runtime “由 `internal/cli` 经 `web.Deps.OpenSession` 工厂用 `wiring.OpenCLI` 按 cwd、模型、审批档位组装”；`:177`、`:801` 同此。修订记录 0.7 把这条记为已处理 R6G-1。
  - `OpenCLI` 的 workspace 和 cwd 都来自进程级状态：`internal/wiring/runtime_options.go:260` 调 `appconfig.ResolveWorkspacePath()`（`internal/config/paths.go:51-63`：读配置 `workspace`，否则 `os.Getwd()`），`:264` 调 `os.Getwd()`；`:322` 无条件写入 `opts.Workspace, opts.RuleCWD = workspace, cwd`，调用方传进来的值会被覆盖。
  - chat 的审批组装（`BindableAsker`、`chatApprover`，workspace 也传给 `newChatApprover`，`runtime_options.go:302-311`）只在 `OpenCLI` 里有。ACP 能按会话设 workspace（`internal/cli/acp.go:103`），是因为它直接调 `wiring.Open`，但不走 chat 审批。
  - 终端 chat 续接历史会话时靠 `os.Chdir` 切到记录的 cwd（`internal/cli/cwdcheck.go:148`）。web 一个进程托管多个会话，不能这样做。
  - 代码组织表（`:252-263`）没有 `internal/wiring` 的改动。
- 失败场景：在 `~/work/suga` 下启动 `suga web`，网页续接一个 cwd 为 `~/work/xhen` 的历史会话。`OpenCLI` 组装出的 runtime 以 `~/work/suga` 为 workspace 和规则目录。结果是：
  - 模型的 shell、写文件工具在 suga 仓库里执行；
  - 读的是 suga 的项目规则；
  - 目录外访问检查把 suga 当作“内”、把 xhen 当作“外”，审批边界错位。
  
  实施者要么接受这个错误，要么改用 chdir（进程全局，多会话之间会竞争），要么在 cli 里再复制一份 chat 审批组装（R6G-1 当时就指出了这个问题）。
- 建议：
  - 代码组织表加一行 `internal/wiring`：`OpenCLI`（或抽出的 chat 模式组装）接受调用方给定的 workspace/cwd。给定时不读 `os.Getwd()`，并写明配置 `workspace` 键在 web 会话上的优先级。
  - 写明禁止 `os.Chdir`。
  - 测试一节加一条：同一 `suga web` 里两个不同 cwd 的网页会话，工具 workspace 与规则目录各自正确；反向验证为去掉该参数后测试失败。

### R7G-2 CORE_CORRECTIVE：`internal/personal/timeline.go` 已存在，“新增 timeline.go”与现有的时间线功能重名

- 证据：
  - 设计 `:105`、`:260`、`:388` 要在 `internal/personal` “新增 `timeline.go`（事件归类与时间线摘要）”。
  - 仓库已有 `internal/personal/timeline.go`（290 行）：`BuildTimeline` 从条目推导会话的“关键时刻”，由 `session_timeline` 工具、handoff 和 `suga inspect timeline` 共用（`timeline.go:36-39`；`internal/cli/timeline.go:25`）。另有 `ledger_timeline.go`、`segment_timeline.go`。
  - 设计的名词与“已确认事实”都没提这个现有概念。网页的“时间线”是基于事件的，和现有基于条目的“时间线”是两回事，`inspect` 组下也已有 `timeline` 子命令。
- 后果：按文中写法实施会和现有文件冲突；改名放进同一个文件又会超出职责。网页“时间线”和 `inspect timeline` 是两个同名但含义不同的概念，读者会混淆。设计合同要求写清名词与已确认事实。
- 建议：
  - 新文件改名，例如 `trace_timeline.go`，函数前缀与 `BuildTimeline` 区分开。
  - 在名词一节写明网页“时间线”（事件行）与现有 `BuildTimeline` / `inspect timeline`（关键时刻）的区别。
  - 说明两者是否有可复用的部分；没有就写“不复用”。

### R7G-3 CORE_CORRECTIVE：web 前端怎么处理 `Notice` 没写；有几类 Notice 本身就是写入失败报告（GR109）

- 证据：
  - `host.Frontend.Notice` 有 17 种（`internal/host/frontend.go:80-120`）。其中 `register_failed`（登记失败后会话照常运行，但没有 socket，`internal/host/session.go:290-296`）、`interactive_mark_failed`（`session.go:331-332`）、`name_save_failed` 是宿主核心把写入失败交给前端的唯一出口。`taken_over`、`steer_returned`、`steer_full`、`task_finished`、`idle_status`、`hook_notice` 是用户应当看到的状态。
  - 设计只在名词（`:83`）和 D13 表（`:510-511`）里提到 Notice。流事件（`:362-376`）、GR109 一节（`:789-795`）、测试一节都没有说明 web 前端怎么处理 Notice：推到流、写日志，还是丢弃。
  - `RunTurn` 里 `SetSessionTitle` 失败时，chat 会直接结束（`internal/chat/chat_turn.go:269-272`）。下沉后 web 会话遇到这个错误怎么处理，文中也没写。
  - 设计 `:795` 说“`Session.Close` 的释放失败由宿主核心记 Warn（现有行为）”。这对会话锁和登记槽成立（`register.go:243-247`），但 claim 锁的释放是 `_ = unlock()`（`register.go:99`），不记日志。
- 后果：实施者若让 Notice 走空实现，登记失败时 `suga send`、gofer 投递和 `--resume` 拒绝会悄悄失效，页面上和日志里都看不到，正是 GR109 要防的情况。
- 建议：
  - 在“实时更新”加一类 `notice` 流事件，或写明按 Kind 分流：写入失败类一律写服务端 Warn 日志并推给页面，状态类推给页面，其余写明可忽略的理由。
  - 写明 `RunTurn` 返回错误时网页会话怎么处理（结束该会话并在页面显示，或只结束该回合）。
  - 修正 `:795` 那句关于 claim 释放的说法，或把它列为可忽略并写明理由。
  - 测试加一条：`register_failed` 出现在流和日志里。

### R7G-4 CORE_CORRECTIVE：仓库内文档引用没写成相对链接（`DOC_REF_NOT_LINKED`）

- 证据：`:16` 修订记录引用 `docs/plans/2026-12-12-session-host-core-plan.md`，写成了代码格式，没有写成链接；`:122` 的 `AGENTS.md` 同样没有链接。设计合同把“引用仓库内文档时写成相对链接”列为必需内容。validator 没报，可能是因为它不检查表格单元格。
- 建议：改为 [宿主核心计划](../plans/2026-12-12-session-host-core-plan.md) 和 [AGENTS.md](../../AGENTS.md)。属于元数据修正，不递增版本（SR1103）。

### R7G-5 SUGGESTION：依赖方向与现有守卫列表不完整

- 证据：
  - `:265` 写 `cli → web → host → personal、personal/store、personal/process`，但 `internal/web` 自己也直接依赖 `personal`（时间线、问题、`BuildTraceViewSince`）、`personal/store`（只读句柄）、`personal/process`（`ScanDir`/`Send`）、`internal/diffview`、`internal/webui`。
  - `:189` 的“现有分层守卫”漏了 `internal/host/layering_test.go` 和 `internal/wiring/layering_test.go`。
  - `internal/host/layering_test.go` 的传递依赖检查只查 `internal/chat`（`:40-48`），其余只查直接 import。照它写的 web 守卫，经 `internal/diffview` 等包间接引入的依赖查不出来。目前 diffview 不依赖终端包，已核对。
- 建议：依赖方向写全 web 的直接依赖；守卫列表补全；web 守卫对 `internal/chat`、`internal/wiring`、`internal/cli` 都做传递检查（`go list -deps`）。

### R7G-6 SUGGESTION：D13 的依据可以更强，下沉清单在计划里要逐项对上基线

- 证据：
  - 宿主核心设计的代码组织已经规定 `internal/host/turn.go` 承接“`chat_turn.go` 的非渲染部分”（`2026-12-12-session-host-core-design.md:232`）。v0.67.0 实际把这部分留在了 chat（`internal/chat/chat_turn.go:230-476`）。所以 D13 是补齐已批准的设计，不是新开的抽象。
  - 能力矩阵（同文 `:213-223`）规定 web 要有 hooks、空闲整理和任务唤醒。chat 与 web 两个已验证用例满足 SR1405.1。
  - 备选“web 另写一份”会让语义分叉，备选“web 不要 hooks”违背能力矩阵。现在的选择就是最小充分方案（SR1410）。
- 建议：
  - D13 补一句引用宿主核心设计 `:232`，并在“已确认事实”写明 v0.67.0 的实现与该设计在这一点上有出入（SR1413）。
  - D13 对 chat 是内部等价重构。计划应把表中每个下沉点映射到具体基线用例，包括 UserPromptSubmit、PostToolUse、标题、`lostReply`、空闲暂停、早退结算和 hops。现有用例如 `test/ptye2e/chat_host_char_test.go` 的 `TestChatHostCharStopLostReply`、`chat_idle_test.go`、`chat_multi_hooks_test.go`、`chat_delivery_test.go`；文中只点名了补 held 与 Stop 续跑两项。

### R7G-7 SUGGESTION：`TurnFront` 里的 Notice 与 `host.Frontend.Notice` 重复

- 证据：`:518` 说 `TurnFront` 是前端回调点，包括“答案出来后的判断”和 Notice。会话本来就绑了一个 `host.Frontend`，它已有 `Notice`（`frontend.go:18-29`）。
- 建议：`TurnFront` 只保留 chat 特有的 nudge 判断钩子，Notice 走会话已绑定的 Frontend，不另开一条通道（SR1405）。

### R7G-8 SUGGESTION：`internal/personal/traceweb.go` 里的 HTTP 服务怎么处理没写明

- 证据：`traceweb.go` 有 `//go:embed traceweb.html`（`:19`）、`net/http`、`traceQueryFrom`（`:338`）和 `ServeTraceView`（`:357`），由 `internal/cli/trace.go:164` 调用。设计只说删除 `traceweb.html` 和 node 测试。
- 建议：写明删除 `ServeTraceView`、`traceQueryFrom` 和 embed，领域包 `personal` 不再含 HTTP 代码；`BuildTraceView*` 保留。

### R7G-9 SUGGESTION：`internal/cli/chat_session.go` 放在 cli 而不放 wiring，理由没写（SR2004）

- 证据：`:255` 把“按 runtime 组装会话参数”（hooks、任务管理器、空闲设置、模型列表）抽到 `internal/cli`。现状确实在 `internal/cli/chat.go:18-60`，但 SR2004 以 `internal/wiring` 为装配层参照，偏离须在代码组织写理由。0.6 原本放在 `internal/wiring/web.go`。
- 建议：一句话写明理由（例如沿用 chat 现有位置、只是搬家不改行为），或放进 wiring。

### R7G-10 SUGGESTION：小处的事实与写法

- `:175` 引 `pkg/agentcore/tools/asker.go:26-44` 作为 `tools.Question` 的位置。`:26-44` 实际是 `QuestionKind` 与 `OptionCategory` 常量；`Option` 在 `:49`，`Question` 在 `:61`。
- `internal/host/open_options.go:80` 的注释写 Kind 只有 “chat” 或 “acp”。web 只传字符串 `"web"` 也能工作（`session.go:254`），但计划里应顺手加上 `KindWeb` 常量并更新注释。
- GR110 的真实分发在 suga 里的写法是 `newCLI(...).RunWithArgs([]string{...})`（如 `internal/cli/timeline_test.go:40`），不是 `app.Run`。`web` 命令会阻塞，测试需要 `--no-open` 并能用 ctx 退出，计划里要写明。

### R7G-11 SUGGESTION：R6G-12、R6G-13 仍开放

- R6G-12：原型仍待同步。`:877` 已如实写“0.7 需同步”，可以接受；进入计划前完成。
- R6G-13：`web.idle_release` 仍是配置键（`:246`），没有证据说明用户需要调整，`docs/usage/` 也没列出。建议一期用包内常量。

## 0.6 更正项核对

| 编号 | 0.7 处理 | 结论 |
|---|---|---|
| R6G-1 runtime 工厂 | 改为 `wiring.OpenCLI`，但 `OpenCLI` 只取进程 cwd | 未解决，升为 R7G-1 |
| R6G-2 取消哨兵 | `tools.ErrAskCancelled`（`asker.go:19`） | 已解决 |
| R6G-3 kind/options | 用 `Question.Kind/Options`，rule_persist 第二问 | 已解决 |
| R6G-4 claimSession | 由 `host.Open` 的 `Claim`/`ClaimError` 承担 | 已解决 |
| R6G-5 web 与 ACP 共用理由 | webhost 取消，两者都是 `host.Frontend` 的实现 | 已解决 |
| R6G-6 分层守卫 | 新增 web 守卫与禁止清单，host 清单加 web | 已解决（传递检查见 R7G-5） |
| R6G-7 D10 进程登记 | 沿用宿主核心多槽，不改 process | 已解决 |
| R6G-8 列表 5s 轮询 | 取消，琥珀点由流带出 | 已解决 |
| R6G-9 GR109 写路径与反向验证 | 写路径、反向验证已补；Notice 出口漏了 | 部分解决，见 R7G-3 |
| R6G-10 计数口径 | “问题数”“错误事件数”分开命名，测试固定 | 已解决 |
| R6G-11 事实混入决策 | `:174` 末句“web 要有……就需要这部分（D13）”仍是推论 | 基本解决，留作小改 |
| R6G-12 原型 | 标为待同步 | 开放，见 R7G-11 |
| R6G-13 配置键 | 未改 | 开放，见 R7G-11 |

## 已核对、无问题

- SR1103：0.7 是语义变化，版本递增正确；摘要列出语义变化，并对应 R6S/R6G 编号。
- SR1108：思考模式 `RIGOROUS`；核心目标与 scope freeze 引用用户原话；D13 是新增范围，已写进修订记录与 Q4 待用户确认，不是静默扩围。
- SR1409：Full；release.yml 与 v0.67.0 tag 可核实；安全边界的变化写明了。
- 人工 Gate：结论一节写明批准只授权写计划、不授权实施；Q4–Q6 是待确认项。
- GR104：`internal/chat/chat_turn.go` 519 行（下沉后会变小），`internal/host` 最大的非测试文件 `turn.go` 385 行、`session.go` 428 行，`internal/cli/chat.go` 204 行。新的 `run_turn.go` 单独成文件，没有超限风险。`internal/personal/analyze.go` 有 934 行，设计明确不改它，问题列表放在新的 `issues.go`，做法正确。
- GR107/SR2003：`internal/cli/web.go` 保持薄；`[session]` 声明为可选位置参数，选项绑定到命令结构体。
- GR108：`internal/web` 不 import wiring/cli/chat/acpserver；runtime 经 `web.Deps` 注入，装配留在 cli 与 wiring。
- SR2002：测试沿用仓库约定（goutil `x/assert`，见 `internal/host/layering_test.go`）。
- 代码事实抽查无误：`host.Open`（`session.go:225`）、`OpenOptions`（`open_options.go:60`）、`ClaimError`（`register.go:40-57`）、`TakenOverError`（`register.go:66-74`）、`Frontend`（`frontend.go:18-29`）、回合 API（`turn.go:115-377`、`steer.go:10-51`）、`ErrSessionHeldInProcess`（`personal/hold.go:30`）、槽文件名（`process/slots.go:30-42`）、`ScanDir`/`Send`/`ErrNotOnline`/`ResolveScan`（`process_client.go:76,130,208,343`）、`ErrQueueFull`（`process.go:650`）、`ErrSessionLocked`（`process/lock.go:27`）、chat 绑定 Asker（`chat/chat.go:438`）、ACP 不开 hooks 与空闲整理（`acpserver/hosted.go:33-60`）、占位错误文本（`observe.go:360`）。
- LR001：设计里没有本机工作区绝对路径。

## 结论

BLOCKED（1 条 CORE_BLOCKING：R7G-1）。

- R7G-1：按设计用 `wiring.OpenCLI` 组装网页会话，runtime 会固定用 `suga web` 启动目录作为 workspace。续接其他项目的会话时，工具在错误的仓库执行，审批目录边界也错位。修订量不大：wiring 增加显式 cwd/workspace 入参，禁止 chdir，补一条多 cwd 测试。修订后按 review budget 做第 2 轮闭合确认。
- CORE_CORRECTIVE 3 条（R7G-2～R7G-4），进入计划前修订。
- SUGGESTION 7 条（R7G-5～R7G-11）。

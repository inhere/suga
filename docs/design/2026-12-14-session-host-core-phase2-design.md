<!-- template_id: design; template_version: 1.2.0 -->
# 宿主核心二期设计

> 状态：Approved 0.3（用户 2026-12-14 经 gofer web：“批准，进入计划”）
>
> 关联 issue：suga-g7rp；一期 suga-5ih1（v0.67.0）；后续使用方 suga-lrqy（web）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-14 | Claude | 初稿：会话循环与回合驱动整体下沉为 `host.Session.Run`；PreToolUse 门、Asker 转交、`Question.ID`、`State` 发出由宿主核心负责；会话按自己的目录组装与登记；chat 改用，终端行为不变 |
| 0.2 | 2026-12-14 | Claude | 第 1 轮两轴 BLOCKED 后修订（[spec](../review/2026-12-14-host-core-phase2/spec-review.md)、[standards](../review/2026-12-14-host-core-phase2/standards-review.md)）：<br>- `LoopFront` 补回合开始、回合输入结束、回合准备、回合结束渲染四个回调，插话入口与终端模式由前端打开，宿主不无条件调用 `SetSteerable`（H2S-1）；<br>- 宿主的 asker 保留 `CanAsk`，只在前端声明能答时绑定，chat 沿用“有终端才绑定”（H2S-2、H2G-2）；<br>- 会话目录不新增字段，改为 `wiring.Options.Workspace`/`RuleCWD` 调用方给了就不覆盖，并覆盖审批规则加载、agent 定义、hook 进程目录；chat 不传，行为不变（H2S-3、H2S-9、H2G-1）；<br>- chat 种类固定槽 0，一进程一个 chat 会话；多目录并行的验收改用非 chat 种类（H2S-4）；<br>- `Inbox.Next` 收到输入行时打断 Stop 等待；push 回合开始前打断（H2S-5、H2S-6）；<br>- 回合步骤按 `chat_turn.go` 的真实顺序重写，补 SIGINT、错误渲染时机、Exited 先于交还插话、hook 通知与新 Notice 种类、标题失败、系统上下文拼接顺序（H2S-7、H2G-4）；<br>- 退出告警的计数随状态迁入宿主（H2S-8）；`State` 补投递与前端队列计数、并发提问、任务计数时机（H2S-10）；`OpenSession` 的进程级副作用逐项列出，chat 与 run 共用（H2S-11、H2G-5）；PreToolUse 迁移细节与 `host → internal/i18n` 依赖（H2S-12、H2G-3）；follow_up 不经提示符与命令解析（H2S-13）；<br>- 基线与反向验证补全（H2S-14、H2G-7）；行号与链接更正（H2S-15、H2G-6、H2G-11）；Q3 改为二期单独发版 |
| 0.3 | 2026-12-14 | Claude | 第 2 轮两轴 PASS（[spec r2](../review/2026-12-14-host-core-phase2/spec-review-r2.md)、[standards r2](../review/2026-12-14-host-core-phase2/standards-review-r2.md)）后按其更正项修订，未另行评审（Gate 披露）：<br>- `OpenCLI` 的目录外边界与只读根也取调用方的工作区，补目录外访问的验收与反向验证（H2G-12）；<br>- 宿主 asker 的 `CanAsk` 每次调用时问前端，不在绑定时定死（H2G-14、H2S-18）；<br>- 取消或失败回合交还插话后照常取 Tab 排队的消息（H2S-16）；回合 Exited 或 `ExitPending` 时宿主忽略前端返回的 push 回合（H2S-17）；<br>- 终端模式切换移到 `BeginTurn` 之后写明（H2S-19）；`OpenSession` 余下几项归属列入实施计划（H2S-11） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：一个不依赖终端的前端（web 是第一个）只实现界面，就能得到与终端 chat 相同的会话语义：会话循环、回合驱动、hooks（含 PreToolUse）、审批提问、状态、按会话目录运行。终端 chat 的用户可见行为不变。
- 来由：[web 设计](2026-12-11-suga-web-design.md) 0.7 第 1 轮两轴 BLOCKED（[spec 评审](../review/2026-12-11-suga-web/r07-spec-review.md) R7S-1–R7S-7，[standards 评审](../review/2026-12-11-suga-web/r07-standards-review.md) R7G-1），根因是一期只下沉了一半。用户 2026-12-14：“按最优设计来，先做宿主核心二期”。
- 实施范围（scope freeze）：见“范围与非目标”。web 本身不在本设计实施范围内。
- 暴露度：Full。suga 是公开仓库，有 `release.yml` 与 tag（最新 `v0.67.0`）；本项移动 PreToolUse 门与审批提问的转交路径，属于安全边界（SR1409）。
- review budget：两轴独立评审，ledger 见 [review-ledger.json](../review/2026-12-14-host-core-phase2/review-ledger.json)。第 1 轮（0.1）两轴 BLOCKED；第 2 轮（0.2）两轴 PASS，评审结束。0.3 为 PASS 后按更正项的未复核修订，不改变用户可见结果，不开纠正确认轮。

## 背景与目标

一期（[宿主核心设计](2026-12-12-session-host-core-design.md)、[一期计划](../plans/2026-12-12-session-host-core-plan.md)，v0.67.0）把会话打开、登记、接管、投递状态机、回合开始与结束、hooks 记录、空闲整理、任务唤醒放进了 `internal/host`，ACP 已作为第二个前端接上。按 web 的需要核对后，下列职责仍在 `internal/chat` 或 `internal/cli`，或一期设计写了、没有实现：

| 缺口 | 现在在哪 | 换一个前端时的后果 |
|---|---|---|
| 会话循环：`Inbox.SetBusy`、Stop 等待与打断、`Lost` 并入、`stopHookActive`、`Session.Start`、`ExitPending` 后 `Close` | `chat/chat_loop.go`、`chat/chat_input.go:245-248`、`chat/chat.go:489` | 回合中可被接管杀掉；Stop hook 回复丢失、等待泄漏；SessionStart/End 不执行 |
| 回合驱动：held 消息、投递批次、UserPromptSubmit/PostToolUse/Stop、首条消息命名、结算、交还插话 | `chat/chat_turn.go:150-519` | 新前端要照抄一份，语义分叉 |
| PreToolUse 门 | `chat/hooks_gate.go`，`chat.go:229-234` 经 `SetCallRewriter` 装上 | 新前端里用户的拦截规则失效（安全） |
| 审批提问转交 | `wiring.OpenCLI` 造 `BindableAsker`，chat 在 `chat.go:437-440` 有终端时自己绑定 | 宿主不调 `Frontend.Ask`；没绑定时审批全部拒绝 |
| `Question.ID` | 注释说宿主填（`pkg/agentcore/tools/asker.go:79-81`），没有实现 | 问题无法寻址 |
| `State` | 设计列了字段，没有调用方（`chat/frontend.go:154-160` 只存不读） | 前端拿不到阶段、等待、队列、后台任务数 |
| 会话目录 | `OpenCLI` 取进程目录并覆盖调用方的值（`wiring/runtime_options.go:260-267,322`）；审批规则按进程目录加载（`wiring/cli_mcp.go:61`）；agent 定义按 `effectiveWorkspace()`（`cli/agent_flag.go:129-133`）；hook 进程不设目录（`hooks/hooks.go:438`）；`host/session.go:105`、`host/register.go:206` 取 `os.Getwd()` | 一个进程里没法跑不同目录的会话，审批边界会错位 |
| 会话组装 | 任务管理器与唤醒、`setupSession`、agent 定义、释放顺序在 `cli/run.go:200-255`（chat 与 run 共用）；hooks、空闲、模型列表在 `cli/chat.go` | 新入口没有现成的组装函数 |

用户可见结果：

1. 终端 chat 的行为与 v0.67.0 完全相同（行为基线与全量 ptye2e 两平台证明）。
2. 宿主核心提供一个无界面前端也能跑完整会话的入口；用测试前端（不经终端）就能驱动：多轮对话、插话、投递、任务唤醒、Stop hook 续跑与打断、PreToolUse 拒绝、审批问答、被接管、退出。
3. 同一进程里能同时托管两个不同目录的非 chat 会话，各自的工具目录、审批规则、项目规则、hook 进程目录、`suga ps` 的目录都对。
4. web 设计据此修订为 0.8，只剩 HTTP、前端与界面。

## 名词

- 宿主核心、前端、托管会话：同[宿主核心设计](2026-12-12-session-host-core-design.md)。
- 会话循环：从“取下一个输入”到“跑完一个回合”再回到“取下一个输入”的循环，直到退出。现在是 `chatState.loop`。
- 回合驱动：一个回合从开始到收尾（含结算、Stop hook 启动、交还插话）的全部步骤。现在是 `chatState.runTurn`/`runOneTurn`。
- 前端回调（`LoopFront`）：会话循环在固定点调用前端，让前端处理只属于它的事：本地命令、渲染、终端模式、键盘插话、nudge、`:go` 链。
- push 回合：chat 的 `:go` 与自动推回发起的回合，不是人输入的。
- 交还插话：回合没收下的插话；完成的回合把它们作为下一回合运行，取消或失败的回合交还前端。

## 范围与非目标

实施范围：

- `internal/host`：
  - 新增 `Session.Run(LoopFront)`：会话循环（`loop.go`）；
  - 新增回合驱动（`run_turn.go`）；
  - 迁入 PreToolUse 门（`hooks_gate.go`）；
  - 新增宿主 asker（`ask.go`）与 `State` 发出（`state.go`）；
  - `OpenOptions` 新增 `Dir`、`Asker`、`CanAsk`、`SetCallRewriter`、`Translator`；
  - `Inbox.Next` 收到输入行时打断 Stop 等待；
  - 新增 Notice 种类：`NoticeTitle`、`NoticeLostReply`；`State.Session` 增加 `Title`、`Cwd`，`State.Queue` 增加 `Deliveries`；
- `internal/chat`：`chat_loop.go`、`chat_turn.go` 改为实现 `LoopFront` 并调用 `Session.Run`；删除迁走的 `hooks_gate.go`；终端行为不变；
- `internal/wiring`：
  - `OpenCLI` 在调用方给了 `Workspace`/`RuleCWD` 时不覆盖；审批规则加载（`newCLIMCPGate`）改用这个工作区；
  - 新增 `OpenSession(ctx, SessionSpec)`：收拢 `cli/run.go` 与 `cli/chat.go` 的会话组装，chat 与 run 共用；
- `internal/hooks`：hook 客户端可指定进程目录（不指定时保持现状）；
- `internal/cli`：chat、run 改用 `OpenSession`；agent 定义按 spec 的目录加载；参数解析与 cwd 交互检查留在 cli；行为不变；
- 测试：先补行为基线，再迁移；新增无界面测试前端驱动的宿主测试。

非目标：

- 不做 web（之后修订 web 设计 0.8）。
- ACP 不改为 `Session.Run`：它由客户端 Prompt 驱动（`Submit`/`TakeQueued`），一期已接好；不开 hooks（一期 D7）、不用 `BindableAsker`，本项不改变。`Question.ID` 补上后 ACP 照旧优先用 `CallID`。
- `suga run` 不改回合语义（一次性回合，不托管），只改组装入口。
- 一个进程只托管一个 chat 种类的会话（槽 0），不变。
- 不改终端 chat 的任何用户可见行为、配置项、socket 与登记格式、存储结构。
- 不做多前端同连一个会话、事件序号与断线续读（一期已后置）。
- `!cmd` 本地命令、`:` 命令、nudge、`:go` 链、渲染、终端模式、终端标题、长回合通知留在 chat。

受影响项目：只有 suga。不改公开包的类型（`tools.Question` 已有 `ID`）。

## 已确认事实与规范

会话循环（`internal/chat/chat_loop.go`）：

- `nextChatInput` 先 `source.Request(prompt)`，再 `Inbox.Next(ctx, source, stopWait)`；`Lost` 并入 `lostReply`；`StopDone` 且无输入时继续等；Stop 回复开启的回合设 `stopHookActive`；`Interrupted` 时丢弃等待（`chat_loop.go:20-40,240-270`）。
- 取到一行后先判断本地命令（`!cmd`）与 `:` 命令，`idle.Touch` 在命令判断前；`:compact` 在 `idle.Pause`/`Resume` 之间运行；其余进入回合；回合返回后若 `ExitPending` 则 `Close(CloseExit)` 并等 `Done`（`chat_loop.go:60-194`）。
- `Inbox.Next` 收到输入行时直接返回，不打断 Stop 等待；只有 `Activity`、投递、任务唤醒会打断（`host/inbox.go:180,199`）。chat 靠每行之前的按键 `Activity` 先打断。
- 接管与回合中拒绝依赖 `Inbox.Busy()`（`host/session.go:210-219`，`host/guard.go:19`）。chat 的 `chatInputSource.SetBusy` 同时设 `Inbox.SetBusy` 并切换终端模式（`chat_input.go:231-248`），在 `chat_turn.go:297,310,386` 调用；ACP 在 `acpserver/server.go:398,412`。
- `Session.Start` 执行 SessionStart、建立后台 Stop、标记 started；只有 started 的会话 `Close` 才结算排队投递并执行 SessionEnd（`host/session.go:412-427`，`host/close.go:80-85`）；chat 在 `chat.go:489` 调用。
- Tab 排队的消息：回合（含其交还插话回合）结束后，`takeFollowUp` 取出直接作为下一回合，不画提示符、不解析命令，先于投递与任务唤醒（`chat_turn.go:155-176`，`followup.go:118-137`）。
- chat 只在 stdin 是终端时绑定 asker（`chat.go:437-440`）；`BindableAsker.CanAsk` 未绑定时为 false（`asker.go:130-155`）；记忆判定据此决定是否能问人（`wiring/memory_judge.go:109,145`，`originjudge/memory.go:64`）。

回合驱动（`internal/chat/chat_turn.go` 的 `runOneTurn`，真实顺序）：

1. 非 push 回合取 held 会话消息（键盘输入作为 PreInjected 放在交还插话 `pre` 之前；注入输入并入正文）及其 ID；push 回合不取（`:218-251`）。
2. 取投递批次；注册“提前返回也结算（失败）”（`:252-262`）。
3. `idle.Pause`；取 hops（`:263-266`）。
4. 首条消息 `SetSessionTitle`，失败则回合返回错误；更新终端标题（`:266-275`）。
5. UserPromptSubmit（带 Injected），提示写到 `errWriter`，additionalContext 进 `pendingContext`；`lostReply` 打印说明并并入（`:276-290`）。
6. Stop 续跑标记 `stopHookActive || bgStop.TakeBlocked()`（`:295`）。
7. `source.SetBusy(true)`（Inbox 与终端模式）（`:297`）。
8. `BeginTurn`（失败时 `SetBusy(false)` 返回）→ `render.BeginTurn` → `startTurnInput`（steering 打开时才 `SetSteerable` 并读键盘）（`:308-325`，`steering.go:72`）。
9. `Turn.Run`：图片为待发图片加投递图片，系统上下文为 `!!` 结果、`:go` 说明、hook 上下文三段依次拼接（`localSystemContext`，`:143-149`），事件回调里发 PostToolUse（`:326-360`）。
10. 正常产出答案：未流式时打印答案，nudge 判断（`:369-375`）。
11. `turn.end()`（排空回合输入，记下第二次 Ctrl-C 的 Exited）→ 读 `Outcome`、`Cancelled` → `End` → `SetBusy(false)`（`:376-386`）。
12. 统计、交还插话计算、`SettleTurn`（`:387-407`）。
13. 错误分类与渲染：进程 ctx 结束（SIGINT）→ 打断提示、计入丢弃、结束 `:go` 链、返回 ctx 错误，不发 Stop；`ErrAborted`、取消、其他错误分别提示（`:416-458`）。
14. 长回合通知（`:459-462`）。
15. Stop hook 同步或后台启动（失败退回同步）（`:463-474`）。
16. `idle.EndTurn`（`:476`）。
17. 自动推回判定、`:go` 链判定；Exited 时计入丢弃并退出（`:480-494`）。
18. push 回合返回；交还插话：取消或失败 → `SettleSendSteers(ids, ErrDiscarded)` 并放回输入行；完成 → 打断 Stop 等待并作为下一回合，`runTurn` 再 `SettleSendSteers(ids, nil)`（`:495-518`，`:174-176`）。

审批与 PreToolUse：

- `wiring.OpenCLI` 在 chat 模式造 `BindableAsker`（`runtime_options.go:286-302`）；审批策略来自 `newCLIMCPGate`，它按 `ResolveWorkspacePath()` 加载项目审批规则（`cli_mcp.go:57-66`），chat 模式沿用这份策略（`runtime_options.go:272-301`）。
- `toolGate`（`chat/hooks_gate.go`，94 行）依赖 `internal/hooks`、`host.EventRecorder`、`internal/i18n`；拒绝、出错都拒绝调用（fail closed）；目录取 `os.Getwd()`（`:38`）；装配取 hooks 的原始客户端 `GateOf(hooks)`（`chat.go:233`）。

目录：

- `wiring.Options` 已有 `Workspace`、`RuleCWD`（`runtime_options.go:29-32`），`OpenCLI` 在 `:322` 无条件覆盖。`capabilities.go:308`、`manifest.go:593`、`rules.go:87`、`config/approval_rules.go:103` 只在工作区为空时回退到 `ResolveWorkspacePath()`。新会话记录的 cwd 取 runtime 的工作区（`personal/runner_sessions.go:155`）。
- chat 种类的会话固定登记槽 0，其他种类分配空闲槽（`host/session.go:253-254`）。

进程级副作用（`OpenSession` 多次调用时）：日志由入口 `wiring.SetupLogging` 设置一次（`logging.go:30`）；`warnReadRootsOnce`（`capabilities.go:296`）与回收站清理（`trash_purge.go:13`）是进程内一次；每个 runtime 有自己的 MCP 服务器子进程与任务管理器（`cli/run.go:210-229`）。ACP 已在一个进程里按会话目录开多个 runtime（`acpserver/hosted.go:140-165`，走 `wiring.Open`）。

任务：`tasks.Manager.Running(sessionID)`（`pkg/agentcore/tasks/tasks.go:798`）；任务管理器只在任务结束时回调（`cli/run.go:213`）。

行为基线：一期的 `test/ptye2e/chat_host_char_test.go`（8 组）与 `internal/personal/hold_char_test.go`；全量 ptye2e Windows 约 990s、容器约 2400s。

适用规范：SR1403、SR1405/SR1405.1（两个使用方 chat、web，且一期设计已把这部分划给宿主核心）、SR1409、SR1410；GR104、GR108、GR109、GR110；SR2002、SR2004。

## 总体方案

chat 前端只剩“读键盘、画屏幕、解释 `:` 命令、终端模式”，其余全部由宿主核心按固定顺序驱动；前端在固定点被回调。

| 职责 | 二期后由谁做 |
|---|---|
| 取输入、Stop 等待与打断、`Lost`、`stopHookActive` | 宿主（`loop.go`） |
| 前端自己排的 follow_up：先于投递与唤醒，不画提示符、不解析命令 | 宿主向前端取（`TakeFollowUp`） |
| `Inbox.SetBusy` | 宿主；终端模式切换由前端在 `TurnStarted`/`TurnEnded` 做 |
| 插话入口 `SetSteerable` | 前端在 `TurnStarted` 决定（chat：steering 打开时；web：总是） |
| `CloseInput` 前排空前端的回合输入 | 前端 `TurnInputEnded`，宿主随后读 `Outcome` |
| held、投递批次与结算、hops、交还插话与 `SettleSendSteers` | 宿主 |
| SessionStart/End、UserPromptSubmit、PostToolUse、Stop、PreToolUse | 宿主；提示文字经 Notice 由前端格式化 |
| 首条消息命名 | 宿主写库（失败时回合返回错误，同现状）并发 `NoticeTitle`；chat 更新终端标题 |
| 空闲整理的 Touch/Pause/Resume/EndTurn | 宿主（`:compact` 等前端命令经 `Session.Idle()` 自己 Pause/Resume，同现状） |
| `ExitPending` 后 `Close`、等 `Done`；退出告警计数（丢弃的插话、lost reply） | 宿主 |
| 待发图片、`!!` 与 `:go` 的系统上下文、nudge 开局记账 | 前端 `PrepareTurn`（每个回合都调用，包括宿主生成的回合） |
| nudge 判断 | 前端 `AfterAnswer` |
| 错误与状态行渲染、拒绝工具提示、长回合通知、统计 | 前端 `TurnEnded`（Stop 启动之前） |
| `:go` 链与自动推回 | 前端 `AfterTurn`（Stop 启动与 `EndTurn` 之后） |
| 交还插话的呈现 | 前端 `ReturnSteers` |
| 输入错误（Ctrl-C、EOF）的解释 | 前端 `InputError` |

## 架构

### 代码组织

参照一期（`internal/host` 宿主核心、`internal/chat` 与 `internal/acpserver` 两个前端、`internal/wiring` 装配、`layering_test.go` 守卫）与 gofer（入口薄）。

| 位置 | 内容 |
|---|---|
| `internal/host/loop.go`（新） | `Session.Run(LoopFront) error`、`LoopFront`；取输入、Stop 等待、Lost、follow_up 优先、退出收尾 |
| `internal/host/run_turn.go`（新） | 回合驱动：`TurnRequest`、`TurnReport` |
| `internal/host/hooks_gate.go`（迁入） | PreToolUse 门；门取自 `GateOf(o.Hooks)`（记录包装之前的原始客户端），recorder 为会话的 runner，目录取会话目录，拒绝文案用 `o.Translator`（给模型的文字，不是给人的） |
| `internal/host/ask.go`（新） | 宿主 asker：填 `Question.ID`、维护等待中的问题、调 `Frontend.Ask`；实现 `AskProbe` |
| `internal/host/state.go`（新） | 组装并发出 `State` |
| `internal/host/inbox.go` | `Next` 收到输入行时打断 Stop 等待（回复进 `Lost`） |
| `internal/host/open_options.go`、`session.go`、`register.go`、`frontend.go` | 新选项；`os.Getwd()` 两处改取会话目录（空时仍取进程目录）；新 Notice 种类与 State 字段；包注释写明“给模型的拒绝文案”这一例外 |
| `internal/chat/` | `chat_loop.go`、`chat_turn.go` 改为 `LoopFront` 实现；`hooks_gate.go` 删除；`chatAsker` 成为 chat `Frontend.Ask` 的实现 |
| `internal/wiring/session.go`（新） | `OpenSession(ctx, SessionSpec) (*Session, error)`：chat 与 run 共用 |
| `internal/wiring/runtime_options.go`、`cli_mcp.go` | 不覆盖调用方的 `Workspace`/`RuleCWD`；审批规则按工作区加载 |
| `internal/hooks/hooks.go` | 可选的 hook 进程目录 |
| `internal/cli/run.go`、`chat.go`、`agent_flag.go` | 改用 `OpenSession`；agent 定义按 spec 目录加载 |

组装放 `internal/wiring`：它只构造依赖与连线（任务管理器、hooks、runtime、释放顺序），属于 GR108 的装配层；`cli` 只保留参数解析、agent 选择与 cwd 交互检查（问人属于命令行交互），把结果放进 `SessionSpec`。

依赖：新增 `host → internal/i18n`（PreToolUse 拒绝文案，非终端包）；其余方向不变。`internal/host/layering_test.go` 的禁止清单不变，另加 `internal/web`。

### 接口草案（签名在实施计划定稿）

```go
// LoopFront 是会话循环回调前端的固定点。web 不需要的回调可以空实现（注明）。
type LoopFront interface {
    BeforeRead(waitingStop bool) bool              // 等输入前（chat 画提示符）；false 结束循环
    TakeFollowUp() (*TurnRequest, bool)            // 前端排的下一条，直接成回合（不画提示符、不解析命令）
    FollowUps() int                                // 前端队列长度（State 与退出告警）
    InputError(err error) LoopAction               // chat：Ctrl-C 提示、EOF 退出
    Intercept(in Input) Decision                   // 已处理 / 退出 / 作为回合运行
    PrepareTurn(req *TurnRequest)                  // 每个回合：图片、`!!`/`:go` 上下文、nudge 记账
    TurnStarted(t *Turn)                           // BeginTurn 之后：终端模式、键盘插话、SetSteerable
    TurnInputEnded()                               // 读 Outcome 之前：排空回合输入
    AfterAnswer(ctx context.Context, rep *TurnReport) // 正常答案、回合上下文仍有效（nudge）
    TurnEnded(rep TurnReport)                      // 结算之后、Stop 之前：渲染错误与状态、通知、统计
    AfterTurn(rep TurnReport) (*TurnRequest, bool) // Stop 与 EndTurn 之后：push 回合（`:go`、自动推回）
    ReturnSteers(texts []string)                   // 取消或失败回合交还的插话
}

type TurnRequest struct {
    Input         Input            // 文本、图片、来源、Injected、Hops
    Batch         []Queued         // 本回合携带的投递（只这一份；Input 不再带批次）
    Pre           []personal.Steer // 交还插话里非本人输入的部分（排在 held 之后）
    SteerIDs      []string         // 成为本回合的交还插话 ID（开始时 SettleSendSteers(ids, nil)）
    Push          bool             // push 回合：不取 held 消息
    SystemPrefix  string           // 前端附加（`!!` 结果、`:go` 说明），宿主再接 hook 上下文
}

type TurnReport struct {
    Result      personal.RunResult
    Err         error
    Outcome     TurnOutcome // Aborted、Exited、DeliveredCount、Unaccepted
    Completed, Cancelled, Interrupted bool // Interrupted：进程 ctx 结束（SIGINT）
    Returned    []personal.Steer
    Elapsed     time.Duration
}
```

`Decision` 为 `{Handled}`、`{Quit}` 或 `{Turn: *TurnRequest}`；`LoopAction` 为继续、退出或带错误退出。

### 审批提问

- `OpenOptions.Asker`（chat 模式 runtime 的 `BindableAsker`）非空时，`Open` 绑定宿主 asker。宿主 asker 实现 `AskProbe`：`CanAsk()` 每次调用时取 `OpenOptions.CanAsk()`（前端给的函数），不在绑定时定死；为 false 时提问直接返回 `ErrCannotAsk`，不调 `Frontend.Ask`（同现状的未绑定）。chat 传入“stdin 是终端且输入未关闭”（与 `chat/ask.go:24-37` 现在的判断相同）。
- 宿主 asker 对每个问题：生成 `Question.ID`（会话内递增，`q-<n>`）；保留出处填的 `CallID`；记入等待集合并发 `State`；调 `Frontend.Ask(ctx, q)`（ctx 是提问出处的，回合取消即撤销）；返回后移出等待集合并发 `State`。并发提问（多个子 agent）时 Phase 保持 waiting，`Waiting` 为最近一个仍未回答的问题。
- 退出序列在 `StepUnbindAsker` 解绑改由宿主执行。

### State

- 发出点（整份快照）：`Start`；`BeginTurn`、`End`；提问进出；Stop 等待开始与结束；`Submit`、投递入队与取走；前端队列变化（前端调用 `Session.NotifyQueue()`）；任务结束与唤醒；`Close`。任务开始发生在回合内的工具调用里，随下一个发出点（提问或 `End`）体现，不另发。
- Phase：有未回答问题为 waiting；回合中为 turn；Stop 等待中为 stop_wait；否则 idle（回合外的提问，如空闲整理时的记忆确认，结束后回到 idle）。
- Queue：Steer（回合未取的插话）、FollowUp（`LoopFront.FollowUps()`）、Deliveries（`Inbox.Pending()`）、Held。Tasks.Running：`tasks.Manager.Running(sessionID)` 的长度。Session：ID、Title、Model、Mode、Cwd。
- chat 继续忽略 `State`；ACP 照旧不映射。

### 会话目录

- `wiring.OpenCLI`：调用方给了 `Workspace` 时不再覆盖，`RuleCWD` 同理；用到工作区的地方全部取这一个值：审批规则（`newCLIMCPGate`）、chat 审批的目录外边界与只读根（`runtime_options.go:306-308` 的 `newChatApprover`、`readRoots`）。chat、run 不给，结果与现在一致（配置项 `workspace` 照旧生效）。
- `SessionSpec.Dir` 非空时：`Workspace = RuleCWD = Dir`；agent 定义按 `Dir` 加载；hook 客户端的进程目录为 `Dir`；`host.OpenOptions.Dir = Dir`（会话 cwd、hook 事件 `CWD`、登记 `Cwd`、短名目录、PreToolUse 门目录）。为空时全部保持现状。
- chat 仍按现状先做 cwd 检查（可能 `Chdir`），然后不传 `Dir`。
- 一个进程只托管一个 chat 种类会话（槽 0）；多会话的使用方（web）用自己的种类，分配空闲槽。

## 关键流程

### 一个回合（`run_turn.go`，顺序与 `chat_turn.go` 一一对应）

1. `PrepareTurn(req)`；若 `req.SteerIDs` 非空，`SettleSendSteers(ids, nil)`。
2. 非 push 回合：取 held 消息与 ID（键盘输入作为 PreInjected 放在 `req.Pre` 之前；注入输入并入正文）。
3. 注册“提前返回也结算 `req.Batch`（失败）”。
4. `idle.Pause`；hops 取 `req.Input.Hops`。
5. 本次新建会话的第一个回合：`SetSessionTitle`，失败则回合返回错误；成功发 `NoticeTitle`。
6. UserPromptSubmit（带 Injected），提示发 `NoticeHookNotice`，additionalContext 暂存；`lostReply` 非空时发 `NoticeLostReply` 并并入。
7. Stop 续跑标记取 `stopHookActive || bgStop.TakeBlocked()`，随后清零 `stopHookActive`。
8. `Inbox.SetBusy(true)`。
9. `BeginTurn`（失败时 `SetBusy(false)` 返回）→ `TurnStarted(turn)`。终端模式的切换因此从 `BeginTurn` 之前移到之后，中间没有读键盘，基线 9 守住 Ctrl-C 行为。
10. `Turn.Run`：系统上下文为 `req.SystemPrefix` 再接 hook 上下文；事件回调里发 PostToolUse（提示经 Notice）。
11. 正常产出答案：`AfterAnswer`。
12. `TurnInputEnded()` → 读 `Outcome`、`Cancelled` → `End` → `SetBusy(false)`。
13. 计算交还插话；`SettleTurn(batch, heldIDs, completed)`。
14. 进程 ctx 结束（SIGINT）：报告 `Interrupted`，交还插话计入丢弃，`TurnEnded`，不发 Stop，`Run` 返回 ctx 错误。
15. `TurnEnded(rep)`（前端渲染错误、状态行、通知、统计）。
16. 启动 Stop：同步 `StartStop`，或后台 `BackgroundStop.Start`（失败时发 Notice 并退回同步）；保存 StopWait。
17. `idle.EndTurn`。
18. `AfterTurn(rep)`（前端在这里结束或推进 `:go` 链，报告里带 `Exited`）。
19. `Outcome.Exited` 或 `ExitPending`：忽略前端返回的 push 回合，交还插话计入丢弃，结束循环进入退出收尾。
20. 前端返回 push 回合：先打断 Stop 等待（回复进 `lostReply`），立即运行（回到 1）。
21. 交还插话：完成的回合 → 打断 Stop 等待，组成下一回合（`SteerIDs`、`Pre`）立即运行（回到 1）；取消或失败的回合 → `SettleSendSteers(ids, ErrDiscarded)`，`ReturnSteers`，继续第 22 步。
22. `TakeFollowUp()` 有内容（不论上一回合完成、取消还是失败）：打断 Stop 等待，立即运行；没有则回到取输入。

### 取输入（`loop.go`）

1. `BeforeRead(waiting != nil)`；返回 false 结束循环。
2. `Inbox.Next(ctx, src, stopWait)`：
   - 收到输入行且有 Stop 等待：先打断等待（回复进 `Lost`），再返回该行（本项新增；chat 的按键 `Activity` 已先打断，行到达时等待已结束，行为不变）；
   - `Lost` 并入 `lostReply`；`StopDone` 且无输入时继续等；Stop 回复开启的输入设 `stopHookActive`；`Interrupted` 时丢弃等待。
3. 输入源错误交 `InputError`；被接管（ctx 原因为 `TakenOverError`）时结束循环。
4. 有输入时交 `Intercept`（前端在判断命令前调用 `Session.Idle().Touch()`，与现状顺序一致）；返回回合时进入“一个回合”。

### 退出

- `Intercept` 返回退出、`InputError` 返回退出、或回合后 `ExitPending`：`Close(CloseExit)`，等 `Done`，`Run` 返回。
- 被接管：`Run` 返回 `TakenOverError`，前端报告。
- 退出告警：丢弃的插话数、lost reply 由宿主计数；前端经 `ExitHooks` 只报告自己的排队数（`FollowUps`）、恢复标题、关闭输入；Asker 解绑由宿主执行。

## 安全、数据、运维与回滚

安全：

- PreToolUse 门只换了包，判定逻辑、fail closed 与 trace 记录不变；装配点从 `chat.Run` 移到 `host.Open`，条件仍是 hooks 配置了 ToolGate 且提供 `SetCallRewriter`。
- 审批提问：解析、规则持久化、审批策略不变；只有“谁绑定 Asker”变了，绑定条件保持“前端能答”（chat：有终端）。`CanAsk` 语义不变，记忆判定的“能否问人”不变。
- 审批规则按会话工作区加载：chat、run 结果不变；以后的使用方显式给目录时，审批边界与工具目录一致。

数据：不改存储结构、登记格式、socket 请求；标题、held、结算、回执写入路径与错误处理不变（GR109，迁移时不得改为忽略）。

运维：无新配置项。每个 `OpenSession` 有自己的 MCP 子进程与任务管理器，使用方关闭会话时按“先任务管理器、再 runtime”释放（现状顺序）。

回滚：回退版本即可，没有数据迁移。

测试与验收：

- 迁移前先补基线（`test/ptye2e`，两平台），在迁移前的 main 上先通过，迁移后断言不改再通过：
  1. push 回合（`:go`）不吞 held 会话消息；
  2. 完成回合的交还插话作为下一回合运行，`send --steer --wait` 收到 running；取消回合的交还插话放回输入行，`--wait` 收到 discarded；
  3. 同步 Stop hook 等待中，Tab 排队的消息开始下一回合：等待被打断、hook 回复并入；
  4. Stop hook 的 block 续跑：第二次 Stop 带 `stop_hook_active=true`；
  5. PreToolUse 返回 deny：调用被拒，trace 有 hook 事件；
  6. SessionStart 的 additionalContext 进入首回合；SessionEnd 在退出时执行；
  7. 回合中 `--takeover` 被拒（takeover_busy）；
  8. 首条消息命名会话，终端标题随之变化；
  9. steering 关闭时：回合中 Ctrl-C 能打断回合；`send --steer` 排到下一回合而不插入当前回合；
  10. 回合中第二次 Ctrl-C 退出 chat，插话计入退出告警；
  11. 管道输入（非终端）的 chat：写审批按拒绝处理；
  12. 回合中 SIGINT：退出码 130，不发 Stop。
- 宿主测试（`internal/host`，无界面测试前端，假模型）：多轮；插话三种处置；投递在空闲时开回合；follow_up 优先且不经 `Intercept`；任务唤醒；Stop 续跑；输入行到达时打断 Stop 等待（无 `Activity`）；push 回合前打断；PreToolUse 拒绝；提问带唯一 ID（两个并发提问 ID 不同）且 `State` 依次为 turn→waiting→turn；`CanAsk` 为 false 时不绑定；`Tasks.Running` 计数；`SettleTurn` 在提前返回路径上结算为失败；被接管；退出收尾、`Done` 与宿主解绑 Asker。
- 目录：进程目录为 C，同一进程两个非 chat 会话 `Dir` 分别为 A、B 并行（chat 模式审批，带测试前端答题）；各自 `shell_exec` 的目录、加载的项目审批规则（A 的 deny 规则不作用于 B）、目录外边界（A 的会话写 C 下的文件触发目录外提问）、项目规则来源、hook 进程目录与事件 `cwd`、登记 `Cwd` 正确；`Dir` 为空时与现状一致（含配置项 `workspace`）。
- 全量 ptye2e 两平台、`go test -race ./...`、staticcheck、Windows `go test ./...`；suga-verify 工作流通过。
- 反向验证（临时去掉后对应用例必须失败）：`SetBusy`（基线 7）；行到达打断 Stop 等待（宿主测试）；push 标志（基线 1）；PreToolUse 装配（基线 5）；`CanAsk` 条件（基线 11、宿主测试）；ID 生成（并发提问用例）；提前返回结算（宿主测试）；`OpenCLI` 不覆盖工作区（目录测试）；审批规则按工作区加载（目录测试）；目录外边界取工作区（目录测试）；`CanAsk` 每次调用取值（宿主测试：输入关闭后提问返回 `ErrCannotAsk`）；Exited 时忽略 push（宿主测试）；取消回合后仍取 follow_up（宿主测试）。
- GR104：`chat_turn.go`、`chat_loop.go` 变小；新文件各 ≤1000 行。GR110：chat、run 现有分发测试照旧。

## 决策

- D1 范围（用户 2026-12-14“按最优设计来，先做宿主核心二期”）：会话循环与回合驱动整体下沉，不只下沉回合驱动（web 0.7 的 D13 不够，R7S-5、R7S-6）。
- D2 前端回调用固定点（`LoopFront`），不用事件订阅：nudge 要在回合上下文仍有效时同步判断，`:go` 要决定下一回合，终端模式要在回合开始与结束时切换，这些是“问前端”，不是“告诉前端”。chat 与 web 两个使用方；只有 chat 用的回调（`InputError` 的 Ctrl-C、`AfterTurn` 的 push）web 空实现。
- D3 PreToolUse 门进 `internal/host`：它要写 trace（`host.EventRecorder`）并取会话目录；放进 `internal/hooks` 会形成 `hooks → host → hooks` 循环。
- D4 Asker 由宿主绑定，绑定条件由前端声明：一期设计已写“宿主补 ID”“Ask 经 Frontend”；“能否问人”不能因此放宽。
- D5 会话目录显式传入，不在进程内 `Chdir`；不新增 `wiring.Options` 字段，改为不覆盖已有的 `Workspace`/`RuleCWD`。
- D6 组装进 `internal/wiring`（`OpenSession`），chat 与 run 共用。
- D7 ACP 不改为 `Session.Run`：它的回合由客户端 Prompt 发起，没有“取下一个输入”的循环。
- D8 先补基线再迁移，基线断言迁移后不改。
- D9 `Inbox.Next` 在输入行到达时打断 Stop 等待：这是宿主语义缺口，chat 由按键先打断所以不受影响。
- D10 `turn_input` 的来源按 Inbox 的真实来源填写（send、task、stop_hook），chat 不显示该事件，无可见变化。

## 待确认事项

- Q1（已确认，用户 2026-12-14 随设计批准）：ACP 保持一期接法（D7）；`suga run` 只换组装入口。
- Q2（已确认，用户 2026-12-14 随设计批准）：二期完成后单独发一个版本（推荐 v0.68.0）。它移动了 PreToolUse 与审批提问的路径，先在 gofer 与日常 chat 上真实使用一段时间，再做 web。

## 结论与人工计划 Gate

本设计确定宿主核心二期的边界：会话循环与回合驱动下沉、PreToolUse 门与审批提问转交进宿主、`Question.ID` 与 `State` 补齐、会话按自己的目录组装与登记，chat 改用且行为不变。评审两轮：第 1 轮两轴 BLOCKED，第 2 轮两轴 PASS；0.3 为其后的未复核修订（见修订记录）。实施计划需列出：`EnsureBuiltinAgents`、受保护配置快照 `Advance`、`SessionModelReference` 在 `OpenSession` 与 cli 之间的归属（H2S-11）。请求用户批准 0.3；批准只授权编写实施计划，不授权实施。

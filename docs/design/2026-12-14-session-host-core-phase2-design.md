<!-- template_id: design; template_version: 1.2.0 -->
# 宿主核心二期设计

> 状态：Draft 0.1 / 待评审与人工计划批准
>
> 关联 issue：suga-g7rp；一期 suga-5ih1（v0.67.0）；后续使用方 suga-lrqy（web）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-14 | Claude | 初稿：会话循环与回合驱动整体下沉为 `host.Session.Run`；PreToolUse 门、Asker 转交、`Question.ID`、`State` 发出由宿主核心负责；会话按自己的目录组装与登记；chat 改用，终端行为不变 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：一个不依赖终端的前端（web 是第一个）只实现界面，就能得到与终端 chat 相同的会话语义：会话循环、回合驱动、hooks（含 PreToolUse）、审批提问、状态、按会话目录运行。终端 chat 的用户可见行为不变。
- 来由：web 设计 0.7 第 1 轮两轴 BLOCKED（[spec 评审](../review/2026-12-11-suga-web/r07-spec-review.md) R7S-1–R7S-7，[standards 评审](../review/2026-12-11-suga-web/r07-standards-review.md) R7G-1），根因是一期只下沉了一半。用户 2026-12-14：“按最优设计来，先做宿主核心二期”。
- 实施范围（scope freeze）：见“范围与非目标”。web 本身不在本设计实施范围内。
- 暴露度：Full。suga 是公开仓库，有 `release.yml` 与 tag（最新 `v0.67.0`）；本项移动 PreToolUse 门与审批提问的转交路径，属于安全边界（SR1409）。
- review budget：两轴（spec、standards）独立评审，新建 ledger。第 1 轮全 PASS 即止；有 `CORE_BLOCKING` 时修订后做第 2 轮闭合确认；第 2 轮仍有阻断项时停下交用户。
- 停止条件：同上，不自动进第 3 轮。

## 背景与目标

一期（[宿主核心设计](2026-12-12-session-host-core-design.md)，v0.67.0）把会话打开、登记、接管、投递状态机、回合开始与结束、hooks 记录、空闲整理、任务唤醒放进了 `internal/host`，ACP 已经作为第二个前端接上。但按 web 的需要核对后，下列职责仍在 `internal/chat`，或在一期设计里写了、没有实现：

| 缺口 | 现在在哪 | 后果（换一个前端时） |
|---|---|---|
| 会话循环：`Inbox.SetBusy`、Stop 等待与打断、`Lost` 并入、`stopHookActive`、`Session.Start`、`ExitPending` 后 `Close` | `chat/chat_loop.go`、`chat/chat_input.go:245-248`、`chat/chat.go:518` | 回合中可被接管杀掉；Stop hook 回复丢失、等待泄漏；SessionStart/End 不执行 |
| 回合驱动：held 消息、投递批次、UserPromptSubmit/PostToolUse/Stop、首条消息命名、插话入口开关、结算、交还插话 | `chat/chat_turn.go:150-519` | 新前端要照抄一份，语义分叉 |
| PreToolUse 门 | `chat/hooks_gate.go`，`chat.go:229-234` 经 `SetCallRewriter` 装上 | 新前端里用户的拦截规则失效（安全） |
| 审批提问转交 | `wiring.OpenCLI` 造 `BindableAsker`，chat 在 `chat.go:438` 自己绑定 | 宿主不调 `Frontend.Ask`；没绑定时审批全部拒绝 |
| `Question.ID` | 注释说宿主填（`pkg/agentcore/tools/asker.go:79-81`），没有实现 | 问题无法寻址 |
| `State` | 设计列了字段，没有调用方（`chat/frontend.go:154-160` 只存不读） | 前端拿不到阶段、等待、队列、后台任务数 |
| 会话目录 | `OpenCLI` 取进程目录（`wiring/runtime_options.go:260-267,322`）；`host/session.go:105`、`host/register.go:203` 取 `os.Getwd()`；chat 续开别的目录时 `Chdir`（`cli/run.go:184-198`） | 一个进程里没法跑不同目录的会话 |
| 会话组装 | 任务管理器与唤醒、`setupSession`、agent 定义、释放顺序在 `cli/run.go:200-255`；hooks、空闲、模型列表在 `cli/chat.go` | 新入口没有现成的组装函数 |

用户可见结果：

1. 终端 chat 的行为与 v0.67.0 完全相同（行为基线与全量 ptye2e 两平台证明）。
2. 宿主核心提供一个无界面前端也能跑完整会话的入口；用一个测试前端（不经终端）就能驱动：多轮对话、插话、投递、任务唤醒、Stop hook 续跑、PreToolUse 拒绝、审批问答、被接管、退出。
3. 同一进程里能同时托管两个不同目录的会话，各自的工具目录、规则、hook 的 cwd、`suga ps` 的目录都对。
4. web 设计据此修订为 0.8，只剩 HTTP、前端与界面。

## 名词

- 宿主核心、前端、托管会话：同[宿主核心设计](2026-12-12-session-host-core-design.md)。
- 会话循环：从“取下一个输入”到“跑完一个回合”再回到“取下一个输入”的循环，直到退出。现在是 `chatState.loop`。
- 回合驱动：一个回合从开始到收尾（含结算、Stop hook 启动、交还插话）的全部步骤。现在是 `chatState.runTurn`。
- 前端回调（`LoopFront`）：会话循环在固定点调用前端，让前端处理只属于它的事：本地命令、渲染、nudge、`:go` 链。
- push 回合：chat 的 `:go` 与自动推回发起的回合，不是人输入的。
- 交还插话：回合没收下、取消或失败后退回给前端的插话。

## 范围与非目标

实施范围：

- `internal/host`：
  - 新增 `Session.Run(LoopFront)`：会话循环（`loop.go`）；
  - 新增回合驱动（`run_turn.go`），供 `Run` 调用；
  - 新增 PreToolUse 门（`hooks_gate.go`，自 `internal/chat` 迁入）；
  - `Open` 新增选项：会话目录 `Dir`、审批提问入口 `Asker *tools.BindableAsker`、PreToolUse 装配点 `SetCallRewriter`；
  - 补 `Question.ID` 与 `State` 发出；
  - 新增 Notice 种类：会话改名；
- `internal/chat`：`chat_loop.go`、`chat_turn.go` 改为实现 `LoopFront` 并调用 `Session.Run`；删除迁走的 `hooks_gate.go`；终端行为不变；
- `internal/wiring`：
  - `Options` 新增 `Dir`：非空时工作区与规则目录都取它，不读进程目录与配置项 `workspace`；
  - 新增 `OpenChatSession`：把 `cli/run.go` chat 分支与 `cli/chat.go` 里的会话组装收到一处，返回 runtime、hooks、任务管理器与唤醒、空闲设置、模型列表、`setupSession` 与按序释放；
- `internal/cli`：chat 改用 `OpenChatSession`；行为不变；
- 测试：先补行为基线，再迁移；新增无界面测试前端驱动的宿主测试。

非目标：

- 不做 web（之后修订 web 设计 0.8）。
- ACP 不改为 `Session.Run`：它由客户端的 Prompt 驱动（`Submit`/`TakeQueued`），一期已接好；ACP 不开 hooks（一期 D7）、不用 `BindableAsker`，本项不改变。`Question.ID` 补上后 ACP 照旧用 `CallID`。
- `suga run` 不改（一次性回合，不托管）。
- 不改终端 chat 的任何用户可见行为、配置项、socket 与登记格式、存储结构。
- 不做多前端同连一个会话、事件序号与断线续读（一期已后置）。
- `!cmd` 本地命令、`:` 命令、nudge、`:go` 链、渲染、终端标题、长回合通知留在 chat。

受影响项目：只有 suga。不改公开包的类型（`tools.Question` 已有 `ID` 字段）。

## 已确认事实与规范

会话循环（`internal/chat/chat_loop.go`）：

- `nextChatInput` 先 `source.Request(prompt)`，再 `Inbox.Next(ctx, source, stopWait)`；`Lost` 并入 `lostReply`；`StopDone` 且无输入时继续等；Stop 回复开启的回合设 `stopHookActive`（`chat_loop.go:20-40,240-270`）。
- 取到一行后先 `idle.Touch`，再判断本地命令与 `:` 命令（`:compact`、`:go`、`:nudge`、`:model` 等），其余进入回合；回合返回后若 `ExitPending` 则 `Close(CloseExit)` 并等 `Done`（`chat_loop.go:177-194`）。
- 接管与回合中拒绝依赖 `Inbox.Busy()`（`host/session.go:210-219`，`host/guard.go:19`），`Inbox.SetBusy` 由前端在回合前后调用（`chat/chat_input.go:245-248`，`chat_turn.go:297,310,386`；ACP 在 `acpserver/server.go:398,412`）。
- `Session.Start` 执行 SessionStart、建立后台 Stop、标记 started；只有 started 的会话 `Close` 才结算排队投递并执行 SessionEnd（`host/session.go:412-427`，`host/close.go:80-85`）；chat 在 `chat.go:518` 调用。
- follow_up 的优先：chat 回合中按 Tab 排的消息在回合结束后先于投递与任务唤醒运行，并在开始前打断刚启动的 Stop 等待（`chat_turn.go:161-176,517`，`followup.go:118-137`）。

回合驱动（`internal/chat/chat_turn.go`）：

- 非 push 回合取 held 会话消息（键盘输入时作为 PreInjected、注入输入时并入正文）与其 ID；push 回合不取（`:218-251`）。
- 投递批次 `NextResult.Batch` 在任何退出路径都要 `SettleTurn`（`:253-262,406`）；交还插话的 `pre` 作为下一回合的 PreInjected，排在 held 之后（`:231-247,336`）。
- 首条消息 `SetSessionTitle` 并更新终端标题（`:266-275`）；UserPromptSubmit 与其 additionalContext、`lostReply` 并入（`:276-290`）；`stopHookActive || bgStop.TakeBlocked()`（`:295`）；`BeginTurn` → 插话入口 `SetSteerable` → `Turn.Run`（PostToolUse 在事件回调里）→ `CloseInput` → `End`（`:308-386`，`steering.go:72,266`）。
- 回合后：nudge 判断（`:369-375`）、交还插话计算与结算（`:395-406`）、错误与取消分类（`:416-458`）、Stop hook 同步或后台启动（`:463-474`）、`idle.EndTurn`（`:476`）、自动推回与 `:go` 链（`:480-503`）、完成回合把交还插话作为下一回合并 `SettleSendSteers(ids, nil)`、取消或失败回合按 discarded 结算并放回输入行（`:505-518`，`:176`）。

审批与 PreToolUse：

- `wiring.OpenCLI` 在 chat 模式造 `tools.BindableAsker`（`runtime_options.go:286-302`）；写审批、规则落盘追问、目录外访问、危险删除、子 agent 问题、记忆确认都经它提问；未绑定时返回 `ErrCannotAsk`，按拒绝处理（`asker.go:98-128`）。
- `toolGate`（`chat/hooks_gate.go`，94 行）只依赖 `internal/hooks`、`host.EventRecorder`、i18n，不涉及终端；拒绝、出错都拒绝调用（fail closed）；目录取 `os.Getwd()`（`:38`）。

目录：

- `OpenCLI` 的工作区取 `appconfig.ResolveWorkspacePath()`（配置 `workspace`，否则进程目录），规则目录取 `os.Getwd()`，并在 `:322` 覆盖调用方的 `Workspace`；`capabilities.go:308`、`manifest.go:593`、`rules.go:87`、`config/approval_rules.go:103` 只在工作区为空时回退到它。新会话记录的 cwd 取 runtime 的工作区（`personal/runner_sessions.go:155`）。
- 日志由命令入口 `wiring.SetupLogging` 设置一次（`wiring/logging.go:30`），不在 `OpenCLI` 内；`OpenCLI` 内的 `sync.Once` 只用于一次性告警与回收站清理（`capabilities.go:296`，`trash_purge.go:13`）。ACP 已在一个进程里按会话目录开多个 runtime（`acpserver/hosted.go:140-165`），走的是 `wiring.Open`，不是 chat 模式。

任务：`tasks.Manager.Running(sessionID)` 返回会话运行中的后台任务（`pkg/agentcore/tasks/tasks.go:799`）。

行为基线：一期 T11 的 chat 行为基线 `test/ptye2e/chat_host_char_test.go`（8 组）与 `internal/personal/hold_char_test.go`；全量 ptye2e Windows 约 990s、容器约 2400s。

适用规范：SR1403、SR1405/SR1405.1（两个使用方 chat、web，且一期设计已把这部分划给宿主核心）、SR1409、SR1410；GR104、GR108、GR109、GR110；SR2002、SR2004。

## 总体方案

一句话：**chat 前端只剩“读键盘、画屏幕、解释 `:` 命令”，其余全部由宿主核心按固定顺序驱动；前端在几个固定点被回调。**

```text
             ┌──────────────── host.Session.Run(front) ─────────────────┐
             │ Start（SessionStart）                                      │
             │ loop:                                                     │
             │   front.BeforeRead(waitingStop)                           │
             │   input ← front 自己的排队行 | Inbox.Next(src, stopWait)   │
             │   （Lost、StopDone、stopHookActive、打断 Stop 等待）        │
             │   decision ← front.Intercept(input)  ── 本地命令/`:`命令    │
             │   runTurn(decision.Turn)                                  │
             │     SetBusy · held · 批次 · hooks · 标题 · BeginTurn        │
             │     SetSteerable · Run(PostToolUse) · front.AfterAnswer     │
             │     CloseInput · End · 结算 · 交还插话 · Stop 启动 · EndTurn │
             │   next ← front.AfterTurn(report)  ── push 回合（`:go`）     │
             │   ExitPending → Close → Done                              │
             └──────────────────────────────────────────────────────────┘
  host.Open 另做：按 Dir 设会话目录；绑定 Asker → 填 ID → Frontend.Ask；
                  装 PreToolUse 门；在状态变化点发 State
```

| 职责 | 二期后由谁做 |
|---|---|
| 取输入、Stop 等待与打断、`Lost`、`stopHookActive` | 宿主（`loop.go`） |
| 前端自己排的 follow_up 优先于投递与唤醒 | 宿主向前端取（`LoopFront.TakeFollowUp`），取到时先打断 Stop 等待 |
| `Inbox.SetBusy`、`SetSteerable`、`CloseInput` | 宿主（`run_turn.go`） |
| held、投递批次与结算、hops、交还插话、`SettleSendSteers` | 宿主 |
| SessionStart/End、UserPromptSubmit、PostToolUse、Stop、PreToolUse | 宿主 |
| 首条消息命名 | 宿主写库并发 `NoticeTitle`；chat 更新终端标题 |
| 空闲整理的 Touch/Pause/EndTurn | 宿主 |
| `ExitPending` 后 `Close`、等 `Done` | 宿主 |
| 本地命令、`:` 命令、`:compact` 等 | 前端（`Intercept` 返回已处理） |
| nudge 判断 | 前端（`AfterAnswer`，回合上下文仍有效时） |
| `:go` 链与自动推回 | 前端（`AfterTurn` 返回 push 回合） |
| 交还插话的呈现 | 前端（`ReturnSteers`：chat 放回输入行） |
| 渲染、终端标题、长回合通知、输入错误（Ctrl-C、EOF）的解释 | 前端 |

## 架构

### 代码组织

参照一期（`internal/host` 宿主核心、`internal/chat` 与 `internal/acpserver` 两个前端、`internal/wiring` 装配、`layering_test.go` 守卫）与 gofer（入口薄）。

| 位置 | 内容 |
|---|---|
| `internal/host/loop.go`（新） | `Session.Run(LoopFront) error`；`LoopFront` 接口；取输入、Stop 等待、Lost、follow_up 优先、退出收尾 |
| `internal/host/run_turn.go`（新） | 回合驱动：`TurnRequest`、`TurnReport`；held、批次、hooks、标题、结算、交还插话、Stop 启动 |
| `internal/host/hooks_gate.go`（迁入） | PreToolUse 门，自 `internal/chat/hooks_gate.go`；目录取会话 `Dir` |
| `internal/host/ask.go`（新） | 绑定 `BindableAsker`：填 `Question.ID`、发 `State.Waiting`、调 `Frontend.Ask`；退出时解绑 |
| `internal/host/state.go`（新） | 组装并发出 `State`（阶段、等待、队列、后台任务数、会话信息） |
| `internal/host/open_options.go`、`session.go`、`register.go` | 新选项 `Dir`、`Asker`、`SetCallRewriter`；`os.Getwd()` 三处改取 `Dir`（空时仍取进程目录） |
| `internal/host/frontend.go` | 新 Notice 种类 `NoticeTitle`；`State` 字段补全注释 |
| `internal/chat/` | `chat_loop.go`、`chat_turn.go` 改为 `LoopFront` 实现；`hooks_gate.go` 删除；`chatAsker` 成为 chat `Frontend.Ask` 的实现 |
| `internal/wiring/session.go`（新） | `OpenChatSession(ctx, SessionSpec) (*ChatSession, error)` |
| `internal/wiring/runtime_options.go` | `Options.Dir` |
| `internal/cli/run.go`、`chat.go` | chat 分支改用 `OpenChatSession` |

组装放 `internal/wiring` 而不是 `internal/cli`：它只构造依赖与连线（任务管理器、hooks、runtime、释放顺序），属于 GR108 的装配层；`cli` 只保留参数解析与 cwd 交互检查（问人属于命令行交互）。

依赖方向不变：`cli → wiring`、`cli → chat → host`、`acpserver → host`、`host → personal、personal/process、hooks、pkg/agentcore/tools`。`internal/host/layering_test.go` 的禁止清单不变（`internal/chat`、`internal/acpserver`、`internal/cli`、`internal/wiring`、终端包），另加 `internal/web`。

### 接口草案（签名在实施计划定稿）

```go
// LoopFront 是会话循环回调前端的固定点。
type LoopFront interface {
    // BeforeRead 在等下一个输入前调用（chat 画提示符）；返回 false 结束循环。
    BeforeRead(waitingStop bool) bool
    // TakeFollowUp 取前端自己排的下一条（chat 的 Tab 排队、web 的行队列），先于投递与唤醒。
    TakeFollowUp() (Input, bool)
    // InputError 解释输入源的错误（chat：Ctrl-C 提示、EOF 退出）。
    InputError(err error) LoopAction
    // Intercept 决定一个输入：前端已处理（本地命令）、退出，或作为回合运行。
    Intercept(in Input) Decision
    // AfterAnswer 在回合正常产出答案、回合上下文仍有效时调用（chat 的 nudge）。
    AfterAnswer(ctx context.Context, rep *TurnReport)
    // AfterTurn 在回合收尾后调用；返回 push 回合时立即运行它（chat 的 :go、自动推回）。
    AfterTurn(rep TurnReport) (*TurnRequest, bool)
    // ReturnSteers 交还取消或失败回合的插话（chat 放回输入行）。
    ReturnSteers(texts []string)
}

type TurnRequest struct {
    Input         Input       // 文本、图片、来源、Injected、Hops
    Batch         []Queued    // 本回合携带的投递
    Pre           []personal.Steer // 上一回合交还、本回合先注入的插话（排在 held 之后）
    Push          bool        // push 回合：不取 held 消息
    SystemContext string      // 前端附加（chat 的 `!!` 结果）
}

type TurnReport struct {
    Result     personal.RunResult
    Err        error
    Outcome    TurnOutcome // Aborted、Exited、DeliveredCount、Unaccepted
    Completed, Cancelled bool
    Returned   []personal.Steer // 未送达的插话
    Elapsed    time.Duration
}
```

`Decision` 为 `{Handled}`、`{Quit}` 或 `{Turn: &TurnRequest}`；`LoopAction` 为继续、退出或带错误退出。`Intercept` 收到的 `Input` 已带 `Source`、`Injected`、`Hops` 与投递批次，前端不需要再看 Inbox。

### 审批提问与 State

- `OpenOptions.Asker`（chat 模式 runtime 的 `BindableAsker`）非空时，`Open` 绑定宿主自己的 asker：
  1. 生成 `Question.ID`（会话内唯一，例如 `q-<序号>`），`CallID` 保留出处填写的值；
  2. 发 `State`（Phase=waiting，Waiting={ID, CallID}）；
  3. 调 `Frontend.Ask(ctx, q)`，ctx 是提问出处的 ctx（回合取消即撤销）；
  4. 返回后发 `State`（回到 turn）。
  `Close` 的退出序列在 `StepUnbindAsker` 解绑（现在由 chat 做，改为宿主做）。
- `State` 在以下点发出整份快照：`Start`；`BeginTurn` 与 `End`；提问进出；Stop 等待开始与结束；`Submit`、投递入队、取走后队列计数变化；任务唤醒与任务结束通知（`Tasks.Running` 取 `tasks.Manager.Running(sessionID)` 的长度）；`Close`。`Session` 字段为 ID、Title、Model、Mode、Cwd。
- chat 继续忽略 `State`（终端行为不变）；ACP 照旧不映射。

### 会话目录

- `wiring.Options.Dir` 非空时：`Workspace = RuleCWD = Dir`，不读进程目录和配置项 `workspace`，不 `Chdir`；其余回退点只在工作区为空时触发，因而不会触达。`Dir` 为空时保持现状（chat、run）。
- `host.OpenOptions.Dir` 非空时：会话的 cwd（hook 事件 `CWD`）、登记记录的 `Cwd`、短名目录、PreToolUse 门的目录都取它；为空时取 `os.Getwd()`（现状）。
- chat 仍按现状先做 cwd 检查（可能 `Chdir`），再以进程目录作为 `Dir` 传入：结果与现在一致。
- `OpenChatSession` 在同一进程可多次调用、各自独立：每次一套任务管理器、hooks 客户端与 runtime；验收用两个不同 `Dir` 的会话并行跑工具来证明。

## 关键流程

### 一个回合（`run_turn.go`）

1. `Inbox.SetBusy(true)`；`idle.Pause`。
2. 非 push 回合：取 held 消息与 ID（键盘输入作为 PreInjected 放在 `Pre` 之前；注入输入并入正文）。
3. 首个回合且会话是本次新建：写标题，发 `NoticeTitle`。
4. UserPromptSubmit（带 Injected）→ additionalContext；`lostReply` 并入；Stop 续跑标记取 `stopHookActive || bgStop.TakeBlocked()`。
5. `BeginTurn` → `SetSteerable(true)` → `Turn.Run`（事件回调里发 PostToolUse）。
6. 正常产出答案时调 `front.AfterAnswer`。
7. `CloseInput` → `End`；`SetBusy(false)`。
8. 计算交还插话（`result.ReturnedSteers` 与 `Outcome.Unaccepted`）；`SettleTurn(batch, heldIDs, completed)`；任何提前返回的路径也结算（失败）。
9. 启动 Stop：同步 `StartStop`，或后台 `BackgroundStop.Start`（失败时退回同步）；保存 StopWait 给下一次取输入。
10. `idle.EndTurn`。
11. `front.AfterTurn` 返回 push 回合时立即运行（回到 1）；否则：完成的回合有交还插话 → 作为下一回合运行，先 `SettleSendSteers(ids, nil)` 并打断刚启动的 Stop 等待；取消或失败 → `SettleSendSteers(ids, ErrDiscarded)`，`front.ReturnSteers`。
12. 回合中 `Close` 过（`Outcome.Exited` 或 `ExitPending`）：结束循环，进入退出收尾。

顺序与 chat 现在一致（逐条对应“已确认事实”里的行号），这是行为基线要固定的东西。

### 取输入（`loop.go`）

1. `front.BeforeRead(waiting != nil)`。
2. `front.TakeFollowUp()` 有内容：打断 Stop 等待（回复并入 `lostReply`），返回它。
3. 否则 `Inbox.Next(ctx, src, stopWait)`：`Lost` 并入；`StopDone` 且无输入时继续等；Stop 回复开启的输入设 `stopHookActive`；`Interrupted` 时丢弃等待。
4. 输入源错误交 `front.InputError`；被接管（ctx 原因为 `TakenOverError`）时结束循环。
5. 有输入时 `idle.Touch`，交 `front.Intercept`。

### 退出

- `front.Intercept` 返回退出、输入源 EOF、或回合后 `ExitPending`：`Close(CloseExit)`，等 `Done`，`Run` 返回。
- 被接管：`Run` 返回 `TakenOverError`，前端报告。
- `ExitHooks`（退出告警计数、Asker 解绑、恢复标题、关闭输入）不变；Asker 解绑改由宿主执行，`ExitHooks` 去掉这一步。

## 安全、数据、运维与回滚

安全：

- PreToolUse 门只是换了包，判定逻辑、fail closed 与 trace 记录不变；装配点从 `chat.Run` 移到 `host.Open`，条件仍是 hooks 配置了 ToolGate 且 runtime 提供 `SetCallRewriter`。反向验证：去掉装配后，“PreToolUse 拒绝”用例必须失败。
- 审批提问：解析、规则持久化、审批策略都不变；变化只在“谁绑定 Asker”。未绑定（没有前端可答）时仍返回 `ErrCannotAsk`、按拒绝处理。
- `Dir` 只缩小或等于现在的范围：chat 传入的就是现在的进程目录；以后的使用方必须显式传入会话目录。

数据：不改存储结构、登记格式、socket 请求；标题、held、结算、回执写入路径不变（GR109：沿用现有错误处理，迁移时不得改为忽略）。

运维：无新配置项。

回滚：回退版本即可，没有数据迁移。

测试与验收：

- 迁移前先补基线（`test/ptye2e`，两平台），一期 T11 没覆盖到的：
  1. push 回合（`:go`）不吞 held 会话消息；
  2. 完成回合的交还插话作为下一回合运行，`send --steer --wait` 收到 running；取消回合的交还插话放回输入行，`--wait` 收到 discarded；
  3. 同步 Stop hook 等待中，回合中按 Tab 排的消息到来：等待被打断、hook 回复并入下一回合；
  4. Stop hook 的 block 续跑：第二次 Stop 带 `stop_hook_active=true`；
  5. PreToolUse 返回 deny：调用被拒，trace 有 hook 事件；
  6. SessionStart 的 additionalContext 进入首回合；SessionEnd 在退出时执行；
  7. 回合中 `--takeover` 被拒（takeover_busy）；
  8. 首条消息命名会话，终端标题随之变化。
  基线在迁移前的 main 上先通过，迁移后不改断言再通过。
- 宿主测试（`internal/host`，无界面测试前端，假模型）：多轮、插话三种处置、投递在空闲时开回合、follow_up 优先、任务唤醒、Stop 续跑与打断、PreToolUse 拒绝、提问带 ID 且 `State` 依次为 turn→waiting→turn、`Tasks.Running` 计数、被接管、退出收尾与 `Done`。
- 目录：同一进程两个不同 `Dir` 的会话并行，各自的 `shell_exec` 目录、规则来源、hook 事件 `cwd`、登记 `Cwd` 正确；`Dir` 为空时与现状一致。
- 全量 ptye2e 两平台、`go test -race ./...`、staticcheck、Windows `go test ./...`；suga-verify 工作流通过。
- 反向验证：去掉 `SetBusy`（第 7 项失败）、去掉打断 Stop 等待（第 3 项失败）、去掉 push 标志（第 1 项失败）、去掉 PreToolUse 装配（第 5 项失败）、去掉 ID 填写（宿主测试失败）、`Dir` 改回 `os.Getwd()`（目录测试失败）。
- GR104：`chat_turn.go` 与 `chat_loop.go` 变小；新文件各 ≤1000 行。GR110：chat 命令现有分发测试照旧。

## 决策

- D1 范围（用户 2026-12-14“按最优设计来，先做宿主核心二期”）：会话循环与回合驱动整体下沉，不只下沉回合驱动（web 0.7 的 D13 不够，R7S-5、R7S-6）。
- D2 前端回调用固定点（`LoopFront`），不用事件订阅：chat 的 nudge 需要在回合上下文仍有效时同步判断，`:go` 需要决定下一回合，这些是“问前端”，不是“告诉前端”。
- D3 PreToolUse 门进 `internal/host`（不进 `internal/hooks`）：它要写 trace（`host.EventRecorder`）并取会话目录，与宿主的 hooks 记录同处；`internal/hooks` 保持只管 hook 进程调用。
- D4 Asker 由宿主绑定：一期设计已写“宿主补 ID”“Ask 经 Frontend”，二期实现它；前端只实现 `Frontend.Ask`。
- D5 会话目录显式传入（`Dir`），不在进程内 `Chdir`：一个进程托管多个目录的会话时只能这样。chat 保持现在的 cwd 检查与 `Chdir`，再把结果作为 `Dir` 传入。
- D6 组装进 `internal/wiring`（`OpenChatSession`），理由见“代码组织”。
- D7 ACP 不改为 `Session.Run`：ACP 的回合由客户端 Prompt 发起，没有“取下一个输入”的循环；强行套用会改变 ACP 行为，不在本期。
- D8 先补基线再迁移，基线断言迁移后不改。

## 待确认事项

- Q1（推荐已写入，待用户确认）：二期只服务 chat 与后续 web；ACP 保持一期的接法（D7）。
- Q2（推荐已写入，待用户确认）：`suga run` 不改。
- Q3（推荐已写入，待用户确认）：二期完成后单独发一个版本（终端行为不变、内部重构），还是与 web 一期一起发。推荐与 web 一起发：二期本身没有用户可见变化。

## 结论与人工计划 Gate

本设计确定宿主核心二期的边界：会话循环与回合驱动下沉、PreToolUse 门与审批提问转交进宿主、`Question.ID` 与 `State` 补齐、会话按自己的目录组装与登记，chat 改用且行为不变。两轴评审通过后请求用户批准；批准只授权编写实施计划，不授权实施。

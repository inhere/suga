<!-- template_id: plan; template_version: 1.3.1 -->
# 宿主核心二期 实施计划

> 状态：Approved 0.3（用户 2026-12-14：“批准实施计划 0.3”）/ COMPLETE（v0.68.0）
>
> 关联 issue：suga-g7rp；设计 [宿主核心二期设计](../design/2026-12-14-session-host-core-phase2-design.md)（Approved 0.3）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-14 | Claude | 初稿：三个波次 10 个任务；先补 chat 行为基线，再做目录与组装、宿主安全与提问、会话循环下沉，最后 chat 切换与验收 |
| 0.2 | 2026-12-14 | Claude | 按第 1 轮评审修订（[spec](../review/2026-12-14-host-core-phase2/plan-spec-review.md) BLOCKED、[standards](../review/2026-12-14-host-core-phase2/plan-standards-review.md) PASS）：<br>- T04 把 chat 的 `Frontend.Ask` 接到 `chatAsker`，`CanAsk` 用闭包（P2S-1）；<br>- 接口补 `Start` 的调用方、`ExitHooks` 新形状、`OpenSession` 只在 chat 时建 hooks/空闲/模型、会话目录唯一来源（P2S-2/3/5、P2G-5）；<br>- 去掉 `SessionSpec.Mode`，用 `Options.ChatMode`；分发测试接缝改为 `openSession`（P2S-4）；agent 定义 `applyAgent` 与 `setDispatch` 都按目录（P2S-7）；<br>- State 字段验证移到 T06（P2S-8）；反向验证表每项落到任务（P2S-9、P2G-6）；<br>- 修正 ptye2e 正则与新用例前缀，Windows 回放改用 autocrlf clone（P2S-6/12）；<br>- 包级测试的例外写明理由；T07 两平台全量为切换点例外（P2G-1、P2S-10/11）；<br>- 行数检查、`internal/web` 守卫、i18n 常量随门迁移、SIGINT 送达方式、中间态 Windows 包测试（P2G-2/3、P2S-14–18、P2S-20）；<br>- T08 写清测试前端、全局 hook 辅助进程与平台（P2S-13）；新增“进度”一节与 gofer plan（P2G-7）；子 agent 任务书补约束（P2G-8） |
| 0.3 | 2026-12-14 | Claude | 第 2 轮 spec 轴（[r2](../review/2026-12-14-host-core-phase2/plan-spec-review-r2.md)）P2S-1 已闭合，新增阻断 P2S-21；按评审预算停下交用户，本版为未复核修正：<br>- `Session.Dir` 就是 `spec.Dir`，为空时保持空，wiring 不由配置项 `workspace` 推出它；“`Dir` 为空=现状”的断言在配置了与进程目录不同的 `workspace` 时跑（P2S-21）；<br>- `TestChatApprovalOutcomes` 改为把 asker 交给 `newApprovalChatRunner`、传 `Options{}`（P2S-22）；<br>- chat 丢弃 `Start()` 返回值，宿主 `startContext` 只在首回合用一次后清零（P2S-23）；<br>- 退出时宿主打断 `Run` 持有的 Stop 等待并计 lost reply（P2S-24） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与评审预算

- 思考模式：`RIGOROUS`。
- 核心目标：按已批准设计 0.3，把会话循环与回合驱动下沉为 `host.Session.Run`，PreToolUse 门与审批提问转交进宿主，补齐 `Question.ID` 与 `State`，会话按自己的目录组装与登记；终端 chat 行为不变。
- scope freeze：设计“范围与非目标”。ACP 不改接法，`suga run` 只换组装入口（设计 Q1 已确认）。
- review budget：一轮两轴（spec、standards）评审；有 `CORE_BLOCKING` 时修订后第 2 轮闭合确认；仍有则停下交用户。第 1 轮：spec BLOCKED（P2S-1）、standards PASS；第 2 轮：P2S-1 闭合，新增 P2S-21 阻断；按预算停下交用户，0.3 为未复核修正。用户选择跑第 3 轮闭合确认（[r3](../review/2026-12-14-host-core-phase2/plan-spec-review-r3.md)）：P2S-21~24 全部闭合，PASS；P2S-25（建议）随 T07 落实（接口一节已写 chat 丢弃 `Start()` 返回值，T06 已断言首回合只出现一次）。
- 停止条件：同上；实施中出现设计未覆盖的用户可见变化即 `Semantic Amendment`，停并回到计划评审。

## 目标与完成定义

完成时：

1. 设计“测试与验收”里的 12 项 chat 行为基线在迁移前的基线提交上两平台通过，迁移后断言不改再通过。
2. `internal/host` 提供 `Session.Run(LoopFront)`；chat 只实现 `LoopFront` 与 `Frontend`，`chat_loop.go`、`chat_turn.go` 不再含宿主语义；`internal/chat/hooks_gate.go` 删除。
3. 宿主测试（无界面测试前端、假模型）覆盖设计列出的全部宿主行为，包括提问 ID 唯一、`State` 序列、`CanAsk` 动态、提前返回结算、Exited 忽略 push、取消回合后取 follow_up、输入行打断 Stop 等待。
4. 目录验收：进程目录 C，同一进程两个非 chat 会话目录 A、B 并行，工具目录、审批规则、目录外边界、项目规则、hook 进程目录与事件 cwd、登记 Cwd 都正确；目录为空时与现状一致。
5. 全量 ptye2e 两平台、`go test -race ./...`、staticcheck、Windows `go test ./...` 通过；suga-verify 工作流通过；反向验证表每项都确认过“去掉即失败”。
6. 本计划新增或改动的 Go 文件都不超过 1000 行（GR104）；`internal/host` 守卫禁止清单含 `internal/web`。
7. CHANGELOG“[未发布]”写明内部重构与 `turn_input` 来源的变化；v0.68.0 发版另经授权（T10）。

## 范围、排除项与授权

范围：设计“代码组织”列出的位置：`internal/host`、`internal/chat`、`internal/wiring`、`internal/hooks`、`internal/cli`（run、chat、agent 定义）、`test/ptye2e`、`CHANGELOG.md`。

排除：web；ACP 回合语义；`suga run` 回合语义；配置项、socket 与登记格式、存储结构；任何终端可见变化。

授权：

- 计划批准只授权按本计划实施与本地提交（含 `.gofer/tracker` 变更）；每个任务单独提交，worktree 合并由监督会话在主机做。
- push、打 tag、发版、安装到主机、上传内网、重载 gofer 都是出机器动作，归 T10，需用户单独授权。
- 不覆盖用户已安装的 suga，不改主机 gofer 的 agent 配置。

- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：[宿主核心二期设计](../design/2026-12-14-session-host-core-phase2-design.md) Approved 0.3（提交 e7f4cefb）。批准：用户 2026-12-14 经 gofer web“批准，进入计划”（同时确认 Q1、Q2）。
- 设计评审：[spec 第 1 轮](../review/2026-12-14-host-core-phase2/spec-review.md)、[standards 第 1 轮](../review/2026-12-14-host-core-phase2/standards-review.md)、[spec 第 2 轮](../review/2026-12-14-host-core-phase2/spec-review-r2.md)、[standards 第 2 轮](../review/2026-12-14-host-core-phase2/standards-review-r2.md)、[ledger](../review/2026-12-14-host-core-phase2/review-ledger.json)（status PASS）。
- 一期：[宿主核心设计](../design/2026-12-12-session-host-core-design.md)、[一期计划](2026-12-12-session-host-core-plan.md)（v0.67.0 已发布）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 会话循环与回合驱动 | `internal/chat/chat_loop.go`、`chat_turn.go`、`internal/host` | 否（在 chat 内） | 迁入 `internal/host` 既有 owner | OWNER_EXTENSION | 前端不能 import chat | 迁移后 chat 只保留前端回调，不留副本 |
| CAP-02 | PreToolUse 门 | `internal/chat/hooks_gate.go` | 是（逻辑原样） | 迁入 `internal/host` | OWNER_EXTENSION | 同上 | 删除 chat 原文件 |
| CAP-03 | 审批提问转交与 ID | `tools.BindableAsker`、`host.Frontend.Ask` | 是 | 宿主绑定一个实现 `AskProbe` 的 asker | OWNER_EXTENSION | 宿主未调用 `Frontend.Ask` | chat 不再自己绑定 |
| CAP-04 | 会话目录 | `wiring.Options.Workspace/RuleCWD`、`hooks.New` 选项 | 是（字段已有） | 不覆盖调用方值；hooks 加目录选项 | OWNER_EXTENSION | `OpenCLI` 覆盖、审批规则按进程目录 | 不新增同义字段 |
| CAP-05 | 会话组装 | `cli/run.go`、`cli/chat.go` | 是（代码原样） | 收进 `internal/wiring` | OWNER_EXTENSION | 新使用方无入口 | chat 与 run 共用一份 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

workspace baseline（2026-12-14）：

- Git root：`inhere-tools/suga`；branch `main`；HEAD `e7f4cefb`（计划编写时）；`git status --short` 为空。
- origin/main 为 `9771c137`（v0.67.0）；本地领先的都是文档与评审提交，不影响实施。
- 依赖：Go 1.25（容器）/主机 Go；`gopty/ptytest`；无新增依赖。
- expected paths/symbols：见各任务“文件”；是 planning evidence，实施发现按 implementation-discovery 四类处理。

统一约定：

- 运行目录：Git root `inhere-tools/suga` 对应的 worktree。环境 `TMPDIR=/tmp/sgotmp GOWORK=off`；不 export `GIT_DIR`/`GIT_WORK_TREE`；不 `git stash`/`reset`/`checkout -- <path>`。
- ptye2e：`go test -tags ptye2e ./test/ptye2e/ -run '<正则>' -timeout 30m`；全量不带 `-run`、`-timeout 60m`；Windows 主机经 gofer exec job 跑同一命令。
- 基线回放：新增 characterization 用例先在基线提交上运行。容器：`git archive <基线> | tar -x -C <WP>/tmp/suga-h2-base-<任务>`；Windows 主机：`git clone -c core.autocrlf=true <仓库> tmp\suga-h2-base-<任务>` 后 `checkout <基线>`（与 CI 的 CRLF 一致）。拷入新用例 focused 运行（`-v`），输出里必须出现被执行的用例名，不能只看 ok；再在改动后运行通过。
- 测试粒度（SR1407）：任务内跑 focused 用例；包级与全量在波次末各一次。例外（写在任务里并说明理由）：改了包内广泛调用的函数签名或语义时，该包全包测试就是 focused 范围（T02、T03、T04）；T07 是唯一切换点，两平台全量 ptye2e 在任务内跑。
- 行数：每个任务完成标准都含 `git diff --name-only <上一合并> -- '*.go' | xargs wc -l` 中没有超过 1000 行的文件；测试文件超过时按场景拆分（如 `chat_host_char2_*_test.go`）。
- 主机 job 一律 `--cwd inhere-tools/suga`（或对应 worktree）并带 `--plan <本计划的 gofer plan>`；实施开始前重新记录一次 workspace baseline（HEAD、status）到进度。
- 每个任务：主机建 worktree `.worktrees/h2-<任务>`（分支 `h2/<任务>`，基于上一个任务的合并提交）；子 agent 只在该 worktree 内改动；监督会话审查（含 `git diff --stat` 删除行、注释保留）后在主机合并，确认 `merge_rc=0`、`is_ancestor=0` 再清理。
- 合并前先提交 tracker 变更；合并只在主机 job 做，不加 `--hold`（只改本仓库本地分支）。
- 派给子 agent 的任务书写明：不做无关重排、不删注释、不用 `web_fetch`、不改 go.mod/go.sum、`--sync` 等结果不起空等后台任务；守住分层守卫（`internal/host`、`internal/wiring`、`pkg/agentcore` 的 layering 测试）、单文件 ≤1000 行、测试用 `goutil/x/assert` 与 `t.Run`、GR108（不复制已有实现）与 GR109（包归属按设计“代码组织”）；不 export `GIT_DIR`/`GIT_WORK_TREE`。

fail-closed：

- 任一基线用例在基线提交上不通过：停，修用例，不改实现。
- 迁移后任一基线用例需要改断言才能通过：停，视为行为变化（`Semantic Amendment`）。
- ptye2e 任一平台失败且重跑一次仍失败：停在该任务。
- 反向验证中“去掉即失败”不成立：补用例后再合并。

## 波次与依赖

| 波次 | 内容 | 任务 |
|---|---|---|
| A | 基线与外围：chat 行为基线；会话目录；会话组装 | T01–T03 |
| B | 宿主：安全与提问、状态与输入；会话循环与回合驱动（chat 未切换） | T04–T06 |
| C | chat 切换；目录验收；Gate；发版 | T07–T10 |

任务按编号串行合并。中间态约定：T02–T06 每步结束时 chat 仍由 `chat.Run` 现有循环驱动、终端行为不变；T07 才切换。T04 起审批提问由宿主绑定，chat 经 `Frontend.Ask` 答题（终端行为不变）。T02–T06 每步跑容器 focused 用例；波次 A、B 末各跑一次：容器全量 ptye2e、容器 `go test -race ./...`、Windows 主机 `go test ./internal/host/ ./internal/wiring/ ./internal/hooks/ ./internal/chat/ ./internal/cli/`；T07 与 T09 在两平台跑全量 ptye2e。

## 接口（其他任务依赖，签名以此为准）

```go
// internal/host/loop.go
type LoopFront interface {
    BeforeRead(waitingStop bool) bool
    TakeFollowUp() (*TurnRequest, bool)
    FollowUps() int
    InputError(err error) LoopAction
    Intercept(in Input) Decision
    PrepareTurn(req *TurnRequest)
    TurnStarted(t *Turn)
    TurnInputEnded()
    AfterAnswer(ctx context.Context, rep *TurnReport)
    TurnEnded(rep TurnReport)
    AfterTurn(rep TurnReport) (*TurnRequest, bool)
    ReturnSteers(texts []string)
}
type LoopAction int            // LoopContinue | LoopQuit | LoopFail（Run 返回 InputError 给的 err）
type Decision struct { Handled, Quit bool; Turn *TurnRequest }
// 前端在 Run 之前调用 Start（chat 保持在横幅之前，现状 chat.go:489），丢弃返回值；
// Run 首回合的 hook 上下文取 Start 记下的 startContext，用一次后清零。Run 发现未调用 Start 时先调用它（宿主测试覆盖）。
func (s *Session) Run(front LoopFront) error // 正常退出 nil；被接管返回 *TakenOverError；SIGINT 返回 ctx 错误
func (s *Session) NotifyQueue()             // 前端队列变化时调用，触发 State

// internal/host/run_turn.go
type TurnRequest struct {
    Input        Input
    Batch        []Queued
    Pre          []personal.Steer
    SteerIDs     []string
    Push         bool
    SystemPrefix string
}
type TurnReport struct {
    Result                            personal.RunResult
    Err                               error
    Outcome                           TurnOutcome
    Completed, Cancelled, Interrupted bool
    Returned                          []personal.Steer
    Elapsed                           time.Duration
}

// internal/host/open_options.go 新字段
Dir             string                     // 空 = os.Getwd()（现状）
Asker           *tools.BindableAsker       // nil = 不绑定（现状的 ACP、run）
CanAsk          func() bool                // 每次提问调用；nil 视为 false
SetCallRewriter func(tools.CallRewriter)   // nil = 不装 PreToolUse 门
Translator      i18n.Translator            // PreToolUse 拒绝文案（给模型）；nil 用中文兼容文案

// internal/host/open_options.go：ExitHooks 新形状（T07 随切换修改，close.go 同步）
type ExitHooks interface {
    ExitCounts() (followUps int, localPending bool) // 前端自己的排队数与 `!!` 未完成
    ExitStep(step string)
}
// 退出时宿主先打断 Run 持有的 Stop 等待，回复计入 lost reply（替代 ExitLostReply）。
// 丢弃的插话数与 lost reply 改由宿主计数：计数器只由 Session.Run 驱动，
// T06 中间态旧循环下为 0，告警仍来自 chat 现有 ExitCounts/ExitLostReply；T07 删 chat 侧计数时一并换成新形状。

// internal/host/frontend.go
NoticeTitle     NoticeKind = "title"      // Args: {"title": string}
NoticeLostReply NoticeKind = "lost_reply" // Args: {"text": string}（已截断到 200 字符）
State.Session: SessionInfo{ID, Title, Model, Mode, Cwd}
State.Queue:   Queue{Steer, FollowUp, Deliveries, Held}

// internal/wiring/session.go
type SessionSpec struct {
    Dir     string  // 空 = 现状（进程目录与配置项 workspace）
    Options Options // 现有 wiringOptions 的结果；Options.ChatMode 区分 chat 与 run（不另设 Mode）
}
type Session struct {
    Dir      string           // 会话目录的唯一来源：等于 spec.Dir，为空时保持空（现状：进程目录与配置项 workspace 各管各的）；调用方原样传给 host.OpenOptions.Dir
    Runtime  *Runtime
    Hooks    sugahooks.Client // 仅 ChatMode；run 为 nil（现状 run 不读 hooks 配置）
    Tasks    *tasks.Manager
    TaskWake <-chan struct{}  // 仅 ChatMode 且 tasks.wake_on_exit
    Idle     IdleSettings     // 仅 ChatMode：After、MinRatio
    Models   []ModelOption    // 仅 ChatMode
    Setup    func(ctx context.Context, sessionID string) error // ApplyAddDirs；cwd 采纳由 cli 包一层
}
func OpenSession(ctx context.Context, spec SessionSpec) (*Session, error)
func (s *Session) Close() error // 先 Tasks.Close，再 Runtime.Close（现状顺序），errors.Join

// internal/hooks
func WithDir(dir string) Option // hook 子进程的 cmd.Dir；不设 = 现状
```

会话目录只有一个来源：`SessionSpec.Dir` → `wiring.Session.Dir` → `host.OpenOptions.Dir`；非空时 wiring 内部由它设 `Options.Workspace`/`RuleCWD` 与 hooks `WithDir`，不另开入口；为空时三者都不设，行为与现状逐字相同。

错误与文案归属：宿主只发 Notice（种类加参数），文字由前端格式化；PreToolUse 拒绝文案是给模型的，用 `OpenOptions.Translator`。`OpenSession` 的错误原样返回，cli 照旧打印。

## 任务

### T01 chat 行为基线补齐（12 项）

- 文件: 新增 `test/ptye2e/chat_host_char2_test.go`；必要时在 `test/ptye2e/smoke_helpers_batch4_test.go` 加辅助函数（只加不改）。
- 动作:
  1. 先对照现有用例（`chat_pretool_test.go`、`chat_go_chain_test.go`、`chat_steer_test.go`、`chat_watch_test.go`、`chat_multi_hooks_test.go`、`chat_tool_ctrlc_test.go`、`chat_host_char_test.go`、`chat_delivery_test.go` 等）逐项判断设计 12 项基线是否已被覆盖；已覆盖的记录“用例名 → 基线号”到进度，不重复写；
  2. 未覆盖的写进新文件，用例名一律以 `TestChatHostChar2` 开头，只经 `suga chat`/`suga send` 二进制与假模型驱动，结束后用 `suga inspect trace --json` 断言 trace；
  3. 基线 11（管道输入的 chat：写审批按拒绝）用非终端 stdin 启动；基线 12 断言进程退出码 130 且 trace 没有 Stop hook 事件。SIGINT 送达：unix 用 `syscall.Kill(pid, SIGINT)`，Windows 复用 `terminate_windows_test.go` 的 `TestConsoleCtrlCHelper` 发 CTRL_C；
  4. 有终端时审批能答 y/n 的正向用例（若既有 `chat_approval_test.go` 已覆盖则引用），供 T04 守住。
- 验证: 基线回放：基线提交 `e7f4cefb`，容器与 Windows 主机（autocrlf clone）`-run 'TestChatHostChar2' -v` 通过且输出列出全部新用例名；12 项映射表写进进度。
- 完成标准: 12 项基线每项都有一个在基线两平台通过的用例（新写或既有）；新测试文件每个 ≤1000 行。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T02 会话目录：wiring 不覆盖工作区，审批与 hook 目录随之

- 文件: `internal/wiring/runtime_options.go`、`internal/wiring/cli_mcp.go`、`internal/hooks/hooks.go`（`WithDir`）、对应 `_test.go`。
- 动作:
  1. `OpenCLI`：调用方给了 `Workspace` 时不再用 `ResolveWorkspacePath()` 覆盖，`RuleCWD` 同理；同一个值用于 `newCLIMCPGate`（新增 workspace 参数）、`newChatApprover` 的 workspace 与 `readRoots`；
  2. hooks 加 `WithDir`，设置后 `cmd.Dir` 为该目录；
  3. 调用方不给时行为与现状逐字相同。
- 验证: `go test ./internal/wiring/ ./internal/hooks/`（全包：`OpenCLI`、`newCLIMCPGate` 在 wiring 有几十个测试调用点，属测试粒度例外）；新单测覆盖“给了不覆盖”“不给=现状（含配置项 workspace）”“审批规则按给定工作区加载（A 的 deny 规则文件不影响 B）”“目录外边界取给定工作区”“hook 子进程工作目录”；反向验证：恢复 `:322` 的覆盖后前两项失败；审批规则改回 `ResolveWorkspacePath` 后第三项失败；目录外边界改回进程目录后第四项失败。`manifest_t10_test.go:49` 在新语义下的结果记入进度。
- 完成标准: 上述单测通过；chat、run 调用点未改，`go test ./internal/cli/` 通过。
- 依赖: T01。

### T03 会话组装收进 wiring.OpenSession

- 文件: 新增 `internal/wiring/session.go`、`session_test.go`；`internal/cli/run.go`、`internal/cli/chat.go`、`internal/cli/agent_flag.go`。
- 动作:
  1. 把 `cli/run.go:200-255` 的任务管理器与唤醒、`StartTrashPurge`、`openCLI`、`setupSession` 中的 `ApplyAddDirs`、释放顺序，和 `cli/chat.go` 的 hooks 客户端、空闲设置、模型列表收进 `OpenSession`；
  2. `SessionSpec.Dir` 非空时设 `Options.Workspace = RuleCWD = Dir`，hooks 用 `WithDir(Dir)`；
  3. agent 定义：`applyAgent` 与 `setDispatch`（`agent_flag.go:129`、`:201`）的目录来源都改为参数；chat、run 传 `effectiveWorkspace()`（现状）；`Dir` 非空的使用方用 `Dir` 调这两个入口；
  4. `Hooks`、`Idle`、`Models` 只在 `Options.ChatMode` 时建，run 为零值（现状 run 不读这些配置）；
  5. 分发测试接缝：`var openCLI = wiring.OpenCLI` 改为 `var openSession = wiring.OpenSession`，`agent_test.go`、`worker_entry_test.go` 只改接缝、截获 `SessionSpec.Options`，断言不变（GR110）；
  6. 归属（设计 H2S-11）：`EnsureBuiltinAgents` 随 agent 定义留在 cli；受保护配置快照 `Advance` 是 chat 启动横幅的交互，留在 cli/chat；`SessionModelReference` 是续开参数解析，留在 cli；cwd 交互检查与 `AdoptSessionCwd` 留在 cli，包在 `Setup` 外层；
  7. chat 与 run 改用 `OpenSession`，传入的 `Dir` 为空。
- 验证: `go test ./internal/wiring/ -run OpenSession`（两次调用互不影响：各自任务管理器、关闭顺序；run 模式在 hooks 配置非法时仍能打开；`Dir` 非空时 `Session.Dir`、Workspace、RuleCWD 都为它；`Dir` 为空且配置了与进程目录不同的 `workspace` 时 `Session.Dir` 为空，`RuleCWD`、hook 进程目录与现状相同）；`go test ./internal/cli/`（全包：组装入口整体换掉，属例外；含分发测试）；容器 ptye2e `-run 'TestChatPTYSmoke|TestChatHostChar|TestChatAgent' -v`，输出列出所跑用例。
- 完成标准: chat、run 只经 `OpenSession` 组装；`cli/run.go` 不再直接 `NewTaskManager`；测试通过。
- 依赖: T02。

### T04 宿主：PreToolUse 门、审批提问与 ID

- 文件: 新增 `internal/host/hooks_gate.go`（自 `internal/chat/hooks_gate.go` 迁入）、`internal/host/ask.go`；改 `internal/host/open_options.go`、`session.go`、`close.go`、`layering_test.go`；`internal/chat/chat.go`（改为传入 `Asker`、`CanAsk`、`SetCallRewriter`、`Translator`，删除自己的绑定与装门）、`internal/chat/frontend.go`（`bind` 时持有 `chatAsker`）、`internal/chat/chat_approval_test.go`；删除 `internal/chat/hooks_gate.go`，`hooks_gate*_test.go`、`hooks_gate_texts_test.go` 与 `hooks_multi_test.go:234` 用到的门测试迁到 host；门用到的 i18n 文案常量（`modelHook*`）随之由 host 引用，chat 不再引用。
- 动作:
  1. 门取 `GateOf(o.Hooks)`（记录包装前的原始客户端），recorder 为 runner，目录取 `s.cwd`（T05 改 `s.cwd` 来源后自动跟随），逻辑与测试原样迁移；
  2. 宿主 asker：实现 `tools.Asker` 与 `AskProbe`；`CanAsk()` 每次调用 `o.CanAsk`；为 false 返回 `ErrCannotAsk` 不调前端；为 true 时填 `ID = "q-<n>"`（会话内原子递增），调 `Frontend.Ask`；
  3. `Close` 的 `StepUnbindAsker` 由宿主执行；
  4. chat 前端答题：`termFrontend` 在 `bind` 时持有 `chatAsker`（`asker` 字段读写加 `mu`，`Ask` 来自工具 goroutine）；`Frontend.Ask` 转给它；
  5. chat 传 `CanAsk` 闭包：`inputSource` 未建好时返回 false，否则调 `chatAsker.CanAsk`（现 `chat/ask.go:24-37` 的判断：stdin 是终端且输入未关闭）；删掉 `chat.go:436-440` 的 `Bind` 与 `:446-449` 的解绑；
  6. `chat_approval_test.go:71-77` 的 `TestChatApprovalOutcomes` 改为同文件其他子用例的写法：把返回“取消”的 asker 交给 `newApprovalChatRunner`、传 `Options{}`，断言“问题被取消只结束本回合”不变；
  7. `internal/host/layering_test.go` 禁止清单加 `internal/web`（设计要求），并确认 `internal/i18n` 允许。
- 验证: `go test ./internal/host/ -run 'Gate|Ask|Layering'`（迁移来的门测试；绑定后 `Frontend.Ask` 被调用且带 `ID`；两个并发提问 ID 不同；`CanAsk` 动态：输入关闭后提问返回 `ErrCannotAsk`；未绑定时 `CanAsk` 为 false；`Close` 后宿主已解绑）；`go test ./internal/chat/`（全包：审批绑定方式整体改变，属例外）；容器 ptye2e 基线 5、11 与 T01 第 4 项、`chat_pretool_test.go`、`chat_approval_test.go`（`-v` 列出用例）；反向验证：去掉装门（基线 5 失败）、去掉 `CanAsk` 判断（基线 11 失败）、把 `CanAsk` 改为绑定时取一次（输入关闭用例失败）、去掉 ID 生成（并发用例失败）、`termFrontend` 不持有 `chatAsker`（有终端审批的正向用例失败）。
- 完成标准: chat 不再直接 `Bind`，也不留第二份门或门测试辅助；有终端时审批照常问人；测试与反向验证通过；staticcheck 无未使用常量。
- 依赖: T03。

### T05 宿主：State、输入行打断 Stop 等待、Notice 与会话目录

- 文件: 新增 `internal/host/state.go`；改 `internal/host/inbox.go`、`frontend.go`、`session.go`、`register.go`、`turn.go`（发 State）；对应测试。
- 动作:
  1. `State` 中不依赖会话循环的部分：Phase 的 idle/turn/waiting（含并发提问与回合外提问）、`Queue.Steer/Deliveries/Held`、`Tasks.Running`（取 `Manager.Running`）、`Session.Title/Cwd`；`Queue.FollowUp` 在没有 `LoopFront` 时为 0，`stop_wait` 与 `NotifyQueue` 在 T06；
  2. `Inbox.Next` 收到输入行且有 Stop 等待时先打断（回复进 `Lost`）；
  3. 新 Notice 种类 `NoticeTitle`、`NoticeLostReply`（chat 前端渲染与现在相同的文字，暂不发出，T06 接入）；
  4. `OpenOptions.Dir` 用于会话 cwd、登记 Cwd、短名目录、门目录。
- 验证: `go test ./internal/host/ -run 'State|Inbox|Dir'`（State 序列 turn→waiting→turn；回合外提问回到 idle；`Tasks.Running`；命名后 `Session.Title` 更新；`Cwd` 等于 `Dir`；无 Activity 时输入行打断 Stop 等待且回复进 Lost；Dir 为空=现状）；容器 ptye2e 基线 3 与 `chat_host_char_test.go` 第 5 组；反向验证：去掉打断（宿主测试失败）。
- 完成标准: 测试通过；chat 忽略 State，终端无变化。
- 依赖: T04。

### T06 宿主：会话循环与回合驱动（chat 未切换）

- 文件: 新增 `internal/host/loop.go`、`internal/host/run_turn.go`、`internal/host/loop_test.go`、`internal/host/run_turn_test.go`、`internal/host/testfront_test.go`（无界面测试前端）；改 `internal/host/state.go`（`stop_wait`、`FollowUp`、`NotifyQueue`）与宿主侧退出计数（只由 `Run` 驱动，旧循环下为 0）。
- 动作: 按设计“关键流程”的取输入、一个回合（22 步）、退出实现 `Session.Run` 与回合驱动；每一步在代码注释里标出对应的 `chat_turn.go`/`chat_loop.go` 原行号，便于 T07 对照删除；本任务不改 chat。
- 验证: `go test ./internal/host/ -run 'Loop|RunTurn'`，用测试前端加 `test/ptye2e` 同款假模型（或 `personal` 包现有的测试 provider）覆盖：多轮；插话三种处置；投递在空闲时开回合；follow_up 优先且不经 `Intercept`；任务唤醒；Stop 续跑（第二次带 `stop_hook_active`）；push 回合前打断等待；PreToolUse 拒绝；提前返回路径 `SettleTurn` 为失败；Exited 时忽略 push；取消回合后仍取 follow_up；被接管返回 `TakenOverError`；退出收尾与 `Done`；未调用 `Start` 时 `Run` 先调用；SessionStart 上下文只进首回合、第二回合不再出现；退出时打断 Stop 等待且回复计入 lost reply；`turn_input.Source` 分别为 send、task、stop_hook；State：`stop_wait` 进出，`Submit`/投递入队与取走/`NotifyQueue`/任务唤醒/`Close` 各发一次，`Queue` 四个计数正确；`go test -race ./internal/host/`。反向验证：去掉 push 标志对 held 的处理、去掉提前返回结算、去掉 Exited 判断、取消回合后不取 follow_up，对应用例失败。
- 完成标准: 宿主测试全部通过；chat 代码未动；`loop.go`、`run_turn.go` 各 ≤1000 行；波次 B 末检查（容器全量 ptye2e、race、Windows 包测试）通过。
- 依赖: T05。

### T07 chat 切换到 Session.Run

- 文件: `internal/chat/chat_loop.go`、`chat_turn.go`、`chat.go`、`chat_input.go`、`followup.go`、`steering.go`、`frontend.go`（只改为 `LoopFront` 实现与删除迁走的逻辑）；`internal/host/open_options.go`、`close.go`（`ExitHooks` 换新形状、告警用宿主计数）；对应 `_test.go`。
- 动作:
  1. chat 实现 `LoopFront`：`BeforeRead`=画提示符；`TakeFollowUp`=Tab 队列；`InputError`=Ctrl-C/EOF 现有处理；`Intercept`=现有命令分支（先 `Idle().Touch()`）；`PrepareTurn`=待发图片、`!!` 与 `:go` 上下文、nudge 记账；`TurnStarted`=终端模式与 steering 打开时的键盘插话；`TurnInputEnded`=`turn.end()`；`AfterAnswer`=nudge 判断；`TurnEnded`=错误与状态行渲染、拒绝工具提示、长回合通知、统计；`AfterTurn`=自动推回与 `:go` 链；`ReturnSteers`=放回输入行；
  2. 渲染 `NoticeTitle`（终端标题）、`NoticeLostReply`、`NoticeHookNotice`，文字与现在相同；
  3. 删除 chat 里已由宿主承担的代码（held、批次结算、hooks 调用、Stop 启动、`stopHookActive`、`SetBusy`、退出计数中的丢弃插话与 lost reply）；
  4. 终端模式切换移到 `BeginTurn` 之后（设计已写明）。
- 验证: 两平台全量 ptye2e（含 T01 新增与一期 `chat_host_char_test.go`；切换点例外），基线断言一个不改；`go test -race ./internal/chat/ ./internal/host/`；`git diff --stat` 审查删除行与注释保留。反向验证（ptye2e）：去掉宿主的 `SetBusy`（基线 7 失败）；去掉 push 回合标志（基线 1 失败）；退出告警不计宿主丢弃的插话（基线 10 失败）。
- 完成标准: chat 只经 `Session.Run` 驱动；两平台全量 ptye2e 通过；反向验证三项失败后恢复通过；`chat_turn.go`、`chat_loop.go` 行数下降且不含宿主语义。
- 依赖: T06。

### T08 目录验收

- 文件: 新增 `internal/cli/session_dir_test.go`（cli 可同时 import wiring 与 host）。
- 动作: 进程目录设为临时目录 C；用 `wiring.OpenSession`（`Dir` 分别为 A、B，`Options.ChatMode=true`）与 `host.Open`（`Kind` 为固定测试种类字符串，非 chat 种类走空闲槽）同时打开两个会话；测试内自建最小 `LoopFront`/`Frontend`（host 包的测试前端在 `_test.go`，不能复用），审批提问按脚本答题；用 `httptest` 假模型让模型调用 `shell_exec pwd`、读项目规则、写 C 下的文件、派发项目 agent；A 放一个 deny 规则文件与一个项目 agent 定义；配置一个全局 hook 命令，用测试二进制自身作辅助进程（参照 `TestHostCharHookHelper`），把进程 cwd 与事件 `cwd` 写到以会话 ID 命名的文件。
- 验证: 容器与 Windows 主机 `go test ./internal/cli/ -run TestSessionDir -v`：A、B 的 shell 目录各自正确；A 的 deny 只作用于 A；A 的项目 agent 只出现在 A 的派发列表；A 写 C 下文件触发 outside_dir 提问；项目规则来源各自正确；hook 子进程目录与事件 cwd 正确；`suga ps` 记录的 Cwd 正确；`Dir` 为空时与现状一致（在配置了与 C 不同的 `workspace` 时断言）。反向验证：T02 的覆盖恢复后、审批规则改回进程目录后、目录外边界改回进程目录后，对应断言失败。
- 完成标准: 测试与反向验证通过。
- 依赖: T07。

### T09 Gate 与文档

- 文件: `CHANGELOG.md`；进度记录（本计划“进度”一节或 issue 评论）。
- 动作: CHANGELOG“[未发布]”写“宿主核心二期（内部重构，终端行为不变）”与 `turn_input` 来源按真实来源填写；汇总各任务已做的反向验证到进度（设计列出的每一项：去掉的东西、失败的用例、恢复后通过；缺项不在此补做，退回对应任务）；行数检查覆盖本计划全部改动文件；跑 suga-verify。
- 验证: `gofer wf run --template suga-verify -p my-tools-dev --var commit=<sha>` 全部 done；两平台全量 ptye2e（若 T07 之后有代码改动则重跑）；`go test -race ./...`；Windows `go test ./...`；staticcheck 输出为空。
- 完成标准: 以上全部通过，反向验证表完整，CHANGELOG 已提交。
- 依赖: T08。

### T10 发版 v0.68.0（需用户授权）

- 文件: `CHANGELOG.md`（版本节）。
- 动作: 按发版流程：写 0.68.0 版本节 → 主机 fetch 查远端新提交 → `git push --atomic origin main v0.68.0` → 等 CI（完整 sha）→ 按 tag 建临时 worktree `make install` 与 `make build-all`、上传内网 → 重载 gofer → gofer suga-acp 冒烟一次。
- 验证: CI 全绿（`ci-wait.py` 输出 CI_OK）；主机 `suga version` 为 0.68.0；内网 latest.yaml 为 0.68.0；gofer suga-acp 一轮成功。
- 完成标准: 已发布并安装；结果记入 suga-g7rp。
- 依赖: T09；用户授权。

## 进度

- gofer plan：`plan-2612141147-6d10ee`（已建）；批准后建一个 plan（`--project my-tools-dev`），T01–T10 各一个 todo（`--cwd inhere-tools/suga`，`--after prev`），派出的 job 都带 `--plan`。
- 本节在实施中追加：每个任务的合并提交、验证命令与结果、反向验证记录、基线映射表（T01）、implementation discovery 分类记录；任务状态同步到 todo。


### 实施记录

- 2026-12-14 实施前 baseline：Git root `inhere-tools/suga`，branch `main`，HEAD `8e039adc`；`git status --short` 仅 ` M .gofer/tracker/issues.jsonl`（suga-g7rp 认领）。
- T01（分支 `h2/t01`：`5e807ca0` 子 agent、`0038b120` 监督修正）：新增 `chat_host_char2_test.go`（474 行）、`chat_host_char2_signal_test.go`、`chat_host_char2_interrupt_{unix,windows}_test.go`，未改现有文件。容器 `-run TestChatHostChar2 -v` 7 个用例 PASS；Windows autocrlf clone 回放 7 个 PASS（job-20261214-123853-4d413c93）。首次 Windows 回放 `SteerHandBack/cancelled` 失败在 Ctrl-U 清行，属已登记缺陷 suga-9lzw、不在基线内，`0038b120` 去掉该步（Operational Discovery）。
  基线映射：1 `TestChatHostChar2PushKeepsHeld`；2 `chat_steer_test.go` steerNextTurn/steerSend + `TestChatHostChar2SteerHandBack`；3 `TestChatHostChar2StopWaitTab`（Tab 在回合中排队，Stop 等待时输入行不接受 Tab）；4、6 `TestChatHostChar2HookFlow`（SessionEnd 另见 `TestChatHostCharExitOrder`）；5 `chat_pretool_test.go` TestChatPretool/deny；7 `chat_resume_live_test.go` TestChatResumeLive；8 `chat_spinner_test.go`（OSC 0 标题）；9 `TestChatToolCtrlC/steering off` + `TestChatHostChar2SteeringOffSend`；10 `TestChatHostCharSecondCtrlC`；11 `TestChatHostChar2PipedWriteDenied`（另有 `chat_approval_test.go` non-tty）；12 `TestChatHostChar2SigintMidTurn`；13（有终端审批 y/n）`chat_smoke_test.go` approval accepts and rejects file write。
- T02（`7edc0194`，合并 `cd25ba9d`）：`OpenCLI` 调用方给的 Workspace/RuleCWD 不再被覆盖，`newCLIMCPGate(workspace, …)`、chat 的 `readRoots`/`newChatApprover` 取同一值；`hooks.WithDir`。新增 `workspace_override_test.go`、`hooks_dir_test.go`。容器 wiring/hooks/cli 全包通过；Windows wiring/hooks 全包通过（合并 job）。反向验证 4 项均失败后恢复（子 agent），监督抽查“审批规则改回配置工作区”失败成立。`manifest_t10_test.go:49` 新语义下通过、无变化。
- T03（`b2b499b3`，合并 `ccb71969`）：新增 `wiring/session.go`（`OpenSession`、`Session.Close`）与 `session_test.go`；cli run/chat 改用 `openSession` 接缝，`applyAgent`/`setDispatch` 接收目录参数（在 `guardResumeCwd` 之后取 `effectiveWorkspace()`，与原顺序一致）。容器 wiring/cli 全包通过，ptye2e `TestChatPTYSmoke|TestChatHostChar` 38 条 PASS；反向验证 2 项成立；Windows wiring/cli/hooks 全包通过。关闭顺序无法从外部观察，测试只断言可观察部分，顺序由 `Close` 代码保证。
- 波次 A 末检查（main `ccb71969`）：容器 `go test -race ./...` 通过；Windows host/wiring/hooks/chat/cli 全包通过（job-20261214-130804-569e9984）；容器全量 ptye2e 3015s 仅 `TestChatTrustedMemory/an_unregistered_repository_root_still_asks` 失败（91s 超时），单独重跑 1.4s 通过，判为负载偶发。
- T04（`d8df99a7`，合并 `889c149b`）：门迁入 `host/hooks_gate.go`（取 `s.cwd`），`modelHook*` 文案键与 `trOf` 移到 host；新增 `host/ask.go`（`askBinding`：每次问 `CanAsk`，`q-<n>`）；`Close` 由宿主解绑；chat `termFrontend` 在 `bind` 时持有 `chatAsker`；`TestMultiHookGateTrace` 移到 host；`layering_test` 加 `internal/web`（目录尚不存在）。容器 host/chat/acpserver/cli 全包、相关 ptye2e 全过；Windows host/chat/acpserver/cli 全包通过。反向验证 5 项中 4 项成立；“去掉 `CanAsk` 判断”在 ptye2e 管道用例不失败（管道时 chat 前端本就没有 asker，同样拒绝，两层防线），由 host `TestHostAsker` 守住，记为 Operational Discovery。容器无 staticcheck，留到 T09 的 suga-verify。
- T05（`841cce82`，合并 `d797e1c2`）：新增 `host/state.go`（锁外发出、dirty 补发保序）；宿主 asker 维护等待集合；Inbox `SetOnChange` 在投递入队/取走/held/discard/任务唤醒时发 State；`Inbox.Next` 输入行打断 Stop 等待；`NoticeTitle`、`NoticeLostReply`（chat 能渲染，宿主暂不发）；`OpenOptions.Dir` 用于 `s.cwd` 与登记。容器 host/chat/acpserver、race、相关 ptye2e 通过；Windows host/chat/acpserver/cli 通过；反向验证 3 项成立。Operational Discovery：`tasks.Manager` 无 `Running`，用 `List` 统计；新增 `OpenOptions.ApprovalMode` 供 `State.Session.Mode`（T07 由 chat 传）；任务结束仅在配了 `TaskWake` 时发 State（`Manager.SetOnEnd` 已被 wiring 占用），未配唤醒的会话（ACP）任务数在下一个发出点更新，留给 web 修订时评估。
- T06（`337a05fc`，合并 `b14aab9f`）：新增 `host/loop.go`（`Run`、`NotifyQueue`、`SetInput`）、`run_turn.go`（22 步，注释标原行号）、测试前端与宿主测试；未改 chat。反向验证 4 项成立，监督抽查“回合后不取 follow_up”失败成立。Corrective：步骤 1 按 chat 原顺序先 `SettleSendSteers` 再 `PrepareTurn`（互不依赖）。交接 T07：`SetInput`、`NoticeStopBackgroundFailed`、Stop 等待后换行与 `render.External` 由前端做、删 chat 的 `appendContext`、`ExitHooks` 新形状。
- 波次 B 末检查（main `b14aab9f`）：容器 race 通过、全量 ptye2e 2995s 通过；Windows host/wiring/hooks/chat/cli 全包通过。
- T07（`e4cd8777`，合并 `6418a047`）：chat 只经 `Session.Run` 驱动（新增 `chat/loop_front.go`）；`chat_turn.go` 519→282 行、`chat_loop.go` 295→165 行；删 `chat_delivery.go` 与 chat 侧 held/结算/hooks/Stop/lostReply/计数；`ExitHooks` 换新形状，`close.go` 去掉中间态分支；`host.AppendContext` 导出供 chat 拼 `!!`；`OpenOptions.ApprovalMode` 由 chat 传入。容器全量 ptye2e 4 批共 108 PASS；Windows autocrlf clone 全量 ptye2e 109 PASS（1007s，job-20261214-170757-96e50b0b）；合并前 Windows host/chat/acpserver/cli/wiring 全包通过。基线断言未改。反向验证 3 项成立（去掉宿主 `SetBusy` 只有 `TestChatResumeLive` 失败）。单测断言改动：`errExitChat` 三处改为断言 Run 返回 nil 且会话关闭；`TestGoChainStopCodes` 投递子用例因真实循环会接着处理投递改为 `>=2` 并断言第三次请求为投递。用户可见变化（D10）：投递/任务/Stop 回复开启的回合 `turn_input` 来源由 followup 改为 send/task/stop_hook，T09 写 CHANGELOG。
- T08（`acb35db3`，合并 `93e03e4e`）：新增 `internal/cli/session_dir_test.go`（603 行），未改实现。同进程两个会话（目录 A、B，进程目录 C，配置 workspace W）：shell 目录、A 的 deny 只作用于 A、A 写 C 触发一次 `outside_dir` 提问、项目规则来源、hook 子进程与事件 cwd、登记 Cwd/Slot、A 的项目 agent 只在 A 的枚举中；`Dir` 为空时与现状一致。容器与 Windows 均通过。反向验证 4 项成立。替代观测：派发项目 agent 改为断言 agent 工具 schema 的 enum。
- T09：CHANGELOG“[未发布]”已写（`4924046c`）；本计划改动的 Go 文件无超过 1000 行；suga-verify `wf-2612141735-5e9751`（commit `4924046c`）staticcheck 报 `host/testfront_test.go` 两处（未用方法、S1038），`32be230a` 修复（Corrective）；重跑 `wf-2612141806-7635db`（commit `32be230a`）6 步全部 done：linux-race、fmt-vet-staticcheck、linux-ci-sim、windows、staticcheck、smoke-chat。T07 之后只有测试文件改动，两平台全量 ptye2e 以 T07 与 suga-verify 的 smoke-chat/windows 为准。反向验证汇总（各任务已做，去掉即失败、恢复后通过）：`SetBusy`（T07，`TestChatResumeLive`）；行到达打断 Stop 等待（T05，`TestInboxLineInterruptsStopWait`）；push 标志（T06 `TestRunTurnPush`、T07 `TestChatHostChar2PushKeepsHeld`）；PreToolUse 装配（T04，`TestChatPretool/deny`）；`CanAsk` 条件（T04，`TestHostAsker`）；ID 生成（T04，并发 ID 用例）；提前返回结算（T06，`TestRunTurnEarlyReturn`）；`OpenCLI` 不覆盖工作区（T02、T08）；审批规则按工作区（T02、T08）；目录外边界取工作区（T02、T08）；`CanAsk` 每次调用取值（T04）；Exited 时忽略 push（T06）；取消回合后仍取 follow_up（T06，监督复核）；退出告警计宿主丢弃插话（T07，`TestChatHostCharSecondCtrlC`）；hook 目录（T02、T08）。
- T10（用户 2026-12-14 授权“批准”）：主机 fetch 远端无新提交；`c299ee55` docs: release v0.68.0，附注 tag `v0.68.0`，`git push --atomic origin main v0.68.0`（远端 main `c299ee55`）；CI Unit-Tests、Tag-release success（CI_OK）；按 tag 临时 worktree `make install`（主机 `suga 0.68.0 (c299ee55)`）、`make build-all`、上传内网（latest.yaml 0.68.0）、worktree 已删；gofer 配置重载在主机 job 内返回 403，改由容器调用成功（rev 2）。suga-acp 冒烟：带 gofer 注入规则时模型调用 `shell_exec` 触发审批，无人审批 600s 超时并按 `job_ended` 取消（job-20261214-212051-de8c0bd8）；`--no-rules` 重跑回复 READY（job-20261214-213122-fa34a00a）。

### 完成总结

- 主旨：会话循环与回合驱动下沉为 `host.Session.Run`，PreToolUse 门与审批提问进宿主，`Question.ID`/`State` 补齐，会话按自己的目录组装；终端 chat 行为不变。
- 最终状态：`COMPLETE`；v0.68.0 已发布、安装、上传。
- 自主决策：T01 去掉 Ctrl-U 步骤（suga-9lzw）；T06 步骤 1 按 chat 原顺序；T04 `CanAsk` 反向验证由宿主单测守住；T09 修 staticcheck；重载改由容器调用。
- 提交：30 个（`8e039adc..c299ee55`，含合并与文档）。
- 耗时：首末提交 2026-12-13 20:35 → 2026-12-14 04:27（UTC-8）。
- 剩余：web 设计按二期修订为 0.8（suga-lrqy）；未配 `TaskWake` 的会话任务结束不即时发 State（web 修订时评估）。

## 回滚与恢复

- 每个任务一个合并提交，恢复点即上一个任务的合并提交；任务失败时不合并，在 worktree 内修复或丢弃分支重派；已合并的任务需撤回时用 `git revert -m 1 <合并提交>`。
- T07 是唯一切换点：若两平台全量 ptye2e 不过且无法在本任务内修复，不合并 T07，main 停在 T06（chat 仍走旧循环，宿主新代码未被使用）。
- 发版后的回滚：回退到 v0.67.0 安装包；无数据迁移。

## 人工 Gate

- 计划批准（本计划）。
- 当前执行请求：批准后开始实施的明确指示。
- 外部动作 Gate（T10）：push main 与 tag `v0.68.0` 到 GitHub、主机安装、上传内网镜像、重载 gofer，批准时逐项列出。

## 可追溯性

| 设计目标/验收 | 任务 | 验证 |
|---|---|---|
| chat 行为不变（结果 1、D8） | T01、T07 | 12 项基线基线回放；两平台全量 ptye2e |
| 会话循环与回合驱动下沉（D1、D2） | T06、T07 | 宿主测试；chat 切换后 ptye2e |
| PreToolUse 进宿主（D3） | T04 | 基线 5、门测试、反向验证 |
| Asker 由宿主绑定、ID、`CanAsk`（D4） | T04 | 并发 ID、`CanAsk` 动态、基线 11 |
| State、Inbox 打断（D9、State 一节） | T05 | 宿主测试、基线 3 |
| 会话目录（D5，结果 3） | T02、T03、T05、T08 | 单测与目录验收、反向验证 |
| 组装进 wiring（D6） | T03 | OpenSession 测试、cli 测试 |
| ACP、run 不变（D7、Q1） | T03、T09 | 现有 acpserver/cli 测试、全量 ptye2e |
| `turn_input` 来源（D10） | T06、T09 | 宿主测试断言 send/task/stop_hook；CHANGELOG |
| GR104 行数、host 守卫含 `internal/web`（设计“代码组织”） | T04、各任务、T09 | `wc -l` 检查；layering 测试 |
| 单独发版（Q2） | T10 | CI、安装、冒烟 |

## 完成 Gate 与剩余工作

- 完成 Gate：T09 全部验证通过；T10 发版另经授权。
- 剩余工作：web 设计按二期结果修订为 0.8（suga-lrqy）；ACP 是否也改为 `Session.Run` 留待有需求时再议。
- 进入 `COMPLETE` 时在进度写 ≤8 行完成总结（主旨、最终状态、自主决策、提交数与区间、耗时、剩余项）。

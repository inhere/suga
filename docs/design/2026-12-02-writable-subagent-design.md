<!-- template_id: design; template_version: 1.2.0 -->
# suga 可写子 agent（worker）设计

> 状态：Draft 0.3 / 待评审；issue `suga-z23s`

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：`agent` 工具新增可写文件、可执行 shell 的子 agent 类型 `worker`。worker 可以前台或后台运行、可以并行；主 agent 可以在 worker 运行中给它发消息；worker 的权限不超过主会话。
- scope freeze：
  - `type: worker` 及其开关（D1）
  - 派活提示（D2）
  - 审批转到主会话（D3）
  - 快照、撤销与 `:diff`（D4）
  - 冲突兜底（D5）
  - 报告、trace 与预算（D6）
  - `task send`，主 agent 给后台子 agent 发消息（D7）
  - worker 的 `cwd`（D8）
  - 不改只读子 agent（explore / research / fork）的行为，`task send` 对它们同样可用除外。
- 受影响项目：仅 suga。
  - gofer 以 ACP（`-a suga` 的 ACP 接入）使用时，worker 的审批会成为向宿主发出的权限请求。
  - gofer 以 run 使用时没有 worker。
  - xhen 经 `pkg/sugasdk` 嵌入，是否开放 worker 由宿主的入口决定（见 F12）。
- 暴露度：Full。可核实事实：
  - suga 有公开 tag（最新 v0.61.0）；
  - worker 扩大了模型能执行的范围（写文件、shell），触及审批路径（`internal/wiring/approval_policy.go`、`danger_guard.go`、`origin_guard.go`）。
  - 不改存储格式：检查点与事件只是多一种来源。
- review budget：
  - 两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）；第 2 轮后生成 `review-ledger.json`。
  - 第 2 轮仍有 `CORE_BLOCKING` 时，不自动开第 3 轮，交用户三选一：再评一轮 / scope-reset / 接受风险。
  - 报告放 `docs/review/2026-12-02-writable-subagent/`。
  - 停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：worker 类型，同步执行、一次一个，审批转交主会话，快照归入父回合，默认关闭；待确认 Q1–Q5 |
| 0.2 | 2026-12-02 | Claude | 按用户决定重写：worker 可后台、可并行，隔离由主 agent 安排；run 禁用；主 agent 可中途给子 agent 发消息；默认开启；审批交给主 agent 一侧；沿用 `agents.*` 上限；worker 可用 shell。剩 Q6 |
| 0.3 | 2026-12-02 | Claude | Q6 定为 A（Ask 由人回答，经主会话问出），写成 D3；按设计模板整理章节，补事实 F1–F12、关键流程、安全与回滚、验证；进入评审 |

> 用户 2026-12-02（对 0.1）：“只同步执行，一次一个 - 这个不行，这样的话子agent没多少作用了，同步会阻塞主agent，一次一个失去并行工作的能力，隔离和冲突问题 - 这是主agent 安排任务就应该想好的问题(要么自己串行安排，要么开wt多个目录做)，而不是我们把能力给去掉了。run 模式 - 要简化，直接禁用可写子agent。主子agent可以通信 - 可以让主agent中途插入消息给子agent 调整需求或补充信息。默认开启；审批 交给主agent；单独上限（A）；shell（A）”
>
> 用户 2026-12-02（对 0.2 的 Q6）：“Q6 按A吧”

## 背景与目标

suga-z23s。现在的子 agent 都是只读的，主会话没法把一件改动交出去，更没法把几件改动同时交给几个子 agent 并行做。所有读、改、试错都留在主会话的上下文里，长任务的上下文很快涨满。

用户可见结果：

1. 主 agent 可以派 worker 去改代码、跑测试，派活后可以继续做别的。worker 结束时，结论和改动清单作为任务通知送回。
2. 主 agent 可以同时派几个 worker。会不会冲突由主 agent 安排：串行派，或者先建几个 git worktree，各派一个 worker 进去。
3. worker 运行时，主 agent 可以用 `task send` 给它补充要求。
4. worker 要做的、需要确认的操作，照常由人确认：chat 在终端问，ACP 向宿主申请。规则放行的操作直接执行。
5. worker 的改动可以用 `:checkpoints` 查看、用 `:undo` 撤销。

## 名词

- worker：`agent` 工具 `type: worker` 启动的子 agent，可以写文件和执行 shell。
- 只读子 agent：现有的 `explore`、`research`、`fork`。
- 主会话审批链：主会话自己的工具调用所用的审批器组合，即 `NewApproval(guardExternalOrigin(guardDangerous(...)))`（F5）。
- 主→子消息：主 agent 用 `task send` 发给后台子 agent 的一条消息，经 Steer 进入子 agent 的下一次模型请求。

## 范围与非目标

非目标：

- `suga run` 里的 worker：run 没有人可以审批，后台任务又会在回合结束时被清理，所以直接不提供。
- suga 自动隔离：自动建 worktree、合并补丁、文件锁、写入排队。隔离由主 agent 用 shell 自己做；suga 只提供 `cwd`（D8）和 FileGuard 兜底（D5）。
- 子 agent 再开子 agent；子 agent 使用 MCP、memory、skill（与只读子 agent 一致）。
- worker 单独的步数、token、超时上限（沿用 `agents.*`）。
- 人在 chat 里直接给子 agent 发消息（见“后续”）。

## 已确认事实与规范

事实（2026-12-02 摸底，main `05b51ae1`，路径相对仓库根）：

- **F1 `agent` 工具参数**（`pkg/agentcore/tools/native/agent.go:161-189`）：
  - `description`、`prompt`、`type` 三个参数总是有；`type` 默认 `explore`，可选 `research`。
  - 挂了任务管理器时，`type` 多一个 `fork`，并多一个 `background` 参数。
  - 配了两个以上模型时多一个 `model` 参数。
  - 这个工具本身声明为 `ReadOnly: true`（:157-159），chat 和 ACP 调它之前都不询问。
- **F2 子 agent 的构建**（`internal/wiring/subagent.go:85-264`）：
  - 每次调用，`assemble` 都单独构建一套：运行设置、provider、store 句柄，以及新的 `personal.New` Runner（`Mode: runMode(false)`）。
  - `personal.RunChild`（`internal/personal/subagent.go:81-142`）新建子会话，meta 带 `kind=agent`、`parent_session_id`、`agent_type`、`parent_turn_id`、`parent_call_id`。
  - 同步子 agent 和父回合共用 ctx（`subagent.go:122-124`），只把 `tool_call` 转发成 `agent_progress`（:147-158）。
- **F3 只读的实现方式**：
  - 结构白名单：`subagent.go:78-81`，交给 `toolRegistry`（:327-345），只注册既在白名单里、又在 `native.BuildTools(env, false)` 中的工具；`allowWrite=false` 时去掉所有非只读工具（`native/catalog.go:224`）。
  - 缺的工具给出“子 agent 只读”的拒绝提示（:356-366）。
  - fork 带着父会话的完整工具列表，用 `forkDenyTools` 拒绝白名单外的调用，拒绝转成普通错误结果（:379-414）。
- **F4 子 agent 的审批**（`subagent.go:140-159`、`:198-210`）：
  - 取父策略的快照（`childPolicy`），外面包非交互的 `newPolicyApprover`：Ask 失败即关闭。
  - 外部来源保护用的是“无人可问”的形式，**没有 `guardDangerous`**。
  - 父策略按入口不同（`approval_policy.go:68-89`）：
    - run：原生工具 Allow；
    - chat：原生工具 Ask，`tools.approval: auto` 时 Allow；
    - ACP：原生工具 Ask，MCP 工具 Ask。
- **F5 主会话审批链**：
  - 组合：`NewApproval(guardExternalOrigin(guardDangerous(...)))`（`runtime.go:640`）。
  - chat：
    - `chatApprover.Decide`（`chat_approver.go:128-278`）先问工作区外的目录（:492-525），再经 `asker.Ask` 在终端提问（:203）；
    - 没有 TTY 时拒绝（:204-205）；
    - 回答 always 时写进会话规则，可选写回规则文件（:230-269）。
  - ACP：`permissionHook.Decide`（`internal/acpserver/policy.go:190-311`）在 `read_only` 模式下拒绝非读工具（:235），Ask 时向宿主发 `RequestPermission`（:259-276）。
  - 危险命令保护：`guardDangerous`（`danger_guard.go:41-81`）在 chat 下要求输入 yes，其他入口直接拒绝；硬目标一律拒绝。
  - `ClampAllow`（`approval_policy.go:220`）把对 `.git`、`.suga`、SUGA_HOME 和规则文件的写入降级处理。
- **F6 后台任务**（`pkg/agentcore/tasks/tasks.go:261-336`）：
  - `MaxRunning` 按会话限制同时运行的数量（默认 4，shell、agent、fork 共用，:56、:281），满了不排队。
  - 函数任务跑在 `context.WithCancel(context.Background())` 上（:306）。
  - 结果作为 `task_notice` 进入主会话的下一次请求（`internal/personal/tasks.go:62-147`）。
  - kill 不发通知（`agent.go:358-364`）；chat 退出、ACP 关闭会杀掉全部任务。
  - run 在结束前提醒模型一次，然后清理剩余任务（`internal/cli/run.go:664-688`）。
- **F7 `task` 工具**：动作只有 `list`、`output`、`wait`、`kill`（`native/task.go:63`）。
- **F8 Steer**：
  - `Runner.Steer(sessionID, msg)`（`internal/personal/steer.go:232`）把消息交给这个会话正在跑的回合。
  - 下一次模型请求由 `takeSteers`（:327）取走，作为一条用户消息，并记 `steer_delivered` 事件。
  - 没有回合在跑、回合正在收尾、或者消息为空时，返回 accepted=false；队列满时返回 `ErrSteerQueueFull`。
  - 回合结束时没送达的消息由 `RunResult.ReturnedSteers` 退回。
  - 每个子 agent 有自己的 Runner 和子会话（F2）。
- **F9 快照**：
  - 写工具在写之前，把原内容存进快照（`native/file.go:85-120`、`edit.go:98-128`），按会话和回合记在 `<sessions>/<sid>/…` 下（`internal/personal/snapshots.go:114-360`，`scopeIDs` :349）。
  - 子 agent 的环境传入的快照器是 nil（`internal/wiring/capabilities.go:455-457`）。
  - `:undo` 只撤销文件，shell 命令只列出来（`personal/undo.go:43-54`）。
  - `:diff` 只看主回合的工具调用（`chat/diff.go`、`render.go:155-159`）。
- **F10 路径与 FileGuard**：
  - 写入路径经 `resolveWrite(workspace, dirs.WritePaths(), rel)`，再用 `os.Root` 写入（`native/file.go:268-296`）。
  - FileGuard 拒绝写入“读过之后又被改过”的文件（`file_guard.go`），每个工具集各有一份。
  - 子 agent 和主会话共用 `addDirs`（`runtime.go:560`）。
  - shell 没有沙箱（`shell_limits.go:15-17`）。
- **F11 配置**：
  - 现有 `agents.enabled/model/max_steps/max_tokens/timeout`（`settings_registry.go:199-203`），默认值见 `internal/config/agents.go:13-28`。
  - 没有子 agent 写权限相关的键。
  - `tasks.*` 是受保护键。
- **F12 入口与模式**：
  - `AllowWrite = (AllowWrite || tools.allow_write[chat] || trust) && !ReadOnly`（`runtime.go:316-326`）。
  - ACP 每个 prompt 打开运行时用的是 `AllowWrite: !readOnly`（`internal/cli/acp.go:84`）。
  - sugasdk 的宿主自己决定入口和审批器。

规范：

- 分层：`pkg/agentcore` 不依赖 `internal/*`。`agent`、`task` 工具的参数与接口在 `pkg/agentcore/tools/native`，接线在 `internal/wiring`。
- 单个文件不超过 1000 行；测试用 goutil assert，同一方法的多个用例用 `t.Run` 包起来。
- 交互行为用 `test/ptye2e` 自动验证，新场景要做一次反向验证。
- 涉及 provider 协议之外的改动，也至少用真实模型跑一轮（AGENTS.md“验证”）。

## 总体方案

1. 在只读子 agent 的同一套构建路径上加 worker：白名单加上写工具和 shell，审批改接主会话审批链，快照接主会话的快照器，可以选 `cwd`。
2. 后台任务登记子 agent 的 Runner 和子会话 id；`task` 工具加 `send` 动作，复用 Steer。
3. 主会话的审批入口支持“来自后台 worker 的 Ask”：
   - chat 排队后在终端上问，问的时候不丢掉输入行上正在输入的内容；
   - ACP 直接发 `RequestPermission`。

## 架构

- `pkg/agentcore/tools/native/agent.go`：
  - `type` 的 enum 增加 `worker`。是否提供由 `AgentOptions` 里的一个开关决定，wiring 按 D1 的条件设置。
  - 增加 `cwd` 参数，只对 worker 生效。
  - 工具说明里加 D2 的派活提示。
  - 工具本身仍声明为 `ReadOnly: true`：它只负责派活，写操作在 worker 里逐个审批。
- `pkg/agentcore/tools/native/task.go`：增加 `send` 动作。通过任务管理器上的接口找到目标任务的“消息投递”函数；任务不支持时，返回错误结果。
- `pkg/agentcore/tasks`：函数任务可以登记一个 `Deliver func(text string) error`，只有后台子 agent 会登记。
- `internal/wiring/subagent.go`：
  - `assemble` 按 `type` 选择工具集：worker 用 `native.BuildTools(env, true)`，再按 worker 白名单过滤。
  - worker 的 `env` 带上主会话的快照器，作用域换成 worker 自己的检查点（D4），工作区换成 `cwd`。
  - worker 的审批器是主会话审批链，外面包一层“来源标注 + 拒绝转普通结果”。
  - 后台子 agent 把自己的 `Runner.Steer` 登记为任务的 `Deliver`。
- `internal/chat`：
  - 审批提问用一把锁串行化。
  - 后台 worker 的 Ask 在输入空闲时插到输入行上方提问，答完恢复输入行（D3）。
  - `:checkpoints` 显示 worker 检查点的标签。
- `internal/acpserver/policy.go`：带 worker 来源的 Ask 照常发 `RequestPermission`，标题带上来源。
- `internal/config`：新增 `agents.worker`（bool，默认 true，受保护键）。

## 关键流程

1. **前台 worker**：
   - 主 agent 调 `agent{type: worker, cwd?}`，wiring 构建 worker，`RunChild` 同步执行。
   - worker 的写调用进入主会话审批链：
     - Allow 时，执行并记入 worker 检查点；
     - Ask 时，chat 终端当场提问（主回合正在等这个工具调用，终端空着），ACP 发权限请求；
     - Deny 时，返回普通错误结果。
   - worker 结束后，结果附上改动清单，作为 `agent` 工具的结果返回。
2. **后台 worker**：
   - 主 agent 调 `agent{type: worker, background: true}`，任务管理器启动函数任务（受 `tasks.max_running` 限制），登记 `Deliver`，`agent` 调用立即返回任务 id。
   - worker 的 Ask 进入主会话的审批队列，worker 这一步等着：
     - chat 主会话空闲时，在输入行上方插入审批问题，答完恢复你正在输入的内容；
     - chat 主回合正在跑时，在当前工具调用之后的间隙提问，同一时刻只问一个问题；
     - ACP 直接发 `RequestPermission`。
   - 结束后，结论和改动清单作为 `task_notice` 送达主会话；chat 空闲时按 `tasks.wake_on_exit` 唤醒。
3. **主→子消息**：
   - 主 agent 调 `task{action: send, id, message}`，找到任务的 `Deliver`，调 worker Runner 的 `Steer`，来源 `parent`。
   - 返回 accepted 时，回复 ok；否则返回错误结果并说明原因：已结束、正在收尾、队列满、不是可投递的任务。
   - worker 的下一次模型请求带上 `[来自主 agent 的消息] …`。
4. **取消**：
   - 前台 worker：随父回合取消。
   - 后台 worker：`task kill` 或 `:tasks -k` 终止它，chat 退出或 ACP 关闭时一并终止。
   - 终止时，正在排队等待的 Ask 按拒绝处理并撤下提示。

## 决策

### D1 新类型 `worker`，入口与开关

- `type: worker` 同时满足以下条件时才出现在 enum 里：
  - `agents.worker` 为 true（默认 true，受保护键）；
  - 主会话 `AllowWrite`；
  - 入口是 chat 或 ACP。`suga run` 一律不提供；ACP 的 `read_only` 模式、`--read-only` 下也不提供。
  - sugasdk 的宿主：只有它显式打开时才提供（默认不提供），并且要自备能问人的审批器。
- worker 的工具集：只读白名单，加上 `file_write`、`file_edit`、`file_remove`、`shell_exec`。不注册 `agent`、`task`、MCP、memory、skill。
- 前台、后台都可以；可以并行，数量受 `tasks.max_running` 限制。

### D2 派活提示

`agent` 工具说明里 worker 一段写明以下内容，只是提示，运行时不强制：

- 每个 worker 交一件边界清楚的改动。
- 并行的 worker 不能改同一批文件：可能重叠时串行派，或者先用 shell 建 git worktree，再用 `cwd` 分开，最后由主 agent 自己合并。
- 后台 worker 完成后，结果在下一次请求送达；中途可以用 `task send` 补充要求。

### D3 审批：Ask 由人回答，经主会话问出（Q6=A）

- worker 的工具调用走主会话审批链（F5），包括规则、会话规则、`tools.approval`、`guardDangerous`、外部来源保护和 `ClampAllow`。
  - 审批事件带 worker 来源（描述、子会话 id）。
  - 回答 always 时，写进**主会话**的会话规则。
- Ask 的提问方式：
  - chat 前台 worker：当场在终端提问，提示行带上来源，例如 `[worker: 修复 job 测试] 写入 internal/job/worktree.go`。
  - chat 后台 worker：进入审批队列，worker 等待，按“关键流程 2”的方式提问。
  - ACP：发 `RequestPermission`，标题带上来源。
  - 没人回答时一直等，直到 worker 被终止或到了 `agents.timeout`。
- 被拒绝的调用返回普通错误结果，不计入主会话的每回合拒绝上限。

### D4 快照、撤销与 `:diff`

- worker 的环境接主会话的快照器。每个 worker 的一次运行，在主会话里形成一个独立的检查点，标签为 `worker: <描述>`：
  - 不挂在父回合下面，因为后台 worker 可能跨越多个父回合；
  - `:undo` 能单独撤销它；
  - shell 命令照旧只列出来，不撤销。
- `:diff` 能看到 worker 的写入，并标上来源；后台 worker 的改动在它结束时计入。

### D5 冲突兜底

- 每个 worker 用自己的 FileGuard。文件在它读过之后被别人改了（主 agent 或另一个 worker），它再写就被拒绝，错误信息写明原因。
- suga 不加锁、不排队。

### D6 报告、trace 与预算

- 结果附改动清单，由运行时统计，不靠模型汇报：
  - 写过的文件与次数；
  - shell 命令数和命令列表（截断）；
  - 收到的主→子消息条数。
- trace：
  - 子会话 meta 的 `agent_type=worker`；
  - 父会话的工具事件或任务结束事件增加 `files_changed`、`shell_runs`、`steers`；
  - 审批事件带 `parent_session_id`；
  - 主→子消息在子会话里记 `steer_delivered`，来源 `parent`。
- 上限沿用 `agents.max_steps/max_tokens/timeout`。预算：前台计入父会话，后台只受 `agents.*` 约束。

### D7 `task send`

- 动作 `send`，参数为 `id`、`message`。
- 对所有后台子 agent 都可用，包括 explore、research、fork 和 worker。
- 返回值见“关键流程 3”。

### D8 `cwd`

- 可选参数，只对 worker 生效：worker 的工作区根，即文件工具的相对路径基准和 shell 的工作目录。
  - 必须是主会话工作区之内，或者 `:rw` 附加目录之内的已有目录，否则拒绝。
  - 不填时使用主会话的工作区。
- worker 的写入范围：`cwd`，再加上主会话的 `:rw` 附加目录。

## 安全、数据、运维与回滚

1. **权限上限**：worker 的每个写调用、shell 调用都经过主会话审批链，能做的事不超过主会话自己。没有“子 agent 专用的放行”。
   - 相比现状，子 agent 多了 `guardDangerous`（F4 提到子 agent 现在没有）。
   - `agent` 工具声明为只读这一点不变：派活本身不需要审批。
2. **默认开启的影响**：
   - chat ask 模式下，worker 的写操作照常询问。
   - chat auto 模式下，worker 和主 agent 一样直接写。
   - ACP 交给宿主审批。
   - run 没有 worker。
   - 只有在本来就允许主 agent 直接写的场景，worker 才会直接写。
3. **并行冲突**：由主 agent 安排；FileGuard 防止悄悄覆盖。最坏的情况是两个 worker 各写同一个文件，后写的一方被拒，主 agent 看到错误后重新安排，不会丢改动。
4. **数据**：不改存储格式。worker 检查点是快照目录下的一种新标签；事件 attrs 是自由字段。
5. **运维**：后台 worker 等待审批时会占着一个 `tasks.max_running` 名额，`:tasks` 里能看到它在等审批。
6. **回滚**：revert 本批提交，或者设 `agents.worker: false`（受保护键，人可以改）。

## 验证

- **单测**：
  - `native`：`agent` 的 enum 与 `cwd` 校验；`task send` 的四种返回。
  - `tasks`：`Deliver` 的登记与清理。
  - `wiring`：
    - worker 工具集；
    - D1 各条件下 enum 有没有 worker；
    - worker 的审批器就是主会话审批链，包括 `guardDangerous`；
    - 拒绝转成普通结果；
    - 快照接线与 worker 检查点。
  - `config`：`agents.worker` 的默认值，以及受保护。
- **端到端**（`test/ptye2e`，假模型新增 worker 模式）：
  - W1：chat ask 模式下，前台 worker 写文件在终端询问，提示带来源；回答 always 后，同类调用不再询问；trace 有 `agent_type=worker`、`files_changed`。
  - W2：后台 worker 在主会话空闲时询问；你正在输入的内容在答完后恢复。
  - W3：两个后台 worker 在不同 `cwd` 里并行写入，都成功，改动清单各自正确。
  - W4：`task send` 之后，worker 下一次请求带上这条消息，trace 有 `steer_delivered`（来源 `parent`）；worker 结束后再发，返回错误。
  - W5：`:checkpoints` 有 `worker: …`，`:undo` 后文件恢复。
  - W6：worker 执行危险命令被拦。
  - W7：`suga run` 与 `--read-only` 下，`type` 里没有 worker。
- **ACP**：`acpprobe` 跑一次 worker 的 Ask，确认宿主收到带来源的 `RequestPermission`。
- **反向验证**：确认对应断言失败，且输出不含 `[build failed]`：
  - worker 改回非交互审批，W1 失败；
  - 去掉快照接线，W5 失败；
  - 去掉 `send` 的 Steer 调用，W4 失败；
  - 去掉 run 的入口判断，W7 失败。
- **真实模型**：chat 里让主 agent 建两个 worktree，各派一个后台 worker 修一处、跑测试，中途 `task send` 补一句；检查 trace 和改动清单。

## 待确认事项

- 无阻断项。0.2 的 Q1–Q5 与 0.3 的 Q6 都已由用户决定（见修订记录下的原话）。
- 两处细化，请在批准时确认：
  - ① sugasdk 的宿主默认不提供 worker，要显式打开（D1）。
  - ② 后台 worker 的 Ask 没人回答时，一直等到 `agents.timeout`，不另设审批超时（D3）。

## 后续（不在本期）

- 人在 chat 里直接给某个子 agent 发消息（例如 `:tasks send <id> …`）。
- suga 内建的 worktree 隔离：自动建目录、返回补丁、由主 agent 决定是否合入。

## 结论与人工计划 Gate

- 结论：worker 复用只读子 agent 的构建路径，权限上限由主会话审批链保证；并行和隔离交给主 agent 安排，suga 提供 `cwd` 和 FileGuard 兜底；`task send` 复用 Steer。
- 人工 Gate：两轴评审后，请用户批准设计，再写实施计划。推送、发版另行授权。

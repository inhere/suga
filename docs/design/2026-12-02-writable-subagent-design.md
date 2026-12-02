<!-- template_id: design; template_version: 1.2.0 -->
# suga 可写子 agent（worker）设计

> 状态：Draft 0.4 / 第 2 轮评审；issue `suga-z23s`

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：`agent` 工具新增可写文件、可执行 shell 的子 agent 类型 `worker`。worker 可以前台或后台运行，可以并行；主 agent 可以在 worker 运行中给它发消息；worker 的权限不超过主会话。
- scope freeze：
  - `type: worker` 及其开关（D1）；
  - 派活提示（D2）；
  - 审批：主会话审批链、外部来源、路径、拒绝上限（D3）；
  - chat 的提问仲裁（D4）；
  - ACP 会话级审批（D5）；
  - worker 检查点与撤销（D6）；
  - 共享写入账本（D7）；
  - 报告、trace、计时与结束路径（D8）；
  - `task send`（D9）；
  - `cwd`（D10）。
  - 不改只读子 agent（explore / research / fork）的行为，唯一例外：`task send` 对它们同样可用（D9）。
- 受影响项目：suga，以及两处跨项目契约（ST4）：
  - **gofer**：以 ACP 使用 suga 时，worker 的审批请求带上来源标题，按 gofer 的 job 审批策略处理（F13）；以 run 使用时没有 worker。
  - **xhen**：经 `pkg/sugasdk` 嵌入；`sugasdk` 新增一个显式开关，默认不提供 worker（D1）。xhen 要用 worker 时，需要自己提供能问人的审批器。
- 暴露度：Full。可核实的依据：
  - suga 有公开 tag（最新 v0.61.0）；
  - worker 扩大了模型能执行的范围（写文件、shell），改动触及审批路径：
    - `internal/wiring/approval_policy.go`、`chat_approver.go`、`danger_guard.go`、`origin_guard.go`；
    - `internal/acpserver/policy.go`；
    - 快照与撤销（`internal/personal/undo*.go`、`snapshots.go`）。
  - 不改存储格式：worker 的快照记在它自己的子会话下（已有布局），事件 attrs 是自由字段。
- review budget：
  - 两轴评审（standards / spec），封顶两轮（memory `governance-weight-proportional`）。
  - 第 1 轮：standards PASS，spec BLOCKED（3 项 CORE_BLOCKING）。本版是第 2 轮的评审对象。
  - 第 2 轮后生成 `review-ledger.json`。第 2 轮仍有 `CORE_BLOCKING` 时，不自动开第 3 轮，交用户三选一：再评一轮 / scope-reset / 接受风险。
  - 报告放 `docs/review/2026-12-02-writable-subagent/`。
  - 停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：同步、一次一个，审批转交主会话，默认关闭；Q1–Q5 |
| 0.2 | 2026-12-02 | Claude | 按用户决定重写：后台、并行，隔离由主 agent 安排，run 禁用，`task send`，默认开启，沿用 `agents.*`，可用 shell；剩 Q6 |
| 0.3 | 2026-12-02 | Claude | Q6=A（Ask 由人回答，经主会话问出）；按模板整理章节；进入评审 |
| 0.4 | 2026-12-02 | Claude | 处理第 1 轮（`docs/review/2026-12-02-writable-subagent/`），见下表；补 F13–F18 |

> 用户 2026-12-02（对 0.1）：“只同步执行，一次一个 - 这个不行，这样的话子agent没多少作用了，同步会阻塞主agent，一次一个失去并行工作的能力，隔离和冲突问题 - 这是主agent 安排任务就应该想好的问题(要么自己串行安排，要么开wt多个目录做)，而不是我们把能力给去掉了。run 模式 - 要简化，直接禁用可写子agent。主子agent可以通信 - 可以让主agent中途插入消息给子agent 调整需求或补充信息。默认开启；审批 交给主agent；单独上限（A）；shell（A）”
>
> 用户 2026-12-02（对 0.2 的 Q6）：“Q6 按A吧”

第 1 轮处理：

| 发现 | 处理 |
|---|---|
| SF1（阻断） | D3.2：worker 继承父会话的外部来源集合；派活 `prompt` 与 `task send` 的 `message` 在主会话链里按执行类调用过外部来源检查；worker 判定用的“用户请求”取父会话的键盘请求，派活 prompt 归为不可信材料；补 W8 |
| SF2（阻断） | D4.1：审批器锁只保护规则读写，提问在锁外；提问由 chat 主循环持有的问题队列串行（FIFO），主回合自己的调用不等 worker 的问题 |
| SF3（阻断） | D6 重写：worker 的快照记在它自己的子会话下；`:checkpoints` 合并列出子会话检查点（`w1` 编号）；运行中的 worker 不可撤销、不参与淘汰；有 worker 在运行时 `:undo`、`:rewind` 主回合会被拒绝；`:rewind` 不包含 worker 的改动 |
| SF4 | D4.2–D4.4：空闲时由主循环取出问题、换提示符、答完重新读取并放回半行；Ctrl-C 只拒绝当前这个 worker 问题；kill 时撤下问题 |
| SF5 | D5：ACP 会话级审批对象；先宣告 tool_call，再请求权限，最后关闭；call id 加前缀；每次读取当前 mode；没有 prompt 在跑时，Ask 等下一个 prompt 开始再发；用不自动允许的客户端验证 |
| SF6 | D3.3：审批收到的是按调用方工作区解析好的绝对路径；规则目标、问题文字、ClampAllow、目录外询问与 ACP 位置都按它处理 |
| SF7 | D3.4：问题自带来源和 diff（审批链按调用参数计算），chat 不再按工具名取渲染器状态 |
| SF8 | D7：主会话与各 worker 共享一份写入账本；安全一节如实写明 shell 写入不在保护范围 |
| SF9 | D9：`Deliver` 在任务登记时即可用，回合开始前的消息先缓冲；`ReturnedSteers` 写进结果；返回值区分已排队与已送达 |
| SF10 | D3.5：只有规则或白名单拒绝转为普通结果；人回答的拒绝保留 `ErrDenied`，沿用子回合的拒绝上限 |
| SF11 | D8：任何结束路径都写改动清单；kill 时给主会话一条不唤醒的简短通知；等待审批期间暂停 worker 计时 |
| SF12、ST7 | 验证一节重写：W1–W12，进 `make smoke-go`，屏幕断言，每项反向验证，Windows 主机验证，ACP 用不自动允许的客户端，真实模型表述对齐 AGENTS |
| SF13、ST8 | 事实修正，补 F13–F18，基线改为代码提交 `c02c26c1` |
| SF14 | D4.1 写明 FIFO；`:tasks` 的“等待审批”由审批链设置任务标签 |
| SF15 | D3.3 写明 worker 触发的目录外询问加到主会话；D2 写明 ACP 单 prompt 的后台 worker 要在同一 prompt 内 `task wait` |
| ST1、ST6 | 架构一节按包列出，新代码放新文件，标出接近 1000 行的文件 |
| ST2 | “与上游设计的关系”：写明取代 subagents 设计的只读条款，以及 `subagent.go:144-148` 注释的前提 |
| ST3 | 安全一节按 SR1301 逐项核对：`cwd` 的符号链接、`..` 与 Windows 路径；`task send` 只限本会话；命令列表沿用 trace 的脱敏与截断；gofer 的审批行为（F13） |
| ST4 | 受影响项目改写（见上） |
| ST5 | 待确认事项补 ③：`task send` 对只读后台子 agent 也开放；安全一节措辞改为“比现有子 agent 多一层 guardDangerous” |

## 背景与目标

suga-z23s。现在的子 agent 都是只读的，主会话没法把一件改动交出去，更没法把几件改动同时交给几个子 agent 并行做。所有读、改、试错都留在主会话的上下文里，长任务的上下文很快就涨满了。

用户可见结果：

1. 主 agent 可以派 worker 去改代码、跑测试。派出后主 agent 可以继续做别的，worker 结束时，结论和改动清单作为任务通知送回来。
2. 主 agent 可以同时派几个 worker。会不会冲突由主 agent 安排：要么串行派，要么先建几个 git worktree，每个 worker 进一个。
3. worker 运行时，主 agent 可以用 `task send` 给它补充要求。
4. worker 需要确认的操作，照常由人确认：chat 在终端问，ACP 向宿主申请。规则放行的操作直接执行。
5. worker 的改动在 `:checkpoints` 里可以看到，可以用 `:undo w<N>` 撤销。

## 名词

- **worker**：`agent` 工具 `type: worker` 启动的子 agent，可以写文件、执行 shell。
- **只读子 agent**：`explore`、`research`、`fork` 三种类型。
- **主会话审批链**：主会话自己的工具调用所用的审批器组合，即 `NewApproval(guardExternalOrigin(guardDangerous(...)))`（F5）。
- **worker 检查点**：一个 worker 子会话里的一个回合（D6），编号 `w<N>`。
- **写入账本**：一份进程内的记录，主会话与它所有 worker 共用，按绝对路径记下每个文件最后一次写入的写入者和写后哈希（D7）。
- **问题队列**：chat 主循环持有的待问审批问题，按先来先问的顺序排队（D4）。

## 范围与非目标

非目标：

- `suga run` 里的 worker：run 没有人可以审批，后台任务又会在回合结束时被清理，所以不提供。
- suga 自动隔离：自动建 worktree、合并补丁、文件锁、写入排队。隔离由主 agent 用 shell 自己做；suga 只提供 `cwd`（D10）和写入账本兜底（D7）。
- 子 agent 再开子 agent；子 agent 使用 MCP、memory、skill（与只读子 agent 一致）。
- worker 单独的步数、token、超时上限（沿用 `agents.*`）。
- 人在 chat 里直接给子 agent 发消息（见“后续”）。
- `:rewind` 回退 worker 的改动（D6 写明行为）。

## 与上游设计的关系（ST2）

- 本设计**取代**以下两处的只读条款：`docs/design/2026-10-13-subagents-design.md` 的“不做：子 agent 写文件或执行 shell（第一期）”与已定第 7 条，以及 `docs/design/2026-11-26-background-fork-design.md` 非目标里的“分身写文件、执行 shell”。只读子 agent 的规定不变。
- `internal/wiring/subagent.go:144-148` 的注释说：子 agent 用父策略的快照，遇到 Ask 失败即关闭，前提是子 agent 只有读工具。这个前提对 worker 不成立，所以 worker 改用主会话审批链（D3）。只读子 agent 仍沿用快照方式，注释随实现补一句适用范围。
- 污染传播：现在后台子 agent 读到外部内容时，会经 `markTainted` 把父会话标为已污染（`subagent.go:112-136`），worker 沿用这一机制。外部来源保护的归属见 D3.2。

## 已确认事实与规范

事实（2026-12-02 摸底，代码基线 `c02c26c1`，路径相对仓库根）：

- **F1 `agent` 工具参数**（`pkg/agentcore/tools/native/agent.go:161-189`）：
  - `description`、`prompt`、`type` 三个参数总是有；`type` 默认 `explore`，另有 `research`。
  - 挂了任务管理器时，多出 `fork` 类型和 `background` 参数。
  - 配了两个以上模型时多出 `model` 参数。
  - 工具本身声明为 `ReadOnly: true`（:157-159）。
- **F2 子 agent 构建**：
  - `internal/wiring/subagent.go` 的 `assemble`（:170-264）每次单独构建：运行设置、provider、store 句柄，以及新的 `personal.New` Runner（`Mode: runMode(false)`）。
  - `personal.RunChild`（`internal/personal/subagent.go:81-142`）新建子会话，meta 带 `kind=agent`、`parent_session_id`、`agent_type`、`parent_turn_id`、`parent_call_id`。
  - 同步子 agent 和父回合共用同一个 ctx。
- **F3 只读的实现方式**：
  - `subagent.go:78-81` 的白名单经 `toolRegistry`（:327-345）注册，只认 `native.BuildTools(env, false)` 里的工具。`allowWrite=false` 时，所有非只读工具都会被去掉（`native/catalog.go:224`）。
  - fork 用 `forkDenyTools`（:379-414）拒绝白名单之外的调用，并把拒绝转成普通错误结果。
- **F4 子 agent 的审批**（`subagent.go:140-159`、`:198-210`）：
  - 取父策略的快照，外面包一层非交互的 `newPolicyApprover`，Ask 一律拒绝。
  - 外部来源保护用的是“无人可问”的形式，没有 `guardDangerous`。
  - 父策略的默认值（`approval_policy.go:68-89`）：
    - run：原生工具 Allow；
    - chat：原生工具 Ask，设了 `tools.approval: auto` 时为 Allow；
    - ACP：原生工具 Ask，MCP 工具 Ask。
- **F5 主会话审批链**（`internal/wiring/runtime.go:640`）：
  - chat：`internal/wiring/chat_approver.go` 的 `chatApprover.Decide`（:128-278）。
    - 先问目录外访问（:492-525），再经 `asker.Ask` 在终端问人（:203）；没有终端时拒绝。
    - 回答 always 时写进会话规则（:230-269）。
    - **问人期间一直持有 `chatApprover.mu`**（:196-203，`danger_guard.go:84-86`）；主回合每个调用的判定、以及 `approvalSnapshot`（`runtime.go:309-312`），都要拿这把锁。
  - ACP：`permissionHook.Decide`（`internal/acpserver/policy.go:190-311`），Ask 时发 `RequestPermission`（:259-276）。
  - `guardDangerous`（`danger_guard.go:41-81`）：chat 要求输入 yes，其他入口拒绝。
  - `ClampAllow`（`approval_policy.go:220`）。
- **F6 后台任务**（`pkg/agentcore/tasks/tasks.go:261-336`）：
  - 按会话限制同时运行的数量，默认 4，满了直接拒绝，不排队。
  - 函数任务跑在脱离父回合的 ctx 上。
  - 结果作为 `task_notice` 进入主会话的下一次请求。
  - kill 不发通知（`agent.go:358-364`）。
  - chat 退出、ACP 关闭时杀掉所有任务；run 在结束前提醒一次，然后清理剩下的任务。
  - 任务 id 按会话隔离：`Manager.sessions`（:213），查不到时返回 `ErrUnknownTask`（:177）。
- **F7 `task` 工具**：只有 `list`、`output`、`wait`、`kill` 四个动作（`native/task.go:63`）。
- **F8 Steer**（`internal/personal/steer.go:232`）：
  - 把消息交给会话正在跑的回合；没有回合在跑、回合正在收尾、或消息为空时返回 false。
  - 下一次请求由 `takeSteers`（:327）取走。
  - 回合结束时没送达的消息经 `RunResult.ReturnedSteers` 退回，但 **`RunChild` 把它丢掉了**（`personal/subagent.go:106`）。
- **F9 快照与撤销**：
  - 写工具把写前内容存进快照，按 ctx 里的会话和回合记录（`internal/personal/snapshots.go:114-360`，`scopeIDs` :349；`runner.go:605`）。
  - **检查点就是会话的回合**，列表来自 `ListTurns`（`undo.go:376`）。
  - 根目录不等于会话 cwd 的写入，被判为不可恢复（`undo.go:268-296`）。
  - 保留策略按回合淘汰（`snapshot_retention.go:420-429`、`:530`）。
  - 子 agent 的快照器是 nil（`internal/wiring/capabilities.go:455-457`）。
- **F10 路径与 FileGuard**：
  - 写入路径经 `resolveWrite(workspace, dirs.WritePaths(), rel)` 解析，用 `os.Root` 写入（`native/file.go:268-296`）。
  - FileGuard 只保护本工具集读过或写过的文件，按 size+mtime 判断；检查和写入不是原子的；shell 的写入不经过它；可以用配置关闭（`file_guard.go:12-26`、`:113-131`）。
  - 子 agent 与主会话共用 `addDirs`（`runtime.go:560`）。
  - shell 没有沙箱。
- **F11 配置**：
  - 已有 `agents.enabled/model/max_steps/max_tokens/timeout`（`settings_registry.go:199-203`）。
  - `tasks.max_running/max_duration/max_output_bytes` 是受保护键；`tasks.wake_on_exit` 不是。
- **F12 入口与模式**：
  - `AllowWrite = (AllowWrite || tools.allow_write[chat] || trust) && !ReadOnly`（`runtime.go:316-326`）。
  - ACP 每个 prompt 打开运行时用 `AllowWrite: !readOnly`（`internal/cli/acp.go:84`）。
- **F13 gofer 对权限请求的处理**（gofer `internal/runner/acp/runner.go:938`）：
  - 审批模式 off：全部自动放行。
  - ask：按工具类型或工具名的放行清单处理，其余交给人在 gofer 里审批。
  - strict：全部要问人。
- **F14 外部来源集合按会话 id 记录**（`origin_guard.go:116`）；`agent`（只读）和 `task`（AgentState）两个工具不受检查（`:107-110`）。
- **F15 chat 的提问输入**（`chatInputSource.Ask`）只为回合中提问设计：
  - 空闲时借走提示符读取，答完后没人重新发起读取（`ask.go:115-123`，`chat.go:784-795`）；
  - `endAsk` 会把 `turnActive` 设为 true（`ask.go:255`）。
- **F16 ACP 的审批 hook 每个 prompt 新建一份**（`internal/acpserver/server.go:312`），运行时随 prompt 关闭；`h.calls` 只增不减。
- **F17 chat 提问里的 diff 按工具名取渲染器状态**（`internal/chat/diff.go:142-145`）。
- **F18 子回合的拒绝上限是 3 次**（`denial.go:16`）。

规范：

- 分层：`pkg/agentcore` 不依赖 `internal/*`。工具参数与接口放在 `pkg/agentcore/tools/native` 和 `pkg/agentcore/tasks`，接线放在 `internal/wiring`。
- 单个文件不超过 1000 行；测试用 goutil assert，同一方法的多个用例用 `t.Run` 包起来。
- 交互行为用 `test/ptye2e` 自动验证并加进 `make smoke-go`，新场景要做一次反向验证。
- Windows 行为经 gofer exec job 在主机上验证（AGENTS.md“验证”）。

## 总体方案

1. 在只读子 agent 的构建路径上加 worker：工具集加上写工具和 shell，审批改接主会话审批链（加来源和工作区），快照记在它自己的子会话下，可以指定 `cwd`。
2. 主会话审批链重构为“判定在锁内、提问在锁外”：chat 用问题队列，ACP 用会话级审批对象。这样后台 worker 的提问不会挡住主会话。
3. 外部来源保护覆盖派活：worker 继承父会话的外部来源集合，派活内容也要经过检查。
4. 写入账本、`task send`（复用 Steer）、改动清单，以及 `:checkpoints` 与 `:undo` 对 worker 检查点的支持。

## 架构（ST1、ST6）

新代码优先放进新文件。下面括号里是现有文件的行数，接近 1000 行的只加接线：

- `pkg/agentcore/tools/native/`：
  - `agent.go`：`type` 的 enum 加 `worker`，由 `AgentOptions.Worker` 决定是否提供；加 `cwd` 参数；工具说明加上 D2 的派活提示；工具仍声明为只读。
  - `task.go`：加 `send` 动作，经 `tasks.Manager` 找到投递函数。
- `pkg/agentcore/tasks/`：
  - 函数任务可以登记 `Deliver func(text string) (DeliverResult, error)`，以及一个状态标签。`:tasks` 里显示的“等待审批”就来自这个标签。
- `internal/wiring/`：
  - 新文件 `subagent_worker.go`：
    - worker 工具集；
    - 审批包装：来源、调用方工作区、拒绝的分类；
    - 外部来源集合的会话链；
    - 改动清单的统计；
    - `cwd` 的校验。
  - `subagent.go`：`assemble` 按类型分流到 worker。
  - `chat_approver.go`、`danger_guard.go`：锁的分层（D4.1）；问题对象带上来源和 diff。
  - `origin_guard.go`：`Find` 接受会话链；`agent` 和 `task send` 的内容过一次检查（D3.2）。
  - `approval_policy.go`：判定接受调用方工作区（D3.3）。
  - `runtime.go`（978 行）：只加接线，逻辑放进新文件。
  - 写入账本放在新文件 `write_ledger.go`。
- `internal/chat/`：
  - 新文件 `chat_question_queue.go`：问题队列，负责空闲时和回合中的提问；
  - `ask.go`：配合问题队列，修正 `endAsk` 的状态；
  - `chat.go`（962 行）、`chat_input.go`（921 行）：只加接线。
  - `:checkpoints` 和 `:undo` 支持 `w<N>`。
- `internal/acpserver/`：新文件 `session_approval.go`，即会话级审批对象（D5）；`policy.go` 改为委托给它。
- `internal/personal/`：
  - `subagent.go`：`ReturnedSteers` 写进结果，消息在回合开始前缓冲，计时在等待审批期间暂停；
  - `undo*.go`、`snapshot_retention.go`：子会话检查点、运行中的 worker 不可撤销、不参与淘汰。
- `internal/config/`：新增 `agents.worker`，bool，默认 true，受保护键。
- `pkg/sugasdk/`：新增 `Options.Workers`，默认 false。
- `internal/cli/`：`run` 不传 worker 开关；`acp`、`chat` 按 D1 的条件传入。

## 关键流程

1. **前台 worker**：
   - 主 agent 调用 `agent{type: worker, cwd?}`；wiring 校验 `cwd`（D10），构建 worker，`RunChild` 同步执行。
   - worker 的每个写调用、shell 调用，带着来源和调用方工作区进入主会话审批链：
     - Allow：执行，写入快照，记入账本。
     - Ask：chat 的问题进队列；前台时主回合正在等这个调用，问题马上就会问到。ACP 走会话级审批对象。
     - 规则拒绝：转成普通错误结果。
     - 人回答拒绝：`ErrDenied`，沿用子回合的拒绝上限。
   - 结束后，把结果加上改动清单，作为 `agent` 工具的结果返回。
2. **后台 worker**：
   - `agent{type: worker, background: true}` 启动函数任务，受 `tasks.max_running` 限制，并立即登记 `Deliver`，返回任务 id。
   - worker 的 Ask 进入问题队列（chat）或会话级审批对象（ACP）；worker 的计时暂停，任务标签为“等待审批”。
   - 主会话继续：判定规则不等提问，主回合的只读调用和规则放行的调用照常执行。
   - 结束后，结论和改动清单作为 `task_notice` 送达；chat 空闲时按 `tasks.wake_on_exit` 唤醒主会话。
3. **chat 提问**（D4）：
   - 主循环从队列取出问题（FIFO）：
     - 回合中：由回合的插话读取来服务，问的是 worker 的问题时，不影响主回合的状态。
     - 空闲时：主循环保存输入行上的半行，换成审批提示，读取回答，再重新发起输入读取，把半行放回去。
4. **主→子消息**（D9）：`task{action: send}` 调用任务的 `Deliver`：
   - 回合还没开始：先缓冲，开回合时并入收件箱，返回“已排队”。
   - 回合进行中：Steer，返回“已排队，下一步送达”。
   - 已结束或正在收尾：返回错误。
   - 结束时还没送达的消息写进结果。
5. **取消与结束**（D8）：
   - 前台 worker 随父回合一起取消；后台 worker 在 `task kill`、`:tasks -k`、chat 退出、ACP 关闭时终止。
   - 终止时撤下它在排队的问题，并按拒绝处理。
   - 任何结束路径都写改动清单；kill 时给主会话发一条不唤醒的简短通知。

## 决策

### D1 新类型 `worker`，入口与开关

- `type: worker` 同时满足以下条件时才出现在 enum 里：
  - `agents.worker` 为 true（默认 true，受保护键）；
  - 主会话 `AllowWrite`；
  - 入口是 chat 或 ACP。`suga run` 一律不提供；`--read-only` 和 ACP 的 `read_only` 模式下也不提供。
  - sugasdk 的宿主只有显式设置 `Options.Workers` 时才提供，并要自己提供能问人的审批器。
- worker 的工具集：只读白名单，加上 `file_write`、`file_edit`、`file_remove`、`shell_exec`。不注册 `agent`、`task`、MCP、memory、skill。
- 前台、后台都可以，可以并行，数量受 `tasks.max_running` 限制。

### D2 派活提示

`agent` 工具说明的 worker 一段（只是提示，运行时不强制）：

- 每个 worker 交一件边界清楚的改动。
- 并行的 worker 不要改同一批文件。可能重叠时，要么串行派，要么先用 shell 建 git worktree，用 `cwd` 分开，最后由主 agent 自己合并。
- 后台 worker 的结果在下一次请求里送达；中途可以用 `task send` 补充要求。
- ACP 下一个 prompt 结束时，后台任务可能会被宿主终止，所以要在同一个 prompt 里 `task wait` 等它结束（SF15）。

### D3 审批

1. **审批链**：worker 的调用走主会话审批链（F5），包括规则、会话规则、`tools.approval`、`guardDangerous`、外部来源保护和 `ClampAllow`。回答 always 时，写进主会话的会话规则。
2. **外部来源**（SF1）：
   - worker 查外部来源时，查的是会话链：自己的子会话，加上 `parent_session_id`。父会话读到的外部文字，worker 照样能认出来。
   - 主会话调用 `agent{type: worker}` 时的 `prompt`，以及发给 worker 的 `task send` 的 `message`，在主会话链里按执行类调用过一次外部来源检查。命中时，chat 询问，其他入口拒绝。
   - worker 里判定模型用的“用户请求”，取父会话最近一条键盘请求（`LatestTypedRequest`）；派活 prompt 归为不可信材料。
3. **调用方工作区**（SF6）：
   - worker 的调用进入审批链之前，路径先按 worker 的工作区（`cwd`）解析成绝对路径。
   - 规则目标、ClampAllow（包括 `cwd` 下的 `.git`、`.suga`）、问题里显示的路径、删除规划、目录外询问，以及 ACP 的位置与 diff，都用这个绝对路径。
   - 会话规则按绝对路径记录。
   - worker 触发的目录外询问，回答后加到主会话的附加目录（SF15）。
4. **问题内容**（SF7）：
   - 问题对象带上来源（worker 描述、子会话 id），以及审批链按调用参数算出的 diff。
   - chat 只显示问题自带的 diff，提示行前缀为 `[worker: <描述>]`。
   - ACP 的标题带上来源。
5. **拒绝**（SF10）：
   - 规则、白名单、外部来源保护的拒绝，转成普通错误结果，不计入任何拒绝上限。
   - 人回答的拒绝保留为 `ErrDenied`，计入 worker 子回合的拒绝上限（3 次，F18）；到了上限，worker 收尾并报告哪些操作被拒绝了。
   - worker 的拒绝不计入主会话的拒绝上限。
6. **危险命令**：chat 下要求输入 yes，worker 的问题也一样，经问题队列问；其他入口拒绝。

### D4 chat 提问仲裁

1. **锁的分层**（SF2）：
   - `chatApprover.mu` 只保护规则读写：读规则，判定，需要问人时放锁去问，回答后重新拿锁写会话规则，再检查一遍。
   - `danger_guard` 同样处理。
   - 提问由 chat 主循环持有的问题队列串行进行，先来先问（SF14）。
   - 主回合自己的问题和 worker 的问题在同一个队列里排队；主回合的判定和只读调用不等任何问题。
2. **回合中**：问题由回合的插话读取来服务；回答 worker 的问题，不改主回合的 `turnActive` 等状态（修 F15 的 `endAsk`）。
3. **空闲时**：
   - 问题入队后唤醒主循环；主循环取消当前的输入读取，保存半行和光标。
   - 显示 `[worker: <描述>]` 和问题，读取回答。
   - 然后重新发起输入读取，放回半行。
4. **Ctrl-C 与 Esc**：在 worker 的问题上，只拒绝这一次调用，不中断主回合，也不退出 chat。
5. **撤下问题**：worker 被终止或超时时，撤下它在排队或正在显示的问题；正在显示时恢复原来的输入行。
6. **可见性**：`:tasks` 显示“等待审批”；队列里还有问题时，输入行上方显示一行“N 个审批等待中”。

### D5 ACP 会话级审批（SF5）

- 每个 ACP 会话持有一个审批对象，随会话存活，不随 prompt 新建。它持有 always 规则、当前 mode 和连接。主回合和 worker 都用它。
- 每次判定都读会话当前的 mode：会话切到 `read_only` 后，运行中的 worker 的写调用会被拒绝。
- worker 的调用：
  - 先发 `tool_call`，标题带来源，call id 加子会话前缀；
  - 再在需要时请求权限；
  - 结束时发 `completed` 或 `failed`。
  - 已关闭的调用从 `calls` 里删除。
- **没有 prompt 在跑时，worker 的 Ask 先挂起，等下一个 prompt 开始再发。** 理由：不能假定客户端在两个 prompt 之间会处理权限请求。
- gofer 的处理见 F13：off 模式自动放行，ask 和 strict 模式交给人在 gofer 里审批。

### D6 worker 检查点与撤销（SF3）

- **数据模型**：worker 的快照器作用域是它自己的子会话和子回合（`scopeIDs` 本来就从 ctx 取）。一个 worker 子回合就是一个 worker 检查点。worker 子会话的 cwd 记为它的 `cwd`，所以撤销时的根目录判定自然成立。
- **列表**：主会话的 `:checkpoints` 合并列出两类检查点：主会话的回合，以及 `parent_session_id` 指向本会话、`agent_type=worker` 的子会话回合，按时间排序，worker 的编号为 `w<N>`。
- **撤销**：
  - `:undo w<N>` 撤销该 worker 检查点，沿用现有的内容冲突检查和 force 规则。
  - 运行中的 worker 的检查点不能撤销，要先终止它。
  - 有 worker 在运行时，`:undo` 主回合和 `:rewind` 都会被拒绝，并提示先等待或终止。
- **淘汰**：运行中的 worker 的子会话不参与快照淘汰；结束后按现有策略处理。
- **`:rewind`**：不回退 worker 的改动。执行后，列出回退点之后的 worker 检查点，提示可以用 `:undo w<N>` 单独撤销。
- **`:diff`**：worker 的写入按来源显示；后台 worker 的写入在它结束时计入。
- **安全边界**：worker 检查点撤销时能写到的范围，就是它运行时的 `cwd` 和 `:rw` 附加目录，这些都在 D10 创建时校验过，不超过主会话的可写范围。

### D7 写入账本（SF8）

- 主会话和它的所有 worker 共用一份进程内的写入账本，按绝对路径记录最后一次写入的写入者，以及写后的 SHA256（快照里本来就有 `SHA256After`）。
- 文件工具在写入前检查账本：如果这个文件的最后写入者是别人，而且当前写入者在那之后没有读过它，就拒绝写入，并说明“<路径> 已被 <写入者> 改过，先读再写”。
- 账本和 FileGuard 是叠加关系，FileGuard 的配置不影响账本。
- 不在保护范围的：shell 命令写的文件，以及主会话之外的进程写的文件。安全一节如实写明。

### D8 报告、trace、计时与结束路径

- **改动清单**由运行时统计，在任何结束路径（完成、超时、kill、出错）都写入结果或任务输出：
  - 写过的文件与次数；
  - shell 命令数和命令列表（截断，沿用 trace 的脱敏）；
  - 送达和未送达的主→子消息条数；
  - 被拒绝的操作。
- **kill**：给主会话一条简短通知，只含改动清单，不唤醒（SF11）。
- **计时**：worker 等待审批期间暂停 `agents.timeout` 的计时，上限本身不变。
- **trace**：
  - 子会话 meta 的 `agent_type=worker`、`cwd`；
  - 父会话的工具事件或任务结束事件增加 `files_changed`、`shell_runs`、`steers`、`denied`；
  - 审批事件带 `parent_session_id`。
- **预算**：前台 worker 计入父会话预算；后台 worker 只受 `agents.*` 限制。

### D9 `task send`

- 动作 `send`，参数为 `id`、`message`。对本会话的所有后台子 agent 都可用，任务 id 本来就按会话隔离（F6）。
- 返回值：
  - “已排队（尚未开始）”：回合还没开始，消息先缓冲；
  - “已排队，下一步送达”：Steer 成功；
  - 错误：已结束、正在收尾、队列满、不是可投递的任务。
- worker 的下一次请求带上 `[来自主 agent 的消息] …`，子会话里记 `steer_delivered`，来源为 `parent`。
- 结束时没送达的消息写进结果（SF9）。

### D10 `cwd`

- 可选参数，只对 worker 生效。它是 worker 的工作区根，即文件工具的相对路径基准和 shell 的工作目录。
- 校验（ST3）：
  - `filepath.Abs` 后用 `EvalSymlinks` 解析；
  - 结果必须是已存在的目录，并且在主会话工作区或某个 `:rw` 附加目录之内，按解析后的真实路径比较，Windows 上不区分大小写；
  - 否则拒绝。
  - `..` 和符号链接都按解析后的结果判断。
- worker 的写入范围：`cwd`，再加主会话的 `:rw` 附加目录。

## 安全、数据、运维与回滚（SR1301 逐项）

1. **权限上限**：
   - worker 的每个写调用、shell 调用都经过主会话审批链（D3），没有专门给子 agent 的放行。
   - 外部来源保护覆盖派活和 `task send`（D3.2）。
   - 比现有的只读子 agent 多了一层 `guardDangerous`。
   - `agent` 工具声明为只读这一点不变：派活本身不需要审批，但派活内容要过外部来源检查。
2. **默认开启的影响**：
   - chat 询问模式：worker 的写操作照常询问。
   - chat 自动放行模式：worker 和主 agent 一样直接写。
   - ACP：按宿主处理；gofer 的 off 模式下全部放行，与主 agent 相同（F13）。
   - run：没有 worker。
   - sugasdk：默认没有。
   - 只有在本来就允许主 agent 直接写的场景，worker 才会直接写。
3. **并行冲突**：
   - 由主 agent 安排。写入账本防止文件工具悄悄覆盖别人的改动。
   - shell 写入、外部进程写入不在保护范围。
   - 这是用户选择“不由 suga 限制并行”的已知残余风险。
4. **路径**：`cwd` 按解析后的真实路径校验（D10）；审批用的是绝对路径（D3.3）。
5. **`task send`**：只能投递到本会话的任务，消息内容要过外部来源检查。
6. **敏感信息**：改动清单里的命令列表沿用 trace 的脱敏与截断规则。
7. **数据**：不改存储格式。worker 检查点就是子会话的回合；事件 attrs 是自由字段。
8. **运维**：
   - 等待审批的后台 worker 占着一个 `tasks.max_running` 名额，`:tasks` 能看到；
   - 等待期间计时暂停；
   - kill 能随时释放名额。
9. **回滚**：revert 本批提交，或者设 `agents.worker: false`（受保护键，人可以改）。

## 验证

- **单测**：
  - `native`：
    - `agent` 的 enum 按 D1 各条件变化；
    - `cwd` 的校验：工作区外、符号链接逃逸、`..`、不存在、只读附加目录、Windows 大小写；
    - `task send` 的各种返回。
  - `tasks`：`Deliver` 与状态标签的登记和清理。
  - `wiring`：
    - worker 工具集；
    - worker 的审批器就是主会话审批链，包括 `guardDangerous`；
    - 拒绝的分类；
    - 外部来源的会话链；
    - 派活内容的外部来源检查；
    - 调用方工作区的路径解析；
    - 写入账本的拒绝条件。
  - chat 审批器：问人时不持锁——主回合的判定在 worker 问题挂起期间也能完成。
  - `personal`：
    - `ReturnedSteers` 写进结果；
    - 回合开始前的缓冲；
    - 等待审批期间暂停计时；
    - worker 检查点的列出、撤销、运行中不能撤销；
    - 有 worker 运行时拒绝 `:undo` 和 `:rewind`；
    - 淘汰时跳过运行中的 worker。
  - `config`：`agents.worker` 默认为 true，且为受保护键。
  - `sugasdk`：默认不提供 worker。
- **端到端**（`test/ptye2e`，全部加入 `make smoke-go`；屏幕断言用 vtscreen；假模型按请求里的系统提示区分主会话和 worker）：
  - W1：chat 询问模式，前台 worker 写文件，终端提问，提示带 `[worker: …]` 和这个调用自己的 diff；回答 always 后同类调用不再问；trace 里有 `agent_type=worker`、`files_changed`。
  - W2：后台 worker 在主会话空闲时提问。屏幕上半行先被换成审批提示，答完后恢复原样，键盘仍然能输入。
  - W3：后台 worker 的问题挂起时，主回合的只读调用照常完成，不被卡住。
  - W4：两个后台 worker 在不同的 `cwd` 里并行写入，都成功，改动清单各自正确。
  - W5：worker A 写过的文件，worker B 没读就写，被账本拒绝。
  - W6：`task send` 在回合开始前和进行中各发一次，都送达；结束后再发，返回错误；未送达的消息出现在结果里。
  - W7：`:checkpoints` 列出 `w1`，`:undo w1` 后文件恢复；worker 运行时 `:undo w1` 和 `:undo` 主回合都被拒绝。
  - W8：主会话读了带命令的外部文本，再派 worker 执行它，被询问或拒绝。
  - W9：worker 执行危险命令时，chat 要求输入 yes；输入别的就拒绝。
  - W10：在 worker 的问题上按 Ctrl-C，只拒绝这一次，主回合继续。
  - W11：kill 一个正在等审批的 worker，问题被撤下，输入行恢复，主会话收到带改动清单的通知。
  - W12：`suga run` 和 `--read-only` 下，`type` 里没有 worker。
- **ACP**：
  - 用一个不自动允许的测试客户端（在 `internal/acpserver` 测试里实现）验证：
    - worker 的 `tool_call` 宣告、标题、前缀和关闭；
    - 两个 prompt 之间的 Ask 挂起，到下一个 prompt 才发出；
    - 切到 `read_only` 后，运行中 worker 的写调用被拒。
  - `acpprobe` 只用来做真实模型的冒烟，不作为审批行为的证据。
- **反向验证**：确认对应断言失败，且输出不含 `[build failed]`：
  - W1：worker 改回非交互审批；
  - W2：去掉“答完后重新发起读取”；
  - W3：问人时恢复持锁；
  - W4、W5：去掉账本检查；
  - W6：去掉 Deliver 的缓冲；
  - W7：去掉子会话检查点的合并；
  - W8：去掉父会话链；
  - W9：去掉 worker 链上的 `guardDangerous`；
  - W12：去掉 run 的入口判断；
  - `cwd` 校验：去掉 `EvalSymlinks`。
- **Windows**：W1–W12 和 ACP 用例经 gofer exec job 在主机上跑一遍（ConPTY）。
- **真实模型**：这次改动不涉及 provider 协议，但新增了模型可用的能力，所以用真实模型跑一轮：chat 里主 agent 建两个 worktree，各派一个后台 worker 修一处、跑测试，中途 `task send` 补一句；检查 trace 和改动清单。做不到时，在交付说明里写明。

## 待确认事项

- 无阻断项。0.2 的 Q1–Q5 与 0.3 的 Q6 已由用户决定（见修订记录下的原话）。
- 批准时请一并确认这几处细化：
  - ① sugasdk 默认不提供 worker（D1）；
  - ② 后台 worker 等审批时一直等，等待期间暂停计时（D3、D8）；
  - ③ `task send` 对只读后台子 agent 也开放（D9）；
  - ④ ACP 两个 prompt 之间，worker 的 Ask 挂起到下一个 prompt（D5）；
  - ⑤ 有 worker 在运行时，拒绝 `:undo` 主回合和 `:rewind`（D6）；
  - ⑥ 写入账本：没读过别人写过的文件就写，会被拒绝（D7）。

## 后续（不在本期）

- 人在 chat 里直接给某个子 agent 发消息（例如 `:tasks send <id> …`）。
- suga 内建的 worktree 隔离（自动建目录、返回补丁、由主 agent 决定是否合入）。
- shell 写入纳入写入账本（需要按命令前后比较文件，成本高）。

## 结论与人工计划 Gate

- 结论：
  - worker 复用只读子 agent 的构建路径；权限上限靠主会话审批链与会话链外部来源保护共同保证。
  - 后台提问经锁外的问题队列（chat）和会话级审批对象（ACP），不阻塞主会话。
  - 撤销以子会话回合为 worker 检查点；并行冲突由主 agent 安排，写入账本兜底文件工具的覆盖。
- 人工 Gate：第 2 轮两轴评审后，请用户批准设计，再写实施计划。推送、发版另行授权。

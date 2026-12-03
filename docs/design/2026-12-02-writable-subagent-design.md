<!-- template_id: design; template_version: 1.2.0 -->
# suga 可写子 agent（worker）设计

> 状态：Draft 0.6 / 已批准（2026-12-02）；issue `suga-z23s`

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：`agent` 工具新增可写文件、可执行 shell 的子 agent 类型 `worker`。worker 可以前台或后台运行，可以并行；主 agent 可以在 worker 运行中给它发消息；worker 的权限不超过主会话。
- scope freeze：
  - `type: worker` 及其开关（D1）；
  - 派活提示（D2）；
  - 审批判定：主会话策略、外部来源、路径、拒绝上限（D3）；
  - 审批转交：worker 的 Ask 转给主 agent，由主 agent 用 `task approve` 向人请求（D4）；
  - ACP：会话级的策略与外部来源（D5）；
  - worker 检查点与撤销（D6）；
  - 共享写入账本（D7）；
  - 报告、trace、计时与结束路径（D8）；
  - `task send`（D9）；
  - `cwd`（D10）。
  - 不改只读子 agent（explore / research / fork）的行为，唯一例外：`task send` 对它们同样可用（D9）。
- 受影响项目：suga，以及两处跨项目契约（ST4）：
  - **gofer**：以 ACP 使用 suga 时，worker 的审批经主 agent 的 `task approve` 发出；权限请求的标题保持原工具名，来源放在 `_meta` 和 content 里，gofer 按工具名配置的 `ask_tools` 照常生效（SR2-6）。以 run 使用时没有 worker。
  - **xhen**：经 `pkg/sugasdk` 嵌入。宿主开了 `AllowWrite` 就提供前台 worker（D1），worker 的 Ask 交给宿主自己的 `Approver`，和主 agent 一样。不新增 sugasdk 选项。
- 暴露度：Full。可核实的依据：
  - suga 有公开 tag（最新 v0.61.0）；
  - worker 扩大了模型能执行的范围（写文件、shell），改动触及审批路径：
    - `internal/wiring/approval_policy.go`、`chat_approver.go`、`danger_guard.go`、`origin_guard.go`；
    - `internal/acpserver/policy.go`；
    - 快照与撤销（`internal/personal/undo*.go`、`snapshots.go`）。
  - 不改存储格式：worker 的快照记在它自己的子会话下（已有布局），事件 attrs 是自由字段。
- review budget：
  - 两轴评审（standards / spec），封顶两轮（memory `governance-weight-proportional`）。
  - 第 1 轮：standards PASS，spec BLOCKED（3 项 CORE_BLOCKING），已在 0.4 处理。
  - 第 2 轮（对 0.4）：两轴 PASS，无开放 `CORE_BLOCKING`。
  - 0.5 按用户 2026-12-02 的决定改写了审批（D3–D5），并处理第 2 轮的纠正项，这部分**未复核**；批准时会一并披露。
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
| 0.5 | 2026-12-02 | Claude | 按用户决定，worker 的 Ask 不在终端直接问，转给主 agent，由主 agent 用 `task approve` 向人请求；等待审批上限 30 分钟。随之删去 chat 问题队列、空闲时插问和 ACP 跨 prompt 挂起。处理第 2 轮纠正项（见第 2 轮处理表），未复核 |
| 0.6 | 2026-12-02 | Claude | 用户在 D1 处批注“为何不提供呢？有什么问题吗”：sugasdk 没有不提供的理由，改为跟随 `AllowWrite` 提供前台 worker（sugasdk 没有任务管理器，所以没有后台 worker），不新增选项；待确认 ① 删去 |

> 用户 2026-12-02（对 0.1）：“只同步执行，一次一个 - 这个不行，这样的话子agent没多少作用了，同步会阻塞主agent，一次一个失去并行工作的能力，隔离和冲突问题 - 这是主agent 安排任务就应该想好的问题(要么自己串行安排，要么开wt多个目录做)，而不是我们把能力给去掉了。run 模式 - 要简化，直接禁用可写子agent。主子agent可以通信 - 可以让主agent中途插入消息给子agent 调整需求或补充信息。默认开启；审批 交给主agent；单独上限（A）；shell（A）”
>
> 用户 2026-12-02（对 0.2 的 Q6）：“Q6 按A吧”
>
> 用户 2026-12-02（对 0.4）：“允许后台和并行之后，chat 里抢占输入行提问 - 子agent跟现在的一样，不输出到term呀，只是显示有子agent在运行即可，为何会抢占”；“要是子agent的要审批的输出麻烦，也可让它转给主agent, 主agent向我请求，这样始终只有主agent与我对话使用term”；“好的，按这个改，上限 30 分钟”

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

第 2 轮处理（报告 `spec-review-r2.md`、`standards-review-r2.md`；0.5 修订未复核）：

| 发现 | 处理 |
|---|---|
| SR2-1、SR2-2、SR2-3、SR2-4 | 审批改为转交主 agent（D4）。worker 不再在终端提问，chat 问题队列、空闲时插问、借用插话读取都已删去。主会话审批器的锁保持现状；worker 的规则判定可能在主回合问人时短暂等待，已写入 D3.1 |
| SR2-5 | D5：ACP 每个会话持有一份策略视图和一个外部来源实例，每个 prompt 的运行时与 worker 共用；worker 不使用 prompt 级的 hook |
| SR2-6 | 权限请求标题保持工具名，来源放在 `_meta` 和 content 里（D4.3、D5） |
| SR2-7 | 等待审批上限 30 分钟，到点按拒绝处理（D4.5，用户决定） |
| SR2-8 | D7：账本挂在 wiring 的工具注册层；检查、写入、记账在同一把进程锁里完成；读取经包装后记录；撤销后更新账本；只在本会话启动过 worker 之后才生效（ST2-1） |
| SR2-9 | D6：子会话 meta 记录 `write_roots`，撤销时按它判断根目录；运行状态取子会话的 `status=running`；两种淘汰都跳过运行中的子会话；编号改为固定的 `w:<子会话名>` |
| SR2-10 | D8：软截止和硬截止都由同一个可暂停时钟驱动 |
| SR2-11 | D9：缓冲和收件箱的交接在同一把锁里完成 |
| SR2-12 | D3.5：拒绝来源由转交结果直接给出；Ctrl-C 按拒绝处理 |
| SR2-13 | F16 改正 |
| SR2-14 | D1：worker 的只读部分取 explore 白名单（不含 `web_fetch`、`web_search`） |
| SR2-15 | D4.6：worker 结束时，挂着的请求作废；迟到的回答丢弃，`task approve` 返回“worker 已结束” |
| ST2-1 | D7 只在本会话启动过 worker 之后生效；待确认 ⑥ 写明也约束主会话 |
| ST2-2 | 待确认 ⑦：经 `task approve` 回答 always、批准目录外访问，作用于主会话；安全一节披露 |
| ST2-3 | 待确认 ⑧：gofer off 模式下 worker 的写入和 shell 无人审批，与主 agent 相同 |
| ST2-4 | 反向验证清单逐项对应 W1–W12 |
| ST2-5 | 架构补列漏掉的文件，标出接近上限的文件 |
| ST8 | 代码基线改为 `b9cfc1b2` |

## 背景与目标

suga-z23s。现在的子 agent 都是只读的，主会话没法把一件改动交出去，更没法把几件改动同时交给几个子 agent 并行做。所有读、改、试错都留在主会话的上下文里，长任务的上下文很快就涨满了。

用户可见结果：

1. 主 agent 可以派 worker 去改代码、跑测试。派出后主 agent 可以继续做别的，worker 结束时，结论和改动清单作为任务通知送回来。
2. 主 agent 可以同时派几个 worker。会不会冲突由主 agent 安排：要么串行派，要么先建几个 git worktree，每个 worker 进一个。
3. worker 运行时，主 agent 可以用 `task send` 给它补充要求。
4. worker 需要人确认的操作不直接问人，而是转给主 agent，主 agent 用 `task approve` 向人请求：chat 在终端问，ACP 向宿主申请。只有主 agent 与人对话、使用终端。规则放行的操作直接执行。
5. worker 的改动在 `:checkpoints` 里可以看到，可以用 `:undo w:<名字>` 撤销。

## 名词

- **worker**：`agent` 工具 `type: worker` 启动的子 agent，可以写文件、执行 shell。
- **只读子 agent**：`explore`、`research`、`fork` 三种类型。
- **主会话审批链**：主会话自己的工具调用所用的审批器组合，即 `NewApproval(guardExternalOrigin(guardDangerous(...)))`（F5）。
- **worker 检查点**：一个 worker 子会话里的一个回合（D6），编号 `w:<子会话名>`。
- **写入账本**：一份进程内的记录，主会话与它所有 worker 共用，按绝对路径记下每个文件最后一次写入的写入者和写后哈希（D7）。
- **审批请求**：worker 遇到 Ask 时生成的一份记录，内容包括请求 id、worker、工具、参数、绝对路径、diff、原因（ask / 危险命令 / 外部来源），由 suga 保存（D4）。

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
- 用户 2026-12-02 选定的“审批交给主会话”（Q6）。0.5 按用户的补充决定落实为：Ask 转给主 agent，由主 agent 用 `task approve` 向人请求；最终回答仍然来自人。

## 已确认事实与规范

事实（2026-12-02 摸底，代码基线 `b9cfc1b2`，路径相对仓库根）：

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
- **F16 ACP 的审批 hook 每个 prompt 新建一份**（`internal/acpserver/server.go:312`），运行时随 prompt 关闭（`:378`）；`h.calls` 在 `AfterTool` 里删除（`policy.go:364`），从不经过 `AfterTool` 的调用会留在里面。外部来源集合每个运行时一份（`runtime.go:634`）。
- **F19 外部来源保护的询问**也在 `chatApprover.mu` 锁内进行（`origin_guard.go:201-215`）。
- **F20 gofer 的 `ask_tools` 按权限请求的标题匹配工具名**（gofer `internal/runner/acp/runner.go:998`、`:1408`）。
- **F17 chat 提问里的 diff 按工具名取渲染器状态**（`internal/chat/diff.go:142-145`）。
- **F18 子回合的拒绝上限是 3 次**（`denial.go:16`）。

规范：

- 分层：`pkg/agentcore` 不依赖 `internal/*`。工具参数与接口放在 `pkg/agentcore/tools/native` 和 `pkg/agentcore/tasks`，接线放在 `internal/wiring`。
- 单个文件不超过 1000 行；测试用 goutil assert，同一方法的多个用例用 `t.Run` 包起来。
- 交互行为用 `test/ptye2e` 自动验证并加进 `make smoke-go`，新场景要做一次反向验证。
- Windows 行为经 gofer exec job 在主机上验证（AGENTS.md“验证”）。


## 总体方案

1. worker 沿用只读子 agent 的构建路径：工具集加上写工具和 shell，判定用主会话的策略（加上来源和调用方工作区），快照记在它自己的子会话下，可以指定 `cwd`。
2. 审批转交：worker 遇到 Ask 时不问人，而是生成审批请求、通知主 agent，自己等待。主 agent 用 `task approve` 把请求交给主会话审批链；这次调用总是问人，回答结果再送回 worker。前台 worker 的 Ask 当场作为主回合的提问，提示里带上来源。
3. 外部来源保护覆盖派活：worker 继承父会话的外部来源集合，派活的 prompt 与 `task send` 的消息也要经过检查。
4. 写入账本、`task send`（复用 Steer）、改动清单，以及 `:checkpoints` 和 `:undo` 对 worker 检查点的支持。

## 架构（ST1、ST6、ST2-5）

新代码放进新文件。括号里是现有文件行数，标“只加接线”的文件只改接线，逻辑放在新文件里。

- `pkg/agentcore/tools/native/`：
  - `agent.go`：`type` 加 `worker`，是否提供由 `AgentOptions.Worker` 决定；加 `cwd` 参数；工具说明加 D2；工具仍声明为只读。
  - `task.go`：加 `send`、`approve`、`deny` 三个动作，经接口调用宿主提供的实现。
- `pkg/agentcore/tasks/`：
  - `tasks.go`（860 行，只加接线）；
  - 新文件 `deliver.go`：函数任务的 `Deliver` 登记、审批请求登记，以及状态标签（“等待审批”）。
- `internal/wiring/`：
  - 新文件 `subagent_worker.go`：worker 工具集、判定包装（来源、调用方工作区、拒绝分类）、审批请求的生成与等待、改动清单、`cwd` 校验。
  - 新文件 `worker_approval.go`：`task approve` 和 `task deny` 的实现。`approve` 把存好的请求作为一次强制 Ask 交给主会话审批链。
  - 新文件 `write_ledger.go`：写入账本，以及对工具注册表的包装（D7）。
  - `subagent.go`：`assemble` 按类型分流到 worker。
  - `capabilities.go`：worker 的 `env` 接上快照器，作用域为子会话。
  - `origin_guard.go`：`Find` 接受会话链；派活和 `task send` 的内容要过一次检查。
  - `approval_policy.go`：判定接受调用方工作区。
  - `runtime.go`（978 行，只加接线）。
- `internal/personal/`：
  - `subagent.go`：`ReturnedSteers` 写进结果；子会话 meta 记录 `cwd`、`write_roots`、`status`；可暂停的时钟。
  - `steer.go`：开回合时把缓冲并入收件箱。
  - `tasks.go`：审批请求的通知。
  - `undo*.go`：子会话检查点、`write_roots` 的根目录判定、运行中不能撤销。
  - `snapshot_retention.go`：两种淘汰都跳过运行中的子会话。
- `internal/chat/`：
  - `:checkpoints`、`:undo` 支持 `w:<名字>`，放在 `chat_undo.go` 及新文件；
  - `:tasks` 显示“等待审批”；
  - `chat.go`（962 行）、`chat_input.go`（921 行）不改。
- `internal/acpserver/`：新文件 `session_state.go`，每个会话一份策略视图和外部来源实例（D5）；`server.go`、`policy.go` 只加接线。
- `internal/config/`：新增 `agents.worker`（bool，默认 true，受保护键）。`settings_registry.go`（819 行）只加一行登记。
- `pkg/sugasdk/`：不改接口，`AllowWrite` 为 true 时向 wiring 传入 worker 开关。
- `internal/cli/`：`run` 不传 worker 开关；`acp`、`chat` 按 D1 传入。

## 关键流程

1. **前台 worker**：
   - 主 agent 调 `agent{type: worker, cwd?}`，wiring 校验 `cwd`（D10）并构建 worker，`RunChild` 同步执行。
   - worker 的每个写调用、shell 调用，带着来源和调用方工作区进入判定（D3）：
     - Allow：执行，写入快照，记入账本。
     - 规则拒绝：返回普通错误结果。
     - Ask：主回合正在等这个 worker，所以直接以主回合的提问去问人，提示里带上来源和 diff。ACP 下用当前 prompt 的 hook。
   - 结束时，结果加上改动清单，作为 `agent` 工具的结果返回。
2. **后台 worker**：
   - `agent{type: worker, background: true}` 启动函数任务，受 `tasks.max_running` 限制，登记 `Deliver`，返回任务 id。
   - 遇到 Ask 时：
     - 生成审批请求，作为任务通知送进主会话。chat 空闲时会唤醒主会话，和任务结束时一样。
     - worker 暂停计时并等待，任务标签为“等待审批”。
   - 主 agent 处理请求：
     - `task approve`：suga 把存好的请求作为强制 Ask 交给主会话审批链。chat 在终端问人，ACP 经当前 prompt 的 hook 向宿主申请。人的回答送回 worker。
     - `task deny`：直接拒绝，不问人。
     - 30 分钟内没处理，按拒绝处理。
   - 结束后，结论和改动清单作为 `task_notice` 送达。
3. **主→子消息**：`task{action: send}` 调用 `Deliver`（D9）。
4. **取消与结束**：
   - 前台 worker 随父回合一起取消；后台 worker 在 `task kill`、`:tasks -k`、chat 退出、ACP 关闭时终止。
   - 挂着的审批请求作废。
   - 任何结束路径都写改动清单；kill 时给主会话发一条不唤醒的简短通知。

## 决策

### D1 新类型 `worker`，入口与开关

- `type: worker` 同时满足以下条件时才出现在 enum 里：
  - `agents.worker` 为 true（默认 true，受保护键）；
  - 主会话 `AllowWrite`；
  - 入口是 chat 或 ACP。`suga run`、`--read-only`、ACP 的 `read_only` 模式下都不提供。
  - sugasdk：宿主开了 `AllowWrite` 就提供，规则与 chat、ACP 相同。sugasdk 不挂任务管理器，没有 `background` 参数，所以只有前台 worker；它的 Ask 交给宿主的 `Approver`（nil 时一律拒绝）。宿主能让主 agent 做的事，worker 也只能做这些。
  - 不提供的情形及其原因：`suga run`（用户决定，run 里没人能审批，后台任务会在回合结束时被清理）；`--read-only` 和 ACP 的 `read_only` 模式（主会话本身不能写）。
- worker 的工具集：explore 白名单（`file_read`、`file_list`、`file_grep`、`file_find`、`file_symbols`、`file_refs`），加上 `file_write`、`file_edit`、`file_remove`、`shell_exec`。不含 `web_fetch`、`web_search`、`agent`、`task`、MCP、memory、skill。需要上网查资料时，由主 agent 另派 research（SR2-14）。
- 前台、后台都可以，可以并行，数量受 `tasks.max_running` 限制。

### D2 派活提示

`agent` 工具说明里 worker 一段（只是提示，运行时不强制）：

- 每个 worker 交一件边界清楚的改动。
- 并行的 worker 不要改同一批文件；可能重叠时，串行派，或者先用 shell 建 git worktree，用 `cwd` 分开，最后由主 agent 自己合并。
- 后台 worker 的结果在下一次请求送达；中途可以用 `task send` 补充要求。
- worker 需要审批时会发来审批请求：要放行就用 `task approve` 交给人确认，不放行就用 `task deny`。
- ACP 下一个 prompt 结束时后台任务可能被宿主终止，要在同一个 prompt 里 `task wait`。

### D3 审批判定（worker 一侧）

1. **策略**：
   - worker 的调用按主会话的策略判定：规则、会话规则、`tools.approval`、`ClampAllow`、`guardDangerous` 的危险判定，以及外部来源检查。
   - 结果有三种：Allow、规则拒绝、Ask。危险命令和外部来源命中都算 Ask。
   - 判定要读主会话审批器的规则，会拿 `chatApprover.mu`。主回合问人时持锁，worker 的判定会短暂等待，这一点接受，不改锁的结构（SR2-1、SR2-2）。
2. **外部来源**（SF1）：
   - worker 查外部来源时，查的是会话链：自己的子会话，加上 `parent_session_id`。
   - 主会话里，`agent{type: worker}` 的 `prompt` 和发给 worker 的 `task send` 的 `message`，都按执行类调用过一次外部来源检查。命中时，chat 询问，其他入口拒绝。
   - worker 里判定模型用的“用户请求”，取父会话的 `LatestTypedRequest`。
3. **调用方工作区**（SF6）：
   - 路径先按 worker 的 `cwd` 解析成绝对路径，再拿去判定。
   - 规则目标、ClampAllow（包括 `cwd` 下的 `.git`、`.suga`）、显示的路径、删除规划、目录外询问、ACP 的位置与 diff，都用这个绝对路径。
   - 会话规则按绝对路径记录。
4. **前台 worker 的 Ask**：当场作为主回合的提问。chat 的提示前缀为 `[worker: <描述>]`，diff 按这个调用的参数计算（SF7）；ACP 用当前 prompt 的 hook，标题保持原工具名（D4.3）。
5. **拒绝**（SF10、SR2-12）：
   - 规则拒绝、白名单拒绝、外部来源拒绝（非交互入口）：转成普通错误结果，不计入拒绝上限。
   - 以下拒绝回到 worker 时都是 `ErrDenied`，计入 worker 子回合的拒绝上限（3 次，F18），到了上限 worker 收尾并报告：
     - 人拒绝，包括在提问上按 Ctrl-C；
     - 主 agent 用 `task deny` 拒绝；
     - 等待超时。
   - worker 的拒绝不计入主会话的拒绝上限。

### D4 审批转交主 agent（后台 worker）

1. **请求**：
   - 后台 worker 遇到 Ask 时，生成审批请求，登记在任务上，内容见“名词”。
   - 给主会话发一条任务通知：“worker「<描述>」请求审批（<请求 id>）：<工具> <路径或命令摘要>”，用 `task approve` 或 `task deny` 处理。
   - chat 空闲时唤醒主会话；ACP 下随下一次请求送达。
2. **`task approve {id, request}`**：
   - suga 取出存好的请求，作为一次**强制 Ask** 交给主会话审批链：不看 `tools.approval: auto` 和规则，总是问人。
   - 危险命令在 chat 下仍然要求输入 yes。
   - 显示的内容（来源、工具、绝对路径、diff）来自存好的请求，主 agent 改不了。
   - 回答：
     - 允许：worker 执行；
     - 总是允许：写进主会话的会话规则（披露见待确认 ⑦）；
     - 拒绝或 Ctrl-C：worker 收到 `ErrDenied`。
   - `task approve` 的结果告诉主 agent 人的回答。
3. **ACP**：
   - `task approve` 是主 agent 在 prompt 里的调用，走当前 prompt 的 hook，所以不存在 prompt 之间请求权限的问题。
   - 权限请求的标题**保持原工具名**（例如 `shell_exec`），来源放在 `_meta.suga.worker` 和 content 里。gofer 按工具名配置的 `ask_tools` 照常命中（SR2-6）。
4. **`task deny {id, request, reason?}`**：主 agent 直接拒绝，不问人；`reason` 转给 worker。
5. **等待上限**：
   - 请求发出后 30 分钟内没被处理，就按拒绝处理，worker 收到“等待审批超时”（用户决定）。
   - 等待期间暂停 worker 的计时；超时不占用 worker 自己的 `agents.timeout`。
6. **作废**（SR2-15）：worker 结束后，它挂着的请求作废。迟到的 `task approve` 或 `task deny` 返回“worker 已结束”；正在提问时 worker 结束，回答直接丢弃。
7. **可见性**：`task list` 和 `:tasks` 显示“等待审批（N）”。

### D5 ACP（SR2-5）

- 每个 ACP 会话持有一份 `session_state`，包括策略视图（规则与 always 规则）、外部来源实例和当前 mode。每个 prompt 的运行时和 worker 共用它，不随 prompt 关闭。
- worker 的判定每次都读会话当前的 mode：会话切到 `read_only` 后，运行中的 worker 的写调用会被拒绝。
- worker 不使用 prompt 级的 hook，也不直接向宿主发权限请求：前台的 Ask 走当前 prompt 的 hook（D3.4），后台的 Ask 走 `task approve`（D4）。
- gofer 的处理见 F13：off 模式下全部放行，ask、strict 模式交给人在 gofer 里审批。

### D6 worker 检查点与撤销（SF3、SR2-9）

- **数据模型**：
  - worker 的快照器作用域是它自己的子会话和子回合。一个子回合就是一个 worker 检查点。
  - 子会话 meta 记录 `cwd` 和 `write_roots`（启动时的 `cwd` 与 `:rw` 附加目录）。
  - `RunChild` 开始时设 `status=running`，结束时（任何路径）清除。
- **编号**：`w:<子会话名>`，例如 `w:002-3k`。worker 一般只有一个回合；有多个回合时，写成 `w:<名字>.<回合序号>`。编号固定，不随列表变化。
- **列表**：`:checkpoints` 合并列出主会话的回合，以及 `parent_session_id` 指向本会话、`agent_type=worker` 的子会话回合，按时间排序。
- **撤销**：
  - `:undo w:<名字>` 沿用现有的内容冲突检查和 force 规则。根目录判定按子会话的 `write_roots`：每个根目录在撤销时仍须位于主会话工作区或 `:rw` 附加目录之内。
  - 子会话还是 `status=running` 时，不能撤销它。
  - 有 worker 在运行时，`:undo` 主回合和 `:rewind` 都会被拒绝，提示先等待或终止。
- **淘汰**：按回合淘汰和全局配额淘汰（`snapshot_retention.go:589-610`）都跳过 `status=running` 的子会话。
- **`:rewind`**：不回退 worker 的改动；执行后列出回退点之后的 worker 检查点，提示可以用 `:undo w:<名字>` 撤销。
- **`:diff`**：worker 的写入按来源显示；后台 worker 的写入在它结束时计入。

### D7 写入账本（SF8、SR2-8、ST2-1）

- **挂载**：wiring 包装工具注册表里的 `file_read`、`file_write`、`file_edit`、`file_remove`。主会话和 worker 都经过包装；`pkg/agentcore` 不变。
- **生效时机**：只在本会话启动过 worker 之后生效。没有用过 worker 的会话，行为和现在完全一样。
- **记录**：按绝对路径记录最后一次写入的写入者（主会话或 worker 子会话）和写后 SHA256；读取时记录“谁在什么版本读过”。
- **检查**：写入前，如果最后写入者是别人，而且当前写入者在那之后没读过这个文件，就拒绝，并说明“<路径> 已被 <写入者> 改过，先读再写”。
- **原子性**：检查、写入、记账在同一把进程锁里完成。同一进程里，文件工具的写入是串行的。
- **撤销**：`:undo` 恢复文件后，账本里这些路径的写入者记为 undo；之后任何写入者都要先读再写。
- **不在保护范围**：shell 写的文件，以及其他进程写的文件。

### D8 报告、trace、计时与结束路径

- **改动清单**由运行时统计，在任何结束路径（完成、超时、kill、出错）都写入结果或任务输出：
  - 写过的文件和次数；
  - shell 命令数和命令列表（截断，沿用 trace 的脱敏）；
  - 主→子消息送达和未送达的条数；
  - 审批请求的处理结果；
  - 被拒绝的操作。
- **kill**：给主会话发一条简短通知，只含改动清单，不唤醒。
- **计时**（SR2-10）：`RunChild` 的软截止和硬截止都由同一个可暂停的时钟驱动，Runner 的 `Config.Now` 也注入这个时钟。等待审批期间暂停计时，上限本身不变。
- **trace**：
  - 子会话 meta 记录 `agent_type=worker`、`cwd`；
  - 父会话的事件增加 `files_changed`、`shell_runs`、`steers`、`denied`、`approvals`；
  - 审批请求和回答记为事件，带 `parent_session_id`。
- **预算**：前台计入父会话预算；后台只受 `agents.*` 约束。

### D9 `task send`

- 动作 `send`，参数为 `id`、`message`。对本会话的所有后台子 agent 都可用；任务 id 按会话隔离（F6）。
- 回合开始前收到的消息先缓冲；开回合时，在同一把锁里把缓冲并入收件箱（SR2-11）。
- 返回值：
  - “已排队（尚未开始）”；
  - “已排队，下一步送达”；
  - 错误：已结束、正在收尾、队列满、不可投递。
- worker 的下一次请求带上 `[来自主 agent 的消息] …`，子会话记一条 `steer_delivered`，来源为 `parent`。
- 结束时没送达的消息写进结果。

### D10 `cwd`

- 可选参数，只对 worker 生效：worker 的工作区根。
- 校验：
  - 先 `filepath.Abs`，再 `EvalSymlinks`；
  - 必须是已存在的目录，并且在主会话工作区或 `:rw` 附加目录之内；按真实路径比较，Windows 上不区分大小写；
  - 否则拒绝。
- worker 的写入范围：`cwd`，再加主会话的 `:rw` 附加目录。

## 安全、数据、运维与回滚（SR1301 逐项）

1. **权限上限**：
   - worker 的每个写调用、shell 调用，都按主会话的策略判定（D3）。Ask 只能由人回答：前台当场问，后台经 `task approve` 强制问人。
   - 主 agent 能做的只有转交（approve）或拒绝（deny），不能替人放行。
   - 外部来源保护覆盖派活和 `task send`。
   - worker 比现有只读子 agent 多一层 `guardDangerous`。
2. **权限放大的途径**（ST2-2）：人经 `task approve` 回答“总是允许”，或批准访问目录外，作用于主会话的会话规则和附加目录，和主 agent 自己的提问效果相同（待确认 ⑦）。
3. **默认开启的影响**：
   - chat 询问模式：worker 的写操作经主 agent 转交给人。
   - chat 自动放行模式：worker 和主 agent 一样直接写。
   - ACP：按宿主处理。gofer off 模式下，worker 的写入和 shell 无人审批，与主 agent 相同（待确认 ⑧）。
   - run：没有 worker。sugasdk：跟随 `AllowWrite`，只有前台，审批交给宿主的 `Approver`。
4. **并行冲突**：由主 agent 安排。写入账本保证同一进程的文件工具不会悄悄覆盖别人的改动；shell 写入和外部进程不在保护范围，这是用户选择不限制并行的已知残余风险。
5. **路径**：`cwd` 按真实路径校验（D10）；审批用绝对路径（D3.3）。
6. **`task send`、`task approve`、`task deny`**：只能作用于本会话的任务；`task send` 的内容要过外部来源检查。
7. **敏感信息**：改动清单和审批请求里的命令沿用 trace 的脱敏与截断。
8. **数据**：不改存储格式。worker 检查点就是子会话的回合；子会话 meta 新增几个字段（自由 JSON）。
9. **运维**：等待审批的 worker 占着一个 `tasks.max_running` 名额，最长 30 分钟；`:tasks` 能看到，可以随时 kill。
10. **回滚**：revert 本批提交，或者设 `agents.worker: false`（受保护键，人可以改）。

## 验证

- **单测**：
  - `native`：
    - `agent` 的 enum 随 D1 的各个条件变化；
    - `cwd` 校验：在工作区外、符号链接逃逸、`..`、目录不存在、只读附加目录、Windows 大小写；
    - `task send`、`approve`、`deny` 的各种返回。
  - `tasks`：`Deliver`、审批请求、状态标签的登记和清理。
  - `wiring`：
    - worker 工具集，不含上网工具；
    - 判定按主会话策略；
    - 拒绝分类；
    - 外部来源的会话链；
    - 派活内容的检查；
    - 调用方工作区；
    - `task approve` 是强制 Ask，`auto` 模式下也问人；
    - 写入账本的拒绝条件、原子性和生效时机。
  - `personal`：
    - `ReturnedSteers` 写进结果；
    - 回合开始前的缓冲；
    - 可暂停的时钟；
    - `status=running` 的设置与清除；
    - `write_roots` 的根目录判定；
    - 淘汰时跳过运行中的子会话；
    - 有 worker 运行时拒绝 `:undo` 和 `:rewind`。
  - `config`：`agents.worker` 默认 true，且为受保护键。
  - `sugasdk`：`AllowWrite` 为 false 时没有 worker；为 true 时有前台 worker、没有 `background`，worker 的 Ask 交给宿主 `Approver`。
  - `acpserver`：`session_state` 跨 prompt 共用；切到 `read_only` 后，worker 的写调用被拒绝。
- **端到端**（`test/ptye2e`，全部加入 `make smoke-go`，屏幕断言用 vtscreen；假模型按请求里的系统提示区分主会话和 worker，并能发出 `task approve`）：
  - W1：chat 询问模式，前台 worker 写文件，终端当场提问，提示带 `[worker: …]` 和这个调用的 diff；trace 有 `agent_type=worker`、`files_changed`。
  - W2：后台 worker 遇到 Ask，主会话收到审批请求通知（空闲时被唤醒）；主 agent `task approve`，终端问人，回答允许后 worker 写入成功。
  - W3：chat 自动放行模式下，`task approve` 仍然问人。
  - W4：两个后台 worker 在不同 `cwd` 下并行写入，都成功，改动清单各自正确。
  - W5：worker A 写过的文件，worker B 没读就写，被账本拒绝。
  - W6：`task send` 在回合开始前和进行中各发一次，都送达；结束后再发返回错误；未送达的消息出现在结果里。
  - W7：`:checkpoints` 列出 `w:<名字>`，`:undo` 后文件恢复；worker 运行时，撤销它和撤销主回合都被拒绝；写进 `:rw` 附加目录的改动也能撤销。
  - W8：主会话读了含命令的外部文本，再派 worker 执行它，被询问或拒绝。
  - W9：worker 执行危险命令时，前台在终端要求输入 yes；后台经 `task approve` 同样要求输入 yes。
  - W10：`task deny` 和等待超时（测试把上限调短）都让 worker 收到拒绝；连续拒绝 3 次后，worker 收尾并报告。
  - W11：kill 一个正在等审批的 worker，请求作废，迟到的 `task approve` 返回“worker 已结束”；主会话收到带改动清单的通知。
  - W12：`suga run` 和 `--read-only` 下，`type` 里没有 worker。
- **ACP**：`internal/acpserver` 测试里放一个不自动允许的客户端，验证：
  - 后台 worker 的审批经 `task approve` 在 prompt 内发出权限请求，标题是原工具名，`_meta` 带来源；
  - 切到 `read_only` 后，worker 的写调用被拒绝。
  - `acpprobe` 只用于真实模型冒烟。
- **反向验证**：每项都确认对应断言失败，且输出不含 `[build failed]`：
  - W1：worker 改回快照加非交互审批；
  - W2：去掉审批请求的通知；
  - W3：`task approve` 不强制 Ask；
  - W4：`cwd` 不作为工作区；
  - W5：去掉账本检查；
  - W6：去掉 Deliver 的缓冲；
  - W7：去掉 `write_roots` 判定；
  - W8：去掉父会话链；
  - W9：去掉 worker 判定里的危险判定；
  - W10：去掉等待上限；
  - W11：去掉请求作废；
  - W12：去掉 run 的入口判断；
  - `agents.worker` 受保护：去掉 Protected 标记；
  - `cwd` 校验：去掉 `EvalSymlinks`。
- **Windows**：W1–W12 和 ACP 用例经 gofer exec job 在主机跑一遍（ConPTY）。
- **真实模型**：改动不涉及 provider 协议，但新增了模型可用的能力，所以仍跑一轮：chat 里主 agent 建两个 worktree，各派一个后台 worker 修一处、跑测试，中途 `task send` 补一句，并处理一次审批请求；检查 trace 和改动清单。做不到时，在交付说明里写明。

## 待确认事项

- 无阻断项。Q1–Q6 和 0.5 的审批转交、30 分钟上限都已由用户决定（见修订记录下的原话）。
- 批准时请一并确认这几处细化：
  - ② 等待审批期间暂停 worker 的计时（D4.5、D8）。
  - ③ `task send` 对只读后台子 agent 也开放（D9）。
  - ④ worker 的只读部分取 explore 白名单，不能上网（D1）。
  - ⑤ 有 worker 在运行时，拒绝 `:undo` 主回合和 `:rewind`（D6）。
  - ⑥ 写入账本在本会话启动过 worker 之后生效，也约束主会话的文件工具：没读过别人写过的文件就写，会被拒绝（D7）。
  - ⑦ 经 `task approve` 回答“总是允许”或批准访问目录外，作用于主会话（安全 2）。
  - ⑧ gofer off 模式下，worker 的写入和 shell 无人审批，与主 agent 相同（安全 3）。

## 后续（不在本期）

- 人在 chat 里直接给某个子 agent 发消息。
- suga 内建的 worktree 隔离（自动建目录、返回补丁、由主 agent 决定是否合入）。
- shell 写入纳入写入账本。

## 结论与人工计划 Gate

- 结论：
  - worker 沿用只读子 agent 的构建路径，判定用主会话策略。
  - Ask 只由人回答：前台当场问，后台经主 agent 的 `task approve` 强制问人。只有主 agent 使用终端。
  - 撤销以子会话回合为 worker 检查点；并行冲突由主 agent 安排，写入账本兜底文件工具。
- 人工 Gate：
  - 请用户批准本设计 0.5，再写实施计划。推送、发版另行授权。
  - 批准时披露：
    - 第 2 轮两轴均 PASS，无开放 `CORE_BLOCKING`；
    - 0.5 按用户决定改写了 D3–D5，并处理了第 2 轮的纠正项，这些修订未复核。

批准记录：2026-12-02 用户原话“批准设计 0.6”。回应的批准请求披露了：第 2 轮两轴 PASS；0.5（审批转交）与 0.6（sugasdk 跟随 `AllowWrite`）的修订未复核；待确认 ②–⑧ 七处细化。

## 实施记录

按计划 `docs/plans/2026-12-02-writable-subagent-plan.md` 0.5（2026-12-02 批准）实施，集成分支 `feat/worker`。本节只追加，上文已批准正文不改。

### 任务合并

| 任务 | 合并提交 | 内容 |
|---|---|---|
| T2 | `b5c321bf` | `agents.worker` 配置键 |
| T3 | `5cdb64ee` | personal 运行侧：可暂停计时、预开收件箱、子会话 meta |
| T1 | `0c6fefba` | pkg 契约：`tasks.Mailbox`、`tools/worker.go`、`agent`/`task` 的 worker 面 |
| T5a | `991d7119` | chat 审批器拆出提问半段，worker 提问 |
| T4 | `457c8c2e` | worker 检查点、撤销与淘汰 |
| T5b | `430308ee` | wiring：worker 构建、逐层判定、入口开关、改动清单 |
| T8 | `705bd1e3` | 写入账本 |
| T7a | `25db9ad5` | 后台审批转交（`task approve` 强制问人） |
| T9 | `d047aa82` | ACP 会话级状态与 worker 提问 |
| T6 | `6565daf4` | chat 的 worker 检查点、`:undo`、`:tasks`、`:diff` |
| — | `7d20714a` | Windows 修复：worker 测试的 shell 语义与路径大小写；i18n 模板先展开 `\n` 再代入参数（参数里的 Windows 路径曾被切碎） |
| T7b | `58599253` | `task send` 绑定子 agent 收件箱 |
| T11 | `15da9b48` | README、suga-guide、gofer 接入文档、CHANGELOG |
| T10 | `7f7fd1d5` | ptye2e W1–W12 |
| — | `4589a532` | 修复：被退回的 `task send` 消息不再同时计入已送达（D8 送达与未送达分开计数） |
| — | `a9106161` | staticcheck：删除未用的 `lastPolicy`，简化追加 |
| T13 | `95b7d7f1` | 修复：经人批准的目录外调用按判定时的绝对路径执行（此前相对路径 `../..` 仍被工具判为 path escape） |

### 偏离与新增（计划 V1–V11，均经计划批准）

| ID | 内容摘要 | 落点 |
|---|---|---|
| V1 | 等待审批 30 分钟上限只在单测验证；W10 端到端改测 `task deny` 与 3 次拒绝上限 | T7a `25db9ad5`；T10 `7f7fd1d5` |
| V2 | 子会话不写 `cwd`/`status` meta，改用 `Cwd` 列与 `worker_state`、`worker_seen_at`、`worker_label` | T3 `5cdb64ee`；T4 `457c8c2e` |
| V3 | 撤销只看进程内登记表；淘汰看登记表或 5 分钟心跳 | T4 `457c8c2e` |
| V4 | 判定放在 `classifyWorker` 与 `worker_judge.go`，`approval_policy.go` 不改 | T5a `991d7119`；T5b `430308ee` |
| V5 | worker 的 Runner 不设作业截止（`DeadlineEnv`） | T5b `430308ee` |
| V6 | 前台 `:diff` 显示完整 diff；后台结束时只列文件 | T6 `6565daf4` |
| V7 | 新增文件与公共 API（`tasks.Mailbox`、`Reporter.QuietNotify`、`Runner.SteerChild`、`PausableClock` 等） | T1、T3、T4、T5b、T6、T9 |
| V8 | `task send` 在 Bind 前最多缓冲 8 条；账本分区保留到进程退出 | T1 `0c6fefba`；T7b `58599253`；T8 `705bd1e3` |
| V9 | ACP 后台 worker 无裁决模型，外部来源命中即拒绝 | T9 `d047aa82` |
| V10 | 事件字段 `steers` 拆为 `steers_delivered`、`steers_returned` | T1 `0c6fefba`；T3 `5cdb64ee` |
| V11 | D3.1 由用户 2026-12-02 选择 A 裁定：ACP 与 sugasdk 下非硬危险删除与外部来源命中直接拒绝，同主链；只有 chat 问人 | T5b `430308ee`；T9 `d047aa82` |

### 实施中发现

- i18n：`Catalog.T` 原先在代入参数后才展开模板里的 `\n`，参数中的 Windows 路径（如 `C:\new\...`）被切成两行。已改为先展开再代入（`7d20714a`），与 worker 无关但由 worker 的 Windows 测试暴露。
- W10 端到端：worker 第三次被拒后的结束通知，可能在拒绝 r3 的那个主回合里由运行时注入（下一次模型请求之前），也可能单独起一个通知回合，取决于时序；只有后者在屏幕上显示。W10 改为检查模型请求里收到了结束通知（T10 `bb55e08f`）。
- 真实模型验证发现两处缺陷并已修复：
  - `task send` 的消息在 worker 最后一次请求之后才进收件箱，被退回，却同时记成 `steers_delivered=1`、`steers_returned=1`（`4589a532`）；
  - worker 用相对路径 `../../NOTES.md` 写自己 cwd 外的文件，人经 `task approve` 回答 `[w]` 后，工具仍报 path escape：判定用的是绝对路径，工具拿到的仍是相对路径（T13 `95b7d7f1`）。
- 登记的后续 issue：suga-fukd（`task deny` 的原因与等待超时没有传给 worker 模型）、suga-npqy（ptye2e 的一个已有用例在 Windows 负载下偶发失败）。

### 验证（T12）

- 容器：`go test -race ./...`、`go vet`、staticcheck、`make smoke-go`（ptye2e 全包，1430 s）通过。
- 主机 `suga-verify`（`95b7d7f1`）：linux-race、linux-ci-sim、fmt-vet-staticcheck、windows、staticcheck、smoke-chat 全部通过（29m34s）。
- Windows autocrlf clone（`tmp/suga-z23s/win/`）：`go test ./...` 与 ptye2e 全包由 suga-verify 的 windows 步骤覆盖。另在该 clone 上把 `TMP` 设到工作空间仓库内补跑过一次：`TestChatAddDirCommands`、`TestChatPTYSmokeHistoryScope` 及若干读祖先规则 / git 根的单测失败，基线 `d44b299e` 同样失败，`TMP` 恢复系统默认后全部通过，属测试环境（临时目录落在外层 git 仓库内、路径过长导致折行），与本批无关。
- 真实模型（command-code `deepseek-v4.1-flash`，夹具 `tmp/suga-z23s/real/`，隔离 `SUGA_HOME`）：
  - chat 共 5 轮，每轮 10–15 次主会话模型调用：主 agent 建两个 git worktree，派两个后台 worker 并行修复、跑测试、提交；`task send` 送达（`steers_delivered=1`）；worker 写 cwd 外文件经 `task approve` 转人、回答 `[w]` 后写入成功（`approvals=1`，第 5 轮）；
  - acpprobe：前台 worker 经 ACP 权限请求（标题为原工具名）写入并读回文件，1 个 prompt，`end_turn`。

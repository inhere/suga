<!-- template_id: design; template_version: 1.2.0 -->
# suga 可写子 agent（worker）设计

> 状态：Draft 0.2 / 待确认 Q6；issue `suga-z23s`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：worker 类型、同步执行一次一个、审批转交主会话、快照归入父回合、默认关闭，待确认 Q1–Q5 |
| 0.2 | 2026-12-02 | Claude | 用户 2026-12-02 的决定：worker 可以后台、可以并行，隔离和冲突由主 agent 安排（串行或各开 worktree），suga 不加限制；run 模式禁用；主 agent 可以中途给子 agent 发消息；默认开启；审批交给主 agent 一侧；上限沿用 `agents.*`；worker 可用 shell。重写 D2–D6，新增 D7（主→子消息）、D8（工作目录），剩 Q6 |

> 用户 2026-12-02 原话：“只同步执行，一次一个 - 这个不行……隔离和冲突问题 - 这是主agent 安排任务就应该想好的问题(要么自己串行安排，要么开wt多个目录做)，而不是我们把能力给去掉了。run 模式 - 要简化，直接禁用可写子agent。主子agent可以通信 - 可以让主agent中途插入消息给子agent 调整需求或补充信息。默认开启；审批 交给主agent；单独上限（A）；shell（A）”

## 背景与目标

现在的子 agent 都是只读的：`agent` 工具的 `explore`、`research`、`fork` 三种类型，只能用读文件、上网类工具（`internal/wiring/subagent.go:78-81` 的白名单，再经 `BuildTools(env, false)` 去掉所有写工具）。主会话没法把改动交出去，更没法把几件改动同时交给几个子 agent 并行做。

目标：
- 新增可写文件、可执行 shell 的子 agent；
- 它可以前台跑，也可以后台跑，可以几个并行；
- 主 agent 可以中途给它发消息，调整要求或补充信息；
- 它的权限不超过主会话。

隔离与冲突由主 agent 在派活时自己安排：要么串行派，要么先开几个 git worktree，每个 worker 进一个。suga 不替主 agent 限制并行，但要提供：
- 让 worker 在指定目录工作的参数（D8）；
- 发现冲突的兜底（D5 的 FileGuard）；
- 足够的提示，让主 agent 知道这件事需要它来安排。

不做：
- `suga run` 里的 worker（禁用，见 D1）。
- 子 agent 再开子 agent；子 agent 使用 MCP、memory、skill（与只读子 agent 一致）。
- suga 自动创建或合并 worktree（由主 agent 用 shell 自己做）。

## 现状要点（调研结论）

- **只读的实现方式**：靠结构白名单，不是靠模式。
  - 子 agent 的审批器是父策略的快照，外面包一层非交互审批器：遇到 Ask 就拒绝。
  - 子 agent 的审批链里没有 `guardDangerous`。
  - 父策略按入口不同：
    - chat ask 模式：写操作要问人（Ask）；
    - chat `tools.approval: auto`：直接放行（Allow）；
    - run：要问人的一律拒绝；
    - ACP：Ask 转为向宿主申请权限。
- **后台任务**：
  - `tasks.Manager` 按会话限制同时运行的数量（`tasks.max_running`，默认 4，和 shell、agent、fork 共用），满了不排队，直接拒绝。
  - 后台子 agent 跑在脱离父回合的 ctx 上，结果作为 `task_notice` 进入主会话的下一次请求。
  - `task` 工具目前只有 `list`、`output`、`wait`、`kill` 四个动作。
- **插话机制**：
  - `Runner.Steer(sessionID, msg)` 把消息交给该会话正在跑的回合；
  - 下一次模型请求时，消息作为一条用户消息进入请求，同时记一条 `steer_delivered` 事件；
  - 回合结束时还没送达的会退回。
  - 每个子 agent 有自己的 Runner 和子会话，所以可以直接对它 Steer。
- **快照**：
  - 子 agent 的工具环境里快照器是 nil，`:undo`、`:checkpoints`、`:diff` 都看不到子 agent 的改动。
  - FileGuard 按工具集各有一份。
  - 子 agent 和主会话共用同一个 `addDirs` 对象，主会话加的 `:rw` 目录对子 agent 同样有效。

## 方案

### D1 新类型 `worker`，入口与开关

- `agent` 工具的 `type` 增加 `worker`，同时满足以下条件时才出现在 enum 里：
  - `agents.worker` 为 true（**默认 true**，受保护键）；
  - 主会话允许写（`AllowWrite`；`--read-only` 和 ACP 的 `read_only` 模式下都没有）；
  - 入口是 chat 或 ACP。`suga run` 一律不提供 worker：run 里没有人可以审批，后台任务又会在回合结束时被清理，两者都不适合 worker。
- worker 的工具集：只读白名单，加上 `file_write`、`file_edit`、`file_remove`、`shell_exec`。不注册 `agent`、`task`、MCP、memory、skill。
- worker 可以前台跑，也可以 `background: true` 后台跑；可以同时开多个。数量受 `tasks.max_running` 限制，和其他后台任务共用这个额度。

### D2 主 agent 的派活提示

`agent` 工具的说明里，worker 一段写明以下内容。这些写在工具说明里，不在运行时强制：

- 每个 worker 交一件边界清楚的改动；结束时会附上它改了哪些文件。
- **并行的 worker 不能改同一批文件**。可能重叠时，要么串行派，要么先用 shell 建 git worktree，用 `cwd` 让每个 worker 进各自的目录，最后自己合并。
- 后台 worker 完成后，结果会在下一次请求里送达；中途可以用 `task send` 补充要求（D7）。

### D3 审批

worker 的工具调用走**主会话的审批链**：`guardExternalOrigin(guardDangerous(policy))`，和主会话同一套策略与会话规则，审批事件带上 worker 来源（描述、子会话 id）。

- **Allow / Deny**：规则命中，或策略默认（chat auto 模式下写操作 Allow 等）时，直接生效，不打扰任何人。
- **Ask**：由谁回答，见 Q6。
- 危险命令保护和 `ClampAllow`（不能写 `.git`、`.suga`、SUGA_HOME、规则文件）同样生效。
- 被拒绝的调用返回普通错误结果，不计入主会话的每回合拒绝上限。

### D4 快照、撤销与 `:diff`

- worker 的工具环境接上主会话的快照器。每个 worker 的一次运行，在**主会话**里形成一个独立的检查点，标签为 `worker: <描述>`：
  - 它不挂在某个父回合下面，因为后台 worker 可能跨越好几个父回合；
  - `:checkpoints` 能列出它，`:undo` 能单独撤销它；
  - shell 命令照旧只列出来，不撤销。
- `:diff`：worker 的写工具结果会转发给渲染器，并标上来源。后台 worker 的改动在它结束时计入主会话的 `:diff`。

### D5 冲突兜底

- 每个 worker 用自己的 FileGuard。某个文件在它读过之后被别人改过（主 agent 或另一个 worker），它再写会被拒绝，并返回“文件在你读过之后被改动”。这时它要重新读，或者停下来说明。
- 主 agent 也是同理：写一个被 worker 改过的文件前，必须先重新读。
- suga 不加文件锁、不排队。冲突由主 agent 的安排避免；FileGuard 只保证不会悄悄覆盖别人的改动。

### D6 报告、trace 与预算

- worker 结束时，结果里除了它自己的报告，还附上运行时统计的**改动清单**：
  - 写过的文件和次数；
  - 执行过的 shell 命令数和命令列表（截断）；
  - 收到过几条主 agent 发来的消息。
- trace：
  - 子会话 meta 的 `agent_type=worker`；
  - 父会话的工具事件或任务结束事件增加 `files_changed`、`shell_runs`、`steers`；
  - 审批事件带 `parent_session_id`；
  - 主→子消息在子会话里记为 `steer_delivered`，来源为 `parent`。
- 上限：沿用 `agents.max_steps/max_tokens/timeout`，不单独设 worker 上限。预算按现有规则：前台计入父会话，后台只受 `agents.*` 约束。

### D7 主 agent 中途给子 agent 发消息

- `task` 工具新增动作 `send`：`{"action":"send","id":"<task id>","message":"..."}`。
  - 目标是正在运行的后台子 agent，所有类型都可以，不限于 worker。
  - 实现：通过任务登记的子 Runner 和子会话 id 调用 `Runner.Steer`，来源记为 `parent`。
  - 子 agent 的下一次模型请求会带上这条消息，提示格式为 `[来自主 agent 的消息] ...`。
- 返回值：
  - 已送达队列：返回 ok；
  - 子 agent 已结束、正在收尾或队列满了：返回错误结果并说明原因，主 agent 可以等它结束后再派新任务。
- 前台子 agent 运行时，主 agent 正在等它，发不了消息，所以 `send` 只对后台子 agent 有意义。
- chat 里人可以用 `:tasks` 查看后台任务。人直接给子 agent 发消息不在本期范围（见“后续”）。

### D8 工作目录 `cwd`

- `agent` 工具为 worker 增加可选参数 `cwd`：worker 的工作区根，即文件工具的相对路径基准和 shell 的工作目录。
  - 必须是主会话的工作区之内，或者是一个 `:rw` 附加目录之内的已有目录，否则拒绝。
  - 不填时使用主会话的工作区。
- worker 的写入范围就是这个 `cwd` 和主会话的 `:rw` 附加目录。主 agent 可以先用 `git worktree add .worktrees/x` 建好目录，再派 worker 进去。

## 待确认事项

- **Q6 worker 的 Ask 由谁回答**。你的原话是“审批交给主agent”，有两种理解，选法不同，安全边界不同：
  - **A（推荐）由人回答，从主会话那边出**：chat 在终端问、ACP 向宿主申请，和主会话自己的 Ask 完全一样，问题前面带上 worker 来源。
    - 前台 worker 运行时，终端是空着的，可以直接问。
    - 后台 worker 的 Ask 会排进主会话的待审批队列，worker 这一步就停下来等。
      - chat：在空闲的输入行上方插一条提示，把审批问题放到输入行，答完再恢复你正在输入的内容；如果主会话正在跑回合，就在当前这个工具调用结束后的间隙里问。
      - ACP：直接发 `RequestPermission`。
      - 一直没人回答时，worker 会在 `agents.timeout` 到点时整体结束。
    - 这样 worker 能做的不超过人能批准的范围。
  - **B 由主 agent（模型）回答**：worker 的 Ask 变成一条通知，发给主 agent；主 agent 用 `task approve/deny` 回答。
    - 实现最简单，后台也不会打断人。
    - 但这相当于“模型批准模型”：在 ask 模式下，原本要人确认的写操作和 shell 命令，就绕过了人。
    - 危险命令保护仍然由 suga 执行，不交给模型决定。

## 后续（不在本期）

- 人在 chat 里直接给某个子 agent 发消息（如 `:tasks send <id> ...`）。
- suga 内建的 worktree 隔离：自动建目录、结束时返回补丁、由主 agent 决定是否合入。等主 agent 自己用 shell 开 worktree 的做法用出问题再做。

## 验收要点（进计划时细化）

- **开关与入口**：
  - `agents.worker: false`、`--read-only`、ACP `read_only`、`suga run` 下，`type` 里都没有 worker；
  - 默认开启。
- **并行**：两个后台 worker 同时在不同目录（`cwd` 指向两个 worktree）各自写入，都成功；结果里的改动清单各自正确。
- **冲突兜底**：一个 worker 读过某个文件后，另一个 worker 改了它，前者再写被拒，错误信息明确。
- **审批**（ptye2e 加 trace 检查）：按 Q6 的结论，分别覆盖：
  - chat 前台 worker；
  - chat 后台 worker，且当时主会话空闲；
  - ACP；
  - 危险命令被拦。
- **主→子消息**：`task send` 之后，子 agent 的下一次请求里能看到这条消息，trace 有 `steer_delivered`（来源 `parent`）；子 agent 结束后再发，返回错误。
- **快照**：`:checkpoints` 里有 `worker: <描述>`，`:undo` 能恢复 worker 写过的文件；`:diff` 能看到 worker 的改动。
- **`cwd`**：工作区外、不存在的目录、只读附加目录，都被拒绝。
- **反向验证**：
  - worker 改回非交互审批，审批用例失败；
  - 去掉快照接线，撤销用例失败；
  - 去掉 `send` 的 Steer 调用，消息用例失败。
- **真实模型**：至少跑一轮，主 agent 开两个 worktree、派两个后台 worker 各修一处、中途 `task send` 补充一句，检查 trace 和改动清单。

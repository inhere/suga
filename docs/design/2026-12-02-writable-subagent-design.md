<!-- template_id: design; template_version: 1.2.0 -->
# suga 可写子 agent（worker）设计

> 状态：Draft 0.1 / 待确认 Q1–Q5；issue `suga-z23s`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：依据 suga-z23s 与现状调研，定 worker 类型、同步执行、审批转交主会话、快照归入父回合、默认关闭，列出待确认 Q1–Q5 |

## 背景与目标

现在的子 agent 都是只读的：`agent` 工具的 `explore`、`research` 和 `fork` 三种类型，都只能用读文件或上网的工具（`internal/wiring/subagent.go:78-81` 的白名单，再加上 `BuildTools(env, false)` 去掉所有写工具）。主会话想把“改完某个包的测试”“按清单批量改名”这类自成一体的改动交出去时，只能自己做。所有读、改、试错都留在主会话上下文里，长任务的上下文很快就涨满了。

目标：增加一种可以写文件、执行 shell 的子 agent，让主会话交出一件边界清楚的改动，只拿回结论和改动清单。同时，安全边界不能比主会话自己动手更宽。

不做：
- 后台可写子 agent，以及多个可写子 agent 并行（见 Q2）。
- 子 agent 里再开子 agent（与现有只读子 agent 一致，结构上不注册 `agent` / `task`）。
- 子 agent 使用 MCP、memory、skill 工具（一期不开放，与只读子 agent 一致）。

## 现状要点（调研结论）

- **只读的实现方式**：靠结构上的工具白名单，不是靠模式开关。子 agent 的审批器是父策略的快照，外面包一层非交互审批器：遇到 Ask 直接拒绝，失败即关闭。而且子 agent 这套审批**没有** `guardDangerous`（主会话有）。
- **审批策略按入口不同**：
  - chat：ask 模式下，原生写操作是 Ask；`tools.approval: auto` 时是 Allow。
  - run：Ask 直接拒绝。
  - ACP：Ask 会转成向宿主（gofer、IDE）申请权限。
  - 所以，如果只是把白名单放开，同样一次写操作，在 chat 的 auto 模式下会直接放行，在 ask 模式和 ACP 下会一律被拒。这既不一致，也没用。
- **快照、撤销和 `:diff` 都看不到子 agent 的改动**：子 agent 的工具环境里快照器是 nil（`capabilities.go:455-457`），`:diff` 只收到 `agent_progress`。undo 设计里也写明了“子 agent：只读…没有快照”。
- **FileGuard 按工具集分开**：每个子 agent 有自己的一份。子 agent 和主会话的 `addDirs` 是同一个对象，所以主会话加的 `:rw` 目录对子 agent 同样有效。
- **没有 worktree 隔离**：分身设计里考虑过“C 独立 worktree 中可写”，当时否决了。

## 方案

### D1 新类型 `worker`

- `agent` 工具的 `type` 增加 `worker`，只有同时满足以下条件时才会出现在 enum 里：
  - 开了 `agents.worker`（Q1，默认关闭）；
  - 主会话本身允许写（`AllowWrite`，不是 `--read-only`，也不是 ACP 的 `read_only` 模式）。
- `worker` 的工具集是：只读白名单，加上 `file_write`、`file_edit`、`file_remove`、`shell_exec`。不注册 `agent`、`task`、MCP、memory、skill。
- 工具说明和子 agent 的提示词里要写清楚三点：
  - 只做交给它的这件事；
  - 结束时列出改了哪些文件、跑过什么验证；
  - 拿不准或要扩大范围时停下来说明，不要自行扩大。

### D2 同步执行，一次只能有一个（Q2）

- `worker` 一定在前台同步执行：主会话这一回合等它跑完。`background: true` 和 `type: worker` 不能同时用，同时指定时拒绝并给出提示。
- 同一会话同一时刻最多一个 worker。模型在一步里并行发了两个 worker 调用时，第二个直接返回错误结果，提示“上一个 worker 结束后再发”，不排队等待。
- 理由：
  - 主会话在等，就不会和 worker 同时写同一个文件；
  - 终端这时空着，可以转交审批（D3）；
  - 只要同步，回滚和冲突的问题就不存在（见 D4）。
- 取消：Ctrl-C 会连 worker 一起取消（同步子 agent 本来就和主会话共用同一个 ctx）。

### D3 审批转交主会话的审批链（Q3）

- worker 的审批器不再用“快照 + 非交互拒绝”，而是**直接用主会话当前的审批链**：`NewApproval(guardExternalOrigin(guardDangerous(...)))`，再把来源标成子 agent。
  - chat：Ask 照常在终端上问。提示行带上来源，例如 `[worker: 修复 job 测试] 写入 internal/job/worktree.go`。“总是允许”加进的是**主会话**的会话规则。
  - ACP：Ask 照常向宿主发 `RequestPermission`，标题带上 worker 来源。
  - run：Ask 照常拒绝；Allow 规则和 `--approve`/`--yolo` 档位照常生效。
  - 危险命令保护（`guardDangerous`）和 `ClampAllow`（不能写 `.git`、`.suga`、SUGA_HOME 和规则文件）同样生效。
- 权限上限：worker 能做的，严格不超过主会话自己能做的。这里有两个前提：用的是同一条审批链，可写目录用的是同一个 `addDirs`。
- 被拒绝的调用返回普通错误结果，不计入主会话每回合的拒绝上限。这与分身的 F9 一致：worker 被拒绝几次，不应该把主会话的回合停掉。

### D4 快照、撤销与 `:diff` 归入父回合

- worker 的工具环境接上主会话的快照器，快照**按父会话、父回合记录**：调用 worker 的那个回合，它的检查点里会包含 worker 写过的文件。
  - `:undo` 撤销这一回合时，worker 的改动一并撤销。
  - shell 跑的命令和现在一样，只记在检查点列表里，不做撤销。
- `:diff`：worker 的写工具结果和 `agent_progress` 一样转发给渲染器，`:diff` 能看到 worker 的改动。转发的写工具事件带上来源，渲染时标成 worker。
- FileGuard：worker 用自己的一份。worker 改过的文件，主会话再写会因为“读过之后又被改过”被拒，模型要先重新读一遍。这是期望的行为，不用改。

### D5 报告、trace 与预算

- worker 结束时的结果，除了它自己的报告，还附上运行时统计的**改动清单**：写过哪些文件、各写了几次，以及执行过的 shell 命令数和命令列表（截断）。这份清单不依赖模型自己汇报。
- trace 记录：
  - 子会话 meta 里 `agent_type=worker`；
  - 父会话工具事件的 attrs 增加 `files_changed`、`shell_runs`；
  - 审批事件记在发起调用的子会话里，并带上 `parent_session_id`。
- 预算：前台子 agent 已经计入父会话预算，worker 照此办理。步数、token、超时仍用 `agents.max_steps/max_tokens/timeout`。至于 worker 要不要单独的上限，见 Q4。

### D6 配置

| 键 | 默认 | 说明 |
|---|---|---|
| `agents.worker` | `false` | 开启 `type: worker`。**受保护键**：它会扩大模型可以执行的范围，只能由人在 suga 之外修改 |

## 待确认事项

- **Q1 默认开还是关**：A（推荐）默认关，由 `agents.worker: true` 开启，并列为受保护键，等用过一段时间再考虑改成默认开；B 默认开。
- **Q2 执行方式**：A（推荐）一期只做同步、一次一个，不隔离，直接写主工作区；B 再加后台 worker，每个在独立 git worktree 里写，结束后把补丁交给主会话决定是否合入，冲突和回滚都在 worktree 里处理。B 的成本高很多（非 git 目录、worktree 的创建和清理、补丁应用冲突、构建缓存），建议等 A 用出需求再做。
- **Q3 审批**：A（推荐）转交主会话的审批链，chat 在终端问、ACP 向宿主申请；B 子 agent 只用 Allow 规则，遇到 Ask 一律拒绝（现状的做法，但 chat ask 模式和 ACP 下 worker 基本动不了）。
- **Q4 单独上限**：A（推荐）一期不加，沿用 `agents.*`；B 加 `agents.worker_max_steps` 之类的键。
- **Q5 shell**：A（推荐）worker 可以用 `shell_exec`（跑测试是改动的一部分），审批照主会话的规则；B 一期只给文件写工具，不给 shell。

## 验收要点（进计划时细化）

- 开关与模式：`agents.worker` 关闭、`--read-only`、ACP 的 `read_only` 模式下，`type` 里都没有 `worker`；同时指定 `background: true` 和 worker 时会被拒绝；一步里第二个 worker 被拒绝。
- 审批（ptye2e 加 trace 检查）：
  - chat ask 模式下，worker 的写操作在终端上问，提示带来源，回答 always 后写进主会话的规则；
  - ACP 下会发 RequestPermission；
  - run 下 Ask 被拒，且不会把主会话的回合停掉；
  - 危险命令会被拦下。
- 快照：worker 写了文件后，`:undo` 父回合能恢复原样；`:checkpoints` 里能看到 worker 写过的文件；`:diff` 能看到 worker 的改动。
- 结果里的改动清单与实际写过的文件一致；trace 中 `agent_type=worker`、`files_changed` 正确。
- 反向验证：
  - worker 改回非交互审批时，审批用例失败；
  - 去掉快照器接线时，撤销用例失败。
- 真实模型：至少跑一轮“交给 worker 修一个小 bug 并跑测试”，检查 trace 和改动清单。

<!-- template_id: plan; template_version: 1.3.1 -->
# 可写子 agent（worker）实施计划

> 状态：Draft 0.1
> issue：suga-z23s

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：按已批准设计 0.6 落地 `agent{type: worker}`：可写、可 shell，前台/后台/并行；Ask 由人回答（前台当场问，后台经主 agent `task approve` 强制问人）；`task send`；worker 检查点与撤销；写入账本；ACP 会话级状态；sugasdk 跟随 `AllowWrite`。
- scope freeze：只做设计 0.6 的 D1–D10 与“验证”一节；设计“后续（不在本期）”与非目标不进计划。设计没写到、本计划必须补的实现细节列在“前置检查”的“设计缺口的处理”，均不改变设计语义；改变语义的发现返回计划 Gate。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮；第 2 轮仍有 `CORE_BLOCKING` 时交用户三选一（再评一轮 / scope-reset / 接受风险）。报告与 ledger 放 `docs/review/2026-12-02-writable-subagent-plan/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-02 | Claude | 初稿：5 个波次 12 个任务；按代码补齐设计未定义的签名（`AgentTool.SetWorker`、`tasks.Mailbox`、`tools.WorkerAsker`、`PausableClock`、预开收件箱、进程级写入账本等） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 目标与完成定义

1. worker 能力（D1、D2、D10）：chat、ACP、sugasdk（`AllowWrite`）提供 `type: worker`，`suga run`、`--read-only`、ACP `read_only`、`agents.worker: false` 不提供；工具集为 explore 白名单加四个写/执行工具；`cwd` 按真实路径校验。
2. 审批（D3、D4、D5）：worker 的调用按主会话策略三分（Allow / 规则拒绝 / Ask）；前台 Ask 当场问人并带来源和 diff；后台 Ask 生成审批请求，`task approve` 强制问人，`task deny` 直接拒绝，30 分钟未处理按拒绝；worker 结束后请求作废；ACP 标题保持原工具名，来源在 `_meta.suga.worker`。
3. 状态与撤销（D6、D7、D8、D9）：子会话 meta 记 `write_roots`、`worker_state`；`:checkpoints` 合并列出 `w:<名字>`，`:undo w:<名字>` 可撤销，运行中拒绝；有 worker 运行时拒绝 `:undo` 主回合与 `:rewind`；两种淘汰跳过运行中的子会话；写入账本在启动过 worker 的会话生效；改动清单在任何结束路径写出；等待审批暂停计时；`task send` 对所有后台子 agent 可用，回合前缓冲。
4. 设计“验证”一节全部完成：单测清单、ptye2e W1–W12 进 `make smoke-go`、ACP 不自动允许客户端用例、14 项反向验证（结果写进提交说明）、Windows 主机跑 W1–W12 与 ACP 用例。
5. 文档同步面完成；全量 `-race`、staticcheck、Linux/Windows `make smoke-go` 与 Windows `go test ./...` 通过；真实模型验证完成或在交付说明写明 UNVERIFIED_REAL_ENV；合并到本地 main 并清理。

## 范围、排除项与授权

- 范围（按包，括号为 `b60d992a` 时的行数；标 ⚠ 的接近 1000 行，只加接线，逻辑放新文件）：
  - `pkg/agentcore/tools/native/`：`agent.go`（463）、`task.go`（196）及测试；新 `agent_worker.go`、`task_worker.go`。
  - `pkg/agentcore/tasks/`：`tasks.go`（860 ⚠，只加接线）；新 `deliver.go`、`deliver_test.go`。
  - `pkg/agentcore/tools/`：`asker.go`（61，`Question` 加字段）；新 `worker.go`（跨入口的 worker 提问契约）。
  - `internal/config/`：`agents.go`（118）、`settings_registry.go`（819 ⚠，一行）、`settings_registry_readers.go`（661，`agents` 分支一行）、`settings_protected_test.go`（397）、`agents_test.go`。
  - `internal/personal/`：`subagent.go`（243）、`steer.go`（437）、`undo.go`（547）、`snapshots.go`（601，一个字段）、`snapshot_retention.go`（639）；新 `child_clock.go`、`subagent_worker.go`、`undo_worker.go` 及测试；`store/` 新 `children.go`。`runner.go`（999 ⚠）**不改**。
  - `internal/wiring/`：`subagent.go`（454，按类型分流）、`runtime.go`（978 ⚠，只加接线）、`chat_approver.go`（677，抽出提问半段到新文件）、`origin_guard.go`（244，派活与 `task send` 特判）、`snapshots.go`（150）、`tasks.go`（51）；新 `subagent_worker.go`、`worker_judge.go`、`worker_approval.go`、`chat_approver_ask.go`、`write_ledger.go` 及测试。
  - `internal/chat/`：`ask.go`（326）、`chat_undo.go`（392）、`chat_commands.go`（454）、`chat_rewind.go`（277）；新 `chat_undo_worker.go` 及测试；`chat.go`（962 ⚠）、`chat_input.go`（921 ⚠）不改。
  - `internal/acpserver/`：`server.go`（621，接线）、`policy.go`（580，接线）；新 `session_state.go`、`worker_ask.go` 及测试。
  - `internal/cli/`：`chat.go`、`acp.go`、`run.go`（只确认不传开关）、`data_gc.go`、`undo.go`（运行判定接线）。
  - `pkg/sugasdk/session.go`（545，一行）与新 `worker_test.go`。
  - i18n：`internal/i18n/catalog/{en,zh}/` 的 `host.ini`、`status.ini`、`cmd.ini`、`model.ini`（新增键，`TestCatalogParity` 守住）。
  - `test/ptye2e/`：新 `chat_worker_test.go`、`fakellm_worker_test.go`；`fakellm_test.go`（862，`switch` 一行分派）。
  - 文档：`README.md`、`README.zh-CN.md`、`skills/suga-guide/references/{config,tools,chat,gofer}.md`、`docs/usage/gofer-personal-agent.md`、`CHANGELOG.md`「未发布」。
- 排除：
  - 设计非目标与“后续”：run 里的 worker、自动 worktree 隔离、子 agent 再开子 agent、worker 单独上限、人在 chat 直接给子 agent 发消息、`:rewind` 回退 worker 改动、shell 写入进账本。
  - CLI `suga undo` 不支持 `w:<名字>`（设计只要求 chat 的 `:undo`）；只读子 agent 除 `task send` 外行为不变；存储 schema 不改。
  - 发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求将逐项覆盖：
  - 主机建 worktree：集成 `.worktrees/worker`（分支 `feat/worker`），每个任务 `.worktrees/worker-t<N>`（分支 `feat/worker-t<N>`，从当时的 `feat/worker` 切出）；本地提交；任务分支合入 `feat/worker`；`feat/worker` 合入本地 main；删除 worktree 与分支。
  - 子 agent（sonnet）调用模型 provider；
  - 主机 job：gofer workflow `suga-verify`、Windows `go test ./...` 与 `make smoke-go`；
  - 真实模型验证一轮（联网，产生费用）；
  - 关 issue suga-z23s 与 tracker 提交。
- `host_or_non_offline_action=REQUIRED`。下列动作都不推送、不发布：主机 worktree/合并/清理（gofer exec job）；子 agent 与真实模型调用 provider（联网，产生费用）；Windows 测试与 smoke（主机 job）。

## 输入与批准证据

- 设计：`docs/design/2026-12-02-writable-subagent-design.md` Draft 0.6（内容提交 `2d481540`，批准记录 `b60d992a`）。
- 批准原话（2026-12-02）：“批准设计 0.6”。批准请求披露了第 2 轮两轴 PASS；0.5（审批转交）与 0.6（sugasdk 跟随 `AllowWrite`）未复核；待确认 ②–⑧ 七处细化，用户一并批准。
- 设计评审：`docs/review/2026-12-02-writable-subagent/`，两轴两轮，ledger PASS（`cdebce29`）。第 2 轮 spec 的 SR2-1～SR2-15 已在 0.5 设计改写中处理，本计划的任务验收把其中仍落在实现上的点（SR2-8 原子性、SR2-9 根目录与运行判定、SR2-10 时钟、SR2-11 交接锁、SR2-12 拒绝信号、SR2-15 在途请求）各落一项测试。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | worker 的构建 | `subAgents.assemble`（`wiring/subagent.go:170-264`）、`toolRegistry`（:327-345） | 部分 | `assemble` 按类型分流到新 `assembleWorker`，复用 provider、store、Runner 配置段 | OWNER_EXTENSION | 现有只读白名单 `BuildTools(env,false)`、快照器为 nil、审批是快照+非交互 | 一条构建路径，worker 只换工具集、审批包装与 env |
| CAP-02 | 后台任务的消息与审批通道 | `tasks.Spec`、`Reporter`（`tasks.go:90-138`）、`Manager.Get/List` | 否 | `Reporter` 只出不进、只在 `Run` 内可得；改 `Reporter` 做不到“登记即可投递” | MINIMAL_NEW_MODULE | 任务没有入站通道；`Notify` 同任务新通知替换旧通知（`tasks.go:513-527`）；登记到回合开始之间的消息无处可放（SR2-11） | 与任务同生命周期，任务结束时 `Mailbox.Close` |
| CAP-03 | 主→子消息 | `Runner.Steer`、`steerInbox`（`steer.go:96-240`）、`RunResult.ReturnedSteers` | 是 | 加预开收件箱（`preOpenSteerInbox`），`RunChild` 返回 `Returned` | OWNER_EXTENSION | 回合前 `Steer` 返回 false（N7），`RunChild` 丢弃退回消息（`subagent.go:106`） | 不改主会话 N7 语义：只有 `RunChild` 预开 |
| CAP-04 | 主会话策略判定 | `approvalPolicy.Decide`（`approval_policy.go:195`）、`targetFor`（:144）、`chatApprover.Decide`（`chat_approver.go:128-278`） | 部分 | 新 `chatApprover.classifyWorker` 在 `a.mu` 内只判定；提问半段抽到 `askAndApply` 供 Decide 与强制 Ask 共用 | OWNER_EXTENSION | 现有判定与提问写在一个函数里，无法“只判定”或“跳过规则强制问” | 抽取是移动不是重写，Decide 行为不变 |
| CAP-05 | 危险命令判定 | `dangerChecker`、`hardDangerChecker`（`danger_guard.go:15-24`） | 是 | worker 判定直接调接口，不经 `dangerGuard` | THIN_ADAPTER | none | 无 |
| CAP-06 | 外部来源会话链 | `ExternalOrigin.Find/FindIgnoringURLs`（`tools/origin.go:135-147`） | 是 | wiring 里对会话链逐个 `Find` | THIN_ADAPTER | 只按单个会话 id 查 | 不改 `pkg` 的 `ExternalOrigin` |
| CAP-07 | 提问带来源与 diff | `tools.Question`（`asker.go:14-22`）、`diffview.Call`（`runner_events.go:56`）、`Renderer.ApprovalDiff`（`chat/diff.go:142`） | 部分 | `Question` 加 `Source/Workspace/Args`，chat 有来源时按参数算 diff | OWNER_EXTENSION | `ApprovalDiff` 按工具名取渲染器状态（F17） | 无 |
| CAP-08 | ACP 会话级状态 | `sessionState.always`（`server.go:85-97`）、`permissionHook`（`policy.go:121-311`） | 部分 | 新 `session_state.go` 持外部来源实例与最近一次 `Policy/Lookup`，`permissionHook` 实现 `tools.WorkerAsker` | OWNER_EXTENSION | hook 与外部来源每个 prompt 一份（F16） | 会话关闭时随 `sessionState` 释放 |
| CAP-09 | 快照与撤销 | `SessionSnapshots`、`UndoCore`、`snapshotRootStatus`（`undo.go:258-300`）、`collectEligibleCheckpoints`（`snapshot_retention.go:589`） | 部分 | worker 用现有快照器（作用域取 ctx，`snapshots.go:349`）；撤销与淘汰加 worker 判定 | OWNER_EXTENSION | 子会话 meta 无附加目录；淘汰无“运行中”概念（SR2-9） | 无新存储格式 |
| CAP-10 | 可暂停计时 | `Config.Now`（`runner.go:134-139`）、`limitHook.past`（`subagent.go:206-217`） | 部分 | 新 `PausableClock`，`Config.Now` 注入其 `Now`，`RunChild` 硬截止改由它驱动 | OWNER_EXTENSION | 硬截止是 `context.WithTimeout`（`subagent.go:101-105`） | 只在 `ChildRequest.Clock` 非 nil 时启用 |
| CAP-11 | 运行中判定 | `store.SessionRunning`（`runner.go:907`）、`rewindPreconditions`（`rewind_target.go:200-206`） | 部分 | 进程内 worker 登记表 + 子会话 meta `worker_state` | OWNER_EXTENSION | `SessionRunning` 只覆盖回合内，崩溃后残留；`:undo` 无任务检查 | 见“设计缺口的处理”G4 |
| CAP-12 | 端到端假模型 | `fakellm_agent_test.go` 的 `isSubAgent`/`subAgentPlan` | 部分 | 新 `worker` 模式，按系统提示区分主会话与 worker | OWNER_EXTENSION | 现有子 agent 脚本只读 | 测试代码 |
| CAP-13 | 跨入口的 worker 提问与判定契约 | `tools.Asker`、`tools.Approver`、`TurnGate`（`server.go:74-79`） | 否 | `Asker` 只有文字问答，不带调用与来源；`Approver` 不能“只判定” | MINIMAL_NEW_MODULE | wiring 与 acpserver 互不导入（非测试代码），chat 与 ACP 需实现同一契约 | 只含类型与接口，wiring 消费，chat/acpserver/sugasdk 实现 |
| CAP-14 | 跨 worker 的写入保护 | FileGuard（`file_guard.go:12-26`、`:113-131`） | 否 | 改 FileGuard 会改变未用 worker 的会话（违反 ⑥），且它按工具集、size+mtime、非原子、可关 | MINIMAL_NEW_MODULE | 跨 worker 静默覆盖（SR2-8） | 进程级单例，按主会话 id 分区，未激活时透传 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NM-01 | CAP-02 | `pkg/agentcore/tasks/deliver.go`（`Mailbox`） | `Reporter`、`Info.Labels`、`Notify` | 无入站通道 | `Reporter` 只在 `Run` 内可得，做不到登记即可投递 | 登记到回合开始之间的消息无处可放（SR2-11） | `tasks.Manager` 持有，任务结束 `Close` | 与 `tasks.go` 同包的新文件，不另起包 |
| NM-02 | CAP-13 | `pkg/agentcore/tools/worker.go`（`WorkerAsker`、`WorkerPolicy`、`WorkerQuestion`） | `tools.Asker`、`tools.Approver`、`TurnGate` | `Asker` 不带调用与来源；`Approver` 不能只判定 | 在 `Asker`/`Approver` 上加方法会迫使所有现有实现改签名 | chat 与 ACP 要实现同一契约，两包互不导入 | wiring 消费，chat/acpserver/sugasdk 实现 | 契约文件，不含逻辑 |
| NM-03 | CAP-14 | `internal/wiring/write_ledger.go` | FileGuard | FileGuard 语义不同且可关 | 改 FileGuard 会影响未用 worker 的会话 | 跨 worker 静默覆盖（SR2-8） | 进程级单例，按主会话 id 分区 | wiring 内一个文件 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 单独的 worker 包 | CAP-01 | 删掉后只是 wiring 里的几个文件；worker 与只读子 agent 共用构建、模型选择与 Runner 配置，拆包只多接口 |
| 新的 worker 专用审批器层级 | CAP-04 | 设计要求按主会话审批链判定；另起一套会出现两份规则来源 |

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：Git root `inhere-tools/suga`，branch `main`，HEAD `b60d992a`（未推送）；`git status --short` 为空。实施开始时重新记录。
- expected symbols（每个任务开工前 `grep` 确认，缺失即停）：
  - native：`AgentTool`、`NewAgentTool`、`SetTasks`、`SetModels`、`AgentRequest`、`startAgentTask`、`agentResult`、`TaskTool`、`NewTaskTool`、`BuildTools`；
  - tasks：`Spec`、`Reporter`、`reporter`、`Manager.Start/Kill/markSeen/finish/List`、`Info.Labels`、`Describe`；
  - tools：`Question`、`Asker`、`Denied`、`ErrDenied`、`ErrCannotAsk`、`ReportApproval`、`AskedAndDenied`、`ExternalOrigin.Find/FindIgnoringURLs/Record`；
  - personal：`RunChild`、`ChildRequest`、`ChildResult`、`Config.Now`、`Runner.Steer`、`openSteerInbox`、`steerInbox.returned`、`RunResult.ReturnedSteers`、`LatestTypedRequest`、`UndoCore`、`snapshotRootStatus`、`collectSessionCheckpoints`、`collectEligibleCheckpoints`、`rewindPreconditions`、`DenialLimit`；
  - wiring：`subAgents`、`subAgentTools`、`assemble`、`childPolicy`、`subAgentPrompt`、`subAgentEnvironment`、`chatApprover.Decide/scopeFor/questionFor/askOutsideDir`、`approvalPolicy.targetFor/Decide`、`guardExternalOrigin`、`originGuard.Decide`、`originObserver`、`configuredSnapshotter`、`nativeEnvWithSnapshot`、`Options`；
  - acpserver：`sessionState`、`permissionHook.Decide/decide`、`TurnGate`、`callTitle`、`toolLocations`、`toolDiff`；
  - chat：`chatAsker.Ask`、`Renderer.ApprovalDiff`、`parseUndoCommand`、`runUndo`、`runCheckpoints`、`BuildChatTasks`、`runRewind`。
- 执行模型（本计划假定）：
  - 实施由 sonnet 子 agent 完成，每个任务一个 worktree（主机建），同一波次内的任务并行；我（协调会话）审查 diff、在主机合入 `feat/worker`、开下一波，并做最终全量验证、Windows 主机运行、真实模型验证、合并与清理。
  - worktree 一律经主机 gofer exec job：`git -C inhere-tools/suga worktree add .worktrees/worker-t<N> -b feat/worker-t<N> feat/worker`，保留完整输出，再 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。
  - 合并：主机 job 直接跑 `git -C inhere-tools/suga/.worktrees/worker merge --no-ff -F <主机绝对路径> feat/worker-t<N>`，带完整输出，之后 `merge-base --is-ancestor` 为 0 才删任务 worktree（`worktree remove --force` 单个删除）。
  - 测试 `TMPDIR=/tmp/sgotmp/worker-t<N>`；git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/worker-t<N> GIT_WORK_TREE=.`，不 export，不和测试放在同一条命令里。
  - 每个任务本地一个提交（大任务可分 2 个，均在任务内说明）；推送、发版需用户另行授权。
- 进度：先建 gofer plan，再建 T1–T12 todo（`--cwd inhere-tools/suga`，依赖按“波次与依赖”）：

  ```text
  gofer plan create --title "suga 可写子 agent worker" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-12-02-writable-subagent-plan.md；issue suga-z23s"
  ```

- 任务书约束（每个任务书都写明）：
  - 只改本任务列出的文件；不删注释、不压缩或重排无关代码，`git diff --stat` 删除行要能逐行解释；关键逻辑加注释。
  - 不用 `web_fetch`；go.mod/go.sum 允许改，但预期不改；不新增第三方依赖。
  - 分层：`pkg/agentcore` 不依赖 `internal/*`（`layering_test.go` 守住）；新契约放 `pkg/agentcore/tools`、`tasks`、`native`，接线放 `internal/wiring`（G021–G024 与 idevstd 规范）。
  - 单文件不超过 1000 行；标 ⚠ 的文件只加接线；`runner.go`（999）不改；新增逻辑放新文件，新文件同样受限。
  - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里。
  - 不在 export 了 `GIT_DIR`/`GIT_WORK_TREE` 的 shell 里跑测试。
  - 只暂存本任务文件，提交前核对 `git diff --cached --name-only`；禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 首个提交不晚于开始后 20 分钟；命令用 `--sync`，不起空等的后台任务。
  - 既有测试只允许为新签名做机械修改，以及任务里列明的语义适配；逐个写进提交说明。在既有表格驱动测试里新增用例不受此限。
- 反向验证写法：临时改动必须能编译；输出里有对应断言失败，且没有 `[build failed]`；恢复后把命令与失败行写进提交说明。
- 设计缺口的处理（实现层面，不改设计语义）：
  - G1 设计写 `AgentOptions.Worker`，代码没有该类型：沿用 `SetTasks/SetModels` 的写法，定义 `AgentTool.SetWorker(on bool)`（T1）。
  - G2 设计没写 worker 的系统提示与环境段：现有 `subAgentPrompt` 写着“read-only”，worker 用新 `workerPrompt()`（含标记串 `suga worker sub-agent`，假模型据此识别）与 `workerEnvironment(cwd, writeRoots)`（T5）。
  - G3 设计“子会话 meta 记录 `cwd`、`status`”：子会话 `Cwd` 已由 Runner 的 `Workspace` 写入（`runner_sessions.go:152`），worker 的 Runner 以 `cwd` 为 Workspace，无需重复；`status` 与 `store.Session.Status`（回合内 `running`）同名，改用 meta 键 `worker_state`（`running`/`ended`）（T3）。
  - G4 运行判定的权威来源：进程内登记表 `personal.WorkerRunning(childID)`（`RunChild` 进出维护）；meta `worker_state` 供跨进程（`suga data gc`）与显示。进程崩溃后残留的 `running` 只会让该子会话的快照不被淘汰，列为已知残余（T3、T4）。
  - G5 回合前缓冲的落点：`runner.go` 不能加字段；改为 `RunChild` 建会话后 `preOpenSteerInbox`，`openSteerInbox` 在同一把 `steerMu` 内继承预开收件箱的待送消息；会话建立前的消息由 `tasks.Mailbox` 缓冲，`Bind` 在 `Mailbox.mu` 内移交（T1、T3、T7）。
  - G6 同一 worker 并发多个审批请求时，`Notify` 会替换未取走的旧通知：通知文字每次列出该任务全部未处理请求（T7）。
  - G7 kill 时“不唤醒的简短通知”：`Notify` 会触发 `OnNotice` 唤醒 chat，`Kill` 的 `markSeen` 会丢掉通知；`tasks` 加 `QuietNotify`（不调 `OnNotice`、不被 `markSeen` 丢弃）（T1、T7）。
  - G8 ACP 每个 prompt 一个运行时，账本若挂在运行时上会跨 prompt 丢失：写入账本为进程级单例，按主会话 id 分区（T8）。
  - G9 worker 的外部来源命中不调用裁决模型（裁决模型属于派活 prompt 的运行时，ACP 下随 prompt 关闭）：命中一律 Ask，与 D3.1“外部来源命中算 Ask”一致（T5）。
  - G10 `:rewind` 在有后台任务运行时已被拒绝（`rewind_target.go:200-206`），D6 的 `:rewind` 拒绝对后台 worker 已成立；只需补 `:undo` 主回合的拒绝与 `:rewind` 后的 worker 检查点提示（T6）。
  - G11 store 没有按父会话列子会话的函数：新增 `(*Store).ListChildSessions`（T4）。
- fail-closed：
  - `go build ./...`、focused 测试或反向验证不符合预期时停止并记录；遇到他人改动时停止；⚠ 文件需要超过“接线”量的改动时停止并报告。
  - 实施中发现新路径或新符号，按计划合同的四类分类；语义变化返回计划 Gate。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心）∥ T2 ∥ T3（核心）∥ T4 | pkg 契约；配置键；personal 运行侧；personal 撤销与淘汰。四者文件不相交 |
| W2 | T5（核心）∥ T6 | wiring worker 构建与判定（含前台 Ask、入口开关、sugasdk）；chat 检查点/撤销/`:tasks` |
| W3 | T7（核心）∥ T8 ∥ T9 | 后台审批转交与 `task send`；写入账本；ACP 会话级状态 |
| W4 | T10 ∥ T11 | ptye2e W1–W12 与假模型；文档同步面 |
| W5 | T12 | 全量、Windows、真实模型、合并与清理（我执行） |

- 依赖：T5 依赖 T1、T2、T3；T6 依赖 T1、T4；T7 依赖 T5；T8 依赖 T5；T9 依赖 T1、T5；T10 依赖 T6–T9；T11 依赖 T6–T9（文案以实现为准）。
- 同波次的接触面：W3 三个任务都可能碰 `internal/wiring/subagent_worker.go`，约定：T7 只改 `worker_approval.go` 与 `subagent_worker.go` 里 `workerAsk` 的后台分支，T8 只在 `assembleWorker` 的注册表包装处加一行，T9 不改 wiring（只消费 T5 定义的 `Options` 字段）。合并冲突由我处理。

## 任务

### T1 pkg 契约：worker 类型、`task` 新动作、任务通道、提问字段

- 文件: `pkg/agentcore/tools/native/agent.go`、新 `agent_worker.go`、`task.go`、新 `task_worker.go`、对应测试（`agent_test.go` 367 行，新用例放新 `agent_worker_test.go`、`task_worker_test.go`）；`pkg/agentcore/tasks/tasks.go`（⚠ 接线）、新 `deliver.go`、`deliver_test.go`；`pkg/agentcore/tools/asker.go`、新 `worker.go`。
- 动作:
  1. native（`agent_worker.go` 放逻辑，`agent.go` 只加分支）：

     ```go
     const AgentWorker = "worker" // writes files and runs shell (design D1)
     // SetWorker offers type worker (the host decides D1's conditions).
     func (t *AgentTool) SetWorker(on bool)
     // AgentRequest gains:
     //   Cwd     string          // worker only: its workspace root, validated by the host (D10)
     //   Mailbox *tasks.Mailbox  // background only: the task's message/approval channel (D4, D9)
     ```

     - `Schema`：`worker` 开时 enum 加 `worker`，加 `cwd` 参数（说明“worker only”）；`Description` 加 D2 五条提示（独立段落，worker 关时不出现）。`ToolMeta` 不变（仍 `ReadOnly: true`）。
     - `Execute`：类型校验加 `worker`；非 worker 带 `cwd` 返回错误；`worker` 未开时返回 “type worker is not available”。
     - `startAgentTask`：worker 与其他后台子 agent 都建 `tasks.NewMailbox()`，放进 `Spec.Mailbox` 和 `req.Mailbox`；worker 加 `r.Label("agent_type", "worker")`；`r.Killed()` 分支改为写出 `rep.Changes`（见下）并调用 `QuietNotify`。
     - `AgentReport` 加 `Changes string`（改动清单文本，worker 才有）与 `Returned []string`（未送达的主→子消息）；`agentResult`、`agentNotice` 在非空时附上。
  2. tasks（`deliver.go`）：

     ```go
     type DeliverState string
     const (
         DeliverQueuedNotStarted DeliverState = "queued_not_started" // 已排队（尚未开始）
         DeliverQueued           DeliverState = "queued"             // 已排队，下一步送达
     )
     var (
         ErrNotDeliverable = errors.New("task does not take messages")
         ErrTaskEnded      = errors.New("task has ended")
         ErrTaskClosing    = errors.New("task is finishing")
         ErrQueueFull      = errors.New("message queue is full")
         ErrRequestUnknown = errors.New("no such approval request")
     )
     type Mailbox struct { /* mu; deliver func; buf []string; ended bool; reqs map[string]*approvalSlot; seq int */ }
     func NewMailbox() *Mailbox
     // Deliver queues text: buffered until Bind, then handed to the bound func.
     func (b *Mailbox) Deliver(text string) (DeliverState, error)
     // Bind sets the receiver and hands it the buffer, all under b.mu (SR2-11).
     func (b *Mailbox) Bind(fn func(text string) (DeliverState, error))
     // Close ends the mailbox: pending requests are answered AnswerEnded, later
     // Deliver/Answer return ErrTaskEnded; it returns the never-bound buffer.
     func (b *Mailbox) Close() []string
     type ApprovalRequest struct {
         ID, Tool, Summary string // Summary: path or command, already redacted and cut
         Payload           any    // the host's own request (call, abs paths, diff, reason)
         Created           time.Time
     }
     type ApprovalAnswer struct {
         Outcome string // AnswerAllow, AnswerDeny, AnswerTimeout, AnswerEnded
         By      string // "user", "main_agent", "timeout", "ended"
         Reason  string
     }
     func (b *Mailbox) Request(req ApprovalRequest) (id string, answer <-chan ApprovalAnswer)
     // Take marks a request as being asked (a second approve gets ErrRequestUnknown);
     // answer delivers once and reports false when the mailbox already closed.
     func (b *Mailbox) Take(id string) (ApprovalRequest, func(ApprovalAnswer) bool, error)
     func (b *Mailbox) Pending() []ApprovalRequest
     func (m *Manager) Mailbox(sessionID, id string) (*Mailbox, error) // ErrUnknownTask, ErrNotDeliverable
     // QuietNotify (on the function task's reporter) queues a notice that does not
     // wake the host (no OnNotice) and survives markSeen (kill path, D8).
     ```

     - `tasks.go` 接线：`Spec.Mailbox *Mailbox`；`task` 持有它；`finish` 调 `Close`；`snapshot` 把 `len(Pending())` 写进新字段 `Info.Approvals int`；`Describe` 在 `Approvals > 0` 时加 `awaiting approval (N)`；`pending` 加 `quiet bool`，`markSeen` 不丢 quiet 通知。
  3. native `task.go` + `task_worker.go`：enum 加 `send`、`approve`、`deny`；参数加 `message`、`request`、`reason`。

     ```go
     // TaskApprovals answers a worker's approval request (the host implements it;
     // nil makes approve/deny report that no request exists).
     type TaskApprovals interface {
         Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
         Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
     }
     func (t *TaskTool) SetApprovals(a TaskApprovals)
     ```

     `send`：`m.Mailbox(sid,id)` → `Deliver`，按 D9 的三种返回写结果文字；`approve`/`deny` 交给 `TaskApprovals`。描述补三个动作（只作用于本会话任务）。
  4. tools：`Question` 加 `Source string`（`worker: <描述>`，空为主回合）、`Workspace string`、`Args map[string]any`（宿主据此自算 diff）。新 `worker.go`：

     ```go
     type WorkerSource struct{ TaskID, RequestID, Description, ChildSession string }
     type WorkerVerdict int // WorkerAllow, WorkerRuleDeny, WorkerAsk
     // WorkerQuestion is one worker call put to the person (D3.4 foreground, D4.2 approve).
     type WorkerQuestion struct {
         Call     api.ToolCall
         Tool     api.Tool
         Paths    []string // absolute, resolved against the worker's cwd (D3.3)
         Cwd      string
         Reason   string   // "ask", "danger", "origin"
         Detail   string   // danger reason or origin snippet, redacted
         Forced   bool     // task approve: ask even when rules or auto would allow
         Source   WorkerSource
     }
     type WorkerReply string // WorkerReplyAllow, WorkerReplyAlways, WorkerReplyDeny
     type WorkerAsker interface {
         AskWorker(ctx context.Context, q WorkerQuestion) (WorkerReply, error)
     }
     // WorkerPolicy classifies a worker call against the main session's policy
     // without asking (ACP implements it per session, D5).
     type WorkerPolicy interface {
         DecideWorker(ctx context.Context, call api.ToolCall, tool api.Tool, cwd string) (WorkerVerdict, string)
     }
     ```

- 验证（运行目录：worktree 根，前缀 `TMPDIR=/tmp/sgotmp/worker-t1`）:
  - `go test -race ./pkg/agentcore/tools/native/ -run 'TestAgentWorker|TestTaskWorker|TestAgent|TestTask'`；新用例：`TestAgentWorkerSchema`（开/关时 enum 与 `cwd`、描述段落）、`TestAgentWorkerArgs`（非 worker 带 cwd 报错、未开时报错）、`TestTaskWorkerSend`（未绑定/已绑定/已结束/队满/非可投递）、`TestTaskWorkerApproveDeny`（nil 实现、转交参数）。
  - `go test -race ./pkg/agentcore/tasks/ -run 'TestMailbox|TestQuietNotify|TestDescribeApprovals'`：缓冲后 Bind 顺序不丢；Bind 与并发 Deliver 交错（`-race`，100 轮）不丢不重；Close 后请求得 `AnswerEnded`、Take 两次第二次报错；Kill 后 quiet 通知仍在 `TakeNotices` 里且 `OnNotice` 未被调用。
  - 反向验证：`Bind` 不在锁内移交（交错测试失败）；`markSeen` 丢弃 quiet 通知（`TestQuietNotify` 失败）。
  - 波次末：`go test -race ./pkg/...`、`go vet ./pkg/...`。
- 完成标准: 测试与反向验证符合预期；`tasks.go` 增量只是接线（≤30 行）且不超过 1000 行；`layering_test.go` 通过。
- 依赖: 无。

### T2 配置键 `agents.worker`

- 文件: `internal/config/agents.go`、`agents_test.go`、`settings_registry.go`（⚠ 一行）、`settings_registry_readers.go`（`agents` 读取器分支）、`settings_registry_desc.go`、`settings_protected_test.go`；`internal/cli/config_*_test.go`（真实分发用例，新文件 `config_worker_test.go`）。
- 动作: `AgentSettings` 加 `Worker bool`，`DefaultAgentSettings.Worker = true`；`ReadAgentSettings` 读 `agents.worker`（非 bool 报错，写法同 `agents.enabled`）；注册 `{Pattern: "agents.worker", Type: ConfigTypeBool, Writable: true, Reader: "agents", Protected: true}`；读取器与说明各加分支；受保护分类表加一行。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t2`）:
  - `go test -race ./internal/config/ -run 'AgentSettings|Protected|Registry'`：默认 true、`false` 生效、非法值报错、受保护。
  - `go test -race ./internal/cli/ -run TestConfigSetAgentsWorker -v`（输出不得含 `no tests to run`）：经 `app.Run` 分发 `config set agents.worker false` 在会话外成功。
  - 反向验证：去掉 `Protected`（受保护测试失败）。
- 完成标准: 测试与反向验证符合预期。
- 依赖: 无。

### T3 personal 运行侧：子会话 meta、退回消息、预开收件箱、可暂停时钟

- 文件: `internal/personal/subagent.go`、`steer.go`、新 `child_clock.go`、新 `subagent_worker.go`，测试新 `subagent_worker_test.go`、`child_clock_test.go`（`steer_test.go` 803 行，不往里加）。`runner.go` 不改。
- 动作:
  1. `child_clock.go`：

     ```go
     // PausableClock is a worker's run clock: time spent waiting for approval does
     // not count against agents.timeout (design D4.5, D8, SR2-10).
     type PausableClock struct{ /* mu, base func() time.Time, paused time.Duration, since time.Time, depth int, wake chan */ }
     func NewPausableClock(base func() time.Time) *PausableClock
     func (c *PausableClock) Now() time.Time        // base minus paused time; frozen while paused
     func (c *PausableClock) Pause() (resume func()) // nestable (parallel asks); resume is idempotent
     // Deadline cancels the returned ctx once Now() passes start+d.
     func (c *PausableClock) Deadline(parent context.Context, d time.Duration) (context.Context, context.CancelFunc)
     ```

  2. `ChildRequest` 加 `Clock *PausableClock`、`WriteRoots []string`、`OnSession func(sessionID string)`；`ChildResult` 加 `Returned []Steer`。`RunChild`：
     - `Type == "worker"` 时 meta 加 `write_roots`、`worker_state=running`（G3），并 `registerWorker(sess.ID, req.ParentSession)`；`defer` 里不论结束路径都写 `worker_state=ended`（`context.WithoutCancel`）并注销。
     - 建会话后 `child.preOpenSteerInbox(sess.ID)`，再调 `req.OnSession(sess.ID)`（wiring 在这里 `Mailbox.Bind`）。
     - `req.Clock != nil` 时硬截止改用 `req.Clock.Deadline(runCtx, req.Timeout+childHardGrace)`，否则保持 `context.WithTimeout`。
     - `out.Returned = res.ReturnedSteers`（`subagent.go:106` 之后）。
  3. `steer.go`：`steerInbox` 加 `preStart bool`；`func (r *Runner) preOpenSteerInbox(sessionID string)`；`openSteerInbox` 在 `steerMu` 内若旧收件箱 `preStart` 则把它的 `pending` 并入新收件箱；`Runner.Steer` 对 `preStart` 收件箱照常 `push`（主会话从不预开，N7 不变）。新增 `func (r *Runner) SteerState(sessionID string) (preStart, open bool)` 供 wiring 区分两种“已排队”。
  4. `subagent_worker.go`：进程内登记表 `func WorkerRunning(childID string) bool`、`func RunningWorkers(parentID string) []string`；meta 键常量 `MetaWriteRoots = "write_roots"`、`MetaWorkerState = "worker_state"`。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t3`）:
  - `go test -race ./internal/personal/ -run 'TestRunChild|TestPausableClock|TestPreOpenSteer|TestSteer|TestWorkerRegistry'`；新用例：`TestRunChildReturnedSteers`（回合结束未送达的消息进 `Returned`）、`TestPreOpenSteerInbox`（回合前 Steer 被接受并在第一次请求送达；主会话无回合时仍返回 false）、`TestPausableClock`（暂停期间 `Now` 不走、嵌套暂停、`Deadline` 在暂停时不触发、恢复后按剩余时间触发）、`TestRunChildWorkerMeta`（`write_roots`、`worker_state` running→ended，出错与取消路径也 ended）、`TestRunChildClockDeadline`（假时钟驱动硬截止）。
  - 反向验证：`openSteerInbox` 不继承预开消息（`TestPreOpenSteerInbox` 失败）；`defer` 不写 ended（取消路径用例失败）。
  - 波次末：`go test -race ./internal/personal/`。
- 完成标准: 测试与反向验证符合预期；既有 `RunChild`、steer 测试不改即过。
- 依赖: 无。

### T4 personal 撤销与淘汰：worker 检查点、`write_roots`、运行中判定

- 文件: `internal/personal/undo.go`（`snapshotRootStatus` 接线）、新 `undo_worker.go`、`snapshots.go`（一个字段）、`snapshot_retention.go`、新 `store/children.go`；测试新 `undo_worker_test.go`、`snapshot_retention_worker_test.go`、`store/children_test.go`；`internal/wiring/snapshots.go`（`ensureStore` 里设运行判定）、`internal/cli/data_gc.go`、`internal/cli/undo.go`（设运行判定，一行）。
- 动作:
  1. `store/children.go`：`func (s *Store) ListChildSessions(ctx context.Context, parentID string) ([]Session, error)`（`json_extract(meta_json,'$.parent_session_id') = ?`，写法同 `events.go:45`）。
  2. `undo_worker.go`：

     ```go
     // WorkerCheckpoint is one turn of a worker child session (design D6).
     type WorkerCheckpoint struct {
         Label   string // "w:<child short name>" or "w:<name>.<turn seq>" when it has several
         ChildID string
         Running bool
         Checkpoint
     }
     var ErrWorkerRunning = errors.New("worker is still running")
     func (u *UndoCore) WorkerCheckpoints(ctx context.Context, parentID string) ([]WorkerCheckpoint, error)
     func (u *UndoCore) UndoWorker(ctx context.Context, parentID, label string, force bool) (UndoResult, error)
     // workerRootTrusted: root is in the child's write_roots and, now, inside the
     // parent's cwd or one of its writable added directories (SR2-9).
     func workerRootTrusted(parent store.Session, child store.Session, root string) bool
     ```

     - `WorkerCheckpoints` 只取 `agent_type=worker` 的子会话，`Running` 取 `WorkerRunning(id) || meta worker_state=running`（G4）。
     - `UndoWorker` 运行中返回 `ErrWorkerRunning`；其余沿用 `Undo` 的冲突检查与 force；子会话按自己的 gate（`withSession` 以子会话 id）。
     - `annotateRoots`：子会话为 worker 时，`snapshotRootStatus` 不信任的根再经 `workerRootTrusted`（读父会话）判定。
  3. 淘汰：`SessionSnapshots` 加字段 `running func(sessionID string) bool`；`snapshot_retention.go` 加 `func (s *SessionSnapshots) SetRunningCheck(fn func(string) bool)`；`cleanupSessionLocked` 与 `collectEligibleCheckpoints` 跳过 `running(sessionID)` 为真的会话。wiring 设为 `personal.WorkerRunning`；`data_gc.go`、`cli/undo.go` 设为“读 meta `worker_state=running`”。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t4`）:
  - `go test -race ./internal/personal/... -run 'TestWorkerCheckpoints|TestUndoWorker|TestWorkerRootTrusted|TestRetentionSkipsRunning|TestListChildSessions'`；用例：编号稳定（淘汰一个后其余编号不变）；运行中拒绝；`:rw` 附加目录写入可撤销、附加目录被移除后不可撤销；两种淘汰都跳过运行中子会话；只列 worker 类型。
  - `go test -race ./internal/wiring/ -run TestPolicySnapshotter`、`go test -race ./internal/cli/ -run 'TestDataGC|TestUndo'` 不改即过。
  - 反向验证：去掉 `workerRootTrusted`（附加目录用例失败，对应设计 W7 的单测侧）；`collectEligibleCheckpoints` 不查运行判定（全局配额用例失败）。
  - 波次末：`go test -race ./internal/personal/... ./internal/cli/`。
- 完成标准: 测试与反向验证符合预期；`undo.go`、`snapshots.go`、`snapshot_retention.go` 的增量只是接线。
- 依赖: 无（`WorkerRunning` 由 T3 提供；两者同波次，T4 先以包内桩 `var workerRunning = func(string) bool { return false }` 编译，合并时我替换为 T3 的实现，并在合并提交里说明）。

### T5 wiring：worker 构建、判定、前台 Ask、入口开关、sugasdk

- 文件: 新 `internal/wiring/subagent_worker.go`、`worker_judge.go`、`chat_approver_ask.go` 及测试 `subagent_worker_test.go`、`worker_judge_test.go`；`subagent.go`（`assemble` 分流、`toolRegistry` 接受 worker、注释补适用范围）、`chat_approver.go`（提问半段移到 `chat_approver_ask.go`）、`origin_guard.go`（派活特判）、`runtime.go`（⚠ 接线）、`manifest.go`（清单里的 agent 工具也 `SetWorker`，一行）；`internal/chat/ask.go`（有 `Source` 时按参数算 diff、前缀 `[worker: …]`）；`internal/cli/chat.go`（`Worker: true`）、`internal/cli/acp.go`（`Worker: !readOnly`）、`pkg/sugasdk/session.go`（`Worker: opts.AllowWrite`）、新 `pkg/sugasdk/worker_test.go`；i18n `host.ini`（worker 提示前缀）、`model.ini`（worker 提示与环境段）。
- 动作:
  1. `Options` 加：`Worker bool`（入口是否提供，D1）、`OriginSet *tools.ExternalOrigin`（nil = 运行时新建，ACP 传会话级）、`WorkerPolicy tools.WorkerPolicy`、`WorkerAsker tools.WorkerAsker`（ACP 传 gate）。`runtime.go`：`origin` 优先用 `opts.OriginSet`；`agentTool.SetWorker(opts.Worker && agentSettings.Worker && allowWrite && !opts.ReadOnly)`；`subAgents` 加字段 `snapshotter native.Snapshotter`、`worker workerHost`（见下）。
  2. `subagent_worker.go`：

     ```go
     var workerTools = []string{"file_read", "file_list", "file_grep", "file_find", "file_symbols", "file_refs",
         "file_write", "file_edit", "file_remove", "shell_exec"} // explore whitelist + writes (D1, ④)
     // workerHost is what a worker needs from the main runtime, captured at Open.
     type workerHost struct {
         chat     *chatApprover           // chat: classification and the in-place ask
         policy   tools.WorkerPolicy      // ACP: the session's view; nil outside ACP
         asker    tools.WorkerAsker       // ACP gate / nil
         fallback tools.Approver          // sugasdk: the host's Approver (Ask goes to it)
         origin   *tools.ExternalOrigin   // shared with the parent (D3.2)
         typed    func(ctx context.Context, sessionID string) string // parent LatestTypedRequest
         tasks    *tasks.Manager
     }
     // resolveWorkerCwd validates D10: Abs, EvalSymlinks, existing dir, inside the
     // workspace or a writable added dir (real paths, case-insensitive on Windows).
     func resolveWorkerCwd(workspace string, dirs *native.AddDirs, cwd string) (string, error)
     func (s *subAgents) assembleWorker(req native.AgentRequest, cwd string, clock *personal.PausableClock) (*personal.Runner, childModel, func(), error)
     // workerChanges is the change list (D8): files and counts, shell runs (redacted,
     // cut like the trace), steers delivered/returned, approvals, denials.
     type workerChanges struct{ /* mu, files map[string]int, shell []string, approvals, denied []string, ... */ }
     func (c *workerChanges) Text() string
     ```

     - `RunAgent` 对 `worker`：校验 `cwd`（空为主会话工作区）；`WriteRoots = [cwd] + 可写附加目录`；建 `PausableClock(time.Now)` 传入 `Config.Now` 与 `ChildRequest.Clock`；`OnSession` 在后台时 `req.Mailbox.Bind(...)`（T7 实现投递体，此处先接 `nil` 安全分支）；结束时 `rep.Changes = changes.Text()`、`rep.Returned` 取 `res.Returned` 的文字。
     - worker 的 Runner：`Workspace: cwd`、`env = nativeEnvWithSnapshot(cwd, s.addDirs, s.snapshotter, s.readDeny)`、`BuildTools(env, true)` 再按 `workerTools` 过滤、`PromptBuilder: staticPrompt(workerPrompt())`、`EnvironmentSource: workerEnvironment(cwd, roots)`（G2）；`originObserver` 记进共享 `origin`；不用 `forkDenyTools`。
  3. `worker_judge.go`（判定包装，替代只读子 agent 的 `newPolicyApprover`）：

     ```go
     // workerApprover decides a worker's calls with the main session's policy (D3):
     // allow, rule refusal (an ordinary error result, not ErrDenied), or ask, which
     // goes to ask (foreground: in place; background: T7's forwarding).
     type workerApprover struct {
         host    workerHost
         parent  string              // parent session id (origin chain, typed request)
         cwd     string
         source  tools.WorkerSource
         clock   *personal.PausableClock
         changes *workerChanges
         ask     func(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)
     }
     func (w *workerApprover) Decide(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool) error
     // workerRefusal marks a refusal that must not count against the denial limit;
     // workerDenyTools turns it into an error result (like forkDenyTools).
     ```

     - 顺序：只读工具放行（白名单内）→ 硬危险删除：规则拒绝 → 非硬危险：Ask（reason `danger`）→ 外部来源：按会话链 `[api.SessionIDFrom(ctx), parent]` 逐个 `Find`/`FindIgnoringURLs`，命中且非 Remembered：Ask（reason `origin`，不调裁决模型，G9）→ 策略：chat 用 `chatApprover.classifyWorker(call, tool, cwd)`（在 `a.mu` 内只判定，路径先按 `cwd` 解析成绝对路径；`ClampAllow` 对主工作区和 `cwd` 各跑一次），ACP 用 `host.policy.DecideWorker`，sugasdk 无策略时 Ask 交 `host.fallback.Decide`。
     - Ask 时 `resume := clock.Pause()`，回答 allow/always 放行；deny、Ctrl-C（`errors.Is(err, context.Canceled)` 且 worker ctx 未取消）、超时都返回 `tools.Denied(...)`（计入 worker 的拒绝上限，F18，SR2-12）；规则拒绝、白名单拒绝、非交互入口的外部来源拒绝返回 `workerRefusal`，经 `workerDenyTools` 变成普通错误结果。
     - 前台 Ask（`req.Background == false`）：chat 调 `chatApprover.askWorkerInPlace`（`chat_approver_ask.go`，Question 带 `Source/Workspace/Args`，危险走 yes 确认，外部来源走 origin 问法），ACP 调 `host.asker.AskWorker`，sugasdk 调 `host.fallback.Decide`；后台 Ask 在本任务先返回 `tools.Denied("后台审批转交未接线")`，T7 替换。
     - worker 判定用的“用户请求”：`api.WithTurnPrompt(ctx, host.typed(ctx, parent))`，派活 prompt 不进入它（D3.2）。
  4. `chat_approver_ask.go`：把 `Decide` 里“`originConfirmed` 之后的提问—解析—写会话规则—持久化追问”（`chat_approver.go:190-278`）原样移为 `func (a *chatApprover) askAndApply(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, scope approvalScope, q tools.Question) error`，`Decide` 调它（行为不变）；新增 `classifyWorker` 与 `askWorkerInPlace`，后者是 `tools.WorkerAsker` 的 chat 实现（T7 的强制 Ask 也用它，`Forced` 时不看规则与 `auto`）。会话规则按绝对路径记录（`scopeFor` 拿到的是绝对路径）。
  5. `origin_guard.go`：`Decide` 在 `meta.ReadOnly || meta.AgentState` 早退之前特判 `agent{type: worker}` 的 `prompt` 与 `task{action: send}` 的 `message`，按执行类查一次（chat 问，其他入口拒绝，D3.2）。
  6. `internal/chat/ask.go`：`q.Source != ""` 时 diff 用 `diffview.Call(q.Workspace, q.Tool, q.Args)`，提示前缀 `[worker: <描述>]`（i18n 键）。
  7. sugasdk：`wiring.Options{..., Worker: opts.AllowWrite}`；不挂任务管理器，所以只有前台。
- 既有测试的适配：`subagent_test.go` 里断言“子 agent 只读/快照审批”的用例不改（只读类型行为不变）；`chat_approver` 既有测试不改即过（抽取不改行为）。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t5`）:
  - `go test -race ./internal/wiring/ -run 'TestWorker|TestResolveWorkerCwd|TestChatApprover|TestOriginGuard|TestSubAgent'`；新用例：`TestWorkerTools`（含四个写/执行工具，不含 `web_fetch/web_search/agent/task`）；`TestWorkerJudgePolicy`（主会话 ask 模式下写 → Ask，auto → Allow，会话规则 deny → 普通错误结果，`.git` 在 `cwd` 下 → Ask/拒绝）；`TestWorkerJudgeDenialClass`（人拒绝/Ctrl-C → `ErrDenied`，规则拒绝 → 非 `ErrDenied`）；`TestWorkerOriginChain`（父会话读到的外部文字出现在 worker 命令里 → Ask）；`TestWorkerDispatchOrigin`（派活 prompt 与 `task send` 的 message 命中时 chat 问、非 chat 拒绝）；`TestWorkerCallerWorkspace`（规则目标、问题路径、会话规则为绝对路径）；`TestWorkerDanger`（非硬危险 → Ask，硬危险 → 普通错误结果）；`TestResolveWorkerCwd`（工作区外、符号链接逃逸、`..`、不存在、只读附加目录、Windows 大小写用 `runtime.GOOS` 分支）；`TestWorkerEntrySwitch`（run/`--read-only`/`agents.worker:false` 无 worker，chat/ACP 有）；`TestWorkerClockPausedDuringAsk`。
  - `go test -race ./pkg/sugasdk/ -run TestWorker`：`AllowWrite` false 无 worker；true 有 worker、无 `background`，worker 的 Ask 交给宿主 `Approver`（记录被调用的调用）。
  - `go test -race ./internal/chat/ -run 'TestChatAsker'`：有来源时 diff 来自参数而非渲染器状态。
  - 反向验证：worker 改回 `newPolicyApprover` 快照（`TestWorkerJudgePolicy` 失败，对应 W1 单测侧）；去掉会话链里的父会话（`TestWorkerOriginChain` 失败，W8）；去掉 worker 判定里的危险判定（`TestWorkerDanger` 失败，W9）；去掉 `EvalSymlinks`（符号链接逃逸用例失败）；`SetWorker` 不看入口（`TestWorkerEntrySwitch` 失败，W12）。
  - 波次末：`go test -race ./internal/wiring/ ./internal/chat/ ./internal/cli/ ./pkg/sugasdk/`。
- 完成标准: 测试与反向验证符合预期；`runtime.go` 不超过 1000 行；`chat_approver.go` 的 diff 只有移动与调用替换。
- 依赖: T1、T2、T3。

### T6 chat：`:checkpoints`/`:undo w:<名字>`、运行中拒绝、`:tasks` 等待审批

- 文件: `internal/chat/chat_undo.go`（解析与分发接线）、新 `chat_undo_worker.go`、`chat_commands.go`（`BuildChatTasks` 显示 `Info.Approvals`）、`chat_rewind.go`（执行后列 worker 检查点提示）；测试新 `chat_undo_worker_test.go`；i18n `status.ini`、`cmd.ini`（`:undo` 用法加 `w:<名字>`）。
- 动作:
  - `parseUndoCommand` 接受 `w:<名字>[.<序号>]`（`undoCommand` 加 `worker string`）；`runUndo` 对 worker 目标调 `UndoCore.UndoWorker`，`ErrWorkerRunning` 显示“worker 仍在运行，先等待或 :tasks -k”。
  - `:undo` 主回合前查 `s.tasks.Running(s.sessionID)` 中 `Labels["agent_type"]=="worker"` 或 `personal.RunningWorkers(s.sessionID)` 非空则拒绝（D6、⑤）。
  - `:checkpoints` 合并 `WorkerCheckpoints` 与主会话行，按时间排序，worker 行显示 `w:<名字>`、描述与运行状态。
  - `:rewind` 成功后列出回退点之后的 worker 检查点并提示 `:undo w:<名字>`（G10）。
  - `BuildChatTasks`：`Approvals > 0` 显示“等待审批（N）”。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t6`）:
  - `go test -race ./internal/chat/ -run 'TestUndo|TestCheckpoints|TestChatTasks|TestRewind|TestParseUndo'`；新用例：解析 `w:002-3k`、`w:002-3k.2`、非法串；有运行 worker 时 `:undo` 被拒；合并列表排序；`:tasks` 显示等待审批。
  - `go test -race ./internal/i18n/ -run TestCatalogParity`。
  - 反向验证：去掉主回合 `:undo` 的运行检查（对应用例失败）。
- 完成标准: 测试与反向验证符合预期；`chat.go`、`chat_input.go` 未改。
- 依赖: T1、T4。

### T7 后台审批转交、`task send` 接线、kill 通知

- 文件: 新 `internal/wiring/worker_approval.go`、`worker_approval_test.go`；`subagent_worker.go`（后台 Ask 分支与 `Mailbox.Bind` 投递体）；`runtime.go`（⚠ `taskTool.SetApprovals(...)` 一行）；i18n `model.ini`（审批请求通知、`task approve` 结果文字）。
- 动作:

  ```go
  const workerApprovalWait = 30 * time.Minute // D4.5, user decision; tests override
  // workerRequest is the payload a background worker's Ask stores (D4.1, 名词“审批请求”).
  type workerRequest struct {
      Question tools.WorkerQuestion
      Diff     string // computed from the call's arguments at request time
  }
  // forwardAsk files the request, notifies the main session, pauses the worker's
  // clock and waits for approve/deny, the 30-minute cap, or the worker's end.
  func forwardAsk(ctx context.Context, mb *tasks.Mailbox, r tasks.Reporter, clock *personal.PausableClock, q tools.WorkerQuestion, wait time.Duration) (tools.WorkerReply, error)
  // taskApprovals implements native.TaskApprovals for one runtime.
  type taskApprovals struct {
      tasks *tasks.Manager
      ask   tools.WorkerAsker // chat: chatApprover.askWorkerInPlace with Forced; ACP: the prompt's gate
  }
  func (a *taskApprovals) Approve(ctx context.Context, sessionID, taskID, requestID string) (string, error)
  func (a *taskApprovals) Deny(ctx context.Context, sessionID, taskID, requestID, reason string) (string, error)
  ```

  - 请求：`mb.Request` 登记；`r.Notify` 的文字列出该任务全部未处理请求（G6）：“worker「<描述>」请求审批（<id>）：<工具> <路径或命令摘要>”，提示用 `task approve` / `task deny`；chat 空闲时经 `OnNotice` 唤醒，ACP 随下次请求送达。
  - `Approve`：`Take` 取出 → `ask.AskWorker(ctx, q{Forced: true})`；显示内容只来自存好的请求；回答 allow/always → 送回 `AnswerAllow`（always 写进主会话规则，⑦）；deny/Ctrl-C → `AnswerDeny`；`answer` 返回 false（worker 已结束）时结果写“worker 已结束”，回答丢弃（D4.6）。返回给主 agent 的文字写明人的回答。
  - `Deny`：直接 `AnswerDeny`，`By: "main_agent"`，`reason` 转给 worker。
  - 测试钩子：`workerApprovalWait` 处读取 `SUGA_TEST_WORKER_APPROVAL_WAIT`（只接受 ≤1 分钟的值，生效时写 trace 事件，见 T10 说明）。
  - 等待：`select` 于 answer、`time.After(wait)`（`AnswerTimeout`，“等待审批超时”）、`ctx.Done()`；期间 `clock.Pause()`；超时与 deny 都返回 `tools.Denied`，计入 worker 拒绝上限。
  - `task send`：`OnSession` 里 `mb.Bind(func(text) { personal Steer{Source: "parent"} ... })`，按 `SteerState` 返回两种“已排队”，`ErrSteerQueueFull` 映射 `tasks.ErrQueueFull`；回合收尾时 `ErrTaskClosing`；送达在子会话记 `steer_delivered`、来源 `parent`（personal 现有事件，来源字段用 `parent`）。只读后台子 agent 同样绑定（③）。
  - kill：`r.Killed()` 时输出与 `QuietNotify` 都带改动清单（G7）；`Mailbox.Close` 让挂着的请求作废。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t7`）:
  - `go test -race ./internal/wiring/ -run 'TestWorkerApproval|TestTaskApprovals|TestWorkerSend|TestWorkerKill'`；用例：approve 在 `tools.approval: auto` 下仍问人（强制 Ask）；deny 带原因；超时（`wait` 调到 50ms）；worker 结束后 approve 返回“worker 已结束”；同 worker 两个并发请求的通知都列出；等待期间时钟暂停；`task send` 回合前、回合中、结束后三种返回；未送达消息进结果；kill 后 quiet 通知含改动清单。
  - 反向验证：`task approve` 不强制 Ask（auto 用例失败，W3）；去掉等待上限（超时用例挂到测试超时前失败，W10）；去掉 `Mailbox.Close` 作废（W11 单测侧）；去掉请求通知（W2 单测侧）。
  - 波次末：`go test -race ./internal/wiring/ ./pkg/agentcore/...`。
- 完成标准: 测试与反向验证符合预期。
- 依赖: T5。

### T8 写入账本

- 文件: 新 `internal/wiring/write_ledger.go`、`write_ledger_test.go`；`runtime.go`（⚠ 主注册表包装一行）、`subagent_worker.go`（worker 注册表包装一行）、`runtime_methods.go`（`Runtime.MarkUndone(paths []string)`）；`internal/chat/chat_undo.go`、`chat_undo_worker.go`（撤销后回调，一行各）与 chat `Options.OnFilesRestored`；`internal/cli/chat.go`（接回调）。
- 动作:

  ```go
  // writeLedger is the process-wide record of file-tool writes, partitioned by
  // main session (design D7, G8). It is inactive for a session until Activate.
  type writeLedger struct{ /* mu (the process lock of D7), sessions map[string]*ledgerSession */ }
  func processLedger() *writeLedger
  func (l *writeLedger) Activate(mainSession string)
  func (l *writeLedger) MarkUndone(mainSession string, paths []string)
  // ledgerRegistry wraps a registry: file_read records a read, writes check-run-record
  // under l.mu; root resolves relative paths (main: workspace; worker: cwd).
  type ledgerRegistry struct{ inner registryLookup; l *writeLedger; main string; root string }
  func (r *ledgerRegistry) ExecuteTool(ctx context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error)
  ```

  - 写入者为 `api.SessionIDFrom(ctx)`；记录最后写入者、写后 SHA256、序号；每个读者记最后读到的序号（分段读也算读过）。写前若最后写入者是别人且当前写入者在那之后没读过，返回普通错误结果“<路径> 已被 <写入者> 改过，先读再写”。
  - 检查、执行、记账在 `l.mu` 内完成（同进程文件工具写入串行，D7）。
  - 未 `Activate` 的会话直接透传；worker 启动时（`RunAgent` 开头）`Activate(parent)`。
  - 撤销后 `MarkUndone`：写入者记为 `undo`，之后任何写入者先读再写。
  - 包装位置：在 `tools.NewApproval` 的 inner 之下（审批通过后、执行前），主会话与 worker 各一处。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t8`）:
  - `go test -race ./internal/wiring/ -run TestWriteLedger`；用例：未激活透传；A 写后 B 未读就写被拒、读后可写；主会话同样受约束（⑥）；两个 goroutine 读过同一文件后同时写，恰好一方被拒（SR2-8，`-race`，50 轮）；`MarkUndone` 后需先读；`file_remove` 记为写入。
  - `go test -race ./internal/chat/ -run TestUndo` 不改即过。
  - 反向验证：去掉账本检查（W5 单测侧）；检查与写入不在同一把锁（并发用例失败）。
- 完成标准: 测试与反向验证符合预期；未用 worker 的会话行为不变（既有 wiring/chat 测试不改即过）。
- 依赖: T5。

### T9 ACP：会话级状态、worker 提问、标题保持工具名

- 文件: 新 `internal/acpserver/session_state.go`、`worker_ask.go`、`worker_test.go`；`server.go`（`sessionState` 加 `shared *sessionShared`，prompt 打开运行时后更新 `policy/lookup`）、`policy.go`（`permissionHook` 持 `shared` 指针）；`internal/cli/acp.go`（`gate.(acpserver.SessionGate)` 时传 `OriginSet`、`WorkerPolicy`、`WorkerAsker`）。
- 动作:

  ```go
  // sessionShared is what one ACP session keeps across prompts for its runtimes
  // and workers (design D5): the external-origin set, the latest policy view and
  // the mode, read on every worker decision.
  type sessionShared struct{ /* mu, origin *tools.ExternalOrigin, policy PolicyDecision, lookup func(string) agentcore.Tool, mode func() acp.SessionModeId, always *sessionPolicy */ }
  func (s *sessionShared) DecideWorker(ctx context.Context, call agentcore.ToolCall, tool agentcore.Tool, cwd string) (tools.WorkerVerdict, string)
  // SessionGate is the optional side of TurnGate the runtime factory uses.
  type SessionGate interface {
      Origin() *tools.ExternalOrigin
      WorkerPolicy() tools.WorkerPolicy
      tools.WorkerAsker
  }
  func (h *permissionHook) AskWorker(ctx context.Context, q tools.WorkerQuestion) (tools.WorkerReply, error)
  ```

  - `DecideWorker`：每次读当前 mode，`read_only` 时写/执行一律规则拒绝；其余按最近一次 `policy` 加会话 `always` 判定；不引用已关闭运行时的资源（只持函数值与会话对象）。
  - `AskWorker`：先 `SessionUpdate` 宣告 `tool_call`（id `worker-<task>-<req>`，前台为 `worker-<child>-<call>`），再 `RequestPermission`：`Title` 为原工具名（`callTitle`），`Kind`、`Locations`、`Content`（diff 用绝对路径）照常，`_meta` 带 `suga.worker: {task_id, request_id, description, child_session}`，content 加一行来源文字；回答后 `tool_call_update` completed/failed；`allow_always` 写 `always`。请求在途时 ctx 结束（worker 被 kill）→ 发 failed，回答丢弃（SR2-15）。
- 验证（前缀 `TMPDIR=/tmp/sgotmp/worker-t9`）:
  - `go test -race ./internal/acpserver/ -run 'TestWorker|TestSessionShared'`，测试客户端不自动允许（记录全部 `RequestPermission`，按脚本回答）：prompt 1 派后台 worker 并结束，prompt 2 中主 agent `task approve` → 权限请求标题等于原工具名、`_meta.suga.worker` 有来源、回答允许后 worker 写入；切到 `read_only` 后 worker 的写调用被拒；prompt 1 关闭后 worker 判定不访问已关闭资源（`-race`）；请求在途时 kill → `tool_call_update` failed。
  - 反向验证：标题加来源前缀（标题断言失败）；`DecideWorker` 用派活时的 mode（`read_only` 用例失败）。
  - 波次末：`go test -race ./internal/acpserver/ ./internal/cli/`。
- 完成标准: 测试与反向验证符合预期；`server.go`、`policy.go` 只加接线。
- 依赖: T1、T5。

### T10 ptye2e W1–W12 与假模型 worker 模式

- 文件: 新 `test/ptye2e/fakellm_worker_test.go`、`chat_worker_test.go`；`fakellm_test.go`（`switch` 加 `case "worker":` 一行）。
- 动作:
  1. 假模型 `worker` 模式：请求系统提示含 `suga worker sub-agent` 的是 worker（G2），否则是主会话。字段：`WorkerScript`（worker 依次调用的工具，如 `file_write`、`shell_exec`、`file_read`）、`MainScript`（主会话调用 `agent{type: worker, background?, cwd?}`、遇到含“请求审批”的任务通知时调 `task approve` 或 `task deny`、`task send`、`task wait`）、`WorkerWaitSend`（worker 第一轮先等一条父消息再写）。
  2. 场景（顶层 `TestChatWorker`，子测试 W1–W12；屏幕用 vtscreen 断言；结束后 `suga inspect trace --json` 查 `agent_type=worker`、`files_changed`、`approvals`、`steers`、`denied`）：
     - W1 询问模式前台写文件：提示含 `[worker: …]` 与该调用的 diff；trace 有 `agent_type=worker`、`files_changed`。
     - W2 后台 Ask：空闲时被唤醒，主 agent `task approve`，终端问人，允许后写入成功。
     - W3 `tools.approval: auto` 下 `task approve` 仍问人。
     - W4 两个后台 worker 不同 `cwd` 并行写入，改动清单各自正确。
     - W5 A 写过的文件 B 未读就写被拒。
     - W6 `task send` 回合前、回合中各一次都送达；结束后再发报错；未送达的出现在结果里。
     - W7 `:checkpoints` 列 `w:<名字>`，`:undo` 后恢复；运行中撤销它和撤销主回合都被拒；`:rw` 附加目录的改动可撤销。
     - W8 主会话读了含命令的外部文本（假 MCP/`web_fetch` 夹具，参照 `fakellm_origin_test.go`）再派 worker 执行，被询问。
     - W9 危险命令：前台要求输入 yes；后台经 `task approve` 同样要求 yes。
     - W10 `task deny` 与等待超时都让 worker 收到拒绝；连续 3 次后 worker 收尾并报告。超时经环境变量 `SUGA_TEST_WORKER_APPROVAL_WAIT=2s` 缩短（T7 在 `workerApprovalWait` 处读取；只接受 ≤1 分钟的值，生效时写一条 trace 事件，便于识别）。
     - W11 kill 正在等审批的 worker：迟到的 `task approve` 返回“worker 已结束”；主会话收到带改动清单的通知。
     - W12 `suga run` 与 `--read-only`：`agent` 工具 schema 的 `type` 无 worker（从 trace 的请求工具表或 `suga inspect` 读取）。
- 验证（运行目录：worktree 根）:
  - `TMPDIR=/tmp/sgotmp/worker-t10 go test -tags ptye2e ./test/ptye2e/ -run 'TestChatWorker' -count=1 -v`。
  - 反向验证（各一次，结果写进提交说明）：W1 worker 改回快照+非交互审批；W2 去掉请求通知；W3 approve 不强制 Ask；W4 `cwd` 不作为工作区；W5 去掉账本检查；W6 去掉 Deliver 缓冲；W7 去掉 `write_roots` 判定；W8 去掉父会话链；W9 去掉 worker 判定里的危险判定；W10 去掉等待上限；W11 去掉请求作废；W12 去掉 run 的入口判断。
  - 波次末：`make smoke-go`（Linux 容器，整个 `test/ptye2e`）。
- 完成标准: 12 个场景通过、反向验证失败符合预期，`make smoke-go` 通过；新文件与 `fakellm_test.go` 均不超过 1000 行（`chat_worker_test.go` 超限时按场景拆成两个文件）。
- 依赖: T6、T7、T8、T9。
- 说明：`SUGA_TEST_WORKER_APPROVAL_WAIT` 是生产代码里第一个 `SUGA_TEST_` 钩子（现有的 `SUGA_TEST_*` 都只在测试进程内读取）。不加钩子就只能新增配置键，那会改变设计；评审若不接受钩子，返回计划 Gate。T7 负责实现读取与上限，T10 使用。

### T11 文档同步面

- 文件: `README.md`、`README.zh-CN.md`、`skills/suga-guide/references/config.md`（`agents.worker`）、`tools.md`（`agent` 的 worker 与 `cwd`、`task` 的 send/approve/deny）、`chat.md`（`:checkpoints`/`:undo w:<名字>`、`:tasks` 等待审批、worker 提问前缀）、`gofer.md`（ACP 下 worker 审批经 `task approve`、标题保持工具名、`_meta.suga.worker`、off 模式无人审批 ⑧）、`docs/usage/gofer-personal-agent.md`（同上 ACP 行为）、`CHANGELOG.md`「未发布」新增条目。
- 动作: 按实现写；安全一节如实写明：worker 权限不超过主会话、`task approve` 的“总是允许”作用于主会话（⑦）、shell 写入不在账本保护范围、gofer off 模式下 worker 无人审批（⑧）、回滚方式 `agents.worker: false`。
- 验证: `grep -n "agents.worker\|type: worker\|task approve\|w:<" README.md README.zh-CN.md skills/suga-guide/references/*.md docs/usage/gofer-personal-agent.md CHANGELOG.md` 各有对应条目；`git diff --stat` 只含这些文件；文档无内部主机名或用户目录。
- 完成标准: 文档与实现一致。
- 依赖: T6–T9。

### T12 全量验证、Windows、真实模型、合并与清理（我执行）

- 文件: 无新业务文件；主机脚本与输出放 `tmp/suga-z23s/`；计划文档追加实施记录。
- 动作:
  1. 每波合并前审查：先看 `git diff --stat` 删除行，再看分层、包归属、重复实现（G021–G024），grep 调用点确认接线。
  2. 容器（`feat/worker` 集成 worktree，`TMPDIR=/tmp/sgotmp/worker`）：`go test -race ./...`、`go vet ./...`、`staticcheck ./...`、`make smoke-go`。
  3. 主机：gofer workflow `suga-verify`（含 Linux race 与 ptye2e）；Windows（autocrlf clone `feat/worker`）`go test ./...` 与 `make smoke-go`（W1–W12 与 ACP 用例在 ConPTY 下跑一遍）。
  4. 真实模型：chat 里主 agent 建两个 git worktree，各派一个后台 worker 修一处并跑测试，中途 `task send` 补一句，处理一次审批请求；检查 trace 与改动清单。做不到时在交付说明写 UNVERIFIED_REAL_ENV。ACP 侧用 `scripts/acpprobe/acp_probe.py` 冒烟一次（它自动允许，只验证链路不验证审批）。
  5. 合并：主机 job 检查 main 干净 → `git -C inhere-tools/suga merge --no-ff -F <主机绝对路径> feat/worker` → `merge-base --is-ancestor` 为 0 后关 issue suga-z23s、提交 tracker、删 worktree 与分支、标 plan done。
- 验证: 每步输出存 `tmp/suga-z23s/`；`is_ancestor=0`。
- 完成标准: 目标与完成定义 1–5 全部满足；完成总结 ≤8 行写进计划。
- 依赖: T1–T11。

## 回滚与恢复

- 每个任务一个（或两个）提交；任务失败时在任务 worktree 内 `git revert`（不 reset），或丢弃任务分支重新派。
- 合并后发现问题：revert 合并提交；或设 `agents.worker: false`（受保护键，人可改），worker 即不出现，其余改动（`task send`、预开收件箱、账本未激活）对无 worker 会话无行为变化。
- 存储：只新增 meta 键（`write_roots`、`worker_state`），不改 schema；回滚后旧版本忽略这些键。
- 恢复点：main `b60d992a`（计划提交后以计划提交为准）；worktree 删除前确认 `is_ancestor=0`。

## 人工 Gate

1. 计划批准（评审后）。批准时披露：执行者 T1–T11 为 sonnet 子 agent（W1 四个、W2 两个、W3 三个、W4 两个并行），T12 为我；设计缺口 G1–G11 的处理；T10 的 `SUGA_TEST_` 测试钩子；仪式成本。
2. 执行请求：逐项覆盖“范围、排除项与授权”一节列出的动作（worktree、本地提交、子 agent 调用 provider、`suga-verify` 与 Windows 主机 job、真实模型验证、合并到本地 main 与清理、关 issue 与 tracker 提交）。
3. 推送、发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1 类型与开关（含 sugasdk） | T1、T2、T5 | `TestAgentWorkerSchema`、`TestWorkerEntrySwitch`、sugasdk `TestWorker`、W12 |
| D2 派活提示 | T1 | `TestAgentWorkerSchema`（描述段落） |
| D3.1 主会话策略 | T5 | `TestWorkerJudgePolicy`、W1、W3 |
| D3.2 外部来源（会话链、派活与 send 检查、用户请求） | T5 | `TestWorkerOriginChain`、`TestWorkerDispatchOrigin`、W8 |
| D3.3 调用方工作区 | T5 | `TestWorkerCallerWorkspace`、W4 |
| D3.4 前台 Ask | T5、T9 | W1、ACP 前台用例 |
| D3.5 拒绝分类 | T5、T7 | `TestWorkerJudgeDenialClass`、W10 |
| D4.1–D4.2 请求与 `task approve` | T1、T7 | `TestWorkerApproval`、W2、W3 |
| D4.3 ACP 标题与 `_meta` | T9 | ACP 不自动允许客户端用例 |
| D4.4 `task deny` | T1、T7 | `TestTaskApprovals`、W10 |
| D4.5 30 分钟上限 | T7 | 超时用例、W10 |
| D4.6 作废 | T1、T7、T9 | `TestMailbox`、`TestWorkerKill`、W11、ACP 在途 kill |
| D4.7 可见性 | T1、T6 | `TestDescribeApprovals`、`TestChatTasks` |
| D5 ACP 会话级状态 | T9 | `TestSessionShared`、`read_only` 用例 |
| D6 检查点与撤销、淘汰 | T3、T4、T6 | `TestWorkerCheckpoints`、`TestUndoWorker`、`TestRetentionSkipsRunning`、W7 |
| D7 写入账本 | T8 | `TestWriteLedger`、W5 |
| D8 改动清单、kill、计时、trace | T1、T3、T5、T7 | `TestPausableClock`、`TestWorkerKill`、W1、W4、W11 |
| D9 `task send` | T1、T3、T7 | `TestTaskWorkerSend`、`TestPreOpenSteerInbox`、`TestWorkerSend`、W6 |
| D10 `cwd` | T5 | `TestResolveWorkerCwd`、W4 |
| W1–W12 | T10 | ptye2e `TestChatWorker` 子测试 |
| ACP（`task approve` 权限请求、`read_only` 拒绝、`acpprobe` 冒烟） | T9、T12 | acpserver 用例；T12 真实冒烟 |
| 反向验证 W1–W12 | T10（端到端）、T5/T7/T8（单测侧） | 提交说明 |
| 反向验证 `agents.worker` 受保护 | T2 | 提交说明 |
| 反向验证 `cwd` 的 `EvalSymlinks` | T5 | 提交说明 |
| Windows（W1–W12 与 ACP） | T12 | 主机 job 输出 |
| 真实模型 | T12 | 实施记录或 UNVERIFIED_REAL_ENV |
| ② 等待审批暂停计时 | T3、T5、T7 | `TestPausableClock`、`TestWorkerClockPausedDuringAsk`、超时用例 |
| ③ `task send` 对只读后台子 agent 开放 | T1、T7 | `TestWorkerSend`（只读子 agent 例） |
| ④ worker 只读部分取 explore 白名单 | T5 | `TestWorkerTools` |
| ⑤ 有 worker 运行时拒绝 `:undo` 主回合与 `:rewind` | T6（`:rewind` 既有拒绝，G10） | chat 用例、W7 |
| ⑥ 账本在启动过 worker 后生效、约束主会话 | T8 | `TestWriteLedger` |
| ⑦ `task approve` 的“总是允许”作用于主会话 | T5、T7、T11 | `TestWorkerApproval`（always 写会话规则）、文档 |
| ⑧ gofer off 模式下 worker 无人审批 | T9、T11 | 文档；行为沿用 F13（不改 gofer） |
| 文档同步 | T11 | grep |
| 全量与合并 | T12 | 全量命令、`suga-verify`、`is_ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T12 的完成标准全部满足，合并到本地 main 并清理；完成总结 ≤8 行。
- 剩余工作（不在本计划）：设计“后续”三项；CLI `suga undo` 的 `w:<名字>`；进程崩溃后残留的 `worker_state=running` 让该子会话快照不被淘汰（G4，已知残余）；shell 与外部进程写入不在账本保护范围（设计已知残余）。

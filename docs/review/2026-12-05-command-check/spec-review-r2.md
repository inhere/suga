# 评审：shell 命令检查设计 — 规格轴（第 2 轮，闭合轮）

- 评审对象：`docs/design/2026-12-05-command-check-design.md`（Draft 0.2，commit `fee3b2dc`）
- 轴：规格轴（设计与代码事实是否一致、能否达成用户可见目标、安全/正确性漏洞）
- 轮次：2（闭合轮）
- 评审方式：只读，对照 main 分支 `fee3b2dc` 的代码逐条核实
- 结论：**仍有 CORE_BLOCKING**（新 2 条：S2-1、S2-2；第 1 轮 3 条 CORE_BLOCKING 在“意图”上已闭合，但其中 S-1/S-3 的闭合依赖一个设计没写出的入口判定，归入 S2-1）。另有 4 条 CORE_CORRECTIVE、2 条 SUGGESTION。两条阻断都是“机制写法与目标不一致”，改几句设计即可闭合，不需要重新设计。

## 第 1 轮各条闭合情况

| ID | 级别 | 是否闭合 | 证据 |
|---|---|---|---|
| S-1 | CORE_BLOCKING | **意图闭合，机制未闭合**（见 S2-1） | 设计把 SDK 列为非目标（第 17–18、165、187 行）。但主链挂载点 `internal/wiring/runtime.go:650` 是 chat、run、ACP、SDK 共用的装配点；SDK 的 worker 也走同一个 `workerApprover`，其策略层调用宿主 Approver（`worker_judge.go:256-267`、`runtime_worker.go:42-46`）。设计没写怎样只在 chat/run 生效，照“包装主链”“worker 放行出口”字面实现会在 SDK 里复现 S-1。 |
| S-2 | CORE_BLOCKING | **闭合** | worker 有 `parentSession`（`worker_judge.go:51,62-63`）和 late-bound 父 Runner `h.parent`（`subagent_worker.go:47`），`judgeOrigin` 已用 `runner.LatestTypedRequest(ctx, a.parentSession)`（`worker_judge.go:386-393`），设计改为同一来源可行。父 Runner 未绑定或无输入时返回 `""`（`turn_prompt.go:40-63`），建议写明此时材料标“无用户请求”（S2-7）。“子 agent 链”一侧实际没有 shell_exec，见 S2-3。 |
| S-3 | CORE_BLOCKING | **意图闭合，机制未闭合**（见 S2-1） | ACP 列为非目标。但 ACP 主链同样经 `runtime.go:650` 装配；ACP 的 worker（`cli/acp.go:83-94` 传入 `Policy`/`Asker`）也走 `workerApprover`。设计未写入口门控。 |
| S-4 | CORE_CORRECTIVE | 闭合 | 名词定义改为 `Source ""`/`always`（第 34 行），与 `approval.go:165-167` 一致；报告缺失时不复核，observe 层恒放报告（第 1 轮已核实）。`ApprovedByTrust` 过时注释的修正已列入架构（第 137 行）。 |
| S-5 | CORE_CORRECTIVE | 闭合（随范围收窄失效） | ACP 不在范围；第 73 行写明 gofer 以 ACP 派活时自动应答被记为人已答复、以 `run` 派活才命中。 |
| S-6 | CORE_CORRECTIVE | **决策已做，机制错误**（见 S2-2） | D6 定为 trust 不复核（第 185 行），但按 `Source=="trust"` 判断达不到：run 下 trust 的 shell_exec 恒为 `Source ""`。 |
| S-7 | CORE_CORRECTIVE | 部分闭合（见 S2-4） | 已写 worker 走 `askLayer`（含后台转发、暂停时钟），`ErrCannotAsk` 拒绝，后台无转发拒绝（第 44、91–92、131 行）。未写新的 worker 询问层名与选项；未知层名会落到策略层询问（`chat_approver_ask.go:207-220` 的 `default`）。 |
| S-8 | CORE_CORRECTIVE | 部分闭合（见 S2-5） | 改为复用 `splitCommands`/`commandName`，跳过 git 全局选项，含 PowerShell 别名，补了 `remote_or_exfil` 类别，写了已知局限（第 35、96–119 行）。但只复用这两个函数，嵌套 shell 与“管道到 shell”识别不了。 |
| S-9 | CORE_CORRECTIVE | 基本闭合（措辞残留，见 S2-6） | 不升代际（第 78 行）符合 `protected_snapshot.go:36-48` 的语义。但第 170 行仍写“提示受保护键变化，需确认”；用法文档写明 run/ACP/SDK 只提示不推进、直接改文件不被阻止（`docs/usage/gofer-personal-agent.md:149-151`），不存在“确认”。 |

## 已核实一致的 0.2 新内容

- `Source ""`/`always` 判定：chat 记住的会话 always 规则放行时只 `ReportApproval(ApprovedAlways, 0)`、`Answered=false`（`chat_approver.go:162-163`），本次询问后的允许用 `ReportApprovalAnswer`（`chat_approver_ask.go:69-83`），危险删除/外部来源/回收区问过人记 `user`（`danger_guard.go:109`、`origin_guard.go:272,280`、`trash_guard.go:83,108`）。“`""`/always 复核，user/Answered 不复核”可以按报告实现。
- chat 问人只给允许一次/拒绝：`dangerGuard.confirm` 已有同形态的问法（`danger_guard.go:84-113`，`ErrCannotAsk` → 拒绝），可照搬。
- 取消：`decisionJudge.ask` 用 ctx 的子 ctx 加 5 秒超时（`decision_judge.go:68-76`），调用方可凭 `ctx.Err()` 区分取消与超时，与 `judgeOrigin` 写法一致（`worker_judge.go:394-396`）。
- 未配置提示：`newDecisionJudge` 在 `models.decision` 未设时返回 nil（`decision_judge.go:39-42`），启动时可据此提示。
- 预筛分层：`internal/cmdcheck` 依赖 `pkg/agentcore/tools/native` 是 internal → pkg，方向允许；`splitCommands(s string, syntax shellSyntax)` 的参数是未导出类型（`danger.go:20,430`），需要像 `DangerousDeleteKind(command, powershell bool, …)` 那样加一个以 `bool` 选语法的导出包装（`danger.go:49-56`），设计“导出或加导出包装”可行。
- 受保护键：新键不写入 `protectedPatternSince` 即按第 1 代处理，不升 `protectedGeneration`（`protected_snapshot.go:36-48`），与 `tools.origin_judge.*` 先例一致（`settings_registry.go:256-257`）。
- worker 后台转发：`task approve` 只能由人回答（`worker_approval.go:42-44,268`），主 agent 只能 `task deny`（`worker_approval.go:282`），转发不会让主模型替人批准复核询问。

## 新问题

### S2-1 CORE_BLOCKING（AUTHORITY/BUG）：挂载点在四个入口共用，设计没写入口门控；按字面实现会在 ACP、SDK 及其 worker 上复现 S-1/S-3

- 证据：
  - 主链挂载点 `internal/wiring/runtime.go:650` 的 `guardExternalOrigin(guardDangerous(opts.Approver, …))` 是 `OpenCLI`（chat、run）、ACP、SDK 共用的组装；区分 chat/run 的是 `opts.CLIMode`（`runtime.go:95,270`），设计第 130 行只写“包装主链”。
  - `workerApprover` 在 chat、ACP、SDK 三个入口共用（`runtime_worker.go:12-47`；注释“chat, ACP with a writable session, sugasdk with AllowWrite”）。SDK worker 的策略层把决定交给宿主 Approver（`worker_judge.go:256-267`），返回 nil 后 `workerApprover` 放行、`st.human=false`；设计第 131 行“worker 在 `workerApprover` 的放行出口调用同一个复核函数”没有入口条件，于是宿主已批准的命令会被复核，前台 SDK worker 无 asker 时 `askLayer` 直接拒绝（`worker_judge.go:193-216`）——正是 S-1。ACP 前台 worker 的 `askLayer` 只对策略层走 ACP asker（`worker_judge.go:209-212`），新层会被拒绝。
  - `run` 根本不开 worker：`internal/cli/run.go:335` `Worker: wiring.WorkerOptions{Enabled: mode == "chat"}`。设计里“run 及其 worker”（第 17、29、142 行）与代码不符，实际生效的 worker 只有 chat 的。
- 问题：设计的范围声明（只 chat/run）与挂载描述（共用装配点、共用 worker 审批器）之间缺一条判定。实施者照架构节实现会在 ACP/SDK 主链与 worker 上生效，S-1（越过宿主审批）与 S-3（ACP 状态不一致）重新出现。
- 建议：在架构节写明门控条件：主链仅在 `opts.CLIMode` 时包装（chat + run）；worker 仅在 `h.chat != nil`（chat 的 worker）时复核，ACP/SDK worker 不复核。把“run 的 worker”改为“chat 的 worker”。验证里加一条：ACP、SDK（含其 worker）开启 `command_check: on` 时行为不变。

### S2-2 CORE_BLOCKING（BUG）：“trust 档不复核”按 `Source=="trust"` 实现达不到；run `--yolo` 与 chat auto+trust 下仍会复核并拒绝

- 证据：
  - run 的主链审批器是 `policyApprover`（`runtime.go:283`），只有“trust 打开了原本不是 allow 的默认”时才报 `trust`（`approval_policy.go:174-182`、`approval_mode.go:66-75`）。run 的基线 `Native` 就是 `Allow`（`approval_policy.go:68-87`），所以 run 在 trust 下的 shell_exec 恒为 `Source ""`。
  - chat：`tools.approval: auto` 时基线为 Allow（`runtime.go:299`），trust 下同样报 `""`；命中显式 allow 规则（`hit != nil`）时也不报 trust（`approval_mode.go:67`）。
  - 设计名词把 trust 判定放在报告来源上（第 34 行“`trust` 不复核”与 `user`/`Answered` 并列），流程图第 145 行“trust 放行 → 执行”。
- 问题：D6 的目标（trust 是用户显式选择不被询问，保持与危险删除、外部来源一致）在 gofer 最常见的 `run --yolo` 场景达不到：命令仍会被复核并在 run 里被拒。这正是 S-6 指出的用户可见行为变化，只是从“决策没写”变成了“机制写错”。
- 建议：按审批档判定，与 `dangerGuard`（`danger_guard.go:73-78`）、`guardExternalOrigin` 和 worker 的 `h.approval`（`worker_judge.go:333-335`）一致：`opts.ApprovalMode == trust` 时整层不复核（worker 用 `h.approval`）。名词与单测矩阵改为“档位 trust → 不复核”，不再以 `Source=="trust"` 为条件。

### S2-3 CORE_CORRECTIVE：非 worker 的子 agent 链没有 shell_exec，挂载与“子 agent 取父会话请求”都是空的

- 证据：explore/research 只注册白名单只读工具（`subagent.go:81-84,353-374`），fork 再套 `forkDenyTools` 白名单（`subagent.go:247-250,420-431`），生产环境 `extraTools` 为空（`subagent.go:67-70`）。子 agent 链的 `guardExternalOrigin(newPolicyApprover(policy), nil, …, nil)` 也不带 judge 与父 Runner（`subagent.go:235`）。
- 问题：设计第 42、92、130、135 行把“子 agent 链”列为挂载点与“不能问人则拒绝”的入口，会让实施者为一条永远不触发的路径接线、写测试。
- 建议：删去子 agent 链挂载，写一句“只读子 agent 无 shell_exec，不挂载”；范围只保留 chat 主链、run 主链、chat 的 worker。

### S2-4 CORE_CORRECTIVE：worker 的复核询问需要新的询问层名与选项，否则落进策略层问句

- 证据：`chatApprover.askWorkerLayer` 按 `q.Layer` 分发，未知层名走 `default` → `askWorkerPolicy`（`chat_approver_ask.go:207-220`），策略层问句带 always 选项且可能因规则不再询问；后台转发由人 `task approve` 时按存下的 `WorkerQuestion` 重问（`worker_approval.go:42-44`）。
- 问题：设计只写“经 `askLayer` 问人”，没写层名、问句与选项。直接复用会出现 always 选项（绕过后续复核），或不显示“命令检查：<类别>，p=…”。
- 建议：写明新增 `workerLayerCommandCheck`，chat 前台与 `task approve` 两处都只给允许一次/拒绝，问句带类别与概率；允许时 `st.human=true`（计入 worker 审批次数，顺带回答第 1 轮 S-14）。复核点放在 `Decide` 返回 nil 且 `!st.human` 之后。

### S2-5 CORE_CORRECTIVE：只复用 `splitCommands`/`commandName` 识别不了嵌套 shell 与“管道到 shell”

- 证据：嵌套 `sh -c`、`cmd /c`、`pwsh -Command` 的展开在 `dangerInWords` 里（`danger.go:142-163`），不在 `splitCommands`；前导 `sudo`/`env`/`VAR=` 的跳过也在那里（`danger.go:127-136`）。`splitCommands` 把 `;`、`&`、`|` 一律当命令边界，不保留分隔符（`danger.go:506-509`）。
- 问题：`bash -c "git push"`、`pwsh -Command "Stop-Process …"`、`cmd /c rd /s …` 预筛不命中；`remote_or_exfil` 类别里的“管道到 shell”（第 107 行）凭切分结果无法判定。Windows 上 shell 为 PowerShell 时模型常用 `pwsh -Command`/`cmd /c` 嵌套，属于第 1 轮要求覆盖的“常见非恶意写法”。
- 建议：预筛复用同一套嵌套展开与前导词跳过（把 `dangerIn` 的遍历抽成导出的“逐个简单命令回调”入口，危险删除与预筛共用），并让切分结果带上分隔符或给出“上一条以管道接入”的标记；做不到时把“管道到 shell”改为对原文的正则，并写入已知局限。另需写明 shell 语法从工具取得（类似 `dangerChecker` 的接口，`danger_guard.go:15-23`），而不是“调用的 shell 参数”——shell_exec 调用没有 shell 参数，语法是工具属性（`danger.go:59-66`）。

### S2-6 CORE_CORRECTIVE：回滚一节“需确认”仍不准确

- 证据：设计第 170 行；`docs/usage/gofer-personal-agent.md:149-151`：直接改文件不阻止，chat 横幅提示，run 只写 stderr、ACP/SDK 只提示不推进快照。
- 建议：改为“会话内不可改；改文件后下次启动提示（chat 横幅、run stderr）”。并在用法文档的“放宽类”清单里加 `tools.command_check`。另外“按当前代际登记”易被读成写进 `protectedPatternSince` 为 2，建议明确“不写入 `protectedPatternSince`”。

### S2-7 SUGGESTION：用户请求为空时的材料约定

- 证据：`LatestTypedRequest` 在无输入、读库失败或父 Runner 未绑定时返回 `""`（`turn_prompt.go:40-63`、`worker_judge.go:385-389`）；run `--injected` 首回合的 `TurnPromptFrom` 也可能是 `""`（`turn_prompt.go:30-35`）。
- 建议：问题里写明“无用户请求”占位，单测覆盖空请求时的判定，避免模型把空串理解为“用户什么都允许”。

### S2-8 SUGGESTION：T2 连接复用尚未合入 main

- 证据：`a9840364` 只在 `feat/nf`（`git merge-base --is-ancestor a9840364 main` 为否）。
- 建议：计划里把“T2 合入 main”列为前置依赖，或写明不依赖它时首次调用的额外建连耗时。

## 汇总

| ID | 级别 | 一句话 |
|---|---|---|
| S2-1 | CORE_BLOCKING | 主链与 worker 审批器在四入口共用，设计未写 `CLIMode` / `h.chat != nil` 门控，按字面实现会在 ACP/SDK 及其 worker 上复现 S-1/S-3；run 也没有 worker |
| S2-2 | CORE_BLOCKING | trust 不复核按 `Source=="trust"` 判定达不到，run `--yolo` 恒为 `Source ""`，应按审批档判定 |
| S2-3 | CORE_CORRECTIVE | 非 worker 子 agent 没有 shell_exec，子 agent 链挂载与取父会话请求应删去 |
| S2-4 | CORE_CORRECTIVE | worker 复核需新询问层名与“允许一次/拒绝”选项，否则落入策略层问句（含 always） |
| S2-5 | CORE_CORRECTIVE | 只复用 `splitCommands`/`commandName` 漏掉嵌套 shell 和管道到 shell；shell 语法应从工具接口取得 |
| S2-6 | CORE_CORRECTIVE | 回滚“需确认”不准确，受保护键写法与用法文档清单需补 |
| S2-7 | SUGGESTION | 空用户请求的材料约定 |
| S2-8 | SUGGESTION | T2 连接复用未入 main，列为前置依赖 |

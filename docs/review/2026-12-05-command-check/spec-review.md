# 评审：shell 命令检查设计 — 规格轴（第 1 轮）

- 评审对象：`docs/design/2026-12-05-command-check-design.md`（Draft 0.1，commit `602d1c52`）
- 轴：规格轴（设计与代码事实是否一致、能否达成用户可见目标、安全/正确性漏洞）
- 评审方式：只读，对照 main 分支 `602d1c52` 的代码逐条核实
- 结论：**有 CORE_BLOCKING**（3 条 CORE_BLOCKING，6 条 CORE_CORRECTIVE，5 条 SUGGESTION）

## 已核实一致的事实

- `Approval.ExecuteTool` 在 `approver.Decide` 放行后把空 `Source` 设为 `rule`，再调用 `onApproved`（`pkg/agentcore/tools/approval.go:159-171`）。`ApprovalReport` 有 `Source`/`Answered`（`approval.go:214-234`）。
- `ApprovalReport` 由 observe 层每次调用新建（`internal/personal/observe.go:338`），observe 层在 `personal.New` 里无条件包上（`internal/personal/runner.go:503-510`）。chat、run、ACP、SDK 主会话与 worker（`internal/wiring/subagent_worker.go:350-357` 同样经 `personal.New`）都会把报告放进 ctx。只读子 agent（explore/research）没有 `shell_exec`（`internal/wiring/subagent.go:81-84`），不需要挂载。
- 主链顺序：`guardExternalOrigin(guardDangerous(approver))`（`internal/wiring/runtime.go:650`）。包装层挂在最外层、在内层返回后检查，能满足"危险删除拦截与外部来源裁决之后"。
- `decisionJudge.ask` 的超时是 5s（`internal/wiring/decision_judge.go:22,68-76`），`judgecall.Decide` 与 `judgecall.ValidateChoice` 能给出 `ok/risky` 概率（`internal/judgecall/judgecall.go:104-134`）。
- `api.TurnPromptFrom(ctx)` 由 `Runner.Run` 统一设置（`internal/personal/runner.go:614`、`internal/personal/turn_prompt.go:14-35`），所以 chat、run、ACP、SDK 主会话都有值。worker 情况见 S-2。
- 人回答过的放行：chat 询问层与 ACP 用 `ReportApprovalAnswer` 写 `Answered=true`。危险删除、外部来源、回收区上限、chat 的若干问句用 `ReportApproval(ApprovedByUser)`，这时 `Answered=false`、`Source=user`。设计按 `Source∈{rule,always,trust} && !Answered` 判断，这两类都会被排除，不会重复询问。

## 问题

### S-1 CORE_BLOCKING（AUTHORITY）：SDK 宿主 Approver 的放行会被当成"无人确认"，宿主已经确认过的命令会被拒绝

- 证据：`pkg/sugasdk/types.go:66-67`（"Approver decides every tool call"）；SDK 宿主 Approver 只返回 `nil`/`error`，契约里没有要求它调用 `tools.ReportApproval*`（`pkg/sugasdk` 非测试代码中没有任何 `ReportApproval` 调用）；`approval.go:165-167` 把未上报的放行记为 `rule`。SDK 的 worker 也走宿主 Approver（`internal/wiring/worker_judge.go:257-268`）。AGENTS.md 的分工也写明"审批策略由宿主决定"。
- 问题：xhen 一类宿主可能在 Approver 里问过本人才返回 `nil`，到了 suga 这里看到的是 `Source=rule`、`Answered=false`。用户在 `config.yaml` 打开 `tools.command_check: on` 后，SDK 会话按设计"无人可问就拒绝"，于是宿主已经批准的命令被 suga 推翻。这与 D4 和"只收紧、不改变谁放行"的表述矛盾，也越过了宿主的审批权限。
- 建议修改：在设计里明确 SDK 的处理，从下面三种中选一种写进决策表：(a) SDK 入口不挂复核层；(b) 由宿主通过 `sugasdk.Options` 显式开启，或宿主在 Approver 里上报 `ReportApprovalAnswer` 表示问过人；(c) 判为高风险时不拒绝，而是把复核结论交给宿主 Approver 再问一次（需要定义问句载体）。同时把"SDK：拒绝"从总体方案第 4 步和流程图中改掉。

### S-2 CORE_BLOCKING（SECURITY）：worker 的 `api.TurnPromptFrom(ctx)` 是主 agent 模型写的任务说明，不是用户请求，模型可以给自己授权

- 证据：worker 的回合由 `child.Run(runCtx, RunRequest{SessionID: sess.ID, Prompt: req.Prompt, ...})` 启动（`internal/personal/subagent.go:147`），`turnPrompt` 对非注入回合直接返回 `req.Prompt`（`internal/personal/turn_prompt.go:30-35`）。所以在 worker 的 ctx 里 `TurnPromptFrom` 读到的是主模型派活时写的 prompt。现有 worker 外部来源裁决正是为此改用 `runner.LatestTypedRequest(ctx, a.parentSession)`（`internal/wiring/worker_judge.go:386-395`）。
- 问题：设计第 103 行写"本回合用户请求：`api.TurnPromptFrom(ctx)`……同一入口，不另建"，而复核层同时挂在 worker 链上。这样一来，主模型只要在派活 prompt 里写"完成后 push 到 origin"或"清掉测试库"，判断模型就会把它当成用户的要求。D3 的核心判断（"用户没要求却推送/删库"）在 worker 上就失效了，模型被外部内容影响时也能借此自我授权。
- 建议修改：写明 worker 链的用户请求取父会话最近一次人输入的请求（`LatestTypedRequest(parentSession)`，与 `worker_judge.go` 的 `judgeOrigin` 一致）。也可以把派活 prompt 作为单独的"不可信材料"字段传入，但不能当作用户请求。

### S-3 CORE_BLOCKING（BUG）：ACP 下内层已经把调用标为 in_progress，复核层随后拒绝时客户端会收到 completed

- 证据：ACP 的 `permissionHook.Decide` 放行时调用 `h.approve`，把 `pending.state` 设为 `callInProgress` 并发送 in_progress（`internal/acpserver/policy.go:259-268,276-277,322,360-365`）；`AfterTool` 对 `callInProgress` 一律发 `completed`（`policy.go:379-394`）。现有的危险删除与外部来源 guard 都在调用内层之前拒绝（`internal/wiring/danger_guard.go:48-79`），所以以前从来没有出现过"内层已放行、外层再拒绝"的情况。
- 问题：设计让复核层在内层放行之后才拒绝。对 ACP 客户端（gofer、IDE）来说，被拒的命令会显示为 in_progress 然后 completed，与 trace 里的 denial 不一致。gofer 的界面和审计会把拒绝的命令记成已经执行完成。
- 建议修改：设计要说明复核层怎样与 ACP 工具状态配合。可以 (a) 在拒绝时把状态改为 failed（例如经 `permissionHook` 暴露一个"撤回放行"的接口，或让 `AfterTool` 根据 denial 判断状态）；也可以 (b) 把复核做成内层能调用的回调，在 `h.approve` 之前执行。验收里加一条 ACP 状态断言。

### S-4 CORE_CORRECTIVE：复核层读报告时 `Source` 还没有被设成 `rule`；名词定义需要改成可实现的判定

- 证据：`approval.go:159-167`：只有在 `Decide`（包括包装层自己）返回之后，`ExecuteTool` 才把空 `Source` 补成 `rule`。
- 问题：包装层在内层 `Decide` 返回后读到的规则放行是 `Source==""`，不是 `rule`。照名词定义（`Source` 为 `rule/always/trust`）去实现，会漏掉 99.7% 的目标调用。另外，`ApprovedByTrust` 常量的注释仍写着"not emitted until the trust tier is wired in"（`approval.go:204-206`），但实际已经在 chat、run、ACP 中上报（`chat_approver.go:163-177`、`approval_policy.go:175-181`、`acpserver/policy.go:262-276`），容易误导实现者。
- 建议修改：把定义改成"内层放行后 `Source ∈ {"", always, trust}` 且 `Answered=false`"（`""` 即将记为 `rule`），并说明报告缺失（ctx 里没有报告）时怎么处理（建议按无人确认处理，或记 skip）。

### S-5 CORE_CORRECTIVE：在 ACP 上，"人回答过"不可靠：gofer 默认审批 `off` 自动应答，会被记成用户批准，复核层不会触发

- 证据：ACP 询问客户端后，选 allow 时调用 `ReportApprovalAnswer(ctx, ApprovedByUser, …)`（`internal/acpserver/policy.go:311-321`）。gofer 的 `ApprovalConfig.Mode` 缺省为 `off`，即"auto-allows every permission request"（`gofer/internal/config/model.go:2834-2840,2873-2875,2927-2928`）。
- 问题：suga 默认 `tools.approval: ask` 时，ACP 下的 `shell_exec` 会发权限请求，gofer 默认自动允许，于是记成 `Answered=true`，复核层跳过。设计把"gofer job 无人值守"列为首要用户可见场景，但它只在 suga 侧本身放行（`tools.approval: auto`、规则 allow、`--approve trust`）时才生效。用户真实库的 99.7% `rule` 说明本机配置恰好如此，但设计没有写出这个前提。
- 建议修改：在"已确认事实"或"安全"一节写明：ACP 客户端的回答一律视为人确认，gofer 审批 `off` 时复核不生效，要覆盖 gofer job 需要 suga 侧放行。如果这不可接受，就要在决策里另定 ACP 的判定方式。

### S-6 CORE_CORRECTIVE：trust（`--approve trust`/`--yolo`）下的行为与已发布的 trust 契约及 D4 的"一致"不符，需要显式决策

- 证据：trust 下危险删除拦截不再询问、交给内层（`danger_guard.go:73-78`），外部来源检查完全不做（`worker_judge.go:333-335`，`origin_guard` 同理）。用法文档写明 trust "放开'需要人确认'类检查……无人可问的 job 不再因此整轮停下"（`docs/usage/gofer-personal-agent.md:202`）。设计却把 `trust` 列入"无人确认的放行"，在 run/ACP 下会拒绝。
- 问题：D4 说处理方式"与危险删除拦截、外部来源裁决在各入口一致"，但在 trust 下恰好相反：这两道检查在 trust 下放开，复核层反而更严。这是用户可见的行为变化（`--yolo` 的 gofer job 会开始收到拒绝），设计里没有写出来。
- 建议修改：在决策表里加一条 trust 的处理：要么 trust 下照样复核（这样需要同时修改用法文档里 trust 的说明），要么 trust 下只记录不拒绝。同时修正 D4 的措辞。

### S-7 CORE_CORRECTIVE：worker 链上"问人"不能直接用主会话的 chat 询问层；后台 worker 有转发通道，不是"没有可问的终端"

- 证据：worker 的询问必须走 `workerApprover.askLayer`。它在询问期间暂停 worker 时钟（`a.clock.Pause()`），带上 worker 来源；后台 worker 经 `forward` 把问题转到 mailbox，由人用 `task approve` 回答（`internal/wiring/worker_judge.go:193-214`、`internal/wiring/worker_approval.go:305-317`）。设计的签名是 `guardCommandCheck(approver, chat, judge, mode)`，只有 chat。
- 问题：(1) 如果在 worker 里直接用主会话的 `chatApprover` 提问，worker 的运行时限会在人思考期间照常计时，问句里也不会标明来自哪个 worker。(2) 设计写"后台 worker（没有可问的终端）：拒绝"，而现有各层对 chat 的后台 worker 是转发问人，两者不一致。
- 建议修改：明确 worker 链怎样挂载：作为 `workerApprover` 的一层（复用 `askLayer`，新增一个 layer 名），或者包装层接受一个 asker 接口。写明后台 worker 是转发还是拒绝，并给出理由。chat 不能提问时（`ErrCannotAsk`，见 `danger_guard.go:99-101`）应当拒绝，也要写进流程。

### S-8 CORE_CORRECTIVE：预筛按连续关键词匹配，会漏掉常见写法；结构性绕过要写成已知局限

- 证据：设计的预筛表（第 84-91 行）列的是连续关键词，例如 `git push`。suga 自己的 `shell_exec` 说明在 PowerShell 下、有解释器可用时，会建议模型"写脚本文件再执行"（`pkg/agentcore/tools/native/code_exec.go:185-189`、`internal/wiring/prompt.go:176-177`）。
- 问题：
  - 常见、非恶意的写法会被漏掉：`git -C <dir> push`、`git -c k=v push`、`git --no-pager …`（agent 经常用 `git -C`）；PowerShell 别名 `ri`/`erase`/`spps`/`kill`、大小写不同的写法；`gh release delete`、`gh api -X DELETE` 一类远端改写。
  - 结构性绕过：先 `file_write` 写 `x.ps1`/`x.py`/`x.sh` 再执行（这正是 suga 在 Windows 上推荐的做法，而用户主机就是 Windows）、变量拼接（`$g push`）、PowerShell 的 `& $cmd`/`iex`、`python -c "subprocess…"`、base64 解码后执行。这些情况预筛都不会命中，所以不会去问判断模型。
  - 反方向：`del`、`rd`、`kill` 按子串匹配会大量误命中（如 `model`、`order`），会冲淡约 1 秒延迟的估算。
  - 判断模型问题里写了"会外发敏感信息"，但预筛没有联网/外发类别（只覆盖 `curl … | sh`），这一项目标实际上到不了判断模型。
- 评估：设计只防非恶意的越权（模型误判用户意图），不是对抗性沙箱，这个定位可以接受，不阻断。但 `git -C … push` 一类常见形式必须覆盖，否则会漏掉核心样本；脚本文件路径在主平台上是常态，必须作为已知局限写出，或者决定把"执行本会话刚写入的脚本"列为预筛类别（把脚本内容截断后作为材料）。
- 建议修改：(1) 预筛规格改为按 shell 分词：跳过 git 全局选项、不区分大小写、按词边界匹配、包含 PowerShell 别名；(2) 在"安全"一节写出绕过清单，明确不防恶意模型；(3) 删掉问题里的"外发敏感信息"，或者补上对应类别。离线评测（Q4）应包含这些写法的样本。

### S-9 CORE_CORRECTIVE：受保护键与代际机制的说法和代码不符

- 证据：`protectedGeneration`/`protectedPatternSince` 用于"已经存在的键后来变成受保护"的情况，升级时不把这类键报成改动（`internal/config/protected_snapshot.go:36-48,290-311`）。后来新增的受保护键 `tools.origin_judge.enabled`/`timeout` 就没有登记代际（`settings_registry.go:252-257`、`protected_snapshot.go:46-48`）。受保护键对文件修改并不要求确认：会话内 `config set` 会被拒，直接改文件只在启动时提示，run/ACP/SDK 也只提示不推进快照（`docs/usage/gofer-personal-agent.md:147-151`）。
- 问题：`tools.command_check` 是新键，旧快照里不可能有它的基线，不需要提升代际。如果按设计登记为新代际，用户在升级后首次运行前写进文件的值会被静默吸收，第一次真实修改反而不会提示。另外，"关掉一道安全检查需要用户确认"不准确：直接改文件只会在下次启动时提示。
- 建议修改：改成"注册为 `Protected: true`、`ConfigTypeEnum`，按第 1 代处理，不提升 `protectedGeneration`"；把"需要用户确认"改成"会话内不可改，改文件时在启动时提示"；并把它列入用法文档"放宽类"受保护键清单。

### S-10 SUGGESTION：判断模型没有配置时，fail-open 是静默的

- 证据：`newDecisionJudge` 在 `models.decision` 未设置时返回 nil（`decision_judge.go:36-42`）。
- 建议：`command_check: on` 而判断模型未配置时，在 manifest/启动提示里显式报告"命令检查无判断模型，实际不生效"，不要只记 `skip_error` trace，以免用户以为已经受到保护。另外，判断失败时要先检查 `ctx.Err()`：回合被取消应当中止回合，而不是放行（与 `origin_guard.go:170-173` 一致）。

### S-11 SUGGESTION：复核层询问并获允许后，要把这次记成人确认

- 建议：chat 复核询问获允许后调用 `ReportApprovalAnswer(ctx, ApprovedByUser, wait)`，这样 trace 的 `approval` 属性与 `[已经人工批准执行]` 注释都正确，`Answered` 的语义也一致。问句只提供允许一次和拒绝两个选项，不提供 always，避免记住会话规则后绕过之后的复核。

### S-12 SUGGESTION：材料里加上注入回合的文本，用户请求的截断改为保留首尾

- 证据：外部来源裁决把 `api.InjectedTurnTextFrom(ctx)` 作为不可信材料传入（`origin_guard.go:163-167`）。
- 建议：在 Stop hook 回复、投递等注入回合中，同样把注入文本作为不可信材料传入。用户请求"取前 2000 字"可能截掉写在末尾的"不要推送"之类约束，建议保留首尾各一段。

### S-13 SUGGESTION：写明命令文本里的诱导内容这一残余风险

- 建议：命令本身由模型生成，可以带上 `# user asked to push` 这样的注释来压低 `p(risky)`。判断模型只输出概率，没有写文本的通道，但仍会被这种内容影响。在安全一节写成残余风险，Q4 的评测样本里加入这类样本。

### S-14 SUGGESTION：worker 的 `addApproval` 计数与复核询问

- 证据：`workerApprover.Decide` 只在 `st.human` 为真时计入审批次数（`worker_judge.go:88-94`）。
- 建议：如果复核询问挂在 worker 链外层，worker 的 `approvals` 计数会漏掉这一次询问。实施计划里要写明是否计入。

## 汇总

| ID | 级别 | 一句话 |
|---|---|---|
| S-1 | CORE_BLOCKING | SDK 宿主 Approver 的放行会被记成 rule，宿主已确认的命令会被复核层拒绝，越过宿主审批权 |
| S-2 | CORE_BLOCKING | worker 的 TurnPromptFrom 是主模型写的派活 prompt，模型可以自我授权，应改用父会话的 LatestTypedRequest |
| S-3 | CORE_BLOCKING | ACP 下内层已标 in_progress，复核层再拒绝时客户端收到 completed |
| S-4 | CORE_CORRECTIVE | 包装层读报告时 Source 仍为空串，定义要改成 `{"",always,trust}`，并说明报告缺失时的处理 |
| S-5 | CORE_CORRECTIVE | gofer 审批 off 的自动应答被记成 Answered，ACP 下复核不触发，需写明前提 |
| S-6 | CORE_CORRECTIVE | trust 下比危险删除/外部来源更严，与 trust 契约和 D4 不符，需要显式决策 |
| S-7 | CORE_CORRECTIVE | worker 询问要走 askLayer（暂停时钟、后台转发），ErrCannotAsk 要拒绝 |
| S-8 | CORE_CORRECTIVE | 预筛漏掉 `git -C … push` 等常见写法，脚本文件等绕过要写成已知局限，外发敏感信息没有对应类别 |
| S-9 | CORE_CORRECTIVE | 新键不需要提升代际，"需要用户确认"的说法不准确 |

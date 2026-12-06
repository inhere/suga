# 规格轴评审第 1 轮：用判断模型减少不必要的审批（chat 记忆写入）实施计划

- 评审对象：`docs/plans/2026-12-05-judge-fewer-approvals-plan.md`（Draft 0.1，commit `d9b8402c`）
- 对照：已批准设计 `docs/design/2026-12-05-judge-fewer-approvals-design.md`（0.3）；前置代码 `feat/nf`（`.worktrees/nf`，提交 `a9840364`）
- 轴：规格轴。看计划能否让实施者唯一、安全地实现设计；任务的文件、动作、验证、完成标准是否与代码事实一致、能否执行。
- 轮次：1
- 结论：**有条件通过，无 CORE_BLOCKING**。挂载方案在代码上成立，ACP/SDK/run/trust 不会被放宽。有 8 条 CORE_CORRECTIVE（P-1…P-8），需在计划 0.2 中改正：
  - 验证会漏掉 schema 测试；
  - `runtime.go` 会超过 1000 行上限；
  - `Bound()` 与“能否询问”不完全等价；
  - 判断模型从哪里构造没写；
  - 门控用例不好写，反向验证也区分不出来；
  - 容器内 worktree 不能用 git，并行任务的 worktree 安排也没写；
  - 设计条目追溯有缺口；
  - 内置 skill 文档漏改。

  另有 7 条 SUGGESTION。

## 代码事实核对（摘要）

| 核对项 | 结论 | 证据 |
|---|---|---|
| opts 字段 | 结构体名是 `Options`，不是计划写的 `RuntimeOptions`。`ChatMode`、`ApprovalMode`、`MemoryConfirm` 都在 | `internal/wiring/runtime.go:30,59,98,121` |
| 先后顺序 | 各步依次为：chat 分支设确认器（312）→ `trustMemoryConfirm`（332）→ `Open`。`Open` 内依次为：`rs`/`memPolicy`/`settings`（442、474–478）→ `newMemoryRuntime`（585）→ `origin`（640）→ `memHost.bind(runner, repo)`（867） | `runtime.go:312,332,442,474-478,584-585,640,867` |
| 在 `Open` 585 行包装 | 可行。在 `Open` 里，`opts.MemoryConfirm` 已经过 trust 包装，所以顺序是 judge(trust(chat))。非 trust 时 `trustMemoryConfirm` 原样返回（`approval_mode.go:80-85`），所以等于 judge(chat)。trust 时由门控条件排除；就算误包，内层也是全放行，不会放宽，只会多一次判断调用。之后 `memoryTaintedConfirm` 对 `judge` 落到 default 分支，原样返回（`memory_runtime.go:132-142`） | 同左 |
| 设计挂载点 vs 计划挂载点 | 设计写在 chat 分支（312）包装；计划改到 `Open`，因为 `memPolicy` 与 `settings` 要到 `Open` 里才有。这样可行，但 trust 的“整体替换”兜底不再适用，只能靠门控条件，见 S-1 | `runtime.go:332,478` |
| ACP/SDK 入口 | ACP 走 `wiring.Open`（`internal/cli/acp.go:93`），SDK 会话也走 `wiring.Open`（`pkg/sugasdk/session.go:98-102`），两处都不设 `ChatMode`。`OpenEmbeddedMemory` 不经过 `Open`，自己调 `memoryTaintedConfirm`（`internal/wiring/embed.go:24-49`） | 同左 |
| `BindableAsker` | 只在 `opts.Asker != nil && inputSource.terminal != nil` 时 Bind（`internal/chat/chat.go:478-480`）。`chatInputSource.Ask` 在 `terminal == nil` 或 `s.closed` 时返回 `ErrCannotAsk`（`internal/chat/ask.go:103-114`）。`closed` 由 `Close()`（`chat_input.go:672`）和退出时的 `DiscardQueued()`（`chat_input_delivery.go:158`，由 `chat.go:540` 的 defer 调用，它先于 `Bind(nil)` 执行）置位 | 见 P-3 |
| 事件 | `r.rec.record` 可用；会话 ID 与回合 ID 从 ctx 补齐（`internal/personal/observe.go:122-142`）。事件 kind 是自由字符串，`memory_write`/`memory_denied` 也没有在 store 中登记（`internal/personal/store/types.go:56-` 只列 host 常量）；`inspect trace` 不按 kind 过滤。**不需要登记**。另外已有 `Runner.RecordEvent(ctx, sessionID, HostEvent)` 可直接用（`observe.go:599-614`），见 S-3 | 同左 |
| T1 签名 | `decisionJudge.ask(ctx, state map[string]any, q llm.DecisionQuestion) (llm.DecisionAnswer, int, int, error)`（`decision_judge.go:68`）；`llm.DecisionQuestion{Type, Instructions, Options}`（`pkg/agentcore/llm/systemone.go:42-46`）；`judgecall.ValidateChoice(ans, options)`（`internal/judgecall/judgecall.go:131`）；`tauAllow` 在同包（`internal/originjudge/judge.go:94`）。T1 的签名够 T3 用 | 同左 |
| 照抄检查 | `FindIgnoringURLs(session, args map[string]any)` 支持 `[]string`（`pkg/agentcore/tools/origin.go:143,301`），nil origin 安全（`origin.go:166`）。会话键 `api.SessionIDFrom` 与 `personal.SessionIDFromContext` 由 `withObserveScope` 同时设置，值相同（`observe.go:49-52`） | 同左 |
| T2 受保护键 | `memory.write_tainted` 已是受保护键（`settings_registry.go:286`），枚举在 634–635 行，常量在 90–92 行；`protected_generation_test.go:21` 已列入。加枚举值不改代际，计划正确。`models.decision` 也是受保护键（`settings_registry.go:120`） | 同左 |
| T2 manifest | 只原样输出值（`internal/wiring/manifest.go:376`、`internal/cli/manifest.go:149`），不需要改代码 | 同左 |
| T4 假模型 | `fakellm` 没有 `/systemone` 路由。`ServeHTTP` 遇到没有 `messages` 的请求直接返回 400（`test/ptye2e/fakellm_test.go:373-392`），所以必须新增。System One 请求路径是 `<base_url>/systemone`（`systemone.go:27,130`）。把会话变成不可信，已有现成做法：`Mode: "memory"` + `memory.taint_tools: [shell_exec]`（`test/ptye2e/chat_memory_test.go:24-50`） | 见 S-4 |
| T4 Makefile | `smoke-go` 跑整个包（`Makefile:146-147`），**不需要改 Makefile** | 同左 |
| T6 | `internal/wiring/origin_judge_eval_test.go` 存在，build tag 是 `judgeeval`；`scripts/eval/originjudge/cases.json` 存在；`tmp/decide-eval/probe/run.ps1` 与 `tmp/suga-nb/mkwt.ps1` 都在 WP 根的 `tmp/` 下 | 同左 |

## 发现

### P-1 T2 漏了 schema 再生成，验证过滤也漏了 schema 测试

- 类别：MISSING_FUNCTION（验证缺口）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - schema 的枚举和说明来自注册表（`schema/config.schema.json:599-607`，含 `"ask","deny","allow"` 和说明原文）；
  - `TestConfigSchemaUpToDate`（`internal/config/*_test.go:25`）比对生成结果，`make schema` 负责再生成（`Makefile:150-151`）；
  - T2 同时改枚举和 `memory.write_tainted`、`models.decision` 两段说明，schema 必然过期；
  - T2 的文件清单没有 `schema/config.schema.json`，`-run 'MemoryWritePolicy|MemoryTainted|Registry|Protected'` 也不匹配 `TestConfigSchemaUpToDate`；
  - 设计“范围 1”明确列了 schema。
- 后果：T2 能“通过”，到 T7 全量测试才失败。
- 建议：
  - T2 文件加 `schema/config.schema.json`；
  - 动作加“`make schema` 再生成”；
  - 验证过滤加 `|ConfigSchema|ConfigJSONSchema`；
  - 完成标准加“schema 与注册表一致”。

### P-2 `runtime.go` 允许增加 15 行会超过 1000 行上限

- 类别：BUG（违反项目编码规范的硬约束）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - `internal/wiring/runtime.go` 现为 988 行（`feat/nf`）；
  - AGENTS.md 规定单个 Go 文件不超过 1000 行；
  - T3 完成标准写的是“增删不超过 15 行”。新增的 `Options` 内部字段带注释，加上 OpenCLI 赋值、`Open` 包装、`bindOrigin`，很容易超过 12 行。
- 建议：
  - 改为“`runtime.go` 净增 ≤ 8 行，且文件 ≤ 1000 行”；
  - `Options` 只加一个字段，类型定义在 `memory_judge.go`（如 `chatMemory *chatMemoryWiring`，内含 confirmer 和 asker），注释写在类型上；
  - 包装逻辑整体放进 `memory_judge.go` 的一个函数，如 `chatMemoryConfirmFor(opts, memPolicy, settings, host) MemoryConfirmFunc`，`runtime.go` 585 行只改一处调用；
  - 再加一行 `memHost.bindOrigin(origin)`。

### P-3 `Bound()` 不等于“能询问”：输入源 closed 时仍为 true

- 类别：SECURITY（非终端或不能询问时不放宽这条约束有缺口）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - 设计“总体方案 7”要求不能询问时不因判断放宽；
  - `chatInputSource.Ask` 除 `terminal == nil` 外，`s.closed` 时也返回 `ErrCannotAsk`（`internal/chat/ask.go:103-114`）；
  - `closed` 由 `Close()`（`chat_input.go:665-673`）和 `DiscardQueued()`（`chat_input_delivery.go:155-158`）置位；
  - 退出时的 defer 顺序是先 `DiscardQueued`（`chat.go:537-541`），后 `Bind(nil)`（`chat.go:480`）。这之间以及 Close 之后，`BindableAsker` 仍是绑定状态，但询问会失败；
  - 计划只写了 `Bound()` 返回是否绑定。在这段窗口里写入的记忆（如退出过程中还在跑的回合、空闲整理），会被判断直接放行，而现状是拒绝。
- 窗口很窄，但计划应写明语义，不能留给实施者猜。
- 建议（二选一，写进 T3）：
  - (a) 在 `tools` 包定义可选接口 `CanAsker{ CanAsk() bool }`。`BindableAsker.CanAsk()` 在已绑定时把调用转给内层；`chatAsker` 返回 `terminal != nil && !closed`（读锁）。判断前查这个结果；
  - (b) 保留 `Bound()`，在 `chat.go` 里把 `Bind(nil)` 提前到 `DiscardQueued` 和 `Close` 之前，并在计划里注明这样做的理由。
- 另需加用例：已绑定但内层 asker 返回 `ErrCannotAsk` 时，判断不放行；或者在计划里写明接受这个残余窗口，并经用户确认。

### P-4 判断模型的构造来源没写，可能误用外部来源裁决里的那份

- 类别：BUG（可能违背设计的“不受 `tools.origin_judge.enabled` 影响”）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - 设计“架构”写明“判断模型由 `newDecisionJudge(settings)` 单独构造，不依赖外部来源裁决是否开启”，“总体方案 6”写明不受 `tools.origin_judge.enabled` 影响；
  - 计划 T3 只写了 `memoryJudgeDeps{judge *decisionJudge …}`，没写从哪里来；
  - `runtime.go` 640 行附近已有 `newOriginJudge(...)`，其中的 `decision` 字段在 `origin_judge.enabled: false` 时整体为 nil（`internal/wiring/runtime_build.go:95-115`）。实施者很可能复用它。
- 建议：
  - T3 动作写明“在 585 行处以 `newDecisionJudge(settings)` 单独构造；`settings` 是 `Open` 474 行的 `rs.models`”；
  - 用例加“`tools.origin_judge.enabled: false` + `judge` 时仍调用判断模型”，反向验证改成复用 `originJudge.decision` 后，这条用例要失败；
  - 追溯表补这一条（见 P-7）。

### P-5 门控用例的写法没给出，“去掉 ChatMode 条件”的反向验证区分不出来

- 类别：MISSING_FUNCTION（验证不可执行或不能区分）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - 门控在 `Open` 里，用例要么走 `OpenCLI` 或 `Open` 整体装配，要么测一个独立函数；计划两种都没定；
  - “用假判断记录调用次数”在装配层没法注入，因为 `decisionJudge` 由配置构造（`decision_judge.go:38-62`）；
  - 计划的挂载条件里有“chat 确认器存在”，而确认器字段只在 OpenCLI 的 chat 分支设置。所以去掉 `opts.ChatMode` 条件后，ACP 和 SDK 仍因字段为 nil 而不包装，门控用例不会失败，反向验证证明不了任何东西。
- 建议（二选一）：
  - (a) 门控做成纯函数，如 P-2 的 `chatMemoryConfirmFor`，接收 `opts`、`policy` 和判断工厂，单测直接用表格覆盖 chat/acp/sdk/run × trust/非 trust × ask/judge；
  - (b) 装配级用例照 `TestTrustThroughAssembly`（`approval_mode_test.go:292-330`）的做法：`OpenCLI`/`Open` + httptest 假 System One（`providers.x.models.y.type: systemone`，`models.decision` 指向它）统计请求数。
- 反向验证改为“去掉 `ApprovalMode != trust`”和“去掉 chat 确认器存在的判断，同时让 ACP 用例传入非 nil 字段”这类真能触发失败的改法；或者删掉“去掉 ChatMode”这一项，并说明门控只靠这个字段。

### P-6 容器内 worktree 不能用 git；并行任务的 worktree、分支、执行位置没写

- 类别：MISSING_FUNCTION（任务不可执行）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - 主机建的 worktree，`.git` 写的是 Windows 路径（`.worktrees/nf/.git` 内容为 `gitdir: D:/work/...`），容器里 `git -C .worktrees/nf status` 报 `fatal: not a git repository`（本次实测）；
  - 计划要求 T1、T3 由 sonnet 子 agent“在 worktree 内提交”，反向验证也要临时改代码再还原，但没写容器里怎么提交和还原；
  - 计划只建一个 `jf` worktree，却写了“各任务在 worktree 分支独立提交……合入 `feat/jf`”，T1/T2、T4/T5/T6 又是并行，由不同执行者（容器子 agent、主机 suga job、我）同时改同一 worktree。这正是共用 index 的风险（工作区记忆“并行 agent 共用 index”）；
  - suga job 在主机运行，各任务的验证命令却是 bash 写法（`TMPDIR=/tmp/sgotmp GOWORK=off go test`），Windows 主机上不能照抄。
- 建议：
  - 写明每个任务的 worktree 和分支名，以及创建命令（如 `mkwt.ps1 -Name jf-t1 -Branch feat/jf-t1 -Base feat/jf`），或者明确改为在 `jf` 中串行执行；
  - 写明容器子 agent 怎么提交：经主机 `gofer job --runner local` 执行 `git -C <worktree> commit`，或用指定的 `--git-dir`/`--work-tree` 参数（不 export，不在同一命令里跑测试）；
  - 写明每个任务的验证在哪个 runner 跑，主机用的命令写成主机写法；
  - 验证命令里的 `cd inhere-tools/suga/.worktrees/jf` 写明是相对 WP 根，或改用容器绝对路径。

### P-7 追溯表与验证漏了设计里的几条

- 类别：MISSING_FUNCTION
- 处置：**CORE_CORRECTIVE**
- 证据：设计中下列要求在计划里没有对应的用例或追溯行：
  - 照抄检查用 `FindIgnoringURLs`，覆盖 `Title`、`Summary`、`Body`、`AppliesWhen` 四项，查完整正文而不是送判断的前 2000 字；本会话允许过的片段也算命中（`Remembered`，`origin.go:149-159`）。计划 T3 只写了“照抄 → 调 ask”；
  - 不受 `tools.origin_judge.enabled` 影响（见 P-4）；
  - 材料来源：用户请求取 `api.TurnPromptFrom`（注入回合已在 personal 层换成最近一条手打的请求，`internal/personal/turn_prompt.go:30-36`），注入正文取 `api.InjectedTurnTextFrom`。T3 没写从 ctx 取哪两个值；
  - 绑定前直接询问（host 未绑定）。T3 写了，但追溯表和用例清单里没有。
- 建议：
  - T3 动作写明 args 的组装（`map[string]any{"title","summary","body","applies_when": op.AppliesWhen}`）以及取两个 ctx 值的函数；
  - 用例加“只在 `AppliesWhen` 中照抄”“照抄内容里只有 URL 不算命中”“已允许片段仍询问”“未绑定直接询问”；
  - 追溯表逐条补上。

### P-8 内置 skill 文档列出了 `write_tainted` 的取值，T5 没覆盖

- 类别：MISSING_FUNCTION（用户与模型可见的说明会不同步）
- 处置：**CORE_CORRECTIVE**
- 证据：
  - `skills/suga-guide/SKILL.md:128`（`memory.write_tainted: ask|deny|allow`，并要求“放宽前先跟用户说明影响”）；
  - `skills/suga-guide/references/config.md:259`（取值表）；
  - 这两份随二进制内置发布，模型据此回答配置问题；
  - T5 的文件清单与 grep 验证都没有包括它们。
- 建议：T5 文件和 grep 验证加这两个文件，写明 `judge` 只在 chat 非 trust 下生效，以及残余风险。

## SUGGESTION

### S-1 写明挂载点与设计不同，以及 trust 兜底的变化

- 计划把挂载从设计写的 chat 分支（312 行）移到 `Open`（585 行），原因是 `memPolicy` 和 `settings` 要到 `Open` 里才有。
- 建议在 T3 写明这一偏差与理由。
- 还应写明：trust 档由门控条件排除；即使误包，内层也是全放行，只会多一次判断调用，不会放宽（`approval_mode.go:80-85`）。

### S-2 T1 与 T3 中 `MemoryGate` 参数顺序不一致

- T1 写 `MemoryGate(action string, alwaysAllowed, copyHit bool)`，T3 写 `MemoryGate(always, action, copyHit)`。
- 建议统一。
- 另外，T3 流程把 `MemoryGate` 放在 `Bound()` 检查之前，而 `copyHit` 要先查 origin。建议写明顺序：取 session → always → action → copyHit → 能否询问 → 判断。

### S-3 记事件可直接用 `Runner.RecordEvent`

- `Runner.RecordEvent(ctx, "", HostEvent{Kind: "memory_judge", Name: action, Attrs: …})` 已能写任意 kind，`SessionID` 为空时由 ctx 补齐（`internal/personal/observe.go:599-614,122-134`）。
- 可以不在 `internal/personal` 新增 `RecordMemoryJudge`；CAP-04 也漏列了这个候选。
- 如果保留新方法，应在 Capability 表说明为什么不复用。

### S-4 T4 场景写法

- 让会话变为不可信，建议复用 `Mode: "memory"` + `memory.taint_tools: [shell_exec]`（`chat_memory_test.go:24-50`）。这种不可信不写入 `ExternalOrigin`，allow 路径不会被照抄命中干扰。
- 不要写成“读一次 MCP/假外部内容”这种含糊说法。
- System One 端点建议放到新文件 `test/ptye2e/fakellm_systemone_test.go`，`ServeHTTP` 只加一行路由（按 `r.URL.Path == "/systemone"` 判断，必须在解码 `messages` 之前），`fakellm_test.go` 已有 887 行。
- 配置写法：`ProviderExtra` 加 `models.<name>.type: systemone`，顶层加 `models.decision`。
- T4 文件清单里的 `Makefile` 可以删掉：`smoke-go` 跑整个包。

### S-5 “不能询问”与“host 未绑定”时的 trace 结论

- 设计要求每次判断（含跳过）记一条事件，但计划的结论集合里没有这两种情形。
- 建议增加 `skip_cannot_ask`，或写明不记事件。

### S-6 T6 评测器必须走生产函数

- 建议写明评测器调用 `originjudge.MemoryDecisionState`、`MemoryDecisionQuestion`、`FromMemoryDecision` 和 `decisionJudge.ask`，与生产路径一致，不另写提示词或阈值。
- build tag 直接写 `judgeeval`。
- 环境变量沿用 `JUDGE_EVAL_CASES` 和 `JUDGE_EVAL_REPEAT=3`。

### S-7 T7 的细节

- 写明各命令在哪个目录、哪个 runner 跑：合并前在 `feat/jf` worktree，还是合并后在 main。
- “CHANGELOG 已发布小节与 v0.63.0 一致”写成可执行的命令，例如比对 `git show v0.63.0:CHANGELOG.md` 与当前文件中未发布小节以下的部分。
- 写明 `feat/nf` 的 worktree 和分支是否一并清理。

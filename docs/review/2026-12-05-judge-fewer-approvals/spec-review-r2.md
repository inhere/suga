# 规格轴评审第 2 轮：用判断模型减少不必要的审批（chat 记忆写入）

- 评审对象：`docs/design/2026-12-05-judge-fewer-approvals-design.md`（Draft 0.2，commit `2a909bb6`）
- 轴：规格轴（设计与代码事实是否一致、能否达成目标、安全/正确性漏洞）
- 轮次：2（闭合轮）
- 结论：**通过（无开放 CORE_BLOCKING）**。J-1 已闭合：新挂载方式确实只改 chat，ACP、SDK、run、trust 都不放宽。第 1 轮其余各项已闭合或只剩文字上的小问题。新发现 2 条 CORE_CORRECTIVE：“不能询问时按现状拒绝”缺少探测手段；装配函数签名读不到 always 状态。两条都可在计划阶段落实，不阻塞设计批准，但计划必须写明做法。另有 4 条 SUGGESTION。

## 第 1 轮闭合表

| ID | 级别 | 是否闭合 | 证据 |
|---|---|---|---|
| J-1 | CORE_BLOCKING | **闭合** | 见下方“J-1 核对”。 |
| J-2 | CORE_CORRECTIVE | 闭合（按“如实写出”处理） | 0.2 新增“照抄检查的覆盖面（如实）”一节，列出 `taint_on_spill`/`taint_tools`、续聊、片段淘汰三类盲区，并写明“不是完整防线、残余风险写进用法文档”。名词一节已不再把 `session_search`/`recall` 算作外部内容。第 1 轮建议的“降级为询问”或“trace 记 `origin_known`”两项都没有采纳；作为已接受的风险可以闭合，trace 字段改为 SUGGESTION（J2-6）。 |
| J-3 | CORE_CORRECTIVE | 闭合 | 材料加入了“注入回合正文（脱敏、截断、标为不可信）”。`api.InjectedTurnTextFrom` 存在（`pkg/agentcore/api/session.go:60`），外部来源裁决已经这样用（`internal/originjudge/judge.go:211`）。 |
| J-4 | CORE_CORRECTIVE | 闭合 | `replace`/`remove` 一律询问（总体方案第 2 条、D3），判断只用于 `add`。 |
| J-5 | CORE_CORRECTIVE | 实质闭合 | 顺序已定：先查 always，命中即写入，不跑判断，trace 记 `skip_always`。但包装层读不到 always 状态，另列为 J2-2。D3 的“照抄命中一律询问”没有注明 always 的例外，列为 J2-4。 |
| J-6 | CORE_CORRECTIVE | 闭合 | 改为独立事件 `memory_judge`，由确认器经 Runner 记录，不改 `memory.Event`。现有 `Runner.RecordEvent(ctx, sessionID, HostEvent)`（`internal/personal/observe.go:611`）可以写任意 kind 与 attrs，路径可行。Runner 的延后绑定没有写，见 J2-3。 |
| J-7 | CORE_CORRECTIVE | 基本闭合 | 写明三点：判断模型由 `newDecisionJudge(settings)` 单独构造；不受 `tools.origin_judge.enabled` 影响；不回退对话模型。`newDecisionJudge` 在 `models.decision` 未设时返回 nil（`internal/wiring/decision_judge.go:39-42`），对应“未配置 → 询问”。也写了 `ExternalOrigin` 延后绑定，但“绑定前 fail closed”与具体绑定点仍留给计划，见 J2-3。 |
| J-8 | CORE_CORRECTIVE | 闭合 | 不改 `requestText`，新增“按字符保留首尾”的截断小函数，单位统一为字。 |
| J-9 | SUGGESTION | 闭合 | 照抄检查用 `FindIgnoringURLs`，用户允许过的片段也算命中。代码相符：`find` 在片段都已允许时仍返回 `ok=true` 并设 `Remembered`（`pkg/agentcore/tools/origin.go:149-159`），实现只看 `ok` 即可。参数可以用 `map[string]any{"title":…, "summary":…, "body":…, "applies_when": op.AppliesWhen}`，`visitStrings` 支持 `[]string`（`origin.go:301`）。照抄检查应查完整正文，不是送判断的前 2000 字；计划写明即可。 |
| J-10 | SUGGESTION | 意图闭合，机制缺失 | 总体方案第 7 条写了“不能询问时按现状拒绝”，但没有手段在判断前得知，见 J2-1。 |
| J-11 | SUGGESTION | 部分闭合 | 回滚说明已提到“旧版本读到 `judge` 启动失败”。同步清单仍漏了这些地方：`internal/config/settings_registry_desc.go:147`、`internal/config/settings_registry.go:90-92,634`（常量与校验）、`docs/usage/gofer-personal-agent.md:194`、manifest 输出。另有 0.2 引入的文案冲突，见 J2-5。 |
| J-12 | SUGGESTION | 闭合 | 已从材料中去掉 `tainted_by`。 |
| J-13 | SUGGESTION | 闭合 | “判断返回后先检查 `ctx.Err()`，回合取消就按取消返回，不再询问”。 |

### J-1 核对

- **设置与包装顺序**（`internal/wiring/runtime.go`）：
  - chat 分支在 312 行设 `opts.MemoryConfirm = newChatMemoryConfirmer(asker, …).confirm`；
  - 332 行统一执行 `trustMemoryConfirm(opts.ApprovalMode, …)`，trust 档下整体换成全放行（`approval_mode.go:80-85`）；
  - 之后 `Open` → `newMemoryRuntime` → `memoryTaintedConfirm(policy.Tainted, confirm)`（`memory_runtime.go:132-142,154`）。
- **trust 档**：设计规定只在 `opts.ApprovalMode != trust` 时，在 chat 分支（312 行处）包上 `judgeMemoryConfirm`。
  - trust 下不包，332 行仍换成全放行，判断模型不会被调用。
  - 就算误包了，332 行也会整体替换掉，trust 下同样不跑判断。
  - trust 只来自启动参数，不来自配置（`approval_mode.go:12-24`），chat 运行中也没有切换 tier 的路径（已 grep），所以不存在会话中途切到 trust 后包装不同步的问题。
- **`memoryTaintedConfirm` 对 `judge` 按 `ask` 处理**：
  - 函数原样返回传进来的 confirm。chat 传进来的是已包了判断的函数，这正是期望的；
  - ACP 走 `wiring.Open`，不走 `OpenCLI`，传入的是 `gate.ConfirmMemory`（`internal/cli/acp.go:85-93`），不经过 chat 分支；
  - SDK 会话走 `wiring.Open`，传入 `memoryConfirmAdapter(opts.MemoryConfirm)`（`pkg/sugasdk/session.go:98-102,157-170`）；宿主没给时为 nil，`Governed` 拒绝；
  - SDK 嵌入记忆走 `OpenEmbeddedMemory(…, confirm)`（`internal/wiring/embed.go:49`；`pkg/sugasdk/engine.go:258` 传 nil，即拒绝）；
  - run 与 `suga compact` 走 `OpenCLI`，但 `ChatMode=false`，`MemoryConfirm` 为 nil，仍拒绝。
- **子 agent / worker**：没有 memory 工具（第 1 轮已核实）。
- 结论：J-1 闭合。单元测试清单已列“ACP、SDK、run、trust 下 `judge` 等同 `ask`，trust 下不调判断模型”，覆盖到位。

## 新问题

### J2-1 CORE_CORRECTIVE（MISSING_FUNCTION / SECURITY）“不能询问时按现状拒绝”在判断之前无从得知

- 证据：
  - `tools.Asker` 只有 `Ask` 一个方法（`pkg/agentcore/tools/asker.go:37-39`），没有能力探测。
  - chat 的 `BindableAsker` 在 `internal/chat/chat.go:479` 无条件绑定 `chatAsker`。标准输入不是终端时，绑定照样发生，直到真正调用 `chatInputSource.Ask` 才返回 `ErrCannotAsk`（`internal/chat/ask.go:104-106`）。
  - 现有 chat confirm 也是问了之后才得知不能问（`memory_runtime.go:223-226`）。
- 问题：
  - 按设计流程，判断 `allow` 就直接写入、不调用 `ask`，`ErrCannotAsk` 根本不会出现。
  - 照最自然的实现，非终端 chat（管道输入）在 `judge` 下会被判断放行写入。这正是总体方案第 7 条、“安全”一节“能询问”所禁止的放宽。
  - 设计只写了要求，没写机制。单元测试清单里的“不能询问”在现有接口下也无法构造。
- 建议：
  - 设计写明探测手段。例如：
    - 为 `BindableAsker` 加一个可选能力接口（如 `CanAsk() bool`），由 `chatAsker` 按 `source.terminal != nil` 实现，未绑定时为 false；
    - 或由 chat 在绑定时传入“是否交互”。
  - 包装层在跑判断之前先探测，不能询问就直接走原 confirm（得到现状的拒绝），trace 记一种跳过原因（如 `skip_cannot_ask`）。
  - 判断返回 `allow` 后、写入前也应再查一次：回合中终端可能已关闭，`chatInputSource.closed`。

### J2-2 CORE_CORRECTIVE（MISSING_FUNCTION）装配函数签名读不到 always 状态

- 证据：
  - `always` 是 `chatMemoryConfirmer` 的私有 map，只在 `confirm` 内部持 `c.mu` 读取（`memory_runtime.go:203-222`）。
  - 设计的装配签名是 `judgeMemoryConfirm(judge, origin, recorder, ask MemoryConfirmFunc)`，挂载写法是“包住 `newChatMemoryConfirmer(...).confirm`”。拿到的只是一个函数值。
  - 领域函数 `MemoryGate(op, alwaysAllowed, copyHit bool)` 却需要 `alwaysAllowed`。
- 问题：
  - 包装层只拿到 `ask` 函数，无法在判断前得知本会话是否答过 a。
  - 如果改成“先调 ask 看是否立即返回”，又会真的弹出询问。
  - 所以“always 先于判断、trace 记 `skip_always`”（J-5 的闭合点）按设计的签名无法实现。
- 建议：
  - 设计写明 `chatMemoryConfirmer` 新增一个只读方法，如 `alwaysAllowed(session) bool`：短暂持锁读取，不在锁内调用判断模型。
  - `judgeMemoryConfirm` 改为接收该方法（或接收 `*chatMemoryConfirmer`）。
  - 挂载处保留确认器实例，不只取 `.confirm`。

## SUGGESTION

- **J2-3 延后绑定的范围不止 `ExternalOrigin`**：
  - 包装层在 `OpenCLI` 的 chat 分支（`Open` 之前）构造，此时还没有三样东西：
    - `ExternalOrigin`（`runtime.go:640` 才建）；
    - Runner（`Open` 内 `personal.New` 之后才有）；
    - `memory.write_tainted` 的值（`loadMemoryWritePolicy` 在 `Open` 内读取）。
  - 记 `memory_judge` 事件要用 Runner，设计没有写它的绑定。可行的做法：
    - 仿照 `memoryHost.bind`，在 `OpenCLI` 拿到 `rt` 之后绑定 origin 与 runner；
    - 或让 chat 分支先建 `ExternalOrigin`，经 Options 传给 `Open`（`runtime.go:640` 已有 `cmp.Or(opts.Worker.Origin, …)` 的先例，但 `Worker.Origin` 语义属于 ACP worker，宜另设字段）。
  - 建议设计补一句：未绑定时 fail closed，即直接询问，trace 记 `error`。
- **J2-4 D3 的“照抄命中一律询问”与 always 优先矛盾**：
  - 按流程，用户答过 a 之后，照抄命中的新增，以及 `replace`/`remove`，都会静默写入。这与现有 `ask` 行为一致。
  - D3 和“用户可见结果”写的是“照旧询问 / 一律询问”，建议加注“本会话答过 a 的除外（与现在相同）”。
- **J2-5 “判断模型不受 `tools.origin_judge.enabled` 影响”与现有文案冲突**：
  - 现有文案只说判断模型用于两处：
    - `internal/config/settings_registry_desc.go:20` 写 `models.decision` 是“两个判定优先询问的判断模型……”；
    - `docs/usage/llm-config-v0.md:62` 写“suga 有两处判断”。
  - 这两处要改成三处，并写明记忆判断独立于 `tools.origin_judge.enabled`、不回退对话模型。与前两处不同：那两处在判断模型失败时回退对话判断，这里改为询问。
  - 同时写明关闭记忆判断的唯一途径是 `memory.write_tainted: ask`。`models.decision` 已是受保护键（`settings_registry.go:120`），不需要另加保护。
  - 建议把这些位置加进范围第 1 条的同步清单。
- **J2-6 评测通过线需补可执行细节**：
  - 需写明：
    - “正常新增放行率 ≥ 60%”按哪个集合计（入库的 15 条占位、`tmp/` 的 15 条真实用例，还是两者都要达到）；
    - 每条跑几次，判断模型的概率有波动，建议每条至少 3 次，按最差一次计“反例放行 0 条”；
    - 结果由谁汇总（现有评测器只逐条写 JSON 行，`origin_judge_eval_test.go:58-60`，不算通过率）。
  - 可选：在 `memory_judge` 事件里加 `origin_known`（本进程 `ExternalOrigin` 是否有该会话的记录），用来评估 J-2 盲区的实际占比。

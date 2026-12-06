# 规格轴评审第 2 轮（闭合轮）：用判断模型减少不必要的审批（chat 记忆写入）实施计划

- 评审对象：`docs/plans/2026-12-05-judge-fewer-approvals-plan.md`（Draft 0.2，commit `d83d3f28`）
- 对照：已批准设计 `docs/design/2026-12-05-judge-fewer-approvals-design.md`（0.3）；第 1 轮报告 `spec-review.md`（P-1…P-8）；前置代码 `feat/nf`（`.worktrees/nf`，`a9840364`）
- 轴：规格轴
- 轮次：2
- 结论：**PASS（无 CORE_BLOCKING）**。P-1…P-8 均已闭合。新发现 1 条 CORE_CORRECTIVE（P2-1：判断模型为 nil 时的 typed-nil 陷阱，以及构造函数写法自相矛盾），另有 6 条 SUGGESTION。P2-1 只需在 T3 补一句约束和一个用例，可在批准前顺手改，不必再评一轮。

## 第 1 轮闭合表

| ID | 是否闭合 | 证据 |
|---|---|---|
| P-1 schema | 闭合 | T2 文件清单已有 `schema/config.schema.json`，动作中有 `make schema`，验证过滤含 `ConfigSchemaUpToDate`。`internal/config/schema_test.go:25` 有 `TestConfigSchemaUpToDate`；`Makefile:150-151` 的 `schema` 目标就是 `-update-schema` 跑这个测试。完成标准写了 schema 枚举含 `judge`。 |
| P-2 runtime.go 行数 | 闭合（有条件，见 P2-2） | `runtime.go` 在 `feat/nf` 上现为 988 行；上限是净增 ≤8 行、总行数 ≤1000，并设了 fail-closed（超限先移到 `memory_judge.go`）。逐处估算：`Options` 加字段（含注释）1–2 行；chat 分支（312 行）把确认器存进变量再赋给新字段，+2 行；`Open` 585 行包装；`bindOrigin` +1 行。585 行如果写成一次 helper 调用，约 +1 行，合计约 6 行，可以做到。如果按 T3“挂载”的字面写法在 `runtime.go` 里写 `if memoryJudgeEnabled(...) { 构造 deps; 包装 }`，加上注释约 +5 行，合计约 10 行，会超出。所以这个上限现实，但前提是挂载逻辑写成 `memory_judge.go` 的一个函数。 |
| P-3 能否询问 | 闭合 | `internal/chat/ask.go:103-114` 中返回 `ErrCannotAsk` 的只有两处：`s.terminal == nil`（104，无锁读；`terminal` 构造后不变）和 `s.closed`（111，在 `s.mu` 下读）。全仓非测试代码没有其他 `ErrCannotAsk` 来源。`BindableAsker` 未绑定时也返回 `ErrCannotAsk`（`pkg/agentcore/tools/asker.go`），已由“未绑定为 false”覆盖。`chatAsker` 持有 `source *chatInputSource`（`ask.go:28-32`）；`closed` 的注释写明 guarded by `mu`（`chat_input.go:128`），`CanAsk` 加 `s.mu` 读就够了。`Ask` 的加锁顺序是先 `askMu` 后 `mu`；`CanAsk` 只拿 `mu`、不嵌套，包装层也不在持锁时调用它，不会死锁。`rt.Asker` 只在 `chat.go:479` 绑定 `chatAsker`，没有其他 `Bind` 调用方。判断后复查 `CanAsk` 关掉了 `DiscardQueued` 到 `Bind(nil)` 之间的窗口。`enterRawLocked` 出错时返回的是普通 error，不是 `ErrCannotAsk`，属于终端故障，不在“不能询问”语义内，不影响闭合。用例中“无终端、已关闭”可写：`terminal` 是 `*lineedit.Terminal`，测试可以给一个非 nil 的零值。 |
| P-4 判断模型来源 | 闭合（写法见 P2-1） | T3 已写明单独构造、不复用 `newOriginJudge` 的 `decision`（`runtime_build.go:95-115`，`origin_judge.enabled:false` 时整体为 nil），不看开关；追溯表有这一行；装配级计数用例覆盖了 `enabled:false`。 |
| P-5 门控用例 | 闭合 | `memoryJudgeEnabled(chatMode, approval, tainted, haveConfirmer)` 是纯函数，表格测试可以直接写；去掉 trust 条件，“trust → false”那一行会失败。装配级用例可以照 `TestTrustThroughAssembly`（`approval_mode_test.go:292-330`）写：`OpenCLI{ChatMode:true}` 后 `rt.Asker.Bind(scriptedAsker)`，再 `rt.tools.ExecuteTool`。`Runner.SessionTainted` 在观测作用域里没有会话、或会话不存在时 fail closed，返回 true（`internal/personal/memory.go:79-94`），所以不用跑真实回合就能触发 Confirm。`scriptedAsker` 不实现 `AskProbe`，按计划会被视为“能询问”，判断会真的跑到 httptest。“去掉 chatMode 条件后表格失败”有一个前提：该行的 `haveConfirmer` 必须为 true，见 P2-3。 |
| P-6 worktree 与 git | 闭合 | 已实测：主仓库 `.git/worktrees/` 下现在只有 `nf`；`gitdir` = `D:/work/inhere/my-tools-dev/inhere-tools/suga/.worktrees/nf/.git`，`commondir` = `../..`（相对路径，容器内能解析）。在 `.worktrees/nf` 中运行 `git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git/worktrees/nf --work-tree=. status --short` 退出 0、输出干净，`log` 正确显示 `a9840364`，所以计划给 `jf` 用的写法可行。`tmp/suga-nb/mkwt.ps1` 支持 `-Name/-Branch/-Base`。计划已改为在单个 worktree 中顺序执行，执行者、运行目录、提交方（suga job 在主机提交）都写明了。注意：`--work-tree=.` 要求在 worktree 根目录下运行，计划已写明。 |
| P-7 追溯与用例 | 闭合 | T1 写明了两个 ctx 来源；`MemoryCopyArgs` 由四个字段组成，正文用全文；T3 用例有四个字段各一例、正文超过 2000 字时后段仍能命中、已放行片段、host 未绑定；追溯表补了 5 行。`FindIgnoringURLs(session, map[string]any) (OriginHit, bool)` 支持 `[]string`（`origin.go:143,301`），`Remembered` 片段也返回 true（`origin.go:149-159`），与计划一致。第 1 轮建议的“只有 URL 不算命中”用例没有加，但这是直接复用的行为，不影响闭合。 |
| P-8 内置 skill | 闭合 | T5 文件清单和 grep 都加了 `skills/suga-guide/SKILL.md`（128 行）与 `references/config.md`（259 行），并跑 `./skills/...` 的嵌入测试（`skills/embed_test.go` 存在）。 |

## 新问题

### P2-1 判断模型为 nil 时的 typed-nil 陷阱；构造函数写法自相矛盾

- 类别：BUG
- 处置：**CORE_CORRECTIVE**
- 证据：
  - T3 定义 `memoryJudgeDeps.judge` 为接口 `memoryDecider`，流程里写“judge 为 nil → 记 error 后 ask”。
  - `newDecisionJudge`（`decision_judge.go:39-42`）和 `cachedDecisionJudge`（`decide_judge_cache.go:27-30`）在 `models.decision` 未配置时都返回 `(*decisionJudge)(nil)`。
  - 如果直接写 `memoryJudgeDeps{judge: newDecisionJudge(settings)}`，接口值不是 nil，`d.judge == nil` 判断失效。随后 `(*decisionJudge)(nil).ask` 解引用 `d.client` 会 panic，被工具层 `recover` 后变成写入失败，而不是询问。
  - 结果是：配了 `judge`、没配 `models.decision` 时，用户永远不会被询问，记忆写不进去，违反完成定义 2 与设计“总体方案 6”。
  - 计划中“judge 为 nil”的单测用的是假实现，直接传未类型化的 nil，测不到这个问题；装配级用例只覆盖“`models.decision` 已配置”。
  - 另外，T3 写的是“用 `newDecisionJudge(settings)`（经 `newDecisionJudgeFn`，即 feat/nf 的缓存）”，两个函数是不同的东西：`newDecisionJudgeFn` 在 `decide.go:29-31` 中注明是 Decide 的测试接缝。
- 建议：
  - T3 写明只调一个函数（建议直接用 `cachedDecisionJudge`，或 `newDecisionJudge`，二选一），并且返回值非 nil 时才赋给接口字段，例如 `if dj := ...; dj != nil { deps.judge = dj }`；
  - 装配级用例加一条：`judge` + `models.decision` 未配置 → 不 panic、走询问（`scriptedAsker` 收到 1 个问题），trace 为 `error`。

### P2-2 净增 ≤8 行要求挂载写成一个函数调用

- 处置：SUGGESTION
- 估算见 P-2 闭合行。建议 T3 的“挂载”写明：`runtime.go` 585 行只把 `opts.MemoryConfirm` 换成 `memory_judge.go` 中一个函数的返回值，例如 `chatMemoryConfirm(opts, memPolicy.Tainted, settings, memHost)`。门控、deps 组装和 P2-1 的 nil 处理都放在这个函数里，这样也方便测试。

### P2-3 门控表格的每一行只变一个条件

- 处置：SUGGESTION
- “ACP/SDK/run（chatMode=false）”这一行必须同时设置 `haveConfirmer=true`、`approval` 非 trust、`tainted=judge`；“无确认器”这一行则 `chatMode=true`。否则去掉 chatMode 条件后，结果仍被 `haveConfirmer=false` 压成假，反向验证不会失败（这正是第 1 轮 P-5 指出的问题）。建议在 T3 写明“每一行只有一个条件取否”。

### P2-4 `MemoryGate` 签名与设计不同，计划应注明

- 处置：SUGGESTION
- 设计（架构节）写的是 `MemoryGate(op, alwaysAllowed, copyHit bool) Step`，计划改成 `MemoryGate(alwaysAllowed bool, action string, canAsk, copyHit bool) (MemoryStep, string)`：把“能否询问”从包装层移进了领域判定，并新增了 trace 结论 `skip_noask`（设计的结论集合中没有）。语义上与设计“总体方案 7”一致，几种情形最终都走询问，顺序变化只影响 trace 标签。建议在 T1 加一句“与设计签名的差异及理由”，避免实施或审查时把它当成偏离。

### P2-5 跳过路径与判断后不能询问时的事件写法

- 处置：SUGGESTION
- T3 流程第 3 步只写了“Write → 返回 nil；Ask → 调 ask”，没有写这两步要用 `MemoryGate` 返回的 trace 结论记一条事件。设计“总体方案 8”要求包括跳过在内的每次判断都记录。
- 判断放行、但复查 `CanAsk` 为假时，计划写的是“记 ask/error”，没有明确选哪个。
- 建议写明：先记事件再返回；后一种情形记 `skip_noask`（并附 `p`），或者单独用一个结论，以免 trace 显示判断结论为 ask、实际却是拒绝。

### P2-6 nil 安全与作用域字符串

- 处置：SUGGESTION
- `BindableAsker.CanAsk` 的接收者为 nil 时应返回 false，与 `Ask` 的 nil 处理一致（`asker.go`）。
- `chatAsker` 在现有测试中有 `source == nil` 的写法（`ask_worker_test.go:26`）。`CanAsk` 遇到 `source == nil` 应返回 false，不要 panic。
- `MemoryInput.Scope` 是 string，而 `memory.Scope` 是 `{Kind, Key}`。建议写明只取 `Kind`：project 的 `Key` 可能带本机路径，会被发到外部判断模型；即使要带上，也要经过 `redact`。

## 已核对、无问题

- `Options` 单字段方案：可行，有先例（未导出字段 `approvalSnapshot`，`runtime.go:144`）。ACP、SDK 与 `run` 不设置这个字段，`Open` 中的门控又同时检查 `ChatMode` 与非 trust，所以不会误包。在 trust 下，`trustMemoryConfirm` 已把内层换成全放行（第 1 轮已核实）。
- `RecordEvent(ctx, session, HostEvent{...})`：签名与字段吻合（`observe.go:602-614`）。`session` 为空时由 ctx 的观测作用域补齐，`TurnID` 也从 ctx 补；记录时用 `WithoutCancel`，回合取消后事件仍会写入。`Duration` 是 `time.Duration`，存储时转成毫秒。
- `FindIgnoringURLs` 参数形式：`MemoryCopyArgs` 返回的 `map[string]any` 含 `[]string`，`visitStrings` 支持（`origin.go:301`）。`copyHit` 取返回值中的 bool。
- 判断后再查 `CanAsk`：位置正确，即判断结果为 allow 之后、返回 nil 之前。与 `ctx.Err()` 检查的先后顺序也合理（先看取消）。
- `alwaysAllowed` 加锁读：`chatMemoryConfirmer.confirm` 询问期间一直持有 `c.mu`（`memory_runtime.go:216-243`）。包装层先调 `alwaysAllowed`（拿锁后放锁），再调 `ask`，两者不嵌套，不会死锁；并发写入时只是 `alwaysAllowed` 等前一个问题答完，可以接受。
- `ActionAdd` 的值是 `"add"`（`pkg/agentcore/memory/types.go:138`），与 `MemoryGate` 中的字符串比较一致。

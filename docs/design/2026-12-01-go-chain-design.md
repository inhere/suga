<!-- template_id: design; template_version: 1.2.0 -->
# chat `:go` 持续推回与判定小修 设计

> 状态：Draft 0.3 / 已批准（2026-12-01）；issue `suga-7gij`（主）、`suga-rir2`、`suga-7fux`、`suga-dlzl`

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：在 chat 里输入一次 `:go`，模型会被一直推着做下去，直到计划做完、模型提问、连续没有进展、用户介入或推满 10 次为止。同批修三个判定小问题：外部来源裁决的输出上限、判定模型单独的思考档位、`run --injected` 的请求被当作可信用户请求。
- scope freeze：`:go` 开启的推回链（D1–D4）；`originjudge` 输出上限（D5）；配置 `models.judge_thinking`（D6）；判定所用的用户请求（D7）。顺带修一处同路径缺陷：auto 推回出口不检查判定期间的 Tab 排队（SF7，待确认③）。除此之外不改 `:nudge auto`，不改规则判定，不改 ACP 与 run 的推回次数。
- 受影响项目：仅 suga。gofer 派的 job 走 run，只受 D5–D7 影响（行为更正）；xhen 不受影响。
- 暴露度：Full。可核实事实：suga 有公开 tag（最新 v0.60.0），gofer 以 `-a suga` 经 run 使用它；D5–D7 触及外部来源裁决（审批路径 `internal/wiring/origin_guard.go`）与判定的可信输入。不改存储格式和公开包接口。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）；第 2 轮后生成 `review-ledger.json`。第 2 轮仍有 `CORE_BLOCKING` 时不自动开第 3 轮，交用户三选一（再评一轮 / scope-reset / 接受风险）。报告放 `docs/review/2026-12-01-go-chain/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-01 | Claude | 初稿 |
| 0.2 | 2026-12-01 | Claude | 第 1 轮修订：计划须属于本条链才判完成（SF1）；进展改为“完成步数增加或改过计划，无计划时有成功的工具调用”（SF2）；判定结果分 done/wait/error 三种停止码（SF3）；停止码细分并由单一出口判定与记录（SF4、SF6、SG5）；一次性“开链”标记（SF5）；出口重查排队（SF7）；有待处理投递/通知/扣下消息时停链（SF8）；D7 复用 `turnPrompt`（SF9、SG4、SF20）；`models.judge_thinking` 设为受保护键（SF11、SG2）；回合中改 `:nudge` 停链（SF15）；`:go 文字` 作追加不替换请求（SF16）；拒绝工具时停链（SF19）；personal 新增导出列入架构（SG3）；验证与反向验证补齐（SG6、SF13、SF14）；暴露度事实与治理声明（SG1、SG7、SG8）；Hops 表述更正（SF17）；配置校验分支（SF18） |
| 0.3 | 2026-12-01 | Claude | 第 2 轮纠正（未复核）：扣下的 session 消息不计 `pending`（R2-1）；`stopReq` 原子、开链清零、只认改了模式的 `:nudge`（R2-2）；进展基线每回合在出口重取、只比较步骤（R2-3、R2-9）；`nudgeDecide` 预判只决定问不问判定，出口终判并只在出口更新计数（R2-4）；开链计数统一（R2-5）；拒绝条件改读 `RunResult.DeniedTools`，措辞改“被审批拒绝”（SG12、R2-6）；`pending` 取值（R2-7）；`EmptyFinal` 归 `cut`（R2-8）；SIGINT 与二次 Ctrl-C 的记录（R2-12）；已知残余（R2-10、R2-11）；auto 出口排队检查列入待确认③（SG10）；⑱与反向验证补齐（SG13）；路径行号更正（SG11） |

第 1 轮处理（报告 `docs/review/2026-12-01-go-chain/`）：

| 发现 | 处理 |
|---|---|
| SF1（CORE_BLOCKING） | D1、D3：开链时记下计划快照；只有“开链时计划有未完成步骤”或“链上改过计划”时，计划才算本条链的，才参与推回内容、进展与 `plan_done` |
| SF2 | 名词“进展” |
| SF3 | D2、D3：判定的 done / wait / error 各有停止码 |
| SF4、SG5 | D3：停止码细分；`RunInputRequired` 按 `asks` |
| SF5 | D1：`goOpening` 一次性标记 |
| SF6 | D4：链的推/停只在 `runOneTurn` 的推回出口一处决定并记录 |
| SF7 | D4：出口条件加“无 Tab 排队”，auto 与链共用 |
| SF8 | D3：主循环有待处理的投递、任务通知或扣下的 session 消息时停链（`pending`）；Stop hook 回复照原设计并入推回回合 |
| SF9、SG4、SF20 | D7：导出 `turnPrompt` 的“最近一条键盘请求”部分为 `(*Runner).LatestTypedRequest`，run 注入回合与 chat 链共用，`--resume` 后同样有值 |
| SF10 | 非本批引入（插话混合与扣下消息并入键盘请求是现状），另立 issue，见待确认事项 |
| SF11、SG2 | D6：`Protected: true`；安全段补审批路径分析 |
| SF12 | D2 注明默认规则下第 2 项多半不触发；假模型识别 `[继续]` 列入验证 |
| SF13、SF14、SG6 | 验证、反向验证补齐 |
| SF15 | D3：回合中改 `:nudge` 模式即在本回合结束后停链（`user`） |
| SF16 | D7：`:go 文字` 作为追加附在原请求之后，不替换 |
| SF17 | 安全第 1 条更正：推回回合 hops 为 0（与键盘回合相同） |
| SF18 | D6：设置读取器显式加分支；判定无模型可用（`ok=false`）时本键无作用 |
| SF19 | D3：本回合有被用户拒绝的工具调用时停链（`denied`） |
| SG1、SG7、SG8 | 治理声明、暴露度事实、F9 拆分 |
| SG3 | 架构表补 personal 导出 |
| SG9 | D2 写明判定的开关条件；链分支放在 `nudgeDecide` 的 off 返回之前 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

suga-7gij：会话 sg_rnk9s6nru2gf 里，`:go` 推回后模型干了 3.5 分钟，又以“现在写 T6 的 handler 与路由。”停下，用户还得再敲一次。用户 2026-12-01：“`:go` 只推回一次……跟我每次输‘继续’有什么区别，这个指令没有意义”；随后确认语义：“`:go` 语义同意，上限 10 次”。确认的语义是：推回后的回合正常结束且仍有证据时自动再推；停止条件为计划全部完成、问句结尾、连续 2 次推回计划无进展、插话/排队/Esc、达到 10 次。

同批小修（用户 2026-12-01：“带上几个小 issue 一起处理”）：

- suga-rir2：stall 判定评测发现带思考的判定模型把 300 token 的输出上限全用在思考上、回复为空（69 次中 35 次）。stall 判定已改为 2048（7fdd574a），外部来源裁决（`originjudge`）共用 `models.judge`，仍是 300。
- suga-7fux：`models.judge` 只写模型名，思考档位只能在 `providers.<id>.models.<name>.thinking` 改，会连带影响该模型的其他用途（主模型、子 agent）。用户希望判定模型思考开最低。
- suga-dlzl：`suga run --injected` 的提示文字不是人写的，却作为“用户请求（可信）”交给 stall 判定。

用户可见结果：

1. `:go`（带不带文字都一样）开一条推回链，模型做完或卡住前不用再敲。
2. 链停下时显示一行原因，trace 可查。
3. 配了带思考的 `models.judge` 时，外部来源裁决不会因为思考占满上限而失效；可以只给判定模型降低思考档位。

## 名词

- 推回链（go 链）：从一次 `:go` 开始的一串推回回合；链在 D3 的任一停止条件成立时结束。
- 本链计划：开链时计划仍有未完成步骤，或链上的回合改过计划（计划条目内容与开链快照不同）；否则视为没有计划（旧任务留下的已完成计划不算）。
- 进展：一个链上回合结束时，与上一回合出口取的快照（第一回合为开链快照）比较：有本链计划则“已完成步数增加，或步骤列表（只看步骤，不看说明文字）有变化”；没有本链计划则“本回合至少有一次成功的工具调用”。
- 判定：stall 判定（suga-anus，`internal/stalljudge`）。

## 范围与非目标

非目标：

- `:nudge auto` 的上限与推回条件（promise 2 次、unverified_write 与 plan_open 合计 1 次）。go 链与 auto 是两件事：auto 是“自动帮我推一两次”，go 链是用户明确要求“一直推”。唯一例外是出口补查 Tab 排队（待确认③）。
- run 的推回（gofer job 不受 D1–D4 影响）。
- 进展的语义理解（不让模型判断“有没有进展”）。
- 跨进程保留 go 链（chat 退出即结束）。
- suga-s618（单行收尾、out tokens 远大于正文）：缺调试日志，另行处理。
- SF10：插话混合与扣下 session 消息并入键盘请求时的可信标记（现状问题，另立 issue）。

## 已确认事实与规范

事实（2026-12-01 摸底，main `28c10f3c`）：

- F1 `:go` 在 `internal/chat/chat_go.go` 的 `goTurn`：不带文字时按“证据 → 计划步骤 → 通用继续”选一段推回文字，记 `pushed` 事件，标 `chainKeyboard=true`、`nextPush=true`；带文字时原文作 `Prompt`，附注进 `SystemContext`。两种都只开一个回合。
- F2 回合结束的判定在 `chat_nudge.go` 的 `nudgeDecide`：off 模式第一行返回；取规则证据，auto 下经 `decideAutoPush` 选要推的证据；规则没东西可推时，auto 下再问 stall 判定。推回由 `autoPushTurn` 返回 `steerTurn{push: true}`，经 `runTurn` 的续跑出口执行，出口条件 `autoPushGate`（无插话、正常完成、未取消、未退出；不查 Tab 排队）。
- F3 `beginNudgeTurn`（`chat_go.go:132`）：推回回合延续所属链；injected 回合把链标为非键盘；其余回合（键盘、Tab 排队、插话留下的、带文字 `:go`）一律开新键盘链并清空计数。
- F4 计划：`OpenPlanSteps` 在没有计划与计划已完成时都返回空（`nudge.go:235`）；`latestPlan` 读会话最新一条计划条目，不区分任务（`segment_handoff.go:134`）。成功的工具调用来自未导出的 `turnToolCalls`（`nudge.go:255`）；被审批拒绝的调用记为另一类事件，不在其中，回合结果 `RunResult.DeniedTools`（`runner.go:388`）列出它们（含权限规则、外部来源裁决与用户的拒绝）。问句判断 `personal.NudgeAsks`。
- F5 stall 判定 `(*Runner).StallFinding(ctx, sessionID, result, StallInput{UserRequest, Pushed}) (*NudgeFinding, bool)`：结构筛查要求 promise 分桶已推 < 2（`nudge_stall.go:128`），且 `agents.nudge` 与 `agents.nudge_judge` 都开；返回值不区分 done、wait 与失败。判定提示词把 `UserRequest` 放在“用户请求（可信）”段（`stalljudge/judge.go` 的 `buildPrompt`），空时写“未知”。
- F6 run 调判定时把 `--prompt` 原文作为 `UserRequest`（`internal/cli/nudge.go:61`），不看 `--injected`；chat 用 `nudge.request`（进程内记录，`--resume` 后为空）。
- F7 `originjudge` 的输出上限 300（`internal/originjudge/judge.go:41`），经 `judgecall.Call` 发出；外部来源裁决属于审批路径（`internal/wiring/origin_guard.go`），失败时退回普通筛查。
- F8 判定模型选择 `judgeModelSpec`（`internal/wiring/runtime_build.go:157`）：有 `models.judge` 用它（思考档位跟模型自身设置）；否则用 compact 或主模型并固定 `minimal`；无可用模型时 `ok=false`。`models.judge` 与 `tools.origin_judge.*` 是受保护键（`settings_registry.go:113,240-244`）。
- F9 代码事实：OpenAI 兼容路径只发 `max_tokens` 与 `reasoning_effort`（`pkg/agentcore/llm/openai.go:268`、`internal/config/thinking.go` 的 `reasoningEffort`），档位原样转发。协议事实（未在仓库内核实）：OpenAI 兼容的 `max_tokens` 同时限制思考与正文；Anthropic 的 `budget_tokens` 须小于 `max_tokens`；command-code 接受 `off|low|medium|high|xhigh|max`（出自 `thinking.go` 注释）。
- F10 `turnPrompt`（`internal/personal/turn_prompt.go:30`）：注入回合取会话里最近一条非注入的用户请求（读存储、去掉 rewind 掉的条目），外部来源裁决已在用。
- F11 推回回合的 hops 为 0（`chat_turn.go:253`，只有 session 消息开的回合非 0）。

规范：沿用 `docs/design/2026-11-30-chat-go-nudge-design.md` 的 L1–L5（分层、单文件 ≤1000 行、goutil assert、ptye2e 验证与反向验证、三项目分工）。`chat_go.go` 现为 375 行，链逻辑放新文件 `chat_go_chain.go`。

## 总体方案

1. chat 加一个 go 链状态：`:go` 开链，每个链上回合结束时在推回出口一处决定“再推”或“停下”（D2–D4）。推回仍走现有续跑出口，不另写循环。
2. `originjudge` 上限改 2048（D5）。
3. 新配置 `models.judge_thinking`（受保护），作用于两个判定（D6）。
4. 判定的用户请求统一取“最近一条键盘请求”（D7）。

## 架构

| 位置 | 内容 |
|---|---|
| `internal/chat/chat_go_chain.go`（新） | go 链状态（`goOpening`、`active`、`pushes`、`stalls`、计划快照、原子的 `stopReq`）、`decideGoStep`、停止原因码与停止行 |
| `internal/chat/chat_go.go` | `goTurn` 置 `goOpening`；`beginNudgeTurn` 消费它；回合中 `:nudge` 改模式时置 `stopReq` |
| `internal/chat/chat_nudge.go` | `nudgeDecide` 在链上时（off 返回之前）改走链分支 |
| `internal/chat/chat_turn.go` | 推回出口统一调用链的推/停决定；出口条件加 Tab 排队 |
| `internal/personal/nudge.go` | 导出 `(*Runner).PlanSnapshot(ctx, sessionID) PlanSnapshot`（原始条目、未完成与已完成步数、有无计划）；导出 `(*Runner).TurnToolOK(ctx, sessionID, turnID) int`（成功的工具调用数；被拒调用读 `RunResult.DeniedTools`）；`RecordNudgeStop(ctx, rec, sessionID, reason, pushes)` 写 `action=go_stopped` |
| `internal/personal/nudge_stall.go` | `StallInput.IgnoreQuota`；新增 `StallVerdict`，`StallFinding` 之外导出 `StallJudge(ctx, …) (StallVerdict)` 返回 decision（continue/done/wait/error/skipped）与证据；`StallFinding` 改为调用它，行为不变 |
| `internal/personal/turn_prompt.go` | 导出 `(*Runner).LatestTypedRequest(ctx, sessionID) string`，`turnPrompt` 的注入分支改为调用它 |
| `internal/originjudge/judge.go` | 上限 2048 |
| `internal/config/providers.go`、`settings_registry*.go` | `models.judge_thinking`（受保护、读取器显式分支） |
| `internal/wiring/runtime_build.go` | `judgeModelSpec` 应用 `models.judge_thinking` |
| `internal/cli/nudge.go`、`run.go` | 注入 run 的判定请求 |
| i18n catalog、README、CHANGELOG | 停止行文案、配置说明 |

## 关键流程

```text
:go [文字] ──goOpening──► 回合开始（beginNudgeTurn：开链，记计划快照，pushes=不带文字 1/带文字 0，stalls=0，stopReq 清零）
   ▲                                   │
   │                                   ▼ 回合结束（推回出口，唯一决定点）
   │                      D3 停止条件？── 是 ──► 停止行 + go_stopped，结束链
   │                                   │ 否
   │                                   ▼
   └── 推回回合（pushes+1）◄── D2 推回内容（规则证据 / 本链计划步骤 / 判定 continue）
                                       │ 判定 done/wait/error 或都没有
                                       ▼
                                 停（对应原因码）
```

## 决策

### D1 开链

- 从提示符输入的 `:go`（不论是否带文字）开了回合时，`goTurn` 置一次性标记 `goOpening`；`beginNudgeTurn` 看到它就开链并清掉它：`active=true`、`stalls=0`、`stopReq` 清零、记下计划快照（`PlanSnapshot`）；`pushes` 不带文字时为 1（第一回合本身是一次推回），带文字时为 0。其他键盘回合（键盘输入、Tab 排队、插话留下的回合）开新键盘链时结束现有 go 链（`user`）。
- 带文字的 `:go` 第一回合仍是用户请求（injected=false，F1 不变）；之后的推回回合 injected。
- `stopReq` 是原子值，由输入 goroutine 在回合中执行的 `:nudge <参数>` 真正改变了模式时置位（只显示模式或非法参数不置位）；链在出口读到它即停（`user`）。
- 链上的推回不受 `:nudge` 分桶上限约束，只受 D3 的 10 次上限约束。
- `:nudge off` 或 `agents.nudge off` 时开链：规则与判定不跑，只用本链计划步骤（D2 第 2 项）。
- 回合进行中输入 `:go` 仍退回输入行（原设计 D1，不变）。

### D2 推回内容

链上回合结束且 D3 的前置条件都不成立时，按顺序取第一项非空的：

1. 规则证据（`NudgeFindings`，不经分桶过滤）→ `NudgePrompt(证据)`。默认规则下有未完成步骤时 `plan_open` 总会命中，所以第 2 项多半走不到；它覆盖关掉规则的情形。
2. 本链计划的未完成步骤 → `goPlanPrompt(步骤)`（现有文字）。
3. stall 判定（`StallJudge`，`IgnoreQuota=true`；其余筛查照旧，需要 `agents.nudge` 与 `agents.nudge_judge` 都开、模式不是 off）→ `continue` 时用 `NudgePrompt([判定证据])`；`done`、`wait`、`error`、`skipped`（筛查不通过）分别停（D3）。

每次推回照旧记 `pushed` 事件并显示一行 `⚠ <证据> · :go 继续中（第 N/10 次）`。

### D3 停止条件与原因码

在推回出口按顺序检查，第一条成立即停：

| 顺序 | 条件 | 原因码 |
|---|---|---|
| 1 | 回合被取消（Esc、Ctrl-C）或 chat 正在退出 | `cancelled`（退出时不显示） |
| 2 | 回合失败 | `failed` |
| 3 | 回合被截断、WrapUp、yielded 或 `EmptyFinal` | `cut` |
| 4 | 有插话留下的回合、Tab 排队的消息，或回合中改过 `:nudge` 模式 | `user` |
| 5 | 主循环有待处理的投递（`len(source.deliveries) > 0`），或无回合在跑时等着的任务通知（`taskWake != nil` 且有通知） | `pending` |
| 6 | 本回合有被审批拒绝的工具调用（`RunResult.DeniedTools` 非空） | `denied` |
| 7 | 最终答复以问句结尾，或回合以 `RunInputRequired` 结束 | `asks` |
| 8 | 有本链计划且未完成步数为 0 | `plan_done` |
| 9 | 已推满 10 次 | `limit` |
| 10 | 连续 2 个链上回合无进展 | `no_progress` |
| 11 | D2 判定 `done` / `wait` / `error`、`skipped` 或三项都没有 | `judge_done` / `judge_wait` / `judge_error` / `done` |

- 有进展的回合把 `stalls` 归零；每个回合在出口重取计划快照，作为下一回合的进展基线。`no_progress` 在 D2 之前检查，避免无进展时还去问判定。
- 扣下的 session 消息不计入 `pending`：推回回合本就不取它们（原设计 D2），它们照旧等用户的下一个键盘回合；计入会让每条链推一次就停。
- `pending`：链停下后主循环照常处理这些投递与通知；它们开的回合不再续推。Stop hook 的回复照原设计（chat-go-nudge D2）并入推回回合，不停链。

### D4 唯一决定点与记录

- 推回与停止只在 `runOneTurn` 的推回出口决定一次。判定必须在 `nudgeDecide` 里跑（此时 Esc 还能取消它）：`nudgeDecide` 用与出口相同的纯函数 `goStopCode(材料)` 预判 D3 第 2–10 条，只用来决定要不要问判定，不改任何链状态；出口在已知“是否取消、有无插话或排队、是否退出”之后调用 `decideGoStep` 终判，返回“推回内容”或“停止码”，`pushes`、`stalls` 与快照只在这里更新一次。
- SIGINT（`chat_turn.go:395-402`）与二次 Ctrl-C（`:459-464`）在出口之前返回：这两条路径结束链并记 `go_stopped`（`cancelled`），不显示停止行。auto 的出口条件同时加上“无 Tab 排队”（SF7，修现状缺陷）。
- 停止时显示一行 `⏹ :go 已停止：<原因>`（i18n 中英各一条，每个码一条），`plan_done`、`judge_done`、`done` 用普通提示色，其余用警告色；trace 记一条 `nudge` 事件 `action=go_stopped`，attrs `reason`、`pushes`。每条链至多记一次。
- 链停止后，同一回合链里 auto 不再推；用户下一次键盘输入开新链时 auto 恢复。

### D5 外部来源裁决的输出上限

`originjudge` 的 `maxOutputTokens` 从 300 改为 2048，注释与 stall 判定一致。OpenAI 兼容路径无法单独限制思考（F9），因此用“提高上限 + 可降低思考档位（D6）”处理。空回复仍按失败处理，失败退回普通筛查，不放行。

### D6 `models.judge_thinking`

- 新配置键，取值同 `ThinkingLevels`；在设置注册表登记为 `Protected: true`（与 `models.judge`、`tools.origin_judge.*` 同组），设置读取器加显式分支校验（现有按 `.thinking` 后缀的匹配覆盖不到它）。
- 设置后覆盖判定所用模型的思考档位：`models.judge` 有值时作用于它；否则覆盖回退路径固定的 `minimal`。两个判定都用；不影响该模型的其他用途。没有可用判定模型（`ok=false`）时本键无作用。未设置时行为不变。
- README 与配置说明写明各 provider 接受的档位不同（command-code 无 `minimal`，写 `off` 或 `low`）；不支持的档位由 provider 返回错误，判定按失败处理。

### D7 判定的用户请求

- 导出 `(*Runner).LatestTypedRequest(ctx, sessionID) string`：即 `turnPrompt` 现有的注入分支（最近一条非注入、未被 rewind 的用户请求），`turnPrompt` 改为调用它，不另写筛选。
- run：`--injected` 时交给 stall 判定的请求改为 `LatestTypedRequest`；非注入 run 不变。
- chat：`nudge.request` 为空（如 `--resume` 后）时用 `LatestTypedRequest`。
- `:go 文字`：不替换 `nudge.request`，判定请求为“原请求 + 换行 + `（用户追加：<文字>）`”；原请求为空时只用追加文字。

## 安全、数据、运维与回滚

1. go 链只能由键盘 `:go` 开启（投递、hook 回复、任务通知都不是命令，`chat.go:647`）。链上推回不超过 10 次；插话、排队、改 `:nudge`、Esc、Ctrl-C、拒绝工具都会停链；有待处理的投递或通知时让出。推回回合的 hops 为 0，与键盘回合相同（F11）。
2. 链上推回不受分桶约束，但每次推回仍需要证据（规则、本链计划或判定 continue），并有“连续 2 次无进展”停止。成本上限：10 个推回回合加每回合至多一次判定（20 秒超时）。
3. 审批路径：D5 只提高输出上限，失败仍退回普通筛查；D6 只能降低或提高判定思考档位，且为受保护键（会话内的模型不能改）；D7 收紧判定的可信输入。
4. 新增 trace 动作 `go_stopped`；不改存储格式（事件 attrs 是自由字段）。
5. 回滚：revert 本批提交。`models.judge_thinking` 删除后成为未知键，CHANGELOG 写明。

## 验证

- 单测：
  - `internal/chat`：`decideGoStep` 的推回顺序与不受分桶限制；D3 每个原因码各一例；`stalls` 的累计与归零、每回合重取基线、只改说明文字不算进展；预判不改状态、计数只在出口更新一次；SF1 场景（开链时旧计划已完成→视为无计划，不判 `plan_done`）；链上改计划算进展；无计划时以成功工具调用计进展；`goOpening` 与 Tab 排队/插话回合的区分；`go_stopped` 每链只记一次；链停止后 auto 不再推；`:nudge off` 下只用计划步骤；出口重查 Tab 排队（auto 与链）。
  - `internal/personal`：`IgnoreQuota` 只绕过分桶；`StallJudge` 的五种结果；`LatestTypedRequest` 与 `turnPrompt` 结果一致；`PlanSnapshot`、`TurnToolOK`。
  - `internal/originjudge`：上限 2048。
  - `internal/config`、`internal/wiring`：`models.judge_thinking` 的读取、非法值、受保护、对 `models.judge` 与回退路径的覆盖、不影响主模型档位。
  - `internal/cli`：`--injected` 时判定收到 `LatestTypedRequest`，非注入时收到原文。
- 端到端（`test/ptye2e`；假模型新增“推回回合按顺序完成计划步骤”模式，并识别 `[继续]` 前缀）：
  - ⑬ 3 步计划，每个推回回合完成一步：`:go` 后自动推两次，显示 `plan_done` 停止行，trace 有一条 `go_stopped`。
  - ⑭ 假模型不改计划：推两次后以 `no_progress` 停止。
  - ⑮ 推回回合中 Tab 排队：链以 `user` 停止，排队消息运行后不再推。
  - ⑯ 12 步计划、每回合完成一步：第 10 次推回后以 `limit` 停止。
  - ⑰ 会话里已有一份完成的旧计划，新任务 `:go`：不以 `plan_done` 停在第一回合（SF1）。
  - ⑱ 推回回合里的工具调用被人工审批拒绝：链以 `denied` 停止。
- 反向验证（确认对应断言失败，输出无 `[build failed]`）：去掉 10 次上限（⑯）；去掉无进展停止（⑭）；去掉计划完成停止（⑬）；排队不结束链（⑮）；不区分本链计划（⑰）；问句不停（`asks` 单测）；`IgnoreQuota` 同时跳过其他筛查（personal 单测）；`go_stopped` 记两次（chat 单测）；`--injected` 仍传原文（cli 单测）；`judgeModelSpec` 忽略 `models.judge_thinking`（wiring 单测）；`originjudge` 上限改回 300（originjudge 单测）；去掉 `denied` 检查（⑱）；`models.judge_thinking` 去掉受保护标记（config 单测）；auto 出口去掉排队检查（chat 单测）；扣下的 session 消息计入 `pending`（chat 单测）；`stopReq` 开链不清零（chat 单测）。
- 真实 provider：用 chat 跑一次带计划的 `:go`（伪终端 job），确认推回多次并以停止行结束；`models.judge_thinking: off` 下用 command-code 判定模型跑一轮 stall 评测 holdout，记录耗时与空回复数。做不到时在交付说明中写明。

## 待确认事项

- 无阻断项。语义由用户 2026-12-01 确认（“`:go` 语义同意，上限 10 次”）；小 issue 由用户“带上几个小 issue 一起处理”纳入。
- 对用户语义的两处细化，请在批准时确认：①“计划无进展”放宽为“完成步数增加或改过计划”（一步跨两个回合不算停）；②新增停止条件 `pending`、`denied`、`judge_*`（评审指出的漏洞，均为“停得更早”的方向）。
- ③ auto 推回出口补查 Tab 排队（SF7）：这是 auto 现有的缺陷（判定期间按 Tab 排队的消息会被多推一轮压后），与链共用同一出口一起修。
- SF10 另立 issue（suga-c6v2），不在本批。
- 已知残余：出口检查之后、下一推回回合开始读输入之前按下的 Tab 或插话会落到下一推回回合，链多推一回合（auto 现状相同，R2-11）；`:go 文字` 的追加在多次 `:go` 后会累积，`--resume` 后 `LatestTypedRequest` 取到的可能是追加文字（R2-10）。

## 结论与人工计划 Gate

- 结论：go 链是用户明确开启的有界循环，每次推回都要有证据，停止条件覆盖完成、提问、无进展、用户介入、外部消息与上限；三个小修只收紧或修正判定，不扩大推回面。
- 人工 Gate：请用户批准本设计 0.3，再写实施计划；推送、发版另行授权。批准时披露：第 2 轮两轴均 PASS（无开放 CORE_BLOCKING）；0.3 的纠正（修订记录 0.3 行）未复核；仪式成本两轮两轴，数字见 ledger 校验输出。

批准记录：2026-12-01 用户原话“批准设计 0.3，写实施计划”，回应的批准请求披露了第 2 轮两轴 PASS、0.3 纠正未复核、仪式成本（两轮，报告 780 行，设计 237 行）与待确认三点（进展放宽、新增停止条件、auto 出口补查 Tab 排队）。批准授权写实施计划，不授权实施。

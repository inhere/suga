# 第 1 轮评审：spec 轴（对抗性）

- 评审对象：`docs/design/2026-12-01-go-chain-design.md` Draft 0.1（提交 `28c10f3c`）
- 轴：spec（设计能否在现有代码上按写的实现；状态转换、竞态、停止条件完备性、可信边界、验证有效性）
- 方法：逐条对照 main `28c10f3c` 的代码阅读核实；未运行测试。
- 结论：**BLOCKED**（1 项 CORE_BLOCKING）

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| SF1 | CORE_BLOCKING（BUG） | `plan_done` 用会话“最新计划”判断，旧任务留下的已完成计划会让新任务的 go 链在第一回合就以“计划已完成”停下 |
| SF2 | CORE_CORRECTIVE | “进展”只看未完成步数减少；模型边做边加步骤、或一步跨多个回合时会被误判为无进展 |
| SF3 | CORE_CORRECTIVE | 判定失败/超时/`wait` 都落成 D2“三项都没有”，链显示“已做完”（普通色），与事实不符 |
| SF4 | CORE_CORRECTIVE | WrapUp/截断/空答复的停止原因码不明确，且计划步骤来源不会自行过滤这些回合 |
| SF5 | CORE_CORRECTIVE | 带文字 `:go` 的开链与 `beginNudgeTurn` 的键盘分支冲突，设计未定义“待开链”状态与其消费点 |
| SF6 | CORE_CORRECTIVE | `go_stopped` 的判定与记录位置未落到 `autoPushGate` 之后，取消/插话竞态下会重复或错记原因 |
| SF7 | CORE_CORRECTIVE | 判定之后、回合结束前的 Tab 排队不会被出口门检查，链多推一轮，排队消息被延后 |
| SF8 | CORE_CORRECTIVE | 10 次推回下投递、任务通知、session 消息与 Stop hook 回复被整条链压住；上游只按 3 次论证过 |
| SF9 | CORE_CORRECTIVE | D7 新写 `LastTypedRequest`，与已有的 `turnPrompt`（外部来源裁决在用）语义不同，属重复实现 |
| SF10 | CORE_CORRECTIVE | D7 的可信边界在 chat 侧与存储侧仍有缺口（混合来源插话、扣下的 session 消息并入键盘请求） |
| SF11 | CORE_CORRECTIVE | D6 不设受保护键的理由与 `Protected` 的定义不符；降低思考档位会影响安全裁决的质量 |
| SF12 | SUGGESTION | 默认规则下 D2 第 2 项（计划步骤）基本不可达，单测与 ⑬–⑯ 的推回文字要按规则证据写 |
| SF13 | SUGGESTION | ⑬/⑯ 需要新的假模型模式（推回回合按序完成计划步骤），现有 `gonudge` 推回回合不调工具 |
| SF14 | SUGGESTION | 反向验证没有覆盖 SF1、`asks`、`IgnoreQuota` 只绕分桶、`user` 竞态等关键断言 |
| SF15 | SUGGESTION | 没有不打断当前回合就结束链的手段；`:nudge off` 反而让链继续（只用计划步骤） |
| SF16 | SUGGESTION | 带文字 `:go` 的原文成为判定的“用户请求”，“:go 继续做完”这类文字会替换掉真正的任务 |
| SF17 | SUGGESTION | “推回回合继承 Hops”与代码不符（推回回合的 hops 是 0）；键盘链下无害，但文字应改 |
| SF18 | SUGGESTION | D6 的 enum 校验按 `.thinking` 后缀匹配，`models.judge_thinking` 匹配不到，需显式加分支 |
| SF19 | SUGGESTION | 用户在审批中拒绝工具后链仍推回，模型可能反复请求同一操作 |
| SF20 | SUGGESTION | chat 侧 `nudge.request` 在 `--resume` 后为空，判定拿到“未知”；可回落到存储里的最近请求 |

## 详细发现

### SF1 CORE_BLOCKING（BUG）：旧的已完成计划让 go 链立刻以 `plan_done` 停下

失败场景：会话早些时候做过一个带计划的任务，计划全部 `completed`。之后用户在同一会话开始新任务（模型没建新计划），模型以“现在写 handler 与路由。”停下，用户输入 `:go`。第一推回回合结束时，D3 按顺序检查：“有计划且未完成步数为 0”成立（读到的是旧计划），链以 `plan_done` 停止，D2 的规则证据（promise）根本没机会用上。这正是 suga-7gij 要解决的“只推一次”，长会话里会稳定复现。反过来，旧任务留下的未完成计划会被当作本次链的推回内容（推 2 次后才以 `no_progress` 停下）。

证据：
- `internal/personal/segment_handoff.go:134-143` `latestPlan` 取会话里最新一条 plan 条目（只跳过 rewind 掉的），没有“属于当前任务”的概念。
- `internal/personal/nudge.go:236-238` `OpenPlanSteps` 基于它；`:143-155` 只数 pending/in_progress。
- 设计 D3 表格第 4 行“有计划且未完成步数为 0 → plan_done”，排在 `limit`、`no_progress` 和 D2 之前。

建议：`plan_done` 只在“开链时计划有未完成步骤（open0 > 0），或链内计划被更新过”时成立；否则按“没有计划”处理（进展看工具调用，推回内容走规则/判定）。同理，D2 第 2 项与 `goNote` 用的计划也应限定为开链时仍开着、或链内写过的计划。补一条单测和反向验证（见 SF14）。

### SF2 CORE_CORRECTIVE：“进展”的定义对正常的计划演化误判

失败场景：
1. 模型完成 1 步、同时把一步拆成 2 步（未完成步数不变或增加）——这是计划工具的常见用法；连续两次就以 `no_progress` 停下，而工作在推进。
2. 一个大步骤（例如“写 T6 的 handler 与路由”）需要两个推回回合才能标 completed，期间模型大量成功写文件，但未完成步数不变，第二回合后即停。
3. 没有计划的链开到中途模型新建了计划（0 → 5），按“有计划”比较是“未减少”。

证据：设计“名词·进展”与 D3 末条只承认“改写导致步数增加”为可接受近似；`OpenPlanSteps` 只给未完成步骤的文字列表，没有 completed 计数（`nudge.go:143-155`）。设计只记 `open0`（开链时），没写每次推回前的基线。

建议：进展改为“completed 步数增加，或未完成步数减少，或（本回合有成功的写类工具调用）”任一成立；明确基线是“每个推回回合开始时”的快照；计划在链内首次出现时该回合不计无进展。需要 `personal` 导出 completed 计数（或返回步骤状态），在架构表里写上。

### SF3 CORE_CORRECTIVE：判定失败被显示成“已做完”

失败场景：判定模型超时（20 秒）、返回空回复（suga-rir2 测得 69 次中 35 次空）、或判定为 `wait`。`StallFinding` 对 error/canceled/done/wait 一律返回 `(nil, false)`，链落到“D2 三项都没有 → `done`”，屏幕显示普通色“⏹ :go 已停止：已做完”。用户会误以为任务完成。`wait` 实质是“模型在等用户”，应与 `asks` 同类。

证据：`internal/personal/nudge_stall.go:40-90`（决策只写进 trace，返回值不区分）；`internal/chat/chat_nudge.go:52-57`。设计 D2/D3 只说“判定为没做完时用…”，没处理其他结果。

建议：`StallFinding` 增加返回判定结果（或另给 `StallVerdict`），链上 `error`/超时停为 `judge_error`（警告色），`wait` 停为 `asks`，只有 `done` 或判定被关闭/结构筛查不过才是 `done`。单测每个分支一例。

### SF4 CORE_CORRECTIVE：WrapUp/截断回合的停止原因与检查位置不明确

失败场景：预算或 `max_steps` 让回合以 WrapUp 收尾，`runErr == nil`、`State == RunCompleted`，chat 视为 `completed`，`autoPushGate` 放行。`NudgeFindings` 对 WrapUp 返回 nil（`nudge.go:220`），但 D2 第 2 项（计划步骤）不看 WrapUp，若实现只在“规则证据为空”时检查就会继续推回，越过预算收尾。D3 把 WrapUp、截断、yielded 并到 `cancelled`/`failed`，用户看到“已取消/失败”，与事实不符；`max_steps` 收尾和预算收尾性质也不同（前者恰是用户希望“继续”的情形，需要明确决定）。

证据：`internal/chat/chat_turn.go:344-350`（只排除 runErr 与 yielded）、`:374`（completed 不看 WrapUp）；`internal/personal/runner_finish.go:110-114`（预算 WrapUp 仍是 RunCompleted）；`internal/cli/nudge.go:50,88`（run 显式排除 WrapUp/Truncated）。

建议：`decideGoPush` 第一步显式检查 `WrapUp != "" || Truncated || EmptyFinal`；新增原因码（如 `wrap_up`，并说明预算与 max_steps 都停）；`failed`/`cancelled` 只用于 runErr 与取消。

### SF5 CORE_CORRECTIVE：带文字 `:go` 开链与 `beginNudgeTurn` 冲突

问题：带文字 `:go` 的第一回合 `injected=false` 且不是推回回合（`goTurn` 不设 `nextPush`，`chat_go.go:179-188`），在 `beginNudgeTurn`（`chat_go.go:132-148`）里与 Tab 排队开的回合、插话留下的键盘回合走同一个 `default` 分支。设计 D4 要求后两者“链已结束、不再续推”，D1 要求前者“开链”。如果在 `goTurn` 里直接置链状态，`beginNudgeTurn` 无法区分；如果在 `beginNudgeTurn` 里清链，又会把刚开的链清掉。另外 `goTurn` 返回后、`runOneTurn` 前若失败（如 `SetSessionTitle` 出错，`chat_turn.go:255-258`），残留的开链标记会让下一条普通输入变成 go 链。

建议：设计写明一个一次性的 `pendingGo` 标记：`goTurn` 设置，`beginNudgeTurn` 开头消费（无论成功与否都清），只有消费到它的回合开链；其余非推回回合一律结束现有链（并在链确实存在时记 `go_stopped reason=user`）。

### SF6 CORE_CORRECTIVE：停止判定与记录的时机未与出口门对齐

问题：`nudgeDecide` 在 `turn.end()` 之前运行（`chat_turn.go:349`），此时还不知道回合是否最终被取消、是否有插话留下（`backs` 在 `:373` 才算出）、是否二次 Ctrl-C 退出（`:459`）。现有 auto 的做法是“决定推什么”与“真的推”分开，记录推迟到 `autoPushGate` 之后（`chat_nudge.go` 注释 25-27 行，`chat_turn.go:454-466`）。设计 D3 把取消排在第一位，但没说取消在哪里判定；若 `decideGoPush` 在 `nudgeDecide` 里先算出 `plan_done` 或先记了 `pushed`，随后回合被判为取消，会出现：记了 `pushed` 但没推、`go_stopped` 记两次、或原因记成 `plan_done` 而实际是 `cancelled`。错误分支（`:392-417`）与 SIGINT 提前返回（`:395-402`）、`errExitChat`（`:459-464`）也都绕过 `nudgeDecide`。

建议：`decideGoPush` 只返回“建议推/建议停及原因”，最终的停止原因与 `go_stopped` 记录统一放在 `runOneTurn` 末尾、`autoPushGate` 之后的单一位置：先看 exited/取消/失败/backs，再采用 `decideGoPush` 的结论；`pushes` 只在真正返回推回 `steerTurn` 时加一。SIGINT/退出 chat 时是否记 `go_stopped` 写明（建议不记或记 `exit`）。

### SF7 CORE_CORRECTIVE：判定后到回合结束之间的 Tab 排队竞态

失败场景：链上判定运行完（最长 20 秒）、`nudgeDecide` 最后一次检查 `hasFollowUp()` 之后，到 `turn.end()` 之前，用户按 Tab 排队一条消息。`autoPushGate` 只看 `backs`，不看排队（`chat_go.go:373-375`），于是返回推回回合；`runTurn` 只在 `next == nil` 时才取排队（`chat_turn.go:168-179`），排队消息要等下一个推回回合结束、`nudgeDecide` 看到 `hasFollowUp` 才能运行。D3 声称“排队即停”，⑮若恰好在这个窗口排队就会多推一轮。auto 模式已有同样的窗口，但链长 10 次时代价更大。

建议：出口门加 `!s.hasFollowUp()`（链与 auto 都受益），门不通过时按 `user` 停止。⑮的单测补一例“判定之后排队”。

### SF8 CORE_CORRECTIVE：长链压住投递、通知与 Stop hook 回复

问题：
- 推回回合在 `runTurn` 内部循环（`chat_turn.go:162-192`），主循环的 `nextChatInput`（`chat.go:591`，`runTurn` 在 `:721`）要等整条链结束才读投递、任务通知；推回回合不取扣下的 session 消息（`chat_turn.go:231`）。上游设计接受这一点的前提是“最多 3 个推回回合”（`2026-11-30-chat-go-nudge-design.md` 第 26、165 行）；go 链 10 次、每次几分钟，可能压住半小时以上，`suga send --wait` 的发送方、其他会话的 session 消息都会久等。
- Stop hook：每个推回回合结束都发 Stop，紧接着 `autoPushTurn` 调 `interruptStopWait`（`chat_go.go:365`，`followup.go:132-137`），等待式 Stop 几乎拿不到回复；`hooks.stop_background` 下新的 Stop 会杀掉上一个（`stop_background.go:41-45`）。通过 web（Stop hook 通道）操作的用户在链上无法插话，而 D3 只把键盘插话/排队算作“用户介入”。

建议：设计明确：(a) 链上有待处理的投递/任务通知/扣下的 session 消息时是否停链（建议停，原因码如 `inbox`），或至少把上游“3 次”论证更新为 10 次并写明影响；(b) Stop hook 回复（含后台 Stop 的 block）在链上视为用户介入并停链，或说明为什么不需要。

### SF9 CORE_CORRECTIVE：D7 与现有 `turnPrompt` 重复且语义不一

问题：`internal/personal/turn_prompt.go:30-60` 已有 `turnPrompt`：注入回合取会话里最近一条非注入的用户请求（跳过 rewind，不跳过“继续”等短句，不截断，含进行中回合），外部来源裁决就用它（`internal/wiring/origin_guard.go:127`）。D7 另写 `LastTypedRequest` 复用 `recentRequestItems`（只看已完成回合、跳过 6 字以下短句、截到 4000 字节，`segment_handoff.go:177-230`）。结果同一个注入回合里，两个判定认定的“用户请求”可能不同（例如最近一条键盘输入是“继续”）。F10 只列了 `recentRequestItems`，漏了 `turnPrompt`。

建议：D7 改为导出 `turnPrompt` 的逻辑（如 `(*Runner).LatestTypedRequest`，内部与 `turnPrompt` 共用），两个判定同一来源；`nudgeRunner` 接口与测试替身同步加方法（架构表写明）。

### SF10 CORE_CORRECTIVE：D7 之后可信段仍可能混入非人写文字

失败场景：
1. chat：回合中用户键盘插话一条，同时 `suga send --steer` 从别处插入一条；回合完成后两条一起作为下一回合运行，`typedHere` 只要有一条是键盘的就整体 `injected=false`（`steering.go:450-457`，`chat_turn.go:484`），`runOneTurn` 把拼接后的整段写进 `s.nudge.request`（`chat_turn.go:220-224`），判定的“用户请求（可信）”含外部文字。
2. 存储：扣下的 session 消息被拼进键盘回合的 `Prompt`（`chat_turn.go:232-234`），该条以非注入写入 transcript；`turnPrompt`/`LastTypedRequest` 之后都会把它当作人写的请求交给判定。chat 侧读 `request` 在拼接之前所以没事，但 run 侧 D7 读存储会受影响。

设计 D7 的理由“注入文字不能进入可信段”在这两条路径上不成立。现状外部来源裁决也有同样问题（不是本批引入），但 D7 是以“收紧可信边界”为卖点的。

建议：至少在设计“安全”一节写明残余路径；更好是：混合来源的插话回合只把键盘那几条记为 `request`；扣下的 session 消息改走 `SystemContext`（或给该条 user 消息带标记），让存储侧能区分。

### SF11 CORE_CORRECTIVE：`models.judge_thinking` 不设受保护键的理由不成立

问题：`Protected` 的定义是“只有 suga 外终端里的人能改，防止模型在会话内削弱防线”（`settings_registry.go:239-244` 对 `tools.origin_judge.*` 的注释，`:42-45`）。`models.judge` 受保护（`:113`）正是因为换模型会改变外部来源裁决的结论。思考档位同样直接影响裁决质量：模型在会话里把它改成 `off`，带思考的判定模型可能更容易给出 `allow`。设计的理由“只改思考档位、不改选用哪个模型”与这一定义不对应。另需注意，`providers.<id>.models.<name>.thinking` 目前也不受保护（`:358`），可间接改判定模型档位，这是既有缺口，但不应成为新键也不保护的理由。

建议：`models.judge_thinking` 设为 `Protected: true`（无额外成本）；在设计里记录 `providers.*.thinking` 的既有缺口并另开 issue。

### SF12 SUGGESTION：默认规则下 D2 第 2 项基本不可达

内置 `plan_open` 规则在计划有未完成步骤时总会命中（`nudge.go:80-83`），因此只要 `agents.nudge` 开且 `:nudge` 不是 off，D2 第 1 项总非空，第 2 项（`goPlanPrompt`，以 `[继续]` 开头）只在 `:nudge off` 或规则被禁用时出现。这不是错误，但单测“推回顺序规则 → 计划 → 判定”要通过注入规则集构造；⑬–⑯ 的推回文字是 `[收工检查]`（假模型的 `PushDelay`/`pushArrived` 只认这个前缀，`fakellm_test.go:151-163`），`:nudge off` 下的链用 `[继续]` 则不会被计数。建议在设计里写明，并在假模型里同时识别两个前缀。

### SF13 SUGGESTION：⑬/⑯ 需要新的假模型模式

现有 `gonudge` 模式只在普通回合写一次固定的 3 步计划，推回回合只回文字（`fakellm_test.go:568-581`）。⑬（每回合完成一步）、⑯（12 步、每回合一步）需要按推回请求序号写递进的 `update_plan`；⑭可直接用 `gonudge`。设计的“扩展现有假模型”应写明新模式与其状态（按推回序号），并让 ⑯ 的时长（11 回合 × 默认 1 秒延迟）留在冒烟的时间预算内。另外注意 `pushes` 计数：不带文字 `:go` 本身算第 1 次，⑬“自动推两次”与 ⑯“第 10 次推回后”都依赖这一点，测试应断言 trace 中 `pushed` 事件数与 `go_stopped.pushes`。

### SF14 SUGGESTION：反向验证覆盖不足

列出的五项反向验证都有效，但下列关键断言没有对应反向验证：SF1（旧完成计划不触发 `plan_done`）；`asks` 停止；`IgnoreQuota` 只绕过分桶、不绕过“至少一次成功工具调用”和问句筛查；SF7 的排队竞态；`:go 文字` 的第一回合不计 `pushes`；`go_stopped` 只记一次。建议至少给 SF1、`IgnoreQuota` 与 `go_stopped` 唯一性各加一条单测级反向验证。

### SF15 SUGGESTION：缺少不打断当前回合的停链手段

链上要停只能 Esc/Ctrl-C（取消当前正在做的工作）或插话/排队（会开一个新回合）。回合中 `:nudge off` 按 D1 反而让链继续只用计划步骤推。建议：回合中输入 `:nudge off`（或新增 `:go stop`）即标记“本回合结束后停链”（原因 `user`）；此标记需要原子量，因为它由输入 goroutine 写（`chat_go.go:62-64` 的注释说明了其余字段只属主 goroutine）。

### SF16 SUGGESTION：带文字 `:go` 覆盖判定的“用户请求”

`runOneTurn` 把非注入非推回回合的 `line` 写入 `nudge.request`（`chat_turn.go:220-224`），带文字 `:go` 也是。用户写 `:go 继续做完` 时，后续每次判定看到的“用户请求”是这句话而不是原任务，判断“做没做完”失去依据。建议：链上判定的请求取“开链前的 `request` + `:go` 文字”，或短句时保留原请求。

### SF17 SUGGESTION：Hops 的说法与代码不符

`runOneTurn` 读 `s.turnHops` 后立即清零（`chat_turn.go:253-254`），`runTurn` 的续跑出口不设置它（`:184-190`），所以推回回合的 hops 是 0，不是“继承”。go 链只能由键盘开（hops 本来是 0），所以没有安全影响，但设计“安全”第 1 条与上游设计的说法都不准确，建议改为“go 链只由键盘开启，hops 为 0”。

### SF18 SUGGESTION：enum 校验分支

`settings_registry.go:565` 用 `strings.HasSuffix(key, ".thinking")` 套用 `ThinkingLevels`；`models.judge_thinking` 以 `_thinking` 结尾，匹配不到。读写注册还要同步 `settings_registry_readers.go:144-175` 的读取分支（Reader 若挂 `model`）；`isModelSelectionKey`（`config_candidate.go:55-61`）不应包含它。另：`judgeModelSpec` 的 `ok=false` 路径直接用主 provider（`runtime_build.go:101-111`），`judge_thinking` 在那里无效，单测与文档应写明。

### SF19 SUGGESTION：用户拒绝审批后仍续推

回合内用户拒绝了某个工具（`result.DeniedTools`，`chat_turn.go:423-425`），模型以陈述句收尾时，链仍按证据推回，模型可能再次请求同一操作。建议 `DeniedTools` 非空（或 `DenialLimitReached`）时停链，原因 `denied`，或在推回文字里附上“用户拒绝了 X”。

### SF20 SUGGESTION：resume 后 chat 的判定请求为空

`nudge.request` 只在本进程键盘回合里设置；`--resume` 后直接 `:go` 时为空，判定提示词写“未知”。run 侧 D7 读存储。建议 chat 在 `request` 为空时回落到与 SF9 相同的存储读取。

## 已核实无问题的点

- 投递/hook 回复/任务通知不能触发 `:go`：主循环 `case injected` 排在命令分支之前（`chat.go:647-651`）；回合中 `:go` 退回输入行（`steering.go:216-220`）。
- D5 改 `maxOutputTokens` 后 Anthropic budget 方式会把 `budget_tokens` 夹到 `max_tokens-1`（`pkg/agentcore/llm/claude_thinking.go:89`），不会因上限报错；外部来源裁决失败按无裁决处理（chat 问、其他拒绝，`origin_guard.go:139-143`），空回复不放行。
- `judgeModelSpec` 是两个判定共用的唯一选型点（`runtime_build.go:101,125,161-172`），D6 只改这里即可覆盖两者。
- `IgnoreQuota` 只需改 `stallScreen` 的最后一行（`nudge_stall.go:128`），其余筛查（完成态、非截断、非空、成功工具调用、非问句）不受影响。

## 结论

BLOCKED。SF1 修正后（`plan_done` 限定为本链相关的计划），其余 CORE_CORRECTIVE 建议在 0.2 中一并处理：SF2/SF3/SF4 关系到停止条件是否可判定、显示是否真实；SF5/SF6/SF7 是状态转换与竞态；SF8 需要把上游“最多 3 次”的论证更新到 10 次；SF9–SF11 是 D6/D7 的一致性与可信边界。

## 第 2 轮（Draft 0.2，4888ea31）

- 评审对象：`docs/design/2026-12-01-go-chain-design.md` Draft 0.2（提交 `4888ea31`）
- 范围：只核对 SF1–SF20 的处理能否在代码上成立，以及 0.2 新增内容；第 1 轮已认可的部分不再展开。
- 方法：对照 `4888ea31` 的代码阅读核实；未运行测试。
- 结论：**PASS**（无开放 CORE_BLOCKING；4 项 CORE_CORRECTIVE 建议在批准前的 0.3 或实施计划中写明）

### 第 1 轮发现的处理核对

| ID | 判定 | 核实要点 |
|---|---|---|
| SF1 | 已解决 | `latestPlan` 返回最新 plan 条目的原始 JSON（`segment_handoff.go:134-143`）；条目由 `json.Marshal(native.Plan{Explanation, Steps})` 写入（`plan.go:55`，`native/plan.go:26-29`），内容确定，原始串比较可判“链上改过计划”。旧的已完成计划未被改动时不是本链计划，第一回合不会误判 `plan_done`。唯一会在会话里追加空计划的 `ClearContext`（`segment_clear.go:122`）只由 run 调用（`cli/run.go:424`），chat 链中不会出现。基线细节见 R2-3 |
| SF2 | 已解决（口径见 R2-3、R2-9） | 已完成步数需新导出（`PlanSnapshot`），架构表已写 |
| SF3 | 已解决 | `StallVerdict` 区分 continue/done/wait/error/skipped |
| SF4 | 基本解决 | `Truncated`/`WrapUp`/yielded 在出口均可取（`RunResult` 字段，`chat_turn.go:344,418`）；`EmptyFinal` 未写，见 R2-8 |
| SF5 | 已解决 | `beginNudgeTurn` 在 `runOneTurn` 第一行（`chat_turn.go:219`），早于 `SetSessionTitle` 等可能失败的步骤；`goTurn` 只在 ok 时置标记，主循环 `goTurn` 到 `runTurn` 之间无提前返回（`chat.go:686-727`），一次性标记不会残留 |
| SF6 | 基本解决 | 出口处 `backs`、`completed`、`cancelled`、`turnEnd.exited` 都已算出（`chat_turn.go:373-388,454`）；与判定门控的配合见 R2-4；SIGINT/二次 Ctrl-C 的提前返回见 R2-12 |
| SF7 | 已解决 | 出口可调 `s.hasFollowUp()`；auto 门不通过时现有代码会转为提示行（`chat_turn.go:455-457`）；残余窗口见 R2-11 |
| SF8 | 部分解决 | 投递（`source.deliveries` 为带缓冲通道，`chat_input.go:223`）、任务通知（`tasks.Manager.HasNotices`）、扣下消息（`heldSessionCount`）都可在出口非破坏地读到；但扣下消息计入 `pending` 有缺陷，见 R2-1；任务通知取值见 R2-7。Stop hook 维持现状属设计取舍，不再展开 |
| SF9 | 已解决 | `turnPrompt` 注入分支（`turn_prompt.go:34-55`）可原样抽成 `LatestTypedRequest`；run 侧 `nudgeRunner` 接口与测试替身需同步加方法（`cli/nudge.go:34-39`），实施计划写明即可 |
| SF10 | 另立 issue | 接受 |
| SF11 | 已解决 | — |
| SF12–SF14 | 已解决 | — |
| SF15 | 部分解决 | `stopReq` 的生命周期与并发未写，见 R2-2 |
| SF16 | 已解决 | 需在 `chat_turn.go:220-224` 处按“本回合是否开链回合”跳过覆盖 `request`；`beginNudgeTurn` 已先于此处消费 `goOpening`，可实现。累积问题见 R2-10 |
| SF17 | 已解决 | `chat_turn.go:253-254` |
| SF18 | 已解决 | — |
| SF19 | 已解决（文案见 R2-6） | `result.DeniedTools` 在出口可取 |
| SF20 | 已解决 | — |

D3 各停止条件在推回出口的可取性：取消（`cancelled`，含判定中 Esc 导致的 `turnCtx` 取消）、失败（`runErr`）、截断/WrapUp/yielded（`result`）、`RunInputRequired`（`result.State`，且 `completed` 为真，`chat_turn.go:374`）、插话（`backs`）、排队（`hasFollowUp`）、待处理投递/通知/扣下消息、被拒工具（`DeniedTools`）均可取到。例外：SIGINT 与二次 Ctrl-C 两条路径在出口之前返回（R2-12）。

### 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| R2-1 | CORE_CORRECTIVE | 扣下的 session 消息计入 `pending`：推回回合不取它们、停链也不会让它们运行，不带文字的 `:go` 每次只推一回合就停 |
| R2-2 | CORE_CORRECTIVE | `stopReq` 由输入 goroutine 写、开链时是否清零未写；残留会让下一条链第一回合即以 `user` 停 |
| R2-3 | CORE_CORRECTIVE | 进展的“回合前”基线未定义；按开链快照比较时，计划改过一次后每回合都算进展，`no_progress` 失效 |
| R2-4 | CORE_CORRECTIVE | “唯一决定点”与判定位置冲突：判定必须在 `nudgeDecide`（`turn.end` 之前）跑，而是否该问判定取决于 D3 第 2–10 条；需写明预判与出口终判的分工 |
| R2-5 | SUGGESTION | `pushes` 开链取值前后矛盾（流程图写 0，D1 说不带文字 `:go` 第一回合计入） |
| R2-6 | SUGGESTION | `DeniedTools` 含所有审批层拒绝（规则、外部来源裁决），不只是“用户拒绝”；停止行文案与 `TurnToolStats` 调整 |
| R2-7 | SUGGESTION | `pending` 的任务通知取值：运行中的回合自己会取通知；`tasks.wake_on_exit` 关时主循环不为通知开回合 |
| R2-8 | SUGGESTION | `EmptyFinal` 回合未列入 D3 |
| R2-9 | SUGGESTION | 只改 `explanation` 的 `update_plan` 也算“改过计划”，模型可借此绕开 `no_progress` |
| R2-10 | SUGGESTION | `:go 文字` 合成请求可能累积；`--resume` 后 `LatestTypedRequest` 取到的是 `:go 文字` 原文 |
| R2-11 | SUGGESTION | 出口检查之后、下一推回回合开始读输入之前按下的 Tab/插话会落到下一推回回合，链多推一回合 |
| R2-12 | SUGGESTION | SIGINT（`chat_turn.go:395-402`）与二次 Ctrl-C（`:459-464`）在出口之前返回，是否记 `go_stopped` 未写 |

### 详细发现

#### R2-1 CORE_CORRECTIVE：扣下的 session 消息让 `:go` 退化为“只推一次”

失败场景：另一会话发来的消息达到 `tools.session_message.max_hops`，被扣下等用户下一次键盘回合（`session_message.go:19-25`、`shouldHoldSessionMessage`）。用户此后输入不带文字的 `:go`：开链回合是推回回合，按现有逻辑不取扣下消息（`chat_turn.go:229-238`）；回合结束时 `heldSessionCount() > 0`，链以 `pending` 停下。停链后主循环不会为扣下消息开回合（它们只并入键盘回合），所以这次“让出”没有让任何东西运行；用户再输 `:go` 结果相同，直到敲一行普通输入。这正是 suga-7gij 的现象，且停止行给出的“有待处理消息”与屏幕上看不到任何后续动作不符。

建议：扣下的 session 消息不计入 `pending`（它们按设计本来就等人的下一次输入）；或只计开链之后新扣下的条数。投递与任务通知保留。补一条单测。

#### R2-2 CORE_CORRECTIVE：`stopReq` 的并发与生命周期

`runNudgeCommand` 在回合进行中由输入 goroutine 执行（`chat_go.go:282-285` 注释；`nudgeState` 注释写明只有 mode 是原子量，`:61-63`）。设计把 `stopReq` 放进链状态，但没写：(a) 它须是原子量；(b) 只在链活动时置位，或开链时清零。若非链回合中用户输入过 `:nudge auto`（常见：先开 auto 再干活），残留的 `stopReq` 会让之后第一条 go 链在第一回合结束即以 `user` 停下。另需写明不带参数的 `:nudge`（只显示模式）不算改模式。

建议：`stopReq atomic.Bool`；开链（消费 `goOpening`）时清零；只认改变模式的 `:nudge <参数>`。

#### R2-3 CORE_CORRECTIVE：进展的基线

名词“进展”是“已完成步数比回合前多，或本回合改过计划”，但架构只列一个“计划快照”（开链时）。若实现拿开链快照判断“本回合改过计划”，计划在链上改过一次后，此后每个回合都与开链快照不同，都算进展，`no_progress` 永不触发，只剩 10 次上限。已完成步数同理需要每回合的基线。

建议：写明两种快照：开链快照只用于“是否本链计划”；每个链上回合结束时的快照作为下一回合的基线（出口取一次，存入链状态），进展与之比较。单测加“改过一次计划后连续两回合不动 → `no_progress`”。

#### R2-4 CORE_CORRECTIVE：唯一决定点与判定门控

判定必须在 `nudgeDecide` 内运行：那时回合的输入行还在，Esc/单次 Ctrl-C 能取消判定（`chat_nudge.go:23-24`，`chat_turn.go:337-350`）；`turn.end()` 之后再问判定就无法取消。而 D3 要求第 1–10 条都不成立才走 D2 第 3 项（“`no_progress` 在 D2 之前检查，避免无进展时还去问判定”）。因此 `nudgeDecide` 必须先对能在那时确定的条件（失败/截断/拒绝/问句/`plan_done`/`limit`/`no_progress`、已知的插话与排队）做一次预判，出口再在知道取消、`backs`、排队、退出后终判。设计只写了出口，未写预判，也未写 `stalls`/`pushes` 只在出口更新——若两处各更新一次，`stalls` 会被算两次，链提前一回合以 `no_progress` 停。

建议：`decideGoStep` 写成纯函数，`nudgeDecide` 以“预判”调用（只决定是否问判定，不改状态、不记录），出口以“终判”调用并唯一地更新 `pushes`/`stalls`、记录 `pushed`/`go_stopped`。判定结果作为材料交给出口，不在出口重问。

#### R2-5 SUGGESTION：`pushes` 开链取值

流程图与 D1 第 1 条写“开链 `pushes=0`”，D1 第 2 条又说不带文字 `:go` 的第一回合计入 `pushes`。`goTurn` 在 `beginNudgeTurn` 之前已 `recordNudge`（`chat_go.go:193-206`）。建议写明：开链时若本回合是推回回合则 `pushes=1`，否则 0；⑯ 与 `limit` 单测按此断言。

#### R2-6 SUGGESTION：`denied` 的来源

`DeniedTools` 来自 `observe.go:350-353`：凡 `tools.ErrDenied` 都计入，包括权限规则与外部来源裁决的自动拒绝，不只是用户在审批里拒绝。停链方向安全，但停止行“被用户拒绝”不准确，建议写“有工具调用被拒绝”。拒绝事件的 Kind 是 `EventDenial`，不在 `turnToolCalls`（只读 `EventTool`）之内，`TurnToolStats` 的 `denied` 计数若要保留需另读；直接用 `result.DeniedTools` 更简单。

#### R2-7 SUGGESTION：`pending` 各项的取值

运行中的回合在每次模型请求前自己取任务通知（`personal/tasks.go:108-125`），出口时仍挂着的通知下一推回回合也会取到；`tasks.wake_on_exit` 关时 `taskWake` 为 nil，主循环不为通知开回合（`cli/run.go:211-214`），此时为通知停链没有收益。建议写明取值：投递用 `len(source.deliveries) > 0`；任务通知仅在 `taskWake != nil` 时用 `Tasks.HasNotices(sessionID)`。

#### R2-8 SUGGESTION：`EmptyFinal`

第 1 轮 SF4 列了 `EmptyFinal`，0.2 的 `cut` 只有截断、WrapUp、yielded。空答复回合的规则证据与判定都会落空（`stallScreen` 排除 `EmptyFinal`，`nudge_stall.go:132`），链会以 `done`（“已做完”，普通色）停下，与事实不符。建议并入 `cut`，或写明推回一次。

#### R2-9 SUGGESTION：只改说明也算改计划

`native.Plan` 含 `Explanation`。原始 JSON 比较下，只改说明、不动步骤的 `update_plan` 也算“改过计划”。建议进展比较只看 `Steps`（本链计划判定可保留整条比较）。

#### R2-10 SUGGESTION：`:go 文字` 的判定请求

“原请求 + （用户追加：…）”若写回 `nudge.request`，同一请求下多次 `:go 文字` 会层层累积；建议原请求与追加分开存，判定时拼接，只保留最近一次追加。另：`:go 文字` 的回合以非注入写入存储，`--resume` 后 `LatestTypedRequest` 取到的是追加文字而非原任务，外部来源裁决的 `turnPrompt` 同样如此；写为已知残余即可。

#### R2-11 SUGGESTION：出口之后的按键窗口

出口检查 `hasFollowUp` 时输入行已结束（`turn.end()`，`chat_turn.go:355`）；此后到下一推回回合 `startTurnInput` 之间按下的 Tab/插话会在下一推回回合里被读成排队或插话，链在那一回合结束时才停，多推一回合。与 auto 现状相同，建议写为已知残余，⑮ 不要依赖这一窗口。

#### R2-12 SUGGESTION：提前返回路径

SIGINT（`chat_turn.go:395-402`）与回合中二次 Ctrl-C（`:459-464`）都在出口之前返回，D3 第 1 条“退出时不显示”没说 trace 是否记 `go_stopped`。建议写明“不记”（或在返回前记 `reason=cancelled`），单测按所写断言。

### 新增内容的可信边界检查

- `pending`、`denied`、`judge_*` 都只让链停得更早，不扩大推回面。
- D7 的 `LatestTypedRequest` 跳过 `metaInjected` 条目（`turn_prompt.go:50-52`），run 注入回合不再把注入文字放进“可信”段；残余仍是第 1 轮 SF10 的两条路径（已另立 issue）。
- 外部投递可以通过触发 `pending` 让用户的链停下，属于停的方向，不构成越权。

### 结论

PASS。第 1 轮的 CORE_BLOCKING（SF1）在代码上成立：计划条目的原始 JSON 由确定的序列化写入，开链快照比较可区分旧计划与本链计划。R2-1 至 R2-4 是规格缺口（不改设计方向），建议在用户批准前补进 0.3，或至少写进实施计划的任务书与单测；其余为建议。

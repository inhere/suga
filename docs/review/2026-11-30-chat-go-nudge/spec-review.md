<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge` 设计 评审（Spec/Executability 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `94b03932`；subject `docs/design/2026-11-30-chat-go-nudge-design.md`；issue `suga-cx70`
- 修订版本: Draft 0.1
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY）。没有参与设计编写；没有读同目录的 standards-review.md
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴（分层、代码组织、暴露度定档、评审预算）；Q1 规则改动本身；实施代码

## 输入与方法

- 规范: `idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，BOUND，FULL，17 个资源，delivery `s2:C0TJVugR8Kpr8ZAERo543A`，payload sha256 已核对一致；`AGENTS.md`。
- 已读：被评设计全文；`docs/design/2026-10-22-nudge-design.md:28-33`；会话时间线已合并的实现（`internal/personal/timeline.go:105-160`）。
- 对照代码：`internal/cli/nudge.go`（全文）、`internal/cli/nudge_test.go`（grep 全部引用）；`internal/chat/chat_nudge.go`（全文）、`chat_turn.go`（全文）、`chat.go:540-718`、`followup.go:95-130,212-215`、`steering.go:195-252`、`chat_commands.go:342-363`、`chat_usage.go:15-60,348-365`；`internal/personal/nudge.go:1-260`、`segment_handoff.go:134-175,279-284`、`runner.go:770-793`、`context.go:266-269,455-456`；`internal/acpserver/server.go:365-380`；`internal/config/agents.go:20-45`、`settings_registry.go:196-203`、`config/chat.go:77-83`；`test/ptye2e/chat_nudge_test.go`、`fakellm_test.go`（模式表）。
- 方法：逐条核对 F1–F7 行号与语义；按 D1–D5 的写法推演在 `runTurn`/`runOneTurn`/主循环中的落点；对验证与反向验证逐条推演“能否编译、断言是否失败”。未运行测试。

## 验收标准

### F1–F7 核对

| 事实 | 结论 | 依据 |
|---|---|---|
| F1 | 基本成立，一处行号偏 | 上限常量块在 `internal/cli/nudge.go:19-27`（值在 :22、:26），与“:20-26”相符；`nudgeAfterTurn` 在 :43；跳过条件 :45 ✓；推回是 `Injected: true` 的 `Run`（:66-68）✓。`nudgePrompt` 实际在 :110（文案在 :112），不是 :113，见 SF9 |
| F2 | 成立 | `chat_nudge.go:13` 记 `hinted` 并显示 `⚠` 行；调用点 `chat_turn.go:388`；原设计 `2026-10-22-nudge-design.md:31` 为“绝不自动开回合” |
| F3 | 成立 | `server.go:371-377` 只 `RecordNudge(..., recorded, ...)` |
| F4 | 成立，但不完整 | `runTurn` 在 `chat_turn.go:155`；`takeFollowUp` 在 `followup.go:115`。漏了两点：`injected` 还写进 store 的 `metaInjected`，决定时间线与 `recentRequests` 的取舍（`timeline.go:127-134`、`segment_handoff.go:145-155`）；`runOneTurn` 结尾会启动 Stop hook 等待（`chat_turn.go:397-408`），这直接影响 auto 的落点（SF2） |
| F5 | 成立，但漏了回合中的分发 | 主循环分发在 `chat.go:643-703`，`case injected` 在 :646 ✓；命令表 `chatCommandSpecs` 在 `chat_usage.go:41`。漏了：steering 开启（默认开，`config/chat.go:77-83`）时，回合进行中按 Enter 的行走 `turnInput.insert`（`steering.go:200-251`），除 `:undo/:checkpoints/:rewind/:fork/:bg/:queue` 和 `!` 外，`:` 行都作为插话发给模型，见 SF1 |
| F6 | 成立 | `openPlanSteps` 在 `nudge.go:137`，`latestPlanModel` 在 :226，都未导出；`latestPlan` 在 `segment_handoff.go:134` |
| F7 | 成立 | `ReadNudgeSetting` 在 `agents.go:30-44`；注册在 `settings_registry.go:200` |

### D1–D5 可实现性

- D5：`NudgePrompt`/`NudgePushes` 移入 personal 可以实现，但“cli 测试不改即过”与“常量移过来”冲突，反向验证 RV1 也不会失败，见 SF6。
- D1：`OpenPlanSteps` 可以用 `latestPlan` + `latestPlanModel` + `openPlanSteps` 组合实现。附注拼进请求原文会污染请求，见 SF5；只有计划的那种情形写 `pushed` 事件时，用什么 finding 没有定义，见 SF8。
- D2：auto 的落点、Stop hook、计数与 hops 都没定清（SF2、SF3）；auto 会越过模型的批准提问（SF4）；`:session` 不会切换会话，前提不成立（SF7）。
- D3/D4：可以实现；非法值在哪里报错没有写，见 SF9。

### SR1301 安全核对

- 鉴权：不适用。没有新入口，`:go`/`:nudge` 只在主循环键盘分支处理（`chat.go:646` 先拦 injected）。
- 注入防护：已核对。投递文本、Stop hook 回复、任务通知都走 `case injected`，不会被当成命令。但 auto 开启后，外部来源开的回合同样会被自动续跑，计数与 hops 的口径决定是否会成环，见 SF3（阻断）。
- 秘密不进日志/输出：已核对。附注内容（计划步骤、证据）与现有提示、trace 证据同源；UserPromptSubmit 的 `Prompt` 经 `redact.Secrets`（`chat_turn.go:239`）。没有新的泄漏路径。
- 入参校验：已核对。`:nudge` 参数与 `agents.nudge_chat` 非法值有处理；`:go` 的 `-h/--help` 前缀会被用法回复吞掉，见 SF9（低）。
- 资源归属：已核对。证据与计划都取自本 chat 的 `s.sessionID`，`chatState.sessionID` 在进程内不变（全仓 grep 无重新赋值）。

## 发现

### SF1 [HIGH] 回合进行中输入 `:nudge hint` 或 `:go` 会被当作插话发给模型；D2 自己的提示行正引导用户这样做（CORE_BLOCKING · BUG）

- 证据: `steering.go:200-251` 的 `insert` 只把 `:undo/:checkpoints/:rewind/:fork/:bg` 退回输入行、`:queue` 就地执行，其余文本一律 `runner.Steer` 插给模型；`config/chat.go:77-83` steering 默认开。设计 D2 写“推回前显示一行 `⚠ <证据> · 自动继续（:nudge hint 可关闭）`”，随后推回回合立即开始；非目标第 4 条写“回合中的输入照现有规则处理”。
- 影响: 用户看到提示后，在推回回合进行中输入 `:nudge hint`。这行文字作为插话进了模型上下文，模式仍是 auto，回合结束后继续推回，直到上限。`:go 继续` 同理会作为字面文本插给模型，不带附注。
- necessity proof:
  - core_acceptance：目标 3 / D2“auto 可用 `:nudge hint` 关闭”。
  - necessary_causal_chain：照文档实施 → 用户在自动推回回合中按提示输入 `:nudge hint` → 文本被插给模型、模式不变 → 下一回合仍自动推回（用户可见结果错误）。
  - minimal_owner：`steering.go` 的 `insert`。
  - deletion_alternative：FAIL。删掉提示里的“:nudge hint 可关闭”只能把问题藏起来，用户仍会在回合中输入。
  - scope_effect：无新 Interface，只多一个分支。
- 建议: D2 写明回合中的 `:nudge ...` 像 `:queue` 一样就地执行（只改模式，不改会话状态），`:go ...` 像 `:undo` 一样退回输入行并提示“回合结束后再发”。验证加一条 ptye2e：推回回合中输入 `:nudge hint`，断言假模型没收到这行，且不再推回。

### SF2 [HIGH] auto 推回的落点与 Stop hook 等待、后台 Stop、排队投递的先后没有定义，不同实现的用户可见结果不同（CORE_BLOCKING · BUG）

- 证据: `runOneTurn` 在显示提示（`chat_turn.go:388`）之后启动 Stop hook（:397-408，`s.waiting` 或 `bgStop`）；Stop 回复由主循环下一轮的 `nextChatInput` 消费（`chat.go:590-602`）。插话回合和 Tab 排队回合在 `runTurn` 循环里先 `Interrupt` Stop 等待，把回复折进 `lostReply`（`chat_turn.go:432-435`、`followup.go:120-123`）。下一回合开头 `bgStop.takeBlocked()` 会把它标成 Stop hook 的后续回合（`chat_turn.go:254`）。设计“关键流程 3”只写了“没有排队或插话留下的回合 → `runTurn(NudgePrompt, injected=true)` → 回到 3”。
- 影响: 至少两种合理实现。(a) 在 `runTurn` 循环里立即推回，打断 Stop 等待：配置了 hook（例如 gofer web）时，远端每回合的“等我”都被立即打断；hook 的“继续”回复被折成下一回合的附加上下文，后台 Stop 的 block 会把推回回合误标成 `StopHookActive`。(b) 先等 Stop 结果：hook 要求继续时就不推回，hook 一直不返回时 auto 永远不触发。另外，主循环里排队的 socket 投递、任务通知是否优先，也没有写。
- necessity proof:
  - core_acceptance：目标 3“行为与 run 一致、可控”，D2 的“用户输入优先”。
  - necessary_causal_chain：照文档实施 → 实施者按 (a) 放在 `runTurn` 循环 → 有 Stop hook 的会话里，每个命中的回合都立即打断 Stop 等待，hook 回复错位到推回回合（用户可见结果与 (b) 不同）。
  - minimal_owner：`chat_go.go` 的 auto 循环 + D2 一段说明。
  - deletion_alternative：FAIL。不定义顺序无法唯一实现。
  - scope_effect：无新 Interface。
- 建议: D2 定死一种顺序并写明理由。推荐：配置了 Stop hook 时，auto 推回与插话回合一样先 `Interrupt` Stop 等待，把回复并入推回回合，且不置 `StopHookActive`；或者有 hook 时 auto 退回 hint。同时写明主循环里待处理的投递和任务通知是否优先。加对应单测或 ptye2e（参考 `chat_hooks_test.go`）。

### SF3 [HIGH] auto 的计数何时重置、推回回合的 hops 继承都没写；按另一种读法，外部来源可以形成无人值守的循环（CORE_BLOCKING · SECURITY）

- 证据: D2 写“从最近一个用户输入的回合开始计数（推回回合不重置计数）”，没有说明投递、Stop hook 回复、session 消息开的 injected 回合算不算“用户输入的回合”，也没说明手动 `:go`（键盘输入但 injected=true）算不算。`runOneTurn` 每回合把 `s.turnHops` 置 0（`chat_turn.go:226-227`），推回回合如不显式继承，hops 就是 0。plan_open 在计划有未完成步骤时每个完成的回合都会命中（`nudge.go:76-79`）。安全第 1、2 条写“外部来源无法借此让模型自动继续”“auto 有次数上限，不会无限循环”。
- 影响: 如果实施者把“非推回回合”都当作重置点，那么两个开了 auto 的会话通过 session 消息互发时：收到消息 → 回合（计数重置）→ plan_open 命中 → 推回（hops 0，`session_message` 的深度从 1 重新算）→ 发给对方 → …… 这样可以绕过 hops 上限无限循环。Stop hook 每次都 block 时也会被 auto 放大。安全一节的两条结论只在“只有键盘回合重置”的读法下才成立。
- necessity proof:
  - core_acceptance：安全第 1、2 条（外部来源不能让模型自动继续，不会无限循环）。
  - necessary_causal_chain：照文档实施 → 投递回合重置计数，推回回合 hops=0 → 两个 auto 会话、计划未完成时互发 session 消息，无人值守循环（安全验收失败）。
  - minimal_owner：D2 两句规则 + `chat_go.go`。
  - deletion_alternative：FAIL。
  - scope_effect：无新 Interface。
- 建议: D2 写明三点。① 只有 `injected=false` 的键盘回合重置计数，`:go`、投递、Stop 回复、session 消息都不重置（或者 auto 只对键盘开的回合链生效）。② 推回回合继承被续跑回合的 `Hops`。③ 改写安全第 1 条，区分 `:go` 的触发和 auto 的续跑范围。加一条单测：injected 回合之后，计数不重置、hops 不归零。

### SF4 [HIGH] auto 会越过模型的批准提问：plan_open 不看结尾是不是问句，“`:go 批准实施`”这个人工 Gate 会被自动推回绕过（CORE_BLOCKING · BUG）

- 证据: `CheckNudge` 中只有 promise 规则受 `nudgeQuestionEnd` 约束（`nudge.go:80-83`、:154-157）；plan_open 只要计划有 pending/in_progress 就命中（:76-79）。用户的用法是“开始实施计划时 `:go 批准实施`”，即模型写完计划、问“是否批准”后停下，等人批准。D2 的跳过条件只列了 yielded/WrapUp/Truncated/失败/取消。
- 影响: 用户开了 auto 后，模型写出计划并以“请确认是否开始？”结束。plan_open 命中，auto 推回“[收工检查] 请继续完成”，模型就在没有人工批准的情况下开始实施并改文件。run 里这样做没问题（非交互），chat 里会越过人工批准。
- necessity proof:
  - core_acceptance：用户意图“开始实施计划时 `:go 批准实施`”；目标 3“需要时可以把本会话切到自动模式”，不应吞掉批准点。
  - necessary_causal_chain：照文档实施 → auto 开启，模型提问等批准 → plan_open 命中并自动推回 → 模型未经批准开始改文件（用户可见结果错误）。
  - minimal_owner：`chat_go.go` 的 auto 跳过条件。
  - deletion_alternative：FAIL。
  - scope_effect：无；不改规则本身，只改宿主策略。
- 建议: D2 的跳过条件加一条：最终答复以问句结尾（复用 `nudgeQuestionEnd`，或通过 personal 导出同口径的判断）时，auto 只显示提示，不推回。验证加一条：带计划且问句结尾的回合不自动推回。

### SF5 [MEDIUM] 带文字 `:go` 的附注拼进请求原文，与目标 2“保留用户原话”冲突，并使 `:go 继续` 不再被当作填充请求（CORE_CORRECTIVE，user_visible_effect: true）

- 证据: D1 表格最后一行：原文后空一行附 `[suga 附] ...`，整体作为 `Prompt` 交给 `runTurn`。`Prompt` 作为 user 条目入库（`runner.go:787-791`）。时间线的 request 节点取整条 `m.Content`（`timeline.go:135-137`，截到 400 rune）；`recentRequests` 同样取原文，并用 `isFillerRequest` 跳过“继续”和 6 rune 以下的请求（`segment_handoff.go:279-284`）。`SystemContext` 作为本回合的 user 消息发给模型，但不进会话历史（`context.go:266-269,455-456`），transcript 记为 injected（`runner.go:781-785`）。
- 影响: `:go 继续` 加附注后可达约 2000 rune，不再是填充请求，会挤进交接包的“最近的用户请求”，占用预算；时间线节点也变成“继续 [suga 附] 计划未完成：…”。过时的步骤清单会永久留在历史里，每回合都重发。验证③只断言“以批准实施开头”，测不出这个问题。
- 建议: 附注改走 `SystemContext`（与 `!!` 结果、hook 上下文同一通道），`Prompt` 只放用户原文；或者明确接受污染，并改写目标 2。验证③改为断言 request 节点文本等于原文，交接包里 `:go 继续` 仍被跳过。

### SF6 [MEDIUM] D5 的 characterization 与反向验证不成立：cli 测试引用了要移走的常量，cli 测试也没有断言提示文本（CORE_CORRECTIVE）

- 证据: `internal/cli/nudge_test.go:56,63,75,186,193` 引用未导出的 `maxNudgePromisePushes`/`maxNudgeUnverifiedPushes`；全仓 cli 测试没有断言 `[收工检查]` 文本（grep 只在 `rules_doc_test.go:65` 命中节标题，nudge_test 只断言 evidence，:167/:233/:304）。设计写“cli 测试不改即过”与“把推回提示改回 cli 本地副本并改一个字，cli 测试失败”。
- 影响: 常量移走后 cli 测试编译失败，除非 cli 保留别名；反向验证 RV1 改一个字也不会有任何 cli 测试失败。“去掉排队输入优先，对应单测失败”对应的单测不在单测清单里；SF1–SF4 的场景都没有验证。
- 建议: 写明 cli 保留 `const maxNudgePromisePushes = personal.MaxNudgePromisePushes` 之类的别名（或允许改测试的引用名）。逐字断言放在 personal 的 golden 测试里，RV1 改为“改 personal 文案一个字 → personal golden 测试失败”。单测清单补上“排队/插话优先”“问句不推回”“injected 回合不重置计数、hops 继承”“回合中 `:nudge hint`”。

### SF7 [LOW] “上一回合证据”的失效点不全；`:session` 并不切换会话（CORE_CORRECTIVE）

- 证据: D1 只写“任何新回合开始都会清掉它”。`:rewind`（`chat_rewind.go:81-108`）、`:undo`、`:compact` 都会改变历史或文件，但不开回合。`runSessionCommand`（`chat_commands.go:347-363`）只显示或 pin，`chatState.sessionID` 在进程内从不重新赋值。
- 影响: `:rewind` 撤掉触发证据的回合后，`:go` 仍按旧证据推回。D2 的“`:session` 切换会话时保持”描述的是不存在的行为，可能让实施者去找或新增切换逻辑。
- 建议: 写明 `:rewind`/`:undo`/`:compact` 清空 `lastNudge`；删掉 `:session` 那一句，或改成“模式只在本 chat 进程内有效”。

### SF8 [LOW] 几处行为没写：只有计划时 `pushed` 事件的规则名、`agents.nudge off` 对 `:go` 的影响、键盘 `:go` 标 injected 对 hook 的含义（CORE_CORRECTIVE）

- 证据: D1 写“推回回合（不带文字的前两种）写 `nudge` 事件 `action=pushed`”，但第二种没有 finding，`RecordNudge` 需要 rule/kind/evidence（`nudge.go:53-61`）。`NudgeFindings` 在 `agents.nudge off` 时返回 nil（:211-213），这时 `:go` 会落到“只有计划”分支，与 D2 的“off 优先于一切”是否一致没有说明。`chat_turn.go:240-242` 的注释把 injected 定义为“所有非键盘来源”，键盘 `:go` 标 injected 会让 hook 方当成非人工输入。
- 影响: 实施者需要自己编规则名（例如 `plan-open`/`go`），trace 口径不一。off 时 `:go` 的行为不确定。
- 建议: 只有计划的情形写一个固定规则名，例如 `go-plan`，kind 用 plan_open，或者不写事件。写明 `agents.nudge off` 时 `:go` 只走计划分支（或直接提示已关闭）。在 F4 补一句：键盘 `:go` 标 injected 是有意与 run 对齐。

### SF9 [LOW] 小处：行号、`:go -h` 前缀、`TakesArgs`、非法配置在哪报错（CORE_CORRECTIVE）

- 证据: `nudgePrompt` 在 `cli/nudge.go:110`，不是 :113。`commandUsageReply` 对首个参数为 `-h/--help` 的行返回用法（`chat_usage.go:355-357`），对 `TakesArgs=false` 的命令报参数错误（:358-360）。`ReadNudgeSetting` 的非法值在运行时只打 `slog.Warn`（`nudge.go:206-209`），D3 说“非法值报错”，没写在 chat 启动时报，还是在 `suga config set` 校验时报。
- 影响: 实施者照抄行号会定位到错误的地方；`:go` 漏设 `TakesArgs: true` 时，`:go 批准实施` 会只回一段用法。
- 建议: 修正行号；架构表写明 `:go`、`:nudge` 都是 `TakesArgs: true`，`:nudge` 像 `:session` 那样在 `commandUsageReply` 校验参数；D3 写明报错位置（建议 settings reader 校验，加上 chat 启动时报错一次并退回 hint）。

## 覆盖缺口与限制

- 未运行任何测试，结论都来自代码阅读与推演。
- 没有核对 i18n catalog 与 README 的具体落点；没有评 Q1 规则改动的误报。
- 没有读 standards-review.md；分层、代码组织、暴露度定档不在本轴范围。
- 同类穷尽：回合中 `:` 命令被插给模型（SF1）只涉及本设计新增的两个命令，其余现有命令的同类行为属于现状，不在本轮范围。auto 的跳过条件（SF2/SF3/SF4）已逐条列出 Stop hook、后台 Stop、投递、任务通知、session 消息、问句结尾。

## 结论

FAIL（BLOCKED）。开放 `CORE_BLOCKING` 4 项：SF1（BUG）、SF2（BUG）、SF3（SECURITY）、SF4（BUG）。每项都只需在 D2/D1 补一两句规则和对应验证，不需要新增 Interface 或 Schema。

用户意图核对：`:go`、`:go 批准实施`、`:go 继续`、`:nudge auto|hint|off`、chat 默认 hint 都已覆盖。“`:go 批准实施`”作为人工批准点，在 auto 下会被 SF4 绕过；“保留原话”与附注的写法冲突（SF5）。

## 剩余风险与后续

- 关闭 SF1–SF4 后做第 2 轮，只复核 D1/D2、安全、验证三节的 diff。
- SF5 的取舍（附注走 SystemContext，还是接受污染）会改变模型可见内容与交接包，建议在人工 Gate 中一并请用户确认。
- 真实 provider 的验证仍依赖伪终端 job，做不到时按设计在交付说明中写明。

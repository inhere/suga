<!-- template_id: design; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge`：让模型继续的命令与会话级收工检查模式 设计

> 状态：Draft 0.3 / 第 2 轮（standards PASS、spec BLOCKED：SF10）后按用户选择修订，未复核，待用户批准；issue `suga-cx70`

- 思考模式：RIGOROUS。
- 核心目标：在 chat 里，用户输入一个命令就能让模型把没做完的事做完。不带文字时，suga 用 run 模式同一段 `[收工检查]` 提问去问模型；带文字时（如 `:go 批准实施`），把文字作为用户自己的请求发出，并附上计划未完成的步骤。另外提供会话级开关，可以让 chat 像 run 一样在命中后自动问一次。
- scope freeze：`:go [文字]`、`:nudge [auto|hint|off]`、配置 `agents.nudge_chat`、提示行加 `:go` 提示，以及把 run 的推回提示与次数上限移到 `internal/personal` 共用。不改 ACP，不改规则本身（promise 规则的短句识别见 Q1）。
- 受影响项目：仅 suga。gofer 派的 job 走 run，xhen 走 SDK，两者都不受影响。
- 暴露度：Full（SR1409 只有 Full / 低暴露 / 本机工具三档；suga 是公开仓库、已发 tag，且 auto 会改变模型可见内容）。不改审批、存储格式和公开包接口。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）。报告与 ledger 放在 `docs/review/2026-11-30-chat-go-nudge/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |
| 0.2 | 2026-11-30 | Claude | 第 1 轮后修订：回合中 `:nudge` 就地执行、`:go` 退回输入行；auto 只续跑键盘开的回合链、问句结尾不推、配了 Stop hook 时退为提示，推回经 `runTurn` 的续跑出口；附注改走 `SystemContext`；cli 保留常量别名，文案用 personal golden 测试；暴露度改 Full；证据失效点、事件规则名、文案同步面补齐 |
| 0.3 | 2026-11-30 | Claude | 用户 2026-11-30 答“A”（Q1、Q2、Q3 均选 A）后的未复核修订：有 Stop hook 时 auto 仍推回、打断 Stop 等待并把回复并入推回回合（SF10）；SF11–SF15 与 standards 第 2 轮 SG1–SG9 的收尾；Q1 定为另立小修 |

第 1 轮处理（报告 `docs/review/2026-11-30-chat-go-nudge/`）：

| 发现 | 处理 |
|---|---|
| SF1（CORE） | D2：回合进行中 `:nudge …` 像 `:queue` 一样就地执行（只改模式）；`:go …` 像 `:undo` 一样退回输入行并提示“回合结束后再发”（`steering.go` 的同类分支） |
| SF2（CORE）、SG2 | D2：推回只在 `runOneTurn` 判定、经 `runTurn` 已有的续跑出口（返回 `steerTurn`）执行，不另写循环；配置了 Stop hook 时 auto 退为提示（`:nudge` 显示原因）；排队/插话留下的回合优先；主循环里待处理的投递与任务通知等 auto 链结束后再处理（链长受上限约束，最多 3 个推回回合） |
| SF3（CORE，安全） | D2：auto 只对键盘开的回合链生效——由 `injected=false` 的回合（键盘输入、Tab 排队、带文字 `:go`）开始计数并重置；投递、Stop 回复、session 消息开的回合只提示；推回回合继承被续跑回合的 `Hops`；安全第 1 条改写 |
| SF4（CORE） | D2：最终答复以问句结尾（复用 `nudgeQuestionEnd`，personal 导出 `NudgeAsks`）时 auto 不推，只提示——模型在等批准时由用户 `:go 批准实施` |
| SF5 | D1：带文字时 `Prompt` 只放原文，附注走 `RunRequest.SystemContext`（与 hook 上下文同一通道）；`:go 继续` 仍按填充请求处理 |
| SF6、SG3 | D5：cli 保留常量别名指向 personal；提示文案逐字断言放 personal 的 golden 测试；反向验证改为改 personal 文案一个字 |
| SF7 | D1：`:rewind`、`:undo`、`:compact` 与任何新回合开始都清空上一回合证据；删去 `:session` 一句 |
| SF8 | D1：只有计划的推回写事件 rule=`go-plan`、kind=`plan_open`；`agents.nudge off` 时 `:go` 只走计划分支；键盘 `:go` 不带文字标 injected 是有意与 run 对齐 |
| SF9、SG6 | 行号更正（`nudgePrompt` 在 `:110`）；`:go`、`:nudge` 均 `TakesArgs: true`，`:nudge` 参数由 `commandUsageReply` 校验；`agents.nudge_chat` 在 settings reader 校验，chat 启动时报错一次并退回 hint；同步面列出 README.md:76、README.zh-CN 对应行、`chat_nudge.go:10` 与 `chat_turn.go:386` 的注释 |
| SG1 | 暴露度改 Full |
| SG4 | 安全：工作区 `nudge-rules.yaml` 的规则名会进推回提示（run 现状相同）；auto 只续跑键盘链，规则名经 `termtext.Clean` 并截到 40 rune |
| SG5 | 验证补：Tab 排队优先、推回回合 Ctrl-C 后不再推、回合中 `:nudge hint` |


第 2 轮处理（standards PASS、spec BLOCKED；按用户“A”修订，未复核）：

| 发现 | 处理 |
|---|---|
| SF10（CORE） | 用户选 A：D2 删去“有 Stop hook 时退为提示”；推回与插话留下的回合同路——Stop 照常发出，推回回合开始前 `Interrupt` Stop 等待，回复经 `appendContext` 并入推回回合（`chat_turn.go:430-435`），`StopHookActive` 的取值与插话回合相同 |
| SF11 | D2：不带文字的 `:go` 计为键盘起点的一次推回：链标为键盘，计数不重置，并计入对应分桶 |
| SF12 | D2：推回回合不取扣下的 session 消息，留给用户的下一回合 |
| SF13 | D2：模式字段用原子值；回合中的 `:nudge` 同样做参数校验，非法参数只显示用法、不改模式 |
| SF14 | D1：附注经 `appendContext` 并入本回合的 `SystemContext`，排在 `!!` 结果之后、hook 上下文之前，不替换任何一方；单测断言三者同时出现 |
| SF15、SG7 | 删去对 `NudgePrompt` 的规则名清洗（run 文字逐字不变）；清洗只在 chat 显示提示行与 auto 提示行处做 |
| SG1–SG3、SG6 收尾 | 结论、架构表、总体方案的措辞更正；golden 期望值取自移动前 `nudgePrompt` 的输出（实施时先在 cli 跑出并固定）；同步面补 `personal/nudge.go:21`、`store/types.go:130-132` 注释与 README.md:119；README.zh-CN 没有 nudge 段落，不改 |
| SG8 | ⑦⑧ 各加反向验证 |
| SG9 | 第 2 轮后生成 `review-ledger.json`；人工 Gate 披露第 2 轮的阻断与用户选择、未复核修订与仪式成本 |
| Q1 | 用户选 A：短句收尾漏判另立小修（suga-cx70 拆出），不在本设计 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

会话 sg_rnk9s 的现象（suga-cx70）：长上下文下，模型只说了“写 T5 单测。”就收尾；计划还有 6 步没做，收工检查命中了 `plan_open` 和 `unverified_write`。但 chat 只显示一行灰色提示，用户只能自己打字让模型继续。

用户 2026-11-30 的要求：
- 提供内置命令，命名 `:go`；`:go` 与 `:nudge auto|hint|off` 都做，chat 默认仍是 hint；本设计排在 g6t1 之后。
- 用法补充：“开始实施计划时 `:go 批准实施`，或者中途补 `:go 继续`”。

目标：

1. `:go` 一个命令就能让模型继续，并且模型拿到的是具体证据（哪些步骤没做、哪条检查命中了）。
2. 带文字的 `:go` 保留用户原话：它是一条人工请求，会进入时间线和交接包的“最近的用户请求”。
3. 需要时可以把本会话切到自动模式，行为与 run 一致，有次数上限。

## 已确认事实与规范

事实（2026-11-30 摸底）：

- F1 run 的推回逻辑在 `internal/cli/nudge.go`（推回回合标 injected；chat 键盘 `:go` 不带文字时同样标 injected，有意与 run 对齐）：
  - 次数上限在 `:20-26`，promise 每次 run 最多 2 次，unverified_write 与 plan_open 合计 1 次。
  - `nudgeAfterTurn`（`:43`）：yielded、WrapUp、Truncated 的回合不推；推回回合是 `Injected: true` 的普通回合。
  - `nudgePrompt`（`:110`）开头固定为“[收工检查] 上一回合看起来提前停下了，请继续完成，或说明为什么不需要继续/为什么必须停下。”，后面逐条列出证据。
- F2 chat 的检查在 `internal/chat/chat_nudge.go:13`：回合正常结束后（`chat_turn.go:388`）取 `NudgeFindings`，记 `hinted` 事件，显示一行 `⚠ …`。原设计 `docs/design/2026-10-22-nudge-design.md:31` 定的是“chat 只提示不推回，绝不自动开回合”，本设计在用户明确开启时修订这一条。
- F3 ACP 只记 `recorded`（`internal/acpserver/server.go:371-377`），由客户端决定下一步。本设计不改。
- F4 chat 的回合入口是 `chatState.runTurn(line, injected, images)`（`chat_turn.go:155`）。`injected` 决定 transcript 与 UserPromptSubmit hook 的标记。另外，Tab 排队的消息（`followup.go:115` `takeFollowUp`）和回合中插话留下的回合会在本回合结束后先跑。
- F5 本地命令由主循环分发（`chat.go:640-700`）。投递进来的文本（`injected`）永远不当命令处理。命令说明集中在 `chat_usage.go` 的 `chatCommandSpec` 表，`:help`、`-h` 与补全都读这张表。
- F6 计划未完成步骤由 `openPlanSteps`（`internal/personal/nudge.go:137`）给出，最新计划由 `latestPlanModel`（`:226`）解码。两者都不导出。
- F7 配置开关 `agents.nudge`（on/off）在 `internal/config/agents.go:30`，注册在 `settings_registry.go:200`。
- F8 回合进行中（steering 默认开）输入的行默认作为插话发给模型；`:queue` 就地执行，`:undo` 等退回输入行（`internal/chat/steering.go` 的 `:undo`/`:queue` 分支）。
- F9 `RunRequest.SystemContext`（`internal/personal/runner.go:347`）作为本回合的一条 user 消息进入请求，并以 injected 记入 transcript（`:781`），不是用户请求；`RunRequest.Hops`（`:359`）是自动回复深度。
- F10 `plan_open` 不看答复是否问句（`nudge.go:76-79`）；问句判断 `nudgeQuestionEnd` 在 `:191`。

规范（本地编号，出处为仓库 AGENTS.md）：

- L1 分层：`pkg/agentcore` 不依赖 `internal/*`。本设计只改 `internal/*`。
- L2 单文件 ≤1000 行（`chat.go` 现为 945 行，新逻辑放新文件）；关键逻辑加注释。
- L3 测试用 goutil `assert` 与 `t.Run`。
- L4 chat 的交互行为用 `test/ptye2e` 加假模型自动验证，并做反向验证。
- L5 三项目分工：属 suga 执行引擎的会话交互。

## 名词

- 收工证据：上一回合的 `NudgeFinding` 列表（规则、类型、证据）。
- 未完成步骤：当前会话最新计划中 pending 与 in_progress 的步骤。
- 推回回合：suga 插入的 `injected` 回合，提示文字由 `NudgePrompt` 生成。

## 范围与非目标

非目标：

- ACP 的行为（F3）。
- 修改规则判定，包括 promise 规则的短句识别（Q1）。
- 跨会话持久化 `:nudge` 模式（只在本次 chat 进程内有效；默认值由配置决定）。
- 在 `:go` 之外改变回合中输入的其他规则。

## 总体方案

1. 把 F1 的提示文字与次数上限从 `internal/cli` 移到 `internal/personal`（新文件 `nudge_push.go`），run 与 chat 共用。run 的行为不变：文案由 personal 的 golden 测试逐字保证，cli 现有测试经常量别名不改即过。
2. chat 新文件 `chat_go.go` 实现 `:go` 与 `:nudge`。`chatState` 记住上一回合的收工证据和本会话的检查模式。
3. 提示行加 `:go` 提示；配置加 `agents.nudge_chat`。

## 架构

| 位置 | 内容 |
|---|---|
| `internal/personal/nudge_push.go`（新） | `NudgePrompt`、`NudgePushes`、上限常量与分桶（自 `internal/cli/nudge.go` 移入） |
| `internal/personal/nudge.go` | 新增导出 `(*Runner).OpenPlanSteps` |
| `internal/cli/nudge.go` | 改为调用 personal 的共用函数，行为不变 |
| `internal/chat/chat_go.go`（新） | `:go` 组装、`:nudge` 模式、auto 推回判定（经 `runTurn` 的续跑出口执行，无独立循环） |
| `internal/chat/chat_nudge.go` | 记住上一回合证据；提示行加 `:go` |
| `internal/chat/chat.go`、`chat_usage.go` | 主循环分发两个命令；命令表两项 |
| `internal/config/agents.go`、`settings_registry*.go` | `agents.nudge_chat` |
| i18n catalog | 命令说明、提示行、空 `:go` 与 auto 文案 |

## 关键流程

1. hint 模式：回合正常结束 → `nudgeHint` 取证据，存入 `chatState.lastNudge`，显示 `⚠ … · :go 让模型继续` → 用户输入 `:go` → 按 D1 组装 → `runTurn` → 新回合开始时清空 `lastNudge`。
2. `:go 批准实施`：读 `OpenPlanSteps` 与 `lastNudge` → `Prompt`=原文、`SystemContext`=附注 → `runTurn(injected=false)`，计数重置。
3. auto 模式：`runOneTurn` 结束处 → 回合正常结束、链由键盘开始、未配置 Stop hook、答复不是问句、没有排队或插话留下的回合、`NudgePushes` 仍有余量 → 显示“自动继续”行，记 `pushed` → 返回 `steerTurn{line: NudgePrompt, injected: true}`，由 `runTurn` 的续跑出口执行（继承 `Hops`）→ 回到 3；任一条件不满足就只提示并停。

## 决策

### D1 `:go [文字]`

在提示符处输入时（F5，键盘专属），按下表组成一个回合交给 `runTurn`：

| 情形 | 回合内容 | injected |
|---|---|---|
| 不带文字，上一回合有收工证据 | `NudgePrompt(证据)`，与 run 的推回逐字相同 | true |
| 不带文字，无证据，但计划有未完成步骤 | `[继续] 计划还有 N 步未完成：` 加逐行步骤，结尾为“请继续完成，或说明为什么不需要继续。” | true |
| 不带文字，两者都没有 | 不发；显示一行“没有可继续的内容：上一回合未命中收工检查，计划也没有未完成步骤。” | — |
| 带文字 | `Prompt` 为原文；有未完成步骤或证据时，`SystemContext` 为 `[suga 附] 计划未完成：…；上一回合收工检查：…`（各最多 8 项，每项截到 120 rune） | false |

- “上一回合”指本次 chat 进程里最近一个正常结束、做过检查的回合。任何新回合开始，以及 `:rewind`、`:undo`、`:compact`，都会清掉它。证据来自 `nudgeHint` 已计算的结果，不重新计算。
- 回合进行中输入 `:go …`：不作插话，退回输入行并提示“回合结束后再发”（F8，同 `:undo`）。
- `agents.nudge off` 时没有证据，`:go` 只走计划分支。
- 带文字时 injected=false：它是用户的原话，时间线（g6t1 D2）和“最近的用户请求”只看到原文；附注经 `appendContext` 并入本回合的 `SystemContext`（F9；排在 `!!` 结果之后、hook 上下文之前，不替换），以 injected 记入，不污染原文，`:go 继续` 仍按填充请求处理。
- 推回回合（不带文字的前两种）在 trace 里写 `nudge` 事件，`action=pushed`：有证据时逐条照写；只有计划时写一条 rule=`go-plan`、kind=`plan_open`。带文字的回合不写。
- 未完成步骤由新导出的 `(*Runner).OpenPlanSteps(ctx, sessionID) []string` 提供，内部复用 `latestPlan`、`latestPlanModel` 与 `openPlanSteps`。

### D2 `:nudge [auto|hint|off]`

- 不带参数：显示当前模式和来源（`配置` 或 `本会话`）。
- `hint`：现行为（F2）。
- `off`：本会话不检查，不显示提示，也不写 trace。
- `auto`：回合正常结束且命中证据时，自动开一个推回回合。规则：
  - 只续跑键盘开的回合链：链从一个 `injected=false` 的回合开始（键盘输入、Tab 排队、带文字 `:go`），计数在此重置；由投递、Stop 回复、session 消息开的回合只提示不推，推回回合不重置计数。
  - 跳过条件与 run 相同（yielded、WrapUp、Truncated、失败、被取消的回合不推）；另外，最终答复以问句结尾时不推（F10：模型在等批准，由用户 `:go 批准实施`）。
  - 次数上限与 run 相同（promise 2 次，unverified_write 与 plan_open 合计 1 次）。
  - 位置：在 `runOneTurn` 结束处判定，结果作为 `runTurn` 已有的续跑出口（`steerTurn{injected: true}`）返回，不另写循环。排队或插话留下的回合优先，此时不推；主循环里待处理的投递与任务通知等这条链结束后再处理（最多 3 个推回回合）。推回回合继承被续跑回合的 `Hops`。
  - 配置了 Stop hook 时照样推回：Stop 照常发出；推回回合开始前打断 Stop 等待，回复经 `appendContext` 并入推回回合，与插话留下的回合同路（`chat_turn.go:430-435`）。
  - 推回回合不取扣下的 session 消息，留给用户的下一回合。
  - 不带文字的 `:go` 计为键盘起点的一次推回：链标为键盘，计数不重置，并计入对应分桶。
  - 推回前显示一行 `⚠ <证据> · 自动继续（:nudge hint 可关闭）`，trace 记 `pushed`；到达上限后照常显示 hint。
  - 推回回合里按 Ctrl-C 与普通回合相同，取消后不再继续推。
- 回合进行中输入 `:nudge …` 就地执行，只改模式，不作插话（F8，同 `:queue`）；因此推回回合中输入 `:nudge hint` 会让下一次不再推。模式字段用原子值；回合中同样做参数校验，非法参数只显示用法。
- 模式只在本次 chat 进程内有效。
- `agents.nudge off` 优先于一切，此时 `:nudge auto` 提示“已被配置关闭”，不生效。

### D3 配置 `agents.nudge_chat: hint|auto`

chat 启动时的默认模式，默认 `hint`。在 settings reader 校验，非法值让 `suga config set` 报错；chat 启动读到非法值时报错一次并退回 hint。在设置注册表注册，README 加一句。不提供 `off` 值，关闭用已有的 `agents.nudge off`。

### D4 提示行

hint 模式下，提示行末尾加 ` · :go 让模型继续`（i18n 中英各一条）。auto 模式推回时用 D2 的那一行。

### D5 共用代码

- `internal/personal/nudge_push.go` 导出 `NudgePrompt(hits []NudgeFinding) string` 与 `NudgePushes(findings, pushed map[string]int, skipUnverified bool) []NudgeFinding`。
- 另导出 `NudgeAsks(finalText string) bool`（复用 `nudgeQuestionEnd` 与 `nudgeTail`）。
- 上限常量与分桶函数一起移过来；`internal/cli/nudge.go` 改为调用它们，并保留同名常量别名（`const maxNudgePromisePushes = personal.MaxNudgePromisePushes` 等），cli 现有测试不改即过。
- 文案与上限都不变；逐字断言放在 personal 的 golden 测试里（cli 测试原本不断言文案）。
- 同步面：README.md:76 与 :119、`chat_nudge.go:10` 与 `chat_turn.go:386` 中“chat 绝不自动开回合”的注释、`personal/nudge.go:21` 与 `store/types.go:130-132` 的说明（README.zh-CN 无 nudge 段落）。
- golden 期望值取自移动前 `nudgePrompt` 的输出：实施时先在 cli 跑出并固定，再移动代码。

## 待确认事项

（无。Q1 由用户 2026-11-30 答“A”确认：短句收尾漏判另立小修，不在本设计；Q2、Q3 见第 2 轮处理表。）

## 安全、数据、运维与回滚

1. `:go` 与 `:nudge` 只能从键盘输入；投递文本、Stop hook 回复与任务通知都不能触发（F5）。
2. auto 只续跑键盘开的回合链（D2），外部来源开的回合不会被自动续跑，两个开了 auto 的会话互发消息也不会形成无人值守的循环；链内有次数上限，问句结尾不推，用户输入优先，推回回合可以 Ctrl-C；推回回合继承 `Hops`，不绕过 session 消息的深度上限。
2a. 推回提示含规则名，规则可能来自工作区 `.suga/nudge-rules.yaml`（不可信的仓库内容，run 现状相同）；auto 只续跑键盘链，限制了它的触达。规则名在 chat 显示提示行时经 `termtext.Clean` 并截到 40 rune；发给模型的 `NudgePrompt` 文字不变，与 run 一致。
3. 不改审批、权限和存储格式；trace 新增的只是已有的 `pushed` 动作。
4. 回滚：删除新文件，撤回注册点和配置键；`agents.nudge_chat` 删除后会被当作未知键，CHANGELOG 写明。

## 验证

- 单测：
  - `internal/personal`：`NudgePrompt` 的 golden 测试（与移动前逐字相同）；`NudgePushes` 的上限与分桶；`NudgeAsks`；`OpenPlanSteps`。
  - `internal/cli`：现有 nudge 测试不改即过（依赖常量别名）。
  - `internal/chat`：`:go` 组装的四种情形（逐字断言提示，带文字时 `Prompt` 等于原文、附注在 `SystemContext`）；附注截断；证据在 `:rewind`/`:undo`/`:compact` 后失效；auto 的判定——排队优先、问句不推、injected 开的链不推、计数不被推回回合重置、`Hops` 继承、不取扣下的 session 消息、有 Stop hook 时打断等待并把回复并入推回回合；附注与 `!!` 结果、hook 上下文同时出现；`:nudge` 的解析、显示与配置来源；`agents.nudge off` 的优先级；命令表、`:help` 与补全。
  - `internal/config`：`agents.nudge_chat` 的读取与非法值。
- 端到端（`test/ptye2e`，扩展 `chat_nudge_test.go` 的假模型）：
  - ① hint 行含 `:go`。
  - ② `:go` 之后假模型收到 `[收工检查]` 回合，trace 里有 `pushed`。
  - ③ 有计划时 `:go 批准实施`：`suga inspect timeline` 的 request 节点文本等于“批准实施”，假模型请求里附注作为单独的 user 消息出现。
  - ④ 两者都没有时 `:go` 不开回合，假模型请求数不变。
  - ⑤ `:nudge auto` 后命中证据自动推回一次，到上限后只显示提示。
  - ⑥ `:nudge off` 不显示提示，也不写 trace。
  - ⑦ 推回回合中输入 `:nudge hint`：假模型没收到这行，之后不再推；回合中输入 `:go`：退回输入行。
  - ⑧ 推回回合中 Ctrl-C：之后不再推。
- 反向验证（确认对应断言失败，输出无 `[build failed]`）：
  - 改 personal 推回文案一个字，golden 测试失败。
  - 附注拼回 `Prompt`，③失败。
  - 去掉问句不推、去掉“只续跑键盘链”，对应单测失败。
  - 回合中 `:nudge` 改回作为插话，⑦失败；Ctrl-C 后不清除 auto 链，⑧失败。
  - 推回时不打断 Stop 等待，对应单测失败。
  - auto 去掉次数上限，⑤失败。
  - 去掉“排队输入优先”，对应单测失败。
  - off 仍写 trace，⑥失败。
- 真实 provider：用 chat 跑一次 `:go`（伪终端 job），trace 里有 pushed 回合，模型继续执行了工具；做不到时在交付说明中写明。

## 结论与人工 Gate

- 结论：方案只在用户主动输入命令或开启 auto 时改变模型可见内容，推回提示文字与 run 逐字相同（规则名清洗只在 chat 显示处），风险可控。
- 人工 Gate：请用户批准本设计 0.3，再写实施计划；实施的推送、发版另行授权。批准时披露：
  - 第 2 轮 spec 仍有 SF10 阻断，用户选 A 后在 0.3 修订，0.3 全部修订（SF10–SF15、SG1–SG9 收尾）未复核（用户选 Q3=A，不开第 3 轮）。
  - 仪式成本：两轮两轴评审（validator 统计：被评 0.2 为 215 行，报告 496 行，CORE_BLOCKING 5、CORE_CORRECTIVE 19）；`review-ledger.json` 如实记录第 2 轮 BLOCKED（SF10），SF10 由用户选 A 后在 0.3 处理，未复核。

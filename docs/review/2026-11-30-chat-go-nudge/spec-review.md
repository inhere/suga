<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge` 设计 评审（Spec/Executability 轴，第 2 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `b5870676`；subject `docs/design/2026-11-30-chat-go-nudge-design.md`；issue `suga-cx70`。上一轮 candidate `94b03932`（Draft 0.1）
- 修订版本: Draft 0.2
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY）。没有参与设计编写或 0.2 修订；没有读同目录的 standards-review.md
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴（分层、代码组织、暴露度定档、评审预算）；Q1 规则改动本身；实施代码

## 输入与方法

- 规范: `idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，BOUND，FULL，17 个资源，delivery `s2:C0TJVugR8Kpr8ZAERo543A`，payload sha256 已核对一致；`AGENTS.md`。
- 已读：被评设计全文（215 行，含“第 1 轮处理”表）；第 1 轮报告。
- 对照代码：`internal/chat/steering.go:198-245,405-416`、`chat_turn.go:144-438`（全文后半）、`chat.go:530-718`、`chat_nudge.go`、`session_message.go:1-80`、`chat_delivery.go:40-75`、`steer_send.go:210-235`、`chat_input.go:650-660`、`followup.go:35-37`、`local_cmd.go:64-72`；`internal/personal/nudge.go:40-240`、`runner.go:340-362,720-735,772-795`；`internal/cli/nudge.go:15-130`、`nudge_test.go`（grep 常量与函数引用）；`internal/hooks/hooks.go:380-430`、`pipeline.go:120-160`；`internal/config/agents.go:20-50`、`settings_registry.go:190-210`；README.md:120（hooks 说明）。
- 主机事实：经 `gofer job`（只读，job-20261130-190136-7042df29）grep 主机 `%USERPROFILE%\.suga\config.yaml`，第 103-104 行为 `hooks:` / `command: [gofer, hook, generic, --agent, suga]`。未读取其他配置内容。
- 方法：逐条把 0.2 的处理落到代码路径上推演（`runTurn` 循环、`runOneTurn` 结尾、主循环、turn 输入 goroutine）；对 0.2 新写的句子查歧义与与现有代码的冲突。未运行测试。

## 验收标准

### SF1–SF9 关闭状态

| 发现 | 状态 | 依据 |
|---|---|---|
| SF1（CORE） | 关闭 | `steering.go:208-218` 已有 `:undo` 等退回输入行与 `:queue` 就地执行两种分支，`:go` 加进前者、`:nudge` 仿后者即可，D2/D1 已写明；验证⑦覆盖。`:nudge` 在 turn 输入 goroutine 执行带来的同步与参数校验未写，另记 SF13（非阻断） |
| SF2（CORE） | 机制上关闭，但退为提示的条件带出新阻断 SF10 | 无 hook 时 `s.waiting`、`s.bgStop` 均为 nil（`chat.go:528`、`chat_turn.go:397-408`），`turnStopActive` 恒 false，`lostReply` 不产生；返回无 `ids` 的 `steerTurn` 时 `settleSendSteers(nil, nil)` 为空循环（`steer_send.go:215-219`）；`runTurn` 循环不回主循环，投递与任务通知自然等到链结束；`takeFollowUp` 在 `runOneTurn` 返回 nil 后才取（`chat_turn.go:160-170`），所以“排队优先”须在 `runOneTurn` 内先看 follow-up 队列与 `backs`，二者都在结尾可得，可实现。问题在“配置了 Stop hook”在 suga 里等于“配置了任何 hook 命令”，而用户实际环境配了，见 SF10 |
| SF3（CORE，安全） | 关闭 | 链的起点可判定：推回回合由 `runOneTurn` 自己产生，可在 chatState 记“下一回合是推回”；`injected=false` 的回合（键盘、Tab、带人工插话的 steer 回合，`typedHere` 见 `steering.go:410-416`）重置，其他 injected 回合把链标为外部。外部开的链不推，次数上限每链 ≤3，因此不会形成无人值守循环。`Hops` 继承在 `runOneTurn` 返回推回前回填 `s.turnHops` 即可（`chat_turn.go:226-227`）；键盘链的 hops 本就是 0。不带文字 `:go`（injected=true）是否开键盘链未写，另记 SF11（非阻断） |
| SF4（CORE） | 关闭 | `NudgeAsks(finalText)` = `nudgeQuestionEnd(nudgeTail(finalText))`，与 promise 规则的判定（`nudge.go:157-160`）同一口径；plan_open 在问句结尾时不再自动推回。剩余：不带问号的等批准句（“确认后我再开始。”）仍会被推一次，见“剩余风险” |
| SF5 | 部分关闭 | 改走 `SystemContext` 正确（`runner.go:781-791` 先以 injected 记附注，再记原文；`:go 继续` 仍是填充请求）。但 chat 的 `SystemContext` 是 `localSystemContext(s.localContext, s.pendingContext)` 拼出来的单个字符串（`chat_turn.go:286`），D1 表格写“`SystemContext` 为 `[suga 附] …`”，照字面会覆盖 `!!` 结果与 hook 上下文，见 SF14 |
| SF6 | 关闭 | cli 测试只引用 `maxNudgePromisePushes`/`maxNudgeUnverifiedPushes`（`nudge_test.go:56,63,75,186,193`），常量别名可保住编译；`nudgePushes`/`nudgePrompt` 无测试直接引用；golden 测试放 personal，RV1 改为改 personal 文案，成立 |
| SF7 | 关闭 | D1 写明 `:rewind`/`:undo`/`:compact` 与新回合清空；`:session` 一句已删 |
| SF8 | 关闭 | rule=`go-plan`、kind=`plan_open`；`agents.nudge off` 时 `NudgeFindings` 返回 nil（`nudge.go:205-213`），`:go` 只走计划分支，写明；F1 注明键盘 `:go` 标 injected 有意 |
| SF9 | 关闭 | 行号 `:110` 正确；`TakesArgs: true` 写明；`settings_registry.go` 已有 `ConfigTypeEnum`，D3 报错位置可实现 |

### 用户意图核对

- `:go 批准实施`（开始实施计划时）：键盘、injected=false、`Prompt`=原文、附注走 `SystemContext`，满足；auto 下问句结尾不推，批准点基本保住（SF4）。
- `:go 继续`（中途补）：满足，仍按填充请求处理。
- `:go` 与 `:nudge auto|hint|off` 都做、chat 默认 hint：命令与默认值满足；但在用户实际配置下 `:nudge auto` 永远退为提示，见 SF10。

### SR1301 安全核对（只看 0.2 变化部分）

- 鉴权：不适用。没有新入口；`:go`/`:nudge` 仍只在键盘路径（主循环 `case injected` 先拦，`chat.go:646`；turn 输入的 `insert` 只收键盘行）。
- 注入防护：已核对。auto 只续跑键盘链（SF3 关闭）；配了 hook 时 auto 不运行，Stop 回复不会与推回交错。推回回合会顺带取走到达 hops 上限而被扣下的 session 消息（`chat_turn.go:206-208`），仍受键盘链与次数上限约束，不成环，见 SF12（非阻断）。
- 秘密不进日志/输出：已核对。附注改走 `SystemContext` 后不进 UserPromptSubmit 的 `Prompt`；内容与现有提示、trace 同源，没有新泄漏路径。
- 入参校验：已核对。`:nudge` 在主循环有 `commandUsageReply`，但在回合中就地执行的路径不经过它，见 SF13；规则名清洗的位置未定，见 SF15。
- 资源归属：已核对。证据、计划都取 `s.sessionID`，进程内不变。

## 发现

### SF10 [HIGH] “配置了 Stop hook 时 auto 退为提示”在 suga 里等于“配了任何 hook”；用户主机配置了 `hooks.command`，`:nudge auto` 在实际使用中永远不生效（CORE_BLOCKING · MISSING_FUNCTION）

- 证据: 设计 D2（第 150 行）“配置了 Stop hook 时 auto 退为提示”；流程 3（第 118 行）“未配置 Stop hook”。suga 没有单独的 Stop hook 配置：`hooks.command` 接收所有事件，`hooks.commands` 的附加条目也接收 Stop（README.md:120）；`runOneTurn` 只要 `s.hooks != nil` 就发 Stop 并置 `s.waiting`（`chat_turn.go:397-408`）。主机 `~/.suga/config.yaml:103-104`：`hooks: command: [gofer, hook, generic, --agent, suga]`（gofer job 只读 grep 核实）。ptye2e 的 nudge 场景不配 hook，验证①–⑧全部通过也测不出这一点。
- 影响: 用户在自己的终端开 chat、输入 `:nudge auto`，看到的是“因 Stop hook 退为提示”，之后每个命中的回合都只显示提示。目标 3 和用户要求的“`:nudge auto` 要做”在用户的真实环境里落空。
- necessity proof:
  - core_acceptance：目标 3“需要时可以把本会话切到自动模式，行为与 run 一致”；用户原话“`:go` 与 `:nudge auto|hint|off` 都做”。
  - necessary_causal_chain：照文档实施 → 用户全局配置有 `hooks.command`（gofer hook） → 每个 chat 都判定为“配置了 Stop hook” → `:nudge auto` 退为提示 → 用户开了 auto 也从不自动推回（核心验收失败）。
  - minimal_owner：D2 的 Stop hook 一条与流程 3。
  - deletion_alternative：FAIL。删掉“退为提示”会回到第 1 轮 SF2 的不唯一；保留则功能落空。
  - scope_effect：无新 Interface；按建议①只多一段已有分支的复用。
- 建议: 二选一，并写进 D2 与验证。① 有 hook 时也推回：复用 `runOneTurn` 结尾 steer 回合已有的处理（`chat_turn.go:430-435`）——先 `s.waiting.Interrupt`，回复折入 `lostReply` 并入推回回合；`bgStop` 存在时在推回前取消或不启动该回合的后台 Stop，推回回合不置 `StopHookActive`；若 Stop 立即返回 block（远端要求继续），以 hook 回复为准、本回合不推。验证加一条带 hook 的 ptye2e（参考 `chat_hooks_test.go`）。② 维持退为提示，但把条件写准为“配置了 `hooks.command`/`hooks.commands`”，并在人工 Gate 明确告知用户：在当前全局配置下 auto 不可用，由用户确认接受（SR1401，属用户结果变化）。

### SF11 [MEDIUM] 不带文字的 `:go`（injected=true）是否开始键盘链、是否重置计数未写，auto 下的结果不唯一（CORE_CORRECTIVE，user_visible_effect: true）

- 证据: D2（第 146 行）列举键盘链的起点为“键盘输入、Tab 排队、带文字 `:go`”；D1 表格不带文字的 `:go` 为 injected=true；F1 写明这是有意与 run 对齐。主循环把 `injected` 原样传给 `runTurn`（`chat.go:707`），链判定若只看 `injected`，不带文字 `:go` 会被当成外部链。
- 影响: auto 到达上限后提示行写“:go 让模型继续”，用户输入 `:go`。三种实现都说得通：当外部链（之后不再自动推）、当键盘链并重置（再自动推最多 3 次）、当键盘链不重置（已到上限、只提示）。用户看到的后续行为不同；均不越权，故非阻断。
- 建议: D2 写一句，例如“不带文字的 `:go` 计为一次键盘起点的推回：链标为键盘、计数不重置并计入对应分桶”，加一条单测。

### SF12 [LOW] 推回回合会顺带取走因 hops 上限被扣下的 session 消息（CORE_CORRECTIVE）

- 证据: `runOneTurn` 开头无条件 `takeHeldSessionMessages` 并把它们拼在本回合文本前（`chat_turn.go:203-208`）；这些消息按设计应“交给用户下一次自己开的回合”（`session_message.go:15-17,19`）。推回回合经 `runTurn` 续跑出口进入 `runOneTurn`，同样会取走。
- 影响: 推回回合的文本变成“扣下的消息 + `[收工检查]…`”，与 D1“与 run 的推回逐字相同”不符；扣下的消息不再等用户的下一条输入，而由自动回合处理。受键盘链与次数上限约束，不成环。
- 建议: D2 写明推回回合不取扣下的 session 消息（留给用户下一回合），或明确接受并改 D1 的“逐字相同”。

### SF13 [LOW] 回合中就地执行的 `:nudge` 跑在 turn 输入 goroutine，模式字段的同步与参数校验没写（CORE_CORRECTIVE）

- 证据: `insert` 在 turn 输入自己的 goroutine 执行（`followup.go` 注释“The turn's input line (a goroutine of its own)”，`steering.go:198-218`）；`:queue` 靠 `followUpQueue.mu` 保护。`:nudge` 的模式在 `runOneTurn` 结尾由主 goroutine 读取。`commandUsageReply`（`chat.go:654`）只在主循环调用，`insert` 路径不经过。
- 影响: 直接写普通字段会在 `go test -race` 下报数据竞争；回合中输入 `:nudge foo` 或 `:nudge -h` 的行为未定义。
- 建议: D2 写明模式字段加锁或用原子值；回合中的 `:nudge` 同样调用参数校验，非法参数只显示用法、不改模式。

### SF14 [MEDIUM] 附注写进 `SystemContext` 的方式未定，照 D1 表格字面会覆盖 `!!` 结果与 hook 上下文（CORE_CORRECTIVE，user_visible_effect: true）

- 证据: D1 表格（第 131 行）“`SystemContext` 为 `[suga 附] …`”；第 136 行“附注走 `SystemContext`（F9）”。chat 每回合的 `SystemContext` 是 `localSystemContext(s.localContext, s.pendingContext)`（`chat_turn.go:286`），其中 `pendingContext` 在 `runOneTurn` 内还会追加 UserPromptSubmit 的上下文和 `lostReply`（:232-240）；`RunRequest.SystemContext` 只有一个字符串（`runner.go:347`）。
- 影响: 用户先 `!!git status`，再 `:go 批准实施`。若实施者把 `SystemContext` 直接赋成附注，`!!` 的结果和 hook 上下文都不会发给模型，用户看不到报错。
- 建议: D1 写明附注经 `appendContext` 并入（例如写进 `s.pendingContext`，排在 `!!` 结果之后、hook 上下文之前或之后择一），不替换；单测断言 `!!` 结果与附注同时出现。

### SF15 [LOW] 安全 2a 的规则名清洗位置未定，可能改动 run 的推回文案（CORE_CORRECTIVE）

- 证据: 安全 2a（第 183 行）“规则名经 `termtext.Clean` 并截到 40 rune”。规则名只出现在推回提示（`cli/nudge.go:117` `- %s：%s`），chat 的提示行只显示 evidence（`chat_nudge.go:25-31`）。D5 又要求 `NudgePrompt` 与移动前逐字相同、run 行为不变。
- 影响: 清洗若放进共用的 `NudgePrompt`，run 在规则名异常时的文案会变（golden 测试只用正常名测不出）；若只放在 chat，则不清楚清洗的是哪一处输出。
- 建议: 写明清洗位置（例如只在 chat 显示或写 trace 的地方），或写明 `NudgePrompt` 对 run 一并生效并接受这一行为变化。

## 覆盖缺口与限制

- 未运行任何测试；结论来自代码阅读、推演和一次主机配置只读核对。
- 只核对了主机 `config.yaml` 中 hooks 相关的行；没有核对 `hooks.stop_args`、`chat.stop_background` 等，SF10 的结论不依赖它们（任何 `hooks.command` 都会收到 Stop）。
- 同类穷尽：auto 与外部来源的交互已逐项看过 Stop 等待、后台 Stop、steer 回合、Tab 排队、socket 投递、任务通知、扣下的 session 消息（SF12 为新发现，第 1 轮未覆盖，标“上轮未穷尽”）；`SystemContext` 的其他写入方只有 `localContext` 与 `pendingContext` 两处（SF14 已列）。
- 没有读 standards-review.md；分层、代码组织、暴露度定档不在本轴范围。

## 结论

FAIL（BLOCKED）。第 1 轮 SF1、SF3、SF4、SF6–SF9 关闭，SF2 在机制上关闭，SF5 部分关闭（剩余并入 SF14）。新增开放 `CORE_BLOCKING` 1 项：SF10（MISSING_FUNCTION）——在用户实际配置（全局 `hooks.command`）下 `:nudge auto` 永远退为提示。其余 SF11–SF15 为 `CORE_CORRECTIVE`。

按轮次规则，第 2 轮仍有 `CORE_BLOCKING`，不得自动进入第 3 轮：作者需先向用户说明 SF10 并由用户选择（再评一轮 / scope-reset / 接受风险）。SF10 建议②本身就是一个需要用户确认的取舍，可在同一次询问中决定。

## 剩余风险与后续

- SF4 剩余：模型以陈述句等批准（“确认后我再开始。”）时，plan_open 仍会在 auto 下推一次；推回提示允许模型说明“为什么必须停下”，且 plan_open 每链只推 1 次。建议在 `:nudge auto` 的说明中写一句这一局限，或在人工 Gate 中披露。
- SF10 若选建议①，需要一条带 hook 的 ptye2e，以及真实 gofer hook 下的一次手动或伪终端验证。
- 回合中输入的 `:go` 退回输入行后，若 auto 链继续，它要等整条链结束才会被用户发出；属预期，建议在提示文案中说明“回合结束后再发”已覆盖。

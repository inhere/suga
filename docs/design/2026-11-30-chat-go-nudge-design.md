<!-- template_id: design; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge`：让模型继续的命令与会话级收工检查模式 设计

> 状态：Draft 0.1 / 待评审；issue `suga-cx70`

- 思考模式：RIGOROUS。
- 核心目标：在 chat 里，用户输入一个命令就能让模型把没做完的事做完。不带文字时，suga 用 run 模式同一段 `[收工检查]` 提问去问模型；带文字时（如 `:go 批准实施`），把文字作为用户自己的请求发出，并附上计划未完成的步骤。另外提供会话级开关，可以让 chat 像 run 一样在命中后自动问一次。
- scope freeze：`:go [文字]`、`:nudge [auto|hint|off]`、配置 `agents.nudge_chat`、提示行加 `:go` 提示，以及把 run 的推回提示与次数上限移到 `internal/personal` 共用。不改 ACP，不改规则本身（promise 规则的短句识别见 Q1）。
- 受影响项目：仅 suga。gofer 派的 job 走 run，xhen 走 SDK，两者都不受影响。
- 暴露度：Standard。新增两个本机交互命令和一个配置键；模型可见的变化只有用户主动触发或主动开启 auto 后插入的回合，提示文字与 run 现有的相同。不改审批、存储格式和公开包接口。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）。报告与 ledger 放在 `docs/review/2026-11-30-chat-go-nudge/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |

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

- F1 run 的推回逻辑在 `internal/cli/nudge.go`：
  - 次数上限在 `:20-26`，promise 每次 run 最多 2 次，unverified_write 与 plan_open 合计 1 次。
  - `nudgeAfterTurn`（`:43`）：yielded、WrapUp、Truncated 的回合不推；推回回合是 `Injected: true` 的普通回合。
  - `nudgePrompt`（`:113`）开头固定为“[收工检查] 上一回合看起来提前停下了，请继续完成，或说明为什么不需要继续/为什么必须停下。”，后面逐条列出证据。
- F2 chat 的检查在 `internal/chat/chat_nudge.go:13`：回合正常结束后（`chat_turn.go:388`）取 `NudgeFindings`，记 `hinted` 事件，显示一行 `⚠ …`。原设计 `docs/design/2026-10-22-nudge-design.md:31` 定的是“chat 只提示不推回，绝不自动开回合”，本设计在用户明确开启时修订这一条。
- F3 ACP 只记 `recorded`（`internal/acpserver/server.go:371-377`），由客户端决定下一步。本设计不改。
- F4 chat 的回合入口是 `chatState.runTurn(line, injected, images)`（`chat_turn.go:155`）。`injected` 决定 transcript 与 UserPromptSubmit hook 的标记。另外，Tab 排队的消息（`followup.go:115` `takeFollowUp`）和回合中插话留下的回合会在本回合结束后先跑。
- F5 本地命令由主循环分发（`chat.go:640-700`）。投递进来的文本（`injected`）永远不当命令处理。命令说明集中在 `chat_usage.go` 的 `chatCommandSpec` 表，`:help`、`-h` 与补全都读这张表。
- F6 计划未完成步骤由 `openPlanSteps`（`internal/personal/nudge.go:137`）给出，最新计划由 `latestPlanModel`（`:226`）解码。两者都不导出。
- F7 配置开关 `agents.nudge`（on/off）在 `internal/config/agents.go:30`，注册在 `settings_registry.go:200`。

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
- 回合进行中的 `:go`：回合中的输入照现有规则处理（插话或排队），本设计不新增。

## 总体方案

1. 把 F1 的提示文字与次数上限从 `internal/cli` 移到 `internal/personal`（新文件 `nudge_push.go`），run 与 chat 共用。run 的行为不变，由现有 cli 测试不改即过来保证。
2. chat 新文件 `chat_go.go` 实现 `:go` 与 `:nudge`。`chatState` 记住上一回合的收工证据和本会话的检查模式。
3. 提示行加 `:go` 提示；配置加 `agents.nudge_chat`。

## 架构

| 位置 | 内容 |
|---|---|
| `internal/personal/nudge_push.go`（新） | `NudgePrompt`、`NudgePushes`、上限常量与分桶（自 `internal/cli/nudge.go` 移入） |
| `internal/personal/nudge.go` | 新增导出 `(*Runner).OpenPlanSteps` |
| `internal/cli/nudge.go` | 改为调用 personal 的共用函数，行为不变 |
| `internal/chat/chat_go.go`（新） | `:go` 组装、`:nudge` 模式、auto 推回循环 |
| `internal/chat/chat_nudge.go` | 记住上一回合证据；提示行加 `:go` |
| `internal/chat/chat.go`、`chat_usage.go` | 主循环分发两个命令；命令表两项 |
| `internal/config/agents.go`、`settings_registry*.go` | `agents.nudge_chat` |
| i18n catalog | 命令说明、提示行、空 `:go` 与 auto 文案 |

## 关键流程

1. hint 模式：回合正常结束 → `nudgeHint` 取证据，存入 `chatState.lastNudge`，显示 `⚠ … · :go 让模型继续` → 用户输入 `:go` → 按 D1 组装 → `runTurn` → 新回合开始时清空 `lastNudge`。
2. `:go 批准实施`：读 `OpenPlanSteps` 与 `lastNudge` → 原文加附注 → `runTurn(injected=false)`。
3. auto 模式：回合正常结束 → 取证据 → 没有排队或插话留下的回合，且 `NudgePushes` 仍有余量 → 显示“自动继续”行，记 `pushed` → `runTurn(NudgePrompt, injected=true)` → 回到 3；余量用完或没有证据就停。

## 决策

### D1 `:go [文字]`

在提示符处输入时（F5，键盘专属），按下表组成一个回合交给 `runTurn`：

| 情形 | 回合内容 | injected |
|---|---|---|
| 不带文字，上一回合有收工证据 | `NudgePrompt(证据)`，与 run 的推回逐字相同 | true |
| 不带文字，无证据，但计划有未完成步骤 | `[继续] 计划还有 N 步未完成：` 加逐行步骤，结尾为“请继续完成，或说明为什么不需要继续。” | true |
| 不带文字，两者都没有 | 不发；显示一行“没有可继续的内容：上一回合未命中收工检查，计划也没有未完成步骤。” | — |
| 带文字 | 原文；有未完成步骤或证据时，在原文后空一行，附 `[suga 附] 计划未完成：…；上一回合收工检查：…`（各最多 8 项，每项截到 120 rune） | false |

- “上一回合”指本次 chat 进程里最近一个正常结束、做过检查的回合；之后任何新回合开始都会清掉它。证据来自 `nudgeHint` 已计算的结果，不重新计算。
- 带文字时 injected=false：它是用户的原话，与时间线（g6t1 D2）和“最近的用户请求”的口径一致。附注是 suga 生成的，为了让模型知道“继续什么”，长度有上限。
- 推回回合（不带文字的前两种）在 trace 里写一个 `nudge` 事件，`action=pushed`，与 run 相同；带文字的回合不写。
- 未完成步骤由新导出的 `(*Runner).OpenPlanSteps(ctx, sessionID) []string` 提供，内部复用 `latestPlan`、`latestPlanModel` 与 `openPlanSteps`。

### D2 `:nudge [auto|hint|off]`

- 不带参数：显示当前模式和来源（`配置` 或 `本会话`）。
- `hint`：现行为（F2）。
- `off`：本会话不检查，不显示提示，也不写 trace。
- `auto`：回合正常结束且命中证据时，自动开一个推回回合。规则如下：
  - 跳过条件与 run 相同（yielded、WrapUp、Truncated、失败、被取消的回合不推）。
  - 次数上限与 run 相同，从最近一个用户输入的回合开始计数（推回回合不重置计数）。
  - 有排队或插话留下的回合（F4）时不推：用户的输入优先。
  - 推回前显示一行 `⚠ <证据> · 自动继续（:nudge hint 可关闭）`，trace 记 `pushed`；到达上限后照常显示 hint。
  - 推回回合里按 Ctrl-C 与普通回合相同，取消后不再继续推。
- 模式只存在于本次 chat 进程，`:session` 切换会话时保持。
- `agents.nudge off` 优先于一切，此时 `:nudge auto` 提示“已被配置关闭”，不生效。

### D3 配置 `agents.nudge_chat: hint|auto`

新会话 chat 的默认模式，默认 `hint`，非法值报错（同 `ReadNudgeSetting` 的写法）。在设置注册表注册，README 加一句。不提供 `off` 值，关闭用已有的 `agents.nudge off`。

### D4 提示行

hint 模式下，提示行末尾加 ` · :go 让模型继续`（i18n 中英各一条）。auto 模式推回时用 D2 的那一行。

### D5 共用代码

- `internal/personal/nudge_push.go` 导出 `NudgePrompt(hits []NudgeFinding) string` 与 `NudgePushes(findings, pushed map[string]int, skipUnverified bool) []NudgeFinding`。
- 上限常量与分桶函数一起移过来，`internal/cli/nudge.go` 改为调用它们。
- 文案与上限都不变。

## 待确认事项

- Q1 是否在本设计中一并修 suga-cx70 的“短句收尾”漏判：计划还有未完成步骤时，最后一段不超过 30 rune、不以问句结尾、又没有工具调用的回答，也算 `promise` 命中。
  - A（推荐）：不并入，另立小修。本设计只做命令；规则改动影响 run 的自动推回，需要单独评估误报。
  - B：并入本设计。

## 安全、数据、运维与回滚

1. `:go` 与 `:nudge` 只能从键盘输入；投递文本、Stop hook 回复与任务通知都不能触发（F5），外部来源无法借此让模型自动继续。
2. auto 有次数上限，且被用户输入抢先，不会无限循环；推回回合可以 Ctrl-C。
3. 不改审批、权限和存储格式；trace 新增的只是已有的 `pushed` 动作。
4. 回滚：删除新文件，撤回注册点和配置键；`agents.nudge_chat` 删除后会被当作未知键，CHANGELOG 写明。

## 验证

- 单测：
  - `internal/personal`：`NudgePrompt` 与移动前逐字相同；`NudgePushes` 的上限与分桶；`OpenPlanSteps`。
  - `internal/cli`：现有 nudge 测试不改即过（characterization）。
  - `internal/chat`：`:go` 组装的四种情形（逐字断言提示）；附注的截断；`:nudge` 的解析、显示与配置来源；`agents.nudge off` 的优先级；命令表、`:help` 与补全。
  - `internal/config`：`agents.nudge_chat` 的读取与非法值。
- 端到端（`test/ptye2e`，扩展 `chat_nudge_test.go` 的假模型）：
  - ① hint 行含 `:go`。
  - ② `:go` 之后假模型收到 `[收工检查]` 回合，trace 里有 `pushed`。
  - ③ 有计划时 `:go 批准实施`：请求原文在前、附注在后，`suga inspect timeline` 的 request 节点以“批准实施”开头，该回合未标 injected。
  - ④ 两者都没有时 `:go` 不开回合，假模型请求数不变。
  - ⑤ `:nudge auto` 后命中证据自动推回一次，到上限后只显示提示。
  - ⑥ `:nudge off` 不显示提示，也不写 trace。
- 反向验证（确认对应断言失败，输出无 `[build failed]`）：
  - 把推回提示改回 cli 本地副本并改一个字，cli 测试失败。
  - 带文字的 `:go` 改为 injected，③失败。
  - auto 去掉次数上限，⑤失败。
  - 去掉“排队输入优先”，对应单测失败。
  - off 仍写 trace，⑥失败。
- 真实 provider：用 chat 跑一次 `:go`（伪终端 job），trace 里有 pushed 回合，模型继续执行了工具；做不到时在交付说明中写明。

## 结论与人工 Gate

- 结论：方案只在用户主动输入命令或开启 auto 时改变模型可见内容，提示文字复用 run 的现有文案，风险可控。
- 人工 Gate：评审后请用户批准本设计（含 Q1 的选择），再写实施计划；实施的推送、发版另行授权。

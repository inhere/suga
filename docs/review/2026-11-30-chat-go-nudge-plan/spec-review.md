<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge` 实施计划 评审（Spec/Executability 轴，第 2 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `960b72eb`；subject `docs/plans/2026-11-30-chat-go-nudge-plan.md`；上一轮 candidate `a3225c6a`（Draft 0.1）；依据设计 `docs/design/2026-11-30-chat-go-nudge-design.md` Draft 0.3；issue `suga-cx70`
- 修订版本: Draft 0.2
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY），与第 1 轮是同一评审者；没有参与计划编写或 0.2 修订；没有读 `standards-review.md`
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴（PS1–PS8 的关闭由另一轴判断）；`suga-anus`；实施代码

## 输入与方法

- 规范: 沿用本会话第 1 轮已完整读取并核对 hash 的 payload（BOUND，FULL，17 个资源，delivery `s2:C0TJVugR8Kpr8ZAERo543A`，sha256 `6fd93d67…1c157`），任务与模式未变；仓库 `AGENTS.md`。
- 已读：`git diff a3225c6a..960b72eb` 的 stat，以及 0.2 全文（348 行，含“第 1 轮处理”表）。因为 T2、T3、T4 改动面大，按全文重读。
- 新增对照代码：
  - `internal/config/settings_registry.go:618-655,725-757`（`ValidateConfigKey`、`dispatchConfigReader`）；`settings_registry_readers.go:100-135`（`ReadConfigValue`）；`config_candidate.go:26-41`；`internal/cli/config.go:52-150`（get/set/list）。
  - `internal/chat/chat_rewind.go:175-186`（`truncateRunes`）；`stop_background.go:36-58`；`followup.go:117-127`；`chat_turn.go:333-344,378-437`（`completed`、`cancelled`、`nudgeHint` 调用点、出口）；`personal/nudge.go:214`（`NudgeFindings` 的完成门槛）；`cli/nudge.go:83-106`（分桶与上限）。
  - `README.md:83,88`；`README.zh-CN.md:91,93`。
- 方法：先把 PSF1–PSF15 的处理逐条落到代码路径上判断是否关闭；再对 0.2 新写的内容推演：`nextPush` 的置位与消费、`recordNudge` 的时机、`interruptStopWait` 的抽取、后台 Stop 的说法、⑤⑦⑧ 的计数、`truncateRunes` 的语义、`dispatchConfigReader` 改动的副作用。未运行测试。

## 验收标准

- 第 1 轮的 `CORE_BLOCKING`（PSF1）关闭，修法不引入新阻断。
- 0.2 新写的签名、调用点、测试与反向验证在现有代码上可实现，断言与实现一致、能失败。
- `CORE_BLOCKING` 只限五类，带 necessity proof。

### 第 1 轮发现关闭状态

| 发现 | 状态 | 依据 |
|---|---|---|
| PSF1（CORE_BLOCKING） | 关闭 | `push` 现在是 `runOneTurn` 的局部值，只在正常完成分支由 `nudgeCheck` 赋值（`chat_turn.go:378-391`），失败、取消、yield 时为 nil；出口另要求 `completed && !cancelled`（计划第 240-241 行），跨回合字段已删。ⓜ 加了失败与取消子用例；RV12 把跨回合字段改回去，失败子用例会失败，能命中 |
| PSF2 | 关闭 | 签名不变，测试的 6 处 `runTurn` 调用不受影响。`nextPush` 由 `goTurn` 在 T2 置位（T2 的 `chat.go` case 已在范围内），T3 只在 `runTurn` 续跑时置位、`runOneTurn` 开头取走；`followup.go`、`chat_nudge.go` 已列入 T3。时序见“新内容核对” |
| PSF3 | 部分关闭，RV10 仍不能失败 | ⑦⑧ 改成命中 promise（额度 2），并用 `[收工检查]` 请求计数断言，⑦ 与 RV11 有效。但 RV10“出口去掉 `!cancelled`”仍无法让⑧失败，见本轮 PSF3（上轮未穷尽） |
| PSF4 | 关闭 | 写明了同步点：先等 `[收工检查]` 计数到 n，再等状态行出现第 n+1 次；不用 `expect("❯")`；fakellm 追加按内容延迟 |
| PSF5 | 关闭 | `dispatchConfigReader("agents")` 增加 `ReadNudgeChatSetting`，`config set` 写入前的校验会经过它（`config_candidate.go:41` → `settings_registry.go:654`）；ⓚ 断言配置文件不变；分类表加 `tool_pref`。副作用见“新内容核对” |
| PSF6 | 关闭 | `nudgeArgError` 由主循环与 `insert` 共用。回合中输入 `:nudge -h` 不经过 `commandUsageReply`，会被 `nudgeArgError` 当作非法参数，同样显示用法，结果一致 |
| PSF7 | 关闭 | 说法属实：后台 Stop 时 `s.waiting` 为 nil（`chat_turn.go:401-407`）；新 Stop 会结束仍在运行的旧 Stop（`stop_background.go:41-45`），与用户立刻输入下一条的现状相同。ⓜ 加了子用例 |
| PSF8 | 关闭 | 范围加了 `suga-guide` 的 `chat.md`、`config.md`、README `:83/:88`、README.zh-CN `:91/:93`；这四行确实是本地命令列表与插话说明 |
| PSF9 | 关闭 | 不加 `hops` 字段，ⓜ 断言 Hops 为 0，并如实说明与设计“继承”在键盘链上等价 |
| PSF10 | 关闭 | ⓘ 改为真实 Runner + 假 provider，断言 trace 与渲染结果 |
| PSF11 | 关闭 | 加了 RV2b（③）与 RV3b（⑥） |
| PSF12 | 关闭，但截断语义写错 | 写明只显示证据、规则名不显示，加了 ⓝ 与 RV13。`truncateRunes` 的实际行为与计划描述不符，见 PSF16 |
| PSF13 | 关闭，有一处残留 | `pushed` 移到出口、`exited` 判断之后才记；部分推回时其余记 `hinted`。“自动继续”行仍在门控之前显示，见 PSF18 |
| PSF14 | 关闭 | 三处已列出；`chat_turn.go:432-435` 与 `followup.go:122-125` 逐字相同，抽成方法等价；退出变体不置 nil，保持不动合理 |
| PSF15（DEFERRED） | 已转 issue | `suga-pdtx` |

### 新内容核对

- `nextPush` 时序：
  - `:go` 路径：主循环 case 中 `goTurn` 置 `nextPush=true`，然后落到 `chat.go:705-709` 的 `runTurn`，其间没有其他回合运行；`runOneTurn` 开头（`:206` 取 held 消息之前）取走并清零。
  - 续跑路径：`runTurn` 在 `:177` 前后按 `next.push` 置位；Tab 排队与插话续跑的 `push` 为 false，不会置位。
  - T2 中间态：`nextPush` 会被置位但没有人读，T3 才消费，无副作用。
  - 结论：时序正确。
- `recordNudge`：`:go` 在开回合前记；auto 在出口、`exited` 之后记；hint 在 `nudgeCheck` 里记。计数与 trace 在同一个 helper 里，不会出现计了数却没写 trace 的情况。`rest` 需要本回合的全部证据，可从 `s.nudge.last` 减去 `push` 得到，计划没写来源，但唯一可得，不另记。
- `interruptStopWait`：两处原文相同（`s.lostReply = appendContext(s.lostReply, s.waiting.Interrupt(context.Background())); s.waiting = nil`，外层有 nil 判断），抽取等价。
- 后台 Stop：属实，见 PSF7 行。
- ⑤ 计数 2：按 `NudgePushes` 推演——
  - 第 1 回合证据为 promise 与 plan_open，两类都有额度，推回请求 1 同时带两条；之后 promise 计 1、共用桶计 1。
  - 推回回合 1 再次命中两条：promise 1<2 仍可推，plan_open 所在的桶已满，推回请求 2 只带 promise；promise 计 2。
  - 推回回合 2 两类都满，只提示。
  - 所以 `[收工检查]` 计数为 2，正确。但 trace 的条数不是 2，见 PSF17。
- `dispatchConfigReader` 副作用：
  - 读取路径也经过它。`ReadConfigValue` 会先调 `dispatchConfigReader(descriptor.Reader)`（`settings_registry_readers.go:108-111`），所以手工把 `agents.nudge_chat` 改成非法值后，`config get` 任何 `agents.*` 键都会报错；`config list` 遇到第一个错误就整体失败（`internal/cli/config.go:133-137`）。
  - 这与现有 `agents.timeout` 等键非法时的行为相同，不是新语义。
  - 修复路径仍可用：`config set agents.nudge_chat hint` 校验的是新值，能通过；`config unset` 也能通过。
  - chat 启动不经过它（`validateLoadedSettings` 只校验 approval 与 snapshot，`load.go:126-134`），设计 D3 的“启动报错一次并退回 hint”不受影响。
  - 结论：不记为发现。
- 文件行数：`chat.go` 在 T3 不再改动，T2 只加两个 case 与一行启动调用，≤1000 行没有风险。

### SR1301 安全核对（0.2 变化部分）

- 鉴权：不适用。
- 注入防护：已核对。PSF1 关闭后，auto 链只在正常完成的回合续跑，次数受上限约束，不再有失控循环。
- 秘密不进日志/输出：已核对，没有新路径。
- 入参校验：已核对。`:nudge` 参数（`nudgeArgError`）与 `agents.nudge_chat` 写入前校验均已落实；证据显示前经 `termtext.Clean`。
- 资源归属：已核对，不变。

## 发现

### PSF3 [MEDIUM] RV10 仍不能让⑧失败（CORE_CORRECTIVE，上轮未穷尽）

- 证据: 0.2 的 RV10 是“推回回合被取消后仍按完成处理（出口去掉 `!cancelled`）”（计划第 285 行）。但 `push` 只在正常完成分支由 `nudgeCheck` 赋值（计划第 240 行）。Ctrl-C 取消的回合走 `runErr != nil` 分支（`chat_turn.go:348-373`），`push` 为 nil。即使 `runErr` 为 nil，`State` 为 `RunCanceled` 时 `NudgeFindings` 也返回 nil（`nudge.go:214`）。所以出口去不去掉 `!cancelled`，⑧ 的“`[收工检查]` 计数保持 1”都成立。
- 影响: 设计反向验证“Ctrl-C 后不清除 auto 链，⑧失败”仍没有真正落实。⑧ 本身由结构保证，可以保留。
- 建议: RV10 改用 RV12 的变异——把 `push` 改回不清空的跨回合字段，确认⑧计数变为 2。或者在可追溯性表里写明“⑧由结构保证，反向验证由单测层的 RV12 承担”，删去 RV10。

### PSF16 [MEDIUM] `truncateRunes` 会追加 3 个 rune 的 `...`，ⓔ 与 ⓝ 的长度断言照写会失败（CORE_CORRECTIVE）

- 证据: `chat_rewind.go:181-186` 的实现是 `string(runes[:limit]) + "..."`，截断后长度为 limit+3，后缀是三个 ASCII 点，不是 `…`。计划 CAP-11 写成“按 rune，总长含 `…`”（第 95 行）。ⓔ 要求“121 rune 截到 120”（第 201 行）；ⓝ 要求“单条 ≤120 rune”（第 208 行）。照计划调用 `truncateRunes(…, 120)`，结果是 123 rune。
- 影响: 子 agent 照写实现时，ⓔ、ⓝ 会失败并按 fail-closed 停下；要么改断言，要么改截断方式，执行路径不唯一。提示行和附注的长度上限也与设计“每项截到 120 rune”差 3。
- 建议: 二选一写进计划：调用 `truncateRunes(…, 117)`，使总长 ≤120；或者断言改为“正文 120 rune 加 `...`”，并改正 CAP-11 的描述。附注（ⓔ）与提示行（ⓝ）用同一口径。

### PSF17 [MEDIUM] ⑤“pushed 条数与计数一致”与⑧“pushed 为 1”与按条记录的 `recordNudge` 矛盾（CORE_CORRECTIVE）

- 证据: `recordNudge` 对 `pushed` 逐条写 trace（计划第 179 行），与 run 相同（`cli/nudge.go:59-61`）。⑤⑦⑧ 的假模型第 1 回合同时命中 promise 与 plan_open（第 269 行），推回请求 1 带两条证据，写 2 条 `pushed`；推回请求 2 只带 promise，写 1 条。所以 ⑤ 的 `pushed` 共 3 条，而 `[收工检查]` 计数为 2；⑧ 在推回回合 1 中 Ctrl-C，`pushed` 为 2，不是 1（第 275、278 行）。
- 影响: 正确的实现会让 ⑤⑧ 失败，子 agent 照写会停下，或者为了凑数改错实现（例如每个推回回合只记一条）。
- 建议: ⑤ 改为“`pushed` 共 3 条（promise 2、plan_open 1）”，⑧ 改为“`pushed` 为 2（推回 1 的两条）”。或者统一改为按推回请求去重计数，并写明计数口径。

### PSF18 [LOW] auto 的“自动继续”行在出口门控之前显示，门控不通过时屏幕说要继续却没有推回，证据也不进 trace（CORE_CORRECTIVE）

- 证据: `nudgeCheck` 在 `push` 非空时就显示“自动继续”并返回，不写 trace（第 239 行）；真正推回和记录要等出口，在 `turnEnd.exited` 之后，且要求 `completed && !cancelled`（第 241-242 行）。有两种情况会让门控不通过：
  - 回合内连按两次 Ctrl-C 退出（`chat_turn.go:411-416`）；
  - 模型已答完、`turn.end()` 之前按下 Esc，此时 `turnEnd.aborted` 让 `cancelled` 为真（`:343`）。
  这两种情况下，屏幕显示“自动继续”却没有推回，证据既不记 `pushed` 也不记 `hinted`。
- 影响: 罕见竞态，结果是屏幕提示与实际行为、trace 不一致，不影响链的安全。
- 建议: “自动继续”行移到出口、确认推回时再显示；`nudgeCheck` 只做判定。门控不通过时，按 hint 显示并记 `hinted`。

## 覆盖缺口与限制

- 未运行任何测试。PSF16、PSF17 由代码与计划逐字推演得出。
- 没有核对 ptytest 的状态行计数在重绘时是否会重复计数。计划说“屏幕状态行”，按 AGENTS.md 应以屏幕模型判断，视为实施细节。
- PS1–PS8 的关闭由 Standards/Governance 轴判断，本报告只在涉及可执行性时核对（PS1 并入 PSF2）。
- `ⓜ` 用真实 Runner 的 ctx 读 `TurnHops` 是否可行，按 `runner.go:597` 推断，未逐行追到 provider 调用。

## 结论

PASS。第 1 轮唯一的 `CORE_BLOCKING`（PSF1）已关闭：推回证据改为回合内局部值，出口要求正常完成，并有失败与取消子用例和 RV12。0.2 新写的 `nextPush` 时序、`interruptStopWait` 抽取、后台 Stop 的说法、⑤ 的请求计数 2、`dispatchConfigReader` 的副作用都已核对，没有新的阻断。

剩余 4 条 CORE_CORRECTIVE（PSF3 残留、PSF16、PSF17、PSF18）都不改变用户可见结果，user_visible_effect 均为 false。其中 PSF16、PSF17 是测试断言与实现语义矛盾，照写会让子 agent 在 T2、T4 失败停下，建议在计划批准前修正。

## 剩余风险与后续

- PSF16、PSF17 修正前，T2 的 ⓔ、ⓝ 与 T4 的 ⑤⑧ 按现文写不出能通过的断言。
- 手工把 `agents.nudge_chat` 写成非法值后，`config get`/`config list` 的 `agents.*` 键会报错，与现有 typed reader 的行为一致；修复命令可用。
- 后台 Stop 与 auto 并用时，较慢的 Stop 可能被推回回合的 Stop 取代（计划已写明）。
- 不带问号的等批准句仍会被 auto 推一次，由 `suga-anus` 处理。

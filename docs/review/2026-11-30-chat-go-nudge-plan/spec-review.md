<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge` 实施计划 评审（Spec/Executability 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `a3225c6a`；subject `docs/plans/2026-11-30-chat-go-nudge-plan.md`；依据设计 `docs/design/2026-11-30-chat-go-nudge-design.md` Draft 0.3（已获用户批准，0.3 修订未经评审复核）；issue `suga-cx70`
- 修订版本: Draft 0.1
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY）。没有参与设计或计划编写；没有读 `docs/review/2026-11-30-chat-go-nudge-plan/standards-review.md`
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴（分层、代码组织条目、暴露度定档、评审预算与仪式）；`suga-anus`（短句收尾漏判）；实施代码本身

## 输入与方法

- 规范: `idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，BOUND，FULL，17 个资源，delivery `s2:C0TJVugR8Kpr8ZAERo543A`，payload 已完整读取，sha256 核对一致（`6fd93d67…1c157`）；仓库 `AGENTS.md`。
- 已读：被评计划全文（301 行）；设计 0.3 全文（236 行）；设计第 2 轮 spec 报告（背景）。
- 对照代码（逐条推演）：
  - `internal/chat/chat_turn.go` 全文（`runTurn` :155-182、`steerTurn` :186-195、`runOneTurn` :202-438，含 held 消息 :206-211、`turnHops` :226-227、`completed`/`cancelled` :333-344、`nudgeHint` 调用 :388、Stop 发出 :397-408、插话续跑与打断等待 :429-437）。
  - `chat.go:515-535,560-718`（bgStop 装配、退出时打断等待、主循环与 `:compact`）。
  - `steering.go:150-290`（`insert` 的退回/就地执行分支在 turn 输入 goroutine 中运行）；`followup.go:1-130`；`stop_background.go` 全文；`chat_usage.go` 全文（`commandUsageReply` :348-365）；`chat_nudge.go` 全文；`chat_rewind.go:81-114`；`chat_undo.go:144-176`；`chat_dirs.go:102-107`。
  - `internal/personal/nudge.go:1-60,130-295`；`segment_handoff.go:134-157`；`context.go:264-270,348-356,450-463`；`runner.go:347-359,597,727-782`（grep）；`hops.go`（grep）。
  - `internal/cli/nudge.go` 全文；`nudge_test.go`（grep 常量与函数引用）。
  - `internal/config/agents.go:20-81`；`settings_registry.go:190-210,618-655,756-757`；`settings_registry_readers.go:300-335`；`settings_protected_test.go:1-40,100-140,258-272`；`config_candidate.go`（grep）；`internal/cli/config.go:60-100,215-240`；`internal/hooks/hooks.go:87-101,145-150`。
  - 测试设施：`internal/chat/steering_test.go:1-170`、`chat_hooks_test.go`（grep fakeHookClient）、全部 `runTurn(` 测试调用点（grep）；`test/ptye2e/chat_nudge_test.go` 全文、`fakellm_test.go:15-130,324-480`、`chat_turn_test.go:265-300`（`waitTurnEnd`）、`chat_timeline_test.go`（grep）；`Makefile` smoke 目标。
  - 文档同步面：`README.md:75-76,119`、`skills/suga-guide/references/chat.md`、`config.md`（grep）、`store/types.go:125-135`。
- 方法：把每个任务的签名、字段、调用点和测试落到上述代码路径上推演，核对能否编译、能否按写法实现、测试与反向验证能否真的失败；对 auto 链状态在 `:go`、推回、投递、Tab 排队、取消/失败、后台 Stop 之间逐条走一遍。未运行测试，未改任何文件。

## 验收标准

- 计划忠实落实设计 0.3 的 D1–D5、“验证”与“反向验证”，可追溯性表属实。
- 每个任务的动作在现有代码上可实现、文件范围完整；测试与反向验证能编译且断言能命中。
- 并发与跨回合状态（模式原子值、`last`/`note`/`pending`、链计数、bgStop）没有未定义行为。
- 单文件 ≤1000 行。
- `CORE_BLOCKING` 只限 BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY，带 necessity proof。

### 设计条目到任务的核对

| 设计条目 | 计划落点 | 核对结论 |
|---|---|---|
| D1 四种情形、附注走 `SystemContext`、`:go 继续` | T2 `goTurn`、`localSystemContext` 三段 | 可实现；`SystemContext` 是一条 user 消息（`context.go:455-456`），③“以 `[suga 附]` 开头”在无 `!!` 时成立 |
| D1 证据失效（新回合、`:rewind`、`:undo`、`:compact`） | T2 | 可实现：`runRewind`/`runUndo` 成功出口在 `chat_rewind.go:113`、`chat_undo.go:175`；`:compact` 在 `chat.go:673-683` |
| D1 回合中 `:go` 退回 | T2 `steering.go:209` | 可实现 |
| D1 trace（证据逐条 / `go-plan`） | T2 | 可实现 |
| D2 `:nudge` 显示、hint、off、就地执行、原子模式 | T2 | 可实现；非法参数校验的机制写错，见 PSF6 |
| D2 auto：键盘链、跳过条件、问句、上限、续跑出口、排队优先、不取 held 消息 | T3 | 判定可实现；跨回合 `pending` 的生命周期未定，见 PSF1；签名改动的文件范围不全，见 PSF2 |
| D2 Stop 打断并入推回回合 | T3 `interruptStopWait` | 等待型 Stop 可实现（`chat_turn.go:432-435`）；后台 Stop 未考虑，见 PSF7 |
| D2 推回继承 `Hops` | T3 | 能写，但键盘链的 hops 恒为 0，测试无法失败，见 PSF9 |
| D2 Ctrl-C 后不再推 | T3、T4 ⑧ | 意图写了，机制依赖 PSF1；RV10 不能失败，见 PSF3 |
| D3 `agents.nudge_chat` | T2 | `config set` 的校验路径写错、分类表漏改，见 PSF5 |
| D4 提示行 | T2、T4 ① | 可实现 |
| D5 共用代码、golden、别名 | T1 | 可实现：cli 测试只引用两个常量（`nudge_test.go:56,63,75,186,193`），别名即可保住编译 |
| D5 同步面 | T1、T2、T4 | README、注释、`store/types.go` 都在；内置 `suga-guide` 技能文档漏掉（设计同样漏掉），见 PSF8 |
| 验证 ①–⑧、真实 provider | T4、T5 | 场景可用现有 fakellm/vtscreen 加一个模式实现；auto 链的等待点没写，见 PSF4 |
| 反向验证 8 条 | RV1–RV11 | RV10 不能失败（PSF3）；RV2、RV3 换成单测目标（PSF11） |

### 可追溯性表核对

表中 D2 auto 行的“ptye2e ⑤⑧ + RV9、RV10”不属实：RV10 无法让⑧失败（PSF3）。“D2 auto（… Hops …）”对应的 ⓜ 子用例无法失败（PSF9）。“D2 非 auto … ⓗⓘⓙ + RV3”中 ⓘ 的“不调用 `NudgeFindings`”不可观测（PSF10）。其余行属实。

### 文件行数

`chat.go` 现 945 行。T2 加 `:go`、`:nudge` 两个 case、`:compact` 清证据一行、启动读配置；T3 改 `runTurn` 调用。按现有注释密度估计 +20～30 行，仍 ≤1000。计划没写启动读 `agents.nudge_chat` 的代码放在哪里，建议放进 `chat_go.go` 的初始化方法，`chat.go` 只留一行调用（并入 PSF2 的建议）。`chat_turn.go` 438 行，T3 后约 480 行。

### SR1301 安全核对

- 鉴权：不适用。没有新入口；`:go`/`:nudge` 只走键盘路径（`chat.go:646` 先拦 injected；`insert` 只收键盘行）。
- 注入防护：已核对。auto 只续跑键盘链，次数有上限；但 PSF1 的未定状态会让失败的推回回合无限重开，属于失控循环，按 BUG 记。
- 秘密不进日志/输出：已核对。附注与证据同源于现有 trace 与提示，没有新的泄漏路径。
- 入参校验：已核对。`:nudge` 参数校验机制写错（PSF6）；`agents.nudge_chat` 的写入校验路径写错（PSF5）；提示行清洗只能落在证据上（PSF12）。
- 资源归属：已核对。证据与计划都取 `s.sessionID`。

## 发现

### PSF1 [HIGH] 跨回合的 `s.nudge.pending` 没写清空时机，回合末的推回出口也不看 `completed`；照写实现时，失败或取消的推回回合会无限重开推回回合（CORE_BLOCKING · BUG）

- 证据:
  - 计划 T3 第 213 行：`nudgeCheck` 的 auto 分支“有结果时……把结果暂存 `s.nudge.pending`；没有结果时走 hint 显示”，没写没有结果时清空 `pending`。
  - 第 214-217 行：`runOneTurn` 末尾“若 `s.nudge.pending` 非空且 `len(backs)==0`”就返回推回 `steerTurn`，没写消费后清空，也没写要求本回合 `completed`。
  - 代码：`nudgeHint`（将来的 `nudgeCheck`）只在 `runErr == nil` 且未 yield 的分支里调用（`chat_turn.go:378-391`）；失败或取消的回合走 `:348-373`，再落到 `:411-419`，正好经过计划指定的推回出口位置。`NudgeFindings` 对非完成回合返回 nil（`nudge.go:214`），不会刷新 `pending`。
  - 第 218 行写了意图“取消（Esc/Ctrl-C）或失败的回合 `completed=false`，不推”，但 `completed` 只是 `decideAutoPush` 的输入，而 `decideAutoPush` 只在 `nudgeCheck` 里算，失败回合根本走不到。
- 影响: 设想键盘回合命中 promise，`pending=[promise]`，推回回合 2 因 provider 故障失败，`pending` 仍是上一回合的值。于是又返回推回回合 3，回合 3 再失败，如此循环。末尾只“按 `NudgePushBucket` 计数”，不再过 `NudgePushes`，所以上限也拦不住。用户只能连按两次 Ctrl-C 退出 chat。完成的推回回合命中后已到上限时也一样：`decideAutoPush` 为空，`pending` 却留着旧值，于是继续推。现有测试里，ⓜ“推 2 次后只提示”能抓到后一种；失败回合这条路径没有任何测试覆盖；取消路径只有在⑧用假模型请求数判断“不再推”时才能抓到（⑧只写了 trace `pushed` 一条，而 stale 推回不写 trace，见 PSF3）。
- necessity proof:
  - core_acceptance: 设计 D2“推回回合里按 Ctrl-C 与普通回合相同，取消后不再继续推”，以及“跳过条件与 run 相同（……失败、被取消的回合不推）”“次数上限与 run 相同”；安全第 2 条“链内有次数上限”。
  - necessary_causal_chain: 照计划实施，把 `pending` 作为 chatState 字段，只在有结果时写入 → 推回回合失败或被取消 → `nudgeCheck` 不运行，`pending` 留着旧值 → 末尾出口看到非空的 `pending`，返回推回 → 用户在 auto 模式下遇到 provider 故障时，chat 不停地重开 `[收工检查]` 回合，越过次数上限。
  - minimal_owner: 计划 T3 动作第 213-218 行，加 ⓜ 的一个子用例。
  - deletion_alternative: PASS。删掉跨回合字段即可关闭：`nudgeCheck` 返回本回合要推的证据，作为 `runOneTurn` 的局部变量带到末尾出口；出口同时要求 `completed && !cancelled`。不需要新机制。
  - scope_effect: 无新增 Module、Interface、Schema、state、lifecycle、authority 或外部动作，只是删去一个跨回合状态。
- 建议: T3 改为“`nudgeCheck` 返回本回合的推回证据（局部变量），只在 `completed` 的回合非空；末尾出口用该局部变量，不设 `s.nudge.pending` 字段”。如果保留字段，就写明在 `runOneTurn` 开头清空、末尾取走即清空，并且出口要求 `completed`。ⓜ 加子用例：auto 推回回合由假 provider 返回错误（或取消）后，`Run` 调用次数不再增加。再加反向验证：去掉清空或门控，该子用例失败。

### PSF2 [MEDIUM] T3 改 `runTurn`/`runOneTurn` 签名会破坏 6 处测试调用和 `chat.go`，与文件范围和“插话用例不改即过”矛盾（CORE_CORRECTIVE）

- 证据:
  - 计划第 190、194 行：`runOneTurn` 加参数 `push bool`，`runTurn` 加参数 `push bool`，主循环改成 `runTurn(line, true, nil, true)`。
  - T3 的文件只列了 `chat_go.go`、`chat_go_test.go`、`chat_turn.go`（第 188 行）。任务书约束“只改本任务文件”（第 97 行）。
  - 现有测试直接调用 `runTurn(…, …, …)` 三参数版本：`chat_delivery_test.go:104,125,138,198`、`delivery_images_test.go:140`、`session_message_test.go:142`、`steering_test.go:139`。主循环调用在 `chat.go:709`。
  - `hasFollowUp` 要加在 `followup.go`（第 213 行），这个文件也不在 T3 范围里。
  - 第 230 行又写“插话路径的既有用例（`steering_test.go`、`chat_hooks_test.go`）不改即过”。
- 影响: sonnet 子 agent 按任务书执行时，要么越出文件范围，要么因编译失败按 fail-closed 停下。执行路径不唯一。
- 建议: 不改 `runTurn` 签名。主循环在调用前设置一个字段，例如 `s.nudge.nextPush = true`，由 `runOneTurn` 开头取走；或者新增 `runPushTurn(line)` 包装，内部复用循环。这样 `chat.go` 只改 `:go` 这个 case（T2 已在范围内），现有测试保持不变。如果坚持改签名，就把上述 4 个测试文件、`chat.go` 和 `followup.go` 列入 T3，并删掉“不改即过”。

### PSF3 [MEDIUM] ⑦⑧ 的“之后不再推”无法区分对错，RV10 不可能让⑧失败（CORE_CORRECTIVE，user_visible_effect: false）

- 证据:
  - T4 的假模型脚本是“建计划……以‘写 T5 单测。’结束”（第 239 行），这句不会命中 promise（cx70 的现象，`suga-anus` 另修），只会命中 plan_open 或 unverified_write。这两类共用一个桶，上限 1（`cli/nudge.go:26,87`）。所以第一次推回之后，无论 `:nudge hint` 生效与否、Ctrl-C 后链是否清除，都不会再推。
  - RV10“让取消回合也判为 completed”：取消的回合走 `runErr != nil` 分支（`chat_turn.go:348-373`），根本不调用 `nudgeCheck`；即使走到，`NudgeFindings` 对非 `RunCompleted` 也返回 nil（`nudge.go:214`）。所以⑧在这个变异下照样通过。
  - ⑧ 只断言“trace 中 `pushed` 只有一条”。PSF1 的 stale 推回不会写 trace，这条断言抓不到它。
- 影响: 设计反向验证“Ctrl-C 后不清除 auto 链，⑧失败”实际没有落实。⑦ 的“之后不再推”也只是同义反复，真正被测的只有“假模型没收到这一行”。
- 建议: ⑦⑧ 的假模型回复改为命中 promise（例如“接下来我去写 T5 单测。”），这样有 2 次推回额度。断言改用假模型请求计数：⑧ 中断推回回合 1 后，不再出现以 `[收工检查]` 开头的请求。RV10 改为能编译、能命中的变异：“末尾出口不要求 `completed`”或“不清空 PSF1 的推回证据”。

### PSF4 [MEDIUM] ptye2e 在 auto 链里用 `waitTurnEnd` 只能等到第一个状态行，后续输入会落进推回回合（CORE_CORRECTIVE）

- 证据:
  - `waitTurnEnd` 只匹配 mark 之后第一个 `tokens · `（`chat_turn_test.go:278-282`）。
  - auto 时，键盘回合的状态行在 `chat_turn.go:389` 打印，然后推回回合立刻开始，又会打出一个 `tokens · `。
  - 计划只写了“回合结束用 `waitTurnEnd`”和“推回回合用假模型的延迟回复撑住”（第 239、246 行），没写⑤⑦⑧怎样判断推回回合已开始或整条链已结束。fakellm 现在只有一个全局 `Delay`（`fakellm_test.go:445-452`），按请求内容延迟需要新增能力。
- 影响: ⑤ 在第一个状态行后就检查“再次命中只显示 hint”或直接退出，会与推回回合竞态，造成误判或不稳定；这正是 `suga-ptye2e-wait-pitfall` 的同类问题。⑦⑧ 如果在推回回合开始前输入，测的就不是“推回回合中”。
- 建议: 写明同步点。“推回回合已开始”用 `fake.WaitArrived(n)`，并确认第 n 个请求的 `User` 以 `[收工检查]` 开头；“链结束”用 mark 之后 `tokens · ` 出现的次数（屏幕模型计数），再加 `noTurnAfter`。fakellm 追加一个字段，只对 `[收工检查]` 请求加延迟。

### PSF5 [MEDIUM] `agents.nudge_chat` 的写入校验路径写错，分类测试也漏改（CORE_CORRECTIVE，user_visible_effect: true）

- 证据:
  - 计划第 146 行写“readers 的 `agents.*` case 加该键，`suga config set` 的非法值由同一函数拒绝”。但 `config set` 写入前的校验是 `ValidateConfigCandidate` → `ValidateConfigKey` → `dispatchConfigReader("agents")` → `ReadAgentSettings()`（`config_candidate.go:41`，`settings_registry.go:654,756-757`）。`ReadAgentSettings` 不读 nudge 键（`agents.go:49-80`）。
  - `settings_registry_readers.go:310-320` 那个 case 只在写入之后的 `ReadConfigValue` 回读时才用到（`internal/cli/config.go:91`）。
  - 照计划实施，`config set agents.nudge_chat bad` 会先把非法值写进 config.yaml，回读时才报错。ⓚ 只断言“报错”，所以能通过。现有 `agents.nudge` 也是这个情况（不在本计划范围）。
  - `TestProtectedClassification`（`settings_protected_test.go:10-16,304`）要求每个注册键都有分类，否则失败。T2 的文件列表没点名这个文件，也没定分类。按 `agents.nudge` 的先例应为 `tool_pref`，非保护（`:133`）。
- 影响: 非法值被持久化。chat 启动时报错一次并退回 hint，这与 D3“非法值让 `suga config set` 报错”的意图（拒绝写入）不一致。T5 全量测试会因为分类表失败。
- 建议: T2 在 `settings_registry.go:756-757` 的 `agents` 分支里同时调用 `ReadNudgeChatSetting`，或者让 `ReadAgentSettings` 调用它。ⓚ 加一条断言：`config set` 非法值后，配置文件内容不变。把 `settings_protected_test.go` 列入 T2 文件，分类写 `tool_pref`。

### PSF6 [LOW] `:nudge` 非法参数“由 `commandUsageReply` 在主循环拦下”不成立（CORE_CORRECTIVE）

- 证据: `commandUsageReply` 只处理 `-h/--help`、`TakesArgs=false` 和 `:session` 的专用校验（`chat_usage.go:348-365`），不会按 `Options` 校验参数。计划第 168 行写主循环由它拦下非法参数，T2 却只在 `chat_usage.go` 加“命令表两项”。
- 影响: 照写实施，`:nudge foo` 在主循环不会被拦。实际行为取决于 `runNudgeCommand` 的实现，两条路径（主循环、`insert`）可能不一致。
- 建议: 在 `chat_usage.go` 加 `nudgeCommandArgsValid`，仿照 `sessionCommandArgsValid` 接进 `commandUsageReply`；`insert` 复用同一个函数。ⓗ 分别从主循环入口和 `insert` 入口断言 `:nudge foo` 显示用法、模式不变。

### PSF7 [MEDIUM] 后台 Stop（`hooks.stop_background`）下推回的行为没写，也没有测试（CORE_CORRECTIVE）

- 证据: 开启 `hooks.stop_background` 时（`chat.go:528-529`，默认关，见 `hooks.go:150`），`runOneTurn` 不设置 `s.waiting`（`chat_turn.go:401-407`）。block 回复会变成任务通知，送进正在运行的回合（`stop_background.go:17-23,75-79`）；新的 Stop 会杀掉上一个仍在运行的 Stop（`:41-45`）。计划的 `interruptStopWait` 只处理 `s.waiting`（第 216 行），ⓜ 只测了等待型 Stop。
- 影响: 后台 Stop 下，推回回合与上一回合的 Stop 并行；推回回合一结束，它自己的 Stop 就会杀掉上一回合尚未完成的 Stop，块回复可能丢失。这与插话续跑的现状相同（设计说“与插话留下的回合同路”），但 auto 会更频繁地触发。计划没写这一点，ⓜ 也没覆盖。
- 建议: T3 写明“后台 Stop 时不打断、不并入，`StopHookActive` 由 `bgStop.takeBlocked()` 决定，与插话续跑相同”。ⓜ 加一个子用例：`bgStop` 非 nil 时推回照常发生，且不调用 `Interrupt`。可在剩余风险里注明“慢的后台 Stop 可能被推回回合的 Stop 取代”。

### PSF8 [MEDIUM] 同步面漏了内置 `suga-guide` 技能文档；设计 D5 同样漏列（CORE_CORRECTIVE，user_visible_effect: true）

- 证据:
  - `skills/suga-guide/references/chat.md:135-139` 写着“chat **只提示不推回**……不会自动开新回合”，本地命令表（`:11-39`）里没有 `:go`/`:nudge`。
  - `skills/suga-guide/references/config.md:167` 写着“`chat` 只显示一行灰色提示”，配置表也没有 `agents.nudge_chat`。
  - 这两份文档是内置技能，模型回答“suga 怎么用”时会读它们（`skills/embed_test.go:27-28`）。
  - 计划范围（第 31-39 行）和设计 D5（第 189 行）都没列这两份。
- 影响: 合并后，模型会告诉用户 chat 不会推回，也不知道 `:go`、`:nudge` 和 `agents.nudge_chat`。设计 0.3 的同步面本身不完整。
- 建议: T4 加 `chat.md` 的命令表两行与收工提示段，加 `config.md` 的 `agents.nudge` 说明和新键一行。在设计修订记录或计划“剩余”里注明这是设计漏项。

### PSF9 [LOW] “推回回合继承 `Hops`”在键盘链上恒为 0，ⓜ 对应子用例无法失败（CORE_CORRECTIVE）

- 证据: auto 只续跑键盘链。键盘、Tab、带文字 `:go`、键盘插话续跑开的回合，`turnHops` 都是 0（`chat.go:705` 的 `in.hops` 对键盘输入为 0；`chat_turn.go:226-227` 每回合清零）。只有 session 消息开的 injected 回合 hops>0，而这类链不推。
- 影响: `steerTurn.hops` 与 ⓜ“Hops 等于被续跑回合的 hops”永远是 0 == 0，没有能让它失败的变异。这只是多一个字段，不影响用户结果。
- 建议: 按删除优先，去掉 `steerTurn.hops`。ⓜ 改为断言推回回合 `TurnHops(ctx)==0`（假 provider 可从请求 ctx 读到，`runner.go:597`），并在注释里写明“链只由键盘起点开始，因此 hops 恒为 0”。如果保留字段，就在计划里承认这条测试是不变式检查，不算反向验证项。

### PSF10 [LOW] ⓘ“不调用 `NudgeFindings`”不可观测；“记录型假 runner”实为真实 `Runner` 加假 provider（CORE_CORRECTIVE）

- 证据: `chatState.runner` 是具体类型 `*personal.Runner`（`chat_turn.go:32`），chat 测试用 `newCLITestRunner` 加假 provider（`steering_test.go:97-113`），无法计数 `NudgeFindings` 的调用次数。
- 影响: ⓘ 照字面写不出来。改为“trace 无 `nudge` 事件、屏幕无提示行”即可实现，RV3 仍能命中。
- 建议: ⓘ 去掉“调用次数”，只断言事件数与输出。ⓜ 写明“真实 `Runner` + 记录请求的假 provider（参照 `gateProv`）+ `fakeHookClient`”。

### PSF11 [LOW] RV2、RV3 改到了单测，设计要求的③⑥反向验证没有执行；RV2 只覆盖一个变异位置（CORE_CORRECTIVE）

- 证据: 设计反向验证写“附注拼回 `Prompt`，③失败”“off 仍写 trace，⑥失败”（设计第 222、228 行）。计划改成 ⓔ、ⓘ（第 182 行）。ⓔ 只测 `goTurn` 的返回值；如果拼回发生在 `runOneTurn`（把 `note` 拼进 `Prompt` 而不是 `SystemContext`），ⓔ 照样通过，只有 ③ 或 ⓖ 能抓到。
- 影响: 端到端的③⑥没有经过“确认会失败”这一步，`runOneTurn` 侧的变异也没覆盖。
- 建议: RV2 增加 `runOneTurn` 侧的变异并以③为目标；RV3 同时确认⑥失败。或者在可追溯性表里写明“以单测代替”及其理由。

### PSF12 [LOW] 显示清洗的对象写得含混：提示行只显示证据，不显示规则名（CORE_CORRECTIVE）

- 证据: `nudgeHintText` 只拼 `Evidence`（`chat_nudge.go:26-31`），auto 行设计为 `⚠ <证据> · 自动继续`。计划第 155 行写“证据经 `termtext.Clean`，单条规则名截到 40 rune 的清洗只在显示处做”，可是显示处没有规则名。设计安全 2a 的“规则名截到 40 rune”在 chat 显示上没有落点。另外，`render.Hint` 本身不清洗（`render.go:669-672`），promise 证据含模型原文。计划也没有清洗的测试。
- 影响: 实现者不知道要截什么；证据清洗缺少回归保护。
- 建议: 写明“提示行与 auto 行对每条证据做 `termtext.Clean`；规则名不显示，2a 的 40 rune 截断不适用”。ⓔ 或 ⓗ 加一条含控制字符的证据用例。

### PSF13 [LOW] `pushed` trace 在 `nudgeCheck` 时写入，早于第二次 Ctrl-C 退出判断；部分到上限的证据既不记 `pushed` 也不记 `hinted`（CORE_CORRECTIVE）

- 证据: 计划第 213 行在 `chat_turn.go:388` 附近记 `pushed`；推回实际在 `:411-416` 的 `turnEnd.exited` 判断之后才返回。另外，当 `decideAutoPush` 只返回部分证据时（例如 promise 仍有额度、plan_open 已满），剩下的证据既不记 `hinted` 也不显示。
- 影响: trace 可能出现 `pushed`，后面却没有推回回合；部分证据在 trace 中消失。run 也只记推回的那些，但 run 没有“提示”这条通道。
- 建议: `pushed` 改在出口真正返回推回时写入（与 PSF1 的局部变量一起带过去）。写明未推的证据按 hint 处理（记 `hinted`，显示在同一行或另起一行）。

### PSF14 [LOW] CAP-06 说“两处共用”，打断 Stop 等待的同类代码实有三处（CORE_CORRECTIVE）

- 证据: `chat_turn.go:432-435`、`followup.go:122-125`（`takeFollowUp`）、`chat.go:562-564`（退出时）。计划第 65 行只抽取两处。
- 影响: 不影响正确性；同类没有收全，以后改一处容易漏另两处。
- 建议: `interruptStopWait` 同时替换 `takeFollowUp` 中那处；退出时那处不清 `s.waiting`，保留或一并改成调用，由实施者决定并写明。

### PSF15 [LOW] 用 Tab 排队的 `:go`/`:nudge` 会作为普通消息发给模型（DEFERRED_ENHANCEMENT）

- 证据: `queueFollowUp` 只拒绝 `!` 本地命令（`followup.go:100-108`）；排队行由 `runTurn` 当作普通回合执行（`chat_turn.go:165-171`），不经过命令分发。`:undo` 等现有命令也是这样。
- 影响: 回合中按 Tab 排 `:go` 会把字面 “:go” 发给模型。这是所有命令的现状，设计 D1 只约定了 Enter 路径。
- 建议: 不在本计划处理；如需要，另开 issue，统一处理 Tab 排队的 `:` 命令。

## 覆盖缺口与限制

- 未运行任何测试或构建。结论来自代码推演；`config set` 写入后才报错（PSF5）也是按调用链推出，没有实际执行。
- 没有逐条核对 i18n 目录现有键名，也没有核对 `chat_usage_test.go` 里 `:help` 的 golden 期望；计划写了“既有用例更新后通过”，视为可执行。
- 时间线③依赖 `suga inspect timeline --json`（`internal/cli/timeline.go`，`chat_timeline_test.go` 已有用法）。没有核对 `SystemContext` 是否会以 request 节点进入时间线；③本身会暴露这一点。
- Standards/Governance 轴（含 GR107–GR110、代码组织、仪式成本）不在本报告范围。

## 结论

BLOCKED。有 1 条 `CORE_BLOCKING`：PSF1，`pending` 生命周期未定，失败或取消的推回回合会无限重开推回，越过次数上限。修法是删掉跨回合字段，改用局部变量，出口要求 `completed`，并补一个失败子用例；不扩大范围。

设计 0.3 在代码上可行。等待型 Stop 的打断与并入可以复用 `chat_turn.go:432-435`，链判定、排队优先、不取 held 消息都能落在 `runOneTurn` 内。不可行或多余的只有两处：“继承 Hops”在键盘链上恒为 0（PSF9）；同步面漏了内置技能文档（PSF8）。另有 7 条 CORE_CORRECTIVE（PSF2–PSF8），应在计划批准前修正，其中 PSF2、PSF5 直接影响子 agent 能否按任务书执行。

## 剩余风险与后续

- 修订后请做一轮闭合确认，范围限于 T3 的推回出口、⑦⑧、RV10 和 T2 的配置校验。
- 后台 Stop 与 auto 并用时，较慢的 Stop 可能被推回回合的 Stop 取代（PSF7）。修订后仍应写进剩余风险。
- `agents.nudge` 也有“非法值先写入、回读才报错”的问题（PSF5 证据），不在本计划范围，建议另开 issue。
- 不带问号的等批准句仍会被 auto 推一次（设计第 2 轮已记），由 `suga-anus` 另行处理。

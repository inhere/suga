<!-- template_id: review; template_version: 1.2.0 -->
# suga cx70 chat `:go` 与 `:nudge` 设计 Standards/Governance 评审（第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `94b03932`；subject `docs/design/2026-11-30-chat-go-nudge-design.md`（issue `suga-cx70`）
- 修订版本: Draft 0.1（182 行）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与设计撰写）
- 日期: 2026-11-30
- 排除项: Spec/Executability 轴（另有报告）；Q1 的取舍（交用户决定）；实施计划（尚未编写）

## 输入与方法

- 规范：`idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode`，结果为 BOUND、FULL、17 个资源，`payload_sha256` 核对一致（WP 根下 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`）；写报告前 `idevstd resolve --response verify` 返回 `UNCHANGED`。另以仓库 `AGENTS.md` 为规范。
- 读取范围：被评设计全文；背景设计 `docs/design/2026-10-22-nudge-design.md` 全文；`AGENTS.md` 全文；格式参考 `docs/review/2026-11-30-session-timeline-plan/standards-review.md`。
- 对照代码核对（HEAD 即 `94b03932`，该提交只加了设计文档）：`internal/cli/nudge.go` 全文、`internal/cli/nudge_test.go`（常量与提示文字的引用）、`internal/chat/chat_nudge.go` 全文、`chat_turn.go:27/155-200/375-400`、`chat.go:630-717`、`chat_usage.go:21-41`、`followup.go:110-120`、`internal/personal/nudge.go` 的函数索引与 `:280-295`、`segment_handoff.go:134`、`internal/config/agents.go:25-40`、`settings_registry.go:200`、`settings_registry_readers.go:310/316`、`internal/acpserver/server.go:365-380`、`internal/wiring/capabilities.go:415-437`（nudge 规则分层加载）、`README.md:76/119`、`test/ptye2e/chat_nudge_test.go`、`Makefile:130-150`；所有涉及文件的行数（GR104）；`git tag`、`git remote -v`。
- 运行：`idevstd script validate_document --kind design <subject>`，结果 `ok:true, errors:[]`。日志在 WP 的 `tmp/review/suga-cx70-design-r1/`。没有运行 Go 测试。

## 验收标准

| 规则 | 结果 |
|---|---|
| 结构（SR1104/SR1138、design 模板 1.2.0） | 已核对：首行模板标识、修订记录、思考模式、核心目标、scope freeze、背景、事实、名词、范围、方案、架构、流程、决策、待确认、安全与回滚、验证、Gate 齐全；validator 通过 |
| AGENTS.md 分层 / L1 | 已核对：改动都在 `internal/*`，不碰 `pkg/agentcore`；新导出的 `NudgePrompt`、`NudgePushes`、`OpenPlanSteps` 在 `internal/personal`，不是公开包 |
| GR104 / L2 | 已核对：`chat.go` 945 行，只加两个分发分支（约 10 行），新逻辑放 `chat_go.go`；`chat_turn.go` 438、`internal/personal/nudge.go` 295、`settings_registry.go` 790、`settings_registry_readers.go` 645，余量足够 |
| GR107/GR108/GR110 | 不适用：不新增 CLI 入口与装配；`agents.nudge_chat` 走现有 `suga config` 注册表 |
| GR109 | 已核对：新增的写入只有 trace 事件，复用 `personal.RecordNudge` |
| SR2002 / L3 测试写法 | 已核对：L3 写明 goutil `assert` 与 `t.Run` |
| AGENTS.md ptye2e / L4 | 部分：六个端到端场景和五条反向验证已列；Tab 排队优先、Ctrl-C 取消、`:session` 保持模式没有交互验证，见 SG5；反向验证第 1 条不会失败，见 SG3 |
| 三项目分工 / L5 | 已核对：属 suga 会话与回合；gofer 走 run、xhen 走 SDK 的说法与 AGENTS.md:21-25 一致；run 侧只是等价搬移，由 SG3 的 characterization 保证 |
| 代码归属与重复实现（SR1403/SR1405） | 推回文案和上限移到 `internal/personal` 共用，消除了 chat 再写一份的风险，归属合理；`OpenPlanSteps` 复用 `latestPlan`（`segment_handoff.go:134`）、`latestPlanModel`、`openPlanSteps`，没有新实现。auto 循环的归属不清，见 SG2 |
| SR1409 暴露度 | 不成立，见 SG1 |
| SR1301 | 鉴权：不适用（无新认证面）。注入：命令只认键盘输入，已核对 `chat.go:646-651`；但工作区规则文件的内容会进 auto 推回回合，见 SG4。秘密：不适用（不新增秘密处理）。入参校验：`:nudge` 参数与 `agents.nudge_chat` 非法值报错，已核对。资源归属：不适用 |
| 回滚 | 已核对：删新文件、撤注册点与配置键；配置键删除后变未知键的影响写进 CHANGELOG，可接受 |
| 治理成本 | 已核对：设计 182 行，对应约 8 个源文件、一个配置键和两条命令；在 Full 暴露度下两轴、第 1 轮全 PASS 即止的预算成比例 |
| 公开仓库 | 已核对：`origin = github.com/inhere/suga`；全文没有邮箱、主机路径或业务名；会话 ID `sg_rnk9s` 只是随机标识 |

### 引用核对（同类穷尽）

| 引用 | 结果 |
|---|---|
| F1 `internal/cli/nudge.go:20-26` 上限 | 正确（常量块 `:19-27`） |
| F1 `nudgeAfterTurn` `:43` | 正确 |
| F1 `nudgePrompt` `:113` | 有误：函数在 `:110`，提示文字在 `:112`；另外文中引的提示文字漏了结尾句“不要重复已经完成的工作；确实交付完毕时，直接说明原因后结束。”（`:116`），见 SG6 |
| F2 `chat_nudge.go:13`、`chat_turn.go:388`、背景设计 `:31` | 正确 |
| F3 `server.go:371-377` | 正确 |
| F4 `chat_turn.go:155` `runTurn`、`followup.go:115` `takeFollowUp` | 正确 |
| F5 `chat.go:640-700` 分发、`chatCommandSpec` 在 `chat_usage.go` | 正确（switch 在 `:643-703`；表在 `chat_usage.go:41`） |
| F6 `personal/nudge.go:137` `openPlanSteps`、`:226` `latestPlanModel` | 正确，均未导出 |
| F7 `agents.go:30`、`settings_registry.go:200` | 正确（`:30` 是 `ReadNudgeSetting` 注释起始，函数在 `:33`）；读取器还要改 `settings_registry_readers.go:310/316`，设计用 `settings_registry*.go` 已涵盖 |

## 发现

### SG1 [MEDIUM] 暴露度写成 “Standard”，不是 SR1409 的档位，理由与正文也不符

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 设计 L10 写“暴露度：Standard”。SR1409 只有低暴露度、本机工具档和 Full（高暴露）三档，且“暴露度判定须引用可核实的仓库/发布事实”，不明时按 Full。仓库事实：`origin` 是公开的 `github.com/inhere/suga`，最新 tag `v0.59.0`，README 有对外安装说明；同仓库的 `docs/design/2026-11-29-agent-model-param-design.md:81` 已据此判 Full。L10 和 L181 的理由“提示文字与 run 现有的相同”也不成立：D1（L107、L109）新增了 `[继续] 计划还有 N 步未完成：…` 和 `[suga 附] 计划未完成：…` 两段模型可见文字，run 里没有。
- 影响: L11 选的仪式（两轴、ledger、第 1 轮全 PASS 即止）实际与 Full 一致，所以没有绕过 Gate；但暴露度一行既不是规则里的档位，也没有引用事实，Gate 处无法核对，后续设计容易照抄成“Standard 档”。
- 建议: L10 改为“暴露度：Full（仓库公开、推 tag 发 release、README 对外安装，SR1409 按不明处理）”；理由里删掉“提示文字与 run 现有的相同”，改为写明 D1 新增的两段文字及其长度上限。L181 同改。

### SG2 [MEDIUM] auto 推回循环放在哪里没有定，与 `runTurn` 的续跑循环和 Stop hook 的先后关系不明

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: true`
- 证据: 架构表 L86 把“auto 推回循环”放在新文件 `chat_go.go`；关键流程 L96 写“`runTurn(NudgePrompt, injected=true)` → 回到 3”。真实代码里，回合结束后的续跑已经是 `runTurn` 内的循环（`chat_turn.go:155-180`：先跑插话留下的回合，再 `takeFollowUp` 取 Tab 排队）；提示行 `nudgeHint` 在 `runOneTurn` 里（`chat_turn.go:388`），其后才跑 Stop hook（`:397` 起），Stop hook 可以阻止结束并给出下一条输入（`chat.go` 的 `chatInput.stopDone/injected`）。设计 D2（L124）只说“排队或插话留下的回合优先”，没提 Stop hook 给出的输入，也没说 auto 判断挂在 `runTurn` 循环的哪一步。
- 影响: 照文档实施，可能在 `chat_go.go` 里再写一个调 `runTurn` 的外层循环，与 `runTurn` 自己的续跑循环形成两套“回合结束后接着跑什么”的逻辑（重复实现）；配了 Stop hook 的会话里，auto 推回与 hook 给出的下一条输入谁先跑，不同实现结果不同，用户看到的回合顺序不同。
- 建议: 写明 auto 判断放在 `runTurn` 循环中 `next == nil` 且 `takeFollowUp` 为空之后（`chat_go.go` 只提供“是否推、推什么”的函数，不另起循环）；写明 Stop hook 阻止结束或给出输入时不推（与“用户输入优先”同理），并补一条对应的单测或 ptye2e 断言。这一条也请 Spec 轴核对执行唯一性。

### SG3 [MEDIUM] run 侧等价搬移的 characterization 不成立：现有 cli 测试不断言提示文字，却直接引用要搬走的常量

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 总体方案 L75 与验证 L161 写“run 的行为不变，由现有 cli 测试不改即过来保证”；反向验证 L172 写“把推回提示改回 cli 本地副本并改一个字，cli 测试失败”。实测：`internal/cli/*_test.go` 里没有任何断言包含“收工检查”或提示正文（`grep` 只命中 `rules_doc_test.go:65` 的章节标题判断），所以改一个字 cli 测试不会失败；同时 `internal/cli/nudge_test.go:56/63/75/186/193` 直接引用未导出常量 `maxNudgePromisePushes`、`maxNudgeUnverifiedPushes`，按 D5（L141）把常量移到 `internal/personal` 后，这些测试必须改，“不改即过”也做不到。
- 影响: 搬移若改了提示文字（run 是 gofer job 的入口，模型可见），没有任何测试能发现；反向验证第 1 条会“通过”而失去意义。按 SR1409，内部等价搬移须把 characterization 与基线回放列为必含验收。
- 建议: ① 搬移前先在 `internal/cli` 加一条逐字断言 `nudgePrompt` 输出的测试并提交作为基线，搬移后同一断言改指向 `personal.NudgePrompt` 仍通过；② 写明常量的处理：cli 保留 `const maxNudgePromisePushes = personal.MaxNudgePromisePushes` 之类的别名，或明确 cli 测试只改常量名；③ 反向验证第 1 条改为“改 `personal.NudgePrompt` 一个字，基线断言失败”。

### SG4 [LOW] 安全一节漏了工作区规则文件：仓库里的 `.suga/nudge-rules.yaml` 内容会进 auto 推回回合

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 安全第 1 条（L152）写“外部来源无法借此让模型自动继续”。收工检查的规则按 内置 → `$SUGA_HOME/nudge-rules.yaml` → `<workspace>/.suga/nudge-rules.yaml` 分层加载（`internal/wiring/capabilities.go:415-425`，README.md:76），而推回提示逐条写入 `finding.Rule` 与 `finding.Evidence`（`internal/cli/nudge.go:114`）。所以工作区仓库自带的规则文件可以决定 auto 模式是否推、推回回合里写什么规则名。F 节没有列出这一层。
- 影响: 有上限（每段 2+1 次）且 auto 须用户开启，run 早已如此，所以不构成新的安全边界；但设计的安全结论比事实更绝对，评审者和实施者会据此跳过这条注入面的测试。
- 建议: F 节补一条规则分层的事实；安全第 1 条改为“命令只能从键盘触发；auto 推回的内容来自已加载的规则（含工作区规则文件），与 run 相同，受次数上限约束”。

### SG5 [LOW] 交互行为的验证缺口：Tab 排队优先、Ctrl-C 取消、`:session` 切换保持模式

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: AGENTS.md:32-33 要求 chat 输入、Ctrl-C 等交互改动走 `test/ptye2e`，只在交互式 chat 出现的行为不留给人工。D2 定了三条交互行为：排队或插话优先（L124）、推回回合 Ctrl-C 后不再推（L126）、`:session` 切换时保持模式（L127）。验证一节对第一条只写“对应单测失败”（L175，未指明测试），后两条没有任何测试。
- 同类穷尽: D2 的交互约束共五条（L122-L128），跳过条件与上限有 ⑤ 覆盖，`agents.nudge off` 优先有 chat 单测覆盖；上面三条是全部缺口。
- 影响: auto 模式最需要防的就是“用户想停却停不下”，这几条没有自动验证。
- 建议: ⑤ 扩成两段：auto 下 Tab 排队一条消息，断言先跑排队消息且假模型没收到 `[收工检查]`；推回回合中发 Ctrl-C，断言之后不再推。`:session` 保持模式用 chat 单测即可。

### SG6 [LOW] 文中事实与随附文档的小偏差

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: ① F1 `nudgePrompt` 行号写 `:113`，实际 `:110`，且引文漏了结尾句（`internal/cli/nudge.go:116`）。② D1 L113 说“不带文字的前两种”都写 `action=pushed` 的 `nudge` 事件，但第二种（只有未完成步骤、没有收工证据）没有 `NudgeFinding`，而 `personal.RecordNudge`（`internal/personal/nudge.go:290`）要求一条 finding 提供 `rule/kind/evidence`，该事件的 rule 填什么没有写。③ 背景行为在多处写死“chat 绝不自动开回合”：README.md:76（“`chat` only shows a gray `⚠ …` line and never starts a turn”）、`chat_nudge.go:9-12` 与 `chat_turn.go:386-387` 的注释、背景设计 L31；本设计只写了“README 加一句”配置说明（L132）。
- 影响: ② 实施时会临时造一条 finding，trace 的 `rule` 取值各写各的；③ 不改的话 README 与注释会与新行为矛盾（AGENTS.md:39 要求关键逻辑有注释）。
- 建议: ① 改行号并补全引文。② 写明第二种的事件取值（例如 `rule=plan_open`、`kind=plan_open`，evidence 用步骤摘要），或明确不写事件。③ 文件清单加上 README.md:76 的改写、上述两处注释，背景设计顶部加一行“chat 部分由 2026-11-30-chat-go-nudge 修订”。

## 覆盖缺口与限制

- 没有运行 Go 测试或 ptye2e；行号以 `94b03932` 为准。
- i18n catalog（架构表 L90）没有核对具体文件，留给计划写明路径。
- 执行唯一性（`:go` 带文字时附注格式、计数从哪个回合起算对 `suga send` 投递回合是否重置）属 Spec 轴，本报告只在 SG2 涉及组织结构的部分提出。

## 结论

PASS。没有 `CORE_BLOCKING`。六条 `CORE_CORRECTIVE`（SG1–SG6）中 SG2 带 `user_visible_effect: true`，按评审合同，结构类问题须在计划批准前修正；修订后可进行一轮纠正确认。

## 剩余风险与后续

- SG3 是 run 侧（gofer job 入口）唯一的回归保护，计划须把基线断言列为第一个任务的必含验收。
- 暴露度改为 Full 后，Gate 处须按 SR1409 披露仪式成本（评审轮数、报告行数、设计行数）。
- Q1 仍待用户选择；选 B 会改变 run 的自动推回，需重评暴露度与验证。

<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 持续推回与判定小修 设计 评审（standards 轴，第 1 轮）

## 评审目标与范围

- 目标: `docs/design/2026-12-01-go-chain-design.md`（Git root `inhere-tools/suga`，candidate commit `28c10f3c`，subject path 同上）
- 修订版本: Draft 0.1
- 评审者: Claude（独立 standards/governance 轴评审者，未参与本文档起草）
- 日期: 2026-12-01
- 排除项: spec/可执行性轴（另一位评审者负责）；不改设计文档、不提交、不运行 go test。

## 输入与方法

- 规范加载：`idevstd load --delivery semantic --accept-delta --workspace . --task review --agent claude --consumer-mode --thinking-mode rigorous`，exit 0，`binding_status=BOUND`，`status=FULL`，17 个资源；完整读取 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`，`sha256sum` 与 `payload_sha256`（`6fd93d67…1c157`）一致，hash=VERIFIED。另读仓库 `AGENTS.md`。
- 结构校验：`idevstd script validate_document --kind design` → `ok: true`。
- 全文读设计；读上游 `docs/design/2026-11-30-chat-go-nudge-design.md`（L1–L5、治理声明）与 `docs/design/2026-11-30-stall-judge-design.md`（治理声明）。
- 逐条核对 F1–F10，直接读代码：`internal/chat/chat_go.go`、`chat_nudge.go`、`chat_turn.go`、`internal/personal/nudge.go`、`nudge_push.go`、`nudge_stall.go`、`nudge_rules.go`、`segment_handoff.go`、`runner.go`（RunResult）、`internal/stalljudge/judge.go`、`internal/originjudge/judge.go`、`internal/wiring/runtime_build.go`、`origin_guard.go`、`internal/config/thinking.go`、`settings_registry.go`、`internal/cli/nudge.go`、`run.go`。

## 验收标准

SR1103 修订记录；SR1108/SR1408 思考模式、核心目标、scope freeze、review budget；SR1409 暴露度及其可核实事实；SR1101/SR1102 与事实/决策区分；SR1403/SR1405/SR1405.1 最小充分、无静默扩围；GR104/AGENTS 单文件 ≤1000 行、GR107–GR110 与 SR2004 代码组织；AGENTS「验证」一节（ptye2e、反向验证、真实 provider）；SR1301 安全核对；review-contract / review-candidate-loop 的评审产物要求。

## 事实核对（F1–F10）

| ID | 结论 | 证据 |
|---|---|---|
| F1 | 一致 | `chat_go.go:179-218`：带文字原文作 Prompt、附注 `goNote`→`s.nudge.note`；不带文字按证据→计划→`goContinuePrompt` 选择并 `recordNudge`，`chainKeyboard=true`、`nextPush=true`（:214-215） |
| F2 | 一致 | `chat_nudge.go:28-66`（`decideAutoPush`、auto 下 `askStall`）；`chat_go.go:356-375`（`autoPushTurn` 返回 `steerTurn{push:true}`，`autoPushGate`）；`chat_turn.go:454,463-464` |
| F3 | 一致 | `chat_go.go:132-146` |
| F4 | 一致但不足（见 SG3） | `nudge.go:232,236-238`；`OpenPlanSteps` 注释：无计划与读失败都返回空（:235） |
| F5 | 一致 | `nudge_stall.go:30-33,40-41,128`（`pushed[promise] < MaxNudgePromisePushes=2`，`nudge_push.go:15`）；`stalljudge/judge.go:128-136`（“未知”、“用户请求（可信）”） |
| F6 | 一致 | `cli/nudge.go:61` |
| F7 | 一致 | `originjudge/judge.go:41`、`:88` 经 `judgecall.Call` |
| F8 | 一致 | `runtime_build.go:157-170`，回退固定 `minimal`（:151,:168）；stall 判定与外部来源裁决共用（:102,:124） |
| F9 | 代码部分一致；外部协议部分为引述 | `config/thinking.go:57-67`（command-code 档位来自代码注释）；Anthropic `budget_tokens < max_tokens` 未在仓库中核实（见 SG8） |
| F10 | 函数存在、能区分；行号差 1 | `segment_handoff.go:177` 是注释行，函数在 `:178`；区分逻辑 `:220-223`。复用风险见 SG4 |

## 发现

### SG1 [MEDIUM] CORE_CORRECTIVE 治理声明缺 review ledger 与“第 2 轮仍阻断”处置

- 证据: 设计 `:10-11` 自判 Full（高暴露）并采用两轴评审，但只写“报告放 `docs/review/2026-12-01-go-chain/`”，没有 ledger；对照上游 `2026-11-30-stall-judge-design.md:11`（“报告与 ledger”“第 2 轮仍有阻断时按 planning-core-rigorous 交用户三选一”）以及既有目录 `docs/review/2026-11-30-*/review-ledger.json`。review-candidate-loop 合同：高暴露 Full subject 须 `review-ledger.json` + 每轴固定报告 `<axis>-review.md`。
- 影响: 治理声明与自判暴露档不一致，评审闭合（exact-cover、轮次批准）无载体。
- 建议: 在 review budget 行补“ledger 放同目录”和第 2 轮仍有阻断时的用户三选一；或若改判本机工具档（不建 ledger），按 SR1409 逐条给事实。注：本报告按派单路径命名为 `round1-standards.md`，与合同的固定名 `standards-review.md` 不同，入 ledger 时由主 Agent 统一。

### SG2 [MEDIUM] CORE_CORRECTIVE “不改审批”表述与 D5/D6 不符；`models.judge_thinking` 不设受保护键理由不足

- 证据: 设计 `:10`“不改审批、权限”；但 D5/D6 改的是外部来源裁决——审批路径的一环（`wiring/origin_guard.go:106-160`，上游 stall-judge 设计 `:49` 也称其为“唯一碰到审批相关代码的地方”）。`settings_registry.go:113` `models.judge` 为 Protected，`:240-244` `tools.origin_judge.enabled/.timeout` 为 Protected（注释：“so the model cannot switch the judge off from inside a session”）；Protected 定义含“turns off the checks bounding that”（`:42-45`）。当前回退路径把思考档位固定为 `minimal`（`runtime_build.go:168`），会话内无法改；D6 `:163` 新键不受保护，使会话内首次可以改回退路径上审批判定的思考档位。
- 影响: 失败路径是 fail-closed（`origin_guard.go:141-143` 退回普通筛查：chat 询问、其他拒绝），所以不构成绕过，不判 SECURITY 阻断；但安全段缺少 SR1301 分析，且与同组键的保护口径不一致。
- 建议: 把 `models.judge_thinking` 设为 Protected（与 `models.judge`、`origin_judge.timeout` 一致，成本极低）；或在“安全”段写明不保护的依据（`providers.<id>.models.<name>.thinking` 本就不受保护的先例、失败即 fail-closed）。同时把 `:10` 改为“不改审批规则与开关，D5/D6 只调外部来源裁决的输出上限与思考档位”。

### SG3 [MEDIUM] CORE_CORRECTIVE 架构表（代码组织）漏了实现 D3/“进展”所需的 personal 导出

- 证据: D3 `plan_done` 要“有计划且未完成步数为 0”，“进展”在无计划时要“至少一次成功的工具调用”（`:40,139,141`）。但 `OpenPlanSteps` 对无计划与已完成都返回空（`nudge.go:235`），无法区分；成功工具调用只在未导出的 `turnToolCalls`（`nudge.go:255`），`RunResult` 里没有成功调用计数（`runner.go:367-407`）。D4 的 `go_stopped` 要带 `reason`、`pushes` attrs（`:150`），而 `RecordNudge` 只接受一条 finding（`nudge.go:306-311`）。架构表 `:85` 只列 `NudgeActionGoStopped` 和 `IgnoreQuota`。
- 影响: 实施时会在 chat 侧临时绕路（读 store 或复制逻辑），偏离 L1/GR108 的包归属；架构表无法作为任务拆分依据。
- 建议: 架构表 personal 行补：计划状态查询（区分“无计划/有计划及未完成数”）、本回合是否有成功工具调用、`go_stopped` 事件的记录函数（或明确 chat 直接用 `RecordEvent`）。另把 `:89`“`segment_handoff.go` 或新导出”定为一个位置。

### SG4 [MEDIUM] CORE_CORRECTIVE D7“复用 `recentRequestItems` 的筛选”会把注入请求带回可信段

- 证据: 设计 `:168`。`recentRequestItems` 在键盘请求不足 n 条时用注入请求补位（`segment_handoff.go:226-231`），返回的 `request` 不带注入标记；另外跳过 filler 请求（`:216`）、只取已完成回合（`:208`），`PinFirstUser` 时会前插首条请求（`:249-271`），有预算时会截断（`:233-247`）。
- 影响: 按字面“复用”取 n=1 的最后一条，在会话没有键盘请求时返回的正是注入文字，D7 要修的问题原样留下；设计的单测项（`:184`“无键盘请求时为空”）能抓到，但设计本身给了错误的实现方向。
- 建议: 改为“复用其逐条判定（`userRequestMessage`、`metaInjected`、filler、已完成回合），不走补位与 pin/预算分支”，或写成独立的最新优先扫描；顺带写明 filler（如“继续”）被跳过时取更早的键盘请求是预期。F10 行号改为 `:178`。

### SG5 [MEDIUM] CORE_CORRECTIVE D3 原因码映射不唯一，且与现有回合状态对不上

- 证据: 设计 `:136` 把“取消、失败、截断、WrapUp、yielded”合到“`cancelled` / `failed`”，未说明截断、WrapUp、yielded 各用哪个；而停止行文字按原因码选（`:149`），用户可见。代码上 `nudgeDecide` 只在 `runErr==nil && !RunYielded` 时运行（`chat_turn.go:344-349`）；`NudgeFindings` 过滤 WrapUp 不过滤 Truncated（`nudge.go:220`）；`completed` 包含 `RunInputRequired`（`chat_turn.go:374`），设计未提。
- 影响: 不同实现会显示不同停止行（例如截断显示“已取消”还是“失败”）。
- 建议: 逐状态给码（可加 `truncated`/`wrapup`，或明确归入哪一个），并说明 `RunInputRequired` 按 `asks` 还是正常结束处理。

### SG6 [LOW] CORE_CORRECTIVE 反向验证不覆盖全部新场景

- 证据: 设计 `:193` 的反向验证只对应 ⑭⑮⑯、cli、wiring；⑬（`plan_done`）、`IgnoreQuota`（`:184`）、D5 无反向项。`AGENTS.md:33`：“新场景写完要做一次反向验证”。
- 影响: ⑬ 可能在 `plan_done` 逻辑缺失时仍因 `done`/`limit` 停止而通过（停止行原因不同才会失败，需断言原因码）。
- 建议: 补“去掉 `plan_done` 检查 → ⑬ 失败（断言停止行与 trace `reason=plan_done`）”“`IgnoreQuota` 不生效 → personal 单测失败”。

### SG7 [LOW] SUGGESTION 暴露度理由应引用可核实事实

- 证据: 设计 `:10` 以“公开仓库、已发 tag”为据；SR1409：“发过 tag 本身不构成高暴露”，须引用 tag、发布流水线、安装方式等可核实事实。
- 建议: 结论 Full 不变，理由改写为：最新 tag `v0.60.0`（`git tag`）；gofer `-a suga` 经 run 消费（D5–D7 改变其行为）；D5/D6 触及外部来源裁决。

### SG8 [LOW] SUGGESTION scope 声明与事实来源可再收紧

- 证据: `:6-11` 有思考模式、核心目标、scope freeze、非目标、budget、停止条件，但未写 `expansion_policy=DEFER_OR_REQUEST`；F9 `:65` 混有仓库外协议事实（Anthropic `budget_tokens`），未标来源。
- 建议: 补一行扩围策略；F9 区分“代码可核实（`thinking.go:57-62`）”与“协议文档引述”。

### SG9 [LOW] SUGGESTION D1/D2 的开关条件写全

- 证据: D2 `:124` 只写“`agents.nudge_judge off` 时跳过”，实际 `stallEnabled` 同时要求 `agents.nudge` 与 `agents.nudge_judge`（`nudge_stall.go:104-118`），`NudgeFindings` 在 `agents.nudge` 关时返回 nil（`nudge.go:211-219`）；D1 `:115` 的 `:nudge off` 是 chat 模式（`chat_go.go:97-107`），而 `nudgeDecide` 在 off 时第一行即返回（`chat_nudge.go:30-33`），链分支须放在此前。
- 建议: 在 D1/D2 分别写明“chat 模式 off”与“配置 `agents.nudge` off”下链各用什么，以及链分支在 `nudgeDecide` 中的位置。

## 其他核对项（无发现）

- SR1103：修订记录在顶部，含版本/日期/作者/摘要；状态 `Draft 0.1`；模板首行保留；validator 通过。
- SR1108/SR1403/SR1405：三个小 issue 由用户原话纳入（`:198`），非目标明确，没有新增 Module、外部协议或存储格式；新增机制（链状态、`IgnoreQuota`、`go_stopped`、`models.judge_thinking`）均可追溯到核心验收或已授权 issue；推回复用现有续跑出口（`:72`），符合最小充分。未见静默扩围。
- 事实与决策区分：F1–F10 与 D1–D7 分节，用户原话带日期。
- 分层与行数：改动全在 `internal/*`（L1）；现有文件 `chat_go.go` 375、`chat_turn.go` 486、`chat_nudge.go` 104、`nudge.go` 311、`runtime_build.go` 340 行，新逻辑放新文件 `chat_go_chain.go`，远低于 1000 行（GR104）。GR107/GR110 不涉及新 CLI 命令；GR108：`judgeModelSpec` 应用覆盖属选型装配，可接受；GR109：`go_stopped` 记录为 trace 事件，沿用既有 best-effort 记录。
- 验证：单测、ptye2e 场景、真实 provider 与“做不到时写明”齐全（除 SG6）。
- 安全/回滚段：有成本上限、触发来源限制、可信输入收紧、回滚方式。

### SR1301 安全核对

- 鉴权（认证与授权）：已核对——链只能由键盘 `:go` 开启（`:174`）；外部来源裁决失败 fail-closed（`origin_guard.go:141-143`）；受保护键口径见 SG2。
- 注入防护：已核对——D7 把注入文字移出“可信”段，方向正确；实现方向风险见 SG4。判定理由经 `termtext.Clean`/`redact` 处理（`nudge_stall.go:85-88`），未改。
- 秘密不进日志/输出/仓库：已核对——`go_stopped` attrs 只有原因码与次数。
- 入参校验：已核对——`models.judge_thinking` 复用 `ThinkingLevels` 校验（`:160`）。
- 资源归属校验：不适用。

## 覆盖缺口与限制

- 未运行测试（按派单要求）；未核实仓库外协议事实（F9 Anthropic 部分）。
- spec/可执行性轴（D2/D3 时序、Stop hook 与链的交互、`hooks.stop_background` 下的行为）不在本轴范围。

## 结论

PASS —— 无 `CORE_BLOCKING`。有 6 条 `CORE_CORRECTIVE`（SG1–SG6），按 review-contract，结构与代码组织类（SG3）须在计划批准前修正；其余建议在进入计划前一并处理。

## 剩余风险与后续

- SG2 若不设 Protected，需用户在 Gate 明确接受“会话内可改审批判定的思考档位”。
- SG4 是 D7 的实现方向问题，计划里应把“无键盘请求时为空”的单测列为必含验收。

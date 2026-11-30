<!-- template_id: review; template_version: 1.2.0 -->
# suga cx70 chat `:go` 与 `:nudge` 设计 Standards/Governance 评审（第 2 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `b5870676`；subject `docs/design/2026-11-30-chat-go-nudge-design.md`（issue `suga-cx70`）
- 修订版本: Draft 0.2（215 行）；上轮 candidate `94b03932`（Draft 0.1）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与设计撰写或 0.2 修订）
- 日期: 2026-11-30
- 排除项: Spec/Executability 轴第 2 轮（另一位评审者负责，SF1–SF9 的关闭由该轴判定）；Q1 的取舍（交用户决定）；实施计划（尚未编写）

## 输入与方法

- 规范：`idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，结果 BOUND、FULL、17 个资源，`payload_sha256` 核对一致（WP 根下 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`）；写报告前 `idevstd resolve --response verify` 返回 `UNCHANGED`。另以仓库 `AGENTS.md` 为规范。
- 读取范围：第 1 轮本轴报告全文；`git diff 94b03932..b5870676 -- <subject>`；因 0.2 改动面较大，另全文重读 0.2。
- 对照代码核对（HEAD 即 `b5870676`，该提交只改文档）：`internal/cli/nudge.go:105-118`（`nudgePrompt` 原文）、`internal/chat/chat_nudge.go` 全文、`chat_turn.go:150-202/380-400`（`runTurn` 续跑循环、`steerTurn`、`runOneTurn` 与 Stop hook 顺序）、`steering.go:190-225`（回合中 `:undo`/`:queue`/本地命令分支）、`local_cmd.go:64`、`chat_usage.go:343-348`（`commandUsageReply`）、`internal/personal/runner.go:345-360/778-783`（`SystemContext`、`Hops`、transcript 写入）、`internal/personal/nudge.go:18-24/74-80/137/177/191/226`、`nudge_rules.go:30-37`（内置规则名）、`internal/personal/store/types.go:128-136`、`internal/output/termtext/termtext.go:92`、`internal/i18n/catalog/{en,zh}/status.ini:21`、`README.md:76/119`、`README.zh-CN.md`（grep 收工检查相关文字）、`pkg/agentcore/layering_test.go` 的存在；涉及文件的行数（GR104）；`docs/review/2026-11-30-chat-go-nudge/` 目录内容。
- 运行：`idevstd script validate_document --kind design <subject>`，结果 `ok:true, errors:[]`。日志在 WP 的 `tmp/review/suga-cx70-design-r2/`。没有运行 Go 测试。

## 验收标准

| 规则 | 结果 |
|---|---|
| 结构（SR1103/SR1104/SR1138、design 模板 1.2.0） | 已核对：首行模板标识保留；修订记录新增 0.2 行，摘要只写语义变化；新增“第 1 轮处理”表逐条对应 SF/SG；validator 通过 |
| AGENTS.md 分层 / L1 | 已核对：仍只改 `internal/*`。0.2 新增 `NudgeAsks` 导出与 `termtext.Clean` 调用：`internal/output/termtext` 不依赖任何 `internal/*`，`internal/personal` 引用它不形成环，也不触及 `pkg/agentcore` 守卫 |
| GR104 / L2 | 已核对：`chat.go` 945、`chat_turn.go` 438、`steering.go` 457、`chat_usage.go` 404、`followup.go` 215、`internal/personal/runner.go` 968、`personal/nudge.go` 295、`cli/nudge.go` 128。0.2 把 auto 判定放在 `runOneTurn` 结束处，决策函数放 `chat_go.go`，`chat_turn.go` 只加调用，余量足够。`runner.go` 已 968 行，但本设计不改它（只读 `SystemContext`/`Hops` 字段），不受影响 |
| GR107/GR108/GR110 | 不适用：不新增 CLI 入口与装配 |
| GR109 | 已核对：新增写入只有 trace 事件（`RecordNudge`）；`go-plan` 事件取值已写明 |
| SR2002 / L3 | 已核对：沿用 |
| AGENTS.md ptye2e / L4 与反向验证 | 部分：端到端扩到 ⑧，SG5 的缺口已补；但新增的 ⑦⑧ 没有对应的反向验证，见 SG8 |
| 代码归属与重复实现（SR1403/SR1405） | 已核对：推回改走 `runTurn` 已有的续跑出口（`chat_turn.go:155-181` 的 `next`/`steerTurn`），不另起循环；回合中 `:go` 复用 `steering.go:209` 的退回分支与 `status.undo.busy`，`:nudge` 复用 `:queue` 式就地执行；`NudgeAsks` 复用 `nudgeQuestionEnd`/`nudgeTail`；附注复用 `RunRequest.SystemContext`。架构表一处残留旧说法，见 SG2 |
| run 侧等价搬移（SR1409 内部等价部分） | 部分：常量别名与 personal golden 解决了 SG3 的主要问题；但 0.2 为 SG4 加的规则名清洗与截断会改变 run 的提示文字，与“逐字相同”冲突，见 SG7；L97 残留旧说法，见 SG3 |
| SR1409 暴露度 / Gate 披露 | 部分：暴露度已改 Full 并给出仓库事实；结论一节残留“复用 run 的现有文案”，见 SG1；Full 档要求的 review ledger 尚未建立，Gate 未写轮次与仪式成本的披露方式，见 SG9 |
| SR1301 | 鉴权：不适用。注入：命令只认键盘输入（F5，`steering.go` 中投递绕过 `insert`），已核对；工作区规则文件进推回提示已在安全 2a 写明，已核对。秘密：不适用。入参校验：`:nudge` 参数走 `commandUsageReply`（`chat_usage.go:348`），`agents.nudge_chat` 在 reader 校验，已核对。资源归属：不适用 |
| 文档同步面 | 部分：列出了 README.md:76 与两处注释，但 README.zh-CN 没有对应行、另有两处注释与 README:119 未列，见 SG6 |
| 治理成本 | 已核对：设计 215 行（+33），第 1 轮两份报告合计 256 行；轮次在用户定的“封顶两轮”内。仪式成本与变更（约 8 个源文件、两条命令、一个配置键）大体成比例 |
| 公开仓库 | 已核对：0.2 新增内容无邮箱、主机路径或业务名 |

### 0.2 新引用核对（同类穷尽）

| 引用 | 结果 |
|---|---|
| F1 `nudgePrompt` `:110` | 正确；引文改为“开头固定为…”，不再声称是全文，可接受 |
| F8 `steering.go` 的 `:undo`/`:queue` 分支 | 正确（`:209`、`:217`） |
| F9 `runner.go:347` `SystemContext`、`:359` `Hops`、`:781` 以 injected 写 transcript | 正确（写入在 `:780-781`） |
| F10 `nudge.go:76-79`、`:191` `nudgeQuestionEnd` | 正确；`nudgeTail` 在 `:177` |
| D5 同步面 `chat_nudge.go:10`、`chat_turn.go:386` | 正确（注释在 `:9-12`、`:386-387`） |
| D5 同步面 “README.zh-CN 对应行” | 有误：`README.zh-CN.md` 中没有收工检查或 `agents.nudge` 的文字，见 SG6 |
| `commandUsageReply` | 正确（`chat_usage.go:348`） |

## 发现

### SG1–SG6 关闭状态

| ID | 状态 | 依据 |
|---|---|---|
| SG1 | 部分关闭（残留并入下方 SG1 续） | L10 已改 Full 并给出公开仓库、已发 tag 两条事实；但第 1 轮要求“L181 同改”，0.2 的结论 L214 仍写“提示文字复用 run 的现有文案，风险可控” |
| SG2 | 部分关闭（残留并入下方 SG2 续） | 关键流程 3 与 D2 已写明在 `runOneTurn` 结束处判定、经 `steerTurn` 续跑出口执行、不另写循环，Stop hook 时退为提示，并有单测；但架构表 L108 仍写 `chat_go.go` 含“auto 推回循环” |
| SG3 | 部分关闭（残留并入下方 SG3 续，另见 SG7） | 常量别名（L169）、personal golden（L170/L190）、反向验证改为改 personal 文案（L204）均已落实；但总体方案 L97 仍写“由现有 cli 测试不改即过来保证”，且 golden 的基线来源未写 |
| SG4 | 关闭 | 安全 2a（L183）写明工作区 `.suga/nudge-rules.yaml` 的规则名会进推回提示，安全第 1、2 条已改写；但为此加的清洗截断引出新问题 SG7 |
| SG5 | 关闭 | ⑦（回合中 `:nudge hint`）、⑧（推回回合 Ctrl-C）进 ptye2e；Tab 排队优先进 `internal/chat` 单测（L192），属自动验证，满足 AGENTS.md:32-33；`:session` 一句已删 |
| SG6 | 部分关闭（残留并入下方 SG6 续） | ① 行号已改；② 只有计划时的事件取值 `go-plan`/`plan_open` 已写；③ 同步面已列出，但有一处不存在、三处遗漏 |

### SG1 续 [LOW] 结论一节仍说“提示文字复用 run 的现有文案”

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L214。D1（L129、L131）新增了 `[继续] 计划还有 N 步未完成：…` 与 `[suga 附] …` 两段模型可见文字，run 里没有；SG7 的清洗截断也会改变复用部分。
- 影响: Gate 处读者据此低估模型可见变化的范围。
- 建议: L214 改为“不带文字且有证据时复用 run 文案；新增计划推回与 `[suga 附]` 两段文字（各有长度上限）”。

### SG2 续 [LOW] 架构表仍写 `chat_go.go` 承载“auto 推回循环”

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L108 与 D2（L149）“不另写循环”矛盾。
- 影响: 架构表是实施计划拆文件的直接来源，可能把旧说法带进计划，正是 SG2 要防的重复实现。
- 建议: L108 改为“`:go` 组装、`:nudge` 模式、auto 是否推回的判定函数（由 `runOneTurn` 调用）”。

### SG3 续 [LOW] 总体方案残留旧的等价保证说法，golden 的基线来源未写

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L97“run 的行为不变，由现有 cli 测试不改即过来保证”，与 L170“cli 测试原本不断言文案”自相矛盾。L190 只说 golden “与移动前逐字相同”，没写 golden 期望值取自移动前的 `internal/cli/nudge.go:112-116`，还是取自移动后的函数输出；若是后者，搬移时改了字也照样通过。
- 影响: 计划可能把 golden 写成“跑一次新函数、把输出贴进期望值”，characterization 名存实亡。
- 建议: L97 改为“由 personal golden 测试与 cli 现有测试（常量别名）共同保证”；L190 写明 golden 期望值逐字取自移动前 `cli/nudge.go:112-116`，计划把它列为搬移任务的第一项验收。

### SG6 续 [LOW] 文档同步面有一处不存在、三处遗漏（上轮未穷尽）

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: ① D5（L171）与处理表 SG6 行列出“README.zh-CN 对应行”，但 `README.zh-CN.md` 里没有收工检查或 `agents.nudge` 的任何文字。② 以下同样写死“chat 只提示”的注释未列出：`internal/personal/nudge.go:21`（“run pushes the model back, chat only hints”）、`internal/personal/store/types.go:130-132`（`EventNudge` 的 `pushed`/`hinted` 释义，`pushed` 只说“an injected turn follows”，需补 chat auto 与 `:go`）。③ `README.md:119` 的常用开关列表有 `agents.nudge`，D3 只写“README 加一句”，未说明这里是否加 `agents.nudge_chat`。④ 第 1 轮建议的“背景设计 `2026-10-22-nudge-design.md` 顶部加一行修订指向”在 0.2 中未处理也未说明不做。
- 同类穷尽: 在 `internal/` 与 `docs/usage/` 中 grep “chat only / never starts a turn / 绝不自动”，与本功能相关的只有上述两处注释加已列出的 `chat_nudge.go:9-12`、`chat_turn.go:386-387`、`README.md:76`；`chat_dirs.go:60`、`wiring/*` 的命中与本功能无关。上轮报告也漏了 ② 两处，标“上轮未穷尽”。
- 影响: 实施后注释与 README 和新行为矛盾（AGENTS.md 要求关键逻辑有注释）；计划按不存在的 zh 行写任务会落空。
- 建议: 同步面改为：README.md:76 与 :119；`chat_nudge.go:9-12`、`chat_turn.go:386-387`、`personal/nudge.go:21`、`store/types.go:130-132` 的注释；README.zh-CN 若无对应段落则写“无需改”；背景设计顶部加一行修订指向，或写明不改的理由。

### SG7 [MEDIUM] 规则名清洗与 40 rune 截断会改变 run 的推回文字，与“逐字相同、run 行为不变”冲突

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: true`
- 证据: 安全 2a（L183）与处理表 SG4 行（L34）新增“规则名经 `termtext.Clean` 并截到 40 rune”。现行 `nudgePrompt`（`internal/cli/nudge.go:114`）原样写 `finding.Rule`，没有清洗与截断；`internal/personal` 目前也不引用 `internal/output/termtext`。而 D5（L170）写“文案与上限都不变”、L190 写 golden “与移动前逐字相同”、D1 表（L128）写 `:go` “与 run 的推回逐字相同”、L97/L107 写 run “行为不变”。设计没有说清洗放在哪里：放在共用的 `NudgePrompt` 里，run（gofer job 入口）的模型可见文字对工作区自定义的长规则名或含控制字符的规则名会改变，搬移不再是等价搬移；只放在 chat 一侧，则 chat 的 `:go` 与 run 不再逐字相同，L128 不成立。内置规则名（`nudge_rules.go:33-36`，最长 16 字符）不受影响，所以 golden 用内置规则测不出这一差异。
- 影响: 照文档实施会出现两种结果之一：run 的提示悄悄改变而 golden 照样通过（等价搬移的保证失效），或 chat 与 run 文字不一致而文档声称一致。这是 0.2 为关闭 SG4 新引入的问题。SG4 本身只要求写明事实，没有要求加清洗。
- 建议: 二选一并写明：（a，推荐，符合 SR1403 与 scope freeze“不改规则本身”）删去清洗与截断，安全 2a 只陈述事实与次数上限，保持 run 与 chat 逐字相同；（b）保留清洗，则写明放在共用 `NudgePrompt`、run 的输出随之改变，D5/L97/L128/L170 的“不变”改为“仅规则名清洗截断有变”，并加一条 run 侧的单测（长规则名与含控制字符的规则名）及其反向验证，回滚说明同步。

### SG8 [LOW] 新增端到端场景 ⑦⑧ 没有对应的反向验证

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: AGENTS.md:33 要求“新场景写完要做一次反向验证（临时去掉被测逻辑，确认对应检查会失败）”。0.2 新增 ⑦（回合中 `:nudge hint` 就地执行、`:go` 退回输入行）与 ⑧（推回回合 Ctrl-C 后不再推），反向验证（L203-L209）只覆盖 golden、③、问句与键盘链单测、⑤、排队单测、⑥。
- 同类穷尽: 端到端 ①②④ 在 0.1 就没有单独的反向验证，第 1 轮已接受（①②④ 是存在性断言，⑤⑥ 的反向能间接覆盖推回路径）；0.2 新增场景中缺反向的只有 ⑦⑧。单测新增的 `Hops` 继承、有 Stop hook 时退为提示也没有反向项，但它们由 L206“对应单测失败”的写法可以同样补上。
- 影响: ⑦⑧ 防的正是“用户想停却停不下”；若 ⑦ 的断言写成只看屏幕上没出现插话，而 `:nudge` 实际仍被当插话发出，或 ⑧ 中取消没有清掉 auto 状态，没有反向验证就发现不了断言是否真在测这件事。
- 建议: 反向验证补两条：让回合中的 `:nudge` 走插话分支，⑦失败；取消后不清 auto 链状态（推回照推），⑧失败。`Hops` 继承与 Stop hook 退为提示并入 L206 的“对应单测失败”。

### SG9 [MEDIUM] Full 档要求的 review ledger 尚未建立，Gate 未写第 2 轮仍有阻断时的披露方式

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L10 定暴露度 Full，L11 写“报告与 ledger 放在 `docs/review/2026-11-30-chat-go-nudge/`”。按 SR1409 与 Review Candidate Loop 合同，高暴露 Full subject 须有 `review-ledger.json`，exact-cover 两轴、记录 candidate、reviewer、finding 与 verdict；任一 axis、reviewer isolation 或 open blocker 状态 unknown 时不得 PASS。实际该目录只有 `spec-review.md` 与 `standards-review.md`，`b5870676` 里也没有 ledger。另外，L11“封顶两轮”是用户偏好（memory `governance-weight-proportional`），但严谨规划核心合同规定第 2 轮结束仍有 `CORE_BLOCKING` 时，作者须给用户清单（开放 blocker 的 ID 与一句话场景、再评一轮能防住什么、仪式成本：轮数、报告行数、被评文档行数）由用户三选一；L215 的人工 Gate 只写“评审后请用户批准”，没写这一分支。
- 影响: 没有 ledger，第 1、2 轮的结论无法形成可复用的 `REVIEW_PASS`，计划 Gate 处无法机器核对两轴覆盖与开放 blocker；若第 2 轮 spec 轴仍有阻断，按“封顶两轮”直接停而不按规则披露，用户批准时看不到被接受的风险。这是评审流程的缺口，不是设计内容的缺陷，所以不判 `CORE_BLOCKING`；但在请求人工 Gate 前必须补齐。
- 建议: 主 Agent 在提交第 2 轮报告后建立 `docs/review/2026-11-30-chat-go-nudge/review-ledger.json`（schema 2.2.0），回填第 1、2 轮的 candidate（`94b03932`、`b5870676`）、两轴 reviewer、finding 与 verdict，并用 `validate_document --companion` 校验；L215 补一句：第 2 轮后仍有开放 `CORE_BLOCKING` 时，按规则列出清单与仪式成本交用户三选一，用户决定写入修订记录并在 Gate 披露。

## 覆盖缺口与限制

- 没有运行 Go 测试或 ptye2e；行号以 `b5870676` 为准。
- SF1–SF9 的关闭与 0.2 新机制的执行唯一性（auto 链计数、`Hops` 继承、Stop hook 退化、问句判定、链长上限）属 Spec 轴，本报告只核对其分层、归属与验证完整性。
- i18n catalog 的具体文件（`internal/i18n/catalog/{en,zh}/*.ini`）已确认存在，键名留给计划写明。
- ledger 是否已在未跟踪位置另存未核对；以仓库内 `b5870676` 为准。

## 结论

PASS。本轴没有开放的 `CORE_BLOCKING`。SG4、SG5 关闭；SG1、SG2、SG3、SG6 部分关闭，残留均为 LOW `CORE_CORRECTIVE`；新发现 SG7（MEDIUM，`user_visible_effect: true`）、SG8（LOW）、SG9（MEDIUM，流程）均为 `CORE_CORRECTIVE`。按评审合同，这些须在计划批准前修正；SG7 带 `user_visible_effect: true`，修正后可做一轮纠正确认。SG9 须在请求人工 Gate 前补齐 ledger。

## 剩余风险与后续

- SG7 决定 run 侧搬移是否仍是等价搬移，计划须先定方案，再把 golden 基线（SG3 续）列为第一个任务的必含验收。
- 第 2 轮 Spec 轴结论未知；若仍有开放 `CORE_BLOCKING`，按 SG9 的披露方式交用户决定，不能因“封顶两轮”直接进入计划。
- Q1 仍待用户选择；选 B 会改变 run 的自动推回，需要重新评估暴露度与验证。

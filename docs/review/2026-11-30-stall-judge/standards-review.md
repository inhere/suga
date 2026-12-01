<!-- template_id: review; template_version: 1.2.0 -->
# suga-anus 中途停下判定（stall judge）设计 Standards/Governance 评审（第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `ccc8d565`；subject `docs/design/2026-11-30-stall-judge-design.md`（issue `suga-anus`）
- 修订版本: Draft 0.1（142 行）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与设计撰写）
- 日期: 2026-11-30
- 排除项: Spec/Executability 轴（另一位评审者负责）；Q1/Q2 的取舍（交用户决定）；实施计划（尚未编写）

## 输入与方法

- 规范：调用方提供的已加载 payload（WP 根下 `tmp/idev-std/d/LysoVXM1D86b1PtHtpG8jg/payload.md`，全文读取：Router、文档/AI 协作/Go 规则、inhere 规则包 SR2001–SR2004、doc-workflow Skill、路由、Gate、设计合同、严谨规划核心、design 模板 1.2.0）；仓库 `AGENTS.md`。报告格式参照 `docs/review/2026-11-30-chat-go-nudge/standards-review.md`。
- 对照代码核对（HEAD 即 `ccc8d565`，该提交只改文档）：`internal/personal/nudge.go`（`:17-30`、`:69-93`、`:180-229`、`:296-308`）、`nudge_push.go` 全文、`nudge_rules.go:14-38/:328-329`、`internal/chat/chat_nudge.go` 全文、`internal/chat/chat_go.go:160-200/290-344`、`internal/cli/nudge.go:40-88`、`internal/acpserver/server.go:372-376`、`internal/originjudge/judge.go`（导入与 `Judge`/`parseVerdict`）、`internal/wiring/runtime_build.go:88-140`、`internal/wiring/origin_guard.go:60-140`、`internal/personal/store/types.go:128-134`、`internal/config/settings_registry.go:200-201`、`internal/i18n/catalog/{en,zh}/status.ini:64`、`README.md:75-76/83/119`、`README.zh-CN.md:91`、`docs/usage/gofer-personal-agent.md:228-241`、`scripts/eval/originjudge/`；涉及文件行数（GR104）；最新 tag `v0.60.0`。
- 运行：`idevstd script validate_document --kind design <subject>`，结果 `ok:true, errors:[]`（日志在 WP 的 `tmp/review/suga-stall-judge-std-r1/`）。没有运行 Go 测试。

## 验收标准

| 规则 | 结果 |
|---|---|
| 设计合同必需内容 / design 模板 1.2.0 / SR1103 / SR1108 / SR1138 | 已核对：首行模板标识、`Draft 0.1`、修订记录、思考模式、核心目标、scope freeze、review budget、停止条件、背景、名词、范围与非目标、事实与规则 ID、方案、架构（含代码组织）、流程、安全/数据/运维/回滚、决策、待确认、结论与 Gate 均在；validator 通过。缺“验证”方面的设计约束，见 SF6；Gate 未写第 2 轮后仍有阻断的披露分支，见 SF9 |
| 规则 ID 引用 | 已核对：SR1409（暴露度 Full）、SR1405.1、GR108 引用准确；`agents` 分层引用 AGENTS.md 准确。SR1405.1 的使用方式（把抽象决定留到实施）有问题，见 SF5 |
| 范围冻结与非目标（SR1108/SR1410） | 已核对：scope freeze 列明改动（新 kind + `:go` 兜底）与不改项；非目标 5 条清楚、各有理由。无静默扩围：两个配置键、评测集、文档同步均在“范围”列出。但 stream-json/stderr 出现新 kind 值属外部输出面变化，scope freeze“不改公开包接口”未覆盖到，见 SF2 |
| SR1409 暴露度 | 已核对：Full，给出公开仓库与已发 tag（`v0.60.0` 核对存在）、run 推回影响 gofer 任务两条事实，判定合理。Full 档的 ledger 要求见 SF9 |
| 分层：`pkg/agentcore` 不依赖 `internal/*` | 已核对：新包 `internal/stalljudge` 只依赖 `pkg/agentcore/api` 与 `redact`（与 `originjudge` 同，`judge.go:23-24`），方向正确；`pkg/agentcore/layering_test.go` 不受影响 |
| GR108 装配只装配 | 已核对：wiring 只构建 provider（复用 `originJudgeSpec`）并注入 Runner，初筛/调用/解析在 `internal/personal` 与领域包，符合。wiring 里延迟构建与超时包装会照抄 `newOriginJudge`/`originJudge.run` 的写法，见 SF5 |
| SR2004 代码组织 | 已核对：架构一节写了“代码组织”，并以外部来源裁决为参照（领域包 + personal + wiring + 宿主），无偏离 |
| GR104 / AGENTS.md 1000 行 | 已核对：`nudge.go` 308、`nudge_push.go` 59、`nudge_rules.go` 400、`chat_go.go` 344、`chat_nudge.go` 57、`cli/nudge.go` 88、`runtime_build.go` 310 余量足够；Runner `Config` 在 `runner.go:43`，该文件已 968 行，新增字段只够加几行，计划须留意（不另列发现） |
| GR109 | 已核对：新增写入只有 trace 事件；判定失败“不推回、只记事件”的方向符合。事件形状未定，见 SF2 |
| GR107/GR110 | 不适用：不新增 CLI 入口与命令 |
| SR1403 / SR1405 / SR1410 最小充分 | 部分：先跑零成本正则、命中即不判定、结构初筛、失败不推回、复用 `originJudgeSpec`，整体是最小充分方案。三处偏离：chat auto 的初筛漏掉不会推回的链（SF1）；两条关闭路径与超时键缺理由（SF4）；共用包是否抽取推给实施（SF5） |
| 事实与代码一致 | 部分：主要引用正确（见下表）；推回桶与 `--verify` 的现有逻辑被简化描述（SF3）；若干行号与名称不精确（SF10） |
| AGENTS.md 验证（ptye2e、反向验证、真实 provider） | 缺：设计只写评测集（D6），未写 chat 交互改动所需的 ptye2e 与反向验证，见 SF6 |
| 公开仓库 | 部分：设计文字本身无邮箱、主机路径或业务名；但评测用例“从真实 trace 收集”进公开仓库未写脱敏要求，见 SF7 |
| 文档同步面 | 部分：只写“README / guide / CHANGELOG 同步”，未穷尽，见 SF8 |
| 治理成本 | 已核对：设计 142 行，预算两轴、封顶两轮，与变更（约 8–10 个源文件、一个新领域包、两个配置键）成比例 |

### 事实引用核对

| 引用 | 结果 |
|---|---|
| `CheckNudge` 纯函数 `nudge.go:69` | 正确 |
| `NudgeFindings` 在关闭/未完成/WrapUp 时返回 nil `nudge.go:208` | 正确（判断在 `:209-219`） |
| 调用方 run `cli/nudge.go:51`、chat `chat_nudge.go:25`、ACP `server.go:375` | 正确 |
| 推回上限 promise 2、unverified_write+plan_open 合计 1 | 正确（`nudge_push.go:13-20`）；但“stall 计入 promise 桶”需改的不止常量，见 SF3 |
| `NudgeAsks`/`nudgeQuestionEnd` `nudge.go:194`；chat auto 遇问句不推 `chat_go.go:313` | 正确（`decideAutoPush` 在 `:313`，条件在 `:314`） |
| `:go` 无证据无计划只提示 `status.go.nothing` `chat_go.go:180` | 基本正确（`default:` 在 `:180`，提示在 `:181`） |
| `originjudge` 只依赖 `api` 与 `redact`、严格单行 JSON | 正确（`judge.go:23-24`、`parseVerdict` `DisallowUnknownFields` + 拒绝尾随内容） |
| wiring 延迟构建 judge provider `runtime_build.go:90` | 不精确：`:88-92` 是注释，延迟构建在 `:107-112`；选模型在 `originJudgeSpec` `:127-140` |
| 规则配置“用户 `nudge_rules`” | 不精确：配置是 `nudge-rules.yaml` 文件（`$SUGA_HOME/` 与 `<workspace>/.suga/` 两层，`wiring/capabilities.go:376-430`），不是 `nudge_rules` 配置键 |

## 发现

### SF1 [MEDIUM] chat auto 的初筛漏掉“不会推回”的链，D2“判定只在会推回的地方跑”不成立

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: true`
- 位置: 总体方案第 2 步初筛、D2、安全一节“成本/延迟”
- 问题: chat 的 `nudgeCheck` 先调 `NudgeFindings`（`chat_nudge.go:25`），之后才由 `decideAutoPush`（`chat_go.go:313-317`）按 `keyboardChain`、`hasBacks`、`hasFollowUp`、问句决定是否推回。设计的初筛只含“问句”和“宿主要求判定（chat auto）”，没有含另外三条。于是 auto 模式下，投递回合、Stop hook 回复回合、会话消息回合、有插话或 Tab 排队的回合，都会多付一次判定（回退主模型约 9 秒，封顶 20 秒），而结果注定不推回，只会变成一行灰色提示。这与 D2、成本一节“只在会推回的地方跑”矛盾，违背 SR1403 的最小充分。
- 建议: 把“宿主要求判定”写成由宿主按自己的推回前提计算：chat 传 `mode==auto && keyboardChain && !hasBacks && !hasFollowUp`（问句已在初筛内）；run 传 true。D2 与成本一节同步改写。

### SF2 [MEDIUM] 判定事件与对外输出的形状未定：done/wait/error 没有 finding 可挂，stream-json 出现新 kind 值

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: true`
- 位置: 关键流程下方“判定事件”段、安全一节“存储：只新增事件 attrs”、scope freeze“不改存储格式与公开包接口”
- 问题: 现有 `nudge` 事件按 finding 逐条写（`RecordNudge`，`nudge.go:303-308`，attrs 固定为 rule/kind/action/evidence；action 只有 pushed/hinted/recorded，`nudge.go:28-30`；释义在 `store/types.go:130-133`），而且由宿主写，不由 Runner 写。设计要求“判定本身（无论结果）另写 attrs”，但 done/wait/error 时没有 finding，也就没有可附 attrs 的 `nudge` 事件；要写就得新增一种“无 rule 的 nudge 事件”或新 action 值，这已经不只是“新增 attrs”。写入方（Runner 内部还是三个宿主）也没写。另外 run 的 stream-json `{"type":"nudge","kind":...}` 行与 stderr `nudge: …` 行会出现新值 `stall`/`stall-judge`，这是 gofer 消费的对外输出面（`cli/nudge.go:80-87`，`docs/usage/gofer-personal-agent.md:233/241`），scope freeze 只说“不改公开包接口”，没有覆盖这一变化。
- 建议: 二选一写明：（a）判定结果单独记一条事件（如 `kind=nudge, name="judge"` 或新 event kind），由 Runner 在 `NudgeFindings` 内写，attrs 列表即设计现有四项；（b）只在产生 `stall` 证据时随现有 `nudge` 事件写 judge attrs，done/wait/error 只写日志。同时在 scope freeze 或范围里写明：stream-json `nudge` 行的 `kind` 新增取值 `stall`，旧值不变；`store/types.go` 释义同步。

### SF3 [LOW] “stall 计入 promise 桶”简化了现有推回逻辑，`--verify` 下的行为与“命中任何一条就不判定”的边界未写

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: true`
- 位置: 总体方案第 1、4 步，架构 `nudge_push.go` 一条，D3
- 问题: `NudgePushes` 把所有非 promise kind 当作 unverified 桶，并在 `skipUnverified`（`--verify`）时全部跳过（`nudge_push.go:24-35`）；`NudgePushBucket` 同理（`:41-46`）。只改桶归属而不改 `NudgePushes` 的判断，`stall` 会在 `--verify` 下被跳过、上限也按 1 计，与 D3 不符；`nudge_push_test.go` 钉住现有行为。另外第 1 步以“有任何证据”为不判定条件，而证据可能已经推不出去（unverified 桶已满、`--verify` 跳过、chat 已到上限）：这时既没有可推回的证据，也不再判定，正好漏掉本设计要抓的回合。
- 建议: 架构写明 `NudgePushes` 与 `NudgePushBucket` 都把 `stall` 当 promise 处理、`--verify` 不跳过 `stall`；第 1 步改为“有可推回的证据就不判定”（或写明有意保留“任何证据”并给理由）。

### SF4 [LOW] 规则文件里的 `stall` kind 语义未定，两条关闭路径与超时键缺最小充分理由

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 已确认事实“规则配置”一条、架构 `nudge_rules.go` 与“配置”两条、回滚
- 问题: ① kind 校验在 `nudge_rules.go:328-329`，加入 `stall` 后用户或工作区 `nudge-rules.yaml` 也能写 `kind: stall` 的新规则：它读哪些字段、写两条是否判定两次、工作区文件能否把它改名或改字段，设计都没写。② 关闭判定有两条路：`agents.nudge_judge: off` 与规则文件 `stall-judge enabled: false`，两者关系（谁优先、manifest 怎么显示）未写；SR1403 要求先说明为何一条不够。③ `agents.nudge_judge_timeout` 新键没有证据说明需要可调（SR1405“无证据不抽象”）；外部来源裁决有 `tools.origin_judge.timeout` 先例，可作为理由，但应写出来。④ “用户 `nudge_rules`”应为 `nudge-rules.yaml` 文件。
- 建议: 写明 `stall` kind 不读任何规则字段、一次检查最多判定一次（只认第一条启用的 `stall` 规则）；写明两条关闭路径的关系，或只保留一条（推荐保留配置键作为快速回滚，规则文件 `enabled:false` 同效、任一关闭即不判定）；超时键给理由或改为常量并列入 deferred。

### SF5 [LOW] 共用包是否抽取推给“实施时判断”，包归属不确定

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 架构“领域包 `internal/stalljudge`”一条、`internal/wiring` 一条
- 问题: 设计写“若重复超过约 40 行，抽到两者共用的小包（实施时按 SR1405.1 判断；两处已是两个真实用例）”。SR1405.1 的条件（两个已验证用例）设计自己已经确认满足，剩下的是决定，不是证据；把包归属留成条件分支，计划无法写出确定的文件清单（设计合同“区分决策与开放问题”）。按 `originjudge/judge.go:86-160`，流式收集、空结果处理与“单行 JSON + 拒绝尾随内容”的骨架约 60 行，与 decision 枚举无关，重复是确定的。wiring 侧同样会照抄 `newOriginJudge` 的 `sync.Once` 延迟构建与 `originJudge.run` 的超时包装（`runtime_build.go:101-112`、`origin_guard.go:85-93`）。
- 建议: 在设计里直接定：要么抽出共用的小包（流式收集 + 严格单对象解析，decision 校验留在各自包），`originjudge` 随之改用并以其现有测试做等价保证；要么写明本次复制、理由和 deferred。wiring 的延迟构建同样定一个说法（共用一个 judge provider 构建函数，或写明复制）。

### SF6 [MEDIUM] 缺验证约束：chat 交互改动未写 ptye2e 与反向验证，D6 的阈值没有分母

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: D6、范围“评测用例集”、全文无“验证”段
- 问题: `:go` 兜底与 auto 模式下的判定推回属于交互式 chat 行为，AGENTS.md:32-33 要求 ptye2e 自动跑、用 `suga inspect trace --json` 检查记录，并做一次反向验证；判定调用 provider，AGENTS.md:34 要求真实 provider 验证（评测集可覆盖，但要写明）。设计只有 D6 的评测集。D6 的验收“交付与等人用例误判不超过 1 例”没有写用例数下限，1 例在 5 例和 50 例里含义完全不同。
- 建议: 加一段验证约束（不必写到任务级）：personal 单测（初筛各条件、失败不推回、桶与 `--verify`）；ptye2e 新场景至少覆盖“提示模式 `:go` 无证据时发通用继续回合”与“auto 模式下假模型判 continue 后推回一次”，并各配一条反向验证；评测集写明各类用例的最少条数与真实 provider 跑法（参照 `internal/wiring/origin_judge_eval_test.go` 的环境变量开关）。

### SF7 [LOW] 评测用例取自真实 trace 进公开仓库，未写脱敏要求

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: D6
- 问题: `scripts/eval/stalljudge/cases.json` 进公开仓库；“从真实 trace 收集用例（sg_rnk9s 等）”若原样摘录，会把真实会话里的项目名、路径、业务内容带进公开历史。先例 `scripts/eval/originjudge/cases.json` 用的是改写过的通用场景。
- 建议: D6 写明用例按真实 trace 的结构改写，去掉会话 ID 以外的项目名、主机路径、业务名与人名；提交前 grep 核对。

### SF8 [LOW] 文档与注释同步面未穷尽

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 范围“README / guide / CHANGELOG 同步”
- 问题: 同类功能上一份评审（chat-go-nudge SG6）已因同步面不全返工。本设计受影响的位置至少有：`README.md:76`（“fixed-rule kinds”、规则种类、ACP 只记录）、`README.md:83` 与 `README.zh-CN.md:91`（`:go` 不带文字时的说明）、`README.md:119`（常用开关）、`docs/usage/gofer-personal-agent.md:233/241`（run 的推进回合与 `nudge` 行）、`internal/personal/nudge.go:17-25`（“pure rules”包注释）、`nudge_rules.go:14-17`（“kinds fixed here”）、`nudge_push.go:8-11/13-15`（promise 上限释义）、`store/types.go:130-133`（`EventNudge` 释义）、`internal/i18n/catalog/{en,zh}/status.ini:64`（`go.nothing` 是否删除）。
- 建议: 把同步面改为上述清单；`go.nothing` 写明删除还是保留（例如 `agents.nudge: off` 时仍用）。

### SF9 [MEDIUM] Full 档要求的 review ledger 与第 2 轮后仍有阻断时的披露分支未写

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: L10 review budget、结论与人工计划 Gate
- 问题: L9 定暴露度 Full，L10 写“报告与 ledger 放在 `docs/review/2026-11-30-stall-judge/`”。按 SR1409 与严谨规划核心合同，高暴露 Full 须有 `review-ledger.json` 覆盖两轴、candidate、reviewer、finding 与 verdict；“封顶两轮”是用户偏好，但合同要求第 2 轮结束仍有 `CORE_BLOCKING` 时，作者给用户清单（ID、一句话场景、再评一轮防住什么、仪式成本）由用户三选一，决定记入修订记录并在 Gate 披露。结论一节只写“评审通过、并由用户确认 Q1/Q2 与设计后”，没有这一分支。属流程缺口，不判 `CORE_BLOCKING`，但须在请求人工 Gate 前补齐。
- 建议: 第 1 轮两轴报告提交后建立 ledger（schema 2.2.0，candidate `ccc8d565`），用 `validate_document --companion` 校验；结论一节补一句第 2 轮后仍有开放 `CORE_BLOCKING` 时的披露与三选一方式。

### SF10 [LOW] 若干引用行号与名称不精确

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 已确认事实一节
- 问题: “wiring 延迟构建 judge provider（`runtime_build.go:90`）”实为注释行，延迟构建在 `:107-112`，选模型在 `originJudgeSpec` `:127-140`；`status.go.nothing` 的提示在 `chat_go.go:181`；“用户 `nudge_rules`”见 SF4 ④。
- 建议: 按上表改正；属元数据纠正，不单独递增版本（SR1103）。

## 覆盖缺口与限制

- 没有运行 Go 测试、ptye2e 或评测；行号以 `ccc8d565` 为准。
- 判定输入的取法（推回回合“链起点的用户请求”在 run 注入回合里从哪里取、`api.TurnPromptFrom` 是否可用）、初筛“至少一次成功工具调用”对推回回合的影响、chat 判定期间界面是否可取消，属 Spec 轴，本报告只核对其分层与归属。
- `internal/*` 之间没有分层守卫测试；`internal/personal` 引用 `internal/stalljudge` 的类型还是自定义函数类型由计划定，均不形成环。

## 结论

PASS。本轴没有开放的 `CORE_BLOCKING`。SF1、SF2、SF6、SF9 为 MEDIUM `CORE_CORRECTIVE`，SF3–SF5、SF7、SF8、SF10 为 LOW `CORE_CORRECTIVE`；其中 SF1、SF2、SF3 带 `user_visible_effect: true`，修订后可做一轮纠正确认。SF9 须在请求人工 Gate 前补齐 ledger。

## 剩余风险与后续

- SF1 与 SF3 决定判定实际在哪些回合运行，直接影响 gofer `-a suga` 任务的延迟与推回次数，计划须先定。
- SF2 的事件/输出形状一旦定下即成为 gofer 可见的输出，计划须为 stream-json `nudge` 行加断言。
- Q1（缺省开）与 Q2（`:go` 兜底）仍待用户选择；Q1 选“开”时 run 的每个通过初筛的回合都会多一次判定，评测集的误判率是批准依据。

---

## 第 2 轮（确认轮）

### 目标与方法

- candidate commit `94056fcf`；subject 同上，Draft 0.2（208 行）；上轮 candidate `ccc8d565`。
- 只核对 SF1–SF10 的闭合，以及 0.2 是否引入新的规范问题，不重新发散。
- 读取：0.2 全文；修订记录 0.2 行。对照代码：`internal/chat/chat_turn.go:325-431`（`turn.end()`、`SetBusy(false)`、`nudgeCheck`、Stop 的顺序）、`internal/personal/nudge_rules.go:314/326`（`knownNudgeKind`）、`internal/originjudge/judge_test.go` 用例清单、`skills/suga-guide/references/`（是否有 chat/rules/config 三页）、`docs/review/2026-11-30-stall-judge/` 目录内容。没有运行测试。

### SF1–SF10 闭合状态

| ID | 状态 | 依据 |
|---|---|---|
| SF1 | 关闭 | 宿主接入 chat auto 一条（L99）在判定前先过 auto 门控（键盘链、非问句、无排队、无已收插话），门控不过不判定；D2 与成本一节（L186）同步改写 |
| SF2 | 关闭 | “记录与可观测”一节（L142-151）定为独立事件 `kind=nudge, name=judge`，decision 含 error/canceled，由 `Runner.StallFinding` 写（L122）；推回时另写 `action=pushed` 的收工事件；scope freeze（L8）写明 stream-json/stderr 出现 `kind: stall`；`store/types.go` 进同步面 |
| SF3 | 关闭 | “额度”一节（L93）与 D3 写明 `NudgePushes`/`NudgePushBucket` 都把 stall 归入 promise 分支、不受 `--verify` 跳过；判定时机第 2 步（L71）改为“过滤后没有可推证据”；有对应单测（L157） |
| SF4 | 关闭 | `knownNudgeKind` 不接受 `stall`，判定不进规则文件，只由 `agents.nudge_judge` 控制（L120、D6）；超时固定 20 秒并列入非目标（L53）；“nudge_rules”说法已改为 `nudge-rules.yaml`（L63） |
| SF5 | 关闭（引出 SF11） | 架构（L117）定下抽出 `internal/judgecall`，wiring 共用 `judgeModelSpec`（L124、D7），不再留到实施时判断 |
| SF6 | 关闭 | “验证与评测”一节（L153-167）补了单测清单、ptye2e 三条场景（各配反向验证）、评测规模下限（≥20，停下类 ≥8）与 3 次跑法、真实 provider 验证 |
| SF7 | 关闭 | L164 写明真实材料脱敏、占位替换、sg_rnk9s 只作样板 |
| SF8 | 关闭 | “文档同步面”一节（L169-180）列出 README 三处、README.zh-CN、gofer 用法文档、guide 三页（`skills/suga-guide/references/{chat,rules,config}.md` 均存在且已提及 nudge）、包注释、`store/types.go`、i18n、CHANGELOG |
| SF9 | 部分关闭 | Gate 披露分支已补（L10：第 2 轮仍有阻断时交用户三选一，决定记修订记录并在 Gate 披露）；但 `review-ledger.json` 仍未建立，`docs/review/2026-11-30-stall-judge/` 只有两份报告。残留见下方 SF9 续 |
| SF10 | 关闭 | `chat_go.go:181`、`runtime_build.go:107-112` 已改正；`chat_turn.go:333-410` 核对属实（`turn.end()` 在 `:333`、`SetBusy(false)` 在 `:336`、`nudgeCheck` 在 `:410`、Stop 在 `:420` 之后）。`originJudgeSpec`（`:123`）指向其注释块起始行，函数在 `:127`，可接受 |

### SF9 续 [MEDIUM] review ledger 仍未建立

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: L10；`docs/review/2026-11-30-stall-judge/`
- 问题: 暴露度 Full，按 SR1409 与严谨规划核心合同需要 `review-ledger.json`；目录内至今只有 `spec-review.md` 与 `standards-review.md`。属流程缺口，不影响设计内容。
- 建议: 第 2 轮两轴结论出来后建立 ledger（schema 2.2.0），回填 `ccc8d565`、`94056fcf` 两轮的两轴 reviewer、finding 与 verdict，用 `validate_document --companion` 校验，然后再请求人工 Gate。

### SF11 [LOW] 抽出 `judgecall` 会改动外部来源裁决这一安全组件，但范围没有列出，等价保证也不完整

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 架构 `internal/judgecall` 一条（L117）、D7；范围（L42-46）；scope freeze（L8“不改审批”）
- 问题: 0.2 为关闭 SF5 决定把 `originjudge` 的“流式收集、严格解析、记用量”抽到 `judgecall`，并把 `originJudgeSpec` 改名为 `judgeModelSpec`。`originjudge` 是外部来源拒绝门的判定方（`wiring/origin_guard.go` 据它决定放行或拒绝），改动它的调用路径属于安全相关代码的内部等价重构，但“范围”一节没有列出，只出现在架构与 D7，与 scope freeze“不改审批”读起来有出入。L117 说“行为不变，靠现有测试守住”，而 `originjudge/judge_test.go` 现有用例覆盖了 verdict、严格解析、provider 错误、流式收集、取消与截止、提示词，没有覆盖流式 `StreamEventRetry` 带 `restart` 时清空缓冲（`judge.go` 流式回调里的 `buf.Reset()`）与流式文本为空时回退 `res.Content` 两条分支；SR1409 对内部等价重构要求每个改动点都有 characterization 覆盖。
- 建议: 范围加一条“抽出 `judgecall` 并让 `originjudge` 改用它（内部等价重构，审批行为不变）”；L117 写明抽取前先给 `originjudge` 补两条 characterization 用例（retry restart 清空缓冲、流式为空时回退 `res.Content`），抽取后不改期望值即过，并列为计划第一项验收。

### 第 2 轮结论

PASS。本轴没有开放的 `CORE_BLOCKING`。SF1–SF8、SF10 关闭；SF9 部分关闭，残留（ledger 未建）为 MEDIUM `CORE_CORRECTIVE`，须在请求人工 Gate 前补齐；新发现 SF11 为 LOW `CORE_CORRECTIVE`（`user_visible_effect: false`），不需要纠正确认轮，计划阶段落实即可。

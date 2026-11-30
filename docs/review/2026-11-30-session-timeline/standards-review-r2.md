FAIL

# standards 轴评审（第 2 轮）：会话时间线设计（Draft 0.3）

评审对象：`docs/design/2026-11-30-session-timeline-design.md`。依据：AGENTS.md、三项目分工、`2026-11-29-agent-model-param-design.md` 模板，逐条对照代码。只评审，未改设计稿。

总体：第 1 轮的结构性问题基本都已修；但有 1 条 CORE_BLOCKING——F6 / D3 / 安全第 2 条断言 `session_search` 是 External，代码里不是，照设计实施会回退 suga-ihfl 的修复。此外有 4 条 IMPORTANT。（说明：该 External 建议最初出自我第 1 轮 KF6，我当时只读了 `ledger.go:91` 的类型注释，没核对 `ToolMeta`，属第 1 轮的错误建议，在此更正。）

## 一、KF1–KF10 关闭情况

| 编号 | 结论 | 依据 |
|---|---|---|
| KF1 接口注入 | 基本关闭，留尾巴（见 KF11、KF12） | D3 在 native 声明 `TimelineReader`，personal 实现并 `var _` 断言，wiring 注入，与 `native/ledger.go:79`、`personal/ledger.go:69` 同模式，SR1 不改 layering 表。但 `TimelineQuery{SessionID}` 语义含糊，且 personal 侧 `TimelineNode` 与 native 侧 `TimelineEntry` 两套类型 |
| KF2 联动面 | 部分关闭 | 清单覆盖 runtime.go:585、manifest.go:625、capabilities.go:158、deferred_native.go、审批表、policy_table_test、schema 预算、chatui、tools.disabled、subAgentTools（`wiring/subagent.go:78` 白名单，不加即不注册，正确）。缺项与未决项见 KF14 |
| KF3 memory.Event 改动 | 关闭 | D5 已删，memory 节点由工具调用参数 + 结果派生，不改 `pkg/agentcore/memory`；F7 事实行号可信 |
| KF4 重复实现 | 大体关闭，留实施风险（KF13） | 共用 `userRequestMessage`（`segment_handoff.go:114`）、`dropMasked`（`visible.go:57`）、与“最近请求”去重、单路合并均写明 |
| KF5 模板元素 | 部分关闭 | 已补“已确认事实与规范”、第 1 轮处理表、暴露度 Full、受影响项目、`--json` 不稳定声明。规范编号仍不合模板（KF15） |
| KF6 安全 | 未关闭，且引入错误（KF11 CORE） | 见下 |
| KF7 验证 | 大体关闭 | SR3 达标：goutil assert + `t.Run`、CLI 走 `RunWithArgs`；反向验证 5 项并要求无 `[build failed]`；有 ptye2e 假模型用例并入 `make smoke-go`。仍缺 layering 守卫与 ptye2e 反向验证（KF16） |
| KF8 文件落点 | 关闭 | `internal/personal/timeline.go`、`segment_timeline.go`、`internal/cli/timeline.go` 均为新文件；现有文件余量足（`segment_handoff.go` 416、`handoff_budget.go` 592、`trace.go` 652） |
| KF9 最小化 | 关闭 | `before` 游标、`model` 节点删除；D7 明确不预留 `timeline.remind_every` |
| KF10 边界 | 关闭 | GR1 写明 xhen 主题与偏题判断不做；D6 注明显式锚点另立设计；受影响项目写“仅 suga” |

## 二、新发现

### KF11 CORE_BLOCKING：把工具定为 External，与 `session_search` 的实际元信息相反
- 证据：F6（设计稿 :57）、D3（:116）、安全第 2 条都称 `session_search` 为 External。实际 `pkg/agentcore/tools/native/ledger.go:102-104`：`ToolMeta` 返回 `{Category: CategorySearch, ReadOnly: true}`，无 External；紧邻注释（:94-101）明说“结果不是外部内容……标 external 会让外部来源守卫拒绝复制自己文件路径的写操作（suga-ihfl）”，来自 web/MCP 的内容在读取时已被单独记为 external。`:91` 的类型注释仍写“is External”，是过时注释，不能当依据。
- 问题：照设计实现会让每次调用 `session_timeline` 把会话标为 tainted，重新引入 suga-ihfl 的回归；验证段“External 与 ReadOnly 元信息”的断言也会固化这个错误。时间线内容与 `session_search` 同源（本会话自己的 entries），应同一判定。
- 建议：F6、D3、安全第 2 条改为“与 `session_search` 一致：`{CategorySearch, ReadOnly: true}`，不标 External；外部来源内容在读取时已被记录”；验证改为断言 Meta 与 `session_search` 相同，并加一条“调用后会话不被标记 tainted”。可顺手在实施任务里订正 `ledger.go:91` 的注释（属另一事项，不必挤进本设计）。

### KF12 IMPORTANT：`TimelineQuery.SessionID` 与双份节点类型
- 证据：D3（:113）`TimelineQuery{SessionID, Limit, Kinds}`；D1/名词 `TimelineNode`（personal），D3 `TimelineEntry`（native）。现有模式里“当前会话”不由工具参数给，而由实现从 ctx 取：`internal/personal/ledger.go:126`（`observeScopeFrom(ctx).sessionID`）。
- 问题：(1) 若 SessionID 由工具填，来源不明；若来自模型参数，违背“只读当前会话”（安全第 1 条）。(2) personal 的 `TimelineNode` 与 native 的 `TimelineEntry` 字段重复，要么多一层无意义映射，要么两个类型漂移。
- 建议：去掉 `TimelineQuery.SessionID`，写明“当前会话由实现从 ctx 取，工具不接受会话参数”；节点只定义一份：`BuildTimeline` 直接返回 `[]native.TimelineNode`（personal 引用 native 类型不违反分层），CLI 与工具共用。同时写明 reader 由哪个类型实现（`Ledger` 已绑 repo，manifest 处是未绑定实例，见 `manifest.go:624`，需说明未绑定时的行为）。

### KF13 IMPORTANT：D4 改动面低估：`renderPackage` 是纯函数，且有两个调用点
- 证据：`renderPackage(body string, requests, steers []string, plan string)` 只接字符串（`segment_handoff.go:355`），调用点两处：`segment_handoff.go:92` 与 `handoff.go:119`。D4 要求“第一条人工请求 + 最近节点 + 排除最近 3 条”，需要读 entries 与掩码，纯函数拿不到。设计写 `--from` 调用点为 `handoff.go:128`，实际 :128 是 `rec.Plan = e.JSON`，调用在 :119。另 `recentRequests`（:130）是 `Runner` 方法，且基于 `ListTurns(TurnCompleted)`（已采纳回合 + 当前回合），而时间线按可见 entries 扫描，两者“已采纳”口径不同，F3 所说“共用短请求判定”只能抽 filler 判定与 `userRequestMessage`，不能共用 `recentRequests` 本身。
- 建议：D4 写明“在调用方先算好时间线节文本（或给 `renderPackage` 增参），两处调用点同步改”，并写明排除“最近 3 条”按文本/seq 去重的口径；订正 `--from` 行号为 `handoff.go:119`；明确抽出的是 filler 判定函数。`foldPreviousPackage`（`handoff_budget.go:420`）现状是“renderPackage 追加的节原样保留”（:410-411 注释），剥离需要新增节标题常量并更新该注释，设计应点出。

### KF14 IMPORTANT：联动面仍有缺项，延迟加载未决
- 证据：第 1 轮 KF2 要求“决定是否进 deferred_native”。D3（:118）仍只写“deferred_native 的名单/用途/knownNativeToolNames”，没有决定。对照 `session_search` 实际出现点还缺：`pkg/chatui/palette.go:54`（FamilyMeta 归类）、`internal/chat/tool_summary_test.go`、`internal/chat/colors_test.go`、`internal/wiring/native_tools_test.go`、`internal/wiring/origin_guard_test.go:223`（只读历史工具不触发外部来源守卫，与 KF11 相关）、`internal/wiring/extra_tools_test.go:175`（子 agent 白名单断言）。`capabilities.go:158` 的 `lateToolNames` 项正确，应保留。
- 建议：D3 直接决定“进 deferred（默认）还是常驻”及理由（时间线工具使用频率低，倾向 deferred，并让 `nativeToolPurposes` 的一行用途说明“偏题自查”）；联动清单补上述几处；验证的“联动测试更新”点名这些测试。

### KF15 IMPORTANT：规范编号不合模板与仓库惯例
- 证据：模板稿（`2026-11-29-agent-model-param-design.md:56`）与仓库其他设计引用的是规范库编号（SR1403、SR1409、GR108、GR110；如 `2026-10-11-segments-projection-design.md:71`）。本稿“规范”节自编 SR1–SR4、GR1，与真实编号体系冲突（SR1/SR3 会被误认为真实规范）。暴露度 Full 对应的两轴评审依据（SR1409）、“最小充分”（SR1403）等也没有引用。
- 建议：改为引用真实编号（至少 SR1409 评审预算、SR1403 最小充分，及与分层/注释/测试对应的编号；拿不准就写 AGENTS.md 相应小节名而非自造编号），并把 AGENTS.md 的分层、1000 行、`t.Run`、ptye2e 作为“项目规范”列出。

### KF16 NIT：验证补强
- 未写“预期不改 `pkg/agentcore/layering_test.go` 的表，并跑该测试”（第 1 轮 KF7.3 未落实；设计稿 :61 只说不改表，验证段没有）。
- AGENTS.md 要求新 ptye2e 场景自身做反向验证；:162 的反向验证项都是单测层，ptye2e 场景（如工具注册去掉后用例必须失败）未列。
- 反向验证“去掉 `redact.Clean`”未列（安全第 2/3 条依赖它）。
- 验证里“fork 会话节点与源一致”需说明如何构造（fork 复制 entries 的 seq 是否保持，影响 ref），建议写一句。

### KF17 NIT：模板与措辞
- “待确认”应为模板的“待确认事项”，并按模板记录选项（`2026-11-29...:107-121`：用户原话 + 各 Q 的选项）；D6/D7 只写了所选 A，被否的 B（`EntryGoal` 锚点、`timeline.remind_every`）已在 D6/D7 与非目标里有一句话，可接受，但用户原话“好，按推荐”只在修订记录，建议在待确认事项里也留一行。
- 缺模板的“总体方案 / 架构 / 关键流程 / 安全、数据、运维与回滚”结构（回滚此处很简单：无存储变更，去掉工具与交接包节即可，建议写一句）；未写“需用户批准本设计后再写计划，不授权实施”。
- 修订记录行序为 0.1、0.3、0.2，应按版本排序。
- D2 `plan` 的“复用 session card 的步骤统计”：`session_card.go:200` 的 `fillCardPlan` 只给 `OpenSteps`（来自 `nudge.go:137 openPlanSteps` / `:226 latestPlanModel`），没有“5 步（2 完成）”的统计，实际应复用 `latestPlanModel` 与 `openPlanSteps`，计数是新写的，写准以免实施时误以为现成。
- 命名：`inspect trace` 的帮助文案已自称 “turn/model/tool/denial timeline”（`internal/cli/trace.go:23`），新命令 `inspect timeline` 的帮助文本应明确区分（会话意图与交付 vs 运行事件）。`legacy_args.go` 无需加别名，可写一句。

## 三、逐项核对要点

- native 放接口与值类型：合规（SR1；`pkg/agentcore` 不依赖 `internal/*`），不与现有类型重名（`Ledger*`、`Plan` 等）；唯一问题是 KF12 的双份类型。
- D6/D7：已为决策，待确认清空，修订记录带用户原话；符合模板，仅 KF17 的小项。
- 验证段：SR3（assert + `t.Run` + `RunWithArgs`）满足；SR4（ptye2e 假模型 + 反向验证 + `[build failed]` 检查）基本满足，缺项见 KF16。

## 结论

FAIL：KF11 为 CORE_BLOCKING（External 判定与代码相反）。修正 KF11 并处理 KF12–KF15 后可复核；KF16、KF17 可顺手处理。

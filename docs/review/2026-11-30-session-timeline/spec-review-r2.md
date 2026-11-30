FAIL

# 会话时间线设计 spec 轴评审 第 2 轮（正确性与可行性）

被评文档：`docs/design/2026-11-30-session-timeline-design.md`（Draft 0.3）。独立对照代码核实，未改设计稿。
结论：1 条 CORE_BLOCKING（KS11：`session_search` 并非 External，设计的 F6、D3、安全三处都建立在错误事实上，照做会回归 suag-ihfl）；KS1–KS10 除 KS6 部分、KS10 小缺口外基本关闭；另有若干 IMPORTANT / NIT。

## 一、KS1–KS10 关闭情况

| 编号 | 结论 | 证据 |
|---|---|---|
| KS1 | 关闭 | D1 改为只读可见 entries：`maskedRangesOf`/`dropMasked` 存在（`internal/personal/visible.go:47-67`），按 seq 单路扫描，不碰 events；`segment` 改由 `EntryCompaction` 派生，不再依赖 best-effort 事件。fork 重编号 seq 并复制保留的 entries（`fork.go:272-290`，`store/fork_store.go:31-42`），"fork 节点与源一致"对 entries 成立（但 Ref 因新会话 id/seq 必然不同，见 KS20）。 |
| KS2 | 关闭 | 预算（12 节点/1600 rune）自带；剥离可行：`foldPreviousPackage`（`handoff_budget.go:420`）已按 `splitHandoffSections` + `handoffSectionName`（`:292`、`:305`）逐节处理，"## 时间线（精简）" 的 name 为 `时间线`，在循环里 `continue` 掉该节即可（需注意节内换行，见 KS15）。 |
| KS3 | 关闭 | `renderPackage` 在 summarize 之后（`segment_handoff.go:87-92`，`handoff.go:119`），不入总结请求；`--from` 与进行中回合已写明。进行中回合可行：`recentRequests` 的 `done[turnID]` 说明当前回合 user entry 已落库，`BuildTimeline` 不按回合完成与否过滤即可。验证里缺"换段发生在回合中、最新请求出现在时间线"的断言，见 KS19。 |
| KS4 | 关闭 | `userRequestMessage`（`segment_handoff.go:114-120`）确实放行 `metaInjected`（`:46-50` 常量），设计表中显式排除 `suga.injected`；steer 另按 `suga.steer` 解码（`steer.go:50`、`isSteerItem` `:299`）。 |
| KS5 | 部分关闭 | `reply` 按 TurnID 取最后带文本的 assistant 可行（见下 D2 核实）；ref 列已写明 plan 为 `-`，正确（`ledgerMessageTypes` `ledger.go:53` 不含 plan，含 tool/compaction，所以 memory/segment 节点的 ref 可 recall）。但"plan 摘要复用 session card 的步骤统计"不成立，见 KS14。`before` 游标已删。 |
| KS6 | 部分关闭 | 接口声明在 native、`var _` 断言、注册面清单已列，分层可行。仍缺：(a) 常驻还是 `deferred_native` 的决策（R1 指出延迟会与"不确定时读一下"的用途冲突，设计只说"逐项处理"，没有定）；(b) External 的前提错误（KS11）；(c) `TimelineQuery{SessionID}` 的来源，见 KS13。 |
| KS7 | 关闭 | 不改 `memory.Event`，改由工具结果派生，可行且更简单，见下 D2 memory 核实。 |
| KS8 | 关闭 | D5 与 D1 一致：CLI 共用 `BuildTimeline`（内部走 `maskedRangesOf`），联动面已列。 |
| KS9 | 基本关闭 | `start` 已排除，输出顺序已写，不收项已写明理由。遗留：旧二进制写的无 reason 记录是普通 compaction（`segment.go:18-19`），设计 text `换段（<reason>）` 在 reason 为空时输出 `换段（）`，见 KS20；`clear` reason 的处理见 KS16。 |
| KS10 | 基本关闭 | 验证已覆盖 rewind、fork、段折叠后锚点、预算、handoff_reuse、联动、反向验证、ptye2e 假模型。缺口见 KS19。 |

## 二、0.2/0.3 新事实与机制核实

事实 F1–F7：

- F1 通过（`EntryUser/Assistant/Plan/Compaction/Tool` 均存在；`ToolResult.IsError` 在 `pkg/agentcore/api/tools.go:17-30`，store 类型文件行号以 `store/types.go` 为准）。
- F2 通过（`visible.go:47-67`；`fork` 只复制 entries）。
- F3 通过（`segment_handoff.go:114`、`:130`）。
- F4 通过（`handoff_budget.go:51`、`:420`；`segment_handoff.go:355`）。
- F5 通过。
- **F6 错误**：见 KS11。
- F7 部分错误：`title` 参数在 `native/memory.go:243` 属实；结果首行为 `<Verb> memory <id> (<scope>): <title>`，括号里是 scope（project/user），不是 kind（`memory.go:384-392`，`ParseMemoryResult` `:401-417` 校验 scope 必须是 project 或 user）。"(kind)" 应改为 "(scope)"。行号 `:388` 在 `renderMemoryChange` 内，可接受。另 `handoff.go:128` 实际是 `:119`（NIT）。

D2 memory 节点可行性：

- 工具动作名是 `add` / `replace` / `remove`（`memory.go:15-20`、`:263-275`），没有 `update`；设计写"add/update/remove"需改为 replace，且 `get`/`search` 不是写，必须排除。
- 助手消息一条只带一个 `ToolCall`（`api.Message.ToolCall` 单值，`pkg/agentcore/api/types.go:45-48`；`ExpandToolCalls` 拆开并行调用），`EntryTool` 的 `ToolResult.CallID` 与之配对，同一 TurnID 内按 CallID 配对可行。
- 但更简单且更稳：`ToolResult.Name=="memory"` 且 `!IsError` 时直接用现成的 `native.ParseMemoryResult(content)`（`memory.go:401`，chat 已用它：`internal/chat/render_memory.go:22`）得到 action/scope/id/title，无需配对；denied 或失败的写首行不匹配或为错误，自然排除。`kind` 不在首行，只在非 remove 的第二行 `kind: <k>`；若 text 格式坚持 `<scope>/<kind>`，需从该行或调用参数取，建议改为 `<action> <scope>: <title>` 省掉 kind，或明确取法。remove 首行 title 取自后端返回的 `e.Title`，可能为空，设计的"无 title 用 id"成立。
- 读 `EntryTool` 要走默认（hydrate）读取；用 `NoHydrate` 会拿到 stub。

D2 reply 按 TurnID 分组：可行。assistant entry 带 `TurnID`；`LastReply`（`lastreply.go:23-62`）说明"只要工具调用、无内容"的 assistant 消息 Content 为空，而带叙述文字的工具调用消息也有 Content，所以"回合最后一条带文本的 assistant"在以工具调用结束的回合里会取到中途叙述，不是最终交付；可接受，但 text 描述为"最后一条文本"而非"最终回答"。

D2 plan 摘要：无可复用函数，见 KS14。

D4 `foldPreviousPackage` 剥离：可行（见 KS2），前提是节内无以 `## ` 开头的行，见 KS15。

D4 锚点跨多次换段：可行。entries 全保留在账本（`segment_clear.go:13-20` 注释"old entries stay in the log"），`BuildTimeline` 扫全会话 user entries 即可，不受当前窗口限制。但 `clear` 边界见 KS16。

`--from` 是否调用 `renderPackage`：只在 `len(view.items) > 0` 时调用（`handoff.go:109-119`）；`items` 为空时 `rec.Summary = view.summary`（来源会话当前段已渲染的包，含其冻结的时间线节），不再渲染。设计"同样调用 renderPackage"不够精确，见 KS17。

D3 External 声明方式：见 KS11。

## 三、新发现

### KS11 CORE_BLOCKING：`session_search`/`recall` 不是 External，设计的 F6、D3、安全第 2 条建立在错误事实上

- 证据：`pkg/agentcore/tools/native/ledger.go:116-124`，`SessionSearchTool.ToolMeta()` 返回 `{CategorySearch, ReadOnly: true}`，无 External；注释明确写"results are not external content ... marking them external made the external-origin guard refuse writes that copy the agent's own file paths (suag-ihfl)"，由提交 `6ad9a13d fix(tools): stop treating session_search and recall results as external content` 修复。`RecallTool` 同样（`:370-377`）。仅 `fetch.go:285`、`search.go:62` 是 External。`ledger.go:90-92` 的类型文档仍写"the tool is External"，是过期注释，不能当依据。
- 影响：按设计把 `session_timeline` 标 External，使用一次整个会话即被 taint，且 external-origin guard 会拒绝把时间线里出现过的路径/文本再写入的操作，正是 suag-ihfl 修掉的回归；F6、D3 的 Meta 行、"安全"第 2 条、"验证"里"External 元信息"断言全部随之错误。外部文本在被首次读取（web/search/MCP）时已被记录为 external，时间线回显它们不会漏检，与 session_search 同理。
- 建议：F6 改为"`session_search`/`recall` 为 `ReadOnly`、非 External（suag-ihfl）"；D3 Meta 改 `{CategorySearch, ReadOnly: true}`，必要时补 `Rereadable` 的取舍说明（输出上限 100 行，不需要）；安全第 2 条改写为"非 External，理由同 suag-ihfl"；验证断言改为"Meta 非 External"。

### KS12 IMPORTANT：交接包"排除已在最近 3 条请求中的节点"缺少可用的去重键

- 证据：`recentRequests`（`segment_handoff.go:130`）返回 `[]string`，文本已被 `truncateMiddle(text, requestTextLimit)` 改写（`:173`），不带 seq；`KeepUserWordsBudget > 0` 时 n 会变成 `maxBudgetRequests`（`:158-161`），"3 条"不成立；injected 请求在 typed 不足时会补进列表（`:177-182`），而时间线 request 节点按设计排除 injected，两边集合并不相同。
- 影响：用文本比较去重会因截断与重复请求文本误判；固定"3 条"在预算模式下漏排。
- 建议：让 `recentRequests` 的内部实现返回 `(seq, text)`（对外薄包装保持签名），`buildPackage` 用 seq 集合去重；或者改为"时间线节 request 节点只取 seq 早于最近请求最小 seq 的"。同时明确锚点若恰在最近请求中则不重复输出。

### KS13 IMPORTANT：`TimelineQuery{SessionID}` 不该由工具层传，当前会话应由宿主从 ctx 取

- 证据：`LedgerQuery`（`native/ledger.go:28-48`）没有 SessionID 字段；宿主 `Ledger` 用 `observeScopeFrom(ctx).sessionID` 取当前会话（`internal/personal/ledger.go:126`），且设计"只读当前会话"。native 工具运行时并不知道会话 id，也不应接受模型传入。
- 建议：`TimelineQuery` 去掉 SessionID（或写明由实现忽略并从 ctx 取），参数 schema 不暴露 session；实现里 `observeScopeFrom(ctx).sessionID` 为空时返回明确错误。同时 redact.Clean 在宿主侧做（`ledger.go:165`），写进实现位置。

### KS14 NIT：plan 摘要"复用 session card 的步骤统计"没有可复用函数

- 证据：`session_card.go:56-60,197-209` 只有 `OpenSteps`（未完成步骤名）与 `PlanUpdatedAt`，没有"N 步（M 完成）"统计；可复用的是 `latestPlanModel`（`nudge.go:226`）、`openPlanSteps`（`:137`）、`planSymbol`（`trace.go:46`）与 `native.PlanCompleted/PlanInProgress` 常量。
- 建议：改为"解码 `native.Plan` 后自行计数，状态常量用 `native.Plan*`"；进行中步骤取 `PlanInProgress` 的第一个，无则不写 ▶ 部分；解码失败降级为不输出文本而非原始 JSON。

### KS15 IMPORTANT：时间线节内每个节点必须压成单行，否则剥离与分节会出错

- 证据：`handoffSectionName`（`handoff_budget.go:292-299`）对每行做 `TrimSpace` 后判断 `## ` 前缀，缩进行也会被当成标题（其函数注释写"不含缩进子标题"，与实现不一致）；`splitHandoffSections` 据此分节。request/steer 文本为用户原文，可含换行与以 `## ` 开头的行。
- 影响：节内出现伪标题后，`foldPreviousPackage` 剥离时间线节只会剥到伪标题处，残留部分回灌给总结模型；预算（按节点数与 rune）也失去意义。
- 建议：D4 渲染时把节点 text 的换行与连续空白折成单个空格，并保证行首不是 `## `（或统一加前缀 `- `）；加单测：含 `\n## x` 的请求经渲染 + `foldPreviousPackage` 后不残留。

### KS16 IMPORTANT：`clear` 换段后锚点与节点不应越过清空边界

- 证据：`segment_clear.go:13-20` 定义 `reason=clear`：不带 handoff 包、历史、计划，"keeps nothing from the closing segment"；旧 entries 仍在账本。设计的锚点"全会话第一条可见请求"与节点窗口会把清空前的用户话带进之后换段产生的新包，违背 clear 的语义。（`recentRequests` 也不看 clear 边界，属既有行为，但时间线体积更大、含锚点，影响更明显。）
- 建议：D4 明确：节点与锚点只取最近一次 `reason=clear` 的 compaction 记录之后的 entries；无 clear 时取全会话。工具与 CLI 仍可显示全会话（含 `换段（clear）` 节点），验证加一条用例。

### KS17 NIT：`--from` 交接的描述需精确

- 证据：`handoff.go:109-119`：仅 `len(view.items) > 0` 才走 `renderPackage`；`items` 为空时沿用 `view.summary`，其中是来源会话已冻结的时间线节。新会话之后第一次换段时，`foldPreviousPackage` 会剥掉该节，来源会话的锚点随之消失（新会话的锚点是它自己的第一条请求）。
- 建议：写明这两点是有意取舍，或在新会话包里把来源锚点保留到新会话第一条请求出现前；`renderPackage` 的行号改为 `handoff.go:119`。

### KS18 IMPORTANT：时间线节与"当前计划（原文）""本回合插话"节会重复，D4 正文与修订记录不一致

- 证据：修订记录写"与‘最近请求/当前计划’去重"，D4 只写排除最近 3 条请求，却又把 `plan`、`steer` 列入节点；`renderPackage` 已追加当前计划与本回合插话（`segment_handoff.go:355-367`）。
- 建议：D4 明确：不输出最新一个 plan 节点（已在"当前计划"节）、不输出当前回合的 steer；或整体不收 plan 节点，只收其状态变化的点。预算按此重算。

### KS19 NIT：验证补充

- 换段发生在回合进行中时，时间线含该回合请求（对应 KS3 的 R1 建议 (i)）。
- `memory` 节点：`get`/`search` 不成节点；写被拒（`memory_denied`/错误结果）不成节点；remove 无 title 用 id；中文标题按 rune 截断。
- anchor 取"第一条请求"时是否跳过短请求（"你好"等）需定：建议锚点取第一条非 filler 的人工请求。
- `clear` 边界（KS16）、含 `## ` 行请求（KS15）、预算模式下去重（KS12）。

### KS20 NIT：其他小点

- fork 用例"节点与源一致"应比较时去掉 Ref（新会话 id、seq 重编号）。
- 无 reason 的旧 compaction 记录：text 写 `换段`，不要输出空括号。
- 失败/取消回合（非 `TurnCompleted`）的 user entry 是否出现在时间线：`recentRequests` 只收已完成回合 + 当前回合；设计未写 `BuildTimeline` 的取舍，建议写明（建议收，因为用户确实说过）。
- 记忆也可经 CLI/`:remember` 等非工具路径写入，设计只收工具路径，应在"不收"里写一句。

<!-- template_id: design; template_version: 1.2.0 -->
# 会话时间线（session timeline）设计

> 状态：Draft 0.5 / 第 3 轮复核 PASS（用户同意第 3 轮），其后按 R3-1/R3-2 做未复核修订；待用户批准后写实施计划；issue `suga-g6t1`

- 思考模式：RIGOROUS；核心目标：把一个会话里“人说了什么、模型交付了什么、计划和记忆怎么变”整理成按时间排列的节点，模型能按需读取、在换段时带上，用来自查是否偏离用户要的事。
- scope freeze：节点派生规则（只读 entries）、只读工具 `session_timeline`、交接包加“时间线”一节（自带预算、不回灌）、`suga inspect timeline`；不做周期性提醒与显式主题锚点（D6、D7）；其余 deferred。
- 受影响项目：仅 suga；gofer / xhen 无需改动。`inspect timeline --json` 的字段在 0.x 期间不承诺稳定（与 `inspect trace --json` 相同）。
- 暴露度：Full——新增模型可见工具、改变交接包（新段的提示词内容）；不改审批、不改存储格式、不改 `pkg/agentcore` 已有公开接口（只在 native 新增接口与工具）。review budget：两轴评审（standards / spec），报告与 ledger 在 `docs/review/2026-11-30-session-timeline/`；停止条件：无开放 `CORE_BLOCKING`；第 3 轮及以上需用户同意。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |
| 0.2 | 2026-11-30 | Claude | 第 1 轮后的未复核修订（两轴均 FAIL，3 条 CORE_BLOCKING）：节点只从可见 entries 派生（rewind/fork 正确）；删去 D5（不改 agentcore memory 契约）；交接包新节自带预算、fold 时剥掉、与“最近请求/当前计划”去重；工具接口按 LedgerSearcher 模式声明在 native；External；列全注册面；删去 `before` 游标、`model` 节点；Q3 定为 `session_timeline` |
| 0.3 | 2026-11-30 | Claude | 用户 2026-11-30“好，按推荐”：Q1、Q2 均选 A，转为 D6、D7，待确认清空 |
| 0.4 | 2026-11-30 | Claude | 第 2 轮后的未复核修订：工具不标 External（更正 F6，KS11/KF11）；查询不带会话 ID、只留一份节点类型；deferred；节点压成单行；`clear` 边界；交接包节去重改为按 seq；memory 节点用 `ParseMemoryResult`；规范改为本地编号 L1–L5 |
| 0.5 | 2026-11-30 | Claude | 第 3 轮（PASS）后的未复核修订：manifest 与 runtime 都注册，由 `*personal.Ledger` 实现 `Timeline`（R3-1）；`approval_table_test` 名称更正、schema 预算加行、D4 短请求与锚点规则写明（R3-2） |

第 1 轮处理：

| 发现 | 处理 |
|---|---|
| KS1（CORE） | D1/D2：节点只读可见 entries（`maskedRangesOf` + `dropMasked`），不读 events；`segment` 改由 `EntryCompaction` 派生；删去 `model` 节点（`model_switch` 无 TurnID、fork 不复制 events） |
| KS2（CORE） | D4：时间线节自带预算（节点数与字符上限）；`foldPreviousPackage` 剥掉时间线节，下次换段从账本重建 |
| KF1（CORE）、KS6 | D3：`native.TimelineReader` 接口声明在消费方，`internal/personal` 实现并 `var _` 断言，wiring 注入；注册面全部列出 |
| KF3、KS7 | 删去 D5：`memory` 节点从 `memory` 工具调用参数 + 非错误工具结果派生，不改 `pkg/agentcore/memory.Event` |
| KF4、KS5 | D2/D4：共用 `userRequestMessage` 与短请求判定（抽为同包函数，不复制）；plan 摘要复用 session card 的步骤统计；`reply` 按回合取最后一条带文本的 assistant entry；交接包时间线节排除已在“最近的用户请求”中的 3 条；合并方式为单路（只有 entries） |
| KS4 | D2：在 `userRequestMessage` 之外显式排除 `suga.injected`；`steer` 单独按 `suga.steer` 解码 |
| KS3 | D4：渲染在 summarize 之后，不影响复用前缀；验证加 `handoff_reuse=prefix` 断言；进行中回合与 `--from` 交接的处理写明 |
| KF5、KF10 | 补“已确认事实与规范”；暴露度改 Full；受影响项目与 `--json` 稳定性写明；xhen 的主题与意图属 xhen；Q1 B 另立设计 |
| KF6 | 安全：工具为 External（同 `session_search`；**0.4 更正为不标 External**，见第 2 轮 KS11）；输出经 `redact.Clean`；交接包节的截断规则写明 |
| KF2、KS8 | D3/D6 列出注册与联动面 |
| KF7、KS10 | 验证补 rewind、段折叠后的第一条请求、预算上限、handoff 复用、注册联动、反向验证与 ptye2e 假模型用例 |
| KF8、KF9、KS9 | 新逻辑放新文件；删 `before`、`model`；`segment` 排除 `reason=start`；输出顺序为旧→新；handoff / rewind / undo / cwd / memory_denied 不收（理由见 D2） |

第 2 轮处理：

| 发现 | 处理 |
|---|---|
| KS11、KF11（CORE） | F6 更正：`session_search` / `recall` 不是 External（suga-ihfl，`ledger.go:116-124`、`:370-377`；`:90-92` 的类型注释过时，实施时顺手更正）；D3 与安全第 2 条改为不标 External；验证加“调用后会话不被 taint”断言 |
| KS13、KF12 | D3：`TimelineQuery` 不带会话，宿主从 ctx 的 `observeScopeFrom` 取当前会话（同 `internal/personal/ledger.go:126`）；只留 native 的 `TimelineEntry` 一份类型，`BuildTimeline` 直接返回它；manifest 未绑定 ledger 时不注册（同 `session_search`） |
| KF14、KS6 | D3：定为 deferred（与 `session_search` 同族，`pkg/agentcore/tools/deferred_native.go:19/35/50`）；联动清单补齐；FTS 检索排除其结果（`store/fts.go:287`） |
| KS12、KS18、KF13 | D4：去重改为按 seq——时间线节不收最新 3 个人工请求节点（自己按 seq 计算，不依赖 `recentRequests` 的改写文本），不收 `plan`（“当前计划”节已有）与本回合的 `steer`（“本回合插话”节已有）；`KeepUserWordsBudget` 下与“最近的用户请求”可能少量重叠，接受；只从 `recentRequests` 抽出短请求判定函数；`renderPackage` 两个调用点（`segment_handoff.go:92`、`handoff.go:119`，后者仅 `len(view.items) > 0`）；`foldPreviousPackage` 新增节标题常量并跳过该节 |
| KS15 | D2：节点文本压成单行（换行替换为空格），行首 `#` 转义，fold 剥离不会残留 |
| KS16 | D1/D4：只取最近一次 `clear`（`segmentReasonClear`）段起始记录之后的 entries，锚点也不越过该边界 |
| KS5、KF17 | D2：`plan` 节点计数自写，复用 `latestPlanModel` / `planSymbol`；不再说复用 session card |
| KS14、KS17、KS19、KS20 | F7 改为 scope；memory 动作为 add / replace / remove（get / search 不收），用 `native.ParseMemoryResult` 解析非错误的 `memory` 工具结果，不按 call_id 配对；无 reason 的旧记录显示“换段”；`--from` 行号更正；验证补回合中换段、memory 拒绝与失败、`clear`、含 `## ` 行的请求；fork 用例比较时去掉 Ref |
| KF15 | 自编 SR/GR 编号改为本地编号 L1–L5，注明出处为 AGENTS.md，避免与规范库编号混淆 |
| KF16 | 验证补 `layering_test`（预期不改表）、ptye2e 场景的反向验证、去掉 `redact.Clean` 的反向验证、fork 构造方式 |
| KF17 | “待确认”改为“待确认事项”并引用用户原话；修订记录行序更正；补“总体方案与回滚”；`inspect timeline` 帮助文本写“key moments”与 trace 的调用时间线区分 |

第 3 轮处理（`review-r3.md`，PASS）：

| 发现 | 处理 |
|---|---|
| R3-1 | D3：manifest（`manifest.go:624-625`）与 runtime（`runtime.go:584-585`）都用未绑定的 `NewLedger` 注册，绑定在 `personal.New`；`Timeline` 由 `*personal.Ledger` 直接实现，复用其 bind 与 masked 读取；未绑定实例只用于展示 schema，调用时返回明确错误 |
| R3-2 | 联动清单 `policy_table_test` 更正为 `approval_table_test.go`，并在 `tool_schema_budget_test.go` 加一行；D4 写明先剔除短请求再取最新 3 个，锚点不受短请求规则影响（第一条人工请求即使很短也是锚点） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

用户 2026-11-29 提出：会话时间线，记录用户输入、LLM 关键输出、写记忆等节点，供 agent 自查是否偏离主题。

目标：

1. 一条确定性的、不经模型改写的节点时间线（同一会话、同一时刻读两次结果相同）。
2. 模型能按需读它（工具），换段时自动带上精简版（交接包）——这两处是自查入口。
3. 人能用 CLI 看同一份时间线，判断 agent 是否在做用户要的事。

## 已确认事实与规范

事实（摸底与两轴评审 2026-11-30 核实）：

- F1 用户原话与回答是 `EntryUser` / `EntryAssistant`；计划变更是 `EntryPlan`；换段是 `EntryCompaction`（段起始记录，带 `Reason`）；工具结果是 `EntryTool`，`ToolResult.IsError` 标记失败（`internal/personal/store/types.go:35-53`）。
- F2 rewind 屏蔽的是 entry seq 区间，读者用 `maskedRangesOf` + `dropMasked`（`internal/personal/visible.go:47-67`）；events 不受屏蔽，`session/model_switch` 无 TurnID；fork 只复制 entries。
- F3 `userRequestMessage`（`segment_handoff.go:114`）放行 `suga.injected`（Stop hook / 投递），排除插话；短请求判定在 `recentRequests`（`:130`）。
- F4 交接包的小节预算只覆盖模型写的 6 节（`handoff_budget.go:51`）；`renderPackage`（`segment_handoff.go:355`）追加的节没有预算；`foldPreviousPackage`（`handoff_budget.go:420`）把上一包回灌给总结模型。
- F5 `renderPackage` 在 summarize 之后执行，不影响 `segment_handoff_reuse` 的复用前缀，只增加新段常驻 token。
- F6 `session_search` / `recall` 经 `native.LedgerSearcher`（`pkg/agentcore/tools/native/ledger.go:79`）由宿主实现，宿主从 ctx 取当前会话；元信息只有 `CategorySearch` + `ReadOnly`，**不是** External（suga-ihfl：本会话历史不算外部内容，标 External 会让外部来源守卫拒绝写操作）；二者是 deferred 工具；FTS 检索排除它们自己的结果（`store/fts.go:287`）。
- F7 `memory` 工具的调用参数带 `title`（`native/memory.go:243`），结果行形如 `<verb> memory <id> (<scope>): <title>`（`:388`），由 `ParseMemoryResult`（`:401`）解析；动作为 add / replace / remove。

规范（本地编号，出处为仓库 AGENTS.md，非规范库编号）：

- L1 分层：`pkg/agentcore` 不依赖 `internal/*`（`pkg/agentcore/layering_test.go`，本设计不改该测试的表）。
- L2 单文件 ≤ 1000 行；关键逻辑加注释。
- L3 测试用 `github.com/gookit/goutil/x/assert`，同一方法多用例用 `t.Run`；CLI 走真实分发（`RunWithArgs`）。
- L4 交互可见行为用 `test/ptye2e` + 假模型自动验证；新场景做反向验证并检查输出无 `[build failed]`。
- L5 三项目分工：时间线是执行引擎的会话记录视图，属 suga；“主题是什么、算不算偏题”的产品判断属 xhen（xhen 已有 HostContext 主题索引），本设计不做。

## 名词

- 节点：`native.TimelineEntry{At, Turn, Kind, Text, Ref}`；`Ref` 为 `<session>/<seq>`，可交给 `recall` 回读（`plan` 节点的 ref 不可 recall，输出中显示为 `-`，见 D2）。
- 人工请求：F3 的 `userRequestMessage` 判定为真，且没有 `suga.injected` 标记的 user entry。

## 范围与非目标

范围：见 scope freeze。

非目标（deferred）：

- 用模型生成主题或判定偏题（判断留给读时间线的模型本身；产品层判断属 xhen，L5）。
- 新的存储表、entry 类型或 session meta 字段（显式锚点若要做，另立设计，见 D6）。
- `--web` 页面时间线、sugasdk 公开接口（等 xhen 提需求）。
- 子 agent 会话的时间线（子 agent 不注册该工具；在父会话里只是一次 `agent` 工具调用，不成节点）。
- 翻页游标（`limit` 最多 100 足够；以后需要再加）。

## 决策

### D1 只从可见 entries 派生，不读 events

时间线在读取时从本会话 entries 合成：先 `maskedRangesOf`，再 `dropMasked`，再只保留最近一次 `clear`（`segmentReasonClear`，`segment_clear.go:22`）段起始记录之后的 entries（`--clear-ctx` 是用户明确的“从头来”，锚点也不越过它），然后按 seq 顺序单路扫描，不合并 events。理由：

- rewind 后被屏蔽的回合连同其节点一起消失（F2）；fork 的会话因为 entries 被复制，节点完整。events 两者都做不到。
- 单路按 seq 排序天然稳定，不需要时间戳对齐规则。

实现：`internal/personal/timeline.go`（新文件），`BuildTimeline(ctx, repo *store.Store, sessionID string, opts TimelineOptions) ([]native.TimelineEntry, error)`，CLI 与工具共用这一个函数，节点类型只有 native 的一份。

### D2 节点类型与取值规则

| kind | 来源（可见 entries） | text |
|---|---|---|
| `request` | 人工请求 | 原文；超过 400 rune 截断并标 `…`（不改写） |
| `steer` | 带 `suga.steer` 的 user entry | 同 request |
| `reply` | 每个回合（按 TurnID 分组）最后一条带文本的 assistant entry | 首段，最多 300 rune |
| `plan` | `EntryPlan` | `5 步（2 完成）▶ <进行中步骤原文>`，计数自写（复用 `latestPlanModel` 的解码与 `planSymbol`）；ref 显示 `-` |
| `memory` | `ToolResult.Name == "memory"` 且非 `IsError` 的 `EntryTool`，用 `native.ParseMemoryResult` 解析（add / replace / remove；get / search 解析不出，不收） | `<action> <scope>: <title>`；无 title 时用 `<id>`；按 rune 截断 120 |
| `segment` | `EntryCompaction`，排除 `Reason=start` | `换段（<reason>）`；旧记录无 reason 时为 `换段` |

不收：工具调用（memory 以外）、注入项、任务通知、撤销通知、hook 上下文、handoff / rewind / context_update 记录、`memory_denied`（未生效的写）、cwd 变更、模型切换。理由：时间线只保留“意图与交付”；其余在 `inspect trace` 里有。

所有节点文本压成单行（换行替换为空格），行首 `#` 转义为 `\#`，保证交接包里不会出现被误认的节标题。

输出顺序：旧 → 新；`limit` 取最新的 N 个。进行中的回合：已落库的 user entry 照收（`reply` 尚无则不出现）。

### D3 只读工具 `session_timeline`

- 接口：`pkg/agentcore/tools/native/timeline.go` 声明 `TimelineReader`（`Timeline(ctx, TimelineQuery) ([]TimelineEntry, error)`）与值类型（`TimelineQuery{Limit, Kinds}`、`TimelineEntry`），注释同 LedgerSearcher（“声明在消费方”）；查询不带会话，由 `*personal.Ledger` 直接实现（复用其 bind 与 masked 读取），从 ctx 的 `observeScopeFrom` 取当前会话（同 `internal/personal/ledger.go:126`），并 `var _ native.TimelineReader = (*Ledger)(nil)` 断言；manifest（`manifest.go:624-625`）与 runtime（`runtime.go:584-585`）与 `session_search` 一样用未绑定的 `NewLedger` 注册、在 `personal.New` 里绑定；未绑定实例只用于展示 schema，调用时返回明确错误。
- 参数：`limit`（默认 30，最多 100）、`kinds`（可选）。只读当前会话。
- 返回：纯文本，每节点一行 `<ref>  <HH:MM>  <kind>  <text>`，经 `redact.Clean`；为空时一行说明。
- Meta：`Category: CategorySearch, ReadOnly: true`，不标 External（与 `session_search` / `recall` 相同，F6）；deferred 工具。
- 工具描述写明用途：“开始新的大步骤前，或不确定当前做的事是否仍是用户要的时，读时间线对照最初与最近的请求。”
- 注册与联动面（实施时逐项处理，计划里列为检查清单）：`internal/wiring/runtime.go:585`（与 `session_search` 同处、所有模式）、`internal/wiring/manifest.go:625`、`internal/wiring/capabilities.go:158` 的 late 工具名、`pkg/agentcore/tools/deferred_native.go` 的名单/用途/`knownNativeToolNames`、`store/fts.go:287` 的检索排除、审批策略表与 `approval_table_test.go`（ACP kind）、`tool_schema_budget_test.go`（加一行预算）、`pkg/chatui/toolline.go` 与 `palette.go:54`、测试 `internal/chat/tool_summary_test.go`、`internal/chat/colors_test.go`、`internal/wiring/native_tools_test.go`、`internal/wiring/origin_guard_test.go`、`internal/wiring/extra_tools_test.go:175`、`tools.disabled`。子 agent 走白名单（`internal/wiring/subagent.go:78`），不加入即不注册。顺手更正 `ledger.go:90-92` 过时的 External 注释。

### D4 交接包加“## 时间线（精简）”

`renderPackage` 在“当前计划（原文）”之后追加一节，渲染逻辑放新文件 `internal/personal/segment_timeline.go`：

- 内容：锚点（D1 范围内第一条人工请求，多次换段后仍是它）+ 最近的 `request` / `steer` / `memory` / `segment` 节点。去重按 seq：不收最新 3 个人工请求节点（“最近的用户请求”节已有；`KeepUserWordsBudget` 下可能与该节少量重叠，接受）、不收 `plan`（“当前计划”节已有）、不收本回合的 `steer`（“本回合插话”节已有）、不收短请求（从 `recentRequests` 抽出的短请求判定函数，两处共用）。顺序：先剔除短请求，再去掉最新 3 个人工请求；锚点不受短请求规则影响（第一条人工请求即使很短也是锚点）。
- 预算：最多 12 个节点、总计 1600 rune；超出从最旧节点开始丢，锚点保留。
- 回灌：新增节标题常量，`foldPreviousPackage`（`handoff_budget.go:420`）跳过该节（它是派生内容，下次换段从账本重建），总结模型不会看到它；节点已压成单行（D2），剥离不会残留。
- 复用：渲染在 summarize 之后（F5），不影响复用前缀。
- `renderPackage` 是纯函数，两个调用点：`segment_handoff.go:92`（换段）与 `handoff.go:119`（`--from`，仅 `len(view.items) > 0` 时调用）；时间线节由调用方构建后传入，`--from` 的锚点取来源会话的第一条请求。

### D5 `suga inspect timeline <session>`

与 `inspect trace` 并列，按 `internal/cli/trace.go` 的结构单独成文件 `internal/cli/timeline.go`，用 `inspect.Add` 注册，帮助文本写“key moments of a session”以与 `inspect trace` 的调用时间线区分：默认文本（D3 行格式加日期），`--json` 每行一个节点，`--limit`、`--kinds`；未知 kind 与不存在的会话报错。联动：帮助文本、命令注册测试、i18n 文案。

### D6 不加显式主题锚点（原 Q1，用户选 A）

锚点就是本会话第一条可见人工请求，不加 `:goal`、不新增 entry 类型。若以后需要显式锚点，另立设计（触及存储格式）。

### D7 不做周期性提醒（原 Q2，用户选 A）

自查只靠 `session_timeline`（按需）与交接包时间线节（换段时）；不在请求里附周期性临时消息，也不预留 `timeline.remind_every` 配置键。

## 总体方案与回滚

一个派生函数（D1/D2）供三处读取：模型工具（D3）、交接包节（D4）、CLI（D5）。不改存储与已有接口，回滚即删除新文件并撤回各注册点；已写入的交接包里残留的时间线节在下次换段时被 fold 剥离，无需迁移。

## 待确认事项

（无。Q1、Q2 由用户 2026-11-30“好，按推荐”确认为 D6、D7。）

## 安全

1. 只读本会话可见 entries，范围不超过 `session_search` 的 `scope=current`；不跨会话。
2. 工具不标 External（F6）：时间线是本会话自己的历史，与 `session_search` / `recall` 同一判断；会话已有的 taint 状态不因读取而改变，被 taint 的原文照原样出现（不提升可信度）；输出经 `redact.Clean`。
3. 交接包时间线节只含用户原文与模型自己的回答/计划/记忆标题的截断，受 D4 预算约束；CLI 输出同样经 `redact.Clean`。
4. 不新增写入路径，不改审批。

## 验证

单测（goutil `assert` + `t.Run`）：

- `timeline_test.go`：构造含人工请求 / `suga.injected` / steer / 任务通知 / plan / memory 成功、失败与被拒 / compact（start、threshold、clear、无 reason）/ 含换行与 `## ` 行的请求的会话，断言节点顺序、kind、按 rune 截断、单行化、注入与失败写被排除；rewind 之后被屏蔽回合的节点消失；`clear` 之前的节点与锚点不出现；fork（`Runner.Fork` 构造）会话节点与源一致（比较时去掉 Ref）；进行中回合只出 request；回合中换段时节点顺序正确。
- 工具：`limit` / `kinds`、ReadOnly 且非 External 的元信息、调用后会话不被 taint、`redact.Clean`、FTS 检索不返回其结果；子 agent 注册表无此工具；`tools.disabled` 生效；deferred / manifest / 策略表联动测试更新。
- 交接包：> 12 节点时只留锚点与最近节点；预算上限；排除最近 3 条请求；多次换段后锚点仍为第一条请求；`foldPreviousPackage` 输出不含时间线节；`handoff_reuse` 仍为 prefix。
- CLI：`suga inspect timeline` 经 `RunWithArgs`，文本、`--json`、`--limit`、`--kinds`、错误路径。

分层：跑 `pkg/agentcore/layering_test.go`，预期通过且不改其表。

反向验证（每项确认对应断言失败，且输出无 `[build failed]`）：去掉 `dropMasked`；去掉 `clear` 边界；去掉 `suga.injected` 排除；去掉单行化；去掉 fold 剥离；去掉预算裁剪；去掉 `redact.Clean`；把工具标成 External；把工具加进子 agent 白名单；ptye2e 场景临时去掉交接包时间线节。

端到端：`test/ptye2e` 新场景——假模型在第 2 回合调用 `session_timeline`，断言工具结果含第 1 回合的请求；再调低换段阈值触发换段，用 `suga inspect trace --transcript` 检查新段交接包含“时间线（精简）”一节；加入 `make smoke-go`。另用一个真实 provider 跑一轮带该工具调用的对话，做不到时在交付说明写明。

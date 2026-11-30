FAIL

# standards 轴评审：会话时间线设计（Draft 0.1）

评审对象：`docs/design/2026-11-30-session-timeline-design.md`。依据：AGENTS.md（分层、文件行数、注释、验证）、三项目分工、`2026-11-29-agent-model-param-design.md` 模板。只评审，未改设计稿。

总体判断：归属（suga）和“派生视图、不落库”的方向合理，分层大方向可行；但设计没有交代 native 工具如何拿到 internal 数据、D5 的真实改动面被低估、并列出的复用点不足，且缺少模板的“已确认事实与规范”一节与修订记录里的评审处理。有 1 条 CORE_BLOCKING（接口注入未设计）。

## 发现

### KF1 CORE_BLOCKING：`session_timeline` 工具与 internal 数据之间的接口未设计，分层与包归属没写清
- 证据：设计稿 :56 把 `BuildTimeline` 放 `internal/personal/timeline.go`，:73-77 说工具“与 `session_search` 同处、同模式”，但没写工具放哪个包、依赖什么。`session_search` 的做法是在 `pkg/agentcore/tools/native/ledger.go:79-83` 于消费方声明 `LedgerSearcher` 接口，由 `internal/personal/ledger.go:69`（`var _ native.LedgerSearcher = (*Ledger)(nil)`）实现，再在 `internal/wiring/manifest.go:625` 与运行时注册处注入。`pkg/agentcore` 不得依赖 `internal/*`（`pkg/agentcore/layering_test.go`），`native` 工具不能直接调 `personal.BuildTimeline`，也不能使用 `TimelineNode` 类型。
- 问题：若实现时把 `TimelineNode` 定义在 internal 而 native 引用，会违反分层；设计应预先固定接口形态。
- 建议：在 D3 写明：`native` 包内声明 `TimelineReader` 接口（如 `Timeline(ctx, TimelineQuery) (TimelineResult, error)`）与 `TimelineNode`/`TimelineQuery`/`TimelineResult` 值类型（native 侧，仅含字符串/时间/整数），`internal/personal` 实现并加 `var _ native.TimelineReader = ...`，wiring 注册。`BuildTimeline` 返回 native 类型或做一次映射。同时说明“只读当前会话”由实现侧绑定 session id 保证（不信任模型传参）。

### KF2 IMPORTANT：新工具的联动登记面没列，范围与验证会漏改
- 证据：`session_search` 出现在 `internal/wiring/capabilities.go`、`internal/wiring/approval_table_test.go`、`internal/wiring/tool_schema_budget_test.go`、`internal/wiring/native_tools_test.go`、`internal/acpserver/policy_table_test.go:84`（需 `acp.ToolKind`）、`pkg/agentcore/tools/deferred_native.go`（是否延迟加载）、`pkg/chatui/palette.go`/`toolline.go`、`internal/chat/tool_summary_test.go`。manifest 侧（`manifest.go:625`）还有一份无宿主注册。
- 问题：设计只说“注册与 session_search 同处”，没列审批表、ACP kind、schema 预算、是否进 deferred、聊天工具行摘要、子 agent 不注册的具体机制；“工具 schema 预算”这类现有守卫会因新工具失败。
- 建议：D3 增加“联动清单”并在验证里引用对应守卫测试（审批表、policy_table、tool_schema_budget）；明确是否进 `deferred_native`（本工具使用频率低，倾向延迟加载以省 schema 预算，需决定）。

### KF3 IMPORTANT：D5 的真实改动面被低估，且跨了 pkg/agentcore
- 证据：设计稿 :87 称“唯一的写入侧改动”“由 Governed 层事件携带”。但 `memory.Event`（`pkg/agentcore/memory/governed.go:42-53`）没有 title 字段，`RecordMemoryEvent`（`internal/personal/memory.go:100-112`）只能从 `ev` 拿数据。要补 title 必须改 `pkg/agentcore/memory` 的 `Event` 并在 Governed 各写入路径填充，这是公开契约（agentcore 对 xhen 经 SDK 可见）的变化。
- 建议：D5 写明改 `memory.Event` 加 `Title string`、各 action（add/update/delete）取标题的来源、delete 时标题已不存在如何处理；受影响项目注明“含 `pkg/agentcore/memory` 公开字段新增（兼容）”；验证加 Governed 事件测试。若想收窄，可评估去掉 D5（不带标题只显示 id+kind），或回读记忆库补标题（会让“确定性派生”依赖外部状态，不推荐）。属于“可删的最小化”候选，请在待确认里或决策里说明取舍。

### KF4 IMPORTANT：与现有实现的重叠没有逐项划清，存在重复实现风险
- 证据：
  - 交接包已有“最近的用户请求（原文）”节（`internal/personal/segment_handoff.go:36`、`renderPackage` :355-），D4 又加“第一条请求 + 最近 12 个 request/plan/memory/segment 节点”，其中 request 与既有最近 3 条请求、plan 与“当前计划（原文）”内容重复，包体会同时出现两份最近请求。
  - 请求过滤已有 `userRequestMessage`（`segment_handoff.go:114`）与 `recentRequests`（含 filler 判断“<6 字符”，:121 附近）；D2 说“同 `recentRequests` 规则”，但并未要求抽出共用函数，易复制一份 filler 判定。
  - “合并方式参照 `mergeTrace`”（`internal/personal/trace.go:67`）：只是参照，但 `mergeTrace` 的入参是 events+plans，时间线需 entries+events+plans 三路，应说明是新写合并还是泛化；`internal/cli/export.go:247 writeExport` 已把 entries 与 events 合并输出，设计未提；`session_card.go`（`SessionCard`/`fillCardPlan`）已有计划摘要逻辑，D2 `plan` 节点的“步骤数与状态计数 + 进行中步骤”应复用而不是再写一份；`LastReply`（`internal/personal/lastreply.go:23`）读整个会话取最后回复，D2 的 `reply` 要“每回合最后一条”，不是同一函数，“同一规则”的说法含糊。
- 建议：D4 明确与现有两节的关系（建议：时间线节只放“第一条请求 + 最近的 plan/memory/segment 节点”，request 不重复进最近 3 条已有的范围，或用时间线节取代“最近请求”节并说明迁移）；D1 列出复用点：`userRequestMessage`/filler 判定抽共用函数、plan 摘要复用 session card 的实现、掩码（`maskedRanges`/`dropMasked`，rewind 后正确性依赖它）复用；确认 `BuildTimeline` 如何处理 masked 范围（设计只说“读的就是当前 entries”，但 `LastReply` 显示必须显式 `dropMasked`，该点是 rewind 验证的关键）。

### KF5 IMPORTANT：模板必需元素缺失或不完整
对照 `2026-11-29-agent-model-param-design.md`：
- 缺“已确认事实与规范”一节：当前行内引用混在“背景”里，且没有列适用规范编号（该参考稿列 SR1403、SR1409、GR108、GR110；本稿未列任何 SR/GR 规范，也没提 G021–G024 分层规则）。建议单列该节，逐条给文件:行号，并列出分层、文件行数、注释、测试规范编号。
- 修订记录只有 0.1，无“第 N 轮处理”表；因首稿可接受，但请在评审后补。
- 暴露度写 Light，理由“交接包新增一节、不改审批”。但新增模型可见工具、改交接包（进入模型上下文，影响提示词前缀与缓存）、改 `pkg/agentcore/memory.Event` 契约，参考稿对“新增工具参数”判 Full。建议至少在“安全”里论证为何不是 Full，或改 Full（见 KF6）。
- 受影响项目写“仅 suga”，同时又在 D6 说 gofer 可用 `suga inspect timeline`、非目标里提 xhen/sugasdk，形成对 gofer/xhen 的隐含契约；参考稿写法“gofer 经 `-a suga`、xhen 经 SDK 无需改动”。建议改写为“受影响项目：仅 suga；gofer/xhen 无需改动”，并声明 `--json` 输出格式是否承诺稳定（否则 gofer 会开始解析）。
- 待确认项格式基本符合（A/B + 推荐），Q3（工具名）属低价值问题，可直接定为 `session_timeline` 并删除 Q3。

### KF6 IMPORTANT：安全一节遗漏工具的 taint/External 属性与交接包注入面
- 证据：`SessionSearchTool` 标 External，使用即把会话标记 tainted（`pkg/agentcore/tools/native/ledger.go:94-96` 注释）。设计安全第 2 条说“被 taint 的内容原样出现……不提升可信度”，但没决定 `session_timeline` 是否 External（时间线包含历史 user/assistant 原文及可能来自外部的内容）。D4 把节点原文写进交接包（进入模型上下文并持久为段起始记录 Summary）也未论述污染传播：已有“最近请求”节同样如此，应说明时间线节沿用同一处理。
- 建议：安全节增加：工具的 External 取值及理由（建议与 `session_search`/`recall` 一致）、交接包新节的截断/脱敏沿用 `requestTextLimit` 等既有机制、`inspect timeline` 输出是否经 `writeExport` 同款 redact 选项（`internal/cli/export.go:247` 有 `redact` 参数，时间线 CLI 可能被粘贴到别处）。

### KF7 IMPORTANT：验证缺少规范要求的几项
- 证据：AGENTS.md 验证节：新场景要有反向验证、终端交互走 `test/ptye2e`、真实分发。设计 :114 要求“走真实分发（`RunWithArgs`）”已有；:115 反向验证只列两项（去掉 D4 追加、去掉注入过滤）。
- 缺口：
  1. 工具层 limit/kinds/cursor 测试没写明用 `goutil/x/assert` + `t.Run`（AGENTS.md 规范），建议在验证里一句话带上。
  2. 反向验证未覆盖：rewind 掩码（去掉 `dropMasked` 后“rewind 后节点消失”应失败）、“同一时刻 entry 在前”的排序、D5 title 回退、“子 agent 不注册”。
  3. 没有分层守卫的验证：新增 native 类型后需跑 `pkg/agentcore/layering_test.go`；`layerAllowed` 表若 native 新增依赖需同步（本设计应无新增边，但应写“预期不改表”）。
  4. 没有“真实分发 CLI”对 `--kinds/--limit/--json` 与未知会话的错误路径；`inspect` 子命令注册（`internal/cli/trace.go:23` 同族）与 `legacy_args.go` 别名是否要加也未说。
  5. 反向验证要求“筛输出含 `[build failed]`，先确认替换生效”（记忆：reverse-verify-check-build），可在验证里写一句。
  6. 工具触发效果（“模型会不会在该读的时候读”）只有 P1 按需，没有任何度量；至少需要一条端到端用例用假模型脚本驱动工具调用，而不是只靠 :116 的“一次真实模型 chat”。
- 建议：补齐以上；端到端用 `test/ptye2e` 假模型即可，无需交互时可用 `RunWithArgs` 级测试。

### KF8 NIT：文件规模与结构落点
- 证据：`internal/personal/trace.go` 652 行、`segment_handoff.go` 416 行、`observe.go` 602 行，均有余量；`timeline.go` 新文件合适。但 D4 在 `segment_handoff.go` 内追加渲染与 12 节点预算逻辑，建议放新文件（如 `segment_handoff_timeline.go`），避免该文件日后逼近 1000 行。`internal/cli` 的 `inspect timeline` 应按 `internal/cli/trace.go` 结构单独成文件（“CLI 照 gofer 结构写”：入口薄、逻辑在 internal）。
- 建议：D1/D6 写明文件落点；单文件 ≤1000 行与“关键逻辑加注释”无需重述。

### KF9 NIT：新增概念的最小化
- `kinds` 过滤、`before` 游标、`next_cursor`：session_search 已有游标范式，可复用其游标编码（`internal/cli/session_search_cursor_test.go` 说明已有游标语义）；若时间线 ≤100 节点即够用，可先只保留 `limit` 与 `kinds`，游标留 deferred，减少一个有状态概念。
- `model` 与 `steer` 节点：对“偏题自查”价值有限，`model` 节点尤其可删；`segment` 节点只在交接包里需要时再留。建议 P1 只保留 request / reply / plan / memory / segment，其余 deferred，并写明取舍。
- Q2 的 `timeline.remind_every` 配置在 A 方案下不引入，设计里应明确“不预留配置键”。

### KF10 NIT：xhen/suga 边界表述
- 归属 suga（执行引擎/trace）合理：时间线只是会话账本的确定性派生视图。非目标已排除“模型判定偏题/主题”与 sugasdk 接口，划线基本清楚。建议再加一句：xhen 的主题索引（HostContext）与意图/原话约束属 xhen，suga 不引入 topic 字段（与 Q1 A 一致），且“`:goal` 若后续要做，归属需先评估是 suga 的 chat 命令还是 xhen 的意图层”。Q1 的 B 方案（新增 `EntryGoal`）已触及会话存储格式，建议在 B 里标注需另立设计。

## 结论
FAIL：KF1 为 CORE_BLOCKING（工具与 internal 数据的接口注入与类型归属未设计，直接关系分层守卫）。修复 KF1，并处理 KF2–KF7 的 IMPORTANT 项后可进入第 2 轮复核。

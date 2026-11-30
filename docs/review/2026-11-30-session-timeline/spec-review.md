FAIL

# 会话时间线设计 spec 轴评审（正确性与可行性）

被评文档：`docs/design/2026-11-30-session-timeline-design.md`（Draft 0.1）。评审者独立核对代码，未改设计稿。
结论：存在 2 条 CORE_BLOCKING（D1 的"rewind 后自动正确"对 events 不成立；D4 的"现有小节预算"不存在），其余为 IMPORTANT / NIT。

## 核对通过的事实

- `userRequestMessage` 位于 `internal/personal/segment_handoff.go:114`，`renderPackage` 位于 `:355`，`mergeTrace` 位于 `internal/personal/trace.go:67`，`RecordMemoryEvent` 位于 `internal/personal/memory.go:100`，行号准确。
- `compaction/compact` 事件（`compact.go:397`）、`session/model_switch` 事件（`runner_sessions.go:70`，attrs 为 from/to）、steer 的 `suga.steer` 标记（`steer.go:50`）、EntryPlan（`plan.go:55`）都真实存在。
- 子 agent 工具集来自白名单 `subAgentTools[kind]` 加 `extraTools`（`internal/wiring/subagent.go:327`），不在白名单里的工具不会出现，"子 agent 不注册"成立。
- `memory_write` 事件 attrs 现无标题（`memory.go:104-107`），与设计描述一致。

## 发现

### KS1 CORE_BLOCKING：D1 "rewind 后自动正确" 对 events 来源的节点不成立

- 证据：rewind 屏蔽的是 entry 的 seq 区间（`internal/personal/visible.go:43-68`，`store.SeqRanges.Hidden(seq)`），而 events 没有 seq，只有 `TurnID` 与 `StartedAt`（`store/types.go:235-251`）。`trace.go` 的 `mergeTrace` 也明确不做屏蔽（visible.go 注释：trace 保持可审计，用零值 ExcludeSession）。
- 影响：设计说"参照 `mergeTrace`、读的就是当前 entries，rewind 后自动正确"。照 `mergeTrace` 的做法，被 rewind 掉的 request/reply/plan 若不显式 `dropMasked` 会重新出现；`memory` / `segment` 节点来自 events，没有 seq，rewind 掉的回合里写的记忆、发生的换段仍会显示。`model_switch` 事件根本没有 TurnID（`runner_sessions.go:70` 未设），无法按回合屏蔽。
- 建议：明确两条规则并写进验证：(a) entries 一律 `maskedRanges` + `dropMasked`（同 `LastReply`、`recentRequests`）；(b) events 按 TurnID 过滤——先用 masked 区间求出被屏蔽 entries 的 turn 集合（该回合所有 entries 都被屏蔽才算屏蔽），再丢掉这些回合的 events；无 TurnID 的事件（model_switch）保留或按时间落在被屏蔽回合范围内处理，设计需选一种。`segment` 节点更可靠的来源是 `EntryCompaction` 记录本身（`compact.go:384` 写入，含 Reason、FirstKeptSeq，有 seq，可 mask），不依赖 best-effort 事件。另 fork（`store/fork_store.go` CreateForkedSession 只复制 session 与 entries，不复制 events）后 memory / segment / model 节点会丢失，"fork 后自动正确"也只对 entries 成立，需写明或承认。`mergeTrace` 只能借鉴"事件与 entry 按时间交错"的思路，且其排序规则（同刻事件在前）与设计相反，不宜说"参照"，应单独实现。

### KS2 CORE_BLOCKING：D4 所谓"交接包现有小节预算"不适用于追加的小节

- 证据：`handoffSectionBudgets`（`handoff_budget.go:51`）只覆盖模型写的 6 个小节（任务/坐标/验证/进度/下一步/引用），作用在 `normalizeHandoffBody` 与 `foldPreviousPackage`（`:420`）。`renderPackage`（`segment_handoff.go:355-367`）追加的"最近请求 / 本回合插话 / 当前计划"没有任何预算，也没有总长约束。
- 影响：设计写"总长受交接包现有小节预算约束（超出从最旧节点开始丢）"，这个机制不存在，需新做；而且追加小节会进入下一次折叠：`buildPackage` 把 `previous`（含全部追加小节）经 `foldPreviousPackage` 原样喂给总结模型（`compact.go:546`），`foldPreviousPackage` 对未登记预算的 `##` 小节只原样保留。时间线节（最多约 13 条 x 300–400 字符，约 4–5 KB）因此每段都被作为"已有摘要"输入，模型可能把它抄进正文，造成与追加节重复的标题。现有的 requests/plan 节有同样风险，但时间线体积大得多。
- 建议：(a) 在 `renderPackage` 或其调用方自行实现时间线节字节预算（给出具体数字，如 2–3 KB，并说明"丢最旧、保留第一条"的实现位置）；(b) 让 `foldPreviousPackage` 把"## 时间线（精简）"节剥掉（与"最近的用户请求"同理不回灌，时间线每次由账本重新生成），并在 `handoffPrompt` 里说明；(c) 在设计里新增小节标题常量，与 `recentRequestsHeading` 并列，避免 `canonicalHandoffHeadings` 误判。

### KS3 IMPORTANT：D4 对 segment_handoff_reuse 的影响没有论证，且需要补充 buildPackage 的取数时机

- 证据：复用路径（`segment_handoff_reuse.go`、`compact.go:576` 起 `summarize`）延续旧段最后一次请求的前缀并追加一条指令；`renderPackage` 在 `summarize` 之后才执行（`segment_handoff.go:87-91`），所以追加一节不改变该次调用的请求前缀，缓存复用不受影响。新段的前缀本来就变，且包在段内冻结（compaction 记录 Summary 保存全文，`compact.go:384`），所以不会引起段内缓存抖动。结论是影响小，但设计没有写这一点，验证段也没有断言。
- 影响：设计正文说 Q2 的周期性提醒会破坏缓存，却对 D4 完全不提，评审者无法确认已考虑；另外包体变大会增加新段每次请求的 token 成本（段内每个请求都带）。
- 建议：在 D4 补一段"时间线节只在 `renderPackage` 追加、不进入总结请求，所以不影响 handoff_reuse 前缀；代价是新段常驻 N 字节"，验证里加一条断言 `handoff_reuse` attr 仍为 `prefix`（可借 `compact_reuse_test.go` 现有夹具）。时间线数据需要在 `buildPackage` 里取（该函数已持有 ctx、sessionID、masked 读取手段），注意进行中的回合 entries 尚未 adopted：`recentRequests` 用 `done[turnID]` 处理，时间线也要同样纳入当前回合的请求（换段发生在回合中时），否则最新请求不在时间线里。
- 另：跨会话交接 `handoff.go`（`--from`）使用另一条构包路径，设计未说明是否带时间线，建议写进非目标。

### KS4 IMPORTANT：D2 `request` 节点的"排除注入"与 `userRequestMessage` 的实际行为不一致

- 证据：`userRequestMessage`（`segment_handoff.go:114-120`）排除 context update、segment context 与 `isInjectedItem`（task notice、steer、turn interrupted、undo，见 `context.go:39`），但 `metaInjected`（Stop hook 回复、socket delivery、`suga run --injected`）故意放行（函数注释写明"still pass"），`recentRequests` 通过排序处理，`turnPrompt` 则丢弃。
- 影响：设计写的"排除注入、任务通知、撤销通知"对 `metaInjected` 不成立，hook 回复会作为 `request` 节点出现，污染"人说了什么"；设计的单测"注入被排除"在 hook 回复上会失败或与实现分歧。
- 建议：明确 `metaInjected` 的处理（建议单独 kind 或直接排除，且交接包精简版跳过）。`steer` 节点不能通过 `userRequestMessage` 取得（它因 `isInjectedItem` 被排除），需要单独解码 `Metadata[metaSteer]`（`steer.go:300` 有现成读取 helper），设计应写明。`isFillerRequest` 复用与"短请求照收但交接包跳过"一致，可行。

### KS5 IMPORTANT：D2 `reply` 规则与 `LastReply` 不同，且 "plan" 节点的 ref 不能被 recall 稳定读取

- 证据：`LastReply`（`lastreply.go:23-62`）取整个会话最后一条非空 assistant，并带 `turnUnfinished` 判断；"每回合最后一条非空 assistant"是新逻辑，不是"同一规则"。该函数用 `NoHydrate: true` 读取，只取 Content，可以复用这个读取方式避免打开会话文件。`ledgerMessageTypes`（`ledger.go:53`）不含 plan，plan 节点 ref 交给 `recall` 只会读到 seq 之后的下一条消息，不是该 plan。
- 影响：设计"ref 可交给 recall 回读原文"对 `plan`、`memory`、`segment`、`model` 节点不成立（events 没有 seq，只有 event id）。D3 又要求每行都有 `<ref>`。
- 建议：D2 表增加"ref"列：request/reply/steer 为 `<session>/<seq>`，plan 为 seq 但注明 recall 不适用，event 类节点无 ref（行里写 `-`）；`recall` 的说明和 D3 工具描述同步，别让模型拿 `-` 去 recall。`before` 游标需要对 entries（seq）与 events（时间+id）混排给出稳定定义，建议统一用"节点在合并序列里的下标 + 快照时间"或 `(at, id)` 复合键，并说明会话增长时的重复/跳过行为（可参照 `store/fts_cursor.go` 的快照做法）。

### KS6 IMPORTANT：D3 注册位置不止一处，且"与 session_search 同模式"漏了几个必须联动的地方

- 证据：`session_search` 注册在 `internal/wiring/runtime.go:585`（运行时）与 `internal/wiring/manifest.go:625`（manifest 诊断），都在 `removeDisabledTools` 之前（`runtime.go:628`）；名单类硬编码还有 `capabilities.go:158` 的 `lateToolNames`、`pkg/agentcore/tools/deferred_native.go:19-50` 的 `DefaultNativeDeferredTools`、`nativeToolPurposes`、`knownNativeToolNames`（后者决定 `tools.deferred_native` 配置是否接受该名字）。
- 影响：只在一处注册会导致 manifest 与真实运行时不一致，或 `lateToolNames` 缺名导致主机 ExtraTools 同名 panic，或工具被 `deferred_native: auto` 之外既不延迟也没有用途说明。是否延迟需要决策：延迟意味着模型要先 tool_search 才知道它存在，与"不确定时读一下"的自查用途冲突，应当默认常驻或在 purposes 里写清。
- 分层：`session_search` 的工具定义在 `pkg/agentcore/tools/native`，通过 `LedgerSearcher` 接口由 `internal/personal.Ledger` 实现（接口声明在使用方）。`BuildTimeline` 放 `internal/personal` 没问题，但工具必须同样在 `pkg/agentcore/tools/native` 里声明 `TimelineReader` 接口，不能让 pkg 依赖 internal（`layering_test.go` 会拦）。设计要写出这一点与接口形状。
- 输出一致性：`session_search` 每行是 `<ref>  <role>  <snippet>`（ledger.go 描述），没有 HH:MM；设计的 `<ref>  <HH:MM>  <kind>  <text>` 是同族但不同列，说"一致"应改成"同族"。输出走 `redact.Clean`（`ledger.go` Execute）也应沿用，设计的"安全"一节没提。`ToolMeta` 需标 `ReadOnly`、`CategorySearch`，同样不要标 External（`ledger.go` 注释说明了原因，见 suag-ihfl）。
- 建议：D3 增加"注册点清单"：runtime.go、manifest.go、`lateToolNames`、deferred 名单与用途、`knownNativeToolNames`，并规定"当前会话"如何取得（`session_search scope=current` 用的是运行时 observe scope 的 sessionID，参见 `memory.go:70-76` 的 `observeScopeFrom`）。

### KS7 IMPORTANT：D5 可行，但落点比设计描述更宽

- 证据：`memory.Event`（`pkg/agentcore/memory/governed.go:42-53`）没有标题字段，`Governed.Write` 的事件构造在 `:215`，此处 `op.Title` 已 sanitize（`:151`），`e.Title` 也可用（remove 时 `op` 无标题，只能靠后端返回的 `e.Title`，可能为空）。`RecordMemoryEvent` 在 `internal/personal/memory.go:100` 的 attrs 循环里再加 `title` 即可，由 `internal/wiring/memory_runtime.go:94` 调用。
- 影响：设计说"由 Governed 层事件携带"，实际要改 `pkg/agentcore/memory` 的公开 `Event` 结构（加 `Title string`）和 Write 的事件构造，属 agentcore 公共面变更；向后兼容成立（新增字段，零值不写 attrs，旧事件走 `<id>` 回退），但要注意：remove/delete 没有标题，设计的节点文本格式需给出该情形；denied 事件（`:335`）要不要带标题未说。标题已经过 `Sanitize`（redact.Clean），写进 events attrs 不新增泄漏面，这点设计可以明说。截断 120 字符应按 rune 而非字节，否则中文标题会被截出乱码。
- 建议：在 D5 明确改动文件（`governed.go` Event 字段 + 构造、`memory.go` attrs），补 remove 的文本规则，截断按 rune，并在 agentcore 单测里加一条 Governed 事件含标题的断言。

### KS8 IMPORTANT：D6 结构基本符合，但缺 `RunWithArgs` 之外的几处联动

- 证据：`inspect` 子命令在 `internal/cli/root.go:85-94` 通过 `inspect.Add(...)` 注册，每个子命令是 `newXxxCommand(ctx, stdout, stderr) *capp.Cmd`（`trace.go:19`），参数用 `AddArg("session", ...)`，flag 用 `StringVar/BoolVar/IntVar`。设计的 `--json/--limit/--kinds` 与之匹配；入口应薄，实际渲染放 `internal/personal`（同 `WriteTrace`），打开 store 的样板可参照 `runTrace`（`trace.go:70-90`）。
- 需补：(a) `root.go:44` 的帮助文本与 `inspect` 的描述（"trace / stats / export / manifest / rules"）要同步，`registration_test.go`、`rules_doc_test.go` 这类测试可能校验命令清单；(b) `legacy_args.go` 的映射不需要加，但要确认没有校验"所有 inspect 子命令均有映射"的测试；(c) i18n：`i18n.go`/`i18n_cli_test.go` 存在，帮助文本是否需要翻译要核对；(d) CLI 读 store 要用同样的 `maskedRangesOf`（`visible.go:47` 已有非 Runner 版本，适合 CLI 使用），否则 CLI 与工具看到的不一致，与 KS1 同源。
- 建议：设计的 D6 加"与工具共用 `BuildTimeline`，CLI 只负责格式化"，并写明读取只读 store 的方式。

### KS9 NIT：D2 的遗漏与可商榷收项

- 可考虑加入：`EntryHandoff`（`--from` 交接，段 0）与 `EntryRewind`（rewind 发生点，对偏题自查很有价值，模型应知道"这里回退过"）；会话 cwd 变更事件（`trace.go:447` 的 `sessionCwdChangedEvent`）；`undo`（metaUndo 条目被 `isInjectedItem` 排除，但它代表用户撤销）。至少在"不收"里显式说明这些，免得评审者以为遗漏。
- `memory_denied` 事件是否收：设计只收 `memory_write`，写被拒（需确认、被墓碑）也是偏题自查线索，建议在非目标里说明。
- `plan` 文本样例 `5 步（2 完成）▶ 写 T5 单测`：`native.Plan` 的状态字面值需核对（`planSymbol`，`segment_handoff.go` 有现成映射），计数规则以代码为准。
- `segment` 节点 reason 取值（`start/threshold/manual/idle`，`segment.go:19-24`）里 `start` 是会话开头的快照记录，不是换段，应排除；设计 text `换段（<reason>）` 对 `start` 会产生噪声节点。
- `before` 游标、`limit` 上限等边界值设计给出了，但"取最新 N 个"与"游标翻更早"的输出顺序（升序还是降序）没写。

### KS10 IMPORTANT：验证段覆盖不足，反向验证需补

- 缺项：(a) rewind 的断言只写了"节点随之消失"，应分别覆盖 entries 节点与 events 节点（memory/segment），这是 KS1 的回归测试；(b) fork 后的预期行为；(c) 段折叠：多个 `compact` 之后，`BuildTimeline` 仍返回跨段的完整节点，而 `recentRequests` 只看当前窗口，要断言"第一条请求"来自整会话而不是当前段；(d) 交接包预算（KS2）的字节上限与"丢最旧保留第一条"；(e) `handoff_reuse` 仍为 `prefix`（KS3）；(f) D5 的 agentcore 单测与旧事件无标题回退；(g) 工具名在 manifest、`tools.disabled`、deferred 名单中的联动（KS6），子 agent 注册表无该工具已列；(h) `metaInjected` 请求的处理（KS4）；(i) 当前回合未 adopted 时换段的最新请求。
- 反向验证：设计列的"去掉 D4 追加、去掉注入过滤"可行，需注意 AGENTS.md 要求破坏后仍能编译、先确认替换生效；建议再加"去掉 masked 过滤""去掉 events 的 turn 过滤"两项，对应 KS1。
- 端到端：AGENTS.md 要求交互式 chat 才出现的行为用 `test/ptye2e` 伪终端加假模型自动跑，并进 `make smoke-go`；"换段阈值调低 + 真实模型"可以作为补充，但"做不到时在交付说明写明"不满足该要求。换段时交接包含时间线一节，用假模型即可断言（`suga inspect trace --transcript` 或检查 compaction 记录的 Summary），应改为 ptye2e 或 CLI 级自动用例。

## 小结

方向与分层（派生视图、只读工具、交接包追加、CLI 子命令）可行，但 D1 对 events 的 rewind/fork 语义、D4 的预算机制两处与代码事实不符，必须在设计里修正后才能实施；D3/D5/D6 的落点需补全；验证段需按 KS10 扩充。

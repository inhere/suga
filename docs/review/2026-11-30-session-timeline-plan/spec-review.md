<!-- template_id: review; template_version: 1.2.0 -->
# 会话时间线（session timeline）实施计划 评审（Spec/Executability 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `288ad8d2`；subject `docs/plans/2026-11-30-session-timeline-plan.md`；消费已批准设计 `docs/design/2026-11-30-session-timeline-design.md` Draft 0.5（`375d1fd0`）
- 修订版本: Draft 0.1
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY；没有参与该计划的编写或修订，也没有读同目录的 standards-review.md）
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴（模板结构、代码组织、L1–L5 适用性、治理档位）；设计决策 D1–D7 本身；实施代码

## 输入与方法

- 规范: `idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，BOUND，FULL，17 个资源，delivery `s2:C0TJVugR8Kpr8ZAERo543A`，payload sha256 已核对一致；`AGENTS.md`。
- 已读：计划全文、设计全文、参考格式 `docs/review/2026-11-29-agent-model-param-plan/spec-review.md`。
- 对照代码：`internal/personal/segment_handoff.go`（:25-38、:52、:60-93、:114-237、:239、:355-366）、`handoff.go`（:60-137）、`handoff_budget.go`（:175-195、:292-322、:380-435）、`visible.go`（:40-70）、`ledger.go`（:55-135、:266-280）、`steer.go`（:40-60）、`context.go`（:30-50、:97-200）、`nudge.go:226`、`trace.go:46`、`segment.go:18-25`、`segment_clear.go:22/:112`、`observe.go:40-75`、`fork.go`（:75-135、:228-290）、`taint.go:54-60`、`runner.go:460-470`；`store/types.go`、`store/entries.go`（:120-160、:213-225）、`store/toolbody.go`（:169-210、:523-538）、`store/fts.go:284-287`、`store/fts_test.go:587-601`；`pkg/agentcore/tools/native/ledger.go`（:79-150）、`memory.go`（:340-420）；`pkg/agentcore/tools/deferred_native.go`；`pkg/agentcore/tool_validation.go`（:15-40、:223-300）；`internal/wiring/runtime.go:570-600`、`manifest.go:610-640`、`capabilities.go:155-159`、`subagent.go`（:60-110、:195-240、:320-345、:416-423）、`approval_table_test.go`、`tool_schema_budget_test.go`、`native_tools_test.go:70-100`、`origin_guard_test.go:215-290`、`extra_tools_test.go:160-180`、`subagent_policy_t8_test.go:50-70`；`internal/acpserver/policy.go:472`、`policy_table_test.go:84`；`pkg/chatui/palette.go:54`、`toolline.go:140-146/:507`、`palette_test.go`、`toolline_test.go`；`internal/cli/root.go:80-95`、`trace.go`；`internal/config/deferred.go`；`test/ptye2e/chat_deferred_test.go`、`fakellm_test.go:490-515`；`Makefile:144-150`；现有用例 `handoff_test.go`、`segment_handoff_test.go`、`compact_budget_test.go:110-160`。
- 方法：逐任务核对符号、签名、行号和调用点；grep 核对 `-run` 名称；逐条推演 RV1–RV13；逐条对照设计“验证”；全仓 grep `"session_search"` 核对注册/联动面；对新逻辑会碰到的现有精确断言逐个查看。没有运行测试（只读评审，结论靠代码阅读和推演）。

## 验收标准

逐项核对结果（无问题的只记结论）：

- 符号与行号：前置检查列出的 17 个 expected symbols 都存在；`visible.go:47/57`、`segment_handoff.go:92/114/239/355`、`handoff.go:119`、`handoff_budget.go:420`、`nudge.go:226`、`trace.go:46`、`steer.go:50`、`segment_clear.go:22`、`memory.go:401`、`native/ledger.go:90-92`（过时的 External 注释）、`runtime.go:585`、`manifest.go:625`、`capabilities.go:158`、`fts.go:287`、`palette.go:54`、`subagent.go:78`、`root.go:87`、`internal/personal/ledger.go:126` 都与代码一致。通过。
- `renderPackage` 调用点：生产代码只有 `segment_handoff.go:92` 和 `handoff.go:119` 两处，测试里没有直接调用，计划列全了。通过。但新节对现有精确断言的影响没有核对，见 PSF1。
- 合同签名：`TimelineReader`/`TimelineEntry`/`TimelineQuery` 放在 native，不依赖 internal，满足 L1；`BuildTimeline(ctx, *store.Store, sid, opts)` 能用 `maskedRangesOf` 和 `ListEntries` 实现；`*Ledger` 有 `store()` 和 `maskedOf`，能实现 `Timeline`。通过。取数方式和 masked 来源没写清，见 PSF5。
- `-run` 名称：`TestBuildTimeline`、`TestLedgerTimeline`、`TestSessionTimelineTool`、`TestHandoffTimeline`、`TestRenderPackage`、`TestSegmentHandoff`、`TestHandoffFrom`、`TestInspectTimeline`、`TestChatTimeline` 目前都没有同名用例。`TestFoldPreviousPackage` 会匹配到已有的 `TestFoldPreviousPackageDropsStaleCoordinates`（compact_budget_test.go:213），这正好覆盖“其他节完整”，算有益匹配。`TestLayering` 在 `pkg/agentcore/layering_test.go:84`。注意 T2 的 `-run` 不含任何现有 handoff_reuse 用例（`TestHandoffReuse*`），所以 ㉒“现有 prefix 断言照旧通过”在 T2 的 focused 命令里跑不到，要到 T4 全量才会跑（见 PSF6）。
- 设计“验证”落点：见下方“设计验证对照”。
- RV1–RV13：见下方“反向验证推演”。
- SR1301：见下方“SR1301 安全核对”。

### 反向验证推演

| RV | 能否编译 | 目标断言会不会失败 | 结论 |
|---|---|---|---|
| RV1 去掉 `dropMasked` | 能 | ③ 会出现被屏蔽回合的 request/reply | 有效 |
| RV2 去掉 clear 截断 | 能 | ④ 会出现 clear 之前的节点 | 有效 |
| RV3 去掉 `metaInjected` 排除 | 能 | ① 会出现注入项（`userRequestMessage` 放行 injected，segment_handoff.go:114-120） | 有效 |
| RV4 去掉单行化 | 能 | ① 会出现换行，也不会转义 `\#` | 有效 |
| RV5 去掉 `redact.Clean` | 能 | ⑪ 假 key 原样出现（假 key 要选 `redact` 能识别的格式） | 有效 |
| RV6 Meta 加 External | 能 | ⑩ 会失败；⑭ 照计划写法不一定失败 | 部分有效，见 PSF4 |
| RV7 加进子 agent 白名单 | 能 | ⑬ 不会失败：子 agent 注册表只从 `native.BuildTools` 里按白名单挑（subagent.go:327-337），`session_timeline` 不在 catalog 里 | 无效，见 PSF4 |
| RV8 去掉 fts 排除 | 能（`IN (?, ?)` 要同步改占位符数） | 只有 ⑮ 用 legacy 账本夹具时才会失败 | 有条件，见 PSF4 |
| RV9 去掉 fold 跳过 | 能 | ㉑ 会失败 | 有效 |
| RV10 去掉 12/1600 裁剪 | 能 | ⑯⑰ 会失败 | 有效 |
| RV11 去掉“最新 3 个”排除 | 能 | ⑱ 会失败 | 有效 |
| RV12 先取最新 3 个再剔除短请求 | 能 | ⑱ 里“继续”占了名额，第 4 新的请求消失 | 有效（夹具要把短请求放在最新 3 个之内） |
| RV13 不追加时间线节 | 能 | ptye2e 的交接包断言会失败；前提是场景里的节非空，见 PSF1 | 有条件 |

### 设计验证对照

| 设计“验证”条目 | 计划落点 | 结论 |
|---|---|---|
| timeline_test：人工请求/injected/steer/任务通知/plan/memory 成功·失败·被拒/compact（start、threshold、clear、无 reason）/换行与 `## ` | ①②④ | 已覆盖；“被拒”在工具结果里就是 IsError（memory.go:353），可以和“失败”合并 |
| rewind、clear、fork、进行中回合、回合中换段 | ③④⑤⑥⑦ | 已覆盖；⑤ 的比较方式错了，见 PSF3 |
| 工具：limit/kinds、元信息、不 taint、redact、FTS、子 agent、disabled、联动 | ⑨–⑮ | 已覆盖；⑭⑮ 和 RV7 的构造有问题，见 PSF4；联动面有遗漏，见 PSF6 |
| 交接包：>12、预算、排除最近 3 条、多次换段锚点、fold、prefix | ⑯–㉒ | 已覆盖；锚点规则和现有用例冲突，见 PSF1；去重口径见 PSF2 |
| CLI：RunWithArgs 文本/json/limit/kinds/错误 | T3 `TestInspectTimeline` | 已覆盖；`--json` 的脱敏没写，见 PSF8 |
| 分层 | T1 `TestLayering` | 已覆盖 |
| 反向验证 10 项 | RV1–RV7、RV9、RV10、RV13 | 都有对应，另外加了 RV8、RV11、RV12；RV7 无效 |
| 端到端 ptye2e + smoke + 真实 provider | T3、T4 | 已覆盖；deferred 怎么调用见 PSF7 |

### SR1301 安全核对

- 鉴权（认证与授权）：不适用。没有新增网络入口；CLI 读本机 store，和 `inspect trace` 相同。
- 注入防护：已核对。fts 排除列表用占位符参数（fts.go:286-287），扩到 3 项时要同步改 `IN (?, ?, ?)`；节点单行化并转义行首 `#`，交接包里不会伪造出节标题；不拼接命令。
- 秘密不进日志/输出/仓库：部分核对。工具输出和 CLI 文本输出都经 `redact.Clean`；CLI `--json` 没写要脱敏，见 PSF8。交接包里的时间线节和现有“最近的用户请求”节一样不脱敏，与设计安全第 3 条一致。
- 入参校验：已核对。`limit` 截到上限，`kinds` 用 enum（预校验支持数组元素的 enum，tool_validation.go:237-277），CLI 拒绝未知 kind。`maximum` 的取舍见 PSF7。
- 资源归属：已核对。工具只读 ctx 里 `observeScopeFrom` 给出的当前会话，未绑定或 ctx 里没有会话时报错；子 agent 不注册（子 agent 的 `personal.New` 不传 Ledger，subagent.go:223-240）；fork 子 agent 受 `forkAllow` 白名单限制（subagent.go:222）。

## 发现

### PSF1 [HIGH] 锚点落在“最新 3 个请求”里时怎么处理没写，计划写的规则会让现有精确断言失败，与“现有用例不改即过”的声明冲突（CORE_BLOCKING [BUG]）

- 证据:
  - 计划 :196-201：第 1 步取锚点，第 4 步“去掉按 seq 最新的 3 个 request”，第 6 步“锚点始终保留”。计划 :81 写“交接包的现有内容由现有用例不改即过来保证”，:222 写“现有交接包用例判定不变”。
  - `internal/personal/handoff_test.go:20-33` 的 `handoffSource` 只有一个请求 “source work”（11 个字符，不是短请求）；:76 是精确断言 `assert.Eq(t, "SUMMARY-main-1\n\n"+recentRequestsHeading+"\n1. source work", rec.Summary)`；这条路径就是 `handoff.go:119`（`len(view.items) > 0`）。
  - 计划 ㉓ 本身要求“`--from` 交接包含来源会话的锚点”。
- 影响: 照计划实施，锚点“source work”同时是最新 3 个里的一条，按“始终保留”会追加一节 `## 时间线（精简）\n- HH:MM request source work`，`TestHandoffGeneratesSummaryWithoutTouchingSource` 失败。计划的 fail-closed 条款（:104）要求停下，T2 卡住。执行者如果自行改断言，每个请求数 ≤3 的会话，交接包都会把第一条请求重复两遍，与 D4“按 seq 去重”的目的相反。如果执行者自行规定“锚点在最新 3 个里就不出”，则 ㉓（单请求夹具）和 ptye2e（两回合，计划 :235-236）的时间线节为空，“含 `## 时间线（精简）`”的断言和 RV13 都会失败。两种实现给模型的交接包不同，现有用例和新用例总有一边过不了。
- necessity proof:
  - core_acceptance：目标 3 / T2 完成标准“现有交接包用例判定不变”与 ㉓、ptye2e 交接包断言。
  - necessary_causal_chain：不采纳 → 执行者按“锚点始终保留”实现 → handoff_test.go:76 失败 → 按 :104 停下，或改断言后单请求会话的交接包重复锚点 → T2 核心验收失败（现有用例判定被改）。
  - minimal_owner：计划 T2 动作第 1/4/6 步与 ㉓、T3 ptye2e 场景的夹具说明。
  - deletion_alternative：PASS（定一条规则并调整夹具即可，不新增机制）。
  - scope_effect：无新增 Module/Interface/Schema/state。
- 建议: 在 T2 写明二选一。(a) 锚点已在“最新 3 个人工请求”之内（即已在“最近的用户请求”节里）时不再单列，候选为空就不出节；同时把 ㉓ 的来源夹具改成至少 4 条非短请求，把 ptye2e 场景改成至少 4 回合，或让它带一个 memory/segment 节点，保证节非空。(b) 保留“始终出锚点”，那就删掉 :81/:222 的“不改即过”，在 T2 文件清单里写明要改 handoff_test.go:76 的期望值，并说明接受重复。设计 D4 的“去重”倾向于 (a)。

### PSF2 [MEDIUM] 时间线自己数的“最新 3 个请求”和 `recentRequests` 的口径不同，被取消/失败回合的请求可能两节都不出现（CORE_CORRECTIVE，user_visible_effect: true）

- 证据: `recentRequests`（segment_handoff.go:130-165）只收已完成回合加上 `turnID` 的请求（`done` 映射，:131-141、:163-165）；请求不够 3 条时用 injected 补；`PinFirstUser` 打开时会把第一条请求加在最前（:207-229）；它也不看 clear 边界。`BuildTimeline` 按计划（:140-141）只做屏蔽和 clear 截断，不过滤回合状态。失败/取消回合的条目仍然可见，并按前缀重放（context.go:97-150）。
- 影响: 设想请求依次是 R1、R2、R3、R4（Ctrl-C 取消）、R5（进行中）。`recentRequests` 给出 R2、R3、R5，时间线去掉的最新 3 个却是 R3、R4、R5。结果 R4 两节都没有，R2 两节都有。D4 写的理由是“最新 3 个已在‘最近的用户请求’节里”，这个理由在取消回合（常见操作）下不成立。`PinFirstUser` 打开时，锚点也会重复。进行中回合两边口径一致（都算 `turnID`），这一点没问题。
- 建议: 让 `recentRequests` 同时返回所选条目的 seq（或者另给一个返回 seq 集合的内部函数），由 `handoffTimeline` 按这组 seq 排除，不再自己数 3 个。节点的 seq 可以从 `Ref` 解析，也可以给 `handoffTimeline` 传入带 seq 的内部类型。⑱ 加一个子用例：被取消回合的请求处在最新 3 个之内时，它仍然出现在时间线节里。这仍然是“按 seq 去重”，不依赖改写后的文本，不违背 D4。

### PSF3 [MEDIUM] ⑤ fork 用例只去掉 Ref 来比较，正确的实现也会失败（CORE_CORRECTIVE，user_visible_effect: false）

- 证据: `fork.go:254` 给每个回合换新 ID（`newTurnID()`），`fork.go:282` 把 seq 重编为 1..n、保留 `CreatedAt`。`TimelineEntry` 有 `Turn` 字段（计划 :132）。计划 :165 写“节点去掉 Ref 后与源一致”，设计“验证”一节的写法相同。
- 影响: fork 后每个节点的 `Turn` 都不同，⑤ 在正确实现下也会失败，触发 :104 的停止条款。
- 建议: ⑤ 改为比较 `(At, Kind, Text)`，或者同时去掉 `Ref` 和 `Turn`，并写明源会话只取到 fork 目标回合为止（`forkVisibleEntries`，fork.go:108）。

### PSF4 [MEDIUM] RV7 无效，RV6→⑭ 和 RV8→⑮ 照计划写法不一定失败；同类问题一次列全（CORE_CORRECTIVE，user_visible_effect: false）

- 证据与出现点:
  1. RV7：子 agent 的工具表由 `toolRegistry` 从 `native.BuildTools(...)` 里按白名单挑出（subagent.go:327-337）。`session_timeline` 由 runtime 单独注册，不在 catalog 里，把名字加进 `subAgentTools` 什么都不会改变，⑬ 仍然通过。
  2. RV6→⑭：计划把 ⑭ 放在 `internal/wiring/origin_guard_test.go`。现有写法是 `rt.tools.ExecuteTool(api.WithSessionID(...))`（:244-265），而 `observeScopeFrom` 读的是 personal 包的私有 key（observe.go:48-52、:70-73），只设 `api.WithSessionID` 拿不到当前会话。真实的 `session_timeline` 在这种 ctx 下会返回“没有当前会话”的错误，不产生任何结果文本，外部来源守卫没有可匹配的内容，⑭ 在 RV6 下照样通过。“会话不被 taint”由 personal 的 `taintMarker` 决定（taint.go:54-60），wiring 的 `ExecuteTool` 路径看不到它。另外，即使标了 External，写操作的参数不引用结果里的文本也不会被拒（参见 :268-274 的写法）。
  3. RV8→⑮：现在的写入路径已经不把工具结果放进 FTS（fts_test.go:587-591：“Only a ledger written before tool results left the index holds tool rows at all”）。用新账本写的 ⑮ 不加排除也会通过，RV8 不会失败。
- 影响: 执行者做反向验证时“断言没有失败”，按 :103-104 停下，或者在提交说明里写进一条无效的 RV。真正兜住 RV6 的只有 ⑩，⑬ 的“子 agent 不注册”没有一个会失败的反向验证。
- 建议:
  - RV7 改为“在 `toolRegistry` 里额外 `Register(native.NewSessionTimelineTool(...))`（或经 `extraTools` 注入）”，⑬ 断言子 agent 注册表不含该名字。
  - ⑭ 改到 `internal/personal`（可以用 `withObserveScope`），或者走真实回合（`Runner.Run` + 假 provider 调用 `session_timeline`）。断言两点：会话 meta 没被 taint；下一次写操作的参数含时间线结果里 ≥`tools.OriginWindow` 的片段，也没有被拒。
  - ⑮ 写明照 `TestFTSSearchExcludesRetrievalToolTranscripts` 的做法，用 `openLegacyLedger` + `t1NamedTool(t, "session_timeline", ...)` 构造，最好直接在这个用例里加一行。

### PSF5 [MEDIUM] `BuildTimeline` 的取数方式没写，换段路径每次会读回整个会话的工具正文；masked 来源前后矛盾（CORE_CORRECTIVE，user_visible_effect: false）

- 证据:
  - 计划 :140 只写“先 `ListEntries`”。`ListEntries` 默认按 `NoHydrate=false` 把搬出去的工具正文从会话文件读回来（store/types.go:226-231、toolbody.go:523-538）。`loadHistory` 特意用了 `NoHydrate`（context.go:128-132）。T2 要在每次换段（segment_handoff.go:92）和 `--from`（handoff.go:119）时整会话调用一次。
  - 计划 :149 写“masked 读取复用 `bindMasked` 注入的函数；未注入时退回 `maskedRangesOf`”，可 :139 的 `BuildTimeline` 签名不收 masked，处理顺序（:140）里它自己调 `maskedRangesOf`。`Ledger.Timeline` 到底调 `BuildTimeline` 还是另写一份，没有定。
  - 两个调用点传什么 `TimelineOptions` 没写。传了 `Limit` 就会丢锚点。
- 影响: 长会话（几千条 entry、几 MB 工具输出）每次换段都多一次全量正文读取。会话文件读不了时 `BuildTimeline` 报错，时间线节变空（计划已处理，不会让换段失败），但本来不必读这些正文。masked 来源不定，可能出现两份读取逻辑。
- 建议:
  - 在 T1 写明 `ListEntries` 用 `Types: [user, assistant, tool, plan, compaction]`、`NoHydrate: true`，只对 `ToolResult.Name=="memory"` 且非错误的条目调用 `HydrateEntries`。stub 只保留预览（toolbody.go:184、:204-210），所以 memory 结果仍要 hydrate。
  - 写明 `Ledger.Timeline` 直接调 `BuildTimeline(ctx, repo, current, ...)`，删掉 :149 的 bindMasked 句；或者给 `BuildTimeline` 加一个 masked 参数，二选一。
  - 写明两个调用点传 `TimelineOptions{}`（Limit=0、Kinds=nil），出错时用 `slog.Warn` 记录，并写一个注释说明可以忽略的理由。

### PSF6 [LOW] 注册/联动面和测试清单有遗漏或写错，同类一次列全（CORE_CORRECTIVE，user_visible_effect: false）

- 证据与出现点:
  1. `tool_schema_budget_test.go:57` 的总额 `toolSchemaBudgetTotal = 24800` 只比实测高约 2%（注释写的是 24,206）。新工具的 schema（描述加 6 个 kind 的 enum）大约 600–900 字符，很可能超过总额。计划只写了“加一行预算”。
  2. “审批策略表所在文件”（计划 :37、:127、:155）在生产代码里不存在：审批结果由 Meta 推出，ACP kind 由 Category 映射（acpserver/policy.go:472）。表只存在于测试里：`internal/wiring/approval_table_test.go:90`，以及计划漏掉的 `internal/acpserver/policy_table_test.go:84`（ACP kind 行，设计写的“（ACP kind）”实际在这里）。
  3. `pkg/chatui/palette_test.go:34`、`pkg/chatui/toolline_test.go:105-108` 和 `internal/chat` 里的两个用例对应，计划没列。“toolline 归入 `session_search` 同一组”时，`summaryLedger` 读的是 `query`/`ref`（toolline.go:507-512），对 `limit`/`kinds` 没有意义，要写明用哪个摘要函数（或者不加，只出工具名）。
  4. `inspect` 组的帮助文本 `"Inspect sessions: trace / stats / export / manifest / rules"`（root.go:85）要加上 timeline。CLI 的帮助文本是英文常量，“i18n 文案文件”不一定需要改（internal/cli/i18n.go 只管错误文案），可以写明“不需要时不改”。
  5. `make smoke-go` 跑的是整个 `./test/ptye2e/` 包（Makefile:146-147），不是按列表维护，Makefile 不用改。
  6. ㉒ 依赖的 `TestHandoffReuse*`（segment_handoff_reuse_test.go）不在 T2 的 `-run` 里，要么把它加进去，要么写明到 T4 全量才验证。
- 影响: 第 1 项在 T1 的 wiring 测试里一定会碰到，属于可以预见的返工；其余各项照计划做会漏改，或者找不到要改的文件。不影响最终用户可见结果。
- 建议: 在 T1 写明“按实测调高 `toolSchemaBudgetTotal`，测量值写进注释”；把“审批策略表所在文件”换成两个具体的测试文件；补上 chatui 的两个测试文件并写明摘要函数；在 T3 加上 root.go:85 的帮助文本；Makefile 一项写“无需改动”；T2 的 `-run` 加上 `TestHandoffReuse`。

### PSF7 [LOW] deferred 的实际机制和 schema 细节可以在计划里定下来（CORE_CORRECTIVE，user_visible_effect: false）

- 证据: deferred 只在 `tools.deferred_native: auto` 时生效，未设置时不延迟任何工具（internal/config/deferred.go:9-14；chat_deferred_test.go:25 显式设置）。设置了 auto 以后，调用方式是 `tool_search {"query":"select:<name>"}` 再加 `tool_call {"name":..., "arguments":...}` 代理（fakellm_test.go:505-513；默认 `deferred_apply: segment`，deferred_native.go:55-72）。计划 T3（:235）把这个核实留给了执行者。schema 的“最大 100”：如果写成 `"maximum": 100`，真实运行时预校验会直接拒绝 150（tool_validation.go:285），而 ⑨ 要求截到 100。⑨ 的“非法 kind 由预校验拒绝”在 native 包里要调 `agentcore.PrepareToolCalls`（tool_validation.go:26，参照 internal/wiring/native_tool_args_test.go:51）。⑬ 的“为 deferred”同样要先设 `deferred_native: auto`。
- 影响: 执行者要自己摸索，弱一些的执行者容易在 ptye2e 里卡住。不影响最终结果。
- 建议: T3 写明：ptye2e 默认配置下假模型直接调用 `session_timeline`；如果要覆盖 deferred，就设 `deferred_native: auto`，走 `tool_search select:session_timeline` → `tool_call`，并且总结请求（不带 tools）要回文本。T1 写明 schema 不加 `maximum`（和 `session_search` 一样只写在描述里），由 Execute 截断；⑨ 用 `agentcore.PrepareToolCalls` 验证 enum；⑬ 先设 `deferred_native: auto`，再断言该工具被延迟。

### PSF8 [MEDIUM] `inspect timeline --json` 没写要脱敏，与设计安全第 3 条不一致（CORE_CORRECTIVE，user_visible_effect: true）

- 证据: 计划 :231 只写了文本格式“经 `redact.Clean`”，:230 的 `--json` 没提脱敏，T3 的验证（:239）也没有密钥用例。设计安全第 3 条写“CLI 输出同样经 `redact.Clean`”。`inspect trace --transcript` 在写出时用 `redact.Secrets` 脱敏（transcript.go:61、:68）。
- 影响: 照计划实施，用户以前贴进请求里的 API key 可能在 `--json` 输出里原样出现（被 gofer 或脚本收进日志）。计划没有明说不脱敏，所以记为纠正项；如果最终实现确实不脱敏，就属于 SR1301“秘密不进输出”的违规。
- 建议: T3 写明 `--json` 的 `text` 字段也经过 `redact.Clean`，`TestInspectTimeline` 对文本和 `--json` 各加一条假 key 断言。

### PSF9 [LOW] 若干 D2/D4 细则没有断言，或者没定唯一写法（CORE_CORRECTIVE，user_visible_effect: false）

- 证据与出现点:
  1. D2 的 `plan` 文本格式 `5 步（2 完成）▶ <进行中>`、memory 没有 title 时用 `<id>`、reply 取“首段”，在 ①② 里都没有对应断言。
  2. 失败/取消回合写的 compaction 不会被采纳（context.go:184），按计划它仍会出 `segment` 节点。这样做是否可以接受没写。clear 记录本身算不算节点（“之后”是否包含边界）也没写。
  3. 锚点不越过 clear（设计 D1/D4）只在 ④ 里测了节点，没测交接包里的锚点。
  4. `HH:MM` 用 UTC 还是本地时区没写，测试要固定 TZ 或注入时间才能得到确定结果。
  5. `timelineAnchor(entries)`（计划 :145）的入参类型没写，它和 `handoffTimeline` 第 1 步自己取锚点的关系也没写，两处可能各写一份。
- 影响: 回归时可能悄悄变掉；实现会有细微差别，不影响核心验收。
- 建议: ① 补上 plan/memory 无 title/reply 首段的断言；写明不被采纳的 compaction 怎么处理，以及 clear 记录本身出不出节点；④ 或 ⑳ 补“clear 之后的交接包锚点”；写明时区；删掉 `timelineAnchor` 或写明它的签名，并规定 `handoffTimeline` 调用它。

## 覆盖缺口与限制

- 没有运行任何测试或反向验证；RV 的有效性、schema 字符数和取数代价都来自代码阅读与推演。PSF6-1 的超额是估算，没有实测。
- 没有逐行读 `segment_handoff_reuse.go` 的复用前缀算法。F5“renderPackage 在 summarize 之后”沿用设计第 3 轮的结论，只核对了 `buildPackage` 的调用顺序（segment_handoff.go:79-93）。
- 没有核对 T4 主机脚本 `tmp/xhen-p1/wt-repo.ps1` 的内容，只确认它存在。
- 没有读同目录的 `standards-review.md`，以保持两轴独立。

## 结论

FAIL（BLOCKED）。有 1 条开放的 `CORE_BLOCKING`：PSF1，锚点规则与现有精确断言及 ㉓/ptye2e 冲突，计划照写不可执行。另有 7 条 `CORE_CORRECTIVE`（PSF2–PSF8 中的 MEDIUM 项建议在计划批准前修正）和若干 LOW。

## 剩余风险与后续

- 修订时把 PSF1 的规则二选一写死，并同步调整 ㉓ 和 ptye2e 的夹具；PSF2 建议一起改成复用 `recentRequests` 的 seq，两处修订改的是同一段。
- PSF3、PSF4 修正以后，T1 的反向验证才能全部按 :103 的要求“对应断言失败”。
- 下一轮只需看 T1 的验证与 RV 两段、T2 的动作与验证两段、T3 的 CLI 与 ptye2e 两段的 diff。

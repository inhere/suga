<!-- template_id: review; template_version: 1.2.0 -->
# 会话时间线（session timeline）实施计划 评审（Spec/Executability 轴，第 2 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `bf4cba31`；subject `docs/plans/2026-11-30-session-timeline-plan.md`；消费已批准设计 `docs/design/2026-11-30-session-timeline-design.md` Draft 0.5（`375d1fd0`）；上轮 candidate `288ad8d2`，上轮报告提交 `a5861879`
- 修订版本: Draft 0.2
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY）。没有参与计划的编写或修订；没有读同目录的 standards-review.md（只看了计划里 PS1–PS8 的处理说明，用来判断其中影响可执行性的条目）
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴；设计决策 D1–D7 本身；实施代码；`git diff 288ad8d2..bf4cba31` 以外、且不依赖变更项的章节（沿用第 1 轮结论）

## 输入与方法

- 规范: `idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，BOUND，FULL，17 个资源，delivery `s2:C0TJVugR8Kpr8ZAERo543A`，payload sha256 已核对一致；`AGENTS.md`。
- 已读：计划 0.2 全文（diff 290 行）、上轮 spec-review.md、设计 0.5 的 D1–D5、安全与验证两节。
- 对照代码：`internal/personal/segment_handoff.go`（:55-95、:114-235、:355-366）、`handoff.go`（:61-137）、`handoff_test.go`（:19-90）、`handoff_budget.go`（:51-58、:405-433）、`context.go`（:97-140、:170-200）、`visible.go`（:40-67）、`taint.go`（全文）、`runner.go:215-222/:462-471`、`ledger.go`（:55-80、:110-135）、`ledger_test.go:440-470`、`fork.go:250-325`、`segment.go:18-25`、`segment_clear.go:95-112`、`compact_budget_test.go:110-160`；`store/types.go:221-232`、`store/toolbody.go`（:165-200、:515-545）、`store/fts.go:275-295`、`store/fts_test.go`（:482-495、:587-601）；`internal/wiring/subagent.go`（:60-75、:320-345）、`runtime.go:550-600`、`origin_guard.go`（:1-120）、`origin_guard_test.go:225-290`、`extra_tools_test.go:160-180`、`native_tool_args_test.go:40-60`；`pkg/agentcore/tool_validation.go:15-45`、`pkg/agentcore/tools/native/ledger.go`（:130-140、:225-230、:400-410）；`internal/config/deferred.go`；`internal/cli/root.go`（:40-46、:83-90）、`commands_test.go:24-32`。
- 方法：逐条推演 PSF1–PSF9 在 0.2 写法下能否关闭；按 0.2 新签名逐个检查能否实现；用 grep 核对 `-run` 名称和全部调用点；对 RV6/RV7/RV8/RV8b/RV11/RV12 推演“能否编译、断言是否失败”。实际只跑了一个现有用例：`TMPDIR=/tmp/sgotmp/rv-spec2 go test ./internal/personal -run TestHandoffPackageBudgetOverThreeSegments -v`（通过；4 个包分别为 4551/5733/6119/6452 字节），用来估算新节对现有比例断言的影响。

## 验收标准

### 第 1 轮发现的关闭状态

| 发现 | 状态 | 核对依据 |
|---|---|---|
| PSF1（CORE_BLOCKING） | 已关闭 | 选了 (a)。`handoff_test.go:76` 的推演：来源 `Run("source work")` 属于已完成回合，`recentRequests(src,"",3)` 选中它（:110），因此锚点 seq 在 `shown` 中，不单列；候选只收 `request/steer/memory/segment`，reply、plan 不进；新会话的 `start` 段被排除（D2），所以候选为空，不出节，断言不改即过。㉓ 改为 ≥4 条请求、ptye2e 改为 4 回合以后，`shown` 只含最新 3 条，锚点 q1 会单列，节非空，RV13 有效。规则唯一，现有用例与新用例不再冲突 |
| PSF2 | 已关闭（RV12 见 PSF10） | `recentRequestItems` 拆分可行：`request` 现在是函数内局部类型（:151），提到包级不会和其他标识符冲突（包内只有方法 `handoffReuse.request`，不冲突）。`seq` 已在结构里。budget 裁剪（:178-191）和 `PinFirstUser` 前插（:192-216）都作用在同一个 `typed` 切片上，原样移过去以后，返回的 seq 就是最终渲染的集合。`turnID` 已并入 `done`（:139-141），进行中回合的请求两边口径一致。`buildPackage`（:71）改为调用 `recentRequestItems`，同时得到文本和 `shown`；`handoff.go:110` 同理。取消回合的请求不在 `done` 中，不会进 `shown`，会出现在时间线节里，⑱ 的取消回合子用例成立 |
| PSF3 | 已关闭 | ⑤ 比较 `(At, Kind, Text)`。`fork.go:256` 复制回合时保留 `Status`，所以 compaction 的采纳结果与源会话一致 |
| PSF4 | 部分关闭 | RV8：`t1NamedTool` 写入了 `ToolCall.Name`（fts_test.go:484），与 `fts.go:287` 的 `$.ToolCall.Name` 一致。用 legacy 夹具加一行后，去掉排除会多命中 `s1/4`，断言会失败，有效。RV6：⑭ 在 personal 里走真实回合可以构造（模板见 `ledger_test.go:447-456`：`NewLedger` + `Config.Ledger` + 注册工具 + `mock.ToolCall`）。`taintMarker.taints` 按 `MetaOf(tool).External` 判定（taint.go:58），`runner.go:471` 默认装配了它，所以 RV6 下“未被 taint”会失败，有效。⑭ 的 origin guard 断言在 personal 里构造不出来，见 PSF11。RV7 改动点与 ⑬ 的构造方式没有对上，见 PSF12 |
| PSF5 | 已关闭 | `EntryFilter.NoHydrate` 存在（types.go:226-231）。tool stub 保留 `ToolResult.Name/IsError`（toolbody.go:189-194），assistant stub 保留完整 Content（:174-175），所以 memory 的判定和 reply 的文本不需要 hydrate；只有 memory 结果正文要 `HydrateEntries`（toolbody.go:523），按计划写法可以实现。`Ledger.Timeline` 直接调用 `BuildTimeline`，`maskedRangesOf` 与 `bindMasked` 注入的函数等价（runner.go:466 包的就是 `r.maskedRanges`）。两个调用点传 `TimelineOptions{}`，出错时 `slog.Warn` |
| PSF6 | 已关闭（另见 PSF14） | 6 个子项都已落实。新出现的 `-run TestCommands` 名称问题见 PSF14 |
| PSF7 | 已关闭 | 默认不延迟（deferred.go:9-14）。schema 不加 `maximum` 与 `session_search` 的做法一致（native/ledger.go:137、:228）；⑨ 的“150 截到 100”由 Execute 截断，用假 reader 记录 `q.Limit` 就能断言，写法成立。native 包的测试可以直接 import `pkg/agentcore` 调 `PrepareToolCalls`：`go list -deps ./pkg/agentcore` 不含 native，不会循环 |
| PSF8 | 已关闭 | `--json` 的 `text` 经 `redact.Clean`，两条假 key 断言，加上 RV14 |
| PSF9 | 已关闭（⑳ 的夹具见 PSF13） | plan、memory 无 title、reply 首段都有断言；未采纳的 compaction 与 `context.go:184` 的口径一致；clear 节点、本地时区与 `TimelineClock` 已写明；`timelineAnchor` 已删 |
| PS1–PS8（影响可执行性的部分） | 无问题 | PS3 删除重复的锚点函数，已核对；PS8 的 worktree 命令由主机执行，带 `worktree list` 核对，合并用绝对路径 `-F`，可执行；PS5 的 ledger 在第 2 轮后生成，不影响任务执行 |

### 0.2 新内容核对

- `timelineNode`/`shown` 签名：`type timelineNode struct{ Seq int64; native.TimelineEntry }` 可以编译。`handoffTimeline(nodes, shown map[int64]bool, turnID)` 是纯函数，8 个步骤只用节点自身的字段和 `isFillerRequest`，可以实现。通过。
- `renderPackage` 改签名：grep 结果只有生产代码 `segment_handoff.go:92`、`handoff.go:119` 两处调用，测试里没有直接调用。改成 5 个参数后，两处分别传入 `timeline` 和 `nil, ""` 加 `timeline`，可以编译。通过。
- fold：`foldPreviousPackage` 现在把 renderPackage 追加的节原样保留（handoff_budget.go:417-418）。新节如果不跳过就会回灌，所以 RV9 有效。节点已压成单行，节内不会出现 `## `，按节过滤 `splitHandoffSections` 的结果即可。通过。
- clear 节点与 ④⑳：clear 记录没有 TurnID（segment_clear.go:112 的注释），始终被采纳。它属于 segment 节点，不是 request，所以“clear 之后的第一条请求是第一个 request”（④）和“clear 之后的锚点”（⑳）都和“clear 记录本身出节点”一致。在交接包里，它作为 segment 候选出现，D2 的表允许这样做。通过（⑳ 的夹具见 PSF13）。
- 现有精确断言：`handoff_test.go:76` 已推演为通过（见上表）。`compact_budget_test.go:153-159` 的比例断言：实测包 3、包 4 为 6119、6452 字节。按 0.2 的规则，包 3 会多出约 2 个 segment 行（约 100 字节），包 4 会多出锚点和 3 个 segment 行（约 200 字节）；`6652 ≤ 6219×1.1 ≈ 6841`，上限 `cap+约 300+1024 ≈ 10 KB` 也满足。估算是会通过，但余量只有约 190 字节，列为剩余风险。其余 `Summary` 精确断言（fork_test.go:128/:371、segment_test.go:84/:107/:243/:308-312、handoff_test.go:134）比较的是原始 summary 或自身，不受影响。
- 设计 D4 的两处细化：
  - (1) 改为按 `recentRequests` 实际选中的 seq 排除：仍然按 seq 去重，不依赖改写后的文本，符合 D4 的意图（“最近的用户请求节已有”）。字面上偏离了“自己按 seq 计算”，但取消回合和 `PinFirstUser` 下两节的口径因此一致；`KeepUserWordsBudget` 下设计接受的“少量重叠”也会消失，比设计更严格。
  - (2) 锚点已在 `shown` 中时不单列：这时锚点就在“最近的用户请求”节里，模型照样能看到第一条请求，没有违背 D4“锚点保留”的目的。
  - 两处都在人工 Gate 1 列出，请用户认可，处理方式恰当。不构成发现。
- 其余 RV：RV8b 能编译，① 的夹具里有失败回合写的 threshold compaction，去掉采纳判断后 kind 序列会多一个 segment，断言会失败，有效。前提是夹具中“应出现”的那条 threshold 用 `TurnID==""` 或已完成回合，否则它本身会被排除，属于执行细节。RV11 有效，前提是取消回合的请求位于最新 3 条之内。RV12 见 PSF10。

### SR1301 安全核对（只看有变化的部分）

- 鉴权：不适用。没有新增入口；`inspect timeline` 读本机 store，与 `inspect trace` 相同。
- 注入防护：已核对。fts 排除仍用占位符参数（实施时 `IN (?, ?)` 要扩成 3 个）；交接包的节点单行化后不能伪造节标题；fold 按节标题常量过滤。
- 秘密不进输出：已核对。PSF8 已关闭，文本和 `--json` 都经过 `redact.Clean`，并由 RV14 兜底。交接包里的时间线节不脱敏，与现有“最近的用户请求”节一致，也符合设计安全第 3 条。
- 入参校验：已核对。`limit` 由 Execute 截断，`kinds` 用 enum 预校验，CLI 拒绝未知 kind。
- 资源归属：已核对。`Ledger.Timeline` 只读 ctx 中 `observeScopeFrom` 给出的会话，ctx 里没有会话时报错（同 ledger.go:126）。子 agent 不注册（RV7 的写法见 PSF12）。

## 发现

### PSF10 [LOW] RV12 的第一种写法不会失败：`shown` 里不可能有短请求，第 3、4 步交换顺序结果相同（CORE_CORRECTIVE，user_visible_effect: false）

- 证据: `recentRequests` 的两处循环都跳过 `isFillerRequest`（segment_handoff.go:167-169、:204-206），所以 `shown` 里不会有短请求。计划 T2 第 3 步“去掉短请求”和第 4 步“去掉 `shown` 中的请求”作用于不相交的集合，交换顺序不改变结果。RV12 写的“先去掉 `shown` 里的再剔除短请求”因此照样通过。这一项在第 1 轮是有效的，因为当时是自己数 3 个。
- 影响: 执行者做反向验证时会发现断言没有失败，按 fail-closed 条款停下。RV12 的第二种写法（锚点也走短请求规则）仍然有效。
- 建议: 把 RV12 的第一种写法换成“去掉第 3 步的短请求剔除”，⑱ 中放一条不在 `shown` 里的较早短请求（例如“继续”），断言它不出现。

### PSF11 [LOW] ⑭ 的“写操作不被外部来源守卫拒绝”在 personal 包里构造不出来，这条断言始终通过（CORE_CORRECTIVE，user_visible_effect: false；起因是第 1 轮 PSF4 的建议）

- 证据: 外部来源的记录器（`originObserver`，origin_guard.go:22-50）和守卫（`originGuard`，:54-111）都在 `internal/wiring`，由 runtime 装配。personal 的 `Runner` 只带 `taintMarker`（runner.go:471），不带守卫；personal 的测试默认也没有 `file_write`。
- 影响: 按计划写在 `internal/personal` 里，这半条断言在 RV6 下也会通过；执行者可能还会去 personal 里找守卫，白费时间。RV6 本身仍然有效，因为 taint 那半条会失败。真正防止“标了 External 就拦写操作”（suga-ihfl）的仍是 ⑩：记录器只在 `Meta.External` 或结果带 `external=true` 时记录（origin_guard.go:46-49）。
- 建议: ⑭ 只保留“会话未被 taint”这一条，删掉 file_write 那句。如果要覆盖守卫，就在 `internal/wiring/origin_guard_test.go` 里仿照 `TestExternalOriginGuardIgnoresOwnHistory`（:240-288），通过 `ExtraTools` 注入 `native.NewSessionTimelineTool(<假 reader>)`，注意不要和 runtime 自己注册的同名工具冲突（可以换个名字，或者只断言 Meta）。也可以写明守卫由 ⑩ 间接覆盖。

### PSF12 [LOW] RV7 的改动点要与 ⑬ 的构造方式对上，否则 RV7 仍然无效（CORE_CORRECTIVE，user_visible_effect: false；PSF4 第 1 项只关闭了一半）

- 证据: 生产代码里 `extraTools` 始终为空（subagent.go:67-70 的注释；全仓没有生产赋值），`subAgents` 在 runtime.go:559 构造，比 ledger（:584）更早。现有的子 agent 注册表测试直接构造 `(&subAgents{workspace: ...}).toolRegistry(kind)`（extra_tools_test.go:168、tools_disabled_test.go:94）。计划写的是“在子 agent 的 `toolRegistry` 里经 `extraTools` 注入”。如果执行者把它理解为在 runtime.go:559 给 `extraTools` 赋值，按这种写法构造的 ⑬ 看不到这个改动，断言照样通过。
- 影响: 反向验证可能“断言没有失败”，执行者停下，或者把一条无效的 RV 写进提交说明。
- 建议: 写死两点。RV7 的临时改动放在 `toolRegistry` 函数体内，在 `applyDisabledTools` 之前加一行 `registry.Register(native.NewSessionTimelineTool(personal.NewLedger("")))`。⑬ 的“子 agent 不含”按 `extra_tools_test.go:166-178` 的写法，对 `AgentExplore`、`AgentResearch` 各调用一次 `toolRegistry`。

### PSF13 [LOW] ⑳ 的夹具没写请求数，锚点可能落在 `shown` 中而无法观察（CORE_CORRECTIVE，user_visible_effect: false；PSF1 同类，上轮未穷尽）

- 证据: 按 0.2 的规则，锚点只在不属于 `shown` 时才单列。`shown` 是全会话最新的 3 条请求，不受 clear 边界限制（segment_handoff.go:146-154 不看 clear）。⑳ 要断言“两次换段后锚点仍是第一条请求”和“clear 之后的锚点是 clear 之后的第一条请求”，但计划只对 ㉒㉓ 和 ptye2e 写了“≥4 条非短请求”。
- 影响: 如果夹具只有 2–3 条请求，或者 clear 之后只有 1–3 条，锚点就在 `shown` 中，不会单列。这时“新包的锚点是第一条请求”这条断言要么写不出来，要么只能改成断言它不出现，结果取决于执行者怎么理解。
- 建议: ⑳ 写明两点：两次换段的夹具至少有 4 条非短请求；clear 子场景在 clear 之后至少有 4 条非短请求，并且断言锚点行是 clear 之后的第一条请求，而不是 clear 之前的请求。

### PSF14 [LOW] T3 的 `-run 'TestCommands'` 匹配不到任何用例，改了帮助文本之后，focused 命令不会检查现有的帮助断言（CORE_CORRECTIVE，user_visible_effect: false；PSF6 同类）

- 证据: `internal/cli/commands_test.go` 里没有名字含 `TestCommands` 的函数。帮助文本的断言在 `TestCLIRegistersPersonalCommands`（:24-32），:32 要求输出包含子串 `"trace / stats / export / manifest"`。T3 要修改 root.go:85 的这段描述。
- 影响: 如果把 timeline 插在中间，:32 会失败，但要到 T4 全量测试才会发现，属于可以预见的返工。
- 建议: T3 的 `-run` 改为 `'TestInspectTimeline|TestCLIRegistersPersonalCommands'`；帮助文本写成在末尾追加 `/ timeline`，或者同步改 :32 的期望值。

## 覆盖缺口与限制

- 除 `TestHandoffPackageBudgetOverThreeSegments` 外，没有运行测试或反向验证。RV 的有效性和新节的字节增量都来自代码阅读与估算。
- 没有逐个读所有 `segment_handoff*_test.go`、`segment_test.go` 中与包内容相关的用例。只 grep 了 `Summary`/`HasSuffix` 类的精确断言，并核对了命中的几处。
- 观察（不构成发现）：回合中途换段写的 compaction 带进行中的 TurnID，按 `context.go:184` 的口径，在该回合完成前不会出 segment 节点。所以同一回合内，换段之后再调用 `session_timeline` 看不到这次换段。这与 ⑥⑦ 和计划选定的口径一致。
- 没有读同目录的 `standards-review.md`。

## 结论

PASS。PSF1（唯一的 `CORE_BLOCKING`）已关闭，其规则在代码层面可执行，`handoff_test.go:76` 不改即过。PSF2、PSF3、PSF5–PSF9 已关闭，PSF4 部分关闭（剩余部分见 PSF11、PSF12）。新发现 PSF10–PSF14 都是 LOW / `CORE_CORRECTIVE`，`user_visible_effect` 均为 false，不触发纠正确认轮。建议在计划批准前顺手改正，否则会在反向验证或 focused 测试阶段造成停顿。

## 剩余风险与后续

- PSF10–PSF14 只涉及 T1 的 ⑭/RV7、T2 的 ⑳/RV12、T3 的 `-run` 这几行，修正时不需要动任务结构。
- `TestHandoffPackageBudgetOverThreeSegments` 的 10% 比例断言估算余量约 190 字节；T2 实施后如果失败，按实施发现处理，不要放宽这条断言。
- D4 的两处细化需要用户在 Gate 1 认可（计划已列出）。

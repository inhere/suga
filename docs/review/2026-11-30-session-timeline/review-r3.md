PASS

# 会话时间线设计 第 3 轮复核（spec + standards 合并）

被评：`docs/design/2026-11-30-session-timeline-design.md`（Draft 0.4）。对照代码逐条核实，未改设计稿。
结论：无 CORE_BLOCKING；第 2 轮 CORE（KS11/KF11）已关闭；KS11–KS20、KF11–KF17 及部分关闭项均关闭。新发现 1 条 IMPORTANT（R3-1）、1 条 NIT（R3-2）。

## 一、关闭情况

| 编号 | 结论 | 证据 |
|---|---|---|
| KS11 / KF11（CORE） | 关闭 | F6、D3 Meta、安全第 2 条均改为 `{CategorySearch, ReadOnly}` 非 External，与 `native/ledger.go:116-124`（SessionSearch）、`:370-377`（Recall）一致；`:90-92` 类型注释确为过时（仍写 External），设计已列入顺手更正；验证补“调用后不被 taint”断言 |
| KS12 / KF13 | 关闭 | 去重改按 seq 自算，不依赖 `recentRequests` 返回；两个调用点行号属实：`segment_handoff.go:92`、`handoff.go:119`（`len(view.items) > 0` 内）；`renderPackage` 在 `segment_handoff.go:355`、纯函数；`foldPreviousPackage` 在 `handoff_budget.go:420`，注释 `:418` 确说追加节原样保留，新增标题常量并跳过可行 |
| KS13 / KF12 | 关闭（有尾巴，见 R3-1） | `LedgerQuery` 无 SessionID，宿主用 `observeScopeFrom(ctx).sessionID`（`personal/ledger.go:126`，函数在 `observe.go:70`）；节点类型只留 native 一份 |
| KS14 / KS17 / KS19 / KS20 | 关闭 | F7 改 scope，`memory.go:243`（title）、`:387-388`（`renderMemoryChange`）、`:401`（`ParseMemoryResult`，校验 scope 为 project/user，动作集 add/replace/remove，get/search 解析不出）属实；`--from` 行号正确；验证补全 |
| KS15 | 关闭 | `handoffSectionName`（`handoff_budget.go:292`）对 TrimSpace 后判 `## `，设计的单行化 + 行首 `#` 转义足以避免伪标题；验证含 `## ` 行用例 |
| KS16 | 关闭 | `segmentReasonClear` 在 `segment_clear.go:22`；旧 entries 留在账本（`:16-20` 注释），取“最近一次 clear 记录之后的 entries”可行，`fork.go:314` 也按该 reason 处理 |
| KS18 | 关闭 | D4 明确不收 plan、本回合 steer、最新 3 个人工请求；`recentRequestCount = 3`（`segment_handoff.go:25`），预算模式重叠已声明接受 |
| KS5 / KF17 | 关闭 | `latestPlanModel`（`nudge.go:226`）、`planSymbol`（`trace.go:46`）存在；不再引用 session card |
| KS6 / KF14 | 关闭（注册细节见 R3-1） | deferred 已定：`deferred_native.go:19/35/50` 与 `session_search` 同族；FTS 排除在 `store/fts.go:287`；联动清单点名的 `capabilities.go:158`、`runtime.go:585`、`palette.go:54`、`toolline.go:143`、`tool_summary_test.go`、`origin_guard_test.go`、`subagent.go:78` 均存在 |
| KF1 | 关闭 | 接口声明在 native、personal 实现 + `var _`、wiring 注入、不改 layering 表；验证列 `layering_test` |
| KF2 | 关闭 | 清单齐全（有两处名称小误，见 R3-2） |
| KF5 | 关闭 | 本地编号 L1–L5 注明出处，待确认事项、总体方案与回滚、修订记录行序均已补 |
| KF6 | 关闭 | 安全第 2 条与 F6 一致；`redact.Clean` 在宿主侧，反向验证已列 |
| KF15 / KF16 | 关闭 | 编号改本地并说明；验证补 layering、ptye2e 反向、`redact.Clean`、fork 构造方式 |

F6、F7、D1 clear 边界、D3 的 `observeScopeFrom`/`deferred_native`/`fts.go:287`、D4 两调用点与 fold 跳过节、D2 的 `ParseMemoryResult` 与动作集合、`latestPlanModel`/`planSymbol` 均核实存在、行号准确，唯独 `manifest.go:624` 的语义有误（R3-1）。

## 二、新发现

### R3-1 IMPORTANT：manifest 并非“未绑定 ledger 时不注册”，且 reader 的绑定方式没写清
- 证据：`internal/wiring/manifest.go:624-625` 无条件执行 `ledger := personal.NewLedger(st.sessionsDir)`（未 bind 的实例）后 `reg.Register(native.NewSessionSearchTool(ledger))`，`recall` 同理；manifest 里 session_search 是**注册**的（用于展示 schema）。`runtime.go:584-585` 同样 `NewLedger(sessionsDir)`，注释说明“ledger 在 `personal.New` 里绑定到 runner 的 store”（`Ledger.bind` / `bindMasked`，`personal/ledger.go:76/84`）。设计 D3 写“manifest 未绑定 ledger 时不注册（同 `session_search`，`manifest.go:624`）”，与代码相反，也与同段联动清单里的 `manifest.go:625` 自相矛盾。
- 影响：按字面实现会在 manifest 里漏注册 `session_timeline`，导致 manifest 的工具清单与 schema 预算（`tool_schema_budget_test.go:35` 按工具名列预算）、`approval_table_test.go:90` 的 wired 表与运行时不一致；另一种读法（在 `NewLedger` 之外另造一个独立 reader）会拿不到 store / masked 绑定，`BuildTimeline` 需要 `repo` 与 `maskedRangesOf`。
- 建议：D3 改为“manifest 与 runtime 都注册（同 `session_search`），reader 由 `*personal.Ledger` 直接实现 `Timeline`，复用 `NewLedger` 与 `personal.New` 里的 bind；未绑定（manifest 的展示实例）调用时返回明确错误，只用于 schema 展示”；删除“未绑定时不注册”一句；联动清单里把“`policy_table_test`”改成实际存在的 `approval_table_test.go`（见 R3-2），并补 `tool_schema_budget_test.go` 的预算行。

### R3-2 NIT：联动清单两处名称
- `policy_table_test` 在仓库中不存在，审批表测试是 `internal/wiring/approval_table_test.go`；`tool_schema_budget` 实为 `tool_schema_budget_test.go` 里的预算 map，需新增 `session_timeline` 一行。实施计划按设计里的名字去找会找不到。
- D4 “不收最新 3 个人工请求节点”与“不收短请求”的先后顺序未写：应先剔除短请求再取最新 3（与 `recentRequests` 跳过 filler 一致）；锚点是否可为短请求（如“你好”）也未写，建议锚点取第一条非短请求。均不影响设计成立，计划里写明即可。

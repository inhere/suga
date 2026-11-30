<!-- template_id: plan; template_version: 1.3.1 -->
# 会话时间线（session timeline）实施计划

> 状态：Draft 0.4 / 已批准实施（2026-11-30），0.4 为实施发现的监督决定；第 2 轮两轴 PASS，其后按 PSF10–PSF14、PS9–PS11 做未复核修订；issue `suga-g6t1`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿：按已批准设计 0.5 拆为 T1–T4 |
| 0.2 | 2026-11-30 | Claude | 第 1 轮后修订（standards PASS、spec FAIL，1 条 CORE_BLOCKING）：锚点与“最近请求”重复时不单列；去重改用 `recentRequests` 实际选中的 seq；取数用 `NoHydrate`；反向验证 RV6–RV8 改为能失败的写法；补全文件清单；deferred 与 schema 细节定死；`--json` 脱敏；删除 `timelineAnchor` |
| 0.3 | 2026-11-30 | Claude | 第 2 轮（两轴 PASS）后的未复核修订：PS9–PS11（时间格式使用方、复用 `truncateRunes`、预算偏离披露）；RV12 改为去掉短请求剔除；⑭ 只断言不 taint，守卫由 ⑩ 间接覆盖；RV7 改点写死在 `toolRegistry` 函数体内；⑳ 夹具请求数写明；T3 `-run` 更正 |
| 0.4 | 2026-11-30 | Claude | 实施发现（T2，监督决定，未复核）：既有 compact/segment 用例断言整包不含较早请求，改为只检查去掉时间线节后的包；上下文窗口 < 32k token 时不出时间线节；失败/取消回合的请求按 D1 可见规则照收 |

第 1 轮处理（报告 `docs/review/2026-11-30-session-timeline-plan/`，提交 `a5861879`）：

| 发现 | 处理 |
|---|---|
| PSF1（CORE_BLOCKING） | 选 (a)：锚点的 seq 已在“最近的用户请求”选中的集合里时不单列，候选为空则不出节；`handoff_test.go:76` 不改即过；㉓ 来源夹具改为 ≥4 条非短请求；ptye2e 改为 4 回合 |
| PSF2 | `recentRequests` 拆出内部 `recentRequestItems`（返回 seq+text），时间线节按它选中的 seq 排除（含 `PinFirstUser` 的首条），不再自己数 3 个；⑱ 加取消回合子用例 |
| PSF3 | ⑤ 比较 `(At, Kind, Text)`；源会话只取到 fork 目标回合为止 |
| PSF4 | RV7 改为经 `extraTools` 注入；⑭ 移到 `internal/personal`，走真实回合；⑮ 用 legacy 账本夹具，加在 `TestFTSSearchExcludesRetrievalToolTranscripts` |
| PSF5 | `ListEntries` 限定类型并 `NoHydrate`，只 hydrate memory 结果；`Ledger.Timeline` 直接调 `BuildTimeline`；两个调用点传 `TimelineOptions{}`，出错 `slog.Warn` |
| PSF6、PS2 | 文件清单补全：两个审批表测试、`fts_test.go`、chatui 两个测试、`root.go:44/85`、`commands_test.go`；预算总额按实测调高；Makefile 不改；T2 `-run` 加 `TestHandoffReuse` |
| PSF7、PS4 | 定死：默认配置不延迟，ptye2e 直接调用；deferred 用例设 `tools.deferred_native: auto`；schema 不加 `maximum`，Execute 截断；enum 用 `PrepareToolCalls` 验证 |
| PSF8 | `--json` 的 `text` 也经 `redact.Clean`，文本与 JSON 各一条假 key 断言 |
| PSF9 | ① 补 plan、memory 无 title、reply 首段的断言；未采纳的 compaction 不出节点；clear 记录本身出一个 `换段（clear）` 节点；时间按本地时区格式化，测试用同一格式函数算期望；⑳ 补 clear 之后的锚点 |
| PS1 | sentinel 行改为 `none`，validator 重跑 |
| PS3 | 删除 `timelineAnchor`，锚点只在 `handoffTimeline` 里从节点取 |
| PS5 | 按 Full 走：计划评审建 `review-ledger.json`（第 2 轮后生成），Gate 1 补设计未复核修订摘要与仪式成本 |
| PS6 | ① 加 memory 写被治理拒绝的子场景 |
| PS7 | 授权句改为“执行请求（Gate 2）将覆盖” |
| PS8 | worktree 用直接的 `git worktree add`，带完整输出与 `worktree list` 核对；合并命令不写邮箱与盘符路径，沿用主机 git 配置 |

第 2 轮处理（两轴 PASS，未复核）：

| 发现 | 处理 |
|---|---|
| PSF10 | RV12 改为去掉短请求剔除，⑱ 放一条不在 `shown` 里的较早短请求 |
| PSF11 | ⑭ 只断言不 taint；守卫由 ⑩ 间接覆盖 |
| PSF12 | RV7 改点写在 `toolRegistry` 函数体内；⑬ 对 explore/research 各调一次 |
| PSF13 | ⑳ 夹具写明 ≥4 条非短请求（clear 之后也是） |
| PSF14 | T3 `-run` 改为 `TestCLIRegistersPersonalCommands`，帮助文本末尾追加 |
| PS9（standards 第 2 轮） | `TimelineClock` 写明使用方（工具与 `handoffTimeline`），CLI 用自己的带日期格式 |
| PS10 | `timelineLine` 复用 `truncateRunes`，② 改为总长 400 |
| PS11 | review budget 写明两轮两轴实跑与 ledger 一次生成，作为偏离披露 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

**思考与范围声明**
- 思考模式：`RIGOROUS`。
- 核心目标：落实设计 0.5。一个派生函数 `BuildTimeline` 只读可见 entries，供三处使用：只读 deferred 工具 `session_timeline`、交接包的“## 时间线（精简）”一节、`suga inspect timeline`。
- scope freeze：设计 0.5 的 D1–D5 与“验证”；不含 D6/D7（不加 `:goal`、不做周期性提醒），也不含设计非目标（新存储、`--web`、sugasdk、子 agent 时间线、翻页）。
- 扩围策略：`DEFER_OR_REQUEST`。review budget：Full 档两轴计划评审，封顶两轮；实际两轮两轴都跑了（第 1 轮 spec BLOCKED，第 2 轮两轴 PASS；standards 第 2 轮是为满足 ledger 每轮两轴覆盖而补跑，原计划只复核 spec 轴，属披露的偏离）。停止条件：无开放 `CORE_BLOCKING`。报告固定为 `docs/review/2026-11-30-session-timeline-plan/standards-review.md`、`spec-review.md`（第 2 轮覆盖）；`review-ledger.json` 在第 2 轮后一次生成（各轮提交冻结在生成脚本里），不是逐轮写入，同为披露的偏离。
- 暴露度：Full（同设计）。

## 目标与完成定义

1. `BuildTimeline` 按 D1/D2 输出节点。rewind 屏蔽、`clear` 边界、注入与失败写的排除、单行化、按 rune 截断都有单测。
2. `session_timeline` 在主会话（所有模式）与 manifest 中注册，属性为 deferred、ReadOnly、非 External；子 agent 不注册；`tools.disabled` 生效；联动测试全部更新。
3. 换段与 `--from` 交接包都带时间线节，满足预算、锚点和按 seq 去重；`foldPreviousPackage` 剥掉该节；`handoff_reuse` 仍为 prefix。
4. `suga inspect timeline` 支持文本、`--json`、`--limit`、`--kinds` 和错误路径。
5. ptye2e 新场景加入 `make smoke-go`，Linux 与 Windows 都通过。设计列出的反向验证逐项可编译且对应断言失败。另用一个真实 provider 跑一轮工具调用。

## 范围、排除项与授权

- 范围：
  - `pkg/agentcore/tools/native/timeline.go`（新）及其测试，`native/ledger.go:90-92` 的注释更正。
  - `pkg/agentcore/tools/deferred_native.go`。
  - `internal/personal/timeline.go`（新）、`ledger_timeline.go`（新）、`segment_timeline.go`（新）及其测试；`segment_handoff.go`、`handoff.go`、`handoff_budget.go` 中的调用点与 fold 跳过。
  - `internal/personal/store/fts.go:287`。
  - `internal/wiring/runtime.go`、`manifest.go`、`capabilities.go`，以及设计 D3 联动清单里的测试。
  - 审批由 Meta 推导，没有生产侧的表；只在 `internal/wiring/approval_table_test.go` 与 `internal/acpserver/policy_table_test.go` 各加一行，`tool_schema_budget_test.go` 加一行并调高总额。
  - `pkg/chatui/toolline.go`、`palette.go` 及 `toolline_test.go`、`palette_test.go`。
  - `internal/cli/timeline.go`（新）、`timeline_test.go`、`root.go`（`:44` 示例行、`:85` inspect 描述、`inspect.Add`）、`commands_test.go`；i18n 只在新增错误文案时改 `internal/i18n/catalog/{en,zh}/*.ini`。
  - `test/ptye2e` 新场景（Makefile 按目录跑 `./test/ptye2e/`，不改）。
  - README、README.zh-CN、CHANGELOG「未发布」。
- 排除：D6/D7；设计非目标；改存储 schema、entry 类型、`pkg/agentcore` 已有公开接口、审批语义；发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求（Gate 2）将覆盖以下动作：主机建 worktree `.worktrees/g6t1`（分支 `feat/session-timeline`）、在其上本地提交、rebase、合并到本地 main。不含 push、tag、发版、安装。
- `host_or_non_offline_action=REQUIRED`，下列动作均不推送、不发布：
  - 主机建 worktree 与合并（gofer exec job）。
  - 子 agent 和 suga job 调用模型 provider（联网，产生费用）。
  - 主机 Windows 测试与 smoke。
  - T4 用真实 provider 跑一轮对话。

## 输入与批准证据

- 设计：`docs/design/2026-11-30-session-timeline-design.md` Draft 0.5（提交 `375d1fd0`）。
- 批准原话（2026-11-30）：“批准，进入计划阶段”。Q1、Q2 选 A（D6、D7）。
- 设计评审：`docs/review/2026-11-30-session-timeline/`。前两轮两轴评审 + 第 3 轮（用户同意）PASS；R3-1、R3-2 已在 0.5 处理，属未复核修订。设计阶段没有生成 review-ledger.json，此处如实记录。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 可见 entries 与 rewind 屏蔽 | `maskedRangesOf`、`dropMasked`（`visible.go:47/57`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-02 | 人工请求与短请求判定 | `userRequestMessage`（`segment_handoff.go:114`）、`isFillerRequest`（`:239`）、`metaInjected`、`metaSteer`（`steer.go:50`） | 是 | — | DIRECT_REUSE | none | 共用同一判定函数，不复制。设计说的“抽出短请求判定”现状已是独立函数，无需改动 |
| CAP-08 | 按 rune 截断 | `truncateRunes`（`transcript.go:168`） | 是 | — | DIRECT_REUSE | none | 截断口径与 trace 一致 |
| CAP-07 | “最近的用户请求”实际选中了哪些 entry | `recentRequests`（`segment_handoff.go:130`） | 部分 | 拆出内部 `recentRequestItems` 返回 seq+text，`recentRequests` 包一层 | OWNER_EXTENSION | 现有函数只返回文本，拿不到 seq | 同一选择逻辑只有一份 |
| CAP-03 | plan 摘要 | `latestPlanModel`（`nudge.go:226`）、`planSymbol`（`trace.go:46`） | 是 | 计数自写 | OWNER_EXTENSION | none | 无 |
| CAP-04 | memory 结果解析 | `native.ParseMemoryResult`（`memory.go:401`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-05 | 工具宿主与会话范围 | `*personal.Ledger` 的 `bind`、`bindMasked`，ctx 中的 `observeScopeFrom`（`ledger.go:126`） | 是 | Ledger 加 `Timeline` 方法 | OWNER_EXTENSION | none | 与 `session_search` 同一宿主，生命周期一致 |
| CAP-06 | CLI 结构 | `internal/cli/trace.go`、`root.go:87` 的 `inspect.Add` | 是 | 新文件同构 | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

说明：只在既有包里新增文件，不新增包或模块。

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

characterization：只新增行为，不声称等价，不做基线回放。交接包的现有内容由现有用例不改即过来保证（`segment_handoff*_test.go`、`handoff*_test.go`）。新增节只追加在“当前计划（原文）”之后。

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：
  - Git root `inhere-tools/suga`，branch `main`，HEAD `ecff877a`，`git status --short` 为空。
  - expected symbols：`maskedRangesOf`、`dropMasked`、`userRequestMessage`、`isFillerRequest`、`isInjectedItem`、`recentRequests`、`renderPackage`、`foldPreviousPackage`、`latestPlanModel`、`planSymbol`、`segmentReasonClear`、`NewLedger`、`Ledger.bind`、`Ledger.Search`、`LedgerSearcher`、`NewSessionSearchTool`、`ParseMemoryResult`。
  - 实施开始时重新记录 HEAD 与 status。
- 进度跟踪：先 `gofer plan create --title "suga 会话时间线实施" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-11-30-session-timeline-plan.md"`，再用 `add-todo … --cwd inhere-tools/suga --after prev` 建 T1–T4。
- worktree：在主机用 gofer exec job 直接执行 `git -C inhere-tools/suga worktree add .worktrees/g6t1 -b feat/session-timeline main`，保留完整输出，再用 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。
- 执行环境：T1–T3 由 sonnet 子 agent 在容器内的 `.worktrees/g6t1` 中依次完成。
  - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/g6t1 GIT_WORK_TREE=.`，不 export，也不和测试放在同一条命令里。
  - 测试带 `-race`，`TMPDIR=/tmp/sgotmp/g6t1`（路径不能含 gofer）。
- 任务书约束（每个任务都写明）：
  - 只改本任务的文件；不删注释，不重排无关代码。
  - 不用 web_fetch。go.mod/go.sum 允许改，但预期不改。
  - 遵守 L1–L5，`pkg/agentcore` 不依赖 `internal/*`，单文件不超过 1000 行。
  - 只暂存本任务的文件，提交前核对 `git diff --cached --name-only`。
  - 禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 首个提交不晚于开始后 20 分钟。
  - 用 `--sync`，不起空等的后台任务。
  - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里。
- 反向验证写法：临时改动必须能编译；输出要含对应断言的失败，且不含 `[build failed]`；恢复后把结果写进提交说明。
- fail-closed：`go build ./...`、focused 测试或反向验证不符合预期时立即停止，按实施发现的四类记录；遇到他人改动也停止。不新增第三方依赖。

实施发现（T2，2026-11-30，监督决定）：

| 现象 | 决定 |
|---|---|
| `compact_knobs_test.go`（`TestCompactPinFirstUser`、`TestCompactKeepUserWordsBudget`）断言整包 `NotContains` 较早请求；时间线节按 D4 本就会列出锚点与较早请求 | 断言意图是“最近的用户请求”节的选取，改为对去掉时间线节后的包断言（加测试辅助 `withoutTimelineSection`）；这些测试文件加入 T2 文件清单 |
| `segment_test.go:178`（`TestCompactedTurnCancelledIsNotAdopted`、`TestSegmentRecordAdoptedWithTurn`）断言新包不含失败回合的请求，用来证明用的是本回合的记录 | 失败/取消回合的条目按 D1 仍可见并被重放（suga-y0sk），时间线照收；断言改为对去掉时间线节后的包，原意（不是失败回合的记录）不变 |
| `compact_test.go:713` 窗口 3000 时时间线节（≤1600 rune）挤占余量 | `context_window` < 32k token 时不出时间线节（真实模型窗口均 ≥32k；小窗口留给对话本身）；新增用例覆盖阈值两侧，加 RV15（去掉窗口判断，该用例失败） |

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心） | 派生函数、native 接口与工具、Ledger 实现、注册与联动 |
| W2 | T2 | 交接包时间线节、fold 剥离、两个调用点 |
| W2 | T3 | `inspect timeline`、ptye2e 场景、文档（依赖 T1；T2 完成后再写 ptye2e 中的换段断言） |
| W3 | T4 | rebase、全量、主机 Windows、真实 provider、合并（我执行） |

T2 与 T3 由同一个子 agent 依次做（先 T2 后 T3），避免并行改同一棵 worktree。

## 任务

### T1 派生函数、工具与注册（D1–D3）【核心】

- 文件：
  - `pkg/agentcore/tools/native/timeline.go`（新）及 `timeline_test.go`；`native/ledger.go` 只改 `:90-92` 的注释。
  - `pkg/agentcore/tools/deferred_native.go`。
  - `internal/personal/timeline.go`（新）、`timeline_test.go`、`ledger_timeline.go`（新）、`ledger_timeline_test.go`。
  - `internal/personal/store/fts.go`、`fts_test.go`。
  - `internal/wiring/runtime.go`、`manifest.go`、`capabilities.go`。
  - 审批由 Meta 推导：只在 `internal/wiring/approval_table_test.go`、`internal/acpserver/policy_table_test.go` 各加一行 `session_timeline`，与 `session_search` 同类。
  - `internal/wiring/tool_schema_budget_test.go`：加一行，并调高 `toolSchemaBudgetTotal`。
  - `pkg/chatui/toolline.go`、`palette.go`、`toolline_test.go`、`palette_test.go`。
  - 联动测试：`internal/chat/tool_summary_test.go`、`colors_test.go`；`internal/wiring/native_tools_test.go`、`extra_tools_test.go`、`subagent_test.go`。
- 动作（签名为合同）：
  - native：
    - `type TimelineEntry struct{ At time.Time; Turn, Kind, Text, Ref string }`
    - `type TimelineQuery struct{ Limit int; Kinds []string }`
    - `type TimelineReader interface{ Timeline(ctx context.Context, q TimelineQuery) ([]TimelineEntry, error) }`，注释与 LedgerSearcher 一样写明“声明在消费方”。
    - kind 常量 `TimelineRequest|Steer|Reply|Plan|Memory|Segment`，以及有序列表 `TimelineKinds()`。
    - `NewSessionTimelineTool(r TimelineReader) *SessionTimelineTool`，Name 为 `session_timeline`。
    - Schema：`limit` 为 integer，不加 `maximum`（与 `session_search` 一样，只在描述里写默认 30、最多 100），超过 100 由 Execute 截断；`kinds` 为 string 数组，items 是 enum（`[]any`）。
    - Meta：`Category: CategorySearch, ReadOnly: true`，不设 External。
    - 输出每个节点一行：`<ref>  <HH:MM>  <kind>  <text>`，`plan` 节点的 ref 显示 `-`；结果为空时输出一行说明；整个输出经 `redact.Clean`。
    - 时间统一用导出函数 `TimelineClock(t time.Time) string`（`t.Local().Format("15:04")`）格式化；使用方为本工具、T2 的 `handoffTimeline`，测试用同一个函数计算期望值。T3 的 CLI 要带日期，用自己的 `2006-01-02 15:04` 格式。
    - 描述写明设计 D3 的用途句。
  - personal：
    - `BuildTimeline(ctx, repo *store.Store, sessionID string, opts TimelineOptions) ([]native.TimelineEntry, error)`，`TimelineOptions{Limit int; Kinds []string}`。
    - 内部 `timelineNodes(...) ([]timelineNode, error)`，`type timelineNode struct{ Seq int64; native.TimelineEntry }`，供 T2 按 seq 去重；`BuildTimeline` 只是包装它。
    - 取数：`ListEntries` 用 `Types: [user, assistant, tool, plan, compaction]`、`NoHydrate: true`；只对 `ToolResult.Name=="memory"` 且非错误的条目调 `HydrateEntries`，因为 stub 只有预览。
    - 处理顺序：`maskedRangesOf`/`dropMasked` → 从最后一个 `Reason==segmentReasonClear` 的 `EntryCompaction` 开始截取（clear 记录本身出一个 `换段（clear）` 节点）→ 按 seq 单路扫描，按 D2 表生成节点。
    - compaction 的采纳口径与 `loadHistory`（`context.go:184`）相同：`TurnID==""` 或该回合已完成才出 `segment` 节点。
    - `request`：用 `userRequestMessage` 判定，再排除 `metaInjected` 与 `metaSteer`；`steer` 按 `metaSteer` 判定。
    - `reply`：每个 TurnID 取最后一条带文本的 assistant entry，取首段（第一个空行之前），按 rune 截到 300，节点位置放在该 entry 的 seq。
    - 文本统一经 `timelineLine`：换行替换为空格，行首 `#` 转义为 `\#`，再复用同包的 `truncateRunes`（`transcript.go:168`，总长等于 limit，含 `…`），不另写截断。
    - `Limit>0` 时取最新 N 个，输出顺序为旧→新。
  - Ledger：
    - `func (l *Ledger) Timeline(ctx, q native.TimelineQuery) ([]native.TimelineEntry, error)`，直接调用 `BuildTimeline(ctx, repo, current, …)`，并加 `var _ native.TimelineReader = (*Ledger)(nil)`。
    - 未绑定 repo 时返回 `errors.New("session_timeline: no session store bound")`；ctx 里没有当前会话时同样返回明确错误。
  - 注册与联动：
    - `runtime.go:585` 和 `manifest.go:625` 在 `session_search` 旁边用同一个 ledger 注册。
    - `capabilities.go:158` 加名字。
    - `deferred_native.go` 三处都加：名单、用途（“读本会话时间线：用户请求、交付、计划与记忆变化，自查是否偏离”）、`knownNativeToolNames`。
    - `fts.go:287` 的排除列表加 `"session_timeline"`。
    - palette 归入 `FamilyMeta`（同 `session_search`）。toolline 加 `summaryTimeline`：有 `kinds` 时显示 kinds 列表，否则为空，不复用 `summaryLedger`，因为参数不同。
    - 子 agent 白名单（`subagent.go:78`）不加。
- 验证：
  - worktree 根先跑 `go build ./...`，再跑 `go test ./pkg/agentcore -run TestLayering -count=1`（不改表）。
  - `go test -race ./internal/personal -run 'TestBuildTimeline|TestLedgerTimeline|TestTimelineOrigin' -count=1`。`TestBuildTimeline` 的子用例：
    - ① 混合会话。素材：人工请求、`suga.injected`、steer、任务通知、plan（5 步 2 完成 1 进行中）、memory add 成功（带 title）、memory replace 无 title、memory 失败（IsError）、memory 写被治理拒绝、memory get、compact（start / threshold / 无 reason / 失败回合写的 threshold）、含换行与 `## ` 行的请求、首段后还有内容的 reply。断言：
      - kind 序列正确。
      - plan 文本为 `5 步（2 完成）▶ <进行中原文>`，ref 为 `-`。
      - 无 title 的 memory 显示 id。
      - segment 文本为 `换段（threshold）` 或 `换段`；没有 start 段，也没有失败回合的段。
      - 注入、失败写、被拒写、get 都不出节点。
      - 文本已单行化，行首 `#` 转义为 `\#`，reply 只取首段。
    - ② 截断：request 401 rune 截成总长 400（399 + `…`）；reply 截到 300；memory 截到 120；中文按 rune 计。
    - ③ rewind 之后，被屏蔽回合的 request 与 reply 消失。
    - ④ clear 之前的节点不出现；clear 记录本身出 `换段（clear）`；clear 之后的第一条请求是第一个 request。
    - ⑤ 用 `Runner.Fork` 在第 2 回合 fork：节点比较 `(At, Kind, Text)`，与源会话取到 fork 目标回合为止的节点一致（fork 会换 TurnID、重编 seq）。
    - ⑥ 进行中的回合只出 request。
    - ⑦ 回合中途换段：`segment` 节点位于该回合的 request 与 reply 之间。
    - ⑧ `Limit`/`Kinds`：取最新 N 个，顺序为旧→新。
  - `TestLedgerTimeline`：未绑定时报错；ctx 里没有当前会话时报错；只读 ctx 中的会话，另一个会话的节点不出现。
  - `TestTimelineOrigin` ⑭：用真实回合（`Runner.Run` 加假 provider），模型调 `session_timeline`，结果里含第 1 回合原文。断言会话没有被 taint（`taintMarker` 为空）。外部来源守卫只在 wiring 包，由 ⑩ 的“非 External”间接覆盖。
  - `go test -race ./pkg/agentcore/tools/native -run TestSessionTimelineTool -count=1`：
    - ⑨ 默认 limit 为 30；传 150 截到 100；非法 kind 经 `agentcore.PrepareToolCalls` 返回 `ArgumentsError`（参照 `internal/wiring/native_tool_args_test.go:51`）。
    - ⑩ Meta 为 ReadOnly，且不是 External。
    - ⑪ 输出经 `redact.Clean`：放一条假 key，输出里不出现。
    - ⑫ 结果为空时输出说明行。
  - 联动：`go test -race ./internal/wiring/... ./internal/acpserver/... ./internal/chat/... ./pkg/chatui/... ./pkg/agentcore/tools/... ./internal/personal/store/... -count=1`，联动测试更新后全部通过。另加：
    - ⑬ 放在 `internal/wiring/native_tools_test.go`：主会话注册表含该工具；设 `tools.deferred_native: auto` 时它被延迟；manifest 列出它；子 agent 注册表不含它（照 `extra_tools_test.go:166-178`，对 `AgentExplore`、`AgentResearch` 各调一次 `toolRegistry`）；`tools.disabled: [session_timeline]` 时不注册。
    - ⑮ 在 `fts_test.go` 的 `TestFTSSearchExcludesRetrievalToolTranscripts` 里加一行，用 `openLegacyLedger` 和 `t1NamedTool(t, "session_timeline", …)` 构造，断言检索不命中。
  - schema 预算：按实测把 `toolSchemaBudgetTotal` 调高到实测值加约 2%，测量值写进注释。
- 反向验证：
  - RV1：去掉 `dropMasked`，③失败。
  - RV2：去掉 clear 截取，④失败。
  - RV3：去掉 `metaInjected` 排除，①失败。
  - RV4：去掉单行化，①失败。
  - RV5：去掉 `redact.Clean`，⑪失败。
  - RV6：Meta 加 External，⑩失败。
  - RV7：在 `subagent.go` 的 `toolRegistry` 函数体内、`applyDisabledTools` 之前临时加 `registry.Register(native.NewSessionTimelineTool(personal.NewLedger("")))`，⑬的“子 agent 不含”失败。
  - RV8：去掉 fts 排除，⑮失败。
  - RV8b：compaction 去掉采纳判断，①的“无失败回合段”失败。
- 完成标准：新用例通过；现有用例判定不变；RV1–RV8b 记录在提交说明。可以拆成两个提交：派生加工具一个，注册加联动一个。
- 依赖：无。
- 推荐执行者：sonnet 子 agent（容器内，`-race`）。

### T2 交接包时间线节（D4）

- 文件：
  - 新增 `internal/personal/segment_timeline.go`、`segment_timeline_test.go`。
  - 改 `segment_handoff.go`、`handoff.go`、`handoff_budget.go`，对应的现有测试只追加，不改。
- 动作：
  - `recentRequests` 拆分：选择逻辑原样移到内部 `recentRequestItems(ctx, sessionID, turnID, n) ([]request, error)`，`request` 类型提到包级。`recentRequests` 改成包一层取文本，行为不变。
  - 常量 `timelineSectionTitle = "## 时间线（精简）"`。
  - 纯函数 `handoffTimeline(nodes []timelineNode, shown map[int64]bool, turnID string) string`，`shown` 是“最近的用户请求”实际选中的 seq 集合。步骤：
    1. 锚点：第一个 `request` 节点（不受短请求规则影响）。如果它的 seq 在 `shown` 里，就不单列。
    2. 候选只留 `request|steer|memory|segment`。
    3. 去掉 `isFillerRequest` 判定为短请求的 request。
    4. 去掉 seq 在 `shown` 里的 request。
    5. 去掉 `Turn==turnID` 的 steer。
    6. 从最新往旧收集，直到 12 个节点（含锚点）或 1600 rune 为止，锚点保留。
    7. 每行渲染为 `- <HH:MM> <kind> <text>`，时间用 `native.TimelineClock`。
    8. 没有任何内容时返回空串，不出节。
  - `renderPackage` 改为 `renderPackage(body string, requests, steers []string, plan, timeline string) string`，`timeline` 非空时追加在“当前计划（原文）”之后。所有调用点都要改，包括测试（用 grep 找全）：
    - `segment_handoff.go:92`：`timelineNodes(当前会话, TimelineOptions{})` 加当前回合 ID，`shown` 取自同一次 `recentRequestItems`。
    - `handoff.go:119`：来源会话，turnID 为 `""`；锚点是来源会话的第一条请求。
    - `timelineNodes` 出错时 `slog.Warn` 记录，该节留空，换段照常完成。注释写明理由：时间线是派生的辅助内容。
  - `foldPreviousPackage`（`handoff_budget.go:420`）遇到 `timelineSectionTitle` 时，跳到下一个 `## ` 或结尾。
- 验证：`go test -race ./internal/personal -run 'TestHandoffTimeline|TestRenderPackage|TestFoldPreviousPackage|TestSegmentHandoff|TestHandoff|TestHandoffReuse|TestRecentRequests' -count=1`，用例如下：
  - ⑯ 20 个节点：只留锚点和最近的 11 个。
  - ⑰ 文本超长：总长不超过 1600 rune，锚点仍在。
  - ⑱ 最近请求排除：
    - `shown` 里的 request 不出现，紧挨着的更旧一条出现。
    - 短请求（“继续”）不出现。
    - 锚点是短请求时仍然保留。
    - 锚点在 `shown` 里时不单列。
    - 取消回合（不在 `shown`）的请求即使位于最新 3 条之内，也出现。
  - ⑲ plan 不出现；本回合的 steer 不出现；其他回合的 steer 出现。
  - ⑳ 两次换段后（假 summarizer，夹具至少 4 条非短请求），新包的锚点仍是第一条请求；clear 子场景在 clear 之后至少 4 条非短请求，锚点行是 clear 之后的第一条请求，不是 clear 之前的。
  - ㉑ `foldPreviousPackage` 的输出不含 `timelineSectionTitle` 和它下面的行，其他节完整。
  - ㉒ 现有 `handoff_reuse=prefix` 断言照旧通过，且新包里有时间线节（夹具含 ≥4 条非短请求）。
  - ㉓ `--from` 来源夹具有 ≥4 条非短请求，交接包里有来源会话的锚点。
  - 现有 `handoff_test.go:76`（单请求）不改，照样通过（锚点在 `shown` 里，不出节）。
  - `TestRecentRequests` 现有判定不变。
- 反向验证：
  - RV9：去掉 fold 跳过，㉑失败。
  - RV10：去掉 12/1600 的裁剪，⑯⑰失败。
  - RV11：改成自己数最新 3 个，不用 `shown`，⑱的取消回合子用例失败。
  - RV12：去掉第 3 步的短请求剔除（⑱ 放一条不在 `shown` 里的较早短请求“继续”），或者让锚点也走短请求规则，⑱失败。
- 完成标准：用例通过；现有交接包用例判定不变；RV9–RV12 记录在提交说明。
- 依赖：T1。
- 推荐执行者：sonnet 子 agent，与 T3 是同一个，先做 T2。

### T3 `suga inspect timeline`、ptye2e 与文档（D5、设计“端到端”）

- 文件：
  - 新增 `internal/cli/timeline.go`、`timeline_test.go`。
  - 改 `internal/cli/root.go`：`:44` 加示例行 `suga inspect timeline <session>`，`:85` 的描述加 timeline，`inspect.Add` 注册命令。
  - `internal/cli/commands_test.go`。
  - 只有新增错误文案时才改 `internal/i18n/catalog/{en,zh}/*.ini`。
  - 新增 `test/ptye2e/chat_timeline_test.go`；需要时给 `fakellm_test.go` 追加脚本能力，只追加。
  - README、README.zh-CN 各补一句介绍工具和命令；CHANGELOG 写在「未发布」下。
- 动作：
  - 命令结构仿照 `internal/cli/trace.go`。参数 `<session>`，选项：`--limit`（默认 0，表示全部）、`--kinds`（逗号分隔）、`--json`（每行一个节点，字段 `at,turn,kind,text,ref`）。
  - 文本输出每行 `<ref>  <YYYY-MM-DD HH:MM>  <kind>  <text>`。文本和 `--json` 的 `text` 字段都经 `redact.Clean`。
  - 未知 kind 报错并列出全部合法值；会话不存在时报错。
  - 帮助文本写 “key moments of a session (requests, replies, plan and memory changes, segments)”。
  - ptye2e 场景（默认配置，工具不延迟）：
    - 4 回合，每回合一条非短请求。
    - 假模型在第 2 回合直接调用 `session_timeline`，断言工具结果里有第 1 回合的请求原文。
    - 调低换段阈值，在第 4 回合后触发换段。用 `suga inspect trace --transcript` 断言新段交接包有 `## 时间线（精简）`，且其中有第 1 回合的请求。
    - 结束后用 `suga inspect timeline <id> --json` 断言节点的 kind 序列。
    - 总结请求（不带 tools）由假模型返回文本。
- 验证：
  - `go test -race ./internal/cli -run 'TestInspectTimeline|TestCLIRegistersPersonalCommands' -count=1`（inspect 描述在末尾追加 ` / timeline`，并同步该测试 `:32` 的期望），走 `RunWithArgs`：文本、`--json`、`--limit`、`--kinds`、未知 kind、不存在的会话；文本与 `--json` 各有一条假 key，输出中不得出现。
  - `go test -tags ptye2e ./test/ptye2e -run TestChatTimeline -count=1`。
  - RV13：临时让 `renderPackage` 不追加时间线节，ptye2e 的交接包断言失败，输出中没有 `[build failed]`。
  - RV14：去掉 `--json` 路径的 `redact.Clean`，对应断言失败。
- 完成标准：用例和 ptye2e 场景通过；RV13、RV14 记录在提交说明；文档只在「未发布」内追加。
- 依赖：T1、T2。
- 推荐执行者：sonnet 子 agent，续做 T2 之后。

### T4 rebase、全量验证、真实 provider 与合并（我执行）

- 文件：不改代码。主机脚本和合并说明放在 `tmp/suga-g6t1/`。
- 动作：
  - rebase：main 有新提交时，主机 job 在 worktree 内 `git rebase main`，之后重跑全量。
  - 容器内 worktree 根：
    - `TMPDIR=/tmp/sgotmp/g6t1 go test -race ./...`
    - `go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...`
    - `make smoke-go`
  - 主机 Windows（gofer exec job，只写 `tmp/`）：在 worktree 根跑 `go test ./...` 和 `make smoke-go`。
  - 复核反向验证：抽查提交说明里的失败输出，亲自重跑 RV1、RV9、RV11。
  - 真实 provider：用 `gofer job -a suga`，在主机 worktree 构建的二进制上跑 `suga run`，共两回合，第 2 回合要求“先读会话时间线再回答”。trace 里应确认 `session_timeline` 调用成功，结果含第 1 回合原文。做不到时写明 UNVERIFIED_REAL_ENV。
  - 合并前核对（fail-closed）：
    - 主机 job 确认 `branch --show-current` 为 `main`、`status --short` 为空，并记录合并前 HEAD。
    - 主机 job 直接执行 `git -C inhere-tools/suga merge --no-ff -F <合并说明的主机绝对路径> feat/session-timeline`，作者用主机 git 配置，保留完整输出。
    - 执行 `merge-base --is-ancestor`，退出码须为 0。
    - 核对 CHANGELOG 新增条目在「未发布」内。
- 完成标准：全部通过，并合并到本地 main；在 issue `suga-g6t1` 评论附验证结果。
- 依赖：T3。

## 回滚与恢复

- 每个任务至少一个提交且 `go build ./...` 通过，各任务提交即恢复点。合并前所有改动只在 worktree 分支上。
- 合并后回滚：revert 合并提交。没有持久数据与配置键。已写入交接包的时间线节，在下次换段时由 fold 剥离（设计“总体方案与回滚”）。
- 风险：
  - 最大风险：时间线节回灌给总结模型，导致包逐次膨胀，或复用前缀变化、缓存失效。由 ㉑㉒ 与 RV9 兜住，T4 亲自重跑 RV9。
  - 节点泄漏 rewind 内容或越过 `clear` 边界：③④ 与 RV1、RV2。
  - 工具误标 External 后会拦写操作（suga-ihfl 的教训）：⑩ 与 RV6（⑭ 守住不 taint）。
  - 新段常驻 token 增加（上限约 1600 rune）：CHANGELOG 写明。
  - 缓存命中（memory `suga-cache-hit-focus`）：默认配置不延迟时，新工具 schema 进入每个请求的工具表，升级后第一次请求前缀变一次，之后稳定；时间线节在新段的交接包里，同一段内不变。T4 真实一轮时看 trace 的命中率，写进 issue 评论。
  - 主线并发：其他会话会在 main 提交 tracker，T4 rebase 后跑全量。

## 人工 Gate

1. 计划批准（评审后）并确认执行者分配：建议 T1–T3 由 sonnet 子 agent（容器）完成，T4 由我执行。批准时一并披露：
   - 设计 0.5 在第 3 轮 PASS 之后有未复核修订 R3-1（manifest 与 runtime 都注册未绑定 Ledger，`Timeline` 由 `*personal.Ledger` 实现）与 R3-2（测试文件名更正、短请求与锚点规则写明）。
   - 计划对 D4 的两处细化（需你认可）：“最新 3 个人工请求”改为按 `recentRequests` 实际选中的 seq 排除（仍按 seq，不按文本；取消回合与 `PinFirstUser` 下两节口径一致）；锚点已在“最近的用户请求”里时不单列（避免重复）。
   - 仪式成本：设计 197 行，3 轮评审 5 份报告 370 行；计划评审 2 轮两轴（validator 统计：被评计划 363 行，报告 523 行，发现 CORE_BLOCKING 1、CORE_CORRECTIVE 23、DEFERRED 1），ledger `review-ledger.json` 校验 ok。0.3 的 PSF10–PSF14、PS9–PS11 修订未复核（均为 LOW 纠正项）。
2. 执行请求：由你指示开始实施，覆盖建 worktree 分支 `feat/session-timeline`、rebase 与合并到本地 main，不含 push。
3. 外部动作 Gate：push、tag、发版、安装均需你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1（可见 entries、clear 边界、单路） | T1 | ③④⑤⑦ + RV1、RV2 |
| D2（节点类型、截断、单行化、排除项含 memory 失败与被拒、未采纳的 compaction） | T1 | ①②⑥⑧ + RV3、RV4、RV8b |
| D3（接口、Ledger 实现、注册、ReadOnly 非 External、deferred、FTS 排除、子 agent 不注册） | T1 | ⑨–⑮ + RV5–RV8 |
| D4（预算、锚点、按 seq 去重、fold 剥离、两个调用点、复用） | T2 | ⑯–㉓ + RV9–RV12 |
| D5（inspect timeline、脱敏） | T3 | `TestInspectTimeline` + RV14 |
| 端到端（ptye2e、真实 provider） | T3、T4 | `TestChatTimeline` + RV13；T4 真实一轮 |
| D6、D7 | — | 无代码 |
| 全量（`-race`、staticcheck、smoke、Windows）与合并 | T4 | 全量命令、`merge-base --is-ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T4 完成标准全部满足并合并到本地 main；在 issue `suga-g6t1` 评论附验证结果后关闭；gofer plan 的 todo 全部 done，plan 置为 done。
- 进入 `COMPLETE` 时写一份不超过 8 行的完成总结（主旨、状态、自主决策、提交数与区间、耗时、剩余项）。
- 剩余：发版与推送待你授权。

批准记录：2026-11-30 用户原话“推送；开始实施”，回应包含 D4 两处细化、设计未复核修订、执行分工与仪式成本的批准请求。执行者：T1–T3 sonnet 子 agent（容器），T4 监督会话。授权本地实施与合并到本地 main；push、发版另行授权。

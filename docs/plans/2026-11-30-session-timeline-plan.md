<!-- template_id: plan; template_version: 1.3.1 -->
# 会话时间线（session timeline）实施计划

> 状态：Draft 0.1 / 待评审；issue `suga-g6t1`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿：按已批准设计 0.5 拆为 T1–T4 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

**思考与范围声明**
- 思考模式：`RIGOROUS`。
- 核心目标：落实设计 0.5。一个派生函数 `BuildTimeline` 只读可见 entries，供三处使用：只读 deferred 工具 `session_timeline`、交接包的“## 时间线（精简）”一节、`suga inspect timeline`。
- scope freeze：设计 0.5 的 D1–D5 与“验证”；不含 D6/D7（不加 `:goal`、不做周期性提醒），也不含设计非目标（新存储、`--web`、sugasdk、子 agent 时间线、翻页）。
- 扩围策略：`DEFER_OR_REQUEST`。review budget：两轴计划评审，第 1 轮全 PASS 即止，封顶两轮。停止条件：无开放 `CORE_BLOCKING`。报告放在 `docs/review/2026-11-30-session-timeline-plan/`。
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
  - 审批策略表与 `approval_table_test.go`、`tool_schema_budget_test.go`。
  - `pkg/chatui/toolline.go`、`palette.go`。
  - `internal/cli/timeline.go`（新）、`root.go` 注册、i18n 文案、命令测试。
  - `test/ptye2e` 新场景与 Makefile 的 `smoke-go` 列表（如果它是按列表维护的）。
  - README、README.zh-CN、CHANGELOG「未发布」。
- 排除：D6/D7；设计非目标；改存储 schema、entry 类型、`pkg/agentcore` 已有公开接口、审批语义；发版、推送、安装。
- 授权：批准本计划只授权进入实施。当前执行请求覆盖以下动作：主机建 worktree `.worktrees/g6t1`（分支 `feat/session-timeline`）、在其上本地提交、rebase、合并到本地 main。不含 push、tag、发版、安装。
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
| CAP-03 | plan 摘要 | `latestPlanModel`（`nudge.go:226`）、`planSymbol`（`trace.go:46`） | 是 | 计数自写 | OWNER_EXTENSION | none | 无 |
| CAP-04 | memory 结果解析 | `native.ParseMemoryResult`（`memory.go:401`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-05 | 工具宿主与会话范围 | `*personal.Ledger` 的 `bind`、`bindMasked`，ctx 中的 `observeScopeFrom`（`ledger.go:126`） | 是 | Ledger 加 `Timeline` 方法 | OWNER_EXTENSION | none | 与 `session_search` 同一宿主，生命周期一致 |
| CAP-06 | CLI 结构 | `internal/cli/trace.go`、`root.go:87` 的 `inspect.Add` | 是 | 新文件同构 | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none（只新增文件，不新增包） | none | none | none | none | none | none |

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
- worktree：在主机执行 `gofer job run -p my-tools-dev -a exec --runner local --sync -- pwsh -File tmp/xhen-p1/wt-repo.ps1 -Repo inhere-tools/suga -Name g6t1 -Branch feat/session-timeline`。容器内不执行 `git worktree add/prune`。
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
  - `pkg/agentcore/tools/native/timeline.go`（新）及 `timeline_test.go`，`native/ledger.go`（只改 `:90-92` 注释）。
  - `pkg/agentcore/tools/deferred_native.go`。
  - `internal/personal/timeline.go`（新）、`timeline_test.go`、`ledger_timeline.go`（新）、`ledger_timeline_test.go`。
  - `internal/personal/store/fts.go`。
  - `internal/wiring/runtime.go`、`manifest.go`、`capabilities.go`。
  - 审批策略表所在文件与 `approval_table_test.go`、`tool_schema_budget_test.go`。
  - `pkg/chatui/toolline.go`、`palette.go`。
  - 联动测试：`internal/chat/tool_summary_test.go`、`colors_test.go`，`internal/wiring/native_tools_test.go`、`origin_guard_test.go`、`extra_tools_test.go`、`subagent_test.go`。
- 动作（签名为合同）：
  - native：
    - 类型：`type TimelineEntry struct{ At time.Time; Turn, Kind, Text, Ref string }`、`type TimelineQuery struct{ Limit int; Kinds []string }`、`type TimelineReader interface{ Timeline(ctx context.Context, q TimelineQuery) ([]TimelineEntry, error) }`，注释与 LedgerSearcher 一样写明“声明在消费方”。
    - kind 常量：`TimelineRequest|Steer|Reply|Plan|Memory|Segment`，以及 `TimelineKinds()` 有序列表。
    - 工具：`NewSessionTimelineTool(r TimelineReader) *SessionTimelineTool`，Name 为 `session_timeline`。Schema 有 `limit`（integer，默认 30、最大 100）和 `kinds`（string 数组，元素为 enum `[]any`）。
    - Meta：`Category: CategorySearch, ReadOnly: true`，不设 External。
    - 输出：每节点一行 `<ref>  <HH:MM>  <kind>  <text>`，`plan` 的 ref 显示 `-`；为空时输出一行说明；整体经 `redact.Clean`。
    - 描述写明设计 D3 的用途句。
  - personal：
    - `BuildTimeline(ctx, repo *store.Store, sessionID string, opts TimelineOptions) ([]native.TimelineEntry, error)`，其中 `TimelineOptions{Limit int; Kinds []string}`。
    - 处理顺序：先 `ListEntries`，再 `maskedRangesOf`/`dropMasked`，然后截到最后一个 `Reason==segmentReasonClear` 的 `EntryCompaction` 之后，最后按 seq 单路扫描，按 D2 表生成节点。
    - `request` 用 `userRequestMessage` 判定，再排除 `metaInjected` 与 `metaSteer`。`steer` 按 `metaSteer` 判定。
    - `reply`：每个 TurnID 取最后一条带文本的 assistant entry，取首段，按 rune 截到 300，位置放在该 entry 的 seq。
    - 文本统一经 `timelineLine`：换行替换为空格，行首 `#` 转义为 `\#`，按 rune 截断并加 `…`。
    - `Limit>0` 时取最新 N 个，输出顺序为旧→新。
    - 另导出包内函数 `timelineAnchor(entries)`，供 T2 取锚点使用。
  - Ledger：`func (l *Ledger) Timeline(ctx, q native.TimelineQuery) ([]native.TimelineEntry, error)`，加 `var _ native.TimelineReader = (*Ledger)(nil)`。
    - 未绑定时返回 `errors.New("session_timeline: no session store bound")`。
    - ctx 中没有当前会话时返回明确错误。
    - masked 读取复用 `bindMasked` 注入的函数；未注入时退回 `maskedRangesOf`。
  - 注册与联动：
    - `runtime.go:585` 与 `manifest.go:625` 在 `session_search` 旁边用同一个 ledger 注册 `NewSessionTimelineTool(ledger)`。
    - `capabilities.go:158` 加上该名字。
    - `deferred_native.go` 三处（名单、用途“读本会话时间线：用户请求、交付、计划与记忆变化，自查是否偏离”、`knownNativeToolNames`）都加上。
    - `fts.go:287` 的排除列表加 `"session_timeline"`。
    - 审批策略表按 `session_search` 的同类条目处理。
    - toolline 与 palette 归入 `session_search` 同一组。
    - 子 agent 白名单（`subagent.go:78`）不加。
- 验证：
  - worktree 根 `go build ./...`，以及 `go test ./pkg/agentcore -run TestLayering -count=1`（不改表）。
  - `go test -race ./internal/personal -run 'TestBuildTimeline|TestLedgerTimeline' -count=1`，`TestBuildTimeline` 的子用例：
    - ① 混合会话：人工请求、`suga.injected`、steer、任务通知、plan、memory add 成功、memory 失败（IsError）、memory get、compact（start/threshold/无 reason）、含换行与 `## ` 行的请求。断言 kind 序列、`segment` 文本（`换段（threshold）`/`换段`）、无 start 段、注入与失败写及 get 不出现、单行化、`\#` 转义。
    - ② 截断：request 401 rune 截为 400+`…`，reply 300，memory 120，中文按 rune 计。
    - ③ rewind 后被屏蔽回合的 request/reply 消失。
    - ④ `clear` 之前的节点不出现。
    - ⑤ 用 `Runner.Fork` 构造的会话，节点去掉 Ref 后与源一致。
    - ⑥ 进行中回合只有 request。
    - ⑦ 回合中换段：`segment` 位于该回合 request 与 reply 之间。
    - ⑧ `Limit`/`Kinds` 取最新 N 个，顺序为旧→新。
  - `TestLedgerTimeline`：未绑定返回错误；ctx 无当前会话返回错误；只读 ctx 中的会话，另一会话的节点不出现。
  - `go test -race ./pkg/agentcore/tools/native -run TestSessionTimelineTool -count=1`：⑨ 默认 limit=30、超过 100 时截到 100、非法 kind 由预校验拒绝；⑩ Meta 为 ReadOnly 且不是 External；⑪ 输出经 `redact.Clean`（含一条假 key）；⑫ 空结果输出说明行。
  - `go test -race ./internal/wiring/... ./internal/chat/... ./pkg/chatui/... ./pkg/agentcore/tools/... ./internal/personal/store/... -count=1`：
    - 联动测试更新后通过。
    - 新增 ⑬：主会话注册表含该工具且为 deferred；manifest 列出它；子 agent 注册表不含；`tools.disabled: [session_timeline]` 时不注册。
    - 新增 ⑭：调用一次后会话不被 taint，紧接着一次写操作不被外部来源守卫拒绝（放在 `origin_guard_test.go`）。
    - 新增 ⑮：一条包含请求原文的 `session_timeline` 工具结果不被 FTS 检索命中。
- 反向验证：
  - RV1 去掉 `dropMasked` → ③失败。
  - RV2 去掉 `clear` 截断 → ④失败。
  - RV3 去掉 `metaInjected` 排除 → ①失败。
  - RV4 去掉单行化 → ①失败。
  - RV5 去掉 `redact.Clean` → ⑪失败。
  - RV6 Meta 加 External → ⑩⑭失败。
  - RV7 把工具加进子 agent 白名单 → ⑬失败。
  - RV8 去掉 fts 排除 → ⑮失败。
- 完成标准：用例通过；现有用例的判定不变；RV1–RV8 记录在提交说明。可拆为两个提交（派生+工具、注册+联动）。
- 依赖：无。
- 推荐执行者：sonnet 子 agent（容器，`-race`）。

### T2 交接包时间线节（D4）

- 文件：`internal/personal/segment_timeline.go`（新）、`segment_timeline_test.go`，`segment_handoff.go`、`handoff.go`、`handoff_budget.go`，以及对应现有测试（只追加）。
- 动作：
  - 常量 `timelineSectionTitle = "## 时间线（精简）"`。
  - 新函数 `handoffTimeline(nodes []native.TimelineEntry, turnID string, latestRequests int) string`（纯函数），构建步骤：
    1. 锚点取第一条 `request` 节点（不受短请求规则影响）。
    2. 候选只保留 `request|steer|memory|segment`。
    3. 去掉 `isFillerRequest` 的 request。
    4. 去掉按 seq 最新的 3 个 request。
    5. 去掉 `Turn==turnID` 的 steer。
    6. 从最新往旧收集，直到 12 个节点（含锚点）或 1600 rune 为止，锚点始终保留。
    7. 渲染为每行 `- <HH:MM> <kind> <text>`。
    8. 没有内容时返回空串，不出节。
  - `renderPackage` 增加参数 `timeline string`，非空时追加在“当前计划（原文）”之后。签名改为 `renderPackage(body string, requests, steers []string, plan, timeline string) string`，两个调用点都改：
    - `segment_handoff.go:92`：用 `BuildTimeline(当前会话)` 加当前回合 ID 构建。
    - `handoff.go:119`：用 `BuildTimeline(来源会话)`、turnID 传 `""` 构建；锚点为来源会话的第一条请求。
    - `BuildTimeline` 出错时记日志、该节留空，不让换段失败。
  - `foldPreviousPackage`（`handoff_budget.go:420`）遇到 `timelineSectionTitle` 时跳过到下一个 `## ` 或结尾。
- 验证：`go test -race ./internal/personal -run 'TestHandoffTimeline|TestRenderPackage|TestFoldPreviousPackage|TestSegmentHandoff|TestHandoffFrom' -count=1`：
  - ⑯ 20 个节点只留锚点 + 最近 11 个。
  - ⑰ 超长文本受 1600 rune 限制，锚点仍在。
  - ⑱ 最新 3 个 request 不出现、第 4 新的出现；短请求（“继续”）先被剔除，不占“最新 3 个”的名额；锚点即使是短请求也保留。
  - ⑲ plan 不出现，本回合 steer 不出现，其他回合的 steer 出现。
  - ⑳ 两次换段后（假 summarizer）新包的锚点仍是第一条请求。
  - ㉑ `foldPreviousPackage` 输出不含 `timelineSectionTitle` 及其行，其他节完整。
  - ㉒ 现有 `handoff_reuse=prefix` 断言照旧通过，且新包含时间线节。
  - ㉓ `--from` 交接包含来源会话的锚点。
- 反向验证：
  - RV9 去掉 fold 跳过 → ㉑失败。
  - RV10 去掉 12/1600 裁剪 → ⑯⑰失败。
  - RV11 去掉“最新 3 个”排除 → ⑱失败。
  - RV12 先取最新 3 个再剔除短请求 → ⑱失败。
- 完成标准：用例通过；现有交接包用例判定不变；RV9–RV12 记录在提交说明。
- 依赖：T1。
- 推荐执行者：sonnet 子 agent（与 T3 同一个，先 T2）。

### T3 `suga inspect timeline`、ptye2e 与文档（D5、设计“端到端”）

- 文件：`internal/cli/timeline.go`（新）、`timeline_test.go`、`root.go`（`inspect.Add`）、i18n 文案文件、命令注册/帮助测试；`test/ptye2e` 新文件 `chat_timeline_test.go`，必要时改 `fakellm_test.go` 的脚本能力（只追加）；Makefile（如果 smoke 是按列表维护的）；README、README.zh-CN（工具与命令各一句）、CHANGELOG「未发布」。
- 动作：
  - 命令结构仿照 `internal/cli/trace.go`：参数为 `<session>`，选项 `--limit`（默认 0 表示全部）、`--kinds`（逗号分隔）、`--json`（每行一个节点，字段 `at,turn,kind,text,ref`）。
  - 文本格式为 `<ref>  <YYYY-MM-DD HH:MM>  <kind>  <text>`，经 `redact.Clean`。
  - 未知 kind 报错并列出全部合法值；会话不存在时报错。
  - 帮助文本写“key moments of a session (requests, replies, plan and memory changes, segments)”。
  - ptye2e 场景：
    - 假模型在第 2 回合调用 `tool_search` 加载 `session_timeline`（deferred），或直接调用（以 deferred 的实际机制为准，先核实），并断言工具结果含第 1 回合的请求原文。
    - 再把换段阈值调低触发换段，用 `suga inspect trace --transcript` 断言新段交接包含 `## 时间线（精简）`。
    - 结束后用 `suga inspect timeline <id> --json` 断言节点 kind 序列。
- 验证：
  - `go test -race ./internal/cli -run 'TestInspectTimeline' -count=1`，经 `RunWithArgs`：文本、`--json`、`--limit`、`--kinds`、未知 kind、不存在的会话。
  - `go test -tags ptye2e ./test/ptye2e -run TestChatTimeline -count=1`。
  - RV13：临时让 `renderPackage` 不追加时间线节，ptye2e 的交接包断言失败（输出无 `[build failed]`）。
- 完成标准：用例与 ptye2e 场景通过；RV13 记录在提交说明；文档只在「未发布」内追加。
- 依赖：T1、T2。
- 推荐执行者：sonnet 子 agent（续 T2）。

### T4 rebase、全量验证、真实 provider 与合并（我执行）

- 文件：没有代码改动。主机脚本与合并说明放 `tmp/suga-g6t1/`。
- 动作：
  - rebase：main 有新提交时，由主机 job 在 worktree 内 `git rebase main`，之后重跑全量。
  - 容器内 worktree 根：`TMPDIR=/tmp/sgotmp/g6t1 go test -race ./...`、`go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...`、`make smoke-go`。
  - 主机 Windows（gofer exec job，只写 `tmp/`）：worktree 根跑 `go test ./...` 与 `make smoke-go`。
  - 复核反向验证：抽查提交说明里的失败输出，亲自重跑 RV1、RV9、RV11。
  - 真实 provider：用 `gofer job -a suga`，在主机 worktree 构建的二进制上跑 `suga run`，两回合，第 2 回合要求“先读会话时间线再回答”；在 trace 中确认 `session_timeline` 调用成功、结果含第 1 回合原文。做不到时写明 UNVERIFIED_REAL_ENV。
  - 合并前核对（fail-closed）：
    - 主机 job 确认 `branch --show-current` 为 `main`、`status --short` 为空，并记录合并前 HEAD。
    - 直接执行 `git -C inhere-tools/suga -c user.name=inhere -c user.email=in.798@qq.com merge --no-ff -F D:/work/inhere/my-tools-dev/tmp/suga-g6t1/merge-msg.txt feat/session-timeline`，保留完整输出。
    - 再执行 `merge-base --is-ancestor`，退出码须为 0。
    - 核对 CHANGELOG 新增条目在「未发布」内。
- 完成标准：全部通过并合并到本地 main；在 issue `suga-g6t1` 评论附验证结果。
- 依赖：T3。

## 回滚与恢复

- 每个任务至少一个提交且 `go build ./...` 通过，各任务提交即恢复点。合并前所有改动只在 worktree 分支上。
- 合并后回滚：revert 合并提交。没有持久数据与配置键。已写入交接包的时间线节，在下次换段时由 fold 剥离（设计“总体方案与回滚”）。
- 风险：
  - 最大风险：时间线节回灌给总结模型，导致包逐次膨胀，或复用前缀变化、缓存失效。由 ㉑㉒ 与 RV9 兜住，T4 亲自重跑 RV9。
  - 节点泄漏 rewind 内容或越过 `clear` 边界：③④ 与 RV1、RV2。
  - 工具误标 External 后会拦写操作（suga-ihfl 的教训）：⑩⑭ 与 RV6。
  - 新段常驻 token 增加（上限约 1600 rune）：CHANGELOG 写明。
  - 主线并发：其他会话会在 main 提交 tracker，T4 rebase 后跑全量。

## 人工 Gate

1. 计划批准（评审后）并确认执行者分配：建议 T1–T3 由 sonnet 子 agent（容器）完成，T4 由我执行。
2. 当前执行请求：由你指示开始实施，覆盖建 worktree 分支 `feat/session-timeline`、rebase 与合并到本地 main，不含 push。
3. 外部动作 Gate：push、tag、发版、安装均需你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1（可见 entries、clear 边界、单路） | T1 | ③④⑤⑦ + RV1、RV2 |
| D2（节点类型、截断、单行化、排除项） | T1 | ①②⑥⑧ + RV3、RV4 |
| D3（接口、Ledger 实现、注册、ReadOnly 非 External、deferred、FTS 排除、子 agent 不注册） | T1 | ⑨–⑮ + RV5–RV8 |
| D4（预算、锚点、按 seq 去重、fold 剥离、两个调用点、复用） | T2 | ⑯–㉓ + RV9–RV12 |
| D5（inspect timeline） | T3 | `TestInspectTimeline` |
| 端到端（ptye2e、真实 provider） | T3、T4 | `TestChatTimeline` + RV13；T4 真实一轮 |
| D6、D7 | — | 无代码 |
| 全量（`-race`、staticcheck、smoke、Windows）与合并 | T4 | 全量命令、`merge-base --is-ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T4 完成标准全部满足并合并到本地 main；在 issue `suga-g6t1` 评论附验证结果后关闭；gofer plan 的 todo 全部 done，plan 置为 done。
- 进入 `COMPLETE` 时写一份不超过 8 行的完成总结（主旨、状态、自主决策、提交数与区间、耗时、剩余项）。
- 剩余：发版与推送待你授权。

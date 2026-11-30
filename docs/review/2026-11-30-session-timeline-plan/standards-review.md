<!-- template_id: review; template_version: 1.2.0 -->
# suga g6t1 会话时间线实施计划 Standards/Governance 评审（第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `288ad8d2`；subject `docs/plans/2026-11-30-session-timeline-plan.md`
- 修订版本: Draft 0.1（消费已批准设计 `docs/design/2026-11-30-session-timeline-design.md` Draft 0.5，提交 `375d1fd0`）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与计划撰写）
- 日期: 2026-11-29
- 排除项: 设计决策 D1–D7（已批准）；Spec/Executability 轴（签名能否实现、用例是否充分），只在影响治理、文件归属或执行唯一性时提及

## 输入与方法

- 规范：`idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，结果为 BOUND、FULL、17 个资源，`payload_sha256` 核对一致（`tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`，WP 根下）。另以 `AGENTS.md` 为仓库规范。
- 完整读取：计划全文（297 行）、设计全文（197 行）、`AGENTS.md`、参考格式 `docs/review/2026-11-29-agent-model-param-plan/standards-review.md`。
- 对照代码核对：计划引用的全部行号与符号（`ledger.go:90-92/123`、`visible.go:47/57`、`segment_handoff.go:92/114/239/355`、`handoff.go:119`、`handoff_budget.go:420`、`fts.go:287`、`runtime.go:585`、`manifest.go:625`、`capabilities.go:158`、`deferred_native.go`、`palette.go:54`、`toolline.go:143`、`subagent.go:78`、`root.go:87`、`nudge.go:226`、`trace.go:46`、`memory.go:401`、`segment_clear.go:22`、`steer.go:50`、`fork.go:75`）；被改文件的行数（GR104）；穷举工具名的测试；Makefile 与 CI 的 smoke 写法；deferred 加载机制；worktree 脚本。
- 运行：`idevstd script validate_document --kind plan <plan>` 结果为 `ok:false, errors:[CAPABILITY_REUSE_UNPROVEN]`。把一个单元格改成 `none` 的副本 `ok:true`（见 PS1）。日志在 WP 的 `tmp/review/suga-g6t1-plan/`。没有运行 Go 测试。

## 验收标准

### plan-contract 必需项

| 项 | 结果 | 依据 |
|---|---|---|
| 严谨声明（模式、核心目标、scope freeze、budget、停止条件） | 已核对 | L14–19 |
| Capability Discovery 三表 | **不通过** | L58–79，validator 报 `CAPABILITY_REUSE_UNPROVEN`，见 PS1 |
| 唯一 host 声明 | 已核对 | L44–48 只有一处 `host_or_non_offline_action=REQUIRED`，列出 worktree/合并、模型调用（费用）、Windows 测试、真实 provider |
| baseline | 已核对 | L85–88：root、branch、HEAD `ecff877a`、status 为空、expected symbols，并写明实施开始时重新记录。17 个符号在代码中都存在 |
| 前置与 fail-closed | 已核对 | L83–104 |
| 波次 | 已核对 | L106–115：T2 与 T3 由同一个执行者串行完成，避免两个执行者同时改一棵 worktree |
| 每任务五字段 | 已核对（附注） | T1–T4 都有文件、动作、验证、完成标准、依赖。文件清单不全，见 PS2 |
| 回滚与风险 | 已核对 | L263–272 |
| 人工 Gate | 部分 | L274–278 有三道 Gate，但没有列仪式成本，也没有在 Gate 上披露设计的未复核修订，见 PS5 |
| 可追溯性 | 已核对（附注） | L280–291：D1–D7 和端到端都对应到了任务。设计中的一项验证被收窄且没有登记，见 PS6 |
| 完成 Gate | 已核对 | L293–297 |

### 规则

| 规则 | 结果 |
|---|---|
| SR1301 | 鉴权：不改认证与审批，Meta 只有 ReadOnly，审批结果由 Meta 推导，已核对。注入：`kinds` 用 enum 预校验，FTS 排除沿用 `IN (?, …)` 参数化写法（`fts.go:287-288`），已核对。秘密：工具和 CLI 的输出经 `redact.Clean`（工具侧有用例 ⑪ 和 RV5），交接包节与现有“最近请求”节一样保留原文，已核对。入参：`limit` 封顶 100，未知 kind 报错，已核对。资源归属：只读 ctx 中的当前会话，`TestLedgerTimeline` 断言其他会话的节点不出现，已核对 |
| SR1403/SR1405 | 基本满足：CAP 表全部是复用或 owner 扩展，不新增包。有一处重复实现（锚点），见 PS3 |
| SR1407 | 已核对：各任务跑 focused 测试，全量只在 T4 跑 |
| SR1409 | 计划沿用设计的 Full 档，没有降档；但评审仪式与 Full 的要求不一致，见 PS5 |
| GR104 | 已核对：最大的被改文件是 `internal/wiring/runtime.go`，975 行，只加一行注册，余量很小。新文件都是单一职责 |
| GR107 | 不适用：不动 `cmd/suga/main.go` |
| GR108 | 已核对：`runtime.go` 与 `manifest.go` 只加注册；派生逻辑在 `internal/personal`，接口在 native 的消费方，与 `LedgerSearcher` 同构 |
| GR109 | 已核对：T2 L206 规定 `BuildTimeline` 出错时记日志、该节留空，属于有日志的 best-effort |
| GR110 | 已核对：`TestInspectTimeline` 经 `RunWithArgs`，同 `commands_test.go:268` |
| SR2002 | 已核对：任务书 L102 写明断言库；相关测试文件都已在用 `goutil/x/assert` |
| SR2003 | 已核对：仿照 `trace.go`，那里先 `AddArg("session", …)`（`trace.go:49`）再按名取值 |
| SR2004 | 已核对：新命令放在现有 `internal/cli` 中，用 `inspect.Add` 注册（`root.go:87`），不新建 CLI |
| AGENTS.md 分层 | 已核对：`pkg/agentcore/tools/native/timeline.go` 不引用 `internal/*`，T1 跑 `TestLayering` 且不改表 |
| AGENTS.md ptye2e | 已核对：改动了 toolline 和 palette（渲染面），有 ptye2e 新场景、反向验证 RV13，并在 Linux 与 Windows 上都跑 `make smoke-go` |
| AGENTS.md worktree | 已核对：`.worktrees/g6t1`，容器内不做 add/prune；脚本细节见 PS8 |
| AGENTS.md 真实 provider | 已核对：T4 跑一轮，做不到时写 `UNVERIFIED_REAL_ENV` |

## 发现

### PS1 [HIGH] 计划没有通过 validator：New module candidates 的 sentinel 行带了说明文字

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 计划 L73 写 `| NONE | none | none（只新增文件，不新增包） | none | …`。validator（release 1.4.1 `validate_document.py:1093-1097`）要求 sentinel 行除第一列外都恰好是 `none`。实测原文报 `CAPABILITY_REUSE_UNPROVEN`；只把这一格改成 `none` 的副本 `ok:true`。
- 同类穷尽: 三张表中只有这一处；`Rejected new tools` 的 sentinel 行（L79）合规。
- 影响: 按 doc-workflow，“解决所有报告错误后才能称文档完成”，当前文档不能提交人工计划 Gate。不影响实施结果。
- 建议: 把该格改为 `none`，说明“只新增文件，不新增包”移到表下方的正文；改后重跑 validator，把结果写进 Gate。

### PS2 [MEDIUM] 文件归属不全或含糊，与任务书“只改本任务的文件”冲突

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - L37/L127/L155 写“审批策略表所在文件……按 `session_search` 的同类条目处理”，但代码里没有生产侧的审批表。审批结果由 Meta 推导，ACP kind 由 `internal/acpserver/policy.go:472` 的 `CategorySearch→ToolKindSearch` 映射得出。所谓“表”只是测试行：`internal/wiring/approval_table_test.go:90` 与 `internal/acpserver/policy_table_test.go:84`。后者正是设计 D3 说的“ACP kind”测试，计划没有列出它，T1 的测试命令（L171）也不含 `./internal/acpserver/...`。
  - ⑮（L175）要改 `internal/personal/store/fts_test.go`，但 T1 文件清单（L121–129）没有它。
  - `pkg/chatui/palette_test.go:34` 与 `pkg/chatui/toolline_test.go:105` 按工具名逐条断言，和已列出的 `internal/chat/colors_test.go`、`tool_summary_test.go` 是同一类，但没有列出。
  - ⑬（L173）没有指定放进哪个测试文件。
  - T3 的“i18n 文案文件”和“命令注册/帮助测试”（L228）是泛指，实际位置是 `internal/i18n/catalog/{en,zh}/*.ini` 与 `internal/cli/commands_test.go`。`root.go:85` 的 inspect 组描述 `trace / stats / export / manifest / rules` 和 `root.go:44` 的示例行也需要同步，计划没有写。
- 同类穷尽: 以上是候选中全部“要改但没列出，或指向不存在 owner”的出现点。其余列出的文件与行号都已核对一致。
- 影响: 任务书 L95 要求“只改本任务的文件”，fail-closed L104 要求遇到意外就停。执行者要么越界改文件，要么中途停下。含糊的“审批策略表”可能让执行者去新建一张不存在的表。
- 建议: 删掉“审批策略表所在文件”，改为“审批由 Meta 推导，只在 `internal/wiring/approval_table_test.go` 与 `internal/acpserver/policy_table_test.go` 各加一行 `wired("session_timeline", …)`”，并把 `./internal/acpserver/...` 加进 T1 的测试命令。把 `fts_test.go`、两个 chatui 测试、⑬ 的目标文件、i18n 的具体 ini 文件和 `root.go:44/85` 补进对应任务的文件清单。

### PS3 [MEDIUM] 锚点有两份实现

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: T1 L145 要求在 `timeline.go` 中“另导出包内函数 `timelineAnchor(entries)`，供 T2 取锚点使用”。T2 L195 的 `handoffTimeline` 第 1 步“锚点取第一条 `request` 节点”，它的输入是节点而不是 entries，自己就能取到锚点。两个调用点（L204–205）都只把 `BuildTimeline` 的节点传进去，没有地方用到 `timelineAnchor`。另外“导出”与“包内”两个词矛盾。
- 同类穷尽: 候选中其他判定都写明了复用（`userRequestMessage`、`isFillerRequest`、`maskedRangesOf`、`ParseMemoryResult`、`latestPlanModel`）；重复只有这一处。
- 影响: 违反 SR1403/SR1405（无证据不抽象）。两份规则以后可能分叉，例如 `clear` 边界只在其中一份生效。staticcheck 可能还会报未使用函数（T4 L251）。
- 建议: 删除 `timelineAnchor`，锚点只在 `handoffTimeline` 中从节点取得。如果确有需要，就写明谁调用它，并删掉 T2 中的第 1 步。

### PS4 [MEDIUM] 计划把能当场核实的事实留到了实施时

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - T3 L235 写“调用 `tool_search` 加载 `session_timeline`（deferred），或直接调用（以 deferred 的实际机制为准，先核实）”。实际机制现在就能确定：默认 `tools.deferred_apply` 为 segment（`pkg/agentcore/tools/deferred_native.go:62-79`），加载后要经 `tool_call` 代理调用（`:54-60`）。`test/ptye2e/chat_deferred_test.go` 就是现成的样例（tool_search 加载 memory，经代理执行）。“直接调用”不在当前请求的 tools 中，这条路走不通。
  - L40 与 L228 写“Makefile（如果 smoke 是按列表维护的）”。实际上 `Makefile:146-147` 是 `go test -tags ptye2e … ./test/ptye2e/`，按目录跑，CI `.github/workflows/go.yml:78` 也一样。新文件会自动被纳入，不需要改 Makefile。
- 同类穷尽: 候选中写着“先核实 / 如果……”的条件只有这两处。
- 影响: 测试路径有两种写法，执行者可能先按错误路径写，失败后再返工；Makefile 留在文件清单里但实际不改，审查时会误判。
- 建议: L235 定为“tool_search 加载 → tool_call 代理调用 `session_timeline`，参照 `chat_deferred_test.go`，并断言 trace 中实际执行的工具名”；从 L40 与 L228 删去 Makefile。

### PS5 [MEDIUM] 声明为 Full，但评审仪式与 Gate 披露跟 Full 不一致

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - L19 声明“暴露度：Full（同设计）”，L18 只写“两轴计划评审……报告放在 `docs/review/2026-11-30-session-timeline-plan/`”，没有 `review-ledger.json`，也没有 candidate 定位。Review Candidate Loop 规定，Full 档要有 ledger 和每轴一个固定报告。
  - L54 如实记录了设计阶段没有生成 ledger；设计评审目录中还有按轮命名的报告（`standards-review-r2.md`、`spec-review-r2.md`、`review-r3.md`），与“每轴一个固定报告、原样覆盖”的规定不一致。
  - 设计在第 3 轮 PASS 之后又做了 R3-1/R3-2 未复核修订（设计 L4、L19）。规则要求 Gate 披露未复核修订的摘要，并在计划批准请求中列出仪式成本。人工 Gate（L274–278）两项都没有写：只在 L54 的“输入”中提了一句，也没有成本数字。实测成本：设计评审 3 轮，5 份报告共 370 行；设计 197 行；计划 297 行。
- 同类穷尽: 治理仪式相关的问题只有以上三点。
- 影响: 批准者看不到评审仪式偏离了 Full 档，也看不到 Gate 上的成本，无法按 SR1409 判断仪式是否与改动成比例。不影响实施结果。
- 建议: 二选一，写进 L18–19。①按 Full 走：计划评审建 `review-ledger.json`，报告固定为 `standards-review.md` 与 `spec-review.md`。②按 SR1409 给出可核实的事实，降到本机工具档或低暴露档，做一轮合并轴评审、不建 ledger，并把用户的决定记入修订记录。无论选哪个，Gate 1 都要补上设计未复核修订 R3-1/R3-2 的一句话摘要，以及上面的成本数字（加上本轮计划评审报告的行数）。

### PS6 [LOW] 设计要求的验证项“memory 被拒”被收窄，且没有登记

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 设计 L188 的 `timeline_test.go` 要覆盖“memory 成功、失败与被拒”，设计 D2（L132）也明确不收 `memory_denied`。计划 T1 ①（L161）只有“memory add 成功、memory 失败（IsError）、memory get”，没有被拒。可追溯性 D2 行（L285）也没有注明这一点。
- 同类穷尽: 其余设计验证项都已核对，对应到了 ①–㉓ 与 RV1–RV13。`clear` 下的锚点由 ④ 通过节点间接覆盖，可以接受。
- 影响: 审批拒绝写入时会产生什么 entry（是错误结果还是拒绝文本），这条路径没有被断言。如果 `ParseMemoryResult` 把拒绝文本误判为成功，会产生假节点。
- 建议: 在 ① 中加一条“memory 写入被审批拒绝”的子场景，断言不出节点；或者在可追溯性中写明由“失败（IsError）”覆盖，并给出理由。

### PS7 [LOW] 授权一句读起来像已经拿到了执行请求

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L43 写“批准本计划只授权进入实施。当前执行请求覆盖以下动作：……”，人工 Gate 2（L277）却写“当前执行请求：由你指示开始实施”。“当前执行请求”此时还不存在。
- 同类穷尽: 授权表述只有这一处有歧义；L42 的排除项与 Gate 3 清楚。
- 影响: 后续执行者可能把计划批准当作执行请求（SR1430 规定计划批准不授权执行）。
- 建议: L43 改为“执行请求（Gate 2）将覆盖以下动作：……”，与 L277 一致。

### PS8 [LOW] 主机命令细节：worktree 脚本会吞输出，公开仓库中有个人邮箱与主机路径

- disposition: `DEFERRED_ENHANCEMENT`（非核心）
- 证据: L90 依赖其他任务目录中的临时脚本 `tmp/xhen-p1/wt-repo.ps1`。该脚本只有两行，`… 2>&1 | Select-Object -Last 1` 只保留最后一行，计划也没有在创建后用 `git worktree list` 核对。L257 在公开仓库（`origin = github.com/inhere/suga`）的计划中写了个人邮箱和 `D:/work/inhere/...` 绝对路径。前两份计划（`2026-11-28-origin-confirm-remember-plan.md`、`2026-11-29-agent-model-param-plan.md`）已有同样写法，这个邮箱本身也出现在提交作者中。
- 同类穷尽: 候选中只有 L90 与 L257 两处。
- 影响: worktree 创建失败可能只显示一行，原因不明确；仓库文档会继续积累主机路径。
- 建议: L90 改为直接跑 `git -C inhere-tools/suga worktree add .worktrees/g6t1 -b feat/session-timeline main`，并带完整输出与 `worktree list` 核对。L257 改用仓库已有的 git 配置，或写“见 runbook”，不在文档中写邮箱与盘符路径。

无 `CORE_BLOCKING`。

## 覆盖缺口与限制

- 只读 candidate `288ad8d2`，没有运行实现或 Go 测试；代码事实只核对了计划引用的部分和穷举工具名的测试。
- `tool_schema_budget_test.go` 除了每个工具的上限外，还有总量上限 `toolSchemaBudgetTotal = 24800`（`:57`、`:99`），注释要求“raise a cap only with the report's counting script redone”。计划 L37/L127 只写“加一行”，没有测当前的总量余量。这个余量属于 Spec 轴的可执行性问题，我没有测量，留给另一轴。
- 批准原话“批准，进入计划阶段”（L53）是否针对 0.5 及其未复核修订，无法从仓库中核实，只按计划自述记录。
- `--from` 交接包没有 `turnID`、`BuildTimeline` 的 `Limit` 等实现细节属于 Spec 轴，本报告不评。

## 结论

PASS。没有 `CORE_BLOCKING`。规则表已逐项核对或标为不适用；分层、文件规模、入口与装配、测试写法、ptye2e 与真实 provider 的安排符合 `AGENTS.md` 与已加载规范；行号与符号引用全部与代码一致；没有超出设计范围的任务。PS1–PS7 为 `CORE_CORRECTIVE`（`user_visible_effect` 都是 false，不触发纠正确认轮），按规则应在计划批准前修正，其中 PS1 是 validator 硬错误，不修就不能提交 Gate。PS8 为非核心。

## 剩余风险与后续

- `internal/wiring/runtime.go` 已有 975 行，下一个往里加注册的功能就会碰到 GR104，宜在后续计划中先拆分。
- schema 总量上限（见“覆盖缺口”）可能在 T1 中触发，届时要按测试注释重新测量后再调整，不能直接改数字。
- 后续：作者按 PS1–PS7 修订（语义变化，0.1→0.2）并重跑 validator；在 Gate 1 上列出仪式成本，并说明评审档位是选 PS5 的 ① 还是 ②。

<!-- template_id: review; template_version: 1.2.0 -->
# suga g6t1 会话时间线实施计划 Standards/Governance 评审（第 2 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `bf4cba31`；subject `docs/plans/2026-11-30-session-timeline-plan.md`
- 修订版本: Draft 0.2（消费已批准设计 `docs/design/2026-11-30-session-timeline-design.md` Draft 0.5，提交 `375d1fd0`）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与计划撰写和 0.2 修订）
- 日期: 2026-11-30
- 排除项: 设计决策 D1–D7（已批准）；Spec/Executability 轴（第 2 轮 `spec-review.md`，提交 `8770d241`，已单独处理 PSF10–PSF14，本报告不重复）；HEAD 上的 0.3 不在本轮候选内

## 输入与方法

- 规范：`idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous`，结果为 BOUND、FULL、17 个资源，`payload_sha256` 核对一致（WP 根下 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`）。另以 `AGENTS.md` 为仓库规范。
- 读取范围：第 1 轮报告（`a5861879`）；`git diff 288ad8d2..bf4cba31 -- <subject>` 及 0.2 全文（363 行）；设计 D4 相关的修订记录行；第 2 轮 spec 报告的发现标题与关闭表（用于避免重复）。
- 对照代码核对（HEAD `8770d241`，与候选所述代码一致）：`segment_handoff.go:71/92/130/151/355`、`handoff.go:110/119`、`context.go:111/184`、`transcript.go:168`（`truncateRunes`）、`context.go:583`（`truncateMiddle`）、`internal/config/deferred.go:9-14`、`pkg/agentcore/tools/deferred_native.go:50-80`、`pkg/agentcore/tools/origin.go:20`、`native/ledger.go:12`（`redact` 的包路径）、`store/fts_test.go:482/591`、`store/fts_shrink_test.go:112`、`fork.go:75`、`subagent.go:67-70`；`renderPackage(` 的全部调用点；所有被改文件的行数（GR104）；0.2 全文的邮箱与盘符路径扫描。
- 运行：`idevstd script validate_document --kind plan <0.2 副本>` 结果 `ok:true, errors:[]`。日志在 WP 的 `tmp/review/suga-g6t1-plan-r2/`。没有运行 Go 测试。

## 验收标准

### 第 1 轮发现的关闭状态

| 发现 | 状态 | 依据 |
|---|---|---|
| PS1 validator sentinel | 已关闭 | L95 sentinel 行全部为 `none`，说明移到 L97 正文；validator 重跑 `ok:true` |
| PS2 文件归属 | 已关闭 | L58/L151 写明审批由 Meta 推导，只在 `approval_table_test.go` 与 `policy_table_test.go` 各加一行；`./internal/acpserver/...` 进了 L211 的联动命令；`fts_test.go`（L149）、chatui 两个测试（L153）、⑬ 的目标文件（L212 `native_tools_test.go`）、i18n 具体路径（L282）、`root.go:44/85`（L280）、`commands_test.go`（L281）都已补全。L246 “所有调用点都要改，包括测试”与 L233 “现有测试只追加，不改”看似冲突，实测全仓 `renderPackage(` 只有两个生产调用点，没有测试调用，不冲突 |
| PS3 锚点两份实现 | 已关闭 | `timelineAnchor` 已删；锚点只在 `handoffTimeline` 第 1 步（L238）从节点取 |
| PS4 留到实施时核实 | 已关闭 | L290 与 L212 定死“默认不延迟，ptye2e 直接调用；deferred 用例设 `tools.deferred_native: auto`”。`internal/config/deferred.go:9` 确认 unset 时不延迟，第 1 轮 PS4 中“默认经 tool_search 加载”的前提有误，0.2 的写法正确。Makefile 已从文件清单删去（L61） |
| PS5 Full 仪式与 Gate 披露 | 部分关闭 | 选 ①按 Full 走（L28、L39）：报告固定为每轴一个文件、覆盖写入；Gate 1（L339-342）补了设计未复核修订 R3-1/R3-2 的摘要和仪式成本，数字已核对（第 1 轮两份报告 151+173=324 行，计划 363 行）。ledger 推迟到“第 2 轮后生成”，且 L39 的评审预算与本轮实际不符，见 PS11 |
| PS6 memory 被拒 | 已关闭 | ① 素材加了“memory 写被治理拒绝”（L190），断言“被拒写不出节点”（L195）；可追溯性 D2 行（L351）写明 |
| PS7 授权措辞 | 已关闭 | L64 改为“执行请求（Gate 2）将覆盖以下动作”，与 Gate 2（L343）一致 |
| PS8 worktree 脚本与邮箱路径 | 已关闭 | L114 改为主机直接 `git -C inhere-tools/suga worktree add …`，带完整输出和 `worktree list` 核对；L319 合并用占位 `<合并说明的主机绝对路径>`，作者沿用主机 git 配置。全文扫描没有邮箱、盘符路径、`/d/work` 或用户目录 |

### 0.2 新内容的规则核对

| 规则 | 结果 |
|---|---|
| AGENTS.md 分层 | 已核对：`native/timeline.go` 用的 `redact` 是 `pkg/agentcore/redact`（同 `native/ledger.go:12`），`TimelineReader` 声明在 native 消费方，`timelineNode` 只在 `internal/personal` 内部，依赖方向是 internal → pkg；T1 仍跑 `TestLayering` 且不改表（L188） |
| GR104 | 已核对：被改文件最大仍是 `internal/wiring/runtime.go` 975 行，只加一行注册；`segment_handoff.go` 416 行，拆出 `recentRequestItems` 后增量很小；其余被改文件都在 740 行以下 |
| GR108 | 已核对：`Ledger.Timeline` 直接调 `BuildTimeline`（L178），注册只在 `runtime.go`/`manifest.go` 加行 |
| GR109 | 已核对：L249 `timelineNodes` 出错 `slog.Warn`，该节留空，注释写明理由 |
| GR110 | 已核对：`TestInspectTimeline` 走 `RunWithArgs`（L297） |
| SR2002/测试写法 | 已核对：L126 写明断言库与 `t.Run`；新子用例都落在具体测试文件（⑬ `native_tools_test.go`、⑮ `TestFTSSearchExcludesRetrievalToolTranscripts`，`fts_test.go:591`，夹具函数 `openLegacyLedger`、`t1NamedTool` 存在）。⑭ 的放置问题已由 spec 轴 PSF11 处理 |
| SR1403/SR1405 文件归属与重复实现 | `recentRequestItems`：已核对，选择逻辑原样移出、`recentRequests` 包一层（L235），同一逻辑只有一份；`request` 从函数内局部类型（`segment_handoff.go:151`）提到包级，包内其他同名只是局部变量和方法，可以编译。`timelineNode`：已核对，只是 `Seq` 加内嵌 `TimelineEntry`，单一 owner。`summaryTimeline` 不复用 `summaryLedger` 并写了理由（L185），已核对。`TimelineClock` 与 `timelineLine` 有重复实现风险，见 PS9、PS10 |
| SR1401/授权 | 已核对：0.2 对 D4 做了两处细化，与设计 0.5 的“自己按 seq 计算”“只从 `recentRequests` 抽出短请求判定”不同。计划没有静默改设计，在 Gate 1（L341）点名请用户认可，符合 SR1401 |
| SR1301 | 已核对（只看变化部分）：`--json` 的 `text` 也经 `redact.Clean`，文本与 JSON 各一条假 key 断言（L287、L297、RV14）；鉴权、注入、入参、资源归属与第 1 轮相同，没有变化 |
| SR1409/Gate 披露 | 部分：Gate 1 有成本数字和未复核修订摘要；ledger 时点与评审预算描述见 PS11 |
| 公开仓库 | 已核对：`origin = github.com/inhere/suga`，0.2 全文没有邮箱和主机路径 |

## 发现

### PS9 [LOW] `TimelineClock` 导出到公开包，但除 native 自身外没有写明的使用方；T2 的 `<HH:MM>` 没说用它

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L165 写“时间统一用包内的 `TimelineClock(t time.Time) string`”，名字是导出的，放在公开包 `pkg/agentcore/tools/native`。“包内”与“导出”矛盾，和第 1 轮 PS3 对 `timelineAnchor` 指出的问题相同。T2 的 `handoffTimeline` 第 7 步（L244）渲染 `- <HH:MM> <kind> <text>`，没有写用 `native.TimelineClock`；T3 的 CLI 用 `YYYY-MM-DD HH:MM`（L287），是另一种格式。仓库里已有同类的 `internal/chat/render.go:786` `clockTime`，以及 `deadline.go:133` 的 `Format("15:04")`。
- 同类穷尽: 0.2 新增的导出符号中，只有 `TimelineClock` 没有写明跨包使用方；`TimelineKinds()` 由 CLI 的未知 kind 报错使用（L288），`NewSessionTimelineTool` 由注册使用。
- 影响: 执行者在 T2 里很可能再写一次 `t.Local().Format("15:04")`，工具与交接包两处时间格式各有一份实现，并在 `pkg/agentcore` 公开接口上多出一个没有外部使用方的函数。不影响用户可见结果。
- 建议: 二选一。① T2 第 7 步写明用 `native.TimelineClock` 格式化时间，这样导出就有了跨包使用方，并把 L165 的“包内”删掉；② 改成不导出的 `timelineClock`，T2 自己格式化。

### PS10 [LOW] `timelineLine` 的按 rune 截断没有说明与同包 `truncateRunes` 的关系

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L175 新增 `timelineLine`：“按 rune 截断，截断处加 `…`”。同一个包里已有 `truncateRunes`（`internal/personal/transcript.go:168`，截到 `limit-1` 再加 `…`，总长等于 limit）和 `truncateMiddle`（`context.go:583`）。计划的口径是 ②“401 rune 截成 400 加 `…`”（总长 401），与 `truncateRunes` 差一个 rune，所以不能直接复用。但计划没有写明这一点，CAP 表也没有这一行。
- 同类穷尽: 0.2 新写的文本处理只有 `timelineLine` 一处；单行化部分包内没有现成函数（`oneLine` 在 `internal/cli` 与 `outschema`，不同包）。
- 影响: 执行者可能直接调用 `truncateRunes`，这样 ② 的断言就会失败而需要返工；也可能改 `truncateRunes` 的口径去迁就 ②，从而改变 transcript 的现有行为。
- 建议: 在 L175 加一句“不复用 `truncateRunes`（口径为总长等于 limit，与 ② 不同），也不改它”；或者把 ② 改成与 `truncateRunes` 一致（总长 400），然后直接复用。两种都要在 CAP 表加一行。

### PS11 [LOW] 评审预算描述与实际不符；ledger 推迟生成，与“进行中的 ledger 每轮随提交”不一致

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - L39 写“第 2 轮只复核 spec 轴；standards 轴第 1 轮 PASS，0.2 的修改对它属未复核修订”。实际上本轮已对 0.2 做 standards 轴复核。按规则，第 2 轮对应第 1 轮开放的 PSF1，开这一轮是合规的，但计划中的描述和 Gate 披露会因此失真。
  - L28、L39 写“`review-ledger.json`（第 2 轮后生成）”。Review Candidate Loop 规定进行中的 ledger（可以只有 1 轮）每轮随提交；第 1 轮的提交 `a5861879` 只有两份报告，没有 ledger。事后补写仍可回放：`a5861879` 是 `288ad8d2` 的后代、`bf4cba31` 的祖先，满足 `source_report_commit_oid` 的先后要求。但计划没有把这一处偏离当作偏离写出来。
- 同类穷尽: 治理仪式相关的问题只有这两点。PS5 其余部分（报告固定文件名、Gate 成本、设计未复核修订摘要）已经关闭。
- 影响: 批准者看到的 Gate 会认为 standards 轴没有复核 0.2，而且不知道 ledger 是补写的。不影响实施结果。
- 建议: 在下一个候选中把 L39 改为“第 2 轮两轴都复核”，Gate 1 加一句“ledger 在第 2 轮后按两轮报告补写，第 1 轮未随提交”。这属于 provenance 纠正，按 SR1103 不需要单独递增版本。

无 `CORE_BLOCKING`。

## 覆盖缺口与限制

- 只读候选 `bf4cba31`，代码事实只核对了 0.2 新增或改动的引用；没有运行实现或 Go 测试。
- PSF10–PSF14（RV12 写法、⑭ 的守卫断言、RV7 改动点、⑳ 夹具、T3 `-run`）属于 spec 轴，已在 `8770d241` 处理，本报告不复核。HEAD 上的 0.3 是 spec 轴之后的未复核修订，不在本轮范围内。
- WP 中存在未跟踪的 `docs/review/2026-11-30-session-timeline-plan/review-ledger.json`，不属于本候选，没有评审。
- 用户是否认可 Gate 1 列出的 D4 两处细化，需要在批准原话中核对，仓库里无法预先核实。

## 结论

PASS。没有开放的 `CORE_BLOCKING`。第 1 轮 PS1–PS4、PS6–PS8 已关闭，PS5 部分关闭（剩余部分并入 PS11）。0.2 新内容符合分层、GR104、GR108–GR110、测试写法与公开仓库要求，validator `ok:true`。新发现 PS9–PS11 都是 LOW 级 `CORE_CORRECTIVE`（`user_visible_effect: false`，不触发纠正确认轮），宜在提交人工计划 Gate 前顺带修正。

## 剩余风险与后续

- `internal/wiring/runtime.go` 975 行，下一个往里加注册的功能就会碰到 GR104（第 1 轮已提示）。
- 0.3 的 PSF10–PSF14 修订以及 PS9–PS11 的修正都是未复核修订，Gate 1 需要按“未复核修订”如实披露。
- 后续：作者处理 PS9–PS11（PS11 只是 provenance 纠正），提交 ledger，然后进入人工计划 Gate。

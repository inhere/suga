# 监督者流程设计 standards 评审

- 被评对象：`docs/design/2026-12-09-supervisor-flow-design.md`（Draft 0.1）
- 提交：cf99416d　轴：standards　轮次：1
- 规范依据：SR1101–SR1108、SR1401/1403/1405(.1)/1409/1410、GR104/108/109/110、SR2002/2004、design 合同、严谨规划核心；suga AGENTS.md（分层、三项目分工、验证）

## 合同逐项核对

| 必需内容 | 结果 |
|---|---|
| 思考模式、核心目标、scope freeze、review budget | 有；停止条件无独立声明，仅隐含在 budget 句（见 M-4） |
| 修订记录 / 背景与用户结果 / 名词 / 范围与非目标 | 齐全 |
| 受影响项目 | 缺（M-5） |
| 已确认事实与规则 ID | 有，但一条事实与代码不符（M-1），规则 ID 不全（M-4） |
| 总体方案、架构、代码组织、关键流程、安全数据运维回滚、决策、待确认、Gate | 齐全；代码组织对退出码写“实施时确定”（M-1） |
| 对中央规则偏离写规则 ID | 缺（M-2） |

## 发现

### M-1 CORE_BLOCKING（MISSING_FUNCTION）：方案 3 的“失败写 (failed)”与现有记录机制矛盾，用户结果 3 可能落空
- 证据：设计第 75、97、118 行称“`record` 在调用时记录”“工具失败时写 `(failed)`”“实施时按现有调用点确定”。实际 `internal/wiring/worker_changes.go:152-160` 的 `changesRegistry.ExecuteTool` 只在 `err == nil && !res.IsError` 之后才调用 `record`，注释明写“tool failed 的调用永不进入改动清单”。退出码在结果元数据 `exit_code`（`pkg/agentcore/tools/native/code_exec.go:409`）。设计未核实 shell 命令非 0 退出是否置 `IsError`。
- 影响：核对阶段最需要看的是失败命令；若非 0 退出置 `IsError`，该命令根本不在清单里，`(exit N)` 只会显示 0，父会话反而误判“验证通过”。`(failed)` 分支在现有结构下不可达。这是设计的验收（用户结果 3）依赖的核心事实，不能留给实施。
- 改法：先核实 shell 工具对非 0 退出的 `IsError` 语义，把结论写进“已确认事实”；方案 3 明确为：失败/非 0 的 shell 命令也进入清单并带 `(exit N)`，说明 `record` 改为在 `IsError` 分支之外记录 shell、或单独记录失败命令，同时保留“被拒绝的调用不入清单”；退出码取值来源写明为 `Metadata["exit_code"]`，缺失时写 `(exit ?)`。补一条“非 0 退出出现在清单”的验收用例（SR2002）。

### M-2 CORE_CORRECTIVE（user_visible_effect: true）：内置定义来源是新机制，证据不足，且未标注对 SR1405.1 / SR1410 的偏离
- 证据：方案 2 新增 `SourceBuiltin`、embed 目录、`agent ls` 标注。目前只有一个内置定义（`supervisor`），没有第二个已验证的复用用例（SR1405.1 要求至少两个，或用户明确要求平台化）。设计中用户判断只涉及“流程与分工”，没有要求“随二进制发布”。已有证据的失败边界（父会话重复探索，评测 16/22）由方案 1 的措辞即可对应；`supervisor` 正文能否改变模型行为没有任何证据（评测暂停，D3 只做一次抽查）。Q1-B 是零代码替代。设计没有写“偏离 SR1405/SR1410 及理由”。
- 改法：二选一并写进设计。(a) 本批只做方案 1、3，并把 `supervisor` 定义放 `.suga/agents/` 示例（Q1-B），内置来源列入 deferred，待抽查证明定义有效、或出现第二个内置定义再升级；(b) 保留 Q1-A，但在“决策”里引用用户的明确要求原话，写出偏离 SR1405.1 的规则 ID 与理由，并说明为何局部修复（方案 1 + 示例文件）不足。

### M-3 CORE_CORRECTIVE（user_visible_effect: false）：暴露度判定缺可核实事实，review budget 的收尾规则套错档
- 证据：第 23 行只写“公开 GitHub release 与 `v0.x` tag”，无渠道清单、无证据位置。可核实事实存在：远端 `github.com/inhere/suga`，tag 至 `v0.9.1`，`.github/workflows/release.yml`（`Tag-release`，tag 触发，`softprops/action-gh-release` 上传资产）。第 24 行“有 `CORE_BLOCKING` 时修订后一轮闭合确认，仍有阻断项交用户决定”是 SR1409 本机工具档的规则；Full（两轴 + ledger）按严谨规划核心的轮次规则（ledger 2.2.0：第 2 轮起须对应开放的阻断项，第 3 轮起需用户逐轮批准）。结论 Full 本身合理（公开 release、改动影响所有使用者的提示面，不能入本机工具档），但依据写得不完整。
- 改法：暴露度一行补三条事实（release.yml 与 tag 触发、远端仓库、最新 tag），并写“不入本机工具档：公开 release、无法证明无外部用户”；review budget 改为按 Full 的轮次规则，或删去闭合确认那半句。

### M-4 CORE_CORRECTIVE（user_visible_effect: false）：合同要求的停止条件与规则 ID 不全
- 证据：设计合同要求公开“停止条件”，文中无独立声明（仅 review budget 句）。“已确认事实与规范”第 76 行只列 SR1403、SR1405、SR1409、GR109、SR2002；GR110 只在 Gate 出现；方案 2 涉及的 SR1405.1、SR1410、`agent ls` 的 SR2004（CLI 结构参照）、GR104（`agent.go` 593 行、`def.go` 216 行，新增后仍应 <1000，无需拆分）和 GR108（装配层只装配，退出码改动在 `internal/wiring`）未引用。GR109 在本设计中没有可见的适用点（无写入错误路径）。
- 改法：在声明段加一行“停止条件：评审预算用尽 / 无开放 CORE_BLOCKING / 用户未批准 Q1–Q3 前不进计划”；规则 ID 按实际适用的补齐，去掉无关的 GR109，或写出其适用点。

### M-5 CORE_CORRECTIVE（user_visible_effect: true）：受影响项目与归属未写，方案 1 的影响面被低估
- 证据：合同要求写“受影响项目”。方案 1 改的是 `pkg/agentcore/tools/native/agent.go` 的工具描述，该包经 `pkg/sugasdk` 被 xhen 嵌入，所有宿主的模型提示面都会变（不只是 `suga chat`）。AGENTS.md 三项目分工：子 agent、工具执行属 suga，这点归属成立；但“委托语义（边界、报告）”按分工偏 xhen，设计应声明 supervisor 流程仅是 suga 引擎内的提示面，宿主侧的委托策略不在本设计范围。分层方面未发现违规：内置定义在 `internal/agentdef`，工具描述在 `pkg/agentcore/tools/native`，`pkg` 不依赖 `internal`，两者只通过 wiring 连接（已核对 `pkg` 中无 `agentdef` 引用）。
- 改法：范围节加“受影响项目：suga（含经 SDK 嵌入的 xhen，其工具表前缀缓存同样重建）”；写一句归属依据（AGENTS.md 三项目分工，suga=执行引擎/子 agent）；在代码组织里注明依赖方向由 `pkg/agentcore/layering_test.go` 守住，新增内置资源不得被 `pkg` 引用。发布说明的缓存重建提示对 xhen 也适用。

### M-6 SUGGESTION：待确认事项里 Q2 不是用户核心选择
- 证据：Q2（是否加退出码）推荐项显然为 A，且与用户结果 3 直接对应，SR1401 只要求问会实质改变结果的选择；Q3 与 Q1 才改变用户可见行为。
- 改法：Q2 并入“决策”（D4），保留 Q1、Q3；Q3 备选 B 说明“普通会话不变，则用户结果 2 不成立”。

## 结论
CORE_BLOCKING 1（M-1）；CORE_CORRECTIVE 4（M-2 user_visible_effect true，M-3 false，M-4 false，M-5 true）；SUGGESTION 1（M-6）。分层、非目标划分、暴露度档位结论（Full）本身无问题。

**BLOCKED**

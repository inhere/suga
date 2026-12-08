# 子 agent 价值评测设计：规范/治理轴评审

- 对象：`docs/design/2026-12-08-subagent-value-eval-design.md`（Draft 0.1）
- 提交：e37ac87d
- 轴：standards（规范/治理）
- 轮次：1
- 规范来源：IDEV-STD semantic payload（design-contract、design 模板 1.2.0、SR1101–SR1108、SR1401–SR1409、GR 系列、SR2004）、suga `AGENTS.md`、WP `workspace.md`

## 合同逐项核对

| 项 | 结果 |
|---|---|
| 模板头 template_id/version、状态 Draft 0.1 | 符合 |
| 思考模式、核心目标、scope freeze、review budget、停止条件 | 齐全，但 review budget 与暴露度档不一致（见 M-2） |
| 修订记录（版本/日期/作者/摘要） | 符合 |
| 背景与用户可见目标、名词、范围/非目标/受影响项目 | 符合 |
| 已确认事实与规则 ID | 有，但存在不可追溯或误引（M-3、M-4） |
| 总体方案、架构（含代码组织与参照）、关键流程（mermaid） | 符合；参照 `cachebucket.go` 合理 |
| 安全/数据/运维/回滚 | 有，但与暴露度声明相互矛盾（M-1） |
| 决策 D1–D3、待确认 Q1/Q2（均非核心，推荐项清楚）、Gate | 符合；Gate 明确“批准不授权实施与真实评测运行” |
| 事实/决策/提案/开放问题分节 | 区分清楚 |
| 分层、单一 owner | 只动 `scripts/eval`，不碰 `pkg/agentcore`，不新建抽象（D2 复用 stats 总量，合 SR1405）；未发现违反 |

## 发现

### M-1 CORE_CORRECTIVE（user_visible_effect: false）暴露度声明不符合 SR1409

证据：
- 文档“暴露度：”一段没有写 SR1409 要求的固定行“暴露度：本机工具档”，也没有逐条给出正向事实，不能判档。暴露度不明按 Full 处理。
- 仓库有 `.github/workflows/release.yml`（tag `v*` 触发）、远端 `github.com/inhere/suga`、大量 `v0.x` tag。SR1409 要求公开 release 须附事实记录（发布渠道、安装方式、为何没有已知外部用户的依据），“发过 tag 本身不构成高暴露”但需要事实。文档只举了 `Makefile` `MAIN_DIR` 证明运行器不进发布产物，这只覆盖“不进产物”，没覆盖渠道清单与安装命令。
- “不涉及凭据（只读 `--config-from` 目录）”与“只读配置与 `.env`”自相矛盾：`.env` 就是凭据，并且真实模型评测会把请求发往 provider。需改写为“不新增或改变对凭据的处理（沿用 `--config-from` 现有机制）；真实模型调用是评测运行器原有外部调用”，才满足“不新增或改变出机器动作 / Secret 处理”两条。
- `on-cheap` 可能切到另一个 provider（Q2 B 是 `command-code/...`）。须说明沿用 `--config-from` 已配好的 provider，不新增凭据。

改法：把“暴露度”段改写为一行“暴露度：本机工具档”，下列逐条正向事实：
1. 发布渠道与安装方式（列渠道与安装命令，写明 `scripts/eval` 不在 `build-all` 产物内，`go run` 仅维护者用）；
2. revert 即可恢复；
3. 不迁移持久数据（结果写 `tmp/eval/`，不入库）；
4. 不新增或改变 Secret/凭据处理；
5. 不新增出机器动作（模型调用为运行器原有）；
6. 不改变安全边界。
若无法为公开仓库写出“无已知外部用户”的事实依据，则如实写暴露度按 Full，并相应调整 M-2。

### M-2 CORE_CORRECTIVE（user_visible_effect: false）review budget 与暴露度档不一致，仪式反超

证据：文档写“一轮两轴（规格/可执行性、规范）评审；有 `CORE_BLOCKING` 时修订后一轮闭合确认；建 ledger”。SR1409 的本机工具档是一轮合并轴评审、不建 ledger、不定位 candidate；该轮有 `CORE_BLOCKING` 时修订后做一轮闭合确认，仍有则交用户。两轴加 ledger 是 Full 的仪式。设计只改一个评测运行器，按 SR1409 末句，仪式不得超过变更本体所需。

改法：二选一并写清。
- 若按 M-1 判定为本机工具档：review budget 改为“一轮合并轴评审，不建 ledger；有 `CORE_BLOCKING` 修订后一轮闭合确认；确认轮仍有阻断项交用户决定，决定记入修订记录并在 Gate 披露”。
- 若判为 Full：删除“本机”相关措辞，按 `planning-core-rigorous.md` 的 ledger 规则写预算，并在 Gate 披露仪式成本。
停止条件现有写法（第 2 轮仍有 `CORE_BLOCKING` 停下交给用户）可保留。

### M-3 CORE_CORRECTIVE（user_visible_effect: false）事实不可追溯或表述过度

证据：
1. “评测运行器已解析父会话 trace 的 model 事件（`scripts/eval/trace.go:9-35`，`traceCall`…）”。核对 `trace.go`：现只有 `firstMainCall`（取首个非 compact 的 ok model 事件）和 `providerFaultMs`；没有逐事件、按回合或按工具事件的解析。方案的“按回合解析、`turn_context`、`agent_calls`”全是新增工作，事实节应只陈述“已有字段读法与 `uncached()` 口径”，不要写成已解析。
2. “trace 的 `agent` 工具事件 attrs 含 `child_session_id`…事件带 `turn_id`（本期 T5 真实探测 `sg_gkohc7a2p1mo`）”。“T5”在本设计中没有定义（本仓库没有对应计划），该会话 ID 也没有可复核的落盘位置。仓库内能核实的只有 `internal/cli/subagent_test.go:171,414` 的 `child_session_id`。`model` 事件是否带 `turn_id`（`turn_context` 分回合所需）完全没有证据。
3. “改模型请求类工作先 1 轮预跑查 trace 再完整评测并中途抽查（工作区约定）”：`workspace.md` 与 suga `AGENTS.md` 都没有这条，来源是个人记忆。

改法：事实节改为“可核实事实（文件:行）”与“待计划阶段探测的假设”两栏；把 `turn_id`（含 model 事件）列入待探测项并指明落盘证据路径（例如放到 `docs/review/` 或设计附录）；“T5”删除或改成明确引用；第 3 条改标“用户/个人约定（记忆）”，或改引 SR1407“非平凡修改至少运行一个最小可执行检查”作为依据。

### M-4 CORE_CORRECTIVE（user_visible_effect: false）规则 ID 误引

证据：事实节写“GR110（真实入口验证）”。GR110 的原意是“每个 CLI 至少有一个测试经由真实命令分发覆盖参数与子命令解析”，不是通用的“真实入口验证”。设计既没按 GR110 的实际含义安排测试，也没说明偏离。`compare` 新增列属于 CLI 输出变化，GR110 与 suga `AGENTS.md`“新场景写完做反向验证”才是真正相关的条款。

改法：把 GR110 改成准确描述，并写明验证安排（新指标/新列至少一个经 `compare` 子命令分发的测试；反向验证）；真实模型验证的依据改引 suga `AGENTS.md`“涉及 provider 协议的改动，至少用一个真实 provider 跑一轮”。（这是对已引规则的校正，不引入新范围。）

### M-5 SUGGESTION 文件规模提醒

`scripts/eval/main.go` 现为 840 行，`AGENTS.md` 与 GR104 上限 1000 行。方案写“`main.go` 的结果结构与填充”，建议在“代码组织”写明新增的父/子指标解析放 `trace.go`（68 行）或新文件，`main.go` 只加字段与一次调用，避免触顶后再拆。

### M-6 SUGGESTION 占位与细节

- 报告文件名 `2026-12-xx-subagent-value-report.md` 含占位符，计划阶段定为真实日期即可。
- `multi-module-qa` 的固定提交“计划阶段定”可保留，但需在计划中列为必含项；“`answer_contains` 符号名在 ref 上核实”同理。
- 成本阈值“单次超 2M 提示 token 停下汇报”建议写明由谁判定、停在哪个 Gate，以便计划直接承接。

## 结论

CORE_BLOCKING：0。CORE_CORRECTIVE：4（M-1 至 M-4，均 user_visible_effect: false）。SUGGESTION：2（M-5、M-6）。

核心结构与合同必需内容齐全，范围冻结清楚，没有违反分层、单一 owner 或 SR1405；问题集中在暴露度与 review budget 的声明形式（M-1、M-2）以及事实/规则引用的可追溯性（M-3、M-4）。均为修订文字即可解决，不改变方案与用户结果。

PASS

# agent 定义文件设计 — 规范/治理评审（第 2 轮）

- 评审轴：Standards/Governance
- 轮次：2（确认轮，只核对第 1 轮发现与修订是否引入新 CORE_BLOCKING）
- 候选：191d5ff6（docs/design/2026-12-07-agent-definition-files-design.md，Draft 0.2）
- 结论：PASS（第 1 轮 M-1–M-8 均已处理；无新 CORE_BLOCKING；2 条 SUGGESTION）
- 方式：只读；`git diff d7e5ef59 191d5ff6`，规范依据同第 1 轮（design-contract、planning-core-rigorous、SR1403/1405/1409/1410、GR104/108/110、SR2003/2004、AGENTS.md）。行号按候选文件计。

## 第 1 轮发现核对

- M-1：基本解决。用途改为 Q1（:124），Q1–Q3 不再被决策预设；修订记录写明来由（:11）。余留见 M2-1。
- M-2：已解决。第一期只收窄、无放宽字段（:16,:44,:116）；`skills` 移入 deferred（:44）；ACP select 给出用户结果（:30）。符合 SR1410 最小充分。
- M-3：已解决。新包 `internal/agentdef`，`Resolve` 为纯函数（:78,:87），并写明不放 `pkg/agentcore` 的理由（SR2004）；wiring 只填 Options 与调用过滤（:88）。
- M-4：已解决。`Options.Agent` 与合并放新文件 `wiring/agent_options.go`，`runtime.go`（现 993 行）只加一行（:88,:118）。
- M-5：已解决。“受影响项目”段（:42）写明只改 suga、执行预设不承载人设、gofer 传 `--agent` 不复制解析、xhen/SDK deferred，符合三项目分工。
- M-6：已解决。tag `v0.63.0` 已核实存在（`git tag -l 'v0.63*'`），:17。
- M-7：已解决。背景改标“作者推断的用法”（:22）。
- M-8：已解决。命令改单数 `suga agent ls`（:27,:89），`--agent` 在 `NewPersonalCommand` 注册一次（:89），D6 含经 `app.Run` 的分发测试（GR110）。现有 cli 无 `agent` 顶层命令与 `--agent` 参数，不冲突。

## 合同完整性

模板头、版本 0.2、修订记录、思考模式/scope freeze/暴露度/review budget（:15-18）、受影响项目、事实、方案、架构、流程、安全回滚、决策、待确认、Gate（:128-130）齐全。review budget 改为“第 2 轮起只因上一轮开放的 CORE_BLOCKING 进行”与 planning-core-rigorous 一致。

## 发现

### M2-1 SUGGESTION / 事实与提案分开 — D2–D6 未标来源
- 证据：D1 标“用户 2026-12-07”（:115），D2–D6（:116-120）无来源；D2“第一期只收窄”实为第 1 轮 issue 评论所列“待用户定：安全边界”的答案，由评审建议转为决策。
- 修法：D2–D6 注明“作者提案（第 1 轮评审 S-1/M-2/M-3 要求），随本设计批准生效”，让用户批准时能区分已定与提议；保守方向无需另设 Q。
- user_visible_effect: false

### M2-2 SUGGESTION / 一致性 — 流程节对 Q3 的推荐写成了既定步骤
- 证据：:103“重新加载同名定义（取最新内容，见 Q3）”把 Q3 推荐 A 写入流程；若用户选 B 需改流程。另该句论断不准（见规格轴 S2-1）。
- 修法：写成“按 Q3：A 取最新内容；B 指纹变了先提示”。
- user_visible_effect: false

## 待确认事项评价

Q1（用途）、Q2（项目定义首次确认）、Q3（恢复时定义已改）都是用户应拍板的核心问题，推荐 A/A/A 都在只收窄前提下合理且最小；Q3 的推荐理由应按规格轴 S2-1 改写。第 1 轮指出的缺失问题（用途）已补为 Q1。

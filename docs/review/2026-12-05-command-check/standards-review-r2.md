# 命令检查设计 规范轴评审（第 2 轮，闭合轮）

- 评审对象：`docs/design/2026-12-05-command-check-design.md`（Draft 0.2，commit `fee3b2dc`）
- 轴：规范轴（中央规范 payload `tmp/idev-std/d/LakvNKiD28nV32AkkWJULg/payload.md`：SR11xx/SR14xx/GR1xx/SR2001–SR2004、设计合同、严谨规划核心；仓库 `AGENTS.md`）
- 轮次：2
- 结论：**PASS（无 `CORE_BLOCKING`）**。第 1 轮 N-1…N-8 全部闭合；S-1…S-4 闭合，S-5 未处理（仍为建议）。新发现 2 条 `CORE_CORRECTIVE`（均 `user_visible_effect: false`，按 ledger 2.2.0 不触发纠正确认轮），3 条 `SUGGESTION`。

## 第 1 轮闭合表

| ID | 是否闭合 | 证据 |
|---|---|---|
| N-1 验证要求 | 闭合 | 新增“验证（计划阶段细化）”（第 172–177 行）：单测矩阵含来源 × 阈值 × fail-open × 取消，写了反向验证；chat 询问路径用 `test/ptye2e` + `suga inspect trace --json` 断言 `command_check` 并加入 `make smoke-go`；注明 `fakellm_test.go` 先补 System One 端点（已核对该文件目前只有对话判断，第 852 行）；`run`/worker 单测 + 真实二进制冒烟；真实模型离线评测挂 Q4。ACP 已转 deferred，第 1 轮建议的 acpprobe 不再适用。不涉及 provider 协议，AGENTS.md 的真实 provider 条款不适用。细节缺口见 N2-S2 |
| N-2 决策与待确认混写 | 闭合 | 决策表只剩 D1、D2、D6–D9；原 D3–D5 改为“提议 P3–P5（待 Q1–Q3）”（第 190 行），与 Q1–Q3 一一对应 |
| N-3 预筛复用 | 闭合 | 名词与架构写明复用 `danger.go` 的 `splitCommands`/`commandName`（已核对 `danger.go:189`、`:430`），“不复制实现”；shell 语法“取自调用的 shell 参数，与危险删除拦截相同”（第 43 行）。导出方式遗留一个接口问题，见 N2-2 |
| N-4 代码组织 / GR108 / GR104 / SR2004 | 闭合 | 第 123–137 行：领域 `internal/cmdcheck`（新包，分层守卫固定）+ 装配 `internal/wiring/command_check.go`，参照 `originjudge` + `origin_guard.go`，声明与 SR2004 一致，故无需偏离说明；“装配层只做读报告 → 调领域 → 按入口问人或拒绝，判定规则都在 cmdcheck”满足 GR108；三处挂载点（主链、子 agent 链、`workerApprover` 放行出口 + `askLayer`）列全；`runtime.go` 988 行只改一行挂载（已核对 988 行），`worker_judge.go` 492、`subagent.go` 480 行余量充足 |
| N-5 证据源 | 闭合 | 统计给出脚本 `tmp/cmdcheck/stats*.py`（已核对存在 stats/stats2/stats3/peek）与两个 gofer job ID；T2 给出提交 `a9840364`、分支 `feat/nf`（已核对：`perf(decide): reuse the decision client …`，仅在 `feat/nf`）。原“3–4% 触发”改为表内 6.5% 可复核数字。“本批”仍未点名计划/issue，提交号已足以追溯，不再列问题 |
| N-6 替代关系 | 闭合 | 背景第 25 行给出路径与分支（`docs/b23-designs` 上存在，已核对状态行“暂停”），写明“替代该设计的命令检查部分”及方向相反的理由。旧文档标注“已被替代”的落点未写，见 N2-S3 |
| N-7 使用方影响 | 闭合 | 第 163–167 行：默认关闭各入口不变；开启后 gofer `run` job 受影响、ACP 与 xhen/SDK 不受影响；开关只读 suga 配置、SDK 无选项；CHANGELOG 说明、无需通知 gofer |
| N-8 样本数据处理 | 闭合 | 第 168 行：真实命令只放工作区 `tmp/`、送判断模型前脱敏、进库用例与示例全部占位改写；第 52 行注明统计输出不入库 |
| S-1 受保护键位置 | 闭合 | 第 78 行引用 `internal/config/protected_snapshot.go`（已核对 `protectedGeneration`/`protectedPatternSince`），改为“当前代际登记、不升代际”，范围第 5 项与架构一致 |
| S-2 Source 空串 / report 为 nil | 闭合 | 名词第 34 行写明空串视同规则放行、ctx 无报告时不复核 |
| S-3 ledger schema | 闭合 | review budget 写明 schema 2.2.0（但 ledger 文件尚未落盘，见 N2-S1） |
| S-4 用法文档路径 | 闭合 | 范围第 5 项：`docs/usage/command-check.md` 与 CHANGELOG |
| S-5 耗时口径 | 未闭合（建议） | 第 27 行仍写 0.6–0.9 秒，`internal/wiring/decision_judge.go:19` 注释为 0.6–1.8 秒；修订记录未说明。仍是建议，不阻断 |

修订记录核对：0.2 摘要如实反映了入口收窄、worker 用户请求、trust 不复核、预筛复用、受保护键、验证/替代/使用方/样本与 D3–D5 改提议；未提及 N-4 的挂载点与代码组织调整（仅措辞遗漏），也未提及新增的 `ApprovedByTrust` 注释修正（见 N2-1）。

## 新问题

### N2-1 CORE_CORRECTIVE 修正 `ApprovedByTrust` 注释未入范围与修订记录，属静默扩围

- 依据：SR1108（不得静默扩大范围）、SR1403.1（不顺带相邻改动）、SR1103；设计第 137 行；`pkg/agentcore/tools/approval.go:204-205`（注释“not emitted until the trust tier is wired in”，实际 `chat_approver.go:165/177`、`acpserver/policy.go:266/276` 已发出，注释确已过时）。
- 问题：0.1 没有这一项，0.2 在“架构”末尾加了一行，但“范围”五项与修订记录摘要都没有它；scope freeze 的非目标又写了“不改动现有规则……的行为”。改动本身只是注释、无行为影响，且与 D6（trust 不复核依赖 `trust` 来源已发出）相关，但当前写法读者无法看出它为何属于本设计。
- 建议（二选一，一句话即可）：在“范围”加一条并注明与 D6 的关联、在 0.2 修订摘要补上；或从本设计删除，实施时作为独立的注释修正处理。`user_visible_effect: false`。

### N2-2 CORE_CORRECTIVE 导出 `native` 分词入口是 `pkg/agentcore` 公开接口新增，与“接口不变”的使用方说明不一致，且形式未定

- 依据：设计合同“范围、非目标和受影响项目”与“明确决策”；SR1403；`AGENTS.md`（`pkg/agentcore` 为公开包，xhen 经公开包嵌入）；设计第 126 行与第 167 行。
- 问题：第 126 行写“`splitCommands`、`commandName` 改为导出或加一个导出包装”，留了两种形式；这会在已公开发布的 `pkg/agentcore/tools/native` 新增导出符号。第 167 行却写“接口不变”。新增只是加法、不破坏兼容，但它是 suga 公开 API 的变化，应在设计里定下来，而不是留到实施时二选一。
- 建议：选定一种（倾向只加一个最小导出包装，例如返回“子命令名 + token”的单一函数，保持 `shellSyntax` 等内部类型不外露），并在“使用方影响”改为“公开包仅新增一个导出函数，无破坏性变化”。`user_visible_effect: false`。

## 建议

- N2-S1（流程）：review budget 声明 ledger 在 `docs/review/2026-12-05-command-check/`，但该目录目前只有三份报告，没有 ledger 文件。Full 暴露度（SR1409）要求 ledger；请在人工计划 Gate 前补齐第 1、2 轮记录，并用 `validate_document.py --companion` 校验。这是评审流程产物，不需要改设计正文。
- N2-S2：验证一节可再补两句，均为 AGENTS.md 已有要求的落点：ptye2e 场景覆盖“允许 / 拒绝”两路，并对该场景本身做一次反向验证（目前反向验证只写在单测行）；预筛含 PowerShell/cmd 语法，Windows 侧经 gofer exec job 在主机跑 `go test ./...`。
- N2-S3：结论与 Gate 一节加一句“批准后在 10-20 设计（`docs/b23-designs` 分支）状态行标注命令检查部分已被本设计替代”，或说明该分支不再维护、不做标注。

其余新内容符合规范：决策（D1/D2/D6–D9）、提议（P3–P5）与待确认（Q1–Q4）已分开；Deferred（ACP、SDK）写明了原因、所需前提与触发条件（有真实需要时另开 issue）；“已知局限”把绕过面写成非目标边界而不是隐含承诺；全文 205 行，只引规则 ID，未复制中央规范正文（SR1101、SR1102）；模板首行、状态 `Draft 0.2`、设计合同各必需章节齐全，新增的“验证”节不破坏结构。

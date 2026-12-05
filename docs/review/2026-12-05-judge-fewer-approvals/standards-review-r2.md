# 评审：用判断模型减少不必要的审批（chat 记忆写入）— 规范轴第 2 轮

- 评审对象：`docs/design/2026-12-05-judge-fewer-approvals-design.md`（Draft 0.2，commit `2a909bb6`）
- 轴：规范轴（中央规范 payload、设计合同、严谨规划核心、design 模板 1.2.0、仓库 `AGENTS.md`）
- 轮次：2（闭合轮）
- 结论：PASS（无 `CORE_BLOCKING`）。第 1 轮 M-1、M-2、M-4、M-5、M-6 及 4 条建议已闭合；M-3 部分闭合，剩余部分并入新问题 M2-1（`CORE_CORRECTIVE`，`user_visible_effect: false`）。另有 3 条 `SUGGESTION`。按 ledger 2.2.0，本轮无开放 `CORE_BLOCKING`，满足设计里写的停止条件；M2-1 不改变用户可见结果，不需要纠正确认轮，修订后按“未复核修订”在 Gate 披露即可。

## 第 1 轮闭合表

| ID | 级别 | 0.2 处理 | 状态 |
|---|---|---|---|
| M-1 决策与待确认混写 | CORE_CORRECTIVE | 决策表只留 D1/D3/D4/D6；原 D2、D5 改为“提议（待用户确认）”P2/P5，分别对应 Q1/Q2（第 193–211 行） | 闭合 |
| M-2 用户决定缺可核对来源 | CORE_CORRECTIVE | issue `suag-5qb4` 2026-12-05 15:30 评论已记录用户原话（“只在 chat 里放宽，run 继续拒绝”及方向变更）；背景与非目标引用该评论；D1 理由区分了用户决定和 J-1 推出的 ACP/SDK 边界 | 闭合 |
| M-3 数字不自洽、证据源不精确 | CORE_CORRECTIVE | 已补脚本与 job id 的对应关系，口径改为“约 100 次”，12 月裁决合计改为 14。但按所引 job 输出复核，有几处仍然对不上，`trustMemoryConfirm` 和 `runtime.go` 仍缺路径 | 部分闭合，转 M2-1 |
| M-4 trace 落点与公开包影响 | CORE_CORRECTIVE | 改为独立事件 `memory_judge`，由 chat 确认器经 Runner 记录，明确不改 `pkg/agentcore/memory.Event`（第 110–113 行）；`Runner.RecordEvent` 已存在（`internal/personal/observe.go:611`） | 闭合 |
| M-5 判定规则留在装配层 | CORE_CORRECTIVE | 规则放进 `internal/originjudge/memory.go`（`MemoryGate`、`FromMemoryDecision`、材料组装），wiring 的 `judgeMemoryConfirm` 只负责装配；写明参照 `origin_guard.go`，符合 GR108/SR2004（第 124–133 行） | 闭合 |
| M-6 评测缺通过线、未复用评测器 | CORE_CORRECTIVE | 复用 `judgeeval` 方式（新 `memory_judge_eval_test.go` + `scripts/eval/memoryjudge/cases.json`）；入库用例全部用占位文本，真实样本只放 `tmp/` 并脱敏；通过线为反例放行 0、正常新增放行率 ≥60%，达不到不合入（第 187–190 行） | 闭合 |
| M-7 originjudge 职责扩大的理由 | SUGGESTION | 第 132 行写了不放 `internal/decide` 的理由，并说明包注释会同步修改 | 闭合 |
| M-8 受影响项目 | SUGGESTION | 第 37 行：仅 suga；gofer（run/ACP）与 xhen（SDK）不受影响 | 闭合（见 M2-3 的补充） |
| M-9 5s 超时来源 | SUGGESTION | 事实 5 和方案第 6 条注明复用 `decisionTimeout`（已核对：`internal/wiring/decision_judge.go:22`） | 闭合 |
| M-10 外部内容清单来源 | SUGGESTION | 名词节按来源列出：External 元信息、`external=true`、`memory.taint_tools`、`memory.taint_on_spill`（默认 `shell_exec`） | 闭合 |

另外核对了以下各项，都符合要求：
- 模板第一行、`Draft 0.2`、各章节齐全；
- 文档工作声明（RIGOROUS、scope freeze、DEFER_OR_REQUEST、review budget、停止条件）；
- 暴露度 Full（SR1409）；
- 修订记录 0.2 有一行语义变化摘要；
- 全文 222 行，没有复制中央规范正文（SR1101/SR1102）；
- GR104 写了“新代码全在新文件”；
- Deferred 三项（shell 复核、不可信会话粒度、`replace` 判断）清楚，并写了前提。

## 新内容的范围检查

以下新增内容都能追溯到第 1 轮的 J/M 项或验收要求，文档里也明写了，不属于静默扩大（SR1108）：
- **`memory_judge` 事件**：在“范围”第 4 条写明，来自 J-6/M-4，属于 `AGENTS.md` 要求的“记忆询问写进 trace 并自动检查”。
- **`originjudge` 包注释改动**：在“架构”写明，来自 M-5/M-7。
- **评测器与用例文件**：在“验证”写明，来自 M-6。
- **“具体绑定点在计划阶段核实”**：属于实现细节延后，不是核心行为未决，可以接受。

## 新问题

### M2-1 CORE_CORRECTIVE 统计数字仍与所引 job 输出对不上，部分数字没有来源（承接 M-3）

- 依据：设计合同“已确认事实和证据源”；SR1413。
- 复核方法：只读 `gofer job logs`，查看文档所引的四个 job。
- 发现：
  - **事实 4“12 月 1–4 日 chat 中裁决 14 次，放行 7、问人 2、拒绝 1、出错 4”**：`job-20261205-232544-7cbdfd4d`（`origin_recent.py`）里，12-01 至 12-04 的 chat 行共 19 条：allow 11、ask 2、deny 2、error 4。
  - **事实 2 的 shell 危险分项**：`job-20261205-232509-4f3390f4`（`danger64.py`）里，用户回答的有 64 条：origin_copy 10 月 13 + 11 月 46 + 12 月 3 = 62，var_path 2。文档写成“照抄 59、变量路径删除 2、其他 3”，12 月的 3 次照抄被归进了“其他”。
  - **事实 4“11 月判定出错 59 次”**：同一 job 里 11 月 origin_copy 共 47 条，59 是 10、11 两个月用户回答的合计。另外，该输出没有“出错”这个字段，无法从中复核。
  - **事实 3“2,000 个会话中 833 个带 `tainted_at`”**：四个 job 的输出和 `tmp/cmdcheck/` 下的脚本都没有这项统计，没有来源。
  - **事实 1“等待均不到 1 秒”**：`job-20261205-232447-0806ab3d` 里，ACP gofer 工具审批 wait<1s 有 600 条，另有 13 条 ≥1s。“均”说过头了。
  - **代码路径**：`runtime.go` 仍未写 `internal/wiring/`；`trustMemoryConfirm` 未注明在 `internal/wiring/approval_mode.go:80`。
- 影响：不改变方案或决策。Q2“库中提示全部来自旧对话模型裁决”仍然成立，因为这些记录都早于 v0.63.0。但复核者照着引用的证据得不到文中的数字。
- 建议：按 job 输出修正上述数字，或写明口径（例如“仅计 shell_exec”“10–11 月”）；给事实 3 补上脚本和 job id，或标为未复核；补全两处代码路径。只改事实陈述，不需要新开评审轮次。

### M2-2 SUGGESTION 0.2 修订摘要漏了几项语义变化

- 依据：SR1103（重大决策必须留痕）。
- 说明：0.2 摘要列了 J-1/J-2/J-3/J-4/J-5/J-6/J-7/J-8/J-12 和 M 项，但下面这些也是语义变化，没有写进摘要：
  - 非终端时不因判断放宽（J-10，属于安全边界取舍）；
  - 回合取消直接返回、不再询问（J-13）；
  - 改用 `FindIgnoringURLs`，用户允许过的片段也算命中（J-9）；
  - 回滚时说明旧版本读到 `judge` 会启动失败（J-11）。
- 建议：摘要末尾补一句“J-9、J-10、J-11、J-13 纳入”。

### M2-3 SUGGESTION 配置同步点漏了面向 gofer 的用法文档

- 依据：设计合同“受影响项目”；与规格轴 J-11 一致。
- 说明：
  - “范围”第 1 条的同步清单还缺：
    - `docs/usage/gofer-personal-agent.md:194`（列出了 `ask`/`deny`/`allow` 三个值）；
    - `internal/config/settings_registry_desc.go:147`；
    - `suga inspect manifest`（`internal/wiring/manifest.go`）。
  - gofer 的行为确实不变，但它的用法文档要同步新值。
- 建议：把这几处补进同步清单。

### M2-4 SUGGESTION 用户的“三项”与本设计“一项”的对应关系可以写得更直接

- 依据：设计合同“将设计追溯到用户端到端结果”；SR1402。
- 说明：用户原话要求“方向按上面三项新写设计”（写记忆、抄 fetch 内容、执行命令）。设计收敛为一项，另外两项的处理分散在几处：
  - 事实 2 显示，“执行命令常弹”大多是照抄提示；
  - Q2 是外部来源裁决先观察；
  - shell 复核列在 Deferred。
  - issue 评论里提到的“gofer 只读工具一项未纳入”在设计里没有出现。
- 授权上没有问题：收窄已经作为 Q2 交用户确认。
- 建议：在背景或 Q2 里用一句话写明：三项中后两项的提示多数是照抄提示，本期由 Q2 统一处理；gofer 只读工具因为 ACP 自动应答而没有收益，不纳入。

<!-- template_id: review; template_version: 1.2.0 -->
# suga kdv1 子 agent 指定模型实施计划 Standards/Governance 评审（第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `8f73bdcd`；subject `docs/plans/2026-11-29-agent-model-param-plan.md`
- 修订版本: Draft 0.1（实施已批准设计 `docs/design/2026-11-29-agent-model-param-design.md` Draft 0.3，批准提交 `e73a8eda`）
- 评审者: 独立 Standards/Governance 轴评审者（只读、REPORT_ONLY；未参与计划撰写）
- 日期: 2026-11-29
- 排除项: Spec/Executability 轴（任务内签名是否可实现、用例设计是否充分等只在影响治理或安全时提及）；不评审设计本身

## 输入与方法

- 完整读取：semantic payload `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`（review 合同、规则）与 `tmp/idev-std/d/L1pSw4v7EitW46DpcPDbLQ/payload.md`（plan 合同、plan-closure、模板）；`AGENTS.md`；candidate 中计划全文（160 行）与设计全文（123 行）。
- 核对代码事实：计划引用的符号与行号（`agent.go:179`、`runtime.go:558`、`manifest.go:614`、`configuredModelOptions`、`tasks.Reporter.Label`、`chatTaskLine` 的 `termtext.Clean`、`TestRunWithSubAgent` 经 `RunPersonalCLI(ctx, "run", ...)`）；改动文件行数（GR104）；测试文件断言库（SR2002）；`tmp/xhen-p1/wt-repo.ps1` 存在。
- 运行：`idevstd script validate_document --kind plan <plan>` → `ok: true`；`--companion docs/review/2026-11-29-agent-model-param/review-ledger.json` → `ok: true`，`ceremony: rounds=1, report_lines=170, subject_lines=102`。日志在 `tmp/review/suga-kdv1-plan/r1-standards-validate.log`。

## 验收标准

### plan-contract 必需项

| 项 | 结果 | 依据 |
|---|---|---|
| 严谨声明（模式、核心目标、scope freeze、budget、停止条件） | 已核对 | 计划 L14–19 |
| Capability Discovery 三表 | 已核对 | L41–61：三个固定 heading 与列名；CAP-01..03 唯一；`NONE` sentinel；validator 通过 |
| 唯一 host 声明 | 已核对 | L33 仅一处 `host_or_non_offline_action=REQUIRED`，列出主机 worktree/合并、模型调用（费用）、Windows 测试 |
| baseline | 已核对 | L67：Git root、branch、HEAD `e73a8eda`、status 为空、worktree 列表、expected symbols；声明实施开始时重记 |
| 前置与 fail-closed | 已核对 | L65–75：执行环境、任务书约束、反向验证需可编译、build/focused/反向不符即停、遇他人改动即停 |
| 波次 | 已核对 | L77–83 W1→W3 与任务依赖一致 |
| 每任务五字段 | 已核对 | T1/T2/T3 均含文件、动作、验证、完成标准、依赖；命令写明运行目录（worktree 根） |
| 回滚 | 已核对 | L127–134：任务提交为恢复点，合并后 revert，记录合并前 HEAD |
| 人工 Gate：执行者由用户指定、仪式成本数字 | 已核对（附注） | L138：执行者为建议、由用户在批准时指定；成本列出 1 轮、报告 170 行、ledger 251 行、设计 123 行、计划 160 行。附注：validator `ceremony.subject_lines` 为 102（评审时的设计 candidate），计划写的是当前 123 行；不影响 Gate，可在批准请求中顺带写 validator 原值 |
| 可追溯性 | 已核对 | L142–154：D1–D10 与 GR110、全量逐行映射到任务和用例；D7/D8/D10 无代码，理由明确 |
| 完成 Gate | 已核对 | L156–160：完成条件、≤8 行总结、retrospective 判定、剩余项 |

### 规则

| 规则 | 结果 |
|---|---|
| SR1301 | 鉴权：不改认证/授权；凭据按 provider 各自读取，T2 断言子请求 `Authorization` 为第二 provider 的 key——已核对。注入：`model` 去空白后对启动时 map 精确查找，不进命令或 SQL；`:tasks` 显示经 `termtext.Clean`——已核对。秘密：meta/trace/Label/页脚只记 `<provider>/<model>` ref，不含 key——已核对。入参校验：enum + 精确匹配 + fork 拒绝，均在 `Scope()` 前——已核对。资源归属：只能选已配置的 provider，不适用越权访问他人资源——不适用 |
| SR1403 | 已核对：CAP 表按复用/owner 扩展选择，无新 Module、无新配置键；无多余机制 |
| SR1407 | 已核对：任务内为 focused `-run` 命令，包级/全量（`-race ./...`、staticcheck、Windows）只在 T3 跑一次 |
| SR1409 | 已核对：设计 D10 定 Full（公开仓库、对外 release，无低暴露依据），计划沿用两轴；未降档 |
| GR104 | 已核对：改动文件最大为 `internal/wiring/runtime.go` 974 行，计划只加构造参数与一行 `SetModels`，余量小但不越线；任务书约束写明遵守 GR104 |
| GR107 | 不适用：不动 `cmd/*/main.go` |
| GR108 | 已核对：`runtime.go`、`manifest.go` 只加连线（传 `modelSpecs`、`SetModels`）；模型选择逻辑放在既有子 agent owner `subagent.go` 的 `childModels`，与设计“代码组织”一致 |
| GR109 | 已核对：新增 `r.Label(...)` 的签名 `Label(name, value string)` 无返回值，无吞错误；未见新的 `_ =` 写入 |
| GR110 | 已核对：T2 扩展 `TestRunWithSubAgent`，经 `RunPersonalCLI(ctx, "run", ...)` 真实分发 |
| SR2002 | 已核对：任务书写明 `github.com/gookit/goutil/x/assert` 与 `t.Run`；所有被改测试文件已在用该库 |
| SR2004 | 不适用：不新建 CLI |

### 范围

未发现超出设计的任务。README 与 CHANGELOG 不在设计正文中，但属于常规交付，且 CHANGELOG 用于披露设计“结论”一节列出的用户可见差异，不新增机制；staticcheck 与 Windows 全量属于既有验证面。

### 与设计的偏离

| 偏离 | 是否登记 |
|---|---|
| 不做真实 provider 复现 | 已登记（T3 L121，理由与设计“验证/真实 provider：不需要”一致）；交付披露缺失，见 PKS2 |
| 不跑 ptye2e | 已登记（T3 L118，理由：不改 chat 输入/提示符/确认/渲染）；`:tasks` 行文本由 `chatTaskLine` 单测覆盖，不属于需人工验证的交互行为，理由成立 |
| 裸 fallback 不改绑只做单测 | 未登记，见 PKS1 |

## 发现

### PKS1 [MEDIUM] “裸 fallback 未改绑”从接线测试移到单测未登记偏离，且 `agents.model` 路径与 compact 无断言

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 设计 L103 要求 `TestRunWithSubAgent` 跨 provider 场景断言“裸 fallback 引用未改绑”；计划 T2 L106/L108 的 GR110 断言只有端点、key、`model` 字段、页脚、trace，无 fallback 项；该断言只在 T1 ⑦（L94，`childModels` 单测，且只测 per-call `other/m1`）。T3 L121 写“设计‘验证’同结论”，可追溯性 D5 行（L150）也未注明这一移位。设计“结论”L119 把“`agents.model` 指向另一 provider 时裸 fallback 不再改绑”列为现有用户可见的行为差异，计划风险 L133 只写入 CHANGELOG，没有任何用例覆盖 `agents.model` 路径；目标 2“fallback/compact 与父 runtime 相同”中 compact 也无断言。R4（L94）只回退 per-call 路径，回退 `agents.model` 路径不会被发现。
- 同类穷尽: 候选中“设计验证项被移位或收窄”只此一处；其余设计验证项（native 单测、wiring 优先级、接线、反向）均已一一对应 T1 ①–⑨、T2 与 R1/R3。
- 影响: 不阻断——T1 动作已写死“`rs` 按 `s.mainModel` 加载”，实现唯一，且 per-call 路径有 ⑦ + R4 兜底。但这是对已批准设计验证条款的未登记收窄；另外，现有配置用户受影响的那条路径（`agents.model` 跨 provider）没有回归保护。
- 建议: T1 ⑦ 增加子场景：`agents.model: other/m1`、不传 per-call，断言 `Fallbacks[0].Ref()=="openai/gpt-4o-mini"`，并断言 compact 与父 runtime 相同；R4 补一条回退 `agents.model` 路径的变体。在 T3 L121 或可追溯性 D5 行注明：设计要求的“fallback 未改绑”由 T1 ⑦ 单测承担，GR110 接线测试不断言此项，以及理由。

### PKS2 [LOW] 不做真实复现缺少 UNVERIFIED_REAL_ENV 交付披露

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 计划模板任务注释（payload L798）要求：触及真实边界且以 mock 替代对端时，另列 real-env 验证或写 `UNVERIFIED_REAL_ENV` 披露；T2 GR110 用 httptest 替代两个 provider（L106）。T3 L121 只写“真实复现：不做”及理由；完成 Gate（L158–159）与 issue 评论要求中没有写明“未经真实模型验证”。AGENTS.md L34 也要求做不到时在交付说明中写明。
- 同类穷尽: 候选中以 mock 替代真实对端的只有 T2 GR110 一处（T1 用假 `SubAgents` 和配置，不触及网络）。
- 影响: 结论本身成立（协议路径不变）；缺的是交付时的如实披露，用户在 issue 或完成总结里可能把 httptest 接线当作真实 provider 已验证。
- 建议: 完成 Gate 增加一句：issue `suga-kdv1` 评论与完成总结写明 `UNVERIFIED_REAL_ENV`：跨 provider 只经 httptest 验证，未经真实模型验证（理由同 T3）。

无 `CORE_BLOCKING`。

## 覆盖缺口与限制

- 只读 candidate `8f73bdcd`，未运行任何实现或测试；代码事实只核对了计划引用的符号和行号。
- `ModelOption` 无 `Ref()` 方法（`runtime.go:148`），计划 L93 写“modelOptions 的 Ref() 列表”，实施时需用 `Provider+"/"+Model` 或 `modelSpecs` 的 key 拼出；这属于 Spec 轴的实现细节，不影响治理结论，供另一轴参考。
- 本轮计划评审的报告与 ledger 落点（Full 档按 Review Candidate Loop 应为 `docs/review/<subject>/`）未在计划声明中写明；属于编排侧事项，不计入 finding。

## 结论

PASS。无 `CORE_BLOCKING`；plan-contract 必需项齐全，validator 通过；指定规则均已核对或不适用；无超出设计范围的任务。PKS1、PKS2 为 `CORE_CORRECTIVE`（均为 `user_visible_effect: false`，不触发纠正确认轮），按规则应在计划批准前修正，或作为未复核修订在 Gate 上披露。

## 剩余风险与后续

- `runtime.go` 已 974 行，后续任务再往里加内容就会触及 GR104；本次改动量不越线。
- 主线并发（其他会话提交 tracker）由 T3 rebase 后全量兜底。
- 后续：作者按 PKS1/PKS2 修订计划（语义变化，0.1→0.2），并在人工计划 Gate 上列出仪式成本（含本轮计划评审报告的行数）。

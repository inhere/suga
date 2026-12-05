# 评审：用判断模型减少不必要的审批（chat 记忆写入）— 规范轴

- 评审对象：`docs/design/2026-12-05-judge-fewer-approvals-design.md`（Draft 0.1，commit `d1d7f19c`）
- 轴：规范轴（中央规范、设计合同、严谨规划核心、模板、仓库 `AGENTS.md`）
- 轮次：1
- 结论：PASS（无 `CORE_BLOCKING`）；6 条 `CORE_CORRECTIVE`、4 条 `SUGGESTION`，建议修订后进入第 2 轮或按 ledger 2.2.0 规则闭合

## 已核对且符合的部分

- 模板：保留 `template_id: design; template_version: 1.2.0`，状态写法 `Draft 0.1`，章节齐全（修订记录、背景与目标、名词、范围与非目标、已确认事实、总体方案、架构、关键流程、安全数据运维回滚、决策、待确认、结论与 Gate），另加“验证”一节不冲突。
- 文档工作声明（SR1108、SR1408）：思考模式 RIGOROUS、核心目标、scope freeze、非目标、`expansion_policy: DEFER_OR_REQUEST`、review budget、停止条件齐全；停止条件与 ledger 2.2.0 轮次规则一致。
- 暴露度（SR1409）：定为 Full，依据“放宽已发布的确认门（受保护键 `memory.write_tainted`，`settings_registry.go:286` `Protected: true`）”与公开 tag `v0.63.0`（已核对存在，2026-12-05）。改变安全边界不能入本机工具档，两轴独立评审 + ledger 与暴露度匹配。
- 范围收敛：从“减少审批”收敛到 chat 记忆写入一项，外部来源裁决只观察（D5）、shell 命令复核指向待定设计，未见静默扩大；`remove` 一律询问属收窄。
- 代码事实抽查属实：`memoryTaintedConfirm`（`internal/wiring/memory_runtime.go:132`）、`runtime.go:312/332` 的 `newChatMemoryConfirmer` 与 `trustMemoryConfirm`、`memory.Op` 字段（`pkg/agentcore/memory/types.go:151`）、`ExternalOrigin.Find`（`pkg/agentcore/tools/origin.go:135`）、`api.TurnPromptFrom`（`origin_guard.go:164`）、`tainted_by` 元数据（`internal/personal/taint.go:16`）、`tauAllow = 0.8`、`fakellm_test.go` 尚无 System One 端点。
- SR1405：新增配置值 `judge` 有用户明确要求与会话库统计支撑；不新增阈值（复用 `tauAllow`），无无证据抽象。
- 验证安排基本对齐 `AGENTS.md`：ptye2e 新场景 + `suga inspect trace --json` + 场景反向验证 + 加入 `make smoke-go`；Windows 经 gofer exec job；ACP 行为不变故无需 acpprobe。
- SR1101/SR1102：未复制中央规范正文，规则只引编号；全文 161 行，表达紧凑。

## 问题

### M-1 CORE_CORRECTIVE 决策与待确认混写

- 依据：设计合同“明确决策和未决问题”“区分已确认事实、决策、提案和开放问题”；SR1106。
- 问题：D2“新增配置值 `judge`，默认仍为 `ask`”与 Q1“还是直接把默认改为 `judge`”是同一问题；D5“外部来源裁决本期只观察”与 Q2“先观察一周再定”也是同一问题。待用户确认的事项被写成了决策。
- 建议：用户确认前，D2、D5 标为“提议（待 Q1/Q2）”，或从决策表移出、只在待确认里保留当前倾向；确认后再转为决策并记入修订记录。

### M-2 CORE_CORRECTIVE 用户决定缺可核对来源

- 依据：设计合同“已确认事实和证据源”；SR1411/SR1412（批准与授权证据须可追溯）。
- 问题：D1“只改 chat，run 继续拒绝”与“改变方向、本期改做本设计”只写“用户 2026-12-05 决定”，没有原话或可核对引用；issue `suag-5qb4` 的最后一条评论（2026-12-05 13:54）仍写“只做命令检查”，没有方向变更与 run 决定的记录。run 继续拒绝是本设计最关键的边界之一。
- 建议：在背景或 D1 理由里写用户原话（或可核对的会话/issue 评论引用）；并在 `suag-5qb4` 补一条评论记录方向变更与本设计路径（tracker 动作，不属本文档修订）。

### M-3 CORE_CORRECTIVE 事实数字不自洽、证据源不精确

- 依据：设计合同“已确认事实和证据源”；SR1413。
- 问题：
  - 事实 1：“共约 90 次”，但分项 64 + 20（+3 被拒）+ 13 已达 97–100，另有“其余零散”。
  - 事实 3：“22 次里放行 13、问 3、出错 4”合计 20，缺 2 次去向。
  - 统计来源只写 `tmp/cmdcheck/*.py`，该目录有 11 个脚本，未指明哪个脚本产出哪组数字，也没有像同日 command-check 设计那样给出主机 job id，复核者无法重现。
  - 代码事实部分缺路径：`runtime.go`、`memory.Op`、`trustMemoryConfirm`（实际在 `internal/wiring/approval_mode.go`）。
- 建议：核对并修正两处合计（或写明口径，如“约 90 次为去重后会话内审批”）；逐项写出脚本名与 job id；代码事实补全相对路径。

### M-4 CORE_CORRECTIVE 代码组织缺 trace 落点与公开包影响

- 依据：模板“代码组织”注释（入口、领域、装配各在哪个包）；`AGENTS.md` 分层（`pkg/agentcore` 不依赖 `internal/*`，且是 xhen 经 SDK 使用的公开包）。
- 问题：范围第 4 条与总体方案第 6 条要在“记忆写入事件”加 `judge`、`judge_p`、`judge_ms`。该事件由 `pkg/agentcore/memory.Governed` 构造（`memory.Event`，`governed.go:42`，字段固定），经 `memoryHost.observe` → `personal.Runner.RecordMemoryEvent` 写入；而 `Policy.Confirm` 只返回 `error`，判断结论无处回传。“架构”一节只列 `internal/originjudge`、`internal/wiring`、`internal/config`，没有说明结论如何到达 trace，也没有说明是否改动公开包的 `memory.Event`/`Policy`（若改即是公开 Interface 变化，需写使用方影响）。
- 建议：在“代码组织”写明 trace 字段的传递路径（例如 wiring 经 ctx 携带、由 `personal` 写入，或扩展 `memory.Event`），并写明是否触及 `pkg/agentcore`；若触及，补使用方影响（SDK/xhen）。

### M-5 CORE_CORRECTIVE 判定规则留在装配层，未写偏离理由

- 依据：GR108（装配只装配）；SR2004（偏离须在“代码组织”中写理由）。
- 问题：`judgeMemoryConfirm` 放在 `internal/wiring`，内含 remove 一律询问、逐字照抄则跳过判断、判断结论到“写入/询问”的映射等业务规则。`internal/wiring/decision_judge.go` 文件头自述“only assembles; the question, the answer validation and the mapping live in stalljudge / originjudge”。设计以 `origin_guard.go` 为参照，但没有说明这些规则为何不下沉到领域包，同日 command-check 设计第 1 轮规范轴（N-4）提过同类问题。
- 建议：把“是否需要判断、结论如何映射”写成领域包的纯函数（如 `originjudge` 内的 memory 判定入口），wiring 只装 judge、origin、ask 三个依赖并调用；或在“代码组织”写明保留在 wiring 的理由与边界。

### M-6 CORE_CORRECTIVE 真实模型评测缺验收线，未复用现有评测器

- 依据：`AGENTS.md`“验证”；SR1403（复用优先）；SR1410（冻结验收）；suga 为公开仓库的数据边界。
- 问题：离线评测只写“看放行率与反例拦截率”，没有通过线，也没写评测结果是否作为合入前提，放宽安全门的改动缺少可判定的验收。评测方式没有复用已有的 `judgeeval` 评测器（`internal/wiring/origin_judge_eval_test.go`、`scripts/eval/originjudge/cases.json`，见 `docs/design/2026-12-04-decision-judge-design.md`），有另起一套的风险。样本处理只写真实样本放 `tmp/`，没写入库用例必须是占位文本（无主机名、用户目录、业务名、口令）。
- 建议：写明验收线（例如反例拦截率 100% 或不低于某值、真实样本放行率不低于某值、答复不可识别计为失败）及未达标时的处理；评测沿用 `judgeeval` 构建标签与 cases.json 形式；写明入库用例全部为占位改写，真实样本只在工作区 `tmp/`。

## 建议

### M-7 SUGGESTION `internal/originjudge` 职责扩大需一句理由

- 依据：SR1403。
- 说明：`originjudge` 包注释界定为“触发外部来源筛查的工具调用”的判定；记忆写入不是工具调用命中，问题、材料都不同。放进来可复用 `requestText`、`truncate`、`tauAllow`（均未导出），理由成立；但同仓库已有通用判定领域 `internal/decide`（问题构建、脱敏、校验、映射），设计未说明为何不用它或新建小包。建议在“代码组织”补一句取舍，并在计划里列出更新包注释。

### M-8 SUGGESTION 补一行受影响项目

- 依据：设计合同“范围、非目标和受影响项目”。
- 说明：非目标已隐含 run/ACP/SDK 不变；建议明写：gofer（经 `run`、ACP 派活）与 xhen（SDK）行为不变，仅 suga chat 用户在显式设置 `judge` 后受影响。

### M-9 SUGGESTION 注明 5s 超时来源

- 说明：关键流程“判断模型（≤5s）”实为复用 `decisionTimeout`（`internal/wiring/decision_judge.go`），建议注明复用，避免被读成新配置值（SR1405）。

### M-10 SUGGESTION 名词“不可信会话”的外部内容清单注明来源

- 说明：清单（含“被转存到文件的 shell 输出”）对应 `memory.taint_tools`、`memory.taint_on_spill` 配置；建议注明出处与“按默认配置”，避免读者误以为固定不变。

# 命令检查设计 规范轴评审（第 1 轮）

- 评审对象：`docs/design/2026-12-05-command-check-design.md`（Draft 0.1，commit `602d1c52`）
- 轴：规范轴（中央规范 SR11xx/SR14xx/GR1xx/SR2001–SR2004、设计合同、严谨规划核心、仓库 `AGENTS.md`）
- 结论：**PASS（无 `CORE_BLOCKING`）**，有 8 条 `CORE_CORRECTIVE`、5 条 `SUGGESTION`，建议在 0.2 一并处理

## 已核对且符合的部分

- 模板与状态：首行 `template_id: design; template_version: 1.2.0`，状态 `Draft 0.1 / 待人工计划批准`，修订记录齐全（SR1103）。
- 文档工作声明：思考模式、核心目标、scope freeze、非目标、`expansion_policy`、review budget、停止条件都已写（SR1108、设计合同）。
- 暴露度：定为 Full，依据可核实——`git tag` 有 `v0.63.0`，三项目分工见 `AGENTS.md:15-27`；本设计新增执行前拒绝门，属 SR1409 的“改变安全边界”，不能入本机工具档。两轴独立评审 + ledger、封顶两轮、两轮后仍有阻断交用户决定，与 SR1409 及严谨规划核心一致。
- 结论与 Gate：写明“批准设计不授权实施”，不越权。
- 简洁性：154 行，规范只引 ID（第 67 行），没有复制中央规则正文（SR1101、SR1102）。
- 判断模型阈值写常量、不开放配置，引 SR1405 理由充分（D7）。
- 引用的代码事实已逐一核对存在：`Approval.ExecuteTool` 与 `onApproved`（`pkg/agentcore/tools/approval.go:136-174`）、`ApprovalReport.Source/Answered`（同文件 `:215`、`:234`）、`decisionJudge.ask` 5 秒超时（`internal/wiring/decision_judge.go:22`、`:68`）、`api.TurnPromptFrom`（`origin_guard.go:164`）、`redact.Secrets`。

## 问题

### N-1 CORE_CORRECTIVE 缺验证要求

- 依据：`AGENTS.md:32-35`；参照 `docs/design/2026-11-10-trust-mode-origin-judge-read-deny-design.md:260-268`（“验证要求（计划中落实）”）。
- 问题：设计没有任何验证安排。本设计改了 chat 的确认交互（询问提示多一行“命令检查”），还新增了只在 chat 出现的询问路径与 `command_check` trace 事件，属于 AGENTS.md 明确不允许留给人工验证的情况。另外，`test/ptye2e/fakellm_test.go` 现在只模拟对话判断，没有 System One 判断模型端点，而 D5 规定不回退对话模型，所以 ptye2e 场景需要先补假的判断模型端点。这个前置工作量设计里没有提。
- 建议：加一节“验证要求（计划中落实）”，至少点到：
  - ptye2e：chat 下高风险命令询问（允许/拒绝两路）、阈值以下放行、判断模型出错放行；用 `suga inspect trace --json` 断言 `command_check` 事件；做反向验证；加进 `make smoke-go`；注明需要给 fakellm 补判断模型端点；
  - 单元表驱动：来源（rule/always/trust/user/Answered）× 入口（chat/run/ACP/SDK/子 agent/worker）× 预筛命中与否 × 开关；
  - ACP：用 `scripts/acpprobe/acp_probe.py` 验证拒绝路径；
  - 真实判断模型评测：作为必含验证（见 N-8），不要只放在待确认里。

### N-2 CORE_CORRECTIVE 决策与待确认混写，待定事项写成了结论

- 依据：设计合同质量检查“区分已确认事实、决策、提案和开放问题”；设计第 137–149 行。
- 问题：D3（材料带用户请求）、D4（无人时拒绝）、D5（失败时放行）在“决策”表里写成了既定结论，Q1–Q3 又请用户确认同样三件事。读者无法判断这几项到底定了没有。
- 建议：用户确认前，把 D3–D5 标为“提议（待 Q1/Q2/Q3）”，或者从决策表移到待确认的“当前倾向”。确认后按 decide 设计的写法，标“已定（用户 日期）”再转为决策。

### N-3 CORE_CORRECTIVE 预筛没有说明复用现有 shell 切分，存在重复实现风险

- 依据：SR1403（不做→复用→stdlib→最小实现）；`pkg/agentcore/tools/native/danger.go:189`（`commandName`）、`:430`（`splitCommands(s, shellSyntax)`，已覆盖 sh/PowerShell/cmd）。
- 问题：`internal/cmdcheck` 的 `Classify(command, shell)` 要支持 sh、PowerShell、cmd 三种语法。危险删除拦截已经有一套按语法切分命令、取命令名的实现，设计没有说明是复用这套切分，还是另写关键词子串匹配。如果用子串匹配，第 60 行自己指出的 commit message 误命中问题（如 `git commit -m "... rm ..."`）同样会出现。另外，`shell` 参数从哪里来也没有写；现有做法是通过工具接口取得（`danger_guard.go:15-23` 的 `dangerChecker`）。
- 建议：在“代码组织”里写明选择：复用 native 的切分（需要导出一个最小入口，`internal` 依赖 `pkg` 符合分层），或者说明不复用的理由；同时写明 shell 语法的取得方式。

### N-4 CORE_CORRECTIVE 代码组织：wiring 留了判定逻辑却没有偏离说明，挂载点不全

- 依据：GR108、SR2004、设计模板“代码组织”注释；参照 trust 设计第 202 行的偏离说明；`internal/wiring/runtime.go:650`、`internal/wiring/subagent.go:235`、`internal/wiring/worker_judge.go`。
- 问题：
  1. `guardCommandCheck` 要判断“无人确认的放行”，还要按入口分发问人或拒绝，这些属于审批判定逻辑。现有 `danger_guard`、`origin_guard` 放在 wiring，是前序设计定下的 owner，trust 设计也写了偏离说明。本设计只写了“参照”，没有写偏离理由，也没有划清哪些判定进 `cmdcheck`（例如触发谓词、`Verdict` 到 pass/ask/deny 的映射），哪些留在 wiring。
  2. 设计写“主链与 worker 链都挂这一层”，但实际至少有三处审批链：主链 `runtime.go:650`（`guardExternalOrigin(guardDangerous(...))`）、子 agent 链 `subagent.go:235`、worker 的 `workerApprover`（`worker_judge.go` 按固定顺序判定，不是包装器链，不能简单“挂一层”）。
- 建议：列出全部挂载点及各自的接入方式。写一句偏离说明：沿用 wiring 的 guard owner，领域判定放 `cmdcheck`，wiring 只做连线与入口分发。另外注明 `runtime.go` 已有 988 行（GR104），改动时不能超过 1000 行。

### N-5 CORE_CORRECTIVE 关键事实缺证据源

- 依据：设计合同“已确认事实和证据源”；设计第 24、49–66、101 行。
- 问题：
  - “本批 T1/T2”没有指明是哪份计划或 issue；仓库里只有 12-04 的 decision-judge 计划和 12-05 的 decide 计划。T1 的耗时实测没有记录位置。T2（连接复用）是否已经落地也没有说明，而设计把它当成复用前提（第 101 行）。
  - 真实会话库统计没有给出查询方法或结果存放位置，无法复核；而预筛类别和“3–4% 触发”都依赖这份数据。
- 建议：每项事实给出可追溯来源（计划任务 ID 或文档路径、统计脚本或 `tmp/` 下的结果路径），并注明 T2 当前状态和依赖关系。

### N-6 CORE_CORRECTIVE 没有交代与前序设计的替代关系

- 依据：SR1103（重大决策必须留痕）；`docs/design/2026-10-20-aux-model-design.md:53`。
- 问题：10-20 的设计方向相反。它只在已经需要人工审批的命令上调用裁判，并且可以通过 `approval.judge_auto: allow_safe` 放宽。本设计改为只复核无人确认的放行，只收紧不放宽，还把前者的核心做法列为非目标（“给已经要问人的命令加说明”）。但本设计只用一句“10-20 的设计”带过，没有给路径，也没有说明替代关系。
- 建议：在背景或决策里给出该文档路径，并写明本设计替代其中“命令检查”结论（第 53 行与 Q2），以及方向改变的理由。批准后在旧文档状态行标注“已被替代”。

### N-7 CORE_CORRECTIVE 缺受影响项目与使用方变化

- 依据：设计合同“范围、非目标和受影响项目”；`AGENTS.md:15-27`；参照 trust 设计“兼容与使用方变化”。
- 问题：暴露度一节提到了 gofer 和 xhen，但没有写它们受到什么影响：默认关闭时行为是否与 v0.63.0 完全一致；开启后 gofer job（`run`/ACP）会收到新的拒绝文本；xhen 经 SDK 嵌入时这个开关从哪里读取（SUGA_HOME 配置还是 SDK 选项）；发版时是否需要通知。
- 建议：加一小节说明：受影响项目仅 suga；gofer、xhen 不改代码；默认关闭时无行为变化；写明开启后各入口的变化、SDK 的配置来源，以及是否需要发版说明。

### N-8 CORE_CORRECTIVE 离线评测样本的数据处理没有约定

- 依据：设计合同“安全、数据”；设计第 60 行（样本含“命令里内嵌明文 root 口令”）、第 150 行（Q4 评测）；suga 为公开发布仓库（`v0.63.0`）。
- 问题：Q4 要从真实会话库抽 76 条命令人工标注，并发给判断模型评测。设计没有说明这些样本存放在哪里、是否进仓库，以及进仓库前怎样脱敏。前序做法是把评测集提交到 `scripts/eval/...`，照搬到本设计就可能把口令、内部主机名提交到公开仓库，或明文发给 provider。
- 建议：在“安全、数据”里写明：真实样本只放在工作区 `tmp/` 或仓库外；进仓库的评测用例只用改写后的占位样本；送评测前先经 `redact.Secrets`。

## 建议

- S-1：第 102 行“按 3c27 的代际机制”改为引用代码位置 `internal/config/protected_snapshot.go`（`protectedGeneration`、`protectedPatternSince`）；“列为受保护键并升代际”也写进“范围”第 5 项，避免范围表与架构不一致。
- S-2（转规格轴核对）：名词“无人确认的放行”以 `Source` 为准，但包装器看到 rule 放行时 `Source` 还是空串，`"rule"` 要到 `Decide` 返回后才写入（`approval.go:165`）。另外 `ApprovalReport` 只在 `internal/personal/observe.go:338` 放进 ctx，没有观察层的路径上会是 nil。建议名词里写明“空串视同 rule”，并说明 report 为 nil 时怎么处理。
- S-3：review budget 写明 ledger schema 版本（2.2.0：第 1 轮全 PASS 即止，纠正确认轮的条件），便于停止条件机器核对。
- S-4：“用法文档”写出路径（如 `docs/usage/` 下的具体文件）和 CHANGELOG。
- S-5：耗时口径统一。第 24、66 行写 0.6–0.9 秒，`decision_judge.go:19` 注释写实测 0.6–1.8 秒，建议注明两者口径不同或统一。

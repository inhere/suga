<!-- template_id: review; template_version: 1.2.0 -->
# 可写子 agent（worker）实施计划 standards 轴评审（第 1 轮）

## 评审目标与范围

- 目标: `docs/plans/2026-12-02-writable-subagent-plan.md`
- 候选: Git root `inhere-tools/suga`，candidate commit `0ddf4ae7`，subject path 同上
- 修订版本: Draft 0.1
- 评审轴: Standards/Governance（独立评审者，未参与计划编写）
- 评审者: Claude（standards 轴子 agent）
- 日期: 2026-12-02
- 思考模式: RIGOROUS；范围为计划本身的合同符合性、与设计 0.6 的范围一致性（scope freeze）、结构与仓库验证要求；不评实现方案正确性（spec 轴，见 `spec-review.md`）
- 排除项: 不改计划与设计、不提交、不跑测试

## 输入与方法

- 规范: `idevstd load --task review --thinking-mode rigorous`（BOUND，FULL，17 个资源，payload sha256 `6fd93d67…c157` 已核对）；参照 `docs/review/2026-12-01-go-chain-plan/standards-review.md` 的方法与口径。
- 全文读计划；对照设计 0.6 的“架构”“验证”“总体方案”与 `AGENTS.md`；`idevstd script validate_document --kind plan`：`ok: true`，无错误（只证结构）。
- 代码核对（只读）: 计划列出的全部触及文件行数（`wc -l`）；`internal/chat/chat.go:49` 的 `Options`；`Makefile` 的 `smoke-go`、`schema` 目标；`.gofer/workflows/suga-verify.yaml` 的 Windows ptye2e 命令；`skills/suga-guide/SKILL.md` 与 README 的 `agents.*` 引用；设计 SF11、SR2-9 与 D6/D8 原文。

## 合同逐项核对

| 项 | 结果 |
|---|---|
| 模板节与修订记录 | 模板头 `plan 1.3.1`、状态、思考模式、核心目标、scope freeze、review budget、停止条件、修订表（0.1 一行）、目标与完成定义、范围/排除/授权、输入与批准证据、Capability Discovery 三表、前置检查、波次、任务、回滚、人工 Gate、可追溯性、完成 Gate 均在；校验器通过 |
| 授权语句 | “批准本计划只授权进入实施请求”；本地提交在执行请求内；推送、发版、安装列入排除且 Gate 3 另批。符合；见 PG5 |
| `host_or_non_offline_action` | 恰一个 `REQUIRED`，列出 worktree/合并、子 agent 调 provider、Windows 主机 job；Gate 2 与“授权”一节一致（上轮 PG5 类问题已避免）；见 PG5 的两个缺口 |
| Capability Discovery | 三个固定节、`CAP-01..14`、`NM-01..03`、`Rejected` 两行齐全；decision 取值 `OWNER_EXTENSION/THIN_ADAPTER/MINIMAL_NEW_MODULE` 在仓库既有计划中已有先例；每个新模块都有“直接复用/薄适配缺口”与唯一归属；决定整体合理（CAP-02/13/14 三个新模块的缺口论证充分：Reporter 无入站通道、Asker/Approver 改签名波及所有实现、FileGuard 改动会改变未用 worker 的会话）。见 PG4 对架构落点的差异 |
| 工作区基线 / fail-closed | HEAD `b60d992a`（写作时），实施开始时重录；⚠ 文件超“接线”量即停；符号清单与四类分类写明 |
| 执行模型与任务书约束 | 禁无关重排与删注释、`git diff --stat` 删除行可解释、不用 `web_fetch`、go.mod/go.sum 允许、分层 G021–G024 与 idevstd、≤1000 行、`runner.go` 不改、断言库与 `t.Run`、不在 export 了 `GIT_DIR/GIT_WORK_TREE` 的 shell 里跑测试、`TMPDIR=/tmp/sgotmp/worker-t<N>`、只暂存本任务文件、禁 `stash/reset`、20 分钟首提交、`--sync`、不在容器 `worktree add/prune`、合并用主机绝对路径 `-F`、`remove --force` 单个删除。与既有会话规则逐项吻合；反向验证写法含“必须能编译、输出无 `[build failed]`”。见 PG6（任务体量） |
| 单文件 ≤1000 行 | 核对结果见下表与 PG2、PG1 |
| AGENTS.md“验证” | `-race ./...`、Windows `go test ./...`、ptye2e W1–W12 进 `make smoke-go`、ACP 不自动允许客户端用例、反向验证 14 项、真实模型一轮带工具调用与 `acpprobe`、UNVERIFIED_REAL_ENV 兜底，均覆盖；Windows 的 ptye2e 命令见 PG3 |
| 文档同步面 | README 两份、`skills/suga-guide/references/{config,tools,chat,gofer}.md`、`docs/usage/gofer-personal-agent.md`、CHANGELOG「未发布」已列；遗漏见 PG3 |
| 可追溯性 | D1–D10、W1–W12、ACP、Windows、真实模型、②–⑧、文档、全量均映射到任务与验证；设计“验证”第 14 项反向验证各有落点 |
| 回滚 | 每任务提交可 revert、`agents.worker: false` 受保护键、不改 schema、恢复点写明；无问题 |
| 人工 Gate | 计划批准（披露 G1–G11、30 分钟只做单测、仪式成本）、执行请求逐项、推送发版另批；见 PG4/PG5 |

### 行数核对（`wc -l` 实测，与计划所写一致）

| 文件 | 现行数 | 计划处理 | 结论 |
|---|---|---|---|
| `runtime.go` | 978 | T5、T7、T8 三处接线，无行数预算 | PG2 |
| `runner.go` | 999 | 不改 | 合规 |
| `tasks.go` | 860 | ≤30 行接线 | 合规（余量 140） |
| `settings_registry.go` | 819 | 一行 | 合规 |
| `chat.go` | 962 | 计划称“不改”，T8 却要加 `Options.OnFilesRestored` | PG1 |
| `chat_input.go` | 921 | 不改 | 合规 |
| `fakellm_test.go` | 862 | 一行 | 合规 |
| `settings_registry_readers.go` 661、`chat_approver.go` 677（移出）、`snapshot_retention.go` 639、`server.go` 621、`policy.go` 580、`undo.go` 547、`sugasdk/session.go` 545 | | 增量小 | 合规 |
| 新文件 | | “新文件同样受限”写入任务书；T10 写了 `chat_worker_test.go` 超限拆分条件 | 合规；T5 的 `subagent_worker_test.go`/`worker_judge_test.go` 体量见 PG6 |

## 发现

### PG1 [MEDIUM] CORE_CORRECTIVE T8 要改 `chat.go` 的 `Options`，与计划和设计的“`chat.go` 不改”相矛盾

- 证据: 范围一节写“`chat.go`（962 ⚠）、`chat_input.go`（921 ⚠）不改”，T6 完成标准“`chat.go`、`chat_input.go` 未改”，设计“架构”同写 `chat.go`（962 行）不改；T8 文件项却写“chat `Options.OnFilesRestored`”，而 `Options` 定义在 `internal/chat/chat.go:49`。T8 文件清单也没有 `chat.go`。AGENTS.md 单文件 ≤1000 行，设计架构的“只加接线”约束。
- 影响: 子 agent 要么违反“不改”，要么找不到落点；T8 完成标准无法据此核对；增量虽小（一个字段）但 962 行文件属于设计点名的保护对象。
- 建议: 二选一并写明：(a) 回调不经 `chat.Options`，改走已有注入点（如 chat 已持有的运行时接口上的 `MarkUndone`），这样 `chat.go` 不动；(b) 明确允许 `chat.go` 只加一个字段（≤3 行）并把它列入 T8 文件、完成标准加“`chat.go` ≤1000 行”，并在 Gate 披露与设计“不改”的偏差。

### PG2 [MEDIUM] CORE_CORRECTIVE `runtime.go`（978 行）余量 22 行，三个任务都要往里加，没有行数预算

- 证据: T5（`Options` 字段使用、`origin` 优先 `opts.OriginSet`、`SetWorker(...)` 表达式、`subAgents` 加两个字段与 `workerHost` 构造）、T7（`SetApprovals`）、T8（主注册表包装）都改 `runtime.go`；波次 W3 的 T7、T8 并行。计划只写“⚠ 接线”和 fail-closed“超过接线量时停止”，没有给每个任务的上限，也没有预置的新文件落点。
- 影响: T5 单独就可能占满 22 行；W3 并行两个任务各自没超、合并后超 1000 行，合并冲突由协调会话处理时才发现（结构约束应在批准前可核）。
- 建议: 把接线集中到新文件（如 `internal/wiring/runtime_worker.go` 的 `func (r *runtimeBuilder) wireWorker(...)`，`runtime.go` 只加一行调用），或给出预算（T5 ≤12、T7 ≤3、T8 ≤4 行）并在 T5 完成标准写“`wc -l runtime.go` ≤ 995”；T7/T8 的完成标准同样补“`runtime.go` ≤1000 行”。

### PG3 [MEDIUM] CORE_CORRECTIVE 同步面与验证命令的遗漏：`schema/config.schema.json`、`SKILL.md`、Windows 的 ptye2e 命令

- 证据:
  - `Makefile` 的 `schema` 目标“regenerate schema/config.schema.json from the config key registry”，测试 `TestConfigSchemaUpToDate` 在 `./internal/config`（`-run`）中守住；T2 新增注册键 `agents.worker`，但文件清单与验证都没有 `schema/config.schema.json`，T2 的 `-run 'AgentSettings|Protected|Registry'` 也未必选中该测试；`go test ./...` 到 T12 才会红。
  - `skills/suga-guide/SKILL.md:168` 写“子 agent 只读、不能再派子 agent”，`:199` 描述 gofer.md“只读/可写”，是 `agents.*` 的汇总面；T11 只列 `references/*.md`，实现后 SKILL.md 与实现矛盾。
  - T12 与完成定义第 5 条写“Windows `make smoke-go`”，主机 Windows 上跑 ptye2e 的既有命令是 `go test -tags ptye2e -count=1 -timeout 40m ./test/ptye2e/`（`.gofer/workflows/suga-verify.yaml:52`，与提交 `0bc94ef` 同一超时）；Windows 不一定有 `make`。Makefile 的 Linux 超时为 30m，W1–W12 新增后整包耗时只在 T10 波次末跑一次才暴露。
- 影响: 前两项使文档同步面不完整、T2 完成标准遗漏产物；第三项使 Windows 命令不可直接执行。
- 建议: T2 文件加 `schema/config.schema.json`，验证加 `make schema` 后 `go test ./internal/config -run TestConfigSchemaUpToDate -count=1`，反向验证注明；T11 加 `skills/suga-guide/SKILL.md`（改“只读”描述与 gofer.md 摘要行）；T12 Windows 步骤改写为上述 `go test -tags ptye2e ...` 命令（或复用 `suga-verify` workflow，已含该步骤）；T10 完成标准注明 Linux 整包耗时超过 30m 时调整 Makefile 超时。

### PG4 [MEDIUM] CORE_CORRECTIVE 设计缺口 G1–G11 中有两项偏离设计原文，应在计划里按“设计偏离”处理并披露；新增落点超出设计“架构”清单

- 证据:
  - G3 把设计的“子会话 meta 记 `status`、运行状态取 `status=running`”（设计架构第 252 行、SR2-9、D6 第 374–381 行）改成 meta 键 `worker_state`。理由成立（与 `store.Session.Status` 同名），但这是对设计原文的替换，不是“补细节”；计划“scope freeze”说“均不改变设计语义”，G3 与 G4（进程内登记表为权威来源、meta 仅供跨进程）一起改变了设计里“运行判定”的载体。
  - 设计“架构”列出的新落点为 `deliver.go`、`subagent_worker.go`、`worker_approval.go`、`write_ledger.go`、`session_state.go`；计划另增 `tools/worker.go`（NM-02）、`personal/child_clock.go`、`personal/subagent_worker.go`、`store/children.go`、`wiring/worker_judge.go`、`chat_approver_ask.go`、`acpserver/worker_ask.go`、`task_worker.go`、`agent_worker.go`，以及 `internal/cli/data_gc.go`、`cli/undo.go`、`wiring/manifest.go`、`wiring/runtime_methods.go`、`QuietNotify`、`SteerState`、`ListChildSessions` 等公共/跨包面。多数是对设计语义的必要展开（G1、G5–G11 经核对与 SF11、D8、D9、D5 吻合：G7 对应 SF11“不唤醒的简短通知”，G10 对应已有 `:rewind` 拒绝），不构成静默扩展；但没有一处把“设计未列出的新文件与新增公共 API”汇总给批准者。
  - 设计“架构”写 `approval_policy.go`（判定接受调用方工作区）、`capabilities.go`；计划改用 `chatApprover.classifyWorker` 并动 `chat_approver.go`，未提 `approval_policy.go`，与设计落点不同。
- 影响: 批准者只能看到“G1–G11 的处理”这一句，看不到哪些改了设计文字；若设计后续被当作事实来源，会与实现不一致（SR 类追溯问题）。
- 建议: 在“设计缺口的处理”后加一张“相对设计 0.6 的偏离与新增落点”小表（G3/G4 的 `worker_state` 与 `approval_policy.go` 改为 `classifyWorker` 为偏离；其余新文件、`QuietNotify`、`SteerState`、`ListChildSessions` 为新增），Gate 1 披露这两类；完成 T12 时回写设计（状态键、落点）一次，使设计与实现一致。不需要重开设计评审（语义不变）。

### PG5 [LOW] CORE_CORRECTIVE 执行请求的外部动作目标不够具体

- 证据: 计划合同要求外部动作“批准时逐项列出目标”。“授权”一节写了“真实模型验证一轮（联网，产生费用）”与“子 agent（sonnet）调用模型 provider”，但没写真实验证用哪个 provider/模型（上一份参照计划写了目标模型）、费用与调用量上限；Windows 验证用 autocrlf clone（创建主机目录）、`scripts/acpprobe/acp_probe.py`（读真实 `config.yaml` 与 `.env`）、`gofer plan create` 与 todo 写入也未出现在授权清单。
- 影响: 用户批准时不知道付费调用的目标与上限；`acpprobe` 读取真实凭据文件属于敏感动作，应显式列出（不复制文件、只读）。
- 建议: 授权清单补：真实模型验证的 provider/模型（或“沿用主机默认配置，名称在执行请求里写明”）与回合/时间上限；`acpprobe` 读取主机真实配置（只读）；Windows autocrlf clone 的位置（工作区 `tmp/` 内）；`gofer plan/todo` 写入。

### PG6 [MEDIUM] CORE_CORRECTIVE T5、T7 体量与“首个提交 ≤20 分钟”“单任务封顶 5400s”的执行约束不匹配，且 T5 超出“大任务分两个提交”的说明

- 证据: T5 单任务包含 `Options` 扩展、`assembleWorker`、`workerApprover`、`chat_approver` 抽取（约 90 行移动）、`origin_guard` 特判、`chat/ask.go`、cli 两个入口、sugasdk、两个 i18n 文件、11 个以上新测试和 5 项反向验证，涉及 4 个包。前置检查只说“大任务可分 2 个，均在任务内说明”，T5 内并没有说明怎么分；T7 同样包含 Mailbox 绑定投递体、forwardAsk、两个 `taskApprovals` 方法、kill 路径与 8 类用例。`gofer job` 超时上限 5400s（项目记忆），子 agent 任务过大是此前卡住的主因。
- 影响: 核心任务 T5、T7 最容易需要返工，且第一提交时点无法满足；任务书约束与任务体量冲突。
- 建议: 把 T5 拆为 T5a（`chat_approver` 抽取 + `classifyWorker`/`askWorkerInPlace`，行为不变，既有测试不改即过）与 T5b（worker 构建、判定、入口、sugasdk），或在 T5 内写死两提交边界与各自验证；T7 写明“先 `forwardAsk`+approve/deny，后 `task send` 绑定与 kill”两提交。任务编号保持不变时，用 `T5-1/T5-2` 并在波次表注明。

### PG7 [LOW] NON_CORE（SUGGESTION）可追溯与措辞小项

- 可追溯性表中“反向验证 W1–W12 → T10（端到端）、T5/T7/T8（单测侧）”无对应列表，T10 的 12 个反向验证需要 12 次整包运行成本，宜写明只跑 `-run 'TestChatWorker/W<N>'` 子测试。
- 完成定义第 4 条写“14 项反向验证”，设计“验证”一节的计数与计划各任务反向验证条目（T1 2、T2 1、T3 2、T4 2、T5 5、T6 1、T7 4、T8 2、T9 2、T10 12）并非一一可数；建议在可追溯性表加一列“设计反向验证条目 → 任务反向验证条目”。
- 回滚节的“`agents.worker: false` 即不出现”未说明 ACP/sugasdk 入口同样适用，已由 G1 的 `SetWorker(opts.Worker && agentSettings.Worker && ...)` 覆盖，可在回滚节加一句。
- T11 grep 验证只证“有条目”，建议再加 `rg -n "子 agent 只读|read-only sub" skills README*.md` 之类的反向检查，防止遗留过时描述（同 PG3）。
- 计划结构上 T12“我执行”的主机动作会写 `tmp/suga-z23s/`，与“主机 job 只写 tmp 可免 hold”一致，无需改。

## 覆盖缺口与限制

- 只读核对，未运行测试或构建。
- 实现方案的正确性（锁序、`Bind` 并发、ACP 会话级状态的生命周期、账本与 FileGuard 的关系）属 spec 轴，此处未评。
- 未核对 `internal/wiring/approval_policy.go`、`capabilities.go` 的现行行数；若 T5 触及需补行数（设计列了这两个文件，计划没有）。

## 结论

PASS。无 `CORE_BLOCKING`。PG1、PG2、PG3、PG4、PG6 为 CORE_CORRECTIVE（其中 PG1/PG2/PG3 的结构与同步项按评审合同应在计划批准前修正），PG5 为 LOW 的 CORE_CORRECTIVE，PG7 为 NON_CORE 建议。修订均不改变设计语义或用户可见结果，可在批准请求中按“未复核修订”披露。

## 剩余风险与后续

- 修订后不需要再开确认轮（不改变设计语义与外部接口）；若 PG1 选 (b) 或 PG4 的偏离表改变 Gate 披露内容，在 Gate 里写明。
- 实施时盯紧 `runtime.go`、`chat.go` 行数与 `schema/config.schema.json` 是否同提交。

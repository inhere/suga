<!-- template_id: review; template_version: 1.2.0 -->
# 可写子 agent（worker）实施计划 standards 轴评审（第 2 轮）

## 评审目标与范围

- 目标: `docs/plans/2026-12-02-writable-subagent-plan.md`
- 候选: Git root `inhere-tools/suga`，candidate commit `5e0abdc2`，subject path 同上
- 修订版本: Draft 0.2
- 评审轴: Standards/Governance（独立评审者，未参与计划编写）
- 评审者: Claude（standards 轴子 agent）
- 日期: 2026-12-02
- 思考模式: RIGOROUS；范围为第 1 轮 PG1–PG7 的闭合确认，加 0.2 新增内容的合同符合性（偏离表、scope freeze、行数、授权、任务书、验证、文档面、体量成比例）；不评实现方案正确性（spec 轴）
- 排除项: 不改计划与设计、不提交、不跑测试

## 输入与方法

- 规范: `idevstd load --task review --thinking-mode rigorous`（BOUND，FULL，17 个资源，`payload_sha256` 前缀 `6fd93d67` 已核对，与第 1 轮同一份）。
- 本轮读计划全文（1309 行，`wc -l`）；第 1 轮 `standards-review.md` 对照；设计 0.6 的“验证”反向验证清单（14 项）、SR2-5、D3.2 相关行；`AGENTS.md`“验证”与编码规范。
- `idevstd script validate_document --kind plan`：`ok: true`，无错误（只证结构）。
- 行数核对（`wc -l`，只读）：`runtime.go` 978、`chat.go` 962、`runner.go` 999、`chat_input.go` 921、`fakellm_test.go` 862、`tasks.go` 860、`render.go` 847、`settings_registry.go` 819、`manifest.go` 738、`chat_approver.go` 677、`server.go` 621、`policy.go` 580、`observe.go` 602、`snapshot_retention.go` 639；与计划所写一致。

## 第 1 轮 PG1–PG7 闭合确认

| ID | 状态 | 依据 |
|---|---|---|
| PG1 `chat.go` 与 T8 矛盾 | CLOSED | 采用 `SetRestoreObserver`（G13，T4 加观察者、T8 注册）；T8 文件清单无 `chat.go`；范围与 T6 完成标准写“`chat.go`、`chat_input.go` 未改”；`cli/chat.go` 的一行是 `internal/cli` 下另一文件 |
| PG2 `runtime.go` 无预算 | CLOSED | 接线集中到新 `runtime_worker.go`；T5b ≤ +7（`wc -l` ≤ 985）、T8 ≤ +3（≤ 988）、T7a 为 0，合计 +10，与范围一节、T12 审查项一致；978+10=988 < 1000。`runner.go`（999）、`chat.go`、`chat_input.go` 均不改 |
| PG3 同步面与 Windows 命令 | CLOSED | T2 加 `schema/config.schema.json` 与 `TestConfigSchemaUpToDate` 及反向验证；T11 加 `SKILL.md` 与反向 grep；T12 与授权写明 `go test -tags ptye2e -count=1 -timeout 40m ./test/ptye2e/`；T10 写了超过 30m 时调 Makefile（但 Makefile 未入范围，见 PG2-2） |
| PG4 偏离未披露 | PARTIAL | 新增“相对设计的偏离与新增”V1–V8，G3/G4 与 `approval_policy.go` 落点变化已入表（V2–V4）；T12 回写设计。遗留：V7 与范围清单不一致、疑似未列偏离、Gate 披露重点，见 PG2-2、PG2-4、PG2-5 |
| PG5 授权不具体 | CLOSED | 写明 command-code `deepseek/deepseek-v4.1-flash`、chat ≤ 30 次、ACP ≤ 10 次；acpprobe 只读真实配置；autocrlf clone 位置 `tmp/suga-z23s/win/`；gofer plan/todo 写入。`host_or_non_offline_action` 仍恰一个 `REQUIRED`，与 Gate 2 一致。仅剩真实模型验证的夹具位置（PG2-7，LOW） |
| PG6 T5/T7 体量 | CLOSED | 拆为 T5a/T5b、T7a/T7b，各自一次运行，任务内写明提交边界；T5a 提交 1 为纯移动。T5b 仍大（见 PG2-8 的体量备注，不构成问题） |
| PG7 可追溯与措辞 | CLOSED | 可追溯表加“设计反向验证条目 → 任务反向验证”列，逐项核对设计 14 项反向验证全部有落点（W1–W12、`agents.worker` 受保护、`cwd` 校验；另加 ⑤ 一项为计划自增）；T10 反向验证按 `-run 'TestChatWorker/W<N>$'` 子测试；回滚写明 chat/ACP/sugasdk 三入口；T11 加反向 grep |

## 合同逐项核对（0.2 新增）

| 项 | 结果 |
|---|---|
| 模板节与修订记录 | 模板头 `plan 1.3.1`、状态 `Draft 0.2`、修订表 0.1/0.2 两行、授权语句、三个 Capability 表、人工 Gate、可追溯性均在；校验器通过。0.1 行内“（同版本元数据修正）”符合 SR1103 |
| 偏离表 V1–V8 与设计 | V1（W10 等待超时改单测）、V2（`status`→`worker_state`）、V3、V4（`approval_policy.go` 不改）、V5（无 `DeadlineEnv`）、V6（后台 `:diff` 只列文件）、V8 与设计原文逐项可对；设计“验证”的 14 项反向验证除 W10（V1 已列）外均落到任务。遗漏与不一致见 PG2-2、PG2-4 |
| scope freeze | 核心目标与设计 0.6 D1–D10 一致；排除项含设计“后续”与 CLI `suga undo`；新增公共面汇总为 V7 且声明“设计语义的展开”。未发现无追溯的静默扩围；但范围清单与 V7 有出入（PG2-2） |
| 行数预算 | 见上表与 PG2；`tasks.go` 860+30、`render.go`、`settings_registry.go`、`manifest.go` 增量小；新聚合文件 `wiring/subagent_worker.go` 无预算（PG2-5） |
| 授权清单 | 覆盖 gofer plan/todo、worktree、本地提交与合并、子 agent、`suga-verify`、Windows 验证、真实模型与 acpprobe、回写设计、关 issue；不含推送与发版（Gate 3）。缺 Makefile 调整、todo 数量写错（PG2-2、PG2-3） |
| 任务书约束 | 禁无关重排与删注释、`git diff --stat`、不用 `web_fetch`、go.mod/go.sum、分层 G021–G024、≤1000 行、断言库与 `t.Run`、不在 export `GIT_DIR` 的 shell 跑测试、只暂存本任务文件、`--sync`、不在容器 `worktree add/prune`、合并 `-F` 绝对路径均写明，与既有会话规则吻合；缺 GR108/GR109（PG2-6） |
| AGENTS.md 验证 | `-race ./...`、Windows `go test ./...` 与 ptye2e、W1–W12 进 `make smoke-go`、ACP 不自动允许客户端、反向验证（含 `[build failed]` 检查）、真实模型一轮带工具调用与 `acpprobe`、UNVERIFIED_REAL_ENV 均覆盖；T4 回归断言不含 `no tests to run`。符合 |
| 文档同步面 | README 两份、`skills/suga-guide/SKILL.md` 与四个 reference、`docs/usage/gofer-personal-agent.md`、`CHANGELOG.md`「未发布」、设计实施记录；`AGENTS.md` 无需改。完整 |
| 计划评审记录 | 本仓库此类 Full 候选（审批与权限边界、写与执行能力）须两轴与 ledger；报告已有，ledger 尚无（PG2-9） |

## 发现

### PG2-1 [MEDIUM] CORE_CORRECTIVE 计划 1309 行，超过“超过 1200 行必须拆分”的阈值

- 证据: `wc -l docs/plans/2026-12-02-writable-subagent-plan.md` = 1309；`document-routing.md`“拆分大型文档”：design 或 plan 超过 1200 行必须创建目录并用 `split-index.md`（或 `plan-part` 分卷）；`inhere-doc-workflow` 同样写明。校验器只检模板结构，不拦行数，所以 `ok: true` 不能证明合规。0.1 到 0.2 增加约 300 行（第 1 轮处理表、T5/T7 拆分、偏离表）。仓库既有计划最长 636 行。
- 影响: 违反文档体量合同；评审与批准者要读 1300 行，第 2 轮 spec 评审与执行任务书引用成本上升。
- 建议: 先按 PG2-8 的清单删到 ≤ 1150 行（不丢可执行性，推荐）；删不到再改为主计划加 `plan-part` 分卷（例如任务 T1–T4 / T5–T9 / T10–T12 各一卷），主计划保留修订、范围、波次、Gate、可追溯。拆分属结构调整，不改语义，不需新增版本。

### PG2-2 [MEDIUM] CORE_CORRECTIVE 范围清单、V7 与任务文件不一致

- 证据:
  - V7 的“改动的既有文件”列了 `wiring/runtime_methods.go`（第 337 行），但“范围”一节的 `internal/wiring/` 清单与全部任务的文件项都没有它；实际文件存在（`internal/wiring/runtime_methods.go`）。执行者要么不改（V7 失真），要么越过范围（违反“只改本任务列出的文件”）。
  - T10 完成条件允许“整包耗时超过 30m 时调整 Makefile 超时”，`Makefile` 不在范围、T10 文件项和授权清单里。
  - T2 新增 `internal/cli/config_worker_test.go`，范围的 `internal/cli/` 清单未列（测试文件，影响小，但同类的 `worker_send_test.go`、`chat_worker_test.go` 均列了，口径不一）。
- 影响: 任务书“只改列出文件”的约束与范围对不上，合并审查（T12 第 1 步）无法按清单核对；违反 SR1405 的 target-locked 口径。
- 建议: 二选一写明：`runtime_methods.go` 属于哪个任务（若无改动，从 V7 删掉）；`Makefile` 入范围并列入 T10 文件项（≤ 1 行超时），或改成“超时则停止并报告”；T2 范围补测试文件。

### PG2-3 [LOW] CORE_CORRECTIVE 任务与 todo 数量表述互相矛盾

- 证据: 实际任务 T1、T2、T3、T4、T5a、T5b、T6、T7a、T7b、T8、T9、T10、T11、T12 共 14 个，其中 T1–T11 为 13 个。计划却写：修订表 0.2 行“15 个任务”、授权“加 T1–T12 共 15 个 todo”、进度一节“再建 15 个 todo”、Gate 1“T1–T11 共 14 个任务由 sonnet 子 agent 完成”；波次表 W1–W7 的并行数加起来是 14。
- 影响: Gate 1 的披露数字是批准依据，错误会让 gofer plan 建 todo 与批准内容对不上。
- 建议: 统一为“14 个任务（T1–T12，T5、T7 各拆 a/b）；T1–T11 中 13 个由子 agent 完成”，同步修订表、授权、进度与 Gate 1。

### PG2-4 [MEDIUM] CORE_CORRECTIVE 偏离表疑似漏列 ACP 路径的两处与设计原文的差异（需作者核对）

- 证据:
  - 设计 SR2-5（审查记录表）写“worker 不使用 prompt 级的 hook”，而 T9 的 `AskWorker` 是 `permissionHook`（prompt 级）上的方法，且“前台 worker 的 Ask 经当前 prompt 的 hook 发出”（T9 验证第 2 条）。设计 0.5 把 Ask 改为经主 agent 转交后，该约束的适用范围可能已变，但计划没有说明，也没有列入 V。
  - G9：ACP 下 worker 外部来源命中一律 Ask（不用裁决模型），设计 D3.2 与 SF1 写的是“worker 判定用的用户请求取父会话的键盘请求”，没有区分入口。计划称“恢复 D3.2 第 3 条”，同时在 ACP 上收窄；这是用户可见行为差异（ACP 下更多询问），属于对设计的细化而不是实现细节，应列入偏离表。
- 影响: Gate 1 要求用户逐项确认 V1–V8，若漏列，批准者看不到 ACP 行为的收窄；T12 回写设计时也不会记录。
- 建议: 作者对照设计 D3.2/D5 原文核对；确属差异的追加 V9（ACP 外部来源命中不经裁决）与 V10（前台 worker Ask 经当前 prompt 的 hook，如与 SR2-5 冲突），并在 Gate 1 披露。若设计原文本就如此，则在 G9 写出处并说明“不是偏离”。

### PG2-5 [LOW] CORE_CORRECTIVE 披露重点与新聚合文件的行数预算

- 证据:
  - Gate 1 点名 V1、V5、V6，没有点 V2、V4（第 1 轮 PG4 指出的“替换原文”和“落点变化”）；全文虽写“逐项确认”。
  - `internal/wiring/subagent_worker.go` 为新文件，要承载 T5b（`workerHost`、`resolveWorkerCwd`、`assembleWorker`、`workerChanges`、`changesRegistry`）、T7a（`forward` 接线）、T7b（`OnSession` 投递体、kill）、T8（注册表包装），没有行数预算；W4、W5 又各有两个任务并行改它。
- 影响: 前者只影响披露的醒目程度；后者在合并时才发现超限，同第 1 轮 PG2 的模式。
- 建议: Gate 1 的“特别是”加 V2（`status`→`worker_state`）、V4（判定落点）；`subagent_worker.go` 在 T5b 就把 `workerChanges`/`changesRegistry` 放到 `worker_changes.go`，并写“`subagent_worker.go` ≤ 600 行，超过则拆”。

### PG2-6 [LOW] CORE_CORRECTIVE 任务书约束没有引用已加载的结构与错误处理条目

- 证据: 任务书约束写“G021–G024 与 idevstd 规范”；已加载规则 GR108（装配只装配）、GR109（改变用户可见状态的调用不得丢弃错误）、GR110（CLI 经真实分发测试）。计划里有多处写状态且不得丢错的位置：`RunChild` 的 `defer` 写 `worker_state=ended`（T3）、`Mailbox.Close` 与 `answer` 投递（T1/T7a）、账本 `MarkUndone`、meta 写入；`wiring` 里新增 `worker_judge.go`、`write_ledger.go` 含判定与账本逻辑（有 `origin_guard.go`、`chat_approver.go` 的先例，但 GR108 仍应在任务书里点名约束“`runtime_worker.go` 只连线”）。CLI 入口改动（`cli/chat.go`、`cli/acp.go`）只有 T2 的 `config set` 明确经 `app.Run` 分发。
- 影响: 子 agent 容易在 `defer` 里 `_ =` 丢错；评审时没有可核对的约束。
- 建议: 任务书约束加一行“GR108–GR110：`defer` 里的 meta 写入失败至少记 Warn；`runtime_worker.go` 只连线；入口开关的测试至少一个经 `app.Run` 分发（T5b 的 `TestWorkerEntrySwitch` 可加一个 cli 级用例）”。

### PG2-7 [LOW] CORE_CORRECTIVE 真实模型验证的夹具位置与执行边界没有写

- 证据: T12 第 4 步让真实模型的主 agent “建两个 git worktree，各派一个后台 worker 修一处并跑测试”，worker 有写与 shell 能力；授权写了模型、调用上限与 acpprobe 只读真实配置，没有写这些 worktree/测试仓库的位置、`SUGA_HOME` 是否隔离（chat 一侧）、worker 的 `cwd` 是否限制在一次性夹具内。acpprobe 会自动允许权限（T12 自己写了“只验证链路”）。
- 影响: 一个带 shell 的 worker 在主机上由付费模型驱动，位置不明时无法在批准时判断影响范围。
- 建议: 授权清单补“夹具仓库位于 `tmp/suga-z23s/real/` 下，chat 与 acpprobe 都使用隔离的 `SUGA_HOME`，worker 的 `cwd` 只在夹具内；结束后只读核对，不触碰业务仓库”。

### PG2-8 [LOW] NON_CORE 篇幅成比例：可删减而不影响可执行性的部分

计划本体 1309 行；以下内容删去后任务仍可执行，合计约 130–170 行，足以回到 1200 行内（同时关闭 PG2-1）：

- “第 1 轮处理”表（第 33–66 行，约 34 行）：评审报告与 spec 评审已记录同样内容；留 3–5 行摘要加报告路径即可。正文里约 25 处 `(PS…)`、`(PG…)` 标签同属评审痕迹，保留少数承重的（如 PS5、PS22/23 的锁序与语义），其余删除。
- “目标与完成定义”第 1–3 条（约 30 行）重述设计 D1–D9，SR1101/SR1102 要求不重复；改成“同设计 0.6 D1–D10”加完成定义的 4、5 两条即可，验收仍可由可追溯表逐项核对。
- 设计缺口 G1–G13 中的 G5、G7、G13 在 T1/T3/T7b/T8 里已经写全，可只留一行指向任务；G-节约可减约 15 行。
- Capability Discovery 表中的“duplication_and_lifecycle_risk”多处为“无”，“Rejected new tools”两行与 CAP-01/04 的决定重复；表结构必须保留，但文字可压缩。
- 可追溯表里“—”行（D2、D3.4、D3.5、D4.3、D4.4、D4.7、D5、D8 等的反向列）可合并到相邻行。
- 前置检查的“expected symbols”清单（约 25 行）逐个符号列出，任务内已有 `grep` 确认要求；保留类别与最关键的 10 个即可。
- 体量备注（不需修改）: T5b、T9、T3 单任务仍较大，但都有两提交边界与 5400 s 上限；风险已由“超时前没完成的部分在提交说明里列出”覆盖。

### PG2-9 [LOW] CORE_CORRECTIVE 评审 ledger 与仪式成本数字尚未建立

- 证据: 计划写“报告与 ledger 放 `docs/review/2026-12-02-writable-subagent-plan/`”，该目录目前只有 `spec-review.md`、`standards-review.md`（设计评审目录有 `review-ledger.json`）。该候选触及审批与权限边界、写与执行能力，按 SR1409 暴露度不属低暴露/本机工具档（设计与计划均未写“暴露度：本机工具档”并给出正向事实），应走 Full 两轴加 ledger。Gate 1 写了“仪式成本”四个字，未给数字（`planning-core-rigorous.md` 要求批准请求列出轮数、报告行数、被评文档行数）。
- 影响: 缺 ledger 时无法产生可复用的 `REVIEW_PASS`；Gate 披露不完整。
- 建议: 本轮两轴报告提交后建 `review-ledger.json`（schema 2.2.0；第 2 轮因第 1 轮有 spec 的 `CORE_BLOCKING` 而成立）；批准请求用 `validate_document.py --companion` 的 `ceremony` 输出填数字。若 spec 第 2 轮仍有 `CORE_BLOCKING`，按计划已写的三选一交用户。

## 覆盖缺口与限制

- 只读核对，未运行测试或构建；未核对设计 D5/D3.2 全文，PG2-4 以设计审查记录表与计划文字对照得出，需作者核对原文后定论。
- 未核对 T1–T10 各任务内的行数增量是否真的落在预算内（只能实施时核对）。
- 实现方案的正确性（锁序、预开收件箱、账本与 FileGuard 关系）属 spec 轴，此处未评。

## 结论

PASS。无 `CORE_BLOCKING`。第 1 轮 PG1、PG2、PG3、PG5、PG6、PG7 为 CLOSED，PG4 为 PARTIAL（遗留见 PG2-2、PG2-4、PG2-5）。本轮新发现 9 项：MEDIUM 3 项（PG2-1、PG2-2、PG2-4，均 CORE_CORRECTIVE）、LOW CORE_CORRECTIVE 5 项（PG2-3、PG2-5、PG2-6、PG2-7、PG2-9）、LOW NON_CORE 1 项（PG2-8）。PG2-1（体量超 1200 行）、PG2-2、PG2-4 按评审合同应在计划批准前修正；全部修订不改变设计语义与外部接口，可在批准请求中按“未复核修订”披露，不需要再开确认轮。

## 剩余风险与后续

- 修订时先做 PG2-8 的删减，再核对 PG2-2、PG2-3 的数字与文件清单，最后处理 PG2-4（可能新增 V9/V10，需在 Gate 1 披露）。
- 若 PG2-4 核对出的偏离改变 ACP 的用户可见行为，需在 Gate 1 单独列出，由用户确认。
- 实施时盯紧 `runtime.go`（≤ 988）、`chat.go` 未改、`subagent_worker.go` 体量与 `schema/config.schema.json` 同提交。

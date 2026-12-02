<!-- template_id: review; template_version: 1.2.0 -->
# 可写子 agent（worker）设计 评审（standards 轴，第 1 轮）

## 评审目标与范围

- 目标: `docs/design/2026-12-02-writable-subagent-design.md`（Git root `inhere-tools/suga`，candidate commit `c02c26c1`）
- 修订版本: Draft 0.3
- 评审者: Claude（独立 standards/governance 轴评审者，未参与本文档起草）
- 日期: 2026-12-02
- 排除项: spec/可执行性轴（另一位评审者负责）；用户已记录的决定（可后台、可并行、run 禁用、`task send`、默认开启、审批交主 agent、沿用 `agents.*`、shell、Q6=A）不重新争论；不改设计、不提交、不运行 go test。

## 输入与方法

- 规范加载：`idevstd load --delivery semantic --accept-delta --workspace . --task review --agent claude --consumer-mode --thinking-mode rigorous`，exit 0，`binding_status=BOUND`，`status=FULL`，17 个资源；完整读取 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`，`sha256sum` 与 `payload_sha256`（`6fd93d67…1c157`）一致，hash=VERIFIED。另读仓库 `AGENTS.md`。
- 结构校验：`idevstd script validate_document --kind design` → `ok: true, errors: []`。
- 全文读设计；读上游 `2026-10-13-subagents-design.md`（目标 2、只读工具集、任务能力段）、`2026-11-26-background-fork-design.md`、`2026-10-16-approval-rules-design.md`、`2026-10-16-undo-checkpoints-design.md`、`2026-11-11-protected-config-keys-design.md` 的相关段；读 0.1 版（`c17827bc`）核对 Q1–Q5 的选项含义。
- 事实核对：F1、F3、F4、F5、F6、F7、F9、F11、F12 直接对代码。

## 验收标准

SR1103 修订记录与用户原话；SR1108/SR1408 思考模式、核心目标、scope freeze、review budget；SR1409 暴露度与可核实事实；SR1101/SR1102/SR1104 事实与决策区分、简洁、骨架；SR1403/SR1405/SR1405.1 最小充分与无静默扩围；GR104/AGENTS 单文件 ≤1000 行、分层守卫、GR108/GR109 与 SR2004 代码组织；AGENTS「验证」一节；SR1301 安全核对；AGENTS「三项目分工」。

## 事实核对（抽查 F1–F12 中 9 条）

| ID | 结论 | 证据 |
|---|---|---|
| F1 | 一致 | `pkg/agentcore/tools/native/agent.go:161-189`（enum、`background`、`model`）；`:155-158` `ReadOnly: true` |
| F3 | 一致（行号未逐条核） | `internal/wiring/subagent.go:78-81` 白名单仅 explore/research |
| F4 | 一致 | `subagent.go:140-159`：`NewApproval(registry, guardExternalOrigin(newPolicyApprover(policy), nil, origin, …))`，无 `guardDangerous`；`:144-148` 注释写明“父会话的 chat 提问不复用”（见 ST2） |
| F5 | 一致，但文件位置不完整 | `runtime.go:640`；`chatApprover` 实在 `internal/wiring/chat_approver.go`（`:203` `asker.Ask`、`:204` `ErrCannotAsk`），F5 与架构段写成 `internal/chat`（见 ST1）；`danger_guard.go:41` |
| F6 | 一致 | `pkg/agentcore/tasks/tasks.go:56` `MaxRunning: 4`、`:281` 满则拒 |
| F7 | 一致 | `native/task.go:63` enum 仅 list/output/wait/kill |
| F9 | 一致（行号略偏） | `capabilities.go:455-456` `nativeEnv` 传 nil 快照器；`personal/snapshots.go:349` `scopeIDs` 取 `observeScopeFrom(ctx)` |
| F11 | **不精确** | “`tasks.*` 是受保护键”：`settings_registry.go:195-197` 只有 `max_running/max_duration/max_output_bytes` 为 Protected，`:198` `tasks.wake_on_exit` 不是；`agents.*`（`:199-206`）无一受保护（见 ST8） |
| F12 | 一致 | `runtime.go:316-326`；`internal/cli/acp.go:84` `AllowWrite: !readOnly`；`pkg/sugasdk/types.go:51` 有 `AllowWrite`，`:68-72` 明写宿主自己决定写入与确认 |

## 发现

### ST1 [MEDIUM] CORE_CORRECTIVE 架构表漏列实现所需的模块，且审批链归属写错

- 证据: 设计“架构”只列 `native/agent.go`、`native/task.go`、`tasks`、`wiring/subagent.go`、`internal/chat`、`acpserver/policy.go`、`config`。但 D4 要换快照作用域（`personal/snapshots.go:349` `scopeIDs` 取 ctx 里的 observe scope，子会话与后台任务需要独立检查点标签，属 `internal/personal`）；D3 的“主会话审批链”与 Ask 队列实际在 `internal/wiring/chat_approver.go`（677 行，`:203` 提问），不是 `internal/chat`；D1 的“sugasdk 宿主显式打开”要新增 `pkg/sugasdk` 选项；入口判断（run/ACP/只读）落在 `internal/cli` 与 `wiring.Options`；`task send` 的 `Steer` 来源 `parent` 在 `personal/steer.go`（现只有 `SteerSourceKeyboard`，`:34`）；D6 事件字段在 `personal/tasks.go`。
- 影响: 架构表不能当任务拆分依据；实施时容易把审批排队塞进 `internal/chat`，造成 chat 与 wiring 的包归属漂移（GR108）。
- 建议: 架构表补 `internal/personal`（快照作用域、steer 来源、任务结束事件）、`internal/wiring/chat_approver.go`（Ask 队列/串行锁的归属，写明 `chat` 只提供“输入行上方提问并恢复”的展示钩子）、`pkg/sugasdk`、`internal/cli`；F5 的 `chat_approver.go` 加目录。

### ST2 [MEDIUM] CORE_CORRECTIVE 设计推翻了上游既有决定，却没有声明“取代/修订”

- 证据: 上游 `2026-10-13-subagents-design.md:10` 目标 2 “子 agent 默认只读，不能越过父会话的权限……带回的外部内容会使父会话被标记为污染”，`:20` 只读工具集；`subagent.go:144-148` 的代码注释明确写了“父会话的 chat 提问不复用：子 agent 可能在后台，提问会与用户眼前的内容脱节”。D3 恰好反过来（后台 worker 的 Ask 经主会话问出）。设计没有引用这两处，也没有写“取代”；上游设计与 AGENTS.md 入口都没有同步修订计划。同时对“污染传播”只字未提：worker 的 `shell_exec`/文件读取产生的外部内容是否使父会话标记 tainted、worker 与主会话共用还是各用一份 `ExternalOrigin`（`runtime.go:640` 的 `origin` 是主会话的），设计没有写。
- 影响: 违反 SR1101（偏离既有事实须显式引用并说明原因）；后续读者会看到两份互相矛盾的设计；外部来源保护是审批路径的一环，漏写属安全面缺口。
- 建议: 在“背景”或“决策”加一节“取代项”：列出上游 subagents 设计目标 2/只读段与 `subagent.go:144-148` 的取舍理由，并在实施计划里列“回写上游文档/注释”的任务；补污染传播与 `ExternalOrigin` 归属的一条决策或事实。

### ST3 [MEDIUM] CORE_CORRECTIVE 安全段未按 SR1301 逐项核对，默认开启的暴露面缺可核实事实

- 证据: “安全、数据、运维与回滚”只有权限上限、默认开启、并行冲突、数据、运维、回滚六条，没有 SR1301 的鉴权、注入、秘密、入参校验、资源归属的“已核对/不适用”。具体缺口：
  1. 入参校验/注入：D8 `cwd` 只写“必须是工作区或 `:rw` 目录之内的已有目录”，没有写符号链接、`..`、Windows 盘符/大小写（`/d` 不区分大小写）的处理，也没说复用 `resolveWrite`/`os.Root`（F10）；shell 的工作目录是 `cwd`，越界即越权。
  2. 资源归属：`task send` 的 `id` 必须只能指向本会话的任务；设计未写（`tasks.MaxRunning` 是按会话，`tasks.go:47-48`，归属校验沿用与否未说明）。
  3. 秘密：worker 的 shell 输出、改动清单里的“命令列表（截断）”会进 trace 与父会话，是否经现有 redact 未写。
  4. 默认开启：“ACP 交给宿主审批”缺可核实事实——`acp.go:84` 的 `AllowWrite: !readOnly` 意味着 gofer 以 ACP 拉起 suga 时默认就有 worker；gofer 一侧是否自动放行 `RequestPermission`（`scripts/acpprobe` 就是自动允许）决定了 worker 在 job 里是否等于无人审批的写+shell。该事实应在安全段写出（查 gofer ACP 客户端的处理或明确列为风险并给出配置口）。
  5. 受保护键：`agents.worker` 标 Protected 的决定是对的（设计写了），但 F11 把“`tasks.*` 全受保护”写成事实（见 ST8），而 `tasks.wake_on_exit` 实际不受保护，D3 的唤醒行为与之相关。
- 影响: 触及安全边界的候选必须有 SR1301 逐项记录；缺失不判 SECURITY 阻断是因为设计的主干（全部经主会话审批链、`ClampAllow`、`guardDangerous`、FileGuard）方向正确，缺的是记录与两处具体校验规则。
- 建议: 在安全段补 SR1301 五项表；D8 写明复用既有写入路径解析与 `os.Root`，并给出越界用例；`task send` 写明按会话归属；补 ACP/gofer 默认开启的事实核对或风险说明。

### ST4 [MEDIUM] CORE_CORRECTIVE “受影响项目：仅 suga” 与对公开包、ACP 契约的改动不一致

- 证据: 设计 `受影响项目` 行写“仅 suga”，并在 F12/D1 里让 sugasdk “显式打开才提供”。这是对 `pkg/sugasdk` 公开接口的新增（xhen 经它嵌入，AGENTS「三项目分工」第一条连接），还要求宿主“自备能问人的审批器”——这是对 xhen 的契约要求；另外 ACP 的 `RequestPermission` 标题带 worker 来源，是对 gofer/IDE 客户端的可见变化。设计把前者放进“待确认 ①”，但“受影响项目”和架构表都没体现。
- 影响: 三项目边界声明与实际接口变化不一致；AGENTS 要求“跨项目需要时扩展连接上的契约”，此处契约没被点名。
- 建议: “受影响项目”改为“suga；公开包 `pkg/sugasdk` 新增选项（xhen 使用方）、ACP 权限请求标题带来源（gofer/IDE 使用方，兼容：仅文本变化）”；架构表列出 sugasdk 选项的名称与默认值，并在“待确认 ①”里写明 xhen 需要做什么。此条不重议“默认开启”。

### ST5 [LOW] NON_CORE 扩围与范围表述需要在 Gate 上显式确认

- 证据: 用户 0.1 原话是“主子 agent 可以通信——让主 agent 中途插入消息给子 agent 调整需求或补充信息”。D7 把 `task send` 开放给**全部**后台子 agent（explore、research、fork），scope freeze 里也如实写了“只读子 agent……`task send` 对它们同样可用除外”，没有静默扩围；但用户原话的语境是可写子 agent。另“安全 1”写“相比现状，子 agent 多了 `guardDangerous`”，措辞像是改了只读子 agent，而 scope freeze 声明不改只读子 agent 的行为（只读子 agent 没有 shell，实际无影响）。
- 影响: 最小充分上，只给 worker 登记 `Deliver` 更小；现方案成本也低（后台子 agent 共用登记路径），不构成阻断。
- 建议: 在待确认事项里补第 ③ 项“`task send` 对只读后台子 agent 同样开放”供批准时确认；“安全 1”改为“worker 的审批链含 `guardDangerous`（只读子 agent 不变）”。sugasdk 默认关闭、`guardDangerous` 并入 worker 均在 scope freeze/D 条目内，不属于静默扩围。

### ST6 [LOW] CORE_CORRECTIVE 文件规模与代码组织没有写明拆分位置

- 证据（`wc -l`）: `internal/chat/chat.go` 962、`internal/chat/chat_input.go` 921、`internal/wiring/runtime.go` 978、`pkg/agentcore/tasks/tasks.go` 860、`internal/config/settings_registry.go` 819、`personal/snapshots.go` 601、`wiring/chat_approver.go` 677、`acpserver/policy.go` 580；`wiring/subagent.go` 454、`native/agent.go` 463、`native/task.go` 196。D3 的“输入行上方插入提问、答完恢复输入”最自然落在 `chat.go`/`chat_input.go`，`agents.worker` 键与入口判断可能落在 `runtime.go`/`settings_registry.go`，离 1000 行只剩 22–181 行。
- 影响: 设计没有给出新增代码的文件归属，计划阶段容易直接把增量塞进接近上限的文件（AGENTS/GR104）。
- 建议: 架构段补一句落点：worker 构建放新文件（如 `wiring/subagent_worker.go`）、审批队列放新文件（如 `wiring/approval_queue.go`）、chat 展示钩子放新文件；`chat.go`、`runtime.go` 只加连线。分层守卫 `pkg/agentcore/layering_test.go` 已覆盖 `native`/`tasks` 不引 `internal/*`，设计中 `Deliver func(text string) error`、`task` 的接口留在 `pkg` 内，符合分层，无发现。

### ST7 [LOW] CORE_CORRECTIVE 验证段与 AGENTS「验证」不完全对齐

- 证据: ① 设计“规范”段写“涉及 provider 协议之外的改动，也至少用真实模型跑一轮”，与 AGENTS 原文（涉及 provider 协议的改动才要求真实 provider）不同，是对规范的改写；设计“验证”里确实排了真实模型一轮，但引述应改回原文并另说明自愿加做的理由。② W1–W7 没有写明加进 `make smoke-go`（AGENTS 要求）；W2“输入内容恢复”必须用屏幕模型（`vtscreen_test.go`）断言，不能用字节流正则，设计未提。③ 反向验证只列 4 项（W1/W5/W4/W7），缺 W2（去掉恢复输入行）、W3（`cwd` 隔离）、W6（`guardDangerous`）、`agents.worker` 受保护、D8 越界校验。④ Windows：worker 的 `shell_exec` 与 `cwd` 在 Windows 的行为按 AGENTS 经 gofer exec job 在主机跑 `go test ./...`，设计未列。⑤ ACP 用 `acpprobe` 的步骤只写“跑一次”，没写 trace 要检查哪些字段。
- 建议: 改正引述；W 场景加入 `make smoke-go`，W2 指定屏幕断言；反向验证补齐上述项；加 Windows 主机验证一行。

### ST8 [LOW] NON_CORE 事实精度与暴露度基线

- 证据: F11 “`tasks.*` 是受保护键”不精确（见上表）；设计头部“事实（……main `05b51ae1`）”引用的是 0.2 文档提交而非代码基线，无法复核事实时点（最新 tag 为 `v0.61.0`，与“暴露度”行一致，`git describe` 已核对）；F3 引用 `catalog.go:224` 等行号我未逐一核。暴露度判 Full 的依据（公开 tag、触及审批路径）可核实，符合 SR1409，无发现。
- 建议: F11 改为“`tasks.max_running/max_duration/max_output_bytes` 为受保护键”；事实基线改写为代码 HEAD（文档提交之前的代码提交）。

## 其他核对项（无发现）

- SR1103：顶部有修订记录（0.1–0.3，含日期、作者、摘要）；用户原话两段均带日期，0.1 的 Q1–Q5 选项含义经 `c17827bc` 核对一致（Q4 A=沿用 `agents.*`、Q5 A=shell，与 0.2/0.3 一致；Q1 用户选“默认开启”即 B，设计保留“受保护键”建议，不矛盾）。validator 通过，状态行 `Draft 0.3 / 待评审`。
- SR1108/SR1408/SR1409：思考模式 RIGOROUS、核心目标、scope freeze（D1–D8 逐项）、`expansion_policy=DEFER_OR_REQUEST`、review budget（两轴、封顶两轮、第 2 轮后 ledger、三选一处置）、报告目录、停止条件齐全；暴露度 Full 并列出可核实事实；未写成低暴露或本机工具档，选择正确。
- 事实与决策区分：F1–F12 与 D1–D8 分节；待确认两项（sugasdk 默认关、Ask 无超时）在文末显式列出，没有当作既成事实。
- 最小充分：自动 worktree/锁/排队/单独上限均列为非目标；隔离由主 agent 安排；`task send` 复用 Steer、快照复用现有机制、不改存储格式。
- 分层：`pkg/agentcore` 内只有参数、接口与 `Deliver` 回调，接线在 `internal/wiring`，符合 AGENTS 分层。
- 三项目：run 不提供 worker、xhen/gofer 的使用方式在“受影响项目”有说明（缺口见 ST4）。
- 回滚：revert 或 `agents.worker: false`。

### SR1301 安全核对

- 鉴权（认证与授权）：部分——全部调用经主会话审批链、`ClampAllow`、`guardDangerous`、外部来源保护，方向正确；污染/来源状态归属见 ST2。
- 注入防护：待补——shell 在 `cwd` 下执行、`cwd` 路径校验规则见 ST3-1；外部来源保护对 worker 的口径见 ST2。
- 秘密不进日志/输出/仓库：待补——改动清单与命令列表的 redact 见 ST3-3。
- 入参校验：待补——`cwd`、`task send` 的 `id/message` 见 ST3。
- 资源归属校验：待补——`task send` 仅限本会话任务见 ST3-2。

## 覆盖缺口与限制

- 未运行测试、未执行 `acpprobe`、未查 gofer 对 `RequestPermission` 的实际处理（ST3-4 以此为据提出，需实施前核实）。
- spec/可执行性轴不在本轴范围（审批队列与回合时序、`Deliver` 的竞态、检查点跨回合的数据模型、Steer 与 worker 结束的边界）。

## 结论

PASS —— 无 `CORE_BLOCKING`。6 条 `CORE_CORRECTIVE`（ST1–ST4、ST6、ST7）与 2 条 `NON_CORE`（ST5、ST8），其中 ST1–ST4 须在计划批准前修正（架构表补全、取代上游决定的声明与污染传播、SR1301 逐项与 `cwd`/`task send` 校验规则、受影响项目与公开包契约）。

## 剩余风险与后续

- ST3-4：ACP 下默认开启 + 宿主自动放行会让 worker 在 gofer job 中等同无人审批的写与 shell；若核实后成立，需在 Gate 披露并由用户决定是否给 gofer 侧一个关闭口（不属于重议“默认开启”）。
- 第 2 轮后若仍有 `CORE_BLOCKING`，按设计所写交用户三选一。

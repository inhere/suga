<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 持续推回与判定小修 实施计划 standards 轴评审（第 1 轮）

## 评审目标与范围

- 目标: `docs/plans/2026-12-01-go-chain-plan.md`
- 候选: Git root `inhere-tools/suga`，candidate commit `3b66d1aa`，subject path `docs/plans/2026-12-01-go-chain-plan.md`
- 修订版本: Draft 0.1
- 评审轴: Standards/Governance（独立评审者，未参与计划编写）
- 评审者: Claude（standards 轴子 agent）
- 日期: 2026-12-01
- 思考模式: RIGOROUS；scope freeze 为计划本身的合同符合性、与设计 0.3 的范围/验证一致性、结构与仓库验证要求；不评审实现方案的正确性（spec 轴）
- 排除项: 不改计划、不提交、不跑测试；spec/可执行性细节只在影响合同项时提及

## 输入与方法

- 规范：`idevstd load --task review --thinking-mode rigorous`（BOUND，runtime 1.4.1，FULL，17 个资源，payload sha256 已核对）；另完整读 `plan-contract.md`、`plan-closure.md`。
- 被评对象全量读（第 1 轮）；对照设计 `docs/design/2026-12-01-go-chain-design.md` Draft 0.3（特别是“架构”“验证”两节）与 `AGENTS.md`。
- 读代码核对计划引用的符号、路径、行数：`internal/chat/{chat_go,chat_nudge,chat_turn,chat_input,steering}.go`、`internal/personal/{nudge,nudge_stall,turn_prompt,trace,segment_handoff,runner}.go`、`internal/originjudge/judge.go`、`internal/stalljudge/judge.go`、`internal/config/settings_registry*.go`、`internal/wiring/runtime_build.go`、`internal/cli/{run,nudge,chat}.go`、`Makefile`、`test/ptye2e/` 文件清单与行数。
- 运行 `idevstd script validate_document --kind plan docs/plans/2026-12-01-go-chain-plan.md`：`ok: true`，无错误（只证结构）。

## 验收标准

计划合同、Plan Closure 合同、SR1103/SR1108/SR1408、GR104/GR109/GR110、SR2002、SR1301、`AGENTS.md`“验证”与“项目编码规范”、设计 0.3 的范围与“验证”一节。

## 合同逐项核对

| 项 | 结果 |
|---|---|
| 思考模式 / 核心目标 / scope freeze / review budget / 停止条件 | 已有（第 7–10 行），RIGOROUS，与设计 Full 暴露度一致 |
| 修订记录与状态 | 已有，`Draft 0.1 / 待评审` |
| 目标与完成定义 | 已有（6 条）；见 PG3 |
| 范围、排除、授权、`host_or_non_offline_action` | 恰一个 `REQUIRED`，列了动作；见 PG5 |
| 输入与批准证据 | 设计提交 `ec031630`、批准记录 `f35369b1`、原话、ledger `46e0aefd`，均可在 git log 核实 |
| Capability Discovery 三表 | 三个固定 heading、列名、`CAP-01..09`、`NONE` sentinel 齐全；decision 取值 OWNER_EXTENSION/THIN_ADAPTER/DIRECT_REUSE 合法 |
| workspace baseline | Git root、branch、HEAD、status、expected symbols 已有，写明实施开始时重录；HEAD 应以计划提交 `3b66d1aa` 为准（回滚节已写） |
| fail-closed | 已有 |
| 波次与依赖 | W1–W6，依赖与单 agent 顺序执行写明 |
| 每任务 文件/动作/验证/完成标准/依赖 | 五项齐全；运行目录见 PG6 |
| 反向验证 | 每任务有；与设计清单比对见 PG1 |
| 回滚与恢复点 | 已有 |
| 人工 Gate | 计划批准、执行请求、推送发版另批；见 PG5 |
| 可追溯性 | D1–D7、待确认③、文档、全量 均映射到任务与验证；D7 chat 侧验证缺项见 PG2 |
| 完成 Gate 与 ≤8 行总结 | 已有 |
| 符号与路径存在性 | 计划“expected symbols”所列全部在代码中找到（`latestPlan` 在 `segment_handoff.go:134`，`nudgeShow` 在 `chat_nudge.go:82`，`taskWake` 为 `make(chan struct{}, 1)`，`len()` 可用）；`appendRequest`、`decideGoStep` 见 PG3/PG8 |
| 分层 | 不碰 `pkg/agentcore`；chat → personal 依赖方向为现状 |
| 单文件 ≤1000 行 | 见 PG4 |
| AGENTS.md 验证要求 | `-race ./...`、Windows `go test ./...`、`make smoke-go`（含 ptye2e 新场景与 trace 检查、反向验证）、真实 provider 一轮带工具调用（T6 chat `:go`）、阶段提交均已覆盖 |
| SR1301 安全清单 | 鉴权/授权：D6 受保护键已列入验证（已核对）；注入防护：不适用；秘密不进日志：不适用（无新增 secret 处理）；入参校验：`models.judge_thinking` 经 `ParseThinking`（已核对）；资源归属：不适用 |

## 发现

### PG1 [MEDIUM] CORE_CORRECTIVE 设计反向验证“问句不停（`asks` 单测）”未进入任何任务

- 证据: 设计“验证”一节反向验证清单含“问句不停（`asks` 单测）”（设计第 230 行）；计划 T3 反向验证只列 5 项（计划第 242 行），T1/T2/T4 也没有。完成定义第 5 条要求“设计列出的反向验证全部做过”。同类穷尽：其余 15 项设计反向验证均已分配（T1 `IgnoreQuota`；T2 上限/`judgeModelSpec`/`Protected`/`--injected`；T3 出口排队/扣下消息/`stopReq`/`go_stopped` 两次；T4 ⑬⑭⑮⑯⑰⑱）。
- 影响: 按计划实施会漏做一项反向验证，T6 完成 Gate 无法据第 5 条闭合。`asks` 有单测，不构成核心验收无验证手段，故非 CORE_BLOCKING。
- 建议: T3 反向验证加“`asks` 不停链（问句结尾或 `RunInputRequired`），对应单测失败”。

### PG2 [MEDIUM] CORE_CORRECTIVE 设计/目标要求的若干单测项在任务验证清单中缺失

- 证据:
  - 完成定义第 4 条与设计 D7“chat：`nudge.request` 为空（如 `--resume` 后）时用 `LatestTypedRequest`”；T3 动作 6 实现了，但 T3 验证清单（计划第 241 行）只有“`:go 文字` 追加请求”，没有空请求回退用例；可追溯性表 D7 → “chat 单测”无对应项。
  - 设计“验证”personal 部分列 `TurnToolOK`（设计第 219 行）；T1 的 `-run` 正则含 `TurnToolOK`，但用例清单（计划第 174 行）没有 `TurnToolOK` 的用例。
  - T1 的 `StallVerdict` 注释列六种 decision（含 `canceled`），T3 把 `canceled` 映射到 `judge_error`；T1 用例只覆盖五种，`canceled` 无用例。
- 影响: 实施者照清单写测试会漏掉这三处，D7 chat 侧与 `TurnToolOK` 只有实现没有验证。
- 建议: T3 验证加“`nudge.request` 为空时 `askStall` 与链判定收到 `LatestTypedRequest`”；T1 用例加 `TurnToolOK`（成功/失败/被拒调用计数）与 `StallJudge` 的 `canceled` 一例，或在 `StallVerdict` 去掉 `canceled` 与设计五种对齐。

### PG3 [LOW] CORE_CORRECTIVE 目标中的符号名与任务定义不一致

- 证据: 完成定义第 1 条写“`decideGoStep`、`goStopCode` 的单测”（计划第 23 行）；T3 定义的是纯函数 `goStopCode` 与出口方法 `s.goChainStep(...)`（第 225、231 行），全文没有定义 `decideGoStep`（设计用的是 `decideGoStep`）。T3 的 `-run` 正则 `GoChain|GoStop|...` 也不含 `DecideGoStep`。
- 影响: 验收按名字找测试时对不上，属于实现唯一性的细节不一致。
- 建议: 统一一个名字（沿用设计的 `decideGoStep`，或在计划写明 `goChainStep` 即设计的 `decideGoStep`），并给出其签名与返回（推回 `*steerTurn` / 停止码）。

### PG4 [MEDIUM] CORE_CORRECTIVE 测试文件行数约束未覆盖 ptye2e 文件，`fakellm_test.go` 有越界风险

- 证据: `test/ptye2e/fakellm_test.go` 现 853 行，`test/ptye2e/chat_nudge_test.go` 现 574 行；T4 要在前者加 `goplan` 模式（计划步骤、`[收工检查]`/`[继续]` 分支、`update_plan`、审批工具），在后者“或新文件”加 6 个场景。计划的行数约束（第 109 行）只列 `chat_go.go`、`chat_turn.go`、`providers.go`。仓库已有按主题拆分的先例：`fakellm_origin_test.go`、`fakellm_rewind_test.go`、`fakellm_batch3_test.go` 等。GR104 / AGENTS.md 单文件 ≤1000 行。
- 影响: 照计划实施可能把 `fakellm_test.go` 推到 1000 行附近或之上，场景若加进 `chat_nudge_test.go` 也可能越界。
- 建议: T4 定死 `goplan` 模式放新文件 `test/ptye2e/fakellm_gochain_test.go`，场景放新文件 `test/ptye2e/chat_go_chain_test.go`（去掉“或”）；行数约束补上这两个现有文件与 `settings_registry.go`（799）。

### PG5 [MEDIUM] CORE_CORRECTIVE 执行请求 Gate 未覆盖“授权”一节列出的全部出机器动作

- 证据: “授权”一节 `host_or_non_offline_action=REQUIRED` 列了三类动作：主机 worktree/合并/清理、子 agent 与真实 provider/stall 评测调用模型（联网、产生费用）、Windows 主机 job（计划第 49–52 行）；但“授权”一行与“人工 Gate”第 2 条（第 48、293 行）只写“覆盖 worktree、本地提交、合并到本地 main 与清理”，没有真实 provider 验证、stall 评测与 Windows 主机 job。计划合同：外部动作 Gate “批准时逐项列出目标”。另 T6 还会关 issue、提交 tracker，也未在 Gate 中列出。
- 影响: 用户按 Gate 2 的措辞批准时，T6 的付费模型调用与主机 job 是否在授权内不清楚。
- 建议: Gate 2 与“授权”一行逐项列出与 `host_or_non_offline_action` 相同的动作清单（含真实 provider 验证与 stall 评测的目标模型、Windows 主机 job、关 issue 与 tracker 提交）。

### PG6 [LOW] CORE_CORRECTIVE T2–T6 的验证命令未写运行目录，T2/T3 命令缺 `TMPDIR`

- 证据: 只有 T1 写“运行目录 worktree 根”（第 172 行）；T2（第 191–196 行）、T3（第 241–243 行）、T5（第 265 行）未写；T2/T3 的 `go test` 没带前置检查里约定的 `TMPDIR=/tmp/sgotmp/gochain`（第 105 行），T1/T4 带了。计划合同要求“命令写明运行目录（相对 Git root）”。
- 影响: 子 agent 逐任务执行时可能在主仓库而非 worktree 跑，或用默认 TMPDIR。
- 建议: 在“前置检查”统一声明“T1–T5 所有命令运行目录为 worktree 根 `.worktrees/gochain`，`go test` 一律带 `TMPDIR=/tmp/sgotmp/gochain`”，或逐任务补齐。

### PG7 [MEDIUM] CORE_CORRECTIVE `config set` 非法值“经真实分发覆盖”的完成标准没有对应文件与命令

- 证据: T2 完成标准写“`suga config set models.judge_thinking bogus` 报错（单测经真实分发覆盖）”（第 197 行），但 T2 文件只列 `internal/config` 的测试，验证命令只跑 `./internal/config/`（第 192 行）；真实命令分发的测试在 `internal/cli`（现有 `config_protected_test.go`、`config_origin_judge_test.go`、`config_test.go` 用 `"config", "set"` 走分发）。GR110。
- 影响: 完成标准不可由列出的命令验证。
- 建议: T2 文件加 `internal/cli/config_protected_test.go`（或 `config_origin_judge_test.go`）的一例，验证加 `go test -race ./internal/cli/ -run '<该用例名>'`。

### PG8 [LOW] SUGGESTION 若干实现细节宜在计划里写死

- `appendRequest` 在代码中不存在（`grep` 无结果），T3 动作 6 写得像现有函数；宜写明是 `chat_go_chain.go` 新增的私有函数及其拼接规则（设计 D7：原请求 + 换行 + `（用户追加：…）`）。
- T1 动作 4 以“若 `nudgeTraceParts` 对未知 action 显示异常”为条件；现有 `nudgeTraceParts`（`trace.go:560`）只输出 `rule/action/evidence`，`reason`、`pushes` 一定不显示，条件实际已成立。宜改为无条件“加 `go_stopped` 分支显示 reason 与 pushes”，并给 T1 加一例。另 `RecordNudgeStop` 用 `name=go`，现有 nudge 事件为 `turn`/`judge`，宜确认 trace 的消费方（ptye2e 检查、评测脚本）不按 name 过滤。
- T2 的 cli 用例：`nudgeAfterTurn` 只收 `prompt` 参数，选择逻辑在 `run.go:489`；只测 `nudgeAfterTurn` 覆盖不到 `--injected` 分支。宜写明走 `TestRunNudgeEndToEnd` 同类的 run 路径，或把选择抽为小函数后测试。
- T3 动作 2 新增“injected 非推回回合开始时若 `chain.active` 则以 `pending` 结束链”，设计 D3/D4 只在出口判 `pending`；宜注明这是出口判定后残余窗口的兜底（对应 R2-11 类情形），或删去，以免多出一个决定点。

## 覆盖缺口与限制

- 只读核对；未运行任何测试或构建。
- 实现方案的正确性（停止码顺序、预判与终判一致性、并发读写 `stopReq`）属 spec 轴，此处未深评。
- `goChain` 内含 `atomic.Bool`，`nudgeState` 现为 `chatState` 的值字段（`chat_turn.go:135`）；只要不复制 `nudgeState` 即可，留给实施时 `go vet` 把关。

## 结论

PASS。无 `CORE_BLOCKING`。PG1–PG7 为 `CORE_CORRECTIVE`，其中 PG4 属结构约束，按评审合同应在计划批准前修正；其余建议在批准前一并修订。

## 剩余风险与后续

- 修订后若只涉及上述纠正，不改变用户可见结果或外部接口，按 ledger 2.2.0 无需纠正确认轮；修订内容在 Gate 处按“未复核修订”披露。
- 实施时注意 `fakellm_test.go` 与 `chat_nudge_test.go` 行数，以及 T6 真实 provider 验证的授权措辞。

## 第 2 轮（Draft 0.2，a0ac59e3）

### 评审目标与范围

- 候选：Git root `inhere-tools/suga`，candidate commit `a0ac59e3`，subject `docs/plans/2026-12-01-go-chain-plan.md`，Draft 0.2。
- 评审轴：Standards/Governance，确认轮；评审者 Claude（standards 轴子 agent，未参与 0.2 修订）；日期 2026-12-01；思考模式 RIGOROUS。
- 只核对 PG1–PG8 的处理、0.2 新增内容（T3/T4 既有测试适配许可、授权清单、新文件与行数、运行目录）的规范问题，以及与设计 0.3 的边界；不重评第 1 轮已 PASS 的项，不评实现正确性（spec 轴）。不改计划、不提交、不跑测试。

### 输入与方法

- `idevstd load --task review --thinking-mode rigorous`：BOUND，runtime 1.4.1，FULL，17 个资源，payload sha256 `6fd93d67…c157` 已核对；另完整读 1.4.1 的 `plan-contract.md`。
- 读 `git diff 3b66d1aa a0ac59e3 -- <subject>` 与 0.2 全文；对照设计 0.3 全文。
- 代码核对：行数（`chat_go_test.go` 908、`chat_input.go` 917、`chat.go` 957、`settings_registry.go` 799、`fakellm_test.go` 853、`chat_nudge_test.go` 574）；`tasks.Manager.HasNotices` 存在（`pkg/agentcore/tasks/tasks.go:770`，chat 依赖 pkg 方向合规）；`TestChatGoNudge` 在 `chat_nudge_test.go:248`；`chat_go_test.go:643-656` 为 bare `:go` 用例；`chat_turn.go:459-464` 为 `turnEnd.exited` 分支，与设计 D4“二次 Ctrl-C”一致；`internal/i18n/i18n_test.go` 有 `TestCatalogParity` 等；`internal/cli/run.go` 的选项类型为 `personalOptions`（非计划写的 `runOptions`）；`internal/cli` 现有受保护测试顶层名为 `TestConfigProtected`。

### PG1–PG8 处理核对

| 项 | 0.2 处理 | 结论 |
|---|---|---|
| PG1 `asks` 反向验证 | T3 反向验证加“去掉问句停止（`asks`）” | 关闭 |
| PG2 漏列单测 | T3 验证加 `nudge.request` 为空时用 `LatestTypedRequest`；T1 加 `TestTurnToolOK` 三例、`TestStallJudge` 含 `canceled` 共六例 | 关闭 |
| PG3 符号名 | 定义 `goStopCode`、`decideGoStep` 签名，出口为 `goChainExit`；`-run` 含 `TestDecideGoStep` | 关闭（`goChainUpdate` 未定义见 PG2-S1） |
| PG4 新测试放新文件 | `fakellm_gochain_test.go`、`chat_go_chain_test.go` 定死；T4 完成标准含三文件 ≤1000 行 | 关闭；同类补充见 PG2-2 |
| PG5 授权逐项 | “授权”一节逐项列出 worktree/合并、子 agent、主机 job、真实 provider（含目标模型）、关 issue 与 tracker | 部分：“人工 Gate”第 2 条未同步，见 PG2-1 |
| PG6 运行目录与 TMPDIR | T1–T6 均写运行目录；T2/T3 命令前缀统一 `TMPDIR` | 关闭 |
| PG7 真实分发 | T2 文件加 `internal/cli/config_*_test.go`，验证加 `go test ./internal/cli/ -run 'ConfigSet.*JudgeThinking|StallRequest'` | 关闭（测试名见 PG2-S2） |
| PG8 建议项 | `appendRequest` 写明为新增私有函数及拼接；trace 分支无条件并核对 `name` 消费方；`stallRequest` 抽函数可测；injected 回合开始结束链保留并写理由 | 前三项关闭；第四项见 PG2-3 |

### 0.2 新增内容核对

| 项 | 结果 |
|---|---|
| T3/T4 既有测试适配许可 | 逐个列出测试名与行号（已核对存在），要求不删原内容断言、写进提交说明；其余只允许签名机械修改。适配理由来自设计 D1（bare `:go` 开链），未越界 |
| 授权清单与 `host_or_non_offline_action` | “授权”与 `REQUIRED` 列表一致；关 issue、tracker 提交是本机动作，不入出机器清单，合理 |
| 新文件与行数 | 新文件均在设计“架构”的 chat/ptye2e 落点内；行数见 PG2-2 |
| 运行目录 | 全部任务已写 |
| 停止行文案与颜色、`usage.go` | 与设计 D4 一致（`⏹ :go 已停止：<原因>`，`plan_done/judge_done/done` 普通色） |
| Esc 显示、SIGINT/二次 Ctrl-C 不显示 | 与设计 D3 第 1 行、D4 一致 |
| `HasNotices` 只查不取 | 复用 `pkg/agentcore/tasks` 公开方法，分层合规，未改 `pkg/agentcore` 接口 |
| 设计边界 | 除 PG2-3 外未见越界；`StallVerdict` 多一个 `canceled`（设计写五种）第 1 轮已讨论，映射到 `judge_error`，有单测，可接受 |
| SR1301 | 与第 1 轮相同：`models.judge_thinking` 受保护与 `config set` 真实分发已覆盖（已核对）；其余不适用 |

### 发现

#### PG2-1 [MEDIUM] CORE_CORRECTIVE “人工 Gate”第 2 条未随授权清单更新（PG5 上轮未穷尽）

- 证据：计划第 329 行仍为“执行请求：覆盖 worktree、本地提交、合并到本地 main 与清理”；第 49–54 行“授权”已逐项列出子 agent 调用 provider、Windows 主机 job、真实 provider（stall 评测与 chat `:go`）、关 issue 与 tracker 提交。计划合同：外部动作批准时逐项列出目标。
- 影响：用户按 Gate 段措辞批准时，付费模型调用与主机 job 是否在授权内仍有两种读法。“授权”一节已写全、T6 需执行请求才动，不构成越权，故非 CORE_BLOCKING。
- 建议：Gate 第 2 条改为“执行请求：逐项覆盖‘授权’一节所列动作”，或照抄该清单。

#### PG2-2 [LOW] CORE_CORRECTIVE 行数约束未覆盖 0.2 新纳入修改的大文件（PG4 同类）

- 证据：0.2 让 T3 修改 `chat_go_test.go`（现 908 行，三处适配），并改 `chat_input.go`（917）、`chat.go`（957）；前置检查第 115 行与 T3 完成标准（第 274 行）只列 `chat_go.go`、`chat_turn.go`、`providers.go`。新文件 `chat_go_chain_test.go` 要承载约 20 类用例，也未设上限。GR104 / AGENTS.md。
- 影响：改动量预计小，越界概率低，但完成标准无法据此核对结构约束；按评审合同结构项须在批准前修正。
- 建议：T3 完成标准补“`chat_go_test.go`、`chat_input.go`、`chat.go`、`chat_go_chain.go`、`chat_go_chain_test.go` 均 ≤1000 行”；`chat_go_test.go` 的适配不新增用例。

#### PG2-3 [LOW] CORE_CORRECTIVE T3 动作 3 新增的“injected 非推回回合开始时以 `pending` 结束链”在设计外、且无验证

- 证据：设计 D3 第 5 行、D4 只在推回出口判 `pending`；D1 只规定键盘回合开新链时以 `user` 结束。计划第 254 行保留该分支并写了理由（PG8 第 4 点），但 T3 验证清单（第 271 行）与反向验证都没有对应用例，也没写此处是否记 `go_stopped`、是否显示停止行。按出口逻辑，出口推回后下一回合必是推回回合、出口停链后 `active=false`，该分支没有可举出的触发路径。
- 影响：多一个未在设计中出现的停链与记录点；实施者对“记不记、显不显”有两种做法，且无测试兜住。不改变核心验收，非 CORE_BLOCKING。
- 建议：按删除优先删去该分支（SR1403/SR1405）；若保留，写明“记 `go_stopped`（`pending`）、不显示”并加一例单测，修订记录注明这是设计外的兜底。

#### PG2-S1 [LOW] SUGGESTION `decideGoStep` 的返回类型 `goChainUpdate` 未定义

- 证据：第 247 行签名返回 `next goChainUpdate`，计划未给字段；第 251 行说明它含 `pushes/stalls/base`。
- 建议：补一行 `type goChainUpdate struct { pushes, stalls int; base personal.PlanSnapshot }`（或注明字段由实施定）。

#### PG2-S2 [LOW] SUGGESTION 小处名称与条件写实

- T2 动作 3 写 `opts runOptions`，实际类型为 `personalOptions`（`run.go:123`）；改名即可。
- T2 的 cli 用例若加为 `TestConfigProtected` 的子测试，`-run 'ConfigSet.*JudgeThinking'` 选不中；写明新顶层测试名（如 `TestConfigSetJudgeThinking`）。
- T3 波次末“`go test ./internal/i18n/...`（若有 catalog 完整性测试）”：已有 `TestCatalogParity`，去掉条件，写 `-run TestCatalog`。
- 前置检查第 119 行“既有测试只允许两类改动”可能被理解为禁止在既有表格测试加行（T2 `settings_protected_test.go` 加一行、T1 `TestNudgeTraceParts` 加例）；注明“新增用例不受此限”。
- 推回行设计写 `⚠ <证据> · :go 继续中…`，计划拼接为空格；按设计加 ` · `，或注明沿用现有分隔。

### 覆盖缺口与限制

- 只读核对，未运行测试或构建；未评实现方案正确性（spec 轴）。
- 未变章节（Capability Discovery、波次、回滚、可追溯性）沿用第 1 轮结论。

### 结论

PASS。无 `CORE_BLOCKING`。PG1–PG4、PG6–PG8 已到位；PG5 部分到位（PG2-1）。新增 PG2-1 至 PG2-3 为 `CORE_CORRECTIVE`（不改变用户可见结果或外部接口，`user_visible_effect: false`），PG2-2 属结构约束，与 PG2-1、PG2-3 一并在计划批准前修订；PG2-S1、PG2-S2 为建议。

### 剩余风险与后续

- 上述修订为纠正，不需要再开确认轮；在计划批准请求中按“未复核修订”披露。
- 实施时关注 `chat_go_test.go`、`chat_input.go`、`chat.go` 行数。

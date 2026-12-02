<!-- template_id: review; template_version: 1.2.0 -->
# 可写子 agent（worker）设计 评审（standards 轴，第 2 轮）

## 评审目标与范围

- 目标: `docs/design/2026-12-02-writable-subagent-design.md`（Git root `inhere-tools/suga`，candidate commit `2649a46a`）
- 修订版本: Draft 0.4
- 评审者: Claude（独立 standards/governance 轴评审者，未参与本文档起草）
- 日期: 2026-12-02
- 排除项: spec/可执行性轴；用户已记录的决定不重议；不改设计、不提交、不运行 go test。

## 输入与方法

- 规范加载：`idevstd load --delivery semantic --accept-delta --workspace . --task review --agent claude --consumer-mode --thinking-mode rigorous`，exit 0，`binding_status=BOUND`，`status=FULL`，17 个资源；读 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`，`sha256sum` 与 `payload_sha256`（`6fd93d67…`）一致，hash=VERIFIED。另读 `AGENTS.md` 要点、第 1 轮 `standards-review.md`。
- 结构校验：`idevstd script validate_document --kind design` → `ok: true, errors: []`。
- 全文读 0.4；`wc -l`、`git log`、`settings_registry.go`、gofer `RequestPermission` 位置做了抽查。

## 第 1 轮发现关闭情况

| ID | 状态 | 依据 |
|---|---|---|
| ST1 架构表漏模块 | CLOSED（有小缺口，见 ST2-5） | 架构一节按包列出 native/tasks/wiring/chat/acpserver/personal/config/sugasdk/cli；`chat_approver.go` 归 wiring，chat 只放队列与接线 |
| ST2 取代上游决定 | CLOSED | 新增“与上游设计的关系”：点名取代 subagents 设计只读条款与 background-fork 非目标，说明 `subagent.go:144-148` 前提不成立；污染传播沿用 `markTainted`，外部来源归属见 D3.2 |
| ST3 SR1301 逐项 | CLOSED（披露缺口见 ST2-2、ST2-3） | 安全一节 9 条：权限上限、默认开启、并行、路径（`EvalSymlinks`、`..`、Windows 大小写，D10）、`task send` 本会话归属、脱敏、数据、运维、回滚；F13 补了 gofer 行为（`runner.go:938` 处 `RequestPermission` 的 off/ask/strict 三档，位置已核） |
| ST4 受影响项目 | CLOSED | 头部列出 gofer（ACP 标题带来源）与 xhen（`Options.Workers`，默认 false，宿主自备审批器）两处契约 |
| ST5 task send 扩围 | CLOSED | 待确认 ③ 已补；安全 1 改为“比现有只读子 agent 多一层 `guardDangerous`” |
| ST6 文件规模 | CLOSED（有小缺口，见 ST2-5） | 新代码放 `subagent_worker.go`、`write_ledger.go`、`chat_question_queue.go`、`session_approval.go`；`runtime.go` 978、`chat.go` 962、`chat_input.go` 921 标注只加接线；分层（`pkg` 只放参数与接口）无发现 |
| ST7 验证对齐 | CLOSED（有小缺口，见 ST2-4） | 引述改为“不涉及 provider 协议，但新增能力，所以跑真实模型”；W1–W12 全部进 `make smoke-go`，W2 指定 vtscreen；反向验证扩到 W1–W9、W12、`cwd`；Windows 主机验证与 ACP 不自动允许客户端均已写入 |
| ST8 事实精度 | PARTIAL | F11 已改正（受保护键仅 `max_running/max_duration/max_output_bytes`，`tasks.wake_on_exit` 不是，已核）。但“代码基线 `c02c26c1`”仍是 0.3 文档提交（`docs(design): writable subagent draft 0.3`），不是代码提交；该时点代码 HEAD 为 `b9cfc1b2`。NON_CORE，改一个哈希即可 |

## 事实核对（本轮抽查）

| 项 | 结论 | 证据 |
|---|---|---|
| 文件规模 | 一致 | `runtime.go` 978、`chat.go` 962、`chat_input.go` 921、`chat_approver.go` 677、`acpserver/policy.go` 580、`personal/undo.go` 547（undo_*.go 各 ≤438）、`subagent.go` 454、`snapshots.go` 601、`tasks.go` 860、`settings_registry.go` 819 |
| F11 | 一致 | `settings_registry.go:195-197` 受保护；`:199-205` `agents.*` 均未受保护，`agents.worker` 属新增受保护键，与设计一致 |
| F13 | 位置一致 | gofer `internal/runner/acp/runner.go` `RequestPermission` 注释描述 off/ask 行为，与设计相符；strict 档与默认档未逐行核 |
| F18 | 一致 | `DenialLimit = 3` |
| 其余 F1–F12、F14–F17 | 沿用第 1 轮与 spec 轴，未重复核 | — |

## 新发现

### ST2-1 [LOW] NON_CORE D7 写入账本是最小充分的超出项，其影响面披露不全

- 证据: 用户原话是“隔离和冲突是主 agent 安排的问题，不是把能力去掉”。D7 在此之外新增一份进程内账本，并让**主会话**的文件工具也可能因“别人改过、你没读”而被拒（影响现有主会话行为，不只是 worker）。它来自第 1 轮 SF8，在 scope freeze 列了 D7，待确认 ⑥ 也列了，所以不是静默扩围；但 ⑥ 只写“没读过别人写过的文件就写会被拒绝”，没说主会话也受约束，没给“只警告不拒绝”的更小选项，非目标里仍写“文件锁、写入排队”而账本在效果上接近写锁。
- 影响: 最小充分（SR1403/1405）可由用户在 Gate 决定，当前披露略窄。
- 建议: ⑥ 改成“账本同样约束主会话的文件工具；可降级为仅在结果里提示而不拒绝”，供批准时选；非目标措辞区分“不做锁/排队，只做覆盖检测”。

### ST2-2 [MEDIUM] CORE_CORRECTIVE worker 问题的回答会放大主会话的权限，未进安全段与待确认

- 证据: D3.1“回答 always 时，写进主会话的会话规则”；D3.3“worker 触发的目录外询问，回答后加到主会话的附加目录（SF15）”。即用户对一个后台 worker 的一次回答，会让**主会话**之后的同类调用不再询问、并获得目录外写入范围。这是对用户决定“审批交主 agent”的合理实现，但属于权限面的外溢：用户看到的提示是 `[worker: …]`，回答 always 的范围是否意识到会覆盖主会话，没有写；“安全 1/2”和“待确认”均未提这一点。
- 影响: SR1301 授权项缺“回答的作用域”一条记录；用户批准时看不到这个外溢。
- 建议: 安全一节加一条“always 与目录外回答作用于主会话，范围为 <绝对路径/规则目标>”；问题提示明确写出作用范围；待确认加 ⑦ 请用户确认这一语义（或改为只作用于该 worker）。

### ST2-3 [LOW] NON_CORE 默认开启 + gofer off 模式的风险仍只在安全段陈述，未进 Gate

- 证据: 第 1 轮残余风险要求：若 gofer 的 `RequestPermission` 自动放行，需在 Gate 披露。0.4 在安全 2 写了“gofer 的 off 模式下全部放行，与主 agent 相同”，F13 有事实，但没写 gofer 的**默认**模式是什么，待确认事项没有该项；用户决定“默认开启”不重议，仅需披露。
- 建议: 查明 gofer 默认审批模式并写入 F13；待确认加一条“以 ACP 被 gofer 拉起且 off 模式时 worker 等同无人审批的写 + shell，是否需要 gofer 侧关闭口”。

### ST2-4 [LOW] NON_CORE 验证一节的“每项反向验证”与实际清单有出入

- 证据: 处理表称“每项反向验证”，反向验证清单缺 W10（Ctrl-C）、W11（kill 撤问题）、`agents.worker` 受保护、D10 其余分支；且 W4（不同 `cwd` 并行写入都成功）与“去掉账本检查”配对不成立——去掉账本检查不会让 W4 失败（那是 W5 的断言），W4 应配“去掉 `cwd` 作为工作区根”。ACP 用例仍未写明检查 trace 的哪些字段。
- 建议: 补齐 W10/W11 的破坏点，W4 改配对；处理表措辞改为实际覆盖范围。

### ST2-5 [LOW] NON_CORE 架构与文件规模的残余缺口

- 证据: D9 要求 steer 来源 `parent`（`personal/steer.go`，437 行）、D8 事件字段（`personal/tasks.go`）、F17 diff 渲染（`internal/chat/diff.go`）、子会话快照器接线（F9：`wiring/capabilities.go:455-457` 现为 nil）均未出现在架构一节；`tasks.go` 860 行要加 `Deliver` 与状态标签、`settings_registry.go` 819 行，却没像 `runtime.go` 那样标“接近上限”。D4.3 的“取消当前输入读取、保存半行与光标、重新发起读取”实质落在 `chat.go`（962）/`chat_input.go`（921）的输入循环里，与“只加接线”的说法有张力，余量仅 38/79 行。
- 建议: 架构补上述文件；把 D4.3 的输入循环改动明确放进新文件（例如 `chat_idle_ask.go`），并写明 `tasks.go` 的增量也放新文件。

## 其他核对项（无发现）

- 事实与决策分节、待确认六项（① sugasdk、② 等待与计时、③ send 对只读子 agent、④ ACP 挂起、⑤ 拒绝 `:undo`/`:rewind`、⑥ 账本）均对应 D 条目，披露齐全；idle 抢占（D4.3）和 ACP 挂起是 Q6=A（Ask 由人回答）的最小充分实现，未发现替代的更小方案；`:undo`/`:rewind` 在 worker 运行时被拒，是 SF3 的保守处理，已披露。
- SR1103：修订记录 0.1–0.4 与用户原话齐全；第 1 轮处理表逐条映射。
- SR1108/SR1408/SR1409：思考模式、核心目标、scope freeze（D1–D10）、`expansion_policy`、review budget、暴露度 Full 与依据，均符合。
- 分层：`pkg/agentcore` 内仅参数、接口与回调，接线在 `internal/wiring`；新文件均在各自包内，无反向依赖。
- 回滚：revert 或 `agents.worker: false`。

## 覆盖缺口与限制

- 未运行测试、`acpprobe`；gofer 默认审批模式与 strict 档未逐行核（见 ST2-3）；F1–F10、F14–F17 沿用上一轮与 spec 轴核对。

## 结论

PASS —— 无 `CORE_BLOCKING`。新发现 5 条：1 条 `CORE_CORRECTIVE`（ST2-2）、4 条 `NON_CORE`（ST2-1、ST2-3、ST2-4、ST2-5）。第 1 轮 ST1–ST7 CLOSED，ST8 PARTIAL（基线仍是文档提交）。ST2-2 建议在计划批准前写入安全段与待确认。

## 剩余风险与后续

- 用户批准前应看到：账本影响主会话（ST2-1）、worker 回答作用于主会话（ST2-2）、gofer off 模式下无人审批（ST2-3）。

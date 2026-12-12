<!-- template_id: design; template_version: 1.2.0 -->
# suga 宿主核心抽取设计

> 状态：Draft 0.4 / 第 3 轮两轴 PASS 后纠正修订，待人工计划 Gate；Q1–Q3 已确认
>
> 跟踪：issue `suga-5ih1`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-12 | Claude | 初稿：chat 的非界面宿主职责下沉为 `internal/host`；`tools.Question` 加类别与可选回答；进程登记支持一个进程托管多个会话；chat、ACP、run 接入，web 在其上实施 |
| 0.2 | 2026-12-12 | Claude | 第 1 轮两轴均 BLOCKED 后修订，并吸收调研 [2026-12-12-agent-host-architecture-survey.md](../research/2026-12-12-agent-host-architecture-survey.md)：<br>- 会话锁改为进程内持有表 + ctx 携带持有凭据，ACP 每回合新开 runtime 不再自锁（HS-1、HG-1）；<br>- ACP 本期不执行 hooks（含 PreToolUse），危险类守卫在 ACP 维持拒绝，删去原 D6、Q1、Q2（HS-2、HS-3、HS-12、HG-2、HG-7）；<br>- 前端接口重定：`Activity`（任意按键）、`Cancel` 只取消回合、`Submit` 同步返回是否被接受、`State` 为整份快照、`Ask` 的 `Question` 带 ID 与 CallID，回合必以 `turn_end` 收尾，新增 `turn_input`，事件带 `MessageID`（HS-4、调研 §5.1）；<br>- `Option` 改为类别枚举，按调用生成；undo/rewind 确认留在前端；宿主命令只下沉“回合中禁止”规则（HS-9、HS-10、HG-3、HG-4）；<br>- 多槽补槽号、临时文件、分配互斥、Kind；身份按托管会话而非子会话（HS-7、HS-8）；<br>- ACP 生命周期补 resume/close、同连接重复 load、接管；空闲投递回执与 hops；ACP 统一从前端接口出事件（推理、工具结果）（HS-5、HS-6、HS-11、调研 §5.1-7）；<br>- S2 事实更正、守卫清单、GR109 写路径、S5 前补 characterization、runner.go 拆分、run 只换 Open（HG-5、HG-6、HG-8–HG-10、HS-13–HS-16） |
| 0.3 | 2026-12-12 | Claude | 第 2 轮（spec BLOCKED、standards PASS）后修订，未另行评审：<br>- 回合中退出改为 `Close` 先标记 exiting、Inbox 停止取输入、再取消回合，回合结束按“退出”处理（HS2-1）；<br>- 托管会话标记的 ctx 键定义在 personal，后台任务启动时显式带入（HS2-2）；<br>- 持有凭据检查列全四处取锁点（HS2-3、HG2-1）；<br>- gc 维护窗口按实际行为描述：有任何登记即整体拒绝（HS2-4）；<br>- ACP 工具事件出口的字段、时序、worker、脱敏截断与现状一致（HS2-5）；<br>- `State` 不映射到 ACP（后置），Q2 列全 ACP 新增出站内容；`MessageID` 不经 sugasdk 转发（HG2-3、HG2-4、HG2-6）；<br>- GR109 表更正：会话锁随进程退出释放；断开客户端记 Warn（HG2-2）；<br>- `Activity` 不刷新空闲计时；ACP load 先 Open 再回放；补反向验证与兼容说明（HS2-6） |
| 0.4 | 2026-12-12 | Claude | 第 3 轮（用户批准的续评轮，两轴 PASS）后的纠正修订，不另评：<br>- 退出序列在回合收尾结束后、于会话所属 goroutine 上执行；exiting 期间 `Submit` 一律不接受，已插入的 send steer 由退出序列按 discarded 结算（HS3-1）；<br>- 后台任务的 ctx 位置更正为 `pkg/agentcore/tasks/tasks.go:316`；托管会话 id 由 wiring 的子 agent 执行器补写，agentcore 不改（HS3-2、HG3-1）；<br>- `MessageID` 补测试（HG3-2）；<br>- Gate 一节写明第 3 轮由用户批准（HG3-3） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：把“驱动会话”的职责集中到一个不依赖终端的宿主核心里，chat、ACP、run 与后续的 web 都是它的前端；终端 chat 的用户可见行为不变。
- 来由：用户 2026-12-12 在 web 设计 0.6 评审受阻后提出“是不是要先做一期准备工作，设计将共用的抽出来，web、chat、acp、run 共用”，并同意“先写宿主核心抽取设计、web 设计暂停”；随后要求参照 AG-UI 等协议检查事件遗漏（调研文档见修订记录）。
- 平台化依据：用户明确要求共用（SR1405.1）；宿主职责已在 chat、ACP、run、SDK 中重复或缺失，web 是又一个使用方。
- 实施范围（scope freeze）：见“范围与非目标”。web 本身不在本设计实施范围内。
- 暴露度：Full。suga 是公开仓库，`release.yml` 在 tag 上发布，已发布至 `v0.66.1`；本项改公开包 `pkg/agentcore/tools`、改进程登记目录格式、改 ACP 会话的行为（登记、持锁、插话），涉及审批这一安全边界。
- review budget：两轴（spec、standards）评审，建 ledger（`docs/review/2026-12-12-session-host-core/review-ledger.json`）。第 1 轮两轴 BLOCKED；第 2 轮 standards PASS、spec 仍有 1 个 `CORE_BLOCKING`（HS2-1），0.3 为其修订，是否再评由用户决定。
- 停止条件：第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户，不自动进第 3 轮。

## 背景与目标

suga 现在有四个宿主：交互 chat、ACP server、一次性 run、嵌入 SDK（xhen 用）。完整的宿主逻辑只长在 chat 里（`internal/chat`，52 个非测试文件，约 2.8 万行），而且和终端对象缠在一起：

- `chatState`（`chat_turn.go:27-147`）同时持有渲染器、输入源与全部宿主状态；
- `chatInputSource`（`chat_input.go:81-212`）既是行编辑器，又是投递队列、投递状态机、任务唤醒的容器，共用一把锁。

结果：

- ACP 缺进程登记、插话、续开检查、交互打标、hooks、空闲整理；后台任务结束不唤醒。gofer 经 ACP 拉起的会话因此收不到 `suga send`，`suga ps` 看不到。
- ACP 前端不转发思考增量，工具结果只发状态不发内容（工具上报来自权限 hook）。
- 会话打开逻辑有四份（chat、run、ACP、SDK）。
- 审批问题有 12 类、5 种回答语法，`tools.Question` 不带类别、选项和 id，只有终端能正确提问。
- 进程登记处处假设“一个 pid 一个会话”（14 处），一个进程无法托管多个会话。
- `internal/wiring` 为了审批回答符号与 `ErrAskCancelled` import 了 `internal/chat`，`pkg/sugasdk` 因此传递依赖 chat 包（`go list -deps ./pkg/sugasdk` 可见）。

web 设计 0.6 的第 1 轮评审正是卡在这里（`docs/review/2026-12-11-suga-web/r06-spec-review.md` R6S-1–R6S-4）。

用户可见结果（本期完成时）：

1. 终端 chat 的行为、输出、测试结果与现在一致（全量 ptye2e 两平台通过）。
2. gofer 经 ACP 拉起的会话：
   - 出现在 `suga ps` 里，能被 `suga send` 投递消息和插话；
   - 会话打开期间持有会话锁并登记：同一会话在另一处 `suga chat --resume` 会被拒绝（可 `--takeover`，见“ACP 接入”）；`suga data gc --vacuum` 与 spill 压缩这类维护窗口在有任何登记记录时整体拒绝（`cli/gc_maintenance.go:128-140`），与 chat 打开时相同，gofer 的 ACP 会话开着期间也会挡住维护；
   - 续开时做唯一性检查，同一会话不会被两个宿主同时驱动；
   - ACP 客户端能看到思考增量与工具结果内容。
3. 一个 suga 进程可以同时托管多个可投递的会话，各自登记、各自被投递和接管，互不干扰（web 的前提）。
4. 审批问题在所有宿主上都有类别、选项与 id，非终端前端能按选项作答（ACP 的危险类守卫本期仍拒绝，见 D6）。

## 名词

- 宿主（host）：驱动 `personal.Runner` 跑回合，并负责会话生命周期、输入合流、审批回调与后台服务的那一层。
- 宿主核心：本设计新增的 `internal/host` 包。
- 前端（frontend）：把宿主核心接到某种界面或协议上的代码：终端（chat）、ACP、run、web。前端负责呈现与收集人的输入，不含宿主语义。
- 托管会话（hosted session）：宿主核心里一个打开着的会话对象，持有会话锁、登记槽与后台服务。子 agent 的会话不是托管会话，它们在托管会话的回合里运行。
- 输入事件：进入托管会话的一切输入：人的输入（含插话）、socket 投递、Stop hook 回复、后台任务唤醒、followup。
- 登记槽（slot）：进程登记目录里的一份记录加一个 socket。
- 持有凭据（hold token）：宿主打开会话时拿到的会话锁凭据，经 ctx 传给本进程内该会话的每次 `Runner.Run`。

## 范围与非目标

本期实施（S1–S7，见“总体方案”）：

1. 前置拆分：`internal/chat/chat_input.go`（923 行）、`internal/personal/process/process.go`（990）、`internal/wiring/runtime.go`（997）、`internal/personal/runner.go`（1000）按职责拆文件，纯移动。`internal/chat/chat.go`（1000）的拆分并入 S5。
2. 切断 wiring → chat 依赖，加分层守卫。
3. 审批问题结构化：`tools.Question` 加 `ID`、`CallID`、`Kind`、`Options`；12 类出处全部填写。
4. 进程登记多槽；所有“按 pid 识别自己”的地方改为按托管会话。
5. 宿主核心 `internal/host`，chat 改为终端前端；会话锁改为进程内持有表。
6. ACP 接入宿主核心：生命周期、登记、投递与插话、续开检查；ACP 事件统一从前端接口出（转发思考增量、工具结果内容）。
7. run 的会话打开改用 `host.Open`。

非目标：

- 不做 web（本期完成后修订 web 设计）。
- 不改 `pkg/sugasdk` 的宿主实现（xhen 提供宿主），只受益于依赖切断。
- 不统一 chat 与 ACP 的审批策略：chat 用 `chatApprover`（规则三层、可落盘、危险类守卫可人工确认），ACP 用 `permissionHook` + `ACPPolicy`（会话内 always，危险类守卫拒绝）。本期只让问题本身结构化。
- ACP 本期不执行 hooks（含 PreToolUse）、不做空闲整理、不在无 prompt 时开回合。
- 不改会话存储结构，不加迁移；不改 socket 请求的 JSON 格式（Record 只加可选字段 `slot`）。
- 不改终端 chat 的任何用户可见行为。
- 不做事件序号与断线续读、工具参数流式、工具执行中间输出、子 agent 显式生命周期、多前端同连一个会话、异步审批（调研 §5.2，后置到 web 或有需求时）。

受影响项目：suga。gofer 经 ACP 拉起的会话行为有变化（登记、持锁、可被投递），gofer 不需要改代码，以主机端到端验收确认（见“测试”）。xhen 经 sugasdk 不受影响（`tools.Question` 只加字段，xhen 不使用 `Question` 与 `ErrAskCancelled`）。

## 已确认事实与规范

完整盘点见 [`docs/research/2026-12-12-host-responsibility-inventory.md`](../research/2026-12-12-host-responsibility-inventory.md)（基于 `cd0c0431`）。本节只列影响设计的事实。

宿主职责现状：

| 职责 | chat | ACP | run | SDK |
|---|---|---|---|---|
| 输入合流与队列、followup | 有（`chat.go:821-914`） | 每个 Prompt 一回合，回合中再来拒绝（`acpserver/server.go:330`） | 一次 `Run` | `Send` 一次一回合 |
| 插话与退回 | 有（`steering.go`、`steer_send.go`、`chat_turn.go:401`） | 无 | 无 | `Session.Steer` 透传 |
| hooks | 六类事件（`chat.go:555`、`chat_turn.go:291,348,466`、`chat.go:603`、`hooks_gate.go`） | 无 | 无 | 只有 agentcore 层 Hook |
| 后台任务唤醒 | 空闲时唤醒（`chat.go:843`） | 不唤醒，下次 Prompt 才注入 | 回合后催一轮再杀（`cli/run.go:708-728`） | 无 |
| 进程登记、投递、hops、回执 | 有（`session_name.go:57-93`、`chat_input_delivery.go`） | 无 | 无 | 无 |
| 续开检查与接管 | 有（`session_claim.go:71`） | 无 | 无 | 无 |
| 会话锁 | 生命周期持有（`personal/gate.go:221`） | 每回合 | 每回合 | 每回合 |
| 会话打开 | `chat.go:259-298` | `server.go:224` | `cli/run.go:650-686` | `sugasdk/session.go:124` |

会话锁：

- `Runner.HoldSessionLock` 把已持有的锁记在 Runner 实例的 `heldLocks` 里（`personal/gate.go:223-243`），同一 Runner 重复持有返回空操作；`Runner.Run` 每回合取锁，若锁已被本 Runner 持有则跳过（`runner.go:569-582`）。
- ACP 每个 Prompt 新开一个 runtime（`acpserver/server.go:361-363`），即新 Runner；它不知道锁已被同进程持有，会去取锁并等待后失败。

审批：

- `tools.Question{Tool, Details, Prompt, Source, Workspace, Args}`，无类别、选项、id（`pkg/agentcore/tools/asker.go`）；tools 包已有 `type Kind`（`KindNative`/`KindMCP`）。
- 12 类问题，回答语法 `y/a/d`、`u/p`、`r/w`、只认 `yes`、`y/a`；目录外访问与写审批的 `Tool` 相同。部分问题的可选回答随调用变化：不安全命令不给 `a`（总是允许），只读会话的目录外访问只给 `r`，规则落盘追问没有拒绝项（回车即只存会话）。
- 回答解析与 `ApprovalPromptWithTranslator` 已在 `pkg/chatui/approval.go`；`internal/chat/approval_reply.go` 只是转发。
- `ErrAskCancelled` 在 `internal/chat/ask.go:16-21`（文案“确认被取消”）；wiring 用它区分 worker 提问被取消（`chat_approver_ask.go:385,458`）。
- 危险删除、回收站、外部来源三个守卫只在 chat 审批器存在时提问（`danger_guard.go:78`、`trash_guard.go:59`、`origin_guard.go:214`），ACP 用另一个审批器，收不到这些问题。
- ACP 的 `RequestPermission` 是“选项 id + 选项类别（allow_once/allow_always/reject_once/reject_always）”模型（`acpserver/policy.go:281-333`）。

进程登记：

- 文件 `<pid>.json`、socket `<pid>.sock`，回退 socket 路径 `<hash(root)>-<pid>.sock`（`process.go:310-326,392`）；写记录经 `<pid>.json.tmp` 再改名（`:445-449,469-473`）；`Start` 先删本 pid 的 socket；`Close` 删 `<pid>.json` 与 socket（`:459-460`）；Record 的 `Kind` 写死为 chat。
- 扫描只接受文件名等于 `<pid>.json` 且 socket 可由 pid 推出的记录（`:749`、`:353-364`）；判死后删除该 pid 的全部候选 socket（`:752-758`）。
- 存活探测要求 ping 回的 `PID` 与 `SessionID` 都相符（`:928`）；deliver 要求请求的会话等于本 Server 的会话（`:509`）。
- 按 pid 识别“自己”：`FindLive`、`WaitGone`（`takeover.go:78-86,156-176`）、`TakenNames`（`shortname.go:102-106`）、`Peers`、`senderOf`、禁止发给自己（`wiring/session_message.go:77,112,190-197`）。
- Windows 下同样用 AF_UNIX socket，不走命名管道。

事件（调研 §4.1）：

- `personal.Event` 的 Kind：`run_started`、`text_delta`、`reasoning_delta`、`message_stop`、`retry`、`tool_call`、`tool_result`、`plan`、`usage`、`budget`、`loop_guard`、`steer_delivered`、`steer_returned`、`agent_progress`、`agent_change`、`run_finished`。文本消息无 id；错误只在 `Run` 的返回值与 `run_finished.Status`，出错路径不保证发 `run_finished`。
- 后台任务开始与结束、压缩、hook 只写 trace，不进实时流。
- ACP 前端：`reasoning_delta` 未转发为 `agent_thought_chunk`；`tool_call` 由权限 hook 发出，`tool_call_update` 不带结果内容；没有发 `session_info_update`、`current_mode_update` 等状态通知。

测试资产：ptye2e 覆盖 chat 的全部宿主职责；单测多数通过 `chatInputSource` 与 `Renderer` 构造，不能直接复用到核心。没有测试的：一个进程多会话、PID 复用残留多份记录、chat 的交互打标调用；任务唤醒、claim/takeover、退出序列只有 ptye2e。

适用规范：SR1403/SR1405/SR1405.1/SR1410、SR1409、GR104、GR107、GR108、GR109、GR110、SR2002、SR2004。

## 总体方案

分七步，每步独立可验收、可提交；S1–S4 是准备，不改变用户可见行为：

| 步 | 内容 | 用户可见变化 | 回归网 |
|---|---|---|---|
| S1 | 前置拆分四个大文件 | 无 | 单测 + 全量 ptye2e |
| S2 | 切断 wiring → chat；分层守卫 | 无 | 单测 + 守卫 |
| S3 | `tools.Question` 加 `ID`、`CallID`、`Kind`、`Options`；12 类出处填写 | 无 | 审批单测 + ptye2e 审批全类 |
| S4 | 进程登记多槽，按托管会话识别自己 | 无（chat 只用槽 0，文件名不变） | 多槽、PID 复用单测 + 原有进程测试 + ptye2e 进程类 |
| S5 | 先补 characterization，再建 `internal/host`、会话锁持有表，chat 改为终端前端 | 无 | 全量 ptye2e 两平台 + 核心无终端单测 |
| S6 | ACP 接入核心；ACP 事件统一出口 | ACP 会话可被 `ps`/`send`/插话、持锁、续开检查；思考与工具结果可见 | ACP 单测 + acpprobe 真实模型 + gofer 主机端到端 |
| S7 | run 的会话打开改用 `host.Open` | 无 | run 单测 + ptye2e run 类 |

发版：S1–S4 一版，S5 一版，S6–S7 一版（Q1）。

## 架构

### 分层

```text
前端        internal/chat（终端）  internal/acpserver（ACP）  internal/cli/run（一次性）  [web，后续]
               │                        │                          │
               ▼                        ▼                          ▼
宿主核心    internal/host：Session（生命周期、输入合流、回合编排、服务、登记、锁持有）
               │
               ▼
引擎与原语  internal/personal（Runner、steer、tasks、session origin、锁持有表）
            internal/personal/process（登记槽、socket）  internal/hooks
            pkg/agentcore（内核、tools.Asker/Question、tasks、schedule）
```

- 依赖方向：前端 → `internal/host` → personal/process/hooks/agentcore。runtime 的组装仍在 `internal/wiring`；前端从 wiring 拿 runtime（或按回合开 runtime 的工厂，ACP 用后者）交给核心，核心不组装依赖（GR108）。
- 守卫（`internal/host/layering_test.go`，写法照 `internal/decide/layering_test.go`）：
  - `internal/host` 不 import `internal/chat`、`internal/acpserver`、`internal/cli`、`internal/wiring`、`internal/web`，也不 import 终端包 `pkg/chatui/lineedit`、`pkg/chatui/lineedit/pump`、`pkg/chatui/termtext`、`internal/clipboardimage`；
  - `internal/wiring`、`internal/acpserver`、`pkg/sugasdk`、`internal/host` 的传递依赖不含 `internal/chat`；
  - `internal/chat` 与 `internal/acpserver` 互不 import。

### 托管会话与前端接口

```text
host.Session
 ├─ Open(ctx, OpenOptions) → 打开/新建/handoff、origin 与交互打标、续开检查与接管、会话锁（持有凭据）、登记槽、SessionStart
 ├─ Submit(Input) SubmitResult        人的输入（文本、图片、mode=follow_up/steer）；同步返回是否被接受与实际去向
 ├─ Activity()                         前端的任意人类活动（chat：第一个按键）；打断 Stop 等待
 ├─ Cancel()                           只取消当前回合；“退出”由前端调用 Close
 ├─ Guard(cmd) error                   宿主命令的“回合中禁止”规则（undo/rewind/fork/bg）
 └─ Close(reason)                      退出序列

host.Frontend（前端实现）
 ├─ Event(host.Event)                  personal.Event 透传（带 MessageID）+ 宿主事件 turn_input、turn_end
 ├─ Notice(host.Notice)                宿主通知：投递到达、插话退回、hook 提示、空闲整理状态、task_finished、compaction、被接管、登记失败、退出警告；带类别与参数，文字由前端格式化
 ├─ Ask(ctx, tools.Question) (string, error)   审批与确认（即 tools.Asker）
 └─ State(host.State)                  整份快照，变化即重发
```

接口语义：

- `Submit` 返回 `SubmitResult{Accepted, Disposition, ID}`。回合中 steer：内部调 `Runner.Steer`，同步返回是否被当前回合接受；未被接受时 `Disposition=returned` 并附原文，chat 前端据此把文字放回输入行（与现在一致）。空闲时 follow_up：`Disposition=started`。
- `Activity` 对应 chat 现在“第一个按键就 Interrupt Stop 等待”的行为（`chat.go:917-923`）；Stop 的 `lostReply` 仍并入下一回合。`Activity` 不刷新空闲整理计时，计时仍只由整行输入（`Submit`）刷新，与现在一致。
- `Cancel` 只取消回合（chat 的回合中 Ctrl-C）。
- `Close(reason)` 在回合进行中被调用时：先把会话标为 exiting，Inbox 从此不再取新输入（排队投递留到退出序列按 discarded 结算），再取消当前回合；回合结束路径看到 exiting，按“退出”处理（对应现在的 `turnEnd.exited`：不打印 go 链停止提示、插话不放回输入行而计入退出警告）。退出序列在回合收尾（含 Stop 判定、投递结算）全部结束后，于会话所属的 goroutine 上执行，保证它们不会晚于 SessionEnd 与锁释放；exiting 期间 `Submit` 一律返回不接受，已插入当前回合的 send steer 由退出序列按 discarded 结算。chat 的“回合中退出键”“提示符处第二次 Ctrl-C”都直接调用 `Close`，不先调 `Cancel`。
- `turn_input`（调研 #14）：Inbox 合流后、回合开始前发出，内容为实际进入回合的输入（文本、来源 keyboard/send/task/followup/stop_hook、是否注入、合并条数）。chat 前端照旧本地回显，忽略它；ACP 映射为 `user_message_chunk`（仅非 Prompt 来源的输入）；web 用它显示消息。
- `turn_end`（调研 #10）：每个回合（正常、取消、出错、被接管）都以它结束，带 `Status`、错误类别与摘要。宿主在 `Runner.Run` 返回后发出，不依赖 Runner 是否发了 `run_finished`。
- `MessageID`（调研 #1）：`personal.Event` 增加 `MessageID` 字段，Runner 对 `text_delta`、`reasoning_delta`、`message_stop` 填 `<turnID>-<模型调用序号>`。chat 不用；ACP 填到 chunk 的 `messageId`。`pkg/sugasdk.Event` 是独立结构体、逐字段转换（`sugasdk/types.go:130,354`），本期不转发 `MessageID`，SDK 公开类型不变。
- `State`（调研 #11、#15）：`{Phase, Waiting, Session{ID, Title, Model, Mode, Cwd, Dirs, Pinned}, Queue{Steer, FollowUp, Held}, Tasks{Running}}`。`Phase` 为 idle/turn/waiting/stop_wait；`Waiting` 为当前问题的 `ID` 与 `CallID`（工具“等审批”与“执行中”由此区分，调研 #4）。本期只实现 chat 实际读取的字段（Phase、Waiting、Queue、Tasks、Session 中 chat 状态行用到的部分），其余随 web 设计补齐；chat 用它画提示符与状态行，ACP 本期不映射（后置），web 直接渲染。
- `Ask`：`Question` 带 `ID`（宿主生成）与 `CallID`（关联的工具调用，可空）。ctx 取消（回合取消、被接管、Close）即撤销；无前端可答（ACP 客户端断开、chat 无终端）返回 `ErrCannotAsk`，出处按拒绝处理（与现状一致）。
- 一个托管会话同一时刻只绑一个 Frontend（与 jcode v1 相同）；多前端同连后置。

### 能力矩阵

| 能力 | chat | ACP（S6） | run（S7） | web（后续） |
|---|---|---|---|---|
| 生命周期持有会话锁 | 是 | 是（打开到关闭） | 否（每回合） | 是 |
| 登记槽（ps/send/接管） | 槽 0 | 是 | 否 | 是 |
| 续开唯一性检查 | 是 | 是 | 否 | 是 |
| 输入合流与投递 | 是 | 是（空闲投递排队，见 S6） | 否 | 是 |
| 插话 | 是 | 是（经投递 steer） | 否 | 是 |
| hooks | 是 | 否（D7） | 否 | 是 |
| 空闲整理 | 是 | 否 | 否 | 是 |
| 任务唤醒 | 空闲时开回合 | 通知并入下次 Prompt（现状） | 回合后催一轮（现状） | 空闲时开回合 |
| 交互打标 | 续开时 | 否 | 否 | 续开时 |

### 代码组织

参照 suga 自身（`internal/wiring` 装配、`internal/personal` 领域、`layering_test.go` 守卫）与 gofer（入口薄）。

| 位置 | 内容 |
|---|---|
| `internal/host/` | `session.go`（Open/Close）、`inbox.go`（输入合流）、`delivery.go`（投递状态机，自 `chat_input_delivery.go`、`chat_delivery.go`）、`turn.go`（回合编排，自 `chat_turn.go` 的非渲染部分）、`steer.go`（自 `steering.go`、`steer_send.go` 的宿主部分）、`hooks.go`（自 `chat_hooks*`、`stop_background.go`）、`idle.go`（自 `chat_idle.go`）、`tasks.go`（唤醒）、`register.go`（自 `session_name.go`、`session_claim.go`、`session_message.go` 接收侧）、`guard.go`、`frontend.go`（接口、Event/Notice/State 类型）、`layering_test.go`；每个文件 ≤1000 行 |
| `internal/chat/` | 终端前端：lineedit、按键、Renderer、layout、spinner、标题、OSC 通知、`!cmd`、命令解析与执行（含 undo/rewind 的终端确认）、Notice 的格式化（新文件 `render_notice.go`，不并入 949 行的 `render.go`）、`chatAsker` |
| `internal/acpserver/` | ACP 前端：Prompt → `Submit`；`Frontend.Event/Notice/State` → SessionUpdate；`Frontend.Ask` → `RequestPermission`；工具上报从权限 hook 移到 Event 出口 |
| `internal/cli/run.go` | 会话打开改用 `host.Open` |
| `internal/personal/` | 进程内锁持有表与 ctx 凭据（`gate.go` 旁新文件）；`runner.go` 在 S1 先拆 |
| `internal/personal/process/` | 登记多槽（新文件 `slots.go`），按托管会话识别自己 |
| `pkg/agentcore/tools/asker.go` | `Question.ID/CallID/Kind/Options`、`ErrAskCancelled` |
| `internal/wiring/` | 改 import（不再 import chat）；ACP 的按回合 runtime 工厂保持在 `cli/acp.go` 的现有位置 |

## 关键流程

### S2 切断 wiring → chat

1. `ErrAskCancelled` 移到 `pkg/agentcore/tools`，文案保持“确认被取消”（trace 中可见，不改）；`internal/chat` 与 wiring、测试全部改用 `tools.ErrAskCancelled`，不保留别名。
2. wiring 的回答解析与 `ApprovalPromptWithTranslator` 改为直接 import `pkg/chatui`（已在那里），删除 `internal/chat/approval_reply.go` 的转发。
3. `ModelLabel`、`FormatElapsed` 不移动：它们只被 cli 引用，cli 依赖 chat 不影响本目标。
4. 加“架构”一节列出的守卫。

### S3 审批问题结构化

`pkg/agentcore/tools` 新增（只加字段与类型，原字段不变；只用标准库，满足 agentcore 分层守卫）：

```go
// QuestionKind 标识问题类别，前端据此选择呈现方式。
type QuestionKind string

const (
    QuestionToolApproval   QuestionKind = "tool_approval"   // 写工具审批
    QuestionRulePersist    QuestionKind = "rule_persist"    // 总是允许后追问写入哪个规则文件
    QuestionOutsideDir     QuestionKind = "outside_dir"     // 目录外访问
    QuestionDanger         QuestionKind = "danger"          // 危险删除
    QuestionExternalOrigin QuestionKind = "external_origin" // 外部来源注入防护
    QuestionTrashOverflow  QuestionKind = "trash_overflow"  // 回收站溢出永久删除
    QuestionMemoryWrite    QuestionKind = "memory_write"    // 记忆写入确认
)

// OptionCategory 是选项的语义类别，供非终端前端映射（如 ACP 的四种选项类别）。
type OptionCategory string

const (
    OptionAllowOnce    OptionCategory = "allow_once"
    OptionAllowAlways  OptionCategory = "allow_always"
    OptionRejectOnce   OptionCategory = "reject_once"
    OptionRejectAlways OptionCategory = "reject_always"
    OptionChoice       OptionCategory = "choice" // 非允许/拒绝型（如规则写入用户级或项目级、只读或读写）
)

// Option 是一个可选回答。Reply 是终端上输入的回答行，交回出处后按原有语法解析。
type Option struct {
    Reply    string         // 例如 "y"、"a"、"d"、"yes"、"u"、"r"；空串表示直接回车
    Label    string         // 不透明的 i18n 键，由前端解析
    Category OptionCategory
    Default  bool           // 直接回车时的选项
}

type Question struct {
    // 原有字段不变：Tool, Details, Prompt, Source, Workspace, Args
    ID      string // 宿主生成，问题唯一标识
    CallID  string // 关联的工具调用，可空
    Kind    QuestionKind
    Options []Option
}
```

- 每个提问出处在构造 `Question` 时按本次调用填 `Kind`、`CallID` 与 `Options`：例如不安全命令的写审批不含 `allow_always` 项；只读会话的目录外访问只含 `r` 与拒绝；危险删除只含 `yes`（allow_once）与拒绝；规则落盘追问含 `u`、`p` 与默认的“只存本会话”（`Reply` 为空串、`Default`）。`ID` 由宿主核心在 `Ask` 前补上（出处不负责）。
- 解析不变：Asker 返回回答行，出处用原解析函数。终端前端照旧显示 `Prompt` 并读一行，不看 `Options`，终端零变化；非终端前端按 `Options` 渲染，回传所选项的 `Reply`。
- 主链写审批补带 `Args`（终端仍用渲染器记下的调用生成 diff，结果相同；非终端前端用 `diffview.Call` 生成）。
- undo、rewind、undo worker 的确认不改，留在 chat 前端（它们是命令的一部分，不是审批）；web 需要时由 web 前端自己确认。
- 本期没有“拒绝并说明”选项（现有写审批没有该回答）。

### S4 进程登记多槽

1. 命名：槽 0 为 `<pid>.json` + `<pid>.sock`（回退路径 `<hash>-<pid>.sock`）；槽 n≥1 为 `<pid>.<n>.json` + `<pid>.<n>.sock`（回退 `<hash>-<pid>.<n>.sock`）。临时文件按槽：`<pid>[.<n>].json.tmp`。
2. Record 增加可选字段 `slot`（老版本忽略）；`Kind` 由调用方传入（chat、acp、web）。
3. 分配：进程内一把互斥锁保护槽表，`Start` 取最小空闲槽号；chat 恒用槽 0。槽号只在本进程内唯一，不需要跨进程互斥（文件名含 pid）。
4. `Start` 只删本槽自己的 socket 路径；`Close` 只删本槽的记录与 socket。
5. 扫描：接受 `<pid>.json` 与 `<pid>.<n>.json`；`trustedSocket` 按 (pid, 槽) 推导校验。判死（pid 不存在、ProcStart 不符、socket 探测失败）时只删除该记录自己命名且可信的 socket 与记录本身；同 pid 的其他槽各自判定。PID 复用时，旧进程的残留记录因 ProcStart 不符被单独清理，新进程的槽不受影响（R6S-4）。
6. 按托管会话识别自己：托管会话 id 的 ctx 键定义在 `internal/personal`（`personal.WithHostedSession`/`HostedSessionFrom`，host 与 wiring 都可用），宿主在每个回合的 ctx 里写入；子 agent 的前台回合继承回合 ctx。后台任务由 `pkg/agentcore/tasks` 在新的 `context.Background()` 里运行（`pkg/agentcore/tasks/tasks.go:316`，启动点 `native/agent.go:439`），agentcore 不能 import personal，本期也不改它：由 wiring 的子 agent 执行器（`internal/wiring/subagent.go`）在调用 `personal.RunChild` 前补写——ctx 里已有托管会话 id 则沿用，没有（后台任务）则沿 `ParentSession` 链在会话存储中向上找到根会话，以它作为托管会话 id：
   - `FindLive`、`WaitGone` 排除“同 pid 且同槽”；同进程其他槽的同会话记录视为冲突；
   - `TakenNames` 只排除本槽；
   - `Peers` 排除当前托管会话，`senderOf` 按托管会话找本进程对应的槽，禁止发给自己按托管会话判断。子 agent 发出的会话消息，来源记为其托管会话（与现在 chat 中的行为一致）。
7. 老版本扫描到 `<pid>.<n>.json` 时跳过、不删除，看不到槽 n≥1 的会话；只有 ACP 多会话与 web 用到槽 n≥1。

### S5 宿主核心与 chat 前端

先补 characterization（SR1409 要求等价重构先固定行为）：

- 任务唤醒空闲 chat、claim 拒绝与 takeover、退出序列各步的输出与顺序、chat 的交互打标调用、Stop 等待被按键打断、插话退回放回输入行。已有 ptye2e 的补单测，没有的补 ptye2e。

会话锁持有表：

- `internal/personal` 新增进程级持有表：`AcquireHold(sessionID) (token, release, error)` 取会话锁并登记凭据；`WithHold(ctx, token)` 把凭据放进 ctx。现在只查 Runner 自己 `heldLocks` 的四处取锁点全部改为“检查 ctx 凭据是否是本进程对该会话的有效持有，是则跳过取锁”：`Runner.Run`（`runner.go:569-582`）、分段压缩 `breakSegment`（`compact.go:816`）、`segment_clear.go:61`、undo（`undo_runner.go:72-78`）。chat 的 `:compact`、空闲整理、`:clear`、`:undo` 经它们取锁，持有表改造后由 characterization 固定不自锁。
- 原 `Runner.HoldSessionLock` 改为基于持有表实现，chat 行为不变。
- 同进程第二个托管会话对同一会话 `AcquireHold` 会失败（进程内重复认领可查出，R6S-11）；没有凭据的 Run（例如同进程的另一个前端）仍按每回合取锁，会被持有挡住。

迁移（逐职责搬，每项跑全量单测，阶段末跑全量 ptye2e 两平台）：

1. 拆 `chatInputSource`：键盘、历史、行编辑留在 chat；`deliveries`、`deliveryStates`、`deliverySeen`、`deliveryWaiters`、`taskWake`、`taskNotice`、`taskPending` 迁入 `host.Inbox`，有自己的锁。`busy` 归宿主（`State.Phase`），`closed` 各自一份。
2. 拆 `chatState`：渲染器、输入源、终端标题、通知器留在 chat；server、bgStop、idle、tasks、sendSettled、sessionHeld、turnDeliveries 迁入 `host.Session`。
3. 输入合流沿用 `nextChatInput` 现有的两段 select（第一段在已就绪的人输入、投递、唤醒间按 Go select 语义选择，第二段阻塞等待），投递按上限 10 条合并，注入的文本永远不当命令处理。
4. 回合编排迁入 `host.Turn`：`runOneTurn` 中 `render.*`、`source.SetBusy`、`title.Set`、notifier 的调用改为 Frontend 回调，其余逻辑原样迁移；回合后发 `turn_end`。
5. 插话退回：宿主语义（退回内容转下一回合、结算 send 回执）在核心；回合中键盘插话的接受结果经 `SubmitResult` 同步返回给前端。
6. 被接管：takeover 回调在 socket goroutine 上触发，核心经 Session 的互斥锁把“取消回合 ctx、标记 closing”串行化，然后发 `Notice{taken_over, By}`；chat 前端打印原文案并退出进程。
7. 宿主命令：命令的解析、执行与输出留在 chat（调用 Runner 的现有方法），只把“回合中禁止 undo/rewind/fork/bg”的规则移到 `Session.Guard`。
8. 退出序列迁入 `Session.Close`：按 `chat.go` 现有 defer 的实际执行顺序（LIFO）逐条迁移，计划阶段逐条列出并由 characterization 测试固定；每一步的警告文字以 Notice 发给前端。
9. 交互打标：`Open` 在“续开且前端声明为交互式”时调用 `MarkSessionUsedInteractively`。

### S6 ACP 接入

1. 生命周期：
   - `NewSession`/`LoadSession`/`ResumeSession` → `host.Open`（持有凭据、登记槽、续开检查）；load 先 Open 成功再回放历史，冲突时不回放；`session/close` 与连接断开 → `Session.Close`。
   - 每个 Prompt 仍新开 runtime（保持 ACP 按回合切换模型与模式的现有做法），回合 ctx 携带该会话的持有凭据。
   - 同一连接对已打开的会话再次 load/resume：返回同一托管会话，不视为冲突。
   - 同进程另一个连接、或另一个进程打开同一会话：返回 ACP 错误，文案与 chat 的拒绝一致。现有 `usage_test` 中“同进程第二个连接打开同一会话”的用例按新语义改写（先关闭前一个）。
2. 接管：ACP 会话空闲时接受 takeover 请求（`suga chat --resume --takeover`）：结束托管会话、释放锁与登记；该会话之后的 Prompt 返回“会话已被 pid N 接管”错误。回合进行中拒绝接管（与 chat 一致）。ACP 本身不发起 takeover。
3. Prompt → `Submit(follow_up)`，等本回合结束返回 `PromptResponse`。回合中再来 Prompt 仍拒绝（ACP 语义）；插话经 socket 投递（`suga send --steer`）进入。
4. 空闲时到达的投递：ACP 不能自己开回合。投递进 Inbox，状态记为 queued（`suga send --wait` 不会立即返回），并入下一个 Prompt 的回合，回合结束时结算回执；会话关闭时排队投递按 discard 结算。hops 超限而 held 的消息不因 ACP Prompt 释放（ACP Prompt 不等同于人的输入），会话关闭时按 held 结算。合并回合的 hops 取并入输入中的最大值。
5. hooks：不执行（D7）。
6. 事件统一出口（调研 §5.1-7）：
   - ACP 主链的 `tool_call`/`tool_call_update` 从权限 hook 移到 `Frontend.Event`：`tool_call` 字段与现在一致（kind、title、locations、diff、rawInput，由同一组函数生成），状态 pending；需要审批时 `request_permission` 在 `tool_call` 之后发出（与现在顺序相同）；执行开始为 in_progress；`tool_result` → completed/failed，新增 content（结果文本，经现有脱敏，截断上限沿用 `tool_result` 事件已有的截断）。gofer 按 kind 自动批准的依据不变。
   - worker（子 agent）的工具上报与审批仍走 `worker_ask.go`，不变。
   - `reasoning_delta` → `agent_thought_chunk`；`turn_input` 中非 Prompt 来源的输入（投递、任务唤醒）→ `user_message_chunk`；Notice → 客户端声明 `session.notices` 时为 `notice`，否则为 `agent_thought_chunk`。
   - `State` 本期不映射到 ACP（后置）。权限 hook 只负责审批。
7. `Frontend.Ask` → `RequestPermission`：`Options` 按 `Category` 映射为 ACP 选项，所选项的 `Reply` 交回出处；客户端取消 → `ErrAskCancelled`。ACP 的审批策略不变；危险删除、回收站、外部来源三个守卫在 ACP 仍拒绝（D6）。

### S7 run 接入

- `openRequestedSession` 换成参数化的 `host.Open`（不持锁、不登记、不做续开检查），会话打开逻辑与 chat、ACP 共用一份。
- 回合仍直接调 `runner.Run`，会话标题、后台任务收尾（`finishBackgroundTasks`）、`runSummary` 保持现状。

## 安全、数据、运维与回滚

安全：

- 审批策略不变（chat 的 `chatApprover`、ACP 的 `permissionHook`）；只改问题承载结构。前端回传的仍是回答行，非法回答按原解析落到拒绝。ACP 不新增可作答的问题类别。
- 会话锁持有表只在进程内生效；凭据经 ctx 传递，不跨进程，不落盘。没有凭据的回合照旧取锁。
- 登记目录权限不变（0700 / 受保护 DACL）；socket 信任校验按 (pid, 槽) 推导，仍拒绝不可信路径。
- ACP 会话可被本机 `suga send` 投递：权限与 chat 相同（同用户、本机 socket），hops 防环照常。

数据：

- 不改表结构、不迁移。Record 只加可选字段 `slot`。
- ACP 会话打开期间持有会话锁并登记：同一会话的 `suga run`、另一个 chat 续开会被拒绝或等待；`data gc` 的维护窗口在有任何登记时整体拒绝（与 chat 打开时相同）。

GR109 写路径：

| 写路径 | 失败处理 |
|---|---|
| 登记槽写入（Start、persistRecord） | 返回错误；chat 照旧在 stderr 打一行并继续（不可投递）；ACP 写日志并在会话打开响应中继续（不可投递），以 Notice 告知 |
| 判死清理删除记录与 socket | 删除失败写 Warn 日志（下次扫描重试），不影响扫描结果 |
| Close 释放槽、释放锁 | 失败写 Warn 日志；会话锁是 OS 文件锁，最迟随进程退出由系统释放 |
| ACP 会话关闭时的投递结算与回执 | 结算结果写回状态机；回执发送失败写 Warn 日志 |
| Notice/Event 发送到已断开的 ACP 客户端 | 每个会话首次发送失败写 Warn 日志，之后同类失败计数并在会话关闭时汇总为一条 Warn；不中断回合 |
| `MarkSessionUsedInteractively` | 失败照旧以 warning 输出（chat）或写日志 |

兼容：

- gofer 经 ACP 拉起的会话：出现在 `suga ps`、可被投递、持锁到会话关闭、接受空闲时的 takeover；对这类会话的 `suga send`（含 gofer 自己的投递）从“不在线”变为“排队到下一个 Prompt”。CHANGELOG“变更”写明。
- 老版本混用：老 `suga send`/`ps` 看不到槽 n≥1 的会话；老 `chat --resume` 遇到新 ACP 会话持锁时报“会话被锁定”，`--takeover` 对槽 n≥1 无效；老 `data gc` 看不到槽 n≥1 的会话，但会话锁仍阻止它处理该会话。

回滚：

- 每步独立提交，可单独 revert；S5 按职责分多个提交，任何一步 ptye2e 回归即停在上一步。
- 回退版本：存储与 socket 请求格式不变；残留的 `<pid>.<n>.json` 在对应进程退出后由新版本清理，老版本忽略。

测试：

- S1、S2：单测全绿 + 守卫测试 + 全量 ptye2e 两平台；每步检查文件行数 ≤1000。
- S3：每个提问出处的单测断言 `Kind`、`CallID`、`Options` 随调用的变化（不安全命令无 `allow_always`、只读会话只有 `r`、规则落盘的默认项），且每个 `Option.Reply` 经原解析得到与 `Category` 一致的结果；终端 ptye2e 审批全类不变。
- S4：多槽登记、扫描、ping、deliver、Close 只删本槽、临时文件按槽、PID 复用（ProcStart 不同的旧记录与新进程多槽并存）、同进程重复认领、`TakenNames`、`Peers`/`senderOf` 按托管会话（含子 agent 回合）、老格式记录照常识别。
- S5：characterization 先行（另补：回合中第二次 Ctrl-C 退出时的屏幕与投递结算、`:compact`/`:clear`/`:undo` 在持锁期间不自锁）；`internal/host` 无终端单测（假 Frontend、假模型）：合流、投递去重与回执、held 与释放、插话同步结果与两类退回、Activity 打断 Stop、任务唤醒、空闲整理、被接管只结束该会话、Close 顺序、`turn_end` 在出错与取消路径都发出、`turn_input` 内容；持有表：凭据放行、无凭据被挡、同进程重复持有失败；chat 全量 ptye2e 两平台。
- S6：ACP 单测：Open 持锁与登记、同连接重复 load、跨连接冲突、ResumeSession/close、空闲 takeover 与回合中拒绝、空闲投递 queued 并入下次 Prompt、`--wait` 回执、held 不释放、事件出口（思考、工具结果内容、Notice 映射、`tool_call` 字段与现状一致、`tool_call` 先于 `request_permission`）、load 冲突不回放、`MessageID`（同一次模型调用的各 chunk 带相同 `messageId`，下一次模型调用换新值）、`RequestPermission` 选项映射与取消；`scripts/acpprobe` 真实模型跑一轮带工具调用；gofer 主机端到端：派一个 `-a suga-acp` 的常驻 ACP job（下一条 Prompt 用 `gofer job say`），期间 `suga ps` 能看到、`suga send` 投递成功，job 结束后登记与锁释放。
- S7：run 单测与 ptye2e run 类不变。
- 反向验证（每项去掉后对应测试必须失败）：Close 只删本槽、按托管会话识别自己（含后台子 agent）、ctx 凭据放行（四处取锁点）、回合中 Close 不再取新输入、Activity 打断 Stop、ACP Open 持锁、空闲投递并入下次 Prompt、`--wait` 回执结算、被接管只结束该会话、`turn_end` 出错路径、某类问题的 `Options`。

## 决策

- D1 方向：先抽宿主核心，再做 web（用户 12-12“可以”）。
- D2 位置：`internal/host`。不放 `pkg/agentcore`（分层守卫禁止 import internal）；不公开为 pkg（SDK 接入后置）。
- D3 前端接口：`Event / Notice / Ask / State` 四个回调 + `Submit / Activity / Cancel / Guard / Close`。参照 Codex app-server（thread/turn/item、server 请求审批）、pi RPC（steer/follow_up 队列、queue 快照）与 AG-UI（显式边界与 id、回合必有终止事件），只取本期需要的部分（调研 §5.1），序号续读、参数流式、多前端后置。
- D4 审批结构化：`Question` 加 `ID`、`CallID`、`Kind`、`Options`，`Option.Reply` 是回答行，解析留在原出处，终端不看 `Options`。
- D5 登记多槽：每个托管会话一个槽（一份记录 + 一个 socket），槽 0 保持旧文件名。理由：web 要在一个进程里托管多个会话，ACP 一个连接也可开多个会话，“一个进程只托管一个可投递会话”满足不了；每槽独立 socket，ping 与 deliver 天然按会话，不需要路由。备选“共用 socket 按 session_id 路由”（web 0.6 的 D10）要改 ping 语义且探测易误判，不选。
- D6 ACP 危险类守卫：危险删除、回收站、外部来源在 ACP 维持拒绝。理由：这三个守卫只挂在 chat 审批器上，接到 ACP 要改 wiring；且 gofer 的 ACP 客户端会自动批准，开放即等于放行危险操作。后续若要开放，需要“需人工确认”标记让自动客户端不能代答。
- D7 ACP 不执行 hooks：gofer 文档推荐的 Stop hook 配置（`stop_wait_sec: 7140`）在 ACP 下会把每个 Prompt 挂起约两小时，block 型续跑也无人能打断；本期不开，后续按事件与宿主可配置再议。
- D8 会话锁：进程内持有表 + ctx 凭据。备选“ACP 改为每会话一个长期 runtime”会改变 ACP 按回合切换模型与模式的做法，不选。
- D9 ACP 事件统一出口：工具上报从权限 hook 移到 `Frontend.Event`，补思考增量与工具结果内容。理由：否则 ACP 与核心是两条上报路径；成本限于 `internal/acpserver`。
- D10 SDK：本期不接入核心；xhen 有需要时另行设计。

## 待确认事项

- Q1：分三次发版（S1–S4、S5、S6–S7）。已确认（用户 2026-12-12，按推荐）：接受。
- Q2：S6 包含 ACP 事件统一出口（D9）。ACP 客户端（gofer、Zed 等）新收到的内容：`agent_thought_chunk` 形式的思考增量、`tool_call_update` 中的工具结果内容、投递与任务唤醒输入的 `user_message_chunk`、宿主通知（`notice` 或 thought）。工具 `tool_call` 的字段与审批时序不变。已确认（用户 2026-12-12，按推荐）：纳入。
- Q3：ACP 会话打开期间持锁并登记（D8），同一会话在此期间不能交错 `suga run`，`data gc` 的维护窗口在 ACP 会话开着时被拒绝。已确认（用户 2026-12-12，按推荐）：接受。

## 结论与人工计划 Gate

本设计确定宿主核心的边界、前端接口、审批问题结构化、会话锁持有方式、进程登记多槽与 chat、ACP、run 的接入方式，作为 web 对话功能的前提。评审共三轮：第 1 轮两轴 BLOCKED；第 2 轮 standards PASS、spec BLOCKED（HS2-1）；用户 2026-12-12 批准续评第 3 轮，两轴 PASS，其 `CORE_CORRECTIVE` 已在 0.4 纠正。现请求用户批准；批准只授权编写实施计划，不授权实施。web 设计在本期完成后按本设计修订。

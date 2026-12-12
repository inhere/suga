<!-- template_id: design; template_version: 1.2.0 -->
# suga 宿主核心抽取设计

> 状态：Draft 0.1 / 待评审与人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-12 | Claude | 初稿：chat 的非界面宿主职责下沉为 `internal/host`；`tools.Question` 加类别与可选回答；进程登记支持一个进程托管多个会话；chat、ACP、run 接入，web 在其上实施 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：把“驱动会话”的职责集中到一个不依赖终端的宿主核心里，chat、ACP、run 与后续的 web 都是它的前端；终端 chat 的用户可见行为不变。
- 来由：用户 2026-12-12 在 web 设计 0.6 评审受阻后提出“是不是要先做一期准备工作，设计将共用的抽出来，web、chat、acp、run 共用”，并同意“先写宿主核心抽取设计、web 设计暂停”。
- 实施范围（scope freeze）：见“范围与非目标”。web 本身不在本设计实施范围内，本设计只保证 web 需要的宿主能力具备。
- 暴露度：Full。suga 是公开仓库，有 release 流水线与 tag；本项改公开包 `pkg/agentcore/tools` 的 `Question`、改进程登记目录格式、改 ACP 会话的行为（新增 hooks、登记、插话），涉及审批这一安全边界。
- review budget：两轴（spec、standards）评审，建 ledger。第 1 轮全 PASS 即止；有 `CORE_BLOCKING` 时修订后做第 2 轮闭合确认。
- 停止条件：第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户。

## 背景与目标

suga 现在有四个宿主：交互 chat、ACP server、一次性 run、嵌入 SDK（xhen 用）。完整的宿主逻辑只长在 chat 里（`internal/chat`，52 个非测试文件，约 2.8 万行），而且和终端对象缠在一起：

- `chatState`（`chat_turn.go:27-147`）同时持有渲染器、输入源与全部宿主状态；
- `chatInputSource`（`chat_input.go:81-212`）既是行编辑器，又是投递队列、投递状态机、任务唤醒的容器，共用一把锁。

结果：

- ACP 缺 hooks、空闲整理、进程登记、插话、续开检查、交互打标；后台任务结束不唤醒（盘点表第 4–15 项）。gofer 经 ACP 拉起的会话因此收不到 `suga send`、Stop hook 不跑。
- 会话打开逻辑有四份（chat、run、ACP、SDK）。
- 审批问题有 12 类、5 种回答语法，`tools.Question` 不带类别和可选回答，只有终端能正确提问；危险删除、回收站、目录外访问在 ACP 与 SDK 里只能拒绝。
- 进程登记处处假设“一个 pid 一个会话”（14 处），一个进程无法托管多个会话。
- `internal/wiring` 为了几个审批回答符号 import 了 `internal/chat`，`pkg/sugasdk` 因此传递依赖 chat 包。

web 设计 0.6 的第 1 轮评审正是卡在这里（`docs/review/2026-12-11-suga-web/r06-spec-review.md` R6S-1–R6S-4）。

用户可见结果（本期完成时）：

1. 终端 chat 的行为、输出、测试结果与现在一致（全量 ptye2e 两平台通过）。
2. gofer 经 ACP 拉起的会话：
   - 出现在 `suga ps` 里，能被 `suga send` 投递消息和插话；
   - 配置了 hooks 时，SessionStart、UserPromptSubmit、PostToolUse、Stop、SessionEnd 照常执行；
   - 续开时与 chat 一样做唯一性检查，同一会话不会被两个宿主同时驱动。
3. 审批问题在所有宿主上都有类别和可选回答：ACP 的客户端能看到危险删除、目录外访问等问题并作答，不再一律拒绝（是否开放由 D6 决定）。
4. 一个 suga 进程可以同时托管多个可投递的会话，各自登记、各自被投递和接管，互不干扰（web 的前提）。

## 名词

- 宿主（host）：驱动 `personal.Runner` 跑回合，并负责会话生命周期、输入合流、审批回调与后台服务的那一层。
- 宿主核心：本设计新增的 `internal/host` 包，宿主的共用实现。
- 前端（frontend）：把宿主核心接到某种界面或协议上的代码：终端（chat）、ACP、run、web。前端负责呈现与收集人的输入，不含宿主语义。
- 托管会话（hosted session）：宿主核心里一个打开着的会话对象，持有会话锁、进程登记与后台服务。
- 输入事件：进入托管会话的一切输入：人的输入（含插话）、socket 投递、Stop hook 回复、后台任务唤醒、followup。
- 登记槽（slot）：进程登记目录里的一份记录加一个 socket。原来一个进程一个槽，本设计允许多个。

## 范围与非目标

本期实施：

1. 前置拆分：`internal/chat/chat.go`（1000 行）、`chat_input.go`（923）、`internal/personal/process/process.go`（990）、`internal/wiring/runtime.go`（997）按职责拆文件，纯移动，不改行为。
2. 切断 wiring → chat 依赖：`ErrAskCancelled` 移到 `pkg/agentcore/tools`；wiring 直接用 `pkg/chatui` 的回答解析；`ModelLabel`、`FormatElapsed` 移到 `internal/output`。加分层守卫。
3. 审批问题结构化：`tools.Question` 加 `Kind` 与 `Options`；12 类问题的出处全部填上；undo、rewind 的确认改走 `tools.Asker`。
4. 进程登记多槽：一个进程可登记多个会话；所有“按 pid 识别自己”的地方改为按会话。
5. 宿主核心 `internal/host`：会话生命周期、输入合流与投递状态机、回合编排、插话与退回、hooks、后台服务（空闲整理、后台 Stop、任务唤醒）、进程登记与接管、宿主命令能力。chat 改为它的终端前端。
6. ACP 接入宿主核心：会话生命周期、登记与投递、插话、hooks、续开检查。
7. run 接入宿主核心的会话打开与回合编排（只用非交互部分）。

非目标：

- 不做 web（另见 web 设计，本期完成后修订）。
- 不改 `pkg/sugasdk` 的宿主实现：SDK 的宿主由 xhen 提供，本期只受益于第 2 项的依赖切断；接入核心列为后续。
- 不统一 chat 与 ACP 的审批策略：chat 用 `chatApprover`（规则三层、可落盘），ACP 用 `ACPPolicy`（会话内 always）。本期只让问题本身结构化，策略差异保留（见 D6）。
- 不改会话存储结构，不加迁移；不改 socket 请求的 JSON 格式。
- 不改终端 chat 的任何用户可见行为。
- 不让 ACP 在没有 prompt 时自己开回合（ACP 协议没有 agent 主动开回合的机制）。

受影响项目：suga。gofer 经 ACP 拉起的会话行为有变化（新增登记与 hooks），不需要 gofer 改代码；xhen 经 sugasdk 不受影响（`tools.Question` 只加字段）。

## 已确认事实与规范

完整盘点见 [`docs/research/2026-12-12-host-responsibility-inventory.md`](../research/2026-12-12-host-responsibility-inventory.md)（基于 `cd0c0431`，30 项职责、12 类问题、14 个 pid 假设点、测试资产）。本节只列影响设计的事实。

宿主职责的现状（盘点第 1 节）：

| 职责 | chat | ACP | run | SDK |
|---|---|---|---|---|
| 输入合流与队列、followup | 有（`chat.go:821-914`） | 每个 Prompt 一回合，回合中再来拒绝（`acpserver/server.go:330`） | 一次 `Run` | `Send` 一次一回合 |
| 插话与退回 | 有（`steering.go`、`steer_send.go`、`chat_turn.go:401`） | 无 | 无 | `Session.Steer` 透传 |
| hooks | 六类事件（`chat.go:555`、`chat_turn.go:291,348,466`、`chat.go:603`、`hooks_gate.go`） | 无 | 无 | 只有 agentcore 层 Hook |
| 后台任务唤醒 | 空闲时唤醒（`chat.go:843`） | 不唤醒，下次 Prompt 才注入 | 回合后催一轮再杀（`cli/run.go:708-728`） | 无 |
| 空闲整理 | 有（`chat_idle.go`） | 无 | 无 | 手动 `Compact` |
| 进程登记、投递、hops、回执 | 有（`session_name.go:57-93`、`chat_input_delivery.go`） | 无 | 无 | 无 |
| 续开检查与接管 | 有（`session_claim.go:71`） | 无 | 无 | 无 |
| 会话锁 | 生命周期持有（`personal/gate.go:221`） | 每回合 | 每回合 | 每回合 |
| 交互打标 | 续开时（`chat.go:225-282`） | 无 | 无 | 无 |
| 会话打开 | `chat.go:259-298` | `server.go:224` | `cli/run.go:650-686` | `sugasdk/session.go:124` |

审批（盘点第 2 节）：

- `tools.Question{Tool, Details, Prompt, Source, Workspace, Args}`，无类别、无选项（`pkg/agentcore/tools/asker.go`）。
- 12 类问题：写工具审批、规则落盘追问、目录外访问、危险删除、外部来源、回收站永久删除、worker 的五层、记忆确认。回答语法：`y/a/d`、`u/p`、`r/w`、只认 `yes`、`y/a`。目录外访问与写审批的 `Tool` 相同，无法区分。
- 回答解析已在 `pkg/chatui/approval.go`（`ParseApprovalReply`、`ParsePersistReply`），`internal/chat/approval_reply.go` 只是转发。
- `ErrAskCancelled` 在 `internal/chat/ask.go:16-21`，wiring 用它区分 worker 提问被取消（`chat_approver_ask.go:385,458`）。
- undo、rewind 的确认不经 Asker，直接读终端（`chat_undo.go:192`、`chat_rewind.go:103`、`chat_undo_worker.go:109`）。
- ACP 的 `RequestPermission` 已是“选项 id”模型（`acpserver/policy.go:281-333`）；危险删除、回收站在 ACP 与 SDK 只能拒绝或 trust 放行（`danger_guard.go:76-79`、`trash_guard.go:50-56`）。

依赖（盘点第 3 节）：

- 只有 `internal/cli` 与 `internal/wiring` import `internal/chat`；wiring 只为审批回答符号与 `ErrAskCancelled`，cli/run 只为 `ModelLabel`、`FormatElapsed`。
- `pkg/agentcore/layering_test.go` 禁止 agentcore 子树 import agentcore 以外的 suga 包，所以核心不能放在 `pkg/agentcore`（它要用 `internal/personal`、`internal/hooks`）。
- `pkg/chatui/layering_test.go` 禁止 chatui import `internal/`。

进程登记（盘点第 4 节）：

- 文件 `<pid>.json`、socket `<pid>.sock`（`process.go:310-311,392`）；`Start` 先删本 pid 的 socket（约 `:404`）；`Close` 删 `<pid>.json` 与 socket（`:459-460`）。
- 扫描只接受文件名等于 `<pid>.json` 且 socket 可由 pid 推出的记录（`:749`、`:353-364`）；判死后删除该 pid 的全部候选 socket（`:752-758`）。
- 存活探测要求 ping 回的 `PID` 与 `SessionID` 都相符（`:928`）；deliver 要求请求的会话等于本 Server 的会话（`:509`）。
- 按 pid 识别“自己”：`FindLive`、`WaitGone`（`takeover.go:78-86,156-176`）、`TakenNames`（`shortname.go:102-106`）、`Peers`、`senderOf`、禁止发给自己（`wiring/session_message.go:77,112,190-197`）。
- 不依赖 pid 的：claim 锁 `claim-<sessionID>`、会话锁、消息 id（`<pid>-<nanotime>`）。

测试资产（盘点第 5 节）：ptye2e 覆盖 chat 的全部宿主职责（回合与队列、插话、hooks、任务唤醒、空闲整理、投递与 hops、短名、续开与接管、审批全类、命令）；单测多数通过 `chatInputSource` 与 `Renderer` 构造，不能直接复用到核心。没有测试的：一个进程多会话、PID 复用残留多份记录、chat 的交互打标调用。

参照：OpenCode（`opencode serve` 一个进程多会话，终端是 HTTP 客户端）、Codex（`codex app-server` JSON-RPC，一个进程多 thread，审批由 server 请求客户端）。两者都把宿主逻辑放在与界面无关的一层，与本设计方向一致。

适用规范：SR1403/SR1405/SR1405.1/SR1410（最小充分，按已有重复用例抽象：宿主职责已在 chat、ACP、run、SDK 中重复或缺失，web 是第五个使用方）、SR1409（暴露度）、GR104、GR107、GR108、GR109、GR110、SR2002、SR2004。

## 总体方案

分七步，每步独立可验收、可提交；第 1–4 步是准备，不改变用户可见行为：

| 步 | 内容 | 用户可见变化 | 回归网 |
|---|---|---|---|
| S1 | 前置拆分四个大文件 | 无 | 单测 + 全量 ptye2e |
| S2 | 切断 wiring → chat；加分层守卫 | 无 | 单测 + 守卫 |
| S3 | `tools.Question` 加 `Kind`、`Options`；12 类出处填写；undo/rewind 确认走 Asker | 无（终端仍按原文字提问、按原语法解析） | 审批单测 + ptye2e 审批全类 |
| S4 | 进程登记多槽，按会话识别自己 | 无（chat 一个进程一个槽，文件名不变） | 新增多槽、PID 复用单测 + 原有进程测试 + ptye2e 进程类 |
| S5 | `internal/host` 宿主核心，chat 改为终端前端 | 无 | 全量 ptye2e 两平台 + 核心的无终端单测 |
| S6 | ACP 接入核心 | ACP 会话可被 `ps`/`send`/插话，hooks 生效，续开检查 | ACP 单测 + acpprobe 真实模型 |
| S7 | run 接入核心的会话打开与回合编排 | 无 | run 单测 + ptye2e run 类 |

S5 是主体，风险最高；S1–S4 先把它需要的地基打好，并各自缩小 S5 的改动面。

## 架构

### 分层

```text
前端（界面/协议）     internal/chat（终端）  internal/acpserver（ACP）  internal/cli/run（一次性）  [web，后续]
                              │                     │                        │
                              ▼                     ▼                        ▼
宿主核心                internal/host：Host / Session（生命周期、输入合流、回合编排、服务、登记）
                              │
                              ▼
会话引擎与原语          internal/personal（Runner、steer、tasks、session origin）
                        internal/personal/process（登记、socket、锁）  internal/hooks
                        pkg/agentcore（内核、tools.Asker/Question、tasks、schedule）
```

- `internal/host` 不 import `internal/chat`、`internal/acpserver`、`internal/cli`、`internal/wiring`、`internal/web`（守卫测试固定）。
- runtime 的组装仍在 `internal/wiring`；前端拿到 runtime（Runner、Asker、Tasks、hooks client）后交给核心。核心不组装依赖（GR108）。
- 前端之间不互相 import。

### 核心对象

```text
host.Session（一个托管会话）
 ├─ Open(ctx, OpenOptions) → 打开/新建/handoff、origin 与交互打标、续开检查与接管、会话锁、登记槽、SessionStart
 ├─ Inbox：输入事件流（人的输入、投递、Stop 回复、任务唤醒、followup）+ 投递状态机（去重、回执、held、discard）
 ├─ Turn：回合编排（held 预注入、UserPromptSubmit、Runner.Run、PostToolUse、插话退回、回执结算、Stop、nudge/go）
 ├─ Services：空闲整理、后台 Stop、任务唤醒
 ├─ Commands：宿主命令能力（compact、tasks、undo/rewind/fork、model、dirs、session pin、context），带“回合中禁止”的规则
 └─ Close(reason) → 退出序列（丢弃排队、held 计数、SessionEnd、关闭服务、释放登记与锁）

host.Frontend（前端实现的接口）
 ├─ Event(personal.Event)            模型与工具的流事件、用量
 ├─ Notice(host.Notice)              宿主通知：投递到达、插话退回、hook 提示、空闲整理状态、任务摘要、接管、登记失败等，带类别与参数，前端自己格式化
 ├─ Ask(ctx, tools.Question) (string, error)   审批与确认（即 tools.Asker）
 └─ State(host.State)                空闲/回合中/等待回答/Stop 等待，前端据此画提示符或状态
```

- 前端通过 `Session.Submit(Input)` 交人的输入（文本、图片、mode=follow_up/steer），通过 `Session.Cancel()` 取消当前回合，通过 `Session.Commands()` 调宿主命令。
- 人的输入与其他输入事件在 Inbox 合流，合流规则沿用 `nextChatInput`：已到的人输入优先，投递按上限 10 条合并，注入的文本永远不当命令处理。
- “人的下一次输入”这一信号（hops 超限 held 的释放、Stop 等待被打断）由 `Submit` 触发，与前端种类无关。

### 宿主类型与能力

不同前端开启不同服务，由 `OpenOptions` 显式声明，默认值保持各宿主现状：

| 能力 | chat | ACP（S6） | run（S7） | web（后续） |
|---|---|---|---|---|
| 生命周期持有会话锁 | 是 | 是（会话打开到关闭） | 否（每回合） | 是 |
| 登记槽（ps/send/接管） | 是 | 是 | 否 | 是 |
| 续开唯一性检查 | 是 | 是 | 否 | 是 |
| 输入合流与投递 | 是 | 是（见“ACP 接入”） | 否 | 是 |
| 插话 | 是 | 是（投递 steer） | 否 | 是 |
| hooks | 是 | 是 | 否（D7） | 是 |
| 空闲整理 | 是 | 否（D8） | 否 | 是 |
| 任务唤醒 | 空闲时开回合 | 不开回合，通知并入下次 Prompt（现状） | 回合后催一轮（现状） | 空闲时开回合 |
| 交互打标 | 续开时 | 否 | 否 | 续开时 |

### 代码组织

参照 suga 自身（`internal/wiring` 装配、`internal/personal` 领域、`layering_test.go` 守卫）与 gofer（入口薄、命令在 `internal/commands`）。

| 位置 | 内容 |
|---|---|
| `internal/host/` | `session.go`（Open/Close）、`inbox.go`、`delivery.go`（投递状态机，自 `chat_input_delivery.go`、`chat_delivery.go` 迁入）、`turn.go`（自 `chat_turn.go` 的非渲染部分）、`steer.go`（自 `steering.go`、`steer_send.go` 的宿主部分）、`hooks.go`（自 `chat_hooks*`、`stop_background.go`）、`idle.go`（自 `chat_idle.go`）、`tasks.go`（唤醒）、`register.go`（自 `session_name.go`、`session_claim.go`、`session_message.go` 的接收侧）、`commands.go`、`frontend.go`（接口与 Notice 类别）、`layering_test.go` |
| `internal/chat/` | 终端前端：lineedit、按键与 pump、Renderer、layout、spinner、标题、OSC 通知、`!cmd`、命令解析与格式化、`chatAsker` 的终端呈现。`Run` 变为“组装 Frontend + host.Open + 驱动键盘输入” |
| `internal/acpserver/` | ACP 前端：Prompt → `Session.Submit` 并等本回合结束；SessionUpdate ← `Frontend.Event/Notice`；`RequestPermission` ← `Frontend.Ask` |
| `internal/cli/run.go` | run 前端：`host.Open`（无锁、无登记）+ 一次回合 + 现有的后台任务收尾 |
| `pkg/agentcore/tools/asker.go` | `Question.Kind`、`Question.Options`、`ErrAskCancelled` |
| `internal/personal/process/` | 登记多槽（新文件 `slots.go`），按会话识别自己 |
| `internal/output/` | `ModelLabel`、`FormatElapsed` |

单文件不超过 1000 行（GR104）；迁入 `internal/host` 的代码按上表拆分，不整块搬。

## 关键流程

### S2 切断 wiring → chat

1. `ErrAskCancelled` 定义移到 `pkg/agentcore/tools`（`var ErrAskCancelled = fmt.Errorf("ask cancelled: %w", context.Canceled)`），`internal/chat` 保留同名别名指向它，避免一次改动面过大；wiring 改用 `tools.ErrAskCancelled`。
2. wiring 的回答解析直接调用 `pkg/chatui`；`ApprovalPromptWithTranslator` 一并移到 chatui（chatui 不依赖 internal，翻译器以接口传入）。
3. `ModelLabel`、`FormatElapsed` 移到 `internal/output`，chat 与 run 都从这里取。
4. 新增守卫：`internal/wiring`、`pkg/sugasdk`、`internal/acpserver`、`internal/host` 的传递依赖不含 `internal/chat`（照 `internal/decide/layering_test.go` 写法）。

### S3 审批问题结构化

`pkg/agentcore/tools` 新增（只加字段，原字段不变）：

```go
// Kind 标识问题的类别，前端据此选择呈现方式。
type QuestionKind string

const (
    KindToolApproval  QuestionKind = "tool_approval"   // 写工具审批（主链）
    KindRulePersist   QuestionKind = "rule_persist"    // 总是允许后追问写入哪个规则文件
    KindOutsideDir    QuestionKind = "outside_dir"     // 目录外访问
    KindDanger        QuestionKind = "danger"          // 危险删除
    KindExternalOrigin QuestionKind = "external_origin" // 外部来源注入防护
    KindTrashOverflow QuestionKind = "trash_overflow"  // 回收站溢出永久删除
    KindMemoryWrite   QuestionKind = "memory_write"    // 记忆写入确认
    KindUndoConfirm   QuestionKind = "undo_confirm"    // undo、rewind、undo worker 的确认
)

// Option 是一个可选回答。Reply 是终端上输入的回答行，交回 Asker 调用方后按原有语法解析。
type Option struct {
    Reply  string // 例如 "y"、"a"、"d"、"yes"、"u"、"r"
    Label  string // i18n 键，前端显示用
    Deny   bool   // 这个选项是拒绝（用于“无人作答时的默认”与 ACP 的 reject 映射）
    Note   bool   // 选择后需要附一行说明（拒绝并说明）
}

type Question struct {
    // 原有字段不变：Tool, Details, Prompt, Source, Workspace, Args
    Kind    QuestionKind
    Options []Option
}
```

- 每个提问出处（盘点 Q1–Q12 与 undo/rewind）在构造 `Question` 时填 `Kind` 与 `Options`，`Options` 与该处现有的回答语法一一对应（例如危险删除只有 `yes` 与拒绝两项）。worker 的问题保留 `Source`。
- 解析不变：Asker 仍返回回答行字符串，出处仍用原来的解析函数。终端前端照旧显示 `Prompt` 并读一行，不看 `Options`；ACP、web 把 `Options` 渲染为按钮，回传所选项的 `Reply`。这样终端行为零变化，非终端前端不需要理解各类语法。
- 主链写审批的 diff：问题补带 `Args`（终端仍用渲染器记下的调用生成 diff，结果相同；非终端前端用 `diffview.Call(Workspace, Tool, Args)` 生成）。
- undo、rewind、undo worker 的确认改为经 `tools.Asker` 发 `KindUndoConfirm` 问题，原 `source.Ask` 路径删除；无终端时的行为（打印 notty 后取消）由 `ErrCannotAsk` 分支保持。
- 拒绝并说明：现有写审批没有“附说明”的回答，本期不新增该选项（web 0.6 原型里的“拒绝并说明”随 web 设计修订删除或另立需求）。

### S4 进程登记多槽

1. 槽的命名：槽 0 仍是 `<pid>.json` + `<pid>.sock`（chat 永远只用槽 0，旧版本完全兼容）；槽 n≥1 为 `<pid>.<n>.json` + `<pid>.<n>.sock`。每个槽一个 Server、一个 listener，ping 回的是本槽的会话，deliver 只收本槽会话的请求，路由问题不存在。
2. `Start` 分配本进程第一个空闲槽号；只删除本槽自己的 socket 路径，不碰其他槽。`Close` 只删本槽的记录与 socket。
3. 扫描：文件名接受 `<pid>.json` 与 `<pid>.<n>.json`；`trustedSocket` 按 (pid, n) 推出路径校验。判死时只删除该记录自己命名且可信的 socket，不再删“该 pid 的全部候选”；判死仍用 pid 存在性 + ProcStart + socket 探测，ProcStart 不同的旧记录按死处理，同 pid 新进程的其他槽不受影响（修复 PID 复用误删，R6S-4）。
4. 按会话识别自己：
   - `FindLive(records, sessionID, self)`、`WaitGone` 的排除条件改为“同 pid 且同槽”；同进程其他槽的同会话记录视为冲突（进程内重复认领可查出，R6S-11）；
   - `TakenNames` 只排除本槽，不排除本 pid 的其他槽；
   - `Peers` 排除“当前会话”而不是当前 pid，`senderOf` 按 ctx 里的会话 id 找本进程对应的槽，禁止发给自己按会话判断（R6S-3）。
5. 老版本 suga 扫描到 `<pid>.<n>.json` 时跳过、不删除：老版本看不到槽 n≥1 的会话（老 `suga send`、`ps` 看不到，老 `chat --resume` 会被会话锁挡住并报会话被锁定）。只有新宿主（ACP 多会话、web）用到槽 n≥1，升级 suga 即消除。
6. `process.go` 先在 S1 拆分，槽逻辑放新文件 `slots.go`。

### S5 宿主核心与 chat 前端

迁移原则：逐职责搬，每搬一项跑全量单测，阶段末跑全量 ptye2e；终端调用一律换成 `Frontend.Notice/Event/State`，Notice 的文字仍由 chat 前端按原来的 i18n 键与格式输出，屏幕结果不变。

1. 拆 `chatInputSource`：键盘、历史、行编辑留在 chat；`deliveries`、`deliveryStates`、`deliverySeen`、`deliveryWaiters`、`taskWake`、`taskNotice`、`taskPending` 迁入 `host.Inbox`，有自己的锁。chat 前端把键盘行转成 `Submit`。
2. 拆 `chatState`：渲染器、输入源、终端标题、通知器留在 chat；server、bgStop、idle、tasks、sendSettled、sessionHeld、turnDeliveries 等迁入 `host.Session`。
3. 回合编排迁入 `host.Turn`：`runOneTurn` 中 `render.*`、`source.SetBusy`、`title.Set`、notifier 的调用改为 Frontend 回调，其余逻辑原样迁移。
4. 插话退回分两条：宿主语义（退回内容转下一回合、结算 send 回执）在核心；“放回终端输入行”由核心发 `Notice{Kind: steer_returned, Text}`，chat 前端把文字放回编辑行，非终端前端显示为可重发的消息。
5. Stop hook 等待与“下一次输入打断”：核心在 `Submit` 到达时 Interrupt 等待中的 Stop，`lostReply` 并入下一回合，与现在一致。
6. 被接管：核心收到 takeover 请求时只结束这个托管会话（取消其回合 ctx、关闭登记、释放锁），通过 `Notice{Kind: taken_over, By}` 告知前端；chat 前端收到后打印原文案并退出进程（chat 一个会话一个进程，行为不变）。
7. 命令：命令的解析与输出格式化留在 chat；能力（compact 前后暂停空闲整理、undo/rewind 的 plan 与 apply、tasks 列表与 kill、fork、bg、model、dirs、session pin、context）放到 `host.Commands`，带“回合进行中禁止 undo/rewind/fork/bg”的规则（原在 `steering.go:205-232`）。
8. 退出序列迁入 `Session.Close`，顺序不变：渲染器先下线 → 丢弃排队投递 → held 计数 → 未跑 followup → 丢弃待发插话 → Stop Interrupt 与 lostReply → SessionEnd → 关空闲整理 → 关输入 → 关登记 → 释放锁；每一步的警告文字以 Notice 发给前端。
9. 交互打标：`Open` 在“续开且前端声明为交互式”时调用 `MarkSessionUsedInteractively`，补上 chat 调用点的单测。

### S6 ACP 接入

1. `NewSession`/`LoadSession` → `host.Open`（生命周期持有会话锁、登记槽、续开检查）。一个 ACP 连接开多个会话时，每个会话一个槽（S4）。
2. 续开冲突：`LoadSession` 遇到会话已被另一个宿主驱动时返回 ACP 错误，文案与 chat 的拒绝一致；ACP 不提供 takeover（客户端要接管需先关闭另一方）。
3. Prompt → `Session.Submit(follow_up)`，等本回合（含 Stop hook 触发的注入回合）结束再返回 `PromptResponse`。回合中再来 Prompt 仍拒绝（ACP 协议语义），插话经 socket 投递（`suga send --steer`）进入。
4. 空闲时到达的投递（`suga send` 普通消息）：ACP 不能自己开回合，投递在 Inbox 排队，状态为 queued，并入下一个 Prompt 的回合（与任务通知的现状一致）；`suga send --wait` 的回执在该回合结束时结算。会话关闭时排队投递按 discard 结算（与 chat 退出一致）。
5. hooks：SessionStart（会话打开时）、UserPromptSubmit、PostToolUse、Stop、SessionEnd（会话关闭或连接断开时）照 chat 执行；hook 的提示以 `agent_thought` 或日志给客户端（D9）。
6. Frontend.Ask → `RequestPermission`：`Options` 映射为 ACP 选项（`Deny` 的映射为 reject 类），所选项的 `Reply` 交回出处。危险删除、回收站、目录外访问的问题因此可以在 ACP 客户端作答（D6）。
7. ACP 的审批策略（`permissionHook`、`ACPPolicy`、会话内 always）不变。

### S7 run 接入

- `openRequestedSession` 换成 `host.Open`（不持锁、不登记、不做续开检查），会话打开逻辑与 chat、ACP 共用一份。
- 回合用 `host.Turn` 的非交互路径：无 hooks（D7）、无插话、无空闲整理；回合后的后台任务收尾（`finishBackgroundTasks`）保留在 run 前端。
- `runSummary` 改用 `internal/output` 的格式化函数。

## 安全、数据、运维与回滚

安全：

- 审批策略本期不变（chat 的 `chatApprover`、ACP 的 `ACPPolicy`），只改问题的承载结构；解析仍在原出处，`Options` 只是把现有可接受的回答列出来，前端回传的仍是回答行，非法回答按原解析落到拒绝。
- ACP 新增可作答的问题类别（危险删除、回收站、目录外访问）是放宽：原来一律拒绝，开放后由 ACP 客户端的人决定。是否开放由 D6 决定，默认建议开放但 trust/auto 档位行为不变。
- 进程登记目录权限不变（0700 / 受保护 DACL），socket 信任校验改为按 (pid, 槽) 推导，仍拒绝不可信路径。
- 新增登记使 ACP 会话可被本机 `suga send` 投递：权限与 chat 相同（同用户、本机 socket）。gofer 拉起的会话开始接收投递，hops 防环照常生效。

数据：

- 不改表结构、不迁移。ACP 会话生命周期持有会话锁后，同一会话在 ACP 打开期间，`suga run`/另一个 chat 续开会被拒绝或等待（与 chat 现在一致）；这是有意的唯一性保证。
- 登记目录新增 `<pid>.<n>.json` 文件名；老版本跳过不删。

运维与兼容：

- gofer 经 ACP 拉起的会话行为变化：出现在 `suga ps`、会执行用户配置的 hooks、持有会话锁到会话关闭。CHANGELOG“变更”一节写明；gofer 不需改动。若某个 hook 只想在终端 chat 生效，hooks 配置需要能按宿主区分（见 Q2）。
- 老版本 suga 与新版本混用：老 `suga send` 看不到槽 n≥1 的会话；老 `chat --resume` 被新 ACP 会话的锁挡住时报“会话被锁定”而不是新版的冲突提示。

回滚：

- 每步独立提交，可单独 revert。S5 是一次大迁移，按职责分多个提交，阶段内任何一步 ptye2e 回归即停在上一步。
- 回退版本：存储与 socket 请求格式不变，回退即恢复；残留的 `<pid>.<n>.json` 在对应进程退出后由新版本清理，老版本忽略。

测试：

- S1、S2：纯移动与依赖切断，单测全绿 + 守卫测试；全量 ptye2e 两平台。
- S3：每类问题的出处单测断言 `Kind` 与 `Options`，且每个 `Option.Reply` 经原解析得到预期结果（拒绝类 `Deny` 与解析结果一致）；终端 ptye2e 审批全类不变；undo/rewind 确认经 Asker 的单测与 ptye2e。
- S4：多槽登记、扫描、ping、deliver、Close 只删本槽、PID 复用（ProcStart 不同的旧记录与新进程多槽并存）、`FindLive` 同进程重复认领、`TakenNames`、`Peers`/`senderOf` 按会话；老格式记录照常识别。
- S5：`internal/host` 的无终端单测（假 Frontend、假模型）：输入合流顺序、投递去重与回执、held 与释放、插话与两类退回、Stop 等待被打断、任务唤醒、空闲整理暂停与恢复、被接管只结束该会话、Close 顺序；chat 全量 ptye2e 两平台作为行为不变的验收；补 chat 交互打标单测。
- S6：ACP 单测：Open 持锁与登记、LoadSession 冲突、Prompt 与 Stop 注入回合、空闲投递排队并入下次 Prompt、会话关闭结算、hooks 各事件、`RequestPermission` 选项映射；`scripts/acpprobe` 真实模型跑一轮带工具调用与 `suga send` 投递。
- S7：run 单测与 ptye2e run 类场景不变。
- 反向验证：去掉“Close 只删本槽”、去掉“按会话识别自己”、去掉 ACP 的 Open 持锁、去掉某类问题的 `Options`，对应测试必须失败。

## 决策

- D1 方向：先抽宿主核心，再做 web（用户 12-12“可以”）。
- D2 位置：`internal/host`。不放 `pkg/agentcore`（分层守卫禁止 import internal，且核心依赖 personal、hooks）；不公开为 pkg（SDK 接入列为后续，届时再决定是否开放）。
- D3 前端接口：`Event / Notice / Ask / State` 四个回调 + `Submit / Cancel / Commands` 三个入口。Notice 带类别与参数，文字由前端按 i18n 格式化，保证终端输出逐字不变。
- D4 审批结构化：`Question` 加 `Kind` 与 `Options`，`Option.Reply` 是回答行；解析留在原出处，终端不看 `Options`。理由：不改任何审批语义即可让非终端前端正确作答；代价是公开包加两个字段（只增不改，xhen 不受影响）。
- D5 登记多槽：每个托管会话一个槽（一份记录 + 一个 socket），槽 0 保持旧文件名。理由：每槽独立 socket，ping 与 deliver 天然按会话，不需要路由；chat 只用槽 0，对旧版本完全兼容。备选“共用 socket 按 session_id 路由”（web 0.6 的 D10）需要改 ping 语义且探测易误判，不选。
- D6 ACP 的守卫问题：危险删除、回收站、目录外访问在 ACP 上从“一律拒绝”改为“经 RequestPermission 询问”。推荐开放；不开放则 ACP 维持现状，只有 web 受益。
- D7 run 不执行 hooks：run 是一次性批处理，Stop hook 的 block 语义会让 run 无界续跑；保持现状。
- D8 ACP 不做空闲整理：ACP 会话由客户端控制生命周期，空闲期间可能随时关闭；保持现状，后续按需要开。
- D9 ACP 上 hook 提示的呈现：用 `agent_thought` 更新发给客户端（gofer 会记录），同时写日志。
- D10 SDK：本期不接入核心，只受益于依赖切断；xhen 有需要时另行设计。

## 待确认事项

- Q1：D6，ACP 客户端是否可以对危险删除、回收站、目录外访问作答（推荐：可以）。
- Q2：hooks 是否需要按宿主区分（例如只在终端 chat 跑的 Stop hook）。推荐：本期 hook 输入里加 `host` 字段（`chat`/`acp`），hook 脚本自己判断；不加配置开关。
- Q3：ACP 会话生命周期持锁后，gofer 同一会话在 ACP 打开期间不能再 `suga run`（原来可以交错，但会话锁每回合争用）。推荐：接受。
- Q4：S5 的迁移规模大（chat 约 2.8 万行中预计迁出 6–8 千行），是否接受分多次发版（S1–S4 一版，S5 一版，S6–S7 一版）。推荐：接受。

## 结论与人工计划 Gate

本设计确定宿主核心的边界、前端接口、审批问题结构化、进程登记多槽与 chat、ACP、run 的接入方式，作为 web 对话功能的前提。评审通过后请求用户批准；批准只授权编写实施计划，不授权实施。web 设计在本期完成后按本设计修订。

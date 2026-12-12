# suga 宿主核心抽取设计 Draft 0.1 评审：standards（规范与结构）轴

- 评审对象：`docs/design/2026-12-12-session-host-core-design.md`，Draft 0.1，提交 `e80025f9`；事实底稿 `docs/research/2026-12-12-host-responsibility-inventory.md`
- 轴：Standards/Governance（范围、分层与包归属、公开包、文档结构、测试与验收）
- 思考模式：`RIGOROUS`；只读评审，不改设计
- 对照：SR1101–SR1108、SR1401、SR1403/SR1405/SR1405.1/SR1410、SR1409、GR104/GR107/GR108/GR109/GR110、SR2002–SR2004、设计文档合同；仓库 `AGENTS.md`（分层、三项目分工、验证）；`pkg/agentcore/layering_test.go`、`internal/decide/layering_test.go`、`pkg/chatui/layering_test.go`
- 核对过的代码：`internal/acpserver/server.go`、`internal/cli/acp.go`、`internal/personal/gate.go`、`internal/personal/runner.go`、`internal/personal/process/{process,lock}.go`、`internal/wiring/{runtime,danger_guard,trash_guard}.go`、`internal/chat/{ask,approval_reply,chat_undo,render}.go`、`pkg/agentcore/tools/{asker,registry}.go`、`pkg/chatui/approval.go`；`go list -deps ./pkg/sugasdk`、`go list -deps ./internal/acpserver`；xhen 源码 grep

## 总体判断

- 范围与用户 12-12 原话相称：用户点名“web、chat、acp、run 共用”，属于 SR1405.1 的“用户明确要求平台化”，S5–S7 的抽象有授权；S4 多槽是 web 与“一个 ACP 连接多会话”的前提；S6 正面回应“ACP 宿主也不完整”。SDK 列为非目标符合 `AGENTS.md` 三项目分工（SDK 的宿主由 xhen 提供）；不统一 chat 与 ACP 的审批策略符合 SR1403（与本期目标无关）。超出最小充分的有两处：`host.Commands`（HG-4）和 undo/rewind 确认改走 `tools.Asker`（HG-3）。
- 分层方向 `前端 → internal/host → personal/process/hooks/agentcore` 成立，守卫可用 `go list -deps` 落地。但核心对象“前端拿到 runtime 后交给核心”与 ACP 的“每个 Prompt 开一个 runtime”直接冲突，照文实施会让 ACP 的每个 Prompt 因会话锁失败（HG-1，阻断）。
- 公开包：`tools.Question` 只加字段、`ErrAskCancelled` 迁入 `pkg/agentcore/tools`，都只用标准库，满足 `layerAllowed["tools"] = {"api","testing"}`；xhen 源码里没有 `tools.Question`、`ErrAskCancelled` 的使用（grep 无结果），不受影响；`pkg/sugasdk` 的传递依赖目前确实含 `internal/chat`（`go list -deps` 已核对），S2 能消除它。
- 暴露度判为 Full 成立：本期改变审批这一安全边界（D6），按 SR1409 不能进入本机工具档；仓库有 `.github/workflows/release.yml` 与 `v0.9.x` tag 可作为可核实事实。
- 文档结构齐全：修订记录、思考模式、scope freeze、暴露度、review budget、停止条件、事实/决策/待确认、Gate 都在，引用的 R6S-1～R6S-4、R6S-3/4/11 与 web 评审原文一致。

## 发现

### HG-1 CORE_BLOCKING（BUG）：ACP 每个 Prompt 开新 runtime，与“托管会话生命周期持有会话锁”冲突，S6 照文实施后每个 Prompt 都会因会话锁失败

- 证据：
  - 设计 `:164` “前端拿到 runtime（Runner、Asker、Tasks、hooks client）后交给核心”；`:195` ACP “生命周期持有会话锁：是（会话打开到关闭）”；`:298` `NewSession`/`LoadSession` → `host.Open`（持锁）。
  - ACP 现状是每个 Prompt 开一个新 runtime：`internal/acpserver/server.go:361-363`（注释“Every turn opens a fresh runtime”），`NewSession`/`LoadSession` 用的是另一个只读 runtime（`server.go:220`、`:248`）；`internal/cli/acp.go:46-49` 注释“each prompt opens its own runtime”。
  - 会话锁的“已持有”记录在 Runner 实例上：`internal/personal/gate.go:221-255` `HoldSessionLock` 写 `r.heldLocks`；`internal/personal/runner.go:569-583` `Run` 只认本 Runner 的 `heldLocks`，否则 `AcquireSessionLockContext(..., 30*time.Second)`。会话锁是 OS 文件锁（`process/lock.go:29-60`），同进程另一个句柄同样拿不到。
  - 结果：`host.Open` 用 Runner A 持锁后，Prompt 新开的 Runner B 在 `Run` 里等 30 秒，然后返回 `ErrSessionLocked`。
  - 同一问题也落在 GR108 分工上：核心“不组装依赖”，但 ACP 的 runtime 是按 Prompt 由 `cli/acp.go` 的 `OpenRuntime` 回调组装（随 Prompt 的模型、read_only、MCP servers、gate 变化），设计没有说核心拿到的是“一个 runtime”还是“一个按回合开 runtime 的工厂”。web 0.6 的 R6S-6 也是这个接缝。
- 建议：在设计里新增一条决策，二选一并写清代价：
  1. ACP 改为会话生命周期一个 runtime：写明 Prompt 级的模型切换、read_only、MCP servers、per-prompt gate 如何改为会话级或可热切；
  2. 锁由宿主核心持有，Runner 识别“本进程已持有”：例如把 `heldLocks` 提到进程级共享登记，或经 `RunRequest`/ctx 传入已持有标记；改 `personal/runner.go` 前须先拆分（它已是 1000 行，GR104，见 HG-10）。
  并在“核心对象”里给出 `host` 接收的输入结构（字段清单：Runner 或 Runner 工厂、Asker 绑定点、Tasks、hooks client、模型切换函数），说明它不 import `internal/wiring`。S6 测试加“同一会话连续两个 Prompt 都成功且不等锁”。

### HG-2 CORE_CORRECTIVE：D6 / S6 第 6 步缺 wiring 改动，且与“ACP 审批策略不变”的说法不一致

- 证据：
  - 设计 `:303` “危险删除、回收站、目录外访问的问题因此可以在 ACP 客户端作答”；`:304` “ACP 的审批策略不变”；代码组织表（`:209-217`）没有 `internal/wiring` 一行。
  - 现状这三类问题都挂在 chat 的审批器上：`internal/wiring/runtime.go:288-304` 只在 `opts.ChatMode` 下创建 `BindableAsker` 与 `chatApprover`；`danger_guard.go:46` 的 `chat` 字段是 `*chatApprover`，`:76` 与 `trash_guard.go:58-60` 在 `g.chat == nil`（ACP、run、SDK）时直接拒绝；目录外访问问题在 `chatApprover.askOutsideDir` 里（盘点 Q3）。
  - 所以让 ACP 能作答，必须改 wiring 的守卫组装（守卫拿一个与 `chatApprover` 无关的 Asker，ACP runtime 也要有可绑定的 Asker），这既是包归属的改动，也是安全边界的改动。
- 建议：在代码组织表加 `internal/wiring` 一行，写明守卫改为依赖 `tools.Asker`（或 `CanAsk` 探针）而不是 `*chatApprover`、ACP runtime 如何得到按会话绑定的 Asker；“安全”一节写清这是 D6 带来的守卫装配变化。若不想在本期动 wiring，把 D6 改为 deferred，用户可见结果第 3 条相应收窄。

### HG-3 CORE_CORRECTIVE：undo/rewind 确认改走 `tools.Asker` 会改变终端行为，并把宿主命令概念放进 agentcore 的审批合同

- 证据：
  - 设计 `:66`、`:267` undo、rewind、undo worker 的确认改为经 `tools.Asker` 发 `KindUndoConfirm`；`:139` 宣称 S3“终端行为零变化”。
  - `internal/chat/ask.go:49-58` `chatAsker.Ask` 会 `suspendStatus`、发桌面通知 `approval.notify.waiting`、按 `ApprovalDiff/ApprovalDetails/ApprovalPrompt` 呈现；现在的 undo 确认是 `s.source.Ask(s.ctx, "", T(undoConfirmKey))`（`chat_undo.go:192`），没有通知、没有审批格式。改走 Asker 后终端会多出桌面通知和不同的提示格式。
  - undo/rewind 是人在前端发起的命令，不是工具执行的审批；`pkg/agentcore/tools` 是内核能力层的审批合同，把 `KindUndoConfirm` 放进去是概念越层。
  - 设计 `:292` 已打算把 undo/rewind 拆为“plan 与 apply”放进核心，确认天然可以留在前端：前端拿到 plan，问人，再调 apply。
- 建议：删掉“undo/rewind 确认走 Asker”与 `KindUndoConfirm`，改为“核心提供 plan/apply，确认由前端做”（SR1403/SR1410 最小充分）；web 需要的确认由 web 前端自己呈现。

### HG-4 CORE_CORRECTIVE：`host.Commands` 本期只有 chat 一个使用方，也没有验收

- 证据：
  - 设计 `:68`、`:175`、`:292` 把 compact、tasks、undo/rewind/fork、bg、model、dirs、session pin、context 的能力迁入 `host.Commands`；`:191-203` 的能力表里 ACP、run 都不用命令（ACP 只有 SetSessionMode/ConfigOption，盘点第 19 项）。
  - S5 的测试清单（`:341`）没有一条覆盖 Commands；反向验证（`:344`）也没有。
- 建议：二选一：① 本期只把与回合编排耦合的规则下沉（“回合中禁止 undo/rewind/fork/bg”、compact 前后暂停空闲整理），其余命令能力随 web 设计再抽（SR1405 deferred）；② 保留则补验收：每个命令能力一条无终端单测，以及“回合中拒绝”的反向验证。

### HG-5 CORE_CORRECTIVE：S2 的几处事实与动作需要更正

- 证据：
  - `:226` “`ApprovalPromptWithTranslator` 一并移到 chatui（翻译器以接口传入）”：它已经在 `pkg/chatui/approval.go:68`，参数是 chatui 自己的 `Translator`；`internal/chat/approval_reply.go:35-36` 只是转发。只需要把 wiring 的 import 换掉。
  - `:225` 新定义写成 `fmt.Errorf("ask cancelled: %w", context.Canceled)`，现文案是 `"确认被取消: %w"`（`internal/chat/ask.go:16`）。迁移改了错误文本，与“纯移动、无可见变化”不符；要么保留原文，要么在设计里说明改动与影响面。
  - `:227` 把 `ModelLabel`、`FormatElapsed` 移到 `internal/output`，对“切断 wiring → chat”没有作用：`internal/cli` 仍因 `cli/chat.go:9` import chat，S2 的守卫（`:228`）也不检查 cli。这两个函数各 3 行（`render.go:920-944`）。
  - `:225` 在 `internal/chat` 保留别名“避免一次改动面过大”：chat 以外只有 wiring 的两个测试用到它（`chat_approver_worker_test.go`、`worker_judge_test.go`），直接改掉就行，不需要兼容别名。
- 建议：更正第一条事实；第二条写明文案保留原文；第三条移到 S7（run 接入时顺手），或注明只是为了 S7；第四条删掉别名。

### HG-6 CORE_CORRECTIVE：守卫不足以固定“核心不依赖终端”与“前端互不依赖”

- 证据：
  - 核心目标（`:17`）是“不依赖终端的宿主核心”，但 `:163` 的守卫只禁止 `internal/chat`、`acpserver`、`cli`、`wiring`、`web`。核心若直接 import `pkg/chatui/lineedit`、`lineedit/pump`、`internal/output/termtext` 或 `internal/clipboardimage`，守卫照样通过。
  - `:165` “前端之间不互相 import” 没有守卫；`:228` 新增守卫只覆盖“不含 internal/chat”。
  - 守卫放在哪里没写：`internal/decide/layering_test.go` 的写法是每个被守护的包各自一个测试。
- 建议：`internal/host/layering_test.go` 的禁止表加入终端包（`pkg/chatui/lineedit/...`、`internal/output/termtext`、`internal/clipboardimage`）；加一条“`internal/chat` 不依赖 `internal/acpserver`”；写明 S2 的守卫测试文件分别放在 `internal/wiring`、`pkg/sugasdk`、`internal/acpserver`（`go list -deps .`），或集中在一个表驱动测试里，二选一。

### HG-7 CORE_CORRECTIVE：Q2 的推荐会改 hook 输入接口，范围里没有；D6 与 Q1 是同一件事

- 证据：
  - `:362` Q2 推荐“本期 hook 输入里加 `host` 字段（chat/acp）”，这是 hooks 的外部输入格式变化；S1–S7（`:62-70`）与非目标（`:72-79`）都没提，测试也没有。
  - `:353` D6 写在“决策”里，但内容是“推荐开放；不开放则……”，`:361` Q1 又把它列为待确认；用户可见结果第 3 条（`:48`）依赖它。
- 建议：Q2 若推荐加字段，就把它写进 S6 的范围与测试（hooks 输入新增字段、CHANGELOG），否则推荐“本期不加，按需另立”。D6 改为“提案（待 Q1）”，避免事实/决策/待确认混写。

### HG-8 CORE_CORRECTIVE：GR109 没有落到本期新增或改动的写路径

- 证据：
  - `:129` 只把 GR109 列为适用规范。本期会改或新增的写路径有：登记扫描里的判死清理（S4 第 3 步直接改 `process.go:752-757`，那里现在是 `_ = os.Remove(path)` 与 `_ = os.Remove(trusted)`）；`Close` 只删本槽；ACP 会话关闭时结算排队投递（`:301`）与 SessionEnd（`:302`）；ACP 登记失败。
  - chat 的退出警告“以 Notice 发给前端”（`:293`），但 ACP 在连接已断时 Notice 送不到客户端，设计没说落到哪里。
- 建议：加一张小表，逐条写“失败时怎么处理”：best-effort 删除保留但记 Warn 并注明可忽略的理由；ACP 前端收到的 Notice 在客户端不可达时一律写日志；ACP 登记失败是拒绝打开会话还是降级为不可投递（写清并加测试）。

### HG-9 CORE_CORRECTIVE：反向验证与 characterization 没有覆盖关键新逻辑

- 证据：
  - `:344` 反向验证只列四项：Close 只删本槽、按会话识别自己、ACP Open 持锁、某类问题的 Options。S6 的新行为（ACP 执行 hooks、空闲时到达的投递排队并入下一个 Prompt、`--wait` 回执在该回合结算、LoadSession 冲突拒绝）和 S5 的“被接管只结束该会话”“Submit 释放 held”都没有反向验证。
  - S1–S5 是内部等价重构，SR1409 要求每个改动站点有 characterization 覆盖与基线回放。盘点 5.3 列出的缺口（任务唤醒只有 ptye2e、claim/takeover 单测薄、chat 交互打标无覆盖）中，设计只补了交互打标（`:294`、`:341`）。
- 建议：反向验证补上述 S5/S6 项目；在 S5 开始前加一步“先补 characterization”：任务唤醒、claim/takeover 各补一条单测或 ptye2e 场景，跑出基线，迁移后回放。

### HG-10 SUGGESTION：GR104 的拆分清单与顺序

- 证据：S1（`:64`）只拆 chat.go、chat_input.go、process.go、runtime.go。HG-1 的方案 2 要改 `internal/personal/runner.go`（1000 行）；chat 前端新增的 Notice 格式化如果放进 `internal/chat/render.go`（949 行）会超限。另外 chat.go、chat_input.go 先在 S1 拆一次、S5 再搬一次，同一段代码动两次。
- 建议：S1 清单按 HG-1 的结论补上 runner.go；写明 Notice 格式化放在新文件（如 `internal/chat/notice.go`）；chat.go、chat_input.go 的拆分可以并入 S5 的第一步（先拆结构再搬职责），减少一轮纯移动。计划里每步结束加一条行数检查（列出 ≥ 950 行的非测试文件）。

### HG-11 SUGGESTION：新类型的命名与 Label 语义

- 证据：`pkg/agentcore/tools/registry.go:15-19` 已有 `type Kind string` 与 `KindNative`、`KindMCP`；设计 `:239-246` 在同一个包加 `KindToolApproval`、`KindDanger` 等常量（类型是 `QuestionKind`），读者容易与工具种类混淆。`Option.Label` 写作“i18n 键”，但 agentcore 不依赖 `internal/i18n`。
- 建议：常量改用 `Question` 前缀（如 `QuestionToolApproval`、`QuestionDanger`）；注明 `Label` 是不透明的消息键，由前端用自己的翻译器解析，agentcore 不解释它。

### HG-12 SUGGESTION：D5 少了一个更小的备选

- 证据：盘点 §6.8 给出两个候选：“每会话一份记录、socket 按会话路由”与“规定一个进程只托管一个可投递会话”。D5（`:352`）只和“共用 socket 按 session_id 路由”比较。
- 建议：按 SR1410 补一句为什么“一个进程一个可投递会话”不够（web 要同时托管多个会话；一个 ACP 连接可以开多个会话），使 D5 的必要性有据可查。

### HG-13 SUGGESTION：“已确认事实”里的外部参照与暴露度依据

- 证据：`:127` OpenCode、Codex 的架构描述没有核实来源，却放在“已确认事实与规范”里；`:20` 暴露度依据写“有 release 流水线与 tag”，没有给出可核实的位置。
- 建议：外部参照移到单独的“参考”小节并注明未核实；暴露度一行引用 `.github/workflows/release.yml` 与已发布 tag，判定理由以“改变审批安全边界（D6）”为主。

## 结论

- CORE_BLOCKING：1 条（HG-1，BUG：ACP 每个 Prompt 开新 runtime，与托管会话生命周期持锁冲突，S6 照文实施后 Prompt 会因会话锁失败）。
- CORE_CORRECTIVE：8 条（HG-2～HG-9）。
- SUGGESTION：4 条（HG-10～HG-13）。

BLOCKED

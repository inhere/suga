# suga 宿主核心抽取设计 Draft 0.2 评审：standards 轴第 2 轮（闭合确认）

- 评审对象：`docs/design/2026-12-12-session-host-core-design.md`，Draft 0.2，提交 `479dcd7b`；新调研 `docs/research/2026-12-12-agent-host-architecture-survey.md`
- 上一轮：[standards-review.md](standards-review.md)（Draft 0.1，BLOCKED，HG-1～HG-13）
- 轴：Standards/Governance；思考模式 `RIGOROUS`；只读
- 本轮核对的代码：`internal/personal/{gate,runner,compact,segment_clear,undo_runner}.go`、`internal/personal/process/lock.go`、`pkg/sugasdk/types.go`、`internal/acpserver/*.go` 行数、`coder/acp-go-sdk v0.20.0` 的 `types_gen.go`；`go list -deps` 检查 personal、process、hooks、agentcore 是否依赖终端包；`git tag -l 'v0.66*'`

## 第 1 轮发现的闭合情况

| ID | 判定 | 0.2 依据 | 说明 |
|---|---|---|---|
| HG-1 | 已解决（另有新发现 HG2-1） | `:63`、`:106-109`、`:315-319`、`:337`、D8 `:406` | 会话锁改为“进程内持有表 + ctx 凭据”，ACP 每回合仍新开 runtime，回合 ctx 带凭据；`:170` 写明 ACP 交给核心的是“按回合开 runtime 的工厂”；runner.go 在 S1 先拆。只有 `Runner.Run` 一处列了凭据检查，其余取锁点见 HG2-1 |
| HG-2 | 已解决（缩小范围） | `:81`、`:345`、`:356`、D6 `:404` | ACP 的危险类守卫保持拒绝，不改 wiring 的守卫装配；理由（自动客户端会代答）写进了决策 |
| HG-3 | 已解决 | `:293`、`:227` | undo/rewind 的确认留在 chat 前端，`KindUndoConfirm` 已删除 |
| HG-4 | 已解决 | `:184`、`:329` | 只下沉“回合中禁止”规则（`Session.Guard`），命令的执行留在 chat |
| HG-5 | 已解决 | `:115-116`、`:239-241` | 事实更正；保留原文案；不保留别名；`ModelLabel`/`FormatElapsed` 不移动 |
| HG-6 | 已解决 | `:171-174` | 加了终端包禁止表与前端互斥守卫，并说明照 `decide` 的写法（`go list -deps`）。已核对：`internal/personal`、`personal/process`、`internal/hooks`、`pkg/agentcore/...` 的传递依赖都不含 `pkg/chatui/lineedit`、`pump`、`pkg/chatui/termtext` 或剪贴板包，守卫一落地就能通过。注：`internal/personal` 传递依赖 `internal/output/termtext`，它不在禁止表里，这样是对的；“剪贴板图片包”建议写成路径 `internal/clipboardimage` |
| HG-7 | 已解决 | `:82`、D6/D7 `:404-405`、`:410-414` | hooks 的 `host` 字段已删；D6 改为确定的决策；原 Q1/Q2 已移除 |
| HG-8 | 部分解决 | `:366-375` | GR109 写路径表已加，但有两处不对，见 HG2-2 |
| HG-9 | 已解决 | `:311-313`、`:392-395` | S5 前先补 characterization；反向验证覆盖了空闲投递、`--wait` 回执、被接管只结束该会话、凭据放行、`turn_end` 出错路径 |
| HG-10 | 已解决 | `:69`、`:227`、`:389` | runner.go 纳入 S1；chat.go 的拆分并入 S5；Notice 格式化放进新文件；每步检查行数 |
| HG-11 | 已解决 | `:249-278` | 常量改用 `Question` 前缀；`Label` 注明是不透明键 |
| HG-12 | 已解决 | D5 `:403` | 写明“一个进程只托管一个可投递会话”为什么不够 |
| HG-13 | 已解决 | `:22` | 暴露度引用 `release.yml` 与 `v0.66.1`（tag 已核实存在）；外部参照移到 D3 与调研文档 |

## 0.2 新增内容的检查

范围（SR1410/SR1405）：

- 用户 12-12 要求参照 AG-UI 等协议检查事件遗漏，所以调研和前端接口调整有授权。`Activity`、`SubmitResult`、`Cancel` 只取消回合、`turn_end` 都直接服务 chat 的等价迁移或 ACP 接入，属于必要部分。序号续读、参数流式、多前端都已后置（`:85`），收敛得当。
- 超出本期验收的有两处：State 映射到 ACP 的状态通知，以及 `MessageID`（见 HG2-3、HG2-4）。

分层：依赖方向与 GR108 分工（`:170`）写清了：wiring 组装依赖，ACP 的按回合工厂留在 `cli/acp.go`，核心不 import wiring。持有表放在 `internal/personal`，归属合理。

GR104：
- `internal/acpserver/server.go` 现在 685 行。S6 要把生命周期和事件出口搬进 ACP 前端，S1 的行数检查覆盖了这一点。
- 建议在计划里把事件出口放进新文件，例如 `acpserver/events.go`。

文档结构：
- 修订记录逐条对应了第 1 轮的发现 ID；状态、思考模式、停止条件、事实/决策/待确认的分离都正确。
- review budget 一行删掉了 0.1 的“建 ledger”（见 HG2-5）。

## 新发现

### HG2-1 CORE_CORRECTIVE：持有凭据只写了 `Runner.Run`，另外三处取锁点没有覆盖

- 证据：
  - `:317` 只写“`Runner.Run` 取锁前检查 ctx 中的凭据”；`:318` 写“原 `HoldSessionLock` 改为基于持有表实现，chat 行为不变”。
  - 现在读 `r.heldLocks` 决定“是否自己取锁”的地方有四处：
    - `runner.go:570`（Run）；
    - `compact.go:817`（`breakSegment`，即 `:compact` 与空闲整理）；
    - `segment_clear.go:62`（`ClearContext`）；
    - `undo_runner.go:72-78`（`heldLockForUndo`）。
  - 如果实现只改了 Run 而去掉 `heldLocks`，chat 的 `:compact`、空闲整理、`:clear`、`:undo` 就会去取已被本进程持有的锁，等 30 秒后失败。这与“chat 行为不变”冲突。
- 建议：在 S5“会话锁持有表”一节列出这四处取锁点，写明统一改为“凭据或持有表”判定。characterization 加一条：chat 持锁期间 `:compact`、`:undo` 照常成功。另加一条反向验证：去掉 compact 的凭据检查后，该测试失败。

### HG2-2 CORE_CORRECTIVE：GR109 表有一处事实错误，一处不满足 GR109 的最低要求

- 证据：
  - `:372` 写“锁文件由下次取锁的过期判定兜底”。会话锁是 OS 文件锁（`process/lock.go:26-29` 注释：进程退出时由 OS 释放），没有过期判定。进程还活着而 `Close` 失败时，锁会一直占到进程退出。
  - `:374` 发往已断开 ACP 客户端的 Notice/Event“写 Debug 日志并丢弃”。GR109 要求 best-effort 的发消息路径至少记 Warn，并注明可以忽略的理由。
- 建议：
  - 第一处改为“`Close` 失败写 Warn；锁在进程退出时由 OS 释放（ACP 进程随连接结束）”；
  - 第二处改为“每个会话首次发送失败记一条 Warn（注明客户端已断开、后续丢弃），之后 Debug”。

### HG2-3 CORE_CORRECTIVE：D9/Q2 没有列全 ACP 的新出站通知，State 映射也没有验收

- 证据：
  - Q2（`:413`）只说 ACP 客户端会多收到“思考增量与工具结果内容”。实际上 S6 第 6 步（`:344`）还新增了几类出站通知，它们都是 ACP 的外部输出变化：
    - `turn_input` → `user_message_chunk`；
    - Notice → `notice`/`agent_thought_chunk`；
    - `State` → `session_info_update`/`current_mode_update`。
  - S6 的测试（`:393`）覆盖了思考、工具结果内容和 Notice 映射，没有覆盖 State 映射。用户可见结果（`:51`）也只列了思考与工具结果。
  - 本期没有哪条验收依赖 ACP 收到 State 通知（SR1410）。
- 建议：二选一：
  - ① State 到 ACP 的映射后置（`State` 接口照留，chat 要用）；
  - ② 在 Q2 和用户可见结果里列全这几类通知，S6 补 `session_info_update`/`current_mode_update` 的单测。
  
  `user_message_chunk` 与 `notice` 同样要写进 Q2。

### HG2-4 CORE_CORRECTIVE：`MessageID` 的 SDK 影响说法不对，也没有验收

- 证据：
  - `:201` 写“`pkg/sugasdk` 转发的事件多一个字段，兼容”。但 sugasdk 的 `Event` 是独立的公开结构体，由 `convertEvent` 逐字段转换（`pkg/sugasdk/types.go:130-151`、`:354`），注释写明“只带稳定字段”。`personal.Event` 加字段不会传到 SDK；如果要传，就要改公开包，与非目标“不改 sugasdk”（`:80`）冲突。
  - `MessageID` 要改 `personal/runner.go`（S1 拆分后的文件），本期唯一的使用方是 ACP chunk 的 `messageId`。但 S6 测试与反向验证（`:393-395`）都没有提它。
- 建议：
  - `:201` 改为“SDK 的 `Event` 不变，本期不转发 `MessageID`”；
  - S6 测试加一条：同一次模型调用的 chunk 带相同的 `messageId`，下一次调用换新值。
  - 如果不打算在本期验收它，就把 `MessageID` 后置到 web。

### HG2-5 SUGGESTION：review budget 去掉了 ledger，但 Full 档按 SR1409 需要 ledger

- 证据：0.1 的 `:21` 写“两轴评审，建 ledger”，0.2 的 `:23` 不再提 ledger；评审目录里也只有两轴的报告，没有 `review-ledger.json`。暴露度仍判为 Full（`:22`）。
- 建议：补建 ledger，记下第 1 轮（两轴 BLOCKED）和本轮的结论；或者在 `:23` 写明为什么不建，并引用规则。这不影响设计内容。

### HG2-6 SUGGESTION：`State` 的字段只保留有使用方的

- 证据：`:202` 的 `State` 含 `Session{…Dirs, Pinned}`、`Queue{Steer, FollowUp, Held}`、`Tasks{Running}`。chat 现在的提示符和状态行用到其中一部分，其余字段是给 web 用的。
- 建议：在计划里按 chat 和 ACP 实际读取的字段实现，web 需要的字段随 web 设计补（SR1405 deferred）。字段只增不改，后补的成本很低。

## 结论

- 第 1 轮的 HG-1～HG-13：12 条已解决，HG-8 部分解决（转为 HG2-2）。
- 本轮新发现：CORE_BLOCKING 0 条；CORE_CORRECTIVE 4 条（HG2-1～HG2-4）；SUGGESTION 2 条（HG2-5、HG2-6）。
- CORE_CORRECTIVE 可以在计划前做一次纠正修订，不改变用户结果的主线。HG2-3 若选②，会改变 ACP 客户端看到的内容，需要用户经 Q2 确认。

PASS

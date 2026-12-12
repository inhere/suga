# suga 宿主核心抽取设计 Draft 0.3 评审：standards 轴第 3 轮（闭合确认）

- 评审对象：`docs/design/2026-12-12-session-host-core-design.md`，Draft 0.3，提交 `5afe0263`（相对 0.2 `479dcd7b` 的 diff）
- 上一轮：[standards-review-r2.md](standards-review-r2.md)（PASS，HG2-1～HG2-6）
- 轴：Standards/Governance；思考模式 `RIGOROUS`；只读
- 本轮核对的代码与产物：`pkg/agentcore/tasks/tasks.go:270-320`、`internal/personal/tasks.go`（221 行）、`internal/personal/{compact,segment_clear,undo_runner}.go`、`internal/cli/gc_maintenance.go:125-140`、`review-ledger.json` 的顶层字段
- 按协调者说明，ledger 的 `git_root` 使用 `<WP>` 占位符是有意的，本轮不评。

## 第 2 轮发现的闭合情况

| ID | 判定 | 0.3 依据 | 说明 |
|---|---|---|---|
| HG2-1 | 已解决 | `:319`、`:398`、`:401` | 四处取锁点（Run、`breakSegment`、`ClearContext`、undo）已逐条列出，统一改为检查 ctx 凭据；characterization 补了“`:compact`/`:clear`/`:undo` 持锁期间不自锁”，反向验证写明覆盖四处。行号与代码一致（`compact.go:816`、`segment_clear.go:61` 是 `locksMu.Lock()` 所在行） |
| HG2-2 | 已解决 | GR109 表 `:378`、`:380` | 锁的释放改为“OS 文件锁，最迟随进程退出释放”；断开的客户端改为首次失败记 Warn、关闭时汇总一条 Warn |
| HG2-3 | 已解决 | `:204`、`:350`、Q2 `:419` | `State` 本期不映射到 ACP；Q2 列全了 ACP 的新出站内容（thought、工具结果 content、`user_message_chunk`、notice），用户已确认 |
| HG2-4 | 部分解决 | `:203` | SDK 的说法已更正（`sugasdk.Event` 不变、不转发 `MessageID`）。但 `MessageID` 仍在本期范围内，S6 测试（`:399`）与反向验证（`:401`）都没有它，见 HG3-2 |
| HG2-5 | 已解决（附建议） | `:24` | 已建 ledger（schema 2.2.0），`open_core_blockers = [HS2-1]`，与设计 `:24` 的说明一致。用户选择第 3 轮的记录方式见 HG3-3 |
| HG2-6 | 已解决 | `:204` | `State` 本期只实现 chat 实际读取的字段，其余随 web 补 |

## 0.3 新增内容的检查

- 回合中 `Close` 的 exiting 语义（`:200`）：
  - 这是 chat 现有 `turnEnd.exited` 行为的等价迁移，不是新功能，没有超出范围；
  - 落在核心里（Inbox 停止取输入、排队投递按 discarded 结算），chat 前端只负责调用，分层正确；
  - characterization（`:398`）与反向验证（`:401`“回合中 Close 不再取新输入”）都覆盖了。
- 四处取锁点：见 HG2-1。持有表放在 `internal/personal`，取锁点也都在 personal，没有新增跨层依赖。
- 托管会话 id 的 ctx 键放在 `internal/personal`（`:305`）：
  - host 与 wiring 都已依赖 personal，wiring 的 `Peers`/`senderOf` 能直接读，不需要 wiring import host，分层正确；
  - 但后台任务的出处引用有误，写入方式也没说清，见 HG3-1。
- ACP 工具事件出口（`:346-350`）：
  - `tool_call` 的字段与审批时序保持现状，worker 路径不变，`State` 后置，比 0.2 收窄了；
  - 新增的结果 content 经现有脱敏与截断，没有引入新的信息出口；Q2 已获用户确认；
  - 测试（`:399`）覆盖了字段一致、`tool_call` 先于 `request_permission`、load 冲突不回放。
- gc 维护窗口：与 `cli/gc_maintenance.go:128-140` 一致（有任何登记记录即整体拒绝）；用户可见结果（`:50`）与 Q3（`:420`）都写明了，用户已确认。
- 文档结构：
  - 0.3 的修订记录逐条对应了 HS2/HG2 的 ID，并注明“未另行评审”；状态行写明第 3 轮由用户选择、Q1–Q3 已确认；
  - 待确认事项逐条写了确认依据（用户 2026-12-12，按推荐）。
- 范围（SR1410/SR1405）：0.3 没有新增模块、协议或外部动作，新增内容都直接对应上一轮的发现。

## 新发现

### HG3-1 CORE_CORRECTIVE：后台任务的出处引用有误；写入方式没说清，有被实现成改动公开包的风险

- 证据：
  - `:305` 说后台任务“在新的 `context.Background()` 里运行（`personal/tasks.go:316`）”。但 `internal/personal/tasks.go` 只有 221 行；新 ctx 实际在 `pkg/agentcore/tasks/tasks.go:316`（`Manager.Start` 中 `context.WithCancel(context.Background())`）。
  - `pkg/agentcore/tasks` 受 agentcore 分层守卫约束，不能 import `internal/personal`，所以它自己读不到托管会话 id。好在 `tasks.Spec.Run` 是调用方构造的闭包（`tasks.go:132-133`）：发起方（personal 或 wiring 里启动后台子 agent 的地方）可以先取出 id，再在闭包内写入任务 ctx，不需要改 agentcore。
  - 设计只写了“启动时……显式写入任务 ctx”，没有说在哪一层写。实现者有可能给 `agentcore/tasks` 加一个 ctx 传递钩子，那就是对公开包的额外改动。
- 建议：把引用更正为 `pkg/agentcore/tasks/tasks.go:316`，并写明“由构造 `Spec.Run` 的一方在闭包里写入托管会话 id，`pkg/agentcore/tasks` 不改”。代码组织表里 `pkg/agentcore` 一行保持只有 `tools/asker.go`。

### HG3-2 CORE_CORRECTIVE：`MessageID` 仍在本期范围内，但没有验收

- 证据：
  - `:203` 保留了“Runner 对 `text_delta`、`reasoning_delta`、`message_stop` 填 `<turnID>-<模型调用序号>`，ACP 填到 chunk 的 `messageId`”，这要改 `personal/runner.go`。
  - S6 测试（`:399`）与反向验证（`:401`）都没有涉及 `messageId`。
- 建议：S6 测试加一句“同一次模型调用的 `agent_message_chunk`/`agent_thought_chunk` 带相同的 `messageId`，下一次调用换新值”。或者把 `MessageID` 后置到 web（SR1405）。

### HG3-3 SUGGESTION：第 3 轮的用户批准要按 ledger 2.2.0 留痕

- 证据：
  - 设计的停止条件（`:25`）仍写“不自动进第 3 轮”。用户选择再评一轮只写在状态行（`:4`）与 `:24`，“结论与人工计划 Gate”一节没有变化。
  - ledger 目前没有 `continuation_approvals` 字段。按严谨规划核心合同，第 k 轮（k≥3）要在 `continuation_approvals` 里有 `round = 3` 的批准证据，否则报 `REVIEW_CONTINUATION_APPROVAL_MISSING`。
- 建议：写入第 3 轮 receipt 时，同时加 `continuation_approvals: [{round: 3, evidence: <用户原话或可核对引用>}]`。在 Gate 一节加一句“第 3 轮由用户 2026-12-12 批准”。两处都是治理留痕，不改设计内容。

## 结论

- 第 2 轮的 HG2-1～HG2-6：5 条已解决，HG2-4 部分解决（转为 HG3-2）。
- 本轮新发现：CORE_BLOCKING 0 条；CORE_CORRECTIVE 2 条（HG3-1、HG3-2），都是一两句话的修订，不改变用户结果；SUGGESTION 1 条（HG3-3）。

PASS

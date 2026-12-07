# 判断放行的记忆可见化设计 · 规范/治理评审（第 2 轮）

- 评审轴：Standards/Governance
- 轮次：2
- 候选：75e99520（`docs/design/2026-12-07-judged-memory-visibility-design.md`，Draft 0.2）
- 结论：**PASS**（无 CORE_BLOCKING；2 条 SUGGESTION）

## 第 1 轮发现核对

| 编号 | 状态 | 依据 |
|---|---|---|
| M-1 | 已解决 | 事实 2 改正为三条无事件失败路径；清槽改为判断入口 + 每次 Record，不依赖 `memory_denied`（关键流程 2） |
| M-2 | 已解决 | 状态归 `internal/personal/memory_judged.go`（`Runner` 持有、加锁），wiring 只在判断与 `memoryHost` 处调用（GR108）。`go list` 核实 personal 不导入 wiring/chat，无依赖环 |
| M-3 | 已解决 | 第 6 步与事实 6：不下推 `Limit`，过滤后取最新 N |
| M-4 | 已解决 | 每会话单槽、直接比参数 `fp`；pending 上限取消，表保留 256 上限 |
| M-5 | 部分解决 | D6 给出默认 7 天与 `--session` 含子会话的理由；`--limit` 仍无理由；状态行“原话‘1 2 可以’”仍与 issue 原文“可以 1 2”不符（见 M2-1） |
| M-6 | 已解决 | D5：`suga memory judged` 经 `app.Run` 真实分发测试（GR110） |
| M-7 | 已解决 | 落点改为 `rendererOptions`（`render.go`），`chat.go` 只加一个字段、不放逻辑 |
| M-8 | 已解决 | D5：纳入 `make smoke-go`、Linux 容器与 Windows 主机各一次、全量 `go test -race`、反向验证确认可编译 |

## 其他核对

- 修订记录 0.2 与改动一致；思考模式、scope freeze、暴露度 Full、review budget 未变。
- 修订未引入新的 BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY 阻断：确认门、判断逻辑、`memoryJudgeEnabled` 均不改；trace 新增 `title` 仍经 `redact.Secrets` + 120 字符截断；不改 `pkg/agentcore`。
- 依赖方向：`wiring→personal`、`chat→personal` 已有；personal 已导入 `pkg/agentcore/memory` 与 `redact`，指纹函数可用。

## 发现

### M2-1 SUGGESTION · 记录准确性（AUTHORITY 引用）
- 证据：设计第 4 行“原话‘1 2 可以’”；`gofer issue show suga-i8fd` 原文为“可以 1 2；……”。语义相同，不构成越权，但引号内应为原文。另 D4 的 `--limit` 未说明体验所需理由（SR1405）。
- 修法：引号内改为原文；`--limit` 补一句理由或删去（保留固定默认 50 亦可写明“防止刷屏”）。
- user_visible_effect：false

### M2-2 SUGGESTION · 文档一致性
- 证据：“范围与非目标”仍写 `internal/wiring`（判断包装、`memoryHost`）承载、`internal/personal` 仅“记忆事件属性”，与 0.2 把槽与表移到 `internal/personal` 不符；D2 仍写“关联用 Record 时的指纹”（现为参数 `fp`，可保留但宜一致）。
- 修法：范围一句改为 personal 承载判断写入状态，wiring 只连线。
- user_visible_effect：false

## 结论

M-1..M-8 中七条已解决、M-5 部分解决（剩余为 SUGGESTION）；无 CORE_BLOCKING。本轴第 2 轮 PASS。

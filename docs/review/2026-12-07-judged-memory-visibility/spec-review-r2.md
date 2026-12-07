# 判断放行的记忆可见化设计 · 规格/可执行性评审（第 2 轮）

- 评审轴：Spec/Executability
- 轮次：2
- 候选：75e99520（`docs/design/2026-12-07-judged-memory-visibility-design.md`，Draft 0.2）
- 结论：**PASS**（无 CORE_BLOCKING；2 条 SUGGESTION）

## 第 1 轮发现核对

| 编号 | 状态 | 依据 |
|---|---|---|
| S-1 | 已解决 | 方案第 1–2 步：进入 `judgeMemoryConfirm` 清槽、allow 设槽、每次 Record 清槽；事实 2 写明三条无事件失败路径。核实：只有 add 进判断（`originjudge/memory.go:62`），`Confirm` 只在会话被污染时调用（`governed.go:134-143`），污染不可撤销（`personal/memory.go:79-97` 读 `tainted_at`），所以失败后的任何重试都会先经判断入口清槽；用户答 y 走同一入口的 ask 分支，Record 不命中。“总是允许”走 `MemoryWrite` 分支，同样先清槽、不设槽。在“答 y 的 Record 清槽 + 同会话串行”假设下未找到误标路径 |
| S-2 | 已解决 | 第 3–4 步：只对 add 打标；未命中的 add、replace、remove 删表项；Record 先于 observe（`governed.go:196-217`），同 slug 重 add 不误标 |
| S-3 | 已解决 | 第 2 步直接比参数 `fp`；判断侧按 `Governed` 同一算法对清洗后标题正文计算 |
| S-4 | 已解决 | 表值存标题，observe 从表取并脱敏截断 |
| S-5 | 已解决 | 状态加锁；D5 含并发 `-race` 单测 |
| S-6 | 已解决 | 第 6 步不下推 `Limit`，过滤后按时间倒序取 N；事实 6 写明原因 |
| S-7 | 已解决 | 代码组织列出 `render.go`/`rendererOptions`、`chat.go` Options、`runtime.go`、`cli/chat.go`、两份 `approval.ini` 的 `render.memory.add_judged`；估算改为 9–10 文件 |
| S-8 | 已解决 | 键与查询均为 {scope 种类, id} |
| S-9 | 已解决 | 子 agent 不在结束行标注；`--session` 含子会话（`WithAgents`） |
| S-10 | 已解决 | D5 写明两种冒烟写法择一、反向验证去掉 observe 附加属性并确认可编译、失败后重试的单测 |

## 依赖与连线核实

- `go list`：`internal/personal` 已导入 `pkg/agentcore/memory`、`pkg/agentcore/redact`，不导入 `internal/wiring`/`internal/chat`；`wiring→personal`、`chat→personal` 均已存在。状态放 `internal/personal` 不成环，`memory.Fingerprint` 可在 personal 或 wiring 任一侧调用。
- chat 取查询：`chat.Run(ctx, runtime.Runner, …)`（`internal/cli/chat.go`）已拿到 `*personal.Runner`，可行（见 S2-1）。

## 发现

### S2-1 SUGGESTION：查询函数可直接取自 Runner，省去 Options/runtime 连线
- 证据：方案第 5 步与代码组织要求 `runtime.go` 暴露函数、`cli/chat.go` 传入、`chat.go` Options 加字段；但状态已在 `Runner` 上，而 `chat.Run` 第二个参数就是 `runtime.Runner`，`chat.go:446` 组装 `rendererOptions` 时可直接填 `runner.JudgedMemory`。
- 修法：`rendererOptions` 字段由 `chat.go:446` 从 runner 填入；去掉 `runtime.go`、`cli/chat.go`、`Options` 三处改动（测试仍可对 `rendererOptions` 注入假函数）。
- user_visible_effect：false

### S2-2 SUGGESTION：写明 remove 的删表点与清槽位置
- 证据：remove 不调 Record，只调 `Tombstone`（`governed.go:198-205`）；第 3 步把 remove 列入“删除表项”，但代码组织只提 `Record`/`observe`。清槽“进入时”未说明在第 1 步提前返回之前还是之后（未绑定时无 runner，无槽可清，结果相同）。
- 修法：一句写明 remove 在 `memoryHost.Tombstone`（或 observe 的 remove 事件）删表项；清槽放在函数开头。计划阶段吸收即可。
- user_visible_effect：false

## 结论

第 1 轮 S-1..S-10 全部解决，修订未引入 CORE_BLOCKING。本轴第 2 轮 PASS。

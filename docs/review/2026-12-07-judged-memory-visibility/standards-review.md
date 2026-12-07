# 判断放行的记忆可见化设计 规范/治理评审

- 评审轴：Standards/Governance
- 轮次：1
- 候选：f1d0f263（`docs/design/2026-12-07-judged-memory-visibility-design.md`，Draft 0.1）
- 结论：PASS（无 CORE_BLOCKING；3 条 CORE_CORRECTIVE 建议在计划前修订，均不改变用户可见结果）
- 规范来源：idev-std semantic payload（SR1101–SR1410、GR101–GR110、SR2001–SR2004、design-contract、planning-core-rigorous）、仓库 `AGENTS.md`
- 结构校验：`idevstd script validate_document --kind design` → ok=true

## 核对结果

1. 设计合同必需内容：齐全。思考模式 RIGOROUS、核心目标、scope freeze、暴露度、review budget、停止条件（引用 planning-core-rigorous）见第 14–17 行；修订记录、背景与用户可见结果、名词、范围/非目标、事实与证据（带规则 ID）、方案、架构与代码组织、关键流程、安全/数据/回滚、决策、待确认（无）、结论与人工计划 Gate 均在。
2. 最小充分（SR1402/1403/1405/1410）：方向与用户已批准的两项一致，未改判断逻辑、未动 `pkg/agentcore`（D2）。机制略重于必要（见 M-4），CLI 选项面略超出 issue 原意（见 M-5），不构成阻断。
3. SR1409 暴露度 Full：有据且自洽。`git tag` 最新 `v0.63.0`，origin 为公开 GitHub 仓库；引用的先例 `2026-11-29-agent-model-param-design.md:81`/`:96`（D10）写明公开仓库、三平台 release、README 对外安装方式，无"没有外部用户"依据。Full → 两轴独立评审 + ledger 2.2.0，与第 17 行一致。
4. Go 规范：当前行数 `internal/wiring/memory_judge.go` 152、`memory_runtime.go` 294、`internal/chat/render.go` 873、`internal/cli/memory.go` 277；方案新增文件承载主要逻辑，GR104 无超限风险，但 `chat.Options` 所在 `chat.go` 已 962 行（见 M-7）。GR108 见 M-2。GR109：仅给 best-effort 的 trace 事件加属性、CLI 只读，无新的被吞写入错误。GR110/SR2003 见 M-6。SR2004：沿用 suga 现有 `internal/cli` + `internal/wiring` 布局，合规。
5. 分层：`go list` 显示 `internal/wiring` 导入 `internal/chat`，`internal/chat` 不导入 `internal/wiring`；方案经 chat 侧函数字段注入查询，方向正确。`pkg/agentcore` 不改，`layering_test.go` 不受影响。
6. 数据：trace `title` 经 `redact.Secrets` + 截断，与现有数据面一致（`internal/personal/observe.go:394`、`:454`、`runner_events.go:119` 均为 `truncateRunes(redact.Secrets(...))`）；工具参数摘要已含标题，不扩大数据面。验证要求部分体现（D5：ptye2e + `inspect trace --json` + 反向验证），其余见 M-8。

## 发现

### M-1 CORE_CORRECTIVE · BUG · user_visible_effect: false
- 证据：设计"关键流程"第 82 行称写入失败时 `Governed` 会发 `memory_denied`（`governed.go:336`）以清除待写入标记。实际 confirm 之后有三条失败路径不发任何事件：`IsTombstoned` 出错（`pkg/agentcore/memory/governed.go:167-169`）、预算检查非超额错误（`:179-181`）、后端 `Write` 出错（`:186-188`）。待写入标记残留后，同内容重试经用户答 y 写入时会被误标为"判断放行"并写入 `approved_by: judge`，违背设计自述的"保守，不误标"。
- 建议：改正事实描述；清除点改为 `judgeMemoryConfirm` 每次进入时先清该会话的待写入标记（污染会话的每次写入都经过它），再按需在 allow 时设置。

### M-2 CORE_CORRECTIVE · GR108 · user_visible_effect: false
- 证据：`internal/wiring/memory_judged.go`（新）承载标记、集合、上限淘汰与查询，属有状态业务逻辑；`memory_judge.go:3-6` 自述"This file only assembles: the rules … live in originjudge"。
- 建议：把关联状态放到领域包，例如 `internal/personal`（`Runner` 已持有会话级状态 `SessionTainted` 与 `RecordMemoryEvent`，chat 已导入 personal），wiring 只在判断 allow 与 `memoryHost.Record` 处各连一行；这样 `RecordMemoryEvent` 可自行补 `approved_by`/`title`，无需改它的参数结构，chat 也可直接经 runner 查询而不新增 Options 字段。也可放 `internal/originjudge`，但它不持会话状态，次选。

### M-3 CORE_CORRECTIVE · BUG · user_visible_effect: false
- 证据：D4 `--limit` 默认 50 + 第 58 行 `ListEvents(Kinds: memory_write, Since)` 后再过滤 `approved_by`；`ListEvents` 为最早优先（`internal/personal/store/events.go:39`），若把 Limit 交给存储，会取到最早 50 条 `memory_write` 再过滤，漏掉近期的判断写入。
- 建议：设计写明 Limit 不下推存储（或按 `ByID/AfterID` 分页），过滤后取最新 N 条再按时间输出。

### M-4 SUGGESTION · SR1403/SR1410
- 证据：第 54–60 行用（会话、scope、标题、指纹）键的待写入 map + 每会话 256 上限；第 80 行在 Record 时"对写入条目计算"指纹。但 `Governed` 已把净化后指纹作为参数传给 `Record(ctx, backend, s, e, fp)`（`governed.go:206`），且同一会话写入串行。
- 建议：每会话单槽待写入指纹，Record 直接比对 `fp` 参数，省去重算、后端改写分支与 pending 上限；已判断 id 集合保留上限即可。

### M-5 SUGGESTION · SR1405
- 证据：issue `suga-i8fd` 标题为"可查看本会话判断写入的记忆"；D4 扩到跨会话默认 7 天、`--since` 支持 `30d` 解析、`--limit`。另第 4 行引用原话"1 2 可以"，issue 评论原话为"可以 1 2"。
- 建议：保留 `--session`、`--json` 与固定默认时间窗即可，`--since`/`--limit` 若保留请写一句为何是体验所需；引用原话按原文。

### M-6 SUGGESTION · GR110/SR2003
- 证据：第 50 行引用 GR110，但 D5 只列 ptye2e；现有 `internal/cli/memory_test.go:127` 直接调 `runMemoryGoferTitlesCommand`，不经分发。
- 建议：决策或计划写明 `suga memory judged` 至少一条经真实命令分发的测试（含 `--session`/`--json` 解析与多余位置参数报错）。

### M-7 SUGGESTION · GR104/代码组织准确性
- 证据：第 75 行写"`render_memory.go`：`Options` 加查询函数字段"，实际 `chat.Options` 在 `internal/chat/chat.go:49`（962 行），渲染选项是 `render.go:44` 的 `rendererOptions`（873 行）。
- 建议：落点写准；字段放 `rendererOptions` 或按 M-2 免去字段，避免 `chat.go` 逼近 1000 行。

### M-8 SUGGESTION · AGENTS.md 验证
- 证据：`AGENTS.md` 验证节要求新 ptye2e 场景加入 `make smoke-go`、Windows 行为经 gofer exec job 在主机跑、`go test -race ./...`；D5 只写场景与一次反向验证，且反向验证需注明确认编译通过后再看失败。
- 建议：设计一句或交计划：场景纳入 `make smoke-go`、Windows ConPTY 经 gofer job 跑一次、全量 `-race`。

## 结语

无 CORE_BLOCKING，本轴第 1 轮 PASS。M-1–M-3 建议在写计划前修订进设计（不改用户可见结果，按 ledger 2.2.0 不需纠正确认轮）；M-4–M-8 可在计划中吸收。

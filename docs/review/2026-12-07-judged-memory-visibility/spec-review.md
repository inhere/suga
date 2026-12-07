# 判断放行的记忆可见化设计 · 规格/可执行性评审

- 评审轴：Spec/Executability
- 轮次：1
- 候选：f1d0f263（docs/design/2026-12-07-judged-memory-visibility-design.md）
- 结论：**FAIL**（1 条 CORE_BLOCKING）

## 已核实无误的事实

- 写入顺序（确认 → 脱敏 → 墓碑 → 预算 → 后端 → Record → memory_write）与行号 `governed.go:121-218` 一致；Confirm、Record、observe 同一 goroutine、同一 ctx，`personal.SessionIDFromContext(ctx)` 在三处可得同一会话。
- 后端都不实现 `ProvenanceStore`（只有 `personal/store` 与 `memoryHost`），`Governed.provenance` 恒回落到 `memoryHost`（`governed.go:323-328`、`runtime.go:588-589,872`），所以 `memoryHost.Record` 一定被调用。
- 指纹：`memory.Fingerprint`、`redact.Clean` 都是导出函数，wiring 可直接调用；`Fingerprint` 内部按 Fields 归一化（`types.go:391-398`），TrimSpace 差异不影响；Sanitize 在 wiring 就是 `redact.Clean`（`memory_runtime.go:159`）。summary/applies_when 不进指纹，不影响关联。
- “同一回合内记忆写入串行”成立：`executeToolCalls` 逐个执行（`runtime.go:525-543`）；并行预取只针对 `Prefetchable` 工具（file_read/file_list/file_symbols/grep，`tools/prefetch.go:41`），memory 不在其中。子 agent / fork 走 `RunChild` 新建独立会话（`subagent.go:122-147`），键按会话不会互相误清。
- 分层：wiring 依赖 chat（`wiring/chat_approver.go`），chat 不依赖 wiring；查询函数经 `chat.Options` 注入不违反分层，也不触及 `pkg/agentcore`。
- chat 渲染：`tool_result` 事件带 `SessionID`（`runner_events.go:37`），`ParseMemoryResult` 返回 Action/Scope/ID/Title（`native/memory.go:401-419`），`noteMemory` 能拿到会话与 id。
- `ListEvents` 支持 `Kinds`、`Since`，attrs 反序列化为 `map[string]any`（`store/events.go:40-100`）；`memory` 命令组是 capp 写法（`cli/memory.go:21-29`）。
- 冒烟：`startMemoryJudge(t, binary, choice, allow)` 已能分别起 allow / ask 两种假判断模型（`chat_memory_judge_test.go:31`，`systemone_fake_test.go:60-80`）。

## 发现

### S-1 CORE_BLOCKING / BUG：后端写入失败不发 memory_denied，待写入标记残留导致误标
- 证据：`governed.go:186-189` 后端 `Write` 报错直接 `return Entry{}, err`，不经 `deny`；同样不发事件的还有墓碑查询出错（`:168-169`）、预算读索引出错（`:181-182`）、ctx 在确认后取消。设计“关键流程”第二段声称“写入失败（后端报错、墓碑拒绝）……`memory_denied` 事件到达时清除”，对后端报错不成立。
- 后果：模型常在出错后原样重试同一条 add；若第二次判断返回 ask、用户答 y，Record 命中残留标记，trace 写 `approved_by: judge`，chat 显示“已记住（判断放行）”，`suga memory judged` 也会列出——恰好是本功能要给用户看的数据被写错。
- 修法：不依赖失败事件清理。改为“标记只对紧随其后的一次写入有效”：`judgeMemoryConfirm` 每次进入（任何分支、对该会话）先清掉该会话的待写入标记，allow 时再设；`memoryHost.Record` 无论命中与否都清掉该会话待写入标记。memory_denied 清理可保留为附加手段。并把“后端报错不发事件”写进已确认事实。
- user_visible_effect：true

### S-2 CORE_CORRECTIVE：observe 按 id 打标未限定 action，也未定义 id 集合的失效
- 证据：总体方案第 3 步“若 id 在集合中，事件带 approved_by”；`Event` 有 `Action`（`governed.go:42-53`）。同会话后续对该 id 的 replace/remove（用户答 y）也会被标成 judge；remove 后同标题再 add（同 slug id）且未经判断，chat 查询也会命中旧 id。
- 修法：只在 `ev.Action == add` 时打标；`memoryHost.Record` 处理 add 时，未命中待写入标记就从集合删除该 id（覆盖旧状态）；Tombstone 时也删除。
- user_visible_effect：true

### S-3 CORE_CORRECTIVE：Record 侧指纹应直接用参数 fp，不要“对写入条目计算”
- 证据：`governed.go:165,207` 传入的 `fp` 就是对已脱敏 op 计算的指纹；而 `Record` 收到的 `e` 是后端原样返回、尚未 `cleanEntry`（`:217`）的条目。按文档“Record 时对写入条目计算”去算 `Fingerprint(e.Title,e.Body)`，后端规范化或 Sanitize 差异会无谓地不命中。
- 修法：关键流程改为“judge 侧算 `Fingerprint(redact.Clean(op.Title), redact.Clean(op.Body))`，Record 侧直接比较参数 `fp`”，同时比 `s` 与会话。
- user_visible_effect：false

### S-4 CORE_CORRECTIVE：observe 拿不到标题，需在集合里存标题
- 证据：`memory.Event` 无 Title 字段（`governed.go:42-53`），设计 D2 又不改 `pkg/agentcore`。trace `title` 只能来自 Record 时的 `e.Title`。
- 修法：明确 `judgedIDs[session][scope+id] = title`（Record 时存 `redact.Secrets` 后截 120 字符的标题），observe 读取。
- user_visible_effect：false

### S-5 CORE_CORRECTIVE：并发访问需加锁
- 证据：同一个 `memoryHost` 被主会话与后台子 agent / worker（各自 goroutine，`subagent.go:250`）共享；`memoryHost` 现无锁（`memory_runtime.go:74-80`），chat 渲染查询又在渲染 goroutine。
- 修法：写明 `memory_judged.go` 的结构用 `sync.Mutex` 保护，测试跑 `-race`。
- user_visible_effect：false

### S-6 CORE_CORRECTIVE：`--limit` 不能直接下推到 ListEvents
- 证据：`ListEvents` 的 `LIMIT` 在 SQL 里先于属性过滤生效，且按 `started_at ASC` 取最旧（`events.go:71-77`）。按方案第 5 步把 limit 传进去，会取到最旧的 50 条 memory_write 再过滤，结果缺漏且不是“最近”。
- 修法：ListEvents 不带 Limit（或分页 `ByID/AfterID`），过滤 `approved_by==judge` 后取最新的 N 条，再按时间输出；写明排序（建议新→旧或旧→新择一）。
- user_visible_effect：true

### S-7 CORE_CORRECTIVE：代码组织与文件清单不全/有误
- 证据：`Options` 在 `internal/chat/chat.go:49`，渲染器用的是 `rendererOptions`（`render.go:44`，`chat.go:446` 组装），不在 `render_memory.go`；查询函数要从 wiring 传到 chat，需改 `internal/wiring/runtime.go`（Runtime 暴露 `JudgedMemory`）与 `internal/cli/chat.go:105`（填 `chat.Options`）。i18n 键实际是 `approval.ini` 的 `render.memory.add`（`zh/approval.ini:49`），新增键应写 `render.memory.add_judged`（en/zh 两份）。
- 修法：代码组织补上 runtime.go、cli/chat.go、两份 approval.ini，修正 Options 位置；文件数估计相应上调。
- user_visible_effect：false

### S-8 SUGGESTION：查询键带上 scope 种类
- 证据：`ParseMemoryResult` 的 Scope 只有 `project`/`user`（`native/memory.go:413`），user 与 project 可有同 slug id。
- 修法：`JudgedMemory(session, scopeKind, id)`，集合键同样含 scope。
- user_visible_effect：false

### S-9 SUGGESTION：子 agent 内的判断写入
- 证据：子 agent 的工具结果以 `agent_progress` 到达 chat（`render.go:418`），不走 `noteMemory`；其 trace 事件记在子会话 id 下。`suga memory judged --session <父会话>` 默认查不到。
- 修法：设计写明子 agent 写入不在结束行标注；`--session` 用 `EventFilter.WithAgents=true`（`types.go:260`）把子会话一并列出，输出带会话列即可区分。
- user_visible_effect：true

### S-10 SUGGESTION：D5 冒烟写法具体化
- 证据：`fakeSystemOne` 一个实例只回固定 Choice（`systemone_fake_test.go:70-73`），同一 chat 里“allow 一次、ask 一次”需要扩展假端点按调用序回答，或沿用现有做法起两个 chat 分别断言。
- 修法：D5 写明采用哪种；反向验证写明去掉哪一处（建议去掉 `markJudged` 调用，断言两条文案相同即失败）。另需在 S-1 修法下加一个单测：后端写失败后同内容经用户 y 写入，不得带 `approved_by`。
- user_visible_effect：false

## 结论

S-1 使文档描述的清理机制建立在错误事实上，按文档实现会把用户确认的写入误标为判断放行，FAIL。修 S-1 并处理 S-2–S-7 后可复评。

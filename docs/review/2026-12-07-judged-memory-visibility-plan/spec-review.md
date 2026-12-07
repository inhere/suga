# 判断放行的记忆可见化实施计划 · 规格/可执行性评审（第 1 轮）

- 评审轴：Spec/Executability
- 轮次：1
- 候选：731f7250（`docs/plans/2026-12-07-judged-memory-visibility-plan.md`，Draft 0.1）
- 结论：**PASS**（无 CORE_BLOCKING；5 条 CORE_CORRECTIVE，4 条 SUGGESTION）

## 核实结果

- 覆盖：设计方案 1–6 与 D1–D6 均有任务承接；S2-1（查询取自 runner）、S2-2（删表在 observe 侧、清槽在开头）已吸收；没有超出设计的任务。
- 引用核实：`RecordMemoryEvent`（`personal/memory.go:100`）、`judgeMemoryConfirm`（`memory_judge.go:80`）、`memoryHost.Record/observe`（`memory_runtime.go:98-111`）、`chat.Run`（`chat.go:225`）与 `newRenderer(rendererOptions{…})`（`chat.go:446`）、`rendererOptions`（`render.go:44`）、`noteMemory`（`render_memory.go:18`，`ParseMemoryResult` 给出 scope 种类与 id）、`approval.ini:49`、`personal.Event.SessionID`（`runner.go:284`）、`EventFilter.WithAgents`（`store/events.go:46-48`）均存在且与计划描述一致。
- remove：`Governed.Write` 对 remove 调 `Tombstone` 不调 `Record`，但第 7 步仍发 `memory_write`（`governed.go:200-216`），`Action=remove`、`ID=e.ID`；files 与 gofermem 后端 remove 都返回旧条目（含 id）。删表放在 `RecordMemoryEvent` 能覆盖 remove 与未命中 add。
- 未命中 add 删除：Record 先于 observe、同一 goroutine，命中标记由 Match 写、observe 读，顺序成立。
- 子会话：`WithAgents` 按 `meta.parent_session` 查直接子会话，`runStats` 已有同用法。
- ptye2e：`fakeSystemOne` 每实例固定 choice，同一端点不能一次 allow 一次 ask；计划按设计 D5 的另一写法起两个 chat，可行。
- 反向验证：去掉附加属性一行可编译（计划要求 `go vet` 确认），allow 子测试的 trace 断言会失败。

## 发现

### P-1 CORE_CORRECTIVE · BUG（设槽位置）
- 证据：T2 写“仅在判断模型 allow 分支调用 `SetJudgedPending`”。`memory_judge.go:136-147` 中 allow 之后还有 `!d.probe.CanAsk()` 复查（`:142-145`）转入 ask；若在复查前设槽，用户随后答 y 的写入会命中槽，被误标“判断放行”。
- 修法：写明设槽紧挨 `record(memoryJudgeAllow…)` / `return nil`（`:146-147`），在复查之后；T2 加用例“allow 但复查不能询问 → 答 y → 不命中”。
- user_visible_effect：false

### P-2 CORE_CORRECTIVE · MISSING_FUNCTION（Record 不知道 action）
- 证据：`memoryHost.Record(ctx, backend, s, e, fp)` 没有 `op.Action`，add 与 replace 都调用它（`governed.go:207`）。T1 写 Match “仅 add 时由 Record 调用”，T2 又写“replace 也调用以清槽”，二者矛盾；照 T1 实施需要拿 action，会诱发改 `pkg/agentcore`（触发 fail-closed）。
- 修法：写明 Record 每次无条件调 `MatchJudgedWrite`；只标 add 的保证来自“槽只在 add 的 allow 设置、每次进入判断先清槽、非 add 被 `MemoryGate` 转 ask”（`originjudge/memory.go:62`）；`RecordMemoryEvent` 只在 `ev.Action == add` 时附加属性，其余动作删表项。T1 删除两处“仅 add / replace 也调用”的说法，加用例“allow add 后同 id replace，事件不带 approved_by”。
- user_visible_effect：false

### P-3 CORE_CORRECTIVE · BUG（冒烟第三个子测试会超时）
- 证据：`chat_memory_judge_test.go` 有三个子测试；第三个“the decision request is a choice question on the memory”（`:145-165`）同样 allow 0.95，在 `:151` 等待 `memorySaved` = `已记住：Smoke rule（project）`（`chat_memory_test.go:20`）。改后该行变为“已记住（判断放行）：…”，正则不再匹配，`make smoke-go` 失败；T5 只说“复用现有两个子测试”。
- 修法：T5 列出第三个子测试，新增常量（如 `memorySavedJudged`）并替换 `:85`、`:151` 两处等待串。
- user_visible_effect：false

### P-4 CORE_CORRECTIVE · BUG 风险（指纹来源不可执行）
- 证据：T2 写“Sanitize 取自同一 policy”，但 `memoryJudgeDeps`/`wrapMemoryJudge` 拿不到 `memory.Policy`（只有 `memoryWritePolicy`）；`Governed` 的清洗函数是 `memory_runtime.go:160` 硬编码的 `redact.Clean`。两处各写一份时日后改一处即静默不命中。
- 修法：抽包级 `memorySanitize = redact.Clean` 供 `newMemoryRuntime` 与判断层共用；“指纹一致”用例经真实 `memory.NewGoverned` + 记录 `fp` 参数的假 ProvenanceStore 断言，而非重算一遍对比（`Fingerprint` 内 `normalize` 已按空白切分，`TrimSpace` 差异无影响，`types.go:391-397`）。
- user_visible_effect：false

### P-5 CORE_CORRECTIVE · 验证命令覆盖不到完成标准
- 证据：T3 完成标准“i18n 两份键齐全（现有键一致性测试通过）”，但验证命令 `-run 'Memory' ./internal/i18n/...` 不会运行 `TestCatalogParity`（`internal/i18n/i18n_test.go:134`）。
- 修法：改为 `-run 'Memory|Catalog'`。
- user_visible_effect：false

### P-6 SUGGESTION · `--since` 复用
- 证据：`internal/cli/stats.go:50` 已有 `parseSince`（`<n>h|<n>d`）且 `inspect stats` 同样用 `WithAgents`；T4 另写“Go duration 或 Nd”易出第二个解析器。
- 修法：复用 `parseSince`（需要 Go duration 时就地扩展该函数）；README 写明 `--session` 含直接子会话。
- user_visible_effect：false

### P-7 SUGGESTION · 引用行号
- 证据：`runCLI` 定义在 `internal/cli/stats_export_test.go:60`；`data_trash_test.go:58` 是调用处。
- 修法：更正引用。
- user_visible_effect：false

### P-8 SUGGESTION · 反向验证只覆盖 trace
- 证据：T5 反向验证只去掉事件属性；结束行的连线（`chat.go` 的 `JudgedMemory: runner.JudgedMemory`）未被反向验证。
- 修法：再做一次去掉该赋值，确认 allow 子测试的结束行等待失败；两次都核对输出不含 `[build failed]`。
- user_visible_effect：false

### P-9 SUGGESTION · T1 文件清单
- 证据：“`Runner` 持有一个实例”需改 `Runner` 定义所在的 `internal/personal/runner.go:434`（现 999 行），T1 文件清单未列（行数问题见规范轴 PM-1）。
- 修法：T1 文件清单写明实例落点。
- user_visible_effect：false

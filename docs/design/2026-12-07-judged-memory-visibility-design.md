<!-- template_id: design; template_version: 1.2.0 -->
# 判断放行的记忆可见化设计

> 状态：Draft 0.2 / 已批准（用户 2026-12-07 原话“批准 i8fd 设计 0.2 与 3eae 设计 0.3；suga-fuqg 按你建议先用 md”）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿：判断放行的记忆在回合结束行单独标注；trace 记写入来源；新增 `suga memory judged` 列出判断写入的记忆 |
| 0.2 | 2026-12-07 | Claude | 第 1 轮两轴评审修订：待写入标记改为每会话一个槽，进入判断与每次 Record 都清空，不靠 `memory_denied`（S-1、M-1、M-4）；只标 add，同 id 后续写入使标记失效（S-2）；Record 直接比参数指纹（S-3）；标题存在标记中（S-4）；状态归 `internal/personal` 并加锁（M-2、S-5）；`judged` 先过滤再取最新 N 条（S-6、M-3）；代码落点更正（S-7、M-7）；键含 scope（S-8）；子 agent 写入不标注、`--session` 含子会话（S-9）；验证细化（S-10、M-6、M-8） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。核心目标：用户体验 `memory.write_tainted: judge` 时，能分辨哪些记忆是判断模型直接写入的，并能事后列出它们。
- scope freeze：只做显示区分、trace 标注、一个只读列表命令；不改判断逻辑、阈值、问法，不加撤销命令（删除用现有 memory 工具）。
- 暴露度：Full（SR1409）。suga 有公开 release（tag `v0.63.0`），按 `2026-11-29-agent-model-param-design.md` D10 先例不入本机工具档；本改动不改变任何确认门或安全边界。
- review budget：两轴独立评审，ledger schema 2.2.0，第 1 轮全 PASS 即止；停止条件同 `planning-core-rigorous.md`。

## 背景与目标

suag-5qb4 合入后（main `6f8151e2`），判断放行的记忆和用户答 y 写入的记忆在 chat 里显示一样（“已记住：标题（范围）”），trace 的 `memory_write` 事件也不区分。用户决定先体验再发版，需要能看出判断放行了什么、放得对不对（回顾 `docs/review/2026-12-05-judge-fewer-approvals/retrospective.md`“体验时关注”）。

用户可见结果：
- chat 回合结束行：判断放行的新增显示为“已记住（判断放行）：标题（范围）”，其他写入照旧。
- `suga memory judged`：列出判断写入的记忆（时间、会话、范围、id、标题），默认最近 7 天，`--session <id>` 只看一个会话，`--json` 每行一个对象。

## 名词

- 判断放行：`judgeMemoryConfirm`（`internal/wiring/memory_judge.go:80`）经判断模型返回 allow，没有询问用户就写入。
- 写入来源（`approved_by`）：`memory_write` 事件的新属性，本期只写 `judge` 一个值；其他写入不带该属性。

## 范围与非目标

范围：`internal/wiring`（判断包装、`memoryHost`）、`internal/personal`（记忆事件属性）、`internal/chat`（结束行）、`internal/cli`（新命令）、i18n 文案、README 与 CHANGELOG。

非目标：
- 按“总是允许”或用户答 y 区分写入来源（不在体验目标内）。
- ACP、SDK、run 的显示（这些入口不走判断，见 `memoryJudgeEnabled`）。
- 撤销命令、批量删除。
- 改 `memory_judge` 事件（它记判断过程，保持原样）。

## 已确认事实与规范

1. `judgeMemoryConfirm` 放行时只 `return nil`，没有把结果传给写入路径（`memory_judge.go` 中 `MemoryWrite` 分支与判断 allow 分支）；确认函数签名 `func(ctx, memory.Scope, memory.Op) error`（`memory_runtime.go:23`）。
2. 写入顺序在 `Governed` 内：确认 → 写后端 → `prov.Record(ctx, backend, s, e, fp)`（参数 `fp` 是清洗后内容的指纹，`e` 带 id 与标题）→ `observe(memory_write 事件)`（`pkg/agentcore/memory/governed.go:196-217`），同一 goroutine、同一 ctx。确认之后有三条失败路径不发任何事件（墓碑查询出错 `:167-169`、预算读索引出错 `:179-181`、后端写入出错 `:186-188`），失败时也不调用 Record。同一回合的工具逐个执行（并行预取只针对只读文件工具），所以同一会话的记忆写入是串行的。
3. `memoryHost` 同时实现 `ProvenanceStore.Record` 与 `observe`（`memory_runtime.go:74-126`），各后端都不实现 `ProvenanceStore`，所以写入成功必经 `memoryHost.Record`；它被主会话、后台子 agent 与渲染共享。`internal/wiring` 依赖 `internal/chat`，反向不依赖；`pkg/agentcore` 不改（`pkg/agentcore/layering_test.go`）。
4. `memory_write` 事件属性由 `Runner.RecordMemoryEvent` 生成（`internal/personal/memory.go:100-114`），现有 `scope/backend/action/tainted/id/kind/source`，不含标题。
5. chat 结束行由 `noteMemory` 解析主会话记忆工具结果首行得到 action、scope、id、title（`internal/chat/render_memory.go:18-29`，`native.ParseMemoryResult`），`tool_result` 事件带 `SessionID`；子 agent 的写入不经这条路径。文案在 `internal/i18n/catalog/{zh,en}/approval.ini:49` 的 `render.memory.add`。chat 的 `Options` 在 `chat.go:49`（962 行），渲染器用 `rendererOptions`（`render.go:44`）。
6. 事件查询 `store.ListEvents(EventFilter{SessionID, WithAgents, Kinds, Since, Limit})`（`internal/personal/store/events.go:40`，`types.go:258`）；`Limit` 在 SQL 里先于属性过滤生效，且从旧到新（`events.go:71-77`），不能直接下推。
7. 规则：GR108 装配只装配、GR109 不吞写入错误、GR110 CLI 经真实分发测试、SR2003 gcli/capp 参数写法；chat 交互改动走 `test/ptye2e`（memory `suag-pty-smoke-for-interactive`）。

## 总体方案

状态放在 `internal/personal`：`Runner` 持有一个 `judgedMemory`（加锁），wiring 只连线（GR108）。

1. 进入 `judgeMemoryConfirm` 时先清空本会话的待写入槽；判断 allow 时写入槽：{scope, 标题, 指纹}（指纹按 `Governed` 的同一算法对清洗后的标题、正文计算）。
2. `memoryHost.Record`（仅 add）：若槽内 scope 与参数指纹 `fp` 都相同，把 {scope 种类, id} → 标题记入“已判断放行”表；不论是否命中，都清空槽。所以槽只对紧随其后的一次成功写入有效，失败路径（不调 Record）留下的槽会在下一次进入判断时清掉；用户答 y 的写入不经判断，但它的 Record 也会清槽（见流程 2）。
3. 对同一 {scope 种类, id} 的任何非判断写入（未命中的 add、replace、remove）从表中删除该项，避免同 id 后续写入被误标。表每会话上限 256 项，超出丢最旧。
4. `memoryHost.observe` 记录 add 的 `memory_write` 时，若命中表，事件加 `approved_by: judge` 与表中标题（`redact.Secrets` 脱敏、截到 120 字符）；`RecordMemoryEvent` 增加可选附加属性。
5. chat：`rendererOptions` 加查询函数 `JudgedMemory(sessionID, scope, id) bool`（nil 时行为不变），由 `internal/cli/chat.go` 经 wiring 的运行时取得并传入；`noteMemory` 对 add 命中时用新文案 `render.memory.add_judged`（en、zh 两份）。
6. `suga memory judged`：`ListEvents(Kinds: memory_write, Since, SessionID+WithAgents)` 不下推 `Limit`，在内存里过滤 `approved_by == judge` 后按时间倒序取最新 N 条。

进程退出后槽与表都丢失，事后查询以 trace 为准。子 agent（含后台、fork）的写入在 trace 中同样带 `approved_by`，但不在主会话结束行标注（结束行只解析主会话的工具结果）。

## 架构

```text
judgeMemoryConfirm --进入--> clearPending(session)
                   --allow--> setPending(session, scope, title, fp)
Governed.Add -> memoryHost.Record(s, e, fp) --槽命中--> judged[session][{scope,id}]=title; 清槽
            -> memoryHost.observe(ev add) --命中--> RecordMemoryEvent(+approved_by, title)
其他写入同 id --> 删除 judged 项
chat noteMemory(add) --JudgedMemory(session,scope,id)--> "已记住（判断放行）"
suga memory judged --ListEvents(memory_write)--> 过滤 approved_by=judge，取最新 N
```

代码组织（参照 suga 现有布局，SR2004）：
- `internal/personal/memory_judged.go`（新）：槽与表（加锁）、`JudgedMemory` 查询；`internal/personal/memory.go` 的 `RecordMemoryEvent` 加可选附加属性。
- `internal/wiring/memory_judge.go`：进入判断清槽、allow 设槽；`memory_runtime.go` 的 `memoryHost.Record`/`observe` 调用 `Runner` 的方法；`runtime.go` 暴露查询函数。
- `internal/chat/render.go`（`rendererOptions`）与 `render_memory.go`；`chat.go` 的 `Options` 只加一个字段（文件 962 行，不再放逻辑）。
- `internal/cli/chat.go`（传入查询函数）；`internal/cli/memory_judged.go`（新命令，在 `newMemoryCommand` 注册）。
- `internal/i18n/catalog/{en,zh}/approval.ini`：`render.memory.add_judged`。

## 关键流程

1. 判断放行并写入成功：清槽 → allow 设槽 → Record 命中，记表、清槽 → observe 写带 `approved_by` 的事件 → 结束行显示“已记住（判断放行）”。
2. 判断放行但写入失败（三条无事件路径或 `memory_denied`）：槽留着；模型重试时再次进入判断先清槽。若这次判断结果是询问、用户答 y，Record 不命中（槽已空），显示普通“已记住”。
3. 指纹不一致（后端改写了内容）：不命中，显示普通“已记住”（保守，不误标）。
4. 同 id 后续 replace/remove，或删除后同 slug 再 add 未经判断：表项被删，不误标。

## 安全、数据、运维与回滚

- 不改确认门：判断路径、阈值、`memoryJudgeEnabled` 不变。
- trace 新增 `title` 属性：经 `redact.Secrets` 脱敏，长度截到 120 字符；标题本就出现在工具调用参数与屏幕上，不扩大数据面。
- 无迁移：旧事件没有 `approved_by`，`judged` 列不到它们（README 写明从本版本起记录）。
- 回滚：revert 本批提交即可；新属性被旧版本忽略。

## 决策

- D1 显示区分只针对判断放行的 add（replace/remove 不经判断）。
- D2 关联用 Record 时的指纹 + 会话，不改 `pkg/agentcore` 的确认函数签名或 `memory.Op`。
- D3 列表命令只读 trace，不查记忆后端（标题取事件属性，后端条目可能已删改）。
- D4 默认最近 7 天，`--since` 接受 Go duration 或天数（如 `30d`），`--session`、`--json`、`--limit`（默认 50）。
- D5 验证：单测覆盖槽与表（命中、失败后重试误标、同 id 后续写入、上限、并发 -race）；`suga memory judged` 有经 `app.Run` 真实分发的测试（GR110）；`test/ptye2e` 新场景起两个 chat（或扩展假判断端点按调用次序回答），一个 allow、一个询问后答 y，断言结束行文案不同并用 `suga inspect trace --json` 断言 `approved_by`；反向验证去掉 observe 中的附加属性（确认破坏后仍能编译）；纳入 `make smoke-go`，Linux 容器与 Windows 主机各跑一次，全量 `go test -race`。
- D6 默认列最近 7 天、`--session` 含子会话：用户同意的方案（issue 评论 2026-12-07）即跨会话列出，体验期需要回看多天。

## 待确认事项

无。

## 结论与人工计划 Gate

按 D1–D6 实施，预计 9–10 个文件、约 300 行（含测试）。设计评审通过后写计划；需用户批准计划后实施。本设计不授权实施。

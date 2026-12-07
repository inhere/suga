<!-- template_id: design; template_version: 1.2.0 -->
# 判断放行的记忆可见化设计

> 状态：Draft 0.1 / 待人工计划批准（方案方向用户 2026-12-07 已同意，原话“1 2 可以”，见 issue `suga-i8fd`）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿：判断放行的记忆在回合结束行单独标注；trace 记写入来源；新增 `suga memory judged` 列出判断写入的记忆 |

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
2. 写入顺序在 `Governed` 内：确认 → 写后端 → `prov.Record(ctx, backend, s, e, fp)`（拿到 id 与标题）→ `observe(memory_write 事件)`（`pkg/agentcore/memory/governed.go:196-217`），同一 goroutine、同一 ctx。
3. `memoryHost` 同时实现 `ProvenanceStore.Record` 与 `observe`（`memory_runtime.go:74-126`），都在 `internal/wiring`，改它不触及 `pkg/agentcore`（分层守卫 `pkg/agentcore/layering_test.go`）。
4. `memory_write` 事件属性由 `Runner.RecordMemoryEvent` 生成（`internal/personal/memory.go:100-114`），现有 `scope/backend/action/tainted/id/kind/source`，不含标题。
5. chat 结束行由 `noteMemory` 解析记忆工具结果首行得到 action、scope、id、title（`internal/chat/render_memory.go:18-29`，`native.ParseMemoryResult`），文案键 `approval.render.memory.add`（`internal/i18n/catalog/{zh,en}/approval.ini:49`）。
6. 事件查询 `store.ListEvents(EventFilter{SessionID, Kinds, Since, Limit})`（`internal/personal/store/events.go:40`，`types.go:258`）。
7. 规则：GR108 装配只装配、GR109 不吞写入错误、GR110 CLI 经真实分发测试、SR2003 gcli/capp 参数写法；chat 交互改动走 `test/ptye2e`（memory `suag-pty-smoke-for-interactive`）。

## 总体方案

1. 判断 allow 时，在 `memoryHost` 记一个“待写入”标记，键为（会话、scope、标题、正文指纹）。
2. `memoryHost.Record` 写来源时，若命中待写入标记，把它转成“已判断放行的 id”（会话内集合），删除待写入标记。
3. `memoryHost.observe` 记录 `memory_write` 时，若 id 在集合中，事件带 `approved_by: judge` 与脱敏后的 `title`。
4. chat 渲染 `noteMemory` 在 add 时向一个查询函数 `JudgedMemory(sessionID, id) bool` 询问，为真则用新文案键 `approval.render.memory.add_judged`。
5. `suga memory judged` 用 `ListEvents(Kinds: memory_write, Since)` 取事件，过滤 `approved_by == judge`，打印表格或 JSON。

待写入标记和 id 集合只在进程内存里、按会话保存，单会话上限 256 条（超出丢最旧）；进程退出即丢，事后查询以 trace 为准。

## 架构

```text
judgeMemoryConfirm --allow--> memoryHost.markJudged(session, scope, title, fp)
Governed.Add -> memoryHost.Record(e) --命中--> judgedIDs[session][e.ID]
            -> memoryHost.observe(ev) --ev.ID ∈ judgedIDs--> RecordMemoryEvent(+approved_by, title)
chat Renderer.noteMemory --JudgedMemory(session,id)--> "已记住（判断放行）"
suga memory judged --ListEvents(memory_write)--> 过滤 approved_by=judge
```

代码组织（参照 suga 现有布局，SR2004）：
- `internal/wiring/memory_judged.go`（新）：标记与集合、`JudgedMemory` 查询；`memory_judge.go` 只加一处 `markJudged` 调用。
- `internal/personal/memory.go`：`RecordMemoryEvent` 接受可选附加属性（新增参数结构，不改 `memory.Event`）。
- `internal/chat/render_memory.go`：`Options` 加查询函数字段，nil 时行为不变。
- `internal/cli/memory_judged.go`（新）：命令；在 `newMemoryCommand` 注册。

## 关键流程

指纹与 `Governed` 一致（`memory.Fingerprint(Sanitize(title), Sanitize(body))`），判断时对 op 的标题正文计算，Record 时对写入条目计算，二者一致才命中；后端改写了标题或正文时不命中，显示退回普通“已记住”（保守，不误标）。

判断 allow 后写入失败（后端报错、墓碑拒绝）时不会调用 Record，待写入标记若留着，下一次同内容写入经用户答 y 也会被误标。因此 `Governed` 在失败时发出的 `memory_denied` 事件（`governed.go:336`）经 `observe` 到达时，清除该会话的全部待写入标记；同一回合内记忆写入是串行的，不会误清别的待写入。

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
- D5 冒烟：`test/ptye2e` 新场景用假判断模型 allow 一次、要求询问一次，断言两行文案不同，并用 `suga inspect trace --json` 断言 `approved_by`；做一次反向验证。

## 待确认事项

无。

## 结论与人工计划 Gate

按 D1–D5 实施，预计 6–7 个文件、约 250 行（含测试）。设计评审通过后写计划；需用户批准计划后实施。本设计不授权实施。

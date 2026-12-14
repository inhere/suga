# 宿主核心二期实施计划 spec 轴评审（第 3 轮闭合确认）

- 对象：`docs/plans/2026-12-14-session-host-core-phase2-plan.md`，Draft 0.3（提交 c6929ed5）。
- 依据：[第 2 轮报告](plan-spec-review-r2.md)。核对的是 `git diff bd063a9e c6929ed5` 对计划的改动。
- 范围：只看 P2S-21 到 P2S-24，以及这四处改动有没有引入新的 CORE_BLOCKING。只读。

## 结论

**PASS**：P2S-21 到 P2S-24 都已闭合，没有新的 CORE_BLOCKING。另有 1 条 SUGGESTION（P2S-25）。

## 闭合情况

### P2S-21 CLOSED（CORE_BLOCKING）

依据：

- 接口 `Session.Dir` 的注释改为“等于 `spec.Dir`，为空时保持空”（plan:191）。
- 会话目录一节写明：`Dir` 非空时 wiring 才设 `Workspace`/`RuleCWD`/`WithDir`；为空时三者都不设，行为与现状逐字相同（plan:207）。
- 为空时调用方原样传给 `host.OpenOptions.Dir` 的是空字符串。按接口里 `OpenOptions.Dir` 的定义，这时仍取 `os.Getwd()`，与现状（`host/session.go:105`、`host/register.go:206`）一致。
- 测试覆盖了 wiring 与宿主两侧：
  - T03 验证（plan:248）加了一条：`Dir` 为空且配置了与进程目录不同的 `workspace` 时，`Session.Dir` 为空，`RuleCWD` 与 hook 进程目录与现状相同；
  - T08 验证（plan:303）的“`Dir` 为空=现状”改在配置了与 C 不同的 `workspace` 时断言，覆盖登记 Cwd 与事件 cwd。

### P2S-22 CLOSED

- T04 动作 6（plan:261）改为同文件其他子用例的写法：把返回“取消”的 asker 交给 `newApprovalChatRunner`，传 `Options{}`。
- 这样宿主不绑定（`Options.Asker` 为 nil），断言不变，也不需要往 `chat.Options` 加放宽绑定条件的注入点。

### P2S-23 CLOSED

- 接口注释（plan:140-141）写明：前端丢弃 `Start()` 的返回值；宿主的 `startContext` 只在首回合用一次，用完清零。
- T06 验证（plan:283）加了“SessionStart 上下文只进首回合、第二回合不再出现”。
- T04–T06 期间 chat 仍走旧循环，照旧使用返回值。宿主在 `Run` 之外不读 `startContext`，中间态不会重复。

### P2S-24 CLOSED

- `ExitHooks` 的注释（plan:175）写明：退出时宿主先打断 `Run` 持有的 Stop 等待，回复计入 lost reply，替代 `ExitLostReply`。
- T06 验证加了对应的宿主测试。
- 中间态没有冲突：Stop 等待同一时刻只由一方持有，旧循环下是 chat，由旧的 `ExitLostReply` 处理；`Run` 下是宿主。

## 新发现

### P2S-25 SUGGESTION：T07 动作没有明写删掉 `pendingContext = sess.Start()`，也没有首回合只出现一次的端到端断言

- 证据：
  - 接口约定“前端丢弃返回值”，但 T07 动作 3 的删除清单（plan:291）没有列出 `chat.go:489` 的 `state.pendingContext = sess.Start()`；
  - T07 的验证只依赖基线 6，而基线 6 断言的是上下文“进入”首回合，不是“只出现一次”。
- 影响：宿主测试守住了宿主一侧。chat 一侧漏删时，首回合会出现两份上下文，现有基线测不出来。
- 建议：
  - T07 动作 3 补上“`chat.go:489` 改为只调用 `sess.Start()`、丢弃返回值”；
  - 基线 6 或 T07 的 ptye2e 断言 trace 里 SessionStart 上下文在首回合只出现一次。不改基线断言的话，可以在 T07 新增一条。

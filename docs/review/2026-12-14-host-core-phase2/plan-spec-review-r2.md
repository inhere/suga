# 宿主核心二期实施计划 spec 轴评审（第 2 轮闭合确认）

- 对象：`docs/plans/2026-12-14-session-host-core-phase2-plan.md`，Draft 0.2（提交 bd063a9e）。
- 依据：设计 Approved 0.3（e7f4cefb）；第 1 轮报告 [plan-spec-review.md](plan-spec-review.md)。
- 轴：Spec / Executability。只读。
- 范围：
  - P2S-1 是否闭合；
  - 0.2 的改动有没有引入新的 CORE_BLOCKING，重点是四处：`Start` 调用约定、`ExitHooks` 新形状与计数中间态、`wiring.Session.Dir`、`Options.ChatMode`；
  - CORE_CORRECTIVE 只看是否处理过。

## 结论

**BLOCKED**：P2S-1 已闭合，但 0.2 新写的 `wiring.Session.Dir` 约定引入了一项 CORE_BLOCKING（P2S-21）。改一行注释即可闭合。

## P2S-1：CLOSED

依据：

- T04 的文件清单加入了 `internal/chat/frontend.go` 与 `chat_approval_test.go`（plan:206）。
- T04 动作 4 补上了 P2S-1 缺的接线：
  - `termFrontend` 在 `bind` 时持有 `chatAsker`，`asker` 字段读写加 `mu`，`Frontend.Ask` 转给它；
  - 对应现状缺口 `frontend.go:26-27,146-152`；`bind` 的调用点在 `chat.go:435`，此时 `render` 与 `inputSource` 都已建好。
- T04 动作 5 处理了 `CanAsk` 与旧绑定：
  - `CanAsk` 闭包在 `inputSource` 未建好时返回 false，否则调用 `chatAsker.CanAsk`；
  - 删掉 `chat.go:436-440` 的 `Bind` 与 `:446-449` 的解绑。
- 反向验证加了“`termFrontend` 不持有 `chatAsker` 时，有终端审批的正向用例失败”；T01 动作 4 提供这条正向用例。
- 中间态约定写明“T04 起审批经 `Frontend.Ask`，终端行为不变”（plan:116）。
- `TestChatApprovalOutcomes` 的处理有可执行性问题，但不影响闭合，见 P2S-22。

## 第 1 轮其余发现的处理状态

| 编号 | 状态 | 位置 |
|---|---|---|
| P2S-2 | 已处理（但引出 P2S-23） | 接口：`Start` 约定；T06 测试含“未调用 `Start` 时 `Run` 先调用” |
| P2S-3 | 已处理（另有 P2S-24） | 接口：`ExitHooks` 新形状；T06 计数只由 `Run` 驱动；T07 改 `close.go` |
| P2S-4 | 已处理 | T03 动作 5：接缝改为 `openSession`，断言不变 |
| P2S-5 | 已处理 | T03 动作 4；`Session` 字段注释写明“仅 ChatMode”；run 在 hooks 配置非法时的单测 |
| P2S-6 | 已处理 | T03 正则改为 `TestChatPTYSmoke\|TestChatHostChar\|TestChatAgent`（这些名字确实存在）；T01 用例前缀改为 `TestChatHostChar2`；回放加 `-v` |
| P2S-7 | 已处理 | T03 动作 3：`applyAgent` 与 `setDispatch` 都改；T08 断言项目 agent |
| P2S-8 | 已处理 | T05 与 T06 拆分 State；T06 验证补齐 |
| P2S-9 | 已处理 | 分到任务：`SetBusy` 与 push 在 T07；`CanAsk` 动态在 T04；follow_up 在 T06；D10 在 T06；解绑在 T04 |
| P2S-10 | 已处理 | T02 跑全包；记录 `manifest_t10` 的结果 |
| P2S-11 | 已处理（另有 P2S-22） | T04 跑 `./internal/chat/` 全包；`hooks_multi_test.go:234` 已列入迁移 |
| P2S-12 | 已处理 | Windows 用 autocrlf clone |
| P2S-13 | 已处理 | T08：自建前端、全局 hook 用测试二进制辅助进程、固定 `Kind`、Windows 也跑 |
| P2S-14 | 已处理 | T04 动作 1：门取 `s.cwd` |
| P2S-15 | 已处理 | T04 动作 7 |
| P2S-16 | 已处理 | T04 文件清单与完成标准 |
| P2S-17 | 已处理 | 统一约定的行数规则；T06 |
| P2S-18 | 已处理 | T01 动作 3 |
| P2S-19 | 已处理（但引出 P2S-21） | `Session.Dir`、类型名 |
| P2S-20 | 已处理 | 波次末 Windows 包测试 |

## 新发现

### P2S-21 CORE_BLOCKING：`wiring.Session.Dir` 在 `spec.Dir` 为空时取解析后的工作区，并要求调用方传给 `host.OpenOptions.Dir`，chat 与 run 的会话目录会变

证据：

- 接口一节（plan:182）写的是：`Dir` 是会话目录的唯一来源，“spec.Dir 非空时为它，否则为 Options.Workspace 解析结果；调用方原样传给 host.OpenOptions.Dir”。plan:192 又写：wiring 内部由它设 `Workspace`/`RuleCWD` 与 hooks `WithDir`。
- “解析结果”来自 `appconfig.ResolveWorkspacePath()`（`internal/config/paths.go:51-62`）。配置项 `workspace` 非空时，它返回配置的目录，不是进程目录。
- 现状下这些都取进程目录：
  - `host/session.go:105`：会话 cwd（hook 事件 `CWD`、PreToolUse 门目录）取 `os.Getwd()`；
  - `host/register.go:206`：登记 `Cwd` 与短名目录取 `os.Getwd()`；
  - `wiring/runtime_options.go:264,322`：`RuleCWD` 取进程 cwd；
  - `hooks/hooks.go:438`：hook 子进程不设目录，继承进程目录。
- 设计要求 `Dir` 为空时全部保持现状（设计:245-246）。T02 写“调用方不给时行为与现状逐字相同”，T03 动作 7 写“chat 与 run 传入的 `Dir` 为空”。这两条与 plan:182 的约定矛盾。

影响：照接口实现，并按注释“原样传给”的话，用户配置了 `workspace` 时，chat 与 run 会出现这些变化：

- `suga ps` 的 Cwd 改变；
- hook 事件的 `cwd` 与 hook 进程目录改变；
- 项目规则查找用的 `RuleCWD` 从进程目录变成工作区；
- 短名的目录来源改变。

这些是终端与 hook 可见的行为变化，违反“终端 chat 行为不变”与 D7。基线与 T08 的“`Dir` 为空=现状”断言如果不配 `workspace`，测不出来。

建议：

- 把 `Session.Dir` 改为“等于 `spec.Dir`，为空时保持空”。只有它非空时，wiring 才设 `Workspace`/`RuleCWD`/`WithDir`，调用方才传 `host.OpenOptions.Dir`。
- T03 或 T08 的“`Dir` 为空=现状”断言要在配置了 `workspace` 且它与进程目录不同的情况下运行。

### P2S-22 CORE_CORRECTIVE：`TestChatApprovalOutcomes` 按 T04 动作 6 的写法改不了

证据：

- T04 动作 6（plan:213）要求该用例“改为经 `CanAsk=true` 的测试前端答‘取消’”。
- 但这个用例经 `chat.Run` 驱动，stdin 是 `strings.Reader`（`chat_approval_test.go:76-77`）。T04 后 `CanAsk` 是 chat 内部建的闭包，没有终端时恒为 false，测试没有注入点。
- 同文件其他子用例的做法是把 asker 直接交给 `newApprovalChatRunner(t, asker, …)`，并传 `Options{}`（`:91-93`）。这样宿主不绑定，用例仍能得到“取消”的结果。

影响：实施者可能为测试往 `chat.Options` 加一个导出的 `CanAsk` 覆盖，放宽绑定条件；或者改断言。

建议：动作 6 改为“该子用例像同文件其他子用例一样，把 asker 交给 `newApprovalChatRunner`，并传 `Options{}`，断言不变”。

### P2S-23 CORE_CORRECTIVE：`Start` 约定里“把返回的启动上下文交给自己”会让 SessionStart 上下文在首回合出现两次

证据：

- 接口（plan:136-137）有两句：前端在 `Run` 之前调用 `Start`，“把返回的启动上下文交给自己”；`Run` 首回合的 hook 上下文从 `startContext` 起算。
- 现状下 chat 把 `Start()` 的返回值放进 `pendingContext`（`chat.go:489`），而 `pendingContext` 会并入回合的系统上下文。
- `host/session.go:422,427` 的 `startContext` 一直保留，不会清零。

影响：

- T07 后如果 chat 仍把它放进 `SystemPrefix`，宿主又接 hook 上下文，首回合会出现两份。
- 如果宿主每个回合都读 `startContext` 而不清零，后续回合也会重复。
- 基线 6 只断言上下文进了首回合，测不出重复。

建议：

- 写明 chat 在 T07 后丢弃 `Start()` 的返回值，不进 `SystemPrefix`；宿主只在首回合用一次 `startContext`，用完清零。
- T06 宿主测试断言第二回合不含它；T07 断言首回合只出现一次。

### P2S-24 CORE_CORRECTIVE：新 `ExitHooks` 去掉了 `ExitLostReply`，没写由宿主在退出时打断仍在进行的 Stop 等待

证据：

- 现在的 `ExitLostReply` 会先打断 chat 持有的 Stop 等待，再返回回复（`chat/frontend.go:66-71`）。
- 新形状（plan:162-166）去掉了它，只写“lost reply 改由宿主计数”。

影响：T07 后如果宿主的 `Close` 不打断 `Run` 持有的等待，退出时 Stop hook 的回复不再告警，等待也可能泄漏。基线 10 和一期 `TestChatHostCharStopLostReply` 应该能拦住，但任务里没写。

建议：T07 动作 3 或接口注释写明：`closeNow` 在出告警前打断 `Run` 持有的 Stop 等待，回复进 lost reply；T06 加一条宿主测试。

## 统计

| 分级 | 编号 |
|---|---|
| CORE_BLOCKING（新） | P2S-21 |
| CORE_CORRECTIVE（新） | P2S-22、P2S-23、P2S-24 |
| 第 1 轮 | P2S-1 CLOSED；P2S-2 – P2S-20 均已处理 |

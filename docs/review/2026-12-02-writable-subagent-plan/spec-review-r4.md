# 可写子 agent（worker）实施计划 spec 评审（第 4 轮，窄范围）

- 对象：`docs/plans/2026-12-02-writable-subagent-plan.md` Draft 0.4（提交 `0fd2f57d`）
- 输入：第 3 轮报告 `spec-review-r3.md`；计划 0.3 → 0.4 的 diff
- 轴：spec（对抗性），第 4 轮，窄范围。只查四项：
  1. PS3-1：只读工具是否经过规则预判，规则对读取的 deny 在各入口（chat 前台/后台、ACP 前台/后台、sugasdk）是否生效；
  2. PS3-2（用户选 A）：ACP、sugasdk 下 worker 的非硬危险删除与外部来源命中是否同主链直接拒绝，不产生权限请求或审批请求；
  3. PS3-3：逐层问是否与主链的顺序、每层选项与效果一致；不变式“同一入口下，worker 不会得到主会话得不到的权限”是否在所有路径成立；
  4. PS3-4–PS3-8 的修复是否引入新的阻断。
- 方法：对照 HEAD 代码 `internal/wiring/runtime.go`、`chat_approver.go`、`danger_guard.go`、`origin_guard.go`、`approval_policy.go`、`subagent.go`，`pkg/agentcore/tools/approval.go`、`origin.go`，`internal/personal/runner_events.go`、`internal/diffview/diffview.go`、`internal/personal/store/sessions.go`、`internal/cli/run.go`。没有跑测试，没有改计划。
- 结论：**BLOCKED**（1 条 CORE_BLOCKING，修法是一句话，见 PS4-1）。
  - 新发现 5 条：1 条 CORE_BLOCKING（PS4-1），0 条 CORE_CORRECTIVE，4 条 NON_CORE（PS4-2–PS4-5）。
  - 第 3 轮 8 条：8 条 CLOSED。

## 主链参照（HEAD）

- 组装：`runtime.go:640`，`guardExternalOrigin(guardDangerous(opts.Approver, mode), chatApproverOf(opts.Approver), origin, mode, judge)`，即 originGuard → dangerGuard → 入口审批器（chat 为 `chatApprover`：先 `askOutsideDir` 再策略，`chat_approver.go:128-141`）。
- `tools.Approval.ExecuteTool` 对每个工具（含只读）都调 approver（`approval.go:156`），没有只读短路。
- originGuard：只读与 AgentState 直接交内层（`origin_guard.go:107-110`）；命中后**先跑裁决**（`:125-157`，allow 交内层，deny 拒绝），再判 `g.chat == nil` 拒绝（`:158-161`），再判已记住的片段（`:162-170`），最后问人并以 `originConfirmed` 交内层（`:171-176`）。
- dangerGuard：硬危险拒绝（`danger_guard.go:66-68`）；trust 交内层（`:69-74`）；非 chat 拒绝（`:75-78`）；chat 输入 yes 直接放行，不再进内层（`:79`、`:105-107`）。
- 只读子 agent 同样走策略：`newPolicyApprover(policy)`（`subagent.go:209`，`approval_policy.go:168-187`）。

## 第 3 轮发现的处理核对

| ID | 状态 | 证据 |
|---|---|---|
| PS3-1 | CLOSED | 计划第 693-694 行：第 2 步改为“白名单外拒绝”，第 3 步“所有工具，含只读”先判策略，RuleDeny 立即返回。chat 用 `classifyWorker`、ACP 用 `DecideWorker`（第 943 行起，每次读当前 mode/policy）；sugasdk 主链本来就没有规则层，worker 的只读调用在第 8 步交宿主 Approver（第 699、702 行），与 `approval.go:156` 一致。后台请求只由第 3 步之后的待问层产生（第 801 行），所以后台也成立。用例第 713 行、反向验证第 731 行 |
| PS3-2 | CLOSED（选 A） | 第 696 行：裁决不是 allow 时 ACP、sugasdk 拒绝，对应 `origin_guard.go:158`；第 697 行：非硬危险 ACP、sugasdk 拒绝，对应 `danger_guard.go:75`；trust 档两层都同主链（`origin_guard.go:100`、`danger_guard.go:69`）。V9 改写、V11 新增（第 254-255 行）；ACP `AskWorker` 只收 policy 层（第 702、947 行），T7a 请求来源排除这两类（第 801 行）。用例 `TestWorkerNonChatDeny` 断言 asker/Approver 未被调用、无审批请求（第 715 行），T9 前后台各一例（第 970 行），反向验证第 732 行。ACP 后台没有裁决时即拒，与主链 `judge == nil` 行为相同 |
| PS3-3 | CLOSED（另见 PS4-1） | 层序 origin → danger → outside → policy（第 696-699 行）与 `runtime.go:640` + `chat_approver.go:128-141` 一致；每层选项：origin 同 `confirm`（allow / 本会话允许片段，确认后跳过 policy，第 592 行，对应 `origin_guard.go:223-234`、`:176`）；danger 输入 yes、无 always、yes 后本调用放行（第 593、697 行，对应 `danger_guard.go:105-107`）；outside r/w 加进主会话、w 另进 `write_roots`（第 594 行，对应 `chat_approver.go:506-516`）；policy 走 `askAndApply` 回答分支，沿用 `allowAlways` 与 `PersistAsk`（第 595 行，对应 `chat_approver.go:231-268`）。每次回答后重判（第 700 行），后台 `task approve` 逐层问、policy 层 Forced（第 804-805 行）。唯一缺口是外部来源层对“已记住片段”跳过了裁决，见 PS4-1 |
| PS3-4 | CLOSED | 第 492 行：tool_call 时刻（写入前）算 `Change`，与主会话 `runner_events.go:50-63`（`BeforeTool`）同一时机；用例断言 Old/New（第 506 行），反向验证“改回 tool_result 时算”（第 513 行） |
| PS3-5 | CLOSED（另见 PS4-3） | 第 327-330、347 行：`notifyMu` → `b.mu`（取文字即放）→ Reporter；`notifyMu` 不在 Reporter 回调里取，不与 `t.mu` 成环。100 轮并发用例与去掉 `notifyMu` 的反向验证（第 403、415 行） |
| PS3-6 | CLOSED | 第 895 行：文件不存在一律放行；用例第 912 行。账本是协作约束，不是权限边界，放宽不构成越权；“检查、执行、记账都在 `l.mu` 内”保证两方并发创建时只有一方成功 |
| PS3-7 | CLOSED | `openCLI` 包级变量（第 633、724 行）：chat、run 都经 `run.go:197` 的同一调用，`--read-only` 也在此之前不需要终端（`run.go:170` 的 cwd 检查对非终端 stdin 只做拒绝分支，测试用新会话不触发），可实施。心跳间隔 `ChildRequest.Heartbeat`（第 479、482 行） |
| PS3-8 | CLOSED | `AllocWorkerLabel` 在写事务内分配（第 474-476 行）：store 已有 `beginWriteTx` 且句柄 `_txlock=immediate`（`sessions.go:218`、`store.go:114`），可实施；`taskTool`/`agentTool` 为 nil 时跳过（T5b 第 1 步、T7a 用例）；V9 类别名改为“裁决可用性” |

## 不变式核对：同一入口下，worker 不会得到主会话得不到的权限

| 路径 | 主链 | worker（0.4） | 结论 |
|---|---|---|---|
| 规则 deny（含只读） | 策略 Deny（`chat_approver.go:141-160`；ACP/run `approval_policy.go:168-187`） | 第 3 步预判 + 每次回答后重判 | 成立，且更严（主链在 outside 之前不判 deny） |
| 硬危险 | 一律拒绝 | 第 4 步拒绝 | 成立 |
| 非硬危险 chat | 输入 yes 放行，跳过内层 | 同；第 3 步多一次规则预判 | 成立，更严 |
| 非硬危险 ACP/sugasdk 非 trust | 拒绝 | 拒绝（V11） | 成立 |
| 外部来源 chat，未记住片段 | 裁决 allow → 内层；deny 拒绝；ask/错 → 问人 | 同 | 成立 |
| 外部来源 chat，**已记住片段** | **仍先跑裁决**，deny 拒绝（`origin_guard.go:125-153` 在 `:162` 之前） | 第 696 行“命中且不是已记住的片段”才进本层：已记住的片段不跑裁决 | **不成立**，PS4-1 |
| 外部来源 ACP/sugasdk | 裁决 allow 才继续，否则拒绝 | 同（V9、V11） | 成立 |
| 目录外 chat | 问 r/w，加目录后继续策略 | 同；w 另进 `write_roots` | 成立 |
| 目录外 ACP/sugasdk | 不问，工具拒绝 | 不问 | 成立 |
| 策略 Ask | chat 问人（auto 时放行）；ACP 发权限请求；sugasdk 交宿主 | 同；后台 Forced 时 auto/规则放行也问 | 成立，后台更严 |
| trust | origin 关、危险交内层、unprotected Ask 由 trust 放行 | 第 696、697 行同主链；第 3 步预判含审批档 | 成立 |

worker 比主链更严的情况（记录，不阻断）：
- 规则预判在 outside 问题之前：主链会先问目录、加目录后才被规则拒绝；worker 不问直接拒。
- 后台 `task approve` 的 policy 层 Forced，规则或 auto 放行的调用也问人。
- worker 的 `cwd` 可以比工作区窄，工作区内、`cwd` 外的写入不出 outside 问题而由工具拒绝。
- T7a 第 804 行只写“origin 已确认时跳过 policy 层”；若 worker 在危险层之后仍把 policy 层交过来，后台会比主链多问一层（主链 danger yes 即放行）。不影响安全。

## 新发现汇总

| ID | 级别 | 标题 | 涉及任务 |
|---|---|---|---|
| PS4-1 | CORE_BLOCKING | 外部来源层对已记住的片段跳过裁决，chat 下裁决 deny 被绕过 | T5b |
| PS4-2 | NON_CORE | origin 层“本会话允许片段”记在哪个会话 id 没写 | T5a |
| PS4-3 | NON_CORE | `Progress` 重设不在 `notifyMu` 内，可能短暂显示过期的待处理数 | T1 |
| PS4-4 | NON_CORE | `write_roots` 追加是读改写，`PatchSessionMeta` 只按键覆盖 | T5a |
| PS4-5 | NON_CORE | 第 801 行措辞自相矛盾 | T7a |

## 详细发现

### PS4-1（CORE_BLOCKING）已记住的片段跳过裁决

- 证据：
  - 主链：originGuard 命中后先跑裁决（`origin_guard.go:125-157`），裁决 deny 直接拒绝（`:150-152`）；之后才看 `hit.Remembered`（`:162-170`），注释明写“the verdict above still stands”。
  - 计划第 696 行：外部来源层只在“命中且不是已记住的片段”时进入，裁决写在本层内。已记住的片段因此不跑裁决，直接进第 6–8 步。
- 失败场景：chat 会话里人曾对某段网页文字选“本会话允许这段文字”。之后注入让主 agent 派 worker 用这段文字执行命令，裁决判为 deny。主 agent 自己发同一调用被拒绝；worker 跳过裁决，若策略预判为 Allow（`tools.approval: auto` 或 allow 规则），不问人直接执行。前台、后台都一样。ACP、sugasdk 不受影响（只有 chat 的 `confirm` 会 `ExternalOrigin.Allow`）。
- 分级理由：同一入口下 worker 得到主会话得不到的权限，触发条件窄，但属于本轮要求确认的不变式的反例。
- 修复（一句话）：第 696 行改为“命中即进本层：先跑裁决（allow 通过、deny 规则拒绝）；ask 或出错时，已记住的片段本层通过且不算人已确认（第 8 步照常），否则 chat 问 origin 层，ACP 与 sugasdk 拒绝”。`TestWorkerDenyWins` 或外部来源用例加一例：已记住片段 + 裁决 deny + auto → 拒绝；反向验证：恢复“已记住跳过本层”，用例失败。改完可只做定点核对，不必再开一轮。

### PS4-2（NON_CORE）记住片段的会话 id

主链按 `api.SessionIDFrom(ctx)` 记（`origin_guard.go:231`）。worker 前台的 ctx 是子会话，后台由主会话的 `task approve` 问。计划按会话链 `[ctx 会话, parent]` 查（第 696 行），但没写 `Allow` 记到子会话还是父会话。记到父会话会让主会话之后的调用也免问（人确实同意过这段文字，但作用面比主链大）；记到子会话则后台批准时要拿到子会话 id。建议在 T5a 写明记到 worker 子会话。

### PS4-3（NON_CORE）进度可能过期

第 349 行：`Request/Take/Withdraw/answer/Close` 之后重设 `Progress`；`Notify` 在 `notifyMu` 内先 `r.Notify` 再 `r.Progress("awaiting approval (N)")`，N 是在 `b.mu` 内取文字时算的。并发的 `Take` 清零进度若发生在两者之间，进度会停在旧的 N，直到下一次事件。只影响显示。建议所有 `Progress` 调用也在 `notifyMu` 内，或在调用时读原子 `pending`。

### PS4-4（NON_CORE）`write_roots` 追加

`PatchSessionMeta` 按键合并、整值覆盖（`sessions.go:197-199`），追加目录需要先读再写。chat 的问题在 `a.mu` 内串行，实际冲突很少；丢失一项的后果是该目录的撤销被判为不可信（更严，不越权）。建议在 store 加按键追加的方法，或在 T5a 注明在 `a.mu` 内读改写。

### PS4-5（NON_CORE）措辞

第 801 行“请求只来自 chat 下的待问层”与同行“ACP 后台 worker 的请求只有 policy 层”矛盾。改为“请求只来自待问层：chat 下可能是四层任一，ACP 下只有 policy 层”。

## PS3-4–PS3-8 修复的新风险核对

- diff 暂存：时机与主会话 `BeforeTool` 一致；同批并行写同一文件时后一个 diff 基于写前内容，主会话同样如此，不是新问题。`diffview.Call` 经 `ResolveSandboxedPath(req.Cwd, …)`（`diffview.go:83`），授权的目录外路径算不出 diff，只影响显示。
- `notifyMu`：锁序单向，Reporter 回调不取 `notifyMu`；未发现新环。显示层问题见 PS4-3。
- 账本：放宽只影响协作提示，不是权限边界；`l.mu` 内检查与执行，不会出现双方都创建成功。
- `openCLI`：`run.go:197` 是 chat、run 的唯一组装点，`compact.go:62` 不受影响；可实施。
- 心跳注入：0 表示 1 分钟，生产行为不变。
- `AllocWorkerLabel`：store 有写事务基础设施，可实施。

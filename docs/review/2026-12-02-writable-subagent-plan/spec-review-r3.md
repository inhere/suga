# 可写子 agent（worker）实施计划 spec 评审（第 3 轮，聚焦）

- 对象：`docs/plans/2026-12-02-writable-subagent-plan.md` Draft 0.3（提交 `a808d01f`）
- 输入：已批准设计 `docs/design/2026-12-02-writable-subagent-design.md` 0.6（设计固定）；第 2 轮报告 `spec-review-r2.md`
- 轴：spec / 可执行性（对抗性），第 3 轮，聚焦。范围只有三项：
  1. PS2-1 是否关闭：T5b 新判定顺序在各条路径上能否让被规则拒绝的调用变成 Ask、请求或放行；“合并成一个问题”是否削弱主链的某一层；
  2. PS2-2–PS2-15 与第 2 轮 6 项 PARTIAL 的状态；
  3. 0.3 新增内容引入的缺陷，并抽查 3 个任务（T3、T7a、T8）的可执行性。
- 方法：
  - 对照 HEAD 代码：`chat_approver.go`、`origin_guard.go`、`danger_guard.go`、`approval_policy.go`、`wiring/subagent.go`、`cli/acp.go`、`cli/run.go`、`store/sessions.go`、`diffview`、`chat/diff.go`；
  - 没有跑测试，没有改计划与设计。
- 结论：**BLOCKED**。
  - 新发现 8 条：2 条 CORE_BLOCKING（PS3-1、PS3-2），4 条 CORE_CORRECTIVE（PS3-3–PS3-6），2 条 NON_CORE（PS3-7、PS3-8）。
  - 第 2 轮 15 条：13 条 CLOSED，2 条 PARTIAL（PS2-7、PS2-8），0 条 OPEN。PS2-1 本身已关闭。
  - 第 2 轮的 6 项 PARTIAL：4 项 CLOSED，2 项 PARTIAL（PS15、PS17）。

## 结论说明

- PS2-1 指出的路径已经关闭：策略判定提到目录外、危险、外部来源之前，RuleDeny 直接返回；`task approve` 问人前、回答后都重判。chat 前台、chat 后台、ACP 前后台都成立，见下文逐路径核对。
- 但同一不变式（“worker 的权限不超过主会话，拒绝优先”）还有两处缺口，都是 0.2 就有、第 2 轮没有指出：
  - PS3-1：第 2 步“白名单内的只读工具：放行”排在策略判定之前，规则对 `file_read` 等工具的 deny 被绕过。主会话和现有只读子 agent 都会执行这类 deny。
  - PS3-2：主链在 ACP 与 sugasdk 下没有 chat 审批器。危险删除（非硬）、外部来源（裁决不是 allow）在主链上会直接拒绝（`danger_guard.go:75`、`origin_guard.go:158`）。worker 却把它们当成 Ask，交给客户端或宿主 Approver，可以被批准。gofer off 模式（客户端自动允许）下就是无人审批地执行。设计 D1 的 sugasdk 一句、D3.5 的“外部来源拒绝（非交互入口）”都与此相反。

## PS2-1 逐路径核对

| 路径 | 规则拒绝能否变成 Ask/请求 | 证据 |
|---|---|---|
| chat 前台 | 不能。第 4 步 `classifyWorker` 在 `a.mu` 内判定，RuleDeny 立即返回；`askWorkerInPlace` 问之前、回答之后各重判一次 | 计划第 677-680、569-571、591-592 行 |
| chat 后台（`task approve` 强制 Ask） | 不能。请求只由 Ask 判定产生（第 787 行）；`Approve` 经 `AskWorker` 重判，等待期间新增的 deny 规则生效（第 791、805 行） | T7a |
| ACP 前台、后台 | 不能。`DecideWorker` 每次读当前 mode 与 policy；`AskWorker` 问前、回答后重判（第 927-939 行），有“回答前新增 deny 规则”用例（第 953 行） | T9 |
| sugasdk 前台 | 没有规则层，宿主 Approver 本身就是策略，与主链一致；问题在危险与外部来源，见 PS3-2 | 第 678、689 行 |
| 等待期间新增规则 | chat、ACP 都有回答后重判；`Withdraw` 返回 bool，已被 Take 的请求不会被超时撤下 | 第 330-331、770-772 行 |
| 只读工具 | **能绕过**：第 2 步在第 4 步之前放行，见 PS3-1 | 第 675 行 |

“合并成一个问题”与主链各层的对照：

| 层 | 主链行为 | worker（0.3） | 结论 |
|---|---|---|---|
| 规则 deny | `policy.Decide` 返回 Denied；外部来源确认后仍走策略（`origin_guard.go:174-178`） | 策略先判，deny 不问 | 比主链更严，可以 |
| 硬危险 | 任何入口都拒绝（`danger_guard.go:66-68`） | 第 3 步拒绝 | 一致 |
| 非硬危险，chat | 要求输入 yes，之后内层策略可能再问一次 | 合并为一个问题，要求输入 yes | 可以；yes 同时作为策略的回答，见 PS3-3 的 always 一项 |
| 非硬危险，ACP、sugasdk（非 trust） | 直接拒绝（`danger_guard.go:75-78`） | 记 `danger`，交客户端或宿主 Approver | **更松**，PS3-2 |
| 外部来源，chat | 问人，之后策略仍判 | 合并为一个问题 | 可以；“本会话允许这段文字”与策略 always 的回答如何区分没写，PS3-3 |
| 外部来源，ACP、sugasdk | 裁决 allow 才继续；ask、出错、无裁决都拒绝（`origin_guard.go:158-161`） | 记 `origin` 并 Ask（V9 还写成“收窄”） | **更松**，PS3-2 |
| 目录外，chat | 单独问 r/w，加目录后继续策略（`chat_approver.go:492-521`） | 合并后只有 allow/always/deny，不区分 r/w | 语义没定义，PS3-3 |
| 目录外，ACP、sugasdk | 没有 `addDirs`，问题不出现，工具自己拒绝路径（`chat_approver.go:493`） | 记 `outside` 并 Ask，批准后无处加目录 | 语义没定义，PS3-3 |
| trust 档 | 外部来源检查关闭，非硬危险交内层 | 计划未提，按文字仍问 | 比主链严，可以 |

## 第 2 轮发现的处理核对

| ID | 状态 | 证据 |
|---|---|---|
| PS2-1 | CLOSED | 见上文逐路径核对；`TestWorkerDenyWins` 前后台两版（第 703、806 行）与反向验证（第 718 行）。同类缺口另列 PS3-1、PS3-2 |
| PS2-2 | CLOSED | 第 336-338 行：不在 `b.mu` 内调 Reporter，`pending` 原子计数，`snapshot` 不拿 `b.mu`；用例第 389 行，反向验证第 400 行。放锁后调用带来的乱序见 PS3-5 |
| PS2-3 | CLOSED | `Withdraw(id, outcome) bool`（第 330-331 行）；`forwardAsk` 只在返回 true 时结束等待（第 770-772 行）；单测第 386、809 行，反向验证第 820 行 |
| PS2-4 | CLOSED | `takePreOpened`（第 445-446、472 行），用例第 487 行，反向验证第 496 行；`ErrSteerNoInbox` → `ErrTaskClosing`（第 840 行） |
| PS2-5 | CLOSED | 心跳 `worker_seen_at`，暂停期间也刷新，5 分钟视为残留（G4 第 214-217 行，T3 第 466-469 行）；wiring 进程内淘汰用“登记表或心跳”（第 531 行）；`data_gc.go` 先开 store（第 532 行）。`PatchSessionMeta` 按键合并（`store/sessions.go:197-199`），心跳不会覆盖 `worker_state` |
| PS2-6 | CLOSED | 开关落在 `run.go:314` 的 `wiringOptions`（第 615 行），现有签名 `wiringOptions(mode string)` 可用；`ReleaseLedger` 已删（第 887 行）。测试接缝见 PS3-7 |
| PS2-7 | PARTIAL | 观察者覆盖 `deleteAbsent`（第 525、542 行）；删除后重建放行（第 879、896-897 行）。例外条件过窄，被 shell 删掉的文件仍然写不了，见 PS3-6 |
| PS2-8 | PARTIAL | 只在成功的 tool_result 后发 `agent_change`（第 478、492 行）；后台 `files` Label（第 305、744 行）。但 diff 在写入之后才算，见 PS3-4 |
| PS2-9 | CLOSED | 创建时算好写进 meta，冲突加 `-2`，之后不改（第 459-462 行），用例第 490 行。并发分配的竞态见 PS3-8 |
| PS2-10 | CLOSED | V9、V10 已加；V2 注明 `cwd` 不进 meta（第 241、248-249 行）。V9 的“收窄”表述不准确，并入 PS3-2 |
| PS2-11 | CLOSED | 进度按剩余数重设、为 0 清空，`Describe` 不改（第 339 行），用例第 388 行 |
| PS2-12 | CLOSED | T3 提交 1 含 `steer.go`（`preOpenSteerInbox`），提交 2 的 `subagent.go` 才调用（第 481-483 行）；T5b 提交 1 用 `denyAllApprover`（第 698 行）。`personal` 已导入 `diffview`（`runner_events.go`、`runner.go`），无新依赖 |
| PS2-13 | CLOSED | 第 93、98、176、273、1068、1108 行一致：14 个任务，13 个由子 agent 做；W2–W6 各两个 |
| PS2-14 | CLOSED | 账本首次调用时惰性绑定（第 884 行）；`typed` 经 `forkHost` 取（第 651、685 行，`runtime.go:554`、`:858` 的 `forkBind` 已存在）；`data_gc.go` 顺序（第 532 行） |
| PS2-15 | CLOSED | `TestAskWorker` 与 `ask_worker_test.go`（第 558、597 行）；V7 去掉 `runtime_methods.go`；T7b 只补 wiring 侧用例（第 845 行）；`preserveTurn == ""`（第 529 行）；前台 metadata 带 `cwd`（第 310 行）；闭包 `Close` 的返回进结果（第 303、394 行） |

第 2 轮的 PARTIAL 项：

| ID | 状态 | 说明 |
|---|---|---|
| PS5 | CLOSED | 随 PS2-3 关闭 |
| PS10 | CLOSED | 随 PS2-5 关闭 |
| PS15 | PARTIAL | `:diff` 数据时机仍有错，见 PS3-4 |
| PS17 | PARTIAL | V9 已入表，但方向写反：相对 ACP 主链，worker 的 Ask 更松而不是更严，见 PS3-2 |
| PS21 | CLOSED | 随 PS2-9 关闭 |
| PS26 | CLOSED | 随 PS2-6 关闭 |

## 新发现汇总

| ID | 级别 | 标题 | 涉及任务 |
|---|---|---|---|
| PS3-1 | CORE_BLOCKING | 只读工具在策略之前放行，绕过规则对读取的 deny | T5b |
| PS3-2 | CORE_BLOCKING | ACP、sugasdk 下危险删除与外部来源命中变成可批准的 Ask，主链在这两处直接拒绝 | T5b/T9/V9/T11 |
| PS3-3 | CORE_CORRECTIVE | 合并问题的回答语义没定义：目录外 r/w 与 `write_roots`、多原因下的 always、`allowAlways` 与持久化 | T5a/T5b/T9 |
| PS3-4 | CORE_CORRECTIVE | `agent_change` 的 diff 在写入之后才计算，结果为空或算不出 | T3/T6 |
| PS3-5 | CORE_CORRECTIVE | `Notify` 放锁后调用，并发请求的通知会乱序，后一个请求可能从通知里消失 | T1/T7a |
| PS3-6 | CORE_CORRECTIVE | 账本“文件不存在”的放行条件过窄：被 shell 删除的文件，别人永远写不了 | T8 |
| PS3-7 | NON_CORE | 测试接缝没写：`app.Run` 分发入口开关、心跳间隔 | T5b/T3 |
| PS3-8 | NON_CORE | 零散：标签并发分配、`taskTool` 为 nil、V9 名称 | T3/T5b/T7a |

## 详细发现

### PS3-1（CORE_BLOCKING）只读工具绕过规则 deny

- 证据：
  - T5b 判定顺序（第 674-680 行）：1 `absArgs`；**2 白名单内的只读工具：放行**；3 硬危险；4 策略判定。
  - 主链对只读工具同样走策略：`chatApprover.Decide` 对任何工具调用 `a.policy.Decide`（`chat_approver.go:141`），显式规则先于默认值（`approval_policy.go:195-208`，只读工具只是默认 `ReadOnly: Allow`，见 `:72`）。
  - 现有只读子 agent 也执行这些规则：`newPolicyApprover(policy)`（`wiring/subagent.go:209`，`approval_policy.go:168-187`）。
  - `TestWorkerDenyWins`（第 703 行）只覆盖写调用。
- 失败场景：用户规则 `deny file_read ~/secrets/**` 或项目规则 deny 读 `.env`。主会话与 explore 子 agent 读这些路径都被拒绝，worker 在第 2 步直接放行（路径在 worker 可读的根内时，工具本身不会拦）。这是“规则拒绝变成放行”，比 PS2-1 更直接。
- 修复：
  - 第 2 步改为“白名单外的工具：白名单拒绝”；只读工具也进第 4 步的策略判定，RuleDeny 返回规则拒绝，Allow 放行。只读工具不收集目录外、危险、外部来源原因。
  - `TestWorkerDenyWins` 加一例：deny 规则命中的 `file_read` 被拒绝。反向验证：恢复第 2 步提前放行，用例失败。

### PS3-2（CORE_BLOCKING）非 chat 入口下危险与外部来源被放宽

- 证据：
  - 主链在没有 chat 审批器的入口：
    - ACP：`Approver` 是 `permissionHook`，`chatApproverOf` 为 nil（`cli/acp.go:77-85`，`runtime.go:640`）；
    - sugasdk：`Approver` 是宿主的（`sugasdk/session.go:101`）；
    - 非硬危险删除在非 trust 档直接拒绝（`danger_guard.go:75-78`）；
    - 外部来源：裁决 allow 才继续，deny、ask、出错或没有裁决都拒绝（`origin_guard.go:133-161`）。
  - 计划：
    - 第 5 步把这两类记为 `danger`、`origin`，第 6 步交 `asker.AskWorker`（ACP）或 `fallback.Decide`（sugasdk）（第 681-689 行）；
    - 第 7 步列出的“非交互入口的外部来源拒绝”（第 694 行）在第 5 步里从不产生；
    - V9 写成“入口收窄”（第 248 行），T11 文档写“worker 的权限不超过主会话”（第 1015 行）。
  - 设计：
    - D1 sugasdk：“宿主能让主 agent 做的事，worker 也只能做这些”（设计第 299 行）；
    - D3.5：“外部来源拒绝（非交互入口）”（第 335 行起）；
    - 安全 3 说 gofer off 模式下 worker 无人审批“与主 agent 相同”（第 442 行）。
  - 设计 D3.1 又写“危险命令和外部来源命中都算 Ask”，没有区分入口；D4.2 只说“chat 下仍然要求输入 yes”。设计内部有冲突，计划选了较松的一边，且没有披露。
- 失败场景：
  - gofer 以 off 模式（客户端自动允许）跑 ACP。网页里的注入文字让主 agent 派 worker 执行 `rm -rf build/*` 或带外部文字的命令。主 agent 自己发同一调用会被 dangerGuard/originGuard 拒绝；worker 的 Ask 被客户端自动允许，直接执行。
  - xhen 经 sugasdk 嵌入，宿主 Approver 对写调用一律放行。主 agent 的危险删除被拒绝，worker 的被宿主放行；宿主 Approver 拿到的只有调用，看不到 `danger`/`origin` 原因。
- 修复（二选一，都要进 V 表并在 Gate 第 1 条请用户确认）：
  - A（推荐，与主链一致）：入口没有 chat 审批器时（ACP、sugasdk），非 trust 档下的 `danger` 与 `origin`（裁决不是 allow）直接 `workerRefusal`，不计拒绝上限。chat 前台、chat 后台（`task approve`）照旧 Ask。V9 随之改为“ACP 后台 worker 没有裁决，外部来源命中即拒绝”。补用例：ACP、sugasdk 下自动允许的 asker/Approver 也执行不了这两类调用。反向验证：改回 Ask，用例失败。
  - B（保留设计 D3.1 字面）：把“ACP、sugasdk 下 worker 的危险删除与外部来源可由客户端/宿主批准，主 agent 不行”列为新偏离，点名 gofer off 模式的后果；改正 V9 的“收窄”、T11 第 1015 行与设计安全 3 的“与主 agent 相同”；sugasdk 的 `fallback.Decide` 至少要拿到原因（例如经 ctx 的 `ReportDanger`）。
- 这一条与 PS2-1 同属“worker 超出主会话权限”，所以列为阻断。

### PS3-3（CORE_CORRECTIVE）合并问题的回答语义没定义

- 证据：
  - `WorkerReply` 只有 Allow/Always/Deny（第 372 行）；T5a 说问题列出全部原因，`outside` 批准后加目录，`origin` 可选“本会话允许这段文字”，`policy` 可选 always（第 574-578 行）。
  - 主链的目录外问题要人选 r 或 w（`chat_approver.go:511`、`:527-535`）。
  - worker 的 `WriteRoots` 在开始时取 `cwd` 加可写附加目录，写进 meta `write_roots`（第 659、467 行）；撤销按 `write_roots` 判定可信根（T4 第 524 行）。
  - 主链 always 要看 `scope.allowAlways`，不允许时按拒绝处理；之后还有 `PersistAsk` 追问（`chat_approver.go:231-268`）。`askWorkerInPlace` 是新方法，计划没说复用 `askAndApply` 的回答处理。
  - ACP、sugasdk 没有 `addDirs`，`outside` 批准后无处可加。
- 失败场景：
  - 目录外的写调用被批准，目录按只读加入：worker 的工具照样拒绝写入；按读写加入：人没有选过读写。即使写成功，`write_roots` 没有这个目录，`:undo w:` 判为不可信，撤销不了。
  - 同时有 `policy` 与 `origin` 原因时选 always：是写会话规则、记住片段，还是两样都做？受保护路径（`allowAlways=false`）上选 always 会不会写出规则？
- 修复：
  - 在 T5a 写明回答的映射：目录外问题保留 r/w 选择（或 worker 一律按读写并在问题里写明）；批准后用 `PatchSessionMeta` 把目录追加进 `write_roots`，并说明 worker 工具的根是否随 `AddDirs` 实时更新。
  - always 只作用于 `policy`，并且沿用 `allowAlways` 与 `PersistAsk`（复用 `askAndApply` 的回答分支）；`origin` 的“记住片段”另设选项，或者合并问题里不提供；有 `danger` 时不提供 always。
  - ACP、sugasdk 下不产生 `outside` 原因，路径交给工具自己拒绝（与主链一致）。
  - 各补一例。

### PS3-4（CORE_CORRECTIVE）`agent_change` 的 diff 在写入后计算

- 证据：
  - T3（第 478 行）：成功的 `tool_result` 后发 `agent_change`，“`Change` 由该调用的参数经 `diffview.Call(req.Cwd, ...)` 算出；按 call id 暂存参数”。
  - `diffview.Call` 读文件的当前内容来算改动：`file_edit` 不能套用时、`file_remove` 目标已不在时返回 `ok=false`（`diffview.go:68-88`）。
  - 主会话的做法是在 tool_call 时算好暂存，结果成功才记入（`runner_events.go:58`，`chat/diff.go:131-138`）。
- 失败场景：写入成功之后再算，`file_write` 得到“无变化”，`file_edit` 与 `file_remove` 算不出。前台 `:diff` 对 worker 的写入要么没有条目，要么是空 diff。T3 的用例“只有成功的写入才发 `agent_change`”只查有没有事件，查不出来。
- 修复：tool_call 时计算 `Change`（或直接取子 Runner tool_call 事件上的 `Change`），按 call id 暂存；成功的 tool_result 时发出，失败时丢弃。用例断言 `agent_change` 的 `Change.Old`/`New` 与写入前后一致。

### PS3-5（CORE_CORRECTIVE）`Notify` 放锁后调用会乱序

- 证据：
  - 第 320-321 行：Notify 在 `b.mu` 内算文字，放锁后调 `r.Notify`。
  - G6（第 219 行）：`Notify` 会替换同一任务的旧通知，所以每次都列出全部未处理请求。
- 失败场景：worker 并行两个调用，几乎同时发请求 A、B。G1 算出“A”后放锁，G2 算出“A、B”并先调用 `r.Notify`，G1 再调用，最终通知只有 A。主 agent 不知道 B 的 id（`:tasks` 只显示数量），B 等 30 分钟超时，worker 的拒绝计数加一。T7a 的“两个并发请求都出现在通知里”（第 812 行）只能偶尔抓到。
- 修复：在 T1 写明 Mailbox 另有一把只用于通知的锁 `notifyMu`，按 `notifyMu` → `b.mu` 的顺序取文字、放 `b.mu`、调 Reporter，再放 `notifyMu`。`notifyMu` 不在 Reporter 回调里拿，所以不会和 `t.mu` 形成环。或者带序号，Reporter 侧丢掉旧序号。并发用例改成 100 轮交错，最终通知必须包含全部未处理的请求。

### PS3-6（CORE_CORRECTIVE）账本对被 shell 删除的文件过严

- 证据：第 879 行的例外只覆盖“文件当前不存在，且记录为‘已删除’或没有记录”。shell 写入不在账本内（安全 4，第 1114 行）。
- 失败场景：worker A 用 `file_write` 写了 `x`（账本最后写入者 A），后来用 `shell_exec` 执行 `rm x` 或 `git checkout`。主会话要重建 `x`：文件不存在，但记录是“A 写过的哈希”，被拒绝，提示“先读再写”；`file_read` 读不存在的文件失败，记不上读。在本进程里，主会话和其他 worker 都没有办法用文件工具写 `x`。
- 修复：文件当前不存在时一律放行。账本保护的是“覆盖别人的内容”，不存在的文件没有可覆盖的内容。补用例：账本记录存在、文件被外部删除后，另一方可以创建。

### PS3-7（NON_CORE）测试接缝没写

- GR110 要求经 `app.Run` 真实分发入口开关（第 193、712 行）。`run.go:194-197` 直接调 `wiring.OpenCLI`，没有可替换的接缝；经 `app.Run` 跑 chat 需要真实 provider 与终端。T5b 只允许改 `run.go` 的一行。应写明做法：用测试配置的假 provider 跑 `run`/`chat` 后检查工具 schema，或者允许在 `run.go` 加一个包级的 `openCLI` 变量（再加一行）。
- T3 用例“暂停期间心跳仍在刷新”（第 489 行）要等一分钟。应在 `ChildRequest` 或包级变量里放可注入的心跳间隔，写进动作 5。

### PS3-8（NON_CORE）零散

- 标签并发分配：两个 worker 同时在同一父会话下创建，前 6 位又相同时，`assignWorkerLabel` 的“查已有再写”不是原子的，两者可能拿到同一标签。冲突概率极低，可在 T3 注明接受，或在同一写事务里检查。
- `wireWorker` 收到的 `taskTool` 可能为 nil：sugasdk 没有 `Tasks`（`runtime.go:540`），`tools.disabled` 也能移除 `task`（`:576`）。T7a 的 `SetApprovals` 与 T5b 的接线要判 nil，补一例。
- V9 的类别“入口收窄”需要按 PS3-2 的选择改写。

## 抽查可执行性（T3、T7a、T8）

- T3：
  - 文件、签名、提交边界自洽；`PatchSessionMeta` 按键合并，心跳与 `defer` 的写入互不覆盖；`personal` 已导入 `diffview`。
  - 缺口：PS3-4 的计算时机、PS3-7 的心跳间隔。
- T7a：
  - `forwardAsk`、`taskApprovals`、`workerEvents` 签名齐全。ACP 下每个 prompt 的 `wireWorker` 用本 prompt 的 gate 设 `SetApprovals`，所以 prompt 2 的 `approve` 走 prompt 2 的 hook，成立。
  - 依赖 T5a/T9 的重判，已写明。缺口：PS3-5、PS3-8 的 nil。
- T8：
  - `ledgerRegistry` 放在 `tools.NewApproval` 的 inner 之下，主会话一行改写即可（`runtime.go:640`），≤ +3 可行；惰性绑定与按 ctx 分区写清楚了。
  - 缺口：PS3-6。
  - “检查、执行、记账都在 `l.mu` 内”会让同一进程所有激活分区的文件写入串行。写入很快，可以接受；问人在审批层，不在锁内（第 886 行）。
- 压缩：三个任务的动作、文件、提交边界、验证与反向验证都还在，没有发现被压掉、子 agent 需要却缺的内容。T5a 的移动区间 `chat_approver.go:190-278` 与 HEAD 一致。

## 可追溯性（相对第 2 轮的变化）

| 设计条目 | 结论 |
|---|---|
| D3.1、安全 1 | 写调用拒绝优先已成立；只读工具（PS3-1）与非 chat 入口（PS3-2）仍超出主会话 |
| D1（sugasdk）、D3.5 | 与计划冲突（PS3-2） |
| D3.3 目录外 | 回答语义与 `write_roots`（PS3-3） |
| D4.1、D4.5 | Take 后不超时已关闭；并发通知乱序（PS3-5） |
| D6 `:diff` | 时机错（PS3-4）；运行判定与标签已关闭 |
| D7 | 删除语义部分关闭（PS3-6） |
| D9 | 已关闭 |
| 其余 | 与第 2 轮核对一致 |

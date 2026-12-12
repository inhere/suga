# suga web 设计 Draft 0.6 评审：standards（规范与结构）轴

- 评审对象：`docs/design/2026-12-11-suga-web-design.md`，Draft 0.6，提交 `394ef429`
- 轴：Standards/Governance（分层与包归属、范围、文档结构、测试与验收）
- 思考模式：`RIGOROUS`；只读评审，不改设计
- 对照：SR1101–SR1108、SR1403/SR1405/SR1405.1/SR1410、SR1409、GR104/GR107/GR108/GR109/GR110、SR2002–SR2004、设计文档合同；仓库 `AGENTS.md`（分层、三项目分工、验证）；`pkg/agentcore/layering_test.go`、`internal/decide/layering_test.go`
- 核对过的代码：`internal/chat/session_claim.go`、`internal/chat/ask.go`、`internal/chat/approval_reply.go`、`internal/wiring/runtime.go`、`internal/wiring/chat_approver*.go`、`internal/wiring/memory_runtime.go`、`internal/cli/acp.go`、`internal/personal/process/{process,takeover}.go`、`pkg/agentcore/tools/asker.go`、store 迁移索引

## 总体判断

- 范围与用户 12-12 原话一致：网页对话进一期，工具与模型调用错误单列（问题视图、列表计数、时间线与对话标注、`inspect trace` 文本输出的“问题”一节）。“接到网页”复用 v0.66.0 的 takeover，不算新机制。超出原话的只有两处：会话列表 5s 轮询的例外（R6G-8），以及 D10 进程登记放宽（R6G-7 要求补上更简单的备选）。
- 文档结构齐全：修订记录、思考模式、scope freeze、暴露度、review budget、停止条件、待确认、Gate 都在。旧分期“P1/P2/P3”只剩在修订记录（历史，可以保留）和原型里（R6G-12）。
- 分层方向 `cli → wiring → web → webhost → personal/*` 本身成立，但有四处接缝要靠 `internal/chat` 或 process 级全局状态才能落地，文中没交代：runtime 工厂、取消哨兵、待答项的 kind/options、ClaimSession 下沉（R6G-1～R6G-4）。这四处都能在设计里写清，不需要改变用户结果。

## 发现

### R6G-1 CORE_CORRECTIVE：网页会话 runtime 工厂说“共用 wiring 已有函数”，但没有可共用的函数

- 证据：
  - 设计 `:252`、`:262` 说网页会话的 runtime“由 `internal/wiring` 按会话的 cwd、模型、审批档位组装，做法同 ACP”“与 ACP 的组装共用 wiring 已有函数”。
  - ACP 的逐会话组装在 `internal/cli/acp.go:69-128` 的闭包里（agent 定义、dispatch、WorkerOptions、模型选择），不在 wiring。
  - 网页会话要用 chat 的审批（D11、安全一节“与 chat 同一组装”），而 chat 模式的审批组装（`BindableAsker`、`chatApprover`、记忆确认、`toolsApprovalAuto`、`toolsAllowWrite`）写在 `wiring.OpenCLI`（`runtime.go:254-345`）里。OpenCLI 用 `os.Getwd()` 和进程级的 `ResolveWorkspacePath()` 取 cwd，不能按会话传 cwd。
- 后果：照现在的文字实施，只有三条路：一是 chdir（进程全局，多个网页会话互相干扰）；二是在 `wiring/web.go` 再复制一遍 chat 模式那约 60 行组装（重复实现，审批行为会和 chat 漂移）；三是复制 `cli/acp.go` 的闭包（同样重复）。
- 建议：
  - 代码组织写明：把 OpenCLI 里 chat 模式的组装抽成一个显式接收 cwd/workspace 的 wiring 函数（例如 `OpenChat(ctx, cwd, opts)`），终端 chat 与 web 共用。两个已验证用例，满足 SR1405.1。
  - 禁止 chdir。
  - 工厂返回值在 webhost 侧定义成接口或结构（Runner、Asker 绑定、Close），webhost 不 import wiring（GR108）。

### R6G-2 CORE_CORRECTIVE：取消待答项要用的 `ErrAskCancelled` 在 `internal/chat`，与“webhost 不依赖 internal/chat”冲突

- 证据：
  - 设计 `:509` 要求停止或退出时 Ask 返回“与 chat 的 Ctrl-C 相同的取消错误（`ErrAskCancelled` 语义）”。
  - 该哨兵定义在 `internal/chat/ask.go:21`；`wiring/chat_approver_ask.go:385,458` 用 `errors.Is(err, chatreply.ErrAskCancelled)` 识别它。
  - 设计 `:264`、`:274` 又规定 webhost 不依赖 `internal/chat`，并用 `go list -deps` 守卫（会查到传递依赖）。
  - 另外，`:506` 写“后续解析与终端完全相同（`chatreply`）”。`chatreply` 是 wiring 给 `internal/chat` 起的别名，真正的解析在 `pkg/chatui`（`approval_reply.go` 只是转发）。
- 后果：webhost 要么违反守卫，要么返回别的错误。返回别的错误时，chatApprover 不会把它当取消，回合不会按 cancelled 结束。
- 建议：
  - 设计写明把取消哨兵下沉到 `pkg/chatui`（或 `pkg/agentcore/tools`），`internal/chat` 保留别名。
  - 回答行的语法引用 `pkg/chatui`，不写 `chatreply`。

### R6G-3 CORE_CORRECTIVE：待答项的 kind 与 options 从现有 `tools.Question` 推不出来，“一键总是允许”与实际的两步问答不符

- 证据：
  - `pkg/agentcore/tools/asker.go:14-31` 里的 `Question` 只有 Tool、Details、Prompt、Source、Workspace、Args，没有 kind，也没有可选回答。
  - 设计 `:502-505` 要求待答项带 `kind`（approval/outside_dir/worker_approval/memory）和 `options`（每项对应一条回答行）。
  - 选“总是允许”后，chat 会再问一次保存范围：`chat_approver_ask.go:110` 用 `Tool:"approval_rule"` 和 persist 提示再调一次 Ask。设计 `:505`、`:715` 却把“总是允许”画成一次点击。
  - `:116` 说“本项不改公开包”。给 Question 加字段就是改公开包，与这句冲突。
- 后果：webhost 只能从 Tool 名或 Prompt 文本里猜 kind，并在 webhost 里重新列一遍每类问题的合法回答。这与 D11“网页不重新实现审批语义”相矛盾。
- 建议：在 D11 里二选一并写进决策。
  - (a) 不改公开包：kind 按 `Tool`（`memory`、`approval_rule`）与 `Source` 推导；各类回答行只从 `pkg/chatui` 的常量生成，集中在一处；保存范围作为第二个待答项（`kind=persist`）出现。
  - (b) 给 `Question` 加可选的 Kind/Options 字段，属于公开包变更，要在范围与非目标里改写那句话，并说明对 xhen/sdk 兼容。

### R6G-4 CORE_CORRECTIVE：`personal.ClaimSession` 下沉的接口没写清，而且与现有 `process.ClaimSession` 重名

- 证据：
  - `internal/personal/process/takeover.go:185` 已有 `ClaimSession(ctx, root, sessionID, wait)`，它只负责短时认领锁。
  - chat 的 `claimSession`（`session_claim.go:71-123`）是对 `process.ClaimSession`、`ScanDir`、`FindLive`、`RequestTakeover`、`WaitGone` 的编排，外加 i18n 文案和写 stderr。
  - takeover 之后重试拿会话锁的逻辑 `holdSessionLockAfterTakeover`（`:126`）也在 chat 里。
  - 应答 takeover 的处理器（`chatState.takeover`、`isBusy`，`:143-158`）是每个宿主自己的。
  - 设计 `:266` 只写了“存活检查、拒绝、takeover 等待”。
- 后果：如果原样下沉，带 i18n 和 stderr 的版本进了 personal，web 拿不到可映射成 409 `host_changed` 的类型化错误。takeover 后重试拿锁这一步也会被漏掉或复制一份。
- 建议：
  - 代码组织写明下沉后的签名：返回 release 和类型化错误（`LiveSessionError`、`ErrTakeoverBusy`、`ErrTakeoverUnsupported`、超时时的 `ErrSessionLive`），包含 takeover 后重试拿锁；不写 stderr，不做 i18n。
  - chat 保留文案渲染。
  - 换个不与 process 层重名的名字，例如 `personal.AcquireSession`。
  - 写明 webhost 自己实现 takeover 处理器（`SetTakeover`，回合在跑时返回 busy）。

### R6G-5 CORE_CORRECTIVE：webhost 与 acpserver 不共用代码的理由自相矛盾

- 证据：
  - 设计 `:275` 说“抽公共层要等第三个宿主出现（SR1405.1）”。但名词一节（`:81`）已经把 chat、ACP、web 列为三个宿主。SR1405.1 的门槛是“至少两个已验证重复用例”，不是三个。
  - `:177` 说“web 宿主照这套（ACP permissionHook）结构写”，`:264` 说“照 `internal/acpserver` 的分工”。D11、`:178` 和安全一节却说审批走 chat 的 Asker 与 chatApprover，不走 ACP 的 `permissionHook`/`RequestPermission`。
- 建议：
  - 改写理由：web 的审批与记忆确认复用 chat 的 Asker 链路（经 wiring 组装），与 acpserver 的审批代码没有重叠；两者相似的只有“会话表 + 每会话 runtime 生命周期 + Emit 转事件”。这部分 ACP 的形态与 ACP 协议耦合，抽公共层的收益不足。
  - 删掉“等第三个宿主”，避免引错规则。
  - `:177` 的“照这套结构写”删掉或改为只借鉴会话表形态。

### R6G-6 CORE_CORRECTIVE：分层守卫只落了一个包，禁止清单也没写

- 证据：
  - 代码组织 `:274` 写“新增两个包的 `layering_test.go`”，测试一节 `:800` 只有 `internal/web/layering_test.go`。
  - 依赖方向 `web → webhost` 要求反向禁止（webhost 不得依赖 web），文中没写。
  - `internal/decide/layering_test.go` 用 `go list -deps` 检查传递依赖，所以 R6G-1、R6G-2 里经 wiring 或 chat 的传递依赖会被它查出来。
- 建议：
  - 测试一节补 `internal/webhost/layering_test.go`。
  - 写明两份禁止清单：
    - web：`internal/cli`、`internal/chat`、`internal/wiring`、`internal/acpserver`；
    - webhost：上面四个，再加 `internal/web`。
  - 可选：给 `internal/personal` 加一条“不依赖 web/webhost”。

### R6G-7 CORE_CORRECTIVE：D10 改 process 包，文件规模与共用 socket 的 ping 没交代；更简单的备选没比较

- 证据：
  - `internal/personal/process/process.go` 已有 990 行。D10 要在 process 包里加共用 socket 分发、文件名放宽、同 pid 清理，代码组织 `:268` 没写放进哪个新文件（GR104）。`internal/personal/runner.go` 正好 1000 行，webhost 若要在 Runner 上加入口，也有同样问题。
  - `probeRecordSocket` 发 `Request{Type:"ping"}`，不带 session，用 `response.SessionID == "" || == record.SessionID` 判断存活（`process.go:921,928`）。D10（`:494`）只写了 deliver、status、takeover 按 `session_id` 分发，没写 ping。共用 socket 对 ping 若回某一个 session_id，读不到启动时间、走 socket 探测的平台上，其他网页会话的记录会被判死并被 `ScanDir` 清掉，会话唯一性就失效了。
  - SR1410 要求重机制先证明局部修复不足。D10 只和“每会话一个子进程”比较过，没比较更简单的“一个 `suga web` 进程同时只托管一个网页会话”：后者沿用 `<pid>.json`，不改登记规则。
- 建议：
  - 代码组织写明 D10 放新文件（例如 `process/multi.go`）。
  - D10 写明共用 socket 对 ping 回空 session_id 或回请求里的 session_id，并加测试和反向验证。
  - 决策里补上“单会话”备选与不选它的理由（例如多标签多会话是核心用例）。

### R6G-8 CORE_CORRECTIVE：会话列表 5s 轮询，静默偏离用户在 0.4 的决定

- 证据：
  - 0.4 修订记录写明用户决定“只在进入具体会话时轮询，会话列表不轮询”。
  - 0.6 的 `:313` 新增例外：“有待答项的网页会话，会话列表每 5s 查一次本进程的待答项计数”。这条既不在修订记录，也不在待确认事项里，违反 SR1108“不得静默扩大范围”。
- 建议：二选一。
  - 删掉例外：琥珀点只在窗口获得焦点、手动刷新时更新，或沿用已打开会话的流；浏览器标签标题的“●”已能提示。
  - 保留：列为 Q7 交用户确认，并在修订记录里写明。

### R6G-9 CORE_CORRECTIVE：GR109 只写了投递一条写路径；反向验证漏了安全与唯一性

- 证据：
  - `:447` 只对投递写了“不丢错误”。新增的写路径还有：登记文件 `<pid>.<n>.json` 的写入和删除、共用 socket 的起停、“总是允许”写规则文件、空闲释放与退出释放（会话锁、记录）、takeover。现有 chat 的 release 用的是 `_ = unlock()`（`session_claim.go:80`），这种 best-effort 写法需要按 GR109 记 Warn 并写明理由。
  - 反向验证清单 `:812` 只有 token、下界、游标、session_id 分发、先到先得，缺这几项：
    - Host 与 Origin 校验（安全一节说三项防线，只验了一项）；
    - 网页会话持有期间 `suga chat --resume` 被拒（D10 的核心目的）；
    - 回合在跑时拒绝 takeover；
    - 问题计数与 `AnalyzeTrace` 一致。
  - AGENTS.md 要求新的 ptye2e 场景做一次反向验证，`:806-811` 的五个端到端场景没写对应的反向验证。
- 建议：
  - 测试一节加一条：列出上述写路径各自的错误处理（返回、记 Warn，或写明可忽略的理由）。
  - 反向验证补齐以上四项。
  - 端到端场景至少对“网页会话唯一性”“网页审批”各做一次反向验证。

### R6G-10 CORE_CORRECTIVE：会话列表的 `issue_count` 与问题视图不是同一口径

- 证据：
  - `:539` 规定列表计数“只统计 status=error 的事件，不展开 attrs”。
  - 问题视图（`:526-533`）还收 `denial`、`tool_interrupted`、`attrs.retries>0`（这类尝试本身可能成功）、shell `exit_code` 非 0。
  - 会话头（`:295`）和列表都叫“问题计数”。同一会话会出现两个不同的数，而 `:537` 只固定了问题视图与 `AnalyzeTrace` 一致。
- 建议：二选一，并加一条测试固定口径。
  - 改名区分：列表叫“错误事件数”，会话头与问题视图叫“问题数”。
  - 列表聚合也按 issues 的口径计算（只对列表可见的会话做，或接受代价）。

### R6G-11 SUGGESTION：“已确认事实”里混了决策

- 证据：`:177`“web 宿主照这套结构写”、`:178` 末句“网页会话绑定自己的 Asker……全部沿用”、`:179`“0.6 删除”、`:187`“需要下沉到 `internal/personal`”都是决策或提案。设计文档合同要求区分事实、决策和提案。
- 建议：把这几句移到总体方案或 D9、D11，事实一节只留代码位置和现状。

### R6G-12 SUGGESTION：原型没随 0.6 更新，还留着旧分期标签

- 证据：
  - `:840` 写“0.6 补问题视图、待答项卡片、新会话对话框与输入框的宿主切换”，但提交 `394ef429` 只改了设计文档（`git show --stat`）。
  - 原型 `:376-379` 仍是“P1：…/P2：流式输出中/P2：等你审批”。
- 建议：要么把 `:840` 改成“待补”，要么在进入计划前同步原型，并去掉 P1/P2 标签。

### R6G-13 SUGGESTION：新增配置键 `web.idle_release`

- 证据：`:252`、`:488` 新增配置项，默认 30 分钟，但没有证据说明需要用户调整（SR1403/SR1405：先最小实现）。
- 建议：一期用包内常量；确有需要再开配置。如果保留，在 `docs/usage/` 的配置说明里列出。

## 已核对、无问题

- GR107/SR2004：入口命令 `internal/cli/web.go` 保持薄，装配在 `internal/wiring/web.go`；参照仓库写明；没有偏离。
- SR2003：`[session]` 声明为可选位置参数，选项绑定到命令结构体。
- GR110：`app.Run([]string{"web", ...})` 和 `inspect trace --web` 都有真实分发测试。
- 三项目归属（`:118-122`）与 AGENTS.md 一致；不改 gofer、xhen。
- 暴露度：按 SR1409 判为 Full，证据可核实（公开仓库、release.yml、tag）。review budget 和停止条件与 ledger 2.2.0 规则一致。
- 修订记录：0.6 的摘要写了语义变化与用户原话；没有残留的分期矛盾（D3、落地与后置表、`:228` 都已改为一期）。

## 结论

PASS（本轮没有 CORE_BLOCKING）。

- 10 条 CORE_CORRECTIVE（R6G-1～R6G-10）应在进入计划前改进设计：R6G-1～R6G-4 是实施时会被迫重复实现或违反守卫的接缝；R6G-8 涉及用户已定的决定。
- R6G-11～R6G-13 为建议。

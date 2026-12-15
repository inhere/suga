# suga web 设计 Draft 0.9 评审：standards（规范与结构）轴

## 评审目标与范围

- 评审对象：[suga web 设计](../../design/2026-12-11-suga-web-design.md)，Draft 0.9，提交 `df2bac53`
- 轮次：scope-reset 后第 3 轮（用户 2026-12-14 批准）；上一轮 [r08-standards-review.md](r08-standards-review.md)（0.8，`0ab884f5`）
- 轴：Standards/Governance（文档合同、分层与包归属、最小充分、GR109 写路径、修订记录与 Gate）
- 排除项：
  - 界面视觉、前端与原型细节；逐项接口的可执行性（spec 轴）；
  - review ledger（R8G-3）由作者另行补建，不在本轮评审对象内，本报告只注明待核；
  - R8S-1“输入独占锁、拿不到即拒绝”是用户定的方案，不重开，只核对其规范面（不吞输入）。

## 输入与方法

- 思考模式：`RIGOROUS`；只读评审，不改设计；只对五类问题标 `CORE_BLOCKING`，不扩大范围
- 规范来源：`idevstd load --task review --thinking-mode rigorous`，BOUND，FULL，19 个资源，payload 哈希已核对
- 方法：
  - 读 `git diff 0ab884f5..df2bac53 -- <subject>` 与依赖章节（架构、代码组织、网页对话、会话循环、安全、测试、Gate）；未变章节沿用 r08 结论；
  - R8G-1..7 逐条回到 HEAD 代码核对；
  - `idevstd script validate_document --kind design`：`ok: true, errors: []`；
  - 核对过的代码：`internal/host/{session,open_options,loop,close,run_turn,register,frontend}.go`、`internal/chat/chat.go`、`internal/cli/{run,agent_flag}.go`、`internal/cli/agent_test.go`、`internal/wiring/{session,runtime_methods}.go`、`internal/acpserver/hosted.go`、`internal/personal/process/{slots,process}.go`、`pkg/agentcore/tools/asker.go`、`review-ledger.json`

## 验收标准

SR1103、SR1108/SR1408、SR1409、SR1403/SR1405/SR1410、GR104/GR107–GR110、SR2002–SR2004、SR1301、LR001、评审报告合同与 Review Candidate Loop；R8G-1..7 逐条闭合。

## 总体判断

- 上轮唯一的阻断项 R8G-1 已闭合：`host.Open` 补了 `SetCallRewriter` 与 `Translator`，测试、端到端与反向验证都有对应条目。
- R8G-2 的分类已按代码改写，但“其他错误”一支没有写 `Session.Close`。按文实施会让会话锁与登记槽一直不释放（R9G-1）。
- 0.9 新增的 `internal/cli` 续接共用函数放置合规，但抽取边界与 chat 侧基线没写清（R9G-2）。
- 0.9 改了 `internal/host` 与 `internal/cli`，停止条件、会话循环一节与 Gate 一节仍写着“第 2 轮”“不改 `internal/host`”（R9G-3）。
- 本轮没有 `CORE_BLOCKING`。

## 发现

### R9G-1 [MEDIUM] CORE_CORRECTIVE：`Run` 以其他错误返回时没写 `Session.Close`，按文会等不到 `Done`

- user_visible_effect: true
- 证据：
  - 设计 `:544-550`：三类结果“都由跑 `Run` 的 goroutine 在 `Run` 返回、`Session.Done` 关闭后调用 `wiring.Session.Close`”，“其余”一支只写日志、推 notice，没有 `Session.Close`。0.8 的原文（`:535`）写了“关闭该会话（`Session.Close`、`wiring.Session.Close`）”，0.9 删掉了。
  - 代码中，回合出错且没有挂起的退出时，`leave` 只返回 err，不关会话：`internal/host/loop.go:385-394`（注释“the caller's deferred Close does the rest”）。这类错误来自 `runOne`，例如首条消息命名写库失败、`BeginTurn` 失败（`internal/host/run_turn.go:136`、`:171`）。
  - chat 靠 `defer sess.Close(host.CloseExit)` 收尾（`internal/chat/chat.go:300`）。被接管一支由“同 ACP 的 `watchTakeover`”关闭（设计 `:251`、`:584`；`internal/acpserver/hosted.go:60-67`），这一支没有问题。
  - `wiring.Session.Close` 返回错误（`internal/wiring/session.go:101-106`），设计没写怎么处理。R8G-2 建议过“写明 `wiring.Session.Close` 的错误要记日志（GR109）”，0.9 没有落实。
- 后果：
  - 照 `:550` 实施时，“其余”一支等 `Done` 会一直等下去，`wiring.Session.Close` 也不会被调用；
  - 会话锁与登记槽到 `suga web` 退出才释放。这期间终端 `--resume` 被拒（live_elsewhere），网页会话头仍是 `web_self`，网页发送进了没人读的 InputSource。
- 建议：
  - “其余”一支写明先 `Session.Close`、等 `Done`，再 `wiring.Session.Close`；
  - `wiring.Session.Close` 的错误写 Warn 日志（GR109）；
  - web 前端测试的“`Run` 返回值三类分类”（`:876`）加一条：回合返回错误后会话锁与登记槽被释放，终端可以续开。

### R9G-2 [MEDIUM] CORE_CORRECTIVE：续接共用函数的抽取边界与 chat 侧基线没写清

- user_visible_effect: false
- 证据：
  - 设计 `:253`、`:268` 把 `runPersonalWithOptions` 里“读会话模型 → `applyAgent`/`resumeAgent` → `setDispatch`”抽成 chat 与 web 共用的函数，引用 `internal/cli/run.go:170-215`。
  - 这一段中间还有 `effectiveWorkspace` 与 `guardResumeCwd`（`run.go:186-205`）。chat 在终端里会让后者把进程移到会话目录（cli 里仅存的一处 `os.Chdir`，r08 已核对）。web 一个进程托管多个目录的会话，绝不能走这一步。设计只写了“workspace 取会话 cwd”，没写这两步留在 chat 一侧、共用函数以 workspace 为参数。
  - `applyAgent` 的签名带 `stderr` 与 `dirs`（`internal/cli/agent_flag.go:187`），web 传什么没写。
  - chat 侧的基线：`resumeAgent` 有 `internal/cli/agent_test.go:229-270` 与 `test/ptye2e/chat_agent_test.go`。但“续接沿用会话模型”（`SessionModelReference`）在仓库里没有任何测试。0.9 的测试一节只给了 web 侧用例（`:876`），没给 chat 侧。
- 规范面：
  - 放置合规：抽出的函数留在 `internal/cli`，与 `setDispatch`、`applyAgent` 现有归属一致；`internal/web` 仍只经 `web.Deps` 拿到结果，不 import cli（SR2004、GR108 无偏离）。
  - 问题在于，这是一次改动 chat 代码路径的内部重构。设计写了“chat 行为不变”，却没有列出它的特征测试（SR1409 对内部等价重构的要求是逐站点 characterization）。
- 建议：
  - `:253` 写明共用函数的边界：输入为 opts、会话 ID、workspace；`guardResumeCwd` 与进程 cwd 的处理留在 chat；
  - 测试一节加 chat 侧基线：`suga chat --resume` 未给 `--model` 时沿用会话模型（新增），带 agent 的会话续接（已有，列出名字），作为抽取前后都要通过的用例。

### R9G-3 [LOW] CORE_CORRECTIVE：停止条件、会话循环与 Gate 的表述停在 0.8

- user_visible_effect: false
- 证据（同类全部出现点）：
  - `:37` 停止条件仍写“第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户，不自动进第 3 轮”。同一节 `:36` 的 review budget 已改为第 3 轮。
  - `:922` 结论与人工计划 Gate 仍写“0.8 ……不再改 `internal/host` 与 `internal/chat`。对 0.8 做第 2 轮两轴闭合评审”。
  - `:524` 会话循环一节写“web 前端照 chat 的结构接入，不改 `internal/host`”。代码组织 `:266` 已列出 `internal/host` 加 `KindWeb` 与注释、`:268` 列出 `internal/cli` 抽取。
  - `:880` 仍写“`internal/host/layering_test.go` 加 `internal/web`”，与 `:276`“已含（二期加入）”矛盾（R8G-5，上轮未穷尽）。
  - `:562` 宿主提供的 hooks 列表仍是“UserPromptSubmit、PostToolUse、Stop 与 Stop 等待”，没有 PreToolUse（R8G-1 建议第 2 项，上轮未穷尽）。
- 后果：人工计划 Gate 读到的范围（“不改 host”）与代码组织不一致，批准时看到的轮次也不对。
- 建议：
  - `:37` 改为“第 3 轮仍有 `CORE_BLOCKING` 时停下交用户（再评一轮须再次批准、scope-reset 或接受风险）”；
  - `:922` 改写为 0.9 与第 3 轮，并列出 host 与 cli 的这两处改动；
  - `:524`、`:880`、`:562` 按上面逐处更正。

  只改表述，不递增版本（SR1103）。

### R9G-4 [LOW] SUGGESTION：修订记录写“新建 review ledger”，提交里的 ledger 还是 0.2（待核）

- 证据：
  - 0.9 修订记录（`:20`）末尾写“新建 review ledger（R8G-3）”。
  - 在 `df2bac53`，`review-ledger.json` 仍是 schema 2.2.0、candidate `a35e94ae`、`document_revision` 0.2、`status: PASS`，最后一次改动是 `90389a0a`。
- 调用方说明 ledger 由作者另行补建，本轮不评审。补建时请核对以下几项：
  - 第 3 轮须有 `continuation_approvals: [{round: 3, evidence}]`。修订记录引用的原话（“可以，输入独占锁，另外的提示输入中拒绝掉”）同时回答了 R8S-1 的方案，evidence 宜指向用户选择“再评一轮”的那句原话，或写明可核对的引用；
  - 按轮命名的报告（`r07-*`、`r08-*`、本报告）偏离了固定轴报告名，在 ledger 或修订记录里写明理由；
  - ledger 补齐前，修订记录的这一句宜写成“ledger 另行补建”。

### R9G-5 [LOW] SUGGESTION：`KindWeb` 的定义位置

- `internal/host` 的 `KindChat` 是 `personalprocess.KindChat` 的别名（`internal/host/open_options.go:158-160`，`internal/personal/process/slots.go:19`）；ACP 用的是包内常量 `kindACP`（`internal/acpserver/hosted.go:18`）。登记记录的注释已写出 “web”（`internal/personal/process/process.go:317`）。
- 设计 `:266` 只在 host 加 `KindWeb`。按 `KindChat` 的先例，宜在 `personal/process` 定义 `KindWeb`，host 再给别名。这样“宿主取值按登记 Kind 判断”读的是同一来源。
- 这仍属 `internal/host` 只加常量的范围，不算扩大范围。

## 0.8 发现核对

| 编号 | 0.9 处理 | 核对（HEAD） | 结论 |
|---|---|---|---|
| R8G-1 PreToolUse 门 | `:252` 传 `SetCallRewriter`（runtime 的方法）与 `Translator`；时序图 `:470`；web 前端测试 `:876`、端到端 `:888`、反向验证 `:893` | 宿主装门条件 `session.go:321-322`；chat 传法 `chat.go:293`；设计写法与之一致 | 闭合（`:562` 列表漏 PreToolUse，见 R9G-3） |
| R8G-2 `Run` 返回值 | `:544-550` 三类：被接管、自己发起关闭的 nil/Canceled、其余 | 被接管 `loop.go:362-367`；自己关闭的 `cancel(nil)` 在 `close.go:103`；分类与代码一致 | 部分闭合：“其余”一支缺 `Session.Close`，`wiring.Session.Close` 的错误未写，见 R9G-1 |
| R8G-3 ledger | 修订记录写“新建” | `df2bac53` 上 ledger 未变 | 待核（不在本轮范围），见 R9G-4 |
| R8G-4 小处事实 | `asker.go:49-89`；`KindWeb` 与注释列入代码组织；原型改为“进入计划前同步” | `Option` 在 `asker.go:49`、`Question` 在 `:61-89`；`open_options.go:89` 注释仍是 “chat” 或 “acp”，0.9 已列为改动 | 闭合（原型同步仍待做，进入计划前完成） |
| R8G-5 名称一致 | D7 改“五类”（`:904`）；`ReturnSteers` 改走 `notice`（`steer_returned`，`:540`）；删去 `not_accepted`；`:276` 改“已含” | 流事件清单 `:379-384` 含 notice；`steer_returned` 是现有 `NoticeKind`（`frontend.go:82`），chat 前端也自己发它（`chat_turn.go:214-223`），用法一致 | 闭合（`:880` 漏改，见 R9G-3） |
| R8G-6 行号与依赖方向 | `session.go:247`、`open_options.go:62`、`chat.go:258-294`；依赖方向补 `pkg/agentcore/tools`、`internal/hooks`、`internal/i18n` | 行号逐一对上；host 确实 import hooks 与 i18n（`hooks_gate.go:9-10`） | 闭合 |
| R8G-7 claim 锁释放日志 | 未改（`:838` 仍写可接受） | 既有代码，不在本项范围 | 维持建议，另开 host issue |

## 0.9 新增内容的规范面

- 分层与代码组织（GR108、SR2004）：
  - `internal/host` 只加常量与注释，不改宿主语义；
  - `internal/cli` 的抽取留在命令装配层，与 chat、acp 由 cli 组装的现状一致；
  - `internal/web` 的禁止清单与依赖方向不变。
  - 合规；边界与基线见 R9G-2，常量位置见 R9G-5。
- GR109：
  - 输入独占锁拿不到时返回 409 `input_busy`，文字留在输入框，不吞；
  - `ReturnSteers` 的文字在没有页面时保留到有页面取走或下次发送（`:540`、`:392`），不丢；
  - 广播队列满时断开慢连接（`:249`）。丢的只是进程内增量，落库内容靠 `entries` 补齐，待答项与退回文字在重连时重发；写入失败类 Notice 另写日志（`:556`），不依赖流。
  - `cwd_missing`（`:497`）返回 409 并提示，不静默。
  - `InputSource` 满了返回 429 `queue_full`（`:502`）。
  - 缺口只有 R9G-1。
- SR1103：0.9 改了输入路径、`host.Open` 选项、续接组装与 `Run` 收尾，属于语义变化，版本递增正确。修订记录有版本、日期、修改人与逐条处理，并记录了用户的决定与原话。ledger 的说法见 R9G-4。
- review budget 与 Gate（SR1108、planning-core-rigorous）：
  - `:36` 写明第 2 轮两轴 BLOCKED、用户批准第 3 轮、仍有 `CORE_BLOCKING` 时停下交用户，符合“每次批准只放行一轮”；
  - `:37` 与 `:922` 未同步，见 R9G-3。
- SR1403/SR1405/SR1410：
  - 输入锁是用户定的、拒绝而不排队的最小方案；
  - 空闲释放现查任务管理器，不另建计数；
  - InputSource 设上限 20、不做配置键；
  - 没有新增无证据的抽象。续接共用函数是为了避免 chat 与 web 分叉（同一段逻辑的第二个使用方），有证据。
- GR104：`internal/cli/run.go` 现为 704 行，抽出函数后只会变短；host 只加常量。
- SR1301：
  - 鉴权：已核对，token、Host、Origin 不变；
  - 注入：已核对，未变；
  - 秘密：已核对，未变；
  - 入参校验：已核对，新增 `cwd_missing`、`input_busy` 与 `queue_full` 的校验；
  - 资源归属：已核对，PreToolUse 门已补（R8G-1），输入锁按会话分开。
- LR001：设计与本报告都没有本机绝对路径。

## 覆盖缺口与限制

- 只读评审，没有运行测试，代码事实以 `df2bac53` 的源码为准。
- R9G-1 的“等不到 `Done`”是读 `loop.go` 的注释与分支得出的，没有用测试复现。
- 未变章节（界面、数据、接口的大部分）沿用 r08 结论。
- ledger 不在本轮范围（R9G-4）。
- 逐项接口的可执行性、输入锁的时序细节由 spec 轴评审。

## 结论

PASS（本轮没有 `CORE_BLOCKING`）。

- R8G-1 已闭合；R8G-4～R8G-6 已闭合；R8G-2 部分闭合，余下部分转为 R9G-1；R8G-3 待核；R8G-7 维持建议。
- CORE_CORRECTIVE 3 条，进入计划前修订：
  - R9G-1，user_visible_effect: true：“其余错误”一支要 `Session.Close`，`wiring.Session.Close` 的错误要记日志；
  - R9G-2：续接共用函数的边界，以及 chat 侧基线；
  - R9G-3：停止条件、会话循环与 Gate 的表述还停在 0.8。
- SUGGESTION 2 条（R9G-4、R9G-5）。
- standards 轴的最终结论还取决于 ledger 补齐（合同规定 open blocker 状态 unknown 时不得 PASS）。本报告的 PASS 只就设计正文而言。

## 剩余风险与后续

- R9G-1 带 `user_visible_effect: true`。按 ledger 2.2.0，两轴本轮若都没有 `CORE_BLOCKING`，可做一轮纠正确认轮（不需要批准）；也可以直接修订，在 Gate 按“未复核修订”披露。
- web 与 chat 传给 `host.Open` 的选项仍建议在计划评审中逐项对齐。时序图 `:470` 没有列 `Origin`（网页新建会话的 origin `web` 靠它）、`ApprovalMode`、`StopBackground`，chat 都传了（`chat.go:258-294`）。这一项属 spec 轴。
- 原型同步（R6G-12）在进入计划前完成；claim 锁释放日志（R8G-7）作为 host 的独立 issue 跟踪。

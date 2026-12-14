# suga web 设计 Draft 0.8 评审：standards（规范与结构）轴

## 评审目标与范围

- 评审对象：[suga web 设计](../../design/2026-12-11-suga-web-design.md)，Draft 0.8，提交 `0ab884f5`
- 轮次：scope-reset 后第 2 轮（闭合轮）；上一轮 [r07-standards-review.md](r07-standards-review.md)（0.7，`0465fc70`）
- 轴：Standards/Governance（文档合同、分层与包归属、最小充分、GR109 写路径、修订记录与 Gate）
- 排除项：界面视觉、前端与原型细节；逐项接口的可执行性（spec 轴）

## 输入与方法

- 思考模式：`RIGOROUS`；只读评审，不改设计；只对五类问题标 `CORE_BLOCKING`，不重开用户已决定事项
- 规范来源：`idevstd load --task review --thinking-mode rigorous`，FULL，19 个资源，payload 哈希已核对
- 方法：
  - 读 0.8 全文与 `git diff 0465fc70..0ab884f5 -- <subject>`；按 R7G-1..11 逐条回到 HEAD 代码核对；
  - `idevstd script validate_document --kind design`：`ok: true, errors: []`；
  - 核对过的代码：`internal/wiring/{session,runtime_options,runtime_methods}.go`、`internal/host/{loop,close,inbox,session,open_options,frontend,register,steer,layering_test}.go`、`internal/cli/{session_dir_test,chat,agent_flag,trace}.go`、`internal/chat/chat.go`、`internal/personal/traceweb.go`、`pkg/agentcore/tools/asker.go`；二期设计 [2026-12-14-session-host-core-phase2-design.md](../../design/2026-12-14-session-host-core-phase2-design.md)；`review-ledger.json`

## 验收标准

SR1103、SR1108/SR1408、SR1409、SR1403/SR1405/SR1410、GR104/GR107–GR110、SR2002–SR2004、SR1301、LR001、评审报告合同与 Review Candidate Loop；R7G-1..11 逐条闭合。

## 总体判断

- R7G-1（唯一的阻断项）已由二期在代码里解决，0.8 改用 `wiring.OpenSession(SessionSpec{Dir})`，有多目录并行测试作证，闭合。
- R7G-2～R7G-4 三条更正都已落实；Notice 处理表与代码里的 20 种 Notice 一一对上。
- 新发现一条阻断：0.8 列出的 `host.Open` 选项没有 `SetCallRewriter`。按文实施时 PreToolUse 门不会装上，用户配置的拦截 hook 在网页会话里失效（R8G-1）。二期设计把这一项列为安全问题，0.8 的修订记录却记为“由二期解决”。
- 另有两条更正：`Session.Run` 返回值的分类与代码不符（R8G-2）；scope-reset 后没有新 ledger（R8G-3）。

## 发现

### R8G-1 [HIGH] CORE_BLOCKING（BUG）：网页会话不装 PreToolUse 门，用户的拦截 hook 在网页里失效

- 证据：
  - 宿主只在前端提供 `SetCallRewriter` 时安装 PreToolUse 门：`internal/host/session.go:321-322`（`if gate := sugahooks.GateOf(o.Hooks); gate != nil && o.SetCallRewriter != nil`）；`internal/host/open_options.go:122-125` 写明 “nil installs no gate”。
  - chat 显式传它：`internal/cli/chat.go:144`（`SetCallRewriter: runtime.SetCallRewriter`）、`internal/chat/chat.go:293`。
  - 它是 `Runtime` 的方法（`internal/wiring/runtime_methods.go:93`），不在 `wiring.Session` 的字段里（`internal/wiring/session.go:25-41`）。所以设计 `:250` 说的“返回的 `wiring.Session` ……web 原样交给 `host.Open`”带不过去。
  - 设计 `:464` 逐项列出 web 的 `host.Open` 选项：Kind、Dir、Register、HoldLock、Claim、Interactive、Hooks、Tasks、TaskWake、Idle、Asker、CanAsk、Frontend。其中没有 `SetCallRewriter`，也没有 `Translator`（拒绝文案用它，`session.go:322`）。
  - `:547` 列宿主提供的 hooks 时写的是 “UserPromptSubmit、PostToolUse、Stop 与 Stop 等待”，没有 PreToolUse。测试与反向验证（`:861-878`）也没有网页会话的 PreToolUse 用例。
  - 二期设计 `:35` 把这一项定为“新前端里用户的拦截规则失效（安全）”，`:295` 写明装配条件仍是“提供 `SetCallRewriter`”。0.8 修订记录（`:19`）却把 R7S-2 记为“由二期解决”。
- 必要性：
  - core_acceptance：网页会话的 runtime 与 chat 同一组装，hooks 全开（`:250`、`:820`；能力矩阵 web 一列含 hooks）。
  - necessary_causal_chain：照 `:464` 实施 → `SetCallRewriter` 为 nil → 宿主不装门 → 用户配置了一个拒绝 `rm -rf` 的 PreToolUse hook。这条拦截在终端 chat 里生效，在网页会话里不生效，工具照常执行。
  - minimal_owner：设计 `:464` 的选项列表与测试一节。
  - deletion_alternative：FAIL（这里缺的是一个必要的连线，没有可删的机制）。
  - scope_effect：无新增 Module、Interface、Schema、state 或 authority；只多传一个已有选项。
- 建议：
  - `:464` 与 `:250` 写明 `SetCallRewriter: sess.Runtime.SetCallRewriter`、`Translator` 与 chat 一样传入；
  - `:547` 的 hooks 列表补上 PreToolUse；
  - 宿主接入测试加一条“PreToolUse deny 在网页会话里拒绝调用，trace 有 hook 事件”；
  - 反向验证加“不传 `SetCallRewriter`，该用例失败”。

### R8G-2 [MEDIUM] CORE_CORRECTIVE：`Session.Run` 返回值的分类与代码不符（GR109）

- user_visible_effect: true
- 证据：
  - 设计 `:535`：“返回 nil 是正常结束（关闭、空闲释放、被接管）；返回错误时……推 `notice`（错误文本）……会话头回到 `host=none`”。
  - 代码中，被接管时 `Run` 返回 `*TakenOverError`，不是 nil：`internal/host/loop.go:213-215`（文档注释）、`:314-317`、`:362-367`。
  - web 自己发起 `Session.Close`（空闲释放、`suga web` 退出）时，`closeNow` 最后 `s.cancel(nil)`（`internal/host/close.go:103`）。这时如果 `Run` 正在 `inbox.Next` 里等，会返回 `ctx.Err()`（`internal/host/inbox.go:269`），再经 `endErr` 原样返回 `context.Canceled`（`loop.go:314-317`）。它和网页 InputSource 报错后走 `LoopQuit`、返回 nil 这条路径谁先到不确定。
- 后果：按 `:535` 实施时，被接管会落进“错误”分支：页面收到一条错误 notice，会话头写“回到 `host=none`”。这与 `:249`、`:569` 规定的“这个会话已由 pid N 接管、输入框切回投递模式”冲突。正常的空闲释放和退出也可能写出错误日志。
- 建议：`:535` 按代码分四类写：
  - nil：正常结束；
  - `errors.As(err, *TakenOverError)`：走“接到网页”第 5 条；
  - web 自己发起 Close 之后的 `context.Canceled`：正常结束；
  - 其余：写日志、推 notice、关闭。
  
  同时写明 `wiring.Session.Close` 的错误要记日志（GR109）。测试加一条“被接管后页面收到接管提示而非错误”。

### R8G-3 [MEDIUM] CORE_CORRECTIVE：scope-reset 后没有新建 ledger，现存 ledger 仍是 0.2 的 PASS

- user_visible_effect: false
- 证据：
  - 设计 `:36` 写“按 scope-reset 新开 ledger 从第 1 轮计”。
  - 仓库里的 `docs/review/2026-12-11-suga-web/review-ledger.json` 仍是 schema 2.2.0、candidate `a35e94ae`、`document_revision` 0.2、`status: PASS`，只有 0.2 时期的两轮 receipt。最后一次改它是 `d231e900`（12-11）以及之后的占位符替换。0.7 第 1 轮（`0575face`）没有写 ledger。
  - Review Candidate Loop 规定 Full subject 用固定的 `<axis>-review.md` 加 ledger，不新建按轮报告。本 subject 已有按轮文件 `r06-*`、`r07-*` 与本报告 `r08-*`（本报告按调用方指定的文件名写）。
  - 合同要求 axis、candidate、open blocker 状态任一 unknown 时不得 PASS。
- 后果：人工计划 Gate 读到的 ledger 写着“PASS”，指向的却是 0.2，与本轮实际状态（两轴第 1 轮 BLOCKED、第 2 轮待定）不符。
- 建议：进入人工计划 Gate 前按 scope-reset 新建 2.2.0 ledger，记录：
  - 第 1 轮：0.7，`0465fc70`，两轴 BLOCKED，`source_report` 指向 r07 报告；
  - 第 2 轮：0.8，`0ab884f5`，本轮两轴结论；
  - 旧 ledger 保留不回填，或按合同改名存档。

  按轮命名的报告文件在 ledger 或修订记录里注明是偏离并写理由，或改回固定的轴报告。

### R8G-4 [LOW] SUGGESTION：修订记录写 R7G-10、R7G-11 “采纳”，但没有全部落实

- `:180` 仍引用 `pkg/agentcore/tools/asker.go:26-44` 作为 `Question` 的位置；实际上 `Option` 在 `:49`，`Question` 在 `:61`。这一处上轮未穷尽。
- `KindWeb` 常量与 `internal/host/open_options.go:89` 注释（仍写 Kind 只有 “chat” 或 “acp”）的更新，文中没有提到。
- R6G-12 原型同步：`:907` 仍写“0.7 需同步”；原型最后一次提交是 `bb63fddb`（0.6），文中仍有“拒绝并说明”。
- 建议：落实这几处，或把修订记录改为“部分采纳”并列出剩余项。属于元数据修正，不递增版本（SR1103）。

### R8G-5 [LOW] SUGGESTION：流事件与处置名称前后不一致

- `:373` 说 `web_self` 会话加“五类”内存事件（delta、tool、turn、pending、notice），D7（`:889`）仍写“四类”。
- `:531` 的 `ReturnSteers` 用“流的 `returned` 事件”，但 `:373-378` 的事件清单里没有它。应写明它是 `notice`（`steer_returned`）还是新增一类。
- `:861` 的测试写“`not_accepted` 退回”，可是 `Disposition` 只有 started/queued/steered/returned/rejected（`internal/host/frontend.go:230-234`）。
- `:270`、`:865` 说“`internal/host/layering_test.go` 的禁止清单加上 `internal/web`”，二期已经加了（`internal/host/layering_test.go:19`）。应改为“已含”，免得计划里多出一项空任务。

### R8G-6 [LOW] SUGGESTION：行号漂移与依赖方向的小缺口

- 行号漂移：
  - `host.Open` 实际在 `internal/host/session.go:247`（文中 `:173` 写 `:225`）；
  - `OpenOptions` 在 `open_options.go:62`（文中写 `:60`）；
  - chat 的 `host.Open` 在 `internal/chat/chat.go:258`（文中 `:181` 写 `:268-297`）。
- 依赖方向（`:268`）：
  - web 漏了 `pkg/agentcore/tools`（`Question`、`ErrAskCancelled`）；
  - host 漏了二期新增的 `internal/hooks`、`internal/i18n`。
  
  不影响禁止清单，补全即可。

### R8G-7 [LOW] SUGGESTION：claim 锁释放不记日志，与 GR109 的最低要求不一致（既有代码，不在本项范围）

- `internal/host/register.go:99` 是 `_ = unlock()`。设计 `:823` 写明这处“不记日志，可接受”并给了理由。
- GR109 对 best-effort 路径要求“至少记录 Warn 日志”。这是宿主核心的既有代码，本项不改 host，不阻断。
- 建议：另开一个 issue 给 host，改成 `warnRelease`。

## 0.7 发现核对

| 编号 | 0.8 处理 | 核对（HEAD） | 结论 |
|---|---|---|---|
| R7G-1 OpenCLI 只取进程 cwd | 改用 `wiring.OpenSession(SessionSpec{Dir: cwd})`（`:250`、`:182`），`host.Open` 也传 `Dir`（`:464`）；测试 `:861`，反向验证 `:878` | `session.go:13-21,62-64,83-85`；`runtime_options.go:260-275,331`：调用方给的 Workspace/RuleCWD 优先，不再被覆盖；`session_dir_test.go:494` 起两个目录并行，shell 目录、审批规则、登记 cwd 各归各的；`open_options.go:78-81` 有 `Dir`。cli 只剩 `cwdcheck.go:148` 一处 `os.Chdir`，属终端续接，web 不经过 | 闭合 |
| R7G-2 timeline.go 重名 | 改名 `trace_timeline.go`，函数前缀 `TraceTimeline`；名词一节写明与 `BuildTimeline` 不同、不复用（`:87`、`:263`、`:392`） | `internal/personal` 下没有 `trace_timeline.go`，不冲突；仓库里没有 `TraceTimeline` 函数（只有一个测试名 `observe_test.go:285` 带这个前缀，不冲突） | 闭合 |
| R7G-3 Notice 出口与 GR109 | Notice 处理表（`:537-545`），`Run` 出错处理（`:535`），claim 锁说法更正（`:823`），`register_failed` 测试（`:863`） | 表中 4+15+1=20 种与 `frontend.go:80-129` 的 20 个 `NoticeKind` 一一对应，无遗漏；`Run` 返回值分类不准，见 R8G-2 | 闭合（新问题另记 R8G-2） |
| R7G-4 相对链接 | 修订记录与 AGENTS.md 已改为链接（`:18`、`:19`、`:125`） | 文中已没有写成代码格式的 `.md` 路径；validator 通过 | 闭合 |
| R7G-5 依赖方向与守卫 | 依赖方向写出 web 的直接依赖（`:268`）；守卫列表补全（`:194`）；web 守卫对 chat、wiring、cli 做 `go list -deps` 传递检查（`:270`） | 6 个 `layering_test.go` 与 `:194` 一致 | 采纳；小缺口见 R8G-6 |
| R7G-6 D13 依据 | D13 由二期落地，不再适用 | 二期设计已批准（状态 Approved 0.3），`loop.go:222` 有 `Run` | 不再适用 |
| R7G-7 TurnFront 重复 Notice | `TurnFront` 取消，Notice 走 `Frontend` | `LoopFront`（`loop.go:15-54`）没有 Notice | 闭合 |
| R7G-8 traceweb 的 HTTP 部分 | 删除 embed、`ServeTraceView`、`traceQueryFrom`，保留 `BuildTraceView*`（`:106`） | 删除对象 `traceweb.go:338,357` 和调用点 `cli/trace.go:164` 都已点名 | 闭合 |
| R7G-9 chat_session.go 放 cli 的理由 | 抽取取消，工厂在 cli 调 `wiring.OpenSession` | 与 chat（`cli/chat.go`）、acp（`cli/acp.go`）由 cli 组装的先例一致，SR2004 无偏离 | 不再适用 |
| R7G-10 小处事实 | GR110 改为 `RunWithArgs`（`:864`）；记录为“采纳” | `asker.go` 行号未改；KindWeb 未提 | 部分落实，见 R8G-4 |
| R7G-11 R6G-12/13 | `idle_release` 改为包内常量（`:251`） | R6G-13 闭合；R6G-12 原型仍待同步 | 部分落实，见 R8G-4 |

## 已核对、无问题

- SR1103：0.8 改了组装方式、循环接口、待答项与 follow-up 路径，属于语义变化，版本递增正确；摘要按 R7 编号列出处理方式。注意 R7S-2 的闭合说法见 R8G-1，“采纳”的范围见 R8G-4。
- SR1108/SR1408：思考模式 `RIGOROUS`，核心目标与 scope freeze 引用用户原话，review budget 与停止条件写明（`:36-37`）。0.8 没有扩大范围，反而删掉了 0.7 计划中对 host、chat 的改动（`:262`）。
- SR1409：暴露度 Full；`release.yml` 与 tag `v0.68.0` 可核实；新增本机 HTTP 监听，改变了安全边界。
- SR1403/SR1405/SR1410：web 只实现三个接口，不改 host 与 chat，不建跨进程总线，空闲释放用包内常量。这是最小充分方案，没有无证据的抽象。
- 人工 Gate：`:911` 写明批准只授权写计划、不授权实施，并写了第 2 轮仍有 `CORE_BLOCKING` 时停下交用户。Q5、Q6 仍待确认。
- 分层与代码组织（GR108、SR2004）：
  - 组装在 `internal/cli`：工厂调 `wiring.OpenSession` 并按目录 `setDispatch`（`agent_flag.go:125`，是 cli 的方法）。这和 chat、acp 由 cli 组装、wiring 只做装配的现状一致。
  - `internal/web` 不 import wiring、cli、chat、acpserver，web 与 acpserver 都是 `host.Frontend` 的实现，互不依赖。这与 acpserver 先例一致。
- GR104：web 拆成 `hosts.go`、`frontend.go`、`loop_front.go`、`input.go`、`pending.go`，文件规模没有风险；host 最大的非测试文件 `session.go` 468 行，本项不改。
- GR107/SR2003：`cli/web.go` 保持薄，`[session]` 是声明过的位置参数。GR110 用 `RunWithArgs` 做真实分发，阻塞命令用 ctx 退出。
- GR109：写路径清单（`:817`）、投递错误映射（`:436-447`）、打开失败映射（`:486-491`）、`TurnEnded` 把 `rep.Err` 转成流事件、Notice 写入失败类同时写日志并推送，都已写明；唯一的缺口见 R8G-2。
- SR1301：鉴权（token、Host、Origin）已核对；注入（DOMPurify、纯文本工具输出）已核对；秘密（token 不进日志与文件）已核对；入参校验（reply 必须属于 Options、cwd 必须是已存在的目录、mode 与长度）已核对；资源归属（会话锁、Claim、takeover）已核对。PreToolUse 门缺失见 R8G-1。
- SR2002：测试沿用 goutil `x/assert`。
- LR001：设计里没有本机绝对路径。

## 覆盖缺口与限制

- 只读评审，没有运行测试。代码事实以 HEAD 源码为准。
- `Run` 在外部 Close 时具体返回 nil 还是 `context.Canceled` 取决于时序，这一点是读代码得出的（R8G-2），没有用测试复现。
- 界面、前端与原型细节不在本轴范围。逐项接口的可执行性由 spec 轴评审。

## 结论

BLOCKED（1 条 CORE_BLOCKING：R8G-1）。

- R7G-1 已闭合；R7G-2～R7G-4 已闭合；建议项大部分采纳。
- R8G-1：网页会话的 `host.Open` 不传 `SetCallRewriter`，PreToolUse 拦截在网页里失效。修订只需要在选项列表里加一项，补一条测试和反向验证。
- 按设计 `:37`，第 2 轮仍有 `CORE_BLOCKING` 时停下交用户决定：
  - 再评一轮：防的是 PreToolUse 拦截在网页里失效；
  - 接受风险：在计划“风险”一节把 R8G-1 转为任务。
- CORE_CORRECTIVE 2 条（R8G-2，user_visible_effect: true；R8G-3），进入计划前修订。
- SUGGESTION 4 条（R8G-4～R8G-7）。

## 剩余风险与后续

- R8G-1 修订后，建议 spec 轴或计划评审核对 web 与 chat 传给 `host.Open` 的选项逐项对齐，包括 `ApprovalMode`、`Translator`、`SetCallRewriter`。
- 原型同步（R6G-12）在进入计划前完成。
- claim 锁释放日志（R8G-7）作为 host 的独立 issue 跟踪。

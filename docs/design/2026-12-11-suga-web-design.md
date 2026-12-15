<!-- template_id: design; template_version: 1.2.0 -->
# suga web 设计

> 状态：Approved 1.1（用户 2026-12-14：“批准设计 1.1，进入写实施计划阶段”；批准只授权编写实施计划，不授权实施）（评审 ledger：RISK_ACCEPTED，接受 R9S-1）
>
> 关联 issue：suga-lrqy（web）、suga-p5rx（会话浏览）；前置：suga-g7rp（宿主核心二期，已随 v0.68.0 完成）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-11 | Claude | 初稿：界面按三期完整设计，第一期实施会话浏览器、会话详情、时间线与向运行中会话投递消息 |
| 0.2 | 2026-12-11 | Claude | 第 1 轮两轴均 BLOCKED 后修订：<br>- 旧 trace 页面的时间线、上下文、分析、环境四个标签与深链逐项对照到新位置，作为 P1 验收（G-1、S-1）；<br>- 条目分页改为“回合定边界、seq 区间取”，store 加只读查询 `EntriesPage` 与存根长度访问器（S-2、S-5）；<br>- 拆出“P1 落地 / 界面已定、实施后置”清单，用量视图与主题、手机、英文等列入待确认（G-2）；<br>- dist 例外进 `.gitignore`，CI 重建后核对一致；Go 生成 golden fixture 给 vitest，替代 node DOM 测试（G-3、S-6、S-7）；<br>- 补三项目归属理由（G-4）；<br>- 投递：mode 用 `follow_up`/`steer`，服务端生成消息 ID，补错误映射与“来自 web”的判定（S-4）；<br>- 命令名改为 `suga inspect trace --web`，来源常量、cwd 归一、短名搜索、token 存储、摘要与费用口径、CSP、ScanDir 的清理行为按事实更正（S-3、S-8–S-13、G-5） |
| 0.3 | 2026-12-11 | Claude | 第 2 轮 PASS 后按其 8 条 CORE_CORRECTIVE 修订（未另行评审，Gate 披露）：<br>- 环境视图补 MCP 服务器，对照表补后台任务与启动它的 shell_exec 双向跳转（N-1、N-2）；<br>- `EntriesPage` 补“之前只剩无回合条目”的行为，时序图改用新接口（N-3）；<br>- 投递错误按 `ResolveScan` 的 `ErrRecordUnreadable`、`ErrQueueFull`、`delivery failed: invalid_request` 字符串映射（N-4）；<br>- fixture 规范化规则（N-5）；<br>- 新标签看纯文本改走前端路由（N-6）；<br>- token 存储的残余风险（N-7）；<br>- 时间线补 `approval_rule_persist`、`memory_write`、`memory_denied`、`memory_judge`（N-8） |
| 0.4 | 2026-12-11 | Claude | 按用户意见修订（未另行评审，Gate 披露）：<br>- 构建产物不进 git，照 gofer 忽略 `internal/webui/dist`、只放占位页，`make build`/`install` 与 release 先构建前端（更正：0.1 把“产物提交进仓库”记成用户决定，实为我的推荐项里的一条）；<br>- 只在进入具体会话时轮询，会话列表不轮询；<br>- 手机布局进 P1；<br>- Q1 全部项目、Q2 IBM Plex、Q3 其余后置；<br>- 加原型 [2026-12-11-suga-web-prototype.html](2026-12-11-suga-web-prototype.html) |
| 0.5 | 2026-12-11 | Claude | 按用户意见（“可以”，同意改流式）修订，未另行评审：会话详情的实时更新由轮询改为服务端推送的流（`GET /api/sessions/{id}/stream`，SSE 文本格式、fetch 读取）；服务端按会话检查新增并推送增量，断线按游标续传；P2 在同一条流上加逐字输出与待答项事件 |
| 0.6 | 2026-12-12 | Claude | 按用户意见（“不分 2 期了，第一期就把 chat 加上”“工具、模型调用错误重点标注或单列”）修订：<br>- 不再分期，一期交付网页对话：`suga web` 进程自己跑回合（原 P3 路线 C），新建、续接会话，逐字显示思考与正文，网页回答审批与记忆确认，停止回合（原 P2 的界面）；0.5 列的“提问”待答项经核实不存在，删除；<br>- 原 P2 的“chat 进程内起 HTTP”（路线 B）取消：终端已开着的会话，网页仍只投递消息，另可“接到网页”（经 v0.66.0 的 takeover 请求让终端 chat 退出）；<br>- 网页跑的会话照 chat 登记进程记录、起会话 socket，`suga send`、gofer 投递与终端 `--resume` 的唯一性检查照常生效；<br>- 新增“问题”视图与错误标注：工具失败、模型调用失败与重试、拒绝、中断单列，会话列表与时间线、分析视图重点标出；<br>- 一个 `suga web` 进程跑多个网页会话：登记文件放宽为 `<pid>.<n>.json`、共用 socket 按 `session_id` 分发（D10）；`claimSession` 下沉到 `internal/personal` 供两种宿主共用；<br>- 待答项回答沿用 chat 的 `tools.Asker` 回答行语义（D11）；<br>- 暴露度仍为 Full，范围扩大后重新评审 |
| 0.7 | 2026-12-14 | Claude | 宿主核心（suga v0.67.0，[宿主核心计划](../plans/2026-12-12-session-host-core-plan.md)）完成后按用户“基于 host 重写”修订；界面不变，后端改为 web 前端接 `internal/host`：<br>- 网页会话经 `host.Open`（Kind `web`、登记槽、持锁、唯一性检查、hooks、空闲整理、任务唤醒），`internal/webhost` 取消，web 前端实现 `host.Frontend`（R6S-2、R6G-5）；<br>- 待答项直接用 `tools.Question` 的 Kind、Options、Args、CallID，删除“拒绝并说明”（R6S-1、R6G-2、R6G-3）；<br>- 进程登记沿用宿主核心的多槽方案，D10 改写（R6S-3、R6S-4、R6S-5、R6G-7）；<br>- 新增 D13：chat 回合驱动里的非界面部分（hooks、held 消息、标题、Stop 判定、结算、空闲计时）下沉为 `host.Session.RunTurn`，chat 与 web 共用；<br>- 会话运行时由 `internal/cli` 用 `wiring.OpenCLI` 组装、经 `web.Deps` 注入（R6S-6、R6G-1）；<br>- 宿主取值按登记 Kind 判断，`batch` 改为“打开时发现会话锁被占”（R6S-12）；新装环境首个会话（R6S-14）；空闲释放不在后台任务运行时进行（R6S-13）；<br>- 会话列表取消 5s 轮询，琥珀点改由已打开会话的流带出（R6G-8）；问题计数口径统一并写明与 `AnalyzeTrace` 的关系（R6S-7、R6G-10）；错误文本与模型错误字段按实有字段描述（R6S-8）；origin `web` 进入 `session list` 默认（R6S-9）；<br>- GR109 写路径与反向验证补全（R6G-9） |
| 0.8 | 2026-12-14 | Claude | 宿主核心二期（suga v0.68.0，[计划](../plans/2026-12-14-session-host-core-phase2-plan.md)）完成后按实际接口修订，界面不变：<br>- D13 由二期落地为整个会话循环 `host.Session.Run(LoopFront)`（不是 0.7 预想的单回合 `RunTurn`）；web 前端实现 `Frontend`、`LoopFront`、`InputSource` 三个接口，新增“web 前端的循环回调”对照表；Q4 随二期批准关闭；<br>- 运行时组装改用 `wiring.OpenSession(SessionSpec{Dir: cwd})`：每个网页会话按自己的 cwd 组装审批规则、目录外边界、项目规则、hook 目录与 agent 定义，同一进程多个目录的会话互不影响（二期 T08 已验收）；取消 0.7 的 `internal/cli/chat_session.go` 抽取；<br>- 回合中的 `follow_up` 排队改走 `LoopFront.TakeFollowUp`/`FollowUps`，计入 `State.Queue`；空闲发送仍经网页 InputSource；<br>- 待答项：`CanAsk` 在网页会话托管期间恒为 true，重连时按 `State.Waiting` 重发；`Question.ID` 为会话内 `q-<n>`；<br>- 时间线的 `turn_input` 按真实来源（keyboard/send/task/followup/stop_hook）显示；<br>- `internal/host`、`internal/chat` 不再列为本项改动；测试与反向验证随之改写；<br>- 闭合 0.7 第 1 轮：R7S-1/R7G-1（`SessionSpec.Dir`）、R7S-2（PreToolUse 进宿主）、R7S-3（State、`Question.ID`、提问经宿主）、R7S-5（`Session.Run` 负责 Start、busy、Stop 等待、退出收尾；web 实现 `ExitHooks`）由二期解决；R7S-4、R7S-8 `Submit` 五种处置的映射，`returned` 不回填输入框；R7S-6、R7S-7、R7G-6、R7G-7、R7G-9 因 D13 与组装已由二期完成而不再适用；R7S-9 rule_persist 条件与空 `Reply`；R7S-10 run 拿不到锁列为已知行为；R7S-11 同会话打开单飞；R7G-2 网页时间线改名 `trace_timeline.go`；R7G-3 Notice 处理表与 `Run` 出错的处理；R7G-4 相对链接；建议项 R7S-12–15、R7G-5、R7G-8、R7G-10、R7G-11 采纳 |
| 0.9 | 2026-12-14 | Claude | 0.8 第 2 轮（[spec](../review/2026-12-11-suga-web/r08-spec-review.md)、[standards](../review/2026-12-11-suga-web/r08-standards-review.md)）两轴 BLOCKED 后修订，用户 2026-12-14 选择再评一轮（“可以，输入独占锁，另外的提示输入中拒绝掉”）：<br>- 输入独占锁（R8S-1，用户定）：网页会话的提交与回合收尾窗口共用一把锁，拿不到即拒绝（409 `input_busy`，提示“正在处理上一条输入”），不排队、不吞；<br>- `host.Open` 补 `SetCallRewriter`、`Translator`，PreToolUse 门在网页会话生效（R8S-2、R8G-1）；<br>- 续接时照 chat 沿用会话的模型与 agent（`resumeAgent`、`SessionModelReference`），抽为 chat 与 web 共用的函数（R8S-3）；<br>- `Session.Run` 返回值按被接管、自己发起的关闭、其他错误分类（R8S-4、R8G-2）；<br>- 重连重发全部未结束待答项与最近一次退回的文字（R8S-5、R8S-8）；空闲释放现查任务管理器，并先标“释放中”（R8S-6、R8S-11）；InputSource 有界不阻塞（R8S-7）；`Setup` 经 `BeforeClaim`（R8S-9）；会话用服务级 ctx（R8S-10）；<br>- 细节：`Intercept` 返回值、`queued` 当前不出现、`ExitStep` 关 InputSource、广播不阻塞、cwd 不存在返回 409、`KindWeb` 与注释作为 `internal/host` 唯一改动（R8S-11、R8G-4）；流事件与处置名统一、行号与依赖方向更正（R8G-5、R8G-6）；新建 review ledger（R8G-3） |
| 1.0 | 2026-12-14 | Claude | 第 3 轮（[spec](../review/2026-12-11-suga-web/r09-spec-review.md) BLOCKED、[standards](../review/2026-12-11-suga-web/r09-standards-review.md) PASS）后，用户选择接受 R9S-1 的风险、不评第 4 轮（“1”），按报告建议修订（未复核）：<br>- 输入独占锁改为短锁加 `wrapping`/`closed` 状态，写明锁顺序，补卡死用例（R9S-1）；<br>- `Run` 返回后一律先 `Session.Close`，`wiring.Session.Close` 出错记日志（R9S-2、R9G-1）；<br>- 续接只抽沿用模型、`applyAgent`、`setDispatch` 三步，`guardResumeCwd` 留在 chat，补 chat 基线（R9S-4、R9G-2）；<br>- `host.Open` 补 `Origin`、`ApprovalMode`、`StopBackground`（R9S-5）；<br>- 与输入锁矛盾的测试改写（R9S-3）；停止条件、Gate、hooks 列表、layering 表述更新（R9G-3）；<br>- 建议项：`ExitCounts` 计入未读行、`cwd_missing` 预检、释放的 Close 在表锁外、`KindWeb` 定义在 `personal/process`、依赖补 `pkg/agentcore/tasks`（R9S-6、R9G-5）；评审报告按轮命名（r07/r08/r09），因 scope-reset 后每轮两轴各一份、保留历史便于 ledger 引用（R9G-4） |
| 1.1 | 2026-12-14 | Claude | 按用户意见（“suga 也可以调整下不一定要使用 gofer 一样的，选最优最合适的”）把前端栈从 Vue 3 改为与 xhen 网页同栈的 React 19 + Tailwind v4 + shadcn/ui（Base UI）+ TanStack + Streamdown（D2 改写，含理由与备选）；markdown 渲染与安全一节随之由 marked + DOMPurify 改为 Streamdown 的流式渲染与 harden 选项；视觉方向、界面、后端不变。用户指示的修订，未另行评审（Gate 披露） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：
  - 在浏览器里按项目浏览 suga 的历史会话，完整查看每个会话，长内容按需加载；
  - 能看关键时间线，工具与模型调用的错误单列、重点标出；
  - 能在网页里对话：新建或续接会话、逐字看到思考与回复、回答审批与记忆确认、停止回合；
  - 终端已开着的会话，能从网页投递消息，或把它接到网页上继续。
- 界面范围：用户 2026-12-11 原话“UI 设计按最全的来，落地可以先做一部分”。本文界面一节覆盖全部屏幕和组件。
- 实施范围（scope freeze）：用户 2026-12-12 原话“准备不分 2 期了，第一期就把 chat 加上，不然没多少使用价值”。一期交付浏览、查看、时间线与错误、网页对话、投递与接管；“落地与后置”表里列为后置的只定界面不实施。
- 暴露度：Full。
  - suga 是公开 GitHub 仓库，有 `release.yml` 发布流水线与 `v0.x` tag（最新 `v0.68.0`）。
  - 本项新增本机 HTTP 监听，网页能发起回合、执行工具并回答审批，改变安全边界（SR1409：改变安全边界的候选走 Full）。
- review budget：0.7 换了后端方案，按 scope-reset 新开 ledger 从第 1 轮计；第 1 轮（0.7，[spec](../review/2026-12-11-suga-web/r07-spec-review.md)、[standards](../review/2026-12-11-suga-web/r07-standards-review.md)）两轴 BLOCKED，其 CORE_BLOCKING 由宿主核心二期（v0.68.0）解决、0.8 逐条闭合。第 2 轮（0.8）两轴 BLOCKED，用户 2026-12-14 批准第 3 轮；对 0.9 做第 3 轮两轴评审，仍有 `CORE_BLOCKING` 时停下交用户。
- 停止条件：第 2 轮起仍有 `CORE_BLOCKING` 时停下交给用户，每多评一轮需用户批准。第 3 轮（0.9）standards PASS、spec 余 R9S-1，用户 2026-12-14 选择接受风险（“1”），不评第 4 轮；1.0 按 R9S-1 的建议修订，为未复核修订（见 Gate）。

## 背景与目标

suga 目前有三种查看会话的方式，都不方便回看历史：

- 终端 chat 只能看当前会话；
- `suga session list` 只有文字列表；
- `suga inspect trace --web` 一次只能开一个会话，页面是单 HTML 加原生 JS，有时间线、上下文、分析、本机环境四个标签。

用户先后提出两项需求：

- `suga-lrqy`（2026-10-14）：在网页里与 agent 交互。10-30 暂停，原因是“做简单了没用，复杂了要很多工作”。
- `suga-p5rx`（2026-12-10）：
  - 按项目浏览历史会话；
  - 完整查看会话内容，长内容先显示部分，点开再拉全文；
  - 显示关键时间线。

12-11 用户恢复 `suga-lrqy` 并定了方向：

- 会话浏览器加输入框；
- 前端用 React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui（Base UI 底座），与 xhen 网页同栈（D2）；
- 新增 `suga web` 子命令，`inspect trace --web` 的页面并进来。

12-12 用户改为不分期：网页对话一期就做；并要求 trace 分析把工具、模型调用的错误重点标注或单列。

用户可见结果（一期完成时）：

1. 运行 `suga web`，浏览器打开本机页面，左侧按项目列出全部会话，可以搜索；有错误的会话带错误数。
2. 点开一个会话，看到每轮的用户消息、回复、思考、工具调用。超过一屏的内容折叠，点“展开全文”再从服务端拉取。失败的工具调用、模型调用在对话里标红并显示错误摘要。
3. 切到“时间线”，看到回合、模型调用、工具、审批等待、子 agent、后台任务、压缩、空闲整理、hook、插话、错误，按时间排列。切到“问题”，按类别列出本会话的全部错误：工具失败、模型调用失败与重试、拒绝、中断，点一条定位到时间线与检查器。现有 `inspect trace --web` 页面的四个标签都能在新页面找到对应位置（见“旧页面对照”）。
4. 在网页里对话：
   - “新会话”选目录、模型、审批档位后发出第一条消息；
   - 没有终端在跑的历史会话，直接在输入框续接；
   - 回复与思考逐字出现，工具行实时变为完成；
   - 需要审批或记忆确认时，输入框上方出现卡片，在网页上回答；
   - 回合进行中可以插话或停止。
5. 终端 chat 正开着的会话：输入框照 `suga send` 投递消息或插话，审批仍在终端；页面另有“接到网页”，让终端 chat 退出后由网页继续。
6. `suga inspect trace --web <id>` 改为打开新页面的时间线。旧的单 HTML 页面删除。

## 名词

- 会话浏览器：页面左栏，按项目（工作目录）分组的会话列表。
- 会话详情：页面中栏，一个会话的对话、时间线、用量、环境四个视图。
- 检查器：页面右栏。选中一条工具调用或事件时显示参数、结果全文和原始记录。
- 存根（stub）：库里只存前缀的长条目。正文在 `sessions/<id>/bodies.jsonl`，按 `body_ref` 读回。
- 投递：经会话 socket 把一条消息交给正在运行的 chat 进程，即 `suga send` 的语义。
- 网页会话：由 `suga web` 进程经 `host.Open` 托管的会话：持有会话锁、占一个登记槽（Kind `web`）、有自己的会话 socket，与 chat 一样占住这个会话。
- 宿主核心：`internal/host`（suga v0.68.0）。会话打开与关闭、登记与接管、输入合流与投递、会话循环与回合驱动、PreToolUse 门与审批提问、hooks、空闲整理、任务唤醒、State 快照都在这里。
- 前端：把宿主核心接到某种界面上的代码，实现 `host.Frontend`（Event、Notice、Ask、State）；由 `Session.Run` 驱动的前端另实现 `host.LoopFront`（循环回调）与 `host.InputSource`（输入行）。现有 chat（终端，经 `Session.Run`）、ACP（经 `Submit`/`TakeQueued`），本项新增 web（经 `Session.Run`）。
- 时间线（网页）：按事件归类的行（回合、模型调用、工具、审批等）。与现有 `internal/personal/timeline.go` 的 `BuildTimeline`（从条目推导“关键时刻”，供 `session_timeline` 工具、handoff 与 `suga inspect timeline` 用）不是一回事，两者不复用。
- 宿主（会话头的 `host` 字段）：当前托管这个会话的进程与前端种类。
- 待答项：经 `host.Frontend.Ask` 发出、需要人回答、回合会等着的 `tools.Question`：写工具审批、规则落盘追问、目录外访问、危险删除、回收站溢出、外部来源守卫、记忆写入确认，以及子 agent 经主会话发出的这些问题。
- 接到网页：请终端 chat 让出会话（takeover 请求），由网页会话接着跑。
- 问题：会话里的错误记录，包括 status 为 error 的工具与模型事件、模型请求重试、拒绝（denial）、工具中断。
- 路线 A/B/C：见 [docs/research/2026-10-14-web-same-session-research.md](../research/2026-10-14-web-same-session-research.md)。
  - A：网页只做第二输入面；
  - B：同一进程里有终端和网页两个前端；
  - C：网页自己跑回合。

## 范围与非目标

一期实施范围：

- 新子命令 `suga web`；
- 新包 `internal/web`：HTTP 服务、只读 API、投递 API、token 校验，以及 web 前端（实现 `host.Frontend`，管理本进程的网页会话）；
- 新包 `internal/webui`：嵌入前端构建产物；
- 前端工程 `web/`：React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui（Base UI 底座）；
- `suga inspect trace --web` 改为启动同一服务并打开时间线，能力与 `suga web` 完全相同（含网页对话），只是起始页不同；
- 删除 `internal/personal/traceweb.html` 与它的 node DOM 测试，改为 Go 生成 fixture、vitest 渲染检查（见“测试”）；`traceweb.go` 里的 HTTP 部分（`//go:embed`、`ServeTraceView`、`traceQueryFrom`）一并删除，领域包 `personal` 不再含 HTTP 代码，`BuildTraceView*` 保留；
- store 加两个只读查询：`EntriesPage`（按回合定边界的分页）与存根正文长度访问器；
- 时间线归类、问题列表与摘要计算放在 `internal/personal`，与 `AnalyzeTrace` 同处；
- store 加一个只读聚合：按会话统计错误数（会话列表用）；
- `store/session_origin.go` 加 `web`，`suga session list` 与 `suga -r` 的默认来源从 chat 扩为 chat 与 web；
- Makefile 加 `web` 目标；README（中英）与 `docs/usage/` 加用法。

非目标：

- 不做多用户、远程访问、部署、反向代理。只绑回环地址。
- 不恢复旧的自托管控制面（`suag-ha0z.6` 已删除归档），不做多节点控制台。
- 不在 chat 进程里起 HTTP（原路线 B 取消）：终端开着的会话，网页只投递或接过来，不与终端同时回答同一个待答项。
- 不改会话存储结构，不加迁移。
- 不改 `suga send`、socket 请求格式与进程登记格式；网页会话用宿主核心已有的登记槽、deliver、status、ping、takeover。
- 不改 gofer web 和 xhen。
- 不做 `suga web` 的守护进程或开机启动：它是前台进程，退出时停止其中的回合。

受影响项目：只有 suga。xhen 经 `pkg/sugasdk` 嵌入 suga，本项不改公开包（`tools.Question` 的结构化字段已随宿主核心发布）。

归属（[AGENTS.md](../../AGENTS.md) 三项目分工）：suga web 是 suga 自己会话的查看器和第二输入面，和终端 chat、`inspect trace` 同属“会话与回合、trace”这一块，所以归 suga。

- 它不是 xhen“与你本人对话的通道”：xhen 的主题会话经 sugasdk 嵌入 suga，xhen 若要网页界面，在 xhen 侧做。
- 它也不是 gofer 的注意力面：gofer 控制台管 job、工单与跟进，不读 suga 的会话内部。
- 网页对话、网页审批只作用于 suga 会话本身，与 chat、ACP 是同一层的宿主。

## 已确认事实与规范

现有 trace web：

- 命令是 `suga inspect trace --web`（顶层 `suga trace` 在 v0.38 移除）。`internal/personal/traceweb.go:19-20` 用 `//go:embed traceweb.html` 内嵌单页。路由 `/`、`/api/session`、`/api/env`（`:357-416`），只读，不区分 HTTP 方法。
- 页面有四个标签（`traceweb.html:64`）：时间线、上下文（每回合上下文组成条、模型调用输入/缓存/输出、回合输入、分段原文）、分析（完整 `TraceAnalysis`）、本机环境（与会话记录核对、工具 schema、skills、规则、hooks、记忆后端）；深链 `#tab=`、`#ev=`。
- 没有 token，也没有 Origin 检查。只要求监听地址是回环地址（`:359-365`）。`--addr` 默认 `127.0.0.1:0`（`internal/cli/trace.go:41`）。
- 增量拉取用 `since_seq`、`since_event`。按会话状态轮询：running 时每 5s，否则每 15s（`traceweb.html:76,504-521`）。
- 单条长文本上限 64KB（`traceweb.go:23-24`）。
- 渲染测试用 node 加最小 DOM（`traceweb_render_test.go`、`testdata/traceweb_check.js`），没装 node 时 Skip；CI 装了 node，这层“Go 数据 → 页面渲染”的契约检查一直在跑。

存储：

- 表结构在 `internal/personal/store/migrations/20261008-230000-create-core-store.sql`（`body_ref` 来自后续迁移 `20261019-120000-add-entry-body-ref.sql`）：
  - `sessions(id,title,cwd,status,last_turn_id,created_at,updated_at,meta_json)`
  - `turns`
  - `entries(session_id,seq,turn_id,type,json,body_ref)`
  - `events(id,session_id,turn_id,kind,name,status,started_at,duration_ms,ttft_ms,tokens…,error,attrs_json)`
- 项目归属只有 `sessions.cwd`，没有索引。`ListSessions` 全表按 `updated_at DESC` 读出（`store/sessions.go:82-100`）。`suga session list` 在内存里按目录过滤（`internal/cli/sessions.go:124-195`）。
- 子 agent 会话靠 meta 识别：`IsAgentSession`、`ParentSession`（`sessions.go:134-149`）。会话来源见 `store/session_origin.go:31`。
- 长内容：超过 1024 字节的 tool/assistant 条目正文外置到 `bodies.jsonl`。tool 存根留 120 字符预览，assistant 存根保留正文（`store/toolbody.go:20-65`）。`EntryFilter.NoHydrate` 只取存根，`HydrateEntries` 按需读回（`types.go:225-235`，`toolbody.go:523`）。`body_ref` 里的长度未导出。
- `ListEntries` 只能按 seq 升序加 `SinceSeq`/`Limit`/`TurnID` 取，没有向前翻页；handoff、compaction 条目没有 turn_id（`entries.go:213`）。
- 会话来源常量只有 chat、run、acp、agent、sdk（`store/session_origin.go:13-17`）；gofer 派发的 job 是 acp 或 run。
- `store.OpenReadOnly`（`store.go:274`）不建库、不迁移、不写入。

事件：

- kind 定义在 `store/types.go:56-153`：
  - model、tool、denial、turn、compaction、tool_search、turn_context、config、schedule、fold、context、context_cleared、hook、task、session、steer、add_dir、local_command、budget、undo、verify、nudge、output_schema、loop_guard、tool_interrupted。
- 审批没有独立的 kind，挂在 tool 事件的 attrs 上：approval、approval_rule、approval_scope、approval_wait_ms（`personal/trace.go:299-316`）。
- 子 agent：前台派发是 name=`agent` 的 tool 事件；后台是 `task` 事件且 `attrs.kind=agent`（`trace.go:433-443`）。
- 错误在各事件的 status/error 字段里，没有单独的 kind。

投递：

- 运行中的托管会话在 `$SUGA_HOME/run` 登记 Record：槽 0 为 `<pid>.json`，槽 n≥1 为 `<pid>.<n>.json`，各有自己的 socket（`process/slots.go:30-42`）；Record 带 `kind`（chat、acp）与可选 `slot`。`ScanDir` 加 `ResolveScan` 按会话 id 或短名找到登记（`process_client.go:76,343`）。
- `Send`（`process_client.go:130`）在 socket 上收发单个 JSON：deliver 请求带 session_id、text、from、mode（`follow_up`/`steer`）、id；单个请求上限 1MB；不在线返回 `ErrNotOnline`（`:208`），队列满返回 `ErrQueueFull`（`process.go:650`）。`--wait`、`--wait-processed` 的回执由宿主核心的投递状态机给出。
- 投递进来的输入经宿主核心合流进回合，正文带 `[来自 <from>]` 前缀，回合开始前发 `turn_input` 事件（含来源与合并条数）。
- 费用：model 事件的 `attrs.cost_usd` 已记录每次调用的费用，`inspect stats` 与 `AnalyzeTrace` 用同一口径（`analyze.go:450`）。

宿主核心（suga v0.68.0，`internal/host`；二期见 [计划](../plans/2026-12-14-session-host-core-phase2-plan.md)）：

- `host.Open`（`session.go:247`）按 `OpenOptions`（`open_options.go:62`）打开或续接会话：`Kind`、`Register`（占登记槽）、`HoldLock`（生命周期持会话锁）、`Claim`（续开唯一性检查）、`Takeover`、`Interactive`（续开时打“交互使用”标记）、`Hooks`、`Tasks`/`TaskWake`（任务唤醒）、`Idle`（空闲整理）、`TurnRunner`（每回合组装 runner，可选）、`Frontend`。
- 续开唯一性：另一存活进程持有时返回 `host.ClaimError`（原因 live_elsewhere、takeover_busy 等，`register.go:40-57`）；同一进程已持有时返回 `personal.ErrSessionHeldInProcess`（`hold.go:30`）。会话空闲时接受 takeover，回合中拒绝；被接管的会话 ctx 以 `host.TakenOverError` 结束（`register.go:66-74`）。
- `host.Frontend`（`frontend.go:18-29`）：`Event`（runner 事件原样转交、带 `MessageID`；以及 `turn_input`、`turn_end`）、`Notice`（种类加参数，文案由前端格式化）、`Ask`（`tools.Asker`，无人可答返回 `tools.ErrCannotAsk`）、`State`（Phase idle/turn/waiting/stop_wait、Waiting 的问题 ID 与 CallID、Queue、Tasks.Running、Session 的 ID/Model/Mode）。一个会话同一时刻只绑一个 Frontend。
- 输入：`Session.Submit`（插话或开始）、`Inbox.Next`（chat 的输入循环：键盘、投递、任务唤醒、Stop 等待合流）、`Inbox.TakeQueued`（ACP：投递排队到下一个 Prompt）。回合：`BeginTurn`/`BeginTurnOn` → `Turn.Run` → `Turn.End` → `SettleTurn`（`turn.go:115-377`，`steer.go:10-51`）。
- 会话循环（二期）：`Session.Run(front LoopFront)`（`loop.go:222`）取输入（`SetInput` 设的 InputSource、投递、任务唤醒、Stop 等待）并驱动回合（`run_turn.go`）：held 消息并入、UserPromptSubmit/PostToolUse/Stop hooks、首条消息命名、`lostReply`、空闲计时、结算回执、Stop 判定续跑都在宿主里；`LoopFront`（`loop.go:15-55`）是前端的回调点（BeforeRead、TakeFollowUp/FollowUps、InputError、Intercept、PrepareTurn、TurnStarted、TurnInputEnded、AfterAnswer、TurnEnded、AfterTurn、ReturnSteers）。chat 自 v0.68.0 只经它驱动，终端行为不变（二期 T01 基线、两平台全量 ptye2e）。
- PreToolUse 门与审批提问（二期）：`OpenOptions.Asker` 绑定的 `tools.BindableAsker` 由宿主转给 `Frontend.Ask`，每次提问先调 `OpenOptions.CanAsk`，false 时返回 `tools.ErrCannotAsk`；`Question.ID` 为会话内唯一的 `q-<n>`（`ask.go`）。`State`（`state.go`）带 Phase、`Waiting`（等待中问题的 ID、CallID）、Queue（含前端 follow-up 数）、Tasks、Session（ID、Title、Model、Mode、Cwd）；输入行到达会结束 Stop 等待。`NotifyQueue` 让前端在自己的队列变化时触发 State。
- `turn_input` 事件按真实来源记录：keyboard、send、task、followup、stop_hook（v0.68.0 起，原先后三类都记 followup）。
- 结构化问题：`tools.Question` 带 `ID`、`CallID`、`Kind`（tool_approval、rule_persist、outside_dir、danger、external_origin、trash_overflow、memory_write）、`Options`（每项 Reply、Label、Category：allow_once/allow_always/reject_once/reject_always/choice、Default）与 `Args`（`pkg/agentcore/tools/asker.go:49-89`）。出处用原解析函数解析回答行；“总是允许”之后另有一个 rule_persist 问题。`ErrAskCancelled` 在 `tools` 包。
- 现有前端：chat 用 `Session.Run`、生命周期持锁、hooks 与空闲整理全开（`internal/chat/chat.go:258-294`）；ACP 用 `Submit`/`TakeQueued`、空闲投递排队、不开 hooks 与空闲整理（`internal/acpserver/hosted.go:33-60`）。宿主核心设计的能力矩阵里 web 一列：持锁、登记槽、唯一性、投递、插话、hooks、空闲整理、空闲时任务唤醒开回合、续开打交互标记（[宿主核心设计](2026-12-12-session-host-core-design.md) “能力矩阵”）。
- 运行时组装（二期）：`wiring.OpenSession(ctx, SessionSpec{Dir, Options})`（`internal/wiring/session.go:47`）组装 chat 与 run 的会话，返回 `Session{Dir, Runtime, Hooks, Tasks, TaskWake, Idle, Models, Setup}`；`Dir` 非空时审批规则、目录外边界、项目规则与 hook 进程目录都取它，同一进程不同目录的会话互不影响（`internal/cli/session_dir_test.go`）。审批策略、规则持久化、记忆确认都经 runtime 的 `tools.BindableAsker` 提问。可派发的 agent 定义由 `internal/cli` 按目录加载（`agent_flag.go:125` `setDispatch`，写入各自的选项，不是进程级状态）。
- 逐字输出：`RunRequest.Emit` 只交给当次调用者，不落库，没有进程间事件总线。思考增量 `reasoning_delta` 已随 v0.66.1 发布。suga 没有向用户提问的工具。

错误记录：

- 工具：tool 事件 status 为 error，error 字段是错误文本；`AnalyzeTrace` 已按工具名统计 `ToolErrors`（`analyze.go:35,313`），shell 另有 `ShellFailures`（退出码非 0）。
- 模型：每次 provider 尝试记一条 model 事件，attrs 带 `attempt`、`streamed`、`retries`、`retry_wait_ms`、`retry_reason`，pool 降级时带 `fallback`（`observe.go:151-195`）；失败的尝试 status 为 error。`AnalyzeTrace` 汇总 `Retries`、`RetryWaitMs`、`FailedAttempts`（`analyze.go:86-108`）。
- 拒绝与中断：`denial`、`tool_interrupted` 两类事件。

其他：

- 命令注册：`internal/cli/root.go:64-80`。`internal/wiring` 负责组装。
- 现有分层守卫：`internal/decide`、`pkg/agentcore`、`pkg/chatui`、`codeintel`、`internal/host`、`internal/wiring` 的 `layering_test.go`。
- 参照项目 xhen（前端栈）：xhen 仓库的网页一期设计（2026-12-14） 的 W1 选 React 19 + TS + Vite + Tailwind v4 + shadcn/ui（Base UI）+ TanStack Router/Query + Streamdown + Lucide，原型（xhen 提交 e1abbf6、3d557e0）验证了三主题界面、流式 markdown 与对话卡片可行。suga 网页与 xhen 网页渲染的是同一种 suga 会话（工具调用、审批、逐字回复）。
- 参照项目 gofer（构建与嵌入方式）：前端源码在 `web/`（Vue 3 + Vite + TS + vue-router + marked + dompurify + lucide + @fontsource），构建到 `internal/webui/dist`，由 `internal/webui/embed.go` 的 `//go:embed all:dist` 嵌入。gofer 的 dist 被 git 忽略，仓库里只放 `placeholder.html`；`go install` 装出的 gofer 只有占位页（`gofer/README.md:86-89`）。
- suga 根 `.gitignore` 第 9 行是 `dist/`，已经会忽略 `internal/webui/dist`，与 gofer 做法一致。
- 适用规范：
  - SR1403、SR1405 / SR1405.1、SR1410（最小充分；不建跨进程事件总线）；
  - SR1409（暴露度）；
  - GR104（单文件 ≤1000 行）、GR107（入口薄）、GR108（装配只装配）、GR109（写路径不吞错误）、GR110（CLI 经真实分发测试）；
  - SR2002（测试断言）、SR2003（gcli 参数先声明再取值）、SR2004（CLI 结构参照 gofer/suga）。

## 总体方案

一期交付，`suga web` 一个进程同时做三件事：

| 能力 | 怎么做 | 用户能做的事 |
|---|---|---|
| 查看 | 只读句柄读库 | 浏览、搜索、完整查看会话、时间线、问题、上下文、分析、环境 |
| 网页对话 | web 前端经 `host.Open` 在本进程托管会话（原路线 C）；`Frontend.Event` 转成流事件，`Frontend.Ask` 转成待答项 | 新建、续接会话，逐字看思考与回复，回答待答项，插话，停止 |
| 投递与接管 | 会话 socket（原路线 A）；takeover 请求 | 终端开着的会话：投递消息或插话；接到网页继续 |

一个会话同一时刻只有一个宿主，由宿主核心的会话锁、登记槽与唯一性检查保证。网页打开一个会话时按它的宿主决定输入框的行为：

| 会话现状 | 输入框 | 逐字输出 | 待答项 |
|---|---|---|---|
| 没有宿主（历史会话） | “发送”即在 `suga web` 里开始跑，会话变成网页会话 | 有 | 网页回答 |
| 网页会话（本 `suga web` 进程在跑） | 回合中可插话、排队或停止 | 有 | 网页回答 |
| 终端 chat 开着 | 投递消息或插话；“接到网页” | 无，条目落库后推送 | 终端回答 |
| 另一个 `suga web` 进程在跑 | 同“终端 chat 开着”，经 socket 投递 | 无 | 由那个进程的页面回答 |
| ACP 会话开着（gofer 等拉起） | 投递消息，排队到它的下一个 prompt；不可接管到网页 | 无 | ACP 客户端回答 |
| 会话锁被未登记的进程占着（`suga run` 回合中） | 打开时才发现：发送返回“会话正被其他进程使用”，只看 | 无 | 不适用 |

接口按这张表设计：会话头的 `host` 字段说明宿主，前端据此切换输入框。`host` 按登记记录判断：没有记录为 `none`；记录的 pid 是本进程为 `web_self`；否则按 Kind 为 `chat`、`web_other`、`acp`。`suga run` 不登记，列表上显示为 `none`，发送时 `host.Open` 拿不到会话锁才知道（返回 409 `session_busy`）。

## 架构

```text
浏览器（React SPA，hash 路由）
   │  GET /assets/*（无需 token）
   │  /api/*（Authorization: Bearer <token>）
   ▼
suga web 进程
 ├─ internal/web
 │    ├── HTTP、DTO、流 ─────────────────────── store.OpenReadOnly：查看、时间线、问题
 │    ├── 投递、接管 ────────────────────────── process.ScanDir / Send（对其他进程的会话）
 │    └── web 前端（hosts.go、frontend.go）
 │          └── 每个网页会话：host.Open(Kind web, Register, HoldLock, Claim, Interactive, Hooks, Tasks, Idle, Frontend)
 │                ├── 会话循环：Session.Run(web LoopFront)（D13，与 chat 同一循环）
 │                ├── 输入：空闲时 HTTP 发送 → 网页 InputSource；回合中 steer → Session.Submit，follow_up → LoopFront.TakeFollowUp
 │                ├── Frontend.Event → 进程内广播 → 流（delta、tool、turn_input、turn_end）
 │                ├── Frontend.Ask → 待答项 → 等 HTTP 回答
 │                └── Frontend.State → 流的 session 事件（阶段、等待、队列、后台任务）
 └─ web.Deps（internal/cli 注入）：只读 store、进程目录、环境加载、OpenSession 工厂（wiring.OpenSession，Dir = 会话 cwd）
```

- 读写分工：查看走只读句柄；网页会话的写入全部经 Runner 与宿主核心（会话锁、回合锁、存储锁三层），网页不直写 store。
- 广播不阻塞：`Frontend.Event` 在回合的 runner goroutine 里同步调用，web 前端向各流的发送队列非阻塞写入，队列满的慢连接断开（页面重连后靠 `entries` 补齐），不拖慢回合。
- 广播只在进程内：一个网页会话只绑一个 `host.Frontend`（web 前端），由它把事件分发给打开该会话的全部流，同一会话开多个标签都能收到；不跨进程。
- 网页会话的登记、socket、deliver/status/ping/takeover 全部由宿主核心提供：`suga ps`、`suga send`、gofer 投递、终端 `--resume` 的拒绝与 `--takeover` 对网页会话同样有效。被接管时会话 ctx 以 `TakenOverError` 结束，web 前端关闭该会话（同 ACP 的 `watchTakeover`），页面显示“这个会话已被 pid N 接管”。
- 运行时组装：每个网页会话一套 runtime，由 `internal/cli` 经 `web.Deps.OpenSession` 工厂调用 `wiring.OpenSession(SessionSpec{Dir: cwd, Options})` 组装（`Options` 与 `suga chat` 同为 ChatMode，带模型与审批档位），与 chat 同一组装与审批策略（D11）。`Dir` 取会话 cwd，审批规则、目录外边界、项目规则、hook 进程目录随会话走；工厂另按 cwd 加载可派发的 agent 定义（同 chat 的 `setDispatch`）。返回的 `wiring.Session` 带 hooks、任务管理器与唤醒、空闲设置、模型列表与 `Setup`，web 交给 `host.Open`；`Setup` 在 `BeforeClaim` 里以 `Setup(ctx, info.SessionID)` 调用，续接会话之前加的目录随之生效（网页会话的 cwd 固定为会话 cwd，不调 `AdoptSessionCwd`）。`host.Open` 另传 `Origin`、`ApprovalMode`、`StopBackground`（与 chat 同，`chat/chat.go:282`）、`Asker`（runtime 的 `BindableAsker`）、`CanAsk`、`SetCallRewriter`（runtime 的方法，宿主据此装 PreToolUse 门，不传则用户配置的 PreToolUse 拦截不生效）与 `Translator`，与 chat 同（`chat/chat.go:293`）。
- 续接沿用（R8S-3、R9S-4）：续接历史会话时，工厂先读会话的模型（`SessionModelReference`，网页未显式选模型时），再 `applyAgent`/`resumeAgent` 与 `setDispatch`（workspace 取会话 cwd）。只把这三步从 `runPersonalWithOptions`（`internal/cli/run.go:170-215`）抽成以 workspace 为参数的共用函数；中间的 `guardResumeCwd`（`run.go:190-205`，终端续接时检查并切换进程目录）留在 chat 一侧，web 不调用，也不切进程目录。带 agent 的会话（如只读、工具白名单）续接后工具集与原来相同。
- ctx：网页会话的 `wiring.OpenSession`、`host.Open` 与 `Session.Run` 用 web 服务级的长生命周期 ctx，不用 HTTP 请求的 ctx，也不直接挂在 SIGINT 上；退出时由 web 前端对每个会话显式 `Close`、等 `Done`（见“网页对话”第 5 条）。
- 空闲释放：网页会话 State 为 idle、没有待答项、没有打开它的流、会话的任务管理器现查（`tasks.Manager.List`）没有运行中的任务，持续超过 30 分钟（`internal/web` 包内常量，一期不做配置键）时释放：先在会话表锁内把会话标为“释放中”，再 `Session.Close`，释放 runtime、会话锁与登记槽，下次发送再打开。有后台任务在跑时不释放（R6S-13）。HTTP 发送遇到“释放中”时等释放完成后重新打开；`Session.Close` 在会话表锁之外调用。判断之后正好由投递或任务唤醒开始的回合会被这次 Close 取消，其投递按回合失败结算（发送方收到失败回执），可接受。

### 代码组织

参照 gofer（`cmd/gofer/main.go` 入口薄，`internal/commands`，`internal/webui/embed.go`）与 suga 自身（`internal/cli` 命令，`internal/wiring` 装配，`internal/acpserver` 作为非终端前端接 `internal/host` 的先例）：

| 位置 | 内容 |
|---|---|
| `internal/cli/web.go` | `suga web` 命令：声明 `--addr`、`--no-open`、`[session]` 参数，组装 `web.Deps` 后启动服务；文件保持薄 |
| `internal/cli/trace.go` | `inspect trace --web` 改为调用同一个服务，打开 `#/s/<id>/timeline` |
| `internal/web/` | HTTP 与 DTO：`server.go`（监听、token、Host/Origin 校验、静态资源）、`api_sessions.go`、`api_entries.go`、`api_events.go`、`api_issues.go`、`api_deliver.go`、`api_chat.go`（发送、回答待答项、停止、接管）、`stream.go`、`dto.go`；web 前端：`hosts.go`（本进程网页会话表、打开与空闲释放、接管监视）、`frontend.go`（`host.Frontend` 实现、进程内广播）、`loop_front.go`（`host.LoopFront` 实现，见“web 前端的循环回调”）、`input.go`（网页 InputSource 与 follow-up 队列）、`pending.go`（待答项、先到先得、取消）；每个文件 ≤1000 行 |
| `internal/host/` | 只加 `KindWeb` 别名（常量照 `KindChat` 定义在 `internal/personal/process`）并在 `OpenOptions.Origin`/`Kind` 注释里加 web；会话循环、回合驱动、提问转交与 State 已由二期提供（v0.68.0） |
| `internal/chat/` | 不改 |
| `internal/cli/` | 续接沿用（模型、agent、dispatch）从 `runPersonalWithOptions` 抽成共用函数，chat 行为不变 |
| `internal/personal/` | 新增 `trace_timeline.go`（事件归类与时间线摘要，函数前缀 `TraceTimeline`，与现有 `BuildTimeline` 区分）、`issues.go`（问题列表），与 `AnalyzeTrace` 同处，`inspect trace` 文本输出也复用问题列表 |
| `internal/personal/store/` | 新增只读查询 `EntriesPage`、存根正文长度访问器、按会话的错误计数，不改表结构；`session_origin.go` 加 `web` |
| `internal/webui/` | `embed.go`（`//go:embed all:dist`）；`dist/` 被 git 忽略，仓库里只有 `dist/placeholder.html` |
| `web/` | React 工程（pnpm）：`src/routes`（TanStack Router，hash 路由）、`src/components`（`ui/` 下为 shadcn 生成的组件，代码进仓库）、`src/api`（fetch 封装、TanStack Query、流读取）、`src/styles/tokens.css`（Tailwind v4 `@theme` 语义变量）、`src/i18n`；vitest + Testing Library 测试 |

依赖方向：`cli → wiring`、`cli → web`；`web → host、personal、personal/store、personal/process、pkg/agentcore/tools、pkg/agentcore/tasks、internal/diffview、internal/webui`；`host → personal、personal/store、personal/process、internal/hooks、internal/i18n`。

- `internal/web` 不 import `internal/cli`、`internal/chat`、`internal/wiring`、`internal/acpserver`，也不 import 终端包 `pkg/chatui/...`；新增 `internal/web/layering_test.go` 列出这份禁止清单，对 `internal/chat`、`internal/wiring`、`internal/cli` 用 `go list -deps` 做传递检查（`internal/host/layering_test.go` 只对 chat 做传递检查，其余是直接 import）。`internal/host/layering_test.go` 的禁止清单已含 `internal/web`（二期加入）。
- web 与 acpserver 都是 `host.Frontend` 的实现，宿主语义全部在 `internal/host`，两个前端只做各自协议的转换，不互相依赖。
- trace 页面的读层（`BuildTraceViewSince`、`AnalyzeTrace`）留在 `internal/personal`，`internal/web` 调用它，不复制。
- 环境加载与会话运行时经 `web.Deps` 注入，`internal/web` 不 import wiring。

构建产物照 gofer 处理，不进 git：

- `internal/webui/dist/` 被忽略，只用 `git add -f` 提交一个 `placeholder.html`，让 `//go:embed all:dist` 在没构建前端时也能编译；
- 只有占位页时，`suga web` 打开的页面提示“这个二进制没有包含网页界面。请用 make build 构建，或安装 release 包”，`inspect trace --web` 同样；
- `make web` 用 pnpm 构建前端到 `internal/webui/dist`；`make build`、`make install` 先执行 `make web`；
- `release.yml` 在 Go 构建前先构建前端，release 包带完整页面；`go install` 装出的只有占位页（与 gofer 相同）。

### 接口

所有 `/api/*` 都要求 `Authorization: Bearer <token>`。响应是 JSON，错误为 `{error:{code,message}}`。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/info` | 版本、`SUGA_HOME`、启动目录、界面语言、可选模型列表与默认模型、审批档位列表 |
| `GET /api/projects` | 按 cwd 聚合（用 `SameDir` 归一，Windows 不区分大小写）：路径、会话数、最近更新、是否有运行中会话；默认不含子 agent 会话 |
| `GET /api/sessions?cwd=&q=&status=&origin=&agents=&errors=&before=&limit=` | 会话列表，按 `updated_at` 倒序，`before` 是上一页最后一项的 (updated_at,id)；`q` 匹配标题、id 前缀与短名；`errors=1` 只列有错误事件的会话；每项带 `host`、`children`、`error_count`（错误事件数，见“问题与错误”） |
| `GET /api/sessions/{id}` | 会话头：标题、cwd、状态、起止、回合数、用量与费用汇总、origin、父会话、问题数、`host`（`none`/`web_self`/`chat`/`web_other`/`acp`，及 pid、登记的 state、是否可投递、是否可接管；`web_self` 另带 `Frontend.State` 与当前待答项） |
| `GET /api/sessions/{id}/entries?before_seq=&turns=20` | 向前翻页：见“条目分页” |
| `GET /api/sessions/{id}/entries?since_seq=` | 增量：seq 大于 since_seq 的全部条目 |
| `GET /api/sessions/{id}/entries/{seq}/body` | 单条全文，上限 4MB，超出时返回前 4MB 并标 `truncated` |
| `GET /api/sessions/{id}/events?after_id=&with_agents=` | 事件增量 |
| `GET /api/sessions/{id}/timeline` | 归类后的时间线行与摘要（`personal` 计算），行带 `issue` 标记 |
| `GET /api/sessions/{id}/issues?with_agents=` | 问题列表与按类别的计数，见“问题与错误” |
| `GET /api/sessions/{id}/trace` | 旧 `/api/session` 的 `TraceView`（上下文、分析两个视图用），支持 `since_seq`、`since_event` |
| `GET /api/sessions/{id}/env` | 等同现有 `/api/env` |
| `GET /api/sessions/{id}/stream?since_seq=&after_id=` | 实时更新的流，见“实时更新” |
| `POST /api/sessions` | 新建网页会话：`{cwd, model?, approval?, text}`，返回会话 id，随即开始第一回合 |
| `POST /api/sessions/{id}/messages` | `{text, mode:"follow_up"\|"steer"}`。按 `host` 分流：`none` 时由本进程接管并开始回合，`web_self` 时交给本进程的会话，`chat`/`web_other`/`acp` 时经 socket 投递。见“网页对话”“投递” |
| `POST /api/sessions/{id}/pending/{qid}` | 回答待答项：`{reply}`，必须是该问题某个选项的 `Reply`，否则 400；已被回答或已取消返回 409 |
| `POST /api/sessions/{id}/stop` | 停止本进程正在跑的回合，等同 chat 的 Ctrl-C；其他宿主返回 409 |
| `POST /api/sessions/{id}/takeover` | 接到网页：以 `Takeover:true` 打开会话，请终端 chat 或另一个 suga web 让出，成功后 `host` 变为 `web_self`；`acp` 返回 409 |

条目里的长文本截到 4KB 并带 `truncated:true`；存根带 `full_len`（来自新访问器）。

实时更新用服务端推送的流，见“实时更新”。会话列表不推送、不轮询（用户 0.4 决定），只在窗口重新获得焦点和手动刷新时重新加载；本进程网页会话的待答项琥珀点由已打开会话的流带出：流的 `session` 事件附带本进程“有待答项的会话 id 列表”（只读内存），页面据此更新列表上的琥珀点与浏览器标签标题。

## 关键流程

### 启动与鉴权

1. `suga web [session] [--addr 127.0.0.1:0] [--no-open]`：
   - `session` 是 gcli 声明的可选位置参数（id、id 前缀或短名，SR2003），`--addr`、`--no-open` 绑定到命令自己的结构体；
   - 非回环地址直接报错；
   - 生成 32 字节随机 token，只在进程内存里；
   - 打印并打开 `http://127.0.0.1:<port>/#/?t=<token>`；带 `session` 时为 `#/s/<id>?t=<token>`，token 总在 hash 的查询部分。
2. 页面读到 hash 里的 token，存入 `localStorage`（键名带端口），用 `history.replaceState` 从地址栏去掉。之后的请求都带 Bearer 头。
   - 用 localStorage 而不用 sessionStorage：同源的新标签（打开子会话、新标签看纯文本）能直接拿到 token。
   - 收到 401 时清掉这个 token。
   - 端口每次启动都会变（默认 `:0`），界面偏好（主题、栏宽）随端口保存，换端口后回到默认值；想固定就用 `--addr 127.0.0.1:<port>`。
3. 服务端对每个请求校验：
   - `Host` 必须是 `127.0.0.1:<port>`、`localhost:<port>` 或 `[::1]:<port>`，防 DNS 重绑定；
   - `/api/*` 的 token 用常量时间比较；
   - POST 若带 `Origin`，必须与 Host 同源；
   - 请求体上限 1MB。
4. 静态资源不需要 token，里面不含会话数据。响应加 `Content-Security-Policy: default-src 'self'; img-src 'self' data:; font-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'` 和 `X-Content-Type-Options: nosniff`（`data:` 是为了 Vite 内联的小字体与图标）。
5. token 错误或缺失时：API 返回 401，页面显示“这个页面的访问凭据已失效，请重新运行 suga web 并打开它打印的地址”。
6. Ctrl-C 退出。

### 浏览与查看

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant W as suga web
  participant S as store（只读）
  B->>W: GET /api/projects
  W->>S: ListSessions（内存按 cwd 聚合）
  B->>W: GET /api/sessions?cwd=…
  B->>W: GET /api/sessions/{id} + entries?before_seq=…&turns=20
  W->>S: EntriesPage（存根不展开）
  Note over B: 长内容显示前 4KB 或 120 字预览
  B->>W: GET entries/{seq}/body（点“展开全文”）
  W->>S: HydrateEntries(seq)
```

- 条目分页：首屏取最近 20 回合，向上滚动再取更早的。store 新增只读查询 `EntriesPage(session, beforeSeq, turns)`：
  1. 在 `seq < beforeSeq` 的条目里找出最近 `turns` 个不同的 turn_id，取其中最早那个回合的最小 seq 作为下界；
  2. 返回 `[下界, beforeSeq)` 区间内的全部条目，包括没有 turn_id 的 handoff、compaction；
  3. 同时返回下界作为下一页的 `before_seq`，为 0 表示到头；
  4. `before_seq` 之前已没有带 turn_id 的条目、只剩无回合条目（例如会话开头的 handoff）时，下界取 1，一次返回剩余全部条目并标记到头。

  按回合定边界、按 seq 区间取，一个回合不会被截断，无回合条目也不会漏。游标此后不变。
- 子 agent：父会话里的 `agent` 工具行显示子会话标题和结论摘要，点开进入子会话详情；子会话头部有“返回父会话”。

### 实时更新

只有打开某个会话的详情时，页面才对这个会话建立一条流：

1. 页面用 `fetch` 请求 `GET /api/sessions/{id}/stream?since_seq=<已有最大 seq>&after_id=<已有最大事件 id>`，带 Bearer 头。浏览器自带的 EventSource 不能带请求头，所以不用它。响应是 `text/event-stream` 格式，页面自己逐行解析。
2. 服务端为这条连接起一个检查循环：会话 `status=running` 或 `live` 时每 1s 一次，否则每 5s。每次只查 `MAX(entries.seq)` 与该会话 `MAX(events.id)`，均走现有索引；有新增时再取增量。
3. 推送的事件：
   - `entries`：新增条目，与 entries 接口同一 DTO，长文本同样截断；
   - `events`：新增事件，以及受影响的时间线行；
   - `session`：会话头变化（状态、回合数、用量、`host`、问题计数）；
   - `ping`：每 15s 一次，保持连接。

   每个事件带 `id: <seq>.<event id>`，就是续传游标。

   会话由本进程托管（`host=web_self`）时，同一条流再加五类内存事件，来自 web 前端的进程内广播：
   - `delta`：`{message_id, kind:"text"|"reasoning", text}`，逐字的正文与思考，按 `MessageID` 归到同一条消息，每 50ms 合并一次；
   - `tool`：工具开始与结束（call id、名称、参数摘要、状态、耗时），用于工具行实时变化；
   - `turn`：`turn_input`（实际进入回合的输入、来源、合并条数）与 `turn_end`（状态、错误类别与摘要）；
   - `pending`：待答项出现与结束（见“待答项”）；
   - `notice`：宿主的 Notice（种类加参数，页面按 i18n 键格式化），见“会话循环”的“Notice 处理”。

   `session` 事件在本进程会话上另带 `Frontend.State`：阶段（idle/turn/waiting/stop_wait）、等待中的问题、队列（插话、排队、held）、后台任务数。

   这几类不带续传游标：断线重连后不补发历史增量，靠落库后的 `entries` 补齐最终内容；重连时服务端从 web 前端自己的待答项表重发全部未结束的待答项（`State.Waiting` 只带最后一个问题，只用于会话头的阶段显示），并重发最近一次未被取走的退回文字。
4. 断线、页面切到后台（`document.hidden`）时关闭连接。重连时带上最后收到的游标，服务端从游标之后补发，保证不漏不重。重连退避为 1s、2s、5s，最多 30s。
5. 同一会话被多个标签页打开时，每条连接各自检查。本机单用户场景下连接数很少，不做共享。
6. 会话头的“自动刷新”开关关掉时，页面断开流，只能手动刷新。
7. 写超时：流式响应不设 `WriteTimeout`，靠 ping 写失败发现断线；服务退出时关闭全部流。

终端 chat 开着的会话，流只能做到“一条记录写完就推”：逐字输出不落库，`suga web` 拿不到另一个进程的 Emit。页面在这种会话上不显示逐字区，会话头提示“这个会话由终端运行，回复写完后显示；接到网页可逐字查看”。

### 时间线归类

归类在 `internal/personal/trace_timeline.go`，由事件加条目时间得出下列行类型；每类有固定图标与颜色（见“视觉”）：

| 行类型 | 来源 |
|---|---|
| 回合 | `turn`：起止、状态、stop_reason；`turn_input` 的来源（keyboard、send、task、followup、stop_hook、prompt）显示为回合开头的标签，v0.68.0 之前的记录里投递、任务、Stop hook 回合都记为 followup，照记录原样显示 |
| 模型调用 | `model`：TTFT、耗时、四项 token、费用、模型名 |
| 工具 | `tool`、`tool_search`：名称、参数摘要、耗时、状态；attrs 有 approval 时显示审批来源与等待时长 |
| 拒绝与中断 | `denial`、`tool_interrupted` |
| 子 agent | name=`agent` 的 tool、`task` 且 `attrs.kind=agent`；可展开子会话事件（`with_agents`） |
| 后台任务 | 其余 `task`：后台 shell、watch、Stop hook 等，按 `attrs.kind` 显示 |
| 压缩与上下文 | `compaction`、`fold`、`context`、`context_cleared`、`turn_context` |
| 整理与调度 | `schedule` |
| hook | `hook` |
| 插话与投递 | `steer`；injected 的 user 条目，前缀里的来源原样显示 |
| 本地命令 | `local_command`、`add_dir`、`undo` |
| 守卫 | `budget`、`loop_guard`、`nudge`、`verify`、`output_schema` |
| 会话与配置 | `session`、`config` |
| 审批规则 | `approval_rule_persist`：显示规则与作用范围 |
| 记忆 | `memory_write`、`memory_denied`、`memory_judge` |
| 错误 | 任一事件 status 为 error 或 error 非空，叠加错误标记 |

未知 kind 归入“其他”，原样显示 kind 和 name，不丢弃。

时间线摘要（回合数、模型调用数、工具调用数、审批等待总时长、错误数、最慢的工具、总费用）在 `trace_timeline.go` 里计算：`AnalyzeTrace` 已有的字段直接取，没有的另算。费用一律取 model 事件的 `attrs.cost_usd`，与 `inspect stats` 口径一致，不按价格配置重算。

### 旧页面对照（验收项）

| 旧 `inspect trace --web` | 新位置 |
|---|---|
| 时间线标签：事件行、筛选（kind、错误、慢、搜索）、关联条目 | 时间线视图；筛选项全部保留 |
| 上下文标签：每回合上下文组成条（系统提示、工具定义、环境、规则、记忆索引、skills、历史…）、模型调用输入/缓存/输出、回合输入、分段原文 | 新增“上下文”视图，内容与分类原样迁移 |
| 分析标签：完整 `TraceAnalysis` | 新增“分析”视图，完整列出全部字段；时间线顶部只放摘要 |
| 本机环境标签：与会话记录核对、主模型、工具 schema、skills、规则、hooks、MCP 服务器、记忆后端 | 环境视图，全部保留 |
| 后台任务与启动它的 shell_exec 之间的双向跳转（`traceweb.html:104-117`） | 时间线与检查器里的“跳到启动它的调用”“跳到后台任务”链接 |
| 自动刷新开关与状态 | 会话头的自动刷新开关（控制实时更新的流） |
| 深链 `#tab=`、`#ev=` | 路由 `#/s/<id>/<view>`，时间线支持 `?ev=<事件 id>` 定位并打开检查器 |

### 投递（终端 chat 开着的会话）

1. 会话头 `host` 为 `chat` 或 `web_other` 且可投递时，输入框走本节；`none`、`web_self` 走“网页对话”。
2. `POST /api/sessions/{id}/messages {text, mode}`：
   - mode 只接受 `follow_up`、`steer`，其他返回 400；
   - text 为空、或超过 900KB（给 socket 端 1MB 的请求上限留出 JSON 包装余量）时返回 400；
   - 服务端生成消息 id（随机 16 字节十六进制），用 `ScanDir` 加 `ResolveScan(id)` 找到进程，调 `process.Send(record, Request{type:"deliver", session_id, text, from:"web", mode, id})`。
3. 结果映射：

   | 情况 | HTTP | 页面提示 |
   |---|---|---|
   | `ok` | 200，带 `queued`、`steered`、`message_id` | 无 |
   | 找不到进程、`ErrNotOnline`（宿主刚退出） | 409 `host_changed` | 页面刷新会话头；`host` 变为 `none` 后再点发送即在网页里续接 |
   | `ScanDir` 出错，或 `ResolveScan` 返回 `ErrRecordUnreadable`（登记文件暂时读不到） | 503 `registry_unavailable` | “暂时读不到运行中的会话列表，请稍后重试” |
   | `errors.Is(err, ErrQueueFull)` | 429 `queue_full` | “这个会话的待处理消息已满，等当前回合结束后再发” |
   | 错误文本为 `delivery failed: invalid_request`（`Send` 未类型化，按字符串判断） | 400 | 原样显示对端错误 |
   | 其他错误 | 502 | 原样显示错误信息 |

   所有错误都返回给页面并写进服务端日志，不丢（GR109）。
4. 发送后输入框清空，对话末尾先显示一条“已送达，等待回合”的占位消息。之后流里收到新的 user 条目，且其正文以 `[来自 web]` 开头、去掉前缀后与发出的文本相同时，用它替换占位。120 秒内没等到就把占位标成“已送达，未在记录中出现”，不自动重发。
5. “来自 web”的判定：不改 chat，不新增字段，只认正文里的 `[来自 web]` 前缀与 injected 元数据。用户在终端自己敲出同样前缀的消息也会被标成来自 web，这一点可以接受。

### 网页对话

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant W as internal/web（HTTP）
  participant F as web 前端
  participant H as internal/host
  participant R as Runner
  B->>W: POST /api/sessions/{id}/messages {text, mode}
  W->>F: Send(id, text, mode)
  alt 本进程没有托管这个会话
    F->>F: Deps.OpenSession(cwd, model, approval) → wiring.Session
    F->>H: host.Open(Kind web, Origin, ApprovalMode, Dir, Register, HoldLock, StopBackground, Claim, Interactive, Hooks, Tasks, TaskWake, Idle, Asker, CanAsk, SetCallRewriter, Translator, BeforeClaim→Setup, Frontend)
    F->>H: SetInput(网页 InputSource)；起 goroutine：Session.Run(web LoopFront)
  end
  F->>H: 空闲：InputSource 送一行；回合中 steer：Session.Submit；follow_up：进前端队列（TakeFollowUp）
  H->>R: 回合驱动 → Turn.Run
  R-->>H: 事件（文本、思考、工具）
  H-->>F: Frontend.Event / State
  F-->>B: 流 delta / tool / turn / session
  R->>H: Asker.Ask(Question)
  H->>F: Frontend.Ask
  F-->>B: 流 pending
  B->>W: POST pending/{qid} {reply}
  W->>F: 回答 → Ask 返回 Reply
  H-->>F: turn_end；条目落库
  F-->>B: 流 entries / session
```

1. 新建：`POST /api/sessions {cwd, model?, approval?, text}`。
   - cwd 必须是已存在的目录，并且是已知项目之一或用户在对话框里明确输入的绝对路径；
   - model 取 `/api/info` 列出的模型之一，省略时用配置默认值；
   - approval 取 chat 现有的审批档位（与 `suga chat` 启动参数同一组取值），省略时用配置默认值；
   - web 前端以 `host.OpenNew`、origin `web`、`NewTitle` 同 chat 打开会话，第一条消息命名会话（宿主回合驱动内，与 chat 同一处理），然后同 3。
2. 续接：会话 `host=none` 时，“发送”以 `host.OpenResume` 打开（`Claim:true`、`Takeover:false`、`Interactive:true`），再同 3。打开失败的映射：
   - `host.ClaimError`（另一进程刚开始托管）：409 `host_changed`，页面刷新会话头；
   - 同一会话的打开在 web 前端按会话 ID 单飞：两个标签同时发送时，第二个请求等第一次打开完成后直接走 3（`web_self`），不再自己打开；
   - `personal.ErrSessionHeldInProcess`（登记失败时 claim 不挡同进程的第二次打开）：按“已在本进程托管”处理，走 3，不返回 500；
   - 拿不到会话锁（`errors.Is(err, process.ErrSessionLocked)`，例如 `suga run` 回合中）：409 `session_busy`，页面提示“这个会话正被其他进程使用，稍后再试”；
   - 会话记录的 cwd 已不存在：打开前先检查目录（不匹配错误文本），409 `cwd_missing`，页面提示“会话目录已不存在”；
   - 其他错误：500，原样显示并写日志（GR109）。
3. 输入与回合：每个网页会话一个 goroutine 跑 `Session.Run(web LoopFront)`，与 chat 同一循环：宿主从网页 InputSource、投递、任务唤醒、Stop 等待中取下一个输入并驱动回合（D13）。
   - 输入独占锁（用户 2026-12-14 定，R8S-1；写法按 R9S-1）：每个网页会话一把输入锁（短锁，只在读写下列状态时持有，从不跨宿主回调持有）和两个状态：“当前回合”与 `wrapping`（收尾中）、`closed`。`TurnStarted` 拿锁设“当前回合”、清 `wrapping`；`TurnInputEnded` 拿锁清“当前回合”、置 `wrapping` 后放锁再 `CloseInput`；`BeforeRead` 与 `Run` 返回时清 `wrapping`；`ExitStep(StepCloseInput)` 置 `closed`。HTTP 发送阻塞拿锁（不用 TryLock，锁竞争不算忙）后判断：`closed` 拒绝（409 `host_changed`）；`wrapping` 拒绝（409 `input_busy`，页面提示“正在处理上一条输入，请稍后再发”，文字留在输入框，不排队、不等待）。锁顺序：输入锁在前，follow-up 队列锁与 InputSource 队列锁是叶子锁；持输入锁时只做 `Submit`、入队、读写状态，不调用会回调前端的宿主方法以外的东西（`Submit` 经 `emitState` 回调 `Frontend.State`，web 的 `State` 不拿输入锁）。这样收尾窗口里的插话不会被记下却既不运行也不退回，follow_up 也不会卡在队列里，连续回合与回合中退出也不会因重入而卡死；
   - 未被拒时：有“当前回合”时插话走 `Submit`、follow_up 进队列（本回合的 `runTurns` 末尾一定取到）；没有时两种模式都经 InputSource 送一行（返回 `started`；若此时投递或任务唤醒的回合正要开始，这一行排在那个回合之后运行）；
   - 空闲时“发送”经 InputSource 送一行，开始回合；InputSource 是有界内存队列（上限 20，与 follow-up 合计）加转发 goroutine，HTTP 写入不阻塞，满了返回 429 `queue_full`；已送出、等循环读取的行并入 `FollowUps` 计数；
   - 回合进行中，`steer` 经 `Session.Submit` 插入当前回合；五种处置的 HTTP 映射（`frontend.go` 的 `Disposition`）：
     - `steered`：200，`disposition:"steered"`；
     - `returned`：200，`disposition:"returned"`（`Err` 为 `personal.ErrSteerQueueFull` 时另带 `queue_full:true`）；回合没收下，宿主会在本回合正常结束后把它作为下一个输入运行，页面提示“这条会在本回合结束后运行”，**不放回输入框**（避免同一条执行两次，R7S-4）；
     - `started`：仅在没有“当前回合”时由 web 自己经 InputSource 送行后返回（有输入锁后，“判定回合中、调用前回合已结束”的竞争构造不出来）；
     - `queued`：200，`disposition:"queued"`（当前 `Submit` 不返回它，`steer.go:10-24`，映射保留）；
     - `rejected`：会话正在退出、被接管或空闲释放，409 `host_changed`，页面刷新会话头，文字留在输入框；
     - 只有回合被取消或失败、宿主经 `LoopFront.ReturnSteers` 交回时，文字才放回输入框（与 chat 相同）；
   - 空闲时选 `steer` 模式发送，按空闲处理（经 InputSource 开回合）；
   - 回合进行中的 `follow_up` 进 web 前端的 follow-up 队列，回合结束后宿主经 `LoopFront.TakeFollowUp` 取出立即开始下一回合（与 chat 的 Tab 排队相同，宿主核心不保留 follow-up 队列）；入队、出队后调 `Session.NotifyQueue`，`State.Queue` 经 `FollowUps` 带出排队数；队列上限 20 条，超出返回 429 `queue_full`；
   - 投递进来的消息（`suga send`、gofer）在空闲时直接开始回合（能力矩阵：web 空闲时开回合，不像 ACP 排队）；
   - 后台任务完成在空闲时唤醒一个回合（与 chat 相同）。
4. 停止：`POST /stop` 取消当前回合（`Turn.Cancel`），等同 chat 回合中的 Ctrl-C；回合记为 cancelled，未送达的插话按宿主核心的规则退回，页面显示“插话已退回”。
5. 关闭与释放：
   - 空闲释放：见“架构”；释放即 `Session.Close`，`host` 回到 `none`；
   - `suga web` 退出（Ctrl-C）时对每个网页会话 `Session.Close`：回合中先标记退出、取消回合，排队的投递按 discarded 结算，等 `Session.Done`（最多 10s）；页面上的流随之断开；
   - 被接管：见“接到网页”第 5 条。
6. 登记：每个网页会话由 `host.Open` 占一个登记槽（`Kind web`，槽号由宿主核心分配，各有自己的 socket），`suga ps`、`suga send`、gofer 投递、`suga chat --resume` 的拒绝与 `--takeover` 都按宿主核心现有逻辑生效。老版本 suga 看不到槽 n≥1 的会话（宿主核心设计已说明）。
7. 来源：`store/session_origin.go` 增加 `web`，只用于网页新建的会话；续接的历史会话保留原 origin，打“交互使用”标记（`Interactive:true`）。`suga session list` 与 `suga -r` 的默认来源从 chat 扩为 chat 与 web，`--origin web` 可单独筛；会话浏览器的来源筛选多一项。

### 会话循环（D13）

D13 已由宿主核心二期完成（v0.68.0）：会话循环与回合驱动都在 `host.Session.Run`，chat 只实现前端回调，终端行为由二期的 chat 基线与两平台全量 ptye2e 守住。web 前端照 chat 的结构接入；`internal/host` 只加 `KindWeb` 别名与注释（见“代码组织”）。

web 前端的循环回调（`host.LoopFront`）：

| 回调 | chat 的做法 | web 的做法 |
|---|---|---|
| `BeforeRead(waitingStop)` | 画提示符 | 返回 true（会话正在关闭时返回 false 结束循环）；不画东西，State 已由宿主发出 |
| `TakeFollowUp` / `FollowUps` | Tab 排队的消息 | 网页回合中 `follow_up` 的队列（上限 20） |
| `InputError(err)` | Ctrl-C 两次退出、输入结束即退出 | 网页 InputSource 只在会话关闭时报错：返回 `LoopQuit` |
| `Intercept(in)` | `:` 与 `!` 本地命令 | 不拦截：返回 `Decision{Turn: &TurnRequest{Input: in}}`（零值会被当作已处理而丢掉输入）；不调 `Idle().Touch()`，空闲计时由回合维持（网页一期不做斜杠命令，见 Q6） |
| `PrepareTurn(req)` | 图片、`!!`/`:go` 的系统上下文 | 空（一期无图片附件） |
| `TurnStarted(t)` | 终端模式、键盘插话（`SetSteerable(true)`） | 记下当前回合供“停止”取消；`t.SetSteerable(true)`，否则回合中 `suga send --steer` 只排到下一回合 |
| `TurnInputEnded` | 收尾回合中的键盘输入（`CloseInput`） | `t.CloseInput()`，清掉当前回合引用 |
| `AfterAnswer` | 显示答案、中途 Stop 判定（nudge） | 空（不做 nudge） |
| `TurnEnded(rep)` | 渲染错误与状态行 | 把 `rep.Err` 与结果转成流的 `turn_end` 事件（错误不丢，GR109） |
| `AfterTurn` | `:go` 链与自动推回 | 返回 nil（不推回） |
| `ReturnSteers(texts)` | 放回输入行 | 保存为该会话“最近一次退回的文字”，经流的 `notice`（`steer_returned`，带文字）推给页面放回输入框；没有页面连着时保留到有页面取走或下一次发送 |

web 前端另实现 `host.ExitHooks`（`Session.Close` 的退出序列）：`ExitCounts` 返回 follow-up 队列长度加 InputSource 里还没被读走的行数，与 `false`（没有 `!!` 本地命令）；`ExitStep` 在 `StepCloseInput` 时关闭网页 InputSource 并拒绝之后的 HTTP 发送（执行到这一步时已没有当前回合），其余步骤不做事。退出告警（`exit_warning`）据此带出未运行的排队消息数。

`Session.Run` 返回后（R8S-4）：

- `errors.As(err, *host.TakenOverError)`：被接管，页面显示“这个会话已由 pid N 接管”，输入框切回投递模式；
- web 自己发起了关闭（空闲释放、`suga web` 退出）且 `err` 为 nil 或 `errors.Is(err, context.Canceled)`：正常结束；
- 其余：错误，写服务端日志、经流推 `notice`（错误文本）给页面。

三种情况都由跑 `Run` 的 goroutine 在 `Run` 返回后先调用 `Session.Close`（“其他错误”这条路径上 `Run` 不会自己关会话，`loop.go:385-394`；已关时重复调用无副作用），等 `Session.Done` 关闭，再调用 `wiring.Session.Close`（先停任务再关 runtime），只此一处；`wiring.Session.Close` 的错误写服务端 Warn 日志（GR109）。会话头回到 `host=none`，用户可再发送重新打开。

Notice 处理（R7G-3）：

| 类别 | Notice 种类 | web 的做法 |
|---|---|---|
| 写入失败 | `register_failed`、`interactive_mark_failed`、`name_save_failed`、`stop_background_failed` | 写服务端 Warn 日志，并经流推给页面（GR109） |
| 用户应看到的状态 | `taken_over`、`took_over`、`steer_returned`、`steer_full`、`steer_waiting`、`steer_delivered`、`task_finished`、`idle_status`、`hook_notice`、`lost_reply`、`exit_warning`、`compaction`、`delivery_arrived`、`session_queued`、`name_taken` | 经流推给页面，显示在对话里的系统行 |
| 会话头 | `title` | 更新会话头标题（同时推 `session` 事件） |

所有种类都推给页面，不丢弃；新增种类默认按“用户应看到的状态”处理。

其余由宿主提供，web 不另写：`Session.Start`（SessionStart hook、后台 Stop）、回合期间的 busy 标记（回合中拒绝接管）、Stop 等待的中断与 lost reply、`stop_hook_active`、`ExitPending` 后的收尾 `Close`、held 消息并入、hooks（UserPromptSubmit、PreToolUse（需传 `SetCallRewriter`）、PostToolUse、Stop 与 Stop 等待）、首条消息命名、空闲计时、投递结算、任务唤醒（`wiring.Session.TaskWake` 交给 `OpenOptions.TaskWake`；`tasks.wake_on_exit` 关闭时任务结束不即时发 State，所以空闲释放现查任务管理器）。

### 待答项

1. `Frontend.Ask(ctx, q)` 收到 `tools.Question` 时生成待答项 `{qid: q.ID, call_id: q.CallID, kind: q.Kind, tool, details, source, prompt, diff?, options}`：
   - kind 原样取 `Question.Kind`（tool_approval、rule_persist、outside_dir、danger、external_origin、trash_overflow、memory_write）；
   - options 原样取 `Question.Options`：每项的 `Reply`、`Label`（i18n 键，前端翻译）、`Category`、`Default`；按钮颜色按 Category（allow 绿、reject 红、choice 中性）；
   - diff：`Question.Args` 非空时用 `internal/diffview` 生成统一 diff，与终端显示同一份；
   - 子 agent 的问题经主会话发出，`source` 是子 agent 名（与 chat 相同）；
   - `OpenOptions.CanAsk` 在网页会话托管期间恒为 true：没有页面在看时问题也照常发出、等人回答（第 5 条），会话关闭后宿主已解绑，不会再问。
2. 待答项经流的 `pending` 事件推给所有打开该会话的页面；页面回答后由 `POST pending/{qid} {reply}` 交回。`reply` 必须是该问题某个选项的 `Reply`，否则 400；Ask 返回它，后续由出处用原解析函数处理，网页不重新实现审批语义。
3. “总是允许”或“总是拒绝”之后，配置打开规则落盘追问（`PersistAsk`）时，出处另发一个 rule_persist 问题（规则写到哪个文件），页面显示为第二张卡片，与终端的两步问答一致。选项里 `Reply` 为空串的默认项（只存在本会话）是合法回答：服务端按“是否等于某个选项的 `Reply`”校验，不按非空校验。
4. 先到先得：同一会话多个标签同时回答时，第一个生效，其余收到 409，页面卡片变为“已在另一个标签回答”。
5. 没有页面在看：待答项一直等，不超时自动拒绝（与终端一致）；会话列表上该会话亮琥珀点（经流带出，见“接口”）。用户关掉所有页面后，待答项仍在，下次打开时流从 web 前端的待答项表重发全部未结束的待答项。
6. 回合取消、`Session.Close` 或被接管时 Ask 的 ctx 结束，待答项以取消结束，Ask 返回 `tools.ErrAskCancelled`（与 chat 的 Ctrl-C 相同），页面卡片变为“已取消”。

### 接到网页

1. 会话头在 `host=chat` 或 `host=web_other` 且对方空闲时显示“接到网页”。点击确认后 `POST /takeover`。`host=acp` 不提供接到网页：ACP 会话属于拉起它的客户端（gofer job 等），接走会让客户端的下一个 prompt 失败。
2. 服务端以 `host.OpenResume`、`Claim:true`、`Takeover:true` 打开会话：宿主核心经 socket 发 takeover 请求，等旧进程释放登记与会话锁（与 `suga chat --resume --takeover` 同一实现）。
3. 终端 chat 收到请求后显示“这个会话已被 pid N 接管”并退出（现有行为）。
4. 成功后 `host` 变为 `web_self`。对方正在跑回合时宿主核心返回 `ClaimError{takeover_busy}`，页面显示“终端正在运行回合，结束后再接”。
5. 反方向：终端 `suga chat --resume <id> --takeover` 或另一个 `suga web` 接走网页会话。会话空闲时宿主核心接受请求，会话 ctx 以 `TakenOverError` 结束，web 前端关闭该会话；页面显示“这个会话已由 pid N 接管”，输入框切回投递模式。回合中的网页会话拒绝被接管（宿主核心现有行为）。

### 问题与错误

目的：打开一个会话就能看到哪里出了错，不用在时间线里逐行找。

1. 问题来源（`internal/personal/issues.go`，输入是会话的事件与关联条目，可选包含子 agent 会话的事件）：

   | 类别 | 口径 | 显示 |
   |---|---|---|
   | 工具失败 | tool 事件 status=error | 工具名、参数摘要、错误首行、耗时、所在回合 |
   | 　shell 非 0 退出（工具失败的子类） | shell 工具的 tool 事件 status=ok 且 `attrs.exit_code` 非 0 | 同上，另显示退出码 |
   | 模型调用失败 | model 事件 status=error（每次 provider 尝试一条） | 模型名、尝试序号、错误首行、是否降级（`fallback`） |
   | 模型重试 | model 事件 `attrs.retries>0` | 重试次数、等待时长、`retry_reason` |
   | 拒绝 | `denial` 事件（拒绝时事件 kind 即为 `denial`，不另有 status=denied 的 tool 事件） | 被拒的工具与 error 文本 |
   | 中断 | `tool_interrupted` 事件；回合事件 status 为 cancelled 或 error | 工具名或回合、原因 |
   | 其他事件错误 | 其余事件 status=error（hook、压缩、记忆等） | kind、name、错误首行 |

   错误首行的取法：tool 事件的 error 为占位文本 `tool reported an error result`（`observe.go:360`）时，按 `attrs.call_id` 取对应 tool 条目的结果正文首行；其余取事件 error 字段首行。模型错误没有 HTTP 状态字段，只显示 error 文本，不另解析。拒绝原因没有结构化字段，原样显示 error 文本，不分类。

   同一工具同一错误首行在一个回合内重复多次时合并为一行并显示次数，展开看每一次；全文在检查器里看。

2. 计数口径（两个数，名称不同）：
   - 问题数：上表各类别条数之和（合并前），会话头徽标与问题视图用它；
   - 错误事件数：该会话 status=error 的事件条数，会话列表用它（store 只读聚合，不展开 attrs，走 `events` 现有索引）；列表上的提示文字写“N 个错误事件”，与会话头的“问题”区分。
   - 与 `AnalyzeTrace` 的关系：`ToolErrors` 含 denied（`analyze.go:279,313-315`），`FailedAttempts` 含“没有报告用量”的尝试（`store/cachebucket.go:284-297`），都与上表口径不同；分析视图原样显示这两个字段并在说明里写明含义，不声称与问题数相等，也不改 `AnalyzeTrace`。
   - 测试固定：同一组事件下问题数按类别的计数、错误事件数各自的期望值。
3. 显示位置：
   - 会话列表：会话项右侧显示错误事件数（红色数字加图标），筛选里有“只看有错误的会话”（`errors=1` 用同一聚合）；
   - 会话头：问题数徽标，点击切到问题视图；
   - 问题视图（新增）：按类别分组的列表，默认按时间；可按类别筛选；每行点“在时间线中查看”跳到对应行并打开检查器；
   - 对话视图：失败的工具行标红，行内显示错误首行；回合内有模型调用失败或重试时，回合脊线节点旁出现红色或琥珀色标记，悬停显示次数；
   - 时间线：错误行红色底条，重试行琥珀色；“只看错误”筛选保留，新增“只看重试”；摘要里的错误数拆成工具、模型两项；
   - 分析视图：工具一组把 `ToolErrors` 与每个工具的调用数并排显示失败率；模型一组显示失败尝试、重试次数与等待时长。
4. 运行中的会话：问题列表随流的 `events` 更新，新问题出现时会话头徽标闪一次（`prefers-reduced-motion` 时不闪）。
5. `suga inspect trace` 文本输出末尾增加“问题”一节，复用 `issues.go`，`--json` 增加 `issues` 字段。

## 界面设计

### 视觉方向

题材是“一次 agent 会话的航行记录”：页面要帮人回答“它做了什么、花了多久、卡在哪、等谁”。

最有辨识度的元素是对话左侧的回合脊线（turn spine）：

- 一条竖线贯穿整个会话；
- 每个回合是一个节点，节点旁按真实耗时比例画出模型调用和工具调用的细条，相当于压缩的瀑布图；
- 颜色表示状态。

时间线视图就是这条脊线的展开版。其余部分保持安静、克制。

色彩：深色为默认，浅色在 `[data-theme="light"]` 覆盖同名变量（与 gofer 同一做法）；变量写在 Tailwind v4 的 `@theme` 里，shadcn 的组件变量全部映射到下表的语义变量，组件不写死颜色。视觉方向是 suga 自己的，不沿用 xhen 的三套主题。

- 状态色语义与 gofer 一致，在两个工具之间切换时颜色含义不变：运行=蓝，等人=琥珀，完成=绿，失败=红。
- 底色和强调色与 gofer 区分：gofer 是青绿石板色；suga 用蓝灰墨色，强调色是长春花蓝。

| 名称 | 深色 | 浅色 | 用途 |
|---|---|---|---|
| `--bg` | `#12141C` | `#F3F4F8` | 页面底 |
| `--surface` | `#191C26` | `#FFFFFF` | 栏、卡片 |
| `--sunken` | `#0D0F15` | `#E9EBF2` | 代码块、工具输出 |
| `--line` | `#272B38` | `#D9DCE6` | 分隔 |
| `--ink` / `--ink-2` / `--ink-3` | `#E4E6EF` / `#A3A8BA` / `#737891` | `#1A1D29` / `#4A4F63` / `#767B90` | 正文、次级、弱化 |
| `--accent` | `#8F93F5` | `#4D52C9` | 选中、焦点、链接、脊线节点 |
| `--run` `--need` `--done` `--fail` | `#6AA7EA` `#EDB54E` `#5DBE8F` `#EC7A6D` | `#2B69B0` `#9A6500` `#1E7A55` `#B6382F` | 状态 |

正文与背景对比度不低于 WCAG AA（4.5:1），状态色只作辅助，必须同时有图标或文字。

字体：

- IBM Plex Sans 用于界面，IBM Plex Mono 用于工具参数、代码、路径、token 数；
- 中文回退到系统字体（`"PingFang SC","Microsoft YaHei","Noto Sans CJK SC"`）；
- 字体经 `@fontsource` 打进产物，不访问外网。

字号：12 / 13 / 14 / 16 / 20 / 26 px，正文 14px，中文行高 1.65；消息正文最大宽度 72ch。

动效：

- 只有一处主动动效：流里收到新条目时，新节点在脊线上淡入，下方内容平移。
- 展开、折叠、打开检查器这类由用户操作触发的过渡保留，时长 150–250ms。
- `prefers-reduced-motion` 时全部关闭。

文案：

- 界面中文为默认，提供英文，与 suga 的 i18n 语言设置一致（`/api/info` 返回语言）；
- 按钮用动词，写明会发生什么，例如“发送给运行中的会话”“展开全文”“打开子会话”；
- 不用全大写标签，不在每个标题上方加小标签。

### 布局

桌面（≥1200px）三栏：

- 左栏：会话浏览器，280px，可折叠；
- 中栏：会话详情，自适应；
- 右栏：检查器，380px，选中条目时出现，可固定。

中等宽度（768–1199px）：左栏变为抽屉，检查器变为覆盖层。手机（<768px）单列，层级导航为项目 → 会话 → 详情，检查器变为底部面板。

### 落地与后置

界面在本文一次定稿，一期实施下表左列（用户 12-11“落地可以先做一部分”，12-12“第一期就把 chat 加上”）：

| 部分 | 一期实施 | 界面已定、实施后置 |
|---|---|---|
| 视图 | 会话浏览器、会话头、对话（含逐字输出）、时间线（含脊线耗时条）、问题、上下文、分析、环境、检查器、输入框、待答项卡片、新会话对话框 | 用量视图 |
| 主题 | 深色（默认）与浅色，跟随系统、可手动切换（用户 12-14） | — |
| 尺寸 | 桌面三栏、中等宽度抽屉、手机单列（用户 12-11 要求） | — |
| 语言 | 中文；文案集中在 i18n 字典里 | 英文 |
| 键盘 | `/` 聚焦搜索、`Esc` 关闭检查器、Tab 顺序与焦点环、回车发送 | `j`/`k`、`[`/`]`、`g s` |
| 长内容 | 4KB 截断、展开全文、检查器里按 64KB 分块追加 | 虚拟滚动 |
| 对话 | 新建、续接、插话、停止、待答项、接到网页 | 图片附件、斜杠命令（`/compact` 等本地命令）、切换模型 |

上下文、分析两个视图是旧页面已有的功能，删除旧页面就必须迁过来，不算扩大范围。

视觉 token（含浅色值）一期一次写进 `tokens.css`，组件只用变量。后置项实施时不改组件。

```text
┌────────────┬──────────────────────────────────────────┬───────────────┐
│ ⌕ 搜索会话 │ 修复 config list 输出         ● 运行中    │ 检查器         │
│            │ ~/work/suga · 32 回合 · 1.2M tok · ⚠ 3    │ shell_exec    │
│ ▾ suga  12 │ [对话] [时间线] [问题 3] [上下文] [分析]… │ ✓ 2.1s        │
│  ● 修复 co…│ ─────────────────────────────────────────│ 参数           │
│    3 分钟前│ ○ 回合 31                       14:02     │ go test ./... │
│  ○ 评测 pre│ │ 你：把 source 放到每行末尾…              │ 输出（前 4KB）│
│ ▸ xhen   8 │ │ ▸ 思考 12s                               │ ok  internal… │
│ ▸ gofer 40 │ │ ⚙ read_file internal/cli/config_list.go │ [展开全文]     │
│            │ │ ⚙ shell_exec go test ./...    ✓ 2.1s ◀── │               │
│            │ │ 回复：已改为 key = value (source)…       │               │
│            │ ● 回合 32（进行中）▮▮▮░░                  │               │
│            │ ─────────────────────────────────────────│               │
│            │ [继续对话…                ] [发送▾] [停止]│               │
└────────────┴──────────────────────────────────────────┴───────────────┘
```

### 屏幕与组件

1. 会话浏览器：
   - 顶部是搜索框，匹配标题、id 前缀与短名，`/` 键聚焦；
   - 下方是项目分组：显示目录的最后两级，悬停显示完整路径；按最近更新排序，组内显示会话数，有运行中会话的组带一个“运行中”点；
   - 顶部“新会话”按钮，见 14；
   - 会话项：标题、相对时间、状态图标（运行中 / 空闲 / 已归档）、来源标记（chat / run / acp / agent / sdk / web，取 `SessionOrigin`）、子 agent 数、错误事件数（非 0 时红色）、待答项琥珀点（本进程网页会话，经已打开会话的流带出）；
   - 筛选：状态、来源、显示子 agent 会话、只看有错误的会话；
   - 空状态：“这个目录还没有 suga 会话。点“新会话”开始，或在终端运行 suga chat。”

2. 会话头：
   - 标题、完整 cwd（可复制）、回合数、总 token、总费用、总耗时、模型、问题计数徽标；
   - 视图切换：对话、时间线、问题、上下文、分析、环境（后置项实施后加用量）；
   - 自动刷新开关；
   - 宿主：网页（本页）/ 终端 chat（pid）/ 另一个 suga web（pid）/ 后台 run、ACP（只读）/ 无；当前阶段：等待模型 / 思考中 / 执行工具 / 等你回答；
   - 操作：复制 id、复制“在终端续接”的命令（`suga chat --resume <短名>`）、刷新；宿主是终端 chat 时有“接到网页”；
   - 子会话额外显示“返回父会话”。

3. 对话视图：
   - 按回合分块，左侧是回合脊线；
   - 用户消息：投递和插话来的消息标出来源（“来自 web”“插话”“来自会话 xxx”）；
   - 思考默认折叠，显示时长；
   - 工具行一行显示：图标、名称、参数摘要（Mono 字体，截断）、状态、耗时。点击在检查器里打开；行内可展开前 4KB；失败的工具行红色左边线，行内显示错误首行；
   - 回合内有模型调用失败或重试时，脊线节点旁出现红色或琥珀色小标，悬停显示“模型调用失败 1 次，重试 2 次，等待 8.4s”；
   - `agent` 工具行显示子会话标题与结论摘要，带“打开子会话”；
   - 回复用 Streamdown 渲染：逐字输出时未闭合的代码块、列表、表格按未完成状态显示，不整段重解析、不闪；代码高亮用 Shiki 按需加载语言、JavaScript 正则引擎（不用 WASM，满足 CSP）；代码块有复制按钮；
   - 压缩、分段交接、计划、rewind 显示为横贯的分隔标记，可展开看摘要；
   - 长内容：超过 4KB 或存根的条目显示截断标记与“展开全文（共 N KB）”。全文超过 200KB 时在检查器里按 64KB 分块追加显示（虚拟滚动后置）。

4. 时间线视图：
   - 横轴是会话时间。每行一个事件：左侧是行类型图标与名称，右侧是按比例的耗时条；模型调用条上用浅色段表示 TTFT；
   - 审批等待在工具条前用琥珀色段画出；
   - 顶部是时间线摘要：回合数、模型调用数、工具调用数、审批等待总时长、工具错误数、模型错误与重试数、最慢的工具、总费用；错误数可点，切到问题视图；
   - 错误行红色底条，重试行琥珀色底条；
   - 筛选：按行类型多选、“只看错误”、“只看重试”、“只看慢调用”、“只看等待”、文本搜索；
   - 子 agent 行可展开，内嵌子会话的事件，缩进一级；
   - 点击一行在检查器里显示事件 attrs 与关联条目。

5. 上下文视图：旧页面“上下文”标签原样迁移。
   - 每回合一条上下文组成条，分段颜色沿用旧页面的分类：系统提示、工具定义、环境、规则、记忆索引、skills、追加提示、延迟工具、交接摘要、历史、hook 注入、本轮输入；
   - 每次模型调用的输入、缓存、输出柱；
   - 回合输入与分段原文可展开。

6. 分析视图：完整列出 `TraceAnalysis` 的全部字段，分组为回合、模型、工具、等待、子 agent、费用；工具一组按工具列出调用数、失败数、失败率，失败数非 0 标红；模型一组单列失败尝试、重试次数、重试等待。

7. 用量视图（后置）：
   - 按回合列出输入、输出、缓存读、缓存写的 token 与费用（`attrs.cost_usd`）；
   - 按模型汇总；
   - 不另做图表库，用表格加行内比例条。

8. 环境视图：旧页面“本机环境”标签原样迁移：与会话记录的核对结果、主模型、工具与参数 schema、skills、规则文件、hooks、MCP 服务器、记忆后端。

9. 检查器：
   - 标签页：参数、结果、原始 JSON；
   - 结果按需拉全文，可复制，可在新标签打开纯文本：新标签打开前端路由 `#/s/<id>/body/<seq>`，由页面带 Bearer 头取全文后显示，不直接链到 API；
   - 工具结果里的路径与行号显示为可复制文本，不做跳转。

10. 输入框（按会话头的宿主切换）：
    - 宿主是本页或无宿主：“发送”在网页里跑回合（无宿主时先接过来）；回合进行中，“发送”排队、“插话”进入当前回合，右侧出现“停止”；
    - 宿主是终端 chat 或另一个 suga web：“发送给运行中的会话”，语义同 `suga send`；下方一行提示“审批在那边处理；接到网页可在这里回答”；
    - 宿主是 ACP：“发送给运行中的会话”，提示“消息排到它的下一个 prompt；审批由拉起它的客户端处理”；不显示“接到网页”；
    - 宿主是 ACP：显示输入框，只能投递（排到它的下一个 prompt），不提供接到网页（与“总体方案”表一致）；会话锁被未登记的进程（`suga run` 回合中）占着：输入框照常显示，发送返回 `session_busy` 并提示“这个会话正被其他进程使用，稍后再试”；
    - 回车发送，Shift+回车换行；发送中按钮置灰；失败时消息留在输入框，下方显示错误原因。

11. 逐字回复（宿主是本页时）：
    - 正在生成的回复显示在当前回合末尾，有光标；思考在可折叠区逐字显示，折叠时只显示“思考中 · N tokens”；
    - 工具行状态从“运行中”实时变为完成或失败，带计时；
    - 回合结束、条目落库后，逐字区替换为落库的条目，内容以落库为准。

12. 待答项卡片：
    - 出现时，输入框上方固定显示一张琥珀色卡片，会话浏览器里对应会话亮琥珀点，浏览器标签标题前加“●”；
    - 内容：工具名、问题文字（`Question.Prompt`、`Details`）、参数全文；有 `Args` 时显示 diff 预览（`internal/diffview` 的统一 diff）；
    - 按钮：逐项取 `Question.Options`（标签按 i18n 键翻译，颜色按 Category，Default 项为回车默认），不在前端写死选项；没有“拒绝并说明”（现有审批没有这种回答）；
    - “总是允许”或“总是拒绝”之后按配置出现第二张卡片（规则写到哪里），与终端的两步问答一致；
    - 子 agent 的问题：卡片标题带来源（“子 agent：修复解析器”）；
    - 记忆写入确认：作用域与内容预览，按钮同样取自 Options；
    - 被别的标签先回答时，卡片变为“已在另一个标签回答”，2 秒后收起；回合停止、会话关闭或被接管时卡片变为“已取消”。

13. 停止：回合进行中，输入框右侧“停止”，需要确认，等同 Ctrl-C。

14. 新会话对话框：
    - 目录：从已知项目里选，或输入绝对路径（必须已存在）；默认是当前浏览的项目；
    - 模型：`/api/info` 列出的模型，默认配置默认值；
    - 审批档位：与 `suga chat` 同一组取值，默认配置默认值；
    - 第一条消息：发出即创建会话并开始回合，页面跳到该会话。

15. 问题视图：
    - 顶部按类别的计数：工具失败、模型调用失败、模型重试、拒绝、中断、其他；点击类别筛选；
    - 列表每行：时间、回合号、类别图标、对象（工具名或模型名）、错误首行、次数（合并时）；展开显示每一次与全文；
    - 每行操作：“在时间线中查看”（跳到时间线并打开检查器）、“在对话中查看”（滚到对应回合）；
    - 含子 agent：开关打开时并入子会话的问题，行首标子会话标题；
    - 空状态：“这个会话没有记录到错误。”

### 键盘与可访问性

- 全部可用键盘操作：
  - `/` 聚焦搜索；
  - `j`/`k` 在回合间移动；
  - `[`/`]` 切换视图；
  - `Esc` 关闭检查器；
  - `g s` 回到会话列表。
- 焦点环用 `--accent` 2px，任何主题下都可见。
- 状态不只靠颜色：每种状态有图标与文字。
- 列表与时间线使用语义化结构（`nav`、`main`、`aside`、`ol`），屏幕阅读器能读出“回合 31，工具 shell_exec，成功，2.1 秒”。

## 安全、数据、运维与回滚

安全：

- 只绑回环地址，非回环直接报错。
- 每次启动生成随机 token，所有 API 都要；Host 校验防 DNS 重绑定；POST 校验 Origin；CSP 禁止外部脚本与外部连接。
- token 不写进 suga 的任何文件，不进日志；打印的地址里带 token 是为了打开页面，与 Jupyter 的做法相同。
- 浏览器把 token 存在该 origin 的 localStorage 里，会留在浏览器配置目录。残余风险：同一端口上之后起的其他本机服务能读到旧 token，但它已随 suga web 进程退出失效；本机其他用户读不到当前用户的浏览器配置。可以接受。
- 渲染：模型输出经 Streamdown 渲染，关闭原始 HTML（不渲染 markdown 里的 HTML 标签，脚本、事件属性因此不会出现），图片与链接只放行同源与 `http`/`https` 链接、外部图片不加载（Streamdown 的 harden 选项）；不使用 `dangerouslySetInnerHTML`。工具输出按纯文本显示。
- 写路径有四条：投递、网页对话（新建、续接、插话、停止）、回答待答项、接到网页；另有服务端自己的写入：空闲释放与退出时的 `Session.Close`（释放登记与锁、结算排队投递）。
  - 能力上限与本机终端相同：拿到 token 的人等价于能在本机终端运行 `suga chat`、`suga send`。token 只在打印的地址里出现，只绑回环，防线是 token、Host、Origin 三项，与 0.5 相同。
  - 网页对话的工具审批与 chat 同一套策略（`wiring.OpenSession` 组装的 `chatApprover`，规则按会话 cwd），审批档位只能取 chat 已有的值，网页不新增放宽审批的开关；“总是允许”写入的规则文件与终端相同。
  - 网页会话的 runtime 与 chat 同一组装（受保护配置、沙箱、目录边界、注入防护都相同）。新建会话的 cwd 必须是已存在的目录，不在网页上创建目录。
  - 待答项只能由持 token 的页面回答；回答只能是该问题 `Options` 里的某个 `Reply`（服务端校验），再由出处按终端回答行解析。
  - 接到网页只对空闲的 chat、suga web 会话有效，复用宿主核心的 takeover 检查；ACP 会话不提供。
- GR109：每条写路径的失败都返回给页面并写服务端日志；`Session.Close` 的会话锁与登记槽释放失败由宿主核心记 Warn（现有行为；claim 锁释放失败不记日志，它只在打开期间短暂持有，下次打开会重试，可接受），web 前端不吞错误；宿主交给前端的写入失败类 Notice 按“Notice 处理”写日志并推给页面。
- 浏览器关闭不等于会话停止：网页会话的回合在 `suga web` 进程里继续，待答项一直等。页面关闭后再打开能看到原状态；要停就点“停止”或退出 `suga web`。
- `inspect trace --web` 现在没有 token，改造后加上，属于收紧。

数据：

- 查看用只读句柄。网页会话的读写都经 `wiring.OpenSession` 组装的 runtime 与宿主核心，与 chat 相同，三层锁照常；`suga web` 本身不直写 store。
- 新装环境（库还不存在）：`store.OpenReadOnly` 失败时会话列表为空、显示空状态，不报错；第一次新建会话由 `OpenSession` 工厂建库，之后只读句柄重新打开（R6S-14）。
- 不改表结构、不迁移。新增的 origin 常量 `web` 只是取值，老版本读到未知 origin 按现有逻辑显示原值。
- 进程登记用宿主核心已有的多槽格式，本项不改；第一个网页会话占槽 0（`<pid>.json`），老版本看得到并按 chat 处理，`--takeover` 照常发请求；槽 n≥1 的网页会话老版本看不到（宿主核心设计已说明）。
- 读到存根时按需读 `bodies.jsonl`，不复制，不缓存到磁盘。

运维：

- `suga web` 是前台进程，Ctrl-C 退出，不做守护进程。
- 已知行为（与 chat 相同）：网页续接的会话从打开到空闲释放一直持有会话锁，期间 `suga run --session`（如 gofer 派发）的回合拿不到锁而失败。会话头对 origin 为 run、acp 的历史会话在发送前提示“续接后在空闲释放前，后台 run 会拿不到这个会话”。
- 资源：每个网页会话一套 runtime，各自启动配置的 MCP 服务器子进程和任务管理器；N 个网页会话就有 N 套，空闲释放（`Session.Close` 后 `wiring.Session.Close`，先停任务再关 runtime）回收。
- 日志：启动地址（不含 token）、投递结果、网页会话的接管与释放、5xx 错误。
- `suga web` 退出时停止其中所有回合（落库后退出，最多等 10s）；退出前若有回合在跑，终端提示“还有 N 个会话在运行，再按一次 Ctrl-C 停止并退出”。

回滚：

- 回退到上一版 suga 即可：本项不改表结构与 socket 请求格式，不迁移数据。网页新建的会话 origin 为 `web`，老版本照常能 `suga chat --resume`。
- `inspect trace --web` 的旧页面在一期删除。回退版本时它随旧版本回来。

构建：

- `make web` 需要 node 与 pnpm，构建到 `internal/webui/dist`（不进 git）；`make build`、`make install` 依赖它。
- 只用 `go build` 不需要 node，得到占位页。
- CI 新增前端 job：`pnpm install --frozen-lockfile`、vitest、`pnpm build`；Go job 不依赖它，用占位页编译。`release.yml` 先构建前端再构建 Go。

测试：

- Go 侧：
  - `internal/web` 的 HTTP 测试覆盖 token、Host、Origin、各接口与投递错误映射（投递用假 socket 服务）；
  - `internal/personal/store` 的 `EntriesPage` 覆盖跨回合边界、无 turn_id 条目、到头；
  - 流：新增条目与事件按序推送、游标续传不漏不重、ping、客户端断开后检查循环退出（不泄漏 goroutine）、服务退出时流关闭；
  - `internal/personal` 的时间线归类覆盖每个行类型与未知 kind；问题列表覆盖全部类别、占位错误文本取条目首行、合并计数、含子 agent；问题数与错误事件数各自的期望值固定；
  - web 前端（`internal/web` 的 hosts/frontend/loop_front/input/pending）：多个网页会话各占一个槽且按各自 cwd 组装（两个目录的会话：shell 目录、审批规则、目录外提问各归各的，照二期 `internal/cli/session_dir_test.go`）、发送开始回合、回合中插话与 follow-up 排队（`State.Queue` 计数）、`ReturnSteers` 交回、输入独占锁（收尾窗口里发送得到 `input_busy`，回合停在收尾窗口时插话不丢、follow_up 不卡）、停止、待答项（Options 校验、先到先得、取消、两个问题同时等待时重连都重发、rule_persist 第二问）、无页面时退回文字保留到重连、续接带 agent 的会话工具集不变与模型沿用、网页会话的 PreToolUse hook 拦截生效、`Run` 返回值三类分类、空闲释放（有后台任务时不释放）、被接管后关闭、退出时 Close；用假模型驱动，不经 HTTP；
  - `internal/cli` 的 `web.Deps.OpenSession` 工厂：`Dir` 取会话 cwd、agent 定义按 cwd 加载；
  - 宿主接入（假模型，不经 HTTP）：网页回合中终端 `--takeover` 被拒（`takeover_busy`）；回合中排 follow_up 加同步 Stop hook 时，hook 的 block 回复不丢、只运行一次；SessionStart 与 SessionEnd hook 都执行；回合停在收尾窗口（阻塞的 Stop hook）时插话得到 `input_busy`、文字留在输入框，之后再发只运行一次；回合中插话未被收下得到 `returned`，只运行一次且页面不回填；follow_up 之后紧接下一回合、退回插话成回合、回合中退出这三条路径不卡死（R9S-1，带超时断言）；`Run` 以错误返回后会话锁与登记槽释放；`hooks.stop_background` 打开时网页会话的 Stop hook 在后台；chat 续接沿用会话模型的用例在抽取前后都通过（R9G-2）；rule_persist 选空 `Reply` 默认项被接受；`register_failed` 出现在流与日志里；两个请求同时打开同一会话只打开一次；
  - CLI 至少一个测试经 `newCLI(...).RunWithArgs([]string{"web", "--no-open", ...})` 真实分发（GR110，web 命令阻塞，测试以 ctx 退出），另测 `inspect trace --web` 的分发；
  - `internal/web/layering_test.go` 守依赖方向（禁止清单见“代码组织”）；`internal/host/layering_test.go` 加 `internal/web`。
- 契约 fixture：Go 测试用 `BuildTraceView`、各 API handler 生成 JSON fixture 写到 `web/src/__fixtures__/`，并比对仓库里的版本，不一致即失败（`-update` 重写）。vitest 用这些 fixture 渲染各视图。这样“Go 数据 → 页面渲染”的契约检查保留下来。
  - 输入用固定时钟与固定 id 构造的内存 store，不读本机环境；
  - 输出前规范化：时间戳换成固定值、临时路径换成 `<TMP>`、版本换成 `<VERSION>`、map 键排序、路径分隔符统一为 `/`；
  - 环境视图的 fixture 由构造的 env 结构生成，不调用 `LoadLocalEnv`。
- 迁移用例：`traceweb_render_test.go` 现有的检查（各标签渲染不出现 `[object ...]`、空数据、长文本截断）逐条改写为 vitest 用例。
- 端到端（`test/ptye2e`，假模型，两平台）：
  - 查看与投递：`suga web` 启动后用 HTTP 客户端走一遍 info → projects → sessions → entries → body → messages，投递对端是真实 `suga chat`，确认消息进入会话记录；
  - 网页对话：新建会话 → 流里收到 delta（带 message_id）与 tool → 写工具触发待答项 → 回答“允许一次” → 回合结束，trace 里有审批事件；配置的 UserPromptSubmit、PreToolUse 与 Stop hook 在网页会话里被调用（trace 有 hook 事件，PreToolUse 拒绝的工具不执行）；
  - 接管两个方向：网页接走空闲的终端 chat（终端显示被接管并退出）；终端 `--resume --takeover` 接走网页会话；ACP 会话不能接到网页（409）；
  - `suga send` 投递到空闲的网页会话，直接开始回合；`suga ps` 列出网页会话（Kind web）；同一 `suga web` 里两个网页会话互不干扰；
  - 唯一性：网页会话开着时 `suga chat --resume` 被拒绝；`suga run` 回合中网页续接返回 `session_busy`；
  - 问题：假模型返回一次 5xx 后成功、一个工具失败，问题接口列出两条且类别正确。
- 反向验证：去掉 token 校验、Host 校验、Origin 校验、待答项的 Options 校验（安全）；去掉 `Claim`（唯一性：网页会话开着时 chat 续开不再被拒）；去掉 `EntriesPage` 的下界计算、流的游标续传、待答项的先到先得、空闲释放的后台任务判断；工厂不传 `Dir`（两目录会话的审批规则串到一起）；`CanAsk` 改为“有页面在看才可问”（无页面时待答项不再等待）；`TakeFollowUp` 恒返回空（回合中排队的 follow_up 不再执行）；`TurnStarted` 不调 `SetSteerable`（回合中 `send --steer` 不再插入）；`returned` 改回回填输入框（重复执行用例失败）；去掉输入独占锁（收尾窗口插话丢失、follow_up 卡住的用例失败）；`host.Open` 不传 `SetCallRewriter`（网页会话 PreToolUse 拦截用例失败）；续接不调 `applyAgent`（只读 agent 会话的工具集用例失败）；对应测试必须失败。
- 前端：vitest + Testing Library 覆盖输入框按 `host` 切换（含 acp）、待答项卡片按 Options 渲染按钮与两步问答、逐字区按 message_id 归并并被落库条目替换、问题视图的分组与跳转。

## 决策

- D1 入口：新子命令 `suga web`，`inspect trace --web` 改为复用它（用户 12-11）。
- D2 前端栈（1.1 改写；用户 12-14“suga 也可以调整下不一定要使用 gofer 一样的，选最优最合适的”）：React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui（Base UI 底座）+ TanStack Router（hash 路由）/ Query / Virtual + Streamdown（Shiki 按需、JS 正则引擎）+ Lucide + `@fontsource`（IBM Plex）；pnpm，vitest + Testing Library。与 xhen 网页同栈（xhen 设计 W1，原型已验证）。理由：
  - 网页对话的核心是逐字输出 markdown，Streamdown 为流式场景处理未闭合的 markdown，marked 方案每个增量整段重解析；
  - 待答项卡片、对话框、检查器抽屉、键盘焦点用 shadcn（Base UI）的可访问组件，代码复制进仓库，不绑运行库；
  - xhen 与 suga 网页都渲染 suga 会话，同栈让写法、经验与日后可能的共用组件互通；
  - 体积：React 比 Vue/Svelte 大，但前端嵌在本机二进制里、只走回环，不是约束。

  不取 xhen 的：connect-es/connect-query（suga 是 JSON 加 SSE 文本流）、PWA、mygo 桌面壳、三套主题与 Motion（suga 只有一处主动动效，CSS 过渡即可）。备选：沿用 Vue（与 gofer 一致，但流式 markdown 与组件生态弱于 React）、Svelte 5（体积小，chat/流式生态弱，homepagex 在用）、Solid（生态小），不选。构建产物不进 git、嵌入方式与 gofer 相同（用户 12-11）。
- D3 范围：不分期，一期交付浏览、详情、时间线、问题、上下文、分析、环境、网页对话、投递与接管（用户 12-12“不分 2 期了，第一期就把 chat 加上”）；其余按“落地与后置”。
- D4 界面：本文一次定稿全部屏幕（用户 12-11“UI 设计按最全的来”）。
- D5 鉴权：回环、每次启动的随机 token、Host 校验、Origin 校验（沿用 10-14 调研结论）。
- D6 旧页面：一期删除 `traceweb.html` 与 node DOM 测试，前提是“旧页面对照”逐项通过；`BuildTraceViewSince`、`AnalyzeTrace` 等读层保留并复用；契约检查改为 Go fixture + vitest。
- D7 实时：服务端推送的流（用户 12-11 同意），只为打开详情的会话建立；库内新增按游标续传；网页会话另推 delta、tool、turn、pending、notice 五类进程内事件，不续传。不建跨进程事件总线（SR1405）。
- D8 视觉：状态色语义与 gofer 一致，底色与强调色不同；最有辨识度的元素是回合脊线。
- D9 网页对话的宿主：`suga web` 进程经宿主核心托管会话（原路线 C）；取消“chat 进程内起 HTTP”（原路线 B）。理由：
  - 宿主语义都在 `internal/host`，web 只是又一个前端；路线 B 要让一个会话同时绑终端与网页两个前端，宿主核心目前一个会话只绑一个 Frontend（多前端同连已后置）；
  - 终端开着的会话可以“接到网页”，覆盖了路线 B 的主要用途；代价是终端开着时网页看不到逐字输出、不能在网页回答审批。
- D10 进程登记（0.7 改写）：沿用宿主核心的多槽登记，每个网页会话一个槽、一个 socket，本项不改 `internal/personal/process`。0.6 的“共用 socket 按 session_id 分发”与“按 pid 清理全部登记”取消。
- D11 待答项回答语义（0.7 改写）：web 前端实现 `host.Frontend.Ask`，按 `tools.Question` 的 Kind 与 Options 渲染，回传所选项的 `Reply`；解析、规则持久化、记忆确认都由出处与 chat 同一实现完成；runtime 用 `wiring.OpenSession` 组装（`Dir` 为会话 cwd），审批策略与 chat 相同。网页不另写审批策略。
- D12 问题与错误（用户 12-12；0.7 改口径）：问题列表在 `internal/personal/issues.go` 计算，网页问题视图与 `inspect trace` 文本输出共用；会话列表用“错误事件数”，与“问题数”分开命名；不声称与 `AnalyzeTrace` 字段相等。
- D13 回合驱动下沉（0.7 新增，0.8 改写）：会话循环与回合驱动由宿主核心二期下沉为 `host.Session.Run(LoopFront)`（v0.68.0，用户 12-14 批准二期设计与计划），chat 与 web 共用，web 只实现循环回调，见“会话循环”。备选是 web 前端照 `chat_turn.go` 另写一份：hooks、held 消息、Stop 续跑等语义会在两处分叉，正是 0.6 的 R6S-2；不选。chat 的改动与行为基线已在二期完成，本项不再改 chat。

## 待确认事项

- Q1（已定，用户 12-11）：默认列出全部项目，启动目录所在项目展开在最上面。
- Q2（已定）：IBM Plex Sans 加 Plex Mono。
- Q3（已定）：手机布局进一期；用量视图、英文界面后置。浅色主题与明暗切换随批准 1.1 时的确认进一期（用户 2026-12-14 问“还是带明暗两个色切换吗”，原型已实现；默认跟随系统，可手动切换）。
- Q4（已定，用户 12-14 批准宿主核心二期）：D13 回合驱动下沉，由二期完成。
- Q5（0.6，推荐已写入，待用户确认）：终端开着的会话，网页只投递或“接到网页”，不在网页上同时回答该会话的审批（D9 的代价）。ACP 会话只投递，不提供接到网页。
- Q6（0.6，推荐已写入，待用户确认）：网页对话一期不做图片附件、斜杠命令、会话中切换模型，界面留位置后置。
- 原型：[suga-web-prototype](2026-12-11-suga-web-prototype.html)（静态假数据，单文件）。0.6 已补问题视图、待答项卡片、新会话对话框与输入框的宿主切换；进入计划前同步（0.7–0.9 的变化）：待答项去掉“拒绝并说明”、加 rule_persist 第二张卡片、输入框加 acp 宿主、会话列表的数字改为错误事件数、去掉旧分期标签（R6G-12）。

## 结论与人工计划 Gate

本设计确定 suga web 的全部界面与一期（含网页对话与问题视图）的后端方案：0.7 把后端改为接宿主核心（v0.67.0），0.8–1.0 按二期（v0.68.0）的 `Session.Run`、`LoopFront`、`wiring.OpenSession` 与 State 落实，`internal/host` 只加 `KindWeb` 别名与注释，`internal/chat` 不改。

评审（[ledger](../review/2026-12-11-suga-web/review-ledger-r07.json)，scope-reset 后 3 轮）：

- 第 1 轮（0.7）、第 2 轮（0.8）两轴 BLOCKED；第 3 轮（0.9）standards PASS，spec 余 1 条 `CORE_BLOCKING`：R9S-1（输入锁未写放锁点，连续回合与回合中退出会卡死）。
- 用户 2026-12-14 选择接受 R9S-1 的风险（“1”），ledger 状态 `RISK_ACCEPTED`。1.0 按 R9S-1 及第 3 轮其余更正项修订，属未复核修订（摘要见修订记录 1.0 行）。
- 实施计划须在“风险”一节逐项引用 R9S-1，转为任务：输入锁按 1.0 写法实现，三条卡死路径的超时用例与反向验证。
- 仪式成本：3 轮，评审报告 1312 行，被评文档约 930 行。
- 1.1 按用户意见把前端栈改为 React（D2），属用户指示的未复核修订，只涉及前端工程与渲染安全一节，后端与界面不变。

请求：批准设计 1.0。批准只授权编写实施计划，不授权实施。

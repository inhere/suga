<!-- template_id: plan; template_version: 1.3.1 -->
# suga web 一期 实施计划

> 状态：Approved 0.3（用户 2026-12-15：“已批；开始实施吧”）/ 实施完成（2026-12-16）
>
> 关联 issue：suga-lrqy（web）、suga-p5rx（会话浏览）；设计 [suga web 设计](../design/2026-12-11-suga-web-design.md)（Approved 1.1）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-14 | Claude | 初稿：8 个波次 24 个任务；先只读后端与 HTTP，再流、网页会话宿主（含 R9S-1 输入锁）、投递与接管，然后前端工程与构建、旧页面对照删除，最后端到端与完成 Gate |
| 0.2 | 2026-12-14 | Claude | 按第 1 轮评审（[spec](../review/2026-12-14-suga-web-plan/plan-spec-review.md) BLOCKED、[standards](../review/2026-12-14-suga-web-plan/plan-standards-review.md) PASS）修订，修法均回到代码核对：<br>- WPS-1：T13 `Run` 返回后第一步 `runReturned()`；web 自己发起 `Close` 前 `beginClose()` 置 closed（T11、T13）；T14 发送遇自身释放时等释放完再开；加阻塞 SessionEnd hook 用例与反向验证；<br>- WPS-2：新建与续接都调 `setDispatch`（T10），加项目 agent 定义按目录的用例与反向验证；<br>- WPS-3：收尾窗口改用“follow_up 加阻塞 UserPromptSubmit hook”构造；Stop 等待中发送另写 `started` 断言（T11、T14）；<br>- WPS-4：`Claim` 反向验证改为“网页续接得 `host_changed`、接管成功；去掉后变 `session_busy`、接管失败”（T14、T22）；<br>- WPS-5：分开停止信号 ctx 与会话基础 ctx（接口、T05、T07、T13），加“退出时回合 cancelled 而非 Interrupted”用例；<br>- WPS-6：`web.ErrNoStore` 由 `deps.go` 定义，cli 按 `fs.ErrNotExist` 映射（T05–T07、T10）；<br>- WPS-7：`--json` 末尾追加一行 `kind:"issues"`，`--turn` 下只含本回合（T04）；<br>- WPS-8：`suga web [session]` 经新增 `personal.ResolveSessionSelector` 解析（T06、T07）；<br>- WPS-9：`openBrowser` 改为包级变量（T07）；<br>- WPS-10：T21 grep 排除 `_test.go`；T02 用现有用例名；T07 测试文件改为新增；<br>- WPS-11：`turn_end` 只由 `Event(EventTurnEnd)` 产生，`TurnEnded` 只写日志（T11、T12），加“恰好一条”用例；<br>- WPS-12：`carryResume` 拆成 `carryResumeModel` 与 `carryAgent`，基线用例经 `RunWithArgs` 加 `openSession` 替身（T09）；<br>- WPS-13–22 建议：13、14、15、16、17、18、19、20、21、22 均采纳（见各任务）；<br>- WPG-1：`host_or_non_offline_action=REQUIRED` 并写覆盖面；WPG-2：T22 加 `TestWebCtrlC`；WPG-3：T17/T18 按文件跑、T21 去掉前端检查；WPG-4：`IN` 按 `?` 占位；<br>- WPG-5–10：T24 只跑 suga-verify 加它不含的检查；行数命令加 `--diff-filter=d`；CAP-06/15 列内容修正；layering 加 `internal/hooks`（非测试）；T08 直接用计数器；输入证据与 baseline 更新 |
| 0.3 | 2026-12-14 | Claude | 按第 2 轮评审（[spec](../review/2026-12-14-suga-web-plan/plan-spec-review-r2.md) PASS、[standards](../review/2026-12-14-suga-web-plan/plan-standards-review-r2.md) PASS）的纠正项：WPG2-1 T13 收尾用例与反向验证按被接管、服务退出拆成两条（分别守 `runReturned`、`beginClose`）；WPS2-1 T04 同步更新 `TestTraceCommand/turn_filter_with_json` 的行数断言；WPG2-2 补 CAP-16（会话选择器）；采纳 WPS2-3 `beginClose` 锁内复核空闲、WPG2-3 单条 `turn_end` 反向验证。0.3 未再经评审，在计划 Gate 披露 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与评审预算

- 思考模式：`RIGOROUS`。
- 核心目标：按已批准设计 1.1 交付 suga web 一期：`suga web` 本机页面浏览与完整查看会话、时间线与问题、上下文/分析/环境视图；网页对话（新建、续接、逐字、待答项、插话、停止）；对终端开着的会话投递与接到网页；`inspect trace --web` 并入新页面并删除旧单页；深浅两套主题（默认跟随系统、可手动切换，用户 2026-12-14）。
- scope freeze：设计“范围与非目标”与“落地与后置”表的一期列；后置列（用量视图、英文界面、`j`/`k` 等键、虚拟滚动、图片附件、斜杠命令、切换模型）不实施。新增 Module 只有下文 Capability Discovery 列出的三项。
- 暴露度：Full（设计已定：公开仓库与 `release.yml`、新增本机 HTTP 监听、网页能跑回合与回答审批，改变安全边界，SR1409）。
- review budget：计划评审为两轴（spec、standards）独立评审，建 review ledger（schema 2.2.0）。第 1 轮两轴全 PASS 且无 `CORE_BLOCKING` 即止；第 2 轮起每开一轮都须对应上一轮仍开放的 `CORE_BLOCKING`；只有上一轮全 PASS 且含 `user_visible_effect: true` 的 `CORE_CORRECTIVE` 时可做一轮纠正确认轮。
- 停止条件：第 2 轮或之后仍有 `CORE_BLOCKING` 时停下，向用户列出开放 ID、一句话场景、再评一轮能防住什么与仪式成本，由用户三选一（再评一轮 / scope-reset / 接受风险）。实施中出现设计未覆盖的用户可见变化即 `Semantic Amendment`，停并回到计划评审。

## 目标与完成定义

完成时（均可观察）：

1. `suga web [session] [--addr] [--no-open]` 启动，只绑回环，打印并打开带 token 的地址；`session` 接受 id、id 前缀或短名；所有 `/api/*` 校验 token、Host，POST 校验 Origin；静态资源带设计给定的 CSP 与 `nosniff`。
2. 设计“接口”表的 17 个接口全部实现，错误体为 `{error:{code,message}}`，错误码与“投递”“网页对话”两节的映射表一致；会话流按游标续传不漏不重。
3. 网页会话经 `host.Open`（Kind `web`）托管、由 `Session.Run(web LoopFront)` 驱动；R9S-1 的输入锁按设计 1.0/1.1 写法实现，三条卡死路径的超时用例与反向验证通过；`Run` 返回与 web 自己发起关闭时的发送不会被收下后丢失（见“风险”）。
4. 前端工程 `web/`（自 `spike/web-ui/` 迁入）实现“落地与后置”表一期列全部视图、深浅主题与三档布局；按路由分包，正式构建不含假数据；`make web` 产物嵌入 `internal/webui`，`go build` 只得占位页。
5. 旧 `traceweb.html`、node DOM 测试与 `traceweb.go` 的 HTTP 部分删除；“旧页面对照”7 行逐项在新页面有对应位置；契约 fixture（Go 生成 → vitest）在 CI 跑。
6. 设计“测试”一节的 Go 单测、宿主接入用例、CLI 分发、layering 守卫、端到端（两平台）、前端 vitest 全部通过；设计列出的 17 项反向验证、R9S-1 的反向验证与本计划补充的反向验证（`runReturned` 顺序、新建会话 `setDispatch`、两次 Ctrl-C）逐项“去掉即失败、恢复即通过”。
7. 完成 Gate：suga-verify 工作流（Linux race、CI 模拟、gofmt/vet/staticcheck、Windows `go test ./...` 与 ptye2e、容器伪终端冒烟）与 `pnpm -C web test`/`build` 通过；本计划新增或改动的 Go 文件都 ≤1000 行；CHANGELOG“[未发布]”已写；`spike/` 已删除。

## 范围、排除项与授权

范围（与设计“代码组织”一致；另含闭合 WPS-8 新增的 `internal/personal/shortname.go`，见 CAP-16）：`internal/web/`（新）、`internal/webui/`（新）、`web/`（新，自 `spike/web-ui/` 迁入）、`internal/cli/`（`web.go`、`trace.go`、续接沿用抽取、OpenSession 工厂、`sessions.go` 的默认来源）、`internal/personal/`（`trace_timeline.go`、`issues.go`、`session_origin.go` 常量、`shortname.go` 选择器解析、`traceweb.go` 删 HTTP 部分）、`internal/personal/store/`（只读查询、存根长度访问器、错误计数、`session_origin.go`）、`internal/personal/process/slots.go`（`KindWeb`）、`internal/host/open_options.go`（`KindWeb` 别名与注释）、`test/ptye2e/`、`Makefile`、`.gitignore`、`.github/workflows/go.yml`、`.github/workflows/release.yml`、README（中英）、`docs/usage/`、`CHANGELOG.md`、删除 `spike/`。

排除：

- `internal/chat`、`internal/acpserver`、`internal/wiring` 不改（chat 行为由宿主核心二期守住）；`internal/host` 只加 `KindWeb` 与注释；
- 不改表结构、不迁移、不改 socket 请求与登记格式、不改 `suga send`；
- 设计“落地与后置”表后置列；多用户、远程访问、守护进程；gofer web 与 xhen 不改；
- 不新增 Go 依赖（`go.mod`/`go.sum` 不变）；前端依赖只取设计 D2 列出的栈及其测试工具（vitest、Testing Library、jsdom）。

授权：

- 计划批准只授权按本计划实施与本地提交（含 `.gofer/tracker` 变更）；每个任务单独提交，worktree 合并由监督会话在主机做。
- push、打 tag、发版 v0.69.0、安装到主机、上传内网、重载 gofer 都不在本计划内，另经外部动作 Gate 单独授权（见“人工 Gate”）。
- 主机与联网动作（计划批准即覆盖，均不出本机仓库、不推远端）：主机 gofer exec job 跑 Windows 测试、ptye2e 与 `make build`；主机建 worktree 与合并；T24 的 suga-verify 工作流（含主机步骤）；`pnpm install --frozen-lockfile` 从包源联网拉依赖。`corepack enable pnpm` 会改动本机 Node 安装：只在 T19 前置确认发现缺 pnpm 时，由用户决定是否执行（见 fail-closed）。

- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：[suga web 设计](../design/2026-12-11-suga-web-design.md) Approved 1.1，批准于提交 `e99e53b7`。批准：用户 2026-12-14“批准设计，进入写实施计划阶段”；同日补充浅色主题与明暗切换进一期（默认跟随系统、可手动切换）。提交 `09bfb52e` 对设计只更正两处笔误（删除一条与上文重复的 ACP 输入框条目、`internal/host/layering_test.go` 改为“已含”），属元数据纠正，不改语义、不升版本。
- 设计评审：[review ledger](../review/2026-12-11-suga-web/review-ledger-r07.json)（schema 2.2.0，status `RISK_ACCEPTED`，`accepted_blocker_ids: [R9S-1]`）；第 3 轮 [spec](../review/2026-12-11-suga-web/r09-spec-review.md)（BLOCKED，R9S-1）、[standards](../review/2026-12-11-suga-web/r09-standards-review.md)（PASS）。设计 1.0/1.1 为未复核修订。
- 计划评审第 1 轮（Draft 0.1，`09bfb52e`）：[spec](../review/2026-12-14-suga-web-plan/plan-spec-review.md)（BLOCKED：WPS-1、WPS-2）、[standards](../review/2026-12-14-suga-web-plan/plan-standards-review.md)（PASS）；处理见修订记录 0.2。
- 宿主核心二期：[二期计划](2026-12-14-session-host-core-phase2-plan.md)（COMPLETE，v0.68.0），提供 `Session.Run`、`LoopFront`、`InputSource`、`ExitHooks`、`wiring.OpenSession`、`State`、`Question.ID`。
- 原型：`spike/web-ui/`（提交 `283f532a`，React，假数据，file:// 单文件 IIFE 构建）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 按回合分页取条目 | `store.ListEntries`（只升序加 `SinceSeq`）、`EntriesAround`、`RecentEntries` | 否：没有向前翻页、不按回合定边界 | `store` 加只读查询 `EntriesPage` | OWNER_EXTENSION | 无回合边界与无 turn_id 条目的区间取法 | 只读，不改表；与 `ListEntries` 共用 `scanEntry` |
| CAP-02 | 存根正文长度 | `Entry.Stub`、`bodyRef`（未导出）、`BodyRef.Len` | 否：长度未导出 | `Entry` 加访问器 | OWNER_EXTENSION | 页面要显示“共 N KB” | 不导出 `bodyRef` 本身 |
| CAP-03 | 按会话错误事件数 | `store.ListEvents`、`AnalyzeTrace.ToolErrors` | 否：逐会话全量读事件太重，口径不同 | `store` 加聚合查询 | OWNER_EXTENSION | 会话列表需要一次取全部计数 | 口径固定为 status=error，单测守住 |
| CAP-04 | 网页时间线归类与摘要 | `personal/timeline.go` 的 `BuildTimeline`、`traceweb.html` 的 JS 归类、`AnalyzeTrace` | 否：`BuildTimeline` 是“关键时刻”，JS 将删除 | `personal` 新文件 `trace_timeline.go` | OWNER_EXTENSION | 归类须在 Go 侧供 API 与 fixture | 与 `BuildTimeline` 不复用、前缀 `TraceTimeline` 区分 |
| CAP-05 | 问题列表 | `AnalyzeTrace` 的 `ToolErrors`、`FailedAttempts`、`ShellFailures` | 否：口径不同（含 denied、无用量尝试） | `personal` 新文件 `issues.go` | OWNER_EXTENSION | 网页与 `inspect trace` 共用一份 | 不改 `AnalyzeTrace` |
| CAP-06 | 来源 `web` 与登记 Kind `web` | `store/session_origin.go`、`personal/session_origin.go`、`process/slots.go` 的 `KindChat` | 否：常量体系无 web 取值 | 加常量与 host 别名 | OWNER_EXTENSION | 常量体系无 web 取值 | 无 |
| CAP-07 | 续接沿用模型、agent、dispatch | `cli/run.go` `runPersonalWithOptions` 内联、`agent_flag.go` `applyAgent`/`setDispatch` | 否：内联在 chat 流程、夹着 `guardResumeCwd` | 抽为两个共用函数（守卫前、守卫后） | OWNER_EXTENSION | web 不能走进程目录守卫 | chat 与 web 共用一份，chat 基线守住 |
| CAP-08 | 网页会话 runtime 组装 | `wiring.OpenSession(SessionSpec{Dir})` | 是 | `internal/cli` 工厂把结果填进 `host.OpenOptions` | DIRECT_REUSE | none | web 不 import wiring |
| CAP-09 | 会话托管、循环、提问、State | `host.Open`、`Session.Run`、`LoopFront`、`InputSource`、`ExitHooks` | 是 | web 前端实现接口 | DIRECT_REUSE | none | 宿主语义不在 web 复制 |
| CAP-10 | HTTP 服务、鉴权、只读 API、流 | `personal.ServeTraceView`（单页只读、无 token）、gofer 的 server（他仓库） | 否 | 无既有 owner 可扩展：`personal` 是领域包，设计要求移出 HTTP | MINIMAL_NEW_MODULE | 见 NC-01 | `ServeTraceView` 在 T21 删除 |
| CAP-11 | 嵌入前端产物 | gofer `internal/webui/embed.go`（他仓库，不能 import） | 否 | 照写一份薄包 | MINIMAL_NEW_MODULE | 见 NC-02 | 只做 embed 与占位页 |
| CAP-12 | 前端工程 | `traceweb.html`、`spike/web-ui/` | 部分：原型界面迁入 | 自原型迁入新目录 | MINIMAL_NEW_MODULE | 见 NC-03 | `spike/` 在 T24 删除 |
| CAP-13 | 投递与接管 | `process.ScanDir`/`ResolveScan`/`Send`、`OpenOptions.Takeover` | 是 | none | DIRECT_REUSE | none | 不改 socket 格式 |
| CAP-14 | 待答项 diff | `internal/diffview` | 是 | none | DIRECT_REUSE | none | 与终端同一份 |
| CAP-15 | 流传输 | 仓库无 SSE 实现；第三方 SSE 库 | 是：stdlib `net/http` + `http.Flusher` | none（handler 写在 `internal/web/stream.go`） | DIRECT_REUSE | none | 不加依赖 |
| CAP-16 | 会话选择器（完整 id / 唯一前缀 / 短名） | `process.Resolve`（只解析在线登记的会话）；`personal.ResolveSessionID`（只按 id 前缀）；chat 的 `-r` 选择器（交互式） | 否：前两者不覆盖离线会话的短名，选择器是交互 UI | 在 `internal/personal` 原位扩展：新增 `shortname.go` 的 `ResolveSessionSelector`，内部先调 `ResolveSessionID` | OWNER_EXTENSION | 离线会话按 meta `short_name` 解析无现成函数 | 只此一处实现；`ResolveSessionID` 不复制 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NC-01 | CAP-10 | `internal/web`（HTTP、DTO、流、web 前端） | `internal/personal/traceweb.go`、`internal/acpserver`（另一个前端）、`internal/cli` | `ServeTraceView` 无 token、无写路径、无流 | 放进 `personal` 违反“领域包不含 HTTP”；放进 `cli` 违反入口薄（GR107）；放进 `acpserver` 混两种协议 | 需要一个只依赖 host/personal 的协议转换层 | 唯一 owner `internal/web`；生命周期随 `suga web` 进程 | 删除测试：去掉它则 `suga web`、`inspect trace --web` 都无服务，设计核心目标 1–4 全部失效；不与 acpserver 合并（设计“代码组织”） |
| NC-02 | CAP-11 | `internal/webui`（`embed.go` 与 `dist/placeholder.html`） | gofer `internal/webui`、直接在 `internal/web` 内 embed | 跨仓库不能 import | 放进 `internal/web` 会让 HTTP 测试依赖构建产物 | embed 路径必须固定在包目录下 | 唯一 owner `internal/webui`；构建产物不进 git | 删除测试：去掉则二进制无页面；可并入 `internal/web` 但设计选独立包，不合并 |
| NC-03 | CAP-12 | `web/`（React 工程） | `traceweb.html`（原生 JS 单页）、`spike/web-ui/` | 单页无法承载对话、主题、分包 | 原型是 file:// IIFE 与假数据，不能直接作产物 | 设计 D2 定栈与目录 | 唯一 owner `web/`；`spike/web-ui/` 迁入后删除 | 删除测试：去掉则无界面；`spike/` 与 `traceweb.html` 合并进它后删除 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 跨进程事件总线 | CAP-15 | SR1405/D7：终端会话只推落库内容，不需要；删掉不影响任何验收 |
| `internal/webhost` 包 | CAP-09 | 设计 0.7 取消：宿主语义在 `internal/host`，web 前端放 `internal/web` 即可 |
| 第三方 SSE / WebSocket 库 | CAP-15 | stdlib 足够；EventSource 不能带头，页面用 fetch 读 |
| 保留 node DOM 渲染测试 | CAP-12 | D6：改为 Go fixture + vitest，旧页面删除后它无对象 |
| 一期引入 TanStack Virtual | CAP-12 | 虚拟滚动在“落地与后置”表为后置；一期按 64KB 分块追加，不加依赖 |
| `internal/web` 自读 hooks/配置 | CAP-08 | `StopBackground`、审批档位、模型列表经工厂与 `Deps` 注入，避免 import wiring/hooks（T05 layering 守住非测试 import） |

## 前置检查与 fail-closed 条件

workspace baseline（2026-12-14，Draft 0.2 修订时）：

- Git root：`inhere-tools/suga`；branch `main`；HEAD `a986585a`（docs(review): suga web plan 0.1 round 1）。
- `git status --short`：` M .gofer/tracker/issues.jsonl`（tracker，不属于本计划，preserved）；本计划文件为本次 0.2 修订的未提交改动（in-scope）。
- 本地领先 origin 的都是设计、评审、计划与原型提交；`internal/web`、`internal/webui`、`web/` 尚不存在；`.gitignore` 第 9 行 `dist/` 已覆盖 `internal/webui/dist`。
- 依赖：Go（容器与主机）；node 24 与 pnpm（容器已有；主机与 CI 在 T19 前确认）；`gopty/ptytest`；无新增 Go 依赖。
- expected paths/symbols：见各任务“文件”与“接口”；是 planning evidence，实施发现按 implementation-discovery 四类处理。

统一约定：

- 运行目录：Git root `inhere-tools/suga` 对应的 worktree（下文命令都相对它）。Go 测试环境 `TMPDIR=/tmp/sgotmp GOWORK=off`；不 export `GIT_DIR`/`GIT_WORK_TREE`；不 `git stash`/`reset`/`checkout -- <path>`。
- Windows：经主机 gofer exec job，`gofer job run -p my-tools-dev -a exec --runner local --sync --cwd <worktree 相对路径> --plan <gofer plan> -- go test <包>`；ptye2e 用 `git clone -c core.autocrlf=true` 的副本（与 CI 的 CRLF 一致）。
- ptye2e：`go test -tags ptye2e ./test/ptye2e/ -run '<正则>' -timeout 30m -v`，输出必须列出所跑用例名；全量不带 `-run`、`-timeout 60m`。
- 前端：`pnpm -C web install --frozen-lockfile`、`pnpm -C web test`（vitest run）、`pnpm -C web build`、`pnpm -C web typecheck`；按文件跑：`pnpm -C web test -- <文件或目录>`。
- 测试粒度（SR1407）：任务内跑 focused 用例（Go `-run` 指定用例名，前端按文件）；包级与全量在波次末各一次（W2、W4、W6 末：容器 `go test -race ./...`、Windows `go test ./internal/web/ ./internal/cli/ ./internal/personal/...`；W6 末另跑 `pnpm -C web test && pnpm -C web build`）。例外写在任务里。新增用例名在任务里写为“新增”，进度记录“输出列出所跑用例名”（防 `-run` 空跑）。
- 行数：每个任务完成标准都含“本任务改动的 `*.go` 都 ≤1000 行”（`git diff --name-only --diff-filter=d <上一合并> -- '*.go' | xargs -r wc -l`）；`internal/web` 按设计文件划分，超过时按职责再拆（如 `api_sessions_list.go`）。
- 反向验证：临时去掉被测逻辑（须能编译，筛输出确认不是 `[build failed]`），对应用例失败，恢复后通过；记录“去掉什么 → 哪个用例失败”到进度。
- 基线回放（只 T09）：新增 characterization 用例只经 `newCLI(...).RunWithArgs` 入口，先在基线提交上运行（容器 `git archive <基线> | tar -x -C <WP>/tmp/suga-web-base-t09`；Windows autocrlf clone 后 checkout），输出列出用例名。
- 每个任务：主机建 worktree `.worktrees/web-<任务>`（分支 `web/<任务>`，基于上一个任务的合并提交）；子 agent 只在该 worktree 改动；监督会话审查（`git diff --stat` 删除行、注释保留、分层）后在主机合并，确认 `merge_rc=0`、`is_ancestor=0` 再清理；合并前先提交 tracker 变更。
- 派给子 agent 的任务书写明：不做无关重排、不删注释、不用 `web_fetch`、不改 `go.mod`/`go.sum`、`--sync` 等结果不起空等后台任务；守住 layering 测试（`internal/web`、`internal/host`、`pkg/agentcore`）、单文件 ≤1000 行、测试用 `goutil/x/assert` 与 `t.Run`、GR108（不复制宿主语义）、GR109（写路径不吞错误）、G021–G024 与 idevstd 规范；公开仓库不写本机路径与主机名。

fail-closed：

- T09 的 chat 续接基线用例在基线提交上不通过：停，修用例，不改实现；抽取后需要改断言才能通过：停，视为行为变化（`Semantic Amendment`）。
- 任一反向验证“去掉即失败”不成立：补用例后再合并。
- R9S-1 三条卡死路径任一用例超时：停在 T11/T14，不合并。
- ptye2e 任一平台失败且重跑一次仍失败：停在该任务。
- 发现需要改 `internal/chat`、`internal/wiring`、socket/登记格式或表结构：`Semantic Amendment`，停。
- 主机或 CI 没有 pnpm：停在 T19，交用户决定是否 `corepack enable pnpm`（改动本机 Node 安装）或另装。

## 波次与依赖

| 波次 | 内容 | 任务 |
|---|---|---|
| W1 | 只读后端：store 查询与计数、来源与 Kind、时间线归类、问题列表 | T01–T04 |
| W2 | HTTP 服务与只读 API、`suga web` 命令、`inspect trace --web` 改接 | T05–T07 |
| W3 | 实时流 | T08 |
| W4 | 网页会话宿主：续接抽取（先基线）、工厂、输入锁、前端与待答项、会话表、对话接口 | T09–T14 |
| W5 | 投递与接管 | T15 |
| W6 | 前端工程、嵌入与构建、CI | T16–T19 |
| W7 | 契约 fixture、旧页面对照与删除 | T20–T21 |
| W8 | 端到端、文档、完成 Gate | T22–T24 |

排序理由：W1 是纯只读领域代码，W2–W3 依赖它；W4 依赖 W2 的服务与 W3 的广播入口；投递（W5）复用 W4 的 `host` 判定与会话表；前端（W6）需要真实 API 与流才能去掉假数据；旧页面删除（W7）以新页面对照通过为前提（D6）；端到端与 Gate 最后。任务按编号串行合并；T16 可在 T08 合并后与 W4 并行起步（只用只读接口），合并顺序仍按编号。

## 接口（其他任务依赖，签名以此为准）

```go
// internal/personal/store/entries_page.go（T01）
type EntryPage struct {
    Entries       []Entry // seq 升序，存根不展开（同 NoHydrate）
    NextBeforeSeq int64   // 下一页游标；0 = 到头
}
// beforeSeq<=0 表示从末尾取；turns<=0 取 20。规则见设计“条目分页”1–4。
func (s *Store) EntriesPage(ctx context.Context, sessionID string, beforeSeq int64, turns int) (EntryPage, error)
// StubBodyLen 是外置 entry JSON 的字节数（body_ref 的 Len，非正文文本长度，页面按近似值显示）；非存根或已展开返回 0, false。
func (e Entry) StubBodyLen() (int64, bool)

// internal/personal/store/error_counts.go（T02）
// 每个会话 status='error' 的事件数，只含 >0 的会话；ids 为空 = 全部会话；IN 列表按 len(ids) 生成 ? 占位、以参数传入。
func (s *Store) SessionErrorEventCounts(ctx context.Context, ids []string) (map[string]int, error)
const OriginWeb = "web" // store/session_origin.go；personal.OriginWeb 同值再导出

// internal/personal/process/slots.go、internal/host/open_options.go（T02）
const KindWeb = "web"                   // process
const KindWeb = personalprocess.KindWeb // host 别名

// internal/personal/trace_timeline.go（T03）
type TraceTimelineKind string // 15 类行加 other，共 16 个取值：turn|model|tool|denial|agent|task|context|schedule|hook|steer|local_command|guard|session|approval_rule|memory|other
type TraceTimelineRow struct {
    Kind                          TraceTimelineKind
    EventID                       int64
    SessionID, TurnID             string
    EventKind, Name, Status       string
    Error                         string // 首行
    Source                        string // turn_input 来源，原样
    StartedAt                     time.Time
    DurationMs, TTFTMs, WaitMs    int64
    Issue, Retry                  bool
    Attrs                         map[string]any
    EntrySeqs                     []int64
}
type TraceTimelineSummary struct {
    Turns, ModelCalls, ToolCalls   int
    ApprovalWaitMs                 int64
    ToolErrors, ModelErrors, Retries int
    SlowestTool                    string
    SlowestToolMs                  int64
    CostUSD                        float64 // 只取 model 事件 attrs.cost_usd
}
func TraceTimelineRows(events []store.Event, entries []store.Entry) []TraceTimelineRow
func TraceTimelineSummarize(rows []TraceTimelineRow, a *TraceAnalysis) TraceTimelineSummary

// internal/personal/issues.go（T04）
type IssueCategory string // tool_failed|shell_exit|model_failed|model_retry|denial|interrupted|other
type Issue struct {
    Category          IssueCategory
    SessionID, TurnID string
    EventIDs          []int64 // 合并后的每一次；len = Count
    Count             int
    Object            string  // 工具名、模型名、kind/name
    FirstLine         string
    ExitCode          *int
    Attempt           int
    Fallback          bool
    RetryWaitMs       int64
    RetryReason       string
    At                time.Time
}
type IssueReport struct {
    Issues []Issue
    Counts map[IssueCategory]int // 合并前条数
    Total  int                   // 问题数 = Counts 之和
}
func BuildIssues(events []store.Event, entries []store.Entry) IssueReport
func LoadIssues(ctx context.Context, repo *store.Store, sessionID string, withAgents bool) (IssueReport, error)

// internal/personal/shortname.go（T06）
// SessionShortNameOf 读会话 meta 的 short_name（同 SessionShortName 的键），无则 ""。
func SessionShortNameOf(s store.Session) string
// ResolveSessionSelector：完整 id → 唯一 id 前缀（ResolveSessionID）→ 前缀无匹配时唯一短名；
// 歧义返回 ErrSessionPrefixAmbiguous（短名歧义同此错误），未找到返回包着 store.ErrSessionNotFound 的错误。
func ResolveSessionSelector(ctx context.Context, repo *store.Store, selector string) (string, error)

// internal/cli/resume_carry.go（T09，包内）
// 守卫前：未显式选模型且非 --from 时，读 ResumeID（或 SessionID）会话的模型写入 opts.Model；ErrSessionNotFound 忽略，其他错误返回。
func carryResumeModel(ctx context.Context, opts *personalOptions) error
// 守卫后：applyAgent（含 resumeAgent；新会话无 --agent 时不改 opts）再 setDispatch(workspace)（含 EnsureBuiltinAgents）。
func carryAgent(ctx context.Context, opts *personalOptions, workspace string, log io.Writer, dirs []adddir.Dir) error

// internal/web/deps.go（T05 定义，T07/T10 由 cli 填）
var ErrNoStore = errors.New("session store not created yet") // OpenStore 在库文件不存在时返回
var ErrCwdMissing = errors.New("session directory does not exist") // OpenSession 在 cwd 不存在时返回
type Deps struct {
    OpenStore   func() (*store.Store, error)               // 每次调用重开 OpenReadOnly；errors.Is(err, fs.ErrNotExist) 时返回 ErrNoStore
    ProcessRoot string                                     // $SUGA_HOME/run
    Info        func(ctx context.Context) (Info, error)    // 版本、SUGA_HOME、启动目录、语言、模型、默认模型、审批档位
    Env         func(ctx context.Context, cwd string) (any, error) // wiring.LoadLocalEnv
    OpenSession func(ctx context.Context, req OpenRequest) (*Runtime, error) // T10
    UI          fs.FS                                      // 前端产物；nil = webui 内嵌产物（测试注入 fstest.MapFS）
    Logger      *slog.Logger
    Now         func() time.Time
}
type OpenRequest struct {
    Cwd, Model, Approval string // Model/Approval 空 = 配置默认（新建）或沿用（续接）
    ResumeID             string // 空 = 新建
}
type Runtime struct {
    Options host.OpenOptions // 已填：Runner、Dir、Hooks、StopBackground、Tasks、TaskWake、Idle、Asker、SetCallRewriter、Translator、ApprovalMode、BeforeClaim(→Setup)；web 再填 Kind/Mode/Origin/Register/HoldLock/Claim/Takeover/Interactive/Frontend/CanAsk
    Close   func() error     // wiring.Session.Close
}
// ctx 只提供值：服务派生“会话基础 ctx” = WithCancel(WithoutCancel(ctx))，网页会话的 OpenSession、host.Open、Run 都用它；
// 它不随信号取消，在全部会话 Close/Done（或 10s 超时）之后才取消。
func NewServer(ctx context.Context, deps Deps, addr string) (*Server, error) // 非回环 → error
func (s *Server) URL(path string) string // 含 #/…?t=<token>
// stop 是“停止信号 ctx”：结束时关闭全部流、并发 Close 全部网页会话并等 Done（最多 10s），再取消会话基础 ctx 后返回。
func (s *Server) Serve(stop context.Context) error
func (s *Server) RunningTurns() int // 本进程网页会话中正在跑回合的个数（T13 实现；之前恒 0）

// internal/webui/embed.go（T05）
func Handler() (http.Handler, bool)            // = HandlerFS(内嵌 dist)
func HandlerFS(fsys fs.FS) (http.Handler, bool) // 有 index.html 时 SPA，否则占位页；bool 表示是否真实页面
```

HTTP 错误码（`{error:{code,message}}`）：400 `bad_request`/`invalid_reply`/`invalid_request`；401 `unauthorized`；403 `forbidden_host`/`forbidden_origin`；404 `not_found`；409 `host_changed`/`input_busy`/`session_busy`/`cwd_missing`/`answered`/`not_web_self`/`not_takeover_target`/`takeover_busy`；413 `body_too_large`；429 `queue_full`；500 `internal`；502 `delivery_failed`；503 `registry_unavailable`。文案在前端 i18n 字典，服务端 `message` 只给原始错误文本。

## 风险（含设计评审被接受的 R9S-1）

| ID | 场景 | 处理（任务） |
|---|---|---|
| R9S-1（设计 ledger `RISK_ACCEPTED`） | 输入独占锁若跨回调长持，会在“收尾后紧接下一回合的 `TurnStarted`”与“回合中退出时 `ExitStep(StepCloseInput)`”重入卡死，锁与登记不释放 | **转为任务** T11（实现与单元级超时用例、反向验证）与 T14（宿主接入级三条路径超时用例）：按设计 1.0/1.1 写法——每会话短锁 `inMu` 只保护 `turn`、`wrapping`、`closed`，从不跨宿主回调持有；`TurnStarted` 锁内设 turn、清 wrapping；`TurnInputEnded` 锁内清 turn、置 wrapping，出锁后 `CloseInput`；`BeforeRead` 清 wrapping；`Run` 返回后跑 `Run` 的 goroutine **第一步**调 `runReturned()`（锁内清 wrapping、置 closed），再分类与 `Close`（WPS-1）；`ExitStep(StepCloseInput)` 置 closed；web 自己发起的 `Close`（空闲释放、服务退出）在调用 `Session.Close` 前先 `beginClose()`（锁内置 closed）；HTTP 发送阻塞 `Lock`（不用 TryLock）后判 closed→409 `host_changed`、wrapping→409 `input_busy`；锁顺序 `inMu` → 队列锁 `qMu`（叶子）；`FollowUps`/`TakeFollowUp`/`ExitCounts` 只拿 `qMu`，`State`/`Event`/`Notice`/`ReturnSteers`/`TurnEnded`/`AfterTurn` 不拿 `inMu`；“停止”锁内读 turn、出锁 `Cancel`。三条卡死路径（follow_up 后紧接下一回合、退回插话成回合、回合中退出）各一条带超时断言（10s）的用例；反向验证：把 `TurnStarted`/`ExitStep` 改成“锁跨回调持有”的写法后，用例超时失败 |
| W-1 | 设计 1.0/1.1 是未复核修订 | 计划评审 spec 轴已按代码核对 T10–T14 的回调与锁写法；实施中发现与 `host` 实际顺序不符即 `Semantic Amendment` |
| W-2 | `make build` 依赖 pnpm，主机或 CI 缺 pnpm 会让既有构建失败 | T19 先查主机与 CI；`go build`、ptye2e、suga-verify 的 Go 步骤不依赖前端（占位页） |
| W-3 | 每个网页会话一套 runtime（MCP 子进程） | 空闲释放 30 分钟（T13）；退出时并发 Close（T13） |
| W-4 | 续接网页会话持锁期间 `suga run --session` 失败（设计“运维”已知行为） | 会话头对 origin run/acp 发送前提示（T18） |
| W-5 | 设计“测试”与“反向验证”两处文字与代码不符：“阻塞的 Stop hook 让回合停在收尾窗口”构造不出（Stop hook 异步，`hooks.go` `StartStop`）；“去掉 `Claim` 则 chat 续开不再被拒”不成立（拒绝来自 chat 自己的 `Claim` 与网页的 `HoldLock`） | 不改设计行为，只改用例构造：T11/T14 用“follow_up 加阻塞 UserPromptSubmit hook”构造收尾窗口，Stop 等待中发送断言 `started`（宿主既有行为）；`Claim` 反向验证改为网页续接/接管方向（T14、T22）；设计文字待下次设计修订时更正 |

## 任务

### T01 store：EntriesPage 与存根长度访问器

- 文件: 新增 `internal/personal/store/entries_page.go`、`entries_page_test.go`；`internal/personal/store/types.go`（`StubBodyLen`）。
- 动作:
  1. `EntriesPage` 按设计“条目分页”1–4 实现：在 `seq < beforeSeq` 中取最近 `turns` 个不同 turn_id 的最小 seq 为下界；返回 `[下界, beforeSeq)` 全部条目（含无 turn_id 的 handoff、compaction）；之前只剩无回合条目时下界取 1、`NextBeforeSeq=0`；走 `entries(session_id, seq)` 现有索引，只读；
  2. `StubBodyLen` 解析 `bodyRef` 取 `Len`（外置的整条 entry JSON 字节数），解析失败返回 0,false（不报错，页面不显示长度）。
- 验证: `go test ./internal/personal/store/ -run 'TestEntriesPage|TestStubBodyLen' -v`（均新增）：跨回合边界不截断、无 turn_id 条目在区间内、只剩开头 handoff 时一次返回并到头、`beforeSeq<=0` 从末尾、OpenReadOnly 句柄可用、存根长度等于外置 entry JSON 的字节数；反向验证：下界改为“取第 turns 条的 seq”后跨回合用例失败。
- 完成标准: 用例与反向验证通过；表结构未改。
- 依赖: 无。

### T02 store 错误计数、来源 web、KindWeb、默认来源

- 文件: 新增 `internal/personal/store/error_counts.go`、`error_counts_test.go`；`internal/personal/store/session_origin.go`、`gc_retention_test.go`（`TestSessionOriginHelpers` 加 web 子用例）；`internal/personal/session_origin.go`；`internal/personal/process/slots.go`；`internal/host/open_options.go`（只加 `KindWeb` 别名与 `Origin`/`Kind` 注释加 web）；`internal/cli/sessions.go`（`originWanted`）、`internal/cli/sessions_test.go`。
- 动作:
  1. `SessionErrorEventCounts`：`SELECT session_id, COUNT(*) FROM events WHERE status='error' [AND session_id IN (?,?,…)] GROUP BY session_id`；`IN` 按 `len(ids)` 生成 `?` 占位、ids 作参数传入，ids 为空时不加条件，不拼接任何 id 文本（SR1301）；
  2. 加 `OriginWeb`（store 与 personal 再导出）、`process.KindWeb`、`host.KindWeb`；`InteractiveSession` 对 web 走默认分支（交互类），在注释写明；
  3. `originWanted` 默认（`want==""`）接受 chat 与 web；`--origin web` 单独筛；`suga -r` 选择器经 `listSessionRows` 同一函数生效。
- 验证: `go test ./internal/personal/store/ -run 'TestSessionErrorEventCounts|TestSessionOriginHelpers' -v`（前者新增：同一组事件计数固定；无错误会话不出现；ids 过滤；含单引号与 `) OR 1=1 --` 的 id 不报错且计数为 0、不影响其他会话）；`go test ./internal/cli/ -run 'TestOriginWanted|TestSessionsOriginDefault' -v`（扩展：web 进默认、`--origin web`）；`go test ./internal/host/ -run 'TestNoFrontendImports|TestNoChatTransitiveDependency' -v`。
- 完成标准: 用例通过；`internal/host` 只有常量与注释改动（`git diff --stat`）。
- 依赖: 无。

### T03 personal：网页时间线归类与摘要

- 文件: 新增 `internal/personal/trace_timeline.go`、`trace_timeline_test.go`。
- 动作: 按设计“时间线归类”表实现 `TraceTimelineRows`：设计表的 15 类行加“其他”（`TraceTimelineKind` 共 16 个取值）；审批 attrs（approval、approval_rule、approval_scope、approval_wait_ms）进 `WaitMs` 与 `Attrs`；子 agent 两种来源；`turn_input` 来源原样（含 v0.68.0 前的 followup）；任一事件 status=error 或 error 非空置 `Issue`；model `attrs.retries>0` 置 `Retry`；关联条目 seq；`TraceTimelineSummarize` 从 `AnalyzeTrace` 取已有字段，其余另算，费用只取 `attrs.cost_usd`。
- 验证: `go test ./internal/personal/ -run 'TestTraceTimeline' -v`（新增）：每个行类型一个子用例、未知 kind 归“其他”且保留 kind/name、错误与重试标记、摘要各字段（费用与 `inspect stats` 同口径的固定期望值）。
- 完成标准: 用例通过；`BuildTimeline` 未改。
- 依赖: 无。

### T04 personal：问题列表与 inspect trace 问题一节

- 文件: 新增 `internal/personal/issues.go`、`issues_test.go`；`internal/cli/trace.go`（文本输出末尾“问题”一节、`--json` 末尾问题行；不动 `--web`、`--analyze`、`--transcript` 分支）；新增 `internal/cli/trace_issues_test.go`；改 `internal/cli/commands_test.go`（`TestTraceCommand/turn_filter_with_json` 现断言恰好 1 行，改为事件行 1 行加末尾 `kind:"issues"` 行，并断言该行含本回合的 denial）。
- 动作:
  1. `BuildIssues` 按设计“问题与错误”1 的七类口径；错误首行：tool 事件 error 为 `tool reported an error result` 时按 `attrs.call_id` 取 tool 条目正文首行（存根先 Hydrate），其余取 error 首行；同回合同工具同首行合并计数；`Counts` 为合并前条数；
  2. `LoadIssues` 读事件与条目，`withAgents` 时并入子会话（`ParentSession` 关系）并带子会话 id；
  3. `inspect trace` 文本末尾输出“问题”节（按类别计数加每行）；`--json` 的 JSONL 事件行不变，末尾追加一行 `{"kind":"issues","issues":[…],"counts":{…},"total":N}`（无问题时 `issues:[]`、`total:0` 仍输出）；`--turn` 下问题节与问题行只含该回合（`Issue.TurnID` 等于所选回合）；CHANGELOG（T23）照此描述。
- 验证: `go test ./internal/personal/ -run 'TestBuildIssues|TestLoadIssues' -v`（新增；全部类别、占位错误取条目首行、合并计数、含子 agent、问题数与 T02 错误事件数在同一组事件下各自的期望值）；`go test ./internal/cli/ -run 'TestInspectTraceIssues' -v`（新增，经 `newCLI(...).RunWithArgs` 分发：文本含问题节；JSON 前 N 行与改动前逐行相同、最后一行 `kind:"issues"` 且形状如上；`--turn` 只含本回合）。
- 完成标准: 用例通过；`AnalyzeTrace` 未改；W1 末 `go test -race ./internal/personal/... ./internal/cli/` 通过。
- 依赖: T02（错误事件数口径对照）。

### T05 internal/web 服务骨架与 internal/webui

- 文件: 新增 `internal/web/server.go`、`deps.go`、`dto.go`、`errors.go`、`server_test.go`、`layering_test.go`；新增 `internal/webui/embed.go`、`embed_test.go`、`internal/webui/dist/placeholder.html`（`git add -f`）。
- 动作:
  1. `NewServer`：解析 `addr`，非回环报错；生成 32 字节随机 token（只在内存，不进日志）；`URL` 生成 `http://127.0.0.1:<port>/#/?t=<token>`（带会话时 `#/s/<id>?t=`）；按“接口”节派生会话基础 ctx（不随信号取消）；`Serve(stop)`：stop 结束时关闭全部流，再（T13 起）并发关闭网页会话最多 10s，之后取消基础 ctx 返回；
  2. 中间件顺序：Host 校验（`127.0.0.1:<port>`、`localhost:<port>`、`[::1]:<port>`，否则 403）→ 静态资源（不需 token）→ `/api/*` Bearer 常量时间比较（401）→ POST 带 `Origin` 时同源（403）→ 请求体 `MaxBytesReader` 1MB（413）；所有响应加设计给定 CSP 与 `X-Content-Type-Options: nosniff`；
  3. `internal/webui`：`//go:embed all:dist`；`HandlerFS(fsys)`：有 `index.html` 时 SPA 服务，否则占位页（文案“这个二进制没有包含网页界面。请用 make build 构建，或安装 release 包”）；`Handler()` 用内嵌 dist；服务用 `Deps.UI`（nil 时内嵌）；
  4. `layering_test.go`：直接 import 禁止 `internal/cli`、`internal/chat`、`internal/wiring`、`internal/acpserver`、`pkg/chatui/...`（含测试 import）；非测试 import 另禁止 `internal/hooks`（测试可用其类型构造假 hook 客户端；若实施证明 `host.OpenOptions` 字段迫使非测试代码直接引用，按 Operational Discovery 记录后去掉）；`go list -deps` 传递检查 `internal/chat`、`internal/wiring`、`internal/cli`；
  5. `writeError(w, status, code, err)` 统一错误体，5xx 写服务端日志（GR109）；`ErrNoStore`、`ErrCwdMissing` 定义在 `deps.go`。
- 验证: `go test ./internal/web/ -run 'TestServer|TestLayering' -v` 与 `go test ./internal/webui/ -run 'TestHandlerFS|TestEmbed' -v`（均新增）：非回环地址报错；错误 Host 403；无/错 token 401；跨源 Origin 403；超 1MB 413；静态资源无 token 可取且带 CSP；`HandlerFS` 对只含占位页的 `fstest.MapFS` 给占位页、对含 `index.html` 的给 SPA（不依赖工作区里的构建产物）；内嵌 FS 含 `placeholder.html`；stop 取消后 `Serve` 返回；layering。反向验证：去掉 token 校验、去掉 Host 校验、去掉 Origin 校验，各自用例失败。
- 完成标准: 用例与 3 项反向验证通过；token 不出现在任何日志输出（用例断言日志缓冲）。
- 依赖: 无（与 W1 并行可行，按编号合并）。

### T06 只读 API

- 文件: 新增 `internal/web/api_sessions.go`、`api_entries.go`、`api_events.go`、`api_issues.go`、`hostinfo.go`（会话 `host` 判定）及对应 `_test.go`；改 `dto.go`；`internal/personal/shortname.go`、`shortname_test.go`（`SessionShortNameOf`、`ResolveSessionSelector`）。
- 动作:
  1. `GET /api/info`、`/api/projects`（`SameDir` 归一，默认不含子 agent，带会话数、最近更新、是否运行中）、`/api/sessions`（`cwd`、`q` 匹配标题/id 前缀/短名（`SessionShortNameOf`）、`status`、`origin`、`agents`、`errors=1`、`before=(updated_at,id)`、`limit`；每项 `host`、`children`、`error_count`）、`/api/sessions/{id}`（头部，含用量费用汇总、问题数、`host` 结构）；
  2. `host` 判定（`hostinfo.go`）：先查本进程会话表（T13 起；含 `register_failed` 没有登记记录的会话）→ `web_self`（T13 后带 State 与待答项）；否则 `process.ScanDir(ProcessRoot)` + `ResolveScan`：无记录 `none`；Kind chat 或空（旧记录）→`chat`、web→`web_other`、`"acp"`（字面量，`acpserver` 的常量未导出且不能 import）→`acp`；带 pid、state、`deliverable`、`takeoverable`（acp 为 false）；
  3. 条目：`before_seq`/`turns` 用 `EntriesPage`，`since_seq` 用 `ListEntries`；长文本截到 4KB 并 `truncated:true`，存根带 `full_len`；`/entries/{seq}/body` 用 `HydrateEntries`，上限 4MB 超出截断并标 `truncated`；
  4. `/events?after_id=&with_agents=`、`/timeline`（T03）、`/issues?with_agents=`（T04）、`/trace`（`BuildTraceViewSince`，`since_seq`/`since_event`）、`/env`（`Deps.Env(cwd)`）；
  5. 新装环境：`OpenStore` 返回 `ErrNoStore` 时列表与项目为空、会话头 404，不报 500；每个请求都经 `OpenStore` 重开、不缓存句柄（T10 建库后下一次请求即可读到）；库文件存在但未初始化（`OpenReadOnly` 的无类型错误）按 500 返回原文，属异常状态；
  6. `ResolveSessionSelector`（T07 使用）：完整 id → 唯一 id 前缀 → 唯一短名，见“接口”。
- 验证: `go test ./internal/web/ -run 'TestAPIRead' -v`（新增），用固定时钟与固定 id 的临时 store（不读本机环境）：每个接口一个子用例；分页游标与到头；4KB/4MB 截断；`errors=1`；`q` 短名；`host` 取值（none、chat、空 Kind 记为 chat、web_other、acp；web_self 在 T13 补）；库文件不存在时列表为空、会话头 404。`go test ./internal/personal/ -run 'TestResolveSessionSelector' -v`（新增）：完整 id、前缀、短名、前缀歧义、未知。
- 完成标准: 用例通过；`internal/web` 无写 store 调用（grep `Append|Update|Delete` 为空）。
- 依赖: T01–T05。

### T07 suga web 命令与 inspect trace --web 改接

- 文件: 新增 `internal/cli/web.go`、`internal/cli/web_test.go`、`internal/cli/trace_web_test.go`；改 `internal/cli/root.go`（注册）、`internal/cli/trace.go`（`runTraceWeb` 改为启动同一服务、起始页 `#/s/<id>/timeline`；`openBrowser` 改为包级变量）。
- 动作:
  1. `suga web [session] [--addr 127.0.0.1:0] [--no-open]`：gcli 先声明 `session` 可选位置参数与两个 flag（绑定到命令结构体，SR2003）再取值；给了 `session` 时经 `personal.ResolveSessionSelector` 解析为完整 id（库不存在、未知或歧义：报错退出，非零码）；组装 `web.Deps`（只读部分：`OpenStore`=每次 `store.OpenReadOnly`，`errors.Is(err, fs.ErrNotExist)` 时返回 `web.ErrNoStore`；`ProcessRoot`、`Info`、`Env`=`wiring.LoadLocalEnv`；`OpenSession` 由 T10 填）；打印地址（日志里不含 token）并按 `--no-open` 决定调用 `openBrowser`；
  2. `openBrowser` 改为 `var openBrowser = openBrowserDefault`（行为不变），测试替换为记录调用的替身；
  3. 退出（两段 ctx）：命令 ctx（`cmd/suga/main.go` 的 `signal.NotifyContext`，首个 SIGINT/SIGTERM 即取消）结束视为第一次 Ctrl-C；`Server.RunningTurns()==0` 时直接取消停止信号 ctx；否则打印“还有 N 个会话在运行，再按一次 Ctrl-C 停止并退出”，此后再登记自己的 `os.Interrupt` 通道（包级变量，测试可注入），收到第二次即取消停止信号 ctx；`Serve(stop)` 关闭全部会话（最多 10s）后命令返回；网页会话不挂在命令 ctx 上（见“接口”）；
  4. `inspect trace --web` 不再调用 `personal.ServeTraceView`，改为同一服务与 `URL("/s/<id>/timeline")`，`--addr` 语义不变；`session` 仍只接受完整 id（现状，`GetSession` 校验），不扩展短名。
- 验证: `go test ./internal/cli/ -run 'TestWebCommand|TestInspectTraceWeb' -v`（均新增）：经 `newCLI(...).RunWithArgs([]string{"web","--no-open","--addr","127.0.0.1:0"})` 真实分发（GR110），测试读打印地址、带 token 请求 `/api/info` 成功、无运行回合时 ctx 取消后命令返回；运行回合数替身为 1 时 ctx 取消后打印提示且命令未返回、注入第二次 interrupt 后返回；`web <前缀>`、`web <短名>` 打印 `#/s/<完整 id>`，`web <未知>` 报错；不带 `--no-open` 时 `openBrowser` 替身被调用一次；`inspect trace --web --addr 127.0.0.1:0 <id>` 分发打印 `#/s/<id>/timeline`、`openBrowser` 替身被调用一次且 URL 含 `#/s/<id>/timeline`（不打开真实浏览器）；非回环 `--addr` 报错。
- 完成标准: 用例通过；`web.go` 只做参数与组装（GR107）；W2 末 `go test -race ./...` 与 Windows `go test ./internal/web/ ./internal/cli/ ./internal/personal/...` 通过。
- 依赖: T06。

### T08 会话流

- 文件: 新增 `internal/web/stream.go`、`broadcast.go`（进程内订阅表，T12 写入）、`stream_test.go`。
- 动作:
  1. `GET /api/sessions/{id}/stream?since_seq=&after_id=`：`text/event-stream`，每事件 `id: <seq>.<event id>`；检查循环：`status=running`/`live` 每 1s，否则 5s；只查 `MAX(entries.seq)` 与 `MAX(events.id)`，有新增再取增量；推 `entries`（同 entries DTO 与截断）、`events`（含受影响时间线行）、`session`（头部变化）、`ping`（15s）；
  2. 不设 `WriteTimeout`，写失败（含 ping）即退出循环；客户端断开或服务退出时关闭；
  3. `broadcast.go`：`Subscribe(sessionID) (<-chan streamEvent, cancel func())`，每订阅一个有界发送队列（64），`Publish` 非阻塞写，满则断开该订阅（页面重连靠 entries 补齐）；本任务只建表与非阻塞语义，内存事件类型（delta/tool/turn/pending/notice）在 T12 接入；`session` 事件附本进程“有待答项的会话 id 列表”的钩子（T12 填）。
- 验证: `go test ./internal/web/ -run 'TestStream' -race -v`（新增）：新增条目与事件按序推送；带游标重连不漏不重；ping 到达（测试注入短间隔）；客户端断开后循环退出（用计数器断言 goroutine 退出，不引入 goleak）；服务退出流关闭；慢订阅被断开而 `Publish` 不阻塞。反向验证：去掉游标续传（总从 0 推）后不重复用例失败。
- 完成标准: 用例与反向验证通过。
- 依赖: T07。

### T09 续接沿用抽取（先补 chat 基线）

- 文件: 新增 `internal/cli/resume_carry.go`、`resume_carry_test.go`；改 `internal/cli/run.go`（`runPersonalWithOptions` 改为调用共用函数）；如需 ptye2e 基线则新增 `test/ptye2e/chat_resume_model_test.go`。
- 动作:
  1. 先写基线 characterization 用例（`resume_carry_test.go`，用例名 `TestChatResumeCarry`）：只经 `newCLI(...).RunWithArgs([]string{"chat","--resume",<id>,…})` 驱动，用 `openSession` 测试替身（`run.go` 的包级变量，先例 `agent_test.go` 的 `agentOpen`）捕获 `SessionSpec.Options`，不调用新函数。断言：未给 `--model` 时 `Options.Model` 为会话模型；带只读 agent 的会话续接后 `Options.Agent`（Name、Tools）与 `ReadOnly` 不变；`Options.Agent.Dispatch` 含 workspace 的项目定义；`--model` 显式给出时不被覆盖。已有用例覆盖的项记“用例名 → 项”到进度；
  2. 抽取两个函数（签名见“接口”）：`carryResumeModel` = 现 `run.go` 的模型沿用块（chat 调用方保留 `mode == "chat"` 判断）；`carryAgent` = `applyAgent` 后 `setDispatch`；chat 调用顺序与现状逐字相同：`carryResumeModel` → `effectiveWorkspace`/`guardResumeCwd`（留在 chat）→ 守卫后的 `effectiveWorkspace` → `carryAgent(agentWorkspace)`；`AdoptSessionCwd` 留在 chat 的 `setupSession`。
- 验证: 基线回放：基线提交为 T09 worktree 的起点（T08 合并提交；chat 续接代码与 `e99e53b7` 相同），容器与 Windows（autocrlf clone）`go test ./internal/cli/ -run 'TestChatResumeCarry' -v`（及 ptye2e 基线若有）通过；抽取后同一用例断言不改再通过；`go test ./internal/cli/`（全包：改了 chat 续接主流程，属例外）。
- 完成标准: 基线两平台通过；抽取后不改断言通过；`guardResumeCwd` 不在共用函数内。
- 依赖: T07。

### T10 web.Deps.OpenSession 工厂

- 文件: 新增 `internal/cli/web_session.go`、`web_session_test.go`；改 `internal/cli/web.go`（填 `OpenSession`、`Info` 的模型与审批档位）。
- 动作:
  1. 工厂：`req.Cwd` 先 `os.Stat`（不存在返回 `web.ErrCwdMissing`）；构造与 `suga chat` 相同的 `personalOptions`（ChatMode、`req.Model`、`req.Approval`）；续接时设 `ResumeID=req.ResumeID` 并先 `carryResumeModel`；**新建与续接都**以 `workspace=req.Cwd` 调 `carryAgent`（`applyAgent` 新建无 `--agent` 时不改选项，`setDispatch` 按 cwd 加载可派发 agent 定义，含 `EnsureBuiltinAgents`；`applyAgent` 的启动行写服务端日志）；`wiring.OpenSession(ctx, SessionSpec{Dir: req.Cwd, Options})`；
  2. 返回 `web.Runtime`：`Options` 填 `Runner`、`Dir`、`Hooks`、`StopBackground`（`sugahooks.StopBackground()`）、`Tasks`、`TaskWake`、`Idle`（由 `IdleSettings` 转 `host.IdleOptions`）、`Asker`、`SetCallRewriter`、`Translator`、`ApprovalMode`、`BeforeClaim`（调 `Setup(ctx, info.SessionID)`，不调 `AdoptSessionCwd`）；`Close`=`wiring.Session.Close`；
  3. 新装环境首个会话由 `OpenSession` 建库；只读句柄由 `OpenStore` 每次重开，建库后下一次请求读到；
  4. `Info` 的模型列表：cli 用 `appconfig.ReadProviders`、`ReadModelSettings("")`、`SwitchableModelSpecs` 组出（与 `wiring.configuredModelOptions` 同一投影，取 `spec.Ref()`），默认模型取 `settings.Main.Ref()`；审批档位取 `tools.ApprovalMode` 既有取值；不改 `internal/wiring`。
- 验证: `go test ./internal/cli/ -run 'TestWebOpenSession|TestWebInfo' -v`（均新增）：`Options.Dir` 等于会话 cwd；两个目录的工厂结果审批规则、目录外边界、agent 定义各归各的（参照 `session_dir_test.go`）；**新建会话**在目录 A 的 dispatch 列表含 A 的项目 agent 定义（如 `.suga/agents/reviewer.md`）、目录 B 的会话不含；续接带只读 agent 的会话工具集不变、模型沿用；cwd 不存在返回 `ErrCwdMissing`；`StopBackground` 与 `ApprovalMode` 透传；工厂建库后 `OpenStore` 能读到该会话；`Info` 模型列表与默认模型与配置一致。反向验证：工厂不传 `Dir`（两目录审批规则串到一起）、续接不调 `applyAgent`（只读 agent 工具集用例失败）、新建路径不调 `setDispatch`（项目定义用例失败），各自失败。
- 完成标准: 用例与 3 项反向验证通过。
- 依赖: T09。

### T11 web 输入：InputSource、follow-up 队列与输入锁（R9S-1）

- 文件: 新增 `internal/web/input.go`、`internal/web/loop_front.go`、`input_test.go`、`loop_front_test.go`、`testhelp_test.go`（假 provider、临时 store、临时 `ProcessRoot`、假 `sugahooks.Client`；宿主的 `testModel`/`testFront` 在 `package host` 的 `_test.go` 里，不能 import）。
- 动作:
  1. `webInput`（实现 `host.InputSource`）：有界内存队列加转发 goroutine，`Push` 不阻塞、与 follow-up 合计满 20 返回 `errQueueFull`；`Activity` 永不触发；`Errors` 只在关闭时发；`Close` 幂等，转发 goroutine 在 `Close` 后退出；未读行（队列中加转发 goroutine 手上待送的一行）计数并入 `FollowUps`；
  2. follow-up 队列与 `webInput` 队列共用一把叶子锁 `qMu`（合计上限一次读两边长度）；转发 goroutine 在 `Lines` 通道上阻塞发送时不持 `qMu`；入队/出队后调 `Session.NotifyQueue`（锁外）；
  3. 输入锁按“风险”R9S-1 行实现：`inMu` 保护 `turn *host.Turn`、`wrapping`、`closed`；`Submit(text, mode) (SubmitOutcome, error)` 阻塞 `Lock` 后：closed→`errHostChanged`；wrapping→`errInputBusy`；turn 非空：steer 调 `Session.Submit`（`steered`/`returned`/`queued`/`rejected` 映射，`returned` 带 `queue_full` 与不回填标记），follow_up 入队；否则两种模式经 `webInput` 送一行，返回 `started`；`Stop() bool` 锁内读 turn、出锁 `Cancel`，无回合返回 false；
  4. `loopFront` 按设计“web 前端的循环回调”表：`BeforeRead` 清 wrapping、关闭中返回 false；`InputError` 返回 `LoopQuit`；`Intercept` 返回 `Decision{Turn:&TurnRequest{Input: in}}`；`PrepareTurn`/`AfterAnswer` 空；`TurnStarted` 锁内设 turn、清 wrapping 并 `t.SetSteerable(true)`；`TurnInputEnded` 锁内清 turn、置 wrapping，出锁 `CloseInput`；`TurnEnded` 只把 `rep.Err` 全文写服务端 Warn 日志（GR109），不推流（`turn_end` 由 T12 的 `Event(EventTurnEnd)` 唯一产生，WPS-11）；`AfterTurn` 返回 nil；`ReturnSteers` 交给前端保存退回文字；`ExitCounts` 返回 follow-up 数加未读行数与 false；`ExitStep(StepCloseInput)` 锁内置 closed 并关 `webInput`；`runReturned()`（跑 Run 的 goroutine 在 `Run` 返回后第一步调）锁内清 wrapping、置 closed；`beginClose()`（web 自己发起 `Close` 前调）锁内置 closed。
- 验证: `go test ./internal/web/ -run 'TestWebInput|TestLoopFront' -race -v`（均新增，经 `testhelp_test.go` 真实 `host.Open` 加假模型，不经 HTTP）：队列满 `errQueueFull`；未读行计入 `FollowUps`/`ExitCounts`；收尾窗口发送得 `input_busy`——构造：回合 N 收尾时队列有 follow_up，回合 N+1 的 UserPromptSubmit hook（假 hook 客户端，同步 `hooks.Call`）阻塞，阻塞期间发送得 `errInputBusy`，放行后再发只运行一次；Stop 等待中（Stop hook 异步，未返回）发送得 `started`、打断等待，hook 的回复作为 lost reply 并入下一回合；回合中 `Stop()` 后回合 cancelled、未收下的插话经 `ReturnSteers` 交回，空闲时 `Stop()` 返回 false；`beginClose`/`runReturned` 之后发送得 `errHostChanged`；**三条卡死路径**各一用例、`time.After(10s)` 超时即失败：①回合 N 收尾时队列有 follow_up，回合 N+1 正常开始且其间插话 `steered`；②回合中插话 `returned` 后作为下一回合运行、开始前后发送不卡；③回合中 `Session.Close`，`Done` 在时限内关闭、登记槽释放、之后发送得 `host_changed`。反向验证：去掉输入锁（收尾窗口插话丢失或 follow_up 卡住用例失败）；把锁改为 `TurnInputEnded` 拿锁到下一次 `TurnStarted`/`BeforeRead` 才放（R9S-1 原写法），①③超时失败；`TakeFollowUp` 恒返回空（follow_up 不执行用例失败）。
- 完成标准: 用例与 3 项反向验证通过；`go test -race` 无数据竞争。
- 依赖: T08。

### T12 web 前端：Frontend、广播与待答项

- 文件: 新增 `internal/web/frontend.go`、`internal/web/pending.go`、`frontend_test.go`、`pending_test.go`；改 `broadcast.go`、`stream.go`（接入内存事件与重连重发）。
- 动作:
  1. `frontend`（实现 `host.Frontend`）：`Event` 把 runner 事件转为 `delta`（`{message_id, kind:text|reasoning, text}`，每 50ms 合并）、`tool`（call id、名称、参数摘要、状态、耗时）、`turn`（`turn_input` 来源与合并条数；`turn_end` 取 `Event.TurnEnd` 的状态、错误类别与摘要——流里 `turn_end` 的唯一来源），非阻塞广播；`Notice` 按设计“Notice 处理”表：写入失败类写 Warn 日志并推 `notice`，`title` 推 `session`，其余推 `notice`，未知种类按“用户应看到”；`State` 记最新快照并推 `session`（不拿 `inMu`）；
  2. `pending`：`Ask(ctx, q)` 生成 `{qid:q.ID, call_id, kind, tool, details, source, prompt, diff?, options}`（`Args` 非空时 `diffview` 生成统一 diff）；入待答项表、推 `pending`；等回答或 ctx 结束（返回 `tools.ErrAskCancelled`，推“已取消”）；`Answer(qid, reply) error`：`reply` 必须等于某选项 `Reply`（空串合法）否则 `errInvalidReply`(400)，已回答/已取消 `errAnswered`(409)，先到先得；
  3. 重连：流开始时重发全部未结束待答项与“最近一次退回的文字”（`steer_returned` notice），后者被取走后清除；`session` 事件附本进程有待答项的会话 id 列表；
  4. `CanAsk` 在托管期间恒 true（会话关闭后宿主已解绑）。
- 验证: `go test ./internal/web/ -run 'TestFrontend|TestPending' -race -v`（均新增）：delta 按 message_id 合并；`turn_end` 由 `EventTurnEnd` 产生且带状态与摘要；Notice 三类处理与日志；Options 校验（非法 400、空 `Reply` 默认项接受）；先到先得；取消；两个问题同时等待时重连都重发；rule_persist 第二问；无页面时退回文字保留到重连；慢订阅不阻塞 `Event`。反向验证：去掉 Options 校验、去掉先到先得、`CanAsk` 改为“有页面在看才可问”（无页面待答项不再等待用例失败），各自失败。
- 完成标准: 用例与 3 项反向验证通过。
- 依赖: T11。

### T13 web 会话表：打开、Run 收尾、空闲释放、接管、退出

- 文件: 新增 `internal/web/hosts.go`、`hosts_test.go`；如超 1000 行拆出 `hosts_release.go`；改 `server.go`（`RunningTurns`、`Serve` 退出时关闭会话）。
- 动作:
  1. 会话表（表锁 `hMu`）：按会话 ID 单飞打开；`open(会话基础 ctx, req)`：`Deps.OpenSession` → 补 `Kind: host.KindWeb`、`Origin`（新建 `personal.OriginWeb`，续接不传以保留原 origin）、`Mode`（`OpenNew` 带 `NewTitle`，或 `OpenResume`）、`Register/HoldLock/Claim/Interactive: true`、`Takeover`、`Frontend`、`CanAsk` → `host.Open` → `SetInput(webInput)` → goroutine `Session.Run(loopFront)`；不用 HTTP 请求 ctx，也不用命令 ctx；
  2. 打开错误映射（按此顺序判）：`ErrCwdMissing`→409 `cwd_missing`；`host.ClaimError`→409 `host_changed`（`takeover_busy` 原因→409 `takeover_busy`）；`personal.ErrSessionHeldInProcess`（它包着 `process.ErrSessionLocked`，须先判）→按已托管处理；`errors.Is(err, process.ErrSessionLocked)`→409 `session_busy`；其他→500 并写日志；
  3. `Run` 返回后（同一 goroutine）：**第一步** `loopFront.runReturned()`（锁内清 wrapping、置 closed，此后发送得 `host_changed`）；然后分类——`*host.TakenOverError` 推 `taken_over` 与 `host` 变化；web 自己发起关闭且 `nil`/`context.Canceled` 为正常；其余写日志并推 `notice`；然后**一律** `Session.Close`（错误用 `CloseError`、接管 `CloseTakenOver`、其余 `CloseExit`）→ 等 `Done` → `Runtime.Close`（错误 Warn 日志）→ 从表摘除；
  4. 空闲释放：每分钟检查，State idle、无待答项、无订阅流、`Tasks.List(id)` 无运行中任务，持续 30 分钟（包内常量）→ 表锁内标“释放中” → 锁外 `loopFront.beginClose()` 再 `Session.Close(CloseExit)`；发送遇“释放中”（含查表后 `Submit` 才得 `errHostChanged`、表中该会话为“释放中”的情形）等释放完成后重新打开一次；
  5. 服务退出：对每个会话先 `beginClose()`，再**并发**调用 `Close(CloseExit)`（空闲会话的 SessionEnd hook 在调用方 goroutine 同步执行，逐个调用会超过上限），并发等 `Done` 最多 10s；之后由 `Serve` 取消会话基础 ctx；
  6. `web_self` 的 `host` 结构补 `Frontend.State` 与当前待答项；`RunningTurns()` 统计 State 阶段为 turn/waiting 的本进程会话数。
- 验证: `go test ./internal/web/ -run 'TestHosts' -race -v`（新增；假模型、工厂替身、假 hook 客户端）：两个会话各占一个槽、cwd 各自；单飞（两个并发发送只打开一次）；五类打开错误映射（含同进程第二次打开走 `ErrSessionHeldInProcess` 而非 `session_busy`）；`Run` 三类分类；`Run` 以错误返回后会话锁与登记槽释放、`host` 回 `none`、再发送重新打开（错误注入点实施时选定并记入进度）；**收尾期间发送不丢**，两条用例：(a) 被接管——SessionEnd hook 阻塞时，`Run` 以 `TakenOverError` 返回后、hook 执行期间发送得 `errHostChanged`，不得 `started`；(b) 服务退出——空闲会话 SessionEnd hook 阻塞时，`beginClose()` 后、`Close` 执行期间发送得 `errHostChanged`；`beginClose()` 在锁内复核 turn/wrapping，非空闲则放弃本次空闲释放（用例：释放判定后到达的发送使释放放弃、回合照常运行）；空闲释放（注入短时长），释放期间发送等释放完后重新打开并运行一次；有后台任务时不释放；被接管后关闭；退出时回合中的会话以 `turn_end` cancelled 结束（经 `Close`，非 Interrupted），多个空闲会话并发 Close 在 10s 内完成；`RunningTurns` 计数。反向验证：去掉空闲释放的后台任务判断（有任务用例失败）；只把 `runReturned()` 挪回收尾最后（用例 (a) 得 `started` 而失败）；只去掉 `beginClose()`（用例 (b) 得 `started` 而失败）；去掉 `beginClose` 的锁内复核（放弃释放用例失败）。
- 完成标准: 用例与 4 项反向验证通过；`Session.Close` 不在 `hMu` 内调用（代码审查加用例：释放中另一会话的 HTTP 请求不被阻塞）。
- 依赖: T10、T12。

### T14 对话接口与宿主接入用例

- 文件: 新增 `internal/web/api_chat.go`、`api_chat_test.go`、`host_integration_test.go`（超 1000 行按场景拆 `host_integration_*_test.go`）。
- 动作:
  1. `POST /api/sessions {cwd, model?, approval?, text}`：cwd 必须存在且为已知项目或绝对路径；model、approval 取 `/api/info` 列出值；新建后首条经 `webInput`，返回会话 id；
  2. `POST /api/sessions/{id}/messages {text, mode}`：mode 只收 `follow_up`/`steer`，text 非空且 ≤900KB；`host=none` 走 T13 打开后 T11 `Submit`；`web_self` 直接 `Submit`（遇自身释放按 T13 动作 4 重开）；`chat`/`web_other`/`acp` 交 T15；返回 `{disposition, message_id?, queue_full?}`；
  3. `POST /pending/{qid} {reply}`→T12 `Answer`；`POST /stop`→T11 `Stop`，非 `web_self` 409 `not_web_self`，`web_self` 空闲时 200 `{stopped:false}`、有回合时 200 `{stopped:true}`；
  4. 宿主接入用例（假模型，不经 HTTP 驱动宿主、经 HTTP 驱动输入）：网页回合中终端 `--takeover` 被拒（`takeover_busy`）；回合中排 follow_up 加同步 Stop hook 时 hook 的 block 回复不丢、只运行一次；SessionStart 与 SessionEnd hook 都执行；收尾窗口（follow_up 加阻塞的 UserPromptSubmit hook）插话得 `input_busy`、文字留在输入框，放行后再发只运行一次；Stop 等待中（异步 Stop hook 未返回）发送得 `started` 并打断等待；回合中插话未被收下得 `returned`、只运行一次且不回填；回合中 `POST /stop` 后 `turn_end` cancelled、未收下的插话经 `ReturnSteers` 回填；一个回合的流里恰好一条 `turn_end`（反向验证：在 `TurnEnded` 里也推 `turn_end`，用例失败）；**R9S-1 三条路径**（follow_up 后紧接下一回合、退回插话成回合、回合中退出）在 HTTP 层各一条 10s 超时用例；`hooks.stop_background` 打开时 Stop hook 在后台、State 不进 stop_wait；rule_persist 选空 `Reply` 被接受；`register_failed` 出现在流与日志（走续接路径：先订阅该会话的流，再发送触发打开；新建时页面尚无该 id 的流）；网页会话 PreToolUse hook 拦截生效；回合中 `suga send --steer` 插入当前回合；终端 chat（测试进程内第二个宿主，`Kind chat`、`Claim`）开着某会话时网页续接得 409 `host_changed`、`POST /takeover` 在其空闲时成功；网页会话开着时第二个宿主续开被拒（正向用例）。
- 验证: `go test ./internal/web/ -run 'TestAPIChat|TestHostIntegration' -race -v`（均新增）。反向验证：`TurnStarted` 不调 `SetSteerable`（send --steer 用例失败）；`returned` 改回回填（重复执行用例失败）；`host.Open` 不传 `SetCallRewriter`（PreToolUse 用例失败）；网页一侧不传 `Claim`（网页续接从 `host_changed` 变成 `session_busy`、接管失败，用例失败），各自失败。
- 完成标准: 用例与 4 项反向验证通过；W4 末 `go test -race ./...` 与 Windows `go test ./internal/web/ ./internal/cli/` 通过。
- 依赖: T13。

### T15 投递与接管接口

- 文件: 新增 `internal/web/api_deliver.go`、`api_deliver_test.go`；改 `api_chat.go`（`/takeover` 与 messages 分流）。
- 动作:
  1. 投递：服务端生成 16 字节随机十六进制 id；`ScanDir`+`ResolveScan(id)`；`process.Send(record, Request{Type:"deliver", SessionID, Text, From:"web", Mode, ID})`；映射：ok→200 `{queued, steered, message_id}`；找不到/`ErrNotOnline`→409 `host_changed`；`ScanDir` 出错或 `ErrRecordUnreadable`→503 `registry_unavailable`；`ErrQueueFull`→429 `queue_full`；错误文本为 `delivery failed: invalid_request`→400 `invalid_request`；其他→502 `delivery_failed`；全部写日志；
  2. `POST /takeover`：`host` 为 `chat`/`web_other` 且对方空闲时以 `OpenResume`、`Claim:true`、`Takeover:true` 经 T13 打开；`acp` 409 `not_takeover_target`；`ClaimError{takeover_busy}`→409 `takeover_busy`；成功返回新 `host`。
- 验证: `go test ./internal/web/ -run 'TestDeliver|TestTakeover' -race -v`（均新增）：假 socket 服务覆盖 6 种映射与 `from:"web"`、id 格式、900KB 上限；接管成功、acp 拒绝、takeover_busy（宿主替身）。
- 完成标准: 用例通过。
- 依赖: T14。

### T16 前端工程迁入与基础设施

- 文件: 新增 `web/`（自 `spike/web-ui/` 拷入后改造）：`package.json`、`pnpm-lock.yaml`、`pnpm-workspace.yaml`、`components.json`、`tsconfig.json`、`vite.config.ts`、`vitest.config.ts`、`index.html`、`src/main.tsx`、`src/routes/**`、`src/api/{client,query,stream,token}.ts`、`src/styles/tokens.css`、`src/theme.ts`、`src/i18n/zh.ts`、`src/components/ui/**`、`src/test/setup.ts`、`src/__fixtures__/dev/**`（开发假数据）；`spike/` 本任务不删。
- 动作:
  1. 去掉 `fileProtocolHtml` 插件与 IIFE/`inlineDynamicImports`，`base: "/"`，产物输出 `web/dist`；TanStack Router hash 路由按路由懒加载分包（`#/`、`#/s/$id/$view`、`#/s/$id/body/$seq`）；加 TanStack Query；
  2. 假数据：`src/data/mock.ts`、`rich.ts` 移到 `src/__fixtures__/dev/`，模块内放唯一标记字符串 `__SUGA_DEV_MOCK__`，只在 `import.meta.env.DEV` 且 `?mock=1` 时经动态 import 使用；`DevSwitcher` 只在 DEV 渲染；正式构建产物中不含该标记（构建后 grep 断言）；
  3. token：读 hash 查询 `t`，存 `localStorage`（键名带端口），`history.replaceState` 去掉；请求带 Bearer；401 清 token 并显示失效提示；
  4. 流读取：fetch + `ReadableStream` 逐行解析 SSE，游标 `<seq>.<event id>`，退避 1s/2s/5s 最多 30s，`document.hidden` 时断开，自动刷新开关；
  5. 主题：`tokens.css` 在 `@theme` 写设计表深浅两套变量（`[data-theme="light"]` 覆盖），shadcn 变量映射到语义变量；`theme.ts` 默认跟随 `prefers-color-scheme`，手动切换（系统/深/浅）随端口保存；
  6. 字体 `@fontsource` IBM Plex；文案集中 `src/i18n/zh.ts`；
  7. devDeps：去掉原型的 `playwright-core`（不在 D2 栈内）；加 vitest、@testing-library/react、@testing-library/user-event、jsdom；`scripts`：`test`（vitest run）、`typecheck`、`build`（`tsc -b && vite build`）。
- 验证: `pnpm -C web install --frozen-lockfile && pnpm -C web typecheck && pnpm -C web test && pnpm -C web build`（建工程任务，全量即 focused）；vitest：token 读取与去除、401 清除、SSE 解析（分片、多事件、游标）、退避序列、主题默认跟随系统与手动切换持久化；构建后 `grep -r "__SUGA_DEV_MOCK__" web/dist` 为空、产物有多个 chunk；`package.json` 不含 `playwright-core`。
- 完成标准: 以上通过；对比度检查脚本（tokens 深浅各组正文/背景 ≥4.5:1）在 vitest 中断言。
- 依赖: T08（接口形状），可与 W4 并行起步。

### T17 前端浏览视图

- 文件: `web/src/routes/**`、`web/src/components/{SessionList,SessionHeader,Conversation,ToolRow,Inspector,Markdown,Status}.tsx`、`web/src/views/{Timeline,Issues,Context,Analysis,Env,Body}.tsx`、`web/src/layout/**` 及对应 `*.test.tsx`。
- 动作: 按设计“屏幕与组件”1–9、15 与“落地与后置”一期列，接真实 API：会话浏览器（项目分组、搜索与 `/` 聚焦、筛选、错误事件数、待答项琥珀点、空状态；窗口聚焦与手动刷新时重载）；会话头（host、阶段、问题徽标、复制续接命令、返回父会话、自动刷新开关；运行中的会话问题列表随流的 `events` 更新，新问题出现时徽标闪一次，`prefers-reduced-motion` 时不闪）；对话（回合脊线与耗时条、思考折叠、工具行、失败标红与首行、模型失败/重试小标、子 agent 行、分隔标记、4KB 截断与“展开全文”、200KB 以上检查器 64KB 分块追加）；时间线（摘要、行类型筛选、只看错误/重试/慢/等待、文本搜索、子 agent 展开、`?ev=` 定位）；问题视图；上下文、分析、环境视图（旧页面内容原样迁移）；检查器（参数/结果/原始 JSON、新标签纯文本路由）；Markdown 用 Streamdown（关闭原始 HTML、harden 只放行同源与 http/https、外部图片不加载、Shiki 按需与 JS 正则引擎），不用 `dangerouslySetInnerHTML`；三档布局；`Esc`、Tab 顺序、焦点环；`prefers-reduced-motion`。
- 验证: 按文件跑本任务新增的 `*.test.tsx`：`pnpm -C web test -- src/views src/components src/layout`：问题视图分组与跳转；问题徽标随流更新并闪一次、reduced-motion 时不闪；Markdown 不渲染 `<script>`/`onerror`、外部图片不加载；时间线筛选；“展开全文”请求 body 接口；三档断点渲染（jsdom 设宽度）。`build` 放 W6 末（T19）。
- 完成标准: 以上通过；组件不写死颜色（grep `#[0-9A-Fa-f]{6}` 只在 `tokens.css`）。
- 依赖: T16。

### T18 前端对话

- 文件: `web/src/components/{Composer,PendingCards,NewSession,StreamingTurn,TakeoverButton}.tsx`、`web/src/api/chat.ts` 及对应 `*.test.tsx`。
- 动作: 按设计“屏幕与组件”10–14：输入框按 `host` 切换（none/web_self/chat/web_other/acp/锁被占），回车发送、Shift+回车换行，失败文字留在输入框；`input_busy` 提示且不清空；`returned` 提示“本回合结束后运行”不回填，`steer_returned` notice 放回输入框；投递占位“已送达，等待回合”，按 `[来自 web]` 前缀匹配替换，120s 未见标“未在记录中出现”；逐字区按 message_id 归并、落库后被条目替换；页面阶段以 `session` 事件的 State 为准；待答项卡片按 Options 渲染按钮（Category 配色、Default 回车）、rule_persist 第二张、子 agent 来源、“已在另一个标签回答”2s 收起、“已取消”；标签标题“●”；停止需确认；新会话对话框（目录、模型、审批档位、第一条消息）；接到网页按钮（acp 不显示）；origin run/acp 历史会话发送前提示。
- 验证: 按文件跑：`pnpm -C web test -- src/components/Composer src/components/PendingCards src/components/NewSession src/components/StreamingTurn src/components/TakeoverButton src/api/chat`：输入框按 `host` 切换（含 acp）；待答项按 Options 渲染与两步问答；逐字区按 message_id 归并并被落库条目替换；`input_busy` 不清空；`returned` 不回填；投递占位替换与超时标记（假时钟）；停止确认。
- 完成标准: 以上通过（`build` 在 T19 的 W6 末跑）。
- 依赖: T17、T15（接口）。

### T19 嵌入、构建与 CI

- 文件: `Makefile`（`web` 目标，`build`/`install` 先 `web`）、`.gitignore`（确认 `internal/webui/dist/` 忽略、`web/node_modules/`）、`.github/workflows/go.yml`（新增 `web` job；`paths` 加 `web/**`）、`.github/workflows/release.yml`（Go 构建前 `make web`）、`internal/webui/embed.go`（如需对齐产物路径）。
- 动作:
  1. `make web`：`command -v pnpm || corepack enable pnpm`；`pnpm -C web install --frozen-lockfile`；`pnpm -C web build`；清空 `internal/webui/dist` 中除 `placeholder.html` 外的文件后拷入 `web/dist`（参照 gofer Makefile 的做法）；`build`、`install` 依赖 `web`；`build-all` 不依赖（release 显式先跑 `make web`）；
  2. CI `web` job（ubuntu）：setup node 与 pnpm，`install --frozen-lockfile`、`pnpm test`、`pnpm build`；Go job 不依赖它（占位页编译）；
  3. `release.yml`：`make web` 再 `make build-all`；
  4. 前置确认（先于动作 1 的任何主机执行）：主机 `pnpm --version`（gofer exec job）与 CI 镜像；缺失按 fail-closed 停，由用户决定是否 `corepack enable pnpm`。
- 验证: 容器 `make web && go build ./cmd/suga` 后启动 `suga web --no-open` 取 `/` 得到真实 `index.html`（非占位）；清空后 `go build` 得占位页；主机 gofer exec job 跑 `make build`；`act` 不可用时以 YAML 审查加本地等价命令为准（CI 实跑在外部动作 Gate 之后）。
- 完成标准: 以上通过；`git status` 无 `internal/webui/dist` 下除占位页外的跟踪文件；W6 末容器 `go test -race ./...`、`pnpm -C web test && pnpm -C web build` 通过。
- 依赖: T18。

### T20 契约 fixture（Go 生成 → vitest）

- 文件: 新增 `internal/web/fixture_test.go`（`-update` 标志）、`internal/cli/web_env_fixture_test.go`（环境视图 fixture：构造 `wiring.LocalEnv`，`internal/web` 不能 import wiring）；`web/src/__fixtures__/*.json`；`web/src/views/*.contract.test.tsx`。
- 动作:
  1. 用固定时钟与固定 id 构造的内存 store，经各 API handler 与 `BuildTraceView` 生成 JSON；规范化：时间戳固定值、临时路径 `<TMP>`、版本 `<VERSION>`、map 键排序、分隔符 `/`；与仓库版本比对，不一致失败，`-update` 重写；
  2. vitest 用这些 fixture 渲染各视图；把 `traceweb_render_test.go` 的现有检查（各标签渲染不出现 `[object ...]`、空数据、长文本截断）逐条改写为 vitest 用例，映射表记入进度。
- 验证: `go test ./internal/web/ ./internal/cli/ -run 'TestFixture' -v`（新增；无 `-update` 时比对通过；改一个 DTO 字段后失败）；`pnpm -C web test -- contract`。
- 完成标准: fixture 进仓库；旧检查逐条有对应 vitest 用例。
- 依赖: T19。

### T21 旧页面对照与删除

- 文件: 删除 `internal/personal/traceweb.html`、`internal/personal/testdata/traceweb_check.js`、`internal/personal/traceweb_render_test.go`；改 `internal/personal/traceweb.go`（删 `//go:embed`、`ServeTraceView`、`traceQueryFrom` 与 `net/http` 引用，保留 `BuildTraceView*`、`TraceQuery`）、`internal/personal/traceweb_test.go`（删 `TestServeTraceView` 与非回环用例）。
- 动作: 先按设计“旧页面对照”7 行逐项在新页面核对（视图、筛选、上下文组成条分类、分析全部字段、环境含 MCP、后台任务与 shell_exec 双向跳转、自动刷新、深链 `#/s/<id>/<view>?ev=`），每行记“新位置 → 验证用例或截图路径”到进度；全部通过后删除。
- 验证: `go test ./internal/personal/ -run 'TestBuildTraceView' -v`；`go vet ./internal/personal/`；`grep -ln '"net/http"' internal/personal/*.go | grep -v '_test\.go$'` 为空（`internal/personal` 另有 5 个无关测试文件导入 `net/http`）；对照表 7 行齐全。
- 完成标准: 对照表全部有对应；`personal` 非测试代码不再含 HTTP。
- 依赖: T20。

### T22 端到端（两平台）

- 文件: 新增 `test/ptye2e/web_view_test.go`、`web_chat_test.go`、`web_takeover_test.go`、`web_ctrlc_test.go`（各 ≤1000 行）；必要时在 `test/ptye2e/smoke_helpers_test.go` 旁新增 `web_helpers_test.go`（启动 `suga web --no-open`、解析地址与 token、HTTP 客户端、流读取）。
- 动作: 按设计“端到端”六组：查看与投递（info→projects→sessions→entries→body→messages，对端真实 `suga chat`，消息进记录）；网页对话（新建→流 delta 带 message_id 与 tool→写工具待答项→“允许一次”→回合结束、trace 有审批事件；UserPromptSubmit、PreToolUse、Stop hook 被调用，PreToolUse 拒绝的工具不执行）；接管两方向与 ACP 409；`suga send` 投递到空闲网页会话直接开回合、`suga ps` 列出 Kind web、同一进程两个网页会话互不干扰；唯一性（网页会话开着时 `suga chat --resume` 被拒、`suga run` 回合中续接 `session_busy`）；问题（假模型一次 5xx 后成功、一个工具失败，问题接口两条类别正确）。另加 `TestWebCtrlC`（设计“运维”二次 Ctrl-C，AGENTS.md 终端交互要求）：假模型让网页回合挂起 → 第一次 Ctrl-C 屏幕出现“还有 1 个会话在运行，再按一次 Ctrl-C 停止并退出”且进程未退出 → 第二次 Ctrl-C 进程在 10s 内退出、会话锁与登记槽释放（`suga ps` 不再列出）。用例名以 `TestWeb` 开头。
- 验证: 容器与 Windows（autocrlf clone，gofer exec job）`go test -tags ptye2e ./test/ptye2e/ -run 'TestWeb' -timeout 30m -v`，输出列出全部用例。反向验证：web.go 第一次 Ctrl-C 直接退出（`TestWebCtrlC` 失败）；网页一侧不传 `Claim`（“网页接走空闲的终端 chat”失败）。
- 完成标准: 两平台通过；2 项反向验证通过。
- 依赖: T21。

### T23 文档与 CHANGELOG

- 文件: `README.md`、`README.zh-CN.md`、新增 `docs/usage/web.md`、`CHANGELOG.md`。
- 动作: README 中英加 `suga web` 段（启动、token 与回环、`--addr`、`make build` 才有页面、`go install` 只有占位页）；`docs/usage/web.md` 写浏览、对话、投递与接管、主题、已知行为（续接持锁期间 `suga run` 失败、空闲释放 30 分钟、两次 Ctrl-C 退出）；CHANGELOG“[未发布]”写新增 `suga web`、`inspect trace --web` 换新页面并加 token、`session list`/`-r` 默认来源含 web、`inspect trace` 问题一节与 `--json` 末尾 `kind:"issues"` 行、旧页面删除。公开仓库不写本机路径与主机名。
- 验证: `idevstd lint --staged`（若装 hook 自动运行）；人工审查链接与命令可执行。
- 完成标准: 文档提交；命令示例与实现一致。
- 依赖: T22。

### T24 完成 Gate 与清理

- 文件: 删除 `spike/`；进度记录（本计划“进度”一节或 issue 评论）。
- 动作: 删除 `spike/`；汇总各任务反向验证到进度（设计 17 项、R9S-1 与本计划补充项，缺项退回对应任务）；行数检查覆盖本计划全部改动 Go 文件；跑 suga-verify 与它不含的前端检查。
- 验证: `gofer wf run --template suga-verify -p my-tools-dev --var commit=<sha>` 全部 done（已含 Linux race、CI 模拟、gofmt/vet/staticcheck、Windows `go test ./...` 与 ptye2e、容器伪终端冒烟，不再单列）；`pnpm -C web test && pnpm -C web build`；`git ls-files spike` 为空；`git diff --name-only --diff-filter=d <计划起点> -- '*.go' | xargs -r wc -l` 无超过 1000 行。
- 完成标准: 以上全部通过，反向验证表完整，`spike/` 已删除；写完成总结。
- 依赖: T23。

## 进度

- gofer plan：批准后建一个 plan（`--project my-tools-dev`），T01–T24 各一个 todo（`--cwd inhere-tools/suga`，`--after prev`），派出的 job 都带 `--plan`。
- 本节在实施中追加：实施前重新记录 workspace baseline（HEAD、status）；每个任务的合并提交、验证命令与结果（含所跑用例名）、反向验证记录、T09 基线映射、T20 旧检查映射、T21 对照表、implementation discovery 分类记录；任务状态同步到 todo。

实施记录（2026-12-15）：

- baseline：Git root `inhere-tools/suga`，branch `main`，HEAD `10d69aa0`，`git status --short` 仅 `.gofer/tracker/issues.jsonl`（preserved，不属本计划）。gofer plan `plan-2612151604-842610`。每个任务在 `.worktrees/web-tNN`（分支 `web/tNN`）实施，审查后主机 `merge --no-ff`，合并前后跑 focused 与 Windows 用例。
- T01 `a8c9b9da`、T02 `32d8c0c4`、T03 `3dd66091`、T05 `10d8b7bf`、T04 `3691f333`、T09 `938decf2`（基线回放：`TestChatResumeCarry` 6 例在 `3691f333` 上通过，抽取后不改断言通过；Windows 通过）、T16 `09aafaec`、T06 `869d07ff`、T07 `3e06e10c`、T17 `28888015`、T08 `64372799`、T10 `7bfd212e`、T11 `9368b724`（R9S-1：`TestLoopFrontNoDeadlock` 三条路径各 10s 超时，改回跨回调长持后三条均超时失败）、T18 `1bc97320`、T12 `3a3ab8b2`、T13 `2381925a`。各任务反向验证均为断言失败，记录在对应 job 报告。
- Operational Discovery：T08 新增 `store.LastEventID`；T11 新增 `loopFront.markClosing()`（服务退出时回合中也先拒绝发送，`beginClose` 在回合中返回 false 覆盖不到）；T10 模型列表读不出时 `/api/info` 返回空列表（不报 500）；T13 监听出错分支也调 `closeSessions`。
- Corrective（T08 审查）：`TestStreamBroadcast` 依赖 50µs 间隔，改为同步读取（`f4ab22f1`）。
- Corrective（T13 审查，T11 owner 内）：`beginClose` 窄窗口——已回 `started` 的一行被宿主取走、`TurnStarted` 前队列为 0，空闲释放会关闭会话丢掉该行（WPS2-3 要防的情形）。加 `starting` 标记（`Submit` 置、`TurnStarted` 清，`beginClose` 检查），用例 `beginClose gives up while a started line has not become a turn`，去掉检查即失败（`136d0a6b`）。
- Corrective（T16–T18 owner 内）：前端类型字段与后端 JSON 不一致（项目 `cwd`/`path`、条目 `created_at`/`time`、事件 `started_at`/`start`、`parent`/`parent_id`、`issue_count`/`issues` 等）。以 Go json tag 为准只改前端（fix1，`5e1a6664`）；逐接口对照脚本复核一致。T12 流载荷差异（notice 无 text、pending 无 `other_tab`/`args`、内存 session 事件只含 `state`）留 T20 契约 fixture 核对。

实施记录（2026-12-16）：

- T14 `4db00468`（对话接口与宿主接入用例；顺带修续接会话打开期间的通知用空 id 发布，页面收不到）、T15 `da7de96e`（投递与接管；T14 的 501 占位与 `not_implemented` 已删）、T19 `87d3212a`（`make web` 嵌入、CI 前端 job、release 先构建前端；主机实测 `make web` 后二进制返回前端首页，未跑时返回占位页）、T20 `db3eb863`（Go 经真实 handler 生成 fixture，10 个契约测试；T12 流载荷差异在前端修正）、T21 `c18415ea`（旧页面对照表逐行有位置后删除 `traceweb.html`、node DOM 检查与 HTTP 部分）、T23 `3b13d6ce`、T22 `e52e3334`（`TestWeb*` 8 组，Linux 容器与 Windows 主机均通过）、T24 `075a3e8c`（删除 `spike/`）。
- T14 与计划的出入：同进程里去掉网页 `Claim` 得 `host_changed` 而非 `session_busy`（同进程会话锁先触发），反向验证仍使用例失败；跨进程由 T22 `TestWebUniqueness` 覆盖。
- Corrective（T21 对照，T17 owner 内）：旧页面“后台任务与启动它的 shell_exec 双向跳转”新页面缺失，T21 先补实现与 fixture 驱动用例（`1fe0735c`），再删旧页面。
- Operational Discovery：T19 `vitest.config.ts` 设 `maxWorkers: 4`（4GiB 限额下默认并发偶发 OOM）；T23 与 T22 文件不相交，提前并行。

反向验证汇总（设计“测试”一节 17 项，均为断言或超时失败，非编译失败）：

| 项 | 任务 | 失败的用例 |
|---|---|---|
| token / Host / Origin 校验 | T05 | `TestServerToken`、`TestServerHost`、`TestServerOrigin` 各子用例 |
| 待答项 Options 校验 | T12 | `TestPendingAnswer/reply_must_be_an_option` |
| `Claim` | T14、T22 | `TestHostIntegrationOtherHost`；`TestWebTakeover/both_directions` |
| `EntriesPage` 下界 | T01 | `TestEntriesPage/one_turn_per_page_never_cuts_a_turn` |
| 流的游标续传 | T08 | `TestStream/resume_from_cursor_loses_and_repeats_nothing` |
| 待答项先到先得 | T12 | `TestPendingAnswer/first_answer_wins`、`concurrent_answers` |
| 空闲释放的后台任务判断 | T13 | `TestHostsIdleRelease/not_released_while_a_task_runs` |
| 工厂不传 `Dir` | T24 补做 | `TestWebOpenSession/two_directories_keep_their_own_approval_rules_and_agent_definitions` |
| `CanAsk` 改为有页面才可问 | T12 | `TestPendingCanAskWithoutPage` |
| `TakeFollowUp` 恒空 | T11 | `TestLoopFrontWrapWindow` 等三例超时 |
| `TurnStarted` 不调 `SetSteerable` | T14 | `TestHostIntegrationSendSteer` |
| `returned` 回填 | T14 | `TestHostIntegrationSteerReturned` |
| 输入独占锁 | T11、T14 | `TestLoopFrontWrapWindow`（去掉收尾拒绝）；`NoDeadlockFollowUp`（锁跨回调长持） |
| 不传 `SetCallRewriter` | T14 | `TestHostIntegrationPreToolUse` |
| 续接不调 `applyAgent` | T09 | `TestChatResumeCarry/agent_session_keeps_its_tools_and_read-only` |

R9S-1：T11 `TestLoopFrontNoDeadlock` 三条路径改回跨回调长持后均 10s 超时失败；T14 经 HTTP 再验。本计划补充项：T05 body 上限/CSP/分层守卫，T08 广播不阻塞与退出关流，T13 `runReturned` 顺序、`markClosing`、`beginClose` 锁内复核，`starting` 标记（`136d0a6b`），T14 一回合一条 `turn_end` 与 `fe.bind`，T20 DTO 字段与待答项结束帧、session 状态合并，T21 双向跳转 4 项，T22 `TestWebCtrlC` 第一次 Ctrl-C 与 `Claim`。

完成 Gate（T24，main `075a3e8c`）：

- `gofer wf run --template suga-verify --var commit=075a3e8c`（`wf-2612161117-771f70`）全部 done：linux-race、fmt-vet-staticcheck、linux-ci-sim、windows（`go test ./...` 与 ptye2e）、主机 staticcheck、容器 smoke-chat。
- 前端（`git archive` 副本，容器）：`pnpm install --frozen-lockfile`、`typecheck`、`test`（35 文件 121 例）、`build` 均通过。
- `git ls-files spike` 为空；计划起点 `10d69aa0` 以来改动的 Go 文件最大 774 行。
- 另在 W4 末与 T22 合并后各跑一次：容器 `go test -race ./...` 57 包、主机 `go test ./...` 58 包与 ptye2e 全量均通过。

完成总结：T01–T24 全部完成并合并到本地 main（未推送）。`suga web` 提供会话浏览、时间线/问题/上下文/分析/环境视图、网页对话与待答项、投递与接到网页；`inspect trace --web` 改用新页面，旧单页删除。遗留：前端 `SessionHost.frontend/pending` 可选字段 Go 不输出（阶段与待答项走流）；`zh.pending.args` 文案无引用；session 分包 1.1MB（未拆）。发版 v0.69.0 与推送待用户授权。

## 回滚与恢复

- 每个任务一个合并提交，恢复点即上一个任务的合并提交；任务失败不合并，在 worktree 内修复或丢弃分支重派；已合并的需撤回用 `git revert -m 1 <合并提交>`。
- T09 是唯一改动既有 chat 路径的任务：基线不过或需改断言时不合并，main 停在 T08（web 只读可用、无网页对话）。
- T21 删除旧页面：若新页面对照不全，不合并 T21，`inspect trace --web` 已在 T07 指向新服务，旧代码仍在仓库可恢复。
- 发版后的回滚：回退到 v0.68.0 安装包；无数据迁移；origin `web` 的会话老版本照常可 `--resume`。

## 人工 Gate

- 计划批准（本计划）；批准请求附设计评审仪式成本（3 轮、评审报告 1312 行、被评设计约 930 行）与本计划评审 ledger 的轮数与结果。设计 ledger 为 `RISK_ACCEPTED`，计划批准须核对“风险”一节对 R9S-1 的处理（T11、T14）与 W-5 的用例构造更正。
- 计划评审结果：[review ledger](../review/2026-12-14-suga-web-plan/review-ledger.json) `PASS`，2 轮（第 1 轮 spec BLOCKED：WPS-1、WPS-2；第 2 轮两轴 PASS），评审报告 831 行、被评计划 629 行。0.3 是按第 2 轮纠正项（均 `user_visible_effect: false`）所做的未复核修订，ledger 候选停在 0.2（`b3eee19d`）。
- 当前执行请求：批准后开始实施的明确指示。
- 外部动作 Gate（不在本计划内）：push main 与 tag `v0.69.0` 到 GitHub、CI 实跑、主机安装、上传内网、重载 gofer；发版另行授权，批准时逐项列出目标。

## 可追溯性

| 设计目标 / 决策 / 安全 / 测试项 | 任务 | 验证 |
|---|---|---|
| 目标 1 浏览与完整查看、长内容按需（结果 1–2） | T01、T02、T06、T17 | EntriesPage 用例；只读 API 用例；vitest 展开全文 |
| 目标 2 时间线与错误单列（结果 3） | T03、T04、T06、T17 | 归类与问题用例；timeline/issues 接口；vitest 问题视图与徽标 |
| 目标 3 网页对话（结果 4） | T10–T14、T18 | 宿主接入用例；vitest 对话；e2e 网页对话 |
| 目标 4 投递与接到网页（结果 5） | T15、T18、T22 | 投递映射用例；e2e 接管两方向 |
| 结果 6 `inspect trace --web` 新页面、旧页删除 | T07、T21 | 分发用例；对照表 7 行 |
| D1 入口（含 `session` 选择器） | T06、T07 | `ResolveSessionSelector` 用例；`RunWithArgs` 分发 |
| D2 前端栈 | T16–T18 | `pnpm test`/`build`；无 `playwright-core` |
| D3 范围、落地与后置 | T16–T18、T24 | 一期列逐项；后置不实施（审查） |
| D4 界面定稿、浅色与切换（用户 12-14） | T16、T17 | 主题用例、对比度断言 |
| D5 鉴权 | T05 | token/Host/Origin 用例与反向验证 |
| D6 旧页面与契约检查 | T20、T21 | fixture 比对、vitest、对照表 |
| D7 实时流 | T08、T12、T16 | 流用例、游标反向验证、SSE 解析 |
| D8 视觉 | T16、T17 | tokens、无写死颜色 |
| D9 网页宿主（路线 C） | T13、T14 | 宿主接入用例 |
| D10 多槽登记 | T13、T22 | 两会话各占槽；`suga ps` Kind web |
| D11 待答项回答语义 | T12、T14 | Options 校验、rule_persist 第二问 |
| D12 问题口径 | T02、T04 | 问题数与错误事件数固定期望值；`--json` 问题行形状 |
| D13 会话循环 | T11、T13 | LoopFront 用例 |
| R9S-1 输入锁（风险） | T11、T14 | 三条卡死路径超时用例；长锁写法反向验证 |
| `Run` 返回与自发关闭期间发送不丢（WPS-1） | T11、T13 | 阻塞 SessionEnd hook 用例；`runReturned` 顺序反向验证 |
| 网页会话加载可派发 agent 定义（设计“架构”，WPS-2） | T09、T10 | 新建会话项目定义用例；去掉 `setDispatch` 反向验证 |
| 单一 `turn_end` | T11、T12、T14 | 恰好一条用例与反向验证 |
| 安全：回环、token、Host、Origin、CSP、1MB | T05 | 服务用例 |
| 安全：token 不进日志与文件 | T05、T07 | 日志缓冲断言 |
| 安全：渲染（Streamdown harden、无原始 HTML） | T17 | vitest XSS 用例 |
| 安全：审批同一策略、档位取既有值 | T10、T14 | 工厂用例；approval 取值校验 |
| 安全：待答项只接受选项 Reply | T12 | Options 反向验证 |
| 安全：接管只对空闲 chat/web、ACP 不提供 | T15、T22 | 接管用例、e2e ACP 409 |
| 安全：SQL 参数化（SR1301） | T02 | 含引号 id 用例 |
| GR109 写路径错误返回与日志 | T05、T11–T15 | 错误映射与日志断言 |
| 数据：只读句柄、新装环境、不改表 | T06、T10 | 库不存在用例；建库后可读；无写调用 grep |
| 运维：前台进程、会话 ctx 不挂信号、退出 10s、二次 Ctrl-C | T07、T13、T22 | 分发与两段 Ctrl-C 用例；退出 cancelled 用例；`TestWebCtrlC` |
| 构建：dist 不进 git、make web、CI、release | T19 | 占位页与真实页、YAML |
| 来源 web 与默认列表 | T02 | `originWanted` 用例 |
| 测试：internal/web HTTP | T05、T06、T14、T15 | 各 `TestAPI*` |
| 测试：EntriesPage | T01 | 用例与反向验证 |
| 测试：流 | T08 | 用例与反向验证 |
| 测试：时间线归类、问题列表 | T03、T04 | 用例 |
| 测试：web 前端（hosts/frontend/loop_front/input/pending） | T11–T13 | 用例（含停止） |
| 测试：OpenSession 工厂 | T10 | 用例 |
| 测试：宿主接入 | T14 | 用例 |
| 测试：CLI 分发（GR110） | T04、T07 | `RunWithArgs` |
| 测试：layering | T05 | `internal/web/layering_test.go`（`internal/host` 已含 web） |
| 测试：契约 fixture 与迁移用例 | T20 | 比对与 vitest |
| 测试：端到端六组与 Ctrl-C | T22 | 两平台 ptye2e |
| 测试：前端 vitest | T16–T18 | `pnpm test` |
| 反向验证：token、Host、Origin | T05 | 同上 |
| 反向验证：Options 校验、先到先得、`CanAsk` | T12 | 同上 |
| 反向验证：`Claim` | T14、T22 | 网页续接 `host_changed`/接管方向 |
| 反向验证：EntriesPage 下界 | T01 | 同上 |
| 反向验证：流游标 | T08 | 同上 |
| 反向验证：空闲释放后台任务判断、`runReturned` 顺序 | T13 | 同上 |
| 反向验证：工厂不传 `Dir`、续接不调 `applyAgent`、新建不调 `setDispatch` | T10 | 同上 |
| 反向验证：`TakeFollowUp` 恒空、去掉输入锁 | T11 | 同上 |
| 反向验证：`SetSteerable`、`returned` 回填、`SetCallRewriter` | T14 | 同上 |
| 反向验证：第一次 Ctrl-C 直接退出 | T22 | `TestWebCtrlC` |
| chat 续接基线（R9G-2） | T09 | 基线回放两平台 |
| GR104 行数 | 各任务、T24 | `wc -l`（`--diff-filter=d`） |

## 完成 Gate 与剩余工作

- 完成 Gate：T24 全部验证通过（suga-verify、前端 test/build、反向验证表完整、`spike/` 删除、CHANGELOG 已写）。发版 v0.69.0 另经外部动作 Gate 授权，不属于本计划。
- 剩余工作（后置，不在本计划）：用量视图、英文界面、`j`/`k`/`[`/`]`/`g s`、虚拟滚动、图片附件、斜杠命令、会话中切换模型；设计 Q5、Q6 仍为“推荐已写入、待用户确认”，实施按推荐；设计“测试”与“反向验证”两处与代码不符的文字（W-5）待下次设计修订时更正。
- 进入 `COMPLETE` 时在进度写 ≤8 行完成总结（主旨、最终状态、自主决策、提交数与区间、耗时（首末提交）、剩余项）。

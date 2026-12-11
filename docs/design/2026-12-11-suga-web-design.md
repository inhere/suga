<!-- template_id: design; template_version: 1.2.0 -->
# suga web 设计

> 状态：Draft 0.5 / 待人工计划批准（先看原型）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-11 | Claude | 初稿：界面按三期完整设计，第一期实施会话浏览器、会话详情、时间线与向运行中会话投递消息 |
| 0.2 | 2026-12-11 | Claude | 第 1 轮两轴均 BLOCKED 后修订：<br>- 旧 trace 页面的时间线、上下文、分析、环境四个标签与深链逐项对照到新位置，作为 P1 验收（G-1、S-1）；<br>- 条目分页改为“回合定边界、seq 区间取”，store 加只读查询 `EntriesPage` 与存根长度访问器（S-2、S-5）；<br>- 拆出“P1 落地 / 界面已定、实施后置”清单，用量视图与主题、手机、英文等列入待确认（G-2）；<br>- dist 例外进 `.gitignore`，CI 重建后核对一致；Go 生成 golden fixture 给 vitest，替代 node DOM 测试（G-3、S-6、S-7）；<br>- 补三项目归属理由（G-4）；<br>- 投递：mode 用 `follow_up`/`steer`，服务端生成消息 ID，补错误映射与“来自 web”的判定（S-4）；<br>- 命令名改为 `suga inspect trace --web`，来源常量、cwd 归一、短名搜索、token 存储、摘要与费用口径、CSP、ScanDir 的清理行为按事实更正（S-3、S-8–S-13、G-5） |
| 0.3 | 2026-12-11 | Claude | 第 2 轮 PASS 后按其 8 条 CORE_CORRECTIVE 修订（未另行评审，Gate 披露）：<br>- 环境视图补 MCP 服务器，对照表补后台任务与启动它的 shell_exec 双向跳转（N-1、N-2）；<br>- `EntriesPage` 补“之前只剩无回合条目”的行为，时序图改用新接口（N-3）；<br>- 投递错误按 `ResolveScan` 的 `ErrRecordUnreadable`、`ErrQueueFull`、`delivery failed: invalid_request` 字符串映射（N-4）；<br>- fixture 规范化规则（N-5）；<br>- 新标签看纯文本改走前端路由（N-6）；<br>- token 存储的残余风险（N-7）；<br>- 时间线补 `approval_rule_persist`、`memory_write`、`memory_denied`、`memory_judge`（N-8） |
| 0.4 | 2026-12-11 | Claude | 按用户意见修订（未另行评审，Gate 披露）：<br>- 构建产物不进 git，照 gofer 忽略 `internal/webui/dist`、只放占位页，`make build`/`install` 与 release 先构建前端（更正：0.1 把“产物提交进仓库”记成用户决定，实为我的推荐项里的一条）；<br>- 只在进入具体会话时轮询，会话列表不轮询；<br>- 手机布局进 P1；<br>- Q1 全部项目、Q2 IBM Plex、Q3 其余后置；<br>- 加原型 [2026-12-11-suga-web-prototype.html](2026-12-11-suga-web-prototype.html) |
| 0.5 | 2026-12-11 | Claude | 按用户意见（“可以”，同意改流式）修订，未另行评审：会话详情的实时更新由轮询改为服务端推送的流（`GET /api/sessions/{id}/stream`，SSE 文本格式、fetch 读取）；服务端按会话检查新增并推送增量，断线按游标续传；P2 在同一条流上加逐字输出与待答项事件 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：
  - 在浏览器里按项目浏览 suga 的历史会话；
  - 能完整查看每个会话，长内容按需加载；
  - 能看关键时间线；
  - 能把消息投递给正在运行的 chat 会话。
- 界面范围：用户 2026-12-11 原话“UI 设计按最全的来，落地可以先做一部分”。本文的界面一节覆盖三期（P1–P3）全部屏幕和组件。
- 实施范围（scope freeze）：只有 P1。P2、P3 的界面在本文定稿，后端机制只写到能约束 P1 接口不走偏为止；实施前各自另出设计修订和计划。
- 暴露度：Full。
  - suga 是公开 GitHub 仓库，有 `release.yml` 发布流水线与 `v0.x` tag（最新 `v0.65.0`）。
  - 本项新增本机 HTTP 监听，带一条写路径（向运行中的会话投递消息），改变安全边界（SR1409：改变安全边界的候选走 Full）。
- review budget：两轴（spec、standards）评审，建 ledger。第 1 轮全 PASS 即止；有 `CORE_BLOCKING` 时修订后做第 2 轮闭合确认。
- 停止条件：第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户，不自动进第 3 轮。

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

- 第一期是会话浏览器加输入框；
- 前端用 Vue 3 + Vite + TypeScript；
- 新增 `suga web` 子命令，`inspect trace --web` 的页面并进来。

用户可见结果（P1 完成时）：

1. 运行 `suga web`，浏览器打开本机页面，左侧按项目列出全部会话，可以搜索。
2. 点开一个会话，看到每轮的用户消息、回复、思考、工具调用。超过一屏的内容折叠，点“展开全文”再从服务端拉取。
3. 切到“时间线”，看到回合、模型调用、工具、审批等待、子 agent、后台任务、压缩、空闲整理、hook、插话、错误，按时间排列。现有 `inspect trace --web` 页面的四个标签都能在新页面找到对应位置（见“旧页面对照”）。
4. 会话有 chat 在运行时，页面底部出现输入框。发出的消息进入那个 chat，和 `suga send` 一样，以普通消息或插话的形式出现。审批仍在终端处理。
5. `suga inspect trace --web <id>` 改为打开新页面的时间线。旧的单 HTML 页面删除。

## 名词

- 会话浏览器：页面左栏，按项目（工作目录）分组的会话列表。
- 会话详情：页面中栏，一个会话的对话、时间线、用量、环境四个视图。
- 检查器：页面右栏。选中一条工具调用或事件时显示参数、结果全文和原始记录。
- 存根（stub）：库里只存前缀的长条目。正文在 `sessions/<id>/bodies.jsonl`，按 `body_ref` 读回。
- 投递：经会话 socket 把一条消息交给正在运行的 chat 进程，即 `suga send` 的语义。
- 待答项（P2）：审批、`AskUserQuestion` 提问、记忆写入确认这类需要人回答、回合会等着的事。
- 路线 A/B/C：见 `docs/research/2026-10-14-web-same-session-research.md`。
  - A：网页只做第二输入面；
  - B：同一进程里有终端和网页两个前端；
  - C：网页自己跑回合。

## 范围与非目标

P1 实施范围：

- 新子命令 `suga web`；
- 新包 `internal/web`：HTTP 服务、只读 API、投递 API、token 校验；
- 新包 `internal/webui`：嵌入前端构建产物；
- 前端工程 `web/`：Vue 3 + Vite + TypeScript；
- `suga inspect trace --web` 改为启动同一服务并打开时间线；
- 删除 `internal/personal/traceweb.html` 与它的 node DOM 测试，改为 Go 生成 fixture、vitest 渲染检查（见“测试”）；
- store 加两个只读查询：`EntriesPage`（按回合定边界的分页）与存根正文长度访问器；
- 时间线归类与摘要计算放在 `internal/personal`，与 `AnalyzeTrace` 同处；
- Makefile 加 `web` 目标；README（中英）与 `docs/usage/` 加用法。

P2、P3 的界面在本文定稿，实施另行设计（见“分期”）。

非目标：

- 不做多用户、远程访问、部署、反向代理。只绑回环地址。
- 不恢复旧的自托管控制面（`suag-ha0z.6` 已删除归档），不做多节点控制台。
- P1 不在网页上处理审批、提问，不流式显示模型输出，不在网页上跑回合，不新建会话。
- 不改会话存储结构，不加迁移。
- 不改 `suga send` 与 socket 协议。
- 不改 gofer web 和 xhen。

受影响项目：只有 suga。xhen 经 `pkg/sugasdk` 嵌入 suga，本项不改公开包。

归属（AGENTS.md 三项目分工）：suga web 是 suga 自己会话的查看器和第二输入面，和终端 chat、`inspect trace` 同属“会话与回合、trace”这一块，所以归 suga。

- 它不是 xhen“与你本人对话的通道”：xhen 的主题会话经 sugasdk 嵌入 suga，xhen 若要网页界面，在 xhen 侧做。
- 它也不是 gofer 的注意力面：gofer 控制台管 job、工单与跟进，不读 suga 的会话内部。
- P2 的网页审批、P3 的网页跑回合也只作用于 suga 会话本身，与 chat、ACP 是同一层的前端。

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

- 运行中的进程在 `$SUGA_HOME/run/<pid>.json` 登记 Record（`process.go:22-41`）。`ScanDir` 加 `ResolveScan` 按会话 id 或短名找到进程（`process.go:709,913`）。
- `Send` 在 socket 上收发单个 JSON：请求 type 为 deliver，带 text、from、mode（`follow_up`/`steer`，`process.go:72-78`）、id；单个请求上限 1MB；进程不在线时返回 `ErrNotOnline`（`process.go:118-171,757-790`）。`message_id` 只在请求带 id 时回显。`ScanDir` 会顺手清理死进程的记录与 socket 文件。
- 只有 chat 会起 socket 服务（`internal/chat/session_name.go:73`）。投递进来的输入在 chat 里带 `injected:true`，永远当普通消息处理（`chat.go:657-661`）；from 只体现在 `[来自 <from>]` 前缀里（`chat_input.go:304-310`）。
- 费用：model 事件的 `attrs.cost_usd` 已记录每次调用的费用，`inspect stats` 与 `AnalyzeTrace` 用同一口径（`analyze.go:450`）。

事件总线：

- 不存在。模型增量输出只经 `RunRequest.Emit` 回调交给当次调用者，不落库。消费者有四个：
  - chat：`chat_turn.go:334`；
  - ACP：`acpserver/server.go:428`；
  - run：`cli/run.go:524` 等；
  - 子 agent 进度：`personal/subagent.go:147`。
- 这是 P2 才要补的缺口，P1 不需要。

其他：

- 命令注册：`internal/cli/root.go:64-80`。`internal/wiring` 负责组装。
- 现有分层守卫：`internal/decide`、`pkg/agentcore`、`pkg/chatui`、`codeintel` 的 `layering_test.go`。
- 参照项目 gofer：前端源码在 `web/`（Vue 3 + Vite + TS + vue-router + marked + dompurify + lucide + @fontsource），构建到 `internal/webui/dist`，由 `internal/webui/embed.go` 的 `//go:embed all:dist` 嵌入。gofer 的 dist 被 git 忽略，仓库里只放 `placeholder.html`；`go install` 装出的 gofer 只有占位页（`gofer/README.md:86-89`）。
- suga 根 `.gitignore` 第 9 行是 `dist/`，已经会忽略 `internal/webui/dist`，与 gofer 做法一致。
- 适用规范：
  - SR1403、SR1405 / SR1405.1、SR1410（最小充分，P2/P3 机制不提前实现）；
  - SR1409（暴露度）；
  - GR104（单文件 ≤1000 行）、GR107（入口薄）、GR108（装配只装配）、GR109（写路径不吞错误）、GR110（CLI 经真实分发测试）；
  - SR2002（测试断言）、SR2003（gcli 参数先声明再取值）、SR2004（CLI 结构参照 gofer/suga）。

## 总体方案

分三期，P1 只读为主，加一条投递写路径：

| 期 | 后端 | 用户能做的事 |
|---|---|---|
| P1（本次实施） | `suga web` 独立进程，用只读句柄读库，投递走会话 socket（路线 A） | 浏览、搜索、完整查看会话、时间线、上下文、分析、环境；向运行中的 chat 发消息或插话 |
| P2 | `suga chat --web`：HTTP 服务起在 chat 进程内（路线 B）；会话级事件订阅，在 P1 的同一条流上加逐字输出与待答项事件 | 流式看思考和正文；在网页上回答审批、提问、记忆确认，终端和网页先到先得；网页上中止回合 |
| P3 | `suga web` 对没有 chat 在运行的会话自己跑回合（路线 C，靠文件锁与终端互斥） | 在网页里新建、续接会话；选模型和模式；接管已退出的会话 |

P1 的接口按 P2/P3 会用到的形状设计，但不实现 P2/P3 的开关与机制：

- 会话、条目、事件的 DTO 和分页游标在三期里不变；
- 投递接口的请求体带 `mode`，P3 跑回合时沿用；
- 前端组件按“有没有流式、有没有待答项”留出位置，P2 只加数据源，不改布局。

## 架构

```text
浏览器（Vue SPA，hash 路由）
   │  GET /assets/*（无需 token）
   │  /api/*（Authorization: Bearer <token>）
   ▼
suga web 进程 ── internal/web ──┬── store.OpenReadOnly（sessions.db、bodies.jsonl）
                                ├── process.ScanDir / ResolveScan / Send（会话 socket）
                                └── Deps.LoadEnv（由 wiring 注入，内部是 wiring.LoadLocalEnv）
                                        │ deliver
                                        ▼
                              运行中的 suga chat 进程（跑回合、写库、终端审批）
```

P1 的写者只有 chat 进程。网页不直写 store（调研文档的约束：sessions/turns 没有 CAS，绕过 Runner 就绕过了三层锁）。“只读”指 store；`ScanDir` 照现有行为清理死进程的登记文件，与 `suga ps` 一致。

### 代码组织

参照 gofer（`cmd/gofer/main.go` 入口薄，`internal/commands`，`internal/webui/embed.go`）与 suga 自身（`internal/cli` 命令，`internal/wiring` 装配）：

| 位置 | 内容 |
|---|---|
| `internal/cli/web.go` | `suga web` 命令：声明 `--addr`、`--no-open`、`[session]` 参数，调用装配后启动服务；文件保持薄 |
| `internal/cli/trace.go` | `inspect trace --web` 改为调用同一个服务，打开 `#/s/<id>/timeline` |
| `internal/wiring/web.go` | 组装 `web.Deps`：只读 store、进程目录、环境加载函数、版本信息 |
| `internal/web/` | `server.go`（监听、token、Host/Origin 校验、静态资源）、`api_sessions.go`、`api_entries.go`、`api_events.go`、`api_deliver.go`、`dto.go`；只做 HTTP 与 DTO，不含归类逻辑 |
| `internal/personal/` | 新增 `timeline.go`：事件归类与时间线摘要，与 `AnalyzeTrace` 同处，`inspect trace` 文本输出将来也可复用 |
| `internal/personal/store/` | 新增只读查询 `EntriesPage` 与存根正文长度访问器，不改表结构 |
| `internal/webui/` | `embed.go`（`//go:embed all:dist`）；`dist/` 被 git 忽略，仓库里只有 `dist/placeholder.html` |
| `web/` | Vue 工程：`src/views`、`src/components`、`src/api`、`src/styles/tokens.css`、`src/i18n`，vitest 测试 |

依赖方向：`cli → wiring → web → personal/store、personal/process`。

- `internal/web` 不依赖 `internal/cli`、`internal/chat`、`internal/wiring`。新增 `internal/web/layering_test.go` 守住这一点（照 `internal/decide/layering_test.go` 的写法）。
- trace 页面的读层（`BuildTraceViewSince`、`AnalyzeTrace`）留在 `internal/personal`，`internal/web` 调用它，不复制。
- 环境加载经 `web.Deps.LoadEnv` 注入，`internal/web` 不 import wiring。

构建产物照 gofer 处理，不进 git：

- `internal/webui/dist/` 被忽略，只用 `git add -f` 提交一个 `placeholder.html`，让 `//go:embed all:dist` 在没构建前端时也能编译；
- 只有占位页时，`suga web` 打开的页面提示“这个二进制没有包含网页界面。请用 make build 构建，或安装 release 包”，`inspect trace --web` 同样；
- `make web` 用 pnpm 构建前端到 `internal/webui/dist`；`make build`、`make install` 先执行 `make web`；
- `release.yml` 在 Go 构建前先构建前端，release 包带完整页面；`go install` 装出的只有占位页（与 gofer 相同）。

### 接口（P1）

所有 `/api/*` 都要求 `Authorization: Bearer <token>`。响应是 JSON，错误为 `{error:{code,message}}`。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/info` | 版本、`SUGA_HOME`、启动目录、界面语言、`deliver:true`。P1 不返回 P2/P3 的能力开关 |
| `GET /api/projects` | 按 cwd 聚合（用 `SameDir` 归一，Windows 不区分大小写）：路径、会话数、最近更新、是否有运行中会话；默认不含子 agent 会话 |
| `GET /api/sessions?cwd=&q=&status=&origin=&agents=&before=&limit=` | 会话列表，按 `updated_at` 倒序，`before` 是上一页最后一项的 (updated_at,id)；`q` 匹配标题、id 前缀与短名；每项带 `live` 与 `children` |
| `GET /api/sessions/{id}` | 会话头：标题、cwd、状态、起止、回合数、用量与费用汇总、origin、父会话、`live`（pid、kind、state、是否可投递） |
| `GET /api/sessions/{id}/entries?before_seq=&turns=20` | 向前翻页：见“条目分页” |
| `GET /api/sessions/{id}/entries?since_seq=` | 增量：seq 大于 since_seq 的全部条目 |
| `GET /api/sessions/{id}/entries/{seq}/body` | 单条全文，上限 4MB，超出时返回前 4MB 并标 `truncated` |
| `GET /api/sessions/{id}/events?after_id=&with_agents=` | 事件增量 |
| `GET /api/sessions/{id}/timeline` | 归类后的时间线行与摘要（`personal` 计算） |
| `GET /api/sessions/{id}/trace` | 旧 `/api/session` 的 `TraceView`（上下文、分析两个视图用），支持 `since_seq`、`since_event` |
| `GET /api/sessions/{id}/env` | 等同现有 `/api/env` |
| `GET /api/sessions/{id}/stream?since_seq=&after_id=` | 实时更新的流，见“实时更新” |
| `POST /api/sessions/{id}/messages` | `{text, mode:"follow_up"\|"steer"}`，见“投递” |

条目里的长文本截到 4KB 并带 `truncated:true`；存根带 `full_len`（来自新访问器）。

实时更新用服务端推送的流，见“实时更新”。会话列表不推送，只在窗口重新获得焦点和手动刷新时重新加载。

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

  按回合定边界、按 seq 区间取，一个回合不会被截断，无回合条目也不会漏。游标在三期内不变。
- 子 agent：父会话里的 `agent` 工具行显示子会话标题和结论摘要，点开进入子会话详情；子会话头部有“返回父会话”。

### 实时更新

只有打开某个会话的详情时，页面才对这个会话建立一条流：

1. 页面用 `fetch` 请求 `GET /api/sessions/{id}/stream?since_seq=<已有最大 seq>&after_id=<已有最大事件 id>`，带 Bearer 头。浏览器自带的 EventSource 不能带请求头，所以不用它。响应是 `text/event-stream` 格式，页面自己逐行解析。
2. 服务端为这条连接起一个检查循环：会话 `status=running` 或 `live` 时每 1s 一次，否则每 5s。每次只查 `MAX(entries.seq)` 与该会话 `MAX(events.id)`，均走现有索引；有新增时再取增量。
3. 推送的事件：
   - `entries`：新增条目，与 entries 接口同一 DTO，长文本同样截断；
   - `events`：新增事件，以及受影响的时间线行；
   - `session`：会话头变化（状态、回合数、用量、`live`）；
   - `ping`：每 15s 一次，保持连接。

   每个事件带 `id: <seq>.<event id>`，就是续传游标。
4. 断线、页面切到后台（`document.hidden`）时关闭连接。重连时带上最后收到的游标，服务端从游标之后补发，保证不漏不重。重连退避为 1s、2s、5s，最多 30s。
5. 同一会话被多个标签页打开时，每条连接各自检查。本机单用户场景下连接数很少，不做共享。
6. 会话头的“自动刷新”开关关掉时，页面断开流，只能手动刷新。
7. 写超时：流式响应不设 `WriteTimeout`，靠 ping 写失败发现断线；服务退出时关闭全部流。

P1 的流只能做到“一条记录写完就推”。模型的逐字输出不落库，`suga web` 与 chat 是两个进程，拿不到。P2 把服务放进 chat 进程后，在同一条流上增加两类事件：`delta`（思考与正文的增量）和 `pending`（待答项出现与结束）。页面的连接、解析与续传逻辑不变。

### 时间线归类

归类在 `internal/personal/timeline.go`，由事件加条目时间得出下列行类型；每类有固定图标与颜色（见“视觉”）：

| 行类型 | 来源 |
|---|---|
| 回合 | `turn`：起止、状态、stop_reason |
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

时间线摘要（回合数、模型调用数、工具调用数、审批等待总时长、错误数、最慢的工具、总费用）在 `timeline.go` 里计算：`AnalyzeTrace` 已有的字段直接取，没有的另算。费用一律取 model 事件的 `attrs.cost_usd`，与 `inspect stats` 口径一致，不按价格配置重算。

### 旧页面对照（P1 验收）

| 旧 `inspect trace --web` | 新位置 |
|---|---|
| 时间线标签：事件行、筛选（kind、错误、慢、搜索）、关联条目 | 时间线视图；筛选项全部保留 |
| 上下文标签：每回合上下文组成条（系统提示、工具定义、环境、规则、记忆索引、skills、历史…）、模型调用输入/缓存/输出、回合输入、分段原文 | 新增“上下文”视图，内容与分类原样迁移 |
| 分析标签：完整 `TraceAnalysis` | 新增“分析”视图，完整列出全部字段；时间线顶部只放摘要 |
| 本机环境标签：与会话记录核对、主模型、工具 schema、skills、规则、hooks、MCP 服务器、记忆后端 | 环境视图，全部保留 |
| 后台任务与启动它的 shell_exec 之间的双向跳转（`traceweb.html:104-117`） | 时间线与检查器里的“跳到启动它的调用”“跳到后台任务”链接 |
| 自动刷新开关与状态 | 会话头的自动刷新开关（控制实时更新的流） |
| 深链 `#tab=`、`#ev=` | 路由 `#/s/<id>/<view>`，时间线支持 `?ev=<事件 id>` 定位并打开检查器 |

### 投递（P1 唯一的写路径）

1. 页面在会话头的 `live.deliverable` 为真时显示输入框。
2. `POST /api/sessions/{id}/messages {text, mode}`：
   - mode 只接受 `follow_up`、`steer`，其他返回 400；
   - text 为空、或超过 900KB（给 socket 端 1MB 的请求上限留出 JSON 包装余量）时返回 400；
   - 服务端生成消息 id（随机 16 字节十六进制），用 `ScanDir` 加 `ResolveScan(id)` 找到进程，调 `process.Send(record, Request{type:"deliver", session_id, text, from:"web", mode, id})`。
3. 结果映射：

   | 情况 | HTTP | 页面提示 |
   |---|---|---|
   | `ok` | 200，带 `queued`、`steered`、`message_id` | 无 |
   | 找不到进程、`ErrNotOnline` | 409 `not_online` | “这个会话没有正在运行的 chat。在终端运行 suga chat --resume <短名> 后再发送” |
   | `ScanDir` 出错，或 `ResolveScan` 返回 `ErrRecordUnreadable`（登记文件暂时读不到） | 503 `registry_unavailable` | “暂时读不到运行中的会话列表，请稍后重试” |
   | `errors.Is(err, ErrQueueFull)` | 429 `queue_full` | “这个会话的待处理消息已满，等当前回合结束后再发” |
   | 错误文本为 `delivery failed: invalid_request`（`Send` 未类型化，按字符串判断） | 400 | 原样显示对端错误 |
   | 其他错误 | 502 | 原样显示错误信息 |

   所有错误都返回给页面并写进服务端日志，不丢（GR109）。
4. 发送后输入框清空，对话末尾先显示一条“已送达，等待回合”的占位消息。之后流里收到新的 user 条目，且其正文以 `[来自 web]` 开头、去掉前缀后与发出的文本相同时，用它替换占位。120 秒内没等到就把占位标成“已送达，未在记录中出现”，不自动重发。
5. “来自 web”的判定：P1 不改 chat，不新增字段，只认正文里的 `[来自 web]` 前缀与 injected 元数据。用户在终端自己敲出同样前缀的消息也会被标成来自 web，这一点可以接受。

## 界面设计（三期完整版）

### 视觉方向

题材是“一次 agent 会话的航行记录”：页面要帮人回答“它做了什么、花了多久、卡在哪、等谁”。

最有辨识度的元素是对话左侧的回合脊线（turn spine）：

- 一条竖线贯穿整个会话；
- 每个回合是一个节点，节点旁按真实耗时比例画出模型调用和工具调用的细条，相当于压缩的瀑布图；
- 颜色表示状态。

时间线视图就是这条脊线的展开版。其余部分保持安静、克制。

色彩：深色为默认，浅色在 `[data-theme="light"]` 覆盖同名变量，做法与 gofer 一致。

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

### P1 落地与后置

界面在本文一次定稿，P1 只实施其中一部分（用户原话“落地可以先做一部分”）：

| 部分 | P1 实施 | 界面已定、实施后置 |
|---|---|---|
| 视图 | 会话浏览器、会话头、对话、时间线（含脊线耗时条）、上下文、分析、环境、检查器、输入框 | 用量视图 |
| 主题 | 深色 | 浅色 |
| 尺寸 | 桌面三栏、中等宽度抽屉、手机单列（用户 12-11 要求） | — |
| 语言 | 中文；文案集中在 i18n 字典里 | 英文 |
| 键盘 | `/` 聚焦搜索、`Esc` 关闭检查器、Tab 顺序与焦点环 | `j`/`k`、`[`/`]`、`g s` |
| 长内容 | 4KB 截断、展开全文、检查器里按 64KB 分块追加 | 虚拟滚动 |
| P2、P3 | 不做 | 流式、待答项、停止、新建、接管 |

上下文、分析两个视图是旧页面已有的功能，删除旧页面就必须迁过来，不算扩大范围。

视觉 token（含浅色值）P1 一次写进 `tokens.css`，组件只用变量。后置项实施时不改组件。

```text
┌────────────┬──────────────────────────────────────────┬───────────────┐
│ ⌕ 搜索会话 │ 修复 config list 输出         ● 运行中    │ 检查器         │
│            │ ~/work/suga · 32 回合 · 1.2M tok · 3h12m  │ shell_exec    │
│ ▾ suga  12 │ [对话] [时间线] [用量] [环境]             │ ✓ 2.1s        │
│  ● 修复 co…│ ─────────────────────────────────────────│ 参数           │
│    3 分钟前│ ○ 回合 31                       14:02     │ go test ./... │
│  ○ 评测 pre│ │ 你：把 source 放到每行末尾…              │ 输出（前 4KB）│
│ ▸ xhen   8 │ │ ▸ 思考 12s                               │ ok  internal… │
│ ▸ gofer 40 │ │ ⚙ read_file internal/cli/config_list.go │ [展开全文]     │
│            │ │ ⚙ shell_exec go test ./...    ✓ 2.1s ◀── │               │
│            │ │ 回复：已改为 key = value (source)…       │               │
│            │ ● 回合 32（进行中）▮▮▮░░                  │               │
│            │ ─────────────────────────────────────────│               │
│            │ [发送给运行中的会话…            ] [插话▾] │               │
└────────────┴──────────────────────────────────────────┴───────────────┘
```

### 屏幕与组件

1. 会话浏览器（P1）：
   - 顶部是搜索框，匹配标题、id 前缀与短名，`/` 键聚焦；
   - 下方是项目分组：显示目录的最后两级，悬停显示完整路径；按最近更新排序，组内显示会话数，有运行中会话的组带一个“运行中”点；
   - 会话项：标题、相对时间、状态图标（运行中 / 空闲 / 已归档）、来源标记（chat / run / acp / agent / sdk，取 `SessionOrigin`）、子 agent 数；
   - 筛选：状态、来源、显示子 agent 会话；
   - 空状态：“这个目录还没有 suga 会话。在终端运行 suga chat 开始第一个会话。”

2. 会话头（P1）：
   - 标题、完整 cwd（可复制）、回合数、总 token、总费用、总耗时、模型；
   - 视图切换：对话、时间线、上下文、分析、环境（P1 后置项实施后加用量）；
   - 自动刷新开关；
   - 状态：运行中时显示进程类型与 pid；
   - 操作：复制 id、复制“在终端续接”的命令（`suga chat --resume <短名>`）、刷新；
   - 子会话额外显示“返回父会话”。

3. 对话视图（P1）：
   - 按回合分块，左侧是回合脊线；
   - 用户消息：投递和插话来的消息标出来源（“来自 web”“插话”“来自会话 xxx”）；
   - 思考默认折叠，显示时长；
   - 工具行一行显示：图标、名称、参数摘要（Mono 字体，截断）、状态、耗时。点击在检查器里打开；行内可展开前 4KB；
   - `agent` 工具行显示子会话标题与结论摘要，带“打开子会话”；
   - 回复用 markdown 渲染（marked 加 DOMPurify），代码块有复制按钮；
   - 压缩、分段交接、计划、rewind 显示为横贯的分隔标记，可展开看摘要；
   - 长内容：超过 4KB 或存根的条目显示截断标记与“展开全文（共 N KB）”。全文超过 200KB 时在检查器里按 64KB 分块追加显示（虚拟滚动后置）。

4. 时间线视图（P1）：
   - 横轴是会话时间。每行一个事件：左侧是行类型图标与名称，右侧是按比例的耗时条；模型调用条上用浅色段表示 TTFT；
   - 审批等待在工具条前用琥珀色段画出；
   - 顶部是时间线摘要：回合数、模型调用数、工具调用数、审批等待总时长、错误数、最慢的工具、总费用；
   - 筛选：按行类型多选、“只看错误”、“只看慢调用”、“只看等待”、文本搜索；
   - 子 agent 行可展开，内嵌子会话的事件，缩进一级；
   - 点击一行在检查器里显示事件 attrs 与关联条目。

5. 上下文视图（P1）：旧页面“上下文”标签原样迁移。
   - 每回合一条上下文组成条，分段颜色沿用旧页面的分类：系统提示、工具定义、环境、规则、记忆索引、skills、追加提示、延迟工具、交接摘要、历史、hook 注入、本轮输入；
   - 每次模型调用的输入、缓存、输出柱；
   - 回合输入与分段原文可展开。

6. 分析视图（P1）：完整列出 `TraceAnalysis` 的全部字段，分组为回合、模型、工具、等待、子 agent、费用。

7. 用量视图（后置）：
   - 按回合列出输入、输出、缓存读、缓存写的 token 与费用（`attrs.cost_usd`）；
   - 按模型汇总；
   - 不另做图表库，用表格加行内比例条。

8. 环境视图（P1）：旧页面“本机环境”标签原样迁移：与会话记录的核对结果、主模型、工具与参数 schema、skills、规则文件、hooks、MCP 服务器、记忆后端。

9. 检查器（P1）：
   - 标签页：参数、结果、原始 JSON；
   - 结果按需拉全文，可复制，可在新标签打开纯文本：新标签打开前端路由 `#/s/<id>/body/<seq>`，由页面带 Bearer 头取全文后显示，不直接链到 API；
   - 工具结果里的路径与行号显示为可复制文本，不做跳转。

10. 输入框（P1）：
   - 只在会话有 chat 在运行时出现；
   - 回车发送，Shift+回车换行；
   - 发送方式：“发送”时消息排在当前回合之后；“插话”时消息插入当前回合，仅在回合进行中可用；
   - 发送中按钮置灰；失败时消息留在输入框，下方显示错误原因；
   - 没有 chat 在运行时，输入框位置显示“这个会话没有正在运行的 chat。在终端运行 `suga chat --resume <短名>` 后可以从这里发消息。”，后面带复制按钮。P3 起这里换成“在这里续接”。

11. 流式回复（P2）：
   - 正在生成的回复显示在当前回合末尾，有闪烁光标；思考流显示在可折叠区；
   - 工具行状态从“运行中”实时变为完成，带计时；
   - 会话头显示当前阶段：等待模型 / 执行工具 / 等你回答。

12. 待答项（P2）：
    - 出现时，输入框上方固定显示一张琥珀色卡片，会话浏览器里对应会话也显示琥珀点；
    - 写工具审批：工具名、参数摘要、命令全文、diff 预览（复用 `internal/diffview` 的统一 diff 输出）。选项与终端一致：允许一次 / 本会话允许 / 总是允许 / 拒绝并说明；
    - 提问：问题与选项（单选、多选、其他输入）；
    - 记忆写入确认：内容预览，允许或拒绝；
    - 终端先回答时，卡片变为“已在终端回答：允许一次”，2 秒后收起。

13. 中止与结束（P2）：回合进行中，输入框右侧出现“停止”，等同 Ctrl-C 中止当前回合；需要确认。

14. 新建与接管（P3）：
    - 会话浏览器顶部加“新会话”：选择目录（从已知项目里选或输入路径）、模型、模式（只读 / 可写），然后发出第一条消息；
    - 没有 chat 在运行的会话，输入框可直接续接，回合在 `suga web` 进程里跑；
    - 终端随后打开同一会话时，按现有文件锁规则拒绝或等待，页面显示“这个会话正在由网页运行”。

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
- 渲染：模型输出与工具结果经 DOMPurify，markdown 不允许原始 HTML 里的脚本、事件属性与外部图片。工具输出按纯文本显示。
- 唯一的写路径是投递，它的权限与本机 `suga send` 相同：能访问本机回环和 token 的人，本来就能在终端运行 `suga send`。审批仍在终端，网页发来的消息不能绕过审批。
- `inspect trace --web` 现在没有 token，改造后加上，属于收紧。

数据：

- store 只用只读句柄，不建库、不迁移、不写库。投递经 chat 进程，由 Runner 落库。`ScanDir` 清理死进程登记文件是现有行为。
- 读到存根时按需读 `bodies.jsonl`，不复制，不缓存到磁盘。

运维：

- `suga web` 是前台进程，Ctrl-C 退出，不做守护进程。
- 日志：启动地址（不含 token）、投递结果、5xx 错误。

回滚：

- 回退到上一版 suga 即可：本项不改存储与协议，不迁移数据。
- `inspect trace --web` 的旧页面在 P1 删除。回退版本时它随旧版本回来。

构建：

- `make web` 需要 node 与 pnpm，构建到 `internal/webui/dist`（不进 git）；`make build`、`make install` 依赖它。
- 只用 `go build` 不需要 node，得到占位页。
- CI 新增前端 job：`pnpm install --frozen-lockfile`、vitest、`pnpm build`；Go job 不依赖它，用占位页编译。`release.yml` 先构建前端再构建 Go。

测试：

- Go 侧：
  - `internal/web` 的 HTTP 测试覆盖 token、Host、Origin、各接口与投递错误映射（投递用假 socket 服务）；
  - `internal/personal/store` 的 `EntriesPage` 覆盖跨回合边界、无 turn_id 条目、到头；
  - 流：新增条目与事件按序推送、游标续传不漏不重、ping、客户端断开后检查循环退出（不泄漏 goroutine）、服务退出时流关闭；
  - `internal/personal` 的时间线归类覆盖每个行类型与未知 kind；
  - CLI 至少一个测试经 `app.Run([]string{"web", ...})` 真实分发（GR110），另测 `inspect trace --web` 的分发；
  - `internal/web/layering_test.go` 守依赖方向。
- 契约 fixture：Go 测试用 `BuildTraceView`、各 API handler 生成 JSON fixture 写到 `web/src/__fixtures__/`，并比对仓库里的版本，不一致即失败（`-update` 重写）。vitest 用这些 fixture 渲染各视图。这样“Go 数据 → 页面渲染”的契约检查保留下来。
  - 输入用固定时钟与固定 id 构造的内存 store，不读本机环境；
  - 输出前规范化：时间戳换成固定值、临时路径换成 `<TMP>`、版本换成 `<VERSION>`、map 键排序、路径分隔符统一为 `/`；
  - 环境视图的 fixture 由构造的 env 结构生成，不调用 `LoadLocalEnv`。
- 迁移用例：`traceweb_render_test.go` 现有的检查（各标签渲染不出现 `[object ...]`、空数据、长文本截断）逐条改写为 vitest 用例。
- 端到端：`suga web` 启动后用 HTTP 客户端走一遍 info → projects → sessions → entries → body → messages，投递对端是真实 `suga chat`（ptye2e 假模型），确认消息进入会话记录。
- 反向验证：去掉 token 校验、去掉 `EntriesPage` 的下界计算、去掉流的游标续传，对应测试必须失败。

## 决策

- D1 入口：新子命令 `suga web`，`inspect trace --web` 改为复用它（用户 12-11）。
- D2 前端栈：Vue 3 + Vite + TS，与 gofer 同栈；构建产物不进 git，与 gofer 相同（用户 12-11）。
- D3 P1 范围：浏览、详情、时间线、投递，审批仍在终端（用户 12-11）；加上从旧页面迁移的上下文、分析、环境三个视图（删除旧页面的必要条件）。其余按“P1 落地与后置”。
- D4 界面：本文一次定稿三期全部屏幕。P2/P3 实施时只补数据源和后端机制，不重做布局（用户 12-11“UI 设计按最全的来”）。
- D5 鉴权：回环、每次启动的随机 token、Host 校验、Origin 校验（沿用 10-14 调研结论）。
- D6 旧页面：P1 删除 `traceweb.html` 与 node DOM 测试，前提是“旧页面对照”逐项通过；`BuildTraceViewSince`、`AnalyzeTrace` 等读层保留并复用；契约检查改为 Go fixture + vitest。
- D7 实时：P1 用服务端推送的流（用户 12-11 同意），只为打开详情的会话建立；服务端按会话检查库内新增（运行中 1s，否则 5s）并推增量，断线按游标续传；会话列表不推送。P2 在同一条流上加逐字输出与待答项；不提前建进程内事件总线（SR1405）。
- D8 视觉：状态色语义与 gofer 一致，底色与强调色不同；最有辨识度的元素是回合脊线。

## 待确认事项

- Q1（已定，用户 12-11）：默认列出全部项目，启动目录所在项目展开在最上面。
- Q2（已定）：IBM Plex Sans 加 Plex Mono。
- Q3（已定）：手机布局进 P1；用量视图、浅色主题、英文界面后置。
- 原型：`docs/design/2026-12-11-suga-web-prototype.html`（静态假数据，单文件），用户看过原型后再批准设计。

## 结论与人工计划 Gate

本设计确定 suga web 的三期界面与 P1 的后端方案。评审通过后请求用户批准；批准只授权编写 P1 实施计划，不授权实施。P2、P3 实施前各自另出设计修订与计划。

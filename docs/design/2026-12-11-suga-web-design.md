<!-- template_id: design; template_version: 1.2.0 -->
# suga web 设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-11 | Claude | 初稿：界面按三期完整设计，第一期实施会话浏览器、会话详情、时间线与向运行中会话投递消息 |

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
- `suga trace --web` 一次只能开一个会话，页面是单 HTML 加原生 JS，只有时间线。

用户先后提出两项需求：

- `suga-lrqy`（2026-10-14）：在网页里与 agent 交互。10-30 暂停，原因是“做简单了没用，复杂了要很多工作”。
- `suga-p5rx`（2026-12-10）：
  - 按项目浏览历史会话；
  - 完整查看会话内容，长内容先显示部分，点开再拉全文；
  - 显示关键时间线。

12-11 用户恢复 `suga-lrqy` 并定了方向：

- 第一期是会话浏览器加输入框；
- 前端用 Vue 3 + Vite + TypeScript；
- 新增 `suga web` 子命令，`trace --web` 的页面并进来。

用户可见结果（P1 完成时）：

1. 运行 `suga web`，浏览器打开本机页面，左侧按项目列出全部会话，可以搜索。
2. 点开一个会话，看到每轮的用户消息、回复、思考、工具调用。超过一屏的内容折叠，点“展开全文”再从服务端拉取。
3. 切到“时间线”，看到回合、模型调用、工具、审批等待、子 agent、压缩、空闲整理、hook、插话、错误，按时间排列。时间线覆盖现有 `trace --web` 页面的全部信息。
4. 会话有 chat 在运行时，页面底部出现输入框。发出的消息进入那个 chat，和 `suga send` 一样，以普通消息或插话的形式出现。审批仍在终端处理。
5. `suga trace --web <id>` 改为打开新页面的时间线。旧的单 HTML 页面删除。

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
- `suga trace --web` 改为启动同一服务并打开时间线；
- 删除 `internal/personal/traceweb.html` 与它的 node DOM 测试，前端测试改用 vitest；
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

## 已确认事实与规范

现有 trace web：

- `internal/personal/traceweb.go:19-20` 用 `//go:embed traceweb.html` 内嵌单页。路由 `/`、`/api/session`、`/api/env`（`:357-416`），只读，不区分 HTTP 方法。
- 没有 token，也没有 Origin 检查。只要求监听地址是回环地址（`:359-365`）。`--addr` 默认 `127.0.0.1:0`（`internal/cli/trace.go:41`）。
- 增量拉取用 `since_seq`、`since_event`。会话在运行时每 5s 轮询一次，否则每 15s（`traceweb.html:76,504-521`）。
- 单条长文本上限 64KB（`traceweb.go:23-24`）。
- 渲染测试用 node 加最小 DOM（`traceweb_render_test.go`、`testdata/traceweb_check.js`），没装 node 时 Skip。

存储：

- 表结构在 `store/migrations/20261008-230000-create-core-store.sql`：
  - `sessions(id,title,cwd,status,last_turn_id,created_at,updated_at,meta_json)`
  - `turns`
  - `entries(session_id,seq,turn_id,type,json,body_ref)`
  - `events(id,session_id,turn_id,kind,name,status,started_at,duration_ms,ttft_ms,tokens…,error,attrs_json)`
- 项目归属只有 `sessions.cwd`，没有索引。`ListSessions` 全表按 `updated_at DESC` 读出（`store/sessions.go:82-100`）。`suga session list` 在内存里按目录过滤（`internal/cli/sessions.go:124-195`）。
- 子 agent 会话靠 meta 识别：`IsAgentSession`、`ParentSession`（`sessions.go:134-149`）。会话来源见 `store/session_origin.go:31`。
- 长内容：超过 1024 字节的 tool/assistant 条目正文外置到 `bodies.jsonl`。库里只留存根和 120 字符预览（`store/toolbody.go:20-65`）。`EntryFilter.NoHydrate` 只取存根，`HydrateEntries` 按需读回（`types.go:225-235`，`toolbody.go:523`）。
- `store.OpenReadOnly`（`store.go:274`）不建库、不迁移、不写入。

事件：

- kind 定义在 `store/types.go:56-153`：
  - model、tool、denial、turn、compaction、tool_search、turn_context、config、schedule、fold、context、context_cleared、hook、task、session、steer、add_dir、local_command、budget、undo、verify、nudge、output_schema、loop_guard、tool_interrupted。
- 审批没有独立的 kind，挂在 tool 事件的 attrs 上：approval、approval_rule、approval_scope、approval_wait_ms（`personal/trace.go:299-316`）。
- 子 agent：前台派发是 name=`agent` 的 tool 事件；后台是 `task` 事件且 `attrs.kind=agent`（`trace.go:433-443`）。
- 错误在各事件的 status/error 字段里，没有单独的 kind。

投递：

- 运行中的进程在 `$SUGA_HOME/run/<pid>.json` 登记 Record（`process.go:22-41`）。`ScanDir` 加 `ResolveScan` 按会话 id 或短名找到进程（`process.go:709,913`）。
- `Send` 在 socket 上收发单个 JSON：请求 type 为 deliver，带 text、from、mode（followup/steer）；单个请求上限 1MB；进程不在线时返回 `ErrNotOnline`（`process.go:118-171,757-790`）。
- 只有 chat 会起 socket 服务（`internal/chat/session_name.go:73`）。投递进来的输入在 chat 里带 `injected:true`，永远当普通消息处理（`chat.go:657-661`）。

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
- 参照项目 gofer：前端源码在 `web/`（Vue 3 + Vite + TS + vue-router + marked + dompurify + lucide + @fontsource），构建到 `internal/webui/dist`，由 `internal/webui/embed.go` 的 `//go:embed all:dist` 嵌入。gofer 的 dist 被 git 忽略，仓库里只放 `placeholder.html`。
- 适用规范：
  - SR1403、SR1405 / SR1405.1、SR1410（最小充分，P2/P3 机制不提前实现）；
  - SR1409（暴露度）；
  - GR104（单文件 ≤1000 行）、GR107（入口薄）、GR108（装配只装配）、GR109（写路径不吞错误）、GR110（CLI 经真实分发测试）；
  - SR2002（测试断言）、SR2003（gcli 参数先声明再取值）、SR2004（CLI 结构参照 gofer/suga）。

## 总体方案

分三期，P1 只读为主，加一条投递写路径：

| 期 | 后端 | 用户能做的事 |
|---|---|---|
| P1（本次实施） | `suga web` 独立进程，用只读句柄读库，投递走会话 socket（路线 A） | 浏览、搜索、完整查看会话、时间线、用量与环境；向运行中的 chat 发消息或插话 |
| P2 | `suga chat --web`：HTTP 服务起在 chat 进程内（路线 B）；会话级事件订阅加 SSE | 流式看思考和正文；在网页上回答审批、提问、记忆确认，终端和网页先到先得；网页上中止回合 |
| P3 | `suga web` 对没有 chat 在运行的会话自己跑回合（路线 C，靠文件锁与终端互斥） | 在网页里新建、续接会话；选模型和模式；接管已退出的会话 |

P1 的接口按 P2/P3 会用到的形状设计：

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
                                └── wiring.LoadLocalEnv（环境视图）
                                        │ deliver
                                        ▼
                              运行中的 suga chat 进程（跑回合、写库、终端审批）
```

P1 的写者只有 chat 进程。网页不直写 store（调研文档的约束：sessions/turns 没有 CAS，绕过 Runner 就绕过了三层锁）。

### 代码组织

参照 gofer（`cmd/gofer/main.go` 入口薄，`internal/commands`，`internal/webui/embed.go`）与 suga 自身（`internal/cli` 命令，`internal/wiring` 装配）：

| 位置 | 内容 |
|---|---|
| `internal/cli/web.go` | `suga web` 命令：声明 `--addr`、`--no-open`、`[session]` 参数，调用装配后启动服务；文件保持薄 |
| `internal/cli/trace.go` | `--web` 改为调用同一个服务，打开 `#/s/<id>/timeline` |
| `internal/wiring/web.go` | 组装 `web.Deps`：只读 store、进程目录、环境加载函数、版本信息 |
| `internal/web/` | `server.go`（监听、token、Host/Origin 校验、静态资源）、`api_sessions.go`、`api_entries.go`、`api_events.go`、`api_deliver.go`、`dto.go`、`timeline.go`（事件归类，复用 `personal.AnalyzeTrace`） |
| `internal/webui/` | `embed.go`（`//go:embed all:dist`）与构建产物 `dist/` |
| `web/` | Vue 工程：`src/views`、`src/components`、`src/api`、`src/styles/tokens.css`、`src/i18n`，vitest 测试 |

依赖方向：`cli → wiring → web → personal/store、personal/process`。

- `internal/web` 不依赖 `internal/cli`、`internal/chat`、`internal/wiring`。新增 `internal/web/layering_test.go` 守住这一点（照 `internal/decide/layering_test.go` 的写法）。
- trace 页面的读层（`BuildTraceViewSince`、`AnalyzeTrace`）留在 `internal/personal`，`internal/web` 调用它，不复制。

偏离 gofer 的一处：构建产物 `internal/webui/dist` 提交进仓库，不像 gofer 那样忽略。

- 理由：用户 12-11 定的“构建产物提交进仓库”。这样不装 node 也能 `go build`、`go install` 出带页面的二进制。suga 有 `go install` 用户，gofer 只经 release 安装。
- 代价：每次前端改动都会带一批 hash 文件名的改动。用 `.gitattributes` 把 `internal/webui/dist/**` 标为 `linguist-generated -diff`，减少评审噪声。

### 接口（P1）

所有 `/api/*` 都要求 `Authorization: Bearer <token>`。响应是 JSON，错误为 `{error:{code,message}}`。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/info` | 版本、`SUGA_HOME`、当前目录、能力开关（`deliver:true`；P2 起 `stream`，P3 起 `run`） |
| `GET /api/projects` | 按 cwd 聚合：路径、会话数、最近更新时间、是否有运行中的会话；默认不含子 agent 会话 |
| `GET /api/sessions?cwd=&q=&status=&origin=&agents=&before=&limit=` | 会话列表，按 `updated_at` 倒序，`before` 是游标；`q` 匹配标题与 id 前缀；每项带 `live`（有无运行中进程）与 `children`（子 agent 会话数） |
| `GET /api/sessions/{id}` | 会话头：标题、cwd、状态、起止时间、回合数、用量汇总、origin、父会话、`live` 进程信息（pid、kind、state、是否可投递） |
| `GET /api/sessions/{id}/entries?since_seq=&turn=&limit=` | 条目，存根不展开；长文本截到 4KB 并带 `truncated:true`、`full_len` |
| `GET /api/sessions/{id}/entries/{seq}/body` | 单条全文：读 `HydrateEntries`，上限 4MB，超出时返回前 4MB 并标 `truncated` |
| `GET /api/sessions/{id}/events?after_id=&kinds=&with_agents=` | 事件增量 |
| `GET /api/sessions/{id}/timeline` | 归类后的时间线（见“时间线归类”）与 `AnalyzeTrace` 摘要 |
| `GET /api/sessions/{id}/env` | 等同现有 `/api/env` |
| `POST /api/sessions/{id}/messages` | 请求体 `{text, mode: "followup"\|"steer"}`，详见“投递”流程 |

P1 的实时性靠轮询：会话 `live` 时每 3s 拉一次 entries/events 增量，否则不轮询，只提供手动刷新。

## 关键流程

### 启动与鉴权

1. `suga web [session] [--addr 127.0.0.1:0] [--no-open]`：
   - 非回环地址直接报错；
   - 生成 32 字节随机 token，只在进程内存里；
   - 打印并打开 `http://127.0.0.1:<port>/#/?t=<token>`，带 `session` 时打开 `#/s/<id>`。
2. 页面读到 hash 里的 token，存入 `sessionStorage`，用 `history.replaceState` 从地址栏去掉。之后的请求都带 Bearer 头。
3. 服务端对每个请求校验：
   - `Host` 必须是 `127.0.0.1:<port>`、`localhost:<port>` 或 `[::1]:<port>`，防 DNS 重绑定；
   - `/api/*` 的 token 用常量时间比较；
   - POST 若带 `Origin`，必须与 Host 同源；
   - 请求体上限 1MB。
4. 静态资源不需要 token，里面不含会话数据。响应加 `Content-Security-Policy: default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'` 和 `X-Content-Type-Options: nosniff`。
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
  B->>W: GET /api/sessions/{id} + entries?limit=…
  W->>S: ListEntries(NoHydrate)
  Note over B: 长内容显示前 4KB 或 120 字预览
  B->>W: GET entries/{seq}/body（点“展开全文”）
  W->>S: HydrateEntries(seq)
```

- 条目分页：首屏取最近 N 回合（默认 20），向上滚动再取更早的。按回合取，不按条目数取，避免一个回合被截成两半。
- 子 agent：父会话里的 `agent` 工具行显示子会话标题和结论摘要，点开进入子会话详情；子会话头部有“返回父会话”。

### 时间线归类

时间线用 `events` 加条目时间，归成下列行类型；每类有固定图标与颜色（见“视觉”）：

| 行类型 | 来源 |
|---|---|
| 回合 | `turn` 事件：起止、状态、stop_reason |
| 模型调用 | `model`：TTFT、耗时、四项 token、模型名 |
| 工具 | `tool`：名称、参数摘要、耗时、状态；attrs 里有 approval 时显示审批来源与等待时长 |
| 拒绝 | `denial`、`tool_interrupted` |
| 子 agent | name=`agent` 的 tool、`task` 且 `attrs.kind=agent`；可展开子会话事件（`with_agents`） |
| 压缩与上下文 | `compaction`、`fold`、`context`、`context_cleared`、`turn_context` |
| 整理与调度 | `schedule` |
| hook | `hook` |
| 插话与投递 | `steer`；条目里 injected 或 from 为 web 的消息 |
| 本地命令 | `local_command`、`add_dir`、`undo` |
| 守卫 | `budget`、`loop_guard`、`nudge`、`verify`、`output_schema` |
| 错误 | 任一事件 status 为 error 或 error 字段非空，叠加错误标记 |

未知 kind 归入“其他”，照原样显示 kind 和 name，不丢弃。现有 `trace --web` 显示的每一项都要能在新时间线里找到，P1 验收逐项核对。

### 投递（P1 唯一的写路径）

1. 页面在会话头的 `live.deliverable` 为真时显示输入框。
2. `POST /api/sessions/{id}/messages {text, mode}`：
   - 服务端用 `ScanDir` 加 `ResolveScan(id)` 找到进程；
   - 调 `process.Send(record, Request{type:"deliver", session_id, text, from:"web", mode})`；
   - text 为空或超过 1MB 时返回 400。
3. 结果映射：
   - `ok` 返回 200，带 `queued`、`steered`、`message_id`；
   - `ErrNotOnline` 或找不到进程时返回 409，页面提示“这个会话没有正在运行的 chat。在终端运行 suga chat --resume <短名> 后再发送”；
   - 其他错误返回 502，原样显示错误信息。
   - 所有错误都返回给页面并写进服务端日志，不丢（GR109）。
4. 发送后输入框清空。消息先以“已送达，等待回合”的状态显示在对话末尾，轮询拿到对应条目后换成正式条目。
5. trace 口径：chat 端已有的处理会把这条输入记成普通 user 条目，并带 `[来自 web]` 前缀和 injected 标记，P1 不改 chat。请求里的 `from:"web"` 已经能区分来源，不另加事件。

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

- 只有一处主动动效：轮询或流式拿到新条目时，新节点在脊线上淡入，下方内容平移。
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
   - 会话项：标题、相对时间、状态图标（运行中 / 空闲 / 已归档）、来源标记（chat / run / acp / gofer / web）、子 agent 数；
   - 筛选：状态、来源、显示子 agent 会话；
   - 空状态：“这个目录还没有 suga 会话。在终端运行 suga chat 开始第一个会话。”

2. 会话头（P1）：
   - 标题、完整 cwd（可复制）、回合数、总 token、总耗时、模型；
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
   - 长内容：超过 4KB 或存根的条目显示截断标记与“展开全文（共 N KB）”。全文超过 200KB 时在检查器里分块虚拟滚动。

4. 时间线视图（P1）：
   - 横轴是会话时间。每行一个事件：左侧是行类型图标与名称，右侧是按比例的耗时条；模型调用条上用浅色段表示 TTFT；
   - 审批等待在工具条前用琥珀色段画出；
   - 顶部是 `AnalyzeTrace` 摘要：回合数、模型调用数、工具调用数、审批等待总时长、错误数、最慢的工具；
   - 筛选：按行类型多选，并有“只看错误”和“只看等待”；
   - 子 agent 行可展开，内嵌子会话的事件，缩进一级；
   - 点击一行在检查器里显示事件 attrs 与关联条目。

5. 用量视图（P1）：
   - 按回合列出输入、输出、缓存读、缓存写的 token 与费用估算（来自已有的价格配置与事件 token）；
   - 按模型汇总；
   - 不另做图表库，用表格加行内比例条。

6. 环境视图（P1）：现有 `/api/env` 的内容，即项目配置、规则文件、skills、MCP。

7. 检查器（P1）：
   - 标签页：参数、结果、原始 JSON；
   - 结果按需拉全文，可复制，可在新标签打开纯文本；
   - 工具结果里的路径与行号显示为可复制文本，不做跳转。

8. 输入框（P1）：
   - 只在会话有 chat 在运行时出现；
   - 回车发送，Shift+回车换行；
   - 发送方式：“发送”时消息排在当前回合之后；“插话”时消息插入当前回合，仅在回合进行中可用；
   - 发送中按钮置灰；失败时消息留在输入框，下方显示错误原因；
   - 没有 chat 在运行时，输入框位置显示“这个会话没有正在运行的 chat。在终端运行 `suga chat --resume <短名>` 后可以从这里发消息。”，后面带复制按钮。P3 起这里换成“在这里续接”。

9. 流式回复（P2）：
   - 正在生成的回复显示在当前回合末尾，有闪烁光标；思考流显示在可折叠区；
   - 工具行状态从“运行中”实时变为完成，带计时；
   - 会话头显示当前阶段：等待模型 / 执行工具 / 等你回答。

10. 待答项（P2）：
    - 出现时，输入框上方固定显示一张琥珀色卡片，会话浏览器里对应会话也显示琥珀点；
    - 写工具审批：工具名、参数摘要、命令全文、diff 预览（复用 `internal/diffview` 的统一 diff 输出）。选项与终端一致：允许一次 / 本会话允许 / 总是允许 / 拒绝并说明；
    - 提问：问题与选项（单选、多选、其他输入）；
    - 记忆写入确认：内容预览，允许或拒绝；
    - 终端先回答时，卡片变为“已在终端回答：允许一次”，2 秒后收起。

11. 中止与结束（P2）：回合进行中，输入框右侧出现“停止”，等同 Ctrl-C 中止当前回合；需要确认。

12. 新建与接管（P3）：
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
- token 不写盘，不进日志；打印的地址里带 token 是为了打开页面，与 Jupyter 的做法相同。
- 渲染：模型输出与工具结果经 DOMPurify，markdown 不允许原始 HTML 里的脚本、事件属性与外部图片。工具输出按纯文本显示。
- 唯一的写路径是投递，它的权限与本机 `suga send` 相同：能访问本机回环和 token 的人，本来就能在终端运行 `suga send`。审批仍在终端，网页发来的消息不能绕过审批。
- `trace --web` 现在没有 token，改造后加上，属于收紧。

数据：

- 只读句柄，不建库、不迁移、不写库。投递经 chat 进程，由 Runner 落库。
- 读到存根时按需读 `bodies.jsonl`，不复制，不缓存到磁盘。

运维：

- `suga web` 是前台进程，Ctrl-C 退出，不做守护进程。
- 日志：启动地址（不含 token）、投递结果、5xx 错误。

回滚：

- 回退到上一版 suga 即可：本项不改存储与协议，不迁移数据。
- `trace --web` 的旧页面在 P1 删除。回退版本时它随旧版本回来。

构建：

- `make web` 需要 node 与 pnpm，构建到 `internal/webui/dist` 并提交。
- `make build` 不依赖 node。
- CI 加一步检查：`internal/webui/dist` 里的 `index.html` 引用的资源文件都存在。CI 不重跑前端构建，前端测试（vitest）在 CI 的独立 job 里跑。

## 决策

- D1 入口：新子命令 `suga web`，`trace --web` 改为复用它（用户 12-11）。
- D2 前端栈：Vue 3 + Vite + TS，与 gofer 同栈。构建产物提交进仓库，这一点与 gofer 不同，理由见“代码组织”（用户 12-11）。
- D3 P1 范围：浏览、详情、时间线、用量、环境、投递；审批仍在终端（用户 12-11）。
- D4 界面：本文一次定稿三期全部屏幕。P2/P3 实施时只补数据源和后端机制，不重做布局（用户 12-11“UI 设计按最全的来”）。
- D5 鉴权：回环、每次启动的随机 token、Host 校验、Origin 校验（沿用 10-14 调研结论）。
- D6 旧页面：P1 删除 `traceweb.html` 与 node DOM 测试，`BuildTraceViewSince`、`AnalyzeTrace` 等读层保留并复用。
- D7 实时：P1 用轮询（运行中 3s），P2 再引入 SSE；不提前建事件总线（SR1405）。
- D8 视觉：状态色语义与 gofer 一致，底色与强调色不同；最有辨识度的元素是回合脊线。

## 待确认事项

- Q1 浏览器里看到的会话范围：默认列出全部项目（等同 `session list --all`），还是默认只看启动目录所在项目、可切换到全部？本文按“全部项目，启动目录所在项目展开在最上面”写。
- Q2 字体：本文选 IBM Plex Sans 加 Plex Mono，与 gofer 的 Schibsted Grotesk 区分。若希望 suga 与 gofer 的界面看起来是同一家族，可以改用 gofer 的字体组合。

## 结论与人工计划 Gate

本设计确定 suga web 的三期界面与 P1 的后端方案。评审通过后请求用户批准；批准只授权编写 P1 实施计划，不授权实施。P2、P3 实施前各自另出设计修订与计划。

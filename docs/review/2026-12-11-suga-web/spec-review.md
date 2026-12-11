# suga web 设计评审（spec 轴）

- 对象：docs/design/2026-12-11-suga-web-design.md（Draft 0.1）
- 提交：c36c8315；轴=spec；轮次=1；只读评审，未改代码与设计。

## 事实核对

| 声明 | 结果 | 证据 |
|---|---|---|
| traceweb.go:19-20 `//go:embed traceweb.html`；路由 `/`、`/api/session`、`/api/env`，不分方法 | 属实 | traceweb.go:19-20、371-401 |
| 无 token / Origin 检查，只要求回环；`--addr` 默认 `127.0.0.1:0` | 属实 | traceweb.go:359-365；cli/trace.go:41 |
| 增量 `since_seq`/`since_event`；运行时 5s、否则 15s | 属实，但轮询按 `session.status=="running"`，且需手动打开“自动刷新” | traceweb.html:76、63、517-521 |
| 单条长文本上限 64KB | 属实 | traceweb.go:22-24 |
| node 最小 DOM 渲染测试，无 node 时 Skip | 属实；CI 的 ubuntu/windows runner 自带 node，测试实际在跑 | traceweb_render_test.go:20-24；testdata/traceweb_check.js |
| 表结构在 `store/migrations/...create-core-store.sql`，entries 含 body_ref | 路径应为 `internal/personal/store/migrations/`；`body_ref` 来自 20261019 的迁移 | 20261019-120000-add-entry-body-ref.sql |
| cwd 无索引；ListSessions 全表 updated_at DESC | 属实 | store/sessions.go:82-100 |
| `session list` 内存按目录过滤 | 属实（用 `personal.SameDir`，Windows 忽略大小写） | cli/sessions.go:124-195；personal/cwd.go:62-74 |
| IsAgentSession / ParentSession；SessionOrigin | 属实 | store/sessions.go:139-149；session_origin.go:31 |
| >1024 字节的 tool/assistant 外置到 bodies.jsonl，只留存根和 120 字预览 | 部分不准：assistant 存根保留完整 Content；120 字预览只针对 tool；旧名 tools.jsonl 仍读 | toolbody.go:20-65；types.go:225-234 |
| NoHydrate / HydrateEntries | 属实；但 `Entry.bodyRef` 未导出，只有 `Stub()` | types.go:189-198；toolbody.go:523 |
| OpenReadOnly 不建库、不迁移、不写 | 属实 | store.go:270-306 |
| 事件 kind 列表（25 个） | 属实 | store/types.go:57-153 |
| 审批挂在 tool attrs（approval/approval_rule/approval_scope/approval_wait_ms） | 属实 | personal/trace.go:299-316 |
| 子 agent：tool name=agent；task attrs.kind=agent | 属实 | trace.go:433-443 |
| Record 登记于 `$SUGA_HOME/run/<pid>.json`；ScanDir + ResolveScan | 属实；ScanDir 会删除死进程的 record 与 socket | process.go:22-41、709-747、913；cli/ps.go:57 |
| Send：type deliver，带 text/from/mode（followup/steer），1MB 上限，ErrNotOnline | 部分不准：常量是 `follow_up`；`message_id` 只在 Request.ID 非空时回显；另有 ErrQueueFull/ErrRecordUnreadable 等 | process.go:64-73、118-171、486、757-833 |
| 只有 chat 起 socket；投递进 chat 带 injected，永远当普通消息 | 属实；只有 StartMessages 写 Record，Kind 恒为 "chat" | session_name.go:73；process.go:406；chat.go:657-661 |
| chat 端把投递记成带 `[来自 web]` 前缀的 user 条目并带 injected 标记 | 属实，前缀由 from 生成；injected 落库为 metadata `suga.injected` | chat_input.go:304-310；runner.go:749-753；segment_handoff.go:53 |
| Emit 四个消费者 | 属实 | chat_turn.go:334；acpserver/server.go:428；cli/run.go:524；subagent.go:147 |
| 命令注册 root.go:64-80；四处 layering_test | 属实 | root.go:63-80；internal/decide、pkg/agentcore、pkg/chatui、codeintel |
| gofer：web/ 栈、`//go:embed all:dist`、dist 被忽略只放 placeholder | 属实 | gofer web/package.json；internal/webui/embed.go；`git ls-files internal/webui` |
| `suga trace --web <id>` | 不准：顶层 trace 已在 v0.38 移除，现为 `suga inspect trace --web` | cli/legacy_args.go:42-49；root.go:87-91 |
| `trace --web` 读层 `BuildTraceViewSince`、`AnalyzeTrace`、`wiring.LoadLocalEnv` | 属实 | traceweb.go:113；analyze.go:195；wiring/localenv.go:89 |

## CORE_BLOCKING

### S-1 删除旧页面会丢掉“上下文”“分析”两页和多项时间线能力，设计却声称全覆盖（MISSING_FUNCTION）

- 证据：
  - 旧页面有四个标签：时间线、上下文、分析、本机环境（traceweb.html:64）。新设计的视图只有对话、时间线、用量、环境（设计“名词”与“屏幕与组件”3–6），没有“上下文”和“分析”。
  - “上下文”页（traceweb.html:336 renderContext）包含：
    - 每回合上下文组成堆叠条（PARTS 12 段）；
    - 每次模型调用的输入、缓存命中、输出柱图；
    - 各回合 user entry 的分类（用户输入 / 插话 / 后台任务通知）。
  - 事件详情里还有“分段上下文原文”（compaction 条目 raw.context）。
  - “分析”页输出整份 `TraceAnalysis`（html:369 renderAnalysis）。包括 rereads、repeated_commands、阶段步数、cache 与 prefix 复用、后台任务、子 agent 等，check.js:106-115 逐项校验。新设计只在时间线顶部放一行摘要。
  - 环境页旧版还有：“与会话记录核对”（html:381 envChecks，对比最后的 turn_context/context 与本机现状）、模型、工具 schema、Hooks、记忆后端。新设计第 6 项只写“项目配置、规则文件、skills、MCP”。
  - 时间线归类表漏了几类，会落入“其他”，失去旧页面的专门命名（check.js:67-86）：
    - 非 agent 的 `task`：后台 shell、watch、Stop hook；
    - `tool_search`、`config`、`session`。
  - 自动刷新退化：
    - 旧页面按 `session.status=="running"` 轮询（html:521），对 `suga run`、ACP（含 gofer job）会话都有效；
    - 新设计只在 `live` 时轮询，而 `live` 来自 Record，只有 chat 会写（process.go:406）；
    - 场景：在页面里看一个正在跑的 gofer 派发的 suga job，页面不再自动更新。
  - 旧的 `#tab=`、`#ev=<id>` 深链（html:541）、文本搜索和 slow 过滤在新设计里也没有对应。
- 改法：
  - 增加一张“旧页面信息 → 新位置”对照表，作为 P1 验收清单；
  - 补“上下文”与“分析”视图，或明确并入哪个视图的哪一块；
  - 时间线归类补上 task（shell/watch/hook）、tool_search、config、session；
  - 轮询条件改为 `live || status=="running"`；
  - 写明深链路由。

### S-2 “按回合分页、向上加载更早”的接口无法用现有 API 表达（MISSING_FUNCTION）

- 证据：
  - 设计的接口是 `entries?since_seq=&turn=&limit=`。`EntryFilter` 只有 SinceSeq/TurnID/Types/Limit（types.go:225-234），`ListEntries` 固定 `ORDER BY seq ASC LIMIT n`（entries.go:213-229）。所以 `limit` 取到的是最早的 n 条，不是最近的。
  - 没有 `before`/`before_seq` 游标；`turn=` 只取单回合。
  - handoff、compaction 条目写入时没有 turn_id（handoff.go:156、segment.go:248）。逐回合取会漏掉这些条目，而设计要把压缩、分段交接显示为分隔标记。
  - 场景：打开一个 300 回合的会话，首屏应显示最近 20 回合。按当前接口只能拿到前几回合；或者一次全量加载，这又违背“长内容按需加载”。
  - 设计承诺“分页游标在三期里不变”（总体方案），所以游标必须在 P1 定准。
- 改法：
  - 定义游标，例如 `before_seq=&turns=N`。服务端用 `ListTurns`（turns.go:61，按 started_at 升序）确定最近 N 回合，换算成 seq 区间，再按区间读取，无 turn_id 的条目随区间带回；
  - store 侧加 `BeforeSeq` 加降序（或按 seq 区间读）的只读查询，并写进“代码组织”；
  - 首屏和“加载更早”的返回体带下一游标。

## CORE_CORRECTIVE

### S-3 命令名错误（user_visible_effect: true）

- 用户可见结果 5、范围、D6、回滚都写 `suga trace --web`，但顶层 `trace` 在 v0.38 已移除，只剩错误提示（legacy_args.go:42-49）。
- 改为 `suga inspect trace --web`。

### S-4 投递细节与 process 实现不一致

- mode：
  - 常量是 `follow_up`（process.go:68），设计写 `followup`；
  - 非 steer 的值都会当成 follow-up，所以不会出错；但 API 契约要三期沿用，应明确映射，或直接用 `follow_up`。
- `message_id`：
  - 只在 Request.ID 非空时回显（process.go:170-172）。服务端需要自己生成 ID，设计没写；
  - 生成 ID 还能防止重复发送（同一 ID 不会入队两次）。
- 错误映射只写了 ok/ErrNotOnline/其他，缺：
  - `ErrQueueFull`（队列满，应为 429 或 409 并给出可读提示）；
  - `ErrRecordUnreadable`（应提示重试，不能报“没有运行中的 chat”）；
  - `invalid_request`。
- 上限：
  - HTTP 请求体上限 1MB，与 socket 端 `LimitReader(1<<20)`（process.go:486）一样大；
  - JSON 转义会把 `<>&` 变成 6 字节，接近 1MB 的文本在 socket 端会解析失败；
  - text 上限应留余量（例如 768KB）。
- 来源判断：
  - “from:"web" 已能区分来源”不准确：from 不单独落库，只体现在条目正文的 `[来自 web] ` 前缀和 `suga.injected` 元数据里；
  - 插话走 metaSteer，Source 为 `send:web`（steer_send.go:121-122）；
  - 对话视图“来自 web”标记的判定规则要写明（解析前缀，或读哪个元数据）。
- 第 4 步“轮询拿到对应条目后替换”没有匹配规则，需要写明（按前缀加正文，在 since_seq 之后匹配）。

### S-5 存根条目的 `full_len`/“共 N KB”拿不到

- 用 NoHydrate 读出的 tool 存根只有 120 字预览。`bodyRef` 未导出（types.go:192），对外只有 `Stub()`。
- 不读 bodies 文件就无法得到全文长度，设计里的 `full_len` 与“展开全文（共 N KB）”因此没有数据来源。
- 改法：二选一。
  - store 加只读访问器，解析 body_ref 的 len（`<off>,<len>,<sha>`，即原始 JSON 字节数，需注明口径）；
  - 或者存根不显示大小。
- 另外，“单条全文”对 assistant 条目指哪个字段（正文、思考、参数）要写明。

### S-6 构建产物提交与仓库现状冲突，CI 检查不够

- 根 `.gitignore` 有 `dist/`，会忽略 `internal/webui/dist`。设计要提交 dist，却没提这一点。
  - 需要加 `!internal/webui/dist/`，或换目录名。
  - 否则 `go install` 时没有文件可嵌入，编译直接失败，这正是设计提交产物要服务的场景。
- CI 只检查 index.html 引用的文件存在，不检查 dist 是否与 `web/src` 一致。改了前端源码却忘了 `make web`，CI 不会发现。
  - 建议构建时写入源码哈希戳，CI 校验；或在独立 job 里重建并比较。

### S-7 删除 node DOM 测试后的替代不充分

- `TestTraceWebRenders` 是契约测试：Go 用真实运行构造 view，再由 JS 渲染并检查。CI 自带 node，这个测试一直在跑。
- 改用只读静态 fixture 的 vitest，会失去 Go DTO 与 TS 类型之间的契约检查。
- 建议：
  - Go 测试从真实 handler 生成 golden JSON fixture，供 vitest 使用，并校验 fixture 是最新的；
  - 列出要迁移的用例：task/watch/hook/agent 命名、notice/steer 标注、增量合并、无 `[object` 输出。

### S-8 来源标记与项目分组口径

- 来源标记：
  - origin 只有 chat/run/acp/agent/sdk，旧会话为空（session_origin.go:12-17）；
  - 设计写的 “gofer / web” 不存在：gofer 派发的会话记成 acp 或 run，web 来源要到 P3 才有；
  - `origin=` 筛选值要按现有常量写，空值归为“未知”或 chat。
- cwd 聚合要用 `personal.NormalizeDir`/`SameDir`，否则 Windows 上大小写不同的路径会分成两组。
- 搜索：界面写可按短名匹配，API 表里 `q` 只写了标题与 id 前缀。短名在 session meta 里（shortname.go:35），应把短名补进 `q` 的匹配范围。

### S-9 token 只在 sessionStorage，新标签打开会 401（user_visible_effect: true）

- 检查器的“在新标签打开纯文本”是普通导航，带不了 Bearer 头。中键在新标签打开子会话也可能拿不到 token。
- 改法：纯文本用 blob URL 在页面内生成；或者明确新标签需要重新打开 `suga web` 打印的地址。

### S-10 时间线摘要与费用的数据来源写错

- `TraceAnalysis` 没有设计要的大部分摘要字段：回合数、审批等待总时长、错误数都没有，`Slowest` 是最慢的模型调用，不是工具（analyze.go:20-160）。
  - 这些需要在 `internal/web/timeline.go` 里另行计算，设计里要写明。
- 费用不应按“价格配置”重算：
  - model 事件在记录时已写 `attrs.cost_usd`，provider 报价优先（observe.go:228-233）；
  - `inspect stats` 读的也是它（store/report.go:170、393）；
  - 用量视图应读这个字段，与 stats 口径一致，也不必在 web 里装配价格配置。

## ADVISORY

- S-11 CSP：
  - Vite 默认 `assetsInlineLimit=4096`，小字体子集可能被内联成 data: URI，而 `default-src 'self'` 会拦截，建议设 `assetsInlineLimit: 0` 或加 `font-src 'self' data:`；
  - 建议加 `frame-ancestors 'none'`；
  - 若引入 vue-i18n，用 runtime-only 构建，避免 eval。
- S-12 “只读”要限定在 store：ScanDir 会清理死进程的 record 与 socket（process.go:733-741）。这和 `suga ps` 一样，可以接受，但要写明。
- S-13 启动参数：
  - `suga web [session]` 是否接受短名或前缀，要写明；
  - 带 session 时 token 的位置要写明，例如 `#/s/<id>/timeline?t=`；
  - 端口每次随机，localStorage 里的主题等偏好会按 origin 丢失，可以接受，但要写明。
- S-14 P2/P3 一致性：
  - P3 的 `web` 来源要在 P1 的来源筛选里预留；
  - 除 S-2 的游标与 S-4 的 mode 外，未发现 P2/P3 界面与 P1 接口的矛盾。

## 结论

BLOCKED。两条 CORE_BLOCKING：S-1 旧页面信息覆盖不全，S-2 按回合分页的游标缺失。修订后做第 2 轮闭合确认。

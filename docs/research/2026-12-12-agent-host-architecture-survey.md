# Agent 宿主/前端分层与事件协议调研（服务于宿主核心抽取）

- 日期：2026-12-12
- 服务对象：`docs/design/2026-12-12-session-host-core-design.md`（宿主核心 `internal/host`；chat、ACP、run、web 都是前端；前端接口 `Event / Notice / Ask / State` + `Submit / Cancel / Commands`）
- 范围：七个 agent 的宿主/前端分层，AG-UI 事件模型，suga 现有事件与它们的对照，对前端接口的建议。不设计新协议。
- 标注：**[核实]** = 读过官方文档、源码或仓库文档；**[推测]** = 由间接材料推断，或文档没写到、按上下文判断。网络信息截至 2026-12，出处见文末 Sources。

---

## 1. 结论先行

1. 主流做法是**单进程宿主承载多会话，界面是协议客户端**：OpenCode（HTTP+SSE）、Codex（JSON-RPC app-server）、jcode（Unix socket 守护进程）、Goose（goosed REST+SSE，正迁往 ACP）、DeepSeek Harness（dsh-superagent 所在宿主，插件化多会话）。Claude Code 和 pi/omp 则是**一个子进程一个会话**，靠 stdio 上的 JSONL 驱动。suga 的设计（核心在进程内，前端是同进程的接口实现）比它们轻，方向上与“核心 + 多前端”一致。
2. 各家**流事件都有显式边界和 id**：消息 start/delta/end（带 messageId）、工具 start/args/end/result（带 toolCallId）、回合 started/completed（带 turnId）。suga 的 `personal.Event` 有回合边界（`run_started`/`run_finished`）和工具 CallID，但**文本消息没有 id 和 start 事件**（只有一个不带 id 的 `message_stop`），**推理没有边界**，**工具参数不流式**，**工具执行没有中间输出**。
3. 审批都是“**核心发请求 → 前端回答**”，并带**请求 id**。Codex 另有 `serverRequest/resolved`，在别处回答或回合结束时撤销挂起的提示；重连后会重放挂起的审批；没有能回答的客户端就拒绝。AG-UI 则把审批建模成“run 以 interrupt 结束，再用 resume 开新 run”。suga 的 `Ask` 是同步调用，单前端够用，但 `Question` 缺 id，“挂起/已解决”也不可见。
4. 断线重连普遍靠**消息快照或从序号续读**：AG-UI `MessagesSnapshot`、Codex `thread/resume` 重放未完成 item、OpenCode 带序号的 session log、pi `get_messages`。suga 只在 ACP `session/load` 时从历史拼回放，宿主事件流没有序号。
5. suga 事件流里**最影响 web/ACP 前端的缺口**：消息 id/边界、推理事件没转给 ACP、ACP 工具结果只发状态不发内容、回合以错误结束时没有终止事件、缺会话头/模式/用量的状态快照、Ask 缺 id 和挂起状态、输入回显（多来源合流后，前端看不到实际进入回合的是什么）、后台任务的开始和结束、压缩。具体见 §4.2。

---

## 2. 各 agent 的宿主/前端分层与协议

### 2.0 总表

| 项目 | 宿主核心所在进程 | 每进程会话数 | 前端↔核心协议/传输 | 审批/提问回路 | 流粒度 | 取消/插话/排队 | 后台/主动通知 | 多前端同连一会话 |
|---|---|---|---|---|---|---|---|---|
| OpenCode | `opencode` 服务进程，TUI 是它的 HTTP 客户端 | 多 | HTTP(OpenAPI 3.1) + SSE 事件总线 | 权限事件推给客户端，客户端用 HTTP 回答 | 消息 part 级增量（`message.part.updated` 带 delta） | abort/interrupt 接口；prompt 异步入队 | SSE 推 session.idle/status/error、pty.*、todo 等 | SSE 广播，所有客户端都能看 |
| Codex | `codex app-server` | 多 thread | JSON-RPC 2.0；stdio JSONL（默认）/ WebSocket / Unix socket | server→client 请求（命令/文件改动/权限/requestUserInput/MCP elicitation） | item started/delta/completed；文本、推理摘要、命令输出各有 delta | `turn/interrupt`、`turn/steer`（追加到进行中的回合） | process/outputDelta、thread/status/changed、tokenUsage 等 | 多连接订阅同一 thread；重连后重放挂起审批 |
| Claude Code / Agent SDK | CLI 子进程（SDK 拉起） | 1 | stdio stream-json（`--input-format/--output-format stream-json`）+ 控制请求 | `canUseTool` 回调 / `--permission-prompt-tool`（MCP 工具） | 整块 `assistant` 消息；开 partial 后转发原始 API 流事件 | `interrupt()`；回合中发的消息在工具后读入，可设 priority | system/status、hook 事件（可选） | SDK 内单宿主；Remote Control 是另一条通道 |
| Goose | goosed（桌面应用拉起的子进程）；CLI 在进程内 | 多 [推测] | 自定义 REST+SSE → 迁往 ACP（stdio，以及 HTTP/WS 提案） | ACP `session/request_permission` | ACP SessionUpdate | ACP `session/cancel` | ACP 通知 + goose 自定义方法 | 迁移中，未核实 |
| omp / pi | `omp`/`pi` 进程（TUI 或 `--mode rpc`） | 1 个活动会话（可 switch/new/fork） | stdio 严格 JSONL：命令 → response + 事件帧；另有 ACP 模式 | pi 没有内置工具审批；扩展通过 `extension_ui_request`（select/confirm/input/editor）问宿主 | message_update（text/thinking/toolcall 的 start/delta/end）+ tool_execution start/update/end | `abort`；`steer`/`follow_up` 两个队列，带 `queue_update` | notify/setStatus/setWidget（扩展 UI）；`wait` 等后台结果 [omp] | 单客户端 [推测] |
| jcode | `jcode serve` 守护进程（setsid 脱离），TUI 是客户端 | 多 | Unix socket，`Request`/`ServerEvent` 枚举（编码未核实） | 安全系统：`request_permission` 进持久审核队列，经 TUI/邮件/桌面/webhook 通知后审批 | `TextDelta`、`Done` 等；工具事件未核实 | `Cancel`；`SoftInterrupt{urgent}` + `SoftInterruptInjected{point}` | 服务端主动通知（文件冲突、swarm 消息） | v1 每个会话只允许一个交互 surface；旁观镜像仍是开放问题 |
| dsh-superagent（DeepSeek Harness 插件） | DeepSeek Harness 进程，插件运行在其中 | 多（主会话 + 每个 Ticket 一个 Executor 会话） | 进程内事件订阅（`agent/status`、`session/event`、`turn/start|end`、`step/start`、`tool/result`、`agent/inbox/claimed`）+ 面板 HTTP | Executor 不能问人；以 Report/Attention 交接，面板或聊天渠道作答后再投递 | 会话事件级（turn/step/tool/assistant message） | 投递模式 `queue`/`steer`/`inject`（inject 不唤醒），按 requestId 幂等 | 后台 job/子 agent 完成时唤醒会话；通知注入主会话 | Harness Web UI 和插件面板同时观察 |

### 2.1 OpenCode（`opencode serve`）

- **[核实]** 运行 `opencode` 会同时起 TUI 和服务器，TUI 是 HTTP 客户端；`opencode serve` 起无界面服务器；服务器暴露 OpenAPI 3.1 规范，SDK 由规范生成；`/tui` 系列接口可反向驱动 TUI（预填、提交提示）。
- **[核实]** V1 接口：`POST /session/{id}/prompt_async` 返回 204，结果从 SSE 事件流观察；`GET /event`（实例级）和 `GET /global/event`（全局）是 SSE。
- **[核实]** 当前文档是“V2 实验性 HttpApi”：`POST /api/session/{id}/prompt` 入队即返回；`POST /api/session/{id}/interrupt` 停止运行（`resume=true` 继续待处理的 steering 输入）；`GET /api/experimental/session/{id}/log` 是**持久事件日志**，可从某个序号之后读，`follow=true` 时持续推送；`GET /api/session/active` 列出本进程内正在运行的会话；表单回复走 `POST /api/session/{id}/form/{formID}/reply`；`parentID` 创建子会话，`fork` 复制历史。
- **[核实，第三方 SDK 枚举]** 事件约 40 种：server.connected/heartbeat；session.created/updated/deleted/diff/error/compacted/status/idle；message.updated/removed、message.part.updated/removed；permission.asked/replied/updated；pty.created/updated/exited/deleted；file.edited、todo.updated、command.executed、mcp.tools.changed；tui.prompt.append/command.execute/toast.show/session.select 等。
- **要点**：事件总线是进程级的，多个客户端共享；**消息由 part 组成，part 有 id 并整块更新（带可选 delta）**，所以客户端重连后读 message 列表即可补齐；会话状态（idle/busy/retry）单独成事件。
- **[推测]** 第三方 SDK 反映“真正的完成信号是 step-finish part（reason=stop），session.idle 只是兜底”：完成判定依赖 part 级边界。

### 2.2 Codex（`codex app-server`）

- **[核实]** 传输：stdio JSONL（默认），WebSocket（实验性），Unix socket（走 HTTP Upgrade 的 WebSocket）。JSON-RPC 2.0 信封；先 `initialize` 声明能力（如 `experimentalApi`、`requiredHumanApproval`、`optOutNotificationMethods`）。
- **[核实]** 原语：Thread（会话）⊃ Turn（一次用户请求及其后的工作）⊃ Item（输入或输出单元）。Item 类型：`userMessage`、`agentMessage`、`plan`、`reasoning`、`commandExecution`、`fileChange`、`mcpToolCall`、`dynamicToolCall`、`collabToolCall`、`webSearch`、`imageView`、`enteredReviewMode`/`exitedReviewMode`、`contextCompaction`、`functionCallOutput`；每个 item 有 `id`、`startedAtMs`、`completedAtMs`。
- **[核实]** 通知：`turn/started`、`turn/completed`（status 含 interrupted）、`item/started`、`item/completed`；增量 `item/agentMessage/delta`、`item/plan/delta`、`item/reasoning/summaryTextDelta`、`item/reasoning/summaryPartAdded`、`item/reasoning/textDelta`、`item/commandExecution/outputDelta`；回合级 `turn/plan/updated`、`turn/diff/updated`（整回合汇总 diff）；`thread/tokenUsage/updated`；`error`（`willRetry=true` 表示回合仍在进行）；thread 级 `thread/started`、`thread/status/changed`、`thread/closed`、`thread/name/updated`、`thread/settings/updated` 等；进程级 `process/outputDelta`、`process/exited`。
- **[核实]** 审批：server→client 请求 `item/commandExecution/requestApproval`、`item/fileChange/requestApproval`（决定为 `accept`/`acceptForSession`/`decline`/`cancel`）、`item/permissions/requestApproval`、`item/tool/requestUserInput`（实验性，1–3 个短问题）、`mcpServer/elicitation/request`。挂起的请求被回答或清除（回合开始、结束、中断）时发 `serverRequest/resolved`。
- **[核实]** 控制：`turn/start`、`turn/steer`（把输入追加到进行中的回合，返回被接受的 turnId）、`turn/interrupt`。
- **[核实]** 多客户端：`thread/start`/`thread/resume` 让当前连接订阅该 thread；`thread/unsubscribe` 退订，最后一个订阅者离开后，宽限期满卸载 thread 并发 `thread/closed`；`thread/loaded/list` 列出内存中的 thread。请求和事件跨连接串行；取消只作用于发起它的连接；`thread/resume` 重放未完成 item；**声明了人工审批能力的客户端重连时，挂起的审批会重放；没有这样的客户端在线，命令直接被拒绝**。

### 2.3 Claude Code / Claude Agent SDK

- **[核实]** CLI print 模式：`--input-format stream-json` + `--output-format stream-json` 双向 JSONL；`--include-partial-messages` 转发原始流事件；`--replay-user-messages` 把 stdin 收到的用户消息回显到 stdout 作为确认；`--include-hook-events` 输出 hook 生命周期；`--permission-prompt-tool mcp__<server>__<tool>` 指定一个 MCP 工具处理权限提示；`--permission-prompts host|none`。
- **[核实]** SDK 消息类型：`system`（init、status、compact_boundary）、`assistant`（每个内容块完成后一条，同一消息共享 message id）、`user`、`result`（每次响应结束一条，subtype 如 `success`/`error_during_execution`）、`stream_event`（原始 `message_start`/`content_block_start|delta|stop`/`message_delta`/`message_stop`，工具参数以 `input_json_delta` 流式给出）。子 agent 的 token 级增量不转发，完整消息带 `parent_tool_use_id`。流被截断时仍保证 `message_stop`，未关闭的工具块要按“参数不完整”处理。
- **[核实]** 权限评估顺序：hooks → deny 规则 → ask 规则 → 权限模式 → allow 规则 → `canUseTool` 回调（返回 allow，可改写输入；或 deny 带消息）。`AskUserQuestion` 也走回调。`setPermissionMode()` 可在会话中途切换模式。
- **[核实]** 流式输入：async generator / `ClaudeSDKClient.query()` 持续发消息；回合中发的消息在当前工具调用完成后读入，并与之前的消息在同一个响应里回答；`SDKUserMessage.priority` 控制何时读入；`interrupt()` 让当前响应以 `error_during_execution` 结束，未读的消息在中断后继续送达；`result.user_message_uuids` 把结果对应回输入。
- **[推测，第三方 SDK 与 issue]** SDK 是 CLI 子进程的包装：权限回调以 `control_request`（subtype `can_use_tool`）形式从 CLI 发出，宿主用 `control_response` 回答，`interrupt`、`set_permission_mode` 等也走控制请求。官方文档没有公开线上格式。
- **要点**：一个进程一个会话，前端就是宿主应用；多前端通过 Remote Control 另行实现，不在 SDK 协议里。

### 2.4 Goose

- **[核实]** 旧架构：Rust CLI 在进程内运行 agent；Electron 桌面应用通过 `goosed`（自定义 REST + SSE 服务器）连接；每个功能要在两处分别接线。**[核实，第三方架构解读]** 桌面应用把 goosed 作为子进程启动，goosed 有上百个端点。
- **[核实]** 2026-04 官方博客：选 ACP 作为 goose 的默认接口，目标是一个协议、一个 goose 服务器服务所有客户端。四阶段：1 稳定 ACP 服务器（已完成）；2 TypeScript TUI beta（进行中）；3 桌面端由 Electron 改为 Tauri + ACP（进行中）；4 移除 goosed 和旧 Rust CLI（计划中）。博客提到一份为 ACP 新增 HTTP/WS 传输的 RFD；社区讨论提出用 ACP 自定义方法补齐 goosed 的其余 API。
- **[推测]** 迁移完成后，审批、流事件、取消都按 ACP 语义（`session/request_permission`、SessionUpdate、`session/cancel`）；多会话、多客户端的细节没在公开材料中核实到。
- **要点**：这是“把自定义宿主协议收敛到 ACP”的实例，代价是靠扩展方法补齐 ACP 没有的管理面能力（会话列表、配置、扩展管理）。

### 2.5 omp（oh-my-pi）与 pi

- **[核实]** omp 即 oh-my-pi（作者 Can Bölük），fork 自 Mario Zechner 的 pi（pi-mono 的 coding-agent），MIT 许可。入口：交互 TUI（默认）、`omp -p`（一次性）、Node SDK（`createAgentSession`，会话发出类型化事件）、`omp --mode rpc`、`omp acp`（ACP，供 Zed 等编辑器使用）。`--mode rpc-ui` 把工具卡片、选择器、对话框以 `extension_ui_request` 帧发给宿主；`--no-ui` 不把扩展对话框发到线上。ACP 模式下写操作经 `session/request_permission` 审批；`ask` 工具的表单以 elicitation 形式发给编辑器。omp 的 `task` 工具并行派子 agent；`wait` 阻塞到下一个后台结果、peer 消息或 steering 中断；Agent Hub 可查看子 agent 实时记录并 steer。
- **[核实]** pi RPC：严格 JSONL（只按 LF 切分，不能按 U+2028/2029 切），响应按 `id` 关联，可乱序；stdout 只走协议，诊断走 stderr。命令包括 `prompt`、`steer`、`follow_up`、`abort`、`clear_queue`、`get_state`、`get_messages`、`get_entries`、`new_session`/`switch_session`/`fork`、`set_model`、`compact`、`bash`/`abort_bash`、`get_commands` 等。
- **[核实]** 事件（JSON 事件流）：`agent_start`/`agent_end{willRetry}`/`agent_settled`；`turn_start`/`turn_end{message, toolResults}`（pi 的 turn = 一次模型调用加它的工具）；`message_start`/`message_update{assistantMessageEvent}`/`message_end`，其中 `assistantMessageEvent` 有 `text_start|delta|end`、`thinking_start|delta|end`、`toolcall_start{id,toolName}|delta|end`；`tool_execution_start|update{partialResult}|end{result,isError,durationMs}`；`queue_update{steering, followUp}`（整份队列快照）；`compaction_start|end`；`auto_retry_start|end`；`session_info_changed`、`thinking_level_changed`、`extension_error`。
- **[核实]** 排队语义：流式进行中 `prompt` 必须带 `streamingBehavior: "steer"|"followUp"`；steer 在当前助手轮的工具完成后、下一次模型调用前送达；follow_up 等到没有工具调用和 steering 时才送达；两种队列都可设 `all`/`one-at-a-time`。Esc 风格的中断 = 先 `clear_queue` 取回排队文本，再 `abort`。
- **[核实]** 扩展 UI：`select`/`confirm`/`input`/`editor` 阻塞等待回答（可带 timeout，超时自动取默认值）；`notify`/`setStatus`/`setWidget`/`setTitle`/`set_editor_text` 发出即忘。pi 本身没有内置工具审批，“危险命令确认”由扩展用 `select` 实现 **[推测：文档只给了扩展示例]**。
- **要点**：pi 把“**模型生成阶段的工具调用**”（toolcall_* 在 message 里）和“**工具执行阶段**”（tool_execution_*）分成两组事件；用 `queue_update` 推送整份排队快照；提问统一走一种可超时的 UI 请求。

### 2.6 jcode

- **确认依据**：GitHub 上叫 jcode 的 coding agent 至少有两个，`1jehuang/jcode`（Rust，“为多 agent 开发工作流打造的高性能 coding agent harness”，README 自报的基准与 Claude Code、Codex CLI 对比）和 `cnjack/jcode`（Go，终端 agent，有审批模式、计划模式和 SSH 远程）。另有 `h5kk/jcode` 是前者 README 的副本。前者知名度高，并以多会话、服务端架构为卖点，**本文按 `1jehuang/jcode` 写；如所指是 cnjack/jcode，本节不适用**。
- **[核实，仓库 docs]** `jcode serve` 是单一服务器进程（setsid 脱离启动它的客户端），管理所有会话和状态；TUI 客户端经 Unix socket 连接（另有 debug socket 和守护进程锁文件）；一个服务器承载多个会话（动物名，active/idle）；客户端断开后按 1s、2s、4s……最长 30s 指数退避重连，回到同一会话；服务器可以 exec 成新二进制、沿用同一 socket 热重载（`Request::Reload` / `Reloading` 事件）。
- **[核实]** 多会话客户端设计文档：服务端持有会话，客户端通过 “surface”（会话的交互或被动视图）挂接；`SessionController` 负责订阅/恢复、提交、取消、重连；事件以 `session_id` 打标（如 `ServerEvent::TextDelta{session_id,text}`、`ServerEvent::Done`、`Request::SendMessage`、`Request::Cancel`）。**v1 每个会话只允许一个交互 surface**，被动镜像是开放问题。
- **[核实]** Soft interrupt：回合中用户消息不取消生成，排队后在安全点注入。注入点 B（模型只出文本、没有工具调用时）、C（工具之间，仅 urgent：剩余工具用桩错误结果补齐配对）、D（全部工具完成后、下一次 API 调用前，默认）；不在流式进行中注入，也不插在 tool_use 与 tool_result 之间。协议为请求 `SoftInterrupt{id, content, urgent}`、事件 `SoftInterruptInjected{content, point}`。多条排队消息以空行合并为一条用户消息。
- **[核实]** 审批：安全系统把需要许可的动作（`request_permission{action, description, rationale, urgency, wait}`）放进**持久审核队列**，经 TUI 徽标、桌面、邮件、短信、webhook 通知；用户在 TUI 审核面板、`jcode safety` CLI 或邮件链接里批准，结果为 approved/denied/queued/timeout。
- **[推测]** 线上编码（JSON 还是二进制）、工具事件的完整枚举、历史补齐机制都没核实到（`src/protocol.rs` 路径已变）。

### 2.7 dsh-superagent（DeepSeek 研究原型）

- **[核实，项目文档与源码]** dsh-superagent 是 DeepSeek 公开的研究原型（非正式产品），以 bundle 形式运行在 DeepSeek Harness 中，监听 GitHub（可选飞书），为一个仓库主动接活。宿主是 Harness 进程；插件经 Cordis 风格的上下文注册工具、提示词、HTTP 路由（面板），并订阅会话事件。
- **[核实]** 一个进程多个会话：一个主会话（router 预设，负责分诊）加每个 Ticket 一个 Executor 会话（`worker-<ticket id>`，自己的目录）；Worker 子 agent 用标准预设。
- **[核实]** 插件订阅的宿主事件：`agent/status`、`agent/inbox/claimed`（会话把投递的消息纳入了一个 step）、`session/event`（内含 `user/message`、`turn/start`、`turn/end`、`step/start`、`tool/result`、`assistant/message`、`llm/retry`）、`agent/error`、`agent/created`/`agent/disposed`。
- **[核实]** 投递：`prompt(sessionId, requestId, text, mode)`，`mode` 为 `queue`（下一回合）、`steer`（当前回合下一 step）或 `{inject: label}`（注入但不唤醒）；按 requestId 幂等，可查询“会话是否已持有该消息”。“已读”定义为：会话把消息纳入 step，并且之后有 Report 或回合结束；step 认领后被取消、在写入历史前出错的不算。
- **[核实]** 审批与人：Executor 以 `danger-full-access` 运行，没有向人提问的工具；需要人时提交 Report（`ready`/`blocked`/`failed`/question），Ticket 进入 `person/*` 阶段，面板和聊天渠道显示“等待回答/等待审查”。人的回复作为 Input 投递，并能释放 blocked/failed 的 Ticket。
- **[核实]** 后台：前台 shell 命令 5 秒后转为后台 job；回合结束时还有 job 或子 agent 在跑，就保留 worker 槽，**job/子 agent 完成时带结果唤醒会话**；每回合后最多等 30 分钟，超时杀 job 并报告。
- **[核实]** 通知：领域事件和 worker 报告转成主会话消息；需要处理的（候选、follow_up、worker_report、worker_attention）以 steer 送入；其余（ticket_ended、设置保存等）inject 进去但不唤醒；同名通知覆盖仍在等待的旧通知。
- **要点**：宿主事件以 turn/step 为粒度，插件据此判定“已读”和“回合结束”；投递有三种模式和幂等键；“人”通过面板和外部渠道异步介入，而不是同步提问。

### 2.8 横向观察（与 suga 设计相关）

1. **同步 Ask 与异步审批**：Codex、ACP、pi 的 UI 请求、Claude 的 `canUseTool` 都是“回合内挂起，等前端回答”，与 suga 的 `Ask` 同构。AG-UI 的 interrupt/resume、dsh 的 Report/Attention、jcode 的持久审核队列是“回合结束，异步再续”。suga 本期保持同步 Ask 即可，异步形态属于 web 与无人值守场景。
2. **插话三档**：立即注入（jcode urgent / Codex `turn/steer`）、工具后注入（pi steer、Claude 回合中消息、jcode 默认 D 点、dsh steer）、回合后排队（pi follow_up、dsh queue）。suga 的 steer + follow_up + 投递合流已覆盖这三档；缺的是像 `queue_update`、`SoftInterruptInjected`、`agent/inbox/claimed` 这样把队列状态和注入时刻告诉前端的事件。suga 已有 `steer_delivered`/`steer_returned`，但没有队列快照。
3. **多前端**：Codex（订阅制，取消按连接隔离，审批重放）和 OpenCode（广播总线）支持多客户端；jcode v1 明确只允许一个交互 surface。suga 设计里一个 Session 绑一个 Frontend，与 jcode v1 一致，可以先这样。

---

## 3. AG-UI 协议（ag-ui-protocol）

### 3.1 事件全集（以 docs.ag-ui.com 当前版本为准）[核实]

所有事件都有基础字段 `type`、`timestamp`、`rawEvent`、`metadata`；多数事件可带 `subagentRunId`。

| 类别 | 事件 | 关键字段 |
|---|---|---|
| 生命周期 | `RunStarted` | `threadId`、`runId`、`parentRunId?`、`input?` |
| | `RunFinished` | `outcome?`（`success` 或 `interrupt`）、`result?` |
| | `RunError` | `message`、`code?`（唯一的错误事件） |
| | `StepStarted` / `StepFinished` | `stepName` |
| 文本消息 | `TextMessageStart` / `TextMessageContent` / `TextMessageEnd` | `messageId`、`role`、`delta` |
| | `TextMessageChunk` | 便捷形式，自动展开为 Start/Content/End |
| 推理 | `ReasoningStart` / `ReasoningEnd` | `messageId` |
| | `ReasoningMessageStart` / `ReasoningMessageContent` / `ReasoningMessageEnd` / `ReasoningMessageChunk` | `messageId`、`role:"reasoning"`、`delta` |
| | `ReasoningEncryptedValue` | `subtype`（message/tool-call）、`entityId`、`encryptedValue` |
| | 已废弃 `THINKING_START/END`、`THINKING_TEXT_MESSAGE_START/CONTENT/END` | 1.0.0 移除，改用 Reasoning* |
| 工具调用 | `ToolCallStart` | `toolCallId`、`toolCallName`、`parentMessageId?` |
| | `ToolCallArgs` | `toolCallId`、`delta`（参数 JSON 片段） |
| | `ToolCallEnd` | `toolCallId` |
| | `ToolCallResult` | `messageId`、`toolCallId`、`content`、`role?` |
| | `ToolCallChunk` | 便捷形式 |
| 状态 | `StateSnapshot` | `snapshot`（整份共享状态） |
| | `StateDelta` | `delta`（RFC 6902 JSON Patch） |
| | `MessagesSnapshot` | `messages`（整份消息列表，用于初始化和重连补齐） |
| 活动 | `ActivitySnapshot` / `ActivityDelta` | `messageId`、`activityType`、`content` / `patch` |
| 子 agent | `SubagentStarted` | `subagentRunId`、`name`、`description?`、`parentSubagentRunId?`、`parentToolCallId?`、`parentMessageId?` |
| | `SubagentFinished` / `SubagentError` | `result?`、`outcome?`（可为 `suspended`）/ `message`、`code?` |
| 特殊 | `Raw` | `event`、`source?`（透传底层事件） |
| | `Custom` | `name`、`value`（应用自定义） |
| 草案 | `MetaEvent`；RunStarted/RunFinished 的扩展字段 | `metaType`、`payload` |

### 3.2 run 输入模型 [核实]

`RunAgentInput`：`threadId`（必填）、`runId`（必填）、`parentRunId?`、`state?`（共享状态）、`messages`（完整消息历史，角色有 developer/system/assistant/user/tool/activity/reasoning）、`tools`（**仅前端提供的工具**）、`context`（附加上下文项）、`forwardedProps`（透传）、`resume?`（`ResumeEntry[]`：`interruptId`、`status: resolved|cancelled`、`payload`、`metadata`）。

模型是**无状态请求式**：每次 run 由前端带上 messages/state 发起，agent 以事件流回应。这与 suga“宿主持有会话、前端只提交输入”的有状态模型不同，所以 RunAgentInput 不适合直接作为 suga 的前端接口，只能作 web 适配层的参考。

### 3.3 前端工具 [核实]

工具由前端定义，放在 `RunAgentInput.tools` 中传给 agent（后端工具留在后端框架里）。agent 用 `ToolCallStart → ToolCallArgs → ToolCallEnd` 发起调用；前端累积参数后自己执行，把结果作为 `role:"tool"`、带 `toolCallId` 的消息并入历史（失败时设 `error`）。典型用途是人机交互：agent 调用 `confirmAction`，前端弹窗，用户的选择作为工具结果返回。文档没明确说结果是否必须在新 run 中提交 **[推测：按 run 模型，结果随下一次 RunAgentInput.messages 送回]**。

### 3.4 中断 / 人机交互 [核实]

- `RunFinished.outcome = {type:"interrupt", interrupts:[...]}` 表示 run 暂停等人。`Interrupt` 有 `id`、`reason`（核心值 `tool_call`/`input_required`/`confirmation`，扩展值用 `<framework>:<name>` 命名空间）、`message`、`toolCallId?`、`responseSchema?`、`expiresAt?`、`metadata?`、`subagentRunId?`。
- 恢复：在同一 `threadId` 上发新 run，`resume` 数组必须一次覆盖所有未决 interrupt；未决时普通输入要以 `RunError` 拒绝；重复 resume 必须幂等；过期不可提交。发 interrupt 前 agent 必须先发 `StateSnapshot` 和 `MessagesSnapshot`。
- 子 agent 可以 `SubagentFinished.outcome = {type:"suspended", interruptIds}` 挂起。
- 文档没标稳定级别，RunFinished 扩展标为草案；LangGraph 需显式开启 **[核实]**。

---

## 4. suga 现有事件与对照

### 4.1 suga 现状（读源码）[核实]

**provider 流事件** `pkg/agentcore/api/provider.go` `StreamEventKind`：`text_delta`、`reasoning_delta`（仅作进度提示，不当正文，不持久化）、`message_stop`（每次模型调用结束，三个 provider 都会发，不带 id）、`retry`（Metadata：attempt、wait_ms、restart）。

**宿主事件** `personal.Event`（`internal/personal/runner.go`），Kind 全集（非测试代码中实际发出的）：

| Kind | 出处 | 备注 |
|---|---|---|
| `run_started` | runner.go | 带 SessionID/TurnID/RunID |
| `text_delta` / `reasoning_delta` / `message_stop` / `retry` | runner.go 流回调透传 provider | 无 messageId |
| `tool_call` | runner_events.go | ToolName、CallID、Text（截断参数 JSON）、ToolArgs（不序列化）、Change（diff 预览，仅 chat） |
| `tool_result` | runner_events.go | CallID、IsError、AgentSummary（agent 工具） |
| `plan` | runner.go | 整份替换 |
| `usage` | usage.go | 每次计费模型调用后 |
| `budget` | runner.go | 阈值与告警 |
| `loop_guard` | loop_guard.go | 重复工具调用提醒 |
| `steer_delivered` / `steer_returned` | steer.go | SteerID、SteerSource |
| `agent_progress` / `agent_change` | subagent.go | 子 agent 的工具调用与文件改动，CallID 是父调用 |
| `run_finished` | runner_finish.go | Status、State、Text=最终输出、Usage |

没有 `error`、`compaction`、`hook`、`task`、`session`、`user_input` 等实时 Kind。错误只体现为 `Runner.Run` 的返回值和 `run_finished.Status`。

**ACP 实际发出的 SessionUpdate**（`internal/acpserver`）：`agent_message_chunk`（来自 text_delta；没有 text_delta 时回合末补发整段输出）；`agent_thought_chunk`（**只用于重试提示、看不了图的提示、回放说明，`reasoning_delta` 没有转发**）；`tool_call`（**由权限 hook 的 BeforeTool 发出**，状态 pending，带 kind、locations、diff、rawInput）；`tool_call_update`（**只更新状态** in_progress/completed/failed，**不带 content/rawOutput**）；`plan`；`usage_update`；`session/load` 回放时发 `user_message_chunk`/`agent_message_chunk`/`tool_call`。配置选项只在 new/load/resume/set 的**响应**里返回；没发现 `config_option_update`、`current_mode_update`、`session_info_update`、`available_commands_update`、`notice`、`compaction_update`、`subagent_update` 通知。`StopReason` 映射：end_turn / cancelled / refusal / max_turn_requests。

**ACP SDK（coder/acp-go-sdk v0.20.0）可用的 SessionUpdate 全集**：user_message_chunk、agent_message_chunk（带可选 `messageId`）、agent_thought_chunk、tool_call、tool_call_update、plan、available_commands_update、current_mode_update、config_option_update、session_info_update、usage_update、notice（需客户端声明 `session.notices`）、compaction_update / compaction_summary_chunk（需 `session.compaction`）；UNSTABLE：plan_update、plan_removed、prompt_suggestions_update、subagent_update、session_message、session_message_chunk。

**trace 事件 kind**（`internal/personal/store/types.go`，只写库，不进实时流）：model、tool、denial、turn、compaction、tool_search、turn_context、config、schedule、fold、context、context_cleared、hook、task、session（recovered、session_cwd_changed）、steer（delivered/returned/withdrawn）、add_dir、local_command、budget、undo、verify、nudge、output_schema、loop_guard、tool_interrupted；另有 `session_recovered`。

### 4.2 对照与遗漏

“对象”列：W = web 前端，A = ACP 前端。“归类”指建议放进 `Frontend.Event`（模型/工具流）、`Notice`（宿主通知）或 `State`（可整份替换的状态）。

| # | 能力 | AG-UI | Codex | ACP | suga 现状 | 是否需要 | 建议归类 | 期别 |
|---|---|---|---|---|---|---|---|---|
| 1 | 文本消息边界与 id | TextMessageStart/End + messageId | item/started/completed(agentMessage, id) | chunk 可带 messageId | text_delta 无 id；message_stop 无 id | W 需要（分气泡、重连去重）；A 可选 | Event：给 text/reasoning/message_stop 加 MessageID（按回合 + 模型调用序号生成） | 本期在接口留字段，填充可同期做 |
| 2 | 推理流与边界 | Reasoning* | item/reasoning/*Delta | agent_thought_chunk | 有 reasoning_delta，ACP 没转发 | A 需要（Zed 等显示思考）；W 需要 | Event（已有）；ACP 前端映射成 agent_thought_chunk | 本期（S6） |
| 3 | 工具调用开始与参数流式 | ToolCallStart/Args/End | — （item 整体开始） | tool_call 后接 update | tool_call 在执行时发，参数完整，不流式 | W 可选（长 file_write 预览）；A 不需要 | Event：加 `tool_call_args`（delta），需 provider 支持 | 后置 |
| 4 | 生成阶段与执行阶段分离 | ToolCallEnd 与 ToolCallResult 分开 | item started 后到 completed | pending → in_progress → completed | ACP 有 pending/in_progress（来自权限 hook）；Event 没有“等待审批 / 开始执行”的区分 | W 需要（显示“等审批”） | Event：tool_call 加 Phase（pending/running），或由 State 的“等待回答”关联 CallID | 本期（与 #7 一起） |
| 5 | 工具执行中间输出 | — （ActivityDelta 可承载） | commandExecution/outputDelta | tool_call_update.content | 无；shell 输出只在结果里 | W 需要（长命令）；A 可选 | Event：`tool_progress`（CallID + 增量文本） | 后置 |
| 6 | 工具结果内容 | ToolCallResult.content | item/completed | tool_call_update content/rawOutput | Event 有 tool_result.Text；ACP 只发状态 | A 需要（客户端看不到工具输出） | Event（已有）；ACP 的工具上报从权限 hook 移到 Frontend.Event 统一出口 | 本期（S6） |
| 7 | 审批请求的 id、挂起与解决 | Interrupt.id / toolCallId；resume 幂等 | requestApproval + serverRequest/resolved；重连重放 | request_permission | Ask 同步调用；Question 无 ID、无 CallID；“等待回答”只在 State 里（设计中） | W 需要；A 已由 SDK 关联 | Ask：`Question` 加 `ID`、`CallID`；State 的 waiting 带 question ID；“已解决/已撤销”作为 Notice | ID 本期；resolved Notice 随多前端后置 |
| 8 | 回合生命周期 | RunStarted/RunFinished | turn/started/completed | prompt 请求/响应 + StopReason | run_started / run_finished（Status） | 已满足 | Event（已有） | — |
| 9 | 步骤（一次模型调用）生命周期 | StepStarted/StepFinished | — | — | 只有 message_stop、usage 间接表示 | W 可选 | Event：可后置；先用 message_stop + usage 判定 | 后置 |
| 10 | 错误事件 | RunError（唯一错误事件） | error{willRetry} | JSON-RPC 错误 / StopReason | 有 retry；终止错误只在 Run 返回值里，取消或出错时 run_finished 是否发出依赖路径 | W 需要（流里要有终止原因）；A 已由响应承担 | Event：宿主保证每个回合都以一个终止事件结束（run_finished 带 Status + 错误类别/摘要），前端不依赖 Run 返回值 | 本期 |
| 11 | 会话头与配置状态 | StateSnapshot/Delta | thread/status/changed、settings/updated、name/updated | session_info_update、current_mode_update、config_option_update | 只在 chat 渲染；ACP 只在响应里返回 | W 需要；A 需要（模型、模式在别处改了要通知） | State：扩成快照（阶段 + 会话头：id、标题、模型、模式、cwd/dirs、pin）+ 用量合计 + 排队数；整份替换，不做 patch | 本期（最小集），字段可逐步加 |
| 12 | 用量 | — （放 state） | thread/tokenUsage/updated | usage_update | usage / budget 事件 | 已满足 | Event（已有）；累计值同时进 State | — |
| 13 | 消息快照 / 断线补齐 | MessagesSnapshot | thread/resume 重放、thread/read、items/list | session/load 回放 | 只在 ACP load 时由 SegmentHistory 拼回放；事件无序号 | W 需要（刷新、重连） | 不进 Frontend 推送；Session 提供读历史的能力（Commands/查询）。Event 加单调 Seq 后置 | 后置（web 期） |
| 14 | 输入回显 / 进入回合的输入 | messages 由前端持有 | userMessage item | user_message_chunk | 无；chat 本地回显；投递、合流后的实际输入前端看不到 | W 需要；A 需要（投递、插话进了 ACP 会话时） | Event：`turn_input`（文本、来源：keyboard/send/task/followup、是否注入），由 Inbox 合流后、回合开始前发出 | 本期 |
| 15 | 排队状态 | — | turn/steer 返回 turnId | — | steer_delivered/returned 有；排队数、held 不可见 | W 需要 | State：pending steer / follow_up / held 计数；变化即发 | 本期（计数）；内容快照后置 |
| 16 | 中断 / 取消 | RunFinished(interrupt) / 新 run | turn/interrupt → status interrupted | session/cancel → cancelled | Cancel() + run_finished Status | 已满足 | — | — |
| 17 | 后台任务 | — （Activity） | process/outputDelta、exited；backgroundTerminals | — | trace 只记 task 结束；chat 有任务摘要 Notice | W 需要；A 已按“并入下次 Prompt”处理 | Notice：task_started / task_finished（id、命令摘要、退出码）；State：运行中任务数 | finished 本期（设计已有“任务摘要”）；started 与输出后置 |
| 18 | 子 agent | SubagentStarted/Finished/Error（parentToolCallId） | collabToolCall item | subagent_update（UNSTABLE） | agent_progress/agent_change 以父 CallID 关联；结束靠 tool_result.AgentSummary；后台子 agent 靠 TaskID | W 可选 | Event：保持现状（CallID 已是关联键）；以后要显式 start/finish 再加 Kind | 后置 |
| 19 | 压缩 | — | contextCompaction item | compaction_update | trace 有；实时流里没有 | W、A 都需要（自动压缩会造成停顿） | Notice：compaction（开始/结束、前后大小）；手动压缩是 Commands 返回 | 本期（如果自动压缩在回合内触发）；否则后置 |
| 20 | 回合 diff 汇总 | — | turn/diff/updated | — | 单个 tool_call 的 Change（仅 chat） | W 可选 | Event：后置 | 后置 |
| 21 | 计划 | — （state） | turn/plan/updated | plan | plan 事件 | 已满足 | Event（已有） | — |
| 22 | hooks | — | — | — | trace 有；设计已有 Notice（hook 提示） | 已覆盖 | Notice | 本期（设计已含） |
| 23 | 可用命令变化 | — | skills/changed | available_commands_update | 无 | A 可选 | State 或 Commands 查询；后置 | 后置 |
| 24 | 前端工具 | RunAgentInput.tools | dynamicToolCall | — | 无 | 不需要 | — | 不做 |
| 25 | Raw / Custom | Raw、Custom | — | `_meta` | Notice 带类别与参数，可扩展 | 已覆盖 | Notice | — |
| 26 | 会话通知（不进历史） | — | — | notice（能力位） | Notice（设计中） | A 可映射 | ACP 前端：客户端声明 `session.notices` 时映射为 notice，否则映射为 thought | 本期（S6） |

---

## 5. 对宿主核心前端接口的建议

不另起协议，只在设计已定的 `Event / Notice / Ask / State + Submit / Cancel / Commands` 内调整语义和字段。

### 5.1 本期（S5/S6 内完成，改动小、能避免返工）

1. **回合必有终止事件**（#10）：宿主保证每个回合（正常、取消、出错、拒绝上限、yield）都以一个 `run_finished` 结束，带 `Status` 和错误类别/摘要。前端（尤其 web）只看事件流就能收尾，不依赖 `Runner.Run` 的返回值。
2. **`Question` 加 `ID` 与 `CallID`**（#7，与 S3 一起）：State 的“等待回答”带上 question ID。接口文档写明 `Ask` 的语义：ctx 取消（回合取消、被接管）即撤销；前端断开时的策略（拒绝或等待）由宿主类型决定，参考 Codex“无能回答者则拒绝”。
3. **`State` 定义为整份快照**（#11、#15）：阶段（空闲/回合中/等待回答/Stop 等待）+ 会话头最小集（会话 id、标题、模型、模式、cwd 与附加目录）+ 排队计数（steer/follow_up/held）+ 运行中任务数。变化时整份重发，不做 JSON Patch。ACP 前端把它映射为 `session_info_update`/`current_mode_update`/`config_option_update`，web 直接渲染。
4. **新增 `turn_input` 事件**（#14）：Inbox 合流后、回合开始前，宿主发出实际进入回合的输入（文本、来源、是否注入、合并条数）。多来源合流下，这是前端唯一知道“这一回合到底在回答什么”的途径，也对应 ACP 的 `user_message_chunk`、Claude 的 `--replay-user-messages`。
5. **消息 id 字段**（#1）：`personal.Event` 给 `text_delta`/`reasoning_delta`/`message_stop` 带 `MessageID`（由 Runner 按 turnID + 模型调用序号生成），ACP 映射到 chunk 的 `messageId`。字段本期加，chat 可以不用。
6. **工具阶段**（#4）：`tool_call` 区分“已提出/等审批”和“开始执行”，或者由 State 的等待回答携带 CallID 来关联，二选一，避免 web 再造一套。
7. **ACP 前端统一出口**（#2、#6、#26，S6）：ACP 的工具上报从权限 hook 改为消费 `Frontend.Event` 的 `tool_call`/`tool_result`（结果内容进 `tool_call_update.content`）；`reasoning_delta` 映射为 `agent_thought_chunk`；Notice 在客户端声明 `session.notices` 时映射为 `notice`，否则映射为 thought。这样 ACP 与 chat 同源，避免两条上报路径不一致。**这会扩大 S6 范围，需要在设计里明确是否纳入。**
8. **Notice 类别补齐**（#17、#19）：已列的投递到达、插话退回、hook、空闲整理、任务摘要、接管、登记失败之外，补 `task_finished`（已有“任务摘要”，明确字段）和 `compaction`（回合内自动压缩时）。

### 5.2 可后置（web 期或有需求再做）

1. 事件序号 `Seq` 与“从序号续读 / 消息快照”能力（#13），参考 OpenCode 的 session log 和 AG-UI 的 MessagesSnapshot；本期 Frontend 接口不用改，由 Session 增加历史读取命令。
2. 工具参数流式 `tool_call_args`（#3）与执行中输出 `tool_progress`（#5），依赖 provider 层支持。
3. 子 agent 显式生命周期（#18）、步骤事件（#9）、回合 diff 汇总（#20）、可用命令变化（#23）。
4. 多前端同连一个会话：Frontend 扇出、审批“已解决” Notice、取消按前端隔离（参考 Codex 订阅模型）。本期保持一个 Session 一个 Frontend（与 jcode v1 一致）。
5. 异步审批（AG-UI interrupt/resume、jcode 审核队列、dsh Report）：只在无人值守的 web 场景需要，不进本期。

### 5.3 不建议做

- 不把 AG-UI 的 `RunAgentInput`（前端持有 messages/state 的无状态模型）当作 suga 前端接口；web 如需 AG-UI 兼容，在 web 前端里做适配层。
- 不做前端工具（#24），不做 StateDelta/JSON Patch。

---

## Sources

- OpenCode Server 文档（当前/V2 HttpApi）：https://opencode.ai/docs/server/
- OpenCode Server 文档（V1）：https://opencode.ai/v1/docs/server/
- opencode-sdk（Rust）事件枚举：https://docs.rs/opencode-sdk/0.1.7/opencode_sdk/types/event/enum.Event.html
- opencode-codes SSE 客户端（第三方）：https://docs.rs/opencode-codes/latest/src/opencode_codes/sse.rs.html
- opencode Go SDK lite（第三方，完成信号说明）：https://pkg.go.dev/github.com/justphantom/opencode-go-sdk-lite@v0.3.1
- Codex App Server 文档：https://learn.chatgpt.com/docs/app-server （原 https://developers.openai.com/codex/app-server ）
- Codex app-server README：https://github.com/openai/codex/blob/main/codex-rs/app-server/README.md
- Claude Agent SDK 权限：https://code.claude.com/docs/en/agent-sdk/permissions
- Claude Agent SDK 流式输出：https://code.claude.com/docs/en/agent-sdk/streaming-output
- Claude Agent SDK 流式输入：https://code.claude.com/docs/en/agent-sdk/streaming-vs-single-mode
- Claude Code CLI 参考：https://code.claude.com/docs/en/cli-reference
- Claude Agent SDK Python issue（can_use_tool 控制请求）：https://github.com/anthropics/claude-agent-sdk-python/issues/227
- claude-cli-sdk（Rust，第三方）permissions.rs：https://docs.rs/crate/claude-cli-sdk/0.5.1/source/src/permissions.rs
- goose ACP 与新 TUI（2026-04）：https://goose-docs.ai/blog/2026/04/08/goose-acp-and-new-tui
- goose ACP 协议栈（第三方解读）：https://www.greptile.com/grepository/aaif-goose/goose/docs/acp-protocol-stack
- goose ACP 讨论：https://github.com/block/goose/discussions/7697
- goose ACP 参考：https://goose-docs.ai/docs/gdk/acp/reference
- oh-my-pi README：https://raw.githubusercontent.com/can1357/oh-my-pi/main/README.md
- pi RPC：https://raw.githubusercontent.com/badlogic/pi-mono/main/packages/coding-agent/docs/rpc.md
- pi RPC Commands：https://raw.githubusercontent.com/badlogic/pi-mono/main/packages/coding-agent/docs/rpc-commands.md
- pi JSON 事件流：https://raw.githubusercontent.com/badlogic/pi-mono/main/packages/coding-agent/docs/json.md
- pi RPC 扩展 UI：https://raw.githubusercontent.com/badlogic/pi-mono/main/packages/coding-agent/docs/rpc-extension-ui.md
- jcode 仓库：https://github.com/1jehuang/jcode
- jcode 服务端架构：https://raw.githubusercontent.com/1jehuang/jcode/master/docs/SERVER_ARCHITECTURE.md
- jcode 多会话客户端架构：https://raw.githubusercontent.com/1jehuang/jcode/master/docs/MULTI_SESSION_CLIENT_ARCHITECTURE.md
- jcode Soft interrupt：https://raw.githubusercontent.com/1jehuang/jcode/master/docs/SOFT_INTERRUPT.md
- jcode 安全系统：https://raw.githubusercontent.com/1jehuang/jcode/master/docs/SAFETY_SYSTEM.md
- 另一同名项目 cnjack/jcode：https://github.com/cnjack/jcode
- AG-UI 事件：https://docs.ag-ui.com/concepts/events
- AG-UI 工具：https://docs.ag-ui.com/concepts/tools
- AG-UI 中断：https://docs.ag-ui.com/concepts/interrupts
- AG-UI JS 核心类型：https://docs.ag-ui.com/sdk/js/core/types
- DeepSeek Harness：https://www.deepseek.com/en/harness/
- dsh-superagent：项目公开 README 与 docs/003-execution、005-panel、007-architecture（研究原型，随项目发布）
- ACP Go SDK（coder/acp-go-sdk v0.20.0，`types_gen.go` 中的 SessionUpdate 联合类型）：https://github.com/coder/acp-go-sdk

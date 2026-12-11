# suga web 设计第 2 轮闭合确认（spec + standards 合并）

- 对象：docs/design/2026-12-11-suga-web-design.md（Draft 0.2，提交 a35e94ae）；轮次 2；只读评审。
- 依据：第 1 轮 spec-review.md（S-1…S-14）、standards-review.md（G-1…G-6）；回到代码核对 0.2 新写的事实与方案。
- validator：`idevstd script validate_document --kind design <文档>` → `{"ok": true, "errors": []}`。

## 第 1 轮问题闭合表

| 编号 | 状态 | 依据（设计章节） |
|---|---|---|
| S-1 CORE_BLOCKING | 关闭 | “旧页面对照（P1 验收）”逐项列出四个标签、自动刷新、深链；新增上下文（屏幕 5）、分析（屏幕 6）视图；时间线归类补 task/tool_search/config/session；轮询改为 `running` 或 `live`。残留小缺口见 N-1、N-2 |
| S-2 CORE_BLOCKING | 关闭 | “浏览与查看”的 `EntriesPage(session, beforeSeq, turns)`，接口表 `before_seq=&turns=`。算法核对结论见下节；残留见 N-3 |
| G-1 CORE_BLOCKING | 关闭 | 同 S-1；用户结果 3 改为“四个标签都能找到对应位置” |
| S-3 | 关闭 | 全文改为 `suga inspect trace --web` |
| S-4 | 部分 | mode、服务端生成 id、queue_full、900KB 上限、“来自 web”判定、占位替换规则都已写明；但 `ErrRecordUnreadable` 的映射写错了位置，见 N-4 |
| S-5 | 部分 | 有了存根长度访问器；未写 `full_len` 的口径（body_ref 中的 len 是原始 JSON 字节数），也未写 assistant 的“单条全文”返回哪些字段（正文、思考、参数）|
| S-6 | 关闭 | `.gitignore` 例外，CI 重建后 `git diff --exit-code`；仓库 `.gitattributes` 已有 `* text=auto eol=lf`，Windows 开发机重建不会因换行产生差异 |
| S-7 | 部分 | Go 生成 fixture + vitest 的方向可行；golden 比对缺少规范化约定，见 N-5 |
| S-8 | 关闭 | 来源常量、`SameDir` 聚合、短名搜索已改；旧会话 origin 为空时的显示仍未写（ADVISORY）|
| S-9 | 部分 | 改用 localStorage 解决了 SPA 路由的新标签；直接打开 API 的“新标签看纯文本”仍带不上 Bearer，见 N-6 |
| S-10 | 关闭 | 摘要在 `timeline.go` 另算，费用取 `attrs.cost_usd` |
| G-2 | 关闭 | “P1 落地与后置”表；D3 只保留有原话的部分，用量视图等改由 Q3 确认 |
| G-3 | 关闭 | CI 前端 job 重建后比对 dist |
| G-4 | 关闭 | “范围与非目标”补了归属依据 |

## 重点核对结论

### EntriesPage 算法（对照 store 写法）

- 无 turn_id 的条目：handoff（handoff.go:156）、分段 compaction（segment.go:248）、rewind（rewind.go:237）、segment_clear 的 plan（segment_clear.go:122）写入时都没有 turn_id。算法按 `[下界, beforeSeq)` 连续区间取，每页的下界就是下一页的 `beforeSeq`，各页刚好拼成整个 seq 范围，不漏也不重复。这一点不依赖 turn_id 是否连续。
- 同一回合中途追加的条目：插话（steer.go:428）、后台任务通知（tasks.go:132）、撤销通知（undo_notice.go:222）、中断说明（replay.go:247）都带当时回合的 turn_id，写在回合内或回合末尾。即使某个 turn_id 的条目不连续，也只会让一页变大，不会把一个回合拆到两页之外。
- 子 agent：子会话的条目写在子会话自己名下（agentstore.go:109，TurnID=runID），不混进父会话，算法不受影响。
- rewind：被回退的条目留在日志里，之后的新回合使用新的 turn_id，区间取法照常；页面按设计显示回退分隔标记。
- 残留：`seq < beforeSeq` 范围内只剩无 turn_id 条目时（例如 fork 或分段会话开头的 handoff），算法找不到任何 turn_id，下界没有定义，见 N-3。

### 旧页面对照是否全覆盖（traceweb.html 逐项）

- 已覆盖：
  - 四个标签；
  - 时间线筛选：9 个 kind 勾选、仅错误、慢于 10s、搜索；
  - 自动刷新开关与状态文字；
  - `#tab=`、`#ev=` 深链；
  - 上下文标签的 PARTS 12 段组成条、模型调用输入/缓存/输出柱、各回合 user entry、分段原文；
  - 分析标签的 `kv(data.analysis)`；
  - 头部 chips：信息并入分析视图。
- 未列出的两项：
  - 环境标签里的 MCP 服务器列表（html:335、:308）；
  - 后台任务与启动它的 shell_exec 之间的双向跳转链接（html:104-117 的 `links()`）。
  见 N-1、N-2。

### 投递错误映射与 process 实际形态

- `queue_full` 存在：server 写 `Response{Error:"queue_full"}`（process.go:541），`Send` 转成 `ErrQueueFull`（:789-790）。映射成立。
- `invalid_request` 存在，但它不是类型化错误。server 在三处回 `Response{Error:"invalid_request"}`（:487、:499、:613），`Send` 只把它包成 `fmt.Errorf("delivery failed: invalid_request")`（:798-799）。实现时要么匹配字符串，要么读返回的 `Response.Error`，设计应写明。
- 另有 `delivery_unavailable`、`delivery_failed`、`session_closed` 三种：`session_closed` 已经转成 `ErrNotOnline`（:792），其余落到 502，可以接受。

### localStorage 存 token

- origin 按端口隔离，进程退出后 token 就失效；遇到 401 会清掉，新地址会覆盖旧 token。实际风险低，与 sessionStorage 同样暴露于 XSS，DOMPurify 与 CSP 的防线不变。
- 问题在于“安全”一节第 551 行仍写“token 不写盘”。localStorage 会落到浏览器 profile 目录，与这句矛盾；设计也没有写出这项残余风险的评估。见 N-7。

### fixture + vitest

- 可执行：`internal/web` 的测试可以把 handler 输出写到 `web/src/__fixtures__`，`-update` 重写，vitest 读 JSON 渲染。
- 前提：输出需要先规范化，见 N-5。

### 时间线归类漏的 kind

- types.go:56-153 的 25 个 kind 已全部归类。
- 库里还有 4 个 kind 不在 types.go：
  - `approval_rule_persist`（approval_rule_event.go:12、:34）；
  - `memory_write`、`memory_denied`（memory.go:117，常量在 pkg/agentcore/memory/governed.go:28-29）；
  - `memory_judge`（wiring/memory_judge.go:97）。
- 设计的事实一节把 types.go 当作完整清单，这 4 个会落进“其他”。见 N-8。

## 新发现（均非 CORE_BLOCKING）

- N-1 CORE_CORRECTIVE（user_visible_effect: true）：旧页面对照与屏幕 8 的环境清单漏了 MCP 服务器（命令、参数、环境变量名）。0.1 曾写 MCP，0.2 删掉了。“全部保留”与清单不一致，按清单验收会丢这一项。
- N-2 CORE_CORRECTIVE（user_visible_effect: true）：对照表的“关联条目”不包括后台任务与启动它的 shell_exec 之间的跳转（traceweb.html:104-117）。应补进时间线视图的检查器，或在对照表里写明放弃。
- N-3 CORE_CORRECTIVE（user_visible_effect: false）：
  - `EntriesPage` 未定义 `seq < beforeSeq` 内没有任何 turn_id 时的行为。应写明“返回剩余全部，next=0”，并补一个测试用例；
  - “浏览与查看”时序图仍写 `entries?limit=…` 与 `ListEntries(NoHydrate)`，与新接口不一致。
- N-4 CORE_CORRECTIVE（user_visible_effect: true）：映射表写的是“进程登记暂时读不到（ScanDir 错误）→ 503”。`ErrRecordUnreadable` 实际来自 `ResolveScan`（process.go:904-926），而且没有包 `ErrNotOnline`。按表实现时，它会落到“其他 → 502”，正是 S-4 要避免的情况。应改为 `ResolveScan` 返回 `ErrRecordUnreadable` 时给 503；`ScanDir` 的 I/O 错误归 502 或 503 另行写明。`invalid_request` 按 `Response.Error` 字符串判定，见上节。
- N-5 CORE_CORRECTIVE（user_visible_effect: false）：golden fixture 来自真实运行，含时间戳、事件 id、耗时、`t.TempDir()` 路径、版本号与本机环境（工具、skills、规则）。不做规范化时，在 ubuntu/windows CI 与本地之间必然不一致。设计应写明构造方式：固定时钟或事后清洗时间与路径、env fixture 用固定 manifest，或者只比对结构而不比对值。
- N-6 CORE_CORRECTIVE（user_visible_effect: true）：检查器的“在新标签打开纯文本”若直接链到 `/api/.../body`，普通导航带不上 Bearer 头，会 401。localStorage 只对 SPA 路由有效。应写明纯文本页是 SPA 路由（由页面读 token 后取数）或 blob URL。
- N-7 CORE_CORRECTIVE（user_visible_effect: false）：“token 不写盘”与 localStorage 方案矛盾。应改写，并补一句残余风险评估：落到浏览器 profile，进程退出即失效，按 origin 隔离。键名“带端口”与 origin 自带的端口隔离重复，可以删掉。
- N-8 CORE_CORRECTIVE（user_visible_effect: true）：时间线归类与事实一节未覆盖 `approval_rule_persist`、`memory_write`、`memory_denied`、`memory_judge`。它们会显示为“其他”，而“总是允许”规则的落盘和记忆写入与审批正属于用户关心的事。建议归入“工具/审批”与新增的“记忆”行类型，并把事实改为“types.go 常量加上 personal/wiring 中的 4 个宿主 kind”。

ADVISORY：S-5 的口径（见闭合表）；旧会话 origin 为空时显示“未知”。

## 结论

- 第 1 轮 3 条 CORE_BLOCKING（S-1、S-2、G-1）已全部关闭。
- CORE_CORRECTIVE：S-4、S-5、S-7、S-9 部分关闭，其余关闭。
- 0.2 未引入新的 CORE_BLOCKING。新增 8 条 CORE_CORRECTIVE（N-1…N-8），可在编写计划前顺手修订，不需要第 3 轮评审。

**PASS**

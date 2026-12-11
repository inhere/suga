# suga web 设计 standards 评审

- 被评对象：`docs/design/2026-12-11-suga-web-design.md`（Draft 0.1，515 行）
- 提交：c36c8315　轴：standards　轮次：1
- 规范加载：`idevstd load --task design --thinking-mode rigorous`，BOUND，FULL，delivery_id `s2:LakvNKiD28nV32AkkWJULg`，resource_count 15，payload_sha256 校验一致
- 规范依据：SR1101–SR1108、SR1401/1403/1405(.1)/1406/1408/1409/1410、GR104/107/108/109/110、SR2002–SR2004、design 合同 1.2.0、严谨规划核心；suga `AGENTS.md`（分层、三项目分工、验证）
- validator：`idevstd script validate_document --kind design <文档>` → `{"ok": true, "errors": []}`

## 合同逐项核对

| 必需内容 | 结果 |
|---|---|
| 思考模式、核心目标、scope freeze、review budget、停止条件 | 齐全（第 14–28 行），停止条件独立成行 |
| 状态行 / 模板头 | `Draft 0.1 / 待人工计划批准`，template 1.2.0，合规 |
| 修订记录 / 背景与用户结果 / 名词 | 齐全；用户结果 5 条可验收 |
| 范围、非目标、受影响项目 | 齐全；受影响项目写明 xhen 经 `pkg/sugasdk` 不受影响 |
| 已确认事实与规则 ID | 有，行号级证据；抽查 traceweb.go `:19-24`、`:359-365`，trace.go `:41`，process.go `:709/757/835/913`，store.go `:274`，chat_input.go 的 `[来自 x]` 标签，均与代码一致；一处 gofer 事实不准（G-5） |
| 总体方案、架构、代码组织（含参照项目与偏离理由） | 齐全；dist 提交入库的偏离写了理由 |
| 关键流程、安全数据运维回滚、决策、待确认、Gate | 齐全 |

## 暴露度与 review budget

- 判定 Full，事实可核实：远端 `github.com/inhere/suga`，`.github/workflows/release.yml`，tag 至 `v0.65.0`，README 中英均给出 `go install …/cmd/suga@latest`（有公开安装渠道）；本项新增本机 HTTP 监听与一条写路径，属于改变安全边界，SR1409 明确此类候选走 Full、不入本机工具档。判定正确。
- budget“两轴 + ledger；第 1 轮全 PASS 即止；有 CORE_BLOCKING 修订后第 2 轮闭合；第 2 轮仍有则交用户”与 ledger 2.2.0 的 Full 轮次规则一致。评审目录此前不存在，ledger 尚未建立，作者需在汇总本轮时补建（不计为发现）。

## 发现

### G-1 CORE_BLOCKING（MISSING_FUNCTION）：现有 trace 页面的“上下文”“分析”两页在新界面里没有落点，而 P1 删除旧页面
- 证据：`internal/personal/traceweb.html:64` 现有四个标签“时间线 / 上下文 / 分析 / 本机环境”。`renderContext`（`:336-366`）显示每回合上下文组成堆叠条（`context` 事件的 est_tokens、tools_count、skills）、每次模型调用的输入/缓存/输出柱、各回合 user entry（区分人的输入、插话、后台任务通知）；`renderAnalysis`（`:369-371`）显示完整的 `TraceAnalysis`（19 个字段，如 parallel_steps、max_calls_per_step）。设计的新视图是“对话 / 时间线 / 用量 / 环境”：`context` 事件只被归为时间线的一行（第 278 行），时间线摘要只列 6 项（第 410 行），用量视图只有按回合 token 与费用（第 415-418 行），没有任何屏幕承载上下文组成图与完整分析。D6 与用户结果 5 删除旧页面，用户结果 3 又承诺“覆盖现有 trace --web 的全部信息”。
- 影响：按现稿实施，`suga trace --web` 用户会失去上下文组成与完整分析两项现有功能；“P1 验收逐项核对”只能在实施时发现缺口，届时要在计划里临时发明界面（plan 不得发明未决架构）。
- 改法：在界面一节给两项各定一个落点（例如用量视图加“上下文组成”分区、时间线摘要可展开为完整分析），把用户结果 3 改为“覆盖现有四个标签的全部信息”，并列出逐项对照表（旧标签 → 新位置）作为 P1 验收。

### G-2 CORE_CORRECTIVE（user_visible_effect: true）：P1 实施范围比用户定的“浏览器 + 投递”宽，且 D3 把未确认的内容记为用户决定
- 证据：用户 12-11 定的是“第一期浏览器 + 投递”“UI 设计按最全的来，落地可以先做一部分”。D3（第 501 行）写“浏览、详情、时间线、用量、环境、投递（用户 12-11）”，其中“用量（含费用估算）”没有用户原话支撑。界面一节把组件 1–8 全标 P1，连带的横切能力也默认进入 P1：深浅两套主题、768/1200 两级响应式与手机单列导航、中英双语、`j/k`、`[`/`]`、`g s` 快捷键、200KB 以上分块虚拟滚动、回合脊线按真实耗时的压缩瀑布图。scope freeze（第 23 行）只区分 P1/P2/P3，未区分“P1 必做”与“界面已定、落地后置”。
- 规则：SR1410（默认最小充分）、SR1405（验收外 deferred）、SR1106/SR1401（核心范围不确定时确认，不把提案记为已定）。
- 改法：D3 只保留有原话的部分，用量视图改记为设计提案或补用户确认；在 scope freeze 下加一张“P1 落地 / 界面已定、实施后置”清单（建议后置：手机布局、英文界面、浅色主题、快捷键组合、虚拟滚动、费用估算），或把这张清单作为 Q3 交用户一次性确认。

### G-3 CORE_CORRECTIVE（user_visible_effect: false）：构建产物入库后缺少“dist 与源码一致”的检查
- 证据：第 493–495 行：dist 提交入库，`make build` 不依赖 node，CI 只检查 `index.html` 引用的文件存在，“CI 不重跑前端构建”。同时 CI 已有独立的 vitest job（已装 node）。
- 影响：改了 `web/` 忘记 `make web` 时，CI 全绿，release 与 `go install` 发出旧界面；这是“产物入库”决策（D2）引入的新失败模式，现稿没有对应防线。
- 改法：在现有 vitest job 里加一步 `pnpm build` 后 `git diff --exit-code internal/webui/dist`（Vite 默认内容哈希文件名可复现）；或说明为何不做及人工兜底方式。

### G-4 CORE_CORRECTIVE（user_visible_effect: false）：未按 AGENTS.md 三项目分工写归属依据
- 证据：suga `AGENTS.md`“三项目分工”要求“新功能先按上面归属落到对应项目”；其中“与你本人对话的通道”归 xhen，“控制台、注意力面（等我）”归 gofer。本设计的投递输入框（P1）、待答项与琥珀“等你回答”提示（P2）、网页跑回合（P3）都贴近这两条边界，设计只写了“受影响项目：只有 suga”和“不改 gofer web 和 xhen”，没有写为什么归 suga。
- 改法：在“范围与非目标”加一句归属依据：suga web 是 suga 会话/trace 的查看与第二输入面（执行引擎自身的前端），不承担 xhen 的个人对话通道与 gofer 的跨项目注意力面；P2 待答项只覆盖 suga 自身会话，跨工具的“等我”仍归 gofer。

### G-5 ADVISORY：代码组织与事实细节
- gofer 安装事实不准：第 207 行“gofer 只经 release 安装”与 `gofer/README.md:86-89` 不符（gofer 也支持 `go install`，但只有占位页）。理由本身成立，改为“gofer 的 `go install` 版本只有占位页，suga 要求 `go install` 也带页面”。
- 时间线归类（12 类行类型映射）是领域规则，放在 `internal/web/timeline.go` 会让 HTTP 包承载业务逻辑；建议与 `AnalyzeTrace`、`BuildTraceViewSince` 同放 `internal/personal`，`internal/web` 只做 DTO 与路由（GR108 精神、与 D6“读层保留在 personal”一致）。
- 架构图把 `wiring.LoadLocalEnv` 画在 `internal/web` 下游，与“web 不依赖 wiring”的守卫字面冲突；改为“经 `web.Deps` 注入的 env 函数”。
- 规则列了 GR110、SR2003，但流程与验收没有落点：建议注明 `suga web` 与 `trace --web` 各有一个经 `app.Run` 分发的测试，`--addr/--no-open` 绑定到命令自己的结构体（现有 `trace.go:20-22` 用闭包局部变量，可沿用）。
- `/api/info` 的 `stream`、`run` 能力开关与“前端组件留出位置”属于为 P2/P3 预留：P1 只返回 `deliver`，不实现空字段或占位组件（SR1405）。

### G-6 ADVISORY：文档简洁性
- “安全”一节（第 469–474 行）与“启动与鉴权”流程（第 233–245 行）重复列出回环、token、Host、Origin、CSP；安全节可只写结论并引用流程。
- 规则引用为 ID 加一句用途，未复制规则正文，SR1101 合规；界面一节篇幅大但属用户“按最全的来”的明确要求，SR1102 不计为问题。

## 结论

CORE_BLOCKING 1（G-1）；CORE_CORRECTIVE 3（G-2 user_visible_effect true，G-3 false，G-4 false）；ADVISORY 2（G-5、G-6）。合同结构、暴露度判定、review budget、分层守卫方向、只读存储与投递复用 `suga send` 语义均无问题。

**BLOCKED**

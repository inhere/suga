# suga web 一期实施计划 Draft 0.1 评审：standards（规范与治理）轴

## 评审目标与范围

- 目标: [suga web 一期实施计划](../../plans/2026-12-14-suga-web-plan.md) 的规范与治理面
- 修订版本: Draft 0.1；Git root `inhere-tools/suga`；candidate commit `09bfb52e`；subject path [docs/plans/2026-12-14-suga-web-plan.md](../../plans/2026-12-14-suga-web-plan.md)
- 评审者: Claude（standards 轴独立子 agent，只读；未参与该计划的编写）
- 日期: 2026-12-14
- 轮次: 第 1 轮，全量读
- 轴: Standards/Governance（计划合同与 plan closure、分层与代码组织、GR104/GR107–GR110、SR2002–SR2004、SR1407、SR1433、SR1301、SR1409/SR1403 仪式比例）
- 排除项:
  - 逐项接口、锁顺序与宿主回调写法的可执行性（spec 轴）；
  - 设计已定事项不重开（D1–D13、R9S-1 的接受、前端栈、`make build` 依赖前端等）；
  - review ledger 由主 Agent 另行维护，不在本报告范围。

## 输入与方法

- 思考模式：`RIGOROUS`；只读，不改被评文档；只对 BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY 五类标 `CORE_BLOCKING`。
- 规范来源：`idevstd load --delivery semantic --task review --thinking-mode rigorous`，BOUND，FULL，19 个资源，payload 哈希已核对；另读计划合同、plan closure 与计划模板（同一 runtime 的 plan delta）。
- 依据：[suga web 设计](../../design/2026-12-11-suga-web-design.md) Approved 1.1，重点读“范围与非目标”“总体方案”“架构”“代码组织”“接口”“安全、数据、运维与回滚”；设计评审 [ledger](../2026-12-11-suga-web/review-ledger-r07.json)（`RISK_ACCEPTED`，接受 R9S-1）；仓库 [AGENTS.md](../../../AGENTS.md) 的“验证”一节。
- 机器校验：`idevstd script validate_document --kind plan docs/plans/2026-12-14-suga-web-plan.md` → `ok: true, errors: []`。
- 核对过的代码事实（HEAD `09bfb52e`）：计划引用的既有文件全部存在（`internal/cli/{root,run,trace,sessions}.go`、`internal/cli/{agent_flag,cwdcheck}.go`、`internal/personal/store/{types,session_origin}.go`、`internal/personal/{session_origin,traceweb}.go`、`internal/personal/process/slots.go`、`internal/host/{open_options,layering_test}.go`、`internal/personal/traceweb_render_test.go`、`internal/personal/testdata/traceweb_check.js`、`test/ptye2e/smoke_helpers_test.go`）；`originWanted`、`listSessionRows`、`applyAgent`、`setDispatch`、`guardResumeCwd`、`Entry.bodyRef`、`KindChat`、`newCLI(...).RunWithArgs` 均在；`internal/host/layering_test.go` 的禁止清单已含 `internal/web`；`go.mod` 无 `goleak`；gofer 的 `Makefile` `web` 目标同样用 `command -v pnpm || corepack enable pnpm`。
- 另核：`git diff e99e53b7 09bfb52e -- docs/design` 只改两处设计文字（删除一条与上文重复的 ACP 输入框条目、`internal/host/layering_test.go` 改为“已含”）。

## 验收标准

- 计划合同必需内容：思考模式与评审预算、目标与完成定义、范围/排除/授权与 `host_or_non_offline_action`、输入与批准证据（R9S-1 逐项引用并转为任务）、Capability Discovery 三表、前置检查与 fail-closed、workspace baseline、波次与依赖、每任务五项、回滚、人工 Gate（外部动作 Gate 覆盖 push/tag/发版/安装/上传/重载）、可追溯性、完成 Gate 与完成总结。
- 结构条目：设计“代码组织”、GR104、GR107、GR108、GR109、GR110、SR2002、SR2003、SR2004、SR1407、SR1433（含 AGENTS.md 的反向验证与 ptye2e 要求）、SR1301、LR001。
- 仪式比例：SR1409、SR1403、SR1405。

## 总体判断

- 合同必需内容齐全，结构校验通过；R9S-1 在“风险”一节逐项引用、转为 T11 与 T14，人工 Gate 要求核对，可追溯表有对应行。
- 文件范围与设计“代码组织”在包粒度上一致；`internal/web` 的禁止清单与设计逐字对应；CLI 真实分发、写路径不吞错误、断言库与 `t.Run`、单文件行数都落到了任务或任务书。
- 设计列出的 18 项反向验证全部分配到任务，R9S-1 另有长锁写法的反向验证。
- 仪式与变更规模相称（Full、安全边界变化，两轴评审有依据）。
- 本轮没有 `CORE_BLOCKING`；有 4 项 `CORE_CORRECTIVE`（均不改变用户可见结果或外部接口）与 6 项建议。

## 发现

### WPG-1 [MEDIUM] CORE_CORRECTIVE：`host_or_non_offline_action` 声明为 `NOT_APPLICABLE`，与计划实际的主机与联网动作不符

- user_visible_effect: false
- 证据（同类全部出现点）：
  - 声明：计划“范围、排除项与授权”`:53` `host_or_non_offline_action=NOT_APPLICABLE`。
  - 主机动作：`:116`（Windows 测试经主机 gofer exec job）、`:119`（W2/W4/W6 末 Windows 包级测试）、`:122`（T09 Windows 基线回放）、`:123`（主机建 worktree 与主机合并）、`:467`（T19 主机 `make build`）、`:493`（T22 Windows ptye2e）、`:509`（T24 suga-verify 含主机步骤）。
  - 联网动作：`:118`、`:439`、`:463`（`pnpm install --frozen-lockfile` 从包源拉依赖）；`:463` 的 `corepack enable pnpm` 在缺 pnpm 时还会改动本机 Node 安装。
- 影响：plan closure 规定 completion 只能消费该值、不能自报覆盖；声明为 `NOT_APPLICABLE` 时完成 Gate 不会把这些主机与联网步骤当作需核对的适用项。授权一节已写明计划批准覆盖这些本地/主机验证与合并，不构成越权，所以不是 `AUTHORITY` 阻断。
- 建议：改为 `host_or_non_offline_action=REQUIRED`，并在授权一节用一行写明其覆盖面：主机 gofer exec 测试与构建、主机 worktree 合并、依赖安装联网；`corepack enable` 只在前置确认（T19 动作 4）通过后由用户决定是否执行，与 `:133` 的 fail-closed 对齐。

### WPG-2 [MEDIUM] CORE_CORRECTIVE：`suga web` 两次 Ctrl-C 退出是新的终端交互，没有伪终端端到端验证

- user_visible_effect: false
- 证据：
  - 设计“安全、数据、运维与回滚”：退出前有回合在跑时，终端提示“还有 N 个会话在运行，再按一次 Ctrl-C 停止并退出”（设计 `:859`）。
  - 计划 T07 动作 2（`:330`）实现该行为，但 T07 验证（`:332`）只测“ctx 取消后命令返回”，没有覆盖第一次 Ctrl-C 的提示与第二次 Ctrl-C 的退出；T22 六组（`:492`）也没有；可追溯表“运维：前台进程、退出 10s、二次 Ctrl-C”（`:562`）只指向分发用例与退出 Close 用例。
  - 项目 [AGENTS.md](../../../AGENTS.md)“验证”：终端交互改动（含 Ctrl-C）必须跑 `test/ptye2e` 伪终端冒烟，新场景写完做一次反向验证。
- 影响：照计划实施，两次 Ctrl-C 的提示文案与“有回合时第一次不退出”没有任何自动验证；Windows ConPTY 下的信号行为也未覆盖。
- 建议：T22 加一条 `TestWebCtrlC`（假模型让回合挂起 → 第一次 Ctrl-C 屏幕出现提示且进程未退出 → 第二次 Ctrl-C 进程在 10s 内退出、会话锁释放），两平台跑；反向验证“第一次 Ctrl-C 直接退出”后用例失败。可追溯表对应行改指 T22。

### WPG-3 [MEDIUM] CORE_CORRECTIVE：前端任务的验证不是 focused，与 SR1407 和计划合同的粒度要求不符

- user_visible_effect: false
- 证据（同类全部出现点）：
  - T17 `:447`：`pnpm -C web test` 全量加 `pnpm -C web build`；
  - T18 `:455-456`：`pnpm -C web test` 全量，完成标准再跑 `pnpm -C web build`；
  - T21 `:486`：完成标准“`pnpm -C web test` 仍过”，而 T21 只删改 Go 文件，与前端无依赖。
  - 计划合同：任务验证写最小 focused 命令，包级/全量放在波次末或完成 Gate 各一次；计划自己的约定 `:119` 也这样写，但只覆盖了 Go 侧。
  - 不计入：T16 建工程时全量即 focused；T20 `pnpm -C web test -- contract` 已是 focused；T19 的 W6 末全量属于波次末。
- 影响：每个前端任务重复跑全量与构建，W6 末与 T24 又各跑一次；T21 的检查与改动无关。
- 建议：T17、T18 改为按文件跑（如 `pnpm -C web test -- src/views/Issues` 与本任务新增的 `*.test.tsx`），`build` 只在 W6 末（T19）与 T24 各一次；T21 删除“`pnpm -C web test` 仍过”。

### WPG-4 [MEDIUM] CORE_CORRECTIVE：`SessionErrorEventCounts` 的 `IN …` 没写参数化（SR1301 注入防护）

- user_visible_effect: false
- 证据：T02 动作 1（`:273`）写 `[AND session_id IN …]`，签名 `:165` 的 `ids []string`；计划未写 `IN` 列表如何拼接。T06 会话列表的 `q`、`cwd` 等来自 HTTP 查询，调用方传入的 id 集合来源未限定。
- 影响：实现者若按字符串拼接 `IN`，会把 HTTP 输入带进 SQL。这里的 id 通常取自 store 结果，所以记为纠正而非阻断。
- 建议：T02 写明 `IN` 列表按 id 个数生成 `?` 占位并以参数传入（ids 为空时不加条件），单测加一条含引号的 id 不报错、不越权计数。

### WPG-5 [LOW] SUGGESTION：T24 的全量检查与 suga-verify 重复

- disposition: DEFERRED_ENHANCEMENT（不阻断，作者可直接采纳）
- 证据：T24 验证 `:509` 先跑 `gofer wf run --template suga-verify`，再单列两平台全量 ptye2e、`go test -race ./...`、Windows `go test ./...`、staticcheck；工作区的 suga-verify 工作流已含 Linux race、CI 模拟、fmt/vet/staticcheck、Windows 单测与 ptye2e、容器伪终端冒烟。
- 建议：T24 只写 suga-verify 加它不含的 `pnpm -C web test && pnpm -C web build` 与 `git ls-files spike`；同一检查跑两遍属 SR1409 所说仪式反超。

### WPG-6 [LOW] SUGGESTION：行数检查命令遇删除文件会报错，且已有 lint 可用

- disposition: DEFERRED_ENHANCEMENT
- 证据：`:120` `git diff --name-only <上一合并> -- '*.go' | xargs wc -l`；T21（`:483`）删除 `traceweb_render_test.go`，T24 删除 `spike/`，被删文件会让 `wc` 失败。GR104 已有 `max_lines` 检查块，`idevstd lint` 可直接覆盖。
- 建议：改为 `git diff --name-only --diff-filter=d ...`，或直接用 `idevstd lint`（GR104 为 error 级）。

### WPG-7 [LOW] SUGGESTION：Capability decisions 两行的 decision 与列内容不一致

- disposition: DEFERRED_ENHANCEMENT
- 证据：CAP-15（`:82`）`direct_reuse` 写 stdlib、`thin_adapter_or_owner_extension` 写“在 `internal/web/stream.go` 内实现”，decision 却是 `DIRECT_REUSE`；按合同层级应是 stdlib 一层。CAP-06（`:73`）`direct_reuse` 写“是”，decision 却是 `OWNER_EXTENSION`、`proven_gap` 写“无此取值”。
- 建议：CAP-15 decision 改为 stdlib 层的取值（如 `STDLIB`）；CAP-06 `direct_reuse` 改为“否：无 web 取值”。纯枚举修正，按 SR1412 不升版本。

### WPG-8 [LOW] SUGGESTION：`internal/web` 的 layering 守卫未覆盖“不自读 hooks/配置”

- disposition: DEFERRED_ENHANCEMENT
- 证据：Rejected new tools `:101` 写明 `internal/web` 不 import wiring/hooks，`StopBackground` 等经工厂注入；T05 的 `layering_test.go`（`:306`）直接 import 禁止清单只有设计列出的 cli/chat/wiring/acpserver/`pkg/chatui/...`。`internal/hooks` 经 `internal/host` 传递依赖，不能做传递检查，但可以做直接 import 检查。
- 建议：直接 import 清单加 `internal/hooks`（若实施证明 `host.OpenOptions` 字段类型迫使直接引用，按 Operational Discovery 记录后去掉）。不改设计的禁止清单，只是把计划自己的拒绝项落成守卫。

### WPG-9 [LOW] SUGGESTION：T08 的 goroutine 退出断言措辞留了不可走的分支

- disposition: DEFERRED_ENHANCEMENT
- 证据：T08 验证 `:343`“`goleak` 不可用时用计数器断言”；`go.mod` 无 `goleak`，排除项 `:46` 又禁止改 `go.mod`/`go.sum`。
- 建议：直接写“用计数器断言 goroutine 退出”，免得子 agent 尝试引入依赖。

### WPG-10 [LOW] SUGGESTION：输入证据与 baseline 的身份描述需要随 candidate 更新

- disposition: DEFERRED_ENHANCEMENT
- 证据：
  - `:57` 设计批准提交 `e99e53b7`；candidate `09bfb52e` 同时改了设计两处文字（见“输入与方法”），属于纯文字纠正、不升版本，但计划与设计混在一个提交里，输入证据没提这两处；
  - baseline `:107-108` 写 HEAD `e99e53b7`、“本计划文件为新增未跟踪文件”，已与 candidate 不符（`:516` 已写明实施前重记 baseline）。
- 建议：输入证据加一句“`09bfb52e` 对设计做了两处文字纠正，不改语义”；以后设计纠正单独提交。均为元数据，不升版本、不重开评审。

## 已核对、无发现的项

- 思考模式与评审预算：`RIGOROUS`、核心目标、scope freeze、两轴 ledger 2.2.0、停止条件与用户三选一齐全（`:16-23`）。
- 目标与完成定义：7 条均可观察（`:25-35`）。
- 范围/排除/授权：排除 `internal/chat`/`wiring`/`acpserver`、表结构、socket 格式与 `go.mod`；计划批准只授权实施与本地提交（`:37-53`）。
- R9S-1：风险表逐项引用，写法、锁顺序、三条路径、超时与反向验证都转为 T11/T14；人工 Gate 要求核对（`:251`、`:527`）。
- Capability Discovery：三表齐全；三个新 Module 各有 searched candidates、gap、唯一 owner/lifecycle 与删除测试；拒绝项 6 条有删除理由。
- 前置检查与 fail-closed：6 条停点（`:126-133`）；Git 根、dirty（tracker 保留）、禁止 stash/reset/checkout、禁止 export `GIT_DIR`。
- 波次与依赖：8 波，排序理由写明；T16 与 W4 并行只触及 `web/`，路径不重叠。
- 每任务五项：24 个任务均有文件、动作、验证、完成标准、依赖；命令运行目录统一为 Git root。
- 回滚：每任务合并提交为恢复点，T09、T21 写了停留位置，发版后回滚无数据迁移。
- 人工 Gate：计划批准（附仪式成本）、当前执行请求、外部动作 Gate 一项覆盖 push main、tag、CI 实跑、主机安装、上传内网、重载 gofer，发版另行授权（`:525-529`）。
- 可追溯性：设计目标、D1–D13、安全、测试、18 项反向验证、R9S-1、R9G-2、GR104/GR109 均有任务与验证。
- 完成 Gate：T24 加 ≤8 行完成总结（`:589-593`）。
- 代码组织：文件范围与设计“代码组织”包粒度一致；计划新增的 `internal/web/{deps,errors,hostinfo,broadcast}.go` 与 `internal/cli/{web_session,resume_carry}.go` 落在设计指定的包与 owner 内（工厂在 cli 由设计架构一节确定）。
- GR107/SR2003/SR2004：`web.go` 只做参数与组装，位置参数与 flag 先声明再取值、绑定命令结构体（`:329`、`:333`）。
- GR108：`internal/web` 只做协议转换，宿主语义不复制（CAP-09、任务书 `:124`）；工厂只组装并填 `OpenOptions`。
- GR109：`writeError` 5xx 写日志、Notice 写入失败 Warn、`Runtime.Close` 错误 Warn、投递错误全部写日志（T05、T12、T13、T15）。
- GR110：T04、T07 经 `newCLI(...).RunWithArgs` 分发。
- GR104：每任务完成标准含 ≤1000 行，预拆文件名已给（行数命令见 WPG-6）。
- SR2002：任务书要求 `goutil/x/assert` 与 `t.Run`（`:124`）。
- SR1433：设计 18 项反向验证逐项分配（T01、T05、T08、T10–T14、T22），要求“能编译、筛 `[build failed]`”（`:121`）；T09 基线回放与反向验证分开。
- SR1301：鉴权（token、Host、Origin、常量时间比较，T05）、注入（见 WPG-4）、秘密不进日志（token 日志断言，T05/T07）、入参校验（1MB、900KB、reply 必须为选项、mode 白名单）、资源归属（单用户回环；接管只对空闲 chat/web，ACP 拒绝）已核对。
- LR001 与公开仓库：计划无本机绝对路径（临时目录用 `<WP>` 占位）、无主机名与用户目录。
- 仪式比例（SR1409/SR1403）：Full 与安全边界变化有设计依据；24 个任务每个对应设计的一个文件组或流程，粒度合理；接口一节只给跨任务签名，未复制设计正文；除 WPG-3、WPG-5 外无重复检查。

## 覆盖缺口与限制

- 未逐行核对 T11–T14 的回调顺序与 `internal/host` 实际实现（spec 轴范围）。
- 未实跑任何构建或测试；suga-verify 的内容按工作区工作流文件核对，未实跑。
- `host_or_non_offline_action` 的语义按 plan closure 文字（主机或非离线动作是否适用）判断；若工作区另有更窄定义，WPG-1 可降为建议。

## 结论

PASS：本轮无 `CORE_BLOCKING`。WPG-1 至 WPG-4 为 `CORE_CORRECTIVE`（均为 `user_visible_effect: false`，不触发纠正确认轮），按评审报告合同属结构/合同条目，计划批准前应修正；WPG-5 至 WPG-10 为建议。

## 剩余风险与后续

- 设计 1.0/1.1 为未复核修订（计划 W-1），其正确性由 spec 轴与实施中的 `Semantic Amendment` 规则兜底，不在本轴。
- 作者修订时按类自查：主机/联网动作（WPG-1）、终端交互的 ptye2e 覆盖（WPG-2，包括 T07 之外是否还有终端输出改动）、各任务验证粒度（WPG-3）。
- 修正 WPG-1 至 WPG-4 后，人工计划 Gate 核对即可，不需要再开一轮 standards 评审。

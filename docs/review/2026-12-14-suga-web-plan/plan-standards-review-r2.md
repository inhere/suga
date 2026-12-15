# suga web 一期实施计划 Draft 0.2 评审：standards（规范与治理）轴第 2 轮

## 评审目标与范围

- 目标: [suga web 一期实施计划](../../plans/2026-12-14-suga-web-plan.md) 的规范与治理面，第 2 轮（闭合轮）
- 修订版本: Draft 0.2；Git root `inhere-tools/suga`；candidate commit `b3eee19d`；subject path [docs/plans/2026-12-14-suga-web-plan.md](../../plans/2026-12-14-suga-web-plan.md)
- 评审者: Claude（standards 轴独立子 agent，只读；未参与该计划的编写与 0.2 修订）
- 日期: 2026-12-14
- 轮次: 第 2 轮，增量读：`git diff 09bfb52e..b3eee19d -- docs/plans/2026-12-14-suga-web-plan.md` 加依赖变更的章节（接口、风险、T05–T14、T16–T24、人工 Gate、可追溯性）；未变章节沿用第 1 轮结论
- 上轮报告: [standards 第 1 轮](plan-standards-review.md)（PASS，WPG-1..10）、[spec 第 1 轮](plan-spec-review.md)（BLOCKED，WPS-1..22）
- 排除项:
  - WPS 各条修法在技术上是否正确、锁顺序与宿主回调是否可执行（spec 轴）；本轴只看 0.2 为闭合 WPS 新增的内容是否带来规范问题；
  - 设计已定事项不重开；review ledger 由主 Agent 维护，不在本报告范围。

## 输入与方法

- 思考模式：`RIGOROUS`；只读；只对 BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY 五类标 `CORE_BLOCKING`，不扩大范围。
- 规范来源：`idevstd load --delivery semantic --task review --thinking-mode rigorous`，BOUND，FULL，19 个资源，`payload_sha256` 已核对；计划合同、plan closure 与计划模板取自同一 runtime 的 plan delta。
- 机器校验：`idevstd script validate_document --kind plan docs/plans/2026-12-14-suga-web-plan.md` → `ok: true, errors: []`。
- 核对过的代码事实（HEAD `b3eee19d`，工作树只有 `.gofer/tracker/issues.jsonl` 改动）：
  - `internal/personal/shortname.go` 已存在（37 行，只有 `Runner.SessionShortName`/`SaveSessionShortName`）；`ResolveSessionID` 与 `ErrSessionPrefixAmbiguous` 在 `internal/personal/undo.go`；`process.Resolve`/`ResolveScan` 按 id 或短名解析，但只覆盖在线登记记录；
  - `applyAgent(ctx, stderr, dirs, workspace)`、`setDispatch(workspace)` 是 `*personalOptions` 方法（`internal/cli/agent_flag.go`），与计划 `carryAgent` 签名的参数一致；`openSession` 已是包级变量（`internal/cli/run.go:334`）；`openBrowser` 现为普通函数（`internal/cli/trace.go:171`）；
  - `wiring.configuredModelOptions` 未导出，核心投影在 `appconfig.SwitchableModelSpecs`；cli 直接调用三个 appconfig 函数属复用，不是复制实现；
  - 设计“代码组织”的依赖方向不含 `internal/hooks`（`web → host、personal、store、process、tools、tasks、diffview、webui`），T05 对非测试代码禁 `internal/hooks` 与设计一致；
  - 设计“测试”一节反向验证共 17 项（设计第 896 行逐项数出），0.2 把 0.1 的“18 项”改为 17 项正确，17 项都分到了任务（T01、T05、T08、T10–T14）；
  - 现有文件行数：`internal/cli/run.go` 704、`sessions.go` 463、`agent_flag.go` 228、`trace.go` 185。

## 验收标准

- 第 1 轮 WPG-1..10 的处理合规；
- 0.2 新增内容不违反：分层（`internal/web` 非测试 import 禁 `internal/hooks`、cli 新函数归属）、设计“代码组织”、Capability Discovery、GR104、GR107、GR109、GR110、SR2003、SR1407 验证粒度、反向验证（AGENTS.md“验证”一节与计划自己的约定）、SR1103 修订记录、workspace baseline 与输入证据、SR1301、LR001。

## WPG-1..10 闭合核对

| ID | 第 1 轮要求 | 0.2 处理 | 结论 |
|---|---|---|---|
| WPG-1 | 改 `REQUIRED` 并写覆盖面；`corepack enable` 由用户决定 | `:55` `host_or_non_offline_action=REQUIRED`（全文唯一一处）；`:53` 列出覆盖面（主机 gofer exec 测试、ptye2e 与 `make build`，主机 worktree 与合并，suga-verify 主机步骤，`pnpm install` 联网），写明“计划批准即覆盖、不出本机仓库、不推远端”；`corepack enable pnpm` 只在 T19 前置确认缺 pnpm 时由用户决定，与 fail-closed `:136`、T19 动作 4 `:497` 三处一致；push、tag、CI 实跑、安装、上传、重载仍在外部动作 Gate（`:52`、`:560`） | 闭合。授权与人工 Gate 符合计划合同“最小 Gate 集合”：主机/联网本地动作归计划批准，出机器动作归单一外部动作 Gate，未另造命名 Gate |
| WPG-2 | T22 加两次 Ctrl-C 伪终端用例与反向验证 | T22 `TestWebCtrlC`（两平台，`:523`），反向验证“第一次 Ctrl-C 直接退出”（`:524`）；T07 另有注入第二次 interrupt 的分发用例（`:362`）；可追溯表 `:597`、`:621` 改指 T22 | 闭合 |
| WPG-3 | T17/T18 按文件、`build` 只在 W6 末与 T24；T21 去掉前端检查 | T17 `:478`、T18 `:486` 按目录/文件跑，`build` 移到 T19 W6 末；T21 `:516` 只剩 Go 与 grep；T16 写明“建工程任务，全量即 focused”；统一约定 `:122` 补了前端粒度 | 闭合 |
| WPG-4 | `IN` 按 `?` 占位、加含引号 id 用例 | 接口注释 `:167`、T02 动作 1 `:301`（不拼接任何 id 文本）、T02 验证 `:304`（单引号与 `) OR 1=1 --`）、可追溯 `:594` | 闭合 |
| WPG-5 | T24 不重复 suga-verify | `:540` 只跑 suga-verify 加前端与 `spike`、行数检查 | 闭合 |
| WPG-6 | 行数命令处理删除文件 | `:123`、`:540` 加 `--diff-filter=d` 与 `xargs -r` | 闭合 |
| WPG-7 | CAP-06/15 列内容一致 | CAP-06 `direct_reuse` 改“否”（`:76`）；CAP-15 保留 `DIRECT_REUSE`、`direct_reuse` 写“是：stdlib”、owner 扩展列写 none（`:85`）。合同未固定 stdlib 层的枚举名，直接用 stdlib 记为直接复用可以接受 | 闭合 |
| WPG-8 | layering 加 `internal/hooks` | T05 动作 4 `:334`：非测试 import 禁 `internal/hooks`，测试可用其类型构造假 hook 客户端（T11 `testhelp_test.go` 正需要）；Rejected new tools `:104` 对应 | 闭合 |
| WPG-9 | T08 直接用计数器 | `:373` | 闭合 |
| WPG-10 | 输入证据与 baseline 随 candidate 更新 | `:59` 写明 `09bfb52e` 对设计的两处笔误更正；baseline `:110-111` 更新到 0.2 修订时 | 闭合（baseline 再次随提交过时，见“已核对、无发现的项”） |

## 发现

### WPG2-1 [MEDIUM] CORE_CORRECTIVE：T13 把 WPS-1 的两个机制合成一项反向验证，用例写法允许只覆盖其中一条路径

- user_visible_effect: false
- 证据（同类全部出现点）：
  - T13 验证 `:433`：用例“SessionEnd hook 阻塞时，被接管（或服务退出）后 hook 执行期间发送得 `errHostChanged`”——“或”使实现者只写一条路径也算完成；
  - 同一处反向验证：“把 `runReturned()` 挪回收尾最后**并**去掉 `beginClose()`”，两处改动一次做完；
  - 风险表 R9S-1 行 `:278` 与 T11 动作 4 `:406`：两个机制分管不同路径——`runReturned()` 管 `Run` 返回（被接管、出错）后的收尾，`beginClose()` 管 web 自己发起的 `Close`（服务退出、空闲释放）；
  - 可追溯 `:585`、`:617` 也只写“`runReturned` 顺序反向验证”，没有 `beginClose`。
  - 同类再查：本计划其余反向验证（T01、T05、T08、T10、T11、T12、T14、T22）都是一次去掉一处逻辑，只有这一项合并。
- 影响：若只写被接管的用例，单独去掉 `beginClose()` 时没有用例失败，服务退出路径“发送得 `started` 却永不运行”（WPS-1 的第二种情形）回归后无检查。T11 单元层只断言两个函数本身置 closed，不覆盖 T13 的调用位置。这是验证细节，核心验收有验证手段，所以不是阻断。
- 建议：T13 写成两条用例——①被接管：SessionEnd hook 阻塞期间发送得 `errHostChanged`；②服务退出（`Serve` 的 stop 取消）：同上。反向验证拆成两项：`runReturned()` 挪到收尾最后 → ①失败；去掉 `beginClose()` → ②失败。“完成标准”改为 3 项反向验证，可追溯 `:585`、`:617` 补 `beginClose`。

### WPG2-2 [LOW] CORE_CORRECTIVE：新增的离线会话短名解析没有进 Capability Discovery，范围一节称“与设计代码组织一致”但设计未列该文件

- user_visible_effect: false
- 证据（同类全部出现点）：
  - 接口 `:225-230`、T06 文件与动作 6 `:342`、`:349`：在 `internal/personal/shortname.go` 新增 `SessionShortNameOf` 与 `ResolveSessionSelector`（闭合 WPS-8）；
  - Capability decisions 表 `:69-85` 没有对应的 CAP 行；同类较小的扩展（CAP-02 存根长度访问器、CAP-06 常量）都有行；
  - 现有候选：`process.Resolve`/`ResolveScan` 已按短名解析，但只看在线登记记录；`ResolveSessionID`（`internal/personal/undo.go:334`）只按 id 前缀；`Runner.SessionShortName` 需要 Runner。三者都不能直接满足离线会话的短名解析，新增函数有依据，但计划没写出这次搜索；
  - 范围 `:40` 写“与设计‘代码组织’一致”，设计“代码组织” `internal/personal/` 一行只列 `trace_timeline.go`、`issues.go`。
  - 同类再查：0.2 新增的其他跨任务符号——`carryResumeModel`/`carryAgent` 归 CAP-07；`web.ErrNoStore`/`ErrCwdMissing`、`runReturned`/`beginClose` 在 NC-01 的 `internal/web` 内；`Info` 模型列表直接调用 `appconfig`，属复用；`openBrowser` 包级变量只是测试接缝——均无需新 CAP 行。
- 影响：计划合同要求每个 required capability 有唯一 CAP 关联键并写出搜索与复用层级；缺这一行，审查者看不到为什么不用 `process.Resolve`，日后可能出现两套短名解析口径。函数归属 `internal/personal`（与 `ResolveSessionID` 同包）本身合理，不是分层违规。
- 建议：加 `CAP-16 | 离线会话按短名选择 | process.Resolve/ResolveScan（只在线）、ResolveSessionID（只前缀）、Runner.SessionShortName | 否 | personal 加 ResolveSessionSelector 与 SessionShortNameOf | OWNER_EXTENSION | 离线会话的短名只在 session meta | 与 process.Resolve 口径（id → 前缀 → 短名）保持同序`；范围 `:40` 的 `shortname.go` 后注明“设计 D1 选择器所需，设计代码组织未列，下次设计修订补”。纯 Capability 表与范围说明的补记，不改任务的文件、动作或验证，按 SR1412 不升版本、不重开评审。

### WPG2-3 [LOW] SUGGESTION：“恰好一条 `turn_end`”没有反向验证

- disposition: DEFERRED_ENHANCEMENT（不阻断，作者可直接采纳）
- 证据：WPS-11 在 spec 轴标 `user_visible_effect: true`；0.2 在 T12 `:419`、T14 `:444` 加了“恰好一条”的用例，可追溯 `:587` 只写“恰好一条用例”，没有反向验证；本计划对 WPS-1、WPS-2、WPS-4 的修正都配了反向验证。
- 建议：T14 加一项“`TurnEnded` 也推 `turn_end` → 恰好一条用例失败”，确认该用例能抓住 0.1 的双推回归。

### WPG2-4 [LOW] SUGGESTION：0.2 修订摘要混入元数据纠正

- disposition: DEFERRED_ENHANCEMENT
- 证据：修订记录 `:13` 的 0.2 行包含“CAP-06/15 列内容修正”“输入证据与 baseline 更新”“WPS-10 T02 用现有用例名”等，SR1103 与计划合同要求“版本只因语义变化递增，摘要仅描述语义变化”。0.2 本身有足够的语义变化，版本递增正确。
- 建议：下次修订时摘要只列语义项，元数据纠正留在提交说明或进度。不需为此改 0.2。

## 已核对、无发现的项

- 分层：T05 直接 import 禁止清单（含测试）与设计逐字对应，非测试另禁 `internal/hooks`，`go list -deps` 传递检查 chat/wiring/cli；T20 把环境视图 fixture 放到 `internal/cli/web_env_fixture_test.go`，避免 `internal/web` 测试 import wiring；`ErrNoStore`/`ErrCwdMissing` 由 web 定义、cli 映射，依赖方向仍是 `cli → web`；`hostinfo.go` 用字面量 `"acp"` 而不 import `acpserver`。
- cli 新函数归属：`resume_carry.go`（续接沿用抽取）、`web_session.go`（OpenSession 工厂）、`web.go` 的两段 Ctrl-C 都在设计“代码组织”给 cli 的职责内；`guardResumeCwd` 留在 chat、`AdoptSessionCwd` 留在 `setupSession`，共用函数不夹带 chat 专属逻辑（GR108）。
- GR104：`run.go` 704 行，T09 只抽出代码，不会变大；`internal/web` 预拆文件名已给（`hosts_release.go`、`host_integration_*_test.go`）；行数命令已修正。
- GR107/SR2003：`web.go` 只做参数与组装，位置参数与 flag 先声明再取值并绑定命令结构体；`openBrowser`、第二次 interrupt 通道两个包级变量是测试接缝（先例 `openSession`、`agentOpen`），不是选项全局，不违反 SR2003。
- GR109：`TurnEnded` 把 `rep.Err` 写 Warn 日志（`:406`）、`Runtime.Close` 错误 Warn（`:429`）、打开错误“其他→500 并写日志”（`:428`）、投递错误全部写日志（`:453`）。
- GR110：T04、T07、T09 基线都经 `newCLI(...).RunWithArgs` 分发；T07 不再打开真实浏览器。
- SR1407 验证粒度：新增任务验证都是 `-run` 指定新增用例名；T09 全包写明“改了 chat 续接主流程，属例外”；包级与全量在 W2、W4、W6 末与 T24；T04 的 W1 末两包检查范围小，不构成重复。
- 反向验证：设计 17 项全部分配；0.2 新增的 `setDispatch`（T10）、两次 Ctrl-C（T22）均为单点去除、可编译；`Claim` 反向验证改为网页续接/接管方向（T14、T22）与 W-5 的设计文字差异在风险表与剩余工作记录，待下次设计修订（不改设计行为，未越权）；T09 基线回放与反向验证分开。
- SR1103 修订记录：0.2 行有版本、日期、作者、摘要，且逐条对应 WPS/WPG；状态行同步为 Draft 0.2。
- 输入证据：`:61` 记录计划评审第 1 轮两份报告与结论；设计批准证据、ledger `RISK_ACCEPTED` 与 R9S-1 的处理未变。
- workspace baseline：`:110-111` 记录的是 0.2 修订时（HEAD `a986585a`，计划文件未提交）；candidate `b3eee19d` 提交后又与实际不符。这是“提交前写 baseline”的固有滞后，`:547` 已要求实施前重记，属元数据，不另立发现。
- SR1301：新增的选择器解析只读；`IN` 参数化已闭合；token 仍只在内存、日志断言（T05、T07）；`ResolveSessionSelector` 的歧义与未知均报错退出。
- LR001 与公开仓库：0.2 新增内容无本机绝对路径、用户目录或主机名（临时目录仍用 `<WP>` 占位）。
- 仪式比例（SR1409/SR1403）：0.2 只按发现修订，未新增 Module；新增的计划补充反向验证都对应 WPS 中的具体回归。

## 覆盖缺口与限制

- 未判断 WPS-1..22 修法的技术正确性（如 `runReturned` 与宿主收尾的真实顺序、两段 ctx 下 Windows ConPTY 的第二次 Ctrl-C 投递），归 spec 轴第 2 轮。
- 增量读：未变章节（Capability Discovery 其余行、波次、回滚、W1 任务主体）沿用第 1 轮结论。
- 未实跑任何构建、测试或 lint。

## 结论

PASS：本轮无 `CORE_BLOCKING`。WPG-1..10 全部闭合。新增 WPG2-1、WPG2-2 为 `CORE_CORRECTIVE`（均 `user_visible_effect: false`，不触发纠正确认轮），计划批准前应修正：WPG2-1 改变 T13 的验证与完成标准，按修订判定表属新 revision；WPG2-2 是 Capability 表与范围说明的补记，不升版本。WPG2-3、WPG2-4 为建议。

## 剩余风险与后续

- WPG2-1 若随 spec 轴的修订一起进新 revision，standards 轴不需要再开一轮，人工计划 Gate 核对 T13 的两条用例与 3 项反向验证即可；若 spec 轴第 2 轮已无阻断而单独为 WPG2-1 改动，按“未复核修订”在 Gate 披露。
- 作者修订时按类自查：WPG2-1（其余合并式反向验证，本轮已查只此一处）、WPG2-2（0.2 之后再新增的跨任务符号是否都有 CAP 归属）。
- 设计“代码组织”未列 `internal/personal/shortname.go`、设计“测试”两处与代码不符的文字（W-5），待下次设计修订一并更正。

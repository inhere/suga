<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge` 实施计划 评审（Standards/Governance 轴，第 2 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `960b72eb`；subject `docs/plans/2026-11-30-chat-go-nudge-plan.md`（issue `suga-cx70`）
- 修订版本: Draft 0.2（348 行）；上轮 candidate `a3225c6a`（Draft 0.1）；消费设计 Draft 0.3（`e3cfd3b1`，批准时修订未复核）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与计划撰写或 0.2 修订）
- 日期: 2026-11-30
- 排除项: Spec/Executability 轴（另一位评审者负责，PSF1–PSF15 是否关闭由该轴判定，本报告未读 `spec-review.md`）；设计决策 D1–D5 本身；任务步骤的可执行唯一性

## 输入与方法

- 规范：沿用第 1 轮加载的规范（BOUND、FULL、17 个资源，`payload_sha256` 已核对，WP 根下 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`，runtime 1.4.1）。写报告前 `idevstd resolve --response verify` 返回 `UNCHANGED`、`inputs_unchanged=true`。仓库规范为 `AGENTS.md`。
- 读取范围：
  - 0.2 全文：0.2 改动面较大，且开头新增“第 1 轮处理”表，所以没有只读 `git diff a3225c6a..960b72eb`，而是全文重读。
  - 本轴第 1 轮报告。`git diff 960b72eb` 确认提交内的第 1 轮报告与评审者交付的版本一致。
  - `git diff --stat a3225c6a..960b72eb`：除计划外，还提交了两份第 1 轮报告和 `.gofer/tracker/issues.jsonl`。
  - 设计 ledger 的状态字段。
- 对照代码核对（`960b72eb` 只改文档与 tracker，代码同 `a3225c6a`）：
  - `internal/config/settings_registry.go:725`（`dispatchConfigReader`，其中有 `case "agents"`）
  - `settings_protected_test.go:133`（`"agents.nudge": "tool_pref"`），以及 `agents_test.go` 是否存在
  - `internal/chat/stop_background.go:36-38`（后台 Stop 启动时结束上一个）
  - `followup.go:122-125`、`chat.go:562-564`（两处 Stop 打断写法）
  - `chat_turn.go:27/129-132/378-391/432-435`；`chat.go:705`（`turnHops` 只由 session 消息设置）
  - `.runTurn(` 的调用点
  - `nudgeHintText` 在测试中的引用（无）
  - `skills/embed_test.go:17-28`
- 运行：
  - `validate_document.py --kind plan <subject>` 结果 `ok:true`。
  - `gofer issue show suga-pdtx` / `suga-tyab` 两条都存在，状态 open、P3、标签 `suga`。
  - 没有运行 Go 测试。

## 验收标准

### 第 1 轮发现的关闭状态

| 发现 | 状态 | 依据 |
|---|---|---|
| PS1 改签名的文件归属 | 已关闭 | T3（L218）不再改 `runTurn`/`runOneTurn` 签名，改由 `s.nudge.nextPush` 传递（与 `s.turnHops` 同一用法），7 处测试调用点不再受影响，L260“既有用例不改即过”重新成立；`followup.go` 进了 T3（L216）和范围（L59）；`chat_usage_test.go` 进了 T2（L167、L198） |
| PS2 characterization 基线回放 | 已关闭 | L111 与 T1 第 1 步（L144）新增 `TestNudgeAfterTurnPromptText`，经基线已有入口 `nudgeAfterTurn` 逐字断言 `Prompt`；先在基线的 `git archive` 副本上跑通，输出写进提交说明，再移动代码；完成定义 1（L48）与 RV1（L161）同步。`92e351a7` 是 `a3225c6a` 的父提交，两者代码相同，基线取值有效。另有一处小建议，见本表下方说明 |
| PS3 同步面 | 已关闭 | 范围 L63 与 T4 L280-283 补上了 `skills/suga-guide/references/chat.md`（收工提示与命令表）、`config.md:167` 与配置表、README.md `:83/:88`、README.zh-CN `:91/:93`；scope freeze（L42）写明这是对 D5 漏列项的补充。T4 验证加了 `-run 'Guide|Skill'`，能匹配 `skills/embed_test.go` 的 `TestEmbeddedGuideIsALoadableSkill`。`user_visible_effect: true` 的纠正已经写进候选，本轮即确认 |
| PS4 显示清洗 | 已关闭 | T2 L183 写定：提示行只显示证据，每条先 `termtext.Clean` 再 `truncateRunes(…,120)`；auto 行（L239）同样清洗；新增 ⓝ（L208）与 RV13（L210）；可追溯性表 L340 列出安全 2a。与设计 2a 的“规则名 40 rune”不同，见 PS9 |
| PS5 记录与计数分散 | 已关闭 | L179 新增 `recordNudge(pushed, hinted)`，`goTurn`、`nudgeCheck`、T3 出口只调它；`pushed` 只在确定返回推回回合时记（L241-242） |
| PS6 CAP 引用 | 已关闭 | CAP-03 改为 `segment_handoff.go:134`；CAP-11 写明 `truncateRunes`（`chat_rewind.go:181`）。CAP-05 仍写 `:185`（实为 `:186`），第 1 轮已注明可忽略 |
| PS7 仪式偏离与未复核修订落点 | 部分关闭 | ledger 推迟生成已在 L43 作为偏离声明；L313-323 新增“设计 0.3 未复核修订的落点”表，SF10–SF15、SG7、SG8 逐项对到任务与验证，已核对。Gate 1 补了第 2 轮仍阻断的分支，但选项与规则的三选一不一致，见 PS10 |
| PS8 git 纪律与非离线清单 | 已关闭 | issue 评论移到合并之后并随 tracker 提交（L299）；合并后由主机 job 执行 `worktree remove --force` 与 `branch -d`，再用 `worktree list` 核对（L299），Gate 2 与非离线清单同步（L65、L67）；staticcheck 模块下载进了清单（L70） |

PS2 补充说明：L144 把基线固定写成 `92e351a7`，而 L115 说“实施开始时重新记录”。若实施前 main 有改到 nudge 代码的新提交，基线应取 worktree 创建时的 main HEAD。建议在 L144 写成“基线为 worktree 创建时记录的 main HEAD（0.2 写作时为 `92e351a7`）”。这属于 provenance 纠正，不单列发现。

### 0.2 新内容的规则核对

| 规则 | 结果 |
|---|---|
| 计划模板与修订记录（SR1103） | 已核对：状态行与修订记录新增 0.2，摘要只写语义变化；“第 1 轮处理”表逐条对应 PS1–PS8 与 PSF1–PSF15；validator `ok:true` |
| characterization 与基线回放（plan-contract） | 已核对，见 PS2 |
| 分层 | 已核对：新增改动仍在 `internal/*`、`test/ptye2e`、`skills/` 文档与 README；`settings_protected_test.go`、`agents_test.go` 都在 `internal/config` |
| GR104 | 已核对：`chat.go` 945 行，只加两条 case 和一行 `initNudgeMode()`；`settings_registry.go` 790 行，只在 `dispatchConfigReader` 的 `agents` 分支加一次调用 |
| 包归属与重复实现 | 已核对：`interruptStopWait` 覆盖 `chat_turn.go:432-435` 与 `followup.go:122-125`；`chat.go:562-564` 是退出时不置 nil 的写法，保留合理，并在 CAP-06 写明了理由；`nudgeArgError` 由主循环与回合中共用；`recordNudge` 集中记录。基线用例与 personal golden 各写一份期望字符串，两者断言同一个函数的输出，漂移时会自行失败，可以接受 |
| 测试与反向验证 | 已核对：新增 ⓝ 与 RV12、RV13、RV2b、RV3b，都写明了对应的失败断言；ⓘ 改用真实 Runner |
| 授权与 Gate | Gate 2 已覆盖清理；外部动作 Gate 不变。Gate 1 的第 2 轮分支见 PS10；对已批准设计的细化没有在 Gate 1 点名，见 PS9 |
| scope freeze 与扩围（严谨规划核心合同） | 部分：同步面扩充能追溯到 D5，可以接受；PSF15 与 `agents.nudge` 写入前校验转为 deferred 并另开 issue，符合 `DEFER_OR_REQUEST`；但几处对设计的细化需要在 Gate 1 点名，见 PS9 |
| 新开 issue | 已核对：`suga-pdtx`（回合中 Tab 排队的 `:` 命令）与 `suga-tyab`（`agents.nudge` 写入前不校验）都在 `960b72eb` 的 tracker 中，标题不含业务名，计划 L348 写明二者不在本次范围 |
| 评审提交顺序（Review Candidate Loop 2.2.0） | 已核对：第 1 轮两份报告与 0.2 修订合在 `960b72eb` 一次提交，这是 schema 2.2.0 允许的“第 k 轮报告与第 k+1 轮修订合成一个提交”；该提交是 `a3225c6a` 的后代，也是第 2 轮 candidate 本身，事后生成 ledger 时可以满足 `source_report_commit_oid` 的先后要求 |
| SR1301 | 注入：显示清洗已写定，并有 ⓝ/RV13，已核对。入参校验：`agents.nudge_chat` 在写入前由 `dispatchConfigReader` 拒绝，ⓚ 断言配置文件不变；`:nudge` 参数由 `nudgeArgError` 在两处校验，已核对。鉴权、秘密、资源归属与第 1 轮相同 |
| 仪式与改动成比例（SR1409） | 已核对：计划 348 行（+47），第 1 轮两份报告合计约 400 行，仍在“两轴、封顶两轮”之内；本轮的发现都不触发新轮次 |

## 发现

### PS9 [MEDIUM] Gate 1 没有点名计划对已批准设计 0.3 的细化

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: 0.2 在以下几处与设计 0.3 的原文不同，或补出了设计没有决定的行为。“第 1 轮处理”表都如实写了，但 Gate 1（L327）只披露“设计 0.3 修订未复核、评审轮次、行数、ledger 状态”。
  - 后台 Stop（PSF7，L23、L243、ⓜ L256）：开了 `hooks.stop_background` 时照常推回。推回回合自己的 Stop 会结束上一回合还在运行的后台 Stop hook（`stop_background.go:36-37`，“killing a previous one still running”）。设计 D2 只写了等待型 Stop 的打断，没有涉及后台 Stop。这是用户可见的新决定：用户配置的 hook 会被结束，另一种做法是这种情况下不推。
  - 显示清洗（PSF12，L28、L183）：设计安全 2a 写的是“规则名……截到 40 rune”，计划改为“证据 Clean 后截到 120 rune，规则名不显示”。
  - Hops（PSF9，L25、L222）：设计写“推回回合继承被续跑回合的 Hops”，计划改为“键盘链 Hops 恒为 0，`steerTurn` 不加 `hops`”。`chat.go:705` 只在 session 消息时设置 `turnHops`，所以在键盘链上二者等价，已核对。
  - scope freeze 扩充（L42）：加入 D5 漏列的同步面。
- 同类穷尽: 其余 PSF 的处理（PSF1–PSF6、PSF10–PSF14）都是实现层面的修正，不改变设计写明的用户结果；PSF15 与 `agents.nudge` 写入前校验已转为 deferred。
- 影响: 用户批准计划时，看不出它批准的行为与已批准设计在后台 Stop 和显示清洗两处有差别。第一项会结束用户正在运行的 hook。按 SR1401，这属于应当让用户知情的行为选择。先例计划（session-timeline）在 Gate 1 点名请用户认可 D4 的两处细化，本计划没有沿用。不影响实施的正确性。
- 建议: Gate 1 加一条“对设计 0.3 的细化，请一并认可”，逐项列出：
  - ① 后台 Stop 时照常推回，并结束上一回合的后台 Stop。
  - ② 安全 2a 改为清洗与截断证据（120 rune），规则名不显示。
  - ③ Hops 在键盘链上恒为 0，与“继承”等价。
  - ④ 同步面扩充。

  若用户不认可 ①，退回为“开了后台 Stop 时只提示”，这需要回到设计层面决定。

### PS10 [LOW] Gate 1 的第 2 轮阻断分支与规则的三选一不一致，也没有写如何记录

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据: L327 写“第 2 轮若仍有 `CORE_BLOCKING`，按封顶规则不再开轮，交你在‘按发现修订后直接批准 / 开第 3 轮 / 退回设计’中选择”。严谨规划核心合同规定的三个选项与记录方式是：
  - ① 再评一轮：每次批准只放行一轮，原话写入 ledger `continuation_approvals`。
  - ② scope-reset：新建 ledger，从第 1 轮计。
  - ③ 接受风险：ledger `status: RISK_ACCEPTED`，并带 `risk_acceptance{evidence, accepted_blocker_ids}`；之后的实施批准须逐项引用被接受的 ID。

  计划中的“按发现修订后直接批准”对应 ③，并附带“未复核修订”披露；“退回设计”不是规则中的选项，最接近 ② scope-reset，但含义不同。三个选项都没有写如何记入 ledger。另外，“按封顶规则不再开轮”与选项“开第 3 轮”在措辞上互相矛盾。
- 同类穷尽: 设计阶段 Gate 也用了自拟的 A/B/C 选项，其 ledger 最终停在 `BLOCKED`（`open_core_blockers: ["SF10"]`），没有使用 `RISK_ACCEPTED`。两个阶段是同类问题。
- 影响: 若第 2 轮 spec 轴仍有阻断，用户的选择无法按 schema 2.2.0 写进最后生成的 ledger（ledger 是事后一次生成的，更依赖 Gate 原话的准确性）；之后的实施批准也不知道要逐项引用被接受的 ID。不影响实施结果。
- 建议: L327 改为：“第 2 轮若仍有 `CORE_BLOCKING`，交你三选一：① 再评一轮（原话记入 ledger `continuation_approvals`）；② scope-reset；③ 接受风险，按发现修订后批准（ledger `RISK_ACCEPTED`，列出被接受的 ID，修订按未复核披露，实施批准时逐项引用这些 ID）。”删去“按封顶规则不再开轮”。

无 `CORE_BLOCKING`。

## 覆盖缺口与限制

- 只读候选 `960b72eb`；没有运行 Go 测试、ptye2e 或基线回放。
- PSF1–PSF15 的关闭与新机制的执行唯一性（`nextPush` 生命周期、`push` 局部值、`exited` 时只显示不记录、`recordNudge(push, rest)` 的 `rest` 范围等）属 Spec 轴，本报告只核对其分层、归属、验证完整性与治理。
- PS9 中“后台 Stop 被结束”的说法依据 `stop_background.go:36-37` 的注释与计划 L243 的描述，没有实际运行验证。
- 用户对设计 0.3 的批准原话只能从计划 L76 读到。

## 结论

PASS。本轴没有开放的 `CORE_BLOCKING`。

第 1 轮的 PS1–PS6 与 PS8 已关闭，PS7 部分关闭（剩余部分并入 PS10）。PS3 带 `user_visible_effect: true` 的纠正，本轮已确认落实。

0.2 的新增内容符合规范：基线用例与 `git archive` 回放、ledger 偏离声明、未复核修订落点表、同步面、两个新 issue、合并后清理。新发现 2 项，都是 `CORE_CORRECTIVE`：PS9（MEDIUM，Gate 1 没有点名对设计的细化，其中后台 Stop 会被结束）和 PS10（LOW，第 2 轮阻断分支与规则不一致）。两项都只需改 Gate 1 的文字，宜在请求人工计划 Gate 前顺带修正，不需要再开一轮。

## 剩余风险与后续

- PS9 的 ①（结束用户的后台 Stop hook）是本计划唯一一处设计没有覆盖、会影响用户配置的行为。若用户不认可，需要回到设计层面处理。
- PS2 补充说明中的基线身份问题，在实施开始时按实际 worktree 创建点记录即可。
- 两轴第 2 轮结束后生成 ledger；若 spec 轴仍有阻断，按 PS10 修正后的三选一处理，并把用户原话写入 ledger。

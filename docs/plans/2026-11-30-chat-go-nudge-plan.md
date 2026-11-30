<!-- template_id: plan; template_version: 1.3.1 -->
# chat `:go` 与 `:nudge` 实施计划

> 状态：Draft 0.3 / 第 2 轮两轴 PASS，其后按 PSF3、PSF16–PSF18、PS9、PS10 做未复核修订，待用户批准；issue `suga-cx70`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿：按已批准设计 0.3 拆为 T1–T5 |
| 0.2 | 2026-11-30 | Claude | 第 1 轮后修订：推回证据改为回合内局部值、出口要求正常完成；不改 `runTurn` 签名；推回回合不再带 `hops`；配置写入前校验；`:nudge` 专用参数校验；后台 Stop 的行为；同步面补内置 guide 与 README 命令列表；ptye2e 改用 promise 命中与请求数断言、写明同步点；run 等价改为基线可回放的 cli 用例；trace 记录集中到一个 helper；治理缺口补齐 |
| 0.3 | 2026-11-30 | Claude | 第 2 轮（两轴 PASS）后的未复核修订：RV10 改由跨回合变异承担；截断改为 117+`...`；trace 条数断言按证据条数；“自动继续”行移到出口确认后显示；基线提交改为 worktree 创建时记录；Gate 1 点名计划对设计的细化并改正第 2 轮阻断分支 |

第 1 轮处理（报告 `docs/review/2026-11-30-chat-go-nudge-plan/`，candidate `a3225c6a`）：

| 发现 | 处理 |
|---|---|
| PSF1（CORE_BLOCKING） | T3：删去跨回合字段 `s.nudge.pending`。`nudgeCheck` 返回本回合要推的证据，存在 `runOneTurn` 的局部变量里；出口要求 `completed && !cancelled`。加 ⓜ 失败与取消子用例、RV12 |
| PSF2、PS1 | T3：不改 `runTurn`/`runOneTurn` 签名。下一回合是否推回由 `s.nudge.nextPush`（同 `s.turnHops` 的用法）传递；`followup.go` 列入 T3 文件 |
| PSF3 | T4：假模型的停下答复以 promise 句式结尾（额度 2），⑦⑧ 用假模型收到的 `[收工检查]` 请求数断言；RV10 改为“推回回合取消后链不结束” |
| PSF4 | T4：写明同步点——等假模型收到第 n 个 `[收工检查]` 请求，或屏幕状态行出现第 n 次 |
| PSF5 | T2：`dispatchConfigReader("agents")` 增加 `ReadNudgeChatSetting()`，非法值在写入前被拒；`settings_protected_test.go` 分类表加一行（`tool_pref`，同 `agents.nudge`）。`agents.nudge` 本身写入前不校验的旧问题另开 issue |
| PSF6 | T2：新增 `nudgeArgError(line) string`，主循环与回合中共用；`commandUsageReply` 只管 `-h` |
| PSF7 | T3：开了 `hooks.stop_background` 时没有可打断的等待，推回照常；推回回合的 Stop 会结束上一回合仍在跑的后台 Stop，与用户立刻输入下一条相同。ⓜ 加子用例 |
| PSF8、PS3 | 同步面补 `skills/suga-guide/references/chat.md:135-139` 与其命令表、`config.md:167` 与配置表、README.md `:83/:88`、README.zh-CN `:91/:93`；属设计 D5 漏列，计划补上 |
| PSF9 | 键盘链的 Hops 恒为 0，`steerTurn` 不加 `hops`；ⓜ 断言推回回合 `Hops==0`。设计“继承 Hops”在键盘链上等价，计划如实记录 |
| PSF10 | ⓘ 改为真实 Runner + 假 provider，断言 trace 无 `nudge` 事件、屏幕无提示 |
| PSF11 | T4 加端到端反向验证 RV2b（附注拼回 `Prompt`，③失败）、RV3b（off 仍写 trace，⑥失败） |
| PSF12、PS4 | 提示行只显示证据。每条证据经 `termtext.Clean`，再用 `truncateRunes`（`chat_rewind.go:181`）截到 120 rune；规则名不在提示行出现，设计安全 2a 的“规则名截到 40 rune”在 chat 没有显示点。加 ⓝ 与 RV13 |
| PSF13、PS5 | 新增 helper `s.recordNudge(pushed, hinted []NudgeFinding)`，计数与 trace 集中一处；`pushed` 在确定返回推回回合时（`exited` 判断之后）才记；只推一部分时，其余记 `hinted` |
| PSF14 | CAP-06 改为三处：`chat_turn.go:432-435` 与 `followup.go:122-125` 改用 `interruptStopWait()`；`chat.go:562` 是退出时的变体（不置 nil），保持不动 |
| PSF15（DEFERRED） | 回合中用 Tab 排队的 `:` 命令被当作普通消息，另开 issue |
| PS2 | T1：characterization 改为 cli 新用例经 `nudgeAfterTurn` 断言推回请求原文；先在基线 `92e351a7` 的 git archive 副本上跑通，输出写进提交说明，再移动代码 |
| PS6 | CAP-03 的 `latestPlan` 在 `segment_handoff.go:134`；CAP-11 写明 `truncateRunes`（`chat_rewind.go:181`） |
| PS7 | review budget 声明 ledger 在最后一轮后一次生成的偏离；Gate 1 写明第 2 轮仍阻断时交用户选择；风险一节把设计 0.3 的未复核修订逐项对到任务与验证 |
| PS8 | T5：issue 评论在合并后写；合并后经主机 job 清理 worktree 与分支；非离线动作补 staticcheck 模块下载 |

第 2 轮处理（报告同目录，candidate `960b72eb`，两轴 PASS；以下修订未复核）：

| 发现 | 处理 |
|---|---|
| PSF3（残留） | 取消的回合 `push` 恒为 nil，“去掉 `!cancelled`”杀不死 ⑧。RV10 改为“`push` 改回跨回合字段且出口不查完成状态”，⑧失败 |
| PSF16 | `truncateRunes` 追加 ASCII `...`（总长 limit+3）。证据与附注项改为 `truncateRunes(…, 117)`，总长 ≤120；ⓔⓝ 按 ≤120 rune 断言；CAP-11 口径更正 |
| PSF17 | `recordNudge` 按证据逐条写 trace：⑤ 的 `pushed` 为 3 条（第 1 次 2 条 + 第 2 次 1 条），`[收工检查]` 请求数为 2；⑦⑧ 的 `pushed` 为 2 条、请求数为 1 |
| PSF18 | “自动继续”行移到出口：确认返回推回回合时才显示并记 `pushed`；出口门控不通过（退出、取消竞态）时这些证据记 `hinted` 并显示 hint 行 |
| PS2（附注） | 基线不写死提交，用 worktree 创建时记录的 main HEAD |
| PS9 | Gate 1 逐项点名计划对设计 0.3 的细化，请用户认可 |
| PS10 | Gate 1 的阻断分支改为规则的三选一，并写明如何记入 ledger |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

**思考与范围声明**
- 思考模式：`RIGOROUS`。
- 核心目标：落实设计 0.3。run 的推回文案与上限移到 `internal/personal` 共用；chat 加 `:go [文字]`、`:nudge [auto|hint|off]`、配置 `agents.nudge_chat`、提示行的 `:go` 提示；auto 推回经 `runTurn` 已有的续跑出口执行。
- scope freeze：设计 0.3 的 D1–D5 与“验证”，加上 D5 漏列的同步面（PSF8）。不含：ACP、规则判定本身（短句收尾漏判见 `suga-anus`，另出设计）、`:nudge` 模式跨会话持久化。
- 扩围策略：`DEFER_OR_REQUEST`。review budget：Full 档两轴计划评审（standards / spec），封顶两轮；报告放 `docs/review/2026-11-30-chat-go-nudge-plan/`。偏离声明：`review-ledger.json` 在最后一轮后一次生成（各轮提交冻结在生成脚本里），不是逐轮写入，与先例计划相同。停止条件：无开放 `CORE_BLOCKING`。
- 暴露度：Full（同设计）。

## 目标与完成定义

1. run 的推回行为逐字不变：cli 新增的基线用例在移动前后都通过，`NudgePrompt` 有 golden 测试，`internal/cli` 现有 nudge 测试不改即过。
2. `:go` 四种情形（D1 表）按设计组装；带文字时 `Prompt` 等于原文、附注进 `SystemContext`；证据在新回合开始与 `:rewind`/`:undo`/`:compact` 后失效；回合中输入 `:go` 退回输入行。
3. `:nudge` 三种模式与显示；auto 的全部判定条件（D2）各有单测，失败与取消的推回回合不再推；回合中 `:nudge` 就地执行；`agents.nudge off` 优先。
4. `agents.nudge_chat` 可读可写，非法值写入前被拒；提示行带 `:go`。
5. ptye2e ①–⑧ 加入 `make smoke-go`，Linux 与 Windows 都通过；设计列出的反向验证逐项可编译且对应断言失败；真实 provider 跑一次 `:go`。

## 范围、排除项与授权

- 范围：
  - `internal/personal/nudge_push.go`（新）、`nudge_push_test.go`（新）；`nudge.go`（导出 `OpenPlanSteps`、`NudgeAsks`，`:21` 注释）；`store/types.go:130-132` 注释。
  - `internal/cli/nudge.go`（改调共用函数，保留常量别名）、`nudge_test.go`（只追加基线用例）。
  - `internal/chat/chat_go.go`（新）、`chat_go_test.go`（新）；`chat_nudge.go`、`chat_turn.go`、`chat.go`（主循环两条 case 与启动一行调用）、`steering.go`（`insert` 两条分支）、`followup.go`（`hasFollowUp`、改用 `interruptStopWait`）、`chat_usage.go`、`chat_usage_test.go`、`chat_rewind.go`、`chat_undo.go`（清证据各一行）。
  - `internal/config/agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go`。
  - `internal/i18n/catalog/{en,zh}/{cmd,status}.ini`。
  - `test/ptye2e/chat_nudge_test.go`（扩展）、`fakellm_test.go`（只追加）。
  - 文档：README.md `:76/:83/:88/:119`、README.zh-CN.md `:91/:93`、`skills/suga-guide/references/chat.md`（收工提示一节与命令表）、`skills/suga-guide/references/config.md`（`:167` 与配置表）、CHANGELOG「未发布」。
- 排除：设计非目标；改存储 schema、审批语义、`pkg/agentcore` 公开接口；发版、推送、安装；`agents.nudge` 写入前校验（另开 issue）。
- 授权：批准本计划只授权进入实施请求。执行请求（Gate 2）将覆盖：主机建 worktree `.worktrees/gonudge`（分支 `feat/chat-go-nudge`）、本地提交、rebase、合并到本地 main、合并后清理 worktree 与分支。不含 push、tag、发版、安装。
- `host_or_non_offline_action=REQUIRED`，下列动作均不推送、不发布：
  - 主机建 worktree、合并与清理（gofer exec job）。
  - 子 agent 与 suga job 调用模型 provider（联网，产生费用）。
  - 主机 Windows 测试与 smoke。
  - staticcheck 首次运行下载模块（`go run …@2026.2.1`）。
  - T5 用真实 provider 跑一次 `:go`。

## 输入与批准证据

- 设计：`docs/design/2026-11-30-chat-go-nudge-design.md` Draft 0.3（提交 `e3cfd3b1`，ledger 与 Gate 披露 `d287dd88`）。
- 批准原话（2026-11-30）：“批准，推送，写实施计划”。批准请求披露了第 2 轮 SF10 阻断、用户选 A、0.3 修订未复核与仪式成本。
- 设计评审：`docs/review/2026-11-30-chat-go-nudge/`，两轮两轴，ledger 记第 2 轮 BLOCKED（SF10），0.3 处理未复核。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 推回文案、上限、分桶 | `internal/cli/nudge.go` 的 `nudgePrompt`、`nudgePushes`、`nudgePushBucket`、两个上限常量 | 是 | 移到 personal 导出，cli 调用 | OWNER_EXTENSION | chat 无法引用 cli 包内函数 | 只留一份；cli 常量别名指向 personal |
| CAP-02 | 收工证据与记录 | `(*Runner).NudgeFindings`（`nudge.go:205`）、`RecordNudge`（`:290`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-03 | 未完成步骤 | `latestPlan`（`segment_handoff.go:134`）、`latestPlanModel`（`nudge.go:226`）、`openPlanSteps`（`:137`） | 是 | 导出包装 `(*Runner).OpenPlanSteps` | OWNER_EXTENSION | 不导出 | 无 |
| CAP-04 | 问句结尾判断 | `nudgeTail`（`:177`）、`nudgeQuestionEnd`（`:191`） | 是 | 导出包装 `NudgeAsks` | OWNER_EXTENSION | 不导出 | 与 promise 规则同一判断 |
| CAP-05 | 续跑一个回合 | `runTurn` 的续跑出口、`steerTurn`（`chat_turn.go:155/185`） | 是 | `steerTurn` 加 `push` 字段；`s.nudge.nextPush` 传给下一回合 | OWNER_EXTENSION | 现有出口会取扣下的 session 消息、会重置链计数 | 不另写循环，不改签名 |
| CAP-06 | 打断 Stop 等待并带上回复 | `chat_turn.go:432-435`、`followup.go:122-125`、`chat.go:562-564`（退出变体） | 是 | 抽 `interruptStopWait()`，前两处改用；退出变体不动 | OWNER_EXTENSION | none | 一份 |
| CAP-07 | 回合中命令就地执行 / 退回 | `steering.go:209`（退回）、`:217`（`:queue` 就地） | 是 | 各加一个判断 | OWNER_EXTENSION | none | 无 |
| CAP-08 | 命令表、用法与补全 | `chatCommandSpecs`（`chat_usage.go:41`）、`commandUsageReply` | 是 | 加两项；`:nudge` 参数另由 `nudgeArgError` 校验 | OWNER_EXTENSION | `commandUsageReply` 不按选项校验 | 无 |
| CAP-09 | 附注拼接 | `appendContext`、`localSystemContext`（`chat_turn.go:147`） | 是 | `localSystemContext` 增加中间段 | OWNER_EXTENSION | none | 无 |
| CAP-10 | 配置键 | `ReadNudgeSetting`（`agents.go:33`）、注册表 `settings_registry.go:200`、读取 `settings_registry_readers.go:310`、写入前校验 `dispatchConfigReader`（`settings_registry.go:725`） | 是 | 同构加 `ReadNudgeChatSetting`，并进 `agents` 校验 | OWNER_EXTENSION | none | 无 |
| CAP-11 | 显示清洗与截断 | `termtext.Clean`、`truncateRunes`（`chat_rewind.go:181`，按 rune 截到 limit 后追加 ASCII `...`，总长 limit+3） | 是 | — | DIRECT_REUSE | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

说明：只在既有包里新增文件，不新增包或模块。

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

characterization：run 的推回声称等价。基线用例 `TestNudgeAfterTurnPromptText` 加在 `internal/cli/nudge_test.go`，经基线已有入口 `nudgeAfterTurn`（假 `nudgeRunner` 返回固定证据 F，记录 `Run` 收到的 `Prompt`）逐字断言推回请求。T1 先在基线（worktree 创建时记录的 main HEAD）的 `git archive` 副本上跑通该用例并把输出写进提交说明，再移动代码；移动后同一用例不改即过。personal 的 golden ⓐ 用同一期望字符串。

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：Git root `inhere-tools/suga`，branch `main`，HEAD `92e351a7`（已推送），`git status --short` 为空。实施开始时重新记录。
- expected symbols：`nudgePrompt`、`nudgePushes`、`nudgePushBucket`、`maxNudgePromisePushes`、`maxNudgeUnverifiedPushes`、`nudgeAfterTurn`、`NudgeFindings`、`RecordNudge`、`openPlanSteps`、`latestPlanModel`、`latestPlan`、`nudgeTail`、`nudgeQuestionEnd`、`runTurn`、`runOneTurn`、`steerTurn`、`takeFollowUp`、`takeHeldSessionMessages`、`localSystemContext`、`appendContext`、`nudgeHint`、`chatCommandSpecs`、`ReadNudgeSetting`、`dispatchConfigReader`、`truncateRunes`。
- 进度跟踪：`gofer plan create --title "suga chat :go/:nudge 实施" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-11-30-chat-go-nudge-plan.md"`，再 `add-todo … --cwd inhere-tools/suga --after prev` 建 T1–T5。
- worktree：主机 gofer exec job 直接执行 `git -C inhere-tools/suga worktree add .worktrees/gonudge -b feat/chat-go-nudge main`，保留完整输出，再 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。
- 执行环境：T1–T4 由 sonnet 子 agent 在容器内 `.worktrees/gonudge` 依次完成。
  - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/gonudge GIT_WORK_TREE=.`，不 export，不与测试同一条命令。
  - 测试带 `-race`，`TMPDIR=/tmp/sgotmp/gonudge`（路径不含 gofer）。
- 任务书约束（每个任务都写明）：只改本任务文件；不删注释、不重排无关代码；不用 web_fetch；go.mod/go.sum 允许改但预期不改；`pkg/agentcore` 不依赖 `internal/*`；单文件 ≤1000 行（`chat.go` 现 945 行，只加 case 行与一行启动调用，逻辑进 `chat_go.go`）；只暂存本任务文件并核对 `git diff --cached --name-only`；禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`；首个提交不晚于开始后 20 分钟；用 `--sync`，不起空等的后台任务；断言用 `github.com/gookit/goutil/x/assert`，同一方法多用例包 `t.Run`。
- 反向验证写法：临时改动必须能编译；输出含对应断言失败且无 `[build failed]`；恢复后结果写进提交说明。
- fail-closed：`go build ./...`、focused 测试或反向验证不符合预期时停止并记录；遇到他人改动停止；不新增第三方依赖。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心） | personal 共用代码，run 改调 |
| W2 | T2 | `:go`、`:nudge hint|off`、配置、提示行、命令表 |
| W3 | T3（核心） | auto 推回 |
| W4 | T4 | ptye2e 与文档 |
| W5 | T5 | 全量、Windows、真实 provider、合并与清理（我执行） |

T1–T4 由同一个子 agent 依次做，不并行改同一棵 worktree。

## 任务

### T1 共用推回代码（D5）【核心】

- 文件：`internal/personal/nudge_push.go`（新）、`nudge_push_test.go`（新）、`nudge.go`、`store/types.go`（只改 `:130-132` 注释）；`internal/cli/nudge.go`、`nudge_test.go`（只追加）。
- 动作（签名为合同）：
  1. 基线：在 `nudge_test.go` 追加 `TestNudgeAfterTurnPromptText`——假 `nudgeRunner` 第一次 `NudgeFindings` 返回夹具 F（promise + plan_open 两条，规则名含中文、证据含“；”），之后返回空；记录 `Run` 收到的 `RunRequest`；断言 `Prompt` 逐字等于期望字符串 `wantNudgePromptF`、`Injected=true`。期望字符串先由基线代码产生：在 `git archive <基线 HEAD>` 的临时副本里加入该用例跑通（输出写进提交说明），再在 worktree 提交。
  2. `nudge_push.go`：
     - `const MaxNudgePromisePushes = 2`、`MaxNudgeUnverifiedPushes = 1`，注释照搬。
     - `func NudgePrompt(hits []NudgeFinding) string`、`func NudgePushes(findings []NudgeFinding, pushed map[string]int, skipUnverified bool) []NudgeFinding`、`func NudgePushBucket(kind string) string`，实现原样移入。
  3. `nudge.go`：
     - `func NudgeAsks(finalText string) bool { return nudgeQuestionEnd(nudgeTail(finalText)) }`。
     - `func (r *Runner) OpenPlanSteps(ctx context.Context, sessionID string) []string`，复用 `latestPlan`、`latestPlanModel`、`openPlanSteps`。
     - `:21` 注释改为“run 推回，chat 默认提示、`:go` 或 auto 时推回，ACP 只记录”。
  4. `internal/cli/nudge.go`：删掉三函数与常量定义，改为 `const maxNudgePromisePushes = personal.MaxNudgePromisePushes` 等别名，调用点改用 personal 的函数；文件头注释说明共用位置。
  5. `store/types.go:130-132`：同步“chat 只提示”的说明。
- 验证：
  - `go build ./...`；`go test -race ./internal/cli -count=1`：现有用例不改即过，`TestNudgeAfterTurnPromptText` 在移动前后都通过。
  - `go test -race ./internal/personal -run 'TestNudgePrompt|TestNudgePushes|TestNudgeAsks|TestOpenPlanSteps' -count=1`：
    - ⓐ `NudgePrompt(F)` 逐字等于同一期望字符串（golden）。
    - ⓑ `NudgePushes`：promise 第 3 次被挡；plan_open 与 unverified_write 合计 1 次；`skipUnverified` 只留 promise。
    - ⓒ `NudgeAsks`：“要我继续吗？”、“Shall I proceed?” 为 true；“写 T5 单测。” 为 false；问号在中段的长答复为 false。
    - ⓓ `OpenPlanSteps`：无计划为空；5 步 2 完成 1 进行中返回 3 项且顺序同计划；计划 JSON 损坏返回空。
- 反向验证：RV1 改 personal 文案一个字，ⓐ与 `TestNudgeAfterTurnPromptText` 都失败。
- 完成标准：用例通过，cli 现有测试不改即过，基线输出与 RV1 记录在提交说明。
- 依赖：无。

### T2 `:go`、`:nudge hint|off`、配置与提示行（D1、D3、D4，D2 的非 auto 部分）

- 文件：`internal/chat/chat_go.go`（新）、`chat_go_test.go`（新）、`chat_nudge.go`、`chat_turn.go`、`chat.go`、`steering.go`、`chat_usage.go`、`chat_usage_test.go`、`chat_rewind.go`、`chat_undo.go`；`internal/config/agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go`；i18n `{en,zh}/{cmd,status}.ini`。
- 动作：
  - 配置：
    - `func ReadNudgeChatSetting() (string, error)`：未设返回 `"hint"`；接受 `hint`、`auto`（忽略大小写与首尾空白）；其他值返回 `"hint"` 与错误 `agents.nudge_chat must be hint or auto, got %q`。
    - 注册表加 `{Pattern: "agents.nudge_chat", Type: ConfigTypeString, Writable: true, Reader: "agents"}`；readers 的 `agents.*` case 加该键；`dispatchConfigReader` 的 `"agents"` 分支在 `ReadAgentSettings` 之后再调 `ReadNudgeChatSetting`，使 `suga config set agents.nudge_chat bad` 在写入前报错。
    - `settings_protected_test.go` 分类表加 `"agents.nudge_chat": "tool_pref"`。
  - chatState 加一个字段 `nudge nudgeState`（类型在 `chat_go.go`）：
    - `mode atomic.Int32`（`nudgeModeHint|Auto|Off`）与 `modeSource atomic.Int32`（配置 / 本会话）——回合中的 `:nudge` 在输入 goroutine 改它。
    - `last []personal.NudgeFinding`：上一回合证据，只在主 goroutine 读写。
    - `note string`：`:go 文字` 的附注，下一回合的 `runOneTurn` 取走。
    - `nextPush bool`、`chainKeyboard bool`、`pushed map[string]int`：T3 使用，T2 先建好并由 `:go` 写入。
  - 启动：`chat.go` 只加一行 `state.initNudgeMode()`（`chat_go.go`）：读 `ReadNudgeChatSetting`，出错时 `render.Notice` 报一次，模式取 hint。
  - 记录集中：`func (s *chatState) recordNudge(pushed, hinted []personal.NudgeFinding)`——对 `pushed` 逐条 `RecordNudge(…Pushed…)` 并按 `NudgePushBucket` 计数，对 `hinted` 逐条记 `Hinted`。`goTurn`、`nudgeCheck`、T3 的出口只调它。
  - `nudgeHint` 改为 `nudgeCheck(result) (push []personal.NudgeFinding)`（T2 中恒返回 nil）：
    - mode=off 时直接返回（不取证据、不写 trace、不显示）。
    - 取 `NudgeFindings`，存入 `s.nudge.last`；hint 模式 `recordNudge(nil, findings)`，显示 `⚠ <证据> · :go 让模型继续`（i18n `status.nudge.hint_go`，中英各一条）。
    - 显示清洗：提示行只显示证据；每条证据先 `termtext.Clean` 再 `truncateRunes(…, 117)`（总长 ≤120），用“；”连接（`nudgeHintText` 改为做这两步）。规则名不显示。
  - 证据失效：`runOneTurn` 开头清空 `s.nudge.last`；`chat.go` 的 `:compact` case、`runRewind`、`runUndo` 成功路径各调一次 `s.clearNudgeEvidence()`。
  - `localSystemContext(local, note, hook string)`：`appendContext(appendContext(local, note), hook)`；`runOneTurn` 取走 `s.nudge.note`。
  - `:go`（`isGoCommand`：`line == ":go" || strings.HasPrefix(line, ":go ")`）：
    - 主循环加一个 case：`line, injected, ok = state.goTurn(arg)`，`ok` 时落到下面的 `runTurn`（`in.images` 为 nil），否则 `continue`。
    - `goTurn` 按设计 D1 表：
      - 不带文字、有证据：line=`personal.NudgePrompt(last)`，injected=true；`recordNudge(last, nil)`；`chainKeyboard=true`，计数不清零；`nextPush=true`。
      - 不带文字、无证据、有未完成步骤：line=`[继续] 计划还有 N 步未完成：` + 每步一行 `- <步骤>` + `请继续完成，或说明为什么不需要继续。`，injected=true；`recordNudge` 一条 rule=`go-plan`、kind=`plan_open`、证据为“计划还有 N 项未完成”；链与 `nextPush` 同上。
      - 两者都没有：显示 `status.go.nothing`，不开回合。
      - 带文字：line=原文，injected=false；有步骤或证据时 `s.nudge.note = "[suga 附] 计划未完成：…；上一回合收工检查：…"`（各最多 8 项，每项 `truncateRunes(…, 117)`，总长 ≤120）；不写 trace。
    - `agents.nudge off` 时 `NudgeFindings` 为空，自然只走计划分支。
  - `:nudge`（`isNudgeCommand`）：
    - `func nudgeArgError(line string) string`：参数只能为空或 `hint|auto|off`（`-h` 由 `commandUsageReply` 处理），否则返回用法文本。主循环与回合中都先调它，非空只显示、不改模式。
    - `s.runNudgeCommand(line)`：不带参数显示 `当前：<模式>（<来源>）`；`hint|auto|off` 改模式并显示。`agents.nudge off` 时 `:nudge auto` 显示 `status.nudge.config_off`，不生效。
  - `steering.go` 的 `insert`：`isGoCommand` 并入 `:209` 那组退回输入行（提示 `status.go.busy`：“回合结束后再发 :go”）；`isNudgeCommand` 放在 `:queue` 分支旁边就地执行。
  - 命令表：`{Names: [":go"], TakesArgs: true, Options: ["-h"]}`、`{Names: [":nudge"], TakesArgs: true, Options: ["auto","hint","off","-h"]}`，摘要与用法写进 `cmd.ini`（用法含 `:go 批准实施`、`:go 继续`）；`chat_usage_test.go` 的命令清单期望同步。
  - 注释同步：`chat_nudge.go:10`、`chat_turn.go:386` 的“chat 绝不自动开回合”改为“默认只提示；`:go` 或 `:nudge auto` 时推回”。
- 验证：`go test -race ./internal/chat ./internal/config -run 'TestGo|TestNudgeCommand|TestNudgeArg|TestNudgeCheck|TestNudgeHintText|TestLocalSystemContext|TestReadNudgeChatSetting|TestChatCommand|TestSettings|TestProtected|TestConfigSet' -count=1`：
  - ⓔ `goTurn` 四种情形：逐字断言 line、injected、`nextPush`；带文字时 line 等于原文、`note` 含步骤与证据；附注截断（9 项只留 8 项，200 rune 的项总长 ≤120 且以 `...` 结尾）。
  - ⓕ 证据失效：新回合开始、`:compact`、`:rewind`、`:undo` 后 `:go` 走计划分支或“没有可继续的内容”。
  - ⓖ `localSystemContext` 三段同时出现，顺序为 `!!` 结果、附注、hook。
  - ⓗ `:nudge` 显示（来源配置/本会话）；`nudgeArgError` 对 `foo` 非空、模式不变；`agents.nudge off` 时 auto 不生效。
  - ⓘ off 模式：真实 Runner + 假 provider 跑一个命中 plan_open 的回合，trace 无 `nudge` 事件、渲染无提示行。
  - ⓙ 回合中 `insert(":go")` 退回输入行、`Steer` 未收到；`insert(":nudge hint")` 改模式、`Steer` 未收到；`insert(":nudge foo")` 模式不变。
  - ⓚ `ReadNudgeChatSetting`：未设、`auto`、` AUTO `、非法值；`config set agents.nudge_chat bad` 报错且配置文件不变；分类表测试通过。
  - ⓝ 证据含 `\x1b[31m` 与 200 rune 时，提示行无控制序列、单条 ≤120 rune。
  - 命令表、`:help`、补全的既有用例更新后通过。
- 反向验证：RV2 附注拼回 `Prompt`，ⓔ失败；RV3 off 仍写 trace，ⓘ失败；RV4 回合中 `:nudge` 改回作为插话，ⓙ失败；RV13 去掉 `termtext.Clean`，ⓝ失败。
- 完成标准：用例通过；RV2–RV4、RV13 记录在提交说明；`chat.go` ≤1000 行。
- 依赖：T1。

### T3 auto 推回（D2）【核心】

- 文件：`internal/chat/chat_go.go`、`chat_go_test.go`、`chat_nudge.go`、`chat_turn.go`、`followup.go`。
- 动作：
  - 不改 `runTurn`/`runOneTurn` 签名。`steerTurn` 加字段 `push bool`；`runTurn` 在下一轮前若 `next.push` 则置 `s.nudge.nextPush = true`。
  - `runOneTurn` 开头：`push := s.nudge.nextPush; s.nudge.nextPush = false`。
    - `push` 时不调用 `takeHeldSessionMessages` / `takeHeldSessionMessageIDs`（留给用户的下一回合）。
    - 链状态：`!injected && !push` → `chainKeyboard=true`、`pushed` 清空；`injected && !push` → `chainKeyboard=false`；`push` → 不变。`:go` 不带文字已由 `goTurn` 设好链并置 `nextPush`。
    - 推回回合的 Hops：键盘链的回合 Hops 恒为 0（`turnHops` 只由 session 消息设置），推回回合沿用 `s.turnHops` 的现有重置即为 0，与被续跑回合相同，`steerTurn` 不加 `hops`。
  - 判定（纯函数）：

    ```go
    type autoPushInput struct {
        mode          nudgeMode
        keyboardChain bool
        asks          bool // personal.NudgeAsks(result.Output)
        hasBacks      bool // 有插话留下的回合
        hasFollowUp   bool // Tab 队列非空
        findings      []personal.NudgeFinding // 已是正常完成回合的证据；agents.nudge off 时为空
        pushed        map[string]int
    }
    func decideAutoPush(in autoPushInput) []personal.NudgeFinding // 空：不推
    ```

    mode=auto、键盘链、非问句、无插话、无排队时返回 `personal.NudgePushes(findings, pushed, false)`，否则空。
  - `nudgeCheck` 的 auto 分支（只在正常完成的分支里被调用，`chat_turn.go:378-391`）：算出 `push := decideAutoPush(…)`；`push` 非空时返回 `push` 与本回合全部证据，此处不显示、不写 trace；`push` 为空时按 hint 记录与显示（到上限后照常显示 hint）。`hasBacks` 由调用处传入（`backs` 已在其前算出）；`hasFollowUp` 新增只读方法 `s.hasFollowUp()`（`followup.go`）。
  - `runOneTurn` 用局部变量 `push` 接住 `nudgeCheck` 的返回值；失败、yielded、取消的分支不调用它，`push` 保持 nil。
  - 出口：在 `turnEnd.exited` 判断之后、`len(backs)==0` 返回之前，若 `len(push) > 0 && len(backs) == 0 && completed && !cancelled`：
    - 显示 `⚠ <证据> · 自动继续（:nudge hint 可关闭）`（i18n `status.nudge.auto`，证据清洗同 T2），再 `s.recordNudge(push, rest)`，`rest` 为本回合其余证据（只推一部分时，其余记 hinted）；
    - `s.interruptStopWait()`：有等待型 Stop 时打断，回复进入 `s.lostReply`，下一回合开头已有逻辑并入 `pendingContext`；开了 `hooks.stop_background` 时 `s.waiting` 为 nil，不打断——推回回合结束时它自己的 Stop 会结束上一回合仍在跑的后台 Stop（`stop_background.go:36`），与用户立刻输入下一条相同；
    - 返回 `&steerTurn{line: personal.NudgePrompt(push), injected: true, push: true}`。
  - 出口门控不通过而 `push` 非空（回合内第二次 Ctrl-C 退出、取消竞态、有插话留下的回合）：这些证据 `recordNudge(nil, all)` 记 hinted 并显示 hint 行，不显示“自动继续”。
  - `interruptStopWait()` 抽自 `chat_turn.go:432-435`，该处与 `followup.go:122-125` 改用它（逻辑等价）；`chat.go:562` 的退出变体不动。
  - 注释写明链只对键盘起点生效的理由（设计安全第 2 条）。
- 验证：`go test -race ./internal/chat -run 'TestDecideAutoPush|TestRunTurnAutoPush|TestSteer|TestFollowUp|TestChatHooks|TestDelivery|TestSessionMessage' -count=1`：
  - ⓛ `decideAutoPush` 表驱动：mode≠auto、非键盘链、问句、有插话、有 Tab 排队、超上限，各自为空；全部满足时非空。
  - ⓜ 用 `steering_test.go` 的 harness（真实 Runner + 脚本化假 provider）驱动 `runTurn`：
    - 键盘回合以 promise 句式结束 → 自动推 2 次后只提示；假 provider 收到的推回请求等于 `NudgePrompt`，trace 有 2 条 `pushed`。
    - 推回回合不清零计数（推回回合本身命中 promise 也只累计到上限）。
    - 投递开的回合（injected=true）命中 → 不推，只提示。
    - 推回回合的 `Hops` 为 0。
    - 存在扣下的 session 消息时，推回回合的请求不含它们，之后的键盘回合含。
    - 等待型 Stop（假 hooks，`StartStop` 返回可打断的等待，`Interrupt` 返回“hook 回复”）：推回回合的请求含“hook 回复”，等待被打断一次。
    - 后台 Stop（`hooks.stop_background` 开）：推回照常发生，不调用 `Interrupt`。
    - 推回回合 provider 返回错误：不再推，trace 的 `pushed` 不增加。
    - 推回回合被取消（cancel turn ctx）：不再推。
    - 正常完成但出口前 `turnEnd.exited`：屏幕无“自动继续”，trace 记 `hinted`。
    - 不带文字 `:go` 之后的回合命中 promise → 只能再自动推 1 次（`:go` 已用 1 次）。
  - 插话、排队、hook 的既有用例不改即过（`interruptStopWait` 抽取等价）。
- 反向验证：RV5 去掉问句不推，ⓛ失败；RV6 去掉“只续跑键盘链”，ⓛ与ⓜ投递子用例失败；RV7 推回时不打断 Stop 等待，ⓜ等待型 Stop 子用例失败；RV8 去掉排队优先，ⓛ失败；RV12 出口去掉 `completed && !cancelled`（并把 `push` 改回跨回合字段），ⓜ失败子用例失败。
- 完成标准：用例通过；RV5–RV8、RV12 记录在提交说明。
- 依赖：T2。

### T4 ptye2e 与文档（设计“端到端”）

- 文件：`test/ptye2e/chat_nudge_test.go`（新增 `TestChatGoNudge`）、`fakellm_test.go`（只追加脚本能力：按请求内容选回复、统计以 `[收工检查]` 开头的请求数、可延迟回复）；文档见“范围”。
- 动作：
  - 假模型：回合 1 建计划（3 步 1 完成），答复以 promise 句式“接下来我去写 T5 单测。”结束（命中 promise 与 plan_open）；收到 `[收工检查]` 请求时按场景脚本回复。每个子场景独立 chat 进程。
  - 同步点（memory `suga-ptye2e-wait-pitfall`）：普通回合用 `waitTurnEnd`；auto 链等假模型的 `[收工检查]` 计数到 n，再等屏幕状态行出现第 n+1 次；不用 `expect("❯")`。
    - ① hint 行含 `:go`（屏幕模型）。
    - ② `:go` 后 `[收工检查]` 计数为 1；`suga inspect trace --json` 有 `nudge` 事件 `action=pushed`。
    - ③ `:go 批准实施`：`suga inspect timeline <id> --json` 中最后一个 request 节点文本等于“批准实施”；假模型该次请求里附注是独立的 user 消息，以 `[suga 附]` 开头。
    - ④ 新会话无计划、无证据：`:go` 显示“没有可继续的内容”，假模型请求数不变。
    - ⑤ `:nudge auto` 后：推回回合继续以 promise 结束，`[收工检查]` 计数停在 2（第 1 次同时推 promise 与 plan_open，第 2 次只剩 promise），之后只显示 hint；trace 的 `pushed` 为 3 条（2+1）。
    - ⑥ `:nudge off`：不显示 hint，trace 无 `nudge` 事件。
    - ⑦ auto 下第 1 个推回回合（延迟回复）中输入 `:nudge hint`：假模型从未收到这一行；回合结束后 `[收工检查]` 计数保持 1（不再推），trace 的 `pushed` 为 2 条。另一进程中回合进行时输入 `:go`：屏幕出现“回合结束后再发”，回合结束后输入行仍是 `:go`。
    - ⑧ auto 下第 1 个推回回合（延迟回复）中 Ctrl-C：`[收工检查]` 计数保持 1，trace 的 `pushed` 为 2 条（第 1 次推回的两条证据）。
  - 文档：
    - README.md `:76` 的 chat 句改为“chat 默认显示灰色 `⚠ … · :go` 提示；`:go` 推回一次，`:nudge auto`（或 `agents.nudge_chat: auto`）在键盘发起的回合链上像 run 一样自动推回”；`:83` 本地命令列表加 `:go`、`:nudge`；`:88` 插话说明加“`:nudge` 回合中就地生效，`:go` 退回输入行”；`:119` 加 `agents.nudge_chat`。
    - README.zh-CN.md `:91/:93` 同 `:83/:88`。
    - `skills/suga-guide/references/chat.md` 收工提示一节改写（不再写“只提示不推回”），命令表加两项；`config.md:167` 同步 chat 行为，配置表加 `agents.nudge_chat`。
    - CHANGELOG「未发布」追加。
- 验证：`go test -tags ptye2e ./test/ptye2e -run 'TestChatGoNudge|TestChatNudge' -count=1`；`go test -race ./skills/... ./internal/... -run 'Guide|Skill' -count=1`（如有校验 guide 的用例）。
- 反向验证：RV2b 附注拼回 `Prompt`，③失败；RV3b off 仍写 trace，⑥失败；RV9 auto 去掉次数上限，⑤失败；RV10 `push` 改回跨回合字段且出口不查完成状态（取消的推回回合留下旧证据再推），⑧失败；RV11 回合中 `:nudge` 作为插话，⑦失败。
- 完成标准：场景通过；RV2b、RV3b、RV9–RV11 记录在提交说明；文档只在「未发布」内追加 CHANGELOG。
- 依赖：T3。

### T5 rebase、全量验证、真实 provider、合并与清理（我执行）

- 文件：不改代码。主机脚本与合并说明放 `tmp/suga-gonudge/`。
- 动作：
  - main 有新提交时，主机 job 在 worktree 内 `git rebase main`，之后重跑全量。
  - 容器内 worktree 根：`TMPDIR=/tmp/sgotmp/gonudge go test -race ./...`；`go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...`；`make smoke-go`。
  - 主机 Windows（gofer exec job，只写 `tmp/`）：worktree 根 `go test ./...` 与 `make smoke-go`。
  - 复核反向验证：抽查提交说明，亲自重跑 RV1、RV6、RV12。
  - 真实 provider：主机伪终端 job 用 worktree 构建的二进制跑 chat：第 1 回合让模型建 3 步计划只做第 1 步后停下，随后输入 `:go`；trace 应有 `pushed`，且推回回合有工具调用。做不到时写 UNVERIFIED_REAL_ENV。同时记该回合缓存命中率（memory `suga-cache-hit-focus`）。
  - 合并前核对（fail-closed）：主机 job 确认 `branch --show-current` 为 `main`、`status --short` 为空并记录 HEAD；直接执行 `git -C inhere-tools/suga merge --no-ff -F <合并说明的主机绝对路径> feat/chat-go-nudge`，保留完整输出；`merge-base --is-ancestor` 退出码须为 0；核对 CHANGELOG 新条目在「未发布」内。
  - 合并后：issue `suga-cx70` 评论附验证结果与命中率，随 tracker 一起提交；主机 job `git worktree remove --force .worktrees/gonudge` 与 `git branch -d feat/chat-go-nudge`，再 `worktree list` 核对。
- 完成标准：全部通过、合并到本地 main 并清理；issue 评论已提交。
- 依赖：T4。

## 回滚与恢复

- 每个任务至少一个提交且 `go build ./...` 通过，各任务提交即恢复点；合并前所有改动只在 worktree 分支。
- 合并后回滚：revert 合并提交；`agents.nudge_chat` 删除后成为未知键，CHANGELOG 写明。
- 风险：
  - 最大风险：auto 形成无人值守的循环或续跑外部来源的回合。由键盘链、次数上限、问句不推、出口要求正常完成兜住（ⓛⓜ、RV6、RV9、RV12），T5 亲自重跑 RV6、RV12。
  - run 推回文案漂移：基线用例、golden ⓐ 与 RV1。
  - 插话与排队路径被 `interruptStopWait` 抽取改坏：既有插话、排队、hook 用例不改即过。
  - 缓存：推回回合是普通追加的 user 消息，前缀不变；附注是本回合 `SystemContext`，与 hook 上下文同一通道，不改前缀。
  - 主线并发：其他会话会在 main 提交 tracker，T5 rebase 后跑全量。
- 设计 0.3 未复核修订的落点：

  | 0.3 修订 | 任务 | 验证 |
  |---|---|---|
  | SF10 有 Stop hook 仍推回、打断等待并入回复 | T3 | ⓜ 等待型 / 后台 Stop 子用例、RV7 |
  | SF11 不带文字 `:go` 计为键盘起点一次推回 | T2、T3 | ⓔ `nextPush`、ⓜ `:go` 子用例 |
  | SF12 推回回合不取扣下的 session 消息 | T3 | ⓜ 扣下消息子用例 |
  | SF13 模式原子值、回合中参数校验 | T2 | ⓗⓙ、RV4 |
  | SF14 附注位置 | T2 | ⓖ |
  | SF15、SG7 规则名清洗只在显示处 | T1、T2 | 基线用例与 ⓐ（推回文字不变）、ⓝ、RV13 |
  | SG8 ⑦⑧ 反向验证 | T4 | RV10、RV11 |

## 人工 Gate

1. 计划批准（评审后）并确认执行者：T1–T4 sonnet 子 agent（容器），T5 我执行。批准时披露：设计 0.3 的修订未复核；计划评审轮次、行数与 ledger 状态；计划 0.3 的修订未复核。并请你逐项认可计划对设计 0.3 的细化：
   - 后台 Stop（`hooks.stop_background`）：没有可打断的等待，推回照常；推回回合的 Stop 会结束上一回合仍在运行的后台 Stop（`stop_background.go:36-37`），与你立刻输入下一条相同。设计没有覆盖这一点。
   - 安全 2a：chat 提示行只显示证据，清洗落在证据上（`termtext.Clean` + 总长 ≤120 rune）；设计说的“规则名截到 40 rune”在 chat 没有显示点。
   - Hops：键盘链上恒为 0，推回回合不另带深度，与设计的“继承”等价。
   - 同步面扩到内置 guide 与 README 命令列表（设计 D5 漏列）。

   第 2 轮若仍有 `CORE_BLOCKING`：按规则交你三选一——再评一轮（记入 ledger `continuation_approvals`）、scope-reset、接受风险（ledger 置 `RISK_ACCEPTED` 并列出被接受的 ID）。本计划第 2 轮两轴 PASS，未触发。
2. 执行请求：由你指示开始实施，覆盖建 worktree 分支 `feat/chat-go-nudge`、rebase、合并到本地 main 与清理，不含 push。
3. 外部动作 Gate：push、tag、发版、安装均需你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D5（共用代码、golden、别名、同步面） | T1、T2、T4 | 基线用例、ⓐ–ⓓ + RV1；cli 测试不改即过；文档同步面 |
| D1（`:go` 四情形、附注、证据失效、回合中退回、trace） | T2 | ⓔⓕⓖⓙ + RV2；ptye2e ②③④⑦ + RV2b |
| D2 非 auto（`:nudge` 显示、hint、off、就地执行、原子模式、off 优先） | T2 | ⓗⓘⓙ + RV3、RV4；ptye2e ⑥⑦ + RV3b |
| D2 auto（键盘链、跳过条件、问句、上限、续跑出口、排队优先、Stop 打断、Hops、不取扣下消息、Ctrl-C） | T3 | ⓛⓜ + RV5–RV8、RV12；ptye2e ⑤⑧ + RV9、RV10 |
| D3（`agents.nudge_chat`） | T2 | ⓚ |
| D4（提示行）与安全 2a 显示清洗 | T2 | ptye2e ①、ⓝ + RV13 |
| 端到端与真实 provider | T4、T5 | `TestChatGoNudge`；T5 真实一次 |
| 全量（`-race`、staticcheck、smoke、Windows）与合并 | T5 | 全量命令、`merge-base --is-ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T5 完成标准全部满足，合并到本地 main 并清理；issue `suga-cx70` 评论附验证结果后关闭；gofer plan 的 todo 全部 done，plan 置为 done。
- 进入 `COMPLETE` 时写一份不超过 8 行的完成总结（主旨、状态、自主决策、提交数与区间、耗时、剩余项）。
- 剩余：发版与推送待你授权；`suga-anus`（不依赖措辞的中断识别）合并后另出设计；回合中 Tab 排队的 `:` 命令（PSF15）（`suga-pdtx`）与 `agents.nudge` 写入前校验（`suga-tyab`）已另开 issue。

批准记录：2026-11-30 用户原话“批准，先修 n03u，再开始实施”，回应包含计划 0.3 未复核修订、对设计 0.3 的四处细化（后台 Stop、显示清洗落在证据、Hops 恒 0、同步面扩充）、执行分工与仪式成本的批准请求。执行者：T1–T4 sonnet 子 agent（容器），T5 监督会话。授权本地实施、合并到本地 main 与清理；push、发版另行授权。实施前先在 main 修 `suga-n03u`（unverified_write 忽略文档路径），worktree 基线取修完后的 main HEAD。

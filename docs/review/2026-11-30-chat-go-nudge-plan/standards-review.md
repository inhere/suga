<!-- template_id: review; template_version: 1.2.0 -->
# chat `:go` 与 `:nudge` 实施计划 评审（Standards/Governance 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `a3225c6a`；subject `docs/plans/2026-11-30-chat-go-nudge-plan.md`（issue `suga-cx70`）
- 修订版本: Draft 0.1（301 行）；消费设计 `docs/design/2026-11-30-chat-go-nudge-design.md` Draft 0.3（提交 `e3cfd3b1`，批准时 0.3 修订未复核）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与设计、计划撰写或修订）
- 日期: 2026-11-30
- 排除项: Spec/Executability 轴（另一位评审者负责，本报告未读该轴报告）；设计决策 D1–D5 本身（已批准）；任务步骤的可执行性细节（签名是否足够、断言写法是否唯一）

## 输入与方法

- 规范：`idevstd load --delivery semantic --accept-delta --task review --agent claude --consumer-mode --thinking-mode rigorous --workspace <suga>`，结果 BOUND、FULL、17 个资源，`payload_sha256` 核对一致（WP 根下 `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`，runtime 1.4.1）。写报告前 `idevstd resolve --response verify` 返回 `UNCHANGED`、`inputs_unchanged=true`。review 任务只加载 review 合同，另以只读方式读了同一 runtime 的 `plan-contract.md`，用于核对计划必需内容与 characterization 要求。仓库规范为 `AGENTS.md`。
- 读取范围：计划 0.1 全文；设计 0.3 全文；设计评审 `docs/review/2026-11-30-chat-go-nudge/standards-review.md` 全文与 `review-ledger.json` 的状态字段；先例 `docs/review/2026-11-30-session-timeline-plan/standards-review.md` 全文、`docs/plans/2026-11-30-session-timeline-plan.md` 的相关段落（staticcheck、worktree、合并）。
- 对照代码核对（HEAD 即 `a3225c6a`，该提交只改文档）：
  - `internal/cli/nudge.go` 全文、`internal/cli/nudge_test.go:24-75/186-193`
  - `internal/personal/nudge.go:17-21/137/177/191/200-237/290-295`、`segment_handoff.go:134`
  - `internal/chat/chat_nudge.go` 全文、`chat_turn.go:27/129-132/140-202/226-227/276/332/375-438`、`steering.go:200-225`、`chat_usage.go:36-50/348`、`chat.go:640-712/894`、`chat_rewind.go:181`、`render.go:828`、`followup.go:115`、`session_message.go:42/52`
  - `internal/config/agents.go:30-34`、`settings_registry.go:200`、`settings_registry_readers.go:310-316`、`internal/personal/store/types.go:125-136`、`internal/output/termtext/termtext.go:92`
  - `.runTurn(` 与 `.runOneTurn(` 的全部调用点
  - 被改文件行数（GR104）
  - 同步面 grep：`README.md`、`README.zh-CN.md`、`CHANGELOG.md`、`docs/usage/`、`skills/suga-guide/`、`internal/` 中的“chat only / never starts a turn / 只提示 / 收工”
  - `.gitignore`、`git worktree list`
- 运行：`validate_document.py --kind plan <subject>` 结果 `ok:true, errors:[]`。日志在 WP 的 `tmp/idev-std/`。没有运行 Go 测试。

## 验收标准

| 规则 | 结果 |
|---|---|
| 计划模板与必需章节（plan 模板 1.3.1、plan-contract） | 已核对：首行模板标识保留；状态 `Draft 0.1`；修订记录、思考与范围声明（RIGOROUS、核心目标、scope freeze、扩围策略、review budget、停止条件）、目标与完成定义、范围/排除/授权、输入与批准证据、Capability Discovery 三个固定小节、前置检查与 fail-closed、波次、任务、回滚、人工 Gate、可追溯性、完成 Gate 与完成总结都在；`host_or_non_offline_action=REQUIRED` 恰好一个；validator `ok:true` |
| Capability Discovery 属实 | 基本属实：CAP-01（`cli/nudge.go:83/101/110`、常量 `:19-27`）、CAP-02（`:205`、`:290`）、CAP-04（`:177`、`:191`）、CAP-05（`runTurn` `:155`，`steerTurn` 实为 `:186`）、CAP-06（`:430-433`）、CAP-07（`steering.go:209/217`）、CAP-08（`chat_usage.go:41`）、CAP-09（`:147`）、CAP-10（`agents.go:33`、`:200`、`:310`）都对得上；`chatState` 在 `chat_turn.go:27`，T2 已把该文件列入；`takeHeldSessionMessages(IDs)` 存在（`session_message.go:42/52`）。CAP-03 与 CAP-11 的引用不精确，见 PS6 |
| 分层（`pkg/agentcore` 不依赖 `internal/*`） | 已核对：只改 `internal/*` 与 `test/ptye2e`；`internal/personal` 新文件只用 `fmt`/`strings` 与本包类型；`internal/cli` 原本就引用 `internal/personal`；不触及 `pkg/agentcore/layering_test.go`，T5 全量 `go test ./...` 覆盖它 |
| 包归属与重复实现（SR1403/SR1405） | 部分：推回文案、上限、分桶移到 personal，cli 只留常量别名与调用，同一逻辑只有一份；auto 复用 `runTurn` 续跑出口，不另写循环；`interruptStopWait` 让 Stop 打断只有一份。但 chat 内“记 `pushed` 事件 + 按分桶计数”分散在三处，见 PS5 |
| GR104 单文件 ≤1000 行 | 已核对：`chat.go` 945（只加两条 case 与一行清证据，计划已把它列入 T2 完成标准）、`settings_registry.go` 790、`fakellm_test.go` 746（只追加）、`settings_registry_readers.go` 645，其余被改文件都在 460 行以下 |
| GR107/GR108/GR110 | 不适用：不新增 CLI 入口与装配；`suga config set` 已有经真实分发的测试 |
| GR109 | 已核对：`ReadNudgeChatSetting` 出错时 `render.Notice` 报一次；trace 写入沿用 `RecordNudge`（best-effort，现状如此） |
| 注释规范（AGENTS.md） | 已核对：要求写明“链只对键盘起点生效”的理由；四处“chat 只提示”的注释（`chat_nudge.go:10`、`chat_turn.go:386`、`personal/nudge.go:21`、`store/types.go:130-132`）都已列入，grep 结果与之一致；任务书禁止删注释 |
| 测试规范（SR2002、AGENTS.md） | 已核对：任务书约束（L97）写明 `goutil/x/assert` 与 `t.Run`；ptye2e 场景 ①–⑧ 加入 `make smoke-go`，每个场景有反向验证 RV1–RV11，写法要求可编译、无 `[build failed]` |
| characterization（run 行为不变） | 部分：golden 期望值先从移动前 `nudgePrompt` 跑出再移动代码，方向正确；但没有满足 plan-contract 的基线回放要求，见 PS2；chat 插话路径“既有用例不改即过”的等价证据与 T3 的签名改动冲突，见 PS1 |
| 授权与 Gate | 已核对：人工 Gate 为计划批准、执行请求、外部动作 Gate 三项，符合 plan-contract 的最小集合；push、tag、发版、安装另行逐项批准；主机动作（worktree、合并、Windows 测试、真实 provider）已在 `host_or_non_offline_action=REQUIRED` 下列出。T5 用主机现有 provider 配置，不新建、不复制、不输出密钥，不构成“真实 Secret 动作”。非离线动作清单漏了一项，见 PS8 |
| worktree 与 git 纪律 | 部分：`.worktrees/gonudge` 符合 AGENTS.md，`.worktrees/` 已被 `.gitignore` 忽略；主机建、容器内不 add/prune；`GIT_DIR` 单条前缀、不 export、不与测试同条命令；只暂存本任务文件、禁 stash/reset；合并用 `merge -F <主机绝对路径>` 并核对 `is-ancestor`，均与工作区经验一致。tracker 写入时机与合并前检查冲突、合并后清理未写，见 PS8 |
| review budget 与暴露度（SR1409） | 已核对：暴露度沿用设计的 Full（设计理由引用“公开仓库、已发 tag”；SR1409 规定“发过 tag”本身不构成高暴露，但设计已批准，按 Full 处理只会更保守，本轮不重新定档）；两轴、封顶两轮，符合用户“中等功能评审封顶两轮”的约定。ledger 推迟生成与第 2 轮仍有阻断时的分支未写，见 PS7 |
| 设计 ledger 状态的承接 | 部分：设计 ledger 为 `BLOCKED`（`open_core_blockers: ["SF10"]`），用户按“批准未复核修订”的方式批准了 0.3，计划“输入与批准证据”如实记录；但风险一节没有把未复核修订逐项对到任务与验证，见 PS7 |
| 风险与回滚 | 已核对：每个任务一个以上提交作为恢复点，合并前改动只在 worktree 分支；合并后 revert 合并提交，配置键删除后成为未知键并写进 CHANGELOG；最大风险（无人值守循环）有 ⓛⓜ、RV6、RV9 与 T5 亲自重跑 RV6 |
| SR1301 | 鉴权：不适用。注入：`:go`/`:nudge` 只认键盘输入（投递绕过 `insert` 与主循环命令分支，`chat.go` 的 `case injected` 在前），已核对；工作区规则文件的内容会显示到终端，清洗的对象与验证缺失，见 PS4。秘密：T5 输出只写 `tmp/`，真实 provider 用主机已有配置，已核对。入参校验：`agents.nudge_chat` 在 reader 校验，`:nudge` 参数主循环与回合中都校验，已核对。资源归属：不适用 |
| 文档同步面 | 部分：README.md:76/:119、CHANGELOG「未发布」、四处注释已列；内置 skill `suga-guide` 与 README 的本地命令列表漏列，见 PS3 |
| 仪式与改动成比例 | 已核对：计划 301 行，对应约 20 个源文件与测试的中等功能；设计阶段两轮两轴（报告约 500 行）已经偏重，本计划评审仍在“两轴、封顶两轮”内。本轮所有发现都是 `CORE_CORRECTIVE`，按 SR1406 不单独触发新轮次 |
| 公开仓库 | 已核对：计划全文没有邮箱、盘符路径、`/d/work` 或用户目录；`my-tools-dev` 作为 gofer project key 是本仓库计划的既有写法 |

## 发现

### PS1 [MEDIUM] T3 的签名改动波及的文件不在任务清单里，与“只改本任务文件”和“既有用例不改即过”冲突

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - T3（L190、L194）给 `runOneTurn` 与 `runTurn` 各加参数 `push bool`，要求“所有调用点同步”，并在主循环调用 `runTurn(line, true, nil, true)`。T3 的文件清单（L188）只有 `chat_go.go`、`chat_go_test.go`、`chat_turn.go`。
  - 实际调用点：`chat.go:709`；测试 `chat_delivery_test.go:104/125/138/198`、`delivery_images_test.go:140`、`session_message_test.go:142`、`steering_test.go:139`，共 7 处测试调用，分布在 4 个测试文件。
  - L97 的任务书约束是“只改本任务文件”。L230 写“插话路径的既有用例（`steering_test.go`、`chat_hooks_test.go`）不改即过（`interruptStopWait` 抽取等价）”，而 `steering_test.go:139` 必然要改签名。
- 同类穷尽:
  - T3 的 `s.hasFollowUp()` 写明新增在 `followup.go`（L213），但 `followup.go` 既不在 T3 文件清单，也不在“范围”（L33-39）。
  - T2 写“命令表、`:help`、补全的既有用例更新后通过”（L181），对应的 `internal/chat/chat_usage_test.go`（`:19/31/68/93` 遍历 `chatCommandSpecs`）不在 T2 文件清单。
  - 其余任务的文件清单与动作一致。
- 影响: 子 agent 照任务书执行时，要么违反“只改本任务文件”，要么停在 fail-closed。若改了测试，`interruptStopWait` 抽取等价的证据就不再是“不改即过”，审查者也无法区分机械改签名和改断言。不影响用户可见结果。
- 建议: 二选一。
  - ① 不改 `runTurn` 的签名：新增 `runPushTurn(line string)` 或在 `steerTurn` 上带 `push`，首回合经一个内部入口进入，现有调用点和测试都不动。这样 L230 的“不改即过”仍然成立，更符合最小改动。
  - ② 保留改签名：T3 文件清单补上 `chat.go` 与上面 4 个测试文件，写明“只做机械的参数追加（传 `false`），不改断言”；L230 改为“除签名追加外不改即过”，提交说明列出被机械修改的调用点。
  - 两种做法都要把 `followup.go` 加进 T3 与“范围”，把 `chat_usage_test.go` 加进 T2。

### PS2 [MEDIUM] run 等价的 characterization 没有满足基线回放要求，基线取值过程也不留痕

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - plan-contract 要求：验收声称行为等价时，验证须含基线回放；新增 characterization 用例只经由基线已有的入口调用，并在改动前的基线 commit 上通过（如 `git archive <base>` 解到 `tmp/` 后拷入用例运行）；无法回放的用例要列明并给替代证据。
  - 计划的完成定义 1（L23）与 L86 声称 run 推回“逐字不变”，证据是：
    - T1 第 1 步（L119）：在 cli 包写一个临时测试跑出 `nudgePrompt` 的输出，再贴进 personal 的 golden 常量；临时测试不提交，输出也不记录。
    - ⓐ（L131）：断言 `personal.NudgePrompt(F)` 等于 golden，但 `NudgePrompt` 在基线不存在，这条用例无法在基线回放。
    - `cli/nudge_test.go` 不改即过：它的假 runner 丢弃 `RunRequest`（`nudge_test.go:30`），不断言文案，只覆盖次数上限。
  - 设计评审 SG3 续已要求“golden 期望值逐字取自移动前”，计划在取值方向上做到了，但取值动作不可审计。
- 影响: 推回文案（模型可见）的等价只靠一次不留痕的人工拷贝。若子 agent 在第 1 步之前先改了代码，或贴错了常量，golden 与新函数仍会一致，ⓐ 与 RV1 都发现不了。这是本计划唯一的跨宿主等价声明（run 由 gofer job 使用）。
- 建议: 在 cli 包新增一条提交保留的 characterization 用例。
  - 入口用基线已有、移动后仍保留的 `nudgeAfterTurn`；假 runner 记录 `RunRequest.Prompt`；夹具 F 同 L119；断言第一次推回的 `Prompt` 逐字等于常量。
  - T1 第 1 步改为：在基线 `a3225c6a`（或实施时记录的 base）的 `git archive` 副本里先跑通这条用例，把命令和结果写进提交说明，然后才移动代码。
  - personal 的 ⓐ 可以保留为单元测试，或直接复用同一常量。RV1 不变。
  - 若决定不做回放，按合同在计划里写明“无法回放”的理由与替代证据。

### PS3 [MEDIUM] 文档同步面漏了内置 skill `suga-guide` 与 README 的本地命令列表（设计评审 SG6 未穷尽）

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: true`
- 证据:
  - `skills/suga-guide/references/chat.md:135-139`“收工提示”一节写“chat **只提示不推回**……不会自动开新回合”。该 skill 经 `skills/embed.go` 嵌入二进制，`skills/embed_test.go:27-28` 确认它是内置 guide 的一部分，模型回答 suga 用法时会读它。
  - 同文件的本地命令表（`:26-28` 一带列 `:queue` 等）没有 `:go`、`:nudge`。
  - `skills/suga-guide/references/config.md:167` 的 `agents.nudge` 行写“`chat` 只显示一行灰色提示”，配置表也没有 `agents.nudge_chat`。
  - `README.md:83` 的 Local commands 列表、`:88` 的 Steering（回合中哪些命令就地执行、哪些退回），以及 `README.zh-CN.md:91` 的“本地命令”列表、`:93` 的“插话”，都没有列入计划。计划 L39 只写了“README.zh-CN 没有 nudge 段落，不改”。
- 同类穷尽: 对 `README*.md`、`CHANGELOG.md`、`docs/usage/`、`skills/`、`internal/` grep“只提示 / chat only / never starts a turn / 收工 / `:queue`”。
  - 与本功能有关的命中：计划已列的 README.md:76/:119 与四处注释，加上本条列出的 `chat.md:135-139`、`chat.md` 命令表、`config.md:167`、`README.md:83/:88`、`README.zh-CN.md:91/:93`。
  - `docs/usage/gofer-personal-agent.md:233/241` 只谈 run 与事件名，不受影响。
  - `chat_dirs.go:60`、`wiring/*` 的命中与本功能无关。
  - 设计评审 SG6 的穷尽只覆盖了 `internal/` 与 `docs/usage/`，标“上轮未穷尽”。
- 影响: 发版后内置 guide 仍然告诉模型和用户“chat 不会自动开回合”，与 `:nudge auto` 直接矛盾；`:help` 能看到 `:go`，但 README 与 guide 的命令列表里没有。
- 建议: T4 的文件清单与动作补上以下各处。
  - `skills/suga-guide/references/chat.md`：收工提示一节改写，命令表加两行。
  - `skills/suga-guide/references/config.md`：`:167` 改写，并加 `agents.nudge_chat` 行。
  - `README.md:83/:88`。
  - `README.zh-CN.md:91/:93`（加命令与回合中行为，不必补 nudge 段落）。
  - 改动仍只是文档，`skills/embed_test.go` 会照常验证 guide 能加载。
  - `user_visible_effect` 标为 true 的原因是内置 guide 随二进制发布、对用户可见；修正只是文字，作者可以按 SR1409 的比例原则决定是否需要纠正确认轮。

### PS4 [MEDIUM] 安全 2a 的显示清洗对象写得含糊，且没有任何测试或反向验证

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - 设计安全 2a（设计 L200）写“规则名在 chat 显示提示行时经 `termtext.Clean` 并截到 40 rune”，这是对工作区 `.suga/nudge-rules.yaml`（不可信仓库内容）的缓解。
  - 计划 T2（L155）写“证据经 `termtext.Clean`，单条规则名截到 40 rune 的清洗只在显示处做”，清洗对象一会儿是证据、一会儿是规则名。而现行提示行只显示证据（`chat_nudge.go:26-31` 的 `nudgeHintText` 只拼 `Evidence`），规则名并不显示。
  - auto 行（T3 L213）同样显示 `<证据>`，没写是否清洗。
  - 验证 ⓔ–ⓚ、ⓛⓜ、ptye2e ①–⑧ 与 RV1–RV11 都没有针对清洗或截断的断言。
- 同类穷尽: 计划中把外部内容显示到终端的地方有三处，都缺清洗测试：hint 行（T2）、auto 行（T3）、`:nudge` 显示来源（只显示固定文案，不涉及）。发给模型的 `[suga 附]` 附注与 `NudgePrompt` 按设计不清洗，属有意保持与 run 一致。
- 影响: 执行者可能只清洗规则名，而真正显示的证据（含模型写的计划步骤、文件路径）不清洗，使 SR1301 的注入核对在实现中落空，测试也发现不了。现状本来就不清洗证据，所以这不是新引入的漏洞；但这是设计写明的安全缓解，计划没有可验证的落点。
- 建议: T2 写定一处：提示行与 auto 行显示的每条证据（以及规则名，如果要显示）都经 `termtext.Clean`，再按 40 rune 截断，用同一个函数（如 `nudgeDisplayText`）。在 ⓔ 或新增 ⓗ' 加一条断言，夹具为含 ESC 控制序列的证据与超长规则名。补一条反向验证：去掉 `Clean` 调用后该断言失败。

### PS5 [LOW] “记 `pushed` 事件 + 分桶计数”在 chat 里分三处写，容易漂移

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - `goTurn` 中“逐条记 `pushed`……按 `NudgePushBucket` 加一”（L162-163）。
  - `nudgeCheck` 的 auto 分支“对这些证据记 `pushed`”（L213）。
  - `runOneTurn` 末尾“按 `NudgePushBucket` 计数”（L215）。
  - run 侧对应逻辑在同一循环体内一起完成（`cli/nudge.go:59-61`）。
- 同类穷尽: chat 中推回的发起点只有 `goTurn`（键盘）与 auto 两处；auto 把“记事件”和“计数”拆在 `nudgeCheck` 与 `runOneTurn` 末尾两处。
- 影响: 三处各自维护“记录与计数一致”，后续改动只改一处就会让 trace 的 `pushed` 条数与实际推回次数不一致（⑤⑧ 恰好断言 `pushed` 条数）。属于包内重复实现的风险，不影响当前验收。
- 建议: 在 `chat_go.go` 定一个 `s.notePushes(hits []personal.NudgeFinding)`，同时完成 `RecordNudge(…pushed…)` 与分桶计数，由 `goTurn` 与 auto 的推回点（`runOneTurn` 末尾确定要返回 `steerTurn` 的地方）各调用一次。`nudgeCheck` 只负责判定与暂存 `pending`。

### PS6 [LOW] Capability Discovery 两处引用不精确

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - CAP-03（L62）把 `latestPlan` 与 `latestPlanModel` 并列在 `（:226）` 前，读起来两者都在 `personal/nudge.go`；实际 `latestPlan` 是 `(*Runner).latestPlan`，在 `segment_handoff.go:134`。
  - CAP-11（L70）写“`truncateRunes` 同类函数”，没有点名要复用哪一个：chat 包里有 `truncateRunes`（`chat_rewind.go:181`，保留 limit 个 rune 再加 `...`）和 `truncateLine`（`render.go:828`）；personal 包另有一个口径不同的 `truncateRunes`（`transcript.go:168`）。ⓔ 要逐字断言“121 rune 截到 120”，口径直接影响结果。
  - CAP-05 的 `steerTurn` 实际在 `chat_turn.go:186`，差一行，可忽略。
- 同类穷尽: 其余 CAP 行的符号与行号都已逐一核对，见“验收标准”。
- 影响: 执行者可能新写一个截断函数，或用错口径导致 ⓔ 返工；先例计划评审 PS10 出现过同类问题。
- 建议: CAP-03 写成 ``(*Runner).latestPlan`（`segment_handoff.go:134`）、`latestPlanModel`（`nudge.go:226`）``；CAP-11 写明复用 `internal/chat` 的 `truncateRunes`（`chat_rewind.go:181`），并让 ⓔ 的期望值按其口径（120 rune 加 `...`）书写。这些属于 provenance 纠正，按 SR1103 不需要单独递增版本。

### PS7 [LOW] 评审仪式的两处偏离没有声明：ledger 推迟生成、第 2 轮仍有阻断时的分支；设计 ledger 中开放的 SF10 没有在风险一节逐项落到任务

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - L18 写“`review-ledger.json` 在最后一轮后生成”。Review Candidate Loop 规定 Full subject 进行中的 ledger（可以只有 1 轮）每轮随提交。先例计划评审 PS11 指出过同一偏离，要求把它作为偏离写出来，本计划再次出现同类问题，也没有声明。
  - L18“封顶两轮”与 Gate 1（L280）只写披露“轮次、行数与 ledger 状态”，没有写第 2 轮结束仍有 `CORE_BLOCKING` 时，按严谨规划核心合同给用户清单并三选一（再评一轮 / scope-reset / 接受风险）。设计评审 SG9 指出过同类问题，设计在 0.3 中补了，计划没有沿用。
  - 设计 ledger 为 `status: BLOCKED`、`open_core_blockers: ["SF10"]`，0.3 修订（SF10–SF15、SG 收尾）未复核。计划 L50-52 与 Gate 1 如实披露了这一点，但“回滚与恢复/风险”（L271-276）没有逐项写出这些未复核修订分别落在哪个任务、由哪条验证首次检验（例如 SF10 → T3 的 `interruptStopWait`、ⓜ Stop 子用例、RV7；SF12 → ⓜ 扣下消息子用例）。可追溯性表的 D2 auto 行只是隐含覆盖。
- 同类穷尽: 治理仪式相关的问题只有这三点；报告位置、两轴独立、Gate 最小集合都符合规则。
- 影响: 批准者在 Gate 1 看不出 ledger 是事后补写的，也不知道第 2 轮仍阻断时会怎样处理。未复核的设计修订虽然实际在 T3 中有验证，但没有显式对应，人工 Gate 不便核对。不影响实施结果。
- 建议:
  - L18 改为“ledger 每轮随报告提交”；若坚持事后补写，就写明这是对 Review Candidate Loop 的偏离并在 Gate 1 披露。
  - Gate 1 加一句：第 2 轮后仍有开放 `CORE_BLOCKING` 时，列出清单与仪式成本，交用户三选一，用户的决定写入修订记录。
  - 风险一节加一行“设计未复核修订”：逐项写 SF10–SF15 → 任务 → 验证编号。

### PS8 [LOW] git 纪律与非离线动作清单的三处缺口

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 证据:
  - tracker 写入时机：T5 在合并之前“同时看该回合缓存命中率……写进 issue 评论”（L262）。`gofer issue comment` 会改主仓库的 `.gofer/tracker/*.jsonl`，而合并前检查要求主仓库 `status --short` 为空（L263）。照顺序执行会让自己的 fail-closed 拦住合并。另外，计划没有写 tracker 的 jsonl 变化何时、随哪个提交进 main（WP 约定随功能点一起提交）。评审时主仓库已有其他会话留下的 ` M .gofer/tracker/issues.jsonl`，可见这在实践中经常发生。
  - 合并后清理：完成 Gate（L299）没有写删除 worktree 与分支（主机 `git worktree remove` 与 `branch -d`；按工作区经验，容器内不 prune）。先例计划同样没写，属于沿袭的缺口。
  - 非离线动作：T5 的 `go run honnef.co/go/tools/cmd/staticcheck@2026.2.1`（L259）在模块缓存缺失时会从代理下载，没有列进 `host_or_non_offline_action=REQUIRED` 下的清单（L42-46）。
- 同类穷尽: 其余 git 动作（建 worktree、暂存核对、rebase、合并、`is-ancestor`）都已核对，符合工作区经验。
- 影响: T5 可能在合并前检查处意外停下；worktree 残留；非离线清单不完整。均可廉价恢复，不影响用户结果。
- 建议:
  - T5 的 issue 评论与关闭放到合并之后；合并前检查遇到只有 tracker 文件脏的情况，按 Ownership Conflict 停下并报告，不要自己暂存。完成 Gate 写明 tracker 变化单独提交。
  - 完成 Gate 加“主机 job 删除 `.worktrees/gonudge` 与分支 `feat/chat-go-nudge`”。
  - 非离线清单加“staticcheck 模块下载（缓存缺失时）”。

无 `CORE_BLOCKING`。

## 覆盖缺口与限制

- 只读候选 `a3225c6a`；没有运行 Go 测试、ptye2e 或基线回放，PS1 的调用点和 PS3 的同步面以 grep 为准。
- 任务步骤是否足以唯一实现（`goTurn` 返回值、`push` 首回合的链状态、`pending` 的生命周期、auto 与 `turnEnd.exited`/`bgStop` 的交互等）属 Spec/Executability 轴，本报告只看分层、归属、验证完整性与治理。
- 设计 0.3 未复核修订的正确性不在本轴范围；本报告只核对计划是否如实承接（PS7）。
- 用户批准设计 0.3 的原话只能从计划 L51 读到，仓库内没有独立记录可核对。

## 结论

PASS。本轴没有开放的 `CORE_BLOCKING`。新发现 8 项，都是 `CORE_CORRECTIVE`：
- MEDIUM：PS1（T3 改签名的文件归属与“不改即过”）、PS2（characterization 基线回放）、PS3（内置 guide 与 README 命令列表的同步面，`user_visible_effect: true`）、PS4（显示清洗的对象与验证）。
- LOW：PS5（推回记录与计数分散）、PS6（CAP 引用精度）、PS7（ledger 时点、第 2 轮分支、未复核修订映射）、PS8（tracker 时机、worktree 清理、非离线清单）。

计划的模板、分层、单文件行数、测试与注释规范、Gate 最小集合、worktree 主体流程都符合规范。按评审合同，上述发现宜在请求人工计划 Gate 前修正。

## 剩余风险与后续

- PS1 选方案 ① 可以同时保住 `interruptStopWait` 的等价证据与最小改动面，推荐优先考虑。
- PS2 决定“run 推回逐字不变”是否有可审计的证据，应在 T1 第一个提交前落实。
- PS3 带 `user_visible_effect: true`。修正只是文档，是否做纠正确认轮由作者按比例原则决定；不做时按“未复核修订”在 Gate 1 披露。
- 设计 ledger 仍是 `BLOCKED`（SF10）。本计划评审通过不改变设计 ledger 的状态；实施完成时，T3 的 ⓜ Stop 子用例与 RV7 是 SF10 第一次独立检验，建议在 issue 评论中点名其结果。

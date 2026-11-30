<!-- template_id: plan; template_version: 1.3.1 -->
# chat `:go` 与 `:nudge` 实施计划

> 状态：Draft 0.1 / 待评审；issue `suga-cx70`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿：按已批准设计 0.3 拆为 T1–T5 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

**思考与范围声明**
- 思考模式：`RIGOROUS`。
- 核心目标：落实设计 0.3。run 的推回文案与上限移到 `internal/personal` 共用；chat 加 `:go [文字]`、`:nudge [auto|hint|off]`、配置 `agents.nudge_chat`、提示行的 `:go` 提示；auto 推回经 `runTurn` 已有的续跑出口执行。
- scope freeze：设计 0.3 的 D1–D5 与“验证”。不含：ACP、规则判定本身（短句收尾漏判见 `suga-anus`，另出设计）、`:nudge` 模式跨会话持久化。
- 扩围策略：`DEFER_OR_REQUEST`。review budget：Full 档两轴计划评审（standards / spec），第 1 轮两轴 PASS 即止，封顶两轮；报告放 `docs/review/2026-11-30-chat-go-nudge-plan/`，`review-ledger.json` 在最后一轮后生成。停止条件：无开放 `CORE_BLOCKING`。
- 暴露度：Full（同设计）。

## 目标与完成定义

1. run 的推回行为逐字不变：`NudgePrompt` 有 golden 测试，`internal/cli` 现有 nudge 测试不改即过。
2. `:go` 四种情形（D1 表）按设计组装；带文字时 `Prompt` 等于原文、附注进 `SystemContext`；证据在新回合开始与 `:rewind`/`:undo`/`:compact` 后失效；回合中输入 `:go` 退回输入行。
3. `:nudge` 三种模式与显示；auto 的全部判定条件（D2）各有单测；回合中 `:nudge` 就地执行；`agents.nudge off` 优先。
4. `agents.nudge_chat` 可读可写可校验；提示行带 `:go`。
5. ptye2e ①–⑧ 加入 `make smoke-go`，Linux 与 Windows 都通过；设计列出的反向验证逐项可编译且对应断言失败；真实 provider 跑一次 `:go`。

## 范围、排除项与授权

- 范围：
  - `internal/personal/nudge_push.go`（新）、`nudge_push_test.go`（新）；`nudge.go`（导出 `OpenPlanSteps`、`NudgeAsks`，`:21` 注释）。
  - `internal/cli/nudge.go`（改调共用函数，保留常量别名）。
  - `internal/chat/chat_go.go`（新）、`chat_go_test.go`（新）；`chat_nudge.go`、`chat_turn.go`、`chat.go`（主循环两条 case）、`steering.go`（`insert` 两条分支）、`chat_usage.go`（命令表两项）、`chat_rewind.go`、`chat_undo.go`（清证据各一行）。
  - `internal/config/agents.go`、`settings_registry.go`、`settings_registry_readers.go` 及其测试。
  - `internal/i18n/catalog/{en,zh}/{cmd,status}.ini`。
  - `internal/personal/store/types.go:130-132` 注释。
  - `test/ptye2e/chat_nudge_test.go`（扩展）、`fakellm_test.go`（只追加）。
  - README.md `:76`、`:119`；CHANGELOG「未发布」。README.zh-CN 没有 nudge 段落，不改。
- 排除：设计非目标；改存储 schema、审批语义、`pkg/agentcore` 公开接口；发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求（Gate 2）将覆盖：主机建 worktree `.worktrees/gonudge`（分支 `feat/chat-go-nudge`）、本地提交、rebase、合并到本地 main。不含 push、tag、发版、安装。
- `host_or_non_offline_action=REQUIRED`，下列动作均不推送、不发布：
  - 主机建 worktree 与合并（gofer exec job）。
  - 子 agent 与 suga job 调用模型 provider（联网，产生费用）。
  - 主机 Windows 测试与 smoke。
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
| CAP-02 | 收工证据 | `(*Runner).NudgeFindings`（`nudge.go:205`）、`RecordNudge`（`:290`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-03 | 未完成步骤 | `latestPlan`、`latestPlanModel`（`:226`）、`openPlanSteps`（`:137`） | 是 | 导出包装 `(*Runner).OpenPlanSteps` | OWNER_EXTENSION | 不导出 | 无 |
| CAP-04 | 问句结尾判断 | `nudgeTail`（`:177`）、`nudgeQuestionEnd`（`:191`） | 是 | 导出包装 `NudgeAsks` | OWNER_EXTENSION | 不导出 | 与 promise 规则同一判断 |
| CAP-05 | 续跑一个回合 | `runTurn` 的续跑出口、`steerTurn`（`chat_turn.go:155/185`） | 是 | `steerTurn` 加 `push`、`hops` 字段 | OWNER_EXTENSION | 现有出口不带深度、会取扣下的 session 消息 | 不另写循环 |
| CAP-06 | 打断 Stop 等待并带上回复 | `chat_turn.go:430-435`（`s.waiting.Interrupt` → `s.lostReply`） | 是 | 抽成方法 `interruptStopWait` 两处共用 | OWNER_EXTENSION | none | 一份 |
| CAP-07 | 回合中命令就地执行 / 退回 | `steering.go:209`（退回）、`:217`（`:queue` 就地） | 是 | 各加一个判断 | OWNER_EXTENSION | none | 无 |
| CAP-08 | 命令表、用法与补全 | `chatCommandSpecs`（`chat_usage.go:41`）、`commandUsageReply` | 是 | 加两项 | DIRECT_REUSE | none | 无 |
| CAP-09 | 附注拼接 | `appendContext`、`localSystemContext`（`chat_turn.go:147`） | 是 | `localSystemContext` 增加中间段 | OWNER_EXTENSION | none | 无 |
| CAP-10 | 配置键 | `ReadNudgeSetting`（`agents.go:33`）、注册表 `settings_registry.go:200`、读取 `settings_registry_readers.go:310` | 是 | 同构加 `ReadNudgeChatSetting` | OWNER_EXTENSION | none | 无 |
| CAP-11 | 显示清洗 | `termtext.Clean`、`truncateRunes` 同类函数 | 是 | — | DIRECT_REUSE | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

说明：只在既有包里新增文件，不新增包或模块。

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

characterization：run 的推回声称等价。基线为移动前 `nudgePrompt` 的输出：T1 先在 cli 里对固定夹具跑出文本，写进 personal 的 golden 期望值，再移动代码；cli 现有 `nudge_test.go` 不改即过。

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：Git root `inhere-tools/suga`，branch `main`，HEAD `92e351a7`（已推送），`git status --short` 为空。实施开始时重新记录。
- expected symbols：`nudgePrompt`、`nudgePushes`、`nudgePushBucket`、`maxNudgePromisePushes`、`maxNudgeUnverifiedPushes`、`NudgeFindings`、`RecordNudge`、`openPlanSteps`、`latestPlanModel`、`latestPlan`、`nudgeTail`、`nudgeQuestionEnd`、`runTurn`、`runOneTurn`、`steerTurn`、`takeFollowUp`、`takeHeldSessionMessages`、`localSystemContext`、`appendContext`、`nudgeHint`、`chatCommandSpecs`、`ReadNudgeSetting`。
- 进度跟踪：`gofer plan create --title "suga chat :go/:nudge 实施" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-11-30-chat-go-nudge-plan.md"`，再 `add-todo … --cwd inhere-tools/suga --after prev` 建 T1–T5。
- worktree：主机 gofer exec job 直接执行 `git -C inhere-tools/suga worktree add .worktrees/gonudge -b feat/chat-go-nudge main`，保留完整输出，再 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。
- 执行环境：T1–T4 由 sonnet 子 agent 在容器内 `.worktrees/gonudge` 依次完成。
  - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/gonudge GIT_WORK_TREE=.`，不 export，不与测试同一条命令。
  - 测试带 `-race`，`TMPDIR=/tmp/sgotmp/gonudge`（路径不含 gofer）。
- 任务书约束（每个任务都写明）：只改本任务文件；不删注释、不重排无关代码；不用 web_fetch；go.mod/go.sum 允许改但预期不改；`pkg/agentcore` 不依赖 `internal/*`；单文件 ≤1000 行（`chat.go` 现 945 行，只加 case 行，逻辑进 `chat_go.go`）；只暂存本任务文件并核对 `git diff --cached --name-only`；禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`；首个提交不晚于开始后 20 分钟；用 `--sync`，不起空等的后台任务；断言用 `github.com/gookit/goutil/x/assert`，同一方法多用例包 `t.Run`。
- 反向验证写法：临时改动必须能编译；输出含对应断言失败且无 `[build failed]`；恢复后结果写进提交说明。
- fail-closed：`go build ./...`、focused 测试或反向验证不符合预期时停止并记录；遇到他人改动停止；不新增第三方依赖。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心） | personal 共用代码，run 改调 |
| W2 | T2 | `:go`、`:nudge hint|off`、配置、提示行、命令表 |
| W3 | T3（核心） | auto 推回 |
| W4 | T4 | ptye2e 与文档 |
| W5 | T5 | 全量、Windows、真实 provider、合并（我执行） |

T1–T4 由同一个子 agent 依次做，不并行改同一棵 worktree。

## 任务

### T1 共用推回代码（D5）【核心】

- 文件：`internal/personal/nudge_push.go`（新）、`nudge_push_test.go`（新）、`nudge.go`、`internal/cli/nudge.go`、`internal/personal/store/types.go`（只改 `:130-132` 注释）。
- 动作（签名为合同）：
  1. 先固定基线：在 cli 包临时测试里对夹具 F（promise + plan_open 两条，规则名含中文、证据含“；”）调用 `nudgePrompt`，把输出写成 personal golden 期望值的字符串常量；临时测试不提交。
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
  - `go build ./...`；`go test -race ./internal/personal -run 'TestNudgePrompt|TestNudgePushes|TestNudgeAsks|TestOpenPlanSteps' -count=1`：
    - ⓐ `NudgePrompt(F)` 逐字等于 golden。
    - ⓑ `NudgePushes`：promise 第 3 次被挡；plan_open 与 unverified_write 合计 1 次；`skipUnverified` 只留 promise。
    - ⓒ `NudgeAsks`：“要我继续吗？”、“Shall I proceed?” 为 true；“写 T5 单测。” 为 false；问号在中段的长答复为 false。
    - ⓓ `OpenPlanSteps`：无计划为空；5 步 2 完成 1 进行中返回 3 项且顺序同计划；计划 JSON 损坏返回空。
  - `go test -race ./internal/cli -count=1` 不改测试即过。
- 反向验证：RV1 改 personal 文案一个字，ⓐ失败。
- 完成标准：用例通过，cli 测试不改即过，RV1 记录在提交说明。
- 依赖：无。

### T2 `:go`、`:nudge hint|off`、配置与提示行（D1、D3、D4，D2 的非 auto 部分）

- 文件：`internal/chat/chat_go.go`（新）、`chat_go_test.go`（新）、`chat_nudge.go`、`chat_turn.go`、`chat.go`、`steering.go`、`chat_usage.go`、`chat_rewind.go`、`chat_undo.go`；`internal/config/agents.go`、`settings_registry.go`、`settings_registry_readers.go` 及测试；i18n `{en,zh}/{cmd,status}.ini`。
- 动作：
  - 配置：
    - `func ReadNudgeChatSetting() (string, error)`：未设返回 `"hint"`；接受 `hint`、`auto`（忽略大小写与空白）；其他值返回 `"hint"` 与错误 `agents.nudge_chat must be hint or auto, got %q`。
    - 注册表加 `{Pattern: "agents.nudge_chat", Type: ConfigTypeString, Writable: true, Reader: "agents"}`；readers 的 `agents.*` case 加该键，`suga config set` 的非法值由同一函数拒绝。
  - chatState 新字段（放 `chat_go.go` 的类型里，嵌入 chatState 一个字段 `nudge nudgeState`）：
    - `mode atomic.Int32`（`nudgeModeHint|Auto|Off`）与 `modeSource atomic.Int32`（配置 / 本会话）。
    - `last []personal.NudgeFinding`：上一回合证据，只在主 goroutine 读写。
    - `note string`：`:go 文字` 的附注，下一回合的 `runOneTurn` 取走。
    - auto 链状态 `chainKeyboard bool`、`pushed map[string]int`（T3 使用，T2 先建好并由 `:go` 写入）。
  - 启动：`ReadNudgeChatSetting` 出错时 `render.Notice` 报一次，模式取 hint。
  - `nudgeHint` 改为 `nudgeCheck(result) []personal.NudgeFinding`：
    - mode=off 时直接返回 nil（不取证据、不写 trace、不显示）。
    - 取 `NudgeFindings`，存入 `s.nudge.last`；hint 模式照旧逐条记 `hinted`，显示 `⚠ <证据> · :go 让模型继续`（i18n `status.nudge.hint_go`，中英各一条；证据经 `termtext.Clean`，单条规则名截到 40 rune 的清洗只在显示处做）。
    - T3 在这里接 auto 分支。
  - `runOneTurn` 开头清空 `s.nudge.last`；`chat.go` 的 `:compact` case、`runRewind`、`runUndo` 成功路径各清一次（`s.clearNudgeEvidence()`）。
  - `localSystemContext(local, note, hook string)`：`appendContext(appendContext(local, note), hook)`；`runOneTurn` 取走 `s.nudge.note`。
  - `:go`（`isGoCommand`：`line == ":go" || strings.HasPrefix(line, ":go ")`）：
    - 主循环加一个 case，调用 `state.goTurn(arg) (line string, injected, push, ok bool)`，`ok` 时落到下面的 `runTurn`（`in.images` 为空），否则 `continue`。
    - `goTurn` 按设计 D1 表：
      - 不带文字、有证据：`personal.NudgePrompt(last)`，injected=true；逐条记 `pushed`；`chainKeyboard=true`，计数不清零，按 `NudgePushBucket` 加一。
      - 不带文字、无证据、有未完成步骤：`[继续] 计划还有 N 步未完成：` + 每步一行 `- <步骤>` + `请继续完成，或说明为什么不需要继续。`，injected=true；记一条 `pushed`，rule=`go-plan`、kind=`plan_open`、证据为步骤计数；链同上。
      - 两者都没有：显示 `status.go.nothing`，不开回合。
      - 带文字：line=原文，injected=false；有步骤或证据时 `s.nudge.note = "[suga 附] 计划未完成：…；上一回合收工检查：…"`（各最多 8 项，每项截到 120 rune）；不写 trace。
    - `agents.nudge off` 时 `NudgeFindings` 为空，自然只走计划分支。
  - `:nudge`（`isNudgeCommand`）：
    - 主循环与 `steering.go` 的 `insert` 都调用 `s.runNudgeCommand(line)`：不带参数显示 `当前：<模式>（<来源>）`；`hint|auto|off` 改模式并显示；其他参数由 `commandUsageReply` 在主循环拦下，`insert` 里同样先做参数校验，非法只显示用法、不改模式。
    - `agents.nudge off` 时 `:nudge auto` 显示 `status.nudge.config_off`，不生效。
  - `steering.go` 的 `insert`：`isGoCommand` 并入 `:209` 那组退回输入行（提示 `status.go.busy`：“回合结束后再发 :go”）；`isNudgeCommand` 放在 `:queue` 分支旁边就地执行。
  - 命令表：`{Names: [":go"], TakesArgs: true, Options: ["-h"]}`、`{Names: [":nudge"], TakesArgs: true, Options: ["auto","hint","off","-h"]}`，摘要与用法写进 `cmd.ini`（用法含 `:go 批准实施`、`:go 继续` 两个例子）。
  - 注释同步：`chat_nudge.go:10`、`chat_turn.go:386` 的“chat 绝不自动开回合”改为“默认只提示；`:go` 或 `:nudge auto` 时推回”。
- 验证：`go test -race ./internal/chat ./internal/config -run 'TestGo|TestNudgeCommand|TestNudgeCheck|TestLocalSystemContext|TestReadNudgeChatSetting|TestChatCommandSpecs|TestSettings' -count=1`：
  - ⓔ `goTurn` 四种情形：逐字断言 line 与 injected；带文字时 line 等于原文、`note` 含步骤与证据；附注截断（9 项只留 8 项，121 rune 截到 120）。
  - ⓕ 证据失效：新回合开始、`:compact`、`:rewind`、`:undo` 后 `:go` 走计划分支或“没有可继续的内容”。
  - ⓖ `localSystemContext` 三段同时出现，顺序为 `!!` 结果、附注、hook。
  - ⓗ `:nudge` 解析与显示（来源配置/本会话）；非法参数不改模式；`agents.nudge off` 时 auto 不生效。
  - ⓘ off 模式：`nudgeCheck` 不调用 `NudgeFindings`、不写 trace（用记录型假 runner 断言调用次数与事件为 0）。
  - ⓙ 回合中 `insert(":go")` 退回输入行、不调 `Steer`；`insert(":nudge hint")` 改模式、不调 `Steer`。
  - ⓚ `ReadNudgeChatSetting`：未设、`auto`、` AUTO `、非法值；`config set agents.nudge_chat bad` 报错。
  - 命令表、`:help`、补全的既有用例更新后通过。
- 反向验证：RV2 附注拼回 `Prompt`，ⓔ失败；RV3 off 仍写 trace，ⓘ失败；RV4 回合中 `:nudge` 改回作为插话，ⓙ失败。
- 完成标准：用例通过；RV2–RV4 记录在提交说明；`chat.go` ≤1000 行。
- 依赖：T1。

### T3 auto 推回（D2）【核心】

- 文件：`internal/chat/chat_go.go`、`chat_go_test.go`、`chat_turn.go`。
- 动作：
  - `steerTurn` 加字段 `push bool`（推回回合）与 `hops int`（继承的深度）。`runTurn` 在下一轮前：`next.push` 时 `s.turnHops = next.hops`；把 `push` 传给 `runOneTurn`（签名加参数 `push bool`，所有调用点同步）。
  - `runOneTurn` 开头：
    - `push` 时不调用 `takeHeldSessionMessages` / `takeHeldSessionMessageIDs`（留给用户的下一回合）。
    - 链状态：`!injected && !push` → `chainKeyboard=true`、`pushed` 清空；`injected && !push` → `chainKeyboard=false`；`push` → 不变。`:go` 不带文字的回合由 `goTurn` 预先设好链状态，以 `push=true` 进入。
  - `runTurn` 加参数 `push bool`（首回合是否为推回回合），原调用点传 false；`goTurn` 不带文字的两种情形另返回 `push=true`，主循环据此调用 `runTurn(line, true, nil, true)`，计数不被清空。
  - 判定（纯函数，便于单测）：

    ```go
    type autoPushInput struct {
        mode          nudgeMode
        nudgeOn       bool   // agents.nudge
        keyboardChain bool
        completed     bool   // State/Status 正常完成，非 yielded/WrapUp/Truncated/取消/失败
        asks          bool   // personal.NudgeAsks(result.Output)
        hasBacks      bool   // 有插话留下的回合
        hasFollowUp   bool   // Tab 队列非空
        findings      []personal.NudgeFinding
        pushed        map[string]int
    }
    func decideAutoPush(in autoPushInput) []personal.NudgeFinding // 空：不推
    ```

    全部满足才返回 `personal.NudgePushes(findings, pushed, false)`；否则空。
  - `nudgeCheck` 的 auto 分支：先算 `decideAutoPush`；有结果时对这些证据记 `pushed`（不记 `hinted`）、显示 `⚠ <证据> · 自动继续（:nudge hint 可关闭）`（i18n `status.nudge.auto`），并把结果暂存 `s.nudge.pending`；没有结果时走 hint 显示（到上限后照常显示 hint）。`hasBacks` 与 `hasFollowUp` 在调用处已知：`backs` 在 `nudgeHint` 之前已算出，`hasFollowUp` 新增 `s.hasFollowUp()`（`followup.go`，只读）。
  - `runOneTurn` 末尾，在 `turnEnd.exited` 判断之后、`len(backs)==0` 返回之前：若 `s.nudge.pending` 非空且 `len(backs)==0`：
    - 按 `NudgePushBucket` 计数；
    - 调用 `s.interruptStopWait()`（由 `:430-435` 抽出，插话路径改用同一方法），Stop 回复进入 `s.lostReply`，下一回合开头已有逻辑把它并入 `pendingContext`；
    - 返回 `&steerTurn{line: personal.NudgePrompt(pending), injected: true, push: true, hops: hops}`。
  - 取消（Esc/Ctrl-C）或失败的回合 `completed=false`，不推；推回回合里 Ctrl-C 后同理停止。
  - 注释写明链只对键盘起点生效的理由（设计安全第 2 条）。
- 验证：`go test -race ./internal/chat -run 'TestDecideAutoPush|TestAutoPush|TestRunTurnPush|TestSteer' -count=1`：
  - ⓛ `decideAutoPush` 表驱动：mode≠auto、nudge off、非键盘链、未完成、问句、有插话、有 Tab 排队、超上限，各自为空；全部满足时非空。
  - ⓜ 用记录型假 runner 驱动 `runTurn`（参照 `steering_test.go` 的假 runner）：
    - 键盘回合命中 promise → 自动推 2 次后只提示；`Run` 收到的推回 `Prompt` 等于 `NudgePrompt`，`Injected=true`。
    - 推回回合不清零计数（推回回合本身命中 promise 也只累计到上限）。
    - 投递开的回合（injected=true）命中 → 不推，只提示。
    - 推回回合的 `RunRequest.Hops` 等于被续跑回合的 hops。
    - 存在扣下的 session 消息时，推回回合的 `Prompt` 不含它们，之后的键盘回合含。
    - 配置了 Stop hook（假 hooks，`StartStop` 返回可打断的等待，`Interrupt` 返回 “hook 回复”）：推回回合的 `SystemContext` 含 “hook 回复”，等待被打断一次。
    - 不带文字 `:go` 之后的回合命中 → 计数从 `:go` 已用的 1 开始累计。
  - 插话路径的既有用例（`steering_test.go`、`chat_hooks_test.go`）不改即过（`interruptStopWait` 抽取等价）。
- 反向验证：RV5 去掉问句不推，ⓛ失败；RV6 去掉“只续跑键盘链”，ⓛ与ⓜ投递子用例失败；RV7 推回时不打断 Stop 等待，ⓜ Stop 子用例失败；RV8 去掉排队优先，ⓛ失败。
- 完成标准：用例通过；RV5–RV8 记录在提交说明。
- 依赖：T2。

### T4 ptye2e 与文档（设计“端到端”）

- 文件：`test/ptye2e/chat_nudge_test.go`（新增子场景）、`fakellm_test.go`（只追加脚本能力）；README.md `:76`、`:119`；CHANGELOG「未发布」。
- 动作：
  - 在 `TestChatNudge` 旁加 `TestChatGoNudge`，假模型脚本化：回合 1 建计划（3 步 1 完成）并以“写 T5 单测。”结束；之后按请求内容回复。每个子场景独立 chat 进程，回合结束用 `waitTurnEnd`（memory `suga-ptye2e-wait-pitfall`）。
    - ① hint 行含 `:go`（屏幕模型）。
    - ② `:go` 后假模型收到以 `[收工检查]` 开头的请求；`suga inspect trace --json` 有 `nudge` 事件 `action=pushed`。
    - ③ `:go 批准实施`：`suga inspect timeline <id> --json` 中最后一个 request 节点文本等于“批准实施”；假模型该次请求里附注是独立的 user 消息，以 `[suga 附]` 开头。
    - ④ 新会话无计划、无证据：`:go` 显示“没有可继续的内容”，假模型请求数不变。
    - ⑤ `:nudge auto` 后命中：自动推回一次（plan_open 桶），再次命中只显示 hint；trace 中 `pushed` 一条。
    - ⑥ `:nudge off`：不显示 hint，trace 无 `nudge` 事件。
    - ⑦ 推回回合中输入 `:nudge hint`：假模型从未收到这一行，之后不再推；回合中输入 `:go`：屏幕出现“回合结束后再发”，回合结束后输入行仍是 `:go`。推回回合用假模型的延迟回复撑住。
    - ⑧ 推回回合中 Ctrl-C：之后不再推，trace 中 `pushed` 只有一条。
  - README.md `:76` 的 chat 句改为“chat 默认显示灰色 `⚠ … · :go` 提示；`:go` 推回一次，`:nudge auto`（或 `agents.nudge_chat: auto`）在键盘发起的回合链上像 run 一样自动推回”；`:119` 加 `agents.nudge_chat`。CHANGELOG 在「未发布」追加。
- 验证：`go test -tags ptye2e ./test/ptye2e -run 'TestChatGoNudge|TestChatNudge' -count=1`。
- 反向验证：RV9 auto 去掉次数上限，⑤失败；RV10 Ctrl-C 后不清除 auto 链（让取消回合也判为 completed），⑧失败；RV11 回合中 `:nudge` 作为插话，⑦失败。
- 完成标准：场景通过；RV9–RV11 记录在提交说明；文档只在「未发布」内追加。
- 依赖：T3。

### T5 rebase、全量验证、真实 provider 与合并（我执行）

- 文件：不改代码。主机脚本与合并说明放 `tmp/suga-gonudge/`。
- 动作：
  - main 有新提交时，主机 job 在 worktree 内 `git rebase main`，之后重跑全量。
  - 容器内 worktree 根：`TMPDIR=/tmp/sgotmp/gonudge go test -race ./...`；`go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...`；`make smoke-go`。
  - 主机 Windows（gofer exec job，只写 `tmp/`）：worktree 根 `go test ./...` 与 `make smoke-go`。
  - 复核反向验证：抽查提交说明，亲自重跑 RV1、RV6、RV7。
  - 真实 provider：主机伪终端 job 用 worktree 构建的二进制跑 chat：第 1 回合让模型建 3 步计划只做第 1 步后停下，随后输入 `:go`；trace 应有 `pushed`，且推回回合有工具调用。做不到时写 UNVERIFIED_REAL_ENV。同时看该回合缓存命中率（memory `suga-cache-hit-focus`），写进 issue 评论。
  - 合并前核对（fail-closed）：主机 job 确认 `branch --show-current` 为 `main`、`status --short` 为空并记录 HEAD；直接执行 `git -C inhere-tools/suga merge --no-ff -F <合并说明的主机绝对路径> feat/chat-go-nudge`，保留完整输出；`merge-base --is-ancestor` 退出码须为 0；核对 CHANGELOG 新条目在「未发布」内。
- 完成标准：全部通过并合并到本地 main；issue `suga-cx70` 评论附验证结果。
- 依赖：T4。

## 回滚与恢复

- 每个任务至少一个提交且 `go build ./...` 通过，各任务提交即恢复点；合并前所有改动只在 worktree 分支。
- 合并后回滚：revert 合并提交；`agents.nudge_chat` 删除后成为未知键，CHANGELOG 写明。
- 风险：
  - 最大风险：auto 形成无人值守的循环或续跑外部来源的回合。由链只对键盘起点生效、次数上限、问句不推兜住（ⓛⓜ、RV6、RV9），T5 亲自重跑 RV6。
  - run 推回文案漂移：golden ⓐ 与 RV1。
  - 插话路径被 `interruptStopWait` 抽取改坏：既有插话与 hook 用例不改即过。
  - 缓存：推回回合是普通追加的 user 消息，前缀不变；附注是本回合 `SystemContext`，与 hook 上下文同一通道，不改前缀。
  - 主线并发：其他会话会在 main 提交 tracker，T5 rebase 后跑全量。

## 人工 Gate

1. 计划批准（评审后）并确认执行者：T1–T4 sonnet 子 agent（容器），T5 我执行。批准时披露：设计 0.3 的修订未复核；计划评审轮次、行数与 ledger 状态。
2. 执行请求：由你指示开始实施，覆盖建 worktree 分支 `feat/chat-go-nudge`、rebase 与合并到本地 main，不含 push。
3. 外部动作 Gate：push、tag、发版、安装均需你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D5（共用代码、golden、别名、同步面） | T1、T2、T4 | ⓐ–ⓓ + RV1；cli 测试不改即过 |
| D1（`:go` 四情形、附注、证据失效、回合中退回、trace） | T2 | ⓔⓕⓖⓙ + RV2；ptye2e ②③④⑦ |
| D2 非 auto（`:nudge` 显示、hint、off、就地执行、原子模式、off 优先） | T2 | ⓗⓘⓙ + RV3、RV4；ptye2e ⑥⑦ |
| D2 auto（键盘链、跳过条件、问句、上限、续跑出口、排队优先、Stop 打断、Hops、不取扣下消息、Ctrl-C） | T3 | ⓛⓜ + RV5–RV8；ptye2e ⑤⑧ + RV9、RV10 |
| D3（`agents.nudge_chat`） | T2 | ⓚ |
| D4（提示行） | T2 | ptye2e ① |
| 端到端与真实 provider | T4、T5 | `TestChatGoNudge`；T5 真实一次 |
| 全量（`-race`、staticcheck、smoke、Windows）与合并 | T5 | 全量命令、`merge-base --is-ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T5 完成标准全部满足并合并到本地 main；issue `suga-cx70` 评论附验证结果后关闭；gofer plan 的 todo 全部 done，plan 置为 done。
- 进入 `COMPLETE` 时写一份不超过 8 行的完成总结（主旨、状态、自主决策、提交数与区间、耗时、剩余项）。
- 剩余：发版与推送待你授权；`suga-anus`（不依赖措辞的中断识别）合并后另出设计。

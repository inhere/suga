<!-- template_id: plan; template_version: 1.3.1 -->
# chat `:go` 持续推回与判定小修 实施计划

> 状态：Draft 0.3 / 已批准（2026-12-01），已完成（2026-12-01，合并 446d7dac）
> issue：suga-7gij（主）、suga-rir2、suga-7fux、suga-dlzl

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：按已批准设计 0.3 落地 go 链（`:go` 一次推到完成、提问、无进展、用户介入或 10 次为止），以及 D5–D7 三个判定小修。
- scope freeze：只做设计 0.3 的范围；设计非目标与“待确认事项”里的已知残余、suga-c6v2、suga-7jbc、suga-s618 不进计划。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮；第 2 轮仍有阻断时交用户三选一。报告与 ledger 在 `docs/review/2026-12-01-go-chain-plan/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-01 | Claude | 初稿 |
| 0.2 | 2026-12-01 | Claude | 第 1 轮修订：列明因新语义需适配的既有 chat 单测与 ptye2e 场景并放开适配（PP1）；定义 `goStopCode`/`decideGoStep` 签名、判定替身改返回 `StallVerdict`（PP2、PG3）；`stopReq` 无条件置位（PP3）；任务通知改用 `Manager.HasNotices` 只查不取（PP4）；本链计划按条目原文比较（PP5）；⑰ 假模型 `GoPlanOnce`（PP6）；开链回合识别与 `appendRequest` 新增（PP7）；测试名与 `-run` 选择器对齐（PP8）；Esc 取消显示停止行（PP9）；补 `asks` 反向验证（PP10、PG1）；停止行文案与颜色（PP11）；`usage.go` 文案（PP12）；trace 显示必做与 `name=go`（PP13、PG8）；D6 读取器分支（PP14）；`stallRequest` 抽函数（PP15）；`RunFailed` 与材料清空（PP16）；漏列单测（PG2）；新测试放新文件（PG4）；授权逐项（PG5）；运行目录与 TMPDIR（PG6）；`config set` 真实分发测试（PG7）；投递快照列为已知残余（PP17） |
| 0.3 | 2026-12-01 | Claude | 第 2 轮纠正（未复核）：文案占位符改为 catalog 的 `{n}` 写法并断言渲染结果（Q1）；既有 chat 用例的适配手段改为按证据调整请求数/下标或经 `onCall` 写入已完成计划（Q2）；`taskPending` 只在 `taskWake != nil` 时接（Q3）；每个键盘回合无条件清 `stoppedThisChain` 并补 auto 恢复用例（Q4）；链判定经 `s.stallJudge` 替身（Q5）；`goStopCode` 内部计算本回合后的 stalls、定义 `goChainUpdate`（S1）；行数约束补 `chat_go_test.go`、`chat_input.go`、`chat.go` 与新文件（S2、PG2-2）；⑰ 预期 `no_progress`（S3）；cli 测试名、夹具与 `no tests to run` 检查（S4）；`summary.go`（S5）；人工 Gate 2 逐项（PG2-1）；删去回合开始时以 `pending` 结束链（PG2-3）；`personalOptions`、`TestCatalogParity`、新增用例不受限、推回行 ` · ` 分隔（PG2-S2） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 目标与完成定义

1. go 链（设计 D1–D4）：
   - `goStopCode`、`decideGoStep` 与出口 `goChainExit` 的单测覆盖设计“验证”一节 chat 部分的每一项（推回顺序、D3 每个原因码、进展基线、本链计划、预判不改状态、`go_stopped` 每链一次、链停后 auto 不推、`:nudge off` 只用计划步骤、`stopReq`）；
   - ptye2e ⑬–⑱ 加入 `make smoke-go`，Linux 与 Windows 都通过，每个场景反向验证一次；
   - auto 出口补查 Tab 排队有单测（设计待确认③）。
2. D5：`originjudge` 的输出上限为 2048，单测断言。
3. D6：`models.judge_thinking` 可读、受保护、非法值被拒；`judgeModelSpec` 对 `models.judge` 与回退路径都应用它，不影响主模型档位。
4. D7：`LatestTypedRequest` 与 `turnPrompt` 的注入分支结果一致；run `--injected` 交给判定的是它；chat 的 `nudge.request` 为空时用它；`:go 文字` 以追加形式进入判定请求。
5. 设计“验证”一节列出的反向验证全部做过，结果写进对应提交说明。
6. 文档同步面完成；全量 `-race`、staticcheck、Linux 与 Windows `make smoke-go`、Windows 全量通过；真实 provider 验证完成或在交付说明写明未验证；合并到本地 main。

## 范围、排除项与授权

- 范围（设计“架构”的文件落点）：
  - `internal/personal/`：`nudge.go`（`PlanSnapshot`、`TurnToolOK`、`RecordNudgeStop`、`NudgeActionGoStopped`）、`nudge_stall.go`（`StallInput.IgnoreQuota`、`StallVerdict`、`StallJudge`）、`turn_prompt.go`（`LatestTypedRequest`）、`trace.go`（`go_stopped` 的显示，若 `nudgeTraceParts` 需要）及对应测试。
  - `internal/originjudge/judge.go`、`judge_test.go`。
  - `internal/config/`：`providers.go`（`ModelSettings.JudgeThinking`）、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go` 及读取测试。
  - `internal/wiring/runtime_build.go`、`stall_judge_test.go` 或 `origin_judge_test.go`（`judgeModelSpec` 用例）。
  - `internal/cli/run.go`（`stallRequest`）及其单测、`config_*_test.go`（真实分发用例）。
  - `internal/chat/`：新文件 `chat_go_chain.go`、`chat_go_chain_test.go`；修改 `chat_go.go`、`chat_nudge.go`、`chat_turn.go`、`chat_input.go`、`chat.go`（一行）、`steering.go`（仅当需要）、`chat_go_test.go`（列明的适配）。
  - i18n：`internal/i18n/catalog/{en,zh}/status.ini`、`cmd.ini`（`usage.go`）。
  - `test/ptye2e/`：新文件 `chat_go_chain_test.go`、`fakellm_gochain_test.go`；`fakellm_test.go`（分派一行）；`chat_nudge_test.go`（列明的适配）。
  - 文档：`README.md`、`README.zh-CN.md`、`skills/suga-guide/references/{chat,config}.md`、CHANGELOG「未发布」。
- 排除：
  - 设计非目标与已知残余；ACP、run 的推回次数、`:nudge auto` 的上限不改；
  - 存储 schema、`pkg/agentcore` 公开接口不改；
  - 发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求将逐项覆盖：
  - 主机建 worktree `.worktrees/gochain`（分支 `feat/go-chain`）、本地提交、合并到本地 main、删除 worktree 与分支；
  - 子 agent（sonnet）调用模型 provider；
  - 主机 job：Windows `go test ./...` 与 `make smoke-go`；
  - 真实 provider：stall 评测 holdout 1 次（判定模型 command-code/deepseek-v4.1-flash，`models.judge_thinking: off`）与 chat `:go` 一次（联网，产生费用）；
  - 关 issue（suga-7gij、suga-rir2、suga-7fux、suga-dlzl）与 tracker 提交。
- `host_or_non_offline_action=REQUIRED`。下列动作都不推送、不发布：
  - 主机建 worktree、合并与清理（gofer exec job）；
  - 子 agent 调用模型 provider；真实 provider 验证与 stall 评测调用判定模型（联网，产生费用）；
  - Windows 测试与 smoke（主机 job）。

## 输入与批准证据

- 设计：`docs/design/2026-12-01-go-chain-design.md`，Draft 0.3（内容提交 `ec031630`，批准记录 `f35369b1`）。
- 批准原话（2026-12-01）：“批准设计 0.3，写实施计划”。批准请求披露了 0.3 未复核纠正、仪式成本与待确认三点（进展放宽、新增停止条件、auto 出口补查 Tab 排队），用户未提异议。
- 设计评审：`docs/review/2026-12-01-go-chain/`，两轴两轮，ledger PASS（`46e0aefd`）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | go 链状态与推/停决定 | `nudgeState`、`decideAutoPush`、`autoPushGate`、`autoPushTurn`（`chat_go.go`） | 部分 | 在 chat 包内新文件扩展 `nudgeState`，推回仍走 `steerTurn{push:true}` 出口 | OWNER_EXTENSION | 现有判定只有 auto 分桶，没有链计数、进展与停止码 | 与 auto 共用出口与记录函数，无第二套循环 |
| CAP-02 | 计划快照（步骤、已完成数、有无计划） | `latestPlan`、`latestPlanModel`、`openPlanSteps`、`OpenPlanSteps` | 部分 | personal 导出 `PlanSnapshot`，内部复用这三者 | OWNER_EXTENSION | `OpenPlanSteps` 分不清无计划与已完成 | 无 |
| CAP-03 | 本回合成功的工具调用数 | `turnToolCalls`（`nudge.go:255`） | 是 | 导出计数包装 `TurnToolOK` | THIN_ADAPTER | 未导出 | 无 |
| CAP-04 | 被拒工具 | `RunResult.DeniedTools`（`runner.go:388`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-05 | 判定结果分类 | `StallFinding`（`nudge_stall.go:40`） | 部分 | 抽出 `StallJudge` 返回 decision，`StallFinding` 改为包装 | OWNER_EXTENSION | 返回值不区分 done/wait/error | 一份实现 |
| CAP-06 | 最近一条键盘请求 | `turnPrompt`（`turn_prompt.go:30`） | 是 | 导出其注入分支为 `LatestTypedRequest` | THIN_ADAPTER | 未导出 | `turnPrompt` 改为调用它，无重复 |
| CAP-07 | 判定思考档位配置 | `resolveModelRef`、`ParseThinking`、设置注册表、`judgeModelSpec` | 是 | 注册一键、读取器加分支、`ModelSettings` 加字段 | OWNER_EXTENSION | none | 无 |
| CAP-08 | 待处理投递与任务通知 | `chatInputSource.deliveries`、`taskWake`（`chat_input.go:163,176`） | 是 | 只读 `len(...)` | DIRECT_REUSE | none | 无 |
| CAP-09 | 端到端假模型 | `fakellm_test.go` 的 `gonudge` 模式 | 部分 | 新增 `goplan` 模式 | OWNER_EXTENSION | 现有模式的推回回合不推进计划 | 测试代码 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 单独的 go 链包 | CAP-01 | 删掉后只是 chat 包内一个文件，链状态与 `nudgeState`、续跑出口紧耦合，拆包只多接口 |

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：
  - Git root `inhere-tools/suga`，branch `main`，HEAD `f35369b1`（未推送）；`git status --short` 为空。实施开始时重新记录。
- expected symbols：
  - chat：`nudgeState`、`beginNudgeTurn`、`goTurn`、`nudgeDecide`、`askStall`、`nudgeShow`、`decideAutoPush`、`autoPushGate`、`autoPushTurn`、`runNudgeCommand`、`runTurn`、`runOneTurn`、`steerTurn`、`hasFollowUp`、`interruptStopWait`、`chatInputSource.deliveries`、`taskWake`；
  - personal：`latestPlan`、`latestPlanModel`、`openPlanSteps`、`OpenPlanSteps`、`turnToolCalls`、`RecordNudge`、`StallFinding`、`stallScreen`、`turnPrompt`、`NudgeAsks`、`RunResult.{DeniedTools,WrapUp,EmptyFinal,Truncated,State,Status}`；
  - 配置与装配：`ModelSettings`、`resolveModelRef`、`ParseThinking`、`judgeModelSpec`、`originJudgeThinking`；
  - `originjudge.maxOutputTokens`。
- 进度：先建 gofer plan，再用 `add-todo … --cwd inhere-tools/suga --after prev` 建 T1–T6：

  ```text
  gofer plan create --title "suga go 链与判定小修" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-12-01-go-chain-plan.md"
  ```
- worktree：主机 gofer exec job 执行 `git -C inhere-tools/suga worktree add .worktrees/gochain -b feat/go-chain main`，保留完整输出，再 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。
- 执行环境：T1–T5 由 sonnet 子 agent 在容器内的 `.worktrees/gochain` 依次完成，T6 由我做。
  - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/gochain GIT_WORK_TREE=.`，不 export，不和测试放在同一条命令里。
  - 测试 `TMPDIR=/tmp/sgotmp/gochain`。
- 任务书约束（每个任务都写明）：
  - 只改本任务的文件；不删注释，不重排无关代码；关键逻辑加注释。
  - 不用 web_fetch；go.mod/go.sum 允许改，但预期不改。
  - 分层：`pkg/agentcore` 不依赖 `internal/*`；单文件不超过 1000 行（`chat_go.go` 375、`chat_turn.go` 486、`providers.go` 758、`chat_go_test.go` 908、`chat_input.go` 917、`chat.go` 957 行；新文件同样受限）。`chat_go_test.go` 只做列明的适配，新用例一律放 `chat_go_chain_test.go`；`chat.go`、`chat_input.go` 各只加几行，超限时停下记录。
  - 只暂存本任务的文件，提交前核对 `git diff --cached --name-only`；禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 首个提交不晚于开始后 20 分钟；用 `--sync`，不起空等的后台任务。
  - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里。
  - 既有测试只允许两类改动：T3、T4 列明的新语义适配，以及为新签名做的机械修改；逐个写进提交说明。在既有表格驱动测试里新增用例不受此限。
- 反向验证写法：临时改动必须能编译；输出里有对应断言失败，且没有 `[build failed]`；恢复后把结果写进提交说明。
- fail-closed：
  - `go build ./...`、focused 测试或反向验证不符合预期时停止并记录；遇到他人改动时停止；不新增第三方依赖。
  - 实施中发现新路径或新符号，按计划合同的四类分类，语义变化返回计划 Gate。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心） | personal 导出与判定结果分类 |
| W2 | T2 | D5、D6、D7（run 侧） |
| W3 | T3（核心） | chat go 链 |
| W4 | T4 | ptye2e ⑬–⑱ 与假模型 |
| W5 | T5 | 文档同步面 |
| W6 | T6 | 全量、Windows、真实 provider、合并与清理（我执行） |

T1–T5 由同一个子 agent 依次完成，不并行改同一棵 worktree；每个任务一个提交。

## 任务

### T1 personal 导出与判定结果分类

- 文件: `internal/personal/nudge.go`、`nudge_stall.go`、`turn_prompt.go`、`trace.go`，对应 `_test.go`。
- 动作:
  1. `nudge.go` 新增：

     ```go
     // PlanSnapshot is the session's latest plan as the go chain compares it.
     type PlanSnapshot struct {
         Exists    bool     // the session has a decodable plan
         Raw       string   // the plan entry as stored (latestPlan), for "is it the same plan"
         Steps     []string // step texts in order (explanation not included)
         Open      int      // pending + in_progress
         Completed int
     }
     func (r *Runner) PlanSnapshot(ctx context.Context, sessionID string) PlanSnapshot
     // TurnToolOK counts the turn's tool calls that went through (NudgeToolCall.OK).
     func (r *Runner) TurnToolOK(ctx context.Context, sessionID, turnID string) int
     const NudgeActionGoStopped = "go_stopped"
     // RecordNudgeStop writes kind=nudge, name="go" (a chain event, not a turn's
     // rule hit), attrs action=go_stopped, reason, pushes.
     func RecordNudgeStop(ctx context.Context, rec nudgeRecorder, sessionID, reason string, pushes int)
     ```

     `PlanSnapshot` 复用 `latestPlan` 与 `latestPlanModel`；读失败按无计划。
  2. `nudge_stall.go`：`StallInput` 加 `IgnoreQuota bool`（只跳过 `stallScreen` 里的 promise 分桶条件，其余筛查不变）。新增：

     ```go
     // StallVerdict is the judge's outcome for the host: Decision is one of
     // continue, done, wait, error, canceled, skipped (screen failed or judge off).
     type StallVerdict struct {
         Decision string
         Finding  *NudgeFinding // non-nil only for continue
     }
     func (r *Runner) StallJudge(ctx context.Context, sessionID string, result RunResult, in StallInput) StallVerdict
     ```

     现有 `StallFinding` 的主体移入 `StallJudge`，`StallFinding` 改为 `v := r.StallJudge(...); return v.Finding, v.Decision == "continue"`，行为与事件不变。
  3. `turn_prompt.go`：把 `turnPrompt` 的注入分支抽为 `func (r *Runner) LatestTypedRequest(ctx context.Context, sessionID string) string`，`turnPrompt` 对注入回合返回它。
  4. `trace.go` 的 `nudgeTraceParts`（`:560`）加 `go_stopped` 分支，显示 reason 与 pushes（现有分支显示不出这两项）；`grep -rn '"turn"' internal/personal internal/cli` 核对按 `name` 过滤 nudge 事件的消费方，有则一并接受 `name="go"`，结果写进提交说明。
- 验证（运行目录：worktree 根）:
  - `TMPDIR=/tmp/sgotmp/gochain go test -race ./internal/personal/ -run 'PlanSnapshot|TurnToolOK|RecordNudgeStop|StallJudge|StallFinding|LatestTypedRequest|TurnPrompt|NudgeTraceParts'`
  - 单测：`TestPlanSnapshot` 无计划/有未完成/全部完成三例；`TestTurnToolOK` 成功、失败、无调用三例；`TestStallJudge` 的 continue/done/wait/error/canceled/skipped 六例，另含“分桶已满时 `IgnoreQuota` 仍判定、无成功工具或问句结尾仍拦”；`StallFinding` 既有测试不改即过；`TestLatestTypedRequest` 跳过注入与 rewind 条目，与 `turnPrompt` 注入分支一致；`TestNudgeTraceParts` 显示 go_stopped。
  - 反向验证：`IgnoreQuota` 同时跳过“成功工具调用”筛查，对应单测失败。
  - 波次末：`TMPDIR=/tmp/sgotmp/gochain go test -race ./internal/personal/`。
- 完成标准: 上述测试通过，`StallFinding` 与 `turnPrompt` 的既有测试不改即过，提交说明含反向验证结果。
- 依赖: 无。

### T2 判定小修（D5、D6、D7 run 侧）

- 文件: `internal/originjudge/judge.go`、`judge_test.go`；`internal/config/providers.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go` 与读取测试；`internal/cli/config_*_test.go`（真实分发用例）；`internal/wiring/runtime_build.go`、`origin_judge_test.go`；`internal/cli/run.go`、`run` 的单测文件。
- 动作:
  1. D5：`maxOutputTokens = 2048`，注释说明理由（带思考的判定模型把 300 全用于思考，见 stalljudge 同名常量）。
  2. D6：
     - `ModelSettings` 加 `JudgeThinking string`，`ReadModelSettings` 读 `models.judge_thinking` 并经 `ParseThinking` 校验，非法值返回 `models.judge_thinking: <ParseThinking 的错误>`。
     - 注册表加 `{Pattern: "models.judge_thinking", Type: ConfigTypeEnum, Writable: true, Reader: "model", Protected: true}`；`settings_registry_readers.go` 在 `model` 读取器的取值分支与 `effectiveConfigValue` 各加显式分支；不加入 `isModelSelectionKey`（它不选模型）；`settings_protected_test.go` 分类表加一行。
     - `judgeModelSpec`：`settings.JudgeThinking != ""` 时，`models.judge` 分支与回退分支都把 `spec.Thinking` 设为它；未设置时行为不变。
  3. D7（run）：在 `run.go` 抽出 `func stallRequest(ctx context.Context, opts personalOptions, typed func(context.Context, string) string, sessionID string) string`：`opts.Injected` 为真时返回 `typed(ctx, sessionID)`（传 `runner.LatestTypedRequest`），否则返回 `opts.Prompt`；`run.go:489` 调 `nudgeAfterTurn` 时用它（`personalOptions` 见 `run.go:123`）。
- 验证（运行目录：worktree 根，命令前缀 `TMPDIR=/tmp/sgotmp/gochain`）:
  - `go test -race ./internal/originjudge/ -run TestMaxOutputTokens`（新增：经假 provider 断言请求的 `MaxTokens == 2048`）。
  - `go test -race ./internal/config/ -run 'JudgeThinking|Protected'`：读取、非法值、受保护。
  - `go test -race ./internal/cli/ -run 'TestConfigSetJudgeThinking|TestStallRequest' -v`（输出不得含 `no tests to run`；夹具先配好 `model`）：经 `app.Run` 真实分发 `config set models.judge_thinking bogus` 报错、`off` 成功（受保护键在会话外可写）；`TestStallRequest` 注入/非注入两例。
  - `go test -race ./internal/wiring/ -run 'TestJudgeModelSpec|TestOriginJudgeSpec'`：新 `TestJudgeModelSpec` 覆盖有 `models.judge` 时被覆盖、回退路径被覆盖、未设置时回退为 `minimal`、主模型档位不变；`TestOriginJudgeSpec` 不改即过。
  - 反向验证：上限改回 300（originjudge）；`judgeModelSpec` 忽略新键（wiring）；去掉 `Protected`（config）；`stallRequest` 对注入也返回原文（cli）。
  - 波次末：上述四个包全包 `-race`。
- 完成标准: 测试与反向验证符合预期。
- 依赖: T1（`LatestTypedRequest`）。

### T3 chat go 链

- 文件: 新 `internal/chat/chat_go_chain.go`、`chat_go_chain_test.go`；修改 `chat_go.go`、`chat_nudge.go`、`chat_turn.go`、`chat_input.go`、`chat.go`（一行 `taskPending`）、`steering.go`（仅当回合内 `:nudge` 的调用点需要）、`chat_go_test.go`；`internal/i18n/catalog/{en,zh}/status.ini`、`cmd.ini`（`usage.go`）。
- 既有测试的语义适配（PP1，允许且仅限这些，逐个写进提交说明）：
  - `chat_go_test.go`：`TestRunTurnAutoPush` 中 bare `:go` 的用例（`:643-656`）、`TestGoNoteReachesModelApart`（`:269`）、`TestGoEvidenceInvalidation` 的 compact 分支（`:242`）——这些用例都有规则证据（`plan_open` 或 `promise`），判定替身不会被调用，不能靠替身让链停。适配方式二选一：①经假 provider 的 `onCall` 在推回请求时写入一份已全部完成的计划，使链以 `plan_done` 停，断言停止码；②按新语义调整请求数与下标断言（`TestGoEvidenceInvalidation` 经 `Run` 新建状态，只能用②）。不得删除原断言对推回内容的检查。bare `:go` 子用例若不改即过就不改。
  - 其他 chat 既有测试只允许为 `autoPushGate`、`stallFinding` 替身签名做机械修改。
- 动作:
  1. `chat_go_chain.go` 定义链状态（挂在 `nudgeState.chain`）、停止码、纯函数：

     ```go
     const goChainLimit = 10      // pushes per chain (user 2026-12-01)
     const goNoProgressLimit = 2  // consecutive chain turns without progress
     const ( // stop codes, design D3
         goStopCancelled = "cancelled"; goStopFailed = "failed"; goStopCut = "cut"; goStopUser = "user"
         goStopPending = "pending"; goStopDenied = "denied"; goStopAsks = "asks"; goStopPlanDone = "plan_done"
         goStopLimit = "limit"; goStopNoProgress = "no_progress"; goStopJudgeDone = "judge_done"
         goStopJudgeWait = "judge_wait"; goStopJudgeError = "judge_error"; goStopDone = "done")
     type goChain struct {
         opening, active, stoppedThisChain, withText bool
         pushes, stalls int
         open, base personal.PlanSnapshot // chain-start snapshot; next turn's progress baseline
         stopReq atomic.Bool              // set by a mode-changing :nudge (input goroutine)
         material *goMaterial             // this turn's evidence and judge verdict; reset at turn start
     }
     type goMaterial struct { findings []personal.NudgeFinding; verdict *personal.StallVerdict }
     // goFacts is everything one decision reads.
     type goFacts struct {
         cancelled, exiting, failed, cut, user, pending, denied, asks bool
         cur personal.PlanSnapshot
         toolOK int
         modeOff bool
     }
     // goStopCode returns the stop code of design D3 rows 1-10 in order, "" when the
     // chain may go on. It reads chain only, never changes it (nudgeDecide's
     // pre-check and the exit both call it).
     func goStopCode(c *goChain, f goFacts) string
     // goChainUpdate is what one finished chain turn changes; the exit applies it once.
     type goChainUpdate struct {
         pushes, stalls int
         base           personal.PlanSnapshot
     }
     // decideGoStep is the exit's final decision: (line, push findings) to push, or
     // a stop code. It is pure apart from the returned update, which the caller applies once.
     func decideGoStep(c *goChain, f goFacts, m *goMaterial, steps []string) (line string, push []personal.NudgeFinding, stop string, next goChainUpdate)
     ```

     - `planOwned = c.open.Open > 0 || f.cur.Raw != c.open.Raw`（条目内容不同即本链计划）。
     - `progress`：有本链计划时为 `f.cur.Completed > c.base.Completed || !slices.Equal(f.cur.Steps, c.base.Steps)`；否则为 `f.toolOK > 0`。`goStopCode` 在函数内部算出本回合之后的 stalls（有进展为 0，否则 `c.stalls+1`）再判 `no_progress`，不改 `c`；`decideGoStep` 把同一值放进 `goChainUpdate`。
     - D2 推回内容：规则证据 → 本链计划未完成步骤 `goPlanPrompt` → `verdict` 为 continue 时用其 `Finding`；verdict 为 done/wait/error/canceled/skipped 分别给 `judge_done/judge_wait/judge_error/judge_error/done`；三项都没有为 `done`。`modeOff` 时只看本链计划步骤。
  2. 判定替身：`chatState.stallFinding` 改为 `stallJudge func(ctx, sessionID, result, personal.StallInput) personal.StallVerdict`；新增 `s.judgeStall(ctx, result, in)`：替身非 nil 用替身，否则用 `runner.StallJudge`。`askStall`（auto，按 `Decision == "continue"` 取 `Finding`）与链分支都经它调用。
  3. 开链与回合开始：`goTurn` 在开回合时置 `chain.opening = true`、`chain.withText`；`beginNudgeTurn` 改为返回 `(push, opening bool)`：`opening` 时开链（`active`、`stalls=0`、`stopReq.Store(false)`、`open=base=PlanSnapshot`、`pushes` 不带文字为 1 否则 0、清 `stoppedThisChain`），清 `opening`；其余键盘回合开新链时：若 `chain.active` 则以 `user` 结束链；并且无条件清 `stoppedThisChain`（auto 在下一次键盘输入后恢复）。每回合开始时 `chain.material = nil`。
  4. 判定请求（D7 chat 侧）：`runOneTurn` 只在 `!injected && !push && !opening` 时写 `nudge.request = line`；带文字 `:go` 的请求在 `goTurn` 里用新增私有函数 `appendRequest(old, add string) string`（old 为空返回 add，否则 `old + "\n" + add`）写成 `appendRequest(nudge.request, "（用户追加："+text+"）")`；`askStall` 与链判定在 `nudge.request == ""` 时用 `runner.LatestTypedRequest`。
  5. `nudgeDecide`：`chain.active` 时在 off 返回之前进入链分支——模式不是 off 时取规则证据；以当前已知事实调用 `goStopCode` 预判；预判为空、规则证据为空、本链计划无未完成步骤、模式不是 off 时经 `s.judgeStall` 调用判定（`IgnoreQuota: true`）；结果存入 `chain.material`，不改 `pushes/stalls/base`。链上回合 `nudgeShow` 不显示普通提示行。
  6. `chat_input.go` 加 `taskPending func() bool`，`chat.go` 在设置 `taskNotice` 处、且仅当 `opts.TaskWake != nil` 时赋 `func() bool { return opts.Tasks.HasNotices(sessionID) }`（只查不取；`wake_on_exit` 关闭时 chat 不为通知开回合，不能算待处理）。
  7. 出口（`runOneTurn` 在 `turnEnd`、`backs`、`completed`、`cancelled` 已知之后，原 `autoPushGate` 处）调用 `s.goChainExit(...)`，唯一一处应用 `decideGoStep` 的更新：
     - 事实取值：`failed`=`(runErr != nil && !cancelled) || result.State == personal.RunFailed`；`cut`=`result.Truncated || result.WrapUp != "" || result.EmptyFinal || result.Status == agentcore.RunYielded`；`user`=`len(backs) > 0 || s.hasFollowUp() || chain.stopReq.Load()`；`pending`=`len(s.source.deliveries) > 0 || (s.source.taskPending != nil && s.source.taskPending())`；`denied`=`len(result.DeniedTools) > 0`；`asks`=`personal.NudgeAsks(result.Output) || result.State == personal.RunInputRequired`；`exiting`=`turnEnd.exited`；`cur`=`PlanSnapshot`；`toolOK`=`TurnToolOK(result.TurnID)`。
     - 推回：`pushes++`，`recordNudge(push, nil)`，显示 `status.go.chain_push`，`interruptStopWait()`，返回 `&steerTurn{line, injected: true, push: true}`；`base` 更新为 `cur`。
     - 停止：`RecordNudgeStop(reason, pushes)`（每链一次）；显示停止行（`exiting` 时不显示，`cancelled` 由 Esc/单次 Ctrl-C 引起时显示）；`chain.active=false`、`stoppedThisChain=true`；有 `backs` 时继续走原有 backs 逻辑。
     - SIGINT 分支（`chat_turn.go:395-402`）与 `turnEnd.exited` 分支在返回前若 `chain.active` 则记 `cancelled` 并结束链，不显示。
  8. auto：`autoPushGate` 加参数 `hasFollowUp`，排队时不推（auto 与链共用）；`decideAutoPush` 在 `chain.stoppedThisChain` 时返回空。
  9. `runNudgeCommand`：参数合法且模式确实改变时无条件 `chain.stopReq.Store(true)`（原子，不读 `chain.active`；开链时清零，所以提示符处的改动不影响下一条链）。
  10. 显示与文案：
      - 推回行：`s.render.Hint("⚠ " + nudgeHintText(push) + " " + T("status.go.chain_push", {n, limit}))`，键值以 ` · ` 开头（与现有 `status.nudge.auto` 一致），zh `· :go 继续中（第 {n}/{limit} 次）`，en `· :go continuing ({n}/{limit})`。
      - 停止行：`plan_done`、`judge_done`、`done` 用 `s.render.Hint`，其余用 `s.render.Notice`；文字为 `⏹ ` + `T("status.go.stopped", {reason: T("status.go.reason.<code>")})`，zh 模板 `:go 已停止：{reason}`，en `:go stopped: {reason}`（catalog 用 gookit/i18n ReplaceMode，占位符写 `{name}`）；原因 zh/en：cancelled 已取消/cancelled、failed 回合失败/the turn failed、cut 回合被截断或收尾/the turn was cut short、user 你插话、排队或改了模式/you queued, inserted or changed the mode、pending 有新消息或任务通知待处理/a message or task notice is waiting、denied 有工具调用被拒绝/a tool call was denied、asks 模型在等你回答/the model asks you、plan_done 计划已完成/the plan is done、limit 已推满 10 次/reached 10 pushes、no_progress 连续 2 次没有进展/no progress twice in a row、judge_done 判定模型认为已做完/the judge says it is done、judge_wait 判定模型认为在等你/the judge says it waits for you、judge_error 判定失败/the judge failed、done 没有可继续的内容/nothing left to continue。
      - `cmd.ini` 中英 `summary.go`（改为“让模型持续继续，最多 10 次”）与 `usage.go`：改为“开一条推回链，最多 10 次，在计划完成、模型提问、连续 2 次无进展、你插话/排队/改模式/Esc 时停”，保留示例。
- 验证（运行目录：worktree 根，命令前缀 `TMPDIR=/tmp/sgotmp/gochain`）:
  - `go test -race ./internal/chat/ -run 'TestGoStopCode|TestDecideGoStep|TestGoChain|TestAutoPushGate|TestDecideAutoPush|TestGoTurn|TestNudgeDecide|TestRunTurn|TestGoNote|TestGoEvidence|TestNudgeRequest'`
  - 新单测（`chat_go_chain_test.go`，名字以 `TestGoStopCode`、`TestDecideGoStep`、`TestGoChain` 开头）：推回顺序与不受分桶；D3 每个码一例（含 `RunFailed` 无 runErr、`EmptyFinal`、`RunInputRequired`）；`stalls` 累计与归零、每回合重取基线、只改说明文字不算进展；SF1 旧计划（`open.Open==0` 且 Raw 未变 → 不算本链计划）；同文字新计划（Raw 变）算本链计划；无计划以 `toolOK` 计进展；`goOpening` 与排队/插话回合区分；`go_stopped` 每链一次；链停后 auto 不推；`:nudge off` 只用计划步骤；预判不改状态；出口重查 Tab 排队；扣下的 session 消息不计 `pending`、`taskPending` 计入；`stopReq` 开链清零；`:go 文字` 追加请求与 `nudge.request` 为空时用 `LatestTypedRequest`；Esc 取消显示停止行、退出不显示；`:go` 链停止后下一次键盘输入 auto 恢复推回；推回行与停止行渲染后的文字不含 `{`（断言具体中文串）；`wake_on_exit` 关闭（`taskWake == nil`）时有通知也不计 `pending`。
  - 反向验证：去掉“链停后 auto 不推”、去掉出口排队检查、扣下消息计入 `pending`、`stopReq` 开链不清零、`go_stopped` 记两次、去掉问句停止（`asks`），对应单测失败。
  - 波次末：`go test -race ./internal/chat/` 与 `go test -race ./internal/i18n/ -run TestCatalogParity`。
- 完成标准: 测试与反向验证符合预期；`chat_go.go`、`chat_turn.go` 均不超过 1000 行；既有测试只有上面列明的适配。
- 依赖: T1。

### T4 ptye2e ⑬–⑱ 与假模型

- 文件: 新 `test/ptye2e/fakellm_gochain_test.go`（`goplan` 模式的实现，`fakellm_test.go` 的 `switch` 只加一行分派）、新 `test/ptye2e/chat_go_chain_test.go`；`test/ptye2e/chat_nudge_test.go`（仅 PP1 的既有场景适配）。
- 既有场景的语义适配（PP1，允许且仅限这些）：`chat_nudge_test.go` 的 ②（`:260-275`）、③（`:276-311`）、⑦ 中 `:go during a turn`（`:386-400`）——断言改为“第一推回回合内容不变，链随后以某个停止码停下”（屏幕出现 `⏹`），不删除原有内容断言。
- 动作:
  1. `goplan` 模式（新文件）：字段 `GoPlanSteps int`、`GoPlanStall bool`、`GoPlanDenyTool bool`、`GoPlanOnce bool`。普通回合：`GoPlanOnce` 为真且会话已写过计划时不写，否则第一步写 `GoPlanSteps` 步计划（第一步 in_progress），回答 `Reply`（承诺继续）。用户消息以 `[收工检查]`、`[继续]` 开头的回合：`GoPlanDenyTool` 时先调用一个需要审批的工具（参照 `chat_approval_test.go` 的工具与配置）；`GoPlanStall` 为假时用 `update_plan` 把下一步标为 completed（全部完成时回答不含问句），为真时只回答。
  2. 场景（顶层测试 `TestChatGoChain`，子测试编号 ⑬–⑱；屏幕判断停止行，结束后 `suga inspect trace --json` 检查 `nudge` 事件 `action=go_stopped` 的 reason）：
     - ⑬ 3 步 → `plan_done`；
     - ⑭ `GoPlanStall` → `no_progress`；
     - ⑮ 推回回合中 Tab 排队 → `user`，排队消息运行后不再推；
     - ⑯ 12 步 → `limit`（`pushes=10`）；
     - ⑰ `GoPlanOnce`：第一个任务把计划推到完成（停于 `plan_done`），再输入新任务（假模型不写新计划、计划全部完成后推回回合不调用 `update_plan`、回答承诺继续）后 `:go`：不以 `plan_done` 停，预期两回合后以 `no_progress` 停；
     - ⑱ `GoPlanDenyTool`，审批时拒绝 → `denied`。
- 验证（运行目录：worktree 根）:
  - `TMPDIR=/tmp/sgotmp/gochain go test -tags ptye2e ./test/ptye2e/ -run 'TestChatGoChain|TestChatGoNudge' -count=1`（`TestChatGoNudge` 是 `chat_nudge_test.go:248` 的现有顶层测试）。
  - 反向验证（各一次）：去掉 10 次上限（⑯）、去掉无进展停止（⑭）、去掉计划完成停止（⑬）、排队不结束链（⑮）、`planOwned` 恒为真（⑰）、去掉 `denied` 检查（⑱）。
  - 波次末：`make smoke-go`（Linux 容器；Makefile 跑整个包，无需改）。
- 完成标准: 六个场景与适配后的既有场景通过、反向验证失败符合预期，`make smoke-go` 通过；两个新文件与 `fakellm_test.go` 均不超过 1000 行。
- 依赖: T3。

### T5 文档同步面

- 文件: `README.md`、`README.zh-CN.md`、`skills/suga-guide/references/chat.md`、`skills/suga-guide/references/config.md`、`CHANGELOG.md`。
- 动作: `:go` 说明改为“开推回链”，列停止条件与 10 次上限；配置表加 `models.judge_thinking`（受保护；各 provider 档位不同，command-code 无 `minimal`）；`models.judge` 一行注明外部来源裁决上限 2048；CHANGELOG「未发布」加新增与修复各条（含 auto 出口排队修复、`--injected` 判定请求）。
- 验证（运行目录：worktree 根）: `grep -n "judge_thinking\|:go" README.md README.zh-CN.md skills/suga-guide/references/chat.md skills/suga-guide/references/config.md CHANGELOG.md` 各有对应条目；`git diff --stat` 只含这五个文件。
- 完成标准: 五处文档与实现一致；文档无内部主机名或用户目录。
- 依赖: T2、T3。

### T6 全量、Windows、真实 provider、合并与清理（我执行）

- 文件: 无新业务文件；主机脚本放 `tmp/suga-gochain/`；计划文档追加 T6 记录。
- 动作:
  1. 审查 T1–T5 diff（先看 `--stat` 删除行，grep 调用点确认接线）。
  2. 容器（运行目录：worktree 根，`TMPDIR=/tmp/sgotmp/gochain`）：`go test -race ./...`、`staticcheck ./...`、`make smoke-go`。
  3. 主机 job（运行目录：WP 根，脚本 `tmp/suga-gochain/win-verify.ps1` 在 `%TEMP%` 下 autocrlf clone worktree 分支后执行）：Windows `go test ./...` 与 `make smoke-go`。
  4. 真实 provider：
     - stall 评测：临时配置 `models.judge: command-code/deepseek-v4.1-flash` 加 `models.judge_thinking: off`，holdout 跑 1 次，记录耗时与空回复数；
     - chat `:go`：用伪终端 job 驱动真实二进制跑一个带计划的小任务，确认推回多次并以停止行结束、trace 有 `go_stopped`；做不到时在交付说明写 UNVERIFIED_REAL_ENV。
  5. 合并：主机 job 检查 main 干净 → `git -C inhere-tools/suga merge --no-ff -F <主机绝对路径> feat/go-chain` → `merge-base --is-ancestor` 为 0 后才收尾：关 issue（7gij、rir2、7fux、dlzl）、提交 tracker、删 worktree 与分支、标 plan done。
- 验证: 每步命令输出保存在 `tmp/suga-gochain/`；`is_ancestor=0`。
- 完成标准: 目标与完成定义 1–6 全部满足；完成总结 ≤8 行写进计划。
- 依赖: T1–T5。

## 回滚与恢复

- 每个任务一个提交；任务失败时在 worktree 内 `git revert` 该任务提交（不 reset）。
- 合并后发现问题：revert 合并提交；`models.judge_thinking` 删除后成为未知键（CHANGELOG 写明）。
- 恢复点：main `f35369b1`（计划提交后以计划提交为准）；worktree 删除前确认 `is_ancestor=0`。

## 人工 Gate

1. 计划批准（评审后）。批准时披露：执行者 T1–T5 为 sonnet 子 agent（容器），T6 为我；仪式成本。
2. 执行请求：逐项覆盖“范围、排除项与授权”一节“授权”列出的全部动作（worktree、本地提交、子 agent 调用 provider、Windows 主机 job、真实 provider 评测与 chat `:go`、合并到本地 main 与清理、关 issue 与 tracker 提交）。
3. 推送、发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1 开链 | T3 | chat 单测（`goOpening`、开链计数、`stopReq` 清零）、⑬ |
| D2 推回内容 | T1（`StallJudge`、`IgnoreQuota`）、T3 | personal 与 chat 单测 |
| D3 停止条件 | T1（快照、工具计数）、T3、T4 | chat 单测每码一例、⑬–⑱ |
| D4 唯一决定点与记录 | T1（`RecordNudgeStop`）、T3 | 预判不改状态、`go_stopped` 每链一次 |
| D5 上限 | T2 | originjudge 单测 |
| D6 思考档位 | T2 | config、wiring 单测 |
| D7 判定请求 | T1、T2、T3 | personal、cli、chat 单测 |
| 待确认③ auto 出口排队 | T3 | chat 单测 |
| 文档 | T5 | grep |
| 全量与合并 | T6 | 全量命令、`is_ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T6 的完成标准全部满足，合并到本地 main 并清理；完成总结 ≤8 行。
- 剩余工作：suga-c6v2、suga-7jbc、suga-s618 不在本计划；设计已知残余（R2-10、R2-11）与出口读取投递是一次快照（之后到达的投递会让链多推一回合，PP17）不处理。

批准记录：2026-12-01 用户原话“接受 Q1 风险，批准计划 0.3，开始实施”。批准请求披露了第 2 轮 spec 的阻断 Q1（文案占位符写法）及其在 0.3 的修正、0.3 全部纠正未复核、仪式成本（两轮两轴，报告 446 行，计划 355 行）与执行分工（T1–T5 sonnet 子 agent，T6 监督会话）。评审 ledger 状态 `RISK_ACCEPTED`（accepted_blocker_ids: Q1）。授权“范围、排除项与授权”一节逐项列出的动作；推送、发版另行授权。

## 实施记录（2026-12-01）

- T1–T5：382d72f4、ad80b55e、0f371452、abb9aadf、1594fbcc（sonnet 子 agent，各附反向验证）；监督会话审查 diff 与链出口接线。
- 容器：`go test -race ./...`、`go vet`、staticcheck 0 问题；`make smoke-go`（整个 test/ptye2e，T4 后，T5 只改文档）通过。
- Windows（autocrlf clone，1594fbcc）：`go test ./...` 与 `make smoke-go` 通过。
- 真实 provider：停滞判定 holdout 22 例×3，`models.judge: command-code/deepseek-v4.1-flash`、`judge_thinking: off`，65/66 判对，1 次 20s 超时（网络），中位 1.9s / 385 tokens（之前 2.4s / 461）。
- 未经真实环境验证（UNVERIFIED_REAL_ENV）：交互式 chat `:go` 链只用假模型 ptye2e（⑬–⑱）验证，未用真实 provider 跑。
- 合并：446d7dac（主机 merge，is_ancestor=0）。

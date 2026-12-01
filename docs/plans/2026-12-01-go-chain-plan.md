<!-- template_id: plan; template_version: 1.3.1 -->
# chat `:go` 持续推回与判定小修 实施计划

> 状态：Draft 0.1 / 待评审
> issue：suga-7gij（主）、suga-rir2、suga-7fux、suga-dlzl

- 思考模式：RIGOROUS；expansion_policy=DEFER_OR_REQUEST。
- 核心目标：按已批准设计 0.3 落地 go 链（`:go` 一次推到完成、提问、无进展、用户介入或 10 次为止），以及 D5–D7 三个判定小修。
- scope freeze：只做设计 0.3 的范围；设计非目标与“待确认事项”里的已知残余、suga-c6v2、suga-7jbc、suga-s618 不进计划。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮；第 2 轮仍有阻断时交用户三选一。报告与 ledger 在 `docs/review/2026-12-01-go-chain-plan/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-01 | Claude | 初稿 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 目标与完成定义

1. go 链（设计 D1–D4）：
   - `decideGoStep`、`goStopCode` 的单测覆盖设计“验证”一节 chat 部分的每一项（推回顺序、D3 每个原因码、进展基线、本链计划、预判不改状态、`go_stopped` 每链一次、链停后 auto 不推、`:nudge off` 只用计划步骤、`stopReq`）；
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
  - `internal/cli/run.go`（注入 run 的判定请求）、`nudge_test.go`。
  - `internal/chat/`：新文件 `chat_go_chain.go`、`chat_go_chain_test.go`；修改 `chat_go.go`、`chat_nudge.go`、`chat_turn.go`、`steering.go`（`:nudge` 置 `stopReq` 的调用点）、`chat_go_test.go`。
  - i18n：`internal/i18n/catalog/{en,zh}/status.ini`。
  - `test/ptye2e/chat_nudge_test.go`（或新文件 `chat_go_chain_test.go`）、`fakellm_test.go`（新模式 `goplan`）。
  - 文档：`README.md`、`README.zh-CN.md`、`skills/suga-guide/references/{chat,config}.md`、CHANGELOG「未发布」。
- 排除：
  - 设计非目标与已知残余；ACP、run 的推回次数、`:nudge auto` 的上限不改；
  - 存储 schema、`pkg/agentcore` 公开接口不改；
  - 发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求将覆盖：主机建 worktree `.worktrees/gochain`（分支 `feat/go-chain`）、本地提交、合并到本地 main 与清理。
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
  - 分层：`pkg/agentcore` 不依赖 `internal/*`；单文件不超过 1000 行（`chat_go.go` 375、`chat_turn.go` 486、`providers.go` 758 行）。
  - 只暂存本任务的文件，提交前核对 `git diff --cached --name-only`；禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 首个提交不晚于开始后 20 分钟；用 `--sync`，不起空等的后台任务。
  - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里。
  - 新增的既有测试改动只允许为适配新签名的机械修改，逐个写进提交说明。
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

- 文件: `internal/personal/nudge.go`、`nudge_stall.go`、`turn_prompt.go`、`trace.go`（仅当 `go_stopped` 需要显示分支），对应 `_test.go`。
- 动作:
  1. `nudge.go` 新增：

     ```go
     // PlanSnapshot is the session's latest plan as the go chain compares it.
     type PlanSnapshot struct {
         Exists    bool     // the session has a decodable plan
         Steps     []string // step texts in order (explanation not included)
         Open      int      // pending + in_progress
         Completed int
     }
     func (r *Runner) PlanSnapshot(ctx context.Context, sessionID string) PlanSnapshot
     // TurnToolOK counts the turn's tool calls that went through (NudgeToolCall.OK).
     func (r *Runner) TurnToolOK(ctx context.Context, sessionID, turnID string) int
     const NudgeActionGoStopped = "go_stopped"
     // RecordNudgeStop writes kind=nudge,name=go with attrs action=go_stopped, reason, pushes.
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
  4. 若 `suga inspect trace` 的 `nudgeTraceParts` 对未知 action 显示异常，加 `go_stopped` 分支（reason、pushes）。
- 验证（运行目录 worktree 根）：
  - `TMPDIR=/tmp/sgotmp/gochain go test -race ./internal/personal/ -run 'PlanSnapshot|TurnToolOK|RecordNudgeStop|StallJudge|StallFinding|LatestTypedRequest|TurnPrompt'`
  - 单测：`PlanSnapshot` 无计划/有未完成/全部完成三例；`IgnoreQuota` 在分桶已满时仍判定、其他筛查（无成功工具、问句、截断）仍拦；`StallJudge` 的 continue/done/wait/error/skipped 五例；`StallFinding` 既有测试不改即过；`LatestTypedRequest` 跳过注入与 rewind 条目、与 `turnPrompt` 注入分支一致。
  - 反向验证：`IgnoreQuota` 同时跳过“成功工具调用”筛查，对应单测失败。
  - 波次末：`go test -race ./internal/personal/`。
- 完成标准: 上述测试通过，`StallFinding` 与 `turnPrompt` 的既有测试不改即过，提交说明含反向验证结果。
- 依赖: 无。

### T2 判定小修（D5、D6、D7 run 侧）

- 文件: `internal/originjudge/judge.go`、`judge_test.go`；`internal/config/providers.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go` 与读取测试；`internal/wiring/runtime_build.go` 与其测试；`internal/cli/run.go`、`nudge_test.go`（或 `run` 的测试文件）。
- 动作:
  1. D5：`maxOutputTokens = 2048`，注释说明理由（带思考的判定模型把 300 全用于思考，见 stalljudge 同名常量）。
  2. D6：
     - `ModelSettings` 加 `JudgeThinking string`，`ReadModelSettings` 读 `models.judge_thinking` 并经 `ParseThinking` 校验，非法值返回 `models.judge_thinking: <ParseThinking 的错误>`。
     - 注册表加 `{Pattern: "models.judge_thinking", Type: ConfigTypeEnum, Writable: true, Protected: true, ...}`，读取器加显式分支（`suga config get/set` 能读写、`set` 非法值被拒）；`settings_protected_test.go` 分类表加一行。
     - `judgeModelSpec`：`settings.JudgeThinking != ""` 时，`models.judge` 分支与回退分支都把 `spec.Thinking` 设为它；未设置时行为不变。
  3. D7（run）：`run.go` 调 `nudgeAfterTurn` 前，`opts.Injected` 为真时判定请求改为 `runner.LatestTypedRequest(ctx, sessionID)`，否则仍为 `opts.Prompt`。
- 验证:
  - `go test -race ./internal/originjudge/ -run MaxOutput`（新增：经假 provider 断言请求的 `MaxTokens == 2048`）。
  - `go test -race ./internal/config/ -run 'JudgeThinking|Protected'`：读取、非法值、受保护。
  - `go test -race ./internal/wiring/ -run JudgeModelSpec`：有 `models.judge` 时被覆盖、回退路径被覆盖、未设置时回退为 `minimal`、主模型档位不变。
  - `go test -race ./internal/cli/ -run 'Nudge.*Injected|Injected.*Stall'`：`--injected` 时判定收到最近键盘请求，非注入时收到原文。
  - 反向验证：上限改回 300（originjudge 单测失败）；`judgeModelSpec` 忽略新键（wiring 单测失败）；去掉 `Protected`（config 单测失败）；`--injected` 仍传原文（cli 单测失败）。
  - 波次末：上述四个包全包 `-race`。
- 完成标准: 测试与反向验证符合预期；`suga config set models.judge_thinking bogus` 报错（单测经真实分发覆盖）。
- 依赖: T1（`LatestTypedRequest`）。

### T3 chat go 链

- 文件: 新 `internal/chat/chat_go_chain.go`、`chat_go_chain_test.go`；修改 `chat_go.go`、`chat_nudge.go`、`chat_turn.go`、`steering.go`、`chat_go_test.go`；`internal/i18n/catalog/{en,zh}/status.ini`。
- 动作:
  1. `chat_go_chain.go` 定义链状态并挂在 `nudgeState.chain`：

     ```go
     const goChainLimit = 10      // pushes per chain (user 2026-12-01)
     const goNoProgressLimit = 2  // consecutive chain turns without progress
     // stop codes (design D3)
     const (goStopCancelled = "cancelled"; goStopFailed = "failed"; goStopCut = "cut"; goStopUser = "user"
            goStopPending = "pending"; goStopDenied = "denied"; goStopAsks = "asks"; goStopPlanDone = "plan_done"
            goStopLimit = "limit"; goStopNoProgress = "no_progress"; goStopJudgeDone = "judge_done"
            goStopJudgeWait = "judge_wait"; goStopJudgeError = "judge_error"; goStopDone = "done")
     type goChain struct {
         opening, active, stoppedThisChain bool
         withText bool
         pushes, stalls int
         open personal.PlanSnapshot // snapshot at chain start (本链计划)
         base personal.PlanSnapshot // baseline for the next turn's progress
         stopReq atomic.Bool        // set by a mode-changing :nudge during a turn
     }
     // goFacts is everything one decision reads; goStopCode is pure.
     type goFacts struct { cancelled, exiting, failed, cut, user, pending, denied, asks bool
                           planOwned bool; cur personal.PlanSnapshot; progress bool; pushes, stalls int }
     func goStopCode(f goFacts) string // "" when the chain may go on; rows in design D3 order
     ```

     `planOwned = open.Open > 0 || !slices.Equal(cur.Steps, open.Steps)`；`progress` 在有本链计划时为 `cur.Completed > base.Completed || !slices.Equal(cur.Steps, base.Steps)`，否则为 `TurnToolOK > 0`。`stalls` 先按本回合进展更新（有进展归零，否则加一）再参与 `no_progress` 判断。
  2. 开链：`goTurn` 在开回合时置 `chain.opening = true`、`chain.withText`；`beginNudgeTurn` 看到 `opening` 就开链（`active`、`stalls=0`、`stopReq.Store(false)`、`open=base=PlanSnapshot`、`pushes` 不带文字为 1 否则 0），清 `opening`；其余键盘回合开新链时若 `chain.active` 则以 `user` 结束链；injected 非推回回合开始时若 `chain.active` 则以 `pending` 结束链。新键盘链清 `stoppedThisChain`。
  3. `nudgeDecide`：`chain.active` 时在 off 返回之前进入链分支——模式不是 off 时取规则证据；以当前已知事实调用 `goStopCode` 预判（`cancelled/exiting/user` 取当时值）；预判为空、没有规则证据、本链计划没有未完成步骤、模式不是 off 时，调用 `StallJudge`（`IgnoreQuota: true`，请求见第 6 项）；结果存为本回合材料，不改 `pushes/stalls/base`。链上回合 `nudgeShow` 不显示普通提示行。
  4. 出口（`runOneTurn` 在 `turnEnd`、`backs`、`completed`、`cancelled` 已知之后，原 `autoPushGate` 处）调用 `s.goChainStep(...)` 终判，唯一一处更新 `pushes/stalls/base`：
     - 事实取值：`failed`=`runErr != nil` 且非取消；`cut`=`Truncated || WrapUp != "" || EmptyFinal || Status == RunYielded`；`user`=`len(backs) > 0 || hasFollowUp() || chain.stopReq.Load()`；`pending`=`len(source.deliveries) > 0 || (source.taskWake != nil && len(source.taskWake) > 0)`；`denied`=`len(result.DeniedTools) > 0`；`asks`=`NudgeAsks(result.Output) || result.State == RunInputRequired`；`exiting`=`turnEnd.exited`。
     - 停止码为空时按设计 D2 取推回内容（规则证据 → 本链计划步骤 `goPlanPrompt` → 判定 continue）；判定 done/wait/error/canceled/skipped 分别映射 `judge_done/judge_wait/judge_error/judge_error/done`；推回：`pushes++`，`recordNudge(push, nil)`，显示 `status.go.chain_push`，`interruptStopWait()`，返回 `&steerTurn{line, injected: true, push: true}`。
     - 停止：`RecordNudgeStop(reason, pushes)`（每链一次）、非 `cancelled` 时显示 `status.go.stopped.<code>`、`chain.active=false`、`stoppedThisChain=true`；有 `backs` 时继续走原有 backs 逻辑。
     - SIGINT 分支（`s.ctx.Err() != nil`）与 `turnEnd.exited` 分支在返回前若 `chain.active` 则以 `cancelled` 记录结束（不显示）。
  5. auto：`autoPushGate` 加参数 `hasFollowUp`，排队时不推（auto 与链共用）；`decideAutoPush` 在 `chain.stoppedThisChain` 时返回空。
  6. 判定请求：`runOneTurn` 记 `nudge.request` 时，带文字 `:go` 的回合改为 `appendRequest(old, "（用户追加："+text+"）")`（old 为空时只用追加）；`askStall` 与链判定在 `nudge.request == ""` 时用 `runner.LatestTypedRequest`。
  7. `runNudgeCommand`：参数合法且模式确实改变时，若 `chain.active` 则 `chain.stopReq.Store(true)`（提示符处执行时链不活跃，不影响）。
  8. i18n 中英：`status.go.chain_push`（`⚠ {evidence} · :go 继续中（第 {n}/10 次）`）与 13 个 `status.go.stopped.<code>`（`cancelled` 不显示，不需要文案）。
- 验证:
  - `go test -race ./internal/chat/ -run 'GoChain|GoStop|AutoPushGate|DecideAutoPush|GoTurn'`：设计“验证”一节 chat 部分逐项（推回顺序与不受分桶；D3 每个码一例；`stalls` 累计与归零、每回合重取基线、只改说明不算进展；SF1 旧计划；链上改计划算进展；无计划以成功工具计进展；`goOpening` 与排队/插话回合区分；`go_stopped` 每链一次；链停后 auto 不推；`:nudge off` 只用计划步骤；预判不改状态；出口重查 Tab 排队；扣下的 session 消息不计 `pending`；`stopReq` 开链清零；`:go 文字` 追加请求）。
  - 反向验证：去掉“链停后 auto 不推”、去掉出口排队检查、扣下消息计入 `pending`、`stopReq` 开链不清零、`go_stopped` 记两次，对应单测失败。
  - 波次末：`go test -race ./internal/chat/`。
- 完成标准: 测试与反向验证符合预期；`chat_go.go`、`chat_turn.go` 均不超过 1000 行；chat 既有测试除 `autoPushGate` 签名的机械修改外不改即过。
- 依赖: T1。

### T4 ptye2e ⑬–⑱ 与假模型

- 文件: `test/ptye2e/fakellm_test.go`、`test/ptye2e/chat_nudge_test.go` 或新文件 `test/ptye2e/chat_go_chain_test.go`；`Makefile`（仅当 smoke-go 的 `-run` 需要加新名字）。
- 动作:
  1. `fakellm_test.go` 新模式 `goplan`：普通回合第一步写 `GoPlanSteps` 步计划（第一步 in_progress），回答 `Reply`；用户消息以 `[收工检查]`、`[继续]` 开头的回合：`GoPlanStall` 为假时用 `update_plan` 把下一步标为 completed（全部完成时回答不含问句），为真时只回答；`GoPlanDenyTool` 为真时推回回合先调用一个需要审批的工具。
  2. 场景（屏幕判断停止行，结束后 `suga inspect trace --json` 检查 `nudge` 事件）：⑬ 3 步 `plan_done`；⑭ `GoPlanStall` `no_progress`；⑮ 推回回合中 Tab 排队 → `user`，排队消息运行后不再推；⑯ 12 步 → `limit`（`pushes=10`）；⑰ 先跑完一个 2 步计划，再开新任务 `:go`，第一回合后不出现 `plan_done`；⑱ 推回回合的工具被人工拒绝 → `denied`（审批交互参照 `chat_approval_test.go`）。
  3. 场景加入 `make smoke-go`。
- 验证:
  - `TMPDIR=/tmp/sgotmp/gochain go test -tags ptye2e ./test/ptye2e/ -run 'GoChain' -count=1`。
  - 反向验证（各一次）：去掉 10 次上限（⑯）、去掉无进展停止（⑭）、去掉计划完成停止（⑬）、排队不结束链（⑮）、不区分本链计划（⑰）、去掉 `denied` 检查（⑱）。
  - 波次末：`make smoke-go`（Linux 容器）。
- 完成标准: 六个场景通过、各自反向验证失败符合预期，`make smoke-go` 通过。
- 依赖: T3。

### T5 文档同步面

- 文件: `README.md`、`README.zh-CN.md`、`skills/suga-guide/references/chat.md`、`skills/suga-guide/references/config.md`、`CHANGELOG.md`。
- 动作: `:go` 说明改为“开推回链”，列停止条件与 10 次上限；配置表加 `models.judge_thinking`（受保护；各 provider 档位不同，command-code 无 `minimal`）；`models.judge` 一行注明外部来源裁决上限 2048；CHANGELOG「未发布」加新增与修复各条（含 auto 出口排队修复、`--injected` 判定请求）。
- 验证: `grep -n "judge_thinking\|:go" README.md README.zh-CN.md skills/suga-guide/references/chat.md skills/suga-guide/references/config.md CHANGELOG.md` 各有对应条目；`git diff --stat` 只含这五个文件。
- 完成标准: 五处文档与实现一致；中文文档无内部主机名或用户目录。
- 依赖: T2、T3。

### T6 全量、Windows、真实 provider、合并与清理（我执行）

- 文件: 无新业务文件；主机脚本放 `tmp/suga-gochain/`；计划文档追加 T6 记录。
- 动作:
  1. 审查 T1–T5 diff（先看 `--stat` 删除行，grep 调用点确认接线）。
  2. 容器：`go test -race ./...`、staticcheck、`make smoke-go`。
  3. 主机 job：Windows `go test ./...` 与 `make smoke-go`（autocrlf clone）。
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
2. 执行请求：覆盖 worktree、本地提交、合并到本地 main 与清理。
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
- 剩余工作：suga-c6v2、suga-7jbc、suga-s618 不在本计划；设计已知残余（R2-10、R2-11）不处理。

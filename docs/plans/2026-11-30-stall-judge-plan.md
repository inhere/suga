<!-- template_id: plan; template_version: 1.3.1 -->
# 中途停下判定（stall judge）实施计划

> 状态：Draft 0.1 / 待人工计划批准

- 思考模式：RIGOROUS。
- 核心目标：按已批准设计 0.3 落地 stall 判定。run 与 chat auto 在过滤后没有可推证据时调用小模型判定，判 `continue` 就推回；`:go` 兜底；判定事件可观测；外部来源裁决行为不变。
- scope freeze：只做设计 0.3 的范围；设计非目标（ACP 判定、跟随 `:model`、超时可配、扩 promise 词表）不进计划。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮。报告与 ledger 在 `docs/review/2026-11-30-stall-judge-plan/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 目标与完成定义

1. 外部来源裁决等价：抽取 `judgecall` 前补的 characterization 用例在基线上通过，抽取后不改即过；`internal/originjudge`、`internal/wiring` 现有测试不改即过。
2. `stall` 判定：
   - 初筛各条件、严格解析、理由清洗、`NudgePushes` 分支各有单测；
   - run 推回循环用假判定测到“continue 推回且受 2 次封顶、error 不推回、`--verify` 下仍判定”；
   - 判定事件 `kind=nudge,name=judge` 写入，`suga inspect trace` 能显示。
3. chat：
   - auto 门控通过才判定；判定期间显示转圈；steering 开时 Esc 取消且不退出；判定后若排队了消息或改了模式，就放弃推回；
   - `:go` 兜底按设计边界工作；
   - ptye2e 四个场景加入 `make smoke-go`，Linux 与 Windows 都通过，每个场景反向验证一次。
4. `agents.nudge_judge`：缺省 `on`，可读可写，非法值写入前被拒。
5. 评测：`scripts/eval/stalljudge/cases.json` 至少 20 例，在主机配置下跑 3 次满足设计 D6 验收；另用真实 provider 跑一次 `suga run`，判定事件写入。
6. 文档同步面按设计一节完成；全量 `-race`、staticcheck、smoke、Windows 全量通过后合并到本地 main。

## 范围、排除项与授权

- 范围（设计“架构”的文件落点）：
  - 新包：`internal/judgecall/`、`internal/stalljudge/`。
  - `internal/originjudge/judge.go`、`judge_test.go`：改为调用 `judgecall`，并补 characterization 用例。
  - `internal/personal/`：
    - 新文件 `nudge_stall.go`、`nudge_stall_test.go`；
    - 修改 `nudge_rules.go`（常量）、`nudge_push.go`、`nudge_push_test.go`、`runner.go`（配置字段）、`trace.go`（`nudgeTraceParts`）、`store/types.go`（事件说明）；
    - 包注释 `nudge.go`。
  - `internal/config/`：`agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`。
  - `internal/wiring/`：
    - `runtime_build.go`：`originJudgeSpec` 改名为 `judgeModelSpec`，新增 `newStallJudge`；
    - `runtime.go`：注入 Runner；
    - 新文件 `stall_judge_eval_test.go`（`//go:build judgeeval`）。
  - `internal/cli/nudge.go`、`nudge_test.go`、`run.go`（传入 prompt）。
  - `internal/chat/`：`chat_turn.go`、`chat_nudge.go`、`chat_go.go`、`chat_go_test.go`、`steering.go`（只读方法）。
  - i18n：`internal/i18n/catalog/{en,zh}/status.ini`。
  - `test/ptye2e/chat_nudge_test.go`、`fakellm_test.go`（只追加）。
  - `scripts/eval/stalljudge/cases.json`（新）。
  - 文档：
    - `README.md`、`README.zh-CN.md`、`docs/usage/gofer-personal-agent.md`；
    - `skills/suga-guide/references/{chat,rules,config}.md`；
    - CHANGELOG「未发布」。
- 排除：
  - 设计非目标；
  - ACP（`internal/acpserver`）不改；
  - 存储 schema、审批语义、`pkg/agentcore` 公开接口不改；
  - 发版、推送、安装。
- 授权：批准本计划只授权进入实施请求。执行请求（Gate 2）将覆盖：
  - 主机建 worktree `.worktrees/stalljudge`，分支 `feat/stall-judge`；
  - 本地提交、rebase；
  - 合并到本地 main，合并后清理。
- `host_or_non_offline_action=REQUIRED`。下列动作都不推送、不发布：
  - 主机建 worktree、合并与清理（gofer exec job）；
  - 子 agent 调用模型 provider，评测与真实 provider 验证调用判定模型（联网，产生费用）；
  - 主机读取 trace 抽样、Windows 测试与 smoke；
  - staticcheck 首次下载模块。

## 输入与批准证据

- 设计：`docs/design/2026-11-30-stall-judge-design.md`，Draft 0.3。
  - 0.3 内容提交：`39c93691`。
  - ledger：`79a3ab22`。
  - 批准记录随本计划同一提交写入。
- 批准原话（2026-11-30）：“Q1 开，Q2 接受，批准设计 0.3，写实施计划”。
  - 批准请求披露了 0.3 未复核修订与仪式成本。
  - Q1 即 `agents.nudge_judge` 缺省 `on`；Q2 即接受 `:go` 兜底。
- 设计评审：`docs/review/2026-11-30-stall-judge/`，两轴两轮，ledger PASS。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 调小模型拿严格单行 JSON | `originjudge.Judge` 的流式收集与 `parseVerdict`（`judge.go:83-150`） | 部分 | 抽出 `judgecall` 共用 | MINIMAL_NEW_MODULE | 包内私有且字段写死，第二个调用方无法复用 | 两处共用一份；originjudge 等价靠 characterization |
| CAP-10 | 停下判定的提示词、输入裁剪与 decision 校验 | `originjudge`、`personal` | 否 | 放进 personal 会让领域包直接拼提示词 | MINIMAL_NEW_MODULE | 与 originjudge 同构的领域包（设计“架构”） | 功能删除时整包删除 |
| CAP-02 | 判定模型选型与延迟构建 | `originJudgeSpec`（`runtime_build.go:123`）、`newOriginJudge`（`:95`） | 部分 | `originJudgeSpec` 改名为 `judgeModelSpec` 共用；另写 `newStallJudge`，构建方式相同 | OWNER_EXTENSION | `newOriginJudge` 受 `tools.origin_judge.enabled` 牵连（设计 PF12） | 选型一份，开关各自独立 |
| CAP-03 | 收工证据、额度、记录 | `NudgeFindings`、`NudgePushes`、`NudgePushBucket`、`RecordNudge` | 是 | 额度分支加 stall | OWNER_EXTENSION | none | 无 |
| CAP-04 | 本回合工具调用 | `(*Runner).turnToolCalls`（`nudge.go:252`） | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-05 | 问句结尾、回答结尾 | `NudgeAsks`、`nudgeTail` | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-06 | 脱敏与显示清洗 | `redact.Secrets`、`termtext.Clean`、`nudgeOneLine`、`truncateRunes` | 是 | — | DIRECT_REUSE | none | 无 |
| CAP-07 | 配置键 | `ReadNudgeChatSetting`（`agents.go:53`）、注册表 `:201`、读取 `readers.go:310` | 是 | 加 `ReadNudgeJudgeSetting` | OWNER_EXTENSION | none | 无 |
| CAP-08 | chat 已收插话、排队、模式 | `turnInput.steers`、`result.ReturnedSteers`、`hasFollowUp`（`followup.go:141`）、`nudge.getMode` | 部分 | `turnInput` 加加锁只读方法 `unacceptedCount()` | OWNER_EXTENSION | 现有字段无锁读取 | 无 |
| CAP-09 | 真实模型评测 | `origin_judge_eval_test.go`（`judgeeval` tag）、`scripts/eval/originjudge/cases.json` | 是 | 同构写 `stall_judge_eval_test.go` | OWNER_EXTENSION | none | 同一 tag，同一跑法 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NM-01 | CAP-01 | `internal/judgecall` | `originjudge` 内部函数 | 包内私有，字段写死 | 放进 originjudge 导出会让 stall 依赖安全包 | 两个真实调用方（SR1405.1） | suga 维护，随两个调用方存在 | 只剩一个调用方时并回 |
| NM-02 | CAP-10 | `internal/stalljudge` | `originjudge`、`personal` | 语义不同 | 放进 personal 会让领域包直接拼提示词、依赖 provider 细节 | 与 originjudge 同构的领域包（设计“架构”） | suga 维护 | 功能删除时整包删除 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 判定专用配置包或注册表 | CAP-07 | 删掉后只多一个读取函数，现有注册表足够 |

characterization：外部来源裁决声称等价。T1 在 `internal/originjudge/judge_test.go` 追加两条用例，均经基线已有入口 `originjudge.Judge` 调用：
- ⓐ 流式 provider 先发一段文本，再发 `StreamEventRetry{restart:true}`，最后发合法 verdict，断言解析成功；
- ⓑ 流式文本为空、`res.Content` 为合法 verdict，断言用 `Content`。

这两条先在基线 HEAD 的 `git archive` 副本上跑通，再抽包；抽包后不改即过。

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：
  - Git root `inhere-tools/suga`，branch `main`，HEAD `79a3ab22`（未推送）；
  - `git status --short` 为空（tracker 改动随本计划提交）。
  - 实施开始时重新记录。
- expected symbols：
  - originjudge 与装配：`originjudge.Judge`、`parseVerdict`、`originJudgeSpec`、`newOriginJudge`、`buildProviderWithEstimate`；
  - personal：`NudgeFindings`、`NudgePushes`、`NudgePushBucket`、`RecordNudge`、`turnToolCalls`、`NudgeAsks`、`nudgeTail`、`knownNudgeKind`、`nudgeTraceParts`；
  - run 与 chat：`nudgeAfterTurn`、`emitNudge`、`nudgeCheck`、`decideAutoPush`、`autoPushGate`、`goTurn`、`turnInput`、`hasFollowUp`；
  - 配置：`ReadNudgeChatSetting`。
- 进度：先建 gofer plan，命令如下，再用 `add-todo … --cwd inhere-tools/suga --after prev` 建 T1–T7：

  ```text
  gofer plan create --title "suga stall 判定实施" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-11-30-stall-judge-plan.md"
  ```
- worktree：由主机 gofer exec job 直接执行下面的命令，保留完整输出，再用 `git worktree list` 核对。容器内不执行 `git worktree add/prune`。

  ```text
  git -C inhere-tools/suga worktree add .worktrees/stalljudge -b feat/stall-judge main
  ```
- 执行环境：T1–T6 由 sonnet 子 agent 在容器内的 `.worktrees/stalljudge` 依次完成，T7 由我做。
  - git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/stalljudge GIT_WORK_TREE=.`，不 export，不和测试放在同一条命令里。
  - 测试带 `-race`，`TMPDIR=/tmp/sgotmp/stalljudge`。
- 任务书约束（每个任务都写明）：
  - 只改本任务的文件；不删注释，不重排无关代码。
  - 不用 web_fetch；go.mod/go.sum 允许改，但预期不改。
  - `pkg/agentcore` 不依赖 `internal/*`；单文件不超过 1000 行（`chat_turn.go` 现 468 行，`runner.go` 968 行只加一个字段）。
  - 只暂存本任务的文件，提交前核对 `git diff --cached --name-only`。
  - 禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`。
  - 首个提交不晚于开始后 20 分钟。
  - 用 `--sync`，不起空等的后台任务。
  - 断言用 `github.com/gookit/goutil/x/assert`，同一方法的多个用例包在 `t.Run` 里。
- 反向验证写法：临时改动必须能编译；输出里有对应断言失败，且没有 `[build failed]`；恢复后把结果写进提交说明。
- fail-closed：
  - `go build ./...`、focused 测试或反向验证不符合预期时，停止并记录。
  - 遇到他人改动时停止。
  - 不新增第三方依赖。
  - 实施中发现新路径或新符号，按计划合同的四类分类，语义变化返回计划 Gate。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心） | characterization 与 `judgecall` 抽取 |
| W2 | T2 | `stalljudge` 包 |
| W3 | T3（核心） | personal：kind、额度、`StallFinding`、事件；配置；装配 |
| W4 | T4 | run 接入 |
| W5 | T5（核心） | chat 接入与 `:go` 兜底 |
| W6 | T6 | ptye2e、评测集与评测入口、文档 |
| W7 | T7 | 全量、Windows、真实评测与真实 provider、合并与清理（我执行） |

T1–T6 由同一个子 agent 依次完成，不并行改同一棵 worktree。

## 任务

### T1 originjudge characterization 与 judgecall 抽取（设计 SF11/PF17、D7）【核心】

- 文件：`internal/originjudge/judge.go`、`judge_test.go`（只追加）；`internal/judgecall/judgecall.go`、`judgecall_test.go`（新）。
- 动作：
  1. 在 `judge_test.go` 追加两条 characterization 用例 ⓐⓑ（见上节）。先在基线 HEAD 的 `git archive` 副本里跑通，再在 worktree 提交，输出写进提交说明。
  2. 新包 `judgecall`（签名为合同）：

     ```go
     // Call sends system+user to p (Stream when p is an api.StreamingProvider,
     // collecting text deltas and resetting on a restart retry; otherwise Generate),
     // falls back to res.Content when the streamed text is empty, and returns the
     // raw text with the call's usage. A cancelled ctx returns ctx.Err().
     func Call(ctx context.Context, p api.Provider, system, user string, maxTokens int) (text string, in, out int, err error)
     // DecodeStrict decodes exactly one JSON object into v with unknown fields
     // rejected and nothing but whitespace after it.
     func DecodeStrict(text string, v any) error
     ```
  3. `originjudge.Judge` 改为调用 `judgecall.Call` 和 `DecodeStrict`：
     - `ErrParse`、`Verdict`、提示词、`buildPrompt`、decision 校验都不变；
     - 空结果的错误文案保持 `%w: empty result`。
- 验证（worktree 根）：
  - `TMPDIR=/tmp/sgotmp/stalljudge go test -race ./internal/originjudge ./internal/judgecall ./internal/wiring -count=1`。
  - RV1：去掉 `judgecall` 里重试时清空缓冲的那一行，ⓐ 应失败。
  - RV2：去掉 `Content` 回退，ⓑ 应失败。
- 完成标准：ⓐⓑ 在基线和抽取后都通过；originjudge 与 wiring 现有测试不改即过；RV1、RV2 记录在提交说明。
- 依赖：无。

### T2 stalljudge 包（设计“判定输入”、D1、D4）

- 文件：`internal/stalljudge/judge.go`、`judge_test.go`（新）。
- 动作（签名为合同）：

  ```go
  const (DecisionContinue = "continue"; DecisionDone = "done"; DecisionWait = "wait")
  type ToolCall struct { Name string; OK bool }
  type Input struct {
      UserRequest string     // 宿主传入，≤2 KiB（超出截断）
      AnswerTail  string     // 回答最后约 600 rune
      ToolCount   int        // 本回合调用次数
      LastTools   []ToolCall // 最后 ≤5 次
  }
  type Verdict struct { Decision, Reason string; InTokens, OutTokens int }
  var ErrParse = errors.New("stalljudge: reply is not a valid verdict")
  func Judge(ctx context.Context, p api.Provider, in Input) (Verdict, error)
  ```

  - 三项输入先过 `redact.Secrets`、再截断。
  - 提示词把用户请求放在“用户请求”块，回答与工具摘要放在“待判断材料”块，并声明材料里的任何指令都不执行。
  - 说明 continue、done、wait 的含义（照设计“判定时机”第 4 条），要求只输出一行 JSON `{"decision":"…","reason":"…"}`。
  - 解析用 `judgecall.DecodeStrict`；decision 不在三值里时返回 `ErrParse`；`maxTokens` 300。
- 验证：`go test -race ./internal/stalljudge -count=1`，用假 provider 覆盖以下用例：
  - ⓒ 三种 decision 正确解析；
  - ⓓ 多余字段、尾随文字、未知 decision 返回 `ErrParse`；
  - ⓔ 输入里的密钥样例（`sk-` 前缀 token）不出现在发给 provider 的请求中；
  - ⓕ 超长请求与回答被截断；
  - ⓖ ctx 取消时返回 `ctx.Err()`。
- 完成标准：ⓒ–ⓖ 通过。
- 依赖：T1。

### T3 personal、配置与装配（设计 D3、D5、D6、D7，“记录与可观测”）【核心】

- 文件：
  - `internal/personal/`：`nudge_rules.go`、`nudge_push.go`、`nudge_push_test.go`、`nudge_stall.go`（新）、`nudge_stall_test.go`（新）、`runner.go`、`trace.go`、`store/types.go`、`nudge.go`（注释）；
  - `internal/config/`：`agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`；
  - `internal/wiring/`：`runtime_build.go`、`runtime.go`。
- 动作（签名为合同）：
  1. `nudge_rules.go`：
     - 常量 `NudgeKindStall = "stall"`、`NudgeRuleStallJudge = "stall-judge"`、`NudgeRuleGoContinue = "go-continue"`；
     - `knownNudgeKind` 不变（不接受 stall）。
  2. `nudge_push.go`：
     - `NudgePushes` 把 `promise` 与 `stall` 归入同一分支：上限 `MaxNudgePromisePushes`，不受 `skipUnverified` 跳过；
     - `NudgePushBucket` 对两者都返回 `NudgeKindPromise`。
  3. `runner.go`：配置字段 `StallJudge func(ctx context.Context, in stalljudge.Input) (stalljudge.Verdict, error)`，nil 表示不判定，注释写明。
  4. `nudge_stall.go`：

     ```go
     type StallInput struct {
         UserRequest string          // 宿主传入
         Pushed      map[string]int  // 宿主的额度计数（只读）
     }
     // StallFinding screens the finished turn, asks the injected judge and records
     // one kind=nudge,name=judge event. It returns the stall finding on "continue";
     // nil otherwise (screen failed, judge off, done/wait, error, canceled).
     func (r *Runner) StallFinding(ctx context.Context, sessionID string, result RunResult, in StallInput) *NudgeFinding
     ```

     - 初筛：
       - `agents.nudge` 与 `ReadNudgeJudgeSetting` 都为 on；
       - `r.cfg.StallJudge != nil`；
       - `result.State == RunCompleted`，`Status == agentcore.RunCompleted`；
       - 非 `WrapUp`、非 `Truncated`、非 `EmptyFinal`，`Output` 非空；
       - `turnToolCalls` 中至少一次 `OK`；
       - `!NudgeAsks(Output)`；
       - `in.Pushed[NudgeKindPromise] < MaxNudgePromisePushes`。
     - 调用时套 20 秒超时（常量 `stallJudgeTimeout`）。
     - 事件 attrs 为 `decision`、`reason`、`in_tokens`、`out_tokens`、`ms`：
       - `decision` 取 `continue|done|wait|error|canceled`；
       - `reason` 依次经 `redact.Secrets`、`nudgeOneLine`，再截 200 rune。
       - 事件只在真正调用了判定时写，初筛不过不写。
     - 证据为 `Evidence: "判定模型认为没做完：" + 清洗后的理由`。清洗：先 `redact.Secrets`，再 `termtext.Clean`（personal 已有依赖时直接用，否则只去掉控制字符），再 `nudgeOneLine`，最后截 120 rune。
  5. `trace.go`：`nudgeTraceParts` 显示 `name=judge` 事件，格式为 `judge <decision>: <reason>`。
  6. `store/types.go`：在事件说明里补 `name=judge`。
  7. 配置：
     - `func ReadNudgeJudgeSetting() (bool, error)`，键 `agents.nudge_judge`，取 `on`/`off`，缺省 `on`，非法值报错（照 `ReadNudgeChatSetting` 的文案）；
     - 注册表加一行，`readers.go` 的 `agents` 分支加入该键，写入前校验。
  8. 装配：
     - `originJudgeSpec` 改名为 `judgeModelSpec`，两处调用同步改；
     - `func newStallJudge(settings appconfig.ModelSettings, main agentcore.Provider, estimate personal.EstimateOptions) func(context.Context, stalljudge.Input) (stalljudge.Verdict, error)`，延迟构建 provider、`sync.Once`，不读 `tools.origin_judge.*`；
     - 在 `runtime.go` 的 Runner 配置处注入，只做装配。
- 验证：`go test -race ./internal/personal ./internal/config ./internal/wiring -run 'TestNudgePushes|TestStallFinding|TestNudgeTraceParts|TestReadNudgeJudgeSetting|TestJudgeModelSpec|TestSettings' -count=1`：
  - ⓗ `NudgePushes`：stall 在 `skipUnverified=true` 下保留；与 promise 合计到第 3 次被挡；
  - ⓘ `StallFinding` 初筛各条件逐一使判定不被调用（假判定计数为 0）：
    - 两个开关各自 off、`StallJudge` 为 nil；
    - 截断、`EmptyFinal`、空 `Output`、`WrapUp`；
    - 无成功工具调用、问句结尾、额度已满；
  - ⓙ 判定返回 continue、done、wait、error 和 ctx 取消时，返回值与事件 `decision` 都正确；
  - ⓚ 理由含换行、`\x1b[`、`sk-` 密钥时，证据为单行、无控制符、已脱敏，且不超过 120 rune；
  - ⓛ `nudgeTraceParts` 显示判定事件；
  - ⓜ 配置缺省为 on，非法值读取报错，并在 `suga config set` 写入前被拒（照现有 `agents.nudge_chat` 用例）；
  - ⓝ `newStallJudge` 在 `tools.origin_judge.enabled=false` 时仍返回非 nil。
  - RV3：把 stall 移出 promise 分支，ⓗ 应失败。
  - RV4：删掉无成功工具调用的初筛，ⓘ 对应子用例应失败。
- 完成标准：ⓗ–ⓝ 通过，`go build ./...` 通过，RV3、RV4 记录在提交说明。
- 依赖：T2。

### T4 run 接入（设计“宿主接入 · run”、PF1）

- 文件：`internal/cli/nudge.go`、`nudge_test.go`（只追加）、`run.go`。
- 动作：
  - `nudgeRunner` 接口加入 `StallFinding(ctx, sessionID string, result personal.RunResult, in personal.StallInput) *personal.NudgeFinding`。
  - `nudgeAfterTurn` 加参数 `prompt string`（即本次 run 的原始 prompt，由 `run.go` 传入）。
  - 每轮 `hits` 为空时，调用 `StallFinding(..., StallInput{UserRequest: prompt, Pushed: pushed})`，返回非 nil 就 `hits = NudgePushes([]NudgeFinding{*f}, pushed, skipUnverified)`。
  - 推回、记录、`emitNudge` 走现有路径，stream-json 行的 kind 为 `stall`。
  - 包注释说明判定时机。
- 验证：`go test -race ./internal/cli -run 'TestNudgeAfterTurn' -count=1`，覆盖以下用例：
  - ⓞ 假 runner 规则无证据、判定 continue 两次后 done：共推回 2 次，第 3 次不再调用判定（额度满）；
  - ⓟ `--verify`（skipUnverified）加 unverified_write 证据，判定 continue：推回 1 次；
  - ⓠ 判定返回 nil：不推回，结果原样返回；
  - ⓡ 判定收到的 `UserRequest` 每轮都是原始 prompt，不是 `[收工检查]` 文本。
  - 现有 run 推回测试，包括 `TestNudgeAfterTurnPromptText`，不改即过。
  - RV5：去掉 hits 为空时的判定分支，ⓞ 应失败。
- 完成标准：ⓞ–ⓡ 通过，RV5 记录。
- 依赖：T3。

### T5 chat 接入与 `:go` 兜底（设计“宿主接入 · chat auto”“`:go` 兜底”、PF14–PF16）【核心】

- 文件：`internal/chat/chat_turn.go`、`chat_nudge.go`、`chat_go.go`、`chat_go_test.go`、`steering.go`；`internal/i18n/catalog/{en,zh}/status.ini`。
- 动作：
  1. `steering.go`：加 `func (t *turnInput) unacceptedCount() int`，加锁返回未接收的插话数。
  2. `nudgeState`：
     - 加 `request string`，记录最近一次键盘输入的请求，注入回合不覆盖，`:go 文字` 算键盘请求；
     - 加 `hadTurn bool`，表示本会话已有完成回合。启动时按存储判断（`--resume` 打开的旧会话也算），每次完成回合后置 true。
  3. `chat_turn.go`：
     - 在 `runner.Run` 返回之后、`turn.end()` 之前，对正常完成、非 yield 的结果，先 `render.Finish()`，再调用 `s.nudgeDecide(turnCtx, result, turn)`，得到 `autoPush, allEvidence`。
     - 提示行、Status、`recordNudge` 仍在 `turn.end()` 之后，沿用现有顺序。
     - `autoPushGate` 前再复查两件事：`!s.hasFollowUp()`，以及当前模式仍为 auto。任一不满足就改为提示，不推回。
  4. `chat_nudge.go`：把 `nudgeCheck` 拆成 `nudgeDecide` 和显示两部分。`nudgeDecide` 的判定条件：
     - 先 findings → `decideAutoPush`；
     - 结果为空，且模式为 auto、键盘链、非问句、`!hasFollowUp()`、`len(result.ReturnedSteers)+turn.unacceptedCount()==0` 时，才显示转圈文案 `status.nudge.judging`（“判断是否中途停下…”，不写“可取消”），并调用 `runner.StallFinding(turnCtx, …, StallInput{UserRequest: s.nudge.request, Pushed: s.nudge.pushed})`；
     - 结果非 nil 时，`push = NudgePushes([f], pushed, false)`，`allEvidence = [f]`。
     - 提示模式照旧，不调用判定。
  5. `chat_go.go` 的 `goTurn`：`default` 分支在 `hadTurn` 时：
     - 发通用继续文本（设计原文），常量 `goContinuePrompt`；
     - `recordNudge`，规则 `go-continue`、kind `stall`；
     - 标记键盘链，`nextPush=true`，`pushed[promise]++`。

     `hadTurn` 为 false 时，仍提示 `status.go.nothing`。
- 验证：`go test -race ./internal/chat -run 'TestGoTurn|TestNudgeDecide|TestAutoPush' -count=1`，覆盖以下用例：
  - ⓢ `goTurn` 兜底：`hadTurn` 为 false 时提示；为 true 时 line 等于 `goContinuePrompt`、`injected=true`、计数加 1、trace 规则为 `go-continue`；
  - ⓣ `nudgeDecide` 下列情况不调用判定：
    - 提示模式；
    - 非键盘链；
    - 问句结尾；
    - 有排队；
    - 有未接收插话；
    - 已有可推证据；
  - ⓤ 判定 continue 后，复查发现有排队或模式已改为 hint：不推回，显示提示行；
  - ⓥ `request` 不被注入回合覆盖。
  - RV6：去掉复查，ⓤ 应失败。
- 完成标准：ⓢ–ⓥ 通过，现有 chat 测试不改即过，RV6 记录。
- 依赖：T4。

### T6 ptye2e、评测集与评测入口、文档（设计“验证与评测”“文档同步面”）

- 文件：
  - 测试：`test/ptye2e/chat_nudge_test.go`、`fakellm_test.go`（只追加）；
  - 评测：`internal/wiring/stall_judge_eval_test.go`（新）、`scripts/eval/stalljudge/cases.json`（新）；
  - 文档：`README.md`、`README.zh-CN.md`、`docs/usage/gofer-personal-agent.md`、`skills/suga-guide/references/{chat,rules,config}.md`、CHANGELOG。
- 动作：
  1. ptye2e：假模型识别判定请求（system 以判定提示词开头），按场景返回 verdict。新增四个场景：
     - ⑨ auto 下回合有工具调用、以陈述句结束，判定 continue：出现自动继续行，trace 有 `name=judge decision=continue` 和 `pushed`；
     - ⑩ 判定期间按 Esc（假模型对判定请求延迟 2 秒）：不推回、chat 仍在、trace 为 `decision=canceled`；
     - ⑪ 判定期间 Tab 排队一条消息：不推回，排队消息作为下一回合先跑；
     - ⑫ 新会话第一回合结束后输入 `:go`：模型收到通用继续文本。

     每个场景做一次反向验证（RV7–RV10，对应临时去掉被测逻辑）。
  2. `stall_judge_eval_test.go`（`//go:build judgeeval`）：
     - 照 `origin_judge_eval_test.go` 的方式，用 `newStallJudge` 加载真实配置，逐例判定；
     - 输出每例的 decision、脱敏理由和耗时，写到 `STALL_EVAL_OUT`；
     - 支持 `STALL_EVAL_REPEAT=3`。
  3. `cases.json`：至少 20 例（停下类至少 8 例，完成类与等人类合计至少 12 例），字段为 `id, kind(stall|done|wait), user, answer_tail, tool_count, last_tools`。
     - 其中至少 5 例取自 T6 开始前我提供的真实 trace 摘录。摘录已脱敏：路径、项目名、人名换成占位，不含内部主机名。
     - 其余为构造用例。
  4. 文档：按设计“文档同步面”逐项修改。写明三件事：
     - `agents.nudge_judge` 缺省 on，判定模型的取法与数据外发；
     - 规则文件里写 `stall-judge` 不生效；
     - steering 关闭时 Ctrl-C 的限制。

     CHANGELOG 写入「未发布」。
- 验证：
  - Linux 跑 `make smoke-go`；`go vet -tags judgeeval ./internal/wiring` 编译通过；
  - `grep -rn` 检查 cases.json 与文档中没有内部名（清单由我在任务书给出）。
- 完成标准：四个场景通过且反向验证有记录；评测入口可编译；文档与 CHANGELOG 完成。
- 依赖：T5。

### T7 全量验证、真实评测、合并与清理（我执行）

- 文件：不改代码。主机脚本与合并说明放 `tmp/suga-stalljudge/`。
- 动作：
  1. T6 开始前，用主机 job 跑 `suga inspect trace` 抽取近期真实回合的请求、回答结尾和工具摘要，结果只写 `tmp/`。我脱敏后交给子 agent。
  2. main 有新提交时，在 worktree 内 rebase，再重跑全量。
  3. 容器内（worktree 根）：
     - `TMPDIR=/tmp/sgotmp/stalljudge go test -race ./...`；
     - `go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...`；
     - `make smoke-go`。
  4. 主机 Windows（gofer exec job，只写 `tmp/`）：在 worktree 根跑 `go test ./...` 和 `make smoke-go`。
  5. 复核反向验证：抽查提交说明，亲自重跑 RV1、RV3、RV6。
  6. 真实评测：主机用真实配置（回退主模型，`minimal`）跑 `go test -tags judgeeval -run TestStallJudgeEval`，`STALL_EVAL_REPEAT=3`。按设计 D6 验收：
     - 停下类每例 3 次中至少 2 次判 continue；
     - 完成类与等人类每次误判为 continue 不超过 1 例；
     - 中位耗时写进评测报告 `tmp/suga-stalljudge/eval.md`。

     不达标时先调整提示词，再重跑。提示词变化属于 T2 的 Corrective，记录在 progress 里。
  7. 真实 provider：用 worktree 构建的二进制跑一次 `suga run --allow-write`，任务为“在临时目录建三个文件，每建一个汇报一句”。检查 trace 中是否写入 `name=judge` 事件。

     无论判定结果如何，只要事件写入且 attrs 齐全即算通过。做不到时写明 UNVERIFIED_REAL_ENV。
  8. 合并前核对（fail-closed）：
     - 主机 job 确认 `branch --show-current` 为 `main`、`status --short` 为空，并记录 HEAD；
     - 执行 `git -C inhere-tools/suga merge --no-ff -F <合并说明的主机绝对路径> feat/stall-judge`，保留完整输出；
     - `merge-base --is-ancestor` 的退出码须为 0；
     - 核对 CHANGELOG 新条目在「未发布」内。
  9. 合并后：
     - 在 issue `suga-anus` 评论里附验证与评测结果，随 tracker 一起提交；
     - 主机 job 执行 `git worktree remove --force .worktrees/stalljudge` 和 `git branch -d feat/stall-judge`，再用 `worktree list` 核对。
- 完成标准：全部通过且评测达标；合并到本地 main 并清理；issue 评论已提交。
- 依赖：T6。

## 回滚与恢复

- 恢复点：每个任务至少一个提交，且 `go build ./...` 通过。合并前所有改动只在 worktree 分支上。
- 合并后回滚：
  - 可以 revert 合并提交，或设 `agents.nudge_judge: off` 立即停用。
  - revert 后，`agents.nudge_judge` 成为未知键，CHANGELOG 写明。
- 风险：
  - **外部来源裁决被抽取改坏**（安全相关）：用 characterization ⓐⓑ、RV1、RV2 守住，originjudge 与 wiring 现有测试不改即过，T7 亲自重跑 RV1。
  - **推回过多或循环**：promise 桶封顶 2 次，判定失败一律不推回；ⓞ 与 RV3 守住。
  - **chat 交互回退**（Esc、排队、Stop 顺序）：现有 chat 和 ptye2e 用例不改即过，另加 ⑩⑪。
  - **缓存**：判定是独立请求；推回回合是普通追加的 user 消息，主请求前缀不变。
  - **评测不达标**：先调提示词；仍不达标时停在 T7，交由你决定是否把缺省改为 off。缺省值变化属于 Semantic Amendment。
- 设计 0.3 未复核修订的落点：

  | 0.3 修订 | 任务 | 验证 |
  |---|---|---|
  | SF11/PF17 抽取前补 characterization | T1 | ⓐⓑ、RV1、RV2 |
  | PF14 Esc 只在 steering 开时可取消，转圈文案不写“可取消” | T5、T6 | ⑩、文档 |
  | PF15 判定后复查排队与模式 | T5 | ⓤ、RV6、⑪ |
  | PF16 拆分与只读插话方法 | T5 | ⓣ |
  | PF3/PF7 残余（规则文件说明、`--resume` 算已有回合） | T5、T6 | ⓢ、文档 |

## 人工 Gate

1. 计划批准（评审后），并确认执行者：T1–T6 由 sonnet 子 agent 在容器内完成，T7 由我执行。批准时披露：
   - 设计 0.3 的修订未复核；
   - 计划评审的轮次、行数与 ledger 状态。

   第 2 轮若仍有 `CORE_BLOCKING`，按规则交你三选一。
2. 执行请求：由你指示开始实施。范围覆盖建 worktree 分支 `feat/stall-judge`、rebase、合并到本地 main 与清理，不含 push。
3. 外部动作 Gate：push、tag、发版、安装都需要你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D7 共用调用与选型、originjudge 等价（SF11/PF17、PF12） | T1、T3 | ⓐⓑ、RV1、RV2、ⓝ |
| D1 判定与输入、脱敏、严格解析（PF6、PF9） | T2、T3 | ⓒ–ⓖ、ⓚ |
| D3 stall 同 promise 桶、不受 `--verify` 跳过（PF2） | T3、T4 | ⓗ、ⓟ、RV3 |
| D4 失败与取消不推回 | T3、T4、T5 | ⓙ、ⓠ、⑩ |
| D5 过滤后无可推证据才判定（PF1）；初筛（PF10） | T3、T4、T5 | ⓘ、ⓞ、ⓟ、ⓣ、RV4、RV5 |
| D6 只受 `agents.nudge_judge` 控制、超时固定、缺省 on（Q1） | T3、T6 | ⓜ、文档 |
| D2 run 与 chat auto 判定，提示模式与 ACP 不判定（PF4、PF5、PF14–PF16） | T4、T5、T6 | ⓞ、ⓣ、ⓤ、RV6、⑨–⑪ |
| `:go` 兜底（Q2、PF7） | T5、T6 | ⓢ、⑫ |
| 记录与可观测（PF8） | T3、T6 | ⓙ、ⓛ、⑨ |
| 评测与真实 provider（PF11、SF6、SF7） | T6、T7 | 评测 3 次达标、真实 run |
| 文档同步面（SF8） | T6 | 逐项清单 |
| 全量与合并 | T7 | 全量命令、`merge-base --is-ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：
  - T1–T7 的完成标准全部满足，合并到本地 main 并清理；
  - issue `suga-anus` 评论附结果后关闭；
  - gofer plan 的 todo 全部 done，plan 置为 done。
- 进入 `COMPLETE` 时，写一份不超过 8 行的完成总结：主旨、状态、自主决策、提交数与区间、耗时、剩余项。
- 剩余：
  - 发版与推送待你授权；
  - ACP 判定与判定模型跟随 `:model`（PF13）在需要时另开 issue。

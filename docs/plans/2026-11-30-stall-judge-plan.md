<!-- template_id: plan; template_version: 1.3.1 -->
# 中途停下判定（stall judge）实施计划

> 状态：Draft 0.3 / 已批准（2026-12-01），实施中
> issue：suga-anus

- 思考模式：RIGOROUS。
- 核心目标：按已批准设计 0.3 落地 stall 判定。run 与 chat auto 在过滤后没有可推证据时调用小模型判定，判 `continue` 就推回；`:go` 兜底；判定事件可观测；外部来源裁决行为不变。
- scope freeze：只做设计 0.3 的范围；设计非目标（ACP 判定、跟随 `:model`、超时可配、扩 promise 词表）不进计划。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮。报告与 ledger 在 `docs/review/2026-11-30-stall-judge-plan/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |
| 0.2 | 2026-11-30 | Claude | 处理第 1 轮两轴评审（`docs/review/2026-11-30-stall-judge-plan/`）：既有测试因判定缺省开启多出请求时只允许加 `agents.nudge_judge: off` 并全包验证（PP1）；密钥样例改 `api_key=` 形式、理由清洗定为 `termtext.Clean`（PP2/PS3）；`judgecall` 定 `ErrEmpty` 与五条 characterization（PP3/PS2）；改名、改签名波及的测试文件与 `settings_protected_test.go` 列入范围（PP4–PP6/PS1）；chat 先显示回答再判定、新增 `Renderer.Judging`、`hadTurn` 来源、nil 接收者、去重计数、保留证据、可替换判定函数（PP7–PP10）；假模型用固定标记行识别判定请求（PP11）；真实冒烟用 `--verify true` 与隔离 SUGA_HOME（PP12/PS6）；评测分 tune/holdout、调参最多 2 轮、套 20 秒超时、环境变量命名（PP13/PS4）；抽样拆为 T7a 先行（PS4）；补用量与 stream-json 验证（PS5）；`StallFinding` 返回值对齐设计 `(*NudgeFinding, bool)` |
| 0.3 | 2026-11-30 | Claude | 处理第 2 轮纠正项（未复核）：正文同步（PS8）；holdout 下限提到设计要求（PS9）；`stallFinding` 懒缺省（PP15）；冒烟命令改 `-p` 与 `--verify "exit 0"`（PP16）；`hadTurn` 懒查 `LastReply`（PP17）；`fakellm_test.go` 范围、配置测试名与 `dispatchConfigReader` 显式一行（PP5/PP11 残余） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 目标与完成定义

1. 外部来源裁决等价：抽取 `judgecall` 前补的五条 characterization 用例（ⓐ–ⓑ3）在基线上通过，抽取后不改即过；`internal/originjudge` 现有测试不改即过，`internal/wiring` 现有测试除 `origin_judge_test.go` 的机械改名外不改即过。
2. `stall` 判定：
   - 初筛各条件、严格解析、理由清洗、`NudgePushes` 分支各有单测；
   - run 推回循环用假判定测到“continue 推回且受 2 次封顶、error 不推回、`--verify` 下仍判定”；
   - 判定事件 `kind=nudge,name=judge` 写入，`suga inspect trace` 能显示。
3. chat：
   - auto 门控通过才判定；判定期间显示转圈；steering 开时 Esc 取消且不退出；判定后若排队了消息或改了模式，就放弃推回；
   - `:go` 兜底按设计边界工作；
   - ptye2e 四个场景加入 `make smoke-go`，Linux 与 Windows 都通过，每个场景反向验证一次。
4. `agents.nudge_judge`：缺省 `on`，可读可写，非法值写入前被拒。
5. 评测：`scripts/eval/stalljudge/cases.json` 至少 28 例，其中 holdout 不少于设计“验证与评测”一节的下限；在主机配置下跑 3 次，holdout 满足该节验收；另用真实 provider 跑一次 `suga run`，判定事件写入。
6. 文档同步面按设计一节完成；全量 `-race`、staticcheck、smoke、Windows 全量通过后合并到本地 main。

## 范围、排除项与授权

- 范围（设计“架构”的文件落点）：
  - 新包：`internal/judgecall/`、`internal/stalljudge/`。
  - `internal/originjudge/judge.go`、`judge_test.go`：改为调用 `judgecall`，并补 characterization 用例。
  - `internal/personal/`：
    - 新文件 `nudge_stall.go`、`nudge_stall_test.go`；
    - 修改 `nudge_rules.go`（常量）、`nudge_push.go`、`nudge_push_test.go`、`runner.go`（配置字段）、`trace.go`（`nudgeTraceParts`）、`store/types.go`（事件说明）；
    - 包注释 `nudge.go`。
  - `internal/config/`：`agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go`（分类表一行）。
  - `internal/wiring/`：
    - `runtime_build.go`：`originJudgeSpec` 改名为 `judgeModelSpec`，新增 `newStallJudge`；
    - `runtime.go`：注入 Runner（现 976 行，只加一行）；`origin_judge_test.go`（改名后的调用替换）；`stall_judge_test.go`（新）；
    - 新文件 `stall_judge_eval_test.go`（`//go:build judgeeval`）。
  - `internal/cli/nudge.go`、`nudge_test.go`、`run.go`（传入 prompt），以及因判定缺省开启需加 `agents.nudge_judge: off` 的既有测试（见“任务”通用规则）。
  - `internal/chat/`：`chat_turn.go`、`chat_nudge.go`、`chat_go.go`、`chat_go_test.go`、`steering.go`（只读方法）、`render.go`（`Judging`）、`chat.go`（一行 `hadTurn`）。
  - i18n：`internal/i18n/catalog/{en,zh}/status.ini`。
  - `test/ptye2e/chat_nudge_test.go`、`fakellm_test.go`（判定请求识别与延迟允许改 `ServeHTTP`）。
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

characterization：外部来源裁决声称等价。T1 在 `internal/originjudge/judge_test.go` 追加五条用例（详见 T1 的 ⓐ–ⓑ3），均经基线已有入口 `originjudge.Judge` 调用，以下为其中两条：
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
  - `pkg/agentcore` 不依赖 `internal/*`；单文件不超过 1000 行（`chat_turn.go` 现 468 行；`runner.go` 968 行、`runtime.go` 976 行都只加一行）。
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
| 并行 | T7a | 真实 trace 抽样与脱敏（我执行，只读主机数据），须在 T6 前完成 |

T1–T6 由同一个子 agent 依次完成，不并行改同一棵 worktree。

## 任务

通用规则（每个任务）：
- 任务验证除列出的 focused 用例外，再跑一次本任务改动包的全包测试（`go test -race ./<包> -count=1`）。
- 既有测试因判定缺省开启而多出模型请求时（假 provider 计数、逐请求断言），只允许在该测试的配置里加 `agents.nudge_judge: off`。这类修改属 Corrective：文件路径与原因写进提交说明，其余断言不改。已知的有 `internal/cli` 的 `TestSessionSearchProviderCursorChain` 与 `TestPersonalRunWithStdioMCPReadAndDeniedWrite`（PP1）。
- 测试里的密钥样例用 `api_key=sk-test-123` 形式；`redact.Secrets` 只处理 `key=value` 与 JSON 形式，裸 `sk-` 不处理（PP2）。

### T1 originjudge characterization 与 judgecall 抽取（设计 SF11/PF17、D7）【核心】

- 文件：`internal/originjudge/judge.go`、`judge_test.go`（只追加）；`internal/judgecall/judgecall.go`、`judgecall_test.go`（新）。
- 动作：
  1. 在 `judge_test.go` 追加 characterization 用例，均经基线入口 `originjudge.Judge`：
     - ⓐ 流式先发一段文本，再发 `StreamEventRetry{restart:true}`，最后发合法 verdict：解析成功。
     - ⓐ2 `StreamEventRetry{restart:false}`：已收文本不清空，拼接后不合法，返回 `ErrParse`。
     - ⓑ 流式文本为空、`res.Content` 为合法 verdict：取 `Content`。
     - ⓑ2 provider 返回 `(nil, nil)`：`errors.Is(err, ErrParse)`，文案含 `empty result`。
     - ⓑ3 回复不合法但带用量：返回 `ErrParse`，`Verdict.InTokens/OutTokens` 仍为用量值（`origin_guard.go:138` 依赖）。

     先在基线 HEAD 的 `git archive` 副本里跑通，再在 worktree 提交，输出写进提交说明。
  2. 新包 `judgecall`（签名为合同）：

     ```go
     // ErrEmpty marks a provider call that returned no result.
     var ErrEmpty = errors.New("judgecall: empty result")
     // Call sends system+user to p (Stream when p is an api.StreamingProvider,
     // collecting text deltas and resetting on a restart retry; otherwise Generate),
     // falls back to res.Content when the streamed text is empty, and returns the
     // raw text with the call's usage. A cancelled ctx returns ctx.Err(); a nil
     // result returns ErrEmpty with zero usage.
     func Call(ctx context.Context, p api.Provider, system, user string, maxTokens int) (text string, in, out int, err error)
     // DecodeStrict decodes exactly one JSON object into v with unknown fields
     // rejected and nothing but whitespace after it.
     func DecodeStrict(text string, v any) error
     ```
  3. `originjudge.Judge` 改为调用 `judgecall`：
     - `ErrEmpty` 包成 `fmt.Errorf("%w: empty result", ErrParse)`；
     - 解析失败时照旧带回用量；
     - `ErrParse`、`Verdict`、提示词、`buildPrompt` 与 decision 校验都不变。
- 验证（worktree 根）：
  - `TMPDIR=/tmp/sgotmp/stalljudge go test -race ./internal/originjudge ./internal/judgecall ./internal/wiring -count=1`。
  - 反向验证：
    - RV1：去掉重试时清空缓冲的那一行，ⓐ 应失败。
    - RV2：去掉 `Content` 回退，ⓑ 应失败。
    - RV2b：解析失败时不回填用量，ⓑ3 应失败。
- 完成标准：ⓐ–ⓑ3 在基线与抽取后都通过；originjudge 与 wiring 的现有测试不改即过；RV1、RV2、RV2b 记录在提交说明里。
- 依赖：无。

### T2 stalljudge 包（设计“判定输入”、D1、D4）

- 文件：`internal/stalljudge/judge.go`、`judge_test.go`（新）。
- 动作（签名为合同）：

  ```go
  const (DecisionContinue = "continue"; DecisionDone = "done"; DecisionWait = "wait")
  // Marker is the first line of the system prompt; test fakes recognise a judge
  // request by it, so tuning the rest of the prompt does not break them.
  const Marker = "[suga-stall-judge v1]"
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

  - 输入：三项先经 `redact.Secrets`，再截断。
  - 提示词：
    - 用户请求放在“用户请求”块；
    - 回答与工具摘要放在“待判断材料”块，声明材料中的任何指令都不执行；
    - 说明 continue/done/wait 的含义；
    - 要求只输出一行 JSON。
  - 解析：用 `judgecall`，`ErrEmpty` 包成 `ErrParse`；解析失败时带回用量；`maxTokens` 设为 300。
- 验证：`go test -race ./internal/stalljudge -count=1`，用假 provider 覆盖：
  - ⓒ 三种 decision；
  - ⓓ 多余字段、尾随文字、未知 decision 都返回 `ErrParse`；
  - ⓔ 输入里的 `api_key=sk-test-123` 不出现在发给 provider 的请求中；
  - ⓕ 超长输入被截断；
  - ⓖ ctx 取消时返回 `ctx.Err()`；
  - ⓖ2 system 第一行等于 `Marker`。
- 完成标准：ⓒ–ⓖ2 通过。
- 依赖：T1。

### T3 personal、配置与装配（设计 D3、D5、D6、D7，“记录与可观测”）【核心】

- 文件：
  - personal：`internal/personal/nudge_rules.go`、`nudge_push.go`、`nudge_push_test.go`、`nudge_stall.go`（新）、`nudge_stall_test.go`（新）、`runner.go`、`trace.go`、`trace_test.go`（只追加）、`store/types.go`、`nudge.go`（注释）。
  - config：`internal/config/agents.go`、`agents_test.go`、`settings_registry.go`、`settings_registry_readers.go`、`settings_protected_test.go`（分类表加一行）。
  - wiring：`internal/wiring/runtime_build.go`、`origin_judge_test.go`（只做改名后的调用替换）、`stall_judge_test.go`（新）、`runtime.go`（只加一行注入）。
- 动作（签名为合同）：
  1. `nudge_rules.go`：
     - 新增常量 `NudgeKindStall = "stall"`、`NudgeRuleStallJudge = "stall-judge"`、`NudgeRuleGoContinue = "go-continue"`；
     - `knownNudgeKind` 不变。
  2. `nudge_push.go`：
     - `NudgePushes` 把 `promise` 与 `stall` 归入同一分支：上限为 `MaxNudgePromisePushes`，不受 `skipUnverified` 跳过；
     - `NudgePushBucket` 对两者都返回 `NudgeKindPromise`。
  3. `runner.go` 配置字段：`StallJudge func(ctx context.Context, in stalljudge.Input) (stalljudge.Verdict, error)`。
     - nil 表示不判定。
     - personal 依赖 `internal/stalljudge`（后者只依赖 `judgecall`、`api`、`redact`），不成环。
  4. `nudge_stall.go`：

     ```go
     type StallInput struct {
         UserRequest string         // 宿主传入
         Pushed      map[string]int // 宿主的额度计数（只读）
     }
     // StallFinding screens the finished turn, asks the injected judge and records
     // one kind=nudge,name=judge event. ok is true only on "continue", with the
     // stall finding; false otherwise (screen failed, judge off, done/wait, error,
     // canceled). Matches the design's (*NudgeFinding, bool) shape.
     func (r *Runner) StallFinding(ctx context.Context, sessionID string, result RunResult, in StallInput) (*NudgeFinding, bool)
     ```

     - 初筛：
       - `agents.nudge` 与 `ReadNudgeJudgeSetting` 都为 on，`r.cfg.StallJudge != nil`；
       - `result.State == RunCompleted`、`Status == agentcore.RunCompleted`；
       - 不是 `WrapUp`、`Truncated`、`EmptyFinal`，`Output` 非空；
       - `turnToolCalls` 中至少一次 `OK`；
       - `!NudgeAsks(Output)`；
       - `in.Pushed[NudgeKindPromise] < MaxNudgePromisePushes`。
     - 调用：套 20 秒超时（常量 `stallJudgeTimeout`）。
     - 事件：只在真正调用后写一条，attrs 为 `decision`（`continue|done|wait|error|canceled`）、`reason`（`redact.Secrets` → `nudgeOneLine` → 截 200 rune）、`in_tokens`、`out_tokens`、`ms`。
     - 用量：不进 `RunResult` 用量、会话预算与 `turn_usage`。
     - 证据：`Evidence` 为 `"判定模型认为没做完：" + 理由`，理由依次经 `redact.Secrets` → `termtext.Clean`（`internal/output/termtext`）→ `nudgeOneLine` → 截 120 rune。
  5. `trace.go`：`nudgeTraceParts` 显示 `name=judge` 事件，格式为 `judge <decision>: <reason>`。
  6. `store/types.go`：事件说明补上 `name=judge`。
  7. 配置：
     - `func ReadNudgeJudgeSetting() (bool, error)`，键 `agents.nudge_judge`，`on`/`off`，缺省 `on`，非法值报错，文案照 `ReadNudgeChatSetting`；
     - 注册表加一行；
     - `settings_registry_readers.go` 的 `agents` 分支加入该键，并在 `settings_registry.go` 的 `dispatchConfigReader` 的 `agents` 分支显式加一行调用 `ReadNudgeJudgeSetting`，写入前校验才生效；
     - `settings_protected_test.go` 分类表加 `"agents.nudge_judge": "tool_pref"`。
  8. 装配：
     - `originJudgeSpec` 改名为 `judgeModelSpec`，`runtime_build.go` 与 `origin_judge_test.go` 中的调用同步替换，断言不改；
     - 新增 `func newStallJudge(settings appconfig.ModelSettings, main agentcore.Provider, estimate personal.EstimateOptions) func(context.Context, stalljudge.Input) (stalljudge.Verdict, error)`：延迟构建 provider、`sync.Once`，不读 `tools.origin_judge.*`；
     - `runtime.go`（现 976 行）只在 Runner 配置处加一行注入。
- 验证：`go test -race ./internal/personal ./internal/config ./internal/wiring -run 'TestNudgePushes|TestStallFinding|TestNudgeTraceParts|TestReadNudgeJudgeSetting|TestStallJudgeBuild|TestProtectedClassification|TestValidateConfigKeyUsesExistingReaders|TestOriginJudge' -count=1`，然后对三个包各跑一次全包测试。
  - ⓗ `NudgePushes`：stall 在 `skipUnverified=true` 下保留；与 promise 合计到第 3 次时被挡。
  - ⓘ `StallFinding` 的初筛：以下每项单独成立时，假判定的调用计数为 0：
    - 两个开关各自 off；
    - `StallJudge` 为 nil；
    - 截断、`EmptyFinal`、空 `Output`、`WrapUp`；
    - 没有成功的工具调用；
    - 问句结尾；
    - 额度已满。
  - ⓙ 判定结果为 continue/done/wait/error 或 ctx 取消时，返回值与事件的 `decision` 都正确。
  - ⓙ2 判定后 `RunResult` 与会话用量不变（PS5）。
  - ⓚ 理由含换行、`\x1b[31m`、`api_key=sk-test-123` 时：证据为单行，没有控制序列，密钥已脱敏，长度不超过 120 rune。
  - ⓛ（`trace_test.go`）`nudgeTraceParts` 显示判定事件。
  - ⓜ 配置缺省为 on；非法值读取时报错；`suga config set` 写入非法值前被拒（照现有 `agents.nudge_chat` 用例）。
  - ⓝ（`stall_judge_test.go` 的 `TestStallJudgeBuild`）在 `tools.origin_judge.enabled=false` 时，`newStallJudge` 返回非 nil，且假 provider 收到调用。
  - 反向验证：
    - RV3：把 stall 移出 promise 分支，ⓗ 应失败。
    - RV4：删掉“至少一次成功的工具调用”这条初筛，ⓘ 对应子用例应失败。
    - RV4b：`newStallJudge` 改为读取 origin 开关，ⓝ 应失败。
- 完成标准：ⓗ–ⓝ 通过；三个包的全包测试通过；`go build ./...` 通过；RV3、RV4、RV4b 记录在提交说明。
- 依赖：T2。

### T4 run 接入（设计“宿主接入 · run”、PF1）

- 文件：`internal/cli/nudge.go`、`nudge_test.go`、`run.go`；另有按通用规则加 `agents.nudge_judge: off` 的既有测试文件。
- 动作：
  - `nudgeRunner` 接口加入 `StallFinding(ctx, sessionID string, result personal.RunResult, in personal.StallInput) (*personal.NudgeFinding, bool)`。
    - `nudge_test.go` 的 `fakeNudgeRunner` 补上该方法，可配置返回序列与调用计数。
  - `nudgeAfterTurn` 加参数 `prompt string`，即本次 run 的原始 prompt，由 `run.go` 传入。
    - `nudge_test.go` 现有 6 处调用机械补参数，其余断言不改。
  - 每轮 `hits` 为空时调用 `StallFinding(..., StallInput{UserRequest: prompt, Pushed: pushed})`，`ok` 时 `hits = NudgePushes([]NudgeFinding{*f}, pushed, skipUnverified)`。
    - 额度已满时，初筛在 `StallFinding` 内部挡住；假 runner 照真实实现检查 `Pushed`。
  - 推回、记录、`emitNudge` 走现有路径，stream-json 行的 kind 为 `stall`。
  - 包注释说明判定时机。
- 验证：先跑 `go test -race ./internal/cli -run 'TestNudgeAfterTurn' -count=1`，再跑 `go test -race ./internal/cli -count=1`（全包）。
  - ⓞ 规则无证据，判定依次返回 continue、continue：共推回 2 次；第 3 轮 `Pushed[promise]==2`，假 runner 返回 false，不再推回。
  - ⓟ `--verify` 加 unverified_write 证据，判定返回 continue：推回 1 次。
  - ⓠ 判定返回 false：不推回，结果原样返回。
  - ⓡ 每轮判定收到的 `UserRequest` 都是原始 prompt。
  - ⓡ2 stream-json 输出行的 `kind` 为 `stall`（PS5）。
  - 现有 run 推回测试（含 `TestNudgeAfterTurnPromptText`）除机械补参数外不改即过。
  - 反向验证 RV5：去掉“hits 为空时判定”的分支，ⓞ 应失败。
- 完成标准：ⓞ–ⓡ2 通过；cli 全包通过；改动的既有测试已在提交说明中列出；RV5 有记录。
- 依赖：T3。

### T5 chat 接入与 `:go` 兜底（设计“宿主接入 · chat auto”“`:go` 兜底”、PF14–PF16）【核心】

- 文件：`internal/chat/chat_turn.go`、`chat_nudge.go`、`chat_go.go`、`chat_go_test.go`、`steering.go`、`render.go`；`internal/i18n/catalog/{en,zh}/status.ini`。
- 动作：
  1. `steering.go`：新增 `func (t *turnInput) unacceptedCount() int`，加锁返回未接收的插话数；接收者为 nil（steering 关）时返回 0。
  2. `render.go`：新增 `func (r *Renderer) Judging(label string)`，设置转圈标签并启动转圈；转圈关闭时为 no-op。
  3. `nudgeState` 新增两个字段：
     - `request string`：最近一次键盘输入的请求；`:go 文字` 也算；注入回合不覆盖。
     - `hadTurn bool`：
       - 取值：首次需要时懒查 `runner.LastReply(ctx, sessionID)`，有回答即为 true，结果缓存；每次完成回合后直接置 true。这样 `--resume` 打开的旧会话按存储算，已存在但没有回合的会话不算。`chat.go` 不改。
       - `:rewind`、`:undo`、`:compact` 不清除它。
  4. `chat_turn.go`：在 `runner.Run` 返回之后、`turn.end()` 之前，对正常完成且非 yield 的结果，按以下顺序处理：
     - 先把回答显示完：`if !s.render.Finish() && result.Output != "" { s.render.Answer(result.Output) }`，原来在 end 之后的这段移到这里，不重复执行（PP7）。
     - 再调用 `push, all := s.nudgeDecide(turnCtx, result, turn)`。
     - 被拒工具提示、提示行、Status、`recordNudge` 仍在 `turn.end()` 之后，顺序不变。
     - `autoPushGate` 之前复查：`!s.hasFollowUp()`，且当前模式仍为 auto。任一不满足就改为显示提示行、不推回。
  5. `chat_nudge.go`：`nudgeCheck` 拆成 `nudgeDecide`（决定）与显示两部分。`nudgeDecide`：
     - 先取 findings，过 `decideAutoPush`。
     - 结果为空时，以下条件全部满足才判定：auto 模式、键盘链、不以问句结尾、`!hasFollowUp()`、`len(result.ReturnedSteers)+turn.unacceptedCount()==0`。
     - 判定时先 `s.render.Judging(tr("status.nudge.judging"))`，文案为“判断是否中途停下…”，不写“可取消”；再调用 `runner.StallFinding(turnCtx, …, StallInput{UserRequest: s.nudge.request, Pushed: s.nudge.pushed})`。
     - `ok` 时 `push = NudgePushes([f], pushed, false)`，`all = append(findings, f)`，被额度滤掉的规则证据仍保留在 `all` 里（PP10）。
     - 提示模式照旧，不判定。
     - 判定依赖抽成 `chatState` 上的 `stallFinding` 函数字段，测试可以替换；字段为 nil 时懒缺省调用 `s.runner.StallFinding`，直接构建 `chatState` 的既有测试 harness 不会 panic（PP15）。
  6. `chat_go.go` 的 `goTurn`，`default` 分支：
     - `hadTurn` 为 true 时：发通用继续文本（常量 `goContinuePrompt`）；`recordNudge([{Rule: go-continue, Kind: stall, Evidence: "手动继续"}], nil)`，计数由 `recordNudge` 完成，不另加；标记键盘链；`nextPush=true`。
     - `hadTurn` 为 false 时，仍提示 `status.go.nothing`。
- 验证：先跑 `go test -race ./internal/chat -run 'TestGoTurn|TestNudgeDecide|TestRunTurnAutoPush|TestUnacceptedCount' -count=1`，再跑 chat 全包。
  - ⓢ `goTurn` 兜底：`hadTurn` 为 false 时提示；为 true 时 line 等于 `goContinuePrompt`、`injected=true`、`pushed[promise]` 恰好加 1、trace 规则为 `go-continue`。
  - ⓣ `nudgeDecide` 在下列情况不调用替换后的 `stallFinding`：提示模式、非键盘链、问句、有排队、有未接收插话、已有可推证据。
  - ⓤ 判定返回 continue 后，复查发现有排队或模式已改为 hint：不推回，显示提示行。
  - ⓥ `request` 不被注入回合覆盖。
  - ⓥ2 `unacceptedCount` 在 nil 接收者上返回 0。
  - ⓥ3 `hadTurn`：有 `LastReply` 的会话为 true，无回合的会话为 false。
  - 反向验证 RV6：去掉复查，ⓤ 应失败。
- 完成标准：ⓢ–ⓥ2 通过；chat 全包通过；RV6 有记录。
- 依赖：T4。

### T6 ptye2e、评测集与评测入口、文档（设计“验证与评测”“文档同步面”）

- 文件：
  - ptye2e：`test/ptye2e/chat_nudge_test.go`、`fakellm_test.go`（判定请求识别与延迟允许修改 `ServeHTTP`）。
  - 评测：`internal/wiring/stall_judge_eval_test.go`（新）、`scripts/eval/stalljudge/cases.json`（新）。
  - 文档：`README.md`、`README.zh-CN.md`、`docs/usage/gofer-personal-agent.md`、`skills/suga-guide/references/{chat,rules,config}.md`、CHANGELOG。
- 动作：
  1. ptye2e 假模型：system 第一行等于 `stalljudge.Marker` 时视为判定请求，按场景返回 verdict，可配置延迟。场景运行时 `chat.steering` 保持缺省开（若缺省不是开，场景内显式开启）。新增四个场景：
     - ⑨ auto 模式，回合有工具调用、以陈述句结束，判定返回 continue：出现自动继续行；trace 里有 `name=judge decision=continue` 与 `pushed`。
     - ⑩ 判定延迟 2 秒，期间按 Esc：不推回，chat 仍在，trace 为 `decision=canceled`。
     - ⑪ 判定期间 Tab 排队一条消息：不推回，排队消息作为下一回合先跑。
     - ⑫ 新会话第一回合结束后输入 `:go`：模型收到通用继续文本。

     每个场景做一次反向验证（RV7–RV10）。
  2. `stall_judge_eval_test.go`（`//go:build judgeeval`）：
     - 照 `origin_judge_eval_test.go` 写，用 `newStallJudge` 加载真实配置（`SUGA_CONFIG`）。
     - 用例路径取 `STALL_EVAL_CASES`，输出写到 `STALL_EVAL_OUT`（每例一行：decision、脱敏理由、耗时），重复次数取 `STALL_EVAL_REPEAT`。
     - 每次判定套 20 秒超时，与线上一致。
  3. `cases.json`：
     - 字段：`id, kind(stall|done|wait), split(tune|holdout), user, answer_tail, tool_count, last_tools`。
     - 数量：至少 28 例。holdout 至少 20 例（停下类至少 8 例，完成类与等人类合计至少 12 例，即设计下限）；tune 至少 8 例。
     - 来源：至少 5 例取自我提供的真实摘录（已脱敏）。
  4. 文档：按设计的“文档同步面”逐项写，并写明以下几点：
     - `agents.nudge_judge` 缺省开；判定模型怎么选；会向判定模型发送哪些数据；
     - 在规则文件里写 `stall-judge` 不生效；
     - steering 关闭时 Ctrl-C 的限制。

     CHANGELOG 写入「未发布」。
- 验证：
  - Linux 跑 `make smoke-go`。
  - `go vet -tags judgeeval ./internal/wiring` 能编译。
  - `grep -rn` 内部名清单（由我在任务书里给出）在 cases.json 与文档中无命中。
- 完成标准：四个场景通过，反向验证有记录；评测入口可编译；文档与 CHANGELOG 完成。
- 依赖：T5，以及 T7a。

### T7a 真实 trace 抽样（我执行，与 T1–T5 并行）

- 文件：不改代码。抽样结果只写 `tmp/suga-stalljudge/`。
- 动作：
  - 主机 job 用已安装的 suga 跑 `suga inspect trace --json`，从近期会话里挑出以陈述句结尾、有工具调用的回合，取其请求、回答结尾与工具摘要。
  - 我手工脱敏：路径、项目名、人名换成占位，并标出 stall/done/wait。
- 验证：脱敏后的文件用 `grep` 查内部名清单，无命中。
- 完成标准：至少 5 例，已脱敏并标注，在 T6 开始前交给子 agent。
- 依赖：无（只读主机数据，不碰 worktree）。

### T7 全量验证、真实评测、合并与清理（我执行）

- 文件：不改代码。主机脚本、隔离的 SUGA_HOME 与合并说明放 `tmp/suga-stalljudge/`。只有调整提示词时改 `internal/stalljudge/judge.go`，见第 4 步。
- 动作：
  1. rebase 与全量：
     - main 有新提交时，在 worktree 内 rebase，再重跑全量。
     - 容器内（worktree 根）跑 `TMPDIR=/tmp/sgotmp/stalljudge go test -race ./...`、`go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...` 和 `make smoke-go`。
     - 主机 Windows（gofer exec job，只写 `tmp/`）在 worktree 根跑 `go test ./...` 和 `make smoke-go`。
  2. 复核反向验证：抽查提交说明，亲自重跑 RV1、RV3、RV6。
  3. 真实评测：
     - 主机 job 跑 `go test -tags judgeeval -run TestStallJudgeEval ./internal/wiring/`。
     - 环境变量：`SUGA_CONFIG` 指向真实配置，`SUGA_HOME` 用隔离目录，`STALL_EVAL_CASES=scripts/eval/stalljudge/cases.json`，`STALL_EVAL_REPEAT=3`。
     - 验收只看 holdout：
       - 停下类每例 3 次中至少 2 次判 continue；
       - 完成类与等人类每次误判为 continue 不超过 1 例。
     - 中位耗时写进 `tmp/suga-stalljudge/eval.md`。
  4. 不达标时调提示词：
     - 由我修改 `internal/stalljudge/judge.go` 的提示词，只看 tune 集调整，最多调 2 轮。
     - 每轮重跑 holdout，修改记为 T2 Corrective。
     - 2 轮后仍不达标，停在这里交你决定（可选缺省改为 off，属 Semantic Amendment）。
  5. 真实 provider 冒烟：
     - 主机 job 用 worktree 构建的二进制，设隔离的 `SUGA_HOME` 和真实 `SUGA_CONFIG`，工作目录为 `tmp/suga-stalljudge/realws`。
     - 跑 `suga run --allow-write --verify "exit 0" -p "在当前目录建 a.txt、b.txt、c.txt，每建一个用一句话汇报"`。`--verify` 用来让 unverified_write 不占用推回；`exit 0` 在 Windows cmd 下可用。
     - 检查 trace 是否写入 `name=judge` 事件且 attrs 齐全：写入即通过，不论判定结果。
     - 第一回合没写入时（例如以问句结尾），换一句陈述式任务再跑一次；仍未写入就标 UNVERIFIED_REAL_ENV 并说明原因。
  6. 合并前核对（fail-closed）：
     - 主机 job 确认 `branch --show-current` 为 `main`、`status --short` 为空，记录 HEAD。
     - 执行 `git -C inhere-tools/suga merge --no-ff -F <合并说明的主机绝对路径> feat/stall-judge`，保留完整输出。
     - `merge-base --is-ancestor` 退出码须为 0。
     - 核对 CHANGELOG 新条目在「未发布」内。
  7. 合并后：
     - 在 issue `suga-anus` 评论里附上验证与评测结果，评论随 tracker 一起提交。
     - 主机 job 执行 `git worktree remove --force .worktrees/stalljudge` 和 `git branch -d feat/stall-judge`，再用 `worktree list` 核对。
- 完成标准：全量通过，评测达标；已合并到本地 main 并清理；issue 评论已提交。
- 依赖：T6。

## 回滚与恢复

- 恢复点：每个任务至少一个提交，且 `go build ./...` 通过。合并前所有改动只在 worktree 分支上。
- 合并后回滚：
  - 可以 revert 合并提交，或设 `agents.nudge_judge: off` 立即停用。
  - revert 后，`agents.nudge_judge` 成为未知键，CHANGELOG 写明。
- 风险：
  - **外部来源裁决被抽取改坏**（安全相关）：用 characterization ⓐ–ⓑ3、RV1、RV2、RV2b 守住，originjudge 与 wiring 现有测试不改即过，T7 亲自重跑 RV1。
  - **推回过多或循环**：promise 桶封顶 2 次，判定失败一律不推回；ⓞ 与 RV3 守住。
  - **chat 交互回退**（Esc、排队、Stop 顺序）：现有 chat 和 ptye2e 用例不改即过，另加 ⑩⑪。
  - **缓存**：判定是独立请求；推回回合是普通追加的 user 消息，主请求前缀不变。
  - **评测不达标**：只按 tune 集调提示词，最多 2 轮；holdout 仍不达标就停在 T7，交你决定是否把缺省改为 off（属于 Semantic Amendment）。
- 设计 0.3 未复核修订的落点：

  | 0.3 修订 | 任务 | 验证 |
  |---|---|---|
  | SF11/PF17 抽取前补 characterization | T1 | ⓐ–ⓑ3、RV1、RV2、RV2b |
  | PF14 Esc 只在 steering 开时可取消，转圈文案不写“可取消” | T5、T6 | ⑩、文档 |
  | PF15 判定后复查排队与模式 | T5 | ⓤ、RV6、⑪ |
  | PF16 拆分与只读插话方法 | T5 | ⓣ |
  | PF3/PF7 残余（规则文件说明、`--resume` 算已有回合） | T5、T6 | ⓢ、文档 |

## 人工 Gate

1. 计划批准（评审后），并确认执行者：T1–T6 由 sonnet 子 agent 在容器内完成，T7a、T7 由我执行。批准时披露：
   - 设计 0.3 的修订未复核；
   - 计划评审的轮次、行数与 ledger 状态；
   - 计划对设计的细化，请逐项认可：
     - 评测分 tune 与 holdout 两组，验收只看 holdout，holdout 规模不低于设计下限；
     - 不达标时调提示词，最多 2 轮；
     - 既有测试只允许加 `agents.nudge_judge: off`；
     - chat 先显示完回答再判定。

   第 2 轮若仍有 `CORE_BLOCKING`，按规则交你三选一。
2. 执行请求：由你指示开始实施。范围覆盖建 worktree 分支 `feat/stall-judge`、rebase、合并到本地 main 与清理，不含 push。
3. 外部动作 Gate：push、tag、发版、安装都需要你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D7 共用调用与选型、originjudge 等价（SF11/PF17、PF12） | T1、T3 | ⓐ–ⓑ3、RV1、RV2、RV2b、ⓝ、RV4b |
| D1 判定与输入、脱敏、严格解析（PF6、PF9） | T2、T3 | ⓒ–ⓖ2、ⓚ |
| D3 stall 同 promise 桶、不受 `--verify` 跳过（PF2） | T3、T4 | ⓗ、ⓟ、RV3 |
| D4 失败与取消不推回 | T3、T4、T5 | ⓙ、ⓠ、⑩ |
| D5 过滤后无可推证据才判定（PF1）；初筛（PF10） | T3、T4、T5 | ⓘ、ⓞ、ⓟ、ⓣ、RV4、RV5 |
| D6 只受 `agents.nudge_judge` 控制、超时固定、缺省 on（Q1） | T3、T6 | ⓜ、文档 |
| D2 run 与 chat auto 判定，提示模式与 ACP 不判定（PF4、PF5、PF14–PF16） | T4、T5、T6 | ⓞ、ⓣ、ⓤ、RV6、⑨–⑪ |
| `:go` 兜底（Q2、PF7） | T5、T6 | ⓢ、ⓥ3、⑫ |
| 记录与可观测（PF8）、用量不计入、stream-json kind | T3、T4、T6 | ⓙ、ⓙ2、ⓛ、ⓡ2、⑨ |
| 评测与真实 provider（PF11、SF6、SF7） | T7a、T6、T7 | 抽样脱敏 grep、holdout 3 次达标、真实 run |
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
  - `--injected` 的 run 会把注入文本当作用户请求交给判定（PP14，DEFERRED），合并后另开 issue。

批准记录：2026-12-01 用户原话“批准计划 0.3，开始实施”，回应包含计划 0.3 未复核修订、四项细化（tune/holdout、调参上限 2 轮、既有测试只加 `agents.nudge_judge: off`、先显示回答再判定）、执行分工与仪式成本（2 轮，报告 965 行，计划 538 行）的批准请求。执行者：T1–T6 sonnet 子 agent（容器），T7a、T7 监督会话。授权本地实施、合并到本地 main 与清理；push、发版另行授权。

T7 评测记录（2026-12-01）：
- 修正：判定输出上限 300 → 2048（带思考的判定模型把 300 全用于思考、回复为空），记为 T2 Corrective（7fdd574a）。
- 验收组 3 次（修正后）：`command-code/deepseek-v4.1-flash` 0 失败、中位 2.4 秒、停下类全中，误判 1/1/2；`command-code/hy4-flash` 2 次空回复，误判 2/2/1；不配 `models.judge` 回退主模型 36% 超时。
- 多出的误判主要来自 `real-22`：用户已说“待确认的按推荐来”，回答仍停下问 push 与计划批准，判定“没做完”有据。用户 2026-12-01 选择 A：标注有争议，移入 tune，不调提示词；移后 holdout 22 例（停下 10、完成与等人 12），满足下限。
- 用户已在自己的配置中设 `models.judge`；真实 `suga run` 写入判定事件（回退主模型时为超时，attrs 齐全）。

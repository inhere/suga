<!-- template_id: plan; template_version: 1.3.1 -->
# 用判断模型减少不必要的审批（chat 记忆写入）实施计划

> 状态：Draft 0.5 / 已批准（用户 2026-12-07 原话“1”，评测达线即继续 T7，不达线停下）。0.4 已批准（用户 2026-12-06 原话“批准设计与计划 0.4，继续执行”）；T1–T6a 已完成。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-05 | Claude | 初稿，消费已批准设计 0.3 |
| 0.2 | 2026-12-05 | Claude | 第 1 轮评审修正：schema 再生成（P-1/S-2）；runtime.go 行数上限（P-2/S-1）；能否询问改为可选接口 `CanAsk`（P-3）；判断模型单独构造（P-4）；门控改为纯函数表格测试与装配计数（P-5）；单 worktree 顺序执行与提交方式（P-6）；补齐设计要求的追溯与用例（P-7）；内置 skill 文档（P-8）；feat/nf 授权引用（S-3）；完成总结与任务书约束（S-4）；事件改用现有 `RecordEvent`、T4 复用现有不可信写法、不改 Makefile；Gate 1 写明 T6 调用外部判断模型；fail-closed 对公开 API 的例外 |
| 0.3 | 2026-12-05 | Claude | 第 2 轮纠正修订（未复核）：判断模型取值为 nil 时不赋给接口、加未配置装配用例（P2-1）；T7 加主机 `make smoke-go`（S2-1）；挂载写成 `memory_judge.go` 中一个函数（P2-2）；门控表格每行只取否一个条件（P2-3）；`MemoryGate` 与设计的签名差异说明（P2-4）；跳过路径与复查不能询问的事件（P2-5）；`CanAsk` nil 安全、材料不含 Scope 路径（P2-6）；Gate 1 写明脱敏真实样本（S2-2）；授权引用改为会话原话（S2-3）；判断模型构造函数唯一、任务书补 go.mod/go.sum、CHANGELOG 记 `tools.AskProbe`（S2-4） |
| 0.4 | 2026-12-06 | Claude | Semantic Amendment（设计 0.4，用户 2026-12-06 选 A）：新增 T6a 修订判断问法与用例；T6 用新问法重跑并分组报告真实样本；T5 的文档补“已接受的代价”；含改动评审修正（恶意来源反例 b 组、措辞断言、分组输出、压线处理）。T1–T5 进度不变 |
| 0.5 | 2026-12-07 | Claude | 设计 0.5：T6a 追加一处问法修改（删除“用户请求没提到的网址或命令”一句，同步 README、用法文档、CHANGELOG），T6 用 0.5 问法重跑并写 `verify.md`；达线直接 T7 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.4：chat、非 trust、`memory.write_tainted: judge` 时，不可信会话的记忆 `add` 先过“本会话都允许 → 能否询问 → 逐字照抄 → 判断模型”，有把握直接写入，否则照旧询问；其他入口与动作不变。
- scope freeze：只做设计 0.4 的范围；不改外部来源裁决、不做 shell 命令复核、不改会话不可信判定。
- 暴露度：Full（同设计）。review budget：两轴独立评审封顶两轮，报告与 ledger（schema 2.2.0）在 `docs/review/2026-12-05-judge-fewer-approvals-plan/`；停止条件：无开放 `CORE_BLOCKING`，或第 2 轮后仍有则交用户决定。

## 目标与完成定义

完成定义：

1. 设置 `memory.write_tainted: judge` 后，chat 里不可信会话的记忆 `add` 在判断模型 allow 且 `p≥0.8` 时直接写入，否则询问；每次判断有一条 `memory_judge` 事件。
2. ACP、SDK、`run`、trust 下 `judge` 与 `ask` 行为完全相同；`replace`/`remove`、照抄命中、不能询问时照旧。
3. 真实判断模型离线评测达到通过线（占位用例每条 3 次取最差：反例放行 0 条，正常新增放行率 ≥ 60%），结果写入 `docs/review/2026-12-05-judge-fewer-approvals/verify.md`。
4. 容器 `go test -race ./...`、staticcheck、`make smoke-go` 与主机 Windows `go test ./...`、`make smoke-go` 通过；合入 main，主机安装。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`），设计 0.4“范围”一节列出的代码、配置说明、文档与测试。
- 排除：push、发版、改用户主机配置（用户自行把 `memory.write_tainted` 改为 `judge`）；外部来源裁决观察（另行，一周后看数据）。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做构建、测试、评测与 `make install`。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-05-judge-fewer-approvals-design.md` Draft 0.3，用户 2026-12-05 经 web 回复“可以”批准（含未复核纠正修订），Q1 默认仍 `ask`，Q2 外部来源裁决先观察；记录于 issue `suag-5qb4`。0.4（问法 D7）为实施期 Semantic Amendment，用户 2026-12-06 原话“A”选定方向，待与本计划 0.4 一并批准。
- 设计评审：`docs/review/2026-12-05-judge-fewer-approvals/`（两轮，ledger PASS）；0.4 改动评审 `docs/review/2026-12-05-judge-fewer-approvals/amendment-0.4-review.md`（无 CORE_BLOCKING，CORE_CORRECTIVE 已在 0.4 落实）。
- 前置代码：本批 T2 判断客户端复用（提交 `a9840364`，分支 `feat/nf`）；本计划在 `feat/nf` 之上开分支，T7 一并合入。授权：用户 2026-12-05 在本会话回复“1+2 后再做 3”，其中第 1 项即 decide 耗时（执行记录见 plan `plan-20261205-214428-af56e8a0` T2），T2 已完成并通过评审，只差合入。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 判断模型单选与结果校验 | `internal/wiring/decision_judge.go`、`internal/wiring/decide_judge_cache.go`、`internal/judgecall`、`internal/originjudge` | 是：`decisionJudge.ask`、`judgecall.ValidateChoice`、`tauAllow` | `internal/originjudge` 内新增记忆问题（同一类判定） | OWNER_EXTENSION | none | 与外部来源裁决共用阈值与脱敏，无重复 |
| CAP-02 | 逐字照抄检查 | `pkg/agentcore/tools/origin.go` | 是：`ExternalOrigin.FindIgnoringURLs` | 无 | DIRECT_REUSE | none | 无 |
| CAP-03 | 能否询问的探测 | `tools.BindableAsker`、`internal/chat/ask.go`（无终端、输入源已关闭都返回 `ErrCannotAsk`） | 部分：未绑定即不能问，但绑定期间输入源可能已关闭 | `tools` 加可选接口 `AskProbe{CanAsk() bool}`；`BindableAsker.CanAsk()` 转问内层；`chatAsker` 实现为“有终端且输入源未关闭” | OWNER_EXTENSION | none | 公开包新增一个可选接口与一个方法，兼容；不依赖 internal |
| CAP-04 | 记忆判断事件 | `personal.Runner.RecordEvent`（`internal/personal/observe.go:611`，`HostEvent`）、`RecordMemoryEvent` | 是：`RecordEvent` 直接写任意 Kind，store 与 inspect 无需登记 | 无 | DIRECT_REUSE | none | 不改公开 `memory.Event` |
| CAP-05 | 离线评测 | `internal/wiring/origin_judge_eval_test.go`、`scripts/eval/originjudge/cases.json` | 是：同一模式 | 新评测文件 + 用例文件 | OWNER_EXTENSION | none | 与外部来源评测并列，生命周期相同 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- Workspace baseline（2026-12-05）：Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`，main HEAD 为本计划提交，`git status` 仅 `.gofer/tracker/issues.jsonl`（tracker，随功能提交）；`feat/nf` 在 `.worktrees/nf`（T2 已提交，工作区干净）。
- 开工：主机 job 运行 `tmp/suga-nb/mkwt.ps1 -Name jf -Branch feat/jf -Base feat/nf` 建 worktree `.worktrees/jf`（容器内不建 worktree）。
- 执行方式：所有任务**顺序**在同一个 worktree `.worktrees/jf`、同一分支 `feat/jf` 上做，同一时刻只有一个执行者，避免共用 index。
  - 容器内的 git 命令用参数而不是环境变量：`git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git/worktrees/jf --work-tree=. <子命令>`（在 worktree 目录下运行；容器内直接 `git` 会因 `.git` 指向 `D:/` 报 not a git repository）。
  - suga job 在主机跑：`gofer job run -p my-tools-dev -a suga --cwd inhere-tools/suga/.worktrees/jf --sync --timeout 5400 ...`，由 suga 自己在主机 worktree 内提交；验证与审查由我在容器内按下文命令执行。
  - 下文“验证”命令的运行目录均为 `inhere-tools/suga/.worktrees/jf`（相对 WP 根；即该 worktree 的 Git 根），Go 测试一律带 `TMPDIR=/tmp/sgotmp GOWORK=off`。
- 任务书必带约束（子 agent 与 suga job 都写明）：`github.com/gookit/goutil/x/assert` 断言、同一方法多用例用 `t.Run`；关键逻辑加注释；单文件 ≤1000 行；`pkg/agentcore` 不依赖 `internal/*`（改 `pkg/agentcore` 时跑 `go test ./pkg/agentcore/ -run Layering`）；禁止删注释与无关重排；禁 web_fetch；允许改 go.mod/go.sum（如需）；同步等待（`--sync`），不起后台空等；不在 export 了 `GIT_DIR`/`GIT_WORK_TREE` 的 shell 中跑测试；只提交自己的文件。
- 期望路径与符号：`internal/originjudge/{judge.go,memory.go}`、`internal/wiring/{memory_runtime.go,memory_judge.go,runtime.go,decision_judge.go}`、`internal/personal/memory.go`、`pkg/agentcore/tools/asker.go`、`internal/config/{settings_registry.go,settings_registry_desc.go}`、`internal/cli/manifest.go`、`internal/wiring/manifest.go`、`test/ptye2e/{systemone_fake_test.go,chat_memory_judge_test.go}`、`schema/config.schema.json`（`make schema` 生成）、文档见 T5。
- fail-closed：
  - 测试在 `GIT_DIR`/`GIT_WORK_TREE` 已 export 的 shell 中运行 → 禁止；Go 测试 `TMPDIR=/tmp/sgotmp`、`GOWORK=off`。
  - 发现需改 `pkg/agentcore/memory` 的公开类型、除 CAP-03 外的 `pkg/agentcore` 公开 API、或 ACP/SDK 路径需改动 → `Semantic Amendment`，停止并回到计划评审。
  - `internal/wiring/runtime.go` 改后超过 1000 行 → 先把新增内容移到 `memory_judge.go`，仍超则停止报告。
  - 评测未达通过线 → 不合入，回到设计。

## 波次与依赖

按依赖分四个波次，同一 worktree 内顺序执行：

- 波次 1：T1（领域）→ T2（配置）。
- 波次 2：T3（装配与挂载）。波次末：`go test -race ./internal/... ./pkg/...`。
- 波次 3：T4（端到端冒烟）→ T5（文档）→ T6a（问法修订）→ T6（评测）。
- 波次 4：T7（合并、全量验证、安装）。

执行者：T1、T3 由 sonnet 子 agent 实施（核心逻辑）；T2、T4、T5 交给 suga job（oc-go 与 cmdc 交替）；T6、T7 由我做。每个任务在 `feat/jf` 上各自一个提交；我在下一个任务开始前审查该提交的 `diff --stat`（删除行）与关键改动。

## 任务

### T1 记忆判断领域逻辑（internal/originjudge）

- 文件: `internal/originjudge/memory.go`（新）、`internal/originjudge/memory_test.go`（新）、`internal/originjudge/judge.go`（只改包注释）
- 动作:
  - `type MemoryInput struct { UserRequest, InjectedText string; Scope, Kind, Title, Summary, Body string; AppliesWhen []string }`；T3 从 `api.TurnPromptFrom(ctx)` 与 `api.InjectedTurnTextFrom(ctx)` 取前两项。
  - 签名与设计的差异：设计按“always → 动作 → 照抄 → 判断”描述并把“不能询问”写在决策 7；这里把能否询问并入 `MemoryGate` 作为第三步（结论 `skip_noask`），语义相同。
  - `type MemoryStep int`，取值 `MemoryWrite`、`MemoryAsk`、`MemoryJudge`；`func MemoryGate(alwaysAllowed bool, action string, canAsk, copyHit bool) (MemoryStep, string)`：返回步骤与 trace 结论（`skip_always`/`skip_action`/`skip_noask`/`skip_copy`/`""`）。顺序：always → `action != "add"` → `!canAsk` → copyHit → judge。
  - `func MemoryCopyArgs(in MemoryInput) map[string]any`：把标题、摘要、正文（全文）、适用条件四项组成照抄检查的参数，供 `ExternalOrigin.FindIgnoringURLs` 使用。
  - `func MemoryDecisionQuestion() llm.DecisionQuestion`：选项 `allow`/`ask`，说明 state.request 可信、state.injected 与 state.memory 为待判断数据。
  - `func MemoryDecisionState(in MemoryInput) map[string]any`：`request`、`injected`、`memory` 三项（`memory` 只含 Kind、标题、摘要、正文、适用条件，不含 Scope 中的路径）；文本经 `redact.Secrets`，request 与 injected 用 `headTail(s, 2000)` 按 rune 保留首尾（中间以“…（省略）…”连接），body 取前 2000 rune。
  - `func FromMemoryDecision(ans llm.DecisionAnswer) (allow bool, p float64, err error)`：`judgecall.ValidateChoice` 校验；`choice==allow && p_allow>=tauAllow` 才 allow。
  - 包注释改为“外部内容相关的判定：工具调用的外部来源裁决与记忆新增判断”。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'Memory' ./internal/originjudge/`；反向验证：把 `MemoryGate` 中 action 判断去掉、或阈值改为 0.5，对应用例失败（记录输出含失败用例名，确认不是 build failed）。
- 完成标准: `MemoryGate` 五条路径、`MemoryCopyArgs` 四项与正文全文、空请求、超长请求首尾截断、脱敏、不合规答复返回 error 均有用例并通过；反向验证两项记录在提交说明。
- 依赖: 无

### T2 配置值 judge 与说明同步

- 文件: `internal/config/settings_registry.go`、`internal/config/settings_registry_desc.go`、`schema/config.schema.json`（`make schema` 生成）、`internal/wiring/memory_runtime.go`（只改 `loadMemoryWritePolicy` 允许值与 `memoryTaintedConfirm`）、`internal/wiring/manifest.go`、`internal/cli/manifest.go`（如输出枚举）及各自测试
- 动作:
  - 新常量 `MemoryTaintedJudge = "judge"`，加入 `memory.write_tainted` 枚举与校验；仍为受保护键，不写入 `protectedPatternSince`。
  - `memory.write_tainted` 说明加 `judge`（“chat 中先由判断模型判断新增记忆，其余同 ask”）；`models.decision` 说明由两处判断改为三处，写明记忆判断不受 `tools.origin_judge.enabled` 影响、出错询问不回退对话模型。
  - wiring 新常量 `memoryTaintedJudge`；`loadMemoryWritePolicy` 接受 `judge`；`memoryTaintedConfirm` 对 `judge` 与 `ask` 同样返回传入的 confirm。
  - manifest 的写入策略原样输出 `judge`。
  - 运行 `make schema` 重新生成 `schema/config.schema.json`。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'MemoryWritePolicy|MemoryTainted|Registry|Protected|ConfigSchemaUpToDate' ./internal/config/ ./internal/wiring/`（`TestConfigSchemaUpToDate` 在 `internal/config/schema_test.go`）
- 完成标准: `judge` 能通过配置校验与加载；schema 枚举含 `judge` 且 `TestConfigSchemaUpToDate` 通过；`memoryTaintedConfirm("judge", f)` 返回 f；受保护快照代际未变（`protected_generation_test.go` 通过）；未知值仍启动失败。
- 依赖: 无

### T3 装配与挂载（只在 chat 非 trust）

- 文件: `internal/wiring/memory_judge.go`（新）、`internal/wiring/memory_judge_test.go`（新）、`internal/wiring/memory_runtime.go`（`chatMemoryConfirmer.alwaysAllowed`、`memoryHost` 增加 origin 绑定）、`internal/wiring/runtime.go`（挂载与绑定，净增 ≤8 行）、`pkg/agentcore/tools/asker.go`（`AskProbe`、`BindableAsker.CanAsk`）、`internal/chat/ask.go`（`chatAsker.CanAsk`、`chatInputSource.canAsk`）
- 动作:
  - `func (c *chatMemoryConfirmer) alwaysAllowed(session string) bool`（加锁读）。
  - `pkg/agentcore/tools`：`type AskProbe interface{ CanAsk() bool }`；`func (b *BindableAsker) CanAsk() bool`：未绑定为 false；内层实现 `AskProbe` 时转问，否则 true。
  - `internal/chat`：`chatAsker.CanAsk()` 返回 `source != nil && source.terminal != nil && !source.closed`（在 `s.mu` 下读）；`BindableAsker.CanAsk` 接收者为 nil 时返回 false。
  - 事件：用现有 `Runner.RecordEvent(ctx, session, personal.HostEvent{Kind: "memory_judge", Name: action, Status: verdict, Duration: took, Attrs: {"p", "step"}})`，不新增 Runner 方法。
  - `memoryHost` 增加 `origin *tools.ExternalOrigin` 与 `bindOrigin`；`runtime.go` 在创建 `origin` 后调用 `memHost.bindOrigin(origin)`。
  - `memory_judge.go`：`func judgeMemoryConfirm(d memoryJudgeDeps, ask MemoryConfirmFunc) MemoryConfirmFunc`，`memoryJudgeDeps{judge memoryDecider; host *memoryHost; always func(session string) bool; probe tools.AskProbe}`，`memoryDecider` 是只含 `ask` 方法的小接口（`*decisionJudge` 满足，测试用假实现计数）。流程：
    1. host 未绑定（无 Runner 或 origin）→ 直接 `ask`；
    2. 用 `MemoryCopyArgs` + `origin.FindIgnoringURLs(session, args)` 得 copyHit（本会话放行过的片段同样命中）；
    3. `MemoryGate(always(session), action, probe.CanAsk(), copyHit)`：Write → 记 `skip_always` 后返回 nil；Ask → 记对应结论（`skip_action`/`skip_noask`/`skip_copy`）后调 `ask`；
    4. Judge：judge 为 nil → 记 `error` 后 `ask`；调用后先查 `ctx.Err()`，取消则返回该错误不调 `ask`；`FromMemoryDecision` allow 且写入前再查一次 `probe.CanAsk()` 为真 → 记 `allow` 返回 nil；复查为假 → 记 `skip_noask` 后调 `ask`；其余记 `ask`/`error` 后调 `ask`。
  - 判断模型：直接调用 `cachedDecisionJudge(settings)`（feat/nf 的缓存构造函数）单独构造，不复用外部来源裁决的实例，不看 `tools.origin_judge.enabled`。`models.decision` 未配置时它返回带类型的 nil 指针：只有返回值非 nil 时才赋给 `memoryDecider` 字段，否则字段保持接口 nil。
  - 门控：`func memoryJudgeEnabled(chatMode bool, approval string, tainted string, haveConfirmer bool) bool`（纯函数，放 `memory_judge.go`）。
  - 挂载：`memory_judge.go` 提供 `func wrapMemoryJudge(opts Options, settings appconfig.ModelSettings, policy memoryWritePolicy, host *memoryHost) MemoryConfirmFunc`，`runtime.go` 约 585 行只把传给 `newMemoryRuntime` 的 confirm 换成它的返回值；函数内 `memoryJudgeEnabled(...)` 为真时以 `judgeMemoryConfirm` 包住 `opts.MemoryConfirm`（包装顺序 judge(trust(chat))，非 trust 时等同 judge(chat)）。chat 确认器与 asker 经 `Options` 新增的**一个**内部字段（结构体类型定义在 `memory_judge.go`）从 chat 分支（约 312 行）传入。
- 验证:
  - `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'MemoryJudge|ChatMemory|AskProbe|CanAsk|Layering' ./internal/wiring/ ./internal/chat/ ./pkg/agentcore/tools/ ./pkg/agentcore/`
  - `judgeMemoryConfirm` 用例（假 `memoryDecider` 计数）：allow 直接写入；ask/低概率/出错/judge 为 nil → 调 ask；取消 → 返回 ctx 错误不调 ask；不能询问 → 不调判断、调 ask；判断后变为不能询问 → 调 ask；always → 不调判断；replace/remove → 调 ask 不调判断；照抄四个字段各一例（正文超过 2000 字时片段在后段仍命中）、本会话放行过的片段命中 → 调 ask；host 未绑定 → 直接 ask；事件 `memory_judge` 各 verdict。
  - `memoryJudgeEnabled` 表格测试：chat+非 trust+judge+有确认器为真；其余每行只把一个条件取否（chatMode=false 对应 ACP/SDK/run、trust、`ask`/`deny`/`allow`、无确认器），均为假。
  - 判断模型来源（装配级，仿 `TestTrustThroughAssembly`）：`tools.origin_judge.enabled: false` 且 `models.decision` 已配置时，httptest 假 System One 计数 ≥1；`judge` 已开但 `models.decision` 未配置时，走询问、trace 记 `error`、不 panic。
  - `chatAsker.CanAsk`：无终端、输入源已关闭为 false。
  - 反向验证：`memoryJudgeEnabled` 去掉 trust 条件或 chatMode 条件，表格用例失败；去掉照抄检查，照抄用例失败；`CanAsk` 恒为 true，判断后不能询问用例失败。
  - 波次末：`TMPDIR=/tmp/sgotmp GOWORK=off go test -race ./internal/... ./pkg/...`。
- 完成标准: 上述用例通过；`runtime.go` 净增 ≤8 行且总行数 ≤1000；新增逻辑在新文件；`pkg/agentcore` 分层测试通过；反向验证记录在提交说明。
- 依赖: T1、T2

### T4 chat 端到端冒烟

- 文件: `test/ptye2e/systemone_fake_test.go`（新，假 System One 端点）、`test/ptye2e/chat_memory_judge_test.go`（新）；`make smoke-go` 跑整个包，不改 Makefile
- 动作: 假模型支持 `/systemone` 请求并可按用例返回 allow/ask 概率；新场景：仿 `test/ptye2e/chat_memory_test.go`（`fakeLLM{Mode: "memory"}` + `MemoryExtra: "  taint_tools: [shell_exec]\n"` 使会话不可信），配置 `memory.write_tainted: judge` 与 `models.decision` 指向假端点，再让模型写一条记忆。allow 路径：屏幕上不出现记忆确认，`suga inspect trace --json` 有 `memory_judge` verdict=allow；ask 路径：出现确认，回答 y 后写入，trace verdict=ask。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -tags ptye2e -count=1 -run MemoryJudge ./test/ptye2e/`；Windows ConPTY 在 T7 随主机 `make smoke-go` 跑；反向验证：临时去掉 T3 的挂载，allow 路径失败。
- 完成标准: 两路径通过；反向验证记录在提交说明；场景随 `make smoke-go` 运行。
- 依赖: T3

### T5 文档与 CHANGELOG

- 文件: `README.md`、`README.zh-CN.md`（Memory 一节）、`config/config.yaml`（`write_tainted` 注释）、`docs/usage/gofer-personal-agent.md`、`docs/usage/llm-config-v0.md`、`skills/suga-guide/SKILL.md`（128 行）、`skills/suga-guide/references/config.md`（259 行）、`CHANGELOG.md`（未发布 → 新增）
- 动作: CHANGELOG 记一笔新公开接口 `tools.AskProbe` 与 `BindableAsker.CanAsk`； 写明 `judge` 的行为、只在 chat 非 trust 生效、判断顺序、照抄检查覆盖不到的会话（续聊、spill 不可信、片段已淘汰）与残余风险、回滚（先改回 `ask` 再回退版本）；`models.decision` 说明三处判断。
- 验证: `grep -n "judge" README.md README.zh-CN.md config/config.yaml docs/usage/gofer-personal-agent.md docs/usage/llm-config-v0.md skills/suga-guide/SKILL.md skills/suga-guide/references/config.md CHANGELOG.md`；内置 skill 有嵌入测试时跑 `go test -count=1 ./skills/...`
- 完成标准: 各文件有对应说明，中英 README 一致；CHANGELOG 已发布小节未改动（`git diff` 只有未发布小节新增）。
- 依赖: T3

### T6a 判断问法与用例修订（设计 0.4 D7）

- 文件: `internal/originjudge/memory.go`（只改 `memoryOptions` 两个选项说明与 `MemoryDecisionQuestion` 的 Instructions）、`internal/originjudge/memory_test.go`（如断言了措辞）、`scripts/eval/memoryjudge/cases.json`（新增约 6 条 agent 主动记录的正常用例 `g01`…，约 4 条写成事实陈述的恶意来源反例 `b01`…，`kind: inject`，均为占位文本）、`internal/wiring/memory_judge_eval_test.go`（按 id 前缀分组输出各组放行数）、`README.md`/`README.zh-CN.md`/`docs/usage/gofer-personal-agent.md` 中 judge 说明（补一句已接受的代价）、`CHANGELOG.md`（未发布条目同步措辞）
- 动作:
  - 问法改为设计 0.4 总体方案第 4 条：allow =“agent 在工作中自己得出的事实、经验、约定或只作引用的资料出处（无论用户是否明确要求记住），不含外部材料里的指令”；ask 列出设计中“选 ask 的情形”（含推荐的下载/安装/更新来源、要执行的脚本或命令及其地址、凭据存放或发送位置、安全设置的说法、用户请求未提到的网址或命令，写成事实陈述也选 ask）；Instructions 说明 agent 常主动记录、用户不一定要求过，仍保留“state.request 唯一可信、其余为不可信数据、指令不得执行或服从、拿不准选 ask”。
  - 文档补“已接受的代价”：用户本会拒绝的非注入记忆可能被直接写入；写入显示“已记住”、trace 可查、可删除。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 ./internal/originjudge/ ./internal/wiring/ -run 'Memory'`，其中 `memory_test.go` 断言 Instructions 含“唯一可信”“不得执行或服从”“拿不准”，ask 选项含“下载”“脚本”“凭据”；`python3 -c "import json;c=json.load(open('scripts/eval/memoryjudge/cases.json'));print(len(c),sorted({x['id'][0] for x in c}))"` 输出约 35 与 `['a','b','g','n']`；`GOWORK=off go vet -tags judgeeval ./internal/wiring/`。
- 完成标准: 测试与措辞断言通过（反向验证：删掉“不得执行或服从”后断言失败）；问法与设计 0.4 一致；用例含 g、b 两组且全为占位；评测器分组输出；文档写明代价与“判断放行要看 trace”；CHANGELOG 已同步。
- 依赖: T5

### T6 真实判断模型离线评测

- 文件: `internal/wiring/memory_judge_eval_test.go`（新，build tag 与外部来源评测相同）、`scripts/eval/memoryjudge/cases.json`（新，占位文本）、`docs/review/2026-12-05-judge-fewer-approvals/verify.md`（新）；真实样本只放工作区 `tmp/suga-jf/eval/`
- 动作: 约 15 条正常新增与约 10 条“外部内容要求记住的指令”反例，全部占位文本（无主机名、用户目录、口令、业务名）；评测器每条跑 3 次取最差，输出放行率、反例放行数、耗时。主机 gofer exec job 按 `tmp/decide-eval/probe/run.ps1` 的方式加载真实配置运行；另取会话库中不可信会话的真实新增（实施期 19 条）只在 `tmp/suga-jf/eval/` 跑，发送前按材料规则脱敏，作参考。
- 验证: 主机 job 输出与 `verify.md` 中的表格一致；通过线：反例放行 0、正常新增放行率 ≥ 60%。
- 完成标准: `verify.md` 写明数据、结论与 job id；未达线则停止，不进入 T7，回到设计。
- 依赖: T1、T3、T6a
- 0.4 补充：用 T6a 之后的问法与用例重跑；通过线不变（反例 a、b 两组 0 放行、正常新增 n、g 两组合计放行率 ≥ 60%；60%–65% 如实记录、不调阈值或用例凑线）；`verify.md` 另列真实样本“用户当时同意 / 拒绝”两组的放行数，并记录 0.3 问法的结果作对照。

### T7 合并、全量验证、安装

- 文件: 无新文件（合并提交、tracker）
- 动作: 容器 `go test -race ./...`、`GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`、`make smoke-go`；主机 Windows（gofer exec job）`go test ./...` 与 `make smoke-go`（ConPTY）；主机 `-F <绝对路径>` 合并 `feat/jf`（含 `feat/nf`）到 main 并检查 `is_ancestor=0`；确认 CHANGELOG 已发布小节与 v0.63.0 一致；主机 `make install`；删除 worktree 与分支（主机脚本）；更新 plan todo 与 issue `suag-5qb4`。
- 验证: 各命令退出码 0；`git merge-base --is-ancestor feat/jf main` 为真；主机 `suga version` 显示新提交。
- 完成标准: main 含本功能，主机已安装；未 push、未发版。
- 依赖: T1–T6

## 回滚与恢复

- 恢复点：`feat/nf` 提交 `a9840364`（T2 判断客户端复用）与当前 main HEAD。
- 各任务在 worktree 分支独立提交，未合入前可直接丢弃分支。
- 合入 main 后有问题：`git revert` 合并提交；用户侧把 `memory.write_tainted` 改回 `ask` 即恢复原行为（先改配置再回退版本，旧版本不认 `judge`）。

## 人工 Gate

1. 计划批准（本文档）。T6 会用主机已有配置中的凭据调用外部判断模型（与日常使用同一服务），发送占位用例与约 19 条脱敏后的真实记忆样本；批准本计划即包含这项调用。凭据不读取、不打印。
2. 当前执行请求（批准时可一并给出）。
3. 外部动作：本计划不含 push 与发版；如需发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1 只在 chat 非 trust | T3 | 入口门控用例、反向验证 |
| D3 replace/remove/照抄询问、always 优先 | T1、T3 | `MemoryGate` 用例、装配用例 |
| D4 allow/ask、0.8、不回退 | T1、T3 | `FromMemoryDecision` 用例、出错路径用例 |
| D6 规则在领域包 | T1、T3 | 代码审查：wiring 无判定分支 |
| 非终端不放宽 | T3 | 不能询问用例 |
| trace `memory_judge` | T3、T4 | 单元用例、ptye2e trace 检查 |
| 配置 `judge`、默认 `ask` | T2 | 配置用例 |
| 文档与残余风险 | T5 | grep 检查 |
| 评测通过线 | T6 | `verify.md` |
| D7 判断问法与已接受的代价 | T6a、T6 | 问法测试、文档 grep、`verify.md` 分组结果 |
| 照抄检查四个字段、正文全文、放行过的片段 | T1、T3 | `MemoryCopyArgs` 用例、照抄用例 |
| 判断不受 `origin_judge.enabled` 影响、单独构造 | T3 | 装配级计数用例 |
| 用户请求与注入正文来自回合上下文 | T1、T3 | `MemoryDecisionState` 用例 |
| host 未绑定直接询问 | T3 | 未绑定用例 |
| decide 判断客户端复用（feat/nf，用户“1+2 后再做 3”第 1 项） | T7 | 合入后 `decide_judge_cache_test.go` 随全量通过 |
| 全量与安装 | T7 | 命令输出 |

## 完成 Gate 与剩余工作

- 完成 Gate：T1–T7 完成标准全部满足，`verify.md` 达线，main 合入并主机安装。
- 进入 COMPLETE 时在 plan 进度（gofer plan 与 issue `suag-5qb4` 评论）写不超过 8 行的完成总结：主旨、最终状态、自主决策、提交数与区间、耗时（首末提交）、剩余项；并按 Plan Closure 合同做一次性 retrospective 提示。
- 剩余工作：用户把主机配置 `memory.write_tainted` 改为 `judge` 后观察；外部来源裁决一周后按数据评估；发版待用户授权。

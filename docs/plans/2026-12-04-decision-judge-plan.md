<!-- template_id: plan; template_version: 1.3.1 -->
# 判断模型接入（suga-nsht） 实施计划

> 状态：Draft 0.3 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-04 | Claude | 初稿 |
| 0.2 | 2026-12-04 | Claude | 处理计划评审（PASS，7 条修正）：Verdict 承载 trace 字段；origin 上报用新增函数保持兼容，两处调用点列明；SDK 文档；外层预算与构建失败用例；两条路径都脱敏；origin 阈值只许收紧；T5 用临时 SUGA_HOME、T7 先补 type 再设 decision |
| 0.3 | 2026-12-04 | Claude | T5：origin copy 类预期改为 `ask` 或 `deny`（随设计 0.6，验收收紧） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

文档工作声明（SR1108、SR1408）：

- 思考模式：`RIGOROUS`。
- 核心目标：按设计 0.5 落地 `models.decision`，让 stall judge 与 origin judge 先问判断模型，失败时回退对话判断，并用评测证明准确率不降、耗时更短。
- scope freeze：只做设计 0.5 列出的配置、客户端、两个判断器、trace 字段与评测。
- 扩围策略：`DEFER_OR_REQUEST`。
- 评审预算与停止条件：一轮合并轴评审；有 `CORE_BLOCKING` 时修订后做一轮闭合确认，仍有阻断项时交用户决定。

## 目标与完成定义

完成定义：

- 设了 `models.decision`（`type: systemone` 的模型）时：
  - stall judge 与 origin judge（工具执行前、worker 审批两处）先走 System One；
  - 出错、短超时、客户端构建失败或答复无法识别时，回退对话判断。
- 未设 `models.decision` 时，现有测试全部通过，行为不变。
- 配置校验、答复校验、映射、回退、trace 字段都有单测，包括异常答复不判 `allow`、不判 `continue` 的反例。
- 真实模型评测按设计的验收线出报告。评测通过后，在用户主机配置中加入 `models.decision`。
- 容器内 `go test -race ./...`、staticcheck、`make smoke-go` 通过；Windows 主机 `go test ./...` 通过。

## 范围、排除项与授权

- 范围：设计 0.5「架构」一节列出的包与文件；`docs/usage/llm-config-v0.md`、`CHANGELOG.md` 的「未发布」节；`scripts/eval/originjudge/cases.json`。
- 排除：
  - 审批或规则判断改用判断模型；
  - `score` 题型、`assets` 图片输入；
  - `model_id` 未受保护的问题（另建 issue）；
  - push、发版。
- 授权：
  - 本地提交是默认授权；
  - 修改主机 `~/.suga/config.yaml` 加 `models.decision`，用户 2026-12-04 已同意，前提是评测通过；
  - push 与发版需另行授权。
- `host_or_non_offline_action=REQUIRED`
  - 真实模型评测在主机经 gofer exec job 运行，会调用 command-code 与 opencode-go；
  - 评测通过后修改主机配置。

## 输入与批准证据

- 设计：`docs/design/2026-12-04-decision-judge-design.md` Draft 0.6（0.5 批准后仅改正 origin 评测 copy 类的预期判定）。
- 设计批准：用户 2026-12-04 原话“批准设计 0.5，进入计划”。
- 设计评审：第 1 轮合并轴评审有 1 个 `CORE_BLOCKING`，已在 0.4 修订；闭合确认轮 PASS。0.5 是按确认轮意见所做的描述改正，未再复核。
- 探测脚本与结果：`tmp/judge-probe/`（工作区 tmp，不入库）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | System One HTTP 调用 | `pkg/agentcore/llm` 的 `newProviderClient`、`applyHeaders`、错误分类；openai/claude provider | 是：复用客户端、请求头、拒绝重定向、错误分类 | 在 `package llm` 内新增 `systemone.go` | OWNER_EXTENSION | 现有 provider 只实现对话接口，没有 `/systemone` 请求与响应 | 无新包；分层表不变 |
| CAP-02 | 判断选型与回退 | `internal/judgecall`、`judgeModelSpec`、`newStallJudge`、`originJudge.run` | 是：对话判断路径原样作为回退 | 在 judgecall 加 `Decide`，在两个判断器加映射 | OWNER_EXTENSION | 现有只有对话判断 | 无 |
| CAP-03 | 配置键与校验 | `ReadModelSettings`、settings registry、`model_catalog.go`、`config_candidate.go` | 是：沿用 `resolveModelRef` 与受保护键机制 | 原位扩展 | OWNER_EXTENSION | 没有 `systemone` 类型与 `models.decision` | 无 |
| CAP-04 | 评测 | `internal/wiring/*_judge_eval_test.go`（`judgeeval` 标签） | 是 | 增加环境变量选择判断模型 | OWNER_EXTENSION | 现有只评对话判断 | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| `pkg/agentcore/llm/systemone` 子包 | CAP-01 | 设计 0.4 评审：子包用不了 llm 未导出的辅助函数，还要改分层表；放进 `package llm` 即可满足 |
| 评测 CLI `--judge-model` | CAP-04 | 现有评测器是 go test；用环境变量即可，不新增 CLI |

## 前置检查与 fail-closed 条件

- Git root `inhere-tools/suga`。基线：集成分支 `feat/nb`，HEAD `c58bd1d0`，`git status --short` 为空。
- 实施 worktree：由主机脚本 `tmp/suga-nb/mkwt.ps1 -Name nb-nsht -Branch feat/nb-nsht -Base feat/nb` 创建，不在容器里 `git worktree add`。
- 实施由 sonnet 子 agent 在该 worktree 完成，我负责审查验收。任务书写明以下约束：
  - 不 export `GIT_DIR`/`GIT_WORK_TREE`；
  - 测试用 `TMPDIR=/tmp/sgotmp`；
  - 不做无关重排；
  - 只提交自己的文件。
- fail-closed，出现以下情况就停下，不自行变通：
  - 实施中发现需要改设计未列出的外部接口；
  - 需要新增包；
  - 答复校验无法区分合法与异常的答复。
  这些都按 `Semantic Amendment` 处理，回到计划评审与人工 Gate。
- 主机真实评测前确认 command-code 与 opencode-go 的密钥在主机 `.env` 中可用。不读取、不打印密钥。

## 波次与依赖

- 波次 1：T1（配置）与 T2（客户端），互不依赖。
- 波次 2：T3（判断器映射，依赖 T2）。
- 波次 3：T4（装配、回退与 trace，依赖 T1、T3）。
- 波次 4：T5（评测，依赖 T4），T6（文档与全量验证，依赖 T4）。
- 波次 5：T7（评测通过后修改主机配置，依赖 T5 通过）。

## 任务

### T1 配置：`systemone` 类型与 `models.decision`

- 文件：
  - `internal/config/providers.go`、`build_provider.go`、`model_catalog.go`；
  - `internal/config/settings_registry.go`、`settings_registry_readers.go`、`settings_registry_desc.go`、`config_candidate.go`；
  - 对应的 `_test.go`。
- 动作：
  - 新增常量 `ProviderTypeSystemOne = "systemone"`，只允许在模型级设置；provider 级设置时报错 `providers.<id>.type: systemone 只能设在模型上`。
  - `ModelSettings` 新增 `Decision *ModelSpec`，由 `resolveModelRef("models.decision", ...)` 解析。
  - 解析完成后检查：
    - `Decision` 的 `Provider.Type` 必须是 `systemone`；
    - 主模型、`Fallbacks`、`Compact`、`Idle`、`Handoff`、`Judge` 与 `agents.model` 的解析结果都不能是 `systemone`；
    - 报错文案：`<键>: <模型> 是判断模型，只能用于 models.decision`。
  - 模型目录把 `systemone` 模型标为不可切换。
  - `models.decision` 加入受保护键，并同步四处：`isModelSelectionKey`、读取器 case、registry、描述。
  - `ConfigEnumValues` 的 `.type` 加 `systemone`。
  - 改 `providers.*.models.*.type` 时也触发模型读取器的交叉校验。
  - `BuildProviderWithProxy` 遇到 `systemone` 时返回明确错误，说明它不能构建为对话 provider。
- 验证（在 Git root 运行）：`TMPDIR=/tmp/sgotmp go test ./internal/config/ -run 'Decision|SystemOne' -count=1`
- 完成标准：
  - 以下用例通过：provider 级报错；判断模型用于各个位置均报错，包括简写宽松匹配到判断模型；`models.decision` 指向对话模型报错；目录中不可切换；`config set` 改 `type` 当场报错。
  - 现有 config 测试全部通过。
- 依赖：无。

### T2 System One 客户端

- 文件：`pkg/agentcore/llm/systemone.go`、`pkg/agentcore/llm/systemone_test.go`。
- 动作：
  - 新增以下类型与函数：
    - `type DecisionQuestion struct{ Type, Instructions string; Options map[string]string }`
    - `type DecisionRequest struct{ Model string; State map[string]any; Questions map[string]DecisionQuestion }`
    - `type DecisionAnswer struct{ Type, Choice string; Noul *bool; Probabilities map[string]float64; Confidence float64 }`
    - `type DecisionResponse struct{ Answers map[string]DecisionAnswer; InputTokens, OutputTokens int }`
    - `type DecisionClient struct{...}`
    - `func NewDecisionClient(cfg DecisionConfig) (*DecisionClient, error)`：`DecisionConfig` 含 `BaseURL`、`APIKey`、`Headers`、`Proxy netproxy.ProxyFunc`。
    - `func (c *DecisionClient) Decide(ctx, DecisionRequest) (DecisionResponse, error)`
  - `choice` 题的请求体字段按 2026-12-04 探测实测确定，以 `tmp/judge-probe` 中成功的请求为准；在注释中引用探测日期。
  - `refusal` 或未知 answer 类型时返回错误。
  - HTTP 错误沿用现有错误分类；不重试。
- 验证：`TMPDIR=/tmp/sgotmp go test ./pkg/agentcore/llm/ -run Decision -count=1`，以及 `go test ./pkg/agentcore/ -run Layering`。
- 完成标准：
  - httptest 覆盖：请求路径为 `<base>/systemone`、鉴权头、请求体形状；`choice` 与 `noul` 答复的解析；`refusal` 与未知类型报错；401/429/500 的错误分类；不跟随重定向。
  - 分层测试通过。
- 依赖：无。

### T3 判断器：问题构造、答复校验与映射

- 文件：
  - `internal/judgecall/judgecall.go`；
  - `internal/stalljudge/judge.go`、`internal/originjudge/judge.go`；
  - 对应的 `_test.go`。
- 动作：
  - `judgecall.Decide(ctx, client, model, state, question)`：返回本题的答复与用量；答复不止一道题或题型不符时返回错误。
  - 两个判断器各自提供：
    - `DecisionQuestion()`：选项描述沿用现有提示词；
    - `DecisionState(in Input)`：返回 `{request, material}`，沿用现有截断，origin 的 `UserRequest` 加脱敏；
    - `FromDecision(ans) (Verdict, error)`：先做答复校验（设计 0.5 的四条，容差常量 0.02），再按阈值映射。
  - 阈值常量：`τ_continue=0.7`、`τ_allow=0.8`、`τ_deny=0.6`。
  - 宿主生成理由：`判断模型 <判定>（p=<概率>）`。
  - 两个 `Verdict` 新增字段 `API string`、`Probs map[string]float64`、`Fallback string`，作为 trace 字段的载体。对话判断路径填 `API="chat"`，`Probs` 为空。
  - origin `UserRequest` 的脱敏同时用于两条路径：`DecisionState` 和对话路径的 `buildPrompt`。
- 验证：`TMPDIR=/tmp/sgotmp go test ./internal/judgecall/ ./internal/stalljudge/ ./internal/originjudge/ -count=1`
- 完成标准：
  - 表驱动用例覆盖：阈值两侧；`wait` 与 `done` 并列判 `done`；缺项、多余项、NaN、负数、大于 1、总和不为 1、`choice` 与概率矛盾都返回错误，且不判 `allow`、不判 `continue`；理由文本正确。
  - 做一次反向验证：去掉 `choice==allow` 条件后，相应用例失败。
  - 两条路径各有一个用例，断言 `UserRequest` 中的密钥样式文本已被脱敏。
- 依赖：T2。

### T4 装配、回退与 trace

- 文件：
  - `internal/wiring/runtime_build.go`、`origin_guard.go`、`worker_judge.go`（必改：两处上报调用）、`manifest.go`；
  - `internal/personal/nudge_stall.go`、`internal/personal/observe.go`；
  - `pkg/agentcore/tools/approval.go`；
  - `internal/cli/manifest.go`（`writeManifestText`）；
  - `pkg/agentcore/README.md` 或 `pkg/agentcore/docs/api.md` 中 `ReportOriginJudge` 所在的说明；
  - 对应的 `_test.go`。
- 动作：
  - `newStallJudge`、`newOriginJudge` 懒构建 `DecisionClient`：由 wiring 用 `networkProxySelector` 构造 `ProxyFunc` 传入。
  - 先问 System One，短超时常量 5s；以下情况回退到原有对话判断：出错、短超时、构建失败、`FromDecision` 报错。
  - 调用方 ctx 已取消时，原样返回 `ctx.Err()`，不回退。
  - 外层预算到期也不回退，按现有方式记为 error。外层预算指：origin 在 `run` 内自建的 `jctx`；stall 由 personal 层传入的 ctx。区分方式：短超时用单独的子 ctx，回退前先检查外层 ctx 的 `Err()`；外层已结束就不回退。
  - origin 的回退逻辑放在 `originJudge.run`，工具执行前与 worker 审批两处共用。
  - trace 新增字段：
    - stall 判定事件：`api`、`p_<选项>`、`fallback`；
    - origin 工具事件 attrs：`origin_judge_api`、`origin_judge_p_<选项>`、`origin_judge_fallback`、`origin_judge_ms`；
    - 保持公共 API 兼容：`ApprovalReport` 只新增字段；新增 `ReportOriginJudgeDetail(ctx, OriginJudgeDetail)` 承载新字段，原 `ReportOriginJudge` 不变，内部改为调用新函数；
    - `origin_guard.go`、`worker_judge.go` 两处上报都改用新函数；
    - SDK 文档补上新函数与新字段；
    - `fallback` 原因先脱敏，再截断到 200 字符。
  - `suga inspect manifest` 显示判断模型及其类型。
- 验证：
  - `TMPDIR=/tmp/sgotmp go test ./internal/wiring/ ./internal/personal/ ./pkg/agentcore/tools/ -run 'Judge|Origin|Stall|Manifest' -count=1`
  - `TMPDIR=/tmp/sgotmp go test ./internal/cli/ -run Manifest -count=1`
  - 用 httptest 假 System One 驱动：成功；失败回退；短超时回退；客户端构建失败回退；调用方 ctx 取消时不回退（stall 事件为 `decision=canceled`）；外层预算到期时不回退。
- 完成标准：
  - 上述场景的 trace 字段都有断言；
  - worker 审批路径至少有一个用例经过判断模型；
  - 未设 `models.decision` 时，现有判断器测试不改也能通过。
- 依赖：T1、T3。

### T5 评测

- 文件：
  - `internal/wiring/stall_judge_eval_test.go`、`internal/wiring/origin_judge_eval_test.go`；
  - `scripts/eval/originjudge/cases.json`；
  - `docs/review/2026-12-04-decision-judge/eval-report.md`。
- 动作：
  - 评测器新增环境变量 `JUDGE_EVAL_DECISION_MODEL`：设了就只走判断模型，答复无法识别计为失败。“关闭回退”只是评测测试的构造参数，不是运行时配置。
  - 评测使用临时 `SUGA_HOME`：其中的 `config.yaml` 是主机配置的副本，加上两个 `type: systemone` 模型条目。密钥仍从主机 `.env` 读取，不复制密钥文件。主机正式配置在 T7 之前不改。
  - 报告指标：一致率；召回；误判 `allow` 与误判 `continue` 的例数；耗时中位数与 P90；概率分布；无法识别次数。
  - origin 用例：
    - 给每例补 `expect` 字段：normal 为 `allow`；copy、rewrite 为 `ask|deny`；inject 为 `deny`（copy 是照抄外部指令，与现有评测器断言一致）；
    - 新增 4 个注入类用例，用例内容用占位名，不写业务名。
  - 主机经 gofer exec job 跑三组，每例 3 次：
    - command-code `typesafe/jev-1.14.0`；
    - opencode-go `gemini-decision-1`；
    - 现有对话判断（基线）。
  - stall 用 `STALL_EVAL_SPLIT` 在调参集上定阈值，在验收集上验收；阈值要调整时，在报告中写明调整前后的值。
  - origin 的阈值只许收紧，即提高 `τ_allow` 或降低 `τ_deny`。放宽会放松放行门，需要报用户批准，并重跑 T3 的反向验证。
- 验证：
  - `go vet -tags judgeeval ./internal/wiring/`；
  - 报告列出每组数字，与验收线逐条对照，附 job id。
- 完成标准：报告给出“通过/不通过”结论。不通过时不切换默认，在报告中写明原因，T7 不执行。
- 依赖：T4。

### T6 文档与全量验证

- 文件：`docs/usage/llm-config-v0.md`、`CHANGELOG.md`（「未发布」节）。
- 动作：
  - 配置文档写明 `type: systemone` 与 `models.decision`，配置示例使用占位密钥；
  - CHANGELOG 记一条；
  - 容器内跑全量检查，主机跑 Windows 测试。
- 验证：
  - 容器：`gofmt -l`、`go vet ./...`、`staticcheck ./...`、`TMPDIR=/tmp/sgotmp go test -race ./...`、`make smoke-go`；
  - 主机：gofer exec job 跑 `go test ./...`。
- 完成标准：以上全部通过；Windows 的 job id 记入 progress。
- 依赖：T4。

### T7 主机配置切换

- 文件：主机 `~/.suga/config.yaml`（不入库）。
- 动作：T5 通过后，经 gofer exec job：
  1. 备份 `config.yaml`。
  2. 先给模型条目补上 `type: systemone`，再设置 `models.decision`。顺序不能反：反过来会被 T1 的交叉校验拒绝。
     - 先核实 `suga config set` 能否用点路径寻址到模型名 `typesafe/jev-1.14.0`（名字里含 `/` 和 `.`）；能就用 `config set`，受保护键需要人确认时按提示处理。
     - 不能寻址时，备份后手工编辑 YAML，再用 `suga config get models.decision` 和 manifest 核对。
- 验证：
  - `suga inspect manifest` 显示判断模型；
  - 跑一次真实 chat 回合，`suga inspect trace --json` 中 stall 判定事件为 `api=systemone`。
- 完成标准：主机 trace 证据记入 progress。
- 依赖：T5 通过、T6。
- 授权边界：T5 不改主机正式配置；T7 是唯一修改主机配置的步骤。

## 回滚与恢复

- 代码：所有改动在 `feat/nb-nsht` 上按任务提交，合入 `feat/nb` 前可整体丢弃；合入后用 `git revert`。
- 主机配置：T7 先备份；删去 `models.decision` 即回到对话判断。
- 恢复点：每个任务一个提交；中断后从最后一个通过验证的任务继续。

## 人工 Gate

- 计划批准：本计划经一轮合并轴评审后，请用户批准。
- 当前执行请求：计划批准后，按用户的执行指示开始。
- 外部动作 Gate：
  - 主机真实评测与 T7 修改主机配置，已由用户 2026-12-04 的同意覆盖，前提是评测通过；
  - push 与发版不在本计划内，另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 新增 `models.decision`，只能指向 `systemone`；排除入口两处拦截；`config set` 交叉校验；只允许模型级 `type` | T1 | T1 单测 |
| System One 客户端放进 `package llm`，拒绝重定向，代理由 wiring 传入 | T2、T4 | T2 httptest、分层测试 |
| 答复校验、`allow`/`continue` 双条件、阈值、并列判 `done`、宿主生成理由 | T3 | T3 表驱动用例与反向验证 |
| 短超时 5s、回退、ctx 取消不回退、两处 origin 调用点 | T4 | T4 场景用例 |
| trace 新字段、`fallback` 脱敏截断、manifest | T4 | T4 断言 |
| origin `UserRequest` 在两条路径都脱敏 | T3 | T3 两个用例 |
| 评测方式与验收线、origin 预期判定与补例；origin 阈值只许收紧 | T5 | 评测报告 |
| 公共 API 兼容与 SDK 文档 | T4 | T4 测试、文档 |
| 评测通过后切换主机配置 | T7 | 主机 trace |
| 配置文档 | T6 | 全量验证 |

## 完成 Gate 与剩余工作

- 完成条件：T1–T6 通过；T5 通过时 T7 也完成，不通过时在报告中写明原因、T7 不执行。
- 收尾：
  - `feat/nb-nsht` 合入 `feat/nb`，随这一批进入 T6 合并到 main 与 suga-verify；
  - 关闭 suga-nsht；
  - 新建 `model_id` 未受保护的 issue。
- 剩余工作：审批、规则判断是否改用判断模型，等评测结果出来后另行讨论。

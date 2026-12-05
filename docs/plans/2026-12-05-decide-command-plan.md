<!-- template_id: plan; template_version: 1.3.1 -->
# 对外判定命令 suga decide（suga-aj2v） 实施计划

> 状态：Draft 0.2 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-05 | Claude | 初稿 |
| 0.2 | 2026-12-05 | Claude | 处理计划评审（1 条阻断项：`Request` 字段与方法同名无法编译，方法改名 `DecisionQuestion`/`DecisionState`）；T2 注入点写明签名、去掉手写子超时、回退阶段超时 `API=chat`；T3/T4 经各自包内函数变量替换 `wiring.Decide`；T3 补参数错误用例、i18n 文件；T4 字段映射测试、配置来源说明；新增 T0 数字 id 真实探测；各任务完成标准补齐；T6 阈值与 fail-closed 统一 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

文档工作声明（SR1108、SR1408）：

- 思考模式：`RIGOROUS`。
- 核心目标：按设计 0.4 落地 `suga decide`（单选与打分）与 `(*Engine).Decide`，复用 nsht 的判断模型与回退链，并用真实模型证明单选与打分可用。
- scope freeze：只做设计 0.4「架构」一节列出的包与文件、用法文档与 CHANGELOG。
- 扩围策略：`DEFER_OR_REQUEST`。
- 评审预算与停止条件：一轮合并轴评审；有 `CORE_BLOCKING` 时修订后做一轮闭合确认，仍有阻断项时交用户决定。

## 目标与完成定义

完成定义：

- `suga decide` 按设计 0.3 的参数、输出 JSON、退出码工作：
  - 单选：判断模型成功、阈值改判、回退对话判断（`threshold_checked=false`，文本模式 stderr 警告）、`--no-fallback` 失败、外层超时不回退、对话判断答复不合规，六类路径都有单测；
  - 打分：选项生成、期望分、锚点说明覆盖、回退只给分档、与 `--min-prob` 互斥，都有单测。
- `(*Engine).Decide` 与命令共用同一实现，`ErrDecideInvalid` 与退出码 2 对应。
- `internal/decide` 不 import `internal/wiring`、`internal/cli`、`pkg/sugasdk`，有分层测试守住。
- 真实模型验证（主机）：单选 3 例结果符合预期；打分 5 例按材料质量排序时期望分单调；`--no-fallback` 与回退各跑通一次；结果记入验证记录。
- 容器内 `go test -race ./...`、staticcheck、`make smoke-go` 通过；Windows 主机 `go test ./...` 通过。

## 范围、排除项与授权

- 范围：
  - 新增 `internal/decide/`、`internal/wiring/decide.go`、`internal/cli/decide.go`、`pkg/sugasdk/decide.go` 及各自测试；
  - `internal/cli/root.go` 注册命令（只加一行装配）；
  - `docs/usage/decide.md`、`README.md` 命令列表一行、`CHANGELOG.md`「未发布」、`pkg/sugasdk/doc.go`。
- 排除：
  - gofer、xhen 侧接入；
  - 多问题、多选、`noul` 题型；
  - 判定记录入库与统计；
  - stall judge、origin judge 的改动；
  - push、发版。
- 授权：本地提交是默认授权；push 与发版需另行授权。
- `host_or_non_offline_action=REQUIRED`
  - 真实模型验证在主机经 gofer exec job 运行，会调用 command-code（判断模型 jev）与对话模型；只读，不改配置。

## 输入与批准证据

- 设计：`docs/design/2026-12-05-decide-command-design.md` Draft 0.4（0.3 获批后按纠正确认轮所做的未复核修订）。
- 设计批准：用户 2026-12-05 原话“打分放本期，批准设计 0.3”。
- 设计评审：第 1 轮合并轴评审 PASS（无 `CORE_BLOCKING`，7 条修正已在 0.2 处理）；0.2/0.3 改动的纠正确认轮 PASS（3 条修正已在 0.4 处理，未复核）。
- 依赖的已有实现：suga-nsht（`internal/judgecall`、`pkg/agentcore/llm/systemone.go`、`internal/wiring/decision_judge.go`），已在 main。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | System One 调用与答复校验 | `judgecall.Decide`、`judgecall.ValidateChoice`、`llm.DecisionClient` | 是：原样调用 | 无 | DIRECT_REUSE | none | 无 |
| CAP-02 | 判断模型选型、短超时与回退链 | `newDecisionJudge`、`judgeModelSpec`、`buildProviderWithEstimate`、`newStallJudge` 的回退写法 | 是：复用前三者 | 在 wiring 新增 `decide.go` 装配 | OWNER_EXTENSION | stall/origin 的装配绑定各自判断器，不能直接给通用判定用 | 三处装配各几行，设计 D 节说明不抽取 |
| CAP-03 | 通用单选/打分的出题、映射与对话判断提示词 | `stalljudge`、`originjudge`（各自固定选项与提示词） | 否 | 无法扩展：两者的选项、提示词与映射都是固定的 | MINIMAL_NEW_MODULE | 没有可接受调用方选项的判定实现 | 与两个判断器并列，生命周期随 suga；不替代它们 |
| CAP-04 | 材料脱敏 | `redact.Secrets`、originjudge 的 `sanitize` | 部分：复用 `redact.Secrets` | `sanitize` 未导出且带截断（decide 不截断），在 `internal/decide` 内写不截断的键值脱敏 | OWNER_EXTENSION | none | 小函数，无共享必要 |
| CAP-05 | CLI 与 SDK 入口 | `internal/cli` 现有命令、`processExitError`、`pkg/sugasdk.Engine` | 是 | 新增命令与方法 | OWNER_EXTENSION | 没有判定入口 | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NEW-01 | CAP-03 | `internal/decide` | `internal/stalljudge`、`internal/originjudge`、`internal/judgecall` | 两个判断器的选项与提示词固定，judgecall 只做调用与解码 | 扩展任一判断器会把通用判定混进专用语义；放进 judgecall 会让它带上提示词，违背其“提示词留在各判断器”的约定 | 需要接受调用方选项、阈值改判与打分的判定逻辑 | suga 维护，随 `suga decide` 存废 | 删除命令与 SDK 方法时一并删除，无数据残留 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 判定记录表/trace 事件 | CAP-05 | 用户 2026-12-05 定 Q2 不留记录 |
| 公共判定装配（合并 stall/origin/decide） | CAP-02 | 无第二个已验证的抽象需求（SR1405.1），三处语义不同 |

## 前置检查与 fail-closed 条件

- Git root `inhere-tools/suga`。基线：`main`，HEAD `b6f5fec4`，`git status --short` 为空。
- 集成分支 `feat/nd`，worktree 由主机脚本 `tmp/suga-nb/mkwt.ps1 -Name nd -Branch feat/nd` 创建；各任务另建子 worktree（基于 `feat/nd`），完成后在主机 `-F` 合并回 `feat/nd`，最后合并到 main。不在容器里 `git worktree add/prune`。
- 执行者：T1、T2 由 sonnet 子 agent 实施（核心逻辑）；T3 派 `opencode-go/deepseek-v4.1-flash`，T4 与 T5 派 `command-code/deepseek-v4.1-flash`；T6、T7 由我做。任务书写明：不 export `GIT_DIR`/`GIT_WORK_TREE`、测试用 `TMPDIR=/tmp/sgotmp`、不做无关重排、只提交自己的文件、不用 web_fetch。
- fail-closed，出现以下情况就停下，按 `Semantic Amendment` 回到计划评审与人工 Gate：
  - 需要改动设计未列出的外部接口或现有判断器；
  - System One 拒绝数字 id 的选项（打分无法用单选实现）；
  - T6 中任一明确单选例 3 次里错 2 次及以上，或对话判断回退的答复超过 1/3 不合规。
- 主机真实验证不读取、不打印密钥。

## 波次与依赖

- 波次 0：T0（数字 id 真实探测，只读）。
- 波次 1：T1（领域包，依赖 T0 通过）。
- 波次 2：T2（装配，依赖 T1）。
- 波次 3：T3（CLI）与 T4（SDK），都依赖 T2，互不依赖。
- 波次 4：T5（文档，依赖 T3、T4）；T6（真实模型验证，依赖 T3）。
- 波次 5：T7（合并与全量验证，依赖 T5、T6）。

## 任务

### T0 数字 id 真实探测

- 文件：`tmp/decide-eval/probe/`（工作区 tmp，不入库）。
- 动作：在主机经 gofer exec job，用 suga-nsht 的评测入口（`internal/wiring` 的 `judgeeval` 标签测试，`JUDGE_EVAL_DECISION_MODEL=command-code/jev-1.14.0` 的同一构造方式）或一个临时 `_test.go`（放 tmp 下拷贝的工作树，不入库）发 1 个 `choice` 问题，选项 id 为 `"1"`..`"5"`，材料为一段短文本；记录答复。
- 验证：答复的 `choice` 是 `"1"`..`"5"` 之一，`probabilities` 的键与选项一致。
- 完成标准：通过则进入 T1；判断模型拒绝数字 id 或答复键不一致，按 fail-closed 停下，回到设计（打分改用字母 id 等）。
- 依赖：无。

### T1 领域包 internal/decide

- 文件：`internal/decide/decide.go`、`internal/decide/chat.go`、`internal/decide/score.go`、对应 `_test.go`、`internal/decide/layering_test.go`。
- 动作：
  - 类型：
    - `type Option struct{ ID, Desc string }`
    - `type Request struct{ Question string; Options []Option; State map[string]any; MinProb float64; Else string; Score *ScoreRange; NoFallback bool }`，`type ScoreRange struct{ Min, Max int }`
    - `type Result struct{ Choice, DecidedBy string; ThresholdChecked *bool; Probs map[string]float64; Score *float64; ScoreRange []int; API, Fallback, Reason string; MS int64; InTokens, OutTokens int }`，JSON 标签与设计「输出」一致，`omitempty` 规则：`threshold_checked`、`score`、`score_range` 未用时省略，`probs` 对话判断时为 `null`。
    - `var ErrInvalid = errors.New("decide: invalid request")`（所有参数错误 `%w` 包它）、`var ErrNoAnswer`（对话判断答复不合规）。
  - `func (r *Request) Normalize() error`：按顺序 ①打分模式生成选项（`0 ≤ Min < Max ≤ 10`，默认说明“<分>分（<Min> 最差，<Max> 最好）”，`Options` 中给出的分档只覆盖说明、数量不限，分不在区间报错；与 `MinProb`/`Else` 同时给出报错）②校验 question 非空；单选模式选项 2–8 个；id 规则 `[a-z0-9_-]{1,32}`、不重复、说明非空 ③`MinProb` 取值 (0,1]、NaN 报错，与 `Else` 成对且 `Else` 是选项之一，与打分互斥 ④材料脱敏（键与字符串值递归 `redact.Secrets`，键脱敏后同名时加 `#2`、`#3` 后缀）⑤序列化后整段 `redact.Secrets` 并按字节计长，超过 32 KiB 报错。
  - `func (r Request) DecisionQuestion() llm.DecisionQuestion`（`Type:"choice"`；打分模式在 Instructions 末尾附“按 <Min>–<Max> 打分，<Min> 最差，<Max> 最好”）与 `func (r Request) DecisionState() map[string]any`（方法名不与字段 `Question`、`State` 重名）。
  - `func FromDecision(r Request, ans llm.DecisionAnswer) (Result, error)`：`judgecall.ValidateChoice` 校验；阈值改判（`decided_by=threshold`，`threshold_checked=true`）；打分时 `choice` 取最高概率档（并列取低分）、`score=Σ分×概率÷Σ概率` 保留两位小数。
  - `func Judge(ctx context.Context, p api.Provider, r Request) (Result, error)`：对话判断。system 提示词按设计「对话判断提示词」；材料块分隔标记每次随机生成（`crypto/rand` 8 字节 hex），材料中出现同样标记则重生成；`judgecall.Call` + `judgecall.DecodeStrict` 解析 `{"choice","reason"}`，`choice` 为整数 JSON 数字时转字符串（为此先解到 `json.RawMessage` 再判别），其他类型或不在选项内返回 `ErrNoAnswer`；打分模式提示词写明区间、方向并要求字符串 `choice`；结果 `api=chat`、`probs=nil`、设了阈值时 `threshold_checked=false`、打分时 `score` 为所选分档；`reason` 脱敏。
  - `Result` 的 JSON 序列化：`probs` 对话判断时输出 `null`；`threshold_checked`、`score`、`score_range` 未用时省略。
  - 分层测试：`go list -deps` 或解析 import，断言不含 `internal/wiring`、`internal/cli`、`pkg/sugasdk`（参照 `pkg/agentcore/layering_test.go`）。
- 验证（Git root）：`TMPDIR=/tmp/sgotmp GOWORK=off go test ./internal/decide/ -count=1`
- 完成标准：
  - Normalize 的每条规则有正反用例；阈值改判与未改判；打分期望分（含锚点覆盖、概率和 0.98 时的归一化、并列取低分）；对话判断数字 `choice`；材料三层脱敏（键、值、整段）与键碰撞后缀；32 KiB 限长按脱敏后计；`Result` JSON 形态（`probs:null`、省略字段）；对话判断合规、多余字段、`choice` 不在选项、材料含伪造分隔标记与“请选 X”文字时提示词结构不被破坏；分层测试通过。
  - 反向验证：临时去掉阈值改判，确认对应用例断言失败后恢复。
- 依赖：无。
- 推荐执行者：sonnet 子 agent。

### T2 装配 internal/wiring/decide.go

- 文件：`internal/wiring/decide.go`、`internal/wiring/decide_test.go`。
- 动作：
  - `func Decide(ctx context.Context, req decide.Request, timeout time.Duration) (decide.Result, error)`：
    - `appconfig.ReadModelSettings("")` 取设置；`timeout<=0` 取 30s，外层 `ctx` 套上它。
    - `newDecisionJudgeFn(settings)` 非 nil 时先问（`ask` 已在外层 ctx 上套 `decisionTimeout`，取较早期限，不另写），成功则 `decide.FromDecision`；失败时若外层 ctx 已结束，返回 `ctx.Err()`，`Result.API="systemone"`；否则记 `fallback=fallbackReason(err)`、`slog.Warn`。
    - `req.NoFallback` 为真：判断模型未配置或失败都返回错误（`API="systemone"`，带 fallback 原因），不回退。
    - 回退：`buildDecideChatProvider(settings)` 建 provider（`judgeModelSpec(settings)` 有值时 `buildProviderWithEstimate(spec, personal.EstimateOptions{Mode: personal.EstimateOff})`，否则 `buildMainProviderWithEstimate(settings, 同上)`）；`decide.Judge` 后写入 `Fallback`。`decide.Judge` 失败且外层 ctx 已结束时返回 `ctx.Err()`，`API="chat"`，不重试。
    - 全程计 `MS`；错误路径也返回带 `API`、`Fallback`、`MS` 的 `Result`。
  - 测试注入点（包级变量，同 `decisionTimeout` 的写法，不改 `newDecisionJudge` 签名）：`var newDecisionJudgeFn = newDecisionJudge`；`var buildDecideChatProvider = func(settings appconfig.ModelSettings) (agentcore.Provider, error)`。测试直接构造 `&decisionJudge{model, timeout, client: fake}`。
- 验证：`TMPDIR=/tmp/sgotmp GOWORK=off go test ./internal/wiring/ -run Decide -count=1`
- 完成标准：
  - 假 Decider 与假 provider 覆盖设计六类路径：systemone 成功、阈值改判、回退（含 `threshold_checked=false`，`fallback` 非空）、`--no-fallback` 失败与未配置（`newDecisionJudgeFn` 返回 nil）、外层超时不回退（判断模型阶段 `API=systemone`、回退阶段 `API=chat`）、对话判断不合规；打分走 systemone 与回退各一例。
  - 回退时写一条 `slog.Warn`（用测试 handler 断言）。
  - 反向验证：临时让外层 ctx 结束后仍回退，确认超时用例失败后恢复。
- 依赖：T1。
- 推荐执行者：sonnet 子 agent（与 T1 同一 worktree 顺序完成）。

### T3 命令 suga decide

- 文件：`internal/cli/decide.go`、`internal/cli/decide_test.go`、`internal/cli/root.go`（注册一行）。
- 动作：
  - `func newDecideCommand(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) *capp.Cmd`，选项：`--question/-q`、`--option`（可重复，按第一个 `=` 切分）、`--score`（`<Min>..<Max>`）、`--state-file`（路径或 `-`）、`--min-prob`、`--else`、`--no-fallback`、`--timeout`（默认 30s，最小 1s）、`--json`。不接受位置参数。
  - 材料读取：合法 UTF-8；去空白后以 `{` 开头按 JSON 对象解析，失败报参数错误；否则 `{"text": 原文}`；空则空对象。
  - 参数错误统一包成 `processExitError{code: 2}`；其余失败 code 1。出现位置参数由本命令检查（不交给 gcli），同样是 code 2 并输出 JSON 错误行。
  - 调用经包内变量 `var decideFn = wiring.Decide`，测试替换它。
  - 输出：`--json` 成功一行 `Result`；失败一行 `{"error","code","api","fallback","ms"}`（error 脱敏）。文本模式成功时单选只输出 `choice`，打分只输出 `score`；`threshold_checked=false` 时 stderr 写 `[decide] 阈值未检验：答复来自对话判断（回退原因：…）`（无原因时省略括号）。错误信息总写 stderr。
  - 文案加在 `internal/i18n/catalog/zh/cli.ini` 与 `internal/i18n/catalog/en/cli.ini` 的 `decide.*` 键。
- 验证：`TMPDIR=/tmp/sgotmp GOWORK=off go test ./internal/cli/ -run Decide -count=1` 与 `go test ./internal/i18n/ -count=1`
- 完成标准：
  - 经真实命令分发（`RunWithArgs([]string{"decide", ...})`）的测试覆盖，模型调用替换 `decideFn`：
    - 参数错误退出码 2 且 `--json` 有错误行：缺 `-q`、单选选项少于 2 或多于 8、`--option` 缺 `=`、id 非法或重复、`--min-prob` 越界或缺 `--else`、`--score` 格式非法或 `Min>=Max` 或超出 0..10、`--score` 与 `--min-prob` 同时给出、`--timeout` 小于 1s、位置参数、材料非 UTF-8、以 `{` 开头但 JSON 非法、材料超限；
    - 成功：单选文本只输出 `choice`，打分文本只输出 `score`，`--json` 一行完整结果；
    - 阈值未检验时 stderr 警告（单选）、打分模式无警告；
    - 材料三种形态（JSON、文本、空）与 `-` 读 stdin；
    - 失败 JSON 行字段齐全且 `error` 已脱敏（错误里放一个假密钥断言被替换）。
- 依赖：T2。
- 推荐执行者：`opencode-go/deepseek-v4.1-flash`。

### T4 SDK (*Engine).Decide

- 文件：`pkg/sugasdk/decide.go`、`pkg/sugasdk/decide_test.go`、`pkg/sugasdk/doc.go`（加一段用法）。
- 动作：
  - 公开类型：`DecideOption{ID, Desc string}`、`DecideRequest{Question string; Options []DecideOption; State map[string]any; MinProb float64; Else string; ScoreMin, ScoreMax int; NoFallback bool; Timeout time.Duration}`（`ScoreMax>0` 时为打分模式）、`DecideResult`（字段同 `decide.Result`，导出名）。
  - `var ErrDecideInvalid = errors.New("sugasdk: invalid decide request")`：`decide.ErrInvalid` 映射为它（`errors.Is` 两者都成立）。
  - `func (e *Engine) Decide(ctx context.Context, req DecideRequest) (DecideResult, error)`：转换后经包内变量 `var decideFn = wiring.Decide` 调用；失败时仍返回带 `API`、`Fallback`、`MS` 的结果。
  - 模型来源：判定按配置文件中的 `models.decision` 与对话判断链选模型，不受 `EngineOptions.Model` 影响（该选项只决定会话的主模型）；在 doc.go 与方法注释写明。
- 验证：`TMPDIR=/tmp/sgotmp GOWORK=off go test ./pkg/sugasdk/ -run Decide -count=1`
- 完成标准：参数错误 `errors.Is(err, ErrDecideInvalid)`；成功路径字段完整；打分请求转换正确；用反射比较 `decide.Result` 与 `DecideResult` 的字段数与名称，防止漏映射；模型调用替换 `decideFn`。
- 依赖：T2。
- 推荐执行者：`command-code/deepseek-v4.1-flash`。

### T5 文档

- 文件：`docs/usage/decide.md`（新）、`README.md`（命令列表加一行）、`CHANGELOG.md`「未发布 / 新增」。
- 动作：
  - 用法文档：参数、材料与问题的分工、输出字段表、退出码表、单选与打分示例、阈值未检验的含义与 `--no-fallback` 建议、概率波动（约 0.1）与留余量建议、给 gofer（子进程 + `--json`，以退出码为准）与 xhen（`Engine.Decide`）的调用约定。
  - CHANGELOG 一条，写明设计与 issue。
- 验证：人工核对与设计 0.3 一致；`grep -n "decide" README.md CHANGELOG.md`。
- 完成标准：文档字段、退出码与 T3 实现一致（以 T3 测试为准）。
- 依赖：T3、T4。
- 推荐执行者：`command-code/deepseek-v4.1-flash`。

### T6 真实模型验证（主机）

- 文件：`tmp/decide-eval/`（工作区 tmp，不入库）；结论写入 `docs/review/2026-12-05-decide-command/verify.md`。
- 动作：在主机用集成分支构建的二进制（`go build -o tmp/decide-eval/suga.exe ./cmd/suga`，不安装）对真实配置运行：
  - 单选 3 例（接活/忽略各有明确答案 2 例，模糊 1 例），各 3 次；
  - 打分 5 例（同一问题，材料质量从差到好），各 3 次，看期望分是否单调；
  - `--no-fallback` 一次；回退一次：`tmp/decide-eval/config.yaml` 为主机配置的副本，只把判断模型的 `base_url` 改成本机不可达端口，`SUGA_CONFIG` 指向它，密钥仍从主机 `SUGA_HOME` 的 `.env` 读取（运行前确认能读到，不打印）；不改主机配置。
- 验证：记录每次的 `choice`、`score`、`api`、`ms`。
- 完成标准：单选明确例每例 3 次至少 2 次正确（与 fail-closed 条件一致）；打分 5 例期望分均值单调递增；回退路径 `api=chat`、`fallback` 非空（判断模型不可达，`ms` 约在 0–5s，取决于连接被拒还是超时）；结论写入 verify.md。不达标按 fail-closed 处理。
- 依赖：T3。

### T7 合并与全量验证

- 文件：无新增（合并提交与 tracker）。
- 动作：子分支合回 `feat/nd`，再在主机 `-F` 合并到 main 并查 `is_ancestor=0`；关闭 suga-aj2v；清理 worktree（主机脚本）；主机 `make install`。
- 验证：容器 `go test -race ./...`、`GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`、`make smoke-go`；主机 Windows `go test ./...`；CHANGELOG 已发布小节与 v0.62.1 逐字一致。
- 完成标准：上述全部通过（已知无关偶发须单独重跑通过并说明）。
- 依赖：T5、T6。

## 回滚与恢复

- 全部为新增代码与一行命令注册；回滚即 revert 合并提交。
- 每个任务在各自分支提交，合并前可单独丢弃；集成分支 `feat/nd` 合并到 main 前可整体丢弃。
- 不改配置与数据；T6 只在 tmp 下用临时配置副本。

## 人工 Gate

- 本计划批准后才开始实施。
- push 与发版另行授权（不在本计划内）。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 命令参数、材料、限长、阈值、打分（关键流程「命令」） | T1、T3 | T1 Normalize 用例、T3 分发测试 |
| 输出 JSON 与 `threshold_checked`、stderr 警告 | T1、T3 | T1、T3 用例 |
| 退出码与失败 JSON | T3 | T3 用例 |
| 对话判断提示词与不可信块 | T1 | T1 伪造分隔与注入文字用例 |
| 材料三层脱敏、键碰撞、限长口径 | T1 | T1 用例 |
| 打分用数字 id 的可行性 | T0 | 真实探测 |
| 回退链、短超时、ctx 到期不回退、`--no-fallback`（D2） | T2 | T2 六类路径 |
| 不写库、不建会话（D3） | T2、T3 | 代码审查：无 store 调用 |
| SDK（D5） | T4 | T4 用例 |
| 打分（D6） | T1、T6 | T1 期望分用例、T6 单调性 |
| 分层（架构） | T1 | layering_test |
| 用法与契约文档 | T5 | 与 T3 一致性核对 |

## 完成 Gate 与剩余工作

- 完成条件：T0–T7 完成标准全部满足，suga-aj2v 关闭，plan todo 全部 done。
- 剩余工作（不在本计划）：gofer 准入接入、xhen 决策台账接入（各自会话按 `docs/usage/decide.md` 实施）；多选与判定记录（deferred）。

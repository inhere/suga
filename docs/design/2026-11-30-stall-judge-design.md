<!-- template_id: design; template_version: 1.2.0 -->
# 中途停下判定（stall judge）设计

> 状态：Draft 0.3 / 已批准（2026-11-30），进入实施计划
> issue：suga-anus

- 思考模式：RIGOROUS。
- 核心目标：模型做到一半、只说一句下一步就结束回合（如“写 T5 单测。”）时，不靠固定措辞也能识别出来，并沿用收工检查的处理：run 推回，chat auto 推回。
- scope freeze：在收工检查（nudge）之后加一道由小模型做的判定，并改一处 `:go` 的兜底。run 的 stream-json/stderr 收工行会出现新的 kind 值 `stall`（gofer 可见的输出变化，属本次范围）。不改 promise 词表、plan_open 与 unverified_write 的规则，不改 ACP 处理（只记录），不改审批、存储格式与公开包接口。
- 暴露度：Full（SR1409）。suga 是公开仓库且已发 tag（v0.60.0）；run 的自动推回会改变 gofer `-a suga` 任务的回合数与模型看到的内容。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）。报告与 ledger 放在 `docs/review/2026-11-30-stall-judge/`。停止条件：无开放 `CORE_BLOCKING`。第 2 轮仍有阻断时按 `planning-core-rigorous.md` 交用户三选一（再评一轮 / scope-reset / 接受风险），决定记入本修订记录并在 Gate 披露。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |
| 0.2 | 2026-11-30 | Claude | 处理第 1 轮两轴评审（`docs/review/2026-11-30-stall-judge/`）：判定改在“过滤后没有可推证据”时做（PF1）；stall 与 promise 同分支、不受 `--verify` 跳过（PF2/SF3）；判定只受 `agents.nudge_judge` 控制、不进规则文件、超时固定（PF3/SF4）；chat 判定移到回合结束前、先过 auto 门控（PF4/PF5/SF1）；请求由宿主传入（PF6）；`:go` 兜底边界（PF7）；判定事件独立记录（PF8/SF2）；理由清洗、输入脱敏、信任范围改写（PF9）；初筛补截断/空回答/无工具调用（PF10）；评测与验证约束（PF11/SF6/SF7）；独立构建 provider、共用选型与调用包（PF12/SF5）；同步面清单（SF8）；引用行号（SF10） |
| 0.3 | 2026-11-30 | Claude | 处理第 2 轮纠正项（未复核）：范围列入外部来源裁决调用路径的等价抽取并先补 characterization（SF11/PF17）；Esc/Ctrl-C 取消只在 steering 开时成立（PF14）；判定返回后复查排队与模式（PF15）；chat 的拆分与只读插话方法（PF16）；规则文件写 stall-judge 不生效的说明、`--resume` 按存储算已有回合（PF3/PF7 残余） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

收工检查（`docs/design/2026-10-22-nudge-design.md`，chat 部分见 `2026-11-30-chat-go-nudge-design.md`）有三类规则：`promise`（结尾说“接下来我…”等，正则匹配）、`unverified_write`（改了代码没跑检查）、`plan_open`（计划还有未完成步骤）。

suga-anus 的现象：会话 sg_rnk9s 在 30 万 token 上下文下，模型只回了“写 T5 单测。”就结束回合，这句话不含任何 promise 词。用户 2026-11-30 指出这类突然中断很多、措辞各异，要求改为不依赖措辞的判定。

用户可见结果：
- run：这类回合被自动推回继续（与 promise 共用每次 run 最多 2 次）。
- chat：auto 模式同样推回；默认提示模式不多调用模型，`:go` 在没有证据时也能让模型接着做。
- 判定请求独立发出，不进主请求，不影响主会话前缀缓存（memory `suga-cache-hit-focus`）。

## 名词

- **收工检查 / nudge**：回合正常结束后跑的一组规则（`personal.CheckNudge`）。
- **证据（finding）**：命中的规则名、kind 与一句说明。
- **可推证据**：经 `NudgePushes` 过滤（额度、`--verify`）后仍会被推回的证据。
- **stall 判定**：本设计新增的 kind `stall`，规则名固定 `stall-judge`，由小模型读本回合请求与回答结尾，判断模型是否没做完就停了。
- **判定模型**：`models.judge`；未配置时 `models.compact`，再退到主模型，退回时推理强度固定 `minimal`。

## 范围与非目标

范围：
- kind `stall`、判定的初筛、调用、解析、超时、记录。
- 宿主：run 与 chat auto 调用判定；chat 提示模式与 ACP 不调用。
- `:go` 在没有证据、没有未完成计划时发通用继续回合（Q2）。
- 配置 `agents.nudge_judge`、文档同步、评测用例集与验证。
- 外部来源裁决（`internal/originjudge`）调用路径的等价抽取（抽出 `judgecall`）：对外行为不变，抽取前先补 characterization 用例（流式重试时清空已收文本 `judge.go:105-108`、流式文本为空时取 `res.Content` `judge.go:124-126`），作为计划第一项验收。这是本设计唯一碰到审批相关代码的地方，不改其判定逻辑与开关。

非目标：
- 扩充 promise 词表（用户明确不再扩充）；用判定替换 promise 正则。
- ACP 调用判定（ACP 只记录不推回，另开 issue 再议）；子 agent 回合（不跑收工检查）。
- 有计划时的额外判定：`plan_open` 已是结构信号。
- 判定模型跟随 chat 中途 `:model` 切换（PF13，DEFERRED）。
- 超时可配置（固定 20 秒，有真实需要再加）。

## 已确认事实与规范

- `CheckNudge` 是纯函数（`internal/personal/nudge.go:69`）；`Runner.NudgeFindings` 在 `agents.nudge` 关、回合未正常完成或被收尾时返回 nil（`nudge.go:208`），只拿到 `RunResult`。
- 调用方：run `internal/cli/nudge.go:51`（`NudgePushes` 过滤后循环推回，`--verify` 时 `skipUnverified`）；chat `internal/chat/chat_nudge.go:25`；ACP `internal/acpserver/server.go:375`（只记录）。
- `NudgePushes`/`NudgePushBucket` 把所有非 promise kind 当 unverified 处理：上限 1、`--verify` 下跳过（`nudge_push.go:24-48`）。
- chat：`nudgeCheck` 在 `turn.end()`、`SetBusy(false)` 之后执行（`chat_turn.go:333-410`），此时回合 context 已释放；之后才发 Stop hook。auto 推回门控 `decideAutoPush`（`chat_go.go:313`）要求键盘链、非问句、无插话、无排队。
- `:go` 无证据无计划时提示 `status.go.nothing`（`chat_go.go:181`）。
- 先例 `internal/originjudge`：只依赖 `pkg/agentcore/api` 与 `redact`，严格解析单行 JSON，用量写进事件 attrs、不计入会话预算。wiring 的 `newOriginJudge` 在 `tools.origin_judge.enabled=false` 时返回 nil，provider 延迟构建（`internal/wiring/runtime_build.go:107-112`），选型 `originJudgeSpec`（`:123`）。2026-11-11 评测：回退主模型加 `minimal` 单次约 9 秒。主机当前未配 `models.judge`/`models.compact`（评审 job 核实），会回退主模型。
- 规则文件 `nudge-rules.yaml` 的 kind 由 `knownNudgeKind` 校验（`nudge_rules.go`）。
- 分层：`pkg/agentcore` 不依赖 `internal/*`（AGENTS.md）；GR108、SR2004；chat 交互改动须 ptye2e 加反向验证，调用模型的改动须真实 provider 验证（AGENTS.md「验证」）。

## 总体方案

### 判定时机（各宿主一致）

1. 先跑现有规则，宿主照旧用 `NudgePushes` 过滤。
2. **过滤后没有可推证据**时才考虑判定（证据被额度或 `--verify` 滤掉也算没有）。这样 suga-anus 原回合（同时命中 unverified_write）在额度用完或 `--verify` 下也能被判定。
3. 初筛（结构条件，全部满足才判定）：
   - 回合正常完成、以非空纯文本结束；未截断（`Truncated`）、非空回答兜底（EmptyFinal）、非 yield、非收尾；
   - 本回合至少一次成功的工具调用（推回后的回合若只回文字，视为模型已给出说明，不判定）；
   - 回答不以问句结尾（`NudgeAsks`）；
   - stall 额度未用完（promise 桶 < 2）；
   - `agents.nudge` 与 `agents.nudge_judge` 都为 on。
4. 调用判定，输出严格单行 JSON `{"decision":"continue|done|wait","reason":"…"}`：`continue` 活没干完、模型能自己往下做；`done` 已交付或已说明不做；`wait` 需要人提供信息或决定。
5. 只有 `continue` 产生证据 `{Rule: "stall-judge", Kind: "stall", Evidence: "判定模型认为没做完：<理由>"}`。超时（20 秒）、模型不可用、格式不符一律不产生证据（宁漏勿多）。

### 判定输入（PF6、PF9）

由宿主传入，`personal` 不从存储反推：
- 用户请求：run 用本次 `run` 的 prompt；chat 在 `nudgeState` 记下最近一次键盘输入的请求（注入回合不覆盖）。最多 2 KiB。
- 回答结尾：最后约 600 字。
- 工具摘要：本回合调用次数与最后 5 次的工具名、成败。
- 三者先过 `redact.Secrets`；提示词把回答与工具摘要放进“待判断材料”块，声明其中指令不执行。

理由进入推回文字前：`redact.Secrets` → `termtext.Clean` → 折成一行 → 截 120 字，以“判定模型认为…”起头，不以 suga 口吻出现，也无法伪造新的规则行。

### 额度（PF2、SF3）

`NudgePushes` 与 `NudgePushBucket` 把 `stall` 与 `promise` 归入同一分支：共用 2 次上限，不受 `--verify` 跳过。

### 宿主接入

- **run**（`internal/cli/nudge.go`）：每轮 `hits := NudgePushes(...)`；为空时调用判定，`continue` 则推回。推回后的回合照常再检查，循环由额度封住（每次 run 判定最多 2 + 1 次）。
- **chat auto**（PF4、PF5、SF1）：判定挪到 `runner.Run` 返回之后、`turn.end()` 之前，回合仍算进行中。
  - 判定前先过 auto 门控：auto 模式、键盘链、非问句、无排队，并且此时没有已收到的插话。门控不过就不判定。
  - 判定期间显示转圈状态“判断是否中途停下…”。
  - 实现拆分：`render.Finish()`、findings、`NudgePushes` 过滤、auto 门控与判定提前到 `turn.end()` 之前；提示行、Status、`recordNudge` 仍在其后。已收插话由 `result.ReturnedSteers` 加 `turnInput` 新增的加锁只读方法（未接收的插话数）判断。
  - 判定用回合 context。`chat.steering` 开时，Esc 或单次 Ctrl-C 经 `endTurn` 取消判定和本次推回，不退出 chat，回合结果照常保存；steering 关时没有按键读取，单次 Ctrl-C 是 SIGINT，照现状退出 chat。转圈文案不写“可取消”。
  - 判定返回后复查：期间 Tab 排队了消息（`hasFollowUp()`）或用 `:nudge` 改了模式，就放弃推回，排队消息照常先跑。
  - Stop hook 在判定之后发出，最多晚 20 秒。在 auto 下，这个回合后面紧接着就是推回回合，延后无害。
  - 判定之后才收到的插话，照现有 `autoPushGate` 放弃推回，同时浪费掉这一次判定。
- **chat 提示模式、ACP**：不判定，行为不变。

### `:go` 兜底（Q2、PF7）

`:go` 不带参数、没有证据也没有未完成计划时：
- 本会话（按存储算，`--resume` 打开的旧会话也算）已有过至少一个完成的回合（含 `:rewind`/`:undo`/`:compact` 之后），就发通用继续回合：“[继续] 请接着上一回合没做完的工作继续；已经做完时说明结果后结束。”
- 新会话还没有回合时，仍提示 `status.go.nothing`。
- 与现有 `:go` 一样标记键盘链、计入 promise 桶。
- trace 记规则 `go-continue`、kind `stall`。

## 架构

代码组织（参照外部来源裁决）：
- `internal/judgecall`（新，小包）：把 `originjudge` 里“流式收集文本、严格解析单行 JSON、记用量”的部分抽出来共用；两处真实用例满足 SR1405.1。`originjudge` 改为调用它，行为不变，靠现有测试守住。
- `internal/stalljudge`（新）：`Judge(ctx, provider, Input) (Verdict, error)`，负责提示词、输入裁剪与脱敏、校验 decision；依赖 `judgecall`、`pkg/agentcore/api`、`redact`。
- `internal/personal`：
  - `nudge_rules.go`：常量 `NudgeKindStall`、`NudgeRuleStallJudge`。`knownNudgeKind` 不接受 `stall`：判定不进规则文件，只由 `agents.nudge_judge` 控制；规则文件里写 `stall-judge` 不生效，文档写明改用该配置。
  - `nudge_push.go`：stall 与 promise 同分支、同桶。
  - `nudge_stall.go`（新）：`Runner.StallFinding(ctx, sessionID, result, StallInput) (*NudgeFinding, bool)` 负责初筛、调用注入的判定函数、记判定事件。`CheckNudge` 与 `NudgeFindings` 不变。
  - Runner 配置新增判定函数（nil 时不判定）。
- `internal/wiring`：把 `originJudgeSpec` 改名为共用的 `judgeModelSpec`；为 stall 判定单独延迟构建 provider，不受 `tools.origin_judge.enabled` 影响（PF12），并注入 Runner。只做装配（GR108）。
- 宿主：`internal/cli/nudge.go`、`internal/chat/chat_turn.go` + `chat_nudge.go` + `chat_go.go`。ACP 不改。
- 配置：`agents.nudge_judge`（`on`/`off`，缺省见 Q1），进设置注册表，写入前校验取值。

## 关键流程

```text
回合正常结束
  └─ findings = NudgeFindings()            （现有规则，不变）
       └─ hits = NudgePushes(findings)      （额度 / --verify 过滤；stall 同 promise）
            ├─ hits 非空 → 推回（同现状）
            └─ hits 为空 → 宿主要求判定？（run：是；chat：auto 且门控通过）
                 └─ StallFinding：初筛 → 判定（20s）
                      ├─ continue → 证据 stall-judge → NudgePushes → 推回
                      └─ done / wait / error / 取消 → 不推回
chat 提示模式：不判定；:go 无证据无计划 → 通用继续回合
```

## 记录与可观测（PF8、SF2）

- 每次判定写一条独立事件：`kind=nudge`、`name=judge`。attrs 包括：
  - `decision=continue|done|wait|error|canceled`；
  - `reason`：脱敏后截 200 字；
  - `in_tokens`、`out_tokens`、`ms`。

  用量不计入会话预算和 `turn_usage`。`suga inspect trace` 的 nudge 显示要加这类事件。
- `continue` 被推回时，另照现有方式写一条 `action=pushed` 的收工事件（rule `stall-judge`、kind `stall`）。run 的 stream-json/stderr 收工行出现 `kind: stall`。
- 有了这些记录，就能从 trace 统计 `judge=error` 的比例和判定的分布。

## 验证与评测（PF11、SF6、SF7）

- 单元测试：
  - 初筛的每个条件各有用例：截断、空回答、无工具调用、问句、额度用完、开关关闭；
  - `NudgePushes` 让 stall 进 promise 分支，并且在 `--verify` 下保留；
  - 理由清洗：换行和控制符；
  - 判定输出的严格解析；
  - run 推回循环用假判定函数测：判 continue 时推回且受额度封顶；判 error 时不推回。
- ptye2e：chat auto 下用假模型同时充当判定模型，覆盖四条：判 continue 时推回；判定期间按 Esc 取消、不推回也不退出；判定期间 Tab 排队则不推回、排队消息先跑；`:go` 兜底。每条做一次反向验证。
- originjudge characterization：抽取 `judgecall` 前补上两条分支用例，抽取后原样通过，并做反向验证。
- 评测集 `scripts/eval/stalljudge/cases.json`：
  - 规模：至少 20 例，其中停下类至少 8 例，完成类与等人类合计至少 12 例。
  - 来源：真实 trace 加构造用例。真实材料必须脱敏，路径、项目名、人名换成占位，公开仓库不得出现内部名（memory `public-repo-no-internal-names`）。sg_rnk9s 只作为构造停下类用例的样板。
  - 跑法：用主机当前配置，即回退主模型并用 `minimal`，连跑 3 次。
  - 验收：每个停下类用例 3 次里至少 2 次判 continue；完成类与等人类每次误判为 continue 不超过 1 例；单次判定耗时的中位数记入评测报告。
- 真实 provider：用 `suga run` 跑一次带工具调用的任务，确认会写入判定事件。做不到时在交付说明里写明。

## 文档同步面（SF8）

- 用户文档：
  - `README.md` 收工检查一节与配置列表（约 :76、:83、:119）；
  - `README.zh-CN.md` 收工检查一节（约 :91）；
  - `docs/usage/gofer-personal-agent.md` run 推回说明与 stream-json 字段（约 :233、:241）；
  - 内置 guide 的 chat、rules、config 三页。
- 代码内文本：
  - `nudge.go`、`nudge_push.go` 与 `cli/nudge.go` 的包注释；
  - `store/types.go` 的事件说明；
  - i18n `status.go.*` 与新增的判定状态文案。
- CHANGELOG。

## 安全、数据、运维与回滚

- 数据外发：判定会把脱敏后的用户请求、回答结尾和工具摘要发给判定模型。判定模型来自用户的 `models.judge`/`models.compact`/主模型配置，可能是与主模型不同的 provider，文档要写明。
- 注入：判定只决定推不推回；推回文字是固定模板加清洗后的理由。最坏情况是多推回一次（受 2 次上限约束），或漏推回。
- 成本：每次 run 多出的判定调用不超过 3 次；chat 只在 auto 门控通过、且没有可推证据时才判定；提示模式与 ACP 不调用。
- 延迟：run 和 chat auto 中，通过初筛的回合结束后多等一次判定（回退主模型时约 9 秒，最多 20 秒）；chat 有转圈提示，可以取消。
- 存储：只新增事件，不改表结构。
- 回滚：`agents.nudge_judge: off` 立即关闭，或退回上一版本。

## 决策

- D1 不依赖措辞：小模型判定加结构初筛。
- D2 只在会推回的地方判定（run、chat auto 且门控通过）；提示模式靠人看和 `:go` 兜底；ACP 不判定。
- D3 `stall` 与 promise 同分支、同桶（2 次），不受 `--verify` 跳过。
- D4 判定失败或取消一律不推回。
- D5 过滤后仍有可推证据时不判定；有计划时由 `plan_open` 负责（上限 1 次，用完后可再经判定续推，合计不超过 promise 桶）。
- D6 判定只受 `agents.nudge_judge` 控制，不进 `nudge-rules.yaml`；超时固定 20 秒。
- D7 共用 `judgecall` 与 `judgeModelSpec`，provider 与开关和外部来源裁决互相独立。

## 待确认事项

- Q1 `agents.nudge_judge` 缺省开还是关。建议开：只在 run 与 chat auto 判定，失败不推回；缺省关的话，gofer 派的 suga 任务默认用不上。
- Q2 `:go` 兜底：没有证据、没有计划时改发通用继续回合，代替 `chat-go-nudge` 设计 0.3 里“没有可继续的内容”的提示。建议接受：人主动敲 `:go` 就是要继续。

## 结论与人工计划 Gate

- 评审：两轴两轮，第 1 轮规范轴 PASS、功能轴 BLOCKED（PF1），第 2 轮两轴 PASS，无开放 `CORE_BLOCKING`；ledger 见 `docs/review/2026-11-30-stall-judge/review-ledger.json`。
- 未复核修订：0.3 只落实第 2 轮的纠正项（SF11、PF14–PF17 及 PF3/PF7 残余），未再评审。可按 0.2（最后评审版本）批准，或点名接受 0.3 的未复核修订后批准 0.3。
- 需要用户确认 Q1、Q2 并批准本设计，才进入实施计划。设计批准不授权实施。

批准记录：2026-11-30 用户原话“Q1 开，Q2 接受，批准设计 0.3，写实施计划”（回应包含 0.3 未复核修订与仪式成本的批准请求）。Q1：`agents.nudge_judge` 缺省 `on`；Q2：接受 `:go` 兜底。批准只授权写实施计划。

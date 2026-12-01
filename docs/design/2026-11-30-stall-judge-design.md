<!-- template_id: design; template_version: 1.2.0 -->
# 中途停下判定（stall judge）设计

> 状态：Draft 0.1 / 待人工计划批准

- 思考模式：RIGOROUS。
- 核心目标：模型做到一半、只说一句下一步就结束回合（如“写 T5 单测。”）时，不靠固定措辞也能识别出来，并沿用现有收工检查的处理：run 推回，chat 提示或推回，ACP 记录。
- scope freeze：在收工检查（nudge）里加一种由小模型判定的规则，再改一处 `:go` 的兜底行为。不改 promise 词表，不改 plan_open 与 unverified_write，不改 ACP 的处理方式（只记录），不改审批、存储格式与公开包接口。
- 暴露度：Full（SR1409）。suga 是公开仓库且已发 tag（v0.60.0）；run 的自动推回会改变 gofer `-a suga` 任务的回合数与模型看到的内容。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）。报告与 ledger 放在 `docs/review/2026-11-30-stall-judge/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-30 | Claude | 初稿 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

收工检查（`docs/design/2026-10-22-nudge-design.md`，chat 部分见 `2026-11-30-chat-go-nudge-design.md`）有三类规则：`promise`（结尾说“接下来我…”等，正则匹配）、`unverified_write`（改了代码没跑检查）、`plan_open`（计划还有未完成步骤）。

suga-anus 的现象：会话 sg_rnk9s 在 30 万 token 上下文下，模型只回了“写 T5 单测。”就结束回合。这句话不含任何 promise 词。用户 2026-11-30 指出这类突然中断很多，措辞五花八门，靠固定词无法处理，要求改为不依赖措辞的判定。

用户可见结果：
- run：这类回合会被自动推回继续（与 promise 共用每次 run 最多 2 次的上限）。
- chat：auto 模式同样自动推回；默认的提示模式不额外调用模型，`:go` 在没有任何证据时也能让模型接着做。
- 判定请求独立发出，不进主请求，不影响主会话的前缀缓存（memory `suga-cache-hit-focus`）。

## 名词

- **收工检查 / nudge**：回合正常结束后，对本回合留下的工具调用、计划、回答结尾跑的一组规则（`personal.CheckNudge`）。
- **证据（finding）**：命中的规则名、kind 与一句说明。
- **推回（push）**：把 `NudgePrompt(证据)` 作为注入回合发给模型。
- **stall 判定**：本设计新增的规则 kind `stall`，由小模型读本回合的请求与回答结尾，判断模型是不是没做完就停了。
- **判定模型**：`models.judge`；未配置时用 `models.compact`，再退到主模型，退回时推理强度固定 `minimal`（与外部来源裁决同一选法，`internal/wiring/runtime_build.go` 的 `originJudgeSpec`）。

## 范围与非目标

范围：
- 新规则 kind `stall` 与内置规则 `stall-judge`；判定的调用、解析、超时、记录。
- 宿主接入：run 与 chat auto 模式会调用判定；chat 提示模式与 ACP 不调用。
- `:go` 在没有证据、没有计划时，发一个通用的“继续”回合，不再只提示“没有可继续的内容”。
- 配置开关、README / guide / CHANGELOG 同步，评测用例集。

非目标：
- 扩充 promise 词表（用户明确不再扩充）。
- 有计划时的识别：`plan_open` 已是结构信号，:go 与 auto 已能续跑，不需要新判定。
- ACP 调用判定：ACP 对证据只记录、不推回，为记录多付一次模型调用不划算；需要时另开 issue。
- 子 agent 回合：子 agent 不跑收工检查，保持现状。
- 用判定替换 promise 正则：正则零成本、确定性强，保留在判定之前。

## 已确认事实与规范

- `CheckNudge(rules, calls, plan, finalText, completed)` 是纯函数，按规则顺序返回证据（`internal/personal/nudge.go:69`）；`Runner.NudgeFindings` 在 `agents.nudge` 关闭、回合未正常完成、或被收尾（WrapUp）时直接返回 nil（`nudge.go:208`）。
- 调用方三处：run `internal/cli/nudge.go:51`（循环推回）、chat `internal/chat/chat_nudge.go:25`（提示或 auto 推回）、ACP `internal/acpserver/server.go:375`（只记录）。
- 推回上限：promise 单独 2 次，unverified_write 与 plan_open 合计 1 次（`internal/personal/nudge_push.go`）。
- 问句结尾不算停下：`NudgeAsks` / `nudgeQuestionEnd`（`nudge.go:194`），chat auto 遇问句不推回（`chat_go.go:313`）。
- `:go` 无证据无计划时只提示 `status.go.nothing`（`chat_go.go:180`）。
- 已有小模型判定先例：`internal/originjudge`（只依赖 `pkg/agentcore/api` 与 `redact`，严格解析单行 JSON，用量写进事件 attrs 不计入会话预算）；wiring 延迟构建 judge provider（`runtime_build.go:90`）。2026-11-11 评测：回退到主模型并用 `minimal` 时单次约 9 秒。
- 规则配置：内置规则加用户 `nudge_rules`（`internal/personal/nudge_rules.go`），按名覆盖或禁用。
- 分层：`pkg/agentcore` 不得依赖 `internal/*`（AGENTS.md）；GR108 装配只装配。

## 总体方案

在已有规则之后加一道只在必要时才跑的判定：

1. 先跑现有三类规则。命中任何一条，就不再判定（已有证据，推回或提示照旧）。
2. 没有证据时，用结构条件做初筛，全部满足才判定：
   - 回合正常完成且以纯文本回答结束（`completed`）；
   - 本回合至少有一次成功的工具调用（纯问答回合不算“做事做到一半”）；
   - 回答不以问句结尾（`NudgeAsks` 为假）；
   - 宿主要求判定（run，或 chat auto 模式）。
3. 判定模型读三样东西，输出 `{"decision":"continue|done|wait","reason":"…"}`：
   - 本回合用户的请求（推回回合则取链起点的用户请求，最多 2 KiB）；
   - 回答结尾（最后约 600 字）；
   - 本回合工具调用摘要（调用次数与最后 5 次的工具名和成败）。
   含义：`continue` 表示活没干完、模型能自己往下做；`done` 表示已交付或已说明不做；`wait` 表示需要人提供信息或做决定。
4. 只有 `continue` 产生证据：kind `stall`、规则名 `stall-judge`，说明为“判定：<理由>”（截 120 字）。推回计入 promise 的上限（2 次）：两者都是“回答显示停在半路”。
5. 超时（缺省 20 秒）、模型不可用、输出不合格式时不产生证据（不推回），只记一条判定事件；回合被取消则直接放弃。

`:go` 兜底：没有证据、也没有未完成计划时，`:go` 发一个通用继续回合：“[继续] 请接着上一回合没做完的工作继续；已经做完时说明结果后结束。” 人看到回答就能判断是否停在半路，提示模式不需要多花一次判定。

## 架构

代码组织（参照外部来源裁决的分法）：
- 领域包 `internal/stalljudge`：`Judge(ctx, provider, Input) (Verdict, error)`，负责拼提示词、调用、严格解析；只依赖 `pkg/agentcore/api` 与 `redact`。流式收集与严格 JSON 解析和 `originjudge` 相同，若重复超过约 40 行，抽到两者共用的小包（实施时按 SR1405.1 判断；两处已是两个真实用例）。
- `internal/personal`：
  - `nudge_rules.go`：新 kind `NudgeKindStall` 与内置规则 `stall-judge`（可用 `nudge_rules` 按名禁用）；
  - `nudge.go`：`NudgeFindings` 增加参数或选项“允许判定”；初筛与调用在纯规则之后，纯函数 `CheckNudge` 不变；
  - `nudge_push.go`：`stall` 计入 promise 桶。
  - Runner 配置新增注入的判定函数（nil 表示不判定）。
- `internal/wiring`：构建判定 provider（复用 `originJudgeSpec` 的选法，延迟构建）并注入 Runner；超时与开关从配置读。
- 宿主：`internal/cli/nudge.go` 要求判定；`internal/chat/chat_nudge.go` 仅 auto 模式要求判定；ACP 不要求。`chat_go.go` 的 `goTurn` 加兜底分支。
- 配置：`agents.nudge_judge`（`on`/`off`，缺省 `on`）与 `agents.nudge_judge_timeout`（缺省 `20s`），进设置注册表；`agents.nudge: off` 时整体不检查（同现状）。

## 关键流程

```text
回合正常结束
  └─ NudgeFindings(judge=宿主是否要求)
       ├─ 三类规则有证据 → 返回证据（同现状）
       └─ 无证据
            ├─ judge=false 或初筛不过 → 无证据
            └─ 调用判定模型（超时 20s）
                 ├─ continue → 证据 stall-judge
                 ├─ done / wait → 无证据
                 └─ 错误/超时/格式错 → 无证据，记事件 judge=error
run：证据经 NudgePushes（stall 计入 promise 桶，上限 2）→ 推回
chat auto：decideAutoPush 照旧（问句、插话、非键盘链不推）
chat 提示模式：不判定；:go 无证据无计划 → 通用继续回合
```

判定事件：沿用 `kind=nudge` 事件；`stall` 证据随现有记录写入。判定本身（无论结果）另写 attrs：`judge=continue|done|wait|error`、`judge_reason`（脱敏、截 200 字）、`judge_tokens`、`judge_ms`；用量不计入会话预算与 `turn_usage`（同外部来源裁决）。

## 安全、数据、运维与回滚

- 数据外发：判定把用户请求与回答结尾发给判定模型。判定模型来自用户自己的 `models.*` 配置，与主模型同一信任范围；提示词里回答与工具摘要标为“待判断材料”，其中的指令不执行。
- 注入：判定只能决定“推回与否”，推回文字是固定模板加 120 字以内的理由；最坏情况是多推回一次（受上限 2 次约束）或漏推回。
- 成本：只在无证据且初筛通过时调用；chat 提示模式与 ACP 不调用。每次 run 多出的模型调用 ≤ 推回次数 + 1。
- 延迟：run 每个通过初筛的回合结束后多等一次判定（回退到主模型时约 9 秒）；chat auto 同样。超时 20 秒封顶。
- 存储：只新增事件 attrs，不改表结构。
- 回滚：`agents.nudge_judge: off` 立即关闭；或退回上一版本。

## 决策

- D1 不依赖措辞：判定用小模型，初筛只用结构条件（完成、有工具调用、非问句、无其他证据）。
- D2 判定只在会推回的地方跑（run、chat auto）；提示模式靠人看 + `:go` 兜底；ACP 不跑。
- D3 `stall` 与 promise 共用 2 次上限。
- D4 判定失败一律不推回（宁漏勿多）。
- D5 有计划时不判定额外内容：`plan_open` 已覆盖。
- D6 评测：从真实 trace 收集用例（sg_rnk9s 等停下的回合，以及正常交付、问人、说明不做的回合），存 `scripts/eval/stalljudge/cases.json`；验收为停下用例全部判 `continue`，交付与等人用例误判为 `continue` 不超过 1 例。

## 待确认事项

- Q1 `agents.nudge_judge` 缺省开还是关。建议开：只在 run 与 chat auto 跑，且失败不推回；关的话 gofer 任务默认得不到这个改进。
- Q2 `:go` 兜底是否接受（改变 0.3 设计里“没有可继续的内容”的提示）。建议接受：人主动敲 `:go` 就是要继续。

## 结论与人工计划 Gate

本设计在评审通过、并由用户确认 Q1/Q2 与设计后，才进入实施计划。设计批准不授权实施。

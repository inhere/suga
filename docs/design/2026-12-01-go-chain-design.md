<!-- template_id: design; template_version: 1.2.0 -->
# chat `:go` 持续推回与判定小修 设计

> 状态：Draft 0.1 / 待评审；issue `suga-7gij`（主）、`suga-rir2`、`suga-7fux`、`suga-dlzl`

- 思考模式：RIGOROUS。
- 核心目标：在 chat 里输入一次 `:go`，模型会被一直推着做下去，直到计划做完、模型提问、连续没有进展、用户介入或推满 10 次为止。同批修三个判定小问题：外部来源裁决的输出上限、判定模型单独的思考档位、`run --injected` 的请求被当作可信用户请求。
- scope freeze：`:go` 开启的推回链（D1–D4）；`originjudge` 输出上限（D5）；配置 `models.judge_thinking`（D6）；run 注入回合交给判定的请求（D7）。不改 `:nudge auto` 的语义与上限，不改规则判定，不改 ACP 与 run 的推回次数。
- 受影响项目：仅 suga。gofer 派的 job 走 run，只受 D5–D7 影响（行为更正）；xhen 不受影响。
- 暴露度：Full（suga 是公开仓库、已发 tag；推回链改变模型可见内容，D7 改变判定输入的可信边界）。不改审批、权限、存储格式和公开包接口。
- review budget：两轴评审（standards / spec），第 1 轮全 PASS 即止，封顶两轮（memory `governance-weight-proportional`）。报告放 `docs/review/2026-12-01-go-chain/`。停止条件：无开放 `CORE_BLOCKING`。

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-01 | Claude | 初稿 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 背景与目标

suga-7gij：会话 sg_rnk9s6nru2gf 里，`:go` 推回后模型干了 3.5 分钟，又以“现在写 T6 的 handler 与路由。”停下，用户还得再敲一次。用户 2026-12-01：“`:go` 只推回一次……跟我每次输‘继续’有什么区别，这个指令没有意义”；随后确认语义：“`:go` 语义同意，上限 10 次”。确认的语义是：推回后的回合正常结束且仍有证据时自动再推；停止条件为计划全部完成、问句结尾、连续 2 次推回计划无进展、插话/排队/Esc、达到 10 次。

同批小修：

- suga-rir2：stall 判定评测发现带思考的判定模型把 300 token 的输出上限全用在思考上、回复为空（69 次中 35 次）。stall 判定已改为 2048（7fdd574a），外部来源裁决（`originjudge`）共用 `models.judge`，仍是 300。
- suga-7fux：`models.judge` 只写模型名，思考档位只能在 `providers.<id>.models.<name>.thinking` 改，会连带影响该模型的其他用途（主模型、子 agent）。用户希望判定模型思考开最低。
- suga-dlzl：`suga run --injected` 的提示文字不是人写的，却作为“用户请求（可信）”交给 stall 判定。

用户可见结果：

1. `:go`（带不带文字都一样）开一条推回链，模型做完或卡住前不用再敲。
2. 链停下时显示一行原因，trace 可查。
3. 配了带思考的 `models.judge` 时，外部来源裁决不会因为思考占满上限而失效；可以只给判定模型降低思考档位。

## 名词

- 推回链（go 链）：从一次 `:go` 开始的一串推回回合；链在下文 D3 的任一停止条件成立时结束。
- 进展：一次推回回合结束时，计划未完成步数比推回前少；没有计划时，本回合至少有一次成功的工具调用。
- 判定：stall 判定（suga-anus，`internal/stalljudge`）。

## 范围与非目标

非目标：

- `:nudge auto` 的上限与语义（promise 2 次、unverified_write 与 plan_open 合计 1 次）。go 链与 auto 是两件事：auto 是“自动帮我推一两次”，go 链是用户明确要求“一直推”。
- run 的推回（gofer job 不受 D1–D4 影响）。
- 进展判定的语义理解（不让模型判断“有没有进展”，只看计划步数和工具调用）。
- 跨进程保留 go 链（chat 退出即结束）。
- suga-s618（单行收尾、out tokens 远大于正文）：缺调试日志，另行处理。

## 已确认事实与规范

事实（2026-12-01 摸底，main `873d242b`）：

- F1 `:go` 在 `internal/chat/chat_go.go` 的 `goTurn`：不带文字时按“证据 → 计划步骤 → 通用继续”选一段推回文字，记 `pushed` 事件，标 `chainKeyboard=true`、`nextPush=true`；带文字时原文作 `Prompt`，附注进 `SystemContext`。两种都只开一个回合。
- F2 回合结束的判定在 `chat_nudge.go` 的 `nudgeDecide`：取规则证据，auto 模式下经 `decideAutoPush` 选要推的证据；规则没东西可推时，auto 下再问 stall 判定。推回由 `autoPushTurn` 返回 `steerTurn{push: true}`，经 `runTurn` 的续跑出口执行，出口条件 `autoPushGate`（无插话、正常完成、未取消、未退出）。
- F3 `beginNudgeTurn`：推回回合延续所属链；injected 回合把链标为非键盘；键盘回合开新链并清空计数。
- F4 计划未完成步骤由 `(*Runner).OpenPlanSteps` 给出；问句判断 `personal.NudgeAsks`。
- F5 stall 判定入口 `(*Runner).StallFinding(ctx, sessionID, result, StallInput{UserRequest, Pushed})`：结构筛查要求 promise 分桶已推次数 < 2；判定提示词把 `UserRequest` 放在“用户请求（可信）”段（`internal/stalljudge/judge.go` 的 `buildPrompt`），空时写“未知”。
- F6 run 调判定时把本次 run 的 `--prompt` 原文作为 `UserRequest`（`internal/cli/nudge.go:61`），不看 `--injected`。
- F7 `originjudge` 的输出上限 `maxOutputTokens = 300`（`internal/originjudge/judge.go:41`），经 `judgecall.Call` 发出。
- F8 判定模型选择 `judgeModelSpec`（`internal/wiring/runtime_build.go:157`）：有 `models.judge` 用它（思考档位跟模型自身设置）；否则用 compact 或主模型并固定 `minimal`。
- F9 OpenAI 兼容协议的 `max_tokens` 同时限制思考与正文，没有单独的思考上限，只能用 `reasoning_effort` 调档位（`internal/config/thinking.go` 的 `reasoningEffort`）；Anthropic 的 budget 方式有 `budget_tokens`，但仍须小于 `max_tokens`。command-code 接受的档位是 `off|low|medium|high|xhigh|max`，没有 `minimal`。
- F10 `recentRequestItems`（`internal/personal/segment_handoff.go:177`）能区分键盘输入与注入的用户请求。

规范：沿用 `docs/design/2026-11-30-chat-go-nudge-design.md` 的 L1–L5（分层、单文件 ≤1000 行、goutil assert、ptye2e 验证与反向验证、三项目分工）。`chat_go.go` 现为 375 行，链逻辑放新文件 `chat_go_chain.go`。

## 总体方案

1. chat 加一个 go 链状态：`:go` 开链，每个推回回合结束时按 D2 决定是否再推、按 D3 决定是否停，停下时显示并记录原因（D4）。推回仍走现有续跑出口，不另写循环。
2. `originjudge` 上限改 2048（D5）。
3. 新配置 `models.judge_thinking`，作用于两个判定（D6）。
4. run 的注入回合交给判定的请求改为会话里最近一条键盘请求（D7）。

## 架构

| 位置 | 内容 |
|---|---|
| `internal/chat/chat_go_chain.go`（新） | go 链状态、`decideGoPush`、停止原因、停止行 |
| `internal/chat/chat_go.go` | `goTurn` 开链 |
| `internal/chat/chat_nudge.go` | `nudgeDecide` 在链上时改走 `decideGoPush` |
| `internal/chat/chat_turn.go` | 插话、排队、取消、失败时结束链 |
| `internal/personal/nudge.go`、`nudge_stall.go` | 导出 `NudgeActionGoStopped`；`StallInput` 加不受分桶限制的开关 |
| `internal/originjudge/judge.go` | 上限 2048 |
| `internal/config/providers.go`、`settings_registry*.go` | `models.judge_thinking` |
| `internal/wiring/runtime_build.go` | `judgeModelSpec` 应用 `models.judge_thinking` |
| `internal/personal/segment_handoff.go` 或新导出 | 最近一条键盘请求 |
| `internal/cli/nudge.go`、`run.go` | 注入 run 的判定请求 |
| i18n catalog、README、CHANGELOG | 停止行文案、配置说明 |

## 关键流程

```text
:go [文字] ──开链（pushes=0, stalls=0, open0=未完成步数）──► 回合
   ▲                                                         │ 正常结束
   │                                                         ▼
   │                         D3 停止条件？ ── 是 ──► 显示停止行，记 go_stopped，结束链
   │                              │ 否
   │                              ▼
   └──── 推回回合（pushes+1）◄── D2 选推回内容（规则证据 / 计划步骤 / 判定“没做完”）
                                  │ 都没有
                                  ▼
                            停（原因“已做完”）
```

## 决策

### D1 开链

- 从提示符输入的 `:go`（不论是否带文字）只要开了回合，就开一条 go 链：`pushes=0`，`stalls=0`（连续无进展次数），记下开链时的计划未完成步数。
- 带文字的 `:go` 第一回合仍是用户请求（injected=false，F1 不变），之后的推回回合是 injected。
- 不带文字的 `:go` 第一回合本身就是一次推回，计入 `pushes`。
- 链上的回合不受 `:nudge` 模式的分桶上限约束，只受 D3 的 10 次上限约束。`:nudge off` 时链仍可推，但只用计划步骤（D2 第 2 项），不跑规则与判定。
- 回合进行中输入 `:go` 仍退回输入行（原设计 D1，不变）。

### D2 选推回内容

链上的回合正常结束后，按顺序取第一项非空的：

1. 规则证据（`NudgeFindings`，不经分桶过滤）→ `NudgePrompt(证据)`。
2. 计划未完成步骤 → `goPlanPrompt(步骤)`（现有文字）。
3. stall 判定 → 判定为“没做完”时用 `NudgePrompt([判定证据])`。判定不受 promise 分桶限制（`StallInput` 新增 `IgnoreQuota`），其余结构筛查照旧（含“至少一次成功的工具调用”），`agents.nudge_judge off` 时跳过。判定请求取 `nudge.request`（最近一条键盘请求）。

三项都没有：链以“已做完”停止。

每次推回照旧记 `pushed` 事件并显示一行 `⚠ <证据> · :go 继续中（第 N/10 次）`。

### D3 停止条件

回合结束时按顺序检查，任一成立即停，不推：

| 条件 | 原因码 |
|---|---|
| 回合被取消（Esc、Ctrl-C）、失败、被截断、WrapUp、yielded | `cancelled` / `failed` |
| 用户插话或 Tab 排队了消息（交给用户的消息先跑，链不再续） | `user` |
| 最终答复以问句结尾（`NudgeAsks`） | `asks` |
| 有计划且未完成步数为 0 | `plan_done` |
| 已推满 10 次 | `limit` |
| 连续 2 次推回回合无进展（名词“进展”） | `no_progress` |
| D2 三项都没有 | `done` |

- “连续”：一次有进展的推回回合把 `stalls` 归零。
- 计划步数在推回中被模型改写（新计划步数更多）时按“无进展”计，属于可接受的近似。

### D4 停止的显示与记录

- 显示一行 `⏹ :go 已停止：<原因>`（i18n 中英各一条，每个原因码一条文字），`done` 与 `plan_done` 用普通提示色，其余用警告色。
- trace 记一条 `nudge` 事件，`action=go_stopped`，attrs：`reason`（原因码）、`pushes`。只在链真的开过时记。
- `user` 停止时插话或排队的消息照常运行；它们开的回合是键盘回合，链已结束，不再续推。
- 链与 auto 的关系：链停止后，同一回合链里 auto 不再推（避免停止后 auto 又推一次）；用户下一次键盘输入开新链时 auto 恢复。

### D5 外部来源裁决的输出上限

`originjudge` 的 `maxOutputTokens` 从 300 改为 2048，注释与 stall 判定一致。不能在 OpenAI 兼容协议上把思考和正文分开限额（F9），因此用“提高上限 + 可降低思考档位（D6）”两条处理；空回复仍按失败处理（安全默认不变）。

### D6 `models.judge_thinking`

- 新配置键 `models.judge_thinking`，取值同 `ThinkingLevels`（`off|minimal|low|medium|high|xhigh|max|auto`），非法值让 `suga config set` 与启动报错。
- 设置后覆盖判定所用模型的思考档位：`models.judge` 有值时作用于它；没有 `models.judge` 时覆盖回退路径固定的 `minimal`。两个判定（外部来源裁决、stall 判定）都用。不影响该模型在主模型、子 agent 等其他用途的档位。
- 未设置时行为不变（F8）。
- 不设为受保护键：它只改判定模型的思考档位，不改变选用哪个模型。
- README 与配置说明写明：各 provider 接受的档位不同，command-code 没有 `minimal`，应写 `off` 或 `low`；不支持的档位由 provider 返回错误，判定按失败处理（不推回）。

### D7 注入 run 的判定请求

- `run --injected` 时，交给 stall 判定的 `UserRequest` 改为本会话最近一条键盘输入的用户请求（新导出 `(*Runner).LastTypedRequest(ctx, sessionID) string`，复用 `recentRequestItems` 的筛选，只取非注入的）；会话里没有时为空，判定提示词照旧写“未知”。
- 非注入 run 不变，仍用 `--prompt` 原文。
- 理由：判定提示词把这一段标为“可信”，注入文字（投递、hook 回复）不能进入可信段。

## 安全、数据、运维与回滚

1. go 链只能由键盘 `:go` 开启（投递、hook 回复、任务通知都不是命令，原设计安全第 1 条不变）。链上推回不超过 10 次，用户插话、排队、Esc、Ctrl-C 立即结束；推回回合继承 `Hops`。
2. 链上推回不受分桶约束，但每次推回仍需要证据（规则、计划步骤或判定），并有“连续 2 次无进展”停止，避免空转。成本上限：10 个推回回合加每回合至多一次判定（20 秒超时）。
3. D7 收紧判定的可信输入；D5 只提高输出上限，空回复仍不推回、不放行。
4. 新增 trace 动作 `go_stopped`；不改存储格式（事件 attrs 是自由字段）。
5. 回滚：revert 本批提交。`models.judge_thinking` 删除后成为未知键，CHANGELOG 写明。

## 验证

- 单测：
  - `internal/chat`：`decideGoPush` 的推回顺序（规则 → 计划 → 判定）与不受分桶限制；每个停止原因码各一例；`stalls` 的累计与归零；无计划时以工具调用计进展；链停止后 auto 不再推；`:nudge off` 下只用计划步骤；带文字 `:go` 开链；停止事件 attrs。
  - `internal/personal`：`IgnoreQuota` 绕过分桶但不绕过其余筛查；`LastTypedRequest` 跳过注入请求、无键盘请求时为空。
  - `internal/originjudge`：上限断言 2048。
  - `internal/config` 与 `internal/wiring`：`models.judge_thinking` 的读取、非法值、对 `models.judge` 与回退路径的覆盖、不影响主模型档位。
  - `internal/cli`：`--injected` 时判定收到最近键盘请求，非注入时收到原文。
- 端到端（`test/ptye2e`，扩展现有假模型）：
  - ⑬ 有 3 步计划，假模型每回合完成一步：`:go` 后自动推两次，第 3 回合后显示 `plan_done` 停止行，trace 有 `go_stopped`。
  - ⑭ 假模型每回合都不改计划：推两次后以 `no_progress` 停止。
  - ⑮ 推回回合中 Tab 排队一条消息：链以 `user` 停止，排队消息运行后不再推。
  - ⑯ 假模型一直有证据、计划一直有进展：第 10 次推回后以 `limit` 停止（计划设 12 步）。
- 反向验证（确认对应断言失败，输出无 `[build failed]`）：去掉 10 次上限（⑯失败）；去掉无进展停止（⑭失败）；排队不结束链（⑮失败）；`--injected` 仍传原文（cli 单测失败）；`judgeModelSpec` 忽略 `models.judge_thinking`（wiring 单测失败）。
- 真实 provider：用 chat 跑一次带计划的 `:go`（伪终端 job），确认推回多次并以停止行结束；`models.judge_thinking: off` 下用 command-code 判定模型跑一轮 stall 评测 holdout，记录耗时与空回复数。做不到时在交付说明中写明。

## 待确认事项

（无。语义由用户 2026-12-01 确认：“`:go` 语义同意，上限 10 次”；小 issue 由用户 2026-12-01“带上几个小 issue 一起处理”纳入。）

## 结论与人工计划 Gate

- 结论：go 链是用户明确开启的有界循环，每次推回都要有证据，停止条件覆盖完成、提问、无进展、用户介入与上限；三个小修只收紧或修正判定，不扩大推回面。
- 人工 Gate：评审通过后请用户批准本设计，再写实施计划；推送、发版另行授权。

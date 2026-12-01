<!-- template_id: review; template_version: 1.2.0 -->
# 中途停下判定（stall judge）设计 评审（Spec/Executability 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `ccc8d565`；subject `docs/design/2026-11-30-stall-judge-design.md`；issue `suga-anus`（来源 `suga-cx70`）
- 修订版本: Draft 0.1
- 评审者: 独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY）。没有参与设计编写；没有读同目录的 standards-review.md
- 日期: 2026-11-30
- 排除项: Standards/Governance 轴（分层、代码组织、暴露度定档、评审预算、配置命名风格）；Q1/Q2 的取舍本身（属用户决定）；实施代码

## 输入与方法

- 已读：被评设计全文（141 行）；`gofer issue show suga-anus` 与 `suga-cx70`（sg_rnk9s 回合 t_9q69opubaf1u 的证据：plan_open 6 项 + unverified_write 命中，chat 只 hinted；同回合另有一次 0 字 final）；先例 `docs/review/2026-11-30-chat-go-nudge/spec-review.md`（格式）。
- 对照代码：`internal/personal/nudge.go`（全文）、`nudge_push.go`（全文）、`nudge_rules.go:95-175,255-345`、`runner.go:363-405`、`trace.go:203,562-574`；`internal/cli/nudge.go`（全文）、`run.go:478-515`；`internal/chat/chat_nudge.go`、`chat_go.go`（全文）、`chat_turn.go:240-470`、`followup.go:132-141`、`chat_input.go:419-440`；`internal/acpserver/server.go:360-400`；`internal/originjudge/judge.go:1-120` 与 `buildPrompt` 的脱敏位置；`internal/wiring/runtime_build.go:88-139`、`runtime.go:620-640`、`origin_guard.go:60-100`；`internal/config/agents.go`、`settings_registry.go:201`；`docs/usage/gofer-personal-agent.md:3-35`（`-a suga` 走 `run --output-format stream-json`，`suga-acp` 走 ACP）。
- 主机事实：经 `gofer job`（只读，job-20261201-084605-b22682f9）在主机 `~/.suga/config.yaml` 中只按行首键名 grep `models|judge|compact|thinking|model:`；未见顶层 `models.judge` / `models.compact`，主模型为 `openai-codex/gpt-6.2-sol`。即当前环境判定会回退到主模型 + `minimal`，与设计“约 9 秒”的前提一致。未读取其他配置内容。
- 方法：把“总体方案”1–5 步与“关键流程”逐条落到 run 循环、chat `runOneTurn` 结尾、ACP 记录三条路径上推演；对 `NudgePushes` / `NudgePushBucket` 的分支、`decideAutoPush` 的条件、trace 写入方逐项核对。未运行测试。

## 验收标准

### 设计目标核对

| 目标 | 结论 | 依据 |
|---|---|---|
| run：无措辞停下会被自动推回（共用 2 次上限） | 不完全成立，见 PF1 | “命中任何一条就不再判定”（第 69 行）与 `NudgePushes` 的过滤（`nudge_push.go:24-37`）叠加，`--verify` 或桶已用尽时判定永不运行 |
| chat auto 同样自动推回 | 可落地，有交互缺口 | 判定插在 `turn.end()`/`SetBusy(false)` 之后、Stop hook 之前（`chat_turn.go:333-336,410,417-430`），见 PF4/PF5 |
| 提示模式不额外调用，`:go` 无证据也能继续 | 可落地，边界未写 | `goTurn` 默认分支（`chat_go.go:180-182`）替换后的链标记、trace、空会话行为未定，见 PF7 |
| 判定独立请求、不影响主前缀缓存 | 成立 | 与 `originjudge.Judge` 同样单独 `GenerateRequest`（`judge.go:91-96`），不进会话消息 |
| ACP 不判定 | 成立 | `server.go:375` 只需显式传“不判定”；`NudgeFindings` 只有三个调用方（grep 已核对），签名变更范围可控 |
| 复用 `originJudgeSpec` 选法、延迟构建 | 可行，有一处陷阱 | `newOriginJudge` 在 `tools.origin_judge.enabled=false` 时返回 nil（`runtime_build.go:98-100`），见 PF12 |

### SR1301 安全核对

- 鉴权：不适用（无新入口；`:go` 仍只在键盘路径）。
- 注入防护：部分。判定只能决定推回与否，且推回受桶上限约束，结论成立；但判定理由进入 `[收工检查]` 注入回合正文，规范化与定位未写，见 PF9。
- 秘密不进日志/输出：部分。只写了 `judge_reason` 脱敏；发给判定模型的请求与回答结尾是否 `redact.Secrets` 未写（`originjudge` 对非可信块都做了，`judge.go` `buildPrompt`），见 PF9。
- 入参校验：判定输出严格解析（沿用 originjudge），成立；用户规则文件里的 `kind: stall` 如何校验未写，见 PF3。
- 资源归属：判定读本会话本回合的工具事件（`turnToolCalls`），会话内，成立。

## 发现

### PF1 [HIGH] “已有任何证据就不判定”与推回过滤脱节：`run --verify` 下、或某个桶已用尽后，停下的回合永远不判定也不推回（CORE_BLOCKING · MISSING_FUNCTION）

- 位置: 设计“总体方案”第 1 步（第 69 行）、关键流程第 103 行、D5（第 132 行）；代码 `internal/personal/nudge_push.go:24-37`、`internal/cli/nudge.go:51`、`internal/cli/run.go:489`、`internal/chat/chat_go.go:313-318`。
- 失败场景:
  1. `suga run --verify 'go test ./...' --prompt ...`：模型改了代码、没跑检查，只答“写 T5 单测。”就停。`unverified_write` 命中 → `NudgeFindings` 返回非空 → 按第 1 步不判定；`NudgePushes(..., skipUnverified=true)` 把它丢掉 → 不推回。随后 `--verify` 跑现有测试通过，run 结束，T5 单测从未写。这正是 suga-anus 的典型形态（cx70：同回合 unverified_write 也命中）。
  2. 无 `--verify` 的 run：第一次改代码后停下，`unverified_write` 推回 1 次（桶用尽）；之后再改代码再停下，`unverified_write` 仍命中 → 不判定 → `NudgePushes` 因上限丢掉 → 不推回。promise 桶的 2 次额度从未被 stall 用到。
  3. 有计划时（D5）：`plan_open` 与 `unverified_write` 共用 1 次；第一次推回后计划仍未完成，之后每个回合都有 `plan_open` 证据 → 永不判定 → 只推 1 次。用户原话“这类突然中断很多”，chat auto 链里同样每链只续 1 次。
- necessity proof:
  - core_acceptance：设计“用户可见结果”第 27 行“run：这类回合会被自动推回继续（与 promise 共用每次 run 最多 2 次的上限）”。
  - necessary_causal_chain：照文档实施 → 存在不可推的证据（被 `--verify` 跳过，或桶满） → 第 1 步不判定 → 无可推证据 → 回合不推回（核心验收失败）。
  - minimal_owner：第 1 步的跳过条件。
  - deletion_alternative：FAIL。删掉“有证据就跳过”会在已有可推证据时多花一次判定；保留则上述场景漏判。
  - scope_effect：无新接口；宿主已持有 `pushed` 与 `skipUnverified`。
- 建议: 把跳过条件改为“没有**可推**证据”：宿主先 `NudgePushes(findings, pushed, skip)`，为空且初筛通过时再请求判定（例如把判定拆成 `Runner.NudgeJudge(ctx, sessionID, result, in)`，由 run 循环与 chat auto 在 `NudgePushes`/`decideAutoPush` 得空后调用；或让 `NudgeFindings` 的选项带上 `pushed`/`skipUnverified`）。D5 改写为“有计划时 plan_open 先推；plan_open 用完后仍按 stall 判定”，或明确接受“有计划/有未检查写入时最多续 1 次”并在人工 Gate 告知用户。验证加两条 cli 单测：`--verify` + 未检查写入 + 停下 → 推回；桶满后的停下 → 判定并推回。

### PF2 [MEDIUM] “stall 计入 promise 桶”只写了桶名，`NudgePushes` 的分支照现状会把 stall 当 unverified 处理（CORE_CORRECTIVE）

- 位置: 架构第 92 行；`internal/personal/nudge_push.go:27-33,42-47`。
- 失败场景: `NudgePushes` 以 `finding.Kind != NudgeKindPromise` 分支：任何非 promise kind 都受 `skipUnverified` 与 `MaxNudgeUnverifiedPushes=1` 约束，并按 `NudgePushBucket(kind)` 取计数。若实施只改 `NudgePushBucket`，stall 计入 promise 桶，但过滤仍走 unverified 分支：`--verify` 下被丢、上限读的是 promise 桶却与 1 比较 → 只推 1 次。D3“共用 2 次”落空，且 golden/边界测试（`nudge_push_test.go`）只测现有 kind 测不出。
- 建议: 架构写明两个函数都按“promise 类 kind 集合（promise、stall）”判断，`skipUnverified` 不作用于 stall；`nudge_push_test.go` 加 stall 在 `skipUnverified=true` 与混合 promise+stall 时的计数用例。同时更新 `cli/nudge.go:78-84,95-99` 的常量注释。

### PF3 [MEDIUM] 新 kind 进规则文件后的语义未写：用户规则能否写 `kind: stall`、多条 stall 规则是否各判定一次、`agents.nudge_judge` 与禁用规则谁优先（CORE_CORRECTIVE）

- 位置: 架构第 90 行、第 96 行；`internal/personal/nudge_rules.go:104-106,310-332`（`knownNudgeKind` 只认三种并在报错里列出）、`CheckNudge` 的 `switch`（`nudge.go:74-85`）。
- 失败场景: 实施把 `NudgeKindStall` 加进 `knownNudgeKind`（否则 `stall-judge` 的同名覆盖会因 kind 校验失败）后，用户可新增 `name: my-stall, kind: stall` → 判定是按“存在启用的 stall 规则”跑一次，还是每条跑一次（成本翻倍、证据重复）不确定；`patterns`/`write_tools` 等字段对 stall 无意义却会被接受。`suga inspect rules nudge --builtin` 会列出 `stall-judge`，用户以为可调参数。
- 建议: 写明：判定至多一次，由“存在启用的 stall 规则且 `agents.nudge_judge: on`”共同决定；用户文件只能按名禁用/覆盖 `stall-judge`，新增 `kind: stall` 规则报错（或明确允许并说明只取第一条）；`CheckNudge` 对 stall 返回空（纯函数不变）；`knownNudgeKind` 报错文案同步。

### PF4 [MEDIUM] chat auto 在 `decideAutoPush` 的门槛之前就判定：外部链、插话、Tab 排队、桶已满的回合也付一次判定（CORE_CORRECTIVE）

- 位置: 第 74 行“宿主要求判定（run，或 chat auto 模式）”、关键流程第 111 行、安全“成本”第 121 行；`internal/chat/chat_nudge.go:25-33`、`chat_go.go:313-318`。
- 失败场景: `nudgeCheck` 先 `NudgeFindings` 再 `decideAutoPush`。按设计“auto 模式即要求判定”，`suga send` 投递、Stop hook block 回复、session message 开的回合（`chainKeyboard=false`）、带插话（`hasBacks`）或 Tab 排队（`hasFollowUp`）的回合都会多等一次判定（回退主模型约 9 秒、上限 20 秒），而结果一定不推回。两个 auto 会话互发消息时每回合都判定。成本一节“每次 run ≤ 推回次数 + 1”对 chat 不成立，chat 没有给出上界。
- 建议: chat 只在 `mode==auto && chainKeyboard && !hasBacks && !hasFollowUp && promise 桶未满` 时请求判定（与 PF1 的“先过滤后判定”同一处改）；成本一节补 chat 的上界（每条键盘链 ≤ promise 上限 + 1）。

### PF5 [MEDIUM] chat 的判定同步插在回合结束与 Stop hook 之间：最长 20 秒无提示、Esc 无效、单次 Ctrl-C 的结果未定义，Stop 被推迟（CORE_CORRECTIVE，user_visible_effect: true）

- 位置: 总体方案第 5 步“回合被取消则直接放弃”、安全“延迟”第 122 行；`internal/chat/chat_turn.go:333-336`（`turn.end()`、`cancelTurn()`、`SetBusy(false)` 先于检查）、`:410`（`nudgeCheck`）、`:411`（`render.Status` 在其后）、`:417-430`（Stop 在其后）；`chat_input.go:419-440`；`cmd/suga/main.go:67`（SIGINT 取消整个 chat ctx）。
- 失败场景: 判定运行时回合输入行已结束、`turnCtx` 已取消，可用的只有 `s.ctx`。用户看到答案后屏幕不出状态行、不出提示符，最长 20 秒；按 Esc 没有读者；steering 开时 tty 处于 raw，Ctrl-C 成为无人读的字节，关时成为 SIGINT 取消 `s.ctx`，即直接退出 chat（而非“放弃判定”）。配置了 hook 时 Stop 事件推迟到判定之后发出，gofer 侧会话多显示约 9–20 秒“运行中”。“回合被取消则直接放弃”在 chat 里没有对应的取消源。
- 建议: 写明 chat 判定的上下文与交互，二选一：① 在 `turn.end()` 之前、仍在回合输入窗口内判定，用 `turnCtx`（Esc/单次 Ctrl-C 取消判定，按无证据处理，不算回合取消），并显示“判定中…”一行；② 保持在结尾，但显示等待行、用一个可被按键取消的子上下文，并说明 Stop 推迟。另说明 Status 行与 Stop 事件的先后。按 AGENTS.md，这属终端交互改动，验证需加一条 ptye2e（假模型 + 假判定，覆盖判定中按 Esc）。

### PF6 [MEDIUM] “链起点的用户请求”无来源：`NudgeFindings` 只拿到 `RunResult`，从存储读到的推回回合请求是 `[收工检查]` 文本（CORE_CORRECTIVE）

- 位置: 总体方案第 76 行；`internal/personal/nudge.go:208`（签名只有 `sessionID, result`）、`runner.go:363-405`（`RunResult` 无请求文本）、`cli/nudge.go:124-126`（推回回合 Prompt 为 `NudgePrompt`）、`chat_go.go:124-138`（`beginNudgeTurn` 只记 `chainKeyboard`，不记文本）。
- 失败场景: 实施者若从本回合的用户消息取请求，推回回合拿到的是“请继续完成…”，判定模型把它当用户请求，明显偏向 `continue`，第二次推回几乎必然发生；`:go`（无文字）与 D2 的通用继续回合同理。设计里没有一个组件负责保存“链起点”。
- 建议: 写明由宿主传入：run 用 `opts.Prompt`（整个 run 不变）；chat 在 `beginNudgeTurn` 的键盘分支记下本回合原文到 `nudgeState`，推回回合与无文字 `:go` 沿用，`:go 文字` 取其文字；外部链不判定（PF4）故无需来源。另写明 2 KiB 截取取头还是尾（gofer 任务书通常很长、要求常在开头）。

### PF7 [MEDIUM] `:go` 通用继续回合的边界未写：新会话/`:undo`/`:rewind`/`:compact` 之后、链标记与计数、trace 记录（CORE_CORRECTIVE，user_visible_effect: true）

- 位置: 第 83 行、Q2；`internal/chat/chat_go.go:170-189`；`chat.go:681`、`chat_rewind.go:113`、`chat_undo.go:175`（这三处有意清空证据）。
- 失败场景: 现在 `default` 分支直接返回；改成通用回合后：① 新开 chat 第一行就 `:go`，模型收到“接着上一回合没做完的工作”却没有上一回合；② `:undo` 刚撤回文件改动、证据被有意清空，`:go` 让模型“接着做”，可能把刚撤回的改动重做一遍；③ 未说明是否置 `chainKeyboard`/`nextPush`、是否计入 promise 桶、是否像 `go-plan` 那样记一条 `pushed`（规则名、kind）。auto 下它影响之后还能自动推几次。
- 建议: 写明：会话尚无已完成回合时保留 `status.go.nothing`；`:undo`/`:rewind`/`:compact` 后是否允许（建议允许但文案不说“上一回合没做完”，或保留提示）；与 `go-plan` 对齐，记 `rule=go-continue, kind=stall`、计入 promise 桶、置键盘链与 `nextPush`；`status.go.nothing` 的 i18n 键是否保留。

### PF8 [MEDIUM] 判定 trace 的载体未定，D6 之外的线上效果不可观测（CORE_CORRECTIVE）

- 位置: 第 115 行；`internal/personal/nudge.go:54-62`（`NudgeFinding` 只有 Rule/Kind/Evidence）、`:303-307`（`RecordNudge` 由宿主在推回/提示时调用）、`trace.go:562-574`（文本只显示 rule/action/evidence）。
- 失败场景: “沿用 kind=nudge 事件……判定本身（无论结果）另写 attrs”：`done/wait/error` 没有证据，也就没有宿主会写的 nudge 事件，attrs 无处可挂；若 `NudgeFindings` 自己写一条 `kind=nudge` 事件，它没有 `rule/action`，`suga inspect trace` 文本显示为空行、与 pushed/hinted 事件混在一起；`continue` 时判定属性要挂到宿主写的 pushed 事件上又需要扩 `NudgeFinding`。实施者三种做法都可能，`judge=error` 比例（判断 20 秒超时是否合适、D4 是否在静默关掉功能）无法稳定统计。
- 建议: 写明：判定由 `personal` 在调用后立即写一条独立事件（例如 `kind=nudge, name=judge`，attrs `judge/judge_reason/judge_tokens/judge_ms`），与按证据写的 `name=turn` 事件分开；`nudgeTraceParts` 同步显示；验收加一条 cli 测试用 `inspect trace --json` 断言四种结果各有一条事件。

### PF9 [MEDIUM] 判定理由进入 `[收工检查]` 注入回合的规范化与定位未写；发送前脱敏未写；“同一信任范围”表述不准（CORE_CORRECTIVE）

- 位置: 第 80 行“说明为‘判定：<理由>’（截 120 字）”、安全第 119-120 行；`nudge_push.go:51-58`、`nudge.go:106,174`（promise 证据经 `nudgeOneLine`）、`originjudge/judge.go` `buildPrompt`（非可信块逐项 `redact.Secrets`）。
- 失败场景: ① 理由是判定模型读了回答结尾（可能含网页/MCP 原文）后生成的自由文本，换行未折叠时可伪造 `NudgePrompt` 里新的 `- 规则：…` 行；它以 suga 的口吻（“判定：”）出现在注入回合中，比 promise 证据“结尾说…”（明确是模型自己的话）更像指令。② 发给判定模型的用户请求与回答结尾是否 `redact.Secrets` 没写，`judge_reason` 却写了脱敏。③ `models.judge` 可配置为与主模型不同的 provider，此时并非“同一信任范围”；且判定几乎每个 run 回合触发，外发量远大于只在命中初筛时才触发的外部来源裁决。
- 建议: 理由经 `nudgeOneLine` + `termtext.Clean` + `redact.Secrets` 后截 120 字，并在 `NudgePrompt` 中标为“判定模型的看法”；或推回只用固定说明，理由只进 trace。发送前对请求与回答结尾做 `redact.Secrets`。数据外发改写为“发给 `models.judge`/`models.compact`/主模型所指的 provider，可能与主模型不同；compact 本就接收全部历史，judge 已接收外部来源裁决的请求”，并在 README 写明。

### PF10 [LOW] 初筛对几种已知结尾的处理未写：截断、空 final、推回回合无工具调用（CORE_CORRECTIVE）

- 位置: 总体方案第 71-73 行；`internal/personal/nudge.go:217`（只看 State/Status/WrapUp，不看 `Truncated`）、`cli/nudge.go:103,133`（run 另行排除 `Truncated`）、`runner.go:394-401`（`EmptyFinal`、`Truncated`）。
- 失败场景: ① chat 不排除截断回答：输出上限截断的回合会被判定为 `continue` 并以“看起来提前停下了”推回，与截断续写的其他处理（若有）重叠。② `EmptyFinal`（cx70 记录同回合一次 0 字 final）回答为空：发给判定的是空结尾，结果取决于模型；设计未说直接视为 stall 还是跳过。③ run 推回回合里模型只回一句“好的，下一步写 T5 单测。”（无工具调用）就停：按“本回合至少一次成功工具调用”不判定，第二次推回不会发生；chat 里用户敲“继续”后模型立即只回一句下一步也同理。
- 建议: 初筛明确排除 `Truncated`（与 run 一致）；`EmptyFinal` 写明处理（建议在有工具调用时直接给 stall 证据，不必调用模型）；“有成功工具调用”在推回回合改为按整条链计。D6 用例集纳入这三类以便观测。

### PF11 [MEDIUM] D6 的验收不可复现、不覆盖真实路径（CORE_CORRECTIVE）

- 位置: D6（第 133 行）。
- 失败场景: ① 未写用例数量下限，“停下用例全部判 continue”在只有 1–2 例时没有区分度。② 未写判定模型：用户当前回退到 `gpt-6.2-sol`+`minimal`，gofer 任务常用其他 `--model`，`originJudgeSpec` 跟随主模型，换模型结果不同。③ LLM 输出不确定，单次跑通不代表稳定；未写重复次数。④ D6 以 sg_rnk9s 为代表用例，但该回合 `plan_open`、`unverified_write` 已命中，按第 1 步线上根本不会判定——离线判对不说明线上会推回（与 PF1 相关）。⑤ 只测判定，不测“初筛 → 判定 → 推回”这条路径。
- 建议: 写明停下与非停下用例各 ≥ N 条（例如各 8 条）、来源 trace 与回合 ID、使用的判定模型与 thinking、每例重复 3 次取多数；另加确定性的端到端测试：run 用假 provider + 假判定断言推回次数、事件与上限；chat auto 用 ptye2e 断言自动续跑一次后停在上限。

### PF12 [LOW] “复用 originJudgeSpec 的选法”须独立于外部来源裁决的开关（CORE_CORRECTIVE）

- 位置: 架构第 94 行；`internal/wiring/runtime_build.go:93-113`、`runtime.go:635`。
- 失败场景: `newOriginJudge` 在 `tools.origin_judge.enabled: false` 时返回 nil；若实施直接复用该对象的 `provider`，关掉外部来源裁决会连带关掉 stall 判定（且无提示）。另 `originJudgeSpec` 的 `ok=false` 分支返回主 provider（`:108-110`），需同样处理。
- 建议: 写明只复用 `originJudgeSpec` 与延迟构建写法，stall 判定有自己的 `sync.Once` 构建与 `agents.nudge_judge` 开关；或把两者合成一个共享的 judge provider 工厂，开关各自独立。

### PF13 [LOW] chat 中途 `:model` 切换后判定模型不跟随（DEFERRED_ENHANCEMENT）

- 位置: 名词“判定模型”第 37 行；`runtime_build.go:127-139` 取启动时的 `settings.Main`。
- 失败场景: 未配 `models.judge`/`models.compact` 时，chat 中切到另一 provider 后判定仍发往启动时的主模型；外部来源裁决已有同样行为。
- 建议: 在 README 说明“判定模型取启动时配置”，或后续与外部来源裁决一起改为跟随。

## 覆盖缺口与限制

- 未运行任何测试；结论来自代码阅读与推演，及一次主机配置只读 grep。
- 未核对 `test/ptye2e` 现有 nudge 场景能否直接扩展判定用例（PF5/PF11 的建议需实施时确认）。
- 未核对 gofer 侧 stream-json 消费方对新 `kind: "stall"` 的处理；grep `gofer/internal` 未见按 nudge kind 分支的代码，推断无影响。
- 截断回答在 chat 中是否已有其他续写处理未逐项核对（PF10 ①按“未写明”记）。
- 没有读 standards-review.md；分层、包归属、配置命名不在本轴。

## 结论

BLOCKED。开放 `CORE_BLOCKING` 1 项：PF1（MISSING_FUNCTION）——“有任何证据就不判定”与 `NudgePushes` 的过滤脱节，`run --verify` 或桶已用尽时停下的回合永不判定、不推回，与设计“run：这类回合会被自动推回”冲突，且正好覆盖 suga-anus 原始场景（同回合 unverified_write 命中）。PF2–PF12 为 `CORE_CORRECTIVE`，PF13 为 `DEFERRED_ENHANCEMENT`。

PF1 的修正很小（先过滤再判定），可与 PF2、PF4 在同一处一并改写；D5 若选择保留“有计划时最多续 1 次”，需在人工 Gate 由用户确认。

## 剩余风险与后续

- 判定默认开（Q1）时，每个 gofer `-a suga` 任务结束多一次约 9 秒的主模型调用；`judge=error` 比例需上线后按 PF8 的事件观察。
- “宁漏勿多”（D4）与 20 秒超时叠加：若用户把 `models.judge` 配成原强度推理模型（外部来源裁决评测中 10–60 秒），判定可能长期超时而静默不起作用，建议 README 写明并在 D6 记录实测耗时。

---

## 第 2 轮（确认轮）

### 范围与方法

- candidate `94056fcf`（Draft 0.2）；对照第 1 轮 PF1–PF13 与 0.2 修订记录。只核对处理是否到位与 0.2 新机制能否落地，不重新发散；新发现从 PF14 起。
- 新增对照代码：`internal/chat/steering.go:44-200,290-365`（`turnInput` 的 `handle`/`endTurn`/`insert`/`insertFromElsewhere`/`end`/`drain`）、`internal/personal/steer.go:96-114,205-237`（运行结束后 inbox 关闭/移除，`Steer` 返回 false）、`internal/chat/chat_turn.go:160-170,283-470`（`takeFollowUp` 时机、`cancelled`/`completed` 的使用）、`internal/config/chat.go:77-83`（`chat.steering` 缺省开）、`internal/originjudge/judge.go:85-160` 与 `judge_test.go` 用例清单、`internal/wiring/origin_guard.go:85-150`（originjudge 对外只用 `Input/Material/Verdict/Decision*`）。
- 未运行测试。

### PF1–PF13 处理核对

| 发现 | 状态 | 依据 |
|---|---|---|
| PF1（BLOCKING） | 关闭 | 判定时机改为 `NudgePushes` 过滤后无可推证据（总体方案第 2 步、关键流程）；stall 与 promise 同分支不受 `skipUnverified`（“额度”节）。推演：`--verify` + 未检查写入 + 停下 → unverified 被滤 → hits 空 → 初筛过 → 判定 continue → stall 经 promise 分支保留 → 推回。桶满后的停下同理。D5 写明 plan_open 用完后可再经判定续推 |
| PF2 | 关闭 | “额度”节与 D3 写明 `NudgePushes` 与 `NudgePushBucket` 两处；单测列了 `--verify` 下保留 |
| PF3 | 关闭 | `knownNudgeKind` 不接受 stall，判定只受 `agents.nudge_judge` 控制（D6）。残余：规则文件写 `name: stall-judge, enabled: false` 会被当作关闭一条不存在的规则而静默无效（`nudge_rules.go:304-307`），建议文档一句话指向 `agents.nudge_judge`，不另立发现 |
| PF4 | 关闭 | chat 判定前先过 auto 门控（键盘链、非问句、无排队、无已收到插话、额度未满）；成本节给出 chat 条件 |
| PF5 | 部分关闭 | 判定挪到 `turn.end()` 之前、用 `turnCtx`、显示转圈：steering 开时成立（`steering.go:173-198`，Esc/单次 Ctrl-C → `endTurn` → `cancel()` 取消判定；Run 已返回，回合已保存；`cancelled` 只影响 `autoPushGate`，`completed` 仍为真）。剩余见 PF14、PF15、PF16 |
| PF6 | 关闭 | 宿主传入：run 用 prompt，chat 记最近键盘请求、注入回合不覆盖 |
| PF7 | 关闭 | 新会话仍提示 nothing；记 `go-continue`/`stall`、计入 promise 桶、标键盘链。“本会话已有完成回合”在 `--resume` 打开的旧会话里按存储还是按本进程判断未写，属实施细节，不另立 |
| PF8 | 关闭 | 独立事件 `kind=nudge, name=judge` 与五种 decision，`inspect trace` 显示同步 |
| PF9 | 关闭 | 输入三项先 `redact.Secrets`；理由脱敏、清控制符、折一行、截 120、以“判定模型认为”起头；外发对象改写准确 |
| PF10 | 关闭 | 初筛补 `Truncated`、EmptyFinal、非 yield/收尾；“推回回合只回文字不判定”作为明确取舍写入 |
| PF11 | 关闭 | ≥20 例（停下 ≥8）、主机当前配置、3 次多数、误判上限、耗时中位数；run 假判定单测 + chat ptye2e 三条并反向验证 |
| PF12 | 关闭 | `judgeModelSpec` 共用、provider 单独延迟构建、开关独立（D7） |
| PF13 | 接受延后 | 列入非目标 |

### 新发现

#### PF14 [MEDIUM] “Esc 或单次 Ctrl-C 取消判定、不退出 chat”只在 steering 开时成立；steering 关时单次 Ctrl-C 照旧退出 chat（CORE_CORRECTIVE，user_visible_effect: true）

- 位置: 0.2“宿主接入 · chat auto”第 3 条；`internal/chat/steering.go:108-115`（`chat.steering` 关或输入不是终端时 `startTurnInput` 返回 nil，回合中不读输入）、`chat_input.go:419-433`（steering 关时回合中 tty 为 cooked）、`cmd/suga/main.go:67`（SIGINT 取消整个 chat ctx）、`chat_turn.go:372-379`。
- 失败场景: 用户设了 `chat.steering: off`，auto 下判定期间按一次 Ctrl-C：SIGINT 取消 `s.ctx`，判定以 ctx 错误返回，chat 随后按“已中断”退出（exit 130）；Esc 无人读取。设计写“不退出 chat”、转圈文案若提示“可取消”也与实际不符。ptye2e 只测缺省（steering 开）测不出。
- 建议: 写明该行为限于 steering 开；steering 关时与回合中按 Ctrl-C 的现状一致（退出 chat），转圈文案不提示取消。可选：steering 关时不判定（auto 用户多半开着 steering）。

#### PF15 [MEDIUM] 判定窗口内 Tab 排队与 `:nudge` 改模式不会让推回作废，违背“排队优先”（CORE_CORRECTIVE，user_visible_effect: true）

- 位置: 0.2“宿主接入 · chat auto”第 1、5 条；`chat_go.go:313-318`（`hasFollowUp` 只在 `decideAutoPush` 时读一次）、`:342-344`（`autoPushGate` 只复查 backs/completed/cancelled/exited）、`steering.go:130-132`（回合输入期间 Tab 走 `queueFollowUp`）、`chat_go.go:255-288`（回合中 `:nudge` 由输入 goroutine 直接改模式）、`chat_turn.go:160-170`（follow-up 在 `runOneTurn` 返回 nil 后才取）。
- 失败场景: 以前门控在回合输入关闭后判断，不会再有新的 Tab；0.2 把判定放进回合输入窗口（9–20 秒）。这期间用户 Tab 排一条新要求，或输入 `:nudge hint`/`off`：判定返回 continue → `autoPushGate` 不看排队和模式 → 照样推回；排队的那条要等整条推回链（最多再 2 次）结束才跑，用户刚关掉 auto 也照推一次。设计只写了“判定之后才收到的插话照 `autoPushGate` 放弃”，没覆盖排队与模式。
- 建议: 判定返回后、推回前复查 `hasFollowUp()` 与 `getMode()==auto`（并入 `autoPushGate` 的入参），不满足则把 stall 证据当提示显示；ptye2e 的“判定期间”场景加一次 Tab 排队断言不推回。

#### PF16 [LOW] 挪到 `turn.end()` 之前的不只是判定：findings/过滤/门控要一起提前，渲染顺序与“已收到插话”的读取方式未写（CORE_CORRECTIVE）

- 位置: 0.2“宿主接入 · chat auto”、关键流程；`chat_turn.go:333-352`（`backs` 由 `turn.end()` 之后的 `turnEnd.unaccepted()` 与 `result.ReturnedSteers` 合成）、`:399-411`（`render.Finish()`、`nudgeCheck`、`render.Status` 现在都在 end 之后）、`steering.go:48-58`（`turnInput.steers` 无只读访问方法）。
- 失败场景: 判定要求“过滤后无可推证据”，所以 `NudgeFindings`/`NudgePushes`/门控都得在 end 之前算；若整段 `nudgeCheck` 前移，提示模式的灰色提示行会打印在 `render.Finish()` 之前（流式答案行未收尾），转圈也可能与答案同一行。门控里的“此时没有已收到的插话”可以取到：运行结束后 inbox 已移除，`Runner.Steer` 返回 false（`steer.go:96-108,232-236`），键盘插话以 `accepted=false` 记入 `turnInput.steers`，加上 `result.ReturnedSteers` 即可；但需要给 `turnInput` 加一个加锁的只读方法（`turn` 为 nil 时只看 `ReturnedSteers`），设计未提。
- 建议: 写明拆分：先 `render.Finish()`；在 end 之前只算 auto 所需的 findings、过滤、门控与判定（新增 `turnInput.pendingUnaccepted()` 之类的只读方法）；提示行、`render.Status`、`recordNudge` 仍在 end 之后按现顺序。

#### PF17 [LOW] 抽 `judgecall` 时“行为不变、靠现有测试守住”不充分：重试重置与 `Content` 兜底没有测试（CORE_CORRECTIVE）

- 位置: 0.2 架构 `internal/judgecall` 条；`internal/originjudge/judge.go:101-108`（`StreamEventRetry` 且 `restart` 时清空已收文本）、`:124-126`（流式文本为空时取 `res.Content`）、`:127-129`（解析失败也带回用量）；`judge_test.go:70-183` 只有 verdicts、严格解析、provider 错误、流式收集、ctx 取消、超时、提示词几组，没有 restart 与 Content 兜底用例。
- 失败场景: 抽包时若漏掉 restart 重置，重试后的回复会与失败尝试的半截文本拼接 → 严格解析失败 → 外部来源裁决退为“chat 问、run/ACP 拒绝”，现有测试全绿。对外接口无影响：wiring 只用 `originjudge.Input/Material/Verdict/Decision*`（`origin_guard.go:85-150`），`ErrParse` 包外未引用，可保留为别名或包装。
- 建议: 抽包前先在 originjudge 补 characterization 用例（流式 restart 后只保留重试文本、流式为空取 `Content`、解析失败仍带用量），抽包后在 originjudge 与 judgecall 各跑一遍；判定类型集合（allow/deny/ask 与 continue/done/wait）由调用方传入，`judgecall` 只做通用严格解析。

### 第 2 轮结论

PASS。PF1（唯一的 CORE_BLOCKING）已关闭；PF2–PF4、PF6–PF12 关闭，PF5 部分关闭（steering 开时成立，剩余并入 PF14–PF16），PF13 按非目标延后。新增 PF14–PF17 均为 `CORE_CORRECTIVE`，无新的 `CORE_BLOCKING`；建议在写实施计划时把 PF14–PF17 的处理写进计划任务与验收（PF15 加进 ptye2e 判定期间的场景）。

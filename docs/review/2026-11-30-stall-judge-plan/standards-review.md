<!-- template_id: review; template_version: 1.2.0 -->
# 中途停下判定（stall judge）实施计划 评审（Standards/Governance 轴，第 1 轮）

## 评审目标与范围

- 目标: Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate commit `8a968e79`；subject `docs/plans/2026-11-30-stall-judge-plan.md`（issue `suga-anus`）
- 修订版本: Draft 0.1（480 行）；消费设计 Draft 0.3（`39c93691`，ledger `79a3ab22`，批准时修订未复核）
- 评审者: 独立的 Standards/Governance 轴评审者（只读，REPORT_ONLY，没有参与计划或设计的撰写）
- 日期: 2026-11-30
- 排除项: Spec/Executability 轴（另一位评审者负责）；设计决策 D1–D7 本身；各任务步骤的执行唯一性（如 `hadTurn` 按存储判断的具体做法、`nudgeDecide` 与现有 `autoPushGate` 的衔接）

## 输入与方法

- 规范：
  - WP 根下 `tmp/idev-std/d/LysoVXM1D86b1PtHtpG8jg/payload.md`（核心规则）全文；
  - `tmp/idev-std/d/L1pSw4v7EitW46DpcPDbLQ/delta-LysoVXM1D86b1PtHtpG8jg.md` 全文，含 plan 合同、plan closure、plan 模板 1.3.1；delta 中带 `-` 的 design 合同与 design 模板不再适用；
  - 仓库约定 `AGENTS.md`。
- 读取范围：计划全文；设计 0.3 全文；格式参照 `docs/review/2026-11-30-chat-go-nudge-plan/standards-review.md`。
- 对照代码核对（`8a968e79` 只改文档与 tracker）：
  - `internal/originjudge/judge.go:83-150`（流式收集、`StreamEventRetry` 清空、`res.Content` 回退、解析失败时仍带用量）与 `judge_test.go` 的 4 个测试；
  - `internal/wiring/origin_guard.go:126-143`（`tokens := v.InTokens + v.OutTokens`，判定出错时也写进 trace）；
  - `internal/wiring/runtime_build.go:93/101/127`（`newOriginJudge`、`originJudgeSpec`）与 `origin_judge_test.go:246/285/291/298/304`（`originJudgeSpec` 的 5 处测试调用，`TestOriginJudgeSpec`）；
  - `internal/cli/nudge.go`（`nudgeRunner` 接口、`nudgeAfterTurn` 签名）与 `nudge_test.go`（`fakeNudgeRunner`、`nudgeAfterTurn` 的 6 处调用）；
  - `internal/chat/chat_nudge.go:19`、`chat_turn.go:410`、`chat_go.go:64-82`（`nudgeState.pushed`）；`chat_go_test.go` 中的 `TestGoTurn`、`TestAutoPushGate`；
  - `internal/personal` 现有 import（不含 termtext）；`internal/output/termtext` 与 `pkg/chatui/termtext` 不依赖 suga 其他包；
  - 文件行数：`runner.go` 968、`runtime.go` 976、`chat_turn.go` 468、`trace.go` 652、`runtime_build.go` 310。
- 运行：`idevstd script validate_document --kind plan <subject>` 结果 `ok:true`。没有运行 Go 测试与基线回放。

## 验收标准

### 规则核对

| 规则 | 结果 |
|---|---|
| 计划模板与修订记录（SR1103、plan 模板 1.3.1） | 已核对：首行 template_id、`Draft 0.1` 状态行、修订记录；validator `ok:true` |
| 思考模式与 scope freeze（SR1408、严谨规划核心） | 已核对：RIGOROUS、核心目标、scope freeze 引用设计非目标、review budget 与停止条件齐全 |
| 暴露度与评审仪式（SR1409） | 已核对：沿用设计的 Full（公开仓库、已发 tag、影响 gofer `-a suga` 回合），两轴评审加 ledger，封顶两轮，与暴露度相称 |
| 输入与批准证据 | 已核对：设计 0.3 内容提交、ledger、用户原话、Q1/Q2 的解释都写明；批准请求已披露未复核修订 |
| Capability Discovery（plan closure） | 已核对：三张固定表与精确列名；`CAP-xx` 键唯一；NM-01/NM-02 关联 CAP-01/CAP-10。两个新包的论证：`judgecall` 有两个真实调用方（SR1405.1），owner 扩展不成立的理由是“导出到 originjudge 会让 stall 依赖安全包”，并写了“只剩一个调用方时并回”的删除处理；`stalljudge` 的 thin adapter gap 是“放进 personal 会让领域包直接拼提示词、依赖 provider 细节”，与设计“架构”和 originjudge 先例同构。可以接受。小瑕疵：CAP-10 夹在 CAP-01 与 CAP-02 之间，CAP-10 的 `proven_gap` 写的是“设计已定”，而不是缺口本身，不单列发现 |
| `host_or_non_offline_action`（plan closure） | 已核对：范围一节恰好一个 `=REQUIRED`，清单列出主机 worktree、合并清理、模型 provider 调用（含费用）、主机读 trace、Windows 测试、staticcheck 下载；push/发版/安装另走外部动作 Gate。真实 provider 运行的隔离见 PS6 |
| 人工 Gate（plan 合同 Gate） | 已核对：计划批准、执行请求、外部动作 Gate 三项，执行请求的范围写明 worktree、rebase、本地合并与清理，不含 push；第 2 轮阻断时“按规则交你三选一”。对设计的细化没有在 Gate 1 点名，见 PS3 |
| 任务五项（文件、动作、验证、完成标准、依赖） | 部分：T1–T7 五项齐全，验证写了运行目录与 focused 命令，波次末与 T7 做全量。既有测试调用点不在文件清单里，与“不改即过”冲突，见 PS1；T7 第 1 步与依赖顺序矛盾，见 PS4 |
| 签名与错误归属（plan 合同） | 部分：`judgecall.Call/DecodeStrict`、`stalljudge.Judge`、`StallFinding`、`ReadNudgeJudgeSetting`、`newStallJudge`、`unacceptedCount` 都写了签名。`judgecall` 在空结果时的错误类型与文案归属没有写定，见 PS2 |
| characterization 与基线回放（plan 合同） | 部分：ⓐⓑ 经基线已有入口 `originjudge.Judge` 调用，先在基线 `git archive` 副本上跑通，有 RV1/RV2。等价声明还覆盖“解析失败时仍返回用量”与“空结果”两条可观察分支，没有用例，见 PS2 |
| 可追溯性 | 部分：D1–D7、Q1、Q2、PF1–PF17、SF6–SF8、SF11 都对到了任务与验证；0.3 未复核修订单列落点表，已逐项核对。设计中“用量不计入会话预算”和 scope freeze 里的 stream-json `kind: stall` 没有对应验证，见 PS5 |
| 分层 | 已核对：`pkg/agentcore` 不改、不新增对 `internal/*` 的依赖；新依赖方向为 `personal → stalljudge → judgecall → pkg/agentcore/api`，`originjudge → judgecall`，无环；`internal/output/termtext` 不依赖 suga 其他包，personal 可直接引用 |
| GR108 | 已核对：`newStallJudge` 放 `runtime_build.go`，与 `newOriginJudge` 同构，只构造与延迟构建；`runtime.go` 只注入。判定的初筛与事件在 `personal`，不在装配层 |
| GR104 | 已核对：`runner.go` 968 行只加一个字段；`chat_turn.go` 468 行。`runtime.go` 976 行没有列入行数提示，见 PS7 |
| GR109、SR2002、AGENTS.md「验证」 | 已核对：判定失败写 `decision=error` 事件；断言库与 `t.Run`；chat 交互改动有 ptye2e 四场景加反向验证，并加入 `make smoke-go`、跑 Linux 与 Windows；调用模型的改动有真实 provider 运行，做不到写 UNVERIFIED_REAL_ENV |
| 公开仓库与业务名（memory `public-repo-no-internal-names`） | 已核对：真实 trace 摘录先脱敏再交给子 agent，T6 用 `grep -rn` 按清单检查 |
| scope freeze 与扩围 | 已核对：没有超出设计 0.3 的新功能；ACP、`:model` 跟随、超时可配置都在排除项或剩余项里 |
| dirty 保护、回滚、恢复点 | 已核对：baseline（root/branch/HEAD/status）、实施时重记、只暂存本任务文件、禁用 stash/reset、每任务提交且可构建、revert 或 `agents.nudge_judge: off` 回滚 |

## 发现

### PS1 [HIGH] 改名与改签名的既有调用点不在文件清单中，与“现有测试不改即过”冲突

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: T3（L236-L239、L281、L284）、T4（L302、L305、L314）、完成定义 1（L21）
- 证据:
  - T4 给 `nudgeAfterTurn` 加 `prompt string` 参数，给 `nudgeRunner` 接口加 `StallFinding`。`internal/cli/nudge_test.go` 有 6 处 `nudgeAfterTurn(` 调用（:52/:60/:71/:82/:89/:335），`fakeNudgeRunner`（:24）不实现 `StallFinding` 时整个包编译失败。T4 却把 `nudge_test.go` 标为“只追加”，并要求“现有 run 推回测试，包括 `TestNudgeAfterTurnPromptText`，不改即过”。
  - T3 把 `originJudgeSpec` 改名为 `judgeModelSpec`。`internal/wiring/origin_judge_test.go` 有 5 处调用（:246/:285/:291/:298/:304），T3 文件清单没有这个文件；完成定义 1 又要求“`internal/wiring` 现有测试不改即过”。T3 验证的 `-run 'TestJudgeModelSpec'` 现在匹配不到任何测试，现有的是 `TestOriginJudgeSpec`。
  - 同类：ⓛ（`TestNudgeTraceParts`）不在 T3 列出的任何测试文件里，`trace_test.go` 未列；T5 的 `TestNudgeDecide` 写在哪个文件也没有写（清单只有 `chat_go_test.go`）。
- 影响: 子 agent 按任务书执行时，要么越出“只追加/不改即过”的约束，要么按 fail-closed 停下。先例计划第 1 轮 PS1 是同一类问题。
- 建议:
  - T4 文件清单把 `nudge_test.go` 改为“机械更新 6 处调用与 `fakeNudgeRunner` 的 `StallFinding`（返回 nil），断言不变”；完成标准改为“现有用例只做签名适配，断言不改即过”。
  - T3 文件清单加入 `internal/wiring/origin_judge_test.go`（只改调用名，可顺带把 `TestOriginJudgeSpec` 改名为 `TestJudgeModelSpec`）；完成定义 1 的“不改即过”改为“只做改名适配”。
  - ⓛ 与 ⓣⓤ 写明所在测试文件。

### PS2 [MEDIUM] 等价抽取的 characterization 漏了“解析失败仍带用量”与“空结果”两条可观察分支，`judgecall` 的错误归属未写定

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: L113-L117、T1 动作 2-3（L180-L194）、风险一节 L429
- 证据:
  - `judge.go:127-133`：`parseVerdict` 失败时，`Judge` 仍把 `res.Usage` 写入返回的 `Verdict`。`origin_guard.go:138-143` 在 `err != nil` 时用这个用量写 trace（`ReportOriginJudge(ctx, "error", "", tokens)`）。现有 `TestJudgeStrictParse` 只断言 `Decision` 为空，不断言用量；ⓐⓑ 也不覆盖。
  - `judge.go:121-123`：`res == nil` 时返回 `%w: empty result`（`ErrParse`）。`judgecall` 不能引用 `originjudge.ErrParse`，`Call` 的签名与注释没有写这时返回什么（nil error 加空文本，还是 judgecall 自己的哨兵错误），也就没写由谁包成 `ErrParse`。plan 合同要求写出“错误类型与文案归属”。
  - 这条路径在审批相关代码上（设计称“唯一碰到审批相关代码的地方”），计划的等价声明覆盖它的全部对外行为。
- 影响: 抽取时如果在解析失败分支丢掉用量，trace 中外部来源裁决的 token 数会变成 0，现有测试与 ⓐⓑ 都不会失败；空结果分支的错误类型也可能变化而不被发现。
- 建议:
  - T1 追加 characterization ⓐ'：非流式 provider 返回带用量的不合法文本，断言 `ErrIs(err, ErrParse)` 且 `InTokens/OutTokens` 等于 provider 的用量；与 ⓐⓑ 一起在基线副本上跑通。反向验证：解析失败时不回填用量，ⓐ' 应失败。
  - `Call` 的合同写明：`res == nil` 且无错误时返回 `judgecall.ErrEmpty`（或返回空文本与 nil，由调用方判断），`originjudge` 包成 `fmt.Errorf("%w: empty result", ErrParse)`；stalljudge 同样处理。二选一写定即可。

### PS3 [MEDIUM] 计划对设计的细化与留给实施者的选择没有在 Gate 1 点名

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: T3 动作 4（L250-L274）、人工 Gate 1（L446-L450）
- 证据:
  - 理由清洗：设计“判定输入”写定 `redact.Secrets → termtext.Clean → 折成一行 → 截 120 字`。计划写“`termtext.Clean`（personal 已有依赖时直接用，否则只去掉控制字符）”。`internal/personal` 现在不引用 termtext，`internal/output/termtext` 不依赖 suga 其他包，可以直接引用。按计划原文，实施者会走“否则”分支，偏离设计，而“只去掉控制字符”与 `termtext.Clean` 的处理范围是否相同没有写明。plan 合同规定计划不得留下未决的实现选择。
  - `StallFinding` 签名：设计“架构”写 `(*NudgeFinding, bool)`，计划改为只返回 `*NudgeFinding`。这是内部接口，等价可接受，但应当说明。
  - Gate 1 只披露“设计 0.3 修订未复核”和评审轮次、行数、ledger 状态。先例计划（chat-go-nudge PS9）要求在 Gate 1 点名对设计的细化。
- 影响: 推回文字中的清洗（注入防护的一环）可能和已批准设计不一致；用户批准计划时看不到这些差别。
- 建议: T3 写定“personal 引用 `internal/output/termtext`，用 `termtext.Clean`”，删去“否则”分支；在 Gate 1 加一行“对设计 0.3 的细化”，列出 `StallFinding` 签名的变化（以及其他轴发现的细化）。

### PS4 [LOW] T7 第 1 步与依赖顺序矛盾；提示词调整的归属与次数没有写定

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 波次表（L161-L171）、T6 动作 3（L376）、T7（L392-L420）
- 证据:
  - T7 第 1 步“T6 开始前，用主机 job 抽取真实 trace”，但 T7 依赖 T6，波次表把 T7 放在 W7。T6 的用例输入依赖这一步，依赖图里却没有。
  - T7 文件写“不改代码”，第 6 步又要在不达标时“先调整提示词，再重跑”，改的是 T2 的 `internal/stalljudge/judge.go`，执行者也从子 agent 变成了“我”。重跑没有次数上限，每次 3 轮评测都会调用付费 provider。
- 影响: 依赖图不能如实反映执行顺序；评测不达标时可能反复调提示词、反复花费，什么时候停下没有写。
- 建议: 把真实 trace 抽取拆成 T5.5（或 T6 的前置步骤，执行者“我”），写进 T6 的依赖；T7 文件清单写明“不达标时可改 `internal/stalljudge/judge.go` 的提示词常量”，并给上限（如最多调整 2 次，仍不达标按风险一节停在 T7 交用户决定）。

### PS5 [LOW] 两条设计要求没有对应验证

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: 可追溯性表（L456-L469）、T3 ⓙ、T4 ⓞ
- 证据:
  - 设计“记录与可观测”：“用量不计入会话预算和 `turn_usage`”。没有任务或用例断言这一点。
  - 设计 scope freeze 把“run 的 stream-json/stderr 收工行出现 `kind: stall`”列为 gofer 可见的输出变化。T4 动作写了“stream-json 行的 kind 为 `stall`”，但 ⓞ–ⓡ 只数推回次数与 `UserRequest`，没有断言输出行。
- 影响: 一个是对 gofer 的外部输出，一个是预算口径。实现走错时，现有验证发现不了。
- 建议: ⓙ 加断言“判定后会话预算与 `turn_usage` 不变”；ⓞ 用 encoder 断言输出行 `kind=stall`、`rule=stall-judge`；可追溯性表各加一行。

### PS6 [LOW] 真实 provider 运行没有写明运行位置与 SUGA_HOME 隔离

- disposition: `CORE_CORRECTIVE`；`user_visible_effect: false`
- 位置: T7 第 7 步（L408-L410）、范围一节非离线清单（L66-L70）
- 证据: `suga run --allow-write` 在哪里跑（容器还是主机 job）、用哪个 SUGA_HOME 都没写。`--allow-write` 加真实配置时，如果直接用默认 SUGA_HOME，会把测试会话和 trace 写进用户真实的会话存储，“临时目录”也没有固定在 `tmp/`。仓库已有隔离做法（`scripts/acpprobe/acp_probe.py`：隔离 SUGA_HOME，只读真实 config 与 `.env`，不复制文件）。
- 影响: 验证会污染用户的会话列表与 trace 统计；运行位置不清，`host_or_non_offline_action` 清单的覆盖也就不清。
- 建议: 写明“主机 gofer exec job，在 `tmp/suga-stalljudge/` 下用隔离的 SUGA_HOME（读真实 config 与 `.env`，不复制），工作目录也在该目录内”，并在非离线清单里点名这一项。

### PS7 [LOW] GR104 行数提示漏了 `runtime.go`

- disposition: `DEFERRED_ENHANCEMENT`
- 位置: 任务书约束（L146）
- 证据: `internal/wiring/runtime.go` 现 976 行，T3 要在这里注入 `StallJudge`；任务书只点了 `chat_turn.go` 与 `runner.go`。
- 建议: 任务书补一句“`runtime.go` 976 行，只加一行注入，`newStallJudge` 与选型都放 `runtime_build.go`”。

无 `CORE_BLOCKING`。

## 覆盖缺口与限制

- 只读候选 `8a968e79`，没有运行 Go 测试、ptye2e 或基线回放；PS2 中“解析失败时用量会丢”是对抽取风险的推断，依据是 `judge.go:127-133` 与 `origin_guard.go:138-143`。
- 没有核对的执行细节（属 Spec 轴）：`hadTurn` 按存储判断的接口；`nudgeDecide` 拆分后 `hasBacks` 参数（`chat_turn.go:410`）的去向；`status.go.nothing` 文案（“上一回合未命中收工检查…”）在兜底之后是否仍贴切；D5 中“plan_open 用完后再经判定续推”没有单独用例。
- 用户对设计 0.3 的批准原话只能从设计与计划中读到。

## 结论

PASS。本轴没有开放的 `CORE_BLOCKING`。

计划合同的必需内容齐全：思考模式与 scope freeze、修订记录、批准证据、Capability Discovery 三表、`host_or_non_offline_action=REQUIRED`、baseline、波次与依赖、回滚、三个人工 Gate、可追溯性与完成 Gate。两个新包的论证成立，分层、GR108、GR104 符合要求，没有超出设计范围；0.3 未复核修订有单独的落点表。

发现 7 项：6 项 `CORE_CORRECTIVE`，其中 PS1（HIGH，既有测试调用点不在清单中、与“不改即过”冲突）与 PS2（MEDIUM，characterization 漏了用量与空结果分支）应在请求计划批准前修正；PS3（MEDIUM）需要写定 termtext 并在 Gate 1 点名细化；PS4–PS6 是 LOW。1 项 `DEFERRED_ENHANCEMENT`（PS7）。这些都不改变用户可见结果，修正后不需要为本轴再开一轮。

## 剩余风险与后续

- PS2 涉及外部来源裁决（审批相关）的 trace 用量。如果不补 ⓐ'，T7 亲自重跑 RV1 也发现不了这处回退。
- 评测不达标时的停止点取决于 PS4 的上限；缺省值改为 off 属 Semantic Amendment，计划已写明。

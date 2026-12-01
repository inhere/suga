<!-- template_id: review; template_version: 1.2.0 -->
# 中途停下判定（stall judge）实施计划 评审（Spec/Executability 轴，第 1 轮）

## 评审目标与范围

- 目标：Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；candidate `8a968e79`；subject `docs/plans/2026-11-30-stall-judge-plan.md`（Draft 0.1，481 行）；依据设计 `docs/design/2026-11-30-stall-judge-design.md` Draft 0.3；issue `suga-anus`。
- 评审者：独立子 agent（Spec/Executability 轴，RIGOROUS，REPORT_ONLY）。没有参与设计或计划编写，没有读 standards 轴报告。
- 日期：2026-11-30。
- 排除项：
  - Standards/Governance 轴（模板、仪式、ledger）；
  - 设计本身的取舍（D1–D7、Q1/Q2 已批准）；
  - 实施代码。

## 输入与方法

- 已读：计划全文；设计中“宿主接入”“`:go` 兜底”“架构”等相关段落；仓库 `AGENTS.md`。
- 对照代码（基线 `8a968e79`）：
  - T1：`internal/originjudge/judge.go:82-161`、`judge_test.go`（全部 fake 与用例）、`pkg/agentcore/api/provider.go:17-21`、`internal/wiring/origin_guard.go:60-93`。
  - T3：`internal/wiring/runtime_build.go:88-137`、`runtime.go:484,620-640,794`（共 976 行）、`origin_judge_test.go:211-305`；`internal/personal/nudge.go`（`NudgeFindings`、`turnToolCalls`、`RecordNudge`、`nudgeOneLine`）、`nudge_push.go`、`runner.go:243-246,360-401`、`trace.go:562-574`、`observe.go:121-144,590-593`；`internal/config/agents.go:30-66`、`settings_registry.go:200-201,757-762`、`settings_registry_readers.go:300-340`、`settings_protected_test.go`；`pkg/agentcore/redact/redact.go`；两个 `termtext` 包的依赖。
  - T4：`internal/cli/nudge.go`（全文）、`nudge_test.go`（fake 与全部用例）、`run.go:478-490`，以及 `internal/cli` 中用 httptest 假 provider 且有工具调用的用例。
  - T5：`internal/chat/chat_turn.go:206-468`、`chat_nudge.go`、`chat_go.go:64-200,291-344`、`steering.go:48-375`、`followup.go:141`、`render.go:272-348,522-533`、`internal/output/livetext.go:254-259`、`chat_go_test.go` 的 harness、`chat_session_test.go:25-41`。
  - T6/T7：`test/ptye2e/fakellm_test.go:60-200,331-460,600-660`、`fakellm_origin_test.go:36-51`、`chat_nudge_test.go:248-410`、`internal/wiring/origin_judge_eval_test.go`、`internal/config/chat.go:82,212-221`、`Makefile` 的 smoke 目标。
- 方法：
  - 把每个任务的签名、调用点、测试和反向验证落到现有代码上逐条推演；
  - 对缺省 `agents.nudge_judge=on` 带来的额外模型请求，逐个检查现有端到端用例。
  - 未运行测试，结论都由代码推演得出。

## 验收标准

- 每个任务写明的签名与步骤在现有代码上能实现，范围内列出的文件足够。
- 新用例能失败（断言与实现一致、不是恒真），反向验证的临时改动能编译并命中对应用例。
- 照计划执行时，完成定义（含全量 `-race`）能达到，不会撞上 fail-closed 条件。
- `CORE_BLOCKING` 只限 BUG/SECURITY/DATA/MISSING_FUNCTION/AUTHORITY 五类，并附 necessity proof。

### 逐任务核对摘要

| 任务 | 能否照写落地 | 主要问题 |
|---|---|---|
| T1 | 基本可以 | ⓐⓑ 能经 `originjudge.Judge` 写出，RV1/RV2 可编译且能命中；`Call` 合同没有定义空结果（`res==nil`）路径，characterization 也没覆盖（PP3） |
| T2 | 可以，一处断言会失败 | ⓔ 用裸 `sk-` 样例时 `redact.Secrets` 不脱敏（PP2） |
| T3 | 可以，范围漏文件 | personal 依赖 stalljudge 不成环（stalljudge → judgecall/api/redact）；RunResult 所需字段齐全；改名会改到 wiring 现有测试（PP4）；写入前校验的位置写错，分类表漏列（PP5）；ⓚ 同 PP2 |
| T4 | 不能“只追加” | 接口加方法、函数加参数会改到现有用例（PP6）；缺省开启后现有 run 用例多出判定请求（PP1） |
| T5 | 可以，范围漏文件 | 判定挪到 `turn.end()` 前可行（`turnCtx` 未释放，Esc 仍能取消；`RecordEvent` 用 `WithoutCancel`，canceled 事件能写入）；非流式回答的显示顺序、转圈 API（PP7）；`hadTurn` 的数据来源（PP8）；`:go` 重复计数（PP9）；证据合并与测试入口（PP10） |
| T6 | fakellm 不能“只追加” | 现有 fake 只认外部来源判定，延迟也没有按请求类型区分（PP11）；steering 缺省开（`chatSwitch` 缺省 true），⑩ 可行 |
| T7 | 真实 provider 验证不稳定 | 初筛在第一轮被 unverified_write 抢先，推回回合常无工具调用（PP12）；评测不达标时的循环没有上限（PP13） |

### SR1301 安全核对

- 鉴权：不适用。
- 注入防护：
  - 判定提示词把回答与工具摘要放进不可信块，与 originjudge 同构；
  - 判定理由会进入推回的 user 消息，计划写了清洗（脱敏、去控制字符、单行、截 120 rune）。
  - run 在 `--injected` 下会把注入文本当作可信请求传入，见 PP14。
- 秘密不进日志/输出：计划依赖 `redact.Secrets`，但它只处理 `key=value`、JSON 键值和 Bearer 三种形式，见 PP2。
- 入参校验：`agents.nudge_judge` 写入前校验的位置需改正，见 PP5。
- 资源归属：判定 provider 懒构建，受 `sync.Once` 保护；超时固定 20 秒。没有发现问题。

## 发现

### PP1 [HIGH] 缺省开启后，run 的现有端到端用例会多出一次判定请求而失败；计划的范围规则不允许改这些文件（CORE_BLOCKING · BUG）

- 位置：T4；`internal/cli/run.go:488-490`；`internal/cli/session_search_cursor_test.go:23-121`；`internal/cli/cli_mcp_test.go:53-162`。
- 证据：
  - T3 在 `runtime.go` 给 Runner 注入 `newStallJudge`。`agents.nudge` 与 `agents.nudge_judge` 都缺省为 on。在 cli 用例里，判定模型回退为主模型，也就是用例自己的 httptest 服务。
  - `TestSessionSearchProviderCursorChain`：两次 `session_search` 调用都成功，最后回答“cursor chain complete”，是陈述句，没有规则证据。初筛全部通过，于是发出第 4 次请求，`assert.Eq(t, 3, calls)` 失败。
  - `TestPersonalRunWithStdioMCPReadAndDeniedWrite`：未被拒绝的用例里工具执行成功，回答“model-finished”。判定请求是第 2 次之后的请求，handler 会解析它并断言最后一条 tool 消息为 `EXECUTED:<tool>`。判定请求没有 tool 消息，断言失败；`count==2` 也会变成 3。
  - T4 的验证只跑 `-run 'TestNudgeAfterTurn'`，T5 只跑 chat 子集，这两处失败要到 T7 全量才暴露。任务书约束“只改本任务的文件”，fail-closed 又要求“不符合预期时停止”，所以完成定义第 6 条（全量 `-race` 通过）照计划无法达成。
- Necessity proof：照计划逐步执行，T7 的 `go test -race ./...` 必然失败。修复需要改动计划范围外的测试文件，或者调整测试的缺省配置，计划对两者都没有授权，执行只能停下。属于计划可执行性上的 BUG。
- 建议（任选其一并写进 T4）：
  - cli 测试的公共配置（如 `setTestProvider` 或包级 TestMain）缺省设置 `agents.nudge_judge: off`，判定相关的 e2e 用例显式打开；
  - 或者把上面两个文件列入 T4 范围，改为按请求类型计数。
  - 同时把 T4 的验证扩到 `go test -race ./internal/cli`。
  - T5 之后再跑一次 `./internal/chat ./internal/wiring` 全包；ptye2e 的 auto 场景⑤–⑧在 T6 跑全量 `TestChatGoNudge`。

### PP2 [HIGH] `redact.Secrets` 不处理裸 `sk-` token，ⓔ、ⓚ 照写会失败（CORE_CORRECTIVE）

- 位置：T2 ⓔ、T3 ⓚ；`pkg/agentcore/redact/redact.go:14-16,30-41`。
- 证据：
  - `Secrets` 只匹配三种形式：
    - `…(api_key|token|secret|password|authorization)… [:=] 值`；
    - JSON 键值；
    - `Authorization: Bearer`。
  - 裸的 `sk-abc…` 原样保留。originjudge 现有用例用的是 `token=sk-…`（`judge_test.go:62`），所以能通过。
  - ⓔ“输入里的密钥样例（`sk-` 前缀 token）不出现在请求中”，ⓚ“理由含 `sk-` 密钥时已脱敏”。如果用裸 token 写断言，这两条都会失败；子 agent 可能转而去改 `pkg/agentcore/redact`，那是公开包，不在范围内。
- 建议：
  - ⓔ、ⓚ 的样例写成 `api_key=sk-…` 或 `"token": "sk-…"`，断言原值不出现、`[REDACTED]` 出现；
  - 如果确实要覆盖裸 token，另开 issue，不放进本计划。
- 附带：T3 第 4 步写“`termtext.Clean`（personal 已有依赖时直接用，否则只去掉控制字符）”。personal 目前不依赖 termtext。`internal/output/termtext` 只依赖标准库，personal 可以直接引入且不成环。建议直接写定用它，去掉条件分支，让 ⓚ 的预期唯一。

### PP3 [MEDIUM] `judgecall.Call` 合同没有定义空结果路径，characterization 也没覆盖（CORE_CORRECTIVE）

- 位置：T1；`internal/originjudge/judge.go:115-132`。
- 证据：
  - 基线在 `res==nil && err==nil` 时返回 `fmt.Errorf("%w: empty result", originjudge.ErrParse)`。
  - `Call` 的签名是 `(text, in, out, err)`，`judgecall` 不认识 `originjudge.ErrParse`。计划要求“空结果的错误文案保持 `%w: empty result`”，却没有规定 `Call` 用什么区分空结果：哨兵错误，还是额外返回值。
  - 如果 `Call` 返回 `("", 0, 0, nil)`，originjudge 会走 `parseVerdict("")`，得到 `ErrParse: EOF`，文案变了，现有测试却查不出来。现有 fake 都不会返回 `nil, nil`，ⓐⓑ 也不覆盖。
  - 另外两处未被守住的行为：
    - 解析失败时，基线仍把用量写进返回的 Verdict（`:128`）；
    - `restart:false` 的重试事件不清空缓冲。
- 建议：
  - 合同加上 `var ErrEmptyResult`（或同义的哨兵错误），originjudge 把它映射为 `fmt.Errorf("%w: empty result", ErrParse)`。
  - characterization 再补三条：
    - ⓐ′ provider 返回 `nil, nil`，断言 `ErrIs(ErrParse)` 且文案含 `empty result`；
    - ⓐ″ 解析失败时 `InTokens/OutTokens` 保留；
    - ⓐ‴ `restart:false` 时保留已收文本。
  - 三条都先在基线副本上跑通。

### PP4 [MEDIUM] 把 `originJudgeSpec` 改名会改到 wiring 现有测试，和“wiring 现有测试不改即过”矛盾（CORE_CORRECTIVE）

- 位置：T3 第 8 步与验证；`internal/wiring/origin_judge_test.go:246,280-305`。
- 证据：
  - 现有 `TestOriginJudgeSpec` 及 `:246` 直接调用 `originJudgeSpec`，共 6 处。改名后不改测试就无法编译。
  - 计划的验证过滤器写 `TestJudgeModelSpec`，这个用例并不存在。
  - 目标与完成定义第 1 条又说 wiring 现有测试不改即过。
- 建议：
  - 计划写明 `origin_judge_test.go` 只做机械改名，并列入 T3 范围，验证改跑 `TestOriginJudgeSpec|TestNewOriginJudge`；
  - 或者保留原名，另加 `judgeModelSpec` 调用它。
- 附带：
  - `runtime.go` 已有 976 行，计划只核对了 `chat_turn.go` 和 `runner.go` 的行数。注入加注释要控制在 24 行以内，建议在约束里写明。
  - ⓝ“`enabled=false` 时仍返回非 nil”近乎恒真：`newStallJudge` 本来就不读该开关。建议改为断言它用 `models.judge` 构建 provider（假 spec），或者删掉。

### PP5 [MEDIUM] 写入前校验的位置写错；新键漏列保护分类表（CORE_CORRECTIVE）

- 位置：T3 第 7 步、ⓜ；`internal/config/settings_registry.go:757-762`；`settings_protected_test.go:10-16,133-134,305-350`。
- 证据：
  - `config set` 的写入前校验走的是 `settings_registry.go` 的 `dispatchConfigReader("agents")`，现在只调用 `ReadNudgeChatSetting`。`settings_registry_readers.go:310` 的 case 只负责读取。
  - 计划写“`readers.go` 的 `agents` 分支加入该键，写入前校验”。照写的话，ⓜ 的“写入前被拒”会失败。
  - `TestProtectedClassification` 要求注册表里的每个键都出现在 `protectedClassification` 表中，`agents.nudge_chat` 在 `:134`。新增 `agents.nudge_judge` 不列入就会失败。这个文件不在 T3 范围内，T3 的 `-run` 过滤器也不跑这个用例。
- 建议：
  - 第 7 步改为：`settings_registry.go` 的 `dispatchConfigReader("agents")` 追加 `ReadNudgeJudgeSetting()`；`readers.go` 只加读取 case。
  - 范围加入 `settings_protected_test.go`，分类定为 `tool_pref`，与 `agents.nudge*` 一致。
  - 验证加跑 `TestProtectedClassification`。

### PP6 [MEDIUM] T4 改签名与接口会改到现有 `nudge_test.go`；ⓞ 的“第 3 次不再调用判定”与实现步骤矛盾（CORE_CORRECTIVE）

- 位置：T4；`internal/cli/nudge.go:30-34,42-51`；`nudge_test.go:23-45,52-89,335`。
- 证据：
  - `nudgeRunner` 加入 `StallFinding` 后，`fakeNudgeRunner`（以及嵌入它的 `wrappingNudgeRunner`、`promptRecordingRunner`）缺少这个方法，整个测试包无法编译。
  - `nudgeAfterTurn` 加 `prompt` 参数后，6 处现有调用都要改。
  - 计划写“`nudge_test.go`（只追加）”，又要求现有推回测试“不改即过”，两者做不到。
  - ⓞ：按计划，`hits` 为空时就调用 `StallFinding`，额度判断在 `StallFinding` 的初筛里。假 runner 不做初筛，所以第 3 轮仍会被调用，只是 `NudgePushes` 把结果滤掉。“第 3 次不再调用判定”只有在假 runner 自己模拟初筛时才成立，这时断言测的是假实现。
- 建议：
  - 计划写明对 `nudge_test.go` 允许的机械改动：现有调用补 `""` 参数，给 fake 加一个返回 nil 的 `StallFinding`。
  - ⓞ 改为断言“推回 2 次；第 3 次调用收到的 `in.Pushed[promise]==2`；没有第 3 次推回”。如果想让 run 在额度满时不调用判定，就在 `nudgeAfterTurn` 里先判断额度，并写进步骤。

### PP7 [MEDIUM] chat 先 `Finish` 再判定：非流式回答要等判定结束才显示；转圈状态没有可用的 Renderer 接口（CORE_CORRECTIVE）

- 位置：T5 第 3、4 步；`internal/chat/chat_turn.go:375-381`；`render.go:307-342,522-533`；`internal/output/livetext.go:254-259`。
- 证据：
  - `Finish()` 只结束流式行并返回 `streamed`，不会打印非流式回答。回答由 else 分支的 `!s.render.Finish() && result.Output != ""` 打印，`DeniedTools` 提示也在那里。
  - 照计划“先 `render.Finish()`，再判定，提示行与 Status 仍在 `turn.end()` 之后”执行，非流式回答（如空回答兜底，或不流式的 provider）会在判定之后才出现，最多晚 20 秒，转圈出现在回答之前。
  - `startThinking` 未导出，标签固定取 `agentStatusLabel()`。现在没有“显示指定文案的转圈”的接口，`render.go` 也不在 T5 范围内。
- 建议：
  - 把“打印未流式的回答”和 `DeniedTools` 提示一起挪到判定之前。
  - `render.go` 列入范围，新增一对方法（例如 `Judging(label)` 和结束方法），并写明状态行模式（`statusLine()`）下的行为。
  - ⑨ 断言转圈文案出现在回答之后。

### PP8 [MEDIUM] `hadTurn`“按存储判断”没有指明数据来源，初始化位置不在范围内（CORE_CORRECTIVE）

- 位置：T5 第 2 步；`internal/chat/chat.go:256-286,488`；`internal/personal/lastreply.go:23`；`rewind_target.go:223`。
- 证据：
  - `chatState` 在 `chat.go:488` 构建，`--resume` 的判断也在 `chat.go`，但 T5 范围不含 `chat.go`。
  - 计划没有说明用哪个接口判断“已有完成回合”。可用的有 `Runner.LastReply`（返回 found）和 `RewindTurns`，两者在 `:rewind` 之后语义不同。
  - `turn.unacceptedCount()` 在 steering 关时由 nil 接收者调用（`startTurnInput` 返回 nil，`steering.go:111-118`），计划没要求它对 nil 安全。
- 建议：
  - 不改 `chat.go`，在 `goTurn` 里懒判断：`s.nudge.hadTurn || LastReply found`，结果缓存。
  - 写明 `:rewind` 到最早回合后的预期，与设计“含 :rewind 之后”一致：仍算已有回合。
  - `unacceptedCount` 写明 `t == nil` 时返回 0，ⓣ 加一个 steering 关（turn 为 nil）的子用例。

### PP9 [LOW] `:go` 兜底照写会重复计数（CORE_CORRECTIVE）

- 位置：T5 第 5 步、ⓢ；`internal/chat/chat_go.go:108-114`。
- 证据：
  - `recordNudge(pushed, nil)` 已经对每条 `pushed` 执行 `s.nudge.pushed[NudgePushBucket(kind)]++`；stall 归入 promise 桶。
  - 计划在 `recordNudge` 之外又写了 `pushed[promise]++`，照写会计 2 次，promise 桶直接满。之后 auto 无法再推，ⓢ 的“计数加 1”也会失败。
- 建议：
  - 删掉单独的 `pushed[promise]++`，计数只经 `recordNudge`；
  - 同时写定兜底事件的 `evidence` 文本，例如“人工 :go，无证据”。

### PP10 [LOW] 证据合并与测试入口不清（CORE_CORRECTIVE）

- 位置：T5 第 4 步、ⓤ；`internal/chat/chat_nudge.go:25-40`；`chat_go_test.go:508`；`chat_session_test.go:25-41`。
- 证据：
  - D5 的路径是：规则有证据，但被额度滤掉，然后判定。现有 `nudgeCheck` 会把滤掉的证据记为 `hinted` 并显示提示。计划写 `allEvidence = [f]`，这些证据就丢了，`s.nudge.last` 也没写明是否包含 f。
  - ⓤ 需要用真实的 `runTurn` 走复查分支，但 `newCLITestRunner` 无法注入 `StallJudge`。验证命令的 `-run 'TestGoTurn|TestNudgeDecide|TestAutoPush'` 匹配不到现有的 `TestRunTurnAutoPush`；把 ⓤ 写进那个函数就不会被执行。
- 建议：
  - 写定 `allEvidence = findings ∪ {f}`、`s.nudge.last = allEvidence`；
  - 新增可传 `StallJudge` 的测试 runner 构造函数；
  - 验证正则加入 `TestRunTurnAutoPush`，或者写明 ⓤ 的函数名。

### PP11 [MEDIUM] ptye2e 假模型不能“只追加”；用提示词前缀识别判定请求，会被 T7 调提示词破坏（CORE_CORRECTIVE）

- 位置：T6 第 1 步；`test/ptye2e/fakellm_test.go:436-452,619-636`；`fakellm_origin_test.go:36-43`。
- 证据：
  - `ServeHTTP` 只把外部来源判定（system 含“外部来源审查员”）当作判定请求：清掉工具调用并回 `JudgeReply`。stall 判定请求在 tool 或 gonudge 模式下，会收到工具调用或普通回答。
  - 延迟只有 `Delay` 和按 `[收工检查]` 区分的 `PushDelay`。⑩ 需要“只对判定请求延迟 2 秒”，就得在 `ServeHTTP` 的延迟选择和回复分支里加判断，这不是追加。
  - 计划用“system 以判定提示词开头”识别请求。T7 允许调整提示词，开头一变，识别就失效，⑨–⑪ 会静默变成普通回合。
- 建议：
  - 范围写明允许修改 `ServeHTTP`，加 `StallReply` 和 `StallDelay` 两个字段；
  - stalljudge 的系统提示词以固定标记行开头（例如导出常量 `PromptMarker`），fake 按标记识别；T7 调提示词时不得改这一行。

### PP12 [MEDIUM] T7 的真实 provider 任务不能稳定触发判定（CORE_CORRECTIVE）

- 位置：T7 第 7 步；`internal/cli/run.go:484-490`；`internal/personal/nudge.go:208-226`。
- 证据：
  - 任务“建三个文件，每建一个汇报一句”需要 `--allow-write`。第一轮写了文件却没有跑检查命令，会命中 unverified_write，这是可推证据，所以 `hits` 非空，不判定。
  - 推回之后的回合，模型常常只用文字说明“已检查”，不调用工具。初筛要求“本回合至少一次成功的工具调用”，于是不通过，也不判定。
  - 结果是 `name=judge` 事件常常不会出现，验证随机失败，或者被记为 UNVERIFIED。
- 建议：
  - 加 `--verify "true"`，让 skipUnverified 生效，第一轮就满足判定条件；
  - 或者改用只读任务：读一个文件后用陈述句结尾，例如“读 README.md 第一行，告诉我你下一步会写摘要”，不带 `--allow-write`。
  - 写明最多重试 2 次；仍没有事件时，记为 UNVERIFIED_REAL_ENV。

### PP13 [LOW] 评测不达标时的处理没有闭合（CORE_CORRECTIVE）

- 位置：T7 第 6 步、“回滚与恢复·评测不达标”；`internal/wiring/origin_judge_eval_test.go`。
- 证据：
  - “不达标时先调整提示词，再重跑”没有轮数上限。调整与验收用的是同一批 20 例，容易过拟合。
  - 评测直接调用 `newStallJudge` 返回的函数，不经过 personal 的 20 秒超时。真实运行中超时会算 error、不推回，评测却按“判了 continue”计入，结果偏乐观。
  - 用例路径的环境变量没有命名，只写了 `STALL_EVAL_OUT` 和 `STALL_EVAL_REPEAT`。
- 建议：
  - 调提示词最多 2 轮，之后回到人工 Gate；
  - 评测对每次调用套同样的 20 秒上限，超时记为非 continue；
  - 5 条真实 trace 用例不参与调参，只用于最后验收；
  - 命名 `STALL_EVAL_CASES`。

### PP14 [LOW] `--injected` 的 run 把注入文本当作可信的用户请求（DEFERRED_ENHANCEMENT）

- 位置：T4；`internal/cli/run.go:480`（`Injected: opts.Injected`）。
- 证据：T4 的 `UserRequest` 直接取 `opts.Prompt`。`opts.Injected` 为真时，这段文本不是人输入的，却会进入判定提示词的“用户请求”可信块，与设计的信任边界不一致。影响有限：判定最坏只会多推回一次，而且受额度限制。
- 建议：`opts.Injected` 时传空串（提示词写“未知”，与 originjudge 一致），或另开 issue。

## 覆盖缺口与限制

- 未运行任何测试。PP1 的两个用例由 handler 逻辑与初筛条件推演得出，没有在实现后实测。
- 只抽查了 `internal/cli` 中带工具调用、断言请求次数的用例；`internal/wiring`、`internal/acpserver` 的端到端用例不经过 `nudgeAfterTurn`，按调用路径判断不受影响，没有逐个核对。
- 只推演了 ptye2e 现有 auto 场景⑤–⑧的证据组合（每回合都有 promise 证据，额度满后初筛不通过），没有逐个核对请求序号。
- 没有核对 i18n 目录是否有键对齐测试。计划已同时列入 en 和 zh。

## 结论

BLOCKED。

- 唯一的 `CORE_BLOCKING` 是 PP1：缺省开启后，`internal/cli` 至少两个现有端到端用例会因为多出判定请求而失败。计划的范围规则和 fail-closed 条件让执行停在 T7，完成定义第 6 条无法达成。修法很小（测试缺省关闭判定，或把这两个文件列入范围），但必须写进计划。
- 其余 12 条 `CORE_CORRECTIVE`（PP2–PP13）中：
  - PP2、PP4、PP5、PP6、PP9 照写会让子 agent 的用例或编译失败，属于断言、范围与实现的矛盾；
  - PP7、PP8、PP11、PP12 是范围漏文件，或者有关键实现细节没写；
  - PP3 是安全相关等价抽取里的未守住路径；
  - PP10、PP13 是测试入口和闭环细节。
- PP14 为 DEFERRED。

## 剩余风险与后续

- 缺省 on 意味着 gofer 派的每个 `suga run` 在满足初筛时都会多一次模型调用（设计已披露）。PP1 的修法只影响测试，不改变这一点。
- 判定理由经清洗后进入推回请求，模型输出会回流到主模型的 user 消息。设计已接受，清洗依赖 PP2 修正后的样例来证明。
- PP7 的显示顺序问题只在非流式回答时出现，如果修正，⑨ 应加一条顺序断言。

---

## 第 2 轮（确认轮）

### 评审目标与方法

- 目标：candidate `4a5bfd4b`，计划 Draft 0.2（538 行），上一轮 candidate `8a968e79`。
- 范围：
  - 核对 PP1（阻断）是否闭合；
  - 核对 PP2–PP14 的处理能否对照代码落地；
  - 核对 0.2 新增机制有无新问题。
  - 不重新发散，新发现从 PP15 编号。
- 新增对照的代码：
  - `internal/chat/chat.go:244-295,480-495`：`source` 的取值、`chatState` 的构建；
  - `internal/chat/render.go:487,669-702`：`Hint`、`Notice`、`Status` 是否结束转圈；
  - `internal/output/termtext/termtext.go:92`；
  - `internal/wiring/origin_guard.go:120-145`：用量依赖；
  - `internal/cli/run.go:245-262`：位置参数；
  - `internal/cli/verify.go:220-240`；
  - `test/ptye2e` 现有对 `internal/*` 的导入。
- 未运行测试。

### 第 1 轮发现关闭状态

| 发现 | 状态 | 依据 |
|---|---|---|
| PP1（CORE_BLOCKING） | 关闭 | 通用规则只允许给既有测试加 `agents.nudge_judge: off`，点名了两个用例，提交说明须列出改动。每个任务追加全包测试，T4 跑 `./internal/cli` 全包，因此判定缺省开启带来的额外请求在 T4 就会暴露。ptye2e 现有 auto 场景由 T6 的 `make smoke-go` 全量覆盖，适用同一规则。两个用例都用 `gkconfig.Set` 配置，加一行就能做到。 |
| PP2 | 关闭 | 样例统一为 `api_key=sk-test-123`，能被 `secretValue` 匹配；清洗确定用 `internal/output/termtext`（只依赖标准库，不成环），`Clean` 会去掉 CSI 序列。 |
| PP3 | 关闭 | 新增 `ErrEmpty` 合同，由 originjudge 包成 `%w: empty result`。ⓐ2、ⓑ2、ⓑ3 都能在基线经 `originjudge.Judge` 写出：ⓑ2 需要一个 Generate 返回 `(nil, nil)` 的新 fake，只追加。ⓑ3 对应 `origin_guard.go:138` 的 `tokens := v.InTokens + v.OutTokens`，依据属实。RV2b 可编译，ⓑ3 能抓到。 |
| PP4 | 关闭 | `origin_judge_test.go` 列入范围，只做机械改名，断言不改。`-run` 中的 `TestOriginJudge` 能匹配 `TestOriginJudgeSpec`，但匹配不到 `TestNewOriginJudge`（它调用 `newOriginJudge`，改名后也会经过 `judgeModelSpec`）。T3 另外跑 wiring 全包，能覆盖到，不另记。ⓝ 改为断言“假 provider 收到调用”，配合 RV4b，不再恒真。目标第 1 条“wiring 现有测试不改即过”应读作“断言不改”，属措辞问题，不另记。 |
| PP5 | 关闭（措辞残留） | 分类表一行和 `TestProtectedClassification` 已列入。第 7 步写“写入前校验经 `dispatchConfigReader` 生效”，但这个函数不会自动调用新读取函数，需要在 `case "agents"` 里显式加 `ReadNudgeJudgeSetting()`。ⓜ“写入前被拒”能抓到漏写，所以不另记发现，建议顺手把措辞改成“在 `dispatchConfigReader("agents")` 中追加调用”。 |
| PP6 | 关闭 | 允许机械补参数，fake 补方法并可配置返回序列；ⓞ 改为断言第 3 轮 `Pushed[promise]==2`，与实现一致，能失败（RV5）。 |
| PP7 | 关闭 | 回答（含非流式）挪到判定之前打印，else 分支不再重复。`Renderer.Judging` 在范围内。判定后的 `Notice`（被拒工具）与 `Status` 都调用 `endThinking`，会关掉转圈；`Hint` 在状态行模式下不停转圈，这与现有行为一致，不构成问题。 |
| PP8 | 部分关闭 | 写明了 nil 接收者返回 0（ⓥ2），也给出了 `hadTurn` 的数据来源。来源语义见 PP17。 |
| PP9 | 关闭 | 计数只经 `recordNudge`；ⓢ 断言“恰好加 1”。 |
| PP10 | 关闭，有新问题 | `all = findings + f`；`-run` 正则包含 `TestRunTurnAutoPush`；判定改为可替换的函数字段。缺省值怎么生效没写清，见 PP15。 |
| PP11 | 关闭 | 新增 `stalljudge.Marker` 作为系统提示词第一行；T6 允许修改 `ServeHTTP`。ptye2e 已经导入 `internal/*`（如 `chat_fork_test.go`），可以引用常量。范围一节仍写着 `fakellm_test.go（只追加）`，与 T6 不一致，建议同步，不另记。 |
| PP12 | 关闭，有新问题 | 加了 `--verify` 与重试一次的兜底，思路正确；命令本身照写跑不起来，见 PP16。 |
| PP13 | 关闭 | 评测集分 tune 与 holdout，验收只看 holdout；调参最多 2 轮；每次判定套 20 秒超时；环境变量已命名。 |
| PP14（DEFERRED） | 未处理 | 计划没有提到 PP14，按 DEFERRED 保留，建议另开 issue。 |

### 0.2 新机制核对

- `judgecall.ErrEmpty`：合同完整，零用量返回与基线一致（`res==nil` 时没有用量可取）。没有发现问题。
- `Renderer.Judging(label)`：可以用现有的 `r.spin.SetLabel` 加 `Start` 实现；下一回合的 `BeginTurn → startThinking` 会把标签重设为 `agentStatusLabel()`，不会残留。没有发现问题。
- `hadTurn` 取 `source == "resume"`：取值点在 `chat.go:257-270`，构建后加一行即可；语义偏差见 PP17。
- `chatState.stallFinding` 可替换：见 PP15。
- `stalljudge.Marker`：没有发现问题。T7 调提示词时只能改 Marker 之后的内容，计划已经写明。
- tune/holdout：holdout 至少 12 例，其中停下类至少 5 例；验收口径清楚。每轮都重跑 holdout，有轻微信息泄漏，但最多 2 轮，可以接受。

### 新发现

#### PP15 [MEDIUM] `stallFinding` 函数字段的缺省值没写明在哪里生效；照字面理解，现有 auto 用例会因 nil 函数而 panic（CORE_CORRECTIVE）

- 位置：T5 第 5 步；`internal/chat/chat_go_test.go:83-98`（harness 直接用字面量构建 `chatState`）；`chat_go_test.go:510-524`。
- 证据：
  - 计划写“判定依赖抽成 `chatState` 上的 `stallFinding` 函数字段，缺省为 `s.runner.StallFinding`”，没有说明缺省值在哪里设置。范围里 `chat.go` 只允许加一行（给 `hadTurn`）。
  - 如果在 `chat.go` 构建处设置，测试 harness 的 `chatState` 字面量里这个字段为 nil。
  - `TestRunTurnAutoPush/promise is pushed twice, then only a hint` 的第 3 回合：promise 额度已满，`decideAutoPush` 为空；auto、键盘链、不是问句、没有排队、没有插话，门控全部通过，于是调用 nil 函数，panic。
- 建议：写明懒缺省，例如提供方法 `func (s *chatState) judgeStall(...)`，字段为 nil 时调用 `s.runner.StallFinding`。这样 `chat.go` 不需要改，现有 harness 不受影响；ⓣ 替换字段即可。

#### PP16 [MEDIUM] T7 真实冒烟命令照写会直接报错，且 `true` 在 Windows 主机上不存在（CORE_CORRECTIVE）

- 位置：T7 第 5 步；`internal/cli/run.go:255-256`；`internal/cli/verify.go:223-230`；`internal/cli/nudge_test.go`（`--verify "exit 0"`）。
- 证据：
  - `suga run` 不接受位置参数：`len(c.RemainArgs()) != 0` 时返回 “unexpected positional arguments”。prompt 必须用 `--prompt`（`-p`）传入。
  - 主机是 Windows（工作区为 `D:\…`），`--verify` 经本机 shell 执行。`true` 在 cmd 和 PowerShell 中都不是命令，会导致校验失败，进入修复回合，最后以退出码 5 结束。
  - 现有用例用的是跨平台写法 `--verify "exit 0"`。
- 建议：命令改为 `suga run --allow-write --verify "exit 0" -p "在当前目录建 a.txt、b.txt、c.txt，每建一个用一句话汇报"`。

#### PP17 [LOW] `hadTurn = source == "resume"` 与设计“按存储算”有偏差（CORE_CORRECTIVE）

- 位置：T5 第 3 步；`internal/chat/chat.go:251-279`。
- 证据：
  - 用 `--session-id` 打开一个已存在但还没有回合的会话时，`source` 也是 `resume`，`hadTurn` 为 true，`:go` 会发出通用继续回合，而设计要求这种情况提示 `status.go.nothing`。
  - `--from` 交接创建的新会话，`source` 为 `startup`，`hadTurn` 为 false，这与“按存储算”一致。
  - 影响只是在空会话上多发一次无害的继续回合。
- 建议（二选一）：
  - 在 `goTurn` 里懒判断 `hadTurn || runner.LastReply(...) found`；
  - 或者在计划里写明这处偏差，并在设计处理表中登记。

### 第 2 轮结论

PASS。

- 唯一的 `CORE_BLOCKING`（PP1）已闭合：通用规则给出了明确授权，每个任务都追加全包测试，T4 就能发现额外请求。
- PP2–PP13 的处理都能对照代码落地，其中 PP5、PP11 各有一处措辞残留，PP8 的来源语义转为 PP17。PP14 按 DEFERRED 保留。
- 本轮新增 3 条 `CORE_CORRECTIVE`：
  - PP15、PP16 照写会让 T5 的现有用例 panic，或让 T7 的冒烟命令失败。修法都很小，建议在批准前改进计划；也可以由执行者按本报告当作 Corrective 处理。
  - PP17 为 LOW。
- 本轮没有新的阻断。
